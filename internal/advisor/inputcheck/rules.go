// Package inputcheck helps a farmer judge whether a seed, fertiliser or
// pesticide purchase is genuine, fairly priced and the right quantity.
package inputcheck

import "math"

// Flag is one warning sign found in a purchase, with its weight in the risk score.
type Flag struct {
	ID     string
	Weight int
	Advice string
}

// Thresholds for the overall risk level.
const (
	highRisk   = 5
	mediumRisk = 2
	// overchargeTolerance allows for small rounding by dealers before calling it an overcharge.
	overchargeTolerance = 1.02
	// tooCheapShare below the MRP is a common sign of fake or diluted products.
	tooCheapShare = 0.7
	// overBuyFactor above the crop's need suggests buying under shortage pressure.
	overBuyFactor = 1.5
)

// Input describes the purchase.
type Input struct {
	Product      string
	PricePaid    float64 // ₹ per bag/pack
	PrintedMRP   float64 // ₹ printed on the pack; 0 if unknown
	Quantity     float64 // bags/packs
	HasBill      bool
	Sealed       bool
	HasTag       bool // certification tag (seed) or registration number (pesticide/fertiliser)
	Licensed     bool // shop shows a dealer licence
	ForcedBundle bool // dealer made the farmer buy something else too
	DateOK       bool // expiry/test date present and valid
}

// Reference is the data the rules need for this product and farm.
type Reference struct {
	FixedMRP    float64 // government-fixed MRP; 0 when not fixed
	BagsPerAcre float64 // 0 when no dose data
	Acres       float64
}

// Analysis is the result of the checks.
type Analysis struct {
	MRP           float64 // the MRP used for the price check (fixed, else printed)
	OverchargeBag float64
	OverchargeAll float64
	NeedBags      float64
	Flags         []Flag
	Score         int
}

// Analyze applies the purchase checks. It is pure so it can be tested exhaustively.
func Analyze(in Input, ref Reference) Analysis {
	a := Analysis{MRP: ref.FixedMRP}
	if a.MRP == 0 {
		a.MRP = in.PrintedMRP
	}
	add := func(cond bool, f Flag) {
		if cond {
			a.Flags = append(a.Flags, f)
			a.Score += f.Weight
		}
	}
	if a.MRP > 0 {
		if in.PricePaid > a.MRP*overchargeTolerance {
			a.OverchargeBag = in.PricePaid - a.MRP
			a.OverchargeAll = a.OverchargeBag * in.Quantity
		}
		add(a.OverchargeBag > 0, Flag{"overcharged", 3, "You paid more than the MRP. Selling above MRP is illegal."})
		add(in.PricePaid < a.MRP*tooCheapShare, Flag{"too_cheap", 3, "Much cheaper than MRP is a common sign of a fake or diluted product."})
	}
	add(!in.HasBill, Flag{"no_bill", 3, "Always ask for a printed bill. Without it you cannot complain."})
	add(!in.Sealed, Flag{"not_sealed", 3, "Buy only sealed bags or packs. Loose product can be mixed."})
	add(!in.HasTag, Flag{"no_tag", 3, "Check for the certification tag or registration number on the label."})
	add(!in.DateOK, Flag{"bad_date", 2, "Check the expiry or seed test date on the label."})
	add(!in.Licensed, Flag{"unlicensed", 2, "Buy from a licensed dealer. The licence should be displayed."})
	add(in.ForcedBundle, Flag{"forced_bundle", 2, "A dealer cannot force you to buy another product with fertiliser."})

	if ref.BagsPerAcre > 0 && ref.Acres > 0 {
		a.NeedBags = math.Ceil(ref.BagsPerAcre * ref.Acres)
		add(in.Quantity > a.NeedBags*overBuyFactor, Flag{"over_buying", 2, "You are buying more than your field needs this season."})
	}
	return a
}
