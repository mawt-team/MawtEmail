import { create } from "zustand";
import { persist } from "zustand/middleware";

export interface User {
  id: number;
  email: string;
  display_name: string;
  is_admin: boolean;
}

interface AuthState {
  token: string | null;
  refreshToken: string | null;
  user: User | null;
  // RBAC:当前用户权限码与可访问域(0 表示全局绑定,列表不含)
  permissions: string[];
  domains: number[];
  setSession: (token: string, refreshToken: string, user: User) => void;
  setToken: (token: string) => void;
  setPermissions: (permissions: string[], domains: number[]) => void;
  clear: () => void;
}

// 与客户端同一存储键;独立域名部署时 localStorage 天然隔离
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
      setPermissions: (permissions, domains) => set({ permissions, domains }),
      clear: () => set({ token: null, refreshToken: null, user: null, permissions: [], domains: [] }),
    }),
    { name: "mawtemail-auth" }
  )
);
