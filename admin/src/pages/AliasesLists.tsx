import { Fragment, useEffect, useState, useCallback } from "react";
import { Plus, Trash2, X, RefreshCw, Check } from "lucide-react";
import { api } from "@/api/client";
import { Button, Card, Input, ConfirmModal, PageHeader, Pagination, Table, TableEmpty, Tr, Td, toast, cn } from "@/components/ui";
import { useI18n } from "@/i18n";

interface Domain { id: number; name: string; is_primary: boolean }
interface Alias { id: number; local_part: string; target_address: string; is_active: boolean }
interface MailList { id: number; address: string }
interface ListMember { id: number; address: string }
interface AliasRequest {
  id: number;
  user_id: number;
  user_email: string;
  local_part: string;
  domain_name: string;
  status: string;
  reason: string;
  review_note: string;
  reviewed_at: string;
  created_at: string;
}

// 别名与邮件组:按域管理;删除需确认
export default function AliasesLists() {
  const { t } = useI18n();
  const [domains, setDomains] = useState<Domain[]>([]);
  const [domainPage, setDomainPage] = useState(1);
  const [sel, setSel] = useState<number | null>(null);
  const [aliases, setAliases] = useState<Alias[]>([]);
  const [lists, setLists] = useState<MailList[]>([]);
  const [listPage, setListPage] = useState(1);
  const [members, setMembers] = useState<Record<number, ListMember[]>>({});
  const [memberPages, setMemberPages] = useState<Record<number, number>>({});
  const [expanded, setExpanded] = useState<number | null>(null);
  const [newAlias, setNewAlias] = useState({ local: "", target: "" });
  const [newList, setNewList] = useState("");
  const [newMember, setNewMember] = useState("");
  const [confirm, setConfirm] = useState<{ title: string; fn: () => Promise<void> } | null>(null);
  const [aliasReqs, setAliasReqs] = useState<AliasRequest[]>([]);
  const [aliasReqStatus, setAliasReqStatus] = useState<string>("");
  const [aliasPage, setAliasPage] = useState(1);
  const [aliasTotal, setAliasTotal] = useState(0);
  const [reqPage, setReqPage] = useState(1);
  const [reqTotal, setReqTotal] = useState(0);
  const ALIAS_PAGE_SIZE = 20;
  const REQ_PAGE_SIZE = 20;
  const LIST_PAGE_SIZE = 20;
  const DOMAIN_PAGE_SIZE = 20;
  const MEMBER_PAGE_SIZE = 20;
  const [reqReviewNotes, setReqReviewNotes] = useState<Record<number, string>>({});
  const visibleLists = lists.slice((listPage - 1) * LIST_PAGE_SIZE, listPage * LIST_PAGE_SIZE);
  const visibleDomains = domains.slice((domainPage - 1) * DOMAIN_PAGE_SIZE, domainPage * DOMAIN_PAGE_SIZE);
  useEffect(() => setListPage((p) => Math.min(p, Math.max(1, Math.ceil(lists.length / LIST_PAGE_SIZE)))), [lists.length]);
  useEffect(() => setDomainPage((p) => Math.min(p, Math.max(1, Math.ceil(domains.length / DOMAIN_PAGE_SIZE)))), [domains.length]);

  async function loadDomains() {
    const ds = await api.get<Domain[]>("/admin/domains");
    setDomains(ds);
    if (sel === null && ds.length > 0) setSel(ds[0].id);
  }
  async function loadDetail(id: number) {
    const [as, ls] = await Promise.all([
      api.get<{ items: Alias[] | null; total: number }>(`/admin/domains/${id}/aliases?page=${aliasPage}&size=${ALIAS_PAGE_SIZE}`),
      api.get<MailList[] | null>(`/admin/lists?domain_id=${id}`),
    ]);
    setAliases(as.items ?? []);
    setAliasTotal(as.total ?? 0);
    setLists(ls ?? []);
    setExpanded(null);
    setMembers({});
  }
  async function loadMembers(listId: number) {
    setMembers((prev) => ({ ...prev, [listId]: prev[listId] ?? [] }));
    const ms = await api.get<ListMember[]>(`/admin/lists/${listId}/members`);
    setMembers((prev) => ({ ...prev, [listId]: ms }));
    setMemberPages((prev) => ({
      ...prev,
      [listId]: Math.min(prev[listId] ?? 1, Math.max(1, Math.ceil(ms.length / MEMBER_PAGE_SIZE))),
    }));
  }
  useEffect(() => { loadDomains(); /* eslint-disable-next-line */ }, []);
  // 域切换时已在事件中重置别名分页,单一 effect 统一加载(避免切换瞬间双请求)
  useEffect(() => { if (sel !== null) loadDetail(sel); /* eslint-disable-next-line */ }, [sel, aliasPage]);

  const loadAliasReqs = useCallback(async () => {
    try {
      const qs = aliasReqStatus ? `?status=${aliasReqStatus}&` : `?`;
      const r = await api.get<{ items: AliasRequest[] | null; total: number }>(`/admin/alias-requests${qs}page=${reqPage}&size=${REQ_PAGE_SIZE}`);
      setAliasReqs(r.items ?? []);
      setReqTotal(r.total ?? 0);
    } catch { /* 静默 */ }
  }, [aliasReqStatus, reqPage]);
  // 状态切换时已在事件中重置分页,单一 effect 统一加载
  useEffect(() => { void loadAliasReqs(); }, [loadAliasReqs]);

  const statusBadge = (status: string) => {
    const map: Record<string, { label: string; cls: string }> = {
      pending: { label: t("alias_reqs.pending"), cls: "bg-ink-700 text-ink-200" },
      approved: { label: t("alias_reqs.approved"), cls: "bg-accent-500 text-on-accent" },
      rejected: { label: t("alias_reqs.rejected"), cls: "bg-danger/10 text-danger" },
    };
    const s = map[status] ?? map.pending;
    return <span className={cn("rounded-full px-2 py-0.5 text-[10px] font-medium", s.cls)}>{s.label}</span>;
  };

  const run = (fn: () => Promise<unknown>) => async () => {
    try { await fn(); } catch (e) { toast(e instanceof Error ? e.message : "error"); }
  };

  return (
    <div className="space-y-6">
      <PageHeader title={t("aliases.title")} />
      <div className="flex flex-wrap gap-2">
        {visibleDomains.map((d) => (
          <button
            key={d.id}
            onClick={() => { setSel(d.id); setAliasPage(1); setListPage(1); }}
            className={cn(
              "rounded-lg border px-3 py-1.5 text-xs cursor-pointer transition-colors",
              sel === d.id
                ? "border-accent-500 bg-accent-500 text-on-accent"
                : "border-ink-700 text-ink-300 hover:bg-ink-850"
            )}
          >
            {d.name}{d.is_primary ? ` (${t("domains.primary")})` : ""}
          </button>
        ))}
      </div>
      <Pagination
        page={domainPage}
        total={domains.length}
        pageSize={DOMAIN_PAGE_SIZE}
        onChange={(page) => {
          setDomainPage(page);
          const next = domains[(page - 1) * DOMAIN_PAGE_SIZE];
          if (next) { setSel(next.id); setAliasPage(1); setListPage(1); }
        }}
      />

      <Card>
        <div className="mb-3 flex items-center justify-between">
          <div className="text-sm font-semibold text-ink-100">{t("aliases.title")}</div>
          <Button variant="ghost" size="sm" onClick={run(async () => { if (sel !== null) await loadDetail(sel); })}><RefreshCw className="size-3.5" /> {t("common.refresh")}</Button>
        </div>
        <Table head={[t("aliases.alias"), t("aliases.target"), t("aliases.active"), ""]}>
          {aliases.map((a) => (
            <Tr key={a.id}>
              <Td>{a.local_part === "*" ? t("aliases.wildcard") : a.local_part}</Td>
              <Td>{a.target_address}</Td>
              <Td>
                <button
                  onClick={run(async () => { await api.patch(`/admin/aliases/${a.id}`, { is_active: !a.is_active }); if (sel !== null) await loadDetail(sel); })}
                  className={cn(
                    "rounded-full px-2.5 py-0.5 text-[10px] font-medium cursor-pointer transition-colors",
                    a.is_active ? "bg-accent-500/15 text-ink-200" : "bg-ink-800 text-ink-500"
                  )}
                >
                  {a.is_active ? t("users.active") : t("users.disabled")}
                </button>
              </Td>
              <Td className="text-right">
                <button className="text-danger hover:opacity-70 cursor-pointer" title={t("common.delete")}
                  onClick={() => setConfirm({ title: `${t("common.delete")} ${a.local_part}?`, fn: async () => { await api.del(`/admin/aliases/${a.id}`); if (sel !== null) await loadDetail(sel); } })}>
                  <Trash2 className="size-3.5" />
                </button>
              </Td>
            </Tr>
          ))}
        </Table>
        {aliases.length === 0 && <TableEmpty colSpan={4} title={t("common.empty")} />}
        <Pagination page={aliasPage} total={aliasTotal} pageSize={ALIAS_PAGE_SIZE} onChange={setAliasPage} />
        <div className="mt-3 flex gap-2">
          <Input placeholder={t("aliases.placeholder")} value={newAlias.local} onChange={(e) => setNewAlias({ ...newAlias, local: e.target.value })} className="max-w-32" />
          <Input placeholder={t("aliases.target_placeholder")} value={newAlias.target} onChange={(e) => setNewAlias({ ...newAlias, target: e.target.value })} className="max-w-48" />
          <Button size="sm" disabled={sel === null} onClick={run(async () => { await api.post("/admin/aliases", { domain_id: sel, local_part: newAlias.local, target_address: newAlias.target }); setNewAlias({ local: "", target: "" }); if (sel !== null) await loadDetail(sel); })}>
            <Plus className="size-3.5" /> {t("aliases.add")}
          </Button>
        </div>
      </Card>

      <Card>
        <div className="mb-3 text-sm font-semibold text-ink-100">{t("lists.title")}</div>
        <Table head={[t("lists.address"), t("lists.members"), ""]}>
          {visibleLists.map((l) => (
            <Fragment key={l.id}>
              <Tr>
                <Td>{l.address}</Td>
                <Td>
                  <button
                    className="text-xs text-ink-300 underline-offset-2 hover:underline cursor-pointer"
                    onClick={run(async () => {
                      if (expanded === l.id) { setExpanded(null); return; }
                      setExpanded(l.id);
                      setMemberPages((prev) => ({ ...prev, [l.id]: 1 }));
                      await loadMembers(l.id);
                    })}
                  >
                    {expanded === l.id ? t("lists.collapse") : `${t("lists.view")} (${members[l.id]?.length ?? "…"})`}
                  </button>
                </Td>
                <Td className="text-right">
                  <button className="text-danger hover:opacity-70 cursor-pointer" title={t("common.delete")}
                    onClick={() => setConfirm({ title: `${t("common.delete")} ${l.address}?`, fn: async () => { await api.del(`/admin/lists/${l.id}`); if (sel !== null) await loadDetail(sel); } })}>
                    <Trash2 className="size-3.5" />
                  </button>
                </Td>
              </Tr>
              {expanded === l.id && (
                <Tr className="bg-ink-850">
                  <Td className="px-3 py-2" >
                    <div className="flex flex-wrap gap-1.5">
                      {(members[l.id] ?? []).slice(((memberPages[l.id] ?? 1) - 1) * MEMBER_PAGE_SIZE, (memberPages[l.id] ?? 1) * MEMBER_PAGE_SIZE).map((m) => (
                        <span key={m.id} className="inline-flex items-center gap-1 rounded-full border border-ink-700 px-2 py-0.5 text-[11px] text-ink-200">
                          {m.address}
                          <button className="text-ink-400 hover:text-danger cursor-pointer"
                            onClick={run(async () => { await api.del(`/admin/lists/${l.id}/members/${m.id}`); await loadMembers(l.id); })}>
                            <X className="size-3" />
                          </button>
                        </span>
                      ))}
                      <span className="inline-flex items-center gap-1">
                        <Input placeholder={t("lists.member_placeholder")} value={newMember} onChange={(e) => setNewMember(e.target.value)} className="h-6 w-44 text-[11px]" />
                        <Button size="sm" className="h-6 px-2 text-[11px]" onClick={run(async () => { await api.post(`/admin/lists/${l.id}/members`, { address: newMember }); setNewMember(""); await loadMembers(l.id); })}>
                          <Plus className="size-3" /> {t("common.add")}
                        </Button>
                      </span>
                    </div>
                    <Pagination
                      page={memberPages[l.id] ?? 1}
                      total={(members[l.id] ?? []).length}
                      pageSize={MEMBER_PAGE_SIZE}
                      onChange={(page) => setMemberPages((prev) => ({ ...prev, [l.id]: page }))}
                    />
                  </Td>
                  <Td />
                  <Td />
                </Tr>
              )}
            </Fragment>
          ))}
        </Table>
        {lists.length === 0 && <TableEmpty colSpan={3} title={t("common.empty")} />}
        <Pagination page={listPage} total={lists.length} pageSize={LIST_PAGE_SIZE} onChange={setListPage} />
        <div className="mt-3 flex gap-2">
          <Input placeholder={t("lists.placeholder")} value={newList} onChange={(e) => setNewList(e.target.value)} className="max-w-56" />
          <Button size="sm" disabled={sel === null} onClick={run(async () => { await api.post("/admin/lists", { domain_id: sel, address: newList }); setNewList(""); if (sel !== null) await loadDetail(sel); })}>
            <Plus className="size-3.5" /> {t("lists.add")}
          </Button>
        </div>
      </Card>

      <Card>
        <div className="mb-3 flex flex-wrap items-center justify-between gap-2">
          <div className="text-sm font-semibold text-ink-100">{t("alias_reqs.title")}</div>
          <div className="flex gap-1">
            {["", "pending", "approved", "rejected"].map((s) => (
              <button
                key={s || "all"}
                onClick={() => { setAliasReqStatus(s); setReqPage(1); }}
                className={cn(
                  "rounded-lg border px-2.5 py-1 text-[11px] cursor-pointer transition-colors",
                  aliasReqStatus === s
                    ? "border-accent-500 bg-accent-500 text-on-accent"
                    : "border-ink-700 text-ink-300 hover:bg-ink-850"
                )}
              >
                {s === "" ? t("alias_reqs.all") : s === "pending" ? t("alias_reqs.pending") : s === "approved" ? t("alias_reqs.approved") : t("alias_reqs.rejected")}
              </button>
            ))}
          </div>
        </div>
        <Table head={[t("alias_reqs.alias"), t("alias_reqs.user"), t("alias_reqs.reason"), t("alias_reqs.time"), t("alias_reqs.status"), ""]}>
          {aliasReqs.map((r) => (
            <Tr key={r.id}>
              <Td>{r.local_part}@{r.domain_name}</Td>
              <Td>{r.user_email}</Td>
              <Td className="max-w-32 truncate">{r.reason || "—"}</Td>
              <Td>{r.created_at}</Td>
              <Td>{statusBadge(r.status)}</Td>
              <Td className="text-right">
                {r.status === "pending" ? (
                  <div className="flex flex-col items-end gap-1">
                    <Input
                      placeholder={t("alias_reqs.review_note_placeholder")}
                      value={reqReviewNotes[r.id] ?? ""}
                      onChange={(e) => setReqReviewNotes((prev) => ({ ...prev, [r.id]: e.target.value }))}
                      className="h-6 w-40 text-[11px]"
                    />
                    <div className="flex justify-end gap-1">
                      <Button
                        size="sm"
                        className="h-6 px-2 text-[11px]"
                        onClick={run(async () => {
                          await api.patch(`/admin/alias-requests/${r.id}`, { status: "approved", review_note: reqReviewNotes[r.id] ?? "" });
                          await loadAliasReqs();
                          toast(t("alias_reqs.approved"));
                        })}
                      >
                        <Check className="size-3" /> {t("alias_reqs.approve")}
                      </Button>
                      <Button
                        variant="outline"
                        size="sm"
                        className="h-6 px-2 text-[11px]"
                        onClick={run(async () => {
                          await api.patch(`/admin/alias-requests/${r.id}`, { status: "rejected", review_note: reqReviewNotes[r.id] ?? "" });
                          await loadAliasReqs();
                          toast(t("alias_reqs.rejected"));
                        })}
                      >
                        <X className="size-3" /> {t("alias_reqs.reject")}
                      </Button>
                    </div>
                  </div>
                ) : (
                  <div className="text-[11px] text-ink-400">
                    {r.reviewed_at}
                    {r.review_note && <div className="max-w-32 truncate" title={r.review_note}>{r.review_note}</div>}
                  </div>
                )}
              </Td>
            </Tr>
          ))}
        </Table>
        {aliasReqs.length === 0 && <TableEmpty colSpan={6} title={t("alias_reqs.empty")} />}
        <Pagination page={reqPage} total={reqTotal} pageSize={REQ_PAGE_SIZE} onChange={setReqPage} />
      </Card>

      {confirm && (
        <ConfirmModal
          title={confirm.title}
          message={t("common.confirm_delete")}
          confirmLabel={t("common.confirm")}
          cancelLabel={t("common.cancel")}
          onConfirm={() => { confirm.fn().catch((e) => toast(e instanceof Error ? e.message : "error")); }}
          onClose={() => setConfirm(null)}
        />
      )}
    </div>
  );
}
