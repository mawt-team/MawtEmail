package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/mawtemail/mawtemail/internal/domain"
)

// handleGetPrefs 返回当前用户自动化偏好。
// 若 URL 带 account_id,则把 delay_send/blacklist/whitelist/auto_reply/forward 覆盖为该账号的值,
// 前端可直接沿用旧字段读取逻辑。
func (s *Server) handleGetPrefs(w http.ResponseWriter, r *http.Request) {
	p, err := s.store.GetUserPrefs(r.Context(), currentUserID(r))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "查询偏好失败")
		return
	}
	accountKey := accountKeyFromRequest(r)
	p.DelaySendMinutes = p.DelaySendMinutesFor(accountKey)
	p.Blacklist = jsonArrString(p.BlacklistFor(accountKey))
	p.Whitelist = jsonArrString(p.WhitelistFor(accountKey))
	p.AutoReplyEnabled, p.AutoReplySubject, p.AutoReplyBody = p.AutoReplyFor(accountKey)
	p.ForwardEnabled, p.ForwardAddress = p.ForwardFor(accountKey)
	if p.ArchiveDays <= 0 {
		p.ArchiveDays = 30 // 默认归档保留天数
	}
	writeJSON(w, http.StatusOK, p)
}

// jsonArrString 把字符串切片序列化为 JSON 数组字符串,空切片返回 "[]"。
func jsonArrString(arr []string) string {
	if arr == nil {
		arr = []string{}
	}
	b, _ := json.Marshal(arr)
	return string(b)
}

// handlePutPrefs 保存当前用户偏好(局部更新语义)。
// 请求体只需带要改的字段:先取现值,再把请求 JSON 反序列化到现值上,
// 未出现的字段保持原样。这样任何调用方只传一两个字段也不会清空其他偏好。
func (s *Server) handlePutPrefs(w http.ResponseWriter, r *http.Request) {
	cur, err := s.store.GetUserPrefs(r.Context(), currentUserID(r))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "查询偏好失败")
		return
	}
	if err := decodeJSON(r, cur); err != nil {
		writeErr(w, http.StatusBadRequest, "请求体格式错误")
		return
	}
	req := cur
	accountKey := accountKeyFromRequest(r)
	// 把请求中的账号级全局字段写入对应 account JSON,本地账号同时回写旧 scalar 字段
	var blacklistArr, whitelistArr []string
	_ = json.Unmarshal([]byte(req.Blacklist), &blacklistArr)
	_ = json.Unmarshal([]byte(req.Whitelist), &whitelistArr)
	req.SetDelaySendMinutesFor(accountKey, req.DelaySendMinutes)
	req.SetBlacklistFor(accountKey, blacklistArr)
	req.SetWhitelistFor(accountKey, whitelistArr)
	// 自动回复主题防邮件头注入:剥离 CR/LF 并限制长度
	req.AutoReplySubject = strings.TrimSpace(
		strings.ReplaceAll(strings.ReplaceAll(req.AutoReplySubject, "\r", ""), "\n", ""))
	if len(req.AutoReplySubject) > 200 {
		req.AutoReplySubject = req.AutoReplySubject[:200]
	}
	req.SetAutoReplyFor(accountKey, req.AutoReplyEnabled, req.AutoReplySubject, req.AutoReplyBody)
	req.SetForwardFor(accountKey, req.ForwardEnabled, req.ForwardAddress)
	if req.ForwardEnabled && req.ForwardAddress != "" {
		if err := domain.ValidateAddress(req.ForwardAddress); err != nil {
			writeErr(w, http.StatusBadRequest, "无效的转发地址")
			return
		}
	}
	// 头像为客户端缩图后的 data URL,限制上限防止滥用
	if len(req.Avatar) > 256*1024 {
		writeErr(w, http.StatusBadRequest, "头像过大")
		return
	}
	if req.MfaPolicy == "" {
		req.MfaPolicy = "off"
	}
	switch req.MfaPolicy {
	case "off", "new_device", "always":
	default:
		writeErr(w, http.StatusBadRequest, "认证策略无效")
		return
	}
	if req.MfaTrustDays <= 0 {
		req.MfaTrustDays = 30
	}
	if req.MfaTrustDays > 365 {
		writeErr(w, http.StatusBadRequest, "设备信任天数不能超过 365 天")
		return
	}
	// 外观字段仅接受有限取值,防止任意字符串入库
	for _, v := range []string{req.AppearanceMode, req.AppearanceAccent, req.AppearanceFont, req.AppearanceFontSize, req.AppearanceRadius} {
		if len(v) > 32 {
			writeErr(w, http.StatusBadRequest, "外观设置无效")
			return
		}
	}
	req.UserID = currentUserID(r)
	// 安全锁哈希不在前端 payload(json:"-")，GetUserPrefs 已带出现值,直接沿用
	if err := s.store.UpsertUserPrefs(r.Context(), currentUserID(r), req); err != nil {
		writeErr(w, http.StatusInternalServerError, "保存偏好失败")
		return
	}
	writeJSON(w, http.StatusOK, req)
}

// handleListFilters 返回指定账号下的过滤规则。
func (s *Server) handleListFilters(w http.ResponseWriter, r *http.Request) {
	accountID := accountIDFromKey(accountKeyFromRequest(r))
	fs, err := s.store.ListFilters(r.Context(), currentUserID(r), accountID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "查询规则失败")
		return
	}
	writeList(w, fs)
}

// handleCreateFilter 创建过滤规则。
func (s *Server) handleCreateFilter(w http.ResponseWriter, r *http.Request) {
	var req domain.MailFilter
	if err := decodeJSON(r, &req); err != nil || req.Pattern == "" {
		writeErr(w, http.StatusBadRequest, "请提供匹配内容")
		return
	}
	switch req.Field {
	case "from", "subject", "to", "cc", "bcc", "size_larger":
	default:
		writeErr(w, http.StatusBadRequest, "无效的匹配字段")
		return
	}
	switch req.Action {
	case "read", "star", "trash", "move", "label", "snooze":
	default:
		writeErr(w, http.StatusBadRequest, "无效的动作")
		return
	}
	// move 动作必须指定目标文件夹(内置或用户自定义)
	if req.Action == "move" {
		if !s.canMoveTo(r, req.Folder) {
			writeErr(w, http.StatusBadRequest, "无效的移动目标文件夹")
			return
		}
	}
	// label 动作必须指定有效标签 id;snooze 动作必须为正分钟数
	if req.Action == "label" {
		if _, err := strconv.ParseInt(req.Value, 10, 64); err != nil {
			writeErr(w, http.StatusBadRequest, "无效的标签")
			return
		}
	}
	if req.Action == "snooze" {
		if n, err := strconv.ParseInt(req.Value, 10, 64); err != nil || n <= 0 {
			writeErr(w, http.StatusBadRequest, "无效的提醒分钟数")
			return
		}
	}
	// 账户级过滤规则上限检查
	if u := s.currentUser(r); u != nil {
		if max := limitValueInt(u.MaxFilterRules, 0); max > 0 {
			accountID := accountIDFromKey(accountKeyFromRequest(r))
			cnt, _ := s.store.CountFiltersByUser(r.Context(), currentUserID(r), accountID)
			if cnt >= max {
				writeErr(w, http.StatusBadRequest,
					fmt.Sprintf("过滤规则已达上限 %d 条", max))
				return
			}
		}
	}
	req.UserID = currentUserID(r)
	if req.AccountID == 0 {
		req.AccountID = accountIDFromKey(accountKeyFromRequest(r))
	}
	req.Active = true
	f, err := s.store.CreateFilter(r.Context(), currentUserID(r), &req)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "创建规则失败")
		return
	}
	writeJSON(w, http.StatusOK, f)
}

// handleDeleteFilter 删除过滤规则。
func (s *Server) handleDeleteFilter(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "无效的规则 ID")
		return
	}
	if err := s.store.DeleteFilter(r.Context(), currentUserID(r), currentUserID(r), id); err != nil {
		writeErr(w, http.StatusInternalServerError, "删除规则失败")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"deleted": true})
}

// handleUpdateFilter 更新过滤规则启停状态(避免前端"删除重建"模拟启停导致规则丢失)。
func (s *Server) handleUpdateFilter(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "无效的规则 ID")
		return
	}
	var req struct {
		Active *bool `json:"active"`
	}
	if err := decodeJSON(r, &req); err != nil || req.Active == nil {
		writeErr(w, http.StatusBadRequest, "请提供 active 字段")
		return
	}
	f, err := s.store.SetFilterActive(r.Context(), currentUserID(r), currentUserID(r), id, *req.Active)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "更新规则失败")
		return
	}
	writeJSON(w, http.StatusOK, f)
}

// handleGetLimits 返回当前登录用户的账户级额度(16 项)与用量计数。
// 前端用此值做客户端预校验(如附件大小提示),最终限制仍由后端强制。
func (s *Server) handleGetLimits(w http.ResponseWriter, r *http.Request) {
	u := s.currentUser(r)
	if u == nil {
		// 未登录时回退到全局默认
		maxAtt := s.cfg.Limits.MaxAttachmentBytes
		if maxAtt == 0 {
			maxAtt = noAttachmentLimit
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"max_attachment_bytes":  maxAtt,
			"max_group_recipients":  s.cfg.Limits.MaxGroupRecipients,
			"max_external_accounts": s.cfg.Limits.MaxExternalAccounts,
			"cloud_max_file_bytes":  s.cfg.Limits.CloudMaxFileBytes,
			"cloud_quota_bytes":     s.cfg.Limits.CloudQuotaBytes,
			"max_devices":           s.cfg.Limits.MaxDevices,
			"mail_recovery_days":    s.cfg.Limits.MailRecoveryDays,
		})
		return
	}
	limits := s.effectiveLimits(u)
	// 补充 max_attachment_bytes 别名(前端兼容)
	limits["max_attachment_bytes"] = effectiveMaxAttachment(u, s.cfg.Limits)
	accountID := accountIDFromKey(accountKeyFromRequest(r))
	// 用量计数
	for k, v := range s.usageCounts(r, u.ID, accountID) {
		limits[k] = v
	}
	writeJSON(w, http.StatusOK, limits)
}
