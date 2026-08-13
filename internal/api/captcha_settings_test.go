package api

import (
	"testing"

	"github.com/mawtemail/mawtemail/internal/domain"
)

// TestNormalizeCaptchaLegacy 旧版单一开关 enabled=true 时,登录/注册开关均继承为开。
func TestNormalizeCaptchaLegacy(t *testing.T) {
	c := normalizeCaptcha(domain.CaptchaSettings{Enabled: true})
	if !c.LoginEnabled || !c.RegisterEnabled {
		t.Fatalf("旧版 enabled 应同时开启登录/注册, got %+v", c)
	}
}

// TestNormalizeCaptchaSplit 新版分别开关时,enabled 不再影响结果。
func TestNormalizeCaptchaSplit(t *testing.T) {
	c := normalizeCaptcha(domain.CaptchaSettings{Enabled: true, LoginEnabled: true})
	if !c.LoginEnabled || c.RegisterEnabled {
		t.Fatalf("仅登录开关应保持, got %+v", c)
	}
	c = normalizeCaptcha(domain.CaptchaSettings{LoginEnabled: false, RegisterEnabled: true})
	if c.LoginEnabled || !c.RegisterEnabled {
		t.Fatalf("仅注册开关应保持, got %+v", c)
	}
}

// TestNormalizeCaptchaEmpty 全关时保持全关。
func TestNormalizeCaptchaEmpty(t *testing.T) {
	c := normalizeCaptcha(domain.CaptchaSettings{})
	if c.LoginEnabled || c.RegisterEnabled {
		t.Fatalf("全关应保持, got %+v", c)
	}
}

// TestNormalizeLoginLimitDefaults 未配置(零值)时数值回落默认值,enabled 原样保留。
func TestNormalizeLoginLimitDefaults(t *testing.T) {
	c := normalizeLoginLimit(domain.LoginLimitSettings{Enabled: true})
	if !c.Enabled || c.MaxAttempt != 20 || c.MaxFails != 5 || c.WindowMinutes != 15 || c.LockMinutes != 15 {
		t.Fatalf("零值应回落默认参数且保留 enabled, got %+v", c)
	}
}

// TestNormalizeLoginLimitClamp 越界数值被钳制,用户显式关闭保持关闭。
func TestNormalizeLoginLimitClamp(t *testing.T) {
	c := normalizeLoginLimit(domain.LoginLimitSettings{
		Enabled:       false,
		MaxAttempt:    99999,
		MaxFails:      0,
		WindowMinutes: -5,
		LockMinutes:   30,
	})
	if c.Enabled {
		t.Fatal("用户显式关闭应保持关闭")
	}
	if c.MaxAttempt != 20 || c.MaxFails != 5 || c.WindowMinutes != 15 || c.LockMinutes != 30 {
		t.Fatalf("越界应钳制/回落, got %+v", c)
	}
}

// TestPortOf 从监听地址提取端口;空串/非法返回 0。
func TestPortOf(t *testing.T) {
	cases := []struct {
		in   string
		want int
	}{
		{":587", 587},
		{"587", 587},
		{"0.0.0.0:993", 993},
		{"127.0.0.1:52143", 52143},
		{"", 0},
		{":0", 0},
		{"abc", 0},
		{":70000", 0},
		{":-1", 0},
	}
	for _, c := range cases {
		if got := portOf(c.in); got != c.want {
			t.Errorf("portOf(%q) = %d, want %d", c.in, got, c.want)
		}
	}
}
