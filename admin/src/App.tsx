import { createContext, useContext, useEffect, useState } from "react";
import { Navigate, Route, Routes } from "react-router-dom";
import { ShieldAlert } from "lucide-react";
import Login from "@/pages/Login";
import AdminShell from "@/layout/AdminShell";
import Overview from "@/pages/Overview";
import DomainsUsers from "@/pages/DomainsUsers";
import AliasesLists from "@/pages/AliasesLists";
import Outbox from "@/pages/Outbox";
import Dmarc from "@/pages/Dmarc";
import Roles from "@/pages/Roles";
import System from "@/pages/System";
import Security from "@/pages/Security";
import Settings from "@/pages/Settings";
import NotifyTemplates from "@/pages/NotifyTemplates";
import Agreements from "@/pages/Agreements";
import Announcements from "@/pages/Announcements";
import ClassificationRules from "@/pages/ClassificationRules";
import AccountSecurity from "@/pages/AccountSecurity";
import { ToastHost } from "@/components/ui";
import { EmptyState } from "@/components/ui";
import { useAuthStore } from "@/store/auth";
import { api, refreshSession } from "@/api/client";
import { useI18n } from "@/i18n";

// 登录态恢复/刷新后拉取 RBAC 权限集(导航裁剪与路由守卫用)。
// 每次会话(页面刷新)都重新拉取,避免 localStorage 持久化的旧权限残留:
// 管理员在服务端调整角色后,刷新页面即可同步生效。
// 返回 restoring:刷新后 refresh 恢复会话期间为 true,路由守卫应先展示加载而非跳转登录页。
function useLoadPermissions() {
  const { token, refreshToken, setPermissions } = useAuthStore();
  const [restoring, setRestoring] = useState(!!refreshToken && !token);
  useEffect(() => {
    const loadPerms = () => {
      api
        .get<{ permissions: string[]; domains: number[] }>("/admin/me/permissions")
        .then((p) => setPermissions(p.permissions ?? [], p.domains ?? []))
        .catch(() => {
          /* 权限获取失败不阻塞页面,接口层仍会 403 */
        });
    };
    if (token) {
      setRestoring(false);
      loadPerms();
      return;
    }
    // 访问令牌只存内存:刷新页面后先恢复会话,成功再拉权限
    if (!refreshToken) {
      setRestoring(false);
      return;
    }
    setRestoring(true);
    refreshSession().then((ok) => {
      setRestoring(false);
      if (ok) loadPerms();
    });
  }, [token, refreshToken, setPermissions]);
  return restoring;
}

// restoringCtx 传递会话恢复状态给路由守卫(恢复期间展示加载而非跳转登录)。
const restoringCtx = createContext(false);

// RequirePerm:按 RBAC 权限码守卫路由;is_admin 兼容回退视为全权限
function RequirePerm({ code, any, children }: { code?: string; any?: string[]; children: React.ReactNode }) {
  const { token, user, permissions } = useAuthStore();
  const { t } = useI18n();
  const restoring = useContext(restoringCtx);
  // 刷新页面后会话恢复期间:展示加载态,等 refresh 完成再决定去向(防止误跳回登录页)
  if (restoring) {
    return (
      <div className="flex h-full items-center justify-center">
        <div className="animate-spin rounded-full border-2 border-ink-600 border-t-accent-500 size-6" />
      </div>
    );
  }
  if (!token) return <Navigate to="/login" replace />;
  const ok =
    user?.is_admin ||
    (code !== undefined
      ? permissions.includes(code)
      : (any ?? []).some((c) => permissions.includes(c)));
  if (!ok) {
    return (
      <div className="flex h-full items-center justify-center">
        <div className="h-64 w-96">
          <EmptyState icon={<ShieldAlert className="size-10" />} title={t("login.forbidden")} />
        </div>
      </div>
    );
  }
  return <>{children}</>;
}

export default function App() {
  const restoring = useLoadPermissions();
  return (
    <>
      <ToastHost />
      <restoringCtx.Provider value={restoring}>
      <Routes>
        <Route path="/login" element={<Login />} />
        <Route
          path="/"
          element={
            <RequirePerm any={["domains.read", "users.read", "outbox.read", "dmarc.read", "system.read"]}>
              <AdminShell />
            </RequirePerm>
          }
        >
          <Route index element={<Overview />} />
          <Route path="domains" element={<RequirePerm code="users.read"><DomainsUsers /></RequirePerm>} />
          <Route path="lists" element={<RequirePerm code="lists.read"><AliasesLists /></RequirePerm>} />
          <Route path="outbox" element={<RequirePerm code="outbox.read"><Outbox /></RequirePerm>} />
          <Route path="dmarc" element={<RequirePerm code="dmarc.read"><Dmarc /></RequirePerm>} />
          <Route path="roles" element={<RequirePerm code="roles.read"><Roles /></RequirePerm>} />
          <Route path="system" element={<RequirePerm code="system.read"><System /></RequirePerm>} />
          <Route path="security" element={<RequirePerm code="audit.read"><Security /></RequirePerm>} />
          <Route path="settings" element={<RequirePerm code="system.read"><Settings /></RequirePerm>} />
          <Route path="templates" element={<RequirePerm code="system.read"><NotifyTemplates /></RequirePerm>} />
          <Route path="agreements" element={<RequirePerm code="system.read"><Agreements /></RequirePerm>} />
          <Route path="announcements" element={<RequirePerm code="system.read"><Announcements /></RequirePerm>} />
          <Route path="classification" element={<RequirePerm code="system.read"><ClassificationRules /></RequirePerm>} />
          <Route path="account-security" element={<AccountSecurity />} />
        </Route>
        <Route path="*" element={<Navigate to="/" replace />} />
      </Routes>
      </restoringCtx.Provider>
    </>
  );
}
