// Package metrics 提供零依赖的 Prometheus 文本格式指标注册表,
// 供 /metrics 端点暴露收发量、队列深度等运维指标。
package metrics

import (
	"fmt"
	"net/http"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
)

// Registry 是指标注册表,线程安全。
type Registry struct {
	mu       sync.Mutex
	counters map[string]*int64
	gauges   map[string]*int64
	help     map[string]string
}

// New 创建指标注册表。
func New() *Registry {
	return &Registry{
		counters: make(map[string]*int64),
		gauges:   make(map[string]*int64),
		help:     make(map[string]string),
	}
}

// Inc 计数器 +1。
func (r *Registry) Inc(name, help string) {
	r.Add(name, help, 1)
}

// Add 计数器增加 delta。
func (r *Registry) Add(name, help string, delta int64) {
	r.mu.Lock()
	p, ok := r.counters[name]
	if !ok {
		p = new(int64)
		r.counters[name] = p
		r.help[name] = help
	}
	r.mu.Unlock()
	atomic.AddInt64(p, delta)
}

// SetGauge 设置仪表值。
func (r *Registry) SetGauge(name, help string, v int64) {
	r.mu.Lock()
	p, ok := r.gauges[name]
	if !ok {
		p = new(int64)
		r.gauges[name] = p
		r.help[name] = help
	}
	r.mu.Unlock()
	atomic.StoreInt64(p, v)
}

// Values 返回全部计数与仪表值(管理端系统状态页 JSON 展示用)。
func (r *Registry) Values() map[string]int64 {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make(map[string]int64, len(r.counters)+len(r.gauges))
	for n, p := range r.counters {
		out[n] = atomic.LoadInt64(p)
	}
	for n, p := range r.gauges {
		out[n] = atomic.LoadInt64(p)
	}
	return out
}

// Snapshot 生成 Prometheus 文本格式输出。
func (r *Registry) Snapshot() string {
	r.mu.Lock()
	names := make([]string, 0, len(r.counters)+len(r.gauges))
	for n := range r.counters {
		names = append(names, n)
	}
	for n := range r.gauges {
		names = append(names, n)
	}
	sort.Strings(names)
	var b strings.Builder
	for _, n := range names {
		fmt.Fprintf(&b, "# HELP %s %s\n", n, r.help[n])
		fmt.Fprintf(&b, "# TYPE %s counter\n", n)
		if p, ok := r.counters[n]; ok {
			fmt.Fprintf(&b, "%s %d\n", n, atomic.LoadInt64(p))
			continue
		}
		fmt.Fprintf(&b, "# TYPE %s gauge\n", n)
		if p, ok := r.gauges[n]; ok {
			fmt.Fprintf(&b, "%s %d\n", n, atomic.LoadInt64(p))
		}
	}
	r.mu.Unlock()
	return b.String()
}

// Handler 返回 /metrics 端点处理器。
func (r *Registry) Handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
		_, _ = w.Write([]byte(r.Snapshot()))
	})
}
