import { create } from "zustand";
import { persist } from "zustand/middleware";

export interface User {
  id: number;
  email: string;
  display_name: string;
  is_admin: boolean;
}

interface AuthState {
  token: string | null; // 访问令牌:仅存内存,不持久化(刷新页面后由 refresh 恢复)
  refreshToken: string | null;
  user: User | null;
  // RBAC:当前用户权限码与可访问域(0 表示全局绑定,列表不含)
  permissions: string[];
  domains: number[];
  setSession: (token: string, refreshToken: string, user: User) => void;
  setToken: (token: string) => void;
  setTokens: (token: string, refreshToken: string) => void;
  setPermissions: (permissions: string[], domains: number[]) => void;
  clear: () => void;
}

// 独立存储键(不与客户端共用 mawtemail-auth),防同域部署时两端互相踢下线;
// 访问令牌只存内存,持久化仅保留 refreshToken 与 user。
export const useAuthStore = create<AuthState>()(
  persist(
    (set) => ({
      token: null,
      refreshToken: null,
      user: null,
      permissions: [],
      domains: [],
      setSession: (token, refreshToken, user) =>
        set({ token, refreshToken, user }),
      setToken: (token) => set({ token }),
      setTokens: (token, refreshToken) => set({ token, refreshToken }),
      setPermissions: (permissions, domains) => set({ permissions, domains }),
      clear: () => set({ token: null, refreshToken: null, user: null, permissions: [], domains: [] }),
    }),
    {
      name: "mawtemail-admin-auth",
      partialize: (s) => ({ refreshToken: s.refreshToken, user: s.user }),
      merge: (persisted, current) => ({
        ...current,
        ...(persisted as Partial<AuthState>),
        token: null,
      }),
    }
  )
);
