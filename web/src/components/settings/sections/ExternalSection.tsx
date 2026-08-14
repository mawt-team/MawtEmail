import { useEffect, useState } from "react";
import { Plus, Trash2, RefreshCw, Globe } from "lucide-react";
import { api } from "@/api/client";
import { Button, Card, ConfirmModal, Input, PasswordInput, Select, Switch, toast } from "@/components/ui";
import { useI18n } from "@/i18n";

// 外部邮箱账号(参考网易多账号聚合)
interface ExternalAccount {
  id: number;
  provider: string;
  host: string;
  port: number;
  use_tls: boolean;
  username: string;
  enabled: boolean;
  folder: string;
  last_fetch_at?: string;
  last_error?: string;
}

// ---- 外部邮箱:添加 POP3/IMAP 账号代收聚合 ----
export default function ExternalPage() {
  const { t } = useI18n();
  const [accounts, setAccounts] = useState<ExternalAccount[]>([]);
  const [form, setForm] = useState({
    provider: "pop3",
    host: "",
    port: "",
    use_tls: true,
    username: "",
    password: "",
    folder: "inbox",
  });
  const [busy, setBusy] = useState(false);
  const [delId, setDelId] = useState<number | null>(null);
  const [extLimits, setExtLimits] = useState<{ max_external_accounts: number; external_account_count: number }>({ max_external_accounts: 0, external_account_count: 0 });

  async function load() {
    const list = await api.get<ExternalAccount[]>("/external-accounts").catch(() => []);
    setAccounts(list ?? []);
    try {
      const lim = await api.get<{ max_external_accounts: number; external_account_count: number }>("/limits");
      setExtLimits({ max_external_accounts: lim?.max_external_accounts ?? 0, external_account_count: lim?.external_account_count ?? 0 });
    } catch { /* ignore */ }
  }
  useEffect(() => {
    load().catch(() => toast(t("settings.load_err")));
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  // 添加账号
  async function add() {
    if (!form.host || !form.username || !form.password) {
      toast(t("external.form_required"));
      return;
    }
    setBusy(true);
    try {
      await api.post("/external-accounts", {
        provider: form.provider,
        host: form.host,
        port: form.port ? Number(form.port) : 0,
        use_tls: form.use_tls,
        username: form.username,
        password: form.password,
        folder: form.folder,
      });
      setForm({ ...form, host: "", port: "", username: "", password: "" });
      await load();
      toast(t("external.added"));
    } catch (e) {
      toast(e instanceof Error ? e.message : t("settings.save_failed"));
    } finally {
      setBusy(false);
    }
  }

  // 删除账号(二次确认后执行)
  async function doRemove(id: number) {
    try {
      await api.del(`/external-accounts/${id}`);
      await load();
    } catch (e) {
      toast(e instanceof Error ? e.message : t("settings.save_failed"));
    }
  }

  // 切换启用状态
  async function toggleEnabled(a: ExternalAccount) {
    try {
      await api.patch(`/external-accounts/${a.id}`, { enabled: !a.enabled });
      await load();
    } catch (e) {
      toast(e instanceof Error ? e.message : t("settings.save_failed"));
    }
  }

  // 手动拉取
  async function fetchNow(id: number) {
    try {
      const r = await api.post<{ fetched: number }>(`/external-accounts/${id}/fetch`, {});
      toast(t("external.fetched").replace("{n}", String(r.fetched ?? 0)));
      await load();
    } catch (e) {
      toast(e instanceof Error ? e.message : t("external.fetch_failed"));
    }
  }

  return (
    <>
      <Card>
        <div className="flex items-center justify-between">
          <div className="text-sm font-semibold text-ink-100">{t("external.title")}</div>
          {extLimits.max_external_accounts > 0 && (
            <span className={`text-xs ${accounts.length >= extLimits.max_external_accounts ? "text-danger" : "text-ink-400"}`}>
              {accounts.length} / {extLimits.max_external_accounts}
            </span>
          )}
        </div>
        <div className="mt-1 text-[11px] text-ink-500">{t("external.hint")}</div>
        {accounts.length === 0 ? (
          <p className="mt-3 text-xs text-ink-500">{t("external.empty")}</p>
        ) : (
          <div className="mt-3 space-y-1.5">
            {accounts.map((a) => (
              <div key={a.id} className="flex items-center gap-2 rounded-lg border border-ink-700 bg-ink-850 px-3 py-2 text-xs">
                <Globe className="size-3.5 shrink-0 text-ink-400" />
                <div className="min-w-0 flex-1">
                  <div className="truncate text-ink-200">
                    {a.username}@{a.host}:{a.port} <span className="uppercase text-ink-500">({a.provider})</span>
                  </div>
                  <div className="text-[10px] text-ink-500">
                    {a.last_fetch_at ? `${t("external.last_fetch")} ${a.last_fetch_at}` : t("external.never_fetched")}
                    {a.last_error ? ` · ${a.last_error.slice(0, 60)}` : ""}
                  </div>
                </div>
                <Switch checked={a.enabled} onChange={() => void toggleEnabled(a)} />
                <button
                  onClick={() => void fetchNow(a.id)}
                  title={t("external.fetch_now")}
                  className="rounded p-1 text-ink-400 hover:text-accent-400 cursor-pointer"
                >
                  <RefreshCw className="size-3.5" />
                </button>
                <button
                  onClick={() => setDelId(a.id)}
                  title={t("common.delete")}
                  className="rounded p-1 text-ink-400 hover:text-danger cursor-pointer"
                >
                  <Trash2 className="size-3.5" />
                </button>
              </div>
            ))}
          </div>
        )}
      </Card>

      <Card>
        <div className="text-sm font-semibold text-ink-100">{t("external.add_account")}</div>
        <div className="mt-3 space-y-2">
          <div className="flex flex-wrap items-center gap-2">
            <Select
              value={form.provider}
              onChange={(e) => {
                const provider = e.target.value;
                setForm({ ...form, provider, port: provider === "pop3" ? "995" : "993" });
              }}
              className="w-28"
            >
              <option value="pop3">POP3</option>
              <option value="imap">IMAP</option>
            </Select>
            <Input
              placeholder={t("external.host_ph")}
              value={form.host}
              onChange={(e) => setForm({ ...form, host: e.target.value })}
              className="max-w-44"
            />
            <Input
              type="number"
              placeholder={t("external.port_ph")}
              value={form.port}
              onChange={(e) => setForm({ ...form, port: e.target.value })}
              className="max-w-24"
            />
          </div>
          <div className="flex flex-wrap items-center gap-2">
            <Input
              placeholder={t("external.user_ph")}
              value={form.username}
              onChange={(e) => setForm({ ...form, username: e.target.value })}
              className="max-w-44"
            />
            <PasswordInput
              placeholder={t("external.pass_ph")}
              value={form.password}
              onChange={(e) => setForm({ ...form, password: e.target.value })}
              className="max-w-44"
            />
            <Input
              placeholder={t("external.folder_ph")}
              value={form.folder}
              onChange={(e) => setForm({ ...form, folder: e.target.value.trim().toLowerCase() })}
              className="max-w-28"
            />
          </div>
          <label className="flex items-center gap-2 text-xs text-ink-300 cursor-pointer select-none">
            <input
              type="checkbox"
              checked={form.use_tls}
              onChange={(e) => setForm({ ...form, use_tls: e.target.checked })}
              className="size-3.5 accent-accent-500"
            />
            {t("external.use_tls")}
          </label>
          <Button size="sm" onClick={add} disabled={busy}>
            <Plus className="size-3.5" /> {t("external.add")}
          </Button>
        </div>
      </Card>

      {/* 删除账号二次确认 */}
      {delId !== null && (
        <ConfirmModal
          title={t("common.delete")}
          message={t("external.delete_confirm")}
          confirmLabel={t("common.confirm")}
          cancelLabel={t("common.cancel")}
          onConfirm={() => {
            const id = delId;
            setDelId(null);
            void doRemove(id);
          }}
          onClose={() => setDelId(null)}
        />
      )}
    </>
  );
}
