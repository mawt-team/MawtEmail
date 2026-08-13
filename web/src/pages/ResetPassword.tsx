import { useState } from "react";
import { useSearchParams } from "react-router-dom";
import { KeyRound } from "lucide-react";
import { api } from "@/api/client";
import { useBrand } from "@/store/brand";
import { Button, Input, Spinner } from "@/components/ui";
import { useI18n } from "@/i18n";

// ResetPassword 是密码重置页面:校验一次性令牌并设置新密码。
export default function ResetPassword() {
  const { t } = useI18n();
  const brandName = useBrand((s) => s.siteName);
  // 品牌图标(管理端「站点品牌」设置)未配置时用默认统一 Logo
  const brandLogo = useBrand((s) => s.favicon) || "/logo.png";
  const [params] = useSearchParams();
  const token = params.get("token") ?? "";
  const [password, setPassword] = useState("");
  const [error, setError] = useState("");
  const [done, setDone] = useState(false);
  const [loading, setLoading] = useState(false);

  async function submit(e: React.FormEvent) {
    e.preventDefault();
    setError("");
    setLoading(true);
    try {
      await api.post("/auth/reset-password", { token, new_password: password });
      setDone(true);
    } catch (err) {
      setError(err instanceof Error ? err.message : "重置失败");
    } finally {
      setLoading(false);
    }
  }

  return (
    <div className="flex h-full items-center justify-center bg-ink-950">
      <div className="w-full max-w-sm px-6">
        <div className="mb-8 flex flex-col items-center gap-4">
          <img src={brandLogo} alt={brandName} className="size-12 rounded-xl object-cover" />
          <h1 className="text-2xl font-bold tracking-tight text-ink-100">{brandName}</h1>
          <p className="text-sm text-ink-400">{t("login.reset_title")}</p>
        </div>

        {!token ? (
          <p className="rounded-xl border border-ink-700 bg-ink-900 p-6 text-center text-sm text-danger">
            链接缺少令牌,无法重置密码。
          </p>
        ) : done ? (
          <div className="rounded-xl border border-ink-700 bg-ink-900 p-6 text-center">
            <p className="text-sm text-ink-200">{t("login.reset_ok")}</p>
            <a href="/login" className="mt-4 inline-block text-sm text-accent-400 hover:text-accent-300">
              {t("login.submit")} →
            </a>
          </div>
        ) : (
          <form onSubmit={submit} className="rounded-xl border border-ink-700 bg-ink-900 p-6">
            <div>
              <label className="mb-1.5 block text-xs font-medium text-ink-300">
                {t("login.new_password")}
              </label>
              <Input
                type="password"
                required
                minLength={8}
                autoFocus
                placeholder="••••••••"
                value={password}
                onChange={(e) => setPassword(e.target.value)}
              />
            </div>
            {error && (
              <div className="mt-4 rounded-lg border border-danger/20 bg-danger/10 px-3 py-2 text-xs text-danger">
                {error}
              </div>
            )}
            <Button type="submit" disabled={loading || password.length < 8} className="mt-6 w-full py-2.5">
              {loading ? (
                <Spinner className="size-4 border-on-accent/40 border-t-on-accent" />
              ) : (
                <>
                  <KeyRound className="size-4" /> {t("login.reset_submit")}
                </>
              )}
            </Button>
          </form>
        )}
      </div>
    </div>
  );
}
