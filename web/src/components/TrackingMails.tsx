import { useEffect, useState } from "react";
import { Eye, Search, Flag, MailOpen, Mail, ChevronLeft, ChevronRight, RotateCcw } from "lucide-react";
import { api, type TrackingMail, type TrackingListResp } from "@/api/client";
import { Input, Button, EmptyState, toast, cn } from "@/components/ui";
import { useI18n } from "@/i18n";

const PAGE_SIZE = 20;

type StatusFilter = "all" | "read" | "unread";

function fmtDate(s: string, locale: string) {
  if (!s) return "-";
  const d = new Date(s);
  if (Number.isNaN(d.getTime())) return s;
  return d.toLocaleString(locale, {
    year: "numeric",
    month: "2-digit",
    day: "2-digit",
    hour: "2-digit",
    minute: "2-digit",
  });
}

export default function TrackingMails({ onOpenMail }: { onOpenMail?: (id: number) => void }) {
  const { t, lang } = useI18n();
  const locale = lang === "zh" ? "zh-CN" : "en-US";

  const [items, setItems] = useState<TrackingMail[]>([]);
  const [total, setTotal] = useState(0);
  const [listTotal, setListTotal] = useState(0);
  const [readTotal, setReadTotal] = useState(0);
  const [unreadTotal, setUnreadTotal] = useState(0);
  const [page, setPage] = useState(1);
  const [loading, setLoading] = useState(false);
  const [search, setSearch] = useState("");
  const [status, setStatus] = useState<StatusFilter>("all");
  const [importantOnly, setImportantOnly] = useState(false);

  async function load() {
    setLoading(true);
    try {
      const params = new URLSearchParams();
      params.set("page", String(page));
      params.set("size", String(PAGE_SIZE));
      if (status !== "all") params.set("status", status);
      if (importantOnly) params.set("important", "1");
      if (search.trim()) params.set("search", search.trim());
      const data = await api.get<TrackingListResp>(`/tracking?${params.toString()}`);
      setItems(data.items ?? []);
      setTotal(data.total ?? 0);
      setListTotal(data.list_total ?? data.total ?? 0);
      setReadTotal(data.read_total ?? 0);
      setUnreadTotal(data.unread_total ?? 0);
    } catch (e) {
      toast(e instanceof Error ? e.message : t("tracking.load_err"));
    } finally {
      setLoading(false);
    }
  }

  useEffect(() => {
    load();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [page, status, importantOnly]);

  // 搜索输入防抖:300ms
  useEffect(() => {
    const timer = setTimeout(() => {
      if (page !== 1) setPage(1);
      else load();
    }, 300);
    return () => clearTimeout(timer);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [search]);

  const totalPages = Math.max(1, Math.ceil(listTotal / PAGE_SIZE));

  return (
    <div className="flex h-full flex-col">
      {/* 顶部标题 + 搜索 */}
      <div className="flex flex-col gap-3 border-b border-ink-700 bg-ink-900 px-5 py-3">
        <div className="flex items-center gap-3">
          <Eye className="size-4 text-accent-400" />
          <div className="text-[15px] font-semibold text-ink-100">{t("tracking.title")}</div>
          <div className="relative ml-auto w-56">
            <Search className="absolute left-3 top-1/2 size-3.5 -translate-y-1/2 text-ink-400" />
            <Input
              value={search}
              onChange={(e) => setSearch(e.target.value)}
              placeholder={t("tracking.search")}
              className="py-1.5 pl-8 text-xs"
            />
          </div>
          <Button size="sm" variant="outline" disabled={loading} onClick={() => void load()}>
            <RotateCcw className={cn("size-3.5", loading && "animate-spin")} />
            {t("common.refresh")}
          </Button>
        </div>

        {/* 统计卡片 */}
        <div className="flex items-center gap-3">
          <button
            onClick={() => { setStatus("all"); setPage(1); }}
            className={cn(
              "flex flex-1 items-center justify-between rounded-card border px-3 py-2 transition-colors cursor-pointer",
              status === "all" ? "border-accent-500 bg-ink-850" : "border-ink-700 bg-ink-900 hover:bg-ink-850"
            )}
          >
            <span className="text-xs text-ink-400">{t("tracking.status_all")}</span>
            <span className="text-lg font-semibold text-ink-100">{total}</span>
          </button>
          <button
            onClick={() => { setStatus("read"); setPage(1); }}
            className={cn(
              "flex flex-1 items-center justify-between rounded-card border px-3 py-2 transition-colors cursor-pointer",
              status === "read" ? "border-accent-500 bg-ink-850" : "border-ink-700 bg-ink-900 hover:bg-ink-850"
            )}
          >
            <span className="text-xs text-ink-400">{t("tracking.status_read")}</span>
            <span className="text-lg font-semibold text-accent-400">{readTotal}</span>
          </button>
          <button
            onClick={() => { setStatus("unread"); setPage(1); }}
            className={cn(
              "flex flex-1 items-center justify-between rounded-card border px-3 py-2 transition-colors cursor-pointer",
              status === "unread" ? "border-accent-500 bg-ink-850" : "border-ink-700 bg-ink-900 hover:bg-ink-850"
            )}
          >
            <span className="text-xs text-ink-400">{t("tracking.status_unread")}</span>
            <span className="text-lg font-semibold text-ink-100">{unreadTotal}</span>
          </button>
        </div>
      </div>

      {/* 筛选栏 */}
      <div className="flex items-center justify-between border-b border-ink-700 bg-ink-900 px-5 py-2">
        <div className="flex items-center gap-2">
          <span className="rounded-full border border-accent-500 px-3 py-0.5 text-[11px] text-accent-400">
            {t("tracking.sent")}
          </span>
          <button
            onClick={() => { setImportantOnly((v) => !v); setPage(1); }}
            className={cn(
              "flex items-center gap-1 rounded-full border px-3 py-0.5 text-[11px] cursor-pointer transition-colors",
              importantOnly ? "border-accent-500 text-accent-400" : "border-ink-700 text-ink-400 hover:text-ink-100"
            )}
            title={t("tracking.important_only")}
          >
            <Flag className="size-3" />
            {t("tracking.important_only")}
          </button>
        </div>
        <div className="text-xs text-ink-400">
          {t("list.total").replace("{n}", String(listTotal))}
        </div>
      </div>

      {/* 列表 */}
      <div className="flex-1 overflow-y-auto p-5">
        {items.length === 0 ? (
          <EmptyState
            icon={<Eye className="size-10" />}
            title={t("tracking.empty")}
            hint={t("tracking.empty_hint")}
          />
        ) : (
          <div className="space-y-1.5">
            {/* 表头 */}
            <div className="flex items-center gap-3 rounded-card border border-ink-700 bg-ink-850 px-4 py-2 text-[11px] font-medium text-ink-400">
              <div className="min-w-0 flex-[2]">{t("tracking.col_subject")}</div>
              <div className="w-40 shrink-0">{t("tracking.col_recipient")}</div>
              <div className="w-32 shrink-0">{t("tracking.col_date")}</div>
              <div className="w-20 shrink-0 text-center">{t("tracking.col_important")}</div>
              <div className="w-28 shrink-0 text-right">{t("tracking.col_status")}</div>
            </div>
            {/* 行 */}
            {items.map((it) => (
              <div
                key={it.id}
                className="flex items-center gap-3 rounded-card border border-ink-700 bg-ink-900 px-4 py-2.5 hover:bg-ink-850"
              >
                <button
                  onClick={() => it.mail_id > 0 && onOpenMail?.(it.mail_id)}
                  disabled={it.mail_id <= 0}
                  className="min-w-0 flex-[2] truncate text-left text-[13px] font-medium text-ink-100 disabled:cursor-default hover:underline"
                  title={it.subject || t("view.no_subject")}
                >
                  {it.subject || t("view.no_subject")}
                </button>
                <div className="w-40 shrink-0 truncate text-[12px] text-ink-200" title={it.recipient}>
                  {it.recipient}
                </div>
                <div className="w-32 shrink-0 text-[11px] text-ink-400">
                  {fmtDate(it.date, locale)}
                </div>
                <div className="flex w-20 shrink-0 justify-center">
                  {it.important ? (
                    <Flag className="size-4 text-accent-400" />
                  ) : (
                    <span className="text-[11px] text-ink-600">-</span>
                  )}
                </div>
                <div className="flex w-28 shrink-0 justify-end">
                  {it.is_read ? (
                    <span className="inline-flex items-center gap-1 text-[11px] text-accent-400">
                      <MailOpen className="size-3.5" />
                      {t("tracking.read")}
                    </span>
                  ) : (
                    <span className="inline-flex items-center gap-1 text-[11px] text-ink-400">
                      <Mail className="size-3.5" />
                      {t("tracking.unread")}
                    </span>
                  )}
                </div>
              </div>
            ))}
          </div>
        )}
      </div>

      {/* 分页 */}
      {listTotal > 0 && (
        <div className="flex items-center justify-between border-t border-ink-700 bg-ink-900 px-5 py-2">
          <div className="text-xs text-ink-400">
            {t("tracking.page_info").replace("{page}", String(page)).replace("{total}", String(totalPages))}
          </div>
          <div className="flex items-center gap-2">
            <Button
              size="sm"
              variant="outline"
              disabled={page <= 1 || loading}
              onClick={() => setPage((p) => Math.max(1, p - 1))}
            >
              <ChevronLeft className="size-3.5" /> {t("tracking.prev")}
            </Button>
            <Button
              size="sm"
              variant="outline"
              disabled={page >= totalPages || loading}
              onClick={() => setPage((p) => Math.min(totalPages, p + 1))}
            >
              {t("tracking.next")} <ChevronRight className="size-3.5" />
            </Button>
          </div>
        </div>
      )}
    </div>
  );
}
