// DMARC 聚合报告解析(RFC 7489 附录 C):解析 rua 邮件中的 XML 报告,
// 提取组织域、报告 ID 与通过率统计。
package dmarc

import (
	"bytes"
	"compress/gzip"
	"encoding/xml"
	"fmt"
	"io"
)

// reportFeedback 是 DMARC 聚合报告 XML 的根元素(仅提取所需字段)。
type reportFeedback struct {
	XMLName        xml.Name `xml:"feedback"`
	Version        string   `xml:"version"`
	ReportMetadata struct {
		OrgName      string `xml:"org_name"`
		Email        string `xml:"email"`
		ExtraContact string `xml:"extra_contact_info"`
		ReportID     string `xml:"report_id"`
	} `xml:"report_metadata"`
	PolicyPublished struct {
		Domain string `xml:"domain"`
	} `xml:"policy_published"`
	Records []struct {
		Row struct {
			SourceIP string `xml:"source_ip"`
			Count    int    `xml:"count"`
			PolicyEvaluated struct {
				Disposition string `xml:"disposition"`
				Dkim        string `xml:"dkim"`
				Spf         string `xml:"spf"`
			} `xml:"policy_evaluated"`
		} `xml:"row"`
	} `xml:"record"`
}

// ReportSummary 是解析后的报告摘要(入库用)。
type ReportSummary struct {
	OrgName   string
	ReportID  string
	FromDomain string // policy_published.domain,即被报告的域
	Records   int
	PassCount int
}

// ParseReport 解析 DMARC 报告内容(支持 gzip 压缩的 XML)。
func ParseReport(data []byte) (*ReportSummary, error) {
	// gzip 解压(部分报告以 .gz 附件形式发送)
	if len(data) > 2 && data[0] == 0x1f && data[1] == 0x8b {
		zr, err := gzip.NewReader(bytes.NewReader(data))
		if err != nil {
			return nil, fmt.Errorf("解压 gzip: %w", err)
		}
		defer zr.Close()
		data, err = io.ReadAll(io.LimitReader(zr, 32<<20))
		if err != nil {
			return nil, fmt.Errorf("读取解压内容: %w", err)
		}
	}

	var fb reportFeedback
	if err := xml.Unmarshal(data, &fb); err != nil {
		return nil, fmt.Errorf("解析 XML: %w", err)
	}
	// 检查根元素是否为 feedback(非 DMARC 报告)
	if fb.XMLName.Local != "feedback" {
		return nil, fmt.Errorf("非 DMARC 报告 XML")
	}

	summary := &ReportSummary{
		OrgName:    fb.ReportMetadata.OrgName,
		ReportID:   fb.ReportMetadata.ReportID,
		FromDomain: fb.PolicyPublished.Domain,
		Records:    len(fb.Records),
	}
	for _, rec := range fb.Records {
		if rec.Row.PolicyEvaluated.Dkim == "pass" || rec.Row.PolicyEvaluated.Spf == "pass" {
			summary.PassCount += rec.Row.Count
		}
	}
	return summary, nil
}
