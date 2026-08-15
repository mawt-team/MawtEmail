import { useEffect, useRef, useState } from "react";
import { Camera, Download, Trash2, MonitorSmartphone, Monitor, Smartphone, Tablet, Globe, LogOut, Info, History, ShieldCheck, AlertTriangle } from "lucide-react";
import { Avatar, Button, Card, Input, Modal, Pagination, PasswordInput, toast } from "@/components/ui";
import { useAuthStore } from "@/store/auth";
import { useI18n } from "@/i18n";
import { api, type Me } from "@/api/client";
import { apiBase } from "@/lib/server";
import type { SetSave } from "./MailReadSection";
import TrustedEmailSettings from "../TrustedEmailSettings";

// 头像缩图边长与上限(服务端另限 256KB)
const AVATAR_SIZE = 128;
const AVATAR_MAX_BYTES = 8 * 1024 * 1024;
const ACTIVITY_PAGE_SIZE = 10;

// 容量格式化
function fmtBytes(n: number): string {
  if (n < 1024) return `${n} B`;
  if (n < 1024 * 1024) return `${(n / 1024).toFixed(1)} KB`;
  if (n < 1024 * 1024 * 1024) return `${(n / 1024 / 1024).toFixed(1)} MB`;
  return `${(n / 1024 / 1024 / 1024).toFixed(2)} GB`;
}

// 选中的图片缩为 128x128 居中裁剪的 JPEG data URL
function shrinkToDataURL(file: File): Promise<string> {
  return new Promise((resolve, reject) => {
    const url = URL.createObjectURL(file);
    const img = new Image();
    img.onload = () => {
      const canvas = document.createElement("canvas");
      canvas.width = AVATAR_SIZE;
      canvas.height = AVATAR_SIZE;
      const ctx = canvas.getContext("2d");
      if (!ctx) {
        URL.revokeObjectURL(url);
        reject(new Error("canvas"));
        return;
      }
      const side = Math.min(img.width, img.height);
      const sx = (img.width - side) / 2;
      const sy = (img.height - side) / 2;
      ctx.drawImage(img, sx, sy, side, side, 0, 0, AVATAR_SIZE, AVATAR_SIZE);
      URL.revokeObjectURL(url);
      resolve(canvas.toDataURL("image/jpeg", 0.85));
    };
    img.onerror = () => {
      URL.revokeObjectURL(url);
      reject(new Error("load"));
    };
    img.src = url;
  });
}

// ---- 个人中心:头像/显示名/账户信息/容量/登录设备(头像即时保存,显示名走底部操作栏) ----
export default function ProfilePage({ setSave }: { setSave: SetSave }) {
  const { t, lang } = useI18n();
  const locale = lang === "zh" ? "zh-CN" : "en-US";
  const user = useAuthStore((s) => s.user);
  const setUser = useAuthStore((s) => s.setUser);
  const clearAuth = useAuthStore((s) => s.clear);
  const [name, setName] = useState(user?.display_name || "");
  const [avatar, setAvatar] = useState("");
  const [quota, setQuota] = useState<{ used_bytes: number; quota_bytes: number } | null>(null);
  const fileRef = useRef<HTMLInputElement>(null);
  // 已登录设备(会话管理/远程登出)
  const [sessions, setSessions] = useState<{
    id: number; ip: string; user_agent: string; device_name: string;
    client_type: string; client_name: string; os_name: string; location: string;
    created_at: string; last_seen_at: string; is_current?: boolean;
  }[]>([]);
  const [sessionPage, setSessionPage] = useState(1);
  const [audit, setAudit] = useState<{
    id: number; ip: string; user_agent: string; location?: string;
    success: boolean; failure_reason: string; created_at: string;
  }[]>([]);
  const [auditPage, setAuditPage] = useState(1);
  const [auditTotal, setAuditTotal] = useState(0);
  const [deleteOpen, setDeleteOpen] = useState(false);
  const [deletePassword, setDeletePassword] = useState("");
  const [deleteTOTP, setDeleteTOTP] = useState("");
  const [deleteConfirmEmail, setDeleteConfirmEmail] = useState("");
  const [deleting, setDeleting] = useState(false);

  // 同步显示名(auth store 刷新后)
  useEffect(() => {
    setName(user?.display_name || "");
  }, [user?.display_name]);

  // 读取头像、容量与已登录设备
  useEffect(() => {
    api
      .get<{ avatar?: string }>("/prefs")
      .then((p) => setAvatar(p?.avatar || ""))
      .catch(() => {});
    api
      .get<{ used_bytes: number; quota_bytes: number }>("/quota")
      .then(setQuota)
      .catch(() => {});
    // 已登录设备列表
    api.get<{ items: typeof sessions }>("/sessions").then((r) => setSessions(r.items ?? [])).catch(() => {});
  }, []);

  useEffect(() => {
    api.get<{ items: typeof audit; total: number }>(`/audit?page=${auditPage}&size=${ACTIVITY_PAGE_SIZE}`)
      .then((r) => {
        setAudit(r.items ?? []);
        setAuditTotal(r.total ?? 0);
      })
      .catch(() => {
        setAudit([]);
        setAuditTotal(0);
      });
  }, [auditPage]);

  // 撤销远程设备会话
  async function revokeSession(id: number) {
    try {
      await api.del(`/sessions/${id}`);
      setSessions((prev) => {
        const next = prev.filter((s) => s.id !== id);
        setSessionPage((page) => Math.min(page, Math.max(1, Math.ceil(next.length / ACTIVITY_PAGE_SIZE))));
        return next;
      });
      toast(t("security.session_revoked"));
    } catch (e) {
      toast(e instanceof Error ? e.message : t("settings.save_failed"));
    }
  }

  // 头像写入偏好(全量合并,避免覆盖其他偏好)
  async function saveAvatar(dataUrl: string) {
    try {
      const current = await api.get<Record<string, unknown>>("/prefs");
      await api.put("/prefs", { ...current, avatar: dataUrl });
      setAvatar(dataUrl);
    } catch {
      toast(t("settings.save_failed"));
    }
  }

  async function onPickFile(e: React.ChangeEvent<HTMLInputElement>) {
    const file = e.target.files?.[0];
    e.target.value = ""; // 允许重选同一文件
    if (!file) return;
    if (file.size > AVATAR_MAX_BYTES || !file.type.startsWith("image/")) {
      toast(t("profile.avatar_invalid"));
      return;
    }
    try {
      const dataUrl = await shrinkToDataURL(file);
      await saveAvatar(dataUrl);
    } catch {
      toast(t("profile.avatar_invalid"));
    }
  }

  // 显示名保存注册到底部操作栏(未修改时不启用)
  const dirty = name.trim() !== (user?.display_name || "");
  useEffect(() => {
    if (!dirty) {
      setSave(null);
      return;
    }
    setSave(async () => {
      const me = await api.put<Me>("/me", { display_name: name.trim() });
      if (user) setUser({ ...user, display_name: me.display_name });
    });
    return () => setSave(null);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [dirty, name]);

  // 导出全部邮件为 mbox(浏览器下载,带 JWT)
  function exportMbox() {
    const token = useAuthStore.getState().token;
    fetch(`${apiBase()}/mails/export.mbox`, { headers: token ? { Authorization: `Bearer ${token}` } : {} })
      .then((res) => {
        if (!res.ok) throw new Error(String(res.status));
        return res.blob();
      })
      .then((blob) => {
        const url = URL.createObjectURL(blob);
        const link = document.createElement("a");
        link.href = url;
        link.download = `${user?.email?.split("@")[0] || "mail"}.mbox`;
        link.click();
        URL.revokeObjectURL(url);
      })
      .catch(() => {
        toast(t("profile.export_failed"));
      });
  }

  async function deleteAccount() {
    if (!user || deleting) return;
    setDeleting(true);
    try {
      await api.delWithBody<void>("/me", {
        password: deletePassword,
        totp_code: deleteTOTP,
        confirm_email: deleteConfirmEmail,
      });
      clearAuth();
      window.location.assign("/");
    } catch (e) {
      toast(e instanceof Error ? e.message : t("profile.delete_failed"));
      setDeleting(false);
    }
  }

  const pct = quota && quota.quota_bytes > 0 ? quota.used_bytes / quota.quota_bytes : 0;
  const visibleSessions = sessions.slice((sessionPage - 1) * ACTIVITY_PAGE_SIZE, sessionPage * ACTIVITY_PAGE_SIZE);

  return (
    <>
      <Card>
        <div className="text-sm font-semibold text-ink-100">{t("profile.avatar")}</div>
        <div className="mt-4 flex items-center gap-5">
          <Avatar name={user?.display_name || user?.email || "U"} size={72} src={avatar || undefined} />
          <div className="flex flex-col gap-2">
            <div className="flex gap-2">
              <Button variant="outline" size="sm" onClick={() => fileRef.current?.click()}>
                <Camera className="size-3.5" /> {t("profile.change_avatar")}
              </Button>
              {avatar && (
                <Button variant="outline" size="sm" onClick={() => void saveAvatar("")}>
                  <Trash2 className="size-3.5" /> {t("profile.remove_avatar")}
                </Button>
              )}
            </div>
            <div className="text-[11px] text-ink-400">{t("profile.avatar_hint")}</div>
          </div>
          <input ref={fileRef} type="file" accept="image/*" className="hidden" onChange={(e) => void onPickFile(e)} />
        </div>
      </Card>
      <Card>
        <TrustedEmailSettings />
      </Card>
      <Card>
        <div className="text-sm font-semibold text-ink-100">{t("profile.display_name")}</div>
        <div className="mt-3 max-w-sm">
          <Input value={name} onChange={(e) => setName(e.target.value)} placeholder={user?.email?.split("@")[0]} maxLength={64} />
          <div className="mt-2 text-[11px] text-ink-400">{t("profile.display_name_hint")}</div>
        </div>
      </Card>
      <Card>
        <div className="text-sm font-semibold text-ink-100">{t("profile.info")}</div>
        <div className="mt-3 space-y-2 text-[13px] text-ink-300">
          <div>{t("account.email")}: <span className="text-ink-100">{user?.email}</span></div>
        </div>
        {quota && quota.quota_bytes > 0 && (
          <div className="mt-4 border-t border-ink-700 pt-3">
            <div className="mb-1 flex items-center justify-between text-[11px] text-ink-400">
              <span>{t("profile.storage")}</span>
              <span>{fmtBytes(quota.used_bytes)} / {fmtBytes(quota.quota_bytes)}</span>
            </div>
            <div className="h-1.5 overflow-hidden rounded-full bg-ink-800">
              <div
                className={pct >= 0.8 ? "h-full rounded-full bg-danger" : "h-full rounded-full bg-accent-500"}
                style={{ width: `${Math.min(100, pct * 100)}%` }}
              />
            </div>
          </div>
        )}
      </Card>
      <Card>
        <div className="text-sm font-semibold text-ink-100">{t("profile.export")}</div>
        <div className="mb-2 mt-1 text-xs text-ink-400">{t("profile.export_hint")}</div>
        <Button size="sm" variant="outline" onClick={exportMbox}>
          <Download className="size-3.5" /> {t("profile.export_mbox")}
        </Button>
      </Card>

      <Card>
        <div className="flex items-center gap-1.5 text-sm font-semibold text-danger">
          <AlertTriangle className="size-4" /> {t("profile.delete_account")}
        </div>
        <p className="mb-3 mt-1 text-xs leading-relaxed text-ink-400">{t("profile.delete_account_hint")}</p>
        <Button size="sm" variant="danger" onClick={() => setDeleteOpen(true)}>
          <Trash2 className="size-3.5" /> {t("profile.delete_account_action")}
        </Button>
      </Card>

      {deleteOpen && (
        <Modal
          open={deleteOpen}
          title={t("profile.delete_confirm_title")}
          onClose={() => {
            if (!deleting) setDeleteOpen(false);
          }}
          footer={(
            <div className="flex justify-end gap-2">
              <Button variant="outline" size="sm" disabled={deleting} onClick={() => setDeleteOpen(false)}>{t("common.cancel")}</Button>
              <Button
                variant="danger"
                size="sm"
                disabled={deleting || !deletePassword || deleteConfirmEmail.trim().toLowerCase() !== user?.email.toLowerCase()}
                onClick={() => void deleteAccount()}
              >
                {t("profile.delete_confirm_action")}
              </Button>
            </div>
          )}
        >
          <p className="mb-4 text-xs leading-relaxed text-ink-300">{t("profile.delete_confirm_message")}</p>
          <div className="space-y-3">
            <label className="block text-xs text-ink-300">
              <span className="mb-1 block">{t("profile.current_password")}</span>
              <PasswordInput value={deletePassword} autoComplete="current-password" onChange={(e) => setDeletePassword(e.target.value)} />
            </label>
            <label className="block text-xs text-ink-300">
              <span className="mb-1 block">{t("profile.totp_optional")}</span>
              <Input value={deleteTOTP} inputMode="numeric" autoComplete="one-time-code" maxLength={8} onChange={(e) => setDeleteTOTP(e.target.value)} />
            </label>
            <label className="block text-xs text-ink-300">
              <span className="mb-1 block">{t("profile.confirm_email").replace("{email}", user?.email || "")}</span>
              <Input value={deleteConfirmEmail} autoComplete="off" onChange={(e) => setDeleteConfirmEmail(e.target.value)} />
            </label>
          </div>
        </Modal>
      )}

      {/* 已登录设备(会话管理) */}
      <Card>
        <div className="flex items-center gap-1.5 text-sm font-semibold text-ink-100">
          <MonitorSmartphone className="size-4" /> {t("profile.sessions")}
        </div>
        <div className="mt-2 flex items-start gap-2 rounded-lg border border-accent-500/20 bg-accent-500/5 px-3 py-2">
          <Info className="mt-0.5 size-3.5 shrink-0 text-accent-400" />
          <p className="text-[11px] leading-relaxed text-ink-400">{t("profile.sessions_tip")}</p>
        </div>
        {sessions.length === 0 ? (
          <p className="mt-3 text-xs text-ink-500">{t("security.no_sessions")}</p>
        ) : (
          <div className="mt-3 space-y-1.5">
            {visibleSessions.map((s) => {
              const DeviceIcon = s.client_type === "mobile" ? Smartphone
                : s.client_type === "tablet" ? Tablet
                : s.client_type === "desktop" ? Monitor
                : Globe;
              return (
                <div key={s.id} className="flex items-start gap-2 rounded-lg border border-ink-700 bg-ink-850 px-2.5 py-2 text-xs">
                  <DeviceIcon className="mt-0.5 size-3.5 shrink-0 text-ink-300" />
                  <div className="min-w-0 flex-1">
                    <div className="truncate text-ink-200">
                      {s.device_name || s.client_name || s.user_agent?.slice(0, 60) || s.ip || "-"}
                      {s.is_current && <span className="ml-1.5 text-accent-400">{t("security.session_current")}</span>}
                    </div>
                    <div className="text-[10px] text-ink-500">
                      {s.location || t("session.location_unknown")} · {s.ip || "-"} · {new Date(s.created_at).toLocaleString(locale, { hour12: false })}
                    </div>
                  </div>
                  {!s.is_current && (
                    <button
                      onClick={() => void revokeSession(s.id)}
                      title={t("security.session_revoke")}
                      className="shrink-0 rounded p-1 text-ink-400 hover:text-danger cursor-pointer"
                    >
                      <LogOut className="size-3.5" />
                    </button>
                  )}
                </div>
              );
            })}
          </div>
        )}
        <Pagination page={sessionPage} total={sessions.length} pageSize={ACTIVITY_PAGE_SIZE} onChange={setSessionPage} />
      </Card>

      <Card>
        <div className="flex items-center gap-1.5 text-sm font-semibold text-ink-100">
          <History className="size-4" /> {t("security.audit")}
        </div>
        {audit.length === 0 ? (
          <p className="mt-2 text-xs text-ink-500">{t("security.no_records")}</p>
        ) : (
          <div className="mt-3 space-y-1.5">
            {audit.map((a) => (
              <div key={a.id} className="flex items-start gap-2 rounded-lg border border-ink-700 bg-ink-850 px-2.5 py-2 text-xs">
                {a.success
                  ? <ShieldCheck className="mt-0.5 size-3.5 shrink-0 text-ink-300" />
                  : <AlertTriangle className="mt-0.5 size-3.5 shrink-0 text-danger" />}
                <div className="min-w-0 flex-1">
                  <div className="text-ink-200">
                    {a.location ? `${a.location} · ` : ""}{a.ip || "-"}{" "}
                    <span className={a.success ? "text-ink-300" : "text-danger"}>{a.success ? t("security.ok") : t("security.fail")}</span>
                    {!a.success && a.failure_reason && <span className="text-ink-500"> · {a.failure_reason}</span>}
                  </div>
                  <div className="text-[10px] text-ink-500">
                    {new Date(a.created_at).toLocaleString(locale, { hour12: false })}
                    {a.user_agent ? ` · ${a.user_agent.slice(0, 60)}` : ""}
                  </div>
                </div>
              </div>
            ))}
          </div>
        )}
        {audit.some((a) => !a.success) && <p className="mt-2 text-[11px] text-danger">{t("security.warn")}</p>}
        <Pagination page={auditPage} total={auditTotal} pageSize={ACTIVITY_PAGE_SIZE} onChange={setAuditPage} />
      </Card>
    </>
  );
}
