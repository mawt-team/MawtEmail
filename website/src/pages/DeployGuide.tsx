import DocsLayout from "../components/DocsLayout";

/* ─── 文档内小组件 ─── */
function Code({ children }: { children: React.ReactNode }) {
  return (
    <code className="rounded bg-[#f1f5f9] px-1.5 py-0.5 font-mono text-[0.8125rem] text-[#2563eb]">
      {children}
    </code>
  );
}

function Pre({ children }: { children: React.ReactNode }) {
  return <pre className="code-block mt-3 p-4 text-[0.8125rem] leading-7">{children}</pre>;
}

function H2({ id, children }: { id: string; children: React.ReactNode }) {
  return (
    <h2 id={id} className="mt-12 mb-4 scroll-mt-24 text-[1.5rem] font-extrabold tracking-tight text-[#0f172a]">
      {children}
    </h2>
  );
}

function H3({ children }: { children: React.ReactNode }) {
  return <h3 className="mt-8 mb-3 text-[1.125rem] font-bold text-[#0f172a]">{children}</h3>;
}

function P({ children }: { children: React.ReactNode }) {
  return <p className="mb-4 text-[0.9375rem] leading-relaxed text-[#475569]">{children}</p>;
}

function Callout({ title, children }: { title: string; children: React.ReactNode }) {
  return (
    <div className="mb-4 mt-4 rounded-xl border border-[#2563eb]/20 bg-[#eff6ff] p-4">
      <div className="text-sm font-bold text-[#2563eb]">{title}</div>
      <div className="mt-1 text-sm leading-relaxed text-[#475569]">{children}</div>
    </div>
  );
}

/* ─── 部署指南 ─── */
export default function DeployGuide() {
  return (
    <DocsLayout title="部署指南">
      <h1 className="text-[2rem] font-extrabold tracking-tight text-[#0f172a]">部署指南</h1>
      <p className="mt-2 text-[#64748b]">在自有服务器上部署 MawtEmail 的完整指南。</p>

      {/* 环境要求 */}
      <H2 id="requirements">环境要求</H2>
      <div className="mb-4 grid gap-3 sm:grid-cols-2">
        {[
          { name: "Docker 方式", items: ["Docker 20.10+", "Docker Compose v2", "公网 IP 与域名"] },
          { name: "本地开发", items: ["Go 1.26+", "Node.js 22+", "PostgreSQL 16"] },
        ].map((c) => (
          <div key={c.name} className="rounded-xl border border-[#e2e8f0] bg-[#f8fafc] p-4">
            <div className="mb-2 text-sm font-bold text-[#0f172a]">{c.name}</div>
            <ul className="space-y-1">
              {c.items.map((i) => (
                <li key={i} className="flex items-center gap-2 text-sm text-[#475569]">
                  <span className="text-[#22c55e]">✓</span> {i}
                </li>
              ))}
            </ul>
          </div>
        ))}
      </div>

      {/* Docker Compose */}
      <H2 id="docker">方式一：Docker Compose 部署（推荐生产）</H2>
      <P>
        推荐生产环境使用 Docker Compose 部署，包含 mawtemail 与 PostgreSQL 两个服务，一条命令完成部署。
      </P>

      <H3>第 1 步：创建 docker-compose.yml</H3>
      <Pre>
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
          {"      "}<span className="tok-op">-</span> <span className="tok-str">"25:25"</span>    <span className="tok-cm"># MX 收信</span>{"\n"}
          {"      "}<span className="tok-op">-</span> <span className="tok-str">"465:465"</span>  <span className="tok-cm"># SMTPS</span>{"\n"}
          {"      "}<span className="tok-op">-</span> <span className="tok-str">"587:587"</span>  <span className="tok-cm"># 客户端提交</span>{"\n"}
          {"      "}<span className="tok-op">-</span> <span className="tok-str">"993:993"</span>  <span className="tok-cm"># IMAPS</span>{"\n"}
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
          <span className="tok-op">:</span>{"\n"}
          {"      "}<span className="tok-op">-</span> <span className="tok-str">maildir:/data/maildir</span>{"\n"}
          {"      "}<span className="tok-op">-</span> <span className="tok-str">keys:/data/keys</span>{"\n"}
          {"    "}<span className="tok-kw">depends_on</span>
          <span className="tok-op">:</span> <span className="tok-op">[</span><span className="tok-str">db</span><span className="tok-op">]</span>{"\n"}
          {"  "}<span className="tok-kw">db</span>
          <span className="tok-op">:</span>{"\n"}
          {"    "}<span className="tok-kw">image</span>
          <span className="tok-op">:</span> <span className="tok-str">postgres:16</span>{"\n"}
          {"    "}<span className="tok-kw">volumes</span>
          <span className="tok-op">:</span> <span className="tok-op">[</span><span className="tok-str">pgdata:/var/lib/postgresql/data</span><span className="tok-op">]</span>{"\n"}
          <span className="tok-kw">volumes</span>
          <span className="tok-op">:</span> <span className="tok-op">{"{"}</span> <span className="tok-kw">maildir</span>
          <span className="tok-op">:</span> <span className="tok-op">{"{}"},</span> <span className="tok-kw">keys</span>
          <span className="tok-op">:</span> <span className="tok-op">{"{}"},</span> <span className="tok-kw">pgdata</span>
          <span className="tok-op">:</span> <span className="tok-op">{"{}"}</span> <span className="tok-op">{"}"}</span>
        </code>
      </Pre>

      <H3>第 2 步：启动服务</H3>
      <Pre>
        <code>
          <span className="tok-fn">docker compose up -d</span>{"\n"}
          <span className="tok-cm"># 查看日志</span>{"\n"}
          <span className="tok-fn">docker compose logs -f mawtemail</span>
        </code>
      </Pre>
      <P>
        启动后自动执行数据库迁移，监听 52100/52101/25/587 等端口。
      </P>

      <H3>第 3 步：创建域名与用户</H3>
      <Pre>
        <code>
          <span className="tok-fn">docker compose exec mawtemail mawtctl domain-add</span>{"\n"}
          {"  "}<span className="tok-op">--name</span> <span className="tok-str">example.com</span> <span className="tok-op">--primary</span>{"\n"}
          <span className="tok-fn">docker compose exec mawtemail mawtctl user-add</span>{"\n"}
          {"  "}<span className="tok-op">--domain</span> <span className="tok-str">example.com</span> <span className="tok-op">--local</span> <span className="tok-str">alice</span>{"\n"}
          {"  "}<span className="tok-op">--password</span> <span className="tok-str">'strong-password'</span> <span className="tok-op">--admin</span>
        </code>
      </Pre>
      <P>
        然后访问 <Code>https://mail.example.com</Code> 使用 Webmail 登录。
      </P>

      {/* 本地开发 */}
      <H2 id="local">方式二：本地开发</H2>
      <Pre>
        <code>
          <span className="tok-cm"># 1. 初始化数据库</span>{"\n"}
          <span className="tok-fn">createdb</span> mawtemail{"\n\n"}
          <span className="tok-cm"># 2. 配置</span>{"\n"}
          <span className="tok-fn">cp</span> config.example.yaml config.yaml{"\n"}
          <span className="tok-cm"># 编辑 config.yaml: database.dsn / auth.jwt_secret</span>{"\n\n"}
          <span className="tok-cm"># 3. 启动后端(自动执行迁移,监听 52100/25/587)</span>{"\n"}
          <span className="tok-fn">go run</span> ./cmd/mawtemail <span className="tok-op">-config</span> config.yaml{"\n\n"}
          <span className="tok-cm"># 4. 启动前端(可选,开发服务器代理到 52100)</span>{"\n"}
          <span className="tok-fn">cd</span> web <span className="tok-op">&&</span> <span className="tok-fn">npm install</span> <span className="tok-op">&&</span> <span className="tok-fn">npm run dev</span>
        </code>
      </Pre>

      {/* DNS 配置 */}
      <H2 id="dns">DNS 配置</H2>
      <P>部署完成后需要配置 DNS 记录，邮件系统才能正常收发与通过安全验证。</P>
      <div className="overflow-x-auto">
        <table className="w-full text-left text-sm">
          <thead>
            <tr className="border-b border-[#e2e8f0] text-[#94a3b8]">
              <th className="py-2 pr-4 font-semibold">记录类型</th>
              <th className="py-2 pr-4 font-semibold">主机名</th>
              <th className="py-2 pr-4 font-semibold">值</th>
              <th className="py-2 font-semibold">说明</th>
            </tr>
          </thead>
          <tbody>
            {[
              ["MX", "example.com", "mail.example.com (优先级 10)", "邮件收信路由"],
              ["A", "mail", "服务器公网 IP", "邮件服务器地址"],
              ["TXT", "example.com", "v=spf1 mx -all", "SPF 发信校验"],
              ["TXT", "mawtemail._domainkey", "v=DKIM1; k=rsa; p=<公钥>", "DKIM 签名验证"],
              ["TXT", "_dmarc", "v=DMARC1; p=reject", "DMARC 策略处置"],
              ["CNAME", "autodiscover", "mail.example.com", "客户端自动发现(可选)"],
            ].map((r) => (
              <tr key={r[0] + r[1]} className="border-b border-[#f1f5f9]">
                <td className="py-2.5 pr-4 font-mono font-bold text-[#2563eb]">{r[0]}</td>
                <td className="py-2.5 pr-4 font-mono text-[#0f172a]">{r[1]}</td>
                <td className="py-2.5 pr-4 font-mono text-[#475569]">{r[2]}</td>
                <td className="py-2.5 text-[#64748b]">{r[3]}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>

      <Callout title="DNS 生效提示">
        配置后一般需要 5 分钟 ~ 2 小时生效。可使用 <Code>dig</Code> 或在线工具验证 MX / SPF / DKIM / DMARC 记录。
      </Callout>

      {/* TLS 证书 */}
      <H2 id="tls">TLS 证书</H2>
      <P>支持自签证书与 Let's Encrypt 证书，配置证书后启用 STARTTLS / SMTPS / IMAPS 隐式 TLS。</P>
      <Pre>
        <code>
          <span className="tok-cm"># 生成自签证书(开发环境)</span>{"\n"}
          <span className="tok-fn">go run</span> ./cmd/mawtctl tls-gen <span className="tok-op">--hosts</span> mail.example.com,localhost <span className="tok-op">--out</span> keys{"\n\n"}
          <span className="tok-cm"># 生产环境:ACME 自动申请与续期</span>{"\n"}
          <span className="tok-cm"># 在 config.yaml 配置 acme.email 后自动启用</span>
        </code>
      </Pre>

      {/* 备份 */}
      <H2 id="backup">备份与恢复</H2>
      <Pre>
        <code>
          <span className="tok-cm"># 一键完整备份(pg_dump + maildir)</span>{"\n"}
          <span className="tok-fn">docker compose exec mawtemail mawtctl backup</span> <span className="tok-op">--out</span> backups
        </code>
      </Pre>
      <P>备份包含 PostgreSQL 数据与 Maildir 邮件文件，恢复时挂载备份目录并执行迁移即可。</P>

      <div className="mt-12 rounded-xl border border-[#e2e8f0] bg-[#f8fafc] p-4 text-sm text-[#475569]">
        <span className="font-bold text-[#0f172a]">下一步：</span>
        查看 <a href="/docs/architecture" className="text-[#2563eb] hover:underline">架构文档</a> 了解系统设计，或
        <a href="/docs/develop" className="text-[#2563eb] hover:underline"> 开发指南</a> 对接 REST API。
      </div>
    </DocsLayout>
  );
}
