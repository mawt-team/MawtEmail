import { useState } from "react";
import { ChevronDown } from "lucide-react";
import DocsLayout from "../components/DocsLayout";

interface QA {
  q: string;
  a: string;
}

const FAQ_GROUPS: { title: string; items: QA[] }[] = [
  {
    title: "部署相关",
    items: [
      {
        q: "部署需要什么硬件配置？",
        a: "个人/小团队使用 2 核 2GB 内存的服务器即可流畅运行；企业级建议 4 核 8GB 起步。磁盘容量取决于邮件量，Maildir 文件系统按需增长。",
      },
      {
        q: "端口 25 被云厂商封禁怎么办？",
        a: "部分云厂商（如阿里云、腾讯云国际）默认封禁 25 端口。需在控制台申请解封，或使用云厂商的邮件中继服务。465/587/993 等端口一般不受影响。",
      },
      {
        q: "必须使用 Docker 部署吗？",
        a: "不是。本地开发可以直接运行 Go 二进制（go run ./cmd/mawtemail），但生产环境强烈推荐 Docker Compose，便于升级、备份与迁移。",
      },
      {
        q: "如何升级到新版本？",
        a: "Docker 方式：docker compose pull && docker compose up -d，启动时自动执行数据库迁移。建议升级前先执行 mawtctl backup 备份。",
      },
    ],
  },
  {
    title: "DNS 与邮件送达",
    items: [
      {
        q: "为什么发送的邮件进了对方的垃圾箱？",
        a: "最常见的原因是 DNS 配置不完整。请确保配置了 SPF（v=spf1 mx -all）、DKIM 和 DMARC 记录，并使用 dig 验证生效。也可通过 https://www.mail-tester.com 检测得分。",
      },
      {
        q: "MX 记录如何配置？",
        a: "在域名 DNS 控制台添加 MX 记录：主机名 example.com，指向 mail.example.com，优先级 10。同时确保 A 记录 mail → 服务器公网 IP。",
      },
      {
        q: "如何生成 DKIM 密钥？",
        a: "运行 mawtctl dkim-gen --domain example.com --selector mawtemail --out keys/dkim.pem 生成密钥，然后在 DNS 添加 TXT 记录 mawtemail._domainkey，值为输出的公钥。",
      },
    ],
  },
  {
    title: "安全相关",
    items: [
      {
        q: "如何启用 TLS 加密？",
        a: "生成证书后放置到 keys 目录即可。支持自签证书（开发）与 Let's Encrypt（生产，ACME 自动续期）。配置证书后自动启用 STARTTLS、SMTPS 465、IMAPS 993、POP3 STLS。",
      },
      {
        q: "如何开启双因素认证（2FA）？",
        a: "用户在 Webmail 设置中心的安全模块中开启 TOTP 双因素认证，使用标准认证器 App（如 Google Authenticator、Microsoft Authenticator）扫码绑定。",
      },
      {
        q: "邮件数据如何加密存储？",
        a: "传输层全链路 TLS 加密；存储层建议使用加密磁盘或 LUKS 卷。应用层不加密邮件正文，以支持全文搜索。",
      },
    ],
  },
  {
    title: "使用与运维",
    items: [
      {
        q: "如何接入 Outlook / Foxmail / Thunderbird？",
        a: "使用 IMAP 协议：收件服务器 imap.example.com:993（SSL），发件服务器 smtp.example.com:587（STARTTLS），账号密码为 Webmail 登录凭证。IMAP 支持 UIDPLUS/MOVE/IDLE 扩展。",
      },
      {
        q: "如何备份数据？",
        a: "执行 mawtctl backup --out backups，一键备份 PostgreSQL 数据与 Maildir 邮件文件。建议配置定时任务每日备份。",
      },
      {
        q: "如何监控服务状态？",
        a: "服务暴露 Prometheus 格式的 /metrics 端点，可接入 Grafana 监控。同时提供健康检查端口 52101，容器编排可直接探活。",
      },
      {
        q: "单个用户容量限制如何设置？",
        a: "在 config.yaml 的 limits 段配置 default_user_quota_bytes（0 表示不限），也支持按用户单独设置配额。超过配额收信将返回 552。",
      },
      {
        q: "支持多少并发用户？",
        a: "没有硬性限制。受服务器资源与 PostgreSQL 连接池影响，2 核 4GB 服务器可稳定支撑数百用户。外发队列异步投递，高并发时自动排队重试。",
      },
    ],
  },
];

function QAItem({ item }: { item: QA }) {
  const [open, setOpen] = useState(false);
  return (
    <div className="border-b border-[#f1f5f9]">
      <button
        className="flex w-full items-center justify-between gap-4 py-4 text-left"
        onClick={() => setOpen((v) => !v)}
      >
        <span className="text-[0.9375rem] font-semibold text-[#0f172a]">{item.q}</span>
        <ChevronDown
          className={`h-4 w-4 shrink-0 text-[#94a3b8] transition-transform ${open ? "rotate-180" : ""}`}
        />
      </button>
      {open && <p className="pb-4 text-[0.875rem] leading-relaxed text-[#475569]">{item.a}</p>}
    </div>
  );
}

export default function FAQ() {
  return (
    <DocsLayout title="常见问题">
      <h1 className="text-[2rem] font-extrabold tracking-tight text-[#0f172a]">常见问题</h1>
      <p className="mt-2 text-[#64748b]">部署、配置与使用过程中常见问题的解答。</p>

      {FAQ_GROUPS.map((group) => (
        <section key={group.title} className="mt-10">
          <h2 className="mb-2 text-[1.25rem] font-bold text-[#0f172a]">{group.title}</h2>
          <div className="divide-y divide-transparent">
            {group.items.map((item) => (
              <QAItem key={item.q} item={item} />
            ))}
          </div>
        </section>
      ))}

      <div className="mt-12 rounded-xl border border-[#e2e8f0] bg-[#f8fafc] p-4 text-sm text-[#475569]">
        没有找到答案？请在 <a href="https://github.com" target="_blank" rel="noopener noreferrer" className="text-[#2563eb] hover:underline">GitHub Issues</a> 提交问题，我们会尽快回复。
      </div>
    </DocsLayout>
  );
}
