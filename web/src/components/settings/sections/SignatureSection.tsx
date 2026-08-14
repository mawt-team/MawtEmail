import { useEffect, useMemo, useState } from "react";
import { Plus, PenLine, Trash2 } from "lucide-react";
import { api } from "@/api/client";
import { Button, Card, ConfirmModal, SlidePanel, toast, Avatar } from "@/components/ui";
import { sanitizeHtml } from "@/lib/sanitize";
import { useAuthStore } from "@/store/auth";
import { useI18n } from "@/i18n";
import { SignatureEditor } from "@/components/signature/SignatureEditor";
import { type SignatureItem, parseMetadata } from "@/components/signature/SignatureTypes";

// ---- 签名管理:设置中心入口(网易邮箱大师式列表 + 右侧编辑面板) ----
export default function SignaturePage() {
  const { t } = useI18n();
  const user = useAuthStore((s) => s.user);
  const [sigs, setSigs] = useState<SignatureItem[]>([]);
  const [editing, setEditing] = useState<SignatureItem | null>(null);
  const [isNew, setIsNew] = useState(false);
  const [delSig, setDelSig] = useState<SignatureItem | null>(null);

  async function load() {
    const r = await api.get<SignatureItem[]>("/signatures");
    setSigs(r ?? []);
  }
  useEffect(() => {
    load().catch(() => toast(t("signature.load_err")));
  }, []);

  function startNew() {
    setIsNew(true);
    setEditing({ id: 0, name: "", html: "", metadata: "{}", is_default_new: false, is_default_reply: false, is_default_forward: false });
  }

  function startEdit(s: SignatureItem) {
    setIsNew(false);
    setEditing(s);
  }

  async function save(sig: { id: number; name: string; html: string; metadata: string }) {
    const body = {
      name: sig.name,
      html: sig.html,
      metadata: sig.metadata,
      is_default_new: editing?.is_default_new ?? false,
      is_default_reply: editing?.is_default_reply ?? false,
      is_default_forward: editing?.is_default_forward ?? false,
    };
    try {
      if (isNew) {
        await api.post<SignatureItem>("/signatures", body);
      } else {
        await api.put<SignatureItem>(`/signatures/${sig.id}`, body);
      }
      setEditing(null);
      await load();
      toast(t("settings.saved"));
    } catch (e) {
      toast(e instanceof Error ? e.message : t("settings.save_failed"));
    }
  }

  async function doRemove(s: SignatureItem) {
    try {
      await api.del(`/signatures/${s.id}`);
      await load();
      toast(t("settings.saved"));
    } catch (e) {
      toast(e instanceof Error ? e.message : t("settings.save_failed"));
    }
  }

  async function setDefault(s: SignatureItem, scene: "new" | "reply" | "forward", value: boolean) {
    const next = { ...s, [scene === "new" ? "is_default_new" : scene === "reply" ? "is_default_reply" : "is_default_forward"]: value };
    try {
      await api.put(`/signatures/${s.id}`, {
        name: next.name,
        html: next.html,
        metadata: next.metadata,
        is_default_new: next.is_default_new,
        is_default_reply: next.is_default_reply,
        is_default_forward: next.is_default_forward,
      });
      await load();
      toast(t("settings.saved"));
    } catch (e) {
      toast(e instanceof Error ? e.message : t("settings.save_failed"));
    }
  }

  return (
    <>
      <Card>
        <div className="mb-3 flex items-center justify-between">
          <div>
            <div className="text-sm font-semibold text-ink-100">{t("signature.title")}</div>
            <div className="mt-0.5 text-[11px] text-ink-500">{t("signature.hint")}</div>
          </div>
          <Button size="sm" onClick={startNew}>
            <Plus className="size-3.5" /> {t("signature.new")}
          </Button>
        </div>
        {sigs.length === 0 ? (
          <div className="py-8 text-center text-xs text-ink-500">{t("signature.empty")}</div>
        ) : (
          <div className="space-y-2">
            {sigs.map((s) => (
              <SignatureListItem
                key={s.id}
                sig={s}
                onEdit={() => startEdit(s)}
                onDelete={() => setDelSig(s)}
                onSetDefault={(scene, v) => setDefault(s, scene, v)}
              />
            ))}
          </div>
        )}
      </Card>

      {editing && (
        <SlidePanel
          title={isNew ? t("signature.new") : t("signature.edit")}
          onClose={() => setEditing(null)}
          width={520}
        >
          <SignatureEditor
            signature={isNew ? undefined : editing}
            userDisplayName={user?.display_name || ""}
            onSave={save}
            onCancel={() => setEditing(null)}
          />
        </SlidePanel>
      )}

      {/* 删除签名二次确认 */}
      {delSig && (
        <ConfirmModal
          title={`${t("common.delete")} ${delSig.name}`}
          message={t("signature.delete_confirm")}
          confirmLabel={t("common.confirm")}
          cancelLabel={t("common.cancel")}
          onConfirm={() => {
            const s = delSig;
            setDelSig(null);
            void doRemove(s);
          }}
          onClose={() => setDelSig(null)}
        />
      )}
    </>
  );
}

function SignatureListItem({
  sig,
  onEdit,
  onDelete,
  onSetDefault,
}: {
  sig: SignatureItem;
  onEdit: () => void;
  onDelete: () => void;
  onSetDefault: (scene: "new" | "reply" | "forward", value: boolean) => void;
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
    <div className="flex items-start gap-3 rounded-lg border border-ink-700 bg-ink-900 px-4 py-3">
      {meta.style !== "style3" && meta.style !== "custom" ? (
        <Avatar name={meta.info.name || sig.name} size={44} src={meta.avatar} />
      ) : (
        <PenLine className="mt-1 size-4 shrink-0 text-accent-400" />
      )}
      <div className="min-w-0 flex-1">
        <div className="flex items-center gap-2 text-[13px] font-medium text-ink-100">
          {meta.info.name || sig.name}
          {sig.is_default_new && <span className="rounded-full bg-ink-800 px-1.5 py-0.5 text-[10px] text-accent-400">{t("signature.default_new")}</span>}
          {sig.is_default_reply && <span className="rounded-full bg-ink-800 px-1.5 py-0.5 text-[10px] text-accent-400">{t("signature.default_reply")}</span>}
          {sig.is_default_forward && <span className="rounded-full bg-ink-800 px-1.5 py-0.5 text-[10px] text-accent-400">{t("signature.default_forward")}</span>}
        </div>
        {lines.length > 0 && (
          <div className="mt-1 space-y-0.5">
            {lines.slice(0, 4).map((line, i) => (
              <div key={i} className="truncate text-xs text-ink-400">{line}</div>
            ))}
          </div>
        )}
        {lines.length === 0 && sig.html && (
          <div className="mt-1 max-h-16 overflow-hidden text-xs text-ink-400" dangerouslySetInnerHTML={{ __html: sanitizeHtml(sig.html) }} />
        )}
        <div className="mt-3 flex flex-wrap items-center gap-4 border-t border-ink-700 pt-2 text-xs text-ink-300">
          <span className="text-ink-400">{t("compose.sig_apply")}</span>
          <label className="flex items-center gap-1.5 cursor-pointer select-none">
            <input type="checkbox" checked={sig.is_default_new} onChange={(e) => onSetDefault("new", e.target.checked)} className="size-3.5 accent-accent-500" />
            {t("compose.sig_apply_new")}
          </label>
          <label className="flex items-center gap-1.5 cursor-pointer select-none">
            <input type="checkbox" checked={sig.is_default_reply} onChange={(e) => onSetDefault("reply", e.target.checked)} className="size-3.5 accent-accent-500" />
            {t("compose.sig_apply_reply")}
          </label>
          <label className="flex items-center gap-1.5 cursor-pointer select-none">
            <input type="checkbox" checked={sig.is_default_forward} onChange={(e) => onSetDefault("forward", e.target.checked)} className="size-3.5 accent-accent-500" />
            {t("compose.sig_apply_forward")}
          </label>
        </div>
      </div>
      <div className="flex shrink-0 flex-col gap-1">
        <button onClick={onEdit} className="rounded-md p-1.5 text-ink-400 hover:bg-ink-850 hover:text-ink-100 cursor-pointer" title={t("common.edit")}>
          <PenLine className="size-3.5" />
        </button>
        <button onClick={onDelete} className="rounded-md p-1.5 text-ink-400 hover:bg-ink-850 hover:text-danger cursor-pointer" title={t("common.delete")}>
          <Trash2 className="size-3.5" />
        </button>
      </div>
    </div>
  );
}
