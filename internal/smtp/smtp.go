// Package smtp 实现 SMTP 服务器(MX 收信 + 客户端提交)。
// 基于标准库 net/bufio 自研协议实现,支持 ESMTP 扩展:
// PIPELINING、AUTH PLAIN/LOGIN、8BITMIME、SIZE。
package smtp

import (
	"bufio"
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/mawtemail/mawtemail/internal/auth"
	"github.com/mawtemail/mawtemail/internal/metrics"
)

// MaxMessageSize 单封邮件大小上限(25 MiB)。
const MaxMessageSize = 25 << 20

// maxLine 限制单行命令长度(含 AUTH 凭据),防恶意超长行耗尽内存。
const maxLine = 64 * 1024

// maxConns 是单监听器的最大并发连接数,超出即拒绝新连接(防 FD/goroutine 耗尽)。
const maxConns = 256

// maxRcpts 是单封邮件最大收件人数,防超大信封放大内存/DB 压力。
const maxRcpts = 1000

// authGuard 按 IP 限制 AUTH 尝试:连续失败锁定,防 SMTP 端口暴力破解。
// 纯内存实现,适合单实例部署。
type authGuard struct {
	mu    sync.Mutex
	fails map[string]*authFailState
}

// authFailState 是单个 IP 的认证失败状态。
type authFailState struct {
	fails       int
	lockedUntil time.Time
}

func newAuthGuard() *authGuard {
	return &authGuard{fails: make(map[string]*authFailState)}
}

// blocked 判断 IP 是否处于认证锁定中。
func (g *authGuard) blocked(ip string, now time.Time) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	st := g.fails[ip]
	if st == nil {
		return false
	}
	if now.Before(st.lockedUntil) {
		return true
	}
	if !st.lockedUntil.IsZero() {
		delete(g.fails, ip) // 锁定期已过,重置
	}
	return false
}

// fail 记录一次认证失败;连续失败达到阈值后锁定 IP。
func (g *authGuard) fail(ip string, now time.Time) {
	g.mu.Lock()
	defer g.mu.Unlock()
	st := g.fails[ip]
	if st == nil {
		st = &authFailState{}
		g.fails[ip] = st
	}
	st.fails++
	if st.fails >= 5 {
		st.lockedUntil = now.Add(15 * time.Minute)
	}
}

// clear 清除认证成功 IP 的失败计数。
func (g *authGuard) clear(ip string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	delete(g.fails, ip)
}

// Message 是一封由 SMTP 会话收到的邮件。
type Message struct {
	From     string
	Rcpts    []string
	Data     []byte
	ClientIP net.IP // 会话对端 IP(投递管道反垃圾判定用,可为 nil)
	// Quarantine 表示本服务器按 DMARC quarantine 策略处置(投递管道据此入 Spam)。
	// 与邮件头 X-Mawt-Spam 解耦:外部发件人可伪造同名头,判定只看本字段。
	Quarantine bool
	// SentData 可选:发件人 Sent 副本专用内容(如含 Bcc 头的副本);
	// 为 nil 时 Sent 副本直接用 Data。
	SentData []byte
}

// Authenticator 校验客户端认证凭据(用户名=完整邮箱地址)。
type Authenticator func(ctx context.Context, username, password string) (bool, error)

// Deliverer 接收一封验证通过的邮件并投递(本地邮箱或外发队列)。
type Deliverer func(ctx context.Context, msg *Message) error

// SPFChecker 对未认证连接校验发件域 SPF,返回 Received-SPF 头的值部分
// (如 "pass (mawtemail) client-ip=1.2.3.4; envelope-from=...")。
// 返回空串表示不附加头。
type SPFChecker func(ctx context.Context, clientIP net.IP, fromDomain string) (string, error)

// DMARCChecker 对未认证连接校验发件域 DMARC,返回 Authentication-Results 头的值部分。
// data 为邮件原文(用于解析 RFC5322 From 头域)。返回空串表示不附加头。
type DMARCChecker func(ctx context.Context, clientIP net.IP, envelopeFrom string, data []byte) (string, error)

// DMARCPolicyChecker 对未认证连接评估 DMARC 策略处置动作,返回
// "reject" / "quarantine" / "none"。reject 时 SMTP 会话以 550 拒收。
type DMARCPolicyChecker func(ctx context.Context, clientIP net.IP, envelopeFrom string, data []byte) (string, error)

// GreylistChecker 对未认证会话的 RCPT 做灰名单判定:
// 返回 true 放行,false 时 SMTP 会话以 450 临时拒绝。
type GreylistChecker func(ctx context.Context, clientIP net.IP, from, rcpt string) bool

// Server 是 SMTP 服务。
type Server struct {
	Addr                string
	Hostname            string
	Logger              *slog.Logger
	Auth                Authenticator
	Deliver             Deliverer
	TLSCert             *tls.Certificate                                      // 非空时启用 STARTTLS
	TLSConfig           *tls.Config                                           // 非空时优先使用(支持 GetCertificate 动态证书,如 ACME)
	ImplicitTLS         bool                                                  // 为 true 时连接建立后直接进行 TLS 握手(465 SMTPS)
	RequireAuth         bool                                                  // 为 true 时 RCPT 前必须认证(MX 收信可关闭)
	CheckSPF            SPFChecker                                            // 非空时,未认证会话的邮件附加 Received-SPF 头
	CheckDMARC          DMARCChecker                                          // 非空时,未认证会话的邮件附加 Authentication-Results 头
	CheckDMARCPolicy    DMARCPolicyChecker                                    // 非空时,DMARC reject 策略以 550 拒收
	CheckGreylist       GreylistChecker                                       // 非空时,未认证会话的 RCPT 做灰名单判定
	CheckEnvelopeSender func(ctx context.Context, username, from string) bool // 非空时,认证会话的 MAIL FROM 校验发件人归属(返回 false 以 553 拒绝)
	Metrics             *metrics.Registry                                     // 非空时记录收发量指标
	AuthLimiter         *auth.LoginLimiter

	authGuard *authGuard    // AUTH 防爆破(按 IP 失败锁定),ListenAndServe 时初始化
	connSem   chan struct{} // 并发连接数信号量,ListenAndServe 时初始化
}

// ListenAndServe 监听并服务 SMTP 连接,直到 ctx 取消。
func (s *Server) ListenAndServe(ctx context.Context) error {
	ln, err := net.Listen("tcp", s.Addr)
	if err != nil {
		return err
	}
	s.Logger.Info("SMTP 服务启动", "addr", s.Addr)
	defer ln.Close()
	if s.authGuard == nil {
		s.authGuard = newAuthGuard()
	}
	if s.connSem == nil {
		s.connSem = make(chan struct{}, maxConns)
	}

	go func() {
		<-ctx.Done()
		_ = ln.Close()
	}()

	for {
		conn, err := ln.Accept()
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			s.Logger.Warn("SMTP 接受连接失败", "error", err)
			continue
		}
		// 并发连接数限制:达到上限直接关闭新连接,防 FD/goroutine 耗尽
		select {
		case s.connSem <- struct{}{}:
		default:
			s.Logger.Warn("SMTP 连接数达上限,拒绝新连接", "remote", conn.RemoteAddr().String())
			_ = conn.Close()
			continue
		}
		go func(c net.Conn) {
			defer func() { <-s.connSem }()
			s.handleConn(c)
		}(conn)
	}
}

func (s *Server) handleConn(conn net.Conn) {
	defer conn.Close()
	// 连接数与超时限制,防滥用
	_ = conn.SetDeadline(time.Now().Add(10 * time.Minute))

	// 465 隐式 TLS:连接建立后立即握手
	if s.ImplicitTLS {
		if s.TLSCert == nil && s.TLSConfig == nil {
			s.Logger.Error("ImplicitTLS 开启但未配置 TLS 证书")
			return
		}
		tlsConn := tls.Server(conn, s.tlsServerConfig())
		if err := tlsConn.Handshake(); err != nil {
			s.Logger.Warn("TLS 握手失败", "remote", conn.RemoteAddr().String(), "error", err)
			return
		}
		conn = tlsConn
	}

	sess := &session{
		server:   s,
		conn:     conn,
		reader:   bufio.NewReaderSize(conn, 4096),
		writer:   bufio.NewWriter(conn),
		logger:   s.Logger,
		timeout:  10 * time.Minute,
		remoteIP: remoteIP(conn),
	}
	sess.serve()
}

// remoteIP 提取连接对端 IP(用于 SPF 校验等)。
func remoteIP(conn net.Conn) net.IP {
	if ta, ok := conn.RemoteAddr().(*net.TCPAddr); ok {
		return ta.IP
	}
	return nil
}

// session 维护一次 SMTP 会话状态。
type session struct {
	server   *Server
	conn     net.Conn
	reader   *bufio.Reader
	writer   *bufio.Writer
	logger   *slog.Logger
	timeout  time.Duration
	remoteIP net.IP // 连接对端 IP(SPF 校验用)

	helo          string
	from          string
	fromSize      int64 // MAIL FROM SIZE= 参数声明的邮件大小(0=未声明)
	rcpts         []string
	authenticated bool
	authedUser    string
	greylisted    bool // 本会话已通过灰名单检查(同一会话多个 RCPT 只查一次)
	msgBuf        bytes.Buffer
}

func (s *session) serve() {
	s.reply(220, s.server.Hostname+" MawtEmail SMTP ready")
	for {
		line, err := s.readLine()
		if err != nil {
			return
		}
		if err := s.handleLine(line); err != nil {
			if errors.Is(err, io.EOF) {
				return
			}
			s.logger.Debug("SMTP 命令处理失败", "error", err)
			return
		}
		if s.writer.Buffered() > 0 {
			if err := s.writer.Flush(); err != nil {
				return
			}
		}
	}
}

// readLine 读取一行命令,并处理 SMTP 大小限制。
func (s *session) readLine() (string, error) {
	_ = s.conn.SetReadDeadline(time.Now().Add(s.timeout))
	var buf bytes.Buffer
	for {
		frag, err := s.reader.ReadSlice('\n')
		buf.Write(frag)
		if err == nil {
			return strings.TrimRight(buf.String(), "\r\n"), nil
		}
		if !errors.Is(err, bufio.ErrBufferFull) {
			return "", err
		}
		if buf.Len() > maxLine {
			return "", fmt.Errorf("命令行过长(%d 字节)", buf.Len())
		}
	}
}

// readData 读取 DATA 阶段的邮件内容(以 .\r\n 或 .\n 结束)。
func (s *session) readData() ([]byte, error) {
	_ = s.conn.SetReadDeadline(time.Now().Add(s.timeout))
	s.msgBuf.Reset()

	for {
		line, err := s.reader.ReadString('\n')
		if err != nil {
			// 容错:连接在数据末尾关闭且已有内容时,按正常结束处理;
			// 但需记录警告,避免截断邮件静默投递无从追踪。
			if errors.Is(err, io.EOF) && line != "" && s.msgBuf.Len() > 0 {
				s.logger.Warn("DATA 阶段连接提前关闭,按完整邮件接受",
					"remote", s.conn.RemoteAddr().String(), "received", s.msgBuf.Len())
				return s.msgBuf.Bytes(), nil
			}
			return nil, err
		}
		// 去除行尾换行,识别终止点
		trimmed := strings.TrimRight(line, "\r\n")
		if trimmed == "." {
			break
		}
		// 行首点转义:.. → .
		if strings.HasPrefix(trimmed, "..") {
			trimmed = trimmed[1:]
		}
		if s.msgBuf.Len()+len(trimmed)+2 > MaxMessageSize {
			return nil, errors.New("邮件超过大小上限")
		}
		s.msgBuf.WriteString(trimmed)
		s.msgBuf.WriteString("\r\n")
	}
	return s.msgBuf.Bytes(), nil
}

func (s *session) reply(code int, text string) {
	fmt.Fprintf(s.writer, "%d %s\r\n", code, text)
	_ = s.writer.Flush()
}

func (s *session) replyMulti(code int, lines []string) {
	for i, l := range lines {
		if i < len(lines)-1 {
			fmt.Fprintf(s.writer, "%d-%s\r\n", code, l)
		} else {
			fmt.Fprintf(s.writer, "%d %s\r\n", code, l)
		}
	}
	_ = s.writer.Flush()
}

func (s *session) handleLine(line string) error {
	cmd, arg := splitCommand(line)
	s.logger.Debug("SMTP 命令", "cmd", cmd, "arg", arg)
	switch strings.ToUpper(cmd) {
	case "EHLO", "HELO":
		return s.handleHELO(arg)
	case "AUTH":
		return s.handleAuth(arg)
	case "MAIL":
		return s.handleMail(arg)
	case "RCPT":
		return s.handleRcpt(arg)
	case "DATA":
		return s.handleData()
	case "RSET":
		s.from, s.rcpts = "", nil
		s.fromSize = 0
		s.greylisted = false
		s.reply(250, "OK")
	case "STARTTLS":
		return s.handleSTARTTLS()
	case "NOOP":
		s.reply(250, "OK")
	case "QUIT":
		s.reply(221, s.server.Hostname+" closing connection")
		return io.EOF
	case "VRFY":
		s.reply(252, "Cannot VRFY user, but will accept message")
	default:
		s.reply(500, "Command unrecognized")
	}
	return nil
}

func (s *session) handleHELO(host string) error {
	if host == "" {
		s.reply(501, "Syntax: EHLO hostname")
		return nil
	}
	s.helo = host
	s.from, s.rcpts = "", nil

	lines := []string{s.server.Hostname + " Hello " + host}
	lines = append(lines, "PIPELINING", "8BITMIME")
	if s.server.Auth != nil && s.isTLS() {
		lines = append(lines, "AUTH PLAIN LOGIN")
	}
	lines = append(lines, fmt.Sprintf("SIZE %d", MaxMessageSize))
	if (s.server.TLSCert != nil || s.server.TLSConfig != nil) && !s.isTLS() {
		lines = append(lines, "STARTTLS")
	}
	s.replyMulti(250, lines)
	return nil
}

func (s *session) isTLS() bool {
	_, ok := s.conn.(*tls.Conn)
	return ok
}

// handleSTARTTLS 执行 RFC 3207 STARTTLS:握手成功后重置会话状态。
func (s *session) handleSTARTTLS() error {
	if s.server.TLSCert == nil && s.server.TLSConfig == nil {
		s.reply(454, "TLS not available")
		return nil
	}
	if s.isTLS() {
		s.reply(503, "Already in TLS")
		return nil
	}
	s.reply(220, "Ready to start TLS")
	if err := s.flush(); err != nil {
		return err
	}
	tlsConn := tls.Server(s.conn, s.server.tlsServerConfig())
	if err := tlsConn.Handshake(); err != nil {
		s.logger.Warn("STARTTLS 握手失败", "error", err)
		return err
	}
	s.conn = tlsConn
	s.reader = bufio.NewReaderSize(tlsConn, 4096)
	s.writer = bufio.NewWriter(tlsConn)
	// RFC 3207:握手成功后必须丢弃会话状态,重新 EHLO
	s.helo, s.from, s.rcpts = "", "", nil
	s.fromSize = 0
	s.authenticated, s.authedUser = false, ""
	s.greylisted = false
	return nil
}

func (s *session) handleAuth(arg string) error {
	if s.server.Auth == nil {
		s.reply(502, "AUTH not supported")
		return nil
	}
	if s.authenticated {
		s.reply(503, "Already authenticated")
		return nil
	}
	if !s.isTLS() {
		s.reply(538, "Encryption required for requested authentication mechanism")
		return nil
	}
	// 按 IP 防爆破:锁定中直接拒绝(统一 535 响应,不暴露锁定状态)
	ip := ""
	if s.remoteIP != nil {
		ip = s.remoteIP.String()
	}
	method, rest := splitCommand(arg)
	var username, password string
	var err error

	switch strings.ToUpper(method) {
	case "PLAIN":
		payload := rest
		if payload == "" {
			// 等待客户端发送 base64 凭据
			s.reply(334, "")
			if err := s.flush(); err != nil {
				return err
			}
			payload, err = s.readLine()
			if err != nil {
				return err
			}
		}
		username, password, err = decodePlain(payload)
	case "LOGIN":
		if rest == "" {
			s.reply(334, "VXNlcm5hbWU6") // Username:
			if err := s.flush(); err != nil {
				return err
			}
			rest, err = s.readLine()
			if err != nil {
				return err
			}
		}
		username, err = decodeBase64(rest)
		if err != nil {
			s.reply(501, "Invalid base64")
			return nil
		}
		s.reply(334, "UGFzc3dvcmQ6") // Password:
		if err := s.flush(); err != nil {
			return err
		}
		pwLine, err := s.readLine()
		if err != nil {
			return err
		}
		password, err = decodeBase64(pwLine)
		if err != nil {
			s.reply(501, "Invalid base64")
			return nil
		}
	default:
		s.reply(504, "Unsupported auth mechanism")
		return nil
	}

	if err != nil {
		s.reply(501, "Invalid authentication credentials format")
		return nil
	}
	limitKey := auth.LoginLimitKey(ip, username)
	if s.server.AuthLimiter != nil && !s.server.AuthLimiter.Allow(limitKey, time.Now()) {
		s.logger.Warn("SMTP AUTH 已被锁定,拒绝", "remote", s.conn.RemoteAddr().String())
		s.reply(535, "Authentication credentials invalid")
		return nil
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	ok, err := s.server.Auth(ctx, username, password)
	if err != nil || !ok {
		if s.server.AuthLimiter != nil {
			s.server.AuthLimiter.Failure(limitKey, time.Now())
		}
		s.logger.Warn("SMTP 认证失败", "user", username, "remote", s.conn.RemoteAddr().String())
		s.reply(535, "Authentication credentials invalid")
		return nil
	}
	if s.server.AuthLimiter != nil {
		s.server.AuthLimiter.Success(limitKey)
	}

	s.authenticated = true
	s.authedUser = username
	s.reply(235, "Authentication successful")
	return nil
}

func (s *session) handleMail(arg string) error {
	if s.from != "" {
		s.reply(503, "Sender already specified")
		return nil
	}
	addr, params, err := parseMailParams(arg)
	if err != nil {
		s.reply(501, "Bad sender address syntax")
		return nil
	}
	// SIZE 参数预检:客户端声明的邮件大小超限直接拒绝,避免传输无用数据
	if v, ok := params["SIZE"]; ok {
		if n, perr := strconv.ParseInt(v, 10, 64); perr == nil && n > MaxMessageSize {
			s.reply(552, "Message size exceeds fixed maximum message size")
			return nil
		}
	}
	// 认证会话:校验发件人必须是登录用户本人或其别名(防伪造本域发件人)
	if s.authenticated && s.server.CheckEnvelopeSender != nil && s.authedUser != "" {
		if !s.server.CheckEnvelopeSender(context.Background(), s.authedUser, addr) {
			s.logger.Warn("SMTP 发件人伪造拦截", "user", s.authedUser, "from", addr, "remote", s.conn.RemoteAddr().String())
			s.reply(553, "Sender address not owned by authenticated user")
			return nil
		}
	}
	s.from = addr
	s.fromSize, _ = strconv.ParseInt(params["SIZE"], 10, 64)
	s.rcpts = nil
	s.reply(250, "Sender OK")
	return nil
}

func (s *session) handleRcpt(arg string) error {
	if s.from == "" {
		s.reply(503, "Need MAIL command first")
		return nil
	}
	if s.server.RequireAuth && !s.authenticated {
		s.reply(530, "Authentication required")
		return nil
	}
	addr, params, err := parseMailParams(arg)
	if err != nil {
		s.reply(501, "Bad recipient address syntax")
		return nil
	}
	_ = params // DSN 参数(RET/NOTIFY/ORCPT)宽容接受,不生效(见 parseMailParams 注释)
	// 收件人数上限:防超大信封放大内存/DB 压力
	if len(s.rcpts) >= maxRcpts {
		s.reply(552, "Too many recipients")
		return nil
	}
	// 灰名单:未认证会话 + 首个 RCPT 判定,命中则 450 临时拒绝(发件方会重试)
	if s.server.CheckGreylist != nil && !s.authenticated && !s.greylisted {
		if !s.server.CheckGreylist(context.Background(), s.remoteIP, s.from, addr) {
			s.incRejected("greylist")
			s.reply(450, "4.7.1 Try again later (greylisted)")
			return nil
		}
		s.greylisted = true
	}
	s.rcpts = append(s.rcpts, addr)
	s.reply(250, "Recipient OK")
	return nil
}

func (s *session) handleData() error {
	if s.from == "" || len(s.rcpts) == 0 {
		s.reply(503, "Need MAIL and RCPT commands first")
		return nil
	}
	s.reply(354, "End data with <CR><LF>.<CR><LF>")

	data, err := s.readData()
	if err != nil {
		s.reply(552, "Message size exceeds fixed limit")
		return nil
	}

	// 未认证会话(MX 收信)做 SPF 校验,结果以 Received-SPF 头附在邮件顶部
	if s.server.CheckSPF != nil && !s.authenticated {
		if hdr, hErr := s.receivedSPFHeader(); hErr == nil && hdr != "" {
			data = append([]byte(hdr+"\r\n"), data...)
		} else if hErr != nil {
			s.logger.Warn("SPF 校验失败", "from", s.from, "error", hErr)
		}
	}

	// 未认证会话做 DMARC 校验,结果以 Authentication-Results 头附在邮件顶部
	if s.server.CheckDMARC != nil && !s.authenticated {
		if hdr, hErr := s.receivedDMARCHeader(data); hErr == nil && hdr != "" {
			data = append([]byte(hdr+"\r\n"), data...)
		} else if hErr != nil {
			s.logger.Warn("DMARC 校验失败", "from", s.from, "error", hErr)
		}
	}

	// DMARC reject 策略:SPF/DKIM 均未通过时按策略拒收
	quarantine := false
	if s.server.CheckDMARCPolicy != nil && !s.authenticated {
		if action, pErr := s.server.CheckDMARCPolicy(context.Background(), s.remoteIP, s.from, data); pErr == nil && action == "reject" {
			s.incRejected("dmarc")
			s.logger.Warn("DMARC reject 策略拒收", "from", s.from, "rcpts", s.rcpts)
			s.reply(550, "5.7.1 Message rejected due to DMARC policy")
			s.from, s.rcpts = "", nil
			return nil
		} else if pErr == nil && action == "quarantine" {
			// quarantine 策略:标记后正常投递,由投递管道转入 Spam 文件夹。
			// 头与 Message.Quarantine 双标记:头保留可见记录,判定只看内部字段
			// (外部发件人可伪造同名头,投递管道不再信任邮件头)。
			data = append([]byte("X-Mawt-Spam: yes (dmarc quarantine)\r\n"), data...)
			quarantine = true
		}
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	// 仅未认证会话(MX 收信)携带对端 IP,供投递管道做 DNSBL 等反垃圾判定;
	// 已认证提交(587/465)与 Webmail 发送不触发,避免误伤本人发信
	var clientIP net.IP
	if !s.authenticated {
		clientIP = s.remoteIP
	}
	if err := s.server.Deliver(ctx, &Message{From: s.from, Rcpts: s.rcpts, Data: data, ClientIP: clientIP, Quarantine: quarantine}); err != nil {
		var virusErr *VirusError
		if errors.As(err, &virusErr) {
			s.incRejected("virus")
			s.logger.Warn("邮件被病毒扫描拒收", "from", s.from, "rcpts", s.rcpts, "virus", virusErr.Virus)
			s.reply(550, "5.7.1 Message rejected: virus detected")
			s.from, s.rcpts = "", nil
			return nil
		}
		s.logger.Error("SMTP 投递失败", "from", s.from, "rcpts", s.rcpts, "error", err)
		s.reply(451, "Temporary local error, please try again")
		return nil
	}

	s.logger.Info("SMTP 邮件接收", "from", s.from, "rcpts", s.rcpts, "bytes", len(data))
	if s.server.Metrics != nil {
		s.server.Metrics.Inc("mawt_smtp_messages_received_total", "SMTP 会话接收的邮件总数(含本地与外发)")
	}
	s.from, s.rcpts = "", nil
	s.reply(250, "OK: queued")
	return nil
}

// incRejected 记录 SMTP 拒收计数(灰名单/DMARC 策略/病毒等),reason 为拒绝原因标签。
func (s *session) incRejected(reason string) {
	if s.server.Metrics != nil {
		s.server.Metrics.Inc("mawt_smtp_rejected_total", "SMTP 会话拒收的邮件数(灰名单/DMARC/病毒等)")
		s.server.Metrics.Inc("mawt_smtp_rejected_"+reason+"_total", "SMTP 拒收原因细分: "+reason)
	}
}

// receivedSPFHeader 对 MAIL FROM 域做 SPF 校验,生成 Received-SPF 头值。
// 本地域(本服务器负责的域)跳过校验,避免依赖公网 DNS。
func (s *session) receivedSPFHeader() (string, error) {
	at := strings.LastIndex(s.from, "@")
	if at <= 0 || at >= len(s.from)-1 {
		return "", nil
	}
	domain := strings.ToLower(s.from[at+1:])
	if domain == strings.ToLower(s.server.Hostname) {
		return "", nil
	}
	if s.remoteIP == nil {
		return "", nil
	}
	value, err := s.server.CheckSPF(context.Background(), s.remoteIP, domain)
	if err != nil {
		return "", err
	}
	if value == "" {
		return "", nil
	}
	return "Received-SPF: " + value, nil
}

// receivedDMARCHeader 对发件域做 DMARC 校验,生成 Authentication-Results 头值。
// 本地域跳过校验,避免依赖公网 DNS。
func (s *session) receivedDMARCHeader(data []byte) (string, error) {
	at := strings.LastIndex(s.from, "@")
	if at <= 0 || at >= len(s.from)-1 {
		return "", nil
	}
	domain := strings.ToLower(s.from[at+1:])
	if domain == strings.ToLower(s.server.Hostname) {
		return "", nil
	}
	if s.remoteIP == nil {
		return "", nil
	}
	value, err := s.server.CheckDMARC(context.Background(), s.remoteIP, s.from, data)
	if err != nil {
		return "", err
	}
	if value == "" {
		return "", nil
	}
	return "Authentication-Results: " + s.server.Hostname + "; " + value, nil
}

func (s *session) flush() error {
	return s.writer.Flush()
}

// tlsServerConfig 组装服务端 TLS 配置:TLSConfig(动态证书)优先,否则用固定证书。
func (s *Server) tlsServerConfig() *tls.Config {
	if s.TLSConfig != nil {
		return s.TLSConfig
	}
	return &tls.Config{
		Certificates: []tls.Certificate{*s.TLSCert},
		MinVersion:   tls.VersionTLS12,
	}
}

// splitCommand 拆分命令与参数(参数可能包含空格,如 MAIL FROM:<...>)。
func splitCommand(line string) (string, string) {
	line = strings.TrimSpace(line)
	if idx := strings.IndexAny(line, " "); idx >= 0 {
		return line[:idx], strings.TrimSpace(line[idx+1:])
	}
	return line, ""
}
