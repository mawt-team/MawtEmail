package smtp

import (
	"encoding/base64"
	"errors"
	"strings"
)

// parsePath 解析 MAIL FROM:<addr> / RCPT TO:<addr> 参数,兼容无尖括号与 ESMTP 参数。
func parsePath(arg string) (string, error) {
	arg = strings.TrimSpace(arg)
	arg = strings.TrimPrefix(arg, "FROM:")
	arg = strings.TrimPrefix(arg, "TO:")
	arg = strings.TrimSpace(arg)

	// 剥离 ESMTP 扩展参数(如 MAIL FROM:<a@b> BODY=8BITMIME SIZE=12345)
	if idx := strings.IndexAny(arg, " \t"); idx >= 0 {
		arg = arg[:idx]
	}

	if !strings.HasPrefix(arg, "<") {
		// 部分客户端省略尖括号
		arg = "<" + arg
	}
	if !strings.HasSuffix(arg, ">") {
		arg = arg + ">"
	}
	addr := strings.TrimSuffix(strings.TrimPrefix(arg, "<"), ">")
	addr = strings.TrimSpace(addr)
	// 拒绝空白、尖括号与 CR/LF:地址后续会拼入自动回复等邮件头,CR/LF 会破坏头结构
	if addr == "" || strings.ContainsAny(addr, " \t<>\r\n") {
		return "", errors.New("非法地址")
	}
	if !strings.Contains(addr, "@") {
		return "", errors.New("缺少 @")
	}
	return addr, nil
}

// parseMailParams 解析 MAIL FROM/RCPT TO 行,返回 (地址, ESMTP 参数map)。
// 兼容 "FROM:<a@b>" 与 "FROM: <a@b>" 两种形式。
// 已通告能力:SIZE(预检邮件大小)、BODY=8BITMIME(数据字节原样保存,参数无需生效);
// 未实现的 DSN(RFC 3461)参数 RET/NOTIFY/ORCPT/ENVID 宽容接受但不生效
// (与多数 MTA 一致:不拒绝携带未知参数的消息,避免破坏客户端)。
func parseMailParams(arg string) (string, map[string]string, error) {
	arg = strings.TrimSpace(arg)
	arg = strings.TrimPrefix(arg, "FROM:")
	arg = strings.TrimPrefix(arg, "TO:")
	arg = strings.TrimSpace(arg)

	// 地址可能以 <a@b> 或裸 a@b 出现,先定位地址结束位置
	addrPart, paramPart := arg, ""
	if strings.HasPrefix(arg, "<") {
		if i := strings.IndexByte(arg, '>'); i >= 0 {
			addrPart, paramPart = arg[:i+1], arg[i+1:]
		}
	} else if i := strings.IndexAny(arg, " \t"); i >= 0 {
		addrPart, paramPart = arg[:i], arg[i:]
	}
	addr, err := parsePath(addrPart)
	if err != nil {
		return "", nil, err
	}
	params := map[string]string{}
	for _, f := range strings.Fields(paramPart) {
		kv := strings.SplitN(f, "=", 2)
		key := strings.ToUpper(strings.TrimSpace(kv[0]))
		val := ""
		if len(kv) == 2 {
			val = strings.TrimSpace(kv[1])
		}
		params[key] = val
	}
	return addr, params, nil
}

// decodePlain 解码 AUTH PLAIN [base64(\0user\0pass)]。
func decodePlain(payload string) (string, string, error) {
	raw, err := decodeBase64(payload)
	if err != nil {
		return "", "", err
	}
	parts := strings.Split(string(raw), "\x00")
	// 允许格式:authzid\0authcid\0passwd
	if len(parts) != 3 {
		return "", "", errors.New("PLAIN 格式错误")
	}
	return parts[1], parts[2], nil
}

// decodeBase64 解码 base64 字符串。
func decodeBase64(s string) (string, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "", errors.New("空 base64")
	}
	raw, err := base64.StdEncoding.DecodeString(s)
	if err != nil {
		return "", err
	}
	return string(raw), nil
}
