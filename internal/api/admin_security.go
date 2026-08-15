package api

import (
	"net/http"
	"net/netip"
	"strconv"
	"time"
)

// handleAdminListAuditGlobal 分页返回全局登录审计(安全审计页流水)。
// 带 IP 地理位置(GeoIP 已加载时),内网/私有地址标记为内网。
func (s *Server) handleAdminListAuditGlobal(w http.ResponseWriter, r *http.Request) {
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	size, _ := strconv.Atoi(r.URL.Query().Get("size"))
	items, total, err := s.store.ListLoginAuditGlobal(r.Context(), page, size)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "查询登录审计失败")
		return
	}
	if s.geoipDB != nil {
		for i := range items {
			if items[i].Location == "" {
				items[i].Location = s.geoipDB.Lookup(items[i].IP)
			}
		}
	}
	writePaged(w, items, total)
}

// handleAdminAuditStats 返回安全概况:近 24h 失败登录 Top IP + 当前锁定 IP。
func (s *Server) handleAdminAuditStats(w http.ResponseWriter, r *http.Request) {
	since := time.Now().Add(-24 * time.Hour)
	ips, err := s.store.CountLoginFailuresByIP(r.Context(), since, 20)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "统计失败登录失败")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"since":  since,
		"ips":    ips,
		"locked": s.limiter.lockedSnapshot(time.Now()),
	})
}

// handleAdminUnlockIP 管理员手动解锁被限流锁定的 IP。
func (s *Server) handleAdminUnlockIP(w http.ResponseWriter, r *http.Request) {
	ip := r.PathValue("ip")
	if ip == "" {
		writeErr(w, http.StatusBadRequest, "缺少 IP")
		return
	}
	// 格式校验:仅接受合法 IP 地址(IPv4/IPv6)
	if _, err := netip.ParseAddr(ip); err != nil {
		writeErr(w, http.StatusBadRequest, "无效的 IP 地址")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"unlocked": s.limiter.unlock(ip)})
}
