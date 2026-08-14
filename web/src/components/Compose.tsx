import { useEffect, useImperativeHandle, useRef, useState, forwardRef, useCallback } from "react";
import {
  X,
  Send,
  Save,
  Paperclip,
  ChevronDown,
  ChevronRight,
  Plus,
  Image as ImageIcon,
  Camera,
  Table as TableIcon,
  Link2,
  Smile,
  FileText,
  PenLine,
  Undo2,
  Redo2,
  Clock,
  UserPlus,
  CloudUpload,
  FolderOpen,
  Folder,
  ChevronLeft,
  Bold,
  Italic,
  Underline,
  Strikethrough,
  List,
  ListOrdered,
  Heading2,
  Eraser,
  BookUser,
  Users,
  MoreHorizontal,
  Search,
  Check,
  AtSign,
  ChevronsRight,
  Minus,
  Maximize2,
  Minimize2,
} from "lucide-react";
import { Button, Input, Textarea, Spinner, toast, cn, SlidePanel, Switch } from "@/components/ui";
import { api, type MailTemplate, type CloudFile, type CloudFolder, type MailList, type MailListMember } from "@/api/client";
import { sanitizeHtml } from "@/lib/sanitize";
import { useI18n } from "@/i18n";
import { useAuthStore } from "@/store/auth";
import { useDragResize } from "@/lib/useDragResize";
import { useModalBack } from "@/lib/useModalBack";
import { SignaturePicker } from "@/components/signature/SignaturePicker";
import { SignatureEditor } from "@/components/signature/SignatureEditor";
import { type SignatureItem, sigPlainText } from "@/components/signature/SignatureTypes";

// 发件身份(主邮箱 + 本人别名)
interface Identity {
  email: string;
  display_name: string;
  primary: boolean;
}

// 收件人(标签):手填或通讯录选择
interface Recipient {
  name?: string;
  email: string;
}

const EMAIL_RE = /^[^\s@]+@[^\s@]+\.[^\s@]+$/;

// 解析 "Name <a@b.com>" 或纯邮箱地址;无法解析返回 null
function parseRecipient(raw: string): Recipient | null {
  const s = raw.trim();
  if (!s) return null;
  const m = s.match(/^(.+?)\s*<([^>]+)>\s*$/);
  if (m && EMAIL_RE.test(m[2])) return { name: m[1].trim(), email: m[2].trim() };
  if (EMAIL_RE.test(s)) return { email: s };
  return null;
}

// 按逗号/分号/换行拆分输入串
function splitRecipients(v: string): string[] {
  return v
    .split(/[,;\n]/)
    .map((s) => s.trim())
    .filter(Boolean);
}

// 初始收件人(回复/转发预填)解析为标签
function parseInitialRecipients(v?: string): Recipient[] {
  if (!v) return [];
  return splitRecipients(v)
    .map(parseRecipient)
    .filter((r): r is Recipient => r !== null);
}

// ---- 富文本编辑器句柄(工具栏外置于 Compose,对标网易写信顶栏) ----
export interface RichEditorHandle {
  exec(cmd: string, val?: string): void;
  insertHtml(html: string): void;
  insertText(text: string): void;
  insertImage(dataUrl: string, alt: string): void;
  setFontSizePx(px: number): void;
  openLink(): void;
}

// ---- 轻量富文本编辑器(contentEditable + execCommand,零依赖) ----
const RichEditor = forwardRef<
  RichEditorHandle,
  {
    initialHtml?: string;
    onChange: (html: string, text: string) => void;
    fontSize?: number;
  }
>(function RichEditor({ initialHtml, onChange, fontSize }, ref) {
  const { t } = useI18n();
  const edRef = useRef<HTMLDivElement>(null);
  // 插入链接弹层:打开前保存选区,确认后恢复选区再执行 createLink
  const [linkOpen, setLinkOpen] = useState(false);
  const [linkUrl, setLinkUrl] = useState("");
  const savedRange = useRef<Range | null>(null);

  useEffect(() => {
    if (edRef.current && initialHtml) {
      // 注入前净化,避免草稿内容携带不可信 HTML
      edRef.current.innerHTML = sanitizeHtml(initialHtml);
      emit();
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  function emit() {
    if (!edRef.current) return;
    const html = edRef.current.innerHTML;
    const text = edRef.current.innerText;
    // 只要存在真实格式标签(或内联样式),就保留富文本通道;
    // 仅 div/br 布局(纯文本)时置空 html,走纯文本通道
    const hasFormatting =
      /<(?:h[1-6]|b|strong|i|em|u|s|strike|ul|ol|li|a|blockquote|pre|span|font|table|img)\b/i.test(
        html
      ) || /\bstyle\s*=/i.test(html);
    onChange(hasFormatting ? html : "", text);
  }

  function exec(cmd: string, val?: string) {
    edRef.current?.focus();
    document.execCommand(cmd, false, val);
    emit();
  }

  function addLink() {
    const sel = window.getSelection();
    if (sel && sel.rangeCount > 0) savedRange.current = sel.getRangeAt(0).cloneRange();
    setLinkUrl("");
    setLinkOpen(true);
  }

  function applyLink() {
    const url = linkUrl.trim();
    setLinkOpen(false);
    if (!url) return;
    // 协议白名单:仅 http/https/mailto,防 javascript:/data: 链接自 XSS
    if (!/^(https?:\/\/|mailto:)/i.test(url)) {
      toast(t("compose.link_invalid"));
      return;
    }
    const sel = window.getSelection();
    if (savedRange.current && sel) {
      sel.removeAllRanges();
      sel.addRange(savedRange.current);
    }
    exec("createLink", url);
  }

  // 字号:execCommand 仅支持 1-7,先写 7 再改写为 span style=px(净化器放行 font-size)
  function setFontSizePx(px: number) {
    edRef.current?.focus();
    document.execCommand("fontSize", false, "7");
    edRef.current?.querySelectorAll('font[size="7"]').forEach((f) => {
      const span = document.createElement("span");
      span.setAttribute("style", `font-size: ${px}px`);
      while (f.firstChild) span.appendChild(f.firstChild);
      f.replaceWith(span);
    });
    emit();
  }

  useImperativeHandle(ref, () => ({
    exec,
    insertHtml: (html) => exec("insertHTML", html),
    insertText: (text) => exec("insertText", text),
    insertImage: (dataUrl, alt) => {
      edRef.current?.focus();
      document.execCommand("insertImage", false, dataUrl);
      // 补充 alt 便于无障碍
      edRef.current?.querySelectorAll("img:not([alt])").forEach((img) => img.setAttribute("alt", alt));
      emit();
    },
    setFontSizePx,
    openLink: addLink,
  }));

  return (
    <div className="relative flex-1 overflow-hidden rounded-lg border border-ink-700 bg-ink-900 focus-within:border-accent-500 focus-within:ring-2 focus-within:ring-accent-500/20">
      {/* 插入链接弹层(替代原生 prompt) */}
      {linkOpen && (
        <div className="absolute left-2 top-2 z-30 flex w-72 items-center gap-1.5 rounded-lg border border-ink-700 bg-ink-900 p-2 shadow-xl">
          <Input
            autoFocus
            value={linkUrl}
            onChange={(e) => setLinkUrl(e.target.value)}
            onKeyDown={(e) => { if (e.key === "Enter") { e.preventDefault(); applyLink(); } }}
            placeholder="https://..."
            className="h-7 flex-1 text-xs"
          />
          <Button size="sm" onClick={applyLink}>{t("common.confirm")}</Button>
          <Button size="sm" variant="outline" onClick={() => setLinkOpen(false)}>{t("common.cancel")}</Button>
        </div>
      )}
      <div
        ref={edRef}
        contentEditable
        suppressContentEditableWarning
        onInput={emit}
        data-placeholder={t("compose.placeholder_body")}
        className="compose-editor min-h-24 h-full overflow-y-auto px-3 py-2.5 text-sm leading-relaxed text-ink-100 outline-none"
        style={{ fontSize: fontSize ? `${fontSize}px` : undefined }}
      />
    </div>
  );
});

// ---- 待上传附件 ----
interface PendingFile {
  id: number;
  file: File;
}

// 通讯录建议项
interface ContactSuggest {
  email: string;
  name: string;
}



function formatSize(n: number) {
  if (n < 1024) return `${n} B`;
  if (n < 1024 * 1024) return `${(n / 1024).toFixed(1)} KB`;
  return `${(n / 1024 / 1024).toFixed(1)} MB`;
}

// 邮箱空间文件分类(对标网易云文件页签:文档/图片/音乐/视频/压缩包/其他)
function cloudCategory(cf: CloudFile): string {
  const ct = cf.content_type || "";
  const name = cf.filename.toLowerCase();
  if (ct.startsWith("image/")) return "image";
  if (ct.startsWith("audio/")) return "music";
  if (ct.startsWith("video/")) return "video";
  if (/\.(zip|rar|7z|tar|gz|bz2|xz|iso)$/.test(name) || /zip|compressed|gzip|tar/.test(ct)) return "archive";
  if (
    ct.startsWith("text/") ||
    /\.(docx?|xlsx?|pptx?|pdf|md|txt|csv|rtf)$/.test(name) ||
    /pdf|document|sheet|presentation|msword|excel|powerpoint/.test(ct)
  ) return "doc";
  return "other";
}

// 常用表情(插入正文内容,非 UI 图标)
const EMOJIS = [
  "😀", "😁", "😂", "🤣", "😊", "😍", "😘", "😎",
  "🤔", "😉", "🙏", "👍", "👎", "💪", "👏", "🙌",
  "🎉", "🎁", "🔥", "✨", "🌈", "⭐", "❤️", "💯",
  "✅", "❌", "⚠️", "📅", "📎", "📌", "💡", "🚀",
];

// 字体/字号/颜色选项
const FONT_FAMILIES = ["Microsoft YaHei", "SimSun", "SimHei", "KaiTi", "Arial", "Times New Roman", "Consolas"];
const FONT_SIZES = [12, 13, 14, 16, 18, 20, 24, 32];
const FONT_COLORS = ["#1f2329", "#666666", "#e74c3c", "#e67e22", "#27ae63", "#2980b9", "#8e44ad", "#95a5a6"];

// 3×3 表格(内联边框样式,净化器放行)
function tableHtml(): string {
  const td = '<td style="border: 1px solid #999999; padding: 6px;">&nbsp;</td>';
  const row = `<tr>${td}${td}${td}</tr>`;
  return `<table style="border-collapse: collapse; width: 100%;" border="1"><tbody>${row}${row}${row}</tbody></table><p><br></p>`;
}

// ---- 收件人标签输入:手填回车/粘贴/选择建议均直接变标签,无需手动逗号 ----
interface RecipientInputHandle {
  commitDraft: () => void;
}

const RecipientInput = forwardRef<
  RecipientInputHandle,
  {
    recipients: Recipient[];
    onChange: (r: Recipient[]) => void;
    placeholder: string;
    suggest: (q: string) => Promise<ContactSuggest[]>;
    autoFocus?: boolean;
  }
>(function RecipientInput({ recipients, onChange, placeholder, suggest, autoFocus }, ref) {
  const { t } = useI18n();
  const [draft, setDraft] = useState("");
  const [sugs, setSugs] = useState<ContactSuggest[]>([]);
  const [showSugs, setShowSugs] = useState(false);
  const [active, setActive] = useState(0); // @ 下拉高亮项(支持上下键选择)
  const timer = useRef<ReturnType<typeof setTimeout> | null>(null);

  // 选中某条建议并加入收件人(多选:已有标签不重复添加)
  function pickSug(c: ContactSuggest) {
    if (!recipients.some((x) => x.email.toLowerCase() === c.email.toLowerCase())) {
      onChange([...recipients, { name: c.name || undefined, email: c.email }]);
    }
    setDraft("");
    setSugs([]);
    setShowSugs(false);
  }

  function commit(raw: string) {
    const r = parseRecipient(raw);
    if (!r) {
      if (raw.trim()) toast(t("compose.invalid_recipient"));
      return;
    }
    if (recipients.some((x) => x.email.toLowerCase() === r.email.toLowerCase())) {
      setDraft("");
      setSugs([]);
      setShowSugs(false);
      return;
    }
    onChange([...recipients, r]);
    setDraft("");
    setSugs([]);
    setShowSugs(false);
  }

  function commitList(raws: string[]) {
    const added: Recipient[] = [];
    for (const raw of raws) {
      const r = parseRecipient(raw);
      if (!r) continue;
      const dup =
        recipients.some((x) => x.email.toLowerCase() === r.email.toLowerCase()) ||
        added.some((x) => x.email.toLowerCase() === r.email.toLowerCase());
      if (dup) continue;
      added.push(r);
    }
    if (added.length > 0) onChange([...recipients, ...added]);
    setSugs([]);
    setShowSugs(false);
  }

  // 发送前调用:把输入框内未回车的内容也提交为标签
  useImperativeHandle(ref, () => ({
    commitDraft: () => {
      if (draft.trim()) commit(draft);
    },
  }));

  return (
    <div className="flex min-w-0 flex-1 flex-wrap items-center gap-1 rounded-lg border border-ink-700 bg-ink-900 px-2 py-1 transition-colors focus-within:border-accent-500">
      {recipients.map((r) => (
        <span
          key={r.email}
          className="inline-flex max-w-full items-center gap-1 rounded-md border border-ink-700 bg-ink-850 py-0.5 pl-2 pr-1 text-xs text-ink-200"
        >
          <span className="truncate">{r.name ? `${r.name} <${r.email}>` : r.email}</span>
          <button
            type="button"
            onClick={() => onChange(recipients.filter((x) => x !== r))}
            className="rounded p-0.5 text-ink-400 transition-colors hover:text-danger cursor-pointer"
          >
            <X className="size-3" />
          </button>
        </span>
      ))}
      <input
        value={draft}
        autoFocus={autoFocus}
        onChange={(e) => {
          const v = e.target.value;
          // 粘贴或输入逗号/分号/换行:自动拆分为标签,尾部残片留在输入框
          if (/[,;\n]/.test(v)) {
            const parts = v.split(/[,;\n]/);
            const last = parts.pop() ?? "";
            commitList(parts);
            setDraft(last);
            return;
          }
          setDraft(v);
          if (timer.current) clearTimeout(timer.current);
          // 输入 @ 唤起联系人下拉(对标网易邮箱大师):@ 为触发符,@ 后的文字作为查询词
          const atMode = v.startsWith("@");
          const q = (atMode ? v.slice(1) : v).trim();
          if (atMode || q.length >= 1) {
            timer.current = setTimeout(async () => {
              try {
                const r = await suggest(q);
                setSugs(r ?? []);
                setShowSugs((r?.length ?? 0) > 0);
                setActive(0);
              } catch {
                setSugs([]);
                setShowSugs(false);
              }
            }, 250);
          } else {
            setSugs([]);
            setShowSugs(false);
          }
        }}
        onKeyDown={(e) => {
          // @ 下拉键盘导航:上下键选择,Enter 选中高亮项(无高亮时提交输入框内容)
          if (showSugs && sugs.length > 0 && e.key === "ArrowDown") {
            e.preventDefault();
            setActive((v) => (v + 1) % sugs.length);
            return;
          }
          if (showSugs && sugs.length > 0 && e.key === "ArrowUp") {
            e.preventDefault();
            setActive((v) => (v - 1 + sugs.length) % sugs.length);
            return;
          }
          if (e.key === "Enter" && showSugs && sugs.length > 0) {
            e.preventDefault();
            pickSug(sugs[Math.min(active, sugs.length - 1)] ?? sugs[0]);
            return;
          }
          if (e.key === "Enter" || e.key === "," || e.key === ";") {
            e.preventDefault();
            commit(draft);
          } else if (e.key === "Backspace" && !draft && recipients.length > 0) {
            onChange(recipients.slice(0, -1));
          } else if (e.key === "Escape") {
            setShowSugs(false);
          }
        }}
        onPaste={(e) => {
          // 粘贴多地址(含换行/逗号)直接批量标签化
          e.preventDefault();
          const text = e.clipboardData.getData("text");
          const parts = text.split(/[,;\n]/).filter((s) => s.trim());
          if (parts.length > 0) {
            commitList(parts);
            setDraft("");
          }
        }}
        placeholder={recipients.length === 0 ? placeholder : ""}
        className="min-w-28 flex-1 bg-transparent py-0.5 text-xs text-ink-100 placeholder:text-ink-400 outline-none"
      />
      {showSugs && sugs.length > 0 && (
        <div className="absolute left-0 right-0 top-full z-20 mt-1 overflow-hidden rounded-lg border border-ink-700 bg-ink-900 shadow-xl">
          {sugs.map((c, index) => (
            <button
              key={c.email}
              type="button"
              onMouseDown={(e) => e.preventDefault()}
              onMouseEnter={() => setActive(index)}
              onClick={() => pickSug(c)}
              className={cn("flex w-full items-center gap-2 px-3 py-2 text-left text-xs cursor-pointer",
                index === active ? "bg-ink-800 text-ink-100" : "text-ink-200 hover:bg-ink-850")}
            >
              <UserPlus className="size-3.5 text-accent-400" />
              <span className="min-w-0">
                <span className="block truncate">{c.name || c.email}</span>
                {c.name && <span className="block truncate text-[10px] text-ink-500">{c.email}</span>}
              </span>
            </button>
          ))}
        </div>
      )}
    </div>
  );
});
RecipientInput.displayName = "RecipientInput";

// ---- 通讯录内容:搜索 + 我自己的邮箱/最近联系人 分组,点击行直接加为收件人(对标网易邮箱大师写信右侧栏) ----
function ContactsBody({
  identities,
  isAdded,
  onPick,
}: {
  identities: Identity[];
  isAdded: (email: string) => boolean;
  onPick: (r: { name?: string; email: string }) => void;
}) {
  const { t } = useI18n();
  const [list, setList] = useState<{ id: number; name: string; email: string; updated_at: string }[]>([]);
  const [busy, setBusy] = useState(true);
  const [q, setQ] = useState("");
  const [recentOpen, setRecentOpen] = useState(true);

  // 全量拉取(分页循环,后端单页上限 200)
  useEffect(() => {
    let alive = true;
    (async () => {
      try {
        const all: { id: number; name: string; email: string; updated_at: string }[] = [];
        let page = 1;
        for (;;) {
          const r = await api.get<{ items: { id: number; name: string; email: string; updated_at: string }[] }>(
            `/contacts?page=${page}&size=200`
          );
          all.push(...(r.items ?? []));
          if ((r.items?.length ?? 0) < 200) break;
          page++;
        }
        if (alive) setList(all);
      } catch {
        if (alive) setList([]);
      } finally {
        if (alive) setBusy(false);
      }
    })();
    return () => {
      alive = false;
    };
  }, []);

  const s = q.trim().toLowerCase();
  const filtered = list.filter((c) => c.name.toLowerCase().includes(s) || c.email.toLowerCase().includes(s));
  // 最近联系人:按 updated_at 倒序(发信自动同步创建联系人,越近往来者越靠前)
  const recent = [...list].sort((a, b) => (b.updated_at || "").localeCompare(a.updated_at || ""));

  // 单行联系人行(极简文本行;已是收件人时右侧显示勾,再点一次取消勾选)
  const row = (key: string, email: string, name?: string) => (
    <button
      key={key}
      type="button"
      onClick={() => onPick({ name: name || undefined, email })}
      className="flex w-full items-center gap-1.5 rounded-lg py-1.5 pl-7 pr-2.5 text-left text-xs text-ink-300 transition-colors hover:bg-ink-850 hover:text-ink-100 cursor-pointer"
    >
      <span className="min-w-0 flex-1 truncate">{name || email}</span>
      {isAdded(email) && <Check className="size-3.5 shrink-0 text-accent-400" />}
    </button>
  );

  return (
    <>
      <div className="shrink-0 px-3 pb-2 pt-3">
        <div className="relative">
          <Search className="absolute left-3 top-1/2 size-3.5 -translate-y-1/2 text-ink-400" />
          <Input
            value={q}
            onChange={(e) => setQ(e.target.value)}
            placeholder={t("compose.contacts_search")}
            className="rounded-full bg-ink-950 py-1.5 pl-8.5 text-xs"
          />
        </div>
      </div>
      <div className="min-h-0 flex-1 overflow-y-auto px-2 pb-2">
        {busy ? (
          <div className="flex justify-center py-10"><Spinner /></div>
        ) : s ? (
          filtered.length === 0 ? (
            <div className="py-10 text-center text-xs text-ink-500">{t("compose.contacts_empty")}</div>
          ) : (
            <div className="space-y-0.5">{filtered.map((c) => row(`f:${c.id}`, c.email, c.name))}</div>
          )
        ) : (
          <div className="space-y-0.5">
            {identities.length > 0 && (
              <>
                <div className="px-2.5 pb-0.5 pt-2 text-[11px] font-medium text-ink-400">{t("compose.group_self")}</div>
                {identities.map((id) => row(`self:${id.email}`, id.email, id.display_name || undefined))}
              </>
            )}
            <button
              onClick={() => setRecentOpen((v) => !v)}
              className="flex w-full items-center gap-1 rounded-lg px-2.5 pb-0.5 pt-2 text-left text-[11px] font-medium text-ink-400 hover:text-ink-100 cursor-pointer"
            >
              <ChevronRight className={cn("size-3.5 transition-transform", recentOpen && "rotate-90")} />
              {t("compose.group_recent")}
            </button>
            {recentOpen &&
              (recent.length === 0 ? (
                <div className="py-6 text-center text-xs text-ink-500">{t("compose.contacts_empty")}</div>
              ) : (
                <div className="space-y-0.5">{recent.map((c) => row(`c:${c.id}`, c.email, c.name))}</div>
              ))}
          </div>
        )}
      </div>
    </>
  );
}

// ---- 模板管理弹窗:左侧模板名称列表 + 右侧模板信息(新建/编辑/删除/场景默认) ----
export function TemplateManagerDialog({
  templates,
  prefill,
  accountKey = "local",
  onClose,
  onSaved,
}: {
  templates: MailTemplate[];
  prefill?: { name: string; subject: string; body: string; html: string } | null;
  accountKey?: string;
  onClose: () => void;
  onSaved: (list: MailTemplate[]) => void;
}) {
  const { t } = useI18n();
  const [list, setList] = useState<MailTemplate[]>(templates);
  const [selectedId, setSelectedId] = useState<number | null>(() => (prefill ? null : templates[0]?.id ?? null));
  const [editing, setEditing] = useState<{
    id: number | null;
    name: string;
    subject: string;
    body: string;
    html: string;
    dn: boolean;
    dr: boolean;
    df: boolean;
    isNew: boolean;
  }>(() => {
    const x = prefill ? null : templates[0];
    return {
      id: x?.id ?? null,
      name: prefill?.name ?? x?.name ?? "",
      subject: prefill?.subject ?? x?.subject ?? "",
      body: prefill?.body ?? x?.body ?? "",
      html: prefill?.html ?? x?.html ?? "",
      dn: prefill ? false : !!x?.default_new,
      dr: prefill ? false : !!x?.default_reply,
      df: prefill ? false : !!x?.default_forward,
      isNew: !!prefill,
    };
  });
  const [saving, setSaving] = useState(false);
  const [delArmed, setDelArmed] = useState(false);
  // 弹窗可拖动(仅标题栏)+ 四边四角可缩放
  const dlg = useDragResize({ minW: 480, minH: 320 });

  function editTemplate(id: number) {
    const x = list.find((i) => i.id === id);
    if (!x) return;
    setSelectedId(id);
    setDelArmed(false);
    setEditing({
      id,
      name: x.name,
      subject: x.subject,
      body: x.body,
      html: x.html,
      dn: !!x.default_new,
      dr: !!x.default_reply,
      df: !!x.default_forward,
      isNew: false,
    });
  }

  function newTemplate() {
    setSelectedId(null);
    setDelArmed(false);
    setEditing({ id: null, name: "", subject: "", body: "", html: "", dn: false, dr: false, df: false, isNew: true });
  }

  async function save() {
    if (!editing.name.trim()) {
      toast(t("compose.sig_required"));
      return;
    }
    setSaving(true);
    try {
      const payload = {
        account_key: accountKey,
        name: editing.name.trim(),
        subject: editing.subject,
        body: editing.body,
        html: editing.html,
        default_new: editing.dn,
        default_reply: editing.dr,
        default_forward: editing.df,
      };
      const accountIDParam = `account_id=${encodeURIComponent(accountKey)}`;
      if (editing.isNew) await api.post(`/templates?${accountIDParam}`, payload);
      else await api.put(`/templates/${editing.id}?${accountIDParam}`, payload);
      const fresh = (await api.get<MailTemplate[]>(`/templates?${accountIDParam}`)) ?? [];
      setList(fresh);
      onSaved(fresh);
      toast(t("compose.tpl_saved"));
      if (editing.isNew) {
        const created = fresh.find((x) => x.name === editing.name.trim());
        if (created) {
          setSelectedId(created.id);
          setEditing({ ...editing, id: created.id, isNew: false });
        }
      }
    } catch (e) {
      toast(e instanceof Error ? e.message : t("compose.send_failed"));
    } finally {
      setSaving(false);
    }
  }

  async function del() {
    if (editing.id == null) return;
    setSaving(true);
    try {
      await api.del(`/templates/${editing.id}`);
      const fresh = list.filter((x) => x.id !== editing.id);
      setList(fresh);
      onSaved(fresh);
      toast(t("compose.tpl_deleted"));
      setDelArmed(false);
      if (fresh.length > 0) editTemplate(fresh[0].id);
      else newTemplate();
    } catch (e) {
      toast(e instanceof Error ? e.message : t("compose.send_failed"));
    } finally {
      setSaving(false);
    }
  }

  return (
    <div className="fixed inset-0 z-[70] flex items-center justify-center bg-black/50 p-6" onClick={onClose}>
      <div
        ref={dlg.ref}
        className="relative flex h-[70vh] w-full max-w-2xl flex-col overflow-hidden rounded-xl border border-ink-700 bg-ink-900"
        style={dlg.style}
        onClick={(e) => e.stopPropagation()}
      >
        <div {...dlg.handleProps} className={cn(dlg.handleProps.className, "flex items-center justify-between border-b border-ink-700 px-4 py-3")}>
          <div className="text-sm font-semibold text-ink-100">{t("compose.tpl_manage")}</div>
          <button onClick={onClose} className="rounded-lg p-1.5 text-ink-400 hover:bg-ink-850 hover:text-ink-100 cursor-pointer">
            <X className="size-4" />
          </button>
        </div>
        <div className="flex min-h-0 flex-1">
          {/* 左侧:模板名称列表 */}
          <div className="flex w-44 shrink-0 flex-col border-r border-ink-700">
            <div className="flex-1 overflow-y-auto py-1">
              {list.length === 0 && (
                <div className="px-3 py-4 text-center text-[11px] text-ink-500">{t("compose.tpl_select_hint")}</div>
              )}
              {list.map((x) => (
                <button
                  key={x.id}
                  onClick={() => editTemplate(x.id)}
                  className={cn(
                    "block w-full truncate px-3 py-1.5 text-left text-xs cursor-pointer",
                    selectedId === x.id ? "bg-ink-850 text-ink-100" : "text-ink-300 hover:bg-ink-850"
                  )}
                >
                  {x.name}
                </button>
              ))}
            </div>
            <div className="border-t border-ink-700 p-2">
              <Button size="sm" variant="outline" className="w-full" onClick={newTemplate}>
                <Plus className="size-3.5" /> {t("compose.tpl_new")}
              </Button>
            </div>
          </div>
          {/* 右侧:模板信息 */}
          <div className="flex min-w-0 flex-1 flex-col">
            <div className="flex-1 space-y-3 overflow-y-auto p-4">
              <div className="flex items-center gap-3">
                <span className="w-16 shrink-0 text-right text-xs text-ink-400">{t("compose.tpl_name")}</span>
                <Input
                  value={editing.name}
                  onChange={(e) => setEditing({ ...editing, name: e.target.value })}
                  placeholder={t("compose.tpl_name_ph")}
                  className="flex-1"
                />
              </div>
              <div className="flex items-center gap-3">
                <span className="w-16 shrink-0 text-right text-xs text-ink-400">{t("compose.subject")}</span>
                <Input
                  value={editing.subject}
                  onChange={(e) => setEditing({ ...editing, subject: e.target.value })}
                  placeholder={t("compose.tpl_subject_ph")}
                  className="flex-1"
                />
              </div>
              <div className="flex items-start gap-3">
                <span className="w-16 shrink-0 pt-2 text-right text-xs text-ink-400">{t("compose.sig_content")}</span>
                <Textarea
                  rows={10}
                  value={editing.body}
                  onChange={(e) => setEditing({ ...editing, body: e.target.value })}
                  placeholder={t("compose.tpl_body_ph")}
                  className="flex-1"
                />
              </div>
              <div className="flex items-center gap-4 pl-16 text-xs text-ink-300">
                <span className="text-ink-400">{t("compose.tpl_apply")}</span>
                <label className="flex items-center gap-1.5 cursor-pointer select-none">
                  <input type="checkbox" checked={editing.dn} onChange={(e) => setEditing({ ...editing, dn: e.target.checked })} className="size-3.5 accent-accent-500" />
                  {t("compose.tpl_apply_new")}
                </label>
                <label className="flex items-center gap-1.5 cursor-pointer select-none">
                  <input type="checkbox" checked={editing.dr} onChange={(e) => setEditing({ ...editing, dr: e.target.checked })} className="size-3.5 accent-accent-500" />
                  {t("compose.tpl_apply_reply")}
                </label>
                <label className="flex items-center gap-1.5 cursor-pointer select-none">
                  <input type="checkbox" checked={editing.df} onChange={(e) => setEditing({ ...editing, df: e.target.checked })} className="size-3.5 accent-accent-500" />
                  {t("compose.tpl_apply_forward")}
                </label>
              </div>
            </div>
            <div className="flex items-center justify-between border-t border-ink-700 px-4 py-3">
              <Button
                variant="danger"
                size="sm"
                disabled={editing.isNew || saving}
                onClick={() => {
                  if (delArmed) void del();
                  else setDelArmed(true);
                }}
              >
                {delArmed ? `${t("common.confirm")}?` : t("common.delete")}
              </Button>
              <div className="flex gap-2">
                <Button variant="outline" size="sm" onClick={onClose}>{t("common.cancel")}</Button>
                <Button size="sm" onClick={() => void save()} disabled={saving}>
                  {saving ? <Spinner className="size-3.5 border-white/30 border-t-white" /> : null}
                  {t("compose.sig_save")}
                </Button>
              </div>
            </div>
          </div>
        </div>
        {dlg.handles}
      </div>
    </div>
  );
}

export default function Compose({
  draftId,
  initialTo,
  initialSubject,
  initialBody,
  initialHtml,
  inReplyTo,
  forwardOf,
  initialFiles,
  initialCloudFiles,
  onClose,
  onSent,
  onDraftSaved,
}: {
  draftId?: number;
  initialTo?: string;
  initialSubject?: string;
  initialBody?: string;
  initialHtml?: string;
  inReplyTo?: string; // 回复原邮件的 Message-ID
  forwardOf?: number; // 转发原邮件的 id(内嵌为 message/rfc822)
  initialFiles?: File[]; // 初始附件(转发为附件等)
  initialCloudFiles?: CloudFile[]; // 初始云附件(从云文件页「写信发送」带入)
  onClose: () => void;
  onSent: (to: string[]) => void;
  onDraftSaved: () => void;
}) {
  const { t } = useI18n();
  const [to, setTo] = useState<Recipient[]>(() => parseInitialRecipients(initialTo));
  const [cc, setCc] = useState<Recipient[]>([]);
  const [bcc, setBcc] = useState<Recipient[]>([]);
  // 抄送/密送行展开状态(默认隐藏,收件人行按钮展开)
  const [showCc, setShowCc] = useState(false);
  const [showBcc, setShowBcc] = useState(false);
  // 群发单显:每收件人单独一封(开启时不可用抄送/密送)
  const [separate, setSeparate] = useState(false);
  // 右侧栏(对标网易邮箱大师:通讯录/模板/邮箱空间 互斥,同一时间右侧只展开一个面板)
  const [sideTab, setSideTab] = useState<"" | "contacts" | "tpl" | "cloud">("");
  const [subject, setSubject] = useState(initialSubject ?? "");
  const [bodyText, setBodyText] = useState(initialBody ?? "");
  const [bodyHtml, setBodyHtml] = useState(initialHtml ?? "");
  const [files, setFiles] = useState<PendingFile[]>(() =>
    (initialFiles ?? []).map((f, i) => ({ id: Date.now() + i, file: f }))
  );
  // 邮箱空间附件(发信时以 cloud_ids 内嵌为普通附件)
  const [cloudAtts, setCloudAtts] = useState<CloudFile[]>(initialCloudFiles ?? []);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState<"" | "send" | "draft">("");
  const fileInput = useRef<HTMLInputElement>(null);
  const spaceUploadInput = useRef<HTMLInputElement>(null);
  const imageInput = useRef<HTMLInputElement>(null);
  const edRef = useRef<RichEditorHandle>(null);
  const toRef = useRef<RecipientInputHandle>(null);
  const ccRef = useRef<RecipientInputHandle>(null);
  const bccRef = useRef<RecipientInputHandle>(null);
  // 定时发送
  const [sendAt, setSendAt] = useState("");
  const [showSchedule, setShowSchedule] = useState(false);
  // 签名:挂载时拉取,按场景(回复/转发 vs 新邮件)选默认;签名按钮打开设置弹窗
  const [signatures, setSignatures] = useState<SignatureItem[]>([]);
  const [activeSig, setActiveSig] = useState<number | null>(null);
  const [sigOpen, setSigOpen] = useState(false);
  // 已读回执:本封请求 + 始终请求(prefs.always_receipt)
  const [receipt, setReceipt] = useState(false);
  const [alwaysReceipt, setAlwaysReceipt] = useState(false);
  // 紧急邮件(X-Priority: 1)
  const [priority, setPriority] = useState(false);
  // 邮件追踪(发信后可查看对方是否已读,仅 HTML 邮件生效)
  const [track, setTrack] = useState(false);
  // 顶栏「更多」菜单(回执/紧急/延迟发送)
  const [headerMoreOpen, setHeaderMoreOpen] = useState(false);
  // 发件邮箱下拉(自定义面板,不用原生 select)
  const [fromOpen, setFromOpen] = useState(false);
  // 工具栏下拉开关
  const [attachMenuOpen, setAttachMenuOpen] = useState(false);
  const [insertMenuOpen, setInsertMenuOpen] = useState(false);
  const [emojiOpen, setEmojiOpen] = useState(false);
  const [moreOpen, setMoreOpen] = useState(false);
  const [colorOpen, setColorOpen] = useState(false);
  // 邮箱空间选择器(展开状态并入 sideTab,与通讯录/模板互斥)
  const [pickerFiles, setPickerFiles] = useState<CloudFile[]>([]);
  const [pickerFolders, setPickerFolders] = useState<CloudFolder[]>([]);
  const [pickerFolderStack, setPickerFolderStack] = useState<CloudFolder[]>([]);
  const [pickerSel, setPickerSel] = useState<number[]>([]);
  const [pickerTab, setPickerTab] = useState("all");
  const [pickerBusy, setPickerBusy] = useState(false);
  // 发送撤销条(undo send):发送成功且后端返回撤销窗口时显示
  const [undo, setUndo] = useState<{ deadline: number; ids: number[] } | null>(null);
  const [undoLeft, setUndoLeft] = useState(0);
  const undoTimer = useRef<ReturnType<typeof setInterval> | null>(null);
  // 组件卸载时清理撤销倒计时,防 interval 泄漏与已卸载组件 setState
  useEffect(() => {
    return () => {
      if (undoTimer.current) clearInterval(undoTimer.current);
    };
  }, []);
  // 邮件群 @成员:收件人含群地址时可用;选中后在正文插入 @昵称,发送时经 mentions 传给后端
  const [mentions, setMentions] = useState<string[]>([]);
  const [mentionOpen, setMentionOpen] = useState(false);
  const [mentionQ, setMentionQ] = useState("");
  const [mentionList, setMentionList] = useState<{ id: number; name: string; members: MailListMember[] } | null>(null);
  // 邮件模板:推荐(内置) + 个人(API);右侧面板 + 底部「模板管理」弹窗
  const [templates, setTemplates] = useState<MailTemplate[]>([]);
  const [tplTab, setTplTab] = useState<"rec" | "my">("rec");
  const [tplPreview, setTplPreview] = useState<string | number | null>(null);
  const [tplMgrOpen, setTplMgrOpen] = useState(false);
  const [tplMgrPrefill, setTplMgrPrefill] = useState<{ name: string; subject: string; body: string; html: string } | null>(null);
  // 发件身份下拉(主邮箱 + 本人别名;位于标题行左侧)
  const [identities, setIdentities] = useState<Identity[]>([]);
  const [from, setFrom] = useState("");
  // 默认编辑器字号(prefs.compose_font_size)
  const [fontSize, setFontSize] = useState(14);
  // 附件大小上限(从 /limits 获取,默认 25MB;0=不限)
  const [maxAttachBytes, setMaxAttachBytes] = useState(25 * 1024 * 1024);
  // 群发收件人上限(limits.max_group_recipients,0=不限;接近上限时行内提示)
  const [maxGroupRecipients, setMaxGroupRecipients] = useState(0);
  // 最小化到右下角浮条(写邮件时可同时查看邮件列表)
  const [minimized, setMinimized] = useState(false);
  // 最大化到全屏
  const [maximized, setMaximized] = useState(false);

  // 推荐模板(内置,对标网易:出差申请/请假申请/模板回复/会议邀请)
  const recTemplates = (): { id: string; name: string; subject: string; body: string }[] => [
    { id: "rec-trip", name: t("compose.tpl_rec_trip_name"), subject: t("compose.tpl_rec_trip_subject"), body: t("compose.tpl_rec_trip_body") },
    { id: "rec-leave", name: t("compose.tpl_rec_leave_name"), subject: t("compose.tpl_rec_leave_subject"), body: t("compose.tpl_rec_leave_body") },
    { id: "rec-reply", name: t("compose.tpl_rec_reply_name"), subject: t("compose.tpl_rec_reply_subject"), body: t("compose.tpl_rec_reply_body") },
    { id: "rec-meeting", name: t("compose.tpl_rec_meeting_name"), subject: t("compose.tpl_rec_meeting_subject"), body: t("compose.tpl_rec_meeting_body") },
  ];

  // 收件人建议(标签输入框共用)
  const suggestContacts = useCallback(async (q: string) => {
    const r = await api.get<{ items: ContactSuggest[] }>(`/contacts/suggest?q=${encodeURIComponent(q)}`);
    return r.items ?? [];
  }, []);

  // 回复/转发场景用 is_default_reply,否则 is_default_new;转发用 is_default_forward
  useEffect(() => {
    api
      .get<SignatureItem[]>("/signatures")
      .then((sigs) => {
        const list = sigs ?? [];
        setSignatures(list);
        const def = list.find((s) =>
          forwardOf ? s.is_default_forward : inReplyTo ? s.is_default_reply : s.is_default_new
        );
        setActiveSig(def ? def.id : null);
      })
      .catch(() => {});
    // 加载模板列表;空正文新信自动应用分场景默认模板
    api
      .get<MailTemplate[]>("/templates")
      .then((ts) => {
        const list = ts ?? [];
        setTemplates(list);
        if (!initialBody && !initialHtml) {
          const def = list.find((x) => (forwardOf ? x.default_forward : inReplyTo ? x.default_reply : x.default_new));
          if (def) {
            setSubject(def.subject || "");
            setBodyText(def.body || "");
            setBodyHtml(def.html || "");
          }
        }
      })
      .catch(() => {});
    // 加载发件身份与默认字号
    api
      .get<Identity[]>("/identities")
      .then((ids) => {
        setIdentities(ids ?? []);
        setFrom((ids ?? []).find((i) => i.primary)?.email ?? "");
      })
      .catch(() => {});
    api
      .get<{ compose_font_size?: number; delay_send_minutes?: number; always_receipt?: boolean }>("/prefs")
      .then((p) => {
        setFontSize(p?.compose_font_size || 14);
        // 始终已读回执:默认勾选本封请求
        const ar = !!p?.always_receipt;
        setAlwaysReceipt(ar);
        setReceipt(ar);
      })
      .catch(() => {});
    // 附件大小上限(limits.max_attachment_bytes,0=不限)
    api
      .get<{ max_attachment_bytes: number; max_group_recipients: number }>("/limits")
      .then((l) => {
        if (l?.max_attachment_bytes && l.max_attachment_bytes > 0) {
          setMaxAttachBytes(l.max_attachment_bytes);
        } else {
          setMaxAttachBytes(Number.MAX_SAFE_INTEGER);
        }
        if (l?.max_group_recipients && l.max_group_recipients > 0) {
          setMaxGroupRecipients(l.max_group_recipients);
        }
      })
      .catch(() => {});
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  // 打开邮箱空间选择器时回到根目录并拉取文件/文件夹列表
  useEffect(() => {
    if (sideTab === "cloud") {
      setPickerFolderStack([]);
      setPickerSel([]);
      setPickerTab("all");
    }
  }, [sideTab]);

  // 当前目录变化时重新拉取
  useEffect(() => {
    if (sideTab === "cloud") void loadCloudFiles();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [sideTab, pickerFolderStack]);

  async function loadCloudFiles() {
    setPickerBusy(true);
    try {
      const currentFolderId = pickerFolderStack.length ? pickerFolderStack[pickerFolderStack.length - 1].id : null;
      const folderQuery = currentFolderId !== null ? `?folder_id=${currentFolderId}` : "";
      const parentQuery = currentFolderId !== null ? `?parent_id=${currentFolderId}` : "";
      const [r, fs] = await Promise.all([
        api.get<CloudFile[]>(`/cloud-files${folderQuery}`),
        api.get<CloudFolder[]>(`/cloud-folders${parentQuery}`),
      ]);
      setPickerFiles(r ?? []);
      setPickerFolders(fs ?? []);
    } catch {
      setPickerFiles([]);
      setPickerFolders([]);
    } finally {
      setPickerBusy(false);
    }
  }

  function enterPickerFolder(fd: CloudFolder) {
    setPickerFolderStack((prev) => [...prev, fd]);
    setPickerSel([]);
  }

  function leavePickerFolder() {
    setPickerFolderStack((prev) => prev.slice(0, -1));
    setPickerSel([]);
  }

  function jumpPickerFolder(idx: number) {
    setPickerFolderStack((prev) => prev.slice(0, idx + 1));
    setPickerSel([]);
  }

  function validate(): boolean {
    setError("");
    if (to.length === 0) {
      setError(t("compose.to_required"));
      return false;
    }
    return true;
  }

  // 发送前同步通讯录:检查每个收件人邮箱是否已在通讯录,缺失则创建(失败不阻断发送)
  async function syncContacts(list: Recipient[]): Promise<number> {
    const emails = new Set<string>();
    let page = 1;
    for (;;) {
      const r = await api.get<{ items: { email: string }[] }>(`/contacts?page=${page}&size=200`);
      (r.items ?? []).forEach((c) => emails.add(c.email.toLowerCase()));
      if ((r.items?.length ?? 0) < 200) break;
      page++;
    }
    let created = 0;
    for (const rc of list) {
      if (emails.has(rc.email.toLowerCase())) continue;
      try {
        await api.post("/contacts", { email: rc.email, name: rc.name || "" });
        created++;
        emails.add(rc.email.toLowerCase());
      } catch {
        /* 单条失败不阻断 */
      }
    }
    return created;
  }

  // 附件总量(合计上限从 /limits 获取;空间附件后端另行限制)
  const attachTotal = files.reduce((n, f) => n + f.file.size, 0);
  const attachOver = attachTotal > maxAttachBytes;

  function addFiles(list: FileList | null) {
    if (!list || list.length === 0) return;
    const arr = Array.from(list);
    if (arr.length + files.length > 10) {
      setError(t("compose.max_files"));
      return;
    }
    const total = arr.reduce((n, f) => n + f.size, 0);
    const existing = files.reduce((n, f) => n + f.file.size, 0);
    if (total > maxAttachBytes || existing + total > maxAttachBytes) {
      setError(t("compose.max_size").replace("{max}", formatSize(maxAttachBytes)));
      return;
    }
    setFiles((prev) => [
      ...prev,
      ...arr.map((f, i) => ({ id: Date.now() + i, file: f })),
    ]);
    setError("");
  }

  // 上传到邮箱空间并作为空间附件添加(multipart 提交,不能用 api.post 的 JSON 通道)
  async function uploadToSpace(file: File) {
    setPickerBusy(true);
    setError("");
    try {
      const currentFolderId = pickerFolderStack.length ? pickerFolderStack[pickerFolderStack.length - 1].id : null;
      const form = new FormData();
      form.append("file", file, file.name);
      if (currentFolderId !== null) form.append("folder_id", String(currentFolderId));
      const r = await api.postForm<{ id: number; filename: string; size_bytes: number; expires_at: string }>("/cloud-files", form);
      const cf: CloudFile = {
        id: r.id,
        filename: r.filename,
        content_type: file.type || "application/octet-stream",
        size_bytes: r.size_bytes,
        expires_at: r.expires_at,
        download_count: 0,
        created_at: new Date().toISOString(),
        updated_at: new Date().toISOString(),
      };
      setCloudAtts((prev) => (prev.some((p) => p.id === cf.id) ? prev : [...prev, cf]));
      if (sideTab === "cloud") void loadCloudFiles();
      toast(t("compose.cloud_uploaded"));
    } catch (e) {
      setError(e instanceof Error ? e.message : t("compose.cloud_failed"));
    } finally {
      setPickerBusy(false);
    }
  }

  // 插入本地图片(转 data URL 内嵌正文);SVG 可含脚本,禁止插入
  function insertImageFile(file: File) {
    if (!file.type.startsWith("image/") || file.type === "image/svg+xml") {
      toast(t("compose.insert_image_only"));
      return;
    }
    const reader = new FileReader();
    reader.onload = () => {
      edRef.current?.insertImage(String(reader.result), file.name);
    };
    reader.readAsDataURL(file);
  }

  // 截图:Screen Capture API 抓取一帧插入正文
  async function takeScreenshot() {
    try {
      if (!navigator.mediaDevices?.getDisplayMedia) throw new Error("unsupported");
      const stream = await navigator.mediaDevices.getDisplayMedia({ video: true });
      const video = document.createElement("video");
      video.srcObject = stream;
      await new Promise<void>((resolve) => { video.onloadedmetadata = () => resolve(); });
      await video.play();
      const canvas = document.createElement("canvas");
      canvas.width = video.videoWidth;
      canvas.height = video.videoHeight;
      canvas.getContext("2d")?.drawImage(video, 0, 0);
      stream.getTracks().forEach((tr) => tr.stop());
      edRef.current?.insertImage(canvas.toDataURL("image/png"), t("compose.insert_screenshot"));
    } catch {
      toast(t("compose.screenshot_failed"));
    }
  }

  async function send() {
    // 防重复提交:进入即占用 busy(连点按钮/Ctrl+Enter 不会并发发出多封)
    if (busy !== "") return;
    setBusy("send");
    // 未回车的输入残片先提交为标签
    toRef.current?.commitDraft();
    ccRef.current?.commitDraft();
    bccRef.current?.commitDraft();
    if (!validate()) {
      setBusy("");
      return;
    }
    if (attachOver) {
      setError(t("compose.max_size").replace("{max}", formatSize(maxAttachBytes)));
      setBusy("");
      return;
    }
    // 定时发送时间必须晚于当前时间
    if (sendAt && new Date(sendAt).getTime() <= Date.now()) {
      setError(t("compose.schedule_past"));
      setBusy("");
      return;
    }
    // 邮件追踪仅对 HTML 邮件生效
    if (track && !bodyHtml) {
      toast(t("compose.tracking_no_html"));
    }
    // 发送前同步通讯录(缺失邮箱自动创建)
    try {
      const n = await syncContacts([...to, ...cc, ...bcc]);
      if (n > 0) toast(t("compose.contacts_created").replace("{n}", String(n)));
    } catch {
      /* 同步失败不阻断发送 */
    }
    try {
      const form = new FormData();
      form.append("to", to.map((r) => r.email).join(","));
      if (cc.length > 0) form.append("cc", cc.map((r) => r.email).join(","));
      if (bcc.length > 0) form.append("bcc", bcc.map((r) => r.email).join(","));
      if (from && identities.length > 1) form.append("from", from);
      form.append("subject", subject);
      // 签名:追加到正文尾部(纯文本/富文本各自拼装)
      const sig = signatures.find((s) => s.id === activeSig);
      let text = bodyText;
      let html = bodyHtml;
      if (sig) {
        if (html) {
          html = `${html}<br/><br/>${sig.html}`;
        } else {
          text = `${text}\n\n${sigPlainText(sig.html)}`;
        }
      }
      // 提交前兜底净化:签名/正文可能含粘贴进入的可疑 HTML(事件属性、危险协议链接)
      if (html) html = sanitizeHtml(html);
      form.append("body", text);
      if (html) form.append("html", html);
      if (receipt) form.append("receipt", "1");
      if (priority) form.append("priority", "1");
      if (separate) form.append("separate", "1");
      if (track && html) form.append("track", "1");
      if (inReplyTo) form.append("in_reply_to", inReplyTo);
      if (sendAt) form.append("send_at", new Date(sendAt).toISOString());
      if (cloudAtts.length > 0) form.append("cloud_ids", cloudAtts.map((c) => c.id).join(","));
      if (mentions.length > 0) form.append("mentions", mentions.join(","));
      files.forEach((f) => form.append("files", f.file, f.file.name));
      const res = await api.postForm<{ status: string; undo_seconds?: number; outbox_ids?: number[] }>("/send", form);
      if (res.status === "scheduled") {
        setError("");
        setBusy("");
        onSent(to.map((r) => r.email));
        return; // 定时发送:不清理草稿,直接关闭
      }
      // 草稿发送成功后清理草稿(移垃圾箱再永久删除);失败不阻断发送结果
      if (draftId) {
        try {
          await api.del(`/mails/${draftId}`);
        } catch {}
      }
      // 撤销窗口开启:显示撤销条,不立即关闭
      if (res.undo_seconds && res.undo_seconds > 0 && res.outbox_ids?.length) {
        const deadline = Date.now() + res.undo_seconds * 1000;
        setUndo({ deadline, ids: res.outbox_ids });
        setUndoLeft(res.undo_seconds);
        if (undoTimer.current) clearInterval(undoTimer.current);
        undoTimer.current = setInterval(() => {
          const left = Math.max(0, Math.ceil((deadline - Date.now()) / 1000));
          setUndoLeft(left);
          if (left <= 0) {
            if (undoTimer.current) clearInterval(undoTimer.current);
            setUndo(null);
            onSent(to.map((r) => r.email));
          }
        }, 500);
        return;
      }
      onSent(to.map((r) => r.email));
    } catch (err) {
      setError(err instanceof Error ? err.message : t("compose.send_failed"));
      setBusy("");
    }
  }

  // 展开/收起 @成员选择器:收件人(to/cc)含邮件群地址时可用
  async function toggleMentionPanel() {
    if (mentionOpen) { setMentionOpen(false); return; }
    const addrs = [...to, ...cc].map((r) => r.email.toLowerCase());
    try {
      const lists = await api.get<MailList[]>("/mail-lists");
      const hit = lists?.find((l) => addrs.includes(l.address.toLowerCase()));
      if (!hit) { toast(t("compose.mention_no_group")); return; }
      const ms = await api.get<MailListMember[]>(`/mail-lists/${hit.id}/members`);
      setMentionList({ id: hit.id, name: hit.name || hit.address, members: ms ?? [] });
      setMentionQ("");
      setMentionOpen(true);
    } catch { toast(t("compose.mention_failed")); }
  }

  // 选中成员:正文插入 @昵称,并记录到 mentions(发送时写入 X-Mawt-Mentions 头)
  function pickMention(m: MailListMember) {
    const name = m.nickname || m.address;
    edRef.current?.insertText(`@${name} `);
    setMentions((prev) => (prev.includes(m.address) ? prev : [...prev, m.address]));
    setMentionOpen(false);
  }

  // 撤销发送:取消全部待发任务(后端同步删除 Sent 副本),关闭写信窗口并刷新列表
  async function undoSend() {
    if (!undo || busy !== "") return;
    setBusy("send");
    try {
      await Promise.all(undo.ids.map((id) => api.del(`/outbox/${id}`)));
      if (undoTimer.current) clearInterval(undoTimer.current);
      setUndo(null);
      toast(t("compose.undo_sent"));
      onSent([]);
    } catch (e) {
      setError(e instanceof Error ? e.message : t("compose.send_failed"));
      setBusy("");
    }
  }

  // 应用模板:填充主题与正文(替换当前内容)
  function applyTemplate(tpl: { subject: string; body: string; html?: string }) {
    setSubject(tpl.subject || subject);
    setBodyText(tpl.body || "");
    setBodyHtml(tpl.html || "");
    setSideTab("");
    toast(t("compose.template_applied"));
  }

  // 保存当前邮件为模板:打开模板管理弹窗并预填(替代原生 prompt)
  function saveAsTemplate() {
    setSideTab("");
    setTplMgrPrefill({ name: "", subject, body: bodyText, html: bodyHtml });
    setTplMgrOpen(true);
  }

  // 删除个人模板(面板列表 hover 操作,直接删除)
  async function deleteTemplate(id: number) {
    try {
      await api.del(`/templates/${id}`);
      setTemplates((prev) => prev.filter((x) => x.id !== id));
      toast(t("compose.tpl_deleted"));
    } catch (e) {
      setError(e instanceof Error ? e.message : t("compose.send_failed"));
    }
  }

  // 始终已读回执:仅持久化默认值到 prefs,不联动本封「请求已读回执」的勾选状态
  function toggleAlwaysReceipt(v: boolean) {
    setAlwaysReceipt(v);
    api.put("/prefs", { always_receipt: v }).catch(() => {});
  }


  async function saveDraft() {
    setError("");
    setBusy("draft");
    try {
      const payload = {
        to: to.map((r) => r.email),
        cc: cc.map((r) => r.email),
        bcc: bcc.map((r) => r.email),
        subject,
        body: bodyText,
        // 兜底净化:草稿正文可能含粘贴进入的可疑 HTML
        html: bodyHtml ? sanitizeHtml(bodyHtml) : bodyHtml,
      };
      if (draftId) {
        await api.put(`/drafts/${draftId}`, payload);
      } else {
        await api.post(`/drafts`, payload);
      }
      toast(t("compose.draft_saved"));
      onDraftSaved();
    } catch (err) {
      setError(err instanceof Error ? err.message : t("compose.draft_failed"));
      setBusy("");
    }
  }

  // 邮箱空间选择器:当前页签过滤后的文件
  const pickerFiltered = pickerTab === "all" ? pickerFiles : pickerFiles.filter((f) => cloudCategory(f) === pickerTab);
  const pickerCats: { key: string; label: string }[] = [
    { key: "all", label: t("compose.cloud_cat_all") },
    { key: "doc", label: t("compose.cloud_cat_doc") },
    { key: "image", label: t("compose.cloud_cat_image") },
    { key: "music", label: t("compose.cloud_cat_music") },
    { key: "video", label: t("compose.cloud_cat_video") },
    { key: "archive", label: t("compose.cloud_cat_archive") },
    { key: "other", label: t("compose.cloud_cat_other") },
  ];

  function attachSelected() {
    setCloudAtts((prev) => {
      const add = pickerFiles.filter((f) => pickerSel.includes(f.id) && !prev.some((p) => p.id === f.id));
      if (add.length > 0) toast(t("compose.cloud_attached").replace("{n}", String(add.length)));
      return [...prev, ...add];
    });
    setPickerSel([]);
    setSideTab("");
  }

  // 工具栏按钮统一样式
  const tbBtn = "inline-flex items-center gap-1 rounded-md px-2 py-1.5 text-xs text-ink-300 transition-colors hover:bg-ink-850 hover:text-ink-100 cursor-pointer";

  // 浏览器后退:关闭写信窗口(不离开应用,占位条目已在历史栈中)
  useModalBack(onClose);
  // 写信窗口 + 右侧面板整体拖动(仅标题栏按下拖动,正文/错误提示可正常划选复制)+ 四边四角缩放
  const dlg = useDragResize({ minW: 520, minH: 360 });

  // 发件邮箱按钮上的展示文本(有显示名时作「名称 <邮箱>」;身份尚未拉取完时退回占位文案)
  const fromIdentity = identities.find((x) => x.email === from);
  const fromLabel = fromIdentity
    ? fromIdentity.display_name
      ? `${fromIdentity.display_name} <${fromIdentity.email}>`
      : fromIdentity.email
    : from || t("compose.from_ph");

  if (minimized) {
    const recipientCount = to.length + cc.length + bcc.length;
    return (
      <div className="fixed bottom-4 right-4 z-[60] flex max-w-xs items-center gap-2 rounded-lg border border-ink-700 bg-ink-900 px-3 py-2 shadow-lg">
        <button
          onClick={() => setMinimized(false)}
          title={t("compose.restore")}
          className="shrink-0 rounded p-1 text-ink-400 transition-colors hover:bg-ink-800 hover:text-ink-100 cursor-pointer"
        >
          <Maximize2 className="size-4" />
        </button>
        <button
          onClick={() => setMinimized(false)}
          className="min-w-0 flex-1 truncate text-left text-xs text-ink-200 hover:text-ink-100 cursor-pointer"
        >
          {subject || t("compose.minimized_title")}
        </button>
        {recipientCount > 0 && (
          <span className="shrink-0 text-[10px] text-ink-500">
            {t("compose.recipients_count").replace("{n}", String(recipientCount))}
          </span>
        )}
        <button
          onClick={onClose}
          title={t("common.close")}
          className="shrink-0 rounded p-1 text-ink-400 transition-colors hover:bg-ink-800 hover:text-ink-100 cursor-pointer"
        >
          <X className="size-3.5" />
        </button>
      </div>
    );
  }
  return (
    <div
      className={cn(
        "fixed inset-0 z-50 flex bg-black/50",
        maximized ? "items-center justify-center p-0" : "items-end justify-center p-0 sm:items-center sm:p-6"
      )}
      onKeyDown={(e) => {
        // Ctrl+Enter 快捷发送(与底栏提示文案一致)
        if ((e.ctrlKey || e.metaKey) && e.key === "Enter" && busy === "") {
          e.preventDefault();
          void send();
        }
      }}
    >
      {/* 写信窗口:一体式卡片(对标网易邮箱大师——标题栏贯通全宽,其下再分左右两栏,
          右侧通讯录/模板/邮箱空间与主体同属一个窗口,不再是并排的两张卡片);整体可拖动/缩放 */}
      <div
        ref={dlg.ref}
        className={cn(
          "relative flex h-full w-full flex-col overflow-hidden rounded-t-xl border border-ink-700 bg-ink-900",
          maximized
            ? "max-h-none rounded-none"
            : "sm:h-[600px] sm:max-h-[88vh] sm:rounded-xl",
          maximized ? "" : sideTab === "" ? "sm:w-[720px]" : "sm:w-[1100px]"
        )}
        style={maximized ? undefined : dlg.style}
      >
        {/* 标题行(贯通全宽,兼作拖动把手):标题 + 发件邮箱 + 邮件跟踪 + 更多 + 收起右侧栏 + 关闭 */}
        <div {...dlg.handleProps} className={cn(dlg.handleProps.className, "flex shrink-0 items-center gap-2 border-b border-ink-700 px-4 py-2")}>
          <h2 className="shrink-0 text-sm font-semibold text-ink-100">
            {forwardOf ? t("compose.forward") : draftId ? t("compose.edit_draft") : t("compose.new")}
          </h2>
          {/* 发件邮箱选择器(紧跟标题靠左,对标网易写信头部的发件人;
              自定义下拉面板而非原生 select——后者展开项由系统绘制,无法去掉蓝底高亮与设计令牌对齐) */}
          <div className="relative mr-auto min-w-0">
            <button
              onClick={() => setFromOpen((v) => !v)}
              title={t("compose.from_ph")}
              className={cn(
                "flex max-w-64 items-center gap-1.5 rounded-lg border px-2.5 py-1 text-xs transition-colors cursor-pointer",
                fromOpen
                  ? "border-accent-500 bg-ink-850 text-ink-100"
                  : "border-ink-700 bg-ink-950 text-ink-200 hover:border-ink-600 hover:bg-ink-850"
              )}
            >
              <span className="truncate">{fromLabel}</span>
              <ChevronDown className={cn("size-3.5 shrink-0 text-ink-400 transition-transform", fromOpen && "rotate-180")} />
            </button>
            {fromOpen && (
              <>
                <div className="fixed inset-0 z-30" onClick={() => setFromOpen(false)} />
                <div className="absolute left-0 top-full z-40 mt-1 max-h-72 w-72 overflow-y-auto rounded-lg border border-ink-700 bg-ink-900 py-1 shadow-xl">
                  {identities.length === 0 ? (
                    <div className="px-3 py-2 text-xs text-ink-500">{t("compose.from_ph")}</div>
                  ) : (
                    identities.map((id) => (
                      <button
                        key={id.email}
                        onClick={() => { setFrom(id.email); setFromOpen(false); }}
                        className={cn(
                          "flex w-full items-center gap-2 px-3 py-1.5 text-left transition-colors hover:bg-ink-850 cursor-pointer",
                          id.email === from && "bg-ink-850"
                        )}
                      >
                        <span className="min-w-0 flex-1">
                          {id.display_name && <span className="block truncate text-xs text-ink-100">{id.display_name}</span>}
                          <span className={cn("block truncate", id.display_name ? "text-[11px] text-ink-400" : "text-xs text-ink-100")}>
                            {id.email}
                          </span>
                        </span>
                        {id.email === from && <Check className="size-3.5 shrink-0 text-accent-400" />}
                      </button>
                    ))
                  )}
                </div>
              </>
            )}
          </div>
          {/* 邮件追踪开关(更多图标左侧) */}
          <div className="flex items-center gap-1.5" title={t("compose.tracking_hint")}>
            <Switch checked={track} onChange={setTrack} />
            <span className="text-[11px] text-ink-400">{t("compose.tracking")}</span>
          </div>
          {/* 定时发送 */}
          <div className="relative">
            <button
              onClick={() => setShowSchedule((v) => !v)}
              title={t("compose.schedule_title")}
              className={cn(
                "rounded-lg p-1.5 text-ink-400 transition-colors hover:bg-ink-850 hover:text-ink-100 cursor-pointer",
                showSchedule && "bg-ink-850 text-ink-100"
              )}
            >
              <Clock className="size-4.5" />
            </button>
            {showSchedule && (
              <>
                <div className="fixed inset-0 z-30" onClick={() => setShowSchedule(false)} />
                <div className="absolute right-0 top-full z-40 mt-1 w-64 rounded-lg border border-ink-700 bg-ink-900 p-3 shadow-xl">
                  <div className="mb-2 text-[11px] text-ink-400">{t("compose.schedule_hint")}</div>
                  <Input
                    type="datetime-local"
                    value={sendAt}
                    onChange={(e) => setSendAt(e.target.value)}
                    className="text-xs"
                  />
                  <div className="mt-2 flex gap-2">
                    <Button size="sm" onClick={() => { setShowSchedule(false); setSendAt(""); }} variant="outline">{t("compose.schedule_clear")}</Button>
                    <Button size="sm" onClick={() => setShowSchedule(false)}>{t("compose.schedule_ok")}</Button>
                  </div>
                </div>
              </>
            )}
          </div>
          {/* 更多:已读回执/始终已读回执/紧急 */}
          <div className="relative">
            <button
              onClick={() => setHeaderMoreOpen((v) => !v)}
              title={t("compose.more")}
              className={cn(
                "rounded-lg p-1.5 text-ink-400 transition-colors hover:bg-ink-850 hover:text-ink-100 cursor-pointer",
                headerMoreOpen && "bg-ink-850 text-ink-100"
              )}
            >
              <MoreHorizontal className="size-4.5" />
            </button>
            {headerMoreOpen && (
              <>
                <div className="fixed inset-0 z-30" onClick={() => setHeaderMoreOpen(false)} />
                <div className="absolute right-0 top-full z-40 mt-1 w-60 rounded-lg border border-ink-700 bg-ink-900 py-1 shadow-xl">
                  <label className="flex items-center gap-2 px-3 py-1.5 text-xs text-ink-200 cursor-pointer select-none">
                    <input type="checkbox" checked={receipt} onChange={(e) => setReceipt(e.target.checked)} className="size-3.5 accent-accent-500" />
                    {t("compose.receipt")}
                  </label>
                  <label className="flex items-center gap-2 px-3 py-1.5 text-xs text-ink-200 cursor-pointer select-none" title={t("compose.always_receipt_hint")}>
                    <input type="checkbox" checked={alwaysReceipt} onChange={(e) => toggleAlwaysReceipt(e.target.checked)} className="size-3.5 accent-accent-500" />
                    {t("compose.always_receipt")}
                  </label>
                  <label className="flex items-center gap-2 px-3 py-1.5 text-xs text-ink-200 cursor-pointer select-none">
                    <input type="checkbox" checked={priority} onChange={(e) => setPriority(e.target.checked)} className="size-3.5 accent-accent-500" />
                    {t("compose.urgent")}
                  </label>
                </div>
              </>
            )}
          </div>
          {/* 收起右侧栏(对标网易标题栏的 ≫;右侧栏自身不再带关闭按钮,保持一体观感) */}
          {sideTab !== "" && (
            <button
              onClick={() => { setSideTab(""); setPickerSel([]); }}
              title={t("common.close")}
              className="rounded-lg p-1.5 text-ink-400 transition-colors hover:bg-ink-850 hover:text-ink-100 cursor-pointer"
            >
              <ChevronsRight className="size-4.5" />
            </button>
          )}
          <button
            onClick={() => setMinimized(true)}
            title={t("compose.minimize")}
            className="rounded-lg p-1.5 text-ink-400 transition-colors hover:bg-ink-850 hover:text-ink-100 cursor-pointer"
          >
            <Minus className="size-4.5" />
          </button>
          <button
            onClick={() => setMaximized((v) => !v)}
            title={maximized ? t("compose.restore") : t("compose.maximize")}
            className="rounded-lg p-1.5 text-ink-400 transition-colors hover:bg-ink-850 hover:text-ink-100 cursor-pointer"
          >
            {maximized ? <Minimize2 className="size-4.5" /> : <Maximize2 className="size-4.5" />}
          </button>
          <button
            onClick={onClose}
            title={t("common.close")}
            className="rounded-lg p-1.5 text-ink-400 transition-colors hover:bg-ink-850 hover:text-ink-100 cursor-pointer"
          >
            <X className="size-4.5" />
          </button>
        </div>

        {/* 标题栏下分两栏:左=写信主体,右=通讯录/模板/邮箱空间(仅一条分隔线,无独立边框圆角) */}
        <div className="flex min-h-0 flex-1">
        <div className="flex min-w-0 flex-1 flex-col">

        {/* 收件人/主题 */}
        <div className="space-y-2 border-b border-ink-700 px-4 py-3">
          {/* 收件人行:标签输入 + 抄送/密送/通讯录按钮 */}
          <div className="flex items-center gap-2">
            <span className="w-12 shrink-0 text-right text-xs text-ink-400">{t("compose.to")}</span>
            <div className="relative min-w-0 flex-1">
              <RecipientInput
                ref={toRef}
                recipients={to}
                onChange={setTo}
                placeholder={t("compose.placeholder_to")}
                suggest={suggestContacts}
                autoFocus
              />
            </div>
            <div className="flex shrink-0 items-center gap-0.5">
              <button
                onClick={() => { if (!separate) setShowCc((v) => !v); }}
                title={t("compose.cc")}
                className={cn(tbBtn, showCc && !separate && "bg-ink-850 text-ink-100", separate && "opacity-40")}
              >
                {t("compose.cc")}
              </button>
              <button
                onClick={() => { if (!separate) setShowBcc((v) => !v); }}
                title={t("compose.bcc")}
                className={cn(tbBtn, showBcc && !separate && "bg-ink-850 text-ink-100", separate && "opacity-40")}
              >
                {t("compose.bcc")}
              </button>
              <button
                onClick={() => {
                  setSeparate((v) => {
                    const next = !v;
                    if (next) {
                      setShowCc(false);
                      setShowBcc(false);
                      setCc([]);
                      setBcc([]);
                    }
                    return next;
                  });
                }}
                title={t("compose.separate_hint")}
                className={cn(tbBtn, separate && "bg-ink-850 text-ink-100")}
              >
                {t("compose.separate")}
              </button>
              <button
                onClick={() => setSideTab((v) => (v === "contacts" ? "" : "contacts"))}
                title={t("compose.contacts")}
                className={cn(tbBtn, sideTab === "contacts" && "bg-ink-850 text-ink-100")}
              >
                <BookUser className="size-4" />
              </button>
            </div>
          </div>
          {showCc && !separate && (
            <div className="flex items-center gap-2">
              <span className="w-12 shrink-0 text-right text-xs text-ink-400">{t("compose.cc")}</span>
              <div className="relative min-w-0 flex-1">
                <RecipientInput ref={ccRef} recipients={cc} onChange={setCc} placeholder={t("compose.placeholder_cc")} suggest={suggestContacts} />
              </div>
            </div>
          )}
          {showBcc && !separate && (
            <div className="flex items-center gap-2">
              <span className="w-12 shrink-0 text-right text-xs text-ink-400">{t("compose.bcc")}</span>
              <div className="relative min-w-0 flex-1">
                <RecipientInput ref={bccRef} recipients={bcc} onChange={setBcc} placeholder={t("compose.placeholder_bcc")} suggest={suggestContacts} />
              </div>
            </div>
          )}
          {/* 群发收件人上限提示(limits.max_group_recipients,≥80% 时行内提醒) */}
          {maxGroupRecipients > 0 && (() => {
            const n = to.length + cc.length + bcc.length;
            if (n < maxGroupRecipients * 0.8) return null;
            return (
              <div className="flex items-center gap-1.5 pl-14 text-[11px] text-danger">
                <Users className="size-3.5 shrink-0" />
                <span>
                  {n >= maxGroupRecipients
                    ? t("compose.recipient_limit_hit").replace("{n}", String(maxGroupRecipients))
                    : t("compose.recipient_limit_near").replace("{n}", String(maxGroupRecipients)).replace("{m}", String(n))}
                </span>
              </div>
            );
          })()}
          <div className="flex items-center gap-2">
            <span className="w-12 shrink-0 text-right text-xs text-ink-400">{t("compose.subject")}</span>
            <Input value={subject} onChange={(e) => setSubject(e.target.value)} placeholder={t("compose.placeholder_subject")} />
          </div>
        </div>

        {/* 工具栏(附件/插入/模板/签名 ‖ 字体 字号 颜色 更多 撤销 重做) */}
        <div className="flex flex-wrap items-center gap-0.5 border-b border-ink-700 px-3 py-1.5">
          {/* 附件下拉:本地 / 邮箱空间 / 上传到空间 */}
          <div className="relative">
            <button onClick={() => setAttachMenuOpen((v) => !v)} className={tbBtn}>
              <Paperclip className="size-3.5" /> {t("compose.attach")} <ChevronDown className="size-3" />
            </button>
            {attachMenuOpen && (
              <>
                <div className="fixed inset-0 z-30" onClick={() => setAttachMenuOpen(false)} />
                <div className="absolute left-0 top-full z-40 mt-1 w-52 rounded-lg border border-ink-700 bg-ink-900 py-1 shadow-xl">
                  <button onClick={() => { fileInput.current?.click(); setAttachMenuOpen(false); }} className="flex w-full items-center gap-2 px-3 py-1.5 text-left text-xs text-ink-200 hover:bg-ink-850 cursor-pointer">
                    <Paperclip className="size-3.5 text-ink-400" /> {t("compose.attach_local")}
                  </button>
                  <button onClick={() => { setSideTab("cloud"); setAttachMenuOpen(false); }} className="flex w-full items-center gap-2 px-3 py-1.5 text-left text-xs text-ink-200 hover:bg-ink-850 cursor-pointer">
                    <FolderOpen className="size-3.5 text-ink-400" /> {t("compose.attach_space")}
                  </button>
                  <button onClick={() => { spaceUploadInput.current?.click(); setAttachMenuOpen(false); }} className="flex w-full items-center gap-2 px-3 py-1.5 text-left text-xs text-ink-200 hover:bg-ink-850 cursor-pointer">
                    <CloudUpload className="size-3.5 text-ink-400" /> {t("compose.attach_space_upload")}
                  </button>
                </div>
              </>
            )}
          </div>

          {/* 插入下拉:图片/截图/表格/链接/表情 */}
          <div className="relative">
            <button onClick={() => setInsertMenuOpen((v) => !v)} className={tbBtn}>
              <Plus className="size-3.5" /> {t("compose.insert")} <ChevronDown className="size-3" />
            </button>
            {insertMenuOpen && (
              <>
                <div className="fixed inset-0 z-30" onClick={() => setInsertMenuOpen(false)} />
                <div className="absolute left-0 top-full z-40 mt-1 w-40 rounded-lg border border-ink-700 bg-ink-900 py-1 shadow-xl">
                  <button onClick={() => { imageInput.current?.click(); setInsertMenuOpen(false); }} className="flex w-full items-center gap-2 px-3 py-1.5 text-left text-xs text-ink-200 hover:bg-ink-850 cursor-pointer">
                    <ImageIcon className="size-3.5 text-ink-400" /> {t("compose.insert_image")}
                  </button>
                  <button onClick={() => { setInsertMenuOpen(false); void takeScreenshot(); }} className="flex w-full items-center gap-2 px-3 py-1.5 text-left text-xs text-ink-200 hover:bg-ink-850 cursor-pointer">
                    <Camera className="size-3.5 text-ink-400" /> {t("compose.insert_screenshot")}
                  </button>
                  <button onClick={() => { edRef.current?.insertHtml(tableHtml()); setInsertMenuOpen(false); }} className="flex w-full items-center gap-2 px-3 py-1.5 text-left text-xs text-ink-200 hover:bg-ink-850 cursor-pointer">
                    <TableIcon className="size-3.5 text-ink-400" /> {t("compose.insert_table")}
                  </button>
                  <button onClick={() => { edRef.current?.openLink(); setInsertMenuOpen(false); }} className="flex w-full items-center gap-2 px-3 py-1.5 text-left text-xs text-ink-200 hover:bg-ink-850 cursor-pointer">
                    <Link2 className="size-3.5 text-ink-400" /> {t("compose.insert_link")}
                  </button>
                  <button onClick={() => { setInsertMenuOpen(false); setEmojiOpen((v) => !v); }} className="flex w-full items-center gap-2 px-3 py-1.5 text-left text-xs text-ink-200 hover:bg-ink-850 cursor-pointer">
                    <Smile className="size-3.5 text-ink-400" /> {t("compose.insert_emoji")}
                  </button>
                </div>
              </>
            )}
            {/* 表情面板 */}
            {emojiOpen && (
              <>
                <div className="fixed inset-0 z-30" onClick={() => setEmojiOpen(false)} />
                <div className="absolute left-0 top-full z-40 mt-1 grid w-64 grid-cols-8 gap-0.5 rounded-lg border border-ink-700 bg-ink-900 p-2 shadow-xl">
                  {EMOJIS.map((e) => (
                    <button
                      key={e}
                      onClick={() => { edRef.current?.insertText(e); setEmojiOpen(false); }}
                      className="rounded p-1 text-base hover:bg-ink-850 cursor-pointer"
                    >
                      {e}
                    </button>
                  ))}
                </div>
              </>
            )}
          </div>

          {/* 模板:右侧滑出面板 */}
          <button onClick={() => setSideTab((v) => (v === "tpl" ? "" : "tpl"))} className={cn(tbBtn, sideTab === "tpl" && "bg-ink-850 text-ink-100")}>
            <FileText className="size-3.5" /> {t("compose.templates")}
          </button>

          {/* 签名 */}
          <button onClick={() => setSigOpen(true)} className={tbBtn}>
            <PenLine className="size-3.5" /> {t("compose.signature")}
          </button>

          <span className="mx-1.5 h-4 w-px bg-ink-700" />

          {/* 字体/字号/颜色 */}
          <select
            title={t("compose.font_family")}
            defaultValue=""
            onChange={(e) => { if (e.target.value) edRef.current?.exec("fontName", e.target.value); }}
            className="max-w-28 rounded-md border border-transparent bg-transparent px-1 py-1.5 text-xs text-ink-300 outline-none hover:bg-ink-850 focus:border-accent-500 cursor-pointer"
          >
            <option value="">{t("compose.font_default")}</option>
            {FONT_FAMILIES.map((f) => (
              <option key={f} value={f}>{f}</option>
            ))}
          </select>
          <select
            title={t("compose.font_size")}
            defaultValue="14"
            onChange={(e) => edRef.current?.setFontSizePx(Number(e.target.value))}
            className="w-16 rounded-md border border-transparent bg-transparent px-1 py-1.5 text-xs text-ink-300 outline-none hover:bg-ink-850 focus:border-accent-500 cursor-pointer"
          >
            {FONT_SIZES.map((s) => (
              <option key={s} value={s}>{s}px</option>
            ))}
          </select>
          <div className="relative">
            <button onClick={() => setColorOpen((v) => !v)} title={t("compose.font_color")} className={tbBtn}>
              <span className="text-xs font-semibold">A</span>
              <span className="h-0.5 w-3.5 bg-accent-500" />
            </button>
            {colorOpen && (
              <>
                <div className="fixed inset-0 z-30" onClick={() => setColorOpen(false)} />
                <div className="absolute left-0 top-full z-40 mt-1 flex gap-1 rounded-lg border border-ink-700 bg-ink-900 p-2 shadow-xl">
                  {FONT_COLORS.map((c) => (
                    <button
                      key={c}
                      onClick={() => { edRef.current?.exec("foreColor", c); setColorOpen(false); }}
                      className="size-5 rounded border border-ink-600 cursor-pointer"
                      style={{ background: c }}
                    />
                  ))}
                </div>
              </>
            )}
          </div>

          {/* @成员(邮件群):收件人含群地址时可用;选中插入正文并记录提醒 */}
          <div className="relative">
            <button onClick={() => void toggleMentionPanel()} title={t("compose.mention")} className={cn(tbBtn, "relative", mentions.length > 0 && "text-accent-400")}>
              <AtSign className="size-3.5" />
              {mentions.length > 0 && (
                <span className="absolute -right-0.5 -top-0.5 flex size-3.5 items-center justify-center rounded-full bg-accent-500 text-[8px] font-bold text-on-accent">
                  {mentions.length}
                </span>
              )}
            </button>
            {mentionOpen && mentionList && (
              <>
                <div className="fixed inset-0 z-30" onClick={() => setMentionOpen(false)} />
                <div className="absolute left-0 top-full z-40 mt-1 w-60 rounded-lg border border-ink-700 bg-ink-900 py-1 shadow-xl">
                  <div className="px-3 pb-1 pt-2 text-[10px] text-ink-500">
                    {t("compose.mention_hint").replace("{group}", mentionList.name)}
                  </div>
                  <div className="px-2 pb-1">
                    <Input value={mentionQ} onChange={(e) => setMentionQ(e.target.value)} placeholder={t("compose.mention_search")} className="py-1 text-xs" autoFocus />
                  </div>
                  <div className="max-h-48 overflow-y-auto">
                    {(() => {
                      const q = mentionQ.trim().toLowerCase();
                      const ms = q ? mentionList.members.filter((m) => m.address.toLowerCase().includes(q) || (m.nickname || "").toLowerCase().includes(q)) : mentionList.members;
                      if (ms.length === 0) return <div className="px-3 py-4 text-center text-[11px] text-ink-500">{t("contacts.members_empty")}</div>;
                      return ms.map((m) => (
                        <button key={m.id} onClick={() => pickMention(m)}
                          className="flex w-full items-center gap-2 px-3 py-1.5 text-left text-xs text-ink-200 hover:bg-ink-850 cursor-pointer">
                          <AtSign className="size-3 shrink-0 text-accent-400" />
                          <span className="min-w-0 flex-1 truncate">{m.nickname || m.address}</span>
                          {mentions.includes(m.address) && <Check className="size-3 shrink-0 text-accent-400" />}
                        </button>
                      ));
                    })()}
                  </div>
                </div>
              </>
            )}
          </div>

          {/* 更多:常规格式(加粗/斜体/标题/列表等) */}
          <div className="relative">
            <button onClick={() => setMoreOpen((v) => !v)} className={tbBtn}>
              {t("compose.more")} <ChevronDown className="size-3" />
            </button>
            {moreOpen && (
              <>
                <div className="fixed inset-0 z-30" onClick={() => setMoreOpen(false)} />
                <div className="absolute left-0 top-full z-40 mt-1 w-40 rounded-lg border border-ink-700 bg-ink-900 py-1 shadow-xl">
                  {([
                    [<Bold key="b" className="size-3.5" />, t("compose.bold"), () => edRef.current?.exec("bold")],
                    [<Italic key="i" className="size-3.5" />, t("compose.italic"), () => edRef.current?.exec("italic")],
                    [<Underline key="u" className="size-3.5" />, t("compose.underline"), () => edRef.current?.exec("underline")],
                    [<Strikethrough key="s" className="size-3.5" />, t("compose.strike"), () => edRef.current?.exec("strikeThrough")],
                    [<Heading2 key="h" className="size-3.5" />, t("compose.heading"), () => edRef.current?.exec("formatBlock", "h2")],
                    [<List key="ul" className="size-3.5" />, t("compose.ul"), () => edRef.current?.exec("insertUnorderedList")],
                    [<ListOrdered key="ol" className="size-3.5" />, t("compose.ol"), () => edRef.current?.exec("insertOrderedList")],
                    [<Eraser key="e" className="size-3.5" />, t("compose.clear_format"), () => edRef.current?.exec("removeFormat")],
                  ] as [React.ReactNode, string, () => void][]).map(([icon, label, fn]) => (
                    <button key={label} onClick={() => { fn(); setMoreOpen(false); }} className="flex w-full items-center gap-2 px-3 py-1.5 text-left text-xs text-ink-200 hover:bg-ink-850 cursor-pointer">
                      <span className="text-ink-400">{icon}</span> {label}
                    </button>
                  ))}
                </div>
              </>
            )}
          </div>

          {/* 撤销/重做 */}
          <button onClick={() => edRef.current?.exec("undo")} title={t("compose.undo")} className={tbBtn}>
            <Undo2 className="size-3.5" />
          </button>
          <button onClick={() => edRef.current?.exec("redo")} title={t("compose.redo")} className={tbBtn}>
            <Redo2 className="size-3.5" />
          </button>
        </div>

        {/* 隐藏文件输入:顺序=本地附件/空间上传/插入图片(测试依赖首个为本地附件) */}
        <input
          ref={fileInput}
          type="file"
          multiple
          className="hidden"
          onChange={(e) => { addFiles(e.target.files); e.target.value = ""; }}
        />
        <input
          ref={spaceUploadInput}
          type="file"
          className="hidden"
          onChange={(e) => { const f = e.target.files?.[0]; if (f) void uploadToSpace(f); e.target.value = ""; }}
        />
        <input
          ref={imageInput}
          type="file"
          accept="image/*"
          className="hidden"
          onChange={(e) => { const f = e.target.files?.[0]; if (f) insertImageFile(f); e.target.value = ""; }}
        />

        {/* 附件区(本地 + 邮箱空间,支持拖拽) */}
        {(files.length > 0 || cloudAtts.length > 0 || attachOver) && (
          <div
            onDragOver={(e) => e.preventDefault()}
            onDrop={(e) => { e.preventDefault(); addFiles(e.dataTransfer.files); }}
            className="border-b border-ink-700 px-4 py-2"
          >
            <div className="flex flex-wrap items-center gap-2">
              {files.map((f) => (
                <span key={f.id} className="inline-flex items-center gap-1.5 rounded-lg border border-ink-700 bg-ink-850 px-2.5 py-1.5 text-xs text-ink-200">
                  <Paperclip className="size-3.5 text-accent-400" />
                  <span className="max-w-40 truncate">{f.file.name}</span>
                  <span className="text-ink-500">{formatSize(f.file.size)}</span>
                  <button onClick={() => setFiles((prev) => prev.filter((x) => x.id !== f.id))} className="ml-0.5 text-ink-400 hover:text-danger cursor-pointer">
                    <X className="size-3.5" />
                  </button>
                </span>
              ))}
              {cloudAtts.map((c) => (
                <span key={c.id} className="inline-flex items-center gap-1.5 rounded-lg border border-accent-500/40 bg-ink-850 px-2.5 py-1.5 text-xs text-ink-200">
                  <FolderOpen className="size-3.5 text-accent-400" />
                  <span className="max-w-40 truncate">{c.filename}</span>
                  <span className="text-ink-500">{formatSize(c.size_bytes)}</span>
                  <span className="rounded bg-accent-500/15 px-1 text-[10px] text-accent-400">{t("compose.cloud_tag")}</span>
                  <button onClick={() => setCloudAtts((prev) => prev.filter((x) => x.id !== c.id))} className="ml-0.5 text-ink-400 hover:text-danger cursor-pointer">
                    <X className="size-3.5" />
                  </button>
                </span>
              ))}
            </div>
            <div className={cn("mt-1 text-[10px]", attachOver ? "text-danger" : "text-ink-500")}>
              {t("compose.attach_total").replace("{size}", formatSize(attachTotal))}
              {attachOver && ` · ${t("compose.max_size").replace("{max}", formatSize(maxAttachBytes))}`}
            </div>
          </div>
        )}

        {/* 富文本编辑器 */}
        <div className="flex min-h-0 flex-1 flex-col px-4 py-3">
          <RichEditor
            ref={edRef}
            initialHtml={initialHtml || initialBody}
            onChange={(html, text) => { setBodyHtml(html); setBodyText(text); }}
            fontSize={fontSize}
          />
        </div>

        {error && (
          <div className="mx-4 mb-2 rounded-lg border border-danger/20 bg-danger/10 px-3 py-2 text-xs text-danger">
            {error}
          </div>
        )}

        {/* 撤销发送条(undo send):倒计时内可撤销 */}
        {undo && (
          <div className="flex items-center gap-3 border-t border-accent-500/30 bg-accent-500/10 px-5 py-2.5">
            <span className="flex-1 text-xs text-ink-200">
              {t("compose.undo_hint").replace("{n}", String(undoLeft))}
            </span>
            <Button size="sm" variant="outline" onClick={() => void undoSend()} disabled={busy !== ""}>
              <Undo2 className="size-3.5" /> {t("compose.undo_send")}
            </Button>
          </div>
        )}

        {/* 底部操作栏:发送与保存草稿在右下角 */}
        <div className="flex shrink-0 items-center gap-2 border-t border-ink-700 px-4 py-2.5">
          <span className="mr-auto hidden text-[10px] text-ink-500 sm:block">{t("compose.send_enter")}</span>
          <Button variant="outline" size="sm" onClick={() => void saveDraft()} disabled={busy !== ""} title={t("compose.save_draft")}>
            {busy === "draft" ? <Spinner className="size-3.5 border-ink-600 border-t-accent-500" /> : <Save className="size-3.5" />}
            {t("compose.save_draft")}
          </Button>
          <Button onClick={() => void send()} disabled={busy !== ""} size="sm" className="min-w-16">
            {busy === "send" ? <Spinner className="size-3.5 border-white/30 border-t-white" /> : <Send className="size-3.5" />}
            {sendAt ? t("compose.schedule_send") : t("compose.send")}
          </Button>
        </div>
        {/* 左栏(写信主体)结束 */}
        </div>

      {/* 邮箱空间:同一窗口内的右栏(仅 border-l 分隔,不带独立圆角) */}
      {sideTab === "cloud" && (
        <SlidePanel
          title={t("compose.cloud_space")}
          onClose={() => { setSideTab(""); setPickerSel([]); }}
          width={380}
          className="max-sm:fixed max-sm:inset-y-0 max-sm:right-0 max-sm:z-[60] sm:static sm:h-full sm:shrink-0 sm:overflow-hidden"
          footer={
            <div className="flex items-center justify-between gap-2">
              <Button variant="outline" size="sm" onClick={() => spaceUploadInput.current?.click()} disabled={pickerBusy}>
                <CloudUpload className="size-3.5" /> {t("compose.cloud_upload_btn")}
              </Button>
              <Button size="sm" onClick={attachSelected} disabled={pickerSel.length === 0}>
                {t("compose.cloud_attach_n").replace("{n}", String(pickerSel.length))}
              </Button>
            </div>
          }
        >
          <div className="mb-2 flex items-center gap-2 text-xs">
            {pickerFolderStack.length > 0 && (
              <button
                onClick={leavePickerFolder}
                className="inline-flex shrink-0 items-center gap-0.5 rounded px-1.5 py-1 text-ink-300 hover:bg-ink-850 hover:text-ink-100 cursor-pointer"
                title={t("compose.cloud_up")}
              >
                <ChevronLeft className="size-3.5" />
                <span className="hidden sm:inline">{t("compose.cloud_up")}</span>
              </button>
            )}
            <div className="flex min-w-0 flex-1 items-center gap-1 text-ink-400">
              <button
                onClick={() => jumpPickerFolder(-1)}
                className={cn("cursor-pointer hover:text-ink-200", pickerFolderStack.length === 0 && "text-ink-200")}
              >
                {t("compose.cloud_root")}
              </button>
              {pickerFolderStack.map((fd, idx) => (
                <span key={fd.id} className="flex min-w-0 items-center gap-1">
                  <ChevronRight className="size-3 shrink-0" />
                  <button
                    onClick={() => jumpPickerFolder(idx)}
                    className={cn(
                      "truncate cursor-pointer hover:text-ink-200",
                      idx === pickerFolderStack.length - 1 ? "text-ink-200" : ""
                    )}
                  >
                    {fd.name}
                  </button>
                </span>
              ))}
            </div>
          </div>
          <div className="mb-3 flex flex-wrap gap-1">
            {pickerCats.map((c) => (
              <button
                key={c.key}
                onClick={() => setPickerTab(c.key)}
                className={cn(
                  "rounded-md px-2.5 py-1 text-xs cursor-pointer",
                  pickerTab === c.key ? "bg-accent-500 font-semibold text-on-accent" : "text-ink-300 hover:bg-ink-850"
                )}
              >
                {c.label}
              </button>
            ))}
          </div>
          {pickerBusy ? (
            <div className="flex justify-center py-10"><Spinner /></div>
          ) : pickerFolders.length === 0 && pickerFiltered.length === 0 ? (
            <div className="py-10 text-center text-xs text-ink-500">{t("compose.cloud_empty")}</div>
          ) : (
            <div className="space-y-1">
              {pickerFolders.map((fd) => (
                <button
                  key={`folder-${fd.id}`}
                  onClick={() => enterPickerFolder(fd)}
                  className="flex w-full items-center gap-2 rounded-lg border border-ink-700 px-3 py-2 text-left cursor-pointer hover:bg-ink-850"
                >
                  <Folder className="size-4 shrink-0 text-ink-400" />
                  <span className="min-w-0 flex-1 truncate text-xs text-ink-200">{fd.name}</span>
                  <ChevronRight className="size-3.5 shrink-0 text-ink-500" />
                </button>
              ))}
              {pickerFiltered.map((f) => {
                const sel = pickerSel.includes(f.id);
                return (
                  <button
                    key={f.id}
                    onClick={() => setPickerSel((prev) => (sel ? prev.filter((x) => x !== f.id) : [...prev, f.id]))}
                    className={cn(
                      "flex w-full items-center gap-2 rounded-lg border px-3 py-2 text-left cursor-pointer",
                      sel ? "border-accent-500 bg-accent-500/10" : "border-ink-700 hover:bg-ink-850"
                    )}
                  >
                    <span className={cn("flex size-4 shrink-0 items-center justify-center rounded border", sel ? "border-accent-500 bg-accent-500 text-on-accent" : "border-ink-600")}>
                      {sel ? "✓" : ""}
                    </span>
                    <span className="min-w-0 flex-1">
                      <span className="block truncate text-xs text-ink-200">{f.filename}</span>
                      <span className="block text-[10px] text-ink-500">{formatSize(f.size_bytes)}</span>
                    </span>
                  </button>
                );
              })}
            </div>
          )}
        </SlidePanel>
      )}

      {/* 右侧栏:与写信主体同属一个窗口(仅 border-l 作分隔线,无独立边框/圆角/关闭按钮,
          收起统一走标题栏的 ≫);顶部只留 通讯录/模板 文字页签(对标网易邮箱大师) */}
      {(sideTab === "contacts" || sideTab === "tpl") && (
        <div className="flex h-full w-full flex-col border-l border-ink-700 max-sm:fixed max-sm:inset-y-0 max-sm:right-0 max-sm:z-[60] max-sm:w-[340px] max-sm:bg-ink-900 sm:static sm:h-full sm:w-[380px] sm:shrink-0 sm:overflow-hidden">
          {/* 顶部页签:通讯录 / 模板 */}
          <div className="flex h-11 shrink-0 items-center gap-4 border-b border-ink-700 px-4">
            <button
              onClick={() => setSideTab("contacts")}
              className={cn("text-sm cursor-pointer", sideTab === "contacts" ? "font-semibold text-ink-100" : "text-ink-400 hover:text-ink-200")}
            >
              {t("compose.contacts")}
            </button>
            <button
              onClick={() => setSideTab("tpl")}
              className={cn("text-sm cursor-pointer", sideTab === "tpl" ? "font-semibold text-ink-100" : "text-ink-400 hover:text-ink-200")}
            >
              {t("compose.templates")}
            </button>
          </div>
          {sideTab === "contacts" ? (
            <ContactsBody
              identities={identities}
              isAdded={(em) => to.some((x) => x.email.toLowerCase() === em.toLowerCase())}
              onPick={(r) => {
                // 再点一次已选中的联系人则取消勾选(从收件人中移除)
                const em = r.email.toLowerCase();
                setTo((prev) => (prev.some((x) => x.email.toLowerCase() === em) ? prev.filter((x) => x.email.toLowerCase() !== em) : [...prev, r]));
              }}
            />
          ) : (
            <>
          {/* 推荐/个人 页签 */}
          <div className="flex items-center gap-2 border-b border-ink-700 px-2 pt-1.5">
            {(["rec", "my"] as const).map((k) => (
              <button
                key={k}
                onClick={() => { setTplTab(k); setTplPreview(null); }}
                className={cn(
                  "border-b-2 px-2 pb-1.5 text-xs cursor-pointer",
                  tplTab === k ? "border-accent-500 font-semibold text-ink-100" : "border-transparent text-ink-400 hover:text-ink-200"
                )}
              >
                {k === "rec" ? t("compose.tpl_tab_rec") : t("compose.tpl_tab_my")}
              </button>
            ))}
            <button onClick={saveAsTemplate} className="ml-auto pb-1.5 text-[11px] text-accent-400 hover:underline cursor-pointer">
              {t("compose.save_template")}
            </button>
          </div>
          <div className="flex min-h-0 flex-1">
            {/* 模板列表 */}
            <div className="w-36 shrink-0 overflow-y-auto border-r border-ink-700 py-1">
              {tplTab === "rec"
                ? recTemplates().map((tp) => (
                    <button
                      key={tp.id}
                      onClick={() => setTplPreview(tp.id)}
                      className={cn(
                        "block w-full truncate px-3 py-1.5 text-left text-xs cursor-pointer",
                        tplPreview === tp.id ? "bg-ink-850 text-ink-100" : "text-ink-300 hover:bg-ink-850"
                      )}
                    >
                      {tp.name}
                    </button>
                  ))
                : templates.length === 0 ? (
                    <div className="px-3 py-4 text-center text-[11px] text-ink-500">{t("compose.templates_empty")}</div>
                  ) : (
                    templates.map((tp) => (
                      <div key={tp.id} className="group flex items-center">
                        <button
                          onClick={() => setTplPreview(tp.id)}
                          className={cn(
                            "min-w-0 flex-1 truncate px-3 py-1.5 text-left text-xs cursor-pointer",
                            tplPreview === tp.id ? "bg-ink-850 text-ink-100" : "text-ink-300 hover:bg-ink-850"
                          )}
                        >
                          {tp.name}
                        </button>
                        <button
                          onClick={() => void deleteTemplate(tp.id)}
                          title={t("common.delete")}
                          className="mr-1 rounded p-1 text-ink-400 opacity-0 hover:text-danger group-hover:opacity-100 cursor-pointer"
                        >
                          <X className="size-3" />
                        </button>
                      </div>
                    ))
                  )}
            </div>
            {/* 预览 + 使用 */}
            <div className="flex min-w-0 flex-1 flex-col">
              {(() => {
                const cur =
                  tplTab === "rec"
                    ? recTemplates().find((x) => x.id === tplPreview)
                    : templates.find((x) => x.id === tplPreview);
                if (!cur) {
                  return <div className="flex flex-1 items-center justify-center text-[11px] text-ink-500">{t("compose.tpl_preview_hint")}</div>;
                }
                return (
                  <>
                    <div className="border-b border-ink-700 px-3 py-2 text-xs font-semibold text-ink-200">{cur.subject || cur.name}</div>
                    <div className="flex-1 overflow-y-auto px-3 py-2 text-xs leading-relaxed text-ink-300 whitespace-pre-wrap">
                      {cur.body || (cur as MailTemplate).html ? sigPlainText((cur as MailTemplate).html || "") || cur.body : cur.body}
                    </div>
                    <div className="border-t border-ink-700 p-2">
                      <Button size="sm" className="w-full" onClick={() => applyTemplate({ subject: cur.subject, body: cur.body, html: (cur as MailTemplate).html })}>
                        {t("compose.tpl_use")}
                      </Button>
                    </div>
                  </>
                );
              })()}
            </div>
          </div>
          {/* 底部:模板管理入口 */}
          <div className="shrink-0 border-t border-ink-700 p-3">
            <Button
              variant="outline"
              size="sm"
              className="w-full"
              onClick={() => { setSideTab(""); setTplMgrPrefill(null); setTplMgrOpen(true); }}
            >
              {t("compose.tpl_manage")}
            </Button>
          </div>
            </>
          )}
        </div>
      )}
        </div>
        {!maximized && dlg.handles}
      </div>

      {/* 模板管理弹窗(左侧模板名称列表 + 右侧模板信息;模态,独立于拖动容器) */}
      {tplMgrOpen && (
        <TemplateManagerDialog
          templates={templates}
          prefill={tplMgrPrefill}
          onClose={() => setTplMgrOpen(false)}
          onSaved={(list) => setTemplates(list)}
        />
      )}

      {/* 签名设置弹窗(参考网易:不使用签名 + 列表单选 + 修改/删除 + 新建 + 应用到) */}
      {sigOpen && (
        <SignatureDialog
          signatures={signatures}
          active={activeSig}
          onClose={() => setSigOpen(false)}
          onSaved={(sigs, active) => { setSignatures(sigs); setActiveSig(active); setSigOpen(false); }}
        />
      )}
    </div>
  );
}

// ---- 签名设置弹窗:左侧选择列表 + 右侧编辑面板(网易邮箱大师式) ----
function SignatureDialog({
  signatures,
  active,
  onClose,
  onSaved,
}: {
  signatures: SignatureItem[];
  active: number | null;
  onClose: () => void;
  onSaved: (sigs: SignatureItem[], active: number | null) => void;
}) {
  const { t } = useI18n();
  const user = useAuthStore((s) => s.user);
  const [list, setList] = useState<SignatureItem[]>(() => signatures.map((s) => ({ ...s })));
  const [selected, setSelected] = useState<number | null>(active);
  const [deleted, setDeleted] = useState<number[]>([]);
  const [editing, setEditing] = useState<SignatureItem | null>(null);
  const [isNew, setIsNew] = useState(false);

  const pickerDlg = useDragResize({ minW: 420, minH: 420 });
  const editorDlg = useDragResize({ minW: 520, minH: 520 });

  function handleNew() {
    setIsNew(true);
    setEditing({ id: 0, name: "", html: "", metadata: "{}", is_default_new: false, is_default_reply: false, is_default_forward: false });
  }

  function handleEdit(sig: SignatureItem) {
    setIsNew(false);
    setEditing(sig);
  }

  function handleSaveEditor(sig: { id: number; name: string; html: string; metadata: string }) {
    if (isNew) {
      const nid = -Date.now();
      const newSig: SignatureItem = {
        id: nid,
        name: sig.name,
        html: sig.html,
        metadata: sig.metadata,
        is_default_new: false,
        is_default_reply: false,
        is_default_forward: false,
      };
      setList((prev) => [...prev, newSig]);
      setSelected(nid);
    } else if (editing) {
      setList((prev) => prev.map((s) => (s.id === editing.id ? { ...s, name: sig.name, html: sig.html, metadata: sig.metadata } : s)));
    }
    setEditing(null);
  }

  function handleDelete(sig: SignatureItem) {
    setList((prev) => prev.filter((s) => s.id !== sig.id));
    if (sig.id > 0) setDeleted((prev) => [...prev, sig.id]);
    if (selected === sig.id) setSelected(null);
  }

  function handleSetDefault(sig: SignatureItem, scene: "new" | "reply" | "forward", value: boolean) {
    const key = scene === "new" ? "is_default_new" : scene === "reply" ? "is_default_reply" : "is_default_forward";
    setList((prev) => prev.map((s) => (s.id === sig.id ? { ...s, [key]: value } : s)));
  }

  async function confirm() {
    try {
      for (const s of list) {
        const payload = { name: s.name, html: s.html, metadata: s.metadata, is_default_new: s.is_default_new, is_default_reply: s.is_default_reply, is_default_forward: s.is_default_forward };
        if (s.id < 0) await api.post("/signatures", payload);
        else {
          const orig = signatures.find((x) => x.id === s.id);
          const dirty = !orig || orig.name !== s.name || orig.html !== s.html || orig.metadata !== s.metadata ||
            orig.is_default_new !== s.is_default_new || orig.is_default_reply !== s.is_default_reply || orig.is_default_forward !== s.is_default_forward;
          if (dirty) await api.put(`/signatures/${s.id}`, payload);
        }
      }
      for (const id of deleted) await api.del(`/signatures/${id}`);
      const fresh = (await api.get<SignatureItem[]>("/signatures")) ?? [];
      let next: number | null = selected;
      if (selected != null && selected < 0) {
        const name = list.find((s) => s.id === selected)?.name;
        next = fresh.find((s) => s.name === name)?.id ?? fresh[0]?.id ?? null;
      } else if (selected != null && !fresh.some((s) => s.id === selected)) {
        next = null;
      }
      onSaved(fresh, next);
    } catch (e) {
      toast(e instanceof Error ? e.message : t("compose.send_failed"));
    }
  }

  return (
    <>
      <div className="fixed inset-0 z-[60] flex items-center justify-center bg-black/50 p-6" onClick={onClose}>
        <div
          ref={pickerDlg.ref}
          className="relative flex max-h-[80vh] w-full max-w-md flex-col overflow-hidden rounded-xl border border-ink-700 bg-ink-900"
          style={pickerDlg.style}
          onClick={(e) => e.stopPropagation()}
        >
          <div {...pickerDlg.handleProps} className={cn(pickerDlg.handleProps.className, "flex items-center justify-between border-b border-ink-700 px-4 py-3")}>
            <div className="text-sm font-semibold text-ink-100">{t("compose.sig_settings")}</div>
            <button onClick={onClose} className="rounded-lg p-1.5 text-ink-400 hover:bg-ink-850 hover:text-ink-100 cursor-pointer">
              <X className="size-4" />
            </button>
          </div>
          <SignaturePicker
            signatures={list}
            active={selected}
            onSelect={setSelected}
            onEdit={handleEdit}
            onDelete={handleDelete}
            onNew={handleNew}
            onConfirm={() => void confirm()}
            onCancel={onClose}
            onSetDefault={handleSetDefault}
          />
          {pickerDlg.handles}
        </div>
      </div>

      {editing && (
        <div className="fixed inset-0 z-[61] flex items-center justify-center bg-black/30 p-6" onClick={() => setEditing(null)}>
          <div
            ref={editorDlg.ref}
            className="relative flex max-h-[85vh] w-full max-w-xl flex-col overflow-hidden rounded-xl border border-ink-700 bg-ink-900"
            style={editorDlg.style}
            onClick={(e) => e.stopPropagation()}
          >
            <div {...editorDlg.handleProps} className={cn(editorDlg.handleProps.className, "flex items-center justify-between border-b border-ink-700 px-4 py-3")}>
              <div className="text-sm font-semibold text-ink-100">{t("compose.sig_settings")}</div>
              <button onClick={() => setEditing(null)} className="rounded-lg p-1.5 text-ink-400 hover:bg-ink-850 hover:text-ink-100 cursor-pointer">
                <X className="size-4" />
              </button>
            </div>
            <div className="flex-1 overflow-hidden">
              <SignatureEditor
                signature={isNew ? undefined : editing}
                userDisplayName={user?.display_name || ""}
                onSave={handleSaveEditor}
                onCancel={() => setEditing(null)}
              />
            </div>
            {editorDlg.handles}
          </div>
        </div>
      )}
    </>
  );
}
