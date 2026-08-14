package imap

import (
	"bytes"
	"mime"
	"strconv"
	"strings"
)

// mimePart 是解析后的 MIME 实体树节点,保留原始字节供 BODY[section] 提取。
type mimePart struct {
	num        string   // part 编号,如 "1"、"1.2"(根为空)
	mediaType  string   // 小写,如 "text/plain"
	subType    string   // 如 "plain"
	params     map[string]string
	header     []byte   // 原始头部字节(不含分隔空行)
	body       []byte   // 原始 body 字节(未解码;multipart 时为含边界完整内容)
	cte        string   // Content-Transfer-Encoding
	id         string   // Content-ID(去尖括号)
	desc       string   // Content-Description
	disp       string   // Content-Disposition 值(小写)
	dispParams map[string]string
	children   []*mimePart
}

// maxMIMEDepth 是 MIME 实体树的最大嵌套深度,防深度嵌套邮件触发过深递归(栈/内存耗尽)。
const maxMIMEDepth = 50

// parseMIMETree 解析邮件原始字节为 MIME 实体树。
func parseMIMETree(data []byte) *mimePart {
	root := &mimePart{mediaType: "message", subType: "rfc822", body: data}
	buildPart(root, data, "", 0)
	return root
}

// buildPart 解析一个实体的头部与正文,并递归处理 multipart 子实体。
// num 是父实体已分配的编号前缀;直接子实体编号为 num+".n";depth 为当前嵌套深度。
func buildPart(p *mimePart, data []byte, num string, depth int) {
	p.num = num
	hd, sep := findHeaderEnd(data)
	if hd < 0 {
		p.body = data
		return
	}
	p.header = data[:hd]
	p.body = data[hd+sep:]

	// 解析关键头部
	headerStr := string(p.header)
	ct := headerValue(headerStr, "Content-Type")
	mediaType, params, _ := mime.ParseMediaType(ct)
	if mediaType == "" {
		mediaType = "text/plain"
	}
	mediaType = strings.ToLower(mediaType)
	p.mediaType = mediaType
	p.subType = ""
	if i := strings.IndexByte(mediaType, '/'); i >= 0 {
		p.subType = mediaType[i+1:]
	}
	p.params = params
	p.cte = strings.ToLower(strings.TrimSpace(headerValue(headerStr, "Content-Transfer-Encoding")))
	if p.cte == "" {
		p.cte = "7bit"
	}
	p.id = strings.Trim(headerValue(headerStr, "Content-ID"), "<>")
	p.desc = headerValue(headerStr, "Content-Description")
	disp, dispParams, _ := mime.ParseMediaType(headerValue(headerStr, "Content-Disposition"))
	p.disp = strings.ToLower(disp)
	p.dispParams = dispParams

	// multipart:按 boundary 切分子实体(深度超限不再展开,防恶意深层嵌套耗尽栈)
	if strings.HasPrefix(mediaType, "multipart/") && depth < maxMIMEDepth {
		boundary := params["boundary"]
		if boundary == "" {
			return
		}
		parts := splitByBoundary(p.body, boundary)
		for i, part := range parts {
			child := &mimePart{}
			childNum := strconv.Itoa(i + 1)
			if num != "" {
				childNum = num + "." + childNum
			}
			buildPart(child, part, childNum, depth+1)
			p.children = append(p.children, child)
		}
	}
}

// findHeaderEnd 定位头部与正文的分隔空行,返回分隔起始索引与分隔符长度
// (\r\n\r\n 为 4、\n\n 为 2;找不到返回 -1,0)。
func findHeaderEnd(data []byte) (int, int) {
	// 优先 \r\n\r\n,兼容仅 \n 的邮件
	if i := bytes.Index(data, []byte("\r\n\r\n")); i >= 0 {
		return i, 4
	}
	if i := bytes.Index(data, []byte("\n\n")); i >= 0 {
		return i, 2
	}
	return -1, 0
}

// headerValue 从原始头部文本取字段值(处理折叠行,取第一行)。
func headerValue(header, name string) string {
	name = strings.ToLower(name) + ":"
	lines := splitCRLF(header)
	for i, line := range lines {
		if !strings.HasPrefix(strings.ToLower(line), name) {
			continue
		}
		val := strings.TrimSpace(line[len(name):])
		// 收集后续折叠行(以空格/制表符开头)
		for j := i + 1; j < len(lines); j++ {
			if lines[j] != "" && (lines[j][0] == ' ' || lines[j][0] == '\t') {
				val += " " + strings.TrimSpace(lines[j])
			} else {
				break
			}
		}
		return val
	}
	return ""
}

// splitCRLF 按行切分(兼容 \r\n 与 \n)。
func splitCRLF(s string) []string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	return strings.Split(s, "\n")
}

// splitByBoundary 按 MIME boundary 切分 multipart 正文,返回各子实体原始字节。
func splitByBoundary(body []byte, boundary string) [][]byte {
	var parts [][]byte
	start := -1
	boundaryLine := "--" + boundary
	// 逐行扫描(保留原始字节,兼容 \r\n / \n)
	i := 0
	for i <= len(body) {
		lineEnd := bytes.IndexByte(body[i:], '\n')
		var line []byte
		if lineEnd < 0 {
			line = body[i:]
			i = len(body) + 1
		} else {
			line = body[i : i+lineEnd]
			i += lineEnd + 1
		}
		trimmed := bytes.TrimRight(line, "\r")
		if !bytes.HasPrefix(trimmed, []byte(boundaryLine)) {
			continue
		}
		// 结束边界:--boundary--
		if bytes.HasPrefix(trimmed[len(boundaryLine):], []byte("--")) {
			if start >= 0 {
				parts = append(parts, body[start:])
			}
			break
		}
		if start >= 0 {
			// 前一实体结束于上一个边界行(去掉边界前的 CRLF)
			end := i - lineEnd - 1
			if end >= start {
				seg := body[start:end]
				seg = bytes.TrimSuffix(seg, []byte("\r\n"))
				seg = bytes.TrimSuffix(seg, []byte("\n"))
				parts = append(parts, seg)
			}
		}
		start = i // 当前实体从边界行之后开始
	}
	return parts
}

// findPart 按 part 编号查找节点,如 "1.2";空串返回根。
func (p *mimePart) findPart(num string) *mimePart {
	if num == "" {
		return p
	}
	for _, c := range p.children {
		if c.num == num {
			return c
		}
		if strings.HasPrefix(c.num, num+".") {
			return c.findPart(num)
		}
	}
	return nil
}

// rawBytes 返回实体的原始字节(头部 + 分隔 + 正文),即 BODY[<num>] 的内容。
func (p *mimePart) rawBytes() []byte {
	if p.mediaType == "message/rfc822" && p.num == "" {
		return p.body // 根节点直接是整封邮件
	}
	var buf bytes.Buffer
	buf.Write(p.header)
	if len(p.header) > 0 {
		buf.WriteString("\r\n")
	}
	buf.Write(p.body)
	return buf.Bytes()
}

// headerBytes 返回实体头部原始字节。
func (p *mimePart) headerBytes() []byte {
	return p.header
}

// textBytes 返回实体正文原始字节。
func (p *mimePart) textBytes() []byte {
	return p.body
}

// lineCount 统计字节中的行数(用于 BODYSTRUCTURE lines 字段)。
func lineCount(b []byte) int {
	n := 1
	for _, c := range b {
		if c == '\n' {
			n++
		}
	}
	return n
}

// bodystructure 生成实体的 BODYSTRUCTURE 文本(RFC 3501 6.4.5 节)。
// 叶节点:("type" "subtype" ("param" "value"...) "id" "desc" "enc" size [lines] [disposition])
// multipart:(child1 child2 ... "subtype")
func (p *mimePart) bodystructure() string {
	if len(p.children) > 0 {
		var kids []string
		for _, c := range p.children {
			kids = append(kids, c.bodystructure())
		}
		kids = append(kids, `"`+p.subType+`"`)
		return "(" + strings.Join(kids, " ") + ")"
	}

	params := "NIL"
	if len(p.params) > 0 {
		var kv []string
		for k, v := range p.params {
			kv = append(kv, `"`+k+`" "`+escapeQuote(v)+`"`)
		}
		params = "(" + strings.Join(kv, " ") + ")"
	}

	id := "NIL"
	if p.id != "" {
		id = `"` + escapeQuote(p.id) + `"`
	}
	desc := "NIL"
	if p.desc != "" {
		desc = `"` + escapeQuote(p.desc) + `"`
	}

	typ := p.mediaType
	if i := strings.IndexByte(typ, '/'); i >= 0 {
		typ = typ[:i]
	}
	size := strconv.Itoa(len(p.body))
	fields := []string{`"` + typ + `"`, `"` + p.subType + `"`,
		params, id, desc, `"` + p.cte + `"`, size}

	// text/* 附行数(客户端用于显示附件/正文)
	if strings.HasPrefix(p.mediaType, "text/") {
		fields = append(fields, strconv.Itoa(lineCount(p.body)))
	}
	// 附件带 disposition
	if p.disp != "" {
		var kv []string
		for k, v := range p.dispParams {
			kv = append(kv, `"`+k+`" "`+escapeQuote(v)+`"`)
		}
		disp := `"` + p.disp + `"`
		if len(kv) > 0 {
			disp += " (" + strings.Join(kv, " ") + ")"
		}
		fields = append(fields, "("+disp+")")
	}
	return "(" + strings.Join(fields, " ") + ")"
}
