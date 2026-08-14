import { useCallback, useEffect, useState } from "react";
import { Eye, KeyRound, Plus, RefreshCw, Trash2, ArrowLeft } from "lucide-react";
import { Card, Input, Button, Select, toast, Modal, ConfirmModal, cn } from "@/components/ui";
import { api, type Mail, type MailDetail } from "@/api/client";
import { sanitizeHtml, interceptRemoteImages } from "@/lib/sanitize";
import { useI18n } from "@/i18n";

// 委托访问(只读):授权他人查看我的邮件 / 查看他人授权给我的邮件。
// 后端端点:/delegations CRUD + /delegated/{grantor}/mails 列表与详情(只读,不标记已读)。

interface Delegation {
  id: number;
  grantor_id: number;
  grantor_name?: string; // shared:被授权人邮箱;received:授权人邮箱
  perm: string;
  expires_at?: string;
  created_at: string;
}

const EXPIRY_OPTIONS = [
  { v: 0, key: "deleg.expiry_forever" },
  { v: 7, key: "deleg.expiry_7d" },
  { v: 30, key: "deleg.expiry_30d" },
  { v: 90, key: "deleg.expiry_90d" },
] as const;

export default function DelegationPage() {
  const { t } = useI18n();
  const [shared, setShared] = useState<Delegation[]>([]);
  const [received, setReceived] = useState<Delegation[]>([]);
  const [loading, setLoading] = useState(false);
  const [email, setEmail] = useState("");
  const [expiry, setExpiry] = useState(0);
  const [grantBusy, setGrantBusy] = useState(false);
  const [revokeTarget, setRevokeTarget] = useState<Delegation | null>(null);
  // 查看弹窗:null=关闭;{grantorId, grantorName}
  const [viewer, setViewer] = useState<{ grantorId: number; grantorName: string } | null>(null);
  const [viewMails, setViewMails] = useState<Mail[]>([]);
  const [viewLoading, setViewLoading] = useState(false);
  const [viewMail, setViewMail] = useState<MailDetail | null>(null);

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const r = await api.get<{ shared: Delegation[]; received: Delegation[] }>("/delegations");
      setShared(r.shared ?? []);
      setReceived(r.received ?? []);
    } catch {
      toast(t("deleg.load_failed"));
    } finally {
      setLoading(false);
    }
  }, [t]);

  useEffect(() => { void load(); }, [load]);

  async function grant() {
    const addr = email.trim();
    if (!addr) {
      toast(t("deleg.grantee_required"));
      return;
    }
    setGrantBusy(true);
    try {
      await api.post("/delegations", { email: addr, expires_at: expiry > 0 ? Math.floor(Date.now() / 1000) + expiry * 86400 : null });
      toast(t("deleg.granted"));
      setEmail("");
      await load();
    } catch (e) {
      toast(e instanceof Error ? e.message : t("deleg.grant_failed"));
    } finally {
      setGrantBusy(false);
    }
  }

  async function revoke(d: Delegation) {
    try {
      await api.del(`/delegations?grantee=${encodeURIComponent(d.grantor_name ?? "")}`);
      toast(t("deleg.revoked"));
      setRevokeTarget(null);
      await load();
    } catch (e) {
      toast(e instanceof Error ? e.message : t("deleg.revoke_failed"));
    }
  }

  // 打开被委托邮箱的邮件列表(收件箱;只读)
  const openViewer = async (d: Delegation) => {
    setViewer({ grantorId: d.grantor_id, grantorName: d.grantor_name ?? "" });
    setViewMails([]);
    setViewMail(null);
    setViewLoading(true);
    try {
      const r = await api.get<{ items: Mail[]; total: number }>(`/delegated/${d.grantor_id}/mails?folder=inbox&size=50`);
      setViewMails(r.items ?? []);
    } catch {
      toast(t("deleg.load_failed"));
    } finally {
      setViewLoading(false);
    }
  };

  const openDetail = async (id: number) => {
    if (!viewer) return;
    try {
      const d = await api.get<MailDetail>(`/delegated/${viewer.grantorId}/mails/${id}`);
      setViewMail(d);
    } catch (e) {
      toast(e instanceof Error ? e.message : t("deleg.load_failed"));
    }
  };

  const fmtExpiry = (d?: string) => (d ? new Date(d).toLocaleDateString() : t("deleg.forever"));

  return (
    <>
      {/* 我的授权 */}
      <Card>
        <div className="mb-3 flex items-center justify-between">
          <div>
            <div className="text-sm font-semibold text-ink-100">{t("deleg.my")}</div>
            <div className="mt-0.5 text-[11px] text-ink-500">{t("deleg.my_hint")}</div>
          </div>
          <Button variant="outline" size="sm" onClick={() => void load()} disabled={loading} title={t("common.refresh")}>
            <RefreshCw className={cn("size-3.5", loading && "animate-spin")} />
          </Button>
        </div>

        <div className="mb-3 flex items-start gap-2 rounded-lg border border-ink-700 bg-ink-850 px-3 py-2 text-xs text-ink-400">
          <KeyRound className="mt-0.5 size-3.5 shrink-0 text-accent-400" />
          <span>{t("deleg.note")}</span>
        </div>

        {/* 授权表单 */}
        <div className="mb-4 flex flex-wrap items-center gap-2">
          <Input
            value={email}
            onChange={(e) => setEmail(e.target.value)}
            placeholder={t("deleg.grantee_ph")}
            className="max-w-56"
          />
          <Select value={String(expiry)} onChange={(e) => setExpiry(Number(e.target.value))} className="max-w-32">
            {EXPIRY_OPTIONS.map((o) => (
              <option key={o.v} value={o.v}>{t(o.key)}</option>
            ))}
          </Select>
          <Button size="sm" disabled={grantBusy} onClick={() => void grant()}>
            <Plus className="size-3.5" /> {t("deleg.grant")}
          </Button>
        </div>

        {shared.length === 0 ? (
          <div className="py-6 text-center text-sm text-ink-400">{t("deleg.empty_shared")}</div>
        ) : (
          <div className="overflow-x-auto">
            <table className="w-full border-collapse text-left text-sm">
              <thead>
                <tr className="border-b border-ink-700 text-xs font-medium text-ink-400">
                  <th className="py-2 pr-3 font-normal">{t("deleg.grantee")}</th>
                  <th className="py-2 pr-3 font-normal">{t("deleg.expires_at")}</th>
                  <th className="py-2 text-right font-normal">{t("alias.actions")}</th>
                </tr>
              </thead>
              <tbody className="text-ink-100">
                {shared.map((d) => (
                  <tr key={d.id} className="border-b border-ink-800 last:border-b-0">
                    <td className="py-3 pr-3 font-medium">{d.grantor_name}</td>
                    <td className="py-3 pr-3 text-ink-300">{fmtExpiry(d.expires_at)}</td>
                    <td className="py-3 text-right">
                      <button
                        className="rounded-lg p-1.5 text-ink-400 hover:bg-ink-850 hover:text-danger cursor-pointer"
                        title={t("deleg.revoke")}
                        onClick={() => setRevokeTarget(d)}
                      >
                        <Trash2 className="size-3.5" />
                      </button>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </Card>

      {/* 收到的委托 */}
      <Card>
        <div className="mb-3">
          <div className="text-sm font-semibold text-ink-100">{t("deleg.received")}</div>
          <div className="mt-0.5 text-[11px] text-ink-500">{t("deleg.received_hint")}</div>
        </div>
        {received.length === 0 ? (
          <div className="py-6 text-center text-sm text-ink-400">{t("deleg.empty_received")}</div>
        ) : (
          <div className="overflow-x-auto">
            <table className="w-full border-collapse text-left text-sm">
              <thead>
                <tr className="border-b border-ink-700 text-xs font-medium text-ink-400">
                  <th className="py-2 pr-3 font-normal">{t("deleg.grantor")}</th>
                  <th className="py-2 pr-3 font-normal">{t("deleg.expires_at")}</th>
                  <th className="py-2 text-right font-normal">{t("alias.actions")}</th>
                </tr>
              </thead>
              <tbody className="text-ink-100">
                {received.map((d) => (
                  <tr key={d.id} className="border-b border-ink-800 last:border-b-0">
                    <td className="py-3 pr-3 font-medium">{d.grantor_name}</td>
                    <td className="py-3 pr-3 text-ink-300">{fmtExpiry(d.expires_at)}</td>
                    <td className="py-3 text-right">
                      <Button variant="outline" size="sm" onClick={() => void openViewer(d)}>
                        <Eye className="size-3.5" /> {t("deleg.view")}
                      </Button>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </Card>

      {/* 被委托邮件查看弹窗(只读) */}
      <Modal open={viewer !== null} onClose={() => setViewer(null)} title={viewer ? t("deleg.mails_title").replace("{name}", viewer.grantorName) : ""}>
        {viewMail ? (
          <div className="max-h-[60vh] overflow-y-auto">
            <button
              onClick={() => setViewMail(null)}
              className="mb-3 inline-flex items-center gap-1 text-xs text-ink-400 hover:text-ink-100 cursor-pointer"
            >
              <ArrowLeft className="size-3.5" /> {t("deleg.back")}
            </button>
            <div className="mb-2 text-sm font-semibold text-ink-100">{viewMail.subject || t("deleg.no_subject")}</div>
            <div className="mb-3 text-xs text-ink-400">
              {viewMail.from_name || viewMail.from} · {new Date((viewMail.date ?? 0) * 1000).toLocaleString()}
            </div>
            {viewMail.html_body ? (
              // 委托邮件预览同样拦截远程图片,防追踪像素泄露(与 MailView 一致)
              <div className="mail-body text-sm text-ink-100" dangerouslySetInnerHTML={{ __html: interceptRemoteImages(sanitizeHtml(viewMail.html_body)).html }} />
            ) : (
              <div className="whitespace-pre-wrap text-sm text-ink-100">{viewMail.body_text}</div>
            )}
          </div>
        ) : (
          <div className="max-h-[60vh] overflow-y-auto">
            {viewLoading ? (
              <div className="py-8 text-center text-xs text-ink-500">{t("common.loading")}</div>
            ) : viewMails.length === 0 ? (
              <div className="py-8 text-center text-xs text-ink-500">{t("deleg.empty_mails")}</div>
            ) : (
              <div className="divide-y divide-ink-800">
                {viewMails.map((m) => (
                  <button
                    key={m.id}
                    onClick={() => void openDetail(m.id)}
                    className="flex w-full items-start gap-3 px-1 py-2.5 text-left hover:bg-ink-850 cursor-pointer rounded"
                  >
                    <div className="min-w-0 flex-1">
                      <div className="flex items-center gap-2">
                        <span className="truncate text-xs font-medium text-ink-200">{m.from_name || m.from}</span>
                        <span className="shrink-0 text-[10px] text-ink-500">
                          {m.date ? new Date(m.date * 1000).toLocaleString() : ""}
                        </span>
                      </div>
                      <div className="truncate text-xs text-ink-300">{m.subject || t("deleg.no_subject")}</div>
                      {m.snippet && <div className="truncate text-[11px] text-ink-500">{m.snippet}</div>}
                    </div>
                  </button>
                ))}
              </div>
            )}
          </div>
        )}
      </Modal>

      {revokeTarget && (
        <ConfirmModal
          title={t("deleg.revoke")}
          message={t("deleg.revoke_confirm").replace("{name}", revokeTarget.grantor_name ?? "")}
          confirmLabel={t("common.confirm")}
          cancelLabel={t("common.cancel")}
          onConfirm={() => void revoke(revokeTarget)}
          onClose={() => setRevokeTarget(null)}
        />
      )}
    </>
  );
}
