package fetch

import (
	"context"
	"net/netip"
	"testing"
)

func TestIsPublicDestination(t *testing.T) {
	tests := []struct {
		ip   string
		want bool
	}{
		{"8.8.8.8", true},
		{"2606:4700:4700::1111", true},
		{"127.0.0.1", false},
		{"10.0.0.1", false},
		{"169.254.169.254", false},
		{"::1", false},
		{"fc00::1", false},
		{"fe80::1", false},
		{"0.0.0.0", false},
		{"224.0.0.1", false},
	}
	for _, tt := range tests {
		t.Run(tt.ip, func(t *testing.T) {
			if got := isPublicDestination(netip.MustParseAddr(tt.ip)); got != tt.want {
				t.Fatalf("isPublicDestination(%s) = %v, want %v", tt.ip, got, tt.want)
			}
		})
	}
}

func TestValidateEndpointRejectsPrivateAndInvalidTargets(t *testing.T) {
	for _, target := range []struct {
		host string
		port int
	}{
		{"127.0.0.1", 993},
		{"169.254.169.254", 80},
		{"::1", 993},
		{"8.8.8.8", 0},
		{"8.8.8.8", 65536},
	} {
		if err := ValidateEndpoint(context.Background(), target.host, target.port); err == nil {
			t.Fatalf("ValidateEndpoint(%q, %d) unexpectedly succeeded", target.host, target.port)
		}
	}
}

func TestMaxMessageBytesUsesSafeDefault(t *testing.T) {
	if got := maxMessageBytes(&Account{}); got != defaultMaxMessageBytes {
		t.Fatalf("default limit = %d, want %d", got, defaultMaxMessageBytes)
	}
	if got := maxMessageBytes(&Account{MaxMessageBytes: 1234}); got != 1234 {
		t.Fatalf("configured limit = %d, want 1234", got)
	}
}
