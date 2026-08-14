import { ShieldCheck, Code2, Database, Monitor } from "lucide-react";
import { useReveal } from "../hooks/useReveal";

/* ─── 安全协议 Mockup ─── */
function SecurityMockup() {
  const protocols = [
    { name: "DKIM", status: "已签名", icon: "✓", color: "#22c55e" },
    { name: "SPF", status: "Pass", icon: "✓", color: "#22c55e" },
    { name: "DMARC", status: "reject", icon: "✓", color: "#22c55e" },
    { name: "TLS", status: "1.3", icon: "🔒", color: "#2563eb" },
    { name: "TOTP", status: "已启用", icon: "✓", color: "#22c55e" },
    { name: "Argon2id", status: "OWASP", icon: "✓", color: "#22c55e" },
  ];
  return (
    <div className="rounded-2xl border border-[#e2e8f0] bg-white p-6 shadow-lg shadow-black/5">
      <div className="mb-4 flex items-center gap-2">
        <ShieldCheck className="h-5 w-5 text-[#2563eb]" />
        <span className="text-sm font-bold text-[#0f172a]">邮件安全验证</span>
        <span className="ml-auto badge" style={{ color: "#22c55e", backgroundColor: "#f0fdf4", borderColor: "#bbf7d0" }}>全部通过</span>
      </div>
      <div className="space-y-2.5">
        {protocols.map((p) => (
          <div key={p.name} className="flex items-center justify-between rounded-lg border border-[#f1f5f9] bg-[#f8fafc] px-4 py-2.5">
            <div className="flex items-center gap-2">
              <span className="flex h-6 w-6 items-center justify-center rounded-full text-[0.65rem]" style={{ backgroundColor: `${p.color}15`, color: p.color }}>
                {p.icon}
              </span>
              <span className="text-sm font-semibold text-[#0f172a]">{p.name}</span>
            </div>
            <span className="text-xs font-medium" style={{ color: p.color }}>{p.status}</span>
          </div>
        ))}
      </div>
    </div>
  );
}

/* ─── API Mockup ─── */
function APIMockup() {
  const endpoints = [
    { method: "POST", path: "/api/v1/auth/login", code: "200" },
    { method: "GET", path: "/api/v1/mails", code: "200" },
    { method: "POST", path: "/api/v1/send", code: "202" },
    { method: "GET", path: "/api/v1/contacts", code: "200" },
    { method: "GET", path: "/api/v1/search?q=report", code: "200" },
  ];
  const methodColors: Record<string, string> = {
    GET: "#2563eb", POST: "#059669", PATCH: "#d97706", DELETE: "#e11d48",
  };
  return (
    <div className="overflow-hidden rounded-2xl border border-[#e2e8f0] bg-white shadow-lg shadow-black/5">
      <div className="flex items-center gap-2 border-b border-[#f1f5f9] bg-[#f8fafc] px-4 py-2.5">
        <Code2 className="h-4 w-4 text-[#475569]" />
        <span className="text-xs font-semibold text-[#475569]">REST API · /api/v1/*</span>
        <span className="ml-auto text-[0.65rem] text-[#94a3b8]">JWT Bearer</span>
      </div>
      <div className="divide-y divide-[#f1f5f9]">
        {endpoints.map((ep) => (
          <div key={ep.path} className="flex items-center gap-3 px-4 py-2.5">
            <span
              className="w-14 rounded text-center text-[0.65rem] font-bold text-white"
              style={{ backgroundColor: methodColors[ep.method] || "#475569", padding: "2px 0" }}
            >
              {ep.method}
            </span>
            <code className="flex-1 font-mono text-[0.8rem] text-[#0f172a]">{ep.path}</code>
            <span className="rounded bg-[#f0fdf4] px-1.5 py-0.5 text-[0.65rem] font-semibold text-[#22c55e]">
              {ep.code}
            </span>
          </div>
        ))}
      </div>
    </div>
  );
}

/* ─── 存储架构图 Mockup ─── */
function StorageMockup() {
  return (
    <div className="rounded-2xl border border-[#e2e8f0] bg-white p-6 shadow-lg shadow-black/5">
      <div className="mb-4 flex items-center gap-2">
        <Database className="h-5 w-5 text-[#7c3aed]" />
        <span className="text-sm font-bold text-[#0f172a]">双存储架构</span>
      </div>
      {/* 核心引擎 */}
      <div className="rounded-xl border-2 border-[#2563eb]/20 bg-[#eff6ff] px-4 py-3 text-center">
        <div className="text-xs font-bold uppercase tracking-wider text-[#2563eb]">核心引擎</div>
        <div className="mt-1 text-[0.7rem] text-[#475569]">Go 单进程 · 函数调用协作 · 无 IPC</div>
      </div>
      {/* 箭头 */}
      <div className="flex justify-center py-2">
        <svg width="100" height="24" className="overflow-visible">
          <line x1="25" y1="0" x2="25" y2="24" stroke="#cbd5e1" strokeWidth="1.5" strokeDasharray="3 3" />
          <line x1="75" y1="0" x2="75" y2="24" stroke="#cbd5e1" strokeWidth="1.5" strokeDasharray="3 3" />
        </svg>
      </div>
      {/* 双存储 */}
      <div className="grid grid-cols-2 gap-3">
        <div className="rounded-xl border border-[#7c3aed]/20 bg-[#7c3aed]/5 px-3 py-3">
          <div className="flex items-center gap-1.5">
            <span className="h-2 w-2 rounded-full bg-[#7c3aed]" />
            <span className="text-xs font-bold text-[#7c3aed]">PostgreSQL</span>
          </div>
          <p className="mt-1 text-[0.65rem] text-[#475569]">元数据 · 索引 · 队列</p>
        </div>
        <div className="rounded-xl border border-[#059669]/20 bg-[#059669]/5 px-3 py-3">
          <div className="flex items-center gap-1.5">
            <span className="h-2 w-2 rounded-full bg-[#059669]" />
            <span className="text-xs font-bold text-[#059669]">Maildir</span>
          </div>
          <p className="mt-1 text-[0.65rem] text-[#475569]">邮件正文 · 附件</p>
        </div>
      </div>
    </div>
  );
}

/* ─── 客户端兼容 Mockup ─── */
function ClientMockup() {
  const clients = [
    { name: "Outlook", icon: "📧" },
    { name: "Foxmail", icon: "📨" },
    { name: "Thunderbird", icon: "📬" },
    { name: "Apple Mail", icon: "📮" },
    { name: "iOS Mail", icon: "📱" },
    { name: "Webmail", icon: "🌐" },
  ];
  return (
    <div className="rounded-2xl border border-[#e2e8f0] bg-white p-6 shadow-lg shadow-black/5">
      <div className="mb-4 flex items-center gap-2">
        <Monitor className="h-5 w-5 text-[#0891b2]" />
        <span className="text-sm font-bold text-[#0f172a]">全客户端兼容</span>
      </div>
      <div className="grid grid-cols-3 gap-2.5">
        {clients.map((c) => (
          <div key={c.name} className="flex flex-col items-center rounded-xl border border-[#f1f5f9] bg-[#f8fafc] py-3">
            <span className="text-2xl">{c.icon}</span>
            <span className="mt-1.5 text-[0.7rem] font-semibold text-[#0f172a]">{c.name}</span>
          </div>
        ))}
      </div>
      <div className="mt-4 flex flex-wrap gap-1.5">
        {["IMAP 993", "IMAPS", "POP3 STLS", "SMTPS 465"].map((t) => (
          <span key={t} className="rounded-full bg-[#0891b2]/8 px-2.5 py-1 text-[0.65rem] font-medium text-[#0891b2]">
            {t}
          </span>
        ))}
      </div>
    </div>
  );
}

/* ─── 特性行定义 ─── */
const FEATURE_ROWS = [
  {
    icon: ShieldCheck,
    label: "企业级安全",
    title: "全链路邮件安全加固",
    desc: "出站 DKIM 签名(RFC 6376) + 入站验证、SPF 校验(RFC 7208)、DMARC 策略处置(reject/quarantine)。TOTP 双因素认证、登录审计与地理围栏、argon2id 密码哈希。",
    points: ["DKIM 签名与验证", "SPF / DMARC 策略", "TOTP 双因素认证", "登录审计与异常提醒", "地理围栏与 MFA 策略", "敏感邮件加锁规则"],
    color: "#2563eb",
    Mockup: SecurityMockup,
  },
  {
    icon: Code2,
    label: "开发者友好",
    title: "完整的 REST API",
    desc: "JWT 双令牌认证(access + refresh)，18+ 个 REST 端点覆盖邮件 CRUD、全文搜索、定时发送与撤回、通讯录、日历。可对接任意客户端或自动化工作流。",
    points: ["JWT 双令牌认证", "18+ REST API 端点", "全文搜索", "定时发送与撤回", "通讯录与日历", "SSE 实时推送"],
    color: "#059669",
    Mockup: APIMockup,
  },
  {
    icon: Database,
    label: "高效存储",
    title: "双存储分离架构",
    desc: "PostgreSQL 管理元数据与索引，Maildir 文件系统存储邮件正文与附件。避免大字段，队列化异步投递支持定时发送与指数退避重试。",
    points: ["PostgreSQL 元数据", "Maildir 文件存储", "异步投递队列", "定时发送", "指数退避重试", "一键备份(mawtctl)"],
    color: "#7c3aed",
    Mockup: StorageMockup,
  },
  {
    icon: Monitor,
    label: "多端支持",
    title: "全客户端兼容",
    desc: "IMAP4rev1(UIDPLUS/MOVE/IDLE) + POP3(STLS)，可接入 Outlook、Foxmail、Thunderbird 等桌面客户端。自带 React Webmail 界面，暗色/亮色双主题。",
    points: ["IMAP 993 / 52143", "POP3 STLS 52110", "SMTPS 465 / STARTTLS 587", "IMAP IDLE 实时推送", "会话视图", ".eml 导出"],
    color: "#0891b2",
    Mockup: ClientMockup,
  },
];

function FeatureRow({ row, index }: { row: typeof FEATURE_ROWS[0]; index: number }) {
  const { ref, visible } = useReveal(0.08);
  const Icon = row.icon;
  const Mockup = row.Mockup;
  const isReversed = index % 2 === 1;

  return (
    <div
      ref={ref}
      className={`reveal grid items-center gap-10 lg:grid-cols-2 lg:gap-16 ${visible ? "is-visible" : ""}`}
      style={{ animationDelay: "100ms" }}
    >
      {/* 文字 */}
      <div className={isReversed ? "lg:order-2" : ""}>
        <div className="mb-3 flex items-center gap-2">
          <span className="flex h-8 w-8 items-center justify-center rounded-lg" style={{ backgroundColor: `${row.color}12` }}>
            <Icon className="h-4 w-4" style={{ color: row.color }} />
          </span>
          <span className="text-xs font-bold uppercase tracking-wider" style={{ color: row.color }}>{row.label}</span>
        </div>
        <h3 className="text-[1.75rem] font-extrabold tracking-tight text-[#0f172a]">{row.title}</h3>
        <p className="mt-3 text-[1rem] leading-relaxed text-[#475569]">{row.desc}</p>
        <div className="mt-5 grid grid-cols-2 gap-2">
          {row.points.map((p) => (
            <div key={p} className="flex items-center gap-2">
              <span className="flex h-4 w-4 shrink-0 items-center justify-center rounded-full text-[0.5rem]" style={{ backgroundColor: `${row.color}15`, color: row.color }}>✓</span>
              <span className="text-sm text-[#0f172a]">{p}</span>
            </div>
          ))}
        </div>
      </div>
      {/* Mockup */}
      <div className={isReversed ? "lg:order-1" : ""}>
        <Mockup />
      </div>
    </div>
  );
}

export default function Features() {
  const { ref, visible } = useReveal(0.05);
  return (
    <section id="features" className="py-24">
      <div className="mx-auto max-w-[1200px] px-5">
        <div ref={ref} className={`reveal mx-auto mb-16 max-w-2xl text-center ${visible ? "is-visible" : ""}`}>
          <span className="section-label">核心功能</span>
          <h2 className="mt-3 text-[2rem] font-extrabold tracking-tight text-[#0f172a] sm:text-[2.5rem]">
            企业级能力，<span className="text-[#2563eb]">开源免费</span>
          </h2>
          <p className="mt-3 text-[1.0625rem] text-[#475569]">
            从安全协议到存储架构，从 API 接口到客户端兼容——单二进制覆盖邮件服务器全部能力。
          </p>
        </div>

        <div className="space-y-24">
          {FEATURE_ROWS.map((row, i) => (
            <FeatureRow key={row.title} row={row} index={i} />
          ))}
        </div>
      </div>
    </section>
  );
}
