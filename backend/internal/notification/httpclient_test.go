package notification

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"
)

func TestIsAllowedWebhookIP(t *testing.T) {
	tests := []struct {
		ip           string
		allowPrivate bool
		want         bool
	}{
		{"8.8.8.8", false, true},
		{"2606:4700::1111", false, true},
		{"127.0.0.1", true, false},
		{"::1", true, false},
		{"169.254.169.254", true, false}, // cloud metadata
		{"fd00:ec2::254", true, false},   // AWS IMDS IPv6
		{"::ffff:169.254.169.254", true, false},
		{"0.0.0.0", true, false},
		{"10.0.0.5", false, false},
		{"10.0.0.5", true, true},
		{"192.168.1.1", false, false},
		{"172.16.0.1", false, false},
		{"100.64.0.1", false, false},
		{"fc00::1", false, false},
	}
	for _, tt := range tests {
		got := isAllowedWebhookIP(netip.MustParseAddr(tt.ip), tt.allowPrivate)
		if got != tt.want {
			t.Errorf("isAllowedWebhookIP(%s, allowPrivate=%v) = %v, want %v", tt.ip, tt.allowPrivate, got, tt.want)
		}
	}
}

func TestWebhookClientBlocksLoopback(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {}))
	defer srv.Close()

	// Even with private targets allowed, loopback must be refused.
	client := newWebhookClient(true)
	req, _ := http.NewRequestWithContext(context.Background(), http.MethodPost, srv.URL, nil)
	_, err := client.Do(req)
	if !errors.Is(err, errBlockedAddress) {
		t.Fatalf("expected blocked address error, got %v", err)
	}
}

func TestValidateWebhookURL(t *testing.T) {
	for _, u := range []string{"https://hooks.slack.com/services/x", "http://example.com/hook"} {
		if err := ValidateWebhookURL(u); err != nil {
			t.Errorf("%s should be valid: %v", u, err)
		}
	}
	for _, u := range []string{"file:///etc/passwd", "gopher://x", "ftp://x/y", "/relative", "https://", ""} {
		if err := ValidateWebhookURL(u); err == nil {
			t.Errorf("%s should be rejected", u)
		}
	}
}
