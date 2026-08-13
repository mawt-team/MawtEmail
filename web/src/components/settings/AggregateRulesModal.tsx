import { useEffect, useMemo, useState } from "react";
import { X, Trash2, ChevronUp, ChevronDown, Layers } from "lucide-react";
import { api } from "@/api/client";
import type { AggregateAccount, AggregateRule, AggregateRulesResp } from "@/api/client";
import { Button, cn, toast } from "@/components/ui";
import { useI18n } from "@/i18n";

interface Props {
  onClose: () => void;
}

// 邮件聚合规则管理弹窗：系统按账号自动生成，用户只能排序和删除。
export default function AggregateRulesModal({ onClose }: Props) {
  const { t } = useI18n();
  const [loading, setLoading] = useState(false);
  const [accounts, setAccounts] = useState<AggregateAccount[]>([]);
  const [rules, setRules] = useState<AggregateRule[]>([]);
  const [selectedAccount, setSelectedAccount] = useState<number>(0);

  async function load() {
    setLoading(true);
    try {
      const data = await api.get<AggregateRulesResp>("/aggregate-rules");
      setAccounts(data.accounts ?? []);
      setRules(data.rules ?? []);
      // 如果当前选中账号不在列表中，默认选中第一个。
      const ids = (data.accounts ?? []).map((a) => a.id);
      if (ids.length > 0 && !ids.includes(selectedAccount)) {
        setSelectedAccount(ids[0]);
      }
    } catch (e) {
      toast(e instanceof Error ? e.message : t("settings.load_err"));
    } finally {
      setLoading(false);
    }
  }

  useEffect(() => {
    load();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  const accountRules = useMemo(
    () => rules.filter((r) => r.account_id === selectedAccount).sort((a, b) => a.sort_order - b.sort_order),
    [rules, selectedAccount]
  );

  const selectedAccountInfo = accounts.find((a) => a.id === selectedAccount);

  async function saveOrder(updated: AggregateRule[]) {
    const payload = updated.map((r, idx) => ({ id: r.id, sort_order: idx }));
    try {
      await api.put("/aggregate-rules/order", payload);
      setRules((prev) => {
        const others = prev.filter((r) => r.account_id !== selectedAccount);
        return [...others, ...updated.map((r, idx) => ({ ...r, sort_order: idx }))];
      });
    } catch (e) {
      toast(e instanceof Error ? e.message : t("settings.save_failed"));
    }
  }

  function moveUp(idx: number) {
    if (idx <= 0) return;
    const next = [...accountRules];
    [next[idx - 1], next[idx]] = [next[idx], next[idx - 1]];
    void saveOrder(next);
  }

  function moveDown(idx: number) {
    if (idx >= accountRules.length - 1) return;
    const next = [...accountRules];
    [next[idx], next[idx + 1]] = [next[idx + 1], next[idx]];
    void saveOrder(next);
  }

  async function delRule(id: number) {
    try {
      await api.del(`/aggregate-rules/${id}`);
      setRules((prev) => prev.filter((r) => r.id !== id));
      setAccounts((prev) =>
        prev.map((a) => (a.id === selectedAccount ? { ...a, rule_count: Math.max(0, a.rule_count - 1) } : a))
      );
    } catch (e) {
      toast(e instanceof Error ? e.message : t("settings.save_failed"));
    }
  }

  function fieldLabel(field: string) {
    if (field === "from") return t("aggregate.field_from");
    if (field === "subject") return t("aggregate.field_subject");
    return t("aggregate.field_to");
  }

  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/50 p-4" onClick={onClose}>
      <div
        className="flex h-[560px] w-full max-w-3xl flex-col overflow-hidden rounded-card border border-ink-700 bg-ink-900"
        onClick={(e) => e.stopPropagation()}
      >
        {/* 头部 */}
        <div className="flex h-11 shrink-0 items-center justify-between border-b border-ink-700 px-4">
          <div className="flex items-center gap-2 text-sm font-semibold text-ink-100">
            <Layers className="size-4 text-ink-400" />
            {t("aggregate.modal_title")}
          </div>
          <button onClick={onClose} className="rounded-lg p-1.5 text-ink-400 hover:bg-ink-850 hover:text-ink-100 cursor-pointer">
            <X className="size-4" />
          </button>
        </div>

        {/* 说明 */}
        <div className="shrink-0 border-b border-ink-700 bg-ink-850 px-4 py-2 text-[11px] text-ink-400">
          {t("aggregate.modal_hint")}
        </div>

        {/* 主体：左侧账号 + 右侧规则 */}
        <div className="flex flex-1 overflow-hidden">
          {/* 左侧账号 */}
          <div className="w-56 shrink-0 overflow-y-auto border-r border-ink-700 bg-ink-900 p-2">
            {accounts.length === 0 && loading && (
              <div className="px-2 py-3 text-xs text-ink-500">{t("common.loading")}</div>
            )}
            {accounts.map((a) => (
              <button
                key={a.id}
                onClick={() => setSelectedAccount(a.id)}
                className={cn(
                  "flex w-full flex-col items-start gap-0.5 rounded-lg px-3 py-2 text-left text-xs transition-colors cursor-pointer",
                  selectedAccount === a.id
                    ? "bg-accent-500 text-on-accent"
                    : "text-ink-300 hover:bg-ink-850 hover:text-ink-100"
                )}
              >
                <span className="w-full truncate font-medium">{a.name || t("aggregate.local_account")}</span>
                <span className={cn("text-[10px]", selectedAccount === a.id ? "text-on-accent/80" : "text-ink-500")}>
                  {t("aggregate.rule_count").replace("{n}", String(a.rule_count)).replace("{max}", String(a.max_rules || 60))}
                </span>
              </button>
            ))}
          </div>

          {/* 右侧规则 */}
          <div className="flex flex-1 flex-col overflow-hidden bg-ink-900">
            <div className="flex-1 overflow-y-auto p-3">
              {accountRules.length === 0 ? (
                <div className="flex h-full flex-col items-center justify-center text-center">
                  <div className="text-xs text-ink-500">{t("aggregate.empty")}</div>
                  <div className="mt-1 text-[11px] text-ink-600">{t("aggregate.empty_hint")}</div>
                </div>
              ) : (
                <div className="space-y-1.5">
                  {accountRules.map((r, idx) => (
                    <div
                      key={r.id}
                      className="flex items-center gap-2 rounded-lg border border-ink-700 bg-ink-850 px-3 py-2 text-xs"
                    >
                      <span className="shrink-0 rounded bg-ink-800 px-1.5 py-0.5 text-[10px] text-ink-400">
                        {fieldLabel(r.field)}
                      </span>
                      <span className="min-w-0 flex-1 truncate text-ink-200">
                        {t("aggregate.contains")} &quot;{r.pattern}&quot;
                      </span>
                      <div className="flex items-center gap-0.5">
                        <button
                          className="rounded p-1 text-ink-500 hover:bg-ink-800 hover:text-ink-200 disabled:opacity-30 cursor-pointer"
                          disabled={idx === 0}
                          onClick={() => moveUp(idx)}
                          title={t("aggregate.move_up")}
                        >
                          <ChevronUp className="size-3.5" />
                        </button>
                        <button
                          className="rounded p-1 text-ink-500 hover:bg-ink-800 hover:text-ink-200 disabled:opacity-30 cursor-pointer"
                          disabled={idx === accountRules.length - 1}
                          onClick={() => moveDown(idx)}
                          title={t("aggregate.move_down")}
                        >
                          <ChevronDown className="size-3.5" />
                        </button>
                        <button
                          className="rounded p-1 text-ink-500 hover:bg-ink-800 hover:text-danger cursor-pointer"
                          onClick={() => delRule(r.id)}
                          title={t("aggregate.delete")}
                        >
                          <Trash2 className="size-3.5" />
                        </button>
                      </div>
                    </div>
                  ))}
                </div>
              )}
            </div>

            {/* 底部限额提示 */}
            {selectedAccountInfo && selectedAccountInfo.max_rules > 0 && (
              <div className="shrink-0 border-t border-ink-700 px-4 py-2 text-[11px] text-ink-500">
                {t("aggregate.limit_hint")
                  .replace("{used}", String(selectedAccountInfo.rule_count))
                  .replace("{max}", String(selectedAccountInfo.max_rules))}
              </div>
            )}
          </div>
        </div>

        {/* 底部按钮 */}
        <div className="flex shrink-0 justify-end gap-2 border-t border-ink-700 px-4 py-3">
          <Button variant="outline" size="sm" onClick={onClose}>
            {t("common.cancel")}
          </Button>
          <Button size="sm" onClick={onClose}>
            {t("common.confirm")}
          </Button>
        </div>
      </div>
    </div>
  );
}
