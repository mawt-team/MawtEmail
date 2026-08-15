import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import {
  BookUser, Plus, Trash2, Search, Upload, Download, Users, Check, Star, Pencil,
  UserRound, Mail as MailIcon, RefreshCw, X, ChevronRight, ChevronDown, FolderOpen,
  Phone, Building, MessageSquare, UserPlus, UserCheck, UserX,
  AtSign, BellOff, BellRing, Megaphone, Pin, PinOff, PanelRightClose, PanelRightOpen,
  MessageCircle, Eraser,
  Send, Paperclip, FileText, Image, Link, CalendarDays,
  Settings2, Crown,
} from "lucide-react";
import { api, type MailList, type MailListMember, type MailListJoinRequest, type MailListSettings, type MailListMessage, type MailListMessagesResponse } from "@/api/client";
import { apiBase } from "@/lib/server";
import { Button, Input, Textarea, SlidePanel, ConfirmModal, EmptyState, toast, Avatar, cn, Switch, AVATAR_COLORS } from "@/components/ui";
import { useAuthStore } from "@/store/auth";
import { useI18n } from "@/i18n";

interface Contact {
  id: number;
  email: string;
  name: string;
  phone: string;
  company: string;
  note: string;
  birthday: string | null;
  starred?: boolean;
  updated_at?: string;
}

interface ContactGroup { id: number; name: string }

// 往来邮件条目
interface CorrMail {
  id: number;
  subject: string;
  from_addr: string;
  from_name: string;
  snippet: string;
  date: string;
  folder: string;
  unread?: boolean;
}

type ViewKey = string;

function groupKey(c: Contact): string {
  const s = (c.name || c.email || "?").trim();
  const first = Array.from(s)[0] ?? "?";
  const code = first.charCodeAt(0);
  if (code >= 0x4e00 && code <= 0x9fff) return first;
  return first.toUpperCase();
}

// Contacts — 对标网易邮箱大师通讯录: 左分组树(邮件群) + 中列表 + 右详情面板
// 邮件群详情对标微信群聊:可折叠面板/成员网格/群公告/备注/本群昵称/免打扰/置顶/清空与删除群聊
export default function Contacts({ onCompose, onOpenMail }: {
  onCompose?: (email: string) => void;
  onCorrespondence?: (email: string) => void; // 查找聊天记录:跳转邮件模块往来视图
  onOpenMail?: (mailId: number) => void; // 打开指定邮件(往来邮件弹窗条目点击)
}) {
  const { t } = useI18n();
  const [items, setItems] = useState<Contact[]>([]);
  const [q, setQ] = useState("");
  const [view, setView] = useState<ViewKey>("all");
  const [panelOpen, setPanelOpen] = useState(false);
  const [editing, setEditing] = useState<Contact | null>(null);
  const [email, setEmail] = useState("");
  const [name, setName] = useState("");
  const [phone, setPhone] = useState("");
  const [company, setCompany] = useState("");
  const [note, setNote] = useState("");
  const [birthday, setBirthday] = useState("");
  const [confirm, setConfirm] = useState<Contact | null>(null);
  const [confirmBatch, setConfirmBatch] = useState(false);
  const fileRef = useRef<HTMLInputElement>(null);
  // 分组
  const [groups, setGroups] = useState<ContactGroup[]>([]);
  const [membersByGroup, setMembersByGroup] = useState<Map<number, Set<number>>>(new Map());
  // 批量选择
  const [selected, setSelected] = useState<Set<number>>(new Set());
  // 编辑面板分组勾选
  const [editGroups, setEditGroups] = useState<Set<number>>(new Set());
  // 字母索引
  const letterRefs = useRef<Record<string, HTMLDivElement | null>>({});
  // ---- 对标邮箱大师新增 ----
  const [selId, setSelId] = useState<number | null>(null);       // 当前选中联系人
  const [plusMenu, setPlusMenu] = useState(false);               // "+" 下拉菜单
  const [newGroupOpen, setNewGroupOpen] = useState(false);       // 新建分组弹窗
  const [newGroupName, setNewGroupName] = useState("");          // 新建分组名称
  const [filterMenu, setFilterMenu] = useState(false);           // 中部筛选下拉
  const [groupsExpanded, setGroupsExpanded] = useState(false);   // 左侧邮件群展开
  // ---- 往来邮件 ----
  const [corrOpen, setCorrOpen] = useState(false);               // 往来邮件弹窗
  const [corrTab, setCorrTab] = useState<"all" | "received" | "sent">("all");
  const [corrMails, setCorrMails] = useState<CorrMail[]>([]);
  const [corrLoading, setCorrLoading] = useState(false);
  // ---- 邮件群(创建/加入/审批,对标邮箱大师) ----
  const [mailLists, setMailLists] = useState<MailList[]>([]);    // 我的邮件群(创建的+加入的)
  const [selListId, setSelListId] = useState<number | null>(null); // 当前选中邮件群
  const [listMembers, setListMembers] = useState<MailListMember[]>([]);  // 群成员
  const [membersByList, setMembersByList] = useState<Map<number, MailListMember[]>>(new Map()); // 侧栏群头像九宫格用
  const [memberDetail, setMemberDetail] = useState<MailListMember | null>(null); // 成员详情弹窗
    const [addMemberSugs, setAddMemberSugs] = useState<{ email: string; name: string }[]>([]); // 添加成员 @ 建议
    const [addMemberActive, setAddMemberActive] = useState(0);       // 添加成员 @ 下拉当前高亮索引
  const [listRequests, setListRequests] = useState<MailListJoinRequest[]>([]); // 加入申请
  const [joinRequestsOpen, setJoinRequestsOpen] = useState(false); // 进群申请列表弹窗
  const [manageOpen, setManageOpen] = useState(false);             // 群管理面板
  const [transferMemberId, setTransferMemberId] = useState<number | null>(null); // 群主转让目标
  const [adminSet, setAdminSet] = useState<Set<number>>(new Set()); // 群管理员多选(编辑态)
  const [listBusy, setListBusy] = useState(false);
  const [createListOpen, setCreateListOpen] = useState(false);   // 创建邮件群弹窗
  const [newListAddr, setNewListAddr] = useState("");            // 创建:群地址(仅前缀即可,空自动生成)
  const [newListName, setNewListName] = useState("");            // 创建:群名称
  const [newListGroup, setNewListGroup] = useState("");          // 创建:归属分组(空=不选)
  const [joinListOpen, setJoinListOpen] = useState(false);       // 加入邮件群弹窗
  const [joinAddr, setJoinAddr] = useState("");                  // 加入:群地址
  const [joinEmail, setJoinEmail] = useState("");                // 加入:我的邮箱
  const [joinName, setJoinName] = useState("");                  // 加入:我的姓名
  const [joinReason, setJoinReason] = useState("");              // 加入:理由
  const [listConfirm, setListConfirm] = useState<{ title: string; message: string; fn: () => Promise<void> } | null>(null);
  // ---- 群详情「微信群化」(对标微信群聊设置) ----
  const [panelCollapsed, setPanelCollapsed] = useState(true);    // 右侧群详情栏折叠/展开
  const [metaEdit, setMetaEdit] = useState<{ name: string; announcement: string } | null>(null); // 群主编辑群名+公告
  const [noteEdit, setNoteEdit] = useState<{ note: string; nickname: string } | null>(null);      // 备注+本群昵称
  const [addMemberOpen, setAddMemberOpen] = useState(false);      // 添加成员弹窗
  const [addMemberAddr, setAddMemberAddr] = useState("");
  // ---- 群聊时间线 ----
  const [chatMails, setChatMails] = useState<MailListMessage[]>([]);
  const [chatText, setChatText] = useState("");
  const [chatSearchOpen, setChatSearchOpen] = useState(false);
  const [chatSearch, setChatSearch] = useState("");
  const [chatSearchTab, setChatSearchTab] = useState<"all" | "files" | "media" | "links" | "dates" | "members">("all");
  const [chatSearchResults, setChatSearchResults] = useState<MailListMessage[]>([]);
  const [chatSearchBusy, setChatSearchBusy] = useState(false);
  const [chatFiles, setChatFiles] = useState<File[]>([]);
  const [chatMentions, setChatMentions] = useState<string[]>([]);
  const [mentionIndex, setMentionIndex] = useState(0);
  const [chatSending, setChatSending] = useState(false);
  const chatEndRef = useRef<HTMLDivElement>(null);
  const chatFileRef = useRef<HTMLInputElement>(null);
  const nearBottomRef = useRef(true); // 聊天区是否贴近底部(新消息轮询到达时是否自动滚动)

  const userEmail = useAuthStore.getState().user?.email || "";
  const meId = useAuthStore.getState().user?.id ?? 0;
  const userDisplayName = useAuthStore.getState().user?.display_name || "";

  // 加载与某联系人的往来邮件
  const loadCorrespondence = useCallback(async (contactEmail: string) => {
    setCorrLoading(true);
    setCorrOpen(true);
    setCorrTab("all");
    try {
      // 并行查询: 发件人=联系人 + 收件人=联系人
      const [fromRes, toRes] = await Promise.all([
        api.get<{ items: CorrMail[] }>(`/search?q=${encodeURIComponent(contactEmail)}&from=${encodeURIComponent(contactEmail)}&size=50`).catch(() => ({ items: [] })),
        api.get<{ items: CorrMail[] }>(`/search?q=${encodeURIComponent(contactEmail)}&to=${encodeURIComponent(contactEmail)}&size=50`).catch(() => ({ items: [] })),
      ]);
      // 搜索结果已带真实 folder 字段(不覆盖),页签统计与点击打开才准确
      const all: CorrMail[] = [];
      const seen = new Set<number>();
      for (const m of [...(fromRes?.items ?? []), ...(toRes?.items ?? [])]) {
        if (!seen.has(m.id)) { seen.add(m.id); all.push(m); }
      }
      all.sort((a, b) => (b.date || "").localeCompare(a.date || ""));
      setCorrMails(all);
    } catch { setCorrMails([]); }
    setCorrLoading(false);
  }, []);

  // 创建联系人分组（不是邮件群）
  async function createContactGroup() {
    const name = newGroupName.trim();
    if (!name) return;
    try {
      await api.post("/contact-groups", { name });
      toast(t("contacts.contact_group_created"));
      setNewGroupOpen(false);
      setNewGroupName("");
      const gs = await loadGroups();
      await loadMemberships(gs);
    } catch (e) { fail(e); }
  }

  const loadGroups = useCallback(async () => {
    const r = await api.get<ContactGroup[]>("/contact-groups");
    setGroups(r ?? []);
    return r ?? [];
  }, []);

  const loadMemberships = useCallback(async (gs: ContactGroup[]) => {
    const map = new Map<number, Set<number>>();
    for (const g of gs) {
      const r = await api.get<{ items: { contact_id: number }[] }>(`/contact-groups/${g.id}/members`);
      map.set(g.id, new Set((r.items ?? []).map((m) => m.contact_id)));
    }
    setMembersByGroup(map);
  }, []);

  const load = useCallback(async () => {
    const r = await api.get<{ items: Contact[] }>("/contacts?size=200");
    setItems(r.items ?? []);
  }, []);

  // 加载我的邮件群(创建的 + 加入的),并拉取各群成员供侧栏九宫格头像使用
  const loadMailLists = useCallback(async () => {
    const r = await api.get<MailList[]>("/mail-lists");
    const lists = r ?? [];
    setMailLists(lists);
    const entries = await Promise.all(lists.map(async (l) => {
      const ms = await api.get<MailListMember[]>(`/mail-lists/${l.id}/members`).catch(() => [] as MailListMember[]);
      return [l.id, ms ?? []] as const;
    }));
    setMembersByList(new Map(entries));
  }, []);

  // 打开邮件群详情:加载成员列表,群主/群管理员同时加载加入申请(keepPanel=true 时保持详情面板折叠状态,用于刷新)
  const openListDetail = useCallback(async (l: MailList, keepPanel = false) => {
    setSelListId(l.id);
    setSelId(null);
    setPanelOpen(false);
    if (!keepPanel) setPanelCollapsed(true);
    setChatFiles([]);
    setChatMentions([]);
    setListBusy(true);
    try {
      const [ms, history] = await Promise.all([
        api.get<MailListMember[]>(`/mail-lists/${l.id}/members`),
        api.get<MailListMessagesResponse>(`/mail-lists/${l.id}/messages`).catch(() => ({ items: [] })),
      ]);
      setListMembers(ms ?? []);
      // 群主或群管理员才拉取加入申请
      const me = (ms ?? []).find((m) => m.address.toLowerCase() === userEmail.toLowerCase());
      const isManager = l.owner_id === meId || me?.role === "admin";
      const rs = isManager
        ? await api.get<MailListJoinRequest[]>(`/mail-lists/${l.id}/requests`).catch(() => [])
        : [];
      setListRequests(rs ?? []);
      setChatMails(history.items ?? []);
      setChatSearch("");
      setChatSearchOpen(false);
    } catch {
      setListMembers([]);
      setListRequests([]);
      setChatMails([]);
    }
    setListBusy(false);
  }, [meId, userEmail]);

  // 创建邮件群(地址支持仅前缀/留空自动生成;可归属到联系人分组)
  async function createMailList() {
    const addr = newListAddr.trim();
    try {
      await api.post("/mail-lists", { address: addr, name: newListName.trim(), group_name: newListGroup });
      toast(t("contacts.group_created"));
      setCreateListOpen(false);
      setNewListAddr("");
      setNewListName("");
      setNewListGroup("");
      await loadMailLists();
    } catch (e) { fail(e); }
  }

  // 提交加入申请(群主审批后成为成员)
  async function joinMailList() {
    if (!joinAddr.trim() || !joinEmail.trim()) return;
    try {
      await api.post("/mail-lists/join", {
        address: joinAddr.trim(),
        email: joinEmail.trim(),
        name: joinName.trim(),
        reason: joinReason.trim(),
      });
      toast(t("contacts.join_submitted"));
      setJoinListOpen(false);
      setJoinAddr("");
      setJoinReason("");
    } catch (e) { fail(e); }
  }

  // 群主/群管理员审批加入申请
  async function reviewRequest(req: MailListJoinRequest, approve: boolean) {
    if (selListId === null) return;
    try {
      await api.post(`/mail-lists/${selListId}/requests/${req.id}`, { action: approve ? "approve" : "reject" });
      toast(approve ? t("contacts.approved") : t("contacts.rejected"));
      const l = mailLists.find((x) => x.id === selListId);
      if (l) await openListDetail(l, true);
      await loadMailLists(); // 成员数可能变化
    } catch (e) { fail(e); }
  }

  // 打开进群申请列表弹窗并刷新待审申请
  async function openJoinRequests() {
    if (selListId === null) return;
    setJoinRequestsOpen(true);
    try {
      const rs = await api.get<MailListJoinRequest[]>(`/mail-lists/${selListId}/requests`);
      setListRequests(rs ?? []);
    } catch { setListRequests([]); }
  }

  // 群主转让:选择群内单个成员接任(转让后原群主降为群管理员)
  async function transferOwner() {
    if (selListId === null || transferMemberId === null) return;
    try {
      await api.post(`/mail-lists/${selListId}/transfer`, { member_id: transferMemberId });
      toast(t("contacts.owner_transferred"));
      setTransferMemberId(null);
      setManageOpen(false);
      await loadMailLists();
      const l = mailLists.find((x) => x.id === selListId);
      if (l) await openListDetail(l, true);
    } catch (e) { fail(e); }
  }

  // 批量保存群管理员(群主权限,可多选)
  async function saveAdmins() {
    if (selListId === null) return;
    try {
      await api.put(`/mail-lists/${selListId}/admins`, { member_ids: [...adminSet] });
      toast(t("contacts.admins_saved"));
      const l = mailLists.find((x) => x.id === selListId);
      if (l) await openListDetail(l, true);
    } catch (e) { fail(e); }
  }

  // 进群审批开关 / 改名权限开关(复用 PATCH 群信息接口)
  async function patchListPolicy(patch: { join_approval_required?: boolean; rename_by_manager_only?: boolean }) {
    if (selListId === null) return;
    try {
      await api.patch(`/mail-lists/${selListId}`, patch);
      setMailLists((prev) => prev.map((x) => x.id === selListId ? { ...x, ...patch } : x));
      toast(t("settings.saved"));
    } catch (e) { fail(e); }
  }

  // 群主移除成员
  async function removeMember(m: MailListMember) {
    if (selListId === null) return;
    try {
      await api.del(`/mail-lists/${selListId}/members/${m.id}`);
      const l = mailLists.find((x) => x.id === selListId);
      if (l) await openListDetail(l);
      await loadMailLists();
    } catch (e) { fail(e); }
  }

  // 保存群名/群公告(群名按「仅群主/群管理员可改名」开关校验;公告仅群主/管理员可改)
  async function saveListMeta() {
    if (selListId === null || !metaEdit) return;
    try {
      const patch: Record<string, unknown> = { name: metaEdit.name.trim() };
      if (isListManager) patch.announcement = metaEdit.announcement.trim();
      await api.patch(`/mail-lists/${selListId}`, patch);
      toast(t("settings.saved"));
      setMetaEdit(null);
      await loadMailLists();
    } catch (e) { fail(e); }
  }

  // 保存我的备注与本群昵称
  async function saveListNote() {
    if (selListId === null || !noteEdit) return;
    await saveListSettings({ note: noteEdit.note.trim(), nickname: noteEdit.nickname.trim() });
    setNoteEdit(null);
  }

  // 手动添加成员(群主/群员均可,对标微信群聊邀请入群):仅选用户,发送邀请卡片邮件
  async function addMember() {
    if (selListId === null || !addMemberAddr.trim()) return;
    try {
      await api.post<{ url: string }>(`/mail-lists/${selListId}/invitations`, { email: addMemberAddr.trim() });
      toast(t("contacts.invite_sent"));
      setAddMemberAddr("");
    } catch (e) { fail(e); }
  }

  // 保存本群个性化设置(备注/昵称/免打扰/置顶/显示成员昵称),并同步本地列表状态
  async function saveListSettings(patch: Partial<MailListSettings>) {
    if (selListId === null) return;
    const cur = {
      list_id: selListId, user_id: meId,
      note: selList?.note ?? "", nickname: selList?.nickname ?? "",
      mute: selList?.mute ?? false, pinned: selList?.pinned ?? false,
      show_nickname: selList?.show_nickname ?? false, hidden: false,
    };
    try {
      await api.put(`/mail-lists/${selListId}/settings`, { ...cur, ...patch });
      setMailLists((prev) => prev.map((l) => (l.id === selListId ? { ...l, ...patch } : l)));
      toast(t("settings.saved"));
    } catch (e) { fail(e); }
  }

  // 清空聊天记录(仅清除自己的群邮件,移入垃圾箱)
  async function clearChat() {
    if (selListId === null) return;
    try {
      const r = await api.post<{ cleared: number }>(`/mail-lists/${selListId}/clear`, {});
      setChatMails([]);
      toast(t("contacts.chat_cleared").replace("{n}", String(r.cleared ?? 0)));
    } catch (e) { fail(e); }
  }

  async function sendChatMessage() {
    const text = chatText.trim();
    const list = mailLists.find((l) => l.id === selListId);
    if ((!text && chatFiles.length === 0) || !list || chatSending) return;
    setChatSending(true);
    try {
      const form = new FormData();
      form.append("to", list.address);
      form.append("subject", t("contacts.chat_subject"));
      form.append("body", text);
      if (chatMentions.length > 0) form.append("mentions", chatMentions.join(","));
      chatFiles.forEach((file) => form.append("files", file, file.name));
      await api.postForm<{ status: string }>("/send", form);
      const now = Math.floor(Date.now() / 1000);
      setChatMails((prev) => [...prev, {
        id: -Date.now(), folder: "sent", subject: t("contacts.chat_subject"),
        from: userEmail, from_name: userDisplayName, to: list.address, date: now,
        size: text.length, is_read: true, starred: false, pinned: false,
        important: false, muted: false, snippet: text, message_id: "",
        thread_id: 0, thread_size: 1, files: chatFiles.map((file) => file.name),
      }]);
      setChatText("");
      setChatFiles([]);
      setChatMentions([]);
    } catch (e) { fail(e); }
    finally { setChatSending(false); }
  }

  function insertMention(member: MailListMember) {
    const label = member.nickname || member.address.split("@")[0];
    setChatText((value) => value.replace(/(?:^|\s)@([^\s@]*)$/, (token) => `${token.startsWith(" ") ? " " : ""}@${label} `));
    setChatMentions((prev) => prev.includes(member.address) ? prev : [...prev, member.address]);
    setMentionIndex(0);
  }

  // 删除群聊:成员=退出群+清空记录;群主=解散群+清空记录
  async function deleteChat() {
    if (selListId === null) return;
    try {
      await api.del(`/mail-lists/${selListId}/chat`);
      toast(isListOwner ? t("contacts.group_deleted") : t("contacts.group_left"));
      setSelListId(null);
      await loadMailLists();
    } catch (e) { fail(e); }
  }

  // 群聊消息定时刷新:选中群时每 30s 增量拉取最新消息(搜索结果弹窗打开时暂停,避免覆盖搜索视图)
  useEffect(() => {
    if (selListId === null || chatSearchOpen) return;
    const timer = setInterval(() => {
      api.get<MailListMessagesResponse>(`/mail-lists/${selListId}/messages`)
        .then((r) => {
          const items = r?.items ?? [];
          setChatMails((prev) => {
            // 无新消息(数量与最后一条均一致)时保持原引用,避免触发自动滚动与重渲染
            if (prev.length === items.length) {
              const a = prev[prev.length - 1];
              const b = items[items.length - 1];
              if (a?.id === b?.id && a?.date === b?.date) return prev;
            }
            return items;
          });
        })
        .catch(() => { /* 网络抖动静默,下一轮重试 */ });
    }, 30000);
    return () => clearInterval(timer);
  }, [selListId, chatSearchOpen]);

  useEffect(() => {
    (async () => {
      const gs = await loadGroups();
      await loadMemberships(gs);
      await load();
      await loadMailLists();
    })().catch(() => toast(t("contacts.load_err")));
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  // 默认选中第一个联系人，使右侧详情面板直接展示(邮件群视图下不自动选中,避免挤掉群详情面板)
  useEffect(() => {
    if (selId === null && selListId === null && items.length > 0) {
      setSelId(items[0].id);
    }
  }, [items, selId, selListId]);

  // 新消息自动滚动到底部:仅在聊天区贴近底部时生效(向上翻阅历史时不被轮询新消息拉走)
  useEffect(() => {
    if (nearBottomRef.current) chatEndRef.current?.scrollIntoView({ block: "end" });
  }, [chatMails, selListId]);

  useEffect(() => {
    if (!chatSearchOpen || selListId === null) return;
    const timer = window.setTimeout(async () => {
      const term = chatSearch.trim();
      if (!term) {
        setChatSearchBusy(false);
        setChatSearchResults(chatMails);
        return;
      }
      setChatSearchBusy(true);
      try {
        const result = await api.get<MailListMessagesResponse>(`/mail-lists/${selListId}/messages?q=${encodeURIComponent(term)}`);
        setChatSearchResults(result.items ?? []);
      } catch {
        setChatSearchResults([]);
      } finally {
        setChatSearchBusy(false);
      }
    }, 250);
    return () => window.clearTimeout(timer);
  }, [chatSearch, chatSearchOpen, selListId, chatMails]);

  // 切换到具体分组时自动展开左侧邮件群
  useEffect(() => {
    if (view.startsWith("g") || view === "ungrouped") setGroupsExpanded(true);
  }, [view]);

  // 切换联系人视图(全部/分组/未分组)时清除邮件群选中,让中间列表与右侧面板跟随视图
  function switchView(v: ViewKey) {
    setView(v);
    setSelListId(null);
  }

  function fail(e: unknown) { toast(e instanceof Error ? e.message : t("settings.save_failed")); }

  function startEdit(c?: Contact) {
    setEditing(c ?? null);
    setEmail(c?.email ?? "");
    setName(c?.name ?? "");
    setPhone(c?.phone ?? "");
    setCompany(c?.company ?? "");
    setNote(c?.note ?? "");
    setBirthday(c?.birthday ? c.birthday.slice(0, 10) : "");
    const own = new Set<number>();
    if (c) for (const [gid, set] of membersByGroup) if (set.has(c.id)) own.add(gid);
    setEditGroups(own);
    setPanelOpen(true);
  }

  // 选中联系人 → 显示右侧详情
  const viewContact = useCallback((c: Contact) => {
    setSelId(c.id);
  }, []);

  async function save() {
    // 客户端兜底:邮箱非空且格式合法(与服务端校验一致,防绕过原生控件)
    const emailClean = email.trim();
    if (!emailClean || !/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(emailClean)) {
      toast(t("contacts.email_invalid"));
      return;
    }
    try {
      const body = { email: emailClean, name, phone, company, note, birthday: birthday || null };
      const saved = editing
        ? await api.put<Contact>(`/contacts/${editing.id}`, body)
        : await api.post<Contact>("/contacts", body);
      for (const g of groups) {
        const was = membersByGroup.get(g.id)?.has(saved.id) ?? false;
        const now = editGroups.has(g.id);
        if (was === now) continue;
        if (now) await api.post(`/contact-groups/${g.id}/members`, { contact_id: saved.id });
        else await api.del(`/contact-groups/${g.id}/members/${saved.id}`);
      }
      setPanelOpen(false);
      await loadMemberships(groups);
      await load();
      toast(t("settings.saved"));
    } catch (e) { fail(e); }
  }

  async function toggleStar(c: Contact) {
    try {
      await api.post(`/contacts/${c.id}/star`, { starred: !c.starred });
      setItems((prev) => prev.map((x) => (x.id === c.id ? { ...x, starred: !c.starred } : x)));
    } catch (e) { fail(e); }
  }

  async function batchDelete() {
    try {
      await api.post("/contacts/batch-delete", { ids: [...selected] });
      setSelected(new Set());
      await load();
    } catch (e) { fail(e); }
  }

  async function exportVCF() {
    try {
      const token = useAuthStore.getState().token;
      const resp = await fetch(`${apiBase()}/contacts/export`, { headers: token ? { Authorization: `Bearer ${token}` } : {} });
      if (!resp.ok) { toast(t("contacts.export_failed")); return; }
      const url = URL.createObjectURL(await resp.blob());
      const link = document.createElement("a");
      link.href = url; link.download = "contacts.vcf"; link.click();
      URL.revokeObjectURL(url);
    } catch { toast(t("contacts.export_failed")); }
  }

  async function importVCF(file: File) {
    try {
      const form = new FormData();
      form.append("file", file);
      const r = await api.postForm<{ imported: number; skipped: number }>("/contacts/import", form);
      await load();
      toast(t("contacts.import_done").replace("{imported}", String(r.imported)).replace("{skipped}", String(r.skipped)));
    } catch (e) { fail(e); }
  }

  const visible = useMemo(() => {
    const kw = q.trim().toLowerCase();
    let list = items;
    if (view === "starred") list = list.filter((c) => c.starred);
    else if (view === "recent") list = [...list].sort((a, b) => (b.updated_at ?? "").localeCompare(a.updated_at ?? "")).slice(0, 20);
    else if (view === "ungrouped") {
      const inAny = new Set<number>();
      for (const s of membersByGroup.values()) for (const id of s) inAny.add(id);
      list = list.filter((c) => !inAny.has(c.id));
    } else if (view.startsWith("g")) {
      const set = membersByGroup.get(Number(view.slice(1))) ?? new Set<number>();
      list = list.filter((c) => set.has(c.id));
    }
    if (kw) list = list.filter((c) => c.email.toLowerCase().includes(kw) || (c.name || "").toLowerCase().includes(kw) || (c.company || "").toLowerCase().includes(kw));
    return list;
  }, [items, view, q, membersByGroup]);

  const letterGroups = useMemo(() => {
    if (view === "recent") return [{ key: "", list: visible }];
    const out: { key: string; list: Contact[] }[] = [];
    for (const c of visible) {
      const k = groupKey(c);
      const g = out.find((x) => x.key === k);
      if (g) g.list.push(c); else out.push({ key: k, list: [c] });
    }
    out.sort((a, b) => a.key.localeCompare(b.key, "zh-CN"));
    return out;
  }, [visible, view]);

  const selContact = useMemo(() => items.find((c) => c.id === selId) ?? null, [items, selId]);

  // 当前选中的邮件群与我的角色
  const selList = useMemo(() => mailLists.find((l) => l.id === selListId) ?? null, [mailLists, selListId]);
  const isListOwner = selList ? selList.owner_id === meId : false;
  const myMemberRole = useMemo(
    () => listMembers.find((m) => m.address.toLowerCase() === userEmail.toLowerCase())?.role ?? "member",
    [listMembers, userEmail]
  );
  const isListManager = isListOwner || myMemberRole === "admin";
  // 群名可改:群主/管理员总是可改;未开启「仅管理可改名」时普通成员也可改
  const canEditName = isListManager || !selList?.rename_by_manager_only;
  const mentionSuggestions = useMemo(() => {
    const match = chatText.match(/(?:^|\s)@([^\s@]*)$/);
    if (!match) return [];
    const term = match[1].toLowerCase();
    return listMembers.filter((member) => {
      const label = member.nickname || member.address.split("@")[0];
      return label.toLowerCase().includes(term) || member.address.toLowerCase().includes(term);
    }).slice(0, 8);
  }, [chatText, listMembers]);

  const filteredChatSearchResults = useMemo(() => {
    if (chatSearchTab === "files") return chatSearchResults.filter((mail) => mail.files.length > 0);
    if (chatSearchTab === "media") return chatSearchResults.filter((mail) => mail.files.some((name) => /\.(avif|gif|jpe?g|png|webp|mp4|mov|webm)$/i.test(name)));
    if (chatSearchTab === "links") return chatSearchResults.filter((mail) => /https?:\/\/\S+/i.test(mail.snippet));
    return chatSearchResults;
  }, [chatSearchResults, chatSearchTab]);

  // 添加成员:输入 @ 后按前缀建议联系人(对标写信 @ 下拉)
  useEffect(() => {
    if (!addMemberOpen) { setAddMemberSugs([]); return; }
    const m = addMemberAddr.match(/@([^\s@]*)$/);
    if (!m) { setAddMemberSugs([]); return; }
    const term = m[1];
    const timer = window.setTimeout(() => {
      api.get<{ items: { email: string; name: string }[] }>(`/contacts/suggest?q=${encodeURIComponent(term)}`)
        .then((r) => {
          const existing = new Set(listMembers.map((x) => x.address.toLowerCase()));
          setAddMemberSugs((r.items ?? []).filter((s) => !existing.has(s.email.toLowerCase())).slice(0, 8));
          setAddMemberActive(0);
        })
        .catch(() => setAddMemberSugs([]));
    }, 200);
    return () => window.clearTimeout(timer);
  }, [addMemberAddr, addMemberOpen, listMembers]);

  const viewLabel = useMemo(() => {
    if (view === "all") return t("contacts.account_all");
    if (view === "starred") return t("contacts.starred");
    if (view === "recent") return t("contacts.recent");
    if (view === "ungrouped") return t("contacts.ungrouped");
    if (view.startsWith("g")) {
      const g = groups.find((x) => x.id === Number(view.slice(1)));
      return g?.name || t("contacts.account_all");
    }
    return t("contacts.account_all");
  }, [view, groups, t]);

  const assignedGroupNames = useMemo(() => {
    if (!selContact) return "";
    const names: string[] = [];
    for (const [gid, set] of membersByGroup) {
      if (set.has(selContact.id)) {
        const g = groups.find((x) => x.id === gid);
        if (g) names.push(g.name);
      }
    }
    return names.join(", ");
  }, [selContact, groups, membersByGroup]);

  return (
    <div className="flex h-full">
      {/* ===== 左: 窄侧边栏 (对标邮箱大师图三) ===== */}
      <div className="flex w-52 shrink-0 flex-col border-r border-ink-700 bg-ink-900">
        {/* 顶部: + 刷新 */}
        <div className="relative flex h-11 shrink-0 items-center gap-1 border-b border-ink-700 px-3">
          <button onClick={() => setPlusMenu((v) => !v)} title={t("contacts.add")} className="rounded p-1 text-ink-300 hover:bg-ink-800 hover:text-ink-100 cursor-pointer"><Plus className="size-4" /></button>
          <button onClick={() => { load(); loadGroups().then(loadMemberships); void loadMailLists(); if (selList) void openListDetail(selList, true); toast(t("common.refreshed")); }} title={t("common.refresh")} className="rounded p-1 text-ink-300 hover:bg-ink-800 hover:text-ink-100 cursor-pointer"><RefreshCw className="size-3.5" /></button>

          {/* + 下拉菜单 */}
          {plusMenu && (
            <>
              <div className="fixed inset-0 z-30" onClick={() => setPlusMenu(false)} />
              <div className="absolute left-2 top-9 z-40 w-40 rounded-lg border border-ink-700 bg-ink-900 py-1 shadow-lg">
                <button onClick={() => { setPlusMenu(false); startEdit(); }} className="flex w-full items-center gap-2 px-3 py-2 text-xs text-ink-200 hover:bg-ink-800 cursor-pointer">
                  <UserRound className="size-3.5" />{t("contacts.new_contact")}
                </button>
                <button onClick={() => { setPlusMenu(false); setNewGroupName(""); setNewGroupOpen(true); }} className="flex w-full items-center gap-2 px-3 py-2 text-xs text-ink-200 hover:bg-ink-800 cursor-pointer">
                  <Users className="size-3.5" />{t("contacts.new_group")}
                </button>
                <button onClick={() => { setPlusMenu(false); setNewListAddr(""); setNewListName(""); setCreateListOpen(true); }} className="flex w-full items-center gap-2 px-3 py-2 text-xs text-ink-200 hover:bg-ink-800 cursor-pointer">
                  <UserPlus className="size-3.5" />{t("contacts.create_group")}
                </button>
                <button onClick={() => { setPlusMenu(false); setJoinAddr(""); setJoinEmail(userEmail); setJoinName(userDisplayName); setJoinReason(""); setJoinListOpen(true); }} className="flex w-full items-center gap-2 px-3 py-2 text-xs text-ink-200 hover:bg-ink-800 cursor-pointer">
                  <UserCheck className="size-3.5" />{t("contacts.join_group")}
                </button>
                <button onClick={() => { setPlusMenu(false); fileRef.current?.click(); }} className="flex w-full items-center justify-between px-3 py-2 text-xs text-ink-200 hover:bg-ink-800 cursor-pointer">
                  <span className="flex items-center gap-2"><Upload className="size-3.5" />{t("contacts.import")}</span>
                  <ChevronRight className="size-3 text-ink-500" />
                </button>
                <button onClick={() => { setPlusMenu(false); void exportVCF(); }} className="flex w-full items-center gap-2 px-3 py-2 text-xs text-ink-200 hover:bg-ink-800 cursor-pointer">
                  <Download className="size-3.5" />{t("contacts.export")}
                </button>
              </div>
            </>
          )}
        </div>

        <div className="flex-1 space-y-2 overflow-y-auto p-3">
          {/* 搜索 */}
          <div className="relative">
            <Search className="absolute left-2.5 top-1/2 size-3.5 -translate-y-1/2 text-ink-400" />
            <Input value={q} onChange={(e) => setQ(e.target.value)} placeholder={t("contacts.search")} className="py-1.5 pl-8 text-xs" />
          </div>

          {/* 邮件群 — 可展开:我的邮件群 + 联系人分组 */}
          <div className="space-y-0.5">
            <div className="flex items-center">
              <button onClick={() => setGroupsExpanded((v) => !v)}
                className={cn("flex min-w-0 flex-1 items-center gap-1 rounded-lg px-2.5 py-1.5 text-xs transition-colors cursor-pointer", groupsExpanded ? "bg-ink-800 text-ink-100" : "text-ink-300 hover:bg-ink-850 hover:text-ink-100")}>
                <ChevronRight className={cn("size-3.5 shrink-0 text-ink-400 transition-transform", groupsExpanded && "rotate-90")} />
                <span className="flex-1 truncate text-left">{t("contacts.groups_title")}</span>
              </button>
              <button onClick={() => { setCreateListOpen(true); }} title={t("contacts.create_group")}
                className="rounded p-1 text-ink-300 hover:bg-ink-800 hover:text-ink-100 cursor-pointer"><Plus className="size-3.5" /></button>
              <button onClick={() => { setJoinAddr(""); setJoinEmail(userEmail); setJoinName(userDisplayName); setJoinReason(""); setJoinListOpen(true); }} title={t("contacts.join_group")}
                className="rounded p-1 text-ink-300 hover:bg-ink-800 hover:text-ink-100 cursor-pointer"><UserPlus className="size-3.5" /></button>
            </div>
            {groupsExpanded && (
              <div className="space-y-0.5 pl-6">
                {/* 我的邮件群(真实群地址,成员可收发群邮件;未归属分组的群) */}
                {mailLists.filter((l) => !l.group_name || !groups.some((g) => g.name === l.group_name)).length > 0 && (
                  <>
                    <div className="px-2 pt-1 text-[10px] font-medium text-ink-500">{t("contacts.my_groups")}</div>
                    {mailLists.filter((l) => !l.group_name || !groups.some((g) => g.name === l.group_name)).map((l) => (
                      <button key={l.id} onClick={() => void openListDetail(l)}
                        className={cn("flex w-full items-center gap-2 rounded-lg px-2 py-1 text-xs transition-colors cursor-pointer",
                          selListId === l.id ? "bg-ink-800 font-medium text-ink-100" : "text-ink-300 hover:bg-ink-850 hover:text-ink-100")}>
                        <GroupAvatar listId={l.id} members={l.id === selListId ? listMembers : (membersByList.get(l.id) ?? [])} name={l.name || l.address} size={18} />
                        <span className="flex-1 truncate text-left">{l.note || l.nickname || l.name || l.address}</span>
                        {l.pinned && <Pin className="size-3 shrink-0 text-accent-400" />}
                        {l.mute && <BellOff className="size-3 shrink-0 text-ink-500" />}
                        <span className="text-[10px] text-ink-500">{l.member_count ?? 0}</span>
                      </button>
                    ))}
                  </>
                )}
                {/* 联系人分组(本地整理,非真实群地址);归属该分组的邮件群展示在分组下方 */}
                {groups.length > 0 && (
                  <>
                    <div className="px-2 pt-1 text-[10px] font-medium text-ink-500">{t("contacts.field_group")}</div>
                    {groups.map((g) => {
                      const groupLists = mailLists.filter((l) => l.group_name === g.name);
                      return (
                        <div key={g.id}>
                          <button onClick={() => switchView(`g${g.id}`)}
                            className={cn("flex w-full items-center gap-2 rounded-lg px-2 py-1 text-xs transition-colors cursor-pointer",
                              view === `g${g.id}` ? "bg-ink-800 font-medium text-ink-100" : "text-ink-300 hover:bg-ink-850 hover:text-ink-100")}>
                            <Users className="size-3 text-ink-400" />
                            <span className="flex-1 truncate text-left">{g.name}</span>
                            <span className="text-[10px] text-ink-500">{membersByGroup.get(g.id)?.size ?? 0}</span>
                          </button>
                          {groupLists.map((l) => (
                            <button key={l.id} onClick={() => void openListDetail(l)}
                              className={cn("ml-4 flex w-[calc(100%-1rem)] items-center gap-2 rounded-lg px-2 py-1 text-xs transition-colors cursor-pointer",
                                selListId === l.id ? "bg-ink-800 font-medium text-ink-100" : "text-ink-300 hover:bg-ink-850 hover:text-ink-100")}>
                              <GroupAvatar listId={l.id} members={l.id === selListId ? listMembers : (membersByList.get(l.id) ?? [])} name={l.name || l.address} size={18} />
                              <span className="flex-1 truncate text-left">{l.note || l.nickname || l.name || l.address}</span>
                              {l.pinned && <Pin className="size-3 shrink-0 text-accent-400" />}
                              {l.mute && <BellOff className="size-3 shrink-0 text-ink-500" />}
                            </button>
                          ))}
                        </div>
                      );
                    })}
                  </>
                )}
                <button onClick={() => switchView("ungrouped")}
                  className={cn("flex w-full items-center gap-2 rounded-lg px-2 py-1 text-xs transition-colors cursor-pointer",
                    view === "ungrouped" ? "bg-ink-800 font-medium text-ink-100" : "text-ink-300 hover:bg-ink-850 hover:text-ink-100")}>
                  <Users className="size-3 text-ink-400" />
                  <span className="flex-1 truncate text-left">{t("contacts.ungrouped")}</span>
                </button>
                {mailLists.length === 0 && groups.length === 0 && (
                  <div className="px-2 py-1 text-[10px] text-ink-500">{t("contacts.groups_empty")}</div>
                )}
              </div>
            )}
          </div>

          {/* 所有联系人 */}
          <button onClick={() => switchView("all")}
            className={cn("flex w-full items-center gap-2 rounded-lg px-2.5 py-1.5 text-xs transition-colors cursor-pointer",
              view === "all" ? "bg-ink-800 font-medium text-ink-100" : "text-ink-300 hover:bg-ink-850 hover:text-ink-100")}>
            <Users className="size-3.5 text-ink-400" />
            <span className="flex-1 truncate text-left">{t("contacts.all_contacts")}</span>
            <span className="text-[10px] text-ink-500">{items.length}</span>
          </button>
        </div>
      </div>

      {/* ===== 中: 筛选 + 列表 ===== */}
      <div className="flex min-w-0 flex-1 flex-col">
        {selList ? (
          <>
            {/* 邮件群标题栏:群名 + 成员数(备注/昵称优先) */}
            <div className="flex h-11 shrink-0 items-center gap-2 border-b border-ink-700 bg-ink-900 px-4">
              <span className="min-w-0 truncate text-xs font-medium text-ink-100">{selList.note || selList.nickname || selList.name || selList.address}</span>
              <span className="shrink-0 rounded-full bg-ink-800 px-2 py-0.5 text-[10px] text-ink-300">
                {t("contacts.member_count").replace("{n}", String(listMembers.length))}
              </span>
              <div className="flex-1" />
              <button onClick={() => { setChatSearch(""); setChatSearchTab("all"); setChatSearchResults(chatMails); setChatSearchOpen(true); }} title={t("contacts.search_history")}
                className="rounded-lg p-1.5 text-ink-400 hover:bg-ink-850 hover:text-ink-100 cursor-pointer">
                <Search className="size-3.5" />
              </button>
              {listBusy && <span className="text-[11px] text-ink-500">{t("common.loading")}</span>}
            </div>
          </>
        ) : (
          <>
        <div className="flex h-11 shrink-0 items-center gap-2 border-b border-ink-700 bg-ink-900 px-4">
          <div className="relative">
            <button onClick={() => setFilterMenu((v) => !v)}
              className="inline-flex items-center gap-1 rounded-lg border border-ink-700 bg-ink-900 px-3 py-1 text-xs text-ink-200 hover:bg-ink-850 cursor-pointer">
              {viewLabel}
              <ChevronDown className="size-3 text-ink-500" />
            </button>
            {filterMenu && (
              <>
                <div className="fixed inset-0 z-30" onClick={() => setFilterMenu(false)} />
                <div className="absolute left-0 top-full z-40 mt-1 w-32 rounded-lg border border-ink-700 bg-ink-900 py-1 shadow-lg">
                  {[
                    { key: "all", label: t("contacts.all") },
                    { key: "starred", label: t("contacts.starred") },
                    { key: "recent", label: t("contacts.recent") },
                    { key: "ungrouped", label: t("contacts.ungrouped") },
                  ].map((f) => (
                    <button key={f.key} onClick={() => { switchView(f.key); setFilterMenu(false); }}
                      className={cn("flex w-full items-center px-3 py-2 text-xs text-ink-200 hover:bg-ink-800 cursor-pointer", view === f.key && "font-medium text-ink-100")}>
                      {f.label}
                    </button>
                  ))}
                </div>
              </>
            )}
          </div>
          <div className="flex-1" />
          {selected.size > 0 && (
            <>
              <span className="text-[11px] text-ink-400">{t("contacts.selected").replace("{n}", String(selected.size))}</span>
              <Button variant="outline" size="sm" onClick={() => setConfirmBatch(true)}><Trash2 className="size-3.5" /> {t("contacts.batch_delete")}</Button>
            </>
          )}
          <input ref={fileRef} type="file" accept=".vcf,text/vcard" className="hidden"
            onChange={(e) => { const f = e.target.files?.[0]; if (f) void importVCF(f); e.target.value = ""; }} />
          </div>
          </>
        )}

        {selList ? (
          <div className="relative flex min-h-0 flex-1 flex-col bg-ink-950">
            <div onScroll={(e) => { const el = e.currentTarget; nearBottomRef.current = el.scrollHeight - el.scrollTop - el.clientHeight < 80; }} className="min-h-0 flex-1 overflow-y-auto px-5 py-4">
              {listBusy ? (
                <div className="flex h-full items-center justify-center text-xs text-ink-500">{t("common.loading")}</div>
              ) : (() => {
                if (chatMails.length === 0) {
                  return <EmptyState icon={<MessageCircle className="size-10" />}
                    title={t("contacts.chat_empty")} />;
                }
                return (
                  <div className="mx-auto flex w-full max-w-3xl flex-col gap-4">
                    {chatMails.map((m) => {
                      const mine = m.from.toLowerCase() === userEmail.toLowerCase();
                      const member = listMembers.find((x) => x.address.toLowerCase() === m.from.toLowerCase());
                      const sender = mine
                        ? (selList.nickname || userDisplayName || userEmail)
                        : (selList.show_nickname && member?.nickname ? member.nickname : (m.from_name || m.from));
                      return (
                        <div key={m.id} onClick={() => m.id > 0 && onOpenMail?.(m.id)}
                          className={cn("group flex max-w-[78%] cursor-pointer items-end gap-2 text-left", mine ? "ml-auto flex-row-reverse" : "mr-auto")}
                          title={m.id > 0 ? t("contacts.open_mail") : undefined}>
                          <Avatar name={sender} src={member?.avatar} size={30} />
                          <span className={cn("flex min-w-0 flex-col", mine ? "items-end" : "items-start")}>
                            <span className="mb-1 flex max-w-full items-center gap-2 px-1 text-[10px] text-ink-500">
                              <span className="truncate">{sender}</span>
                              <span className="shrink-0">{new Date(m.date * 1000).toLocaleString([], { month: "2-digit", day: "2-digit", hour: "2-digit", minute: "2-digit" })}</span>
                            </span>
                            <span className={cn("max-w-full rounded-lg border px-3 py-2", mine
                              ? "border-accent-500 bg-accent-500 text-on-accent"
                              : "border-ink-700 bg-ink-900 text-ink-100 group-hover:bg-ink-850")}>
                              {m.subject && m.subject !== t("contacts.chat_subject") && (
                                <span className={cn("mb-1 block truncate text-[11px] font-medium", mine ? "text-on-accent" : "text-ink-300")}>{m.subject}</span>
                              )}
                              <span className="block whitespace-pre-wrap break-words text-[13px] leading-5">{renderLinkedText(m.snippet || m.subject, mine)}</span>
                              {m.files.length > 0 && (
                                <span className="mt-2 flex flex-col gap-1 border-t border-current/20 pt-2">
                                  {m.files.map((name) => <span key={name} className="flex min-w-0 items-center gap-1.5 text-[11px]"><FileText className="size-3.5 shrink-0" /><span className="truncate">{name}</span></span>)}
                                </span>
                              )}
                            </span>
                          </span>
                        </div>
                      );
                    })}
                    <div ref={chatEndRef} />
                  </div>
                );
              })()}
            </div>
            <div className="shrink-0 border-t border-ink-700 bg-ink-900 p-3">
              <div className="mx-auto w-full max-w-3xl">
                {chatFiles.length > 0 && (
                  <div className="mb-2 flex flex-wrap gap-1.5">
                    {chatFiles.map((file, index) => (
                      <span key={`${file.name}-${index}`} className="inline-flex max-w-52 items-center gap-1.5 rounded-lg border border-ink-700 bg-ink-850 px-2 py-1 text-[11px] text-ink-200">
                        <Paperclip className="size-3 shrink-0" /><span className="truncate">{file.name}</span>
                        <button onClick={() => setChatFiles((prev) => prev.filter((_, i) => i !== index))} title={t("common.delete")} className="text-ink-400 hover:text-danger cursor-pointer"><X className="size-3" /></button>
                      </span>
                    ))}
                  </div>
                )}
                <div className="flex items-end gap-2">
                <input ref={chatFileRef} type="file" multiple className="hidden" onChange={(e) => {
                  const next = Array.from(e.target.files ?? []);
                  if (chatFiles.length + next.length > 10) toast(t("compose.max_files"));
                  else setChatFiles((prev) => [...prev, ...next]);
                  e.target.value = "";
                }} />
                <button onClick={() => chatFileRef.current?.click()} title={t("contacts.chat_attach")}
                  className="flex size-9 shrink-0 items-center justify-center rounded-lg border border-ink-700 text-ink-400 hover:bg-ink-850 hover:text-ink-100 cursor-pointer">
                  <Paperclip className="size-4" />
                </button>
                <div className="relative flex-1">
                {mentionSuggestions.length > 0 && (
                  <div className="absolute bottom-full left-0 z-20 mb-1 max-h-56 w-72 overflow-y-auto rounded-lg border border-ink-700 bg-ink-900 py-1 shadow-lg">
                    {mentionSuggestions.map((member, index) => (
                      <button key={member.id} onMouseDown={(e) => { e.preventDefault(); insertMention(member); }}
                        className={cn("flex w-full items-center gap-2 px-3 py-2 text-left text-xs hover:bg-ink-800 cursor-pointer", index === mentionIndex && "bg-ink-800")}>
                        <Avatar name={member.nickname || member.address} src={member.avatar} size={24} />
                        <span className="min-w-0"><span className="block truncate text-ink-100">{member.nickname || member.address.split("@")[0]}</span><span className="block truncate text-[10px] text-ink-400">{member.address}</span></span>
                      </button>
                    ))}
                  </div>
                )}
                <Textarea value={chatText} onChange={(e) => {
                  const value = e.target.value;
                  setChatText(value);
                  setChatMentions((prev) => prev.filter((address) => {
                    const member = listMembers.find((item) => item.address === address);
                    const label = member?.nickname || address.split("@")[0];
                    return value.includes(`@${label}`);
                  }));
                  setMentionIndex(0);
                }}
                  onKeyDown={(e) => {
                    if (mentionSuggestions.length > 0 && e.key === "ArrowDown") { e.preventDefault(); setMentionIndex((v) => (v + 1) % mentionSuggestions.length); return; }
                    if (mentionSuggestions.length > 0 && e.key === "ArrowUp") { e.preventDefault(); setMentionIndex((v) => (v - 1 + mentionSuggestions.length) % mentionSuggestions.length); return; }
                    if (e.key === "Enter" && !e.shiftKey && !e.nativeEvent.isComposing) {
                      e.preventDefault();
                      if (mentionSuggestions.length > 0) { insertMention(mentionSuggestions[mentionIndex] ?? mentionSuggestions[0]); return; }
                      void sendChatMessage();
                    }
                  }}
                  rows={3} maxLength={10000} placeholder={t("contacts.chat_placeholder")}
                  className="min-h-24 max-h-48 w-full resize-y text-[13px]" />
                </div>
                <Button size="sm" onClick={() => void sendChatMessage()} disabled={(!chatText.trim() && chatFiles.length === 0) || chatSending}
                  title={t("contacts.chat_send")} aria-label={t("contacts.chat_send")} className="size-9 shrink-0 p-0">
                  <Send className="size-4" />
                </Button>
                </div>
              </div>
            </div>
          </div>
        ) : (
          <div className="relative flex min-h-0 flex-1">
            <div className="flex-1 overflow-y-auto p-5">
            {visible.length === 0 ? (
              <EmptyState icon={<BookUser className="size-10" />} title={t("contacts.empty")} />
            ) : (
              <div className="space-y-4">
                {letterGroups.map((lg) => (
                  <div key={lg.key || "__all"} ref={(el) => { letterRefs.current[lg.key] = el; }}>
                    {lg.key && <div className="mb-1.5 text-[11px] font-medium text-ink-400">{lg.key}</div>}
                    <div className="space-y-1">
                      {lg.list.map((c) => (
                        <div key={c.id} onClick={() => viewContact(c)}
                          className={cn("group flex cursor-pointer items-center gap-3 rounded-lg border px-4 py-2.5 transition-colors",
                            selId === c.id ? "border-accent-500/50 bg-accent-500/10" : "border-ink-700 bg-ink-900 hover:bg-ink-850")}>
                          <button onClick={(e) => { e.stopPropagation(); setSelected((prev) => { const n = new Set(prev); if (n.has(c.id)) n.delete(c.id); else n.add(c.id); return n; }); }}
                            className={cn("flex size-4 shrink-0 items-center justify-center rounded border transition-all cursor-pointer",
                              selected.has(c.id) ? "border-accent-500 bg-accent-500 text-on-accent opacity-100" : "border-ink-600 text-transparent hover:border-accent-500 opacity-0 group-hover:opacity-100")}>
                            <Check className="size-3" />
                          </button>
                          <Avatar name={c.name || c.email} size={32} />
                          <div className="min-w-0 flex-1">
                            <div className="truncate text-[13px] font-medium text-ink-100">{c.name || c.email}</div>
                            <div className="truncate text-xs text-ink-400">
                              {c.email}{c.company ? ` · ${c.company}` : ""}{c.phone ? ` · ${c.phone}` : ""}
                            </div>
                          </div>
                          <div className="flex items-center gap-0.5 opacity-0 group-hover:opacity-100 transition-opacity">
                            <button onClick={(e) => { e.stopPropagation(); void toggleStar(c); }}
                              className={cn("rounded p-1 cursor-pointer", c.starred ? "text-accent-400" : "text-ink-400 hover:text-ink-100")}><Star className="size-3.5" /></button>
                            {onCompose && <button onClick={(e) => { e.stopPropagation(); onCompose(c.email); }} className="rounded p-1 text-ink-400 hover:text-ink-100 cursor-pointer"><MailIcon className="size-3.5" /></button>}
                            <button onClick={(e) => { e.stopPropagation(); startEdit(c); }} className="rounded p-1 text-ink-400 hover:text-ink-100 cursor-pointer"><Pencil className="size-3.5" /></button>
                            <button onClick={(e) => { e.stopPropagation(); setConfirm(c); }} className="rounded p-1 text-ink-400 hover:text-danger cursor-pointer"><Trash2 className="size-3.5" /></button>
                          </div>
                        </div>
                      ))}
                    </div>
                  </div>
                ))}
              </div>
            )}
          </div>
            {letterGroups.length > 1 && (
              <div className="flex w-5 shrink-0 flex-col items-center gap-0.5 overflow-y-auto py-5">
                {letterGroups.map((lg) => (
                  <button key={lg.key} onClick={() => letterRefs.current[lg.key]?.scrollIntoView({ behavior: "smooth", block: "start" })} className="text-[10px] text-ink-400 hover:text-ink-100 cursor-pointer">{lg.key}</button>
                ))}
              </div>
            )}
          </div>
        )}
      </div>

      {/* ===== 右: 联系人详情面板 (对标邮箱大师) ===== */}
      {selContact && !selList && !panelOpen && (
        <div className="flex w-[360px] shrink-0 flex-col border-l border-ink-700 bg-ink-900">
          {/* 操作栏: 写邮件 / 添加到 / 往来邮件 / 删除 */}
          <div className="flex h-11 shrink-0 items-center gap-1 border-b border-ink-700 px-3">
            {onCompose && <button onClick={() => onCompose(selContact.email)} className="flex shrink-0 items-center gap-1 whitespace-nowrap rounded-lg px-2.5 py-1 text-xs text-ink-200 hover:bg-ink-800 cursor-pointer"><MailIcon className="size-3.5" />{t("contacts.compose")}</button>}
            <button onClick={() => startEdit(selContact)} className="flex shrink-0 items-center gap-1 whitespace-nowrap rounded-lg px-2.5 py-1 text-xs text-ink-200 hover:bg-ink-800 cursor-pointer"><Plus className="size-3.5" />{t("contacts.add_to")}</button>
            <button onClick={() => void loadCorrespondence(selContact.email)} className="flex shrink-0 items-center gap-1 whitespace-nowrap rounded-lg px-2.5 py-1 text-xs text-ink-200 hover:bg-ink-800 cursor-pointer"><FolderOpen className="size-3.5" />{t("contacts.correspondence")}</button>
            <div className="flex-1" />
            <button onClick={() => setConfirm(selContact)} className="flex shrink-0 items-center gap-1 whitespace-nowrap rounded-lg px-2 py-1 text-xs text-danger hover:bg-ink-800 cursor-pointer"><Trash2 className="size-3.5" />{t("contacts.delete")}</button>
          </div>
          {/* 头像 + 姓名/邮箱 */}
          <div className="flex flex-col items-center gap-2 py-6">
            <Avatar name={selContact.name || selContact.email} size={64} />
            <div className="text-[17px] font-semibold text-ink-100">{selContact.name || selContact.email}</div>
            <div className="text-xs text-ink-400">{selContact.email}</div>
          </div>
          {/* 可编辑字段 */}
          <div className="flex-1 space-y-0 overflow-y-auto px-5 pb-5">
            <DetailRow icon={<MailIcon className="size-3.5" />} label={t("contacts.field_email")} value={selContact.email} onChange={() => startEdit(selContact)} />
            <DetailRow icon={<Phone className="size-3.5" />} label={t("contacts.field_phone")} placeholder={t("contacts.ph_phone")} value={selContact.phone} onChange={() => startEdit(selContact)} />
            <DetailRow icon={<Users className="size-3.5" />} label={t("contacts.field_group")} placeholder={t("contacts.ph_group")} value={assignedGroupNames} onChange={() => startEdit(selContact)} />
            <DetailRow icon={<Building className="size-3.5" />} label={t("contacts.field_company")} placeholder={t("contacts.ph_company")} value={selContact.company} onChange={() => startEdit(selContact)} />
            <DetailRow icon={<MessageSquare className="size-3.5" />} label={t("contacts.field_note")} placeholder={t("contacts.ph_note")} value={selContact.note} onChange={() => startEdit(selContact)} />
            <DetailRow icon={<UserRound className="size-3.5" />} label={t("contacts.field_owner")} value={userEmail} static />
          </div>
        </div>
      )}

      {/* ===== 邮件群详情面板 (对标微信群聊:可折叠/成员网格/公告/备注/昵称/免打扰/置顶/清空/删除) ===== */}
      {selList && !panelOpen && (
        panelCollapsed ? (
          /* 折叠态:窄条只保留展开按钮,点击恢复 */
          <div className="flex w-10 shrink-0 flex-col items-center border-l border-ink-700 bg-ink-900 py-2">
            <button onClick={() => setPanelCollapsed(false)} title={t("contacts.panel_expand")}
              className="rounded-lg p-1.5 text-ink-400 hover:bg-ink-850 hover:text-ink-100 cursor-pointer">
              <PanelRightOpen className="size-4" />
            </button>
          </div>
        ) : (
        <div className="flex w-[340px] shrink-0 flex-col border-l border-ink-700 bg-ink-900">
          {/* 操作栏:面板折叠 + 进群申请/解散 */}
          <div className="flex h-11 shrink-0 items-center gap-1 border-b border-ink-700 px-3">
            <span className="text-xs font-medium text-ink-200">{t("contacts.group_detail")}</span>
            <div className="flex-1" />
            {isListManager && listRequests.filter((x) => x.status === "pending").length > 0 && (
              <button onClick={() => void openJoinRequests()} title={t("contacts.join_requests")}
                className="flex items-center gap-1 text-[10px] text-accent-400 hover:text-accent-300 cursor-pointer">
                <UserPlus className="size-3" />{listRequests.filter((x) => x.status === "pending").length}
              </button>
            )}
            <button onClick={() => setPanelCollapsed(true)} title={t("contacts.panel_collapse")}
              className="rounded-lg p-1 text-ink-400 hover:bg-ink-850 hover:text-ink-100 cursor-pointer">
              <PanelRightClose className="size-4" />
            </button>
          </div>
          {/* 群头像 + 名称/地址 + 角色徽标 */}
          <div className="flex flex-col items-center gap-2 py-5">
            <GroupAvatar listId={selList.id} members={listMembers} name={selList.name || selList.address} size={56} />
            <div className="text-[16px] font-semibold text-ink-100">{selList.note || selList.nickname || selList.name || selList.address}</div>
            <div className="text-xs text-ink-400">{selList.address}</div>
            <div className="flex items-center gap-1.5">
              <span className={cn("rounded-full px-2 py-0.5 text-[10px] font-medium", isListOwner ? "bg-accent-500/15 text-accent-400" : myMemberRole === "admin" ? "bg-ink-800 text-ink-300" : "bg-ink-800 text-ink-300")}>
                {isListOwner ? t("contacts.owner_role") : myMemberRole === "admin" ? t("contacts.admin_role") : t("contacts.member_role")}
              </span>
              <span className="rounded-full bg-ink-800 px-2 py-0.5 text-[10px] text-ink-300">
                {t("contacts.member_count").replace("{n}", String(listMembers.length))}
              </span>
            </div>
          </div>

          <div className="flex-1 space-y-5 overflow-y-auto px-4 pb-5">
            {/* 群公告(群主可编辑) */}
            <div>
              <div className="mb-1.5 flex items-center gap-1 text-[11px] font-medium text-ink-400">
                <Megaphone className="size-3" />{t("contacts.announcement")}
                {isListManager && (
                  <button onClick={() => setMetaEdit({ name: selList.name, announcement: selList.announcement })}
                    className="ml-auto text-[10px] text-accent-400 hover:text-accent-300 cursor-pointer">{t("common.edit")}</button>
                )}
              </div>
              {selList.announcement ? (
                <div className="rounded-lg border border-ink-800 bg-ink-950 px-3 py-2 text-[11px] leading-relaxed text-ink-300 whitespace-pre-wrap">{selList.announcement}</div>
              ) : (
                <div className="rounded-lg border border-ink-800 py-3 text-center text-[11px] text-ink-500">
                  {isListOwner ? t("contacts.announcement_empty_owner") : t("contacts.announcement_empty")}
                </div>
              )}
            </div>

            {/* 群成员网格(上方区域;显示昵称受「显示群成员昵称」开关控制) */}
            <div>
              <div className="mb-1.5 text-[11px] font-medium text-ink-400">{t("contacts.group_members")}</div>
              {listBusy ? (
                <div className="py-4 text-center text-[11px] text-ink-500">{t("common.loading")}</div>
              ) : (
                <div className="grid grid-cols-4 gap-1.5">
                  {listMembers.map((m) => {
                    const shown = selList.show_nickname && m.nickname ? m.nickname : m.address;
                    return (
                      <div key={m.id} className="group relative flex flex-col items-center gap-1 rounded-lg p-1.5 hover:bg-ink-850">
                        <button onClick={() => setMemberDetail(m)} className="flex w-full flex-col items-center gap-1 cursor-pointer" title={m.address}>
                          <Avatar name={m.nickname || m.address} src={m.avatar} size={36} />
                          <div className="w-full truncate text-center text-[10px] leading-tight text-ink-300">{shown}</div>
                        </button>
                        {m.address === userEmail && (
                          <span className="absolute right-0.5 top-0.5 flex size-3.5 items-center justify-center rounded-full bg-accent-500 text-[8px] font-bold text-on-accent">{t("contacts.me")}</span>
                        )}
                        {isListOwner && m.address !== userEmail && m.role !== "owner" && (
                          <button onClick={() => setListConfirm({ title: t("contacts.member_remove_confirm"), message: t("common.confirm_delete"), fn: () => removeMember(m) })}
                            className="absolute right-0.5 top-0.5 hidden size-3.5 items-center justify-center rounded-full bg-danger text-on-accent group-hover:flex cursor-pointer" title={t("contacts.member_removed")}>
                            <X className="size-2.5" />
                          </button>
                        )}
                        {m.role === "owner" && (
                          <span className="text-[9px] text-accent-400">{t("contacts.owner_role")}</span>
                        )}
                        {m.role === "admin" && m.address !== userEmail && (
                          <span className="text-[9px] text-ink-400">{t("contacts.admin_role")}</span>
                        )}
                      </div>
                    );
                  })}
                  {/* 添加成员:群主/群员均可(选用户发邀请卡片邮件) */}
                  <button onClick={() => { setAddMemberAddr(""); setAddMemberOpen(true); }}
                    className="flex flex-col items-center gap-1 rounded-lg p-1.5 text-ink-400 hover:bg-ink-850 hover:text-ink-100 cursor-pointer">
                    <span className="flex size-9 items-center justify-center rounded-full border border-dashed border-ink-600"><Plus className="size-4" /></span>
                    <span className="w-full truncate text-center text-[10px]">{t("contacts.add_member")}</span>
                  </button>
                </div>
              )}
            </div>

            {/* 进群申请:开启入群审核时显示入口(群主/群管理员),点击打开申请列表弹窗 */}
            {isListManager && selList.join_approval_required && (
              <div className="space-y-0.5 rounded-lg border border-ink-800">
                <GroupRow icon={<UserCheck className="size-3.5" />} label={t("contacts.join_requests_menu")}
                  value={listRequests.filter((x) => x.status === "pending").length > 0
                    ? t("contacts.pending_requests").replace("{n}", String(listRequests.filter((x) => x.status === "pending").length))
                    : t("contacts.no_join_requests")}
                  onClick={() => void openJoinRequests()} />
              </div>
            )}

            {/* 群聊设置(对标微信群聊) */}
            <div className="space-y-0.5 rounded-lg border border-ink-800">
              {canEditName && (
                <GroupRow icon={<Pencil className="size-3.5" />} label={t("contacts.edit_group_name")}
                  value={selList.name || selList.address}
                  onClick={() => setMetaEdit({ name: selList.name, announcement: selList.announcement })} />
              )}
              {isListManager && (
                <GroupRow icon={<Settings2 className="size-3.5" />} label={t("contacts.group_manage_panel")}
                  onClick={() => {
                    setTransferMemberId(null);
                    setAdminSet(new Set(listMembers.filter((m) => m.role === "admin").map((m) => m.id)));
                    setManageOpen(true);
                  }} />
              )}
              <GroupRow icon={<MessageCircle className="size-3.5" />} label={t("contacts.note_label")}
                value={selList.note || t("contacts.note_placeholder")}
                onClick={() => setNoteEdit({ note: selList.note ?? "", nickname: selList.nickname ?? "" })} />
              <GroupRow icon={<AtSign className="size-3.5" />} label={t("contacts.my_nickname")}
                value={selList.nickname || t("contacts.nickname_placeholder")}
                onClick={() => setNoteEdit({ note: selList.note ?? "", nickname: selList.nickname ?? "" })} />
              <GroupRow icon={<Search className="size-3.5" />} label={t("contacts.search_history")}
                onClick={() => { setChatSearch(""); setChatSearchTab("all"); setChatSearchResults(chatMails); setChatSearchOpen(true); }} />
              <GroupSwitch icon={selList.mute ? <BellOff className="size-3.5" /> : <BellRing className="size-3.5" />}
                label={t("contacts.mute")} checked={!!selList.mute}
                onChange={(v) => void saveListSettings({ mute: v })} />
              <GroupSwitch icon={selList.pinned ? <Pin className="size-3.5" /> : <PinOff className="size-3.5" />}
                label={t("contacts.pin_chat")} checked={!!selList.pinned}
                onChange={(v) => void saveListSettings({ pinned: v })} />
              <GroupSwitch icon={<Users className="size-3.5" />}
                label={t("contacts.show_member_nickname")} checked={!!selList.show_nickname}
                onChange={(v) => void saveListSettings({ show_nickname: v })} />
            </div>

            {/* 聊天记录与群聊管理 */}
            <div className="space-y-0.5 rounded-lg border border-ink-800">
              <GroupRow icon={<Eraser className="size-3.5" />} label={t("contacts.clear_chat")} danger
                onClick={() => setListConfirm({ title: t("contacts.clear_chat"), message: t("contacts.clear_chat_confirm"), fn: clearChat })} />
              <GroupRow icon={<Trash2 className="size-3.5" />} label={isListOwner ? t("contacts.delete_group_chat") : t("contacts.delete_group_chat")} danger
                onClick={() => setListConfirm({
                  title: t("contacts.delete_group_chat"),
                  message: isListOwner ? t("contacts.delete_chat_owner_confirm") : t("contacts.delete_chat_member_confirm"),
                  fn: deleteChat,
                })} />
            </div>
          </div>
        </div>
        )
      )}

      {chatSearchOpen && selList && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/60 p-4" onClick={() => setChatSearchOpen(false)}>
          <div role="dialog" aria-modal="true" aria-label={t("contacts.search_history")} className="flex h-[min(680px,86vh)] w-[min(760px,94vw)] flex-col overflow-hidden rounded-lg border border-ink-700 bg-ink-900" onClick={(e) => e.stopPropagation()}>
            <div className="flex h-12 shrink-0 items-center gap-3 border-b border-ink-700 px-4">
              <GroupAvatar listId={selList.id} members={listMembers} name={selList.name || selList.address} size={28} />
              <div className="min-w-0 flex-1 truncate text-sm font-medium text-ink-100">{t("contacts.search_history")} · {selList.note || selList.name || selList.address}</div>
              <button onClick={() => setChatSearchOpen(false)} title={t("common.close")} className="rounded-lg p-1.5 text-ink-400 hover:bg-ink-800 hover:text-ink-100 cursor-pointer"><X className="size-4" /></button>
            </div>
            <div className="border-b border-ink-700 px-4 py-3">
              <div className="relative">
                <Search className="absolute left-3 top-1/2 size-4 -translate-y-1/2 text-ink-400" />
                <Input autoFocus value={chatSearch} onChange={(e) => setChatSearch(e.target.value)} placeholder={t("contacts.search_history_placeholder")} className="pl-9" />
              </div>
              <div className="mt-3 flex gap-1 overflow-x-auto">
                {([
                  ["all", Search, t("contacts.search_all")],
                  ["files", FileText, t("contacts.search_files")],
                  ["media", Image, t("contacts.search_media")],
                  ["links", Link, t("contacts.search_links")],
                  ["dates", CalendarDays, t("contacts.search_dates")],
                  ["members", Users, t("contacts.search_members")],
                ] as const).map(([key, Icon, label]) => (
                  <button key={key} onClick={() => setChatSearchTab(key)} className={cn("inline-flex shrink-0 items-center gap-1.5 border-b-2 px-3 py-2 text-xs cursor-pointer", chatSearchTab === key ? "border-accent-500 text-ink-100" : "border-transparent text-ink-400 hover:text-ink-200")}>
                    <Icon className="size-3.5" />{label}
                  </button>
                ))}
              </div>
            </div>
            <div className="min-h-0 flex-1 overflow-y-auto">
              {chatSearchTab === "members" ? (
                <div className="divide-y divide-ink-800">
                  {listMembers.map((member) => (
                    <button key={member.id} onClick={() => { setChatSearch(member.address); setChatSearchTab("all"); }} className="flex w-full items-center gap-3 px-5 py-3 text-left hover:bg-ink-850 cursor-pointer">
                      <Avatar name={member.nickname || member.address} src={member.avatar} size={32} />
                      <span className="min-w-0"><span className="block truncate text-xs font-medium text-ink-100">{member.nickname || member.address.split("@")[0]}</span><span className="block truncate text-[11px] text-ink-400">{member.address}</span></span>
                    </button>
                  ))}
                </div>
              ) : chatSearchBusy ? (
                <div className="flex h-full items-center justify-center text-xs text-ink-500">{t("common.loading")}</div>
              ) : filteredChatSearchResults.length === 0 ? (
                <EmptyState icon={<Search className="size-9" />} title={t("contacts.chat_no_results")} />
              ) : (
                <div className="divide-y divide-ink-800">
                  {filteredChatSearchResults.map((mail) => {
                    const member = listMembers.find((item) => item.address.toLowerCase() === mail.from.toLowerCase());
                    return (
                      <button key={mail.id} onClick={() => { if (mail.id > 0) onOpenMail?.(mail.id); setChatSearchOpen(false); }} className="flex w-full gap-3 px-5 py-3 text-left hover:bg-ink-850 cursor-pointer">
                        <Avatar name={mail.from_name || mail.from} src={member?.avatar} size={32} />
                        <span className="min-w-0 flex-1"><span className="flex items-center gap-2"><span className="truncate text-xs font-medium text-ink-100">{mail.from_name || mail.from}</span><span className="ml-auto shrink-0 text-[10px] text-ink-500">{new Date(mail.date * 1000).toLocaleString()}</span></span><span className="mt-1 block line-clamp-2 whitespace-pre-wrap text-[11px] leading-5 text-ink-300">{mail.snippet || mail.subject}</span>{mail.files.length > 0 && <span className="mt-1 flex items-center gap-1 text-[10px] text-ink-400"><Paperclip className="size-3" />{mail.files.join(", ")}</span>}</span>
                      </button>
                    );
                  })}
                </div>
              )}
            </div>
          </div>
        </div>
      )}

      {/* ===== 新建分组弹窗 (对标参考图) ===== */}
      {newGroupOpen && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/50" onClick={() => setNewGroupOpen(false)}>
          <div className="w-[360px] rounded-xl bg-ink-900 border border-ink-700 p-6 shadow-2xl" onClick={(e) => e.stopPropagation()}>
            <div className="mb-6 text-[15px] font-semibold text-ink-100">{t("contacts.new_group")}</div>
            <div className="space-y-4">
              <div className="flex items-center gap-3">
                <label className="w-16 shrink-0 text-xs text-ink-300">{t("contacts.group_name_label")}</label>
                <Input value={newGroupName} onChange={(e) => setNewGroupName(e.target.value)} placeholder={t("contacts.group_name_placeholder")} className="flex-1 text-xs" />
              </div>
              <div className="flex items-center gap-3">
                <label className="w-16 shrink-0 text-xs text-ink-300">{t("contacts.owner_label")}</label>
                <div className="flex-1 truncate text-xs text-ink-200">{userEmail}</div>
              </div>
            </div>
            <div className="mt-6 flex justify-end gap-3">
              <Button variant="outline" size="sm" onClick={() => setNewGroupOpen(false)}>{t("common.cancel")}</Button>
              <Button size="sm" onClick={() => void createContactGroup()} disabled={!newGroupName.trim()}>{t("common.confirm")}</Button>
            </div>
          </div>
        </div>
      )}

      {/* ===== 创建邮件群弹窗 (对标邮箱大师) ===== */}
      {createListOpen && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/50" onClick={() => setCreateListOpen(false)}>
          <div className="w-[400px] rounded-xl border border-ink-700 bg-ink-900 p-6 shadow-2xl" onClick={(e) => e.stopPropagation()}>
            <div className="mb-5 text-[15px] font-semibold text-ink-100">{t("contacts.create_group")}</div>
            <div className="space-y-4">
              <div>
                <label className="mb-1.5 block text-xs font-medium text-ink-300">{t("contacts.group_addr")}</label>
                <Input value={newListAddr} onChange={(e) => setNewListAddr(e.target.value)} placeholder={t("contacts.group_addr_ph")} className="text-xs" />
                <div className="mt-1 text-[10px] text-ink-500">{t("contacts.group_addr_hint")}</div>
              </div>
              <div>
                <label className="mb-1.5 block text-xs font-medium text-ink-300">{t("contacts.group_name")}</label>
                <Input value={newListName} onChange={(e) => setNewListName(e.target.value)} placeholder={t("contacts.mail_group_name_ph")} className="text-xs" />
              </div>
              <div>
                <label className="mb-1.5 block text-xs font-medium text-ink-300">{t("contacts.group_belongs")}</label>
                <select
                  value={newListGroup}
                  onChange={(e) => setNewListGroup(e.target.value)}
                  className="w-full rounded-lg border border-ink-700 bg-ink-950 px-2.5 py-2 text-xs text-ink-100 outline-none focus:border-accent-500 cursor-pointer"
                >
                  <option value="">{t("contacts.group_none")}</option>
                  {groups.map((g) => (
                    <option key={g.id} value={g.name}>{g.name}</option>
                  ))}
                </select>
                <div className="mt-1 text-[10px] text-ink-500">{t("contacts.ph_group")}</div>
              </div>
            </div>
            <div className="mt-6 flex justify-end gap-3">
              <Button variant="outline" size="sm" onClick={() => setCreateListOpen(false)}>{t("common.cancel")}</Button>
              <Button size="sm" onClick={() => void createMailList()}>{t("common.confirm")}</Button>
            </div>
          </div>
        </div>
      )}

      {/* ===== 加入邮件群弹窗 (对标邮箱大师) ===== */}
      {joinListOpen && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/50" onClick={() => setJoinListOpen(false)}>
          <div className="w-[400px] rounded-xl border border-ink-700 bg-ink-900 p-6 shadow-2xl" onClick={(e) => e.stopPropagation()}>
            <div className="mb-5 text-[15px] font-semibold text-ink-100">{t("contacts.join_group")}</div>
            <div className="space-y-4">
              <div className="flex items-center gap-3">
                <label className="w-16 shrink-0 text-xs text-ink-300">{t("contacts.join_addr")}</label>
                <Input value={joinAddr} onChange={(e) => setJoinAddr(e.target.value)} placeholder={t("contacts.group_addr_ph")} className="flex-1 text-xs" />
              </div>
              <div className="flex items-center gap-3">
                <label className="w-16 shrink-0 text-xs text-ink-300">{t("contacts.my_email")}</label>
                <Input value={joinEmail} onChange={(e) => setJoinEmail(e.target.value)} className="flex-1 text-xs" />
              </div>
              <div className="flex items-center gap-3">
                <label className="w-16 shrink-0 text-xs text-ink-300">{t("contacts.my_name")}</label>
                <Input value={joinName} onChange={(e) => setJoinName(e.target.value)} className="flex-1 text-xs" />
              </div>
              <div className="flex items-center gap-3">
                <label className="w-16 shrink-0 text-xs text-ink-300">{t("contacts.join_reason")}</label>
                <Input value={joinReason} onChange={(e) => setJoinReason(e.target.value)} placeholder={t("contacts.join_reason_ph")} className="flex-1 text-xs" />
              </div>
            </div>
            <div className="mt-6 flex justify-end gap-3">
              <Button variant="outline" size="sm" onClick={() => setJoinListOpen(false)}>{t("common.cancel")}</Button>
              <Button size="sm" onClick={() => void joinMailList()} disabled={!joinAddr.trim() || !joinEmail.trim()}>{t("common.confirm")}</Button>
            </div>
          </div>
        </div>
      )}

      {/* ===== 编辑群名+群公告弹窗 (群名按开关权限;公告仅群主/群管理员) ===== */}
      {metaEdit && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/50" onClick={() => setMetaEdit(null)}>
          <div className="w-[400px] rounded-xl border border-ink-700 bg-ink-900 p-6 shadow-2xl" onClick={(e) => e.stopPropagation()}>
            <div className="mb-5 text-[15px] font-semibold text-ink-100">{isListManager ? t("contacts.edit_group_meta") : t("contacts.edit_group_name")}</div>
            <div className="space-y-4">
              <div>
                <label className="mb-1.5 block text-xs font-medium text-ink-300">{t("contacts.group_name")}</label>
                <Input value={metaEdit.name} onChange={(e) => setMetaEdit({ ...metaEdit, name: e.target.value })} className="text-xs" />
              </div>
              {isListManager && (
                <div>
                  <label className="mb-1.5 block text-xs font-medium text-ink-300">{t("contacts.announcement")}</label>
                  <textarea value={metaEdit.announcement} onChange={(e) => setMetaEdit({ ...metaEdit, announcement: e.target.value })}
                    rows={4} placeholder={t("contacts.announcement_ph")}
                    className="w-full rounded-lg border border-ink-700 bg-ink-950 px-3 py-2 text-[13px] text-ink-100 outline-none focus:border-accent-500" />
                </div>
              )}
            </div>
            <div className="mt-6 flex justify-end gap-3">
              <Button variant="outline" size="sm" onClick={() => setMetaEdit(null)}>{t("common.cancel")}</Button>
              <Button size="sm" onClick={() => void saveListMeta()} disabled={!metaEdit.name.trim()}>{t("common.save")}</Button>
            </div>
          </div>
        </div>
      )}

      {/* ===== 群管理面板 (群主转让/群管理员/改名权限/进群审核/进群申请) ===== */}
      {manageOpen && selList && (
        <SlidePanel title={t("contacts.group_manage_panel")} onClose={() => setManageOpen(false)} width={400}>
          <div className="space-y-5 px-4 py-3">
            {/* 群主管理权转让(仅群主,选择群内单个成员) */}
            {isListOwner && (
              <div>
                <div className="mb-2 flex items-center gap-1.5 text-xs font-medium text-ink-200">
                  <Crown className="size-3.5 text-accent-400" />{t("contacts.transfer_owner")}
                </div>
                <div className="mb-2 text-[11px] text-ink-500">{t("contacts.transfer_owner_hint")}</div>
                <div className="max-h-48 space-y-1 overflow-y-auto rounded-lg border border-ink-800 p-1.5">
                  {listMembers.filter((m) => m.address.toLowerCase() !== userEmail.toLowerCase() && m.role !== "owner").map((m) => (
                    <button key={m.id} onClick={() => setTransferMemberId(m.id)}
                      className={cn("flex w-full items-center gap-2 rounded-lg px-2.5 py-1.5 text-left text-xs cursor-pointer hover:bg-ink-850",
                        transferMemberId === m.id ? "bg-ink-800 text-ink-100" : "text-ink-300")}>
                      <span className={cn("flex size-4 shrink-0 items-center justify-center rounded-full border", transferMemberId === m.id ? "border-accent-500 bg-accent-500 text-on-accent" : "border-ink-600 text-transparent")}>
                        <Check className="size-3" />
                      </span>
                      <Avatar name={m.nickname || m.address} src={m.avatar} size={22} />
                      <span className="min-w-0 flex-1 truncate">{m.nickname || m.address}</span>
                    </button>
                  ))}
                </div>
                <div className="mt-2 flex justify-end">
                  <Button size="sm" disabled={transferMemberId === null} onClick={() => setListConfirm({ title: t("contacts.transfer_owner_confirm"), message: t("common.confirm_delete"), fn: transferOwner })}>
                    {t("contacts.transfer_owner_action")}
                  </Button>
                </div>
              </div>
            )}

            {/* 群管理员(仅群主,可多选绑定群内成员) */}
            {isListOwner && (
              <div>
                <div className="mb-2 flex items-center gap-1.5 text-xs font-medium text-ink-200">
                  <UserCheck className="size-3.5 text-accent-400" />{t("contacts.group_admins")}
                </div>
                <div className="mb-2 text-[11px] text-ink-500">{t("contacts.group_admins_hint")}</div>
                <div className="max-h-56 space-y-1 overflow-y-auto rounded-lg border border-ink-800 p-1.5">
                  {listMembers.filter((m) => m.address.toLowerCase() !== userEmail.toLowerCase() && m.role !== "owner").map((m) => {
                    const checked = adminSet.has(m.id);
                    return (
                      <button key={m.id} onClick={() => setAdminSet((prev) => { const n = new Set(prev); if (n.has(m.id)) n.delete(m.id); else n.add(m.id); return n; })}
                        className="flex w-full items-center gap-2 rounded-lg px-2.5 py-1.5 text-left text-xs text-ink-300 cursor-pointer hover:bg-ink-850">
                        <span className={cn("flex size-4 shrink-0 items-center justify-center rounded border", checked ? "border-accent-500 bg-accent-500 text-on-accent" : "border-ink-600 text-transparent")}>
                          <Check className="size-3" />
                        </span>
                        <Avatar name={m.nickname || m.address} src={m.avatar} size={22} />
                        <span className="min-w-0 flex-1 truncate">{m.nickname || m.address}</span>
                        {m.role === "admin" && <span className="shrink-0 text-[10px] text-accent-400">{t("contacts.admin_role")}</span>}
                      </button>
                    );
                  })}
                </div>
                <div className="mt-2 flex justify-end">
                  <Button size="sm" onClick={() => void saveAdmins()}>{t("common.save")}</Button>
                </div>
              </div>
            )}

            {/* 群聊名称权限开关(仅群主可改;群管理员只读展示) */}
            {isListOwner && (
              <div className="rounded-lg border border-ink-800 px-3 py-2.5">
                <GroupSwitch icon={<Pencil className="size-3.5" />} label={t("contacts.rename_only_managers")}
                  checked={!!selList.rename_by_manager_only}
                  onChange={(v) => void patchListPolicy({ rename_by_manager_only: v })} />
              </div>
            )}

            {/* 进群审批开关(群主/群管理员均可操作) */}
            <div className="rounded-lg border border-ink-800 px-3 py-2.5">
              <GroupSwitch icon={<UserPlus className="size-3.5" />} label={t("contacts.join_approval")}
                checked={!!selList.join_approval_required}
                onChange={(v) => void patchListPolicy({ join_approval_required: v })} />
            </div>

            {/* 进群申请(开启审批时显示;群主/群管理员可审批) */}
            {selList.join_approval_required && (
              <div>
                <GroupRow icon={<UserCheck className="size-3.5" />} label={t("contacts.join_requests_menu")}
                  value={listRequests.filter((x) => x.status === "pending").length > 0
                    ? t("contacts.pending_requests").replace("{n}", String(listRequests.filter((x) => x.status === "pending").length))
                    : t("contacts.no_join_requests")}
                  onClick={() => void openJoinRequests()} />
              </div>
            )}
          </div>
        </SlidePanel>
      )}

      {/* ===== 进群申请列表弹窗 (群主/群管理员审批) ===== */}
      {joinRequestsOpen && selList && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/60 p-4" onClick={() => setJoinRequestsOpen(false)}>
          <div role="dialog" aria-modal="true" aria-label={t("contacts.join_requests_menu")} className="flex h-[min(560px,84vh)] w-[min(560px,94vw)] flex-col overflow-hidden rounded-lg border border-ink-700 bg-ink-900" onClick={(e) => e.stopPropagation()}>
            <div className="flex h-12 shrink-0 items-center gap-3 border-b border-ink-700 px-4">
              <span className="flex items-center gap-2 text-sm font-medium text-ink-100"><UserPlus className="size-4 text-accent-400" />{t("contacts.join_requests_menu")}</span>
              <div className="min-w-0 flex-1 truncate text-xs text-ink-400">{selList.note || selList.name || selList.address}</div>
              <button onClick={() => setJoinRequestsOpen(false)} title={t("common.close")} className="rounded-lg p-1.5 text-ink-400 hover:bg-ink-800 hover:text-ink-100 cursor-pointer"><X className="size-4" /></button>
            </div>
            <div className="min-h-0 flex-1 overflow-y-auto p-3">
              {listRequests.length === 0 ? (
                <div className="flex h-full items-center justify-center"><EmptyState icon={<UserPlus className="size-9" />} title={t("contacts.no_join_requests")} /></div>
              ) : (
                <div className="space-y-1.5">
                  {listRequests.map((req) => (
                    <div key={req.id} className="rounded-lg border border-ink-700 bg-ink-900 p-2.5">
                      <div className="flex items-center gap-2">
                        <Avatar name={req.name || req.email} size={30} />
                        <div className="min-w-0 flex-1">
                          <div className="truncate text-xs font-medium text-ink-100">{req.name || req.email}</div>
                          <div className="truncate text-[10px] text-ink-400">{req.email}</div>
                        </div>
                        <div className="flex shrink-0 gap-1">
                          <button onClick={() => void reviewRequest(req, true)} title={t("contacts.approve")}
                            className="rounded p-1 text-accent-400 hover:bg-ink-800 cursor-pointer"><UserCheck className="size-3.5" /></button>
                          <button onClick={() => void reviewRequest(req, false)} title={t("contacts.reject")}
                            className="rounded p-1 text-danger hover:bg-ink-800 cursor-pointer"><UserX className="size-3.5" /></button>
                        </div>
                      </div>
                      {req.reason && (
                        <div className="mt-1.5 rounded bg-ink-950 px-2 py-1 text-[11px] text-ink-300">{req.reason}</div>
                      )}
                    </div>
                  ))}
                </div>
              )}
            </div>
          </div>
        </div>
      )}

      {/* ===== 编辑备注+本群昵称弹窗 (仅自己可见) ===== */}
      {noteEdit && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/50" onClick={() => setNoteEdit(null)}>
          <div className="w-[400px] rounded-xl border border-ink-700 bg-ink-900 p-6 shadow-2xl" onClick={(e) => e.stopPropagation()}>
            <div className="mb-5 text-[15px] font-semibold text-ink-100">{t("contacts.note_nickname")}</div>
            <div className="space-y-4">
              <div>
                <label className="mb-1.5 block text-xs font-medium text-ink-300">{t("contacts.note_label")} <span className="text-ink-500">({t("contacts.self_only")})</span></label>
                <Input value={noteEdit.note} onChange={(e) => setNoteEdit({ ...noteEdit, note: e.target.value })} placeholder={t("contacts.note_placeholder")} className="text-xs" />
              </div>
              <div>
                <label className="mb-1.5 block text-xs font-medium text-ink-300">{t("contacts.my_nickname")}</label>
                <Input value={noteEdit.nickname} onChange={(e) => setNoteEdit({ ...noteEdit, nickname: e.target.value })} placeholder={t("contacts.nickname_placeholder")} className="text-xs" />
              </div>
            </div>
            <div className="mt-6 flex justify-end gap-3">
              <Button variant="outline" size="sm" onClick={() => setNoteEdit(null)}>{t("common.cancel")}</Button>
              <Button size="sm" onClick={() => void saveListNote()}>{t("common.save")}</Button>
            </div>
          </div>
        </div>
      )}

      {/* ===== 添加成员弹窗 (群主/群员均可,发送邀请卡片邮件) ===== */}
      {addMemberOpen && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/50" onClick={() => setAddMemberOpen(false)}>
          <div className="w-[400px] rounded-xl border border-ink-700 bg-ink-900 p-6 shadow-2xl" onClick={(e) => e.stopPropagation()}>
            <div className="mb-5 text-[15px] font-semibold text-ink-100">{t("contacts.add_member")}</div>
            <div>
              <label className="mb-1.5 block text-xs font-medium text-ink-300">{t("contacts.member_addr")}</label>
              <div className="relative">
                <Input value={addMemberAddr} onChange={(e) => { setAddMemberAddr(e.target.value); setAddMemberActive(0); }} placeholder={t("contacts.member_addr_at_ph")}
                  onKeyDown={(e) => {
                    if (addMemberSugs.length > 0) {
                      if (e.key === "ArrowDown") { e.preventDefault(); setAddMemberActive((i) => (i + 1) % addMemberSugs.length); return; }
                      if (e.key === "ArrowUp") { e.preventDefault(); setAddMemberActive((i) => (i - 1 + addMemberSugs.length) % addMemberSugs.length); return; }
                      if (e.key === "Enter") {
                        e.preventDefault();
                        const sug = addMemberSugs[Math.min(addMemberActive, addMemberSugs.length - 1)] ?? addMemberSugs[0];
                        setAddMemberAddr(addMemberAddr.replace(/@[^\s@]*$/, sug.email));
                        setAddMemberSugs([]);
                        return;
                      }
                    }
                    if (e.key === "Enter") { e.preventDefault(); void addMember(); }
                  }} className="text-xs" />
                {addMemberSugs.length > 0 && (
                  <div className="absolute left-0 top-full z-20 mt-1 max-h-48 w-full overflow-y-auto rounded-lg border border-ink-700 bg-ink-900 py-1 shadow-lg">
                    {addMemberSugs.map((sug, index) => (
                      <button key={sug.email} onMouseDown={(e) => { e.preventDefault(); setAddMemberAddr(addMemberAddr.replace(/@[^\s@]*$/, sug.email)); setAddMemberSugs([]); }}
                        onMouseEnter={() => setAddMemberActive(index)}
                        className={cn("flex w-full items-center gap-2 px-3 py-1.5 text-left text-xs cursor-pointer", index === addMemberActive ? "bg-ink-800 text-ink-100" : "text-ink-200 hover:bg-ink-850")}>
                        <Avatar name={sug.name || sug.email} size={22} />
                        <span className="min-w-0"><span className="block truncate text-ink-100">{sug.name || sug.email.split("@")[0]}</span><span className="block truncate text-[10px] text-ink-400">{sug.email}</span></span>
                      </button>
                    ))}
                  </div>
                )}
              </div>
              <div className="mt-1 text-[10px] text-ink-500">{t("contacts.add_member_hint")}</div>
            </div>
            <div className="mt-6 flex justify-end gap-3">
              <Button variant="outline" size="sm" onClick={() => setAddMemberOpen(false)}>{t("common.cancel")}</Button>
              <Button size="sm" onClick={() => void addMember()} disabled={!addMemberAddr.trim()}>{t("common.confirm")}</Button>
            </div>
          </div>
        </div>
      )}

      {/* ===== 成员详情弹窗(点击群成员头像:信息 + 发送消息) ===== */}
      {memberDetail && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/50" onClick={() => setMemberDetail(null)}>
          <div className="w-[340px] rounded-xl border border-ink-700 bg-ink-900 p-6 shadow-2xl" onClick={(e) => e.stopPropagation()}>
            <div className="mb-4 flex items-center justify-between">
              <span className="text-[15px] font-semibold text-ink-100">{t("contacts.member_detail")}</span>
              <button onClick={() => setMemberDetail(null)} className="rounded p-1 text-ink-400 hover:text-ink-100 cursor-pointer"><X className="size-4" /></button>
            </div>
            <div className="flex flex-col items-center gap-2 py-3">
              <Avatar name={memberDetail.nickname || memberDetail.address} src={memberDetail.avatar} size={64} />
              <div className="text-[15px] font-semibold text-ink-100">{memberDetail.nickname || memberDetail.address.split("@")[0]}</div>
              <div className="text-xs text-ink-400">{memberDetail.address}</div>
              <span className={cn("rounded-full px-2 py-0.5 text-[10px] font-medium", memberDetail.role === "owner" ? "bg-accent-500/15 text-accent-400" : "bg-ink-800 text-ink-300")}>
                {memberDetail.role === "owner" ? t("contacts.owner_role") : memberDetail.role === "admin" ? t("contacts.admin_role") : t("contacts.member_role")}
              </span>
            </div>
            {onCompose && (
              <div className="mt-3 flex justify-center border-t border-ink-800 pt-4">
                <button onClick={() => { const addr = memberDetail.address; setMemberDetail(null); onCompose(addr); }}
                  className="flex flex-col items-center gap-1 cursor-pointer">
                  <span className="flex size-10 items-center justify-center rounded-full bg-accent-500 text-on-accent"><MessageSquare className="size-4" /></span>
                  <span className="text-[10px] text-ink-300">{t("contacts.chat_send")}</span>
                </button>
              </div>
            )}
          </div>
        </div>
      )}

      {/* ===== 往来邮件弹窗 (对标邮箱大师) ===== */}
      {corrOpen && selContact && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/50" onClick={() => setCorrOpen(false)}>
          <div className="flex h-[480px] w-[560px] flex-col rounded-xl border border-ink-700 bg-ink-900 shadow-2xl" onClick={(e) => e.stopPropagation()}>
            {/* 标题栏 */}
            <div className="flex h-11 shrink-0 items-center justify-between border-b border-ink-700 px-4">
              <span className="text-[13px] font-semibold text-ink-100">
                {t("contacts.corr_title")?.replace("{email}", selContact.email) || `与 ${selContact.email} 的往来邮件`}
              </span>
              <button onClick={() => setCorrOpen(false)} className="rounded p-1 text-ink-400 hover:text-ink-100 cursor-pointer"><X className="size-4" /></button>
            </div>
            {/* 标签页: 全部 / 我收到的 / 我发出的 */}
            <div className="flex shrink-0 gap-0 border-b border-ink-700 px-4">
              {(["all", "received", "sent"] as const).map((tab) => (
                <button key={tab} onClick={() => setCorrTab(tab)}
                  className={cn("px-4 py-2 text-xs transition-colors cursor-pointer border-b-2",
                    corrTab === tab ? "border-accent-500 font-medium text-ink-100" : "border-transparent text-ink-400 hover:text-ink-200")}>
                  {tab === "all" ? (t("contacts.corr_all") || "全部邮件") : tab === "received" ? (t("contacts.corr_received") || "我收到的") : (t("contacts.corr_sent") || "我发出的")}
                </button>
              ))}
            </div>
            {/* 邮件列表 */}
            <div className="flex-1 overflow-y-auto">
              {corrLoading ? (
                <div className="flex h-full items-center justify-center text-xs text-ink-500">{t("common.loading") || "加载中..."}</div>
              ) : (() => {
                const filtered = corrTab === "all" ? corrMails : corrMails.filter((m) => corrTab === "received" ? m.folder === "inbox" : m.folder === "sent");
                if (filtered.length === 0) return <div className="flex h-full items-center justify-center text-xs text-ink-500">{t("contacts.corr_empty") || "暂无往来邮件"}</div>;
                return (
                  <div className="divide-y divide-ink-800">
                    {filtered.map((m) => (
                      <div key={m.id} onClick={() => { setCorrOpen(false); onOpenMail?.(m.id); }} className="flex items-center gap-3 px-4 py-3 hover:bg-ink-850 cursor-pointer">
                        <Avatar name={m.from_name || m.from_addr} size={28} />
                        <div className="min-w-0 flex-1">
                          <div className="flex items-center gap-2">
                            <span className="truncate text-xs font-medium text-ink-200">{m.from_name || m.from_addr}</span>
                            <span className="shrink-0 text-[10px] text-ink-500">{m.date ? new Date(m.date).toLocaleDateString() : ""}</span>
                          </div>
                          <div className="truncate text-xs text-ink-300">{m.subject || "(" + (t("contacts.no_subject") || "无主题") + ")"}</div>
                          {m.snippet && <div className="truncate text-[11px] text-ink-500">{m.snippet}</div>}
                        </div>
                        {m.unread && <span className="size-2 shrink-0 rounded-full bg-accent-500" />}
                      </div>
                    ))}
                  </div>
                );
              })()}
            </div>
            {/* 底部提示 */}
            <div className="flex h-8 shrink-0 items-center justify-center border-t border-ink-700 text-[11px] text-ink-500">
              {corrTab === "all" ? corrMails.length : corrMails.filter((m) => corrTab === "received" ? m.folder === "inbox" : m.folder === "sent").length} {t("contacts.corr_count_unit") || "封"}
            </div>
          </div>
        </div>
      )}

      {/* ===== 编辑联系人面板 ===== */}
      {panelOpen && (
        <SlidePanel title={editing ? t("contacts.edit_title") : t("contacts.add")} onClose={() => { setPanelOpen(false); setSelId(null); }}
          footer={
            <div className="flex justify-end gap-2">
              <Button variant="outline" size="sm" onClick={() => { setPanelOpen(false); setSelId(null); }}>{t("contacts.cancel")}</Button>
              <Button size="sm" onClick={save} disabled={!email.trim()}>{t("contacts.save")}</Button>
            </div>
          }>
          <div className="space-y-3">
            <div><label className="mb-1.5 block text-xs font-medium text-ink-300">{t("contacts.name_ph")}</label><Input value={name} onChange={(e) => setName(e.target.value)} /></div>
            <div><label className="mb-1.5 block text-xs font-medium text-ink-300">{t("contacts.email_ph")}</label><Input type="email" value={email} onChange={(e) => setEmail(e.target.value)} /></div>
            <div><label className="mb-1.5 block text-xs font-medium text-ink-300">{t("contacts.phone_ph")}</label><Input value={phone} onChange={(e) => setPhone(e.target.value)} /></div>
            <div><label className="mb-1.5 block text-xs font-medium text-ink-300">{t("contacts.company_ph")}</label><Input value={company} onChange={(e) => setCompany(e.target.value)} /></div>
            <div><label className="mb-1.5 block text-xs font-medium text-ink-300">{t("contacts.note_ph")}</label>
              <textarea value={note} onChange={(e) => setNote(e.target.value)} rows={3} className="w-full rounded-lg border border-ink-700 bg-ink-950 px-3 py-2 text-[13px] text-ink-100 outline-none focus:border-accent-500" />
            </div>
            <div><label className="mb-1.5 block text-xs font-medium text-ink-300">{t("contacts.birthday_ph")}</label><Input type="date" value={birthday} onChange={(e) => setBirthday(e.target.value)} className="text-xs" /></div>
            {groups.length > 0 && (
              <div>
                <label className="mb-1.5 block text-xs font-medium text-ink-300">{t("contacts.assign_group")}</label>
                <div className="space-y-1">
                  {groups.map((g) => (
                    <button key={g.id} onClick={() => setEditGroups((prev) => { const n = new Set(prev); if (n.has(g.id)) n.delete(g.id); else n.add(g.id); return n; })}
                      className="flex w-full items-center gap-2 rounded-lg border border-ink-700 bg-ink-900 px-3 py-1.5 text-xs text-ink-200 hover:bg-ink-850 cursor-pointer">
                      <span className={cn("flex size-4 shrink-0 items-center justify-center rounded border", editGroups.has(g.id) ? "border-accent-500 bg-accent-500 text-on-accent" : "border-ink-600 text-transparent")}><Check className="size-3" /></span>
                      <span className="flex-1 truncate text-left">{g.name}</span>
                    </button>
                  ))}
                </div>
              </div>
            )}
          </div>
        </SlidePanel>
      )}

      {confirm && (
        <ConfirmModal title={`${t("contacts.delete")} ${confirm.name || confirm.email}?`} message={t("common.confirm_delete")} confirmLabel={t("common.confirm")} cancelLabel={t("common.cancel")}
          onConfirm={() => { api.del(`/contacts/${confirm.id}`).then(() => { if (selId === confirm.id) setSelId(null); return load(); }).catch(fail); }} onClose={() => setConfirm(null)} />
      )}
      {confirmBatch && (
        <ConfirmModal title={t("contacts.batch_delete")} message={t("common.confirm_delete")} confirmLabel={t("common.confirm")} cancelLabel={t("common.cancel")}
          onConfirm={() => void batchDelete()} onClose={() => setConfirmBatch(false)} />
      )}
      {listConfirm && (
        <ConfirmModal title={listConfirm.title} message={listConfirm.message} confirmLabel={t("common.confirm")} cancelLabel={t("common.cancel")}
          onConfirm={() => { listConfirm.fn().catch(fail); }} onClose={() => setListConfirm(null)} />
      )}
    </div>
  );
}

// 聊天消息文本:将 http(s) 链接渲染为可点击外链(其余文本原样保留)
function renderLinkedText(text: string, mine: boolean) {
  const parts = text.split(/(https?:\/\/[^\s<>"')\]]+)/g);
  if (parts.length === 1) return text;
  return parts.map((part, i) => (i % 2 === 1) ? (
    <a key={i} href={part} target="_blank" rel="noopener noreferrer" onClick={(e) => e.stopPropagation()}
      className={cn("break-all underline underline-offset-2", mine ? "text-on-accent" : "text-accent-400")}>{part}</a>
  ) : part);
}

// ---- 群头像:canvas 预合成 9 宫格图片,按成员签名缓存到 localStorage ----
// 成员变化(进群/退群/换头像)时签名变化自动重新生成;不用等主页实时计算,单头像→宫格过渡不突兀
const GROUP_AVATAR_KEY = "mawt.group-avatar.v1";
const GROUP_AVATAR_CANVAS = 108; // 合成画布固定尺寸,显示时由 CSS 缩放(小尺寸也清晰)

function avatarColorFor(name: string): string {
  let h = 0;
  for (let i = 0; i < name.length; i++) h = (h * 31 + name.charCodeAt(i)) % AVATAR_COLORS.length;
  return AVATAR_COLORS[h];
}

function groupSig(members: MailListMember[]): string {
  return members.slice(0, 9).map((m) => `${m.id}:${m.avatar ?? ""}:${m.nickname || m.address}`).join("|");
}

function readGroupAvatarCache(listId: number, sig: string): string | null {
  try {
    const raw = localStorage.getItem(`${GROUP_AVATAR_KEY}:${listId}`);
    if (!raw) return null;
    const rec = JSON.parse(raw) as { sig: string; data: string };
    return rec.sig === sig ? rec.data : null;
  } catch { return null; }
}

function writeGroupAvatarCache(listId: number, sig: string, data: string) {
  try { localStorage.setItem(`${GROUP_AVATAR_KEY}:${listId}`, JSON.stringify({ sig, data })); } catch { /* 容量不足静默,下次直接合成 */ }
}

// 异步加载成员头像(2s 超时兜底,失败返回 null 走首字母色块)
function loadAvatar(url: string): Promise<HTMLImageElement | null> {
  return new Promise((resolve) => {
    const img = new window.Image(); // 注意:Image 已被 lucide 图标遮蔽,须用 window.Image
    const timer = setTimeout(() => { img.onload = null; img.onerror = null; resolve(null); }, 2000);
    img.onload = () => { clearTimeout(timer); resolve(img); };
    img.onerror = () => { clearTimeout(timer); resolve(null); };
    img.src = url;
  });
}

async function buildGroupAvatar(members: MailListMember[], name: string): Promise<string> {
  const shown = members.slice(0, 9);
  const size = GROUP_AVATAR_CANVAS;
  const canvas = document.createElement("canvas");
  canvas.width = size;
  canvas.height = size;
  const ctx = canvas.getContext("2d");
  if (!ctx) return "";
  ctx.fillStyle = "#202020"; // 固定暗色底(与暗色主题 bg-ink-800 一致)
  ctx.fillRect(0, 0, size, size);
  if (shown.length === 0) {
    // 无成员:群名首字母色块(与单人头像取色一致)
    ctx.fillStyle = avatarColorFor(name);
    ctx.fillRect(0, 0, size, size);
    ctx.fillStyle = "#ffffff";
    ctx.font = `600 ${Math.floor(size * 0.42)}px sans-serif`;
    ctx.textAlign = "center";
    ctx.textBaseline = "middle";
    ctx.fillText((name || "?").charAt(0).toUpperCase(), size / 2, size / 2 + 1);
    return canvas.toDataURL("image/png");
  }
  const cols = shown.length === 1 ? 1 : shown.length <= 4 ? 2 : 3;
  const pad = Math.max(3, Math.floor(size * 0.03));
  const gap = Math.max(1, Math.floor(size * 0.015));
  const cell = Math.floor((size - pad * 2 - gap * (cols - 1)) / cols);
  const imgs = await Promise.all(shown.map((m) => (m.avatar ? loadAvatar(m.avatar) : Promise.resolve(null))));
  for (let i = 0; i < shown.length; i++) {
    const m = shown[i];
    const cx = pad + (i % cols) * (cell + gap);
    const cy = pad + Math.floor(i / cols) * (cell + gap);
    const r = Math.max(2, Math.floor(cell * 0.12)); // 圆角裁切,与 ui.Avatar 视觉一致
    ctx.save();
    ctx.beginPath();
    ctx.moveTo(cx + r, cy);
    ctx.arcTo(cx + cell, cy, cx + cell, cy + cell, r);
    ctx.arcTo(cx + cell, cy + cell, cx, cy + cell, r);
    ctx.arcTo(cx, cy + cell, cx, cy + cell - r, r);
    ctx.arcTo(cx, cy, cx + r, cy, r);
    ctx.closePath();
    ctx.clip();
    const img = imgs[i];
    if (img) {
      ctx.drawImage(img, cx, cy, cell, cell);
    } else {
      ctx.fillStyle = avatarColorFor(m.nickname || m.address);
      ctx.fillRect(cx, cy, cell, cell);
      ctx.fillStyle = "#ffffff";
      ctx.font = `600 ${Math.floor(cell * 0.42)}px sans-serif`;
      ctx.textAlign = "center";
      ctx.textBaseline = "middle";
      ctx.fillText((m.nickname || m.address || "?").charAt(0).toUpperCase(), cx + cell / 2, cy + cell / 2 + 1);
    }
    ctx.restore();
  }
  return canvas.toDataURL("image/png");
}

function GroupAvatar({ members, name, size, listId }: { members: MailListMember[]; name: string; size: number; listId?: number }) {
  const shown = useMemo(() => members.slice(0, 9), [members]);
  const sig = useMemo(() => groupSig(shown), [shown]);
  // 首次渲染直接读缓存,命中则无闪烁;listId 缺省(未选中场景)不缓存
  const [dataUrl, setDataUrl] = useState<string | null>(() =>
    listId != null ? readGroupAvatarCache(listId, sig) : null,
  );
  useEffect(() => {
    if (listId == null) return;
    const cached = readGroupAvatarCache(listId, sig);
    if (cached) { setDataUrl(cached); return; }
    let cancelled = false;
    buildGroupAvatar(shown, name).then((url) => {
      if (cancelled || !url) return;
      setDataUrl(url);
      writeGroupAvatarCache(listId, sig, url);
    });
    return () => { cancelled = true; };
  }, [listId, sig, name, shown]);
  if (dataUrl) {
    return (
      <img src={dataUrl} alt={name} data-testid="group-avatar-grid"
        className="shrink-0 rounded-lg object-cover"
        style={{ width: size, height: size }} />
    );
  }
  // 首帧兜底:缓存未命中且图片未合成完成前,仍用实时 grid 渲染(短暂过渡,不空白)
  if (shown.length === 0) return <Avatar name={name} size={size} />;
  const columns = shown.length === 1 ? "grid-cols-1" : shown.length <= 4 ? "grid-cols-2" : "grid-cols-3";
  const gap = size >= 40 ? 2 : 1;
  const padding = size >= 40 ? 4 : 2;
  const cellSize = Math.max(4, Math.floor((size - padding * 2 - gap * (shown.length === 1 ? 0 : shown.length <= 4 ? 1 : 2)) / (shown.length === 1 ? 1 : shown.length <= 4 ? 2 : 3)));
  return (
    <span data-testid="group-avatar-grid" className={cn("grid shrink-0 place-content-center overflow-hidden rounded-lg bg-ink-800", columns)} style={{ width: size, height: size, gap, padding }}>
      {shown.map((member) => <Avatar key={member.id} name={member.nickname || member.address} src={member.avatar} size={cellSize} />)}
    </span>
  );
}

/* ---- 详情面板字段行 ---- */
function DetailRow({ icon, label, value, placeholder, onChange, static: isStatic }: { icon: React.ReactNode; label: string; value: string; placeholder?: string; onChange?: () => void; static?: boolean }) {
  if (isStatic) {
    return (
      <div className="flex w-full items-center gap-3 border-b border-ink-800 py-3 px-1">
        <span className="text-ink-400">{icon}</span>
        <div className="min-w-0 flex-1">
          <div className="text-[11px] text-ink-500">{label}</div>
          <div className={cn("truncate text-xs", value ? "text-ink-200" : "text-ink-500")}>{value || placeholder || label}</div>
        </div>
      </div>
    );
  }
  return (
    <button onClick={onChange} className="flex w-full items-center gap-3 border-b border-ink-800 py-3 text-left cursor-pointer hover:bg-ink-850 transition-colors rounded px-1">
      <span className="text-ink-400">{icon}</span>
      <div className="min-w-0 flex-1">
        <div className="text-[11px] text-ink-500">{label}</div>
        <div className={cn("truncate text-xs", value ? "text-ink-200" : "text-ink-500")}>{value || placeholder || label}</div>
      </div>
    </button>
  );
}

/* ---- 群聊设置行(对标微信群聊设置面板) ---- */
function GroupRow({ icon, label, value, onClick, danger }: {
  icon: React.ReactNode; label: string; value?: string; onClick?: () => void; danger?: boolean;
}) {
  return (
    <button onClick={onClick} className="flex w-full items-center gap-2.5 px-3 py-2.5 text-left cursor-pointer hover:bg-ink-850 transition-colors rounded-lg">
      <span className={danger ? "text-danger" : "text-ink-400"}>{icon}</span>
      <span className={cn("min-w-0 flex-1 truncate text-xs", danger ? "text-danger" : "text-ink-200")}>{label}</span>
      {value !== undefined && <span className={cn("max-w-36 truncate text-[11px]", value ? "text-ink-400" : "text-ink-600")}>{value}</span>}
      {onClick && <ChevronRight className="size-3 shrink-0 text-ink-600" />}
    </button>
  );
}

function GroupSwitch({ icon, label, checked, onChange }: {
  icon: React.ReactNode; label: string; checked: boolean; onChange: (v: boolean) => void;
}) {
  return (
    <div className="flex w-full items-center gap-2.5 px-3 py-2.5">
      <span className="text-ink-400">{icon}</span>
      <span className="min-w-0 flex-1 truncate text-xs text-ink-200">{label}</span>
      <Switch checked={checked} onChange={onChange} />
    </div>
  );
}
