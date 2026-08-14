import { Github, MessageSquare, BookOpen, Users } from "lucide-react";
import { useReveal } from "../hooks/useReveal";

const COMMUNITY_STATS = [
  { icon: Github, value: "开源", label: "Apache 2.0 许可", color: "#0f172a" },
  { icon: MessageSquare, value: "50+", label: "SQL 迁移版本", color: "#2563eb" },
  { icon: Users, value: "6", label: "核心协议支持", color: "#7c3aed" },
  { icon: BookOpen, value: "完善", label: "技术文档", color: "#059669" },
];

const HIGHLIGHTS = [
  {
    title: "零框架依赖",
    desc: "后端基于 Go 标准库构建，无 gin/echo 等框架依赖。自研 SMTP 会话状态机、JWT 认证与 Maildir 存储，代码精简可控。",
    icon: "⚡",
  },
  {
    title: "全协议覆盖",
    desc: "SMTP(MX/提交)、IMAP4rev1(UIDPLUS/MOVE/IDLE)、POP3(STLS)、HTTP REST API，覆盖邮件收发全场景。",
    icon: "📡",
  },
  {
    title: "企业级安全",
    desc: "DKIM/SPF/DMARC 全链路加固，TOTP 双因素，登录审计与地理围栏，敏感邮件加锁。非 root 容器运行。",
    icon: "🛡️",
  },
  {
    title: "运维友好",
    desc: "Prometheus /metrics 监控，mawtctl 一键备份，Docker 多阶段镜像，ACME 自动证书续期，1Panel 应用商店集成。",
    icon: "🔧",
  },
  {
    title: "前端双工程",
    desc: "客户端 Webmail + 管理端控制台，React 19 + Tailwind CSS 4 构建产物 go:embed 打入二进制，单容器部署。",
    icon: "🎨",
  },
  {
    title: "完全免费",
    desc: "Apache 2.0 开源许可，无会员/付费体系。所有能力（容量、群发、大附件、外部账户数）由服务端配置控制。",
    icon: "💎",
  },
];

export default function Community() {
  const { ref, visible } = useReveal(0.05);
  return (
    <section id="community" className="py-24">
      <div className="mx-auto max-w-[1200px] px-5">
        <div ref={ref} className={`reveal mx-auto mb-14 max-w-2xl text-center ${visible ? "is-visible" : ""}`}>
          <span className="section-label">为什么选择</span>
          <h2 className="mt-3 text-[2rem] font-extrabold tracking-tight text-[#0f172a] sm:text-[2.5rem]">
            更多<span className="text-[#2563eb]">亮点</span>
          </h2>
          <p className="mt-3 text-[1.0625rem] text-[#475569]">
            持续探索更好的邮件服务体验，为自托管场景提供最可靠的方案。
          </p>
        </div>

        {/* 开源指标 */}
        <div className={`reveal mb-12 grid grid-cols-2 gap-3 sm:grid-cols-4 ${visible ? "is-visible" : ""}`} style={{ animationDelay: "100ms" }}>
          {COMMUNITY_STATS.map((s) => {
            const Icon = s.icon;
            return (
              <div key={s.label} className="card flex items-center gap-3 rounded-xl px-5 py-4">
                <div className="flex h-10 w-10 shrink-0 items-center justify-center rounded-lg" style={{ backgroundColor: `${s.color}10` }}>
                  <Icon className="h-5 w-5" style={{ color: s.color }} />
                </div>
                <div>
                  <div className="text-xl font-extrabold" style={{ color: s.color }}>{s.value}</div>
                  <div className="text-xs text-[#475569]">{s.label}</div>
                </div>
              </div>
            );
          })}
        </div>

        {/* 亮点网格 */}
        <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
          {HIGHLIGHTS.map((h, i) => {
            const { ref: cardRef, visible: cardVisible } = useReveal(0.1);
            return (
              <div
                key={h.title}
                ref={cardRef}
                className={`reveal card rounded-xl p-5 ${cardVisible ? "is-visible" : ""}`}
                style={{ animationDelay: `${i * 60}ms` }}
              >
                <span className="text-2xl">{h.icon}</span>
                <h4 className="mt-3 text-[0.9375rem] font-bold text-[#0f172a]">{h.title}</h4>
                <p className="mt-1.5 text-[0.8125rem] leading-relaxed text-[#475569]">{h.desc}</p>
              </div>
            );
          })}
        </div>
      </div>
    </section>
  );
}
