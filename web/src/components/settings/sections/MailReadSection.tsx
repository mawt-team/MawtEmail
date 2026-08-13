import { useEffect, useState } from "react";
import { useQueryClient } from "@tanstack/react-query";
import { RotateCcw, Layers } from "lucide-react";
import { api } from "@/api/client";
import { Button, Card, Hint, Input, Select, Switch, toast } from "@/components/ui";
import { useI18n } from "@/i18n";
import AggregateRulesModal from "../AggregateRulesModal";

// SetSave 把分类页的保存函数注册到底部固定操作栏(保存按钮唯一位置)。
export type SetSave = (fn: (() => Promise<void>) | null) => void;

// 误删恢复列表项(与 /mails/recoverable 结构一致)
interface RecoverableMail {
  id: number;
  subject: string;
  from: string;
  from_name: string;
  size: number;
  purged_at: string;
}

// 邮件读写设置：列表查看、阅读行为、文件夹、回复前缀、编辑器、恢复等。
export default function MailReadPage({ setSave }: { setSave: SetSave }) {
  const { t } = useI18n();
  const qc = useQueryClient();
  const [prefs, setPrefs] = useState({
    reply_prefix: "language",
    trash_auto_purge_days: 0,
    quota_warn_percent: 90,
    compose_font_size: 14,
    undo_send_seconds: 10,
    always_receipt: false,
    thread_aggregate_enabled: true,
    show_sender_avatar: true,
    promo_aggregate_enabled: true,
    mark_read_after_open: true,
    show_quick_folders: true,
    account_default_collapsed: false,
  });
  const [showAggregateModal, setShowAggregateModal] = useState(false);

  useEffect(() => {
    api
      .get<typeof prefs>("/prefs")
      .then((p) => {
        setPrefs({
          reply_prefix: p.reply_prefix || "language",
          trash_auto_purge_days: p.trash_auto_purge_days ?? 0,
          quota_warn_percent: p.quota_warn_percent ?? 90,
          compose_font_size: p.compose_font_size ?? 14,
          undo_send_seconds: p.undo_send_seconds ?? 10,
          always_receipt: !!p.always_receipt,
          thread_aggregate_enabled: p.thread_aggregate_enabled !== false,
          show_sender_avatar: p.show_sender_avatar !== false,
          promo_aggregate_enabled: p.promo_aggregate_enabled !== false,
          mark_read_after_open: p.mark_read_after_open !== false,
          show_quick_folders: p.show_quick_folders !== false,
          account_default_collapsed: p.account_default_collapsed === true,
        });
      })
      .catch(() => toast(t("settings.load_err")));
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  // 注册保存到底部操作栏(先 GET 现有偏好再合并,避免覆盖其他设置)
  useEffect(() => {
    setSave(async () => {
      const current = await api.get<Record<string, unknown>>("/prefs");
      await api.put("/prefs", { ...current, ...prefs });
      // 使邮件列表页的偏好缓存失效,默认展开/折叠立即生效(不必刷新页面)
      qc.invalidateQueries({ queryKey: ["prefs"] });
    });
    return () => setSave(null);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [prefs]);

  // 误删恢复:保留期内的已彻底删除邮件
  const [recoverable, setRecoverable] = useState<RecoverableMail[]>([]);
  const [retentionDays, setRetentionDays] = useState(0);

  function loadRecoverable() {
    api
      .get<{ items: RecoverableMail[]; retention_days: number }>("/mails/recoverable")
      .then((r) => {
        setRecoverable(r.items ?? []);
        setRetentionDays(r.retention_days ?? 0);
      })
      .catch(() => {});
  }

  useEffect(() => {
    loadRecoverable();
  }, []);

  async function recover(id: number) {
    try {
      await api.post(`/mails/${id}/recover`, {});
      loadRecoverable();
      toast(t("recover.done"));
    } catch (e) {
      toast(e instanceof Error ? e.message : t("settings.save_failed"));
    }
  }

  function setPref<K extends keyof typeof prefs>(key: K, value: (typeof prefs)[K]) {
    setPrefs((prev) => ({ ...prev, [key]: value }));
  }

  return (
    <>
      {/* 邮件列表查看 */}
      <Card>
        <div className="text-sm font-semibold text-ink-100">{t("mailread.list_view")}</div>
        <div className="mt-3 space-y-3">
          <label className="flex items-center justify-between gap-3">
            <span className="text-xs text-ink-300">{t("mailread.thread_aggregate")}</span>
            <Switch checked={prefs.thread_aggregate_enabled} onChange={(v) => setPref("thread_aggregate_enabled", v)} />
          </label>
          <label className="flex items-center justify-between gap-3">
            <span className="text-xs text-ink-300">{t("mailread.show_sender_avatar")}</span>
            <Switch checked={prefs.show_sender_avatar} onChange={(v) => setPref("show_sender_avatar", v)} />
          </label>
          <label className="flex items-center justify-between gap-3">
            <span className="text-xs text-ink-300">{t("mailread.promo_aggregate")}</span>
            <Switch checked={prefs.promo_aggregate_enabled} onChange={(v) => setPref("promo_aggregate_enabled", v)} />
          </label>
          <div className="flex items-center justify-between gap-3 pt-1">
            <span className="text-xs text-ink-300">{t("mailread.aggregate_manage")}</span>
            <Button variant="outline" size="sm" onClick={() => setShowAggregateModal(true)}>
              <Layers className="size-3.5" /> {t("aggregate.modal_title")}
            </Button>
          </div>
        </div>
      </Card>

      {/* 阅读邮件后 */}
      <Card>
        <div className="text-sm font-semibold text-ink-100">{t("mailread.after_read")}</div>
        <div className="mt-1 text-[11px] text-ink-500">{t("mailread.after_read_hint")}</div>
        <div className="mt-3 space-y-2">
          <label className="flex cursor-pointer items-center gap-2 text-xs text-ink-300">
            <input
              type="radio"
              className="size-4 accent-accent-500"
              checked={prefs.mark_read_after_open}
              onChange={() => setPref("mark_read_after_open", true)}
            />
            {t("mailread.mark_read_immediate")}
          </label>
          <label className="flex cursor-pointer items-center gap-2 text-xs text-ink-300">
            <input
              type="radio"
              className="size-4 accent-accent-500"
              checked={!prefs.mark_read_after_open}
              onChange={() => setPref("mark_read_after_open", false)}
            />
            {t("mailread.mark_read_manual")}
          </label>
        </div>
      </Card>

      {/* 文件夹列表查看 */}
      <Card>
        <div className="text-sm font-semibold text-ink-100">{t("mailread.folder_view")}</div>
        <div className="mt-3">
          <label className="flex items-center justify-between gap-3">
            <span className="text-xs text-ink-300">{t("mailread.show_quick_folders")}</span>
            <Switch checked={prefs.show_quick_folders} onChange={(v) => setPref("show_quick_folders", v)} />
          </label>
          <div className="flex items-center justify-between gap-3">
            <div>
              <div className="text-xs text-ink-300">{t("mailread.account_default_collapsed")}</div>
              <div className="mt-0.5 text-[10px] text-ink-500">{t("mailread.account_default_collapsed_hint")}</div>
            </div>
            <Switch checked={prefs.account_default_collapsed} onChange={(v) => setPref("account_default_collapsed", v)} />
          </div>
        </div>
      </Card>

      {/* 回复/转发前缀 */}
      <Card>
        <div className="flex items-center gap-1.5">
          <span className="text-sm font-semibold text-ink-100">{t("mailread.reply_prefix")}</span>
          <Hint text={t("mailread.reply_prefix_hint")} />
        </div>
        <div className="mt-1 text-[11px] text-ink-500">{t("mailread.reply_prefix_hint")}</div>
        <div className="mt-3">
          <Select
            value={prefs.reply_prefix}
            onChange={(e) => setPref("reply_prefix", e.target.value)}
          >
            <option value="language">{t("mailread.prefix_language")}</option>
            <option value="text">{t("mailread.prefix_text")}</option>
            <option value="code">{t("mailread.prefix_code")}</option>
          </Select>
        </div>
      </Card>

      {/* 写信默认格式 */}
      <Card>
        <div className="text-sm font-semibold text-ink-100">{t("mailread.compose_default_format")}</div>
        <div className="mt-1 text-[11px] text-ink-500">{t("mailread.compose_default_format_hint")}</div>
        <div className="mt-3 flex items-center gap-2">
          <Input
            type="number"
            min={10}
            max={24}
            value={String(prefs.compose_font_size)}
            onChange={(e) => setPref("compose_font_size", Math.min(24, Math.max(10, Number(e.target.value) || 14)))}
            className="max-w-24"
          />
          <span className="text-xs text-ink-400">px</span>
        </div>
      </Card>

      {/* 撤销发送窗口 */}
      <Card>
        <div className="flex items-center gap-1.5">
          <span className="text-sm font-semibold text-ink-100">{t("mailread.undo_send")}</span>
          <Hint text={t("mailread.undo_send_hint")} />
        </div>
        <div className="mt-1 text-[11px] text-ink-500">{t("mailread.undo_send_hint")}</div>
        <div className="mt-3 flex items-center gap-2">
          <Input
            type="number"
            min={0}
            max={120}
            value={String(prefs.undo_send_seconds)}
            onChange={(e) => setPref("undo_send_seconds", Math.min(120, Math.max(0, Number(e.target.value) || 0)))}
            className="max-w-24"
          />
          <span className="text-xs text-ink-400">{t("mailread.seconds")}</span>
        </div>
      </Card>

      {/* 始终已读回执 */}
      <Card>
        <div className="flex items-center justify-between">
          <div>
            <div className="flex items-center gap-1.5">
              <span className="text-sm font-semibold text-ink-100">{t("compose.always_receipt")}</span>
              <Hint text={t("compose.always_receipt_hint")} />
            </div>
            <div className="mt-0.5 text-[11px] text-ink-500">{t("compose.always_receipt_hint")}</div>
          </div>
          <Switch checked={prefs.always_receipt} onChange={(v) => setPref("always_receipt", v)} />
        </div>
      </Card>

      <Card>
        <div className="flex items-center gap-1.5">
          <span className="text-sm font-semibold text-ink-100">{t("mailread.trash_purge")}</span>
          <Hint text={t("mailread.trash_purge_hint")} />
        </div>
        <div className="mt-1 text-[11px] text-ink-500">{t("mailread.trash_purge_hint")}</div>
        <div className="mt-3 flex items-center gap-2">
          <Input
            type="number"
            min={0}
            max={3650}
            value={String(prefs.trash_auto_purge_days)}
            onChange={(e) => setPref("trash_auto_purge_days", Math.max(0, Number(e.target.value) || 0))}
            className="max-w-24"
          />
          <span className="text-xs text-ink-400">{t("mailread.days")}</span>
        </div>
      </Card>

      <Card>
        <div className="flex items-center gap-1.5">
          <span className="text-sm font-semibold text-ink-100">{t("mailread.quota_warn")}</span>
          <Hint text={t("mailread.quota_warn_hint")} />
        </div>
        <div className="mt-1 text-[11px] text-ink-500">{t("mailread.quota_warn_hint")}</div>
        <div className="mt-3 flex items-center gap-2">
          <Input
            type="number"
            min={50}
            max={100}
            value={String(prefs.quota_warn_percent)}
            onChange={(e) => setPref("quota_warn_percent", Math.min(100, Math.max(50, Number(e.target.value) || 90)))}
            className="max-w-24"
          />
          <span className="text-xs text-ink-400">%</span>
        </div>
      </Card>

      {/* 邮件误删恢复 */}
      {retentionDays > 0 && (
        <Card>
          <div className="flex items-center gap-1.5">
            <span className="text-sm font-semibold text-ink-100">{t("recover.title")}</span>
            <Hint text={t("recover.hint").replace("{n}", String(retentionDays))} />
          </div>
          <div className="mt-1 text-[11px] text-ink-500">{t("recover.hint").replace("{n}", String(retentionDays))}</div>
          {recoverable.length === 0 ? (
            <p className="mt-3 text-[11px] text-ink-500">{t("recover.empty")}</p>
          ) : (
            <div className="mt-3 space-y-1.5">
              {recoverable.map((m) => (
                <div key={m.id} className="flex items-center gap-2 rounded-lg border border-ink-700 bg-ink-850 px-3 py-2 text-xs">
                  <div className="min-w-0 flex-1">
                    <div className="truncate text-ink-200">{m.subject || t("view.no_subject")}</div>
                    <div className="truncate text-[10px] text-ink-500">
                      {m.from_name || m.from} · {new Date(m.purged_at).toLocaleString()}
                    </div>
                  </div>
                  <Button variant="outline" size="sm" onClick={() => void recover(m.id)}>
                    <RotateCcw className="size-3" /> {t("recover.action")}
                  </Button>
                </div>
              ))}
            </div>
          )}
        </Card>
      )}

      {showAggregateModal && <AggregateRulesModal onClose={() => setShowAggregateModal(false)} />}
    </>
  );
}
