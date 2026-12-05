package advisor

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Vishal-Sony/kisan-saathi-bihar/internal/ai"
)

func baseVerdict() Verdict {
	return Verdict{
		Module: "sell", Level: Bad, Headline: "rule headline",
		Steps: []string{"rule step"}, Speech: "rule speech",
		Facts: []Fact{{Label: "MSP", Value: "₹2,369"}},
	}
}

func TestRefine(t *testing.T) {
	fc := FarmerContext{District: "Gaya", Zone: South, Crop: "paddy", Acres: 2, Month: time.December}
	tests := []struct {
		name       string
		client     ai.Client
		wantSource string
		wantHead   string
	}{
		{"no_client_uses_rules", nil, "rules", "rule headline"},
		{"ai_answer_is_used", &ai.Fake{Response: `{"headline":"Do not sell today","steps":["Go to PACS"],"speech":"Go to PACS."}`}, "ai", "Do not sell today"},
		{"ai_error_falls_back", &ai.Fake{Err: errors.New("down")}, "rules", "rule headline"},
		{"malformed_json_falls_back", &ai.Fake{Response: `not json`}, "rules", "rule headline"},
		{"missing_fields_falls_back", &ai.Fake{Response: `{"headline":"x"}`}, "rules", "rule headline"},
		{"timeout_falls_back", &ai.Fake{}, "rules", "rule headline"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := Refiner{Client: tt.client, Timeout: 50 * time.Millisecond}
			got := r.Refine(context.Background(), baseVerdict(), fc, "test")
			if got.Source != tt.wantSource || got.Headline != tt.wantHead {
				t.Fatalf("got source=%q headline=%q, want %q %q", got.Source, got.Headline, tt.wantSource, tt.wantHead)
			}
		})
	}
}

func TestRefineCannotChangeLevelOrFacts(t *testing.T) {
	// Even if the model tries to sneak in a level or facts, only words are taken.
	fake := &ai.Fake{Response: `{"headline":"h","steps":["s"],"speech":"sp","level":"good","facts":[{"Label":"MSP","Value":"₹1"}]}`}
	got := Refiner{Client: fake, Timeout: time.Second}.Refine(context.Background(), baseVerdict(), FarmerContext{}, "t")
	if got.Level != Bad || got.Facts[0].Value != "₹2,369" {
		t.Fatalf("rules must own level and facts, got %v %v", got.Level, got.Facts)
	}
}

func TestRefineCapsSteps(t *testing.T) {
	fake := &ai.Fake{Response: `{"headline":"h","steps":["1","2","3","4"],"speech":"sp"}`}
	got := Refiner{Client: fake, Timeout: time.Second}.Refine(context.Background(), baseVerdict(), FarmerContext{}, "t")
	if len(got.Steps) != 3 {
		t.Fatalf("want 3 steps, got %d", len(got.Steps))
	}
}

func TestNewChartScalesWidths(t *testing.T) {
	c := NewChart("t", Bar{Label: "a", Value: 50}, Bar{Label: "b", Value: 100}, Bar{Label: "c", Value: 0})
	if c.Bars[0].Width != 50 || c.Bars[1].Width != 100 || c.Bars[2].Width != 0 {
		t.Fatalf("unexpected widths %+v", c.Bars)
	}
}
