package pestwatch

import (
	"testing"

	"github.com/Vishal-Sony/kisan-saathi-bihar/internal/store"
	"github.com/Vishal-Sony/kisan-saathi-bihar/internal/weather"
)

func pests(t *testing.T) []store.Pest {
	t.Helper()
	st, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	return st.Pests()
}

func TestAnalyzeIdentifies(t *testing.T) {
	humid := &weather.Forecast{HumidityPct: 90}
	tests := []struct {
		name     string
		crop     string
		in       Input
		wx       *weather.Forecast
		wantPest string
	}{
		{"maize_fall_armyworm", "maize", Input{Stage: "vegetative", Symptoms: []string{"holes", "sawdust"}}, nil, "faw"},
		{"paddy_dead_heart_is_stem_borer", "paddy", Input{Stage: "vegetative", Symptoms: []string{"deadheart"}}, nil, "stemborer"},
		{"paddy_hoppers_in_patches", "paddy", Input{Stage: "flowering", Symptoms: []string{"insects", "patches"}}, nil, "bph"},
		{"wheat_powder_is_rust", "wheat", Input{Stage: "vegetative", Symptoms: []string{"powder"}}, nil, "rust"},
		{"wheat_yellowing_alone_is_nitrogen", "wheat", Input{Stage: "seedling", Symptoms: []string{"yellowing"}}, nil, "nitrogen"},
		{"humid_weather_tips_paddy_spots_to_blast", "paddy", Input{Stage: "vegetative", Symptoms: []string{"spots"}}, humid, "blast"},
		{"symptom_not_for_crop_no_match", "wheat", Input{Symptoms: []string{"deadheart"}}, nil, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a := Analyze(tt.in, tt.crop, pests(t), tt.wx)
			got := ""
			if a.Match != nil {
				got = a.Match.ID
			}
			if got != tt.wantPest {
				t.Fatalf("got %q, want %q", got, tt.wantPest)
			}
		})
	}
}

func TestWeatherFlags(t *testing.T) {
	in := Input{Stage: "vegetative", Symptoms: []string{"holes", "sawdust"}}
	wet := Analyze(in, "maize", pests(t), &weather.Forecast{HumidityPct: 85, Rain3DaysMM: 25})
	dry := Analyze(in, "maize", pests(t), &weather.Forecast{HumidityPct: 40, Rain3DaysMM: 0})
	none := Analyze(in, "maize", pests(t), nil)
	if !wet.WeatherFavours || !wet.RainSoon || dry.WeatherFavours || dry.RainSoon || none.RainSoon {
		t.Fatalf("wet %+v dry %+v none %+v", wet, dry, none)
	}
}

func TestRiskToday(t *testing.T) {
	humid := RiskToday("paddy", pests(t), &weather.Forecast{HumidityPct: 90})
	dry := RiskToday("paddy", pests(t), &weather.Forecast{HumidityPct: 30})
	if len(humid) == 0 || !humid[0].High {
		t.Fatalf("humid weather should put a high risk first: %+v", humid)
	}
	for _, r := range dry {
		if r.High {
			t.Fatalf("dry weather should not flag %s", r.Name)
		}
		if r.Name == "Lack of nitrogen (not a pest)" {
			t.Fatal("deficiencies are not pest risks")
		}
	}
	if none := RiskToday("paddy", pests(t), nil); len(none) == 0 || none[0].High {
		t.Fatalf("no weather: list without alarms, got %+v", none)
	}
}
