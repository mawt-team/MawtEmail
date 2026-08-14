import { useEffect, useState } from "react";
import { LogOut, CircleUserRound } from "lucide-react";
import { Avatar, cn } from "@/components/ui";
import { useAuthStore } from "@/store/auth";
import { useNavigate } from "react-router-dom";
import { useI18n } from "@/i18n";
import { api, logout as apiLogout } from "@/api/client";

// UserMenu:头像 + 下拉(个人中心/登出),IconRail 与移动端顶栏共用
export function UserMenu({
  onOpenSettings,
  dropClass = "right-0 top-full mt-1",
}: {
  onOpenSettings: (category: string, accountKey?: string) => void;
  dropClass?: string;
}) {
  const user = useAuthStore((s) => s.user);
  const navigate = useNavigate();
  const { t } = useI18n();
  const [menuOpen, setMenuOpen] = useState(false);
  const [avatar, setAvatar] = useState("");

  // 个人中心上传的头像(存于偏好)
  useEffect(() => {
    api
      .get<{ avatar?: string }>("/prefs")
      .then((p) => setAvatar(p?.avatar || ""))
      .catch(() => {});
  }, []);

  function logout() {
    // 撤销服务端会话(刷新令牌失效)后清理本地状态并回登录页
    void apiLogout().then(() => navigate("/login", { replace: true }));
  }

  return (
    <div className="relative">
      <button onClick={() => setMenuOpen((v) => !v)} className="block cursor-pointer rounded-full">
        <Avatar name={user?.display_name || user?.email || "U"} size={28} src={avatar || undefined} />
      </button>
      {menuOpen && (
        <>
          <div className="fixed inset-0 z-40" onClick={() => setMenuOpen(false)} />
          <div className={cn("absolute z-50 w-56 rounded-card border border-ink-700 bg-ink-900 py-1 shadow-lg", dropClass)}>
            <div className="border-b border-ink-700 px-3 py-2">
              <div className="truncate text-xs font-semibold text-ink-100">{user?.display_name || user?.email?.split("@")[0]}</div>
              <div className="truncate text-[10px] text-ink-400">{user?.email}</div>
            </div>
            <MenuItem icon={<CircleUserRound className="size-4" />} label={t("menu.profile")} onClick={() => { setMenuOpen(false); onOpenSettings("profile"); }} />
            <MenuItem icon={<LogOut className="size-4" />} label={t("menu.logout")} danger onClick={() => { setMenuOpen(false); logout(); }} />
          </div>
        </>
      )}
    </div>
  );
}

function MenuItem({ icon, label, onClick, danger }: { icon: React.ReactNode; label: string; onClick: () => void; danger?: boolean }) {
  return (
    <button
      onClick={onClick}
      className={cn(
        "flex w-full items-center gap-2.5 px-3 py-2 text-xs cursor-pointer transition-colors",
        danger ? "text-ink-300 hover:bg-ink-850 hover:text-danger" : "text-ink-300 hover:bg-ink-850 hover:text-ink-100"
      )}
    >
      {icon}
      {label}
    </button>
  );
}
