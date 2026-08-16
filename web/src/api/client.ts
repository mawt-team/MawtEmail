import { useAuthStore } from "@/store/auth";
import { t } from "@/i18n";
import { getDeviceID } from "@/lib/device";
import { apiBase } from "@/lib/server";

// REST 客户端:自动附加 JWT,401 时用刷新令牌换新令牌并重试一次。
export class ApiError extends Error {
  status: number;
  constructor(status: number, message: string) {
    super(message);
    this.status = status;
  }
}

async function rawRequest(path: string, init: RequestInit): Promise<Response> {
  const token = useAuthStore.getState().token;
  const headers = new Headers(init.headers);
  if (token) headers.set("Authorization", `Bearer ${token}`);
  headers.set("X-Device-ID", getDeviceID()); // 设备指纹(供 sessions is_current 标记)
  // FormData 由浏览器自动生成 multipart boundary,不能手动设 Content-Type
  if (init.body && !(init.body instanceof FormData) && !headers.has("Content-Type")) {
    headers.set("Content-Type", "application/json");
  }
  return fetch(`${apiBase()}${path}`, { ...init, headers });
}

// 刷新令牌的单飞 Promise:并发 401 只触发一次刷新,其余请求等待同一结果后重试。
// 后端已启用刷新令牌轮换,成功后必须保存新 refresh_token,否则旧令牌立即失效。
let refreshPromise: Promise<boolean> | null = null;

export async function refreshSession(): Promise<boolean> {
  if (!refreshPromise) {
    refreshPromise = (async () => {
      try {
        const { refreshToken } = useAuthStore.getState();
        if (!refreshToken) return false;
        const r = await fetch(`${apiBase()}/auth/refresh`, {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({ refresh_token: refreshToken }),
        });
        if (r.ok) {
          const data = (await r.json()) as {
            token: string;
            refresh_token?: string;
          };
          if (data.refresh_token) {
            // 轮换:同时更新访问令牌与刷新令牌
            useAuthStore.getState().setTokens(data.token, data.refresh_token);
          } else {
            useAuthStore.getState().setToken(data.token);
          }
          return true;
        }
        useAuthStore.getState().clear();
        return false;
      } catch {
        useAuthStore.getState().clear();
        return false;
      } finally {
        refreshPromise = null;
      }
    })();
  }
  return refreshPromise;
}

async function request(path: string, init: RequestInit = {}): Promise<Response> {
  let res = await rawRequest(path, init);
  if (res.status === 401 && !path.startsWith("/auth/")) {
    // 尝试刷新令牌(单飞:并发 401 共享同一次刷新)
    if (await refreshSession()) {
      res = await rawRequest(path, init);
    }
  }
  return res;
}

async function parse<T>(res: Response): Promise<T> {
  if (!res.ok) {
    let msg = t("common.request_failed").replace("{status}", String(res.status));
    try {
      const data = (await res.json()) as { error?: string };
      if (data.error) msg = data.error;
    } catch {
      /* 忽略解析失败 */
    }
    throw new ApiError(res.status, msg);
  }
  if (res.status === 204) return undefined as T;
  return (await res.json()) as T;
}

export const api = {
  get: <T>(path: string) => request(path).then((r) => parse<T>(r)),
  post: <T>(path: string, body?: unknown) =>
    request(path, {
      method: "POST",
      body: body !== undefined ? JSON.stringify(body) : undefined,
    }).then((r) => parse<T>(r)),
  put: <T>(path: string, body: unknown) =>
    request(path, { method: "PUT", body: JSON.stringify(body) }).then((r) =>
      parse<T>(r)
    ),
  patch: <T>(path: string, body: unknown) =>
    request(path, { method: "PATCH", body: JSON.stringify(body) }).then((r) =>
      parse<T>(r)
    ),
  del: (path: string) => request(path, { method: "DELETE" }).then(() => {}),
  delWithBody: <T>(path: string, body: unknown) =>
    request(path, { method: "DELETE", body: JSON.stringify(body) }).then((r) => parse<T>(r)),
  // multipart 提交(浏览器自动生成 boundary,不手动设 Content-Type)
  postForm: <T>(path: string, form: FormData) =>
    request(path, { method: "POST", body: form }).then((r) => parse<T>(r)),
};

// logout 登出:撤销服务端当前会话(刷新令牌立即失效),失败也继续本地清理。
export async function logout(): Promise<void> {
  try {
    await api.post("/auth/logout");
  } catch {
    /* 网络异常/会话已失效时忽略,本地清理兜底 */
  }
  useAuthStore.getState().clear();
}

// ---- 类型定义 ----
export interface PublicConfig {
  registration_open: boolean;
  require_trusted_email: boolean;
  require_approval: boolean;
  login_captcha: boolean;
  register_captcha: boolean;
  primary_domain: string;
  trusted_email_domain_whitelist: string[];
}

export interface Mail {
  id: number;
  folder: string;
  subject: string;
  from: string;
  from_name: string;
  to: string;
  date: number;
  size: number;
  is_read: boolean;
  starred: boolean;
  pinned: boolean;
  important: boolean;
  priority?: boolean; // 紧急邮件(发件方标记高优先级)
  snooze_until?: number;
  muted: boolean;
  labels?: MailLabel[];
  receipt_requested?: boolean;
  receipt_received?: boolean;
  invite_uid?: string;
  invite_organizer?: string;
  snippet: string;
  note?: string; // 邮件备注
  message_id: string;
  thread_id: number;
  thread_size: number;
  outbox_id?: number;
  outbox_status?: string;
  external_account_id?: number; // 外部账号来源(0/缺省=本地账户)
}

export interface Attachment {
  index: number;
  filename: string;
  content_type: string;
  size: number;
}

export interface MailDetail extends Mail {
  body_text: string;
  html_body: string;
  raw: string;
  attachments: Attachment[];
  labels?: MailLabel[]; // 邮件标签(敏感邮件加锁规则的 label 类匹配用)
}

export interface Mailbox {
  name: string;
  unread: number;
  total?: number;
  size_bytes?: number;
}

// 外部邮箱账号(与 /external-accounts 结构一致,多账户侧栏用)
export interface ExternalAccount {
  id: number;
  provider: string;
  host: string;
  port: number;
  use_tls: boolean;
  username: string;
  enabled: boolean;
  folder: string;
  is_local?: boolean; // 同域本地关联(直接读本服务器 Maildir,无需外网配置)
  last_fetch_at?: string;
  last_error?: string;
}

export interface ExternalAccountInput {
  provider: "pop3" | "imap";
  host: string;
  port: number;
  use_tls: boolean;
  username: string;
  password: string;
  folder: string;
}

// 外部账号展示名:username 本身即邮箱地址,不再拼接 host,避免 `a@b.com@imap.b.com`。
// 如有用户自定义备注名(note)则优先使用。
export function externalDisplayName(a: ExternalAccount, note?: string): string {
  return note?.trim() || a.username;
}

export interface ExternalMailStat {
  id: number;
  unread: number;
  total: number;
  starred: number;
  sent: number;
  drafts: number;
  recent?: number; // 近 7 天非 trash/drafts(最近查看视图计数)
}

// MailLabel 是用户邮件标签(左侧栏标签分组展示)。
export interface MailLabel {
  id: number;
  account_id?: number; // 所属邮箱账号:0=本地账号,>0=外部代收账号ID
  name: string;
  color: string;
  group?: string;      // 所属分组名(空=未分组;后端由 group_id 关联出)
  group_id?: number;   // 所属标签组 id(0=未分组)
  sort_order?: number; // 组内展示顺序
  is_visible?: boolean; // 是否在侧栏展示
  mail_count?: number;   // 关联邮件总数
  unread_count?: number; // 关联邮件未读数
  size_bytes?: number;   // 关联邮件占用字节
}

// LabelGroup 是标签分组(标签管理中栏「标签组」)。
export interface LabelGroup {
  id: number;
  account_id: number; // 所属邮箱账号:0=本地账号,>0=外部代收账号ID
  name: string;
  sort_order: number;
  is_visible: boolean;
}

// MailTemplate 是写信模板。
export interface MailTemplate {
  id: number;
  account_id?: number; // 所属邮箱账号:0=本地账号,>0=外部代收账号ID
  name: string;
  subject: string;
  body: string;
  html: string;
  default_new?: boolean;
  default_reply?: boolean;
  default_forward?: boolean;
}

// CloudFile 邮箱空间文件(云文件/云附件,写信可作为附件添加)。
// expires_at 后下载链接失效(expired=true),但 retain_until 前文件仍在,可续期取回。
export interface CloudFile {
  id: number;
  folder_id?: number | null;
  filename: string;
  content_type: string;
  size_bytes: number;
  expires_at: string;
  retain_until?: string | null;
  is_permanent?: boolean;
  expired?: boolean;
  download_count: number;
  created_at: string;
  updated_at: string;
}

// CloudFolder 云文件文件夹。
export interface CloudFolder {
  id: number;
  parent_id?: number | null;
  name: string;
  created_at: string;
  updated_at: string;
}

// CloudUsage 云空间用量概览。
export interface CloudUsage {
  used_bytes: number;
  file_count: number;
  max_file_bytes: number;
  ttl_days: number;
  retain_days: number;
  cloud_quota_bytes: number;
}

// TrackingInfo 邮件追踪状态(按收件人:发件人查看对方是否已读)。
export interface TrackingInfo {
  recipient: string;
  is_read: boolean;
  read_at?: string | null;
}

// TrackingMail 是「邮件追踪记录」列表中的一行(按收件人展开)。
export interface TrackingMail {
  id: number;
  mail_id: number;
  message_id: string;
  subject: string;
  recipient: string;
  date: string;
  important: boolean;
  is_read: boolean;
  read_at?: string | null;
}

// TrackingListResp 是 GET /api/v1/tracking 的响应。
export interface TrackingListResp {
  items: TrackingMail[];
  total: number;
  list_total?: number;
  read_total: number;
  unread_total: number;
}

export interface Paged<T> {
  items: T[];
  total: number;
  unread_total?: number; // 当前视图未读数(工具栏「N 封未读」)
}

export interface BatchResult {
  updated: number;
  failed: { id: number; error: string }[];
}

export type BatchAction = "delete" | "move" | "read" | "unread" | "star" | "unstar";

// SearchFilterOpts 是搜索的可选过滤条件(空值不生效);日期用 yyyy-MM-dd。
// 多值字段行内 OR、行间 AND(对标网易高级搜索面板)。
export interface SearchFilterOpts {
  from?: string[];
  to?: string[];
  subject?: string[];
  body?: string[];
  attach?: string[];
  labelIds?: number[];
  since?: string;
  before?: string;
  hasAttach?: boolean;
  unread?: boolean;   // true=仅未读,false=仅已读
  important?: boolean; // true=仅红旗,false=仅非红旗
  externalId?: number; // 0/缺省=全部;-1=本地;>0=外部账户
  folder?: string;
}

export interface Me {
  id: number;
  email: string;
  display_name: string;
  is_admin: boolean;
  trusted_email_required: boolean;
}

// AliasRequest 靓号别名申请(对标网易 VIP 邮箱,本项目免费)
export interface AliasRequest {
  id: number;
  local_part: string;
  domain_id: number;
  domain_name: string;
  status: string; // pending / approved / rejected
  reason: string;
  review_note: string;
  reviewed_at: string; // 审批时间(空字符串=未审批)
  created_at: string;
}

// MailLockRule 敏感邮件加锁规则(安全管家)
export interface MailLockRule {
  id: number;
  match_type: string; // sender / subject / label
  match_value: string;
  created_at: string;
}

// AggregateAccount 是聚合规则弹窗左侧账号视图。
export interface AggregateAccount {
  id: number; // 0=本地账号,>0=外部账号ID
  name: string;
  rule_count: number;
  max_rules: number;
}

// AggregateRule 是单条聚合规则(系统按历史邮件发件人生成)。
export interface AggregateRule {
  id: number;
  account_id: number;
  field: string; // from / subject / to
  pattern: string;
  sort_order: number;
}

// AggregateRulesResp 是按账号分组的聚合规则响应。
export interface AggregateRulesResp {
  accounts: AggregateAccount[];
  rules: AggregateRule[];
}

// ServerProtocolSettings 是协议设置项(端口、加密等)。
export interface ServerProtocolSettings {
  enabled: boolean;
  port: number;
  ssl_port: number;
}

// ServerSettings 是 GET /server-settings 的响应（服务器参数 + 用户开关）。
export interface ServerSettings {
  hostname: string;
  tls_ready: boolean;
  imap: ServerProtocolSettings;
  pop3: ServerProtocolSettings;
  smtp: ServerProtocolSettings;
  imap_enabled: boolean; // 用户是否开启 IMAP 访问
  pop3_enabled: boolean; // 用户是否开启 POP3 访问
  local_domains: string[]; // 本服务器受管域名(同域邮箱本地关联识别用)
}

// ---- 邮件群(客户端通讯录创建/加入,底层 mail_lists) ----

// MailList 是客户端邮件群:address 为群地址(投递时分发给成员),owner_id 为群主。
export interface MailList {
  id: number;
  domain_id: number;
  address: string;
  owner_id: number; // 群主(users.id;0=管理员创建的系统邮件组)
  name: string; // 群显示名
  group_name?: string; // 归属的联系人分组名(空=未分组)
  announcement: string; // 群公告(群主维护,成员可见)
  join_approval_required?: boolean;
  rename_by_manager_only?: boolean; // 仅群主/群管理员可修改群聊名称
  member_count?: number; // 有效成员数(列表查询返回)
  is_active: boolean;
  created_at: string;
  // 以下为当前用户的本群个性化设置(群列表接口返回)
  note?: string; // 群聊备注(仅自己可见)
  nickname?: string; // 我在本群的昵称
  mute?: boolean; // 消息免打扰
  pinned?: boolean; // 置顶聊天
  show_nickname?: boolean; // 显示群成员昵称
  hidden?: boolean; // 删除群聊(本地隐藏)
}

// ListMember 是邮件群成员(nickname 为成员在本群设置的昵称,未设置时为空)。
export interface MailListMember {
  id: number;
  list_id: number;
  address: string;
  nickname: string;
  avatar: string;
  role?: "owner" | "admin" | "member";
}

// MailListSettings 是当前用户对某邮件群的个性化设置(对标微信群聊设置)。
export interface MailListSettings {
  list_id: number;
  user_id: number;
  note: string; // 群聊备注(仅自己可见)
  nickname: string; // 我在本群的昵称
  mute: boolean; // 消息免打扰
  pinned: boolean; // 置顶聊天
  show_nickname: boolean; // 显示群成员昵称
  hidden: boolean; // 删除群聊(本地隐藏)
}

export interface MailListInvitation {
  id: number;
  list_id: number;
  list_address: string;
  list_name: string;
  inviter_id: number;
  invitee_email: string;
  bypass_approval: boolean;
  approval_required: boolean;
  status: string;
  expires_at: string;
}

export interface UserNotification {
  id: number;
  user_id: number;
  kind: string;
  title: string;
  content: string;
  action_url: string;
  read_at: string | null;
  created_at: string;
}

// MailListMessagesResponse 是邮件群聊天时间线，items 按时间正序返回。
export interface MailListMessage extends Mail {
  files: string[];
}

export interface MailListMessagesResponse {
  items: MailListMessage[];
}

// MailListMention 是邮件群 @成员提醒(铃铛展示)。
export interface MailListMention {
  id: number;
  list_id: number;
  list_address: string; // 群地址
  list_name: string; // 群显示名
  from_address: string; // 发件人
  subject: string; // 邮件主题
  read_at: string | null; // 已读时间(null=未读)
  created_at: string;
}

// JoinRequest 是邮件群加入申请(群主审批)。
export interface MailListJoinRequest {
  id: number;
  list_id: number;
  user_id: number; // 申请人(users.id;0=外部邮箱)
  email: string;
  name: string;
  reason: string;
  status: "pending" | "approved" | "rejected";
  reviewed_by: number;
  reviewed_at: string | null;
  created_at: string;
}
