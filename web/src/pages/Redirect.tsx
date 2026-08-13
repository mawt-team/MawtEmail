import { useMemo } from "react";
import { useSearchParams } from "react-router-dom";
import { ExternalLink, ShieldAlert, ArrowLeft, Globe } from "lucide-react";
import { Button } from "@/components/ui";
import { useI18n } from "@/i18n";

// Redirect 是外链跳转确认页(安全浏览沙箱):邮件正文外链被 sanitize.ts 改写为
// /redirect?url=... 后在此展示真实域名与风险提示,用户确认后才跳转。
// 取舍说明:规划中的 DNSBL/黑名单命中标记不在此实现——公开 DNS 查询接口易被
// 滥用,反垃圾已在 SMTP 投递链路处理;此处仅做协议级(https/http)风险提示。
export default function Redirect() {
  const { t } = useI18n();
  const [params] = useSearchParams();

  const target = useMemo(() => {
    const raw = params.get("url") ?? "";
    try {
      const u = new URL(raw);
      if (u.protocol !== "http:" && u.protocol !== "https:") return null;
      return u;
    } catch {
      return null;
    }
  }, [params]);

  if (!target) {
    return (
      <div className="flex h-full items-center justify-center bg-ink-950 p-6">
        <div className="w-full max-w-md rounded-xl border border-ink-700 bg-ink-900 p-8 text-center">
          <ShieldAlert className="mx-auto size-10 text-danger" />
          <h1 className="mt-4 text-lg font-bold text-ink-100">{t("redirect.invalid_title")}</h1>
          <p className="mt-2 text-sm text-ink-400">{t("redirect.invalid_hint")}</p>
          <Button variant="outline" className="mt-6" onClick={() => window.close()}>
            {t("common.close")}
          </Button>
        </div>
      </div>
    );
  }

  const isHttp = target.protocol === "http:";

  return (
    <div className="flex h-full items-center justify-center bg-ink-950 p-6">
      <div className="w-full max-w-md rounded-xl border border-ink-700 bg-ink-900 p-8">
        <div className="flex items-center gap-3">
          <div className="flex size-10 shrink-0 items-center justify-center rounded-lg bg-accent-500">
            <ExternalLink className="size-5 text-on-accent" />
          </div>
          <div>
            <h1 className="text-base font-bold text-ink-100">{t("redirect.title")}</h1>
            <p className="text-xs text-ink-400">{t("redirect.hint")}</p>
          </div>
        </div>

        <div className="mt-6 rounded-lg border border-ink-700 bg-ink-850 p-4">
          <div className="flex items-center gap-1.5 text-[11px] font-medium uppercase tracking-wide text-ink-400">
            <Globe className="size-3.5" /> {t("redirect.target")}
          </div>
          <div className="mt-1 truncate text-lg font-bold text-ink-100">{target.hostname}</div>
          <div className="mt-1 truncate text-xs text-ink-400">{target.href}</div>
        </div>

        <div
          className={
            "mt-4 flex items-start gap-2 rounded-lg border p-3 text-xs " +
            (isHttp
              ? "border-danger/30 bg-danger/5 text-danger"
              : "border-ink-700 bg-ink-850 text-ink-300")
          }
        >
          <ShieldAlert className="mt-0.5 size-4 shrink-0" />
          <span>{isHttp ? t("redirect.risk_http") : t("redirect.risk_https")}</span>
        </div>

        <div className="mt-6 flex justify-end gap-2">
          <Button variant="outline" onClick={() => window.close()}>
            <ArrowLeft className="size-4" /> {t("redirect.back")}
          </Button>
          <Button onClick={() => { window.location.href = target.href; }}>
            {t("redirect.continue")}
          </Button>
        </div>
      </div>
    </div>
  );
}
