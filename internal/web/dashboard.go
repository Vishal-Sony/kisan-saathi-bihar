package web

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"math"
	"net/http"
	"regexp"
	"time"

	"github.com/Vishal-Sony/kisan-saathi-bihar/internal/advisor"
	"github.com/Vishal-Sony/kisan-saathi-bihar/internal/advisor/pestwatch"
	"github.com/Vishal-Sony/kisan-saathi-bihar/internal/history"
	"github.com/Vishal-Sony/kisan-saathi-bihar/internal/weather"
)

const (
	farmerCookie   = "ks_id"
	weatherTimeout = 3 * time.Second
)

var farmerIDPattern = regexp.MustCompile(`^[0-9a-f]{32}$`)

// farmerID returns the anonymous id that keys this farmer's history, creating it if needed.
func (s *Server) farmerID(w http.ResponseWriter, r *http.Request) string {
	if ck, err := r.Cookie(farmerCookie); err == nil && farmerIDPattern.MatchString(ck.Value) {
		return ck.Value
	}
	b := make([]byte, 16)
	_, _ = rand.Read(b) // crypto/rand.Read never returns an error on supported platforms
	id := hex.EncodeToString(b)
	http.SetCookie(w, &http.Cookie{Name: farmerCookie, Value: id, Path: "/", MaxAge: int((365 * 24 * time.Hour).Seconds()),
		HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: isHTTPS(r)})
	return id
}

// existingFarmerID reads the id without creating one, for read-only pages.
func existingFarmerID(r *http.Request) string {
	if ck, err := r.Cookie(farmerCookie); err == nil && farmerIDPattern.MatchString(ck.Value) {
		return ck.Value
	}
	return ""
}

func (s *Server) record(w http.ResponseWriter, r *http.Request, v advisor.Verdict) {
	if s.history == nil {
		return
	}
	e := history.Entry{FarmerID: s.farmerID(w, r), At: s.now(), Module: v.Module, Level: string(v.Level), Headline: v.Headline, Saved: v.Saved}
	if err := s.history.Add(e); err != nil {
		s.log.Error("save history", "err", err)
	}
}

// month is one cell of the PACS buying calendar.
type month struct {
	Label   string
	Open    bool
	Current bool
}

// dashboard is everything the farmer's home screen shows.
type dashboard struct {
	Prices  *advisor.Chart
	MSP     float64
	Gap     float64
	Months  []month
	PACS    bool // the crop has a PACS buying window
	Weather *weather.Forecast
	Risks   []pestwatch.Risk
	Inputs  []inputNeed
	Recent  []history.Entry
	Saved   float64
	Checks  int
	Tiles   []tile
}

type inputNeed struct {
	Name string
	MRP  float64
	Bags float64
}

func (s *Server) buildDashboard(ctx context.Context, p *Profile, farmer string) dashboard {
	d := dashboard{Tiles: s.tiles()}
	if msp, ok := s.store.MSP(p.Crop); ok {
		d.MSP = msp.PerQuintal
		local := 0.0
		if b, ok := s.store.PriceBand(p.Crop, p.Zone); ok {
			local = b.PerQuintal
		}
		d.Gap = msp.PerQuintal - local
		d.Prices = advisor.NewChart("Price per quintal",
			advisor.Bar{Label: "Village trader (typical)", Display: advisor.Rupees(local), Value: local, Highlight: true},
			advisor.Bar{Label: "Government MSP", Display: advisor.Rupees(msp.PerQuintal), Value: msp.PerQuintal})
	}
	win, hasPACS := s.store.PACSWindow(p.Crop)
	d.PACS = hasPACS
	now := s.now().Month()
	for m := time.January; m <= time.December; m++ {
		d.Months = append(d.Months, month{Label: m.String()[:3], Current: m == now,
			Open: hasPACS && inWindow(int(m), win.OpenMonth, win.CloseMonth)})
	}
	d.Weather = s.forecast(ctx, p.District)
	d.Risks = pestwatch.RiskToday(p.Crop, s.store.Pests(), d.Weather)
	if len(d.Risks) > 3 {
		d.Risks = d.Risks[:3]
	}
	for _, prod := range s.store.Products() {
		if dose, ok := s.store.Dose(p.Crop, prod.ID); ok && prod.MRP > 0 {
			d.Inputs = append(d.Inputs, inputNeed{Name: prod.Name, MRP: prod.MRP, Bags: math.Ceil(dose.BagsPerAcre * p.Acres)})
		}
	}
	if s.history != nil && farmer != "" {
		all := s.history.List(farmer)
		d.Checks, d.Saved = len(all), history.TotalSaved(all)
		if len(all) > 3 {
			all = all[:3]
		}
		d.Recent = all
	}
	return d
}

func inWindow(m, open, close int) bool {
	if open <= close {
		return m >= open && m <= close
	}
	return m >= open || m <= close
}

func (s *Server) forecast(ctx context.Context, district string) *weather.Forecast {
	d, ok := s.store.District(district)
	if s.weather == nil || !ok {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, weatherTimeout)
	defer cancel()
	f, err := s.weather.Forecast(ctx, d.Lat, d.Lon)
	if err != nil {
		s.log.Warn("dashboard weather unavailable", "err", err)
		return nil
	}
	return &f
}

func (s *Server) handleHome(w http.ResponseWriter, r *http.Request) {
	p := s.profileFrom(r)
	if p == nil {
		s.render(w, r, http.StatusOK, "home", "Welcome", s.tiles())
		return
	}
	s.render(w, r, http.StatusOK, "dashboard", "Dashboard", s.buildDashboard(r.Context(), p, existingFarmerID(r)))
}

// historyPage is the farmer's past checks with a savings chart.
type historyPage struct {
	Entries []history.Entry
	Saved   float64
	Chart   *advisor.Chart
}

func (s *Server) handleHistory(w http.ResponseWriter, r *http.Request) {
	var hp historyPage
	if s.history != nil {
		if id := existingFarmerID(r); id != "" {
			hp.Entries = s.history.List(id)
		}
	}
	hp.Saved = history.TotalSaved(hp.Entries)
	var bars []advisor.Bar
	for i, e := range hp.Entries {
		if i == 8 {
			break
		}
		if e.Saved > 0 {
			bars = append(bars, advisor.Bar{Label: moduleLabel(e.Module) + " · " + e.At.Format("2 Jan 15:04"), Display: advisor.Rupees(e.Saved), Value: e.Saved, Highlight: true})
		}
	}
	if len(bars) > 0 {
		hp.Chart = advisor.NewChart("Money protected per check", bars...)
	}
	s.render(w, r, http.StatusOK, "history", "History", hp)
}

func moduleLabel(m string) string {
	switch m {
	case "sell":
		return "Sell"
	case "inputs":
		return "Inputs"
	case "pests":
		return "Pests"
	}
	return m
}
