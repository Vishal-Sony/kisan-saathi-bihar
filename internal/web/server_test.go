package web

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/Vishal-Sony/kisan-saathi-bihar/internal/advisor"
	"github.com/Vishal-Sony/kisan-saathi-bihar/internal/store"
)

const stubForm = `{{define "content"}}<h1>{{.Body.Meta.Title}}</h1>{{with .Body.Error}}<p role="alert">{{.}}</p>{{end}}{{end}}`

var testForms = fstest.MapFS{"stub.html": {Data: []byte(stubForm)}}

// stubAdvisor returns a fixed verdict, or an input error when price is "bad".
type stubAdvisor struct{}

func (stubAdvisor) Meta() advisor.Meta {
	return advisor.Meta{Name: "stub", Stage: "Selling", Title: "Stub", Blurb: "b", Icon: "sell"}
}
func (stubAdvisor) Handle(_ context.Context, fc advisor.FarmerContext, f url.Values) (advisor.Verdict, error) {
	if f.Get("price") == "bad" {
		return advisor.Verdict{}, &advisor.InputError{Field: "price", Msg: "Please enter a price."}
	}
	return advisor.Verdict{Module: "stub", Level: advisor.Bad, Headline: "Sell later in " + fc.District,
		Steps: []string{"step one"}, Speech: "speak", Source: "rules",
		Chart: advisor.NewChart("c", advisor.Bar{Label: "a", Display: "₹1", Value: 1, Highlight: true})}, nil
}

func newTestServer(t *testing.T) http.Handler {
	t.Helper()
	st, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	s, err := NewServer(Options{Store: st, Advisors: []advisor.Advisor{stubAdvisor{}},
		Log: slog.New(slog.NewTextHandler(io.Discard, nil)), AgentPhone: "+910000000000",
		Now:   func() time.Time { return time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC) },
		Forms: testForms})
	if err != nil {
		t.Fatal(err)
	}
	return s.Handler()
}

func do(h http.Handler, method, path, form string, cookies ...*http.Cookie) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(form))
	if form != "" {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	for _, c := range cookies {
		req.AddCookie(c)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func profileCookieFor(t *testing.T, h http.Handler) *http.Cookie {
	t.Helper()
	rec := do(h, "POST", "/profile", "district=Gaya&crop=paddy&acres=2&next=/stub")
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/stub" {
		t.Fatalf("profile save: code %d location %q", rec.Code, rec.Header().Get("Location"))
	}
	return rec.Result().Cookies()[0]
}

func TestHomeAndHealth(t *testing.T) {
	h := newTestServer(t)
	rec := do(h, "GET", "/dashboard", "")
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "A fair deal at every stage") || !strings.Contains(rec.Body.String(), `href="/stub"`) {
		t.Fatalf("home: %d", rec.Code)
	}
	if do(h, "GET", "/healthz", "").Body.String() != "ok" {
		t.Fatal("healthz")
	}
}

func TestSecurityHeaders(t *testing.T) {
	rec := do(newTestServer(t), "GET", "/", "")
	for _, k := range []string{"Content-Security-Policy", "X-Content-Type-Options", "Referrer-Policy"} {
		if rec.Header().Get(k) == "" {
			t.Errorf("missing %s", k)
		}
	}
}

func TestModuleNeedsProfile(t *testing.T) {
	rec := do(newTestServer(t), "GET", "/stub", "")
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/profile?next=/stub" {
		t.Fatalf("want redirect to profile, got %d %q", rec.Code, rec.Header().Get("Location"))
	}
}

func TestProfileValidation(t *testing.T) {
	h := newTestServer(t)
	tests := []struct{ name, form string }{
		{"unknown_district", "district=Atlantis&crop=paddy&acres=2"},
		{"unknown_crop", "district=Gaya&crop=coffee&acres=2"},
		{"negative_acres", "district=Gaya&crop=paddy&acres=-1"},
		{"huge_acres", "district=Gaya&crop=paddy&acres=5000"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if rec := do(h, "POST", "/profile", tt.form); rec.Code != http.StatusBadRequest {
				t.Fatalf("want 400, got %d", rec.Code)
			}
		})
	}
}

func TestOpenRedirectBlocked(t *testing.T) {
	rec := do(newTestServer(t), "POST", "/profile", "district=Gaya&crop=paddy&acres=2&next=//evil.com")
	if rec.Header().Get("Location") != "/" {
		t.Fatalf("open redirect: %q", rec.Header().Get("Location"))
	}
}

func TestModuleSubmitRendersVerdict(t *testing.T) {
	h := newTestServer(t)
	ck := profileCookieFor(t, h)
	rec := do(h, "POST", "/stub", "price=10", ck)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "Sell later in Gaya") || !strings.Contains(rec.Body.String(), `class="bars"`) {
		t.Fatalf("verdict page: %d", rec.Code)
	}
}

func TestModuleInputErrorIs400(t *testing.T) {
	h := newTestServer(t)
	ck := profileCookieFor(t, h)
	if rec := do(h, "POST", "/stub", "price=bad", ck); rec.Code != http.StatusBadRequest {
		t.Fatalf("want 400, got %d", rec.Code)
	}
}

func TestBodyLimit(t *testing.T) {
	h := newTestServer(t)
	ck := profileCookieFor(t, h)
	big := "price=" + strings.Repeat("9", maxFormBytes+1)
	if rec := do(h, "POST", "/stub", big, ck); rec.Code != http.StatusBadRequest {
		t.Fatalf("want 400 for oversized body, got %d", rec.Code)
	}
}

func TestOfflineAssets(t *testing.T) {
	h := newTestServer(t)
	rec := do(h, "GET", "/offline-rules.json", "")
	var rules offlineRules
	if err := json.Unmarshal(rec.Body.Bytes(), &rules); err != nil || rec.Code != 200 {
		t.Fatalf("offline rules: %d %v", rec.Code, err)
	}
	st, _ := store.Load()
	msp, _ := st.MSP("paddy")
	if rules.MSP["paddy"] != msp.PerQuintal || rules.Local["paddy|north"] == 0 || rules.PACS["paddy"] != [2]int{11, 2} {
		t.Fatalf("offline rules must mirror the store: %+v", rules)
	}
	if rec := do(h, "GET", "/sw.js", ""); rec.Code != 200 || !strings.Contains(rec.Header().Get("Content-Type"), "javascript") {
		t.Fatalf("service worker: %d %s", rec.Code, rec.Header().Get("Content-Type"))
	}
}

// Asset links carry a content hash so browsers never mix old CSS with new HTML after a deploy.
func TestAssetsAreVersioned(t *testing.T) {
	body := do(newTestServer(t), "GET", "/", "").Body.String()
	for _, a := range []string{"tokens.css", "app.css", "app.js", "favicon.svg"} {
		if !strings.Contains(body, "/static/"+a+"?v="+assetVersion) {
			t.Errorf("%s is not versioned", a)
		}
	}
	if len(assetVersion) != 12 {
		t.Fatalf("version %q", assetVersion)
	}
}
