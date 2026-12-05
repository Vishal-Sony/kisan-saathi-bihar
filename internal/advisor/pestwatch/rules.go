// Package pestwatch identifies the likely pest, disease or deficiency from
// what the farmer sees, and decides whether it is worth acting on and how,
// taking the crop stage and local weather into account.
package pestwatch

import (
	"slices"

	"github.com/Vishal-Sony/kisan-saathi-bihar/internal/store"
	"github.com/Vishal-Sony/kisan-saathi-bihar/internal/weather"
)

// Spread is how much of the field is affected.
type Spread string

// Spread levels the farmer can pick.
const (
	Few  Spread = "few"  // a few plants
	Some Spread = "some" // patches
	Many Spread = "many" // much of the field
)

// rainSoonMM is the 3-day rain above which spraying is likely to wash off.
const rainSoonMM = 10

// Input is what the farmer reports.
type Input struct {
	Stage    string
	Symptoms []string
	Spread   Spread
}

// Analysis is the diagnosis and the conditions around it.
type Analysis struct {
	Match          *store.Pest // nil when nothing matches
	Matched        int         // number of the farmer's symptoms the match explains
	WeatherFavours bool        // humidity is high enough for this pest to spread fast
	RainSoon       bool        // spraying now would likely wash off
	Weather        *weather.Forecast
}

// Analyze scores each candidate for the crop: symptoms matter most, then
// crop stage, then weather. It is pure so it can be tested without network.
func Analyze(in Input, crop string, pests []store.Pest, wx *weather.Forecast) Analysis {
	a := Analysis{Weather: wx}
	best := 0
	for i := range pests {
		p := &pests[i]
		if !slices.Contains(p.Crops, crop) {
			continue
		}
		matched := 0
		for _, s := range in.Symptoms {
			if slices.Contains(p.Symptoms, s) {
				matched++
			}
		}
		if matched == 0 {
			continue
		}
		score := matched * 2
		if slices.Contains(p.Stages, in.Stage) {
			score++
		}
		if humid(p, wx) {
			score++
		}
		if score > best {
			best, a.Match, a.Matched = score, p, matched
		}
	}
	if a.Match != nil {
		a.WeatherFavours = humid(a.Match, wx)
	}
	a.RainSoon = wx != nil && wx.Rain3DaysMM >= rainSoonMM
	return a
}

func humid(p *store.Pest, wx *weather.Forecast) bool {
	return wx != nil && p.MinHumidity > 0 && wx.HumidityPct >= p.MinHumidity
}

// Risk is how likely a pest is to strike today, for the dashboard.
type Risk struct {
	Name   string
	High   bool
	Reason string
}

// RiskToday lists the pests and diseases of a crop, with weather-driven ones
// flagged high when today's humidity favours them. Deficiencies are excluded.
func RiskToday(crop string, pests []store.Pest, wx *weather.Forecast) []Risk {
	var out []Risk
	for i := range pests {
		p := &pests[i]
		if !p.IsPest || !slices.Contains(p.Crops, crop) {
			continue
		}
		r := Risk{Name: p.Name, Reason: "Check your field once a week."}
		if humid(p, wx) {
			r.High, r.Reason = true, "Humid weather helps it spread. Check your field today."
		}
		out = append(out, r)
	}
	slices.SortStableFunc(out, func(a, b Risk) int {
		switch {
		case a.High && !b.High:
			return -1
		case b.High && !a.High:
			return 1
		}
		return 0
	})
	return out
}
