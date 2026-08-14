import { useEffect, useState } from "react";
import { NavLink, Outlet } from "react-router-dom";
import { LayoutDashboard, Globe, Users, Send, FileBarChart, ShieldCheck, Activity, ShieldAlert, Sun, Moon, Languages, LogOut, Settings2, MailOpen, Palette, FileText, Tags, Megaphone, KeyRound } from "lucide-react";
import { cn } from "@/components/ui";
import { api, logout as apiLogout } from "@/api/client";
import AppearancePanel from "@/components/AppearancePanel";
import { useAuthStore } from "@/store/auth";
import { useBrand } from "@/store/brand";
import { applyAppearance, useThemeStore } from "@/store/theme";
import { useI18n } from "@/i18n";
import { useNavigate } from "react-router-dom";

// AdminShell:管理端布局壳 = 顶栏 44px + 左导航 200px(黑 pill 选中) + 内容区
// 导航按 RBAC 权限码裁剪;is_admin 兼容回退视为全权限
export default function AdminShell() {
  const user = useAuthStore((s) => s.user);
  const permissions = useAuthStore((s) => s.permissions);
  const appearance = useThemeStore();
  const brandName = useBrand((s) => s.siteName);
  // 品牌图标(管理端「站点品牌」设置)未配置时用默认统一 Logo
  const brandLogo = useBrand((s) => s.favicon) || "/logo.png";
  const { t, lang, setLang } = useI18n();
  const navigate = useNavigate();
  // 头像(data URL,来自 user_prefs.avatar)与头像菜单
  const [avatar, setAvatar] = useState("");
  const [menuOpen, setMenuOpen] = useState(false);
  const [appearanceOpen, setAppearanceOpen] = useState(false);

  // 外观变更即时应用到 <html data-*>
  useEffect(() => {
    applyAppearance(appearance);
  }, [appearance]);

  // 登录后拉取服务端头像与外观(本地无记录时在 AppearancePanel 内合并)
  useEffect(() => {
    api
      .get<{ avatar?: string }>("/prefs")
      .then((p) => { if (p?.avatar) setAvatar(p.avatar); })
      .catch(() => {});
  }, []);

  const can = (codes: string[]) => codes.length === 0 || user?.is_admin || codes.some((c) => permissions.includes(c));
  const nav = [
    { to: "/", key: "nav.overview", icon: LayoutDashboard, end: true, perms: ["domains.read", "users.read", "outbox.read", "dmarc.read"] },
    { to: "/domains", key: "nav.domains", icon: Globe, end: false, perms: ["users.read"] },
    { to: "/lists", key: "nav.lists", icon: Users, end: false, perms: ["lists.read"] },
    { to: "/outbox", key: "nav.outbox", icon: Send, end: false, perms: ["outbox.read"] },
    { to: "/dmarc", key: "nav.dmarc", icon: FileBarChart, end: false, perms: ["dmarc.read"] },
    { to: "/roles", key: "nav.roles", icon: ShieldCheck, end: false, perms: ["roles.read"] },
    { to: "/system", key: "nav.system", icon: Activity, end: false, perms: ["system.read"] },
    { to: "/settings", key: "nav.settings", icon: Settings2, end: false, perms: ["system.read"] },
    { to: "/templates", key: "nav.templates", icon: MailOpen, end: false, perms: ["system.read"] },
    { to: "/agreements", key: "nav.agreements", icon: FileText, end: false, perms: ["system.read"] },
    { to: "/announcements", key: "nav.announcements", icon: Megaphone, end: false, perms: ["system.read"] },
    { to: "/classification", key: "nav.classification", icon: Tags, end: false, perms: ["system.read"] },
    { to: "/security", key: "nav.security", icon: ShieldAlert, end: false, perms: ["audit.read"] },
    { to: "/account-security", key: "nav.account_security", icon: KeyRound, end: false, perms: [] },
  ].filter((n) => can(n.perms));

  function logout() {
    // 撤销服务端会话(刷新令牌失效)后清理本地状态并回登录页
    void apiLogout().then(() => navigate("/login", { replace: true }));
  }

  return (
    <div className="flex h-full flex-col">
      {/* 顶栏 */}
      <header className="flex h-11 shrink-0 items-center gap-3 border-b border-ink-700 bg-ink-900 px-4">
        <img src={brandLogo} alt={brandName} className="size-7 rounded-lg object-cover" />
        <div className="text-sm font-semibold text-ink-100">{brandName}</div>
        <div className="text-xs text-ink-400">{t("shell.title")}</div>
        <div className="ml-auto flex items-center gap-1">
          <button
            onClick={appearance.toggle}
            title={appearance.theme === "dark" ? t("shell.light") : t("shell.dark")}
            className="rounded-lg p-1.5 text-ink-400 hover:bg-ink-850 hover:text-ink-100 cursor-pointer"
          >
            {appearance.theme === "dark" ? <Sun className="size-4" /> : <Moon className="size-4" />}
          </button>
          <button
            onClick={() => setLang(lang === "zh" ? "en" : "zh")}
            title="语言 / Language"
            className="rounded-lg p-1.5 text-ink-400 hover:bg-ink-850 hover:text-ink-100 cursor-pointer"
          >
            <Languages className="size-4" />
          </button>
          {/* 头像菜单(外观设置/退出) */}
          <div className="relative ml-2">
            <button
              onClick={() => setMenuOpen((v) => !v)}
              title={t("shell.profile")}
              className="flex size-7 cursor-pointer items-center justify-center overflow-hidden rounded-full bg-accent-500 text-xs font-semibold text-on-accent"
            >
              {avatar ? (
                <img src={avatar} alt="avatar" className="size-full object-cover" />
              ) : (
                (user?.display_name || user?.email || "A").charAt(0).toUpperCase()
              )}
            </button>
            {menuOpen && (
              <>
                <div className="fixed inset-0 z-40" onClick={() => setMenuOpen(false)} />
                <div className="absolute right-0 top-9 z-50 w-44 overflow-hidden rounded-lg border border-ink-700 bg-ink-900 py-1 shadow-lg">
                  <button
                    onClick={() => { setMenuOpen(false); setAppearanceOpen(true); }}
                    className="flex w-full items-center gap-2 px-3 py-2 text-xs text-ink-200 hover:bg-ink-850 cursor-pointer"
                  >
                    <Palette className="size-3.5" /> {t("shell.appearance")}
                  </button>
                  <button
                    onClick={logout}
                    className="flex w-full items-center gap-2 px-3 py-2 text-xs text-danger hover:bg-ink-850 cursor-pointer"
                  >
                    <LogOut className="size-3.5" /> {t("shell.logout")}
                  </button>
                </div>
              </>
            )}
          </div>
          <div className="hidden text-xs text-ink-300 sm:block">{user?.email}</div>
        </div>
      </header>

      <div className="flex flex-1 overflow-hidden">
        {/* 左导航 */}
        <nav className="flex w-[200px] shrink-0 flex-col gap-1 border-r border-ink-700 bg-ink-900 p-3">
          {nav.map((n) => (
            <NavLink
              key={n.to}
              to={n.to}
              end={n.end}
              className={({ isActive }) =>
                cn(
                  "flex items-center gap-2.5 rounded-lg px-3 py-2 text-[13px] transition-colors cursor-pointer",
                  isActive
                    ? "bg-accent-500 font-medium text-on-accent"
                    : "text-ink-300 hover:bg-ink-850 hover:text-ink-100"
                )
              }
            >
              <n.icon className="size-4" />
              {t(n.key)}
            </NavLink>
          ))}
        </nav>

        {/* 内容区 */}
        <main className="flex-1 overflow-y-auto bg-ink-950 p-6">
          <div className="mx-auto max-w-5xl">
            <Outlet />
          </div>
        </main>
      </div>

      {/* 外观设置(头像/模式/配色/字体/圆角/自定义皮肤,保存写入 user_prefs) */}
      <AppearancePanel open={appearanceOpen} onClose={() => setAppearanceOpen(false)} />
    </div>
  );
}
