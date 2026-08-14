import { ArrowRight, Github, Mail, Search, Settings, Star, Paperclip, Reply, Forward, MoreHorizontal } from "lucide-react";

/* ─── Webmail 产品截图 Mockup ─── */
function WebmailMockup() {
  const folders = [
    { name: "收件箱", count: 12, active: true },
    { name: "已发送", count: 0, active: false },
    { name: "草稿箱", count: 3, active: false },
    { name: "垃圾箱", count: 2, active: false },
    { name: "已删除", count: 0, active: false },
  ];
  const emails = [
    { from: "张", name: "张明远", subject: "Q3 产品规划会议纪要", preview: "各位好，附件是本次会议的完整纪要，请审阅…", time: "10:32", active: true, unread: true },
    { from: "L", name: "Lisa Chen", subject: "Design Review - New Dashboard", preview: "Hi team, please find the latest mockups attached…", time: "09:15", active: false, unread: true },
    { from: "王", name: "王晓峰", subject: "Re: 安全审计整改通知", preview: "已完成全部高危项修复，详见附件报告…", time: "昨天", active: false, unread: false },
    { from: "D", name: "DevOps Bot", subject: "[CI] Build #2847 passed", preview: "Pipeline completed successfully. Deploy to staging…", time: "昨天", active: false, unread: false },
  ];

  return (
    <div className="product-shadow overflow-hidden rounded-xl" style={{ width: "100%", maxWidth: 640 }}>
      {/* 顶栏 */}
      <div className="flex items-center justify-between bg-[#0c1424] px-4 py-2.5">
        <div className="flex items-center gap-2">
          <span className="flex h-6 w-6 items-center justify-center rounded-md bg-[#2563eb]">
            <Mail className="h-3 w-3 text-white" />
          </span>
          <span className="text-sm font-semibold text-white">MawtEmail</span>
        </div>
        <div className="flex items-center gap-3 text-white/40">
          <Search className="h-3.5 w-3.5" />
          <Star className="h-3.5 w-3.5" />
          <Settings className="h-3.5 w-3.5" />
        </div>
      </div>
      {/* 主体三栏 */}
      <div className="flex" style={{ height: 340 }}>
        {/* 左：文件夹 */}
        <div className="mock-sidebar w-[130px] shrink-0 border-r border-white/5 py-2">
          <div className="mb-3 px-3">
            <div className="rounded-md bg-[#2563eb] py-1.5 text-center text-[0.65rem] font-semibold text-white">
              写邮件
            </div>
          </div>
          {folders.map((f) => (
            <div
              key={f.name}
              className={`flex items-center justify-between px-3 py-1.5 text-[0.65rem] ${
                f.active ? "bg-[#2563eb]/20 text-[#60a5fa]" : "text-white/50"
              }`}
            >
              <span>{f.name}</span>
              {f.count > 0 && (
                <span className={`rounded-full px-1.5 py-0.5 text-[0.55rem] ${f.active ? "bg-[#2563eb] text-white" : "bg-white/10 text-white/40"}`}>
                  {f.count}
                </span>
              )}
            </div>
          ))}
          <div className="mx-3 my-3 border-t border-white/5" />
          <div className="px-3 text-[0.55rem] text-white/25">标签</div>
          {["重要", "工作", "个人"].map((t, i) => (
            <div key={t} className="flex items-center gap-1.5 px-3 py-1 text-[0.6rem] text-white/40">
              <span className={`h-1.5 w-1.5 rounded-full ${i === 0 ? "bg-red-400" : i === 1 ? "bg-blue-400" : "bg-green-400"}`} />
              {t}
            </div>
          ))}
        </div>
        {/* 中：邮件列表 */}
        <div className="mock-list w-[200px] shrink-0 border-r border-white/5 overflow-hidden">
          <div className="border-b border-white/5 px-3 py-2 text-[0.6rem] text-white/40">
            收件箱 · <span className="text-[#60a5fa]">12 封未读</span>
          </div>
          {emails.map((e) => (
            <div
              key={e.subject}
              className={`cursor-pointer border-b border-white/[0.03] px-3 py-2.5 ${e.active ? "bg-[#2563eb]/10" : ""}`}
            >
              <div className="flex items-start gap-2">
                <span className={`flex h-6 w-6 shrink-0 items-center justify-center rounded-full text-[0.55rem] font-bold ${
                  e.active ? "bg-[#2563eb] text-white" : "bg-white/10 text-white/50"
                }`}>
                  {e.from}
                </span>
                <div className="min-w-0 flex-1">
                  <div className="flex items-center justify-between">
                    <span className={`truncate text-[0.65rem] ${e.unread ? "font-semibold text-white" : "text-white/60"}`}>{e.name}</span>
                    <span className="text-[0.55rem] text-white/30">{e.time}</span>
                  </div>
                  <div className={`truncate text-[0.6rem] ${e.unread ? "text-white/80" : "text-white/50"}`}>{e.subject}</div>
                  <div className="truncate text-[0.55rem] text-white/30">{e.preview}</div>
                </div>
              </div>
            </div>
          ))}
        </div>
        {/* 右：阅读窗格 */}
        <div className="mock-content flex-1 overflow-hidden">
          <div className="border-b border-white/5 px-4 py-2.5">
            <div className="text-sm font-semibold text-white">Q3 产品规划会议纪要</div>
            <div className="mt-1 flex items-center justify-between">
              <div className="flex items-center gap-2">
                <span className="flex h-6 w-6 items-center justify-center rounded-full bg-[#2563eb] text-[0.55rem] font-bold text-white">张</span>
                <span className="text-[0.65rem] text-white/60">张明远 &lt;zhang@example.com&gt;</span>
              </div>
              <span className="text-[0.6rem] text-white/30">2026-08-11 10:32</span>
            </div>
          </div>
          {/* 工具栏 */}
          <div className="flex items-center gap-3 border-b border-white/5 px-4 py-1.5 text-white/40">
            <Reply className="h-3.5 w-3.5" />
            <Forward className="h-3.5 w-3.5" />
            <Star className="h-3.5 w-3.5" />
            <MoreHorizontal className="h-3.5 w-3.5 ml-auto" />
          </div>
          {/* 正文 */}
          <div className="px-4 py-3 text-[0.65rem] leading-relaxed text-white/60">
            <p>各位好，</p>
            <p className="mt-1.5">附件是本次 Q3 产品规划会议的完整纪要，涵盖以下议题：</p>
            <ul className="mt-1.5 ml-4 list-disc space-y-0.5">
              <li>Q3 OKR 对齐与优先级确认</li>
              <li>自托管邮件安全合规方案</li>
              <li>企业版功能路线图讨论</li>
            </ul>
            <p className="mt-1.5">请各位审阅并于本周五前反馈。</p>
          </div>
          {/* 附件 */}
          <div className="mx-4 mt-1 flex items-center gap-2 rounded-lg border border-white/10 bg-white/[0.03] px-3 py-2">
            <Paperclip className="h-3.5 w-3.5 text-white/30" />
            <span className="text-[0.6rem] text-white/50">Q3_产品规划_会议纪要.pdf</span>
            <span className="ml-auto text-[0.55rem] text-white/25">2.4 MB</span>
          </div>
        </div>
      </div>
    </div>
  );
}

/* ─── Hero 主区块 ─── */
export default function Hero() {
  return (
    <section id="top" className="relative overflow-hidden bg-[#0f172a] pb-24 pt-32">
      {/* 装饰光晕 */}
      <div className="absolute -left-40 top-20 h-[500px] w-[500px] rounded-full bg-[#2563eb]/15 blur-[120px]" />
      <div className="absolute -right-20 top-40 h-[400px] w-[400px] rounded-full bg-[#7c3aed]/10 blur-[100px]" />
      {/* 网格 */}
      <div className="absolute inset-0 opacity-[0.03]"
        style={{
          backgroundImage: "linear-gradient(rgba(255,255,255,0.5) 1px, transparent 1px), linear-gradient(90deg, rgba(255,255,255,0.5) 1px, transparent 1px)",
          backgroundSize: "60px 60px",
        }}
      />

      <div className="relative mx-auto grid max-w-[1200px] items-center gap-12 px-5 lg:grid-cols-[1fr_1.1fr]">
        {/* 左侧文案 */}
        <div>
          <div className="mb-6 inline-flex items-center gap-2 rounded-full border border-[#2563eb]/30 bg-[#2563eb]/10 px-4 py-1.5">
            <span className="h-1.5 w-1.5 rounded-full bg-[#22c55e]" style={{ animation: "var(--animate-pulse-slow)" }} />
            <span className="text-[0.75rem] font-medium text-[#93c5fd]">开源 · Apache 2.0 许可</span>
          </div>

          <h1 className="text-[2.75rem] font-extrabold leading-[1.1] tracking-tight text-white sm:text-[3.25rem] lg:text-[3.75rem]">
            自托管的
            <br />
            <span className="text-[#60a5fa]">现代化邮件服务器</span>
          </h1>
          <p className="mt-5 max-w-md text-[1.0625rem] leading-relaxed text-[#94a3b8]">
            Go + React 全栈实现，单二进制部署。内置 SMTP / IMAP / POP3 / REST API
            与 Webmail 界面，DKIM / SPF / DMARC 全链路安全加固。
          </p>

          <div className="mt-8 flex flex-wrap gap-3">
            <a href="#quick-start" className="btn-primary">
              免费安装
              <ArrowRight className="h-4 w-4" />
            </a>
            <a
              href="https://github.com"
              target="_blank"
              rel="noopener noreferrer"
              className="btn-ghost"
            >
              <Github className="h-4 w-4" />
              查看源码
            </a>
          </div>

          {/* 亮点标签 */}
          <div className="mt-8 flex flex-wrap gap-2">
            {["一条命令部署", "Outlook/Foxmail 兼容", "企业级安全", "Docker 镜像"].map((t) => (
              <span key={t} className="rounded-full border border-white/10 bg-white/5 px-3 py-1 text-[0.75rem] text-[#94a3b8]">
                {t}
              </span>
            ))}
          </div>
        </div>

        {/* 右侧产品截图 */}
        <div className="relative hidden lg:block">
          <div className="absolute -inset-8 rounded-3xl bg-gradient-to-br from-[#2563eb]/10 via-transparent to-[#7c3aed]/10 blur-3xl" />
          <div className="relative" style={{ animation: "var(--animate-float)" }}>
            <WebmailMockup />
          </div>
        </div>
      </div>

      {/* 底部渐隐到白色 */}
      <div className="absolute inset-x-0 bottom-0 h-20 bg-gradient-to-b from-transparent to-white" />
    </section>
  );
}
