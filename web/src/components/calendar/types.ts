// 日历组件公共类型
export interface CalEvent {
  id: number;
  title: string;
  description: string;
  start_at: string;
  end_at: string;
  all_day: boolean;
  remind_minutes: number;
}

export type CalendarView = "day" | "week" | "month";
