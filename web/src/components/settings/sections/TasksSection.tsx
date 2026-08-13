import { useEffect, useState } from "react";
import { api } from "@/api/client";
import { Card, Select, Switch, toast } from "@/components/ui";
import { useI18n } from "@/i18n";
import type { SetSave } from "./MailReadSection";

// ---- 待办设置:默认提醒/时长/周数/周起始日(对标网易「待办」设置) ----
export default function TasksPage({ setSave }: { setSave: SetSave }) {
  const { t } = useI18n();
  const [prefs, setPrefs] = useState({
    task_remind_minutes: 10,
    task_duration_minutes: 60,
    task_show_weeks: false,
    task_week_start: "mon",
  });

  useEffect(() => {
    api
      .get<Partial<typeof prefs>>("/prefs")
      .then((p) => {
        setPrefs({
          task_remind_minutes: p.task_remind_minutes ?? 10,
          task_duration_minutes: p.task_duration_minutes ?? 60,
          task_show_weeks: !!p.task_show_weeks,
          task_week_start: p.task_week_start ?? "mon",
        });
      })
      .catch(() => toast(t("settings.load_err")));
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  // 注册保存到底部操作栏(全量合并,避免覆盖其他偏好)
  useEffect(() => {
    setSave(async () => {
      const current = await api.get<Record<string, unknown>>("/prefs");
      await api.put("/prefs", { ...current, ...prefs });
    });
    return () => setSave(null);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [prefs]);

  return (
    <>
      <Card>
        <div className="text-sm font-semibold text-ink-100">{t("tasks.default_remind")}</div>
        <div className="mt-3">
          <Select
            value={String(prefs.task_remind_minutes)}
            onChange={(e) => setPrefs({ ...prefs, task_remind_minutes: Number(e.target.value) })}
          >
            <option value="0">{t("tasks.remind_none")}</option>
            <option value="10">{t("tasks.remind_10")}</option>
            <option value="30">{t("tasks.remind_30")}</option>
            <option value="60">{t("tasks.remind_60")}</option>
          </Select>
        </div>
      </Card>

      <Card>
        <div className="text-sm font-semibold text-ink-100">{t("tasks.default_duration")}</div>
        <div className="mt-3">
          <Select
            value={String(prefs.task_duration_minutes)}
            onChange={(e) => setPrefs({ ...prefs, task_duration_minutes: Number(e.target.value) })}
          >
            <option value="60">{t("tasks.dur_1")}</option>
            <option value="120">{t("tasks.dur_2")}</option>
            <option value="240">{t("tasks.dur_4")}</option>
            <option value="480">{t("tasks.dur_8")}</option>
          </Select>
        </div>
      </Card>

      <Card>
        <div className="flex items-center justify-between">
          <div className="text-sm font-semibold text-ink-100">{t("tasks.show_weeks")}</div>
          <Switch checked={prefs.task_show_weeks} onChange={(v) => setPrefs({ ...prefs, task_show_weeks: v })} />
        </div>
        <div className="mt-4 border-t border-ink-700 pt-3">
          <div className="text-sm font-semibold text-ink-100">{t("tasks.week_start")}</div>
          <div className="mt-3">
            <Select value={prefs.task_week_start} onChange={(e) => setPrefs({ ...prefs, task_week_start: e.target.value })}>
              <option value="mon">{t("tasks.week_mon")}</option>
              <option value="sun">{t("tasks.week_sun")}</option>
            </Select>
          </div>
        </div>
      </Card>
    </>
  );
}
