import { describe, it, expect } from "vitest";
import { sanitizeHtml } from "./sanitize";

describe("sanitizeHtml(公告/协议富文本净化)", () => {
  it("移除 script 标签及其内容", () => {
    expect(sanitizeHtml("<p>hi</p><script>alert(1)</script>")).toBe("<p>hi</p>");
  });

  it("移除事件属性", () => {
    expect(sanitizeHtml('<img src="x.png" onerror="alert(1)">')).not.toContain("onerror");
  });

  it("拦截 javascript: 链接", () => {
    expect(sanitizeHtml('<a href="javascript:alert(1)">x</a>')).not.toContain("javascript:");
  });

  it("保留安全富文本标签与排版样式", () => {
    const out = sanitizeHtml('<p style="font-size: 14px; color: #333">hello</p>');
    expect(out).toContain("font-size: 14px");
    expect(out).toContain("color: #333");
  });

  it("样式值过滤 url() 与 expression", () => {
    const out = sanitizeHtml('<div style="background:url(http://evil)">x</div>');
    expect(out).not.toContain("url(");
  });

  it("移除 iframe 整体", () => {
    expect(sanitizeHtml('<p>a</p><iframe src="https://x"></iframe>')).not.toContain("iframe");
  });
});
