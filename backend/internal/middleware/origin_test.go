package middleware

import (
	"net/http/httptest"
	"testing"

	"github.com/gofiber/fiber/v2"
)

func TestOriginAllowed(t *testing.T) {
	allowed := []string{"http://localhost:3000", "https://velero.example.com/"}
	tests := []struct {
		origin, host string
		want         bool
	}{
		{"", "velero.example.com", true}, // non-browser client
		{"https://velero.example.com", "velero.example.com", true},
		{"https://VELERO.example.com", "velero.example.com", true},
		{"http://localhost:3000", "backend:8080", true},
		{"https://velero.example.com", "backend:8080", true}, // listed, trailing slash ignored
		{"https://evil.example", "velero.example.com", false},
		{"https://velero.example.com.evil.example", "velero.example.com", false},
		{"null", "velero.example.com", false},
	}
	for _, tt := range tests {
		if got := OriginAllowed(tt.origin, []string{tt.host}, allowed); got != tt.want {
			t.Errorf("OriginAllowed(%q, %q) = %v, want %v", tt.origin, tt.host, got, tt.want)
		}
	}
}

func TestRejectCrossSite(t *testing.T) {
	app := fiber.New()
	app.Use(RejectCrossSite([]string{"http://localhost:3000"}))
	app.All("/x", func(c *fiber.Ctx) error { return c.SendStatus(200) })

	cases := []struct {
		name, method string
		headers      map[string]string
		want         int
	}{
		{"GET from anywhere", "GET", map[string]string{"Origin": "https://evil.example"}, 200},
		{"cross-site POST", "POST", map[string]string{"Origin": "https://evil.example"}, 403},
		{"same-origin POST", "POST", map[string]string{"Origin": "http://example.com"}, 200},
		{"proxied same-origin POST", "POST", map[string]string{"Origin": "https://velero.example.com", "X-Forwarded-Host": "velero.example.com"}, 200},
		{"allowed origin POST", "DELETE", map[string]string{"Origin": "http://localhost:3000"}, 200},
		{"no Origin, cross-site fetch metadata", "POST", map[string]string{"Sec-Fetch-Site": "cross-site"}, 403},
		{"no Origin, non-browser client", "POST", nil, 200},
	}
	for _, tc := range cases {
		req := httptest.NewRequest(tc.method, "http://example.com/x", nil)
		for k, v := range tc.headers {
			req.Header.Set(k, v)
		}
		resp, err := app.Test(req)
		if err != nil {
			t.Fatal(err)
		}
		if resp.StatusCode != tc.want {
			t.Errorf("%s: status %d, want %d", tc.name, resp.StatusCode, tc.want)
		}
	}
}
