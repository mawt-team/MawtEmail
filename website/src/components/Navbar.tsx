import { useEffect, useState } from "react";
import { Link, useLocation } from "react-router-dom";
import { Menu, X, Github, ChevronDown } from "lucide-react";

const LINKS = [
  { href: "/#features", label: "核心功能" },
  { href: "/#scenarios", label: "应用场景" },
  { href: "/#quick-start", label: "快速开始" },
  { href: "/compare", label: "产品对比", route: true },
  {
    label: "文档",
    children: [
      { to: "/docs/manual", label: "操作手册" },
      { to: "/docs/deploy", label: "部署指南" },
      { to: "/docs/architecture", label: "架构文档" },
      { to: "/docs/develop", label: "开发指南" },
      { to: "/docs/faq", label: "常见问题" },
    ],
  },
];

export default function Navbar() {
  const [scrolled, setScrolled] = useState(false);
  const [open, setOpen] = useState(false);
  const [docsOpen, setDocsOpen] = useState(false);
  const location = useLocation();
  const onDocPage = location.pathname.startsWith("/docs");

  useEffect(() => {
    const fn = () => setScrolled(window.scrollY > 20);
    window.addEventListener("scroll", fn, { passive: true });
    fn();
    return () => window.removeEventListener("scroll", fn);
  }, []);

  // 路由切换时关闭菜单
  useEffect(() => {
    setOpen(false);
    setDocsOpen(false);
  }, [location.pathname]);

  const solid = scrolled || onDocPage;

  return (
    <header
      className={`fixed inset-x-0 top-0 z-50 transition-all duration-300 ${
        solid
          ? "border-b border-[#e2e8f0] bg-white/95 shadow-sm backdrop-blur-md"
          : "border-b border-transparent bg-transparent"
      }`}
    >
      <nav className="mx-auto flex h-16 max-w-[1200px] items-center justify-between px-5">
        {/* Logo */}
        <Link to="/" className="flex items-center gap-2">
          <img src="/favicon.png" alt="MawtEmail" className="h-8 w-8 rounded-lg object-cover" />
          <span className={`text-[1.125rem] font-bold tracking-tight ${solid ? "text-[#0f172a]" : "text-white"}`}>
            MawtEmail
          </span>
        </Link>

        {/* 桌面导航 */}
        <div className="hidden items-center gap-7 md:flex">
          {LINKS.map((l) =>
            l.children ? (
              <div key={l.label} className="relative" onMouseEnter={() => setDocsOpen(true)} onMouseLeave={() => setDocsOpen(false)}>
                <button
                  className={`flex items-center gap-1 text-sm font-medium transition-colors ${
                    solid ? "text-[#475569] hover:text-[#2563eb]" : "text-white/70 hover:text-white"
                  }`}
                >
                  {l.label}
                  <ChevronDown className="h-3.5 w-3.5" />
                </button>
                {docsOpen && (
                  <div className="absolute left-1/2 top-full w-40 -translate-x-1/2 pt-3">
                    <div className="overflow-hidden rounded-xl border border-[#e2e8f0] bg-white p-1.5 shadow-xl shadow-black/5">
                      {l.children.map((c) => (
                        <Link
                          key={c.to}
                          to={c.to}
                          className={`block rounded-lg px-3 py-2 text-sm font-medium transition-colors ${
                            location.pathname === c.to
                              ? "bg-[#eff6ff] text-[#2563eb]"
                              : "text-[#475569] hover:bg-[#f8fafc] hover:text-[#0f172a]"
                          }`}
                        >
                          {c.label}
                        </Link>
                      ))}
                    </div>
                  </div>
                )}
              </div>
            ) : "route" in l && l.route ? (
              <Link
                key={l.href}
                to={l.href}
                className={`text-sm font-medium transition-colors ${
                  solid ? "text-[#475569] hover:text-[#2563eb]" : "text-white/70 hover:text-white"
                }`}
              >
                {l.label}
              </Link>
            ) : (
              <a
                key={l.href}
                href={l.href}
                className={`text-sm font-medium transition-colors ${
                  solid ? "text-[#475569] hover:text-[#2563eb]" : "text-white/70 hover:text-white"
                }`}
              >
                {l.label}
              </a>
            ),
          )}
        </div>

        {/* 右侧按钮 */}
        <div className="hidden items-center gap-3 md:flex">
          <a
            href="https://github.com"
            target="_blank"
            rel="noopener noreferrer"
            className={`flex h-9 w-9 items-center justify-center rounded-lg transition-colors ${
              solid ? "text-[#475569] hover:bg-[#f1f5f9] hover:text-[#0f172a]" : "text-white/70 hover:bg-white/10 hover:text-white"
            }`}
            aria-label="GitHub"
          >
            <Github className="h-[1.125rem] w-[1.125rem]" />
          </a>
          <a
            href="/#quick-start"
            className={`rounded-lg px-4 py-2 text-sm font-semibold transition-all ${
              solid
                ? "bg-[#2563eb] text-white hover:bg-[#1d4ed8] hover:shadow-md"
                : "bg-white text-[#0f172a] hover:bg-white/90"
            }`}
          >
            立即部署
          </a>
        </div>

        {/* 移动端 */}
        <button
          className={`flex h-9 w-9 items-center justify-center rounded-lg md:hidden ${solid ? "text-[#0f172a]" : "text-white"}`}
          onClick={() => setOpen((v) => !v)}
          aria-label="菜单"
        >
          {open ? <X className="h-5 w-5" /> : <Menu className="h-5 w-5" />}
        </button>
      </nav>

      {open && (
        <div className="border-t border-[#e2e8f0] bg-white px-5 py-4 md:hidden">
          <div className="flex flex-col gap-3">
            {LINKS.map((l) =>
              l.children ? (
                <div key={l.label}>
                  <div className="text-sm font-bold text-[#0f172a]">{l.label}</div>
                  <div className="mt-2 flex flex-col gap-2 pl-2">
                    {l.children.map((c) => (
                      <Link key={c.to} to={c.to} className="text-sm text-[#475569]">
                        {c.label}
                      </Link>
                    ))}
                  </div>
                </div>
              ) : "route" in l && l.route ? (
                <Link key={l.href} to={l.href} onClick={() => setOpen(false)} className="text-sm font-medium text-[#475569]">
                  {l.label}
                </Link>
              ) : (
                <a key={l.href} href={l.href} onClick={() => setOpen(false)} className="text-sm font-medium text-[#475569]">
                  {l.label}
                </a>
              ),
            )}
            <a
              href="/#quick-start"
              onClick={() => setOpen(false)}
              className="mt-2 rounded-lg bg-[#2563eb] px-4 py-2.5 text-center text-sm font-semibold text-white"
            >
              立即部署
            </a>
          </div>
        </div>
      )}
    </header>
  );
}
