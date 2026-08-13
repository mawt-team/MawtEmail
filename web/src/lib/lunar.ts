// 农历/节气/节日工具 (1900-2100 简化实现)
// 用于日历视图显示农历日期与常见节日,不追求天文级精度。

const LUNAR_MONTH_NAMES = [
  "正月", "二月", "三月", "四月", "五月", "六月",
  "七月", "八月", "九月", "十月", "冬月", "腊月",
];

const LUNAR_DAY_NAMES = [
  "初一", "初二", "初三", "初四", "初五", "初六", "初七", "初八", "初九", "初十",
  "十一", "十二", "十三", "十四", "十五", "十六", "十七", "十八", "十九", "二十",
  "廿一", "廿二", "廿三", "廿四", "廿五", "廿六", "廿七", "廿八", "廿九", "三十",
];

const GAN = ["甲", "乙", "丙", "丁", "戊", "己", "庚", "辛", "壬", "癸"];
const ZHI = ["子", "丑", "寅", "卯", "辰", "巳", "午", "未", "申", "酉", "戌", "亥"];

// 1900-2100 每年农历编码(从 1900 年开始):
// 低 4bit=闰月(0 无), 接下来 12bit=每月大小(1=30 天), 第 17bit=闰月大小
const LUNAR_INFO: number[] = [
  0x04bd8,0x04ae0,0x0a570,0x054d5,0x0d260,0x0d950,0x16554,0x056a0,0x09ad0,0x055d2,
  0x04ae0,0x0a5b6,0x0a4d0,0x0d250,0x1d255,0x0b540,0x0d6a0,0x0ada2,0x095b0,0x14977,
  0x04970,0x0a4b0,0x0b4b5,0x06a50,0x06d40,0x1ab54,0x02b60,0x09570,0x052f2,0x04970,
  0x06566,0x0d4a0,0x0ea50,0x06e95,0x05ad0,0x02b60,0x186e3,0x092e0,0x1c8d7,0x0c950,
  0x0d4a0,0x1d8a6,0x0b550,0x056a0,0x1a5b4,0x025d0,0x092d0,0x0d2b2,0x0a950,0x0b557,
  0x06ca0,0x0b550,0x15355,0x04da0,0x0a5d0,0x14573,0x052d0,0x0a9a8,0x0e950,0x06aa0,
  0x0aea6,0x0ab50,0x04b60,0x0aae4,0x0a570,0x05260,0x0f263,0x0d950,0x05b57,0x056a0,
  0x096d0,0x04dd5,0x04ad0,0x0a4d0,0x0d4d4,0x0d250,0x0d558,0x0b540,0x0b5a0,0x195a6,
  0x095b0,0x049b0,0x0a974,0x0a4b0,0x0b27a,0x06a50,0x06d40,0x0af46,0x0ab60,0x09570,
  0x04af5,0x04970,0x064b0,0x074a3,0x0ea50,0x06b58,0x055c0,0x0ab60,0x096d5,0x092e0,
  0x0c960,0x0d954,0x0d4a0,0x0da50,0x07552,0x056a0,0x0abb7,0x025d0,0x092d0,0x0cab5,
  0x0a950,0x0b4a0,0x0baa4,0x0ad50,0x055d9,0x04ba0,0x0a5b0,0x15176,0x052b0,0x0a930,
  0x07954,0x06aa0,0x0ad50,0x05b52,0x04b60,0x0a6e6,0x0a4e0,0x0d260,0x0ea65,0x0d530,
  0x05aa0,0x076a3,0x096d0,0x04bd7,0x04ad0,0x0a4d0,0x1d0b6,0x0d250,0x0d520,0x0dd45,
  0x0b5a0,0x056d0,0x055b2,0x049b0,0x0a577,0x0a4b0,0x0aa50,0x1b255,0x06d20,0x0ada0,
  0x14b63,0x09370,0x049f8,0x04970,0x064b0,0x168a6,0x0ea50,0x06b20,0x1a6c4,0x0aae0,
  0x0a2e0,0x0d2e3,0x0c960,0x0d557,0x0d4a0,0x0da50,0x05d55,0x056a0,0x0a6d0,0x055d4,
  0x052d0,0x0a9b8,0x0a950,0x0b4a0,0x0b6a6,0x0ad50,0x055a0,0x0aba4,0x0a5b0,0x052b0,
  0x0b273,0x06930,0x07337,0x06aa0,0x0ad50,0x14b55,0x04b60,0x0a570,0x054e4,0x0d160,
  0x0e968,0x0d520,0x0daa0,0x16aa6,0x056d0,0x04ae0,0x0a9d4,0x0a2d0,0x0d150,0x0f252,
  0x0d520,
];

function lunarYearInfo(year: number) {
  return LUNAR_INFO[year - 1900];
}

function lunarMonthDays(year: number, month: number, isLeap = false): number {
  const info = lunarYearInfo(year);
  if (isLeap) {
    const leapMonth = info & 0xf;
    if (leapMonth === 0 || leapMonth !== month) return 0;
    return (info & 0x10000) ? 30 : 29;
  }
  return (info >> (4 + month)) & 1 ? 30 : 29;
}

function leapMonthOfYear(year: number): number {
  return lunarYearInfo(year) & 0xf;
}

// 1900 年正月初一为 1900-01-31
const BASE_DATE = new Date(1900, 0, 31);

export interface LunarDate {
  year: number;
  month: number; // 0-11, 实际月份索引
  day: number;   // 1-30
  isLeap: boolean;
  yearGanZhi: string;
  monthName: string;
  dayName: string;
}

export function getLunarDate(date: Date): LunarDate | null {
  const y = date.getFullYear();
  if (y < 1900 || y > 2100) return null;
  let days = Math.floor((date.getTime() - BASE_DATE.getTime()) / 86400000);
  let lunarYear = 1900;
  while (lunarYear <= 2100) {
    const yearDays = lunarYearDays(lunarYear);
    if (days < yearDays) break;
    days -= yearDays;
    lunarYear++;
  }
  if (lunarYear > 2100) return null;

  const leap = leapMonthOfYear(lunarYear);
  let lunarMonth = 0;
  let isLeap = false;
  while (lunarMonth < 12) {
    const normalDays = lunarMonthDays(lunarYear, lunarMonth);
    if (days < normalDays) break;
    days -= normalDays;
    lunarMonth++;
    if (leap === lunarMonth) {
      const leapDays = lunarMonthDays(lunarYear, lunarMonth, true);
      if (days < leapDays) {
        isLeap = true;
        break;
      }
      days -= leapDays;
      lunarMonth++;
    }
  }

  const lunarDay = days + 1;
  const gz = (lunarYear - 4) % 60;
  return {
    year: lunarYear,
    month: lunarMonth,
    day: lunarDay,
    isLeap,
    yearGanZhi: GAN[gz % 10] + ZHI[gz % 12],
    monthName: (isLeap ? "闰" : "") + LUNAR_MONTH_NAMES[lunarMonth],
    dayName: LUNAR_DAY_NAMES[lunarDay - 1],
  };
}

function lunarYearDays(year: number): number {
  let days = 0;
  for (let m = 0; m < 12; m++) days += lunarMonthDays(year, m);
  const leap = leapMonthOfYear(year);
  if (leap > 0) days += lunarMonthDays(year, leap, true);
  return days;
}

// 常见农历节日(按 月-日 )
const LUNAR_FESTIVALS: Record<string, string> = {
  "1-1": "春节", "1-15": "元宵", "5-5": "端午", "7-7": "七夕",
  "7-15": "中元", "8-15": "中秋", "9-9": "重阳", "12-8": "腊八",
};

// 常见公历节日(按 月-日 )
const SOLAR_FESTIVALS: Record<string, string> = {
  "1-1": "元旦", "2-14": "情人节", "3-8": "妇女节", "4-1": "愚人节",
  "5-1": "劳动节", "6-1": "儿童节", "10-1": "国庆节", "12-25": "圣诞节",
};

// 二十四节气近似日期(按年份从 1900 起算的累积天数偏移)
// 采用简化的 C 值表,对 1900-2100 足够使用
const TERM_C: number[] = [
  6.11,20.84, // 小寒 大寒
  4.63,19.36, // 立春 雨水
  6.04,21.05, // 惊蛰 春分
  5.06,20.08, // 清明 谷雨
  6.04,21.04, // 立夏 小满
  6.02,21.37, // 芒种 夏至
  7.29,23.13, // 小暑 大暑
  8.02,23.73, // 立秋 处暑
  8.44,23.89, // 白露 秋分
  9.10,24.22, // 寒露 霜降
  8.35,22.60, // 立冬 小雪
  7.52,22.20, // 大雪 冬至
];
const TERM_NAMES = [
  "小寒","大寒","立春","雨水","惊蛰","春分","清明","谷雨","立夏","小满","芒种","夏至",
  "小暑","大暑","立秋","处暑","白露","秋分","寒露","霜降","立冬","小雪","大雪","冬至",
];

// 返回该日期的主要节日/节气标签(一个),优先级:节气 > 农历节日 > 公历节日
export function getFestival(date: Date): string | null {
  const m = date.getMonth() + 1;
  const d = date.getDate();

  // 节气(简化计算)
  const term = getSolarTerm(date);
  if (term) return term;

  const lunar = getLunarDate(date);
  if (lunar) {
    const key = `${lunar.month + 1}-${lunar.day}`;
    if (LUNAR_FESTIVALS[key]) return LUNAR_FESTIVALS[key];
    // 除夕:腊月二十九或三十
    if (lunar.month === 11) {
      const lastDay = lunarMonthDays(lunar.year, 11);
      if (lunar.day === lastDay) return "除夕";
    }
  }

  const solarKey = `${m}-${d}`;
  if (SOLAR_FESTIVALS[solarKey]) return SOLAR_FESTIVALS[solarKey];
  return null;
}

// 获取节气名称,若当天不是节气则返回 null
function getSolarTerm(date: Date): string | null {
  const y = date.getFullYear();
  if (y < 1900 || y > 2100) return null;
  for (let i = 0; i < 24; i++) {
    // 每条 TERM_C 对应月份 = floor(i/2),i 从 0 开始对应 1 月
    const month = Math.floor(i / 2);
    const c = TERM_C[i];
    const yOff = y - 1900;
    const day = Math.floor(c + yOff * 0.2422 - Math.floor(yOff / 4));
    const termDate = new Date(y, month, day);
    if (
      termDate.getFullYear() === date.getFullYear() &&
      termDate.getMonth() === date.getMonth() &&
      termDate.getDate() === date.getDate()
    ) {
      return TERM_NAMES[i];
    }
  }
  return null;
}

// 用于 UI 显示的短农历文本:节日优先,否则显示农历日名
export function lunarText(date: Date): string {
  const festival = getFestival(date);
  if (festival) return festival;
  const lunar = getLunarDate(date);
  if (!lunar) return "";
  // 初一显示月份名
  if (lunar.day === 1) return lunar.monthName;
  return lunar.dayName;
}
