import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import {
  CloudUpload, Search, Download, Pencil, Trash2, RotateCcw, Pin, PinOff, Send,
  FileText, FileImage, FileArchive, FileVideo, FileAudio, File as FileIcon, LayoutGrid, List as ListIcon,
  Folder, ChevronRight, X, CheckSquare, Square, FolderInput,
} from "lucide-react";
import { api, type CloudFile, type CloudFolder, type CloudUsage } from "@/api/client";
import { apiBase } from "@/lib/server";
import { Button, Input, EmptyState, ConfirmModal, toast, cn } from "@/components/ui";
import { useAuthStore } from "@/store/auth";
import { useI18n } from "@/i18n";

function fmtBytes(n: number): string {
  if (n < 1024) return `${n} B`;
  if (n < 1024 * 1024) return `${(n / 1024).toFixed(1)} KB`;
  if (n < 1024 * 1024 * 1024) return `${(n / 1024 / 1024).toFixed(1)} MB`;
  return `${(n / 1024 / 1024 / 1024).toFixed(2)} GB`;
}

const TABS = [
  { key: "all", label: "cloud.tab_all" },
  { key: "docs", label: "cloud.tab_docs" },
  { key: "images", label: "cloud.tab_images" },
  { key: "music", label: "cloud.tab_music" },
  { key: "video", label: "cloud.tab_video" },
  { key: "archives", label: "cloud.tab_archives" },
  { key: "others", label: "cloud.tab_others" },
] as const;
type TabKey = (typeof TABS)[number]["key"];

function categoryOf(ct: string): TabKey {
  const t = ct.toLowerCase();
  if (t.startsWith("image/")) return "images";
  if (t.startsWith("audio/")) return "music";
  if (t.startsWith("video/")) return "video";
  if (
    t.includes("zip") || t.includes("rar") || t.includes("7z") || t.includes("tar") ||
    t.includes("gzip") || t.includes("bzip") || t.includes("xz")
  ) return "archives";
  if (
    t.startsWith("text/") || t.includes("pdf") || t.includes("word") || t.includes("excel") ||
    t.includes("sheet") || t.includes("powerpoint") || t.includes("presentation") ||
    t.includes("msword") || t.includes("officedocument") || t.includes("rtf") || t.includes("csv")
  ) return "docs";
  return "others";
}

function typeIcon(f: CloudFile) {
  const ct = f.content_type.toLowerCase();
  const cls = "size-4 shrink-0 text-ink-400";
  if (ct.startsWith("image/")) return <FileImage className={cls} />;
  if (ct.startsWith("video/")) return <FileVideo className={cls} />;
  if (ct.startsWith("audio/")) return <FileAudio className={cls} />;
  if (ct.includes("zip") || ct.includes("rar") || ct.includes("7z") || ct.includes("tar")) return <FileArchive className={cls} />;
  if (ct.startsWith("text/") || ct.includes("pdf") || ct.includes("word") || ct.includes("sheet")) return <FileText className={cls} />;
  return <FileIcon className={cls} />;
}

export default function CloudFiles({ onSendWith }: { onSendWith?: (files: CloudFile[]) => void }) {
  const { t, lang } = useI18n();
  const locale = lang === "zh" ? "zh-CN" : "en-US";
  const [items, setItems] = useState<CloudFile[]>([]);
  const [folders, setFolders] = useState<CloudFolder[]>([]);
  const [folderStack, setFolderStack] = useState<CloudFolder[]>([]);
  const [usage, setUsage] = useState<CloudUsage | null>(null);
  const [q, setQ] = useState("");
  const [tab, setTab] = useState<TabKey>("all");
  const [view, setView] = useState<"list" | "grid">("list");
  const [busy, setBusy] = useState(false);
  const [renamingFile, setRenamingFile] = useState<number>(0);
  const [fileDraft, setFileDraft] = useState("");
  const [renamingFolder, setRenamingFolder] = useState<number | null>(null);
  const [folderDraft, setFolderDraft] = useState("");
  const [confirmDel, setConfirmDel] = useState<CloudFile | null>(null);
  const [confirmDelFolder, setConfirmDelFolder] = useState<CloudFolder | null>(null);
  const [selected, setSelected] = useState<Set<number>>(new Set());
  const [newFolderOpen, setNewFolderOpen] = useState(false);
  const [newFolderName, setNewFolderName] = useState("");
  const fileRef = useRef<HTMLInputElement>(null);
  const newFolderInputRef = useRef<HTMLInputElement>(null);

  const currentFolderId = folderStack.length ? folderStack[folderStack.length - 1].id : null;

  const load = useCallback(async () => {
    const folderQuery = currentFolderId !== null ? `?folder_id=${currentFolderId}` : "";
    const parentQuery = currentFolderId !== null ? `?parent_id=${currentFolderId}` : "";
    const [list, fs, u] = await Promise.all([
      api.get<CloudFile[]>(`/cloud-files${folderQuery}`),
      api.get<CloudFolder[]>(`/cloud-folders${parentQuery}`),
      api.get<CloudUsage>("/cloud-files/usage"),
    ]);
    setItems(list ?? []);
    setFolders(fs ?? []);
    setUsage(u);
  }, [currentFolderId]);

  useEffect(() => {
    load().catch(() => toast(t("cloud.load_err")));
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [load]);

  useEffect(() => {
    if (newFolderOpen) newFolderInputRef.current?.focus();
  }, [newFolderOpen]);

  function fail(e: unknown) {
    toast(e instanceof Error ? e.message : t("settings.save_failed"));
  }

  async function upload(list: FileList | null) {
    if (!list || list.length === 0) return;
    setBusy(true);
    try {
      // usage 未加载成功时先补拉一次,保证大小校验生效(仍失败则跳过,后端会兜底拒绝)
      let lim = usage;
      if (!lim) {
        try { lim = await api.get<CloudUsage>("/cloud-files/usage"); setUsage(lim); } catch { /* 忽略,后端兜底 */ }
      }
      for (const f of Array.from(list)) {
        if (lim && f.size > lim.max_file_bytes) {
          toast(t("cloud.too_large").replace("{max}", fmtBytes(lim.max_file_bytes)));
          continue;
        }
        const form = new FormData();
        form.append("file", f, f.name);
        if (currentFolderId !== null) form.append("folder_id", String(currentFolderId));
        await api.postForm("/cloud-files", form);
      }
      await load();
      toast(t("cloud.uploaded"));
    } catch (e) {
      fail(e);
    } finally {
      setBusy(false);
    }
  }

  async function download(f: CloudFile) {
    try {
      const token = useAuthStore.getState().token;
      const resp = await fetch(`${apiBase()}/cloud-files/${f.id}/content`, {
        headers: token ? { Authorization: `Bearer ${token}` } : {},
      });
      if (!resp.ok) {
        toast(t("cloud.download_failed"));
        return;
      }
      const url = URL.createObjectURL(await resp.blob());
      const a = document.createElement("a");
      a.href = url;
      a.download = f.filename;
      a.click();
      URL.revokeObjectURL(url);
    } catch {
      toast(t("cloud.download_failed"));
    }
  }

  async function submitRename() {
    const id = renamingFile;
    const name = fileDraft.trim();
    setRenamingFile(0);
    setFileDraft("");
    if (!id || !name) return;
    try {
      await api.patch(`/cloud-files/${id}`, { filename: name });
      await load();
    } catch (e) {
      fail(e);
    }
  }

  async function submitFolderRename() {
    const id = renamingFolder;
    const name = folderDraft.trim();
    setRenamingFolder(null);
    setFolderDraft("");
    if (!id || !name) return;
    try {
      await api.patch(`/cloud-folders/${id}`, { name });
      setFolderStack((prev) => prev.map((f) => (f.id === id ? { ...f, name } : f)));
      await load();
    } catch (e) {
      fail(e);
    }
  }

  async function renew(f: CloudFile) {
    try {
      await api.post(`/cloud-files/${f.id}/renew`, {});
      await load();
      toast(t("cloud.renewed"));
    } catch (e) {
      fail(e);
    }
  }

  async function togglePermanent(f: CloudFile) {
    try {
      await api.patch(`/cloud-files/${f.id}`, { is_permanent: !f.is_permanent });
      await load();
    } catch (e) {
      fail(e);
    }
  }

  async function remove(f: CloudFile) {
    try {
      await api.del(`/cloud-files/${f.id}`);
      setSelected((prev) => { const n = new Set(prev); n.delete(f.id); return n; });
      await load();
    } catch (e) {
      fail(e);
    }
  }

  async function createFolder() {
    const name = newFolderName.trim();
    if (!name) return;
    try {
      await api.post<CloudFolder>("/cloud-folders", { parent_id: currentFolderId, name });
      setNewFolderName("");
      setNewFolderOpen(false);
      await load();
      toast(t("cloud.folder_created"));
    } catch (e) {
      fail(e);
    }
  }

  async function deleteFolder(fd: CloudFolder) {
    try {
      await api.del(`/cloud-folders/${fd.id}`);
      setConfirmDelFolder(null);
      await load();
      toast(t("cloud.folder_deleted"));
    } catch (e) {
      fail(e);
    }
  }

  async function batchDelete() {
    try {
      const results = await Promise.allSettled([...selected].map((id) => api.del(`/cloud-files/${id}`)));
      const failed = results.filter((r) => r.status === "rejected").length;
      setSelected(new Set());
      await load();
      if (failed > 0) toast(t("cloud.batch_partial").replace("{n}", String(failed)));
      else toast(t("cloud.batch_deleted"));
    } catch (e) {
      fail(e);
    }
  }

  async function batchMove(targetFolderId: number | null) {
    try {
      const results = await Promise.allSettled([...selected].map((id) => api.post(`/cloud-files/${id}/move`, { folder_id: targetFolderId })));
      const failed = results.filter((r) => r.status === "rejected").length;
      setSelected(new Set());
      await load();
      if (failed > 0) toast(t("cloud.batch_partial").replace("{n}", String(failed)));
      else toast(t("cloud.moved"));
    } catch (e) {
      fail(e);
    }
  }

  function isFolderEmpty(id: number) {
    return !items.some((f) => f.folder_id === id) && !folders.some((f) => f.parent_id === id);
  }

  const filteredFiles = useMemo(() => {
    const kw = q.trim().toLowerCase();
    let list = items;
    if (tab !== "all") list = list.filter((f) => categoryOf(f.content_type) === tab);
    if (kw) list = list.filter((f) => f.filename.toLowerCase().includes(kw));
    return list;
  }, [items, tab, q]);

  const visibleFolders = useMemo(() => {
    const kw = q.trim().toLowerCase();
    return kw ? folders.filter((f) => f.name.toLowerCase().includes(kw)) : folders;
  }, [folders, q]);

  const allSelected = filteredFiles.length > 0 && filteredFiles.every((f) => selected.has(f.id));
  function toggleSelectAll() {
    if (allSelected) {
      setSelected((prev) => {
        const n = new Set(prev);
        filteredFiles.forEach((f) => n.delete(f.id));
        return n;
      });
    } else {
      setSelected((prev) => {
        const n = new Set(prev);
        filteredFiles.forEach((f) => n.add(f.id));
        return n;
      });
    }
  }

  const fmtDate = (iso?: string | null) => (iso ? new Date(iso).toLocaleDateString(locale) : "-");

  function expiryText(f: CloudFile): string {
    if (f.is_permanent) return t("cloud.permanent");
    if (f.expired) return t("cloud.expired_retrievable");
    const days = Math.max(0, Math.ceil((new Date(f.expires_at).getTime() - Date.now()) / 86400000));
    return t("cloud.expires_in").replace("{n}", String(days));
  }

  function enterFolder(fd: CloudFolder) {
    setFolderStack((prev) => [...prev, fd]);
    setSelected(new Set());
    setQ("");
  }

  function jumpTo(idx: number) {
    setFolderStack((prev) => prev.slice(0, idx + 1));
    setSelected(new Set());
    setQ("");
  }

  function fileActions(f: CloudFile) {
    return (
      <>
        <button onClick={() => void download(f)} title={t("cloud.download")} className="rounded p-1 text-ink-400 hover:text-ink-100 cursor-pointer">
          <Download className="size-3.5" />
        </button>
        <button onClick={() => { setRenamingFile(f.id); setFileDraft(f.filename); }} title={t("cloud.rename")} className="rounded p-1 text-ink-400 hover:text-ink-100 cursor-pointer">
          <Pencil className="size-3.5" />
        </button>
        {f.expired && (
          <button onClick={() => void renew(f)} title={t("cloud.renew")} className="rounded p-1 text-ink-400 hover:text-ink-100 cursor-pointer">
            <RotateCcw className="size-3.5" />
          </button>
        )}
        <button onClick={() => void togglePermanent(f)} title={f.is_permanent ? t("cloud.unpin") : t("cloud.pin")} className={cn("rounded p-1 cursor-pointer", f.is_permanent ? "text-accent-400" : "text-ink-400 hover:text-ink-100")}>
          {f.is_permanent ? <PinOff className="size-3.5" /> : <Pin className="size-3.5" />}
        </button>
        {onSendWith && (
          <button onClick={() => onSendWith([f])} title={t("cloud.send")} className="rounded p-1 text-ink-400 hover:text-ink-100 cursor-pointer">
            <Send className="size-3.5" />
          </button>
        )}
        <button onClick={() => setConfirmDel(f)} title={t("common.delete")} className="rounded p-1 text-ink-400 hover:text-danger cursor-pointer">
          <Trash2 className="size-3.5" />
        </button>
      </>
    );
  }

  function folderActions(fd: CloudFolder) {
    return (
      <>
        <button onClick={() => { setRenamingFolder(fd.id); setFolderDraft(fd.name); }} title={t("cloud.rename_folder")} className="rounded p-1 text-ink-400 hover:text-ink-100 cursor-pointer">
          <Pencil className="size-3.5" />
        </button>
        <button onClick={() => setConfirmDelFolder(fd)} title={t("cloud.delete_folder")} className="rounded p-1 text-ink-400 hover:text-danger cursor-pointer">
          <Trash2 className="size-3.5" />
        </button>
      </>
    );
  }

  function MoveDropdown() {
    const [open, setOpen] = useState(false);
    // 排除选中文件已所在文件夹与当前浏览文件夹(移动到原处/原地无意义)
    const occupied = new Set<number>();
    for (const sid of selected) {
      const f = items.find((x) => x.id === sid);
      if (f?.folder_id != null) occupied.add(f.folder_id);
    }
    if (currentFolderId !== null) occupied.add(currentFolderId);
    const targetFolders = folders.filter((f) => !occupied.has(f.id));
    return (
      <div className="relative">
        <button onClick={() => setOpen((v) => !v)} title={t("cloud.move_to")} className="rounded p-1.5 text-ink-400 hover:bg-ink-850 hover:text-ink-100 cursor-pointer">
          <FolderInput className="size-3.5" />
        </button>
        {open && (
          <>
            <div className="fixed inset-0 z-30" onClick={() => setOpen(false)} />
            <div className="absolute right-0 top-full z-40 mt-1 w-44 rounded-lg border border-ink-700 bg-ink-900 py-1 shadow-xl">
              <button
                onClick={() => { void batchMove(null); setOpen(false); }}
                className="flex w-full items-center gap-2 px-3 py-1.5 text-left text-xs text-ink-200 hover:bg-ink-850 cursor-pointer"
              >
                {t("cloud.root")}
              </button>
              {targetFolders.map((fd) => (
                <button
                  key={fd.id}
                  onClick={() => { void batchMove(fd.id); setOpen(false); }}
                  className="flex w-full items-center gap-2 px-3 py-1.5 text-left text-xs text-ink-200 hover:bg-ink-850 cursor-pointer"
                >
                  <Folder className="size-3.5 text-ink-400" />
                  <span className="truncate">{fd.name}</span>
                </button>
              ))}
            </div>
          </>
        )}
      </div>
    );
  }

  const hasContent = visibleFolders.length > 0 || filteredFiles.length > 0;

  return (
    <div className="flex h-full flex-col">
      {/* 顶部：标题、分类 tabs、搜索、视图切换、新建文件夹、上传 */}
      <div className="flex flex-col border-b border-ink-700 bg-ink-900">
        <div className="flex items-center gap-3 px-5 py-3">
          <CloudUpload className="size-4 text-accent-400" />
          <div className="text-[15px] font-semibold text-ink-100">{t("cloud.title")}</div>
          <div className="relative ml-auto w-56">
            <Search className="absolute left-3 top-1/2 size-3.5 -translate-y-1/2 text-ink-400" />
            <Input value={q} onChange={(e) => setQ(e.target.value)} placeholder={t("cloud.search")} className="py-1.5 pl-8 text-xs" />
          </div>
          <button
            onClick={() => setView(view === "list" ? "grid" : "list")}
            title={view === "list" ? t("cloud.view_grid") : t("cloud.view_list")}
            className="rounded-lg p-1.5 text-ink-400 hover:bg-ink-850 hover:text-ink-100 cursor-pointer"
          >
            {view === "list" ? <LayoutGrid className="size-4" /> : <ListIcon className="size-4" />}
          </button>
          <div className="relative">
            <Button size="sm" variant="outline" onClick={() => setNewFolderOpen((v) => !v)}>
              {t("cloud.new_folder")}
            </Button>
            {newFolderOpen && (
              <>
                <div className="fixed inset-0 z-30" onClick={() => setNewFolderOpen(false)} />
                <div className="absolute right-0 top-full z-40 mt-1 w-56 rounded-lg border border-ink-700 bg-ink-900 p-2 shadow-xl">
                  <Input
                    ref={newFolderInputRef}
                    value={newFolderName}
                    onChange={(e) => setNewFolderName(e.target.value)}
                    placeholder={t("cloud.folder_name")}
                    className="mb-2 text-xs"
                    onKeyDown={(e) => { if (e.key === "Enter") void createFolder(); if (e.key === "Escape") { setNewFolderOpen(false); setNewFolderName(""); } }}
                  />
                  <div className="flex justify-end gap-2">
                    <Button size="sm" variant="ghost" onClick={() => { setNewFolderOpen(false); setNewFolderName(""); }}>{t("common.cancel")}</Button>
                    <Button size="sm" onClick={() => void createFolder()}>{t("common.confirm")}</Button>
                  </div>
                </div>
              </>
            )}
          </div>
          <input
            ref={fileRef}
            type="file"
            multiple
            className="hidden"
            onChange={(e) => { void upload(e.target.files); e.target.value = ""; }}
          />
          <Button size="sm" disabled={busy} onClick={() => fileRef.current?.click()}>
            <CloudUpload className="size-3.5" /> {busy ? t("cloud.uploading") : t("cloud.upload")}
          </Button>
        </div>

        {/* 分类 tabs */}
        <div className="flex items-center gap-1 overflow-x-auto px-5 pb-2 scrollbar-hide">
          {TABS.map((tb) => (
            <button
              key={tb.key}
              onClick={() => setTab(tb.key)}
              className={cn(
                "shrink-0 rounded-full border px-3 py-0.5 text-[11px] cursor-pointer transition-colors",
                tab === tb.key ? "border-accent-500 text-accent-400" : "border-ink-700 text-ink-300 hover:text-ink-100"
              )}
            >
              {t(tb.label)}
            </button>
          ))}
        </div>
      </div>

      {/* 面包屑 + 批量操作栏 */}
      <div className="flex items-center justify-between border-b border-ink-700 bg-ink-900 px-5 py-1.5">
        <div className="flex min-w-0 items-center gap-1 text-[12px] text-ink-300">
          <button onClick={() => jumpTo(-1)} className="rounded px-1 py-0.5 hover:bg-ink-850 hover:text-ink-100 cursor-pointer">{t("cloud.root")}</button>
          {folderStack.map((fd, idx) => (
            <div key={fd.id} className="flex items-center gap-1">
              <ChevronRight className="size-3 text-ink-500" />
              <button onClick={() => jumpTo(idx)} className="truncate rounded px-1 py-0.5 hover:bg-ink-850 hover:text-ink-100 cursor-pointer">{fd.name}</button>
            </div>
          ))}
        </div>
        {selected.size > 0 && (
          <div className="flex items-center gap-2">
            <span className="text-xs font-medium text-accent-400">{t("cloud.selected_count").replace("{n}", String(selected.size))}</span>
            <MoveDropdown />
            <button onClick={() => void batchDelete()} title={t("cloud.batch_delete")} className="rounded p-1.5 text-ink-400 hover:bg-ink-850 hover:text-danger cursor-pointer">
              <Trash2 className="size-3.5" />
            </button>
            <button onClick={() => setSelected(new Set())} title={t("common.clear")} className="rounded p-1.5 text-ink-400 hover:bg-ink-850 hover:text-ink-100 cursor-pointer">
              <X className="size-3.5" />
            </button>
          </div>
        )}
      </div>

      {/* 用量条 */}
      {usage && (
        <div className="border-b border-ink-700 bg-ink-900 px-5 py-2">
          <div className="flex items-center justify-between text-[11px] text-ink-400">
            <span>
              {t("cloud.usage")} {fmtBytes(usage.used_bytes)} · {t("cloud.count").replace("{n}", String(usage.file_count))}
            </span>
            <span>
              {t("cloud.rule")
                .replace("{max}", fmtBytes(usage.max_file_bytes))
                .replace("{ttl}", String(usage.ttl_days))
                .replace("{retain}", String(usage.retain_days))}
            </span>
          </div>
          {usage.cloud_quota_bytes > 0 && (
            <div className="mt-1.5 flex items-center gap-2 text-[11px] text-ink-400">
              <span className="h-1.5 w-24 overflow-hidden rounded bg-ink-800">
                <span
                  className={`block h-full rounded ${usage.used_bytes / usage.cloud_quota_bytes > 0.8 ? "bg-danger" : "bg-accent-500"}`}
                  style={{ width: `${Math.min(100, (usage.used_bytes / usage.cloud_quota_bytes) * 100)}%` }}
                />
              </span>
              <span>{fmtBytes(usage.used_bytes)} / {fmtBytes(usage.cloud_quota_bytes)}</span>
            </div>
          )}
        </div>
      )}

      <div
        className="flex-1 overflow-y-auto p-5"
        onDragOver={(e) => e.preventDefault()}
        onDrop={(e) => { e.preventDefault(); void upload(e.dataTransfer.files); }}
      >
        {!hasContent ? (
          <EmptyState icon={<CloudUpload className="size-10" />} title={t("cloud.empty")} hint={t("cloud.empty_hint")} />
        ) : view === "list" ? (
          <div className="space-y-1.5">
            {/* 表头 */}
            <div className="flex items-center gap-3 rounded-card border border-ink-700 bg-ink-850 px-4 py-2 text-[11px] font-medium text-ink-400">
              <button onClick={toggleSelectAll} className="shrink-0 cursor-pointer">
                {allSelected ? <CheckSquare className="size-4 text-accent-400" /> : <Square className="size-4" />}
              </button>
              <div className="min-w-0 flex-1">{t("cloud.col_name")}</div>
              <div className="w-20 shrink-0 text-right">{t("cloud.col_size")}</div>
              <div className="w-28 shrink-0 text-right">{t("cloud.col_updated")}</div>
              <div className="w-28 shrink-0 text-right">{t("cloud.col_expiry")}</div>
              <div className="w-36 shrink-0 text-right">{t("cloud.col_action")}</div>
            </div>
            {/* 文件夹行 */}
            {visibleFolders.map((fd) => (
              <div
                key={`folder-${fd.id}`}
                onDoubleClick={() => enterFolder(fd)}
                className="flex cursor-pointer items-center gap-3 rounded-card border border-ink-700 bg-ink-900 px-4 py-2.5 hover:bg-ink-850"
              >
                <div className="size-4 shrink-0" />
                <Folder className="size-4 shrink-0 text-accent-400" />
                <div className="min-w-0 flex-1">
                  {renamingFolder === fd.id ? (
                    <Input
                      value={folderDraft}
                      autoFocus
                      onChange={(e) => setFolderDraft(e.target.value)}
                      onBlur={() => void submitFolderRename()}
                      onKeyDown={(e) => { if (e.key === "Enter") void submitFolderRename(); if (e.key === "Escape") { setRenamingFolder(null); setFolderDraft(""); } }}
                      className="max-w-80 py-1 text-xs"
                    />
                  ) : (
                    <div className="truncate text-[13px] font-medium text-ink-100">{fd.name}</div>
                  )}
                </div>
                <div className="w-20 shrink-0 text-right text-[11px] text-ink-400">-</div>
                <div className="w-28 shrink-0 text-right text-[11px] text-ink-400">{fmtDate(fd.updated_at)}</div>
                <div className="w-28 shrink-0 text-right text-[11px] text-ink-400">-</div>
                <div className="flex w-36 shrink-0 justify-end gap-0.5">{folderActions(fd)}</div>
              </div>
            ))}
            {/* 文件行 */}
            {filteredFiles.map((f) => (
              <div key={f.id} className="flex items-center gap-3 rounded-card border border-ink-700 bg-ink-900 px-4 py-2.5">
                <button
                  onClick={() => {
                    setSelected((prev) => {
                      const n = new Set(prev);
                      if (n.has(f.id)) n.delete(f.id); else n.add(f.id);
                      return n;
                    });
                  }}
                  className="shrink-0 cursor-pointer"
                >
                  {selected.has(f.id) ? <CheckSquare className="size-4 text-accent-400" /> : <Square className="size-4" />}
                </button>
                {typeIcon(f)}
                <div className="min-w-0 flex-1">
                  {renamingFile === f.id ? (
                    <Input
                      value={fileDraft}
                      autoFocus
                      onChange={(e) => setFileDraft(e.target.value)}
                      onBlur={() => void submitRename()}
                      onKeyDown={(e) => { if (e.key === "Enter") void submitRename(); if (e.key === "Escape") { setRenamingFile(0); setFileDraft(""); } }}
                      className="max-w-80 py-1 text-xs"
                    />
                  ) : (
                    <div className="truncate text-[13px] font-medium text-ink-100">{f.filename}</div>
                  )}
                  <div className="truncate text-[11px] text-ink-400">
                    {fmtBytes(f.size_bytes)} · {fmtDate(f.created_at)} · {expiryText(f)} · {t("cloud.downloads").replace("{n}", String(f.download_count))}
                  </div>
                </div>
                <div className="w-20 shrink-0 text-right text-[12px] text-ink-200">{fmtBytes(f.size_bytes)}</div>
                <div className="w-28 shrink-0 text-right text-[11px] text-ink-400">{fmtDate(f.updated_at)}</div>
                <div className="w-28 shrink-0 text-right text-[11px] text-ink-400">{expiryText(f)}</div>
                <div className="flex w-36 shrink-0 justify-end gap-0.5">{fileActions(f)}</div>
              </div>
            ))}
          </div>
        ) : (
          <div className="grid grid-cols-2 gap-2 md:grid-cols-3 xl:grid-cols-4">
            {visibleFolders.map((fd) => (
              <div
                key={`folder-${fd.id}`}
                onDoubleClick={() => enterFolder(fd)}
                className="flex cursor-pointer flex-col gap-2 rounded-card border border-ink-700 bg-ink-900 p-3 hover:bg-ink-850"
              >
                <div className="flex items-center gap-2">
                  <Folder className="size-5 shrink-0 text-accent-400" />
                  {renamingFolder === fd.id ? (
                    <Input
                      value={folderDraft}
                      autoFocus
                      onChange={(e) => setFolderDraft(e.target.value)}
                      onBlur={() => void submitFolderRename()}
                      onKeyDown={(e) => { if (e.key === "Enter") void submitFolderRename(); if (e.key === "Escape") { setRenamingFolder(null); setFolderDraft(""); } }}
                      className="h-7 flex-1 text-xs"
                    />
                  ) : (
                    <span className="min-w-0 flex-1 truncate text-xs font-medium text-ink-100">{fd.name}</span>
                  )}
                </div>
                <div className="flex items-center justify-end gap-0.5">{folderActions(fd)}</div>
              </div>
            ))}
            {filteredFiles.map((f) => (
              <div key={f.id} className="flex flex-col gap-2 rounded-card border border-ink-700 bg-ink-900 p-3">
                <div className="flex items-center gap-2">
                  <button
                    onClick={() => {
                      setSelected((prev) => {
                        const n = new Set(prev);
                        if (n.has(f.id)) n.delete(f.id); else n.add(f.id);
                        return n;
                      });
                    }}
                    className="shrink-0 cursor-pointer"
                  >
                    {selected.has(f.id) ? <CheckSquare className="size-4 text-accent-400" /> : <Square className="size-4" />}
                  </button>
                  {typeIcon(f)}
                  <span className="min-w-0 flex-1 truncate text-xs font-medium text-ink-100">{f.filename}</span>
                </div>
                <div className="text-[11px] text-ink-400">
                  {fmtBytes(f.size_bytes)} · {expiryText(f)}
                </div>
                <div className="flex items-center justify-end gap-0.5">{fileActions(f)}</div>
              </div>
            ))}
          </div>
        )}
      </div>

      {confirmDel && (
        <ConfirmModal
          title={`${t("common.delete")} ${confirmDel.filename}?`}
          message={t("cloud.delete_confirm")}
          confirmLabel={t("common.confirm")}
          cancelLabel={t("common.cancel")}
          onConfirm={() => void remove(confirmDel)}
          onClose={() => setConfirmDel(null)}
        />
      )}
      {confirmDelFolder && (
        <ConfirmModal
          title={`${t("cloud.delete_folder")} ${confirmDelFolder.name}?`}
          message={isFolderEmpty(confirmDelFolder.id) ? t("cloud.delete_folder_confirm") : t("cloud.delete_folder_nonempty")}
          confirmLabel={t("common.confirm")}
          cancelLabel={t("common.cancel")}
          onConfirm={() => void deleteFolder(confirmDelFolder)}
          onClose={() => setConfirmDelFolder(null)}
        />
      )}
    </div>
  );
}
