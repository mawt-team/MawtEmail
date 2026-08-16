package api

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/mawt-dev/MawtEmail/internal/config"
)

// corsTestServer 构造一个只带 CORS 中间件的最小处理器(后端处理器无关紧要)。
func corsTestServer(extra ...string) http.Handler {
	s := &Server{cfg: &config.Config{}}
	s.cfg.HTTP.CORSTrustedOrigins = extra
	inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	return s.corsMiddleware(inner)
}

// TestCORSPreflight 安卓 App(https://localhost)的 OPTIONS 预检应直接 204 并返回放行头。
func TestCORSPreflight(t *testing.T) {
	h := corsTestServer()
	r := httptest.NewRequest(http.MethodOptions, "/api/v1/auth/login", nil)
	r.Header.Set("Origin", "https://localhost")
	r.Header.Set("Access-Control-Request-Method", "POST")
	r.Header.Set("Access-Control-Request-Headers", "content-type, authorization, x-device-id")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != http.StatusNoContent {
		t.Fatalf("预检应返回 204, got %d", w.Code)
	}
	if got := w.Header().Get("Access-Control-Allow-Origin"); got != "https://localhost" {
		t.Fatalf("Allow-Origin 应回显 https://localhost, got %q", got)
	}
	if got := w.Header().Get("Access-Control-Allow-Headers"); got == "" {
		t.Fatal("预检应返回 Allow-Headers")
	}
	if got := w.Header().Get("Access-Control-Allow-Methods"); got == "" {
		t.Fatal("预检应返回 Allow-Methods")
	}
	if got := w.Header().Get("Vary"); got != "Origin" {
		t.Fatalf("应设置 Vary: Origin, got %q", got)
	}
}

// TestCORSTrustedOrigin 白名单来源的普通请求带 CORS 响应头,且正常放行到后端。
func TestCORSTrustedOrigin(t *testing.T) {
	h := corsTestServer()
	r := httptest.NewRequest(http.MethodGet, "/api/v1/ping", nil)
	r.Header.Set("Origin", "https://localhost")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != http.StatusOK {
		t.Fatalf("应放行到后端, got %d", w.Code)
	}
	if got := w.Header().Get("Access-Control-Allow-Origin"); got != "https://localhost" {
		t.Fatalf("Allow-Origin 应回显, got %q", got)
	}
}

// TestCORSConfigExtraOrigin http.cors_origins 追加的来源同样放行。
func TestCORSConfigExtraOrigin(t *testing.T) {
	h := corsTestServer("https://app.example.com/")
	r := httptest.NewRequest(http.MethodGet, "/api/v1/ping", nil)
	r.Header.Set("Origin", "https://app.example.com")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if got := w.Header().Get("Access-Control-Allow-Origin"); got != "https://app.example.com" {
		t.Fatalf("配置追加的来源应放行, got %q", got)
	}
}

// TestCORSUntrustedOrigin 非白名单来源不加 CORS 头(浏览器仍会拦截),请求本身照常处理。
func TestCORSUntrustedOrigin(t *testing.T) {
	h := corsTestServer()
	r := httptest.NewRequest(http.MethodGet, "/api/v1/ping", nil)
	r.Header.Set("Origin", "https://evil.example.com")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if got := w.Header().Get("Access-Control-Allow-Origin"); got != "" {
		t.Fatalf("非白名单来源不应返回 Allow-Origin, got %q", got)
	}
	if w.Code != http.StatusOK {
		t.Fatalf("非白名单请求仍应正常处理, got %d", w.Code)
	}
}

// TestCORSNoOrigin 无 Origin 的请求(服务器/CLI/curl)不受影响。
func TestCORSNoOrigin(t *testing.T) {
	h := corsTestServer()
	r := httptest.NewRequest(http.MethodGet, "/api/v1/ping", nil)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if got := w.Header().Get("Access-Control-Allow-Origin"); got != "" {
		t.Fatalf("无 Origin 不应返回 CORS 头, got %q", got)
	}
	if w.Code != http.StatusOK {
		t.Fatalf("无 Origin 请求应正常处理, got %d", w.Code)
	}
}
