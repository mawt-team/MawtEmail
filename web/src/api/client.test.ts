import { beforeEach, describe, expect, it, vi } from "vitest";
import { api, ApiError } from "./client";
import { useAuthStore } from "@/store/auth";

// REST 客户端:JWT 附加、401 刷新重试、错误消息解析
function jsonResponse(body: unknown, status = 200) {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" },
  });
}

describe("api client", () => {
  beforeEach(() => {
    useAuthStore.setState({ token: null, refreshToken: null, user: null });
    vi.unstubAllGlobals();
  });

  it("附加 Authorization 头;POST 自动设 JSON Content-Type", async () => {
    useAuthStore.setState({ token: "tok-1", refreshToken: null, user: null });
    const fetchMock = vi
      .fn()
      .mockImplementation(() => jsonResponse({ ok: true }));
    vi.stubGlobal("fetch", fetchMock);

    await api.get<{ ok: boolean }>("/mails");
    await api.post("/mails/1/read", {});

    expect(fetchMock).toHaveBeenCalledTimes(2);
    const [url, getInit] = fetchMock.mock.calls[0];
    expect(url).toBe("/api/v1/mails");
    expect(getInit.headers.get("Authorization")).toBe("Bearer tok-1");
    // GET 无请求体,不设 Content-Type
    expect(getInit.headers.get("Content-Type")).toBeNull();
    // POST 带 JSON 体,自动设 Content-Type
    const postInit = fetchMock.mock.calls[1][1];
    expect(postInit.headers.get("Content-Type")).toBe("application/json");
  });

  it("401 时用刷新令牌换新令牌并重试一次", async () => {
    useAuthStore.setState({ token: "expired", refreshToken: "rt-1", user: null });
    const fetchMock = vi
      .fn()
      .mockResolvedValueOnce(jsonResponse({ error: "token 过期" }, 401))
      .mockResolvedValueOnce(jsonResponse({ token: "new-tok" }))
      .mockResolvedValueOnce(jsonResponse({ ok: true }));
    vi.stubGlobal("fetch", fetchMock);

    const data = await api.get<{ ok: boolean }>("/mails");

    expect(data.ok).toBe(true);
    expect(fetchMock).toHaveBeenCalledTimes(3);
    expect(fetchMock.mock.calls[1][0]).toBe("/api/v1/auth/refresh");
    expect(useAuthStore.getState().token).toBe("new-tok");
    // 重试请求带新令牌
    const retryHeaders = fetchMock.mock.calls[2][1].headers as Headers;
    expect(retryHeaders.get("Authorization")).toBe("Bearer new-tok");
  });

  it("刷新失败时清除会话并返回原始 401 错误", async () => {
    useAuthStore.setState({ token: "expired", refreshToken: "rt-bad", user: null });
    const fetchMock = vi
      .fn()
      .mockResolvedValueOnce(jsonResponse({ error: "unauthorized" }, 401))
      .mockResolvedValueOnce(jsonResponse({ error: "refresh 无效" }, 401));
    vi.stubGlobal("fetch", fetchMock);

    await expect(api.get("/mails")).rejects.toThrow("unauthorized");
    expect(useAuthStore.getState().token).toBeNull();
    expect(useAuthStore.getState().refreshToken).toBeNull();
  });

  it("无刷新令牌时直接抛 ApiError", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValue(jsonResponse({ error: "请先登录" }, 401))
    );
    await expect(api.get("/mails")).rejects.toMatchObject({
      status: 401,
      message: "请先登录",
    } satisfies Partial<ApiError>);
  });

  it("204 响应返回 undefined", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValue(new Response(null, { status: 204 }))
    );
    await expect(api.del("/mails/1")).resolves.toBeUndefined();
  });
});
