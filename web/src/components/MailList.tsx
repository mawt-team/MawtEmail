import { useMemo, useRef, useState } from "react";
import { useVirtualizer } from "@tanstack/react-virtual";
import {
  Inbox,
  Star,
  Pin,
  Trash2,
  MailOpen,
  MailCheck,
  FolderInput,
  X,
  CheckSquare,
  Flag,
  CheckCheck,
  ChevronsDownUp,
  ChevronsUpDown,
  ChevronRight,
  MoreHorizontal,
} from "lucide-react";
import { cn, Avatar, EmptyState, Modal, Textarea, Button } from "@/components/ui";
import type { Mail, BatchAction, MailLabel } from "@/api/client";
import { useI18n } from "@/i18n";

// 右键菜单动作(对标网易邮件右键菜单全量)
export type MailAction =
  | "reply" | "reply_all" | "forward" | "forward_attach"
  | "read" | "unread" | "star" | "unstar" | "important" | "unimportant" | "pin" | "unpin"
  | "archive" | "spam" | "trash" | "task" | "export_eml"
  | "delete_all" | "print" | "view_source" | "open_automation" | "filter_account"
  | "add_note" | "view_correspondence" | "reject"
  | "auto_move_from" | "auto_move_subject"
  | "aggregate_from" | "aggregate_subject" | "aggregate_rules"
  | "automation_auto_tag_from" | "automation_auto_tag_subject"
  | "automation_auto_move_from" | "automation_auto_move_subject"
  | "snooze_1h" | "snooze_tonight" | "snooze_tomorrow" | "snooze_nextweek" | "snooze_clear"
  | `move:${string}` | `label:${number}` | `autotag_from:${number}` | `autotag_subject:${number}`;

// 时间格式化:今天显示时分,今年显示月日,更早显示完整日期(locale 跟随界面语言)
export function formatTime(ts: number): string {
  let locale = "zh-CN";
  try {
    if (localStorage.getItem("mawt.lang") === "en") locale = "en-US";
  } catch { /* 忽略 */ }
  const d = new Date(ts * 1000);
  const now = new Date();
  const sameDay = d.toDateString() === now.toDateString();
  const sameYear = d.getFullYear() === now.getFullYear();
  if (sameDay) return d.toLocaleTimeString(locale, { hour: "2-digit", minute: "2-digit" });
  if (sameYear) return d.toLocaleDateString(locale, { month: "numeric", day: "numeric" });
  return d.toLocaleDateString(locale, { year: "numeric", month: "numeric", day: "numeric" });
}

// 批量移动可选的内置文件夹(自定义文件夹由 customFolders prop 追加)
const MOVE_TARGETS = ["inbox", "sent", "trash", "drafts", "spam", "archive"];

export default function MailList({
  mails,
  selectedId,
  onSelect,
  loading,
  hasMore,
  onLoadMore,
  selection,
  onToggleSelect,
  onClearSelection,
  onBatch,
  onWithdraw,
  folder,
  customFolders,
  onSelectAll,
  density,
  onMailAction,
  onMarkAllRead,
  labels,
  accountName,
}: {
  mails: Mail[];
  selectedId: number | null;
  onSelect: (id: number) => void;
  loading?: boolean;
  hasMore?: boolean;
  onLoadMore?: () => void;
  selection?: Set<number>;
  onToggleSelect?: (id: number) => void;
  onClearSelection?: () => void;
  onBatch?: (action: BatchAction, folder?: string) => void;
  onWithdraw?: (outboxId: number) => void;
  folder?: string;
  customFolders?: string[];
  onSelectAll?: (ids: number[]) => void;
  density?: string; // compact/comfortable(设置中心列表密度)
  onMailAction?: (mail: Mail, action: MailAction, data?: string) => void;
  onMarkAllRead?: (ids: number[]) => void;
  labels?: MailLabel[]; // 右键「添加标签/自动打标签」子菜单用
  accountName?: (m: Mail) => string; // 按账户分组(G22):返回组头名称,缺省=不分组
}) {
  // 滚动到底部时加载更多(无限滚动)
  function onScroll(e: React.UIEvent<HTMLDivElement>) {
    if (!hasMore || !onLoadMore) return;
    const el = e.currentTarget;
    if (el.scrollTop + el.clientHeight >= el.scrollHeight - 80) {
      onLoadMore();
    }
  }

  // 会话分组:按 thread_id 聚合,组内默认只显示最新一封,点击展开
  const [expandedThreads, setExpandedThreads] = useState<Set<number>>(new Set());
  const threads = useThreadGroups(mails);

  function toggleThread(tid: number) {
    setExpandedThreads((prev) => {
      const next = new Set(prev);
      if (next.has(tid)) {
        next.delete(tid);
      } else {
        next.add(tid);
      }
      return next;
    });
  }

  const selecting = !!selection && !!onToggleSelect;
  // 移动目标:内置文件夹 + 自定义文件夹
  const moveTargets = useMemo(
    () => [...MOVE_TARGETS, ...(customFolders ?? [])],
    [customFolders]
  );

  // 扁平行列表:每个会话组一行(展开时子邮件各占一行),供虚拟列表渲染;
  // accountName 提供时按账户插入组头行(G22 按邮箱备注名分组)
  const rows = useMemo(() => {
    const out: Row[] = [];
    let lastAcc: string | null = null;
    for (const g of threads) {
      const latest = g.mails[0];
      const expanded = expandedThreads.has(g.threadId);
      if (accountName) {
        const acc = accountName(latest);
        if (acc !== lastAcc) {
          out.push({ key: `h${acc}-${g.threadId}`, mail: latest, header: acc });
          lastAcc = acc;
        }
      }
      out.push({
        key: `t${g.threadId}`,
        mail: latest,
        threadCount: g.size,
        expanded,
        onToggleThread: g.size > 1 ? () => toggleThread(g.threadId) : undefined,
      });
      if (expanded) {
        for (const m of g.mails.slice(1)) {
          out.push({ key: `m${m.id}`, mail: m, indent: true });
        }
      }
    }
    return out;
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [threads, expandedThreads, accountName]);

  const listRef = useRef<HTMLDivElement>(null);
  const virtualizer = useVirtualizer({
    count: rows.length,
    getScrollElement: () => listRef.current,
    estimateSize: () => 70,
    overscan: 8,
  });
  const { t } = useI18n();

  // 右键菜单状态(点击空白处关闭)
  const [ctxMenu, setCtxMenu] = useState<{ x: number; y: number; mail: Mail } | null>(null);
  // 右键子菜单展开项
  const [ctxSub, setCtxSub] = useState<"" | "snooze" | "move" | "moreRF" | "labels" | "labelsOther" | "autotagFrom" | "autotagSubject" | "aggregate" | "automation" | "more">("");
  // 邮件备注编辑器
  const [noteEditor, setNoteEditor] = useState<{ mail: Mail; note: string } | null>(null);

  // 标签分组(右键添加标签子菜单:默认分组 + 其他)
  const labelGroups = useMemo(
    () => Array.from(new Set((labels ?? []).map((l) => l.group ?? "").filter((g) => g !== ""))),
    [labels]
  );
  const defaultGroup = labelGroups[0] ?? "";

  // 全部展开/折叠会话
  const expandAll = () =>
    setExpandedThreads((prev) => {
      const next = new Set(prev);
      threads.forEach((g) => {
        if (g.size > 1) next.add(g.threadId);
      });
      return next;
    });
  const collapseAll = () => setExpandedThreads(new Set());
  const hasThreads = rows.some((r) => (r.threadCount ?? 0) > 1);

  // 右键菜单项(分组:会话/标记/待办/移动/删除,对标网易)
  function ctxItem(label: string, action: MailAction, danger = false) {
    return (
      <button
        key={action}
        onClick={() => {
          if (!ctxMenu) return;
          if (action === "add_note") {
            setNoteEditor({ mail: ctxMenu.mail, note: ctxMenu.mail.note ?? "" });
          } else {
            onMailAction?.(ctxMenu.mail, action);
          }
          setCtxMenu(null);
        }}
        className={cn(
          "block w-full px-3 py-1.5 text-left text-xs hover:bg-ink-850 cursor-pointer",
          danger ? "text-danger" : "text-ink-200"
        )}
      >
        {label}
      </button>
    );
  }

  // 右键子菜单父项(悬停展开)
  function ctxParent(label: string, sub: string) {
    return (
      <button
        onMouseEnter={() => setCtxSub(sub as never)}
        className="flex w-full items-center gap-1.5 px-3 py-1.5 text-left text-xs text-ink-200 hover:bg-ink-850 cursor-pointer"
      >
        <span className="flex-1 truncate">{label}</span>
        <ChevronRight className="size-3 text-ink-500" />
      </button>
    );
  }

  // 子菜单容器
  function subWrap(children: React.ReactNode) {
    return (
      <div className="absolute left-full top-0 ml-0.5 max-h-72 w-44 overflow-y-auto rounded-lg border border-ink-700 bg-ink-900 py-1 shadow-xl">
        {children}
      </div>
    );
  }

  // 标签子菜单项(带色点)
  function ctxLabelItem(l: MailLabel, action: MailAction) {
    return (
      <button
        key={action}
        onClick={() => {
          if (ctxMenu) onMailAction?.(ctxMenu.mail, action);
          setCtxMenu(null);
        }}
        className="flex w-full items-center gap-1.5 px-3 py-1.5 text-left text-xs text-ink-200 hover:bg-ink-850 cursor-pointer"
      >
        <span className="size-2 shrink-0 rounded-full" style={{ backgroundColor: l.color }} />
        <span className="truncate">{l.name}</span>
      </button>
    );
  }

  if (loading && mails.length === 0) {
    return (
      <div className="flex h-full items-center justify-center">
        <div className="size-6 animate-spin rounded-full border-2 border-ink-600 border-t-accent-500" />
      </div>
    );
  }
  if (mails.length === 0) {
    return (
      <EmptyState
        icon={<Inbox className="size-10" />}
        title={folder === "inbox" ? t("list.empty") : t("list.empty_other")}
        hint={folder === "inbox" ? t("list.empty_hint") : ""}
      />
    );
  }

  return (
    <div className="flex h-full flex-col">
      {/* 线程批量操作条:存在会话组时显示(全部展开/折叠/全部已读) */}
      {hasThreads && (
        <div className="flex items-center gap-1 border-b border-ink-700 bg-ink-850 px-3 py-1">
          <button
            onClick={expandAll}
            title={t("list.expand_all")}
            className="rounded p-1 text-ink-400 hover:text-ink-100 cursor-pointer"
          >
            <ChevronsDownUp className="size-3.5" />
          </button>
          <button
            onClick={collapseAll}
            title={t("list.collapse_all")}
            className="rounded p-1 text-ink-400 hover:text-ink-100 cursor-pointer"
          >
            <ChevronsUpDown className="size-3.5" />
          </button>
          <span className="flex-1" />
          <button
            onClick={() => onMarkAllRead?.(rows.map((r) => r.mail.id))}
            title={t("list.read_all")}
            className="flex items-center gap-1 rounded p-1 text-[10px] text-ink-400 hover:text-ink-100 cursor-pointer"
          >
            <CheckCheck className="size-3.5" /> {t("list.read_all")}
          </button>
        </div>
      )}

      {/* 批量操作栏:有选中项时显示 */}
      {selecting && selection.size > 0 && (
        <div className="flex items-center gap-1.5 border-b border-ink-700 bg-ink-850 px-3 py-2">
          <span className="mr-1 shrink-0 text-xs font-medium text-accent-400">
            {t("list.selected").replace("{n}", String(selection.size))}
          </span>
          <button
            onClick={() => {
              const ids = rows.map((r) => r.mail.id);
              onSelectAll?.(ids);
            }}
            className="rounded px-2 py-1 text-[10px] text-ink-300 hover:bg-ink-800 hover:text-ink-100 cursor-pointer"
            title={t("list.select_all")}
          >
            {t("list.select_all")}
          </button>
          <BatchButton title={t("list.delete")} onClick={() => onBatch?.("delete")}>
            <Trash2 className="size-3.5" />
          </BatchButton>
          <BatchButton title={t("list.read")} onClick={() => onBatch?.("read")}>
            <MailOpen className="size-3.5" />
          </BatchButton>
          <BatchButton title={t("list.unread")} onClick={() => onBatch?.("unread")}>
            <MailCheck className="size-3.5" />
          </BatchButton>
          <BatchButton title={t("list.star")} onClick={() => onBatch?.("star")}>
            <Star className="size-3.5" />
          </BatchButton>
          <BatchButton title={t("list.unstar")} onClick={() => onBatch?.("unstar")}>
            <Star className="size-3.5 fill-none opacity-60" />
          </BatchButton>
          {/* 移动:下拉选择目标文件夹(「所有已发送」虚拟视图为只读聚合,不提供移动) */}
          {folder !== "all_sent" && (
            <div className="relative group">
              <BatchButton title={t("list.move")}>
                <FolderInput className="size-3.5" />
              </BatchButton>
              <div className="absolute left-0 top-full z-20 mt-1 hidden min-w-28 rounded-lg border border-ink-700 bg-ink-900 py-1 shadow-lg group-hover:block group-focus-within:block">
                {moveTargets.filter((f) => f !== mails[0]?.folder).map((f) => (
                  <button
                    key={f}
                    onClick={() => onBatch?.("move", f)}
                    className="block w-full px-3 py-1.5 text-left text-xs text-ink-200 hover:bg-ink-850 cursor-pointer"
                  >
                    {FOLDER_LABEL_KEYS[f] ? t(FOLDER_LABEL_KEYS[f]) : f}
                  </button>
                ))}
              </div>
            </div>
          )}
          <div className="flex-1" />
          <button
            onClick={onClearSelection}
            className="rounded p-1.5 text-ink-400 hover:bg-ink-850 hover:text-ink-100 cursor-pointer"
            title={t("list.clear_select")}
          >
            <X className="size-3.5" />
          </button>
        </div>
      )}

      {/* 虚拟列表:按估算行高窗口化渲染,保留触底加载 */}
      <div ref={listRef} className="h-full overflow-y-auto p-2" onScroll={onScroll}>
        <div style={{ height: virtualizer.getTotalSize(), position: "relative" }}>
          {virtualizer.getVirtualItems().map((vi) => {
            const row = rows[vi.index];
            return (
              <div
                key={row.key}
                style={{
                  position: "absolute",
                  top: 0,
                  left: 0,
                  width: "100%",
                  transform: `translateY(${vi.start}px)`,
                }}
              >
                {row.header !== undefined ? (
                  <div className="px-2 py-0.5 text-[11px] font-semibold uppercase tracking-wide text-ink-500">{row.header}</div>
                ) : (
                <MailRow
                  mail={row.mail}
                  selected={selectedId === row.mail.id}
                  onSelect={onSelect}
                  selectedInBatch={selection?.has(row.mail.id) ?? false}
                  prevSelected={vi.index > 0 && selection ? selection.has(rows[vi.index - 1].mail.id) : false}
                  nextSelected={vi.index < rows.length - 1 && selection ? selection.has(rows[vi.index + 1].mail.id) : false}
                  hasSelection={(selection?.size ?? 0) > 0}
                  onToggleSelect={onToggleSelect}
                  onToggleThread={row.onToggleThread}
                  threadCount={row.threadCount}
                  expanded={row.expanded}
                  indent={row.indent}
                  onWithdraw={onWithdraw}
                  density={density}
                  onMailAction={onMailAction}
                  onContextMenu={(mail, x, y) => {
                    setCtxMenu({ x, y, mail });
                    setCtxSub("");
                  }}
                />
                )}
              </div>
            );
          })}
        </div>
        {hasMore && (
          <div className="flex justify-center py-3">
            <div className="size-5 animate-spin rounded-full border-2 border-ink-600 border-t-accent-500" />
          </div>
        )}
      </div>

      {/* 右键菜单(参考网易邮件右键菜单:回复/标记/待办/移动/删除) */}
      {ctxMenu && (
        <>
          <div
            className="fixed inset-0 z-40"
            onClick={() => { setCtxMenu(null); setCtxSub(""); }}
            onContextMenu={(e) => { e.preventDefault(); setCtxMenu(null); }}
          />
          <div
            className="fixed z-50 w-48 rounded-lg border border-ink-700 bg-ink-900 py-1 shadow-xl"
            style={{ left: Math.min(ctxMenu.x, window.innerWidth - 200), top: Math.min(ctxMenu.y, window.innerHeight - 480) }}
            onMouseLeave={() => setCtxSub("")}
          >
            {ctxItem(t("view.reply"), "reply")}
            {ctxItem(t("view.reply_all"), "reply_all")}
            {ctxItem(t("view.forward"), "forward")}
            {/* 更多回复/转发子菜单(I29) */}
            <div className="relative">
              {ctxParent(t("view.more_rf"), "moreRF")}
              {ctxSub === "moreRF" &&
                subWrap(
                  <>
                    {ctxItem(t("view.forward_attach"), "forward_attach")}
                    {ctxItem(t("view.reply"), "reply")}
                    {ctxItem(t("view.reply_all"), "reply_all")}
                    {ctxItem(t("view.forward"), "forward")}
                  </>
                )}
            </div>
            <div className="my-1 border-t border-ink-700" />
            {/* 标为待办(I30):创建置顶待办 */}
            {ctxItem(t("view.mark_task"), "task")}
            {/* 标为定时待办(I30):稍后提醒时间子菜单 */}
            <div className="relative">
              {ctxParent(t("view.mark_task_timed"), "snooze")}
              {ctxSub === "snooze" &&
                subWrap(
                  <>
                    {ctxItem(t("view.snooze_1h"), "snooze_1h")}
                    {ctxItem(t("view.snooze_tonight"), "snooze_tonight")}
                    {ctxItem(t("view.snooze_tomorrow"), "snooze_tomorrow")}
                    {ctxItem(t("view.snooze_nextweek"), "snooze_nextweek")}
                    {ctxMenu.mail.snooze_until && ctxItem(t("view.snooze_clear"), "snooze_clear")}
                  </>
                )}
            </div>
            {/* 添加标签子菜单(I31):默认分组 + 其他标签 */}
            {defaultGroup && (
              <div className="relative">
                {ctxParent(t("view.add_label_group").replace("{g}", defaultGroup), "labels")}
                {ctxSub === "labels" &&
                  subWrap(
                    <>
                      {(labels ?? [])
                        .filter((l) => (l.group ?? "") === defaultGroup)
                        .map((l) => ctxLabelItem(l, `label:${l.id}` as MailAction))}
                    </>
                  )}
              </div>
            )}
            <div className="relative">
              {ctxParent(defaultGroup ? t("view.add_label_other") : t("view.add_label"), "labelsOther")}
              {ctxSub === "labelsOther" &&
                subWrap(<>{(labels ?? []).map((l) => ctxLabelItem(l, `label:${l.id}` as MailAction))}</>)}
            </div>
            {/* 自动打标签快捷规则(I32):复用过滤规则后端 */}
            <div className="relative">
              {ctxParent(t("view.auto_tag_from").replace("{s}", ctxMenu.mail.from.split("@")[0]), "autotagFrom")}
              {ctxSub === "autotagFrom" &&
                subWrap(<>{(labels ?? []).map((l) => ctxLabelItem(l, `autotag_from:${l.id}` as MailAction))}</>)}
            </div>
            <div className="relative">
              {ctxParent(t("view.auto_tag_subject"), "autotagSubject")}
              {ctxSub === "autotagSubject" &&
                subWrap(<>{(labels ?? []).map((l) => ctxLabelItem(l, `autotag_subject:${l.id}` as MailAction))}</>)}
            </div>
            {/* 按此账号筛选:聚合视图下快速过滤当前邮件所属账号 */}
            {ctxItem(t("view.filter_by_account"), "filter_account")}
            {ctxItem(t("view.view_correspondence"), "view_correspondence")}
            <div className="my-1 border-t border-ink-700" />
            {ctxItem(ctxMenu.mail.note ? t("view.edit_note") : t("view.add_note"), "add_note")}
            {ctxItem(ctxMenu.mail.important ? t("view.unimportant") : t("view.important"), ctxMenu.mail.important ? "unimportant" : "important")}
            {ctxItem(
              ctxMenu.mail.is_read ? t("list.unread") : t("list.read"),
              ctxMenu.mail.is_read ? "unread" : "read"
            )}
            {ctxItem(t("list.archive"), "archive")}
            {/* 移动至子菜单 */}
            <div className="relative">
              {ctxParent(t("list.move_to"), "move")}
              {ctxSub === "move" &&
                subWrap(
                  <>
                    {ctxItem(t("view.auto_move_from").replace("{s}", ctxMenu.mail.from.split("@")[0]), "auto_move_from")}
                    {ctxItem(t("view.auto_move_subject"), "auto_move_subject")}
                    <div className="my-1 border-t border-ink-700" />
                    {[...MOVE_TARGETS, ...(customFolders ?? [])]
                      .filter((f) => f !== ctxMenu.mail.folder)
                      .map((f) =>
                        ctxItem(FOLDER_LABEL_KEYS[f] ? t(FOLDER_LABEL_KEYS[f]) : f, `move:${f}`)
                      )}
                  </>
                )}
            </div>
            {/* 聚合子菜单(I33):会话展开/折叠 + 聚合规则快捷创建 */}
            <div className="relative">
              {ctxParent(t("view.aggregate"), "aggregate")}
              {ctxSub === "aggregate" &&
                subWrap(
                  <>
                    {ctxItem(t("view.aggregate_from").replace("{s}", ctxMenu.mail.from.split("@")[0]), "aggregate_from")}
                    {ctxItem(t("view.aggregate_subject"), "aggregate_subject")}
                    <div className="my-1 border-t border-ink-700" />
                    <button onClick={() => { expandAll(); setCtxMenu(null); }} className="block w-full px-3 py-1.5 text-left text-xs text-ink-200 hover:bg-ink-850 cursor-pointer">{t("list.expand_all")}</button>
                    <button onClick={() => { collapseAll(); setCtxMenu(null); }} className="block w-full px-3 py-1.5 text-left text-xs text-ink-200 hover:bg-ink-850 cursor-pointer">{t("list.collapse_all")}</button>
                    {ctxItem(t("view.aggregate_rules"), "aggregate_rules")}
                  </>
                )}
            </div>
            {/* 自动化子菜单(I34):快捷规则 + 设置入口 */}
            <div className="relative">
              {ctxParent(t("view.automation"), "automation")}
              {ctxSub === "automation" &&
                subWrap(
                  <>
                    {ctxItem(t("view.automation_auto_tag_from").replace("{s}", ctxMenu.mail.from.split("@")[0]), "automation_auto_tag_from")}
                    {ctxItem(t("view.automation_auto_tag_subject"), "automation_auto_tag_subject")}
                    {ctxItem(t("view.automation_auto_move_from").replace("{s}", ctxMenu.mail.from.split("@")[0]), "automation_auto_move_from")}
                    {ctxItem(t("view.automation_auto_move_subject"), "automation_auto_move_subject")}
                    <div className="my-1 border-t border-ink-700" />
                    {ctxItem(t("view.auto_settings"), "open_automation")}
                  </>
                )}
            </div>
            <div className="my-1 border-t border-ink-700" />
            {ctxMenu.mail.folder !== "spam" && ctxItem(t("view.reject_sender"), "reject", true)}
            {/* 全部删除(I35):删除当前视图全部邮件 */}
            {ctxItem(t("list.delete_all"), "delete_all", true)}
            {ctxMenu.mail.folder !== "spam" && ctxItem(t("view.report_spam"), "spam")}
            {ctxItem(t("view.export"), "export_eml")}
            {/* 更多操作子菜单(I36):收纳低频操作 */}
            <div className="relative">
              {ctxParent(t("view.more_actions"), "more")}
              {ctxSub === "more" &&
                subWrap(
                  <>
                    {ctxItem(ctxMenu.mail.starred ? t("list.unstar") : t("list.star"), ctxMenu.mail.starred ? "unstar" : "star")}
                    {ctxItem(ctxMenu.mail.pinned ? t("view.unpin") : t("view.pin"), ctxMenu.mail.pinned ? "unpin" : "pin")}
                    {ctxItem(t("view.print"), "print")}
                    {ctxItem(t("view.view_source"), "view_source")}
                  </>
                )}
            </div>
          </div>
        </>
      )}

      {/* 邮件备注编辑弹窗 */}
      {noteEditor && (
        <Modal
          open
          onClose={() => setNoteEditor(null)}
          title={noteEditor.mail.note ? t("view.edit_note") : t("view.add_note")}
          footer={
            <div className="flex justify-end gap-2">
              <Button variant="ghost" size="sm" onClick={() => setNoteEditor(null)}>{t("common.cancel")}</Button>
              <Button size="sm" onClick={() => {
                onMailAction?.(noteEditor.mail, "add_note", noteEditor.note);
                setNoteEditor(null);
              }}>{t("common.save")}</Button>
            </div>
          }
        >
          <Textarea
            rows={4}
            value={noteEditor.note}
            onChange={(e) => setNoteEditor({ ...noteEditor, note: e.target.value })}
            placeholder={t("contacts.note_ph")}
            autoFocus
          />
        </Modal>
      )}
    </div>
  );
}

// 批量移动下拉的文件夹词条键(复用 folder.* 词条)
const FOLDER_LABEL_KEYS: Record<string, string> = {
  inbox: "folder.inbox",
  sent: "folder.sent",
  drafts: "folder.drafts",
  trash: "folder.trash",
  spam: "folder.spam",
  archive: "folder.archive",
};

// 按 thread_id 分组(保持列表原始顺序,每组第一封即最新)
function useThreadGroups(mails: Mail[]): { threadId: number; size: number; mails: Mail[] }[] {
  const map = new Map<number, Mail[]>();
  for (const m of mails) {
    const tid = m.thread_id || m.id;
    const arr = map.get(tid);
    if (arr) {
      arr.push(m);
    } else {
      map.set(tid, [m]);
    }
  }
  return Array.from(map.entries()).map(([threadId, ms]) => ({
    threadId,
    size: ms.length,
    mails: ms,
  }));
}

// 虚拟列表行:会话组行或展开后的子邮件行
type Row = {
  key: string;
  mail: Mail;
  threadCount?: number;
  expanded?: boolean;
  onToggleThread?: () => void;
  indent?: boolean;
  header?: string; // 账户分组组头(G22)
};

// 批量操作小按钮
function BatchButton({
  title,
  onClick,
  children,
}: {
  title: string;
  onClick?: () => void;
  children: React.ReactNode;
}) {
  return (
    <button
      title={title}
      onClick={onClick}
      className="rounded p-1.5 text-ink-300 transition-colors hover:bg-ink-850 hover:text-ink-100 cursor-pointer"
    >
      {children}
    </button>
  );
}

// hover 行内快捷操作小按钮
function ActionBtn({ title, onClick, children }: { title: string; onClick: (e: React.MouseEvent) => void; children: React.ReactNode }) {
  return (
    <button
      title={title}
      onClick={onClick}
      className="rounded p-1 text-ink-400 transition-colors hover:bg-ink-800 hover:text-ink-100 cursor-pointer"
    >
      {children}
    </button>
  );
}

// 单行邮件
function MailRow({
  mail,
  selected,
  onSelect,
  selectedInBatch,
  prevSelected,
  nextSelected,
  hasSelection,
  onToggleSelect,
  onToggleThread,
  threadCount,
  expanded,
  indent,
  onWithdraw,
  density,
  onMailAction,
  onContextMenu,
}: {
  mail: Mail;
  selected: boolean;
  onSelect: (id: number) => void;
  selectedInBatch: boolean;
  prevSelected: boolean;
  nextSelected: boolean;
  hasSelection: boolean;
  onToggleSelect?: (id: number) => void;
  onToggleThread?: () => void;
  threadCount?: number;
  expanded?: boolean;
  indent?: boolean;
  onWithdraw?: (outboxId: number) => void;
  density?: string;
  onMailAction?: (mail: Mail, action: MailAction, data?: string) => void;
  onContextMenu?: (mail: Mail, x: number, y: number) => void;
}) {
  const { t } = useI18n();
  return (
    <div
      draggable
      onDragStart={(e) => {
        e.dataTransfer.setData("application/x-mawt-mail", String(mail.id));
        e.dataTransfer.effectAllowed = "move";
      }}
      onContextMenu={(e) => {
        e.preventDefault();
        onContextMenu?.(mail, e.clientX, e.clientY);
      }}
      className={cn(
        "group flex w-full items-start gap-2 rounded-lg border-l border-transparent px-2 text-left transition-colors cursor-pointer",
        density === "comfortable" ? "py-3.5" : "py-2.5",
        selected ? "bg-ink-800" : "hover:bg-ink-850",
        selectedInBatch && [
          "bg-ink-850",
          "border-accent-500",
          prevSelected && "rounded-t-none",
          nextSelected && "rounded-b-none",
        ],
        indent && "pl-9"
      )}
      onClick={() => (onToggleThread && threadCount && threadCount > 1 ? onToggleThread() : onSelect(mail.id))}
    >
      {onToggleSelect && (
        <button
          onClick={(e) => {
            e.stopPropagation();
            onToggleSelect(mail.id);
          }}
          className={cn(
            "mt-1 shrink-0 cursor-pointer transition-opacity",
            hasSelection || selectedInBatch ? "opacity-100" : "opacity-0 group-hover:opacity-100"
          )}
        >
          {selectedInBatch ? (
            <CheckSquare className="size-4 text-accent-400" />
          ) : (
            <span className="block size-4 rounded border border-ink-600" />
          )}
        </button>
      )}
      <Avatar name={mail.from_name || mail.from} size={34} />
      <div className="min-w-0 flex-1">
        <div className="flex items-baseline justify-between gap-2">
          <span
            className={cn(
              "truncate text-sm",
              mail.is_read ? "font-medium text-ink-200" : "font-bold text-ink-100"
            )}
          >
            {mail.from_name || mail.from.split("@")[0]}
            {threadCount && threadCount > 1 && (
              <span className="ml-1.5 rounded-full bg-ink-800 px-1.5 py-0.5 text-[10px] font-normal text-ink-400">
                {expanded ? t("list.thread_expand") : t("list.thread_count").replace("{n}", String(threadCount))}
              </span>
            )}
          </span>
          <span className="shrink-0 text-[11px] text-ink-400">{formatTime(mail.date)}</span>
        </div>
        <div
          className={cn(
            "mt-0.5 truncate text-[13px]",
            mail.is_read ? "text-ink-300" : "font-semibold text-ink-100"
          )}
        >
          {mail.subject || t("view.no_subject")}
        </div>
        <div className="mt-0.5 flex items-center gap-1">
          {/* 标签色块(参考网易列表行标签) */}
          {(mail.labels ?? []).slice(0, 3).map((l) => (
            <span
              key={l.id}
              title={l.name}
              className="inline-block h-2 w-2 shrink-0 rounded-full"
              style={{ backgroundColor: l.color }}
            />
          ))}
          {/* 已发送:回执状态徽标 */}
          {mail.receipt_requested && (
            <span
              className={cn(
                "shrink-0 rounded px-1 py-px text-[9px] leading-none",
                mail.receipt_received
                  ? "bg-ink-800 text-ink-400"
                  : "bg-accent-500/15 text-accent-400"
              )}
              title={t("list.receipt_hint")}
            >
              {mail.receipt_received ? t("list.receipt_read") : t("list.receipt_waiting")}
            </span>
          )}
          {/* 紧急邮件徽标 */}
          {mail.priority && (
            <span
              className="shrink-0 rounded bg-danger/15 px-1 py-px text-[9px] leading-none text-danger"
              title={t("list.urgent_hint")}
            >
              {t("list.urgent")}
            </span>
          )}
          <span className="min-w-0 flex-1 truncate text-xs text-ink-400">{mail.snippet}</span>
        </div>
      </div>
      <span className="mt-1 flex shrink-0 flex-col items-end gap-1">
        <span className={cn("flex flex-col items-end gap-1", hasSelection || selectedInBatch ? "flex" : "flex group-hover:hidden")}>
          {!mail.is_read && <span className="size-2 rounded-full bg-unread" />}
          {mail.important && <Flag className="size-3 fill-accent-500 text-accent-500" />}
          {mail.pinned && <Pin className="size-3 text-accent-400" />}
          {mail.starred && <Star className="size-3 fill-accent-500 text-accent-500" />}
        </span>
        {!(hasSelection || selectedInBatch) && (
          <span className="hidden flex-row items-center gap-0.5 group-hover:flex">
            <ActionBtn
              title={mail.is_read ? t("list.unread") : t("list.read")}
              onClick={(e) => {
                e.stopPropagation();
                onMailAction?.(mail, mail.is_read ? "unread" : "read");
              }}
            >
              {mail.is_read ? <MailCheck className="size-3.5" /> : <MailOpen className="size-3.5" />}
            </ActionBtn>
            <ActionBtn
              title={mail.starred ? t("list.unstar") : t("list.star")}
              onClick={(e) => {
                e.stopPropagation();
                onMailAction?.(mail, mail.starred ? "unstar" : "star");
              }}
            >
              <Star className={cn("size-3.5", mail.starred && "fill-accent-500 text-accent-500")} />
            </ActionBtn>
            <ActionBtn
              title={mail.important ? t("view.unimportant") : t("view.important")}
              onClick={(e) => {
                e.stopPropagation();
                onMailAction?.(mail, mail.important ? "unimportant" : "important");
              }}
            >
              <Flag className={cn("size-3.5", mail.important && "fill-accent-500 text-accent-500")} />
            </ActionBtn>
            <ActionBtn
              title={t("list.archive")}
              onClick={(e) => {
                e.stopPropagation();
                onMailAction?.(mail, "archive");
              }}
            >
              <FolderInput className="size-3.5" />
            </ActionBtn>
            <ActionBtn
              title={t("list.delete")}
              onClick={(e) => {
                e.stopPropagation();
                onMailAction?.(mail, "trash");
              }}
            >
              <Trash2 className="size-3.5" />
            </ActionBtn>
            <ActionBtn
              title={t("view.more_actions")}
              onClick={(e) => {
                e.stopPropagation();
                onContextMenu?.(mail, e.clientX, e.clientY);
              }}
            >
              <MoreHorizontal className="size-3.5" />
            </ActionBtn>
          </span>
        )}
      </span>
      {/* 待发队列任务:显示撤回按钮(邮件撤回) */}
      {mail.outbox_status === "pending" && mail.outbox_id && (
        <button
          onClick={(e) => {
            e.stopPropagation();
            onWithdraw?.(mail.outbox_id!);
          }}
          className="shrink-0 self-center rounded-md border border-ink-700 px-2 py-1 text-[10px] text-ink-300 hover:border-danger/40 hover:text-danger cursor-pointer"
          title={t("list.withdraw_hint")}
        >
          {t("list.withdraw")}
        </button>
      )}
    </div>
  );
}
