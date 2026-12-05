package nlu

import (
	"context"
	"strings"
	"testing"
)

func TestGuess(t *testing.T) {
	e := guess("sell", "Paddy in Gaya, 20 quintals, the trader offered 1,950 rupees", []string{"Gaya", "Patna"})
	if e.District != "Gaya" || e.Crop != "paddy" || e.Quintals != 20 || e.Offer != 1950 {
		t.Fatalf("got %+v", e)
	}
	p := guess("pests", "maize leaves have holes and there is sawdust and small worms", nil)
	if strings.Join(p.Symptoms, ",") != "caterpillar,holes,sawdust" {
		t.Fatalf("symptoms %v", p.Symptoms)
	}
}

func TestIntent(t *testing.T) {
	for speech, want := range map[string]string{
		"mere pest main problem h": "pests", "I want to buy urea": "inputs", "sell my wheat": "sell",
		"connect me to a person": "agent", "hello": "",
	} {
		if got := Intent(speech); got != want {
			t.Errorf("Intent(%q) = %q, want %q", speech, got, want)
		}
	}
}

func TestUnderstandPrefersAIAndFallsBack(t *testing.T) {
	ai := &aiFake{resp: `{"district":"Purnia","crop":"maize","quintals":12,"offer":1750}`}
	c := Understand(context.Background(), ai, "sell", "makka bechna hai", []string{"Purnia"}, nil)
	if c.District != "Purnia" || c.Form.Get("offer") != "1750" || c.Form.Get("quintals") != "12" {
		t.Fatalf("AI fields: %+v", c)
	}
	c = Understand(context.Background(), &aiFake{resp: "not json"}, "sell", "paddy Gaya 20 quintals 1950", []string{"Gaya"}, nil)
	if c.District != "Gaya" || c.Form.Get("offer") != "1950" {
		t.Fatalf("keyword fallback: %+v", c)
	}
	inputs := Understand(context.Background(), nil, "inputs", "urea 480 per bag 3 bags no bill", nil, nil)
	if inputs.Form.Get("product") != "urea" || inputs.Form.Get("bill") != "" || inputs.Form.Get("sealed") != "on" {
		t.Fatalf("inputs form: %v", inputs.Form)
	}
}

type aiFake struct{ resp string }

func (a *aiFake) GenerateJSON(context.Context, string, string, map[string]any) (string, error) {
	return a.resp, nil
}
