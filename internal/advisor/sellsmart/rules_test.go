package sellsmart

import (
	"testing"
	"time"
)

var paddyNorth = Reference{MSP: 2369, LocalPrice: 1950, StandardMoisture: 17, KgPerPointPerQtl: 1, LossPctPerMonth: 1.5, PACSOpen: 11, PACSClose: 2}

func TestAnalyzeDecisions(t *testing.T) {
	tests := []struct {
		name  string
		in    Input
		ref   Reference
		month time.Month
		want  Decision
	}{
		{"fair_offer_sell_now", Input{Quintals: 20, Offer: 2350}, paddyNorth, time.December, SellNow},
		{"below_msp_pacs_open_in_december", Input{Quintals: 20, Offer: 1950}, paddyNorth, time.December, SellPACS},
		{"pacs_window_wraps_into_february", Input{Quintals: 20, Offer: 1950}, paddyNorth, time.February, SellPACS},
		{"pacs_opens_next_month_store", Input{Quintals: 20, Offer: 2000}, paddyNorth, time.October, StoreWait},
		{"pacs_far_away_offer_below_local_negotiate", Input{Quintals: 20, Offer: 1800}, paddyNorth, time.May, Negotiate},
		{"pacs_far_away_offer_near_local_try_others", Input{Quintals: 20, Offer: 2000}, paddyNorth, time.May, TryOthers},
		{"no_pacs_for_crop", Input{Quintals: 20, Offer: 1800}, Reference{MSP: 2400, LocalPrice: 2000}, time.December, Negotiate},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Analyze(tt.in, tt.ref, tt.month); got.Decision != tt.want {
				t.Fatalf("got %s, want %s (%+v)", got.Decision, tt.want, got)
			}
		})
	}
}

func TestAnalyzeNumbers(t *testing.T) {
	a := Analyze(Input{Quintals: 20, Offer: 1950}, paddyNorth, time.December)
	if a.GapPerQtl != 419 || a.GapTotal != 8380 {
		t.Fatalf("gap: %v per qtl, %v total", a.GapPerQtl, a.GapTotal)
	}
}

func TestStoringCostsMoreThanGapMeansDontWait(t *testing.T) {
	// Maize-like storage loss that outweighs a small gap: waiting is not worth it.
	ref := Reference{MSP: 2400, LocalPrice: 2000, LossPctPerMonth: 10, PACSOpen: 1, PACSClose: 2}
	a := Analyze(Input{Quintals: 10, Offer: 2300}, ref, time.November)
	if a.Decision == StoreWait {
		t.Fatalf("should not advise storing when loss %v > gap %v", a.WaitLossTotal, a.GapTotal)
	}
}

func TestMoistureCut(t *testing.T) {
	tests := []struct {
		name                   string
		in                     Input
		wantAllowed, wantExtra float64
	}{
		{"no_cut", Input{Quintals: 20, Moisture: 20}, 0, 0},
		{"fair_cut", Input{Quintals: 20, Moisture: 19, DeductedKg: 40}, 40, 0},
		{"excess_cut", Input{Quintals: 20, Moisture: 19, DeductedKg: 100, Offer: 2000}, 40, 60},
		{"cut_at_standard_moisture_is_all_excess", Input{Quintals: 10, Moisture: 17, DeductedKg: 30}, 0, 30},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a := Analyze(tt.in, paddyNorth, time.December)
			if a.AllowedCutKg != tt.wantAllowed || a.ExcessCutKg != tt.wantExtra {
				t.Fatalf("allowed %v extra %v", a.AllowedCutKg, a.ExcessCutKg)
			}
		})
	}
	if a := Analyze(Input{Quintals: 20, Moisture: 19, DeductedKg: 100, Offer: 2000}, paddyNorth, time.December); a.ExcessCutRupees != 1200 {
		t.Fatalf("excess rupees %v", a.ExcessCutRupees)
	}
}
