import { useEffect, useState } from "react";
import { useNavigate, useParams } from "react-router-dom";
import { Check, Link2, X } from "lucide-react";
import { api, type MailListInvitation } from "@/api/client";
import { Button, Card, toast } from "@/components/ui";
import { useI18n } from "@/i18n";

export default function GroupInvite() {
  const { token = "" } = useParams();
  const navigate = useNavigate();
  const { t } = useI18n();
  const [invite, setInvite] = useState<MailListInvitation | null>(null);
  const [loading, setLoading] = useState(true);
  const [busy, setBusy] = useState(false);
  const [done, setDone] = useState<"accepted" | "reviewing" | "rejected" | null>(null);

  useEffect(() => {
    api.get<MailListInvitation>(`/mail-list-invitations/${encodeURIComponent(token)}`)
      .then(setInvite)
      .catch((e) => toast(e instanceof Error ? e.message : t("contacts.invite_invalid")))
      .finally(() => setLoading(false));
  }, [token, t]);

  async function accept() {
    setBusy(true);
    try {
      const r = await api.post<{ accepted: boolean; reviewing: boolean }>(`/mail-list-invitations/${encodeURIComponent(token)}/accept`, {});
      setDone(r.reviewing ? "reviewing" : "accepted");
    } catch (e) {
      toast(e instanceof Error ? e.message : t("contacts.invite_accept_failed"));
    } finally { setBusy(false); }
  }

  return (
    <div className="flex min-h-screen items-center justify-center bg-ink-950 p-6">
      <Card className="w-full max-w-md text-center">
        {loading ? <div className="py-12 text-sm text-ink-400">{t("common.loading")}</div> : done ? (
          <div className="space-y-5 py-8">
            <div className="mx-auto flex size-14 items-center justify-center rounded-full bg-accent-500 text-on-accent"><Check className="size-7" /></div>
            <h1 className="text-xl font-semibold text-ink-100">{done === "reviewing" ? t("contacts.invite_reviewing") : t("contacts.invite_accepted")}</h1>
            <p className="text-sm text-ink-400">{invite?.list_name || invite?.list_address}</p>
            <Button onClick={() => navigate("/")}>{t("contacts.invite_back")}</Button>
          </div>
        ) : invite ? (
          <div className="space-y-5 py-8">
            <div className="mx-auto flex size-14 items-center justify-center rounded-full bg-ink-800 text-ink-200"><Link2 className="size-7" /></div>
            <div><h1 className="text-xl font-semibold text-ink-100">{t("contacts.invite_title")}</h1><p className="mt-2 text-sm text-ink-400">{invite.list_name || invite.list_address}</p></div>
            <div className="flex justify-center gap-2"><Button variant="outline" onClick={() => navigate("/")}><X className="size-4" />{t("common.cancel")}</Button><Button onClick={() => void accept()} disabled={busy}>{busy ? t("common.loading") : t("contacts.invite_accept")}</Button></div>
          </div>
        ) : <div className="py-12 text-sm text-ink-400">{t("contacts.invite_invalid")}</div>}
      </Card>
    </div>
  );
}
