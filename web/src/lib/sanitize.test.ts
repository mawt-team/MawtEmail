import { describe, expect, it } from "vitest";
import { sanitizeHtml } from "./sanitize";

// 邮件正文来自外部 SMTP,渲染前净化是安全底线
describe("sanitizeHtml", () => {
  it("移除 script 标签", () => {
    expect(sanitizeHtml("<p>hi</p><script>alert(1)</script>")).toBe("<p>hi</p>");
  });

  it("移除 iframe 标签", () => {
    expect(sanitizeHtml("<p>a</p><iframe src=\"https://evil\"></iframe>")).toBe("<p>a</p>");
  });

  it("移除事件属性(onclick/onerror 等)", () => {
    // 外链被改写为本地跳转确认页(安全浏览沙箱),同时移除事件属性
    expect(sanitizeHtml('<a href="https://x" onclick="alert(1)">x</a>')).toBe(
      '<a href="/redirect?url=https%3A%2F%2Fx" target="_blank" rel="noopener noreferrer nofollow">x</a>'
    );
    expect(sanitizeHtml('<img src="https://x" onerror="alert(1)">')).toBe(
      '<img src="https://x">'
    );
  });

  it("移除 javascript: 链接", () => {
    expect(sanitizeHtml('<a href="javascript:alert(1)">x</a>')).toBe("<a>x</a>");
  });

  it("保留白名单标签", () => {
    expect(sanitizeHtml("<p><b>粗</b><i>斜</i><u>下划线</u></p>")).toBe(
      "<p><b>粗</b><i>斜</i><u>下划线</u></p>"
    );
  });

  it("移除注释节点", () => {
    expect(sanitizeHtml("<p>a<!-- evil -->b</p>")).toBe("<p>ab</p>");
  });

  it("保留 data:image 图片", () => {
    expect(sanitizeHtml('<img src="data:image/png;base64,AAAA">')).toBe(
      '<img src="data:image/png;base64,AAAA">'
    );
  });

  it("未知标签被剥离但保留文本", () => {
    expect(sanitizeHtml("<p>a<custom>x</custom>b</p>")).toBe("<p>axb</p>");
  });
});
