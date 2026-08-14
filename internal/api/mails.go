package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/mawtemail/mawtemail/internal/mailparse"
	"github.com/mawtemail/mawtemail/internal/storage"
	"github.com/mawtemail/mawtemail/internal/store"
)

// 合法文件夹名白名单(收件箱/已发送/垃圾箱/草稿/垃圾邮件/归档)。
var validFolders = map[string]bool{
	"inbox": true, "sent": true, "trash": true, "drafts": true, "spam": true, "archive": true,
}

// allSentFolder 与下列虚拟文件夹是只读视图:仅供列表查询,不可作为移动目标。
const (
	allSentFolder       = "all_sent"
	unreadFolder        = "unread"        // 收件箱未读
	starredFolder       = "starred"       // 跨文件夹星标
	recentFolder        = "recent"        // 近 7 天
	snoozedFolder       = "snoozed"       // 稍后处理(未到点的 snooze_until)
	subscriptionsFolder = "subscriptions" // 订阅邮件
	adsFolder           = "ads"           // 广告邮件
)

// virtualFolders 只读虚拟文件夹集合(列表查询白名单)。
var virtualFolders = map[string]bool{
	allSentFolder:       true,
	unreadFolder:        true,
	starredFolder:       true,
	recentFolder:        true,
	snoozedFolder:       true,
	subscriptionsFolder: true,
	adsFolder:           true,
}

// mailListView 是列表返回的邮件摘要。
type mailListView struct {
	ID                int64             `json:"id"`
	Folder            string            `json:"folder"`
	Subject           string            `json:"subject"`
	From              string            `json:"from"`
	FromName          string            `json:"from_name"`
	To                string            `json:"to"`
	Date              int64             `json:"date"` // Unix 秒
	Size              int64             `json:"size"`
	IsRead            bool              `json:"is_read"`
	Starred           bool              `json:"starred"`
	Pinned            bool              `json:"pinned"`
	Important         bool              `json:"important"`
	SnoozeUntil       int64             `json:"snooze_until,omitempty"` // Unix 秒;0=未设置
	Muted             bool              `json:"muted"`
	Labels            []store.MailLabel `json:"labels"`            // 邮件标签列表
	ReceiptRequested  bool              `json:"receipt_requested"` // 发件方请求已读回执
	ReceiptReceived   bool              `json:"receipt_received"`  // 已收到该邮件的回执
	InviteUID         string            `json:"invite_uid"`        // 会议邀请 UID(空=非邀请)
	InviteOrganizer   string            `json:"invite_organizer"`  // 邀请发起人
	Snippet           string            `json:"snippet"`
	Note              string            `json:"note"`
	MessageID         string            `json:"message_id"`
	ThreadID          int64             `json:"thread_id"`                     // 会话根邮件 id(无引用时等于自身)
	ThreadSize        int64             `json:"thread_size"`                   // 会话内邮件总数
	OutboxID          int64             `json:"outbox_id,omitempty"`           // 对应的待发队列任务 id(仅 sent 文件夹)
	OutboxStatus      string            `json:"outbox_status,omitempty"`       // pending/delivered/failed/cancelled(仅 sent 文件夹)
	ExternalAccountID int64             `json:"external_account_id,omitempty"` // 外部账号来源(0=本地账户,账户页签/分组用)
}

// mailDetailView 是详情返回的邮件(含正文与附件元数据)。
type mailDetailView struct {
	mailListView
	BodyText    string                 `json:"body_text"`
	HTMLBody    string                 `json:"html_body"`
	Raw         string                 `json:"raw"`
	Attachments []mailparse.Attachment `json:"attachments"`
}

// handleMailboxes 返回各文件夹未读数。
func (s *Server) handleMailboxes(w http.ResponseWriter, r *http.Request) {
	unread, err := s.store.MailboxUnread(r.Context(), currentUserID(r))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "查询未读数失败")
		return
	}
	// 每文件夹总数(账户页签封数统计);查询失败不阻断未读响应
	totals, _ := s.store.MailboxTotals(r.Context(), currentUserID(r))
	// 每文件夹占用空间;查询失败不阻断响应
	sizes, _ := s.store.MailboxSizes(r.Context(), currentUserID(r))
	// 最近查看虚拟视图总数(近 7 天非 trash/drafts,供侧栏展开计数)
	recentTotal, _ := s.store.MailboxRecentCount(r.Context(), currentUserID(r))
	// 订阅/广告邮件虚拟视图计数(仅主账号)
	subTotal, subUnread, _ := s.store.MailboxSubscriptionCount(r.Context(), currentUserID(r))
	adsTotal, adsUnread, _ := s.store.MailboxAdsCount(r.Context(), currentUserID(r))
	type box struct {
		Name      string `json:"name"`
		Unread    int64  `json:"unread"`
		Total     int64  `json:"total"`
		SizeBytes int64  `json:"size_bytes"`
	}
	out := []box{
		{Name: "inbox", Unread: unread["inbox"], Total: totals["inbox"], SizeBytes: sizes["inbox"]},
		{Name: "sent", Unread: 0, Total: totals["sent"], SizeBytes: sizes["sent"]},
		{Name: "drafts", Unread: 0, Total: totals["drafts"], SizeBytes: sizes["drafts"]},
		{Name: "trash", Unread: 0, Total: totals["trash"], SizeBytes: sizes["trash"]},
		{Name: "spam", Unread: unread["spam"], Total: totals["spam"], SizeBytes: sizes["spam"]},
		{Name: "archive", Unread: unread["archive"], Total: totals["archive"], SizeBytes: sizes["archive"]},
		// 虚拟视图:未读视图展示收件箱未读数,最近查看展示近 7 天总数,其余无角标
		{Name: unreadFolder, Unread: unread["inbox"]},
		{Name: starredFolder, Unread: 0},
		{Name: recentFolder, Unread: 0, Total: recentTotal},
		{Name: snoozedFolder, Unread: 0},
		{Name: subscriptionsFolder, Unread: subUnread, Total: subTotal},
		{Name: adsFolder, Unread: adsUnread, Total: adsTotal},
	}
	// 自定义文件夹(IMAP/Webmail 共享登记):按实际未读/总数/空间输出
	if cfs, err := s.store.ListImapMailboxes(r.Context(), currentUserID(r)); err == nil {
		for _, f := range cfs {
			out = append(out, box{Name: f, Unread: unread[f], Total: totals[f], SizeBytes: sizes[f]})
		}
	}
	writeJSON(w, http.StatusOK, out)
}

// parseSort 解析 sort 查询参数为字段与方向(白名单,非法值回退默认)。
func parseSort(v string) (field, dir string) {
	field, dir = "date", "desc"
	v = strings.ToLower(strings.TrimSpace(v))
	if v == "" {
		return
	}
	if strings.HasSuffix(v, "_asc") {
		field, dir = strings.TrimSuffix(v, "_asc"), "asc"
	} else if strings.HasSuffix(v, "_desc") {
		field, dir = strings.TrimSuffix(v, "_desc"), "desc"
	} else {
		field = v
	}
	switch field {
	case "date", "from", "subject", "size":
	default:
		field, dir = "date", "desc"
	}
	return
}

// handleListMails 分页列出文件夹邮件,支持排序:
// sort=date|from|subject|size,方向用 _asc/_desc 后缀(默认 date desc)。
func (s *Server) handleListMails(w http.ResponseWriter, r *http.Request) {
	folder := r.URL.Query().Get("folder")
	if folder == "" {
		folder = "inbox"
	}
	if !s.isValidFolder(r, folder) {
		writeErr(w, http.StatusBadRequest, "未知文件夹: "+folder)
		return
	}
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	size, _ := strconv.Atoi(r.URL.Query().Get("size"))
	sortField, sortDir := parseSort(r.URL.Query().Get("sort"))
	// 外部账号过滤(多账户侧栏:ext 节点按来源账号列出;账户页签「全部/本地/各账户」)
	externalID, _ := strconv.ParseInt(r.URL.Query().Get("external_id"), 10, 64)
	// 快捷筛选(G23):仅未读/仅红旗/含附件/@我,可叠加
	opts := store.ListOpts{ExternalID: externalID, MeAddr: emailFromClaims(r)}
	opts.Unread = r.URL.Query().Get("unread") == "1"
	opts.Important = r.URL.Query().Get("important") == "1"
	opts.HasAttach = r.URL.Query().Get("has_attach") == "1"
	opts.AtMe = r.URL.Query().Get("at_me") == "1"
	// 标签分类筛选(收件箱顶部分类 chips):label_ids=1,2 任意匹配;no_label=1 仅未分类
	if v := r.URL.Query().Get("label_ids"); v != "" {
		for _, p := range strings.Split(v, ",") {
			if id, err := strconv.ParseInt(strings.TrimSpace(p), 10, 64); err == nil && id > 0 {
				opts.LabelIDs = append(opts.LabelIDs, id)
			}
		}
	}
	opts.NoLabel = r.URL.Query().Get("no_label") == "1"
	// 最近查看类型筛选(recent 视图专属):viewed/replied/forwarded/edited/starred,空=全部近 7 天
	opts.RecentType = r.URL.Query().Get("recent_type")
	switch folder {
	case allSentFolder, unreadFolder, starredFolder, recentFolder, snoozedFolder, subscriptionsFolder, adsFolder:
		opts.View = folder
	default:
		opts.Folder = folder
	}
	if folder == snoozedFolder {
		// 稍后处理视图:先清除已到点的标记,再列出未到点邮件
		_ = s.store.ClearExpiredSnooze(r.Context(), currentUserID(r))
	}
	items, total, unreadTotal, err := s.store.ListMailsOpts(r.Context(), currentUserID(r), opts, page, size, sortField, sortDir)
	if err != nil {
		s.logger.Warn("查询邮件失败", "folder", folder, "error", err)
		writeErr(w, http.StatusInternalServerError, "查询邮件失败")
		return
	}
	views := s.toListView(items, s.threadInfo(r, items))
	// 已发送类视图:附加待发队列状态,供前端展示撤回按钮(邮件撤回)
	if folder == "sent" || folder == allSentFolder {
		s.attachOutboxStatus(r, views)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"items":        views,
		"total":        total,
		"unread_total": unreadTotal, // G24:工具栏「N 封未读」
	})
}

// attachOutboxStatus 按 Message-ID 把待发队列(pending)任务关联到已发送邮件,
// 填充 outbox_id/outbox_status(仅未投递的任务可撤回)。
func (s *Server) attachOutboxStatus(r *http.Request, views []mailListView) {
	items, err := s.store.ListOutboxByUser(r.Context(), emailFromClaims(r), "pending", 1, 500)
	if err != nil {
		return
	}
	byMID := make(map[string]store.OutboxItem, len(items))
	for _, it := range items {
		if it.MessageID != "" {
			byMID[it.MessageID] = it
		}
	}
	for i := range views {
		if it, ok := byMID[views[i].MessageID]; ok && it.Status == "pending" {
			views[i].OutboxID = it.ID
			views[i].OutboxStatus = it.Status
		}
	}
}

// threadInfo 为一批邮件计算会话归属(thread_id/thread_size)。
func (s *Server) threadInfo(r *http.Request, items []store.MailMessage) map[int64]store.MailThreadInfo {
	info, err := s.store.ResolveThreads(r.Context(), currentUserID(r), items)
	if err != nil {
		s.logger.Warn("解析会话线程失败", "error", err)
		return nil
	}
	return info
}

// handleGetMail 返回邮件详情,并把新邮件标记为已读。
func (s *Server) handleGetMail(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "无效的邮件 ID")
		return
	}
	uid := currentUserID(r)
	m, err := s.store.GetMail(r.Context(), uid, id)
	if errors.Is(err, store.ErrNotFound) {
		writeErr(w, http.StatusNotFound, "邮件不存在")
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "查询邮件失败")
		return
	}
	if !s.requireMailUnlock(w, r, m.ID) {
		return
	}

	// 读取 Maildir 原始文件
	u, domainName, err := s.store.GetUserByEmail(r.Context(), claimsFrom(r).Email)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "查询用户失败")
		return
	}
	raw, err := s.storage.GetMessage(domainName, u.LocalPart, m.MaildirRel)
	if err != nil {
		writeErr(w, http.StatusNotFound, "邮件文件不存在")
		return
	}

	// 邮件详情:附件元数据(即时解析,无附件时返回空数组)
	atts, _ := mailparse.ListAttachments(raw)
	if atts == nil {
		atts = []mailparse.Attachment{}
	}

	// 未读时按「阅读邮件后」偏好决定是否自动置已读(仅收件箱语义:new → cur;自定义文件夹不动)
	if !m.IsRead {
		autoMark := true
		if p, err := s.store.GetUserPrefs(r.Context(), uid); err == nil {
			autoMark = p.MarkReadAfterOpen
		}
		if autoMark {
			_ = s.store.UpdateMailFlags(r.Context(), uid, uid, id, true)
			m.IsRead = true
			if m.Folder == "inbox" {
				if err := s.storage.MoveToCur(domainName, u.LocalPart, maildirName(m.MaildirRel)); err == nil {
					// 同步索引中的实际路径:new/<name> → cur/<name>
					cur := "cur/" + maildirName(m.MaildirRel)
					if err := s.store.UpdateMaildirRel(r.Context(), uid, uid, id, cur); err == nil {
						m.MaildirRel = cur
					}
				}
			}
		}
	}

	writeJSON(w, http.StatusOK, mailDetailView{
		mailListView: s.toListView([]store.MailMessage{*m}, nil)[0],
		BodyText:     m.BodyText,
		HTMLBody:     m.HTMLBody,
		Raw:          string(raw),
		Attachments:  atts,
	})
}

// handleUpdateMailNote 修改邮件备注。
func (s *Server) handleUpdateMailNote(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "无效的邮件 ID")
		return
	}
	var req struct {
		Note string `json:"note"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "请求体格式错误")
		return
	}
	uid := currentUserID(r)
	if err := s.store.UpdateMailNote(r.Context(), uid, uid, id, req.Note); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeErr(w, http.StatusNotFound, "邮件不存在")
			return
		}
		writeErr(w, http.StatusInternalServerError, "保存备注失败")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// handleRejectMail 把邮件发件人加入当前账号黑名单并移入垃圾箱。
func (s *Server) handleRejectMail(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "无效的邮件 ID")
		return
	}
	uid := currentUserID(r)
	m, err := s.store.GetMail(r.Context(), uid, id)
	if errors.Is(err, store.ErrNotFound) {
		writeErr(w, http.StatusNotFound, "邮件不存在")
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "查询邮件失败")
		return
	}
	if m.FromAddress == "" {
		writeErr(w, http.StatusBadRequest, "邮件发件人为空")
		return
	}

	// 确定账号 key(本地/外部代收)
	accountKey := "local"
	if extMap, err := s.store.MailExternalIDs(r.Context(), []int64{m.ID}); err == nil {
		if extID, ok := extMap[m.ID]; ok && extID > 0 {
			accountKey = fmt.Sprintf("ext:%d", extID)
		}
	}

	// 读取当前偏好并追加黑名单
	prefs, err := s.store.GetUserPrefs(r.Context(), uid)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "查询偏好失败")
		return
	}
	blacklist := prefs.BlacklistFor(accountKey)
	sender := strings.ToLower(strings.TrimSpace(m.FromAddress))
	found := false
	for _, b := range blacklist {
		if strings.ToLower(strings.TrimSpace(b)) == sender {
			found = true
			break
		}
	}
	if !found {
		blacklist = append(blacklist, m.FromAddress)
		prefs.SetBlacklistFor(accountKey, blacklist)
		prefs.UserID = uid
		if err := s.store.UpsertUserPrefs(r.Context(), uid, prefs); err != nil {
			writeErr(w, http.StatusInternalServerError, "保存黑名单失败")
			return
		}
	}

	// 同时把该邮件移入垃圾箱(与举报垃圾一致)
	if m.Folder != "spam" {
		u, domainName, err := s.store.GetUserByEmail(r.Context(), claimsFrom(r).Email)
		if err == nil {
			if newRel, err := s.storage.MoveMessage(domainName, u.LocalPart, m.MaildirRel, folderRel("spam")); err == nil {
				_, _ = s.store.MoveMail(r.Context(), uid, uid, id, "spam")
				_ = s.store.UpdateMaildirRel(r.Context(), uid, uid, id, newRel)
			}
		}
	}

	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// rawMessage 读取某封邮件在 Maildir 中的原始内容。
func (s *Server) rawMessage(r *http.Request, m *store.MailMessage) ([]byte, error) {
	u, domainName, err := s.store.GetUserByEmail(r.Context(), claimsFrom(r).Email)
	if err != nil {
		return nil, err
	}
	return s.storage.GetMessage(domainName, u.LocalPart, m.MaildirRel)
}

// updateMailRequest 是邮件更新请求体(标记已读/移动文件夹/星标/置顶/重要度/静音/稍后提醒/标签)。
type updateMailRequest struct {
	IsRead      *bool   `json:"is_read"`
	Folder      string  `json:"folder"`
	Starred     *bool   `json:"starred"`
	Pinned      *bool   `json:"pinned"`
	Important   *bool   `json:"important"`
	Muted       *bool   `json:"muted"`
	SnoozeUntil *int64  `json:"snooze_until"` // Unix 秒;nil=不修改,0=清除稍后提醒
	LabelIDs    []int64 `json:"label_ids"`    // 全量设置标签(可为空数组=清除全部)
}

// handleUpdateMail 更新邮件:标记已读/未读、移动文件夹、星标/置顶、重要度/静音/稍后提醒、标签。
func (s *Server) handleUpdateMail(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "无效的邮件 ID")
		return
	}
	var req updateMailRequest
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "请求体格式错误")
		return
	}
	uid := currentUserID(r)
	m, err := s.store.GetMail(r.Context(), uid, id)
	if errors.Is(err, store.ErrNotFound) {
		writeErr(w, http.StatusNotFound, "邮件不存在")
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "查询邮件失败")
		return
	}

	// 移动文件夹:同时移动 Maildir 文件
	if req.Folder != "" {
		if !s.canMoveTo(r, req.Folder) {
			writeErr(w, http.StatusBadRequest, "未知文件夹: "+req.Folder)
			return
		}
		u, domainName, err := s.store.GetUserByEmail(r.Context(), claimsFrom(r).Email)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, "查询用户失败")
			return
		}
		newRel, err := s.storage.MoveMessage(domainName, u.LocalPart, m.MaildirRel, folderRel(req.Folder))
		if errors.Is(err, storage.ErrMessageNotFound) {
			writeErr(w, http.StatusNotFound, "邮件文件不存在")
			return
		}
		if err != nil {
			writeErr(w, http.StatusInternalServerError, "移动邮件文件失败")
			return
		}
		// 反向补偿:后续任一 DB 更新失败时把文件移回原目录,
		// 避免留下“索引旧路径 + 文件新位置”的不一致(界面/IMAP 读不到文件)。
		rollbackFile := func() {
			if _, bErr := s.storage.MoveMessage(domainName, u.LocalPart, newRel, maildirFolderOf(m.MaildirRel)); bErr != nil {
				s.logger.Warn("回滚邮件文件移动失败", "id", id, "error", bErr)
			}
		}
		updated, err := s.store.MoveMail(r.Context(), uid, uid, id, req.Folder)
		if err != nil {
			rollbackFile()
			writeErr(w, http.StatusInternalServerError, "更新邮件失败")
			return
		}
		updated.MaildirRel = newRel
		if err := s.store.UpdateMaildirRel(r.Context(), uid, uid, id, newRel); err != nil {
			// 路径未同步:文件移回原位,使 folder 与文件实际位置保持一致
			rollbackFile()
			s.logger.Warn("同步邮件路径失败", "id", id, "error", err)
		}
		writeJSON(w, http.StatusOK, s.toListView([]store.MailMessage{*updated}, nil)[0])
		return
	}

	// 标记已读/未读
	if req.IsRead != nil {
		if err := s.store.UpdateMailFlags(r.Context(), uid, uid, id, *req.IsRead); err != nil {
			writeErr(w, http.StatusInternalServerError, "更新邮件失败")
			return
		}
		m.IsRead = *req.IsRead
	}

	// 星标/置顶
	if req.Starred != nil || req.Pinned != nil {
		starred, pinned := m.Starred, m.Pinned
		if req.Starred != nil {
			starred = *req.Starred
		}
		if req.Pinned != nil {
			pinned = *req.Pinned
		}
		if err := s.store.SetMailStar(r.Context(), uid, uid, id, starred, pinned); err != nil {
			writeErr(w, http.StatusInternalServerError, "更新邮件失败")
			return
		}
		m.Starred, m.Pinned = starred, pinned
	}

	// 重要度/会话静音/稍后提醒
	if req.Important != nil || req.Muted != nil || req.SnoozeUntil != nil {
		var snooze *time.Time
		if req.SnoozeUntil != nil {
			if *req.SnoozeUntil > 0 {
				t := time.Unix(*req.SnoozeUntil, 0)
				snooze = &t
			} else {
				// 0 表示清除稍后提醒(置 NULL)
				t := time.Time{}
				snooze = &t
			}
		}
		if err := s.store.SetMailFlags(r.Context(), uid, uid, id, req.Important, req.Muted, snooze); err != nil {
			writeErr(w, http.StatusInternalServerError, "更新邮件失败")
			return
		}
		if req.Important != nil {
			m.Important = *req.Important
		}
		if req.Muted != nil {
			m.Muted = *req.Muted
		}
		if snooze != nil && !snooze.IsZero() {
			m.SnoozeUntil = snooze
		} else if snooze != nil {
			m.SnoozeUntil = nil
		}
	}

	// 标签(全量替换)
	if req.LabelIDs != nil {
		if _, err := s.store.SetMailLabels(r.Context(), uid, uid, id, req.LabelIDs); err != nil {
			if errors.Is(err, store.ErrNotFound) {
				writeErr(w, http.StatusNotFound, "邮件或标签不存在")
				return
			}
			writeErr(w, http.StatusInternalServerError, "更新标签失败")
			return
		}
	}
	writeJSON(w, http.StatusOK, s.toListView([]store.MailMessage{*m}, nil)[0])
}

// handleDeleteMail 删除邮件:移到垃圾箱(已在垃圾箱则永久删除)。
func (s *Server) handleDeleteMail(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "无效的邮件 ID")
		return
	}
	uid := currentUserID(r)
	m, err := s.store.GetMail(r.Context(), uid, id)
	if errors.Is(err, store.ErrNotFound) {
		writeErr(w, http.StatusNotFound, "邮件不存在")
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "查询邮件失败")
		return
	}

	u, domainName, err := s.store.GetUserByEmail(r.Context(), claimsFrom(r).Email)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "查询用户失败")
		return
	}

	if m.Folder == "trash" {
		// 彻底删除:不直接物理删除,而是移入 Recovery 目录留一段可恢复期
		// (账户级 mail_recovery_days 优先,全局兜底;0=立即物理删除)。
		// 配额立即释放,恢复时重新占用。
		if days := limitValueInt(u.MailRecoveryDays, s.cfg.Limits.MailRecoveryDays); days > 0 {
			newRel, mErr := s.storage.MoveMessage(domainName, u.LocalPart, m.MaildirRel, recoveryFolder)
			if mErr != nil && !errors.Is(mErr, storage.ErrMessageNotFound) {
				writeErr(w, http.StatusInternalServerError, "删除邮件失败")
				return
			}
			if mErr != nil {
				// 文件已不在(历史数据/并发删除):退回普通软删,不进可恢复区
				if err := s.store.DeleteMail(r.Context(), uid, uid, id); err != nil {
					writeErr(w, http.StatusInternalServerError, "删除邮件失败")
					return
				}
			} else if err := s.store.PurgeMailToRecovery(r.Context(), uid, uid, id, newRel); err != nil {
				writeErr(w, http.StatusInternalServerError, "删除邮件失败")
				return
			}
		} else {
			// 保留天数为 0:立即物理删除
			if err := s.storage.DeleteMessage(domainName, u.LocalPart, m.MaildirRel); err != nil {
				writeErr(w, http.StatusInternalServerError, "删除邮件失败")
				return
			}
			if err := s.store.DeleteMail(r.Context(), uid, uid, id); err != nil {
				writeErr(w, http.StatusInternalServerError, "删除邮件失败")
				return
			}
		}
		if err := s.store.AdjustUsedBytes(r.Context(), uid, uid, -m.SizeBytes); err != nil {
			s.logger.Warn("更新配额用量失败", "id", id, "error", err)
		}
	} else {
		// 移到垃圾箱
		newRel, err := s.storage.MoveMessage(domainName, u.LocalPart, m.MaildirRel, "Trash")
		if errors.Is(err, storage.ErrMessageNotFound) {
			writeErr(w, http.StatusNotFound, "邮件文件不存在")
			return
		}
		if err != nil {
			writeErr(w, http.StatusInternalServerError, "移动邮件失败")
			return
		}
		if _, err := s.store.MoveMail(r.Context(), uid, uid, id, "trash"); err != nil {
			writeErr(w, http.StatusInternalServerError, "移动邮件失败")
			return
		}
		if err := s.store.UpdateMaildirRel(r.Context(), uid, uid, id, newRel); err != nil {
			s.logger.Warn("同步邮件路径失败", "id", id, "error", err)
		}
	}
	w.WriteHeader(http.StatusNoContent)
}

// handleSpamMail 举报垃圾邮件:移到 Spam 文件夹。
func (s *Server) handleSpamMail(w http.ResponseWriter, r *http.Request) {
	s.moveMailToFolder(w, r, "spam")
}

// handleNotSpamMail 标记非垃圾邮件:从 Spam 移回收件箱。
func (s *Server) handleNotSpamMail(w http.ResponseWriter, r *http.Request) {
	s.moveMailToFolder(w, r, "inbox")
}

// moveMailToFolder 把邮件移动到指定文件夹(举报垃圾/非垃圾共用)。
func (s *Server) moveMailToFolder(w http.ResponseWriter, r *http.Request, folder string) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "无效的邮件 ID")
		return
	}
	uid := currentUserID(r)
	m, err := s.store.GetMail(r.Context(), uid, id)
	if errors.Is(err, store.ErrNotFound) {
		writeErr(w, http.StatusNotFound, "邮件不存在")
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "查询邮件失败")
		return
	}
	if m.Folder == folder {
		writeJSON(w, http.StatusOK, s.toListView([]store.MailMessage{*m}, nil)[0])
		return
	}
	u, domainName, err := s.store.GetUserByEmail(r.Context(), claimsFrom(r).Email)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "查询用户失败")
		return
	}
	newRel, err := s.storage.MoveMessage(domainName, u.LocalPart, m.MaildirRel, folderRel(folder))
	if errors.Is(err, storage.ErrMessageNotFound) {
		writeErr(w, http.StatusNotFound, "邮件文件不存在")
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "移动邮件文件失败")
		return
	}
	updated, err := s.store.MoveMail(r.Context(), uid, uid, id, folder)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "更新邮件失败")
		return
	}
	updated.MaildirRel = newRel
	if err := s.store.UpdateMaildirRel(r.Context(), uid, uid, id, newRel); err != nil {
		s.logger.Warn("同步邮件路径失败", "id", id, "error", err)
	}
	writeJSON(w, http.StatusOK, s.toListView([]store.MailMessage{*updated}, nil)[0])
}

// handleSearch 按关键字搜索邮件,支持可选过滤条件:
// from/to(发件人/收件人子串)、since/before(日期区间,RFC3339)、has_attach(1/0)、folder(限定文件夹)。
func (s *Server) handleSearch(w http.ResponseWriter, r *http.Request) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	// q 为空时允许仅按过滤条件查询(如往来邮件按 from/to 过滤)
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	size, _ := strconv.Atoi(r.URL.Query().Get("size"))

	var f store.SearchFilter
	// 多值条件(逗号分隔,行内 OR):发件人/收件人/主题/正文/附件名
	splitList := func(key string) []string {
		var out []string
		for _, p := range strings.Split(r.URL.Query().Get(key), ",") {
			if p = strings.TrimSpace(p); p != "" {
				out = append(out, p)
			}
		}
		return out
	}
	f.From = splitList("from")
	f.To = splitList("to")
	f.Subject = splitList("subject")
	f.Body = splitList("body")
	f.Attach = splitList("attach")
	for _, p := range strings.Split(r.URL.Query().Get("label_ids"), ",") {
		if id, perr := strconv.ParseInt(strings.TrimSpace(p), 10, 64); perr == nil {
			f.LabelIDs = append(f.LabelIDs, id)
		}
	}
	if v := r.URL.Query().Get("unread"); v != "" {
		b := v == "1" || strings.EqualFold(v, "true")
		f.Unread = &b
	}
	if v := r.URL.Query().Get("important"); v != "" {
		b := v == "1" || strings.EqualFold(v, "true")
		f.Important = &b
	}
	f.ExternalID, _ = strconv.ParseInt(r.URL.Query().Get("external_id"), 10, 64)
	if v := r.URL.Query().Get("since"); v != "" {
		if t, err := time.Parse(time.RFC3339, v); err == nil {
			f.Since = t
		}
	}
	if v := r.URL.Query().Get("before"); v != "" {
		if t, err := time.Parse(time.RFC3339, v); err == nil {
			f.Before = t
		}
	}
	if v := r.URL.Query().Get("has_attach"); v != "" {
		has := v == "1" || strings.EqualFold(v, "true")
		f.HasAttachment = &has
	}
	f.Folder = strings.TrimSpace(r.URL.Query().Get("folder"))
	// 搜索范围只允许真实文件夹(虚拟视图不可作为搜索范围)
	if f.Folder != "" && (!s.isValidFolder(r, f.Folder) || virtualFolders[f.Folder]) {
		writeErr(w, http.StatusBadRequest, "未知文件夹: "+f.Folder)
		return
	}

	items, total, err := s.store.SearchMails(r.Context(), currentUserID(r), q, f, page, size)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "搜索失败")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"items": s.toListView(items, s.threadInfo(r, items)),
		"total": total,
	})
}

// handleGetRawMail 返回原始 RFC 5322 邮件,供 .eml 导出/下载。
func (s *Server) handleGetRawMail(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "无效的邮件 ID")
		return
	}
	m, err := s.store.GetMail(r.Context(), currentUserID(r), id)
	if errors.Is(err, store.ErrNotFound) {
		writeErr(w, http.StatusNotFound, "邮件不存在")
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "查询邮件失败")
		return
	}
	if !s.requireMailUnlock(w, r, m.ID) {
		return
	}
	raw, err := s.rawMessage(r, m)
	if err != nil {
		writeErr(w, http.StatusNotFound, "邮件文件不存在")
		return
	}
	name := strings.TrimSpace(m.Subject)
	if name == "" {
		name = "mail"
	}
	name = strings.NewReplacer("\\", "_", "/", "_", ":", "_", "*", "_", "?", "_", "\"", "_", "<", "_", ">", "_", "|", "_").Replace(name)
	w.Header().Set("Content-Type", "message/rfc822")
	w.Header().Set("Content-Disposition", "attachment; filename=\""+truncate(name, 80)+".eml\"")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(raw)
}

// handleExportMbox 流式导出用户全部邮件为 mbox 格式(数据备份/迁移)。
func (s *Server) handleExportMbox(w http.ResponseWriter, r *http.Request) {
	uid := currentUserID(r)
	// 全量:跨文件夹(排除草稿),按日期正序导出
	// ListMails 单页上限 100 条,用游标分页循环取全量,防静默丢件
	folders := []string{"inbox", "sent", "trash", "spam", "archive"}
	var all []store.MailMessage
	for _, f := range folders {
		page := 1
		folderCount := 0
		for {
			items, total, err := s.store.ListMails(r.Context(), uid, f, page, 100, "", "", 0)
			if err != nil {
				writeErr(w, http.StatusInternalServerError, "查询邮件失败")
				return
			}
			all = append(all, items...)
			folderCount += len(items)
			if len(items) == 0 || int64(folderCount) >= total {
				break
			}
			page++
		}
	}
	for i := range all {
		if !s.requireMailUnlock(w, r, all[i].ID) {
			return
		}
	}
	u, domainName, err := s.store.GetUserByEmail(r.Context(), claimsFrom(r).Email)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "查询用户失败")
		return
	}
	w.Header().Set("Content-Type", "application/mbox")
	w.Header().Set("Content-Disposition", "attachment; filename=\""+truncate(u.LocalPart, 40)+".mbox\"")
	// 流式写 mbox:每条记录 From 分隔行 + 原始邮件(逐封读 Maildir)
	for _, m := range all {
		raw, err := s.storage.GetMessage(domainName, u.LocalPart, m.MaildirRel)
		if err != nil {
			continue
		}
		fromLine := "From " + m.FromAddress + " " + m.Date.Format("Mon Jan 2 15:04:05 2006") + "\r\n"
		if _, err := w.Write([]byte(fromLine)); err != nil {
			return
		}
		// mbox 转义:行首 From 加 > 前缀
		escaped := escapeMboxFrom(raw)
		if _, err := w.Write(escaped); err != nil {
			return
		}
		if _, err := w.Write([]byte("\r\n")); err != nil {
			return
		}
	}
}

// escapeMboxFrom 把正文中以 "From " 开头的行转义为 ">From "(mbox 规范)。
func escapeMboxFrom(data []byte) []byte {
	lines := strings.Split(string(data), "\n")
	for i, ln := range lines {
		if strings.HasPrefix(ln, "From ") {
			lines[i] = ">" + ln
		}
	}
	return []byte(strings.Join(lines, "\n"))
}

// batchMailRequest 是批量操作请求体。
// action: delete / move / read / unread / star / unstar;move 需带 folder。
type batchMailRequest struct {
	IDs    []int64 `json:"ids"`
	Action string  `json:"action"`
	Folder string  `json:"folder"`
	// view_all(I35 全部删除):服务端按当前视图条件展开为 id 列表后复用逐条逻辑
	ViewAll    bool   `json:"view_all"`
	View       string `json:"view"` // 视图:真实文件夹名或虚拟视图 key(空=收件箱)
	ExternalID int64  `json:"external_id"`
	Unread     bool   `json:"unread"`
	Important  bool   `json:"important"`
	HasAttach  bool   `json:"has_attach"`
	AtMe       bool   `json:"at_me"`
	RecentType string `json:"recent_type"` // 最近查看类型(recent 视图全部删除时透传)
}

// handleBatchMails 批量删除/移动/标记邮件。单条失败不中断整体,返回统计。
func (s *Server) handleBatchMails(w http.ResponseWriter, r *http.Request) {
	var req batchMailRequest
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "请求体格式错误")
		return
	}
	uid := currentUserID(r)
	// 全部删除:先按视图条件收集 id(上限 5000),再走逐条批量逻辑
	if req.ViewAll {
		if req.Action != "delete" {
			writeErr(w, http.StatusBadRequest, "view_all 仅支持 delete 操作")
			return
		}
		qf := store.ListOpts{
			ExternalID: req.ExternalID, Unread: req.Unread, Important: req.Important,
			HasAttach: req.HasAttach, AtMe: req.AtMe, MeAddr: emailFromClaims(r),
			RecentType: req.RecentType,
		}
		view := req.View
		if view == "" {
			view = "inbox"
		}
		if view == allSentFolder || virtualFolders[view] {
			qf.View = view
		} else {
			qf.Folder = view
		}
		for page := 1; page <= 50 && len(req.IDs) < 5000; page++ {
			items, _, _, lerr := s.store.ListMailsOpts(r.Context(), uid, qf, page, 100, "", "")
			if lerr != nil {
				writeErr(w, http.StatusInternalServerError, "查询邮件失败")
				return
			}
			for _, m := range items {
				req.IDs = append(req.IDs, m.ID)
			}
			if len(items) < 100 {
				break
			}
		}
	}
	if len(req.IDs) == 0 || len(req.IDs) > 5000 {
		writeErr(w, http.StatusBadRequest, "请提供 1-5000 个邮件 ID")
		return
	}
	switch req.Action {
	case "delete", "move", "read", "unread", "star", "unstar":
	default:
		writeErr(w, http.StatusBadRequest, "未知的操作: "+req.Action)
		return
	}
	if req.Action == "move" && !s.canMoveTo(r, req.Folder) {
		writeErr(w, http.StatusBadRequest, "未知文件夹: "+req.Folder)
		return
	}

	u, domainName, err := s.store.GetUserByEmail(r.Context(), claimsFrom(r).Email)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "查询用户失败")
		return
	}

	type failedItem struct {
		ID    int64  `json:"id"`
		Error string `json:"error"`
	}
	updated, failed := 0, []failedItem{}
	for _, id := range req.IDs {
		if err := s.applyBatchOne(r, uid, u.LocalPart, domainName, id, req); err != nil {
			failed = append(failed, failedItem{ID: id, Error: err.Error()})
			continue
		}
		updated++
	}
	writeJSON(w, http.StatusOK, map[string]any{"updated": updated, "failed": failed})
}

// applyBatchOne 对单封邮件执行批量动作。
func (s *Server) applyBatchOne(r *http.Request, uid int64, local, domainName string, id int64, req batchMailRequest) error {
	ctx := r.Context()
	m, err := s.store.GetMail(ctx, uid, id)
	if err != nil {
		return err
	}
	switch req.Action {
	case "delete":
		if m.Folder == "trash" {
			// 垃圾箱中永久删除,释放配额
			if err := s.storage.DeleteMessage(domainName, local, m.MaildirRel); err != nil && !errors.Is(err, storage.ErrMessageNotFound) {
				return err
			}
			if err := s.store.DeleteMail(ctx, uid, uid, id); err != nil {
				return err
			}
			_ = s.store.AdjustUsedBytes(ctx, uid, uid, -m.SizeBytes)
			return nil
		}
		// 移到垃圾箱
		newRel, err := s.storage.MoveMessage(domainName, local, m.MaildirRel, "Trash")
		if err != nil {
			return err
		}
		if _, err := s.store.MoveMail(ctx, uid, uid, id, "trash"); err != nil {
			return err
		}
		return s.store.UpdateMaildirRel(ctx, uid, uid, id, newRel)
	case "move":
		newRel, err := s.storage.MoveMessage(domainName, local, m.MaildirRel, folderRel(req.Folder))
		if err != nil {
			return err
		}
		if _, err := s.store.MoveMail(ctx, uid, uid, id, req.Folder); err != nil {
			return err
		}
		return s.store.UpdateMaildirRel(ctx, uid, uid, id, newRel)
	case "read":
		return s.store.UpdateMailFlags(ctx, uid, uid, id, true)
	case "unread":
		return s.store.UpdateMailFlags(ctx, uid, uid, id, false)
	case "star":
		return s.store.SetMailStar(ctx, uid, uid, id, true, m.Pinned)
	case "unstar":
		return s.store.SetMailStar(ctx, uid, uid, id, false, m.Pinned)
	}
	return nil
}

// toListView 把索引记录转为 API 视图。
func (s *Server) toListView(items []store.MailMessage, threads map[int64]store.MailThreadInfo) []mailListView {
	out := make([]mailListView, 0, len(items))
	// 批量加载标签(仅返回非空时开销低)
	labelsByMail := map[int64][]store.MailLabel{}
	if len(items) > 0 {
		ids := make([]int64, len(items))
		for i, m := range items {
			ids[i] = m.ID
		}
		if lbs, err := s.store.LabelsForMails(context.Background(), items[0].UserID, ids); err == nil {
			labelsByMail = lbs
		}
	}
	// 批量加载外部账户来源(账户页签/按备注名分组)
	extByMail := map[int64]int64{}
	if len(items) > 0 {
		ids := make([]int64, len(items))
		for i, m := range items {
			ids[i] = m.ID
		}
		if em, err := s.store.MailExternalIDs(context.Background(), ids); err == nil {
			extByMail = em
		}
	}
	for _, m := range items {
		v := mailListView{
			ID:               m.ID,
			Folder:           m.Folder,
			Subject:          m.Subject,
			From:             m.FromAddress,
			FromName:         m.FromName,
			To:               m.ToAddresses,
			Date:             m.Date.Unix(),
			Size:             m.SizeBytes,
			IsRead:           m.IsRead,
			Starred:          m.Starred,
			Pinned:           m.Pinned,
			ReceiptRequested: m.ReceiptRequested,
			ReceiptReceived:  m.ReceiptReceived,
			InviteUID:        m.InviteUID,
			InviteOrganizer:  m.InviteOrganizer,
			Important:        m.Important,
			Muted:            m.Muted,
			Labels:           labelsByMail[m.ID],
			Snippet:          mailparse.Snippet(m.BodyText),
			Note:             m.Note,
			MessageID:        m.MessageID,
		}
		if v.Labels == nil {
			v.Labels = []store.MailLabel{}
		}
		if m.SnoozeUntil != nil {
			v.SnoozeUntil = m.SnoozeUntil.Unix()
		}
		if t, ok := threads[m.ID]; ok {
			v.ThreadID, v.ThreadSize = t.ThreadID, t.ThreadSize
		} else {
			v.ThreadID, v.ThreadSize = m.ID, 1
		}
		v.ExternalAccountID = extByMail[m.ID]
		out = append(out, v)
	}
	return out
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}

// maildirName 取 Maildir 文件名(去掉 new/cur 前缀)。
func maildirName(rel string) string {
	if i := strings.LastIndex(rel, "/"); i >= 0 {
		return rel[i+1:]
	}
	return rel
}

// maildirFolderOf 取 Maildir 相对路径的目录段(如 "new/abc" → "new"),
// 供文件移动失败时反向补偿(MoveMessage 的 toFolder 参数)。
func maildirFolderOf(rel string) string {
	if i := strings.Index(rel, "/"); i > 0 {
		return rel[:i]
	}
	return rel
}

// folderRel 把 API 文件夹名映射为 Maildir 目录名。
func folderRel(folder string) string {
	switch folder {
	case "sent":
		return "Sent"
	case "trash":
		return "Trash"
	case "drafts":
		return "Drafts"
	case "spam":
		return "Spam"
	case "archive":
		return "Archive"
	default:
		return "cur"
	}
}

// decodeJSON 解析 JSON 请求体。
func decodeJSON(r *http.Request, v any) error {
	defer r.Body.Close()
	limited := &io.LimitedReader{R: r.Body, N: (2 << 20) + 1}
	dec := json.NewDecoder(limited)
	if err := dec.Decode(v); err != nil {
		return err
	}
	if limited.N <= 0 {
		return errors.New("JSON request body exceeds 2 MiB")
	}
	var extra any
	if err := dec.Decode(&extra); !errors.Is(err, io.EOF) {
		if err == nil {
			return errors.New("JSON request body must contain one value")
		}
		return err
	}
	return nil
}
