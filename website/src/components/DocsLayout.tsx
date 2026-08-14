import { ReactNode, useState } from "react";
import { NavLink } from "react-router-dom";
import { Menu, X, BookOpen, Rocket, Network, Code2, HelpCircle } from "lucide-react";

const DOC_NAV = [
  { to: "/docs/manual", label: "操作手册", icon: BookOpen },
  { to: "/docs/deploy", label: "部署指南", icon: Rocket },
  { to: "/docs/architecture", label: "架构文档", icon: Network },
  { to: "/docs/develop", label: "开发指南", icon: Code2 },
  { to: "/docs/faq", label: "常见问题", icon: HelpCircle },
];

export default function DocsLayout({ title, children }: { title: string; children: ReactNode }) {
  const [sidebarOpen, setSidebarOpen] = useState(false);

  return (
    <div className="bg-[#f8fafc]">
      <div className="mx-auto max-w-[1200px] px-5 pt-28 pb-20">
        {/* 面包屑 */}
        <div className="mb-6 flex items-center gap-2 text-sm text-[#94a3b8]">
          <a href="/" className="flex items-center gap-1.5 transition-colors hover:text-[#2563eb]">
            <BookOpen className="h-3.5 w-3.5" />
            首页
          </a>
          <span>/</span>
          <span className="font-medium text-[#0f172a]">文档</span>
          <span>/</span>
          <span className="text-[#475569]">{title}</span>
        </div>

        {/* 移动端目录按钮 */}
        <button
          className="mb-4 flex items-center gap-2 rounded-lg border border-[#e2e8f0] bg-white px-4 py-2 text-sm font-medium text-[#475569] lg:hidden"
          onClick={() => setSidebarOpen((v) => !v)}
        >
          {sidebarOpen ? <X className="h-4 w-4" /> : <Menu className="h-4 w-4" />}
          文档目录
        </button>

        <div className="flex gap-8">
          {/* 侧边栏 */}
          <aside
            className={`${
              sidebarOpen ? "block" : "hidden"
            } w-52 shrink-0 lg:block`}
          >
            <nav className="sticky top-24 space-y-1 rounded-xl border border-[#e2e8f0] bg-white p-3">
              <div className="px-2 pb-2 text-[0.6875rem] font-bold uppercase tracking-wider text-[#94a3b8]">
                文档
              </div>
              {DOC_NAV.map((item) => {
                const Icon = item.icon;
                return (
                  <NavLink
                    key={item.to}
                    to={item.to}
                    onClick={() => setSidebarOpen(false)}
                    className={({ isActive }) =>
                      `flex items-center gap-2.5 rounded-lg px-3 py-2 text-sm font-medium transition-colors ${
                        isActive
                          ? "bg-[#eff6ff] text-[#2563eb]"
                          : "text-[#475569] hover:bg-[#f8fafc] hover:text-[#0f172a]"
                      }`
                    }
                  >
                    <Icon className="h-4 w-4" />
                    {item.label}
                  </NavLink>
                );
              })}
            </nav>
          </aside>

          {/* 内容区 */}
          <div className="min-w-0 flex-1">
            <div className="rounded-2xl border border-[#e2e8f0] bg-white p-6 sm:p-10">
              {children}
            </div>
          </div>
        </div>
      </div>
    </div>
  );
}
