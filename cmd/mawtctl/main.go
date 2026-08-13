// mawtctl 是 MawtEmail 的管理命令行工具。
// 用法:
//
//	mawtctl -config config.yaml domain-add --name example.com --primary
//	mawtctl -config config.yaml user-add --domain example.com --local alice --password secret [--admin]
//	mawtctl -config config.yaml alias-add --domain example.com --local info --target alice@example.com
//	mawtctl -config config.yaml alias-list --domain example.com
//	mawtctl dkim-gen --domain example.com --selector mawtemail --out keys/dkim.pem
//	mawtctl tls-gen --hosts mail.example.com,localhost --out keys
package main

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"flag"
	"fmt"
	"log/slog"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/mawtemail/mawtemail/internal/auth"
	"github.com/mawtemail/mawtemail/internal/config"
	"github.com/mawtemail/mawtemail/internal/dkim"
	"github.com/mawtemail/mawtemail/internal/domain"
	"github.com/mawtemail/mawtemail/internal/store"
)

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stderr, nil))

	cfgPath := flag.String("config", "config.yaml", "配置文件路径(YAML)")
	flag.Parse()

	args := flag.Args()
	if len(args) < 1 {
		usage()
		os.Exit(2)
	}

	cmd := args[0]
	ctx := context.Background()

	switch cmd {
	case "domain-add", "user-add", "alias-add", "alias-list":
		cfg, err := config.Load(*cfgPath)
		if err != nil {
			logger.Error("加载配置失败", "error", err)
			os.Exit(1)
		}
		st, err := store.Open(ctx, cfg.Database.DSN)
		if err != nil {
			logger.Error("连接数据库失败", "error", err)
			os.Exit(1)
		}
		defer st.Close()
		switch cmd {
		case "domain-add":
			domainAdd(ctx, st, args[1:])
		case "user-add":
			userAdd(ctx, st, args[1:])
		case "alias-add":
			aliasAdd(ctx, st, args[1:])
		case "alias-list":
			aliasList(ctx, st, args[1:])
		}

	case "dkim-gen":
		dkimGen(args[1:])

	case "tls-gen":
		tlsGen(args[1:])

	case "backup":
		cfg, err := config.Load(*cfgPath)
		if err != nil {
			logger.Error("加载配置失败", "error", err)
			os.Exit(1)
		}
		backupCmd(ctx, cfg, args[1:])

	default:
		usage()
		os.Exit(2)
	}
}

func domainAdd(ctx context.Context, st *store.Store, args []string) {
	sub := flag.NewFlagSet("domain-add", flag.ExitOnError)
	name := sub.String("name", "", "域名,如 example.com")
	primary := sub.Bool("primary", false, "设为主域")
	_ = sub.Parse(args)
	if *name == "" {
		usage()
		os.Exit(2)
	}
	if err := domain.ValidateDomainName(*name); err != nil {
		slog.Error("域名校验失败", "error", err)
		os.Exit(1)
	}
	d, err := st.CreateDomain(ctx, 0, &domain.Domain{Name: *name, IsPrimary: *primary})
	if err != nil {
		slog.Error("创建域名失败", "error", err)
		os.Exit(1)
	}
	fmt.Printf("域名已创建: %s (id=%d, primary=%v)\n", d.Name, d.ID, d.IsPrimary)
}

func userAdd(ctx context.Context, st *store.Store, args []string) {
	sub := flag.NewFlagSet("user-add", flag.ExitOnError)
	dom := sub.String("domain", "", "所属域名")
	local := sub.String("local", "", "邮箱用户名")
	password := sub.String("password", "", "密码")
	admin := sub.Bool("admin", false, "设为管理员")
	_ = sub.Parse(args)
	if *dom == "" || *local == "" || *password == "" {
		usage()
		os.Exit(2)
	}
	if err := domain.ValidateLocalPart(*local); err != nil {
		slog.Error("用户名校验失败", "error", err)
		os.Exit(1)
	}
	d, err := st.GetDomainByName(ctx, *dom)
	if err != nil {
		slog.Error("域名不存在", "domain", *dom, "error", err)
		os.Exit(1)
	}
	hash, err := auth.HashPassword(*password)
	if err != nil {
		slog.Error("计算密码哈希失败", "error", err)
		os.Exit(1)
	}
	u, err := st.CreateUser(ctx, 0, &domain.User{
		DomainID:     d.ID,
		LocalPart:    *local,
		PasswordHash: hash,
		IsAdmin:      *admin,
		IsActive:     true,
	})
	if err != nil {
		slog.Error("创建用户失败", "error", err)
		os.Exit(1)
	}
	fmt.Printf("用户已创建: %s@%s (id=%d, admin=%v)\n", u.LocalPart, d.Name, u.ID, u.IsAdmin)
}

func aliasAdd(ctx context.Context, st *store.Store, args []string) {
	sub := flag.NewFlagSet("alias-add", flag.ExitOnError)
	dom := sub.String("domain", "", "所属域名")
	local := sub.String("local", "", "别名本地部分,如 info")
	target := sub.String("target", "", "目标邮箱地址,如 alice@example.com")
	inactive := sub.Bool("inactive", false, "创建为禁用状态")
	_ = sub.Parse(args)
	if *dom == "" || *local == "" || *target == "" {
		usage()
		os.Exit(2)
	}
	if err := domain.ValidateLocalPart(*local); err != nil {
		slog.Error("别名本地部分校验失败", "error", err)
		os.Exit(1)
	}
	if err := domain.ValidateAddress(*target); err != nil {
		slog.Error("目标地址校验失败", "error", err)
		os.Exit(1)
	}
	d, err := st.GetDomainByName(ctx, *dom)
	if err != nil {
		slog.Error("域名不存在", "domain", *dom, "error", err)
		os.Exit(1)
	}
	a, err := st.CreateAlias(ctx, 0, &domain.Alias{
		DomainID:      d.ID,
		LocalPart:     *local,
		TargetAddress: *target,
		IsActive:      !*inactive,
	})
	if err != nil {
		slog.Error("创建别名失败", "error", err)
		os.Exit(1)
	}
	fmt.Printf("别名已创建: %s@%s -> %s (id=%d)\n", a.LocalPart, d.Name, a.TargetAddress, a.ID)
}

func aliasList(ctx context.Context, st *store.Store, args []string) {
	sub := flag.NewFlagSet("alias-list", flag.ExitOnError)
	dom := sub.String("domain", "", "所属域名")
	_ = sub.Parse(args)
	if *dom == "" {
		usage()
		os.Exit(2)
	}
	d, err := st.GetDomainByName(ctx, *dom)
	if err != nil {
		slog.Error("域名不存在", "domain", *dom, "error", err)
		os.Exit(1)
	}
	aliases, err := st.ListAliasesByDomain(ctx, d.ID)
	if err != nil {
		slog.Error("查询别名失败", "error", err)
		os.Exit(1)
	}
	if len(aliases) == 0 {
		fmt.Printf("%s 下暂无别名\n", d.Name)
		return
	}
	for _, a := range aliases {
		status := "active"
		if !a.IsActive {
			status = "inactive"
		}
		fmt.Printf("%s@%s -> %s [%s] (id=%d)\n", a.LocalPart, d.Name, a.TargetAddress, status, a.ID)
	}
}

// dkimGen 生成 DKIM RSA 私钥并打印 DNS TXT 记录。
func dkimGen(args []string) {
	sub := flag.NewFlagSet("dkim-gen", flag.ExitOnError)
	domainName := sub.String("domain", "", "签名域名,如 example.com")
	selector := sub.String("selector", "mawtemail", "DKIM 选择器")
	out := sub.String("out", "keys/dkim.pem", "私钥输出路径(PKCS#8 PEM)")
	bits := sub.Int("bits", 2048, "密钥位数(建议 2048)")
	_ = sub.Parse(args)
	if *domainName == "" {
		usage()
		os.Exit(2)
	}
	if err := os.MkdirAll(filepath.Dir(*out), 0o700); err != nil {
		slog.Error("创建输出目录失败", "error", err)
		os.Exit(1)
	}
	dnsName, txt, err := dkim.GenerateKey(*domainName, *selector, *bits, *out)
	if err != nil {
		slog.Error("生成 DKIM 密钥失败", "error", err)
		os.Exit(1)
	}
	fmt.Printf("私钥已写入: %s\n", *out)
	fmt.Println()
	fmt.Println("请在 DNS 中添加以下 TXT 记录:")
	fmt.Printf("  名称: %s\n", dnsName)
	fmt.Printf("  类型: TXT\n")
	fmt.Printf("  值:   %s\n", txt)
}

// tlsGen 生成自签 TLS 证书(ECDSA P-256,生产环境请使用 Let's Encrypt 等 CA)。
func tlsGen(args []string) {
	sub := flag.NewFlagSet("tls-gen", flag.ExitOnError)
	hosts := sub.String("hosts", "localhost", "逗号分隔的主机名/IP,如 mail.example.com,localhost")
	out := sub.String("out", "keys", "输出目录(cert.pem / key.pem)")
	days := sub.Int("days", 825, "证书有效期天数")
	_ = sub.Parse(args)
	if *hosts == "" {
		usage()
		os.Exit(2)
	}
	if err := os.MkdirAll(*out, 0o700); err != nil {
		slog.Error("创建输出目录失败", "error", err)
		os.Exit(1)
	}

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		slog.Error("生成密钥失败", "error", err)
		os.Exit(1)
	}
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 62))
	if err != nil {
		slog.Error("生成序列号失败", "error", err)
		os.Exit(1)
	}
	hostList := strings.Split(*hosts, ",")
	for i := range hostList {
		hostList[i] = strings.TrimSpace(hostList[i])
	}

	tmpl := &x509.Certificate{
		SerialNumber: serial,
		Subject:      pkix.Name{CommonName: hostList[0]},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Duration(*days) * 24 * time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	for _, h := range hostList {
		if ip := net.ParseIP(h); ip != nil {
			tmpl.IPAddresses = append(tmpl.IPAddresses, ip)
		} else {
			tmpl.DNSNames = append(tmpl.DNSNames, h)
		}
	}

	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		slog.Error("生成证书失败", "error", err)
		os.Exit(1)
	}
	keyDER, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		slog.Error("编码私钥失败", "error", err)
		os.Exit(1)
	}

	certPath := filepath.Join(*out, "cert.pem")
	keyPath := filepath.Join(*out, "key.pem")
	if err := os.WriteFile(certPath, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0o644); err != nil {
		slog.Error("写证书失败", "error", err)
		os.Exit(1)
	}
	if err := os.WriteFile(keyPath, pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER}), 0o600); err != nil {
		slog.Error("写私钥失败", "error", err)
		os.Exit(1)
	}
	fmt.Printf("证书已写入: %s\n", certPath)
	fmt.Printf("私钥已写入: %s\n", keyPath)
	fmt.Println("提示: 生产环境请使用 Let's Encrypt(certbot --standalone -d mail.example.com)签发正式证书。")
}

func usage() {
	fmt.Fprintln(os.Stderr, `mawtctl - MawtEmail 管理工具

用法:
  mawtctl -config config.yaml domain-add --name <域名> [--primary]
  mawtctl -config config.yaml user-add --domain <域名> --local <用户名> --password <密码> [--admin]
  mawtctl -config config.yaml alias-add --domain <域名> --local <别名> --target <目标邮箱>
  mawtctl -config config.yaml alias-list --domain <域名>
  mawtctl dkim-gen --domain <域名> --selector <选择器> [--out keys/dkim.pem] [--bits 2048]
  mawtctl tls-gen --hosts <主机名,IP...> [--out keys] [--days 825]
  mawtctl -config config.yaml backup --out <备份目录>`)
}
