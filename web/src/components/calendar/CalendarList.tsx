import { useState } from "react";
import { ChevronDown, ChevronRight } from "lucide-react";
import { cn } from "@/components/ui";
import { useI18n } from "@/i18n";

// 我的日历分类(对标网易「大师号」)——纯静态图例,事件无分类字段,不可勾选切换
export interface MyCalendarItem {
  id: string;
  label: string;
  color: string; // tailwind bg class 或 hex
}

// 其他日历(共享日历属主,可勾选显隐)
export interface OtherCalendarItem {
  id: string;
  label: string; // 显示名 / 邮箱地址
  checked: boolean;
}

interface CalendarListProps {
  myCalendars: MyCalendarItem[];
  otherCalendars: OtherCalendarItem[];
  onToggleOther: (id: string) => void;
  accountName: string; // 账号组名(对标"大师号")
}

// 彩色复选框:勾选时显示对应颜色背景
function ColorCheckbox({ color, checked, onChange }: { color: string; checked: boolean; onChange: () => void }) {
  return (
    <button
      type="button"
      onClick={onChange}
      className={cn(
        "flex h-4 w-4 shrink-0 items-center justify-center rounded-sm border-2 cursor-pointer transition-colors",
        checked ? "border-transparent" : "border-ink-400 bg-transparent"
      )}
      style={checked ? { backgroundColor: color, borderColor: color } : {}}
    >
      {checked && (
        <svg className="size-2.5 text-white" viewBox="0 0 12 12" fill="none">
          <path d="M2 6l3 3 5-5" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" />
        </svg>
      )}
    </button>
  );
}

export default function CalendarList({
  myCalendars,
  otherCalendars,
  onToggleOther,
  accountName,
}: CalendarListProps) {
  const { t } = useI18n();
  const [otherExpanded, setOtherExpanded] = useState(true);

  return (
    <div className="px-2 py-2 space-y-3 select-none">
      {/* 我的日历(大师号)——分类图例,静态展示 */}
      <div>
        <div className="mb-1.5 px-1 text-[11px] text-ink-400">{accountName}</div>
        <div className="space-y-0.5">
          {myCalendars.map((cal) => (
            <div
              key={cal.id}
              className="flex w-full items-center gap-2 rounded px-1 py-1 text-[13px] text-ink-300"
            >
              <span
                className="h-4 w-4 shrink-0 rounded-sm"
                style={{ backgroundColor: cal.color, borderColor: cal.color }}
              />
              <span>{cal.label}</span>
            </div>
          ))}
        </div>
      </div>

      {/* 其他日历(共享) */}
      <div>
        <button
          type="button"
          onClick={() => setOtherExpanded((v) => !v)}
          className="flex w-full items-center gap-1 rounded px-1 py-0.5 text-[13px] text-ink-300 hover:bg-ink-850 cursor-pointer transition-colors"
        >
          {otherExpanded ? (
            <ChevronDown className="size-3.5 shrink-0" />
          ) : (
            <ChevronRight className="size-3.5 shrink-0" />
          )}
          <span>{t("calendar.other_calendars")}</span>
        </button>

        {otherExpanded && (
          <div className="mt-0.5 space-y-0.5">
            {otherCalendars.length === 0 ? (
              <div className="px-4 py-1 text-[11px] text-ink-400">{t("calendar.no_other")}</div>
            ) : (
              otherCalendars.map((cal) => (
                <button
                  key={cal.id}
                  type="button"
                  onClick={() => onToggleOther(cal.id)}
                  className="flex w-full items-center gap-2 rounded px-2 py-1 text-[13px] text-ink-300 hover:bg-ink-850 cursor-pointer transition-colors"
                >
                  <ColorCheckbox
                    color="#8b8b8b"
                    checked={cal.checked}
                    onChange={() => onToggleOther(cal.id)}
                  />
                  <span className="truncate">{cal.label}</span>
                </button>
              ))
            )}
            {otherCalendars.length > 0 && (
              <button
                type="button"
                onClick={() => setOtherExpanded(false)}
                className="w-full text-center text-[11px] text-ink-400 hover:text-ink-300 cursor-pointer py-1"
              >
                ∧ {t("calendar.collapse")}
              </button>
            )}
          </div>
        )}
      </div>
    </div>
  );
}
