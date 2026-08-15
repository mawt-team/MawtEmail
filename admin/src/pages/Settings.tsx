import { useEffect, useRef, useState } from "react";
import { UserPlus, ShieldCheck, ShieldAlert, Send, Globe, ImagePlus, Trash2 } from "lucide-react";
import { api } from "@/api/client";
import { useAuthStore } from "@/store/auth";
import { Button, Card, Input, PageHeader, Switch, toast } from "@/components/ui";
import { useBrand } from "@/store/brand";
import { useI18n } from "@/i18n";

interface RegistrationSettings {
  open_registration: boolean;
  require_trusted_email: boolean;
  require_approval: boolean;
  domain_whitelist: string[];
}

interface CaptchaSettings {
  login_enabled: boolean;
  register_enabled: boolean;
}

interface LoginLimitSettings {
  enabled: boolean;
  max_attempt: number;
  max_fails: number;
  window_minutes: number;
  lock_minutes: number;
}

interface BrandSettings {
  site_name: string;
  logo_data_url: string;
}

interface OutboxRetrySettings {
  enabled: boolean;
  max_attempts: number;
  base_interval_minutes: number;
}

// Settings:注册设置(控制用户注册和验证) + 人机验证(登录/注册分别开关)。
// 配额为账户级能力(创建用户/用户详情按账户设置),概览页提供配额统计,不再展示全局默认值。
export default function Settings() {
  const { t } = useI18n();
  // 写权限裁剪:仅 system.write 可操作(与后端校验一致)
  const authUser = useAuthStore((s) => s.user);
  const perms = useAuthStore((s) => s.permissions);
  const canWrite = authUser?.is_admin || perms.includes("system.write");
  const [reg, setReg] = useState<RegistrationSettings | null>(null);
  const [cap, setCap] = useState<CaptchaSettings | null>(null);
  const [whitelist, setWhitelist] = useState("");
  // 登录爆破限制、外发重试策略与站点品牌
  const [limit, setLimit] = useState<LoginLimitSettings | null>(null);
  const [retry, setRetry] = useState<OutboxRetrySettings | null>(null);
  const [brand, setBrand] = useState<BrandSettings | null>(null);
  const logoRef = useRef<HTMLInputElement>(null);

  useEffect(() => {
    api.get<RegistrationSettings>("/admin/settings/registration").then((r) => {
      setReg(r);
      setWhitelist((r.domain_whitelist ?? []).join(", "));
    }).catch((e) => {
      // 加载失败(如无权限)不展示假配置,保持 null 由界面提示不可用
      if (e instanceof Error && e.message) toast(e.message);
    });
    api.get<CaptchaSettings>("/admin/settings/captcha").then(setCap).catch(() => toast(t("common.request_failed")));
    api.get<LoginLimitSettings>("/admin/settings/login-limit").then(setLimit).catch(() => toast(t("common.request_failed")));
    api.get<OutboxRetrySettings>("/admin/settings/outbox-retry").then(setRetry).catch(() => toast(t("common.request_failed")));
    api.get<BrandSettings>("/admin/settings/brand").then(setBrand).catch(() => toast(t("common.request_failed")));
  }, []);

  async function saveReg(next: RegistrationSettings) {
    const prev = reg;
    setReg(next);
    try {
      await api.put("/admin/settings/registration", next);
      toast(t("common.saved"));
    } catch (e) {
      setReg(prev); // 失败回滚,保持 UI 与后端一致
      toast(e instanceof Error ? e.message : t("common.save_failed"));
    }
  }

  async function saveCap(next: CaptchaSettings) {
    const prev = cap;
    setCap(next);
    try {
      await api.put("/admin/settings/captcha", next);
      toast(t("common.saved"));
    } catch (e) {
      setCap(prev); // 失败回滚,保持 UI 与后端一致
      toast(e instanceof Error ? e.message : t("common.save_failed"));
    }
  }

  function saveWhitelist() {
    if (!reg) return;
    const list = whitelist.split(/[,，\n]/).map((s) => s.trim()).filter(Boolean);
    void saveReg({ ...reg, domain_whitelist: list });
  }

  // 登录爆破限制:开关即时保存;数值参数统一保存(后端规范化后回填实际生效值)
  async function saveLimit(next: LoginLimitSettings) {
    const prev = limit;
    setLimit(next);
    try {
      const saved = await api.put<LoginLimitSettings>("/admin/settings/login-limit", next);
      setLimit(saved);
      toast(t("common.saved"));
    } catch (e) {
      setLimit(prev); // 失败回滚,保持 UI 与后端一致
      toast(e instanceof Error ? e.message : t("common.save_failed"));
    }
  }

  // 外发重试策略:开关即时保存;数值参数统一保存(后端规范化后回填实际生效值,实时生效于外发队列)
  async function saveRetry(next: OutboxRetrySettings) {
    const prev = retry;
    setRetry(next);
    try {
      const saved = await api.put<OutboxRetrySettings>("/admin/settings/outbox-retry", next);
      setRetry(saved);
      toast(t("common.saved"));
    } catch (e) {
      setRetry(prev); // 失败回滚,保持 UI 与后端一致
      toast(e instanceof Error ? e.message : t("common.save_failed"));
    }
  }

  // 站点品牌:标题与图标统一保存;保存后刷新本端品牌(标题/图标/顶栏名)
  async function saveBrand() {
    if (!brand) return;
    const prev = brand;
    try {
      const saved = await api.put<BrandSettings>("/admin/settings/brand", brand);
      setBrand(saved);
      toast(t("common.saved"));
      void useBrand.getState().load();
    } catch (e) {
      setBrand(prev);
      toast(e instanceof Error ? e.message : t("common.save_failed"));
    }
  }

  async function pickLogo(file: File | undefined) {
    if (!file || !brand) return;
    if (file.size > 256 * 1024) {
      toast(t("settings.brand_invalid"));
      return;
    }
    try {
      const dataUrl = await new Promise<string>((resolve, reject) => {
        const r = new FileReader();
        r.onload = () => resolve(String(r.result));
        r.onerror = () => reject(new Error("read failed"));
        r.readAsDataURL(file);
      });
      setBrand({ ...brand, logo_data_url: dataUrl });
      toast(t("settings.brand_logo_ready"));
    } catch {
      toast(t("settings.brand_invalid"));
    }
  }

  return (
    <div className="space-y-6">
      <PageHeader title={t("settings.reg_title")} desc={t("settings.reg_desc")} />

      {/* 注册设置开关与白名单 */}
      <Card className="divide-y divide-ink-700 !p-0">
        <div className="flex items-center justify-between p-5">
          <div>
            <div className="text-sm font-medium text-ink-100">{t("settings.reg_open")}</div>
            <div className="mt-0.5 text-xs text-ink-400">{t("settings.reg_open_desc")}</div>
          </div>
          <Switch
            checked={reg?.open_registration ?? false}
            disabled={!reg || !canWrite}
            onChange={(v) => reg && void saveReg({ ...reg, open_registration: v })}
          />
        </div>
        <div className="flex items-center justify-between p-5">
          <div>
            <div className="text-sm font-medium text-ink-100">{t("settings.reg_trusted_email")}</div>
            <div className="mt-0.5 text-xs text-ink-400">{t("settings.reg_trusted_email_desc")}</div>
          </div>
          <Switch
            checked={reg?.require_trusted_email ?? false}
            disabled={!reg || !canWrite}
            onChange={(v) => reg && void saveReg({ ...reg, require_trusted_email: v })}
          />
        </div>
        <div className="flex items-center justify-between p-5">
          <div>
            <div className="text-sm font-medium text-ink-100">{t("settings.reg_approval")}</div>
            <div className="mt-0.5 text-xs text-ink-400">{t("settings.reg_approval_desc")}</div>
          </div>
          <Switch
            checked={reg?.require_approval ?? false}
            disabled={!reg || !canWrite}
            onChange={(v) => reg && void saveReg({ ...reg, require_approval: v })}
          />
        </div>
        <div className="p-5">
          <div className="text-sm font-medium text-ink-100">{t("settings.reg_whitelist")}</div>
          <div className="mt-0.5 text-xs text-ink-400">{t("settings.reg_whitelist_desc")}</div>
          <div className="mt-3 flex gap-2">
            <Input
              placeholder="@example.com, *.edu.cn"
              value={whitelist}
              onChange={(e) => setWhitelist(e.target.value)}
              onKeyDown={(e) => e.key === "Enter" && saveWhitelist()}
            />
            {canWrite && (
              <Button variant="outline" size="sm" className="shrink-0" onClick={saveWhitelist}>
                {t("common.confirm")}
              </Button>
            )}
          </div>
          <p className="mt-2 text-[11px] text-ink-500">{t("settings.reg_whitelist_hint")}</p>
        </div>
      </Card>

      {/* 人机验证 */}
      <section className="pt-2">
        <h2 className="flex items-center gap-2 text-lg font-bold text-ink-100">
          <ShieldCheck className="size-5" /> {t("settings.captcha_title")}
        </h2>
        <p className="mt-1 text-xs text-ink-400">{t("settings.captcha_desc")}</p>
      </section>

      <Card className="divide-y divide-ink-700 !p-0">
        <div className="flex items-center justify-between p-5">
          <div>
            <div className="flex items-center gap-1.5 text-sm font-medium text-ink-100">
              <ShieldCheck className="size-4" /> {t("settings.captcha_login")}
            </div>
            <div className="mt-0.5 text-xs text-ink-400">{t("settings.captcha_login_desc")}</div>
          </div>
          <Switch
            checked={cap?.login_enabled ?? false}
            disabled={!cap || !canWrite}
            onChange={(v) => void saveCap({ ...cap!, login_enabled: v })}
          />
        </div>
        <div className="flex items-center justify-between p-5">
          <div>
            <div className="flex items-center gap-1.5 text-sm font-medium text-ink-100">
              <UserPlus className="size-4" /> {t("settings.captcha_register")}
            </div>
            <div className="mt-0.5 text-xs text-ink-400">{t("settings.captcha_register_desc")}</div>
          </div>
          <Switch
            checked={cap?.register_enabled ?? false}
            disabled={!cap || !canWrite}
            onChange={(v) => void saveCap({ ...cap!, register_enabled: v })}
          />
        </div>
      </Card>

      {/* 登录爆破限制:按 IP 限流 + 连续失败锁定 */}
      <section className="pt-2">
        <h2 className="flex items-center gap-2 text-lg font-bold text-ink-100">
          <ShieldAlert className="size-5" /> {t("settings.limit_title")}
        </h2>
        <p className="mt-1 text-xs text-ink-400">{t("settings.limit_desc")}</p>
      </section>

      <Card className="divide-y divide-ink-700 !p-0">
        <div className="flex items-center justify-between p-5">
          <div>
            <div className="text-sm font-medium text-ink-100">{t("settings.limit_enabled")}</div>
            <div className="mt-0.5 text-xs text-ink-400">{t("settings.limit_enabled_desc")}</div>
          </div>
          <Switch
            checked={limit?.enabled ?? true}
            disabled={!limit || !canWrite}
            onChange={(v) => limit && void saveLimit({ ...limit, enabled: v })}
          />
        </div>
        <div className="p-5">
          <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
            <div>
              <label className="text-xs font-medium text-ink-300">{t("settings.limit_window")}</label>
              <Input
                type="number"
                min={1}
                max={1440}
                className="mt-1.5"
                value={limit?.window_minutes ?? 15}
                disabled={!limit}
                onChange={(e) => limit && setLimit({ ...limit, window_minutes: Number(e.target.value) || 0 })}
              />
            </div>
            <div>
              <label className="text-xs font-medium text-ink-300">{t("settings.limit_attempt")}</label>
              <Input
                type="number"
                min={1}
                max={1000}
                className="mt-1.5"
                value={limit?.max_attempt ?? 20}
                disabled={!limit}
                onChange={(e) => limit && setLimit({ ...limit, max_attempt: Number(e.target.value) || 0 })}
              />
            </div>
            <div>
              <label className="text-xs font-medium text-ink-300">{t("settings.limit_fails")}</label>
              <Input
                type="number"
                min={1}
                max={100}
                className="mt-1.5"
                value={limit?.max_fails ?? 5}
                disabled={!limit}
                onChange={(e) => limit && setLimit({ ...limit, max_fails: Number(e.target.value) || 0 })}
              />
              <p className="mt-1 text-[11px] text-ink-500">{t("settings.limit_fails_hint")}</p>
            </div>
            <div>
              <label className="text-xs font-medium text-ink-300">{t("settings.limit_lock")}</label>
              <Input
                type="number"
                min={1}
                max={1440}
                className="mt-1.5"
                value={limit?.lock_minutes ?? 15}
                disabled={!limit}
                onChange={(e) => limit && setLimit({ ...limit, lock_minutes: Number(e.target.value) || 0 })}
              />
            </div>
          </div>
          <p className="mt-3 text-[11px] text-ink-500">{t("settings.limit_hint")}</p>
          <div className="mt-4 flex justify-end border-t border-ink-700 pt-4">
            {canWrite && (
              <Button size="sm" disabled={!limit} onClick={() => limit && void saveLimit(limit)}>
                {t("common.save")}
              </Button>
            )}
          </div>
        </div>
      </Card>

      {/* 邮件发送重试:外发队列失败后的指数退避重试策略(服务器网络不稳定时可调大间隔与次数) */}
      <section className="pt-2">
        <h2 className="flex items-center gap-2 text-lg font-bold text-ink-100">
          <Send className="size-5" /> {t("settings.retry_title")}
        </h2>
        <p className="mt-1 text-xs text-ink-400">{t("settings.retry_desc")}</p>
      </section>

      <Card className="divide-y divide-ink-700 !p-0">
        <div className="flex items-center justify-between p-5">
          <div>
            <div className="text-sm font-medium text-ink-100">{t("settings.retry_enabled")}</div>
            <div className="mt-0.5 text-xs text-ink-400">{t("settings.retry_enabled_desc")}</div>
          </div>
          <Switch
            checked={retry?.enabled ?? true}
            disabled={!retry || !canWrite}
            onChange={(v) => retry && void saveRetry({ ...retry, enabled: v })}
          />
        </div>
        <div className="p-5">
          <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
            <div>
              <label className="text-xs font-medium text-ink-300">{t("settings.retry_max")}</label>
              <Input
                type="number"
                min={1}
                max={100}
                className="mt-1.5"
                value={retry?.max_attempts ?? 6}
                disabled={!retry}
                onChange={(e) => retry && setRetry({ ...retry, max_attempts: Number(e.target.value) || 0 })}
              />
            </div>
            <div>
              <label className="text-xs font-medium text-ink-300">{t("settings.retry_interval")}</label>
              <Input
                type="number"
                min={1}
                max={1440}
                className="mt-1.5"
                value={retry?.base_interval_minutes ?? 30}
                disabled={!retry}
                onChange={(e) => retry && setRetry({ ...retry, base_interval_minutes: Number(e.target.value) || 0 })}
              />
            </div>
          </div>
          <p className="mt-3 text-[11px] text-ink-500">{t("settings.retry_hint")}</p>
          <div className="mt-4 flex justify-end border-t border-ink-700 pt-4">
            {canWrite && (
              <Button size="sm" disabled={!retry} onClick={() => retry && void saveRetry(retry)}>
                {t("common.save")}
              </Button>
            )}
          </div>
        </div>
      </Card>

      {/* 站点品牌:标题/图标(客户端与管理端共用) */}
      <section className="pt-2">
        <h2 className="flex items-center gap-2 text-lg font-bold text-ink-100">
          <Globe className="size-5" /> {t("settings.brand_title")}
        </h2>
        <p className="mt-1 text-xs text-ink-400">{t("settings.brand_desc")}</p>
      </section>

      <Card>
        <div className="text-sm font-medium text-ink-100">{t("settings.brand_name")}</div>
        <Input
          className="mt-2 max-w-sm"
          placeholder={t("settings.brand_name_ph")}
          maxLength={60}
          value={brand?.site_name ?? ""}
          disabled={!brand}
          onChange={(e) => brand && setBrand({ ...brand, site_name: e.target.value })}
        />

        <div className="mt-5">
          <div className="text-sm font-medium text-ink-100">{t("settings.brand_logo")}</div>
          <div className="mt-0.5 text-xs text-ink-400">{t("settings.brand_logo_hint")}</div>
          <div className="mt-3 flex items-center gap-3">
            {brand?.logo_data_url ? (
              <img src={brand.logo_data_url} alt="site logo" className="size-10 rounded-lg border border-ink-700 object-cover" />
            ) : (
              <div className="flex size-10 items-center justify-center rounded-lg border border-ink-700 bg-ink-850 text-xs text-ink-400">
                {t("settings.brand_logo_placeholder")}
              </div>
            )}
            <input
              ref={logoRef}
              type="file"
              accept="image/png,image/jpeg,image/webp,image/gif,image/x-icon,image/vnd.microsoft.icon,.ico"
              className="hidden"
              onChange={(e) => void pickLogo(e.target.files?.[0])}
            />
            <Button variant="outline" size="sm" disabled={!brand} onClick={() => logoRef.current?.click()}>
              <ImagePlus className="size-3.5" /> {t("settings.brand_upload")}
            </Button>
            {brand?.logo_data_url && (
              <Button variant="ghost" size="sm" onClick={() => brand && setBrand({ ...brand, logo_data_url: "" })}>
                <Trash2 className="size-3.5" /> {t("settings.brand_remove")}
              </Button>
            )}
          </div>
        </div>

        <div className="mt-5 flex justify-end border-t border-ink-700 pt-4">
          {canWrite && (
            <Button size="sm" disabled={!brand} onClick={() => void saveBrand()}>
              {t("common.save")}
            </Button>
          )}
        </div>
      </Card>
    </div>
  );
}
