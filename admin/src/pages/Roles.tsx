import { useEffect, useState } from "react";
import { Plus, Trash2, RefreshCw, Pencil, X } from "lucide-react";
import { api } from "@/api/client";
import { Button, Card, Input, ConfirmModal, Badge, FieldRow, PageHeader, Pagination, Table, TableEmpty, Tr, Td, toast, cn } from "@/components/ui";
import { useAuthStore } from "@/store/auth";
import { useI18n } from "@/i18n";

interface Role {
  id: number;
  code: string;
  name: string;
  description: string;
  is_builtin: boolean;
  permissions: string[];
  created_at: string;
}
interface PermModule {
  module: string;
  codes: string[];
}
const PAGE_SIZE = 20;

// 权限标签:模块名 · 操作名(如「用户管理 · 管理」)
function permLabel(code: string, t: (k: string) => string) {
  const [mod, act] = code.split(".");
  return `${t(`perm.${mod}`)} · ${t(`perm.${act}`)}`;
}

// 内置角色名称走 i18n(与数据库播种名一致),自定义角色用库内名称
function roleName(role: Role, t: (k: string) => string) {
  if (role.is_builtin) {
    const local = t(`roles.builtin_name.${role.code}`);
    return local.startsWith("roles.builtin_name") ? role.name : local;
  }
  return role.name;
}

// 内置角色描述走 i18n,自定义角色用库内描述
function roleDesc(role: Role, t: (k: string) => string) {
  if (role.is_builtin) {
    const local = t(`roles.builtin_desc.${role.code}`);
    return local.startsWith("roles.builtin_desc") ? role.description : local;
  }
  return role.description;
}

// 角色与权限:角色列表 + 新建/编辑(权限点按模块分组勾选);内置角色可改权限不可删
export default function Roles() {
  const { t } = useI18n();
  const user = useAuthStore((s) => s.user);
  const permissions = useAuthStore((s) => s.permissions);
  const canWrite = user?.is_admin || permissions.includes("roles.write");

  const [roles, setRoles] = useState<Role[]>([]);
  const [page, setPage] = useState(1);
  const [modules, setModules] = useState<PermModule[]>([]);
  const [confirm, setConfirm] = useState<{ title: string; message?: string; fn: () => Promise<void> } | null>(null);
  const [editing, setEditing] = useState<Role | null | "new">(null);
  const [form, setForm] = useState({ code: "", name: "", description: "" });
  const [checked, setChecked] = useState<Set<string>>(new Set());
  const visibleRoles = roles.slice((page - 1) * PAGE_SIZE, page * PAGE_SIZE);
  useEffect(() => setPage((p) => Math.min(p, Math.max(1, Math.ceil(roles.length / PAGE_SIZE)))), [roles.length]);

  async function loadRoles() {
    const rs = await api.get<Role[]>("/admin/roles");
    setRoles(rs ?? []);
  }
  // 初次加载:角色 + 权限模块一并拉取(与 loadRoles 共用一套加载逻辑,避免重复实现)
  useEffect(() => {
    (async () => {
      try {
        await loadRoles();
        const ps = await api.get<{ modules: PermModule[] }>("/admin/permissions");
        setModules(ps.modules ?? []);
      } catch (e) {
        toast(e instanceof Error ? e.message : "error");
      }
    })();
  }, []);

  const openCreate = () => {
    setEditing("new");
    setForm({ code: "", name: "", description: "" });
    setChecked(new Set());
  };
  const openEdit = (r: Role) => {
    setEditing(r);
    setForm({ code: r.code, name: r.name, description: r.description });
    setChecked(new Set(r.permissions));
  };
  const toggle = (code: string) => {
    setChecked((prev) => {
      const next = new Set(prev);
      if (next.has(code)) next.delete(code);
      else next.add(code);
      return next;
    });
  };

  async function save() {
    // 新建角色 code 格式校验(与后端一致:小写字母开头,字母/数字/下划线,2-32 位)
    if (editing === "new" && !/^[a-z][a-z0-9_]{1,31}$/.test(form.code.trim())) {
      toast(t("roles.code_invalid"));
      return;
    }
    if (editing === "new") {
      await api.post("/admin/roles", {
        code: form.code.trim(),
        name: form.name.trim(),
        description: form.description.trim(),
        permissions: [...checked],
      });
      toast(t("roles.add") + " ✓");
    } else if (editing) {
      await api.patch(`/admin/roles/${editing.id}`, {
        name: form.name.trim(),
        description: form.description.trim(),
        permissions: [...checked],
      });
      toast(t("roles.edit") + " ✓");
    }
    setEditing(null);
    await loadRoles();
  }

  return (
    <div className="space-y-6">
      <PageHeader
        title={t("roles.title")}
        desc={t("roles.builtin_tip")}
        actions={
          <>
            <Button variant="ghost" size="sm" onClick={() => loadRoles().catch((e) => toast(e instanceof Error ? e.message : "error"))}>
              <RefreshCw className="size-3.5" /> {t("common.refresh")}
            </Button>
            {canWrite && (
              <Button size="sm" onClick={openCreate}>
                <Plus className="size-3.5" /> {t("roles.add")}
              </Button>
            )}
          </>
        }
      />
      <Card>
        <Table head={[t("roles.name"), t("roles.code"), t("roles.perms"), ""]}>
          {visibleRoles.map((r) => (
            <Tr key={r.id}>
              <Td>
                <span className="inline-flex items-center gap-1.5">
                  {roleName(r, t)}
                  {r.is_builtin && <Badge className="bg-ink-700 text-ink-200">{t("roles.builtin")}</Badge>}
                </span>
                {r.description && <div className="text-[10px] text-ink-500">{roleDesc(r, t)}</div>}
              </Td>
              <Td className="text-ink-400">{r.code}</Td>
              <Td>
                {r.permissions.length === 0 ? (
                  <span className="text-ink-500">{t("roles.perm_none")}</span>
                ) : (
                  <span className="flex flex-wrap gap-1">
                    {r.permissions.slice(0, 3).map((p) => (
                      <span key={p} className="rounded bg-ink-850 px-1.5 py-0.5 text-[10px] text-ink-300">
                        {permLabel(p, t)}
                      </span>
                    ))}
                    {r.permissions.length > 3 && (
                      <span className="px-1 py-0.5 text-[10px] text-ink-500">+{r.permissions.length - 3}</span>
                    )}
                  </span>
                )}
              </Td>
              <Td className="text-right">
                {canWrite && (
                  <>
                    <button className="mr-3 text-xs text-ink-400 hover:text-ink-100 cursor-pointer" onClick={() => openEdit(r)}>
                      <Pencil className="inline size-3.5" /> {t("roles.edit")}
                    </button>
                    {!r.is_builtin && (
                      <button
                        className="text-danger hover:opacity-70 cursor-pointer"
                        title={t("roles.delete")}
                        onClick={() =>
                          setConfirm({
                            title: `${t("roles.delete")} ${roleName(r, t)}?`,
                            message: t("roles.delete_confirm"),
                            fn: async () => {
                              await api.del(`/admin/roles/${r.id}`);
                              await loadRoles();
                            },
                          })
                        }
                      >
                        <Trash2 className="size-3.5" />
                      </button>
                    )}
                  </>
                )}
              </Td>
            </Tr>
          ))}
        </Table>
        {roles.length === 0 && <TableEmpty colSpan={4} title={t("roles.perm_none")} />}
        <Pagination page={page} total={roles.length} pageSize={PAGE_SIZE} onChange={setPage} />
      </Card>

      {editing && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/50 p-6" onClick={() => setEditing(null)}>
          <div className="w-full max-w-lg space-y-4" onClick={(e) => e.stopPropagation()}>
            <Card>
              <div className="flex items-center justify-between">
                <div className="text-sm font-semibold text-ink-100">
                  {editing === "new" ? t("roles.add") : `${t("roles.edit")} · ${roleName(editing, t)}`}
                </div>
                <button onClick={() => setEditing(null)} className="rounded-lg p-1.5 text-ink-400 hover:bg-ink-850 hover:text-ink-100 cursor-pointer">
                  <X className="size-4" />
                </button>
              </div>
              <div className="mt-3 grid gap-3">
                <FieldRow label={t("roles.code")}>
                  <Input
                    placeholder={t("roles.code_ph")}
                    value={form.code}
                    disabled={editing !== "new"}
                    onChange={(e) => setForm({ ...form, code: e.target.value })}
                  />
                </FieldRow>
                <FieldRow label={t("roles.name")}>
                  <Input placeholder={t("roles.name_ph")} value={form.name} onChange={(e) => setForm({ ...form, name: e.target.value })} />
                </FieldRow>
                <FieldRow label={t("roles.desc")}>
                  <Input placeholder={t("roles.desc_ph")} value={form.description} onChange={(e) => setForm({ ...form, description: e.target.value })} />
                </FieldRow>
                <FieldRow label={t("roles.perms")}>
                  <div className="max-h-64 space-y-2 overflow-y-auto rounded-lg border border-ink-700 bg-ink-950 p-3">
                    {modules.map((m) => (
                      <div key={m.module}>
                        <div className="text-[11px] font-medium text-ink-300">{t(`perm.${m.module}`)}</div>
                        <div className="mt-1 flex flex-wrap gap-2">
                          {m.codes.map((c) => (
                            <label
                              key={c}
                              className={cn(
                                "inline-flex cursor-pointer items-center gap-1.5 rounded-lg border px-2 py-1 text-xs transition-colors",
                                checked.has(c) ? "border-accent-500 bg-accent-500/10 text-ink-100" : "border-ink-700 text-ink-400 hover:bg-ink-850"
                              )}
                            >
                              <input type="checkbox" className="accent-accent-500" checked={checked.has(c)} onChange={() => toggle(c)} />
                              {permLabel(c, t)}
                            </label>
                          ))}
                        </div>
                      </div>
                    ))}
                  </div>
                </FieldRow>
              </div>
              <div className="mt-4 flex justify-end gap-2">
                <Button variant="outline" size="sm" onClick={() => setEditing(null)}>{t("common.cancel")}</Button>
                <Button size="sm" onClick={() => save().catch((e) => toast(e instanceof Error ? e.message : "error"))}>
                  {t("common.confirm")}
                </Button>
              </div>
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
