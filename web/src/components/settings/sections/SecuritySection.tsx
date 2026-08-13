import { useEffect, useState } from "react";
import { ShieldCheck, History, AlertTriangle, KeyRound, MonitorSmartphone, Monitor, Smartphone, Tablet, LogOut, Globe, Lock, Trash2, Shield } from "lucide-react";
import { api } from "@/api/client";
import type { MailLockRule } from "@/api/client";
import { useQueryClient } from "@tanstack/react-query";
import { Button, Card, Input, Select, Switch, Spinner, Hint, Textarea, Badge, toast } from "@/components/ui";
import { useI18n } from "@/i18n";

// UserPrefs 与后端 /prefs 结构一致(通知开关持久化到服务端)
interface Prefs {
  auto_reply_enabled: boolean;
  auto_reply_subject: string;
  auto_reply_body: string;
  forward_enabled: boolean;
  forward_address: string;
  archive_enabled: boolean;
  archive_days: number;
  notify_enabled: boolean;
  notify_sound: boolean;
}

// ---- 安全:2FA + 桌面通知 + 登录记录 ----
export default function SecurityPage() {
  const { t, lang } = useI18n();
  const locale = lang === "zh" ? "zh-CN" : "en-US";
  const qc = useQueryClient();
  const [enabled, setEnabled] = useState<boolean | null>(null);
  const [secret, setSecret] = useState("");
  const [qr, setQr] = useState(""); // 2FA 绑定二维码 data URL(服务端本地生成)
  const [code, setCode] = useState("");
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const [audit, setAudit] = useState<{ id: number; ip: string; user_agent: string; success: boolean; failure_reason: string; created_at: string }[]>([]);
  // 通知偏好(服务端持久化,多端同步)
  const [notifyOn, setNotifyOn] = useState(false);
  const [notifySound, setNotifySound] = useState(false);
  // 自助改密
  const [oldPass, setOldPass] = useState("");
  const [newPass, setNewPass] = useState("");
  const [passErr, setPassErr] = useState("");
  const [passBusy, setPassBusy] = useState(false);
  // 2FA 恢复码(存哈希,明文仅展示一次)
  const [recoveryLeft, setRecoveryLeft] = useState(0);
  const [recoveryCodes, setRecoveryCodes] = useState<string[] | null>(null);
  // 已登录设备(会话管理/远程登出)
  const [sessions, setSessions] = useState<{
    id: number; ip: string; user_agent: string; device_name: string;
    client_type: string; client_name: string; os_name: string; location: string;
    created_at: string; last_seen_at: string; is_current?: boolean;
  }[]>([]);
  // 邮件安全开关(读信详情/自动加载,偏好持久化)
  const [secPrefs, setSecPrefs] = useState({
    read_show_sender_detail: true,
    read_show_forward_detail: false,
    auto_load_attachments: true,
    load_remote_images: false,
  });
  type SecKey = keyof typeof secPrefs;
  // 应用安全锁
  const [lockOn, setLockOn] = useState<boolean | null>(null);
  const [lockPass, setLockPass] = useState("");
  const [lockPass2, setLockPass2] = useState("");
  // 应用安全锁弹窗:set=开启 / change=修改密码 / clear=关闭 / forgot=忘记密码(邮箱验证)
  const [lockDlg, setLockDlg] = useState<null | "set" | "change" | "clear" | "forgot">(null);
  const [lockOld, setLockOld] = useState("");        // 修改/关闭:当前锁密码
  const [lockEmail, setLockEmail] = useState("");    // 忘记密码:邮箱(预填当前账号)
  const [lockAcctPass, setLockAcctPass] = useState(""); // 忘记密码:账户密码
  const [lockBusy, setLockBusy] = useState(false);
  const [lockErr, setLockErr] = useState("");
  // 安全管家:地理围栏 / MFA 策略 / 敏感邮件加锁规则
  const [geoFence, setGeoFence] = useState("");
  const [mfaPolicy, setMfaPolicy] = useState("off");
  const [mfaTrustDays, setMfaTrustDays] = useState(30);
  const [lockRules, setLockRules] = useState<MailLockRule[]>([]);
  const [newRuleType, setNewRuleType] = useState("sender");
  const [newRuleValue, setNewRuleValue] = useState("");

  function toggleSec(key: SecKey) {
    const next = !secPrefs[key];
    setSecPrefs({ ...secPrefs, [key]: next });
    // 反转存储项:hide_sender_detail / no_auto_load_attach
    const payloadKey =
      key === "read_show_sender_detail" ? "hide_sender_detail" : key === "auto_load_attachments" ? "no_auto_load_attach" : key;
    const payloadVal = key === "read_show_sender_detail" || key === "auto_load_attachments" ? !next : next;
    api
      .get<Record<string, unknown>>("/prefs")
      .then((c) => api.put("/prefs", { ...c, [payloadKey]: payloadVal }))
      .then(() => toast(t("settings.saved")))
      .catch(() => {
        // 失败回滚,保持 UI 与后端一致
        setSecPrefs((prev) => ({ ...prev, [key]: !next }));
        toast(t("settings.save_failed"));
      });
  }

  // 生成 2FA 恢复码(替换旧码,明文仅展示一次)
  async function genRecovery() {
    try {
      const r = await api.post<{ codes: string[] }>("/2fa/recovery", {});
      setRecoveryCodes(r.codes ?? []);
      setRecoveryLeft(r.codes?.length ?? 0);
    } catch (e) {
      toast(e instanceof Error ? e.message : t("settings.save_failed"));
    }
  }

  // 撤销远程设备会话
  async function revokeSession(id: number) {
    try {
      await api.del(`/sessions/${id}`);
      setSessions((prev) => prev.filter((s) => s.id !== id));
      toast(t("security.session_revoked"));
    } catch (e) {
      toast(e instanceof Error ? e.message : t("settings.save_failed"));
    }
  }

  async function changePassword() {
    setPassErr("");
    setPassBusy(true);
    try {
      await api.post("/password/change", { old_password: oldPass, new_password: newPass });
      setOldPass(""); setNewPass("");
      toast(t("security.change_done"));
    } catch (e) {
      setPassErr(e instanceof Error ? e.message : t("settings.save_failed"));
    } finally {
      setPassBusy(false);
    }
  }

  function toggleNotify() {
    const next = !notifyOn;
    setNotifyOn(next);
    if (next && "Notification" in window && Notification.permission === "default") {
      Notification.requestPermission().catch(() => {});
    }
    savePrefs({ notify_enabled: next });
  }

  function toggleNotifySound() {
    const next = !notifySound;
    setNotifySound(next);
    savePrefs({ notify_sound: next });
  }

  // 通知开关经 /prefs 持久化(PUT 为全量覆盖,需先取现有值合并)
  function savePrefs(patch: Partial<Prefs>) {
    api.get<Prefs>("/prefs").then((p) =>
      api.put("/prefs", { ...p, ...patch })
    ).then(() => {
      qc.invalidateQueries({ queryKey: ["prefs"] });
      toast(t("settings.saved"));
    }).catch(() => toast(t("settings.save_failed")));
  }

  useEffect(() => {
    api.get<{ enabled: boolean }>("/2fa/status").then((r) => {
      setEnabled(r.enabled);
      setRecoveryLeft((r as { recovery_remaining?: number }).recovery_remaining ?? 0);
    }).catch(() => setEnabled(false));
    api.get<{ items: typeof audit }>("/audit?size=10").then((r) => setAudit(r.items)).catch(() => {});
    // 通知偏好从服务端读取
    api.get<Prefs>("/prefs").then((p) => {
      setNotifyOn(p.notify_enabled);
      setNotifySound(p.notify_sound);
    }).catch(() => {});
    // 已登录设备列表
    api.get<{ items: typeof sessions }>("/sessions").then((r) => setSessions(r.items ?? [])).catch(() => {});
    // 邮件安全开关(反转存储:hide_sender_detail / no_auto_load_attach)+ 安全管家字段
    api
      .get<{ hide_sender_detail?: boolean; read_show_forward_detail?: boolean; no_auto_load_attach?: boolean; load_remote_images?: boolean; login_geo_fence?: string; mfa_policy?: string; mfa_trust_days?: number }>("/prefs")
      .then((p) => {
        setSecPrefs({
          read_show_sender_detail: !p.hide_sender_detail,
          read_show_forward_detail: !!p.read_show_forward_detail,
          auto_load_attachments: !p.no_auto_load_attach,
          load_remote_images: !!p.load_remote_images,
        });
        // 安全管家:地理围栏 + MFA 策略
        if (p.login_geo_fence) {
          try {
            const cidrs = JSON.parse(p.login_geo_fence) as string[];
            setGeoFence(cidrs.join("\n"));
          } catch { /* ignore */ }
        }
        if (p.mfa_policy) setMfaPolicy(p.mfa_policy);
        if (p.mfa_trust_days) setMfaTrustDays(p.mfa_trust_days);
      })
      .catch(() => {});
    // 安全管家:敏感邮件加锁规则
    api.get<{ items: MailLockRule[] }>("/mail-lock-rules").then((r) => setLockRules(r.items ?? [])).catch(() => {});
    // 安全锁状态
    api.get<{ enabled: boolean }>("/lock/status").then((r) => setLockOn(r.enabled)).catch(() => setLockOn(false));
  }, []);

  // 打开应用安全锁弹窗(切换开关时触发;忘记密码时预填当前邮箱)
  function openLockDlg(kind: "set" | "change" | "clear" | "forgot") {
    setLockErr(""); setLockOld(""); setLockAcctPass(""); setLockPass(""); setLockPass2("");
    if (kind === "forgot") {
      api.get<{ email?: string }>("/me").then((m) => setLockEmail(m.email ?? "")).catch(() => {});
    }
    setLockDlg(kind);
  }

  // 提交应用安全锁弹窗(开启/修改/关闭/忘记密码重置)
  async function submitLockDlg() {
    setLockErr(""); setLockBusy(true);
    try {
      if (lockDlg === "set") {
        if (lockPass.length < 6) throw new Error(t("lock.too_short"));
        if (lockPass !== lockPass2) throw new Error(t("lock.mismatch"));
        await api.post("/lock/set", { password: lockPass });
        setLockOn(true);
        toast(t("settings.saved"));
      } else if (lockDlg === "change") {
        if (lockPass.length < 6) throw new Error(t("lock.too_short"));
        if (lockPass !== lockPass2) throw new Error(t("lock.mismatch"));
        await api.post("/lock/change", { old_password: lockOld, new_password: lockPass });
        toast(t("settings.saved"));
      } else if (lockDlg === "clear") {
        await api.post("/lock/clear", { password: lockOld });
        setLockOn(false);
        toast(t("settings.saved"));
      } else if (lockDlg === "forgot") {
        if (lockPass.length < 6) throw new Error(t("lock.too_short"));
        if (lockPass !== lockPass2) throw new Error(t("lock.mismatch"));
        await api.post("/lock/reset", { email: lockEmail, password: lockAcctPass, new_password: lockPass });
        setLockOn(true);
        toast(t("lock.reset_done"));
      }
      setLockDlg(null);
    } catch (e) {
      setLockErr(e instanceof Error ? e.message : t("settings.save_failed"));
    } finally {
      setLockBusy(false);
    }
  }

  // 安全管家:保存地理围栏(textarea 每行一个 CIDR → JSON 数组)
  function saveGeoFence() {
    const cidrs = geoFence.split("\n").map((s) => s.trim()).filter(Boolean);
    const fenceJSON = JSON.stringify(cidrs);
    api.get<Record<string, unknown>>("/prefs")
      .then((c) => api.put("/prefs", { ...c, login_geo_fence: fenceJSON }))
      .then(() => toast(t("guard.geo_fence_saved")))
      .catch(() => toast(t("settings.save_failed")));
  }

  // 安全管家:保存 MFA 策略
  function saveMfaPolicy(policy: string) {
    const prev = mfaPolicy;
    setMfaPolicy(policy);
    api.get<Record<string, unknown>>("/prefs")
      .then((c) => api.put("/prefs", { ...c, mfa_policy: policy, mfa_trust_days: mfaTrustDays }))
      .then(() => toast(t("settings.saved")))
      .catch(() => {
        setMfaPolicy(prev); // 失败回滚
        toast(t("settings.save_failed"));
      });
  }

  // 安全管家:保存信任天数
  function saveMfaTrustDays(days: number) {
    const prev = mfaTrustDays;
    setMfaTrustDays(days);
    api.get<Record<string, unknown>>("/prefs")
      .then((c) => api.put("/prefs", { ...c, mfa_policy: mfaPolicy, mfa_trust_days: days }))
      .then(() => toast(t("settings.saved")))
      .catch(() => {
        setMfaTrustDays(prev); // 失败回滚
        toast(t("settings.save_failed"));
      });
  }

  // 安全管家:添加加锁规则
  function addLockRule() {
    if (!newRuleValue.trim()) return;
    api.post<MailLockRule>("/mail-lock-rules", { match_type: newRuleType, match_value: newRuleValue.trim() })
      .then((r) => { setLockRules([r, ...lockRules]); setNewRuleValue(""); toast(t("guard.lock_rules_created")); })
      .catch((e) => toast(e instanceof Error ? e.message : t("settings.save_failed")));
  }

  // 安全管家:删除加锁规则
  function deleteLockRule(id: number) {
    api.del(`/mail-lock-rules/${id}`)
      .then(() => { setLockRules(lockRules.filter((r) => r.id !== id)); toast(t("guard.lock_rules_deleted")); })
      .catch(() => toast(t("settings.save_failed")));
  }

  async function setup() {
    setError(""); setBusy(true);
    try {
      const r = await api.post<{ secret: string; uri: string; qr: string }>("/2fa/setup", {});
      setSecret(r.secret); setQr(r.qr || "");
    } catch (e) { setError(e instanceof Error ? e.message : "error"); } finally { setBusy(false); }
  }
  async function enable() {
    setError(""); setBusy(true);
    try {
      await api.post("/2fa/enable", { code });
      setEnabled(true); setSecret(""); setQr(""); setCode("");
    } catch (e) { setError(e instanceof Error ? e.message : "error"); } finally { setBusy(false); }
  }
  async function disable() {
    setError(""); setBusy(true);
    try {
      await api.post("/2fa/disable", { code });
      setEnabled(false); setCode("");
    } catch (e) { setError(e instanceof Error ? e.message : "error"); } finally { setBusy(false); }
  }

  return (
    <>
      <div className="space-y-4">
        <Card>
        <div className="text-sm font-semibold text-ink-100">{t("security.title")}</div>
        {enabled === null ? (
          <div className="flex justify-center py-6"><Spinner /></div>
        ) : enabled ? (
          <div className="mt-3 space-y-3">
            <p className="text-[13px] text-ink-300">{t("security.enabled_hint")}</p>
            <Input inputMode="numeric" maxLength={6} placeholder="000000" value={code} onChange={(e) => setCode(e.target.value.replace(/\D/g, ""))} className="max-w-40" />
            {error && <div className="rounded-lg border border-danger/20 bg-danger/10 px-3 py-2 text-xs text-danger">{error}</div>}
            <Button variant="danger" size="sm" disabled={busy || code.length !== 6} onClick={disable}>{t("security.disable")}</Button>
          </div>
        ) : secret === "" ? (
          <div className="mt-3 space-y-3">
            <p className="text-[13px] text-ink-300">{t("security.intro")}</p>
            {error && <div className="rounded-lg border border-danger/20 bg-danger/10 px-3 py-2 text-xs text-danger">{error}</div>}
            <Button size="sm" disabled={busy} onClick={setup}>{busy ? "…" : t("security.start_bind")}</Button>
          </div>
        ) : (
          <div className="mt-3 space-y-3">
            <p className="text-[13px] text-ink-300">{t("security.scan_hint")}</p>
            {/* 二维码(服务端本地生成,otpauth URI 不外发):白色底才能扫出 */}
            <div className="inline-block rounded-xl border border-ink-700 bg-white p-2.5">
              {qr ? (
                <img src={qr} alt="QR" className="size-48" />
              ) : (
                <div className="flex size-48 items-center justify-center text-[11px] text-ink-400">…</div>
              )}
            </div>
            <p className="text-xs text-ink-500">{t("security.manual_hint")}</p>
            <div className="rounded-lg border border-ink-700 bg-ink-850 p-3">
              <div className="text-[10px] text-ink-400">{t("security.secret")}</div>
              <div className="mt-0.5 break-all font-mono text-sm text-ink-100">{secret}</div>
            </div>
            <Input inputMode="numeric" maxLength={6} placeholder="000000" value={code} onChange={(e) => setCode(e.target.value.replace(/\D/g, ""))} className="max-w-40" />
            {error && <div className="rounded-lg border border-danger/20 bg-danger/10 px-3 py-2 text-xs text-danger">{error}</div>}
            <Button size="sm" disabled={busy || code.length !== 6} onClick={enable}>{t("security.verify_enable")}</Button>
          </div>
        )}
      </Card>

      <Card>
        <div className="flex items-center gap-1.5 text-sm font-semibold text-ink-100">
          <KeyRound className="size-4" /> {t("security.change_pass")}
        </div>
        <div className="mt-3 flex flex-wrap items-center gap-2">
          <Input type="password" placeholder={t("security.old_pass")} value={oldPass} onChange={(e) => setOldPass(e.target.value)} className="max-w-48" />
          <Input type="password" placeholder={t("security.new_pass")} value={newPass} onChange={(e) => setNewPass(e.target.value)} className="max-w-56" />
          <Button size="sm" disabled={passBusy || !oldPass || newPass.length < 8} onClick={changePassword}>
            {passBusy ? <Spinner className="size-3.5 border-ink-600 border-t-accent-500" /> : t("security.change")}
          </Button>
        </div>
        {passErr && <div className="mt-2 rounded-lg border border-danger/20 bg-danger/10 px-3 py-2 text-xs text-danger">{passErr}</div>}
      </Card>

      <Card>
        <div className="flex items-center justify-between">
          <div>
            <div className="text-sm font-semibold text-ink-100">{t("security.notify")}</div>
            <div className="mt-0.5 text-[11px] text-ink-500">{t("security.notify_hint")}</div>
          </div>
          <Switch checked={notifyOn} onChange={toggleNotify} />
        </div>
        <div className="mt-3 flex items-center justify-between border-t border-ink-700 pt-3">
          <div>
            <div className="text-sm font-semibold text-ink-100">{t("security.notify_sound")}</div>
            <div className="mt-0.5 text-[11px] text-ink-500">{t("security.notify_sound_hint")}</div>
          </div>
          <Switch checked={notifySound} onChange={toggleNotifySound} />
        </div>
      </Card>

      {/* 邮件安全:读信详情/自动加载开关(对标网易「邮件安全」) */}
      <Card>
        <div className="flex items-center gap-1.5 text-sm font-semibold text-ink-100">
          <ShieldCheck className="size-4" /> {t("security.mail_sec")}
        </div>
        <div className="mt-3 space-y-3">
          <div className="flex items-center justify-between">
            <div className="flex items-center gap-1.5">
              <span className="text-xs text-ink-200">{t("security.read_sender_detail")}</span>
              <Hint text={t("security.read_sender_detail_hint")} />
            </div>
            <Switch checked={secPrefs.read_show_sender_detail} onChange={() => toggleSec("read_show_sender_detail")} />
          </div>
          <div className="flex items-center justify-between border-t border-ink-700 pt-3">
            <div className="flex items-center gap-1.5">
              <span className="text-xs text-ink-200">{t("security.read_forward_detail")}</span>
              <Hint text={t("security.read_forward_detail_hint")} />
            </div>
            <Switch checked={secPrefs.read_show_forward_detail} onChange={() => toggleSec("read_show_forward_detail")} />
          </div>
          <div className="flex items-center justify-between border-t border-ink-700 pt-3">
            <div className="flex items-center gap-1.5">
              <span className="text-xs text-ink-200">{t("security.auto_load_attach")}</span>
              <Hint text={t("security.auto_load_attach_hint")} />
            </div>
            <Switch checked={secPrefs.auto_load_attachments} onChange={() => toggleSec("auto_load_attachments")} />
          </div>
          <div className="flex items-center justify-between border-t border-ink-700 pt-3">
            <div className="flex items-center gap-1.5">
              <span className="text-xs text-ink-200">{t("security.auto_load_images")}</span>
              <Hint text={t("security.auto_load_images_hint")} />
            </div>
            <Switch checked={secPrefs.load_remote_images} onChange={() => toggleSec("load_remote_images")} />
          </div>
        </div>
      </Card>

      {/* 应用安全锁:公共环境加固(对标网易「应用安全锁」) */}
      <Card>
        <div className="flex items-center justify-between">
          <div className="flex items-center gap-1.5">
            <span className="text-sm font-semibold text-ink-100">{t("lock.title")}</span>
            <Hint text={t("lock.hint")} />
          </div>
          <Switch checked={lockOn === true} onChange={() => openLockDlg(lockOn ? "clear" : "set")} />
        </div>
        {lockOn === true ? (
          <div className="mt-2 flex flex-wrap items-center justify-between gap-2">
            <p className="text-[11px] text-ink-500">{t("lock.enabled_hint")}</p>
            <Button variant="outline" size="sm" onClick={() => openLockDlg("change")}>
              {t("lock.change")}
            </Button>
          </div>
        ) : (
          <p className="mt-2 text-[11px] text-ink-500">{t("lock.disabled_hint")}</p>
        )}
      </Card>

      {/* 2FA 恢复码:启用 2FA 后可生成,明文仅展示一次 */}
      <Card>
        <div className="flex items-center gap-1.5 text-sm font-semibold text-ink-100">
          <KeyRound className="size-4" /> {t("security.recovery")}
        </div>
        <p className="mt-1 text-[11px] text-ink-500">
          {t("security.recovery_hint")} {t("security.recovery_left").replace("{n}", String(recoveryLeft))}
        </p>
        <div className="mt-3 flex items-center gap-2">
          <Button size="sm" variant="outline" onClick={genRecovery} disabled={!enabled}>
            <KeyRound className="size-3.5" /> {t("security.recovery_gen")}
          </Button>
        </div>
        {recoveryCodes && (
          <div className="mt-3 rounded-lg border border-accent-500/30 bg-accent-500/10 p-3">
            <div className="mb-1.5 text-[10px] text-ink-400">{t("security.recovery_once")}</div>
            <div className="grid grid-cols-2 gap-1 font-mono text-xs text-ink-100">
              {recoveryCodes.map((c) => (
                <span key={c}>{c}</span>
              ))}
            </div>
            <Button size="sm" className="mt-2" onClick={() => setRecoveryCodes(null)}>{t("common.close")}</Button>
          </div>
        )}
      </Card>

      {/* 已登录设备(会话管理,参考 Gmail 安全中心) */}
      <Card>
        <div className="flex items-center gap-1.5 text-sm font-semibold text-ink-100">
          <MonitorSmartphone className="size-4" /> {t("security.sessions")}
        </div>
        {sessions.length === 0 ? (
          <p className="mt-2 text-xs text-ink-500">{t("security.no_sessions")}</p>
        ) : (
          <div className="mt-3 space-y-1.5">
            {sessions.map((s) => {
              const DeviceIcon = s.client_type === "mobile" ? Smartphone
                : s.client_type === "tablet" ? Tablet
                : s.client_type === "desktop" ? Monitor
                : Globe;
              return (
                <div key={s.id} className="flex items-start gap-2 rounded-lg border border-ink-700 bg-ink-850 px-2.5 py-2 text-xs">
                  <DeviceIcon className="mt-0.5 size-3.5 shrink-0 text-ink-300" />
                  <div className="min-w-0 flex-1">
                    <div className="truncate text-ink-200">
                      {s.device_name || s.client_name || s.user_agent?.slice(0, 60) || s.ip || "-"}
                      {s.is_current && <span className="ml-1.5 text-accent-400">{t("security.session_current")}</span>}
                    </div>
                    <div className="text-[10px] text-ink-500">
                      {s.location || t("session.location_unknown")} · {s.ip || "-"} · {new Date(s.created_at).toLocaleString(locale, { hour12: false })}
                    </div>
                  </div>
                  {!s.is_current && (
                    <button
                      onClick={() => void revokeSession(s.id)}
                      title={t("security.session_revoke")}
                      className="shrink-0 rounded p-1 text-ink-400 hover:text-danger cursor-pointer"
                    >
                      <LogOut className="size-3.5" />
                    </button>
                  )}
                </div>
              );
            })}
          </div>
        )}
      </Card>

      <Card>
        <div className="flex items-center gap-1.5 text-sm font-semibold text-ink-100">
          <History className="size-4" /> {t("security.audit")}
        </div>
        {audit.length === 0 ? (
          <p className="mt-2 text-xs text-ink-500">{t("security.no_records")}</p>
        ) : (
          <div className="mt-3 space-y-1.5">
            {audit.map((a) => (
              <div key={a.id} className="flex items-start gap-2 rounded-lg border border-ink-700 bg-ink-850 px-2.5 py-2 text-xs">
                {a.success
                  ? <ShieldCheck className="mt-0.5 size-3.5 shrink-0 text-ink-300" />
                  : <AlertTriangle className="mt-0.5 size-3.5 shrink-0 text-danger" />}
                <div className="min-w-0 flex-1">
                  <div className="text-ink-200">
                    {a.ip || "-"} <span className={a.success ? "text-ink-300" : "text-danger"}>{a.success ? t("security.ok") : t("security.fail")}</span>
                    {!a.success && a.failure_reason && <span className="text-ink-500"> · {a.failure_reason}</span>}
                  </div>
                  <div className="text-[10px] text-ink-500">
                    {new Date(a.created_at).toLocaleString(locale, { hour12: false })}
                    {a.user_agent ? ` · ${a.user_agent.slice(0, 60)}` : ""}
                  </div>
                </div>
              </div>
            ))}
          </div>
        )}
        {audit.some((a) => !a.success) && (
          <p className="mt-2 text-[11px] text-danger">{t("security.warn")}</p>
        )}
      </Card>

      {/* 安全管家:登录地理围栏 */}
      <Card>
        <div className="flex items-center gap-1.5 text-sm font-semibold text-ink-100">
          <Globe className="size-4" /> {t("guard.geo_fence")}
        </div>
        <p className="mt-1 text-[11px] text-ink-500">{t("guard.geo_fence_hint")}</p>
        <div className="mt-3 space-y-2">
          <Textarea
            value={geoFence}
            onChange={(e) => setGeoFence(e.target.value)}
            placeholder={t("guard.geo_fence_ph")}
            rows={4}
            className="font-mono text-xs"
          />
          <Button size="sm" onClick={saveGeoFence}>{t("common.save")}</Button>
        </div>
      </Card>

      {/* 安全管家:二次验证策略 */}
      <Card>
        <div className="flex items-center gap-1.5 text-sm font-semibold text-ink-100">
          <Shield className="size-4" /> {t("guard.mfa_policy")}
        </div>
        <p className="mt-1 text-[11px] text-ink-500">{t("guard.mfa_policy_hint")}</p>
        <div className="mt-3 space-y-3">
          <Select value={mfaPolicy} onChange={(e) => saveMfaPolicy(e.target.value)} className="max-w-64">
            <option value="off">{t("guard.mfa_off")}</option>
            <option value="always">{t("guard.mfa_always")}</option>
            <option value="new_device">{t("guard.mfa_new_device")}</option>
          </Select>
          {mfaPolicy === "new_device" && (
            <div className="flex items-center gap-2 border-t border-ink-700 pt-3">
              <span className="text-xs text-ink-200">{t("guard.mfa_trust_days")}</span>
              <Hint text={t("guard.mfa_trust_hint")} />
              <Input
                type="number"
                min={1}
                max={365}
                value={mfaTrustDays}
                onChange={(e) => saveMfaTrustDays(parseInt(e.target.value) || 30)}
                className="max-w-24"
              />
              <span className="text-[11px] text-ink-500">{t("common.days")}</span>
            </div>
          )}
        </div>
      </Card>

      {/* 安全管家:敏感邮件加锁规则 */}
      <Card>
        <div className="flex items-center gap-1.5 text-sm font-semibold text-ink-100">
          <Lock className="size-4" /> {t("guard.lock_rules")}
        </div>
        <p className="mt-1 text-[11px] text-ink-500">{t("guard.lock_rules_hint")}</p>
        <div className="mt-3 flex flex-wrap items-center gap-2">
          <Select value={newRuleType} onChange={(e) => setNewRuleType(e.target.value)} className="max-w-40">
            <option value="sender">{t("guard.lock_type_sender")}</option>
            <option value="subject">{t("guard.lock_type_subject")}</option>
            <option value="label">{t("guard.lock_type_label")}</option>
          </Select>
          <Input
            value={newRuleValue}
            onChange={(e) => setNewRuleValue(e.target.value)}
            placeholder={t("guard.lock_match_value")}
            className="max-w-56"
            onKeyDown={(e) => { if (e.key === "Enter") addLockRule(); }}
          />
          <Button size="sm" onClick={addLockRule} disabled={!newRuleValue.trim()}>{t("guard.lock_rules_add")}</Button>
        </div>
        {lockRules.length === 0 ? (
          <p className="mt-3 text-xs text-ink-500">{t("guard.lock_rules_empty")}</p>
        ) : (
          <div className="mt-3 space-y-1.5">
            {lockRules.map((r) => (
              <div key={r.id} className="flex items-center gap-2 rounded-lg border border-ink-700 bg-ink-850 px-2.5 py-2 text-xs">
                <Lock className="size-3.5 shrink-0 text-ink-300" />
                <span className="text-ink-400 min-w-16">
                  {r.match_type === "sender" ? t("guard.lock_type_sender") : r.match_type === "subject" ? t("guard.lock_type_subject") : t("guard.lock_type_label")}
                </span>
                <span className="flex-1 truncate text-ink-200">{r.match_value}</span>
                <button
                  onClick={() => deleteLockRule(r.id)}
                  title={t("common.delete")}
                  className="shrink-0 rounded p-1 text-ink-400 hover:text-danger cursor-pointer"
                >
                  <Trash2 className="size-3.5" />
                </button>
              </div>
            ))}
          </div>
        )}
      </Card>

      {/* 安全管家:安全浏览沙箱(强制开启,外链跳转确认页 + 附件沙箱 iframe) */}
      <Card>
        <div className="flex items-center gap-1.5 text-sm font-semibold text-ink-100">
          <ShieldCheck className="size-4" /> {t("guard.safe_browse")}
        </div>
        <p className="mt-1 text-[11px] text-ink-500">{t("guard.safe_browse_hint")}</p>
        <div className="mt-3 flex items-center gap-2">
          <Badge className="bg-accent-500/15 text-accent-400">{t("common.enabled")}</Badge>
          <span className="text-[11px] text-ink-500">{t("guard.safe_browse_always_on")}</span>
        </div>
      </Card>

      {/* 应用安全锁密码弹窗(开启/修改/关闭/忘记密码邮箱验证) */}
      </div>
      {lockDlg && (
        <div
          className="fixed inset-0 z-[90] flex items-center justify-center bg-black/60 p-6"
          onClick={() => !lockBusy && setLockDlg(null)}
        >
          <div
            className="w-full max-w-sm rounded-[10px] border border-ink-700 bg-ink-900 p-5"
            onClick={(e) => e.stopPropagation()}
          >
            <div className="text-sm font-semibold text-ink-100">
              {lockDlg === "set" ? t("lock.set_title") : lockDlg === "change" ? t("lock.change_title") : lockDlg === "clear" ? t("lock.clear_title") : t("lock.forgot_title")}
            </div>
            <div className="mt-3 space-y-2.5">
              {(lockDlg === "change" || lockDlg === "clear") && (
                <Input
                  type="password"
                  placeholder={t("lock.old_ph")}
                  value={lockOld}
                  onChange={(e) => setLockOld(e.target.value)}
                  autoFocus
                />
              )}
              {lockDlg === "forgot" && (
                <>
                  <Input type="email" placeholder={t("lock.email_ph")} value={lockEmail} onChange={(e) => setLockEmail(e.target.value)} autoFocus />
                  <Input type="password" placeholder={t("lock.acct_pass_ph")} value={lockAcctPass} onChange={(e) => setLockAcctPass(e.target.value)} />
                </>
              )}
              {lockDlg !== "clear" && (
                <>
                  <Input
                    type="password"
                    placeholder={lockDlg === "change" ? t("lock.new_ph") : t("lock.pass_ph")}
                    value={lockPass}
                    onChange={(e) => setLockPass(e.target.value)}
                  />
                  <Input type="password" placeholder={t("lock.pass2_ph")} value={lockPass2} onChange={(e) => setLockPass2(e.target.value)} />
                </>
              )}
              {lockDlg === "set" && <p className="text-[11px] leading-relaxed text-ink-500">{t("lock.idle_hint")}</p>}
              {lockDlg === "forgot" && <p className="text-[11px] leading-relaxed text-ink-500">{t("lock.forgot_hint")}</p>}
              {lockErr && <div className="rounded-lg border border-danger/20 bg-danger/10 px-3 py-2 text-xs text-danger">{lockErr}</div>}
            </div>
            <div className="mt-4 flex items-center gap-2">
              {lockDlg !== "set" ? (
                <button
                  type="button"
                  onClick={() => openLockDlg("forgot")}
                  className="text-[11px] text-accent-400 hover:underline cursor-pointer"
                >
                  {t("lock.forgot")}
                </button>
              ) : (
                <span />
              )}
              <div className="ml-auto flex gap-2">
                <Button variant="outline" size="sm" disabled={lockBusy} onClick={() => setLockDlg(null)}>
                  {t("common.cancel")}
                </Button>
                <Button size="sm" disabled={lockBusy} onClick={submitLockDlg}>
                  {lockBusy ? "…" : t("common.confirm")}
                </Button>
              </div>
            </div>
          </div>
        </div>
      )}
    </>
  );
}
