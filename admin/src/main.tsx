import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import { BrowserRouter } from "react-router-dom";
import "./index.css";
import App from "./App";
import { I18nProvider } from "@/i18n";
import { applyAppearance, useThemeStore } from "@/store/theme";
import { useBrand } from "@/store/brand";

// 主题订阅:store 变化即写 <html data-*>(theme/accent/font/radius/自定义皮肤)
applyAppearance(useThemeStore.getState());
useThemeStore.subscribe((s) => applyAppearance(s));

// 拉取站点品牌(管理端配置的标题/图标),异步不阻塞首帧
void useBrand.getState().load();

createRoot(document.getElementById("root")!).render(
  <StrictMode>
    <I18nProvider>
      <BrowserRouter>
        <App />
      </BrowserRouter>
    </I18nProvider>
  </StrictMode>
);
