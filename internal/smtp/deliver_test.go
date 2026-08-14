package smtp

import (
	"context"
	"errors"
	"net"
	"testing"
	"time"

	"github.com/mawtemail/mawtemail/internal/storage"
	"github.com/mawtemail/mawtemail/internal/store"
)

func TestScanMessagePolicy(t *testing.T) {
	t.Run("virus is always rejected", func(t *testing.T) {
		r := &Router{scanner: func(context.Context, []byte) (string, error) {
			return "Eicar-Test-Signature", errors.New("found")
		}}
		var virusErr *VirusError
		if err := r.scanMessage(context.Background(), []byte("mail")); !errors.As(err, &virusErr) {
			t.Fatalf("expected VirusError, got %v", err)
		}
	})
	t.Run("scanner failure is open by default", func(t *testing.T) {
		r := &Router{scanner: func(context.Context, []byte) (string, error) { return "", errors.New("offline") }}
		if err := r.scanMessage(context.Background(), []byte("mail")); err != nil {
			t.Fatalf("fail-open should allow mail: %v", err)
		}
	})
	t.Run("scanner failure can be closed", func(t *testing.T) {
		r := &Router{
			scanner:             func(context.Context, []byte) (string, error) { return "", errors.New("offline") },
			antivirusFailClosed: true,
		}
		if err := r.scanMessage(context.Background(), []byte("mail")); err == nil {
			t.Fatal("fail-closed should reject mail temporarily")
		}
	})
}

func TestMatchesSpamFields(t *testing.T) {
	raw := []byte("From: Offers <offers@example.com>\r\nSubject: Limited Deal\r\nX-Campaign: summer-42\r\nContent-Type: text/plain; charset=utf-8\r\n\r\nClaim your coupon today")
	tests := []struct {
		name  string
		field string
		word  string
		want  bool
	}{
		{"from", "from_address", "offers@EXAMPLE.com", true},
		{"subject", "subject", "limited deal", true},
		{"body", "body", "COUPON", true},
		{"header", "header", "summer-42", true},
		{"miss", "subject", "invoice", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := matchesSpamFields(map[string][]string{tt.field: {tt.word}}, raw); got != tt.want {
				t.Fatalf("matchesSpamFields() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestIsDNSBLSpam(t *testing.T) {
	r := &Router{}

	// 未配置 RBL → 不查询
	if r.isDNSBLSpam(context.Background(), net.ParseIP("203.0.113.7")) {
		t.Error("未配置 RBL 不应命中")
	}
	r.rbls = []string{"example.invalid"}

	// nil IP → 不查询(已认证/Webmail 发送场景)
	if r.isDNSBLSpam(context.Background(), nil) {
		t.Error("nil IP 不应命中")
	}
	// 查询不存在的 RBL 域名 → 不命中(返回 false)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if r.isDNSBLSpam(ctx, net.ParseIP("203.0.113.7")) {
		t.Error("不存在的 RBL 不应命中")
	}
}

func TestAutoImportantHit(t *testing.T) {
	tests := []struct {
		name     string
		priority bool
		starred  bool
		want     bool
	}{
		{"发件方高优先级命中", true, false, true},
		{"星标联系人命中", false, true, true},
		{"双命中", true, true, true},
		{"均不命中", false, false, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := autoImportantHit(tt.priority, tt.starred); got != tt.want {
				t.Fatalf("autoImportantHit(%v, %v) = %v, want %v", tt.priority, tt.starred, got, tt.want)
			}
		})
	}
}

// 编译期验证:Router 依赖的 store/storage 类型可实例化(防止签名漂移)。
var _ = (*Router)(nil)
var _ = storage.New
var _ = store.Open
