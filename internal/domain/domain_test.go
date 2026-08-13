package domain

import "testing"

// TestValidatePassword 校验密码强度规则(安全相关,创建用户与重置密码共用)。
func TestValidatePassword(t *testing.T) {
	cases := []struct {
		pass string
		ok   bool
	}{
		{"", false},
		{"short", false},
		{"1234567", false},  // 7 位,低于下限
		{"12345678", true},  // 恰好 8 位
		{"AliceTest@9x2", true},
	}
	for _, c := range cases {
		err := ValidatePassword(c.pass)
		if c.ok && err != nil {
			t.Errorf("ValidatePassword(%q) = %v, 期望通过", c.pass, err)
		}
		if !c.ok && err == nil {
			t.Errorf("ValidatePassword(%q) = nil, 期望拒绝", c.pass)
		}
	}
}

// TestValidateAddress 回归既有地址校验。
func TestValidateAddress(t *testing.T) {
	if err := ValidateAddress("alice@example.com"); err != nil {
		t.Errorf("合法地址被拒绝: %v", err)
	}
	if err := ValidateAddress("not-an-address"); err == nil {
		t.Error("非法地址未被拒绝")
	}
}

// TestValidateLocalPart 校验注册账号命名规则(3-18 字符,字母开头,仅字母/数字/下划线)。
func TestValidateLocalPart(t *testing.T) {
	cases := []struct {
		local string
		ok    bool
	}{
		{"abc", true},        // 恰好 3 字符
		{"admin", true},      // 5 字符,字母开头(默认管理员名)
		{"alice1", true},     // 字母开头,含数字
		{"Alice_1234", true}, // 字母开头,含下划线与数字
		{"ab", false},        // 太短(<3)
		{"123456", false},    // 数字开头
		{"_abcdef", false},   // 下划线开头
		{"alice.x", false},   // 含点号(非法字符)
		{"abcdefghijklmnopqrstuvwxyz", false}, // 超长(>18)
	}
	for _, c := range cases {
		err := ValidateLocalPart(c.local)
		if c.ok && err != nil {
			t.Errorf("ValidateLocalPart(%q) = %v, 期望通过", c.local, err)
		}
		if !c.ok && err == nil {
			t.Errorf("ValidateLocalPart(%q) = nil, 期望拒绝", c.local)
		}
	}
}
