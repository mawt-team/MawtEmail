import { useState } from "react";
import { useNavigate } from "react-router-dom";
import { ArrowRight, ShieldCheck, Languages } from "lucide-react";
import { api } from "@/api/client";
import { useAuthStore, type User } from "@/store/auth";
import { useBrand } from "@/store/brand";
import { Button, Input, PasswordInput, Spinner } from "@/components/ui";
import { useI18n } from "@/i18n";

interface LoginResp {
  token?: string;
  refresh_token?: string;
  user?: User;
  need_2fa?: boolean;
  pre_token?: string;
}

// 登录后拉取 RBAC 权限集(导航裁剪与路由守卫用);失败不阻塞进入控制台
async function loadPermissions() {
  try {
    const p = await api.get<{ permissions: string[]; domains: number[] }>("/admin/me/permissions");
    useAuthStore.getState().setPermissions(p.permissions ?? [], p.domains ?? []);
  } catch {
    /* 接口层仍会 403,此处静默 */
  }
}

export default function Login() {
  const navigate = useNavigate();
  const setSession = useAuthStore((s) => s.setSession);
  const brandName = useBrand((s) => s.siteName);
  // 品牌图标(管理端「站点品牌」设置)未配置时用默认统一 Logo
  const brandLogo = useBrand((s) => s.favicon) || "/logo.png";
  const { t, lang, setLang } = useI18n();
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [preToken, setPreToken] = useState("");
  const [code, setCode] = useState("");
  const [error, setError] = useState("");
  const [loading, setLoading] = useState(false);
  const twoFA = preToken !== "";

  async function submit(e: React.FormEvent) {
    e.preventDefault();
    setError("");
    setLoading(true);
    try {
      // 管理端登录不要求人机验证(人机验证仅针对客户端)
      const resp = twoFA
        ? await api.post<LoginResp>("/auth/admin-2fa", { pre_token: preToken, code })
        : await api.post<LoginResp>("/auth/login", {
            email,
            password,
          });
      if (resp.need_2fa && resp.pre_token) {
        setPreToken(resp.pre_token);
        return;
      }
      // 防御:响应异常(既无 2FA 也无令牌)时不写入空会话
      if (!resp.token || !resp.refresh_token || !resp.user) {
        setError(t("login.failed"));
        return;
      }
      setSession(resp.token, resp.refresh_token, resp.user);
      await loadPermissions();
      navigate("/", { replace: true });
    } catch (err) {
      setError(err instanceof Error ? err.message : t("login.failed"));
    } finally {
      setLoading(false);
    }
  }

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
        <div className="mb-8 flex flex-col items-center gap-4">
          <img src={brandLogo} alt={brandName} className="size-12 rounded-xl object-cover" />
          <div className="text-center">
            <h1 className="text-2xl font-bold tracking-tight text-ink-100">{brandName}</h1>
            <p className="mt-1 text-sm text-ink-400">{t("login.subtitle")}</p>
          </div>
        </div>

        <form onSubmit={submit} className="rounded-[10px] border border-ink-700 bg-ink-900 p-6">
          {twoFA ? (
            <div>
              <label className="mb-1.5 block text-xs font-medium text-ink-300">{t("login.2fa")}</label>
              <Input
                required
                autoFocus
                inputMode="numeric"
                maxLength={6}
                placeholder="000000"
                value={code}
                onChange={(e) => setCode(e.target.value.replace(/\D/g, ""))}
              />
              <p className="mt-2 text-xs text-ink-400">{t("login.2fa_hint")}</p>
            </div>
          ) : (
            <div className="space-y-4">
              <div>
                <label className="mb-1.5 block text-xs font-medium text-ink-300">{t("login.email")}</label>
                <Input type="email" required autoFocus placeholder="admin@example.com" value={email} onChange={(e) => setEmail(e.target.value)} />
              </div>
              <div>
                <label className="mb-1.5 block text-xs font-medium text-ink-300">{t("login.password")}</label>
                <PasswordInput required placeholder="••••••••" value={password} onChange={(e) => setPassword(e.target.value)} />
              </div>
            </div>
          )}

          {error && (
            <div className="mt-4 rounded-lg border border-danger/20 bg-danger/10 px-3 py-2 text-xs text-danger">{error}</div>
          )}

          <Button type="submit" disabled={loading} className="mt-6 w-full py-2.5">
            {loading ? (
              <Spinner className="size-4 border-on-accent/40 border-t-on-accent" />
            ) : (
              <>
                {twoFA ? <ShieldCheck className="size-4" /> : null}
                {t("login.submit")} <ArrowRight className="size-4" />
              </>
            )}
          </Button>
          {twoFA && (
            <button
              type="button"
              onClick={() => { setPreToken(""); setCode(""); setError(""); }}
              className="mt-3 w-full text-center text-xs text-ink-400 hover:text-ink-100 cursor-pointer"
            >
              ← {t("login.title")}
            </button>
          )}
        </form>
      </div>
    </div>
  );
}
