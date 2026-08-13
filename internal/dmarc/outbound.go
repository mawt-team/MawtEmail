package dmarc

import (
	"encoding/xml"
	"fmt"
	"strings"
)

// AuthEvent 是聚合报告生成用的一条认证结果记录(RFC 7489 §7.2 <record>)。
type AuthEvent struct {
	SourceIP     string
	EnvelopeFrom string
	HeaderFrom   string // RFC5322 From 域
	SPFPass      bool
	DKIMPass     bool
	Disposition  string // none / quarantine / reject
}

// recordKey 是聚合分组键(来源 IP + 处置 + SPF/DKIM 结果)。
type recordKey struct {
	ip          string
	disposition string
	spf         bool
	dkim        bool
}

// BuildAggregateXML 生成 DMARC 聚合报告 XML(RFC 7489 §7.2 最小可用子集)。
// 相同 (来源 IP, 处置, SPF/DKIM 结果) 的事件聚合为一条 <record> 并计数。
func BuildAggregateXML(orgName, reportEmail, reportID, domain string, rec *Record,
	events []AuthEvent, rangeStart, rangeEnd int64) []byte {

	type agg struct {
		key    recordKey
		count  int
		sample AuthEvent // 保留一条样本输出 identifiers
	}
	groups := map[recordKey]*agg{}
	var order []recordKey
	for _, e := range events {
		k := recordKey{ip: e.SourceIP, disposition: e.Disposition, spf: e.SPFPass, dkim: e.DKIMPass}
		if g, ok := groups[k]; ok {
			g.count++
			continue
		}
		groups[k] = &agg{key: k, count: 1, sample: e}
		order = append(order, k)
	}

	policy, adkim, aspf, sp, pct := "none", "r", "r", "", 100
	if rec != nil {
		policy, adkim, aspf = rec.Policy, rec.ADKIM, rec.ASPF
		sp = rec.SubPolicy
		if rec.Pct > 0 {
			pct = rec.Pct
		}
	}
	if sp == "" {
		sp = policy
	}

	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?>` + "\n")
	b.WriteString("<feedback>\n")
	b.WriteString("  <report_metadata>\n")
	b.WriteString("    <org_name>" + xesc(orgName) + "</org_name>\n")
	b.WriteString("    <email>" + xesc(reportEmail) + "</email>\n")
	b.WriteString("    <report_id>" + xesc(reportID) + "</report_id>\n")
	b.WriteString("    <date_range>\n")
	b.WriteString(fmt.Sprintf("      <begin>%d</begin>\n", rangeStart))
	b.WriteString(fmt.Sprintf("      <end>%d</end>\n", rangeEnd))
	b.WriteString("    </date_range>\n")
	b.WriteString("  </report_metadata>\n")
	b.WriteString("  <policy_published>\n")
	b.WriteString("    <domain>" + xesc(domain) + "</domain>\n")
	b.WriteString("    <adkim>" + xesc(adkim) + "</adkim>\n")
	b.WriteString("    <aspf>" + xesc(aspf) + "</aspf>\n")
	b.WriteString("    <p>" + xesc(policy) + "</p>\n")
	b.WriteString("    <sp>" + xesc(sp) + "</sp>\n")
	b.WriteString(fmt.Sprintf("    <pct>%d</pct>\n", pct))
	b.WriteString("  </policy_published>\n")
	for _, k := range order {
		g := groups[k]
		dkim, spf := passFail(g.key.dkim), passFail(g.key.spf)
		b.WriteString("  <record>\n")
		b.WriteString("    <row>\n")
		b.WriteString("      <source_ip>" + xesc(g.key.ip) + "</source_ip>\n")
		b.WriteString(fmt.Sprintf("      <count>%d</count>\n", g.count))
		b.WriteString("      <policy_evaluated>\n")
		b.WriteString("        <disposition>" + xesc(g.key.disposition) + "</disposition>\n")
		b.WriteString("        <dkim>" + dkim + "</dkim>\n")
		b.WriteString("        <spf>" + spf + "</spf>\n")
		b.WriteString("      </policy_evaluated>\n")
		b.WriteString("    </row>\n")
		b.WriteString("    <identifiers>\n")
		b.WriteString("      <header_from>" + xesc(g.sample.HeaderFrom) + "</header_from>\n")
		b.WriteString("      <envelope_from>" + xesc(g.sample.EnvelopeFrom) + "</envelope_from>\n")
		b.WriteString("    </identifiers>\n")
		b.WriteString("    <auth_results>\n")
		b.WriteString("      <dkim>" + dkim + "</dkim>\n")
		b.WriteString("      <spf>" + spf + "</spf>\n")
		b.WriteString("    </auth_results>\n")
		b.WriteString("  </record>\n")
	}
	b.WriteString("</feedback>\n")
	return []byte(b.String())
}

// passFail 把布尔转为报告中的 pass/fail。
func passFail(v bool) string {
	if v {
		return "pass"
	}
	return "fail"
}

// xesc 转义 XML 文本。
func xesc(s string) string {
	var b strings.Builder
	_ = xml.EscapeText(&b, []byte(s))
	return b.String()
}
