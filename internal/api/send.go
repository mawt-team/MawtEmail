package api

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/mawtemail/mawtemail/internal/domain"
	"github.com/mawtemail/mawtemail/internal/mailparse"
	"github.com/mawtemail/mawtemail/internal/smtp"
	"github.com/mawtemail/mawtemail/internal/store"
)

// sendRequest 是发信请求体(JSON 模式)。
type sendRequest struct {
	To        []string `json:"to"`
	Cc        []string `json:"cc,omitempty"`
	Bcc       []string `json:"bcc,omitempty"`  // 密送(收件人副本不含 Bcc 头,仅 Sent 副本保留)
	From      string   `json:"from,omitempty"` // 发件身份(主邮箱或本人别名,缺省用主邮箱)
	Subject   string   `json:"subject"`
	Body      string   `json:"body"`                  // 纯文本
	HTML      string   `json:"html,omitempty"`        // HTML 正文(可选,优先展示)
	InReplyTo string   `json:"in_reply_to,omitempty"` // 回复的 Message-ID,追加 In-Reply-To/References 头
	ForwardOf int64    `json:"forward_of,omitempty"`  // 转发的邮件 id,内嵌原邮件为 message/rfc822
	SendAt    string   `json:"send_at,omitempty"`     // 定时发送时间(RFC3339,可选)
	Receipt   bool     `json:"receipt,omitempty"`     // 请求已读回执(写入 Disposition-Notification-To)
	Priority  bool     `json:"priority,omitempty"`    // 紧急邮件(写入 X-Priority: 1)
	Separate  bool     `json:"separate,omitempty"`    // 群发单显:每个收件人单独一封(忽略抄送/密送)
	Track     bool     `json:"track,omitempty"`       // 邮件追踪:HTML 正文尾部注入 1px 追踪像素
	CloudIDs  []int64  `json:"cloud_ids,omitempty"`   // 邮箱空间附件(云文件 ID,发信时内嵌为普通附件)
	Mentions  []string `json:"mentions,omitempty"`    // 邮件群 @成员(被 @ 的成员邮箱,写入 X-Mawt-Mentions 头)
}

// noAttachmentLimit 当 limits.max_attachment_bytes=0(不限)时使用的占位值。
// 取 1TiB 以避免乘法溢出,实际不受限。
const noAttachmentLimit = 1 << 40

// multipartBodyCap 是 multipart 发信请求体的绝对上限(字节)。
// 附件配置「不限」时单附件可读上限随 noAttachmentLimit,总请求体仍须有硬顶,防超大请求耗尽内存。
const multipartBodyCap = 512 << 20

// handleSend 构造 RFC 5322 邮件并投递(本地直投/外域入队),发件人自动留 Sent 副本。
// 支持两种请求体:
//   - application/json:{"to":[...], "subject":..., "body":..., "html":...}
//   - multipart/form-data:同名字段 + files(可多个附件,字段名固定为 files)
func (s *Server) handleSend(w http.ResponseWriter, r *http.Request) {
	var req sendRequest
	var files []mailparse.AttachmentFile

	// 发信频率限制(防被攻破账号成为垃圾邮件出口):每账号每分钟 120 封
	if u0 := currentUserID(r); u0 > 0 && !s.sendLim.allow(u0, time.Now()) {
		writeErr(w, http.StatusTooManyRequests, "发送过于频繁,请稍后再试")
		return
	}

	// 附件大小上限(全局配置 limits.max_attachment_bytes,0=不限)。
	u := s.currentUser(r)
	maxAtt := effectiveMaxAttachment(s.cfg.Limits)

	if strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/form-data") {
		var err error
		req, files, err = parseMultipartSend(w, r, maxAtt)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
	} else {
		r.Body = http.MaxBytesReader(w, r.Body, 8<<20)
		if err := decodeJSON(r, &req); err != nil {
			writeErr(w, http.StatusBadRequest, "请求体格式错误")
			return
		}
	}

	// 校验收件人(含抄送与密送)
	if len(req.To) == 0 {
		writeErr(w, http.StatusBadRequest, "至少需要一个收件人")
		return
	}
	for _, addr := range append(append(append([]string{}, req.To...), req.Cc...), req.Bcc...) {
		if err := domain.ValidateAddress(addr); err != nil {
			writeErr(w, http.StatusBadRequest, "无效的收件人地址: "+addr)
			return
		}
	}
	// 群发人数上限(账户级优先,全局兜底,0=不限)。
	maxGroup := 0
	if u != nil {
		maxGroup = limitValueInt(u.MaxGroupRecipients, s.cfg.Limits.MaxGroupRecipients)
	}
	if maxGroup > 0 {
		if n := len(req.To) + len(req.Cc) + len(req.Bcc); n > maxGroup {
			writeErr(w, http.StatusBadRequest,
				fmt.Sprintf("收件人总数 %d 超过上限 %d", n, maxGroup))
			return
		}
	}
	if len(req.Subject) > 998 {
		writeErr(w, http.StatusBadRequest, "主题过长")
		return
	}

	c := claimsFrom(r)
	if c == nil {
		writeErr(w, http.StatusUnauthorized, "未认证")
		return
	}

	// 发件配额检查:存储已超限或邮件总数已超限时拒绝发送(Sent 副本会增加用量)
	if u != nil {
		if u.QuotaBytes > 0 {
			used, _, qErr := s.store.GetQuota(r.Context(), u.ID)
			if qErr == nil && used >= u.QuotaBytes {
				writeErr(w, http.StatusForbidden, "邮箱容量已满,请删除部分邮件后再发送")
				return
			}
		}
		if maxMails := limitValueInt(u.MaxMails, 0); maxMails > 0 {
			mailCnt, _ := s.store.CountMailsByUser(r.Context(), u.ID)
			if mailCnt >= maxMails {
				writeErr(w, http.StatusForbidden,
					fmt.Sprintf("邮件总数已达上限 %d 封,请删除部分邮件后再发送", maxMails))
				return
			}
		}
	}

	// 发件身份:缺省用主邮箱;指定时必须为主邮箱或本人活动别名
	from := c.Email
	if req.From != "" {
		if !s.senderAllowed(r, c.UserID, req.From) {
			writeErr(w, http.StatusBadRequest, "无权使用该发件地址")
			return
		}
		from = req.From
	}

	// 邮箱空间附件:按 ID 读取本人云文件并内嵌为普通附件(总量上限 100MB)
	if len(req.CloudIDs) > 0 {
		var total int64
		for _, cid := range req.CloudIDs {
			cf, err := s.store.GetCloudFile(r.Context(), c.UserID, cid)
			if errors.Is(err, store.ErrNotFound) {
				writeErr(w, http.StatusBadRequest, "邮箱空间文件不存在: "+strconv.FormatInt(cid, 10))
				return
			}
			if err != nil {
				writeErr(w, http.StatusInternalServerError, "查询邮箱空间文件失败")
				return
			}
			if time.Now().After(cf.ExpiresAt) {
				writeErr(w, http.StatusGone, "邮箱空间文件已过期: "+cf.Filename)
				return
			}
			data, err := s.storage.ReadCloudFile(cf.StorageRel)
			if err != nil {
				writeErr(w, http.StatusNotFound, "邮箱空间文件读取失败: "+cf.Filename)
				return
			}
			total += int64(len(data))
			if total > maxAtt*4 {
				writeErr(w, http.StatusBadRequest, "附件总大小超限")
				return
			}
			files = append(files, mailparse.AttachmentFile{Filename: cf.Filename, ContentType: cf.ContentType, Content: data})
		}
	}

	// 群发单显:每个 To 收件人单独一封(忽略抄送/密送,避免单显时泄露其他收件人)
	type mailItem struct {
		to, cc, bcc []string
		html, body  string
	}
	items := []mailItem{{to: req.To, cc: req.Cc, bcc: req.Bcc, html: req.HTML, body: req.Body}}
	if req.Separate && len(req.To) > 1 {
		items = items[:0]
		for _, a := range req.To {
			items = append(items, mailItem{to: []string{a}, html: req.HTML, body: req.Body})
		}
	}

	// 转发场景:循环外预取原邮件 raw(群发单显时各封共用同一份内嵌附件)
	var forwardRaw []byte
	if req.ForwardOf > 0 {
		om, err := s.store.GetMail(r.Context(), c.UserID, req.ForwardOf)
		if errors.Is(err, store.ErrNotFound) {
			writeErr(w, http.StatusNotFound, "要转发的邮件不存在")
			return
		}
		if err != nil {
			writeErr(w, http.StatusInternalServerError, "查询要转发的邮件失败")
			return
		}
		if !s.requireMailUnlock(w, r, om.ID) {
			return
		}
		forwardRaw, err = s.rawMessage(r, om)
		if err != nil {
			writeErr(w, http.StatusNotFound, "要转发的邮件文件不存在")
			return
		}
	}

	var err error

	// 用户偏好(延迟发送 / 撤销窗口 / 始终已读回执)一次读取,后续复用
	prefs, prefsErr := s.store.GetUserPrefs(r.Context(), c.UserID)

	// 延迟投递判定:显式定时发送优先;否则取「默认延迟发送」与「撤销发送窗口」中较长的一个
	// (延迟发送 = 邮箱设置里的分钟级延迟;撤销窗口 = 发出后可撤回的秒级缓冲)
	sendAt := time.Time{}
	if req.SendAt != "" {
		sendAt, err = time.Parse(time.RFC3339, req.SendAt)
		if err != nil {
			writeErr(w, http.StatusBadRequest, "无效的 send_at 时间(RFC3339)")
			return
		}
		if !sendAt.After(time.Now()) {
			writeErr(w, http.StatusBadRequest, "send_at 必须晚于当前时间")
			return
		}
	} else if prefsErr == nil {
		delay := time.Duration(prefs.UndoSendSeconds) * time.Second
		if d := time.Duration(prefs.DelaySendMinutes) * time.Minute; d > delay {
			delay = d
		}
		if delay > 0 {
			sendAt = time.Now().Add(delay)
		}
	}

	// 已读回执 + 紧急邮件头(投递副本与 Sent 副本共用;Bcc 头另行按副本处理)
	// 「始终已读回执」偏好开启时,即使本封未勾选也带上回执请求
	receipt := req.Receipt
	if prefsErr == nil && prefs.AlwaysReceipt {
		receipt = true
	}
	extra := receiptHeader(from, receipt)
	if req.Priority {
		extra["X-Priority"] = "1 (High)"
		extra["X-MSMail-Priority"] = "High"
	}
	// 邮件群 @成员:校验均为合法地址后写入 X-Mawt-Mentions 头(投递副本与 Sent 副本共用),
	// SMTP 投递到邮件群时据此为被 @ 的本地成员生成铃铛提醒
	if len(req.Mentions) > 0 {
		seen := map[string]bool{}
		addrs := make([]string, 0, len(req.Mentions))
		for _, m := range req.Mentions {
			addr := strings.ToLower(strings.TrimSpace(m))
			if addr == "" || seen[addr] {
				continue
			}
			if err := domain.ValidateAddress(addr); err != nil {
				writeErr(w, http.StatusBadRequest, "无效的 @成员地址: "+addr)
				return
			}
			seen[addr] = true
			addrs = append(addrs, addr)
		}
		if len(addrs) > 0 {
			extra["X-Mawt-Mentions"] = strings.Join(addrs, ",")
		}
	}

	var outboxIDs []int64
	// 追踪像素 URL 基于 PublicURL(Web 对外地址),确保收件人可回访追踪端点;
	// 未配置 PublicURL 时回退 scheme=https + SMTP 主机名(生产反代场景两者应保持一致)。
	pixelBase := strings.TrimSuffix(strings.TrimSpace(s.cfg.Server.PublicURL), "/")
	if pu, perr := url.Parse(pixelBase); perr != nil || pu.Scheme == "" || pu.Host == "" {
		pixelBase = ""
	}
	for _, it := range items {
		// 每封独立 Message-ID(邮件追踪以其关联记录,群发单显时各封不同)
		mid := fmt.Sprintf("<%s@%s>", randomHex(16), s.hostname)
		extra["Message-ID"] = mid

		buildMessage := func(html string, includeBcc bool) ([]byte, error) {
			if req.ForwardOf > 0 {
				return mailparse.BuildForwardMessage(req.Subject, from, it.to, it.cc, it.bcc,
					it.body, html, forwardRaw, s.hostname, extra, includeBcc)
			}
			return mailparse.BuildMessage(req.Subject, from, it.to, it.cc, it.bcc,
				it.body, html, files, s.hostname, extra, includeBcc)
		}

		// Sent 副本保留 Bcc 头,但不包含追踪像素,避免发件人打开时误触发。
		sentBody, err := buildMessage(it.html, true)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, "构造邮件失败")
			return
		}
		threadRefs := ""
		if req.InReplyTo != "" {
			threadRefs = s.threadReferences(r, c.UserID, req.InReplyTo)
			sentBody = mailparse.AddThreadHeaders(sentBody, req.InReplyTo, threadRefs)
		}

		rcpts := allRecipients(it.to, it.cc, it.bcc)
		if req.Track && it.html != "" {
			pixelURL := pixelBase
			if pixelURL == "" {
				pixelURL = "https://" + s.hostname
			}
			tokens := make(map[string]string, len(rcpts))
			for _, rcpt := range rcpts {
				key := strings.ToLower(strings.TrimSpace(rcpt))
				token, known := tokens[key]
				if !known {
					token = randomHex(24)
					if trackErr := s.store.CreateMailTracking(r.Context(), c.UserID, mid, rcpt, token); trackErr != nil {
						s.logger.Warn("登记邮件追踪失败", "rcpt", rcpt, "error", trackErr)
						token = ""
					}
					tokens[key] = token
				}

				html := it.html
				if token != "" {
					html = appendTrackingPixel(html, pixelURL, token)
				}
				body, buildErr := buildMessage(html, false)
				if buildErr != nil {
					writeErr(w, http.StatusInternalServerError, "构造邮件失败")
					return
				}
				if req.InReplyTo != "" {
					body = mailparse.AddThreadHeaders(body, req.InReplyTo, threadRefs)
				}

				if !sendAt.IsZero() {
					oid, queueErr := s.router.EnqueueScheduled(r.Context(), from, rcpt, body, sendAt)
					if queueErr != nil {
						writeErr(w, http.StatusInternalServerError, "延迟投递入队失败: "+queueErr.Error())
						return
					}
					outboxIDs = append(outboxIDs, oid)
					continue
				}
				msg := &smtp.Message{From: from, Rcpts: []string{rcpt}, Data: body}
				if deliverErr := s.router.DeliverWithoutSent(r.Context(), msg); deliverErr != nil {
					writeErr(w, http.StatusInternalServerError, "投递失败: "+deliverErr.Error())
					return
				}
			}
			s.router.SaveSentCopy(r.Context(), from, sentBody)
			continue
		}

		body, err := buildMessage(it.html, false)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, "构造邮件失败")
			return
		}
		if req.InReplyTo != "" {
			body = mailparse.AddThreadHeaders(body, req.InReplyTo, threadRefs)
		}
		msg := &smtp.Message{From: from, Rcpts: rcpts, Data: body, SentData: sentBody}

		if !sendAt.IsZero() {
			for _, rcpt := range rcpts {
				oid, queueErr := s.router.EnqueueScheduled(r.Context(), from, rcpt, body, sendAt)
				if queueErr != nil {
					writeErr(w, http.StatusInternalServerError, "延迟投递入队失败: "+queueErr.Error())
					return
				}
				outboxIDs = append(outboxIDs, oid)
			}
			s.router.SaveSentCopy(r.Context(), from, sentBody)
			continue
		}

		if deliverErr := s.router.Deliver(r.Context(), msg); deliverErr != nil {
			writeErr(w, http.StatusInternalServerError, "投递失败: "+deliverErr.Error())
			return
		}
	}

	// 记录原邮件的最近活动时间(「最新查看」类型筛选):回复/转发发送成功后写入对应时间戳
	if req.InReplyTo != "" {
		if om, err := s.store.GetMailByMessageID(r.Context(), c.UserID, req.InReplyTo); err == nil {
			_ = s.store.TouchMailActivity(r.Context(), c.UserID, c.UserID, om.ID, "replied_at")
		}
	}
	if req.ForwardOf > 0 {
		_ = s.store.TouchMailActivity(r.Context(), c.UserID, c.UserID, req.ForwardOf, "forwarded_at")
	}

	// 响应:撤销发送窗口开启时返回任务 ID 供前端撤销;定时发送返回 scheduled
	status := "queued"
	undoSeconds := 0
	if !sendAt.IsZero() {
		undoSeconds = int(time.Until(sendAt).Seconds())
		if req.SendAt != "" {
			status = "scheduled"
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"status":       status,
		"undo_seconds": undoSeconds,
		"outbox_ids":   outboxIDs,
	})
}

// randomHex 生成 n 字节随机数的十六进制串(追踪令牌/Message-ID 局部用)。
func randomHex(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return strconv.FormatInt(time.Now().UnixNano(), 36)
	}
	return hex.EncodeToString(b)
}

func allRecipients(to, cc, bcc []string) []string {
	rcpts := make([]string, 0, len(to)+len(cc)+len(bcc))
	rcpts = append(rcpts, to...)
	rcpts = append(rcpts, cc...)
	rcpts = append(rcpts, bcc...)
	return rcpts
}

func appendTrackingPixel(html, pixelBase, token string) string {
	return html + fmt.Sprintf(
		`<img src="%s/api/v1/track/%s" width="1" height="1" style="display:none" alt=""/>`,
		pixelBase, token)
}

// receiptHeader 构造已读回执请求头(请求时写入 Disposition-Notification-To)。
// 返回值始终非 nil:调用方还要往其中写入 Message-ID 等头,nil map 赋值会 panic。
func receiptHeader(from string, requested bool) map[string]string {
	h := map[string]string{}
	if requested {
		h["Disposition-Notification-To"] = from
	}
	return h
}

// threadReferences 构造回复邮件的 References 链:原邮件的 References + 原 Message-ID。
func (s *Server) threadReferences(r *http.Request, userID int64, inReplyTo string) string {
	m, err := s.store.GetMailByMessageID(r.Context(), userID, inReplyTo)
	if err != nil {
		return inReplyTo
	}
	if m.References != "" {
		return m.References + " " + inReplyTo
	}
	return inReplyTo
}

// parseMultipartSend 流式解析 multipart/form-data 发信请求(附件入库内存)。
// maxAtt 为单个附件大小上限(字节),0(不限)由调用方转为 noAttachmentLimit。
func parseMultipartSend(w http.ResponseWriter, r *http.Request, maxAtt int64) (sendRequest, []mailparse.AttachmentFile, error) {
	var req sendRequest
	var files []mailparse.AttachmentFile

	// 总请求体上限:单附件 4 倍 + 1MB 表单字段余量;配置「不限」时仍有绝对硬顶兜底
	bodyCap := maxAtt*4 + (1 << 20)
	if bodyCap > multipartBodyCap {
		bodyCap = multipartBodyCap
	}
	r.Body = http.MaxBytesReader(w, r.Body, bodyCap)
	mr, err := r.MultipartReader()
	if err != nil {
		return req, nil, fmt.Errorf("解析 multipart 失败")
	}
	for {
		part, err := mr.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			return req, nil, fmt.Errorf("解析 multipart 失败")
		}
		switch part.FormName() {
		case "to", "cc", "bcc":
			b, _ := io.ReadAll(io.LimitReader(part, 1<<20))
			for _, a := range strings.FieldsFunc(string(b), func(c rune) bool { return c == ',' || c == ';' }) {
				a = strings.TrimSpace(a)
				if a == "" {
					continue
				}
				switch part.FormName() {
				case "to":
					req.To = append(req.To, a)
				case "cc":
					req.Cc = append(req.Cc, a)
				case "bcc":
					req.Bcc = append(req.Bcc, a)
				}
			}
		case "subject":
			b, _ := io.ReadAll(io.LimitReader(part, 4096))
			req.Subject = string(b)
		case "in_reply_to":
			b, _ := io.ReadAll(io.LimitReader(part, 1024))
			req.InReplyTo = strings.TrimSpace(string(b))
		case "forward_of":
			b, _ := io.ReadAll(io.LimitReader(part, 32))
			req.ForwardOf, _ = strconv.ParseInt(strings.TrimSpace(string(b)), 10, 64)
		case "send_at":
			b, _ := io.ReadAll(io.LimitReader(part, 64))
			req.SendAt = strings.TrimSpace(string(b))
		case "receipt":
			b, _ := io.ReadAll(io.LimitReader(part, 8))
			req.Receipt = strings.TrimSpace(string(b)) == "1" || strings.EqualFold(strings.TrimSpace(string(b)), "true")
		case "priority":
			b, _ := io.ReadAll(io.LimitReader(part, 8))
			req.Priority = strings.TrimSpace(string(b)) == "1" || strings.EqualFold(strings.TrimSpace(string(b)), "true")
		case "separate":
			b, _ := io.ReadAll(io.LimitReader(part, 8))
			req.Separate = strings.TrimSpace(string(b)) == "1" || strings.EqualFold(strings.TrimSpace(string(b)), "true")
		case "track":
			b, _ := io.ReadAll(io.LimitReader(part, 8))
			req.Track = strings.TrimSpace(string(b)) == "1" || strings.EqualFold(strings.TrimSpace(string(b)), "true")
		case "cloud_ids":
			b, _ := io.ReadAll(io.LimitReader(part, 4096))
			for _, seg := range strings.FieldsFunc(string(b), func(r rune) bool { return r == ',' || r == ' ' }) {
				if id, err := strconv.ParseInt(strings.TrimSpace(seg), 10, 64); err == nil {
					req.CloudIDs = append(req.CloudIDs, id)
				}
			}
		case "mentions":
			b, _ := io.ReadAll(io.LimitReader(part, 4096))
			for _, seg := range strings.FieldsFunc(string(b), func(r rune) bool { return r == ',' || r == ';' }) {
				if seg = strings.TrimSpace(seg); seg != "" {
					req.Mentions = append(req.Mentions, seg)
				}
			}
		case "body":
			b, _ := io.ReadAll(io.LimitReader(part, 1<<20))
			req.Body = string(b)
		case "html":
			b, _ := io.ReadAll(io.LimitReader(part, 1<<20))
			req.HTML = string(b)
		case "files":
			fn := mailparse.SanitizeFilename(part.FileName())
			if fn == "" {
				continue
			}
			b, err := io.ReadAll(io.LimitReader(part, maxAtt))
			if err != nil {
				return req, nil, fmt.Errorf("读取附件失败: %s", fn)
			}
			if int64(len(b)) >= maxAtt {
				return req, nil, fmt.Errorf("附件过大(上限 %dMB): %s", maxAtt/(1024*1024), fn)
			}
			ct := strings.TrimSpace(part.Header.Get("Content-Type"))
			if ct == "" || strings.HasPrefix(ct, "application/octet-stream") {
				if ext := strings.ToLower(filepath.Ext(fn)); ext != "" {
					if t := mime.TypeByExtension(ext); t != "" {
						ct = t
					}
				}
			}
			if ct == "" {
				ct = "application/octet-stream"
			}
			files = append(files, mailparse.AttachmentFile{
				Filename:    fn,
				ContentType: ct,
				Content:     b,
			})
		}
	}
	return req, files, nil
}
