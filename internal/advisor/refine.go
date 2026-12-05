package advisor

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/Vishal-Sony/kisan-saathi-bihar/internal/ai"
)

const systemPrompt = `You are Kisan Saathi, a trusted advisor to small farmers in Bihar, India.
Farmers use basic phones and many read little, so write plain, simple English:
short sentences, everyday words, no jargon, no markdown.
You receive the farmer's context, facts computed by rules, and the rule's decision.
Rules:
- Never invent or change numbers. Use only the numbers in the facts.
- Respect the rule decision; explain it and turn it into actions for today.
- Give at most 3 steps, each one short and concrete, most important first.
- If a person or office can help, say so.
- speech is what will be read aloud on a phone call: 2 to 4 short sentences.`

var refineSchema = map[string]any{
	"type": "object",
	"properties": map[string]any{
		"headline": map[string]any{"type": "string", "description": "One-line decision, max 15 words"},
		"steps":    map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "minItems": 1, "maxItems": 3},
		"speech":   map[string]any{"type": "string", "description": "2-4 short sentences to read aloud"},
	},
	"required": []string{"headline", "steps", "speech"},
}

// aiAdvice is the part of a verdict the model is allowed to write.
type aiAdvice struct {
	Headline string   `json:"headline"`
	Steps    []string `json:"steps"`
	Speech   string   `json:"speech"`
}

// Refiner asks the AI to turn a rule-based verdict into a clear plan.
// The AI may only rewrite the words; level and numbers always come from the rules.
type Refiner struct {
	Client  ai.Client // nil disables AI; rule verdicts are returned as-is
	Timeout time.Duration
	Log     *slog.Logger
}

// Refine returns base improved by the AI, or base unchanged (Source "rules") if the AI fails.
func (r Refiner) Refine(ctx context.Context, base Verdict, fc FarmerContext, task string) Verdict {
	base.Source = "rules"
	if r.Client == nil {
		return base
	}
	ctx, cancel := context.WithTimeout(ctx, r.Timeout)
	defer cancel()

	raw, err := r.Client.GenerateJSON(ctx, systemPrompt, buildPrompt(base, fc, task), refineSchema)
	if err != nil {
		r.logf("ai refine failed", base.Module, err)
		return base
	}
	advice, err := parseAdvice(raw)
	if err != nil {
		r.logf("ai answer rejected", base.Module, err)
		return base
	}
	base.Headline, base.Steps, base.Speech, base.Source = advice.Headline, advice.Steps, advice.Speech, "ai"
	return base
}

func (r Refiner) logf(msg, module string, err error) {
	if r.Log != nil {
		r.Log.Warn(msg, "module", module, "err", err)
	}
}

func buildPrompt(base Verdict, fc FarmerContext, task string) string {
	payload := map[string]any{
		"task": task,
		"farmer": map[string]any{
			"district": fc.District, "zone": string(fc.Zone) + " Bihar", "crop": fc.Crop,
			"acres": fc.Acres, "month": fc.Month.String(),
		},
		"facts":         base.Facts,
		"rule_decision": map[string]any{"level": base.Level, "headline": base.Headline, "steps": base.Steps},
	}
	b, _ := json.Marshal(payload) // map of plain values cannot fail to marshal
	return string(b)
}

// parseAdvice validates the model output so a bad answer never reaches a farmer.
func parseAdvice(raw string) (aiAdvice, error) {
	var a aiAdvice
	if err := json.Unmarshal([]byte(raw), &a); err != nil {
		return a, fmt.Errorf("decode ai json: %w", err)
	}
	a.Headline = strings.TrimSpace(a.Headline)
	a.Speech = strings.TrimSpace(a.Speech)
	if a.Headline == "" || a.Speech == "" || len(a.Steps) == 0 {
		return a, fmt.Errorf("ai answer missing fields")
	}
	if len(a.Steps) > 3 {
		a.Steps = a.Steps[:3]
	}
	if len(a.Headline) > 200 || len(a.Speech) > 600 {
		return a, fmt.Errorf("ai answer too long")
	}
	return a, nil
}
