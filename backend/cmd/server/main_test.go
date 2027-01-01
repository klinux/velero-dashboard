package main

import "testing"

func TestWSOriginAllowed(t *testing.T) {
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
		if got := wsOriginAllowed(tt.origin, tt.host, allowed); got != tt.want {
			t.Errorf("wsOriginAllowed(%q, %q) = %v, want %v", tt.origin, tt.host, got, tt.want)
		}
	}
}
