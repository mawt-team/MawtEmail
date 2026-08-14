import { useState } from "react";
import {
  Palette, Zap, Clock, ShieldCheck, Keyboard, Info, X, PenLine, MailOpen, Globe2, CircleUserRound, ListTodo, Mail, Server, AtSign, Folder, UserPlus,
} from "lucide-react";
import { ActionBar, Button, toast, cn } from "@/components/ui";
import { useModalBack } from "@/lib/useModalBack";
import { useI18n } from "@/i18n";
import ProfilePage from "./sections/ProfileSection";
import AppearancePage from "./sections/AppearanceSection";
import AutomationPage from "./sections/AutomationSection";
import ScheduledPage from "./sections/ScheduledSection";
import SecurityPage from "./sections/SecuritySection";
import ShortcutsPage from "./sections/ShortcutsSection";
import SignaturePage from "./sections/SignatureSection";
import MailReadPage from "./sections/MailReadSection";
import TasksPage from "./sections/TasksSection";
import MailboxSettingsPage from "./sections/MailboxSettingsSection";
import ExternalPage from "./sections/ExternalSection";
import ServerPage from "./sections/ServerSection";
import AboutPage from "./sections/AboutSection";
import AliasRequestsPage from "./sections/AliasRequestsSection";
import FoldersLabelsPage from "./sections/FoldersLabelsSection";
import DelegationPage from "./sections/DelegationSection";

export type SettingsCat = "profile" | "appearance" | "automation" | "scheduled" | "security" | "signature" | "shortcuts" | "mailread" | "tasks" | "account" | "external" | "server" | "alias" | "folders" | "delegation" | "about";

// SettingsCenter:设置中心整页 = 左分类导航 + 设置搜索 + 内容卡片 + 底部固定操作栏
// 各分类内容见 sections/ 子目录;保存按钮唯一位置在底部操作栏。
export default function SettingsCenter({ initial, initialAccount, onClose }: { initial: SettingsCat; initialAccount?: string; onClose: () => void }) {
  const { t } = useI18n();
  const [cat, setCat] = useState<SettingsCat>(initial);
  const [saveFn, setSaveFn] = useState<(() => Promise<void>) | null>(null);
  // 浏览器后退:关闭设置中心(不离开应用)
  useModalBack(onClose);

  const cats: { key: SettingsCat; label: string; icon: typeof Zap }[] = [
    { key: "profile", label: t("settings.profile"), icon: CircleUserRound },
    { key: "appearance", label: t("settings.appearance"), icon: Palette },
    { key: "automation", label: t("settings.automation"), icon: Zap },
    { key: "scheduled", label: t("settings.scheduled"), icon: Clock },
    { key: "tasks", label: t("settings.tasks"), icon: ListTodo },
    { key: "security", label: t("settings.security"), icon: ShieldCheck },
    { key: "signature", label: t("settings.signature"), icon: PenLine },
    { key: "mailread", label: t("settings.mailread"), icon: MailOpen },
    { key: "account", label: t("settings.account"), icon: Mail },
    { key: "external", label: t("settings.external"), icon: Globe2 },
    { key: "server", label: t("settings.server"), icon: Server },
    { key: "shortcuts", label: t("settings.shortcuts"), icon: Keyboard },
    { key: "alias", label: t("settings.alias"), icon: AtSign },
    { key: "folders", label: t("settings.folders_labels"), icon: Folder },
    { key: "delegation", label: t("settings.delegation"), icon: UserPlus },
    { key: "about", label: t("settings.about"), icon: Info },
  ];
  return (
    <div className="fixed inset-0 z-50 flex flex-col bg-ink-950">
      <header className="flex h-11 shrink-0 items-center justify-between border-b border-ink-700 bg-ink-900 px-4">
        <div className="text-sm font-semibold text-ink-100">{t("settings.title")}</div>
        <button onClick={onClose} className="rounded-lg p-1.5 text-ink-400 hover:bg-ink-850 hover:text-ink-100 cursor-pointer">
          <X className="size-4" />
        </button>
      </header>

      <div className="flex flex-1 overflow-hidden">
        {/* 左分类导航 */}
        <nav className="flex w-[200px] shrink-0 flex-col gap-1 border-r border-ink-700 bg-ink-900 p-3">
          {cats.map((c) => (
            <button
              key={c.key}
              onClick={() => { setCat(c.key); setSaveFn(null); }}
              className={cn(
                "flex items-center gap-2.5 rounded-lg px-3 py-2 text-[13px] transition-colors cursor-pointer",
                cat === c.key
                  ? "bg-accent-500 font-medium text-on-accent"
                  : "text-ink-300 hover:bg-ink-850 hover:text-ink-100"
              )}
            >
              <c.icon className="size-4" />
              {c.label}
            </button>
          ))}
        </nav>

        {/* 内容区 */}
        <div className="flex flex-1 flex-col overflow-hidden">
          <div className="flex-1 overflow-y-auto px-6 py-4">
            <div className="mx-auto max-w-3xl space-y-4">
              {cat === "profile" && (
                <ProfilePage
                  setSave={(fn) => setSaveFn(fn ? () => fn : null)}
                />
              )}
              {cat === "appearance" && (
                <AppearancePage
                  setSave={(fn) => setSaveFn(fn ? () => fn : null)}
                />
              )}
              {cat === "automation" && (
                <AutomationPage
                  // 包一层 updater:直接传函数会被 React 当作 state updater 立即执行
                  setSave={(fn) => setSaveFn(fn ? () => fn : null)}
                />
              )}
              {cat === "scheduled" && <ScheduledPage />}
              {cat === "tasks" && (
                <TasksPage
                  setSave={(fn) => setSaveFn(fn ? () => fn : null)}
                />
              )}
              {cat === "security" && <SecurityPage />}
              {cat === "signature" && <SignaturePage />}
              {cat === "mailread" && (
                <MailReadPage
                  setSave={(fn) => setSaveFn(fn ? () => fn : null)}
                />
              )}
              {cat === "external" && <ExternalPage />}
              {cat === "server" && <ServerPage />}
              {cat === "account" && (
                <MailboxSettingsPage initialAccount={initialAccount} onNavigate={(c) => setCat(c as SettingsCat)} />
              )}
              {cat === "shortcuts" && <ShortcutsPage />}
              {cat === "alias" && <AliasRequestsPage />}
              {cat === "folders" && <FoldersLabelsPage />}
              {cat === "delegation" && <DelegationPage />}
              {cat === "about" && <AboutPage />}
            </div>
          </div>
          {/* 底部固定操作栏:保存按钮唯一位置 */}
          <ActionBar>
            <Button variant="outline" size="sm" onClick={onClose}>{t("settings.close")}</Button>
            <Button
              size="sm"
              disabled={!saveFn}
              onClick={async () => {
                if (!saveFn) return;
                try { await saveFn(); toast(t("settings.saved")); } catch (e) { toast(e instanceof Error ? e.message : t("settings.save_failed")); }
              }}
            >
              {t("settings.apply_save")}
            </Button>
          </ActionBar>
        </div>
      </div>
    </div>
  );
}
