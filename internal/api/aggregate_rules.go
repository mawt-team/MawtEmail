package api

import (
	"fmt"
	"net/http"
	"sort"
	"strconv"

	"github.com/mawtemail/mawtemail/internal/store"
)

// aggregateAccountView 是前端弹窗左侧账号视图。
type aggregateAccountView struct {
	ID        int64  `json:"id"`         // 0=本地账号,>0=外部账号ID
	Name      string `json:"name"`       // 账号邮箱/展示名
	RuleCount int    `json:"rule_count"` // 当前规则数
	MaxRules  int    `json:"max_rules"`  // 上限
}

// aggregateRuleView 是前端弹窗右侧单条规则视图。
type aggregateRuleView struct {
	ID        int64  `json:"id"`
	AccountID int64  `json:"account_id"`
	Field     string `json:"field"`
	Pattern   string `json:"pattern"`
	Name      string `json:"name"` // 规则名(创建时可命名;系统生成的为默认名)
	SortOrder int    `json:"sort_order"`
}

// aggregateRulesResp 是按账号分组的聚合规则响应。
type aggregateRulesResp struct {
	Accounts []aggregateAccountView `json:"accounts"`
	Rules    []aggregateRuleView    `json:"rules"`
}

// handleListAggregateRules 返回当前用户按账号分组的聚合规则。
// 若某账号尚无系统规则且该账号有邮件历史，则自动触发一次生成。
func (s *Server) handleListAggregateRules(w http.ResponseWriter, r *http.Request) {
	uid := currentUserID(r)
	ctx := r.Context()

	// 获取本地账号邮箱地址。
	localAddr := ""
	if u := s.currentUser(r); u != nil {
		if d, err := s.store.GetDomainByID(ctx, u.DomainID); err == nil {
			localAddr = fmt.Sprintf("%s@%s", u.LocalPart, d.Name)
		}
	}

	// 获取外部账号列表。
	externals, err := s.store.ListExternalAccounts(ctx, uid)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "查询外部账号失败")
		return
	}

	// 获取生效上限(0=不限)。
	maxRules := 0
	if u := s.currentUser(r); u != nil {
		maxRules = limitValueInt(u.MaxAggregateRules, 0)
	}

	// 确保每个启用账号都有系统规则生成(本地+外部)。
	_ = s.store.GenerateAggregateRulesFromHistory(ctx, uid, maxRules)

	// 重新拉取规则。
	rules, err := s.store.ListAggregateRules(ctx, uid)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "查询聚合规则失败")
		return
	}

	// 按账号分组统计。
	byAccount := map[int64][]store.AggregateRule{}
	for _, ru := range rules {
		byAccount[ru.AccountID] = append(byAccount[ru.AccountID], ru)
	}

	// 构造账号视图：本地账号始终显示，外部账号仅显示启用且存在规则或存在邮件历史的。
	accounts := []aggregateAccountView{{ID: 0, Name: localAddr, RuleCount: len(byAccount[0]), MaxRules: maxRules}}
	for _, ext := range externals {
		if !ext.Enabled {
			continue
		}
		accounts = append(accounts, aggregateAccountView{
			ID:        ext.ID,
			Name:      ext.Username,
			RuleCount: len(byAccount[ext.ID]),
			MaxRules:  maxRules,
		})
	}

	// 账号按 ID 排序(本地 0 在前)。
	sort.Slice(accounts, func(i, j int) bool { return accounts[i].ID < accounts[j].ID })

	// 构造规则视图。
	outRules := make([]aggregateRuleView, 0, len(rules))
	for _, ru := range rules {
		outRules = append(outRules, aggregateRuleView{
			ID:        ru.ID,
			AccountID: ru.AccountID,
			Field:     ru.Field,
			Pattern:   ru.Pattern,
			Name:      ru.Name,
			SortOrder: ru.SortOrder,
		})
	}

	writeJSON(w, http.StatusOK, aggregateRulesResp{Accounts: accounts, Rules: outRules})
}

// handleCreateAggregateRule 允许用户从右键菜单手动创建聚合规则。
// 请求体: {"account_id":0,"field":"from|subject","pattern":"...","name":"..."}。
// 系统仍会自动生成历史规则，但用户可补充自定义规则。
func (s *Server) handleCreateAggregateRule(w http.ResponseWriter, r *http.Request) {
	uid := currentUserID(r)
	var req struct {
		AccountID int64  `json:"account_id"`
		Field     string `json:"field"`
		Pattern   string `json:"pattern"`
		Name      string `json:"name"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "请求体格式错误")
		return
	}
	switch req.Field {
	case "from", "subject":
	default:
		writeErr(w, http.StatusBadRequest, "无效的匹配字段")
		return
	}
	if req.Pattern == "" {
		writeErr(w, http.StatusBadRequest, "请提供匹配内容")
		return
	}
	if req.Name == "" {
		req.Name = req.Pattern
	}

	// 额度检查
	if u := s.currentUser(r); u != nil {
		if max := limitValueInt(u.MaxAggregateRules, 0); max > 0 {
			cnt, _ := s.store.CountAggregateRulesByAccount(r.Context(), uid, req.AccountID)
			if cnt >= max {
				writeErr(w, http.StatusBadRequest, fmt.Sprintf("聚合规则已达上限 %d 条", max))
				return
			}
		}
	}

	// 取当前最大排序号，追加到末尾
	maxOrder := 0
	if rules, err := s.store.ListAggregateRulesByAccount(r.Context(), uid, req.AccountID); err == nil {
		for _, ru := range rules {
			if ru.SortOrder > maxOrder {
				maxOrder = ru.SortOrder
			}
		}
	}

	rule, err := s.store.CreateAggregateRule(r.Context(), uid, &store.AggregateRule{
		UserID:    uid,
		AccountID: req.AccountID,
		Name:      req.Name,
		Field:     req.Field,
		Pattern:   req.Pattern,
		Active:    true,
		IsSystem:  false,
		SortOrder: maxOrder + 1,
	})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "创建聚合规则失败")
		return
	}
	writeJSON(w, http.StatusOK, aggregateRuleView{
		ID:        rule.ID,
		AccountID: rule.AccountID,
		Field:     rule.Field,
		Pattern:   rule.Pattern,
		Name:      rule.Name,
		SortOrder: rule.SortOrder,
	})
}

// handleUpdateAggregateRuleOrder 批量更新规则排序(同账号内)。
// 请求体: [{"id":1,"sort_order":0},{"id":2,"sort_order":1},...]
func (s *Server) handleUpdateAggregateRuleOrder(w http.ResponseWriter, r *http.Request) {
	uid := currentUserID(r)
	var req []struct {
		ID        int64 `json:"id"`
		SortOrder int   `json:"sort_order"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "请求体格式错误")
		return
	}
	for _, it := range req {
		if it.ID <= 0 {
			continue
		}
		if err := s.store.UpdateAggregateRuleOrder(r.Context(), uid, uid, it.ID, it.SortOrder); err != nil {
			writeErr(w, http.StatusInternalServerError, "更新排序失败")
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// handleDeleteAggregateRule 删除聚合规则(支持系统规则删除)。
func (s *Server) handleDeleteAggregateRule(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "无效的规则 ID")
		return
	}
	uid := currentUserID(r)
	if err := s.store.DeleteAggregateRule(r.Context(), uid, id, uid); err != nil {
		writeErr(w, http.StatusInternalServerError, "删除规则失败")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"deleted": true})
}
