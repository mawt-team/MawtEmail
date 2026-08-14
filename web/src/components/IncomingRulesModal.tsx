import { useEffect, useState } from "react";
import { X, Plus, Trash2, GripVertical } from "lucide-react";
import { api, type MailLabel } from "@/api/client";
import { Button, ConfirmModal, Input, Select, Switch, toast, cn } from "@/components/ui";
import { useI18n } from "@/i18n";
import { useDragResize } from "@/lib/useDragResize";
import { useModalBack } from "@/lib/useModalBack";

interface FilterRule {
  id: number;
  field: string;
  pattern: string;
  action: string;
  folder: string;
  value: string;
  active: boolean;
}

// ---- 来信自动分类规则弹窗(对标网易邮箱大师「来信自动分类」) ----
export default function IncomingRulesModal({
  onClose,
  labels,
  accountKey = "local",
}: {
  onClose: () => void;
  labels: MailLabel[];
  accountKey?: string;
}) {
  const { t } = useI18n();
  const dlg = useDragResize({ minW: 720, minH: 520 });
  useModalBack(onClose);

  const [rules, setRules] = useState<FilterRule[]>([]);
  const [delId, setDelId] = useState<number | null>(null);
  const [showForm, setShowForm] = useState(false);
  const [form, setForm] = useState({
    field: "from" as string,
    pattern: "",
    action: "star" as string,
    folder: "",
    value: "",
    applyHistory: false,
  });

  const accountIDParam = `account_id=${encodeURIComponent(accountKey)}`;

  async function load() {
    try {
      const list = await api.get<FilterRule[]>(`/filters?${accountIDParam}`);
      setRules(list ?? []);
    } catch {
      toast(t("settings.load_err"));
    }
  }

  useEffect(() => {
    load();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  function resetForm() {
    setForm({ field: "from", pattern: "", action: "star", folder: "", value: "", applyHistory: false });
  }

  async function submit() {
    if (!form.pattern.trim()) {
      toast(t("automation.value_required"));
      return;
    }
    if (form.action === "move" && !form.folder.trim()) {
      toast(t("automation.folder_required"));
      return;
    }
    if ((form.action === "label" || form.action === "snooze") && !form.value.trim()) {
      toast(t("automation.value_required"));
      return;
    }
    try {
      await api.post(`/filters?${accountIDParam}`, {
        field: form.field,
        pattern: form.pattern.trim(),
        action: form.action,
        folder: form.folder.trim(),
        value: form.value.trim(),
      });
      resetForm();
      setShowForm(false);
      await load();
      toast(t("settings.saved"));
    } catch (e) {
      toast(e instanceof Error ? e.message : t("settings.save_failed"));
    }
  }

  async function toggleRule(id: number, v: boolean) {
    try {
      await api.patch(`/filters/${id}`, { active: v });
      await load();
    } catch {
      toast(t("settings.save_failed"));
    }
  }

  async function doRemove(id: number) {
    try {
      await api.del(`/filters/${id}`);
      await load();
      toast(t("settings.saved"));
    } catch {
      toast(t("settings.save_failed"));
    }
  }

  const FIELD_LABEL: Record<string, string> = {
    from: t("automation.from"),
    subject: t("automation.subject"),
    to: t("automation.to"),
    cc: t("automation.cc"),
    bcc: t("automation.bcc"),
  };

  const ACTION_LABEL: Record<string, string> = {
    star: t("automation.act_star"),
    read: t("automation.act_read"),
    trash: t("automation.act_trash"),
    move: t("automation.act_move"),
    label: t("automation.act_label"),
    snooze: t("automation.act_snooze"),
  };

  function ruleSummary(r: FilterRule) {
    let action = ACTION_LABEL[r.action] ?? r.action;
    if (r.action === "move" && r.folder) action += ` (${r.folder})`;
    if (r.action === "label") {
      const label = labels.find((l) => String(l.id) === r.value);
      action += label ? ` (${label.name})` : ` (#${r.value})`;
    }
    if (r.action === "snooze" && r.value) action += ` (${r.value}min)`;
    return `${FIELD_LABEL[r.field] ?? r.field} ${t("automation.contains")} “${r.pattern}” → ${action}`;
  }

  return (
    <div className="fixed inset-0 z-[60] flex items-center justify-center bg-black/50 p-6">
      <div
        ref={dlg.ref}
        className="relative flex max-h-[80vh] w-full max-w-3xl flex-col overflow-hidden rounded-card border border-ink-700 bg-ink-900 shadow-lg"
        style={dlg.style}
      >
        {/* 标题栏 */}
        <div
          {...dlg.handleProps}
          className={cn(dlg.handleProps.className, "flex h-11 shrink-0 items-center justify-between border-b border-ink-700 px-4")}
        >
          <span className="text-sm font-semibold text-ink-100">{t("income.title")}</span>
          <button onClick={onClose} className="rounded-lg p-1.5 text-ink-400 hover:bg-ink-850 hover:text-ink-100 cursor-pointer">
            <X className="size-4" />
          </button>
        </div>

        {/* 内容 */}
        <div className="flex min-h-0 flex-1 flex-col overflow-y-auto p-5">
          <p className="mb-3 text-[11px] text-ink-500">{t("income.hint")}</p>

          {/* 规则列表 */}
          <div className="mb-4 space-y-2">
            {rules.length === 0 && <p className="py-4 text-center text-xs text-ink-500">{t("income.empty")}</p>}
            {rules.map((r) => (
              <div
                key={r.id}
                className="flex items-center gap-2 rounded-lg border border-ink-700 bg-ink-850 px-3 py-2 text-xs"
              >
                <GripVertical className="size-3.5 shrink-0 text-ink-600" />
                <Switch checked={r.active} onChange={(v) => toggleRule(r.id, v)} />
                <span className="min-w-0 flex-1 truncate text-ink-200" title={ruleSummary(r)}>
                  {ruleSummary(r)}
                </span>
                <button onClick={() => setDelId(r.id)} className="shrink-0 text-ink-400 hover:text-danger cursor-pointer" title={t("common.delete")}>
                  <Trash2 className="size-3.5" />
                </button>
              </div>
            ))}
          </div>

          {/* 新建规则表单 */}
          {showForm && (
            <div className="rounded-card border border-ink-700 bg-ink-850 p-4">
              <div className="mb-3 text-sm font-semibold text-ink-100">{t("income.form_title")}</div>
              <div className="space-y-3">
                {/* 条件 */}
                {[
                  { key: "from", label: t("income.from") },
                  { key: "subject", label: t("income.subject") },
                  { key: "to", label: t("income.to") },
                ].map(({ key, label }) => (
                  <div key={key} className="flex items-center gap-2">
                    <span className="w-16 shrink-0 text-xs text-ink-400">{label}</span>
                    <Select
                      value={form.field === key ? "contains" : ""}
                      onChange={(e) => {
                        if (e.target.value) setForm({ ...form, field: key });
                      }}
                      className="w-24 shrink-0 py-1.5 text-xs"
                    >
                      <option value="">{t("income.ignore")}</option>
                      <option value="contains">{t("automation.contains")}</option>
                    </Select>
                    <Input
                      value={form.field === key ? form.pattern : ""}
                      onChange={(e) => setForm({ ...form, field: key, pattern: e.target.value })}
                      placeholder={t("income.pattern_ph")}
                      className="flex-1 py-1.5 text-xs"
                    />
                  </div>
                ))}

                {/* 动作 */}
                <div className="border-t border-ink-700 pt-3">
                  <div className="mb-2 text-xs text-ink-400">{t("income.then")}</div>
                  <div className="space-y-2">
                    <label className="flex items-center gap-2 text-xs text-ink-200">
                      <input
                        type="radio"
                        name="rule-action"
                        checked={form.action === "label"}
                        onChange={() => setForm({ ...form, action: "label" })}
                        className="size-3.5 accent-accent-500"
                      />
                      <span className="w-16">{t("automation.act_label")}</span>
                      <Select
                        value={form.action === "label" ? form.value : ""}
                        onChange={(e) => setForm({ ...form, action: "label", value: e.target.value })}
                        className="w-40 py-1 text-xs"
                      >
                        <option value="">{t("income.choose_label")}</option>
                        {labels.map((l) => (
                          <option key={l.id} value={String(l.id)}>
                            {l.name}
                          </option>
                        ))}
                      </Select>
                    </label>
                    <label className="flex items-center gap-2 text-xs text-ink-200">
                      <input
                        type="radio"
                        name="rule-action"
                        checked={form.action === "move"}
                        onChange={() => setForm({ ...form, action: "move" })}
                        className="size-3.5 accent-accent-500"
                      />
                      <span className="w-16">{t("automation.act_move")}</span>
                      <Input
                        value={form.action === "move" ? form.folder : ""}
                        onChange={(e) => setForm({ ...form, action: "move", folder: e.target.value })}
                        placeholder={t("automation.folder_ph")}
                        className="w-40 py-1 text-xs"
                      />
                    </label>
                    <label className="flex items-center gap-2 text-xs text-ink-200">
                      <input
                        type="radio"
                        name="rule-action"
                        checked={form.action === "read"}
                        onChange={() => setForm({ ...form, action: "read" })}
                        className="size-3.5 accent-accent-500"
                      />
                      <span>{t("automation.act_read")}</span>
                    </label>
                    <label className="flex items-center gap-2 text-xs text-ink-200">
                      <input
                        type="radio"
                        name="rule-action"
                        checked={form.action === "star"}
                        onChange={() => setForm({ ...form, action: "star" })}
                        className="size-3.5 accent-accent-500"
                      />
                      <span>{t("automation.act_star")}</span>
                    </label>
                    <label className="flex items-center gap-2 text-xs text-ink-200">
                      <input
                        type="radio"
                        name="rule-action"
                        checked={form.action === "trash"}
                        onChange={() => setForm({ ...form, action: "trash" })}
                        className="size-3.5 accent-accent-500"
                      />
                      <span>{t("automation.act_trash")}</span>
                    </label>
                  </div>
                </div>

                {/* 操作按钮 */}
                <div className="flex justify-end gap-2 pt-2">
                  <Button variant="outline" size="sm" onClick={() => { resetForm(); setShowForm(false); }}>
                    {t("common.cancel")}
                  </Button>
                  <Button size="sm" onClick={() => void submit()}>
                    {t("common.add")}
                  </Button>
                </div>
              </div>
            </div>
          )}
        </div>

        {/* 底部 */}
        {!showForm && (
          <div className="flex shrink-0 justify-end border-t border-ink-700 px-5 py-3">
            <Button size="sm" onClick={() => setShowForm(true)}>
              <Plus className="size-3.5" /> {t("income.add")}
            </Button>
          </div>
        )}

        {/* 删除规则二次确认 */}
        {delId !== null && (
          <ConfirmModal
            title={t("common.delete")}
            message={t("common.confirm_delete")}
            confirmLabel={t("common.confirm")}
            cancelLabel={t("common.cancel")}
            onConfirm={() => {
              const id = delId;
              setDelId(null);
              void doRemove(id);
            }}
            onClose={() => setDelId(null)}
          />
        )}

        {dlg.handles}
      </div>
    </div>
  );
}
