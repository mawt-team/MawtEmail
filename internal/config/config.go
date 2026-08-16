// Package config 负责加载 mawtemail 的配置。
// 优先级:内置默认值 < YAML 配置文件 < 环境变量(MAWT_ 前缀)。
package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

// Config 是 mawtemail 的全部配置。
type Config struct {
	HTTP          HTTPConfig      `yaml:"http"`
	SMTP          SMTPConfig      `yaml:"smtp"`
	Database      DatabaseConfig  `yaml:"database"`
	Storage       StorageConfig   `yaml:"storage"`
	External      ExternalConfig  `yaml:"external"`
	Auth          AuthConfig      `yaml:"auth"`
	Server        ServerConfig    `yaml:"server"`
	DKIM          DKIMConfig      `yaml:"dkim"`
	Antispam      AntispamConfig  `yaml:"antispam"`
	Antivirus     AntivirusConfig `yaml:"antivirus"`
	Metrics       MetricsConfig   `yaml:"metrics"`
	Translate     TranslateConfig `yaml:"translate"`
	Limits        LimitsConfig    `yaml:"limits"`
	MigrationsDir string          `yaml:"migrations_dir"`
}

// LimitsConfig 集中配置容量与用量上限。
// 这些能力在网易邮箱属于付费会员权益(大容量/大附件/多人群发/多关联邮箱),
// 本项目对所有用户免费开放,具体数值由部署方按硬件规模调整;均以 0 表示不限制。
type LimitsConfig struct {
	// DefaultUserQuotaBytes 新建用户的默认邮箱容量(字节);0=不限制。
	DefaultUserQuotaBytes int64 `yaml:"default_user_quota_bytes"`
	// MaxGroupRecipients 单封邮件收件人总数上限(To+Cc+Bcc);0=不限制。
	MaxGroupRecipients int `yaml:"max_group_recipients"`
	// MaxExternalAccounts 单用户可关联的外部邮箱数;0=不限制。
	MaxExternalAccounts int `yaml:"max_external_accounts"`
	// MaxAttachmentBytes 单个附件大小上限(字节);0=不限制。默认 25MiB。
	MaxAttachmentBytes int64 `yaml:"max_attachment_bytes"`
	// CloudMaxFileBytes 云文件单文件大小上限(字节);0=不限制。默认 200MiB。
	CloudMaxFileBytes int64 `yaml:"cloud_max_file_bytes"`
	// CloudQuotaBytes 单用户云空间总配额(字节);0=不限制。
	CloudQuotaBytes int64 `yaml:"cloud_quota_bytes"`
	// MaxDevices 单用户并发登录设备(会话)数上限;0=不限制。
	MaxDevices int `yaml:"max_devices"`
	// MailRecoveryDays 彻底删除后的可恢复天数(邮件误删恢复);0=不保留,立即物理删除。
	MailRecoveryDays int `yaml:"mail_recovery_days"`
	// SpamRetentionDays 垃圾邮件文件夹全局保留天数(超过即物理删除);0=禁用自动清理。
	// 垃圾箱保留天数由用户策略(trash_auto_purge_days / trash_retention_days)决定,此处只管垃圾邮件。
	SpamRetentionDays int `yaml:"spam_retention_days"`
}

// TranslateConfig 配置邮件翻译服务(默认关闭,配置后前端显示翻译按钮)。
type TranslateConfig struct {
	// Provider 翻译服务提供方:none=禁用(默认);libretranslate=自托管 LibreTranslate。
	Provider string `yaml:"provider"`
	// BaseURL LibreTranslate 服务地址,如 http://localhost:5000。
	BaseURL string `yaml:"base_url"`
	// APIKey 可选的 API 密钥(LibreTranslate 开启认证时使用)。
	APIKey string `yaml:"api_key"`
}

// HTTPConfig 配置 Web/API 与健康检查监听地址。
type HTTPConfig struct {
	// Addr 是 Webmail 与 REST API 的监听地址,如 ":52100"。
	Addr string `yaml:"addr"`
	// HealthAddr 是健康检查端点监听地址,如 ":52101"。
	HealthAddr string `yaml:"health_addr"`
	// AdminAddr 是管理端控制台(独立域名部署)监听地址,如 ":52102"(留空不启用)。
	AdminAddr string `yaml:"admin_addr"`
	// TrustedProxies lists reverse-proxy CIDRs allowed to supply X-Forwarded-For.
	TrustedProxies []string `yaml:"trusted_proxies"`
	// CORSTrustedOrigins 允许跨域访问 API 的来源(仅安卓 App 等需要跨域的场景)。
	// 默认已含 Capacitor 打包 App 的 https://localhost / http://localhost / capacitor://localhost,
	// 自定义来源(如其他客户端)在此追加。
	CORSTrustedOrigins []string `yaml:"cors_origins"`
}

// SMTPConfig 配置 SMTP 服务。
type SMTPConfig struct {
	// InboundAddr 是 MX 收信监听地址,如 ":25"。
	InboundAddr string `yaml:"inbound_addr"`
	// SubmitAddr 是客户端发信提交监听地址,如 ":587"。
	SubmitAddr string `yaml:"submit_addr"`
	// SMTPSAddr 是隐式 TLS 提交监听地址,如 ":465"(留空不启用)。
	SMTPSAddr string `yaml:"smtps_addr"`
	// Pop3Addr 是 POP3 客户端收信监听地址,如 ":52110"(留空不启用)。
	Pop3Addr string `yaml:"pop3_addr"`
	// ImapAddr 是 IMAP 客户端收发信监听地址,如 ":52143"(留空不启用)。
	ImapAddr string `yaml:"imap_addr"`
	// ImapsAddr 是 IMAP 隐式 TLS 监听地址,如 ":993"(需配置 TLS 证书,留空不启用)。
	ImapsAddr string `yaml:"imaps_addr"`
	// Hostname 是服务器对外标识,如 "mail.example.com"。
	Hostname string `yaml:"hostname"`
	// TLSCertFile/TLSKeyFile 非空时启用 STARTTLS 与 SMTPS。
	TLSCertFile string `yaml:"tls_cert"`
	TLSKeyFile  string `yaml:"tls_key"`
}

// DKIMConfig 配置出站邮件 DKIM 签名。
type DKIMConfig struct {
	// Enabled 为 true 时对发往外部域的邮件添加 DKIM-Signature。
	Enabled bool `yaml:"enabled"`
	// Selector 是 DNS 记录名中的选择器,如 "mawtemail"。
	Selector string `yaml:"selector"`
	// PrivateKeyFile 是 mawtctl dkim-gen 生成的 RSA 私钥(PKCS#8 PEM)。
	PrivateKeyFile string `yaml:"private_key_file"`
}

// DatabaseConfig 配置 PostgreSQL 连接。
type DatabaseConfig struct {
	DSN string `yaml:"dsn"`
}

// StorageConfig 配置邮件存储。
type StorageConfig struct {
	// MaildirPath 是 Maildir 风格的邮件存储根目录。
	MaildirPath string `yaml:"maildir_path"`
	// GeoIPDB 是 GeoLite2-City.mmdb 文件路径(留空=不启用地理位置查询)。
	GeoIPDB string `yaml:"geoip_db"`
}

// ExternalConfig 配置外部邮箱代收。
type ExternalConfig struct {
	// InsecureSkipVerify 为 true 时跳过外部邮箱 TLS 证书校验(自签名证书环境用,默认校验证书)。
	InsecureSkipVerify bool `yaml:"insecure_skip_verify"`
	// MaxMessageBytes limits one message fetched from an external mailbox.
	MaxMessageBytes int64 `yaml:"max_message_bytes"`
}

// AuthConfig 配置认证。
type AuthConfig struct {
	// JWTSecret 用于签发/校验访问令牌与 2FA 预令牌,并派生外部账号密码的加密密钥。
	JWTSecret string `yaml:"jwt_secret"`
	// RefreshSecret 用于签发/校验刷新令牌,与访问令牌密钥分离;
	// 未配置时回退使用 JWTSecret(兼容旧配置)。
	RefreshSecret string `yaml:"refresh_secret"`
}

// ServerConfig 配置对外服务信息。
type ServerConfig struct {
	// PublicURL 是 Webmail 对外访问地址,如 "https://mail.example.com"。
	PublicURL string `yaml:"public_url"`
	// PrimaryDomain 非空时,启动自动确保该主域存在(如 "example.com")。
	PrimaryDomain string `yaml:"primary_domain"`
	// ACME 是 Let's Encrypt 自动证书配置(SMTP 端口)。
	ACME ACMEConfig `yaml:"acme"`
}

// AntispamConfig 配置反垃圾能力(默认全部关闭,避免误杀)。
type AntispamConfig struct {
	// Enabled 为 true 时启用反垃圾处置(DNSBL 命中/DMARC quarantine 处置投递到 Spam 文件夹)。
	Enabled bool `yaml:"enabled"`
	// Greylist 为 true 时对未认证会话启用灰名单(首次 450 临时拒绝)。
	Greylist bool `yaml:"greylist"`
	// GreylistTTL 是灰名单放行等待秒数,默认 300。
	GreylistTTL int `yaml:"greylist_ttl"`
	// DNSBL 是 DNS 黑名单域名列表,如 ["zen.spamhaus.org"]。
	DNSBL []string `yaml:"dnsbl"`
}

// MetricsConfig 配置 Prometheus 指标暴露。
type MetricsConfig struct {
	// Enabled 为 true 时在 HTTP 端口暴露 GET /metrics。
	Enabled bool `yaml:"enabled"`
}

// AntivirusConfig 配置 ClamAV 病毒扫描(需自行部署 clamd)。
type AntivirusConfig struct {
	// Enabled 为 true 时本地投递前扫描邮件;clamd 不可达时放行并记日志。
	Enabled bool `yaml:"enabled"`
	// ClamdAddr 是 clamd 监听地址,如 "127.0.0.1:3310"。
	ClamdAddr string `yaml:"clamd_addr"`
	// FailClosed 为 true 时,clamd 不可用或扫描异常会临时拒收邮件;默认 false(记录错误后放行)。
	FailClosed bool `yaml:"fail_closed"`
}

// ACMEConfig 配置 Let's Encrypt 自动证书(为 SMTP 端口提供证书)。
type ACMEConfig struct {
	// Enabled 为 true 时启用自动证书获取与续期。
	Enabled bool `yaml:"enabled"`
	// Email 是注册 Let's Encrypt 的联系邮箱。
	Email string `yaml:"email"`
	// Domains 是需要证书的域名列表(如 ["mail.example.com"])。
	Domains []string `yaml:"domains"`
	// Dir 是 ACME 目录地址,默认生产环境;测试可填 https://acme-staging-v02.api.letsencrypt.org/directory。
	Dir string `yaml:"dir"`
	// HTTPAddr 是 HTTP-01 验证监听地址(需公网可达,如 ":80")。
	HTTPAddr string `yaml:"http_addr"`
	// CacheDir 是证书缓存目录(默认 data/certs)。
	CacheDir string `yaml:"cache_dir"`
}

// Load 从 path 指定的 YAML 文件加载配置(文件不存在时使用默认值),
// 随后用环境变量覆盖,返回最终配置。
func Load(path string) (*Config, error) {
	cfg := defaultConfig()

	if path != "" {
		data, err := os.ReadFile(path)
		if err == nil {
			if err := yaml.Unmarshal(data, cfg); err != nil {
				return nil, fmt.Errorf("解析配置文件 %s: %w", path, err)
			}
		} else if !os.IsNotExist(err) {
			return nil, fmt.Errorf("读取配置文件 %s: %w", path, err)
		}
	}

	cfg.applyEnv()
	cfg.normalize()
	return cfg, nil
}

func defaultConfig() *Config {
	return &Config{
		HTTP: HTTPConfig{
			Addr:       ":52100",
			HealthAddr: ":52101",
			AdminAddr:  "127.0.0.1:52102",
		},
		SMTP: SMTPConfig{
			InboundAddr: ":25",
			SubmitAddr:  ":587",
			Hostname:    "localhost",
		},
		Database: DatabaseConfig{
			DSN: "postgres://postgres:postgres@localhost:5432/mawtemail?sslmode=disable",
		},
		Storage: StorageConfig{
			MaildirPath: "./data/maildir",
			GeoIPDB:     "data/GeoLite2-City.mmdb",
		},
		Auth: AuthConfig{
			JWTSecret: "",
		},
		External: ExternalConfig{MaxMessageBytes: 50 << 20},
		Server: ServerConfig{
			PublicURL: "http://localhost:52100",
		},
		Antispam: AntispamConfig{
			GreylistTTL: 300,
		},
		// 上限默认值对标网易超级会员档位或更宽松(均免费):
		// 50GiB 默认容量、400 人群发、关联邮箱不限、误删恢复 30 天。
		Limits: LimitsConfig{
			DefaultUserQuotaBytes: 50 << 30,
			MaxGroupRecipients:    400,
			MaxExternalAccounts:   0,
			MaxAttachmentBytes:    25 << 20,
			CloudMaxFileBytes:     200 << 20,
			CloudQuotaBytes:       0,
			MaxDevices:            0,
			MailRecoveryDays:      30,
			SpamRetentionDays:     30,
		},
		MigrationsDir: "./migrations",
	}
}

// applyEnv 用 MAWT_* 环境变量覆盖配置。
func (c *Config) applyEnv() {
	set := func(key string, apply func(v string)) {
		if v := os.Getenv("MAWT_" + key); v != "" {
			apply(v)
		}
	}
	set("HTTP_ADDR", func(v string) { c.HTTP.Addr = v })
	set("HEALTH_ADDR", func(v string) { c.HTTP.HealthAddr = v })
	set("HTTP_ADMIN_ADDR", func(v string) { c.HTTP.AdminAddr = v })
	if v := os.Getenv("MAWT_HTTP_TRUSTED_PROXIES"); v != "" {
		c.HTTP.TrustedProxies = splitList(v)
	}
	if v := os.Getenv("MAWT_HTTP_CORS_ORIGINS"); v != "" {
		c.HTTP.CORSTrustedOrigins = splitList(v)
	}
	set("SMTP_INBOUND_ADDR", func(v string) { c.SMTP.InboundAddr = v })
	set("SMTP_SUBMIT_ADDR", func(v string) { c.SMTP.SubmitAddr = v })
	set("SMTP_HOSTNAME", func(v string) { c.SMTP.Hostname = v })
	set("SMTP_TLS_CERT", func(v string) { c.SMTP.TLSCertFile = v })
	set("SMTP_TLS_KEY", func(v string) { c.SMTP.TLSKeyFile = v })
	set("SMTP_SMTPS_ADDR", func(v string) { c.SMTP.SMTPSAddr = v })
	set("SMTP_POP3_ADDR", func(v string) { c.SMTP.Pop3Addr = v })
	set("SMTP_IMAP_ADDR", func(v string) { c.SMTP.ImapAddr = v })
	set("SMTP_IMAPS_ADDR", func(v string) { c.SMTP.ImapsAddr = v })
	set("DKIM_ENABLED", func(v string) { c.DKIM.Enabled = v == "true" || v == "1" })
	set("DKIM_SELECTOR", func(v string) { c.DKIM.Selector = v })
	set("DKIM_PRIVATE_KEY_FILE", func(v string) { c.DKIM.PrivateKeyFile = v })
	set("DATABASE_DSN", func(v string) { c.Database.DSN = v })
	set("MAILDIR_PATH", func(v string) { c.Storage.MaildirPath = v })
	set("EXTERNAL_INSECURE_SKIP_VERIFY", func(v string) { c.External.InsecureSkipVerify = v == "true" || v == "1" })
	set("EXTERNAL_MAX_MESSAGE_BYTES", func(v string) { c.External.MaxMessageBytes = atoi64Or(v, c.External.MaxMessageBytes) })
	set("JWT_SECRET", func(v string) { c.Auth.JWTSecret = v })
	set("REFRESH_SECRET", func(v string) { c.Auth.RefreshSecret = v })
	set("PUBLIC_URL", func(v string) { c.Server.PublicURL = v })
	set("DOMAIN", func(v string) { c.Server.PrimaryDomain = v })
	set("MIGRATIONS_DIR", func(v string) { c.MigrationsDir = v })
	set("ANTISPAM_ENABLED", func(v string) { c.Antispam.Enabled = v == "true" || v == "1" })
	set("ANTISPAM_GREYLIST", func(v string) { c.Antispam.Greylist = v == "true" || v == "1" })
	set("ANTISPAM_GREYLIST_TTL", func(v string) { c.Antispam.GreylistTTL = atoiOr(v, c.Antispam.GreylistTTL) })
	if v := os.Getenv("MAWT_ANTISPAM_DNSBL"); v != "" {
		c.Antispam.DNSBL = strings.FieldsFunc(v, func(r rune) bool { return r == ',' || r == ' ' })
	}
	set("METRICS_ENABLED", func(v string) { c.Metrics.Enabled = v == "true" || v == "1" })
	set("ANTIVIRUS_ENABLED", func(v string) { c.Antivirus.Enabled = v == "true" || v == "1" })
	set("ANTIVIRUS_CLAMD_ADDR", func(v string) { c.Antivirus.ClamdAddr = v })
	set("ANTIVIRUS_FAIL_CLOSED", func(v string) { c.Antivirus.FailClosed = v == "true" || v == "1" })
	set("ACME_ENABLED", func(v string) { c.Server.ACME.Enabled = v == "true" || v == "1" })
	set("ACME_EMAIL", func(v string) { c.Server.ACME.Email = v })
	set("ACME_HTTP_ADDR", func(v string) { c.Server.ACME.HTTPAddr = v })
	set("ACME_CACHE_DIR", func(v string) { c.Server.ACME.CacheDir = v })
	if v := os.Getenv("MAWT_ACME_DOMAINS"); v != "" {
		c.Server.ACME.Domains = strings.FieldsFunc(v, func(r rune) bool { return r == ',' || r == ' ' })
	}
	// 容量与用量上限(均免费能力,只是数值可调);0=不限制
	set("LIMIT_DEFAULT_QUOTA_BYTES", func(v string) { c.Limits.DefaultUserQuotaBytes = atoi64Or(v, c.Limits.DefaultUserQuotaBytes) })
	set("LIMIT_MAX_GROUP_RECIPIENTS", func(v string) { c.Limits.MaxGroupRecipients = atoiOr(v, c.Limits.MaxGroupRecipients) })
	set("LIMIT_MAX_EXTERNAL_ACCOUNTS", func(v string) { c.Limits.MaxExternalAccounts = atoiOr(v, c.Limits.MaxExternalAccounts) })
	set("LIMIT_MAX_ATTACHMENT_BYTES", func(v string) { c.Limits.MaxAttachmentBytes = atoi64Or(v, c.Limits.MaxAttachmentBytes) })
	set("LIMIT_CLOUD_MAX_FILE_BYTES", func(v string) { c.Limits.CloudMaxFileBytes = atoi64Or(v, c.Limits.CloudMaxFileBytes) })
	set("LIMIT_CLOUD_QUOTA_BYTES", func(v string) { c.Limits.CloudQuotaBytes = atoi64Or(v, c.Limits.CloudQuotaBytes) })
	set("LIMIT_MAX_DEVICES", func(v string) { c.Limits.MaxDevices = atoiOr(v, c.Limits.MaxDevices) })
		set("LIMIT_MAIL_RECOVERY_DAYS", func(v string) { c.Limits.MailRecoveryDays = atoiOr(v, c.Limits.MailRecoveryDays) })
		set("LIMIT_SPAM_RETENTION_DAYS", func(v string) { c.Limits.SpamRetentionDays = atoiOr(v, c.Limits.SpamRetentionDays) })
}

func atoi64Or(v string, def int64) int64 {
	n, err := strconv.ParseInt(strings.TrimSpace(v), 10, 64)
	if err != nil {
		return def
	}
	return n
}

func atoiOr(v string, def int) int {
	n, err := strconv.Atoi(strings.TrimSpace(v))
	if err != nil {
		return def
	}
	return n
}

// normalize 补齐 ":port" 写法等格式差异。
func (c *Config) normalize() {
	c.HTTP.Addr = normalizeListenAddr(c.HTTP.Addr)
	c.HTTP.HealthAddr = normalizeListenAddr(c.HTTP.HealthAddr)
	c.HTTP.AdminAddr = normalizeListenAddr(c.HTTP.AdminAddr)
	c.SMTP.InboundAddr = normalizeListenAddr(c.SMTP.InboundAddr)
	c.SMTP.SubmitAddr = normalizeListenAddr(c.SMTP.SubmitAddr)
	c.SMTP.SMTPSAddr = normalizeListenAddr(c.SMTP.SMTPSAddr)
	c.SMTP.Pop3Addr = normalizeListenAddr(c.SMTP.Pop3Addr)
	c.SMTP.ImapAddr = normalizeListenAddr(c.SMTP.ImapAddr)
	c.SMTP.ImapsAddr = normalizeListenAddr(c.SMTP.ImapsAddr)
	c.HTTP.TrustedProxies = cleanList(c.HTTP.TrustedProxies)
	c.Server.PublicURL = strings.TrimRight(c.Server.PublicURL, "/")
}

func normalizeListenAddr(addr string) string {
	addr = strings.TrimSpace(addr)
	if addr == "" {
		return addr
	}
	if !strings.Contains(addr, ":") {
		return ":" + addr
	}
	return addr
}

func splitList(v string) []string {
	return strings.FieldsFunc(v, func(r rune) bool { return r == ',' || r == ' ' || r == ';' })
}

func cleanList(values []string) []string {
	out := make([]string, 0, len(values))
	for _, value := range values {
		if value = strings.TrimSpace(value); value != "" {
			out = append(out, value)
		}
	}
	return out
}
