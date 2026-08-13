import { useEffect, useState, useCallback } from "react";
import { Plus, Trash2, X, RefreshCw, Sparkles } from "lucide-react";
import { Card, Input, Button, toast, Textarea, Modal, ConfirmModal, cn } from "@/components/ui";
import { api } from "@/api/client";
import type { AliasRequest } from "@/api/client";
import { useI18n } from "@/i18n";

// 靓号别名申请(对标网易 VIP 邮箱,本项目免费)
// 默认展示申请记录列表,点击「申请」弹出模态表单;待审批记录可撤销。
export default function AliasRequestsPage() {
  const { t } = useI18n();
  const [list, setList] = useState<AliasRequest[]>([]);
  const [open, setOpen] = useState(false);
  const [localPart, setLocalPart] = useState("");
  const [reason, setReason] = useState("");
  const [busy, setBusy] = useState(false);
  const [revokeId, setRevokeId] = useState<number | null>(null);
  const [loading, setLoading] = useState(false);

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const items = await api.get<AliasRequest[]>("/alias-requests");
      setList(items ?? []);
    } catch {
      /* 静默 */
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => { void load(); }, [load]);

  function resetForm() {
    setLocalPart("");
    setReason("");
  }

  function closeModal() {
    setOpen(false);
    resetForm();
  }

  async function submit() {
    const lp = localPart.trim().toLowerCase();
    if (lp.length < 3 || lp.length > 5) {
      toast(t("alias.length_error"));
      return;
    }
    setBusy(true);
    try {
      await api.post("/alias-requests", { local_part: lp, reason: reason.trim() });
      toast(t("alias.submitted"));
      closeModal();
      await load();
    } catch (e) {
      toast(e instanceof Error ? e.message : t("alias.submit_failed"));
    } finally {
      setBusy(false);
    }
  }

  async function revoke(id: number) {
    try {
      await api.del(`/alias-requests/${id}`);
      toast(t("alias.revoked"));
      setRevokeId(null);
      await load();
    } catch (e) {
      toast(e instanceof Error ? e.message : t("alias.revoke_failed"));
    }
  }

  const statusBadge = (status: string) => {
    const map: Record<string, { label: string; cls: string }> = {
      pending: { label: t("alias.status_pending"), cls: "bg-ink-700 text-ink-200" },
      approved: { label: t("alias.status_approved"), cls: "bg-accent-500 text-on-accent" },
      rejected: { label: t("alias.status_rejected"), cls: "bg-danger/10 text-danger" },
    };
    const s = map[status] ?? map.pending;
    return <span className={cn("rounded-full px-2 py-0.5 text-[10px] font-medium", s.cls)}>{s.label}</span>;
  };

  return (
    <>
      <Card>
        <div className="mb-3 flex items-center justify-between">
          <div>
            <div className="text-sm font-semibold text-ink-100">{t("alias.title")}</div>
            <div className="mt-0.5 text-[11px] text-ink-500">{t("alias.hint")}</div>
          </div>
          <div className="flex items-center gap-2">
            <Button
              variant="outline"
              size="sm"
              onClick={() => void load()}
              disabled={loading}
              title={t("common.refresh")}
            >
              <RefreshCw className={cn("size-3.5", loading && "animate-spin")} />
            </Button>
            <Button size="sm" onClick={() => setOpen(true)}>
              <Plus className="size-3.5" /> {t("alias.apply")}
            </Button>
          </div>
        </div>

        {/* 什么是靓号别名:一句概念说明,帮助首次使用用户理解用途 */}
        <div className="mb-3 flex items-start gap-2 rounded-lg border border-ink-700 bg-ink-850 px-3 py-2 text-xs text-ink-400">
          <Sparkles className="mt-0.5 size-3.5 shrink-0 text-accent-400" />
          <span>{t("alias.intro")}</span>
        </div>

        {list.length === 0 ? (
          <div className="py-8 text-center text-sm text-ink-400">{t("alias.empty")}</div>
        ) : (
          <div className="overflow-x-auto">
            <table className="w-full border-collapse text-left text-sm">
              <thead>
                <tr className="border-b border-ink-700 text-xs font-medium text-ink-400">
                  <th className="py-2 pr-3 font-normal">{t("alias.alias_label")}</th>
                  <th className="py-2 pr-3 font-normal">{t("alias.status")}</th>
                  <th className="py-2 pr-3 font-normal">{t("alias.created_at_label")}</th>
                  <th className="py-2 pr-3 font-normal">{t("alias.reviewed_at")}</th>
                  <th className="py-2 pr-3 font-normal">{t("alias.review_note_label")}</th>
                  <th className="py-2 text-right font-normal">{t("alias.actions")}</th>
                </tr>
              </thead>
              <tbody className="text-ink-100">
                {list.map((r) => (
                  <tr key={r.id} className="border-b border-ink-800 last:border-b-0">
                    <td className="py-3 pr-3 font-medium">{r.local_part}@{r.domain_name}</td>
                    <td className="py-3 pr-3">{statusBadge(r.status)}</td>
                    <td className="py-3 pr-3 text-ink-300">{r.created_at}</td>
                    <td className="py-3 pr-3 text-ink-300">{r.reviewed_at || "-"}</td>
                    <td className="py-3 pr-3 text-ink-300">
                      {r.status === "rejected" && r.review_note ? r.review_note : "-"}
                    </td>
                    <td className="py-3 text-right">
                      {r.status === "pending" && (
                        <button
                          className="rounded-lg p-1.5 text-ink-400 hover:bg-ink-850 hover:text-danger cursor-pointer"
                          title={t("alias.revoke")}
                          onClick={() => setRevokeId(r.id)}
                        >
                          <Trash2 className="size-3.5" />
                        </button>
                      )}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </Card>

      <Modal
        open={open}
        onClose={closeModal}
        title={t("alias.modal_title")}
        footer={
          <div className="flex justify-end gap-2">
            <Button variant="outline" size="sm" onClick={closeModal} disabled={busy}>
              <X className="size-3.5" /> {t("common.cancel")}
            </Button>
            <Button size="sm" disabled={busy} onClick={() => void submit()}>
              {t("alias.submit")}
            </Button>
          </div>
        }
      >
        <div className="space-y-3">
          <div>
            <label className="mb-1 block text-[12px] text-ink-300">{t("alias.alias_label")}</label>
            <Input
              value={localPart}
              onChange={(e) => setLocalPart(e.target.value)}
              placeholder="abc"
              maxLength={5}
            />
            <div className="mt-1 text-[11px] text-ink-500">{t("alias.local_part_hint")}</div>
          </div>
          <div>
            <label className="mb-1 block text-[12px] text-ink-300">{t("alias.reason_label")}</label>
            <Textarea
              value={reason}
              onChange={(e) => setReason(e.target.value)}
              placeholder={t("alias.reason_placeholder")}
              rows={3}
              className="text-[13px]"
            />
          </div>
        </div>
      </Modal>

      {revokeId !== null && (
        <ConfirmModal
          title={t("alias.revoke")}
          message={t("alias.revoke_confirm")}
          confirmLabel={t("common.confirm")}
          cancelLabel={t("common.cancel")}
          onConfirm={() => void revoke(revokeId)}
          onClose={() => setRevokeId(null)}
        />
      )}
    </>
  );
}
