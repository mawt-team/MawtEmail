package mailparse

import (
	"fmt"
	"io"
	"mime"
	"strings"
	"time"

	"github.com/emersion/go-message/mail"
)

// InviteMethod 是 iCalendar 邀请方法(METHOD 头)。
const (
	InviteMethodRequest = "REQUEST"
	InviteMethodReply   = "REPLY"
)

// InviteInfo 是从 text/calendar part 解析出的邀请信息。
type InviteInfo struct {
	Method    string // REQUEST / REPLY / 其他
	UID       string
	Organizer string // 邀请发起人(仅 REQUEST 有,取 ORGANIZER 或 From)
	Summary   string
	Attendee  string // REPLY 中回复者的 ATTENDEE 地址
	PartStat  string // REPLY 中 PARTSTAT:ACCEPTED/TENTATIVE/DECLINED
	StartAt   time.Time
	EndAt     time.Time
}

// icsValue 读取 iCal 行中 key 的值(支持折叠行)。
func icsValue(data, key string) string {
	lines := strings.Split(strings.ReplaceAll(data, "\r\n", "\n"), "\n")
	var unfolded []string
	for _, ln := range lines {
		if (strings.HasPrefix(ln, " ") || strings.HasPrefix(ln, "\t")) && len(unfolded) > 0 {
			unfolded[len(unfolded)-1] += strings.TrimLeft(ln, " \t")
			continue
		}
		unfolded = append(unfolded, ln)
	}
	for _, ln := range unfolded {
		if !strings.HasPrefix(strings.ToUpper(ln), key) {
			continue
		}
		if i := strings.Index(ln, ":"); i >= 0 {
			return strings.TrimSpace(ln[i+1:])
		}
	}
	return ""
}

// ParseInvite 解析 text/calendar 邀请文本(METHOD/UID/ORGANIZER/ATTENDEE/PARTSTAT/SUMMARY/DTSTART/DTEND)。
func ParseInvite(data string) InviteInfo {
	info := InviteInfo{
		Method:    strings.ToUpper(icsValue(data, "METHOD")),
		UID:       strings.TrimSpace(icsValue(data, "UID")),
		Organizer: strings.TrimSpace(icsValue(data, "ORGANIZER")),
		Summary:   icsValue(data, "SUMMARY"),
		PartStat:  strings.ToUpper(icsValue(data, "PARTSTAT")),
		Attendee:  strings.TrimSpace(icsValue(data, "ATTENDEE")),
	}
	// ORGANIZER/ATTENDEE 形如 MAILTO:alice@example.com
	info.Organizer = strings.TrimPrefix(info.Organizer, "MAILTO:")
	info.Organizer = strings.TrimPrefix(info.Organizer, "mailto:")
	info.Attendee = strings.TrimPrefix(info.Attendee, "MAILTO:")
	info.Attendee = strings.TrimPrefix(info.Attendee, "mailto:")
	for _, key := range []string{"DTSTART", "DTEND"} {
		v := strings.TrimSpace(icsValue(data, key))
		for _, layout := range []string{"20060102T150405Z", "20060102T150405", "20060102"} {
			if t, err := time.Parse(layout, v); err == nil {
				if key == "DTSTART" {
					info.StartAt = t
				} else {
					info.EndAt = t
				}
				break
			}
		}
	}
	return info
}

// BuildInvite 构造 iCalendar 邀请文本(单 VEVENT)。
// method: REQUEST(邀请)/ REPLY(回复);attendeeStatus: REPLY 时参与人状态(ACCEPTED/TENTATIVE/DECLINED)。
func BuildInvite(method, uid, organizer, attendee, summary, attendeeStatus string, start, end time.Time) string {
	var b strings.Builder
	b.WriteString("BEGIN:VCALENDAR\r\n")
	b.WriteString("VERSION:2.0\r\n")
	b.WriteString("PRODID:-//MawtEmail//Calendar//CN\r\n")
	b.WriteString("METHOD:" + method + "\r\n")
	b.WriteString("BEGIN:VEVENT\r\n")
	b.WriteString("UID:" + uid + "\r\n")
	b.WriteString("DTSTAMP:" + time.Now().UTC().Format("20060102T150405Z") + "\r\n")
	b.WriteString("DTSTART:" + start.UTC().Format("20060102T150405Z") + "\r\n")
	b.WriteString("DTEND:" + end.UTC().Format("20060102T150405Z") + "\r\n")
	b.WriteString("SUMMARY:" + strings.ReplaceAll(summary, "\n", " ") + "\r\n")
	if method == InviteMethodRequest {
		b.WriteString("ORGANIZER;CN=Organizer:MAILTO:" + organizer + "\r\n")
		b.WriteString("ATTENDEE;ROLE=REQ-PARTICIPANT;PARTSTAT=NEEDS-ACTION;RSVP=TRUE:MAILTO:" + attendee + "\r\n")
	} else {
		b.WriteString("ORGANIZER;CN=Organizer:MAILTO:" + organizer + "\r\n")
		b.WriteString("ATTENDEE;PARTSTAT=" + attendeeStatus + ":MAILTO:" + attendee + "\r\n")
	}
	b.WriteString("END:VEVENT\r\n")
	b.WriteString("END:VCALENDAR\r\n")
	return b.String()
}

// FindCalendarPart 在原始邮件中查找 text/calendar MIME part,返回其文本内容。
func FindCalendarPart(data []byte) (string, bool) {
	msg, err := mail.CreateReader(strings.NewReader(string(data)))
	if err != nil {
		return "", false
	}
	for {
		part, err := msg.NextPart()
		if err != nil {
			return "", false
		}
		ct, _, _ := mime.ParseMediaType(part.Header.Get("Content-Type"))
		if ct == "text/calendar" {
			b, _ := io.ReadAll(io.LimitReader(part.Body, 1<<20))
			return string(b), true
		}
	}
}

// BuildInviteMessage 构造邀请/回复邮件(整封 RFC 5322,正文为 text/calendar)。
func BuildInviteMessage(from, to, subject string, ics string, method string) []byte {
	var b strings.Builder
	b.WriteString("From: " + from + "\r\n")
	b.WriteString("To: " + to + "\r\n")
	b.WriteString("Subject: " + mime.QEncoding.Encode("utf-8", subject) + "\r\n")
	b.WriteString("Date: " + time.Now().Format(time.RFC1123Z) + "\r\n")
	b.WriteString("Message-ID: <" + fmt.Sprintf("%d.%d@mawtemail", time.Now().UnixNano(), time.Now().Unix()) + ">\r\n")
	b.WriteString("MIME-Version: 1.0\r\n")
	b.WriteString("Content-Type: text/calendar; charset=utf-8; method=" + method + "\r\n")
	b.WriteString("Content-Transfer-Encoding: 8bit\r\n\r\n")
	b.WriteString(ics)
	return []byte(b.String())
}
