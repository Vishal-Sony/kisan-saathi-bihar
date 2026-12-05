package inputcheck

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
	return New(st, advisor.Refiner{})
}

func goodForm(kv ...string) url.Values {
	v := url.Values{"product": {"urea"}, "price": {"266"}, "quantity": {"2"},
		"bill": {"on"}, "sealed": {"on"}, "tag": {"on"}, "licensed": {"on"}, "date": {"on"}}
	for i := 0; i+1 < len(kv); i += 2 {
		v.Set(kv[i], kv[i+1])
	}
	return v
}

var wheatFarmer = advisor.FarmerContext{District: "Gaya", Zone: advisor.South, Crop: "wheat", Acres: 1, Month: time.December}

func TestHandle(t *testing.T) {
	a := newAdvisor(t)
	tests := []struct {
		name      string
		form      url.Values
		wantLevel advisor.Level
		wantHead  string
	}{
		{"fair_urea", goodForm(), advisor.Good, "Looks genuine"},
		{"black_market_urea", goodForm("price", "480"), advisor.Bad, "Overcharged by ₹214"},
		{"loose_bag_no_bill", goodForm("bill", "", "sealed", ""), advisor.Bad, "Too many warning signs"},
		{"forced_bundle", goodForm("bundle", "on"), advisor.Warn, "Be careful"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			v, err := a.Handle(context.Background(), wheatFarmer, tt.form)
			if err != nil {
				t.Fatal(err)
			}
			if v.Level != tt.wantLevel || !strings.Contains(v.Headline, tt.wantHead) {
				t.Fatalf("got %s %q", v.Level, v.Headline)
			}
		})
	}
}

// Context: the farmer's acres change what counts as over-buying, and the month flags peak season.
func TestContextChangesAdvice(t *testing.T) {
	a := newAdvisor(t)
	form := goodForm("quantity", "6")
	small, _ := a.Handle(context.Background(), wheatFarmer, form)
	bigFarm := wheatFarmer
	bigFarm.Acres = 4
	big, _ := a.Handle(context.Background(), bigFarm, form)
	if small.Level == advisor.Good || big.Level != advisor.Good {
		t.Fatalf("6 bags should be too many for 1 acre but fine for 4: small=%s big=%s", small.Level, big.Level)
	}
	march := wheatFarmer
	march.Month = time.March
	off, _ := a.Handle(context.Background(), march, goodForm())
	peak, _ := a.Handle(context.Background(), wheatFarmer, goodForm())
	if hasFact(off, "Season") || !hasFact(peak, "Season") {
		t.Fatal("peak-season warning should depend on the month")
	}
}

func hasFact(v advisor.Verdict, label string) bool {
	for _, f := range v.Facts {
		if f.Label == label {
			return true
		}
	}
	return false
}

func TestComplaintLinkOnlyWhenNeeded(t *testing.T) {
	a := newAdvisor(t)
	ok, _ := a.Handle(context.Background(), wheatFarmer, goodForm())
	bad, _ := a.Handle(context.Background(), wheatFarmer, goodForm("price", "480"))
	if len(ok.Next) != 0 || len(bad.Next) != 1 || !strings.Contains(bad.Next[0].URL, "dbtfert") {
		t.Fatalf("ok next %v, bad next %v", ok.Next, bad.Next)
	}
}

func TestParseInputRejectsBadValues(t *testing.T) {
	a := newAdvisor(t)
	for name, f := range map[string]url.Values{
		"unknown_product": goodForm("product", "gold"),
		"missing_price":   goodForm("price", ""),
		"zero_quantity":   goodForm("quantity", "0"),
		"text_mrp":        goodForm("mrp", "abc"),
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
