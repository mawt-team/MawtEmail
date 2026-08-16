// Package api 提供 REST API 与 Webmail 静态资源服务。
package api

import (
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"net/netip"
	"runtime/debug"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/mawt-dev/MawtEmail/internal/auth"
	"github.com/mawt-dev/MawtEmail/internal/config"
	"github.com/mawt-dev/MawtEmail/internal/domain"
	"github.com/mawt-dev/MawtEmail/internal/events"
	"github.com/mawt-dev/MawtEmail/internal/geoip"
	"github.com/mawt-dev/MawtEmail/internal/metrics"
	"github.com/mawt-dev/MawtEmail/internal/smtp"
	"github.com/mawt-dev/MawtEmail/internal/storage"
	"github.com/mawt-dev/MawtEmail/internal/store"
	"github.com/mawt-dev/MawtEmail/internal/web"
)

// Server 是 HTTP API 服务的装配点,持有数据库、存储与投递路由。
type Server struct {
	trustedProxies []netip.Prefix
	cfg            *config.Config
	store          *store.Store
	storage        *storage.Storage
	router         *smtp.Router
	issuer         *auth.Issuer
	hostname       string
	logger         *slog.Logger
	limiter        *loginLimiter
	pixelLim       *pixelLimiter   // 追踪像素端点按 IP 限流
	sendLim        *sendLimiter    // 发信频率按用户限流
	loginCodeGuard *loginCodeGuard // 登录邮箱验证码防轰炸/防枚举
	bus            *events.Bus
	metrics        *metrics.Registry
	geoipDB        *geoip.Reader // IP 地理位置查询(可为 nil)
	permCache      *permCache    // RBAC 权限集缓存(角色变更时整表失效)
	startTime      time.Time     // 进程启动时间(系统状态页运行时长)
	unlockMu       sync.Mutex
	unlockGrants   map[string]time.Time // access-session unlock grants

	// applyOutboxRetry 非空时,重试设置保存后调用(由 main 注入队列策略回调,实时生效)。
	applyOutboxRetryFn func(domain.OutboxRetrySettings)
}

// New 创建 API 服务。bus 可为 nil(禁用实时通知)。
func New(cfg *config.Config, st *store.Store, s *storage.Storage, r *smtp.Router, logger *slog.Logger, bus *events.Bus) *Server {
	srv := &Server{
		cfg:            cfg,
		store:          st,
		storage:        s,
		router:         r,
		issuer:         auth.NewIssuer(cfg.Auth.JWTSecret, cfg.Auth.RefreshSecret),
		hostname:       cfg.SMTP.Hostname,
		logger:         logger,
		limiter:        newLoginLimiter(),
		pixelLim:       newPixelLimiter(),
		sendLim:        newSendLimiter(),
		loginCodeGuard: newLoginCodeGuard(),
		bus:            bus,
		permCache:      newPermCache(),
		startTime:      time.Now(),
		unlockGrants:   make(map[string]time.Time),
	}
	for _, raw := range cfg.HTTP.TrustedProxies {
		prefix, err := netip.ParsePrefix(raw)
		if err != nil {
			logger.Warn("ignoring invalid trusted proxy CIDR", "cidr", raw)
			continue
		}
		srv.trustedProxies = append(srv.trustedProxies, prefix.Masked())
	}
	// 应用管理端已保存的登录爆破保护参数(重启后保持生效;无记录时保持默认)
	srv.applyLoginLimit(srv.loginLimitSettings(context.Background()))
	return srv
}

// SetOutboxRetryApplier 注入外发队列重试策略应用回调(保存设置后实时生效,无需重启)。
func (s *Server) SetOutboxRetryApplier(fn func(domain.OutboxRetrySettings)) {
	s.applyOutboxRetryFn = fn
}

// applyOutboxRetry 把规范化后的重试设置推送给外发队列(未注入回调时忽略)。
func (s *Server) applyOutboxRetry(c domain.OutboxRetrySettings) {
	if s.applyOutboxRetryFn != nil {
		s.applyOutboxRetryFn(c)
	}
}

// SetMetrics 注入指标注册表(非空且配置开启时暴露 /metrics)。
func (s *Server) SetMetrics(reg *metrics.Registry) {
	s.metrics = reg
}

// SetGeoIP 注入 GeoIP 数据库读取器(可为 nil,此时地理位置查询不生效)。
func (s *Server) SetGeoIP(r *geoip.Reader) {
	s.geoipDB = r
}

// StartJanitor 启动后台状态清理协程(登录限流器与像素限流器的过期条目),ctx 取消时退出。
func (s *Server) StartJanitor(ctx context.Context) {
	go func() {
		ticker := time.NewTicker(10 * time.Minute)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				now := time.Now()
				s.limiter.cleanup(30*time.Minute, now)
				s.pixelLim.cleanup(10*time.Minute, now)
				s.sendLim.cleanup(10*time.Minute, now)
				s.unlockMu.Lock()
				for key, expires := range s.unlockGrants {
					if !expires.After(now) {
						delete(s.unlockGrants, key)
					}
				}
				s.unlockMu.Unlock()
			}
		}
	}()
}

// ServeHTTP 使 Server 直接作为 http.Handler 使用。
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.routes().ServeHTTP(w, r)
}

// AdminHandler 返回管理端独立监听的 http.Handler(配置 http.admin_addr 非空时启用)。
// 仅暴露:管理端 SPA 静态资源 + 认证登录/刷新 + /me + /api/v1/admin/*(需管理员)。
func (s *Server) AdminHandler() http.Handler {
	mux := http.NewServeMux()

	// 健康检查(供管理端域名的反代/编排探活)
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	})
	mux.HandleFunc("GET /api/v1/ping", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	mux.HandleFunc("POST /api/v1/auth/login", s.handleAdminLogin)
	mux.HandleFunc("POST /api/v1/auth/refresh", s.handleRefresh)
	mux.HandleFunc("POST /api/v1/auth/admin-2fa", s.handleAdminTwoFA)
	mux.Handle("POST /api/v1/auth/logout", s.requireAuth(http.HandlerFunc(s.handleLogout)))
	mux.Handle("GET /api/v1/me", s.requireAuth(http.HandlerFunc(s.handleMe)))
	// 站点品牌(登录页与浏览器标签用,无需认证)与 /favicon.ico 首帧图标兑底
	mux.HandleFunc("GET /api/v1/public/brand", s.handlePublicBrand)
	mux.HandleFunc("GET /favicon.ico", s.handleFavicon)
	// 管理端外观/头像持久化:与客户端同一账号共享 user_prefs
	mux.Handle("GET /api/v1/prefs", s.requireAuth(http.HandlerFunc(s.handleGetPrefs)))
	mux.Handle("PUT /api/v1/prefs", s.requireAuth(http.HandlerFunc(s.handlePutPrefs)))
	// 管理员账户安全:与客户端共享 TOTP 与个人认证策略。
	mux.Handle("GET /api/v1/2fa/status", s.requireAuth(http.HandlerFunc(s.handle2FAStatus)))
	mux.Handle("POST /api/v1/2fa/setup", s.requireAuth(http.HandlerFunc(s.handle2FASetup)))
	mux.Handle("POST /api/v1/2fa/enable", s.requireAuth(http.HandlerFunc(s.handle2FAEnable)))
	mux.Handle("POST /api/v1/2fa/disable", s.requireAuth(http.HandlerFunc(s.handle2FADisable)))
	mux.Handle("POST /api/v1/2fa/recovery", s.requireAuth(http.HandlerFunc(s.handleGenerateRecovery)))

	// 管理员路由(需认证;每条路由按 RBAC 权限码校验)
	mux.Handle("/api/v1/admin/", s.requireAuth(s.adminRoutes()))

	// 管理端 SPA 静态资源(未知路径回退 index.html)
	mux.Handle("/", spaHandler(web.AdminFS))

	return s.corsMiddleware(logMiddleware(s.logger, mux))
}

// routes 装配 HTTP 路由。
func (s *Server) routes() http.Handler {
	mux := http.NewServeMux()

	// 公开路由:健康检查与认证
	mux.HandleFunc("GET /api/v1/ping", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	mux.HandleFunc("POST /api/v1/auth/login", s.handleLogin)
	mux.HandleFunc("POST /api/v1/auth/login-code", s.handleSendLoginCode)
	mux.HandleFunc("POST /api/v1/auth/login-code-verify", s.handleLoginCodeVerify)
	mux.HandleFunc("POST /api/v1/auth/refresh", s.handleRefresh)
	mux.HandleFunc("POST /api/v1/auth/2fa", s.handleTwoFA)
	mux.HandleFunc("POST /api/v1/auth/forgot-password", s.handleForgotPassword)
	mux.HandleFunc("POST /api/v1/auth/reset-password", s.handleResetPassword)
	// 公开配置/人机验证/开放注册(登录注册页用,无需认证)
	mux.HandleFunc("GET /api/v1/public/config", s.handlePublicConfig)
	mux.HandleFunc("GET /api/v1/auth/captcha", s.handleNewCaptcha)
	mux.HandleFunc("POST /api/v1/auth/verify-code", s.handleSendVerifyCode)
	mux.HandleFunc("POST /api/v1/auth/register", s.handleRegister)
	mux.Handle("POST /api/v1/auth/logout", s.requireAuth(http.HandlerFunc(s.handleLogout)))
	// 公开协议列表(关于我们页)与公开协议 HTML 页面(无鉴权;内容由管理端维护)
	mux.HandleFunc("GET /api/v1/agreements", s.handleListAgreements)
	mux.HandleFunc("GET /agreements/{id}", s.handleAgreementPage)
	// 公开版本信息(关于我们页展示,无需认证)
	mux.HandleFunc("GET /api/v1/public/version", s.handlePublicVersion)
	// 站点品牌(登录/注册页与浏览器标签用,无需认证)与 /favicon.ico 首帧图标兑底
	mux.HandleFunc("GET /api/v1/public/brand", s.handlePublicBrand)
	mux.HandleFunc("GET /favicon.ico", s.handleFavicon)
	// SSE 用 query token 认证(EventSource 无法设置请求头)
	mux.HandleFunc("GET /api/v1/events", s.handleEvents)
	// 邮件追踪像素:收件人加载正文时触发(令牌随机,无鉴权;仅标记已读)
	mux.HandleFunc("GET /api/v1/track/{token}", s.handleTrackPixel)
	// Prometheus 指标(metrics.enabled 时暴露)
	if s.cfg.Metrics.Enabled && s.metrics != nil {
		mux.Handle("GET /metrics", s.metrics.Handler())
	}

	// CalDAV/CardDAV 协议暴露(RFC 4791/6352,Basic 认证;V4 路线图)
	mux.HandleFunc("/.well-known/caldav", s.handleWellKnownCalDAV)
	mux.HandleFunc("/.well-known/carddav", s.handleWellKnownCardDAV)
	mux.HandleFunc("/caldav", s.handleCalDAV)
	mux.HandleFunc("/caldav/", s.handleCalDAV)
	mux.HandleFunc("/carddav", s.handleCardDAV)
	mux.HandleFunc("/carddav/", s.handleCardDAV)
	// 云附件下载:公开接口,链接携带一次性令牌(含过期时间),无需登录
	mux.HandleFunc("GET /api/v1/cloud-files/{id}/download", s.handleDownloadCloudFile)

	// 管理员路由(需认证;每条路由按 RBAC 权限码校验)
	mux.Handle("/api/v1/admin/", s.requireAuth(s.adminRoutes()))

	// 需认证路由(见 auth.go 中的 requireAuth)
	mux.Handle("/api/v1/", s.requireAuth(s.protectedRoutes()))

	// Webmail 静态资源(SPA,未知路径回退 index.html)
	mux.Handle("/", spaHandler(web.FS))

	return s.corsMiddleware(logMiddleware(s.logger, mux))
}

// spaHandler 服务前端静态资源,非文件路径回退到 index.html(React Router 前端路由)。
// 缓存策略:/assets/* 文件名自带内容指纹,可长期强缓存;index.html 必须每次回源校验,
// 否则前端发版后浏览器仍命中旧 index.html 而继续加载已被替换的旧 JS,界面看着像「没生效」。
func spaHandler(distFS fs.FS) http.Handler {
	fileServer := http.FileServer(http.FS(distFS))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := strings.TrimPrefix(r.URL.Path, "/")
		if p == "" {
			p = "index.html"
		}
		if _, err := fs.Stat(distFS, p); err != nil {
			// SPA 回退:交给 index.html
			r.URL.Path = "/"
			p = "index.html"
		}
		if strings.HasPrefix(p, "assets/") {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		} else {
			w.Header().Set("Cache-Control", "no-cache")
		}
		fileServer.ServeHTTP(w, r)
	})
}

// protectedRoutes 装配需要 JWT 的路由。
func (s *Server) protectedRoutes() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /api/v1/me", s.handleMe)
	mux.HandleFunc("PUT /api/v1/me", s.handleUpdateMe)
	mux.HandleFunc("DELETE /api/v1/me", s.handleDeleteMe)
	mux.HandleFunc("GET /api/v1/trusted-emails", s.handleGetTrustedEmails)
	mux.HandleFunc("POST /api/v1/trusted-emails/verify-code", s.handleSendTrustedEmailCode)
	mux.HandleFunc("POST /api/v1/trusted-emails/confirm", s.handleConfirmTrustedEmail)
	mux.HandleFunc("GET /api/v1/2fa/status", s.handle2FAStatus)
	mux.HandleFunc("POST /api/v1/2fa/setup", s.handle2FASetup)
	mux.HandleFunc("POST /api/v1/2fa/enable", s.handle2FAEnable)
	mux.HandleFunc("POST /api/v1/2fa/disable", s.handle2FADisable)
	mux.HandleFunc("POST /api/v1/2fa/recovery", s.handleGenerateRecovery)
	// 发件身份(主邮箱 + 本人别名)
	mux.HandleFunc("GET /api/v1/identities", s.handleIdentities)
	// 登录会话管理(设备列表/远程登出)
	mux.HandleFunc("GET /api/v1/sessions", s.handleListSessions)
	mux.HandleFunc("DELETE /api/v1/sessions/{id}", s.handleRevokeSession)
	mux.HandleFunc("GET /api/v1/mailboxes", s.handleMailboxes)
	mux.HandleFunc("GET /api/v1/quota", s.handleQuota)
	mux.HandleFunc("GET /api/v1/limits", s.handleGetLimits)
	mux.HandleFunc("GET /api/v1/server-settings", s.handleServerSettings)
	mux.HandleFunc("PATCH /api/v1/server-settings", s.handlePatchServerSettings)
	mux.HandleFunc("GET /api/v1/audit", s.handleMyAudit)
	// 自定义文件夹(与 IMAP CREATE/RENAME/DELETE 共享 imap_state 登记)
	mux.HandleFunc("GET /api/v1/folders", s.handleListFolders)
	mux.HandleFunc("POST /api/v1/folders", s.handleCreateFolder)
	mux.HandleFunc("PATCH /api/v1/folders/{name}", s.handleRenameFolder)
	mux.HandleFunc("DELETE /api/v1/folders/{name}", s.handleDeleteFolder)
	mux.HandleFunc("GET /api/v1/mails", s.handleListMails)
	mux.HandleFunc("POST /api/v1/mails/batch", s.handleBatchMails)
	mux.HandleFunc("GET /api/v1/mails/{id}", s.handleGetMail)
	mux.HandleFunc("PATCH /api/v1/mails/{id}", s.handleUpdateMail)
	mux.HandleFunc("PUT /api/v1/mails/{id}/note", s.handleUpdateMailNote)
	mux.HandleFunc("POST /api/v1/mails/{id}/reject", s.handleRejectMail)
	mux.HandleFunc("DELETE /api/v1/mails/{id}", s.handleDeleteMail)
	mux.HandleFunc("POST /api/v1/mails/{id}/spam", s.handleSpamMail)
	mux.HandleFunc("POST /api/v1/mails/{id}/not-spam", s.handleNotSpamMail)
	mux.HandleFunc("GET /api/v1/mails/export.mbox", s.handleExportMbox)
	// 邮件误删恢复(彻底删除后的保留期内可一键恢复)
	mux.HandleFunc("GET /api/v1/mails/recoverable", s.handleListRecoverableMails)
	mux.HandleFunc("POST /api/v1/mails/{id}/recover", s.handleRecoverMail)
	// 标签系统(邮件打标签/左侧栏标签分组)
	mux.HandleFunc("GET /api/v1/labels", s.handleListLabels)
	mux.HandleFunc("POST /api/v1/labels", s.handleCreateLabel)
	mux.HandleFunc("PATCH /api/v1/labels/{id}", s.handleUpdateLabel)
	mux.HandleFunc("DELETE /api/v1/labels/{id}", s.handleDeleteLabel)
	mux.HandleFunc("POST /api/v1/labels/reorder", s.handleReorderLabels)
	mux.HandleFunc("GET /api/v1/labels/{id}/mails", s.handleListMailsByLabel)
	// 标签分组(标签管理弹窗中栏:类型/项目/进度/优先级)
	mux.HandleFunc("GET /api/v1/label-groups", s.handleListLabelGroups)
	mux.HandleFunc("POST /api/v1/label-groups", s.handleCreateLabelGroup)
	mux.HandleFunc("PATCH /api/v1/label-groups/{id}", s.handleUpdateLabelGroup)
	mux.HandleFunc("DELETE /api/v1/label-groups/{id}", s.handleDeleteLabelGroup)
	mux.HandleFunc("POST /api/v1/label-groups/reorder", s.handleReorderLabelGroups)
	// 邮件模板
	mux.HandleFunc("GET /api/v1/templates", s.handleListTemplates)
	mux.HandleFunc("POST /api/v1/templates", s.handleCreateTemplate)
	mux.HandleFunc("PUT /api/v1/templates/{id}", s.handleUpdateTemplate)
	mux.HandleFunc("DELETE /api/v1/templates/{id}", s.handleDeleteTemplate)
	mux.HandleFunc("GET /api/v1/mails/{id}/raw", s.handleGetRawMail)
	mux.HandleFunc("POST /api/v1/mails/{id}/translate", s.handleTranslateMail)
	mux.HandleFunc("GET /api/v1/search", s.handleSearch)
	mux.HandleFunc("POST /api/v1/send", s.handleSend)
	mux.HandleFunc("POST /api/v1/drafts", s.handleCreateDraft)
	mux.HandleFunc("PUT /api/v1/drafts/{id}", s.handleUpdateDraft)
	mux.HandleFunc("GET /api/v1/mails/{id}/attachments", s.handleListAttachments)
	mux.HandleFunc("GET /api/v1/mails/{id}/attachments/download-all", s.handleDownloadAllAttachments)
	mux.HandleFunc("POST /api/v1/mails/attachments/download-batch", s.handleDownloadBatchAttachments)
	mux.HandleFunc("GET /api/v1/mails/{id}/attachments/{idx}/download", s.handleDownloadAttachment)
	mux.HandleFunc("POST /api/v1/mails/{id}/receipt", s.handleSendReceipt)
	mux.HandleFunc("GET /api/v1/mails/{id}/tracking", s.handleMailTracking)
	mux.HandleFunc("GET /api/v1/tracking", s.handleListTracking)
	mux.HandleFunc("POST /api/v1/mails/{id}/invite-reply", s.handleSendInviteReply)
	// 通知公告(铃铛未读公告列表 / 标记已读)
	mux.HandleFunc("GET /api/v1/announcements", s.handleListAnnouncements)
	mux.HandleFunc("POST /api/v1/announcements/{id}/read", s.handleMarkAnnouncementRead)
	mux.HandleFunc("DELETE /api/v1/announcements/{id}", s.handleDeleteAnnouncementForUser)
	mux.HandleFunc("GET /api/v1/notifications", s.handleListUserNotifications)
	mux.HandleFunc("POST /api/v1/notifications/{id}/read", s.handleMarkUserNotificationRead)
	mux.HandleFunc("DELETE /api/v1/notifications/{id}", s.handleDeleteUserNotification)

	// 自动化:自动回复/转发偏好 + 过滤规则
	mux.HandleFunc("GET /api/v1/prefs", s.handleGetPrefs)
	mux.HandleFunc("PUT /api/v1/prefs", s.handlePutPrefs)
	mux.HandleFunc("GET /api/v1/filters", s.handleListFilters)
	mux.HandleFunc("POST /api/v1/filters", s.handleCreateFilter)
	mux.HandleFunc("PATCH /api/v1/filters/{id}", s.handleUpdateFilter)
	mux.HandleFunc("DELETE /api/v1/filters/{id}", s.handleDeleteFilter)

	// 邮件签名(多签名管理)
	mux.HandleFunc("GET /api/v1/signatures", s.handleListSignatures)
	mux.HandleFunc("POST /api/v1/signatures", s.handleCreateSignature)
	mux.HandleFunc("PUT /api/v1/signatures/{id}", s.handleUpdateSignature)
	mux.HandleFunc("DELETE /api/v1/signatures/{id}", s.handleDeleteSignature)

	// 通讯录
	mux.HandleFunc("GET /api/v1/contacts", s.handleListContacts)
	mux.HandleFunc("GET /api/v1/contacts/suggest", s.handleSuggestContacts)
	mux.HandleFunc("GET /api/v1/contacts/export", s.handleExportContacts)
	mux.HandleFunc("POST /api/v1/contacts/import", s.handleImportContacts)
	mux.HandleFunc("POST /api/v1/contacts", s.handleCreateContact)
	mux.HandleFunc("POST /api/v1/contacts/batch-delete", s.handleBatchDeleteContacts)
	mux.HandleFunc("POST /api/v1/contacts/{id}/star", s.handleStarContact)
	mux.HandleFunc("PUT /api/v1/contacts/{id}", s.handleUpdateContact)
	mux.HandleFunc("DELETE /api/v1/contacts/{id}", s.handleDeleteContact)

	// 个人联系人组(区别于管理端邮件组)
	mux.HandleFunc("GET /api/v1/contact-groups", s.handleListContactGroups)
	mux.HandleFunc("POST /api/v1/contact-groups", s.handleCreateContactGroup)
	mux.HandleFunc("PATCH /api/v1/contact-groups/{id}", s.handleRenameContactGroup)
	mux.HandleFunc("DELETE /api/v1/contact-groups/{id}", s.handleDeleteContactGroup)
	mux.HandleFunc("GET /api/v1/contact-groups/{id}/members", s.handleListGroupMembers)
	mux.HandleFunc("POST /api/v1/contact-groups/{id}/members", s.handleAddGroupMember)
	mux.HandleFunc("DELETE /api/v1/contact-groups/{id}/members/{contactId}", s.handleRemoveGroupMember)

	// 客户端邮件群(创建/加入/审批,对标网易邮箱大师;底层复用 mail_lists 投递)
	mux.HandleFunc("GET /api/v1/mail-lists", s.handleListMyMailLists)
	mux.HandleFunc("POST /api/v1/mail-lists", s.handleCreateMyMailList)
	mux.HandleFunc("POST /api/v1/mail-lists/join", s.handleJoinMailList)
	mux.HandleFunc("GET /api/v1/mail-list-invitations/{token}", s.handleGetMailListInvitation)
	mux.HandleFunc("POST /api/v1/mail-list-invitations/{token}/accept", s.handleAcceptMailListInvitation)
	mux.HandleFunc("GET /api/v1/mail-lists/mentions", s.handleListMyMentions)
	mux.HandleFunc("POST /api/v1/mail-lists/mentions/read", s.handleMarkMyMentionsRead)
	mux.HandleFunc("GET /api/v1/mail-lists/{id}/requests", s.handleListMailListRequests)
	mux.HandleFunc("POST /api/v1/mail-lists/{id}/requests/{reqId}", s.handleReviewMailListRequest)
	mux.HandleFunc("GET /api/v1/mail-lists/{id}/members", s.handleListMyMailListMembers)
	mux.HandleFunc("GET /api/v1/mail-lists/{id}/messages", s.handleListMyMailListMessages)
	mux.HandleFunc("POST /api/v1/mail-lists/{id}/members", s.handleAddMyMailListMember)
	mux.HandleFunc("POST /api/v1/mail-lists/{id}/invitations", s.handleCreateMailListInvitation)
	mux.HandleFunc("PATCH /api/v1/mail-lists/{id}/members/{memberId}/role", s.handleSetMailListMemberRole)
	mux.HandleFunc("PUT /api/v1/mail-lists/{id}/admins", s.handleSetMyMailListAdmins)
	mux.HandleFunc("POST /api/v1/mail-lists/{id}/transfer", s.handleTransferMyMailList)
	mux.HandleFunc("DELETE /api/v1/mail-lists/{id}/members/{memberId}", s.handleRemoveMyMailListMember)
	mux.HandleFunc("GET /api/v1/mail-lists/{id}/settings", s.handleGetMyMailListSettings)
	mux.HandleFunc("PUT /api/v1/mail-lists/{id}/settings", s.handleUpdateMyMailListSettings)
	mux.HandleFunc("PATCH /api/v1/mail-lists/{id}", s.handleUpdateMyMailList)
	mux.HandleFunc("POST /api/v1/mail-lists/{id}/clear", s.handleClearMyMailListChat)
	mux.HandleFunc("DELETE /api/v1/mail-lists/{id}/chat", s.handleDeleteMyMailListChat)
	mux.HandleFunc("POST /api/v1/mail-lists/{id}/leave", s.handleLeaveMyMailList)
	mux.HandleFunc("DELETE /api/v1/mail-lists/{id}", s.handleDeleteMyMailList)

	// 邮件聚合规则(系统按账号自动生成，用户只能排序/删除)
	mux.HandleFunc("GET /api/v1/aggregate-rules", s.handleListAggregateRules)
	mux.HandleFunc("POST /api/v1/aggregate-rules", s.handleCreateAggregateRule)
	mux.HandleFunc("PUT /api/v1/aggregate-rules/order", s.handleUpdateAggregateRuleOrder)
	mux.HandleFunc("DELETE /api/v1/aggregate-rules/{id}", s.handleDeleteAggregateRule)

	// 日历事件(应用内,CalDAV 预留)
	mux.HandleFunc("GET /api/v1/calendar/events", s.handleListCalendarEvents)
	mux.HandleFunc("POST /api/v1/calendar/events", s.handleCreateCalendarEvent)
	mux.HandleFunc("PUT /api/v1/calendar/events/{id}", s.handleUpdateCalendarEvent)
	mux.HandleFunc("DELETE /api/v1/calendar/events/{id}", s.handleDeleteCalendarEvent)
	mux.HandleFunc("POST /api/v1/calendar/events/{id}/invite", s.handleSendEventInvite)

	// 外发队列(定时发送/撤回)
	mux.HandleFunc("GET /api/v1/outbox", s.handleListMyOutbox)
	mux.HandleFunc("DELETE /api/v1/outbox/{id}", s.handleCancelOutbox)

	// 登录态自助改密
	mux.HandleFunc("POST /api/v1/password/change", s.handleChangePassword)

	// 待办任务
	mux.HandleFunc("GET /api/v1/tasks", s.handleListTasks)
	mux.HandleFunc("POST /api/v1/tasks", s.handleCreateTask)
	mux.HandleFunc("PATCH /api/v1/tasks/{id}", s.handleUpdateTask)
	mux.HandleFunc("POST /api/v1/tasks/{id}/toggle", s.handleToggleTaskDone)
	mux.HandleFunc("DELETE /api/v1/tasks/{id}", s.handleDeleteTask)

	// 保存的搜索
	mux.HandleFunc("GET /api/v1/saved-searches", s.handleListSavedSearches)
	mux.HandleFunc("POST /api/v1/saved-searches", s.handleCreateSavedSearch)
	mux.HandleFunc("DELETE /api/v1/saved-searches/{id}", s.handleDeleteSavedSearch)

	// 笔记
	mux.HandleFunc("GET /api/v1/notes", s.handleListNotes)
	mux.HandleFunc("POST /api/v1/notes", s.handleCreateNote)
	mux.HandleFunc("PUT /api/v1/notes/{id}", s.handleUpdateNote)
	mux.HandleFunc("DELETE /api/v1/notes/{id}", s.handleDeleteNote)

	// 云文件(大文件独立存储,过期链接下载;下载接口公开令牌校验)
	mux.HandleFunc("GET /api/v1/cloud-files", s.handleListCloudFiles)
	mux.HandleFunc("GET /api/v1/cloud-files/usage", s.handleCloudUsage)
	mux.HandleFunc("POST /api/v1/cloud-files", s.handleUploadCloudFile)
	mux.HandleFunc("PATCH /api/v1/cloud-files/{id}", s.handleUpdateCloudFile)
	mux.HandleFunc("POST /api/v1/cloud-files/{id}/renew", s.handleRenewCloudFile)
	mux.HandleFunc("POST /api/v1/cloud-files/{id}/move", s.handleMoveCloudFile)
	mux.HandleFunc("GET /api/v1/cloud-files/{id}/content", s.handleOwnerDownloadCloudFile)
	mux.HandleFunc("DELETE /api/v1/cloud-files/{id}", s.handleDeleteCloudFile)

	// 云文件文件夹
	mux.HandleFunc("GET /api/v1/cloud-folders", s.handleListCloudFolders)
	mux.HandleFunc("POST /api/v1/cloud-folders", s.handleCreateCloudFolder)
	mux.HandleFunc("PATCH /api/v1/cloud-folders/{id}", s.handleRenameCloudFolder)
	mux.HandleFunc("DELETE /api/v1/cloud-folders/{id}", s.handleDeleteCloudFolder)

	// 外部邮箱聚合代收(POP3/IMAP)
	mux.HandleFunc("GET /api/v1/external-accounts", s.handleListExternalAccounts)
	mux.HandleFunc("POST /api/v1/external-accounts", s.handleCreateExternalAccount)
	mux.HandleFunc("PATCH /api/v1/external-accounts/{id}", s.handleUpdateExternalAccount)
	mux.HandleFunc("DELETE /api/v1/external-accounts/{id}", s.handleDeleteExternalAccount)
	mux.HandleFunc("POST /api/v1/external-accounts/{id}/fetch", s.handleFetchExternalAccount)
	mux.HandleFunc("POST /api/v1/external-accounts/fetch-all", s.handleFetchAllExternalAccounts)
	mux.HandleFunc("GET /api/v1/external-accounts/stats", s.handleExternalStats)

	// 应用安全锁(客户端解锁层校验)
	mux.HandleFunc("GET /api/v1/lock/status", s.handleLockStatus)
	mux.HandleFunc("POST /api/v1/lock/set", s.handleLockSet)
	mux.HandleFunc("POST /api/v1/lock/verify", s.handleLockVerify)
	mux.HandleFunc("POST /api/v1/lock-verify", s.handleLockVerify) // 规划文档命名别名
	mux.HandleFunc("POST /api/v1/lock/change", s.handleLockChange)
	mux.HandleFunc("POST /api/v1/lock/reset", s.handleLockReset)
	mux.HandleFunc("POST /api/v1/lock/clear", s.handleLockClear)

	// 自动回复/转发多规则(收信挂钩+每发件人每日去重)
	mux.HandleFunc("GET /api/v1/auto-rules", s.handleListAutoRules)
	mux.HandleFunc("POST /api/v1/auto-rules", s.handleCreateAutoRule)
	mux.HandleFunc("PUT /api/v1/auto-rules/{id}", s.handleUpdateAutoRule)
	mux.HandleFunc("DELETE /api/v1/auto-rules/{id}", s.handleDeleteAutoRule)

	// 日历共享与 ICS 导出
	mux.HandleFunc("GET /api/v1/calendar/shares", s.handleListCalendarShares)
	mux.HandleFunc("POST /api/v1/calendar/shares", s.handleCreateCalendarShare)
	mux.HandleFunc("DELETE /api/v1/calendar/shares/{owner}", s.handleDeleteCalendarShare)
	mux.HandleFunc("GET /api/v1/calendar/shared-events", s.handleListSharedCalendarEvents)
	mux.HandleFunc("GET /api/v1/calendar/export.ics", s.handleExportCalendarICS)

	// 委托访问(只读)
	mux.HandleFunc("GET /api/v1/delegations", s.handleListDelegations)
	mux.HandleFunc("POST /api/v1/delegations", s.handleCreateDelegation)
	mux.HandleFunc("DELETE /api/v1/delegations", s.handleDeleteDelegation)
	mux.HandleFunc("GET /api/v1/delegated/{grantor}/mails", s.handleListDelegatedMails)
	mux.HandleFunc("GET /api/v1/delegated/{grantor}/mails/{id}", s.handleGetDelegatedMail)

	// 靓号别名申请(对标网易 VIP 邮箱,本项目免费)
	mux.HandleFunc("POST /api/v1/alias-requests", s.handleCreateAliasRequest)
	mux.HandleFunc("GET /api/v1/alias-requests", s.handleListAliasRequests)
	mux.HandleFunc("DELETE /api/v1/alias-requests/{id}", s.handleDeleteAliasRequest)

	// 安全管家:敏感邮件加锁规则(对标网易「安全管家」)
	mux.HandleFunc("GET /api/v1/mail-lock-rules", s.handleListMailLockRules)
	mux.HandleFunc("POST /api/v1/mail-lock-rules", s.handleCreateMailLockRule)
	mux.HandleFunc("DELETE /api/v1/mail-lock-rules/{id}", s.handleDeleteMailLockRule)
	mux.HandleFunc("GET /api/v1/mail-lock-check", s.handleCheckMailLock)

	return mux
}

// logMiddleware 记录请求日志,并兜底捕获处理器 panic(避免直接断开连接导致前端只看到网络错误)。
func logMiddleware(logger *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// 全局安全响应头:防点击劫持/浏览器 MIME 嗅探/跨域 Referer 泄露
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "strict-origin-when-cross-origin")
		// CSP:自研净化器过滤邮件 HTML 后的兜底防线。script/object 完全禁用;
		// style 允许内联(邮件正文内联样式+React 内联样式);img 允许 http(s)/data(远程图片与头像);
		// connect 同源(API/SSE);frame 同源(附件 PDF 预览)。
		w.Header().Set("Content-Security-Policy",
			"default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; "+
				"img-src 'self' data: blob: https: http:; connect-src 'self'; "+
				"font-src 'self' data:; object-src 'none'; frame-ancestors 'none'; "+
				"base-uri 'self'; form-action 'self'; frame-src 'self'")
		start := time.Now()
		defer func() {
			if v := recover(); v != nil {
				logger.Error("http 处理器 panic",
					"method", r.Method,
					"path", r.URL.Path,
					"panic", fmt.Sprint(v),
					"stack", string(debug.Stack()),
				)
				writeErr(w, http.StatusInternalServerError, "服务器内部错误")
			}
		}()
		next.ServeHTTP(w, r)
		logger.Debug("http 请求",
			"method", r.Method,
			"path", r.URL.Path,
			"remote", r.RemoteAddr,
			"duration", time.Since(start).String(),
		)
	})
}

// accountKeyFromRequest 从查询参数 account_id 解析账号 key。
// "local" 返回 "local";"ext:123" 返回 "ext:123";未提供或为空时默认返回 "local"。
func accountKeyFromRequest(r *http.Request) string {
	v := strings.TrimSpace(r.URL.Query().Get("account_id"))
	if v == "" {
		return "local"
	}
	return v
}

// accountIDFromKey 把前端账号 key 转换为数据库存储的 account_id。
// "local" 或无法识别返回 0;"ext:123" 返回 123。
func accountIDFromKey(key string) int64 {
	if strings.HasPrefix(key, "ext:") {
		if id, err := strconv.ParseInt(key[4:], 10, 64); err == nil {
			return id
		}
	}
	return 0
}

// writeJSON 以 JSON 格式写出响应。
func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// writeList 以 JSON 写出列表;nil 切片兜底为空数组,避免前端收到 null。
func writeList[T any](w http.ResponseWriter, items []T) {
	if items == nil {
		items = []T{}
	}
	writeJSON(w, http.StatusOK, items)
}

// writeItems 以 JSON 写出 {"items":[...]} 包裹列表;nil 切片兜底为空数组。
func writeItems[T any](w http.ResponseWriter, items []T) {
	if items == nil {
		items = []T{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

// writePaged 以 JSON 写出 {"items":[...], "total":N} 分页列表;nil 切片兜底为空数组。
func writePaged[T any](w http.ResponseWriter, items []T, total int64) {
	if items == nil {
		items = []T{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "total": total})
}

// writeErr 以 JSON 格式写出错误响应。
func writeErr(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}
