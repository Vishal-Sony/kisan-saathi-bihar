package web

import (
	"encoding/json"
	"net/http"
)

// offlineRules is the subset of reference data the browser needs to give a
// SellSmart estimate when the network is down. It is generated from the same
// store as the server rules, so there is a single source of truth for prices.
type offlineRules struct {
	MSP   map[string]float64 `json:"msp"`
	Local map[string]float64 `json:"local"` // key crop|zone
	PACS  map[string][2]int  `json:"pacs"`  // crop -> [open, close] months
}

func (s *Server) handleOfflineRules(w http.ResponseWriter, _ *http.Request) {
	out := offlineRules{MSP: map[string]float64{}, Local: map[string]float64{}, PACS: map[string][2]int{}}
	for _, c := range s.store.Crops() {
		if m, ok := s.store.MSP(c.ID); ok {
			out.MSP[c.ID] = m.PerQuintal
		}
		for _, z := range []string{"north", "south"} {
			if b, ok := s.store.PriceBand(c.ID, z); ok {
				out.Local[c.ID+"|"+z] = b.PerQuintal
			}
		}
		if p, ok := s.store.PACSWindow(c.ID); ok {
			out.PACS[c.ID] = [2]int{p.OpenMonth, p.CloseMonth}
		}
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "public, max-age=3600")
	_ = json.NewEncoder(w).Encode(out)
}

// handleServiceWorker serves the worker from the site root so it can control every page.
func (s *Server) handleServiceWorker(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	http.ServeFileFS(w, r, staticFS, "static/sw.js")
}
