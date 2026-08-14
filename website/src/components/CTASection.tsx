import { ArrowRight, Github, BookOpen } from "lucide-react";
import { useReveal } from "../hooks/useReveal";

export default function CTASection() {
  const { ref, visible } = useReveal(0.1);
  return (
    <section className="py-24 section-alt">
      <div className="mx-auto max-w-[1200px] px-5">
        <div
          ref={ref}
          className={`reveal relative overflow-hidden rounded-3xl bg-[#0f172a] px-8 py-16 text-center sm:px-16 sm:py-20 ${visible ? "is-visible" : ""}`}
        >
          {/* 装饰 */}
          <div className="absolute -left-20 -top-20 h-[300px] w-[300px] rounded-full bg-[#2563eb]/20 blur-[100px]" />
          <div className="absolute -bottom-20 -right-20 h-[250px] w-[250px] rounded-full bg-[#7c3aed]/15 blur-[80px]" />
          <div className="absolute inset-0 opacity-[0.03]"
            style={{
              backgroundImage: "linear-gradient(rgba(255,255,255,0.5) 1px, transparent 1px), linear-gradient(90deg, rgba(255,255,255,0.5) 1px, transparent 1px)",
              backgroundSize: "40px 40px",
            }}
          />

          <div className="relative">
            <h2 className="text-[2rem] font-extrabold tracking-tight text-white sm:text-[2.75rem]">
              准备好开始了吗？
            </h2>
            <p className="mx-auto mt-4 max-w-lg text-[1.0625rem] text-[#94a3b8]">
              一条命令即可在你的服务器上运行完整邮件系统。完全开源，完全免费。
            </p>

            <div className="mt-8 flex flex-wrap justify-center gap-3">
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
              <a href="/docs/deploy" className="btn-ghost">
                <BookOpen className="h-4 w-4" />
                部署文档
              </a>
            </div>

            <div className="mt-8 flex flex-wrap justify-center gap-x-6 gap-y-1 text-[0.8125rem] text-[#64748b]">
              <span>✓ Apache 2.0 许可</span>
              <span>✓ Docker 一键部署</span>
              <span>✓ 完整文档支持</span>
            </div>
          </div>
        </div>
      </div>
    </section>
  );
}
