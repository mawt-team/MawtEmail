import { useEffect, useState } from "react";
import { Plus, Trash2 } from "lucide-react";
import { api } from "@/api/client";
import { Button, Card, Input, Switch, Textarea, Select, toast } from "@/components/ui";
import { useI18n } from "@/i18n";

// SetSave 把分类页的保存函数注册到底部固定操作栏(保存按钮唯一位置)。
export type SetSave = (fn: (() => Promise<void>) | null) => void;

interface Prefs {
  auto_reply_enabled: boolean;
  auto_reply_subject: string;
  auto_reply_body: string;
  forward_enabled: boolean;
  forward_address: string;
  archive_enabled: boolean;
  archive_days: number;
}
interface Filter { id: number; field: string; pattern: string; action: string; folder: string; value: string }

// ---- 自动化:自动回复/转发/过滤规则;保存注册到底部操作栏 ----
export default function AutomationPage({ setSave }: { setSave: SetSave }) {
  const { t } = useI18n();
  const [prefs, setPrefs] = useState<Prefs>({ auto_reply_enabled: false, auto_reply_subject: "", auto_reply_body: "", forward_enabled: false, forward_address: "", archive_enabled: false, archive_days: 30 });
  const [filters, setFilters] = useState<Filter[]>([]);
  const [newFilter, setNewFilter] = useState({ field: "from", pattern: "", action: "star", folder: "", value: "" });

  const [filterLimits, setFilterLimits] = useState<{ max_filter_rules: number; filter_count: number }>({ max_filter_rules: 0, filter_count: 0 });

  async function load() {
    const [p, fs] = await Promise.all([api.get<Prefs>("/prefs"), api.get<Filter[]>("/filters")]);
    setPrefs({
      auto_reply_enabled: p.auto_reply_enabled ?? false,
      auto_reply_subject: p.auto_reply_subject ?? "",
      auto_reply_body: p.auto_reply_body ?? "",
      forward_enabled: p.forward_enabled ?? false,
      forward_address: p.forward_address ?? "",
      archive_enabled: p.archive_enabled ?? false,
      archive_days: p.archive_days ?? 30,
    });
    setFilters(fs ?? []);
    try {
      const lim = await api.get<{ max_filter_rules: number; filter_count: number }>("/limits");
      setFilterLimits({ max_filter_rules: lim?.max_filter_rules ?? 0, filter_count: lim?.filter_count ?? 0 });
    } catch { /* ignore */ }
  }
  useEffect(() => {
    load().catch(() => toast(t("settings.load_err")));
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  // 注册保存到底部操作栏(先 GET 现有偏好再合并,避免覆盖其他设置)
  useEffect(() => {
    setSave(async () => {
      const current = await api.get<Record<string, unknown>>("/prefs");
      await api.put("/prefs", { ...current, ...prefs });
    });
    return () => setSave(null);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [prefs]);

  const FIELD_LABEL: Record<string, string> = {
    from: t("automation.from"), subject: t("automation.subject"), to: t("automation.to"),
    cc: t("automation.cc"), bcc: t("automation.bcc"), size_larger: t("automation.size_larger"),
  };
  const ACTION_LABEL: Record<string, string> = {
    read: t("automation.act_read"), star: t("automation.act_star"), trash: t("automation.act_trash"),
    move: t("automation.act_move"), label: t("automation.act_label"), snooze: t("automation.act_snooze"),
  };

  return (
    <>
      <Card>
        <div className="flex items-center justify-between">
          <div className="text-sm font-semibold text-ink-100">{t("automation.auto_reply")}</div>
          <Switch checked={prefs.auto_reply_enabled} onChange={(v) => setPrefs({ ...prefs, auto_reply_enabled: v })} />
        </div>
        {prefs.auto_reply_enabled && (
          <div className="mt-3 space-y-2">
            <Input placeholder={t("automation.reply_subject")} value={prefs.auto_reply_subject} onChange={(e) => setPrefs({ ...prefs, auto_reply_subject: e.target.value })} />
            <Textarea rows={3} placeholder={t("automation.reply_body")} value={prefs.auto_reply_body} onChange={(e) => setPrefs({ ...prefs, auto_reply_body: e.target.value })} />
          </div>
        )}
      </Card>

      <Card>
        <div className="flex items-center justify-between">
          <div className="text-sm font-semibold text-ink-100">{t("automation.forward")}</div>
          <Switch checked={prefs.forward_enabled} onChange={(v) => setPrefs({ ...prefs, forward_enabled: v })} />
        </div>
        {prefs.forward_enabled && (
          <Input className="mt-3" placeholder={t("automation.forward_ph")} value={prefs.forward_address} onChange={(e) => setPrefs({ ...prefs, forward_address: e.target.value })} />
        )}
      </Card>

      <Card>
        <div className="flex items-center justify-between">
          <div>
            <div className="text-sm font-semibold text-ink-100">{t("automation.archive")}</div>
            <div className="mt-0.5 text-[11px] text-ink-500">{t("automation.archive_hint")}</div>
          </div>
          <Switch checked={prefs.archive_enabled} onChange={(v) => setPrefs({ ...prefs, archive_enabled: v })} />
        </div>
        {prefs.archive_enabled && (
          <div className="mt-3 flex items-center gap-2">
            <span className="text-[13px] text-ink-300">{t("automation.archive_days")}</span>
            <Input
              type="number"
              min={1}
              max={3650}
              value={String(prefs.archive_days)}
              onChange={(e) => setPrefs({ ...prefs, archive_days: Math.max(1, Number(e.target.value) || 1) })}
              className="max-w-24"
            />
          </div>
        )}
      </Card>

      <Card>
        <div className="flex items-center justify-between">
          <div className="text-sm font-semibold text-ink-100">{t("automation.filters")}</div>
          {filterLimits.max_filter_rules > 0 && (
            <span className={`text-xs ${filters.length >= filterLimits.max_filter_rules ? "text-danger" : "text-ink-400"}`}>
              {filters.length} / {filterLimits.max_filter_rules}
            </span>
          )}
        </div>
        <div className="mt-3 space-y-1.5">
          {filters.map((f) => (
            <div key={f.id} className="flex items-center gap-2 rounded-lg border border-ink-700 bg-ink-850 px-3 py-2 text-xs text-ink-200">
              <span className="text-ink-400">{FIELD_LABEL[f.field]}</span>
              <span>{t("automation.contains")} “{f.pattern}”</span>
              <span className="text-accent-400">→ {ACTION_LABEL[f.action]} {f.action === "move" && f.folder ? `(${f.folder})` : f.action === "label" && f.value ? `(#${f.value})` : f.action === "snooze" && f.value ? `(${f.value}min)` : ""}</span>
              <button
                className="ml-auto text-danger hover:opacity-70 cursor-pointer"
                onClick={async () => { try { await api.del(`/filters/${f.id}`); await load(); } catch { toast(t("settings.save_failed")); } }}
              >
                <Trash2 className="size-3.5" />
              </button>
            </div>
          ))}
        </div>
        <div className="mt-3 flex flex-wrap gap-2">
          <Select value={newFilter.field} onChange={(e) => setNewFilter({ ...newFilter, field: e.target.value })}>
            <option value="from">{t("automation.from")}</option>
            <option value="subject">{t("automation.subject")}</option>
            <option value="to">{t("automation.to")}</option>
            <option value="cc">{t("automation.cc")}</option>
            <option value="bcc">{t("automation.bcc")}</option>
            <option value="size_larger">{t("automation.size_larger")}</option>
          </Select>
          <Input placeholder={t("automation.contains")} value={newFilter.pattern} onChange={(e) => setNewFilter({ ...newFilter, pattern: e.target.value })} className="max-w-40" />
          <Select value={newFilter.action} onChange={(e) => setNewFilter({ ...newFilter, action: e.target.value })}>
            <option value="star">{t("automation.act_star")}</option>
            <option value="read">{t("automation.act_read")}</option>
            <option value="trash">{t("automation.act_trash")}</option>
            <option value="move">{t("automation.act_move")}</option>
            <option value="label">{t("automation.act_label")}</option>
            <option value="snooze">{t("automation.act_snooze")}</option>
          </Select>
          {newFilter.action === "move" && (
            <Input
              placeholder={t("automation.folder_ph")}
              value={newFilter.folder}
              onChange={(e) => setNewFilter({ ...newFilter, folder: e.target.value.trim().toLowerCase() })}
              className="max-w-32"
            />
          )}
          {newFilter.action === "label" && (
            <Input
              placeholder={t("automation.label_ph")}
              value={newFilter.value}
              onChange={(e) => setNewFilter({ ...newFilter, value: e.target.value.trim() })}
              className="max-w-32"
            />
          )}
          {newFilter.action === "snooze" && (
            <Input
              placeholder={t("automation.snooze_ph")}
              value={newFilter.value}
              onChange={(e) => setNewFilter({ ...newFilter, value: e.target.value.trim() })}
              className="max-w-32"
            />
          )}
          <Button
            size="sm"
            onClick={async () => {
              if (!newFilter.pattern) return;
              if (newFilter.action === "move" && !newFilter.folder) {
                toast(t("automation.folder_required"));
                return;
              }
              if ((newFilter.action === "label" || newFilter.action === "snooze") && !newFilter.value) {
                toast(t("automation.value_required"));
                return;
              }
              try { await api.post("/filters", newFilter); setNewFilter({ ...newFilter, pattern: "", value: "" }); await load(); } catch { toast(t("settings.save_failed")); }
            }}
          >
            <Plus className="size-3.5" /> {t("common.add")}
          </Button>
        </div>
      </Card>
    </>
  );
}
