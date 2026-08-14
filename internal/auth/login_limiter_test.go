package auth

import (
	"testing"
	"time"
)

func TestLoginLimiterLocksByIPAndAccount(t *testing.T) {
	l := NewLoginLimiter()
	now := time.Unix(1000, 0)
	key := LoginLimitKey("192.0.2.10", " User@Example.com ")
	for i := 0; i < 5; i++ {
		l.Failure(key, now.Add(time.Duration(i)*time.Second))
	}
	if l.Allow(key, now.Add(10*time.Second)) {
		t.Fatal("fifth failure must lock the key")
	}
	other := LoginLimitKey("192.0.2.10", "other@example.com")
	if !l.Allow(other, now.Add(10*time.Second)) {
		t.Fatal("another account behind the same IP must not be locked")
	}
	if !l.Allow(key, now.Add(16*time.Minute)) {
		t.Fatal("lock must expire")
	}
}

func TestIssuePairSharesSessionJTI(t *testing.T) {
	i := NewIssuer("placeholder-access-secret-for-tests", "placeholder-refresh-secret-for-tests")
	access, refresh, err := i.IssuePair(7, "user@example.com", true)
	if err != nil {
		t.Fatal(err)
	}
	a, err := i.Verify(access)
	if err != nil {
		t.Fatal(err)
	}
	r, err := i.Verify(refresh)
	if err != nil {
		t.Fatal(err)
	}
	if a.JTI == "" || a.JTI != r.JTI {
		t.Fatalf("token pair must share a non-empty session JTI: access=%q refresh=%q", a.JTI, r.JTI)
	}
	if !r.IsAdmin {
		t.Fatal("refresh token must preserve the admin claim for rotation")
	}
}
