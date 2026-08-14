import { useState } from "react";
import { Copy, Check, Box, Terminal, CheckCircle2 } from "lucide-react";
import { useReveal } from "../hooks/useReveal";

/* ─── 步骤定义 ─── */
const STEPS = [
  { num: "01", title: "准备环境", desc: "安装 Docker 和 Docker Compose，确保服务器有公网 IP 和域名。" },
  { num: "02", title: "编写配置", desc: "创建 docker-compose.yml，配置数据库连接、域名和密钥。" },
  { num: "03", title: "一键启动", desc: "运行 docker compose up -d，配置 DNS 记录后即可访问 Webmail。" },
];

/* ─── Docker Compose 代码 ─── */
function DockerCode() {
  return (
    <pre className="code-block p-5 text-[0.8125rem] leading-7">
      <code>
        <span className="tok-cm"># docker-compose.yml</span>{"\n"}
        <span className="tok-kw">services</span>
        <span className="tok-op">:</span>{"\n"}
        {"  "}<span className="tok-kw">mawtemail</span>
        <span className="tok-op">:</span>{"\n"}
        {"    "}<span className="tok-kw">image</span>
        <span className="tok-op">:</span> <span className="tok-str">mawtemail/mawtemail:latest</span>{"\n"}
        {"    "}<span className="tok-kw">ports</span>
        <span className="tok-op">:</span>{"\n"}
        {"      "}<span className="tok-op">-</span> <span className="tok-str">"25:25"</span>   <span className="tok-cm"># MX 收信</span>{"\n"}
        {"      "}<span className="tok-op">-</span> <span className="tok-str">"465:465"</span> <span className="tok-cm"># SMTPS</span>{"\n"}
        {"      "}<span className="tok-op">-</span> <span className="tok-str">"587:587"</span> <span className="tok-cm"># 客户端提交</span>{"\n"}
        {"      "}<span className="tok-op">-</span> <span className="tok-str">"993:993"</span> <span className="tok-cm"># IMAPS</span>{"\n"}
        {"      "}<span className="tok-op">-</span> <span className="tok-str">"52100:52100"</span> <span className="tok-cm"># Webmail</span>{"\n"}
        {"    "}<span className="tok-kw">environment</span>
        <span className="tok-op">:</span>{"\n"}
        {"      "}<span className="tok-kw">MAWT_DATABASE_DSN</span>
        <span className="tok-op">:</span> <span className="tok-str">"postgres://user:pass@db:5432/mawtemail"</span>{"\n"}
        {"      "}<span className="tok-kw">MAWT_DOMAIN</span>
        <span className="tok-op">:</span> <span className="tok-str">"example.com"</span>{"\n"}
        {"      "}<span className="tok-kw">MAWT_JWT_SECRET</span>
        <span className="tok-op">:</span> <span className="tok-str">"change-me-in-production"</span>{"\n"}
        {"    "}<span className="tok-kw">volumes</span>
        <span className="tok-op">:</span> <span className="tok-op">[</span><span className="tok-str">maildir:/data/maildir</span>, <span className="tok-str">keys:/data/keys</span><span className="tok-op">]</span>{"\n"}
        {"    "}<span className="tok-kw">depends_on</span>
        <span className="tok-op">:</span> <span className="tok-op">[</span><span className="tok-str">db</span><span className="tok-op">]</span>{"\n\n"}
        {"  "}<span className="tok-kw">db</span>
        <span className="tok-op">:</span>{"\n"}
        {"    "}<span className="tok-kw">image</span>
        <span className="tok-op">:</span> <span className="tok-str">postgres:16</span>{"\n"}
        {"    "}<span className="tok-kw">volumes</span>
        <span className="tok-op">:</span> <span className="tok-op">[</span><span className="tok-str">pgdata:/var/lib/postgresql/data</span><span className="tok-op">]</span>{"\n\n"}
        <span className="tok-kw">volumes</span>
        <span className="tok-op">:</span> <span className="tok-op">{"{"}</span> <span className="tok-kw">maildir</span>
        <span className="tok-op">:</span> <span className="tok-op">{"{}"},</span> <span className="tok-kw">keys</span>
        <span className="tok-op">:</span> <span className="tok-op">{"{}"},</span> <span className="tok-kw">pgdata</span>
        <span className="tok-op">:</span> <span className="tok-op">{"{}"}</span> <span className="tok-op">{"}"}</span>
      </code>
    </pre>
  );
}

/* ─── 本地开发代码 ─── */
function DevCode() {
  return (
    <pre className="code-block p-5 text-[0.8125rem] leading-7">
      <code>
        <span className="tok-cm"># 1. 初始化数据库</span>{"\n"}
        <span className="tok-fn">createdb</span> <span className="tok-str">mawtemail</span>{"\n\n"}
        <span className="tok-cm"># 2. 配置</span>{"\n"}
        <span className="tok-fn">cp</span> config.example.yaml config.yaml{"\n"}
        <span className="tok-cm"># 编辑 config.yaml: database.dsn / auth.jwt_secret</span>{"\n\n"}
        <span className="tok-cm"># 3. 启动后端</span>{"\n"}
        <span className="tok-fn">go</span> <span className="tok-kw">run</span> ./cmd/mawtemail <span className="tok-op">-config</span> <span className="tok-str">config.yaml</span>{"\n\n"}
        <span className="tok-cm"># 4. 启动前端(可选)</span>{"\n"}
        <span className="tok-fn">cd</span> web <span className="tok-op">&&</span> <span className="tok-fn">npm</span> <span className="tok-kw">run</span> <span className="tok-str">dev</span>{"\n\n"}
        <span className="tok-cm"># 创建域名与用户</span>{"\n"}
        <span className="tok-fn">go</span> <span className="tok-kw">run</span> ./cmd/mawtctl domain-add <span className="tok-op">--name</span> <span className="tok-str">example.com</span>{"\n"}
        <span className="tok-fn">go</span> <span className="tok-kw">run</span> ./cmd/mawtctl user-add <span className="tok-op">--domain</span> <span className="tok-str">example.com</span> <span className="tok-op">--local</span> <span className="tok-str">alice</span>
      </code>
    </pre>
  );
}

export default function QuickStart() {
  const [tab, setTab] = useState<"docker" | "dev">("docker");
  const [copied, setCopied] = useState(false);
  const { ref, visible } = useReveal(0.05);

  const handleCopy = () => {
    const cmd = tab === "docker"
      ? "docker compose up -d"
      : "go run ./cmd/mawtemail -config config.yaml";
    navigator.clipboard?.writeText(cmd);
    setCopied(true);
    setTimeout(() => setCopied(false), 2000);
  };

  return (
    <section id="quick-start" className="py-24 section-alt">
      <div className="mx-auto max-w-[1200px] px-5">
        <div ref={ref} className={`reveal mx-auto mb-14 max-w-2xl text-center ${visible ? "is-visible" : ""}`}>
          <span className="section-label">快速开始</span>
          <h2 className="mt-3 text-[2rem] font-extrabold tracking-tight text-[#0f172a] sm:text-[2.5rem]">
            <span className="text-[#2563eb]">三步</span>部署，即刻使用
          </h2>
          <p className="mt-3 text-[1.0625rem] text-[#475569]">
            推荐 Docker Compose 一键部署，也支持本地开发模式。
          </p>
        </div>

        {/* 步骤 */}
        <div className={`reveal mb-10 flex flex-wrap justify-center gap-6 ${visible ? "is-visible" : ""}`} style={{ animationDelay: "100ms" }}>
          {STEPS.map((s, i) => (
            <div key={s.num} className="flex items-start gap-3">
              <span className="flex h-10 w-10 shrink-0 items-center justify-center rounded-full bg-[#2563eb] text-sm font-bold text-white">
                {s.num}
              </span>
              <div>
                <div className="text-sm font-bold text-[#0f172a]">{s.title}</div>
                <div className="mt-0.5 text-xs text-[#475569] max-w-[200px]">{s.desc}</div>
              </div>
              {i < STEPS.length - 1 && (
                <span className="ml-4 hidden text-[#cbd5e1] sm:block">→</span>
              )}
            </div>
          ))}
        </div>

        {/* Tab */}
        <div className={`reveal mx-auto max-w-[720px] ${visible ? "is-visible" : ""}`} style={{ animationDelay: "200ms" }}>
          <div className="mb-3 flex justify-center gap-2">
            {([
              { key: "docker" as const, label: "Docker Compose", icon: Box, tag: "推荐" },
              { key: "dev" as const, label: "本地开发", icon: Terminal, tag: "" },
            ]).map((t) => {
              const Icon = t.icon;
              return (
                <button
                  key={t.key}
                  onClick={() => setTab(t.key)}
                  className={`flex items-center gap-2 rounded-lg border px-4 py-2 text-sm font-medium transition-all ${
                    tab === t.key
                      ? "border-[#2563eb]/30 bg-[#eff6ff] text-[#2563eb]"
                      : "border-[#e2e8f0] bg-white text-[#475569] hover:border-[#2563eb]/20"
                  }`}
                >
                  <Icon className="h-4 w-4" />
                  {t.label}
                  {t.tag && <span className="rounded bg-[#2563eb] px-1.5 py-0.5 text-[0.55rem] font-bold text-white">{t.tag}</span>}
                </button>
              );
            })}
          </div>

          {/* 代码 */}
          <div className="relative">
            {tab === "docker" ? <DockerCode /> : <DevCode />}
            <button
              onClick={handleCopy}
              className="absolute right-3 top-3 flex items-center gap-1.5 rounded-lg border border-white/10 bg-white/10 px-2.5 py-1 text-xs text-white/70 backdrop-blur transition-all hover:bg-white/20 hover:text-white"
            >
              {copied ? <><Check className="h-3 w-3 text-[#22c55e]" /> 已复制</> : <><Copy className="h-3 w-3" /> 复制</>}
            </button>
          </div>

          {/* DNS 提示 */}
          <div className="mt-4 flex items-start gap-2 rounded-xl border border-[#e2e8f0] bg-white p-4">
            <CheckCircle2 className="mt-0.5 h-4 w-4 shrink-0 text-[#2563eb]" />
            <div className="text-[0.8125rem] text-[#475569]">
              <span className="font-semibold text-[#0f172a]">部署后配置 DNS：</span>
              添加 MX 记录指向你的服务器，配置 SPF / DKIM / DMARC TXT 记录确保邮件送达率。
              详见部署文档。
            </div>
          </div>
        </div>
      </div>
    </section>
  );
}
