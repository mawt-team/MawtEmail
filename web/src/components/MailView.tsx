import { useEffect, useMemo, useRef, useState } from "react";
import { Mail as MailIcon, Trash2, Reply, ReplyAll, Forward, MailOpen, MailCheck, Paperclip, Download, Star, Pin, Printer, Undo2, Eye, X, Send, CheckSquare, CalendarClock, ShieldAlert, Flag, AlarmClock, VolumeX, Volume2, Languages, LockKeyhole, MoreHorizontal, ChevronRight, AlertTriangle, UserPlus, Check } from "lucide-react";
import { Avatar, Button, ConfirmModal, EmptyState, PasswordInput, Spinner, cn, toast } from "@/components/ui";
import { formatTime } from "@/components/MailList";
import { sanitizeHtml, interceptRemoteImages } from "@/lib/sanitize";
import { useAuthStore } from "@/store/auth";
import { api } from "@/api/client";
import { apiBase } from "@/lib/server";
import { useI18n } from "@/i18n";
import type { MailDetail, Attachment, TrackingInfo } from "@/api/client";

// 支持在线预览的附件类型:图片与 PDF
const PREVIEWABLE: Record<string, boolean> = {
  "image/png": true,
  "image/jpeg": true,
  "image/gif": true,
  "image/webp": true,
  "application/pdf": true,
};

export default function MailView({
  mail,
  loading,
  onDelete,
  onToggleRead,
  onReply,
  onReplyAll,
  onForward,
  onToggleStar,
  onTogglePin,
  onRestore,
  onQuickReplySent,
}: {
  mail: MailDetail | undefined;
  loading: boolean;
  onDelete: () => void;
  onToggleRead: () => void;
  onReply: () => void;
  onReplyAll: () => void;
  onForward: () => void;
  onToggleStar: () => void;
  onTogglePin: () => void;
  onRestore?: () => void;
  onQuickReplySent?: () => void;
}) {
  const { t, lang } = useI18n();
  const locale = lang === "zh" ? "zh-CN" : "en-US";
  const [confirmDelete, setConfirmDelete] = useState(false);
  // 附件预览:image/pdf 用 objectURL 在模态内展示
  const [preview, setPreview] = useState<{ url: string; filename: string; isImage: boolean } | null>(null);
  // 预览 objectURL 引用:邮件切换/组件卸载时释放,防泄漏与跨邮件状态残留
  const previewRef = useRef(preview);
  previewRef.current = preview;
  useEffect(() => {
    return () => {
      if (previewRef.current) URL.revokeObjectURL(previewRef.current.url);
    };
  }, [mail?.id]);
  // 已读回执:发送后本地标记,避免重复请求
  const [receiptSent, setReceiptSent] = useState(false);
  // 邮件追踪状态(已发送且开启追踪的邮件:按收件人展示已读/未读)
  const [tracking, setTracking] = useState<TrackingInfo[] | null>(null);
  // 敏感邮件加锁(安全管家):命中加锁规则的邮件在阅读前要求应用安全锁二次验证
  const [mailLocked, setMailLocked] = useState(false);
  const [mailLockPass, setMailLockPass] = useState("");
  const [mailLockErr, setMailLockErr] = useState("");

  useEffect(() => {
    setTracking(null);
    // 跨邮件切换重置一次性状态:已读回执横幅/会议邀请回复/翻译结果,防串邮件
    setReceiptSent(false);
    setInviteReply("");
    setTranslated(null);
    if (!mail || !mail.folder?.startsWith("sent")) return;
    let alive = true;
    api
      .get<{ items: TrackingInfo[] }>(`/mails/${mail.id}/tracking`)
      .then((r) => { if (alive) setTracking(r.items ?? []); })
      .catch(() => { if (alive) setTracking([]); });
    return () => { alive = false; };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [mail?.id, mail?.folder]);
  // 打开邮件时检查敏感邮件加锁规则:命中且安全锁已启用时,解锁前不展示正文/附件。
  // 同一封邮件解锁后写入 sessionStorage,本次会话内不再重复拦截。
  useEffect(() => {
    if (!mail) return;
    setMailLocked(false);
    setMailLockErr("");
    if (sessionStorage.getItem(`mawt-lock-ok-${mail.id}`)) return;
    let alive = true;
    (async () => {
      try {
        const rules = await api.get<{ items: { match_type: string }[] }>("/mail-lock-rules");
        if (!rules?.items?.length) return;
        const st = await api.get<{ enabled: boolean }>("/lock/status");
        if (!st?.enabled) return; // 未设置应用安全锁:规则无从验证,不拦截
        const candidates = [
          mail.from,
          mail.subject,
          ...(mail.labels ?? []).map((l) => String(l.id)),
        ].filter(Boolean) as string[];
        for (const v of candidates) {
          const r = await api.get<{ locked: boolean }>(`/mail-lock-check?value=${encodeURIComponent(v)}`);
          if (alive && r?.locked) {
            setMailLocked(true);
            return;
          }
        }
      } catch {
        /* 检查失败不拦截 */
      }
    })();
    return () => { alive = false; };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [mail?.id]);

  // 解锁敏感邮件(与全局应用锁共用 /lock/verify 验证)
  function unlockMail() {
    if (!mail) return;
    api
      .post("/lock/verify", { password: mailLockPass })
      .then(() => {
        sessionStorage.setItem(`mawt-lock-ok-${mail.id}`, "1");
        setMailLocked(false);
        setMailLockPass("");
        setMailLockErr("");
      })
      .catch(() => setMailLockErr(t("lock.wrong")));
  }
  // 会议邀请回复状态:null=未回复
  const [inviteReply, setInviteReply] = useState<"" | "accepted" | "tentative" | "declined">("");
  const [inviteBusy, setInviteBusy] = useState(false);
  // 快速回复:一行式纯文本回复(Enter 发送)
  const [quickReply, setQuickReply] = useState("");
  const [quickBusy, setQuickBusy] = useState(false);
  // 举报垃圾/非垃圾邮件
  const [reportBusy, setReportBusy] = useState(false);
  const [flagBusy, setFlagBusy] = useState(false);
  // 阅读面板「更多」菜单(低频操作收敛)
  const [moreOpen, setMoreOpen] = useState(false);

  // 稍后提醒选项:1 小时/今晚 21 点/明天 9 点/下周 9 点/清除
  function snoozeOptions(): { label: string; ts: number }[] {
    const now = new Date();
    const at = (h: number) => {
      const d = new Date(now);
      d.setHours(h, 0, 0, 0);
      if (d.getTime() <= now.getTime()) d.setDate(d.getDate() + 1);
      return d;
    };
    const nextWeek = new Date(now);
    nextWeek.setDate(nextWeek.getDate() + 7);
    nextWeek.setHours(9, 0, 0, 0);
    return [
      { label: t("view.snooze_1h"), ts: now.getTime() / 1000 + 3600 },
      { label: t("view.snooze_tonight"), ts: at(21).getTime() / 1000 },
      { label: t("view.snooze_tomorrow"), ts: at(9).getTime() / 1000 },
      { label: t("view.snooze_nextweek"), ts: nextWeek.getTime() / 1000 },
      ...(mail?.snooze_until ? [{ label: t("view.snooze_clear"), ts: 0 }] : []),
    ];
  }

  // 设置稍后提醒(ts=0 清除)
  async function setSnooze(ts: number) {
    if (!mail) return;
    try {
      await api.patch(`/mails/${mail.id}`, { snooze_until: ts });
      setMoreOpen(false);
      toast(ts > 0 ? t("view.snooze_set") : t("view.snooze_cleared"));
      onQuickReplySent?.();
    } catch (e) {
      toast(e instanceof Error ? e.message : t("settings.save_failed"));
    }
  }

  // 重要度标记切换
  async function toggleImportant() {
    if (!mail || flagBusy) return;
    setFlagBusy(true);
    try {
      await api.patch(`/mails/${mail.id}`, { important: !mail.important });
      onQuickReplySent?.();
    } catch (e) {
      toast(e instanceof Error ? e.message : t("settings.save_failed"));
    } finally {
      setFlagBusy(false);
    }
  }

  // 会话静音切换
  async function toggleMute() {
    if (!mail) return;
    try {
      await api.patch(`/mails/${mail.id}`, { muted: !mail.muted });
      toast(mail.muted ? t("view.unmuted") : t("view.muted"));
      onQuickReplySent?.();
    } catch (e) {
      toast(e instanceof Error ? e.message : t("settings.save_failed"));
    }
  }

  // ---- P2 阅读体验:远程图片拦截 / 链接安全确认 / 纯文本视图 ----
  const [plainView, setPlainView] = useState(false);
  const [blockRemote, setBlockRemote] = useState(true); // 默认拦截远程图片
  const [showRemote, setShowRemote] = useState(false);  // 用户点击后显示
  const [remoteCount, setRemoteCount] = useState(0);
  const [pendingLink, setPendingLink] = useState<string | null>(null);
  // 邮件安全开关(设置中心持久化):发件人详情/代发详情/附件自动加载
  const [showSenderDetail, setShowSenderDetail] = useState(true);
  const [showForwardDetail, setShowForwardDetail] = useState(false);
  const [autoAttach, setAutoAttach] = useState(true);
  const [senderRevealed, setSenderRevealed] = useState(false);
  const [attachRevealed, setAttachRevealed] = useState(false);
  // 邮件群邀请卡片:点击正文中的邀请链接在当前页面弹窗确认(不跳转)
  const [invCardToken, setInvCardToken] = useState<string | null>(null);
  const [invCardInfo, setInvCardInfo] = useState<{ list_name?: string; list_address?: string; approval_required?: boolean } | null>(null);
  const [invCardBusy, setInvCardBusy] = useState(false);
  const [invCardDone, setInvCardDone] = useState<null | "accepted" | "reviewing">(null);

  // 打开邀请弹窗:拉取邀请信息(邀请链接仅发给本人,校验失败直接提示)
  function openGroupInvite(token: string) {
    setInvCardToken(token);
    setInvCardInfo(null);
    setInvCardDone(null);
    api
      .get<{ list_name?: string; list_address?: string; approval_required?: boolean }>(`/mail-list-invitations/${encodeURIComponent(token)}`)
      .then((inv) => setInvCardInfo(inv ?? null))
      .catch((e) => toast(e instanceof Error ? e.message : t("contacts.invite_invalid")));
  }

  // 接受邀请:审核规则由服务端判定(群主/管理员邀请或未开审核直接入群,否则进入审批队列)
  async function acceptGroupInvite() {
    if (!invCardToken || invCardBusy) return;
    setInvCardBusy(true);
    try {
      const r = await api.post<{ accepted: boolean; reviewing: boolean }>(`/mail-list-invitations/${encodeURIComponent(invCardToken)}/accept`, {});
      setInvCardDone(r.reviewing ? "reviewing" : "accepted");
      toast(r.reviewing ? t("contacts.invite_reviewing") : t("contacts.invite_accepted"));
      onQuickReplySent?.();
    } catch (e) {
      toast(e instanceof Error ? e.message : t("contacts.invite_accept_failed"));
    } finally {
      setInvCardBusy(false);
    }
  }

  // 读取偏好:load_remote_images=true 时自动加载远程图片(设置中心开关)
  useEffect(() => {
    api
      .get<{ load_remote_images?: boolean; hide_sender_detail?: boolean; read_show_forward_detail?: boolean; no_auto_load_attach?: boolean }>("/prefs")
      .then((p) => {
        setBlockRemote(!p?.load_remote_images);
        setShowSenderDetail(!p?.hide_sender_detail);
        setShowForwardDetail(!!p?.read_show_forward_detail);
        setAutoAttach(!p?.no_auto_load_attach);
      })
      .catch(() => {});
    setShowRemote(false);
    setPlainView(false);
    setSenderRevealed(false);
    setAttachRevealed(false);
  }, [mail?.id]);

  // 解析 raw 的 Sender 头(代发);开关开启时展示
  function senderOf(raw: string): string {
    const hit = /^sender:\s*(.+)$/im.exec(raw ?? "");
    return hit ? hit[1].trim() : "";
  }

  // 正文渲染:HTML 优先(净化 + 远程图片拦截),纯文本视图用转义文本
  const rendered = useMemo(() => {
    if (!mail) return { html: null as string | null, count: 0 };
    let raw: string | null = null;
    if (plainView) {
      raw = mail.body_text ? escHtml(mail.body_text) : null;
    } else if (mail.html_body) {
      raw = sanitizeHtml(mail.html_body);
    } else if (mail.body_text) {
      raw = escHtml(mail.body_text);
    }
    if (!raw) return { html: null, count: 0 };
    if (blockRemote && !showRemote && !plainView) {
      return interceptRemoteImages(raw);
    }
    return { html: raw, count: 0 };
  }, [mail, plainView, blockRemote, showRemote]);

  useEffect(() => setRemoteCount(rendered.count), [rendered.count]);

  // 外部链接点击拦截:确认后新窗口打开(同域放行;非 http/https/mailto 一律忽略);
  // 邮件群邀请链接(/group-invite/)不跳转,在当前页面弹窗确认接受。
  function onBodyClick(e: React.MouseEvent<HTMLDivElement>) {
    const a = (e.target as HTMLElement).closest("a");
    if (!a) return;
    const href = a.getAttribute("href") || "";
    if (!href || href.startsWith("#")) return;
    // 群邀请卡片链接:拦截跳转,弹窗确认接受
    const invMatch = /(?:group-invite%2F|group-invite\/)([0-9a-f]{64})/.exec(decodeURIComponent(href));
    if (invMatch) {
      e.preventDefault();
      openGroupInvite(invMatch[1]);
      return;
    }
    try {
      const url = new URL(href, window.location.origin);
      if (url.origin === window.location.origin) return;
      // 协议白名单:javascript:/data:/vbscript: 等一律拦截,防自 XSS
      if (url.protocol !== "http:" && url.protocol !== "https:" && url.protocol !== "mailto:") {
        return;
      }
    } catch {
      return;
    }
    e.preventDefault();
    setPendingLink(a.href);
  }

  // ---- 邮件翻译(参考网易 bb_translate;服务端配置后启用,未配置时点击提示) ----
  const [translated, setTranslated] = useState<string | null>(null);
  const [transBusy, setTransBusy] = useState(false);

  async function translateMail() {
    if (!mail || transBusy) return;
    if (translated) {
      setTranslated(null); // 再点恢复原文
      return;
    }
    setTransBusy(true);
    try {
      const target = lang === "zh" ? "en" : "zh";
      const r = await api.post<{ translated: string }>(`/mails/${mail.id}/translate?target=${target}`, {});
      setTranslated(r.translated);
    } catch (e) {
      toast(e instanceof Error ? e.message : t("view.translate_failed"));
    } finally {
      setTransBusy(false);
    }
  }

  // 举报垃圾邮件:移到 Spam 文件夹并刷新列表
  async function reportSpam() {
    if (!mail || reportBusy) return;
    setReportBusy(true);
    try {
      await api.post(`/mails/${mail.id}/spam`);
      toast(t("view.reported_spam"));
      onQuickReplySent?.();
    } catch (e) {
      toast(e instanceof Error ? e.message : t("view.report_failed"));
    } finally {
      setReportBusy(false);
    }
  }

  // 标记非垃圾:从 Spam 移回收件箱
  async function reportNotSpam() {
    if (!mail || reportBusy) return;
    setReportBusy(true);
    try {
      await api.post(`/mails/${mail.id}/not-spam`);
      toast(t("view.reported_not_spam"));
      onQuickReplySent?.();
    } catch (e) {
      toast(e instanceof Error ? e.message : t("view.report_failed"));
    } finally {
      setReportBusy(false);
    }
  }

  // 回复会议邀请(接受/暂定/拒绝);busy 防连点重复提交
  async function replyInvite(status: "accepted" | "tentative" | "declined") {
    if (!mail || inviteBusy) return;
    setInviteBusy(true);
    try {
      await api.post(`/mails/${mail.id}/invite-reply`, { status });
      setInviteReply(status);
      toast(t("view.invite_replied"));
    } catch (e) {
      toast(e instanceof Error ? e.message : t("view.invite_failed"));
    } finally {
      setInviteBusy(false);
    }
  }

  // 发送快速回复(纯文本 + In-Reply-To,保持会话线程)
  async function sendQuickReply() {
    const body = quickReply.trim();
    if (!mail || !body) return;
    setQuickBusy(true);
    try {
      const form = new FormData();
      form.append("to", mail.from);
      form.append("subject", mail.subject?.startsWith("Re:") ? mail.subject : `Re: ${mail.subject || ""}`.trim());
      form.append("body", body);
      if (mail.message_id) form.append("in_reply_to", mail.message_id);
      await api.postForm<{ status: string }>("/send", form);
      setQuickReply("");
      onQuickReplySent?.();
    } catch (e) {
      toast(e instanceof Error ? e.message : t("compose.send_failed"));
    } finally {
      setQuickBusy(false);
    }
  }
  if (loading && !mail) {
    return (
      <div className="flex h-full items-center justify-center">
        <Spinner />
      </div>
    );
  }
  if (!mail) {
    return (
      <EmptyState
        icon={<MailIcon className="size-10" />}
        title={t("view.select_hint")}
        hint={t("view.select_hint_desc")}
      />
    );
  }

  // 附件大小格式化
  function formatSize(n: number) {
    if (n < 1024) return `${n} B`;
    if (n < 1024 * 1024) return `${(n / 1024).toFixed(1)} KB`;
    return `${(n / 1024 / 1024).toFixed(1)} MB`;
  }

  // 打包下载全部附件(服务端流式 zip)
  async function downloadAllAttachments() {
    if (!mail) return;
    try {
      const token = useAuthStore.getState().token;
      const resp = await fetch(`${apiBase()}/mails/${mail.id}/attachments/download-all`, {
        headers: token ? { Authorization: `Bearer ${token}` } : {},
      });
      if (!resp.ok) {
        toast(t("view.download_all_failed"));
        return;
      }
      const blob = await resp.blob();
      const url = URL.createObjectURL(blob);
      const link = document.createElement("a");
      const base = (mail.subject || "mail").replace(/[\\/:*?"<>|]/g, "_").slice(0, 60) || "mail";
      link.href = url;
      link.download = `${base}.zip`;
      link.click();
      URL.revokeObjectURL(url);
    } catch {
      toast(t("view.download_all_failed"));
    }
  }

  async function downloadAttachment(a: Attachment) {
    if (!mail) return;
    const token = useAuthStore.getState().token;
    const resp = await fetch(`${apiBase()}/mails/${mail.id}/attachments/${a.index}/download`, {
      headers: token ? { Authorization: `Bearer ${token}` } : {},
    });
    if (!resp.ok) return;
    const blob = await resp.blob();
    const url = URL.createObjectURL(blob);
    const link = document.createElement("a");
    link.href = url;
    link.download = a.filename;
    link.click();
    URL.revokeObjectURL(url);
  }

  // 在线预览图片/PDF(复用下载接口,objectURL 在关闭时释放)
  async function previewAttachment(a: Attachment) {
    if (!mail) return;
    try {
      const token = useAuthStore.getState().token;
      const resp = await fetch(`${apiBase()}/mails/${mail.id}/attachments/${a.index}/download`, {
        headers: token ? { Authorization: `Bearer ${token}` } : {},
      });
      if (!resp.ok) {
        toast(t("view.preview_failed"));
        return;
      }
      const blob = await resp.blob();
      setPreview({
        url: URL.createObjectURL(blob),
        filename: a.filename,
        isImage: a.content_type.startsWith("image/"),
      });
    } catch {
      toast(t("view.preview_failed"));
    }
  }

  // 关闭预览并释放 objectURL
  function closePreview() {
    if (preview) URL.revokeObjectURL(preview.url);
    setPreview(null);
  }

  // 下载原始邮件为 .eml 文件(供其他客户端导入)
  async function downloadEml() {
    if (!mail) return;
    const token = useAuthStore.getState().token;
    const resp = await fetch(`${apiBase()}/mails/${mail.id}/raw`, {
      headers: token ? { Authorization: `Bearer ${token}` } : {},
    });
    if (!resp.ok) return;
    const blob = await resp.blob();
    const url = URL.createObjectURL(blob);
    const link = document.createElement("a");
    link.href = url;
    link.download = `${(mail.subject || "mail").replace(/[\\/:*?"<>|]/g, "_").slice(0, 80)}.eml`;
    link.click();
    URL.revokeObjectURL(url);
  }

  // 打印视图:新窗口渲染纯邮件内容后调用打印
  function printMail() {
    if (!mail) return;
    const win = window.open("", "_blank", "width=900,height=700");
    if (!win) return;
    const title = (mail.subject || t("view.no_subject")).replace(/</g, "&lt;");
    const from = (mail.from_name || mail.from).replace(/</g, "&lt;");
    win.document.write(
      `<!doctype html><html><head><meta charset="utf-8"><title>${title}</title>` +
        `<style>body{font-family:system-ui,sans-serif;max-width:760px;margin:32px auto;padding:0 16px;color:#222}` +
        `h1{font-size:20px}.meta{color:#666;font-size:13px;border-bottom:1px solid #ddd;padding-bottom:12px;margin-bottom:16px}` +
        `.body{line-height:1.7;font-size:14px}img{max-width:100%}@media print{body{margin:0}}</style></head><body>` +
        `<h1>${title}</h1>` +
        `<div class="meta">${t("compose.from")}: ${from} &lt;${escHtml(mail.from)}&gt;<br/>` +
        `${t("view.to").replace("{to}", mail.to.replace(/</g, "&lt;"))}<br/>${t("compose.date")}: ${new Date(mail.date * 1000).toLocaleString(locale)}</div>` +
        `<div class="body">${rendered.html || ""}</div>` +
        `<script>window.onload=()=>{setTimeout(()=>window.print(),300)}</` + `script></body></html>`
    );
    win.document.close();
  }

  return (
    <div className="flex h-full flex-col">
      {/* 操作栏:回复/转发/删除/星标常驻,其余收入「更多 ▾」 */}
      <div className="flex min-w-0 items-center gap-1 border-b border-ink-700 px-5 py-2.5">
        <Button variant="ghost" size="sm" onClick={onReply} className="shrink-0 text-xs">
          <Reply className="size-3.5" /> {t("view.reply")}
        </Button>
        <Button variant="ghost" size="sm" onClick={onReplyAll} className="hidden shrink-0 text-xs 2xl:flex">
          <ReplyAll className="size-3.5" /> {t("view.reply_all")}
        </Button>
        <Button variant="ghost" size="sm" onClick={onForward} className="shrink-0 text-xs">
          <Forward className="size-3.5" /> {t("view.forward")}
        </Button>
        <div className="min-w-0 flex-1" />
        <div className="relative shrink-0">
          <Button variant="ghost" size="sm" onClick={() => setMoreOpen((v) => !v)} className="text-xs">
            <MoreHorizontal className="size-3.5" /> {t("view.more_actions")}
          </Button>
          {moreOpen && (
            <>
              <div className="fixed inset-0 z-40" onClick={() => setMoreOpen(false)} />
              <div className="absolute right-0 top-full z-50 mt-1 w-48 rounded-lg border border-ink-700 bg-ink-900 py-1 shadow-xl">
                <button
                  onClick={() => { setMoreOpen(false); onToggleRead(); }}
                  className="flex w-full items-center gap-2 px-3 py-1.5 text-left text-xs text-ink-200 hover:bg-ink-850 cursor-pointer"
                >
                  {mail.is_read ? <MailOpen className="size-3.5" /> : <MailCheck className="size-3.5" />}
                  {mail.is_read ? t("view.mark_unread") : t("view.mark_read")}
                </button>
                <button
                  onClick={() => { setMoreOpen(false); toggleImportant(); }}
                  disabled={flagBusy}
                  className="flex w-full items-center gap-2 px-3 py-1.5 text-left text-xs text-ink-200 hover:bg-ink-850 cursor-pointer disabled:text-ink-600"
                >
                  <Flag className={cn("size-3.5", mail.important && "fill-accent-500 text-accent-500")} />
                  {mail.important ? t("view.unimportant") : t("view.important")}
                </button>
                {/* 稍后提醒子菜单 */}
                <div className="group relative">
                  <button className="flex w-full items-center gap-2 px-3 py-1.5 text-left text-xs text-ink-200 hover:bg-ink-850 cursor-pointer">
                    <AlarmClock className="size-3.5" />
                    <span className="flex-1">{t("view.snooze")}</span>
                    <ChevronRight className="size-3" />
                  </button>
                  <div className="absolute right-full top-0 mr-1 hidden w-32 rounded-lg border border-ink-700 bg-ink-900 py-1 shadow-xl group-hover:block">
                    {snoozeOptions().map((o) => (
                      <button
                        key={o.label}
                        onClick={() => { setMoreOpen(false); void setSnooze(o.ts); }}
                        className="block w-full px-3 py-1.5 text-left text-xs text-ink-200 hover:bg-ink-850 cursor-pointer"
                      >
                        {o.label}
                      </button>
                    ))}
                  </div>
                </div>
                <button
                  onClick={() => { setMoreOpen(false); toggleMute(); }}
                  className="flex w-full items-center gap-2 px-3 py-1.5 text-left text-xs text-ink-200 hover:bg-ink-850 cursor-pointer"
                >
                  {mail.muted ? <Volume2 className="size-3.5" /> : <VolumeX className="size-3.5" />}
                  {mail.muted ? t("view.unmute") : t("view.mute")}
                </button>
                <button
                  onClick={() => { setMoreOpen(false); onTogglePin(); }}
                  className="flex w-full items-center gap-2 px-3 py-1.5 text-left text-xs text-ink-200 hover:bg-ink-850 cursor-pointer"
                >
                  <Pin className={cn("size-3.5", mail.pinned && "text-accent-400")} />
                  {mail.pinned ? t("view.unpin") : t("view.pin")}
                </button>
                <button
                  onClick={() => { setMoreOpen(false); downloadEml(); }}
                  className="flex w-full items-center gap-2 px-3 py-1.5 text-left text-xs text-ink-200 hover:bg-ink-850 cursor-pointer"
                >
                  <Download className="size-3.5" /> {t("view.export")}
                </button>
                <button
                  onClick={() => { setMoreOpen(false); printMail(); }}
                  className="flex w-full items-center gap-2 px-3 py-1.5 text-left text-xs text-ink-200 hover:bg-ink-850 cursor-pointer"
                >
                  <Printer className="size-3.5" /> {t("view.print")}
                </button>
                <button
                  onClick={() => { setMoreOpen(false); void translateMail(); }}
                  disabled={transBusy}
                  className="flex w-full items-center gap-2 px-3 py-1.5 text-left text-xs text-ink-200 hover:bg-ink-850 cursor-pointer disabled:text-ink-600"
                >
                  <Languages className="size-3.5" />
                  {translated ? t("view.translate_orig") : t("view.translate")}
                </button>
                <button
                  onClick={async () => {
                    setMoreOpen(false);
                    try {
                      await api.post("/tasks", { title: mail.subject || t("view.no_subject"), mail_id: mail.id });
                      toast(t("tasks.added"));
                    } catch (e) {
                      toast(e instanceof Error ? e.message : t("settings.save_failed"));
                    }
                  }}
                  className="flex w-full items-center gap-2 px-3 py-1.5 text-left text-xs text-ink-200 hover:bg-ink-850 cursor-pointer"
                >
                  <CheckSquare className="size-3.5" /> {t("tasks.add_from_mail")}
                </button>
                {mail.folder === "trash" && onRestore && (
                  <button
                    onClick={() => { setMoreOpen(false); onRestore(); }}
                    className="flex w-full items-center gap-2 px-3 py-1.5 text-left text-xs text-ink-200 hover:bg-ink-850 cursor-pointer"
                  >
                    <Undo2 className="size-3.5" /> {t("view.restore")}
                  </button>
                )}
                {mail.folder === "spam" ? (
                  <button
                    onClick={() => { setMoreOpen(false); reportNotSpam(); }}
                    disabled={reportBusy}
                    className="flex w-full items-center gap-2 px-3 py-1.5 text-left text-xs text-ink-200 hover:bg-ink-850 cursor-pointer disabled:text-ink-600"
                  >
                    <ShieldAlert className="size-3.5" /> {t("view.report_not_spam")}
                  </button>
                ) : (
                  <button
                    onClick={() => { setMoreOpen(false); reportSpam(); }}
                    disabled={reportBusy}
                    className="flex w-full items-center gap-2 px-3 py-1.5 text-left text-xs text-ink-200 hover:bg-ink-850 cursor-pointer disabled:text-ink-600"
                  >
                    <ShieldAlert className="size-3.5" /> {t("view.report_spam")}
                  </button>
                )}
              </div>
            </>
          )}
        </div>
        <Button variant="ghost" size="sm" onClick={onToggleStar} className="shrink-0 text-xs">
          <Star className={cn("size-3.5", mail.starred && "fill-accent-500 text-accent-500")} />
          {mail.starred ? t("list.unstar") : t("list.star")}
        </Button>
        <Button variant="danger" size="sm" onClick={() => (mail.folder === "trash" ? setConfirmDelete(true) : onDelete())} className="shrink-0 text-xs">
          <Trash2 className="size-3.5" />
          {mail.folder === "trash" ? t("view.permanent_delete") : t("view.delete")}
        </Button>
      </div>

      {/* 永久删除二次确认(垃圾箱内) */}
      {confirmDelete && (
        <ConfirmModal
          title={t("view.permanent_delete")}
          message={t("view.perm_delete_confirm")}
          confirmLabel={t("common.confirm")}
          cancelLabel={t("common.cancel")}
          onConfirm={() => { setConfirmDelete(false); onDelete(); }}
          onClose={() => setConfirmDelete(false)}
        />
      )}

      {/* 邮件内容 */}
      <div className="flex-1 overflow-y-auto">
        <div className="px-6 py-5">
          <h1 className="text-xl font-bold text-ink-100">
            {mail.subject || t("view.no_subject")}
          </h1>

          {/* 紧急邮件横幅:发件方标记高优先级时展示 */}
          {mail.priority && (
            <div className="mt-3 flex items-center gap-2 rounded-lg border border-danger/30 bg-danger/10 px-4 py-2.5">
              <AlertTriangle className="size-4 shrink-0 text-danger" />
              <span className="text-xs text-ink-200">{t("view.urgent_banner")}</span>
            </div>
          )}

          {/* 发件人行 */}
          <div className="mt-4 flex items-start gap-3 rounded-card border border-ink-700 bg-ink-900 p-3.5">
            <Avatar name={mail.from_name || mail.from} size={40} />
            <div className="min-w-0 flex-1">
              <div className="flex items-baseline justify-between gap-2">
                <span className="truncate text-sm font-semibold text-ink-100">
                  {mail.from_name || mail.from}
                </span>
                <span className="shrink-0 text-xs text-ink-400">
                  {formatTime(mail.date)}
                </span>
              </div>
              {showSenderDetail || senderRevealed ? (
                <div className="mt-0.5 truncate text-xs text-ink-400">{mail.from}</div>
              ) : (
                <button
                  onClick={() => setSenderRevealed(true)}
                  className="mt-0.5 text-xs text-ink-500 underline decoration-ink-600 hover:text-ink-300 cursor-pointer"
                >
                  {t("view.show_sender")}
                </button>
              )}
              {showForwardDetail && senderOf(mail.raw) && !mail.from.includes(senderOf(mail.raw)) && (
                <div className="mt-0.5 truncate text-xs text-ink-500">
                  {t("view.on_behalf").replace("{s}", senderOf(mail.raw))}
                </div>
              )}
              <div className="mt-0.5 truncate text-xs text-ink-500">
                {t("view.to").replace("{to}", mail.to)}
              </div>
            </div>
          </div>

          {/* 会议邀请横幅:接受/暂定/拒绝 */}
          {mail.invite_uid && inviteReply === "" && (
            <div className="mt-4 flex flex-wrap items-center gap-3 rounded-lg border border-accent-500/30 bg-accent-500/10 px-4 py-2.5">
              <CalendarClock className="size-4 shrink-0 text-accent-400" />
              <span className="flex-1 text-xs text-ink-200">{t("view.invite_banner")}</span>
              <Button size="sm" onClick={() => replyInvite("accepted")}>{t("view.invite_accept")}</Button>
              <Button variant="outline" size="sm" onClick={() => replyInvite("tentative")}>{t("view.invite_tentative")}</Button>
              <Button variant="outline" size="sm" onClick={() => replyInvite("declined")}>{t("view.invite_decline")}</Button>
            </div>
          )}
          {mail.invite_uid && inviteReply !== "" && (
            <div className="mt-4 rounded-lg border border-ink-700 bg-ink-900 px-4 py-2.5 text-xs text-ink-300">
              {t("view.invite_replied")}
            </div>
          )}

          {/* 已读回执横幅:收件箱中请求回执的邮件 */}
          {mail.receipt_requested && mail.folder === "inbox" && !receiptSent && (
            <div className="mt-4 flex items-center gap-3 rounded-lg border border-accent-500/30 bg-accent-500/10 px-4 py-2.5">
              <MailCheck className="size-4 shrink-0 text-accent-400" />
              <span className="flex-1 text-xs text-ink-200">{t("view.receipt_banner")}</span>
              <Button
                size="sm"
                onClick={async () => {
                  try {
                    await api.post(`/mails/${mail.id}/receipt`);
                    setReceiptSent(true);
                    toast(t("view.receipt_sent"));
                  } catch (e) {
                    toast(e instanceof Error ? e.message : t("view.receipt_failed"));
                  }
                }}
              >
                {t("view.receipt_send")}
              </Button>
              <Button variant="outline" size="sm" onClick={() => setReceiptSent(true)}>
                {t("view.receipt_ignore")}
              </Button>
            </div>
          )}

          {/* 邮件追踪状态:已发送且开启追踪的邮件,按收件人展示已读/未读 */}
          {tracking && tracking.length > 0 && (
            <div className="mt-4 rounded-lg border border-ink-700 bg-ink-900 px-4 py-2.5">
              <div className="mb-1.5 flex items-center gap-2 text-xs font-medium text-ink-200">
                <Eye className="size-3.5 text-accent-400" />
                {t("view.tracking_title")}
              </div>
              <div className="space-y-1">
                {tracking.map((tr) => (
                  <div key={tr.recipient} className="flex items-center gap-2 text-xs text-ink-300">
                    <span className="min-w-0 flex-1 truncate">{tr.recipient}</span>
                    {tr.is_read ? (
                      <span className="inline-flex shrink-0 items-center gap-1 text-accent-400">
                        <MailCheck className="size-3.5" />
                        {t("view.tracking_read")}
                        {tr.read_at ? ` · ${formatTime(Math.floor(new Date(tr.read_at).getTime() / 1000))}` : ""}
                      </span>
                    ) : (
                      <span className="shrink-0 text-ink-500">{t("view.tracking_unread")}</span>
                    )}
                  </div>
                ))}
              </div>
            </div>
          )}
          
          {/* 敏感邮件加锁遮罩(安全管家):命中规则的邮件解锁前不展示附件/正文 */}
          {mailLocked ? (
            <div className="mt-4 rounded-xl border border-ink-700 bg-ink-900 p-8 text-center">
              <LockKeyhole className="mx-auto size-8 text-accent-400" />
              <div className="mt-3 text-sm font-semibold text-ink-100">{t("guard.mail_locked")}</div>
              <p className="mt-1 text-xs text-ink-400">{t("guard.mail_locked_hint")}</p>
              <div className="mx-auto mt-4 flex max-w-xs gap-2">
                <PasswordInput
                  value={mailLockPass}
                  onChange={(e) => setMailLockPass(e.target.value)}
                  onKeyDown={(e) => e.key === "Enter" && unlockMail()}
                  placeholder={t("lock.pass_ph")}
                />
                <Button onClick={unlockMail} className="shrink-0">{t("lock.unlock")}</Button>
              </div>
              {mailLockErr && <p className="mt-2 text-xs text-danger">{mailLockErr}</p>}
            </div>
          ) : (
            <>
          {/* 附件区域(auto_load_attachments 关闭时折叠,点击展开) */}
          {mail.attachments.length > 0 && (autoAttach || attachRevealed) && (
            <div className="mt-4">
              <div className="mb-2 flex items-center gap-1.5 text-xs font-medium text-ink-400">
                <Paperclip className="size-3.5" />
                {t("view.attachments").replace("{n}", String(mail.attachments.length))}
                <span className="flex-1" />
                {mail.attachments.length > 1 && (
                  <button
                    onClick={downloadAllAttachments}
                    className="flex items-center gap-1 rounded-md border border-ink-700 px-2 py-0.5 text-[10px] text-ink-300 hover:border-accent-500 hover:text-accent-400 cursor-pointer"
                    title={t("view.download_all_hint")}
                  >
                    <Download className="size-3" /> {t("view.download_all")}
                  </button>
                )}
              </div>
              <div className="flex flex-wrap gap-2">
                {mail.attachments.map((a) => (
                  <div
                    key={a.index}
                    className="group flex max-w-60 items-center gap-2 rounded-lg border border-ink-700 bg-ink-900 px-3 py-2 transition-colors hover:border-ink-600 hover:bg-ink-850"
                  >
                    <button
                      onClick={() => downloadAttachment(a)}
                      title={t("view.download_hint")}
                      className="flex min-w-0 flex-1 items-center gap-2 text-left cursor-pointer"
                    >
                      <Paperclip className="size-4 shrink-0 text-accent-400" />
                      <span className="min-w-0">
                        <span className="block truncate text-xs font-medium text-ink-200 group-hover:text-ink-100">
                          {a.filename}
                        </span>
                        <span className="block text-[10px] text-ink-500">
                          {formatSize(a.size)}
                        </span>
                      </span>
                      <Download className="size-3.5 shrink-0 text-ink-500 group-hover:text-accent-400" />
                    </button>
                    {PREVIEWABLE[a.content_type.toLowerCase()] && (
                      <button
                        onClick={() => previewAttachment(a)}
                        title={t("view.preview")}
                        className="shrink-0 rounded-md border border-ink-700 px-2 py-1 text-[10px] text-ink-300 hover:border-accent-500 hover:text-accent-400 cursor-pointer"
                      >
                        <Eye className="size-3" />
                      </button>
                    )}
                  </div>
                ))}
              </div>
            </div>
          )}
          {mail.attachments.length > 0 && !autoAttach && !attachRevealed && (
            <div className="mt-4 flex items-center gap-3 rounded-lg border border-ink-700 bg-ink-900 px-4 py-2.5">
              <Paperclip className="size-3.5 shrink-0 text-ink-400" />
              <span className="flex-1 text-xs text-ink-300">
                {t("view.attachments_hidden").replace("{n}", String(mail.attachments.length))}
              </span>
              <Button size="sm" variant="outline" onClick={() => setAttachRevealed(true)}>
                {t("view.show_attachments")}
              </Button>
            </div>
          )}
          {remoteCount > 0 && (
            <div className="mt-4 flex items-center gap-3 rounded-lg border border-ink-700 bg-ink-900 px-4 py-2.5">
              <span className="flex-1 text-xs text-ink-300">
                {t("view.remote_blocked").replace("{n}", String(remoteCount))}
              </span>
              <Button size="sm" variant="outline" onClick={() => setShowRemote(true)}>
                {t("view.remote_show")}
              </Button>
            </div>
          )}

          {/* 译文条(翻译视图,参考网易原文/译文切换) */}
          {translated && (
            <div className="mt-4 rounded-lg border border-accent-500/30 bg-accent-500/10 px-4 py-3">
              <div className="mb-1 text-[10px] font-medium text-ink-400">{t("view.translate_result")}</div>
              <div
                className="mail-body text-sm text-ink-100"
                onClick={onBodyClick}
                dangerouslySetInnerHTML={{ __html: escHtml(translated) }}
              />
            </div>
          )}

          {/* 正文 */}
          <div className="mt-5">
            {rendered.html ? (
              <div
                className="mail-body text-sm text-ink-100"
                onClick={onBodyClick}
                dangerouslySetInnerHTML={{ __html: rendered.html }}
              />
            ) : (
              <p className="text-sm text-ink-400">{t("view.no_body")}</p>
            )}
          </div>
            </>
          )}
        </div>
      </div>

      {/* 附件预览模态:图片用 img,PDF 用 iframe;Esc/点击关闭 */}
      {preview && (
        <div
          className="fixed inset-0 z-[70] flex flex-col bg-black/70"
          onClick={closePreview}
        >
          <div className="flex items-center gap-2 border-b border-ink-700 bg-ink-900 px-4 py-2" onClick={(e) => e.stopPropagation()}>
            <Paperclip className="size-3.5 text-accent-400" />
            <span className="min-w-0 flex-1 truncate text-xs font-medium text-ink-100">{preview.filename}</span>
            <Button variant="ghost" size="sm" onClick={closePreview} className="text-xs">
              <X className="size-3.5" /> {t("common.close")}
            </Button>
          </div>
          <div className="flex flex-1 items-center justify-center overflow-auto p-4">
            {preview.isImage ? (
              <img
                src={preview.url}
                alt={preview.filename}
                className="max-h-full max-w-full rounded-card object-contain"
                onClick={(e) => e.stopPropagation()}
              />
            ) : (
              <iframe
                src={preview.url}
                title={preview.filename}
                // 无 allow-scripts/allow-same-origin:PDF 渲染在完全沙箱内,防脚本执行
                sandbox=""
                className="h-full w-full rounded-card border border-ink-700 bg-white"
                onClick={(e) => e.stopPropagation()}
              />
            )}
          </div>
        </div>
      )}

      {/* 邮件群邀请卡片弹窗:在当前页面确认接受,不跳转(审核规则由服务端判定) */}
      {invCardToken && (
        <div className="fixed inset-0 z-[70] flex items-center justify-center bg-black/60 p-4" onClick={() => setInvCardToken(null)}>
          <div role="dialog" aria-modal="true" aria-label={t("contacts.invite_title")} className="w-full max-w-sm rounded-xl border border-ink-700 bg-ink-900 p-6 shadow-2xl" onClick={(e) => e.stopPropagation()}>
            {invCardDone ? (
              <div className="space-y-4 py-4 text-center">
                <div className="mx-auto flex size-12 items-center justify-center rounded-full bg-accent-500 text-on-accent"><Check className="size-6" /></div>
                <div className="text-sm text-ink-100">{invCardDone === "reviewing" ? t("contacts.invite_reviewing") : t("contacts.invite_accepted")}</div>
                <Button variant="outline" size="sm" onClick={() => setInvCardToken(null)}>{t("common.close")}</Button>
              </div>
            ) : (
              <div className="space-y-5">
                <div>
                  <div className="text-[15px] font-semibold text-ink-100">{t("contacts.invite_title")}</div>
                  <p className="mt-1 text-xs text-ink-400">
                    {invCardInfo?.list_name || invCardInfo?.list_address || t("common.loading")}
                  </p>
                  {invCardInfo?.approval_required && (
                    <p className="mt-2 rounded-lg border border-ink-700 bg-ink-950 px-3 py-2 text-[11px] text-ink-400">
                      {t("contacts.join_approval")}
                    </p>
                  )}
                </div>
                <div className="flex justify-end gap-2">
                  <Button variant="outline" size="sm" onClick={() => setInvCardToken(null)}>{t("common.cancel")}</Button>
                  <Button size="sm" onClick={() => void acceptGroupInvite()} disabled={invCardBusy || !invCardInfo}>
                    {invCardBusy ? <Spinner className="size-3.5 border-ink-600 border-t-accent-500" /> : <UserPlus className="size-3.5" />}
                    {t("contacts.invite_accept")}
                  </Button>
                </div>
              </div>
            )}
          </div>
        </div>
      )}

      {/* 外部链接安全确认(钓鱼防护) */}
      {pendingLink && (
        <ConfirmModal
          title={t("view.link_warn_title")}
          message={`${t("view.link_warn_msg")}\n\n${pendingLink}`}
          confirmLabel={t("view.link_continue")}
          cancelLabel={t("common.cancel")}
          onConfirm={() => {
            // 二次校验协议(防 pendingLink 被篡改为 javascript: 等)
            try {
              const u = new URL(pendingLink);
              if (u.protocol === "http:" || u.protocol === "https:") {
                window.open(pendingLink, "_blank", "noopener,noreferrer");
              }
            } catch {
              /* 非法 URL 忽略 */
            }
            setPendingLink(null);
          }}
          onClose={() => setPendingLink(null)}
        />
      )}

      {/* 快速回复条:一行式回复(Enter 发送),完整回复走 Compose */}
      {mail && (
        <div className="flex items-center gap-2 border-t border-ink-700 bg-ink-900 px-5 py-3">
          <Button variant="outline" size="sm" onClick={onReply} className="shrink-0">
            <Reply className="size-3.5" /> {t("view.full_reply")}
          </Button>
          <input
            value={quickReply}
            onChange={(e) => setQuickReply(e.target.value)}
            onKeyDown={(e) => {
              if (e.key === "Enter" && !e.shiftKey && !quickBusy) {
                e.preventDefault();
                void sendQuickReply();
              }
            }}
            placeholder={t("view.quick_reply_ph")}
            className="min-w-0 flex-1 rounded-lg border border-ink-700 bg-ink-950 px-3 py-1.5 text-[13px] text-ink-100 placeholder:text-ink-400 outline-none transition-colors focus:border-accent-500"
          />
          <Button size="sm" onClick={sendQuickReply} disabled={!quickReply.trim() || quickBusy}>
            {quickBusy ? <Spinner className="size-3.5 border-ink-600 border-t-accent-500" /> : <Send className="size-3.5" />}
            {t("view.quick_reply_send")}
          </Button>
        </div>
      )}
    </div>
  );
}

// escHtml 转义纯文本为安全 HTML(纯文本视图渲染用)。
function escHtml(s: string): string {
  return s
    .replace(/&/g, "&amp;")
    .replace(/</g, "&lt;")
    .replace(/>/g, "&gt;")
    .replace(/\n/g, "<br/>");
}

// interceptRemoteImages 已移至 lib/sanitize 导出(委托邮件预览共用)
