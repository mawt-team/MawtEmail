// Package imap 实现 IMAP4rev1 服务端(RFC 3501),供 Outlook/Foxmail 等客户端
// 收发与管理邮件。监听内部端口(默认 52143),认证复用用户密码。
// 支持的扩展:CAPABILITY 包含 UIDPLUS(RFC 4315)、MOVE(RFC 6851)、IDLE(RFC 2177)、
// NAMESPACE(RFC 2342);配置 TLS 证书后支持 STARTTLS(RFC 3501 6.2.1),
// 并可用 ImplicitTLS 模式对外提供 IMAPS 993 隐式 TLS 监听。
package imap

import (
	"bufio"
	"bytes"
	"context"
	"crypto/tls"
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"mime"
	"net"
	"strconv"
	"strings"
	"time"

	"github.com/mawtemail/mawtemail/internal/auth"
	"github.com/mawtemail/mawtemail/internal/domain"
	"github.com/mawtemail/mawtemail/internal/events"
	"github.com/mawtemail/mawtemail/internal/mailparse"
	"github.com/mawtemail/mawtemail/internal/metrics"
	"github.com/mawtemail/mawtemail/internal/storage"
	"github.com/mawtemail/mawtemail/internal/store"
)

// maxLine 限制单行命令长度,防恶意超长行耗尽内存。
const maxLine = 64 * 1024

// maxLiteralBytes 是 APPEND/其他 literal 数据的最大字节数,
// 与 SMTP MaxMessageSize 对齐,防恶意声明超大 literal 耗尽内存。
const maxLiteralBytes = 25 << 20

// idleTimeout 是 IDLE 最长持续时间(RFC 2177 建议 29 分钟),超时断开连接。
const idleTimeout = 29 * time.Minute

// idlePollInterval 是 IDLE 期间探测客户端输入(DONE)的轮询间隔。
const idlePollInterval = 500 * time.Millisecond

// readIdle 是普通连接的最长读等待,超时断开。
const readIdle = 30 * time.Minute

// maxConns 是单监听器的最大并发连接数,超出即拒绝新连接(防 FD/goroutine 耗尽,与 SMTP 一致)。
const maxConns = 256

// Server 是 IMAP 服务。
type Server struct {
	Addr        string
	Store       *store.Store
	Storage     *storage.Storage
	Bus         *events.Bus // 新邮件通知(IDLE 用),可为 nil
	Logger      *slog.Logger
	Metrics     *metrics.Registry // 非空时记录登录量指标
	Auth        func(ctx context.Context, username, password string) (bool, error)
	TLSCert     *tls.Certificate // 非空时启用 STARTTLS(RFC 3501 6.2.1)
	TLSConfig   *tls.Config      // 非空时优先使用(支持 GetCertificate 动态证书,如 ACME)
	ImplicitTLS bool             // 为 true 时连接建立后直接进行 TLS 握手(993 IMAPS)
	AuthLimiter *auth.LoginLimiter

	connSem chan struct{} // 并发连接数信号量,ListenAndServe 时初始化
}

// ListenAndServe 监听并服务 IMAP 连接,直到 ctx 取消。
func (s *Server) ListenAndServe(ctx context.Context) error {
	ln, err := net.Listen("tcp", s.Addr)
	if err != nil {
		return err
	}
	go func() {
		<-ctx.Done()
		_ = ln.Close()
	}()
	s.Logger.Info("IMAP 服务启动", "addr", s.Addr)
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
			s.Logger.Warn("IMAP 连接数达上限,拒绝新连接", "remote", conn.RemoteAddr().String())
			_ = conn.Close()
			continue
		}
		go func(c net.Conn) {
			defer func() { <-s.connSem }()
			s.serve(ctx, c)
		}(conn)
	}
}

// msgState 是会话期间一封邮件的状态。
type msgState struct {
	m       store.MailMessage
	deleted bool // 会话内 \Deleted 标记,EXPUNGE/CLOSE 提交
}

// mboxState 是 SELECT 后的信箱快照。
type mboxState struct {
	folder      string // 小写数据库文件夹名(inbox/sent/...)
	readOnly    bool
	uidValidity int64
	uidNext     int64
	msgs        []*msgState
	trees       map[int64]*mimePart // MIME 解析树缓存(懒加载)
}

// session 是一次 IMAP 连接的处理状态。
type session struct {
	srv        *Server
	ctx        context.Context
	conn       net.Conn
	r          *bufio.Reader
	w          *bufio.Writer
	userID     int64
	domainName string
	localPart  string
	authed     bool
	mbox       *mboxState
	evCh       chan events.Event // 新邮件通知(IDLE 用),认证后订阅
}

func (s *Server) serve(ctx context.Context, conn net.Conn) {
	defer conn.Close()

	// IMAPS 隐式 TLS:连接建立后立即握手
	if s.ImplicitTLS {
		if s.TLSCert == nil && s.TLSConfig == nil {
			s.Logger.Error("ImplicitTLS 开启但未配置 TLS 证书")
			return
		}
		tlsConn := tls.Server(conn, s.tlsConfig())
		if err := tlsConn.Handshake(); err != nil {
			s.Logger.Warn("TLS 握手失败", "remote", conn.RemoteAddr().String(), "error", err)
			return
		}
		conn = tlsConn
	}

	ses := &session{
		srv:  s,
		ctx:  ctx,
		conn: conn,
		r:    bufio.NewReaderSize(conn, maxLine),
		w:    bufio.NewWriterSize(conn, 16*1024),
	}
	defer ses.closeEvents()

	ses.reply("* OK MawtEmail IMAP4rev1 server ready")
	for {
		// 读、写共用超时:防止慢读客户端让 FETCH 大响应永久阻塞写缓冲
		_ = conn.SetDeadline(time.Now().Add(readIdle))
		line, err := ses.readLine()
		if err != nil {
			return
		}
		line = strings.TrimRight(line, "\r\n")
		if line == "" {
			continue
		}
		// 命令格式:<tag> <COMMAND> [args]
		sp := strings.IndexByte(line, ' ')
		if sp < 0 {
			ses.bad("", "无法识别的命令: "+line)
			continue
		}
		tag, rest := line[:sp], strings.TrimSpace(line[sp+1:])
		sp = strings.IndexByte(rest, ' ')
		cmd := rest
		arg := ""
		if sp >= 0 {
			cmd, arg = rest[:sp], strings.TrimSpace(rest[sp+1:])
		}
		if !ses.dispatch(tag, strings.ToUpper(cmd), arg) {
			return // LOGOUT / 致命错误,关闭连接
		}
	}
}

// dispatch 处理一条命令;返回 false 表示应断开连接。
func (ses *session) dispatch(tag, cmd, arg string) bool {
	// 未认证阶段只允许这些命令
	if !ses.authed {
		switch cmd {
		case "CAPABILITY":
			ses.capability(tag)
		case "LOGIN":
			ses.login(tag, arg)
		case "AUTHENTICATE":
			ses.authenticate(tag, arg)
		case "STARTTLS":
			if !ses.startTLS(tag) {
				return false // 握手失败,断开连接
			}
		case "NOOP":
			ses.ok(tag, "NOOP completed")
		case "LOGOUT":
			ses.reply("* BYE MawtEmail IMAP server logging out")
			ses.ok(tag, "LOGOUT completed")
			return false
		default:
			ses.bad(tag, "尚未认证")
		}
		return true
	}

	switch cmd {
	case "CAPABILITY":
		ses.capability(tag)
	case "NOOP":
		ses.ok(tag, "NOOP completed")
	case "LOGOUT":
		ses.reply("* BYE MawtEmail IMAP server logging out")
		ses.ok(tag, "LOGOUT completed")
		return false
	case "SELECT", "EXAMINE":
		ses.selectMailbox(tag, arg, cmd)
	case "LIST", "LSUB":
		ses.listMailboxes(tag, arg, cmd == "LSUB")
	case "STATUS":
		ses.statusMailbox(tag, arg)
	case "CREATE":
		ses.createMailbox(tag, arg)
	case "DELETE":
		ses.deleteMailbox(tag, arg)
	case "RENAME":
		ses.renameMailbox(tag, arg)
	case "SUBSCRIBE", "UNSUBSCRIBE":
		ses.subscribe(tag, cmd, arg)
	case "NAMESPACE":
		ses.reply(`* NAMESPACE (("" "/")) NIL NIL`)
		ses.ok(tag, "NAMESPACE completed")
	case "ID":
		ses.reply("* ID NIL")
		ses.ok(tag, "ID completed")
	case "FETCH":
		ses.fetch(tag, arg, false)
	case "UID":
		ses.uidCmd(tag, arg)
	case "STORE":
		ses.store(tag, arg, false)
	case "SEARCH":
		ses.search(tag, arg, false)
	case "COPY", "MOVE":
		ses.copyMove(tag, arg, cmd, false)
	case "EXPUNGE":
		ses.expunge(tag, false, "")
	case "CLOSE":
		ses.closeMailbox(tag)
	case "APPEND":
		ses.append(tag, arg)
	case "IDLE":
		ses.idle(tag)
	case "CHECK":
		ses.ok(tag, "CHECK completed")
	default:
		ses.bad(tag, "未知命令: "+cmd)
	}
	return true
}

// ---------------------------------------------------------------------------
// 基础读写
// ---------------------------------------------------------------------------

// reply 写一行响应(自动补 CRLF)并刷新。
func (ses *session) reply(line string) {
	_, _ = ses.w.WriteString(line + "\r\n")
	_ = ses.w.Flush()
}

// writeRaw 写原始字节(不补换行)并刷新,用于 literal 响应。
func (ses *session) writeRaw(data []byte) {
	_, _ = ses.w.Write(data)
	_ = ses.w.Flush()
}

func (ses *session) ok(tag, msg string) {
	ses.reply(tag + " OK " + msg)
}

func (ses *session) no(tag, msg string) {
	ses.reply(tag + " NO " + msg)
}

func (ses *session) bad(tag, msg string) {
	ses.reply(tag + " BAD " + msg)
}

// readLine 读一行,超长返回错误并断开。
func (ses *session) readLine() (string, error) {
	var buf bytes.Buffer
	for {
		frag, err := ses.r.ReadSlice('\n')
		buf.Write(frag)
		if err == nil {
			return buf.String(), nil
		}
		if !errors.Is(err, bufio.ErrBufferFull) {
			return "", err
		}
		if buf.Len() > maxLine {
			ses.reply("* BYE 命令行过长")
			return "", errors.New("命令行过长")
		}
	}
}

// readLiteral 读取 literal 数据:<n> 字节后跟 CRLF。
// n 由调用方先校验(不得为负且不超 maxLiteralBytes),这里再防御一次防 panic。
func (ses *session) readLiteral(n int) ([]byte, error) {
	if n < 0 || n > maxLiteralBytes {
		return nil, errors.New("literal 大小超出上限")
	}
	data := make([]byte, n)
	if _, err := readFull(ses.r, data); err != nil {
		return nil, err
	}
	// 消费结尾 CRLF
	crlf := make([]byte, 2)
	if _, err := readFull(ses.r, crlf); err != nil {
		return nil, err
	}
	return data, nil
}

// readFull 从 Reader 读满 n 字节。
func readFull(r *bufio.Reader, buf []byte) (int, error) {
	n := 0
	for n < len(buf) {
		m, err := r.Read(buf[n:])
		n += m
		if err != nil {
			return n, err
		}
	}
	return n, nil
}

// closeEvents 释放事件订阅。
func (ses *session) closeEvents() {
	if ses.evCh != nil {
		ses.srv.Bus.Unsubscribe(ses.userID, ses.evCh)
	}
}

// ---------------------------------------------------------------------------
// 认证
// ---------------------------------------------------------------------------

func (ses *session) login(tag, arg string) {
	if !ses.isTLS() {
		ses.no(tag, "TLS required before authentication")
		return
	}
	// 参数:<user> <password>(可能带引号)
	user, pass, err := parseQuotedPair(arg)
	if err != nil || user == "" || pass == "" {
		ses.bad(tag, "LOGIN 参数格式错误")
		return
	}
	ses.authenticateCredentials(tag, user, pass)
}

// authenticate 处理 AUTHENTICATE PLAIN(仅支持 PLAIN)。
func (ses *session) authenticate(tag, mech string) {
	if !ses.isTLS() {
		ses.no(tag, "TLS required before authentication")
		return
	}
	if !strings.EqualFold(mech, "PLAIN") {
		ses.no(tag, "不支持的认证机制: "+mech)
		return
	}
	ses.reply("+ 请提供 base64 凭据")
	line, err := ses.readLine()
	if err != nil {
		return
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(line))
	if err != nil {
		ses.bad(tag, "base64 解码失败")
		return
	}
	// 格式:authzid \0 authcid \0 passwd
	parts := strings.Split(string(raw), "\x00")
	if len(parts) != 3 {
		ses.bad(tag, "PLAIN 格式错误")
		return
	}
	ses.authenticateCredentials(tag, parts[1], parts[2])
}

// authenticateCredentials 校验用户名/密码并建立会话。
func (ses *session) authenticateCredentials(tag, user, pass string) {
	account := strings.ToLower(strings.TrimSpace(user))
	key := auth.LoginLimitKey(imapRemoteHost(ses.conn), account)
	if ses.srv.AuthLimiter != nil && !ses.srv.AuthLimiter.Allow(key, time.Now()) {
		ses.no(tag, "用户名或密码错误")
		return
	}
	u, dn, err := ses.srv.Store.GetUserByEmail(ses.ctx, account)
	if err != nil || !u.IsActive {
		if ses.srv.AuthLimiter != nil {
			ses.srv.AuthLimiter.Failure(key, time.Now())
		}
		ses.no(tag, "用户名或密码错误")
		return
	}
	ok, verr := ses.srv.Auth(ses.ctx, u.Email(dn), pass)
	if verr != nil || !ok {
		if ses.srv.AuthLimiter != nil {
			ses.srv.AuthLimiter.Failure(key, time.Now())
		}
		ses.no(tag, "用户名或密码错误")
		return
	}
	if ses.srv.AuthLimiter != nil {
		ses.srv.AuthLimiter.Success(key)
	}
	// 检查用户是否已开启 IMAP 客户端访问
	if prefs, perr := ses.srv.Store.GetUserPrefs(ses.ctx, u.ID); perr == nil && !prefs.ImapEnabled {
		ses.no(tag, "IMAP 访问未开启，请登录 Webmail 在设置中开启")
		return
	}
	ses.userID, ses.domainName, ses.localPart = u.ID, dn, u.LocalPart
	ses.authed = true
	if ses.srv.Metrics != nil {
		ses.srv.Metrics.Inc("mawt_imap_login_total", "IMAP 登录成功次数")
	}
	if ses.srv.Bus != nil {
		ses.evCh = ses.srv.Bus.Subscribe(u.ID)
	}
	ses.ok(tag, "LOGIN completed")
}

// parseQuotedPair 解析两个参数:引号串或裸串,返回去引号后的值。
func parseQuotedPair(arg string) (string, string, error) {
	args, err := splitArgs(arg)
	if err != nil || len(args) != 2 {
		return "", "", errors.New("参数数量错误")
	}
	return args[0], args[1], nil
}

// splitArgs 按空白切分参数,支持双引号字符串(可含空格与转义)。
func splitArgs(arg string) ([]string, error) {
	var out []string
	i := 0
	for i < len(arg) {
		for i < len(arg) && (arg[i] == ' ' || arg[i] == '\t') {
			i++
		}
		if i >= len(arg) {
			break
		}
		if arg[i] == '"' {
			var sb strings.Builder
			i++
			for {
				if i >= len(arg) {
					return nil, errors.New("未闭合的引号")
				}
				c := arg[i]
				if c == '\\' && i+1 < len(arg) {
					sb.WriteByte(arg[i+1])
					i += 2
					continue
				}
				if c == '"' {
					i++
					break
				}
				sb.WriteByte(c)
				i++
			}
			out = append(out, sb.String())
		} else {
			j := i
			for j < len(arg) && arg[j] != ' ' && arg[j] != '\t' {
				j++
			}
			out = append(out, arg[i:j])
			i = j
		}
	}
	return out, nil
}

// capabilityList 返回当前会话可用的能力列表(TLS 生效后不再通告 STARTTLS)。
func (ses *session) capabilityList() []string {
	caps := []string{"IMAP4rev1", "UIDPLUS", "MOVE", "IDLE", "NAMESPACE"}
	if !ses.isTLS() {
		caps = append(caps, "LOGINDISABLED")
	}
	if (ses.srv.TLSCert != nil || ses.srv.TLSConfig != nil) && !ses.isTLS() {
		caps = append(caps, "STARTTLS")
	}
	return caps
}

func imapRemoteHost(conn net.Conn) string {
	host, _, err := net.SplitHostPort(conn.RemoteAddr().String())
	if err == nil {
		return host
	}
	return conn.RemoteAddr().String()
}

func (ses *session) capability(tag string) {
	// 认证后能力可能变化(如 STARTTLS 不再可用),同样返回当前列表
	ses.reply("* CAPABILITY " + strings.Join(ses.capabilityList(), " "))
	ses.ok(tag, "CAPABILITY completed")
}

// isTLS 判断当前连接是否已启用 TLS。
func (ses *session) isTLS() bool {
	_, ok := ses.conn.(*tls.Conn)
	return ok
}

// tlsConfig 组装服务端 TLS 配置:TLSConfig(动态证书)优先,否则用固定证书。
func (s *Server) tlsConfig() *tls.Config {
	if s.TLSConfig != nil {
		return s.TLSConfig
	}
	return &tls.Config{
		Certificates: []tls.Certificate{*s.TLSCert},
		MinVersion:   tls.VersionTLS12,
	}
}

// startTLS 处理 STARTTLS(RFC 3501 6.2.1):握手成功后丢弃全部会话状态,
// 客户端必须重新认证;返回 false 表示应断开连接。
func (ses *session) startTLS(tag string) bool {
	if ses.srv.TLSCert == nil && ses.srv.TLSConfig == nil {
		ses.bad(tag, "TLS 不可用")
		return true
	}
	if ses.isTLS() {
		ses.bad(tag, "已处于 TLS 连接中")
		return true
	}
	// RFC 3501:先回 OK,随后立即开始 TLS 握手
	ses.ok(tag, "Begin TLS negotiation now")
	tlsConn := tls.Server(ses.conn, ses.srv.tlsConfig())
	if err := tlsConn.Handshake(); err != nil {
		ses.srv.Logger.Warn("STARTTLS 握手失败", "remote", ses.conn.RemoteAddr().String(), "error", err)
		ses.reply("* BYE TLS 握手失败")
		return false
	}
	ses.conn = tlsConn
	ses.r = bufio.NewReaderSize(tlsConn, maxLine)
	ses.w = bufio.NewWriterSize(tlsConn, 16*1024)
	// 握手成功后必须丢弃会话状态,回到未认证阶段
	ses.closeEvents()
	ses.evCh = nil
	ses.userID, ses.domainName, ses.localPart = 0, "", ""
	ses.authed = false
	ses.mbox = nil
	return true
}

// ---------------------------------------------------------------------------
// 信箱命令
// ---------------------------------------------------------------------------

// folderName 把数据库文件夹名转为 IMAP 显示名。
func folderName(db string) string {
	switch db {
	case "inbox":
		return "INBOX"
	case "sent":
		return "Sent"
	case "trash":
		return "Trash"
	case "drafts":
		return "Drafts"
	case "spam":
		return "Spam"
	case "archive":
		return "Archive"
	}
	return db
}

// dbFolder 把 IMAP 文件夹名规范化为小写数据库名。
func dbFolder(name string) string {
	return strings.ToLower(strings.TrimSpace(name))
}

// maildirFolder 返回文件夹对应的 Maildir 目录名(inbox 邮件实际放 new/cur)。
func maildirFolder(db string) string {
	switch db {
	case "sent":
		return "Sent"
	case "trash":
		return "Trash"
	case "drafts":
		return "Drafts"
	case "spam":
		return "Spam"
	case "archive":
		return "Archive"
	}
	return "cur"
}

// folderAttrs 返回文件夹的 LIST 属性(RFC 6154 SPECIAL-USE)。
func folderAttrs(db string) string {
	switch db {
	case "inbox":
		return `(\Inbox \HasNoChildren)`
	case "sent":
		return `(\Sent \HasNoChildren)`
	case "trash":
		return `(\Trash \HasNoChildren)`
	case "drafts":
		return `(\Drafts \HasNoChildren)`
	case "archive":
		return `(\Archive \HasNoChildren)`
	}
	return `(\HasNoChildren)`
}

// validMailboxName 校验 IMAP 文件夹名(与 Maildir 目录白名单一致)。
func validMailboxName(name string) bool {
	if name == "" || len(name) > 32 {
		return false
	}
	for _, c := range name {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' ||
			c >= '0' && c <= '9' || c == '_' || c == '-') {
			return false
		}
	}
	return true
}

// isBuiltinFolder 判断是否为内置文件夹(inbox/sent/trash/drafts/archive/spam)。
// 内置文件夹由系统管理,不允许通过 IMAP CREATE/DELETE/RENAME 操作,避免误删数据或与投递管道冲突。
func isBuiltinFolder(db string) bool {
	switch db {
	case "inbox", "sent", "trash", "drafts", "archive", "spam":
		return true
	}
	return false
}

// selectMailbox 处理 SELECT/EXAMINE。
func (ses *session) selectMailbox(tag, arg string, cmd string) {
	readOnly := cmd == "EXAMINE"
	folder := dbFolder(arg)
	if folder == "" || !validMailboxName(folder) {
		ses.bad(tag, "非法的文件夹名: "+arg)
		return
	}
	exists, err := ses.srv.Store.MailboxExists(ses.ctx, ses.userID, folder)
	if err != nil {
		ses.no(tag, "查询文件夹失败")
		return
	}
	if !exists {
		ses.no(tag, "文件夹不存在: "+arg)
		return
	}
	msgs, err := ses.srv.Store.ListMailboxMails(ses.ctx, ses.userID, folder)
	if err != nil {
		ses.no(tag, "加载邮件失败")
		return
	}
	uv, err := ses.srv.Store.EnsureUIDValidity(ses.ctx, ses.userID, folder)
	if err != nil {
		ses.no(tag, "初始化文件夹失败")
		return
	}
	uidNext, err := ses.srv.Store.MailboxUIDNext(ses.ctx, ses.userID)
	if err != nil {
		ses.no(tag, "查询 UID 失败")
		return
	}

	mbox := &mboxState{
		folder:      folder,
		readOnly:    readOnly,
		uidValidity: uv,
		uidNext:     uidNext,
		trees:       make(map[int64]*mimePart),
	}
	for i := range msgs {
		mbox.msgs = append(mbox.msgs, &msgState{m: msgs[i]})
	}

	ses.reply("* FLAGS (\\Answered \\Flagged \\Deleted \\Seen \\Draft)")
	ses.reply(fmt.Sprintf("* %d EXISTS", len(mbox.msgs)))
	ses.reply("* 0 RECENT")
	for i, ms := range mbox.msgs {
		if !ms.m.IsRead {
			ses.reply(fmt.Sprintf("* OK [UNSEEN %d] 第一封未读邮件", i+1))
			break
		}
	}
	ses.reply(fmt.Sprintf("* OK [UIDVALIDITY %d] UID 有效性标记", mbox.uidValidity))
	ses.reply(fmt.Sprintf("* OK [UIDNEXT %d] 预测的下一个 UID", mbox.uidNext))
	ses.reply("* OK [PERMANENTFLAGS (\\Seen \\Flagged \\Deleted \\*)] 可持久化的标志")
	ses.mbox = mbox
	mode := "READ-WRITE"
	if readOnly {
		mode = "READ-ONLY"
	}
	ses.ok(tag, "["+mode+"] "+cmd+" completed")
}

// subscribe 处理 SUBSCRIBE/UNSUBSCRIBE(RFC 3501 6.3.8/6.3.9):
// 订阅持久化到 imap_subscriptions 表,LSUB 只列出订阅的文件夹。
func (ses *session) subscribe(tag, cmd, arg string) {
	args, err := splitArgs(arg)
	if err != nil || len(args) != 1 || args[0] == "" {
		ses.bad(tag, cmd+" 参数格式错误")
		return
	}
	folder := dbFolder(args[0])
	if !validMailboxName(folder) {
		ses.bad(tag, "非法的文件夹名: "+args[0])
		return
	}
	exists, err := ses.srv.Store.MailboxExists(ses.ctx, ses.userID, folder)
	if err != nil || !exists {
		ses.no(tag, "文件夹不存在: "+folderName(folder))
		return
	}
	if cmd == "SUBSCRIBE" {
		if err := ses.srv.Store.SubscribeMailbox(ses.ctx, ses.userID, ses.userID, folder); err != nil {
			ses.no(tag, "订阅失败")
			return
		}
	} else {
		if err := ses.srv.Store.UnsubscribeMailbox(ses.ctx, ses.userID, ses.userID, folder); err != nil {
			ses.no(tag, "取消订阅失败")
			return
		}
	}
	ses.ok(tag, cmd+" completed")
}

// listMailboxes 处理 LIST/LSUB(参考模式支持 "" 与通配 % / *)。
func (ses *session) listMailboxes(tag, arg string, lsub bool) {
	args, err := splitArgs(arg)
	if err != nil || len(args) < 2 {
		ses.bad(tag, "LIST 参数格式错误")
		return
	}
	pattern := args[1]

	folders := []string{"inbox", "sent", "trash", "drafts", "spam", "archive"}
	extras, err := ses.srv.Store.ListImapMailboxes(ses.ctx, ses.userID)
	if err != nil {
		ses.no(tag, "查询文件夹失败")
		return
	}
	// 排除已登记的内置文件夹(如 SELECT 时自动登记的 INBOX),避免重复列出
	for _, f := range extras {
		switch f {
		case "inbox", "sent", "trash", "drafts", "spam", "archive":
			continue
		}
		folders = append(folders, f)
	}

	// LSUB 需要订阅集合:加载用户订阅的文件夹(未订阅任何时返回空列表,而非全部)
	subscribed := map[string]bool{}
	if lsub {
		subs, serr := ses.srv.Store.ListSubscriptions(ses.ctx, ses.userID)
		if serr != nil {
			ses.no(tag, "查询订阅失败")
			return
		}
		for _, f := range subs {
			subscribed[f] = true
		}
	}

	for _, f := range folders {
		if !wildcardMatch(pattern, f) {
			continue
		}
		if lsub {
			// LSUB 只列出用户订阅过的文件夹(未订阅任何时返回空列表,而非全部)
			if !subscribed[f] {
				continue
			}
		}
		ses.reply(fmt.Sprintf(`* %s %s "%s" "%s"`, cmdListName(lsub), "/", "", folderName(f)))
	}
	ses.ok(tag, cmdListName(lsub)+" completed")
}

// cmdListName 返回 LIST 或 LSUB 命令名(响应文案用)。
func cmdListName(lsub bool) string {
	if lsub {
		return "LSUB"
	}
	return "LIST"
}

// wildcardMatch 判断文件夹名是否匹配 IMAP 通配模式(* 与 % 均视为任意串)。
func wildcardMatch(pattern, name string) bool {
	if pattern == "*" || pattern == "%" {
		return true
	}
	// 简单 glob:把 % 与 * 转为通配,按小写匹配
	parts := strings.Split(pattern, "*")
	if len(parts) == 1 {
		parts = strings.Split(pattern, "%")
	}
	// 处理混合通配:递归匹配
	return globMatch(pattern, name)
}

// globMatch 递归通配匹配(支持 * 与 %)。
func globMatch(pattern, name string) bool {
	if pattern == "" {
		return name == ""
	}
	switch pattern[0] {
	case '*', '%':
		for i := 0; i <= len(name); i++ {
			if globMatch(pattern[1:], name[i:]) {
				return true
			}
		}
		return false
	default:
		if name == "" {
			return false
		}
		if pattern[0] != name[0] {
			return false
		}
		return globMatch(pattern[1:], name[1:])
	}
}

// statusMailbox 处理 STATUS folder (items)。
func (ses *session) statusMailbox(tag, arg string) {
	sp := strings.IndexAny(arg, " \t")
	if sp < 0 {
		ses.bad(tag, "STATUS 参数格式错误")
		return
	}
	folder := dbFolder(arg[:sp])
	itemsArg := strings.TrimSpace(arg[sp+1:])
	itemsArg = strings.Trim(itemsArg, "() \t")
	if !validMailboxName(folder) {
		ses.bad(tag, "非法的文件夹名")
		return
	}
	exists, err := ses.srv.Store.MailboxExists(ses.ctx, ses.userID, folder)
	if err != nil || !exists {
		ses.no(tag, "文件夹不存在: "+folderName(folder))
		return
	}
	msgs, err := ses.srv.Store.ListMailboxMails(ses.ctx, ses.userID, folder)
	if err != nil {
		ses.no(tag, "加载邮件失败")
		return
	}
	uv, err := ses.srv.Store.EnsureUIDValidity(ses.ctx, ses.userID, folder)
	if err != nil {
		ses.no(tag, "初始化文件夹失败")
		return
	}
	uidNext, err := ses.srv.Store.MailboxUIDNext(ses.ctx, ses.userID)
	if err != nil {
		ses.no(tag, "查询 UID 失败")
		return
	}

	var parts []string
	for _, it := range strings.Split(strings.ToUpper(itemsArg), " ") {
		it = strings.Trim(it, "() \t")
		switch it {
		case "MESSAGES":
			parts = append(parts, fmt.Sprintf("MESSAGES %d", len(msgs)))
		case "RECENT":
			parts = append(parts, "RECENT 0")
		case "UIDNEXT":
			parts = append(parts, fmt.Sprintf("UIDNEXT %d", uidNext))
		case "UIDVALIDITY":
			parts = append(parts, fmt.Sprintf("UIDVALIDITY %d", uv))
		case "UNSEEN":
			n := 0
			for _, m := range msgs {
				if !m.IsRead {
					n++
				}
			}
			parts = append(parts, fmt.Sprintf("UNSEEN %d", n))
		}
	}
	ses.reply(fmt.Sprintf("* STATUS %s (%s)", folderName(folder), strings.Join(parts, " ")))
	ses.ok(tag, "STATUS completed")
}

// createMailbox 处理 CREATE。
func (ses *session) createMailbox(tag, arg string) {
	folder := dbFolder(arg)
	switch {
	case !validMailboxName(folder):
		ses.bad(tag, "非法的文件夹名: "+arg)
		return
	case folder == "inbox":
		ses.no(tag, "不能创建 INBOX")
		return
	case isBuiltinFolder(folder):
		ses.no(tag, "文件夹已存在: "+arg)
		return
	}
	exists, err := ses.srv.Store.MailboxExists(ses.ctx, ses.userID, folder)
	if err != nil {
		ses.no(tag, "查询文件夹失败")
		return
	}
	if exists {
		ses.no(tag, "文件夹已存在: "+arg)
		return
	}
	if _, err := ses.srv.Store.CreateImapMailbox(ses.ctx, ses.userID, folder); err != nil {
		ses.no(tag, "创建文件夹失败")
		return
	}
	ses.ok(tag, "CREATE completed")
}

// deleteMailbox 处理 DELETE(仅允许删除自定义文件夹,内置文件夹受保护)。
func (ses *session) deleteMailbox(tag, arg string) {
	folder := dbFolder(arg)
	if !validMailboxName(folder) {
		ses.bad(tag, "非法的文件夹名: "+arg)
		return
	}
	if isBuiltinFolder(folder) {
		ses.no(tag, "内置文件夹不可删除")
		return
	}
	exists, err := ses.srv.Store.MailboxExists(ses.ctx, ses.userID, folder)
	if err != nil {
		ses.no(tag, "查询文件夹失败")
		return
	}
	if !exists {
		ses.no(tag, "文件夹不存在: "+arg)
		return
	}
	if err := ses.deleteFolder(folder); err != nil {
		ses.no(tag, "删除文件夹失败")
		return
	}
	if ses.mbox != nil && ses.mbox.folder == folder {
		ses.reply("* OK 当前文件夹已被删除,会话关闭")
		ses.mbox = nil
	}
	ses.ok(tag, "DELETE completed")
}

// deleteFolder 删除文件夹:先删邮件(文件+索引+配额),再注销登记。
func (ses *session) deleteFolder(folder string) error {
	msgs, err := ses.srv.Store.ListMailboxMails(ses.ctx, ses.userID, folder)
	if err != nil {
		return err
	}
	for _, m := range msgs {
		if err := ses.srv.Store.DeleteMail(ses.ctx, ses.userID, ses.userID, m.ID); err != nil {
			return err
		}
		_ = ses.srv.Storage.DeleteMessage(ses.domainName, ses.localPart, m.MaildirRel)
		_ = ses.srv.Store.AdjustUsedBytes(ses.ctx, ses.userID, ses.userID, -m.SizeBytes)
	}
	return ses.srv.Store.DeleteImapMailbox(ses.ctx, ses.userID, ses.userID, folder)
}

// renameMailbox 处理 RENAME。
func (ses *session) renameMailbox(tag, arg string) {
	args, err := splitArgs(arg)
	if err != nil || len(args) != 2 {
		ses.bad(tag, "RENAME 参数格式错误")
		return
	}
	from, to := dbFolder(args[0]), dbFolder(args[1])
	if isBuiltinFolder(from) {
		ses.no(tag, "内置文件夹不可重命名")
		return
	}
	if !validMailboxName(to) {
		ses.bad(tag, "非法的文件夹名: "+args[1])
		return
	}
	exists, err := ses.srv.Store.MailboxExists(ses.ctx, ses.userID, from)
	if err != nil {
		ses.no(tag, "查询文件夹失败")
		return
	}
	if !exists {
		ses.no(tag, "文件夹不存在: "+args[0])
		return
	}
	if targetExists, _ := ses.srv.Store.MailboxExists(ses.ctx, ses.userID, to); targetExists {
		ses.no(tag, "目标文件夹已存在: "+args[1])
		return
	}
	if err := ses.srv.Store.RenameImapMailbox(ses.ctx, ses.userID, ses.userID, from, to); err != nil {
		ses.no(tag, "重命名文件夹失败")
		return
	}
	// 若当前选中的正是被重命名的文件夹,关闭会话状态
	if ses.mbox != nil && ses.mbox.folder == from {
		ses.reply("* OK 当前文件夹已被重命名,会话关闭")
		ses.mbox = nil
	}
	ses.ok(tag, "RENAME completed")
}

// ---------------------------------------------------------------------------
// APPEND / COPY / MOVE
// ---------------------------------------------------------------------------

// append 处理 APPEND folder [(flags)] [date-time] {size} literal。
func (ses *session) append(tag, arg string) {
	// 从参数末尾提取 literal 大小 {n}
	lb := strings.LastIndex(arg, "{")
	if lb < 0 {
		ses.bad(tag, "APPEND 缺少 literal 大小")
		return
	}
	sizeStr := strings.TrimSuffix(arg[lb+1:], "}")
	literalPlus := strings.HasSuffix(sizeStr, "+") // LITERAL+:客户端不等待继续响应
	if literalPlus {
		sizeStr = strings.TrimSuffix(sizeStr, "+")
	}
	size, err := strconv.Atoi(sizeStr)
	if err != nil || size < 0 {
		ses.bad(tag, "APPEND literal 大小非法")
		return
	}
	if size > maxLiteralBytes {
		ses.bad(tag, fmt.Sprintf("APPEND 邮件超过大小上限 %d 字节", maxLiteralBytes))
		return
	}
	head := strings.TrimSpace(arg[:lb])

	var folder string
	var flags []string
	var appendTime time.Time
	if head != "" {
		args, err := splitArgs(head)
		if err != nil || len(args) < 1 {
			ses.bad(tag, "APPEND 参数格式错误")
			return
		}
		folder = dbFolder(args[0])
		for _, a := range args[1:] {
			if strings.HasPrefix(a, "(") && strings.HasSuffix(a, ")") {
				flags = append(flags, strings.Fields(strings.Trim(a, "()"))...)
			} else if t, err := parseDateTime(a); err == nil {
				appendTime = t
			}
		}
	} else {
		ses.bad(tag, "APPEND 缺少文件夹名")
		return
	}

	if !validMailboxName(folder) {
		ses.bad(tag, "非法的文件夹名")
		return
	}
	exists, err := ses.srv.Store.MailboxExists(ses.ctx, ses.userID, folder)
	if err != nil {
		ses.no(tag, "查询文件夹失败")
		return
	}
	if !exists {
		ses.no(tag, "文件夹不存在: "+folderName(folder))
		return
	}

	// 通知客户端可以发送 literal 数据(RFC 3501 6.3.11)
	if !literalPlus {
		ses.reply("+ 准备接收数据")
	}
	// 读取 literal 数据
	data, err := ses.readLiteral(size)
	if err != nil {
		return
	}

	// 邮件封数上限检查(账户级优先)
	if user, uErr := ses.srv.Store.GetUserByID(ses.ctx, ses.userID); uErr == nil {
		if user.MaxMails != nil && *user.MaxMails > 0 {
			cnt, _ := ses.srv.Store.CountMailsByUser(ses.ctx, ses.userID)
			if cnt >= *user.MaxMails {
				ses.no(tag, fmt.Sprintf("邮件封数已达上限 %d", *user.MaxMails))
				return
			}
		}
	}

	res, err := ses.saveMessage(folder, data, appendTime)
	if err != nil {
		ses.no(tag, "保存邮件失败")
		return
	}
	// 应用请求的标志
	msg, gerr := ses.srv.Store.GetMailByRel(ses.ctx, ses.userID, res.rel)
	if gerr == nil {
		for _, f := range flags {
			switch strings.ToUpper(f) {
			case `\SEEN`:
				_ = ses.srv.Store.UpdateMailFlags(ses.ctx, ses.userID, ses.userID, msg.ID, true)
			case `\FLAGGED`:
				_ = ses.srv.Store.SetMailStar(ses.ctx, ses.userID, ses.userID, msg.ID, true, msg.Pinned)
			}
		}
	}
	// 当前正选中该文件夹时,刷新快照并通知新邮件
	if ses.mbox != nil && ses.mbox.folder == folder {
		ses.reloadMailbox()
		ses.reply(fmt.Sprintf("* %d EXISTS", len(ses.mbox.msgs)))
	}
	ses.ok(tag, fmt.Sprintf("[APPENDUID %d %d] APPEND completed", ses.uidValidityOf(folder), res.id))
}

// saveResult 是 saveMessage 的返回。
type saveResult struct {
	id  int64
	rel string
}

// saveMessage 把一封邮件写入指定文件夹并建立索引,返回其 ID 与存储路径。
func (ses *session) saveMessage(folder string, data []byte, t time.Time) (*saveResult, error) {
	// 配额原子预扣:不足时直接拒绝(与 SMTP 投递共用同一原子检查,防 TOCTOU)
	if err := ses.srv.Store.TryReserveUsedBytes(ses.ctx, ses.userID, int64(len(data))); err != nil {
		return nil, err
	}
	reserved := true
	defer func() {
		if reserved {
			_ = ses.srv.Store.AdjustUsedBytes(ses.ctx, ses.userID, ses.userID, -int64(len(data)))
		}
	}()
	var rel string
	var err error
	if folder == "inbox" {
		name, serr := ses.srv.Storage.SaveMessage(ses.domainName, ses.localPart, data)
		if serr != nil {
			return nil, serr
		}
		rel = "new/" + name
	} else {
		rel, err = ses.srv.Storage.SaveToFolder(ses.domainName, ses.localPart, maildirFolder(folder), data)
		if err != nil {
			return nil, err
		}
	}
	meta, perr := mailparse.Parse(data)
	if perr != nil {
		meta = &mailparse.Meta{Subject: "(无法解析的邮件)", Date: time.Now()}
	}
	date := meta.Date
	if !t.IsZero() {
		date = t
	}
	if err := ses.srv.Store.IndexMail(ses.ctx, ses.userID, &domain.MailIndex{
		UserID:           ses.userID,
		Folder:           folder,
		MaildirRel:       rel,
		MessageID:        mailparse.MessageIDOrDefault(meta.MessageID, ""),
		Subject:          meta.Subject,
		FromAddress:      meta.FromAddress,
		FromName:         meta.FromName,
		ToAddresses:      meta.ToAddresses,
		CcAddresses:      meta.CcAddresses,
		Date:             date,
		SizeBytes:        int64(len(data)),
		BodyText:         meta.BodyText,
		HTMLBody:         meta.HTMLBody,
		HasAttachment:    mailparse.HasAttachment(data),
		AttachmentNames:  mailparse.AttachmentNames(data),
		ReceiptRequested: meta.ReceiptRequested,
		Priority:         meta.Priority,
	}); err != nil {
		_ = ses.srv.Storage.DeleteMessage(ses.domainName, ses.localPart, rel)
		return nil, err
	}
	reserved = false // 预扣保留为最终用量,不再重复累加
	m, err := ses.srv.Store.GetMailByRel(ses.ctx, ses.userID, rel)
	if err != nil {
		return nil, err
	}
	return &saveResult{id: m.ID, rel: rel}, nil
}

// uidValidityOf 返回某文件夹的 UIDVALIDITY(读不到时返回 0)。
func (ses *session) uidValidityOf(folder string) int64 {
	if ses.mbox != nil && ses.mbox.folder == folder {
		return ses.mbox.uidValidity
	}
	uv, _ := ses.srv.Store.EnsureUIDValidity(ses.ctx, ses.userID, folder)
	return uv
}

// reloadMailbox 重新加载当前文件夹快照(APPEND/IDLE 通知后)。
func (ses *session) reloadMailbox() {
	if ses.mbox == nil {
		return
	}
	msgs, err := ses.srv.Store.ListMailboxMails(ses.ctx, ses.userID, ses.mbox.folder)
	if err != nil {
		return
	}
	next := make([]*msgState, 0, len(msgs))
	for i := range msgs {
		next = append(next, &msgState{m: msgs[i]})
	}
	ses.mbox.msgs = next
	if n, err := ses.srv.Store.MailboxUIDNext(ses.ctx, ses.userID); err == nil {
		ses.mbox.uidNext = n
	}
}

// copyMove 处理 COPY/MOVE <seq> <folder>(byUID 时按 UID 选择)。
func (ses *session) copyMove(tag, arg string, cmd string, byUID bool) {
	args, err := splitArgs(arg)
	if err != nil || len(args) != 2 {
		ses.bad(tag, cmd+" 参数格式错误")
		return
	}
	if ses.mbox == nil {
		ses.no(tag, "尚未选择文件夹")
		return
	}
	target := dbFolder(args[1])
	if !validMailboxName(target) {
		ses.bad(tag, "非法的文件夹名: "+args[1])
		return
	}
	exists, err := ses.srv.Store.MailboxExists(ses.ctx, ses.userID, target)
	if err != nil {
		ses.no(tag, "查询文件夹失败")
		return
	}
	if !exists {
		ses.no(tag, "目标文件夹不存在: "+args[1])
		return
	}
	seqs, err := ses.parseSet(args[0], byUID)
	if err != nil || len(seqs) == 0 {
		ses.bad(tag, "无效的消息序号: "+args[0])
		return
	}

	uv := ses.uidValidityOf(target)
	var srcUIDs, dstUIDs []string
	var moved []int // 源序号(1 基)

	for _, seq := range seqs {
		ms := ses.mbox.msgs[seq-1]
		data, gerr := ses.srv.Storage.GetMessage(ses.domainName, ses.localPart, ms.m.MaildirRel)
		if gerr != nil {
			ses.no(tag, "读取邮件失败")
			return
		}
		res, serr := ses.saveMessage(target, data, ms.m.Date)
		if serr != nil {
			ses.no(tag, "保存邮件失败")
			return
		}
		srcUIDs = append(srcUIDs, strconv.FormatInt(ms.m.ID, 10))
		dstUIDs = append(dstUIDs, strconv.FormatInt(res.id, 10))
		if cmd == "MOVE" {
			moved = append(moved, seq)
		}
	}

	// MOVE:删除源邮件(立即生效,如同 EXPUNGE)
	for _, seq := range moved {
		ses.expungeSeq(seq)
	}
	okMsg := fmt.Sprintf("[COPYUID %d %s %s] %s completed",
		uv, strings.Join(srcUIDs, ","), strings.Join(dstUIDs, ","), cmd)
	ses.ok(tag, okMsg)
}

// ---------------------------------------------------------------------------
// STORE / EXPUNGE / CLOSE
// ---------------------------------------------------------------------------

// store 处理 STORE <seq> <+FLAGS|-FLAGS|FLAGS>[.SILENT] (flags)。
func (ses *session) store(tag, arg string, byUID bool) {
	args, err := splitArgs(arg)
	if err != nil || len(args) < 2 {
		ses.bad(tag, "STORE 参数格式错误")
		return
	}
	if ses.mbox == nil {
		ses.no(tag, "尚未选择文件夹")
		return
	}
	if ses.mbox.readOnly {
		ses.no(tag, "文件夹只读")
		return
	}
	seqs, err := ses.parseSet(args[0], byUID)
	if err != nil || len(seqs) == 0 {
		ses.bad(tag, "无效的消息序号: "+args[0])
		return
	}

	mode := strings.ToUpper(args[1])
	silent := strings.HasSuffix(mode, ".SILENT")
	mode = strings.TrimSuffix(mode, ".SILENT")
	if mode != "FLAGS" && mode != "+FLAGS" && mode != "-FLAGS" {
		ses.bad(tag, "无效的标志操作: "+args[1])
		return
	}
	var flags []string
	for _, a := range args[2:] {
		flags = append(flags, strings.Fields(strings.Trim(a, "()"))...)
	}

	for _, seq := range seqs {
		ms := ses.mbox.msgs[seq-1]
		changed := ses.applyFlags(ms, mode, flags)
		if !silent && changed {
			ses.reply(fmt.Sprintf("* %d FETCH (FLAGS %s)", seq, ms.flagsString()))
		}
	}
	ses.ok(tag, "STORE completed")
}

// parseSet 解析序号或 UID 集合(byUID 时按消息 UID 匹配),返回 1 基序号。
func (ses *session) parseSet(arg string, byUID bool) ([]int, error) {
	if !byUID {
		return parseSeqSet(arg, len(ses.mbox.msgs))
	}
	return matchUIDSet(arg, ses.mbox.msgs)
}

// matchUIDSet 按 UID 集合选择消息,返回 1 基序号列表。
func matchUIDSet(arg string, msgs []*msgState) ([]int, error) {
	if arg == "" {
		return nil, errors.New("空 UID 集合")
	}
	seen := map[int]bool{}
	var out []int
	for _, part := range strings.Split(arg, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if strings.Contains(part, ":") {
			ends := strings.SplitN(part, ":", 2)
			lo, errA := parseUIDVal(ends[0], msgs)
			hi, errB := parseUIDVal(ends[1], msgs)
			if errA != nil || errB != nil {
				return nil, errors.New("无效的 UID: " + part)
			}
			if lo > hi {
				lo, hi = hi, lo
			}
			for i, ms := range msgs {
				uid := ms.m.ID
				if uid >= lo && uid <= hi && !seen[i+1] {
					seen[i+1] = true
					out = append(out, i+1)
				}
			}
			continue
		}
		n, err := parseUIDVal(part, msgs)
		if err != nil {
			return nil, err
		}
		for i, ms := range msgs {
			if ms.m.ID == n && !seen[i+1] {
				seen[i+1] = true
				out = append(out, i+1)
			}
		}
	}
	return out, nil
}

// parseUIDVal 解析单个 UID,* 表示最大 UID。
func parseUIDVal(s string, msgs []*msgState) (int64, error) {
	if s == "*" {
		if len(msgs) == 0 {
			return 0, errors.New("无消息")
		}
		return msgs[len(msgs)-1].m.ID, nil
	}
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil || n < 1 {
		return 0, errors.New("无效的 UID: " + s)
	}
	return n, nil
}

// applyFlags 把 STORE 模式与标志应用到消息,返回是否有变化。
func (ses *session) applyFlags(ms *msgState, mode string, flags []string) bool {
	changed := false
	for _, f := range flags {
		f = strings.ToUpper(f)
		switch f {
		case `\SEEN`:
			read := mode == "FLAGS" || mode == "+FLAGS"
			if ms.m.IsRead != read {
				_ = ses.srv.Store.UpdateMailFlags(ses.ctx, ses.userID, ses.userID, ms.m.ID, read)
				// 标记已读时把邮件从 new/ 移到 cur/,并同步索引中的实际路径
				if read && strings.HasPrefix(ms.m.MaildirRel, "new/") {
					name := strings.TrimPrefix(ms.m.MaildirRel, "new/")
					if err := ses.srv.Storage.MoveToCur(ses.domainName, ses.localPart, name); err == nil {
						newRel := "cur/" + name
						if err := ses.srv.Store.UpdateMaildirRel(ses.ctx, ses.userID, ses.userID, ms.m.ID, newRel); err == nil {
							ms.m.MaildirRel = newRel
						}
					}
				}
				ms.m.IsRead = read
				changed = true
			}
		case `\FLAGGED`:
			star := mode == "FLAGS" || mode == "+FLAGS"
			if ms.m.Starred != star {
				_ = ses.srv.Store.SetMailStar(ses.ctx, ses.userID, ses.userID, ms.m.ID, star, ms.m.Pinned)
				ms.m.Starred = star
				changed = true
			}
		case `\DELETED`:
			del := mode == "FLAGS" || mode == "+FLAGS"
			if ms.deleted != del {
				ms.deleted = del
				changed = true
			}
		case `\ANSWERED`:
			ans := mode == "FLAGS" || mode == "+FLAGS"
			if ms.m.Answered != ans {
				_ = ses.srv.Store.SetMailAnswered(ses.ctx, ses.userID, ses.userID, ms.m.ID, ans)
				ms.m.Answered = ans
				changed = true
			}
		}
	}
	return changed
}

// flagsString 输出消息的 IMAP 标志串(规范顺序,始终带括号)。
func (ms *msgState) flagsString() string {
	var out []string
	if ms.m.Starred {
		out = append(out, `\Flagged`)
	}
	if ms.deleted {
		out = append(out, `\Deleted`)
	}
	if ms.m.IsRead {
		out = append(out, `\Seen`)
	}
	if ms.m.Answered {
		out = append(out, `\Answered`)
	}
	return "(" + strings.Join(out, " ") + ")"
}

// expunge 处理 EXPUNGE 与 UID EXPUNGE(RFC 4315:仅删除指定 UID 且已标记删除的消息)。
func (ses *session) expunge(tag string, byUID bool, uidSet string) {
	if ses.mbox == nil {
		ses.no(tag, "尚未选择文件夹")
		return
	}
	if ses.mbox.readOnly {
		ses.no(tag, "文件夹只读")
		return
	}
	// 从后往前删除,保证序号正确
	for i := len(ses.mbox.msgs) - 1; i >= 0; i-- {
		ms := ses.mbox.msgs[i]
		if !ms.deleted {
			continue
		}
		if byUID {
			match, err := matchUIDSet(uidSet, ses.mbox.msgs)
			if err != nil {
				ses.bad(tag, "无效的 UID 集合: "+uidSet)
				return
			}
			inSet := false
			for _, seq := range match {
				if seq == i+1 {
					inSet = true
					break
				}
			}
			if !inSet {
				continue
			}
		}
		ses.expungeSeq(i + 1)
	}
	ses.ok(tag, "EXPUNGE completed")
}

// expungeSeq 永久删除序号 seq 的消息并发出 EXPUNGE 响应。
func (ses *session) expungeSeq(seq int) {
	ms := ses.mbox.msgs[seq-1]
	if err := ses.srv.Store.DeleteMail(ses.ctx, ses.userID, ses.userID, ms.m.ID); err != nil {
		// 删除失败:不更新内存快照也不发 EXPUNGE,避免客户端误以为删除成功
		ses.srv.Logger.Warn("EXPUNGE 删除失败", "mail_id", ms.m.ID, "error", err)
		ses.reply("* NO EXPUNGE 删除失败")
		return
	}
	_ = ses.srv.Storage.DeleteMessage(ses.domainName, ses.localPart, ms.m.MaildirRel)
	_ = ses.srv.Store.AdjustUsedBytes(ses.ctx, ses.userID, ses.userID, -ms.m.SizeBytes)
	ses.mbox.msgs = append(ses.mbox.msgs[:seq-1], ses.mbox.msgs[seq:]...)
	ses.reply(fmt.Sprintf("* %d EXPUNGE", seq))
}

// closeMailbox 处理 CLOSE(删除 \Deleted 邮件并退出选中状态,不发 EXPUNGE 响应)。
func (ses *session) closeMailbox(tag string) {
	if ses.mbox == nil {
		ses.no(tag, "尚未选择文件夹")
		return
	}
	if !ses.mbox.readOnly {
		for i := len(ses.mbox.msgs) - 1; i >= 0; i-- {
			if ses.mbox.msgs[i].deleted {
				ses.expungeSeq(i + 1)
			}
		}
	}
	ses.mbox = nil
	ses.ok(tag, "CLOSE completed")
}

// ---------------------------------------------------------------------------
// IDLE(RFC 2177)
// ---------------------------------------------------------------------------

// idle 处理 IDLE:进入等待状态,收到新邮件事件时发 EXISTS,收到 DONE 后恢复。
// 采用单 goroutine 短超时轮询:事件与客户端输入都由主循环串行处理,
// 避免旧实现中读 goroutine 与主循环并发读同一 bufio.Reader 的数据竞争。
func (ses *session) idle(tag string) {
	if ses.mbox == nil {
		ses.no(tag, "尚未选择文件夹")
		return
	}
	ses.reply("+ idling")

	timer := time.NewTimer(idleTimeout)
	defer timer.Stop()
	poll := time.NewTicker(idlePollInterval)
	defer poll.Stop()
	// 退出前清除读超时,恢复主循环阻塞读
	defer ses.conn.SetReadDeadline(time.Time{})
	for {
		select {
		case ev := <-ses.evCh:
			if ev.Type == events.TypeNewMail && ev.UserID == ses.userID {
				ses.reloadMailbox()
				ses.reply(fmt.Sprintf("* %d EXISTS", len(ses.mbox.msgs)))
			}
		case <-timer.C:
			ses.reply("* BYE 空闲超时")
			return
		case <-ses.ctx.Done():
			return
		case <-poll.C:
			// 短超时探测客户端输入:有 DONE 则退出 IDLE,其余输入视为非法
			if err := ses.conn.SetReadDeadline(time.Now()); err != nil {
				return
			}
			line, err := ses.readLine()
			if err != nil {
				continue // 无输入(超时)或临时错误,继续等待事件
			}
			if strings.EqualFold(strings.TrimSpace(line), "DONE") {
				ses.ok(tag, "IDLE completed")
			} else {
				ses.bad(tag, "IDLE 期间只能输入 DONE")
			}
			return
		}
	}
}

// ---------------------------------------------------------------------------
// 解析辅助
// ---------------------------------------------------------------------------

// parseSeqSet 解析消息序号集合:1:3,5,7:* 等,返回去重升序的 1 基序号。
// maxSeq 是当前最大序号;* 代表 maxSeq。
func parseSeqSet(arg string, maxSeq int) ([]int, error) {
	if arg == "" {
		return nil, errors.New("空序号集合")
	}
	seen := map[int]bool{}
	var out []int
	for _, part := range strings.Split(arg, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if strings.Contains(part, ":") {
			ends := strings.SplitN(part, ":", 2)
			a, errA := parseSeqNum(ends[0], maxSeq)
			b, errB := parseSeqNum(ends[1], maxSeq)
			if errA != nil || errB != nil {
				return nil, errors.New("无效的序号: " + part)
			}
			if a > b {
				a, b = b, a
			}
			for n := a; n <= b; n++ {
				if !seen[n] {
					seen[n] = true
					out = append(out, n)
				}
			}
			continue
		}
		n, err := parseSeqNum(part, maxSeq)
		if err != nil {
			return nil, err
		}
		if !seen[n] {
			seen[n] = true
			out = append(out, n)
		}
	}
	return out, nil
}

// parseSeqNum 解析单个序号,* 表示最大序号。
func parseSeqNum(s string, maxSeq int) (int, error) {
	if s == "*" {
		if maxSeq < 1 {
			return 0, errors.New("无消息")
		}
		return maxSeq, nil
	}
	n, err := strconv.Atoi(s)
	if err != nil || n < 1 || n > maxSeq {
		return 0, errors.New("序号越界: " + s)
	}
	return n, nil
}

// parseDateTime 解析 IMAP date-time 格式(仅支持引号包裹的格式)。
func parseDateTime(s string) (time.Time, error) {
	s = strings.Trim(s, "\"")
	for _, layout := range []string{
		"2-Jan-2006 15:04:05 -0700",
		"2-Jan-2006 15:04:05 -07:00",
		"2-Jan-2006 15:04:05 MST",
	} {
		if t, err := time.Parse(layout, s); err == nil {
			return t, nil
		}
	}
	return time.Time{}, errors.New("无法解析日期: " + s)
}

// encodeNString 输出 IMAP nstring:空串为 NIL,非 ASCII 按 RFC 2047 Q 编码。
func encodeNString(s string) string {
	if s == "" {
		return "NIL"
	}
	if !isASCII(s) {
		return `"` + mime.QEncoding.Encode("utf-8", s) + `"`
	}
	return `"` + escapeQuote(s) + `"`
}

// escapeQuote 对字符串做 IMAP 引号转义。
func escapeQuote(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `"`, `\"`)
	return s
}

// isASCII 判断字符串是否全部为 ASCII 字符。
func isASCII(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] >= 0x80 {
			return false
		}
	}
	return true
}
