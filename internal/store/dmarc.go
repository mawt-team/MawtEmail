package store

import (
	"context"
	"time"
)

// DMARCReport 是一条已接收的 DMARC 聚合报告。
type DMARCReport struct {
	ID          int64     `json:"id"`
	FromDomain  string    `json:"from_domain"`
	Subject     string    `json:"subject"`
	OrgName     string    `json:"org_name"`
	ReportID    string    `json:"report_id"`
	Records     int       `json:"records"`
	PassCount   int       `json:"pass_count"`
	ReceivedAt  time.Time `json:"received_at"`
}

// DMARCEvent 是一条入站邮件的 DMARC 认证结果(出站 rua 报告原料)。
type DMARCEvent struct {
	ID           int64
	FromDomain   string
	EnvelopeFrom string
	SourceIP     string
	SPFPass      bool
	DKIMPass     bool
	Disposition  string
	CreatedAt    time.Time
}

// RecordDMARCEvent 记录一条入站 DMARC 认证结果(系统投递,操作人 0)。
// 注:dmarc_auth_events 为追加型记录表,生命周期由 reported 驱动,豁免 is_deleted 过滤(AGENTS.md §3.1)。
func (s *Store) RecordDMARCEvent(ctx context.Context, fromDomain, envelopeFrom, sourceIP string,
	spfPass, dkimPass bool, disposition string) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO dmarc_auth_events (from_domain, envelope_from, source_ip, spf_pass, dkim_pass, disposition)
		VALUES ($1, $2, $3, $4, $5, $6)`,
		fromDomain, envelopeFrom, sourceIP, spfPass, dkimPass, disposition)
	return err
}

// ListPendingDMARCEvents 返回未报告的全部认证事件(单批上限 2000,按域+时间排序)。
func (s *Store) ListPendingDMARCEvents(ctx context.Context) ([]DMARCEvent, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, from_domain, envelope_from, source_ip, spf_pass, dkim_pass, disposition, created_at
		FROM dmarc_auth_events
		WHERE NOT reported
		ORDER BY from_domain, created_at
		LIMIT 2000`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []DMARCEvent
	for rows.Next() {
		var e DMARCEvent
		if err := rows.Scan(&e.ID, &e.FromDomain, &e.EnvelopeFrom, &e.SourceIP,
			&e.SPFPass, &e.DKIMPass, &e.Disposition, &e.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// MarkDMARCEventsReported 把指定事件标记为已报告(系统操作,操作人 0)。
func (s *Store) MarkDMARCEventsReported(ctx context.Context, ids []int64) error {
	if len(ids) == 0 {
		return nil
	}
	_, err := s.pool.Exec(ctx,
		`UPDATE dmarc_auth_events SET reported = TRUE, updated_by = 0, updated_at = now()
		 WHERE id = ANY($1)`, ids)
	return err
}

// SaveDMARCReport 保存一条解析后的 DMARC 聚合报告。
func (s *Store) SaveDMARCReport(ctx context.Context, fromDomain, subject string, rawXML []byte,
	orgName, reportID string, records, passCount int) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO dmarc_reports (from_domain, subject, report_xml, org_name, report_id, records, pass_count)
		VALUES ($1, $2, $3, $4, $5, $6, $7)`,
		fromDomain, subject, rawXML, orgName, reportID, records, passCount)
	return err
}

// ListDMARCReports 分页返回 DMARC 报告(按时间倒序)。
// 注:报告为追加型记录,只入不删,不做 is_deleted 过滤(AGENTS.md §3.1 豁免)。
func (s *Store) ListDMARCReports(ctx context.Context, page, size int) ([]DMARCReport, int64, error) {
	if page < 1 {
		page = 1
	}
	if size < 1 || size > 100 {
		size = 50
	}
	var total int64
	if err := s.pool.QueryRow(ctx, `SELECT count(*) FROM dmarc_reports`).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := s.pool.Query(ctx, `
		SELECT id, from_domain, subject, org_name, report_id, records, pass_count, received_at
		FROM dmarc_reports
		ORDER BY received_at DESC
		LIMIT $1 OFFSET $2`, size, (page-1)*size)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	out := []DMARCReport{} // 空结果返回空数组而非 null
	for rows.Next() {
		var r DMARCReport
		if err := rows.Scan(&r.ID, &r.FromDomain, &r.Subject, &r.OrgName, &r.ReportID,
			&r.Records, &r.PassCount, &r.ReceivedAt); err != nil {
			return nil, 0, err
		}
		out = append(out, r)
	}
	return out, total, rows.Err()
}
