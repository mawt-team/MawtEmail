import { useEffect, useRef, useState, forwardRef, useImperativeHandle } from "react";
import { Bold, Italic, Underline, Strikethrough, List, ListOrdered, Link2, Image as ImageIcon, PenLine } from "lucide-react";
import { Button, Input, toast, cn, Avatar } from "@/components/ui";
import { sanitizeHtml } from "@/lib/sanitize";
import { useI18n } from "@/i18n";
import {
  type SignatureMetadata,
  type SignatureInfo,
  type SignatureStyle,
  SIG_STYLE_OPTIONS,
  SIG_INFO_FIELDS,
  buildSignatureHtml,
  stringifyMetadata,
  parseMetadata,
} from "./SignatureTypes";

const FONT_FAMILIES = ["Microsoft YaHei", "SimSun", "SimHei", "KaiTi", "Arial", "Times New Roman", "Consolas"];
const FONT_SIZES = [12, 13, 14, 16, 18, 20, 24, 32];
const FONT_COLORS = ["#1f2329", "#666666", "#e74c3c", "#e67e22", "#27ae63", "#2980b9", "#8e44ad", "#95a5a6"];

interface RichEditorHandle {
  getHtml(): string;
  setHtml(html: string): void;
}

const RichEditor = forwardRef<RichEditorHandle, { initialHtml?: string }>(function RichEditor({ initialHtml }, ref) {
  const edRef = useRef<HTMLDivElement>(null);
  const { t } = useI18n();
  const [linkOpen, setLinkOpen] = useState(false);
  const [linkUrl, setLinkUrl] = useState("");
  const savedRange = useRef<Range | null>(null);

  useEffect(() => {
    if (edRef.current && initialHtml) {
      edRef.current.innerHTML = sanitizeHtml(initialHtml);
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  function exec(cmd: string, val?: string) {
    edRef.current?.focus();
    document.execCommand(cmd, false, val);
  }

  function setFontSizePx(px: number) {
    edRef.current?.focus();
    document.execCommand("fontSize", false, "7");
    edRef.current?.querySelectorAll('font[size="7"]').forEach((f) => {
      const span = document.createElement("span");
      span.setAttribute("style", `font-size: ${px}px`);
      while (f.firstChild) span.appendChild(f.firstChild);
      f.replaceWith(span);
    });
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
    // 协议白名单:仅 http/https/mailto,防 javascript:/data: 链接自 XSS(与写信编辑器一致)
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

  function insertImage(file: File) {
    if (!file.type.startsWith("image/")) return;
    const reader = new FileReader();
    reader.onload = () => {
      const dataUrl = reader.result as string;
      exec("insertImage", dataUrl);
      edRef.current?.querySelectorAll("img:not([alt])").forEach((img) => img.setAttribute("alt", file.name));
    };
    reader.readAsDataURL(file);
  }

  useImperativeHandle(ref, () => ({
    getHtml: () => edRef.current?.innerHTML || "",
    setHtml: (html: string) => {
      if (edRef.current) edRef.current.innerHTML = sanitizeHtml(html);
    },
  }));

  const tbBtn = "rounded-md p-1.5 text-ink-400 hover:bg-ink-850 hover:text-ink-100 cursor-pointer";
  return (
    <div className="relative flex flex-col overflow-hidden rounded-lg border border-ink-700 bg-ink-900 focus-within:border-accent-500">
      {linkOpen && (
        <div className="absolute left-2 top-2 z-30 flex w-72 items-center gap-1.5 rounded-lg border border-ink-700 bg-ink-900 p-2 shadow-xl">
          <Input autoFocus value={linkUrl} onChange={(e) => setLinkUrl(e.target.value)} onKeyDown={(e) => { if (e.key === "Enter") { e.preventDefault(); applyLink(); } }} placeholder="https://..." className="h-7 flex-1 text-xs" />
          <Button size="sm" onClick={applyLink}>OK</Button>
          <Button size="sm" variant="outline" onClick={() => setLinkOpen(false)}>Cancel</Button>
        </div>
      )}
      <div className="flex flex-wrap items-center gap-1 border-b border-ink-700 px-2 py-1.5">
        <select title="Font" defaultValue="" onChange={(e) => { if (e.target.value) exec("fontName", e.target.value); }} className="max-w-24 rounded-md border border-transparent bg-transparent px-1 py-1 text-xs text-ink-300 outline-none hover:bg-ink-850 cursor-pointer">
          <option value="">Default</option>
          {FONT_FAMILIES.map((f) => <option key={f} value={f}>{f}</option>)}
        </select>
        <select title="Size" defaultValue="14" onChange={(e) => setFontSizePx(Number(e.target.value))} className="w-14 rounded-md border border-transparent bg-transparent px-1 py-1 text-xs text-ink-300 outline-none hover:bg-ink-850 cursor-pointer">
          {FONT_SIZES.map((s) => <option key={s} value={s}>{s}px</option>)}
        </select>
        <button onClick={() => exec("bold")} className={tbBtn}><Bold className="size-3.5" /></button>
        <button onClick={() => exec("italic")} className={tbBtn}><Italic className="size-3.5" /></button>
        <button onClick={() => exec("underline")} className={tbBtn}><Underline className="size-3.5" /></button>
        <button onClick={() => exec("strikeThrough")} className={tbBtn}><Strikethrough className="size-3.5" /></button>
        <div className="relative group">
          <button className={cn(tbBtn, "flex items-center gap-0.5")}>
            <span className="text-xs font-bold">A</span>
            <span className="h-0.5 w-3.5 bg-accent-500" />
          </button>
          <div className="absolute left-0 top-full z-40 mt-1 hidden gap-1 rounded-lg border border-ink-700 bg-ink-900 p-2 shadow-xl group-hover:flex">
            {FONT_COLORS.map((c) => (
              <button key={c} onClick={() => exec("foreColor", c)} className="size-5 rounded border border-ink-600 cursor-pointer" style={{ background: c }} />
            ))}
          </div>
        </div>
        <button onClick={() => exec("insertUnorderedList")} className={tbBtn}><List className="size-3.5" /></button>
        <button onClick={() => exec("insertOrderedList")} className={tbBtn}><ListOrdered className="size-3.5" /></button>
        <button onClick={addLink} className={tbBtn}><Link2 className="size-3.5" /></button>
        <label className={cn(tbBtn, "cursor-pointer")}>
          <ImageIcon className="size-3.5" />
          <input type="file" accept="image/*" className="hidden" onChange={(e) => { const f = e.target.files?.[0]; if (f) insertImage(f); e.target.value = ""; }} />
        </label>
      </div>
      <div
        ref={edRef}
        contentEditable
        suppressContentEditableWarning
        className="min-h-[200px] overflow-y-auto px-3 py-2.5 text-sm leading-relaxed text-ink-100 outline-none"
      />
    </div>
  );
});

interface SignatureEditorProps {
  signature?: { id: number; name: string; html: string; metadata: string };
  userDisplayName: string;
  onSave: (sig: { id: number; name: string; html: string; metadata: string }) => void;
  onCancel: () => void;
}

export function SignatureEditor({ signature, userDisplayName, onSave, onCancel }: SignatureEditorProps) {
  const { t } = useI18n();
  const [name, setName] = useState(signature?.name ?? "");
  const [metadata, setMetadata] = useState<SignatureMetadata>(() => parseMetadata(signature?.metadata));
  const richRef = useRef<RichEditorHandle>(null);
  const avatarInput = useRef<HTMLInputElement>(null);

  useEffect(() => {
    if (signature) {
      setName(signature.name);
      setMetadata(parseMetadata(signature.metadata));
      richRef.current?.setHtml(signature.html);
    } else {
      setName("");
      setMetadata(parseMetadata());
      richRef.current?.setHtml("");
    }
  }, [signature]);

  function updateInfo<K extends keyof SignatureInfo>(key: K, value: SignatureInfo[K]) {
    setMetadata((prev) => ({ ...prev, info: { ...prev.info, [key]: value } }));
  }

  function handleAvatar(file: File) {
    if (!file.type.startsWith("image/")) {
      toast(t("profile.avatar_invalid"));
      return;
    }
    const reader = new FileReader();
    reader.onload = () => {
      setMetadata((prev) => ({ ...prev, avatar: reader.result as string }));
    };
    reader.readAsDataURL(file);
  }

  function handleSave() {
    const trimmedName = name.trim();
    if (!trimmedName) {
      toast(t("compose.sig_required"));
      return;
    }
    let html = "";
    if (metadata.style === "custom") {
      html = richRef.current?.getHtml() || "";
    } else {
      html = buildSignatureHtml(metadata);
    }
    onSave({
      id: signature?.id ?? 0,
      name: trimmedName,
      html,
      metadata: stringifyMetadata(metadata),
    });
  }

  const showAvatar = metadata.style !== "style3" && metadata.style !== "custom";

  return (
    <div className="flex h-full flex-col overflow-hidden bg-ink-900">
      <div className="flex-1 overflow-y-auto p-5">
        <div className="space-y-5">
          {/* 签名名称 */}
          <div>
            <label className="mb-1.5 block text-xs font-medium text-ink-300">{t("signature.name_ph")}</label>
            <Input value={name} onChange={(e) => setName(e.target.value)} placeholder={t("signature.name_ph")} />
          </div>

          {/* 样式选择 */}
          <div>
            <div className="mb-3 text-sm font-medium text-ink-200">{t("signature.style")}</div>
            <div className="flex items-stretch gap-3">
              {SIG_STYLE_OPTIONS.map((opt) => (
                <button
                  key={opt.key}
                  onClick={() => setMetadata((prev) => ({ ...prev, style: opt.key }))}
                  className={cn(
                    "flex flex-1 flex-col items-center gap-2 rounded-lg border px-2 py-3 transition-colors cursor-pointer",
                    metadata.style === opt.key ? "border-accent-500 bg-accent-500/10" : "border-ink-700 hover:bg-ink-850"
                  )}
                >
                  <span className={cn("flex size-4 items-center justify-center rounded-full border", metadata.style === opt.key ? "border-accent-500" : "border-ink-600")}>
                    {metadata.style === opt.key && <span className="size-2 rounded-full bg-accent-500" />}
                  </span>
                  {opt.key === "custom" ? (
                    <div className="flex h-12 w-20 items-center justify-center rounded bg-ink-850">
                      <PenLine className="size-6 text-ink-400" />
                    </div>
                  ) : (
                    <StylePreview style={opt.key} />
                  )}
                  <span className="text-xs text-ink-300">{t(opt.labelKey)}</span>
                </button>
              ))}
            </div>
          </div>

          {/* 头像 */}
          {showAvatar && (
            <div className="flex items-center gap-4">
              <span className="w-16 shrink-0 text-right text-xs text-ink-400">{t("signature.avatar")}</span>
              <div className="flex items-center gap-3">
                <Avatar name={metadata.info.name || userDisplayName} size={48} src={metadata.avatar} />
                <Button size="sm" variant="outline" onClick={() => avatarInput.current?.click()}>{t("signature.change_avatar")}</Button>
                {metadata.avatar && (
                  <button onClick={() => setMetadata((prev) => ({ ...prev, avatar: undefined }))} className="text-xs text-danger hover:underline cursor-pointer">
                    {t("signature.remove_avatar")}
                  </button>
                )}
                <input ref={avatarInput} type="file" accept="image/*" className="hidden" onChange={(e) => { const f = e.target.files?.[0]; if (f) handleAvatar(f); e.target.value = ""; }} />
              </div>
            </div>
          )}

          {/* 信息表单 */}
          {metadata.style !== "custom" ? (
            <div className="space-y-3">
              {SIG_INFO_FIELDS.map((field) => (
                <div key={field.key} className="flex items-center gap-3">
                  <span className="w-16 shrink-0 text-right text-xs text-ink-400">{t(field.labelKey)}</span>
                  <Input
                    value={metadata.info[field.key] ?? ""}
                    onChange={(e) => updateInfo(field.key, e.target.value)}
                    placeholder={t(field.labelKey + "_ph")}
                    className="flex-1"
                  />
                </div>
              ))}
            </div>
          ) : (
            <div className="space-y-2">
              <div className="text-xs text-ink-400">{t("signature.custom_content")}</div>
              <RichEditor ref={richRef} initialHtml={signature?.html} />
            </div>
          )}
        </div>
      </div>

      {/* 底部操作栏 */}
      <div className="flex shrink-0 items-center justify-end gap-2 border-t border-ink-700 px-5 py-3">
        <Button variant="outline" size="sm" onClick={onCancel}>{t("common.cancel")}</Button>
        <Button size="sm" onClick={handleSave}>{t("common.save")}</Button>
      </div>
    </div>
  );
}

function StylePreview({ style }: { style: SignatureStyle }) {
  if (style === "custom") return null;
  const box = "bg-ink-850 rounded";
  if (style === "style1") {
    return (
      <div className={cn(box, "flex items-start gap-1.5 p-1.5 w-20")}>
        <div className="size-5 rounded-full bg-blue-300 shrink-0" />
        <div className="flex-1 space-y-1">
          <div className="h-1.5 w-8 bg-ink-600 rounded-sm" />
          <div className="h-1 w-full bg-ink-700 rounded-sm" />
          <div className="h-1 w-10 bg-ink-700 rounded-sm" />
        </div>
      </div>
    );
  }
  if (style === "style2") {
    return (
      <div className={cn(box, "p-1.5 w-20 space-y-1")}>
        <div className="flex items-center gap-1.5">
          <div className="size-4 rounded-full bg-blue-300 shrink-0" />
          <div className="h-1.5 w-8 bg-ink-600 rounded-sm" />
        </div>
        <div className="h-1 w-full bg-ink-700 rounded-sm" />
        <div className="h-1 w-10 bg-ink-700 rounded-sm" />
      </div>
    );
  }
  return (
    <div className={cn(box, "p-1.5 w-20 space-y-1")}>
      <div className="h-1.5 w-8 bg-ink-600 rounded-sm" />
      <div className="h-1 w-full bg-ink-700 rounded-sm" />
      <div className="h-1 w-10 bg-ink-700 rounded-sm" />
    </div>
  );
}
