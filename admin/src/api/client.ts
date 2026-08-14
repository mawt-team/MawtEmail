import { useAuthStore } from "@/store/auth";

// REST 客户端:自动附加 JWT,401 时用刷新令牌换新令牌并重试一次。
export class ApiError extends Error {
  status: number;
  constructor(status: number, message: string) {
    super(message);
    this.status = status;
  }
}

async function rawRequest(path: string, init: RequestInit): Promise<Response> {
  const token = useAuthStore.getState().token;
  const headers = new Headers(init.headers);
  if (token) headers.set("Authorization", `Bearer ${token}`);
  if (init.body && !(init.body instanceof FormData) && !headers.has("Content-Type")) {
    headers.set("Content-Type", "application/json");
  }
  return fetch(`/api/v1${path}`, { ...init, headers });
}

// 刷新令牌单飞 Promise:并发 401 共享同一次刷新;后端已启用轮换,
// 成功后必须保存新 refresh_token,否则旧令牌立即失效。
let refreshPromise: Promise<boolean> | null = null;

// 导出供 App 层会话恢复使用(访问令牌只存内存,刷新页面后需 refresh 恢复)
export async function refreshSession(): Promise<boolean> {
  if (!refreshPromise) {
    refreshPromise = (async () => {
      try {
        const { refreshToken } = useAuthStore.getState();
        if (!refreshToken) return false;
        const r = await fetch("/api/v1/auth/refresh", {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({ refresh_token: refreshToken }),
        });
        if (r.ok) {
          const data = (await r.json()) as {
            token: string;
            refresh_token?: string;
          };
          if (data.refresh_token) {
            useAuthStore.getState().setTokens(data.token, data.refresh_token);
          } else {
            useAuthStore.getState().setToken(data.token);
          }
          return true;
        }
        useAuthStore.getState().clear();
        return false;
      } catch {
        useAuthStore.getState().clear();
        return false;
      } finally {
        refreshPromise = null;
      }
    })();
  }
  return refreshPromise;
}

async function request(path: string, init: RequestInit = {}): Promise<Response> {
  let res = await rawRequest(path, init);
  if (res.status === 401 && !path.startsWith("/auth/")) {
    if (await refreshSession()) {
      res = await rawRequest(path, init);
    }
  }
  return res;
}

async function parse<T>(res: Response): Promise<T> {
  if (!res.ok) {
    let msg = `请求失败 (${res.status})`;
    try {
      const data = (await res.json()) as { error?: string };
      if (data.error) msg = data.error;
    } catch {
      /* 忽略解析失败 */
    }
    throw new ApiError(res.status, msg);
  }
  if (res.status === 204) return undefined as T;
  return (await res.json()) as T;
}

// 外观/头像偏好(与客户端同一账号共享 user_prefs;经 AdminHandler 的 /prefs 读写)
export interface UserPrefs {
  avatar?: string; // 头像 data URL(128px,空=未设置)
  appearance_mode?: string; // light/dark/system
  appearance_accent?: string; // snow/fog/.../custom
  appearance_font?: string;
  appearance_font_size?: string; // small/medium/large/xlarge
  appearance_radius?: string; // none/small/large
  appearance_custom_accent?: string;
  appearance_custom_bg?: string;
}

export const api = {
  get: <T>(path: string) => request(path).then((r) => parse<T>(r)),
  post: <T>(path: string, body?: unknown) =>
    request(path, {
      method: "POST",
      body: body !== undefined ? JSON.stringify(body) : undefined,
    }).then((r) => parse<T>(r)),
  // multipart 提交(FormData 不序列化,浏览器自动生成 boundary)
  postForm: <T>(path: string, form: FormData) =>
    request(path, { method: "POST", body: form }).then((r) => parse<T>(r)),
  patch: <T>(path: string, body: unknown) =>
    request(path, { method: "PATCH", body: JSON.stringify(body) }).then((r) =>
      parse<T>(r)
    ),
  put: <T>(path: string, body: unknown) =>
    request(path, { method: "PUT", body: JSON.stringify(body) }).then((r) =>
      parse<T>(r)
    ),
  del: <T>(path: string) =>
    request(path, { method: "DELETE" }).then((r) => parse<T>(r)),
};

// logout 登出:撤销服务端当前会话(刷新令牌立即失效),失败也继续本地清理。
export async function logout(): Promise<void> {
  try {
    await api.post("/auth/logout");
  } catch {
    /* 网络异常/会话已失效时忽略,本地清理兜底 */
  }
  useAuthStore.getState().clear();
}
