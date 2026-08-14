package api

import (
	"testing"

	"github.com/mawtemail/mawtemail/internal/store"
)

func TestAdminAccessRequiresPermission(t *testing.T) {
	if adminAccessAllowed(permSet{}) {
		t.Fatal("ordinary user without an RBAC permission must not access admin")
	}
	if !adminAccessAllowed(permSet{"users.read": {0}}) {
		t.Fatal("delegated RBAC administrator should retain access")
	}
}

func TestSelectTrustedEmail(t *testing.T) {
	emails := store.TrustedEmails{Primary: "primary@example.com", Backup: "backup@example.com"}
	if got := selectTrustedEmail(emails, ""); got != emails.Primary {
		t.Fatalf("default slot = %q, want primary", got)
	}
	if got := selectTrustedEmail(emails, "backup"); got != emails.Backup {
		t.Fatalf("backup slot = %q, want backup", got)
	}
}

func TestTrustedEmailVerificationPurposeIsUserScoped(t *testing.T) {
	a := trustedEmailPurpose(1, "primary")
	b := trustedEmailPurpose(2, "primary")
	c := trustedEmailPurpose(1, "backup")
	if a == b || a == c || b == c {
		t.Fatal("verification purposes must be isolated by user and slot")
	}
}
