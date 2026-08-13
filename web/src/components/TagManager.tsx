import { useCallback, useEffect, useRef, useState } from "react";
import { GripVertical, Eye, EyeOff, Plus, Minus, X, Mail as MailIcon, Globe } from "lucide-react";
import { api, externalDisplayName, type ExternalAccount, type LabelGroup, type MailLabel } from "@/api/client";
import { Button, ConfirmModal, cn, toast } from "@/components/ui";
import { useAuthStore } from "@/store/auth";
import { useDragResize } from "@/lib/useDragResize";
import { useModalBack } from "@/lib/useModalBack";
import { useI18n } from "@/i18n";

// 标签取色盘:标签颜色属于业务数据(与头像固色表同为方案 G 的彩色例外),
// 存库为 #RRGGBB,渲染走 style 而非 Tailwind 类。
const LABEL_COLORS = [
  "#be185d", "#2563eb", "#ea580c", "#10b981", "#a3a3a3",
  "#7c3aed", "#0891b2", "#ca8a04", "#dc2626", "#4d7c0f",
];

// UNGROUPED_PLACEHOLDER 仅用于初始态;真正的「未分组」组 id 从当前账号 groups 中解析。
const UNGROUPED_PLACEHOLDER = 0;

// 从 account key(local / ext:<id>) 解析出后端 account_id。
function accountIDFromKey(key: string): number {
  if (key.startsWith("ext:")) return Number(key.slice(4)) || 0;
  return 0;
}

// TagManager:标签管理弹窗 = 左账户列 + 中标签组 + 右标签(对标网易邮箱大师「标签管理」)。
// 分组与标签均支持行内重命名、拖拽排序、眼睛显隐;删除分组时组内标签落回「未分组」。
export default function TagManager({
  onClose,
  onChanged,
  extAccounts,
}: {
  onClose: () => void;
  onChanged?: () => void;
  extAccounts?: ExternalAccount[];
}) {
  const { t } = useI18n();
  const userEmail = useAuthStore((s) => s.user?.email ?? "");
  const dlg = useDragResize({ minW: 720, minH: 420 });
  useModalBack(onClose);

  const [account, setAccount] = useState("local");
  const [groups, setGroups] = useState<LabelGroup[]>([]);
  const [labels, setLabels] = useState<MailLabel[]>([]);
  const [selGroup, setSelGroup] = useState<number>(UNGROUPED_PLACEHOLDER);
  // 行内编辑:{kind, id} 为 null 时无编辑中项;id 为 0 表示新建行
  const [editing, setEditing] = useState<{ kind: "group" | "label"; id: number } | null>(null);
  const [draft, setDraft] = useState("");
  const [colorFor, setColorFor] = useState(0); // 打开色板的标签 id
  const [confirmGroup, setConfirmGroup] = useState<LabelGroup | null>(null);
  const dragRef = useRef<{ kind: "group" | "label"; id: number } | null>(null);
  const accountID = accountIDFromKey(account);

  const load = useCallback(async () => {
    const [gs, ls] = await Promise.all([
      api.get<LabelGroup[]>(`/label-groups?account_id=${accountID}`),
      api.get<MailLabel[]>(`/labels?account_id=${accountID}`),
    ]);
    setGroups(gs ?? []);
    setLabels(ls ?? []);
  }, [accountID]);

  useEffect(() => {
    load().catch(() => toast(t("settings.load_err")));
  }, [load]);

  // 首次加载后默认选中第一个非「未分组」的分组(只有未分组时留在未分组)
  useEffect(() => {
    if (groups.length > 0 && selGroup === UNGROUPED_PLACEHOLDER) {
      const firstReal = groups.find((g) => g.name !== "未分组");
      setSelGroup(firstReal?.id ?? groups[0].id);
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [groups]);

  // 切换账号时重置选中分组
  useEffect(() => {
    setSelGroup(UNGROUPED_PLACEHOLDER);
    setEditing(null);
    setDraft("");
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [account]);

  // 任一变更后重载并通知外层刷新侧栏
  async function refresh() {
    await load();
    onChanged?.();
  }

  function fail(e: unknown) {
    toast(e instanceof Error ? e.message : t("settings.save_failed"));
  }

  function startEdit(kind: "group" | "label", id: number, value: string) {
    setEditing({ kind, id });
    setDraft(value);
  }

  // 提交行内编辑:id 为 0 走新建,否则重命名
  async function submitEdit() {
    if (!editing) return;
    const name = draft.trim();
    const { kind, id } = editing;
    setEditing(null);
    setDraft("");
    if (!name) return;
    try {
      if (kind === "group") {
        if (id === 0) {
          const g = await api.post<LabelGroup>("/label-groups", { name, account_id: accountID });
          setSelGroup(g.id);
        } else {
          await api.patch(`/label-groups/${id}`, { name, account_id: accountID });
        }
      } else if (id === 0) {
        await api.post("/labels", {
          name,
          account_id: accountID,
          group_id: selGroup,
          color: LABEL_COLORS[labels.length % LABEL_COLORS.length],
        });
      } else {
        await api.patch(`/labels/${id}`, { name, account_id: accountID });
      }
      await refresh();
    } catch (e) {
      fail(e);
    }
  }

  async function toggleGroupVisible(g: LabelGroup) {
    try {
      await api.patch(`/label-groups/${g.id}`, { is_visible: !g.is_visible, account_id: accountID });
      await refresh();
    } catch (e) {
      fail(e);
    }
  }

  async function toggleLabelVisible(l: MailLabel) {
    try {
      await api.patch(`/labels/${l.id}`, { is_visible: !(l.is_visible ?? true), account_id: accountID });
      await refresh();
    } catch (e) {
      fail(e);
    }
  }

  async function setLabelColor(l: MailLabel, color: string) {
    setColorFor(0);
    try {
      await api.patch(`/labels/${l.id}`, { color, account_id: accountID });
      await refresh();
    } catch (e) {
      fail(e);
    }
  }

  async function removeLabel(l: MailLabel) {
    try {
      await api.del(`/labels/${l.id}?account_id=${accountID}`);
      await refresh();
    } catch (e) {
      fail(e);
    }
  }

  async function removeGroup(g: LabelGroup) {
    if (g.name === "未分组") {
      toast(t("tagmgr.cannot_delete_ungrouped"));
      return;
    }
    try {
      await api.del(`/label-groups/${g.id}?account_id=${accountID}`);
      if (selGroup === g.id) setSelGroup(UNGROUPED_PLACEHOLDER);
      await refresh();
    } catch (e) {
      fail(e);
    }
  }

  const groupLabels = labels.filter((l) => l.group_id === selGroup);
  const accounts: { key: string; label: string; icon: React.ReactNode }[] = [
    { key: "local", label: userEmail || "local", icon: <MailIcon className="size-3.5 shrink-0 text-ink-400" /> },
    ...(extAccounts ?? []).map((a) => ({
      key: `ext:${a.id}`,
      label: externalDisplayName(a),
      icon: <Globe className="size-3.5 shrink-0 text-ink-400" />,
    })),
  ];

  // 拖拽落位:把 dragged 移到 target 之前,提交新顺序
  async function dropOn(kind: "group" | "label", targetId: number) {
    const src = dragRef.current;
    dragRef.current = null;
    if (!src || src.kind !== kind || src.id === targetId) return;
    if (kind === "group") {
      const ids = groups.map((g) => g.id).filter((id) => id !== src.id);
      const at = ids.indexOf(targetId);
      ids.splice(at < 0 ? ids.length : at, 0, src.id);
      const prev = groups;
      setGroups(ids.map((id) => groups.find((g) => g.id === id)!).filter(Boolean));
      try {
        await api.post("/label-groups/reorder", { ids, account_id: accountID });
        await refresh();
      } catch (e) {
        setGroups(prev); // 失败回滚到原顺序
        fail(e);
      }
      return;
    }
    const ids = groupLabels.map((l) => l.id).filter((id) => id !== src.id);
    const at = ids.indexOf(targetId);
    ids.splice(at < 0 ? ids.length : at, 0, src.id);
    try {
      await api.post("/labels/reorder", { ids, group_id: selGroup, account_id: accountID });
      await refresh();
    } catch (e) {
      fail(e);
    }
  }

  // 行内输入框(重命名/新建共用)。用函数返回元素而非子组件,避免每次渲染重建组件类型导致输入框失焦
  function editInput() {
    return (
      <input
        value={draft}
        autoFocus
        onChange={(e) => setDraft(e.target.value)}
        onBlur={submitEdit}
        onKeyDown={(e) => {
          if (e.key === "Enter") submitEdit();
          if (e.key === "Escape") {
            setEditing(null);
            setDraft("");
          }
        }}
        placeholder={t("tagmgr.name_ph")}
        className="min-w-0 flex-1 rounded border border-accent-500 bg-ink-900 px-1.5 py-0.5 text-xs text-ink-100 outline-none"
      />
    );
  }

  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/50 p-6">
      <div
        ref={dlg.ref}
        className="relative flex h-[560px] w-full max-w-4xl flex-col overflow-hidden rounded-card border border-ink-700 bg-ink-900 shadow-lg"
        style={dlg.style}
      >
        {/* 标题栏(可拖动) */}
        <div
          {...dlg.handleProps}
          className={cn(dlg.handleProps.className, "flex h-11 shrink-0 items-center justify-between border-b border-ink-700 px-4")}
        >
          <span className="text-sm font-semibold text-ink-100">{t("tagmgr.title")}</span>
          <button onClick={onClose} className="rounded-lg p-1.5 text-ink-400 hover:bg-ink-850 hover:text-ink-100 cursor-pointer">
            <X className="size-4" />
          </button>
        </div>

        {/* 三栏主体 */}
        <div className="flex flex-1 overflow-hidden p-5">
          <div className="flex flex-1 overflow-hidden rounded-card border border-ink-700">
            {/* 左:账户列 */}
            <div className="w-52 shrink-0 space-y-0.5 overflow-y-auto border-r border-ink-700 p-2">
              {accounts.map((a) => (
                <button
                  key={a.key}
                  onClick={() => setAccount(a.key)}
                  className={cn(
                    "flex w-full items-center gap-2 rounded-lg px-2.5 py-2 text-xs transition-colors cursor-pointer",
                    account === a.key ? "bg-ink-800 font-medium text-ink-100" : "text-ink-300 hover:bg-ink-850 hover:text-ink-100"
                  )}
                >
                  {a.icon}
                  <span className="min-w-0 flex-1 truncate text-left">{a.label}</span>
                </button>
              ))}
            </div>

            {/* 中:标签组 */}
            <div className="flex w-56 shrink-0 flex-col border-r border-ink-700">
              <div className="border-b border-ink-700 px-3 py-2 text-xs text-ink-400">{t("tagmgr.groups")}</div>
              <div className="flex-1 space-y-0.5 overflow-y-auto p-2">
                {groups.map((g) => (
                  <div
                    key={g.id}
                    draggable
                    onDragStart={() => (dragRef.current = { kind: "group", id: g.id })}
                    onDragOver={(e) => e.preventDefault()}
                    onDrop={() => dropOn("group", g.id)}
                    onClick={() => setSelGroup(g.id)}
                    onDoubleClick={() => startEdit("group", g.id, g.name)}
                    className={cn(
                      "group flex items-center gap-1.5 rounded-lg px-2 py-1.5 text-xs transition-colors cursor-pointer",
                      selGroup === g.id ? "bg-ink-800 font-medium text-ink-100" : "text-ink-300 hover:bg-ink-850 hover:text-ink-100"
                    )}
                  >
                    <GripVertical className="size-3.5 shrink-0 cursor-grab text-ink-600" />
                    {editing?.kind === "group" && editing.id === g.id ? (
                      editInput()
                    ) : (
                      <span className="min-w-0 flex-1 truncate text-left">{g.name}</span>
                    )}
                    <span className="text-[10px] text-ink-500">
                      {labels.filter((l) => l.group_id === g.id).length}
                    </span>
                    <button
                      onClick={(e) => {
                        e.stopPropagation();
                        void toggleGroupVisible(g);
                      }}
                      title={g.is_visible ? t("tagmgr.hide") : t("tagmgr.show")}
                      className="shrink-0 cursor-pointer rounded p-0.5 text-ink-400 hover:text-ink-100"
                    >
                      {g.is_visible ? <Eye className="size-3.5" /> : <EyeOff className="size-3.5" />}
                    </button>
                    <button
                      onClick={(e) => {
                        e.stopPropagation();
                        setConfirmGroup(g);
                      }}
                      title={t("tagmgr.delete_group")}
                      className="hidden shrink-0 cursor-pointer rounded p-0.5 text-ink-400 hover:text-danger group-hover:block"
                    >
                      <Minus className="size-3.5" />
                    </button>
                  </div>
                ))}
                {editing?.kind === "group" && editing.id === 0 ? (
                  <div className="flex items-center gap-1.5 px-2 py-1.5">
                    <span className="w-3.5" />
                    {editInput()}
                  </div>
                ) : (
                  <button
                    onClick={() => startEdit("group", 0, "")}
                    className="flex w-full items-center gap-2 rounded-lg border-t border-ink-700 px-2 py-2 text-xs text-ink-400 transition-colors hover:text-ink-100 cursor-pointer"
                  >
                    <Plus className="size-3.5" />
                    <span className="flex-1 text-left">{t("tagmgr.new_group")}</span>
                  </button>
                )}
              </div>
            </div>

            {/* 右:当前分组下的标签 */}
            <div className="flex min-w-0 flex-1 flex-col">
              <div className="border-b border-ink-700 px-3 py-2 text-xs text-ink-400">{t("tagmgr.labels")}</div>
              <div className="flex-1 space-y-0.5 overflow-y-auto p-2">
                {groupLabels.length === 0 && (
                  <p className="px-2 py-6 text-center text-[11px] text-ink-500">{t("tagmgr.empty_labels")}</p>
                )}
                {groupLabels.map((l) => (
                  <div
                    key={l.id}
                    draggable
                    onDragStart={() => (dragRef.current = { kind: "label", id: l.id })}
                    onDragOver={(e) => e.preventDefault()}
                    onDrop={() => dropOn("label", l.id)}
                    onDoubleClick={() => startEdit("label", l.id, l.name)}
                    className="group relative flex items-center gap-2 rounded-lg px-2 py-1.5 text-xs text-ink-200 transition-colors hover:bg-ink-850"
                  >
                    <GripVertical className="size-3.5 shrink-0 cursor-grab text-ink-600" />
                    <button
                      onClick={() => setColorFor(colorFor === l.id ? 0 : l.id)}
                      title={t("tagmgr.color")}
                      className="size-4 shrink-0 cursor-pointer rounded"
                      style={{ backgroundColor: l.color }}
                    />
                    {editing?.kind === "label" && editing.id === l.id ? (
                      editInput()
                    ) : (
                      <span className="min-w-0 flex-1 truncate">{l.name}</span>
                    )}
                    {(l.mail_count ?? 0) > 0 && <span className="shrink-0 text-[10px] text-ink-500">{l.mail_count}</span>}
                    <button
                      onClick={() => void toggleLabelVisible(l)}
                      title={(l.is_visible ?? true) ? t("tagmgr.hide") : t("tagmgr.show")}
                      className="shrink-0 cursor-pointer rounded p-0.5 text-ink-400 hover:text-ink-100"
                    >
                      {(l.is_visible ?? true) ? <Eye className="size-3.5" /> : <EyeOff className="size-3.5" />}
                    </button>
                    <button
                      onClick={() => void removeLabel(l)}
                      title={t("tagmgr.delete_label")}
                      className="hidden shrink-0 cursor-pointer rounded p-0.5 text-ink-400 hover:text-danger group-hover:block"
                    >
                      <Minus className="size-3.5" />
                    </button>
                    {colorFor === l.id && (
                      <>
                        <div className="fixed inset-0 z-40" onClick={() => setColorFor(0)} />
                        <div className="absolute left-8 top-full z-50 mt-1 flex w-40 flex-wrap gap-1.5 rounded-[10px] border border-ink-700 bg-ink-900 p-2 shadow-lg">
                          {LABEL_COLORS.map((c) => (
                            <button
                              key={c}
                              onClick={() => void setLabelColor(l, c)}
                              className="size-5 cursor-pointer rounded border border-ink-700"
                              style={{ backgroundColor: c }}
                            />
                          ))}
                        </div>
                      </>
                    )}
                  </div>
                ))}
                {editing?.kind === "label" && editing.id === 0 ? (
                  <div className="flex items-center gap-2 px-2 py-1.5">
                    <span className="w-3.5" />
                    {editInput()}
                  </div>
                ) : (
                  <button
                    onClick={() => startEdit("label", 0, "")}
                    className="flex w-full items-center gap-2 rounded-lg border-t border-ink-700 px-2 py-2 text-xs text-ink-400 transition-colors hover:text-ink-100 cursor-pointer"
                  >
                    <Plus className="size-3.5" />
                    <span className="flex-1 text-left">{t("tagmgr.new_label")}</span>
                  </button>
                )}
              </div>
            </div>
          </div>
        </div>

        {/* 底部:完成 */}
        <div className="flex shrink-0 justify-end border-t border-ink-700 px-5 py-3">
          <Button size="sm" onClick={onClose}>{t("tagmgr.done")}</Button>
        </div>

        {dlg.handles}
      </div>

      {confirmGroup && (
        <ConfirmModal
          title={`${t("tagmgr.delete_group")} ${confirmGroup.name}?`}
          message={t("tagmgr.delete_group_confirm")}
          confirmLabel={t("common.confirm")}
          cancelLabel={t("common.cancel")}
          onConfirm={() => void removeGroup(confirmGroup)}
          onClose={() => setConfirmGroup(null)}
        />
      )}
    </div>
  );
}
