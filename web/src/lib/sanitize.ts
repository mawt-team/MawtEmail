// 轻量 HTML 净化器:邮件正文来自外部,渲染前必须过滤
// 白名单标签 + 白名单属性,移除 script/style/iframe/事件属性

const ALLOWED_TAGS = new Set([
  "p", "br", "div", "span", "a", "b", "strong", "i", "em", "u", "s", "strike",
  "h1", "h2", "h3", "h4", "h5", "h6", "ul", "ol", "li", "blockquote", "pre",
  "code", "hr", "table", "thead", "tbody", "tr", "th", "td", "img", "font",
  "sub", "sup", "small", "big", "center", "cite", "q", "dl", "dt", "dd",
]);

const ALLOWED_ATTRS = new Map<string, Set<string>>([
  ["a", new Set(["href", "title"])],
  ["img", new Set(["src", "alt", "width", "height"])],
  ["td", new Set(["colspan", "rowspan"])],
  ["th", new Set(["colspan", "rowspan"])],
  ["font", new Set(["color", "face", "size"])],
  ["ol", new Set(["start"])],
  ["table", new Set(["border", "cellpadding", "cellspacing", "width"])],
]);

// 允许携带安全内联 style 的标签(写信编辑器产出的字号/颜色/表格边框等)
const STYLE_ALLOWED_TAGS = new Set([
  "p", "div", "span", "table", "thead", "tbody", "tr", "th", "td",
  "li", "ul", "ol", "h1", "h2", "h3", "h4", "h5", "h6", "blockquote", "img",
]);

// style 白名单属性(仅排版类,禁止 url()/expression/javascript 等)
const STYLE_PROPS = new Set([
  "color", "background-color", "font-size", "font-family", "font-weight", "font-style",
  "text-align", "text-decoration", "line-height", "width", "height", "max-width", "min-width",
  "border", "border-top", "border-bottom", "border-left", "border-right", "border-collapse",
  "padding", "padding-left", "padding-right", "padding-top", "padding-bottom",
  "margin", "margin-left", "margin-right", "margin-top", "margin-bottom", "vertical-align",
]);

// sanitizeStyle 过滤内联样式:仅保留白名单属性与安全值,返回净化后的 style 串(空串=移除)。
function sanitizeStyle(style: string): string {
  const kept: string[] = [];
  for (const decl of style.split(";")) {
    const idx = decl.indexOf(":");
    if (idx <= 0) continue;
    const prop = decl.slice(0, idx).trim().toLowerCase();
    const val = decl.slice(idx + 1).trim();
    if (!prop || !val || !STYLE_PROPS.has(prop)) continue;
    const v = val.toLowerCase();
    if (
      v.includes("url(") || v.includes("expression") || v.includes("javascript") ||
      v.includes("import") || v.includes("var(") || v.includes("@") || v.includes("behavior")
    ) continue;
    kept.push(`${prop}: ${val}`);
  }
  return kept.join("; ");
}

// 整体移除的危险标签(内容可能包含脚本/样式代码,不能保留为文本)
const DANGEROUS_TAGS = new Set([
  "script", "style", "iframe", "object", "embed", "link", "meta", "base",
]);

// 只允许 http/https/mailto/# 链接;data: 仅允许非 SVG 图片用于 img[src]
// (data:image/svg+xml 可含脚本,禁止用于 href 与 img src,防 XSS 链)
function safeUrl(url: string, isImageSrc: boolean): boolean {
  const u = url.trim().toLowerCase();
  if (
    u.startsWith("http://") ||
    u.startsWith("https://") ||
    u.startsWith("mailto:") ||
    u.startsWith("#")
  ) {
    return true;
  }
  if (isImageSrc && u.startsWith("data:image/") && !u.startsWith("data:image/svg")) {
    return true;
  }
  return false;
}

export function sanitizeHtml(html: string): string {
  if (typeof DOMParser === "undefined") return "";
  const doc = new DOMParser().parseFromString(html, "text/html");
  const walk = (node: Node) => {
    const children = Array.from(node.childNodes);
    for (const child of children) {
      if (child.nodeType === Node.ELEMENT_NODE) {
        const el = child as HTMLElement;
        const tag = el.tagName.toLowerCase();

        // 移除危险标签
        if (!ALLOWED_TAGS.has(tag) || DANGEROUS_TAGS.has(tag)) {
          if (DANGEROUS_TAGS.has(tag)) {
            // 危险标签(script/style/iframe 等)整体移除,不保留其内容
            el.parentNode?.removeChild(el);
          } else {
            // 其余未知标签保留其文本内容(div/p 等不可用标签的文本仍保留)
            const parent = el.parentNode;
            while (el.firstChild) parent?.insertBefore(el.firstChild, el);
            parent?.removeChild(el);
          }
          continue;
        }

        // 过滤属性
        const allowed = ALLOWED_ATTRS.get(tag);
        for (const attr of Array.from(el.attributes)) {
          const name = attr.name.toLowerCase();
          const isEvent = name.startsWith("on");
          if (isEvent) {
            el.removeAttribute(attr.name);
            continue;
          }
          // 内联 style:仅排版白名单属性可保留(写信字号/颜色/表格边框)
          if (name === "style") {
            if (STYLE_ALLOWED_TAGS.has(tag)) {
              const sv = sanitizeStyle(attr.value);
              if (sv) el.setAttribute("style", sv);
              else el.removeAttribute(attr.name);
            } else {
              el.removeAttribute(attr.name);
            }
            continue;
          }
          const isAllowed = allowed?.has(name);
          if (!isAllowed) {
            el.removeAttribute(attr.name);
            continue;
          }
          if ((name === "href" || name === "src") && !safeUrl(attr.value, name === "src")) {
            el.removeAttribute(attr.name);
          }
          // 安全浏览沙箱:外链改写为本地跳转确认页(显示真实域名 + 风险提示)
          if (name === "href" && tag === "a") {
            const href = el.getAttribute("href");
            // 大小写不敏感判断协议(与 safeUrl 归一化一致),防 HTTP:// 等大写形式绕过确认页重写
            if (href && /^https?:\/\//i.test(href.trim())) {
              try {
                const url = new URL(href);
                // 仅外部链接改写;同域链接保持原样
                if (url.hostname && url.hostname !== location.hostname) {
                  el.setAttribute("href", `/redirect?url=${encodeURIComponent(href)}`);
                  el.setAttribute("target", "_blank");
                  el.setAttribute("rel", "noopener noreferrer nofollow");
                }
              } catch {
                // URL 解析失败:移除 href
                el.removeAttribute("href");
              }
            }
          }
        }
        walk(el);
      } else if (child.nodeType === Node.COMMENT_NODE) {
        child.parentNode?.removeChild(child);
      }
    }
  };
  walk(doc.body);
  return doc.body.innerHTML;
}

// interceptRemoteImages 拦截远程图片(http/https):记录原地址后移除 src,
// 防止 HTML 邮件加载外部资源泄露隐私(参考网易「已屏蔽远程图片」)。
export function interceptRemoteImages(html: string): { html: string; count: number } {
  const doc = new DOMParser().parseFromString(html, "text/html");
  const imgs = Array.from(doc.querySelectorAll("img"));
  let count = 0;
  for (const img of imgs) {
    const src = img.getAttribute("src") || "";
    if (/^https?:\/\//i.test(src)) {
      count++;
      img.setAttribute("data-orig-src", src);
      img.removeAttribute("src");
    }
  }
  return { html: doc.body.innerHTML, count };
}
