import { useEffect, useMemo, useRef, useState } from "react";
import { Plus, RefreshCw, Trash2 } from "lucide-react";
import { api } from "@/api/client";
import { Button, Input, Switch, SlidePanel, toast, cn } from "@/components/ui";
import { useI18n } from "@/i18n";
import MiniCalendar from "./calendar/MiniCalendar";
import CalendarList, { type MyCalendarItem, type OtherCalendarItem } from "./calendar/CalendarList";
import { DayView, WeekView, MonthView } from "./calendar/CalendarViews";
import type { CalEvent, CalendarView } from "./calendar/types";

// ---- 提醒选项 ----
const REMIND_OPTIONS = [
  { v: 0, key: "calendar.remind_none" },
  { v: 5, key: "calendar.remind_5m" },
  { v: 15, key: "calendar.remind_15m" },
  { v: 30, key: "calendar.remind_30m" },
  { v: 60, key: "calendar.remind_1h" },
  { v: 1440, key: "calendar.remind_1d" },
  { v: 2880, key: "calendar.remind_2d" },
  { v: 10080, key: "calendar.remind_1w" },
];

// ---- 日期工具 ----
function toLocalInput(d: Date) {
  const p = (n: number) => String(n).padStart(2, "0");
  return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())}T${p(d.getHours())}:${p(d.getMinutes())}`;
}
function toDateInput(d: Date) {
  const p = (n: number) => String(n).padStart(2, "0");
  return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())}`;
}
function dateInput(iso: string) { return iso ? iso.slice(0, 10) : ""; }
// datetime-local 需要本地时区字符串;toISOString 输出 UTC,直接截取会偏移时区
function datetimeInput(iso: string) {
  if (!iso) return "";
  const d = new Date(iso);
  return isNaN(d.getTime()) ? "" : toLocalInput(d);
}
function isoWeek(d: Date) {
  const date = new Date(Date.UTC(d.getFullYear(), d.getMonth(), d.getDate()));
  const dayNum = (date.getUTCDay() + 6) % 7;
  date.setUTCDate(date.getUTCDate() - dayNum + 3);
  const firstThursday = new Date(Date.UTC(date.getUTCFullYear(), 0, 4));
  return 1 + Math.round(((date.getTime() - firstThursday.getTime()) / 86400000 - 3 + ((firstThursday.getUTCDay() + 6) % 7)) / 7);
}
// 星期缩写键(getDay() 索引 → i18n 键后缀)
const WEEKDAY_KEYS = ["sun", "mon", "tue", "wed", "thu", "fri", "sat"] as const;

// ---- 联系人生日 ----
interface Birthday { name: string; month: number; day: number; }

// ---- 我的日历(本地日历整体;事件无分类字段,不展示虚假子分类图例) ----

export default function Calendar() {
  const { t } = useI18n();
  const today = useRef(new Date()).current;

  // ---- 偏好设置 ----
  const [weekStart, setWeekStart] = useState<"mon" | "sun">("mon");
  const [showWeeks, setShowWeeks] = useState(false);
  const [calEnabled, setCalEnabled] = useState(true);

  // ---- 视图与导航 ----
  const [view, setView] = useState<CalendarView>("month");
  // anchor = 当前显示的"锚定日期"
  const [anchor, setAnchor] = useState(() => new Date());

  // ---- 数据 ----
  const [events, setEvents] = useState<CalEvent[]>([]);
  const [sharedEvents, setSharedEvents] = useState<(CalEvent & { owner_name?: string })[]>([]);
  const [birthdays, setBirthdays] = useState<Birthday[]>([]);

  // ---- 我的日历分类 & 其他日历 ----
  const [myCalendars] = useState<MyCalendarItem[]>(() => [
    { id: "default", label: t("calendar.my_calendar"), color: "#4a90e2" },
  ]);
  const [otherCalendars, setOtherCalendars] = useState<OtherCalendarItem[]>([]);

  // ---- 编辑面板 ----
  const [panelOpen, setPanelOpen] = useState(false);
  const [editing, setEditing] = useState<CalEvent | null>(null);
  const [form, setForm] = useState({
    title: "", description: "", start_at: "", end_at: "",
    all_day: false, remind_minutes: 0,
  });
  const [inviteTo, setInviteTo] = useState("");
  const [inviteBusy, setInviteBusy] = useState(false);

  // ---- 迷你月历导航(独立状态) ----
  const [miniYear, setMiniYear] = useState(anchor.getFullYear());
  const [miniMonth, setMiniMonth] = useState(anchor.getMonth());

  // 偏好加载
  useEffect(() => {
    api
      .get<{ task_week_start?: string; task_show_weeks?: boolean; account_calendar?: string }>("/prefs")
      .then((p) => {
        setWeekStart(p?.task_week_start === "sun" ? "sun" : "mon");
        setShowWeeks(!!p?.task_show_weeks);
        try {
          const cal = p?.account_calendar ? (JSON.parse(p.account_calendar) as Record<string, boolean>) : {};
          setCalEnabled(cal.local !== false);
        } catch { setCalEnabled(true); }
      })
      .catch(() => {});
  }, []);

  // ---- 查询区间 ----
  const range = useMemo(() => {
    const dayOffset = (d: Date) => weekStart === "mon" ? (d.getDay() + 6) % 7 : d.getDay();
    if (view === "month") {
      return {
        from: new Date(anchor.getFullYear(), anchor.getMonth(), 1).toISOString(),
        to: new Date(anchor.getFullYear(), anchor.getMonth() + 1, 1).toISOString(),
      };
    }
    if (view === "week") {
      const off = dayOffset(anchor);
      const from = new Date(anchor.getFullYear(), anchor.getMonth(), anchor.getDate() - off);
      const to = new Date(from.getFullYear(), from.getMonth(), from.getDate() + 7);
      return { from: from.toISOString(), to: to.toISOString() };
    }
    // day
    const from = new Date(anchor.getFullYear(), anchor.getMonth(), anchor.getDate());
    const to = new Date(anchor.getFullYear(), anchor.getMonth(), anchor.getDate() + 1);
    return { from: from.toISOString(), to: to.toISOString() };
  }, [view, anchor, weekStart]);

  async function load() {
    try {
      const r = await api.get<{ items: CalEvent[] }>(
        `/calendar/events?from=${encodeURIComponent(range.from)}&to=${encodeURIComponent(range.to)}`
      );
      setEvents(r.items ?? []);
    } catch { /* noop */ }
    // 共享日历
    api.get<{ items: (CalEvent & { owner_name?: string })[] }>("/calendar/shared-events")
      .then((sr) => {
        const items = sr.items ?? [];
        setSharedEvents(items);
        // 构建其他日历列表(按 owner_name 去重)
        const owners = new Map<string, string>();
        for (const e of items) {
          const key = e.owner_name ?? t("calendar.unknown_owner");
          owners.set(key, key);
        }
        setOtherCalendars(
          Array.from(owners.keys()).map((name) => ({ id: name, label: name, checked: true }))
        );
      })
      .catch(() => {});
  }

  useEffect(() => {
    load().catch(() => toast(t("calendar.load_err")));
    // 联系人生日
    api.get<{ items: { name: string; birthday: string | null }[] }>("/contacts?size=200")
      .then((r) => {
        const list: Birthday[] = [];
        for (const c of r.items ?? []) {
          if (!c.birthday) continue;
          const d = new Date(c.birthday);
          if (!Number.isNaN(d.getTime())) list.push({ name: c.name || c.birthday, month: d.getMonth(), day: d.getDate() });
        }
        setBirthdays(list);
      })
      .catch(() => {});
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [range]);

  // ---- 可见事件(过滤分类 + calEnabled) ----
  const visibleEvents = useMemo(() => {
    if (!calEnabled) return [];
    return [
      ...events,
      ...sharedEvents.filter((e) => {
        const owner = e.owner_name ?? t("calendar.unknown_owner");
        const oc = otherCalendars.find((o) => o.id === owner);
        return oc?.checked !== false;
      }),
    ];
  }, [events, sharedEvents, calEnabled, otherCalendars]);

  // 生日追加为只读 CalEvent
  const birthdayEvents = useMemo((): CalEvent[] => {
    const year = anchor.getFullYear();
    return birthdays.map((b, i) => ({
      id: -(i + 1),
      title: `${b.name} 生日`,
      description: "",
      start_at: new Date(year, b.month, b.day).toISOString(),
      end_at: new Date(year, b.month, b.day).toISOString(),
      all_day: true,
      remind_minutes: 0,
    }));
  }, [birthdays, anchor]);

  const allVisibleEvents = useMemo(() => [...visibleEvents, ...birthdayEvents], [visibleEvents, birthdayEvents]);

  // ---- 导航 ----
  function dayOffset(d: Date) { return weekStart === "mon" ? (d.getDay() + 6) % 7 : d.getDay(); }

  function shift(delta: number) {
    setAnchor((prev) => {
      const d = new Date(prev);
      if (view === "day") d.setDate(d.getDate() + delta);
      else if (view === "week") d.setDate(d.getDate() + 7 * delta);
      else d.setMonth(d.getMonth() + delta);
      return d;
    });
  }

  function goToday() {
    const d = new Date();
    setAnchor(d);
    setMiniYear(d.getFullYear());
    setMiniMonth(d.getMonth());
  }

  // 点击迷你月历日期时:切换到日视图
  function onMiniSelectDate(d: Date) {
    setAnchor(d);
    setView("day");
  }

  // ---- 周视图的 7 天 ----
  const weekDays = useMemo(() => {
    const off = dayOffset(anchor);
    return Array.from({ length: 7 }, (_, i) =>
      new Date(anchor.getFullYear(), anchor.getMonth(), anchor.getDate() - off + i)
    );
  }, [anchor, weekStart]);

  // ---- 标题(i18n;周数仅在对应视图展示) ----
  const titleText = useMemo(() => {
    const y = anchor.getFullYear();
    const m = anchor.getMonth() + 1;
    const d = anchor.getDate();
    const wn = isoWeek(anchor);
    const fmt = (key: string) =>
      t(key)
        .replace("{y}", String(y))
        .replace("{m}", String(m))
        .replace("{d}", String(d))
        .replace("{wd}", t(`calendar.wd_${WEEKDAY_KEYS[anchor.getDay()]}`))
        .replace("{w}", String(wn));
    if (view === "day") return fmt("calendar.title_day");
    if (view === "week") return fmt("calendar.title_week");
    return fmt(showWeeks ? "calendar.title_month_weeks" : "calendar.title_month");
  }, [view, anchor, showWeeks, t]);

  // ---- 编辑面板 ----
  function startEdit(e?: CalEvent, day?: Date, hour?: number) {
    if (e && e.id < 0) return; // 生日只读
    const base = day ?? anchor;
    const start = e ? new Date(e.start_at) : new Date(base.getFullYear(), base.getMonth(), base.getDate(), hour ?? 9, 0);
    const end = e ? new Date(e.end_at) : new Date(start.getTime() + 60 * 60 * 1000);
    setEditing(e ?? null);
    setForm({
      title: e?.title ?? "",
      description: e?.description ?? "",
      start_at: (e?.all_day ?? false) ? toDateInput(start) : toLocalInput(start),
      end_at: (e?.all_day ?? false) ? toDateInput(end) : toLocalInput(end),
      all_day: e?.all_day ?? false,
      remind_minutes: e?.remind_minutes ?? 0,
    });
    setInviteTo("");
    setPanelOpen(true);
  }

  async function save() {
    if (!form.title.trim() || !form.start_at || !form.end_at) {
      toast(t("calendar.required"));
      return;
    }
    const toISO = (v: string) => form.all_day ? new Date(`${v}T00:00:00`).toISOString() : new Date(v).toISOString();
    const payload = {
      title: form.title, description: form.description,
      start_at: toISO(form.start_at), end_at: toISO(form.end_at),
      all_day: form.all_day, remind_minutes: form.remind_minutes,
    };
    try {
      if (editing) await api.put(`/calendar/events/${editing.id}`, payload);
      else await api.post("/calendar/events", payload);
      setPanelOpen(false);
      await load();
      toast(t("settings.saved"));
    } catch (e) { toast(e instanceof Error ? e.message : t("settings.save_failed")); }
  }

  // ---- 渲染 ----
  return (
    <div className="flex h-full overflow-hidden bg-ink-950">
      {/* 左侧边栏 */}
      <aside className="flex w-[220px] shrink-0 flex-col border-r border-ink-700 bg-ink-900 overflow-y-auto">
        {/* 迷你月历 */}
        <MiniCalendar
          year={miniYear}
          month={miniMonth}
          selectedDate={anchor}
          today={today}
          weekStart={weekStart}
          onSelectDate={onMiniSelectDate}
          onPrevMonth={() => {
            const d = new Date(miniYear, miniMonth - 1, 1);
            setMiniYear(d.getFullYear());
            setMiniMonth(d.getMonth());
          }}
          onNextMonth={() => {
            const d = new Date(miniYear, miniMonth + 1, 1);
            setMiniYear(d.getFullYear());
            setMiniMonth(d.getMonth());
          }}
        />

        {/* 分割线 */}
        <div className="border-t border-ink-700 my-1" />

        {/* 日历分类列表 */}
        <CalendarList
          myCalendars={myCalendars}
          otherCalendars={otherCalendars}
          onToggleOther={(id) => setOtherCalendars((prev) => prev.map((c) => c.id === id ? { ...c, checked: !c.checked } : c))}
          accountName={t("calendar.my_calendars_group")}
        />
      </aside>

      {/* 主区域 */}
      <div className="flex flex-1 flex-col overflow-hidden">
        {/* 顶部工具栏 */}
        <header className="flex h-11 shrink-0 items-center gap-3 border-b border-ink-700 bg-ink-900 px-4">
          {/* 标题(月份+周数) */}
          <span className="text-[14px] font-semibold text-ink-100 min-w-[140px]">{titleText}</span>

          {/* 导航 < 今天 > */}
          <div className="flex items-center gap-1">
            <button
              onClick={() => shift(-1)}
              className="rounded p-1 text-ink-400 hover:bg-ink-850 hover:text-ink-100 cursor-pointer"
            >
              ‹
            </button>
            <button
              onClick={goToday}
              className="rounded border border-ink-700 px-2.5 py-0.5 text-[12px] text-ink-300 hover:bg-ink-850 hover:text-ink-100 cursor-pointer transition-colors"
            >
              {t("calendar.today")}
            </button>
            <button
              onClick={() => shift(1)}
              className="rounded p-1 text-ink-400 hover:bg-ink-850 hover:text-ink-100 cursor-pointer"
            >
              ›
            </button>
          </div>

          <div className="flex-1" />

          {/* 右侧:新建 + 刷新 + 视图切换 */}
          <button
            onClick={() => startEdit()}
            className="flex items-center gap-1.5 rounded-lg bg-accent-500 px-3 py-1.5 text-[12px] font-medium text-on-accent hover:bg-accent-400 cursor-pointer transition-colors"
          >
            <Plus className="size-3.5" />
            {t("calendar.new")}
          </button>

          <button
            onClick={() => load()}
            className="rounded-lg p-1.5 text-ink-400 hover:bg-ink-850 hover:text-ink-100 cursor-pointer"
          >
            <RefreshCw className="size-4" />
          </button>

          {/* 日/周/月 切换 */}
          <div className="flex overflow-hidden rounded-lg border border-ink-700">
            {(["day", "week", "month"] as CalendarView[]).map((v) => (
              <button
                key={v}
                onClick={() => setView(v)}
                className={cn(
                  "border-l border-ink-700 first:border-l-0 px-3 py-1 text-[12px] cursor-pointer transition-colors",
                  view === v ? "bg-ink-850 font-medium text-ink-100" : "text-ink-400 hover:bg-ink-850 hover:text-ink-200"
                )}
              >
                {v === "day" ? t("calendar.day_view") : v === "week" ? t("calendar.week_view") : t("calendar.month_view")}
              </button>
            ))}
          </div>
        </header>

        {/* 视图内容 */}
        <div className="flex-1 overflow-hidden">
          {view === "day" && (
            <DayView
              date={anchor}
              today={today}
              events={allVisibleEvents}
              showWeeks={showWeeks}
              onClickTime={(hour) => startEdit(undefined, anchor, hour)}
              onClickEvent={startEdit}
            />
          )}
          {view === "week" && (
            <WeekView
              weekDays={weekDays}
              today={today}
              selectedDate={anchor}
              events={allVisibleEvents}
              showWeeks={showWeeks}
              onClickDay={(d) => { setAnchor(d); setView("day"); }}
              onClickTime={(d, h) => startEdit(undefined, d, h)}
              onClickEvent={startEdit}
            />
          )}
          {view === "month" && (
            <MonthView
              year={anchor.getFullYear()}
              month={anchor.getMonth()}
              today={today}
              selectedDate={anchor}
              events={allVisibleEvents}
              weekStart={weekStart}
              showWeeks={showWeeks}
              onClickDay={(d) => setAnchor(d)}
              onClickEvent={startEdit}
              onNewEvent={(d) => startEdit(undefined, d)}
            />
          )}
        </div>
      </div>

      {/* 事件编辑面板 */}
      {panelOpen && (
        <SlidePanel
          title={editing ? t("calendar.edit_title") : t("calendar.new")}
          onClose={() => setPanelOpen(false)}
          footer={
            <div className="flex items-center justify-between gap-2">
              <div>
                {editing && editing.id > 0 && (
                  <Button
                    variant="danger" size="sm"
                    onClick={async () => {
                      try {
                        await api.del(`/calendar/events/${editing.id}`);
                        setPanelOpen(false);
                        await load();
                      } catch (e) { toast(e instanceof Error ? e.message : "error"); }
                    }}
                  >
                    <Trash2 className="size-3.5" /> {t("calendar.delete")}
                  </Button>
                )}
              </div>
              <div className="flex gap-2">
                <Button variant="outline" size="sm" onClick={() => setPanelOpen(false)}>{t("calendar.cancel")}</Button>
                <Button size="sm" onClick={save}>{t("calendar.save")}</Button>
              </div>
            </div>
          }
        >
          <div className="space-y-3">
            <div>
              <label className="mb-1.5 block text-xs font-medium text-ink-300">{t("calendar.title_ph")}</label>
              <Input value={form.title} onChange={(e) => setForm({ ...form, title: e.target.value })} autoFocus />
            </div>
            <div>
              <label className="mb-1.5 block text-xs font-medium text-ink-300">{t("calendar.desc_ph")}</label>
              <Input value={form.description} onChange={(e) => setForm({ ...form, description: e.target.value })} />
            </div>
            <div className="flex items-center gap-2 text-xs text-ink-300">
              <Switch
                checked={form.all_day}
                onChange={(v) =>
                  setForm((prev) => {
                    const start = v ? (prev.start_at ? dateInput(prev.start_at) : toDateInput(new Date())) : (prev.start_at ? datetimeInput(prev.start_at) : toLocalInput(new Date()));
                    const end = v ? (prev.end_at ? dateInput(prev.end_at) : toDateInput(new Date())) : (prev.end_at ? datetimeInput(prev.end_at) : toLocalInput(new Date(Date.now() + 3600000)));
                    return { ...prev, all_day: v, start_at: start, end_at: end };
                  })
                }
              />
              {t("calendar.all_day")}
            </div>
            <div>
              <label className="mb-1.5 block text-xs font-medium text-ink-300">{t("calendar.start")}</label>
              <Input type={form.all_day ? "date" : "datetime-local"} value={form.start_at} onChange={(e) => setForm({ ...form, start_at: e.target.value })} className="text-xs" />
            </div>
            <div>
              <label className="mb-1.5 block text-xs font-medium text-ink-300">{t("calendar.end")}</label>
              <Input type={form.all_day ? "date" : "datetime-local"} value={form.end_at} onChange={(e) => setForm({ ...form, end_at: e.target.value })} className="text-xs" />
            </div>
            <div>
              <label className="mb-1.5 block text-xs font-medium text-ink-300">{t("calendar.remind")}</label>
              <select
                value={form.remind_minutes}
                onChange={(e) => setForm({ ...form, remind_minutes: Number(e.target.value) })}
                className="w-full rounded-lg border border-ink-700 bg-ink-950 px-2 py-1.5 text-xs text-ink-100 outline-none focus:border-accent-500"
              >
                {REMIND_OPTIONS.map((o) => <option key={o.v} value={o.v}>{t(o.key)}</option>)}
              </select>
            </div>

            {/* 会议邀请 */}
            {editing && editing.id > 0 && (
              <div className="rounded-lg border border-ink-700 p-3">
                <label className="mb-1.5 block text-xs font-medium text-ink-300">{t("calendar.invite_to")}</label>
                <Input
                  value={inviteTo}
                  onChange={(e) => setInviteTo(e.target.value)}
                  placeholder="alice@example.com, bob@example.com"
                  className="text-xs"
                />
                <Button
                  size="sm" className="mt-2"
                  disabled={inviteBusy || !inviteTo.trim()}
                  onClick={async () => {
                    const attendees = inviteTo.split(/[,;]/).map((s) => s.trim()).filter(Boolean);
                    if (!attendees.length) return;
                    setInviteBusy(true);
                    try {
                      const r = await api.post<{ sent: number }>(`/calendar/events/${editing.id}/invite`, { attendees });
                      setInviteTo("");
                      toast(t("calendar.invite_sent").replace("{n}", String(r.sent)));
                    } catch (e) { toast(e instanceof Error ? e.message : t("calendar.invite_failed")); }
                    finally { setInviteBusy(false); }
                  }}
                >
                  {inviteBusy ? t("calendar.invite_sending") : t("calendar.invite_send")}
                </Button>
              </div>
            )}
          </div>
        </SlidePanel>
      )}
    </div>
  );
}
