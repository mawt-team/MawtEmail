import { useReveal } from "../hooks/useReveal";

const STATS = [
  { value: "50+", suffix: "", label: "SQL 迁移版本", desc: "持续迭代" },
  { value: "6", suffix: " 协议", label: "SMTP·IMAP·POP3", desc: "全协议覆盖" },
  { value: "0", suffix: "", label: "外部框架依赖", desc: "Go 标准库实现" },
  { value: "1", suffix: " 条命令", label: "Docker 部署", desc: "分钟级上线" },
];

export default function Stats() {
  const { ref, visible } = useReveal(0.1);
  return (
    <section className="relative -mt-12 z-10 pb-4">
      <div className="mx-auto max-w-[1200px] px-5">
        <div
          ref={ref}
          className={`reveal card grid grid-cols-2 divide-x divide-[#e2e8f0] rounded-2xl shadow-lg shadow-black/5 lg:grid-cols-4 ${
            visible ? "is-visible" : ""
          }`}
        >
          {STATS.map((s, i) => (
            <div key={i} className="px-6 py-6 text-center lg:py-7">
              <div className="text-[2rem] font-extrabold tracking-tight text-[#2563eb]">
                {s.value}
                <span className="text-[1rem] font-semibold text-[#2563eb]/70">{s.suffix}</span>
              </div>
              <div className="mt-1 text-sm font-semibold text-[#0f172a]">{s.label}</div>
              <div className="mt-0.5 text-xs text-[#94a3b8]">{s.desc}</div>
            </div>
          ))}
        </div>
      </div>
    </section>
  );
}
