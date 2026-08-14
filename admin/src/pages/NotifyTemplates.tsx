import { useCallback, useEffect, useState } from "react";
import { Eye, RotateCcw, Save } from "lucide-react";
import { api } from "@/api/client";
import { useAuthStore } from "@/store/auth";
import { Button, Card, FieldRow, Input, Select, Textarea, toast, ConfirmModal, PageHeader } from "@/components/ui";
import { useI18n } from "@/i18n";

interface EventMeta {
  event: string;
  name_zh: string;
  name_en: string;
  desc_zh: string;
  desc_en: string;
  tags_zh: string[];
  tags_en: string[];
}

interface TemplateView {
  event: string;
  language: string;
  subject: string;
  html: string;
  is_custom: boolean;
  default_subject: string;
  default_html: string;
}

// 预览用示例变量(替换 {{var}})
function sampleVars(lang: string): Record<string, string> {
  return {
    site_name: "MawtEmail",
    email: "user@example.com",
    reset_link: "https://example.com/reset-password?token=AbCdEf123456",
    login_url: "https://example.com/login",
    code: "428913",
    expire: lang === "en" ? "1 hour" : "1 小时",
  };
}

function fillVars(tpl: string, vars: Record<string, string>): string {
  let out = tpl;
  for (const [k, v] of Object.entries(vars)) out = out.replaceAll(`{{${k}}}`, v);
  return out;
}

// NotifyTemplates:邮件模板 = 按事件和语言自定义通知邮件主题与 HTML 内容,
// 含实时预览、保存模板、恢复官方模板。
export default function NotifyTemplates() {
  const { t, lang } = useI18n();
  // 写权限裁剪:仅 system.write 可见/可操作(与后端校验一致)
  const authUser = useAuthStore((s) => s.user);
  const perms = useAuthStore((s) => s.permissions);
  const canWrite = authUser?.is_admin || perms.includes("system.write");
  const [events, setEvents] = useState<EventMeta[]>([]);
  const [event, setEvent] = useState("password_reset");
  const [language, setLanguage] = useState<"zh" | "en">("zh");
  const [view, setView] = useState<TemplateView | null>(null);
  const [subject, setSubject] = useState("");
  const [html, setHtml] = useState("");
  const [preview, setPreview] = useState("");
  const [confirmRestore, setConfirmRestore] = useState(false);

  useEffect(() => {
    api.get<EventMeta[]>("/admin/notify-events").then((es) => setEvents(es ?? [])).catch(() => {});
  }, []);

  const load = useCallback(() => {
    api
      .get<TemplateView>(`/admin/notify-templates?event=${event}&language=${language}`)
      .then((v) => {
        setView(v);
        setSubject(v.subject);
        setHtml(v.html);
        setPreview(fillVars(v.html, sampleVars(language)));
      })
      .catch((e) => toast(e instanceof Error ? e.message : "load failed"));
  }, [event, language]);

  useEffect(() => {
    load();
  }, [load]);

  const meta = events.find((e) => e.event === event);

  async function save() {
    try {
      await api.put("/admin/notify-templates", { event, language, subject, html });
      toast(t("common.saved"));
      load();
    } catch (e) {
      toast(e instanceof Error ? e.message : t("common.save_failed"));
    }
  }

  async function restore() {
    try {
      await api.post("/admin/notify-templates/restore", { event, language });
      toast(t("tpl.restored"));
      load();
    } catch (e) {
      toast(e instanceof Error ? e.message : t("common.save_failed"));
    }
  }

  const previewDoc = preview;

  return (
    <div className="space-y-5">
      <PageHeader
        title={t("tpl.title")}
        desc={t("tpl.desc")}
        actions={
          <>
            <Button variant="outline" size="sm" onClick={() => setPreview(fillVars(html, sampleVars(language)))}>
              <Eye className="size-3.5" /> {t("tpl.preview")}
            </Button>
            {canWrite && (
              <>
                <Button variant="outline" size="sm" onClick={() => setConfirmRestore(true)}>
                  <RotateCcw className="size-3.5" /> {t("tpl.restore")}
                </Button>
                <Button size="sm" onClick={save}>
                  <Save className="size-3.5" /> {t("tpl.save")}
                </Button>
              </>
            )}
          </>
        }
      />

      {/* 事件 / 语言 选择 */}
      <div className="grid grid-cols-2 gap-4">
        <FieldRow label={t("tpl.event")}>
          <Select value={event} onChange={(e) => setEvent(e.target.value)}>
            {events.map((e) => (
              <option key={e.event} value={e.event}>
                {lang === "zh" ? e.name_zh : e.name_en}
              </option>
            ))}
          </Select>
        </FieldRow>
        <FieldRow label={t("tpl.language")}>
          <Select value={language} onChange={(e) => setLanguage(e.target.value as "zh" | "en")}>
            <option value="zh">{t("tpl.lang_zh")}</option>
            <option value="en">{t("tpl.lang_en")}</option>
          </Select>
        </FieldRow>
      </div>

      {/* 事件说明卡 */}
      {meta && (
        <Card className="!bg-ink-850/40">
          <div className="flex flex-wrap items-center gap-2">
            <span className="text-sm font-semibold text-ink-100">
              {lang === "zh" ? meta.name_zh : meta.name_en}
            </span>
            {(lang === "zh" ? meta.tags_zh : meta.tags_en).map((tag) => (
              <span key={tag} className="rounded-full bg-ink-800 px-2 py-0.5 text-[10px] text-ink-300">
                {tag}
              </span>
            ))}
            {view?.is_custom && (
              <span className="rounded-full bg-accent-500/15 px-2 py-0.5 text-[10px] text-accent-400">
                {t("tpl.custom_badge")}
              </span>
            )}
          </div>
          <p className="mt-2 text-xs text-ink-300">{lang === "zh" ? meta.desc_zh : meta.desc_en}</p>
          <p className="mt-1 text-[11px] text-ink-500">{lang === "zh" ? meta.desc_en : meta.desc_zh}</p>
        </Card>
      )}

      <div className="grid grid-cols-1 gap-5 lg:grid-cols-2">
        {/* 编辑区 */}
        <div className="space-y-4">
          <FieldRow label={t("tpl.subject")} hint={t("tpl.vars_hint")}>
            <Input value={subject} onChange={(e) => setSubject(e.target.value)} />
          </FieldRow>
          <FieldRow label={t("tpl.html")}>
            <Textarea value={html} onChange={(e) => setHtml(e.target.value)} rows={22} spellCheck={false} className="font-mono text-[11px] leading-relaxed" />
          </FieldRow>
        </div>
        {/* 实时预览 */}
        <div>
          <div className="mb-1.5 text-xs font-medium text-ink-300">{t("tpl.live_preview")}</div>
          <div className="mb-1 truncate text-[11px] text-ink-500">{fillVars(subject, sampleVars(language))}</div>
          <div className="overflow-hidden rounded-lg border border-ink-700 bg-white">
            <iframe title="preview" sandbox="" srcDoc={previewDoc} className="h-[560px] w-full" />
          </div>
        </div>
      </div>

      {confirmRestore && (
        <ConfirmModal
          title={t("tpl.restore")}
          message={t("tpl.restore_confirm")}
          confirmLabel={t("common.confirm")}
          cancelLabel={t("common.cancel")}
          onConfirm={() => void restore()}
          onClose={() => setConfirmRestore(false)}
        />
      )}
    </div>
  );
}
