import { useCallback, useEffect, useRef, useState } from "react";
import { Megaphone, Pencil, Plus, Trash2, X } from "lucide-react";
import { api } from "@/api/client";
import { useAuthStore } from "@/store/auth";
import { Badge, Button, Card, ConfirmModal, FieldRow, Input, PageHeader, Pagination, Select, Switch, Table, TableEmpty, Td, RichTextEditor, Tr, toast } from "@/components/ui";
import { useI18n } from "@/i18n";

interface UserBrief {
  id: number;
  email: string;
  display_name: string;
}

interface Announcement {
  id: number;
  title: string;
  content: string;
  type: string; // notice / announcement / maintenance
  is_pinned: boolean;
  scope: string; // all / specific
  target_user_ids: number[];
  target_users?: UserBrief[];
  publish_at?: string | null;
  expire_at?: string | null;
  is_enabled: boolean;
  created_at: string;
  updated_at: string;
}
const PAGE_SIZE = 20;

// 构造 PUT 请求体(仅含后端需要的字段)
function toRequestBody(a: Announcement) {
  return {
    title: a.title,
    content: a.content,
    type: a.type,
    is_pinned: a.is_pinned,
    scope: a.scope,
    target_user_ids: a.target_user_ids ?? [],
    publish_at: a.publish_at ?? null,
    expire_at: a.expire_at ?? null,
    is_enabled: a.is_enabled,
  };
}

// ISO 时间 → datetime-local 格式(YYYY-MM-DDTHH:MM)
function isoToLocal(iso?: string | null): string {
  if (!iso) return "";
  const d = new Date(iso);
  const pad = (n: number) => String(n).padStart(2, "0");
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}T${pad(d.getHours())}:${pad(d.getMinutes())}`;
}

// datetime-local → ISO 字符串(空值=null)
function localToISO(val: string): string | null {
  if (!val) return null;
  return new Date(val).toISOString();
}

// 用户搜索选择器(scope=specific 时用于选择目标用户,支持多选)
function UserPicker({ selected, onChange }: { selected: UserBrief[]; onChange: (users: UserBrief[]) => void }) {
  const { t } = useI18n();
  const [query, setQuery] = useState("");
  const [results, setResults] = useState<UserBrief[]>([]);
  const [open, setOpen] = useState(false);
  const [loading, setLoading] = useState(false);
  const boxRef = useRef<HTMLDivElement>(null);
  const seqRef = useRef(0); // 搜索请求序号(防竞态)

  useEffect(() => {
    if (!query.trim()) { setResults([]); setLoading(false); return; }
    setLoading(true);
    const timer = setTimeout(() => {
      // 请求序号防竞态:快速输入时旧响应晚到不会覆盖新结果
      const seq = ++seqRef.current;
      api.get<UserBrief[]>(`/admin/announcements/users?q=${encodeURIComponent(query.trim())}`)
        .then((u) => { if (seq === seqRef.current) setResults(u ?? []); })
        .catch(() => { if (seq === seqRef.current) setResults([]); })
        .finally(() => { if (seq === seqRef.current) setLoading(false); });
    }, 300);
    return () => clearTimeout(timer);
  }, [query]);

  // 点击外部关闭下拉
  useEffect(() => {
    function onDoc(e: MouseEvent) {
      if (boxRef.current && !boxRef.current.contains(e.target as Node)) setOpen(false);
    }
    document.addEventListener("mousedown", onDoc);
    return () => document.removeEventListener("mousedown", onDoc);
  }, []);

  const available = results.filter((u) => !selected.some((s) => s.id === u.id));

  return (
    <div ref={boxRef} className="relative">
      {/* 已选用户标签 + 计数 */}
      <div className="mb-2 flex min-h-[1.5rem] flex-wrap items-center gap-1.5">
        {selected.map((u) => (
          <span key={u.id} className="inline-flex items-center gap-1 rounded-full bg-accent-500/15 px-2 py-0.5 text-xs text-accent-400">
            {u.email}
            <button
              type="button"
              onClick={() => onChange(selected.filter((s) => s.id !== u.id))}
              className="text-accent-400/70 hover:text-accent-400 cursor-pointer"
              title={t("common.delete")}
            >
              <X className="size-3" />
            </button>
          </span>
        ))}
        {selected.length > 0 && (
          <span className="text-xs text-ink-500">
            {t("ann.target_users_count").replace("{count}", String(selected.length))}
          </span>
        )}
      </div>
      {/* 搜索输入 */}
      <Input
        value={query}
        onChange={(e) => { setQuery(e.target.value); setOpen(true); }}
        onFocus={() => setOpen(true)}
        placeholder={t("ann.target_users_ph")}
      />
      {/* 下拉结果 */}
      {open && (
        <div className="absolute z-50 mt-1 max-h-48 w-full overflow-y-auto rounded-lg border border-ink-700 bg-ink-900 shadow-lg">
          {loading ? (
            <div className="px-3 py-2 text-xs text-ink-500">{t("common.loading")}</div>
          ) : query.trim() === "" ? (
            <div className="px-3 py-2 text-xs text-ink-500">{t("ann.target_users_hint")}</div>
          ) : available.length === 0 ? (
            <div className="px-3 py-2 text-xs text-ink-500">{t("ann.target_users_no_result")}</div>
          ) : (
            available.map((u) => (
              <button
                key={u.id}
                type="button"
                onClick={() => { onChange([...selected, u]); setQuery(""); setOpen(false); }}
                className="flex w-full items-center gap-2 px-3 py-2 text-left text-xs text-ink-200 hover:bg-ink-850 cursor-pointer"
              >
                <Plus className="size-3 text-accent-500" />
                <span className="font-medium">{u.email}</span>
                {u.display_name && <span className="text-ink-400">{u.display_name}</span>}
              </button>
            ))
          )}
        </div>
      )}
    </div>
  );
}

// 公告表单弹窗(新建/编辑共用)
function AnnouncementModal({
  editing,
  onSave,
  onClose,
}: {
  editing: Announcement | null;
  onSave: (a: Omit<Announcement, "id" | "created_at" | "updated_at">) => void;
  onClose: () => void;
}) {
  const { t } = useI18n();
  const [title, setTitle] = useState(editing?.title ?? "");
  const [content, setContent] = useState(editing?.content ?? "");
  const [type, setType] = useState(editing?.type ?? "notice");
  const [scope, setScope] = useState(editing?.scope ?? "all");
  const [selectedUsers, setSelectedUsers] = useState<UserBrief[]>(editing?.target_users ?? []);
  const [pinned, setPinned] = useState(editing?.is_pinned ?? false);
  const [publishAt, setPublishAt] = useState(isoToLocal(editing?.publish_at));
  const [expireAt, setExpireAt] = useState(isoToLocal(editing?.expire_at));
  const [enabled, setEnabled] = useState(editing?.is_enabled ?? true);

  function submit() {
    if (!title.trim()) {
      toast(t("ann.title_required"));
      return;
    }
    if (scope === "specific" && selectedUsers.length === 0) {
      toast(t("ann.target_required"));
      return;
    }
    onSave({
      title: title.trim(),
      content,
      type,
      is_pinned: pinned,
      scope,
      target_user_ids: scope === "all" ? [] : selectedUsers.map((u) => u.id),
      publish_at: localToISO(publishAt),
      expire_at: localToISO(expireAt),
      is_enabled: enabled,
    });
  }

  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/50 p-6" onClick={onClose}>
      <div
        className="flex max-h-[85vh] w-full max-w-lg flex-col overflow-hidden rounded-xl border border-ink-700 bg-ink-900 shadow-lg"
        onClick={(e) => e.stopPropagation()}
      >
        <div className="flex items-center justify-between border-b border-ink-700 px-5 py-3">
          <div className="text-sm font-semibold text-ink-100">
            {editing ? t("ann.edit_title") : t("ann.add")}
          </div>
          <button onClick={onClose} className="rounded p-1 text-ink-400 hover:bg-ink-850 hover:text-ink-100 cursor-pointer">
            <X className="size-4" />
          </button>
        </div>
        <div className="flex-1 space-y-4 overflow-y-auto px-5 py-4">
          <FieldRow label={t("ann.title_field")}>
            <Input value={title} onChange={(e) => setTitle(e.target.value)} placeholder={t("ann.title_ph")} />
          </FieldRow>
          <div className="flex gap-4">
            <FieldRow label={t("ann.type")}>
              <Select value={type} onChange={(e) => setType(e.target.value)} className="w-32">
                <option value="notice">{t("ann.type_notice")}</option>
                <option value="announcement">{t("ann.type_announcement")}</option>
                <option value="maintenance">{t("ann.type_maintenance")}</option>
              </Select>
            </FieldRow>
            <FieldRow label={t("ann.scope")}>
              <Select value={scope} onChange={(e) => setScope(e.target.value)} className="w-32">
                <option value="all">{t("ann.scope_all")}</option>
                <option value="specific">{t("ann.scope_specific")}</option>
              </Select>
            </FieldRow>
          </div>
          <FieldRow label={t("ann.content")} hint={t("ann.content_hint")}>
            <RichTextEditor
              value={content}
              onChange={setContent}
            />
          </FieldRow>
          {scope === "specific" && (
            <FieldRow label={t("ann.target_users")}>
              <UserPicker selected={selectedUsers} onChange={setSelectedUsers} />
            </FieldRow>
          )}
          <div className="flex items-end justify-between gap-6">
            <FieldRow label={t("ann.publish_at")}>
              <Input type="datetime-local" value={publishAt} onChange={(e) => setPublishAt(e.target.value)} className="w-44" />
            </FieldRow>
            <FieldRow label={t("ann.expire_at")}>
              <Input type="datetime-local" value={expireAt} onChange={(e) => setExpireAt(e.target.value)} className="w-44" />
            </FieldRow>
          </div>
          <div className="flex items-center gap-6 pb-1">
            <div className="flex items-center gap-2">
              <span className="text-xs text-ink-300">{t("ann.pinned")}</span>
              <Switch checked={pinned} onChange={setPinned} />
            </div>
            <div className="flex items-center gap-2">
              <span className="text-xs text-ink-300">{t("ann.enabled")}</span>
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

// Announcements:通知公告管理(客户端铃铛未读公告来源)
export default function Announcements() {
  const { t } = useI18n();
  // 写权限裁剪:仅 system.write 可见/可操作(与后端校验一致)
  const authUser = useAuthStore((s) => s.user);
  const perms = useAuthStore((s) => s.permissions);
  const canWrite = authUser?.is_admin || perms.includes("system.write");
  const [list, setList] = useState<Announcement[]>([]);
  const [total, setTotal] = useState(0);
  const [page, setPage] = useState(1);
  const [modal, setModal] = useState<null | { editing: Announcement | null }>(null);
  const [deleting, setDeleting] = useState<Announcement | null>(null);
  const visible = list;

  const load = useCallback(() => {
    api.get<{ items: Announcement[]; total: number }>(`/admin/announcements?page=${page}&size=${PAGE_SIZE}`).then((a) => { setList(a.items ?? []); setTotal(a.total ?? 0); }).catch(() => {});
  }, [page]);
  useEffect(() => { load(); }, [load]);

  async function save(a: Omit<Announcement, "id" | "created_at" | "updated_at">) {
    try {
      if (modal?.editing) {
        await api.put(`/admin/announcements/${modal.editing.id}`, a);
      } else {
        await api.post("/admin/announcements", a);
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
      await api.del(`/admin/announcements/${deleting.id}`);
      toast(t("common.saved"));
      setDeleting(null);
      load();
    } catch (e) {
      toast(e instanceof Error ? e.message : t("common.save_failed"));
    }
  }

  // 列表内直接切换启用/置顶(独立 PUT,走全字段更新)
  async function toggle(a: Announcement, field: "is_enabled" | "is_pinned", v: boolean) {
    try {
      await api.put(`/admin/announcements/${a.id}`, { ...toRequestBody(a), [field]: v });
      toast(t("common.saved"));
      load();
    } catch (e) {
      toast(e instanceof Error ? e.message : t("common.save_failed"));
    }
  }

  // 公告类型 Badge 配色
  const typeBadge = (type: string) => {
    if (type === "announcement") return { label: t("ann.type_announcement"), cls: "bg-accent-500/15 text-accent-400" };
    if (type === "maintenance") return { label: t("ann.type_maintenance"), cls: "bg-amber-500/15 text-amber-400" };
    return { label: t("ann.type_notice"), cls: "bg-blue-500/15 text-blue-400" };
  };

  // 有效期格式化
  const validityText = (a: Announcement) => {
    const parts: string[] = [];
    if (a.publish_at) parts.push(`${t("ann.publish_at")}: ${new Date(a.publish_at).toLocaleDateString()}`);
    if (a.expire_at) parts.push(`${t("ann.expire_at")}: ${new Date(a.expire_at).toLocaleDateString()}`);
    return parts.length ? parts.join(" ") : t("ann.permanent");
  };

  return (
    <div className="space-y-5">
      {/* 写操作仅 system.write 权限可见(审计型账号只读) */}
      <PageHeader
        title={t("ann.title")}
        desc={t("ann.desc")}
        actions={
          canWrite && (
            <Button size="sm" onClick={() => setModal({ editing: null })}>
              <Plus className="size-3.5" /> {t("ann.add")}
            </Button>
          )
        }
      />

      <Card className="!p-0">
        <Table head={[t("ann.title_field"), t("ann.type"), t("ann.scope"), t("ann.validity"), t("ann.pinned"), t("ann.enabled"), t("common.actions")]}>
          {visible.map((a) => {
            const badge = typeBadge(a.type);
            return (
              <Tr key={a.id}>
                <Td>
                  <div className="flex items-center gap-2">
                    <Megaphone className="size-3.5 shrink-0 text-ink-400" />
                    <span className="text-ink-100">{a.title}</span>
                  </div>
                </Td>
                <Td><Badge className={badge.cls}>{badge.label}</Badge></Td>
                <Td className="text-ink-300">
                  {a.scope === "all" ? t("ann.scope_all") : `${(a.target_users ?? []).length}${t("ann.people")}`}
                </Td>
                <Td className="text-xs text-ink-400">{validityText(a)}</Td>
                <Td><Switch checked={a.is_pinned} disabled={!canWrite} onChange={(v) => void toggle(a, "is_pinned", v)} /></Td>
                <Td><Switch checked={a.is_enabled} disabled={!canWrite} onChange={(v) => void toggle(a, "is_enabled", v)} /></Td>
                <Td>
                  {canWrite && (
                    <div className="flex items-center gap-1">
                      <button
                        onClick={() => setModal({ editing: a })}
                        title={t("ann.edit")}
                        className="rounded p-1 text-ink-400 hover:text-accent-400 cursor-pointer"
                      >
                        <Pencil className="size-3.5" />
                      </button>
                      <button
                        onClick={() => setDeleting(a)}
                        title={t("ann.delete")}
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
          <TableEmpty colSpan={7} title={t("ann.empty")} hint={t("ann.empty_hint")} />
        )}
         <Pagination page={page} total={total} pageSize={PAGE_SIZE} onChange={setPage} />
      </Card>

      {modal && <AnnouncementModal editing={modal.editing} onSave={(a) => void save(a)} onClose={() => setModal(null)} />}
      {deleting && (
        <ConfirmModal
          title={t("ann.delete")}
          message={t("ann.delete_confirm").replace("{title}", deleting.title)}
          confirmLabel={t("common.delete")}
          cancelLabel={t("common.cancel")}
          onConfirm={() => void remove()}
          onClose={() => setDeleting(null)}
        />
      )}
    </div>
  );
}
