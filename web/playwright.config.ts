import { defineConfig } from "@playwright/test";

// 冒烟测试针对运行中的服务(本地 52100 或 CI 编排的实例),不自动拉起后端。
// 本地运行:先启动 mawtemail(config.local.yaml),再 npm run test:e2e
export default defineConfig({
  testDir: "./e2e",
  timeout: 60_000,
  fullyParallel: false,
  workers: 1,
  reporter: [["list"]],
  use: {
    baseURL: process.env.MAWT_URL ?? "http://localhost:52100",
    trace: "retain-on-failure",
  },
});
