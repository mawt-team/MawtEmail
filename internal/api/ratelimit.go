package api

import (
	"net"
	"net/http"
	"net/netip"
	"sort"
	"strings"
	"sync"
	"time"
)

// loginLimiter 按客户端 IP 限制登录尝试频率,并锁定连续失败的 IP。
// 纯内存实现,适合单实例部署;多实例场景可换成 Redis(不在当前范围)。
// 参数可通过管理端「登录爆破限制」动态调整(setConfig 实时生效)。
type loginLimiter struct {
	mu   sync.Mutex
	byIP map[string]*ipState
	cfg  limiterConfig // 当前生效配置(启动为默认值,管理端保存后实时更新)
}

// ipState 是单个 IP 的登录状态。
type ipState struct {
	// 滑动窗口内的时间戳(登录尝试,无论成败)
	window []time.Time
	// 连续失败次数
	fails int
	// 锁定截止时间;零值表示未锁定
	lockedUntil time.Time
}

// limiterConfig 限流参数。
type limiterConfig struct {
	enabled     bool          // 总开关(默认开启)
	windowSize  time.Duration // 统计窗口(默认 15 分钟)
	maxAttempt  int           // 窗口内最大尝试次数(默认 20)
	maxFails    int           // 连续失败锁定阈值(默认 5)
	lockFor     time.Duration // 锁定时长(默认 15 分钟)
}

var defaultLimiterConfig = limiterConfig{
	enabled:    true,
	windowSize: 15 * time.Minute,
	maxAttempt: 20,
	maxFails:   5,
	lockFor:    15 * time.Minute,
}

// newLoginLimiter 创建限流器。
func newLoginLimiter() *loginLimiter {
	return &loginLimiter{byIP: make(map[string]*ipState), cfg: defaultLimiterConfig}
}

// setConfig 更新限流参数并实时生效。关闭保护时同时清空全部状态,
// 重新开启后不受历史失败计数影响。
func (l *loginLimiter) setConfig(c limiterConfig) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.cfg = c
	if !c.enabled {
		clear(l.byIP)
	}
}

// allow 判断 IP 是否允许发起一次登录尝试;允许时记录本次尝试。
// 返回 false 表示尝试过多或处于锁定中。
func (l *loginLimiter) allow(ip string, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()

	cfg := l.cfg
	if !cfg.enabled {
		return true // 爆破保护关闭:不记录也不限制
	}

	st := l.byIP[ip]
	if st == nil {
		st = &ipState{}
		l.byIP[ip] = st
	}

	if !st.lockedUntil.IsZero() {
		if now.Before(st.lockedUntil) {
			return false
		}
		// 锁定期已过,重置状态
		st.lockedUntil = time.Time{}
		st.fails = 0
		st.window = nil
	}

	// 清理窗口外的旧记录
	cutoff := now.Add(-cfg.windowSize)
	kept := st.window[:0]
	for _, t := range st.window {
		if t.After(cutoff) {
			kept = append(kept, t)
		}
	}
	st.window = kept

	if len(st.window) >= cfg.maxAttempt {
		return false
	}
	st.window = append(st.window, now)
	return true
}

// fail 记录一次登录失败;达到阈值后锁定 IP。
func (l *loginLimiter) fail(ip string, now time.Time) {
	l.mu.Lock()
	defer l.mu.Unlock()

	cfg := l.cfg
	if !cfg.enabled {
		return // 爆破保护关闭:不计数不锁定
	}

	st := l.byIP[ip]
	if st == nil {
		st = &ipState{}
		l.byIP[ip] = st
	}
	st.fails++
	if st.fails >= cfg.maxFails {
		st.lockedUntil = now.Add(cfg.lockFor)
	}
}

// success 记录一次登录成功,清除该 IP 的失败计数。
func (l *loginLimiter) success(ip string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if st := l.byIP[ip]; st != nil {
		st.fails = 0
	}
}

// LockedIP 是当前被限流锁定的 IP 快照(管理端安全审计页用)。
type LockedIP struct {
	IP    string    `json:"ip"`
	Until time.Time `json:"until"` // 解锁时间
}

// lockedSnapshot 返回当前锁定中的 IP 列表(只读快照,已过期的剔除)。
func (l *loginLimiter) lockedSnapshot(now time.Time) []LockedIP {
	l.mu.Lock()
	defer l.mu.Unlock()
	out := []LockedIP{}
	for ip, st := range l.byIP {
		if !st.lockedUntil.IsZero() && now.Before(st.lockedUntil) {
			out = append(out, LockedIP{IP: ip, Until: st.lockedUntil})
		}
	}
	// 按解锁时间排序,便于展示
	sort.Slice(out, func(i, j int) bool { return out[i].Until.Before(out[j].Until) })
	return out
}

// unlock 手动解锁指定 IP(管理员操作);返回是否命中一个锁定中的 IP。
func (l *loginLimiter) unlock(ip string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	st := l.byIP[ip]
	if st == nil || st.lockedUntil.IsZero() {
		return false
	}
	st.lockedUntil = time.Time{}
	st.fails = 0
	st.window = nil
	return true
}

// cleanup 周期清理长期不活跃的 IP 状态,防止内存增长。
func (l *loginLimiter) cleanup(olderThan time.Duration, now time.Time) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for ip, st := range l.byIP {
		if st.lockedUntil.IsZero() && len(st.window) == 0 {
			delete(l.byIP, ip)
			continue
		}
		// 窗口全过期且未锁定也删除
		if st.lockedUntil.IsZero() {
			cutoff := now.Add(-olderThan)
			allOld := true
			for _, t := range st.window {
				if t.After(cutoff) {
					allOld = false
					break
				}
			}
			if allOld {
				delete(l.byIP, ip)
			}
		}
	}
}

// sendLimiter 按用户限制发信频率(防被攻破账号成为垃圾邮件出口),每分钟上限 120 封。
// 纯内存实现,适合单实例部署。
type sendLimiter struct {
	mu     sync.Mutex
	byUser map[int64]*sendState
}

// sendState 是单个用户的当前分钟窗口计数。
type sendState struct {
	windowStart time.Time
	count       int
}

func newSendLimiter() *sendLimiter {
	return &sendLimiter{byUser: make(map[int64]*sendState)}
}

// allow 判断该用户在当前分钟窗口内是否允许继续发信(放行时计数+1)。
func (l *sendLimiter) allow(userID int64, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	st := l.byUser[userID]
	if st == nil {
		st = &sendState{windowStart: now}
		l.byUser[userID] = st
	}
	if now.Sub(st.windowStart) >= time.Minute {
		st.windowStart = now
		st.count = 0
	}
	if st.count >= 120 {
		return false
	}
	st.count++
	return true
}

// cleanup 清理超过 idle 未活跃的条目,防内存增长。
func (l *sendLimiter) cleanup(idle time.Duration, now time.Time) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for uid, st := range l.byUser {
		if now.Sub(st.windowStart) > idle {
			delete(l.byUser, uid)
		}
	}
}

// pixelLimiter 是追踪像素端点的按 IP 简单限流(防脚本反复请求刷数据库)。
// 邮件客户端/浏览器加载像素属低频操作,每分钟每 IP 上限 300 次足够正常场景。
type pixelLimiter struct {
	mu   sync.Mutex
	byIP map[string]*pixelState
}

// pixelState 是单个 IP 的当前分钟窗口计数。
type pixelState struct {
	windowStart time.Time
	count       int
}

func newPixelLimiter() *pixelLimiter {
	return &pixelLimiter{byIP: make(map[string]*pixelState)}
}

// allow 判断该 IP 在当前分钟窗口内是否允许继续访问(放行时计数+1)。
func (l *pixelLimiter) allow(ip string, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	st := l.byIP[ip]
	if st == nil {
		st = &pixelState{windowStart: now}
		l.byIP[ip] = st
	}
	if now.Sub(st.windowStart) >= time.Minute {
		st.windowStart = now
		st.count = 0
	}
	if st.count >= 300 {
		return false
	}
	st.count++
	return true
}

// cleanup 清理超过 idle 未活跃的条目,防内存增长。
func (l *pixelLimiter) cleanup(idle time.Duration, now time.Time) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for ip, st := range l.byIP {
		if now.Sub(st.windowStart) > idle {
			delete(l.byIP, ip)
		}
	}
}

// clientIP 从请求中提取客户端 IP:优先取 X-Forwarded-For(反代场景),
// 其次取 RemoteAddr。返回 "" 表示无法识别。
func (s *Server) clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	peer, err := netip.ParseAddr(strings.TrimSpace(host))
	if err != nil {
		return host
	}
	peer = peer.Unmap()
	if !s.isTrustedProxy(peer) {
		return peer.String()
	}
	parts := strings.Split(r.Header.Get("X-Forwarded-For"), ",")
	for i := len(parts) - 1; i >= 0; i-- {
		addr, err := netip.ParseAddr(strings.TrimSpace(parts[i]))
		if err != nil {
			continue
		}
		addr = addr.Unmap()
		if !s.isTrustedProxy(addr) {
			return addr.String()
		}
	}
	return peer.String()
}

func (s *Server) isTrustedProxy(addr netip.Addr) bool {
	for _, prefix := range s.trustedProxies {
		if prefix.Contains(addr) {
			return true
		}
	}
	return false
}
