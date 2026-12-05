package pestwatch

import (
	"context"
	"fmt"
	"log/slog"
	"net/url"
	"slices"
	"time"

	"github.com/Vishal-Sony/kisan-saathi-bihar/internal/advisor"
	"github.com/Vishal-Sony/kisan-saathi-bihar/internal/store"
	"github.com/Vishal-Sony/kisan-saathi-bihar/internal/weather"
)

// weatherTimeout keeps a slow weather service from delaying the answer.
const weatherTimeout = 3 * time.Second

// Stages a farmer can choose, in crop order.
var stages = []struct{ ID, Label string }{
	{"seedling", "Young plants"}, {"vegetative", "Growing leaves"}, {"flowering", "Flowering or ears"}, {"grainfill", "Grain filling"},
}

// Advisor is the Pest Watch module.
type Advisor struct {
	store   *store.Store
	refiner advisor.Refiner
	weather weather.Provider // nil disables weather
	log     *slog.Logger
}

// New creates the Pest Watch advisor.
func New(st *store.Store, r advisor.Refiner, wx weather.Provider, log *slog.Logger) *Advisor {
	return &Advisor{store: st, refiner: r, weather: wx, log: log}
}

// Meta describes the module for navigation.
func (a *Advisor) Meta() advisor.Meta {
	return advisor.Meta{Name: "pests", Stage: "Growing", Title: "Protect your crop", Blurb: "Tell us what you see. Find the pest and the cheapest fix.", Icon: "pests"}
}

// FormData lists symptoms and stages for the picker.
func (a *Advisor) FormData() any {
	return map[string]any{"Symptoms": a.store.Symptoms(), "Stages": stages}
}

// ParseInput validates the farmer's report.
func (a *Advisor) ParseInput(form url.Values) (Input, error) {
	in := Input{Stage: form.Get("stage"), Spread: Spread(form.Get("spread"))}
	if !slices.ContainsFunc(stages, func(s struct{ ID, Label string }) bool { return s.ID == in.Stage }) {
		return in, &advisor.InputError{Field: "stage", Msg: "Please choose your crop's stage."}
	}
	if in.Spread != Few && in.Spread != Some && in.Spread != Many {
		return in, &advisor.InputError{Field: "spread", Msg: "Please choose how much of the field is affected."}
	}
	known := map[string]bool{}
	for _, s := range a.store.Symptoms() {
		known[s.ID] = true
	}
	for _, s := range form["symptom"] {
		if known[s] && !slices.Contains(in.Symptoms, s) {
			in.Symptoms = append(in.Symptoms, s)
		}
	}
	if len(in.Symptoms) == 0 {
		return in, &advisor.InputError{Field: "symptom", Msg: "Please tick at least one thing you see."}
	}
	return in, nil
}

// Handle diagnoses the problem using the farmer's crop, stage and local weather.
func (a *Advisor) Handle(ctx context.Context, fc advisor.FarmerContext, form url.Values) (advisor.Verdict, error) {
	in, err := a.ParseInput(form)
	if err != nil {
		return advisor.Verdict{}, err
	}
	an := Analyze(in, fc.Crop, a.store.Pests(), a.forecast(ctx, fc.District))
	v := buildVerdict(in, an)
	task := "Help this farmer deal with a crop problem. Prefer the cheapest safe action, say when spending on pesticide is not worth it, and when to call the KVK."
	return a.refiner.Refine(ctx, v, fc, task), nil
}

// forecast returns the district's weather, or nil if it is unavailable; advice still works without it.
func (a *Advisor) forecast(ctx context.Context, district string) *weather.Forecast {
	d, ok := a.store.District(district)
	if a.weather == nil || !ok {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, weatherTimeout)
	defer cancel()
	f, err := a.weather.Forecast(ctx, d.Lat, d.Lon)
	if err != nil {
		if a.log != nil {
			a.log.Warn("weather unavailable", "district", district, "err", err)
		}
		return nil
	}
	return &f
}

func buildVerdict(in Input, an Analysis) advisor.Verdict {
	v := advisor.Verdict{Module: "pests"}
	if wx := an.Weather; wx != nil {
		v.Facts = append(v.Facts,
			advisor.Fact{Label: "Humidity now", Value: fmt.Sprintf("%.0f%%", wx.HumidityPct)},
			advisor.Fact{Label: "Rain next 3 days", Value: fmt.Sprintf("%.0f mm", wx.Rain3DaysMM)})
	}
	if an.Match == nil {
		v.Level, v.Headline = advisor.Warn, "Not sure what this is. Show it to an expert."
		v.Steps = []string{"Take a clear photo of the affected leaves.", "Show it at your nearest Krishi Vigyan Kendra (KVK).", "Do not spray anything until you know the cause."}
		v.Speech = v.Headline + " " + v.Steps[1]
		return v
	}
	p := an.Match
	v.Facts = append([]advisor.Fact{{Label: "Likely cause", Value: p.Name}, {Label: "Matching signs", Value: fmt.Sprintf("%d of %d", an.Matched, len(in.Symptoms))}}, v.Facts...)
	if an.WeatherFavours {
		v.Facts = append(v.Facts, advisor.Fact{Label: "Weather", Value: "Damp weather helps it spread"})
	}
	switch {
	case !p.IsPest:
		v.Level, v.Headline = advisor.Warn, p.Name+". No pesticide needed."
		v.Steps = []string{p.CheapAction, p.Threshold}
	case in.Spread == Many || (in.Spread == Some && an.WeatherFavours):
		v.Level, v.Headline = advisor.Bad, "Likely "+p.Name+". Act now."
		v.Steps = []string{p.CheapAction, p.ChemicalAction}
	default:
		v.Level, v.Headline = advisor.Warn, "Likely "+p.Name+". Watch closely."
		v.Steps = []string{p.CheapAction, p.Threshold}
	}
	if an.RainSoon && v.Level == advisor.Bad {
		v.Steps = append([]string{"Rain is expected in the next 3 days. Spray after it stops, or it will wash off."}, v.Steps...)
	}
	if len(v.Steps) > 3 {
		v.Steps = v.Steps[:3]
	}
	v.Speech = v.Headline + " " + v.Steps[0]
	return v
}
