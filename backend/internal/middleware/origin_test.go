package middleware

import (
	"net/http/httptest"
	"testing"

	"github.com/gofiber/fiber/v2"
)

func TestOriginAllowed(t *testing.T) {
	allowed := []string{"http://localhost:3000", "https://velero.example.com/"}
	tests := []struct {
		origin, self string
		want         bool
	}{
		{"", "https://velero.example.com", true}, // non-browser client
		{"https://velero.example.com", "https://velero.example.com", true},
		{"https://VELERO.example.com", "https://velero.example.com", true},
		{"https://velero.example.com", "https://velero.example.com:443", true}, // default port
		{"http://localhost:3000", "http://backend:8080", true},                 // listed
		{"https://velero.example.com", "http://backend:8080", true},            // listed, trailing slash ignored
		{"http://dash.example.com", "https://dash.example.com", false},         // scheme differs
		{"https://dash.example.com:8443", "https://dash.example.com", false},   // port differs
		{"https://evil.example", "https://velero.example.com", false},
		{"https://velero.example.com.evil.example", "https://velero.example.com", false},
		{"null", "https://velero.example.com", false},
	}
	for _, tt := range tests {
		if got := OriginAllowed(tt.origin, []string{tt.self}, allowed); got != tt.want {
			t.Errorf("OriginAllowed(%q, %q) = %v, want %v", tt.origin, tt.self, got, tt.want)
		}
	}
}

func crossSiteApp(trustForwarded bool) *fiber.App {
	cfg := fiber.Config{}
	if trustForwarded {
		// app.Test connections come from 0.0.0.0.
		cfg.EnableTrustedProxyCheck = true
		cfg.TrustedProxies = []string{"0.0.0.0"}
		cfg.ProxyHeader = fiber.HeaderXForwardedFor
	}
	app := fiber.New(cfg)
	app.Use(RejectCrossSite([]string{"http://localhost:3000"}, trustForwarded))
	app.All("/x", func(c *fiber.Ctx) error { return c.SendStatus(200) })
	return app
}

func TestRejectCrossSite(t *testing.T) {
	cases := []struct {
		name, method string
		trusted      bool
		headers      map[string]string
		want         int
	}{
		{"GET from anywhere", "GET", false, map[string]string{"Origin": "https://evil.example"}, 200},
		{"cross-site POST", "POST", false, map[string]string{"Origin": "https://evil.example"}, 403},
		{"same-origin POST", "POST", false, map[string]string{"Origin": "http://example.com"}, 200},
		{"same host, other scheme", "POST", false, map[string]string{"Origin": "https://example.com"}, 403},
		{"TLS-terminating proxy sets X-Forwarded-Proto", "POST", false, map[string]string{"Origin": "https://example.com", "X-Forwarded-Proto": "https"}, 200},
		{"allowed origin POST", "DELETE", false, map[string]string{"Origin": "http://localhost:3000"}, 200},
		{"X-Forwarded-Host ignored without trusted proxies", "POST", false, map[string]string{"Origin": "http://velero.example.com", "X-Forwarded-Host": "velero.example.com"}, 403},
		{"X-Forwarded-Host from a trusted proxy", "POST", true, map[string]string{"Origin": "http://velero.example.com", "X-Forwarded-Host": "velero.example.com"}, 200},
		{"no Origin, cross-site fetch metadata", "POST", false, map[string]string{"Sec-Fetch-Site": "cross-site"}, 403},
		{"no Origin, non-browser client", "POST", false, nil, 200},
	}
	for _, tc := range cases {
		req := httptest.NewRequest(tc.method, "/x", nil)
		req.Host = "example.com"
		for k, v := range tc.headers {
			req.Header.Set(k, v)
		}
		resp, err := crossSiteApp(tc.trusted).Test(req)
		if err != nil {
			t.Fatal(err)
		}
		if resp.StatusCode != tc.want {
			t.Errorf("%s: status %d, want %d", tc.name, resp.StatusCode, tc.want)
		}
	}
}
