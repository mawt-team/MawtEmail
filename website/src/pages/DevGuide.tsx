import DocsLayout from "../components/DocsLayout";

function H2({ id, children }: { id: string; children: React.ReactNode }) {
  return (
    <h2 id={id} className="mt-12 mb-4 scroll-mt-24 text-[1.5rem] font-extrabold tracking-tight text-[#0f172a]">
      {children}
    </h2>
  );
}

function H3({ children }: { children: React.ReactNode }) {
  return <h3 className="mt-8 mb-3 text-[1.125rem] font-bold text-[#0f172a]">{children}</h3>;
}

function P({ children }: { children: React.ReactNode }) {
  return <p className="mb-4 text-[0.9375rem] leading-relaxed text-[#475569]">{children}</p>;
}

function PreBox({ children }: { children: React.ReactNode }) {
  return <pre className="code-block mt-3 mb-4 p-4 text-[0.8125rem] leading-7">{children}</pre>;
}

function Code({ children }: { children: React.ReactNode }) {
  return (
    <code className="rounded bg-[#f1f5f9] px-1.5 py-0.5 font-mono text-[0.8125rem] text-[#2563eb]">{children}</code>
  );
}

/* API 端点表格 */
interface Endpoint {
  method: string;
  path: string;
  desc: string;
}

const METHOD_COLORS: Record<string, string> = {
  GET: "#2563eb",
  POST: "#059669",
  PATCH: "#d97706",
  PUT: "#7c3aed",
  DELETE: "#e11d48",
  CRUD: "#0891b2",
};

function EndpointTable({ rows }: { rows: Endpoint[] }) {
  return (
    <div className="mb-4 overflow-x-auto rounded-xl border border-[#e2e8f0]">
      <table className="w-full text-left text-sm">
        <thead>
          <tr className="border-b border-[#e2e8f0] bg-[#f8fafc] text-[#94a3b8]">
            <th className="py-2.5 px-4 font-semibold">方法</th>
            <th className="py-2.5 px-4 font-semibold">路径</th>
            <th className="py-2.5 px-4 font-semibold">说明</th>
          </tr>
        </thead>
        <tbody>
          {rows.map((r) => (
            <tr key={r.path} className="border-b border-[#f1f5f9]">
              <td className="py-2.5 px-4">
                <span
                  className="rounded px-2 py-0.5 text-[0.65rem] font-bold text-white"
                  style={{ backgroundColor: METHOD_COLORS[r.method] || "#475569" }}
                >
                  {r.method}
                </span>
              </td>
              <td className="py-2.5 px-4 font-mono text-[0.8125rem] text-[#0f172a] whitespace-nowrap">{r.path}</td>
              <td className="py-2.5 px-4 text-[0.875rem] text-[#475569]">{r.desc}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}

const AUTH_ENDPOINTS: Endpoint[] = [
  { method: "POST", path: "/api/v1/auth/login", desc: "登录，返回 JWT access + refresh 双令牌" },
  { method: "POST", path: "/api/v1/auth/refresh", desc: "用 refresh 令牌换取新的 access 令牌" },
  { method: "POST", path: "/api/v1/auth/forgot-password", desc: "忘记密码，发送重置链接到信任邮箱" },
  { method: "POST", path: "/api/v1/auth/reset-password", desc: "用一次性令牌重置密码" },
  { method: "GET", path: "/api/v1/me", desc: "当前用户信息" },
];

const MAIL_ENDPOINTS: Endpoint[] = [
  { method: "GET", path: "/api/v1/mailboxes", desc: "邮箱文件夹列表" },
  { method: "GET", path: "/api/v1/mails", desc: "邮件列表（分页/文件夹过滤/会话线程）" },
  { method: "GET", path: "/api/v1/mails/{id}", desc: "邮件详情（正文/附件）" },
  { method: "GET", path: "/api/v1/mails/{id}/raw", desc: "下载原始 .eml 文件" },
  { method: "PATCH", path: "/api/v1/mails/{id}", desc: "标记已读/未读、移动文件夹" },
  { method: "DELETE", path: "/api/v1/mails/{id}", desc: "删除邮件" },
  { method: "POST", path: "/api/v1/mails/batch", desc: "批量删除/移动/标记" },
  { method: "GET", path: "/api/v1/search", desc: "全文搜索（发件人/主题/正文/条件组合）" },
  { method: "POST", path: "/api/v1/send", desc: "发送邮件（支持回复/转发/定时发送）" },
  { method: "GET", path: "/api/v1/outbox", desc: "待发队列（定时发送/可撤回）" },
  { method: "DELETE", path: "/api/v1/outbox/{id}", desc: "撤回未投递邮件" },
];

const CONTACT_ENDPOINTS: Endpoint[] = [
  { method: "CRUD", path: "/api/v1/contacts", desc: "通讯录（写信自动补全）" },
  { method: "CRUD", path: "/api/v1/calendar/events", desc: "日历事件" },
  { method: "CRUD", path: "/api/v1/labels", desc: "标签管理" },
  { method: "GET", path: "/api/v1/tasks", desc: "待办任务" },
  { method: "CRUD", path: "/api/v1/notes", desc: "笔记" },
  { method: "GET/POST", path: "/api/v1/cloud/files", desc: "云附件上传/下载" },
];

export default function DevGuide() {
  return (
    <DocsLayout title="开发指南">
      <h1 className="text-[2rem] font-extrabold tracking-tight text-[#0f172a]">开发指南</h1>
      <p className="mt-2 text-[#64748b]">对接 MawtEmail REST API 的完整参考。所有接口位于 /api/v1 前缀。</p>

      <H2 id="auth">认证</H2>
      <P>
        MawtEmail 使用 JWT 双令牌认证：<Code>access</Code> 令牌短时效（约 15 分钟），
        <Code>refresh</Code> 令牌长时效。除登录/刷新/重置外，所有请求需携带请求头：
      </P>
      <PreBox>
        <code>
          <span className="tok-kw">Authorization</span>
          <span className="tok-op">:</span> <span className="tok-str">Bearer &lt;access-token&gt;</span>
        </code>
      </PreBox>
      <P>
        当接口返回 401 时，使用 refresh 令牌调用 <Code>POST /api/v1/auth/refresh</Code> 获取新的 access 令牌后重试。
        前端 <Code>web/src/api/client.ts</Code> 已内置此流程，可参考其实现。
      </P>

      <H3>登录示例</H3>
      <PreBox>
        <code>
          <span className="tok-fn">curl</span> <span className="tok-op">-X</span> POST https://mail.example.com/api/v1/auth/login \{"\n"}
          {"  "}<span className="tok-op">-H</span> <span className="tok-str">"Content-Type: application/json"</span> \{"\n"}
          {"  "}<span className="tok-op">-d</span> <span className="tok-str">'{"{"}"email":"alice@example.com","password":"your-password"{"}"}'</span>
        </code>
      </PreBox>

      <H3>获取邮件列表示例</H3>
      <PreBox>
        <code>
          <span className="tok-fn">curl</span> https://mail.example.com/api/v1/mails \{"\n"}
          {"  "}<span className="tok-op">-H</span> <span className="tok-str">"Authorization: Bearer &lt;access-token&gt;"</span> \{"\n"}
          {"  "}<span className="tok-op">-H</span> <span className="tok-str">"X-Folder: INBOX"</span> \{"\n"}
          {"  "}<span className="tok-op">-H</span> <span className="tok-str">"X-Page: 1"</span> <span className="tok-op">-H</span> <span className="tok-str">"X-Page-Size: 50"</span>
        </code>
      </PreBox>

      <H2 id="endpoints-auth">认证端点</H2>
      <EndpointTable rows={AUTH_ENDPOINTS} />

      <H2 id="endpoints-mail">邮件端点</H2>
      <EndpointTable rows={MAIL_ENDPOINTS} />

      <H2 id="endpoints-other">通讯录 · 日历 · 更多</H2>
      <EndpointTable rows={CONTACT_ENDPOINTS} />

      <H2 id="protocols">邮件协议（SMTP/IMAP/POP3）</H2>
      <P>除 REST API 外，MawtEmail 也提供标准的邮件协议服务，可接入任意邮件客户端：</P>
      <div className="overflow-x-auto">
        <table className="w-full text-left text-sm">
          <thead>
            <tr className="border-b border-[#e2e8f0] text-[#94a3b8]">
              <th className="py-2 pr-4 font-semibold">协议</th>
              <th className="py-2 pr-4 font-semibold">地址</th>
              <th className="py-2 pr-4 font-semibold">加密</th>
              <th className="py-2 font-semibold">说明</th>
            </tr>
          </thead>
          <tbody>
            {[
              ["SMTP 提交", "smtp.example.com:587", "STARTTLS", "客户端发信（需认证）"],
              ["SMTPS", "smtp.example.com:465", "隐式 TLS", "客户端发信（需认证）"],
              ["IMAP", "imap.example.com:993", "隐式 TLS", "邮件同步（推荐）"],
              ["IMAP", "imap.example.com:52143", "STARTTLS", "邮件同步（备用端口）"],
              ["POP3", "pop.example.com:52110", "STLS", "邮件下载"],
            ].map((r) => (
              <tr key={r[0] + r[1]} className="border-b border-[#f1f5f9]">
                <td className="py-2.5 pr-4 font-semibold text-[#0f172a]">{r[0]}</td>
                <td className="py-2.5 pr-4 font-mono text-[0.8125rem] text-[#2563eb]">{r[1]}</td>
                <td className="py-2.5 pr-4 text-[0.875rem] text-[#64748b]">{r[2]}</td>
                <td className="py-2.5 text-[0.875rem] text-[#475569]">{r[3]}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
      <P>
        IMAP 支持 UIDPLUS / MOVE / IDLE 扩展，Outlook、Foxmail、Thunderbird 等客户端可无缝接入。
      </P>

      <H2 id="testing">测试</H2>
      <PreBox>
        <code>
          <span className="tok-cm"># 后端单测(API 处理器)</span>{"\n"}
          <span className="tok-fn">go test</span> ./...{"\n\n"}
          <span className="tok-cm"># 前端单测(Vitest + Testing Library)</span>{"\n"}
          <span className="tok-fn">cd</span> web <span className="tok-op">&&</span> <span className="tok-fn">npm test</span>{"\n\n"}
          <span className="tok-cm"># IMAP 端到端验证(原始 TCP 会话)</span>{"\n"}
          <span className="tok-fn">.\scripts\imap-test.ps1</span>{"\n\n"}
          <span className="tok-cm"># SMTP 端到端验证</span>{"\n"}
          <span className="tok-fn">.\scripts\smtp-test.ps1</span> <span className="tok-op">-Port</span> 2525 <span className="tok-op">-From</span> a@example.com <span className="tok-op">-To</span> b@example.com
        </code>
      </PreBox>

      <div className="mt-12 rounded-xl border border-[#e2e8f0] bg-[#f8fafc] p-4 text-sm text-[#475569]">
        <span className="font-bold text-[#0f172a]">提示：</span>
        修改 API 时必须同步更新 <Code>web/src/api/client.ts</Code> 类型定义，保持前后端契约一致。
      </div>
    </DocsLayout>
  );
}
