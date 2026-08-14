import { Link } from "react-router-dom";
import { Mail, Github } from "lucide-react";

const FOOTER_COLS = [
  {
    title: "产品",
    links: [
      { label: "核心功能", href: "/#features" },
      { label: "应用场景", href: "/#scenarios" },
      { label: "产品对比", href: "/compare" },
      { label: "快速开始", href: "/#quick-start" },
      { label: "更多亮点", href: "/#community" },
    ],
    internal: true,
  },
  {
    title: "文档",
    links: [
      { label: "操作手册", href: "/docs/manual" },
      { label: "部署指南", href: "/docs/deploy" },
      { label: "架构文档", href: "/docs/architecture" },
      { label: "开发指南", href: "/docs/develop" },
      { label: "常见问题", href: "/docs/faq" },
    ],
    internal: true,
  },
  {
    title: "社区",
    links: [
      { label: "GitHub 仓库", href: "https://github.com", external: true },
      { label: "问题反馈", href: "https://github.com", external: true },
      { label: "功能建议", href: "https://github.com", external: true },
      { label: "贡献指南", href: "https://github.com", external: true },
    ],
    internal: false,
  },
  {
    title: "支持",
    links: [
      { label: "联系我们", href: "mailto:support@example.com", external: true },
      { label: "安全公告", href: "/docs/faq" },
      { label: "更新日志", href: "https://github.com", external: true },
      { label: "许可证", href: "https://github.com", external: true },
    ],
    internal: false,
  },
];

export default function Footer() {
  return (
    <footer className="bg-[#0f172a] text-white">
      <div className="mx-auto max-w-[1200px] px-5 py-16">
        <div className="grid gap-10 lg:grid-cols-[1.4fr_3fr]">
          {/* 品牌 */}
          <div>
            <Link to="/" className="flex items-center gap-2">
              <span className="flex h-8 w-8 items-center justify-center rounded-lg bg-[#2563eb]">
                <Mail className="h-4 w-4 text-white" />
              </span>
              <span className="text-[1.125rem] font-bold tracking-tight">MawtEmail</span>
            </Link>
            <p className="mt-4 max-w-xs text-[0.875rem] leading-relaxed text-[#94a3b8]">
              现代化、可自托管的开源邮件服务器与 Webmail。
              Go + React 全栈实现，单二进制部署。
            </p>
            <div className="mt-5 flex gap-3">
              <a
                href="https://github.com"
                target="_blank"
                rel="noopener noreferrer"
                className="flex h-9 w-9 items-center justify-center rounded-lg border border-white/10 text-[#94a3b8] transition-colors hover:border-white/30 hover:text-white"
                aria-label="GitHub"
              >
                <Github className="h-4 w-4" />
              </a>
            </div>
          </div>

          {/* 链接列 */}
          <div className="grid grid-cols-2 gap-8 sm:grid-cols-4">
            {FOOTER_COLS.map((col) => (
              <div key={col.title}>
                <h4 className="mb-4 text-[0.8125rem] font-bold uppercase tracking-wider text-[#64748b]">{col.title}</h4>
                <ul className="space-y-2.5">
                  {col.links.map((l) =>
                    "external" in l && l.external ? (
                      <li key={l.label}>
                        <a
                          href={l.href}
                          target="_blank"
                          rel="noopener noreferrer"
                          className="text-[0.875rem] text-[#94a3b8] transition-colors hover:text-white"
                        >
                          {l.label}
                        </a>
                      </li>
                    ) : (
                      <li key={l.label}>
                        <Link to={l.href} className="text-[0.875rem] text-[#94a3b8] transition-colors hover:text-white">
                          {l.label}
                        </Link>
                      </li>
                    ),
                  )}
                </ul>
              </div>
            ))}
          </div>
        </div>

        {/* 底部 */}
        <div className="mt-12 flex flex-col items-center justify-between gap-3 border-t border-white/10 pt-6 sm:flex-row">
          <p className="text-xs text-[#475569]">
            © 2026 MawtEmail Contributors. 基于{" "}
            <a
              href="https://github.com"
              target="_blank"
              rel="noopener noreferrer"
              className="text-[#64748b] hover:text-white"
            >
              Apache License 2.0
            </a>{" "}
            开源。
          </p>
          <p className="flex items-center gap-2 text-xs text-[#475569]">
            <span className="h-1.5 w-1.5 rounded-full bg-[#22c55e]" />
            自托管 · 零依赖 · 完全免费
          </p>
        </div>
      </div>
    </footer>
  );
}
