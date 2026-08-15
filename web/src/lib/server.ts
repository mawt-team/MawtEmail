// 安卓 App(Capacitor 打包)内的服务器地址管理。
// Web 浏览器环境 API 走同源 /api/v1;App 内打包资源无代理,必须由用户填写服务器地址。
// 地址持久化在 localStorage,登录成功后保持不变(与账号无关,是「安装指向哪台服务器」)。

const KEY = "mawt-server-url";

// isApp 是否运行在 Capacitor 原生容器内(安卓 App)。
export function isApp(): boolean {
  try {
    const cap = (window as unknown as { Capacitor?: { isNativePlatform?: () => boolean } }).Capacitor;
    return !!cap?.isNativePlatform?.();
  } catch {
    return false;
  }
}

// getServerURL 返回已配置的服务器地址(空=未配置)。
export function getServerURL(): string {
  try {
    return (localStorage.getItem(KEY) || "").trim().replace(/\/+$/, "");
  } catch {
    return "";
  }
}

// setServerURL 保存服务器地址(自动去掉尾部斜杠;空=清除)。
export function setServerURL(url: string): void {
  try {
    const v = url.trim().replace(/\/+$/, "");
    if (v) localStorage.setItem(KEY, v);
    else localStorage.removeItem(KEY);
  } catch {
    /* localStorage 不可用时静默 */
  }
}

// apiBase 返回 API 前缀:App 内为 {server}/api/v1,浏览器为 /api/v1。
export function apiBase(): string {
  const srv = isApp() ? getServerURL() : "";
  return srv ? `${srv}/api/v1` : "/api/v1";
}
