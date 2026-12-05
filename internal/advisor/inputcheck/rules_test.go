package inputcheck

import "testing"

// clean is a purchase with no warning signs.
func clean() Input {
	return Input{Product: "urea", PricePaid: 266, Quantity: 2, HasBill: true, Sealed: true, HasTag: true, Licensed: true, DateOK: true}
}

func has(a Analysis, id string) bool {
	for _, f := range a.Flags {
		if f.ID == id {
			return true
		}
	}
	return false
}

func TestAnalyze(t *testing.T) {
	urea := Reference{FixedMRP: 266.5, BagsPerAcre: 2.3, Acres: 1}
	tests := []struct {
		name      string
		mutate    func(*Input)
		ref       Reference
		wantFlag  string
		wantScore int
	}{
		{"clean_purchase", func(*Input) {}, urea, "", 0},
		{"black_market_urea", func(i *Input) { i.PricePaid = 480 }, urea, "overcharged", 3},
		{"rounding_is_not_overcharge", func(i *Input) { i.PricePaid = 270 }, urea, "", 0},
		{"suspiciously_cheap", func(i *Input) { i.PricePaid = 150 }, urea, "too_cheap", 3},
		{"forced_nano_urea", func(i *Input) { i.ForcedBundle = true }, urea, "forced_bundle", 2},
		{"no_bill_loose_bag", func(i *Input) { i.HasBill, i.Sealed = false, false }, urea, "no_bill", 6},
		{"over_buying_for_one_acre", func(i *Input) { i.Quantity = 6 }, urea, "over_buying", 2},
		{"printed_mrp_used_when_no_fixed_price", func(i *Input) { i.Product, i.PrintedMRP, i.PricePaid = "pesticide", 400, 520 }, Reference{}, "overcharged", 3},
		{"no_mrp_known_skips_price_checks", func(i *Input) { i.Product, i.PricePaid = "seed", 999 }, Reference{}, "", 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			in := clean()
			tt.mutate(&in)
			a := Analyze(in, tt.ref)
			if a.Score != tt.wantScore || (tt.wantFlag != "" && !has(a, tt.wantFlag)) {
				t.Fatalf("score %d flags %+v", a.Score, a.Flags)
			}
		})
	}
}

func TestOverchargeAmounts(t *testing.T) {
	in := clean()
	in.PricePaid, in.Quantity = 480, 3
	a := Analyze(in, Reference{FixedMRP: 266.5})
	if a.OverchargeBag != 213.5 || a.OverchargeAll != 640.5 {
		t.Fatalf("got %v per bag, %v total", a.OverchargeBag, a.OverchargeAll)
	}
}

func TestNeedScalesWithAcres(t *testing.T) {
	small := Analyze(clean(), Reference{BagsPerAcre: 2.3, Acres: 1})
	big := Analyze(clean(), Reference{BagsPerAcre: 2.3, Acres: 4})
	if small.NeedBags != 3 || big.NeedBags != 10 {
		t.Fatalf("need bags small %v big %v", small.NeedBags, big.NeedBags)
	}
}
