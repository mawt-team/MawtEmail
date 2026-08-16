import { useState, useEffect, useRef } from "react";
import { PenSquare, RefreshCw, FolderPlus, Pencil, Trash2, X, Check, MoreHorizontal, ChevronRight, Globe, Mail as MailIcon, Copy, Settings, Tag as TagIcon, Eye, EyeOff } from "lucide-react";
import { Badge, Button, ConfirmModal, Input, cn, toast } from "@/components/ui";
import { folderIcons, type FolderItem } from "@/components/layout/folders";
import { externalDisplayName, type ExternalAccount, type ExternalAccountInput, type ExternalMailStat, type LabelGroup, type MailLabel } from "@/api/client";
import { api } from "@/api/client";
import TagManager from "@/components/TagManager";
import { useAuthStore } from "@/store/auth";
import { useDragResize } from "@/lib/useDragResize";
import { useI18n } from "@/i18n";

// 快捷视图可配置项(对标网易邮箱大师:全账户聚合视图,勾选显隐 + 整体隐藏)
const QV_ALL = ["inbox", "unread", "recent", "starred", "drafts", "all_sent"];
const QV_LABEL: Record<string, string> = {
  inbox: "account.all_inbox",
  unread: "account.all_unread",
  recent: "account.all_recent",
  starred: "account.all_starred",
  drafts: "account.all_drafts",
  all_sent: "account.all_sent",
};
const QV_ICON: Record<string, React.ReactNode> = {
  inbox: folderIcons.inbox,
  unread: folderIcons.unread,
  recent: folderIcons.recent,
  starred: folderIcons.starred,
  drafts: folderIcons.drafts,
  all_sent: folderIcons.sent,
};

// 添加邮箱弹层常用服务商预设(自动填充收信服务器)
// 网易系与常见邮箱默认 IMAP(现代客户端首选);仅纯 POP3 服务商走 pop3。
type ProviderPreset = {
  key: string;
  label: string;
  domains: string[];
  provider: "imap" | "pop3";
  host: string;
  port: number;
};
const ADD_PRESETS: ProviderPreset[] = [
  { key: "163", label: "addacct.p163", domains: ["163.com"], provider: "imap", host: "imap.163.com", port: 993 },
  { key: "126", label: "addacct.p126", domains: ["126.com"], provider: "imap", host: "imap.126.com", port: 993 },
  { key: "yeah", label: "addacct.pyeah", domains: ["yeah.net"], provider: "imap", host: "imap.yeah.net", port: 993 },
  { key: "qq", label: "addacct.pqq", domains: ["qq.com", "foxmail.com"], provider: "imap", host: "imap.qq.com", port: 993 },
  { key: "gmail", label: "addacct.pgmail", domains: ["gmail.com"], provider: "imap", host: "imap.gmail.com", port: 993 },
  { key: "outlook", label: "addacct.poutlook", domains: ["outlook.com", "hotmail.com", "live.com"], provider: "imap", host: "outlook.office365.com", port: 993 },
];

function matchDomain(domain: string, domains: string[]): boolean {
  return domains.some((d) => domain === d || domain.endsWith(`.${d}`));
}

// 根据邮箱域名自动匹配服务商预设(支持子域);未匹配时返回 null,由调用方按通用域名推导。
function detectPreset(email: string): ProviderPreset | null {
  const domain = email.split("@")[1]?.toLowerCase();
  if (!domain) return null;
  return ADD_PRESETS.find((p) => matchDomain(domain, p.domains)) ?? null;
}

// 通用域名推导:优先 IMAP,未识别域名回退 imap.<domain>:993
function deriveProvider(email: string): { provider: "imap" | "pop3"; host: string; port: number } {
  const preset = detectPreset(email);
  if (preset) return { provider: preset.provider, host: preset.host, port: preset.port };
  const domain = email.split("@")[1]?.toLowerCase();
  if (!domain) return { provider: "imap", host: "", port: 993 };
  return { provider: "imap", host: `mail.${domain}`, port: 993 };
}

// 容量格式化
function fmtBytes(n: number): string {
  if (n < 1024) return `${n} B`;
  if (n < 1024 * 1024) return `${(n / 1024).toFixed(1)} KB`;
  if (n < 1024 * 1024 * 1024) return `${(n / 1024 / 1024).toFixed(1)} MB`;
  return `${(n / 1024 / 1024 / 1024).toFixed(2)} GB`;
}

// AccountPanel:250px 账户/文件夹列 = 写邮件主按钮 + 所有已发送 + 虚拟视图 + 文件夹树(含自定义) + 容量条
export default function AccountPanel({
  folders,
  active,
  onSelect,
  onCompose,
  onRefresh,
  onCreateFolder,
  onRenameFolder,
  onDeleteFolder,
  quota,
  labels,
  activeLabelId,
  onSelectLabel,
  onLabelsChanged,
  onDropMail,
  width,
  extAccounts,
  extStats,
  onOpenSettings,
  onExtChanged,
  boxes,
  accountDefaultCollapsed,
}: {
  folders: FolderItem[];
  active: string;
  onSelect: (key: string) => void;
  onCompose: () => void;
  onRefresh: () => void;
  onCreateFolder: (name: string) => void;
  onRenameFolder: (folder: string, name: string) => void;
  onDeleteFolder: (folder: string) => void;
  quota?: { used_bytes: number; quota_bytes: number };
  labels?: MailLabel[];
  activeLabelId?: number | null;
  onSelectLabel?: (id: number) => void;
  onLabelsChanged?: () => void;
  onDropMail?: (folder: string, mailId: number) => void;
  width?: number;
  extAccounts?: ExternalAccount[];
  extStats?: Record<number, ExternalMailStat>;
  onOpenSettings?: (cat: string, accountKey?: string) => void;
  onExtChanged?: () => void;
  boxes?: { name: string; unread: number; total?: number }[];
  accountDefaultCollapsed?: boolean;
}) {
  const { t } = useI18n();
  const userEmail = useAuthStore((s) => s.user?.email ?? "");
  // 文件夹管理弹层:null=关闭;create=新建;rename:<folder>=重命名
  const [dialog, setDialog] = useState<null | { mode: "create" } | { mode: "rename"; folder: string }>(null);
  const [name, setName] = useState("");
  const [confirmDelete, setConfirmDelete] = useState<string | null>(null);
  // 文件夹显隐/折叠偏好(folder_visibility JSON)
  const [folderVisibility, setFolderVisibility] = useState<Record<string, "show" | "collapse" | "hide">>({}); // 文件夹显隐/折叠偏好(folder_visibility JSON)
  // 快捷视图配置(偏好持久化):qv=显示项;qvHidden=整体隐藏
  const [qv, setQv] = useState<string[] | null>(null);
  const [qvHidden, setQvHidden] = useState(false);
  const [qvOpen, setQvOpen] = useState(false);

  useEffect(() => {
    api
      .get<{ quick_views?: string; quick_views_hidden?: boolean }>("/prefs")
      .then((p) => {
        let list: string[] | null = null;
        if (p?.quick_views) {
          try {
            const arr = JSON.parse(p.quick_views);
            if (Array.isArray(arr)) list = arr;
          } catch {
            /* 忽略解析失败 */
          }
        }
        // 旧版偏好不含新增视图键(如 drafts):补齐显示;旧版已有键的显隐偏好保留
        if (list) {
          const LEGACY_QV = ["all_sent", "unread", "starred", "recent", "snoozed", "inbox"];
          list = [
            ...list.filter((k) => QV_ALL.includes(k)),
            ...QV_ALL.filter((k) => !list!.includes(k) && !LEGACY_QV.includes(k)),
          ];
        }
        setQv(list ?? QV_ALL);
        setQvHidden(!!p?.quick_views_hidden);
      })
      .catch(() => setQv(QV_ALL));
  }, []);

  // 合并保存快捷视图偏好(quick_views 为 JSON 数组字符串)
  function saveQv(patch: { quick_views?: string[]; quick_views_hidden?: boolean }) {
    const body: Record<string, unknown> = { ...patch };
    if (patch.quick_views) body.quick_views = JSON.stringify(patch.quick_views);
    api
      .get<Record<string, unknown>>("/prefs")
      .then((c) => api.put("/prefs", { ...c, ...body }))
      .catch(() => {});
  }

  function toggleQv(k: string) {
    const cur = qv ?? QV_ALL;
    const next = cur.includes(k) ? cur.filter((x) => x !== k) : QV_ALL.filter((x) => x === k || cur.includes(x));
    setQv(next);
    saveQv({ quick_views: next });
  }

  const qvVisible = (k: string) => !qvHidden && (qv ?? QV_ALL).includes(k);

  // 快捷视图聚合计数(本地 + 全部外部账号)
  function qvTotal(k: string): number | null {
    const local = qvCountLocal(k);
    if (local === null) return null;
    let sum = local;
    for (const a of sortedExts) sum += qvCountExt(k, extStats?.[a.id]) ?? 0;
    return sum;
  }
  // 多账户树:外部账号展开/菜单 + 备注名(prefs account_notes) + 排序(account_order)
  // 默认全部展开(用户可手动折叠)
  const [extOpen, setExtOpen] = useState<number[]>([]);
  const extInit = useRef(false);
  const [extMenu, setExtMenu] = useState(0);
  const [notes, setNotes] = useState<Record<string, string>>({});
  // 修改外部邮箱备注名弹窗:null=关闭;id=目标外部账号,value=输入值
  const [noteEdit, setNoteEdit] = useState<{ id: number; value: string } | null>(null);
  const [accountOrder, setAccountOrder] = useState<number[]>([]);
  const [qvExpand, setQvExpand] = useState("");
  // 标签分组折叠态(对标网易 类型/项目 可折叠节点)
  const [labelGroupOpen, setLabelGroupOpen] = useState<Record<string, boolean>>({});
  // 标签分组实体(提供顺序与可见性;标签管理弹窗改动后重拉)
  const [labelGroups, setLabelGroups] = useState<LabelGroup[]>([]);
  const [tagMgrOpen, setTagMgrOpen] = useState(false);
  // 添加邮箱弹层(邮箱区「添加」点击弹出,支持忘记密码)
  const [addOpen, setAddOpen] = useState(false);
  const [addEmail, setAddEmail] = useState("");
  const [addPass, setAddPass] = useState("");
  const [showPass, setShowPass] = useState(false);
  const [forgotOpen, setForgotOpen] = useState(false);
  const [addBusy, setAddBusy] = useState(false);
  // 本服务器受管域名(同域邮箱直接本地关联,无需 POP3/IMAP 外网配置)
  const [localDomains, setLocalDomains] = useState<string[]>([]);
  useEffect(() => {
    api
      .get<{ local_domains?: string[] }>("/server-settings")
      .then((s) => setLocalDomains(s?.local_domains ?? []))
      .catch(() => {});
  }, []);
  // 新建/重命名文件夹弹窗:仅标题栏可拖动 + 四边四角可缩放
  const folderDlg = useDragResize({ minW: 280, minH: 160 });
  // 修改备注名弹窗(同文件夹弹窗样式:标题栏拖动 + 四边四角缩放)
  const noteDlg = useDragResize({ minW: 280, minH: 160 });
  const addDlg = useDragResize({ minW: 360, minH: 360 });
  const forgotDlg = useDragResize({ minW: 360, minH: 260 });

  useEffect(() => {
    api
      .get<{ account_notes?: string; account_order?: string; folder_visibility?: string }>("/prefs")
      .then((p) => {
        try {
          setNotes(p?.account_notes ? JSON.parse(p.account_notes) : {});
        } catch {
          /* 忽略 */
        }
        try {
          const arr = p?.account_order ? JSON.parse(p.account_order) : [];
          if (Array.isArray(arr)) setAccountOrder(arr.map(Number));
        } catch {
          /* 忽略 */
        }
        try {
          const vis = p?.folder_visibility ? JSON.parse(p.folder_visibility) : {};
          if (typeof vis === "object" && vis !== null) setFolderVisibility(vis as Record<string, "show" | "collapse" | "hide">);
        } catch {
          /* 忽略 */
        }
      })
      .catch(() => {});
  }, []);

  // 外部账号按 account_order 排序(未记录的追加在后)
  const sortedExts = [...(extAccounts ?? [])].sort((a, b) => {
    const ia = accountOrder.indexOf(a.id);
    const ib = accountOrder.indexOf(b.id);
    return (ia === -1 ? 9999 : ia) - (ib === -1 ? 9999 : ib);
  });
  // 外部账号默认展开/折叠:由设置控制;账号列表首次加载后自动初始化,之后尊重用户手动折叠
  useEffect(() => {
    if (!extInit.current && sortedExts.length > 0 && accountDefaultCollapsed !== undefined) {
      extInit.current = true;
      setExtOpen(accountDefaultCollapsed ? [] : sortedExts.map((a) => a.id));
    }
  }, [sortedExts, accountDefaultCollapsed]);

  function moveExt(id: number, delta: number) {
    const ids = sortedExts.map((x) => x.id);
    const i = ids.indexOf(id);
    const j = i + delta;
    if (i < 0 || j < 0 || j >= ids.length) return;
    [ids[i], ids[j]] = [ids[j], ids[i]];
    setAccountOrder(ids);
    api
      .get<Record<string, unknown>>("/prefs")
      .then((c) => api.put("/prefs", { ...c, account_order: JSON.stringify(ids) }))
      .catch(() => {});
  }

  // 本地账号节点:默认展开/折叠由设置控制(设置未加载时保持展开)
  const [localOpen, setLocalOpen] = useState(true);
  const localInit = useRef(false);
  useEffect(() => {
    if (accountDefaultCollapsed === undefined || localInit.current) return;
    localInit.current = true;
    setLocalOpen(!accountDefaultCollapsed);
  }, [accountDefaultCollapsed]);
  const realFolders = folders.filter((f) => !f.virtual);
  const inboxFolder = realFolders.find((f) => f.key === "inbox");
  // 账号下文件夹展示顺序(对标网易邮箱大师):草稿箱/已发送/垃圾邮件/已删除/归档,自定义文件夹在后
  const FOLDER_ORDER = ["drafts", "sent", "spam", "trash", "archive"];
  const restFolders = realFolders.filter((f) => f.key !== "inbox");
  const isFolderVisible = (key: string) => (folderVisibility[key] ?? "show") !== "hide";
  const orderedRest = [
    ...FOLDER_ORDER.map((k) => restFolders.find((f) => f.key === k)).filter((f): f is FolderItem => !!f),
    ...restFolders.filter((f) => !FOLDER_ORDER.includes(f.key)),
  ].filter((f) => isFolderVisible(f.key));
  // 快捷视图=全账户聚合;账号下文件夹=仅本账户;外部账号=该账号
  const selectAll = (k: string) => onSelect(`qv:${k}`);
  const selectLocal = (k: string) => onSelect(`local:${k}`);
  // 外部账号子文件夹:使用 ext:{id}:{folder} 格式
  const selectExt = (id: number, k: string) => onSelect(`ext:${id}:${k}`);
  // 快捷视图按账号子行:使用独立 key,避免与底部邮箱文件夹同名导致双高亮
  // key 约定:qv:local:<folder> / qv:ext:<id>:<folder>;Mailbox.tsx 负责解析回实际 folder
  const qvSubKey = (scope: "local" | { extId: number }, folder: string) =>
    typeof scope === "string" ? `qv:local:${folder}` : `qv:ext:${scope.extId}:${folder}`;
  const selectQvSub = (scope: "local" | { extId: number }, folder: string) => onSelect(qvSubKey(scope, folder));
  const qvSubOn = (scope: "local" | { extId: number }, folder: string) => active === qvSubKey(scope, folder);
  // 高亮只基于 active(folder key)独立判断,不受 acctTab 影响
  const qvOn = (k: string) => active === `qv:${k}`;
  const localOn = (k: string) => active === `local:${k}`;
  const extOn = (id: number, k: string) => active === `ext:${id}:${k}`;

  // 快捷视图按账户子行计数(本地 + 外部)
  function qvCountLocal(k: string): number | null {
    if (!boxes) return null;
    const get = (n: string) => boxes.find((b) => b.name === n);
    switch (k) {
      case "all_sent": return get("sent")?.total ?? 0;
      case "unread": return get("inbox")?.unread ?? 0;
      case "starred": return get("starred")?.total ?? 0;
      case "recent": return get("recent")?.total ?? 0;
      case "inbox": return get("inbox")?.total ?? 0;
      case "drafts": return get("drafts")?.total ?? 0;
      default: return null;
    }
  }
  function qvCountExt(k: string, st?: ExternalMailStat): number | null {
    if (!st) return null;
    switch (k) {
      case "all_sent": return st.sent;
      case "unread": return st.unread;
      case "starred": return st.starred;
      case "recent": return st.recent ?? 0;
      case "inbox": return st.total;
      default: return null;
    }
  }
  // 快捷视图/本地虚拟视图按账户子行(邮箱列表:本地 + 外部账号),open 由调用方传入展开态
  function viewSubRows(k: string, open: boolean) {
    if (!open || qvCountLocal(k) === null) return null;
    return (
      <div className="ml-7 space-y-0.5">
        <button
          onClick={() => selectQvSub("local", k)}
          className={cn(
            "flex w-full items-center gap-2 rounded-lg px-2 py-1 text-[11px] cursor-pointer",
            qvSubOn("local", k)
              ? "bg-ink-800 text-ink-100"
              : "text-ink-400 hover:bg-ink-850 hover:text-ink-100"
          )}
        >
          <span className="flex-1 truncate text-left">{userEmail || "local"}</span>
          <span>{qvCountLocal(k)}</span>
        </button>
        {sortedExts.map((a) => (
          <button
            key={a.id}
            onClick={() => selectQvSub({ extId: a.id }, a.folder)}
            className={cn(
              "flex w-full items-center gap-2 rounded-lg px-2 py-1 text-[11px] cursor-pointer",
              qvSubOn({ extId: a.id }, a.folder)
                ? "bg-ink-800 text-ink-100"
                : "text-ink-400 hover:bg-ink-850 hover:text-ink-100"
            )}
          >
            <span className="flex-1 truncate text-left">{externalDisplayName(a, notes[`ext:${a.id}`])}</span>
            <span>{qvCountExt(k, extStats?.[a.id]) ?? 0}</span>
          </button>
        ))}
      </div>
    );
  }
  function qvChevron(k: string) {
    if (qvCountLocal(k) === null) return null;
    return (
      <button
        onClick={(e) => {
          e.stopPropagation();
          setQvExpand(qvExpand === k ? "" : k);
        }}
        className="cursor-pointer rounded p-0.5 text-ink-400 hover:text-ink-100"
      >
        <ChevronRight className={cn("size-3.5 transition-transform", qvExpand === k && "rotate-90")} />
      </button>
    );
  }

  function openNoteEdit(id: number) {
    setNoteEdit({ id, value: notes[`ext:${id}`] ?? "" });
  }

  function saveExtNote() {
    if (!noteEdit) return;
    const { id, value: n } = noteEdit;
    // 非空备注名与其它邮箱重复时提示
    if (n.trim() && Object.entries(notes).some(([k, x]) => k !== `ext:${id}` && x && x.trim() === n.trim())) {
      toast(t("account.note_dup"));
      return;
    }
    const next = { ...notes, [`ext:${id}`]: n };
    setNotes(next);
    setNoteEdit(null);
    api
      .get<Record<string, unknown>>("/prefs")
      .then((c) => api.put("/prefs", { ...c, account_notes: JSON.stringify(next) }))
      .catch(() => {});
  }

  function fetchExt(id: number) {
    api
      .post<{ fetched: number }>(`/external-accounts/${id}/fetch`, {})
      .then((r) => toast(t("external.fetched").replace("{n}", String(r.fetched ?? 0))))
      .catch((e) => toast(e instanceof Error ? e.message : t("external.fetch_failed")));
  }

  function openCreate() {
    setName("");
    setDialog({ mode: "create" });
  }

  function openRename(folder: string) {
    setName(folder);
    setDialog({ mode: "rename", folder });
  }

  function submit() {
    const v = name.trim().toLowerCase();
    if (!v) return;
    if (dialog?.mode === "create") {
      onCreateFolder(v);
    } else if (dialog?.mode === "rename") {
      onRenameFolder(dialog.folder, v);
    }
    setDialog(null);
  }

  // 添加邮箱弹层提交:根据邮箱域名自动识别服务商/协议/端口,未识别则按 mail.<domain>:993 回退
  async function submitAdd() {
    const addr = addEmail.trim();
    if (!addr.includes("@") || !addPass) {
      toast(t("external.form_required"));
      return;
    }
    const { provider, host, port } = deriveProvider(addr);
    if (!host) {
      toast(t("addacct.bad_email"));
      return;
    }
    setAddBusy(true);
    try {
      const payload: ExternalAccountInput = {
        provider,
        host,
        port,
        use_tls: true,
        username: addr,
        password: addPass,
        folder: "inbox",
      };
      const created = await api.post<ExternalAccount>("/external-accounts", payload);
      toast(t("addacct.verified_added"));
      setAddOpen(false);
      setAddEmail("");
      setAddPass("");
      onExtChanged?.();
      void api
        .post<{ fetched: number }>(`/external-accounts/${created.id}/fetch`, {})
        .then(() => onExtChanged?.())
        .catch((e) => toast(e instanceof Error ? e.message : t("external.fetch_failed")));
    } catch (e) {
      toast(e instanceof Error ? e.message : t("settings.save_failed"));
    } finally {
      setAddBusy(false);
    }
  }

  // 忘记密码:按已输入邮箱域名弹出对应找回入口(对标网易示例图)
  function openForgot() {
    setForgotOpen(true);
  }

  // 标签的新建/重命名/删除/分组/排序统一在「标签管理」弹窗完成(TagManager),侧栏只负责展示与选中。

  // 标签分组列表(侧栏排序与显隐依据;当前侧栏展示本地账号下的标签分组)
  function loadLabelGroups() {
    api
      .get<LabelGroup[]>("/label-groups?account_id=0")
      .then((l) => setLabelGroups(l ?? []))
      .catch(() => {});
  }

  useEffect(() => {
    loadLabelGroups();
  }, []);

  // 账号文件夹行(拖拽归件 + 自定义文件夹重命名/删除)
  function LocalFolderRow({ f }: { f: FolderItem }) {
    return (
      <div className="group relative">
        <button
          onClick={() => selectLocal(f.key)}
          onDragOver={(e) => e.preventDefault()}
          onDrop={(e) => {
            e.preventDefault();
            const id = e.dataTransfer.getData("application/x-mawt-mail");
            if (id && onDropMail) onDropMail(f.key, Number(id));
          }}
          className={cn(
            "flex w-full items-center gap-2.5 rounded-lg px-2.5 py-1.5 text-xs transition-colors cursor-pointer",
            localOn(f.key)
              ? "bg-ink-800 text-ink-100"
              : "text-ink-300 hover:bg-ink-850 hover:text-ink-100"
          )}
        >
          <span className={cn("size-4", localOn(f.key) ? "text-accent-400" : "text-ink-400")}>
            {f.icon}
          </span>
          <span className="flex-1 truncate text-left">{f.label}</span>
          {(f.total ?? 0) > 0 && <span className="text-[10px] text-ink-500">{f.total}</span>}
        </button>
        {f.custom && (
          <div className="absolute right-2 top-1/2 hidden -translate-y-1/2 items-center gap-0.5 group-hover:flex">
            <button
              onClick={() => openRename(f.key)}
              title={t("folder.rename")}
              className="rounded p-1 text-ink-400 hover:bg-ink-800 hover:text-ink-100 cursor-pointer"
            >
              <Pencil className="size-3" />
            </button>
            <button
              onClick={() => setConfirmDelete(f.key)}
              title={t("folder.delete")}
              className="rounded p-1 text-ink-400 hover:bg-ink-800 hover:text-danger cursor-pointer"
            >
              <Trash2 className="size-3" />
            </button>
          </div>
        )}
      </div>
    );
  }

  // 账号虚拟视图行(未读/最近查看/红旗/稍后处理,仅本账户)。
  // 对标网易邮箱大师:账号下这些行是普通列表项,点击只切换视图,不再提供展开箭头
  // (按账户分组展开只在上方「快捷视图」区提供,否则展开出的就是本账户自己,语义重复)。
  function LocalVirtualRow({ k }: { k: string }) {
    const f = folders.find((x) => x.key === k);
    if (!f) return null;
    return (
      <button
        onClick={() => selectLocal(k)}
        className={cn(
          "flex w-full items-center gap-2.5 rounded-lg px-2.5 py-1.5 text-xs transition-colors cursor-pointer",
          localOn(k) ? "bg-ink-800 text-ink-100" : "text-ink-300 hover:bg-ink-850 hover:text-ink-100"
        )}
      >
        <span className={cn("size-4", localOn(k) ? "text-accent-400" : "text-ink-400")}>{f.icon}</span>
        <span className="flex-1 truncate text-left">{f.label}</span>
        {(f.total ?? 0) > 0 && <span className="text-[10px] text-ink-500">{f.total}</span>}
      </button>
    );
  }

  // 标签分组:可折叠节点(对标网易 类型/项目 区),嵌套于本地账号节点下。
  // 只展示可见的分组与标签,顺序以标签管理中的拖拽排序为准。
  function renderLabelGroups() {
    const visible = (labels ?? []).filter((l) => l.is_visible !== false && l.account_id === 0);
    const nodes: { key: string; title: string; items: MailLabel[] }[] = [];
    for (const g of labelGroups) {
      if (!g.is_visible) continue;
      nodes.push({ key: `g${g.id}`, title: g.name, items: visible.filter((l) => l.group_id === g.id) });
    }
    return nodes.map((n) => {
      const open = !!labelGroupOpen[n.key];
      return (
        <div key={n.key}>
          <div
            onClick={() => setLabelGroupOpen((p) => ({ ...p, [n.key]: !open }))}
            className="flex w-full items-center gap-1.5 rounded-lg px-2 py-1.5 text-xs text-ink-300 transition-colors hover:bg-ink-850 hover:text-ink-100 cursor-pointer"
          >
            <ChevronRight className={cn("size-3.5 transition-transform", open && "rotate-90")} />
            <TagIcon className="size-3.5 shrink-0 text-ink-400" />
            <span className="flex-1 text-left">{n.title}</span>
          </div>
          {open &&
            n.items.map((l) => (
              <button
                key={l.id}
                onClick={() => onSelectLabel?.(l.id)}
                className={cn(
                  "flex w-full items-center gap-2.5 rounded-lg py-1.5 pl-8 pr-2.5 text-xs transition-colors cursor-pointer",
                  activeLabelId === l.id
                    ? "bg-ink-800 text-ink-100"
                    : "text-ink-300 hover:bg-ink-850 hover:text-ink-100"
                )}
              >
                <span className="size-2.5 shrink-0 rounded-full" style={{ backgroundColor: l.color }} />
                <span className="flex-1 truncate text-left">{l.name}</span>
                {(l.mail_count ?? 0) > 0 && <Badge>{l.mail_count}</Badge>}
              </button>
            ))}
        </div>
      );
    });
  }

  return (
    <aside className="relative flex shrink-0 flex-col border-r border-ink-700 bg-ink-900" style={{ width: width ?? 250 }}>
      <div className="flex items-center gap-2 p-2.5 pb-1.5">
        <button
          onClick={onCompose}
          className="flex flex-1 items-center justify-center gap-2 rounded-lg border border-ink-600 bg-ink-850 py-2 text-sm font-semibold text-ink-100 transition-colors hover:bg-ink-800 cursor-pointer"
        >
          <PenSquare className="size-4" />
          {t("account.compose")}
        </button>
        <button
          onClick={onRefresh}
          title={t("common.refresh")}
          className="rounded-lg p-2 text-ink-400 hover:bg-ink-850 hover:text-ink-100 cursor-pointer"
        >
          <RefreshCw className="size-4" />
        </button>
      </div>

      <nav className="flex-1 space-y-1 overflow-y-auto px-2 pb-2">
        {/* 快捷视图:标题 + 「…」自定义菜单(跨账户聚合视图,对标网易邮箱大师) */}
        <div className="relative flex items-center justify-between px-2.5 pb-0.5 pt-2">
          <span className="text-[11px] font-medium text-ink-400">{t("account.virtual")}</span>
          <button
            onClick={() => setQvOpen((v) => !v)}
            title={t("qv.customize")}
            className="rounded p-0.5 text-ink-400 hover:bg-ink-850 hover:text-ink-100 cursor-pointer"
          >
            <MoreHorizontal className="size-3.5" />
          </button>
          {qvOpen && (
            <>
              <div className="fixed inset-0 z-40" onClick={() => setQvOpen(false)} />
              <div className="absolute right-2 top-full z-50 mt-1 w-44 rounded-[10px] border border-ink-700 bg-ink-900 py-1 shadow-lg">
                {QV_ALL.map((k) => (
                  <button
                    key={k}
                    onClick={() => toggleQv(k)}
                    className="flex w-full items-center gap-2 px-3 py-1.5 text-xs text-ink-200 hover:bg-ink-850 cursor-pointer"
                  >
                    <Check className={cn("size-3.5", (qv ?? QV_ALL).includes(k) ? "text-accent-400" : "text-transparent")} />
                    {t(QV_LABEL[k])}
                  </button>
                ))}
                <div className="my-1 border-t border-ink-700" />
                <button
                  onClick={() => {
                    const next = !qvHidden;
                    setQvHidden(next);
                    saveQv({ quick_views_hidden: next });
                    setQvOpen(false);
                  }}
                  className="flex w-full items-center gap-2 px-3 py-1.5 text-xs text-ink-300 hover:bg-ink-850 cursor-pointer"
                >
                  {qvHidden ? t("qv.show") : t("qv.hide")}
                </button>
              </div>
            </>
          )}
        </div>
        {QV_ALL.filter(qvVisible).map((k) => (
          <div key={k}>
            <div
              onClick={() => selectAll(k)}
              className={cn(
                "flex w-full items-center gap-1.5 rounded-lg px-2 py-1.5 text-xs transition-colors cursor-pointer",
                qvOn(k)
                  ? "bg-ink-800 text-ink-100"
                  : "text-ink-300 hover:bg-ink-850 hover:text-ink-100"
              )}
            >
              {qvChevron(k)}
              <span className={cn("size-4", qvOn(k) ? "text-accent-400" : "text-ink-400")}>
                {QV_ICON[k]}
              </span>
              <span className="flex-1 text-left">{t(QV_LABEL[k])}</span>
              {qvTotal(k) !== null && <span className="text-[10px] text-ink-500">{qvTotal(k)}</span>}
            </div>
            {viewSubRows(k, qvExpand === k)}
          </div>
        ))}

        <div className="relative flex items-center justify-between border-t border-ink-800 px-2.5 pb-0.5 pt-2 mt-2">
          <span className="text-[11px] font-medium text-ink-400">{t("account.label")}</span>
          {onOpenSettings && (
            <span className="flex items-center gap-1 text-[10px] text-ink-500">
              <button onClick={() => setAddOpen(true)} className="hover:text-ink-100 cursor-pointer">{t("account.add")}</button>
              <span>|</span>
              <button onClick={() => onOpenSettings("account", "local")} className="hover:text-ink-100 cursor-pointer">{t("account.manage")}</button>
            </span>
          )}
        </div>
        {/* 本地账号节点:展开=本账户文件夹树 + 按账户虚拟视图(对标网易邮箱列表) */}
        <div className="border-t border-ink-800 pt-2 mt-2">
          <div
            onClick={() => setLocalOpen((v) => !v)}
            className="flex w-full items-center gap-1.5 rounded-lg px-2 py-1.5 text-xs text-ink-300 transition-colors hover:bg-ink-850 hover:text-ink-100 cursor-pointer"
          >
            <button
              onClick={(e) => {
                e.stopPropagation();
                setLocalOpen((v) => !v);
              }}
              className="cursor-pointer rounded p-0.5 text-ink-400 hover:text-ink-100"
            >
              <ChevronRight className={cn("size-3.5 transition-transform", localOpen && "rotate-90")} />
            </button>
            <MailIcon className="size-3.5 shrink-0 text-ink-400" />
            <span className="min-w-0 flex-1 truncate text-left font-medium">{userEmail || "local"}</span>
            {inboxFolder?.total ? <span className="text-[10px] text-ink-500">{inboxFolder.total}</span> : null}
          </div>
          {localOpen && (
            <div className="ml-3 space-y-0.5">
              {inboxFolder && <LocalFolderRow f={inboxFolder} />}
              {["unread", "recent", "starred", "snoozed"].map((k) => (
                <LocalVirtualRow key={k} k={k} />
              ))}
              {orderedRest.flatMap((f) => [
                <LocalFolderRow key={f.key} f={f} />,
                ...(f.key === "sent"
                  ? [
                      <LocalVirtualRow key="subscriptions" k="subscriptions" />,
                      <LocalVirtualRow key="ads" k="ads" />,
                    ]
                  : []),
              ])}
              {/* 标签分组(类型/项目等)嵌套于账号节点下,对标网易截图 */}
              {renderLabelGroups()}
            </div>
          )}
        </div>

        {/* 外部账号节点(多账户树):展开=完整文件夹树,对标网易邮箱大师 */}
        <div className="border-t border-ink-800 pt-2 mt-2">
        {sortedExts.map((a) => {
          const key = `ext:${a.id}`;
          const st = extStats?.[a.id];
          const open = extOpen.includes(a.id);
          return (
            <div key={a.id}>
              <div className="group relative">
                <div
                  onClick={() => setExtOpen((prev) => open ? prev.filter((x) => x !== a.id) : [...prev, a.id])}
                  className="flex w-full items-center gap-1.5 rounded-lg px-2 py-1.5 text-xs text-ink-300 transition-colors hover:bg-ink-850 hover:text-ink-100 cursor-pointer"
                >
                  <button
                    onClick={(e) => {
                      e.stopPropagation();
                      setExtOpen((prev) => open ? prev.filter((x) => x !== a.id) : [...prev, a.id]);
                    }}
                    className="cursor-pointer rounded p-0.5 text-ink-400 hover:text-ink-100"
                  >
                    <ChevronRight className={cn("size-3.5 transition-transform", open && "rotate-90")} />
                  </button>
                  <Globe className="size-3.5 shrink-0 text-ink-400" />
                  <span className="min-w-0 flex-1 truncate text-left">{externalDisplayName(a, notes[key])}</span>
                  {st && st.total > 0 && <span className="text-[10px] text-ink-500">{st.total}</span>}
                  <button
                    onClick={(e) => {
                      e.stopPropagation();
                      setExtMenu(extMenu === a.id ? 0 : a.id);
                    }}
                    className="hidden shrink-0 cursor-pointer rounded p-0.5 text-ink-400 hover:text-ink-100 group-hover:block"
                  >
                    <MoreHorizontal className="size-3.5" />
                  </button>
                </div>
              {extMenu === a.id && (
                <>
                  <div className="fixed inset-0 z-40" onClick={() => setExtMenu(0)} />
                  <div className="absolute right-2 top-full z-50 mt-1 w-44 rounded-[10px] border border-ink-700 bg-ink-900 py-1 shadow-lg">
                    <button
                      onClick={() => { setExtMenu(0); fetchExt(a.id); }}
                      className="flex w-full items-center gap-2 px-3 py-1.5 text-left text-xs text-ink-200 hover:bg-ink-850 cursor-pointer"
                    >
                      <RefreshCw className="size-3.5" /> {t("external.fetch_now")}
                    </button>
                    <button
                      onClick={() => { setExtMenu(0); moveExt(a.id, -1); }}
                      className="flex w-full items-center gap-2 px-3 py-1.5 text-left text-xs text-ink-200 hover:bg-ink-850 cursor-pointer"
                    >
                      <ChevronRight className="size-3.5 -rotate-90" /> {t("account.move_up")}
                    </button>
                    <button
                      onClick={() => { setExtMenu(0); moveExt(a.id, 1); }}
                      className="flex w-full items-center gap-2 px-3 py-1.5 text-left text-xs text-ink-200 hover:bg-ink-850 cursor-pointer"
                    >
                      <ChevronRight className="size-3.5 rotate-90" /> {t("account.move_down")}
                    </button>
                    <button
                      onClick={() => {
                        setExtMenu(0);
                        navigator.clipboard?.writeText(externalDisplayName(a)).catch(() => {});
                      }}
                      className="flex w-full items-center gap-2 px-3 py-1.5 text-left text-xs text-ink-200 hover:bg-ink-850 cursor-pointer"
                    >
                      <Copy className="size-3.5" /> {t("account.copy_addr")}
                    </button>
                    <button
                      onClick={() => { setExtMenu(0); openNoteEdit(a.id); }}
                      className="flex w-full items-center gap-2 px-3 py-1.5 text-left text-xs text-ink-200 hover:bg-ink-850 cursor-pointer"
                    >
                      <Pencil className="size-3.5" /> {t("account.edit_note")}
                    </button>
                    {onOpenSettings && (
                      <button
                        onClick={() => { setExtMenu(0); onOpenSettings("account", `ext:${a.id}`); }}
                        className="flex w-full items-center gap-2 px-3 py-1.5 text-left text-xs text-ink-200 hover:bg-ink-850 cursor-pointer"
                      >
                        <Settings className="size-3.5" /> {t("topbar.settings")}
                      </button>
                    )}
                  </div>
                </>
              )}
              </div>
              {open && (
                <div className="ml-3 space-y-0.5">
                  {/* 外部账号文件夹树:与本地账号同结构,对标网易邮箱大师 */}
                  {[
                    a.folder,
                    "unread",
                    "recent",
                    "starred",
                    "snoozed",
                    "drafts",
                    "sent",
                    "spam",
                    "trash",
                  ].map((fk) => {
                    const f = folders.find((x) => x.key === fk);
                    if (!f) return null;
                    const isInbox = fk === a.folder;
                    const count = isInbox
                      ? (st?.total ?? 0)
                      : fk === "unread"
                        ? (st?.unread ?? 0)
                        : fk === "sent"
                          ? (st?.sent ?? 0)
                          : fk === "drafts"
                            ? (st?.drafts ?? 0)
                            : fk === "starred"
                              ? (st?.starred ?? 0)
                              : fk === "recent"
                                ? (st?.recent ?? 0)
                                : 0;
                    const on = extOn(a.id, fk);
                    return (
                      <button
                        key={fk}
                        onClick={() => selectExt(a.id, fk)}
                        className={cn(
                          "flex w-full items-center gap-2.5 rounded-lg px-2.5 py-1.5 text-xs transition-colors cursor-pointer",
                          on ? "bg-ink-800 text-ink-100" : "text-ink-400 hover:bg-ink-850 hover:text-ink-100"
                        )}
                      >
                        <span className={cn("size-4", on ? "text-accent-400" : "text-ink-400")}>
                          {f.icon}
                        </span>
                        <span className="flex-1 truncate text-left">{f.label}</span>
                        {count > 0 && <span className="text-[10px] text-ink-500">{count}</span>}
                      </button>
                    );
                  })}
                  {/* 标签分组嵌套于外部账号节点下,与本地账号保持一致 */}
                  {renderLabelGroups()}
                </div>
              )}
            </div>
          );
        })}
        </div>

        <div className="border-t border-ink-800 pt-2 mt-2">
        <button
          onClick={() => setTagMgrOpen(true)}
          className="flex w-full items-center gap-2.5 rounded-lg px-2.5 py-1.5 text-xs text-ink-400 transition-colors hover:bg-ink-850 hover:text-ink-100 cursor-pointer"
        >
          <TagIcon className="size-4" />
          <span className="flex-1 text-left">{t("tagmgr.title")}</span>
        </button>

        {/* 新建自定义文件夹 */}
        <button
          onClick={openCreate}
          className="flex w-full items-center gap-2.5 rounded-lg px-2.5 py-1.5 text-xs text-ink-400 transition-colors hover:bg-ink-850 hover:text-ink-100 cursor-pointer"
        >
          <FolderPlus className="size-4" />
          <span className="flex-1 text-left">{t("folder.new")}</span>
        </button>
        </div>
      </nav>

      {/* 添加邮箱弹窗:居中、可拖动;根据输入邮箱域名自动识别服务商,无需下拉框 */}
      {addOpen && (
        <>
          <div className="fixed inset-0 z-40 bg-black/50" onClick={() => setAddOpen(false)} />
          <div className="fixed inset-0 z-50 flex items-center justify-center p-6 pointer-events-none">
            <div
              ref={addDlg.ref}
              className="relative w-full max-w-sm pointer-events-auto rounded-card border border-ink-700 bg-ink-900 p-5 shadow-lg"
              style={addDlg.style}
              onClick={(e) => e.stopPropagation()}
            >
              <div {...addDlg.handleProps} className={cn(addDlg.handleProps.className, "mb-4 flex items-center justify-between")}>
                <div>
                  <div className="text-sm font-semibold text-ink-100">{t("addacct.title")}</div>
                  <div className="text-[11px] text-ink-500">{t("addacct.subtitle")}</div>
                </div>
                <button onClick={() => setAddOpen(false)} className="text-ink-400 hover:text-ink-100 cursor-pointer">
                  <X className="size-4" />
                </button>
              </div>
              {/* 根据已输入邮箱域名自动显示识别到的服务商(无需手动选择) */}
              {(() => {
                const preset = addEmail.includes("@") ? detectPreset(addEmail) : null;
                const { host } = addEmail.includes("@") ? deriveProvider(addEmail) : { host: "" };
                return preset ? (
                  <div className="mb-3 flex items-center gap-2">
                    <span className="rounded-md border border-ink-700 bg-ink-850 px-2.5 py-1 text-[10px] text-ink-300">
                      {t(preset.label)}
                    </span>
                    <span className="text-[10px] text-ink-500">{host}</span>
                  </div>
                ) : null;
              })()}
              {/* 同域邮箱提示:本服务器受管域名直接本地关联,无需 POP3/IMAP 外网配置(表单保留,供外域邮箱使用) */}
              {(() => {
                const at = addEmail.lastIndexOf("@");
                const domain = at > 0 ? addEmail.slice(at + 1).toLowerCase() : "";
                if (!domain || !localDomains.some((d) => d.toLowerCase() === domain)) return null;
                return (
                  <div className="mb-3 rounded-md border border-accent-500/30 bg-accent-500/10 px-2.5 py-1.5 text-[10px] leading-relaxed text-accent-300">
                    {t("addacct.local_hint").replace("{domain}", domain)}
                  </div>
                );
              })()}
              <div className="space-y-2.5">
                <Input
                  value={addEmail}
                  onChange={(e) => setAddEmail(e.target.value)}
                  placeholder={t("addacct.email_ph")}
                  autoFocus
                />
                <div className="relative">
                  <Input
                    type={showPass ? "text" : "password"}
                    value={addPass}
                    onChange={(e) => setAddPass(e.target.value)}
                    onKeyDown={(e) => e.key === "Enter" && submitAdd()}
                    placeholder={t("addacct.pass_ph")}
                    className="pr-9"
                  />
                  <button
                    onClick={() => setShowPass((v) => !v)}
                    title={t("addacct.pass_ph")}
                    className="absolute right-2.5 top-1/2 -translate-y-1/2 text-ink-400 hover:text-ink-100 cursor-pointer"
                  >
                    {showPass ? <EyeOff className="size-4" /> : <Eye className="size-4" />}
                  </button>
                </div>
                <div className="text-[11px]">
                  <button onClick={openForgot} className="text-ink-400 hover:text-ink-100 cursor-pointer">
                    {t("addacct.forgot")}
                  </button>
                </div>
                <Button className="w-full" onClick={submitAdd} disabled={addBusy}>
                  {addBusy ? t("addacct.verifying") : t("addacct.verify_add")}
                </Button>
              </div>
              {addDlg.handles}
            </div>
          </div>
        </>
      )}

      {/* 忘记密码弹窗:对标网易示例图,分网易邮箱/网易企业邮箱/其他邮箱三档找回入口 */}
      {forgotOpen && (
        <>
          <div className="fixed inset-0 z-[60] bg-black/50" onClick={() => setForgotOpen(false)} />
          <div className="fixed inset-0 z-[61] flex items-center justify-center p-6 pointer-events-none">
            <div
              ref={forgotDlg.ref}
              className="relative w-full max-w-sm pointer-events-auto rounded-card border border-ink-700 bg-ink-900 p-5 shadow-lg"
              style={forgotDlg.style}
              onClick={(e) => e.stopPropagation()}
            >
              <div {...forgotDlg.handleProps} className={cn(forgotDlg.handleProps.className, "mb-4 flex items-center justify-between")}>
                <span className="text-sm font-semibold text-ink-100">{t("addacct.forgot")}</span>
                <button onClick={() => setForgotOpen(false)} className="text-ink-400 hover:text-ink-100 cursor-pointer">
                  <X className="size-4" />
                </button>
              </div>
              <div className="space-y-4 text-xs text-ink-300">
                <div>
                  <div className="mb-2 flex items-center gap-2">
                    <span className="size-1.5 rounded-full bg-accent-500" />
                    <span>{t("addacct.forgot_netease")}</span>
                  </div>
                  <div className="flex flex-wrap gap-2">
                    {["163.com", "126.com", "yeah.net", "vip.163.com", "vip.126.com", "188.com"].map((d) => (
                      <button
                        key={d}
                        onClick={() => window.open(`https://mail.${d}`, "_blank", "noopener")}
                        className="rounded-md border border-ink-700 bg-ink-850 px-3 py-1.5 text-xs text-ink-200 hover:bg-ink-800 cursor-pointer"
                      >
                        {d}
                      </button>
                    ))}
                  </div>
                </div>
                <div className="flex items-start gap-2">
                  <span className="size-1.5 rounded-full bg-accent-500" />
                  <span>
                    {t("addacct.forgot_netease_enterprise")}{" "}
                    <button onClick={() => window.open("https://qiye.163.com/login", "_blank", "noopener")} className="text-accent-400 hover:text-accent-300 cursor-pointer">
                      {t("addacct.forgot_link")}
                    </button>
                    {t("addacct.forgot_or_admin")}
                  </span>
                </div>
                <div className="flex items-start gap-2">
                  <span className="size-1.5 rounded-full bg-accent-500" />
                  <span>{t("addacct.forgot_other")}</span>
                </div>
              </div>
              {forgotDlg.handles}
            </div>
          </div>
        </>
      )}

      {/* 标签管理弹窗(分组/标签的增删改与排序唯一入口) */}
      {tagMgrOpen && (
        <TagManager
          extAccounts={extAccounts}
          onChanged={() => {
            loadLabelGroups();
            onLabelsChanged?.();
          }}
          onClose={() => setTagMgrOpen(false)}
        />
      )}

      {/* 新建/重命名文件夹弹层 */}
      {dialog && (
        <div className="fixed inset-0 z-[60] flex items-center justify-center bg-black/50 p-6" onClick={() => setDialog(null)}>
          <div
            ref={folderDlg.ref}
            className="relative w-full max-w-xs rounded-card border border-ink-700 bg-ink-900 p-5 text-xs"
            style={folderDlg.style}
            onClick={(e) => e.stopPropagation()}
          >
            <div {...folderDlg.handleProps} className={cn(folderDlg.handleProps.className, "mb-3 flex items-center justify-between")}>
              <span className="font-semibold text-ink-100">
                {dialog.mode === "create" ? t("folder.new") : t("folder.rename")}
              </span>
              <button onClick={() => setDialog(null)} className="text-ink-400 hover:text-ink-100 cursor-pointer">
                <X className="size-4" />
              </button>
            </div>
            <Input
              value={name}
              onChange={(e) => setName(e.target.value)}
              onKeyDown={(e) => e.key === "Enter" && submit()}
              placeholder={t("folder.name_ph")}
              autoFocus
            />
            <div className="mt-4 flex justify-end gap-2">
              <Button variant="outline" size="sm" onClick={() => setDialog(null)}>{t("common.cancel")}</Button>
              <Button size="sm" onClick={submit} disabled={!name.trim()}>
                <Check className="size-3.5" /> {t("common.confirm")}
              </Button>
            </div>
            {folderDlg.handles}
          </div>
        </div>
      )}

      {/* 修改外部邮箱备注名弹窗 */}
      {noteEdit && (
        <div className="fixed inset-0 z-[60] flex items-center justify-center bg-black/50 p-6" onClick={() => setNoteEdit(null)}>
          <div
            ref={noteDlg.ref}
            className="relative w-full max-w-xs rounded-card border border-ink-700 bg-ink-900 p-5 text-xs"
            style={noteDlg.style}
            onClick={(e) => e.stopPropagation()}
          >
            <div {...noteDlg.handleProps} className={cn(noteDlg.handleProps.className, "mb-3 flex items-center justify-between")}>
              <span className="font-semibold text-ink-100">{t("account.edit_note")}</span>
              <button onClick={() => setNoteEdit(null)} className="text-ink-400 hover:text-ink-100 cursor-pointer">
                <X className="size-4" />
              </button>
            </div>
            <Input
              value={noteEdit.value}
              onChange={(e) => setNoteEdit({ ...noteEdit, value: e.target.value })}
              onKeyDown={(e) => e.key === "Enter" && saveExtNote()}
              placeholder={t("account.note_prompt")}
              autoFocus
            />
            <div className="mt-4 flex justify-end gap-2">
              <Button variant="outline" size="sm" onClick={() => setNoteEdit(null)}>{t("common.cancel")}</Button>
              <Button size="sm" onClick={saveExtNote}>
                <Check className="size-3.5" /> {t("common.save")}
              </Button>
            </div>
            {noteDlg.handles}
          </div>
        </div>
      )}

      {/* 删除文件夹二次确认(将永久删除其中邮件) */}
      {confirmDelete && (
        <ConfirmModal
          title={`${t("folder.delete")} ${confirmDelete}?`}
          message={t("folder.delete_confirm")}
          confirmLabel={t("common.confirm")}
          cancelLabel={t("common.cancel")}
          onConfirm={() => {
            onDeleteFolder(confirmDelete);
            setConfirmDelete(null);
          }}
          onClose={() => setConfirmDelete(null)}
        />
      )}

      {/* 容量进度条:超 80% 变红提醒 */}
      {quota && quota.quota_bytes > 0 && (
        <div className="border-t border-ink-700 px-2.5 py-2">
          <div className="mb-1 flex items-center justify-between text-[10px] text-ink-400">
            <span>{t("account.quota")}</span>
            <span>
              {fmtBytes(quota.used_bytes)} / {fmtBytes(quota.quota_bytes)}
            </span>
          </div>
          <div className="h-1 overflow-hidden rounded-full bg-ink-800">
            <div
              className={cn(
                "h-full rounded-full transition-all",
                (quota.used_bytes / quota.quota_bytes) >= 0.8 ? "bg-danger" : "bg-accent-500"
              )}
              style={{ width: `${Math.min(100, (quota.used_bytes / quota.quota_bytes) * 100)}%` }}
            />
          </div>
        </div>
      )}
    </aside>
  );
}
