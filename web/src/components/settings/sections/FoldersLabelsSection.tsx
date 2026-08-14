import { useEffect, useMemo, useState } from "react";
import {
  Folder, FolderPlus, Pencil, Trash2, RefreshCw, Power, Tag as TagIcon,
  Mail as MailIcon, Globe, HardDrive, Eye, EyeOff,
} from "lucide-react";
import {
  api, type Mailbox, type MailLabel, type ExternalAccount,
} from "@/api/client";
import {
  Button, Card, Input, Select, Switch, Badge, ConfirmModal, toast, cn,
} from "@/components/ui";
import TagManager from "@/components/TagManager";
import { useI18n } from "@/i18n";

// 系统文件夹键与显示顺序
const SYS_FOLDERS = ["inbox", "drafts", "sent", "trash", "spam", "archive"] as const;
type FolderKey = (typeof SYS_FOLDERS)[number];

// 容量格式化
function fmtBytes(n: number): string {
  if (n < 1024) return `${n} B`;
  if (n < 1024 * 1024) return `${(n / 1024).toFixed(1)} KB`;
  if (n < 1024 * 1024 * 1024) return `${(n / 1024 / 1024).toFixed(1)} MB`;
  return `${(n / 1024 / 1024 / 1024).toFixed(2)} GB`;
}

function folderLabelKey(key: string): string {
  const map: Record<string, string> = {
    inbox: "sidebar.inbox",
    drafts: "sidebar.drafts",
    sent: "sidebar.sent",
    trash: "sidebar.trash",
    spam: "sidebar.spam",
    archive: "folder.archive",
  };
  return map[key] || key;
}

type Visibility = "show" | "collapse" | "hide";

// FoldersLabelsSection:设置中心「文件夹/标签」页,统一管理系统文件夹、自定义文件夹、
// 外部邮箱、邮件标签与超大附件入口的显隐、占用空间与计数。
export default function FoldersLabelsSection() {
  const { t } = useI18n();

  // 数据
  const [boxes, setBoxes] = useState<Mailbox[]>([]);
  const [labels, setLabels] = useState<MailLabel[]>([]);
  const [exts, setExts] = useState<ExternalAccount[]>([]);
  const [cloudUsage, setCloudUsage] = useState<{ used_bytes: number; file_count: number } | null>(null);
  const [folderVisibility, setFolderVisibility] = useState<Record<string, Visibility>>({});
  const [showLargeAttach, setShowLargeAttach] = useState(true);

  // 弹窗/编辑态
  const [tagMgrOpen, setTagMgrOpen] = useState(false);
  const [folderDialog, setFolderDialog] = useState<null | { mode: "create" } | { mode: "rename"; folder: string }>(null);
  const [folderDraft, setFolderDraft] = useState("");
  const [confirmDeleteFolder, setConfirmDeleteFolder] = useState<string | null>(null);
  const [confirmDelExt, setConfirmDelExt] = useState<number | null>(null);
  const [confirmDelLabel, setConfirmDelLabel] = useState<MailLabel | null>(null);
  const [fetchingAll, setFetchingAll] = useState(false);

  function load() {
    api.get<Mailbox[]>("/mailboxes").then((b) => setBoxes(b ?? [])).catch(() => {});
    api.get<MailLabel[]>("/labels?account_id=0").then((l) => setLabels(l ?? [])).catch(() => {});
    api.get<ExternalAccount[]>("/external-accounts").then((e) => setExts(e ?? [])).catch(() => {});
    api.get<{ used_bytes: number; file_count: number }>("/cloud-files/usage").then(setCloudUsage).catch(() => {});
    api.get<{ folder_visibility?: string; show_large_attachments?: boolean }>("/prefs")
      .then((p) => {
        try {
          const v = p?.folder_visibility ? JSON.parse(p.folder_visibility) : {};
          setFolderVisibility(typeof v === "object" && v !== null ? v : {});
        } catch {
          setFolderVisibility({});
        }
        setShowLargeAttach(p?.show_large_attachments !== false);
      })
      .catch(() => {});
  }

  useEffect(() => {
    load();
  }, []);

  // 保存偏好(显隐/折叠 + 超大附件开关)
  async function savePrefs(patch: Record<string, unknown>) {
    try {
      const cur = await api.get<Record<string, unknown>>("/prefs");
      await api.put("/prefs", { ...cur, ...patch });
    } catch (e) {
      toast(e instanceof Error ? e.message : t("settings.save_failed"));
    }
  }

  function setFolderVis(folder: string, vis: Visibility) {
    const next = { ...folderVisibility, [folder]: vis };
    setFolderVisibility(next);
    void savePrefs({ folder_visibility: JSON.stringify(next) });
  }

  function setLargeAttach(v: boolean) {
    setShowLargeAttach(v);
    void savePrefs({ show_large_attachments: v });
  }

  const sysBoxes = useMemo(
    () => SYS_FOLDERS.map((k) => boxes.find((b) => b.name === k) ?? { name: k, unread: 0, total: 0, size_bytes: 0 }),
    [boxes]
  );
  const customBoxes = useMemo(
    () => boxes.filter((b) => !SYS_FOLDERS.includes(b.name as FolderKey) && !["unread", "starred", "recent", "snoozed"].includes(b.name)),
    [boxes]
  );

  const totalMails = useMemo(() => boxes.reduce((n, b) => n + (b.total ?? 0), 0), [boxes]);
  const totalUnread = useMemo(() => boxes.reduce((n, b) => n + (b.unread ?? 0), 0), [boxes]);
  const totalSize = useMemo(() => boxes.reduce((n, b) => n + (b.size_bytes ?? 0), 0), [boxes]);

  // 文件夹操作
  async function submitFolder() {
    const name = folderDraft.trim().toLowerCase();
    if (!name) return;
    try {
      if (folderDialog?.mode === "create") {
        await api.post("/folders", { name });
      } else if (folderDialog?.mode === "rename") {
        await api.patch(`/folders/${encodeURIComponent(folderDialog.folder)}`, { name });
      }
      setFolderDialog(null);
      setFolderDraft("");
      load();
    } catch (e) {
      toast(e instanceof Error ? e.message : t("settings.save_failed"));
    }
  }

  async function deleteFolder(name: string) {
    try {
      await api.del(`/folders/${encodeURIComponent(name)}`);
      setConfirmDeleteFolder(null);
      load();
    } catch (e) {
      toast(e instanceof Error ? e.message : t("settings.save_failed"));
    }
  }

  // 外部账号
  async function fetchAll() {
    if (fetchingAll) return;
    setFetchingAll(true);
    try {
      const r = await api.post<{ fetched: number; failed: string[] }>("/external-accounts/fetch-all", {});
      const fails = (r.failed ?? []).length;
      const suffix = fails > 0 ? t("fl.fetch_fail_suffix").replace("{n}", String(fails)) : "";
      toast(t("fl.fetch_done").replace("{total}", String(r.fetched ?? 0)).replace("{fails}", suffix));
      load();
    } catch (e) {
      toast(e instanceof Error ? e.message : t("external.fetch_failed"));
    } finally {
      setFetchingAll(false);
    }
  }

  async function fetchExt(id: number) {
    try {
      const r = await api.post<{ fetched: number }>(`/external-accounts/${id}/fetch`, {});
      toast(t("external.fetched").replace("{n}", String(r.fetched ?? 0)));
      load();
    } catch (e) {
      toast(e instanceof Error ? e.message : t("external.fetch_failed"));
    }
  }

  async function toggleExt(id: number, enabled: boolean) {
    try {
      await api.patch(`/external-accounts/${id}`, { enabled: !enabled });
      setExts((prev) => prev.map((e) => (e.id === id ? { ...e, enabled: !enabled } : e)));
    } catch (e) {
      toast(e instanceof Error ? e.message : t("settings.save_failed"));
    }
  }

  async function doRemoveExt(id: number) {
    try {
      await api.del(`/external-accounts/${id}`);
      setExts((prev) => prev.filter((e) => e.id !== id));
    } catch (e) {
      toast(e instanceof Error ? e.message : t("settings.save_failed"));
    }
  }

  // 标签操作
  async function toggleLabelVisible(l: MailLabel) {
    try {
      await api.patch(`/labels/${l.id}`, { is_visible: !(l.is_visible ?? true), account_id: l.account_id ?? 0 });
      setLabels((prev) => prev.map((x) => (x.id === l.id ? { ...x, is_visible: !(x.is_visible ?? true) } : x)));
    } catch (e) {
      toast(e instanceof Error ? e.message : t("settings.save_failed"));
    }
  }

  async function doRemoveLabel(l: MailLabel) {
    try {
      await api.del(`/labels/${l.id}?account_id=${l.account_id ?? 0}`);
      setLabels((prev) => prev.filter((x) => x.id !== l.id));
    } catch (e) {
      toast(e instanceof Error ? e.message : t("settings.save_failed"));
    }
  }

  // 表格行
  function FolderRow({ box, isCustom }: { box: Mailbox; isCustom?: boolean }) {
    const vis = folderVisibility[box.name] ?? "show";
    return (
      <div className="flex items-center gap-3 px-3 py-2 text-xs">
        <div className="flex min-w-0 flex-1 items-center gap-2">
          <Folder className="size-3.5 shrink-0 text-ink-400" />
          <span className="truncate text-ink-200">{t(folderLabelKey(box.name))}</span>
        </div>
        <div className="w-24 shrink-0 text-right text-ink-500">
          {box.unread ?? 0} / {box.total ?? 0}
        </div>
        <div className="w-24 shrink-0 text-right text-ink-500">{fmtBytes(box.size_bytes ?? 0)}</div>
        <div className="w-28 shrink-0">
          <Select
            value={vis}
            onChange={(e) => setFolderVis(box.name, e.target.value as Visibility)}
            className="py-1 text-xs"
          >
            <option value="show">{t("fl.visibility.show")}</option>
            <option value="collapse">{t("fl.visibility.collapse")}</option>
            <option value="hide">{t("fl.visibility.hide")}</option>
          </Select>
        </div>
        {isCustom ? (
          <div className="flex w-16 shrink-0 justify-end gap-1">
            <button
              onClick={() => { setFolderDialog({ mode: "rename", folder: box.name }); setFolderDraft(box.name); }}
              className="rounded p-1 text-ink-400 hover:bg-ink-800 hover:text-ink-100 cursor-pointer"
              title={t("fl.rename_folder")}
            >
              <Pencil className="size-3" />
            </button>
            <button
              onClick={() => setConfirmDeleteFolder(box.name)}
              className="rounded p-1 text-ink-400 hover:bg-ink-800 hover:text-danger cursor-pointer"
              title={t("fl.delete_folder")}
            >
              <Trash2 className="size-3" />
            </button>
          </div>
        ) : (
          <div className="w-16 shrink-0" />
        )}
      </div>
    );
  }

  function SectionHeader({ icon, title, action }: { icon: React.ReactNode; title: string; action?: React.ReactNode }) {
    return (
      <div className="mb-2 flex items-center justify-between">
        <div className="flex items-center gap-2 text-xs font-semibold text-ink-200">
          {icon}
          {title}
        </div>
        {action}
      </div>
    );
  }

  return (
    <div className="space-y-5">
      {/* 顶部汇总 */}
      <div className="grid grid-cols-3 gap-3">
        <Card className="flex items-center gap-3 p-3">
          <div className="flex size-8 items-center justify-center rounded-lg bg-ink-800 text-ink-200">
            <MailIcon className="size-4" />
          </div>
          <div>
            <div className="text-[11px] text-ink-500">{t("fl.summary_total")}</div>
            <div className="text-sm font-semibold text-ink-100">{totalMails}</div>
          </div>
        </Card>
        <Card className="flex items-center gap-3 p-3">
          <div className="flex size-8 items-center justify-center rounded-lg bg-ink-800 text-ink-200">
            <Eye className="size-4" />
          </div>
          <div>
            <div className="text-[11px] text-ink-500">{t("fl.summary_unread")}</div>
            <div className="text-sm font-semibold text-ink-100">{totalUnread}</div>
          </div>
        </Card>
        <Card className="flex items-center gap-3 p-3">
          <div className="flex size-8 items-center justify-center rounded-lg bg-ink-800 text-ink-200">
            <HardDrive className="size-4" />
          </div>
          <div>
            <div className="text-[11px] text-ink-500">{t("fl.columns.size")}</div>
            <div className="text-sm font-semibold text-ink-100">{fmtBytes(totalSize)}</div>
          </div>
        </Card>
      </div>

      {/* 系统文件夹 */}
      <Card className="overflow-hidden p-0">
        <div className="px-3 py-2">
          <SectionHeader icon={<Folder className="size-3.5" />} title={t("fl.section_sys")} />
        </div>
        <div className="border-t border-ink-700">
          <div className="flex items-center gap-3 bg-ink-850 px-3 py-1.5 text-[11px] text-ink-400">
            <span className="min-w-0 flex-1">{t("fl.columns.name")}</span>
            <span className="w-24 text-right">{t("fl.columns.count")}</span>
            <span className="w-24 text-right">{t("fl.columns.size")}</span>
            <span className="w-28">{t("fl.columns.visibility")}</span>
            <span className="w-16" />
          </div>
          {sysBoxes.map((b) => (
            <div key={b.name} className="border-t border-ink-700">
              <FolderRow box={b} />
            </div>
          ))}
        </div>
      </Card>

      {/* 自定义文件夹 */}
      <Card className="overflow-hidden p-0">
        <div className="px-3 py-2">
          <SectionHeader
            icon={<FolderPlus className="size-3.5" />}
            title={t("fl.section_custom")}
            action={
              <Button variant="outline" size="sm" onClick={() => { setFolderDialog({ mode: "create" }); setFolderDraft(""); }}>
                <FolderPlus className="size-3" /> {t("fl.new_folder")}
              </Button>
            }
          />
        </div>
        <div className="border-t border-ink-700">
          <div className="flex items-center gap-3 bg-ink-850 px-3 py-1.5 text-[11px] text-ink-400">
            <span className="min-w-0 flex-1">{t("fl.columns.name")}</span>
            <span className="w-24 text-right">{t("fl.columns.count")}</span>
            <span className="w-24 text-right">{t("fl.columns.size")}</span>
            <span className="w-28">{t("fl.columns.visibility")}</span>
            <span className="w-16 text-right">{t("fl.columns.action")}</span>
          </div>
          {customBoxes.length === 0 && (
            <div className="px-3 py-4 text-center text-[11px] text-ink-500">{t("fl.empty")}</div>
          )}
          {customBoxes.map((b) => (
            <div key={b.name} className="border-t border-ink-700">
              <FolderRow box={b} isCustom />
            </div>
          ))}
        </div>
      </Card>

      {/* 外部邮箱 */}
      <Card className="overflow-hidden p-0">
        <div className="px-3 py-2">
          <SectionHeader
            icon={<Globe className="size-3.5" />}
            title={t("fl.section_external")}
            action={
              <Button variant="outline" size="sm" onClick={fetchAll} disabled={fetchingAll}>
                <RefreshCw className={cn("size-3", fetchingAll && "animate-spin")} /> {t("fl.fetch_all")}
              </Button>
            }
          />
        </div>
        <div className="border-t border-ink-700">
          {exts.length === 0 && (
            <div className="px-3 py-4 text-center text-[11px] text-ink-500">{t("fl.empty")}</div>
          )}
          {exts.map((e) => (
            <div key={e.id} className="flex items-center justify-between gap-3 border-t border-ink-700 px-3 py-2 text-xs">
              <div className="flex min-w-0 items-center gap-2">
                <Globe className="size-3.5 shrink-0 text-ink-400" />
                <span className="truncate text-ink-200">{e.username}</span>
                {!e.enabled && <Badge>{t("mbox.disable")}</Badge>}
              </div>
              <div className="flex items-center gap-1">
                <button
                  onClick={() => void fetchExt(e.id)}
                  className="rounded p-1.5 text-ink-400 hover:bg-ink-800 hover:text-ink-100 cursor-pointer"
                  title={t("external.fetch_now")}
                >
                  <RefreshCw className="size-3" />
                </button>
                <button
                  onClick={() => void toggleExt(e.id, e.enabled)}
                  className="rounded p-1.5 text-ink-400 hover:bg-ink-800 hover:text-ink-100 cursor-pointer"
                  title={e.enabled ? t("mbox.disable") : t("mbox.enable")}
                >
                  <Power className="size-3" />
                </button>
                <button
                  onClick={() => setConfirmDelExt(e.id)}
                  className="rounded p-1.5 text-ink-400 hover:bg-ink-800 hover:text-danger cursor-pointer"
                  title={t("common.delete")}
                >
                  <Trash2 className="size-3" />
                </button>
              </div>
            </div>
          ))}
        </div>
      </Card>

      {/* 邮件标签 */}
      <Card className="overflow-hidden p-0">
        <div className="px-3 py-2">
          <SectionHeader
            icon={<TagIcon className="size-3.5" />}
            title={t("fl.section_labels")}
            action={
              <Button variant="outline" size="sm" onClick={() => setTagMgrOpen(true)}>
                <TagIcon className="size-3" /> {t("fl.manage_tags")}
              </Button>
            }
          />
        </div>
        <div className="border-t border-ink-700">
          <div className="flex items-center gap-3 bg-ink-850 px-3 py-1.5 text-[11px] text-ink-400">
            <span className="min-w-0 flex-1">{t("fl.columns.name")}</span>
            <span className="w-24 text-right">{t("fl.columns.count")}</span>
            <span className="w-24 text-right">{t("fl.columns.size")}</span>
            <span className="w-24 text-center">{t("fl.columns.visibility")}</span>
            <span className="w-16 text-right">{t("fl.columns.action")}</span>
          </div>
          {labels.length === 0 && (
            <div className="px-3 py-4 text-center text-[11px] text-ink-500">{t("fl.empty")}</div>
          )}
          {labels.map((l) => (
            <div key={l.id} className="flex items-center gap-3 border-t border-ink-700 px-3 py-2 text-xs">
              <div className="flex min-w-0 flex-1 items-center gap-2">
                <span className="size-2.5 shrink-0 rounded-full" style={{ backgroundColor: l.color }} />
                <span className="truncate text-ink-200">{l.name}</span>
              </div>
              <div className="w-24 shrink-0 text-right text-ink-500">
                {l.unread_count ?? 0} / {l.mail_count ?? 0}
              </div>
              <div className="w-24 shrink-0 text-right text-ink-500">{fmtBytes(l.size_bytes ?? 0)}</div>
              <div className="flex w-24 shrink-0 justify-center">
                <button
                  onClick={() => void toggleLabelVisible(l)}
                  className="rounded p-1 text-ink-400 hover:bg-ink-800 hover:text-ink-100 cursor-pointer"
                  title={(l.is_visible ?? true) ? t("tagmgr.hide") : t("tagmgr.show")}
                >
                  {(l.is_visible ?? true) ? <Eye className="size-3.5" /> : <EyeOff className="size-3.5" />}
                </button>
              </div>
              <div className="flex w-16 shrink-0 justify-end">
                <button
                  onClick={() => setConfirmDelLabel(l)}
                  className="rounded p-1 text-ink-400 hover:bg-ink-800 hover:text-danger cursor-pointer"
                  title={t("common.delete")}
                >
                  <Trash2 className="size-3" />
                </button>
              </div>
            </div>
          ))}
        </div>
      </Card>

      {/* 超大附件 */}
      <Card>
        <div className="flex items-center justify-between">
          <div className="flex items-center gap-2">
            <HardDrive className="size-3.5 text-ink-400" />
            <div>
              <div className="text-xs text-ink-200">{t("fl.section_large_attach")}</div>
              <div className="mt-0.5 text-[11px] text-ink-500">
                {cloudUsage ? `${fmtBytes(cloudUsage.used_bytes)} · ${cloudUsage.file_count} ${t("cloud.files")}` : "-"}
              </div>
            </div>
          </div>
          <div className="flex items-center gap-3">
            <span className="text-[11px] text-ink-500">{t("fl.show_large_attach")}</span>
            <Switch checked={showLargeAttach} onChange={setLargeAttach} />
          </div>
        </div>
        <p className="mt-2 text-[11px] text-ink-500">{t("fl.large_attach_hint")}</p>
      </Card>

      {/* 标签管理弹窗 */}
      {tagMgrOpen && (
        <TagManager
          onClose={() => setTagMgrOpen(false)}
          onChanged={() => { load(); }}
          extAccounts={exts}
        />
      )}

      {/* 新建/重命名文件夹弹窗 */}
      {folderDialog && (
        <div className="fixed inset-0 z-[60] flex items-center justify-center bg-black/50 p-6" onClick={() => setFolderDialog(null)}>
          <div className="w-full max-w-xs rounded-card border border-ink-700 bg-ink-900 p-5" onClick={(e) => e.stopPropagation()}>
            <div className="mb-3 flex items-center gap-2 text-sm font-semibold text-ink-100">
              <Folder className="size-4" />
              {folderDialog.mode === "create" ? t("fl.new_folder") : t("fl.rename_folder")}
            </div>
            <Input
              value={folderDraft}
              onChange={(e) => setFolderDraft(e.target.value)}
              onKeyDown={(e) => e.key === "Enter" && submitFolder()}
              placeholder={t("folder.name_ph")}
              autoFocus
            />
            <div className="mt-4 flex justify-end gap-2">
              <Button variant="outline" size="sm" onClick={() => setFolderDialog(null)}>{t("common.cancel")}</Button>
              <Button size="sm" onClick={() => void submitFolder()} disabled={!folderDraft.trim()}>{t("common.save")}</Button>
            </div>
          </div>
        </div>
      )}

      {/* 删除文件夹确认 */}
      {confirmDeleteFolder && (
        <ConfirmModal
          title={`${t("fl.delete_folder")}: ${confirmDeleteFolder}`}
          message={t("fl.delete_folder_confirm")}
          confirmLabel={t("common.confirm")}
          cancelLabel={t("common.cancel")}
          onConfirm={() => void deleteFolder(confirmDeleteFolder)}
          onClose={() => setConfirmDeleteFolder(null)}
        />
      )}

      {/* 移除外部账号二次确认 */}
      {confirmDelExt !== null && (
        <ConfirmModal
          title={t("common.delete")}
          message={t("external.delete_confirm")}
          confirmLabel={t("common.confirm")}
          cancelLabel={t("common.cancel")}
          onConfirm={() => {
            const id = confirmDelExt;
            setConfirmDelExt(null);
            void doRemoveExt(id);
          }}
          onClose={() => setConfirmDelExt(null)}
        />
      )}

      {/* 删除标签二次确认 */}
      {confirmDelLabel && (
        <ConfirmModal
          title={`${t("common.delete")} ${confirmDelLabel.name}`}
          message={t("tagmgr.delete_label")}
          confirmLabel={t("common.confirm")}
          cancelLabel={t("common.cancel")}
          onConfirm={() => {
            const l = confirmDelLabel;
            setConfirmDelLabel(null);
            void doRemoveLabel(l);
          }}
          onClose={() => setConfirmDelLabel(null)}
        />
      )}
    </div>
  );
}
