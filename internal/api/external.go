package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/mawt-dev/MawtEmail/internal/antivirus"
	"github.com/mawt-dev/MawtEmail/internal/auth"
	"github.com/mawt-dev/MawtEmail/internal/domain"
	"github.com/mawt-dev/MawtEmail/internal/fetch"
	"github.com/mawt-dev/MawtEmail/internal/store"
)

func (s *Server) externalAntivirusScanner() func(context.Context, []byte) (string, error) {
	if !s.cfg.Antivirus.Enabled || strings.TrimSpace(s.cfg.Antivirus.ClamdAddr) == "" {
		return nil
	}
	return antivirus.New(s.cfg.Antivirus.ClamdAddr, 60*time.Second).Scan
}

// externalAccountView 是返回给前端的账号视图(不含密码)。
type externalAccountView struct {
	ID          int64   `json:"id"`
	Provider    string  `json:"provider"`
	Host        string  `json:"host"`
	Port        int     `json:"port"`
	UseTLS      bool    `json:"use_tls"`
	Username    string  `json:"username"`
	Enabled     bool    `json:"enabled"`
	Folder      string  `json:"folder"`
	IsLocal     bool    `json:"is_local"` // 同域本地关联(直接读本服务器 Maildir,无网络配置)
	LastFetchAt *string `json:"last_fetch_at,omitempty"`
	LastError   string  `json:"last_error,omitempty"`
}

func toExternalView(a store.ExternalAccount) externalAccountView {
	v := externalAccountView{
		ID: a.ID, Provider: a.Provider, Host: a.Host, Port: a.Port, UseTLS: a.UseTLS,
		Username: a.Username, Enabled: a.Enabled, Folder: a.Folder, LastError: a.LastError,
		IsLocal: a.LocalUserID > 0,
	}
	if a.LastFetchAt != nil {
		s := a.LastFetchAt.Format("2006-01-02 15:04:05")
		v.LastFetchAt = &s
	}
	return v
}

// handleListExternalAccounts 返回当前用户的外部邮箱账号。
func (s *Server) handleListExternalAccounts(w http.ResponseWriter, r *http.Request) {
	items, err := s.store.ListExternalAccounts(r.Context(), currentUserID(r))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "查询外部账号失败")
		return
	}
	out := make([]externalAccountView, 0, len(items))
	for _, a := range items {
		out = append(out, toExternalView(a))
	}
	writeList(w, out)
}

// externalAccountRequest 是外部账号请求体(密码仅创建/更新时提交)。
type externalAccountRequest struct {
	Provider string `json:"provider"` // pop3 / imap
	Host     string `json:"host"`
	Port     int    `json:"port"`
	UseTLS   bool   `json:"use_tls"`
	Username string `json:"username"`
	Password string `json:"password"`
	Enabled  *bool  `json:"enabled"`
	Folder   string `json:"folder"`
}

type externalAccountUpdateRequest struct {
	Provider *string `json:"provider"`
	Host     *string `json:"host"`
	Port     *int    `json:"port"`
	UseTLS   *bool   `json:"use_tls"`
	Username *string `json:"username"`
	Password *string `json:"password"`
	Enabled  *bool   `json:"enabled"`
	Folder   *string `json:"folder"`
}

// isManagedDomain 判断邮箱域名是否属于本服务器受管域(同域本地关联的前提)。
func (s *Server) isManagedDomain(ctx context.Context, email string) bool {
	at := strings.LastIndex(email, "@")
	if at <= 0 || at == len(email)-1 {
		return false
	}
	_, err := s.store.GetDomainByName(ctx, email[at+1:])
	return err == nil
}

// verifyLocalLink 同域本地关联验证:目标邮箱必须存在、激活、非当前登录账号,且密码正确。
// 返回目标用户,供创建/更新时写入 local_user_id。
func (s *Server) verifyLocalLink(ctx context.Context, currentUID int64, username, password string) (*domain.User, error) {
	u, _, err := s.store.GetUserByEmail(ctx, username)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return nil, errors.New("该邮箱在本服务器不存在")
		}
		return nil, err
	}
	if u.ID == currentUID {
		return nil, errors.New("不能关联当前登录的邮箱")
	}
	if !u.IsActive {
		return nil, errors.New("该邮箱账户未激活,无法关联")
	}
	ok, err := auth.VerifyPassword(u.PasswordHash, password)
	if err != nil {
		return nil, fmt.Errorf("密码验证失败: %w", err)
	}
	if !ok {
		return nil, errors.New("密码错误,无法关联该邮箱")
	}
	return u, nil
}

// handleCreateExternalAccount 添加外部邮箱账号(密码加密存储)。
func (s *Server) handleCreateExternalAccount(w http.ResponseWriter, r *http.Request) {
	var req externalAccountRequest
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "请求体格式错误")
		return
	}
	req.Provider = strings.ToLower(strings.TrimSpace(req.Provider))
	if req.Provider != "pop3" && req.Provider != "imap" {
		writeErr(w, http.StatusBadRequest, "协议仅支持 pop3/imap")
		return
	}
	req.Host = strings.TrimSpace(req.Host)
	if req.Host == "" || req.Username == "" || req.Password == "" {
		writeErr(w, http.StatusBadRequest, "请填写服务器地址、账号与密码")
		return
	}
	// 关联邮箱数量上限(账户级优先,全局兜底,0=不限)。
	maxExt := 0
	if u := s.currentUser(r); u != nil {
		maxExt = limitValueInt(u.MaxExternalAccounts, s.cfg.Limits.MaxExternalAccounts)
	}
	if maxExt > 0 {
		if list, lErr := s.store.ListExternalAccounts(r.Context(), currentUserID(r)); lErr == nil && len(list) >= maxExt {
			writeErr(w, http.StatusBadRequest, fmt.Sprintf("关联邮箱数已达上限 %d", maxExt))
			return
		}
	}
	if req.Port == 0 {
		if req.Provider == "pop3" {
			req.Port = 995
		} else {
			req.Port = 993
		}
	}
	if req.Port < 1 || req.Port > 65535 || !s.canMoveTo(r, req.Folder) && req.Folder != "" {
		writeErr(w, http.StatusBadRequest, "端口或目标文件夹无效")
		return
	}
	uid := currentUserID(r)
	a := &store.ExternalAccount{
		UserID: uid, Provider: req.Provider, Host: req.Host, Port: req.Port,
		UseTLS: req.UseTLS, Username: req.Username, Enabled: true, Folder: req.Folder,
	}
	// 同域本地关联:目标邮箱属于本服务器受管域时,本地验证密码后直接关联,
	// 无需 POP3/IMAP 外网连接验证,也不受目标用户协议开关限制。
	if s.isManagedDomain(r.Context(), req.Username) {
		link, lErr := s.verifyLocalLink(r.Context(), uid, req.Username, req.Password)
		if lErr != nil {
			s.logger.Warn("同域邮箱本地关联验证失败", "username", req.Username, "error", lErr)
			writeErr(w, http.StatusBadRequest, lErr.Error())
			return
		}
		a.Provider = "local"
		a.LocalUserID = link.ID
	} else {
		if err := fetch.ValidateEndpoint(r.Context(), req.Host, req.Port, s.cfg.SMTP.Hostname); err != nil {
			writeErr(w, http.StatusBadRequest, "外部邮箱服务器地址不安全或不可用")
			return
		}
		if err := fetch.VerifyAccount(r.Context(), &fetch.Account{
			Provider:             req.Provider,
			Host:                 req.Host,
			Port:                 req.Port,
			UseTLS:               req.UseTLS,
			Username:             req.Username,
			Password:             req.Password,
			InsecureSkipVerify:   s.cfg.External.InsecureSkipVerify,
			AllowPrivateEndpoint: fetch.IsConfiguredHost(req.Host, s.cfg.SMTP.Hostname),
		}); err != nil {
			s.logger.Warn("外部邮箱账户验证失败", "provider", req.Provider, "host", req.Host, "error", err)
			writeErr(w, http.StatusBadGateway, "账户验证失败，请检查邮箱地址、授权密码和服务设置")
			return
		}
	}
	if req.Folder == "" {
		a.Folder = "inbox"
	}
	enc, err := store.EncryptPassword(s.cfg.Auth.JWTSecret, req.Password)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "加密密码失败")
		return
	}
	a.PasswordEnc = enc
	enabled := true
	if req.Enabled != nil {
		enabled = *req.Enabled
	}
	a.Enabled = enabled
	created, err := s.store.CreateExternalAccount(r.Context(), uid, a)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "保存外部账号失败")
		return
	}
	writeJSON(w, http.StatusOK, toExternalView(*created))
}

// handleUpdateExternalAccount 更新外部账号(密码留空保持原密码)。
func (s *Server) handleUpdateExternalAccount(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "无效的账号 ID")
		return
	}
	var req externalAccountUpdateRequest
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "请求体格式错误")
		return
	}
	uid := currentUserID(r)
	existing, err := s.store.GetExternalAccount(r.Context(), uid, id)
	if err != nil {
		writeErr(w, http.StatusNotFound, "账号不存在")
		return
	}
	enc := ""
	if req.Password != nil && *req.Password != "" {
		enc, err = store.EncryptPassword(s.cfg.Auth.JWTSecret, *req.Password)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, "加密密码失败")
			return
		}
	}
	enabled := existing.Enabled
	if req.Enabled != nil {
		enabled = *req.Enabled
	}
	folder := existing.Folder
	if req.Folder != nil {
		folder = strings.TrimSpace(*req.Folder)
	}
	host := existing.Host
	if req.Host != nil {
		host = strings.TrimSpace(*req.Host)
	}
	username := existing.Username
	if req.Username != nil {
		username = strings.TrimSpace(*req.Username)
	}
	port := existing.Port
	if req.Port != nil {
		port = *req.Port
	}
	provider := existing.Provider
	if req.Provider != nil {
		provider = strings.ToLower(strings.TrimSpace(*req.Provider))
	}
	useTLS := existing.UseTLS
	if req.UseTLS != nil {
		useTLS = *req.UseTLS
	}
	if provider != "pop3" && provider != "imap" && provider != "local" {
		writeErr(w, http.StatusBadRequest, "协议仅支持 pop3/imap/local")
		return
	}
	// 同域本地关联账号:网络配置固定为本地直读,仅允许改用户名/密码/开关/落库文件夹。
	localUserID := existing.LocalUserID
	if existing.LocalUserID > 0 {
		provider, host, port, useTLS = "local", existing.Host, existing.Port, existing.UseTLS
		if username != existing.Username {
			if !s.isManagedDomain(r.Context(), username) {
				writeErr(w, http.StatusBadRequest, "本地关联邮箱必须属于本服务器域名")
				return
			}
			pass := ""
			if req.Password != nil {
				pass = *req.Password
			}
			if pass == "" {
				writeErr(w, http.StatusBadRequest, "修改本地关联邮箱需提供该邮箱的密码")
				return
			}
			link, lErr := s.verifyLocalLink(r.Context(), uid, username, pass)
			if lErr != nil {
				writeErr(w, http.StatusBadRequest, lErr.Error())
				return
			}
			localUserID = link.ID
			enc, err = store.EncryptPassword(s.cfg.Auth.JWTSecret, pass)
			if err != nil {
				writeErr(w, http.StatusInternalServerError, "加密密码失败")
				return
			}
		} else if enc != "" {
			// 仅改密码:验证新密码仍匹配目标用户
			if _, lErr := s.verifyLocalLink(r.Context(), uid, username, *req.Password); lErr != nil {
				writeErr(w, http.StatusBadRequest, lErr.Error())
				return
			}
		}
	}
	if host == "" || username == "" || port < 1 || port > 65535 || folder == "" || !s.canMoveTo(r, folder) {
		writeErr(w, http.StatusBadRequest, "外部账户参数无效")
		return
	}
	if existing.LocalUserID == 0 {
		if err := fetch.ValidateEndpoint(r.Context(), host, port, s.cfg.SMTP.Hostname); err != nil {
			writeErr(w, http.StatusBadRequest, "外部邮箱服务器地址不安全或不可用")
			return
		}
	}
	if err := s.store.UpdateExternalAccount(r.Context(), uid, uid, id, &store.ExternalAccount{
		Provider: provider, Host: host, Port: port, UseTLS: useTLS,
		Username: username, PasswordEnc: enc, Enabled: enabled, Folder: folder, LocalUserID: localUserID,
	}); err != nil {
		writeErr(w, http.StatusInternalServerError, "更新外部账号失败")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"updated": true})
}

// handleDeleteExternalAccount 删除外部账号。
func (s *Server) handleDeleteExternalAccount(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "无效的账号 ID")
		return
	}
	if err := s.store.DeleteExternalAccount(r.Context(), currentUserID(r), currentUserID(r), id); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeErr(w, http.StatusNotFound, "账号不存在")
			return
		}
		writeErr(w, http.StatusInternalServerError, "删除外部账号失败")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"deleted": true})
}

// handleExternalStats 返回每外部账号的未读/总数(多账户侧栏角标)。
func (s *Server) handleExternalStats(w http.ResponseWriter, r *http.Request) {
	stats, err := s.store.ExternalMailStats(r.Context(), currentUserID(r))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "查询外部账号统计失败")
		return
	}
	writeJSON(w, http.StatusOK, stats)
}

// handleFetchExternalAccount 手动拉取一次外部账号的新邮件。
func (s *Server) handleFetchExternalAccount(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "无效的账号 ID")
		return
	}
	uid := currentUserID(r)
	a, err := s.store.GetExternalAccount(r.Context(), uid, id)
	if err != nil {
		writeErr(w, http.StatusNotFound, "账号不存在")
		return
	}
	pass, err := store.DecryptPassword(s.cfg.Auth.JWTSecret, a.PasswordEnc)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "解密密码失败")
		return
	}
	acc := &fetch.Account{
		ID: a.ID, UserID: a.UserID, Provider: a.Provider, Host: a.Host, Port: a.Port,
		UseTLS: a.UseTLS, Username: a.Username, Password: pass, Folder: a.Folder,
		LocalUserID:          a.LocalUserID,
		InsecureSkipVerify:   s.cfg.External.InsecureSkipVerify,
		MaxMessageBytes:      s.cfg.External.MaxMessageBytes,
		AllowPrivateEndpoint: fetch.IsConfiguredHost(a.Host, s.cfg.SMTP.Hostname),
		Scanner:              s.externalAntivirusScanner(),
		AntivirusFailClosed:  s.cfg.Antivirus.FailClosed,
	}
	added, err := fetch.FetchOne(r.Context(), s.store, s.storage, acc, s.logger)
	errMsg := ""
	if err != nil {
		errMsg = err.Error()
	}
	_ = s.store.MarkExternalFetched(r.Context(), uid, a.ID, errMsg)
	if err != nil {
		writeErr(w, http.StatusBadGateway, "拉取失败: "+err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"fetched": added})
}

// handleFetchAllExternalAccounts 一键拉取当前用户全部启用的外部账号。
func (s *Server) handleFetchAllExternalAccounts(w http.ResponseWriter, r *http.Request) {
	uid := currentUserID(r)
	accounts, err := s.store.ListExternalAccounts(r.Context(), uid)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "查询外部账号失败")
		return
	}
	var total int
	var failed []string
	for _, a := range accounts {
		if !a.Enabled {
			continue
		}
		pass, derr := store.DecryptPassword(s.cfg.Auth.JWTSecret, a.PasswordEnc)
		if derr != nil {
			failed = append(failed, fmt.Sprintf("%s: 解密密码失败", a.Username))
			_ = s.store.MarkExternalFetched(r.Context(), uid, a.ID, "解密密码失败")
			continue
		}
		acc := &fetch.Account{
			ID: a.ID, UserID: a.UserID, Provider: a.Provider, Host: a.Host, Port: a.Port,
			UseTLS: a.UseTLS, Username: a.Username, Password: pass, Folder: a.Folder,
			LocalUserID:          a.LocalUserID,
			InsecureSkipVerify:   s.cfg.External.InsecureSkipVerify,
			MaxMessageBytes:      s.cfg.External.MaxMessageBytes,
			AllowPrivateEndpoint: fetch.IsConfiguredHost(a.Host, s.cfg.SMTP.Hostname),
			Scanner:              s.externalAntivirusScanner(),
			AntivirusFailClosed:  s.cfg.Antivirus.FailClosed,
		}
		added, ferr := fetch.FetchOne(r.Context(), s.store, s.storage, acc, s.logger)
		errMsg := ""
		if ferr != nil {
			errMsg = ferr.Error()
			failed = append(failed, fmt.Sprintf("%s: %s", a.Username, errMsg))
		}
		_ = s.store.MarkExternalFetched(r.Context(), uid, a.ID, errMsg)
		total += added
	}
	writeJSON(w, http.StatusOK, map[string]any{"fetched": total, "failed": failed})
}
