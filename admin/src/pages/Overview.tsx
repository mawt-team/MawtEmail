import { useEffect, useState } from "react";
import { Link } from "react-router-dom";
import { Globe, Users, Send, FileBarChart, ArrowRight } from "lucide-react";
import { api } from "@/api/client";
import { Card, PageHeader, Table, Td, Tr } from "@/components/ui";
import { useAuthStore } from "@/store/auth";
import { useI18n } from "@/i18n";

interface Domain { id: number; name: string }
interface DMARCReport { records: number; pass_count: number }
interface QuotaBucket { label: string; count: number }
interface StorageSummary {
  domain_count: number;
  user_count: number;
  total_used: number;
  total_quota: number;
  archive_count: number;
  unlimited_count: number;
  near_full_count: number;
  over_quota_count: number;
  quota_buckets: QuotaBucket[];
}

function fmtBytes(n: number) {
  if (n < 1024 * 1024) return `${(n / 1024).toFixed(0)} KB`;
  if (n < 1024 * 1024 * 1024) return `${(n / 1024 / 1024).toFixed(1)} MB`;
  return `${(n / 1024 / 1024 / 1024).toFixed(2)} GB`;
}

// 概览:DBX 式大数字统计卡 + 存储用量表格 + 配额统计 + 常用操作(卡片按 RBAC 权限裁剪)
export default function Overview() {
  const { t } = useI18n();
  const user = useAuthStore((s) => s.user);
  const permissions = useAuthStore((s) => s.permissions);
  const can = (codes: string[]) => user?.is_admin || codes.some((c) => permissions.includes(c));
  const [domains, setDomains] = useState<Domain[]>([]);
  const [userCount, setUserCount] = useState(0);
  const [outbox, setOutbox] = useState<Record<string, number>>({});
  const [dmarc, setDmarc] = useState<DMARCReport[]>([]);
  const [storage, setStorage] = useState<StorageSummary | null>(null);

  useEffect(() => {
    (async () => {
      try {
        const [ds, stats] = await Promise.all([
          api.get<Domain[]>("/admin/domains"),
          api.get<Record<string, number>>("/admin/outbox/stats"),
        ]);
        setDomains(ds);
        setOutbox(stats);
        // DMARC 报告:后端单页上限 100,循环拉全量保证通过率统计完整;
        // 最多 20 页(2000 条)防止后端分页异常时无限循环雪崩
        const allReps: DMARCReport[] = [];
        for (let p = 1; p <= 20; p++) {
          const page = await api.get<{ items: DMARCReport[]; total: number }>(`/admin/dmarc-reports?page=${p}&size=100`);
          allReps.push(...(page.items ?? []));
          if (allReps.length >= (page.total ?? 0) || (page.items ?? []).length === 0) break;
        }
        setDmarc(allReps);
        // 用户数:后端分页接口返回 {items,total},用 total 累加(每域一次 size=1 的计数请求)
        const perDomain = await Promise.all(
          ds.map((d) => api.get<{ items: unknown[]; total: number }>(`/admin/domains/${d.id}/users?page=1&size=1`).catch(() => ({ items: [], total: 0 })))
        );
        setUserCount(perDomain.reduce((n, r) => n + (r?.total ?? 0), 0));
      } catch {
        /* 概览加载失败不阻塞 */
      }
      try {
        setStorage(await api.get<StorageSummary>("/admin/storage/summary"));
      } catch {
        /* 存储汇总权限不足时静默 */
      }
    })();
  }, []);

  const records = dmarc.reduce((n, r) => n + r.records, 0);
  const pass = dmarc.reduce((n, r) => n + r.pass_count, 0);
  const passRate = records > 0 ? `${Math.round((pass / records) * 100)}%` : "-";

  const stats = [
    { label: t("overview.domains"), value: String(domains.length), icon: Globe, to: "/domains", show: can(["domains.read", "users.read"]) },
    { label: t("overview.users"), value: String(userCount), icon: Users, to: "/domains", show: can(["users.read"]) },
    { label: t("overview.pending"), value: String(outbox.pending ?? 0), icon: Send, to: "/outbox", show: can(["outbox.read"]) },
    { label: t("overview.failed"), value: String(outbox.failed ?? 0), icon: Send, to: "/outbox", show: can(["outbox.read"]) },
    { label: t("overview.dmarc_pass"), value: passRate, icon: FileBarChart, to: "/dmarc", show: can(["dmarc.read"]) },
  ].filter((s) => s.show);

  // 配额档位标签(与后端 quota_buckets.label 稳定键一一对应)
  const bucketLabel: Record<string, string> = {
    unlimited: t("overview.bucket_unlimited"),
    le1: t("overview.bucket_le1"),
    "1to5": t("overview.bucket_1to5"),
    "5to20": t("overview.bucket_5to20"),
    "20to50": t("overview.bucket_20to50"),
    gt50: t("overview.bucket_gt50"),
  };
  const quotaTiers = (storage?.quota_buckets ?? []).filter((b) => b.count > 0);

  return (
    <div className="space-y-6">
      <PageHeader title={t("overview.title")} />
      <div className="grid grid-cols-2 gap-4 md:grid-cols-5">
        {stats.map((s) => (
          <Link key={s.label} to={s.to}>
            <Card className="transition-colors hover:bg-ink-850">
              <div className="flex items-center gap-2 text-xs text-ink-400">
                <s.icon className="size-3.5" /> {s.label}
              </div>
              <div className="mt-2 text-3xl font-semibold text-ink-100">{s.value}</div>
            </Card>
          </Link>
        ))}
      </div>

      {/* 存储用量(users.read) */}
      {storage && (
        <Card>
          <div className="mb-3 text-sm font-semibold text-ink-100">{t("users.storage")}</div>
          <Table head={[t("settings.item"), t("settings.value")]}>
            <Tr>
              <Td className="w-1/2 text-ink-400">{t("storage.total_used")}</Td>
              <Td>{fmtBytes(storage.total_used)}</Td>
            </Tr>
            <Tr>
              <Td className="text-ink-400">{t("storage.total_quota")}</Td>
              <Td>{fmtBytes(storage.total_quota)}</Td>
            </Tr>
            <Tr>
              <Td className="text-ink-400">{t("storage.user_count")}</Td>
              <Td>{storage.user_count}</Td>
            </Tr>
            <Tr>
              <Td className="text-ink-400">{t("storage.archive")}</Td>
              <Td>{storage.archive_count}</Td>
            </Tr>
          </Table>
        </Card>
      )}

      {/* 配额统计:账户配额状态 + 档位分布(users.read) */}
      {storage && (
        <Card>
          <div className="mb-3 text-sm font-semibold text-ink-100">{t("overview.quota_title")}</div>
          <div className="grid gap-4 md:grid-cols-2">
            <div className="space-y-2">
              <div className="flex items-center justify-between rounded-lg border border-ink-700 bg-ink-950 px-3 py-2 text-xs">
                <span className="text-ink-400">{t("overview.quota_unlimited")}</span>
                <span className="font-semibold text-ink-100">{storage.unlimited_count}</span>
              </div>
              <div className="flex items-center justify-between rounded-lg border border-ink-700 bg-ink-950 px-3 py-2 text-xs">
                <span className="text-ink-400">{t("overview.quota_near_full")}</span>
                <span className="font-semibold text-ink-100">{storage.near_full_count}</span>
              </div>
              <div className="flex items-center justify-between rounded-lg border border-ink-700 bg-ink-950 px-3 py-2 text-xs">
                <span className="text-ink-400">{t("overview.quota_over")}</span>
                <span className="font-semibold text-danger">{storage.over_quota_count}</span>
              </div>
            </div>
            <div>
              <div className="mb-1.5 text-xs text-ink-400">{t("overview.quota_tiers")}</div>
              <div className="space-y-1">
                {quotaTiers.map((b) => (
                  <div key={b.label} className="flex items-center gap-2 text-xs">
                    <span className="w-14 shrink-0 text-ink-300">{bucketLabel[b.label] ?? b.label}</span>
                    <span className="h-1.5 w-24 overflow-hidden rounded bg-ink-800">
                      <span
                        className="block h-full rounded bg-accent-500"
                        style={{ width: `${Math.min(100, (b.count / Math.max(1, storage.user_count)) * 100)}%` }}
                      />
                    </span>
                    <span className="w-8 text-right text-ink-500">{b.count}</span>
                  </div>
                ))}
                {quotaTiers.length === 0 && <div className="text-xs text-ink-500">{t("common.empty")}</div>}
              </div>
            </div>
          </div>
        </Card>
      )}

      <Card>
        <div className="text-sm font-semibold text-ink-100">{t("overview.quick")}</div>
        <div className="mt-3 space-y-1">
          {[
            { to: "/domains", label: t("nav.domains"), show: can(["users.read"]) },
            { to: "/lists", label: t("nav.lists"), show: can(["lists.read"]) },
            { to: "/outbox", label: t("nav.outbox"), show: can(["outbox.read"]) },
            { to: "/dmarc", label: t("nav.dmarc"), show: can(["dmarc.read"]) },
            { to: "/roles", label: t("nav.roles"), show: can(["roles.read"]) },
          ].filter((q) => q.show).map((q) => (
            <Link
              key={q.to + q.label}
              to={q.to}
              className="flex items-center justify-between rounded-lg px-3 py-2 text-[13px] text-ink-300 hover:bg-ink-850 hover:text-ink-100"
            >
              {q.label}
              <ArrowRight className="size-3.5" />
            </Link>
          ))}
        </div>
      </Card>
    </div>
  );
}
