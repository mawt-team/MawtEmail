package dmarc

import (
	"bytes"
	"compress/gzip"
	"testing"
)

const sampleReport = `<?xml version="1.0"?>
<feedback>
  <version>1.0</version>
  <report_metadata>
    <org_name>Example Reporter</org_name>
    <email>reports@example.org</email>
    <report_id>20260808-001</report_id>
  </report_metadata>
  <policy_published>
    <domain>example.com</domain>
    <adkim>r</adkim>
    <aspf>r</aspf>
    <p>none</p>
  </policy_published>
  <record>
    <row>
      <source_ip>203.0.113.7</source_ip>
      <count>5</count>
      <policy_evaluated>
        <disposition>none</disposition>
        <dkim>pass</dkim>
        <spf>fail</spf>
      </policy_evaluated>
    </row>
  </record>
  <record>
    <row>
      <source_ip>203.0.113.8</source_ip>
      <count>2</count>
      <policy_evaluated>
        <disposition>none</disposition>
        <dkim>fail</dkim>
        <spf>fail</spf>
      </policy_evaluated>
    </row>
  </record>
</feedback>`

func TestParseReport(t *testing.T) {
	s, err := ParseReport([]byte(sampleReport))
	if err != nil {
		t.Fatalf("ParseReport: %v", err)
	}
	if s.OrgName != "Example Reporter" || s.ReportID != "20260808-001" {
		t.Fatalf("元数据解析错误: %+v", s)
	}
	if s.FromDomain != "example.com" {
		t.Fatalf("报告域解析错误: %q", s.FromDomain)
	}
	if s.Records != 2 {
		t.Fatalf("记录数应为 2, got %d", s.Records)
	}
	if s.PassCount != 5 {
		t.Fatalf("通过数应为 5(dkim pass 的 count), got %d", s.PassCount)
	}
}

func TestParseReportGzip(t *testing.T) {
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	_, _ = gz.Write([]byte(sampleReport))
	_ = gz.Close()

	s, err := ParseReport(buf.Bytes())
	if err != nil {
		t.Fatalf("gzip 报告解析: %v", err)
	}
	if s.Records != 2 {
		t.Fatalf("记录数应为 2, got %d", s.Records)
	}
}

func TestParseReportInvalid(t *testing.T) {
	// 非 XML
	if _, err := ParseReport([]byte("not xml")); err == nil {
		t.Error("非 XML 应报错")
	}
	// 非 feedback 根元素
	if _, err := ParseReport([]byte(`<foo><bar/></foo>`)); err == nil {
		t.Error("非 feedback 根元素应报错")
	}
}
