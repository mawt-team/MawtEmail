package api

import (
	"context"
	"net/http"
	"strconv"
	"strings"
)

// primaryDomain 返回主域名(登录/注册页 @后缀输入用)。
// 优先取 domains 表主域,其次取配置 primary_domain,最后届底 SMTP 主机名。
func (s *Server) primaryDomain(ctx context.Context) string {
	if name := s.store.GetPrimaryDomain(ctx); name != "" {
		return name
	}
	if name := strings.TrimSpace(s.cfg.Server.PrimaryDomain); name != "" {
		return name
	}
	return strings.TrimSpace(s.cfg.SMTP.Hostname)
}

// portOf 从 ":587" / "587" / "0.0.0.0:587" 中提取端口号;空串或非法返回 0。
func portOf(addr string) int {
	addr = strings.TrimSpace(addr)
	if addr == "" {
		return 0
	}
	if i := strings.LastIndexByte(addr, ':'); i >= 0 {
		addr = addr[i+1:]
	}
	n, err := strconv.Atoi(addr)
	if err != nil || n <= 0 || n > 65535 {
		return 0
	}
	return n
}

// serverSettingsView 是收发信服务器参数+用户协议开关(设置中心《POP3/SMTP/IMAP》页展示用)。
type serverSettingsView struct {
	Hostname string            `json:"hostname"` // 服务器地址(第三方客户端配置用)
	TLSReady bool              `json:"tls_ready"` // 是否已配置 TLS 证书(决定 SSL 端口是否可用)
	IMAP     protocolSettings  `json:"imap"`
	POP3     protocolSettings  `json:"pop3"`
	SMTP     protocolSettings  `json:"smtp"`
	// 用户层协议开关(可由用户自行关闭对应协议客户端访问)
	ImapEnabled bool `json:"imap_enabled"` // 用户是否开启 IMAP 访问
	Pop3Enabled bool `json:"pop3_enabled"` // 用户是否开启 POP3 访问
	// LocalDomains 为本服务器受管域名(添加邮箱时识别同域邮箱,直接本地关联无需外网配置)
	LocalDomains []string `json:"local_domains"`
}

type protocolSettings struct {
	Enabled  bool `json:"enabled"`   // 服务已启用
	Port     int  `json:"port"`      // 普通端口(IMAP 143 / POP3 110 / SMTP 587)
	SSLPort  int  `json:"ssl_port"`  // SSL 端口(IMAPS 993 / POP3S 995 / SMTPS 465;未启用为 0)
}

// handleServerSettings 返回本服务器收发信参数+用户协议开关(登录后可见,供第三方邮件客户端配置)。
func (s *Server) handleServerSettings(w http.ResponseWriter, r *http.Request) {
	cfg := s.cfg.SMTP
	view := serverSettingsView{
		Hostname: cfg.Hostname,
		TLSReady: cfg.TLSCertFile != "" && cfg.TLSKeyFile != "",
		IMAP: protocolSettings{
			Enabled: portOf(cfg.ImapAddr) > 0 || portOf(cfg.ImapsAddr) > 0,
			Port:    portOf(cfg.ImapAddr),
			SSLPort: portOf(cfg.ImapsAddr),
		},
		POP3: protocolSettings{
			Enabled: portOf(cfg.Pop3Addr) > 0,
			Port:    portOf(cfg.Pop3Addr),
		},
		SMTP: protocolSettings{
			Enabled:  portOf(cfg.SubmitAddr) > 0 || portOf(cfg.SMTPSAddr) > 0,
			Port:     portOf(cfg.SubmitAddr),
			SSLPort:  portOf(cfg.SMTPSAddr),
		},
		// 用户层开关默认全开：无偏好记录时回弹 true
		ImapEnabled: true,
		Pop3Enabled: true,
	}
	// 本服务器受管域名(同域邮箱本地关联识别用)
	if domains, err := s.store.ListDomains(r.Context()); err == nil {
		view.LocalDomains = make([]string, 0, len(domains))
		for _, d := range domains {
			view.LocalDomains = append(view.LocalDomains, d.Name)
		}
	}
	// 有 JWT 时读取用户个人设置
	if uid := currentUserID(r); uid > 0 {
		if p, err := s.store.GetUserPrefs(r.Context(), uid); err == nil {
			view.ImapEnabled = p.ImapEnabled
			view.Pop3Enabled = p.Pop3Enabled
		}
	}
	writeJSON(w, http.StatusOK, view)
}

// handlePatchServerSettings 保存用户级协议开关(imap_enabled / pop3_enabled)。
func (s *Server) handlePatchServerSettings(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ImapEnabled *bool `json:"imap_enabled"`
		Pop3Enabled *bool `json:"pop3_enabled"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "请求体格式错误")
		return
	}
	uid := currentUserID(r)
	p, err := s.store.GetUserPrefs(r.Context(), uid)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "查询偏好失败")
		return
	}
	if req.ImapEnabled != nil {
		p.ImapEnabled = *req.ImapEnabled
	}
	if req.Pop3Enabled != nil {
		p.Pop3Enabled = *req.Pop3Enabled
	}
	p.UserID = uid
	if err := s.store.UpsertUserPrefs(r.Context(), uid, p); err != nil {
		writeErr(w, http.StatusInternalServerError, "保存失败")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{
		"imap_enabled": p.ImapEnabled,
		"pop3_enabled": p.Pop3Enabled,
	})
}
