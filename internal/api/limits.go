package api

import (
	"net/http"

	"github.com/mawtemail/mawtemail/internal/config"
	"github.com/mawtemail/mawtemail/internal/domain"
)

// limitValue 返回账户级额度值:nil→全局默认,0→不限(返回 0),>0→具体值。
func limitValue[T int | int64](v *T, def T) T {
	if v == nil {
		return def
	}
	return *v
}

// limitValueInt64 是 limitValue 的 int64 便捷版(避免频繁类型转换)。
func limitValueInt64(v *int64, def int64) int64 {
	return limitValue(v, def)
}

// limitValueInt 是 limitValue 的 int 便捷版。
func limitValueInt(v *int, def int) int {
	return limitValue(v, def)
}

// currentUser 从请求上下文取出当前登录用户(已由认证中间件注入)。
// 注:复用已有的 currentUserID(r),此处额外返回完整 User 以便读取额度字段。
func (s *Server) currentUser(r *http.Request) *domain.User {
	id := currentUserID(r)
	if id == 0 {
		return nil
	}
	u, err := s.store.GetUserByID(r.Context(), id)
	if err != nil {
		return nil
	}
	return u
}

// effectiveLimits 返回当前用户生效的 16 项额度值(账户级优先,全局兜底)。
func (s *Server) effectiveLimits(u *domain.User) map[string]any {
	cfg := s.cfg.Limits
	return map[string]any{
		"quota_bytes":           u.QuotaBytes,
		"max_mails":             limitValueInt(u.MaxMails, 0),
		"cloud_max_file_bytes":  limitValueInt64(u.CloudMaxFileBytes, cfg.CloudMaxFileBytes),
		"max_group_recipients":  limitValueInt(u.MaxGroupRecipients, cfg.MaxGroupRecipients),
		"cloud_retain_days":     limitValueInt(u.CloudRetainDays, 0),
		"cloud_quota_bytes":     limitValueInt64(u.CloudQuotaBytes, cfg.CloudQuotaBytes),
		"cloud_ttl_days":        limitValueInt(u.CloudTTLDays, 0),
		"max_filter_rules":      limitValueInt(u.MaxFilterRules, 0),
		"max_aggregate_rules":   limitValueInt(u.MaxAggregateRules, 0),
		"max_contact_groups":    limitValueInt(u.MaxContactGroups, 0),
		"max_mail_list_members": limitValueInt(u.MaxMailListMembers, 100),
		"max_mail_templates":    limitValueInt(u.MaxMailTemplates, 0),
		"max_devices":           limitValueInt(u.MaxDevices, cfg.MaxDevices),
		"max_external_accounts": limitValueInt(u.MaxExternalAccounts, cfg.MaxExternalAccounts),
		"max_notes":             limitValueInt(u.MaxNotes, 0),
		"mail_recovery_days":    limitValueInt(u.MailRecoveryDays, cfg.MailRecoveryDays),
		"trash_retention_days":  limitValueInt(u.TrashRetentionDays, 0),
	}
}

// usageCounts 返回指定账号下的各项用量计数。accountID=0 表示本地账号。
func (s *Server) usageCounts(r *http.Request, userID, accountID int64) map[string]int {
	ctx := r.Context()
	mailCount, _ := s.store.CountMailsByUser(ctx, userID)
	filterCount, _ := s.store.CountFiltersByUser(ctx, userID, accountID)
	templateCount, _ := s.store.CountTemplatesByUser(ctx, userID, accountID)
	noteCount, _ := s.store.CountNotesByUser(ctx, userID)
	cgCount, _ := s.store.CountContactGroupsByUser(ctx, userID)
	arCount, _ := s.store.CountAggregateRulesByUser(ctx, userID)
	extCount, _ := s.store.CountExternalAccountsByUser(ctx, userID)
	devCount, _ := s.store.CountSessionsByUser(ctx, userID)
	return map[string]int{
		"mail_count":             mailCount,
		"filter_count":           filterCount,
		"template_count":         templateCount,
		"note_count":             noteCount,
		"contact_group_count":    cgCount,
		"aggregate_rule_count":   arCount,
		"external_account_count": extCount,
		"device_count":           devCount,
	}
}

// effectiveMaxAttachment 返回当前用户生效的附件大小上限(字节)。
// 附件上限为全局配置 limits.max_attachment_bytes(无账户级字段);0=不限制。
// noAttachmentLimit 常量定义在 send.go。
func effectiveMaxAttachment(cfg config.LimitsConfig) int64 {
	v := cfg.MaxAttachmentBytes
	if v == 0 {
		return noAttachmentLimit
	}
	return v
}
