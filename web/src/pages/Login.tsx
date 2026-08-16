import { useState } from "react";
import { useEffect } from "react";
import { useNavigate } from "react-router-dom";
import { useQueryClient } from "@tanstack/react-query";
import { ArrowRight, KeyRound, Languages, ShieldCheck } from "lucide-react";
import { api, type Me, type PublicConfig } from "@/api/client";
import { useAuthStore } from "@/store/auth";
import { useBrand } from "@/store/brand";
import { Button, Input, PasswordInput, Spinner, toast } from "@/components/ui";
import CaptchaField from "@/components/CaptchaField";
import { getDeviceID } from "@/lib/device";
import { isApp, getServerURL, setServerURL, initServerURL } from "@/lib/server";
import { useI18n } from "@/i18n";

interface LoginResp {
  token?: string;
  refresh_token?: string;
  user?: Me;
  need_2fa?: boolean;
  pre_token?: string;
  evicted_sessions?: number; // 登录时因设备上限被踢掉的旧会话数
}

// buildEmail 拼接账号与 @域名后缀;用户输入完整邮箱(含 @)时直接采用。
function buildEmail(local: string, domain: string): string {
  const v = local.trim();
  if (!v) return "";
  if (v.includes("@")) return v;
  return domain ? `${v}@${domain}` : v;
}

// 登录页:密码登录 / 邮箱验证码登录双模式(参考网易邮箱大师),@主域名后缀输入。
export default function Login() {
  const navigate = useNavigate();
  const qc = useQueryClient();
  const setSession = useAuthStore((s) => s.setSession);
  const brandName = useBrand((s) => s.siteName);
  // 品牌图标(管理端「站点品牌」设置)未配置时用默认统一 Logo
  const brandLogo = useBrand((s) => s.favicon) || "/logo.png";
  const { t, lang, setLang } = useI18n();
  // 登录方式:password=密码登录 code=验证码登录
  const [mode, setMode] = useState<"password" | "code">("password");
  const [local, setLocal] = useState("");
  const [password, setPassword] = useState("");
  const [error, setError] = useState("");
  const [loading, setLoading] = useState(false);
  const [preToken, setPreToken] = useState("");
  const [code, setCode] = useState("");
  const twoFA = preToken !== "";
  // 忘记密码:邮件地址输入态
  const [forgotMode, setForgotMode] = useState(false);
  const [forgotDone, setForgotDone] = useState(false);
  // 验证码登录:发送倒计时
  const [loginCode, setLoginCode] = useState("");
  const [cooldown, setCooldown] = useState(0);
  const [trustedSlot, setTrustedSlot] = useState<"primary" | "backup">("primary");
  // 公开配置(注册入口/人机验证开关/主域名)与人机验证状态
  const [cfg, setCfg] = useState<PublicConfig | null>(null);
  const [captchaId, setCaptchaId] = useState("");
  const [captchaCode, setCaptchaCode] = useState("");
  const [capNonce, setCapNonce] = useState(0);
  // 人机验证通过标记(仅约束"发送验证码"动作):发送成功后显示已通过,不再清空输入框
  const [capPassed, setCapPassed] = useState(false);
  // 安卓 App(Capacitor)内的服务器地址配置
  const [appServer, setAppServer] = useState(getServerURL());
  const appMode = isApp();

  // App 首次启动:把构建注入的默认服务器地址持久化到本地缓存(登录页自动回显)
  useEffect(() => {
    initServerURL();
  }, []);

  // App 内必须配置服务器地址,否则 API 请求会打到本地打包资源返回 HTML(JSON 解析失败)
  function ensureServer(): boolean {
    if (appMode && !appServer.trim()) {
      setError(t("login.app_server_hint"));
      return false;
    }
    return true;
  }

  useEffect(() => {
    api
      .get<PublicConfig>("/public/config")
      .then(setCfg)
      .catch(() => setCfg({ registration_open: false, require_trusted_email: false, require_approval: false, login_captcha: false, register_captcha: false, primary_domain: "", trusted_email_domain_whitelist: [] }));
  }, []);

  // 验证码发送倒计时
  useEffect(() => {
    if (cooldown <= 0) return;
    const timer = window.setTimeout(() => setCooldown((c) => c - 1), 1000);
    return () => window.clearTimeout(timer);
  }, [cooldown]);

  async function submitForgot(e: React.FormEvent) {
    e.preventDefault();
    setError("");
    if (!ensureServer()) return;
    setLoading(true);
    try {
      await api.post("/auth/forgot-password", {
        email: buildEmail(local, cfg?.primary_domain ?? ""),
        lang,
        captcha_id: captchaId,
        captcha_code: captchaCode,
        trusted_slot: trustedSlot,
      });
      setForgotDone(true);
    } catch (err) {
      setError(err instanceof Error ? err.message : t("login.send_failed"));
      setCapNonce((n) => n + 1);
    } finally {
      setLoading(false);
    }
  }

  // 发送登录验证码
  async function sendLoginCode() {
    setError("");
    const email = buildEmail(local, cfg?.primary_domain ?? "");
    if (!email) {
      setError(t("login.code_need_email"));
      return;
    }
    // 人机验证图已消费(上次发送成功):重新换图并要求再次验证
    if (cfg?.login_captcha && capPassed) {
      setCapPassed(false);
      setCaptchaCode("");
      setCapNonce((n) => n + 1);
      setError(t("captcha.required"));
      return;
    }
    if (!ensureServer()) return;
    setLoading(true);
    try {
      await api.post("/auth/login-code", {
        email,
        lang,
        captcha_id: captchaId,
        captcha_code: captchaCode,
      });
      setCooldown(60);
      if (cfg?.login_captcha) {
        // 人机验证仅针对"发送验证码"动作,发送成功后标记已通过并保留输入内容(不清空)
        setCapPassed(true);
      }
    } catch (err) {
      setError(err instanceof Error ? err.message : t("login.send_failed"));
      if (cfg?.login_captcha) {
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
    if (!ensureServer()) return;
    setLoading(true);
    try {
      const email = buildEmail(local, cfg?.primary_domain ?? "");
      const resp =
        mode === "code"
          ? await api.post<LoginResp>("/auth/login-code-verify", { email, code: loginCode, device_id: getDeviceID() })
          : await api.post<LoginResp>("/auth/login", {
              email,
              password,
              captcha_id: captchaId,
              captcha_code: captchaCode,
              device_id: getDeviceID(),
            });
      if (resp.need_2fa && resp.pre_token) {
        setPreToken(resp.pre_token);
        return;
      }
      setSession(resp.token!, resp.refresh_token!, resp.user!);
      if (resp.evicted_sessions && resp.evicted_sessions > 0) {
        toast(t("login.devices_evicted").replace("{n}", String(resp.evicted_sessions)));
      }
      qc.clear();
      navigate("/", { replace: true });
    } catch (err) {
      setError(err instanceof Error ? err.message : t("login.login_failed"));
      setCapNonce((n) => n + 1);
    } finally {
      setLoading(false);
    }
  }

  async function submit2FA(e: React.FormEvent) {
    e.preventDefault();
    setError("");
    setLoading(true);
    try {
      const resp = await api.post<LoginResp>("/auth/2fa", { pre_token: preToken, code, device_id: getDeviceID() });
      setSession(resp.token!, resp.refresh_token!, resp.user!);
      if (resp.evicted_sessions && resp.evicted_sessions > 0) {
        toast(t("login.devices_evicted").replace("{n}", String(resp.evicted_sessions)));
      }
      qc.clear();
      navigate("/", { replace: true });
    } catch (err) {
      setError(err instanceof Error ? err.message : t("login.verify_failed"));
    } finally {
      setLoading(false);
    }
  }

  // 账号输入:左侧账号 + 右侧 @主域名后缀(输入完整邮箱时后缀自动隐藏)
  const emailField = (autoFocus?: boolean) => {
    const domain = cfg?.primary_domain ?? "";
    const showSuffix = domain !== "" && !local.includes("@");
    return (
      <div className="flex items-stretch gap-0 overflow-hidden rounded-lg border border-ink-700 bg-ink-950 focus-within:border-accent-500">
        <Input
          type="text"
          required
          autoFocus={autoFocus}
          placeholder={domain ? t("login.account_ph") : "you@example.com"}
          value={local}
          onChange={(e) => setLocal(e.target.value)}
          className="border-0 bg-transparent shadow-none focus:ring-0"
        />
        {showSuffix && (
          <span className="flex select-none items-center whitespace-nowrap border-l border-ink-700 px-3 text-sm text-ink-400">
            @{domain}
          </span>
        )}
      </div>
    );
  };

  const trustedSlotField = (
    <div>
      <label className="mb-1.5 block text-xs font-medium text-ink-300">{t("trusted.send_to")}</label>
      <div className="flex rounded-lg border border-ink-700 bg-ink-950 p-0.5">
        {(["primary", "backup"] as const).map((value) => (
          <button key={value} type="button" onClick={() => setTrustedSlot(value)} className={`flex-1 rounded-md px-3 py-1.5 text-xs cursor-pointer ${trustedSlot === value ? "bg-accent-500 text-on-accent" : "text-ink-400 hover:text-ink-100"}`}>
            {t(`trusted.${value}`)}
          </button>
        ))}
      </div>
    </div>
  );

  return (
    <div className="relative flex h-full items-center justify-center bg-ink-950">
      {/* 登录页语言切换(避免持久化英文后无法切回) */}
      <button
        onClick={() => setLang(lang === "zh" ? "en" : "zh")}
        title={t("login.lang")}
        className="absolute right-4 top-4 rounded-lg p-2 text-ink-400 hover:bg-ink-850 hover:text-ink-100 cursor-pointer"
      >
        <Languages className="size-4" />
      </button>
      <div className="w-full max-w-sm px-6">
        {/* Logo */}
        <div className="mb-8 flex flex-col items-center gap-4">
          <img src={brandLogo} alt={brandName} className="size-12 rounded-xl object-cover" />
          <div className="text-center">
            <h1 className="text-2xl font-bold tracking-tight text-ink-100">
              {brandName}
            </h1>
            <p className="mt-1 text-sm text-ink-400">
              {forgotMode ? t("login.reset_title") : t("login.title")}
            </p>
          </div>
        </div>

        {/* 表单卡片 */}
        <form
          onSubmit={forgotMode ? submitForgot : twoFA ? submit2FA : submit}
          className="rounded-xl border border-ink-700 bg-ink-900 p-6"
        >
          {/* 安卓 App:必须先配置服务器地址(打包资源无 /api 代理) */}
          {appMode && (
            <div className="mb-4">
              <label className="mb-1.5 block text-xs font-medium text-ink-300">{t("login.app_server")}</label>
              <Input
                type="url"
                value={appServer}
                onChange={(e) => { setAppServer(e.target.value); setServerURL(e.target.value); setError(""); }}
                placeholder={t("login.app_server_ph")}
              />
              <p className="mt-1 text-[11px] text-ink-500">{t("login.app_server_hint")}</p>
            </div>
          )}
          {!forgotMode && !twoFA && (
            <div className="mb-4 flex rounded-lg border border-ink-700 bg-ink-950 p-0.5">
              {(["password", "code"] as const).map((m) => (
                <button
                  key={m}
                  type="button"
                  onClick={() => { setMode(m); setError(""); }}
                  className={`flex-1 rounded-md px-3 py-1.5 text-xs font-medium transition-colors cursor-pointer ${
                    mode === m ? "bg-accent-500 text-on-accent" : "text-ink-400 hover:text-ink-100"
                  }`}
                >
                  {m === "password" ? t("login.mode_password") : t("login.mode_code")}
                </button>
              ))}
            </div>
          )}
          {forgotMode ? (
            <div className="space-y-4">
              {forgotDone ? (
                <p className="text-sm text-ink-200">{t("login.sent_hint")}</p>
              ) : (
                <div>
                  <label className="mb-1.5 block text-xs font-medium text-ink-300">
                    {t("login.email")}
                  </label>
                  {emailField(true)}
                </div>
              )}
              {!forgotDone && trustedSlotField}
              {!forgotDone && cfg?.login_captcha && (
                <CaptchaField
                  key={capNonce}
                  captchaId={captchaId}
                  captchaCode={captchaCode}
                  onChange={(id, c) => { setCaptchaId(id); setCaptchaCode(c); }}
                />
              )}
            </div>
          ) : twoFA ? (
            <div className="space-y-4">
              <div>
                <label className="mb-1.5 block text-xs font-medium text-ink-300">
                  {t("login.2fa_code")}
                </label>
                <Input
                  required
                  autoFocus
                  inputMode="numeric"
                  maxLength={6}
                  placeholder="000000"
                  value={code}
                  onChange={(e) => setCode(e.target.value.replace(/\D/g, ""))}
                />
                <p className="mt-2 text-xs text-ink-400">
                  {t("login.2fa_hint")}
                </p>
              </div>
            </div>
          ) : (
            <div className="space-y-4">
              <div>
                <label className="mb-1.5 block text-xs font-medium text-ink-300">
                  {t("login.email")}
                </label>
                {emailField(true)}
              </div>
              {mode === "code" ? (
                <>
                  <div>
                    <label className="mb-1.5 block text-xs font-medium text-ink-300">
                      {t("login.code")}
                    </label>
                    <div className="flex gap-2">
                      <Input
                        required
                        inputMode="numeric"
                        maxLength={6}
                        placeholder={t("login.code_ph")}
                        value={loginCode}
                        onChange={(e) => setLoginCode(e.target.value.replace(/\D/g, ""))}
                        className="flex-1"
                      />
                      <Button
                        type="button"
                        variant="outline"
                        size="sm"
                        disabled={cooldown > 0 || loading}
                        onClick={sendLoginCode}
                        className="shrink-0"
                      >
                        {cooldown > 0 ? `${cooldown}s` : t("login.code_send")}
                      </Button>
                    </div>
                    <p className="mt-2 text-xs text-ink-400">{t("login.code_hint")}</p>
                  </div>
                  {cfg?.login_captcha && (capPassed ? (
                    <div className="flex items-center gap-2 rounded-lg border border-accent-500/30 bg-accent-500/10 px-3 py-2 text-xs text-accent-400">
                      <ShieldCheck className="size-4" /> {t("captcha.passed")}
                    </div>
                  ) : (
                    <CaptchaField
                      key={capNonce}
                      captchaId={captchaId}
                      captchaCode={captchaCode}
                      onChange={(id, c) => { setCaptchaId(id); setCaptchaCode(c); }}
                    />
                  ))}
                </>
              ) : (
                <>
                  <div>
                    <label className="mb-1.5 block text-xs font-medium text-ink-300">
                      {t("login.password")}
                    </label>
                    <PasswordInput
                      required
                      placeholder="••••••••"
                      value={password}
                      onChange={(e) => setPassword(e.target.value)}
                    />
                  </div>
                  {cfg?.login_captcha && (
                    <CaptchaField
                      key={capNonce}
                      captchaId={captchaId}
                      captchaCode={captchaCode}
                      onChange={(id, c) => { setCaptchaId(id); setCaptchaCode(c); }}
                    />
                  )}
                </>
              )}
            </div>
          )}

          {error && (
            <div className="mt-4 rounded-lg border border-danger/20 bg-danger/10 px-3 py-2 text-xs text-danger">
              {error}
            </div>
          )}

          <Button type="submit" disabled={loading || (forgotMode && forgotDone)} className="mt-6 w-full py-2.5">
            {loading ? <Spinner className="size-4 border-on-accent/40 border-t-on-accent" /> : (
              <>
                {forgotMode ? (
                  <><KeyRound className="size-4" /> {t("login.reset_submit")}</>
                ) : (
                  <>
                    {mode === "code" && !twoFA ? <ShieldCheck className="size-4" /> : null}
                    {t("login.submit")} <ArrowRight className="size-4" />
                  </>
                )}
              </>
            )}
          </Button>
          {forgotMode ? (
            <button
              type="button"
              onClick={() => { setForgotMode(false); setForgotDone(false); setError(""); }}
              className="mt-3 w-full text-center text-xs text-ink-400 hover:text-ink-100 cursor-pointer"
            >
              {t("login.back")}
            </button>
          ) : twoFA && (
            <button
              type="button"
              onClick={() => { setPreToken(""); setCode(""); setError(""); }}
              className="mt-3 w-full text-center text-xs text-ink-400 hover:text-ink-100 cursor-pointer"
            >
              {t("login.back")}
            </button>
          )}
          {!twoFA && !forgotMode && (
            <div className="mt-3 flex items-center justify-between text-xs">
              <button
                type="button"
                onClick={() => setForgotMode(true)}
                className="text-ink-400 hover:text-ink-100 cursor-pointer"
              >
                {t("login.forgot")}
              </button>
              {cfg?.registration_open && (
                <button
                  type="button"
                  onClick={() => navigate("/register")}
                  className="text-accent-400 hover:text-accent-300 cursor-pointer"
                >
                  {t("login.register")}
                </button>
              )}
            </div>
          )}
        </form>

        <p className="mt-6 text-center text-xs text-ink-500">
          <a href="https://mawt.cc" target="_blank" rel="noopener noreferrer" title={t("login.footer_website")} className="cursor-pointer underline-offset-2 hover:text-ink-300 hover:underline">
            {t("login.footer")}
          </a>
        </p>
      </div>
    </div>
  );
}
