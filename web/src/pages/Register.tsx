import { useEffect, useState } from "react";
import { useNavigate } from "react-router-dom";
import { CircleHelp, ShieldCheck, UserPlus } from "lucide-react";
import { api, type Me, type PublicConfig } from "@/api/client";
import { useAuthStore } from "@/store/auth";
import { useBrand } from "@/store/brand";
import { Button, Input, PasswordInput, Spinner } from "@/components/ui";
import CaptchaField from "@/components/CaptchaField";
import { useI18n } from "@/i18n";

interface RegisterResp {
  token?: string;
  refresh_token?: string;
  user?: Me;
}

// buildEmail 拼接账号与 @主域名后缀;用户输入完整邮箱(含 @,如白名单外的外部域名)时直接采用。
function buildEmail(local: string, domain: string): string {
  const v = local.trim();
  if (!v) return "";
  if (v.includes("@")) return v;
  return domain ? `${v}@${domain}` : v;
}

// Register 注册页:开放注册时允许新用户自助创建账号;
// 默认注册本服务器主域名邮箱(账号输入 + @后缀),也支持直接输入完整邮箱;
// 邮箱验证(验证码)与人机验证按管理端开关渲染。
export default function Register() {
  const navigate = useNavigate();
  const setSession = useAuthStore((s) => s.setSession);
  const brandName = useBrand((s) => s.siteName);
  // 品牌图标(管理端「站点品牌」设置)未配置时用默认统一 Logo
  const brandLogo = useBrand((s) => s.favicon) || "/logo.png";
  const { t, lang } = useI18n();
  const [cfg, setCfg] = useState<PublicConfig | null>(null);
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [confirm, setConfirm] = useState("");
  const [code, setCode] = useState("");
  const [trustedEmail, setTrustedEmail] = useState("");
  const [pending, setPending] = useState(false);
  const [captchaId, setCaptchaId] = useState("");
  const [captchaCode, setCaptchaCode] = useState("");
  const [error, setError] = useState("");
  const [loading, setLoading] = useState(false);
  const [cooldown, setCooldown] = useState(0);
  const [codeSent, setCodeSent] = useState(false);
  const [capNonce, setCapNonce] = useState(0);
  // 人机验证通过标记(仅约束"发送验证码"动作):发送成功后显示已通过,不再清空输入框
  const [capPassed, setCapPassed] = useState(false);

  useEffect(() => {
    api
      .get<PublicConfig>("/public/config")
      .then(setCfg)
      .catch(() => setCfg({ registration_open: false, require_trusted_email: false, require_approval: false, login_captcha: false, register_captcha: false, primary_domain: "", trusted_email_domain_whitelist: [] }));
  }, []);

  // 发送验证码倒计时
  useEffect(() => {
    if (cooldown <= 0) return;
    const timer = window.setTimeout(() => setCooldown((c) => c - 1), 1000);
    return () => window.clearTimeout(timer);
  }, [cooldown]);

  async function sendCode() {
    setError("");
    const trusted = trustedEmail.trim();
    if (!trusted) {
      setError(t("register.need_trusted"));
      return;
    }
    if (cfg?.register_captcha && capPassed) {
      // 人机验证图已消费(上次发送成功):重新换图并要求再次验证
      setCapPassed(false);
      setCaptchaCode("");
      setCapNonce((n) => n + 1);
      setError(t("captcha.required"));
      return;
    }
    if (cfg?.register_captcha && captchaCode.trim().length !== 4) {
      setError(t("captcha.required"));
      return;
    }
    setLoading(true);
    try {
      await api.post("/auth/verify-code", {
        trusted_email: trusted,
        lang,
        captcha_id: captchaId,
        captcha_code: captchaCode,
      });
      setCodeSent(true);
      setCooldown(60);
      // 人机验证仅针对"发送验证码"动作,发送成功后标记已通过并保留输入内容(不清空)
      if (cfg?.register_captcha) {
        setCapPassed(true);
      }
    } catch (err) {
      setError(err instanceof Error ? err.message : t("register.send_failed"));
      if (cfg?.register_captcha) {
        setCapPassed(false);
        setCaptchaCode("");
        setCapNonce((n) => n + 1);
      }
    } finally {
      setLoading(false);
    }
  }

  async function submit(e: React.FormEvent) {
    e.preventDefault();
    setError("");
    if (password !== confirm) {
      setError(t("register.mismatch"));
      return;
    }
    setLoading(true);
    try {
      const resp = await api.post<RegisterResp & { pending?: boolean }>("/auth/register", {
        email: buildEmail(email, cfg?.primary_domain ?? ""),
        password,
        trusted_email: trustedEmail.trim(),
        code,
        lang,
      });
      if (resp.pending) {
        setPending(true);
        return;
      }
      if (resp.token && resp.refresh_token && resp.user) {
        setSession(resp.token, resp.refresh_token, resp.user);
        navigate("/", { replace: true });
      }
    } catch (err) {
      setError(err instanceof Error ? err.message : t("register.failed"));
    } finally {
      setLoading(false);
    }
  }

  const trustedEmailDomains = (cfg?.trusted_email_domain_whitelist ?? [])
    .map((domain) => domain.trim())
    .filter(Boolean);
  const trustedEmailDomainHint = `${t("register.allowed_domains")}: ${trustedEmailDomains.join(", ")}`;

  return (
    <div className="relative flex h-full items-center justify-center bg-ink-950">
      <div className="w-full max-w-sm px-6">
        <div className="mb-8 flex flex-col items-center gap-4">
          <img src={brandLogo} alt={brandName} className="size-12 rounded-xl object-cover" />
          <div className="text-center">
            <h1 className="text-2xl font-bold tracking-tight text-ink-100">{brandName}</h1>
            <p className="mt-1 text-sm text-ink-400">{t("register.title")}</p>
          </div>
        </div>

        {cfg !== null && !cfg.registration_open ? (
          <div className="rounded-xl border border-ink-700 bg-ink-900 p-6 text-center">
            <p className="text-sm text-ink-200">{t("register.closed")}</p>
            <button
              onClick={() => navigate("/login")}
              className="mt-4 text-xs text-ink-400 hover:text-ink-100 cursor-pointer"
            >
              {t("register.to_login")}
            </button>
          </div>
        ) : pending ? (
          <div className="rounded-xl border border-ink-700 bg-ink-900 p-6 text-center">
            <p className="text-sm text-ink-200">{t("register.pending")}</p>
            <button
              type="button"
              onClick={() => navigate("/login")}
              className="mt-4 text-xs text-ink-400 hover:text-ink-100 cursor-pointer"
            >
              {t("register.to_login")}
            </button>
          </div>
        ) : (
          <form onSubmit={submit} className="space-y-4 rounded-xl border border-ink-700 bg-ink-900 p-6">
            <div>
              <label className="mb-1.5 block text-xs font-medium text-ink-300">{t("login.email")}</label>
              {(() => {
                const domain = cfg?.primary_domain ?? "";
                const showSuffix = domain !== "" && !email.includes("@");
                return (
                  <div className="flex items-stretch gap-0 overflow-hidden rounded-lg border border-ink-700 bg-ink-950 focus-within:border-accent-500">
                    <Input
                      type="text"
                      required
                      autoFocus
                      placeholder={domain ? t("login.account_ph") : "you@example.com"}
                      value={email}
                      onChange={(e) => setEmail(e.target.value)}
                      className="border-0 bg-transparent shadow-none focus:ring-0"
                    />
                    {showSuffix && (
                      <span className="flex select-none items-center whitespace-nowrap border-l border-ink-700 px-3 text-sm text-ink-400">
                        @{domain}
                      </span>
                    )}
                  </div>
                );
              })()}
            </div>
            <p className="-mt-2 text-[11px] text-ink-500">{t("register.account_rule")}</p>
            {cfg?.require_trusted_email && (
              <div>
                <label className="mb-1.5 block text-xs font-medium text-ink-300">{t("register.trusted_email")}</label>
                <div className="flex items-center gap-2">
                  <Input
                    type="email"
                    required
                    placeholder={t("register.trusted_email_ph")}
                    value={trustedEmail}
                    onChange={(e) => setTrustedEmail(e.target.value)}
                  />
                  {trustedEmailDomains.length > 0 && (
                    <span className="group relative shrink-0">
                      <button
                        type="button"
                        aria-label={trustedEmailDomainHint}
                        aria-describedby="trusted-email-domain-hint"
                        className="rounded p-1 text-ink-400 transition-colors hover:text-ink-100 focus-visible:outline focus-visible:outline-1 focus-visible:outline-accent-500"
                      >
                        <CircleHelp className="size-4" />
                      </button>
                      <span
                        id="trusted-email-domain-hint"
                        role="tooltip"
                        className="invisible absolute right-0 top-full z-10 mt-1 max-h-40 w-64 overflow-y-auto rounded-lg border border-ink-700 bg-ink-900 px-3 py-2 text-xs leading-5 text-ink-200 opacity-0 shadow-lg transition-opacity group-hover:visible group-hover:opacity-100 group-focus-within:visible group-focus-within:opacity-100"
                      >
                        {trustedEmailDomainHint}
                      </span>
                    </span>
                  )}
                </div>
                <p className="mt-1 text-[11px] text-ink-500">{t("register.trusted_email_desc")}</p>
              </div>
            )}
            {cfg?.require_trusted_email && cfg.register_captcha && (capPassed ? (
              <div className="flex items-center gap-2 rounded-lg border border-accent-500/30 bg-accent-500/10 px-3 py-2 text-xs text-accent-400">
                <ShieldCheck className="size-4" /> {t("captcha.passed")}
              </div>
            ) : (
              <CaptchaField
                key={capNonce}
                captchaId={captchaId}
                captchaCode={captchaCode}
                required={false}
                onChange={(id, code2) => {
                  setCaptchaId(id);
                  setCaptchaCode(code2);
                }}
              />
            ))}
            {cfg?.require_trusted_email && (
              <div>
                <label className="mb-1.5 block text-xs font-medium text-ink-300">{t("register.code")}</label>
                <div className="flex gap-2">
                  <Input
                    required
                    inputMode="numeric"
                    maxLength={6}
                    placeholder="000000"
                    value={code}
                    onChange={(e) => setCode(e.target.value.replace(/\D/g, ""))}
                    className="flex-1"
                  />
                  <Button
                    type="button"
                    variant="outline"
                    size="sm"
                    disabled={cooldown > 0 || loading}
                    onClick={sendCode}
                    className="shrink-0"
                  >
                    {cooldown > 0 ? `${cooldown}s` : codeSent ? t("register.resend") : t("register.send_code")}
                  </Button>
                </div>
              </div>
            )}
            <div>
              <label className="mb-1.5 block text-xs font-medium text-ink-300">{t("login.password")}</label>
              <PasswordInput
                required
                minLength={8}
                placeholder="••••••••"
                value={password}
                onChange={(e) => setPassword(e.target.value)}
              />
            </div>
            <div>
              <label className="mb-1.5 block text-xs font-medium text-ink-300">{t("register.confirm")}</label>
              <PasswordInput
                required
                minLength={8}
                placeholder="••••••••"
                value={confirm}
                onChange={(e) => setConfirm(e.target.value)}
              />
            </div>
            {error && (
              <div className="rounded-lg border border-danger/20 bg-danger/10 px-3 py-2 text-xs text-danger">
                {error}
              </div>
            )}

            <Button type="submit" disabled={loading} className="w-full py-2.5">
              {loading ? (
                <Spinner className="size-4 border-on-accent/40 border-t-on-accent" />
              ) : (
                <><UserPlus className="size-4" /> {t("register.submit")}</>
              )}
            </Button>
            <button
              type="button"
              onClick={() => navigate("/login")}
              className="w-full text-center text-xs text-ink-400 hover:text-ink-100 cursor-pointer"
            >
              {t("register.to_login")}
            </button>
          </form>
        )}

        <p className="mt-6 text-center text-xs text-ink-500">
          <a href="https://mawt.cc" target="_blank" rel="noopener noreferrer" title={t("login.footer_website")} className="cursor-pointer underline-offset-2 hover:text-ink-300 hover:underline">
            {t("login.footer")}
          </a>
        </p>
      </div>
    </div>
  );
}
