import { useEffect, useState } from "react";
import { UserPlus, ShieldCheck } from "lucide-react";
import { api } from "@/api/client";
import { Button, Card, Input, PageHeader, Switch, toast } from "@/components/ui";
import { useI18n } from "@/i18n";

interface RegistrationSettings {
  open_registration: boolean;
  require_verify: boolean;
  require_trusted_email: boolean;
  require_approval: boolean;
  domain_whitelist: string[];
}

interface CaptchaSettings {
  login_enabled: boolean;
  register_enabled: boolean;
}

// Settings:注册设置(控制用户注册和验证) + 人机验证(登录/注册分别开关)。
// 配额为账户级能力(创建用户/用户详情按账户设置),概览页提供配额统计,不再展示全局默认值。
export default function Settings() {
  const { t } = useI18n();
  const [reg, setReg] = useState<RegistrationSettings | null>(null);
  const [cap, setCap] = useState<CaptchaSettings | null>(null);
  const [whitelist, setWhitelist] = useState("");

  useEffect(() => {
    api.get<RegistrationSettings>("/admin/settings/registration").then((r) => {
      setReg(r);
      setWhitelist((r.domain_whitelist ?? []).join(", "));
    }).catch((e) => {
      // 加载失败(如无权限)不展示假配置,保持 null 由界面提示不可用
      if (e instanceof Error && e.message) toast(e.message);
    });
    api.get<CaptchaSettings>("/admin/settings/captcha").then(setCap).catch(() => toast(t("common.request_failed")));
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
            disabled={!reg}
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
            disabled={!reg}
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
            disabled={!reg}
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
            <Button variant="outline" size="sm" className="shrink-0" onClick={saveWhitelist}>
              {t("common.confirm")}
            </Button>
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
            disabled={!cap}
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
            disabled={!cap}
            onChange={(v) => void saveCap({ ...cap!, register_enabled: v })}
          />
        </div>
      </Card>
    </div>
  );
}
