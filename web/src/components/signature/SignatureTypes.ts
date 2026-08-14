// 签名结构化元数据(网易邮箱大师式签名设置)
export type SignatureStyle = "style1" | "style2" | "style3" | "custom";

export interface SignatureInfo {
  name?: string;      // 姓名/名称(图片中标签为「信息」)
  title?: string;     // 职位
  company?: string;   // 公司
  phone?: string;     // 电话
  email?: string;     // 邮箱
  address?: string;   // 地址
  website?: string;   // 个人网站/更多
}

export interface SignatureMetadata {
  style: SignatureStyle;
  avatar?: string;    // 头像 data URL
  info: SignatureInfo;
}

// 与 /signatures API 对齐的签名项
export interface SignatureItem {
  id: number;
  name: string;
  html: string;
  metadata: string; // JSON 字符串
  is_default_new: boolean;
  is_default_reply: boolean;
  is_default_forward: boolean;
}

export const SIG_STYLE_OPTIONS: { key: SignatureStyle; labelKey: string }[] = [
  { key: "style1", labelKey: "signature.style_left_avatar" },
  { key: "style2", labelKey: "signature.style_top_avatar" },
  { key: "style3", labelKey: "signature.style_text_only" },
  { key: "custom", labelKey: "signature.style_custom" },
];

export const SIG_INFO_FIELDS: { key: keyof SignatureInfo; labelKey: string; max: number }[] = [
  { key: "name", labelKey: "signature.info_name", max: 64 },
  { key: "title", labelKey: "signature.info_title", max: 40 },
  { key: "company", labelKey: "signature.info_company", max: 40 },
  { key: "phone", labelKey: "signature.info_phone", max: 20 },
  { key: "email", labelKey: "signature.info_email", max: 64 },
  { key: "address", labelKey: "signature.info_address", max: 40 },
  { key: "website", labelKey: "signature.info_website", max: 64 },
];

const DEFAULT_METADATA: SignatureMetadata = {
  style: "style1",
  info: {},
};

export function parseMetadata(raw?: string): SignatureMetadata {
  if (!raw || raw === "{}") return { ...DEFAULT_METADATA };
  try {
    return { ...DEFAULT_METADATA, ...JSON.parse(raw) } as SignatureMetadata;
  } catch {
    return { ...DEFAULT_METADATA };
  }
}

export function stringifyMetadata(m: SignatureMetadata): string {
  return JSON.stringify(m);
}

function escHtml(s: string): string {
  return s
    .replace(/&/g, "&amp;")
    .replace(/</g, "&lt;")
    .replace(/>/g, "&gt;")
    .replace(/\n/g, "<br/>");
}

// escAttr 转义 HTML 属性值(含双引号),防拼接进属性时逃逸注入
function escAttr(s: string): string {
  return s
    .replace(/&/g, "&amp;")
    .replace(/"/g, "&quot;")
    .replace(/</g, "&lt;")
    .replace(/>/g, "&gt;");
}

function infoLines(info: SignatureInfo): string[] {
  const parts: string[] = [];
  if (info.title) parts.push(info.title);
  if (info.company) parts.push(info.company);
  if (info.phone) parts.push(info.phone);
  if (info.email) parts.push(info.email);
  if (info.address) parts.push(info.address);
  if (info.website) parts.push(info.website);
  return parts;
}

export function buildSignatureHtml(metadata: SignatureMetadata): string {
  if (metadata.style === "custom") {
    // 自定义模式直接使用 html 字段(调用方处理)
    return "";
  }
  const name = metadata.info.name || "";
  const lines = infoLines(metadata.info);
  const lineHtml = lines.map((l) => `<div style="color:#666;font-size:14px;line-height:1.6;">${escHtml(l)}</div>`).join("");
  const avatarUrl = metadata.avatar || "";

  if (metadata.style === "style1") {
    // 左侧头像 + 右侧信息
    const avatarHtml = avatarUrl
      ? `<img src="${escAttr(avatarUrl)}" style="width:64px;height:64px;border-radius:50%;object-fit:cover;" />`
      : `<div style="width:64px;height:64px;border-radius:50%;background:#93c5fd;"></div>`;
    return `<div style="display:flex;align-items:flex-start;gap:16px;font-family:system-ui,sans-serif;">
      <div>${avatarHtml}</div>
      <div>
        ${name ? `<div style="font-size:16px;font-weight:bold;color:#111;line-height:1.4;">${escHtml(name)}</div>` : ""}
        ${lineHtml}
      </div>
    </div>`;
  }

  if (metadata.style === "style2") {
    // 上方头像+名称,下方信息
    const avatarHtml = avatarUrl
      ? `<img src="${escAttr(avatarUrl)}" style="width:48px;height:48px;border-radius:50%;object-fit:cover;" />`
      : `<div style="width:48px;height:48px;border-radius:50%;background:#93c5fd;"></div>`;
    return `<div style="font-family:system-ui,sans-serif;">
      <div style="display:flex;align-items:center;gap:12px;margin-bottom:8px;">
        ${avatarHtml}
        ${name ? `<div style="font-size:16px;font-weight:bold;color:#111;">${escHtml(name)}</div>` : ""}
      </div>
      ${lineHtml}
    </div>`;
  }

  // style3: 纯文字
  return `<div style="font-family:system-ui,sans-serif;">
    ${name ? `<div style="font-size:16px;font-weight:bold;color:#111;line-height:1.4;">${escHtml(name)}</div>` : ""}
    ${lineHtml}
  </div>`;
}

// 纯文本签名:用于列表预览/纯文本发信
export function sigPlainText(html: string): string {
  if (!html) return "";
  const div = document.createElement("div");
  div.innerHTML = html;
  return (div.textContent || "").replace(/\n{3,}/g, "\n\n").trim();
}
