import { Building2, User, Code2, GraduationCap } from "lucide-react";
import { useReveal } from "../hooks/useReveal";

const SCENARIOS = [
  {
    icon: Building2,
    title: "企业自托管邮件",
    desc: "完全掌控邮件数据，满足合规审计要求。DKIM/SPF/DMARC 全链路安全加固，登录审计与异常提醒，数据不出内网。",
    points: ["数据自主可控", "合规审计", "降低 SaaS 成本"],
    color: "#2563eb",
  },
  {
    icon: User,
    title: "个人/团队域名邮箱",
    desc: "在自有域名上运行专属邮箱，告别 Gmail/Outlook 的隐私担忧。Webmail + 桌面客户端双模式，随时随地收发邮件。",
    points: ["自有域名", "隐私保护", "多端同步"],
    color: "#7c3aed",
  },
  {
    icon: Code2,
    title: "开发与测试环境",
    desc: "REST API 完整覆盖，JWT 双令牌认证，对接任意客户端。Docker 一键部署，适合开发团队搭建内部邮件测试环境。",
    points: ["REST API 全覆盖", "Docker 秒级部署", "CI/CD 集成"],
    color: "#0891b2",
  },
  {
    icon: GraduationCap,
    title: "教育与组织通讯",
    desc: "为学校、社团、非营利组织搭建内部邮件系统。支持别名、邮件组、Catch-all 通配，灵活管理多用户通讯。",
    points: ["别名与邮件组", "Catch-all 通配", "多域管理"],
    color: "#059669",
  },
];

export default function UseCases() {
  const { ref, visible } = useReveal(0.05);
  return (
    <section id="scenarios" className="py-24 section-alt">
      <div className="mx-auto max-w-[1200px] px-5">
        <div ref={ref} className={`reveal mx-auto mb-14 max-w-2xl text-center ${visible ? "is-visible" : ""}`}>
          <span className="section-label">应用场景</span>
          <h2 className="mt-3 text-[2rem] font-extrabold tracking-tight text-[#0f172a] sm:text-[2.5rem]">
            多场景覆盖，<span className="text-[#2563eb]">灵活适配</span>
          </h2>
          <p className="mt-3 text-[1.0625rem] text-[#475569]">
            从企业级自托管到个人域名邮箱，MawtEmail 为不同场景提供可靠方案。
          </p>
        </div>

        <div className="grid gap-5 sm:grid-cols-2">
          {SCENARIOS.map((s, i) => {
            const Icon = s.icon;
            const { ref: cardRef, visible: cardVisible } = useReveal(0.1);
            return (
              <div
                key={s.title}
                ref={cardRef}
                className={`reveal card rounded-2xl p-6 ${cardVisible ? "is-visible" : ""}`}
                style={{ animationDelay: `${i * 100}ms` }}
              >
                <div className="mb-4 flex h-12 w-12 items-center justify-center rounded-xl" style={{ backgroundColor: `${s.color}12` }}>
                  <Icon className="h-6 w-6" style={{ color: s.color }} />
                </div>
                <h3 className="text-lg font-bold text-[#0f172a]">{s.title}</h3>
                <p className="mt-2 text-[0.9375rem] leading-relaxed text-[#475569]">{s.desc}</p>
                <div className="mt-4 flex flex-wrap gap-2">
                  {s.points.map((p) => (
                    <span key={p} className="badge" style={{ color: s.color, backgroundColor: `${s.color}08`, borderColor: `${s.color}20` }}>
                      {p}
                    </span>
                  ))}
                </div>
              </div>
            );
          })}
        </div>
      </div>
    </section>
  );
}
