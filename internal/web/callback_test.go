package web

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"testing"
	"time"

	"github.com/Vishal-Sony/kisan-saathi-bihar/internal/advisor"
	"github.com/Vishal-Sony/kisan-saathi-bihar/internal/store"
)

type fakeCaller struct {
	calls []string
	err   error
}

func (f *fakeCaller) CallBack(_ context.Context, to string) error {
	f.calls = append(f.calls, to)
	return f.err
}

func TestNormalizeMobile(t *testing.T) {
	tests := map[string]string{
		"9876543210": "+919876543210", "+91 98765 43210": "+919876543210", "09876543210": "+919876543210",
		"919876543210": "+919876543210", "5876543210": "", "12345": "", "+1 415 555 0100": "", "98765abcde": "",
	}
	for in, want := range tests {
		if got := normalizeMobile(in); got != want {
			t.Errorf("normalizeMobile(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestLimiter(t *testing.T) {
	now := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	l := newLimiter(time.Minute, func() time.Time { return now })
	if !l.allow("a", "ip") || l.allow("a", "other") || l.allow("b", "ip") || !l.allow("b", "ip2") {
		t.Fatal("same number or same visitor within the window must be blocked")
	}
	now = now.Add(time.Minute)
	if !l.allow("a", "ip") {
		t.Fatal("allowed again after the window")
	}
}

func callbackServer(t *testing.T, c CallBacker) http.Handler {
	t.Helper()
	st, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	opts := Options{Store: st, Advisors: []advisor.Advisor{stubAdvisor{}}, Log: slog.New(slog.NewTextHandler(io.Discard, nil)), Forms: testForms}
	if c != nil {
		opts.CallBacker = c
	}
	s, err := NewServer(opts)
	if err != nil {
		t.Fatal(err)
	}
	return s.Handler()
}

func TestCallbackFlow(t *testing.T) {
	fc := &fakeCaller{}
	h := callbackServer(t, fc)
	ck := profileCookieFor(t, h)
	if rec := do(h, "POST", "/callback", "phone=12345", ck); rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid number: %d", rec.Code)
	}
	if rec := do(h, "POST", "/callback", "phone=98765+43210", ck); rec.Code != http.StatusOK || len(fc.calls) != 1 || fc.calls[0] != "+919876543210" {
		t.Fatalf("valid call: %d %v", rec.Code, fc.calls)
	}
	if rec := do(h, "POST", "/callback", "phone=9876543210", ck); rec.Code != http.StatusTooManyRequests || len(fc.calls) != 1 {
		t.Fatalf("repeat within window must be limited: %d", rec.Code)
	}
}

func TestCallbackNeedsProfileAndCaller(t *testing.T) {
	if rec := do(callbackServer(t, &fakeCaller{}), "POST", "/callback", "phone=9876543210"); rec.Code != http.StatusSeeOther {
		t.Fatalf("no profile cookie (e.g. cross-site POST) must not call: %d", rec.Code)
	}
	h := callbackServer(t, nil)
	if rec := do(h, "POST", "/callback", "phone=9876543210", profileCookieFor(t, h)); rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("disabled feature: %d", rec.Code)
	}
}

func TestCallbackProviderError(t *testing.T) {
	h := callbackServer(t, &fakeCaller{err: errors.New("twilio down")})
	if rec := do(h, "POST", "/callback", "phone=9876543210", profileCookieFor(t, h)); rec.Code != http.StatusBadGateway {
		t.Fatalf("provider error: %d", rec.Code)
	}
}
