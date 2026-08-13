import { useEffect, useState } from "react";
import { Plus, X, RotateCcw } from "lucide-react";
import { Button, Input, cn } from "@/components/ui";
import { useI18n } from "@/i18n";
import type { SearchFilterOpts, MailLabel, ExternalAccount } from "@/api/client";
import { api } from "@/api/client";

// 高级搜索多值条件行:回车/「+」加值,chip 可移除;行内 OR、行间 AND
function MultiRow({
  label,
  values,
  onChange,
}: {
  label: string;
  values?: string[];
  onChange: (v: string[]) => void;
}) {
  const [text, setText] = useState("");
  const add = () => {
    const v = text.trim();
    if (!v) return;
    onChange([...(values ?? []), v]);
    setText("");
  };
  return (
    <div>
      <label className="mb-1 block text-[11px] font-medium text-ink-400">{label}</label>
      <div className="flex gap-1">
        <Input
          value={text}
          onChange={(e) => setText(e.target.value)}
          onKeyDown={(e) => {
            if (e.key === "Enter") {
              e.preventDefault();
              add();
            }
          }}
          className="py-1.5 text-xs"
        />
        <button
          onClick={add}
          title="+"
          className="shrink-0 rounded-lg border border-ink-700 p-1.5 text-ink-400 hover:text-accent-400 cursor-pointer"
        >
          <Plus className="size-3.5" />
        </button>
      </div>
      {(values ?? []).length > 0 && (
        <div className="mt-1 flex flex-wrap gap-1">
          {(values ?? []).map((v, i) => (
            <button
              key={`${v}-${i}`}
              onClick={() => onChange((values ?? []).filter((_, j) => j !== i))}
              className="flex items-center gap-1 rounded-full border border-ink-700 bg-ink-950 px-2 py-0.5 text-[10px] text-ink-300 hover:border-accent-500 hover:text-accent-400 cursor-pointer"
            >
              {v} <X className="size-2.5" />
            </button>
          ))}
        </div>
      )}
    </div>
  );
}

// FilterPanel:高级搜索面板(草稿式,点「应用」生效)。
// 自图标轨移入列表头「管理」弹层,与排序/分组整合为单一入口。
export default function FilterPanel({
  draft,
  onChange,
  onApply,
  onClear,
}: {
  draft: SearchFilterOpts;
  onChange: (f: SearchFilterOpts) => void;
  onApply: () => void;
  onClear: () => void;
}) {
  const { t } = useI18n();
  const [labels, setLabels] = useState<MailLabel[]>([]);
  const [accounts, setAccounts] = useState<ExternalAccount[]>([]);

  useEffect(() => {
    api.get<MailLabel[]>("/labels?account_id=0").then((ls) => setLabels(ls ?? [])).catch(() => {});
    api.get<ExternalAccount[]>("/external-accounts").then((as) => setAccounts(as ?? [])).catch(() => {});
  }, []);

  return (
    <div className="space-y-3">
      {([
        ["from", t("search.filter_from")],
        ["to", t("search.filter_to")],
        ["subject", t("search.subject")],
        ["body", t("search.body")],
        ["attach", t("search.attach")],
      ] as [keyof SearchFilterOpts, string][]).map(([k, label]) => (
        <MultiRow
          key={k as string}
          label={`${label} · ${t("search.contains")}`}
          values={draft[k] as string[] | undefined}
          onChange={(v) => onChange({ ...draft, [k]: v })}
        />
      ))}
      {/* 标签条件(命中任一) */}
      {labels.length > 0 && (
        <div>
          <label className="mb-1 block text-[11px] font-medium text-ink-400">{t("search.labels")}</label>
          <div className="max-h-24 space-y-0.5 overflow-y-auto rounded-lg border border-ink-700 bg-ink-950 p-1.5">
            {labels.map((l) => (
              <button
                key={l.id}
                onClick={() => {
                  const cur = draft.labelIds ?? [];
                  onChange({ ...draft, labelIds: cur.includes(l.id) ? cur.filter((x) => x !== l.id) : [...cur, l.id] });
                }}
                className="flex w-full items-center gap-1.5 rounded px-1.5 py-0.5 text-left text-[11px] text-ink-200 hover:bg-ink-850 cursor-pointer"
              >
                <span className={cn("block size-2.5 rounded-full", (draft.labelIds ?? []).includes(l.id) ? "ring-2 ring-accent-500" : "")} style={{ backgroundColor: l.color }} />
                <span className="truncate">{l.name}</span>
              </button>
            ))}
          </div>
        </div>
      )}
      <div className="grid grid-cols-2 gap-2">
        <div>
          <label className="mb-1 block text-[11px] font-medium text-ink-400">{t("search.account")}</label>
          <select
            value={draft.externalId ?? 0}
            onChange={(e) => onChange({ ...draft, externalId: Number(e.target.value) || undefined })}
            className="w-full rounded-lg border border-ink-700 bg-ink-950 px-2 py-1.5 text-xs text-ink-100 outline-none focus:border-accent-500"
          >
            <option value={0}>{t("search.account_all")}</option>
            <option value={-1}>{t("search.account_local")}</option>
            {accounts.map((a) => (
              <option key={a.id} value={a.id}>{a.username}@{a.host}</option>
            ))}
          </select>
        </div>
        <div>
          <label className="mb-1 block text-[11px] font-medium text-ink-400">{t("search.filter_folder")}</label>
          <select
            value={draft.folder ?? ""}
            onChange={(e) => onChange({ ...draft, folder: e.target.value || undefined })}
            className="w-full rounded-lg border border-ink-700 bg-ink-950 px-2 py-1.5 text-xs text-ink-100 outline-none focus:border-accent-500"
          >
            <option value="">{t("search.filter_all")}</option>
            {["inbox", "sent", "drafts", "trash", "spam", "archive"].map((k) => (
              <option key={k} value={k}>{t(`folder.${k}`)}</option>
            ))}
          </select>
        </div>
      </div>
      <div className="grid grid-cols-2 gap-2">
        <div>
          <label className="mb-1 block text-[11px] font-medium text-ink-400">{t("search.filter_since")}</label>
          <Input type="date" value={draft.since ?? ""} onChange={(e) => onChange({ ...draft, since: e.target.value })} className="py-1.5 text-xs" />
        </div>
        <div>
          <label className="mb-1 block text-[11px] font-medium text-ink-400">{t("search.filter_before")}</label>
          <Input type="date" value={draft.before ?? ""} onChange={(e) => onChange({ ...draft, before: e.target.value })} className="py-1.5 text-xs" />
        </div>
      </div>
      <div className="grid grid-cols-3 gap-2">
        <div>
          <label className="mb-1 block text-[11px] font-medium text-ink-400">{t("search.filter_attach")}</label>
          <select
            value={draft.hasAttach === undefined ? "" : draft.hasAttach ? "1" : "0"}
            onChange={(e) => onChange({ ...draft, hasAttach: e.target.value === "" ? undefined : e.target.value === "1" })}
            className="w-full rounded-lg border border-ink-700 bg-ink-950 px-2 py-1.5 text-xs text-ink-100 outline-none focus:border-accent-500"
          >
            <option value="">{t("search.scope_any")}</option>
            <option value="1">{t("search.filter_attach_yes")}</option>
            <option value="0">{t("search.filter_attach_no")}</option>
          </select>
        </div>
        <div>
          <label className="mb-1 block text-[11px] font-medium text-ink-400">{t("search.unread_scope")}</label>
          <select
            value={draft.unread === undefined ? "" : draft.unread ? "1" : "0"}
            onChange={(e) => onChange({ ...draft, unread: e.target.value === "" ? undefined : e.target.value === "1" })}
            className="w-full rounded-lg border border-ink-700 bg-ink-950 px-2 py-1.5 text-xs text-ink-100 outline-none focus:border-accent-500"
          >
            <option value="">{t("search.scope_any")}</option>
            <option value="1">{t("search.only_unread")}</option>
            <option value="0">{t("search.only_read")}</option>
          </select>
        </div>
        <div>
          <label className="mb-1 block text-[11px] font-medium text-ink-400">{t("search.flag_scope")}</label>
          <select
            value={draft.important === undefined ? "" : draft.important ? "1" : "0"}
            onChange={(e) => onChange({ ...draft, important: e.target.value === "" ? undefined : e.target.value === "1" })}
            className="w-full rounded-lg border border-ink-700 bg-ink-950 px-2 py-1.5 text-xs text-ink-100 outline-none focus:border-accent-500"
          >
            <option value="">{t("search.scope_any")}</option>
            <option value="1">{t("search.flag_yes")}</option>
            <option value="0">{t("search.flag_no")}</option>
          </select>
        </div>
      </div>
      <div className="flex items-center justify-between pt-1">
        <button
          onClick={onClear}
          className="flex items-center gap-1 text-[11px] text-ink-400 hover:text-ink-100 cursor-pointer"
        >
          <RotateCcw className="size-3" /> {t("search.clear")}
        </button>
        <div className="flex gap-2">
          <Button size="sm" onClick={onApply}>{t("search.apply")}</Button>
        </div>
      </div>
    </div>
  );
}
