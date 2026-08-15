import { useEffect, useState } from "react";
import { Database, ShieldCheck, RefreshCw, Server, Timer, Send, Gauge, Globe, Upload, CheckCircle2, AlertCircle, Search } from "lucide-react";
import { api } from "@/api/client";
import { Button, Card, PageHeader, Table, Td, Tr, cn, toast } from "@/components/ui";
import { useI18n } from "@/i18n";

interface SystemStatus {
  version: string;
  uptime_seconds: number;
  listeners: Record<string, string>;
  database: string;
  clamd: string;
  antivirus: { enabled: boolean; fail_closed: boolean };
  antispam: { enabled: boolean; greylist: boolean; greylist_ttl: number; dnsbl_count: number };
  metrics: Record<string, number>;
  outbox: Record<string, number>;
}

function fmtUptime(sec: number) {
  const d = Math.floor(sec / 86400);
  const h = Math.floor((sec % 86400) / 3600);
  const m = Math.floor((sec % 3600) / 60);
  if (d > 0) return `${d}d ${h}h`;
  if (h > 0) return `${h}h ${m}m`;
  return `${m}m`;
}

function fmtMetricKey(k: string) {
  return k.replace(/^mawt_/, "").replace(/_total$/, "");
}

interface GeoIPStatus {
  loaded: boolean;
  build_date: string;
  db_type: string;
  path: string;
}

// 系统状态:版本/运行时长/监听端口/DB/病毒扫描/指标/队列/GeoIP(system.read)
export default function System() {
  const { t } = useI18n();
  const [st, setSt] = useState<SystemStatus | null>(null);
  const [geoip, setGeoip] = useState<GeoIPStatus | null>(null);
  const [uploading, setUploading] = useState(false);
  // GeoIP 查询验证(排查"上传后不显示地理位置"):输入 IP 直接查询
  const [lookupIP, setLookupIP] = useState("");
  const [lookupRes, setLookupRes] = useState<{ ip: string; location: string } | null>(null);
  const [lookupBusy, setLookupBusy] = useState(false);

  async function load() {
    try {
      setSt(await api.get<SystemStatus>("/admin/system/status"));
    } catch (e) {
      /* 状态加载失败保持上次数据 */
    }
    try {
      setGeoip(await api.get<GeoIPStatus>("/admin/geoip/status"));
    } catch (e) {
      /* GeoIP 状态加载失败保持上次数据 */
    }
  }
  useEffect(() => { load(); const timer = setInterval(load, 15000); return () => clearInterval(timer); }, []);

  async function handleGeoIPUpload(e: React.ChangeEvent<HTMLInputElement>) {
    const file = e.target.files?.[0];
    e.target.value = ""; // 允许重选
    if (!file) return;
    setUploading(true);
    try {
      const form = new FormData();
      form.append("file", file);
      const resp = await api.postForm<GeoIPStatus & { ok: boolean }>("/admin/geoip/upload", form);
      if (resp.ok) {
        toast(t("system.geoip_success"));
        setGeoip(resp);
        setLookupRes(null);
      }
    } catch (err) {
      toast(err instanceof Error ? err.message : t("common.request_failed"));
    } finally {
      setUploading(false);
    }
  }

  // GeoIP 查询验证:输入公网 IP 直接查地理位置,验证数据库是否真正生效
  async function handleGeoIPLookup() {
    const ip = lookupIP.trim();
    if (!ip) return;
    setLookupBusy(true);
    try {
      const r = await api.post<{ ip: string; location: string }>("/admin/geoip/lookup", { ip });
      setLookupRes(r);
    } catch (err) {
      setLookupRes({ ip, location: "" });
      toast(err instanceof Error ? err.message : t("common.request_failed"));
    } finally {
      setLookupBusy(false);
    }
  }

  const health = (v: string) => {
    if (v === "ok") return { text: t("system.ok"), cls: "text-ink-100" };
    if (v === "disabled") return { text: t("system.disabled"), cls: "text-ink-500" };
    return { text: t("system.error"), cls: "text-danger" };
  };

  const metrics = st ? Object.entries(st.metrics).sort((a, b) => a[0].localeCompare(b[0])) : [];
  const outbox = st?.outbox ?? {};

  return (
    <div className="space-y-6">
      <PageHeader
        title={t("system.title")}
        actions={
          <Button variant="ghost" size="sm" onClick={load}><RefreshCw className="size-3.5" /> {t("common.refresh")}</Button>
        }
      />
      <Card>
        {st ? (
          <div className="grid grid-cols-2 gap-4 md:grid-cols-5">
            <div className="rounded-lg border border-ink-700 bg-ink-950 p-3">
              <div className="flex items-center gap-1.5 text-xs text-ink-400"><Server className="size-3.5" /> {t("system.version")}</div>
              <div className="mt-1 text-lg font-semibold text-ink-100">{st.version}</div>
            </div>
            <div className="rounded-lg border border-ink-700 bg-ink-950 p-3">
              <div className="flex items-center gap-1.5 text-xs text-ink-400"><Timer className="size-3.5" /> {t("system.uptime")}</div>
              <div className="mt-1 text-lg font-semibold text-ink-100">{fmtUptime(st.uptime_seconds)}</div>
            </div>
            <div className="rounded-lg border border-ink-700 bg-ink-950 p-3">
              <div className="flex items-center gap-1.5 text-xs text-ink-400"><Database className="size-3.5" /> {t("system.database")}</div>
              <div className={cn("mt-1 text-lg font-semibold", health(st.database).cls)}>{health(st.database).text}</div>
            </div>
            <div className="rounded-lg border border-ink-700 bg-ink-950 p-3">
              <div className="flex items-center gap-1.5 text-xs text-ink-400"><ShieldCheck className="size-3.5" /> {t("system.clamd")}</div>
              <div className={cn("mt-1 text-lg font-semibold", health(st.clamd).cls)}>{health(st.clamd).text}</div>
              <div className="mt-1 text-[10px] text-ink-500">{st.antivirus.fail_closed ? t("system.fail_closed") : t("system.fail_open")}</div>
            </div>
            <div className="rounded-lg border border-ink-700 bg-ink-950 p-3">
              <div className="flex items-center gap-1.5 text-xs text-ink-400"><ShieldCheck className="size-3.5" /> {t("system.antispam")}</div>
              <div className={cn("mt-1 text-lg font-semibold", st.antispam.enabled || st.antispam.greylist ? "text-ink-100" : "text-ink-500")}>{st.antispam.enabled || st.antispam.greylist ? t("system.ok") : t("system.disabled")}</div>
              <div className="mt-1 text-[10px] text-ink-500">{t("system.antispam_detail").replace("{dnsbl}", String(st.antispam.dnsbl_count)).replace("{greylist}", st.antispam.greylist ? t("system.yes") : t("system.no"))}</div>
            </div>
          </div>
        ) : (
          <div className="py-6 text-center text-xs text-ink-500">{t("common.empty")}</div>
        )}
      </Card>

      {st && (
        <div className="grid gap-6 md:grid-cols-2">
          <Card>
            <div className="mb-3 text-sm font-semibold text-ink-100">{t("system.metrics")}</div>
            {metrics.length === 0 ? (
              <p className="text-xs text-ink-500">{t("system.empty")}</p>
            ) : (
              <Table head={[t("settings.item"), t("settings.value")]}>
                {metrics.map(([k, v]) => (
                  <Tr key={k}>
                    <Td className="text-ink-300">{fmtMetricKey(k)}</Td>
                    <Td className="font-medium text-ink-100">{v}</Td>
                  </Tr>
                ))}
              </Table>
            )}
          </Card>

          <div className="space-y-6">
            <Card>
              <div className="mb-3 flex items-center gap-1.5 text-sm font-semibold text-ink-100">
                <Send className="size-4" /> {t("system.outbox")}
              </div>
              <Table head={[t("settings.item"), t("settings.value")]}>
                {Object.entries(outbox).map(([k, v]) => (
                  <Tr key={k}>
                    <Td className="text-ink-300">{k}</Td>
                    <Td className="font-medium text-ink-100">{v}</Td>
                  </Tr>
                ))}
              </Table>
            </Card>
            <Card>
              <div className="mb-3 flex items-center gap-1.5 text-sm font-semibold text-ink-100">
                <Gauge className="size-4" /> {t("system.listeners")}
              </div>
              <Table head={[t("settings.item"), t("settings.value")]}>
                {Object.entries(st.listeners).map(([k, v]) => (
                  <Tr key={k}>
                    <Td className="text-ink-300">{k}</Td>
                    <Td className="font-mono text-ink-100">{v || "-"}</Td>
                  </Tr>
                ))}
              </Table>
            </Card>
          </div>
        </div>
      )}

      {/* GeoIP 地理位置数据库 */}
      <Card>
        <div className="mb-3 flex items-center gap-1.5 text-sm font-semibold text-ink-100">
          <Globe className="size-4" /> {t("system.geoip_title")}
        </div>
        {geoip ? (
          <div className="space-y-3">
            <div className="flex items-center gap-4 text-xs">
              <div className="flex items-center gap-1.5">
                {geoip.loaded
                  ? <><CheckCircle2 className="size-3.5 text-green-400" /> <span className="text-ink-200">{t("system.geoip_loaded")}</span></>
                  : <><AlertCircle className="size-3.5 text-ink-500" /> <span className="text-ink-500">{t("system.geoip_not_loaded")}</span></>
                }
              </div>
              {geoip.loaded && (
                <>
                  <span className="text-ink-400">{t("system.geoip_build_date")}: <span className="text-ink-200">{geoip.build_date}</span></span>
                  <span className="text-ink-400">{geoip.db_type}</span>
                </>
              )}
            </div>
            <p className="text-[11px] text-ink-500">{t("system.geoip_hint")}</p>
            <div className="flex flex-wrap items-center gap-2">
              <label className="inline-block cursor-pointer">
                <Button
                  variant="outline"
                  size="sm"
                  disabled={uploading}
                  onClick={() => document.getElementById("geoip-file")?.click()}
                >
                  <Upload className="size-3.5" /> {uploading ? t("system.geoip_uploading") : t("system.geoip_upload")}
                </Button>
                <input
                  id="geoip-file"
                  type="file"
                  accept=".mmdb"
                  className="hidden"
                  onChange={(e) => void handleGeoIPUpload(e)}
                />
              </label>
            </div>
            {/* IP 查询验证:上传后输入公网 IP 直接验证数据库是否生效 */}
            <div className="mt-3 flex flex-wrap items-center gap-2 border-t border-ink-700 pt-3">
              <input
                value={lookupIP}
                onChange={(e) => setLookupIP(e.target.value)}
                onKeyDown={(e) => e.key === "Enter" && handleGeoIPLookup()}
                placeholder={t("system.geoip_lookup_ph")}
                className="w-44 rounded-lg border border-ink-700 bg-ink-950 px-2.5 py-1.5 text-xs text-ink-100 outline-none focus:border-accent-500"
              />
              <Button variant="outline" size="sm" disabled={lookupBusy || !lookupIP.trim()} onClick={() => void handleGeoIPLookup()}>
                <Search className="size-3.5" /> {t("system.geoip_lookup")}
              </Button>
              {lookupRes && (
                <span className="text-xs text-ink-300">
                  {lookupRes.ip}: <span className={lookupRes.location ? "text-accent-400" : "text-ink-500"}>
                    {lookupRes.location || t("system.geoip_lookup_empty")}
                  </span>
                </span>
              )}
            </div>
          </div>
        ) : (
          <div className="py-4 text-center text-xs text-ink-500">{t("common.empty")}</div>
        )}
      </Card>
    </div>
  );
}
