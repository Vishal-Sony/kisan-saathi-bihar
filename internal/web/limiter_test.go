package web

import (
	"net/http/httptest"
	"testing"
	"time"
)

func TestClientIPUsesProxyAppendedAddress(t *testing.T) {
	tests := []struct{ xff, remote, want string }{
		{"6.6.6.6, 1.2.3.4", "10.0.0.1:5000", "1.2.3.4"}, // a spoofed first entry is ignored
		{"1.2.3.4", "10.0.0.1:5000", "1.2.3.4"},
		{"", "9.9.9.9:1234", "9.9.9.9"},
		{"", "no-port", "no-port"},
	}
	for _, tt := range tests {
		r := httptest.NewRequest("GET", "/", nil)
		r.RemoteAddr = tt.remote
		if tt.xff != "" {
			r.Header.Set("X-Forwarded-For", tt.xff)
		}
		if got := clientIP(r); got != tt.want {
			t.Errorf("xff=%q remote=%q: got %q, want %q", tt.xff, tt.remote, got, tt.want)
		}
	}
}

func TestRateLimiter(t *testing.T) {
	now := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	l := newRateLimiter(2, time.Minute, func() time.Time { return now })
	if !l.allow("a") || !l.allow("a") || l.allow("a") || !l.allow("b") {
		t.Fatal("two per window per key")
	}
	now = now.Add(time.Minute)
	if !l.allow("a") {
		t.Fatal("new window allows again")
	}
}

func TestMask(t *testing.T) {
	if mask("+919876543210") != "*********3210" || mask("12") != "****" {
		t.Fatalf("got %q %q", mask("+919876543210"), mask("12"))
	}
}

func TestModuleSubmitsAreRateLimited(t *testing.T) {
	h := newTestServer(t)
	ck := profileCookieFor(t, h)
	for i := 0; i < asksPerMinute; i++ {
		if rec := do(h, "POST", "/stub", "price=1", ck); rec.Code != 200 {
			t.Fatalf("request %d: %d", i, rec.Code)
		}
	}
	if rec := do(h, "POST", "/stub", "price=1", ck); rec.Code != 429 {
		t.Fatalf("want 429 after %d submits, got %d", asksPerMinute, rec.Code)
	}
}

func TestHTMLIsNotCachedAndHSTSOnHTTPS(t *testing.T) {
	h := newTestServer(t)
	req := httptest.NewRequest("GET", "/", nil)
	req.Header.Set("X-Forwarded-Proto", "https")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Header().Get("Cache-Control") != "no-store" || rec.Header().Get("Strict-Transport-Security") == "" {
		t.Fatalf("headers %v", rec.Header())
	}
}
