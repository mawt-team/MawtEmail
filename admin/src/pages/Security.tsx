import { useEffect, useState } from "react";
import { ShieldAlert, RefreshCw, Lock, Unlock, History } from "lucide-react";
import { api } from "@/api/client";
import { Badge, Button, Card, PageHeader, Pagination, Table, TableEmpty, Tr, Td, toast, cn, ConfirmModal } from "@/components/ui";
import { useAuthStore } from "@/store/auth";
import { useI18n } from "@/i18n";

interface IPFailStat { ip: string; failures: number; accounts: number; last_at: string }
interface LockedIP { ip: string; until: string }
interface AuditItem { id: number; user_id: number; email: string; ip: string; location?: string; user_agent: string; success: boolean; failure_reason: string; created_at: string }
interface ReviewAudit { id: number; admin_email: string; target_email: string; mail_id: number; action: string; reason: string; created_at: string }

// 安全审计:失败登录 Top IP + 锁定 IP 管理 + 全局审计流水 + 邮件审查记录
// (audit.read / audit.unlock / review.read)
export default function Security() {
  const { t, lang } = useI18n();
  const locale = lang === "zh" ? "zh-CN" : "en-US";
  const user = useAuthStore((s) => s.user);
  const permissions = useAuthStore((s) => s.permissions);
  const can = (codes: string[]) => user?.is_admin || codes.some((c) => permissions.includes(c));
  const canUnlock = can(["audit.unlock"]);
  const canReview = can(["review.read"]);

  const [ips, setIps] = useState<IPFailStat[]>([]);
  const [locked, setLocked] = useState<LockedIP[]>([]);
  const [audit, setAudit] = useState<AuditItem[]>([]);
  const [auditPage, setAuditPage] = useState(1);
  const [auditTotal, setAuditTotal] = useState(0);
  const [review, setReview] = useState<ReviewAudit[]>([]);
  const [reviewPage, setReviewPage] = useState(1);
  const [reviewTotal, setReviewTotal] = useState(0);
  const AUDIT_PAGE_SIZE = 20;
  const REVIEW_PAGE_SIZE = 20;

  async function load() {
    try {
      const [stats, a] = await Promise.all([
        api.get<{ ips: IPFailStat[]; locked: LockedIP[] }>("/admin/audit/stats"),
        api.get<{ items: AuditItem[]; total: number }>(`/admin/audit?page=${auditPage}&size=${AUDIT_PAGE_SIZE}`),
      ]);
      setIps(stats.ips ?? []);
      setLocked(stats.locked ?? []);
      setAudit(a.items ?? []);
      setAuditTotal(a.total ?? 0);
    } catch (e) {
      toast(e instanceof Error ? e.message : "error");
    }
    if (canReview) {
      try {
        const r = await api.get<{ items: ReviewAudit[]; total: number }>(`/admin/review-audit?page=${reviewPage}&size=${REVIEW_PAGE_SIZE}`);
        setReview(r.items ?? []);
        setReviewTotal(r.total ?? 0);
      } catch { /* 审查记录加载失败不阻塞 */ }
    }
  }
  // 两处分页独立驱动各自的加载,互不干扰(避免翻一页重拉另一块数据)
  useEffect(() => { load(); /* eslint-disable-next-line */ }, []);
  useEffect(() => { load(); /* eslint-disable-next-line */ }, [auditPage]);
  useEffect(() => { if (canReview) load(); /* eslint-disable-next-line */ }, [reviewPage]);

  async function unlockIP(ip: string) {
    try {
      const r = await api.del(`/admin/audit/lock/${encodeURIComponent(ip)}`);
      toast(t("security.unlocked"));
      await load();
      return r;
    } catch (e) {
      toast(e instanceof Error ? e.message : "error");
    }
  }

  // 待解锁的 IP(二次确认)
  const [unlockTarget, setUnlockTarget] = useState<string | null>(null);

  return (
    <div className="space-y-6">
      <PageHeader
        title={t("security.title")}
        actions={
          <Button variant="ghost" size="sm" onClick={load}><RefreshCw className="size-3.5" /> {t("common.refresh")}</Button>
        }
      />
      <div className="grid gap-6 md:grid-cols-2">
        <Card>
          <div className="mb-3 flex items-center justify-between">
            <div className="flex items-center gap-2 text-sm font-semibold text-ink-100">
              <ShieldAlert className="size-4" /> {t("security.fail_ips")}
            </div>
            <Button variant="ghost" size="sm" onClick={load}><RefreshCw className="size-3.5" /> {t("common.refresh")}</Button>
          </div>
          <Table head={["IP", t("security.account"), t("outbox.status"), t("review.time")]}>
            {ips.map((s) => (
              <Tr key={s.ip}>
                <Td className="font-mono text-ink-100">{s.ip}</Td>
                <Td>{s.accounts}</Td>
                <Td className="text-danger">{s.failures}</Td>
                <Td className="text-ink-500">{new Date(s.last_at).toLocaleString(locale, { hour12: false })}</Td>
              </Tr>
            ))}
          </Table>
          {ips.length === 0 && <TableEmpty colSpan={4} title={t("common.empty")} />}
        </Card>

        <Card>
          <div className="mb-3 flex items-center gap-2 text-sm font-semibold text-ink-100">
            <Lock className="size-4" /> {t("security.locked")}
          </div>
          {locked.length === 0 ? (
            <p className="text-xs text-ink-500">{t("common.empty")}</p>
          ) : (
            <div className="space-y-1.5">
              {locked.map((l) => (
                <div key={l.ip} className="flex items-center gap-2 rounded-lg border border-ink-700 bg-ink-850 px-2.5 py-2 text-xs">
                  <span className="font-mono text-ink-100">{l.ip}</span>
                  <Badge className="bg-danger/15 text-danger">~{new Date(l.until).toLocaleTimeString(locale, { hour12: false })}</Badge>
                  {canUnlock && (
                    <button
                      className="ml-auto inline-flex items-center gap-1 text-ink-400 hover:text-ink-100 cursor-pointer"
                      onClick={() => setUnlockTarget(l.ip)}
                    >
                      <Unlock className="size-3.5" /> {t("security.unlock")}
                    </button>
                  )}
                </div>
              ))}
            </div>
          )}
        </Card>
      </div>

      <Card>
        <div className="mb-3 flex items-center gap-1.5 text-sm font-semibold text-ink-100">
          <History className="size-4" /> {t("security.audit_flow")}
        </div>
        <Table head={[t("review.time"), t("security.account"), "IP", t("outbox.status"), t("outbox.error")]}>
          {audit.map((a) => (
            <Tr key={a.id}>
              <Td className="text-ink-500">{new Date(a.created_at).toLocaleString(locale, { hour12: false })}</Td>
              <Td>{a.email || `#${a.user_id || 0}`}</Td>
              <Td className="font-mono">
                {a.location ? <span className="mr-1 text-ink-500">{a.location} ·</span> : null}
                {a.ip || "-"}
              </Td>
              <Td className={cn("font-medium", a.success ? "text-ink-300" : "text-danger")}>
                {a.success ? t("users.audit_ok") : t("users.audit_fail")}
              </Td>
              <Td className="max-w-48 truncate text-ink-500">{!a.success ? (a.failure_reason || "-") : ""}</Td>
            </Tr>
          ))}
        </Table>
        {audit.length === 0 && <TableEmpty colSpan={5} title={t("security.empty")} />}
        <Pagination page={auditPage} total={auditTotal} pageSize={AUDIT_PAGE_SIZE} onChange={setAuditPage} />
      </Card>

      {canReview && (
        <Card>
          <div className="mb-3 flex items-center gap-1.5 text-sm font-semibold text-ink-100">
            <ShieldAlert className="size-4" /> {t("security.review")}
          </div>
          <Table head={[t("review.time"), t("users.admin"), t("security.account"), t("review.subject"), t("outbox.status")]}>
            {review.map((r) => (
              <Tr key={r.id}>
                <Td className="text-ink-500">{new Date(r.created_at).toLocaleString(locale, { hour12: false })}</Td>
                <Td>{r.admin_email}</Td>
                <Td>{r.target_email}</Td>
                <Td className="text-ink-500">{r.mail_id > 0 ? `#${r.mail_id}` : "-"}{r.reason ? ` (${r.reason})` : ""}</Td>
                <Td>{r.action === "list" ? t("security.review_list") : t("security.review_read")}</Td>
              </Tr>
            ))}
          </Table>
          {review.length === 0 && <TableEmpty colSpan={5} title={t("security.review_empty")} />}
          <Pagination page={reviewPage} total={reviewTotal} pageSize={REVIEW_PAGE_SIZE} onChange={setReviewPage} />
        </Card>
      )}

      {/* 解锁 IP 二次确认 */}
      {unlockTarget && (
        <ConfirmModal
          title={t("security.unlock")}
          message={unlockTarget}
          confirmLabel={t("security.unlock")}
          cancelLabel={t("common.cancel")}
          onConfirm={() => void unlockIP(unlockTarget)}
          onClose={() => setUnlockTarget(null)}
        />
      )}
    </div>
  );
}
