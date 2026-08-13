package api

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"strings"

	"github.com/mawtemail/mawtemail/internal/domain"
)

// 站点品牌(管理端「站点品牌」设置):站点标题 + 图标(data URL)。
// 公开接口供客户端/管理端前端渲染品牌;favicon.ico 兜底首帧图标。

// maxFaviconBytes 站点图标大小上限(256KB,浏览器 favicon 场景足够)。
const maxFaviconBytes = 256 * 1024

// brandSettings 读取站点品牌设置(缺省为空:前端回落默认品牌)。
func (s *Server) brandSettings(ctx context.Context) domain.BrandSettings {
	var out domain.BrandSettings
	raw, ok, err := s.store.GetSetting(ctx, domain.SettingKeyBrand)
	if err != nil || !ok {
		return out
	}
	_ = json.Unmarshal(raw, &out)
	return out
}

// handlePublicBrand 公开品牌信息(登录/注册页与浏览器标签,无需认证)。
func (s *Server) handlePublicBrand(w http.ResponseWriter, r *http.Request) {
	b := s.brandSettings(r.Context())
	writeJSON(w, http.StatusOK, map[string]string{
		"site_name": b.SiteName,
		"favicon":   b.LogoDataURL,
	})
}

// handleFavicon 输出站点图标(浏览器默认请求 /favicon.ico;未设置时 204)。
func (s *Server) handleFavicon(w http.ResponseWriter, r *http.Request) {
	b := s.brandSettings(r.Context())
	if b.LogoDataURL == "" {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	ct, data, ok := parseImageDataURL(b.LogoDataURL)
	if !ok {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	w.Header().Set("Content-Type", ct)
	w.Header().Set("Cache-Control", "public, max-age=3600")
	_, _ = w.Write(data)
}

// parseImageDataURL 解析图片 data URL,校验 MIME 与大小;不合法返回 ok=false。
func parseImageDataURL(s string) (ct string, data []byte, ok bool) {
	if !strings.HasPrefix(s, "data:") {
		return "", nil, false
	}
	rest := s[len("data:"):]
	comma := strings.Index(rest, ",")
	if comma <= 0 {
		return "", nil, false
	}
	meta, b64 := rest[:comma], rest[comma+1:]
	ct = meta
	if i := strings.IndexByte(meta, ';'); i > 0 {
		ct = meta[:i]
	}
	if !strings.HasPrefix(ct, "image/") || !strings.Contains(meta, "base64") {
		return "", nil, false
	}
	data, err := base64.StdEncoding.DecodeString(b64)
	if err != nil || len(data) == 0 || len(data) > maxFaviconBytes {
		return "", nil, false
	}
	return ct, data, true
}
