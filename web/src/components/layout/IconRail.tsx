import { useEffect, useState } from "react";
import {
  Mail, BookUser, CalendarDays, ListTodo, CloudUpload, Sun, Moon, Languages,
  Settings, Bell, BellRing, MailOpen, AtSign,
  CalendarClock, ShieldAlert, Eye,
  Info, Megaphone, Wrench, CheckCheck,
  PanelLeftClose, PanelLeftOpen, Trash2,
} from "lucide-react";
import { cn } from "@/components/ui";
import { useThemeStore } from "@/store/theme";
import { useI18n } from "@/i18n";
import { api } from "@/api/client";
import { UserMenu } from "./UserMenu";
import { sanitizeHtml } from "@/lib/sanitize";

export type ModuleKey = "mail" | "contacts" | "calendar" | "tasks" | "cloud" | "tracking";

// 通知条目(侧栏铃铛聚合)
export interface RailNotification {
  id: number;
  kind: string; // mail / calendar / alert
  text: string;
  ts: number;
}

// 系统公告(铃铛未读公告)
interface Announcement {
  id: number;
  title: string;
  content: string;
  type: string; // notice / announcement / maintenance
  is_pinned: boolean;
  is_read: boolean;
  created_at: string;
}

// @成员提醒(邮件群铃铛提醒)
interface MentionItem {
  id: number;
  list_id: number;
  list_address: string;
  list_name: string;
  from_address: string;
  subject: string;
  read_at: string | null;
  created_at: string;
}

// IconRail:48px 图标轨 = 模块切换(邮件/通讯录/日历/待办/云文件) + 底部工具簇
// (通知/主题/语言/设置/头像菜单;高级筛选已整合至列表头「管理」)
export default function IconRail({
  module,
  onModule,
  onOpenSettings,
  notifications,
  onClearNotifications,
  mentionSignal = 0,
  announceSignal = 0,
}: {
  module: ModuleKey;
  onModule: (m: ModuleKey) => void;
  onOpenSettings: (category: string, accountKey?: string) => void;
  notifications?: RailNotification[];
  onClearNotifications?: () => void;
  mentionSignal?: number; // Mailbox SSE 收到 mention 事件时递增,触发重新拉取
  announceSignal?: number; // Mailbox SSE 收到 announcement 事件时递增,触发公告刷新
}) {
  const { t, lang, setLang } = useI18n();
  const locale = lang === "zh" ? "zh-CN" : "en-US";
  const theme = useThemeStore((s) => s.theme);
  const toggleTheme = useThemeStore((s) => s.toggle);
  const [notifOpen, setNotifOpen] = useState(false);
  const [showCloud, setShowCloud] = useState(true);
  const [expanded, setExpanded] = useState(false);

  const allItems: { key: ModuleKey; icon: typeof Mail; label: string }[] = [
    { key: "mail", icon: Mail, label: t("rail.mail") },
    { key: "contacts", icon: BookUser, label: t("rail.contacts") },
    { key: "calendar", icon: CalendarDays, label: t("rail.calendar") },
    { key: "tasks", icon: ListTodo, label: t("rail.tasks") },
    { key: "cloud", icon: CloudUpload, label: t("rail.cloud") },
    { key: "tracking", icon: Eye, label: t("rail.tracking") },
  ];
  const items = allItems.filter((it) => it.key !== "cloud" || showCloud || module === "cloud");

  useEffect(() => {
    api
      .get<{ show_large_attachments?: boolean }>("/prefs")
      .then((p) => setShowCloud(p?.show_large_attachments !== false))
      .catch(() => {});
  }, []);

  // 系统公告(挂载时拉取;铃铛显示未读数)
  const [announcements, setAnnouncements] = useState<Announcement[]>([]);
  const [expandedAnn, setExpandedAnn] = useState<number | null>(null);

  useEffect(() => {
    api.get<Announcement[]>("/announcements").then((a) => setAnnouncements(a ?? [])).catch(() => {});
  }, [announceSignal]);

  // @成员提醒(邮件群):挂载与 mentionSignal 变化时拉取(未读在前)
  const [mentions, setMentions] = useState<MentionItem[]>([]);
  useEffect(() => {
    api.get<MentionItem[]>("/mail-lists/mentions").then((m) => setMentions(m ?? [])).catch(() => {});
  }, [mentionSignal]);

  const unreadMentions = mentions.filter((m) => !m.read_at);

  // 标记 @提醒已读(单个/全部)
  function markMentionsRead(ids: number[]) {
    api.post("/mail-lists/mentions/read", { ids }).catch(() => {});
    setMentions((prev) => prev.map((m) => (ids.length === 0 || ids.includes(m.id) ? { ...m, read_at: new Date().toISOString() } : m)));
  }

  const unreadAnns = announcements.filter((a) => !a.is_read);
  const totalBadge = Math.min(unreadAnns.length + (notifications?.length ?? 0) + unreadMentions.length, 9);

  function markAnnouncementRead(id: number) {
    api.post(`/announcements/${id}/read`).catch(() => {});
    setAnnouncements((prev) => prev.map((a) => (a.id === id ? { ...a, is_read: true } : a)));
  }

  function markAllAnnouncementsRead() {
    unreadAnns.forEach((a) => api.post(`/announcements/${a.id}/read`).catch(() => {}));
    setAnnouncements((prev) => prev.map((a) => ({ ...a, is_read: true })));
  }

  function toggleAnnouncement(a: Announcement) {
    if (!a.is_read) markAnnouncementRead(a.id);
    setExpandedAnn(expandedAnn === a.id ? null : a.id);
  }

  function deleteAnnouncement(id: number) {
    api.del(`/announcements/${id}`).catch(() => {});
    setAnnouncements((prev) => prev.filter((a) => a.id !== id));
  }

  return (
    <aside
      className={cn(
        "flex shrink-0 flex-col items-center gap-1.5 border-r border-ink-700 bg-ink-900 py-3 transition-all",
        expanded ? "w-28 px-2" : "w-12"
      )}
    >
      {items.map((it) => (
        <button
          key={it.key}
          title={expanded ? undefined : it.label}
          onClick={() => onModule(it.key)}
          className={cn(
            "flex items-center rounded-lg transition-colors cursor-pointer",
            expanded ? "w-full justify-start gap-3 px-3 py-2" : "size-9 justify-center",
            module === it.key
              ? "bg-ink-800 text-ink-100"
              : "text-ink-400 hover:bg-ink-850 hover:text-ink-100"
          )}
        >
          <it.icon className="size-5 shrink-0" />
          {expanded && <span className="truncate text-xs">{it.label}</span>}
        </button>
      ))}
      <div className="flex-1" />

      {/* 通知铃铛:聚合未读公告 + 新邮件/日历提醒/异常登录 */}
      <div className="relative">
        <button
          onClick={() => setNotifOpen((v) => !v)}
          title={t("topbar.notifications")}
          className="relative rounded-lg p-1.5 text-ink-400 hover:bg-ink-850 hover:text-ink-100 cursor-pointer"
        >
          {totalBadge > 0 ? <BellRing className="size-4" /> : <Bell className="size-4" />}
          {totalBadge > 0 && (
            <span className="absolute -right-0.5 -top-0.5 flex size-3.5 items-center justify-center rounded-full bg-accent-500 text-[8px] font-bold text-on-accent">
              {totalBadge}
            </span>
          )}
        </button>
        {notifOpen && (
          <>
            <div className="fixed inset-0 z-40" onClick={() => setNotifOpen(false)} />
            <div className="absolute bottom-0 left-full z-50 ml-2 w-80 rounded-card border border-ink-700 bg-ink-900 py-1 shadow-lg">
              {/* @成员提醒(邮件群) */}
              {unreadMentions.length > 0 && (
                <>
                  <div className="flex items-center justify-between border-b border-ink-700 px-3 py-2">
                    <span className="flex items-center gap-1 text-xs font-semibold text-ink-100">
                      <AtSign className="size-3.5 text-accent-400" />{t("topbar.mentions")}
                      <span className="rounded-full bg-accent-500/15 px-1.5 py-0.5 text-[9px] font-medium text-accent-400">{unreadMentions.length}</span>
                    </span>
                    <button onClick={() => markMentionsRead([])}
                      className="flex items-center gap-1 text-[10px] text-accent-400 hover:text-accent-300 cursor-pointer">
                      <CheckCheck className="size-3" /> {t("topbar.mark_all_read")}
                    </button>
                  </div>
                  <div className="max-h-52 overflow-y-auto border-b border-ink-700">
                    {unreadMentions.slice(0, 8).map((m) => (
                      <button key={m.id} onClick={() => markMentionsRead([m.id])}
                        className="flex w-full items-start gap-2.5 px-3 py-2 text-left hover:bg-ink-850 cursor-pointer">
                        <span className="mt-0.5 shrink-0 text-accent-400"><AtSign className="size-3.5" /></span>
                        <div className="min-w-0 flex-1">
                          <div className="truncate text-xs text-ink-200">
                            <span className="font-medium">{m.list_name || m.list_address}</span>
                            <span className="text-ink-500"> · {m.from_address}</span>
                          </div>
                          <div className="truncate text-[11px] text-ink-400">{m.subject || "(无主题)"}</div>
                          <div className="text-[10px] text-ink-500">
                            {new Date(m.created_at).toLocaleString(locale, { hour: "2-digit", minute: "2-digit" })}
                          </div>
                        </div>
                      </button>
                    ))}
                  </div>
                </>
              )}
              {/* 系统公告(仅未读时显示) */}
              {announcements.length > 0 && (
                <>
                  <div className="flex items-center justify-between border-b border-ink-700 px-3 py-2">
                    <span className="text-xs font-semibold text-ink-100">{t("topbar.announcements")}</span>
                    {unreadAnns.length > 0 ? (
                      <button
                        onClick={markAllAnnouncementsRead}
                        className="flex items-center gap-1 text-[10px] text-accent-400 hover:text-accent-300 cursor-pointer"
                      >
                        <CheckCheck className="size-3" /> {t("topbar.mark_all_read")}
                      </button>
                    ) : (
                      <span className="text-[10px] text-ink-500">{t("topbar.announcements_empty")}</span>
                    )}
                  </div>
                  <div className="max-h-56 overflow-y-auto border-b border-ink-700">
                    {announcements.slice(0, 5).map((a) => (
                      <div key={a.id} className="px-3 py-2 hover:bg-ink-850">
                        <button
                          onClick={() => toggleAnnouncement(a)}
                          className="flex w-full items-start gap-2.5 text-left cursor-pointer"
                        >
                          <span className="mt-0.5 shrink-0 text-accent-400">
                            {a.type === "announcement" ? <Megaphone className="size-3.5" /> : a.type === "maintenance" ? <Wrench className="size-3.5" /> : <Info className="size-3.5" />}
                          </span>
                          <div className="min-w-0 flex-1">
                            <div className={cn("truncate text-xs", a.is_read ? "text-ink-400" : "font-medium text-ink-100")}>{a.title}</div>
                            <div className="text-[10px] text-ink-500">
                              {new Date(a.created_at).toLocaleDateString(locale)}
                            </div>
                          </div>
                          {!a.is_read && <span className="mt-1 size-1.5 shrink-0 rounded-full bg-accent-500" />}
                          {a.is_pinned && <span className="mt-0.5 shrink-0 text-[9px] text-amber-400">{"●"}</span>}
                        </button>
                        <button className="ml-auto mt-1 text-ink-500 hover:text-danger" title={t("common.delete")} onClick={() => deleteAnnouncement(a.id)}><Trash2 className="size-3" /></button>
                        {expandedAnn === a.id && (
                          <div className="mt-1.5 space-y-1.5 pl-6 text-[11px] leading-relaxed text-ink-300">
                            <div dangerouslySetInnerHTML={{ __html: sanitizeHtml(a.content) }} />
                          </div>
                        )}
                      </div>
                    ))}
                  </div>
                </>
              )}
              {/* 实时通知 */}
              <div className="flex items-center justify-between border-b border-ink-700 px-3 py-2">
                <span className="text-xs font-semibold text-ink-100">{t("topbar.notifications")}</span>
                {(notifications?.length ?? 0) > 0 && (
                  <button
                    onClick={() => onClearNotifications?.()}
                    className="text-[10px] text-ink-400 hover:text-ink-100 cursor-pointer"
                  >
                    {t("topbar.clear_notifications")}
                  </button>
                )}
              </div>
              <div className="max-h-72 overflow-y-auto">
                {(notifications?.length ?? 0) === 0 ? (
                  <div className="px-3 py-6 text-center text-xs text-ink-500">{t("topbar.notifications_empty")}</div>
                ) : (
                  notifications!.map((n) => (
                    <button key={n.id} onClick={() => { if (n.id > 0) api.post(`/notifications/${n.id}/read`).catch(() => {}); }} className="flex w-full items-start gap-2.5 px-3 py-2 text-left hover:bg-ink-850">
                      <span className="mt-0.5 text-accent-400">
                        {n.kind === "calendar" ? <CalendarClock className="size-3.5" /> : n.kind === "alert" ? <ShieldAlert className="size-3.5" /> : <MailOpen className="size-3.5" />}
                      </span>
                      <div className="min-w-0 flex-1">
                        <div className="truncate text-xs text-ink-200">{n.text}</div>
                        <div className="text-[10px] text-ink-500">
                          {new Date(n.ts).toLocaleTimeString(locale, { hour: "2-digit", minute: "2-digit" })}
                        </div>
                      </div>
                    </button>
                  ))
                )}
              </div>
            </div>
          </>
        )}
      </div>

      <button onClick={toggleTheme} title={theme === "dark" ? t("topbar.light") : t("topbar.dark")} className="rounded-lg p-1.5 text-ink-400 hover:bg-ink-850 hover:text-ink-100 cursor-pointer">
        {theme === "dark" ? <Sun className="size-4" /> : <Moon className="size-4" />}
      </button>
      <button onClick={() => setLang(lang === "zh" ? "en" : "zh")} title={t("topbar.lang")} className="rounded-lg p-1.5 text-ink-400 hover:bg-ink-850 hover:text-ink-100 cursor-pointer">
        <Languages className="size-4" />
      </button>
      <button onClick={() => onOpenSettings("appearance")} title={t("topbar.settings")} className="rounded-lg p-1.5 text-ink-400 hover:bg-ink-850 hover:text-ink-100 cursor-pointer">
        <Settings className="size-4" />
      </button>

      <button
        onClick={() => setExpanded((v) => !v)}
        title={expanded ? t("rail.collapse") : t("rail.expand")}
        className="rounded-lg p-1.5 text-ink-400 hover:bg-ink-850 hover:text-ink-100 cursor-pointer"
      >
        {expanded ? <PanelLeftClose className="size-4" /> : <PanelLeftOpen className="size-4" />}
      </button>

      {/* 头像菜单:个人中心/登出 */}
      <UserMenu onOpenSettings={onOpenSettings} dropClass="bottom-0 left-full ml-2" />
    </aside>
  );
}
