package api

import (
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/mawtemail/mawtemail/internal/auth"
	"github.com/mawtemail/mawtemail/internal/domain"
	"github.com/mawtemail/mawtemail/internal/store"
)

// CalDAV 协议暴露(RFC 4791 最小可用子集):
// HTTP Basic 认证(邮箱+密码),单日历模型 /caldav/{email}/calendar/。
// 支持 OPTIONS / PROPFIND(Depth 0/1) / REPORT calendar-multiget / GET / PUT / DELETE。
// 注:Basic 认证仅校验邮箱+密码,启用 2FA 的账户同样可用(与 Web 登录的 2FA 流程互不影响);
// 客户端密码即邮箱密码,无应用专用登录机制。

const caldavProdID = "-//MawtEmail//CalDAV//EN"

// caldavUser 校验 Basic 认证并返回用户与域名(邮箱+密码,校验激活状态)。
// 与 Web 登录共用同一套 IP 爆破防护(登录限流+连续失败锁定)。
func (s *Server) caldavUser(r *http.Request) (*domain.User, string, bool) {
	email, pass, ok := r.BasicAuth()
	if !ok {
		return nil, "", false
	}
	ip := s.clientIP(r)
	now := time.Now()
	if !s.limiter.allow(ip, now) {
		return nil, "", false
	}
	u, dom, err := s.store.GetUserByEmail(r.Context(), email)
	if err != nil || !u.IsActive {
		s.limiter.fail(ip, now)
		return nil, "", false
	}
	ok, err = auth.VerifyPassword(u.PasswordHash, pass)
	if err != nil || !ok {
		s.limiter.fail(ip, now)
		return nil, "", false
	}
	s.limiter.success(ip)
	return u, dom, true
}

func caldavUnauthorized(w http.ResponseWriter) {
	w.Header().Set("WWW-Authenticate", `Basic realm="MawtEmail CalDAV"`)
	http.Error(w, "Unauthorized", http.StatusUnauthorized)
}

// handleWellKnownCalDAV 重定向服务发现路径到日历主路径。
func (s *Server) handleWellKnownCalDAV(w http.ResponseWriter, r *http.Request) {
	u, dom, ok := s.caldavUser(r)
	if !ok {
		caldavUnauthorized(w)
		return
	}
	http.Redirect(w, r, "/caldav/"+u.LocalPart+"@"+dom+"/calendar/", http.StatusMovedPermanently)
}

// handleCalDAV 分发 CalDAV 请求(按路径段:principal / 日历集合 / 事件资源)。
func (s *Server) handleCalDAV(w http.ResponseWriter, r *http.Request) {
	u, dom, ok := s.caldavUser(r)
	if !ok {
		caldavUnauthorized(w)
		return
	}
	email := u.LocalPart + "@" + dom
	base := "/caldav/" + email
	calHome := base + "/calendar/"

	path := strings.TrimSuffix(r.URL.Path, "/")
	switch {
	case path == "/caldav" || path == base:
		// principal / 日历家集:都按 principal 集合应答
		if r.Method == http.MethodOptions {
			caldavOptions(w)
			return
		}
		if r.Method != "PROPFIND" {
			http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
			return
		}
		s.caldavPropfindPrincipal(w, r, email, calHome)
	case path == base+"/calendar":
		switch r.Method {
		case http.MethodOptions:
			caldavOptions(w)
		case "PROPFIND":
			s.caldavPropfindCalendar(w, r, u, calHome)
		case "REPORT":
			s.handleCalDAVReport(w, r, u, calHome)
		default:
			http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
		}
	default:
		// 事件资源:/caldav/{email}/calendar/{id}.ics
		rest, found := strings.CutPrefix(path, base+"/calendar/")
		if !found || !strings.HasSuffix(rest, ".ics") {
			http.NotFound(w, r)
			return
		}
		idStr := strings.TrimSuffix(rest, ".ics")
		id, err := strconv.ParseInt(idStr, 10, 64)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		s.caldavEvent(w, r, u, id, calHome+rest)
	}
}

func caldavOptions(w http.ResponseWriter) {
	w.Header().Set("DAV", "1, calendar-access")
	w.Header().Set("Allow", "OPTIONS, GET, PUT, DELETE, PROPFIND, REPORT")
	w.WriteHeader(http.StatusNoContent)
}

// caldavEvent 处理单个事件资源的 OPTIONS/PROPFIND/GET/PUT/DELETE。
func (s *Server) caldavEvent(w http.ResponseWriter, r *http.Request, u *domain.User, id int64, href string) {
	ctx := r.Context()
	switch r.Method {
	case http.MethodOptions:
		caldavOptions(w)
	case http.MethodGet, "PROPFIND":
		evs, err := s.store.ListCalendarEvents(ctx, u.ID, time.Unix(0, 0), time.Date(2100, 1, 1, 0, 0, 0, 0, time.UTC))
		if err != nil {
			http.Error(w, "Internal Error", http.StatusInternalServerError)
			return
		}
		var found *store.CalendarEvent
		for i := range evs {
			if evs[i].ID == id {
				found = &evs[i]
				break
			}
		}
		if found == nil {
			http.NotFound(w, r)
			return
		}
		if r.Method == http.MethodGet {
			w.Header().Set("Content-Type", "text/calendar; charset=utf-8")
			w.Header().Set("ETag", caldavETag(found))
			_, _ = w.Write([]byte(caldavToICS(found)))
			return
		}
		s.caldavMultistatus(w, []caldavRes{{
			Href:   href,
			ETag:   caldavETag(found),
			IsEvent: true,
			ICS:    caldavToICS(found),
		}})
	case http.MethodPut:
		data, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
		if err != nil {
			http.Error(w, "Bad Request", http.StatusBadRequest)
			return
		}
		ev, err := icsToEvent(string(data))
		if err != nil {
			http.Error(w, "Invalid iCalendar: "+err.Error(), http.StatusBadRequest)
			return
		}
		ev.UserID = u.ID
		// 已存在则更新,否则创建(URL 中的 id 不存在时自动新建)
		existing, _ := s.store.ListCalendarEvents(ctx, u.ID, time.Unix(0, 0), time.Date(2100, 1, 1, 0, 0, 0, 0, time.UTC))
		for i := range existing {
			if existing[i].ID == id {
				if _, err := s.store.UpdateCalendarEvent(ctx, u.ID, u.ID, id, ev); err != nil {
					http.Error(w, "Internal Error", http.StatusInternalServerError)
					return
				}
				w.Header().Set("ETag", caldavETag(ev))
				w.WriteHeader(http.StatusNoContent)
				return
			}
		}
		created, err := s.store.CreateCalendarEventAt(ctx, u.ID, id, ev)
		if err != nil {
			if errors.Is(err, store.ErrConflict) {
				http.Error(w, "Event resource conflict", http.StatusConflict)
				return
			}
			http.Error(w, "Internal Error", http.StatusInternalServerError)
			return
		}
		w.Header().Set("ETag", caldavETag(created))
		w.WriteHeader(http.StatusCreated)
	case http.MethodDelete:
		if err := s.store.DeleteCalendarEvent(ctx, u.ID, u.ID, id); err != nil {
			if err == store.ErrNotFound {
				http.NotFound(w, r)
				return
			}
			http.Error(w, "Internal Error", http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	default:
		http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
	}
}

// caldavPropfindPrincipal 应答 principal 集合的 PROPFIND。
func (s *Server) caldavPropfindPrincipal(w http.ResponseWriter, r *http.Request, email, calHome string) {
	principal := "/caldav/" + email + "/"
	res := caldavRes{Href: r.URL.Path, IsPrincipal: true, Principal: principal, CalHome: calHome}
	s.caldavMultistatus(w, []caldavRes{res})
}

// caldavPropfindCalendar 应答日历集合的 PROPFIND(Depth 1 时附事件列表)。
func (s *Server) caldavPropfindCalendar(w http.ResponseWriter, r *http.Request, u *domain.User, calHome string) {
	res := caldavRes{Href: calHome, IsCalendar: true}
	out := []caldavRes{res}
	if r.Header.Get("Depth") != "0" {
		evs, err := s.store.ListCalendarEvents(r.Context(), u.ID, time.Unix(0, 0), time.Date(2100, 1, 1, 0, 0, 0, 0, time.UTC))
		if err != nil {
			http.Error(w, "Internal Error", http.StatusInternalServerError)
			return
		}
		for i := range evs {
			out = append(out, caldavRes{
				Href:    fmt.Sprintf("%s%d.ics", calHome, evs[i].ID),
				ETag:    caldavETag(&evs[i]),
				IsEvent: true,
			})
		}
	}
	s.caldavMultistatus(w, out)
}

// handleCalDAVReport 处理 REPORT calendar-multiget(按 href 批量取事件数据)。
func (s *Server) handleCalDAVReport(w http.ResponseWriter, r *http.Request, u *domain.User, calHome string) {
	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		http.Error(w, "Bad Request", http.StatusBadRequest)
		return
	}
	evs, err := s.store.ListCalendarEvents(r.Context(), u.ID, time.Unix(0, 0), time.Date(2100, 1, 1, 0, 0, 0, 0, time.UTC))
	if err != nil {
		http.Error(w, "Internal Error", http.StatusInternalServerError)
		return
	}
	byID := make(map[int64]*store.CalendarEvent, len(evs))
	for i := range evs {
		byID[evs[i].ID] = &evs[i]
	}

	var out []caldavRes
	for _, href := range extractHrefs(string(body)) {
		name := href
		if i := strings.LastIndex(name, "/"); i >= 0 {
			name = name[i+1:]
		}
		id, err := strconv.ParseInt(strings.TrimSuffix(name, ".ics"), 10, 64)
		if err != nil {
			continue
		}
		if ev, ok := byID[id]; ok {
			out = append(out, caldavRes{Href: href, ETag: caldavETag(ev), IsEvent: true, ICS: caldavToICS(ev)})
		} else {
			out = append(out, caldavRes{Href: href, NotFound: true})
		}
	}
	s.caldavMultistatus(w, out)
}

// extractHrefs 从 REPORT 请求体中提取全部 href(忽略命名空间前缀差异)。
func extractHrefs(body string) []string {
	type hrefEl struct {
		Body string `xml:",chardata"`
	}
	// 用通用解析:匹配任意命名空间下的 href 元素
	var out []string
	dec := xml.NewDecoder(strings.NewReader(body))
	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		if se, ok := tok.(xml.StartElement); ok && se.Name.Local == "href" {
			var h hrefEl
			if err := dec.DecodeElement(&h, &se); err == nil {
				if v := strings.TrimSpace(h.Body); v != "" {
					out = append(out, v)
				}
			}
		}
	}
	return out
}

// caldavRes 是 multistatus 中的一个响应条目。
type caldavRes struct {
	Href          string
	ETag          string
	ICS           string
	IsPrincipal   bool
	IsCalendar    bool
	IsEvent       bool
	NotFound      bool
	Principal     string
	CalHome       string
}

// caldavMultistatus 输出 207 Multi-Status XML。
func (s *Server) caldavMultistatus(w http.ResponseWriter, ress []caldavRes) {
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="utf-8"?>` + "\n")
	b.WriteString(`<D:multistatus xmlns:D="DAV:" xmlns:C="urn:ietf:params:xml:ns:caldav">` + "\n")
	for _, r := range ress {
		b.WriteString("<D:response>\n")
		b.WriteString("<D:href>" + xmlEscape(r.Href) + "</D:href>\n")
		if r.NotFound {
			b.WriteString("<D:status>HTTP/1.1 404 Not Found</D:status>\n")
			b.WriteString("</D:response>\n")
			continue
		}
		b.WriteString("<D:propstat>\n<D:prop>\n")
		switch {
		case r.IsPrincipal:
			b.WriteString(`<D:resourcetype><D:principal/></D:resourcetype>` + "\n")
			b.WriteString("<D:displayname>MawtEmail</D:displayname>\n")
			b.WriteString(`<D:current-user-principal><D:href>` + xmlEscape(r.Principal) + `</D:href></D:current-user-principal>` + "\n")
			b.WriteString(`<C:calendar-home-set><D:href>` + xmlEscape(r.CalHome) + `</D:href></C:calendar-home-set>` + "\n")
		case r.IsCalendar:
			b.WriteString(`<D:resourcetype><D:collection/><C:calendar/></D:resourcetype>` + "\n")
			b.WriteString("<D:displayname>Calendar</D:displayname>\n")
			b.WriteString(`<C:supported-calendar-component-set><C:comp name="VEVENT"/></C:supported-calendar-component-set>` + "\n")
		case r.IsEvent:
			b.WriteString(`<D:resourcetype/>` + "\n")
			b.WriteString("<D:getetag>" + xmlEscape(r.ETag) + "</D:getetag>\n")
			b.WriteString("<D:getcontenttype>text/calendar; charset=utf-8</D:getcontenttype>\n")
			if r.ICS != "" {
				b.WriteString("<C:calendar-data>" + xmlEscape(r.ICS) + "</C:calendar-data>\n")
			}
		}
		b.WriteString("</D:prop>\n<D:status>HTTP/1.1 200 OK</D:status>\n</D:propstat>\n</D:response>\n")
	}
	b.WriteString("</D:multistatus>\n")
	w.Header().Set("Content-Type", "application/xml; charset=utf-8")
	w.WriteHeader(http.StatusMultiStatus)
	_, _ = w.Write([]byte(b.String()))
}

func xmlEscape(s string) string {
	var b strings.Builder
	_ = xml.EscapeText(&b, []byte(s))
	return b.String()
}

// caldavETag 生成事件 ETag(id + 起始时间,更新即变化)。
func caldavETag(e *store.CalendarEvent) string {
	return fmt.Sprintf(`"%d-%d"`, e.ID, e.StartAt.Unix())
}

// ---------------------------------------------------------------------------
// iCalendar 序列化/解析(最小实现:VEVENT 单事件)
// ---------------------------------------------------------------------------

// caldavToICS 把事件序列化为 VCALENDAR 文本。
func caldavToICS(e *store.CalendarEvent) string {
	var b strings.Builder
	b.WriteString("BEGIN:VCALENDAR\r\n")
	b.WriteString("VERSION:2.0\r\n")
	b.WriteString("PRODID:" + caldavProdID + "\r\n")
	b.WriteString("CALSCALE:GREGORIAN\r\n")
	b.WriteString("BEGIN:VEVENT\r\n")
	b.WriteString(fmt.Sprintf("UID:%d@mawtemail\r\n", e.ID))
	b.WriteString("DTSTAMP:" + e.CreatedAt.UTC().Format("20060102T150405Z") + "\r\n")
	if e.AllDay {
		b.WriteString("DTSTART;VALUE=DATE:" + e.StartAt.Format("20060102") + "\r\n")
		b.WriteString("DTEND;VALUE=DATE:" + e.EndAt.Format("20060102") + "\r\n")
	} else {
		b.WriteString("DTSTART:" + e.StartAt.UTC().Format("20060102T150405Z") + "\r\n")
		b.WriteString("DTEND:" + e.EndAt.UTC().Format("20060102T150405Z") + "\r\n")
	}
	b.WriteString(icsLine("SUMMARY", e.Title) + "\r\n")
	if e.Description != "" {
		b.WriteString(icsLine("DESCRIPTION", e.Description) + "\r\n")
	}
	b.WriteString("END:VEVENT\r\n")
	b.WriteString("END:VCALENDAR\r\n")
	return b.String()
}

// icsLine 生成转义后的内容行(超长按 RFC 5545 折叠)。
func icsLine(key, value string) string {
	esc := strings.NewReplacer("\\", "\\\\", ";", "\\;", ",", "\\,", "\n", "\\n", "\r", "").Replace(value)
	line := key + ":" + esc
	if len(line) <= 74 {
		return line
	}
	var parts []string
	for len(line) > 74 {
		cut := 74
		if len(parts) > 0 {
			cut = 73 // 续行首空格占一位
		}
		parts = append(parts, line[:cut])
		line = line[cut:]
	}
	parts = append(parts, line)
	return strings.Join(parts, "\r\n ")
}

// icsToEvent 解析 VCALENDAR 中的第一个 VEVENT(仅取 SUMMARY/DESCRIPTION/DTSTART/DTEND)。
func icsToEvent(data string) (*store.CalendarEvent, error) {
	// 展开折叠行
	lines := strings.Split(strings.ReplaceAll(data, "\r\n", "\n"), "\n")
	var unfolded []string
	for _, ln := range lines {
		if (strings.HasPrefix(ln, " ") || strings.HasPrefix(ln, "\t")) && len(unfolded) > 0 {
			unfolded[len(unfolded)-1] += strings.TrimLeft(ln, " \t")
			continue
		}
		unfolded = append(unfolded, ln)
	}

	ev := &store.CalendarEvent{}
	inEvent := false
	for _, ln := range unfolded {
		key, value, ok := splitICSProp(ln)
		if !ok {
			continue
		}
		switch strings.ToUpper(key) {
		case "BEGIN":
			if strings.EqualFold(value, "VEVENT") {
				inEvent = true
			}
		case "END":
			if strings.EqualFold(value, "VEVENT") && inEvent {
				goto done
			}
		case "SUMMARY":
			if inEvent {
				ev.Title = unescapeICS(value)
			}
		case "DESCRIPTION":
			if inEvent {
				ev.Description = unescapeICS(value)
			}
		case "DTSTART":
			if inEvent {
				t, allDay, err := parseICSTime(ln, value)
				if err != nil {
					return nil, fmt.Errorf("DTSTART: %w", err)
				}
				ev.StartAt, ev.AllDay = t, allDay
			}
		case "DTEND":
			if inEvent {
				t, _, err := parseICSTime(ln, value)
				if err != nil {
					return nil, fmt.Errorf("DTEND: %w", err)
				}
				ev.EndAt = t
			}
		}
	}
done:
	if !inEvent {
		return nil, fmt.Errorf("未找到 VEVENT")
	}
	if ev.Title == "" {
		ev.Title = "(无标题)"
	}
	if ev.EndAt.IsZero() || ev.EndAt.Before(ev.StartAt) {
		if ev.AllDay {
			ev.EndAt = ev.StartAt.AddDate(0, 0, 1)
		} else {
			ev.EndAt = ev.StartAt.Add(time.Hour)
		}
	}
	return ev, nil
}

// splitICSProp 拆分内容行为 key(含参数)与 value。
func splitICSProp(line string) (key, value string, ok bool) {
	i := strings.Index(line, ":")
	if i <= 0 {
		return "", "", false
	}
	return line[:i], line[i+1:], true
}

// parseICSTime 解析 iCalendar 时间(支持 UTC/本地日期时间/全天日期)。
func parseICSTime(propLine, value string) (time.Time, bool, error) {
	allDay := strings.Contains(strings.ToUpper(propLine), "VALUE=DATE") || len(value) == 8
	if allDay {
		t, err := time.Parse("20060102", value)
		return t, true, err
	}
	if strings.HasSuffix(value, "Z") {
		t, err := time.Parse("20060102T150405Z", value)
		return t, false, err
	}
	t, err := time.Parse("20060102T150405", value)
	return t, false, err
}

// unescapeICS 还原 iCalendar 文本转义。
func unescapeICS(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+1 < len(s) {
			i++
			switch s[i] {
			case 'n', 'N':
				b.WriteByte('\n')
			case '\\', ';', ',':
				b.WriteByte(s[i])
			default:
				b.WriteByte(s[i])
			}
			continue
		}
		b.WriteByte(s[i])
	}
	return b.String()
}
