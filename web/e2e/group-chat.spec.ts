import { expect, test } from "@playwright/test";

const user = {
  id: 1,
  email: "alice@example.com",
  display_name: "Alice",
  is_admin: false,
  trusted_email_required: false,
};

test("邮件群展示聊天记录并可从底部输入框发送", async ({ page }) => {
  await page.route("**/api/v1/**", async (route) => {
    const request = route.request();
    const path = new URL(request.url()).pathname;
    const json = (body: unknown) => route.fulfill({ status: 200, contentType: "application/json", body: JSON.stringify(body) });

    if (path === "/api/v1/public/config") return json({ registration_open: false, require_trusted_email: false, require_approval: false, login_captcha: false, register_captcha: false, primary_domain: "example.com", trusted_email_domain_whitelist: [] });
    if (path === "/api/v1/auth/login") return json({ token: "placeholder-access-token", refresh_token: "placeholder-refresh-token", user });
    if (path === "/api/v1/me") return json(user);
    if (path === "/api/v1/prefs") return json({ notify_enabled: false, notify_sound: false });
    if (path === "/api/v1/mailboxes" || path === "/api/v1/folders" || path === "/api/v1/labels"
      || path === "/api/v1/external-accounts" || path === "/api/v1/external-accounts/stats"
      || path === "/api/v1/contact-groups") return json([]);
    if (path === "/api/v1/quota") return json({ used_bytes: 0, quota_bytes: 0 });
    if (path === "/api/v1/mails") return json({ items: [], total: 0 });
    if (path === "/api/v1/contacts") return json({ items: [] });
    if (path === "/api/v1/mail-lists") return json([{
      id: 7, domain_id: 1, address: "family@example.com", owner_id: 1,
      name: "家人群", announcement: "周末聚餐", member_count: 3,
      is_active: true, created_at: "2026-08-14T00:00:00Z",
      note: "", nickname: "", mute: false, pinned: false, show_nickname: true,
    }]);
    if (path === "/api/v1/mail-lists/7/members") return json([
      { id: 1, list_id: 7, address: "alice@example.com", nickname: "Alice" },
      { id: 2, list_id: 7, address: "bob@example.com", nickname: "Bob" },
      { id: 3, list_id: 7, address: "carol@example.com", nickname: "Carol" },
    ]);
    if (path === "/api/v1/mail-lists/7/requests") return json([]);
    if (path === "/api/v1/mail-lists/7/messages") return json({ items: [
      { id: 101, folder: "inbox", subject: "群聊消息", from: "bob@example.com", from_name: "Bob", to: "family@example.com", date: 1786669200, size: 18, is_read: true, starred: false, pinned: false, important: false, muted: false, snippet: "周六中午一起吃饭吗？", message_id: "m1@example.com", thread_id: 101, thread_size: 1 },
      { id: 102, folder: "sent", subject: "群聊消息", from: "alice@example.com", from_name: "Alice", to: "family@example.com", date: 1786669500, size: 12, is_read: true, starred: false, pinned: false, important: false, muted: false, snippet: "可以，我来订位置。", message_id: "m2@example.com", thread_id: 102, thread_size: 1 },
    ] });
    if (path === "/api/v1/send" && request.method() === "POST") return json({ status: "queued" });
    return json([]);
  });

  await page.setViewportSize({ width: 1440, height: 900 });
  await page.goto("/");
  await page.getByPlaceholder("you@example.com").fill("alice@example.com");
  await page.getByPlaceholder("••••••••").fill("AliceTest@9x2");
  await page.getByRole("button", { name: "登录", exact: true }).click();
  await page.getByTitle("通讯录").click();
  await page.getByText("邮件群", { exact: true }).click();
  await page.getByText("家人群", { exact: true }).click();

  await expect(page.getByText("周六中午一起吃饭吗？")).toBeVisible();
  await expect(page.getByText("可以，我来订位置。")).toBeVisible();
  const input = page.getByPlaceholder("输入消息…");
  await expect(input).toBeVisible();
  await input.fill("我会提前十分钟到。");
  await page.getByRole("button", { name: "发送消息" }).click();
  await expect(page.getByText("我会提前十分钟到。")).toBeVisible();

  await page.screenshot({ path: "../.cache/group-chat-desktop.png", fullPage: true });
  await page.setViewportSize({ width: 1024, height: 768 });
  await expect(input).toBeVisible();
  await page.screenshot({ path: "../.cache/group-chat-compact.png", fullPage: true });
});
