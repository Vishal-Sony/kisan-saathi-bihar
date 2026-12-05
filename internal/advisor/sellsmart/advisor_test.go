package sellsmart

import (
	"context"
	"errors"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/Vishal-Sony/kisan-saathi-bihar/internal/advisor"
	"github.com/Vishal-Sony/kisan-saathi-bihar/internal/store"
)

func newAdvisor(t *testing.T) *Advisor {
	t.Helper()
	st, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	return New(st, advisor.Refiner{}) // no AI client: rule verdicts only
}

func form(kv ...string) url.Values {
	v := url.Values{}
	for i := 0; i+1 < len(kv); i += 2 {
		v.Set(kv[i], kv[i+1])
	}
	return v
}

// The same offer must lead to different advice for different farmer contexts.
func TestContextChangesDecision(t *testing.T) {
	a := newAdvisor(t)
	offer := form("quintals", "20", "offer", "2000")
	tests := []struct {
		name string
		fc   advisor.FarmerContext
		want string
	}{
		{"december_pacs_open", advisor.FarmerContext{District: "Gaya", Zone: advisor.South, Crop: "paddy", Month: time.December}, "PACS buys at MSP now"},
		{"october_pacs_next_month", advisor.FarmerContext{District: "Gaya", Zone: advisor.South, Crop: "paddy", Month: time.October}, "Store and sell to PACS"},
		{"june_no_pacs_soon", advisor.FarmerContext{District: "Gaya", Zone: advisor.South, Crop: "paddy", Month: time.June}, "Below MSP"},
		{"maize_has_no_pacs", advisor.FarmerContext{District: "Purnia", Zone: advisor.North, Crop: "maize", Month: time.December}, "Below MSP"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			v, err := a.Handle(context.Background(), tt.fc, offer)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(v.Headline, tt.want) {
				t.Fatalf("headline %q, want it to contain %q", v.Headline, tt.want)
			}
		})
	}
}

func TestHandleFairOfferIsGood(t *testing.T) {
	v, err := newAdvisor(t).Handle(context.Background(), advisor.FarmerContext{Zone: advisor.South, Crop: "wheat", Month: time.May}, form("quintals", "10", "offer", "2425"))
	if err != nil || v.Level != advisor.Good || v.Source != "rules" {
		t.Fatalf("got %+v err %v", v, err)
	}
}

func TestHandleExcessMoistureCutIsFlagged(t *testing.T) {
	v, err := newAdvisor(t).Handle(context.Background(), advisor.FarmerContext{Zone: advisor.South, Crop: "paddy", Month: time.December},
		form("quintals", "20", "offer", "2369", "moisture", "18", "deducted", "100"))
	if err != nil || v.Level != advisor.Warn || !strings.Contains(v.Steps[0], "80 kg") {
		t.Fatalf("got %+v err %v", v, err)
	}
}

func TestParseInputRejectsBadValues(t *testing.T) {
	a := newAdvisor(t)
	fc := advisor.FarmerContext{Crop: "paddy"}
	tests := []struct {
		name string
		f    url.Values
	}{
		{"missing_quantity", form("offer", "2000")},
		{"zero_quantity", form("quintals", "0", "offer", "2000")},
		{"absurd_offer", form("quintals", "10", "offer", "999999")},
		{"text_offer", form("quintals", "10", "offer", "two thousand")},
		{"cut_more_than_harvest", form("quintals", "1", "offer", "2000", "deducted", "500")},
		{"unknown_crop", form("crop", "opium", "quintals", "1", "offer", "2000")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := a.ParseInput(tt.f, fc)
			var ie *advisor.InputError
			if !errors.As(err, &ie) {
				t.Fatalf("want InputError, got %v", err)
			}
		})
	}
}

func TestSavedMoney(t *testing.T) {
	a := newAdvisor(t)
	pacs, _ := a.Handle(context.Background(), advisor.FarmerContext{Zone: advisor.South, Crop: "paddy", Month: time.December}, form("quintals", "20", "offer", "1950"))
	fair, _ := a.Handle(context.Background(), advisor.FarmerContext{Zone: advisor.South, Crop: "wheat", Month: time.May}, form("quintals", "10", "offer", "2425"))
	if pacs.Saved != 8380 || fair.Saved != 0 {
		t.Fatalf("pacs saved %v, fair saved %v", pacs.Saved, fair.Saved)
	}
}
