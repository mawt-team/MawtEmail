// Package ua 提供 User-Agent 解析能力,从 UA 字符串提取客户端类型、浏览器名和操作系统。
// 纯字符串匹配,无外部依赖。
package ua

import "strings"

// Info 是 User-Agent 解析结果。
type Info struct {
	ClientType string // "web" | "desktop" | "mobile" | "tablet"
	ClientName string // 浏览器/客户端名, 如 "Chrome 131"
	OSName     string // 操作系统, 如 "Windows 11"
}

// Parse 从 User-Agent 字符串解析客户端信息。
func Parse(ua string) Info {
	if ua == "" {
		return Info{ClientType: "web"}
	}

	info := Info{}

	// 1) 解析操作系统
	info.OSName = parseOS(ua)

	// 2) 判断设备类型
	info.ClientType = parseDeviceType(ua)

	// 3) 解析浏览器/客户端名
	info.ClientName = parseBrowser(ua)

	return info
}

// parseOS 从 UA 提取操作系统名称。
func parseOS(ua string) string {
	// Windows 系列(NT 版本号映射)
	if idx := strings.Index(ua, "Windows NT"); idx >= 0 {
		ver := extractVersion(ua[idx+11:])
		return "Windows " + ntVersionToName(ver)
	}
	if strings.Contains(ua, "Windows") {
		return "Windows"
	}

	// Android(先于 Linux 检测,因为 Android UA 也含 Linux)
	if idx := strings.Index(ua, "Android"); idx >= 0 {
		ver := extractVersion(ua[idx+8:])
		if ver != "" {
			return "Android " + ver
		}
		return "Android"
	}

	// iOS(iPhone/iPad)
	if strings.Contains(ua, "iPhone") || strings.Contains(ua, "iPad") {
		if idx := strings.Index(ua, "OS "); idx >= 0 {
			ver := extractVersion(ua[idx+3:])
			ver = strings.ReplaceAll(ver, "_", ".")
			if ver != "" {
				return "iOS " + ver
			}
		}
		return "iOS"
	}

	// macOS
	if strings.Contains(ua, "Mac OS X") || strings.Contains(ua, "Macintosh") {
		if idx := strings.Index(ua, "Mac OS X"); idx >= 0 {
			ver := extractVersion(ua[idx+8:])
			ver = strings.ReplaceAll(ver, "_", ".")
			if ver != "" {
				return "macOS " + ver
			}
		}
		return "macOS"
	}

	// Linux
	if strings.Contains(ua, "Linux") {
		return "Linux"
	}

	// Chrome OS
	if strings.Contains(ua, "CrOS") {
		return "Chrome OS"
	}

	return ""
}

// parseDeviceType 判断设备类型。
func parseDeviceType(ua string) string {
	// iPad → tablet(先于 mobile 检测,iPad UA 可能含 Mobile)
	if strings.Contains(ua, "iPad") {
		return "tablet"
	}
	// Android 平板
	if strings.Contains(ua, "Android") && !strings.Contains(ua, "Mobile") {
		return "tablet"
	}
	// 移动端
	if strings.Contains(ua, "Mobile") || strings.Contains(ua, "iPhone") ||
		strings.Contains(ua, "Android") || strings.Contains(ua, "Windows Phone") {
		return "mobile"
	}
	// 邮件客户端(Outlook/Thunderbird 等)归为桌面
	lower := strings.ToLower(ua)
	if strings.Contains(lower, "outlook") || strings.Contains(lower, "thunderbird") ||
		strings.Contains(lower, "applemail") || strings.Contains(lower, "mail/") {
		return "desktop"
	}
	// 默认 Web(桌面浏览器)
	if strings.Contains(ua, "Windows") || strings.Contains(ua, "Macintosh") ||
		strings.Contains(ua, "X11") || strings.Contains(ua, "Linux") {
		return "desktop"
	}
	return "web"
}

// parseBrowser 从 UA 提取浏览器/客户端名称(含主版本号)。
func parseBrowser(ua string) string {
	// 邮件客户端优先
	if name := matchToken(ua, "Thunderbird"); name != "" {
		return name
	}
	if name := matchToken(ua, "Outlook"); name != "" {
		return name
	}

	// 常见浏览器(按特异性排序,避免 Chrome 内核误判)
	// Edge(新版基于 Chromium)
	if name := matchToken(ua, "Edg"); name != "" {
		return strings.Replace(name, "Edg", "Edge", 1)
	}
	if name := matchToken(ua, "OPR"); name != "" {
		return strings.Replace(name, "OPR", "Opera", 1)
	}
	if name := matchToken(ua, "Vivaldi"); name != "" {
		return name
	}
	if name := matchToken(ua, "Brave"); name != "" {
		return name
	}
	// Firefox
	if name := matchToken(ua, "Firefox"); name != "" {
		return name
	}
	// Safari(排除 Chrome 内核的伪装)
	if strings.Contains(ua, "Safari") && !strings.Contains(ua, "Chrome") {
		if name := matchToken(ua, "Version"); name != "" {
			return "Safari " + versionOnly(name)
		}
		return "Safari"
	}
	// Chrome / Chromium
	if name := matchToken(ua, "Chrome"); name != "" {
		return name
	}
	if name := matchToken(ua, "Chromium"); name != "" {
		return name
	}
	// IE
	if name := matchToken(ua, "MSIE"); name != "" {
		return strings.Replace(name, "MSIE", "IE", 1)
	}
	if strings.Contains(ua, "Trident") {
		if name := matchToken(ua, "rv"); name != "" {
			return "IE " + versionOnly(name)
		}
		return "IE"
	}

	// Node/Python/PowerShell 等 HTTP 客户端
	for _, tok := range []string{"node", "Python", "Go-http-client", "curl", "PowerShell", "Java"} {
		if name := matchToken(ua, tok); name != "" {
			return name
		}
	}

	return ""
}

// matchToken 在 UA 中查找 "Token/version" 或 "Token version" 格式,返回 "Name MajorVer"。
func matchToken(ua, token string) string {
	idx := strings.Index(ua, token)
	if idx < 0 {
		return ""
	}
	rest := ua[idx+len(token):]
	if len(rest) == 0 {
		return token
	}
	// 跳过 / 或空格
	if rest[0] == '/' || rest[0] == ' ' {
		rest = rest[1:]
	}
	ver := extractVersion(rest)
	if ver != "" {
		major := majorVersion(ver)
		return token + " " + major
	}
	return token
}

// extractVersion 从字符串开头提取版本号(x.y.z 格式,只取数字和点)。
func extractVersion(s string) string {
	var b strings.Builder
	for _, c := range s {
		if (c >= '0' && c <= '9') || c == '.' || c == '_' {
			b.WriteRune(c)
		} else {
			break
		}
	}
	return b.String()
}

// majorVersion 取版本号的主版本(第一个 . 之前的部分)。
func majorVersion(ver string) string {
	if i := strings.IndexAny(ver, "._"); i > 0 {
		return ver[:i]
	}
	return ver
}

// versionOnly 从 "Name version" 中提取 version 部分。
func versionOnly(s string) string {
	if i := strings.LastIndex(s, " "); i >= 0 {
		return s[i+1:]
	}
	return s
}

// ntVersionToName 将 Windows NT 版本号映射为友好名称。
func ntVersionToName(ntVer string) string {
	major := majorVersion(ntVer)
	switch major {
	case "10":
		return "10/11"
	case "6":
		sub := ntVer
		if len(ntVer) >= 3 {
			sub = ntVer[:3]
		}
		switch sub {
		case "6.3":
			return "8.1"
		case "6.2":
			return "8"
		case "6.1":
			return "7"
		case "6.0":
			return "Vista"
		}
		return "NT " + ntVer
	case "5":
		return "XP"
	default:
		if ntVer != "" {
			return ntVer
		}
		return ""
	}
}
