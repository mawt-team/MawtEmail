import { lazy, Suspense, useEffect, useMemo, useRef, useState } from "react";
import { useInfiniteQuery, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Keyboard, X, Search, PanelLeftOpen, PanelLeftClose, CheckCheck, Bell, BellRing, Settings2, Paperclip, Wand2 } from "lucide-react";
import { api, externalDisplayName, type Me, type Mail, type MailDetail, type Mailbox, type Paged, type BatchAction, type BatchResult, type SearchFilterOpts, type MailLabel, type ExternalAccount, type ExternalMailStat, type CloudFile, type UserNotification } from "@/api/client";
import { Kbd, ToastHost, ConfirmModal, toast, cn, Input, PasswordInput, Button } from "@/components/ui";
import { sanitizeHtml } from "@/lib/sanitize";
import { apiBase } from "@/lib/server";
import { useAuthStore } from "@/store/auth";
import { useBrand } from "@/store/brand";
import { useDragResize } from "@/lib/useDragResize";
import { useI18n } from "@/i18n";
import { UserMenu } from "@/components/layout/UserMenu";
import IconRail, { type ModuleKey } from "@/components/layout/IconRail";
import AccountPanel from "@/components/layout/AccountPanel";
import FilterPanel from "@/components/layout/FilterPanel";
import { folderIcons, type FolderItem } from "@/components/layout/folders";
import MailList, { type MailAction } from "@/components/MailList";
import { MailFilterBar, type FilterTab, type FilterAction, type FilterMenuItem, type FilterConfigButton } from "@/components/MailFilterBar";
import MailView from "@/components/MailView";
import Compose from "@/components/Compose";
const Contacts = lazy(() => import("@/components/Contacts"));
const Calendar = lazy(() => import("@/components/Calendar"));
import Tasks from "@/components/Tasks";
import CloudFiles from "@/components/CloudFiles";
import TrackingMails from "@/components/TrackingMails";
const SettingsCenter = lazy(() => import("@/components/settings/SettingsCenter"));
import type { SettingsCat } from "@/components/settings/SettingsCenter";
import TrustedEmailSettings from "@/components/settings/TrustedEmailSettings";

const FOLDER_LABELS: Record<string, string> = {
  inbox: "folder.inbox",
  sent: "folder.sent",
  drafts: "folder.drafts",
  trash: "folder.trash",
  spam: "folder.spam",
  archive: "folder.archive",
  all_sent: "account.all_sent",
  unread: "folder.unread",
  starred: "folder.starred",
  recent: "folder.recent",
  snoozed: "folder.snoozed",
  subscriptions: "folder.subscriptions",
  ads: "folder.ads",
};

// 标签虚拟视图 key 前缀:folder 为 "label:{id}" 时查询 /labels/{id}/mails
const LABEL_FOLDER_PREFIX = "label:";

// 只读虚拟视图(列表查询白名单,不可作为移动目标)
const VIRTUAL_FOLDERS = new Set(["unread", "starred", "recent", "snoozed", "subscriptions", "ads"]);

// escHtml 完整 HTML 转义(打印/源码新窗口渲染用,防 XSS)
function escHtml(s: string): string {
  return s
    .replace(/&/g, "&amp;")
    .replace(/</g, "&lt;")
    .replace(/>/g, "&gt;")
    .replace(/"/g, "&quot;");
}

// connectSSE 用 fetch + ReadableStream 订阅 SSE:支持 Authorization 头,
// token 不落 URL/代理日志(EventSource 无法携带自定义头);自动断线重连。
function connectSSE(
  token: string,
  onEvent: (type: string, data: string) => void
): () => void {
  let closed = false;
  const abort = new AbortController();
  const scheduleRetry = (delay: number) => {
    if (closed) return;
    setTimeout(() => {
      if (!closed) void run();
    }, delay);
  };
  const run = async () => {
    try {
      const res = await fetch(`${apiBase()}/events`, {
        headers: { Authorization: `Bearer ${token}` },
        signal: abort.signal,
      });
      if (!res.ok || !res.body) {
        scheduleRetry(5000);
        return;
      }
      const reader = res.body.getReader();
      const decoder = new TextDecoder();
      let buf = "";
      let eventType = "message";
      let dataLines: string[] = [];
      const dispatch = () => {
        if (dataLines.length > 0) {
          onEvent(eventType, dataLines.join("\n"));
          dataLines = [];
        }
        eventType = "message";
      };
      for (;;) {
        const { done, value } = await reader.read();
        if (done) break;
        buf += decoder.decode(value, { stream: true });
        let idx: number;
        while ((idx = buf.indexOf("\n\n")) >= 0) {
          const frame = buf.slice(0, idx);
          buf = buf.slice(idx + 2);
          for (const line of frame.split("\n")) {
            const l = line.trim();
            if (l.startsWith("event:")) eventType = l.slice(6).trim();
            else if (l.startsWith("data:")) dataLines.push(l.slice(5).trimStart());
          }
          dispatch();
        }
      }
      scheduleRetry(5000); // 正常断开(服务端重启)后自动重连
    } catch {
      if (!closed && !abort.signal.aborted) scheduleRetry(3000);
    }
  };
  void run();
  return () => {
    closed = true;
    abort.abort();
  };
}

type FolderScope =
  | { type: "qv"; view: string }
  | { type: "local"; folder: string }
  | { type: "ext"; id: number; folder: string }
  | { type: "label"; id: number };

function parseFolderKey(folder: string): FolderScope | null {
  if (folder.startsWith("qv:")) {
    const rest = folder.slice(3);
    // 快捷视图按账号子行:qv:local:<folder> / qv:ext:<id>:<folder>
    if (rest.startsWith("local:")) return { type: "local", folder: rest.slice(6) };
    const m = rest.match(/^ext:(\d+):(.+)$/);
    if (m) return { type: "ext", id: Number(m[1]), folder: m[2] };
    return { type: "qv", view: rest };
  }
  if (folder.startsWith("local:")) return { type: "local", folder: folder.slice(6) };
  if (folder.startsWith("ext:")) {
    const m = folder.match(/^ext:(\d+):(.+)$/);
    if (m) return { type: "ext", id: Number(m[1]), folder: m[2] };
  }
  if (folder.startsWith(LABEL_FOLDER_PREFIX)) {
    const id = Number(folder.slice(LABEL_FOLDER_PREFIX.length));
    if (!Number.isNaN(id)) return { type: "label", id };
  }
  return null;
}

function actualFolder(folder: string): string {
  const p = parseFolderKey(folder);
  if (!p) return folder;
  if (p.type === "qv") return p.view;
  if (p.type === "local" || p.type === "ext") return p.folder;
  return folder;
}

// 推断当前 folder key 所属账号作用域(用于标题、分组等)
function accountScopeFromFolder(folder: string): "all" | "local" | number | null {
  const p = parseFolderKey(folder);
  if (!p || p.type === "qv") return "all";
  if (p.type === "local") return "local";
  if (p.type === "ext") return p.id;
  return null;
}

// 整理/排序选项(参考网易「整理」菜单)
const SORT_OPTIONS: { value: string; label: string }[] = [
  { value: "date_desc", label: "list.sort_date_desc" },
  { value: "date_asc", label: "list.sort_date_asc" },
  { value: "from_asc", label: "list.sort_from_asc" },
  { value: "subject_asc", label: "list.sort_subject_asc" },
  { value: "size_desc", label: "list.sort_size_desc" },
];

// 搜索筛选条件转为查询串(since/before 为 yyyy-MM-dd,before 含当天;
// 多值字段逗号连接=行内 OR,行间 AND;对标网易高级搜索面板)
function buildFilterQuery(f: SearchFilterOpts): string {
  const p: string[] = [];
  const multi = (key: string, vals?: string[]) => {
    const vs = (vals ?? []).map((s) => s.trim()).filter(Boolean);
    if (vs.length > 0) p.push(`${key}=${encodeURIComponent(vs.join(","))}`);
  };
  multi("from", f.from);
  multi("to", f.to);
  multi("subject", f.subject);
  multi("body", f.body);
  multi("attach", f.attach);
  if (f.labelIds && f.labelIds.length > 0) p.push(`label_ids=${f.labelIds.join(",")}`);
  if (f.since) p.push(`since=${encodeURIComponent(new Date(`${f.since}T00:00:00`).toISOString())}`);
  if (f.before) {
    // before 为截止日期(含当天):后端条件是 date < 次日 00:00
    const end = new Date(`${f.before}T00:00:00`).getTime() + 86_400_000;
    p.push(`before=${encodeURIComponent(new Date(end).toISOString())}`);
  }
  if (f.hasAttach !== undefined) p.push(`has_attach=${f.hasAttach ? "1" : "0"}`);
  if (f.unread !== undefined) p.push(`unread=${f.unread ? "1" : "0"}`);
  if (f.important !== undefined) p.push(`important=${f.important ? "1" : "0"}`);
  if (f.externalId) p.push(`external_id=${f.externalId}`);
  if (f.folder) p.push(`folder=${encodeURIComponent(f.folder)}`);
  return p.length > 0 ? `&${p.join("&")}` : "";
}

// 已生效筛选条件的可移除 chip 列表
function buildFilterChips(f: SearchFilterOpts, t: (k: string) => string): { key: string; label: string }[] {
  const chips: { key: string; label: string }[] = [];
  const multiChip = (key: string, label: string, vals?: string[]) => {
    const vs = (vals ?? []).map((s) => s.trim()).filter(Boolean);
    if (vs.length > 0) chips.push({ key, label: `${label} ${vs.join(" / ")}` });
  };
  multiChip("from", t("search.chip_from"), f.from);
  multiChip("to", t("search.chip_to"), f.to);
  multiChip("subject", t("search.subject"), f.subject);
  multiChip("body", t("search.body"), f.body);
  multiChip("attach", t("search.attach"), f.attach);
  if (f.labelIds && f.labelIds.length > 0) chips.push({ key: "labelIds", label: `${t("search.labels")} ×${f.labelIds.length}` });
  if (f.since) chips.push({ key: "since", label: `${t("search.chip_since")} ${f.since}` });
  if (f.before) chips.push({ key: "before", label: `${t("search.chip_before")} ${f.before}` });
  if (f.hasAttach !== undefined) {
    chips.push({ key: "hasAttach", label: f.hasAttach ? t("search.filter_attach_yes") : t("search.filter_attach_no") });
  }
  if (f.unread !== undefined) chips.push({ key: "unread", label: f.unread ? t("search.only_unread") : t("search.only_read") });
  if (f.important !== undefined) chips.push({ key: "important", label: f.important ? t("search.flag_yes") : t("search.flag_no") });
  if (f.folder) chips.push({ key: "folder", label: `${t("search.chip_folder")} ${t(`folder.${f.folder}`)}` });
  return chips;
}

// 新邮件提示音:Web Audio 生成短音,不引入音频资源文件
function playNewMailBeep() {
  try {
    const Ctor =
      window.AudioContext ||
      (window as unknown as { webkitAudioContext?: typeof AudioContext }).webkitAudioContext;
    if (!Ctor) return;
    const ctx = new Ctor();
    const osc = ctx.createOscillator();
    const gain = ctx.createGain();
    osc.type = "sine";
    osc.frequency.value = 880;
    gain.gain.setValueAtTime(0.12, ctx.currentTime);
    gain.gain.exponentialRampToValueAtTime(0.001, ctx.currentTime + 0.3);
    osc.connect(gain);
    gain.connect(ctx.destination);
    osc.start();
    osc.stop(ctx.currentTime + 0.3);
    osc.onended = () => {
      void ctx.close().catch(() => {});
    };
  } catch {
    /* 音频不可用不影响功能 */
  }
}

// 列宽拖拽调整:localStorage 持久化,限制 min/max 范围
function useColWidth(key: string, initial: number, min: number, max: number) {
  const [w, setW] = useState(() => {
    try {
      const v = Number(localStorage.getItem(`mawt-col-${key}`));
      if (v >= min && v <= max) return v;
    } catch {
      /* localStorage 不可用时忽略 */
    }
    return initial;
  });
  useEffect(() => {
    try {
      localStorage.setItem(`mawt-col-${key}`, String(w));
    } catch {
      /* 忽略 */
    }
  }, [key, w]);
  function startDrag(e: React.MouseEvent) {
    e.preventDefault();
    const startX = e.clientX;
    const startW = w;
    document.body.style.userSelect = "none";
    const move = (ev: MouseEvent) => setW(Math.min(max, Math.max(min, startW + ev.clientX - startX)));
    const up = () => {
      document.body.style.userSelect = "";
      window.removeEventListener("mousemove", move);
      window.removeEventListener("mouseup", up);
    };
    window.addEventListener("mousemove", move);
    window.addEventListener("mouseup", up);
  }
  return { w, startDrag };
}

// 拖拽分隔条:左右拖动调整相邻两列宽度(移动端隐藏)
function DragHandle({ onStart }: { onStart: (e: React.MouseEvent) => void }) {
  return (
    <div
      onMouseDown={onStart}
      className="relative z-10 -ml-[3px] hidden w-1.5 shrink-0 cursor-col-resize transition-colors hover:bg-accent-400 active:bg-accent-500 md:block"
    />
  );
}

export default function Mailbox() {
  const qc = useQueryClient();
  const token = useAuthStore((s) => s.token);
  const user = useAuthStore((s) => s.user);
  const setUser = useAuthStore((s) => s.setUser);
  const brandName = useBrand((s) => s.siteName);
  const { t, lang } = useI18n();

  // Refresh persisted sessions so accounts created before this feature cannot skip first-use binding.
  useEffect(() => {
    api.get<Me>("/me").then(setUser).catch(() => {});
  }, [setUser]);

  // 通知偏好(服务端持久化);SSE 处理器经 ref 读取,避免重建 EventSource
  const { data: prefs } = useQuery({
    queryKey: ["prefs"],
    queryFn: () => api.get<{ notify_enabled: boolean; notify_sound: boolean; list_density?: string; reply_prefix?: string; account_notes?: string; organize_auto_filter_important?: boolean; organize_auto_classify_label?: boolean; account_default_collapsed?: boolean }>("/prefs"),
    staleTime: 60_000,
  });
  const notifyRef = useRef({ enabled: false, sound: false });
  notifyRef.current = { enabled: !!prefs?.notify_enabled, sound: !!prefs?.notify_sound };

  // 会话内通知聚合(顶栏铃铛):新邮件/日历提醒/异常登录
  const [notifications, setNotifications] = useState<{ id: number; kind: string; text: string; ts: number }[]>([]);
  const loadNotifications = async () => {
    try {
      const items = await api.get<UserNotification[]>("/notifications");
      setNotifications((items ?? []).map((n) => ({ id: n.id, kind: n.kind, text: n.title || n.content, ts: new Date(n.created_at).getTime() })));
    } catch { /* notification loading is non-critical */ }
  };
  useEffect(() => { void loadNotifications(); }, [token]);
  const pushNotif = (kind: string, text: string) =>
    setNotifications((prev) =>
      [{ id: Date.now() + Math.random(), kind, text, ts: Date.now() }, ...prev].slice(0, 20)
    );

  // SSE 实时新邮件通知:收到 new_mail 事件即刷新列表/未读数。
  // 用 fetch 流式连接(Authorization 头),token 不落 URL/代理日志。
  useEffect(() => {
    if (!token) return;
    const refresh = () => {
      qc.invalidateQueries({ queryKey: ["mails"] });
      qc.invalidateQueries({ queryKey: ["search"] });
      qc.invalidateQueries({ queryKey: ["mailboxes"] });
    };
    // 多标签页同步:通知其他标签页刷新(BroadcastChannel)
    const bc = "BroadcastChannel" in window ? new BroadcastChannel("mawt-invalidate") : null;
    if (bc) {
      bc.onmessage = refresh;
    }
    const broadcast = () => bc?.postMessage("refresh");
    const handlers: Record<string, (data: string) => void> = {
      new_mail: () => {
        refresh();
        broadcast();
        pushNotif("mail", t("mailbox.new_mail"));
        void loadNotifications();
        // 桌面通知:偏好启用 + 授权 + 页面在后台时弹出
        try {
          if (
            notifyRef.current.enabled &&
            "Notification" in window &&
            Notification.permission === "granted" &&
            document.hidden
          ) {
            new Notification(useBrand.getState().siteName, { body: t("mailbox.new_mail"), tag: "new-mail" });
          }
          // 提示音:偏好启用 + 页面在后台时播放
          if (notifyRef.current.sound && document.hidden) {
            playNewMailBeep();
          }
        } catch {
          /* 通知失败不影响功能 */
        }
      },
      login_alert: () => { setLoginAlert(true); void loadNotifications(); },
      // 邮件群 @成员提醒:触发铃铛刷新
      mention: () => {
        setMentionSignal((n) => n + 1);
        pushNotif("mail", t("mailbox.new_mention"));
      },
      // 公告发布/更新:触发铃铛重新拉取公告列表
      announcement: () => setAnnounceSignal((n) => n + 1),
      // 日历事件提醒到点:toast 提示(后台时补桌面通知)
      calendar_reminder: (data) => {
        let title = t("calendar.reminder_title");
        try {
          const parsed = JSON.parse(data) as { title?: string };
          if (parsed.title) title = `${title}: ${parsed.title}`;
        } catch { /* 忽略解析失败 */ }
        pushNotif("calendar", title);
        toast(title);
        try {
          if (notifyRef.current.enabled && "Notification" in window && Notification.permission === "granted" && document.hidden) {
            new Notification(useBrand.getState().siteName, { body: title, tag: "calendar-reminder" });
          }
        } catch { /* 忽略 */ }
      },
      // 待办任务提醒到点:与日历提醒同一处理方式
      task_reminder: (data) => {
        let title = t("tasks.reminder");
        try {
          const parsed = JSON.parse(data) as { title?: string };
          if (parsed.title) title = `${title}: ${parsed.title}`;
        } catch { /* 忽略解析失败 */ }
        pushNotif("calendar", title);
        toast(title);
        try {
          if (notifyRef.current.enabled && "Notification" in window && Notification.permission === "granted" && document.hidden) {
            new Notification(useBrand.getState().siteName, { body: title, tag: "task-reminder" });
          }
        } catch { /* 忽略 */ }
      },
    };
    const disconnect = connectSSE(token, (type, data) => handlers[type]?.(data));
    return () => {
      disconnect();
      bc?.close();
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [token, qc]);

  const [module, setModule] = useState<ModuleKey>("mail");
  const [mentionSignal, setMentionSignal] = useState(0); // SSE mention 事件计数(IconRail 据此刷新 @提醒)
  const [announceSignal, setAnnounceSignal] = useState(0); // SSE announcement 事件计数(IconRail 据此刷新公告)
  const [settingsCat, setSettingsCat] = useState<SettingsCat | null>(null);
  const [settingsInitialAccount, setSettingsInitialAccount] = useState<string | undefined>(undefined);
  const [folder, setFolder] = useState("qv:inbox");
  const [selectedId, setSelectedId] = useState<number | null>(null);
  const [search, setSearch] = useState("");
  const [searchFilter, setSearchFilter] = useState<SearchFilterOpts>({});
  // 往来邮件视图:临时按发件人/收件人过滤,复用搜索接口
  const [correspondenceEmail, setCorrespondenceEmail] = useState<string | null>(null);
  // 邮件列表排序(整理菜单):date/from/subject/size + _asc/_desc
  const [sort, setSort] = useState("date_desc");
  // 「管理」整合弹层(排序/分组 + 高级筛选,自图标轨移入列表头单一入口)
  const [manageOpen, setManageOpen] = useState(false);
  const [filterDraft, setFilterDraft] = useState<SearchFilterOpts>({});
  // 账户页签/分组/快捷筛选(V8 G 组,对标网易列表顶栏)
  const [acctTab, setAcctTab] = useState<string>("all"); // all | local | <extId>
  const [groupMode, setGroupMode] = useState<"none" | "account">(() => {
    try { return localStorage.getItem("mawt-list-group") === "account" ? "account" : "none"; } catch { return "none"; }
  });
  const [quick, setQuick] = useState({ unread: false, important: false, attach: false, atme: false });
  // 「最新查看」类型筛选(recent 视图):""=全部;viewed/replied/forwarded/edited/starred
  const [recentType, setRecentType] = useState<"" | "viewed" | "replied" | "forwarded" | "edited" | "starred">("");

  // 收件箱分类 chips(单账号视图,对标网易「类型▾/全部/账单/…/未分类/+」):
  // catDim=维度(标签分组名,""=全部标签);catFilter=null 全部 | 标签 id | "none" 未分类
  const [catDim, setCatDim] = useState("");
  const [catFilter, setCatFilter] = useState<number | "none" | null>(null);
  // 单账号收件箱「优先显示」: all=全部邮件, uncat=未分类邮件
  const [priorityShow, setPriorityShow] = useState<"all" | "uncat">("all");
  // 「+」新建标签面板
  const [catNewOpen, setCatNewOpen] = useState(false);
  const [catNewName, setCatNewName] = useState("");
  const [catNewGroup, setCatNewGroup] = useState("");
  const [composeOpen, setComposeOpen] = useState(false);
  const [composeTo, setComposeTo] = useState<string | undefined>();
  const [composeSubject, setComposeSubject] = useState<string | undefined>();
  const [composeBody, setComposeBody] = useState<string | undefined>();
  const [composeHtml, setComposeHtml] = useState<string | undefined>();
  const [composeInReplyTo, setComposeInReplyTo] = useState<string | undefined>();
  const [composeForwardOf, setComposeForwardOf] = useState<number | undefined>();
  const [composeFiles, setComposeFiles] = useState<File[] | undefined>();
  // 从云文件页「写信发送」带入的云附件
  const [composeCloudFiles, setComposeCloudFiles] = useState<CloudFile[] | undefined>();
  const [draftId, setDraftId] = useState<number | undefined>();
  const [draftBody, setDraftBody] = useState<string | undefined>();
  const [draftHtml, setDraftHtml] = useState<string | undefined>();
  // 批量选择(checkbox 多选)
  const [selectedIds, setSelectedIds] = useState<Set<number>>(new Set());
  // 异常登录告警横幅(短时多次登录失败)
  const [loginAlert, setLoginAlert] = useState(false);
  const [showShortcuts, setShowShortcuts] = useState(false);
  // 快捷键提示浮层:仅标题行可拖动 + 四边四角可缩放
  const shortcutDlg = useDragResize({ minW: 260, minH: 160 });
  // 撤回待发任务的二次确认
  const [confirmWithdraw, setConfirmWithdraw] = useState<number | null>(null);
  // 全部删除(I35)二次确认
  const [confirmDeleteAll, setConfirmDeleteAll] = useState(false);
  // 列宽拖拽(账户列 180–360、列表列 300–640,持久化)
  const accountCol = useColWidth("account", 250, 180, 360);
  const listCol = useColWidth("list", 400, 300, 640);
  // 侧栏折叠状态(localStorage 持久化)
  const [collapsed, setCollapsed] = useState(() => {
    try {
      return localStorage.getItem("mawt-col-collapsed") === "1";
    } catch {
      return false;
    }
  });
  function toggleCollapsed() {
    setCollapsed((v) => {
      const n = !v;
      try {
        localStorage.setItem("mawt-col-collapsed", n ? "1" : "0");
      } catch {
        /* 忽略 */
      }
      return n;
    });
  }

  // 列表「…」:新邮件提醒开关(prefs 合并保存)
  function toggleNotifyPref() {
    const next = !(prefs?.notify_enabled ?? false);
    api
      .get<Record<string, unknown>>("/prefs")
      .then((c) => api.put("/prefs", { ...c, notify_enabled: next }))
      .then(() => qc.invalidateQueries({ queryKey: ["prefs"] }))
      .catch(() => toast(t("settings.save_failed")));
  }

  // 整理:收到新邮件时自动筛选重要邮件
  function toggleAutoFilterImportant() {
    const next = !autoFilterImportant;
    api
      .get<Record<string, unknown>>("/prefs")
      .then((c) => api.put("/prefs", { ...c, organize_auto_filter_important: next }))
      .then(() => qc.invalidateQueries({ queryKey: ["prefs"] }))
      .catch(() => toast(t("settings.save_failed")));
  }

  // 整理:收到新邮件时自动分类打标
  function toggleAutoClassifyLabel() {
    const next = !autoClassifyLabel;
    api
      .get<Record<string, unknown>>("/prefs")
      .then((c) => api.put("/prefs", { ...c, organize_auto_classify_label: next }))
      .then(() => qc.invalidateQueries({ queryKey: ["prefs"] }))
      .catch(() => toast(t("settings.save_failed")));
  }

  // 批量下载选中邮件的附件
  async function downloadBatchAttachments() {
    if (selectedIds.size === 0) {
      toast(t("list.no_selection"));
      return;
    }
    const tk = useAuthStore.getState().token;
    try {
      const resp = await fetch(`${apiBase()}/mails/attachments/download-batch`, {
        method: "POST",
        headers: {
          "Content-Type": "application/json",
          ...(tk ? { Authorization: `Bearer ${tk}` } : {}),
        },
        body: JSON.stringify({ ids: Array.from(selectedIds) }),
      });
      if (!resp.ok) throw new Error("download failed");
      const blob = await resp.blob();
      const url = URL.createObjectURL(blob);
      const a = document.createElement("a");
      a.href = url;
      a.download = "batch-attachments.zip";
      a.click();
      URL.revokeObjectURL(url);
    } catch {
      toast(t("list.download_attach_failed"));
    }
  }

  // 应用安全锁:加载/回前台/15 分钟无操作时锁定;解锁走服务端校验
  const [locked, setLocked] = useState(false);
  const [lockPass, setLockPass] = useState("");
  const [lockErr, setLockErr] = useState("");
  const lockedRef = useRef(locked);
  useEffect(() => { lockedRef.current = locked; }, [locked]);
  useEffect(() => {
    // 空闲自动锁定:鼠标/键盘超过 15 分钟未操作且锁已开启 → 重新锁定
    const IDLE_MS = 15 * 60 * 1000;
    let lastActive = Date.now();
    let idleTimer = 0;
    const onActivity = () => { lastActive = Date.now(); };
    const check = () =>
      api
        .get<{ enabled: boolean }>("/lock/status")
        .then((r) => {
          if (r.enabled) setLocked(true);
        })
        .catch(() => {});
    const checkIdle = () => {
      if (!lockedRef.current && Date.now() - lastActive >= IDLE_MS) check();
    };
    check();
    const evts = ["mousemove", "keydown", "click", "scroll", "touchstart"];
    evts.forEach((e) => window.addEventListener(e, onActivity));
    const onVis = () => {
      if (document.visibilityState === "visible") check();
    };
    document.addEventListener("visibilitychange", onVis);
    idleTimer = window.setInterval(checkIdle, 30_000);
    return () => {
      evts.forEach((e) => window.removeEventListener(e, onActivity));
      document.removeEventListener("visibilitychange", onVis);
      window.clearInterval(idleTimer);
    };
  }, []);
  function unlock() {
    api
      .post("/lock/verify", { password: lockPass })
      .then(() => {
        setLocked(false);
        setLockPass("");
        setLockErr("");
      })
      .catch(() => setLockErr(t("lock.wrong")));
  }
  // Ctrl+K 聚焦全局搜索(搜索框位于列表标题栏)
  const searchRef = useRef<HTMLInputElement>(null);
  useEffect(() => {
    function onKey(e: KeyboardEvent) {
      if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === "k") {
        e.preventDefault();
        searchRef.current?.focus();
      }
    }
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, []);

  // 未读数
  const { data: boxes, refetch: refetchBoxes } = useQuery({
    queryKey: ["mailboxes"],
    queryFn: () => api.get<Mailbox[]>("/mailboxes"),
    refetchInterval: 30_000,
  });

  // 自定义文件夹(与 IMAP 共享登记)
  const { data: customFolders = [] } = useQuery({
    queryKey: ["folders"],
    queryFn: () => api.get<string[]>("/folders"),
  });

  // 邮件标签(左侧栏「标签」分组,参考网易类型区;当前侧栏展示本地账号标签)
  const { data: labels = [] } = useQuery({
    queryKey: ["labels", 0],
    queryFn: () => api.get<MailLabel[]>("/labels?account_id=0"),
  });
  // 外部账号与统计(多账户侧栏)
  const { data: extAccounts = [] } = useQuery({
    queryKey: ["ext-accounts"],
    queryFn: () => api.get<ExternalAccount[]>("/external-accounts"),
    staleTime: 60_000,
  });
  const { data: extStatsList = [] } = useQuery({
    queryKey: ["ext-stats"],
    queryFn: () => api.get<ExternalMailStat[]>("/external-accounts/stats"),
    staleTime: 30_000,
  });
  const extStats = useMemo(() => Object.fromEntries(extStatsList.map((s) => [s.id, s])), [extStatsList]);
  // 整理偏好:收到新邮件时自动筛选重要邮件 / 自动分类打标
  const autoFilterImportant = !!prefs?.organize_auto_filter_important;
  const autoClassifyLabel = !!prefs?.organize_auto_classify_label;

  // 账户别名(G21/G22:页签与组头显示备注名,来自 prefs.account_notes)
  const meEmail = useAuthStore((s) => s.user?.email) ?? "";
  const localName = meEmail.split("@")[0] || "local";
  const accountNotes = useMemo(() => {
    try {
      return JSON.parse(prefs?.account_notes ?? "{}") as Record<string, string>;
    } catch {
      return {} as Record<string, string>;
    }
  }, [prefs]);
  const extAlias = (a: ExternalAccount) =>
    accountNotes[`ext:${a.id}`] ?? accountNotes[String(a.id)] ?? externalDisplayName(a);
  const accountNameOf = (m: Mail) => {
    const a = m.external_account_id ? extAccounts.find((x) => x.id === m.external_account_id) : undefined;
    return a ? extAlias(a) : localName;
  };
  // 当前选中标签 id(仅在 folder 为 label:{id} 时有值)
  const scope = parseFolderKey(folder);
  const activeLabelId = scope?.type === "label" ? scope.id : null;

  // 分类 chips 派生数据(收件箱顶栏 / 标签视图顶栏):
  // 分组维度动态收集(对标网易 类型/项目/进度/优先级 的标签分组)
  const labelGroups = useMemo(() => {
    const gs: string[] = [];
    for (const l of labels) {
      const g = l.group ?? "";
      if (!gs.includes(g)) gs.push(g);
    }
    return gs;
  }, [labels]);
  const dimLabels = useMemo(
    () => labels.filter((l) => (catDim === "" ? true : (l.group ?? "") === catDim)),
    [labels, catDim]
  );
  // 标签视图:当前标签所属分组的所有标签(顶栏同组快速切换,对标网易分类页的标签值 chips)
  const activeDimLabel = activeLabelId !== null ? labels.find((l) => l.id === activeLabelId) : undefined;
  const labelViewGroup = activeDimLabel
    ? labels.filter((l) => (l.group ?? "") === (activeDimLabel.group ?? ""))
    : [];
  // 切换视图/账户时重置分类筛选与快捷筛选(它们是「当前视图内」的临时筛选,对标网易切页即还原)
  useEffect(() => {
    setCatFilter(null);
    setCatDim("");
    setPriorityShow("all");
    setCatNewOpen(false);
    setQuick({ unread: false, important: false, attach: false, atme: false });
    setRecentType("");
  }, [folder, acctTab]);

  // 「+」新建标签(创建后直接选中该分类)
  async function createCatLabel() {
    const name = catNewName.trim();
    if (!name) return;
    try {
      const created = await api.post<MailLabel>("/labels", { name, group: catNewGroup.trim(), account_id: 0 });
      qc.invalidateQueries({ queryKey: ["labels", 0] });
      setCatFilter(created.id);
      setCatNewName("");
      setCatNewGroup("");
      setCatNewOpen(false);
    } catch (e) {
      toast(e instanceof Error ? e.message : t("settings.save_failed"));
    }
  }
  // 当前选中外部账号(从 folder key 推导)
  const extSel = scope?.type === "ext" ? scope.id : null;
  const extAcc = extSel !== null ? extAccounts.find((a) => a.id === extSel) : undefined;
  const folderAccount = accountScopeFromFolder(folder);
  // 批量操作中 external_id 参数:qv=0(全部), local=-1, ext=id
  const scopeExternalId = scope?.type === "qv" ? 0 : scope?.type === "local" ? -1 : scope?.type === "ext" ? scope.id : 0;

  // 邮箱容量(进度条展示)
  const { data: quota } = useQuery({
    queryKey: ["quota"],
    queryFn: () => api.get<{ used_bytes: number; quota_bytes: number }>("/quota"),
    refetchInterval: 300_000,
  });

  // 文档标题未读角标:(N) 站点名(SSE/轮询刷新 boxes 后自动同步)
  const inboxUnread = boxes?.find((b) => b.name === "inbox")?.unread ?? 0;
  useEffect(() => {
    const base = brandName || "MawtEmail";
    document.title = inboxUnread > 0 ? `(${inboxUnread}) ${base}` : base;
    return () => {
      document.title = base;
    };
  }, [inboxUnread, brandName]);

  const folders: FolderItem[] = useMemo(
    () =>
      [
        ...["inbox", "sent", "drafts", "trash", "spam", "archive", "unread", "starred", "recent", "snoozed", "subscriptions", "ads"].map((key) => ({
          key,
          label: t(FOLDER_LABELS[key]),
          icon: folderIcons[key as keyof typeof folderIcons],
          unread: boxes?.find((b) => b.name === key)?.unread ?? 0,
          total: boxes?.find((b) => b.name === key)?.total ?? 0,
          virtual: VIRTUAL_FOLDERS.has(key),
        })),
        // 自定义文件夹:文件夹树末尾追加
        ...customFolders.map((f) => ({
          key: f,
          label: f,
          icon: folderIcons.archive,
          unread: boxes?.find((b) => b.name === f)?.unread ?? 0,
          total: boxes?.find((b) => b.name === f)?.total ?? 0,
          virtual: false,
          custom: true,
        })),
      ],
    [boxes, t, customFolders]
  );

  // 邮件列表(搜索时用搜索接口),无限滚动分页
  const searching = search.trim().length > 0 || correspondenceEmail !== null;
  const filterActive = Object.values(searchFilter).some((v) =>
    Array.isArray(v) ? v.length > 0 : v !== undefined && v !== ""
  ) || correspondenceEmail !== null;
  // 快捷筛选 + 账户页签查询串(G21–24)
  const quickQs =
    (quick.unread ? "&unread=1" : "") + (quick.important ? "&important=1" : "") +
    (quick.attach ? "&has_attach=1" : "") + (quick.atme ? "&at_me=1" : "");
  const tabQs = acctTab === "all" ? "" : acctTab === "local" ? "&external_id=-1" : `&external_id=${acctTab}`;
  // 收件箱分类筛选串(单账号收件箱顶栏分类 chips;标签视图走 /labels/{id}/mails,不叠加)
  const catQs =
    catFilter === "none" ? "&no_label=1" : typeof catFilter === "number" ? `&label_ids=${catFilter}` : "";
  const PAGE_SIZE = 30;
  // 往来邮件视图的搜索过滤条件
  const correspondenceFilter: SearchFilterOpts = correspondenceEmail
    ? { from: [correspondenceEmail], to: [correspondenceEmail] }
    : {};
  const activeSearchFilter = correspondenceEmail ? correspondenceFilter : searchFilter;

  const listQuery = useInfiniteQuery({
    queryKey: searching
      ? ["search", correspondenceEmail ?? search, activeSearchFilter, quick, acctTab]
      : ["mails", folder, sort, quick, acctTab, catFilter, recentType],
    queryFn: ({ pageParam }) => {
      // 标签视图:按标签查询邮件
      if (!searching && activeLabelId !== null) {
        return api.get<Paged<Mail>>(`/labels/${activeLabelId}/mails?page=${pageParam}&size=${PAGE_SIZE}`);
      }
      const af = actualFolder(folder);
      // 「最新查看」类型筛选串(recent 视图专属,后端仅对该视图生效)
      const recentQs = af === "recent" && recentType ? `&recent_type=${recentType}` : "";
      // 外部账号且非虚拟视图:使用代收文件夹
      const viewFolder = extAcc && !VIRTUAL_FOLDERS.has(af) ? extAcc.folder : af;
      // external_id 由 folder scope 决定:qv=不传, local=-1, ext:id=id
      const scopeExtParam = scope?.type === "qv" ? "" : scope?.type === "local" ? "&external_id=-1" : scope?.type === "ext" ? `&external_id=${scope.id}` : "";
      const q = correspondenceEmail ? "" : search.trim();
      return searching
        ? api.get<Paged<Mail>>(`/search?q=${encodeURIComponent(q)}&page=${pageParam}&size=${PAGE_SIZE}${buildFilterQuery(activeSearchFilter)}${quickQs}${tabQs}`)
        : api.get<Paged<Mail>>(`/mails?folder=${viewFolder}&page=${pageParam}&size=${PAGE_SIZE}&sort=${sort}${scopeExtParam}${quickQs}${tabQs}${catQs}${recentQs}`);
    },
    initialPageParam: 1,
    getNextPageParam: (last, pages) =>
      last.items.length < PAGE_SIZE ? undefined : pages.length + 1,
  });
  const mails = useMemo(
    () => listQuery.data?.pages.flatMap((p) => p.items) ?? [],
    [listQuery.data]
  );
  // 当前文件夹作用域(列表顶栏与分组共用)
  const af = actualFolder(folder);
  const isAggregate = scope?.type === "qv";
  const isInbox = af === "inbox";
  const isSingleAccountInbox = isInbox && !isAggregate;
  // 按邮箱备注名分组仅在多账号视图生效;单账号收件箱禁用(列表本身就是单账号)
  const enableAccountGrouping = groupMode === "account" && !isSingleAccountInbox;
  // 草稿箱/所有草稿/所有已发送:整个顶栏筛选操作区(齿轮+搜索框+右侧操作)整块隐藏,只留标题
  const hideTopFilterBar = af === "drafts" || af === "all_sent";

  // G22:按账户分组时客户端按组名排序,保证组头连续
  const displayMails = useMemo(
    () =>
      enableAccountGrouping
        ? [...mails].sort((a, b) => accountNameOf(a).localeCompare(accountNameOf(b), "zh"))
        : mails,
    // eslint-disable-next-line react-hooks/exhaustive-deps
    [mails, enableAccountGrouping, extAccounts, accountNotes, localName]
  );

  // 详情(读取后自动标记已读);草稿删除后旧详情可能 404,不重试
  const detailQuery = useQuery({
    queryKey: ["mail", selectedId],
    queryFn: () => api.get<MailDetail>(`/mails/${selectedId}`),
    enabled: selectedId !== null,
    retry: false,
  });

  const invalidateAll = () => {
    qc.invalidateQueries({ queryKey: ["mails"] });
    qc.invalidateQueries({ queryKey: ["search"] });
    qc.invalidateQueries({ queryKey: ["mailboxes"] });
    // 详情查询不在此失效:它随 selectedId 变化自动重建;
    // 若在此失效,发送/删除草稿后会立即重取已删除邮件的详情(404)
  };

  const deleteMutation = useMutation({
    mutationFn: (id: number) => api.del(`/mails/${id}`),
    onSuccess: () => {
      setSelectedId(null);
      invalidateAll();
    },
  });

  const toggleReadMutation = useMutation({
    mutationFn: ({ id, isRead }: { id: number; isRead: boolean }) =>
      api.patch<Mail>(`/mails/${id}`, { is_read: isRead }),
    onSuccess: (_d, v) => {
      // 详情 GET 会自动置已读,不能重取;直接把已读态写入详情缓存,按钮文案即时同步
      qc.setQueryData<MailDetail>(["mail", v.id], (old) => (old ? { ...old, is_read: v.isRead } : old));
      invalidateAll();
    },
  });

  const starMutation = useMutation({
    mutationFn: ({ id, starred, pinned }: { id: number; starred?: boolean; pinned?: boolean }) =>
      api.patch<Mail>(`/mails/${id}`, { starred, pinned }),
    onSuccess: (_d, v) => {
      qc.invalidateQueries({ queryKey: ["mail", v.id] });
      invalidateAll();
    },
  });

  // 查看与某发件人的往来邮件:用全局搜索按 from/to 同时过滤
  function loadCorrespondence(email: string) {
    const q = email.trim();
    if (!q) return;
    setSearch("");
    setCorrespondenceEmail(q);
  }

  // 关闭往来邮件视图,恢复到普通列表
  function closeCorrespondence() {
    setCorrespondenceEmail(null);
    setSearchFilter({});
  }

  // 右键菜单动作统一处理(列表右键 -> 回复/标记/移动/删除等)
  function handleMailAction(m: Mail, action: MailAction, data?: string) {
    const patch = (body: Record<string, unknown>) =>
      api
        .patch(`/mails/${m.id}`, body)
        .then(() => invalidateAll())
        .catch((e) => toast(e instanceof Error ? e.message : t("settings.save_failed")));
    switch (action) {
      case "reply":
        openCompose({
          to: m.from,
          subject: m.subject?.startsWith("Re:") ? m.subject : `Re: ${m.subject || ""}`.trim(),
        });
        break;
      case "reply_all": {
        const me = useAuthStore.getState().user?.email?.toLowerCase();
        const parts = [m.from, ...(m.to || "").split(/[,;]/).map((s) => s.trim())].filter(
          (a) => a && a.toLowerCase() !== me
        );
        openCompose({
          to: Array.from(new Set(parts)).join(","),
          subject: m.subject?.startsWith("Re:") ? m.subject : `Re: ${m.subject || ""}`.trim(),
        });
        break;
      }
      case "forward":
        openCompose({
          subject: m.subject?.startsWith("Fw:") ? m.subject : `Fw: ${m.subject || ""}`.trim(),
          forwardOf: m.id,
        });
        break;
      case "read":
        void patch({ is_read: true });
        break;
      case "unread":
        void patch({ is_read: false });
        break;
      case "star":
        void patch({ starred: true });
        break;
      case "unstar":
        void patch({ starred: false });
        break;
      case "important":
        void patch({ important: true });
        break;
      case "unimportant":
        void patch({ important: false });
        break;
      case "pin":
        void patch({ pinned: true });
        break;
      case "unpin":
        void patch({ pinned: false });
        break;
      case "snooze_1h":
        void patch({ snooze_until: Math.floor(Date.now() / 1000) + 3600 });
        break;
      case "snooze_tonight": {
        const d = new Date();
        d.setHours(21, 0, 0, 0);
        if (d.getTime() <= Date.now()) d.setDate(d.getDate() + 1);
        void patch({ snooze_until: Math.floor(d.getTime() / 1000) });
        break;
      }
      case "snooze_tomorrow": {
        const d = new Date();
        d.setDate(d.getDate() + 1);
        d.setHours(9, 0, 0, 0);
        void patch({ snooze_until: Math.floor(d.getTime() / 1000) });
        break;
      }
      case "snooze_nextweek": {
        const d = new Date();
        d.setDate(d.getDate() + 7);
        d.setHours(9, 0, 0, 0);
        void patch({ snooze_until: Math.floor(d.getTime() / 1000) });
        break;
      }
      case "snooze_clear":
        void patch({ snooze_until: 0 });
        break;
      case "archive":
        batchMutation.mutate({ ids: [m.id], action: "move", folder: "archive" });
        break;
      case "spam":
        batchMutation.mutate({ ids: [m.id], action: "move", folder: "spam" });
        break;
      case "trash":
        batchMutation.mutate({ ids: [m.id], action: "delete" });
        break;
      case "task":
        // 标为待办(I30):创建置顶待办
        api
          .post("/tasks", { title: m.subject || t("view.no_subject"), mail_id: m.id, pinned: true })
          .then(() => toast(t("tasks.added")))
          .catch((e) => toast(e instanceof Error ? e.message : t("settings.save_failed")));
        break;
      case "forward_attach": {
        // 转发为附件(I29):拉取原邮件 raw 作为 .eml 附件打开写信
        const tk = useAuthStore.getState().token;
        fetch(`${apiBase()}/mails/${m.id}/raw`, { headers: tk ? { Authorization: `Bearer ${tk}` } : {} })
          .then((res) => (res.ok ? res.blob() : Promise.reject()))
          .then((blob) => {
            const nm = `${(m.subject || "mail").replace(/[\\/:*?"<>|]/g, "_").slice(0, 60)}.eml`;
            openCompose({
              subject: m.subject?.startsWith("Fw:") ? m.subject : `Fw: ${m.subject || ""}`.trim(),
              attachFiles: [new File([blob], nm, { type: "message/rfc822" })],
            });
          })
          .catch(() => {});
        break;
      }
      case "delete_all": {
        // 全部删除(I35):删除当前视图全部邮件(服务端展开,二次确认)
        setConfirmDeleteAll(true);
        break;
      }
      case "print": {
        // 打印(I36):纯文本正文新窗口打印(完整转义防 XSS)
        api.get<MailDetail>(`/mails/${m.id}`).then((d) => {
          const w = window.open("", "_blank");
          if (!w) return;
          w.document.write(`<pre style="white-space:pre-wrap;font-family:inherit">${escHtml(d.body_text)}</pre>`);
          w.document.close();
          w.print();
        }).catch(() => {});
        break;
      }
      case "view_source": {
        // 查看源码(I36):原始 RFC 5322 文本新窗口展示(完整转义防 XSS)
        const tk2 = useAuthStore.getState().token;
        fetch(`${apiBase()}/mails/${m.id}/raw`, { headers: tk2 ? { Authorization: `Bearer ${tk2}` } : {} })
          .then((res) => (res.ok ? res.text() : Promise.reject()))
          .then((txt) => {
            const w = window.open("", "_blank");
            if (!w) return;
            w.document.write(`<pre style="white-space:pre-wrap">${escHtml(txt)}</pre>`);
            w.document.close();
          })
          .catch(() => {});
        break;
      }
      case "open_automation":
        // 自动化设置入口(I34)
        setSettingsCat("automation");
        break;
      case "filter_account": {
        // 右键「按此账号筛选」:聚合视图下按当前邮件所属账号过滤
        const extId = m.external_account_id;
        setAcctTab(extId ? String(extId) : "local");
        break;
      }
      case "add_note":
        // 邮件备注:从弹窗传入 note 内容
        api
          .put(`/mails/${m.id}/note`, { note: data ?? "" })
          .then(() => {
            invalidateAll();
            toast(t("note.saved"));
          })
          .catch((e) => toast(e instanceof Error ? e.message : t("note.save_failed")));
        break;
      case "view_correspondence":
        // 查看发件人的往来邮件
        loadCorrespondence(m.from);
        break;
      case "reject":
        // 拒收:加入黑名单并移入垃圾箱
        api
          .post(`/mails/${m.id}/reject`, {})
          .then(() => {
            invalidateAll();
            toast(t("reject.done"));
          })
          .catch((e) => toast(e instanceof Error ? e.message : t("reject.failed")));
        break;
      case "aggregate_from":
      case "aggregate_subject": {
        const aggField = action === "aggregate_from" ? "from" : "subject";
        const aggPattern = action === "aggregate_from" ? m.from : m.subject;
        const aggName = action === "aggregate_from" ? m.from : m.subject;
        api
          .post("/aggregate-rules", {
            account_id: m.external_account_id ?? 0,
            field: aggField,
            pattern: aggPattern,
            name: aggName,
          })
          .then(() => toast(t("list.rule_added")))
          .catch((e) => toast(e instanceof Error ? e.message : t("settings.save_failed")));
        break;
      }
      case "aggregate_rules":
        // 打开邮件聚合管理弹窗(复用设置中心的聚合规则组件)
        setSettingsCat("mailread");
        break;
      case "auto_move_from":
      case "auto_move_subject":
      case "automation_auto_move_from":
      case "automation_auto_move_subject": {
        const moveField = action.endsWith("_from") ? "from" : "subject";
        const movePattern = moveField === "from" ? m.from : m.subject;
        api
          .post("/filters", {
            field: moveField,
            pattern: movePattern,
            action: "move",
            folder: "archive",
          })
          .then(() => toast(t("list.rule_added")))
          .catch((e) => toast(e instanceof Error ? e.message : t("settings.save_failed")));
        break;
      }
      case "automation_auto_tag_from":
      case "automation_auto_tag_subject": {
        // 自动化子菜单:自动打标签(默认创建标签或使用第一个标签)
        const tagField = action.endsWith("_from") ? "from" : "subject";
        const tagPattern = tagField === "from" ? m.from : m.subject;
        const firstLabel = labels?.[0];
        if (!firstLabel) {
          toast(t("settings.save_failed"));
          break;
        }
        api
          .post("/filters", {
            field: tagField,
            pattern: tagPattern,
            action: "label",
            value: String(firstLabel.id),
          })
          .then(() => toast(t("list.rule_added")))
          .catch((e) => toast(e instanceof Error ? e.message : t("settings.save_failed")));
        break;
      }
      case "export_eml":
        if (m.id) {
          const token = useAuthStore.getState().token;
          fetch(`${apiBase()}/mails/${m.id}/raw`, { headers: token ? { Authorization: `Bearer ${token}` } : {} })
            .then((res) => (res.ok ? res.blob() : Promise.reject()))
            .then((blob) => {
              const url = URL.createObjectURL(blob);
              const a = document.createElement("a");
              a.href = url;
              a.download = `${(m.subject || "mail").replace(/[\\/:*?"<>|]/g, "_").slice(0, 80)}.eml`;
              a.click();
              URL.revokeObjectURL(url);
            })
            .catch(() => {});
        }
        break;
      default:
        if (action.startsWith("move:")) {
          batchMutation.mutate({ ids: [m.id], action: "move", folder: action.slice(5) });
        } else if (action.startsWith("label:")) {
          // 右键添加/移除标签(I31):全量设置 label_ids
          const lid = Number(action.slice(6));
          const cur = (m.labels ?? []).map((l) => l.id);
          const next = cur.includes(lid) ? cur.filter((x) => x !== lid) : [...cur, lid];
          void patch({ label_ids: next });
        } else if (action.startsWith("autotag_from:") || action.startsWith("autotag_subject:")) {
          // 自动打标签快捷规则(I32):发件人精确/主题关键词 → 自动加标签,复用过滤规则后端
          const isFrom = action.startsWith("autotag_from:");
          const lid = Number(action.slice(isFrom ? 13 : 16));
          api
            .post("/filters", {
              field: isFrom ? "from" : "subject",
              pattern: isFrom ? m.from : m.subject,
              action: "label",
              value: String(lid),
            })
            .then(() => {
              const cur = (m.labels ?? []).map((l) => l.id);
              if (!cur.includes(lid)) void patch({ label_ids: [...cur, lid] });
              toast(t("list.rule_added"));
            })
            .catch((e) => toast(e instanceof Error ? e.message : t("settings.save_failed")));
        }
    }
  }

  // 全部标为已读(线程批量)
  function markAllRead(ids: number[]) {
    if (ids.length === 0) return;
    batchMutation.mutate({ ids, action: "read" });
  }

  // 拖拽邮件到文件夹
  function dropMail(folderName: string, mailId: number) {
    batchMutation.mutate({ ids: [mailId], action: "move", folder: folderName });
  }
  const batchMutation = useMutation({
    mutationFn: (req: {
      ids: number[]; action: BatchAction; folder?: string;
      view_all?: boolean; view?: string; external_id?: number;
      unread?: boolean; important?: boolean; has_attach?: boolean; at_me?: boolean;
      recent_type?: string;
    }) => api.post<BatchResult>("/mails/batch", req),
    onSuccess: () => {
      setSelectedIds(new Set());
      setSelectedId(null);
      invalidateAll();
    },
  });

  // 撤回待发队列任务(已发送文件夹中的撤回按钮)
  const withdrawMutation = useMutation({
    mutationFn: (outboxId: number) => api.del(`/outbox/${outboxId}`),
    onSuccess: invalidateAll,
  });

  // 自定义文件夹:新建/重命名/删除(与 IMAP 共享登记)
  const folderMutation = useMutation({
    mutationFn: (req: { action: "create" | "rename" | "delete"; folder?: string; name?: string }): Promise<unknown> => {
      if (req.action === "create") return api.post<{ name: string }>("/folders", { name: req.name });
      if (req.action === "rename") return api.patch<{ name: string }>(`/folders/${encodeURIComponent(req.folder!)}`, { name: req.name });
      return api.del(`/folders/${encodeURIComponent(req.folder!)}`);
    },
    onSuccess: (_d, v) => {
      // 当前文件夹被重命名/删除时回到收件箱
      if (v.folder && v.folder === actualFolder(folder)) setFolder("qv:inbox");
      qc.invalidateQueries({ queryKey: ["folders"] });
      qc.invalidateQueries({ queryKey: ["mailboxes"] });
      qc.invalidateQueries({ queryKey: ["mails"] });
      toast(t("settings.saved"));
    },
    onError: (e) => toast(e instanceof Error ? e.message : t("settings.save_failed")),
  });

  // 打开草稿编辑窗口(填充写信表单状态)
  function openDraftEditor(m: MailDetail) {
    setDraftId(m.id);
    setComposeTo(m.to || undefined);
    setComposeSubject(m.subject || undefined);
    setComposeBody(undefined);
    setComposeHtml(undefined);
    setComposeInReplyTo(undefined);
    setComposeForwardOf(undefined);
    setDraftBody(m.body_text || undefined);
    setDraftHtml(m.html_body || undefined);
    setComposeOpen(true);
  }

  function selectMail(id: number) {
    setSelectedId(id);
    if (actualFolder(folder) !== "drafts") return;
    const m = detailQuery.data;
    if (m?.id === id && !composeOpen) {
      // 再次点击同一封草稿:详情已在缓存,直接进入编辑(不依赖 refetch/effect)
      lastAutoDraftId.current = id;
      openDraftEditor(m);
    } else if (m?.id !== id) {
      // 新选中的草稿:重置守卫,详情就绪后由 effect 自动打开
      lastAutoDraftId.current = null;
    }
  }

  // 点击草稿:详情就绪后自动打开编辑模式(仅对「新选中的草稿」触发一次,避免关闭后被 effect 重新打开)
  const lastAutoDraftId = useRef<number | null>(null);
  useEffect(() => {
    const m = detailQuery.data;
    if (actualFolder(folder) === "drafts" && m && !composeOpen && lastAutoDraftId.current !== m.id) {
      lastAutoDraftId.current = m.id;
      openDraftEditor(m);
    }
    // dataUpdatedAt:同一封草稿再次点击时 refetch 后数据引用可能不变(structural sharing),
    // 依赖时间戳确保 effect 重跑,配合 selectMail 重置守卫实现「再次进入编辑」
  }, [detailQuery.data, detailQuery.dataUpdatedAt, folder, composeOpen]);

  // 阅读后自动标为已读:详情 GET 已按「阅读邮件后」偏好置已读,
  // 列表/搜索缓存中该邮件仍显示未读时刷新,同步已读态与文件夹未读计数
  useEffect(() => {
    const m = detailQuery.data;
    if (!m || !m.is_read) return;
    const stale = qc
      .getQueriesData<{ pages?: { items?: Mail[] }[] }>({ queryKey: ["mails"] })
      .some(([, data]) => data?.pages?.some((p) => p.items?.some((it) => it.id === m.id && !it.is_read)));
    if (!stale) return;
    qc.invalidateQueries({ queryKey: ["mails"] });
    qc.invalidateQueries({ queryKey: ["search"] });
    qc.invalidateQueries({ queryKey: ["mailboxes"] });
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [detailQuery.data]);

  function openCompose(opts: {
    to?: string;
    subject?: string;
    body?: string;
    html?: string;
    inReplyTo?: string;
    forwardOf?: number;
    attachFiles?: File[]; // 转发为附件等场景的初始附件
  }) {
    setDraftId(undefined);
    setDraftBody(undefined);
    setDraftHtml(undefined);
    setComposeFiles(opts.attachFiles);
    setComposeTo(opts.to);
    setComposeSubject(opts.subject);
    setComposeBody(opts.body);
    setComposeHtml(opts.html);
    setComposeInReplyTo(opts.inReplyTo);
    setComposeForwardOf(opts.forwardOf);
    setComposeOpen(true);
  }

  function closeCompose() {
    // 关闭写信弹窗保留当前选中邮件,避免阅读位置丢失
    setComposeOpen(false);
    setComposeCloudFiles(undefined);
  }

  // 从云文件页带云附件写信:切回邮件模块并打开写信弹窗
  function composeWithCloud(files: CloudFile[]) {
    setComposeTo(undefined);
    setComposeSubject(undefined);
    setComposeBody(undefined);
    setComposeHtml(undefined);
    setComposeInReplyTo(undefined);
    setComposeForwardOf(undefined);
    setComposeFiles(undefined);
    setComposeCloudFiles(files);
    setDraftId(undefined);
    setModule("mail");
    setComposeOpen(true);
  }

  // 键盘快捷键:j/k 上下移动、Enter 打开、r 回复、f 转发、e 归档(移入垃圾箱)、# 删除、Esc 关闭、? 提示
  const listRef2 = useRef<Mail[]>(mails);
  listRef2.current = mails;
  // 处理器经 ref 调用:监听只注册一次,避免每次渲染重建(同时闭包始终拿到最新状态)
  const onKeyRef = useRef<(e: KeyboardEvent) => void>(() => {});
  onKeyRef.current = (e: KeyboardEvent) => {
    const target = e.target as HTMLElement;
    // 输入框/编辑器内不触发
    if (
      target.tagName === "INPUT" ||
      target.tagName === "TEXTAREA" ||
      target.isContentEditable
    ) {
      return;
    }
    const list = listRef2.current;
    if (list.length === 0) return;
    const idx = list.findIndex((m) => m.id === selectedId);
    const current = idx >= 0 ? idx : -1;
    switch (e.key) {
      case "j":
        e.preventDefault();
        setSelectedId(list[Math.min(current + 1, list.length - 1)].id);
        break;
      case "k":
        e.preventDefault();
        setSelectedId(list[Math.max(current - 1, 0)].id);
        break;
      case "Enter":
        e.preventDefault();
        if (selectedId === null && list.length > 0) setSelectedId(list[0].id);
        break;
      case "r":
        e.preventDefault();
        if (detailQuery.data) openReply(detailQuery.data);
        break;
      case "f":
        e.preventDefault();
        if (detailQuery.data) openForward(detailQuery.data);
        break;
      case "s":
        e.preventDefault();
        if (detailQuery.data) starMutation.mutate({ id: detailQuery.data.id, starred: !detailQuery.data.starred });
        break;
      case "e":
        e.preventDefault();
        if (selectedId !== null) batchMutation.mutate({ ids: [selectedId], action: "move", folder: "trash" });
        break;
      case "#":
      case "Delete":
        e.preventDefault();
        if (selectedId !== null) deleteMutation.mutate(selectedId);
        break;
      case "Escape":
        if (composeOpen) {
          closeCompose();
        } else if (settingsCat) {
          setSettingsCat(null);
        } else {
          setSelectedId(null);
          setSelectedIds(new Set());
        }
        break;
      case "?":
        e.preventDefault();
        setShowShortcuts((v) => !v);
        break;
    }
  };
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => onKeyRef.current(e);
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, []);

  // 生成回复引用正文(纯文本 + HTML 引用块)
  function buildQuote(m: MailDetail): { body: string; html: string } {
    const locale = lang === "zh" ? "zh-CN" : "en-US";
    const dateStr = new Date(m.date * 1000).toLocaleString(locale);
    const from = m.from_name ? `${m.from_name} <${m.from}>` : m.from;
    const head = `-------- ${t("compose.original")} --------\n${t("compose.from")}: ${from}\n${t("compose.date")}: ${dateStr}\n${t("compose.subject")}: ${m.subject || t("view.no_subject")}\n\n`;
    const text = `${head}${m.body_text || ""}`;
    const esc = (s: string) =>
      s.replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;");
    const html =
      `<br/><br/><blockquote style="border-left:3px solid #888;padding-left:12px;color:#999;margin:8px 0 0">` +
      `${esc(head).replace(/\n/g, "<br/>")}` +
      // 原 HTML 正文先经净化器再拼入,防恶意邮件把载荷带进回复草稿
      `${m.html_body ? sanitizeHtml(m.html_body) : esc(m.body_text || "").replace(/\n/g, "<br/>")}` +
      `</blockquote>`;
    return { body: text, html };
  }

  // 全部回复收件人:发件人 + 原收件人(排除自己)
  function replyAllRecipients(m: MailDetail): string {
    const me = useAuthStore.getState().user?.email?.toLowerCase();
    const parts = [m.from, ...(m.to || "").split(/[,;]/).map((s) => s.trim())].filter(
      (a) => a && a.toLowerCase() !== me
    );
    return Array.from(new Set(parts)).join(",");
  }

  // 回复/转发主题前缀(设置中心三档:language=跟随界面语言/text=回复转发/code=Re:/Fw:)
  function replyPrefix(original: string, isReply: boolean): string {
    const mode = prefs?.reply_prefix ?? "language";
    if (mode === "code") {
      const p = isReply ? "Re: " : "Fw: ";
      return original.startsWith(isReply ? "Re:" : "Fw:") ? original : p + original;
    }
    if (mode === "text") {
      const p = isReply ? "回复: " : "转发: ";
      return original.startsWith(isReply ? "回复:" : "转发:") ? original : p + original;
    }
    // language:跟随界面语言
    const p = isReply ? t("compose.re_prefix") : t("compose.fw_prefix");
    return original.startsWith(isReply ? t("compose.re_prefix") : t("compose.fw_prefix")) ? original : p + original;
  }

  function openReply(m: MailDetail) {
    const q = buildQuote(m);
    openCompose({
      to: m.from,
      subject: replyPrefix(m.subject || "", true),
      body: q.body,
      html: q.html,
      inReplyTo: m.message_id,
    });
  }

  function openReplyAll(m: MailDetail) {
    const q = buildQuote(m);
    openCompose({
      to: replyAllRecipients(m),
      subject: replyPrefix(m.subject || "", true),
      body: q.body,
      html: q.html,
      inReplyTo: m.message_id,
    });
  }

  function openForward(m: MailDetail) {
    // 内联转发:预填引用正文(与回复一致),不再另附 message/rfc822 附件
    const q = buildQuote(m);
    openCompose({
      subject: replyPrefix(m.subject || "", false),
      body: q.body,
      html: q.html,
      forwardOf: m.id,
    });
  }

  // 列表顶栏通用组件:按当前菜单生成筛选标签与操作按钮
  function ListFilterBar() {

    // 账号筛选 tabs(聚合视图按邮箱名分组时显示:全部账号/本地/各外部账号,对标网易邮箱大师页签)
    const accountTabs: FilterTab[] = [
      { key: "all", label: t("list.account_all"), active: acctTab === "all", onClick: () => setAcctTab("all") },
      { key: "local", label: localName, active: acctTab === "local", onClick: () => setAcctTab("local") },
      ...extAccounts.map((a) => ({
        key: String(a.id),
        label: extAlias(a),
        active: acctTab === String(a.id),
        onClick: () => setAcctTab(String(a.id)),
      })),
    ];

    // 单账号收件箱:分类 tabs(维度内标签 + 未分类 + 新建);
    // 其余邮箱文件夹(未读/红旗/已发送/稍后处理/订阅/广告/垃圾/已删除/归档/自定义)同样按标签/类型筛选,但不提供「+」新建
    const categoryTabs: FilterTab[] = [
      { key: "all", label: t("list.cat_all"), active: catFilter === null, onClick: () => setCatFilter(null) },
      ...dimLabels.map((l) => ({
        key: `label-${l.id}`,
        label: l.name,
        color: l.color,
        active: catFilter === l.id,
        onClick: () => setCatFilter(l.id),
      })),
      { key: "uncat", label: t("list.cat_uncat"), active: catFilter === "none", onClick: () => setCatFilter("none") },
      ...(isInbox ? [{ key: "new", label: "+", onClick: () => setCatNewOpen(true) }] : []),
    ];

    // 标签视图:同组标签快速切换
    const labelTabs: FilterTab[] = labelViewGroup.map((l) => ({
      key: `label-${l.id}`,
      label: l.name,
      color: l.color,
      active: activeLabelId === l.id,
      onClick: () => setFolder(`${LABEL_FOLDER_PREFIX}${l.id}`),
    }));

    // 「最新查看」类型筛选 chips(最近查看/回复/转发/编辑/收藏,对标网易最近查看分类)
    const recentTabs: FilterTab[] = [
      { key: "all", label: t("list.cat_all"), active: recentType === "", onClick: () => setRecentType("") },
      { key: "viewed", label: t("list.cat_recent"), active: recentType === "viewed", onClick: () => setRecentType("viewed") },
      { key: "replied", label: t("list.recent_replied"), active: recentType === "replied", onClick: () => setRecentType("replied") },
      { key: "forwarded", label: t("list.recent_forwarded"), active: recentType === "forwarded", onClick: () => setRecentType("forwarded") },
      { key: "edited", label: t("list.recent_edited"), active: recentType === "edited", onClick: () => setRecentType("edited") },
      { key: "starred", label: t("list.recent_starred"), active: recentType === "starred", onClick: () => setRecentType("starred") },
    ];

    // 左侧配置按钮(齿轮):聚合/多账号视图控制列表分组方式;单账号收件箱仅控制标签分类维度
    const setGroupAndPersist = (g: "none" | "account") => {
      setGroupMode(g);
      try { localStorage.setItem("mawt-list-group", g); } catch { /* 忽略 */ }
    };
    const groupMenu: FilterMenuItem[] = [
      { key: "none", label: t("list.group_none"), checked: groupMode === "none", onClick: () => setGroupAndPersist("none") },
      { key: "account", label: t("list.group_account"), checked: groupMode === "account", onClick: () => setGroupAndPersist("account") },
    ];
    let configButton: FilterConfigButton | undefined;
    if (isSingleAccountInbox) {
      configButton = {
        icon: <Settings2 className="size-3.5" />,
        label: t("list.cat_dim"),
        menu: [
          { key: "all", label: t("list.cat_dim_all"), checked: catDim === "", onClick: () => setCatDim("") },
          ...labelGroups.filter((g) => g !== "").map((g) => ({
            key: g,
            label: g,
            checked: catDim === g,
            onClick: () => setCatDim(g),
          })),
          {
            key: "priority",
            label: t("list.priority_show"),
            children: [
              { key: "all", label: t("list.priority_all"), checked: priorityShow === "all", onClick: () => { setPriorityShow("all"); setCatFilter(null); } },
              { key: "uncat", label: t("list.priority_uncat"), checked: priorityShow === "uncat", onClick: () => { setPriorityShow("uncat"); setCatFilter("none"); } },
            ],
          },
        ],
      };
    } else {
      configButton = {
        icon: <Settings2 className="size-3.5" />,
        label: t("list.group_by"),
        menu: groupMenu,
      };
    }

    // 右侧通用操作
    const actions: FilterAction[] = [
      {
        key: "organize",
        icon: <Wand2 className="size-3.5" />,
        label: t("list.organize"),
        active: autoFilterImportant || autoClassifyLabel,
        menu: [
          { key: "auto_filter_important", label: t("list.organize_auto_filter_important"), checked: autoFilterImportant, onClick: toggleAutoFilterImportant },
          { key: "auto_classify_label", label: t("list.organize_auto_classify_label"), checked: autoClassifyLabel, onClick: toggleAutoClassifyLabel },
        ],
      },
      { key: "read_all", icon: <CheckCheck className="size-3.5" />, label: t("list.read_all"), onClick: () => markAllRead(mails.map((m) => m.id)), disabled: mails.length === 0 },
      { key: "download_attach", icon: <Paperclip className="size-3.5" />, label: t("list.download_attach"), onClick: downloadBatchAttachments, disabled: selectedIds.size === 0 },
      { key: "notify", icon: prefs?.notify_enabled ? <BellRing className="size-3.5 text-accent-400" /> : <Bell className="size-3.5" />, label: t("list.notify"), onClick: toggleNotifyPref, active: !!prefs?.notify_enabled },
    ];

    // 收件箱类视图追加漏斗快捷筛选 chips(与左侧分组标签视觉分区)
    const filterTabs: FilterTab[] = isInbox
      ? [
          { key: "unread", label: t("list.qf_unread"), active: quick.unread, onClick: () => setQuick((q) => ({ ...q, unread: !q.unread })) },
          { key: "important", label: t("list.qf_important"), active: quick.important, onClick: () => setQuick((q) => ({ ...q, important: !q.important })) },
          { key: "attach", label: t("list.qf_attach"), active: quick.attach, onClick: () => setQuick((q) => ({ ...q, attach: !q.attach })) },
          { key: "atme", label: t("list.qf_atme"), active: quick.atme, onClick: () => setQuick((q) => ({ ...q, atme: !q.atme })) },
        ]
      : [];

    // 按视图决定左侧 tabs:
    // 标签视图=同组标签切换;最近查看=类型筛选(最近查看/回复/转发/编辑/收藏);
    // 草稿箱/所有草稿/所有已发送=整个顶栏筛选操作区隐藏(此分支不会被渲染,防御性置空);
    // 单账号收件箱=标签分类 chips;聚合快捷视图(所有收件箱/所有未读/所有红旗)=按邮箱名分组时显示账号筛选 chips;
    // 其余邮箱文件夹(未读/红旗/已发送/稍后处理/订阅/广告/垃圾/已删除/归档/自定义)=按标签/类型筛选
    let tabs: FilterTab[];
    if (scope?.type === "label" && labelViewGroup.length > 0) {
      tabs = labelTabs;
    } else if (af === "recent") {
      tabs = recentTabs;
    } else if (af === "drafts" || af === "all_sent") {
      tabs = [];
    } else if (isSingleAccountInbox) {
      // 单账号收件箱:列表本身已是单账号,直接显示标签分类 chips
      tabs = categoryTabs;
    } else if (isAggregate) {
      // 聚合快捷视图:按邮箱备注名分组时显示账号筛选 chips(全部账号/本地/各外部账号)
      tabs = enableAccountGrouping ? accountTabs : [];
    } else {
      tabs = categoryTabs;
    }

    // 未读视图右侧显示当前已加载未读数
    const extra = af === "unread" ? (
      <span className="ml-1 whitespace-nowrap text-xs font-medium text-accent-400">
        {t("list.unread_total").replace("{n}", String(mails.length))}
      </span>
    ) : undefined;

    return (
      <div className="relative flex w-full items-center">
        <MailFilterBar configButton={configButton} tabs={tabs} filterTabs={filterTabs} filterTabsLabel={t("list.quick_filters")} actions={actions} extra={extra} className="w-full" />
        {isSingleAccountInbox && catNewOpen && (
          <>
            <div className="fixed inset-0 z-30" onClick={() => setCatNewOpen(false)} />
            <div className="absolute left-0 top-full z-40 mt-1 w-64 rounded-lg border border-ink-700 bg-ink-900 p-3 shadow-xl">
              <label className="mb-1.5 flex items-center gap-2 text-[11px] text-ink-400">
                {t("list.cat_new_name")}
                <Input value={catNewName} onChange={(e) => setCatNewName(e.target.value)} className="h-7 flex-1 text-xs" autoFocus />
              </label>
              <label className="mb-2.5 flex items-center gap-2 text-[11px] text-ink-400">
                {t("list.cat_new_group")}
                <Input value={catNewGroup} onChange={(e) => setCatNewGroup(e.target.value)} className="h-7 flex-1 text-xs" />
              </label>
              <div className="flex justify-end gap-2">
                <Button size="sm" variant="outline" onClick={() => setCatNewOpen(false)}>{t("common.cancel")}</Button>
                <Button size="sm" onClick={() => void createCatLabel()}>{t("common.confirm")}</Button>
              </div>
            </div>
          </>
        )}
      </div>
    );
  }

  return (
    <div className="flex h-full flex-col">
      <ToastHost />
      {user?.trusted_email_required && (
        <div className="fixed inset-0 z-[100] flex items-center justify-center bg-black/70 p-5">
          <div className="w-full max-w-md rounded-card border border-ink-700 bg-ink-900 p-5">
            <TrustedEmailSettings required onPrimaryBound={() => setUser({ ...user, trusted_email_required: false })} />
          </div>
        </div>
      )}
      {/* 安全锁解锁层(设锁后加载/回前台强制解锁) */}
      {locked && (
        <div className="fixed inset-0 z-[80] flex items-center justify-center bg-black/70 p-6">
          <div className="w-full max-w-xs rounded-[10px] border border-ink-700 bg-ink-900 p-5 text-xs">
            <div className="mb-3 text-sm font-semibold text-ink-100">{t("lock.locked")}</div>
            <PasswordInput
              value={lockPass}
              onChange={(e) => setLockPass(e.target.value)}
              onKeyDown={(e) => e.key === "Enter" && unlock()}
              placeholder={t("lock.pass2_ph")}
              autoFocus
            />
            {lockErr && <div className="mt-2 text-danger">{lockErr}</div>}
            <Button size="sm" className="mt-3 w-full" onClick={unlock}>
              {t("lock.unlock")}
            </Button>
          </div>
        </div>
      )}
      {loginAlert && (
        <div className="fixed inset-x-0 top-0 z-[60] flex items-center justify-between bg-accent-500 px-5 py-2 text-xs font-medium text-on-accent shadow-lg">
          <span>{t("mailbox.login_alert")}</span>
          <button onClick={() => setLoginAlert(false)} className="ml-4 font-bold hover:opacity-70 cursor-pointer">
            {t("mailbox.got_it")}
          </button>
        </div>
      )}

      {/* 快捷键提示浮层 */}
      {showShortcuts && (
        <div className="fixed inset-0 z-[60] flex items-center justify-center bg-black/50 p-6" onClick={() => setShowShortcuts(false)}>
          <div
            ref={shortcutDlg.ref}
            className="relative w-full max-w-xs overflow-hidden rounded-card border border-ink-700 bg-ink-900 p-5 text-xs"
            style={shortcutDlg.style}
            onClick={(e) => e.stopPropagation()}
          >
            <div {...shortcutDlg.handleProps} className={cn(shortcutDlg.handleProps.className, "mb-3 flex items-center gap-2 font-semibold text-ink-100")}>
              <Keyboard className="size-4 text-accent-400" /> {t("shortcuts.title")}
            </div>
            <div className="space-y-1.5 text-ink-300">
              <div><Kbd>j</Kbd> / <Kbd>k</Kbd> {t("shortcuts.move")}</div>
              <div><Kbd>Enter</Kbd> {t("shortcuts.open")}</div>
              <div><Kbd>r</Kbd> {t("view.reply")} · <Kbd>f</Kbd> {t("view.forward")}</div>
              <div><Kbd>e</Kbd> {t("shortcuts.trash")} · <Kbd>#</Kbd> {t("shortcuts.delete")}</div>
              <div><Kbd>Esc</Kbd> {t("shortcuts.esc")} · <Kbd>?</Kbd> {t("shortcuts.help")}</div>
            </div>
            {shortcutDlg.handles}
          </div>
        </div>
      )}

      {/* 移动端顶栏:≤768px 侧栏隐藏时,头像菜单提供设置/登出 */}
      <header className="flex h-11 shrink-0 items-center justify-end border-b border-ink-700 bg-ink-900 px-4 md:hidden">
        <UserMenu onOpenSettings={(c, k) => { setSettingsCat(c as SettingsCat); setSettingsInitialAccount(k); }} />
      </header>

      <div className="flex flex-1 overflow-hidden">
        <IconRail
          module={module}
          onModule={setModule}
          onOpenSettings={(c, k) => { setSettingsCat(c as SettingsCat); setSettingsInitialAccount(k); }}
          notifications={notifications}
          onClearNotifications={() => { void Promise.all(notifications.map((n) => api.del(`/notifications/${n.id}`).catch(() => {}))); setNotifications([]); }}
          mentionSignal={mentionSignal}
          announceSignal={announceSignal}
        />

        {module === "mail" && (
          <>
            {!collapsed && (
              <>
                <AccountPanel
              folders={folders}
              active={folder}
              onSelect={(k) => {
                setFolder(k);
                setSelectedId(null);
                setSearch("");
                setSearchFilter({});
                setCorrespondenceEmail(null);
                // 顶部 acctTab 与侧栏解耦：下拉只修改 acctTab，侧栏只修改 folder
              }}
              labels={labels}
              activeLabelId={activeLabelId}
              onSelectLabel={(id) => {
                setFolder(`${LABEL_FOLDER_PREFIX}${id}`);
                setSelectedId(null);
                setSearch("");
                setSearchFilter({});
                setCorrespondenceEmail(null);
              }}
              onLabelsChanged={() => qc.invalidateQueries({ queryKey: ["labels", 0] })}
              onDropMail={dropMail}
              onCompose={() => openCompose({})}
              onRefresh={() => {
                invalidateAll();
                refetchBoxes();
                toast(t("common.refreshed"));
              }}
              onCreateFolder={(name) => folderMutation.mutate({ action: "create", name })}
              onRenameFolder={(f, name) => folderMutation.mutate({ action: "rename", folder: f, name })}
              onDeleteFolder={(f) => folderMutation.mutate({ action: "delete", folder: f })}
              quota={quota}
              width={accountCol.w}
              extAccounts={extAccounts}
              extStats={extStats}
              onExtChanged={() => qc.invalidateQueries({ queryKey: ["ext-accounts"] })}
              boxes={boxes}
              onOpenSettings={(c, k) => { setSettingsCat(c as SettingsCat); setSettingsInitialAccount(k); }}
              accountDefaultCollapsed={prefs?.account_default_collapsed}
            />
                <DragHandle onStart={accountCol.startDrag} />
              </>
            )}

            {/* 中栏:列表(宽度可拖拽调整) */}
            <div className="flex w-[400px] shrink-0 flex-col border-r border-ink-700 bg-ink-900" style={{ width: listCol.w }}>
              <div className="flex items-start gap-2 border-b border-ink-700 px-3 py-2">
                <button
                  onClick={toggleCollapsed}
                  title={collapsed ? t("account.expand") : t("account.collapse")}
                  className="shrink-0 rounded p-1 pt-1.5 text-ink-400 hover:bg-ink-850 hover:text-ink-100 cursor-pointer"
                >
                  {collapsed ? <PanelLeftOpen className="size-4" /> : <PanelLeftClose className="size-4" />}
                </button>
                <div className="max-w-[9em] shrink-0 truncate pt-1 text-[15px] font-semibold text-ink-100">
                  {correspondenceEmail
                    ? t("correspondence.title").replace("{email}", correspondenceEmail)
                    : searching
                      ? t("list.search_results")
                      : activeLabelId !== null
                        ? labels.find((l) => l.id === activeLabelId)?.name ?? t("list.labels")
                        : folderAccount === "local"
                          ? localName
                          : typeof folderAccount === "number" && extAcc
                            ? externalDisplayName(extAcc)
                            : t(FOLDER_LABELS[actualFolder(folder)])}
                </div>
                {correspondenceEmail && (
                  <button
                    onClick={closeCorrespondence}
                    className="shrink-0 rounded p-1 text-ink-400 hover:bg-ink-850 hover:text-ink-100 cursor-pointer"
                    title={t("common.close")}
                  >
                    <X className="size-4" />
                  </button>
                )}
                {/* 搜索区:放大镜展开管理面板 + 输入 + 清空 + 高级面板;草稿箱/所有草稿/所有已发送整块隐藏 */}
                {!hideTopFilterBar && (
                  <div className="relative flex min-w-0 flex-1 flex-col gap-1">
                  <div className="relative flex items-center">
                    {/* 放大镜收进搜索框左侧,与管理面板入口合二为一,视觉更整体 */}
                    <button
                      onClick={() => {
                        if (!manageOpen) setFilterDraft(searchFilter);
                        setManageOpen((v) => !v);
                      }}
                      title={t("list.manage_tooltip")}
                      className={cn(
                        "absolute left-1.5 top-1/2 z-10 -translate-y-1/2 rounded p-1 transition-colors cursor-pointer",
                        filterActive || manageOpen ? "text-ink-100" : "text-ink-400 hover:text-ink-100"
                      )}
                    >
                      <Search className="size-3.5" />
                    </button>
                    <input
                      ref={searchRef}
                      value={search}
                      onChange={(e) => setSearch(e.target.value)}
                      placeholder={t("topbar.search_ph")}
                      onFocus={() => {
                        if (!manageOpen) {
                          setFilterDraft(searchFilter);
                          setManageOpen(true);
                        }
                      }}
                      onKeyDown={(e) => { if (e.key === "Escape") setSearch(""); }}
                      className="w-full rounded-lg border border-ink-700 bg-ink-950 py-1 pl-8 pr-7 text-xs text-ink-100 placeholder:text-ink-400 outline-none transition-colors focus:border-accent-500"
                    />
                    {search && (
                      <button
                        onClick={() => setSearch("")}
                        className="absolute right-2 top-1/2 -translate-y-1/2 text-ink-400 hover:text-ink-100 cursor-pointer"
                      >
                        <X className="size-3.5" />
                      </button>
                    )}
                  </div>
                  {/* 管理面板:排序 + 高级筛选,收于搜索区下方 */}
                  {manageOpen && (
                    <>
                      <div className="fixed inset-0 z-30" onClick={() => setManageOpen(false)} />
                      <div className="absolute left-0 top-full z-40 mt-1 max-h-[70vh] w-full overflow-y-auto rounded-lg border border-ink-700 bg-ink-900 p-3 shadow-xl">
                        {!searching && !VIRTUAL_FOLDERS.has(actualFolder(folder)) && (
                          <>
                            <div className="mb-1 text-[11px] font-semibold text-ink-400">{t("list.organize")}</div>
                            <div className="mb-2">
                              {SORT_OPTIONS.map((o) => (
                                <button
                                  key={o.value}
                                  onClick={() => setSort(o.value)}
                                  className={cn(
                                    "block w-full px-2 py-1.5 text-left text-xs cursor-pointer rounded hover:bg-ink-850",
                                    sort === o.value ? "font-semibold text-accent-400" : "text-ink-200"
                                  )}
                                >
                                  {t(o.label)}
                                </button>
                              ))}
                            </div>
                            <div className="my-2 border-t border-ink-700" />
                          </>
                        )}
                        <div className="mb-2 text-[11px] font-semibold text-ink-400">{t("search.filter")}</div>
                        <FilterPanel
                          draft={filterDraft}
                          onChange={setFilterDraft}
                          onApply={() => {
                            const clean = (v?: string[]) => (v ?? []).map((s) => s.trim()).filter(Boolean);
                            const next: SearchFilterOpts = { ...filterDraft };
                            const arr = (key: keyof SearchFilterOpts, vals?: string[]) => {
                              const c = clean(vals);
                              if (c.length > 0) (next as Record<string, unknown>)[key] = c;
                              else delete next[key];
                            };
                            arr("from", filterDraft.from);
                            arr("to", filterDraft.to);
                            arr("subject", filterDraft.subject);
                            arr("body", filterDraft.body);
                            arr("attach", filterDraft.attach);
                            setSearchFilter(next);
                            setManageOpen(false);
                          }}
                          onClear={() => {
                            setFilterDraft({});
                            setSearchFilter({});
                          }}
                        />
                      </div>
                    </>
                  )}
                  </div>
                )}
              </div>
              {/* 列表顶栏:按视图差异化(对标网易)——统一用 MailFilterBar 通用组件,
                  不同菜单传入不同 tabs/actions/configButton;草稿箱/所有草稿/所有已发送整块隐藏 */}
              {!searching && !hideTopFilterBar && (
                <div className="flex items-center gap-1.5 border-b border-ink-700 bg-ink-900 px-3 py-1.5">
                  <ListFilterBar />
                </div>
              )}
              {/* 生效中的搜索筛选条件 chip(可单个移除) */}
              {searching && filterActive && (
                <div className="flex flex-wrap items-center gap-1.5 border-b border-ink-700 bg-ink-850 px-3 py-1.5">
                  {correspondenceEmail ? (
                    <button
                      onClick={closeCorrespondence}
                      className="flex items-center gap-1 rounded-full border border-accent-500/30 bg-accent-500/10 px-2 py-0.5 text-[10px] text-accent-400 hover:bg-accent-500/20 cursor-pointer"
                    >
                      {t("correspondence.title").replace("{email}", correspondenceEmail)}
                      <X className="size-2.5" />
                    </button>
                  ) : (
                    buildFilterChips(searchFilter, t).map((c) => (
                      <button
                        key={c.key}
                        onClick={() => {
                          const next = { ...searchFilter };
                          delete next[c.key as keyof SearchFilterOpts];
                          setSearchFilter(next);
                        }}
                        className="flex items-center gap-1 rounded-full border border-ink-700 bg-ink-900 px-2 py-0.5 text-[10px] text-ink-300 hover:border-accent-500 hover:text-accent-400 cursor-pointer"
                      >
                        {c.label}
                        <X className="size-2.5" />
                      </button>
                    ))
                  )}
                </div>
              )}
              <div className="flex-1 overflow-hidden">
                <MailList
                  mails={displayMails}
                  selectedId={selectedId}
                  onSelect={selectMail}
                  loading={listQuery.isLoading}
                  hasMore={listQuery.hasNextPage ?? false}
                  onLoadMore={() => listQuery.fetchNextPage()}
                  folder={actualFolder(folder)}
                  density={prefs?.list_density ?? "compact"}
                  onMailAction={handleMailAction}
                  onMarkAllRead={markAllRead}
                  labels={labels}
                  // 账号分组已用顶栏 chips 呈现,列表内不再插入组头行(节省空间)
                  accountName={undefined}
                  selection={selectedIds}
                  onToggleSelect={(id) =>
                    setSelectedIds((prev) => {
                      const next = new Set(prev);
                      if (next.has(id)) {
                        next.delete(id);
                      } else {
                        next.add(id);
                      }
                      return next;
                    })
                  }
                  onClearSelection={() => setSelectedIds(new Set())}
                  onSelectAll={(ids) => setSelectedIds(new Set(ids))}
                  onBatch={(action, f) =>
                    batchMutation.mutate({ ids: Array.from(selectedIds), action, folder: f })
                  }
                  onWithdraw={(outboxId) => setConfirmWithdraw(outboxId)}
                  customFolders={customFolders}
                />
              </div>
            </div>
            <DragHandle onStart={listCol.startDrag} />

            {/* 右栏:邮件详情(min-w-0 防 flex 子项被内容撑宽挤压正文) */}
            <div className="mail-detail-pane min-w-0 flex-1 overflow-hidden bg-ink-950">
              <MailView
                mail={detailQuery.data}
                loading={detailQuery.isLoading && selectedId !== null}
                onDelete={() => selectedId !== null && deleteMutation.mutate(selectedId)}
                onToggleRead={() => {
                  const m = detailQuery.data;
                  if (m) toggleReadMutation.mutate({ id: m.id, isRead: !m.is_read });
                }}
                onReply={() => {
                  const m = detailQuery.data;
                  if (m) openReply(m);
                }}
                onReplyAll={() => {
                  const m = detailQuery.data;
                  if (m) openReplyAll(m);
                }}
                onForward={() => {
                  const m = detailQuery.data;
                  if (m) openForward(m);
                }}
                onToggleStar={() => {
                  const m = detailQuery.data;
                  if (m) starMutation.mutate({ id: m.id, starred: !m.starred });
                }}
                onTogglePin={() => {
                  const m = detailQuery.data;
                  if (m) starMutation.mutate({ id: m.id, pinned: !m.pinned });
                }}
                onRestore={() => {
                  const m = detailQuery.data;
                  if (m) {
                    batchMutation.mutate({ ids: [m.id], action: "move", folder: "inbox" });
                    toast(t("view.restored"));
                  }
                }}
                onQuickReplySent={invalidateAll}
              />
            </div>
          </>
        )}

        <Suspense fallback={<div className="flex-1" />}>
        {module === "contacts" && (
          <div className="flex-1 overflow-hidden bg-ink-950">
            <Contacts
              onCompose={(email) => {
                setComposeTo(email);
                setComposeSubject(undefined);
                setComposeBody(undefined);
                setComposeHtml(undefined);
                setComposeInReplyTo(undefined);
                setComposeForwardOf(undefined);
                setComposeFiles(undefined);
                setComposeCloudFiles(undefined);
                setDraftId(undefined);
                setModule("mail");
                setComposeOpen(true);
              }}
              onCorrespondence={(email) => {
                // 查找聊天记录:切换到邮件模块并按群地址过滤往来邮件
                setModule("mail");
                setFolder("qv:inbox");
                setSelectedId(null);
                setSearch("");
                setSearchFilter({});
                setCorrespondenceEmail(email);
              }}
              onOpenMail={(mailId) => { setModule("mail"); setSelectedId(mailId); }}
            />
          </div>
        )}
        {module === "calendar" && (
          <div className="flex-1 overflow-hidden bg-ink-950">
            <Calendar />
          </div>
        )}
        {module === "tasks" && (
          <div className="flex-1 overflow-hidden bg-ink-950">
            <Tasks
              onOpenMail={(mailId) => {
                setModule("mail");
                setSelectedId(mailId);
              }}
            />
          </div>
        )}
        {module === "cloud" && (
          <div className="flex-1 overflow-hidden bg-ink-950">
            <CloudFiles onSendWith={composeWithCloud} />
          </div>
        )}
        {module === "tracking" && (
          <div className="flex-1 overflow-hidden bg-ink-950">
            <TrackingMails onOpenMail={(id) => { setModule("mail"); setSelectedId(id); }} />
          </div>
        )}
        </Suspense>
      </div>

      {settingsCat && (
        <Suspense fallback={<div className="fixed inset-0 z-40" />}>
          <SettingsCenter initial={settingsCat} initialAccount={settingsInitialAccount} onClose={() => { setSettingsCat(null); setSettingsInitialAccount(undefined); }} />
        </Suspense>
      )}

      {/* 撤回二次确认(投递前可撤) */}
      {confirmWithdraw !== null && (
        <ConfirmModal
          title={t("list.withdraw")}
          message={t("list.withdraw_confirm")}
          confirmLabel={t("common.confirm")}
          cancelLabel={t("common.cancel")}
          onConfirm={() => {
            withdrawMutation.mutate(confirmWithdraw);
            setConfirmWithdraw(null);
          }}
          onClose={() => setConfirmWithdraw(null)}
        />
      )}

      {/* 全部删除二次确认 */}
      {confirmDeleteAll && (
        <ConfirmModal
          title={t("list.delete_all")}
          message={t("list.delete_all_confirm")}
          confirmLabel={t("common.confirm")}
          cancelLabel={t("common.cancel")}
          onConfirm={() => {
            setConfirmDeleteAll(false);
            batchMutation.mutate({
              ids: [], action: "delete", view_all: true, view: actualFolder(folder),
              external_id: scopeExternalId,
              unread: quick.unread, important: quick.important, has_attach: quick.attach, at_me: quick.atme,
              recent_type: recentType,
            });
          }}
          onClose={() => setConfirmDeleteAll(false)}
        />
      )}

      {composeOpen && (
        <Compose
          draftId={draftId}
          initialTo={composeTo}
          initialSubject={composeSubject}
          initialBody={composeBody ?? draftBody}
          initialHtml={composeHtml ?? draftHtml}
          inReplyTo={composeInReplyTo}
          forwardOf={composeForwardOf}
          initialFiles={composeFiles}
          initialCloudFiles={composeCloudFiles}
          onClose={closeCompose}
          onSent={() => {
            setDraftId(undefined);
            setSelectedId(null);
            setComposeOpen(false);
            invalidateAll();
          }}
          onDraftSaved={() => {
            setDraftId(undefined);
            setSelectedId(null);
            setComposeOpen(false);
            invalidateAll();
          }}
        />
      )}
    </div>
  );
}

