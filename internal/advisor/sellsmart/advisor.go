package sellsmart

import (
	"context"
	"fmt"
	"math"
	"net/url"

	"github.com/Vishal-Sony/kisan-saathi-bihar/internal/advisor"
	"github.com/Vishal-Sony/kisan-saathi-bihar/internal/store"
)

// Advisor is the SellSmart module.
type Advisor struct {
	store   *store.Store
	refiner advisor.Refiner
}

// New creates the SellSmart advisor.
func New(st *store.Store, r advisor.Refiner) *Advisor { return &Advisor{store: st, refiner: r} }

// Meta describes the module for navigation.
func (a *Advisor) Meta() advisor.Meta {
	return advisor.Meta{Name: "sell", Stage: "Selling", Title: "Sell at a fair price", Blurb: "Check a trader's offer before you sell.", Icon: "sell"}
}

// FormData lists crops for the form.
func (a *Advisor) FormData() any { return a.store.Crops() }

// ParseInput validates the sale details. The crop defaults to the farmer's profile crop.
func (a *Advisor) ParseInput(form url.Values, fc advisor.FarmerContext) (Input, error) {
	in := Input{Crop: form.Get("crop")}
	if in.Crop == "" {
		in.Crop = fc.Crop
	}
	if _, ok := a.store.Crop(in.Crop); !ok {
		return in, &advisor.InputError{Field: "crop", Msg: "Please choose a crop."}
	}
	var err error
	if in.Quintals, err = advisor.Number(form, "quintals", "how many quintals", 0.1, 10000, false); err != nil {
		return in, err
	}
	if in.Offer, err = advisor.Number(form, "offer", "the trader's price per quintal", 100, 20000, false); err != nil {
		return in, err
	}
	if in.Moisture, err = advisor.Number(form, "moisture", "moisture %", 5, 40, true); err != nil {
		return in, err
	}
	if in.DeductedKg, err = advisor.Number(form, "deducted", "the weight cut in kg", 0, in.Quintals*100, true); err != nil {
		return in, err
	}
	return in, nil
}

// reference gathers the data for this crop and zone.
func (a *Advisor) reference(crop string, zone advisor.Zone) (Reference, string, error) {
	msp, ok := a.store.MSP(crop)
	if !ok {
		return Reference{}, "", fmt.Errorf("no MSP for %s", crop)
	}
	ref := Reference{MSP: msp.PerQuintal}
	if b, ok := a.store.PriceBand(crop, string(zone)); ok {
		ref.LocalPrice = b.PerQuintal
	}
	if m, ok := a.store.MoistureRule(crop); ok {
		ref.StandardMoisture, ref.KgPerPointPerQtl = m.StandardPct, m.KgPerQuintalPerPoint
	}
	if s, ok := a.store.StorageRisk(crop, string(zone)); ok {
		ref.LossPctPerMonth = s.LossPctPerMonth
	}
	register := ""
	if p, ok := a.store.PACSWindow(crop); ok {
		ref.PACSOpen, ref.PACSClose, register = p.OpenMonth, p.CloseMonth, p.Register
	}
	return ref, register, nil
}

// Handle validates, applies the rules and asks the AI to explain the decision.
func (a *Advisor) Handle(ctx context.Context, fc advisor.FarmerContext, form url.Values) (advisor.Verdict, error) {
	in, err := a.ParseInput(form, fc)
	if err != nil {
		return advisor.Verdict{}, err
	}
	fc.Crop = in.Crop
	ref, register, err := a.reference(in.Crop, fc.Zone)
	if err != nil {
		return advisor.Verdict{}, err
	}
	an := Analyze(in, ref, fc.Month)
	v := buildVerdict(in, ref, an, register)
	task := "Decide how this farmer should sell their harvest. Explain the rule decision and give today's actions."
	return a.refiner.Refine(ctx, v, fc, task), nil
}

// buildVerdict turns an analysis into the rule-based verdict shown when AI is unavailable.
func buildVerdict(in Input, ref Reference, an Analysis, register string) advisor.Verdict {
	v := advisor.Verdict{
		Module: "sell",
		Facts: []advisor.Fact{
			{Label: "Trader's offer", Value: advisor.Rupees(in.Offer) + "/qtl"},
			{Label: "Government MSP", Value: advisor.Rupees(ref.MSP) + "/qtl"},
			{Label: "Typical local price", Value: advisor.Rupees(ref.LocalPrice) + "/qtl"},
		},
		Chart: advisor.NewChart("Price per quintal",
			advisor.Bar{Label: "Trader's offer", Display: advisor.Rupees(in.Offer), Value: in.Offer, Highlight: true},
			advisor.Bar{Label: "Typical local price", Display: advisor.Rupees(ref.LocalPrice), Value: ref.LocalPrice},
			advisor.Bar{Label: "Government MSP", Display: advisor.Rupees(ref.MSP), Value: ref.MSP},
		),
	}
	if an.GapPerQtl > 0 {
		v.Facts = append(v.Facts, advisor.Fact{Label: "You lose vs MSP", Value: fmt.Sprintf("%s/qtl · %s total", advisor.Rupees(an.GapPerQtl), advisor.Rupees(an.GapTotal))})
	}
	switch an.Decision {
	case SellNow:
		v.Level, v.Headline = advisor.Good, "This is a fair offer. You can sell."
		v.Steps = []string{"Watch the weighing and count the bags yourself.", "Get a written slip with weight and price."}
	case SellPACS:
		v.Level = advisor.Bad
		v.Headline = fmt.Sprintf("Don't sell at %s. PACS buys at MSP now.", advisor.Rupees(in.Offer))
		v.Steps = []string{"Register on the DBT Agriculture portal if you have not.", "Take your harvest to the PACS in your panchayat.", fmt.Sprintf("You can earn %s more in total.", advisor.Rupees(an.GapTotal))}
		v.Facts = append(v.Facts, advisor.Fact{Label: "PACS", Value: "Buying now"})
		if register != "" {
			v.Next = append(v.Next, advisor.Link{Label: "Register for PACS", URL: register})
		}
	case StoreWait:
		v.Level = advisor.Warn
		v.Headline = fmt.Sprintf("Store and sell to PACS in %d month(s).", an.MonthsToPACS)
		v.Steps = []string{"Dry the grain well and store it in sealed bags off the floor.", fmt.Sprintf("Waiting may cost about %s in storage loss.", advisor.Rupees(an.WaitLossTotal)), fmt.Sprintf("You still gain about %s at MSP.", advisor.Rupees(an.GapTotal-an.WaitLossTotal))}
		v.Facts = append(v.Facts, advisor.Fact{Label: "PACS opens in", Value: fmt.Sprintf("%d month(s)", an.MonthsToPACS)})
	case Negotiate:
		v.Level = advisor.Bad
		v.Headline = fmt.Sprintf("Too low. Ask for at least %s.", advisor.Rupees(ref.LocalPrice))
		v.Steps = []string{"This offer is below what traders usually pay here.", "Ask two other traders before you agree.", "Talk to a person if you need help."}
	default:
		v.Level = advisor.Warn
		v.Headline = "Below MSP. Try other buyers first."
		v.Steps = []string{"Ask two or three other traders.", "Check when PACS buys this crop.", "Sell only what you need cash for now."}
	}
	if an.ExcessCutKg > 0 {
		if v.Level == advisor.Good {
			v.Level = advisor.Warn
		}
		v.Facts = append(v.Facts, advisor.Fact{Label: "Extra weight cut", Value: fmt.Sprintf("%.0f kg (%s)", an.ExcessCutKg, advisor.Rupees(an.ExcessCutRupees))})
		v.Steps = append([]string{fmt.Sprintf("The trader cut %.0f kg more than the moisture allows. Ask for it back.", an.ExcessCutKg)}, v.Steps...)
		if len(v.Steps) > 3 {
			v.Steps = v.Steps[:3]
		}
	}
	v.Saved = saved(in, ref, an)
	v.Speech = v.Headline + " " + v.Steps[0]
	return v
}

// saved is the money the farmer keeps by following the decision instead of taking the offer.
func saved(in Input, ref Reference, an Analysis) float64 {
	s := an.ExcessCutRupees
	switch an.Decision {
	case SellPACS:
		s += an.GapTotal
	case StoreWait:
		s += an.GapTotal - an.WaitLossTotal
	case Negotiate:
		s += (ref.LocalPrice - in.Offer) * in.Quintals
	}
	return math.Max(0, s)
}
