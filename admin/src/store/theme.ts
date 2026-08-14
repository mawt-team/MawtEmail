import { create } from "zustand";
import { persist } from "zustand/middleware";

// 管理端外观(与客户端同一套方案 G 令牌;15 配色 / 30 字体 / 圆角 / 自定义皮肤)
export type Theme = "dark" | "light";
export type ThemeMode = Theme | "system"; // 主题模式:亮色/暗色/跟随系统
export type Accent =
  | "snow" | "fog" | "titanium" | "graphite" // 灰阶表面(黑白极简)
  | "cobalt" | "navy" | "sky" | "teal" | "forest" | "lime" // 冷色系
  | "amber" | "orange" | "rose" | "sakura" | "violet" // 暖色/紫系
  | "custom"; // 自定义主色与背景
export type FontOpt =
  | "mawt" | "system" | "serif" | "mono" // 默认组(mono=等宽,为 MawtEmail 默认字体)
  | "yahei" | "simsun" | "simhei" | "kaiti" | "fangsong" | "dengxian" | "stxihei" | "stkaiti" | "stsong" // 中文字体
  | "segoe" | "arial" | "calibri" | "cambria" | "georgia" | "times" | "verdana" | "tahoma" | "trebuchet" | "impact" | "garamond" | "palatino" | "franklin" // 西文字体
  | "consolas" | "courier" | "lucida" | "cascadia"; // 等宽字体
export type RadiusOpt = "none" | "small" | "large"; // 圆角样式
export type FontSizeOpt = "small" | "medium" | "large" | "xlarge"; // 界面字体大小档位(medium=16px 基线)

export interface Appearance {
  mode: ThemeMode;
  accent: Accent;
  font: FontOpt;
  fontSize: FontSizeOpt;
  radius: RadiusOpt;
  customAccent: string; // 自定义主色 hex(accent=custom 时生效)
  customBg: string;     // 自定义背景:hex 纯色或 data:image/* 图片 URL(accent=custom 时生效,空=默认)
}

interface ThemeState extends Appearance {
  theme: Theme; // 当前实际生效主题(mode=system 时由系统偏好解析)
  setMode: (m: ThemeMode) => void;
  setAccent: (a: Accent) => void;
  setFont: (f: FontOpt) => void;
  setFontSize: (f: FontSizeOpt) => void;
  setRadius: (r: RadiusOpt) => void;
  setCustomAccent: (c: string) => void;
  setCustomBg: (c: string) => void;
  toggle: () => void;
}

// 系统暗色偏好查询(测试环境可能无 matchMedia)
function systemDark(): boolean {
  return typeof window !== "undefined" && !!window.matchMedia?.("(prefers-color-scheme: dark)").matches;
}

export function resolveTheme(mode: ThemeMode): Theme {
  return mode === "system" ? (systemDark() ? "dark" : "light") : mode;
}

// 外观偏好本地持久化;默认亮色 + 洁白配色 + 等宽字体 + 标准字号 + 小圆角(方案 G 基线)
// 「应用并保存」时随 PUT /prefs 写入 user_prefs(与客户端同一账号共享)。
export const useThemeStore = create<ThemeState>()(
  persist(
    (set) => ({
      mode: "light",
      theme: "light",
      accent: "snow",
      font: "mono",
      fontSize: "medium",
      radius: "small",
      customAccent: "#4f46e5",
      customBg: "",
      setMode: (mode) => set({ mode, theme: resolveTheme(mode) }),
      setAccent: (accent) => set({ accent }),
      setFont: (font) => set({ font }),
      setFontSize: (fontSize) => set({ fontSize }),
      setRadius: (radius) => set({ radius }),
      setCustomAccent: (customAccent) => set({ customAccent }),
      setCustomBg: (customBg) => set({ customBg }),
      // 快捷切换(顶栏图标):在亮/暗间反转,并固定为手动模式
      toggle: () =>
        set((s) => {
          const next: Theme = s.theme === "dark" ? "light" : "dark";
          return { mode: next, theme: next };
        }),
    }),
    {
      name: "mawtemail-admin-theme",
      version: 1,
      // 旧版只存 { theme };升级映射为 mode
      migrate: (persisted, version) => {
        const p = persisted as Partial<ThemeState>;
        if (version < 1 && !p.mode) p.mode = p.theme === "dark" ? "dark" : "light";
        return p;
      },
    }
  )
);

// 跟随系统:系统外观变化且处于 system 模式时同步解析主题
if (typeof window !== "undefined" && window.matchMedia) {
  window.matchMedia("(prefers-color-scheme: dark)").addEventListener("change", () => {
    const s = useThemeStore.getState();
    if (s.mode === "system") useThemeStore.setState({ theme: resolveTheme("system") });
  });
}

// 把外观应用到 <html data-*>,驱动 CSS 变量切换(与客户端同一套逻辑)
export function applyAppearance(s: Appearance & { theme: Theme }) {
  const el = document.documentElement;
  el.dataset.theme = s.theme;
  el.dataset.accent = s.accent;
  el.dataset.font = s.font;
  el.dataset.fontSize = s.fontSize;
  el.dataset.radius = s.radius;
  // 自定义皮肤:覆盖 accent CSS 变量(仅接受 #RRGGBB 色值,防注入 url() 等任意 CSS)
  if (s.accent === "custom" && s.customAccent && /^#[0-9a-fA-F]{6}$/.test(s.customAccent.trim())) {
    const accent = s.customAccent.trim();
    el.style.setProperty("--t-accent-600", accent);
    el.style.setProperty("--t-accent-500", accent);
    el.style.setProperty("--t-accent-400", accent);
    el.style.setProperty("--t-accent-300", accent);
  } else {
    el.style.removeProperty("--t-accent-600");
    el.style.removeProperty("--t-accent-500");
    el.style.removeProperty("--t-accent-400");
    el.style.removeProperty("--t-accent-300");
  }
  // 自定义背景:纯色覆盖 ink 表面色,图片则设 body 背景层
  // 仅接受合法图片 data URL 或 hex 色值,防任意字符串注入 CSS url()
  if (s.accent === "custom" && s.customBg) {
    const bg = s.customBg.trim();
    // 校验完整 base64 主体字符集,防 data URL 前缀后拼接任意 CSS 载荷
    const isImage = /^data:image\/(png|jpe?g|gif|webp);base64,[A-Za-z0-9+/=]+$/i.test(bg);
    const isColor = /^#[0-9a-fA-F]{3,8}$/.test(bg);
    if (isImage) {
      el.style.removeProperty("--t-ink-950");
      el.style.removeProperty("--t-ink-900");
      document.body.style.backgroundImage = `url("${bg}")`;
      document.body.style.backgroundSize = "cover";
      document.body.style.backgroundPosition = "center";
      document.body.style.backgroundAttachment = "fixed";
    } else if (isColor) {
      el.style.setProperty("--t-ink-950", bg);
      el.style.setProperty("--t-ink-900", bg);
      document.body.style.backgroundImage = "";
      document.body.style.backgroundSize = "";
      document.body.style.backgroundPosition = "";
      document.body.style.backgroundAttachment = "";
    }
  } else {
    el.style.removeProperty("--t-ink-950");
    el.style.removeProperty("--t-ink-900");
    document.body.style.backgroundImage = "";
    document.body.style.backgroundSize = "";
    document.body.style.backgroundPosition = "";
    document.body.style.backgroundAttachment = "";
  }
}
