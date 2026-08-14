import { Info, Rocket, BookOpen, LifeBuoy, Server, Mail, Shield, Search, Smartphone, FolderOpen, Settings, CheckCircle2 } from "lucide-react";
import DocsLayout from "../components/DocsLayout";

/* ─── 文档内小组件 ─── */
function Code({ children }: { children: React.ReactNode }) {
  return (
    <code className="rounded bg-[#f1f5f9] px-1.5 py-0.5 font-mono text-[0.8125rem] text-[#2563eb]">
      {children}
    </code>
  );
}

function Pre({ children }: { children: React.ReactNode }) {
  return <pre className="code-block mt-3 p-4 text-[0.8125rem] leading-7">{children}</pre>;
}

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

function UL({ items }: { items: string[] }) {
  return (
    <ul className="mb-4 space-y-1.5">
      {items.map((i) => (
        <li key={i} className="flex items-start gap-2 text-[0.9375rem] leading-relaxed text-[#475569]">
          <CheckCircle2 className="mt-1 h-4 w-4 shrink-0 text-[#22c55e]" />
          <span>{i}</span>
        </li>
      ))}
    </ul>
  );
}

function Callout({ title, children }: { title: string; children: React.ReactNode }) {
  return (
    <div className="mb-4 mt-4 rounded-xl border border-[#2563eb]/20 bg-[#eff6ff] p-4">
      <div className="text-sm font-bold text-[#2563eb]">{title}</div>
      <div className="mt-1 text-sm leading-relaxed text-[#475569]">{children}</div>
    </div>
  );
}

/* ─── 模块导航卡 ─── */
const SECTIONS = [
  { id: "overview", label: "产品概述", desc: "了解 MawtEmail 是什么、能做什么", icon: Info },
  { id: "quickstart", label: "快速入门", desc: "从初始化到发出第一封邮件", icon: Rocket },
  { id: "guide", label: "用户指南", desc: "Webmail 日常操作与功能详解", icon: BookOpen },
  { id: "support", label: "支持", desc: "帮助渠道与故障排查", icon: LifeBuoy },
];

/* ─── 操作手册 ─── */
export default function UserManual() {
  return (
    <DocsLayout title="操作手册">
      <h1 className="text-[2rem] font-extrabold tracking-tight text-[#0f172a]">操作手册</h1>
      <p className="mt-2 text-[#64748b]">
        面向管理员与普通用户的操作文档：产品概述、快速入门、用户指南与支持。
      </p>

      {/* 模块导航 */}
      <div className="mt-8 grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
        {SECTIONS.map((s) => {
          const Icon = s.icon;
          return (
            <a
              key={s.id}
              href={`#${s.id}`}
              className="group rounded-xl border border-[#e2e8f0] bg-white p-4 transition-all hover:border-[#2563eb]/40 hover:shadow-md"
            >
              <Icon className="h-5 w-5 text-[#2563eb]" />
              <div className="mt-2 text-sm font-bold text-[#0f172a] group-hover:text-[#2563eb]">{s.label}</div>
              <div className="mt-0.5 text-xs text-[#64748b]">{s.desc}</div>
            </a>
          );
        })}
      </div>

      {/* ─── 一、产品概述 ─── */}
      <H2 id="overview">一、产品概述</H2>
      <P>
        MawtEmail 是一套现代化、可自托管的开源邮件服务器与 Webmail，采用 Go + React 全栈实现。
        它自带完整的 SMTP 服务器（MX 收信 / 客户端发信提交）、IMAP 与 POP3 服务、REST API 与开箱即用的
        Webmail 界面，一条 <Code>docker compose up</Code> 即可在自有域名上运行完整邮件系统，
        无需依赖任何第三方邮件服务。
      </P>

      <H3>核心能力</H3>
      <div className="mb-4 grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
        {[
          {
            icon: Mail,
            title: "邮件收发",
            desc: "SMTP 收信（25）与客户端提交（587 STARTTLS / 465 SMTPS），外发队列异步投递，支持定时发送。",
          },
          {
            icon: Smartphone,
            title: "协议兼容",
            desc: "IMAP4rev1（UIDPLUS/MOVE/IDLE）与 POP3，可接入 Outlook、Foxmail、Thunderbird 等桌面客户端。",
          },
          {
            icon: Search,
            title: "Webmail",
            desc: "三栏式邮件界面：会话视图、全文搜索、批量操作、.eml 导出、打印，以及通讯录、日历、任务、云文件。",
          },
          {
            icon: Shield,
            title: "安全体系",
            desc: "DKIM 签名与验证、SPF 校验、DMARC 策略处置、TOTP 双因素认证、argon2id 密码哈希与登录审计。",
          },
          {
            icon: Server,
            title: "双存储架构",
            desc: "Maildir 保存邮件文件、PostgreSQL 保存元数据，邮件内容不入库，支持全文搜索与可靠备份。",
          },
          {
            icon: FolderOpen,
            title: "反垃圾与防病毒",
            desc: "灰名单、DNSBL 查询、Spam 文件夹，可选 ClamAV 病毒扫描，入站邮件自动安全校验。",
          },
        ].map((c) => {
          const Icon = c.icon;
          return (
            <div key={c.title} className="rounded-xl border border-[#e2e8f0] bg-[#f8fafc] p-4">
              <div className="flex items-center gap-2">
                <Icon className="h-4 w-4 text-[#2563eb]" />
                <div className="text-sm font-bold text-[#0f172a]">{c.title}</div>
              </div>
              <p className="mt-1.5 text-[0.8125rem] leading-relaxed text-[#475569]">{c.desc}</p>
            </div>
          );
        })}
      </div>

      <H3>系统组成</H3>
      <UL
        items={[
          "服务端：SMTP / IMAP / POP3 / REST API / 投递队列，单二进制运行，Docker 镜像非 root 启动",
          "Webmail 客户端：浏览器访问，覆盖写信、收件、搜索、通讯录、日历、任务、设置等全部日常操作",
          "管理端控制台：域名、用户、别名、公告、审查与系统设置的集中管理入口",
        ]}
      />

      <Callout title="适合谁使用">
        个人站长、中小企业与开发者均适用。个人/小团队 2 核 2GB 即可流畅运行；数据完全掌握在自己手中，
        无 SaaS 订阅成本与供应商锁定。
      </Callout>

      {/* ─── 二、快速入门 ─── */}
      <H2 id="quickstart">二、快速入门</H2>
      <P>
        按以下步骤，你可以在 10 分钟内完成部署初始化并发出第一封邮件。完整部署细节（DNS、TLS、备份）
        见 <a href="/docs/deploy" className="text-[#2563eb] hover:underline">部署指南</a>。
      </P>

      <H3>第 1 步：部署服务</H3>
      <P>推荐使用 Docker Compose 一键部署（生产环境），服务启动后自动执行数据库迁移。</P>
      <Pre>
        <code>
          <span className="tok-fn">docker compose up -d</span>{"\n"}
          <span className="tok-cm"># 启动后监听 25/587/465(SMTP)、993(IMAPS)、52100(Webmail) 等端口</span>{"\n"}
          <span className="tok-fn">docker compose logs -f mawtemail</span>
        </code>
      </Pre>

      <H3>第 2 步：创建域名与用户</H3>
      <P>管理员使用 <Code>mawtctl</Code> 命令行初始化域名与账号（示例域名为 example.com）。</P>
      <Pre>
        <code>
          <span className="tok-fn">docker compose exec mawtemail mawtctl domain-add</span>{"\n"}
          {"  "}<span className="tok-op">--name</span> <span className="tok-str">example.com</span> <span className="tok-op">--primary</span>{"\n"}
          <span className="tok-fn">docker compose exec mawtemail mawtctl user-add</span>{"\n"}
          {"  "}<span className="tok-op">--domain</span> <span className="tok-str">example.com</span> <span className="tok-op">--local</span> <span className="tok-str">alice</span>{"\n"}
          {"  "}<span className="tok-op">--password</span> <span className="tok-str">'strong-password'</span> <span className="tok-op">--admin</span>
        </code>
      </Pre>
      <P>
        在管理端控制台（默认 <Code>:52102</Code> 端口）也可以可视化创建域名与用户，并查看系统状态。
      </P>

      <H3>第 3 步：登录 Webmail</H3>
      <P>
        浏览器访问 <Code>https://mail.example.com</Code>，使用刚创建的账号（完整邮箱地址
        <Code>alice@example.com</Code>）与密码登录。首次登录后建议前往「设置 → 安全」开启双因素认证。
      </P>

      <H3>第 4 步：发出第一封邮件</H3>
      <UL
        items={[
          "点击左上角「写邮件」，填写收件人、主题与正文后点击「发送」",
          "若配置了签名模板，可在编辑器底部选择要使用的签名",
          "发送后可在「已发送」文件夹查看；定时发送的邮件在「待发」队列中，投递前可撤回",
        ]}
      />

      <H3>第 5 步：接入桌面客户端（可选）</H3>
      <P>Outlook / Foxmail / Thunderbird 等客户端使用 IMAP 协议接入，参数如下：</P>
      <div className="overflow-x-auto">
        <table className="w-full text-left text-sm">
          <thead>
            <tr className="border-b border-[#e2e8f0] text-[#94a3b8]">
              <th className="py-2 pr-4 font-semibold">服务器</th>
              <th className="py-2 pr-4 font-semibold">主机名</th>
              <th className="py-2 pr-4 font-semibold">端口</th>
              <th className="py-2 font-semibold">加密方式</th>
            </tr>
          </thead>
          <tbody>
            {[
              ["收件（IMAP）", "imap.example.com", "993", "SSL/TLS"],
              ["发件（SMTP）", "smtp.example.com", "587", "STARTTLS"],
              ["发件（SMTP）", "smtp.example.com", "465", "SSL/TLS"],
            ].map((r) => (
              <tr key={r[0] + r[2]} className="border-b border-[#f1f5f9]">
                <td className="py-2.5 pr-4 font-bold text-[#0f172a]">{r[0]}</td>
                <td className="py-2.5 pr-4 font-mono text-[#2563eb]">{r[1]}</td>
                <td className="py-2.5 pr-4 font-mono text-[#475569]">{r[2]}</td>
                <td className="py-2.5 text-[#64748b]">{r[3]}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>

      <Callout title="别忘了 DNS 与证书">
        正式收发邮件前，必须配置 MX / SPF / DKIM / DMARC 记录并启用 TLS 证书，否则邮件可能被对方判为垃圾邮件。
        具体配置见 <a href="/docs/deploy" className="text-[#2563eb] hover:underline">部署指南</a>。
      </Callout>

      {/* ─── 三、用户指南 ─── */}
      <H2 id="guide">三、用户指南</H2>

      <H3>邮件收发与管理</H3>
      <UL
        items={[
          "收件箱：三栏式布局，左侧文件夹、中间邮件列表、右侧阅读详情；会话视图自动聚合往来邮件",
          "顶栏筛选：按未读、带附件、已加星标、订阅邮件、广告邮件等条件快速过滤列表",
          "批量操作：勾选多封邮件后批量标记已读/未读、移动文件夹、加星标或删除",
          "全文搜索：支持发件人、主题、正文的关键字搜索，可保存常用搜索条件为「保存搜索」",
          "邮件详情：支持回复（引用原文）、全部回复、转发、.eml 导出与打印",
          "标签管理：创建自定义标签为邮件分类着色，配合收信规则实现自动归类",
        ]}
      />

      <H3>写信与高级发送</H3>
      <UL
        items={[
          "附件：支持拖拽添加本地附件；「云附件」可将文件存入云空间，写信时直接插入并共享链接",
          "签名模板：在设置中心维护多个签名（如正式/日常），写信时一键切换",
          "延迟发送：指定发送时间，邮件先进入待发队列，投递前可随时撤回",
          "已读回执：发送时请求阅读回执，可在「邮件追踪」中查看对方是否已读（受对方客户端支持影响）",
          "订阅/广告邮件：系统自动将营销类邮件归入对应文件夹，保持收件箱整洁",
        ]}
      />

      <H3>通讯录 · 日历 · 任务 · 云文件</H3>
      <UL
        items={[
          "通讯录：联系人分组管理、生日字段提醒，写信时自动补全联系人，可同时维护多个账户的联系人",
          "日历：创建日程事件与会议邀请，参与人收到邮件通知后可确认接受/拒绝",
          "任务：待办事项列表，支持截止时间与完成状态管理",
          "云文件：独立的文件存储空间，支持从邮件附件直接转存，写信时插入云附件链接",
        ]}
      />

      <H3>多账号与外部邮箱</H3>
      <P>
        在「设置 → 外部账号」中可以添加其他邮箱（如 Gmail、QQ 邮箱等），通过 IMAP 拉取其邮件，
        在 Webmail 中统一查看与回复；也可以申请域名别名，让多个地址收到同一邮箱的邮件。
      </P>

      <H3>设置中心</H3>
      <div className="mb-4 grid gap-3 sm:grid-cols-2">
        {[
          { title: "个人资料", desc: "显示名称、头像、时区与个人签名信息" },
          { title: "安全", desc: "TOTP 双因素认证、应用锁、登录设备管理与密码修改" },
          { title: "外观", desc: "亮/暗主题切换与字体大小调节" },
          { title: "协议开关", desc: "单独控制 IMAP / POP3 协议的启用状态，增强账号安全" },
          { title: "阅读与邮箱", desc: "远程图片加载策略、默认视图偏好、存储配额查看" },
          { title: "自动化", desc: "收信规则、聚合规则与自动分类，让邮件自动各归其位" },
        ].map((c) => (
          <div key={c.title} className="rounded-xl border border-[#e2e8f0] bg-[#f8fafc] p-4">
            <div className="flex items-center gap-2">
              <Settings className="h-4 w-4 text-[#2563eb]" />
              <div className="text-sm font-bold text-[#0f172a]">{c.title}</div>
            </div>
            <p className="mt-1.5 text-[0.8125rem] leading-relaxed text-[#475569]">{c.desc}</p>
          </div>
        ))}
      </div>

      <Callout title="管理员操作入口">
        域名、用户、别名、公告与系统审查等管理操作在管理端控制台完成，详见
        <a href="/docs/deploy" className="text-[#2563eb] hover:underline"> 部署指南</a> 中的运维章节。
      </Callout>

      {/* ─── 四、支持 ─── */}
      <H2 id="support">四、支持</H2>
      <P>遇到问题先查看下方故障排查速查表，仍未解决可通过以下渠道获取帮助。</P>

      <H3>支持渠道</H3>
      <div className="mb-4 grid gap-3 sm:grid-cols-2">
        {[
          { title: "GitHub Issues", desc: "提交缺陷报告与功能建议，社区维护者会尽快回复", href: "https://github.com" },
          { title: "邮件联系", desc: "商务合作与安全事项可通过 support@example.com 联系我们", href: "mailto:support@example.com" },
          { title: "安全公告", desc: "安全漏洞与修复计划统一在安全公告中发布", href: "/docs/faq" },
          { title: "常见问题", desc: "部署、DNS、安全与运维的常见问题解答汇总", href: "/docs/faq" },
        ].map((c) => (
          <a
            key={c.title}
            href={c.href}
            target={c.href.startsWith("http") || c.href.startsWith("mailto") ? "_blank" : undefined}
            rel={c.href.startsWith("http") ? "noopener noreferrer" : undefined}
            className="rounded-xl border border-[#e2e8f0] bg-white p-4 transition-all hover:border-[#2563eb]/40 hover:shadow-md"
          >
            <div className="text-sm font-bold text-[#0f172a] hover:text-[#2563eb]">{c.title}</div>
            <p className="mt-1 text-[0.8125rem] leading-relaxed text-[#64748b]">{c.desc}</p>
          </a>
        ))}
      </div>

      <H3>故障排查速查表</H3>
      <div className="overflow-x-auto">
        <table className="w-full text-left text-sm">
          <thead>
            <tr className="border-b border-[#e2e8f0] text-[#94a3b8]">
              <th className="py-2 pr-4 font-semibold">现象</th>
              <th className="py-2 pr-4 font-semibold">常见原因</th>
              <th className="py-2 font-semibold">处理建议</th>
            </tr>
          </thead>
          <tbody>
            {[
              ["发出的邮件进入对方垃圾箱", "SPF / DKIM / DMARC 记录缺失或未生效", "核验 DNS 记录并等待生效，可先用 mail-tester 检测得分"],
              ["收不到外部邮件", "MX 记录错误或 25 端口被封禁", "检查 MX 指向与云厂商端口策略，确认入站日志"],
              ["桌面客户端无法连接", "IMAP/POP3 协议未开启或端口不符", "在设置中心开启对应协议，核对 993/587 端口参数"],
              ["忘记登录密码", "——", "联系管理员在管理端重置密码"],
              ["大附件发送失败", "超出单个用户存储配额", "改用云附件分享，或联系管理员调整配额"],
            ].map((r) => (
              <tr key={r[0]} className="border-b border-[#f1f5f9]">
                <td className="py-2.5 pr-4 font-medium text-[#0f172a]">{r[0]}</td>
                <td className="py-2.5 pr-4 text-[#475569]">{r[1]}</td>
                <td className="py-2.5 text-[#64748b]">{r[2]}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>

      <div className="mt-12 rounded-xl border border-[#e2e8f0] bg-[#f8fafc] p-4 text-sm text-[#475569]">
        <span className="font-bold text-[#0f172a]">相关文档：</span>
        部署细节见 <a href="/docs/deploy" className="text-[#2563eb] hover:underline">部署指南</a>，
        系统设计见 <a href="/docs/architecture" className="text-[#2563eb] hover:underline">架构文档</a>，
        更多解答见 <a href="/docs/faq" className="text-[#2563eb] hover:underline">常见问题</a>。
      </div>
    </DocsLayout>
  );
}
