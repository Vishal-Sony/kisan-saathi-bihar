// Package sellsmart decides whether a farmer should accept a trader's offer,
// store the harvest, or sell to the PACS cooperative at the Minimum Support Price.
package sellsmart

import (
	"math"
	"time"
)

// Decision is what the rules recommend.
type Decision string

// Possible decisions, from best to worst for the farmer.
const (
	SellNow   Decision = "sell_now"   // offer is fair
	SellPACS  Decision = "sell_pacs"  // PACS is buying at MSP now
	StoreWait Decision = "store_wait" // PACS opens soon and waiting costs less than the gap
	Negotiate Decision = "negotiate"  // offer is below even the local trader price
	TryOthers Decision = "try_others" // below MSP but near the local price; shop around
)

// fairShare is how close to MSP an offer must be to count as fair.
const fairShare = 0.97

// Input is what the farmer tells us about the sale.
type Input struct {
	Crop       string
	Quintals   float64
	Offer      float64 // trader's offer in ₹ per quintal
	Moisture   float64 // % claimed by trader; 0 if not given
	DeductedKg float64 // total kg the trader wants to cut; 0 if none
}

// Reference is the data the rules need, looked up for the farmer's crop and zone.
type Reference struct {
	MSP                 float64
	LocalPrice          float64 // typical village trader price
	StandardMoisture    float64
	KgPerPointPerQtl    float64
	LossPctPerMonth     float64
	PACSOpen, PACSClose int // months 1-12, 0 when PACS does not buy this crop
}

// Analysis holds every number behind a decision.
type Analysis struct {
	Decision        Decision
	GapPerQtl       float64 // MSP minus offer (positive means the farmer loses)
	GapTotal        float64
	PACSOpenNow     bool
	MonthsToPACS    int // 0 if open now or never
	WaitLossTotal   float64
	AllowedCutKg    float64
	ExcessCutKg     float64
	ExcessCutRupees float64
}

// Analyze applies the selling rules. It is pure so it can be tested exhaustively.
func Analyze(in Input, ref Reference, month time.Month) Analysis {
	a := Analysis{GapPerQtl: ref.MSP - in.Offer}
	a.GapTotal = a.GapPerQtl * in.Quintals
	a.PACSOpenNow = inWindow(int(month), ref.PACSOpen, ref.PACSClose)
	if !a.PACSOpenNow && ref.PACSOpen != 0 {
		a.MonthsToPACS = monthsUntil(int(month), ref.PACSOpen)
		a.WaitLossTotal = in.Quintals * in.Offer * ref.LossPctPerMonth / 100 * float64(a.MonthsToPACS)
	}
	a.AllowedCutKg, a.ExcessCutKg = moistureCut(in, ref)
	a.ExcessCutRupees = a.ExcessCutKg / 100 * in.Offer

	switch {
	case in.Offer >= ref.MSP*fairShare:
		a.Decision = SellNow
	case a.PACSOpenNow:
		a.Decision = SellPACS
	case a.MonthsToPACS > 0 && a.MonthsToPACS <= 2 && a.WaitLossTotal < a.GapTotal:
		a.Decision = StoreWait
	case in.Offer < ref.LocalPrice:
		a.Decision = Negotiate
	default:
		a.Decision = TryOthers
	}
	return a
}

// moistureCut returns the fair weight cut for the claimed moisture and how much the trader cut beyond it.
func moistureCut(in Input, ref Reference) (allowed, excess float64) {
	if in.DeductedKg <= 0 {
		return 0, 0
	}
	extraPoints := math.Max(0, in.Moisture-ref.StandardMoisture)
	allowed = extraPoints * ref.KgPerPointPerQtl * in.Quintals
	return allowed, math.Max(0, in.DeductedKg-allowed)
}

// inWindow reports whether month m falls in [open, close], which may wrap past December.
func inWindow(m, open, close int) bool {
	switch {
	case open == 0:
		return false
	case open <= close:
		return m >= open && m <= close
	default:
		return m >= open || m <= close
	}
}

func monthsUntil(from, to int) int {
	return (to - from + 12) % 12
}
