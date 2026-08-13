package api

import (
	"context"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/mawtemail/mawtemail/internal/auth"
)

// dnsRecordCheck 是一条 DNS 配置记录的期望值与其在线检测结果。
type dnsRecordCheck struct {
	Type   string `json:"type"`   // MX / SPF / DKIM / DMARC
	Name   string `json:"name"`   // 记录名
	Value  string `json:"value"`  // 期望值(复制用)
	Found  bool   `json:"found"`  // 在线检测是否命中
	Detail string `json:"detail"` // 检测结果说明
}

// handleAdminDomainDNS 返回指定域的 DNS 配置指引(MX/SPF/DKIM/DMARC)并附带在线检测。
func (s *Server) handleAdminDomainDNS(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r, "id")
	if err != nil {
		writeErr(w, http.StatusBadRequest, "无效的域 ID")
		return
	}
	if !s.requireDomainAccess(w, r, auth.PermDomainsRead, id) {
		return
	}
	d, err := s.store.GetDomainByID(r.Context(), id)
	if err != nil {
		writeErr(w, http.StatusNotFound, "域不存在")
		return
	}

	host := strings.TrimSpace(s.cfg.SMTP.Hostname)
	if host == "" {
		host = "mail." + d.Name
	}
	selector := strings.TrimSpace(s.cfg.DKIM.Selector)
	if selector == "" {
		selector = "mawtemail"
	}

	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()

	records := []dnsRecordCheck{
		checkMX(ctx, d.Name, host),
		checkTXTContains(ctx, "SPF", d.Name, "v=spf1 mx ~all", "v=spf1"),
	}
	if d.DKIMPublicKey == "" {
		records = append(records, dnsRecordCheck{
			Type:   "DKIM",
			Name:   selector + "._domainkey." + d.Name,
			Detail: "域尚未配置 DKIM 公钥(需先执行 mawtctl dkim-gen 并保存)",
		})
	} else {
		records = append(records, checkTXTContains(ctx, "DKIM",
			selector+"._domainkey."+d.Name,
			"v=DKIM1; k=rsa; p="+d.DKIMPublicKey, "v=DKIM1"))
	}
	records = append(records, checkTXTContains(ctx, "DMARC", "_dmarc."+d.Name,
		"v=DMARC1; p=none; rua=mailto:dmarc@"+d.Name, "v=DMARC1"))

	writeJSON(w, http.StatusOK, map[string]any{
		"domain":  d.Name,
		"records": records,
	})
}

// checkMX 检测域 MX 记录是否指向目标主机。
func checkMX(ctx context.Context, domain, host string) dnsRecordCheck {
	rc := dnsRecordCheck{Type: "MX", Name: domain, Value: "10 " + host}
	mxs, err := net.DefaultResolver.LookupMX(ctx, domain)
	if err != nil {
		rc.Detail = "解析失败: " + err.Error()
		return rc
	}
	target := strings.TrimSuffix(host, ".")
	for _, mx := range mxs {
		if strings.EqualFold(strings.TrimSuffix(mx.Host, "."), target) {
			rc.Found = true
			rc.Detail = "已生效(" + mx.Host + " 优先级 " + strconv.FormatUint(uint64(mx.Pref), 10) + ")"
			return rc
		}
	}
	rc.Detail = "未命中期望主机 " + host
	return rc
}

// checkTXTContains 检测 TXT 记录是否包含期望的标记(v=spf1 / v=DKIM1 / v=DMARC1)。
func checkTXTContains(ctx context.Context, typ, name, expected, marker string) dnsRecordCheck {
	rc := dnsRecordCheck{Type: typ, Name: name, Value: expected}
	txts, err := net.DefaultResolver.LookupTXT(ctx, name)
	if err != nil {
		rc.Detail = "解析失败: " + err.Error()
		return rc
	}
	for _, t := range txts {
		if strings.Contains(strings.ToLower(t), marker) {
			rc.Found = true
			rc.Detail = "已生效"
			return rc
		}
	}
	rc.Detail = "未找到含 " + marker + " 的 TXT 记录"
	return rc
}
