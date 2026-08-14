import { useEffect, useState } from "react";
import { RefreshCw } from "lucide-react";
import { api } from "@/api/client";
import { Button, Card, ConfirmModal, PageHeader, Pagination, Table, TableEmpty, Tr, Td, toast, cn } from "@/components/ui";
import { useAuthStore } from "@/store/auth";
import { useI18n } from "@/i18n";

interface OutboxItem {
  id: number;
  from_address: string;
  rcpt_address: string;
  subject: string;
  status: string;
  attempts: number;
  last_error?: string;
}

// 外发队列:状态过滤 + 撤回 pending 任务 + 失败任务批量操作
export default function Outbox() {
  const { t } = useI18n();
  const user = useAuthStore((s) => s.user);
  const permissions = useAuthStore((s) => s.permissions);
  const canWrite = user?.is_admin || permissions.includes("outbox.write");
  const [stats, setStats] = useState<Record<string, number>>({});
  const [items, setItems] = useState<OutboxItem[]>([]);
  const [filter, setFilter] = useState("");
  const [page, setPage] = useState(1);
  const [total, setTotal] = useState(0);
  const PAGE_SIZE = 20;
  // 二次确认:{类型, 任务 ID} 或 {类型: bulk_retry/bulk_cancel}
  const [confirm, setConfirm] = useState<{ kind: "withdraw" | "retry" | "bulk_retry" | "bulk_cancel"; id?: number } | null>(null);

  async function load() {
    try {
      const [s, r] = await Promise.all([
        api.get<Record<string, number>>("/admin/outbox/stats"),
        api.get<{ items: OutboxItem[]; total: number }>(`/admin/outbox?status=${filter}&page=${page}&size=${PAGE_SIZE}`),
      ]);
      setStats(s);
      setItems(r.items);
      setTotal(r.total);
    } catch (e) {
      toast(e instanceof Error ? e.message : "error");
    }
  }
  useEffect(() => { load(); /* eslint-disable-next-line */ }, [page, filter]);

  return (
    <div className="space-y-5">
      <PageHeader
        title={t("outbox.title")}
        actions={
          <Button variant="ghost" size="sm" onClick={load}><RefreshCw className="size-3.5" /> {t("common.refresh")}</Button>
        }
      />
      <Card>
      <div className="mb-3 flex flex-wrap gap-2">
        {["pending", "delivered", "failed", "cancelled"].map((st) => (
          <button
            key={st}
            onClick={() => { const next = filter === st ? "" : st; setFilter(next); setPage(1); }}
            className={cn(
              "rounded-lg border px-3 py-1 text-xs cursor-pointer transition-colors",
              filter === st
                ? "border-accent-500 bg-accent-500 text-on-accent"
                : "border-ink-700 text-ink-300 hover:bg-ink-850"
            )}
          >
            {st}: {stats[st] ?? 0}
          </button>
        ))}
        {canWrite && (stats.failed ?? 0) > 0 && (
          <span className="ml-auto flex gap-2">
            <button
              className="rounded-lg border border-ink-700 px-3 py-1 text-xs text-ink-300 hover:bg-ink-850 hover:text-ink-100 cursor-pointer"
              onClick={() => setConfirm({ kind: "bulk_retry" })}
            >
              {t("outbox.bulk_retry")}
            </button>
            <button
              className="rounded-lg border border-ink-700 px-3 py-1 text-xs text-ink-500 hover:bg-ink-850 hover:text-danger cursor-pointer"
              onClick={() => setConfirm({ kind: "bulk_cancel" })}
            >
              {t("outbox.bulk_cancel")}
            </button>
          </span>
        )}
      </div>
      <Table head={[t("outbox.subject"), t("outbox.rcpt"), t("outbox.status"), t("outbox.error"), ""]}>
        {items.map((it) => (
          <Tr key={it.id}>
            <Td className="max-w-48 truncate">{it.subject || t("outbox.none")}</Td>
            <Td className="max-w-40 truncate">{it.rcpt_address}</Td>
            <Td>
              <span className={cn(
                it.status === "delivered" ? "text-ink-300" :
                it.status === "failed" ? "text-danger" :
                it.status === "cancelled" ? "text-ink-500" : "text-ink-100 font-medium"
              )}>
                {it.status}
              </span>
              {it.attempts > 0 && ` (${it.attempts})`}
            </Td>
            <Td className="max-w-48 truncate text-ink-500" >{it.last_error || ""}</Td>
            <Td className="text-right">
              {canWrite && it.status === "pending" && (
                <button
                  className="text-xs text-ink-400 hover:text-danger cursor-pointer"
                  onClick={() => setConfirm({ kind: "withdraw", id: it.id })}
                >
                  {t("outbox.withdraw")}
                </button>
              )}
              {canWrite && it.status === "failed" && (
                <button
                  className="text-xs text-ink-400 hover:text-accent-400 cursor-pointer"
                  onClick={() => setConfirm({ kind: "retry", id: it.id })}
                >
                  {t("outbox.retry")}
                </button>
              )}
            </Td>
          </Tr>
        ))}
      </Table>
      {items.length === 0 && <TableEmpty colSpan={5} title={t("common.empty")} />}
      <Pagination page={page} total={total} pageSize={PAGE_SIZE} onChange={setPage} />

      {confirm && (
        <ConfirmModal
          title={confirm.kind === "withdraw" ? t("outbox.withdraw") : confirm.kind === "retry" ? t("outbox.retry") : t("outbox.bulk")}
          message={
            confirm.kind === "withdraw" ? t("outbox.withdraw_confirm") :
            confirm.kind === "retry" ? t("outbox.retry_confirm") :
            confirm.kind === "bulk_retry" ? t("outbox.bulk_confirm") :
            t("outbox.bulk_cancel_confirm")
          }
          confirmLabel={t("common.confirm")}
          cancelLabel={t("common.cancel")}
          onConfirm={() => {
            const { kind, id } = confirm;
            setConfirm(null);
            const req =
              kind === "withdraw" ? api.del(`/admin/outbox/${id}`) :
              kind === "retry" ? api.post(`/admin/outbox/${id}/retry`) :
              kind === "bulk_retry" ? api.post("/admin/outbox/bulk", { action: "retry" }) :
              api.post("/admin/outbox/bulk", { action: "cancel" });
            req.then(() => { if (kind.startsWith("bulk")) toast(t("outbox.bulk_done")); load(); }).catch((e) => toast(e instanceof Error ? e.message : "error"));
          }}
          onClose={() => setConfirm(null)}
        />
      )}
    </Card>
    </div>
  );
}
