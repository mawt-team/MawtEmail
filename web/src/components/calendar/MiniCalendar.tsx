import { ChevronLeft, ChevronRight } from "lucide-react";
import { cn } from "@/components/ui";
import { useI18n } from "@/i18n";
import { lunarText } from "@/lib/lunar";

interface MiniCalendarProps {
  year: number;
  month: number; // 0-11
  selectedDate?: Date | null;
  today: Date;
  weekStart: "mon" | "sun";
  onSelectDate: (d: Date) => void;
  onPrevMonth: () => void;
  onNextMonth: () => void;
}

export default function MiniCalendar({
  year,
  month,
  selectedDate,
  today,
  weekStart,
  onSelectDate,
  onPrevMonth,
  onNextMonth,
}: MiniCalendarProps) {
  const { t } = useI18n();
  // 周起始偏移
  const dayOffset = (d: Date) =>
    weekStart === "mon" ? (d.getDay() + 6) % 7 : d.getDay();

  const weekLabels =
    weekStart === "mon"
      ? ["mon", "tue", "wed", "thu", "fri", "sat", "sun"].map((k) => t(`calendar.month_${k}`))
      : ["sun", "mon", "tue", "wed", "thu", "fri", "sat"].map((k) => t(`calendar.month_${k}`));

  // 生成日格子(包含前月/后月填充)
  const first = new Date(year, month, 1);
  const daysInMonth = new Date(year, month + 1, 0).getDate();
  const startOffset = dayOffset(first);
  const cells: (Date | null)[] = [];
  for (let i = 0; i < startOffset; i++) {
    cells.push(new Date(year, month, 1 - (startOffset - i)));
  }
  for (let d = 1; d <= daysInMonth; d++) cells.push(new Date(year, month, d));
  // 补满 6 行
  while (cells.length < 42) {
    cells.push(new Date(year, month + 1, cells.length - startOffset - daysInMonth + 1));
  }

  const isToday = (d: Date) =>
    d.getFullYear() === today.getFullYear() &&
    d.getMonth() === today.getMonth() &&
    d.getDate() === today.getDate();

  const isSelected = (d: Date) =>
    !!selectedDate &&
    d.getFullYear() === selectedDate.getFullYear() &&
    d.getMonth() === selectedDate.getMonth() &&
    d.getDate() === selectedDate.getDate();

  const isCurMonth = (d: Date) => d.getMonth() === month;

  // 周末(日=0,六=6)红色
  const isWeekend = (d: Date) => d.getDay() === 0 || d.getDay() === 6;

  return (
    <div className="px-2 pt-2 pb-1 select-none">
      {/* 月份标题 */}
      <div className="mb-2 flex items-center justify-between">
        <span className="text-[13px] font-semibold text-ink-100">
          {t("calendar.mini_title").replace("{y}", String(year)).replace("{m}", String(month + 1))}
        </span>
        <div className="flex items-center gap-0.5">
          <button
            onClick={onPrevMonth}
            className="rounded p-0.5 text-ink-400 hover:bg-ink-850 hover:text-ink-100 cursor-pointer"
          >
            <ChevronLeft className="size-3.5" />
          </button>
          <button
            onClick={onNextMonth}
            className="rounded p-0.5 text-ink-400 hover:bg-ink-850 hover:text-ink-100 cursor-pointer"
          >
            <ChevronRight className="size-3.5" />
          </button>
        </div>
      </div>

      {/* 星期头 */}
      <div className="grid grid-cols-7 mb-1">
        {weekLabels.map((w, i) => {
          const isSun = weekStart === "mon" ? i === 6 : i === 0;
          const isSat = weekStart === "mon" ? i === 5 : i === 6;
          return (
            <div
              key={i}
              className={cn(
                "text-center text-[10px] font-medium py-0.5",
                isSun || isSat ? "text-red-500" : "text-ink-400"
              )}
            >
              {w}
            </div>
          );
        })}
      </div>

      {/* 日格子 */}
      <div className="grid grid-cols-7">
        {cells.map((d, i) => {
          if (!d) return <div key={i} />;
          const lunar = lunarText(d);
          const curMonth = isCurMonth(d);
          const todayD = isToday(d);
          const selectedD = isSelected(d);
          const weekend = isWeekend(d);

          return (
            <button
              key={i}
              onClick={() => onSelectDate(d)}
              className={cn(
                "flex flex-col items-center justify-center rounded cursor-pointer transition-colors",
                "h-7 w-full",
                selectedD && !todayD && "bg-blue-100 dark:bg-blue-900/40",
                !curMonth && "opacity-40"
              )}
            >
              <span
                className={cn(
                  "text-[11px] leading-none font-medium",
                  todayD
                    ? "flex h-5 w-5 items-center justify-center rounded-full bg-red-500 text-white font-bold"
                    : selectedD
                    ? "text-blue-600 dark:text-blue-400"
                    : weekend && curMonth
                    ? "text-red-500"
                    : "text-ink-200"
                )}
              >
                {d.getDate()}
              </span>
              {lunar && (
                <span
                  className={cn(
                    "text-[8px] leading-none mt-0.5 truncate max-w-full",
                    todayD
                      ? "text-red-400"
                      : weekend && curMonth
                      ? "text-red-400"
                      : "text-ink-400"
                  )}
                >
                  {lunar}
                </span>
              )}
            </button>
          );
        })}
      </div>
    </div>
  );
}
