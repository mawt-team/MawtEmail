package api

import (
	"context"
	"net/http"
	"time"

	"github.com/mawtemail/mawtemail/internal/antivirus"
)

// Version 是服务版本号(客户端「关于我们」与管理端系统状态页展示)。
// 构建脚本通过 -ldflags "-X github.com/mawtemail/mawtemail/internal/api.Version=<ver>" 注入;
// 未注入时为开发默认值。
var Version = "0.0.18"

// handlePublicVersion 返回公开版本信息(客户端「关于我们」页展示,无需认证)。
func (s *Server) handlePublicVersion(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{
		"name":    "MawtEmail",
		"version": Version,
	})
}

// handleAdminSystemStatus 返回系统状态:版本/运行时长/监听端口/DB/病毒扫描/指标/队列。
// 仅输出监听地址与健康状态,不泄露 DSN、密钥等敏感配置。
func (s *Server) handleAdminSystemStatus(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	listeners := map[string]string{
		"http":         s.cfg.HTTP.Addr,
		"health":       s.cfg.HTTP.HealthAddr,
		"admin":        s.cfg.HTTP.AdminAddr,
		"smtp_inbound": s.cfg.SMTP.InboundAddr,
		"smtp_submit":  s.cfg.SMTP.SubmitAddr,
		"smtps":        s.cfg.SMTP.SMTPSAddr,
		"pop3":         s.cfg.SMTP.Pop3Addr,
		"imap":         s.cfg.SMTP.ImapAddr,
		"imaps":        s.cfg.SMTP.ImapsAddr,
	}

	// 数据库连通性
	dbStatus := "ok"
	if err := s.store.Pool().Ping(ctx); err != nil {
		dbStatus = "error: " + err.Error()
	}

	// ClamAV 可达性(未配置为 disabled)
	clamdStatus := "disabled"
	if s.cfg.Antivirus.Enabled && s.cfg.Antivirus.ClamdAddr != "" {
		c := antivirus.New(s.cfg.Antivirus.ClamdAddr, 3*time.Second)
		if err := c.Ping(); err != nil {
			clamdStatus = "error: " + err.Error()
		} else {
			clamdStatus = "ok"
		}
	}

	// 指标与队列统计(指标注册表为空时返回空对象)
	metricsValues := map[string]int64{}
	if s.metrics != nil {
		metricsValues = s.metrics.Values()
	}
	outbox, err := s.store.CountOutboxByStatus(ctx)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "统计队列失败")
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"version":        Version,
		"uptime_seconds": int64(time.Since(s.startTime).Seconds()),
		"listeners":      listeners,
		"database":       dbStatus,
		"clamd":          clamdStatus,
		"antivirus": map[string]any{
			"enabled":     s.cfg.Antivirus.Enabled,
			"fail_closed": s.cfg.Antivirus.FailClosed,
		},
		"antispam": map[string]any{
			"enabled":      s.cfg.Antispam.Enabled,
			"greylist":     s.cfg.Antispam.Greylist,
			"greylist_ttl": s.cfg.Antispam.GreylistTTL,
			"dnsbl_count":  len(s.cfg.Antispam.DNSBL),
		},
		"metrics": metricsValues,
		"outbox":  outbox,
	})
}
