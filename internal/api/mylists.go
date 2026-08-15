package api

import (
	"crypto/rand"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/mawt-dev/MawtEmail/internal/domain"
	"github.com/mawt-dev/MawtEmail/internal/store"
)

// randText 生成 n 位随机小写字母数字串(邮件群地址自动生成用)。
func randText(n int) string {
	const chars = "abcdefghijklmnopqrstuvwxyz0123456789"
	b := make([]byte, n)
	r := make([]byte, n)
	if _, err := rand.Read(r); err != nil {
		return ""
	}
	for i := range b {
		b[i] = chars[int(r[i])%len(chars)]
	}
	return string(b)
}

// handleListMyMailLists 返回当前用户创建与加入的邮件群(通讯录「邮件群」)。
func (s *Server) handleListMyMailLists(w http.ResponseWriter, r *http.Request) {
	uid := currentUserID(r)
	email, err := s.store.GetUserEmail(r.Context(), uid)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "查询邮箱失败")
		return
	}
	ls, err := s.store.ListMyMailLists(r.Context(), uid, email)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "查询邮件群失败")
		return
	}
	writeList(w, ls)
}

// handleCreateMyMailList 客户端创建邮件群:地址须在本人所在域,且不与用户/别名/邮件组冲突。
// 地址支持只填前缀(自动拼 @本人所在域);留空则系统自动生成 group- 前缀。可选归属联系人分组(group_name)。
func (s *Server) handleCreateMyMailList(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	if u == nil {
		writeErr(w, http.StatusUnauthorized, "未登录")
		return
	}
	var req struct {
		Address   string `json:"address"`
		Name      string `json:"name"`
		GroupName string `json:"group_name"` // 归属联系人分组(选填;空=未分组)
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "请求体格式错误")
		return
	}
	groupName := strings.TrimSpace(req.GroupName)
	if len([]rune(groupName)) > 64 {
		writeErr(w, http.StatusBadRequest, "分组名过长")
		return
	}
	// 本人所在域(前缀自动拼接与地址校验用)
	userEmail, err := s.store.GetUserEmail(r.Context(), u.ID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "查询邮箱失败")
		return
	}
	ownDomain := userEmail[strings.LastIndex(userEmail, "@")+1:]
	// 解析地址:支持仅前缀(自动拼 @本人所在域)或完整地址;留空自动生成
	addr := strings.ToLower(strings.TrimSpace(req.Address))
	if addr == "" {
		// 自动生成 group-XXXX 前缀(XXXX=4 位随机小写字母数字),最多重试 5 次防撞库
		generated := false
		for i := 0; i < 5 && !generated; i++ {
			cand := "group-" + randText(4)
			addr = cand + "@" + ownDomain
			if _, err := s.store.GetMailListByAddress(r.Context(), addr); err != nil {
				generated = true
			}
		}
		if !generated {
			writeErr(w, http.StatusInternalServerError, "自动生成群地址失败,请稍后重试")
			return
		}
	} else if !strings.Contains(addr, "@") {
		addr = addr + "@" + ownDomain
	}
	if err := domain.ValidateAddress(addr); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	// 域必须为本人所在域(不能在他人域下建群)
	dom := addr[strings.LastIndex(addr, "@")+1:]
	d, err := s.store.GetDomainByName(r.Context(), dom)
	if err != nil || d.ID != u.DomainID {
		writeErr(w, http.StatusBadRequest, "只能在本账号所属域下创建邮件群")
		return
	}
	// 投递优先级:用户 > 别名 > 通配别名 > 邮件组;地址与用户/别名冲突时邮件组收不到邮件,必须阻止
	if _, _, err := s.store.GetUserByEmail(r.Context(), addr); err == nil {
		writeErr(w, http.StatusConflict, "该地址已被用户占用")
		return
	}
	if _, err := s.store.GetAliasByAddress(r.Context(), addr); err == nil {
		writeErr(w, http.StatusConflict, "该地址已被别名占用")
		return
	}
	if _, err := s.store.GetMailListByAddress(r.Context(), addr); err == nil {
		writeErr(w, http.StatusConflict, "邮件群已存在")
		return
	}

	l, err := s.store.CreateMailList(r.Context(), u.ID, &store.MailList{
		DomainID:  d.ID,
		Address:   addr,
		OwnerID:   u.ID,
		Name:      strings.TrimSpace(req.Name),
		GroupName: groupName,
		IsActive:  true,
	})
	if err == store.ErrConflict {
		writeErr(w, http.StatusConflict, "邮件群已存在")
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "创建邮件群失败")
		return
	}
	// 创建者自动成为首位成员
	if err := s.store.AddListMember(r.Context(), u.ID, l.ID, userEmail); err != nil {
		s.logger.Warn("创建邮件群后加入创建者失败", "list", addr, "error", err)
	}
	if ms, mErr := s.store.ListListMembers(r.Context(), l.ID); mErr == nil {
		for _, m := range ms {
			if strings.EqualFold(m.Address, userEmail) {
				_ = s.store.SetListMemberRole(r.Context(), u.ID, m.ID, "owner")
				break
			}
		}
	}
	writeJSON(w, http.StatusOK, l)
}

// handleJoinMailList 提交邮件群加入申请(对标网易邮箱大师「加入邮件群」,按群地址申请)。
func (s *Server) handleJoinMailList(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Address string `json:"address"`
		Email   string `json:"email"`
		Name    string `json:"name"`
		Reason  string `json:"reason"`
	}
	if err := decodeJSON(r, &req); err != nil || req.Address == "" {
		writeErr(w, http.StatusBadRequest, "请提供群地址")
		return
	}
	addr := strings.ToLower(strings.TrimSpace(req.Address))
	if err := domain.ValidateAddress(addr); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	l, err := s.store.GetMailListByAddress(r.Context(), addr)
	if err != nil {
		writeErr(w, http.StatusNotFound, "邮件群不存在")
		return
	}
	// 管理员创建的邮件组(无群主)不支持申请加入,由管理端直接管理成员
	if l.OwnerID == 0 {
		writeErr(w, http.StatusBadRequest, "该邮件群暂不支持申请加入")
		return
	}
	if req.Email == "" {
		writeErr(w, http.StatusBadRequest, "请提供我的邮箱")
		return
	}
	email := strings.ToLower(strings.TrimSpace(req.Email))
	if err := domain.ValidateAddress(email); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	// 已是成员则无需申请
	ok, err := s.store.IsListMember(r.Context(), l.ID, email)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "查询成员失败")
		return
	}
	if ok {
		writeErr(w, http.StatusConflict, "你已是该邮件群成员")
		return
	}
	// email 若为本站用户,记录其 user_id(审批后投递走本地邮箱)
	uid := int64(0)
	if u, _, err := s.store.GetUserByEmail(r.Context(), email); err == nil {
		uid = u.ID
	}
	jr, err := s.store.CreateJoinRequest(r.Context(), currentUserID(r), uid, l.ID, email, req.Name, req.Reason)
	if err == store.ErrConflict {
		writeErr(w, http.StatusConflict, "申请已提交,请等待群主审批")
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "提交申请失败")
		return
	}
	writeJSON(w, http.StatusOK, jr)
}

// requireListOwner 校验当前用户是邮件群群主,否则返回 false 并已写错误响应。
func (s *Server) requireListOwner(w http.ResponseWriter, r *http.Request, id int64) (*store.MailList, bool) {
	l, err := s.store.GetMailListByID(r.Context(), id)
	if err != nil {
		writeErr(w, http.StatusNotFound, "邮件群不存在")
		return nil, false
	}
	if l.OwnerID != currentUserID(r) {
		writeErr(w, http.StatusForbidden, "仅群主可执行该操作")
		return nil, false
	}
	return l, true
}

// requireListManager 校验当前用户是群主或群管理员,否则返回 false 并已写错误响应。
func (s *Server) requireListManager(w http.ResponseWriter, r *http.Request, id int64) (*store.MailList, bool) {
	l, err := s.store.GetMailListByID(r.Context(), id)
	if err != nil {
		writeErr(w, http.StatusNotFound, "邮件群不存在")
		return nil, false
	}
	uid := currentUserID(r)
	if l.OwnerID == uid {
		return l, true
	}
	ok, err := s.store.IsListManager(r.Context(), id, uid)
	if err != nil || !ok {
		writeErr(w, http.StatusForbidden, "仅群主或群管理员可执行该操作")
		return nil, false
	}
	return l, true
}

// handleListMailListRequests 返回邮件群的加入申请(群主管理)。
func (s *Server) handleListMailListRequests(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "无效的邮件群 ID")
		return
	}
	if _, ok := s.requireListManager(w, r, id); !ok {
		return
	}
	rs, err := s.store.ListJoinRequests(r.Context(), id)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "查询申请失败")
		return
	}
	writeList(w, rs)
}

// handleReviewMailListRequest 审批加入申请(批准则入群,拒绝则驳回)。
func (s *Server) handleReviewMailListRequest(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "无效的邮件群 ID")
		return
	}
	reqID, err := strconv.ParseInt(r.PathValue("reqId"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "无效的申请 ID")
		return
	}
	if _, ok := s.requireListManager(w, r, id); !ok {
		return
	}
	var req struct {
		Action string `json:"action"` // approve / reject
	}
	if err := decodeJSON(r, &req); err != nil || (req.Action != "approve" && req.Action != "reject") {
		writeErr(w, http.StatusBadRequest, "无效的审批操作")
		return
	}
	err = s.store.ReviewJoinRequest(r.Context(), currentUserID(r), reqID, req.Action == "approve")
	if errors.Is(err, store.ErrNotFound) {
		writeErr(w, http.StatusNotFound, "申请不存在")
		return
	}
	if errors.Is(err, store.ErrConflict) {
		writeErr(w, http.StatusConflict, "该申请已审批")
		return
	}
	if errors.Is(err, store.ErrMailListMemberLimit) {
		writeErr(w, http.StatusConflict, "邮件群成员已达账户设置上限")
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "审批失败")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"reviewed": true})
}

// handleListMyMailListMembers 返回邮件群成员列表(群主/成员可看)。
func (s *Server) handleListMyMailListMembers(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "无效的邮件群 ID")
		return
	}
	l, err := s.store.GetMailListByID(r.Context(), id)
	if err != nil {
		writeErr(w, http.StatusNotFound, "邮件群不存在")
		return
	}
	uid := currentUserID(r)
	if l.OwnerID != uid {
		email, err := s.store.GetUserEmail(r.Context(), uid)
		if err != nil || !s.isListMember(r, l.ID, email) {
			writeErr(w, http.StatusForbidden, "仅群成员可查看")
			return
		}
	}
	ms, err := s.store.ListListMembers(r.Context(), id)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "查询成员失败")
		return
	}
	writeList(w, ms)
}

type mailListMessageView struct {
	mailListView
	Files []string `json:"files"`
}

// handleListMyMailListMessages 返回当前用户可见的群邮件，作为群聊时间线；q 可检索全部历史。
func (s *Server) handleListMyMailListMessages(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "无效的邮件群 ID")
		return
	}
	l, err := s.store.GetMailListByID(r.Context(), id)
	if err != nil {
		writeErr(w, http.StatusNotFound, "邮件群不存在")
		return
	}
	uid := currentUserID(r)
	if l.OwnerID != uid {
		email, emailErr := s.store.GetUserEmail(r.Context(), uid)
		if emailErr != nil || !s.isListMember(r, l.ID, email) {
			writeErr(w, http.StatusForbidden, "仅群成员可查看")
			return
		}
	}
	items, err := s.store.ListMailsByGroupAddr(r.Context(), uid, l.Address, r.URL.Query().Get("q"), 100)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "查询聊天记录失败")
		return
	}
	baseViews := s.toListView(items, s.threadInfo(r, items))
	ids := make([]int64, len(items))
	for i := range items {
		ids[i] = items[i].ID
	}
	filesByMail, _ := s.store.ListMailAttachmentNames(r.Context(), uid, ids)
	views := make([]mailListMessageView, len(items))
	for i := range baseViews {
		body := []rune(strings.TrimSpace(items[i].BodyText))
		if len(body) > 10000 {
			body = append(body[:10000], '…')
		}
		baseViews[i].Snippet = string(body)
		files := filesByMail[items[i].ID]
		if files == nil {
			files = []string{}
		}
		views[i] = mailListMessageView{mailListView: baseViews[i], Files: files}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"items": views,
	})
}

func (s *Server) isListMember(r *http.Request, listID int64, email string) bool {
	if email == "" {
		return false
	}
	ok, err := s.store.IsListMember(r.Context(), listID, email)
	return err == nil && ok
}

// handleRemoveMyMailListMember 群主移除成员。
func (s *Server) handleRemoveMyMailListMember(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "无效的邮件群 ID")
		return
	}
	memberID, err := strconv.ParseInt(r.PathValue("memberId"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "无效的成员 ID")
		return
	}
	if _, ok := s.requireListOwner(w, r, id); !ok {
		return
	}
	m, err := s.store.GetListMemberByID(r.Context(), memberID)
	if err != nil {
		writeErr(w, http.StatusNotFound, "成员不存在")
		return
	}
	if m.ListID != id {
		writeErr(w, http.StatusBadRequest, "成员不属于该邮件群")
		return
	}
	if err := s.store.DeleteListMember(r.Context(), currentUserID(r), memberID); err != nil {
		writeErr(w, http.StatusInternalServerError, "移除成员失败")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"deleted": true})
}

// handleLeaveMyMailList 成员退出邮件群(群主不可退出,只能解散)。
func (s *Server) handleLeaveMyMailList(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "无效的邮件群 ID")
		return
	}
	l, err := s.store.GetMailListByID(r.Context(), id)
	if err != nil {
		writeErr(w, http.StatusNotFound, "邮件群不存在")
		return
	}
	uid := currentUserID(r)
	if l.OwnerID == uid {
		writeErr(w, http.StatusBadRequest, "群主不能退出,请解散邮件群")
		return
	}
	email, err := s.store.GetUserEmail(r.Context(), uid)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "查询邮箱失败")
		return
	}
	if err := s.store.RemoveListMemberByAddress(r.Context(), uid, id, email); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeErr(w, http.StatusBadRequest, "你不在该邮件群中")
			return
		}
		writeErr(w, http.StatusInternalServerError, "退出失败")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"left": true})
}

// handleDeleteMyMailList 群主解散邮件群(级联移除成员与申请)。
func (s *Server) handleDeleteMyMailList(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "无效的邮件群 ID")
		return
	}
	if _, ok := s.requireListOwner(w, r, id); !ok {
		return
	}
	if err := s.store.DeleteMailList(r.Context(), currentUserID(r), id); err != nil {
		writeErr(w, http.StatusInternalServerError, "解散邮件群失败")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"deleted": true})
}

// ─── 邮件群「微信群化」:群信息/成员添加/个性化设置/@提醒/清空与删除群聊 ───

// handleUpdateMyMailList 修改群名称/公告/改名权限开关/入群审核开关。
// 权限:群名与公告默认成员可改;开启 rename_by_manager_only 或含管理项时仅群主/群管理员。
func (s *Server) handleUpdateMyMailList(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "无效的邮件群 ID")
		return
	}
	l, err := s.store.GetMailListByID(r.Context(), id)
	if err != nil {
		writeErr(w, http.StatusNotFound, "邮件群不存在")
		return
	}
	uid := currentUserID(r)
	manager, mErr := s.store.IsListManager(r.Context(), id, uid)
	if mErr != nil {
		writeErr(w, http.StatusInternalServerError, "查询权限失败")
		return
	}
	var req struct {
		Name                 *string `json:"name"`
		Announcement         *string `json:"announcement"`
		JoinApprovalRequired *bool   `json:"join_approval_required"`
		RenameByManagerOnly  *bool   `json:"rename_by_manager_only"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "请求体格式错误")
		return
	}
	if req.Name != nil && len(*req.Name) > 100 {
		writeErr(w, http.StatusBadRequest, "群名称过长")
		return
	}
	if req.Announcement != nil && len(*req.Announcement) > 2000 {
		writeErr(w, http.StatusBadRequest, "群公告过长")
		return
	}
	// 非管理身份时须为群成员
	if !manager {
		email, eErr := s.store.GetUserEmail(r.Context(), uid)
		if eErr != nil || !s.isListMember(r, id, email) {
			writeErr(w, http.StatusForbidden, "仅群成员可修改群信息")
			return
		}
	}
	// 群公告仅群主/群管理员可改
	if req.Announcement != nil && !manager {
		writeErr(w, http.StatusForbidden, "仅群主或群管理员可修改群公告")
		return
	}
	// 管理开关(入群审核/改名权限)仅群主/群管理员可操作
	if (req.JoinApprovalRequired != nil || req.RenameByManagerOnly != nil) && !manager {
		writeErr(w, http.StatusForbidden, "仅群主或群管理员可修改该设置")
		return
	}
	// 群名:开启「仅群主/群管理员可改名」时仅管理可改;否则成员也可改
	if req.Name != nil && !manager && l.RenameByManagerOnly {
		writeErr(w, http.StatusForbidden, "仅群主或群管理员可修改群名称")
		return
	}
	// 群名开关本身仅群主可改(群管理员不能把改名权限开放给全员)
	if req.RenameByManagerOnly != nil && l.OwnerID != uid {
		writeErr(w, http.StatusForbidden, "仅群主可修改群名权限开关")
		return
	}
	name, announcement := l.Name, l.Announcement
	if req.Name != nil {
		name = strings.TrimSpace(*req.Name)
	}
	if req.Announcement != nil {
		announcement = strings.TrimSpace(*req.Announcement)
	}
	if err := s.store.UpdateMailListMeta(r.Context(), uid, id, name, announcement); err != nil {
		writeErr(w, http.StatusInternalServerError, "修改邮件群信息失败")
		return
	}
	if req.JoinApprovalRequired != nil {
		if err := s.store.SetListJoinApproval(r.Context(), uid, id, *req.JoinApprovalRequired); err != nil {
			writeErr(w, http.StatusInternalServerError, "修改入群审核设置失败")
			return
		}
	}
	if req.RenameByManagerOnly != nil {
		if err := s.store.SetListRenamePolicy(r.Context(), uid, id, *req.RenameByManagerOnly); err != nil {
			writeErr(w, http.StatusInternalServerError, "修改群名权限设置失败")
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]bool{"updated": true})
}

// handleTransferMyMailList 群主转让:群主选择群内指定成员(单个)接任群主。
func (s *Server) handleTransferMyMailList(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "无效的邮件群 ID")
		return
	}
	if _, ok := s.requireListOwner(w, r, id); !ok {
		return
	}
	var req struct {
		MemberID int64 `json:"member_id"`
	}
	if err := decodeJSON(r, &req); err != nil || req.MemberID <= 0 {
		writeErr(w, http.StatusBadRequest, "请选择接任群主的成员")
		return
	}
	if err := s.store.TransferMailListOwner(r.Context(), currentUserID(r), id, req.MemberID); err != nil {
		if errors.Is(err, store.ErrMailListTransfer) {
			writeErr(w, http.StatusBadRequest, "仅本站用户成员可接任群主")
			return
		}
		if errors.Is(err, store.ErrNotFound) {
			writeErr(w, http.StatusBadRequest, "成员不存在或不可转让")
			return
		}
		writeErr(w, http.StatusInternalServerError, "群主转让失败")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"transferred": true})
}

// handleSetMyMailListAdmins 批量设置群管理员(群主权限):member_ids 为管理员成员 ID 集合,
// 未列入的现有管理员自动降为普通成员;群主(role=owner)不受影响。
func (s *Server) handleSetMyMailListAdmins(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "无效的邮件群 ID")
		return
	}
	if _, ok := s.requireListOwner(w, r, id); !ok {
		return
	}
	var req struct {
		MemberIDs []int64 `json:"member_ids"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "请求体格式错误")
		return
	}
	if err := s.store.SetListAdmins(r.Context(), currentUserID(r), id, req.MemberIDs); err != nil {
		writeErr(w, http.StatusInternalServerError, "设置群管理员失败")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"updated": true})
}

// handleAddMyMailListMember 手动添加成员(群主与普通成员均可,对标微信群聊邀请入群)。
func (s *Server) handleAddMyMailListMember(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "无效的邮件群 ID")
		return
	}
	l, err := s.store.GetMailListByID(r.Context(), id)
	if err != nil {
		writeErr(w, http.StatusNotFound, "邮件群不存在")
		return
	}
	uid := currentUserID(r)
	// 成员身份校验:群主或群成员可添加
	if l.OwnerID != uid {
		email, err := s.store.GetUserEmail(r.Context(), uid)
		if err != nil || !s.isListMember(r, id, email) {
			writeErr(w, http.StatusForbidden, "仅群成员可添加人员")
			return
		}
	}
	var req struct {
		Address string `json:"address"`
	}
	if err := decodeJSON(r, &req); err != nil || req.Address == "" {
		writeErr(w, http.StatusBadRequest, "请提供成员地址")
		return
	}
	if err := domain.ValidateAddress(req.Address); err != nil {
		writeErr(w, http.StatusBadRequest, "无效的成员地址")
		return
	}
	manager, _ := s.store.IsListManager(r.Context(), id, uid)
	plain, hash, err := invitationToken()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "生成邀请链接失败")
		return
	}
	inv, err := s.store.CreateMailListInvitation(r.Context(), uid, id, strings.ToLower(strings.TrimSpace(req.Address)), hash, manager, time.Now().Add(7*24*time.Hour))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "创建邀请失败")
		return
	}
	url := strings.TrimRight(s.cfg.Server.PublicURL, "/") + "/group-invite/" + plain
	writeJSON(w, http.StatusOK, map[string]any{"invitation": inv, "url": url, "pending_accept": true})
}

// handleGetMyMailListSettings 返回当前用户对某邮件群的个性化设置。
func (s *Server) handleGetMyMailListSettings(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "无效的邮件群 ID")
		return
	}
	if _, err := s.store.GetMailListByID(r.Context(), id); err != nil {
		writeErr(w, http.StatusNotFound, "邮件群不存在")
		return
	}
	st, err := s.store.GetListSettings(r.Context(), id, currentUserID(r))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "查询设置失败")
		return
	}
	writeJSON(w, http.StatusOK, st)
}

// handleUpdateMyMailListSettings 保存当前用户对某邮件群的个性化设置
// (备注/本群昵称/免打扰/置顶/显示成员昵称,对标微信群聊设置)。
func (s *Server) handleUpdateMyMailListSettings(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "无效的邮件群 ID")
		return
	}
	if _, err := s.store.GetMailListByID(r.Context(), id); err != nil {
		writeErr(w, http.StatusNotFound, "邮件群不存在")
		return
	}
	var req store.ListSettings
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "请求体格式错误")
		return
	}
	if len(req.Note) > 200 || len(req.Nickname) > 50 {
		writeErr(w, http.StatusBadRequest, "备注或昵称过长")
		return
	}
	req.ListID = id
	req.UserID = currentUserID(r)
	if err := s.store.UpsertListSettings(r.Context(), req.UserID, id, req.UserID, &req); err != nil {
		writeErr(w, http.StatusInternalServerError, "保存设置失败")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"saved": true})
}

// handleClearMyMailListChat 清空聊天记录:把当前用户与该群相关的邮件全部移入垃圾箱
// (仅清除自己的,群与成员身份不受影响)。
func (s *Server) handleClearMyMailListChat(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "无效的邮件群 ID")
		return
	}
	l, err := s.store.GetMailListByID(r.Context(), id)
	if err != nil {
		writeErr(w, http.StatusNotFound, "邮件群不存在")
		return
	}
	uid := currentUserID(r)
	u, domainName, err := s.store.GetUserByEmail(r.Context(), claimsFrom(r).Email)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "查询用户失败")
		return
	}
	ms, err := s.store.ListMailIDsByGroupAddr(r.Context(), uid, l.Address)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "查询聊天记录失败")
		return
	}
	moved := 0
	for _, m := range ms {
		newRel, mErr := s.storage.MoveMessage(domainName, u.LocalPart, m.MaildirRel, "Trash")
		if mErr != nil {
			s.logger.Warn("清空群聊邮件失败(跳过)", "id", m.ID, "error", mErr)
			continue
		}
		if _, mErr := s.store.MoveMail(r.Context(), uid, uid, m.ID, "trash"); mErr != nil {
			s.logger.Warn("清空群聊更新索引失败(跳过)", "id", m.ID, "error", mErr)
			continue
		}
		_ = s.store.UpdateMaildirRel(r.Context(), uid, uid, m.ID, newRel)
		moved++
	}
	writeJSON(w, http.StatusOK, map[string]int{"cleared": moved})
}

// handleDeleteMyMailListChat 删除群聊:成员=退出群+清空本地群邮件+清理设置;
// 群主=解散群+清空本地群邮件+清理设置。与「清空聊天记录」的区别:同时离开/解散群。
func (s *Server) handleDeleteMyMailListChat(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "无效的邮件群 ID")
		return
	}
	l, err := s.store.GetMailListByID(r.Context(), id)
	if err != nil {
		writeErr(w, http.StatusNotFound, "邮件群不存在")
		return
	}
	uid := currentUserID(r)
	email, err := s.store.GetUserEmail(r.Context(), uid)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "查询邮箱失败")
		return
	}
	if l.OwnerID == uid {
		// 群主:解散群(级联移除成员与申请)
		if err := s.store.DeleteMailList(r.Context(), uid, id); err != nil {
			writeErr(w, http.StatusInternalServerError, "解散邮件群失败")
			return
		}
	} else {
		// 普通成员:退出群
		if err := s.store.RemoveListMemberByAddress(r.Context(), uid, id, email); err != nil {
			writeErr(w, http.StatusInternalServerError, "退出邮件群失败")
			return
		}
	}
	// 清空本地聊天记录
	u, domainName, err := s.store.GetUserByEmail(r.Context(), claimsFrom(r).Email)
	if err == nil {
		if ms, qErr := s.store.ListMailIDsByGroupAddr(r.Context(), uid, l.Address); qErr == nil {
			for _, m := range ms {
				if newRel, mErr := s.storage.MoveMessage(domainName, u.LocalPart, m.MaildirRel, "Trash"); mErr == nil {
					if _, mErr := s.store.MoveMail(r.Context(), uid, uid, m.ID, "trash"); mErr == nil {
						_ = s.store.UpdateMaildirRel(r.Context(), uid, uid, m.ID, newRel)
					}
				}
			}
		}
	}
	// 清理本地设置
	_ = s.store.DeleteListSettings(r.Context(), uid, id, uid)
	writeJSON(w, http.StatusOK, map[string]bool{"deleted": true})
}

// handleListMyMentions 返回当前用户的 @成员提醒(未读在前,最多 30 条)。
func (s *Server) handleListMyMentions(w http.ResponseWriter, r *http.Request) {
	ms, err := s.store.ListMyMentions(r.Context(), currentUserID(r), 30)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "查询提醒失败")
		return
	}
	writeJSON(w, http.StatusOK, ms)
}

// handleMarkMyMentionsRead 将 @提醒标记为已读(不传 ids 时全部已读)。
func (s *Server) handleMarkMyMentionsRead(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Ids []int64 `json:"ids"`
	}
	_ = decodeJSON(r, &req) // 空请求体也允许(全部已读)
	if err := s.store.MarkMentionsRead(r.Context(), currentUserID(r), currentUserID(r), req.Ids); err != nil {
		writeErr(w, http.StatusInternalServerError, "标记已读失败")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"read": true})
}
