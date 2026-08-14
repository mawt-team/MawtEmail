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

/* 架构图 */
function ArchitectureDiagram() {
  return (
    <div className="my-6 rounded-xl border border-[#e2e8f0] bg-[#f8fafc] p-6 font-mono text-[0.75rem] leading-6">
      <pre>{`┌────────────────────────────────────────────────────────┐
│                mawtemail (Go 单二进制)                  │
│                                                          │
│  ┌────────┐ ┌────────┐ ┌────────┐ ┌────────┐ ┌───────┐ │
│  │ SMTP 25│ │SMTPS 465│ │SMTP 587│ │IMAPS 993│ │HTTP    │ │
│  │ MX 收信 │ │隐式 TLS │ │STARTTLS│ │隐式 TLS │ │52100  │ │
│  └───┬────┘ └───┬────┘ └───┬────┘ └───┬────┘ └───┬───┘ │
│      └──────────┴────┬─────┴──────────┴──────────┘     │
│                      ▼                                  │
│  ┌──────────────────────────────────────────────┐      │
│  │            核心引擎 (Core)                     │      │
│  │  smtp.Router / queue / storage / dkim / spf  │      │
│  │  auth JWT+argon2id / events 事件总线          │      │
│  └──────────┬───────────────────┬───────────────┘      │
│             │                   │                       │
│      ┌──────▼─────┐      ┌──────▼────────┐              │
│      │ PostgreSQL  │      │  Maildir 文件  │             │
│      │ 元数据/索引  │      │ 邮件内容/附件   │             │
│      └────────────┘      └───────────────┘              │
└────────────────────────────────────────────────────────┘`}</pre>
    </div>
  );
}

const MODULES = [
  ["cmd/mawtemail", "入口：装配配置/DB/存储/队列/路由，启动全部监听与 Worker，优雅退出"],
  ["internal/smtp", "自研 SMTP 服务端：会话状态机、ESMTP AUTH、STARTTLS、SMTPS、SPF 头注入、投递路由"],
  ["internal/imap", "IMAP4rev1 服务端(RFC 3501)：LOGIN/AUTHENTICATE、信箱管理、FETCH/STORE/SEARCH/APPEND/COPY/MOVE/EXPUNGE、IDLE；扩展 UIDPLUS/MOVE/NAMESPACE"],
  ["internal/pop3", "POP3 服务端(RFC 1939)：USER/PASS、STAT/LIST/RETR/DELE、QUIT；CAPA/STLS"],
  ["internal/queue", "外发队列：PG 持久化、指数退避重试、超限退信(NDR)、DKIM 签名挂钩"],
  ["internal/dkim", "DKIM 签名(RFC 6376, rsa-sha256, 边写边签) 与入站验证"],
  ["internal/spf", "SPF 校验(RFC 7208)：查询 TXT 记录，结果写入 Received-SPF"],
  ["internal/auth", "JWT 签发/校验(HS256, access+refresh 双令牌)、argon2id 密码哈希"],
  ["internal/api", "REST API v1：会话、邮件 CRUD/标记/删除、搜索、发送、草稿、附件上传/下载"],
  ["internal/store", "PostgreSQL 访问与迁移：域/用户/别名/邮件索引/外发队列(pgx v5)"],
  ["internal/storage", "Maildir 读写：new→cur 流转、邮件解析、附件提取、rel 路径管理"],
  ["internal/events", "进程内事件总线：新邮件通知(SSE 与 IMAP IDLE 共用)"],
  ["internal/web", "go:embed 双前端产物(dist 客户端 + admindist 管理端) + SPA 回退路由"],
  ["migrations/", "SQL 迁移脚本(启动时自动执行，编号递增)"],
];

const PORT_RULES = [
  ["25", "SMTP MX 收信", "外部 MTA 投递"],
  ["465", "SMTPS", "隐式 TLS 客户端提交"],
  ["587", "SMTP STARTTLS", "客户端提交(强制认证)"],
  ["993", "IMAPS", "隐式 TLS 客户端兼容"],
  ["52100", "HTTP Web/API", "Webmail + REST API"],
  ["52101", "健康检查", "容器探活"],
  ["52102", "管理端", "admin 控制台(可禁用)"],
  ["52110", "POP3 STLS", "客户端兼容"],
  ["52143", "IMAP STARTTLS", "客户端兼容"],
];

export default function ArchitectureDoc() {
  return (
    <DocsLayout title="架构文档">
      <h1 className="text-[2rem] font-extrabold tracking-tight text-[#0f172a]">架构文档</h1>
      <p className="mt-2 text-[#64748b]">MawtEmail 的系统架构、模块划分、数据模型与安全设计。</p>

      <H2 id="overview">总体架构</H2>
      <P>
        MawtEmail 是单体架构：所有服务（3 个 SMTP 监听 + IMAP/POP3 客户端兼容 + 2 个 HTTP 监听 +
        外发队列 Worker）在同一个 Go 进程内，通过函数调用协作，无进程间通信。
      </P>
      <ArchitectureDiagram />
      <ul className="mb-4 list-disc space-y-1.5 pl-5 text-[0.9375rem] text-[#475569]">
        <li>
          <span className="font-semibold text-[#0f172a]">单体</span>：零部署依赖，单容器即可运行完整邮件系统。
        </li>
        <li>
          <span className="font-semibold text-[#0f172a]">双存储</span>：元数据在 PostgreSQL，邮件正文与附件以 Maildir 存文件系统，数据库只存路径与摘要，避免大字段。
        </li>
        <li>
          <span className="font-semibold text-[#0f172a]">内嵌前端</span>：React 构建产物经 go:embed 打入二进制，静态资源与 API 共用 52100 端口。
        </li>
      </ul>

      <H2 id="modules">模块划分</H2>
      <div className="overflow-x-auto">
        <table className="w-full text-left text-sm">
          <thead>
            <tr className="border-b border-[#e2e8f0] text-[#94a3b8]">
              <th className="py-2 pr-4 font-semibold">模块</th>
              <th className="py-2 font-semibold">职责</th>
            </tr>
          </thead>
          <tbody>
            {MODULES.map((m) => (
              <tr key={m[0]} className="border-b border-[#f1f5f9]">
                <td className="py-2.5 pr-4 font-mono text-[0.8125rem] font-semibold text-[#2563eb] whitespace-nowrap">{m[0]}</td>
                <td className="py-2.5 text-[0.875rem] text-[#475569]">{m[1]}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>

      <H2 id="data-model">数据模型</H2>
      <H3>PostgreSQL</H3>
      <PreTable rows={[
        ["domains", "id, name, is_active, created_at"],
        ["users", "id, domain_id, email, password_hash, display_name, is_admin, is_active, quota_bytes, used_bytes"],
        ["aliases", "id, domain_id, source, destination, is_active"],
        ["mail_messages", "id, user_id, folder, subject, from_addr, to_addr, date, size, is_read, message_id, maildir_rel, snippet"],
        ["outbox", "id, user_id, from_addr, to_addrs, subject, raw_message, attempts, next_attempt_at, status"],
        ["imap_state", "user_id, folder, uid_validity — IMAP 文件夹登记与 UIDVALIDITY"],
      ]} />
      <P>
        <Code>maildir_rel</Code> 形如 <Code>inbox/new/1723000000.M1234P1.host</Code>；邮件正文/附件不进数据库，
        <Code>snippet</Code> 为索引用摘要（搜索走 ILIKE 或 to_tsvector）。
      </P>

      <H3>Maildir 文件系统</H3>
      <PreBox>{`maildir/
└── <user_id>/
    ├── inbox/{new,cur,tmp}/
    ├── sent/{new,cur,tmp}/
    ├── drafts/{new,cur,tmp}/
    └── trash/{new,cur,tmp}/`}</PreBox>
      <P>附件作为 MIME part 保存在原始邮件的 multipart 中，API 读取时即时解析提取，不做二次存储，保证单一事实来源。</P>

      <H2 id="data-flow">关键数据流</H2>
      <H3>收信（MX）</H3>
      <PreBox>{`外部 MTA ──25──► SMTP Server(免认证)
  ├─ 会话:HELO → MAIL FROM → RCPT TO → DATA
  ├─ SPF 校验(未认证连接)→ 附加 Received-SPF 头
  ├─ Router.Deliver:本地域 → 查收件人 → 配额检查
  │     ├─ 超过配额:552 拒绝(发件方收到退信)
  │     └─ 成功:raw message 写入 inbox/new + mail_messages 索引
  └─ 非本地域 → 进入外发队列`}</PreBox>

      <H3>发信（Webmail / SMTP 587）</H3>
      <PreBox>{`Webmail POST /api/v1/send ──► queue 入队(outbox 表)
SMTP 587(需认证)───────► 同上
Queue Worker(30s 轮询):
  ├─ 重试 next_attempt_at 已到的任务
  ├─ 指数退避:30min → 1h → 2h ... 上限约 2 天
  ├─ DKIM 签名(有私钥时)→ 直连收件方 MX:25
  ├─ 成功 → 标记 sent,写入发件人 sent/ 文件夹
  └─ 超过重试上限 → NDR 退信投递到发件人收件箱`}</PreBox>

      <H2 id="security">安全设计</H2>
      <div className="overflow-x-auto">
        <table className="w-full text-left text-sm">
          <thead>
            <tr className="border-b border-[#e2e8f0] text-[#94a3b8]">
              <th className="py-2 pr-4 font-semibold">层</th>
              <th className="py-2 font-semibold">措施</th>
            </tr>
          </thead>
          <tbody>
            {[
              ["密码", "argon2id(x/crypto)，PG 中只存哈希"],
              ["会话", "JWT HS256：access(短时效) + refresh(长时效)，refresh 仅用于换新"],
              ["SMTP", "587 STARTTLS / 465 隐式 TLS；提交端口强制认证"],
              ["防伪造", "入站未认证连接做 SPF 校验写入 Received-SPF；外发 DKIM rsa-sha256 签名"],
              ["退信", "仅对队列投递失败生成 NDR，防止伪造退信"],
              ["Web", "XSS：邮件 HTML 渲染前白名单净化(移除 script/style/iframe、事件属性、javascript: URL)；CSRF：JWT 非 Cookie 存储"],
              ["密钥", "DKIM 私钥缺失/损坏时降级为不签名(Warn)，不影响服务启动"],
            ].map((r) => (
              <tr key={r[0]} className="border-b border-[#f1f5f9]">
                <td className="py-2.5 pr-4 font-semibold text-[#0f172a] whitespace-nowrap">{r[0]}</td>
                <td className="py-2.5 text-[0.875rem] text-[#475569]">{r[1]}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>

      <H2 id="deploy">部署架构与端口约定</H2>
      <PreBox>{`Internet
  ├─ 25/465/587/993 ──► 云安全组 ──► 宿主机 ──► 容器(端口映射)
  └─ 443 ──► 1Panel 反代 ──► 容器内 52100(Web/API,不直接暴露公网)
                          └─► 容器内 52101(健康检查)

容器(单进程 mawtemail):
  ├─ /data/maildir   # 邮件文件(卷)
  ├─ /data/keys      # DKIM 私钥 + TLS 证书
  └─ 环境变量:MAWT_DATABASE_DSN / MAWT_DOMAIN / MAWT_JWT_SECRET...
postgres:16 容器:独立卷,仅容器网络可达`}</PreBox>
      <P>自有 HTTP 与客户端兼容协议全部在 52100+ 高位段，避免与常见服务冲突：</P>
      <div className="overflow-x-auto">
        <table className="w-full text-left text-sm">
          <thead>
            <tr className="border-b border-[#e2e8f0] text-[#94a3b8]">
              <th className="py-2 pr-4 font-semibold">端口</th>
              <th className="py-2 pr-4 font-semibold">协议</th>
              <th className="py-2 font-semibold">说明</th>
            </tr>
          </thead>
          <tbody>
            {PORT_RULES.map((r) => (
              <tr key={r[0]} className="border-b border-[#f1f5f9]">
                <td className="py-2.5 pr-4 font-mono font-bold text-[#2563eb]">{r[0]}</td>
                <td className="py-2.5 pr-4 font-mono text-[0.8125rem] text-[#0f172a]">{r[1]}</td>
                <td className="py-2.5 text-[0.875rem] text-[#64748b]">{r[2]}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>

      <div className="mt-12 rounded-xl border border-[#e2e8f0] bg-[#f8fafc] p-4 text-sm text-[#475569]">
        <span className="font-bold text-[#0f172a]">相关：</span>
        完整架构说明见项目 <a href="/docs/deploy" className="text-[#2563eb] hover:underline">部署指南</a> 与
        <a href="/docs/develop" className="text-[#2563eb] hover:underline"> 开发指南</a>。
      </div>
    </DocsLayout>
  );
}

/* ─── 小工具 ─── */
function Code({ children }: { children: React.ReactNode }) {
  return (
    <code className="rounded bg-[#f1f5f9] px-1.5 py-0.5 font-mono text-[0.8125rem] text-[#2563eb]">{children}</code>
  );
}

function PreBox({ children }: { children: React.ReactNode }) {
  return <pre className="code-block mt-3 mb-4 p-4 text-[0.75rem] leading-6">{children}</pre>;
}

function PreTable({ rows }: { rows: [string, string][] }) {
  return (
    <div className="mb-4 overflow-x-auto">
      <table className="w-full text-left text-sm">
        <tbody>
          {rows.map((r) => (
            <tr key={r[0]} className="border-b border-[#f1f5f9]">
              <td className="py-2.5 pr-4 font-mono font-semibold text-[#2563eb] whitespace-nowrap">{r[0]}</td>
              <td className="py-2.5 font-mono text-[0.8125rem] text-[#475569]">{r[1]}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}
