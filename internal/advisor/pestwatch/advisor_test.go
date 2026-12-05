package pestwatch

import (
	"context"
	"errors"
	"net/url"
	"strings"
	"testing"

	"github.com/Vishal-Sony/kisan-saathi-bihar/internal/advisor"
	"github.com/Vishal-Sony/kisan-saathi-bihar/internal/store"
	"github.com/Vishal-Sony/kisan-saathi-bihar/internal/weather"
)

// fakeWeather returns a fixed forecast or an error, without network.
type fakeWeather struct {
	f   weather.Forecast
	err error
}

func (w fakeWeather) Forecast(context.Context, float64, float64) (weather.Forecast, error) {
	return w.f, w.err
}

func newAdvisor(t *testing.T, wx weather.Provider) *Advisor {
	t.Helper()
	st, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	return New(st, advisor.Refiner{}, wx, nil)
}

var maizeFarmer = advisor.FarmerContext{District: "Purnia", Zone: advisor.North, Crop: "maize", Acres: 1}

func fawForm(spread string) url.Values {
	return url.Values{"stage": {"vegetative"}, "spread": {spread}, "symptom": {"holes", "sawdust"}}
}

// Context: the same report gives different advice depending on local weather.
func TestWeatherChangesAdvice(t *testing.T) {
	dry, _ := newAdvisor(t, fakeWeather{f: weather.Forecast{HumidityPct: 40}}).Handle(context.Background(), maizeFarmer, fawForm("some"))
	wet, _ := newAdvisor(t, fakeWeather{f: weather.Forecast{HumidityPct: 85, Rain3DaysMM: 30}}).Handle(context.Background(), maizeFarmer, fawForm("some"))
	if dry.Level != advisor.Warn || wet.Level != advisor.Bad {
		t.Fatalf("dry %s, wet %s", dry.Level, wet.Level)
	}
	if !strings.Contains(wet.Steps[0], "Rain is expected") {
		t.Fatalf("wet weather should delay spraying: %v", wet.Steps)
	}
}

// Context: the farmer's crop decides which pests are possible.
func TestCropChangesDiagnosis(t *testing.T) {
	a := newAdvisor(t, nil)
	f := url.Values{"stage": {"vegetative"}, "spread": {"few"}, "symptom": {"yellowing", "insects"}}
	wheat := maizeFarmer
	wheat.Crop = "wheat"
	paddy := maizeFarmer
	paddy.Crop = "paddy"
	w, _ := a.Handle(context.Background(), wheat, f)
	p, _ := a.Handle(context.Background(), paddy, f)
	if !strings.Contains(w.Headline, "Aphids") || !strings.Contains(p.Headline, "planthopper") {
		t.Fatalf("wheat %q, paddy %q", w.Headline, p.Headline)
	}
}

func TestWeatherFailureStillAnswers(t *testing.T) {
	v, err := newAdvisor(t, fakeWeather{err: errors.New("offline")}).Handle(context.Background(), maizeFarmer, fawForm("many"))
	if err != nil || v.Level != advisor.Bad || !strings.Contains(v.Headline, "Fall armyworm") {
		t.Fatalf("got %+v err %v", v, err)
	}
}

func TestNitrogenIsNotAPest(t *testing.T) {
	wheat := maizeFarmer
	wheat.Crop = "wheat"
	v, _ := newAdvisor(t, nil).Handle(context.Background(), wheat, url.Values{"stage": {"seedling"}, "spread": {"many"}, "symptom": {"yellowing"}})
	if v.Level != advisor.Warn || !strings.Contains(v.Headline, "No pesticide needed") {
		t.Fatalf("got %s %q", v.Level, v.Headline)
	}
}

func TestUnknownProblemSendsToExpert(t *testing.T) {
	wheat := maizeFarmer
	wheat.Crop = "wheat"
	v, _ := newAdvisor(t, nil).Handle(context.Background(), wheat, url.Values{"stage": {"seedling"}, "spread": {"few"}, "symptom": {"deadheart"}})
	if !strings.Contains(v.Headline, "Not sure") {
		t.Fatalf("got %q", v.Headline)
	}
}

func TestParseInputRejectsBadValues(t *testing.T) {
	a := newAdvisor(t, nil)
	for name, f := range map[string]url.Values{
		"no_symptoms":      {"stage": {"vegetative"}, "spread": {"few"}},
		"unknown_symptoms": {"stage": {"vegetative"}, "spread": {"few"}, "symptom": {"<script>"}},
		"bad_stage":        {"stage": {"moon"}, "spread": {"few"}, "symptom": {"holes"}},
		"bad_spread":       {"stage": {"vegetative"}, "spread": {"all"}, "symptom": {"holes"}},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := a.ParseInput(f)
			var ie *advisor.InputError
			if !errors.As(err, &ie) {
				t.Fatalf("want InputError, got %v", err)
			}
		})
	}
}
