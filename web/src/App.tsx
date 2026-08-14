import { Component, ReactNode, useEffect, useState } from "react";
import { Navigate, Route, Routes } from "react-router-dom";
import Login from "@/pages/Login";
import Register from "@/pages/Register";
import Mailbox from "@/pages/Mailbox";
import ResetPassword from "@/pages/ResetPassword";
import GroupInvite from "@/pages/GroupInvite";
import Redirect from "@/pages/Redirect";
import { useAuthStore } from "@/store/auth";
import { refreshSession } from "@/api/client";

function RequireAuth({ children }: { children: React.ReactNode }) {
  const token = useAuthStore((s) => s.token);
  const refreshToken = useAuthStore((s) => s.refreshToken);
  const [ready, setReady] = useState(token !== null);
  const [denied, setDenied] = useState(false);

  useEffect(() => {
    if (token) {
      setReady(true);
      setDenied(false);
      return;
    }
    if (!refreshToken) {
      setReady(true);
      return;
    }
    // 访问令牌只存内存:刷新页面后用刷新令牌恢复会话(失败才跳登录)
    setReady(false);
    refreshSession().then((ok) => {
      setReady(true);
      setDenied(!ok);
    });
  }, [token, refreshToken]);

  if (!ready) return <div className="flex h-screen items-center justify-center text-sm text-ink-500">加载中…</div>;
  if (denied || !token) return <Navigate to="/login" replace />;
  return <>{children}</>;
}

// ErrorBoundary:渲染异常时降级为提示页,避免整页白屏
class ErrorBoundary extends Component<{ children: ReactNode }, { hasError: boolean }> {
  constructor(props: { children: ReactNode }) {
    super(props);
    this.state = { hasError: false };
  }

  static getDerivedStateFromError() {
    return { hasError: true };
  }

  render() {
    if (this.state.hasError) {
      return (
        <div className="flex h-screen flex-col items-center justify-center gap-3">
          <p className="text-base text-ink-700">页面出错了</p>
          <button
            className="rounded-md border border-ink-300 px-4 py-1.5 text-sm"
            onClick={() => {
              this.setState({ hasError: false });
              window.location.reload();
            }}
          >
            刷新重试
          </button>
        </div>
      );
    }
    return this.props.children;
  }
}

export default function App() {
  return (
    <ErrorBoundary>
      <Routes>
        <Route path="/login" element={<Login />} />
        <Route path="/register" element={<Register />} />
        <Route path="/reset-password" element={<ResetPassword />} />
        <Route path="/group-invite/:token" element={<RequireAuth><GroupInvite /></RequireAuth>} />
        <Route path="/redirect" element={<Redirect />} />
        <Route
          path="/"
          element={
            <RequireAuth>
              <Mailbox />
            </RequireAuth>
          }
        />
        <Route path="*" element={<Navigate to="/" replace />} />
      </Routes>
    </ErrorBoundary>
  );
}
