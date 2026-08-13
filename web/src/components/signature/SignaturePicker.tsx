import { useMemo } from "react";
import { Plus } from "lucide-react";
import { Button, cn, Avatar } from "@/components/ui";
import { useI18n } from "@/i18n";
import { type SignatureItem, parseMetadata, sigPlainText } from "./SignatureTypes";

interface SignaturePickerProps {
  signatures: SignatureItem[];
  active: number | null; // null=不使用签名
  onSelect: (id: number | null) => void;
  onEdit: (sig: SignatureItem) => void;
  onDelete: (sig: SignatureItem) => void;
  onNew: () => void;
  onConfirm: () => void;
  onCancel: () => void;
  onSetDefault: (sig: SignatureItem, scene: "new" | "reply" | "forward", value: boolean) => void;
}

export function SignaturePicker({
  signatures,
  active,
  onSelect,
  onEdit,
  onDelete,
  onNew,
  onConfirm,
  onCancel,
  onSetDefault,
}: SignaturePickerProps) {
  const { t } = useI18n();
  const selectedSig = useMemo(() => signatures.find((s) => s.id === active), [signatures, active]);

  return (
    <div className="flex h-full flex-col overflow-hidden bg-ink-900">
      <div className="flex-1 overflow-y-auto p-4">
        <div className="space-y-1">
          {/* 不使用签名 */}
          <button
            onClick={() => onSelect(null)}
            className={cn(
              "flex w-full items-center gap-3 rounded-lg px-3 py-2.5 text-left transition-colors cursor-pointer",
              active === null ? "bg-ink-850" : "hover:bg-ink-850"
            )}
          >
            <Radio checked={active === null} />
            <span className="text-sm font-medium text-ink-200">{t("compose.sig_none")}</span>
          </button>

          {signatures.map((s) => (
            <SignatureRow
              key={s.id}
              sig={s}
              checked={active === s.id}
              onSelect={() => onSelect(s.id)}
              onEdit={() => onEdit(s)}
              onDelete={() => onDelete(s)}
            />
          ))}
        </div>
      </div>

      {/* 应用到 */}
      {selectedSig && (
        <div className="shrink-0 border-t border-ink-700 px-4 py-3">
          <div className="mb-2 text-xs text-ink-400">{t("compose.sig_apply")}</div>
          <div className="flex flex-wrap items-center gap-4 text-xs text-ink-300">
            <Checkbox label={t("compose.sig_apply_new")} checked={selectedSig.is_default_new} onChange={(v) => onSetDefault(selectedSig, "new", v)} />
            <Checkbox label={t("compose.sig_apply_reply")} checked={selectedSig.is_default_reply} onChange={(v) => onSetDefault(selectedSig, "reply", v)} />
            <Checkbox label={t("compose.sig_apply_forward")} checked={selectedSig.is_default_forward} onChange={(v) => onSetDefault(selectedSig, "forward", v)} />
          </div>
        </div>
      )}

      {/* 底部 */}
      <div className="flex shrink-0 items-center justify-between border-t border-ink-700 px-4 py-3">
        <Button size="sm" variant="outline" onClick={onNew}>
          <Plus className="size-3.5" /> {t("compose.sig_new")}
        </Button>
        <div className="flex items-center gap-2">
          <Button size="sm" onClick={onConfirm}>{t("common.confirm")}</Button>
          <Button size="sm" variant="outline" onClick={onCancel}>{t("common.cancel")}</Button>
        </div>
      </div>
    </div>
  );
}

function SignatureRow({
  sig,
  checked,
  onSelect,
  onEdit,
  onDelete,
}: {
  sig: SignatureItem;
  checked: boolean;
  onSelect: () => void;
  onEdit: () => void;
  onDelete: () => void;
}) {
  const { t } = useI18n();
  const meta = useMemo(() => parseMetadata(sig.metadata), [sig.metadata]);
  const lines: string[] = [];
  if (meta.info.title) lines.push(meta.info.title);
  if (meta.info.company) lines.push(meta.info.company);
  if (meta.info.phone) lines.push(meta.info.phone);
  if (meta.info.email) lines.push(meta.info.email);
  if (meta.info.address) lines.push(meta.info.address);
  if (meta.info.website) lines.push(meta.info.website);

  return (
    <div className={cn("flex items-start gap-3 rounded-lg px-3 py-3 transition-colors", checked ? "bg-ink-850" : "hover:bg-ink-850")}>
      <button onClick={onSelect} className="mt-1 cursor-pointer">
        <Radio checked={checked} />
      </button>
      <button onClick={onSelect} className="min-w-0 flex-1 cursor-pointer text-left">
        <div className="flex items-start gap-3">
          {meta.style !== "style3" && meta.style !== "custom" && (
            <Avatar name={meta.info.name || sig.name} size={44} src={meta.avatar} />
          )}
          <div className="min-w-0 flex-1">
            <div className="truncate text-sm font-semibold text-ink-100">{meta.info.name || sig.name}</div>
            {lines.length > 0 && (
              <div className="mt-1 space-y-0.5">
                {lines.slice(0, 6).map((line, i) => (
                  <div key={i} className="truncate text-xs text-ink-400">{line}</div>
                ))}
              </div>
            )}
            {lines.length === 0 && sig.html && (
              <div className="mt-1 line-clamp-2 text-xs text-ink-400">{sigPlainText(sig.html)}</div>
            )}
          </div>
        </div>
      </button>
      <div className="flex shrink-0 flex-col items-end gap-1">
        <button onClick={onEdit} className="text-xs text-accent-400 hover:underline cursor-pointer">{t("compose.sig_edit")}</button>
        <button onClick={onDelete} className="text-xs text-danger hover:underline cursor-pointer">{t("common.delete")}</button>
      </div>
    </div>
  );
}

function Radio({ checked }: { checked: boolean }) {
  return (
    <span className={cn("flex size-4 shrink-0 items-center justify-center rounded-full border", checked ? "border-accent-500" : "border-ink-600")}>
      {checked && <span className="size-2 rounded-full bg-accent-500" />}
    </span>
  );
}

function Checkbox({ label, checked, onChange }: { label: string; checked: boolean; onChange: (v: boolean) => void }) {
  return (
    <label className="flex items-center gap-1.5 cursor-pointer select-none">
      <input type="checkbox" checked={checked} onChange={(e) => onChange(e.target.checked)} className="size-3.5 accent-accent-500" />
      <span>{label}</span>
    </label>
  );
}
