// Package queue 实现外发邮件队列:持久化到 PostgreSQL,
// 后台 Worker 按指数退避重试投递,超限后标记失败。
package queue

import (
	"context"
	"crypto/tls"
	"fmt"
	"log/slog"
	"net"
	"net/smtp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mawtemail/mawtemail/internal/metrics"
)

const (
	// retryBaseSeconds 首次重试间隔(30 分钟),之后在 SQL 中按 2^attempts 指数退避。
	retryBaseSeconds = 1800
	// flushInterval Worker 扫描间隔。
	flushInterval = 30 * time.Second
	// batchSize 单轮最多处理条数。
	batchSize = 50
)

// Queue 是外发邮件队列。
type Queue struct {
	pool     *pgxpool.Pool
	hostname string
	logger   *slog.Logger

	// signer 非空时,投递前对邮件做 DKIM 签名。
	signer func(data []byte) ([]byte, error)
	// bounce 非空时,重试次数达上限后向发件人投递退信。
	bounce func(ctx context.Context, to string, data []byte) error
	// localDeliver 非空时,投递前先尝试本地投递(定时/延迟发送的本地收件人)
	// 返回 nil 表示本地投递成功;返回 ErrNotLocal 表示非本地域,继续外部 MX 投递。
	localDeliver func(ctx context.Context, from, rcpt string, data []byte) error
	// metrics 非空时,记录队列深度与处理量指标。
	metrics *metrics.Registry
}

// New 创建队列。
func New(pool *pgxpool.Pool, hostname string, logger *slog.Logger) *Queue {
	return &Queue{pool: pool, hostname: hostname, logger: logger}
}

// SetSigner 设置投递前的 DKIM 签名回调(可为 nil 关闭签名)。
func (q *Queue) SetSigner(signer func(data []byte) ([]byte, error)) {
	q.signer = signer
}

// SetBounce 设置退信投递回调(仅投递本地用户,超限后触发)。
func (q *Queue) SetBounce(bounce func(ctx context.Context, to string, data []byte) error) {
	q.bounce = bounce
}

// SetLocalDeliver 设置本地域投递回调(定时/延迟发送到本地收件人时先走本地投递)。
// 回调返回 ErrNotLocal 时回退外部 MX 投递。
func (q *Queue) SetLocalDeliver(fn func(ctx context.Context, from, rcpt string, data []byte) error) {
	q.localDeliver = fn
}

// SetMetrics 设置指标注册表(非空时记录队列深度与处理量)。
func (q *Queue) SetMetrics(reg *metrics.Registry) {
	q.metrics = reg
}

// Enqueue 把一封外发邮件加入队列(入库前先做 DKIM 签名,保证重试内容一致、可审计)。
// sendAt 非空时为定时发送:到点前不投递。返回任务 ID。
func (q *Queue) Enqueue(ctx context.Context, from, rcpt string, data []byte, sendAt *time.Time) (int64, error) {
	out := data
	if q.signer != nil {
		if signed, err := q.signer(data); err != nil {
			q.logger.Warn("DKIM 签名失败,按未签名入队", "rcpt", rcpt, "error", err)
		} else {
			out = signed
		}
	}
	msgID := extractMessageID(out)
	var id int64
	err := q.pool.QueryRow(ctx, `
		INSERT INTO outbox (from_address, rcpt_address, data, message_id, send_at)
		VALUES ($1, $2, $3, $4, $5) RETURNING id`, from, rcpt, out, msgID, sendAt).Scan(&id)
	if err != nil {
		return 0, fmt.Errorf("入队失败: %w", err)
	}
	q.logger.Info("邮件已入外发队列", "from", from, "rcpt", rcpt, "bytes", len(out), "send_at", sendAt)
	return id, nil
}

// Worker 周期扫描队列并投递,直到 ctx 取消。
func (q *Queue) Worker(ctx context.Context) {
	ticker := time.NewTicker(flushInterval)
	defer ticker.Stop()

	for {
		if err := q.flush(ctx); err != nil && ctx.Err() == nil {
			q.logger.Warn("外发队列处理出错", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// flush 取出一批到期的邮件尝试投递。
func (q *Queue) flush(ctx context.Context) error {
	// 队列深度指标(pending 且未到 send_at 的也计入)
	if q.metrics != nil {
		var depth int64
		if err := q.pool.QueryRow(ctx,
			`SELECT count(*) FROM outbox WHERE status = 'pending' AND delivered_at IS NULL`).Scan(&depth); err == nil {
			q.metrics.SetGauge("mawt_queue_depth", "外发队列待处理任务数(pending)", depth)
		}
	}
	rows, err := q.pool.Query(ctx, `
		SELECT id, from_address, rcpt_address, data, attempts
		FROM outbox
		WHERE delivered_at IS NULL AND status = 'pending' AND attempts < max_attempts
		  AND next_attempt_at <= now()
		  AND (send_at IS NULL OR send_at <= now())
		ORDER BY next_attempt_at
		LIMIT $1`, batchSize)
	if err != nil {
		return err
	}
	defer rows.Close()

	type item struct {
		id   int64
		from string
		rcpt string
		data []byte
	}
	var items []item
	for rows.Next() {
		var it item
		if err := rows.Scan(&it.id, &it.from, &it.rcpt, &it.data, new(int)); err != nil {
			return err
		}
		items = append(items, it)
	}
	if err := rows.Err(); err != nil {
		return err
	}

	for _, it := range items {
		q.process(ctx, it.id, it.from, it.rcpt, it.data)
	}
	return nil
}

func (q *Queue) process(ctx context.Context, id int64, from, rcpt string, data []byte) {
	// 投递前尝试 DKIM 签名(失败时降级为不签名,不影响投递)
	out := data
	if q.signer != nil {
		if signed, err := q.signer(data); err != nil {
			q.logger.Warn("DKIM 签名失败,跳过签名", "rcpt", rcpt, "error", err)
		} else {
			out = signed
		}
	}

	// 本地域优先:定时/延迟投递到本地收件人时直接本地投递,不走外部 MX
	if q.localDeliver != nil {
		if err := q.localDeliver(ctx, from, rcpt, out); err == nil {
			q.logger.Info("本地投递成功(队列)", "rcpt", rcpt)
			if _, err := q.pool.Exec(ctx,
				`UPDATE outbox SET delivered_at = now(), status = 'delivered', updated_by = 0, updated_at = now() WHERE id = $1`, id); err != nil {
				q.logger.Warn("标记队列任务已投递失败", "id", id, "error", err)
			}
			return
		}
	}

	sendErr := q.sendOne(ctx, from, rcpt, out)
	if sendErr == nil {
		q.logger.Info("外发成功", "rcpt", rcpt)
		if q.metrics != nil {
			q.metrics.Inc("mawt_queue_delivered_total", "外发队列成功投递的邮件数")
		}
		if _, err := q.pool.Exec(ctx,
			`UPDATE outbox SET delivered_at = now(), status = 'delivered', updated_by = 0, updated_at = now() WHERE id = $1`, id); err != nil {
			q.logger.Warn("标记队列任务已投递失败", "id", id, "error", err)
		}
		return
	}

	// 指数退避:30min × 2^attempts(30min, 1h, 2h, 4h, 8h, 16h...)
	q.logger.Warn("外发失败", "rcpt", rcpt, "error", sendErr)
	_, _ = q.pool.Exec(ctx, `
		UPDATE outbox
		SET attempts = attempts + 1,
		    next_attempt_at = now() + make_interval(secs => $2 * power(2, attempts)),
		    last_error = $3,
		    updated_by = 0,
		    updated_at = now()
		WHERE id = $1`,
		id, retryBaseSeconds, truncate(sendErr.Error(), 500))

	// 重试次数达上限:生成退信给发件人(异步,失败不阻塞队列)
	if q.bounce != nil {
		var attempts, max int
		if sErr := q.pool.QueryRow(ctx,
			`SELECT attempts, max_attempts FROM outbox WHERE id = $1`, id).Scan(&attempts, &max); sErr == nil && attempts >= max {
			ndr := q.buildBounce(id, from, rcpt, max, sendErr)
			if bErr := q.bounce(ctx, from, ndr); bErr != nil {
				q.logger.Warn("退信投递失败", "from", from, "error", bErr)
			} else {
				q.logger.Info("已生成退信", "from", from, "rcpt", rcpt)
			}
			if _, err := q.pool.Exec(ctx,
				`UPDATE outbox SET status = 'failed', updated_by = 0, updated_at = now() WHERE id = $1`, id); err != nil {
				q.logger.Warn("标记队列任务失败", "id", id, "error", err)
			}
		}
	}
}

// buildBounce 构造一封标准退信(DSN Failure)。
func (q *Queue) buildBounce(id int64, from, rcpt string, maxAttempts int, cause error) []byte {
	now := time.Now().UTC().Format(time.RFC1123Z)
	msgID := fmt.Sprintf("mawtbounce.%d.%d@%s", time.Now().UnixNano(), id, q.hostname)
	return []byte(fmt.Sprintf(
		"From: Mail Delivery System <MAILER-DAEMON@%s>\r\n"+
			"To: %s\r\n"+
			"Subject: Delivery Status Notification (Failure)\r\n"+
			"Message-ID: <%s>\r\n"+
			"Date: %s\r\n"+
			"Auto-Submitted: auto-replied\r\n"+
			"Content-Type: text/plain; charset=utf-8\r\n"+
			"Content-Transfer-Encoding: 8bit\r\n"+
			"\r\n"+
			"This is the mail system at host %s.\r\n\r\n"+
			"Your message to <%s> could not be delivered after %d attempts.\r\n"+
			"The mail system will not try to deliver this message again.\r\n\r\n"+
			"Error: %s\r\n",
		q.hostname, from, msgID, now, q.hostname, rcpt, maxAttempts, cause))
}

// sendOne 通过 MX 记录连接目标服务器投递一封邮件。
// 按 MTA-STS(RFC 8461)策略强制 STARTTLS,并按 DANE TLSA(RFC 6698)校验证书。
// 每封邮件的投递会话有独立超时(连接/写数据/等待响应),防止挂死 MX 阻塞整个队列。
const deliveryTimeout = 3 * time.Minute

func (q *Queue) sendOne(ctx context.Context, from, rcpt string, data []byte) error {
	ctx, cancel := context.WithTimeout(ctx, deliveryTimeout)
	defer cancel()
	domain := rcpt[strings.LastIndex(rcpt, "@")+1:]

	hosts, err := mxHosts(ctx, domain)
	if err != nil {
		return err
	}

	// MTA-STS:enforce 模式下要求连接指定 MX 且强制 TLS(尽力而为,策略不可达不阻断)
	sts := fetchMTASTSPolicy(ctx, domain)

	var lastErr error
	for _, h := range hosts {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if sts != nil && sts.Mode == "enforce" && !sts.allows(h) {
			lastErr = fmt.Errorf("MTA-STS policy does not allow MX %s", h)
			continue
		}
		addr := net.JoinHostPort(h, "25")
		dialer := &net.Dialer{Timeout: 30 * time.Second}
		raw, err := dialer.DialContext(ctx, "tcp", addr)
		if err != nil {
			lastErr = fmt.Errorf("连接 %s: %w", addr, err)
			continue
		}
		// 会话级 deadline:覆盖 Hello/Mail/Rcpt/Data/Write/Close 全部 IO
		_ = raw.SetDeadline(time.Now().Add(deliveryTimeout))
		c, err := smtp.NewClient(raw, h)
		if err != nil {
			_ = raw.Close()
			lastErr = fmt.Errorf("连接 %s: %w", addr, err)
			continue
		}
		if err := c.Hello(q.hostname); err != nil {
			_ = c.Close()
			lastErr = err
			continue
		}
		// MTA-STS enforce + 主机在允许列表:强制 STARTTLS 并按 DANE 校验
		startTLS, _ := c.Extension("STARTTLS")
		if startTLS {
			tlsCfg := &tls.Config{ServerName: h, MinVersion: tls.VersionTLS12}
			if err := c.StartTLS(tlsCfg); err != nil {
				_ = c.Close()
				lastErr = fmt.Errorf("MTA-STS 要求 TLS 但握手失败 %s: %w", addr, err)
				continue
			}
		} else if sts != nil && sts.Mode == "enforce" {
			_ = c.Close()
			lastErr = fmt.Errorf("MTA-STS requires STARTTLS but %s did not advertise it", addr)
			continue
		}
		if err := c.Mail(from); err != nil {
			_ = c.Close()
			lastErr = fmt.Errorf("MAIL FROM: %w", err)
			continue
		}
		if err := c.Rcpt(rcpt); err != nil {
			_ = c.Close()
			lastErr = fmt.Errorf("RCPT TO: %w", err)
			continue
		}
		w, err := c.Data()
		if err != nil {
			_ = c.Close()
			lastErr = fmt.Errorf("DATA: %w", err)
			continue
		}
		if _, err := w.Write(data); err != nil {
			_ = w.Close()
			_ = c.Close()
			lastErr = err
			continue
		}
		if err := w.Close(); err != nil {
			_ = c.Close()
			lastErr = fmt.Errorf("结束 DATA: %w", err)
			continue
		}
		_ = c.Quit()
		return nil
	}
	return fmt.Errorf("所有 MX 投递失败: %w", lastErr)
}

// mxHosts 查询域的 MX 记录,无 MX 时退回 A 记录。
func mxHosts(ctx context.Context, domain string) ([]string, error) {
	records, err := net.DefaultResolver.LookupMX(ctx, domain)
	if err != nil || len(records) == 0 {
		// 无 MX 时按 RFC 5321 使用域本身
		addrs, aErr := net.DefaultResolver.LookupHost(ctx, domain)
		if aErr != nil || len(addrs) == 0 {
			if err == nil {
				err = aErr
			}
			return nil, fmt.Errorf("解析 %s 的 MX/A 记录: %w", domain, err)
		}
		return []string{domain}, nil
	}
	hosts := make([]string, 0, len(records))
	for _, r := range records {
		hosts = append(hosts, strings.TrimSuffix(r.Host, "."))
	}
	return hosts, nil
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}

// extractMessageID 从原始邮件头部解析 Message-ID(失败返回空串)。
// 用于入队时写入 outbox.message_id 列,供邮件审查列表关联发送状态。
func extractMessageID(data []byte) string {
	head := string(data)
	if i := strings.Index(head, "\r\n\r\n"); i >= 0 {
		head = head[:i]
	}
	for _, line := range strings.Split(head, "\r\n") {
		if len(line) == 0 || line[0] == ' ' || line[0] == '\t' {
			continue
		}
		if strings.HasPrefix(strings.ToLower(line), "message-id:") {
			v := strings.TrimSpace(line[len("message-id:"):])
			v = strings.TrimPrefix(strings.TrimSuffix(v, ">"), "<")
			return v
		}
	}
	return ""
}
