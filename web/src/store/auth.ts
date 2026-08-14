import { create } from "zustand";
import { persist } from "zustand/middleware";

export interface User {
  id: number;
  email: string;
  display_name: string;
  is_admin: boolean;
  trusted_email_required: boolean;
}

interface AuthState {
  token: string | null; // 访问令牌:仅存内存,不持久化(刷新页面后由 refresh 恢复)
  refreshToken: string | null;
  user: User | null;
  setSession: (token: string, refreshToken: string, user: User) => void;
  setToken: (token: string) => void;
  setTokens: (token: string, refreshToken: string) => void;
  setUser: (user: User) => void;
  clear: () => void;
}

export const useAuthStore = create<AuthState>()(
  persist(
    (set) => ({
      token: null,
      refreshToken: null,
      user: null,
      setSession: (token, refreshToken, user) =>
        set({ token, refreshToken, user }),
      setToken: (token) => set({ token }),
      // 刷新令牌轮换:访问令牌 + 刷新令牌同时更新
      setTokens: (token, refreshToken) => set({ token, refreshToken }),
      setUser: (user) => set({ user }),
      clear: () => set({ token: null, refreshToken: null, user: null }),
    }),
    {
      name: "mawtemail-auth",
      // 访问令牌只存内存:持久化仅保留 refreshToken 与 user,
      // 缩小 XSS/扩展窃取后的有效载荷(access 2 小时有效,refresh 30 天)
      partialize: (s) => ({ refreshToken: s.refreshToken, user: s.user }),
      // 旧版本持久化的 token 字段不再恢复,统一置空(由 refresh 恢复会话)
      merge: (persisted, current) => ({
        ...current,
        ...(persisted as Partial<AuthState>),
        token: null,
      }),
    }
  )
);
