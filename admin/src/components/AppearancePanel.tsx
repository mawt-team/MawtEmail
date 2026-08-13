import { useEffect, useRef, useState } from "react";
import { ImagePlus, Trash2 } from "lucide-react";
import { api, type UserPrefs } from "@/api/client";
import { Button, FieldRow, Select, SlidePanel, toast, cn } from "@/components/ui";
import { useI18n } from "@/i18n";
import {
  useThemeStore,
  type Accent,
  type FontOpt,
  type FontSizeOpt,
  type RadiusOpt,
  type ThemeMode,
} from "@/store/theme";

// 配色主题(与 index.css 的 data-accent 规则一一对应;custom=用户自定义主色/背景)
const ACCENTS: Accent[] = [
  "snow", "fog", "titanium", "graphite",
  "cobalt", "navy", "sky", "teal", "forest", "lime",
  "amber", "orange", "rose", "sakura", "violet",
];

// 界面字体分组(与 index.css 的 data-font 规则一一对应)
const FONT_GROUPS: { label: string; fonts: FontOpt[] }[] = [
  { label: "default", fonts: ["mawt", "system", "serif", "mono"] },
  { label: "cjk", fonts: ["yahei", "simsun", "simhei", "kaiti", "fangsong", "dengxian", "stxihei", "stkaiti", "stsong"] },
  { label: "latin", fonts: ["segoe", "arial", "calibri", "cambria", "georgia", "times", "verdana", "tahoma", "trebuchet", "impact", "garamond", "palatino", "franklin"] },
  { label: "mono", fonts: ["consolas", "courier", "lucida", "cascadia"] },
];

const RADII: { key: RadiusOpt; label: string }[] = [
  { key: "none", label: "radius_none" },
  { key: "small", label: "radius_small" },
  { key: "large", label: "radius_large" },
];

// 头像压缩为 128px data URL(与客户端 ProfileSection 同规则)
function fileToAvatar(file: File): Promise<string> {
  return new Promise((resolve, reject) => {
    const img = new Image();
    img.onload = () => {
      const size = 128;
      const canvas = document.createElement("canvas");
      canvas.width = size;
      canvas.height = size;
      const ctx = canvas.getContext("2d");
      if (!ctx) { reject(new Error("canvas unavailable")); return; }
      const side = Math.min(img.width, img.height);
      ctx.drawImage(img, (img.width - side) / 2, (img.height - side) / 2, side, side, 0, 0, size, size);
      resolve(canvas.toDataURL("image/png"));
    };
    img.onerror = () => reject(new Error("image decode failed"));
    img.src = URL.createObjectURL(file);
  });
}

// 背景图片压缩为 ≤512KB 的 data URL
function fileToBg(file: File): Promise<string> {
  return new Promise((resolve, reject) => {
    const img = new Image();
    img.onload = () => {
      const maxW = 1600;
      const scale = Math.min(1, maxW / img.width);
      const canvas = document.createElement("canvas");
      canvas.width = Math.round(img.width * scale);
      canvas.height = Math.round(img.height * scale);
      const ctx = canvas.getContext("2d");
      if (!ctx) { reject(new Error("canvas unavailable")); return; }
      ctx.drawImage(img, 0, 0, canvas.width, canvas.height);
      let url = canvas.toDataURL("image/jpeg", 0.82);
      // 压缩仍超限时逐级降质
      for (let q = 0.7; q >= 0.3 && url.length > 512 * 1024; q -= 0.2) {
        url = canvas.toDataURL("image/jpeg", q);
      }
      resolve(url);
    };
    img.onerror = () => reject(new Error("image decode failed"));
    img.src = URL.createObjectURL(file);
  });
}

// AppearancePanel:管理端外观设置(头像/主题模式/15 配色/30 字体/圆角/自定义主色/背景)。
// 「应用并保存」把外观与头像写入 user_prefs(数据库,与客户端同一账号共享)。
export default function AppearancePanel({ open, onClose }: { open: boolean; onClose: () => void }) {
  const { t } = useI18n();
  const s = useThemeStore();
  const [busy, setBusy] = useState(false);
  const avatarRef = useRef<HTMLInputElement>(null);
  const bgRef = useRef<HTMLInputElement>(null);
  // 服务端 avatar(保存后更新,顶栏头像即时生效)
  const [avatar, setAvatar] = useState("");

  useEffect(() => {
    if (!open) return;
    // 打开时拉取服务端偏好:头像显示 + 本地未设置过外观时用服务端值
    api
      .get<UserPrefs>("/prefs")
      .then((p) => {
        if (p?.avatar) setAvatar(p.avatar);
        const local = useThemeStore.getState();
        const hasLocal = !!localStorage.getItem("mawtemail-admin-theme");
        if (!hasLocal && p) {
          const next: Partial<typeof local> = {};
          if (p.appearance_mode) next.mode = p.appearance_mode as ThemeMode;
          if (p.appearance_accent) next.accent = p.appearance_accent as Accent;
          if (p.appearance_font) next.font = p.appearance_font as FontOpt;
          if (p.appearance_font_size) next.fontSize = p.appearance_font_size as FontSizeOpt;
          if (p.appearance_radius) next.radius = p.appearance_radius as RadiusOpt;
          if (p.appearance_custom_accent) next.customAccent = p.appearance_custom_accent;
          if (p.appearance_custom_bg) next.customBg = p.appearance_custom_bg;
          useThemeStore.setState(next);
        }
      })
      .catch(() => {});
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [open]);

  // 应用并保存:外观字段 + 头像一并写入 user_prefs
  async function save() {
    setBusy(true);
    try {
      const cur = await api.get<Record<string, unknown>>("/prefs");
      await api.put("/prefs", {
        ...cur,
        appearance_mode: s.mode,
        appearance_accent: s.accent,
        appearance_font: s.font,
        appearance_font_size: s.fontSize,
        appearance_radius: s.radius,
        appearance_custom_accent: s.customAccent,
        appearance_custom_bg: s.customBg,
        avatar: avatar || undefined,
      });
      toast(t("appearance.saved"));
    } catch (e) {
      toast(e instanceof Error ? e.message : t("appearance.save_failed"));
    } finally {
      setBusy(false);
    }
  }

  async function pickAvatar(file: File | undefined) {
    if (!file) return;
    try {
      const dataUrl = await fileToAvatar(file);
      setAvatar(dataUrl);
      toast(t("appearance.avatar_ready"));
    } catch {
      toast(t("appearance.avatar_invalid"));
    }
  }

  async function pickBg(file: File | undefined) {
    if (!file) return;
    try {
      const dataUrl = await fileToBg(file);
      s.setCustomBg(dataUrl);
      s.setAccent("custom");
      toast(t("appearance.bg_ready"));
    } catch {
      toast(t("appearance.avatar_invalid"));
    }
  }

  return (
    <SlidePanel open={open} title={t("appearance.title")} onClose={onClose} width="max-w-lg">
      <div className="space-y-5">
        {/* 头像 */}
        <FieldRow label={t("appearance.avatar")} hint={t("appearance.avatar_hint")}>
          <div className="flex items-center gap-3">
            {avatar ? (
              <img src={avatar} alt="avatar" className="size-12 rounded-full border border-ink-700 object-cover" />
            ) : (
              <div className="flex size-12 items-center justify-center rounded-full bg-accent-500 text-sm font-semibold text-on-accent">
                A
              </div>
            )}
            <input ref={avatarRef} type="file" accept="image/*" className="hidden" onChange={(e) => void pickAvatar(e.target.files?.[0])} />
            <Button variant="outline" size="sm" onClick={() => avatarRef.current?.click()}>
              <ImagePlus className="size-3.5" /> {t("appearance.upload_avatar")}
            </Button>
            {avatar && (
              <Button variant="ghost" size="sm" onClick={() => setAvatar("")}>
                <Trash2 className="size-3.5" /> {t("appearance.remove_avatar")}
              </Button>
            )}
          </div>
        </FieldRow>

        {/* 主题模式 */}
        <FieldRow label={t("appearance.mode")}>
          <div className="flex flex-wrap gap-2">
            {(["light", "dark", "system"] as ThemeMode[]).map((m) => (
              <button
                key={m}
                onClick={() => s.setMode(m)}
                className={cn(
                  "rounded-lg border px-3 py-1.5 text-xs cursor-pointer transition-colors",
                  s.mode === m ? "border-accent-500 bg-accent-500 text-on-accent" : "border-ink-700 text-ink-300 hover:bg-ink-850"
                )}
              >
                {t(`appearance.mode_${m}`)}
              </button>
            ))}
          </div>
        </FieldRow>

        {/* 配色主题 */}
        <FieldRow label={t("appearance.accent")}>
          <div className="flex flex-wrap gap-2">
            {ACCENTS.map((a) => (
              <button
                key={a}
                title={t(`appearance.accent_${a}`)}
                onClick={() => s.setAccent(a)}
                className={cn(
                  "size-7 rounded-full border-2 cursor-pointer transition-all",
                  s.accent === a ? "border-accent-500 ring-2 ring-accent-500/30" : "border-ink-700 hover:border-ink-500"
                )}
              >
                <span className={cn("block size-full rounded-full accent-chip", a === "snow" && "bg-ink-100")} data-chip={a} />
              </button>
            ))}
            <button
              onClick={() => s.setAccent("custom")}
              className={cn(
                "rounded-lg border px-2.5 py-1 text-xs cursor-pointer",
                s.accent === "custom" ? "border-accent-500 bg-accent-500 text-on-accent" : "border-ink-700 text-ink-300 hover:bg-ink-850"
              )}
            >
              {t("appearance.accent_custom")}
            </button>
          </div>
        </FieldRow>

        {/* 界面字体 */}
        <FieldRow label={t("appearance.font")}>
          <Select value={s.font} onChange={(e) => s.setFont(e.target.value as FontOpt)}>
            {FONT_GROUPS.map((g) => (
              <optgroup key={g.label} label={t(`appearance.font_group_${g.label}`)}>
                {g.fonts.map((f) => (
                  <option key={f} value={f}>{t(`appearance.font_${f}`)}</option>
                ))}
              </optgroup>
            ))}
          </Select>
        </FieldRow>

        {/* 界面字体大小 */}
        <FieldRow label={t("appearance.font_size")}>
          <div className="flex flex-wrap gap-2">
            {(["small", "medium", "large", "xlarge"] as FontSizeOpt[]).map((fs) => (
              <button
                key={fs}
                onClick={() => s.setFontSize(fs)}
                className={cn(
                  "rounded-lg border px-3 py-1.5 text-xs cursor-pointer transition-colors",
                  s.fontSize === fs ? "border-accent-500 bg-accent-500 text-on-accent" : "border-ink-700 text-ink-300 hover:bg-ink-850"
                )}
              >
                {t(`appearance.font_size_${fs}`)}
              </button>
            ))}
          </div>
        </FieldRow>

        {/* 圆角样式 */}
        <FieldRow label={t("appearance.radius")}>
          <div className="flex flex-wrap gap-2">
            {RADII.map((r) => (
              <button
                key={r.key}
                onClick={() => s.setRadius(r.key)}
                className={cn(
                  "rounded-lg border px-3 py-1.5 text-xs cursor-pointer transition-colors",
                  s.radius === r.key ? "border-accent-500 bg-accent-500 text-on-accent" : "border-ink-700 text-ink-300 hover:bg-ink-850"
                )}
              >
                {t(`appearance.${r.label}`)}
              </button>
            ))}
          </div>
        </FieldRow>

        {/* 自定义皮肤 */}
        {s.accent === "custom" && (
          <>
            <FieldRow label={t("appearance.custom_accent")}>
              <div className="flex items-center gap-2">
                <input
                  type="color"
                  value={s.customAccent}
                  onChange={(e) => s.setCustomAccent(e.target.value)}
                  className="size-9 cursor-pointer rounded-lg border border-ink-700 bg-ink-900 p-1"
                />
                <span className="font-mono text-xs text-ink-300">{s.customAccent}</span>
              </div>
            </FieldRow>
            <FieldRow label={t("appearance.custom_bg_color")}>
              <div className="flex items-center gap-2">
                <input
                  type="color"
                  value={s.customBg && !s.customBg.startsWith("data:") ? s.customBg : "#ffffff"}
                  onChange={(e) => s.setCustomBg(e.target.value)}
                  className="size-9 cursor-pointer rounded-lg border border-ink-700 bg-ink-900 p-1"
                />
                <input ref={bgRef} type="file" accept="image/*" className="hidden" onChange={(e) => void pickBg(e.target.files?.[0])} />
                <Button variant="outline" size="sm" onClick={() => bgRef.current?.click()}>
                  <ImagePlus className="size-3.5" /> {t("appearance.upload_bg")}
                </Button>
                {s.customBg && (
                  <Button variant="ghost" size="sm" onClick={() => s.setCustomBg("")}>
                    <Trash2 className="size-3.5" /> {t("appearance.clear_bg")}
                  </Button>
                )}
              </div>
            </FieldRow>
          </>
        )}

        <div className="flex justify-end gap-2 border-t border-ink-700 pt-4">
          <Button variant="outline" size="sm" onClick={onClose}>{t("appearance.close")}</Button>
          <Button size="sm" disabled={busy} onClick={() => void save()}>
            {t("appearance.save")}
          </Button>
        </div>
      </div>
    </SlidePanel>
  );
}
