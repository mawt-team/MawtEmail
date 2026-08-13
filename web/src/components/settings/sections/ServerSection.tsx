import { useEffect, useState } from "react";
import { Copy, Check, Server as ServerIcon, Inbox, Send, RefreshCw, AlertTriangle } from "lucide-react";
import { api } from "@/api/client";
import type { ServerSettings } from "@/api/client";
import { Card, Switch, toast } from "@/components/ui";
import { useI18n } from "@/i18n";
import { useAuthStore } from "@/store/auth";

// ServerPage:POP3/SMTP/IMAP 设置页——服务开关 + 服务器地址展示(对标网易邮箱大师)。
export default function ServerPage() {
  const { t } = useI18n();
  const user = useAuthStore((s) => s.user);
  const [cfg, setCfg] = useState<ServerSettings | null>(null);
  const [copied, setCopied] = useState("");
  const [err, setErr] = useState("");
  const [saving, setSaving] = useState(false);

  async function load() {
    setErr("");
    try {
      const data = await api.get<ServerSettings>("/server-settings");
      setCfg(data);
    } catch {
      setErr(t("settings.load_err"));
    }
  }

  useEffect(() => {
    load();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  async function copy(v: string, key: string) {
    try {
      await navigator.clipboard.writeText(v);
      setCopied(key);
      toast(t("server.copied"));
      window.setTimeout(() => setCopied(""), 1500);
    } catch { /* 剪贴板不可用时静默 */ }
  }

  // 开关切换:乐观更新 UI + PATCH 保存
  async function toggleProtocol(field: "imap_enabled" | "pop3_enabled", value: boolean) {
    if (!cfg) return;
    const prev = cfg[field];
    setCfg({ ...cfg, [field]: value });
    setSaving(true);
    try {
      await api.patch<{ imap_enabled: boolean; pop3_enabled: boolean }>(
        "/server-settings",
        { [field]: value }
      );
      toast(t("settings.saved"));
    } catch {
      // 失败回滚
      setCfg({ ...cfg, [field]: prev });
      toast(t("settings.save_failed"));
    } finally {
      setSaving(false);
    }
  }

  // 带复制按钮的文本行
  function CopyRow({ label, value, copyKey }: { label: string; value: string; copyKey: string }) {
    return (
      <div className="flex items-center gap-3 py-2">
        <span className="w-32 shrink-0 text-xs text-ink-400">{label}</span>
        <span className="font-mono text-sm text-ink-100 min-w-0 flex-1 truncate">{value}</span>
        <button
          onClick={() => copy(value, copyKey)}
          className="rounded p-1 text-ink-400 hover:text-accent-400 cursor-pointer"
          title={t("server.copy")}
        >
          {copied === copyKey ? <Check className="size-3.5" /> : <Copy className="size-3.5" />}
        </button>
      </div>
    );
  }

  // 端口行(port 为 0 时不渲染)
  function PortRow({ port, enc }: { port: number; enc: string }) {
    if (!port) return null;
    return (
      <div className="flex items-center gap-3 py-1.5">
        <span className="w-32 shrink-0 text-xs text-ink-400">{t("server.port")}</span>
        <span className="font-mono text-sm text-ink-100">{port}</span>
        <span className="text-xs text-ink-500">{enc}</span>
        <button
          onClick={() => copy(String(port), `port-${port}`)}
          className="ml-auto rounded p-1 text-ink-400 hover:text-accent-400 cursor-pointer"
          title={t("server.copy")}
        >
          {copied === `port-${port}` ? <Check className="size-3.5" /> : <Copy className="size-3.5" />}
        </button>
      </div>
    );
  }

  const hostname = cfg?.hostname || "-";

  return (
    <>
      {/* ── 区块一：开启服务 ── */}
      <Card>
        <div className="flex items-center gap-2 text-sm font-semibold text-ink-100 mb-4">
          <ServerIcon className="size-4 text-accent-400" />
          {t("server.section_enable")}
        </div>

        {/* IMAP/SMTP 开关行 */}
        <div className="space-y-4">
          {/* IMAP 开关 */}
          <div className="flex items-center justify-between gap-4">
            <div>
              <div className="text-sm text-ink-100">{t("server.imap_smtp_service")}</div>
              {cfg && !cfg.imap.enabled && (
                <div className="mt-0.5 text-xs text-ink-500">{t("server.disabled")}</div>
              )}
            </div>
            <div className="flex items-center gap-2">
              <span className="text-xs text-ink-500">
                {cfg?.imap_enabled ? t("server.status_on") : t("server.status_off")}
              </span>
              <Switch
                checked={cfg?.imap_enabled ?? true}
                disabled={saving || !cfg?.imap.enabled}
                onChange={(v) => toggleProtocol("imap_enabled", v)}
              />
            </div>
          </div>

          <div className="border-t border-ink-700" />

          {/* POP3 开关 */}
          <div className="flex items-center justify-between gap-4">
            <div>
              <div className="text-sm text-ink-100">{t("server.pop3_smtp_service")}</div>
              {cfg && !cfg.pop3.enabled && (
                <div className="mt-0.5 text-xs text-ink-500">{t("server.disabled")}</div>
              )}
            </div>
            <div className="flex items-center gap-2">
              <span className="text-xs text-ink-500">
                {cfg?.pop3_enabled ? t("server.status_on") : t("server.status_off")}
              </span>
              <Switch
                checked={cfg?.pop3_enabled ?? true}
                disabled={saving || !cfg?.pop3.enabled}
                onChange={(v) => toggleProtocol("pop3_enabled", v)}
              />
            </div>
          </div>
        </div>

        {/* 说明文案 */}
        <p className="mt-4 text-xs text-ink-500">{t("server.hint")}</p>

        {/* 黄色安全提示条 */}
        <div className="mt-3 flex items-start gap-2 rounded-lg border border-amber-500/30 bg-amber-500/10 px-3 py-2.5">
          <AlertTriangle className="mt-0.5 size-3.5 shrink-0 text-amber-400" />
          <p className="text-xs text-amber-300/90">{t("server.security_warn")}</p>
        </div>

        {/* 刷新/错误 */}
        <div className="mt-3 flex items-center gap-2">
          <button
            onClick={load}
            className="inline-flex items-center gap-1 rounded-lg px-2 py-1 text-xs text-ink-400 hover:bg-ink-850 hover:text-ink-100 cursor-pointer"
          >
            <RefreshCw className="size-3.5" /> {t("common.refresh")}
          </button>
          {err && <span className="text-xs text-danger">{err}</span>}
        </div>
      </Card>

      {/* ── 区块二：服务器地址提示 ── */}
      {cfg && (
        <Card>
          <div className="text-sm font-semibold text-ink-100 mb-4">{t("server.section_hint")}</div>

          {/* 收信服务器 */}
          <div className="mb-3 text-xs font-semibold text-ink-300">{t("server.incoming")}</div>
          <div className="space-y-1 divide-y divide-ink-700/50">
            {/* IMAP */}
            {cfg.imap.enabled && (
              <div className="pb-3">
                <div className="flex items-center gap-2 text-xs text-ink-400 mb-1.5">
                  <Inbox className="size-3.5" /> IMAP
                  <span className="text-ink-600">·</span>
                  <span className="text-ink-500">{t("server.imap_note")}</span>
                </div>
                <CopyRow label={t("server.host")} value={hostname} copyKey="imap-host" />
                {cfg.imap.ssl_port > 0 && (
                  <PortRow port={cfg.imap.ssl_port} enc={t("server.ssl")} />
                )}
                {cfg.imap.port > 0 && (
                  <PortRow port={cfg.imap.port} enc={cfg.imap.ssl_port ? t("server.starttls") : t("server.plain")} />
                )}
              </div>
            )}

            {/* POP3 */}
            {cfg.pop3.enabled && (
              <div className="py-3">
                <div className="flex items-center gap-2 text-xs text-ink-400 mb-1.5">
                  <Inbox className="size-3.5" /> POP3
                </div>
                <CopyRow label={t("server.host")} value={hostname} copyKey="pop3-host" />
                {cfg.pop3.port > 0 && (
                  <PortRow port={cfg.pop3.port} enc={cfg.tls_ready ? t("server.starttls") : t("server.plain")} />
                )}
              </div>
            )}
          </div>

          {/* 发信服务器 */}
          <div className="mt-4 mb-3 text-xs font-semibold text-ink-300">{t("server.outgoing")}</div>
          {cfg.smtp.enabled ? (
            <div>
              <div className="flex items-center gap-2 text-xs text-ink-400 mb-1.5">
                <Send className="size-3.5" /> SMTP
              </div>
              <CopyRow label={t("server.host")} value={hostname} copyKey="smtp-host" />
              {cfg.smtp.ssl_port > 0 && (
                <PortRow port={cfg.smtp.ssl_port} enc={t("server.ssl")} />
              )}
              {cfg.smtp.port > 0 && (
                <PortRow port={cfg.smtp.port} enc={cfg.smtp.ssl_port ? t("server.starttls") : t("server.plain")} />
              )}
            </div>
          ) : (
            <p className="text-xs text-ink-500">{t("server.disabled")}</p>
          )}

          {/* 安全支持说明 */}
          {cfg.tls_ready && (
            <div className="mt-4 rounded-lg bg-ink-850 px-3 py-2 text-xs text-ink-400">
              {t("server.ssl_support")}
            </div>
          )}

          {/* 账号提示 */}
          <div className="mt-3 rounded-lg bg-ink-850 px-3 py-2 text-xs text-ink-400">
            <span className="font-medium text-ink-300">{t("server.account")}：</span>
            <span className="font-mono text-ink-300">{user?.email ?? `you@${hostname}`}</span>
            <span className="mx-1.5 text-ink-600">·</span>
            {t("server.pass_hint")}
          </div>
        </Card>
      )}
    </>
  );
}
