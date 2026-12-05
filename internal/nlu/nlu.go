// Package nlu turns a farmer's free words (typed, spoken in the app, or on a
// phone call) into an intent and module form fields, using the AI with a
// keyword fallback. The phone channel and the chat share it.
package nlu

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/Vishal-Sony/kisan-saathi-bihar/internal/ai"
)

// extractTimeout leaves room for the advisor's own AI call inside Twilio's ~15 s limit.
const extractTimeout = 5 * time.Second

// Call is what we understood from the farmer's words: where they are, their crop, and the module form.
type Call struct {
	District string
	Crop     string
	Form     url.Values
}

const extractSystem = `You turn a farmer's spoken words (speech-to-text, may have errors) into form fields.
Fill only what the farmer said or clearly implied. Numbers are in Indian rupees, quintals or bags.
Leave a field empty or 0 if it was not said.`

var cropEnum = []string{"paddy", "wheat", "maize", ""}

func schemaFor(module string, symptoms []string) map[string]any {
	props := map[string]any{
		"district": map[string]any{"type": "string", "description": "Bihar district name, empty if not said"},
		"crop":     map[string]any{"type": "string", "enum": cropEnum},
	}
	switch module {
	case "sell":
		props["quintals"] = map[string]any{"type": "number"}
		props["offer"] = map[string]any{"type": "number", "description": "trader's price in rupees per quintal"}
	case "inputs":
		props["product"] = map[string]any{"type": "string", "enum": []string{"urea", "dap", "seed", "pesticide"}}
		props["price"] = map[string]any{"type": "number", "description": "price per bag or pack in rupees"}
		props["quantity"] = map[string]any{"type": "number"}
		props["no_bill"] = map[string]any{"type": "boolean"}
		props["not_sealed"] = map[string]any{"type": "boolean"}
		props["forced_bundle"] = map[string]any{"type": "boolean", "description": "dealer forces buying another product"}
	case "pests":
		props["symptoms"] = map[string]any{"type": "array", "items": map[string]any{"type": "string", "enum": symptoms}}
		props["stage"] = map[string]any{"type": "string", "enum": []string{"seedling", "vegetative", "flowering", "grainfill"}}
		props["spread"] = map[string]any{"type": "string", "enum": []string{"few", "some", "many"}}
	}
	return map[string]any{"type": "object", "properties": props}
}

type extracted struct {
	District     string   `json:"district"`
	Crop         string   `json:"crop"`
	Quintals     float64  `json:"quintals"`
	Offer        float64  `json:"offer"`
	Product      string   `json:"product"`
	Price        float64  `json:"price"`
	Quantity     float64  `json:"quantity"`
	NoBill       bool     `json:"no_bill"`
	NotSealed    bool     `json:"not_sealed"`
	ForcedBundle bool     `json:"forced_bundle"`
	Symptoms     []string `json:"symptoms"`
	Stage        string   `json:"stage"`
	Spread       string   `json:"spread"`
}

// Understand asks the AI to map speech to fields, falling back to keyword rules if the AI is unavailable.
func Understand(ctx context.Context, client ai.Client, module, speech string, districts, symptoms []string) Call {
	e := guess(module, speech, districts)
	if client != nil {
		ctx, cancel := context.WithTimeout(ctx, extractTimeout)
		defer cancel()
		prompt := fmt.Sprintf("Module: %s\nFarmer said: %q", module, speech)
		if raw, err := client.GenerateJSON(ctx, extractSystem, prompt, schemaFor(module, symptoms)); err == nil {
			var fromAI extracted
			if json.Unmarshal([]byte(raw), &fromAI) == nil {
				e = merge(fromAI, e)
			}
		}
	}
	return toCall(module, e)
}

// merge prefers AI values and keeps rule guesses where the AI left gaps.
func merge(a, g extracted) extracted {
	if a.District == "" {
		a.District = g.District
	}
	if a.Crop == "" {
		a.Crop = g.Crop
	}
	if a.Quintals == 0 {
		a.Quintals = g.Quintals
	}
	if a.Offer == 0 {
		a.Offer = g.Offer
	}
	if a.Product == "" {
		a.Product = g.Product
	}
	if a.Price == 0 {
		a.Price = g.Price
	}
	if a.Quantity == 0 {
		a.Quantity = g.Quantity
	}
	if len(a.Symptoms) == 0 {
		a.Symptoms = g.Symptoms
	}
	return a
}

func toCall(module string, e extracted) Call {
	f := url.Values{}
	num := func(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }
	switch module {
	case "sell":
		f.Set("crop", e.Crop)
		f.Set("quintals", num(e.Quintals))
		f.Set("offer", num(e.Offer))
	case "inputs":
		f.Set("product", e.Product)
		f.Set("price", num(e.Price))
		f.Set("quantity", num(max(e.Quantity, 1)))
		// On a call we only hear about problems the farmer mentions; the rest are assumed fine.
		on := map[string]bool{"bill": !e.NoBill, "sealed": !e.NotSealed, "tag": true, "date": true, "licensed": true, "bundle": e.ForcedBundle}
		for k, v := range on {
			if v {
				f.Set(k, "on")
			}
		}
	case "pests":
		f["symptom"] = e.Symptoms
		f.Set("stage", orDefault(e.Stage, "vegetative"))
		f.Set("spread", orDefault(e.Spread, "some"))
	}
	return Call{District: e.District, Crop: e.Crop, Form: f}
}

func orDefault(v, d string) string {
	if v == "" {
		return d
	}
	return v
}

var numberRe = regexp.MustCompile(`\d[\d,]*(?:\.\d+)?`)

var cropWords = map[string][]string{
	"paddy": {"paddy", "rice", "dhan"},
	"wheat": {"wheat", "gehu", "gehun"},
	"maize": {"maize", "corn", "makka", "makai"},
}

var symptomWords = map[string][]string{
	"holes": {"hole", "torn", "eaten"}, "sawdust": {"sawdust", "powder in the funnel", "waste"},
	"caterpillar": {"caterpillar", "worm", "larva"}, "deadheart": {"dead heart", "dried centre", "dried center", "shoot dried"},
	"whiteear": {"white ear", "empty ear", "white panicle"}, "spots": {"spot"}, "powder": {"rust", "orange powder", "yellow powder"},
	"yellowing": {"yellow"}, "insects": {"insect", "hopper", "aphid", "bug"}, "patches": {"patch", "drying in circle"},
}

// guess is the no-AI fallback: keywords and numbers from the speech.
func guess(module, speech string, districts []string) extracted {
	s := strings.ToLower(speech)
	var e extracted
	for _, d := range districts {
		if strings.Contains(s, strings.ToLower(d)) {
			e.District = d
			break
		}
	}
	for crop, words := range cropWords {
		for _, w := range words {
			if strings.Contains(s, w) {
				e.Crop = crop
			}
		}
	}
	var nums []float64
	for _, m := range numberRe.FindAllString(s, -1) {
		if v, err := strconv.ParseFloat(strings.ReplaceAll(m, ",", ""), 64); err == nil {
			nums = append(nums, v)
		}
	}
	sort.Float64s(nums)
	// The price is the largest number said; the quantity is the smallest.
	if len(nums) > 0 {
		e.Offer, e.Price = nums[len(nums)-1], nums[len(nums)-1]
	}
	if len(nums) > 1 {
		e.Quintals, e.Quantity = nums[0], nums[0]
	}
	for _, p := range []string{"urea", "dap", "seed", "pesticide"} {
		if strings.Contains(s, p) {
			e.Product = p
		}
	}
	e.NoBill = strings.Contains(s, "no bill") || strings.Contains(s, "without bill")
	e.ForcedBundle = strings.Contains(s, "forced") || strings.Contains(s, "nano")
	for id, words := range symptomWords {
		for _, w := range words {
			if strings.Contains(s, w) {
				e.Symptoms = append(e.Symptoms, id)
				break
			}
		}
	}
	sort.Strings(e.Symptoms)
	return e
}

// Intent maps what the farmer said to a module, "agent", or "" when unclear.
func Intent(speech string) string {
	s := strings.ToLower(speech)
	rules := []struct {
		name  string
		words []string
	}{
		{"agent", []string{"agent", "person", "human", "operator", "help"}},
		{"pests", []string{"pest", "insect", "disease", "worm", "problem", "crop"}},
		{"inputs", []string{"seed", "fertili", "urea", "dap", "pesticide", "buy", "input"}},
		{"sell", []string{"sell", "price", "sale", "trader", "market"}},
	}
	for _, r := range rules {
		for _, w := range r.words {
			if strings.Contains(s, w) {
				return r.name
			}
		}
	}
	return ""
}
