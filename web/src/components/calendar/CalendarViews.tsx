// 日历三种视图:日视图 / 周视图 / 月视图
import { useMemo } from "react";
import { Plus } from "lucide-react";
import { cn } from "@/components/ui";
import { useI18n } from "@/i18n";
import { lunarText } from "@/lib/lunar";
import type { CalEvent } from "./types";

// ===================== 公共工具 =====================
function isoWeek(d: Date): number {
  const date = new Date(Date.UTC(d.getFullYear(), d.getMonth(), d.getDate()));
  const dayNum = (date.getUTCDay() + 6) % 7;
  date.setUTCDate(date.getUTCDate() - dayNum + 3);
  const firstThursday = new Date(Date.UTC(date.getUTCFullYear(), 0, 4));
  return 1 + Math.round(((date.getTime() - firstThursday.getTime()) / 86400000 - 3 + ((firstThursday.getUTCDay() + 6) % 7)) / 7);
}

function sameDay(a: Date, b: Date) {
  return a.getFullYear() === b.getFullYear() && a.getMonth() === b.getMonth() && a.getDate() === b.getDate();
}

// 星期键(getDay() 索引 → i18n 键后缀)
const WD_KEYS = ["sun", "mon", "tue", "wed", "thu", "fri", "sat"] as const;

function eventsOnDay(events: CalEvent[], d: Date) {
  return events.filter((e) => {
    const s = new Date(e.start_at);
    return sameDay(s, d);
  });
}

// 事件颜色(按分类 id 映射,默认红色)
const EVENT_COLORS: Record<string, string> = {
  default: "#4a90e2",
  work: "#34a853",
  life: "#ea4335",
  holiday: "#9e9e9e",
};
function eventColor(catId?: string) {
  return EVENT_COLORS[catId ?? "default"] ?? EVENT_COLORS.default;
}

// ===================== 日视图 =====================
interface DayViewProps {
  date: Date;
  today: Date;
  events: CalEvent[];
  showWeeks: boolean;
  onClickTime: (hour: number) => void;
  onClickEvent: (e: CalEvent) => void;
}

export function DayView({ date, today, events, showWeeks: _sw, onClickTime, onClickEvent }: DayViewProps) {
  const { t } = useI18n();
  const isToday = sameDay(date, today);
  const nowMinutes = isToday ? today.getHours() * 60 + today.getMinutes() : -1;
  const hours = Array.from({ length: 24 }, (_, i) => i);
  const dayEvents = eventsOnDay(events, date);
  const allDayEvents = dayEvents.filter((e) => e.all_day);
  const timedEvents = dayEvents.filter((e) => !e.all_day);

  // 当前时间线位置(%)
  const nowTop = nowMinutes >= 0 ? (nowMinutes / (24 * 60)) * 100 : -1;

  return (
    <div className="flex flex-col h-full overflow-hidden">
      {/* 全天区 */}
      <div className="flex shrink-0 border-b border-ink-700">
        <div className="w-16 shrink-0 py-1 pr-2 text-right text-[11px] text-ink-400">{t("calendar.all_day")}</div>
        <div className="flex-1 min-h-[28px] border-l border-ink-700 px-1 py-0.5 space-y-0.5">
          {allDayEvents.map((e) => (
            <button
              key={e.id}
              onClick={() => onClickEvent(e)}
              className="block w-full truncate rounded px-2 py-0.5 text-left text-[11px] text-white cursor-pointer"
              style={{ backgroundColor: eventColor() }}
            >
              {e.title}
            </button>
          ))}
        </div>
      </div>

      {/* 时间网格 */}
      <div className="flex-1 overflow-y-auto">
        <div className="relative">
          {hours.map((h) => (
            <div
              key={h}
              className="flex border-b border-ink-700 cursor-pointer hover:bg-ink-850/40"
              style={{ height: 60 }}
              onClick={() => onClickTime(h)}
            >
              <div className="w-16 shrink-0 -translate-y-2.5 pr-2 text-right text-[11px] text-ink-400">
                {h === 0 ? "" : `${h}:00`}
              </div>
              <div className="flex-1 border-l border-ink-700 relative">
                {/* 30 分钟分割线 */}
                <div className="absolute left-0 right-0 top-1/2 border-t border-ink-700/50" />
              </div>
            </div>
          ))}

          {/* 有时间的事件块 */}
          {timedEvents.map((e) => {
            const s = new Date(e.start_at);
            const en = new Date(e.end_at);
            const startM = s.getHours() * 60 + s.getMinutes();
            const endM = en.getHours() * 60 + en.getMinutes();
            const duration = Math.max(endM - startM, 30);
            const top = (startM / (24 * 60)) * 100;
            const height = (duration / (24 * 60)) * 100;
            return (
              <button
                key={e.id}
                onClick={(ev) => { ev.stopPropagation(); onClickEvent(e); }}
                className="absolute left-16 right-2 rounded px-1.5 py-0.5 text-left text-[11px] text-white cursor-pointer overflow-hidden"
                style={{
                  top: `${top}%`,
                  height: `${height}%`,
                  backgroundColor: eventColor(),
                  zIndex: 1,
                }}
              >
                <div className="font-medium truncate">{e.title}</div>
                <div className="text-[9px] opacity-80">
                  {s.getHours()}:{String(s.getMinutes()).padStart(2, "0")} - {en.getHours()}:{String(en.getMinutes()).padStart(2, "0")}
                </div>
              </button>
            );
          })}

          {/* 当前时间线 */}
          {nowTop >= 0 && (
            <div
              className="absolute left-0 right-0 z-10 flex items-center pointer-events-none"
              style={{ top: `${nowTop}%` }}
            >
              <div className="w-16 shrink-0 pr-2 text-right text-[10px] text-red-500 -translate-y-2">
                {String(today.getHours()).padStart(2, "0")}:{String(today.getMinutes()).padStart(2, "0")}
              </div>
              <div className="flex-1 border-t-2 border-red-500" />
            </div>
          )}
        </div>
      </div>
    </div>
  );
}

// ===================== 周视图 =====================
interface WeekViewProps {
  weekDays: Date[]; // 7 天
  today: Date;
  selectedDate: Date;
  events: CalEvent[];
  showWeeks: boolean;
  onClickDay: (d: Date) => void;
  onClickTime: (d: Date, hour: number) => void;
  onClickEvent: (e: CalEvent) => void;
}

export function WeekView({
  weekDays, today, selectedDate, events, showWeeks: _showWeeks, onClickDay, onClickTime, onClickEvent,
}: WeekViewProps) {
  const { t } = useI18n();
  const hours = Array.from({ length: 24 }, (_, i) => i);
  const isToday = (d: Date) => sameDay(d, today);
  const isSelected = (d: Date) => sameDay(d, selectedDate);
  const nowMinutes = today.getHours() * 60 + today.getMinutes();

  const allDayByDay = weekDays.map((d) =>
    eventsOnDay(events, d).filter((e) => e.all_day)
  );
  const timedByDay = weekDays.map((d) =>
    eventsOnDay(events, d).filter((e) => !e.all_day)
  );

  return (
    <div className="flex flex-col h-full overflow-hidden">
      {/* 星期头 */}
      <div className="flex shrink-0 border-b border-ink-700 bg-ink-900">
        <div className="w-14 shrink-0" />
        {weekDays.map((d, i) => {
          const todayD = isToday(d);
          const selD = isSelected(d);
          return (
            <div
              key={i}
              className={cn(
                "flex-1 border-l border-ink-700 py-1.5 text-center cursor-pointer hover:bg-ink-850",
                selD && !todayD && "bg-blue-50 dark:bg-blue-900/20"
              )}
              onClick={() => onClickDay(d)}
            >
              <div className="text-[10px] text-ink-400">{t(`calendar.wd_${WD_KEYS[d.getDay()]}`)}</div>
              <div className="flex items-center justify-center gap-1">
                {/* 日期 */}
                <span
                  className={cn(
                    "text-[13px] font-semibold",
                    todayD
                      ? "flex h-6 w-6 items-center justify-center rounded-full bg-red-500 text-white"
                      : "text-ink-100"
                  )}
                >
                  {d.getDate()}
                </span>
              </div>
              {/* 农历 */}
              <div className="text-[9px] text-ink-400">{lunarText(d)}</div>
            </div>
          );
        })}
      </div>

      {/* 全天区 */}
      <div className="flex shrink-0 border-b border-ink-700 min-h-[24px]">
        <div className="w-14 shrink-0 py-0.5 pr-1 text-right text-[10px] text-ink-400">全天</div>
        {weekDays.map((_d2, i) => (
          <div key={i} className="flex-1 border-l border-ink-700 p-0.5 space-y-0.5">
            {allDayByDay[i].map((e) => (
              <button
                key={e.id}
                onClick={() => onClickEvent(e)}
                className="block w-full truncate rounded px-1 py-0.5 text-left text-[10px] text-white cursor-pointer"
                style={{ backgroundColor: eventColor() }}
              >
                {e.title}
              </button>
            ))}
          </div>
        ))}
      </div>

      {/* 时间网格 */}
      <div className="flex-1 overflow-y-auto">
        <div className="relative flex">
          {/* 时间标签列 */}
          <div className="w-14 shrink-0">
            {hours.map((h) => (
              <div key={h} className="border-b border-ink-700" style={{ height: 52 }}>
                <span className="block -translate-y-2.5 pr-1 text-right text-[10px] text-ink-400">
                  {h === 0 ? "" : `${h}:00`}
                </span>
              </div>
            ))}
          </div>

          {/* 7 天列 */}
          {weekDays.map((d, di) => {
            const todayD = isToday(d);
            return (
              <div key={di} className="relative flex-1 border-l border-ink-700">
                {hours.map((h) => (
                  <div
                    key={h}
                    className="border-b border-ink-700 cursor-pointer hover:bg-ink-850/40 relative"
                    style={{ height: 52 }}
                    onClick={() => onClickTime(d, h)}
                  >
                    <div className="absolute left-0 right-0 top-1/2 border-t border-ink-700/30" />
                  </div>
                ))}

                {/* 有时间事件 */}
                {timedByDay[di].map((e) => {
                  const s = new Date(e.start_at);
                  const en = new Date(e.end_at);
                  const startM = s.getHours() * 60 + s.getMinutes();
                  const dur = Math.max((en.getTime() - s.getTime()) / 60000, 30);
                  const top = (startM / (24 * 60)) * (52 * 24);
                  const height = Math.max((dur / (24 * 60)) * (52 * 24), 20);
                  return (
                    <button
                      key={e.id}
                      onClick={(ev) => { ev.stopPropagation(); onClickEvent(e); }}
                      className="absolute left-0.5 right-0.5 rounded px-1 py-0.5 text-left text-[10px] text-white cursor-pointer overflow-hidden"
                      style={{ top, height, backgroundColor: eventColor(), zIndex: 1 }}
                    >
                      <div className="truncate font-medium">{e.title}</div>
                    </button>
                  );
                })}

                {/* 今天时间线 */}
                {todayD && (
                  <div
                    className="absolute left-0 right-0 z-10 border-t-2 border-red-500 pointer-events-none"
                    style={{ top: (nowMinutes / (24 * 60)) * (52 * 24) }}
                  />
                )}
              </div>
            );
          })}
        </div>
      </div>
    </div>
  );
}

// ===================== 月视图 =====================
interface MonthViewProps {
  year: number;
  month: number; // 0-11
  today: Date;
  selectedDate: Date;
  events: CalEvent[];
  weekStart: "mon" | "sun";
  showWeeks: boolean;
  onClickDay: (d: Date) => void;
  onClickEvent: (e: CalEvent) => void;
  onNewEvent: (d: Date) => void;
}

export function MonthView({
  year, month, today, selectedDate, events, weekStart, showWeeks, onClickDay, onClickEvent, onNewEvent,
}: MonthViewProps) {
  const { t } = useI18n();
  const wdKeys = weekStart === "mon"
    ? ["mon", "tue", "wed", "thu", "fri", "sat", "sun"]
    : ["sun", "mon", "tue", "wed", "thu", "fri", "sat"];
  const weekLabels = wdKeys.map((k) => t(`calendar.wd_${k}`));

  const dayOffset = (d: Date) =>
    weekStart === "mon" ? (d.getDay() + 6) % 7 : d.getDay();

  const first = new Date(year, month, 1);
  const daysInMonth = new Date(year, month + 1, 0).getDate();
  const startOffset = dayOffset(first);

  // 生成完整格子(前/后月补齐)
  const cells = useMemo(() => {
    const out: Date[] = [];
    for (let i = startOffset - 1; i >= 0; i--) out.push(new Date(year, month, -i));
    for (let d = 1; d <= daysInMonth; d++) out.push(new Date(year, month, d));
    while (out.length % 7 !== 0) out.push(new Date(year, month + 1, out.length - startOffset - daysInMonth + 1));
    return out;
  }, [year, month, startOffset, daysInMonth]);

  const weeks = [];
  for (let i = 0; i < cells.length; i += 7) weeks.push(cells.slice(i, i + 7));

  const isToday = (d: Date) => sameDay(d, today);
  const isSelected = (d: Date) => sameDay(d, selectedDate);
  const isCurMonth = (d: Date) => d.getMonth() === month;

  return (
    <div className="flex flex-col h-full overflow-hidden">
      {/* 星期表头 */}
      <div
        className={cn("grid shrink-0 border-b border-ink-700", showWeeks ? "grid-cols-[40px_repeat(7,1fr)]" : "grid-cols-7")}
      >
        {showWeeks && <div className="py-2 text-center text-[11px] text-ink-400">{t("calendar.week_num")}</div>}
        {weekLabels.map((w, i) => (
          <div key={i} className="py-2 text-center text-[11px] text-ink-400 border-l border-ink-700 first:border-l-0">
            {w}
          </div>
        ))}
      </div>

      {/* 周行 */}
      <div className="flex-1 overflow-y-auto">
        {weeks.map((week, wi) => {
          const weekNum = isoWeek(week[0]);
          return (
            <div
              key={wi}
              className={cn("grid border-b border-ink-700 last:border-b-0", showWeeks ? "grid-cols-[40px_repeat(7,1fr)]" : "grid-cols-7")}
              style={{ minHeight: 100 }}
            >
              {/* 周数列 */}
              {showWeeks && (
                <div className="flex items-start justify-center pt-1.5 text-[10px] text-ink-400 border-r border-ink-700">
                  {weekNum}
                </div>
              )}

              {week.map((d, di) => {
                const todayD = isToday(d);
                const selD = isSelected(d);
                const curMonth = isCurMonth(d);
                const dayEvts = eventsOnDay(events, d);
                const lunar = lunarText(d);
                const isWeekend = d.getDay() === 0 || d.getDay() === 6;

                return (
                  <div
                    key={di}
                    className={cn(
                      "border-l border-ink-700 first:border-l-0 p-1 cursor-pointer group",
                      selD && !todayD && "bg-blue-50/60 dark:bg-blue-900/20",
                      !curMonth && "bg-ink-950/30",
                      "hover:bg-ink-850/50 transition-colors"
                    )}
                    onClick={() => onClickDay(d)}
                  >
                    {/* 日期头 */}
                    <div className="flex items-center justify-between mb-0.5">
                      <div className="flex items-center gap-1">
                        <span
                          className={cn(
                            "text-[12px] font-medium",
                            todayD
                              ? "flex h-5 w-5 items-center justify-center rounded-full bg-red-500 text-white font-bold text-[11px]"
                              : isWeekend && curMonth
                              ? "text-red-500"
                              : curMonth
                              ? "text-ink-100"
                              : "text-ink-500"
                          )}
                        >
                          {d.getDate()}
                        </span>
                        {lunar && (
                          <span
                            className={cn(
                              "text-[10px]",
                              isWeekend && curMonth ? "text-red-400" : "text-ink-400"
                            )}
                          >
                            {lunar}
                          </span>
                        )}
                      </div>
                      {/* 悬停显示新建 */}
                      <button
                        onClick={(ev) => { ev.stopPropagation(); onNewEvent(d); }}
                        className="hidden group-hover:flex items-center justify-center h-4 w-4 rounded text-ink-400 hover:bg-ink-700 hover:text-ink-100 cursor-pointer"
                      >
                        <Plus className="size-2.5" />
                      </button>
                    </div>

                    {/* 事件列表:最多显示 3 条 */}
                    <div className="space-y-0.5">
                      {dayEvts.slice(0, 3).map((e) => (
                        <button
                          key={e.id}
                          onClick={(ev) => { ev.stopPropagation(); onClickEvent(e); }}
                          className="block w-full truncate rounded px-1.5 py-0.5 text-left text-[10px] text-white cursor-pointer"
                          style={{ backgroundColor: eventColor() }}
                          title={e.title}
                        >
                          {!e.all_day && (
                            <span className="mr-1 opacity-80">
                              {new Date(e.start_at).getHours()}:{String(new Date(e.start_at).getMinutes()).padStart(2, "0")}
                            </span>
                          )}
                          {e.title}
                        </button>
                      ))}
                      {dayEvts.length > 3 && (
                        <div className="text-center text-[9px] text-ink-400">
                          +{dayEvts.length - 3} 个
                        </div>
                      )}
                    </div>
                  </div>
                );
              })}
            </div>
          );
        })}
      </div>
    </div>
  );
}
