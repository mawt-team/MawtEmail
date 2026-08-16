// Package fetch 提供外部邮箱代收:POP3(自研最小客户端)与 IMAP(go-imap)。
// 拉取新邮件后写入本地 Maildir 并建立索引(按 Message-ID 去重)。
package fetch

import (
	"bufio"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/netip"
	"strconv"
	"strings"
	"time"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"

	"github.com/mawt-dev/MawtEmail/internal/domain"
	"github.com/mawt-dev/MawtEmail/internal/mailparse"
	"github.com/mawt-dev/MawtEmail/internal/storage"
	"github.com/mawt-dev/MawtEmail/internal/store"
)

// AutomationHook 是收信后自动化钩子(过滤规则/自动回复/自动转发),由装配方(smtp.Router)注入。
// 外部代收邮件与本地投递共用同一套用户自动化,保证行为一致;nil 表示不启用。
var AutomationHook func(ctx context.Context, domainName string, u *domain.User, from string, rel string, data []byte)

// SpamHook 由 SMTP 路由注入,让外部代收复用管理端 spam 分类规则。
var SpamHook func(ctx context.Context, data []byte) bool

// Account 是代收任务的输入(密码已解密)。
type Account struct {
	ID       int64
	UserID   int64
	Provider string // pop3 / imap / local(同域本地关联)
	Host     string
	Port     int
	UseTLS   bool
	Username string
	Password string
	Folder   string
	// LocalUserID>0 时为本服务器同域关联:直接读取该用户 Maildir,不走网络。
	LocalUserID int64
	// InsecureSkipVerify 为 true 时跳过 TLS 证书校验(自签名证书环境用,默认校验证书)。
	InsecureSkipVerify bool
	MaxMessageBytes    int64
	// AllowPrivateEndpoint 仅用于配置中明确声明的本机邮件主机名。
	AllowPrivateEndpoint bool
	Scanner              func(ctx context.Context, data []byte) (string, error)
	AntivirusFailClosed  bool
}

const (
	defaultMaxMessageBytes = 50 << 20
	externalIOTimeout      = 30 * time.Second
)

var externalResolver = net.DefaultResolver

// ValidateEndpoint resolves an external mailbox host and rejects non-public
// destinations, except an exact deployment-configured mail hostname. Callers
// repeat this check immediately before dialing because DNS may change later.
func ValidateEndpoint(ctx context.Context, host string, port int, allowedPrivateHosts ...string) error {
	allowPrivate := false
	for _, allowed := range allowedPrivateHosts {
		if IsConfiguredHost(host, allowed) {
			allowPrivate = true
			break
		}
	}
	_, err := resolveEndpointIPs(ctx, host, port, allowPrivate)
	return err
}

// IsConfiguredHost 对规范化后的主机名做精确比较,不允许后缀或子串匹配。
func IsConfiguredHost(host, configured string) bool {
	normalize := func(value string) string {
		return strings.ToLower(strings.TrimSuffix(strings.TrimSpace(value), "."))
	}
	return normalize(host) != "" && normalize(host) == normalize(configured)
}

func resolveEndpointIPs(ctx context.Context, host string, port int, allowPrivate bool) ([]netip.Addr, error) {
	host = strings.TrimSpace(strings.TrimSuffix(host, "."))
	if host == "" || port < 1 || port > 65535 {
		return nil, errors.New("invalid external mailbox endpoint")
	}
	if strings.ContainsAny(host, "\x00/\\") {
		return nil, errors.New("invalid external mailbox host")
	}

	var addrs []netip.Addr
	if addr, err := netip.ParseAddr(host); err == nil {
		addrs = []netip.Addr{addr.Unmap()}
	} else {
		resolved, err := externalResolver.LookupNetIP(ctx, "ip", host)
		if err != nil || len(resolved) == 0 {
			return nil, errors.New("external mailbox host cannot be resolved")
		}
		for _, addr := range resolved {
			addrs = append(addrs, addr.Unmap())
		}
	}
	for _, addr := range addrs {
		if !isPublicDestination(addr) && !(allowPrivate && isConfiguredLocalDestination(addr)) {
			return nil, fmt.Errorf("external mailbox resolves to a non-public address: %s", addr)
		}
	}
	return addrs, nil
}

func isConfiguredLocalDestination(addr netip.Addr) bool {
	return addr.IsValid() && (addr.IsPrivate() || addr.IsLoopback()) &&
		!addr.IsLinkLocalUnicast() && !addr.IsLinkLocalMulticast() &&
		!addr.IsMulticast() && !addr.IsUnspecified()
}

func isPublicDestination(addr netip.Addr) bool {
	return addr.IsValid() && !addr.IsPrivate() && !addr.IsLoopback() &&
		!addr.IsLinkLocalUnicast() && !addr.IsLinkLocalMulticast() &&
		!addr.IsMulticast() && !addr.IsUnspecified()
}

func dialExternal(ctx context.Context, host string, port int, allowPrivate bool) (net.Conn, error) {
	addrs, err := resolveEndpointIPs(ctx, host, port, allowPrivate)
	if err != nil {
		return nil, err
	}
	dialer := net.Dialer{Timeout: 15 * time.Second}
	var lastErr error
	for _, addr := range addrs {
		conn, err := dialer.DialContext(ctx, "tcp", net.JoinHostPort(addr.String(), strconv.Itoa(port)))
		if err == nil {
			_ = conn.SetDeadline(time.Now().Add(externalIOTimeout))
			return conn, nil
		}
		lastErr = err
	}
	return nil, lastErr
}

func maxMessageBytes(acc *Account) int64 {
	if acc.MaxMessageBytes > 0 {
		return acc.MaxMessageBytes
	}
	return defaultMaxMessageBytes
}

func scanFetchedMessage(ctx context.Context, acc *Account, data []byte) (string, error) {
	if acc.Scanner == nil {
		return "", nil
	}
	return acc.Scanner(ctx, data)
}

// SaveMail 把一封原始邮件写入用户 Maildir 并建立索引(按 Message-ID 去重)。
// 返回 false 表示重复(已存在)。folder 为本地目标文件夹(inbox 等)。
func SaveMail(ctx context.Context, st *store.Store, ms *storage.Storage, userID int64, folder string, raw []byte, externalID int64) (bool, error) {
	if SpamHook != nil && SpamHook(ctx, raw) {
		folder = "spam"
	}
	u, err := st.GetUserByID(ctx, userID)
	if err != nil {
		return false, err
	}
	d, err := st.GetDomainByID(ctx, u.DomainID)
	if err != nil {
		return false, err
	}
	domainName := d.Name
	meta, err := mailparse.Parse(raw)
	if err != nil {
		meta = &mailparse.Meta{Subject: "(无法解析的邮件)", Date: time.Now()}
	}
	// 按 Message-ID 去重(重复邮件跳过)
	if meta.MessageID != "" {
		if _, err := st.GetMailByMessageID(ctx, userID, meta.MessageID); err == nil {
			return false, nil
		}
	}
	// 代收邮件同样占用配额:原子预扣,超出时跳过该封(与去重跳过语义一致)
	if err := st.TryReserveUsedBytes(ctx, userID, int64(len(raw))); err != nil {
		if errors.Is(err, store.ErrQuotaExceeded) {
			return false, nil // 配额不足,跳过本封不阻塞后续
		}
		return false, err
	}
	// 写入收件箱(new),索引 folder 按目标
	name, err := ms.SaveMessage(domainName, u.LocalPart, raw)
	if err != nil {
		_ = st.AdjustUsedBytes(ctx, 0, userID, -int64(len(raw))) // 文件未写,回退预扣
		return false, err
	}
	rel := "new/" + name
	if err := st.IndexMail(ctx, 0, &domain.MailIndex{
		UserID:            userID,
		Folder:            folder,
		MaildirRel:        rel,
		MessageID:         mailparse.MessageIDOrDefault(meta.MessageID, "external"),
		InReplyTo:         meta.InReplyTo,
		References:        meta.References,
		Subject:           meta.Subject,
		FromAddress:       meta.FromAddress,
		FromName:          meta.FromName,
		ToAddresses:       meta.ToAddresses,
		CcAddresses:       meta.CcAddresses,
		Date:              meta.Date,
		SizeBytes:         int64(len(raw)),
		BodyText:          meta.BodyText,
		HTMLBody:          meta.HTMLBody,
		HasAttachment:     mailparse.HasAttachment(raw),
		AttachmentNames:   mailparse.AttachmentNames(raw),
		ReceiptRequested:  meta.ReceiptRequested,
		Priority:          meta.Priority,
		ExternalAccountID: externalID,
	}); err != nil {
		_ = st.AdjustUsedBytes(ctx, 0, userID, -int64(len(raw))) // 索引失败,回退预扣
		return false, err
	}
	// 自动化钩子:过滤规则/自动回复/自动转发与本地投递保持一致(仅在新增邮件时触发)
	if AutomationHook != nil && meta.FromAddress != "" {
		AutomationHook(ctx, domainName, u, meta.FromAddress, rel, raw)
	}
	return true, nil
}

// FetchOne 拉取一个外部账号的新邮件,返回新增数量。
func FetchOne(ctx context.Context, st *store.Store, ms *storage.Storage, acc *Account, logger *slog.Logger) (int, error) {
	// 同域本地关联:直接读目标用户 Maildir,不走网络。
	if acc.LocalUserID > 0 {
		return fetchLocal(ctx, st, ms, acc, logger)
	}
	switch acc.Provider {
	case "pop3":
		return fetchPOP3(ctx, st, ms, acc, logger)
	case "imap":
		return fetchIMAP(ctx, st, ms, acc, logger)
	default:
		return 0, fmt.Errorf("不支持的协议: %s", acc.Provider)
	}
}

// fetchLocal 同域本地关联拉取:列出目标本地用户 Maildir 中 new/ 目录的消息,
// 逐封读取并落入当前用户名下,成功后把源邮件移到 cur/ 完成去重
// (与外部代收拉取后标记源已读语义一致,不依赖 Message-ID)。
func fetchLocal(ctx context.Context, st *store.Store, ms *storage.Storage, acc *Account, logger *slog.Logger) (int, error) {
	if acc.LocalUserID <= 0 {
		return 0, errors.New("本地关联账号缺少目标用户")
	}
	u, err := st.GetUserByID(ctx, acc.LocalUserID)
	if err != nil {
		return 0, fmt.Errorf("本地关联目标用户不存在: %w", err)
	}
	if !u.IsActive {
		return 0, errors.New("本地关联目标用户未激活")
	}
	d, err := st.GetDomainByID(ctx, u.DomainID)
	if err != nil {
		return 0, err
	}
	names, err := ms.ListMessages(d.Name, u.LocalPart)
	if err != nil {
		return 0, err
	}
	added := 0
	for _, rel := range names {
		if ctx.Err() != nil {
			break
		}
		// 只处理 new/ 目录的源邮件:cur/ 表示已同步过,跳过天然去重
		if !strings.HasPrefix(rel, "new/") {
			continue
		}
		raw, err := ms.GetMessage(d.Name, u.LocalPart, rel)
		if err != nil {
			logger.Warn("本地关联读取邮件失败", "account", acc.ID, "rel", rel, "error", err)
			continue
		}
		if int64(len(raw)) > maxMessageBytes(acc) {
			logger.Warn("本地关联邮件超过大小限制", "account", acc.ID, "size", len(raw))
			continue
		}
		virus, scanErr := scanFetchedMessage(ctx, acc, raw)
		if virus != "" {
			logger.Warn("本地关联邮件被病毒扫描拦截", "account", acc.ID, "virus", virus)
			continue
		}
		if scanErr != nil {
			logger.Warn("本地关联邮件病毒扫描失败", "account", acc.ID, "error", scanErr)
			if acc.AntivirusFailClosed {
				return added, fmt.Errorf("病毒扫描服务不可用: %w", scanErr)
			}
		}
		ok, err := SaveMail(ctx, st, ms, acc.UserID, acc.Folder, raw, acc.ID)
		if err != nil {
			logger.Warn("本地关联落库失败", "account", acc.ID, "error", err)
			continue
		}
		if ok {
			added++
			// 复制成功后才把源邮件移到 cur/,避免拉取失败反复重试
			if err := ms.MoveToCur(d.Name, u.LocalPart, strings.TrimPrefix(rel, "new/")); err != nil {
				logger.Warn("本地关联源邮件移至 cur 失败", "account", acc.ID, "rel", rel, "error", err)
			}
		}
	}
	return added, nil
}

// VerifyAccount connects to an external mailbox and verifies its credentials
// without listing, downloading, or modifying messages.
func VerifyAccount(ctx context.Context, acc *Account) error {
	switch acc.Provider {
	case "pop3":
		pc, err := authenticatePOP3(ctx, acc)
		if err != nil {
			return err
		}
		defer pc.close()
		_, _ = pc.cmd("QUIT")
		return nil
	case "imap":
		client, err := authenticateIMAP(ctx, acc)
		if err != nil {
			return err
		}
		return client.Close()
	default:
		return fmt.Errorf("不支持的协议: %s", acc.Provider)
	}
}

// ---- POP3 最小客户端(自研,零依赖) ----

type pop3Conn struct {
	conn net.Conn
	br   *bufio.Reader
}

func dialPOP3(ctx context.Context, acc *Account) (*pop3Conn, error) {
	conn, err := dialExternal(ctx, acc.Host, acc.Port, acc.AllowPrivateEndpoint)
	if err != nil {
		return nil, err
	}
	if acc.UseTLS {
		tlsConn := tls.Client(conn, &tls.Config{
			ServerName:         acc.Host,
			MinVersion:         tls.VersionTLS12,
			InsecureSkipVerify: acc.InsecureSkipVerify, // 与 IMAP 分支一致
		})
		if err := tlsConn.HandshakeContext(ctx); err != nil {
			conn.Close()
			return nil, err
		}
		conn = tlsConn
	}
	return &pop3Conn{conn: conn, br: bufio.NewReader(conn)}, nil
}

func (p *pop3Conn) cmd(line string) (string, error) {
	if _, err := p.conn.Write([]byte(line + "\r\n")); err != nil {
		return "", err
	}
	resp, err := p.br.ReadString('\n')
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(resp), nil
}

func (p *pop3Conn) close() { _ = p.conn.Close() }

func authenticatePOP3(ctx context.Context, acc *Account) (*pop3Conn, error) {
	pc, err := dialPOP3(ctx, acc)
	if err != nil {
		return nil, fmt.Errorf("POP3 连接失败: %w", err)
	}

	greeting, err := pc.br.ReadString('\n')
	if err != nil {
		pc.close()
		return nil, fmt.Errorf("POP3 欢迎语失败: %w", err)
	}
	if !strings.HasPrefix(strings.TrimSpace(greeting), "+OK") {
		pc.close()
		return nil, errors.New("POP3 服务器拒绝连接")
	}
	if resp, err := pc.cmd("USER " + acc.Username); err != nil || !strings.HasPrefix(resp, "+OK") {
		pc.close()
		return nil, fmt.Errorf("POP3 USER 失败: %s", resp)
	}
	if resp, err := pc.cmd("PASS " + acc.Password); err != nil || !strings.HasPrefix(resp, "+OK") {
		pc.close()
		return nil, errors.New("POP3 认证失败(密码错误?)")
	}
	return pc, nil
}

func fetchPOP3(ctx context.Context, st *store.Store, ms *storage.Storage, acc *Account, logger *slog.Logger) (int, error) {
	pc, err := authenticatePOP3(ctx, acc)
	if err != nil {
		return 0, err
	}
	defer pc.close()

	if resp, err := pc.cmd("STAT"); err != nil || !strings.HasPrefix(resp, "+OK") {
		return 0, errors.New("POP3 STAT 失败")
	}
	// 列出全部邮件编号
	if resp, err := pc.cmd("LIST"); err != nil || !strings.HasPrefix(resp, "+OK") {
		return 0, errors.New("POP3 LIST 失败")
	}
	var nums []int
	for {
		line, err := pc.br.ReadString('\n')
		if err != nil {
			return 0, err
		}
		line = strings.TrimSpace(line)
		if line == "." {
			break
		}
		fields := strings.Fields(line)
		if len(fields) >= 1 {
			if n, perr := strconv.Atoi(fields[0]); perr == nil {
				nums = append(nums, n)
			}
		}
	}
	// 逐封拉取(上限 200 封/次)
	added := 0
	limit := len(nums)
	if limit > 200 {
		limit = 200
	}
	for _, n := range nums[:limit] {
		if ctx.Err() != nil {
			break
		}
		if resp, err := pc.cmd(fmt.Sprintf("RETR %d", n)); err != nil || !strings.HasPrefix(resp, "+OK") {
			logger.Warn("POP3 RETR 失败", "account", acc.ID, "msg", n)
			continue
		}
		var raw []byte
		limit := maxMessageBytes(acc)
		for {
			line, err := pc.br.ReadBytes('\n')
			if err != nil {
				return added, err
			}
			// 点对结尾
			if string(line) == ".\n" || string(line) == ".\r\n" {
				break
			}
			// 转义还原:行首 ".." → "."
			if len(line) > 1 && line[0] == '.' && line[1] == '.' {
				line = line[1:]
			}
			if int64(len(raw))+int64(len(line)) > limit {
				return added, fmt.Errorf("external message exceeds %d bytes", limit)
			}
			raw = append(raw, line...)
		}
		virus, scanErr := scanFetchedMessage(ctx, acc, raw)
		if virus != "" {
			logger.Warn("外部 POP3 邮件被病毒扫描拦截", "account", acc.ID, "msg", n, "virus", virus)
			_, _ = pc.cmd(fmt.Sprintf("DELE %d", n))
			continue
		}
		if scanErr != nil {
			logger.Warn("外部 POP3 邮件病毒扫描失败", "account", acc.ID, "msg", n, "error", scanErr)
			if acc.AntivirusFailClosed {
				return added, fmt.Errorf("病毒扫描服务不可用: %w", scanErr)
			}
		}
		ok, err := SaveMail(ctx, st, ms, acc.UserID, acc.Folder, raw, acc.ID)
		if err != nil {
			logger.Warn("POP3 落库失败", "account", acc.ID, "error", err)
			continue
		}
		if ok {
			added++
		}
		// 拉取成功后删除服务器副本(避免重复;失败不影响)
		_, _ = pc.cmd(fmt.Sprintf("DELE %d", n))
	}
	_, _ = pc.cmd("QUIT")
	return added, nil
}

// ---- IMAP(go-imap/v2) ----

func authenticateIMAP(ctx context.Context, acc *Account) (*imapclient.Client, error) {
	conn, err := dialExternal(ctx, acc.Host, acc.Port, acc.AllowPrivateEndpoint)
	if err != nil {
		return nil, fmt.Errorf("IMAP connection failed: %w", err)
	}
	tlsConfig := &tls.Config{ServerName: acc.Host, InsecureSkipVerify: acc.InsecureSkipVerify, MinVersion: tls.VersionTLS12}
	var client *imapclient.Client
	if acc.UseTLS {
		tlsConn := tls.Client(conn, tlsConfig)
		if err = tlsConn.HandshakeContext(ctx); err == nil {
			client = imapclient.New(tlsConn, &imapclient.Options{TLSConfig: tlsConfig})
		} else {
			conn.Close()
		}
	} else {
		client, err = imapclient.NewStartTLS(conn, &imapclient.Options{TLSConfig: tlsConfig})
	}
	if err != nil {
		return nil, fmt.Errorf("IMAP 连接失败: %w", err)
	}

	if err := client.Login(acc.Username, acc.Password).Wait(); err != nil {
		client.Close()
		return nil, errors.New("IMAP 认证失败(密码错误?)")
	}
	return client, nil
}

func fetchIMAP(ctx context.Context, st *store.Store, ms *storage.Storage, acc *Account, logger *slog.Logger) (int, error) {
	client, err := authenticateIMAP(ctx, acc)
	if err != nil {
		return 0, err
	}
	defer client.Close()

	if _, err := client.Select("INBOX", nil).Wait(); err != nil {
		return 0, fmt.Errorf("IMAP 选择收件箱失败: %w", err)
	}

	// 拉取邮件元数据(uid + flags,最多 200 封)
	seqset := imap.SeqSet{}
	seqset.AddRange(1, 200)
	fetchCmd := client.Fetch(seqset, &imap.FetchOptions{UID: true, Flags: true, RFC822Size: true})
	msgs, err := fetchCmd.Collect()
	if err != nil {
		return 0, fmt.Errorf("IMAP 拉取失败: %w", err)
	}

	added := 0
	for _, m := range msgs {
		if ctx.Err() != nil {
			break
		}
		// 已读邮件跳过(代收仅新邮件)
		seen := false
		for _, f := range m.Flags {
			if f == imap.FlagSeen {
				seen = true
				break
			}
		}
		if seen {
			continue
		}
		if m.RFC822Size > maxMessageBytes(acc) {
			logger.Warn("external IMAP message exceeds size limit", "account", acc.ID, "size", m.RFC822Size)
			continue
		}
		// 获取完整正文
		bodyCmd := client.Fetch(imap.SeqSetNum(uint32(m.UID)), &imap.FetchOptions{
			UID:         true,
			BodySection: []*imap.FetchItemBodySection{{}},
		})
		bodyMsgs, err := bodyCmd.Collect()
		if err != nil || len(bodyMsgs) == 0 {
			continue
		}
		raw := bodyMsgs[0].FindBodySection(&imap.FetchItemBodySection{})
		if len(raw) == 0 {
			continue
		}
		if int64(len(raw)) > maxMessageBytes(acc) {
			logger.Warn("external IMAP message exceeds size limit", "account", acc.ID, "size", len(raw))
			continue
		}
		virus, scanErr := scanFetchedMessage(ctx, acc, raw)
		if virus != "" {
			logger.Warn("外部 IMAP 邮件被病毒扫描拦截", "account", acc.ID, "uid", m.UID, "virus", virus)
			_, _ = client.Store(imap.SeqSetNum(uint32(m.UID)), &imap.StoreFlags{
				Op: imap.StoreFlagsAdd, Silent: true, Flags: []imap.Flag{imap.FlagSeen},
			}, nil).Collect()
			continue
		}
		if scanErr != nil {
			logger.Warn("外部 IMAP 邮件病毒扫描失败", "account", acc.ID, "uid", m.UID, "error", scanErr)
			if acc.AntivirusFailClosed {
				return added, fmt.Errorf("病毒扫描服务不可用: %w", scanErr)
			}
		}
		ok, err := SaveMail(ctx, st, ms, acc.UserID, acc.Folder, raw, acc.ID)
		if err != nil {
			logger.Warn("IMAP 落库失败", "account", acc.ID, "error", err)
			continue
		}
		if ok {
			added++
			// 标记已读,避免下次重复拉取
			_, _ = client.Store(imap.SeqSetNum(uint32(m.UID)), &imap.StoreFlags{
				Op:     imap.StoreFlagsAdd,
				Silent: true,
				Flags:  []imap.Flag{imap.FlagSeen},
			}, nil).Collect()
		}
	}
	return added, nil
}
