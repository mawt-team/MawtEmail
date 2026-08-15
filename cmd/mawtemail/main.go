// mawtemail 是 MawtEmail 现代化邮箱服务的主入口。
package main

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"time"

	"golang.org/x/crypto/acme"
	"golang.org/x/crypto/acme/autocert"

	"github.com/mawt-dev/MawtEmail/internal/antispam"
	"github.com/mawt-dev/MawtEmail/internal/antivirus"
	"github.com/mawt-dev/MawtEmail/internal/api"
	"github.com/mawt-dev/MawtEmail/internal/auth"
	"github.com/mawt-dev/MawtEmail/internal/config"
	"github.com/mawt-dev/MawtEmail/internal/dkim"
	"github.com/mawt-dev/MawtEmail/internal/dmarc"
	"github.com/mawt-dev/MawtEmail/internal/domain"
	"github.com/mawt-dev/MawtEmail/internal/events"
	"github.com/mawt-dev/MawtEmail/internal/fetch"
	"github.com/mawt-dev/MawtEmail/internal/geoip"
	"github.com/mawt-dev/MawtEmail/internal/imap"
	"github.com/mawt-dev/MawtEmail/internal/metrics"
	"github.com/mawt-dev/MawtEmail/internal/pop3"
	"github.com/mawt-dev/MawtEmail/internal/queue"
	"github.com/mawt-dev/MawtEmail/internal/smtp"
	"github.com/mawt-dev/MawtEmail/internal/spf"
	"github.com/mawt-dev/MawtEmail/internal/storage"
	"github.com/mawt-dev/MawtEmail/internal/store"
)

// outboxRetryPolicyFromSettings 构建外发队列重试策略回调:每次扫描前读取管理端配置,
// 使「系统设置-邮件发送重试」的修改无需重启即生效。无记录时使用默认值。
func outboxRetryPolicyFromSettings(st *store.Store) func() queue.RetryPolicy {
	return func() queue.RetryPolicy {
		var c domain.OutboxRetrySettings
		raw, ok, err := st.GetSetting(context.Background(), domain.SettingKeyOutboxRetry)
		if err == nil && ok {
			_ = json.Unmarshal(raw, &c)
		}
		// 未配置或数值非法时回落默认(30 分钟起指数退避,最多 6 次)
		if c.MaxAttempts < 1 || c.MaxAttempts > 100 {
			c.MaxAttempts = 6
		}
		if c.BaseIntervalMinutes < 1 || c.BaseIntervalMinutes > 1440 {
			c.BaseIntervalMinutes = 30
		}
		return queue.RetryPolicy{
			Enabled:      c.Enabled || (err != nil || !ok), // 从未配置过时默认开启重试
			MaxAttempts:  c.MaxAttempts,
			BaseInterval: time.Duration(c.BaseIntervalMinutes) * time.Minute,
		}
	}
}

// headerFromDomain 从邮件原文解析 RFC5322 From 头的域名(取第一个地址)。
// 支持 "Name <a@b>" 与裸地址两种形式;解析失败返回空串。
func headerFromDomain(data []byte) string {
	for _, line := range strings.Split(string(data), "\r\n") {
		if len(line) == 0 || line[0] == ' ' || line[0] == '\t' {
			continue // 折叠行跳过
		}
		if !strings.HasPrefix(strings.ToLower(line), "from:") {
			if strings.Contains(line, ":") {
				continue
			}
			break // 进入正文
		}
		addr := strings.TrimSpace(strings.TrimPrefix(line, "From:"))
		if i := strings.Index(addr, "<"); i >= 0 {
			if j := strings.Index(addr, ">"); j > i {
				addr = addr[i+1 : j]
			}
		}
		addr = strings.TrimSpace(addr)
		at := strings.LastIndex(addr, "@")
		if at <= 0 || at >= len(addr)-1 {
			return ""
		}
		return strings.ToLower(addr[at+1:])
	}
	return ""
}

func main() {
	cfgPath := flag.String("config", "config.yaml", "配置文件路径(YAML)")
	flag.Parse()

	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{
		Level: slog.LevelInfo,
	}))
	slog.SetDefault(logger)

	cfg, err := config.Load(*cfgPath)
	if err != nil {
		slog.Error("加载配置失败", "error", err)
		os.Exit(1)
	}

	// 安全红线:JWT 密钥缺失或过短时拒绝启动,防止空密钥导致任意令牌伪造
	// (同时该密钥派生外部账号密码的加密密钥,过弱即全部凭据可被解密)。
	if len(cfg.Auth.JWTSecret) < 32 {
		slog.Error("JWT_SECRET 未配置或长度不足 32 字节,拒绝启动;请设置强随机密钥")
		os.Exit(1)
	}
	// 刷新令牌独立密钥(与访问密钥分离);留空回退使用 JWT_SECRET,已配置则同样要求强随机。
	if cfg.Auth.RefreshSecret != "" && len(cfg.Auth.RefreshSecret) < 32 {
		slog.Error("REFRESH_SECRET 长度不足 32 字节,拒绝启动;请设置强随机密钥或留空回退 JWT_SECRET")
		os.Exit(1)
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	st, err := store.Open(ctx, cfg.Database.DSN)
	if err != nil {
		slog.Error("连接数据库失败", "error", err)
		os.Exit(1)
	}
	defer st.Close()

	if err := st.Migrate(ctx, cfg.MigrationsDir); err != nil {
		slog.Error("执行数据库迁移失败", "error", err)
		os.Exit(1)
	}
	slog.Info("数据库迁移完成")

	// RBAC 内置角色同步(幂等):补建缺失角色、对齐 super_admin 全量权限
	if err := st.SyncBuiltinRoles(ctx); err != nil {
		slog.Error("同步 RBAC 内置角色失败", "error", err)
		os.Exit(1)
	}
	slog.Info("RBAC 内置角色已就绪")

	// 启动时清理超限会话(历史遗留的活跃会话数超过 max_devices 的用户立即修正)
	if revoked, err := st.CleanupExcessSessions(ctx, cfg.Limits.MaxDevices); err != nil {
		slog.Warn("清理超限会话失败", "error", err)
	} else if revoked > 0 {
		slog.Info("已清理超限会话", "revoked", revoked)
	}

	// 启动时自动确保主域存在(MAWT_DOMAIN / server.primary_domain 非空时),
	// 容器首次部署无需手工 mawtctl domain-add
	if cfg.Server.PrimaryDomain != "" {
		if _, err := st.EnsureDomain(ctx, cfg.Server.PrimaryDomain, true); err != nil {
			slog.Error("确保主域存在失败", "domain", cfg.Server.PrimaryDomain, "error", err)
			os.Exit(1)
		}
		slog.Info("主域已就绪", "domain", cfg.Server.PrimaryDomain)
	}

	// 首次部署引导:主域下无任何用户时,自动创建默认管理员 admin@主域
	// 并生成随机密码打印到日志,部署后立即可登录(已有用户则跳过)
	if err := bootstrapDefaultAdmin(ctx, st, cfg); err != nil {
		slog.Warn("创建默认管理员失败(可稍后用 mawtctl user-add 手动创建)", "error", err)
	}

	// 邮件存储
	mailStorage, err := storage.New(cfg.Storage.MaildirPath)
	if err != nil {
		slog.Error("初始化邮件存储失败", "error", err)
		os.Exit(1)
	}

	// 实时事件总线(新邮件通知)
	bus := events.New()

	// 外发队列与投递路由
	outbox := queue.New(st.Pool(), cfg.SMTP.Hostname, logger)
	// 失败重试策略:读管理端配置(默认 30 分钟指数退避、最多 6 次;保存后实时生效)
	outbox.SetRetryPolicy(outboxRetryPolicyFromSettings(st))
	router := smtp.NewRouter(st, mailStorage, outbox, cfg.SMTP.Hostname, logger, bus)

	// TLS 证书(STARTTLS / SMTPS 使用)
	var tlsCert *tls.Certificate
	if cfg.SMTP.TLSCertFile != "" && cfg.SMTP.TLSKeyFile != "" {
		cert, err := tls.LoadX509KeyPair(cfg.SMTP.TLSCertFile, cfg.SMTP.TLSKeyFile)
		if err != nil {
			slog.Error("加载 TLS 证书失败", "error", err)
			os.Exit(1)
		}
		tlsCert = &cert
		slog.Info("TLS 证书已加载", "cert", cfg.SMTP.TLSCertFile)
	}

	// 服务端 TLS 配置:ACME 启用时优先用 GetCertificate 动态获取/续期,
	// 已配置的固定证书(自签)仍优先返回,便于本地测试与证书过渡
	var tlsConfig *tls.Config
	if cfg.Server.ACME.Enabled && len(cfg.Server.ACME.Domains) > 0 {
		cacheDir := cfg.Server.ACME.CacheDir
		if cacheDir == "" {
			cacheDir = filepath.Join(filepath.Dir(cfg.Storage.MaildirPath), "certs")
		}
		mgr := &autocert.Manager{
			Prompt:     autocert.AcceptTOS,
			Cache:      autocert.DirCache(cacheDir),
			HostPolicy: autocert.HostWhitelist(cfg.Server.ACME.Domains...),
			Email:      cfg.Server.ACME.Email,
		}
		if cfg.Server.ACME.Dir != "" {
			mgr.Client = &acme.Client{DirectoryURL: cfg.Server.ACME.Dir}
		}
		tlsConfig = &tls.Config{
			MinVersion: tls.VersionTLS12,
			GetCertificate: func(hello *tls.ClientHelloInfo) (*tls.Certificate, error) {
				if tlsCert != nil {
					if tlsCert.Leaf == nil {
						if leaf, err := x509.ParseCertificate(tlsCert.Certificate[0]); err == nil {
							tlsCert.Leaf = leaf
						}
					}
					if tlsCert.Leaf != nil && tlsCert.Leaf.VerifyHostname(hello.ServerName) == nil {
						return tlsCert, nil
					}
				}
				return mgr.GetCertificate(hello)
			},
		}
		slog.Info("ACME 自动证书已启用", "domains", cfg.Server.ACME.Domains, "cache", cacheDir)
		// HTTP-01 验证监听(需公网可达 80 端口)
		if cfg.Server.ACME.HTTPAddr != "" {
			acmeSrv := &http.Server{
				Addr:              cfg.Server.ACME.HTTPAddr,
				Handler:           mgr.HTTPHandler(nil),
				ReadHeaderTimeout: 10 * time.Second,
			}
			go func() {
				if err := acmeSrv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
					slog.Error("ACME HTTP 验证服务退出", "error", err)
				}
			}()
			slog.Info("ACME HTTP-01 验证服务启动", "addr", cfg.Server.ACME.HTTPAddr)
		}
	} else if tlsCert != nil {
		tlsConfig = &tls.Config{
			Certificates: []tls.Certificate{*tlsCert},
			MinVersion:   tls.VersionTLS12,
		}
	}

	// Prometheus 指标注册表(metrics.enabled 时在 /metrics 暴露)
	var reg *metrics.Registry
	if cfg.Metrics.Enabled {
		reg = metrics.New()
		outbox.SetMetrics(reg)
	}

	// DKIM 签名(发往外部域的邮件);私钥缺失/损坏时降级为不签名,
	// 避免因密钥未配置导致整个服务无法启动(如 Docker/1Panel 首次部署)
	if cfg.DKIM.Enabled && cfg.DKIM.PrivateKeyFile != "" {
		keyData, err := os.ReadFile(cfg.DKIM.PrivateKeyFile)
		if err != nil {
			slog.Warn("读取 DKIM 私钥失败,本次不签名", "error", err, "file", cfg.DKIM.PrivateKeyFile)
		} else if key, err := dkim.ParsePrivateKey(keyData); err != nil {
			slog.Warn("解析 DKIM 私钥失败,本次不签名", "error", err)
		} else {
			signer := dkim.New(cfg.SMTP.Hostname, cfg.DKIM.Selector, key)
			outbox.SetSigner(signer.Sign)
			slog.Info("DKIM 签名已启用",
				"domain", cfg.SMTP.Hostname, "selector", cfg.DKIM.Selector)
		}
	}

	// 退信:重试超限后投递到本地发件人收件箱
	outbox.SetBounce(router.BounceLocal)

	// 本地域投递:定时/延迟发送(含发送撤销窗口)的本地收件人直接本地投递,不走外部 MX
	outbox.SetLocalDeliver(router.DeliverLocalOnly)

	// 反垃圾:灰名单(内存)与 DNSBL 查询,默认关闭
	var greylist *antispam.Greylist
	if cfg.Antispam.Greylist {
		greylist = antispam.NewGreylist(time.Duration(cfg.Antispam.GreylistTTL) * time.Second)
	}

	// 病毒扫描:clamd 客户端(需自行部署 ClamAV),本地投递前扫描;不可达时放行
	var externalAntivirusScanner func(context.Context, []byte) (string, error)
	if cfg.Antivirus.Enabled && cfg.Antivirus.ClamdAddr != "" {
		clamd := antivirus.New(cfg.Antivirus.ClamdAddr, 60*time.Second)
		externalAntivirusScanner = clamd.Scan
		if err := clamd.Ping(); err != nil {
			slog.Warn("clamd 暂不可达,病毒扫描延后生效", "addr", cfg.Antivirus.ClamdAddr, "error", err)
		} else {
			slog.Info("ClamAV 病毒扫描已启用", "addr", cfg.Antivirus.ClamdAddr)
		}
		router.SetAntivirus(clamd.Scan, cfg.Antivirus.FailClosed)
	}

	// DNSBL:反垃圾总开关开启且配置了黑名单列表时,未认证 MX 收信的邮件投递前查黑名单,命中转 Spam 文件夹
	if cfg.Antispam.Enabled && len(cfg.Antispam.DNSBL) > 0 {
		router.SetDNSBL(cfg.Antispam.DNSBL)
		slog.Info("DNSBL 反垃圾已启用", "rbls", cfg.Antispam.DNSBL)
	}

	authenticate := func(ctx context.Context, username, password string) (bool, error) {
		u, _, err := st.GetUserByEmail(ctx, username)
		if err != nil || !u.IsActive {
			return false, nil
		}
		ok, err := auth.VerifyPassword(u.PasswordHash, password)
		if err != nil {
			logger.Warn("密码哈希异常", "user", username, "error", err)
			return false, nil
		}
		return ok, nil
	}

	// 认证会话发件人一致性:MAIL FROM 为本域地址时必须是登录用户本人或其别名
	// (防止登录用户伪造其他本域地址发信);外域地址放行以兼容代发场景。
	checkEnvelopeSender := func(ctx context.Context, username, from string) bool {
		u, dom, err := st.GetUserByEmail(ctx, username)
		if err != nil {
			return false
		}
		userEmail := u.LocalPart + "@" + dom
		if strings.EqualFold(from, userEmail) {
			return true
		}
		// 别名:from 作为别名源地址,其转发目标必须指向该用户
		if a, aerr := st.GetAliasByAddress(ctx, from); aerr == nil {
			return strings.EqualFold(a.TargetAddress, userEmail)
		}
		return false
	}

	// SMTP 服务:MX 收信(25,无需认证)与客户端提交(587,必须认证)
	protocolAuthLimiter := auth.NewLoginLimiter()
	inboundSrv := &smtp.Server{
		Addr:        cfg.SMTP.InboundAddr,
		Hostname:    cfg.SMTP.Hostname,
		Logger:      logger,
		Auth:        authenticate,
		Deliver:     router.Deliver,
		RequireAuth: false,
		AuthLimiter: protocolAuthLimiter,
	}
	// 入站(MX)对未认证连接做 SPF 校验,结果写入 Received-SPF 头
	inboundSrv.CheckSPF = func(ctx context.Context, clientIP net.IP, fromDomain string) (string, error) {
		res := spf.Check(ctx, clientIP, fromDomain, net.DefaultResolver)
		if res.State == spf.StateNone {
			return "", nil // 无记录不附加头
		}
		value := string(res.State)
		if res.Explanation != "" {
			value += " (" + res.Explanation + ")"
		}
		value += "; client-ip=" + clientIP.String() + "; envelope-from=" + fromDomain
		return value, nil
	}
	// 入站(MX)对未认证连接作 DMARC 校验,结果写入 Authentication-Results 头;
	// 同时异步记录认证结果,供出站 rua 聚合报告使用(V4 路线图)
	inboundSrv.CheckDMARC = func(ctx context.Context, clientIP net.IP, envelopeFrom string, data []byte) (string, error) {
		fromDomain := headerFromDomain(data)
		if fromDomain == "" {
			return "", nil
		}
		// 入站 DKIM 验证:解析签名头 → DNS 公钥 → 验签(与 SPF 一起供 DMARC 对齐)
		dkimRes, _ := dkim.VerifyWithDNS(ctx, dkim.NewDefaultResolver(), data)
		value := dmarc.Check(ctx, net.DefaultResolver, clientIP, envelopeFrom, fromDomain, dkimRes.Pass, dkimRes.Domain)
		// 有 DMARC 记录时才记录事件;异步执行不阻塞收信
		if value != "" && clientIP != nil {
			ip, env := clientIP.String(), envelopeFrom
			go func() {
				rctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
				defer cancel()
				rec, dmarcDomain, err := dmarc.Lookup(rctx, net.DefaultResolver, fromDomain)
				if err != nil || rec == nil {
					return
				}
				spfRes := spf.Check(rctx, clientIP, env, net.DefaultResolver)
				res := dmarc.Evaluate(rec, dmarcDomain, spfRes.State == spf.StatePass, env, fromDomain, dkimRes.Pass, dkimRes.Domain)
				if err := st.RecordDMARCEvent(rctx, fromDomain, env, ip,
					spfRes.State == spf.StatePass, dkimRes.Pass, dmarc.PolicyAction(res)); err != nil {
					logger.Warn("记录 DMARC 认证结果失败", "domain", fromDomain, "error", err)
				}
			}()
		}
		return value, nil
	}
	// 入站(MX)DMARC 策略处置:SPF/DKIM 均未通过时,reject → 550 拒收,quarantine → Spam 文件夹
	// 受 antispam.enabled 总开关控制(默认关闭,避免误杀)
	inboundSrv.CheckDMARCPolicy = func(ctx context.Context, clientIP net.IP, envelopeFrom string, data []byte) (string, error) {
		if !cfg.Antispam.Enabled {
			return "none", nil
		}
		fromDomain := headerFromDomain(data)
		if fromDomain == "" {
			return "none", nil
		}
		dkimRes, _ := dkim.VerifyWithDNS(ctx, dkim.NewDefaultResolver(), data)
		rec, dmarcDomain, err := dmarc.Lookup(ctx, net.DefaultResolver, fromDomain)
		if err != nil || rec == nil {
			return "none", nil
		}
		spfRes := spf.Check(ctx, clientIP, envelopeFrom, net.DefaultResolver)
		res := dmarc.Evaluate(rec, dmarcDomain, spfRes.State == spf.StatePass, envelopeFrom, fromDomain,
			dkimRes.Pass, dkimRes.Domain)
		return dmarc.PolicyAction(res), nil
	}
	// 入站(MX)灰名单:未认证会话首次 RCPT 450 临时拒绝,发件方重试后放行
	if greylist != nil {
		inboundSrv.CheckGreylist = func(ctx context.Context, clientIP net.IP, from, rcpt string) bool {
			if clientIP == nil {
				return true
			}
			if clientIP.IsLoopback() {
				return true // 本机/测试环境不拦截
			}
			return greylist.Allow(clientIP, from, rcpt)
		}
	}
	submitSrv := &smtp.Server{
		Addr:        cfg.SMTP.SubmitAddr,
		Hostname:    cfg.SMTP.Hostname,
		Logger:      logger,
		Auth:        authenticate,
		Deliver:     router.Deliver,
		TLSCert:     tlsCert,
		TLSConfig:   tlsConfig,
		RequireAuth: true,
		AuthLimiter: protocolAuthLimiter,
	}
	submitSrv.CheckEnvelopeSender = checkEnvelopeSender
	inboundSrv.TLSCert = tlsCert
	inboundSrv.TLSConfig = tlsConfig
	inboundSrv.Metrics = reg

	// Web/API 服务(M3 起承载 REST API 与 Webmail)
	apiSrv := api.New(cfg, st, mailStorage, router, logger, bus)
	apiSrv.SetMetrics(reg)
	// 重试设置保存后实时推送给外发队列(无需重启)
	apiSrv.SetOutboxRetryApplier(func(c domain.OutboxRetrySettings) {
		outbox.SetRetryPolicy(func() queue.RetryPolicy {
			return queue.RetryPolicy{
				Enabled:      c.Enabled,
				MaxAttempts:  c.MaxAttempts,
				BaseInterval: time.Duration(c.BaseIntervalMinutes) * time.Minute,
			}
		})
	})
	// 后台状态清理(登录限流器/像素限流器过期条目),随主 ctx 退出
	apiSrv.StartJanitor(ctx)

	// GeoIP 地理位置数据库(文件不存在时创建空 Reader,管理端可后续上传)
	geoR, geoErr := geoip.Open(cfg.Storage.GeoIPDB)
	if geoErr != nil {
		slog.Warn("加载 GeoIP 数据库失败", "path", cfg.Storage.GeoIPDB, "error", geoErr)
	}
	if geoR != nil {
		apiSrv.SetGeoIP(geoR)
		if loaded, buildDate, dbType := geoR.Status(); loaded {
			slog.Info("GeoIP 数据库已加载", "type", dbType, "build", buildDate)
		} else {
			slog.Info("GeoIP 数据库文件不存在,地理位置查询不启用(可通过管理端上传)")
		}
	}
	// GeoIP 定时自动更新(管理端开启后按间隔从镜像下载,每小时检查一次)
	apiSrv.StartGeoIPUpdater(ctx)
	httpSrv := &http.Server{
		Addr:              cfg.HTTP.Addr,
		Handler:           apiSrv,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       2 * time.Minute,
		IdleTimeout:       2 * time.Minute,
		MaxHeaderBytes:    1 << 20,
	}

	// 健康检查服务
	healthSrv := &http.Server{
		Addr:              cfg.HTTP.HealthAddr,
		Handler:           http.HandlerFunc(healthHandler),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      10 * time.Second,
		IdleTimeout:       10 * time.Second,
		MaxHeaderBytes:    64 << 10,
	}

	// 管理端控制台服务(独立域名部署;http.admin_addr 留空不启用)
	var adminSrv *http.Server
	if cfg.HTTP.AdminAddr != "" {
		adminSrv = &http.Server{
			Addr:              cfg.HTTP.AdminAddr,
			Handler:           apiSrv.AdminHandler(),
			ReadHeaderTimeout: 10 * time.Second,
			ReadTimeout:       1 * time.Minute,
			WriteTimeout:      1 * time.Minute,
			IdleTimeout:       2 * time.Minute,
			MaxHeaderBytes:    1 << 20,
		}
	}

	// 外发队列 Worker
	go outbox.Worker(ctx)

	// 自动归档任务:每小时按用户策略把收件箱旧邮件移入归档文件夹
	go autoArchiveLoop(ctx, st, mailStorage, logger)
	// 垃圾清理唯一入口:垃圾箱按用户策略(trash_auto_purge_days / trash_retention_days,
	// 关闭则不清理),垃圾邮件按全局 limits.spam_retention_days(0=禁用)。
	// 固定 30 天清理已移除,不再覆盖用户的垃圾箱保留策略。
	go autoTrashPurgeLoop(ctx, st, mailStorage, cfg.Limits.SpamRetentionDays, logger)

	// 外部邮箱代收:每 15 分钟拉取启用账号的新邮件
	// 注入自动化钩子:外部代收邮件与本地投递共用过滤规则/自动回复/自动转发
	fetch.AutomationHook = router.ApplyAutomation
	fetch.SpamHook = router.MatchSpamRules
	go externalFetchLoop(ctx, st, mailStorage, cfg.Auth.JWTSecret, cfg.SMTP.Hostname, cfg.External.InsecureSkipVerify, cfg.External.MaxMessageBytes, externalAntivirusScanner, cfg.Antivirus.FailClosed, logger)

	// 日历事件提醒:每 30 秒检查到点提醒并经事件总线推送(SSE)
	go calendarReminderLoop(ctx, st, bus, logger)

	// 云附件过期清理:每日删除过期文件与登记
	go cloudCleanupLoop(ctx, st, mailStorage, logger)

	// 邮件误删恢复区清理:每日物理删除超过保留期的邮件文件与索引
	go mailRecoveryCleanupLoop(ctx, st, mailStorage, cfg.Limits.MailRecoveryDays, logger)

	// DMARC 出站聚合报告:每日把入站认证结果汇总发往源域 rua 地址
	go dmarcReportLoop(ctx, st, outbox, cfg.SMTP.Hostname, logger)

	// SMTP 服务
	go func() {
		if err := inboundSrv.ListenAndServe(ctx); err != nil && ctx.Err() == nil {
			slog.Error("SMTP 收信服务退出", "error", err)
		}
	}()
	go func() {
		if err := submitSrv.ListenAndServe(ctx); err != nil && ctx.Err() == nil {
			slog.Error("SMTP 提交服务退出", "error", err)
		}
	}()
	if cfg.SMTP.SMTPSAddr != "" {
		smtpsSrv := &smtp.Server{
			Addr:        cfg.SMTP.SMTPSAddr,
			Hostname:    cfg.SMTP.Hostname,
			Logger:      logger,
			Auth:        authenticate,
			Deliver:     router.Deliver,
			TLSCert:     tlsCert,
			TLSConfig:   tlsConfig,
			ImplicitTLS: true,
			RequireAuth: true,
			AuthLimiter: protocolAuthLimiter,
		}
		smtpsSrv.CheckEnvelopeSender = checkEnvelopeSender
		go func() {
			if err := smtpsSrv.ListenAndServe(ctx); err != nil && ctx.Err() == nil {
				slog.Error("SMTPS 服务退出", "error", err)
			}
		}()
	}

	// POP3 客户端收信服务(V2 协议兼容,内部端口;配置证书后支持 STLS)
	if cfg.SMTP.Pop3Addr != "" {
		pop3Srv := &pop3.Server{Addr: cfg.SMTP.Pop3Addr, Store: st, Storage: mailStorage, Logger: logger, Metrics: reg, TLSCert: tlsCert, TLSConfig: tlsConfig, AuthLimiter: protocolAuthLimiter}
		go func() {
			if err := pop3Srv.ListenAndServe(ctx); err != nil && ctx.Err() == nil {
				slog.Error("POP3 服务退出", "error", err)
			}
		}()
	}

	// IMAP 客户端收发信服务(V2 协议兼容,内部端口;配置证书后支持 STARTTLS)
	if cfg.SMTP.ImapAddr != "" {
		imapSrv := &imap.Server{
			Addr:        cfg.SMTP.ImapAddr,
			Store:       st,
			Storage:     mailStorage,
			Bus:         bus,
			Logger:      logger,
			Auth:        authenticate,
			Metrics:     reg,
			TLSCert:     tlsCert,
			TLSConfig:   tlsConfig,
			AuthLimiter: protocolAuthLimiter,
		}
		go func() {
			if err := imapSrv.ListenAndServe(ctx); err != nil && ctx.Err() == nil {
				slog.Error("IMAP 服务退出", "error", err)
			}
		}()
	}

	// IMAPS 客户端收发信服务(标准端口 993 隐式 TLS,需证书)
	if cfg.SMTP.ImapsAddr != "" {
		imapsSrv := &imap.Server{
			Addr:        cfg.SMTP.ImapsAddr,
			Store:       st,
			Storage:     mailStorage,
			Bus:         bus,
			Logger:      logger,
			Auth:        authenticate,
			Metrics:     reg,
			TLSCert:     tlsCert,
			TLSConfig:   tlsConfig,
			ImplicitTLS: true,
			AuthLimiter: protocolAuthLimiter,
		}
		go func() {
			if err := imapsSrv.ListenAndServe(ctx); err != nil && ctx.Err() == nil {
				slog.Error("IMAPS 服务退出", "error", err)
			}
		}()
	}

	errCh := make(chan error, 3)
	go func() {
		slog.Info("HTTP 服务启动", "addr", cfg.HTTP.Addr)
		errCh <- httpSrv.ListenAndServe()
	}()
	go func() {
		slog.Info("健康检查服务启动", "addr", cfg.HTTP.HealthAddr)
		errCh <- healthSrv.ListenAndServe()
	}()
	if adminSrv != nil {
		go func() {
			slog.Info("管理端服务启动", "addr", cfg.HTTP.AdminAddr)
			errCh <- adminSrv.ListenAndServe()
		}()
	}

	select {
	case err := <-errCh:
		slog.Error("服务异常退出", "error", err)
		os.Exit(1)
	case <-ctx.Done():
		slog.Info("收到退出信号,正在关闭...")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = httpSrv.Shutdown(shutdownCtx)
		_ = healthSrv.Shutdown(shutdownCtx)
		if adminSrv != nil {
			_ = adminSrv.Shutdown(shutdownCtx)
		}
		slog.Info("服务已退出")
	}
}

func healthHandler(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(`{"status":"ok"}`))
}

// runSpamPurge 清理所有用户垃圾邮件文件夹中超过 spamDays 天的邮件(物理删除 + 释放配额)。
// 与垃圾箱不同,垃圾邮件没有用户级保留策略,由全局 limits.spam_retention_days 统一控制。
func runSpamPurge(ctx context.Context, st *store.Store, s *storage.Storage, spamDays int, logger *slog.Logger) {
	if spamDays <= 0 {
		return
	}
	cutoff := time.Now().AddDate(0, 0, -spamDays)
	for {
		msgs, err := st.ListFolderExpired(ctx, "spam", cutoff, 500)
		if err != nil {
			logger.Warn("查询待清理垃圾邮件失败", "error", err)
			return
		}
		if len(msgs) == 0 {
			return
		}
		for _, m := range msgs {
			if domainName, u, err := st.GetUserWithDomain(ctx, m.UserID); err == nil {
				_ = s.DeleteMessage(domainName, u.LocalPart, m.MaildirRel)
			} else {
				// 用户不存在时只软删索引,跳过 Maildir 清理
				logger.Warn("垃圾邮件用户不存在,仅软删索引", "id", m.ID, "error", err)
			}
			if err := st.DeleteMail(ctx, 0, m.UserID, m.ID); err != nil {
				logger.Warn("清理垃圾邮件索引失败", "id", m.ID, "error", err)
				continue
			}
			_ = st.AdjustUsedBytes(ctx, 0, m.UserID, -m.SizeBytes)
		}
		if len(msgs) < 500 {
			return
		}
	}
}

// mailRecoveryCleanupLoop 每日清理误删恢复区:超过 days 天的已删除邮件物理删除文件并清空 purged_at
// (退出可恢复列表);days <= 0 时不启用(彻底删除即物理删除,无恢复期)。
func mailRecoveryCleanupLoop(ctx context.Context, st *store.Store, s *storage.Storage, days int, logger *slog.Logger) {
	if days <= 0 {
		return
	}
	ticker := time.NewTicker(24 * time.Hour)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			cutoff := now.AddDate(0, 0, -days)
			for {
				msgs, err := st.ListExpiredRecovery(ctx, cutoff, 200)
				if err != nil {
					logger.Warn("查询过期误删恢复邮件失败", "error", err)
					break
				}
				if len(msgs) == 0 {
					break
				}
				for _, m := range msgs {
					if domainName, u, err := st.GetUserWithDomain(ctx, m.UserID); err == nil {
						_ = s.DeleteMessage(domainName, u.LocalPart, m.MaildirRel)
					}
					if err := st.ClearMailPurged(ctx, m.ID); err != nil {
						logger.Warn("清理误删恢复标记失败", "id", m.ID, "error", err)
					}
				}
				if len(msgs) < 200 {
					break
				}
			}
		}
	}
}

// cloudCleanupLoop 每日清理已过期的云附件(文件 + 登记记录)。
func cloudCleanupLoop(ctx context.Context, st *store.Store, s *storage.Storage, logger *slog.Logger) {
	ticker := time.NewTicker(24 * time.Hour)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			for {
				expired, err := st.ListExpiredCloudFiles(ctx, now, 200)
				if err != nil {
					logger.Warn("查询过期云附件失败", "error", err)
					break
				}
				if len(expired) == 0 {
					break
				}
				for _, cf := range expired {
					_ = s.DeleteCloudFile(cf.StorageRel)
					if _, err := st.DeleteCloudFile(ctx, 0, cf.UserID, cf.ID); err != nil {
						logger.Warn("删除过期云附件登记失败", "id", cf.ID, "error", err)
					}
				}
				if len(expired) < 200 {
					break
				}
			}
		}
	}
}

// calendarReminderLoop 每 30 秒检查一次日历事件与待办任务提醒:到点且未推送的
// 经事件总线推给对应用户(前端 SSE 弹出通知),随后标记防重复。
func calendarReminderLoop(ctx context.Context, st *store.Store, bus *events.Bus, logger *slog.Logger) {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			due, err := st.ListDueReminders(ctx, now)
			if err != nil {
				logger.Warn("查询待提醒日历事件失败", "error", err)
				continue
			}
			for _, e := range due {
				bus.Publish(events.Event{Type: events.TypeCalendarReminder, UserID: e.UserID, Title: e.Title})
				if err := st.MarkEventReminded(ctx, 0, e.ID); err != nil {
					logger.Warn("标记日历事件已提醒失败", "id", e.ID, "error", err)
				}
			}
			// 待办任务提醒与日历提醒共用同一轮询（同为 30s 粒度）
			tasks, err := st.ListDueTaskReminders(ctx, now, 100)
			if err != nil {
				logger.Warn("查询待提醒待办任务失败", "error", err)
				continue
			}
			for _, tk := range tasks {
				bus.Publish(events.Event{Type: events.TypeTaskReminder, UserID: tk.UserID, Title: tk.Title})
				if err := st.MarkTaskRemindSent(ctx, tk.ID); err != nil {
					logger.Warn("标记待办已提醒失败", "id", tk.ID, "error", err)
				}
			}
		}
	}
}

// autoArchiveLoop 每小时执行一次自动归档:按用户策略(archive_enabled/archive_days)
// 把收件箱中早于阈值天数的邮件移入归档文件夹(系统操作,操作人 0)。
func autoArchiveLoop(ctx context.Context, st *store.Store, ms *storage.Storage, logger *slog.Logger) {
	ticker := time.NewTicker(time.Hour)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			runAutoArchive(ctx, st, ms, logger)
		}
	}
}

// runAutoArchive 对全部启用策略的用户执行一次自动归档。
func runAutoArchive(ctx context.Context, st *store.Store, ms *storage.Storage, logger *slog.Logger) {
	users, err := st.ListArchiveUsers(ctx)
	if err != nil {
		logger.Warn("查询自动归档用户失败", "error", err)
		return
	}
	total := 0
	for _, u := range users {
		cutoff := time.Now().AddDate(0, 0, -u.ArchiveDays)
		msgs, err := st.ListOldInbox(ctx, u.UserID, cutoff)
		if err != nil {
			logger.Warn("查询待归档邮件失败", "user", u.LocalPart+"@"+u.DomainName, "error", err)
			continue
		}
		for _, m := range msgs {
			newRel, err := ms.MoveMessage(u.DomainName, u.LocalPart, m.MaildirRel, "Archive")
			if err != nil {
				logger.Warn("移动归档邮件文件失败", "id", m.ID, "error", err)
				continue
			}
			if _, err := st.MoveMail(ctx, 0, u.UserID, m.ID, "archive"); err != nil {
				logger.Warn("更新归档邮件索引失败", "id", m.ID, "error", err)
				continue
			}
			if err := st.UpdateMaildirRel(ctx, 0, u.UserID, m.ID, newRel); err != nil {
				logger.Warn("同步归档邮件路径失败", "id", m.ID, "error", err)
			}
			total++
		}
	}
	if total > 0 {
		logger.Info("自动归档完成", "archived", total)
	}
}

// autoTrashPurgeLoop 每日执行一次垃圾清理(唯一策略入口):
// 垃圾箱按用户策略(trash_auto_purge_days / trash_retention_days)物理删除并释放配额(系统操作,操作人 0);
// 垃圾邮件按全局 limits.spam_retention_days(0=禁用)。
func autoTrashPurgeLoop(ctx context.Context, st *store.Store, ms *storage.Storage, spamRetentionDays int, logger *slog.Logger) {
	ticker := time.NewTicker(24 * time.Hour)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			runTrashPurge(ctx, st, ms, logger)
			runSpamPurge(ctx, st, ms, spamRetentionDays, logger)
		}
	}
}

// runTrashPurge 对全部启用清理策略的用户执行一次垃圾箱清理。
func runTrashPurge(ctx context.Context, st *store.Store, ms *storage.Storage, logger *slog.Logger) {
	users, err := st.ListTrashPurgeUsers(ctx)
	if err != nil {
		logger.Warn("查询垃圾箱清理用户失败", "error", err)
		return
	}
	total := 0
	for _, u := range users {
		cutoff := time.Now().AddDate(0, 0, -u.ArchiveDays)
		msgs, err := st.ListTrashBefore(ctx, u.UserID, cutoff)
		if err != nil {
			logger.Warn("查询待清理邮件失败", "user", u.LocalPart+"@"+u.DomainName, "error", err)
			continue
		}
		for _, m := range msgs {
			if err := ms.DeleteMessage(u.DomainName, u.LocalPart, m.MaildirRel); err != nil {
				logger.Warn("删除垃圾箱邮件文件失败", "id", m.ID, "error", err)
				continue
			}
			if err := st.DeleteMail(ctx, 0, u.UserID, m.ID); err != nil {
				logger.Warn("软删垃圾箱邮件索引失败", "id", m.ID, "error", err)
				continue
			}
			_ = st.AdjustUsedBytes(ctx, 0, u.UserID, -m.SizeBytes)
			total++
		}
	}
	if total > 0 {
		logger.Info("垃圾箱自动清理完成", "purged", total)
	}
}

// externalFetchLoop 每 15 分钟轮询一次启用代收的外部邮箱账号(参考网易多账号聚合)。
func externalFetchLoop(ctx context.Context, st *store.Store, ms *storage.Storage, jwtSecret, smtpHostname string, insecureSkipVerify bool, maxMessageBytes int64, scanner func(context.Context, []byte) (string, error), antivirusFailClosed bool, logger *slog.Logger) {
	ticker := time.NewTicker(15 * time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			runExternalFetch(ctx, st, ms, jwtSecret, smtpHostname, insecureSkipVerify, maxMessageBytes, scanner, antivirusFailClosed, logger)
		}
	}
}

// runExternalFetch 拉取全部启用代收的外部账号。
func runExternalFetch(ctx context.Context, st *store.Store, ms *storage.Storage, jwtSecret, smtpHostname string, insecureSkipVerify bool, maxMessageBytes int64, scanner func(context.Context, []byte) (string, error), antivirusFailClosed bool, logger *slog.Logger) {
	accounts, err := st.ListExternalAccountsForFetch(ctx)
	if err != nil {
		logger.Warn("查询外部代收账号失败", "error", err)
		return
	}
	for _, a := range accounts {
		if ctx.Err() != nil {
			return
		}
		pass, perr := store.DecryptPassword(jwtSecret, a.PasswordEnc)
		if perr != nil {
			logger.Warn("解密外部账号密码失败", "account", a.ID, "error", perr)
			continue
		}
		acc := &fetch.Account{
			ID: a.ID, UserID: a.UserID, Provider: a.Provider, Host: a.Host, Port: a.Port,
			UseTLS: a.UseTLS, Username: a.Username, Password: pass, Folder: a.Folder,
			InsecureSkipVerify:   insecureSkipVerify,
			MaxMessageBytes:      maxMessageBytes,
			AllowPrivateEndpoint: fetch.IsConfiguredHost(a.Host, smtpHostname),
			Scanner:              scanner,
			AntivirusFailClosed:  antivirusFailClosed,
		}
		added, ferr := fetch.FetchOne(ctx, st, ms, acc, logger)
		errMsg := ""
		if ferr != nil {
			errMsg = ferr.Error()
			logger.Warn("外部账号拉取失败", "account", a.ID, "error", ferr)
		}
		_ = st.MarkExternalFetched(ctx, 0, a.ID, errMsg)
		if added > 0 {
			logger.Info("外部账号代收完成", "account", a.ID, "added", added)
		}
	}
}

// validReportAddr 校验 DMARC rua 报告地址为合法邮箱(无控制字符/空白)。
var reportAddrRe = regexp.MustCompile(`^[^@\s<>\"]+@[^@\s<>\"]+$`)

func validReportAddr(addr string) bool {
	return reportAddrRe.MatchString(addr) && !strings.ContainsAny(addr, "\r\n")
}

// dmarcReportLoop 每日生成并发送 DMARC 出站聚合报告(RFC 7489 rua)。
// 启动 30 秒后先执行一次(清理积压),此后每 24 小时一次。
func dmarcReportLoop(ctx context.Context, st *store.Store, q *queue.Queue, hostname string, logger *slog.Logger) {
	timer := time.NewTimer(30 * time.Second)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
			runDMARCReports(ctx, st, q, hostname, logger)
			timer.Reset(24 * time.Hour)
		}
	}
}

// runDMARCReports 把未报告的认证事件按源域聚合,生成报告邮件入外发队列。
// 无 rua 地址的域直接标记已报告(跳过);发送失败的事件保留待下次重试。
func runDMARCReports(ctx context.Context, st *store.Store, q *queue.Queue, hostname string, logger *slog.Logger) {
	events, err := st.ListPendingDMARCEvents(ctx)
	if err != nil {
		logger.Warn("查询 DMARC 待报告事件失败", "error", err)
		return
	}
	if len(events) == 0 {
		return
	}
	byDomain := map[string][]store.DMARCEvent{}
	for _, e := range events {
		byDomain[e.FromDomain] = append(byDomain[e.FromDomain], e)
	}
	now := time.Now()
	sent := 0
	for dom, evs := range byDomain {
		ids := make([]int64, 0, len(evs))
		for _, e := range evs {
			ids = append(ids, e.ID)
		}
		rec, _, err := dmarc.Lookup(ctx, net.DefaultResolver, dom)
		if err != nil || rec == nil || strings.TrimSpace(rec.Rua) == "" {
			// 无 rua 地址:无需报告,直接标记避免反复重查
			_ = st.MarkDMARCEventsReported(ctx, ids)
			continue
		}
		var minT, maxT time.Time = evs[0].CreatedAt, evs[0].CreatedAt
		authEvents := make([]dmarc.AuthEvent, 0, len(evs))
		for _, e := range evs {
			if e.CreatedAt.Before(minT) {
				minT = e.CreatedAt
			}
			if e.CreatedAt.After(maxT) {
				maxT = e.CreatedAt
			}
			authEvents = append(authEvents, dmarc.AuthEvent{
				SourceIP: e.SourceIP, EnvelopeFrom: e.EnvelopeFrom, HeaderFrom: e.FromDomain,
				SPFPass: e.SPFPass, DKIMPass: e.DKIMPass, Disposition: e.Disposition,
			})
		}
		reportID := fmt.Sprintf("%s-%d", hostname, now.Unix())
		xmlData := dmarc.BuildAggregateXML(hostname, "postmaster@"+hostname, reportID, dom, rec,
			authEvents, minT.Unix(), maxT.Unix())
		// rua 来自外部 DNS 记录(任意域名所有者可控),解析时必须校验:
		// 仅接受合法邮箱地址,拒绝 CR/LF 与畸形值(防邮件头注入与借用服务器发信)
		ruaAddrs := strings.Split(rec.Rua, ",")
		cleanAddrs := make([]string, 0, len(ruaAddrs))
		for _, addr := range ruaAddrs {
			addr = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(addr), "mailto:"))
			if addr == "" || strings.ContainsAny(addr, "\r\n") || !validReportAddr(addr) {
				continue
			}
			cleanAddrs = append(cleanAddrs, addr)
		}
		if len(cleanAddrs) == 0 {
			// 无合法 rua 地址:直接标记,避免反复重查
			_ = st.MarkDMARCEventsReported(ctx, ids)
			continue
		}
		mail := buildReportMail(hostname, dom, strings.Join(cleanAddrs, ","), minT, maxT, xmlData)
		ok := true
		for _, addr := range cleanAddrs {
			if _, err := q.Enqueue(ctx, "postmaster@"+hostname, addr, mail, nil); err != nil {
				logger.Warn("DMARC 聚合报告入队失败", "domain", dom, "rua", addr, "error", err)
				ok = false
				break
			}
		}
		if ok {
			if err := st.MarkDMARCEventsReported(ctx, ids); err != nil {
				logger.Warn("标记 DMARC 事件已报告失败", "domain", dom, "error", err)
				continue
			}
			sent++
		}
	}
	if sent > 0 {
		logger.Info("DMARC 出站聚合报告已生成", "domains", sent)
	}
}

// buildReportMail 构造带 gzip XML 附件的报告邮件(RFC 5322 + MIME multipart)。
// rua 已由调用方校验为合法地址列表。
func buildReportMail(hostname, domain, rua string, from, to time.Time, xmlData []byte) []byte {
	var gz bytes.Buffer
	zw := gzip.NewWriter(&gz)
	_, _ = zw.Write(xmlData)
	_ = zw.Close()
	b64 := base64.StdEncoding.EncodeToString(gz.Bytes())
	var wrapped strings.Builder
	for i := 0; i < len(b64); i += 76 {
		end := min(i+76, len(b64))
		wrapped.WriteString(b64[i:end] + "\r\n")
	}
	boundary := "dmarc-report-boundary"
	filename := fmt.Sprintf("%s!%s!%d!%d.xml.gz", hostname, domain, from.Unix(), to.Unix())
	var b strings.Builder
	b.WriteString("From: postmaster@" + hostname + "\r\n")
	b.WriteString("To: " + strings.TrimSpace(rua) + "\r\n")
	b.WriteString(fmt.Sprintf("Subject: Report Domain: %s Submission Interval: %s - %s\r\n",
		domain, from.UTC().Format("2006-01-02"), to.UTC().Format("2006-01-02")))
	b.WriteString("MIME-Version: 1.0\r\n")
	b.WriteString("Content-Type: multipart/mixed; boundary=\"" + boundary + "\"\r\n")
	b.WriteString("\r\n")
	b.WriteString("--" + boundary + "\r\n")
	b.WriteString("Content-Type: text/plain; charset=utf-8\r\n\r\n")
	b.WriteString("This is a DMARC aggregate report from " + hostname + ".\r\n\r\n")
	b.WriteString("--" + boundary + "\r\n")
	b.WriteString("Content-Type: application/gzip\r\n")
	b.WriteString("Content-Transfer-Encoding: base64\r\n")
	b.WriteString("Content-Disposition: attachment; filename=\"" + filename + "\"\r\n\r\n")
	b.WriteString(wrapped.String())
	b.WriteString("--" + boundary + "--\r\n")
	return []byte(b.String())
}

// min 返回较小值(报告邮件文件名用)。
func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// bootstrapDefaultAdmin only creates the first administrator when an explicit
// environment-provided bootstrap secret is available. Credentials are never logged.
// 主域为空或已有用户时跳过,绝不覆盖已有账号。
func bootstrapDefaultAdmin(ctx context.Context, st *store.Store, cfg *config.Config) error {
	if cfg.Server.PrimaryDomain == "" {
		return nil
	}
	d, err := st.GetDomainByName(ctx, cfg.Server.PrimaryDomain)
	if err != nil {
		return fmt.Errorf("查询主域: %w", err)
	}
	users, err := st.ListUsersByDomain(ctx, d.ID)
	if err != nil {
		return fmt.Errorf("查询主域用户: %w", err)
	}
	if len(users) > 0 {
		return nil // 已有用户,不自动创建
	}
	password := os.Getenv("MAWT_BOOTSTRAP_ADMIN_PASSWORD")
	if password == "" {
		slog.Warn("未创建首次部署管理员:请设置 MAWT_BOOTSTRAP_ADMIN_PASSWORD 后重新启动")
		return nil
	}
	if len(password) < 12 {
		return errors.New("MAWT_BOOTSTRAP_ADMIN_PASSWORD 至少需要 12 个字符")
	}
	hash, err := auth.HashPassword(password)
	if err != nil {
		return fmt.Errorf("计算密码哈希: %w", err)
	}
	if _, err := st.CreateUser(ctx, 0, &domain.User{
		DomainID:     d.ID,
		LocalPart:    "admin",
		PasswordHash: hash,
		DisplayName:  "Administrator",
		QuotaBytes:   cfg.Limits.DefaultUserQuotaBytes,
		IsAdmin:      true,
		IsActive:     true,
	}); err != nil {
		return fmt.Errorf("创建默认管理员: %w", err)
	}
	slog.Info("首次部署管理员已创建,请立即绑定信任邮箱并更换密码", "email", "admin@"+cfg.Server.PrimaryDomain)
	return nil
}
