import type { CapacitorConfig } from "@capacitor/cli";

// 安卓端 Webmail 封装配置。
//
// 默认(不设 MAWT_APP_SERVER_URL)把 web/ 构建产物打进 APK, 离线可用;
// 设置 MAWT_APP_SERVER_URL=https://mail.example.com 则 APK 直接加载线上地址,
// 版本升级无需重装 App(线上部署更新即可)。
//
// 示例(构建指向线上服务的 APK):
//   $env:MAWT_APP_SERVER_URL="https://mail.example.com"; npm run build
const serverUrl = process.env.MAWT_APP_SERVER_URL;

const config: CapacitorConfig = {
  appId: "cc.mawt.mail",
  appName: "MawtEmail",
  webDir: "../web/dist",
  server: serverUrl ? { url: serverUrl } : undefined,
  android: {
    allowMixedContent: false,
  },
};

export default config;
