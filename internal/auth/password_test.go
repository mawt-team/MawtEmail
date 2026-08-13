package auth

import (
	"strings"
	"testing"
)

func TestHashAndVerify(t *testing.T) {
	hash, err := HashPassword("correct horse battery staple")
	if err != nil {
		t.Fatalf("HashPassword 失败: %v", err)
	}
	if !strings.HasPrefix(string(hash), "argon2id$") {
		t.Fatalf("哈希格式异常: %s", hash)
	}

	ok, err := VerifyPassword(hash, "correct horse battery staple")
	if err != nil || !ok {
		t.Fatalf("正确密码应验证通过: ok=%v err=%v", ok, err)
	}

	ok, err = VerifyPassword(hash, "wrong password")
	if err != nil || ok {
		t.Fatalf("错误密码应验证失败: ok=%v err=%v", ok, err)
	}
}

func TestVerifyMalformedHash(t *testing.T) {
	if _, err := VerifyPassword([]byte("not-a-hash"), "x"); err == nil {
		t.Fatal("畸形哈希应返回错误")
	}
}

func TestGeneratePassword(t *testing.T) {
	// 长度与字符类别覆盖
	for _, n := range []int{8, 12, 16} {
		p, err := GeneratePassword(n)
		if err != nil {
			t.Fatalf("GeneratePassword(%d) 失败: %v", n, err)
		}
		if len(p) != n {
			t.Errorf("GeneratePassword(%d) 长度 = %d,期望 %d", n, len(p), n)
		}
		if !strings.ContainsAny(p, pwUpper) || !strings.ContainsAny(p, pwLower) ||
			!strings.ContainsAny(p, pwDigits) || !strings.ContainsAny(p, pwSymbols) {
			t.Errorf("密码 %q 缺少某一类字符(大写/小写/数字/特殊)", p)
		}
	}
	// 短于 8 位时按 16 位处理
	if p, _ := GeneratePassword(4); len(p) != 16 {
		t.Errorf("GeneratePassword(4) 长度 = %d,期望 16", len(p))
	}
	// 多次生成不应重复
	seen := map[string]bool{}
	for i := 0; i < 20; i++ {
		p, err := GeneratePassword(16)
		if err != nil {
			t.Fatalf("GeneratePassword 失败: %v", err)
		}
		if seen[p] {
			t.Errorf("生成的密码重复: %s", p)
		}
		seen[p] = true
	}
	// 生成的密码应能通过 HashPassword/VerifyPassword 闭环
	p, _ := GeneratePassword(16)
	h, err := HashPassword(p)
	if err != nil {
		t.Fatalf("哈希失败: %v", err)
	}
	if ok, _ := VerifyPassword(h, p); !ok {
		t.Error("生成的密码应能通过验证")
	}
}
