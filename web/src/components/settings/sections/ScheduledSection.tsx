import { useEffect, useState } from "react";
import { RotateCcw } from "lucide-react";
import { api } from "@/api/client";
import { Button, Card, ConfirmModal, toast } from "@/components/ui";
import { useI18n } from "@/i18n";

// ---- 定时发送:待发队列与撤回 ----
export default function ScheduledPage() {
  const { t, lang } = useI18n();
  const locale = lang === "zh" ? "zh-CN" : "en-US";
  const [items, setItems] = useState<{ id: number; rcpt_address: string; subject: string; send_at?: string; attempts: number; last_error?: string }[]>([]);
  const [confirmId, setConfirmId] = useState<number | null>(null);
  async function load() {
    const r = await api.get<{ items: typeof items }>("/outbox?status=pending");
    setItems(r.items ?? []);
  }
  useEffect(() => {
    load().catch(() => toast(t("settings.load_err")));
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);
  return (
    <Card>
      <div className="text-sm font-semibold text-ink-100">{t("settings.scheduled")}</div>
      {items.length === 0 ? (
        <div className="py-8 text-center text-xs text-ink-500">{t("scheduled.empty")}</div>
      ) : (
        <div className="mt-3 space-y-2">
          {items.map((it) => (
            <div key={it.id} className="flex items-center justify-between gap-2 rounded-lg border border-ink-700 bg-ink-850 px-3 py-2.5">
              <div className="min-w-0 flex-1">
                <div className="truncate text-[13px] text-ink-100">{it.subject || t("view.no_subject")}</div>
                <div className="truncate text-xs text-ink-400">{t("scheduled.to")}: {it.rcpt_address}</div>
                <div className="mt-0.5 text-[11px] text-ink-500">
                  {t("scheduled.plan")}: {it.send_at ? new Date(it.send_at).toLocaleString(locale, { hour12: false }) : t("scheduled.now")}
                  {it.attempts > 0 && ` · ${it.attempts}`}
                  {it.last_error && <span className="text-danger"> · {it.last_error}</span>}
                </div>
              </div>
              <Button
                variant="outline"
                size="sm"
                onClick={() => setConfirmId(it.id)}
              >
                <RotateCcw className="size-3" /> {t("scheduled.withdraw")}
              </Button>
            </div>
          ))}
        </div>
      )}

      {confirmId !== null && (
        <ConfirmModal
          title={t("scheduled.withdraw")}
          message={t("list.withdraw_confirm")}
          confirmLabel={t("common.confirm")}
          cancelLabel={t("common.cancel")}
          onConfirm={() => {
            const id = confirmId;
            setConfirmId(null);
            api.del(`/outbox/${id}`).then(load).catch(() => toast(t("settings.save_failed")));
          }}
          onClose={() => setConfirmId(null)}
        />
      )}
    </Card>
  );
}
