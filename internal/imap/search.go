package imap

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// search 处理 SEARCH <keys>(byUID 时输出 UID 并按 UID 集合匹配)。
func (ses *session) search(tag, arg string, byUID bool) {
	if ses.mbox == nil {
		ses.no(tag, "尚未选择文件夹")
		return
	}
	keys, err := tokenizeSearch(arg)
	if err != nil {
		ses.bad(tag, "搜索参数格式错误")
		return
	}
	// 跳过可选 CHARSET 参数
	if len(keys) > 1 && strings.EqualFold(keys[0], "CHARSET") {
		keys = keys[2:]
	}
	p := &searchParser{toks: keys, ses: ses}
	pred, err := p.parse()
	if err != nil {
		ses.bad(tag, "不支持的搜索条件")
		return
	}

	var results []string
	for i, ms := range ses.mbox.msgs {
		if !pred(i+1, ms) {
			continue
		}
		if byUID {
			results = append(results, strconv.FormatInt(ms.m.ID, 10))
		} else {
			results = append(results, strconv.Itoa(i+1))
		}
	}
	if len(results) == 0 {
		ses.reply("* SEARCH")
	} else {
		ses.reply("* SEARCH " + strings.Join(results, " "))
	}
	ses.ok(tag, "SEARCH completed")
}

// searchParser 是搜索键的递归下降解析器。
type searchParser struct {
	toks []string
	pos  int
	ses  *session // 读取原文(HEADER 键)用
}

// peek 查看当前 token。
func (p *searchParser) peek() (string, bool) {
	if p.pos >= len(p.toks) {
		return "", false
	}
	return p.toks[p.pos], true
}

// next 取当前 token 并前进。
func (p *searchParser) next() (string, bool) {
	t, ok := p.peek()
	if ok {
		p.pos++
	}
	return t, ok
}

// parse 解析一组搜索键(隐式 AND)。
func (p *searchParser) parse() (searchPred, error) {
	var preds []searchPred
	for {
		t, ok := p.peek()
		if !ok {
			break
		}
		if t == ")" {
			break
		}
		pred, err := p.parseKey()
		if err != nil {
			return nil, err
		}
		preds = append(preds, pred)
	}
	if len(preds) == 0 {
		return nil, errors.New("空搜索条件")
	}
	return func(seq int, ms *msgState) bool {
		for _, pr := range preds {
			if !pr(seq, ms) {
				return false
			}
		}
		return true
	}, nil
}

// searchPred 是搜索谓词:入参为 1 基序号与消息状态。
type searchPred func(seq int, ms *msgState) bool

// parseKey 解析单个搜索键。
func (p *searchParser) parseKey() (searchPred, error) {
	t, ok := p.next()
	if !ok {
		return nil, errors.New("缺少搜索键")
	}
	up := strings.ToUpper(t)
	switch up {
	case "ALL":
		return func(int, *msgState) bool { return true }, nil
	case "SEEN":
		return func(_ int, ms *msgState) bool { return ms.m.IsRead }, nil
	case "UNSEEN":
		return func(_ int, ms *msgState) bool { return !ms.m.IsRead }, nil
	case "FLAGGED":
		return func(_ int, ms *msgState) bool { return ms.m.Starred }, nil
	case "UNFLAGGED":
		return func(_ int, ms *msgState) bool { return !ms.m.Starred }, nil
	case "DELETED":
		return func(_ int, ms *msgState) bool { return ms.deleted }, nil
	case "UNDELETED":
		return func(_ int, ms *msgState) bool { return !ms.deleted }, nil
	case "NEW":
		return func(_ int, ms *msgState) bool { return !ms.m.IsRead }, nil
	case "OLD", "RECENT":
		return func(_ int, ms *msgState) bool { return ms.m.IsRead }, nil
	case "ANSWERED":
		return func(_ int, ms *msgState) bool { return ms.m.Answered }, nil
	case "UNANSWERED":
		return func(_ int, ms *msgState) bool { return !ms.m.Answered }, nil
	case "DRAFT":
		// 草稿即 drafts 文件夹中的邮件(不单独持久化标志,文件夹语义即 DRAFT)
		return func(_ int, ms *msgState) bool { return ms.m.Folder == "drafts" }, nil
	case "UNDRAFT":
		return func(_ int, ms *msgState) bool { return ms.m.Folder != "drafts" }, nil
	case "SUBJECT", "FROM", "TO", "CC", "BODY", "TEXT":
		s, err := p.argString()
		if err != nil {
			return nil, err
		}
		field := up
		return func(_ int, ms *msgState) bool {
			hay := ""
			switch field {
			case "SUBJECT":
				hay = ms.m.Subject
			case "FROM":
				hay = ms.m.FromAddress + " " + ms.m.FromName
			case "TO":
				hay = ms.m.ToAddresses
			case "CC":
				hay = ms.m.CcAddresses
			case "BODY", "TEXT":
				hay = ms.m.BodyText
			}
			return containsFold(hay, s)
		}, nil
	case "HEADER":
		f, err := p.argString()
		if err != nil {
			return nil, err
		}
		v, err := p.argString()
		if err != nil {
			return nil, err
		}
		return func(_ int, ms *msgState) bool {
			// 常用头部直接用索引元数据,其余读取原文
			switch strings.ToLower(f) {
			case "subject":
				return containsFold(ms.m.Subject, v)
			case "from":
				return containsFold(ms.m.FromAddress+" "+ms.m.FromName, v)
			case "to":
				return containsFold(ms.m.ToAddresses, v)
			case "message-id":
				return containsFold(ms.m.MessageID, v)
			}
			data, err := p.ses.srv.Storage.GetMessage(p.ses.domainName, p.ses.localPart, ms.m.MaildirRel)
			if err != nil {
				return false
			}
			return containsFold(headerValue(string(data[:headerEndOrAll(data)]), f), v)
		}, nil
	case "SINCE", "BEFORE", "ON":
		d, err := p.argDate()
		if err != nil {
			return nil, err
		}
		return func(_ int, ms *msgState) bool {
			date := ms.m.Date
			switch up {
			case "SINCE":
				return date.Year() > d.Year() || date.Year() == d.Year() && date.YearDay() >= d.YearDay()
			case "BEFORE":
				return date.Year() < d.Year() || date.Year() == d.Year() && date.YearDay() < d.YearDay()
			default: // ON
				return date.Year() == d.Year() && date.YearDay() == d.YearDay()
			}
		}, nil
	case "UID":
		s, err := p.argString()
		if err != nil {
			return nil, err
		}
		return func(_ int, ms *msgState) bool {
			matched, err := matchUIDSet(s, []*msgState{ms})
			return err == nil && len(matched) > 0
		}, nil
	case "LARGER", "SMALLER":
		s, err := p.argString()
		if err != nil {
			return nil, err
		}
		n, err := strconv.ParseInt(s, 10, 64)
		if err != nil {
			return nil, err
		}
		if up == "LARGER" {
			return func(_ int, ms *msgState) bool { return ms.m.SizeBytes > n }, nil
		}
		return func(_ int, ms *msgState) bool { return ms.m.SizeBytes < n }, nil
	case "NOT":
		pred, err := p.parseKey()
		if err != nil {
			return nil, err
		}
		return func(seq int, ms *msgState) bool { return !pred(seq, ms) }, nil
	case "OR":
		a, err := p.parseKey()
		if err != nil {
			return nil, err
		}
		b, err := p.parseKey()
		if err != nil {
			return nil, err
		}
		return func(seq int, ms *msgState) bool { return a(seq, ms) || b(seq, ms) }, nil
	case "AND":
		a, err := p.parseKey()
		if err != nil {
			return nil, err
		}
		b, err := p.parseKey()
		if err != nil {
			return nil, err
		}
		return func(seq int, ms *msgState) bool { return a(seq, ms) && b(seq, ms) }, nil
	case "(":
		pred, err := p.parse()
		if err != nil {
			return nil, err
		}
		if t, _ := p.next(); t != ")" {
			return nil, errors.New("缺少右括号")
		}
		return pred, nil
	case ")":
		return nil, errors.New("多余的右括号")
	default:
		return nil, fmt.Errorf("未知搜索键: %s", t)
	}
}

// argString 取一个字符串参数(引号或裸串)。
func (p *searchParser) argString() (string, error) {
	t, ok := p.next()
	if !ok {
		return "", errors.New("缺少参数")
	}
	return strings.Trim(t, "\""), nil
}

// argDate 取日期参数(IMAP date 格式:dd-Mon-yyyy)。
func (p *searchParser) argDate() (time.Time, error) {
	t, err := p.argString()
	if err != nil {
		return time.Time{}, err
	}
	d, err := time.Parse("2-Jan-2006", t)
	if err != nil {
		return time.Time{}, err
	}
	return d, nil
}

// tokenizeSearch 把搜索命令参数切为 token:空白分隔,引号串整体保留,括号独立。
func tokenizeSearch(arg string) ([]string, error) {
	var out []string
	i := 0
	for i < len(arg) {
		for i < len(arg) && (arg[i] == ' ' || arg[i] == '\t') {
			i++
		}
		if i >= len(arg) {
			break
		}
		switch arg[i] {
		case '(':
			out = append(out, "(")
			i++
			continue
		case ')':
			out = append(out, ")")
			i++
			continue
		case '"':
			var sb strings.Builder
			i++
			closed := false
			for i < len(arg) {
				if arg[i] == '\\' && i+1 < len(arg) {
					sb.WriteByte(arg[i+1])
					i += 2
					continue
				}
				if arg[i] == '"' {
					i++
					closed = true
					break
				}
				sb.WriteByte(arg[i])
				i++
			}
			if !closed {
				return nil, errors.New("未闭合的引号")
			}
			out = append(out, sb.String())
		default:
			j := i
			for j < len(arg) && arg[j] != ' ' && arg[j] != '\t' &&
				arg[j] != '(' && arg[j] != ')' {
				j++
			}
			out = append(out, arg[i:j])
			i = j
		}
	}
	return out, nil
}

// containsFold 大小写不敏感的子串匹配。
func containsFold(hay, needle string) bool {
	return strings.Contains(strings.ToLower(hay), strings.ToLower(needle))
}

// headerEndOrAll 返回头部结束位置(找不到时返回全文长度)。
func headerEndOrAll(data []byte) int {
	if i, _ := findHeaderEnd(data); i >= 0 {
		return i
	}
	return len(data)
}
