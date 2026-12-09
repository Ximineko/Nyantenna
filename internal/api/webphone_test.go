package api

import (
	"net/http/httptest"
	"testing"
)

func TestPhoneOriginIsSameOriginAndSecure(t *testing.T) {
	for _, tc := range []struct {
		name, host, origin string
		want               bool
	}{
		{"localhost http", "localhost:7575", "http://localhost:7575", true},
		{"loopback http", "127.0.0.1:7575", "http://127.0.0.1:7575", true},
		{"same hostname different port", "localhost:7575", "http://localhost:8080", false},
		{"remote origin", "192.0.2.10:7575", "http://evil.example", false},
		{"remote plaintext", "192.0.2.10:7575", "http://192.0.2.10:7575", false},
		{"empty origin", "127.0.0.1:7575", "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest("GET", "/api/webphone/session", nil)
			r.Host = tc.host
			r.Header.Set("Origin", tc.origin)
			if got := phoneOrigin(r); got != tc.want {
				t.Fatalf("phoneOrigin()=%t, want %t", got, tc.want)
			}
		})
	}
}
