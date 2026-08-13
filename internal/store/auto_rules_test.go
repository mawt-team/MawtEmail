package store

import (
	"testing"
	"time"
)

// TestRuleActive 覆盖自动规则时间窗判定(规划要求:自动回复去重/时间窗单测)。
func TestRuleActive(t *testing.T) {
	now := time.Date(2026, 8, 10, 12, 0, 0, 0, time.UTC)
	before := now.Add(-2 * time.Hour)
	after := now.Add(2 * time.Hour)

	cases := []struct {
		name  string
		start *time.Time
		end   *time.Time
		want  bool
	}{
		{"无时间窗=始终生效", nil, nil, true},
		{"仅开始且已过", &before, nil, true},
		{"仅开始且未到", &after, nil, false},
		{"仅结束且已过", &before, nil, true},
		{"窗内", &before, &after, true},
		{"已结束", &before, &before, false},
	}
	for _, c := range cases {
		if got := RuleActive(c.start, c.end, now); got != c.want {
			t.Errorf("%s: RuleActive = %v, want %v", c.name, got, c.want)
		}
	}
	// 结束边界:now 恰等于 end 视为未超过(After 为 false)→ 生效
	end := now
	if !RuleActive(nil, &end, now) {
		t.Errorf("边界: now==end 应视为生效")
	}
}

// TestMatchBlacklist 覆盖黑名单匹配(精确地址/@域名 后缀,大小写不敏感)。
func TestMatchBlacklist(t *testing.T) {
	list := []string{"Spam@example.com", "@bad.org", ""}
	cases := []struct {
		from string
		want bool
	}{
		{"spam@EXAMPLE.com", true},
		{"any@bad.org", true},
		{"sub@x.bad.org", true},
		{"ok@good.org", false},
		{"", false},
	}
	for _, c := range cases {
		if got := MatchBlacklist(list, c.from); got != c.want {
			t.Errorf("MatchBlacklist(%q) = %v, want %v", c.from, got, c.want)
		}
	}
}
