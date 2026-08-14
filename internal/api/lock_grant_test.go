package api

import (
	"context"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/mawtemail/mawtemail/internal/auth"
)

func TestMailUnlockGrantBoundToAccessSessionAndExpires(t *testing.T) {
	s := &Server{unlockGrants: make(map[string]time.Time)}
	req := httptest.NewRequest("GET", "/api/v1/mails/1", nil)
	req = req.WithContext(context.WithValue(req.Context(), claimsKey, &auth.Claims{UserID: 9, JTI: "session-a"}))
	s.grantMailUnlock(req)
	if !s.hasMailUnlock(req) {
		t.Fatal("new grant must be valid")
	}
	other := httptest.NewRequest("GET", "/api/v1/mails/1", nil)
	other = other.WithContext(context.WithValue(other.Context(), claimsKey, &auth.Claims{UserID: 9, JTI: "session-b"}))
	if s.hasMailUnlock(other) {
		t.Fatal("grant must not cross access sessions")
	}
	key := unlockGrantKey(req)
	s.unlockMu.Lock()
	s.unlockGrants[key] = time.Now().Add(-time.Second)
	s.unlockMu.Unlock()
	if s.hasMailUnlock(req) {
		t.Fatal("expired grant must be rejected")
	}
}
