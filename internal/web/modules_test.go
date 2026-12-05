package web

import (
	"io"
	"log/slog"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/Vishal-Sony/kisan-saathi-bihar/internal/advisor"
	"github.com/Vishal-Sony/kisan-saathi-bihar/internal/advisor/inputcheck"
	"github.com/Vishal-Sony/kisan-saathi-bihar/internal/advisor/pestwatch"
	"github.com/Vishal-Sony/kisan-saathi-bihar/internal/advisor/sellsmart"
	"github.com/Vishal-Sony/kisan-saathi-bihar/internal/store"
)

// realServer wires the real modules and the real embedded templates, with no AI and no weather,
// so every page a farmer can reach is rendered by at least one test.
func realServer(t *testing.T) http.Handler {
	t.Helper()
	st, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	r := advisor.Refiner{}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	s, err := NewServer(Options{Store: st, Log: log, AgentPhone: "+910000000000",
		Now:      func() time.Time { return time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC) },
		Advisors: []advisor.Advisor{inputcheck.New(st, r), pestwatch.New(st, r, nil, log), sellsmart.New(st, r)}})
	if err != nil {
		t.Fatal(err)
	}
	return s.Handler()
}

func TestRealModulePages(t *testing.T) {
	h := realServer(t)
	rec := do(h, "POST", "/profile", "district=Purnia&crop=maize&acres=1&next=/")
	ck := rec.Result().Cookies()[0]

	for _, path := range []string{"/", "/profile", "/inputs", "/pests", "/sell", "/callback"} {
		t.Run("get"+path, func(t *testing.T) {
			if rec := do(h, "GET", path, "", ck); rec.Code != http.StatusOK {
				t.Fatalf("%s: %d", path, rec.Code)
			}
		})
	}

	tests := []struct {
		name, path, form, want string
		code                   int
	}{
		{"sell_below_msp", "/sell", "crop=maize&quintals=10&offer=1800", "Too low", 200},
		{"sell_moisture_cut", "/sell", "crop=paddy&quintals=20&offer=2369&moisture=19&deducted=100", "Extra weight cut", 200},
		{"sell_bad_input_keeps_values", "/sell", "crop=maize&quintals=-1&offer=1800", `value="1800"`, 400},
		{"inputs_black_market", "/inputs", "product=urea&price=480&quantity=2&bill=on&sealed=on&tag=on&date=on&licensed=on", "Overcharged", 200},
		{"inputs_bad_input", "/inputs", "product=gold&price=1&quantity=1", "Please choose what you are buying", 400},
		{"pests_armyworm", "/pests", "symptom=holes&symptom=sawdust&stage=vegetative&spread=many", "Fall armyworm", 200},
		{"pests_keeps_ticks_on_error", "/pests", "symptom=holes&stage=vegetative", `value="holes" checked`, 400},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := do(h, "POST", tt.path, tt.form, ck)
			if rec.Code != tt.code || !strings.Contains(rec.Body.String(), tt.want) {
				t.Fatalf("%d, want %d and %q in body", rec.Code, tt.code, tt.want)
			}
		})
	}
}

func TestStaticAssetsServed(t *testing.T) {
	h := realServer(t)
	for _, p := range []string{"/static/tokens.css", "/static/app.css", "/static/app.js", "/static/fonts/patrick-hand.woff2"} {
		rec := do(h, "GET", p, "")
		if rec.Code != 200 || rec.Header().Get("Cache-Control") == "" {
			t.Errorf("%s: %d cache=%q", p, rec.Code, rec.Header().Get("Cache-Control"))
		}
	}
}
