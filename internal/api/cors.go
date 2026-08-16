package api

import (
	"net/http"
	"strings"
)

// 安卓 App(Capacitor)内嵌 Webmail 时,页面 origin 是 https://localhost(打包资源,
// 无 /api 代理),请求线上服务器属于跨域,浏览器/WebView 会先发 OPTIONS 预检。
// 服务器必须放行 CORS,否则 App 内填写服务器地址后登录/API 全部失败。
// 默认白名单覆盖 Capacitor Android 的 localhost origins;其他客户端来源通过
// http.cors_origins 配置追加。JWT 走 Authorization 头(非 Cookie),无需 Allow-Credentials。
func (s *Server) corsMiddleware(next http.Handler) http.Handler {
	allowed := map[string]bool{
		"https://localhost":  true,
		"http://localhost":   true,
		"capacitor://localhost": true,
	}
	for _, o := range s.cfg.HTTP.CORSTrustedOrigins {
		if o = strings.TrimSuffix(strings.TrimSpace(o), "/"); o != "" {
			allowed[o] = true
		}
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if origin != "" && allowed[origin] {
			w.Header().Add("Vary", "Origin")
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, X-Device-ID")
			w.Header().Set("Access-Control-Max-Age", "86400")
			if r.Method == http.MethodOptions {
				w.WriteHeader(http.StatusNoContent)
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}
