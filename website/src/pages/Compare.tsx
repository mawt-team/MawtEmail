import { Check, X, Minus, ArrowRight } from "lucide-react";
import DocsLayout from "../components/DocsLayout";

/* ─── 对比数据（基于公开事实与项目真实能力） ─── */

type RowValue = "yes" | "no" | "partial" | string;

interface CompareRow {
  dim: string;
  desc?: string;
  values: RowValue[]; // [MawtEmail, Mailcow, Maddy, Mail-in-a-Box]
}

const ROWS: CompareRow[] = [
  {
    dim: "部署形态",
    values: ["Go 单二进制，1 个容器", "12+ 容器全家桶", "Go 单二进制", "Python 脚本全家桶"],
  },
  {
    dim: "Webmail 界面",
    desc: "现代 React 界面，暗色/亮色主题",
    values: ["内置 React 19", "SOGo（传统）", "无", "Roundcube"],
  },
  {
    dim: "管理端控制台",
    desc: "域/用户/队列/DMARC/RBAC 独立控制台",
    values: ["内置，独立端口", "内置", "无", "无"],
  },
  {
    dim: "中文界面与文档",
    values: ["✓ 完整 i18n + 中文文档", "✗", "✗", "✗"],
  },
  {
    dim: "定时发送 / 撤回",
    values: ["✓ 内置（outbox 队列）", "✗", "✗", "✗"],
  },
  {
    dim: "REST API",
    desc: "JWT 双令牌，对接任意客户端",
    values: ["18+ 端点全覆盖", "部分（SOGo/API 受限）", "✗", "✗"],
  },
  {
    dim: "日历 / 通讯录 / 待办",
    values: ["✓ 内置全套", "SOGo 群件", "✗", "✗"],
  },
  {
    dim: "安全协议",
    desc: "DKIM / SPF / DMARC / TLS",
    values: ["✓ 全链路 + TOTP + 审计", "✓ 全链路", "✓ 基础", "✓ 全链路"],
  },
  {
    dim: "反垃圾能力",
    values: ["灰名单 + DNSBL", "Rspamd（强）", "基础", "SpamAssassin"],
  },
  {
    dim: "资源占用",
    values: ["低（~200MB）", "高（2GB+）", "极低", "中"],
  },
  {
    dim: "1Panel 应用商店",
    values: ["✓ 已上架", "✗", "✗", "✗"],
  },
  {
    dim: "维护状态",
    values: ["活跃迭代", "活跃", "活跃", "低活跃"],
  },
];

function ValueCell({ value }: { value: RowValue }) {
  if (value === "yes") return <Check className="mx-auto h-4 w-4 text-[#22c55e]" />;
  if (value === "no") return <X className="mx-auto h-4 w-4 text-[#e11d48]" />;
  if (value === "partial") return <Minus className="mx-auto h-4 w-4 text-[#d97706]" />;
  return <span className="text-[0.75rem] leading-snug text-[#475569]">{value}</span>;
}

/* ─── 功能对比：对标网易邮箱大师会员权益 ─── */
interface VipRow {
  dim: string;
  free: string;
  vip: string;
  mawt: string;
}

const VIP_ROWS: VipRow[] = [
  { dim: "邮箱容量", free: "5GB", vip: "50GB ~ 不限", mawt: "配额自配，0 = 不限" },
  { dim: "邮件数量上限", free: "4.8 万封", vip: "50 万封以上", mawt: "无限制" },
  { dim: "单封大附件", free: "3GB", vip: "6GB ~ 10GB", mawt: "云附件，上限可配置" },
  { dim: "群发人数上限", free: "50 人", vip: "200 ~ 400 人", mawt: "默认 400，可配置 0 = 不限" },
  { dim: "关联外部邮箱数", free: "受限", vip: "更多", mawt: "可配置，0 = 不限" },
  { dim: "并发设备数", free: "受限", vip: "更多", mawt: "可配置，0 = 不限" },
  { dim: "定时发送 / 撤回", free: "✗", vip: "✓", mawt: "✓ 内置（outbox 队列）" },
  { dim: "邮件误删恢复", free: "✗", vip: "✓", mawt: "✓ 保留期可配置" },
  { dim: "自定义皮肤", free: "✗", vip: "✓", mawt: "✓ 主色 + 背景自定义" },
  { dim: "靓号别名申请", free: "✗", vip: "✓", mawt: "✓ 申请 + 管理端审批" },
  { dim: "安全管家", free: "✗", vip: "✓", mawt: "✓ 全套免费（地理围栏/MFA 策略/邮件加锁/安全浏览）" },
  { dim: "自动回复 / 自动转发", free: "✗", vip: "✓", mawt: "✓ 内置" },
  { dim: "日历 / 通讯录 / 云附件 / 待办 / 笔记", free: "部分", vip: "✓", mawt: "✓ 全套内置" },
  { dim: "免广告", free: "✗", vip: "✓", mawt: "✓ 无广告（天然满足）" },
  { dim: "下载加速", free: "✗", vip: "✓", mawt: "✓ Range 加速（天然满足）" },
  { dim: "AI 助理", free: "✗", vip: "✓", mawt: "✗ 自托管范围外（需外部大模型）" },
  { dim: "短信通知", free: "✗", vip: "✓", mawt: "✗ 自托管范围外（需第三方短信通道）" },
];

function VipValue({ text, highlight }: { text: string; highlight?: boolean }) {
  if (text === "✓" || text.startsWith("✓")) {
    return <span className="font-semibold text-[#22c55e]">{text}</span>;
  }
  if (text === "✗") {
    return <span className="text-[#e11d48]">{text}</span>;
  }
  if (text.startsWith("✗ ")) {
    return <span className="text-[#94a3b8]">{text}</span>;
  }
  return <span className={`text-[0.8125rem] leading-snug ${highlight ? "font-medium text-[#0f172a]" : "text-[#475569]"}`}>{text}</span>;
}

/* ─── SaaS 对比（为什么自托管） ─── */
const SAAS_ROWS = [
  { dim: "长期成本", mawt: "一次性服务器成本（约 ¥50–200/月）", saas: "按用户年费，10 人约 ¥6,000–12,000/年" },
  { dim: "数据主权", mawt: "邮件数据完全在自有服务器", saas: "数据存储于第三方数据中心" },
  { dim: "合规审计", mawt: "内网部署，满足等保/行业合规", saas: "受限于服务商合规承诺" },
  { dim: "容量与限制", mawt: "配额完全由自己配置，0 = 不限", saas: "容量/附件/群发受套餐限制" },
  { dim: "定制能力", mawt: "开源可改，REST API 全开放", saas: "功能锁定，API 受限" },
];

export default function Compare() {
  return (
    <DocsLayout title="产品对比">
      <h1 className="text-[2rem] font-extrabold tracking-tight text-[#0f172a]">产品对比</h1>
      <p className="mt-2 text-[#64748b]">
        MawtEmail 与主流自托管邮件方案的能力对比。数据基于各项目公开文档与真实能力。
      </p>

      {/* 功能对比：对标网易邮箱大师会员 */}
      <h2 className="mt-14 mb-2 text-[1.5rem] font-extrabold tracking-tight text-[#0f172a]">
        功能对比：网易邮箱大师会员权益免费化
      </h2>
      <p className="mb-6 text-[0.9375rem] text-[#64748b]">
        MawtEmail 按网易邮箱大师顶级会员功能开发，除 AI 与短信外全部免费提供。
      </p>
      <div className="overflow-x-auto rounded-xl border border-[#e2e8f0]">
        <table className="w-full min-w-[720px] text-left text-sm">
          <thead>
            <tr className="border-b border-[#e2e8f0] bg-[#f8fafc]">
              <th className="py-3 px-4 text-[0.8125rem] font-bold text-[#0f172a]">功能</th>
              <th className="px-4 py-3 text-center text-[0.8125rem] font-bold text-[#94a3b8]">网易免费版</th>
              <th className="px-4 py-3 text-center text-[0.8125rem] font-bold text-[#d97706]">网易会员</th>
              <th className="w-44 px-4 py-3 text-center">
                <div className="inline-block rounded-lg bg-[#2563eb] px-3 py-1.5 text-[0.8125rem] font-bold text-white">
                  MawtEmail
                </div>
              </th>
            </tr>
          </thead>
          <tbody>
            {VIP_ROWS.map((row, i) => (
              <tr key={row.dim} className={`border-b border-[#f1f5f9] ${i % 2 === 1 ? "bg-[#fafbfc]" : ""}`}>
                <td className="py-2.5 px-4 font-semibold text-[#0f172a]">{row.dim}</td>
                <td className="px-4 py-2.5 text-center"><VipValue text={row.free} /></td>
                <td className="px-4 py-2.5 text-center"><VipValue text={row.vip} /></td>
                <td className="bg-[#eff6ff]/60 px-4 py-2.5 text-center"><VipValue text={row.mawt} highlight /></td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
      <div className="mt-4 rounded-xl border border-[#e2e8f0] bg-[#f8fafc] p-4 text-[0.8125rem] leading-relaxed text-[#64748b]">
        <span className="font-bold text-[#0f172a]">说明：</span>
        AI 助理与短信通知依赖外部大模型与第三方短信通道，超出自托管范围，属有意取舍；
        其余会员功能（容量、恢复、皮肤、安全管家等）在 MawtEmail 中<span className="font-semibold text-[#2563eb]">全部免费开放</span>，
        能力上限由服务端配置控制。
      </div>

      {/* 自托管竞品对比 */}
      <div className="mt-8 overflow-x-auto rounded-xl border border-[#e2e8f0]">
        <table className="w-full min-w-[720px] text-left text-sm">
          <thead>
            <tr className="border-b border-[#e2e8f0] bg-[#f8fafc]">
              <th className="py-3 px-4 text-[0.8125rem] font-bold text-[#0f172a]">能力</th>
              <th className="w-40 px-4 py-3 text-center">
                <div className="inline-block rounded-lg bg-[#2563eb] px-3 py-1.5 text-[0.8125rem] font-bold text-white">
                  MawtEmail
                </div>
              </th>
              <th className="px-4 py-3 text-center text-[0.8125rem] font-bold text-[#475569]">Mailcow</th>
              <th className="px-4 py-3 text-center text-[0.8125rem] font-bold text-[#475569]">Maddy</th>
              <th className="px-4 py-3 text-center text-[0.8125rem] font-bold text-[#475569]">Mail-in-a-Box</th>
            </tr>
          </thead>
          <tbody>
            {ROWS.map((row, i) => (
              <tr key={row.dim} className={`border-b border-[#f1f5f9] ${i % 2 === 1 ? "bg-[#fafbfc]" : ""}`}>
                <td className="py-2.5 px-4">
                  <div className="font-semibold text-[#0f172a]">{row.dim}</div>
                  {row.desc && <div className="text-[0.6875rem] text-[#94a3b8]">{row.desc}</div>}
                </td>
                <td className="px-4 py-2.5 text-center bg-[#eff6ff]/60">
                  <ValueCell value={row.values[0]} />
                </td>
                <td className="px-4 py-2.5 text-center"><ValueCell value={row.values[1]} /></td>
                <td className="px-4 py-2.5 text-center"><ValueCell value={row.values[2]} /></td>
                <td className="px-4 py-2.5 text-center"><ValueCell value={row.values[3]} /></td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>

      {/* 说明 */}
      <div className="mt-4 rounded-xl border border-[#e2e8f0] bg-[#f8fafc] p-4 text-[0.8125rem] leading-relaxed text-[#64748b]">
        <span className="font-bold text-[#0f172a]">客观说明：</span>
        Mailcow 的反垃圾引擎（Rspamd）与社区规模是其优势；Maddy 以极简部署见长。
        MawtEmail 的核心差异在于：<span className="font-semibold text-[#2563eb]">单二进制全栈单体 + 现代 Webmail 与独立管理端 + 中文生态 + 高频功能密度</span>。
        对中文用户与自托管场景，这是唯一同时满足以上四点的方案。
      </div>

      {/* SaaS 对比 */}
      <h2 className="mt-14 mb-4 text-[1.5rem] font-extrabold tracking-tight text-[#0f172a]">
        为什么自托管？—— 与商业企业邮箱对比
      </h2>
      <div className="overflow-x-auto rounded-xl border border-[#e2e8f0]">
        <table className="w-full min-w-[640px] text-left text-sm">
          <thead>
            <tr className="border-b border-[#e2e8f0] bg-[#f8fafc]">
              <th className="py-3 px-4 text-[0.8125rem] font-bold text-[#0f172a]">维度</th>
              <th className="w-1/2 px-4 py-3 text-[0.8125rem] font-bold text-[#2563eb]">
                MawtEmail（自托管）
              </th>
              <th className="w-1/2 px-4 py-3 text-[0.8125rem] font-bold text-[#475569]">
                商业企业邮箱（腾讯/阿里/365）
              </th>
            </tr>
          </thead>
          <tbody>
            {SAAS_ROWS.map((row, i) => (
              <tr key={row.dim} className={`border-b border-[#f1f5f9] ${i % 2 === 1 ? "bg-[#fafbfc]" : ""}`}>
                <td className="py-3 px-4 font-semibold text-[#0f172a] whitespace-nowrap">{row.dim}</td>
                <td className="px-4 py-3 text-[0.8125rem] text-[#475569]">{row.mawt}</td>
                <td className="px-4 py-3 text-[0.8125rem] text-[#475569]">{row.saas}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>

      {/* CTA */}
      <div className="mt-10 flex flex-wrap items-center justify-between gap-4 rounded-2xl bg-[#0f172a] px-6 py-5">
        <div>
          <div className="text-[1.0625rem] font-bold text-white">评估其他方案后，亲自体验一下</div>
          <div className="mt-0.5 text-[0.8125rem] text-[#94a3b8]">Docker 一条命令即可在你的服务器上运行完整邮件系统。</div>
        </div>
        <a href="/#quick-start" className="inline-flex items-center gap-2 rounded-lg bg-white px-5 py-2.5 text-sm font-bold text-[#0f172a] transition-all hover:bg-white/90 hover:shadow-md">
          免费安装
          <ArrowRight className="h-4 w-4" />
        </a>
      </div>
    </DocsLayout>
  );
}
