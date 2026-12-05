// Package store holds Kisan Saathi's read-only reference data (prices, rules,
// districts). The data is embedded in the binary, validated and indexed once
// at startup, so lookups are fast and need no database server.
package store

import (
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
)

//go:embed data/seed.json
var seedJSON []byte

// Sourced is embedded in every row that carries a number a farmer may rely on.
type Sourced struct {
	Source string `json:"source"`
	AsOf   string `json:"asOf"`
}

// District is a Bihar district with its agro-climatic zone and coordinates for weather.
type District struct {
	Name string  `json:"name"`
	Zone string  `json:"zone"`
	Lat  float64 `json:"lat"`
	Lon  float64 `json:"lon"`
}

// Crop is a crop the assistant supports.
type Crop struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// MSP is the government Minimum Support Price for a crop.
type MSP struct {
	Crop       string  `json:"crop"`
	Season     string  `json:"season"`
	PerQuintal float64 `json:"perQuintal"`
	Sourced
}

// PriceBand is the indicative price a village trader typically pays.
type PriceBand struct {
	Crop       string  `json:"crop"`
	Zone       string  `json:"zone"`
	PerQuintal float64 `json:"perQuintal"`
	Sourced
}

// MoistureRule is the standard moisture level and the fair weight cut above it.
type MoistureRule struct {
	Crop                 string  `json:"crop"`
	StandardPct          float64 `json:"standardPct"`
	KgPerQuintalPerPoint float64 `json:"kgPerQuintalPerPoint"`
	Sourced
}

// StorageRisk is the expected monthly loss when storing a crop in a zone.
type StorageRisk struct {
	Crop            string  `json:"crop"`
	Zone            string  `json:"zone"`
	LossPctPerMonth float64 `json:"lossPctPerMonth"`
	Note            string  `json:"note"`
	Sourced
}

// PACSWindow is when the cooperative society buys a crop at MSP. Months are 1-12 and may wrap the year end.
type PACSWindow struct {
	Crop       string `json:"crop"`
	OpenMonth  int    `json:"openMonth"`
	CloseMonth int    `json:"closeMonth"`
	Register   string `json:"register"`
	Sourced
}

// InputProduct is a farm input. MRP is 0 when the price is not fixed by the government.
type InputProduct struct {
	ID   string  `json:"id"`
	Name string  `json:"name"`
	Type string  `json:"type"` // fertiliser, seed or pesticide
	Unit string  `json:"unit"`
	MRP  float64 `json:"mrp"`
	Sourced
}

// Dose is the indicative number of bags of a fertiliser a crop needs per acre.
type Dose struct {
	Crop        string  `json:"crop"`
	Product     string  `json:"product"`
	BagsPerAcre float64 `json:"bagsPerAcre"`
	Sourced
}

// ComplaintRoute is where a farmer can report a problem with an input type.
type ComplaintRoute struct {
	Type      string `json:"type"`
	Authority string `json:"authority"`
	URL       string `json:"url"`
	Sourced
}

// Symptom is something a farmer can see in the field.
type Symptom struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	Icon  string `json:"icon"`
}

// Pest is a pest, disease or deficiency with the symptoms and conditions that point to it.
type Pest struct {
	ID             string   `json:"id"`
	Name           string   `json:"name"`
	Crops          []string `json:"crops"`
	Stages         []string `json:"stages"`
	Symptoms       []string `json:"symptoms"`
	MinHumidity    float64  `json:"minHumidity"` // humidity (%) above which it spreads faster; 0 if weather does not matter
	IsPest         bool     `json:"isPest"`
	Threshold      string   `json:"threshold"`
	CheapAction    string   `json:"cheapAction"`
	ChemicalAction string   `json:"chemicalAction"`
	Sourced
}

type seed struct {
	Districts     []District       `json:"districts"`
	Crops         []Crop           `json:"crops"`
	MSP           []MSP            `json:"msp"`
	PriceBands    []PriceBand      `json:"priceBands"`
	MoistureRules []MoistureRule   `json:"moistureRules"`
	StorageRisks  []StorageRisk    `json:"storageRisks"`
	PACSWindows   []PACSWindow     `json:"pacsWindows"`
	InputProducts []InputProduct   `json:"inputProducts"`
	Doses         []Dose           `json:"doses"`
	Complaints    []ComplaintRoute `json:"complaintRoutes"`
	Symptoms      []Symptom        `json:"symptoms"`
	Pests         []Pest           `json:"pests"`
}

// Store provides indexed, read-only access to the reference data.
type Store struct {
	districts map[string]District
	crops     map[string]Crop
	msp       map[string]MSP
	bands     map[string]PriceBand // key crop|zone
	moisture  map[string]MoistureRule
	storage   map[string]StorageRisk // key crop|zone
	pacs      map[string]PACSWindow
	products  map[string]InputProduct
	doses     map[string]Dose // key crop|product
	complaint map[string]ComplaintRoute
	order     seed
}

// Load parses and validates the embedded seed data.
func Load() (*Store, error) {
	return parse(seedJSON)
}

func parse(raw []byte) (*Store, error) {
	var s seed
	if err := json.Unmarshal(raw, &s); err != nil {
		return nil, fmt.Errorf("decode seed data: %w", err)
	}
	st := &Store{
		districts: map[string]District{}, crops: map[string]Crop{}, msp: map[string]MSP{},
		bands: map[string]PriceBand{}, moisture: map[string]MoistureRule{},
		storage: map[string]StorageRisk{}, pacs: map[string]PACSWindow{}, order: s,
		products: map[string]InputProduct{}, doses: map[string]Dose{}, complaint: map[string]ComplaintRoute{},
	}
	for _, p := range s.InputProducts {
		st.products[p.ID] = p
	}
	for _, d := range s.Doses {
		st.doses[d.Crop+"|"+d.Product] = d
	}
	for _, c := range s.Complaints {
		st.complaint[c.Type] = c
	}
	for _, d := range s.Districts {
		st.districts[d.Name] = d
	}
	for _, c := range s.Crops {
		st.crops[c.ID] = c
	}
	for _, m := range s.MSP {
		st.msp[m.Crop] = m
	}
	for _, b := range s.PriceBands {
		st.bands[b.Crop+"|"+b.Zone] = b
	}
	for _, m := range s.MoistureRules {
		st.moisture[m.Crop] = m
	}
	for _, r := range s.StorageRisks {
		st.storage[r.Crop+"|"+r.Zone] = r
	}
	for _, p := range s.PACSWindows {
		st.pacs[p.Crop] = p
	}
	if err := st.validate(); err != nil {
		return nil, fmt.Errorf("invalid seed data: %w", err)
	}
	return st, nil
}

// validate checks referential integrity and that every number has a source.
func (st *Store) validate() error {
	var errs []error
	for _, d := range st.order.Districts {
		if d.Zone != "north" && d.Zone != "south" {
			errs = append(errs, fmt.Errorf("district %q: bad zone %q", d.Name, d.Zone))
		}
	}
	check := func(kind, crop string, src Sourced) {
		if _, ok := st.crops[crop]; !ok {
			errs = append(errs, fmt.Errorf("%s: unknown crop %q", kind, crop))
		}
		if src.Source == "" || src.AsOf == "" {
			errs = append(errs, fmt.Errorf("%s %q: missing source/asOf", kind, crop))
		}
	}
	for _, m := range st.order.MSP {
		check("msp", m.Crop, m.Sourced)
	}
	for _, b := range st.order.PriceBands {
		check("priceBand", b.Crop, b.Sourced)
	}
	for _, m := range st.order.MoistureRules {
		check("moistureRule", m.Crop, m.Sourced)
	}
	for _, r := range st.order.StorageRisks {
		check("storageRisk", r.Crop, r.Sourced)
	}
	for _, p := range st.order.PACSWindows {
		check("pacsWindow", p.Crop, p.Sourced)
	}
	for _, d := range st.order.Doses {
		check("dose", d.Crop, d.Sourced)
		if _, ok := st.products[d.Product]; !ok {
			errs = append(errs, fmt.Errorf("dose: unknown product %q", d.Product))
		}
	}
	for _, p := range st.order.InputProducts {
		if p.Source == "" || p.AsOf == "" {
			errs = append(errs, fmt.Errorf("product %q: missing source/asOf", p.ID))
		}
		if _, ok := st.complaint[p.Type]; !ok {
			errs = append(errs, fmt.Errorf("product %q: no complaint route for type %q", p.ID, p.Type))
		}
	}
	symptoms := map[string]bool{}
	for _, sy := range st.order.Symptoms {
		symptoms[sy.ID] = true
	}
	for _, p := range st.order.Pests {
		if p.Source == "" || p.AsOf == "" {
			errs = append(errs, fmt.Errorf("pest %q: missing source/asOf", p.ID))
		}
		for _, c := range p.Crops {
			if _, ok := st.crops[c]; !ok {
				errs = append(errs, fmt.Errorf("pest %q: unknown crop %q", p.ID, c))
			}
		}
		for _, sy := range p.Symptoms {
			if !symptoms[sy] {
				errs = append(errs, fmt.Errorf("pest %q: unknown symptom %q", p.ID, sy))
			}
		}
	}
	return errors.Join(errs...)
}

// District looks up a district by exact name.
func (st *Store) District(name string) (District, bool) { d, ok := st.districts[name]; return d, ok }

// Crop looks up a crop by id.
func (st *Store) Crop(id string) (Crop, bool) { c, ok := st.crops[id]; return c, ok }

// MSP returns the Minimum Support Price for a crop.
func (st *Store) MSP(crop string) (MSP, bool) { m, ok := st.msp[crop]; return m, ok }

// PriceBand returns the indicative trader price for a crop in a zone.
func (st *Store) PriceBand(crop, zone string) (PriceBand, bool) {
	b, ok := st.bands[crop+"|"+zone]
	return b, ok
}

// MoistureRule returns the moisture standard for a crop.
func (st *Store) MoistureRule(crop string) (MoistureRule, bool) {
	m, ok := st.moisture[crop]
	return m, ok
}

// StorageRisk returns the storage loss estimate for a crop in a zone.
func (st *Store) StorageRisk(crop, zone string) (StorageRisk, bool) {
	r, ok := st.storage[crop+"|"+zone]
	return r, ok
}

// PACSWindow returns when the cooperative buys a crop, if it does.
func (st *Store) PACSWindow(crop string) (PACSWindow, bool) { p, ok := st.pacs[crop]; return p, ok }

// Districts returns all districts sorted by name, for forms.
func (st *Store) Districts() []District {
	out := append([]District(nil), st.order.Districts...)
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// Crops returns all crops in seed order, for forms.
func (st *Store) Crops() []Crop { return append([]Crop(nil), st.order.Crops...) }

// Product looks up a farm input by id.
func (st *Store) Product(id string) (InputProduct, bool) { p, ok := st.products[id]; return p, ok }

// Products returns all farm inputs in seed order, for forms.
func (st *Store) Products() []InputProduct {
	return append([]InputProduct(nil), st.order.InputProducts...)
}

// Dose returns the indicative bags per acre of a product for a crop.
func (st *Store) Dose(crop, product string) (Dose, bool) {
	d, ok := st.doses[crop+"|"+product]
	return d, ok
}

// Complaint returns where to report a problem with an input type.
func (st *Store) Complaint(inputType string) (ComplaintRoute, bool) {
	c, ok := st.complaint[inputType]
	return c, ok
}

// Symptoms returns all symptoms in seed order, for the picker.
func (st *Store) Symptoms() []Symptom { return append([]Symptom(nil), st.order.Symptoms...) }

// Pests returns all pests, diseases and deficiencies.
func (st *Store) Pests() []Pest { return append([]Pest(nil), st.order.Pests...) }
