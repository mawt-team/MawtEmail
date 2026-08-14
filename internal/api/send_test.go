package api

import (
	"strings"
	"testing"
)

func TestTrackingRecipientsIncludeAllEnvelopeRecipients(t *testing.T) {
	got := allRecipients([]string{"to@example.com"}, []string{"cc@example.com"}, []string{"bcc@example.com"})
	want := []string{"to@example.com", "cc@example.com", "bcc@example.com"}
	if len(got) != len(want) {
		t.Fatalf("got %d recipients, want %d", len(got), len(want))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("recipient %d = %q, want %q", i, got[i], want[i])
		}
	}
}

func TestAppendTrackingPixelKeepsRecipientTokensSeparate(t *testing.T) {
	one := appendTrackingPixel("<p>hello</p>", "https://mail.example.com", "token-one")
	two := appendTrackingPixel("<p>hello</p>", "https://mail.example.com", "token-two")
	if !strings.Contains(one, "/track/token-one") || strings.Contains(one, "token-two") {
		t.Fatalf("first body has incorrect tracking token: %s", one)
	}
	if !strings.Contains(two, "/track/token-two") || strings.Contains(two, "token-one") {
		t.Fatalf("second body has incorrect tracking token: %s", two)
	}
}

// TestReceiptHeaderNeverNil 回归:receiptHeader 必须始终返回可写 map。
// 不请求已读回执时若返回 nil,发信流程往其中写入 Message-ID 会 panic,
// 导致 net/http 直接断开连接,前端只能看到网络错误(Failed to fetch)。
func TestReceiptHeaderNeverNil(t *testing.T) {
	for _, requested := range []bool{false, true} {
		h := receiptHeader("alice@example.com", requested)
		if h == nil {
			t.Fatalf("requested=%v: 返回了 nil map", requested)
		}
		// 模拟发信流程后续写入,nil map 会在此 panic
		h["Message-ID"] = "<abc@example.com>"

		notify, ok := h["Disposition-Notification-To"]
		if requested {
			if !ok || notify != "alice@example.com" {
				t.Fatalf("请求回执时应写入 Disposition-Notification-To,实际 %q(存在=%v)", notify, ok)
			}
		} else if ok {
			t.Fatalf("未请求回执却写入了 Disposition-Notification-To=%q", notify)
		}
	}
}
