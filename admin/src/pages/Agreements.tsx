import { useCallback, useEffect, useState } from "react";
import { ArrowDown, ArrowUp, FileText, Pencil, Plus, Trash2, X } from "lucide-react";
import { api } from "@/api/client";
import { useAuthStore } from "@/store/auth";
import { Button, Card, ConfirmModal, FieldRow, Input, PageHeader, Pagination, Switch, Table, TableEmpty, Td, Textarea, Tr, toast } from "@/components/ui";
import { useI18n } from "@/i18n";

interface Agreement {
  id: number;
  name: string;
  content: string;
  sort_order: number;
  is_enabled: boolean;
  updated_at?: string;
}
const PAGE_SIZE = 20;

// 协议表单弹窗(新建/编辑共用):名称 + 内容 + 显示顺序 + 启用
function AgreementModal({
  editing,
  onSave,
  onClose,
}: {
  editing: Agreement | null;
  onSave: (a: { name: string; content: string; sort_order: number; is_enabled: boolean }) => Promise<void>;
  onClose: () => void;
}) {
  const { t } = useI18n();
  const [name, setName] = useState(editing?.name ?? "");
  const [content, setContent] = useState(editing?.content ?? "");
  const [sort, setSort] = useState(editing?.sort_order ?? 0);
  const [enabled, setEnabled] = useState(editing?.is_enabled ?? true);
  const [busy, setBusy] = useState(false);

  async function submit() {
    if (!name.trim()) {
      toast(t("agreements.name_required"));
      return;
    }
    setBusy(true);
    try {
      await onSave({ name: name.trim(), content, sort_order: sort, is_enabled: enabled });
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/50 p-6" onClick={onClose}>
      <div
        className="flex max-h-[85vh] w-full max-w-lg flex-col overflow-hidden rounded-xl border border-ink-700 bg-ink-900 shadow-lg"
        onClick={(e) => e.stopPropagation()}
      >
        <div className="flex items-center justify-between border-b border-ink-700 px-5 py-3">
          <div className="text-sm font-semibold text-ink-100">
            {editing ? t("agreements.edit_title") : t("agreements.add")}
          </div>
          <button onClick={onClose} className="rounded p-1 text-ink-400 hover:bg-ink-850 hover:text-ink-100 cursor-pointer">
            <X className="size-4" />
          </button>
        </div>
        <div className="flex-1 space-y-4 overflow-y-auto px-5 py-4">
          <FieldRow label={t("agreements.name")}>
            <Input value={name} onChange={(e) => setName(e.target.value)} placeholder={t("agreements.name_ph")} />
          </FieldRow>
          <FieldRow label={t("agreements.content")} hint={t("agreements.content_hint")}>
            <Textarea
              value={content}
              onChange={(e) => setContent(e.target.value)}
              rows={12}
              placeholder={t("agreements.content_ph")}
              className="font-mono text-xs leading-relaxed"
            />
          </FieldRow>
          <div className="flex items-end justify-between gap-6">
            <FieldRow label={t("agreements.sort")} hint={t("agreements.sort_hint")}>
              <Input
                type="number"
                min={0}
                value={sort}
                onChange={(e) => setSort(parseInt(e.target.value) || 0)}
                className="w-28"
              />
            </FieldRow>
            <div className="flex items-center gap-2 pb-1">
              <span className="text-xs text-ink-300">{t("agreements.enabled")}</span>
              <Switch checked={enabled} onChange={setEnabled} />
            </div>
          </div>
        </div>
        <div className="flex justify-end gap-2 border-t border-ink-700 px-5 py-3">
          <Button variant="outline" size="sm" onClick={onClose}>{t("common.cancel")}</Button>
          <Button size="sm" disabled={busy} onClick={submit}>{t("common.save")}</Button>
        </div>
      </div>
    </div>
  );
}

// Agreements:服务协议管理(客户端「关于我们」页展示,公开 HTML 页渲染)
export default function Agreements() {
  const { t } = useI18n();
  // 写权限裁剪:仅 system.write 可见/可操作(与后端校验一致)
  const authUser = useAuthStore((s) => s.user);
  const perms = useAuthStore((s) => s.permissions);
  const canWrite = authUser?.is_admin || perms.includes("system.write");
  const [list, setList] = useState<Agreement[]>([]);
  const [page, setPage] = useState(1);
  const [modal, setModal] = useState<null | { editing: Agreement | null }>(null);
  const [deleting, setDeleting] = useState<Agreement | null>(null);
  const visible = list.slice((page - 1) * PAGE_SIZE, page * PAGE_SIZE);
  useEffect(() => setPage((p) => Math.min(p, Math.max(1, Math.ceil(list.length / PAGE_SIZE)))), [list.length]);

  const load = useCallback(() => {
    api.get<Agreement[]>("/admin/agreements").then((a) => setList(a ?? [])).catch(() => {});
  }, []);
  useEffect(() => { load(); }, [load]);

  async function save(a: { name: string; content: string; sort_order: number; is_enabled: boolean }) {
    try {
      if (modal?.editing) {
        await api.put(`/admin/agreements/${modal.editing.id}`, a);
      } else {
        await api.post("/admin/agreements", a);
      }
      toast(t("common.saved"));
      setModal(null);
      load();
    } catch (e) {
      toast(e instanceof Error ? e.message : t("common.save_failed"));
    }
  }

  async function remove() {
    if (!deleting) return;
    try {
      await api.del(`/admin/agreements/${deleting.id}`);
      toast(t("common.saved"));
      setDeleting(null);
      load();
    } catch (e) {
      toast(e instanceof Error ? e.message : t("common.save_failed"));
    }
  }

  // 列表内直接切换启用状态(独立于弹窗保存,避免误走创建分支)
  async function toggle(a: Agreement, v: boolean) {
    try {
      await api.put(`/admin/agreements/${a.id}`, { ...a, is_enabled: v });
      toast(t("common.saved"));
      load();
    } catch (e) {
      toast(e instanceof Error ? e.message : t("common.save_failed"));
    }
  }

  // 上移/下移:与相邻项交换显示顺序
  async function move(i: number, dir: -1 | 1) {
    const j = i + dir;
    if (j < 0 || j >= list.length) return;
    const a = list[i];
    const b = list[j];
    try {
      await api.put(`/admin/agreements/${a.id}`, { ...a, sort_order: b.sort_order });
      await api.put(`/admin/agreements/${b.id}`, { ...b, sort_order: a.sort_order });
      load();
    } catch (e) {
      toast(e instanceof Error ? e.message : t("common.save_failed"));
      load(); // 两次 PUT 非原子:失败后重载,恢复顺序一致性
    }
  }

  return (
    <div className="space-y-5">
      <PageHeader
        title={t("agreements.title")}
        desc={t("agreements.desc")}
        actions={
          canWrite && (
            <Button size="sm" onClick={() => setModal({ editing: null })}>
              <Plus className="size-3.5" /> {t("agreements.add")}
            </Button>
          )
        }
      />

      <Card className="!p-0">
        <Table head={[t("agreements.name"), t("agreements.sort"), t("agreements.enabled"), t("common.actions")]}>
          {visible.map((a, pageIndex) => {
            const i = (page - 1) * PAGE_SIZE + pageIndex;
            return (
            <Tr key={a.id}>
              <Td>
                <div className="flex items-center gap-2">
                  <FileText className="size-3.5 shrink-0 text-ink-400" />
                  <span className="text-ink-100">{a.name}</span>
                </div>
              </Td>
              <Td className="font-mono text-ink-300">{a.sort_order}</Td>
              <Td>
                <Switch checked={a.is_enabled} disabled={!canWrite} onChange={(v) => void toggle(a, v)} />
              </Td>
              <Td>
                {canWrite && (
                  <div className="flex items-center gap-1">
                    <button
                      onClick={() => move(i, -1)}
                      disabled={i === 0}
                      title={t("agreements.up")}
                      className="rounded p-1 text-ink-400 hover:text-ink-100 disabled:opacity-30 cursor-pointer"
                    >
                      <ArrowUp className="size-3.5" />
                    </button>
                    <button
                      onClick={() => move(i, 1)}
                      disabled={i === list.length - 1}
                      title={t("agreements.down")}
                      className="rounded p-1 text-ink-400 hover:text-ink-100 disabled:opacity-30 cursor-pointer"
                    >
                      <ArrowDown className="size-3.5" />
                    </button>
                    <button
                      onClick={() => setModal({ editing: a })}
                      title={t("agreements.edit")}
                      className="rounded p-1 text-ink-400 hover:text-accent-400 cursor-pointer"
                    >
                      <Pencil className="size-3.5" />
                    </button>
                    <button
                      onClick={() => setDeleting(a)}
                      title={t("agreements.delete")}
                      className="rounded p-1 text-ink-400 hover:text-danger cursor-pointer"
                    >
                      <Trash2 className="size-3.5" />
                    </button>
                  </div>
                )}
              </Td>
            </Tr>
            );
          })}
        </Table>
        {list.length === 0 && (
          <TableEmpty colSpan={4} title={t("agreements.empty")} hint={t("agreements.empty_hint")} />
        )}
        <Pagination page={page} total={list.length} pageSize={PAGE_SIZE} onChange={setPage} />
      </Card>

      {modal && <AgreementModal editing={modal.editing} onSave={save} onClose={() => setModal(null)} />}
      {deleting && (
        <ConfirmModal
          title={t("agreements.delete")}
          message={t("agreements.delete_confirm").replace("{name}", deleting.name)}
          confirmLabel={t("common.delete")}
          cancelLabel={t("common.cancel")}
          onConfirm={() => void remove()}
          onClose={() => setDeleting(null)}
        />
      )}
    </div>
  );
}
