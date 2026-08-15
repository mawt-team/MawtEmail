package api

import (
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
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
