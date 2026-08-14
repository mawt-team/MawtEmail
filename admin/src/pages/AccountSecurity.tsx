import { useEffect, useState } from "react";
import { KeyRound, ShieldCheck } from "lucide-react";
import { api } from "@/api/client";
import { Button, Card, Input, PageHeader, Select, Spinner, toast } from "@/components/ui";
import { useI18n } from "@/i18n";

interface TwoFAStatus { enabled: boolean; recovery_remaining: number }
interface SecurityPrefs { mfa_policy?: "off" | "new_device" | "always"; mfa_trust_days?: number }

export default function AccountSecurity() {
  const { t } = useI18n();
  const [status, setStatus] = useState<TwoFAStatus | null>(null);
  const [secret, setSecret] = useState("");
  const [qr, setQr] = useState("");
  const [code, setCode] = useState("");
  const [policy, setPolicy] = useState<"off" | "new_device" | "always">("off");
  const [trustDays, setTrustDays] = useState(30);
  const [recoveryCodes, setRecoveryCodes] = useState<string[]>([]);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  useEffect(() => {
    Promise.all([api.get<TwoFAStatus>("/2fa/status"), api.get<SecurityPrefs>("/prefs")])
      .then(([nextStatus, prefs]) => {
        setStatus(nextStatus);
        setPolicy(prefs.mfa_policy || "off");
        setTrustDays(prefs.mfa_trust_days || 30);
      })
      .catch((e) => setError(e instanceof Error ? e.message : t("common.request_failed")));
  }, []);

  async function setup() {
    setBusy(true); setError("");
    try {
      const next = await api.post<{ secret: string; qr: string }>("/2fa/setup", {});
      setSecret(next.secret); setQr(next.qr || ""); setCode("");
    } catch (e) { setError(e instanceof Error ? e.message : t("common.request_failed")); }
    finally { setBusy(false); }
  }

  async function enable() {
    setBusy(true); setError("");
    try {
      await api.post("/2fa/enable", { code });
      setStatus({ enabled: true, recovery_remaining: 0 });
      if (policy === "off") setPolicy("always");
      setSecret(""); setQr(""); setCode("");
      toast(t("account_security.enabled"));
    } catch (e) { setError(e instanceof Error ? e.message : t("common.request_failed")); }
    finally { setBusy(false); }
  }

  async function disable() {
    setBusy(true); setError("");
    try {
      await api.post("/2fa/disable", { code });
      setStatus({ enabled: false, recovery_remaining: 0 });
      setCode(""); setRecoveryCodes([]);
      toast(t("account_security.disabled"));
    } catch (e) { setError(e instanceof Error ? e.message : t("common.request_failed")); }
    finally { setBusy(false); }
  }

  async function savePolicy() {
    setBusy(true); setError("");
    try {
      await api.put("/prefs", { mfa_policy: policy, mfa_trust_days: trustDays });
      toast(t("common.saved"));
    } catch (e) { setError(e instanceof Error ? e.message : t("common.save_failed")); }
    finally { setBusy(false); }
  }

  async function generateRecovery() {
    setBusy(true); setError("");
    try {
      const result = await api.post<{ codes: string[] }>("/2fa/recovery", { code });
      setRecoveryCodes(result.codes || []);
      setStatus((current) => current ? { ...current, recovery_remaining: result.codes?.length || 0 } : current);
      setCode("");
    } catch (e) { setError(e instanceof Error ? e.message : t("common.request_failed")); }
    finally { setBusy(false); }
  }

  return (
    <div className="space-y-6">
      <PageHeader title={t("account_security.title")} desc={t("account_security.desc")} />
      <Card>
        <div className="flex items-center gap-2 text-sm font-semibold text-ink-100"><ShieldCheck className="size-4" />{t("account_security.2fa")}</div>
        {status === null ? <div className="flex justify-center py-8"><Spinner /></div> : status.enabled ? (
          <div className="mt-4 space-y-3">
            <p className="text-sm text-ink-300">{t("account_security.enabled_hint")}</p>
            <Input inputMode="numeric" maxLength={6} value={code} onChange={(e) => setCode(e.target.value.replace(/\D/g, ""))} placeholder="000000" className="max-w-44" />
            <div className="flex flex-wrap gap-2">
              <Button size="sm" variant="outline" disabled={busy || code.length !== 6} onClick={() => void generateRecovery()}>{t("account_security.recovery")}</Button>
              <Button size="sm" variant="danger" disabled={busy || code.length !== 6} onClick={() => void disable()}>{t("account_security.disable")}</Button>
            </div>
            <p className="text-xs text-ink-500">{t("account_security.recovery_left").replace("{n}", String(status.recovery_remaining || 0))}</p>
          </div>
        ) : secret === "" ? (
          <div className="mt-4"><p className="mb-3 text-sm text-ink-300">{t("account_security.bind_hint")}</p><Button size="sm" disabled={busy} onClick={() => void setup()}>{t("account_security.bind")}</Button></div>
        ) : (
          <div className="mt-4 space-y-3">
            <p className="text-sm text-ink-300">{t("account_security.scan")}</p>
            <div className="inline-block rounded-lg border border-ink-700 bg-white p-2">{qr && <img src={qr} alt="TOTP QR" className="size-48" />}</div>
            <div className="max-w-md rounded-lg border border-ink-700 bg-ink-850 p-3"><div className="text-[10px] text-ink-400">{t("account_security.secret")}</div><div className="mt-1 break-all font-mono text-sm text-ink-100">{secret}</div></div>
            <Input inputMode="numeric" maxLength={6} value={code} onChange={(e) => setCode(e.target.value.replace(/\D/g, ""))} placeholder="000000" className="max-w-44" />
            <Button size="sm" disabled={busy || code.length !== 6} onClick={() => void enable()}>{t("account_security.verify")}</Button>
          </div>
        )}
        {error && <div className="mt-3 rounded-lg border border-danger/20 bg-danger/10 px-3 py-2 text-xs text-danger">{error}</div>}
        {recoveryCodes.length > 0 && <div className="mt-4 border-t border-ink-700 pt-4"><div className="mb-2 text-xs font-medium text-ink-200">{t("account_security.recovery_once")}</div><div className="grid max-w-lg grid-cols-2 gap-2">{recoveryCodes.map((item) => <code key={item} className="rounded border border-ink-700 bg-ink-850 px-2 py-1.5 text-xs text-ink-200">{item}</code>)}</div></div>}
      </Card>
      <Card>
        <div className="flex items-center gap-2 text-sm font-semibold text-ink-100"><KeyRound className="size-4" />{t("account_security.policy")}</div>
        <p className="mt-1 text-xs text-ink-400">{t("account_security.policy_hint")}</p>
        <div className="mt-4 flex flex-wrap items-end gap-3">
          <label className="text-xs text-ink-300"><span className="mb-1.5 block">{t("account_security.policy")}</span><Select value={policy} onChange={(e) => setPolicy(e.target.value as typeof policy)}><option value="off">{t("account_security.policy_off")}</option><option value="new_device">{t("account_security.policy_device")}</option><option value="always">{t("account_security.policy_always")}</option></Select></label>
          {policy === "new_device" && <label className="text-xs text-ink-300"><span className="mb-1.5 block">{t("account_security.trust_days")}</span><Input type="number" min={1} max={365} value={trustDays} onChange={(e) => setTrustDays(Math.max(1, Math.min(365, Number(e.target.value) || 1)))} className="w-28" /></label>}
          <Button size="sm" disabled={busy} onClick={() => void savePolicy()}>{t("common.save")}</Button>
        </div>
      </Card>
    </div>
  );
}
