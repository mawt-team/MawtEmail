import { expect, test } from "@playwright/test";

// 冒烟:登录 → 四栏列表 → 写信发送 → 主题切换
// 依赖运行中的服务(本地 config.local.yaml 或已部署实例,见 playwright.config.ts)
// 凭据通过环境变量注入,避免真实域名/密码入库(本地值见 docs/DEV_CREDENTIALS.md,不入库):
//   $env:E2E_USER="alice@<你的本地域>"; $env:E2E_PASS="..."; $env:E2E_RCPT="bob@<你的本地域>"
const USER = process.env.E2E_USER ?? "";
const PASS = process.env.E2E_PASS ?? "";
const RCPT = process.env.E2E_RCPT ?? "";

test.describe("Webmail 冒烟", () => {
  test.beforeEach(() => {
    test.skip(
      !USER || !PASS,
      "未设置 E2E_USER/E2E_PASS 环境变量,跳过冒烟测试(本地凭据见 docs/DEV_CREDENTIALS.md)"
    );
  });

  test("登录并进入收件箱", async ({ page }) => {
    await page.goto("/");

    // 登录页
    await expect(
      page.getByRole("heading", { name: "MawtEmail" })
    ).toBeVisible();
    await page.getByPlaceholder("you@example.com").fill(USER);
    await page.getByPlaceholder("••••••••").fill(PASS);
    await page.getByRole("button", { name: "登录" }).click();

    // 四栏 UI(方案 G):图标轨 + 账户列(写邮件/文件夹)+ 邮件列表
    await expect(page.getByRole("button", { name: "写邮件" })).toBeVisible();
    await expect(page.getByText("收件箱").first()).toBeVisible();
  });

  test("写信并发送", async ({ page }) => {
    test.skip(!RCPT, "未设置 E2E_RCPT 环境变量,跳过发送测试");
    await page.goto("/");
    await page.getByPlaceholder("you@example.com").fill(USER);
    await page.getByPlaceholder("••••••••").fill(PASS);
    await page.getByRole("button", { name: "登录" }).click();
    await expect(page.getByRole("button", { name: "写邮件" })).toBeVisible();

    await page.getByRole("button", { name: "写邮件" }).click();
    await expect(page.getByRole("heading", { name: "写邮件" })).toBeVisible();

    const subject = `Playwright 冒烟 ${Date.now()}`;
    await page.getByPlaceholder("user@example.com(多个用逗号分隔)").fill(RCPT);
    await page.getByPlaceholder("邮件主题").fill(subject);
    await page.locator(".compose-editor").fill("这是一封来自 Playwright 冒烟测试的邮件");
    await page.getByRole("button", { name: "发送", exact: true }).click();

    // 发送成功:出现撤销发送条(默认 10s 窗口),等待窗口自动关闭
    await expect(page.getByText("秒内可撤销")).toBeVisible({ timeout: 5000 });
    await expect(page.getByRole("heading", { name: "写邮件" })).toBeHidden({ timeout: 15000 });

    // 切到已发送文件夹应能看到刚发的邮件
    await page.getByText("已发送", { exact: true }).click();
    await expect(page.getByText(subject)).toBeVisible();
  });

  // 三期多账户:邮箱分组「添加|管理」入口与写信账户下拉可见(无需外部账号)
  test("侧栏多账户入口可见", async ({ page }) => {
    await page.goto("/");
    await page.getByPlaceholder("you@example.com").fill(USER);
    await page.getByPlaceholder("••••••••").fill(PASS);
    await page.getByRole("button", { name: "登录" }).click();
    await expect(page.getByRole("button", { name: "写邮件" })).toBeVisible();
    await expect(page.getByTitle("选择写信账户")).toBeVisible();
    await expect(page.getByText("管理", { exact: true }).first()).toBeVisible();
  });

  test("深浅色主题切换", async ({ page }) => {
    await page.goto("/");
    await page.getByPlaceholder("you@example.com").fill(USER);
    await page.getByPlaceholder("••••••••").fill(PASS);
    await page.getByRole("button", { name: "登录" }).click();
    await expect(page.getByRole("button", { name: "写邮件" })).toBeVisible();

    // 默认亮色 → 切暗色 → 再切回亮色
    await page.getByTitle("切换到暗色模式").click();
    await expect(page.locator("html")).toHaveAttribute("data-theme", "dark");
    await page.getByTitle("切换到亮色模式").click();
    await expect(page.locator("html")).toHaveAttribute("data-theme", "light");
  });
});
