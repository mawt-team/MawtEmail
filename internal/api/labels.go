package api

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/mawtemail/mawtemail/internal/store"
)

// labelRequest 是标签创建/更新请求体。GroupID 为 0 表示未分组。
type labelRequest struct {
	Name      string `json:"name"`
	Color     string `json:"color"`
	Group     string `json:"group"`       // 兼容旧字段:按分组名查找/创建分组
	GroupID   *int64 `json:"group_id"`    // 优先使用;缺省时回落 Group 名
	AccountID *int64 `json:"account_id"`  // 所属邮箱账号:0=本地,>0=外部账号ID;缺省按 group 推导或本地账号
	IsVisible *bool  `json:"is_visible"`  // 缺省视为可见
}

// labelGroupRequest 是标签分组创建/更新请求体。
type labelGroupRequest struct {
	Name      string `json:"name"`
	AccountID *int64 `json:"account_id"` // 所属邮箱账号:0=本地,>0=外部账号ID
	IsVisible *bool  `json:"is_visible"`
}

// reorderRequest 是拖拽排序请求体。GroupID 为 nil 时不改分组归属。
type reorderRequest struct {
	IDs       []int64 `json:"ids"`
	GroupID   *int64  `json:"group_id"`
	AccountID *int64  `json:"account_id"`
}

// parseAccountID 从查询参数解析邮箱账号ID,缺省返回 0(本地账号)。
func parseAccountID(r *http.Request) int64 {
	v := r.URL.Query().Get("account_id")
	if v == "" {
		return 0
	}
	id, _ := strconv.ParseInt(v, 10, 64)
	if id < 0 {
		return 0
	}
	return id
}

// handleListLabels 返回当前用户某邮箱账号下的全部标签(带邮件计数)。
func (s *Server) handleListLabels(w http.ResponseWriter, r *http.Request) {
	labels, err := s.store.ListLabels(r.Context(), currentUserID(r), parseAccountID(r))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "查询标签失败")
		return
	}
	writeList(w, labels)
}

// resolveLabelInput 校验请求体并解析出 store 层写入结构。
// group_id 缺省时按 group 名查找同名分组,不存在则自动创建(兼容旧客户端)。
// account_id 缺省时优先继承分组所属账号,否则默认为本地账号(0)。
func (s *Server) resolveLabelInput(r *http.Request, req labelRequest) (store.LabelInput, error) {
	in := store.LabelInput{
		Name:      strings.TrimSpace(req.Name),
		Color:     req.Color,
		IsVisible: req.IsVisible == nil || *req.IsVisible,
	}
	if in.Name == "" || len(in.Name) > 32 {
		return in, errors.New("标签名长度 1-32")
	}
	if !validLabelColor(in.Color) {
		in.Color = "#3b82f6"
	}
	uid := currentUserID(r)

	// 1) 确定账号:请求显式指定 > 从 group_id 推导 > 本地账号(0)
	accountID := int64(0)
	if req.AccountID != nil {
		accountID = *req.AccountID
		if accountID < 0 {
			accountID = 0
		}
	}
	// 账号归属校验:外部账号 ID 必须是当前用户自己的(防写入任意账号 ID 造成数据污染)
	if accountID > 0 {
		accs, err := s.store.ListExternalAccounts(r.Context(), uid)
		if err != nil {
			return in, errors.New("查询外部账号失败")
		}
		owned := false
		for _, a := range accs {
			if a.ID == accountID {
				owned = true
				break
			}
		}
		if !owned {
			return in, errors.New("账号不存在")
		}
	}

	// 2) 处理 group_id
	if req.GroupID != nil {
		in.GroupID = *req.GroupID
		// 若未显式指定 account_id,从分组推导
		if req.AccountID == nil && in.GroupID > 0 {
			g, err := s.store.GetLabelGroup(r.Context(), uid, in.GroupID)
			if err != nil {
				return in, errors.New("分组不存在")
			}
			accountID = g.AccountID
		}
		in.AccountID = accountID
		return in, nil
	}

	// 3) 按分组名查找/创建
	name := strings.TrimSpace(req.Group)
	if name == "" {
		in.AccountID = accountID
		return in, nil
	}
	if len(name) > 32 {
		return in, errors.New("分组名长度 0-32")
	}
	groups, err := s.store.ListLabelGroups(r.Context(), uid, accountID)
	if err != nil {
		return in, err
	}
	for _, g := range groups {
		if strings.EqualFold(g.Name, name) {
			in.GroupID = g.ID
			in.AccountID = accountID
			return in, nil
		}
	}
	g, err := s.store.CreateLabelGroup(r.Context(), uid, uid, accountID, name)
	if err != nil {
		return in, err
	}
	in.GroupID = g.ID
	in.AccountID = accountID
	return in, nil
}

// handleCreateLabel 创建标签(名称必填,颜色默认,可指定分组与可见性)。
func (s *Server) handleCreateLabel(w http.ResponseWriter, r *http.Request) {
	var req labelRequest
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "请求体格式错误")
		return
	}
	in, err := s.resolveLabelInput(r, req)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	l, err := s.store.CreateLabel(r.Context(), currentUserID(r), currentUserID(r), in)
	if errors.Is(err, store.ErrConflict) {
		writeErr(w, http.StatusConflict, "同名标签已存在")
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "创建标签失败")
		return
	}
	writeJSON(w, http.StatusOK, l)
}

// handleUpdateLabel 更新标签名称/颜色/分组/可见性。
func (s *Server) handleUpdateLabel(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "无效的标签 ID")
		return
	}
	var req labelRequest
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "请求体格式错误")
		return
	}
	// 局部更新:未提供的字段沿用现值
	accountID := parseAccountID(r)
	if req.AccountID != nil {
		accountID = *req.AccountID
		if accountID < 0 {
			accountID = 0
		}
	}
	cur, err := s.store.GetLabel(r.Context(), currentUserID(r), accountID, id)
	if errors.Is(err, store.ErrNotFound) {
		writeErr(w, http.StatusNotFound, "标签不存在")
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "查询标签失败")
		return
	}
	if strings.TrimSpace(req.Name) == "" {
		req.Name = cur.Name
	}
	if !validLabelColor(req.Color) {
		req.Color = cur.Color
	}
	if req.GroupID == nil && strings.TrimSpace(req.Group) == "" {
		req.GroupID = &cur.GroupID
	}
	if req.IsVisible == nil {
		req.IsVisible = &cur.IsVisible
	}
	in, err := s.resolveLabelInput(r, req)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := s.store.UpdateLabel(r.Context(), currentUserID(r), currentUserID(r), id, in); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeErr(w, http.StatusNotFound, "标签不存在")
			return
		}
		if errors.Is(err, store.ErrConflict) {
			writeErr(w, http.StatusConflict, "同名标签已存在")
			return
		}
		writeErr(w, http.StatusInternalServerError, "更新标签失败")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"updated": true})
}

// handleDeleteLabel 删除标签(关联一并软删)。
func (s *Server) handleDeleteLabel(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "无效的标签 ID")
		return
	}
	accountID := parseAccountID(r)
	if err := s.store.DeleteLabel(r.Context(), currentUserID(r), currentUserID(r), accountID, id); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeErr(w, http.StatusNotFound, "标签不存在")
			return
		}
		writeErr(w, http.StatusInternalServerError, "删除标签失败")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"deleted": true})
}

// handleReorderLabels 按传入顺序重排标签,可同时整体移动到目标分组。
func (s *Server) handleReorderLabels(w http.ResponseWriter, r *http.Request) {
	var req reorderRequest
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "请求体格式错误")
		return
	}
	group := int64(-1) // -1=不改分组
	if req.GroupID != nil {
		group = *req.GroupID
	}
	accountID := int64(0)
	if req.AccountID != nil {
		accountID = *req.AccountID
	}
	if err := s.store.ReorderLabels(r.Context(), currentUserID(r), currentUserID(r), accountID, group, req.IDs); err != nil {
		writeErr(w, http.StatusInternalServerError, "排序失败")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"updated": true})
}

// handleListLabelGroups 返回当前用户的标签分组。
func (s *Server) handleListLabelGroups(w http.ResponseWriter, r *http.Request) {
	groups, err := s.store.ListLabelGroups(r.Context(), currentUserID(r), parseAccountID(r))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "查询标签组失败")
		return
	}
	writeList(w, groups)
}

// handleCreateLabelGroup 创建标签分组。
func (s *Server) handleCreateLabelGroup(w http.ResponseWriter, r *http.Request) {
	var req labelGroupRequest
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "请求体格式错误")
		return
	}
	req.Name = strings.TrimSpace(req.Name)
	if req.Name == "" || len(req.Name) > 32 {
		writeErr(w, http.StatusBadRequest, "分组名长度 1-32")
		return
	}
	accountID := int64(0)
	if req.AccountID != nil {
		accountID = *req.AccountID
	}
	g, err := s.store.CreateLabelGroup(r.Context(), currentUserID(r), currentUserID(r), accountID, req.Name)
	if errors.Is(err, store.ErrConflict) {
		writeErr(w, http.StatusConflict, "同名分组已存在")
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "创建标签组失败")
		return
	}
	writeJSON(w, http.StatusOK, g)
}

// handleUpdateLabelGroup 重命名分组并设置可见性。
func (s *Server) handleUpdateLabelGroup(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "无效的分组 ID")
		return
	}
	var req labelGroupRequest
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "请求体格式错误")
		return
	}
	accountID := int64(0)
	if req.AccountID != nil {
		accountID = *req.AccountID
	}
	groups, err := s.store.ListLabelGroups(r.Context(), currentUserID(r), accountID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "查询标签组失败")
		return
	}
	var cur *store.LabelGroup
	for i := range groups {
		if groups[i].ID == id {
			cur = &groups[i]
			break
		}
	}
	if cur == nil {
		writeErr(w, http.StatusNotFound, "分组不存在")
		return
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		name = cur.Name
	}
	if len(name) > 32 {
		writeErr(w, http.StatusBadRequest, "分组名长度 1-32")
		return
	}
	visible := cur.IsVisible
	if req.IsVisible != nil {
		visible = *req.IsVisible
	}
	if err := s.store.UpdateLabelGroup(r.Context(), currentUserID(r), currentUserID(r), accountID, id, name, visible); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeErr(w, http.StatusNotFound, "分组不存在")
			return
		}
		if errors.Is(err, store.ErrConflict) {
			writeErr(w, http.StatusConflict, "同名分组已存在")
			return
		}
		writeErr(w, http.StatusInternalServerError, "更新标签组失败")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"updated": true})
}

// handleDeleteLabelGroup 删除分组(组内标签落回未分组)。
func (s *Server) handleDeleteLabelGroup(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "无效的分组 ID")
		return
	}
	if err := s.store.DeleteLabelGroup(r.Context(), currentUserID(r), currentUserID(r), parseAccountID(r), id); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeErr(w, http.StatusNotFound, "分组不存在")
			return
		}
		writeErr(w, http.StatusInternalServerError, "删除标签组失败")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"deleted": true})
}

// handleReorderLabelGroups 按传入顺序重排分组。
func (s *Server) handleReorderLabelGroups(w http.ResponseWriter, r *http.Request) {
	var req reorderRequest
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "请求体格式错误")
		return
	}
	accountID := int64(0)
	if req.AccountID != nil {
		accountID = *req.AccountID
	}
	if err := s.store.ReorderLabelGroups(r.Context(), currentUserID(r), currentUserID(r), accountID, req.IDs); err != nil {
		writeErr(w, http.StatusInternalServerError, "排序失败")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"updated": true})
}

// handleListMailsByLabel 分页列出某标签下的邮件。
func (s *Server) handleListMailsByLabel(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "无效的标签 ID")
		return
	}
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	size, _ := strconv.Atoi(r.URL.Query().Get("size"))
	items, total, err := s.store.ListMailsByLabel(r.Context(), currentUserID(r), id, page, size)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "查询邮件失败")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"items": s.toListView(items, s.threadInfo(r, items)),
		"total": total,
	})
}

// validLabelColor 校验标签颜色为 #RRGGBB 格式。
func validLabelColor(c string) bool {
	if len(c) != 7 || c[0] != '#' {
		return false
	}
	for _, ch := range c[1:] {
		if !((ch >= '0' && ch <= '9') || (ch >= 'a' && ch <= 'f') || (ch >= 'A' && ch <= 'F')) {
			return false
		}
	}
	return true
}
