import { useEffect, useState } from "react";
import { Copy, RefreshCw, Power, Trash2, Settings2, PenLine, X } from "lucide-react";
import { api, externalDisplayName, type Mailbox, type MailTemplate, type MailLabel } from "@/api/client";
import { Button, Card, ConfirmModal, Hint, Input, Select, Switch, toast, cn } from "@/components/ui";
import TagManager from "@/components/TagManager";
import IncomingRulesModal from "@/components/IncomingRulesModal";
import { TemplateManagerDialog } from "@/components/Compose";
import { useAuthStore } from "@/store/auth";
import { useI18n } from "@/i18n";

// 账户额度响应(/limits API)
interface AccountLimits {
  quota_bytes: number; max_mails: number; cloud_max_file_bytes: number; max_group_recipients: number;
  cloud_retain_days: number; cloud_quota_bytes: number; cloud_ttl_days: number;
  max_filter_rules: number; max_aggregate_rules: number; max_contact_groups: number;
  max_mail_templates: number; max_devices: number; max_external_accounts: number;
  max_notes: number; mail_recovery_days: number; trash_retention_days: number;
  mail_count: number; filter_count: number; template_count: number; note_count: number;
  contact_group_count: number; aggregate_rule_count: number; external_account_count: number; device_count: number;
}

// 外部账号(与 /external-accounts 结构一致)
interface ExtAcct {
  id: number;
  provider: string;
  host: string;
  port: number;
  use_tls: boolean;
  username: string;
  enabled: boolean;
  folder: string;
  last_fetch_at?: string;
  last_error?: string;
}
// 从 account key(local / ext:<id>) 解析出后端 account_id。
function accountIDFromKey(key: string): number {
  if (key.startsWith("ext:")) return Number(key.slice(4)) || 0;
  return 0;
}

interface SigItem {
  id: number;
  name: string;
  html: string;
  is_default_new: boolean;
  is_default_reply: boolean;
  is_default_forward: boolean;
}
// ---- 额度展示行: 标签 + 已用/上限 + 进度条 ----
function fmtB(n: number) {
  if (n < 1024 * 1024) return `${(n / 1024).toFixed(0)} KB`;
  if (n < 1024 * 1024 * 1024) return `${(n / 1024 / 1024).toFixed(1)} MB`;
  return `${(n / 1024 / 1024 / 1024).toFixed(2)} GB`;
}

// 容量进度条
function QuotaBar({ used, max }: { used: number; max: number }) {
  const pct = max > 0 ? Math.min(100, (used / max) * 100) : 0;
  return (
    <div className="h-2 w-full overflow-hidden rounded-full bg-ink-800">
      <div
        className={cn("h-full rounded-full transition-all", pct > 80 ? "bg-danger" : "bg-accent-500")}
        style={{ width: `${pct}%` }}
      />
    </div>
  );
}
function LimitRow({ label, used, max, bytes, suffix }: { label: string; used?: number; max: number; bytes?: boolean; suffix?: string }) {
  const { t } = useI18n();
  const fmtVal = (v: number) => bytes ? fmtB(v) : String(v);
  const display = max === 0 ? t("limits.unlimited") : (suffix ? `${max} ${suffix}` : fmtVal(max));
  const pct = max > 0 && used !== undefined ? Math.min(100, (used / max) * 100) : 0;
  return (
    <div className="flex items-center justify-between gap-3 text-xs">
      <span className="min-w-0 flex-1 text-ink-300">{label}</span>
      <div className="flex items-center gap-2">
        {used !== undefined && max > 0 && (
          <span className="h-1.5 w-16 overflow-hidden rounded bg-ink-800">
            <span className={`block h-full rounded ${pct > 80 ? "bg-danger" : "bg-accent-500"}`} style={{ width: `${pct}%` }} />
          </span>
        )}
        <span className="w-24 text-right text-ink-500">
          {used !== undefined ? `${bytes ? fmtB(used) : used} / ` : ""}{display}
        </span>
      </div>
    </div>
  );
}

// ---- 邮箱设置:左账户列表 + 右四页签(账号/写信/收信/额度/其他),对标网易「邮箱设置」 ----
export default function MailboxSettingsPage({ initialAccount, onNavigate }: { initialAccount?: string; onNavigate?: (cat: string) => void }) {
  const { t } = useI18n();
  const user = useAuthStore((s) => s.user);
  const localEmail = user?.email ?? "";
  const [sel, setSel] = useState<string>(initialAccount ?? "local"); // local | ext:{id}
  const [tab, setTab] = useState<"account" | "compose" | "receive" | "limits" | "other">("account");
  const [exts, setExts] = useState<ExtAcct[]>([]);
  const [confirmDelExt, setConfirmDelExt] = useState<ExtAcct | null>(null);
  const [boxes, setBoxes] = useState<Mailbox[]>([]);
  const [quota, setQuota] = useState<{ used_bytes: number; quota_bytes: number } | null>(null);
  const [sigs, setSigs] = useState<SigItem[]>([]);
  const [tpls, setTpls] = useState<MailTemplate[]>([]);
  // 偏好(合并保存)
  const [notes, setNotes] = useState<Record<string, string>>({});
  const [noteDraft, setNoteDraft] = useState("");
  const [delaySend, setDelaySend] = useState(0);
  const [blacklist, setBlacklist] = useState("");
  const [whitelist, setWhitelist] = useState("");
  const [autoReply, setAutoReply] = useState({ enabled: false, subject: "", body: "" });
  const [forward, setForward] = useState({ enabled: false, address: "" });
  const [calOn, setCalOn] = useState(false);
  // 标签管理(收信页签:展示概览 + 弹窗管理) + 来信分类规则弹窗 + 模板管理弹窗
  const [labelsList, setLabelsList] = useState<MailLabel[]>([]);
  const [tagMgrOpen, setTagMgrOpen] = useState(false);
  const [rulesOpen, setRulesOpen] = useState(false);
  const [tplMgrOpen, setTplMgrOpen] = useState(false);
  const [bwEdit, setBwEdit] = useState<"black" | "white" | null>(null);
  const [accountLimits, setAccountLimits] = useState<AccountLimits | null>(null);

  const selExt = sel.startsWith("ext:") ? exts.find((e) => e.id === Number(sel.slice(4))) : undefined;

  // 根据当前选中账号加载账号级设置
  useEffect(() => {
    api.get<ExtAcct[]>("/external-accounts").then((l) => setExts(l ?? [])).catch(() => {});
    api.get<Mailbox[]>("/mailboxes").then((b) => setBoxes(b ?? [])).catch(() => {});
    api.get<{ used_bytes: number; quota_bytes: number }>("/quota").then(setQuota).catch(() => {});
  }, []);

  useEffect(() => {
    const accountIDParam = `account_id=${encodeURIComponent(sel)}`;
    api.get<SigItem[]>(`/signatures?${accountIDParam}`).then((l) => setSigs(l ?? [])).catch(() => {});
    api.get<MailTemplate[]>(`/templates?${accountIDParam}`).then((l) => setTpls(l ?? [])).catch(() => {});
    api.get<MailLabel[]>(`/labels?account_id=${accountIDFromKey(sel)}`).then((l) => setLabelsList(l ?? [])).catch(() => {});
    api.get<AccountLimits>(`/limits?${accountIDParam}`).then((l) => setAccountLimits(l ?? null)).catch(() => {});
    api
      .get<{
        account_notes?: string; delay_send_minutes?: number; blacklist?: string; whitelist?: string;
        auto_reply_enabled?: boolean; auto_reply_subject?: string; auto_reply_body?: string;
        forward_enabled?: boolean; forward_address?: string; account_calendar?: string;
      }>(`/prefs?${accountIDParam}`)
      .then((p) => {
        try { setNotes(p?.account_notes ? JSON.parse(p.account_notes) : {}); } catch { /* 忽略 */ }
        setDelaySend(p?.delay_send_minutes ?? 0);
        setBlacklist(p?.blacklist ? (JSON.parse(p.blacklist) as string[]).join(", ") : "");
        setWhitelist(p?.whitelist ? (JSON.parse(p.whitelist) as string[]).join(", ") : "");
        setAutoReply({ enabled: !!p?.auto_reply_enabled, subject: p?.auto_reply_subject ?? "", body: p?.auto_reply_body ?? "" });
        setForward({ enabled: !!p?.forward_enabled, address: p?.forward_address ?? "" });
        try {
          const cal = p?.account_calendar ? JSON.parse(p.account_calendar) as Record<string, boolean> : {};
          setCalOn(!!cal[sel]);
        } catch { setCalOn(false); }
      })
      .catch(() => {});
  }, [sel]);

  // 切换账户时同步备注/日历开关草稿
  useEffect(() => {
    setNoteDraft(notes[sel] ?? "");
    if (sel === "local") return;
    api.get<{ account_calendar?: string }>("/prefs").then((p) => {
      try {
        const cal = p?.account_calendar ? JSON.parse(p.account_calendar) as Record<string, boolean> : {};
        setCalOn(!!cal[sel]);
      } catch { setCalOn(false); }
    }).catch(() => {});
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [sel]);

  function savePrefs(patch: Record<string, unknown>) {
    api.get<Record<string, unknown>>(`/prefs?account_id=${encodeURIComponent(sel)}`).then((c) =>
      api.put(`/prefs?account_id=${encodeURIComponent(sel)}`, { ...c, ...patch })
    ).then(() => toast(t("settings.saved"))).catch(() => toast(t("settings.save_failed")));
  }

  // 标签列表刷新(弹窗内完成增删改后回调)
  function reloadLabels() {
    api.get<MailLabel[]>(`/labels?account_id=${accountIDFromKey(sel)}`).then((l) => setLabelsList(l ?? [])).catch(() => {});
  }

  // 当前账号 key,用于签名/模板请求体
  const accountKey = sel;

  function saveNote() {
    const v = noteDraft.trim();
    // 非空备注名与其它邮箱重复时拒绝保存并提示
    if (v && Object.entries(notes).some(([k, n]) => k !== sel && n && n.trim() === v)) {
      toast(t("mbox.note_dup"));
      return;
    }
    const next = { ...notes, [sel]: noteDraft };
    setNotes(next);
    savePrefs({ account_notes: JSON.stringify(next) });
  }

  function copyAddr() {
    const addr = selExt ? selExt.username : localEmail;
    navigator.clipboard?.writeText(addr).then(() => toast(t("mbox.copied"))).catch(() => {});
  }

  // 签名/模板分场景默认:PUT 选中项置 true(后端互斥清理同账号同场景其他默认)
  function setSigDefault(scene: "new" | "reply" | "forward", id: number) {
    const s = sigs.find((x) => x.id === id);
    if (!s) return;
    api.put(`/signatures/${id}`, {
      account_key: accountKey,
      name: s.name, html: s.html,
      is_default_new: scene === "new", is_default_reply: scene === "reply", is_default_forward: scene === "forward",
    }).then(() => api.get<SigItem[]>(`/signatures?account_id=${encodeURIComponent(sel)}`)).then((l) => setSigs(l ?? [])).catch(() => toast(t("settings.save_failed")));
  }
  function setTplDefault(scene: "new" | "reply" | "forward", id: number) {
    const x = tpls.find((v) => v.id === id);
    if (!x) return;
    api.put(`/templates/${id}`, {
      account_key: accountKey,
      name: x.name, subject: x.subject, body: x.body, html: x.html,
      default_new: scene === "new", default_reply: scene === "reply", default_forward: scene === "forward",
    }).then(() => api.get<MailTemplate[]>(`/templates?account_id=${encodeURIComponent(sel)}`)).then((l) => setTpls(l ?? [])).catch(() => toast(t("settings.save_failed")));
  }

  const totalMails = boxes.reduce((n, b) => n + (b.total ?? 0), 0);
  const tabs: { key: typeof tab; label: string }[] = [
    { key: "account", label: t("mbox.tab_account") },
    { key: "compose", label: t("mbox.tab_compose") },
    { key: "receive", label: t("mbox.tab_receive") },
    { key: "limits", label: t("mbox.tab_limits") },
    { key: "other", label: t("mbox.tab_other") },
  ];

  return (
    <>
    <div className="flex gap-4">
      {/* 左:账户列表 */}
      <div className="w-56 shrink-0 space-y-1">
        <button
          onClick={() => setSel("local")}
          className={cn(
            "block w-full truncate rounded-lg px-3 py-2 text-left text-xs cursor-pointer",
            sel === "local" ? "bg-ink-800 font-medium text-ink-100" : "text-ink-300 hover:bg-ink-850"
          )}
        >
          {notes.local || localEmail}
        </button>
        {exts.map((e) => (
          <button
            key={e.id}
            onClick={() => setSel(`ext:${e.id}`)}
            className={cn(
              "block w-full truncate rounded-lg px-3 py-2 text-left text-xs cursor-pointer",
              sel === `ext:${e.id}` ? "bg-ink-800 font-medium text-ink-100" : "text-ink-300 hover:bg-ink-850"
            )}
          >
            {externalDisplayName(e, notes[`ext:${e.id}`])}
          </button>
        ))}
      </div>

      {/* 右:四页签 */}
      <div className="min-w-0 flex-1">
        {/* 页签:扁平文字 + 底部指示线(对标网易邮箱大师) */}
        <div className="mb-5 flex gap-6 border-b border-ink-700">
          {tabs.map((x) => (
            <button
              key={x.key}
              onClick={() => setTab(x.key)}
              className={cn(
                "relative pb-2.5 px-0.5 text-sm cursor-pointer transition-colors",
                tab === x.key ? "text-ink-100 font-medium" : "text-ink-400 hover:text-ink-200"
              )}
            >
              {x.label}
              {tab === x.key && <span className="absolute bottom-0 inset-x-0 h-0.5 bg-accent-500 rounded-full" />}
            </button>
          ))}
        </div>

        {tab === "account" && (
          <Card className="divide-y divide-ink-700">
            {/* 邮箱地址 */}
            <div className="flex items-center justify-between py-3">
              <span className="text-sm text-ink-200">{t("mbox.address")}</span>
              <div className="flex items-center gap-2">
                <span className="text-sm text-ink-100">{selExt ? externalDisplayName(selExt, notes[sel]) : localEmail}</span>
                <Button variant="outline" size="sm" onClick={copyAddr}><Copy className="size-3" /> {t("mbox.copy")}</Button>
              </div>
            </div>
        
            {/* 邮箱容量 + 进度条 */}
            {!selExt && quota && quota.quota_bytes > 0 && (
              <div className="space-y-2 py-3">
                <div className="flex items-center justify-between">
                  <span className="text-sm text-ink-200">{t("mbox.capacity")}</span>
                  <div className="flex items-center gap-2">
                    <span className="text-sm text-ink-100">
                      {fmtB(quota.used_bytes)} / {fmtB(quota.quota_bytes)}
                    </span>
                    <Button variant="outline" size="sm" onClick={() => onNavigate?.("mailread")}>{t("mbox.clean")}</Button>
                  </div>
                </div>
                <QuotaBar used={quota.used_bytes} max={quota.quota_bytes} />
              </div>
            )}
        
            {/* 邮件封数 */}
            {!selExt && (
              <div className="flex items-center justify-between py-3">
                <span className="text-sm text-ink-200">{t("mbox.total_mails")}</span>
                <span className="text-sm text-ink-100">{totalMails} {t("mbox.mails_unit")}</span>
              </div>
            )}
        
            {/* 外部账号状态 */}
            {selExt && (
              <div className="py-3 text-[11px] text-ink-500">
                {selExt.last_fetch_at ? `${t("mbox.last_fetch")} ${selExt.last_fetch_at}` : t("mbox.never")}
                {selExt.last_error ? ` · ${selExt.last_error.slice(0, 60)}` : ""}
              </div>
            )}
        
            {/* 邮箱备注名 */}
            <div className="py-3">
              <div className="flex items-center justify-between">
                <span className="text-sm text-ink-200">{t("mbox.note")}</span>
                <div className="flex items-center gap-2">
                  <Input value={noteDraft} onChange={(e) => setNoteDraft(e.target.value)} placeholder={t("mbox.note_ph")} className="w-48 py-1 text-xs" />
                  <Button variant="outline" size="sm" onClick={saveNote}>{t("mbox.save_note")}</Button>
                </div>
              </div>
            </div>
        
            {/* 底部操作(仅外部账号) */}
            {selExt && (
              <div className="flex flex-wrap gap-2 py-3">
                <Button variant="outline" size="sm" onClick={() => {
                  api.post<{ fetched: number }>(`/external-accounts/${selExt.id}/fetch`, {})
                    .then((r) => toast(t("external.fetched").replace("{n}", String(r.fetched ?? 0))))
                    .catch((e) => toast(e instanceof Error ? e.message : t("external.fetch_failed")));
                }}>
                  <RefreshCw className="size-3" /> {t("mbox.reverify")}
                </Button>
                <Button variant="outline" size="sm" onClick={() => {
                  api.patch(`/external-accounts/${selExt.id}`, { enabled: !selExt.enabled })
                    .then(() => api.get<ExtAcct[]>("/external-accounts")).then((l) => setExts(l ?? []))
                    .catch(() => toast(t("settings.save_failed")));
                }}>
                  <Power className="size-3" /> {selExt.enabled ? t("mbox.disable") : t("mbox.enable")}
                </Button>
                <Button variant="danger" size="sm" onClick={() => {
                  setConfirmDelExt(selExt);
                }}>
                  <Trash2 className="size-3" /> {t("mbox.remove")}
                </Button>
              </div>
            )}
          </Card>
        )}

        {tab === "compose" && (
          <Card className="divide-y divide-ink-700">
            {/* 发件人姓名 */}
            <div className="flex items-center justify-between py-3">
              <span className="text-sm text-ink-200">{t("mbox.sender_identity")}</span>
              <div className="flex items-center gap-2">
                <span className="text-sm text-ink-100">{user?.display_name || localEmail}</span>
                <Button variant="outline" size="sm" onClick={() => onNavigate?.("profile")}>{t("mbox.set")}</Button>
              </div>
            </div>
        
            {/* 延迟发送 */}
            <div className="flex items-center justify-between py-3">
              <span className="flex items-center gap-1.5 text-sm text-ink-200">
                {t("mbox.delay_send")}
                <Hint text={t("mbox.delay_send_hint")} />
              </span>
              <div className="flex items-center gap-2">
                {delaySend > 0 && (
                  <Select value={String(delaySend)} onChange={(e) => { const v = Number(e.target.value); setDelaySend(v); savePrefs({ delay_send_minutes: v }); }} className="w-24 py-1 text-xs">
                    <option value="10">10 {t("mailread.minutes")}</option>
                    <option value="30">30 {t("mailread.minutes")}</option>
                    <option value="60">60 {t("mailread.minutes")}</option>
                  </Select>
                )}
                <Switch checked={delaySend > 0} onChange={(v) => { const minutes = v ? 10 : 0; setDelaySend(minutes); savePrefs({ delay_send_minutes: minutes }); }} />
              </div>
            </div>
        
            {/* 签名 */}
            <div className="py-3 space-y-3">
              <div className="flex items-center justify-between">
                <span className="text-sm text-ink-200">{t("mbox.signature")}</span>
                <Button variant="outline" size="sm" onClick={() => onNavigate?.("signature")}>
                  <PenLine className="size-3" /> {t("mbox.set_signature")}
                </Button>
              </div>
              {([["new", "mbox.sig_default_new", "is_default_new"], ["reply", "mbox.sig_default_reply", "is_default_reply"], ["forward", "mbox.sig_default_forward", "is_default_forward"]] as const).map(([scene, label, field]) => (
                <div key={scene} className="flex items-center justify-between">
                  <span className="pl-2 text-xs text-ink-300">{t(label)}</span>
                  <Select
                    value={String(sigs.find((s) => s[field])?.id ?? 0)}
                    onChange={(e) => { const v = Number(e.target.value); if (v > 0) setSigDefault(scene, v); }}
                    className="w-44 py-1 text-xs"
                  >
                    <option value="0">{t("mbox.sig_none")}</option>
                    {sigs.map((s) => <option key={s.id} value={s.id}>{s.name}</option>)}
                  </Select>
                </div>
              ))}
              {!sigs.find((s) => s.is_default_new || s.is_default_reply || s.is_default_forward) && (
                <p className="pl-2 text-xs text-ink-500">{t("mbox.sig_empty")}</p>
              )}
            </div>
        
            {/* 邮件模板 */}
            <div className="py-3 space-y-3">
              <div className="flex items-center justify-between">
                <span className="text-sm text-ink-200">{t("mbox.mail_template")}</span>
                <Button variant="outline" size="sm" onClick={() => setTplMgrOpen(true)}>
                  <Settings2 className="size-3" /> {t("mbox.tpl_manage")}
                </Button>
              </div>
              {([["new", "mbox.tpl_default_new", "default_new"], ["reply", "mbox.tpl_default_reply", "default_reply"], ["forward", "mbox.tpl_default_forward", "default_forward"]] as const).map(([scene, label, field]) => (
                <div key={scene} className="flex items-center justify-between">
                  <span className="pl-2 text-xs text-ink-300">{t(label)}</span>
                  <Select
                    value={String(tpls.find((x) => x[field])?.id ?? 0)}
                    onChange={(e) => { const v = Number(e.target.value); if (v > 0) setTplDefault(scene, v); }}
                    className="w-44 py-1 text-xs"
                  >
                    <option value="0">{t("mbox.sig_none")}</option>
                    {tpls.map((x) => <option key={x.id} value={x.id}>{x.name}</option>)}
                  </Select>
                </div>
              ))}
            </div>
          </Card>
        )}

        {tab === "receive" && (
          <Card className="divide-y divide-ink-700">
            {/* 来信分类 */}
            <div className="flex items-center justify-between py-3">
              <span className="flex items-center gap-1.5 text-sm text-ink-200">
                {t("mbox.incoming")}
                <Hint text={t("mbox.incoming_hint")} />
              </span>
              <Button variant="outline" size="sm" onClick={() => setRulesOpen(true)}>{t("mbox.set")}</Button>
            </div>

            {/* 标签 */}
            <div className="flex items-center justify-between py-3">
              <span className="text-sm text-ink-200">{t("mbox.labels_manage")}</span>
              <Button variant="outline" size="sm" onClick={() => setTagMgrOpen(true)}>{t("mbox.set")}</Button>
            </div>

            {/* 黑名单 */}
            <div className="py-3">
              <div className="flex items-center justify-between">
                <span className="flex items-center gap-1.5 text-sm text-ink-200">
                  {t("mbox.blacklist")}
                  <Hint text={t("mbox.blacklist_hint")} />
                </span>
                {bwEdit !== "black" ? (
                  <Button variant="outline" size="sm" onClick={() => setBwEdit("black")}>{t("mbox.set")}</Button>
                ) : (
                  <div className="flex items-center gap-2">
                    <Input value={blacklist} onChange={(e) => setBlacklist(e.target.value)} placeholder={t("mbox.blacklist_ph")} className="w-64 py-1 text-xs" />
                    <Button variant="outline" size="sm" onClick={() => {
                      const arr = blacklist.split(/[,;]/).map((s) => s.trim()).filter(Boolean);
                      savePrefs({ blacklist: JSON.stringify(arr) });
                      setBwEdit(null);
                    }}>{t("mbox.save_note")}</Button>
                    <button onClick={() => setBwEdit(null)} className="p-1 text-ink-400 hover:text-ink-100 cursor-pointer"><X className="size-3.5" /></button>
                  </div>
                )}
              </div>
            </div>

            {/* 白名单 */}
            <div className="py-3">
              <div className="flex items-center justify-between">
                <span className="flex items-center gap-1.5 text-sm text-ink-200">
                  {t("mbox.whitelist")}
                  <Hint text={t("mbox.whitelist_hint")} />
                </span>
                {bwEdit !== "white" ? (
                  <Button variant="outline" size="sm" onClick={() => setBwEdit("white")}>{t("mbox.set")}</Button>
                ) : (
                  <div className="flex items-center gap-2">
                    <Input value={whitelist} onChange={(e) => setWhitelist(e.target.value)} placeholder={t("mbox.whitelist_ph")} className="w-64 py-1 text-xs" />
                    <Button variant="outline" size="sm" onClick={() => {
                      const arr = whitelist.split(/[,;]/).map((s) => s.trim()).filter(Boolean);
                      savePrefs({ whitelist: JSON.stringify(arr) });
                      setBwEdit(null);
                    }}>{t("mbox.save_note")}</Button>
                    <button onClick={() => setBwEdit(null)} className="p-1 text-ink-400 hover:text-ink-100 cursor-pointer"><X className="size-3.5" /></button>
                  </div>
                )}
              </div>
            </div>

            {/* 自动回复 */}
            <div className="flex items-center justify-between py-3">
              <span className="text-sm text-ink-200">{t("mbox.auto_reply")}</span>
              <div className="flex items-center gap-2">
                <span className="text-xs text-ink-500">{autoReply.enabled ? t("mbox.enabled") : t("mbox.not_enabled")}</span>
                <Button variant="outline" size="sm" onClick={() => onNavigate?.("automation")}>{t("mbox.view_detail")}</Button>
              </div>
            </div>

            {/* 自动转发 */}
            <div className="flex items-center justify-between py-3">
              <span className="text-sm text-ink-200">{t("mbox.auto_forward")}</span>
              <div className="flex items-center gap-2">
                <span className="text-xs text-ink-500">{forward.enabled ? t("mbox.enabled") : t("mbox.not_enabled")}</span>
                <Button variant="outline" size="sm" onClick={() => onNavigate?.("automation")}>{t("mbox.view_detail")}</Button>
              </div>
            </div>
          </Card>
        )}

        {tab === "limits" && accountLimits && (
          <div className="space-y-4">
            {/* 容量与存储 */}
            <Card className="space-y-3">
              <div className="text-xs font-semibold text-ink-200">{t("limits.card_storage")}</div>
              <LimitRow label={t("limits.mail_count")} used={accountLimits.mail_count} max={accountLimits.max_mails} />
              <LimitRow label={t("limits.cloud_quota_bytes")} used={quota?.used_bytes ?? 0} max={accountLimits.cloud_quota_bytes} bytes />
              <LimitRow label={t("limits.cloud_max_file_bytes")} max={accountLimits.cloud_max_file_bytes} bytes />
              <LimitRow label={t("limits.cloud_retain_days")} max={accountLimits.cloud_retain_days} suffix={t("limits.unit_days")} />
              <LimitRow label={t("limits.cloud_ttl_days")} max={accountLimits.cloud_ttl_days} suffix={t("limits.unit_days")} />
            </Card>
            {/* 邮件能力 */}
            <Card className="space-y-3">
              <div className="text-xs font-semibold text-ink-200">{t("limits.card_mail")}</div>
              <LimitRow label={t("limits.max_group_recipients")} max={accountLimits.max_group_recipients} />
              <LimitRow label={t("limits.max_filter_rules")} used={accountLimits.filter_count} max={accountLimits.max_filter_rules} />
              <LimitRow label={t("limits.max_aggregate_rules")} used={accountLimits.aggregate_rule_count} max={accountLimits.max_aggregate_rules} />
              <LimitRow label={t("limits.max_contact_groups")} used={accountLimits.contact_group_count} max={accountLimits.max_contact_groups} />
              <LimitRow label={t("limits.max_mail_templates")} used={accountLimits.template_count} max={accountLimits.max_mail_templates} />
              <LimitRow label={t("limits.max_notes")} used={accountLimits.note_count} max={accountLimits.max_notes} />
            </Card>
            {/* 安全与恢复 */}
            <Card className="space-y-3">
              <div className="text-xs font-semibold text-ink-200">{t("limits.card_security")}</div>
              <LimitRow label={t("limits.max_devices")} used={accountLimits.device_count} max={accountLimits.max_devices} />
              <LimitRow label={t("limits.max_external_accounts")} used={accountLimits.external_account_count} max={accountLimits.max_external_accounts} />
              <LimitRow label={t("limits.mail_recovery_days")} max={accountLimits.mail_recovery_days} suffix={t("limits.unit_days")} />
              <LimitRow label={t("limits.trash_retention_days")} max={accountLimits.trash_retention_days} suffix={t("limits.unit_days")} />
            </Card>
          </div>
        )}

        {tab === "other" && (
          <Card className="divide-y divide-ink-700">
            <div className="flex items-center justify-between py-3">
              <div>
                <div className="text-sm text-ink-200">{t("mbox.calendar_svc")}</div>
                <div className="mt-0.5 text-[11px] text-ink-500">{t("mbox.calendar_svc_hint")}</div>
              </div>
              <Switch checked={calOn} onChange={(v) => {
                setCalOn(v);
                api.get<Record<string, unknown>>("/prefs").then((c) => {
                  let cal: Record<string, boolean> = {};
                  try { cal = c.account_calendar ? JSON.parse(String(c.account_calendar)) : {}; } catch { /* 忽略 */ }
                  cal[sel] = v;
                  return api.put("/prefs", { ...c, account_calendar: JSON.stringify(cal) });
                }).then(() => toast(t("settings.saved"))).catch(() => toast(t("settings.save_failed")));
              }} />
            </div>
          </Card>
        )}
      </div>
    </div>

    {/* 标签管理弹窗:与侧栏入口共用同一实现 */}
    {tagMgrOpen && (
      <TagManager onChanged={reloadLabels} onClose={() => setTagMgrOpen(false)} extAccounts={exts} />
    )}

    {/* 来信自动分类规则弹窗 */}
    {rulesOpen && (
      <IncomingRulesModal onClose={() => setRulesOpen(false)} labels={labelsList} accountKey={sel} />
    )}

    {/* 模板管理弹窗:复用写信组件 */}
    {tplMgrOpen && (
      <TemplateManagerDialog
        templates={tpls}
        accountKey={sel}
        onClose={() => setTplMgrOpen(false)}
        onSaved={(list) => setTpls(list)}
      />
    )}

    {/* 移除外部账号二次确认 */}
    {confirmDelExt && (
      <ConfirmModal
        title={t("common.delete")}
        message={t("external.delete_confirm")}
        confirmLabel={t("common.confirm")}
        cancelLabel={t("common.cancel")}
        onConfirm={() => {
          const ext = confirmDelExt;
          setConfirmDelExt(null);
          api.del(`/external-accounts/${ext.id}`).then(() => { setSel("local"); return api.get<ExtAcct[]>("/external-accounts"); })
            .then((l) => setExts(l ?? [])).catch(() => toast(t("settings.save_failed")));
        }}
        onClose={() => setConfirmDelExt(null)}
      />
    )}
    </>
  );
}
