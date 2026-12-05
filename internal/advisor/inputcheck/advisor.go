package inputcheck

import (
	"context"
	"fmt"
	"net/url"
	"sort"
	"time"

	"github.com/Vishal-Sony/kisan-saathi-bihar/internal/advisor"
	"github.com/Vishal-Sony/kisan-saathi-bihar/internal/store"
)

// Advisor is the Input Check module.
type Advisor struct {
	store   *store.Store
	refiner advisor.Refiner
}

// New creates the Input Check advisor.
func New(st *store.Store, r advisor.Refiner) *Advisor { return &Advisor{store: st, refiner: r} }

// Meta describes the module for navigation.
func (a *Advisor) Meta() advisor.Meta {
	return advisor.Meta{Name: "inputs", Stage: "Sourcing", Title: "Buy genuine inputs", Blurb: "Check price and quality before you buy seed, fertiliser or pesticide.", Icon: "inputs"}
}

// FormData lists the products for the form.
func (a *Advisor) FormData() any { return a.store.Products() }

// ParseInput validates the purchase details.
func (a *Advisor) ParseInput(form url.Values) (Input, error) {
	in := Input{Product: form.Get("product")}
	if _, ok := a.store.Product(in.Product); !ok {
		return in, &advisor.InputError{Field: "product", Msg: "Please choose what you are buying."}
	}
	var err error
	if in.PricePaid, err = advisor.Number(form, "price", "the price per bag or pack", 1, 100000, false); err != nil {
		return in, err
	}
	if in.PrintedMRP, err = advisor.Number(form, "mrp", "the MRP printed on the pack", 1, 100000, true); err != nil {
		return in, err
	}
	if in.Quantity, err = advisor.Number(form, "quantity", "how many bags or packs", 1, 1000, false); err != nil {
		return in, err
	}
	ticked := func(k string) bool { return form.Get(k) == "on" }
	in.HasBill, in.Sealed, in.HasTag = ticked("bill"), ticked("sealed"), ticked("tag")
	in.Licensed, in.DateOK, in.ForcedBundle = ticked("licensed"), ticked("date"), ticked("bundle")
	return in, nil
}

// Handle validates, applies the checks and asks the AI to explain them.
func (a *Advisor) Handle(ctx context.Context, fc advisor.FarmerContext, form url.Values) (advisor.Verdict, error) {
	in, err := a.ParseInput(form)
	if err != nil {
		return advisor.Verdict{}, err
	}
	p, _ := a.store.Product(in.Product) // validated in ParseInput
	ref := Reference{FixedMRP: p.MRP, Acres: fc.Acres}
	if d, ok := a.store.Dose(fc.Crop, p.ID); ok {
		ref.BagsPerAcre = d.BagsPerAcre
	}
	an := Analyze(in, ref)
	route, _ := a.store.Complaint(p.Type) // store validation guarantees a route per type
	v := buildVerdict(in, p, an, route, peakSeason(p.Type, fc.Month))
	task := "Judge whether this farm-input purchase is genuine, fairly priced and the right amount. Explain the risks and what to do before paying."
	return a.refiner.Refine(ctx, v, fc, task), nil
}

// peakSeason reports sowing months when fertiliser shortages and black-marketing peak in Bihar.
func peakSeason(inputType string, m time.Month) bool {
	return inputType == "fertiliser" && (m == time.June || m == time.July || m == time.November || m == time.December)
}

func buildVerdict(in Input, p store.InputProduct, an Analysis, route store.ComplaintRoute, peak bool) advisor.Verdict {
	v := advisor.Verdict{Module: "inputs"}
	v.Facts = append(v.Facts, advisor.Fact{Label: "You pay", Value: advisor.Rupees(in.PricePaid) + "/" + p.Unit})
	if an.MRP > 0 {
		v.Facts = append(v.Facts, advisor.Fact{Label: "MRP", Value: advisor.Rupees(an.MRP) + "/" + p.Unit})
		v.Chart = advisor.NewChart("Price per "+p.Unit,
			advisor.Bar{Label: "You pay", Display: advisor.Rupees(in.PricePaid), Value: in.PricePaid, Highlight: true},
			advisor.Bar{Label: "Legal MRP", Display: advisor.Rupees(an.MRP), Value: an.MRP})
	}
	if an.OverchargeAll > 0 {
		v.Facts = append(v.Facts, advisor.Fact{Label: "Overcharged", Value: fmt.Sprintf("%s total", advisor.Rupees(an.OverchargeAll))})
	}
	if an.NeedBags > 0 {
		v.Facts = append(v.Facts, advisor.Fact{Label: "Your field needs about", Value: fmt.Sprintf("%.0f %ss", an.NeedBags, p.Unit)})
	}
	if peak {
		v.Facts = append(v.Facts, advisor.Fact{Label: "Season", Value: "Sowing peak: black-market risk is high"})
	}
	v.Facts = append(v.Facts, advisor.Fact{Label: "Warning signs", Value: fmt.Sprintf("%d", len(an.Flags))})

	switch {
	case an.OverchargeBag > 0 || an.Score >= highRisk:
		v.Level = advisor.Bad
	case an.Score >= mediumRisk:
		v.Level = advisor.Warn
	default:
		v.Level = advisor.Good
	}
	switch {
	case an.OverchargeBag > 0:
		v.Headline = fmt.Sprintf("Overcharged by %s per %s. Don't pay above MRP.", advisor.Rupees(an.OverchargeBag), p.Unit)
	case v.Level == advisor.Bad:
		v.Headline = "Too many warning signs. Don't buy this."
	case v.Level == advisor.Warn:
		v.Headline = "Be careful. Check these points before you pay."
	default:
		v.Headline = "Looks genuine and fairly priced."
	}

	flags := append([]Flag(nil), an.Flags...)
	sort.SliceStable(flags, func(i, j int) bool { return flags[i].Weight > flags[j].Weight })
	for _, f := range flags {
		if len(v.Steps) == 3 {
			break
		}
		v.Steps = append(v.Steps, f.Advice)
	}
	if len(v.Steps) == 0 {
		v.Steps = []string{"Keep the bill and the empty bag until harvest.", "Note the batch number in case of a problem."}
	}
	if v.Level != advisor.Good {
		v.Next = append(v.Next, advisor.Link{Label: "Report this dealer", URL: route.URL})
		v.Facts = append(v.Facts, advisor.Fact{Label: "Complain to", Value: route.Authority})
	}
	v.Saved = an.OverchargeAll
	v.Speech = v.Headline + " " + v.Steps[0]
	return v
}
