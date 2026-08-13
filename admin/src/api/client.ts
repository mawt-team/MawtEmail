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

async function request(path: string, init: RequestInit = {}): Promise<Response> {
  let res = await rawRequest(path, init);
  if (res.status === 401 && !path.startsWith("/auth/")) {
    const { refreshToken } = useAuthStore.getState();
    if (refreshToken) {
      try {
        const r = await fetch("/api/v1/auth/refresh", {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({ refresh_token: refreshToken }),
        });
        if (r.ok) {
          const data = (await r.json()) as { token: string };
          useAuthStore.getState().setToken(data.token);
          res = await rawRequest(path, init);
        } else {
          useAuthStore.getState().clear();
        }
      } catch {
        useAuthStore.getState().clear();
      }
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
  del: (path: string) => request(path, { method: "DELETE" }).then(() => {}),
};
