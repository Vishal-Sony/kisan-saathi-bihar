package web

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/Vishal-Sony/kisan-saathi-bihar/internal/advisor"
	"github.com/Vishal-Sony/kisan-saathi-bihar/internal/advisor/sellsmart"
	"github.com/Vishal-Sony/kisan-saathi-bihar/internal/history"
	"github.com/Vishal-Sony/kisan-saathi-bihar/internal/store"
	"github.com/Vishal-Sony/kisan-saathi-bihar/internal/weather"
)

type fixedWeather struct{ f weather.Forecast }

func (w fixedWeather) Forecast(context.Context, float64, float64) (weather.Forecast, error) {
	return w.f, nil
}

func dashServer(t *testing.T) (http.Handler, *history.FileStore) {
	t.Helper()
	st, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	hist, _ := history.Open("")
	s, err := NewServer(Options{Store: st, Log: slog.New(slog.NewTextHandler(io.Discard, nil)), History: hist,
		Weather:  fixedWeather{weather.Forecast{HumidityPct: 90, Rain3DaysMM: 12}},
		Now:      func() time.Time { return time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC) },
		Advisors: []advisor.Advisor{sellsmart.New(st, advisor.Refiner{})}})
	if err != nil {
		t.Fatal(err)
	}
	return s.Handler(), hist
}

func TestWelcomeWithoutProfile(t *testing.T) {
	h, _ := dashServer(t)
	body := do(h, "GET", "/dashboard", "").Body.String()
	if !strings.Contains(body, "A fair deal at every stage") || strings.Contains(body, "Money protected") {
		t.Fatal("first visit shows the welcome page, not the dashboard")
	}
}

func TestDashboardUsesContextAndHistory(t *testing.T) {
	h, _ := dashServer(t)
	ck := do(h, "POST", "/profile", "district=Gaya&crop=paddy&acres=2&next=/").Result().Cookies()[0]
	// A below-MSP sale is recorded in history with the money protected.
	sale := do(h, "POST", "/sell", "crop=paddy&quintals=20&offer=1950", ck)
	var id *http.Cookie
	for _, c := range sale.Result().Cookies() {
		if c.Name == farmerCookie {
			id = c
		}
	}
	if id == nil {
		t.Fatal("first check must create the anonymous farmer id")
	}
	body := do(h, "GET", "/dashboard", "", ck, id).Body.String()
	for _, want := range []string{"Paddy (rice) farm in Gaya", "₹8,380", "Yes, now", "m-open m-now", "90%", "pill-high", "Urea (45 kg bag)", "PACS buys at MSP now"} {
		if !strings.Contains(body, want) {
			t.Errorf("dashboard missing %q", want)
		}
	}
	hist := do(h, "GET", "/history", "", ck, id).Body.String()
	if !strings.Contains(hist, "₹8,380") || !strings.Contains(hist, "bar-fill") {
		t.Fatal("history must list the check and chart the money protected")
	}
}

func TestHistoryIsPerFarmer(t *testing.T) {
	h, store := dashServer(t)
	_ = store.Add(history.Entry{FarmerID: strings.Repeat("a", 32), At: time.Now(), Module: "sell", Level: "bad", Headline: "someone else", Saved: 500})
	body := do(h, "GET", "/history", "", &http.Cookie{Name: farmerCookie, Value: strings.Repeat("b", 32)}).Body.String()
	if strings.Contains(body, "someone else") {
		t.Fatal("a farmer must never see another farmer's history")
	}
	if !strings.Contains(do(h, "GET", "/history", "", &http.Cookie{Name: farmerCookie, Value: "not-valid"}).Body.String(), "No checks yet") {
		t.Fatal("invalid ids are ignored")
	}
}

func TestFavicon(t *testing.T) {
	h, _ := dashServer(t)
	if rec := do(h, "GET", "/favicon.ico", ""); rec.Code != http.StatusMovedPermanently {
		t.Fatalf("favicon redirect: %d", rec.Code)
	}
	if rec := do(h, "GET", "/static/favicon.svg", ""); rec.Code != 200 {
		t.Fatalf("favicon: %d", rec.Code)
	}
}
