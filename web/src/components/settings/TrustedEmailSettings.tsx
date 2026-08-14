import { useEffect, useState } from "react";
import { MailCheck, Send } from "lucide-react";
import { api } from "@/api/client";
import { Button, Input, toast } from "@/components/ui";
import { useI18n } from "@/i18n";

export interface TrustedEmailInfo {
  primary: string;
  backup: string;
  primary_required: boolean;
  domain_whitelist: string[];
}

export default function TrustedEmailSettings({ required = false, onPrimaryBound }: { required?: boolean; onPrimaryBound?: () => void }) {
  const { t, lang } = useI18n();
  const [info, setInfo] = useState<TrustedEmailInfo | null>(null);
  const [slot, setSlot] = useState<"primary" | "backup">("primary");
  const [email, setEmail] = useState("");
  const [code, setCode] = useState("");
  const [sent, setSent] = useState(false);
  const [loading, setLoading] = useState(false);

  useEffect(() => { api.get<TrustedEmailInfo>("/trusted-emails").then(setInfo).catch(() => {}); }, []);

  function begin(next: "primary" | "backup") {
    setSlot(next); setEmail(""); setCode(""); setSent(false);
  }

  async function sendCode() {
    if (!email.trim()) return;
    setLoading(true);
    try {
      await api.post("/trusted-emails/verify-code", { slot, email, lang });
      setSent(true);
      toast(t("trusted.code_sent"));
    } catch (e) { toast(e instanceof Error ? e.message : t("login.send_failed")); }
    finally { setLoading(false); }
  }

  async function confirm() {
    setLoading(true);
    try {
      const next = await api.post<TrustedEmailInfo>("/trusted-emails/confirm", { slot, email, code });
      setInfo(next); setEmail(""); setCode(""); setSent(false);
      toast(t("trusted.saved"));
      if (slot === "primary") onPrimaryBound?.();
    } catch (e) { toast(e instanceof Error ? e.message : t("settings.save_failed")); }
    finally { setLoading(false); }
  }

  if (!info) return <div className="text-xs text-ink-400">{t("common.loading")}</div>;
  const rows = required ? (["primary"] as const) : (["primary", "backup"] as const);

  return (
    <div>
      <div className="flex items-center gap-2 text-sm font-semibold text-ink-100"><MailCheck className="size-4" />{t("trusted.title")}</div>
      {required && <p className="mt-2 text-xs leading-5 text-ink-400">{t("trusted.required_hint")}</p>}
      <div className="mt-4 space-y-3">
        {rows.map((key) => (
          <div key={key} className="flex items-center justify-between gap-3 border-b border-ink-700 pb-3 last:border-0">
            <div className="min-w-0"><div className="text-xs text-ink-400">{t(`trusted.${key}`)}</div><div className="mt-1 truncate text-sm text-ink-100">{info[key] || t("trusted.not_set")}</div></div>
            <Button type="button" size="sm" variant="outline" onClick={() => begin(key)}>{info[key] ? t("trusted.change") : t("trusted.bind")}</Button>
          </div>
        ))}
      </div>
      {info.domain_whitelist.length > 0 && <p className="mt-3 text-[11px] leading-5 text-ink-400">{t("trusted.allowed")}: {info.domain_whitelist.join(", ")}</p>}
      <div className="mt-4 border-t border-ink-700 pt-4">
        <div className="mb-2 text-xs font-medium text-ink-300">{t(`trusted.${slot}`)}</div>
        <div className="flex gap-2"><Input type="email" value={email} onChange={(e) => setEmail(e.target.value)} placeholder="name@example.com" /><Button type="button" variant="outline" disabled={loading || !email.trim()} onClick={() => void sendCode()} title={t("login.code_send")}><Send className="size-4" /></Button></div>
        {sent && <div className="mt-2 flex gap-2"><Input inputMode="numeric" maxLength={6} value={code} onChange={(e) => setCode(e.target.value.replace(/\D/g, ""))} placeholder={t("login.code_ph")} /><Button type="button" disabled={loading || code.length !== 6} onClick={() => void confirm()}>{t("trusted.confirm")}</Button></div>}
      </div>
    </div>
  );
}
