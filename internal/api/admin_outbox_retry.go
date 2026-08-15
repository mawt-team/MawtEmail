package api

import (
	"context"
	"encoding/json"
	"net/http"

	"github.com/mawt-dev/MawtEmail/internal/domain"
)

// 管理端「系统设置-邮件发送重试」API:外发队列失败重试策略(最大次数/退避间隔/总开关)。
// 保存后通过 queue.RetryPolicy 回调实时生效,无需重启服务。

// 重试参数边界(防止误配为 0 或异常值)。
const (
	outboxRetryAttemptsMin = 1
	outboxRetryAttemptsMax = 100
	outboxRetryIntervalMin = 1  // 分钟
	outboxRetryIntervalMax = 1440
)

// outboxRetryDefaults 默认重试策略(与 queue 包默认常量一致)。
func outboxRetryDefaults() domain.OutboxRetrySettings {
	return domain.OutboxRetrySettings{
		Enabled:             true,
		MaxAttempts:         6,
		BaseIntervalMinutes: 30,
	}
}

// normalizeOutboxRetry 规范化数值字段:非法(<=0)回落默认值,超界钳制到允许范围。
func normalizeOutboxRetry(c domain.OutboxRetrySettings) domain.OutboxRetrySettings {
	def := outboxRetryDefaults()
	if c.MaxAttempts < outboxRetryAttemptsMin || c.MaxAttempts > outboxRetryAttemptsMax {
		c.MaxAttempts = def.MaxAttempts
	}
	if c.BaseIntervalMinutes < outboxRetryIntervalMin || c.BaseIntervalMinutes > outboxRetryIntervalMax {
		c.BaseIntervalMinutes = def.BaseIntervalMinutes
	}
	return c
}

// outboxRetrySettings 读取外发队列重试设置。
// 无记录(未配置过)时返回默认开启+默认参数。
func (s *Server) outboxRetrySettings(ctx context.Context) domain.OutboxRetrySettings {
	var out domain.OutboxRetrySettings
	raw, ok, err := s.store.GetSetting(ctx, domain.SettingKeyOutboxRetry)
	if err != nil || !ok {
		return outboxRetryDefaults()
	}
	_ = json.Unmarshal(raw, &out)
	return normalizeOutboxRetry(out)
}

// handleAdminGetOutboxRetry 读取外发队列重试设置。
func (s *Server) handleAdminGetOutboxRetry(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.outboxRetrySettings(r.Context()))
}

// handleAdminPutOutboxRetry 保存外发队列重试设置并实时生效。
func (s *Server) handleAdminPutOutboxRetry(w http.ResponseWriter, r *http.Request) {
	var req domain.OutboxRetrySettings
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "请求体格式错误")
		return
	}
	req = normalizeOutboxRetry(req)
	if err := s.store.PutSetting(r.Context(), currentUserID(r), domain.SettingKeyOutboxRetry, domain.SettingJSON(req)); err != nil {
		writeErr(w, http.StatusInternalServerError, "保存失败")
		return
	}
	s.applyOutboxRetry(req)
	writeJSON(w, http.StatusOK, req)
}
