import { useEffect, useState } from "react";
import { Plus, Trash2, RefreshCw, ShieldCheck, Globe, X, RotateCcw, Mail } from "lucide-react";
import { api } from "@/api/client";
import { Button, Card, Input, PasswordInput, ConfirmModal, Badge, PageHeader, Pagination, Select, Table, TableEmpty, Tr, Td, FieldRow, ActionBar, toast, cn } from "@/components/ui";
import { useAuthStore } from "@/store/auth";
import { useI18n } from "@/i18n";

interface Domain { id: number; name: string; is_primary: boolean }
interface User { id: number; local_part: string; display_name: string; quota_bytes: number; used_bytes: number; is_admin: boolean; is_active: boolean; status: string; trusted_email: string; totp_enabled: boolean; domain_id: number; roles?: { code: string; name: string }[];
  max_mails?: number | null; cloud_max_file_bytes?: number | null; max_group_recipients?: number | null;
  cloud_retain_days?: number | null; cloud_quota_bytes?: number | null; cloud_ttl_days?: number | null;
  max_filter_rules?: number | null; max_aggregate_rules?: number | null; max_contact_groups?: number | null; max_mail_list_members?: number | null;
  max_mail_templates?: number | null; max_devices?: number | null; max_external_accounts?: number | null;
  max_notes?: number | null; mail_recovery_days?: number | null; trash_retention_days?: number | null;
}
interface AuditItem { id: number; ip: string; user_agent: string; success: boolean; failure_reason: string; created_at: string }
interface RoleOption { id: number; code: string; name: string; is_builtin: boolean }
interface Binding { id: number; user_id: number; role_id: number; role_code: string; role_name: string; domain_id: number; domain_name: string }
interface DNSRecord { type: string; name: string; value: string; found: boolean; detail: string }
interface MailMeta { id: number; folder: string; subject: string; from: string; from_name: string; to: string; date: string; size: number; is_read: boolean; message_id: string; outbox_status?: string; delivered_at?: string; outbox_error?: string }
interface MailView extends MailMeta { body_text: string; html_body: string }
interface StorageSummary { domain_count: number; user_count: number; total_used: number; total_quota: number; top_users: { email: string; used_bytes: number; quota_bytes: number }[]; archive_count: number; archive_users: { email: string; days: number }[] }

function fmtBytes(n: number) {
  if (n < 1024 * 1024) return `${(n / 1024).toFixed(0)} KB`;
  if (n < 1024 * 1024 * 1024) return `${(n / 1024 / 1024).toFixed(1)} MB`;
  return `${(n / 1024 / 1024 / 1024).toFixed(2)} GB`;
}

// 域与用户:存储汇总 + 域管理 + 用户生命周期 + RBAC 授权 + DNS 指引 + 邮件审查
export default function DomainsUsers() {
  const { t, lang } = useI18n();
  const locale = lang === "zh" ? "zh-CN" : "en-US";
  const user = useAuthStore((s) => s.user);
  const permissions = useAuthStore((s) => s.permissions);
  const can = (codes: string[]) => user?.is_admin || codes.some((c) => permissions.includes(c));
  const canWriteUsers = can(["users.write"]);
  const canWriteDomains = can(["domains.write"]);
  const canManageRoles = can(["roles.write"]);
  const canLifecycle = can(["users.lifecycle"]);
  const canReview = can(["review.read"]);
  const canDNS = can(["domains.read"]);

  const [domains, setDomains] = useState<Domain[]>([]);
  const [domainPage, setDomainPage] = useState(1);
  const [sel, setSel] = useState<number | null>(null);
  const [users, setUsers] = useState<User[]>([]);
  const [deletedUsers, setDeletedUsers] = useState<User[]>([]);
  const [storage, setStorage] = useState<StorageSummary | null>(null);
  const [newDomain, setNewDomain] = useState("");
  // 新用户表单:用户名/密码/配额(数值+单位;留空则用系统默认)
  // 额度字段键列表
  const limitKeys = ["max_mails","cloud_max_file_bytes","max_group_recipients","cloud_retain_days","cloud_quota_bytes","cloud_ttl_days","max_filter_rules","max_aggregate_rules","max_contact_groups","max_mail_list_members","max_mail_templates","max_devices","max_external_accounts","max_notes","mail_recovery_days","trash_retention_days"] as const;
  type LimitKey = typeof limitKeys[number];
  const [limits, setLimits] = useState<Record<LimitKey, string>>({} as Record<LimitKey, string>);
  const [origLimits, setOrigLimits] = useState<Record<LimitKey, string>>({} as Record<LimitKey, string>);

  const [newUser, setNewUser] = useState({ local: "", password: "", quota: "", unit: "GB" as "GB" | "MB" });
  const [tab, setTab] = useState<"active" | "deleted">("active");
  const [userPage, setUserPage] = useState(1);
  const [userTotal, setUserTotal] = useState(0);
  const [delPage, setDelPage] = useState(1);
  const [delTotal, setDelTotal] = useState(0);
  const USER_PAGE_SIZE = 20;
  const DEL_PAGE_SIZE = 20;
  const DOMAIN_PAGE_SIZE = 20;
  const [confirm, setConfirm] = useState<{ title: string; message?: string; fn: () => Promise<void> } | null>(null);
  // 用户详情模态
  const [detail, setDetail] = useState<User | null>(null);
  const [audit, setAudit] = useState<AuditItem[]>([]);
  const [auditPage, setAuditPage] = useState(1);
  const [auditTotal, setAuditTotal] = useState(0);
  const [newPass, setNewPass] = useState("");
  const [newName, setNewName] = useState("");
  // 配额修改:数值 + 单位(GB/MB)
  const [quotaVal, setQuotaVal] = useState("");
  const [quotaUnit, setQuotaUnit] = useState<"GB" | "MB">("GB");
  const [bindings, setBindings] = useState<Binding[]>([]);
  const [roleOptions, setRoleOptions] = useState<RoleOption[]>([]);
  const [newBind, setNewBind] = useState({ role_id: 0, domain_id: 0 });
  // 邮件审查
  const [mails, setMails] = useState<MailMeta[]>([]);
  const [mailPage, setMailPage] = useState(1);
  const [mailTotal, setMailTotal] = useState(0);
  const [mailView, setMailView] = useState<MailView | null>(null);
  const [reviewReason, setReviewReason] = useState("");
  // DNS 指引模态
  const [dnsDomain, setDnsDomain] = useState<Domain | null>(null);
  const [dnsRecords, setDnsRecords] = useState<DNSRecord[]>([]);
  const [dnsChecking, setDnsChecking] = useState(false);
  const DETAIL_PAGE_SIZE = 10;
  const visibleDomains = domains.slice((domainPage - 1) * DOMAIN_PAGE_SIZE, domainPage * DOMAIN_PAGE_SIZE);
  useEffect(() => setDomainPage((p) => Math.min(p, Math.max(1, Math.ceil(domains.length / DOMAIN_PAGE_SIZE)))), [domains.length]);

  async function loadAudit(userID: number, page: number) {
    const r = await api.get<{ items: AuditItem[]; total: number }>(`/admin/users/${userID}/audit?page=${page}&size=${DETAIL_PAGE_SIZE}`);
    setAudit(r.items ?? []);
    setAuditTotal(r.total ?? 0);
  }

  async function loadReviewMails(userID: number, page: number) {
    const r = await api.get<{ items: MailMeta[]; total: number }>(`/admin/users/${userID}/mails?page=${page}&size=${DETAIL_PAGE_SIZE}`);
    setMails(r.items ?? []);
    setMailTotal(r.total ?? 0);
  }

  async function openDetail(u: User) {
    setDetail(u);
    setNewPass("");
    setNewName(u.display_name ?? "");
    // 配额输入默认按 GB 显示当前值;0=不限,空=系统默认
    if (u.quota_bytes !== null && u.quota_bytes !== undefined && u.quota_bytes > 0) {
      setQuotaUnit("GB");
      setQuotaVal(String(Math.round((u.quota_bytes / 1024 / 1024 / 1024) * 100) / 100));
    } else if (u.quota_bytes === 0) {
      setQuotaUnit("GB");
      setQuotaVal("0"); // 0=不限
    } else {
      setQuotaVal(""); // 系统默认
    }
    // 初始化额度字段(GB 字段转为 GB 显示,其他直接数字)
    const initL = {} as Record<LimitKey, string>;
    for (const k of limitKeys) {
      const v = (u as unknown as Record<string, unknown>)[k];
      if (v === null || v === undefined) { initL[k] = ""; }
      else if (k === "cloud_max_file_bytes" || k === "cloud_quota_bytes") { initL[k] = String(Math.round((Number(v) / 1024 / 1024 / 1024) * 100) / 100); }
      else { initL[k] = String(v); }
    }
    setLimits(initL);
    setOrigLimits({ ...initL });
    setReviewReason("");
    setAuditPage(1);
    try {
      await loadAudit(u.id, 1);
    } catch { setAudit([]); setAuditTotal(0); }
    if (canManageRoles) {
      try {
        const [b, ro] = await Promise.all([
          api.get<{ items: Binding[] }>(`/admin/users/${u.id}/roles`),
          api.get<RoleOption[]>("/admin/roles"),
        ]);
        setBindings(b.items ?? []);
        setRoleOptions(ro ?? []);
        setNewBind({ role_id: ro?.[0]?.id ?? 0, domain_id: 0 });
      } catch { setBindings([]); setRoleOptions([]); }
    }
    if (canReview) {
      setMailPage(1);
      try {
        await loadReviewMails(u.id, 1);
      } catch { setMails([]); setMailTotal(0); }
    }
  }
  function closeDetail() {
    setDetail(null); setAudit([]); setAuditTotal(0); setNewPass(""); setBindings([]); setRoleOptions([]); setMails([]); setMailTotal(0); setMailView(null);
  }

  async function loadDomains() {
    const ds = await api.get<Domain[]>("/admin/domains");
    setDomains(ds);
    if (sel === null && ds.length > 0) setSel(ds[0].id);
  }
  async function loadUsers(id: number) {
    const r = await api.get<{ items: User[] | null; total: number }>(`/admin/domains/${id}/users?page=${userPage}&size=${USER_PAGE_SIZE}`);
    setUsers(r.items ?? []);
    setUserTotal(r.total ?? 0);
  }
  async function loadAll() {
    try {
      await Promise.all([loadDomains(), loadStorage(), loadDeleted()]);
    } catch (e) { toast(e instanceof Error ? e.message : "error"); }
  }
  async function loadStorage() {
    try {
      setStorage(await api.get<StorageSummary>("/admin/storage/summary"));
    } catch { /* 权限不足时静默 */ }
  }
  async function loadDeleted() {
    try {
      const r = await api.get<{ items: User[] | null; total: number }>(`/admin/users/deleted?page=${delPage}&size=${DEL_PAGE_SIZE}`);
      setDeletedUsers(r.items ?? []);
      setDelTotal(r.total ?? 0);
    } catch { setDeletedUsers([]); }
  }
  useEffect(() => { loadAll(); /* eslint-disable-next-line */ }, []);
  // 域切换时已在事件中重置分页,单一 effect 统一加载(避免切换瞬间双请求)
  useEffect(() => { if (sel !== null) loadUsers(sel); /* eslint-disable-next-line */ }, [sel, userPage]);
  useEffect(() => { loadDeleted(); /* eslint-disable-next-line */ }, [delPage]);

  const run = (fn: () => Promise<unknown>) => async () => {
    try { await fn(); } catch (e) { toast(e instanceof Error ? e.message : "error"); }
  };

  async function reloadDetail(d: User) {
    if (sel !== null) await loadUsers(sel);
    const b = await api.get<{ items: Binding[] }>(`/admin/users/${d.id}/roles`);
    setBindings(b.items ?? []);
    if (canReview) {
      const r = await api.get<{ items: MailMeta[] }>(`/admin/users/${d.id}/mails?size=30`);
      setMails(r.items ?? []);
    }
  }

  async function openDNS(d: Domain) {
    setDnsDomain(d);
    setDnsRecords([]);
    setDnsChecking(true);
    try {
      const r = await api.get<{ records: DNSRecord[] }>(`/admin/domains/${d.id}/dns`);
      setDnsRecords(r.records ?? []);
    } catch (e) { toast(e instanceof Error ? e.message : "error"); }
    setDnsChecking(false);
  }
  async function recheckDNS() {
    if (!dnsDomain) return;
    setDnsChecking(true);
    try {
      const r = await api.get<{ records: DNSRecord[] }>(`/admin/domains/${dnsDomain.id}/dns`);
      setDnsRecords(r.records ?? []);
    } catch (e) { toast(e instanceof Error ? e.message : "error"); }
    setDnsChecking(false);
  }
  async function copyText(v: string) {
    try { await navigator.clipboard.writeText(v); toast(t("dns.copied")); } catch { /* 剪贴板不可用时静默 */ }
  }

  async function openMail(m: MailMeta) {
    try {
      const v = await api.get<MailView>(`/admin/mails/${m.id}?reason=${encodeURIComponent(reviewReason)}`);
      setMailView(v);
    } catch (e) { toast(e instanceof Error ? e.message : "error"); }
  }

  // 详情底部「应用并保存」:一次性提交显示名、配额与额度字段(仅提交有变化的字段)
  async function saveDetail() {
    if (!detail) return;
    const patch: Record<string, unknown> = {};
    if (newName !== (detail.display_name ?? "")) patch.display_name = newName.trim();
    // 配额:空字符串=恢复系统默认(null),数字=具体值;0 也是合法值(0=不限),因此与 "" 区分处理
    if (quotaVal === "") {
      if (detail.quota_bytes !== null && detail.quota_bytes !== undefined) patch.quota_bytes = null;
    } else if (quotaVal !== null && quotaVal !== undefined) {
      const v = Number(quotaVal);
      if (!Number.isNaN(v) && v >= 0) {
        const bytes = Math.round(v * (quotaUnit === "GB" ? 1024 * 1024 * 1024 : 1024 * 1024));
        if (bytes !== detail.quota_bytes) patch.quota_bytes = bytes;
      }
    }
    // 额度字段:空字符串=null(恢复系统默认),数字=具体值(GB字段乘回字节);负数/NaN 拒绝提交
    for (const k of limitKeys) {
      if (limits[k] !== origLimits[k]) {
        if (limits[k] === "") { patch[k] = null; }
        else {
          const n = Number(limits[k]);
          if (!Number.isFinite(n) || n < 0) { toast(t("users.limit_invalid")); return; }
          if ((k === "cloud_max_file_bytes" || k === "cloud_quota_bytes") && n > 0) {
            patch[k] = Math.round(n * 1024 * 1024 * 1024);
          } else { patch[k] = n; }
        }
      }
    }
    if (Object.keys(patch).length === 0) return;
    try {
      await api.patch(`/admin/users/${detail.id}`, patch);
      // 函数式更新避免多次 setState 基于同一旧快照互相覆盖
      setDetail((prev) => {
        if (!prev) return prev;
        const next = { ...prev };
        if (patch.display_name !== undefined) next.display_name = patch.display_name as string;
        if (patch.quota_bytes !== undefined) next.quota_bytes = patch.quota_bytes as number;
        return next;
      });
      if (patch.quota_bytes !== undefined) toast(t("users.quota_saved"));
      // 更新原始额度值
      setOrigLimits({ ...limits });
      if (sel !== null) await loadUsers(sel);
      toast(t("common.saved"));
    } catch (e) { toast(e instanceof Error ? e.message : t("common.save_failed")); }
  }

  // 表单是否有未保存变更(显示名或配额);quotaVal="0" 表示 0=不限,同样参与变更检测
  const quotaDraftBytes =
    quotaVal === ""
      ? null
      : (() => {
          const v = Number(quotaVal);
          if (Number.isNaN(v) || v < 0) return null;
          return Math.round(v * (quotaUnit === "GB" ? 1024 * 1024 * 1024 : 1024 * 1024));
        })();
  const limitChanged = limitKeys.some((k) => limits[k] !== origLimits[k]);
  const detailDirty =
    canWriteUsers &&
    (newName !== (detail?.display_name ?? "") ||
      (quotaDraftBytes !== null && quotaDraftBytes !== detail?.quota_bytes) ||
      (quotaVal === "" && detail?.quota_bytes !== null && detail?.quota_bytes !== undefined) ||
      limitChanged);

  const selDomain = domains.find((d) => d.id === sel);

  return (
    <div className="space-y-6">
      <PageHeader
        title={t("users.title")}
        actions={
          <Button variant="ghost" size="sm" onClick={run(loadAll)}><RefreshCw className="size-3.5" /> {t("common.refresh")}</Button>
        }
      />
      {/* 存储汇总(users.read) */}
      {storage && (
        <Card>
          <div className="mb-3 flex items-center justify-between">
            <div className="text-sm font-semibold text-ink-100">{t("users.storage")}</div>
            <button onClick={run(loadStorage)} className="inline-flex items-center gap-1.5 rounded-lg px-2 py-1 text-xs text-ink-400 hover:bg-ink-850 hover:text-ink-100 cursor-pointer">
              <RefreshCw className="size-3.5" /> {t("common.refresh")}
            </button>
          </div>
          <div className="grid grid-cols-2 gap-4 md:grid-cols-4">
            <div className="rounded-lg border border-ink-700 bg-ink-950 p-3">
              <div className="text-xs text-ink-400">{t("storage.total_used")}</div>
              <div className="mt-1 text-lg font-semibold text-ink-100">{fmtBytes(storage.total_used)}</div>
            </div>
            <div className="rounded-lg border border-ink-700 bg-ink-950 p-3">
              <div className="text-xs text-ink-400">{t("storage.total_quota")}</div>
              <div className="mt-1 text-lg font-semibold text-ink-100">{fmtBytes(storage.total_quota)}</div>
            </div>
            <div className="rounded-lg border border-ink-700 bg-ink-950 p-3">
              <div className="text-xs text-ink-400">{t("storage.user_count")}</div>
              <div className="mt-1 text-lg font-semibold text-ink-100">{storage.user_count}</div>
            </div>
            <div className="rounded-lg border border-ink-700 bg-ink-950 p-3">
              <div className="text-xs text-ink-400">{t("storage.archive")}</div>
              <div className="mt-1 text-lg font-semibold text-ink-100">{storage.archive_count}</div>
            </div>
          </div>
          {(storage.top_users.length > 0 || storage.archive_users.length > 0) && (
            <div className="mt-4 grid gap-4 md:grid-cols-2">
              <div>
                <div className="mb-1.5 text-xs text-ink-400">{t("storage.top_users")}</div>
                <div className="space-y-1">
                  {storage.top_users.map((u) => (
                    <div key={u.email} className="flex items-center gap-2 text-xs">
                      <span className="min-w-0 flex-1 truncate text-ink-300">{u.email}</span>
                      <span className="h-1.5 w-24 overflow-hidden rounded bg-ink-800">
                        <span
                          className="block h-full rounded bg-accent-500"
                          style={{ width: `${u.quota_bytes > 0 ? Math.min(100, (u.used_bytes / u.quota_bytes) * 100) : 0}%` }}
                        />
                      </span>
                      <span className="w-24 text-right text-ink-500">{fmtBytes(u.used_bytes)}</span>
                    </div>
                  ))}
                </div>
              </div>
              <div>
                <div className="mb-1.5 text-xs text-ink-400">{t("storage.archive_users")}</div>
                <div className="space-y-1">
                  {storage.archive_users.map((a) => (
                    <div key={a.email} className="flex items-center justify-between text-xs">
                      <span className="truncate text-ink-300">{a.email}</span>
                      <span className="text-ink-500">{a.days} d</span>
                    </div>
                  ))}
                </div>
              </div>
            </div>
          )}
        </Card>
      )}

      <Card>
        <div className="mb-3 flex items-center justify-between">
          <div className="text-sm font-semibold text-ink-100">{t("domains.title")}</div>
        </div>
        <div className="flex flex-wrap items-center gap-2">
          {visibleDomains.map((d) => (
            <span key={d.id} className="inline-flex items-center gap-1">
              <button
                onClick={() => { setSel(d.id); setUserPage(1); }}
                className={cn(
                  "rounded-lg border px-3 py-1.5 text-xs cursor-pointer transition-colors",
                  sel === d.id
                    ? "border-accent-500 bg-accent-500 text-on-accent"
                    : "border-ink-700 text-ink-300 hover:bg-ink-850"
                )}
              >
                {d.name}{d.is_primary ? ` (${t("domains.primary")})` : ""}
              </button>
              {canDNS && (
                <button
                  className="rounded-lg border border-ink-700 px-2 py-1.5 text-xs text-ink-400 hover:bg-ink-850 hover:text-ink-100 cursor-pointer"
                  title={t("users.dns")}
                  onClick={() => openDNS(d)}
                >
                  <Globe className="size-3.5" />
                </button>
              )}
              {canWriteDomains && !d.is_primary && (
                <button
                  className="text-ink-500 hover:text-danger cursor-pointer"
                  title={t("domains.delete")}
                  onClick={() => {
                    // 高危级联操作:必须输入域名全名确认,防误触删除整域数据
                    const input = window.prompt(t("domains.delete_confirm_type").replace("{name}", d.name), "");
                    if (!input || input.trim() !== d.name) return;
                    setConfirm({
                      title: `${t("domains.delete")} ${d.name}?`,
                      message: t("domains.delete_confirm"),
                      fn: async () => {
                        await api.del(`/admin/domains/${d.id}`);
                        // 重新拉取域列表,删除当前选中域后回落到剩余第一个域
                        const ds = await api.get<Domain[]>("/admin/domains");
                        setDomains(ds);
                        const next = ds.find((x) => x.id !== d.id) ?? ds[0];
                        if (sel === d.id) setSel(next?.id ?? null);
                        if (next) await loadUsers(next.id);
                      },
                    });
                  }}
                >
                  <Trash2 className="size-3.5" />
                </button>
              )}
            </span>
          ))}
        </div>
        <Pagination
          page={domainPage}
          total={domains.length}
          pageSize={DOMAIN_PAGE_SIZE}
          onChange={(page) => {
            setDomainPage(page);
            const next = domains[(page - 1) * DOMAIN_PAGE_SIZE];
            if (next) { setSel(next.id); setUserPage(1); }
          }}
        />
        {canWriteDomains && (
          <div className="mt-3 flex gap-2">
            <Input placeholder={t("domains.placeholder")} value={newDomain} onChange={(e) => setNewDomain(e.target.value)} className="max-w-xs" />
            <Button size="sm" onClick={run(async () => { await api.post("/admin/domains", { name: newDomain }); setNewDomain(""); await loadDomains(); })}>
              <Plus className="size-3.5" /> {t("domains.add")}
            </Button>
          </div>
        )}
      </Card>

      <Card>
        <div className="mb-3 flex items-center justify-between">
          <div className="flex items-center gap-3">
            <div className="text-sm font-semibold text-ink-100">{t("users.title")}</div>
            {canLifecycle && (
              <div className="flex rounded-lg border border-ink-700 p-0.5">
                <button
                  onClick={() => setTab("active")}
                  className={cn("rounded-md px-2.5 py-1 text-xs cursor-pointer", tab === "active" ? "bg-accent-500 text-on-accent" : "text-ink-400 hover:text-ink-100")}
                >
                  {t("users.active")}
                </button>
                <button
                  onClick={() => setTab("deleted")}
                  className={cn("rounded-md px-2.5 py-1 text-xs cursor-pointer", tab === "deleted" ? "bg-accent-500 text-on-accent" : "text-ink-400 hover:text-ink-100")}
                >
                  {t("users.deleted_tab")}
                </button>
              </div>
            )}
          </div>
          <span className="text-xs text-ink-500">{selDomain?.name}</span>
        </div>

        {tab === "active" ? (
          <>
            <Table head={[t("users.name"), t("users.type"), t("users.quota"), t("users.status"), ""]}>
              {users.map((u) => (
                <Tr key={u.id}>
                  <Td>
                    <span className="inline-flex items-center gap-1.5">
                      {u.local_part}
                      {u.is_admin && <Badge>{t("users.admin")}</Badge>}
                      {u.totp_enabled && <Badge className="bg-ink-700 text-ink-200">{t("users.totp")}</Badge>}
                    </span>
                    {u.display_name && <div className="text-[10px] text-ink-500">{u.display_name}</div>}
                  </Td>
                  <Td>
                    {(u.roles ?? []).length === 0 ? (
                      <span className="text-ink-500">-</span>
                    ) : (
                      <span className="flex flex-wrap gap-1">
                        {(u.roles ?? []).map((r) => (
                          <span key={r.code} className="rounded bg-ink-850 px-1.5 py-0.5 text-[10px] text-ink-300">{r.name}</span>
                        ))}
                      </span>
                    )}
                  </Td>
                  <Td>
                    <div className="flex items-center gap-2">
                      <span className="h-1.5 w-20 overflow-hidden rounded bg-ink-800">
                        <span
                          className="block h-full rounded bg-accent-500"
                          style={{ width: `${u.quota_bytes > 0 ? Math.min(100, (u.used_bytes / u.quota_bytes) * 100) : 0}%` }}
                        />
                      </span>
                      <span className="text-xs">{fmtBytes(u.used_bytes)} / {fmtBytes(u.quota_bytes)}</span>
                    </div>
                  </Td>
                  <Td>
                    {u.status === "pending_review" ? (
                      <Badge className="bg-accent-500/15 text-accent-500">{t("users.pending_review")}</Badge>
                    ) : u.is_active ? (
                      t("users.active")
                    ) : (
                      t("users.disabled")
                    )}
                  </Td>
                  <Td className="text-right">
                    <button className="mr-3 text-xs text-ink-400 hover:text-ink-100 cursor-pointer" onClick={run(() => openDetail(u))}>
                      {t("users.detail")}
                    </button>
                    {u.status === "pending_review" ? (
                      canLifecycle && (
                        <>
                          <button
                            className="mr-3 text-xs text-accent-500 hover:opacity-70 cursor-pointer"
                            onClick={run(async () => { await api.post(`/admin/users/${u.id}/approve`); if (sel !== null) await loadUsers(sel); })}
                          >
                            {t("users.approve_act")}
                          </button>
                          <button className="text-danger hover:opacity-70 cursor-pointer"
                            onClick={() => setConfirm({ title: `${t("users.reject_act")} ${u.local_part}?`, fn: async () => { await api.post(`/admin/users/${u.id}/reject`); if (sel !== null) await loadUsers(sel); } })}>
                            {t("users.reject_act")}
                          </button>
                        </>
                      )
                    ) : (
                      canWriteUsers && (
                        <>
                          <button
                            className="mr-3 text-xs text-ink-400 hover:text-ink-100 cursor-pointer"
                            onClick={run(async () => { await api.patch(`/admin/users/${u.id}`, { is_active: !u.is_active }); if (sel !== null) await loadUsers(sel); })}
                          >
                            {u.is_active ? t("users.disable_act") : t("users.enable_act")}
                          </button>
                          <button className="text-danger hover:opacity-70 cursor-pointer" title={t("common.delete")}
                            onClick={() => setConfirm({ title: `${t("common.delete")} ${u.local_part}?`, fn: async () => { await api.del(`/admin/users/${u.id}`); if (sel !== null) await loadUsers(sel); await loadDeleted(); } })}>
                            <Trash2 className="size-3.5" />
                          </button>
                        </>
                      )
                    )}
                  </Td>
                </Tr>
              ))}
            </Table>
            {users.length === 0 && <TableEmpty colSpan={5} title={t("common.empty")} />}
            <Pagination page={userPage} total={userTotal} pageSize={USER_PAGE_SIZE} onChange={setUserPage} />
            {canWriteUsers && (
              <div className="mt-3 flex flex-wrap items-center gap-2">
                <Input placeholder={t("users.local")} value={newUser.local} onChange={(e) => setNewUser({ ...newUser, local: e.target.value })} className="max-w-32" />
                <PasswordInput placeholder={t("users.pass_ph")} value={newUser.password} onChange={(e) => setNewUser({ ...newUser, password: e.target.value })} className="max-w-40" />
                <Input type="number" min="0.001" step="any" placeholder={t("users.quota_create_ph")} title={t("users.quota_create_hint")} value={newUser.quota} onChange={(e) => setNewUser({ ...newUser, quota: e.target.value })} className="max-w-24" />
                <Select value={newUser.unit} onChange={(e) => setNewUser({ ...newUser, unit: e.target.value as "GB" | "MB" })} className="py-1.5 text-xs">
                  <option value="GB">{t("users.quota_unit_gb")}</option>
                  <option value="MB">{t("users.quota_unit_mb")}</option>
                </Select>
                <Button size="sm" disabled={!newUser.local || newUser.password.length < 8} onClick={run(async () => {
                  const qv = Number(newUser.quota);
                  const quotaBytes = newUser.quota && qv > 0 ? Math.round(qv * (newUser.unit === "GB" ? 1024 * 1024 * 1024 : 1024 * 1024)) : 0;
                  await api.post("/admin/users", { domain_id: sel, local_part: newUser.local, password: newUser.password, quota_bytes: quotaBytes });
                  setNewUser({ local: "", password: "", quota: "", unit: "GB" });
                  if (sel !== null) await loadUsers(sel);
                })}>
                  <Plus className="size-3.5" /> {t("users.add")}
                </Button>
              </div>
            )}
          </>
        ) : (
          <>
            <Table head={[t("users.name"), t("domains.title"), t("users.status"), ""]}>
              {deletedUsers.map((u) => (
                <Tr key={u.id}>
                  <Td>{u.local_part}</Td>
                  <Td>{domains.find((d) => d.id === u.domain_id)?.name ?? `#${u.domain_id}`}</Td>
                  <Td className="text-ink-500">{t("users.disabled")}</Td>
                  <Td className="text-right">
                    <button
                      className="inline-flex items-center gap-1 text-xs text-ink-400 hover:text-ink-100 cursor-pointer"
                      onClick={() => setConfirm({
                        title: `${t("users.restore")} ${u.local_part}?`,
                        message: t("users.restore_confirm"),
                        fn: async () => {
                          await api.post(`/admin/users/${u.id}/restore`);
                          toast(t("users.restored"));
                          await loadDeleted();
                          // 仅当选域存在时刷新用户列表,避免请求非法域 ID 报错
                          if (sel !== null) await loadUsers(sel);
                        },
                      })}
                    >
                      <RotateCcw className="size-3.5" /> {t("users.restore")}
                    </button>
                  </Td>
                </Tr>
              ))}
            </Table>
            {deletedUsers.length === 0 && <TableEmpty colSpan={4} title={t("users.deleted_empty")} />}
            <Pagination page={delPage} total={delTotal} pageSize={DEL_PAGE_SIZE} onChange={setDelPage} />
          </>
        )}
      </Card>

      {/* 用户详情模态(表单化:页头 + 分区表单 + 底部固定操作栏) */}
      {detail && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/50 p-6" onClick={closeDetail}>
          <div className="flex max-h-[90vh] w-full max-w-2xl flex-col overflow-hidden rounded-[10px] border border-ink-700 bg-ink-900" onClick={(e) => e.stopPropagation()}>
            {/* 页头:头像 + 账号 + 状态徽标 + 关闭 */}
            <div className="flex items-center gap-3 border-b border-ink-700 px-5 py-4">
              <div className="flex size-10 shrink-0 items-center justify-center rounded-full bg-accent-500 text-sm font-semibold text-on-accent">
                {(detail.display_name || detail.local_part).charAt(0).toUpperCase()}
              </div>
              <div className="min-w-0 flex-1">
                <div className="flex flex-wrap items-center gap-2">
                  <span className="truncate text-sm font-semibold text-ink-100">{detail.local_part}</span>
                  <Badge className={detail.is_active ? "" : "opacity-60"}>
                    {detail.is_active ? t("users.active") : t("users.disabled")}
                  </Badge>
                  {detail.totp_enabled && <Badge className="bg-ink-700 text-ink-200">{t("users.totp")}</Badge>}
                </div>
                <div className="mt-0.5 truncate text-xs text-ink-400">{detail.display_name || detail.local_part}</div>
              </div>
              <button onClick={closeDetail} className="rounded-lg p-1.5 text-ink-400 hover:bg-ink-850 hover:text-ink-100 cursor-pointer">
                <X className="size-4" />
              </button>
            </div>

            {/* 表单内容区 */}
            <div className="flex-1 space-y-4 overflow-y-auto p-5">
              {/* 基本信息(显示名/容量配额/重置密码;保存按钮唯一位置在底部操作栏) */}
              <Card className="!p-4">
                <div className="mb-3 text-sm font-semibold text-ink-100">{t("users.basic_info")}</div>
                <div className="space-y-3">
                  <FieldRow label={t("users.display_name")}>
                    <Input placeholder={t("users.display_name")} value={newName} onChange={(e) => setNewName(e.target.value)} disabled={!canWriteUsers} />
                  </FieldRow>
                  <FieldRow label={t("users.quota_title")} hint={`${t("users.quota_current")}: ${fmtBytes(detail.used_bytes)} / ${fmtBytes(detail.quota_bytes)}`}>
                    <div className="flex gap-2">
                      <Input type="number" min="0.001" step="any" placeholder={t("users.quota_ph")} value={quotaVal} onChange={(e) => setQuotaVal(e.target.value)} className="max-w-32" disabled={!canWriteUsers} />
                      <Select value={quotaUnit} onChange={(e) => setQuotaUnit(e.target.value as "GB" | "MB")} className="py-1.5 text-xs" disabled={!canWriteUsers}>
                        <option value="GB">{t("users.quota_unit_gb")}</option>
                        <option value="MB">{t("users.quota_unit_mb")}</option>
                      </Select>
                    </div>
                  </FieldRow>
                  <FieldRow label={t("users.reset_pass")}>
                    <div className="flex gap-2">
                      <PasswordInput placeholder={t("users.new_pass")} value={newPass} onChange={(e) => setNewPass(e.target.value)} className="max-w-56" disabled={!canWriteUsers} />
                      <Button variant="outline" size="sm" disabled={!canWriteUsers || newPass.length < 8} onClick={run(async () => {
                        await api.patch(`/admin/users/${detail.id}`, { password: newPass });
                        setNewPass("");
                        toast(t("users.reset_done"));
                      })}>
                        {t("users.reset_pass")}
                      </Button>
                    </div>
                  </FieldRow>
                </div>
              </Card>

              {/* 账户额度卡 1:容量与存储 */}
              <Card className="!p-4">
                <div className="mb-3 text-sm font-semibold text-ink-100">{t("limits.card_storage")}</div>
                <div className="space-y-3">
                  <FieldRow label={t("limits.max_mails")} hint={t("limits.hint_null_zero")}>
                    <Input type="number" min="0" placeholder={t("limits.ph_default")} value={limits.max_mails ?? ""} onChange={(e) => setLimits({ ...limits, max_mails: e.target.value })} disabled={!canWriteUsers} />
                  </FieldRow>
                  <FieldRow label={t("limits.cloud_quota_bytes")} hint={t("limits.hint_null_zero_gb")}>
                    <Input type="number" min="0" step="0.01" placeholder={t("limits.ph_default")} value={limits.cloud_quota_bytes ?? ""} onChange={(e) => setLimits({ ...limits, cloud_quota_bytes: e.target.value })} disabled={!canWriteUsers} />
                  </FieldRow>
                  <FieldRow label={t("limits.cloud_max_file_bytes")} hint={t("limits.hint_null_zero_gb")}>
                    <Input type="number" min="0" step="0.01" placeholder={t("limits.ph_default")} value={limits.cloud_max_file_bytes ?? ""} onChange={(e) => setLimits({ ...limits, cloud_max_file_bytes: e.target.value })} disabled={!canWriteUsers} />
                  </FieldRow>
                  <FieldRow label={t("limits.cloud_retain_days")} hint={t("limits.hint_null_zero")}>
                    <Input type="number" min="0" placeholder={t("limits.ph_default")} value={limits.cloud_retain_days ?? ""} onChange={(e) => setLimits({ ...limits, cloud_retain_days: e.target.value })} disabled={!canWriteUsers} />
                  </FieldRow>
                  <FieldRow label={t("limits.cloud_ttl_days")} hint={t("limits.hint_null_zero")}>
                    <Input type="number" min="0" placeholder={t("limits.ph_default")} value={limits.cloud_ttl_days ?? ""} onChange={(e) => setLimits({ ...limits, cloud_ttl_days: e.target.value })} disabled={!canWriteUsers} />
                  </FieldRow>
                </div>
              </Card>

              {/* 账户额度卡 2:邮件能力 */}
              <Card className="!p-4">
                <div className="mb-3 text-sm font-semibold text-ink-100">{t("limits.card_mail")}</div>
                <div className="space-y-3">
                  <FieldRow label={t("limits.max_group_recipients")} hint={t("limits.hint_null_zero")}>
                    <Input type="number" min="0" placeholder={t("limits.ph_default")} value={limits.max_group_recipients ?? ""} onChange={(e) => setLimits({ ...limits, max_group_recipients: e.target.value })} disabled={!canWriteUsers} />
                  </FieldRow>
                  <FieldRow label={t("limits.max_filter_rules")} hint={t("limits.hint_null_zero")}>
                    <Input type="number" min="0" placeholder={t("limits.ph_default")} value={limits.max_filter_rules ?? ""} onChange={(e) => setLimits({ ...limits, max_filter_rules: e.target.value })} disabled={!canWriteUsers} />
                  </FieldRow>
                  <FieldRow label={t("limits.max_aggregate_rules")} hint={t("limits.hint_null_zero")}>
                    <Input type="number" min="0" placeholder={t("limits.ph_default")} value={limits.max_aggregate_rules ?? ""} onChange={(e) => setLimits({ ...limits, max_aggregate_rules: e.target.value })} disabled={!canWriteUsers} />
                  </FieldRow>
                  <FieldRow label={t("limits.max_contact_groups")} hint={t("limits.hint_null_zero")}>
                    <Input type="number" min="0" placeholder={t("limits.ph_default")} value={limits.max_contact_groups ?? ""} onChange={(e) => setLimits({ ...limits, max_contact_groups: e.target.value })} disabled={!canWriteUsers} />
                  </FieldRow>
                  <FieldRow label={t("limits.max_mail_list_members")} hint={t("limits.hint_default_100")}>
                    <Input type="number" min="0" placeholder="100" value={limits.max_mail_list_members ?? ""} onChange={(e) => setLimits({ ...limits, max_mail_list_members: e.target.value })} disabled={!canWriteUsers} />
                  </FieldRow>
                  <FieldRow label={t("limits.max_mail_templates")} hint={t("limits.hint_null_zero")}>
                    <Input type="number" min="0" placeholder={t("limits.ph_default")} value={limits.max_mail_templates ?? ""} onChange={(e) => setLimits({ ...limits, max_mail_templates: e.target.value })} disabled={!canWriteUsers} />
                  </FieldRow>
                  <FieldRow label={t("limits.max_notes")} hint={t("limits.hint_null_zero")}>
                    <Input type="number" min="0" placeholder={t("limits.ph_default")} value={limits.max_notes ?? ""} onChange={(e) => setLimits({ ...limits, max_notes: e.target.value })} disabled={!canWriteUsers} />
                  </FieldRow>
                </div>
              </Card>

              {/* 账户额度卡 3:安全与恢复 */}
              <Card className="!p-4">
                <div className="mb-3 text-sm font-semibold text-ink-100">{t("limits.card_security")}</div>
                <div className="space-y-3">
                  <FieldRow label={t("limits.max_devices")} hint={t("limits.hint_null_zero")}>
                    <Input type="number" min="0" placeholder={t("limits.ph_default")} value={limits.max_devices ?? ""} onChange={(e) => setLimits({ ...limits, max_devices: e.target.value })} disabled={!canWriteUsers} />
                  </FieldRow>
                  <FieldRow label={t("limits.max_external_accounts")} hint={t("limits.hint_null_zero")}>
                    <Input type="number" min="0" placeholder={t("limits.ph_default")} value={limits.max_external_accounts ?? ""} onChange={(e) => setLimits({ ...limits, max_external_accounts: e.target.value })} disabled={!canWriteUsers} />
                  </FieldRow>
                  <FieldRow label={t("limits.mail_recovery_days")} hint={t("limits.hint_null_zero")}>
                    <Input type="number" min="0" placeholder={t("limits.ph_default")} value={limits.mail_recovery_days ?? ""} onChange={(e) => setLimits({ ...limits, mail_recovery_days: e.target.value })} disabled={!canWriteUsers} />
                  </FieldRow>
                  <FieldRow label={t("limits.trash_retention_days")} hint={t("limits.hint_null_zero")}>
                    <Input type="number" min="0" placeholder={t("limits.ph_default")} value={limits.trash_retention_days ?? ""} onChange={(e) => setLimits({ ...limits, trash_retention_days: e.target.value })} disabled={!canWriteUsers} />
                  </FieldRow>
                </div>
              </Card>

            {canManageRoles && (
              <Card className="!p-4">
                <div className="mb-3 text-sm font-semibold text-ink-100">
                  <ShieldCheck className="mr-1.5 inline size-4" /> {t("roles.user_bindings")}
                </div>
                {bindings.length === 0 ? (
                  <p className="mt-2 text-xs text-ink-500">{t("roles.bind_empty")}</p>
                ) : (
                  <div className="mt-3 space-y-1.5">
                    {bindings.map((b) => (
                      <div key={b.id} className="flex items-center gap-2 rounded-lg border border-ink-700 bg-ink-850 px-2.5 py-2 text-xs">
                        <span className="font-medium text-ink-200">{b.role_name}</span>
                        <Badge className="bg-ink-700 text-ink-200">
                          {b.domain_id === 0 ? t("roles.scope_global") : b.domain_name || `#${b.domain_id}`}
                        </Badge>
                        <button
                          className="ml-auto text-ink-500 hover:text-danger cursor-pointer"
                          title={t("roles.bind_remove")}
                          onClick={run(async () => {
                            await api.del(`/admin/users/${detail.id}/roles/${b.id}`);
                            await reloadDetail(detail);
                          })}
                        >
                          <Trash2 className="size-3.5" />
                        </button>
                      </div>
                    ))}
                  </div>
                )}
                {roleOptions.length > 0 && (
                  <div className="mt-3 flex flex-wrap items-center gap-2">
                    <Select
                      value={String(newBind.role_id)}
                      onChange={(e) => setNewBind({ ...newBind, role_id: Number(e.target.value) })}
                      className="py-1.5 text-xs"
                    >
                      {roleOptions.map((r) => (
                        <option key={r.id} value={r.id}>{r.name}</option>
                      ))}
                    </Select>
                    <Select
                      value={String(newBind.domain_id)}
                      onChange={(e) => setNewBind({ ...newBind, domain_id: Number(e.target.value) })}
                      className="py-1.5 text-xs"
                    >
                      <option value={0}>{t("roles.scope_global")}</option>
                      {domains.map((d) => (
                        <option key={d.id} value={d.id}>{d.name}</option>
                      ))}
                    </Select>
                    <Button
                      size="sm"
                      disabled={!newBind.role_id}
                      onClick={run(async () => {
                        await api.post(`/admin/users/${detail.id}/roles`, { role_id: newBind.role_id, domain_id: newBind.domain_id });
                        await reloadDetail(detail);
                      })}
                    >
                      <Plus className="size-3.5" /> {t("roles.bind_add")}
                    </Button>
                  </div>
                )}
              </Card>
            )}

            {canReview && (
              <Card className="!p-4">
                <div className="mb-3 text-sm font-semibold text-ink-100">
                  <Mail className="mr-1.5 inline size-4" /> {t("users.mail_review")}
                </div>
                {mailView ? (
                  <div className="mt-3 space-y-2">
                    <div className="flex items-center justify-between">
                      <div className="text-xs font-medium text-ink-200">{mailView.subject || t("outbox.none")}</div>
                      <button className="text-xs text-ink-400 hover:text-ink-100 cursor-pointer" onClick={() => setMailView(null)}>
                        {t("common.cancel")}
                      </button>
                    </div>
                    <div className="text-[10px] text-ink-500">
                      {t("review.time")}: {new Date(mailView.date).toLocaleString(locale, { hour12: false })} · {mailView.from || "-"} → {mailView.to || "-"} · {fmtBytes(mailView.size)}
                    </div>
                    <pre className="max-h-48 overflow-y-auto whitespace-pre-wrap rounded-lg border border-ink-700 bg-ink-950 p-2.5 text-xs text-ink-300">
                      {mailView.body_text || mailView.html_body || "(empty)"}
                    </pre>
                  </div>
                ) : mails.length === 0 ? (
                  <p className="mt-2 text-xs text-ink-500">{t("review.empty")}</p>
                ) : (
                  <>
                    <div className="mt-2 flex gap-2">
                      <Input placeholder={t("review.reason_ph")} value={reviewReason} onChange={(e) => setReviewReason(e.target.value)} className="max-w-56" />
                    </div>
                    <div className="mt-2 space-y-1">
                      {mails.map((m) => (
                        <div key={m.id} className="flex items-center gap-2 rounded-lg border border-ink-700 bg-ink-850 px-2.5 py-1.5 text-xs">
                          <span className="min-w-0 flex-1 truncate text-ink-200">{m.subject || t("outbox.none")}</span>
                          {m.outbox_status && (
                            <span
                              className={cn(
                                "shrink-0 rounded px-1.5 py-0.5 text-[10px] font-medium",
                                m.outbox_status === "delivered" ? "bg-ink-700 text-ink-300" :
                                m.outbox_status === "failed" ? "bg-danger/15 text-danger" :
                                m.outbox_status === "cancelled" ? "bg-ink-800 text-ink-500" :
                                "bg-accent-500/15 text-accent-400"
                              )}
                              title={m.outbox_error || undefined}
                            >
                              {t(`review.${m.outbox_status}`)}
                            </span>
                          )}
                          <span className="shrink-0 text-[10px] text-ink-500">{m.folder} · {fmtBytes(m.size)}</span>
                          <button className="shrink-0 text-ink-400 hover:text-ink-100 cursor-pointer" onClick={() => openMail(m)}>
                            {t("review.open")}
                          </button>
                        </div>
                      ))}
                    </div>
                    <Pagination
                      page={mailPage}
                      total={mailTotal}
                      pageSize={DETAIL_PAGE_SIZE}
                      onChange={(p) => { setMailPage(p); if (detail) void loadReviewMails(detail.id, p); }}
                    />
                  </>
                )}
              </Card>
            )}

            <Card className="!p-4">
              <div className="mb-3 text-sm font-semibold text-ink-100">{t("users.audit")}</div>
              {audit.length === 0 ? (
                <p className="text-xs text-ink-500">{t("users.audit_empty")}</p>
              ) : (
                <Table head={[t("review.time"), t("outbox.status"), "IP", t("outbox.error")]}>
                  {audit.map((a) => (
                    <Tr key={a.id}>
                      <Td className="whitespace-nowrap text-ink-500">{new Date(a.created_at).toLocaleString(locale, { hour12: false })}</Td>
                      <Td className={cn("font-medium", a.success ? "text-ink-300" : "text-danger")}>
                        {a.success ? t("users.audit_ok") : t("users.audit_fail")}
                      </Td>
                      <Td className="font-mono">{a.ip || "-"}</Td>
                      <Td className="max-w-40 truncate text-ink-500">{!a.success ? (a.failure_reason || "-") : ""}</Td>
                    </Tr>
                  ))}
                </Table>
              )}
              <Pagination
                page={auditPage}
                total={auditTotal}
                pageSize={DETAIL_PAGE_SIZE}
                onChange={(p) => { setAuditPage(p); if (detail) void loadAudit(detail.id, p); }}
              />
            </Card>
            </div>

            {/* 底部固定操作栏(保存按钮唯一位置) */}
            <ActionBar
              left={
                canWriteUsers && (
                  <div className="flex gap-2">
                    <Button
                      variant="outline"
                      size="sm"
                      onClick={run(async () => {
                        await api.patch(`/admin/users/${detail.id}`, { is_active: !detail.is_active });
                        if (sel !== null) await loadUsers(sel);
                        setDetail({ ...detail, is_active: !detail.is_active });
                      })}
                    >
                      {detail.is_active ? t("users.disable_act") : t("users.enable_act")}
                    </Button>
                    {canLifecycle && detail.totp_enabled && (
                      <Button
                        variant="ghost"
                        size="sm"
                        onClick={() => setConfirm({
                          title: t("users.disable_2fa"),
                          message: t("users.disable_2fa_confirm"),
                          fn: async () => {
                            await api.post(`/admin/users/${detail.id}/disable-2fa`);
                            setDetail({ ...detail, totp_enabled: false });
                            if (sel !== null) await loadUsers(sel);
                          },
                        })}
                      >
                        {t("users.disable_2fa")}
                      </Button>
                    )}
                  </div>
                )
              }
            >
              <Button variant="outline" size="sm" onClick={closeDetail}>{t("common.cancel")}</Button>
              <Button size="sm" disabled={!detailDirty} onClick={run(saveDetail)}>
                {t("settings.apply_save")}
              </Button>
            </ActionBar>
          </div>
        </div>
      )}

      {/* DNS 配置指引模态 */}
      {dnsDomain && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/50 p-6" onClick={() => setDnsDomain(null)}>
          <div className="w-full max-w-xl space-y-4" onClick={(e) => e.stopPropagation()}>
            <Card>
              <div className="flex items-center justify-between">
                <div className="flex items-center gap-2 text-sm font-semibold text-ink-100">
                  <Globe className="size-4" /> {t("dns.title")} · {dnsDomain.name}
                </div>
                <div className="flex items-center gap-2">
                  <Button variant="outline" size="sm" disabled={dnsChecking} onClick={run(recheckDNS)}>
                    {t("dns.check")}
                  </Button>
                  <button onClick={() => setDnsDomain(null)} className="rounded-lg p-1.5 text-ink-400 hover:bg-ink-850 hover:text-ink-100 cursor-pointer">
                    <X className="size-4" />
                  </button>
                </div>
              </div>
              {dnsChecking && dnsRecords.length === 0 ? (
                <div className="py-6 text-center text-xs text-ink-500">{t("common.empty")}</div>
              ) : (
                <div className="mt-3 space-y-2">
                  {dnsRecords.map((r) => (
                    <div key={r.type} className="rounded-lg border border-ink-700 bg-ink-950 p-2.5">
                      <div className="flex items-center gap-2">
                        <Badge className={r.found ? "" : "bg-ink-700 text-ink-200"}>{r.type}</Badge>
                        <span className="font-mono text-xs text-ink-200">{r.name}</span>
                        <span className={cn("ml-auto text-[10px]", r.found ? "text-ink-300" : "text-danger")}>
                          {r.found ? t("dns.found") : t("dns.missing")}
                        </span>
                        {r.value && (
                          <button
                            className="text-[10px] text-ink-400 hover:text-ink-100 cursor-pointer"
                            onClick={() => copyText(r.value)}
                          >
                            {t("dns.copy")}
                          </button>
                        )}
                      </div>
                      {r.value && <div className="mt-1 break-all font-mono text-[10px] text-ink-400">{r.value}</div>}
                      {r.detail && <div className="mt-0.5 text-[10px] text-ink-500">{r.detail}</div>}
                    </div>
                  ))}
                </div>
              )}
            </Card>
          </div>
        </div>
      )}

      {confirm && (
        <ConfirmModal
          title={confirm.title}
          message={confirm.message ?? t("common.confirm_delete")}
          confirmLabel={t("common.confirm")}
          cancelLabel={t("common.cancel")}
          onConfirm={() => { confirm.fn().catch((e) => toast(e instanceof Error ? e.message : "error")); }}
          onClose={() => setConfirm(null)}
        />
      )}
    </div>
  );
}
