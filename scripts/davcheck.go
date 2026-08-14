// davcheck 验证 CalDAV/CardDAV 最小协议实现(Spec B3/B4 运行时自检)。
// 用法:go run scripts/davcheck.go <base> <email> <password>
package main

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
)

func do(method, url, user, pass, body string, headers map[string]string) (int, string) {
	var rd io.Reader
	if body != "" {
		rd = strings.NewReader(body)
	}
	req, err := http.NewRequest(method, url, rd)
	if err != nil {
		fmt.Println("FAIL new request:", err)
		os.Exit(1)
	}
	req.SetBasicAuth(user, pass)
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		fmt.Println("FAIL do:", err)
		os.Exit(1)
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(data)
}

func main() {
	base, user, pass := os.Args[1], os.Args[2], os.Args[3]

	// CalDAV:PROPFIND 日历集合(Depth 1)
	st, body := do("PROPFIND", base+"/caldav/"+user+"/calendar/", user, pass, "", map[string]string{"Depth": "1"})
	fmt.Println("B3 PROPFIND calendar status =", st, "| multistatus =", strings.Contains(body, "multistatus"), "| calendar resourcetype =", strings.Contains(body, "calendar"))

	// CalDAV:PUT 新建事件 → 201
	ics := "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nBEGIN:VEVENT\r\nUID:davcheck-1@mawtemail\r\nDTSTART:20260812T090000Z\r\nDTEND:20260812T100000Z\r\nSUMMARY:DAV check event\r\nDESCRIPTION:spec B3\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n"
	st, _ = do("PUT", base+"/caldav/"+user+"/calendar/999999.ics", user, pass, ics, map[string]string{"Content-Type": "text/calendar"})
	fmt.Println("B3 PUT new event status =", st, "(expect 201)")

	// CalDAV:PROPFIND 应能看到新事件,REPORT multiget 取数据
	st, body = do("PROPFIND", base+"/caldav/"+user+"/calendar/", user, pass, "", map[string]string{"Depth": "1"})
	fmt.Println("B3 PROPFIND sees new event =", strings.Contains(body, "999999.ics"))
	report := `<C:calendar-multiget xmlns:D="DAV:" xmlns:C="urn:ietf:params:xml:ns:caldav"><D:prop><C:calendar-data/></D:prop><D:href>/caldav/` + user + `/calendar/999999.ics</D:href></C:calendar-multiget>`
	st, body = do("REPORT", base+"/caldav/"+user+"/calendar/", user, pass, report, map[string]string{"Depth": "1"})
	fmt.Println("B3 REPORT status =", st, "| contains VEVENT =", strings.Contains(body, "VEVENT"), "| summary =", strings.Contains(body, "DAV check event"))

	// CalDAV:GET → 200 text/calendar;DELETE → 204
	st, body = do("GET", base+"/caldav/"+user+"/calendar/999999.ics", user, pass, "", nil)
	fmt.Println("B3 GET event status =", st, "| body has VCALENDAR =", strings.Contains(body, "BEGIN:VCALENDAR"))
	st, _ = do("DELETE", base+"/caldav/"+user+"/calendar/999999.ics", user, pass, "", nil)
	fmt.Println("B3 DELETE status =", st, "(expect 204)")

	// CardDAV:PUT 新建名片 → 201;PROPFIND 列表;GET;DELETE
	vcf := "BEGIN:VCARD\r\nVERSION:3.0\r\nFN:DAV Check\r\nEMAIL:davcheck@example.com\r\nEND:VCARD\r\n"
	st, _ = do("PUT", base+"/carddav/"+user+"/addressbook/999999.vcf", user, pass, vcf, map[string]string{"Content-Type": "text/vcard"})
	fmt.Println("B4 PUT new card status =", st, "(expect 201)")
	st, body = do("PROPFIND", base+"/carddav/"+user+"/addressbook/", user, pass, "", map[string]string{"Depth": "1"})
	fmt.Println("B4 PROPFIND status =", st, "| sees new card =", strings.Contains(body, "999999.vcf"))
	st, body = do("GET", base+"/carddav/"+user+"/addressbook/999999.vcf", user, pass, "", nil)
	fmt.Println("B4 GET card status =", st, "| has EMAIL =", strings.Contains(body, "davcheck@example.com"))
	st, _ = do("DELETE", base+"/carddav/"+user+"/addressbook/999999.vcf", user, pass, "", nil)
	fmt.Println("B4 DELETE status =", st, "(expect 204)")

	// 认证失败校验
	st, _ = do("PROPFIND", base+"/caldav/"+user+"/calendar/", user, "wrong-password", "", map[string]string{"Depth": "0"})
	fmt.Println("AUTH bad password status =", st, "(expect 401)")
}
