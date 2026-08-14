// Package pop3 实现 POP3 服务端(RFC 1939),供 Outlook/Foxmail 等客户端收信。
// 监听内部端口(默认 52110),认证复用用户密码,邮件读取收件箱。
// 配置 TLS 证书后支持 CAPA 通告与 STLS(RFC 2449 / RFC 2595)。
package pop3

import (
	"bufio"
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"strconv"
	"strings"
	"time"

	"github.com/mawtemail/mawtemail/internal/auth"
	"github.com/mawtemail/mawtemail/internal/metrics"
	"github.com/mawtemail/mawtemail/internal/storage"
	"github.com/mawtemail/mawtemail/internal/store"
)

// Server 是 POP3 服务。
type Server struct {
	AuthLimiter *auth.LoginLimiter
	Addr        string
	Store       *store.Store
	Storage     *storage.Storage
	Logger      *slog.Logger
	Metrics     *metrics.Registry // 非空时记录登录量指标
	TLSCert     *tls.Certificate  // 非空时启用 STLS(RFC 2595)
	TLSConfig   *tls.Config       // 非空时优先使用(支持 GetCertificate 动态证书,如 ACME)

	connSem chan struct{} // 并发连接数信号量,ListenAndServe 时初始化
}

// maxConns 是单监听器的最大并发连接数,超出即拒绝新连接(防 FD/goroutine 耗尽,与 SMTP 一致)。
const maxConns = 256

// ListenAndServe 监听并服务 POP3 连接,直到 ctx 取消。
func (s *Server) ListenAndServe(ctx context.Context) error {
	ln, err := net.Listen("tcp", s.Addr)
	if err != nil {
		return err
	}
	go func() {
		<-ctx.Done()
		_ = ln.Close()
	}()
	s.Logger.Info("POP3 服务启动", "addr", s.Addr)
	if s.connSem == nil {
		s.connSem = make(chan struct{}, maxConns)
	}
	for {
		conn, err := ln.Accept()
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			continue
		}
		// 并发连接数限制:达到上限直接关闭新连接,防 FD/goroutine 耗尽
		select {
		case s.connSem <- struct{}{}:
		default:
			s.Logger.Warn("POP3 连接数达上限,拒绝新连接", "remote", conn.RemoteAddr().String())
			_ = conn.Close()
			continue
		}
		go func(c net.Conn) {
			defer func() { <-s.connSem }()
			s.serve(ctx, c)
		}(conn)
	}
}

// item 是会话期间快照的一封收件箱邮件。
// uid 为 UIDL 使用的稳定唯一标识(优先 Message-ID,缺省回退为 m<id> 派生串)。
type item struct {
	id   int64
	rel  string
	size int64
	uid  string
}

// isTLSConn 判断连接是否已启用 TLS。
func isTLSConn(conn net.Conn) bool {
	_, ok := conn.(*tls.Conn)
	return ok
}

func pop3RemoteHost(conn net.Conn) string {
	host, _, err := net.SplitHostPort(conn.RemoteAddr().String())
	if err == nil {
		return host
	}
	return conn.RemoteAddr().String()
}

// maxLine 限制单行命令长度,防恶意超长行耗尽内存。
const maxLine = 64 * 1024

// readLineLimit 读取一行命令,超过 maxLine 返回错误(调用方断开连接)。
func readLineLimit(r *bufio.Reader) (string, error) {
	var buf bytes.Buffer
	for {
		frag, err := r.ReadSlice('\n')
		buf.Write(frag)
		if err == nil {
			return strings.TrimRight(buf.String(), "\r\n"), nil
		}
		if !errors.Is(err, bufio.ErrBufferFull) {
			return "", err
		}
		if buf.Len() > maxLine {
			return "", errors.New("命令行过长")
		}
	}
}

// readIdle 是连接空闲超时(读等待),超时断开,防挂起连接耗尽 FD/goroutine。
const readIdle = 10 * time.Minute

func (s *Server) serve(ctx context.Context, conn net.Conn) {
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(readIdle))
	r := bufio.NewReader(conn)
	w := bufio.NewWriter(conn)
	reply := func(line string) {
		_, _ = w.WriteString(line + "\r\n")
		_ = w.Flush()
	}

	reply("+OK MawtEmail POP3 server ready")

	var user string
	var uid int64
	var domainName, localPart string
	var items []item
	var deleted map[int]bool
	authed := false

	for {
		// 每收到命令刷新读超时
		_ = conn.SetDeadline(time.Now().Add(readIdle))
		line, err := readLineLimit(r)
		if err != nil {
			return
		}
		cmd, arg := line, ""
		if i := strings.IndexByte(line, ' '); i >= 0 {
			cmd, arg = line[:i], strings.TrimSpace(line[i+1:])
		}
		cmd = strings.ToUpper(cmd)

		switch cmd {
		case "CAPA":
			// RFC 2449:能力列表;STLS 仅在证书可用且未启用 TLS 时通告
			reply("+OK Capability list follows")
			if isTLSConn(conn) {
				_, _ = w.WriteString("USER\r\n")
			}
			_, _ = w.WriteString("UIDL\r\n")
			_, _ = w.WriteString("TOP\r\n")
			_, _ = w.WriteString("IMPLEMENTATION MawtEmail\r\n")
			if (s.TLSCert != nil || s.TLSConfig != nil) && !isTLSConn(conn) {
				_, _ = w.WriteString("STLS\r\n")
			}
			_, _ = w.WriteString(".\r\n")
			_ = w.Flush()

		case "STLS":
			// RFC 2595:仅允许在认证前(AUTHORIZATION 状态)发起
			if s.TLSCert == nil && s.TLSConfig == nil {
				reply("-ERR TLS not available")
				continue
			}
			if isTLSConn(conn) {
				reply("-ERR TLS already active")
				continue
			}
			if authed {
				reply("-ERR STLS not allowed after authentication")
				continue
			}
			reply("+OK Begin TLS negotiation")
			tlsCfg := s.TLSConfig
			if tlsCfg == nil {
				tlsCfg = &tls.Config{
					Certificates: []tls.Certificate{*s.TLSCert},
					MinVersion:   tls.VersionTLS12,
				}
			}
			tlsConn := tls.Server(conn, tlsCfg)
			if err := tlsConn.Handshake(); err != nil {
				s.Logger.Warn("STLS 握手失败", "remote", conn.RemoteAddr().String(), "error", err)
				return
			}
			conn = tlsConn
			r = bufio.NewReader(tlsConn)
			w = bufio.NewWriter(tlsConn)
			// RFC 2595:握手成功后回到 AUTHORIZATION 状态,必须重新 USER/PASS
			user, uid, domainName, localPart = "", 0, "", ""
			items, deleted, authed = nil, nil, false

		case "USER":
			if !isTLSConn(conn) {
				reply("-ERR TLS required before authentication")
				continue
			}
			user = strings.ToLower(strings.TrimSpace(arg))
			reply("+OK user accepted")

		case "PASS":
			if !isTLSConn(conn) {
				reply("-ERR TLS required before authentication")
				continue
			}
			key := auth.LoginLimitKey(pop3RemoteHost(conn), user)
			if s.AuthLimiter != nil && !s.AuthLimiter.Allow(key, time.Now()) {
				reply("-ERR invalid user or password")
				continue
			}
			u, dn, err := s.Store.GetUserByEmail(ctx, user)
			if err != nil || !u.IsActive {
				if s.AuthLimiter != nil {
					s.AuthLimiter.Failure(key, time.Now())
				}
				reply("-ERR invalid user or password")
				continue
			}
			ok, verr := auth.VerifyPassword(u.PasswordHash, arg)
			if verr != nil || !ok {
				if s.AuthLimiter != nil {
					s.AuthLimiter.Failure(key, time.Now())
				}
				reply("-ERR invalid user or password")
				continue
			}
			if s.AuthLimiter != nil {
				s.AuthLimiter.Success(key)
			}
			// 检查用户是否已开启 POP3 客户端访问
			if prefs, perr := s.Store.GetUserPrefs(ctx, u.ID); perr == nil && !prefs.Pop3Enabled {
				reply("-ERR POP3 access not enabled, please log in to Webmail to enable it")
				continue
			}
			uid, domainName, localPart = u.ID, dn, u.LocalPart
			authed = true
			if s.Metrics != nil {
				s.Metrics.Inc("mawt_pop3_login_total", "POP3 登录成功次数")
			}
			deleted = map[int]bool{}
			// 快照收件箱
			ms, _, lerr := s.Store.ListMails(ctx, uid, "inbox", 1, 1000, "", "", 0)
			if lerr != nil {
				reply("-ERR unable to load mailbox")
				continue
			}
			items = nil
			for _, m := range ms {
				uid := m.MessageID
				if uid == "" || strings.ContainsAny(uid, " \t\r\n") {
					uid = fmt.Sprintf("m%d", m.ID) // 稳定回退:数据库 ID 派生
				}
				items = append(items, item{id: m.ID, rel: m.MaildirRel, size: m.SizeBytes, uid: uid})
			}
			reply("+OK maildrop locked and ready")

		case "STAT":
			if !authed {
				reply("-ERR not authenticated")
				continue
			}
			var count int64
			var size int64
			for i, it := range items {
				if deleted[i] {
					continue
				}
				count++
				size += it.size
			}
			reply(fmt.Sprintf("+OK %d %d", count, size))

		case "LIST":
			if !authed {
				reply("-ERR not authenticated")
				continue
			}
			if arg != "" {
				n, perr := strconv.Atoi(arg)
				if perr != nil || n < 1 || n > len(items) || deleted[n-1] {
					reply("-ERR no such message")
					continue
				}
				reply(fmt.Sprintf("+OK %d %d", n, items[n-1].size))
				continue
			}
			var count int64
			for i := range items {
				if !deleted[i] {
					count++
				}
			}
			reply(fmt.Sprintf("+OK %d messages", count))
			for i, it := range items {
				if deleted[i] {
					continue
				}
				_, _ = w.WriteString(fmt.Sprintf("%d %d\r\n", i+1, it.size))
			}
			_, _ = w.WriteString(".\r\n")
			_ = w.Flush()

		case "UIDL":
			// RFC 1939:带参返回单条唯一标识;无参列出全部(现代客户端靠它增量去重)
			if !authed {
				reply("-ERR not authenticated")
				continue
			}
			if arg != "" {
				n, perr := strconv.Atoi(arg)
				if perr != nil || n < 1 || n > len(items) || deleted[n-1] {
					reply("-ERR no such message")
					continue
				}
				reply(fmt.Sprintf("+OK %d %s", n, items[n-1].uid))
				continue
			}
			reply(fmt.Sprintf("+OK %d messages", len(items)))
			for i, it := range items {
				if deleted[i] {
					continue
				}
				_, _ = w.WriteString(fmt.Sprintf("%d %s\r\n", i+1, it.uid))
			}
			_, _ = w.WriteString(".\r\n")
			_ = w.Flush()

		case "TOP":
			// RFC 1939:输出头部 + 空行 + 正文前 N 行(N=0 只输出头)
			if !authed {
				reply("-ERR not authenticated")
				continue
			}
			fields := strings.Fields(arg)
			if len(fields) != 2 {
				reply("-ERR syntax: TOP msg lines")
				continue
			}
			n, perr := strconv.Atoi(fields[0])
			if perr != nil || n < 1 || n > len(items) || deleted[n-1] {
				reply("-ERR no such message")
				continue
			}
			lines, lerr := strconv.Atoi(fields[1])
			if lerr != nil || lines < 0 {
				reply("-ERR invalid line count")
				continue
			}
			data, gerr := s.Storage.GetMessage(domainName, localPart, items[n-1].rel)
			if gerr != nil {
				reply("-ERR unable to read message")
				continue
			}
			// 拆分头部与正文(首个空行分隔),分别取行
			headerEnd := bytes.Index(data, []byte("\r\n\r\n"))
			if headerEnd < 0 {
				headerEnd = len(data)
			}
			headLines := strings.Split(string(data[:headerEnd]), "\r\n")
			bodyStart := headerEnd + 4
			if bodyStart > len(data) {
				bodyStart = len(data)
			}
			bodyLines := strings.Split(string(data[bodyStart:]), "\r\n")
			if lines < len(bodyLines) {
				bodyLines = bodyLines[:lines]
			}
			reply(fmt.Sprintf("+OK %d lines", len(headLines)+len(bodyLines)))
			for _, l := range append(headLines, bodyLines...) {
				if strings.HasPrefix(l, ".") {
					l = "." + l
				}
				_, _ = w.WriteString(l + "\r\n")
			}
			_, _ = w.WriteString(".\r\n")
			_ = w.Flush()

		case "RETR":
			if !authed {
				reply("-ERR not authenticated")
				continue
			}
			n, perr := strconv.Atoi(arg)
			if perr != nil || n < 1 || n > len(items) || deleted[n-1] {
				reply("-ERR no such message")
				continue
			}
			data, gerr := s.Storage.GetMessage(domainName, localPart, items[n-1].rel)
			if gerr != nil {
				reply("-ERR unable to read message")
				continue
			}
			reply(fmt.Sprintf("+OK %d octets", len(data)))
			// 字节填充:行首的 . 变为 ..
			for _, l := range strings.Split(string(data), "\r\n") {
				if strings.HasPrefix(l, ".") {
					l = "." + l
				}
				_, _ = w.WriteString(l + "\r\n")
			}
			_, _ = w.WriteString(".\r\n")
			_ = w.Flush()

		case "DELE":
			if !authed {
				reply("-ERR not authenticated")
				continue
			}
			n, perr := strconv.Atoi(arg)
			if perr != nil || n < 1 || n > len(items) || deleted[n-1] {
				reply("-ERR no such message")
				continue
			}
			deleted[n-1] = true
			reply("+OK message deleted")

		case "RSET":
			deleted = map[int]bool{}
			reply("+OK")

		case "NOOP":
			reply("+OK")

		case "QUIT":
			// 提交删除
			if authed {
				for i := range items {
					if !deleted[i] {
						continue
					}
					if err := s.Store.DeleteMail(ctx, uid, uid, items[i].id); err == nil {
						_ = s.Storage.DeleteMessage(domainName, localPart, items[i].rel)
						_ = s.Store.AdjustUsedBytes(ctx, uid, uid, -items[i].size)
					}
				}
			}
			reply("+OK bye")
			return

		default:
			reply("-ERR unknown command")
		}
	}
}
