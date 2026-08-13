import { useCallback, useEffect, useMemo, useState } from "react";
import { CheckSquare, Plus, Trash2, ListTodo, Pin, PinOff, Pencil, Bell, CalendarDays, Inbox, Flag } from "lucide-react";
import { api } from "@/api/client";
import { Button, Input, Select, SlidePanel, EmptyState, toast, cn } from "@/components/ui";
import { useI18n } from "@/i18n";

interface Task {
  id: number;
  title: string;
  description: string;
  due_at: string | null;
  remind_at: string | null;
  priority: number; // 0=普通 1=重要 2=紧急
  done: boolean;
  mail_ref: number;
  pinned: boolean;
}

// 左栏视图键
type ViewKey = "today" | "week" | "all" | "done";

// datetime-local 值 <-> ISO
function toLocalInput(iso: string | null): string {
  if (!iso) return "";
  const d = new Date(iso);
  const p = (n: number) => String(n).padStart(2, "0");
  return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())}T${p(d.getHours())}:${p(d.getMinutes())}`;
}

// Tasks 整页(对标网易邮箱大师待办):左视图树 + 中任务列表 + 右滑出编辑面板。
// 邮件详情「设为待办」创建的任务带 mail_ref 并自动置顶。
export default function Tasks({ onOpenMail }: { onOpenMail?: (mailId: number) => void }) {
  const { t, lang } = useI18n();
  const locale = lang === "zh" ? "zh-CN" : "en-US";
  const [items, setItems] = useState<Task[]>([]);
  const [view, setView] = useState<ViewKey>("today");
  const [panelOpen, setPanelOpen] = useState(false);
  const [editing, setEditing] = useState<Task | null>(null);
  const [form, setForm] = useState({ title: "", description: "", due: "", remind: "", priority: 0 });
  // 待办偏好(设置中心):默认时长与默认提醒提前量
  const [prefs, setPrefs] = useState({ duration: 60, remind: 10 });

  const load = useCallback(async () => {
    // GET /tasks 返回裸数组(writeList),不是 {items:[]} 包裹
    const r = await api.get<Task[]>("/tasks?all=1");
    setItems(r ?? []);
  }, []);

  useEffect(() => {
    api
      .get<{ task_duration_minutes?: number; task_remind_minutes?: number }>("/prefs")
      .then((p) => setPrefs({ duration: p?.task_duration_minutes ?? 60, remind: p?.task_remind_minutes ?? 10 }))
      .catch(() => {});
    load().catch(() => toast(t("tasks.load_err")));
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  function fail(e: unknown) {
    toast(e instanceof Error ? e.message : t("settings.save_failed"));
  }

  // 新建:按偏好预填截止时间与提醒时间
  function startCreate() {
    const due = new Date(Date.now() + prefs.duration * 60000);
    const remind = prefs.remind > 0 ? new Date(due.getTime() - prefs.remind * 60000) : null;
    setEditing(null);
    setForm({
      title: "",
      description: "",
      due: toLocalInput(due.toISOString()),
      remind: remind ? toLocalInput(remind.toISOString()) : "",
      priority: 0,
    });
    setPanelOpen(true);
  }

  function startEdit(task: Task) {
    setEditing(task);
    setForm({
      title: task.title,
      description: task.description ?? "",
      due: toLocalInput(task.due_at),
      remind: toLocalInput(task.remind_at),
      priority: task.priority ?? 0,
    });
    setPanelOpen(true);
  }

  async function submit() {
    if (!form.title.trim()) return;
    const body = {
      title: form.title.trim(),
      description: form.description,
      due_at: form.due ? new Date(form.due).toISOString() : "",
      remind_at: form.remind ? new Date(form.remind).toISOString() : "",
      priority: form.priority,
    };
    try {
      if (editing) await api.patch(`/tasks/${editing.id}`, { ...body, done: editing.done });
      else await api.post("/tasks", body);
      setPanelOpen(false);
      await load();
    } catch (e) {
      fail(e);
    }
  }

  async function toggle(task: Task) {
    try {
      await api.post(`/tasks/${task.id}/toggle`, { done: !task.done });
      await load();
    } catch (e) {
      fail(e);
    }
  }

  async function togglePin(task: Task) {
    try {
      await api.post(`/tasks/${task.id}/toggle`, { pinned: !task.pinned });
      await load();
    } catch (e) {
      fail(e);
    }
  }

  async function remove(task: Task) {
    try {
      await api.del(`/tasks/${task.id}`);
      await load();
    } catch (e) {
      fail(e);
    }
  }

  // 视图过滤:今天 / 最近 7 天 / 全部未完成 / 已完成
  const endOfToday = useMemo(() => {
    const d = new Date();
    d.setHours(23, 59, 59, 999);
    return d.getTime();
  }, []);
  const endOfWeek = endOfToday + 6 * 86400000;

  const counts = useMemo(() => {
    const open = items.filter((x) => !x.done);
    const dueBy = (ts: number) => open.filter((x) => x.due_at && new Date(x.due_at).getTime() <= ts).length;
    return {
      today: dueBy(endOfToday),
      week: dueBy(endOfWeek),
      all: open.length,
      done: items.filter((x) => x.done).length,
    };
  }, [items, endOfToday, endOfWeek]);

  const visible = useMemo(() => {
    if (view === "done") return items.filter((x) => x.done);
    const open = items.filter((x) => !x.done);
    if (view === "all") return open;
    const limit = view === "today" ? endOfToday : endOfWeek;
    return open.filter((x) => x.due_at && new Date(x.due_at).getTime() <= limit);
  }, [items, view, endOfToday, endOfWeek]);

  const navItems: { key: ViewKey; label: string; icon: React.ReactNode; count: number }[] = [
    { key: "today", label: t("tasks.view_today"), icon: <CalendarDays className="size-3.5" />, count: counts.today },
    { key: "week", label: t("tasks.view_week"), icon: <CalendarDays className="size-3.5" />, count: counts.week },
    { key: "all", label: t("tasks.view_all"), icon: <Inbox className="size-3.5" />, count: counts.all },
    { key: "done", label: t("tasks.view_done"), icon: <CheckSquare className="size-3.5" />, count: counts.done },
  ];

  const PRIORITY_LABEL = [t("tasks.p_normal"), t("tasks.p_high"), t("tasks.p_urgent")];

  function dueText(task: Task): string {
    if (!task.due_at) return t("tasks.no_due");
    const d = new Date(task.due_at);
    const s = d.toLocaleString(locale, { month: "numeric", day: "numeric", hour: "2-digit", minute: "2-digit" });
    return d.getTime() < Date.now() && !task.done ? `${s} (${t("tasks.overdue")})` : s;
  }

  return (
    <div className="flex h-full">
      {/* 左:视图树 */}
      <div className="flex w-52 shrink-0 flex-col border-r border-ink-700 bg-ink-900">
        <div className="flex h-11 shrink-0 items-center gap-2 border-b border-ink-700 px-3">
          <ListTodo className="size-4 text-accent-400" />
          <span className="text-[13px] font-semibold text-ink-100">{t("tasks.title")}</span>
        </div>
        <div className="flex-1 space-y-0.5 overflow-y-auto p-2">
          {navItems.map((n) => (
            <button
              key={n.key}
              onClick={() => setView(n.key)}
              className={cn(
                "flex w-full items-center gap-2 rounded-lg px-2.5 py-1.5 text-xs transition-colors cursor-pointer",
                view === n.key ? "bg-ink-800 font-medium text-ink-100" : "text-ink-300 hover:bg-ink-850 hover:text-ink-100"
              )}
            >
              <span className="text-ink-400">{n.icon}</span>
              <span className="flex-1 truncate text-left">{n.label}</span>
              <span className="text-[10px] text-ink-500">{n.count}</span>
            </button>
          ))}
        </div>
      </div>

      {/* 中:工具栏 + 列表 */}
      <div className="flex min-w-0 flex-1 flex-col">
        <div className="flex h-11 shrink-0 items-center gap-2 border-b border-ink-700 bg-ink-900 px-4">
          <span className="text-[13px] font-semibold text-ink-100">
            {navItems.find((n) => n.key === view)?.label}
          </span>
          <div className="flex-1" />
          <Button size="sm" onClick={startCreate}>
            <Plus className="size-3.5" /> {t("tasks.new")}
          </Button>
        </div>

        <div className="flex-1 overflow-y-auto p-5">
          {visible.length === 0 ? (
            <EmptyState icon={<CheckSquare className="size-10" />} title={t("tasks.empty")} />
          ) : (
            <div className="mx-auto max-w-3xl space-y-1.5">
              {visible.map((task) => (
                <div
                  key={task.id}
                  className={cn(
                    "flex items-center gap-3 rounded-card border border-ink-700 bg-ink-900 px-4 py-2.5",
                    task.done && "opacity-50"
                  )}
                >
                  <button
                    onClick={() => void toggle(task)}
                    className={cn(
                      "flex size-5 shrink-0 items-center justify-center rounded border transition-colors cursor-pointer",
                      task.done ? "border-accent-500 bg-accent-500 text-on-accent" : "border-ink-600 text-transparent hover:border-accent-500"
                    )}
                    title={task.done ? t("tasks.undo") : t("tasks.done")}
                  >
                    <CheckSquare className="size-3.5" />
                  </button>
                  <div className="min-w-0 flex-1">
                    <div className="flex items-center gap-1.5">
                      {task.priority > 0 && (
                        <span
                          className={cn("inline-flex items-center gap-1 text-[10px]", task.priority === 2 ? "text-danger" : "text-ink-300")}
                          title={PRIORITY_LABEL[task.priority]}
                        >
                          <Flag className="size-3" />
                          {PRIORITY_LABEL[task.priority]}
                        </span>
                      )}
                      <span className={cn("min-w-0 flex-1 truncate text-[13px] text-ink-100", task.done && "line-through")}>
                        {task.title}
                      </span>
                    </div>
                    <div className="flex items-center gap-2 text-[11px] text-ink-400">
                      <span>{dueText(task)}</span>
                      {task.remind_at && (
                        <span className="inline-flex items-center gap-0.5">
                          <Bell className="size-3" />
                          {new Date(task.remind_at).toLocaleString(locale, { month: "numeric", day: "numeric", hour: "2-digit", minute: "2-digit" })}
                        </span>
                      )}
                      {task.description && <span className="min-w-0 truncate">· {task.description}</span>}
                    </div>
                  </div>
                  {task.mail_ref > 0 && onOpenMail && (
                    <button
                      onClick={() => onOpenMail(task.mail_ref)}
                      title={t("tasks.open_mail")}
                      className="rounded p-1 text-ink-400 hover:bg-ink-850 hover:text-ink-100 cursor-pointer"
                    >
                      <ListTodo className="size-3.5" />
                    </button>
                  )}
                  <button
                    onClick={() => void togglePin(task)}
                    title={task.pinned ? t("tasks.unpin") : t("tasks.pin")}
                    className={cn("rounded p-1 cursor-pointer hover:bg-ink-850", task.pinned ? "text-accent-400" : "text-ink-400 hover:text-ink-100")}
                  >
                    {task.pinned ? <PinOff className="size-3.5" /> : <Pin className="size-3.5" />}
                  </button>
                  <button onClick={() => startEdit(task)} title={t("contacts.edit")} className="rounded p-1 text-ink-400 hover:bg-ink-850 hover:text-ink-100 cursor-pointer">
                    <Pencil className="size-3.5" />
                  </button>
                  <button onClick={() => void remove(task)} title={t("common.delete")} className="rounded p-1 text-ink-400 hover:bg-ink-850 hover:text-danger cursor-pointer">
                    <Trash2 className="size-3.5" />
                  </button>
                </div>
              ))}
            </div>
          )}
        </div>
      </div>

      {panelOpen && (
        <SlidePanel
          title={editing ? t("tasks.edit") : t("tasks.new")}
          onClose={() => setPanelOpen(false)}
          footer={
            <div className="flex justify-end gap-2">
              <Button variant="outline" size="sm" onClick={() => setPanelOpen(false)}>{t("common.cancel")}</Button>
              <Button size="sm" onClick={submit} disabled={!form.title.trim()}>{t("common.confirm")}</Button>
            </div>
          }
        >
          <div className="space-y-3">
            <div>
              <label className="mb-1.5 block text-xs font-medium text-ink-300">{t("tasks.title_ph")}</label>
              <Input value={form.title} onChange={(e) => setForm({ ...form, title: e.target.value })} autoFocus />
            </div>
            <div>
              <label className="mb-1.5 block text-xs font-medium text-ink-300">{t("tasks.desc_ph")}</label>
              <textarea
                value={form.description}
                onChange={(e) => setForm({ ...form, description: e.target.value })}
                rows={3}
                className="w-full rounded-lg border border-ink-700 bg-ink-950 px-3 py-2 text-[13px] text-ink-100 outline-none transition-colors focus:border-accent-500"
              />
            </div>
            <div>
              <label className="mb-1.5 block text-xs font-medium text-ink-300">{t("tasks.due_ph")}</label>
              <Input type="datetime-local" value={form.due} onChange={(e) => setForm({ ...form, due: e.target.value })} className="text-xs" />
            </div>
            <div>
              <label className="mb-1.5 block text-xs font-medium text-ink-300">{t("tasks.remind_ph")}</label>
              <Input type="datetime-local" value={form.remind} onChange={(e) => setForm({ ...form, remind: e.target.value })} className="text-xs" />
            </div>
            <div>
              <label className="mb-1.5 block text-xs font-medium text-ink-300">{t("tasks.priority")}</label>
              <Select
                value={String(form.priority)}
                onChange={(e) => setForm({ ...form, priority: Number(e.target.value) })}
                className="w-full text-xs"
              >
                <option value="0">{t("tasks.p_normal")}</option>
                <option value="1">{t("tasks.p_high")}</option>
                <option value="2">{t("tasks.p_urgent")}</option>
              </Select>
            </div>
          </div>
        </SlidePanel>
      )}
    </div>
  );
}
