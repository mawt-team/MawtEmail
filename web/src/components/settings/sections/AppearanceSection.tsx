import { useEffect, useRef, useState, useCallback } from "react";
import { Sun, Moon, Monitor, Upload, Image as ImageIcon } from "lucide-react";
import { Card, Select, cn } from "@/components/ui";
import {
  useThemeStore,
  type Accent,
  type FontOpt,
  type FontSizeOpt,
  type RadiusOpt,
  type ThemeMode,
} from "@/store/theme";
import { useI18n } from "@/i18n";
import { api } from "@/api/client";
import type { SetSave } from "./MailReadSection";

// 配色主题(与 index.css 的 data-accent 规则一一对应;custom=用户自定义主色/背景)
const ACCENTS: Accent[] = [
  "snow", "fog", "titanium", "graphite",
  "cobalt", "navy", "sky", "teal", "forest", "lime",
  "amber", "orange", "rose", "sakura", "violet",
  "custom",
];

// 界面字体分组(基础/中文/西文/等宽);mono 为 MawtEmail 默认字体(等宽),排首位
const FONT_GROUPS: { group: string; fonts: FontOpt[] }[] = [
  { group: "default", fonts: ["mono", "mawt", "system", "serif"] },
  {
    group: "cjk",
    fonts: ["yahei", "simsun", "simhei", "kaiti", "fangsong", "dengxian", "stxihei", "stkaiti", "stsong"],
  },
  {
    group: "latin",
    fonts: ["segoe", "arial", "calibri", "cambria", "georgia", "times", "verdana", "tahoma", "trebuchet", "impact", "garamond", "palatino", "franklin"],
  },
  { group: "mono", fonts: ["consolas", "courier", "lucida", "cascadia"] },
];

// ---- 外观:主题模式/配色/字体/圆角/语言,即时生效并本地持久化;
// 「应用并保存」把外观推送到服务端(多端共享);本地切换不被服务端覆盖 ----
export default function AppearancePage({ setSave }: { setSave: SetSave }) {
  const { t, lang, setLang } = useI18n();
  const mode = useThemeStore((s) => s.mode);
  const setMode = useThemeStore((s) => s.setMode);
  const accent = useThemeStore((s) => s.accent);
  const setAccent = useThemeStore((s) => s.setAccent);
  const customAccent = useThemeStore((s) => s.customAccent);
  const setCustomAccent = useThemeStore((s) => s.setCustomAccent);
  const customBg = useThemeStore((s) => s.customBg);
  const setCustomBg = useThemeStore((s) => s.setCustomBg);
  const bgFileRef = useRef<HTMLInputElement>(null);

  // 客户端压缩图片为 data URL(限 512KB),用于自定义背景
  const compressImage = useCallback((file: File): Promise<string> => {
    return new Promise((resolve, reject) => {
      if (!file.type.startsWith("image/")) {
        reject(new Error("not_image"));
        return;
      }
      const reader = new FileReader();
      reader.onload = () => {
        const img = new Image();
        img.onload = () => {
          const canvas = document.createElement("canvas");
          // 限制尺寸以控制 data URL 大小
          const maxDim = 1920;
          let { width, height } = img;
          if (width > maxDim || height > maxDim) {
            const scale = maxDim / Math.max(width, height);
            width = Math.round(width * scale);
            height = Math.round(height * scale);
          }
          canvas.width = width;
          canvas.height = height;
          const ctx = canvas.getContext("2d");
          if (!ctx) { reject(new Error("canvas")); return; }
          ctx.drawImage(img, 0, 0, width, height);
          // 逐步降质量直到 <512KB
          let quality = 0.85;
          let dataUrl = canvas.toDataURL("image/jpeg", quality);
          while (dataUrl.length > 512 * 1024 && quality > 0.1) {
            quality -= 0.15;
            dataUrl = canvas.toDataURL("image/jpeg", quality);
          }
          // 如果仍超限,进一步缩小尺寸
          while (dataUrl.length > 512 * 1024 && canvas.width > 200) {
            canvas.width = Math.round(canvas.width * 0.7);
            canvas.height = Math.round(canvas.height * 0.7);
            const ctx2 = canvas.getContext("2d");
            if (!ctx2) break;
            ctx2.drawImage(img, 0, 0, canvas.width, canvas.height);
            dataUrl = canvas.toDataURL("image/jpeg", 0.3);
          }
          resolve(dataUrl);
        };
        img.onerror = () => reject(new Error("load"));
        img.src = reader.result as string;
      };
      reader.onerror = () => reject(new Error("read"));
      reader.readAsDataURL(file);
    });
  }, []);

  const onPickBgImage = useCallback(async (e: React.ChangeEvent<HTMLInputElement>) => {
    const file = e.target.files?.[0];
    if (!file) return;
    try {
      const dataUrl = await compressImage(file);
      setCustomBg(dataUrl);
    } catch {
      // 压缩失败时静默
    }
    e.target.value = ""; // 重置以便重复选择同一文件
  }, [compressImage, setCustomBg]);
  const font = useThemeStore((s) => s.font);
  const setFont = useThemeStore((s) => s.setFont);
  const fontSize = useThemeStore((s) => s.fontSize);
  const setFontSize = useThemeStore((s) => s.setFontSize);
  const radius = useThemeStore((s) => s.radius);
  const setRadius = useThemeStore((s) => s.setRadius);
  const [density, setDensity] = useState("compact");
  // 进入页面时的外观快照(用于判定未保存修改;渲染期惰性初始化一次)
  const initRef = useRef<{ mode: ThemeMode; accent: Accent; font: FontOpt; fontSize: FontSizeOpt; radius: RadiusOpt; customAccent: string; customBg: string } | null>(null);
  if (!initRef.current) initRef.current = { mode, accent, font, fontSize, radius, customAccent, customBg };

  // 读取现有偏好(列表密度)
  useEffect(() => {
    api
      .get<{ list_density?: string }>("/prefs")
      .then((p) => {
        if (p?.list_density) setDensity(p.list_density);
      })
      .catch(() => {});
  }, []);

  // 保存偏好(密度)
  async function savePrefs(next: { list_density?: string }) {
    try {
      const current = await api.get<Record<string, unknown>>("/prefs");
      await api.put("/prefs", { ...current, ...next });
    } catch {
      /* 保存失败静默,不影响外观即时生效 */
    }
  }

  // 外观变化注册到底部操作栏(未修改时不启用)
  const base = initRef.current;
  const dirty =
    !!base &&
    (mode !== base.mode || accent !== base.accent || font !== base.font || fontSize !== base.fontSize || radius !== base.radius ||
      customAccent !== base.customAccent || customBg !== base.customBg);
  useEffect(() => {
    if (!dirty || !initRef.current) {
      setSave(null);
      return;
    }
    setSave(async () => {
      const current = await api.get<Record<string, unknown>>("/prefs");
      await api.put("/prefs", {
        ...current,
        appearance_mode: mode,
        appearance_accent: accent,
        appearance_font: font,
        appearance_font_size: fontSize,
        appearance_radius: radius,
        appearance_custom_accent: customAccent,
        appearance_custom_bg: customBg,
      });
      initRef.current = { mode, accent, font, fontSize, radius, customAccent, customBg }; // 保存后重置快照,按钮回到禁用态
    });
    return () => setSave(null);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [dirty, mode, accent, font, fontSize, radius, customAccent, customBg]);

  const modes: { key: ThemeMode; label: string; icon: typeof Sun }[] = [
    { key: "light", label: t("appearance.light"), icon: Sun },
    { key: "dark", label: t("appearance.dark"), icon: Moon },
    { key: "system", label: t("appearance.system"), icon: Monitor },
  ];
  const radiusOpts: { key: RadiusOpt; label: string; preview: number }[] = [
    { key: "none", label: t("appearance.radius_none"), preview: 0 },
    { key: "small", label: t("appearance.radius_small"), preview: 8 },
    { key: "large", label: t("appearance.radius_large"), preview: 16 },
  ];

  return (
    <>
      <Card>
        <div className="text-sm font-semibold text-ink-100">{t("appearance.mode")}</div>
        <div className="mt-3 flex gap-2">
          {modes.map((m) => (
            <button
              key={m.key}
              onClick={() => setMode(m.key)}
              className={cn(
                "flex flex-1 items-center justify-center gap-2 rounded-lg border px-3 py-2.5 text-xs transition-colors cursor-pointer",
                mode === m.key
                  ? "border-accent-500 bg-accent-500 font-medium text-on-accent"
                  : "border-ink-700 text-ink-300 hover:bg-ink-850 hover:text-ink-100"
              )}
            >
              <m.icon className="size-3.5" /> {m.label}
            </button>
          ))}
        </div>
      </Card>
      <Card>
        <div className="text-sm font-semibold text-ink-100">{t("appearance.theme")}</div>
        <div className="mt-3 flex flex-wrap gap-4">
          {ACCENTS.map((a) => (
            <button
              key={a}
              onClick={() => setAccent(a)}
              className="flex flex-col items-center gap-1.5 cursor-pointer"
              title={t(`appearance.accent_${a}`)}
            >
              <span
                data-chip={a}
                className={cn(
                  "accent-chip size-9 rounded-full border border-ink-600 transition-shadow",
                  accent === a && "ring-2 ring-accent-500 ring-offset-2 ring-offset-ink-900"
                )}
              />
              <span className={cn("text-[11px]", accent === a ? "font-medium text-ink-100" : "text-ink-400")}>
                {t(`appearance.accent_${a}`)}
              </span>
            </button>
          ))}
        </div>
      </Card>
      {accent === "custom" && (
        <Card>
          <div className="text-sm font-semibold text-ink-100">{t("appearance.custom_skin")}</div>
          <div className="mt-1 text-[11px] text-ink-500">{t("appearance.custom_skin_hint")}</div>
          <div className="mt-3 flex flex-wrap gap-4">
            <label className="flex flex-col items-center gap-1.5 cursor-pointer">
              <input
                type="color"
                value={customAccent}
                onChange={(e) => setCustomAccent(e.target.value)}
                className="size-9 cursor-pointer rounded-full border border-ink-600 bg-transparent"
              />
              <span className="text-[11px] text-ink-400">{t("appearance.custom_accent")}</span>
            </label>
            <label className="flex flex-col items-center gap-1.5 cursor-pointer">
              <input
                type="color"
                value={customBg.startsWith("#") ? customBg : "#1a1a2e"}
                onChange={(e) => setCustomBg(e.target.value)}
                className="size-9 cursor-pointer rounded-full border border-ink-600 bg-transparent"
              />
              <span className="text-[11px] text-ink-400">{t("appearance.custom_bg_color")}</span>
            </label>
            <div className="flex flex-col items-center gap-1.5">
              <button
                onClick={() => bgFileRef.current?.click()}
                className="flex size-9 items-center justify-center rounded-full border border-ink-600 text-ink-400 hover:bg-ink-850 hover:text-ink-100 cursor-pointer"
                title={t("appearance.custom_bg_upload")}
              >
                {customBg.startsWith("data:") ? <ImageIcon className="size-4" /> : <Upload className="size-4" />}
              </button>
              <span className="text-[11px] text-ink-400">{t("appearance.custom_bg_upload")}</span>
              <input ref={bgFileRef} type="file" accept="image/*" className="hidden" onChange={(e) => void onPickBgImage(e)} />
            </div>
            {customBg && (
              <button
                onClick={() => setCustomBg("")}
                className="self-center text-[11px] text-ink-400 hover:text-ink-100"
              >
                {t("appearance.custom_bg_clear")}
              </button>
            )}
          </div>
          {customBg.startsWith("data:") && (
            <div className="mt-2 text-[11px] text-ink-500">{t("appearance.custom_bg_image_hint")}</div>
          )}
        </Card>
      )}
      <Card>
        <div className="text-sm font-semibold text-ink-100">{t("appearance.font")}</div>
        <div className="mt-1 text-[11px] text-ink-500">{t("appearance.font_default_hint")}</div>
        <div className="mt-3">
          <Select value={font} onChange={(e) => setFont(e.target.value as FontOpt)}>
            {FONT_GROUPS.map((g) => (
              <optgroup key={g.group} label={t(`appearance.font_group_${g.group}`)}>
                {g.fonts.map((f) => (
                  <option key={f} value={f}>
                    {t(`appearance.font_${f}`)}
                  </option>
                ))}
              </optgroup>
            ))}
          </Select>
        </div>
        <div className="mt-3 text-[11px] text-ink-500">{t("appearance.font_size")}</div>
        <div className="mt-2 flex gap-2">
          {(["small", "medium", "large", "xlarge"] as FontSizeOpt[]).map((fs) => (
            <button
              key={fs}
              onClick={() => setFontSize(fs)}
              className={cn(
                "flex flex-1 items-center justify-center rounded-lg border px-3 py-2 text-xs transition-colors cursor-pointer",
                fontSize === fs
                  ? "border-accent-500 bg-accent-500 font-medium text-on-accent"
                  : "border-ink-700 text-ink-300 hover:bg-ink-850 hover:text-ink-100"
              )}
            >
              {t(`appearance.font_size_${fs}`)}
            </button>
          ))}
        </div>
      </Card>
      <Card>
        <div className="text-sm font-semibold text-ink-100">{t("appearance.radius")}</div>
        <div className="mt-3 flex gap-2">
          {radiusOpts.map((r) => (
            <button
              key={r.key}
              onClick={() => setRadius(r.key)}
              className={cn(
                "flex flex-1 flex-col items-center gap-2 rounded-lg border px-3 py-3 transition-colors cursor-pointer",
                radius === r.key
                  ? "border-accent-500"
                  : "border-ink-700 hover:bg-ink-850"
              )}
            >
              <span
                className="block h-8 w-14 border border-ink-500 bg-ink-850"
                style={{ borderRadius: r.preview }}
              />
              <span className={cn("text-[11px]", radius === r.key ? "font-medium text-ink-100" : "text-ink-400")}>
                {r.label}
              </span>
            </button>
          ))}
        </div>
      </Card>
      <Card>
        <div className="text-sm font-semibold text-ink-100">{t("appearance.lang")}</div>
        <div className="mt-3">
          <Select value={lang} onChange={(e) => setLang(e.target.value as "zh" | "en")}>
            <option value="zh">简体中文</option>
            <option value="en">English</option>
          </Select>
        </div>
      </Card>
      <Card>
        <div className="text-sm font-semibold text-ink-100">{t("appearance.density")}</div>
        <div className="mt-3">
          <Select
            value={density}
            onChange={(e) => {
              setDensity(e.target.value);
              void savePrefs({ list_density: e.target.value });
            }}
          >
            <option value="compact">{t("appearance.density_compact")}</option>
            <option value="comfortable">{t("appearance.density_comfortable")}</option>
          </Select>
        </div>
      </Card>
    </>
  );
}
