import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { BrowserRouter } from "react-router-dom";
import App from "./App";
import "./index.css";
import { I18nProvider } from "./i18n";
import { applyAppearance, useThemeStore } from "./store/theme";
import { useBrand } from "./store/brand";

// 首帧前应用持久化外观,避免闪烁
applyAppearance(useThemeStore.getState());
useThemeStore.subscribe((s) => applyAppearance(s));

// 拉取站点品牌(管理端配置的标题/图标),异步不阻塞首帧
void useBrand.getState().load();

const queryClient = new QueryClient({
  defaultOptions: {
    queries: {
      staleTime: 10_000,
      retry: 1,
      refetchOnWindowFocus: false,
    },
  },
});

// PWA 离线支持:注册手写 Service Worker(生产环境有效,静态资源缓存 + 离线回退)
if (import.meta.env.PROD && "serviceWorker" in navigator) {
  window.addEventListener("load", () => {
    navigator.serviceWorker.register("/sw.js").catch(() => {});
  });
}

createRoot(document.getElementById("root")!).render(
  <StrictMode>
    <I18nProvider>
      <QueryClientProvider client={queryClient}>
        <BrowserRouter>
          <App />
        </BrowserRouter>
      </QueryClientProvider>
    </I18nProvider>
  </StrictMode>
);
