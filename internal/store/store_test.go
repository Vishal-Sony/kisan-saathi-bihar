package store

import (
	"strings"
	"testing"
)

func TestLoadEmbeddedSeed(t *testing.T) {
	st, err := Load()
	if err != nil {
		t.Fatalf("embedded seed must load: %v", err)
	}
	if _, ok := st.District("Gaya"); !ok {
		t.Fatal("Gaya should exist")
	}
	if m, ok := st.MSP("paddy"); !ok || m.PerQuintal <= 0 {
		t.Fatalf("paddy MSP missing: %+v", m)
	}
	if len(st.Districts()) == 0 || st.Districts()[0].Name > st.Districts()[1].Name {
		t.Fatal("districts should be sorted")
	}
}

func TestEveryCropHasSellingData(t *testing.T) {
	st, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range st.Crops() {
		if _, ok := st.MSP(c.ID); !ok {
			t.Errorf("%s: no MSP", c.ID)
		}
		if _, ok := st.MoistureRule(c.ID); !ok {
			t.Errorf("%s: no moisture rule", c.ID)
		}
		for _, z := range []string{"north", "south"} {
			if _, ok := st.PriceBand(c.ID, z); !ok {
				t.Errorf("%s/%s: no price band", c.ID, z)
			}
			if _, ok := st.StorageRisk(c.ID, z); !ok {
				t.Errorf("%s/%s: no storage risk", c.ID, z)
			}
		}
	}
}

func TestValidateRejectsBadData(t *testing.T) {
	tests := []struct{ name, json, want string }{
		{"unknown_crop", `{"crops":[{"id":"paddy"}],"msp":[{"crop":"rice","perQuintal":1,"source":"s","asOf":"a"}]}`, "unknown crop"},
		{"missing_source", `{"crops":[{"id":"paddy"}],"msp":[{"crop":"paddy","perQuintal":1}]}`, "missing source"},
		{"bad_zone", `{"districts":[{"name":"X","zone":"east"}]}`, "bad zone"},
		{"bad_json", `{`, "decode"},
		{"pest_unknown_symptom", `{"crops":[{"id":"paddy"}],"pests":[{"id":"x","crops":["paddy"],"symptoms":["glow"],"source":"s","asOf":"a"}]}`, "unknown symptom"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := parse([]byte(tt.json))
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("want error containing %q, got %v", tt.want, err)
			}
		})
	}
}
