package api

import (
	"net/http"
	"strconv"

	"github.com/mawt-dev/MawtEmail/internal/auth"
	"github.com/mawt-dev/MawtEmail/internal/domain"
	"github.com/mawt-dev/MawtEmail/internal/store"
)

// adminRoutes 装配管理员专用路由。
// 每条路由按 RBAC 权限码映射(见 auth.AllPermissionModules),统一由
// requireAuth → loadPerms → requirePerm 三层校验;域级数据在处理器内再做范围校验。
func (s *Server) adminRoutes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/admin/domains", s.requirePerm(auth.PermDomainsRead, s.handleAdminListDomains))
	mux.HandleFunc("POST /api/v1/admin/domains", s.requirePerm(auth.PermDomainsWrite, s.handleAdminCreateDomain))
	mux.HandleFunc("DELETE /api/v1/admin/domains/{id}", s.requirePerm(auth.PermDomainsWrite, s.handleAdminDeleteDomain))
	// 域级数据:用户/别名/邮件组/审计/DNS 指引
	mux.HandleFunc("GET /api/v1/admin/domains/{id}/users", s.requirePerm(auth.PermUsersRead, s.handleAdminListUsers))
	mux.HandleFunc("GET /api/v1/admin/domains/{id}/aliases", s.requirePerm(auth.PermAliasesRead, s.handleAdminListAliases))
	mux.HandleFunc("GET /api/v1/admin/domains/{id}/dns", s.requirePerm(auth.PermDomainsRead, s.handleAdminDomainDNS))
	// 存储汇总(含归档策略概览)
	mux.HandleFunc("GET /api/v1/admin/storage/summary", s.requirePerm(auth.PermUsersRead, s.handleAdminStorageSummary))
	mux.HandleFunc("POST /api/v1/admin/users", s.requirePerm(auth.PermUsersWrite, s.handleAdminCreateUser))
	mux.HandleFunc("PATCH /api/v1/admin/users/{id}", s.requirePerm(auth.PermUsersWrite, s.handleAdminUpdateUser))
	mux.HandleFunc("DELETE /api/v1/admin/users/{id}", s.requirePerm(auth.PermUsersWrite, s.handleAdminDeleteUser))
	mux.HandleFunc("POST /api/v1/admin/users/{id}/disable-2fa", s.requirePerm(auth.PermUsersLifecycle, s.handleAdminDisable2FA))
	// 软删用户列表与恢复(生命周期权限)
	mux.HandleFunc("GET /api/v1/admin/users/deleted", s.requirePerm(auth.PermUsersLifecycle, s.handleAdminListDeletedUsers))
	mux.HandleFunc("POST /api/v1/admin/users/{id}/restore", s.requirePerm(auth.PermUsersLifecycle, s.handleAdminRestoreUser))
	// 注册审核:待审核用户列表/批准/拒绝(开启注册审核后新用户待管理员批准)
	mux.HandleFunc("GET /api/v1/admin/users/pending", s.requirePerm(auth.PermUsersRead, s.handleAdminListPendingUsers))
	mux.HandleFunc("POST /api/v1/admin/users/{id}/approve", s.requirePerm(auth.PermUsersLifecycle, s.handleAdminApproveUser))
	mux.HandleFunc("POST /api/v1/admin/users/{id}/reject", s.requirePerm(auth.PermUsersLifecycle, s.handleAdminRejectUser))
	mux.HandleFunc("POST /api/v1/admin/aliases", s.requirePerm(auth.PermAliasesWrite, s.handleAdminCreateAlias))
	mux.HandleFunc("PATCH /api/v1/admin/aliases/{id}", s.requirePerm(auth.PermAliasesWrite, s.handleAdminSetAliasActive))
	mux.HandleFunc("DELETE /api/v1/admin/aliases/{id}", s.requirePerm(auth.PermAliasesWrite, s.handleAdminDeleteAlias))
	mux.HandleFunc("GET /api/v1/admin/users/{id}/audit", s.requirePerm(auth.PermUsersRead, s.handleAdminListAudit))
	// 外发队列监控(全局权限)
	mux.HandleFunc("GET /api/v1/admin/outbox", s.requirePerm(auth.PermOutboxRead, s.handleAdminListOutbox))
	mux.HandleFunc("GET /api/v1/admin/outbox/stats", s.requirePerm(auth.PermOutboxRead, s.handleAdminOutboxStats))
	mux.HandleFunc("POST /api/v1/admin/outbox/bulk", s.requirePerm(auth.PermOutboxWrite, s.handleAdminOutboxBulk))
	mux.HandleFunc("DELETE /api/v1/admin/outbox/{id}", s.requirePerm(auth.PermOutboxWrite, s.handleAdminCancelOutbox))
	mux.HandleFunc("POST /api/v1/admin/outbox/{id}/retry", s.requirePerm(auth.PermOutboxWrite, s.handleAdminRetryOutbox))
	// DMARC 聚合报告(全局权限)
	mux.HandleFunc("GET /api/v1/admin/dmarc-reports", s.requirePerm(auth.PermDMARCRead, s.handleAdminListDMARCReports))
	// 邮件组管理
	mux.HandleFunc("GET /api/v1/admin/lists", s.requirePerm(auth.PermListsRead, s.handleAdminListLists))
	mux.HandleFunc("POST /api/v1/admin/lists", s.requirePerm(auth.PermListsWrite, s.handleAdminCreateList))
	mux.HandleFunc("DELETE /api/v1/admin/lists/{id}", s.requirePerm(auth.PermListsWrite, s.handleAdminDeleteList))
	mux.HandleFunc("GET /api/v1/admin/lists/{id}/members", s.requirePerm(auth.PermListsRead, s.handleAdminListMembers))
	mux.HandleFunc("POST /api/v1/admin/lists/{id}/members", s.requirePerm(auth.PermListsWrite, s.handleAdminAddMember))
	mux.HandleFunc("DELETE /api/v1/admin/lists/{id}/members/{memberId}", s.requirePerm(auth.PermListsWrite, s.handleAdminDeleteMember))
	// RBAC:角色与授权管理
	mux.HandleFunc("GET /api/v1/admin/roles", s.requirePerm(auth.PermRolesRead, s.handleAdminListRoles))
	mux.HandleFunc("GET /api/v1/admin/permissions", s.requirePerm(auth.PermRolesRead, s.handleAdminListPermissions))
	mux.HandleFunc("POST /api/v1/admin/roles", s.requirePerm(auth.PermRolesWrite, s.handleAdminCreateRole))
	mux.HandleFunc("PATCH /api/v1/admin/roles/{id}", s.requirePerm(auth.PermRolesWrite, s.handleAdminUpdateRole))
	mux.HandleFunc("DELETE /api/v1/admin/roles/{id}", s.requirePerm(auth.PermRolesWrite, s.handleAdminDeleteRole))
	mux.HandleFunc("GET /api/v1/admin/users/{id}/roles", s.requirePerm(auth.PermRolesRead, s.handleAdminListUserRoles))
	mux.HandleFunc("POST /api/v1/admin/users/{id}/roles", s.requirePerm(auth.PermRolesWrite, s.handleAdminAddUserRole))
	mux.HandleFunc("DELETE /api/v1/admin/users/{id}/roles/{bindingId}", s.requirePerm(auth.PermRolesWrite, s.handleAdminRemoveUserRole))
	// 当前用户权限(导航裁剪;仅需登录,不要求任何权限码)
	mux.HandleFunc("GET /api/v1/admin/me/permissions", s.handleMyPermissions)
	// 邮件审查:列表/读内容/审查审计(读前强制写审查审计)
	mux.HandleFunc("GET /api/v1/admin/users/{id}/mails", s.requirePerm(auth.PermReviewRead, s.handleAdminListUserMails))
	mux.HandleFunc("GET /api/v1/admin/mails/{id}", s.requirePerm(auth.PermReviewRead, s.handleAdminGetMail))
	mux.HandleFunc("GET /api/v1/admin/review-audit", s.requirePerm(auth.PermReviewRead, s.handleAdminListMailReview))
	// 系统状态(全局权限)
	mux.HandleFunc("GET /api/v1/admin/system/status", s.requirePerm(auth.PermSystemRead, s.handleAdminSystemStatus))
	// 系统设置:注册设置/人机验证/通知邮件模板(读 system.read,写 system.write)
	mux.HandleFunc("GET /api/v1/admin/settings/registration", s.requirePerm(auth.PermSystemRead, s.handleAdminGetRegistration))
	mux.HandleFunc("PUT /api/v1/admin/settings/registration", s.requirePerm(auth.PermSystemWrite, s.handleAdminPutRegistration))
	mux.HandleFunc("GET /api/v1/admin/settings/captcha", s.requirePerm(auth.PermSystemRead, s.handleAdminGetCaptcha))
	mux.HandleFunc("PUT /api/v1/admin/settings/captcha", s.requirePerm(auth.PermSystemWrite, s.handleAdminPutCaptcha))
	// 登录爆破保护(按 IP 限流 + 连续失败锁定,客户端/管理端登录共用)
	mux.HandleFunc("GET /api/v1/admin/settings/login-limit", s.requirePerm(auth.PermSystemRead, s.handleAdminGetLoginLimit))
	mux.HandleFunc("PUT /api/v1/admin/settings/login-limit", s.requirePerm(auth.PermSystemWrite, s.handleAdminPutLoginLimit))
	// 站点品牌(标题/图标,客户端与管理端共用)
	mux.HandleFunc("GET /api/v1/admin/settings/brand", s.requirePerm(auth.PermSystemRead, s.handleAdminGetBrand))
	mux.HandleFunc("PUT /api/v1/admin/settings/brand", s.requirePerm(auth.PermSystemWrite, s.handleAdminPutBrand))
	// 邮件发送重试(读 system.read,写 system.write)
	mux.HandleFunc("GET /api/v1/admin/settings/outbox-retry", s.requirePerm(auth.PermSystemRead, s.handleAdminGetOutboxRetry))
	mux.HandleFunc("PUT /api/v1/admin/settings/outbox-retry", s.requirePerm(auth.PermSystemWrite, s.handleAdminPutOutboxRetry))
	mux.HandleFunc("GET /api/v1/admin/notify-events", s.requirePerm(auth.PermSystemRead, s.handleAdminNotifyEvents))
	mux.HandleFunc("GET /api/v1/admin/notify-templates", s.requirePerm(auth.PermSystemRead, s.handleAdminGetNotifyTemplate))
	mux.HandleFunc("PUT /api/v1/admin/notify-templates", s.requirePerm(auth.PermSystemWrite, s.handleAdminPutNotifyTemplate))
	mux.HandleFunc("POST /api/v1/admin/notify-templates/restore", s.requirePerm(auth.PermSystemWrite, s.handleAdminRestoreNotifyTemplate))
	// 安全审计:全局审计流水 / 失败 IP 聚合与锁定(全局权限)
	mux.HandleFunc("GET /api/v1/admin/audit", s.requirePerm(auth.PermAuditRead, s.handleAdminListAuditGlobal))
	mux.HandleFunc("GET /api/v1/admin/audit/stats", s.requirePerm(auth.PermAuditRead, s.handleAdminAuditStats))
	mux.HandleFunc("DELETE /api/v1/admin/audit/lock/{ip}", s.requirePerm(auth.PermAuditUnlock, s.handleAdminUnlockIP))
	// 靓号别名申请审批(对标网易 VIP 邮箱,本项目免费)
	mux.HandleFunc("GET /api/v1/admin/alias-requests", s.requirePerm(auth.PermAliasesRead, s.handleAdminListAliasRequests))
	mux.HandleFunc("PATCH /api/v1/admin/alias-requests/{id}", s.requirePerm(auth.PermAliasesWrite, s.handleAdminReviewAliasRequest))
	// 服务协议维护(关于我们页条款;读 system.read,写 system.write)
	mux.HandleFunc("GET /api/v1/admin/agreements", s.requirePerm(auth.PermSystemRead, s.handleAdminListAgreements))
	mux.HandleFunc("POST /api/v1/admin/agreements", s.requirePerm(auth.PermSystemWrite, s.handleAdminCreateAgreement))
	mux.HandleFunc("PUT /api/v1/admin/agreements/{id}", s.requirePerm(auth.PermSystemWrite, s.handleAdminUpdateAgreement))
	mux.HandleFunc("DELETE /api/v1/admin/agreements/{id}", s.requirePerm(auth.PermSystemWrite, s.handleAdminDeleteAgreement))
	// 通知公告管理(铃铛未读公告;读 system.read,写 system.write)
	mux.HandleFunc("GET /api/v1/admin/announcements", s.requirePerm(auth.PermSystemRead, s.handleAdminListAnnouncements))
	mux.HandleFunc("POST /api/v1/admin/announcements", s.requirePerm(auth.PermSystemWrite, s.handleAdminCreateAnnouncement))
	mux.HandleFunc("PUT /api/v1/admin/announcements/{id}", s.requirePerm(auth.PermSystemWrite, s.handleAdminUpdateAnnouncement))
	mux.HandleFunc("DELETE /api/v1/admin/announcements/{id}", s.requirePerm(auth.PermSystemWrite, s.handleAdminDeleteAnnouncement))
	mux.HandleFunc("GET /api/v1/admin/announcements/users", s.requirePerm(auth.PermSystemRead, s.handleAdminSearchUsers))
	// 邮件分类规则(订阅/广告/垃圾邮件匹配关键词;读 system.read,写 system.write)
	mux.HandleFunc("GET /api/v1/admin/classification-rules", s.requirePerm(auth.PermSystemRead, s.handleAdminListClassificationRules))
	mux.HandleFunc("POST /api/v1/admin/classification-rules", s.requirePerm(auth.PermSystemWrite, s.handleAdminCreateClassificationRule))
	mux.HandleFunc("PATCH /api/v1/admin/classification-rules/{id}", s.requirePerm(auth.PermSystemWrite, s.handleAdminUpdateClassificationRule))
	mux.HandleFunc("DELETE /api/v1/admin/classification-rules/{id}", s.requirePerm(auth.PermSystemWrite, s.handleAdminDeleteClassificationRule))
	// GeoIP 数据库管理(读 system.read,写 system.write)
	mux.HandleFunc("GET /api/v1/admin/geoip/status", s.requirePerm(auth.PermSystemRead, s.handleAdminGeoIPStatus))
	mux.HandleFunc("POST /api/v1/admin/geoip/upload", s.requirePerm(auth.PermSystemWrite, s.handleAdminGeoIPUpload))
	mux.HandleFunc("POST /api/v1/admin/geoip/lookup", s.requirePerm(auth.PermSystemRead, s.handleAdminGeoIPLookup))
	// GeoIP 数据库自动更新配置(读 system.read,写 system.write)
	mux.HandleFunc("GET /api/v1/admin/geoip/update-settings", s.requirePerm(auth.PermSystemRead, s.handleAdminGetGeoIPUpdateSettings))
	mux.HandleFunc("PUT /api/v1/admin/geoip/update-settings", s.requirePerm(auth.PermSystemWrite, s.handleAdminPutGeoIPUpdateSettings))
	mux.HandleFunc("POST /api/v1/admin/geoip/update", s.requirePerm(auth.PermSystemWrite, s.handleAdminGeoIPUpdateNow))
	return s.loadPerms(mux)
}

func (s *Server) handleAdminListDomains(w http.ResponseWriter, r *http.Request) {
	ds, err := s.store.ListDomains(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "查询域失败")
		return
	}
	// 域范围过滤:非全局身份只返回其绑定域
	p := permsFrom(r)
	if !p.Global(auth.PermDomainsRead) {
		filtered := ds[:0]
		for _, d := range ds {
			if p.ForDomain(auth.PermDomainsRead, d.ID) {
				filtered = append(filtered, d)
			}
		}
		ds = filtered
	}
	writeList(w, ds)
}

func (s *Server) handleAdminCreateDomain(w http.ResponseWriter, r *http.Request) {
	// 创建域为全局操作,域级绑定不可执行
	if !permsFrom(r).Global(auth.PermDomainsWrite) {
		writeErr(w, http.StatusForbidden, "无权创建域名")
		return
	}
	var req struct {
		Name      string `json:"name"`
		IsPrimary bool   `json:"is_primary"`
	}
	if err := decodeJSON(r, &req); err != nil || req.Name == "" {
		writeErr(w, http.StatusBadRequest, "请提供域名")
		return
	}
	if err := domain.ValidateDomainName(req.Name); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	d, err := s.store.CreateDomain(r.Context(), currentUserID(r), &domain.Domain{Name: req.Name, IsPrimary: req.IsPrimary})
	if err == store.ErrConflict {
		writeErr(w, http.StatusConflict, "域名已存在")
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "创建域失败")
		return
	}
	writeJSON(w, http.StatusOK, d)
}

func (s *Server) handleAdminDeleteDomain(w http.ResponseWriter, r *http.Request) {
	if !permsFrom(r).Global(auth.PermDomainsWrite) {
		writeErr(w, http.StatusForbidden, "无权删除域名")
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "无效的域 ID")
		return
	}
	if err := s.store.DeleteDomain(r.Context(), currentUserID(r), id); err != nil {
		if err == store.ErrNotFound {
			writeErr(w, http.StatusNotFound, "域不存在")
			return
		}
		writeErr(w, http.StatusInternalServerError, "删除域失败")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"deleted": true})
}

func (s *Server) handleAdminListUsers(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "无效的域 ID")
		return
	}
	if !s.requireDomainAccess(w, r, auth.PermUsersRead, id) {
		return
	}
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	size, _ := strconv.Atoi(r.URL.Query().Get("size"))
	us, total, err := s.store.ListUsersByDomainPaged(r.Context(), id, page, size)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "查询用户失败")
		return
	}
	// 附带用户角色(用户表角色列)
	bs, err := s.store.ListUserRoleBindingsByDomain(r.Context(), id)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "查询角色绑定失败")
		return
	}
	byUser := map[int64][]roleBrief{}
	for _, b := range bs {
		byUser[b.UserID] = append(byUser[b.UserID], roleBrief{Code: b.RoleCode, Name: b.RoleName})
	}
	out := make([]userWithRoles, 0, len(us))
	for _, u := range us {
		out = append(out, userWithRoles{User: u, Roles: byUser[u.ID]})
	}
	writePaged(w, out, total)
}

// roleBrief 是用户角色列的简略信息。
// userWithRoles 是携带角色列表的用户视图(管理端列表用)。
type (
	roleBrief struct {
		Code string `json:"code"`
		Name string `json:"name"`
	}
	userWithRoles struct {
		domain.User
		Roles []roleBrief `json:"roles,omitempty"`
	}
)

func (s *Server) handleAdminListAliases(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "无效的域 ID")
		return
	}
	if !s.requireDomainAccess(w, r, auth.PermAliasesRead, id) {
		return
	}
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	size, _ := strconv.Atoi(r.URL.Query().Get("size"))
	as, total, err := s.store.ListAliasesByDomainPaged(r.Context(), id, page, size)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "查询别名失败")
		return
	}
	writePaged(w, as, total)
}

func (s *Server) handleAdminCreateUser(w http.ResponseWriter, r *http.Request) {
	var req struct {
		DomainID    int64  `json:"domain_id"`
		LocalPart   string `json:"local_part"`
		Password    string `json:"password"`
		DisplayName string `json:"display_name"`
		QuotaBytes  int64  `json:"quota_bytes"`
		IsAdmin     bool   `json:"is_admin"`
		// 账户级额度(可选,不传则 NULL=跟随系统默认)
		MaxMails            *int   `json:"max_mails"`
		CloudMaxFileBytes   *int64 `json:"cloud_max_file_bytes"`
		MaxGroupRecipients  *int   `json:"max_group_recipients"`
		CloudRetainDays     *int   `json:"cloud_retain_days"`
		CloudQuotaBytes     *int64 `json:"cloud_quota_bytes"`
		CloudTTLDays        *int   `json:"cloud_ttl_days"`
		MaxFilterRules      *int   `json:"max_filter_rules"`
		MaxAggregateRules   *int   `json:"max_aggregate_rules"`
		MaxContactGroups    *int   `json:"max_contact_groups"`
		MaxMailListMembers  *int   `json:"max_mail_list_members"`
		MaxMailTemplates    *int   `json:"max_mail_templates"`
		MaxDevices          *int   `json:"max_devices"`
		MaxExternalAccounts *int   `json:"max_external_accounts"`
		MaxNotes            *int   `json:"max_notes"`
		MailRecoveryDays    *int   `json:"mail_recovery_days"`
		TrashRetentionDays  *int   `json:"trash_retention_days"`
	}
	if err := decodeJSON(r, &req); err != nil || req.LocalPart == "" || req.Password == "" {
		writeErr(w, http.StatusBadRequest, "请提供用户名和密码")
		return
	}
	if !s.requireDomainAccess(w, r, auth.PermUsersWrite, req.DomainID) {
		return
	}
	// 提权防护:授予 is_admin(触发全局 super_admin 绑定)必须要求全局 users.write,
	// 域级权限(domain_admin)只能创建普通用户,防止垂直提权。
	if req.IsAdmin && !permsFrom(r).Global(auth.PermUsersWrite) {
		writeErr(w, http.StatusForbidden, "无权授予管理员角色")
		return
	}
	if err := domain.ValidateLocalPart(req.LocalPart); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := domain.ValidatePassword(req.Password); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	displayName, err := cleanDisplayName(req.DisplayName)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	hash, err := auth.HashPassword(req.Password)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "生成密码哈希失败")
		return
	}
	// 未指定配额时用全局默认值(limits.default_user_quota_bytes,0=不限);负值表示显式“不限”
	quota := req.QuotaBytes
	if quota == 0 {
		quota = s.cfg.Limits.DefaultUserQuotaBytes
	} else if quota < 0 {
		quota = 0
	}
	u, err := s.store.CreateUser(r.Context(), currentUserID(r), &domain.User{
		DomainID:     req.DomainID,
		LocalPart:    req.LocalPart,
		PasswordHash: hash,
		DisplayName:  displayName,
		QuotaBytes:   quota,
		IsAdmin:      req.IsAdmin,
		IsActive:     true,
	})
	if err == store.ErrConflict {
		writeErr(w, http.StatusConflict, "用户已存在")
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "创建用户失败")
		return
	}
	// 兼容:旧语义下创建 is_admin 用户自动授予 super_admin 全局绑定
	if req.IsAdmin {
		sr, rerr := s.store.GetRoleByCode(r.Context(), "super_admin")
		if rerr == nil {
			if berr := s.store.AddUserRoleBinding(r.Context(), currentUserID(r), u.ID, sr.ID, 0); berr != nil && berr != store.ErrConflict {
				s.logger.Warn("为用户授予超级管理员角色失败", "user_id", u.ID, "error", berr)
			}
		}
	}
	// 账户级额度:创建时若传了额度字段则写入
	limits := map[string]interface{}{}
	if req.MaxMails != nil {
		limits["max_mails"] = *req.MaxMails
	}
	if req.CloudMaxFileBytes != nil {
		limits["cloud_max_file_bytes"] = *req.CloudMaxFileBytes
	}
	if req.MaxGroupRecipients != nil {
		limits["max_group_recipients"] = *req.MaxGroupRecipients
	}
	if req.CloudRetainDays != nil {
		limits["cloud_retain_days"] = *req.CloudRetainDays
	}
	if req.CloudQuotaBytes != nil {
		limits["cloud_quota_bytes"] = *req.CloudQuotaBytes
	}
	if req.CloudTTLDays != nil {
		limits["cloud_ttl_days"] = *req.CloudTTLDays
	}
	if req.MaxFilterRules != nil {
		limits["max_filter_rules"] = *req.MaxFilterRules
	}
	if req.MaxAggregateRules != nil {
		limits["max_aggregate_rules"] = *req.MaxAggregateRules
	}
	if req.MaxContactGroups != nil {
		limits["max_contact_groups"] = *req.MaxContactGroups
	}
	if req.MaxMailListMembers != nil {
		limits["max_mail_list_members"] = *req.MaxMailListMembers
	}
	if req.MaxMailTemplates != nil {
		limits["max_mail_templates"] = *req.MaxMailTemplates
	}
	if req.MaxDevices != nil {
		limits["max_devices"] = *req.MaxDevices
	}
	if req.MaxExternalAccounts != nil {
		limits["max_external_accounts"] = *req.MaxExternalAccounts
	}
	if req.MaxNotes != nil {
		limits["max_notes"] = *req.MaxNotes
	}
	if req.MailRecoveryDays != nil {
		limits["mail_recovery_days"] = *req.MailRecoveryDays
	}
	if req.TrashRetentionDays != nil {
		limits["trash_retention_days"] = *req.TrashRetentionDays
	}
	if len(limits) > 0 {
		if lerr := s.store.UpdateUserLimits(r.Context(), currentUserID(r), u.ID, limits); lerr != nil {
			s.logger.Warn("创建用户时写入额度失败", "user_id", u.ID, "error", lerr)
		}
	}
	writeJSON(w, http.StatusOK, u)
}

func (s *Server) handleAdminUpdateUser(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "无效的用户 ID")
		return
	}
	var req struct {
		QuotaBytes          *int64  `json:"quota_bytes"`
		IsActive            *bool   `json:"is_active"`
		Password            *string `json:"password"`
		IsAdmin             *bool   `json:"is_admin"`
		DisplayName         *string `json:"display_name"`
		MaxMails            *int    `json:"max_mails"`
		CloudMaxFileBytes   *int64  `json:"cloud_max_file_bytes"`
		MaxGroupRecipients  *int    `json:"max_group_recipients"`
		CloudRetainDays     *int    `json:"cloud_retain_days"`
		CloudQuotaBytes     *int64  `json:"cloud_quota_bytes"`
		CloudTTLDays        *int    `json:"cloud_ttl_days"`
		MaxFilterRules      *int    `json:"max_filter_rules"`
		MaxAggregateRules   *int    `json:"max_aggregate_rules"`
		MaxContactGroups    *int    `json:"max_contact_groups"`
		MaxMailListMembers  *int    `json:"max_mail_list_members"`
		MaxMailTemplates    *int    `json:"max_mail_templates"`
		MaxDevices          *int    `json:"max_devices"`
		MaxExternalAccounts *int    `json:"max_external_accounts"`
		MaxNotes            *int    `json:"max_notes"`
		MailRecoveryDays    *int    `json:"mail_recovery_days"`
		TrashRetentionDays  *int    `json:"trash_retention_days"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "请求体格式错误")
		return
	}
	u, err := s.store.GetUserByID(r.Context(), id)
	if err != nil {
		writeErr(w, http.StatusNotFound, "用户不存在")
		return
	}
	if !s.requireDomainAccess(w, r, auth.PermUsersWrite, u.DomainID) {
		return
	}
	if req.QuotaBytes != nil {
		if err := s.store.UpdateUserQuota(r.Context(), currentUserID(r), id, *req.QuotaBytes, u.UsedBytes); err != nil {
			writeErr(w, http.StatusInternalServerError, "更新配额失败")
			return
		}
	}
	if req.IsActive != nil {
		if err := s.store.SetUserActive(r.Context(), currentUserID(r), id, *req.IsActive); err != nil {
			writeErr(w, http.StatusInternalServerError, "更新状态失败")
			return
		}
	}
	if req.DisplayName != nil {
		name, err := cleanDisplayName(*req.DisplayName)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		if err := s.store.UpdateUserDisplayName(r.Context(), currentUserID(r), id, name); err != nil {
			writeErr(w, http.StatusInternalServerError, "更新显示名失败")
			return
		}
	}
	if req.Password != nil && *req.Password != "" {
		if err := domain.ValidatePassword(*req.Password); err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		hash, err := auth.HashPassword(*req.Password)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, "生成密码哈希失败")
			return
		}
		if err := s.store.UpdateUserPassword(r.Context(), currentUserID(r), id, hash); err != nil {
			writeErr(w, http.StatusInternalServerError, "更新密码失败")
			return
		}
	}
	// 账户级额度字段:通过 req 的指针字段判断哪些被显式传递
	limits := map[string]interface{}{}
	if req.MaxMails != nil {
		limits["max_mails"] = *req.MaxMails
	}
	if req.CloudMaxFileBytes != nil {
		limits["cloud_max_file_bytes"] = *req.CloudMaxFileBytes
	}
	if req.MaxGroupRecipients != nil {
		limits["max_group_recipients"] = *req.MaxGroupRecipients
	}
	if req.CloudRetainDays != nil {
		limits["cloud_retain_days"] = *req.CloudRetainDays
	}
	if req.CloudQuotaBytes != nil {
		limits["cloud_quota_bytes"] = *req.CloudQuotaBytes
	}
	if req.CloudTTLDays != nil {
		limits["cloud_ttl_days"] = *req.CloudTTLDays
	}
	if req.MaxFilterRules != nil {
		limits["max_filter_rules"] = *req.MaxFilterRules
	}
	if req.MaxAggregateRules != nil {
		limits["max_aggregate_rules"] = *req.MaxAggregateRules
	}
	if req.MaxContactGroups != nil {
		limits["max_contact_groups"] = *req.MaxContactGroups
	}
	if req.MaxMailListMembers != nil {
		limits["max_mail_list_members"] = *req.MaxMailListMembers
	}
	if req.MaxMailTemplates != nil {
		limits["max_mail_templates"] = *req.MaxMailTemplates
	}
	if req.MaxDevices != nil {
		limits["max_devices"] = *req.MaxDevices
	}
	if req.MaxExternalAccounts != nil {
		limits["max_external_accounts"] = *req.MaxExternalAccounts
	}
	if req.MaxNotes != nil {
		limits["max_notes"] = *req.MaxNotes
	}
	if req.MailRecoveryDays != nil {
		limits["mail_recovery_days"] = *req.MailRecoveryDays
	}
	if req.TrashRetentionDays != nil {
		limits["trash_retention_days"] = *req.TrashRetentionDays
	}
	if len(limits) > 0 {
		if err := s.store.UpdateUserLimits(r.Context(), currentUserID(r), id, limits); err != nil {
			writeErr(w, http.StatusInternalServerError, "更新额度失败")
			return
		}
	}
	u, err = s.store.GetUserByID(r.Context(), id)
	if err != nil {
		writeErr(w, http.StatusNotFound, "用户不存在")
		return
	}
	writeJSON(w, http.StatusOK, u)
}

func (s *Server) handleAdminDeleteUser(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "无效的用户 ID")
		return
	}
	u, err := s.store.GetUserByID(r.Context(), id)
	if err != nil {
		writeErr(w, http.StatusNotFound, "用户不存在")
		return
	}
	if !s.requireDomainAccess(w, r, auth.PermUsersWrite, u.DomainID) {
		return
	}
	if err := s.store.DeleteUser(r.Context(), currentUserID(r), id); err != nil {
		writeErr(w, http.StatusInternalServerError, "删除用户失败")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"deleted": true})
}

// handleAdminDisable2FA 管理员强制关闭用户的 TOTP 双因素认证(离职/换机场景)。
func (s *Server) handleAdminDisable2FA(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "无效的用户 ID")
		return
	}
	u, err := s.store.GetUserByID(r.Context(), id)
	if err != nil {
		writeErr(w, http.StatusNotFound, "用户不存在")
		return
	}
	if !s.requireDomainAccess(w, r, auth.PermUsersLifecycle, u.DomainID) {
		return
	}
	if err := s.store.SetUserTOTP(r.Context(), currentUserID(r), id, "", false); err != nil {
		writeErr(w, http.StatusInternalServerError, "关闭双因素认证失败")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"disabled": true})
}

func (s *Server) handleAdminCreateAlias(w http.ResponseWriter, r *http.Request) {
	var req struct {
		DomainID      int64  `json:"domain_id"`
		LocalPart     string `json:"local_part"`
		TargetAddress string `json:"target_address"`
	}
	if err := decodeJSON(r, &req); err != nil || req.LocalPart == "" || req.TargetAddress == "" {
		writeErr(w, http.StatusBadRequest, "请提供别名与目标地址")
		return
	}
	if !s.requireDomainAccess(w, r, auth.PermAliasesWrite, req.DomainID) {
		return
	}
	if err := domain.ValidateAddress(req.TargetAddress); err != nil {
		writeErr(w, http.StatusBadRequest, "无效的目标地址")
		return
	}
	a, err := s.store.CreateAlias(r.Context(), currentUserID(r), &domain.Alias{
		DomainID:      req.DomainID,
		LocalPart:     req.LocalPart,
		TargetAddress: req.TargetAddress,
		IsActive:      true,
	})
	if err == store.ErrConflict {
		writeErr(w, http.StatusConflict, "别名已存在")
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "创建别名失败")
		return
	}
	writeJSON(w, http.StatusOK, a)
}

func (s *Server) handleAdminDeleteAlias(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "无效的别名 ID")
		return
	}
	a, err := s.store.GetAliasByID(r.Context(), id)
	if err != nil {
		writeErr(w, http.StatusNotFound, "别名不存在")
		return
	}
	if !s.requireDomainAccess(w, r, auth.PermAliasesWrite, a.DomainID) {
		return
	}
	if err := s.store.DeleteAlias(r.Context(), currentUserID(r), id); err != nil {
		writeErr(w, http.StatusInternalServerError, "删除别名失败")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"deleted": true})
}

// handleAdminListDeletedUsers 返回软删除用户列表(恢复入口),按可访问域过滤。
func (s *Server) handleAdminListDeletedUsers(w http.ResponseWriter, r *http.Request) {
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	size, _ := strconv.Atoi(r.URL.Query().Get("size"))
	us, total, err := s.store.ListDeletedUsersPaged(r.Context(), page, size)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "查询已删除用户失败")
		return
	}
	p := permsFrom(r)
	if !p.Global(auth.PermUsersLifecycle) {
		filtered := us[:0]
		for _, u := range us {
			if p.ForDomain(auth.PermUsersLifecycle, u.DomainID) {
				filtered = append(filtered, u)
			}
		}
		us = filtered
		// 域级管理员的 total 为近似值(含不可见域)
	}
	writePaged(w, us, total)
}

// handleAdminRestoreUser 恢复软删除用户。
func (s *Server) handleAdminRestoreUser(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "无效的用户 ID")
		return
	}
	u, err := s.store.GetUserByIDIncludeDeleted(r.Context(), id)
	if err != nil {
		writeErr(w, http.StatusNotFound, "用户不存在")
		return
	}
	if !s.requireDomainAccess(w, r, auth.PermUsersLifecycle, u.DomainID) {
		return
	}
	if err := s.store.RestoreUser(r.Context(), currentUserID(r), id); err != nil {
		if err == store.ErrConflict {
			writeErr(w, http.StatusConflict, "同名活跃用户已存在,无法恢复")
			return
		}
		writeErr(w, http.StatusInternalServerError, "恢复用户失败")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"restored": true})
}

// handleAdminSetAliasActive 启用/禁用别名。
func (s *Server) handleAdminSetAliasActive(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "无效的别名 ID")
		return
	}
	var req struct {
		IsActive bool `json:"is_active"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "请求体格式错误")
		return
	}
	a, err := s.store.GetAliasByID(r.Context(), id)
	if err != nil {
		writeErr(w, http.StatusNotFound, "别名不存在")
		return
	}
	if !s.requireDomainAccess(w, r, auth.PermAliasesWrite, a.DomainID) {
		return
	}
	if err := s.store.SetAliasActive(r.Context(), currentUserID(r), id, req.IsActive); err != nil {
		writeErr(w, http.StatusInternalServerError, "更新别名状态失败")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"updated": true})
}
