import { create } from "zustand";
import { api } from "@/api/client";

// 站点品牌(管理端「站点品牌」设置):站点标题 + 图标。
// 标题作用于浏览器标签页与登录/注册页品牌名;图标写入 <link rel="icon">。
// 服务端未配置时回落默认品牌 MawtEmail。

export const DEFAULT_SITE_NAME = "MawtEmail";

interface BrandState {
  siteName: string; // 站点标题(未配置时 "MawtEmail")
  favicon: string;  // 图标 data URL(未配置时 "")
  load: () => Promise<void>;
}

function applyBrand(name: string, favicon: string) {
  document.title = name;
  const link = document.head.querySelector<HTMLLinkElement>('link[rel="icon"]');
  if (favicon) {
    if (link) {
      link.href = favicon;
    } else {
      const el = document.createElement("link");
      el.rel = "icon";
      el.href = favicon;
      document.head.appendChild(el);
    }
  } else if (link) {
    link.remove();
  }
}

export const useBrand = create<BrandState>((set) => ({
  siteName: DEFAULT_SITE_NAME,
  favicon: "",
  load: async () => {
    try {
      const b = await api.get<{ site_name?: string; favicon?: string }>("/public/brand");
      const siteName = b.site_name?.trim() || DEFAULT_SITE_NAME;
      const favicon = b.favicon ?? "";
      set({ siteName, favicon });
      applyBrand(siteName, favicon);
    } catch {
      // 拉取失败保持默认品牌(登录页首帧前不可用,降级不阻塞)
    }
  },
}));
