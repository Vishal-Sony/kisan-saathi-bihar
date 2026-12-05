package main

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Vishal-Sony/kisan-saathi-bihar/internal/advisor"
	"github.com/Vishal-Sony/kisan-saathi-bihar/internal/config"
	"github.com/Vishal-Sony/kisan-saathi-bihar/internal/store"
)

// The full app wires up and serves without any keys: rule-based advice, phone calls rejected.
func TestWiringWithoutKeys(t *testing.T) {
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	cfg := config.Config{Port: "0", AgentPhone: "+910000000000"}
	refiner, err := newRefiner(context.Background(), cfg, log)
	if err != nil || refiner.Client != nil {
		t.Fatalf("no key must mean no AI client: %v", err)
	}
	st, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	h, err := newHandler(cfg, st, []advisor.Advisor{}, refiner, log, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string]int{"/healthz": 200, "/": 200, "/callback": 200} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest("GET", path, nil))
		if rec.Code != want {
			t.Errorf("GET %s: %d", path, rec.Code)
		}
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("POST", "/voice/incoming", nil))
	if rec.Code != http.StatusForbidden {
		t.Errorf("unconfigured phone channel must reject calls, got %d", rec.Code)
	}
}

func TestServeStopsOnCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := serve(ctx, "0", http.NotFoundHandler(), slog.New(slog.NewTextHandler(io.Discard, nil))); err != nil {
		t.Fatalf("graceful shutdown: %v", err)
	}
}
