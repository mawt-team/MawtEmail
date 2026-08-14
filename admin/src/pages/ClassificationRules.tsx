import { useCallback, useEffect, useState } from "react";
import { Pencil, Plus, Trash2, X } from "lucide-react";
import { api } from "@/api/client";
import { useAuthStore } from "@/store/auth";
import { Button, Card, ConfirmModal, FieldRow, Input, PageHeader, Pagination, Select, Switch, Table, TableEmpty, Td, Tr, toast } from "@/components/ui";
import { useI18n } from "@/i18n";

interface ClassificationRule {
  id: number;
  category: string;
  match_field: string;
  keyword: string;
  is_enabled: boolean;
  sort_order: number;
  created_at?: string;
  updated_at?: string;
}
const PAGE_SIZE = 20;

const CATEGORIES = ["subscription", "ads", "spam"] as const;
// 与后端白名单一致:发件人/主题/正文/邮件头部
const MATCH_FIELDS = ["from_address", "subject", "body", "header"] as const;

// 规则表单弹窗(新建/编辑共用)
function RuleModal({
  editing,
  onSave,
  onClose,
}: {
  editing: ClassificationRule | null;
  onSave: (r: { category: string; match_field: string; keyword: string; is_enabled: boolean; sort_order: number }) => void;
  onClose: () => void;
}) {
  const { t } = useI18n();
  const [category, setCategory] = useState(editing?.category ?? "subscription");
  const [matchField, setMatchField] = useState(editing?.match_field ?? "from_address");
  const [keyword, setKeyword] = useState(editing?.keyword ?? "");
  const [enabled, setEnabled] = useState(editing?.is_enabled ?? true);
  const [sortOrder, setSortOrder] = useState(editing?.sort_order ?? 0);

  function submit() {
    if (!keyword.trim()) {
      toast(t("classification.keyword_required"));
      return;
    }
    onSave({ category, match_field: matchField, keyword: keyword.trim(), is_enabled: enabled, sort_order: sortOrder });
  }

  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/50 p-6" onClick={onClose}>
      <div
        className="flex max-h-[85vh] w-full max-w-md flex-col overflow-hidden rounded-xl border border-ink-700 bg-ink-900 shadow-lg"
        onClick={(e) => e.stopPropagation()}
      >
        <div className="flex items-center justify-between border-b border-ink-700 px-5 py-3">
          <div className="text-sm font-semibold text-ink-100">
            {editing ? t("classification.edit") : t("classification.add")}
          </div>
          <button onClick={onClose} className="rounded p-1 text-ink-400 hover:bg-ink-850 hover:text-ink-100 cursor-pointer">
            <X className="size-4" />
          </button>
        </div>
        <div className="flex-1 space-y-4 overflow-y-auto px-5 py-4">
          <FieldRow label={t("classification.category")}>
            <Select value={category} onChange={(e) => setCategory(e.target.value)}>
              {CATEGORIES.map((c) => (
                <option key={c} value={c}>{t(`classification.cat_${c}`)}</option>
              ))}
            </Select>
          </FieldRow>
          <FieldRow label={t("classification.match_field")}>
            <Select value={matchField} onChange={(e) => setMatchField(e.target.value)}>
              {MATCH_FIELDS.map((f) => (
                <option key={f} value={f}>{t(`classification.field_${f}`)}</option>
              ))}
            </Select>
          </FieldRow>
          <FieldRow label={t("classification.keyword")} hint={t("classification.keyword_hint")}>
            <Input
              value={keyword}
              onChange={(e) => setKeyword(e.target.value)}
              placeholder={t("classification.keyword_ph")}
            />
          </FieldRow>
          <div className="flex items-end justify-between gap-6">
            <FieldRow label={t("classification.sort_order")} hint={t("classification.sort_order_hint")}>
              <Input
                type="number"
                min={0}
                value={sortOrder}
                onChange={(e) => setSortOrder(parseInt(e.target.value) || 0)}
                className="w-28"
              />
            </FieldRow>
            <div className="flex items-center gap-2 pb-1">
              <span className="text-xs text-ink-300">{t("classification.enabled")}</span>
              <Switch checked={enabled} onChange={setEnabled} />
            </div>
          </div>
        </div>
        <div className="flex justify-end gap-2 border-t border-ink-700 px-5 py-3">
          <Button variant="outline" size="sm" onClick={onClose}>{t("common.cancel")}</Button>
          <Button size="sm" onClick={submit}>{t("common.save")}</Button>
        </div>
      </div>
    </div>
  );
}

// ClassificationRules:邮件分类规则管理(订阅/广告/垃圾邮件匹配关键词)
export default function ClassificationRules() {
  const { t } = useI18n();
  // 写权限裁剪:仅 system.write 可见/可操作(与后端校验一致)
  const authUser = useAuthStore((s) => s.user);
  const perms = useAuthStore((s) => s.permissions);
  const canWrite = authUser?.is_admin || perms.includes("system.write");
  const [list, setList] = useState<ClassificationRule[]>([]);
  const [page, setPage] = useState(1);
  const [filter, setFilter] = useState("");
  const [modal, setModal] = useState<null | { editing: ClassificationRule | null }>(null);
  const [deleting, setDeleting] = useState<ClassificationRule | null>(null);
  const visible = list.slice((page - 1) * PAGE_SIZE, page * PAGE_SIZE);
  useEffect(() => setPage((p) => Math.min(p, Math.max(1, Math.ceil(list.length / PAGE_SIZE)))), [list.length]);

  const load = useCallback(() => {
    const q = filter ? `?category=${encodeURIComponent(filter)}` : "";
    api.get<{ items: ClassificationRule[] }>(`/admin/classification-rules${q}`)
      .then((r) => setList(r?.items ?? []))
      .catch(() => {});
  }, [filter]);

  useEffect(() => { load(); }, [load]);

  async function save(r: { category: string; match_field: string; keyword: string; is_enabled: boolean; sort_order: number }) {
    try {
      if (modal?.editing) {
        await api.patch(`/admin/classification-rules/${modal.editing.id}`, r);
      } else {
        await api.post("/admin/classification-rules", r);
      }
      toast(t("classification.saved"));
      setModal(null);
      load();
    } catch (e) {
      toast(e instanceof Error ? e.message : t("common.save_failed"));
    }
  }

  async function remove() {
    if (!deleting) return;
    try {
      await api.del(`/admin/classification-rules/${deleting.id}`);
      toast(t("classification.deleted"));
      setDeleting(null);
      load();
    } catch (e) {
      toast(e instanceof Error ? e.message : t("common.save_failed"));
    }
  }

  async function toggle(rule: ClassificationRule, v: boolean) {
    try {
      await api.patch(`/admin/classification-rules/${rule.id}`, { is_enabled: v });
      toast(t("classification.saved"));
      load();
    } catch (e) {
      toast(e instanceof Error ? e.message : t("common.save_failed"));
    }
  }

  return (
    <div className="space-y-5">
      {/* 写权限裁剪:仅 system.write 可见/可操作(与后端校验一致) */}
      <PageHeader
        title={t("classification.title")}
        desc={t("classification.desc")}
        actions={
          canWrite && (
            <Button size="sm" onClick={() => setModal({ editing: null })}>
              <Plus className="size-3.5" /> {t("classification.add")}
            </Button>
          )
        }
      />

      <div className="flex items-center gap-3">
        <Select value={filter} onChange={(e) => { setFilter(e.target.value); setPage(1); }} className="w-48">
          <option value="">{t("classification.all")}</option>
          {CATEGORIES.map((c) => (
            <option key={c} value={c}>{t(`classification.cat_${c}`)}</option>
          ))}
        </Select>
      </div>

      <Card className="!p-0">
        <Table head={[
          t("classification.category"),
          t("classification.match_field"),
          t("classification.keyword"),
          t("classification.enabled"),
          t("common.actions"),
        ]}>
          {visible.map((r) => (
            <Tr key={r.id}>
              <Td>
                <span className="rounded bg-ink-850 px-1.5 py-0.5 text-xs text-ink-200">
                  {t(`classification.cat_${r.category}`)}
                </span>
              </Td>
              <Td className="text-ink-300">{t(`classification.field_${r.match_field}`)}</Td>
              <Td className="font-mono text-ink-100">{r.keyword}</Td>
              <Td>
                <Switch checked={r.is_enabled} disabled={!canWrite} onChange={(v) => void toggle(r, v)} />
              </Td>
              <Td>
                {canWrite && (
                  <div className="flex items-center gap-1">
                    <button
                      onClick={() => setModal({ editing: r })}
                      title={t("classification.edit")}
                      className="rounded p-1 text-ink-400 hover:text-accent-400 cursor-pointer"
                    >
                      <Pencil className="size-3.5" />
                    </button>
                    <button
                      onClick={() => setDeleting(r)}
                      title={t("classification.delete")}
                      className="rounded p-1 text-ink-400 hover:text-danger cursor-pointer"
                    >
                      <Trash2 className="size-3.5" />
                    </button>
                  </div>
                )}
              </Td>
            </Tr>
          ))}
        </Table>
        {list.length === 0 && (
          <TableEmpty colSpan={5} title={t("classification.empty")} hint={t("classification.empty_hint")} />
        )}
        <Pagination page={page} total={list.length} pageSize={PAGE_SIZE} onChange={setPage} />
      </Card>

      {modal && <RuleModal editing={modal.editing} onSave={(r) => void save(r)} onClose={() => setModal(null)} />}
      {deleting && (
        <ConfirmModal
          title={t("classification.delete")}
          message={t("classification.delete_confirm").replace("{keyword}", deleting.keyword)}
          confirmLabel={t("common.delete")}
          cancelLabel={t("common.cancel")}
          onConfirm={() => void remove()}
          onClose={() => setDeleting(null)}
        />
      )}
    </div>
  );
}
