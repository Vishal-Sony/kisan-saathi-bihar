package web

import (
	"context"
	"net"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"
)

// CallBacker places a free call to the farmer.
type CallBacker interface {
	CallBack(ctx context.Context, to string) error
}

// Indian mobile numbers: optional +91/91/0 prefix, then 10 digits starting 6-9.
var indianMobile = regexp.MustCompile(`^(?:\+?91|0)?([6-9]\d{9})$`)

// normalizeMobile returns +91XXXXXXXXXX or "" when the input is not an Indian mobile number.
func normalizeMobile(raw string) string {
	digits := strings.NewReplacer(" ", "", "-", "", "(", "", ")", "").Replace(strings.TrimSpace(raw))
	m := indianMobile.FindStringSubmatch(digits)
	if m == nil {
		return ""
	}
	return "+91" + m[1]
}

// mask hides most of a phone number in logs.
func mask(n string) string {
	if len(n) < 4 {
		return "****"
	}
	return strings.Repeat("*", len(n)-4) + n[len(n)-4:]
}

// limiter allows one event per key per window. It protects the paid call
// API from abuse; memory is bounded by pruning expired keys.
type limiter struct {
	mu     sync.Mutex
	window time.Duration
	last   map[string]time.Time
	now    func() time.Time
}

func newLimiter(window time.Duration, now func() time.Time) *limiter {
	return &limiter{window: window, last: map[string]time.Time{}, now: now}
}

func (l *limiter) allow(keys ...string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	t := l.now()
	for k, at := range l.last {
		if t.Sub(at) >= l.window {
			delete(l.last, k)
		}
	}
	for _, k := range keys {
		if _, busy := l.last[k]; busy {
			return false
		}
	}
	for _, k := range keys {
		l.last[k] = t
	}
	return true
}

func clientIP(r *http.Request) string {
	if f := r.Header.Get("X-Forwarded-For"); f != "" {
		return strings.TrimSpace(strings.Split(f, ",")[0])
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

func (s *Server) handleCallbackForm(w http.ResponseWriter, r *http.Request) {
	s.render(w, r, http.StatusOK, "callback", "Get a free call", map[string]any{"Enabled": s.caller != nil})
}

// handleCallbackSubmit requires the profile cookie (SameSite=Lax), so other sites cannot trigger calls.
func (s *Server) handleCallbackSubmit(w http.ResponseWriter, r *http.Request) {
	body := map[string]any{"Enabled": s.caller != nil}
	fail := func(status int, msg string) {
		body["Error"] = msg
		s.render(w, r, status, "callback", "Get a free call", body)
	}
	if s.caller == nil {
		fail(http.StatusServiceUnavailable, "Call-back is not available right now. Please use Talk to a person.")
		return
	}
	if s.profileFrom(r) == nil {
		http.Redirect(w, r, "/profile?next=/callback", http.StatusSeeOther)
		return
	}
	if err := r.ParseForm(); err != nil {
		fail(http.StatusBadRequest, "Please try again.")
		return
	}
	to := normalizeMobile(r.PostForm.Get("phone"))
	if to == "" {
		fail(http.StatusBadRequest, "Please enter a 10-digit Indian mobile number.")
		return
	}
	if !s.callLimit.allow("n:"+to, "ip:"+clientIP(r)) {
		fail(http.StatusTooManyRequests, "We just called recently. Please wait 2 minutes and try again.")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	if err := s.caller.CallBack(ctx, to); err != nil {
		s.log.Error("call-back failed", "to", mask(to), "err", err)
		fail(http.StatusBadGateway, "We could not place the call. Please use Talk to a person.")
		return
	}
	s.log.Info("call-back placed", "to", mask(to))
	body["Done"] = true
	s.render(w, r, http.StatusOK, "callback", "Calling you now", body)
}
