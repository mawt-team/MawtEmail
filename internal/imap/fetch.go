package imap

import (
	"fmt"
	"mime"
	"strconv"
	"strings"

	"github.com/emersion/go-message/mail"
)

// fetchItem 是 FETCH 数据项描述。
type fetchItem struct {
	name    string // 大写名称:FLAGS/UID/... 或 BODY[...]
	isBody  bool   // 是否为 literal 数据项(BODY/RFC822 系列)
	section string // BODY 的 section 参数(去 BODY[]/BODY.PEEK[])
	partial string // 部分获取 <offset.octets>
}

// fetch 处理 FETCH <seq> <items>(byUID 时按 UID 选择)。
func (ses *session) fetch(tag, arg string, byUID bool) {
	sp := strings.IndexAny(arg, " \t")
	seqArg := arg
	itemsArg := ""
	if sp >= 0 {
		seqArg = arg[:sp]
		itemsArg = strings.TrimSpace(arg[sp+1:])
	}
	if ses.mbox == nil {
		ses.no(tag, "尚未选择文件夹")
		return
	}
	seqs, err := ses.parseSet(seqArg, byUID)
	if err != nil || len(seqs) == 0 {
		ses.bad(tag, "无效的消息序号: "+seqArg)
		return
	}
	items, err := parseFetchItems(itemsArg)
	if err != nil || len(items) == 0 {
		ses.bad(tag, "无效的 FETCH 数据项")
		return
	}

	for _, seq := range seqs {
		if err := ses.fetchOne(seq, items); err != nil {
			ses.bad(tag, "读取邮件失败")
			return
		}
	}
	ses.ok(tag, "FETCH completed")
}

// uidCmd 处理 UID 子命令:FETCH/STORE/SEARCH/COPY/MOVE/EXPUNGE。
func (ses *session) uidCmd(tag, arg string) {
	sp := strings.IndexByte(arg, ' ')
	sub := strings.ToUpper(arg)
	rest := ""
	if sp >= 0 {
		sub = strings.ToUpper(arg[:sp])
		rest = strings.TrimSpace(arg[sp+1:])
	}
	switch sub {
	case "FETCH":
		ses.fetch(tag, rest, true)
	case "STORE":
		ses.store(tag, rest, true)
	case "SEARCH":
		ses.search(tag, rest, true)
	case "COPY", "MOVE":
		ses.copyMove(tag, rest, sub, true)
	case "EXPUNGE":
		ses.expunge(tag, true, rest)
	default:
		ses.bad(tag, "未知的 UID 子命令: "+sub)
	}
}

// parseFetchItems 解析 FETCH 数据项列表:BODY[section]<partial>、FLAGS、UID 等。
// 处理括号嵌套,保证 BODY[HEADER.FIELDS (DATE FROM)] 整体作为一个数据项。
func parseFetchItems(arg string) ([]fetchItem, error) {
	arg = strings.TrimSpace(arg)
	// 去掉最外层括号(整个数据项列表)
	if strings.HasPrefix(arg, "(") {
		depth := 0
		end := -1
		for i := 0; i < len(arg); i++ {
			if arg[i] == '(' {
				depth++
			}
			if arg[i] == ')' {
				depth--
				if depth == 0 {
					end = i
					break
				}
			}
		}
		if end >= 0 {
			arg = strings.TrimSpace(arg[1:end])
		}
	}
	if arg == "" {
		return nil, fmt.Errorf("空数据项")
	}

	var out []fetchItem
	i := 0
	for i < len(arg) {
		for i < len(arg) && (arg[i] == ' ' || arg[i] == '\t') {
			i++
		}
		if i >= len(arg) {
			break
		}
		// 一个数据项:到顶层空白结束(括号/方括号内不切分)
		depth := 0
		bracket := 0
		start := i
		for i < len(arg) {
			switch arg[i] {
			case '(':
				depth++
			case ')':
				depth--
			case '[':
				bracket++
			case ']':
				if bracket > 0 {
					bracket--
				}
			case ' ', '\t':
				if depth == 0 && bracket == 0 {
					goto itemEnd
				}
			}
			i++
		}
	itemEnd:
		it := strings.TrimSpace(arg[start:i])
		i++
		if it == "" {
			continue
		}
		up := strings.ToUpper(it)
		switch {
		case up == "FLAGS":
			out = append(out, fetchItem{name: "FLAGS"})
		case up == "UID":
			out = append(out, fetchItem{name: "UID"})
		case up == "INTERNALDATE":
			out = append(out, fetchItem{name: "INTERNALDATE"})
		case up == "RFC822.SIZE":
			out = append(out, fetchItem{name: "RFC822.SIZE"})
		case up == "ENVELOPE":
			out = append(out, fetchItem{name: "ENVELOPE"})
		case up == "BODYSTRUCTURE":
			out = append(out, fetchItem{name: "BODYSTRUCTURE"})
		case up == "RFC822":
			out = append(out, fetchItem{name: "BODY", isBody: true, section: ""})
		case up == "RFC822.HEADER":
			out = append(out, fetchItem{name: "BODY", isBody: true, section: "HEADER"})
		case up == "RFC822.TEXT":
			out = append(out, fetchItem{name: "BODY", isBody: true, section: "TEXT"})
		case up == "BODY" || up == "BODY.PEEK" ||
			strings.HasPrefix(up, "BODY[") || strings.HasPrefix(up, "BODY.PEEK["):
			peek := strings.HasPrefix(up, "BODY.PEEK")
			section := ""
			partial := ""
			if lb := strings.IndexByte(up, '['); lb >= 0 {
				rb := strings.LastIndexByte(up, ']')
				if rb > lb {
					section = up[lb+1 : rb]
				}
				// 部分获取:<offset.octets> 在 ] 之后
				if rb+1 < len(up) && up[rb+1] == '<' && up[len(up)-1] == '>' {
					partial = up[rb+2 : len(up)-1]
				}
			}
			item := fetchItem{name: "BODY", isBody: true, section: section, partial: partial}
			if !peek {
				item.name = "BODY.MARKSEEN" // 非 PEEK 获取正文视为标记已读
			}
			out = append(out, item)
		default:
			return nil, fmt.Errorf("不支持的数据项: %s", it)
		}
	}
	return out, nil
}

// fetchOne 输出一封邮件的 FETCH 响应。literal 数据项全部放在末尾顺序输出。
func (ses *session) fetchOne(seq int, items []fetchItem) error {
	ms := ses.mbox.msgs[seq-1]

	var head []string
	var literals []fetchItem
	for _, it := range items {
		if it.isBody {
			literals = append(literals, it)
			continue
		}
		switch it.name {
		case "FLAGS":
			head = append(head, "FLAGS "+ms.flagsString())
		case "UID":
			head = append(head, fmt.Sprintf("UID %d", ms.m.ID))
		case "INTERNALDATE":
			head = append(head, `INTERNALDATE "`+ms.m.Date.UTC().Format("2-Jan-2006 15:04:05 -0700")+`"`)
		case "RFC822.SIZE":
			head = append(head, fmt.Sprintf("RFC822.SIZE %d", ms.m.SizeBytes))
		case "ENVELOPE":
			env, err := ses.buildEnvelope(ms)
			if err != nil {
				return err
			}
			head = append(head, "ENVELOPE "+env)
		case "BODYSTRUCTURE":
			tree, err := ses.tree(ms)
			if err != nil {
				return err
			}
			head = append(head, "BODYSTRUCTURE "+tree.bodystructure())
		}
	}

	var line strings.Builder
	line.WriteString(fmt.Sprintf("* %d FETCH (", seq))
	line.WriteString(strings.Join(head, " "))
	if len(literals) > 0 && len(head) > 0 {
		line.WriteString(" ")
	}
	line.WriteString(")")
	full := line.String()

	// 无 literal:单行输出
	if len(literals) == 0 {
		ses.reply(full)
		return nil
	}

	// 有 literal:把 ")" 拆到最后,逐段输出
	body := ")"
	base := strings.TrimSuffix(full, body)
	ses.writeRaw([]byte(base))
	for i, it := range literals {
		data, err := ses.fetchBody(ms, it)
		if err != nil {
			return err
		}
		// 标记已读(非 PEEK 的 BODY/RFC822 获取)
		if it.name == "BODY.MARKSEEN" && !ms.m.IsRead {
			_ = ses.srv.Store.UpdateMailFlags(ses.ctx, ses.userID, ses.userID, ms.m.ID, true)
			ms.m.IsRead = true
		}
		label := "BODY"
		if it.section == "" && it.partial == "" {
			label = "BODY[]"
		} else {
			label = "BODY[" + it.section + "]"
			if it.partial != "" {
				label += "<" + it.partial + ">"
			}
		}
		seg := label + " {" + strconv.Itoa(len(data)) + "}\r\n"
		ses.writeRaw([]byte(seg))
		ses.writeRaw(data)
		ses.writeRaw([]byte("\r\n"))
		if i < len(literals)-1 {
			ses.writeRaw([]byte(" "))
		}
	}
	ses.writeRaw([]byte(body + "\r\n"))
	_ = ses.w.Flush()
	return nil
}

// tree 返回消息的 MIME 解析树(带缓存)。
func (ses *session) tree(ms *msgState) (*mimePart, error) {
	if t, ok := ses.mbox.trees[ms.m.ID]; ok {
		return t, nil
	}
	data, err := ses.srv.Storage.GetMessage(ses.domainName, ses.localPart, ms.m.MaildirRel)
	if err != nil {
		return nil, err
	}
	t := parseMIMETree(data)
	ses.mbox.trees[ms.m.ID] = t
	return t, nil
}

// fetchBody 提取 FETCH literal 数据项的内容。
func (ses *session) fetchBody(ms *msgState, it fetchItem) ([]byte, error) {
	data, err := ses.srv.Storage.GetMessage(ses.domainName, ses.localPart, ms.m.MaildirRel)
	if err != nil {
		return nil, err
	}
	tree, err := ses.tree(ms)
	if err != nil {
		return nil, err
	}
	out := extractSection(tree, it.section, data)
	if it.partial != "" {
		offset, count, perr := parsePartial(it.partial, len(out))
		if perr != nil {
			return nil, perr
		}
		out = out[offset : offset+count]
	}
	return out, nil
}

// parsePartial 解析部分获取 <offset.octets>,返回起止范围。
func parsePartial(s string, size int) (int, int, error) {
	offset := 0
	count := size
	var err error
	if i := strings.IndexByte(s, '.'); i >= 0 {
		offset, err = strconv.Atoi(strings.TrimSpace(s[:i]))
		if err != nil || offset < 0 {
			return 0, 0, fmt.Errorf("无效的偏移: %s", s)
		}
		if i+1 < len(s) {
			count, err = strconv.Atoi(strings.TrimSpace(s[i+1:]))
			if err != nil || count < 0 {
				return 0, 0, fmt.Errorf("无效的长度: %s", s)
			}
		}
	} else {
		offset, err = strconv.Atoi(strings.TrimSpace(s))
		if err != nil || offset < 0 {
			return 0, 0, fmt.Errorf("无效的偏移: %s", s)
		}
	}
	if offset > size {
		offset = size
	}
	if offset+count > size {
		count = size - offset
	}
	return offset, count, nil
}

// extractSection 按 IMAP section 语法提取邮件内容:
// ""/空=全文, HEADER, TEXT, HEADER.FIELDS(...), HEADER.FIELDS.NOT(...),
// 数字 part(1 / 1.2 / 1.HEADER / 1.TEXT / 1.MIME)。
func extractSection(tree *mimePart, section string, full []byte) []byte {
	sec := strings.ToUpper(strings.TrimSpace(section))
	if sec == "" || sec == "TEXT" && tree.num == "" {
		if sec == "TEXT" {
			// 整封邮件的正文
			hd, sep := findHeaderEnd(full)
			if hd < 0 {
				return nil
			}
			return full[hd+sep:]
		}
		return full
	}

	// 数字 part 前缀:如 "1.HEADER"、"1.2"
	partNum := ""
	rest := sec
	if i := strings.IndexAny(sec, ". "); i >= 0 {
		if _, err := strconv.Atoi(sec[:i]); err == nil {
			partNum = sec[:i]
			rest = sec[i+1:]
			// 找完整 part 编号:如 "1.2.HEADER" → part "1.2", rest "HEADER"
			for {
				ni := strings.IndexAny(rest, ". ")
				if ni < 0 {
					break
				}
				if _, err := strconv.Atoi(rest[:ni]); err == nil {
					partNum += "." + rest[:ni]
					rest = rest[ni+1:]
				} else {
					break
				}
			}
		}
	} else if _, err := strconv.Atoi(sec); err == nil {
		partNum = sec
		rest = ""
	}

	p := tree
	if partNum != "" {
		p = tree.findPart(partNum)
		if p == nil {
			return nil
		}
	}

	switch rest {
	case "":
		return p.rawBytes()
	case "HEADER":
		return p.headerBytes()
	case "TEXT":
		return p.textBytes()
	case "MIME":
		return p.headerBytes()
	default:
		if strings.HasPrefix(rest, "HEADER.FIELDS ") {
			fields := strings.Trim(rest[len("HEADER.FIELDS "):], "() \t")
			return filterHeader(p.headerBytes(), fields, false)
		}
		if strings.HasPrefix(rest, "HEADER.FIELDS.NOT ") {
			fields := strings.Trim(rest[len("HEADER.FIELDS.NOT "):], "() \t")
			return filterHeader(p.headerBytes(), fields, true)
		}
		return nil
	}
}

// filterHeader 按字段名列表过滤头部(not=true 时排除这些字段)。
func filterHeader(header []byte, fields string, not bool) []byte {
	keep := map[string]bool{}
	for _, f := range strings.Fields(fields) {
		keep[strings.ToLower(strings.Trim(f, "\""))] = true
	}
	var out []byte
	for _, line := range splitCRLF(string(header)) {
		if line == "" {
			continue
		}
		if line[0] == ' ' || line[0] == '\t' {
			// 折叠行跟随上一字段
			if len(out) > 0 {
				out = append(out, line...)
				out = append(out, '\r', '\n')
			}
			continue
		}
		colon := strings.IndexByte(line, ':')
		if colon < 0 {
			continue
		}
		name := strings.ToLower(strings.TrimSpace(line[:colon]))
		if keep[name] != not {
			out = append(out, line...)
			out = append(out, '\r', '\n')
		}
	}
	return out
}

// buildEnvelope 构建 ENVELOPE(RFC 3501 7.4.2)。
func (ses *session) buildEnvelope(ms *msgState) (string, error) {
	data, err := ses.srv.Storage.GetMessage(ses.domainName, ses.localPart, ms.m.MaildirRel)
	if err != nil {
		return "", err
	}
	reader, err := mail.CreateReader(strings.NewReader(string(data)))
	if err != nil {
		// 解析失败时用索引元数据兜底
		return ses.envelopeFromMeta(ms), nil
	}
	h := reader.Header

	date := h.Get("Date")
	subject := h.Get("Subject")
	msgID := h.Get("Message-Id")
	inReplyTo := h.Get("In-Reply-To")

	addr := func(field string) string {
		list, err := h.AddressList(field)
		if err != nil {
			return ""
		}
		return encodeAddressList(list)
	}
	from := addr("From")
	sender := addr("Sender")
	replyTo := addr("Reply-To")
	to := addr("To")
	cc := addr("Cc")

	env := fmt.Sprintf("(%s %s %s %s %s %s %s NIL %s %s)",
		encodeNString(date), encodeNString(subject), from, sender, replyTo,
		to, cc, inReplyTo, msgID)
	// 字段:date subject from sender reply-to to cc bcc(NIL) in-reply-to message-id
	return env, nil
}

// envelopeFromMeta 用索引元数据构建简化的 ENVELOPE(邮件原文无法解析时)。
func (ses *session) envelopeFromMeta(ms *msgState) string {
	date := ms.m.Date.Format("2 Jan 2006 15:04:05 -0700")
	from := "NIL"
	if ms.m.FromAddress != "" {
		from = encodeSingleAddress(ms.m.FromName, ms.m.FromAddress)
	}
	to := "NIL"
	if ms.m.ToAddresses != "" {
		to = encodeAddrCSV(ms.m.ToAddresses)
	}
	return fmt.Sprintf("(%s %s %s NIL NIL %s NIL NIL NIL %s)",
		encodeNString(date), encodeNString(ms.m.Subject), from, to, encodeNString(ms.m.MessageID))
}

// encodeAddressList 编码 go-message 的地址列表为 IMAP address 结构。
func encodeAddressList(list []*mail.Address) string {
	if len(list) == 0 {
		return "NIL"
	}
	var parts []string
	for _, a := range list {
		parts = append(parts, encodeSingleAddress(a.Name, a.Address))
	}
	return "(" + strings.Join(parts, " ") + ")"
}

// encodeAddrCSV 编码逗号分隔的地址串(兜底用)。
func encodeAddrCSV(s string) string {
	var parts []string
	for _, a := range strings.Split(s, ",") {
		parts = append(parts, encodeSingleAddress("", strings.TrimSpace(a)))
	}
	return "(" + strings.Join(parts, " ") + ")"
}

// encodeSingleAddress 编码单个 IMAP address:("name" NIL "local" "domain")。
func encodeSingleAddress(name, addr string) string {
	local, domain := "", ""
	if at := strings.LastIndex(addr, "@"); at >= 0 {
		local, domain = addr[:at], addr[at+1:]
	}
	return fmt.Sprintf("(%s NIL %s %s)", encodeNString(name), encodeNString(local), encodeNString(domain))
}

// qEncode 对非 ASCII 字符串做 RFC 2047 Q 编码(供 ENVELOPE 使用)。
func qEncode(s string) string {
	if isASCII(s) {
		return s
	}
	return mime.QEncoding.Encode("utf-8", s)
}
