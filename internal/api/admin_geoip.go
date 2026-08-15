package api

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/mawt-dev/MawtEmail/internal/domain"
)

// handleAdminGeoIPLookup 管理端 IP 定位验证:输入 IP 返回地理位置(排查数据库是否生效)。
func (s *Server) handleAdminGeoIPLookup(w http.ResponseWriter, r *http.Request) {
	if s.geoipDB == nil {
		writeErr(w, http.StatusServiceUnavailable, "GeoIP 服务未初始化")
		return
	}
	var req struct {
		IP string `json:"ip"`
	}
	if err := decodeJSON(r, &req); err != nil || strings.TrimSpace(req.IP) == "" {
		writeErr(w, http.StatusBadRequest, "请提供 IP 地址")
		return
	}
	ip := strings.TrimSpace(req.IP)
	if net.ParseIP(ip) == nil {
		writeErr(w, http.StatusBadRequest, "无效的 IP 地址")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ip": ip, "location": s.geoipDB.Lookup(ip)})
}

// handleAdminGeoIPStatus 返回 GeoIP 数据库状态(是否加载、构建日期、类型)。
func (s *Server) handleAdminGeoIPStatus(w http.ResponseWriter, _ *http.Request) {
	if s.geoipDB == nil {
		writeJSON(w, http.StatusOK, map[string]any{
			"loaded":     false,
			"build_date": "",
			"db_type":    "",
			"path":       "",
		})
		return
	}
	loaded, buildDate, dbType := s.geoipDB.Status()
	writeJSON(w, http.StatusOK, map[string]any{
		"loaded":     loaded,
		"build_date": buildDate,
		"db_type":    dbType,
		"path":       s.geoipDB.Path(),
	})
}

// handleAdminGeoIPUpload 上传 GeoLite2-City.mmdb 文件,保存并热重载(无需重启服务)。
func (s *Server) handleAdminGeoIPUpload(w http.ResponseWriter, r *http.Request) {
	if s.geoipDB == nil {
		writeErr(w, http.StatusServiceUnavailable, "GeoIP 服务未初始化")
		return
	}

	// 限制上传大小(MaxMind City 数据库通常 ~30MB,留余量到 100MB)
	r.Body = http.MaxBytesReader(w, r.Body, 100<<20)
	if err := r.ParseMultipartForm(100 << 20); err != nil {
		writeErr(w, http.StatusBadRequest, "文件过大或格式错误")
		return
	}
	defer r.MultipartForm.RemoveAll()

	file, header, err := r.FormFile("file")
	if err != nil {
		writeErr(w, http.StatusBadRequest, "缺少文件字段")
		return
	}
	defer file.Close()

	// 校验文件扩展名
	ext := filepath.Ext(header.Filename)
	if ext != ".mmdb" {
		writeErr(w, http.StatusBadRequest, "仅支持 .mmdb 格式的 MaxMind 数据库文件")
		return
	}

	// 确保目标目录存在(destPath 来自配置,非用户输入;仍做 Clean + 基目录校验)
	destPath := filepath.Clean(s.geoipDB.Path())
	baseDir := filepath.Dir(destPath)
	if !filepath.IsAbs(destPath) {
		// 相对路径解析为绝对路径后重新校验
		abs, err := filepath.Abs(destPath)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, "路径解析失败")
			return
		}
		destPath = abs
		baseDir = filepath.Dir(destPath)
	}
	if err := os.MkdirAll(baseDir, 0o755); err != nil {
		writeErr(w, http.StatusInternalServerError, "创建目录失败")
		return
	}

	// 写入临时文件后原子替换(避免写入中途崩溃导致文件损坏)
	tmpPath := destPath + ".tmp"
	dst, err := os.Create(tmpPath)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "创建临时文件失败")
		return
	}
	written, err := io.Copy(dst, file)
	dst.Close()
	if err != nil {
		os.Remove(tmpPath)
		writeErr(w, http.StatusInternalServerError, "保存文件失败")
		return
	}

	// 原子替换
	if err := os.Rename(tmpPath, destPath); err != nil {
		os.Remove(tmpPath)
		writeErr(w, http.StatusInternalServerError, "替换文件失败")
		return
	}

	// 热重载
	if err := s.geoipDB.Reload(); err != nil {
		writeErr(w, http.StatusBadRequest, "文件已保存但加载失败: "+err.Error())
		return
	}

	s.logger.Info("GeoIP 数据库已更新", "size_mb", written>>20)
	loaded, buildDate, dbType := s.geoipDB.Status()
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":         true,
		"loaded":     loaded,
		"build_date": buildDate,
		"db_type":    dbType,
		"size_bytes": written,
	})
}

// ---------------------------------------------------------------------------
// GeoIP 数据库自动更新(手动立即更新 + 定时更新)
// ---------------------------------------------------------------------------

// geoIPUpdateDefaults 默认更新配置(URL 为用户提供的镜像;定时默认关闭,管理端开启后生效)。
func geoIPUpdateDefaults() domain.GeoIPUpdateSettings {
	return domain.GeoIPUpdateSettings{
		Enabled:      false,
		IntervalDays: 30,
		URL:          "https://cdn.dnomd343.top/geolite2/City.mmdb.xz",
	}
}

// geoIPUpdateSettings 读取 GeoIP 自动更新配置(无记录时返回默认值)。
func (s *Server) geoIPUpdateSettings(ctx context.Context) domain.GeoIPUpdateSettings {
	var out domain.GeoIPUpdateSettings
	raw, ok, err := s.store.GetSetting(ctx, domain.SettingKeyGeoIPUpdate)
	if err != nil || !ok {
		return geoIPUpdateDefaults()
	}
	_ = json.Unmarshal(raw, &out)
	if out.IntervalDays < 1 || out.IntervalDays > 365 {
		out.IntervalDays = geoIPUpdateDefaults().IntervalDays
	}
	if strings.TrimSpace(out.URL) == "" {
		out.URL = geoIPUpdateDefaults().URL
	}
	return out
}

// saveGeoIPUpdateSettings 保存更新配置并回填执行结果(LastUpdateAt/LastResult)。
// actor 为操作人(定时任务无用户上下文时传 0 表示系统自动)。
func (s *Server) saveGeoIPUpdateSettings(ctx context.Context, actor int64, c domain.GeoIPUpdateSettings) error {
	return s.store.PutSetting(ctx, actor, domain.SettingKeyGeoIPUpdate, domain.SettingJSON(c))
}

// handleAdminGetGeoIPUpdateSettings 读取 GeoIP 自动更新配置。
func (s *Server) handleAdminGetGeoIPUpdateSettings(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.geoIPUpdateSettings(r.Context()))
}

// handleAdminPutGeoIPUpdateSettings 保存 GeoIP 自动更新配置(开关/间隔/下载地址)。
func (s *Server) handleAdminPutGeoIPUpdateSettings(w http.ResponseWriter, r *http.Request) {
	var req domain.GeoIPUpdateSettings
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "请求体格式错误")
		return
	}
	req.URL = strings.TrimSpace(req.URL)
	if !strings.HasPrefix(req.URL, "http://") && !strings.HasPrefix(req.URL, "https://") {
		writeErr(w, http.StatusBadRequest, "下载地址必须以 http:// 或 https:// 开头")
		return
	}
	if req.IntervalDays < 1 || req.IntervalDays > 365 {
		writeErr(w, http.StatusBadRequest, "更新间隔需在 1~365 天之间")
		return
	}
	// 保留上次执行结果(仅允许覆盖本次保存的字段)
	prev := s.geoIPUpdateSettings(r.Context())
	req.LastUpdateAt, req.LastResult = prev.LastUpdateAt, prev.LastResult
	if err := s.saveGeoIPUpdateSettings(r.Context(), currentUserID(r), req); err != nil {
		writeErr(w, http.StatusInternalServerError, "保存失败")
		return
	}
	writeJSON(w, http.StatusOK, req)
}

// geoIPUpdateMu 防止手动/定时更新并发执行(下载耗时数分钟,串行化避免重复下载)。
var geoIPUpdateMu sync.Mutex

// updateGeoIPNow 执行一次在线更新(手动或定时共用),返回结果描述。
// 成功时回填 LastUpdateAt;失败时回填 LastResult 便于管理端排查,不影响现有数据库。
func (s *Server) updateGeoIPNow(ctx context.Context, cfg domain.GeoIPUpdateSettings) string {
	geoIPUpdateMu.Lock()
	defer geoIPUpdateMu.Unlock()

	s.logger.Info("GeoIP 数据库开始在线更新", "url", cfg.URL)
	written, buildDate, dbType, err := s.geoipDB.UpdateFromURL(ctx, cfg.URL)
	if err != nil {
		s.logger.Warn("GeoIP 数据库更新失败", "error", err)
		cfg.LastResult = "失败: " + err.Error()
		_ = s.saveGeoIPUpdateSettings(ctx, 0, cfg)
		return cfg.LastResult
	}
	s.logger.Info("GeoIP 数据库更新成功", "build", buildDate, "type", dbType, "size", written)
	cfg.LastUpdateAt = time.Now().Format(time.RFC3339)
	cfg.LastResult = "成功: 数据库日期 " + buildDate
	_ = s.saveGeoIPUpdateSettings(ctx, 0, cfg)
	return cfg.LastResult
}

// handleAdminGeoIPUpdateNow 手动立即更新(使用已保存的下载地址,可用请求体 URL 覆盖)。
func (s *Server) handleAdminGeoIPUpdateNow(w http.ResponseWriter, r *http.Request) {
	if s.geoipDB == nil {
		writeErr(w, http.StatusServiceUnavailable, "GeoIP 服务未初始化")
		return
	}
	cfg := s.geoIPUpdateSettings(r.Context())
	var req struct {
		URL string `json:"url"` // 可选:覆盖已保存的下载地址(仅本次生效)
	}
	_ = decodeJSON(r, &req)
	if u := strings.TrimSpace(req.URL); u != "" {
		if !strings.HasPrefix(u, "http://") && !strings.HasPrefix(u, "https://") {
			writeErr(w, http.StatusBadRequest, "下载地址必须以 http:// 或 https:// 开头")
			return
		}
		cfg.URL = u
	}
	result := s.updateGeoIPNow(r.Context(), cfg)
	if strings.HasPrefix(result, "失败") {
		writeErr(w, http.StatusInternalServerError, result)
		return
	}
	loaded, buildDate, dbType := s.geoipDB.Status()
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":         true,
		"result":     result,
		"loaded":     loaded,
		"build_date": buildDate,
		"db_type":    dbType,
	})
}

// StartGeoIPUpdater 启动 GeoIP 定时更新协程:每小时检查一次,距上次成功更新超过
// IntervalDays 且开关开启时自动下载更新。ctx 取消时退出。
func (s *Server) StartGeoIPUpdater(ctx context.Context) {
	if s.geoipDB == nil {
		return
	}
	go func() {
		ticker := time.NewTicker(1 * time.Hour)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				cfg := s.geoIPUpdateSettings(ctx)
				if !cfg.Enabled {
					continue
				}
				last, err := time.Parse(time.RFC3339, cfg.LastUpdateAt)
				if err == nil && time.Since(last) < time.Duration(cfg.IntervalDays)*24*time.Hour {
					continue // 未到更新周期
				}
				s.updateGeoIPNow(ctx, cfg)
			}
		}
	}()
}
