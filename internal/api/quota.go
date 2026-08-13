package api

import "net/http"

// handleQuota 返回用户邮箱容量用量(字节)与预警标志,供前端展示进度条。
func (s *Server) handleQuota(w http.ResponseWriter, r *http.Request) {
	used, quota, err := s.store.GetQuota(r.Context(), currentUserID(r))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "查询配额失败")
		return
	}
	// 预警阈值:用户偏好 quota_warn_percent(默认 90),超限时前端警示
	warnPercent := 90
	if prefs, pErr := s.store.GetUserPrefs(r.Context(), currentUserID(r)); pErr == nil && prefs.QuotaWarnPercent > 0 {
		warnPercent = prefs.QuotaWarnPercent
	}
	overWarn := quota > 0 && used*100/quota >= int64(warnPercent)
	writeJSON(w, http.StatusOK, map[string]any{
		"used_bytes":    used,
		"quota_bytes":   quota,
		"warn_percent":  warnPercent,
		"over_warn":     overWarn,
	})
}
