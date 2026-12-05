// Package advisor defines the shared shape of every Kisan Saathi module:
// a farmer's context goes in, deterministic rules compute the facts, and the
// AI turns those facts into a short plan the farmer can act on.
package advisor

import (
	"context"
	"fmt"
	"net/url"
	"time"
)

// Level is the traffic-light outcome of a verdict.
type Level string

// Verdict levels, rendered as green, amber and red.
const (
	Good Level = "good"
	Warn Level = "warn"
	Bad  Level = "bad"
)

// Zone is Bihar's broad agro-climatic split.
type Zone string

// North Bihar is flood-prone; south Bihar is drought-prone.
const (
	North Zone = "north"
	South Zone = "south"
)

// FarmerContext is what we know about the farmer. Every decision depends on it.
type FarmerContext struct {
	District string
	Zone     Zone
	Crop     string
	Acres    float64
	Month    time.Month
}

// Fact is a labelled number the farmer can check.
type Fact struct {
	Label string
	Value string
}

// Link is a follow-up action shown under a verdict.
type Link struct {
	Label string
	URL   string
}

// Verdict is the answer every module returns, on the web and on the phone.
type Verdict struct {
	Module   string
	Level    Level
	Headline string
	Steps    []string
	Facts    []Fact
	Chart    *Chart
	Speech   string // short spoken version for read-aloud and phone calls
	Source   string // "ai" when refined by the model, "rules" when using the rule fallback
	Next     []Link
	Saved    float64 // ₹ the farmer avoids losing by following the advice (0 if not money-related)
}

// Meta describes a module for navigation.
type Meta struct {
	Name  string // short id used in URLs and on the phone, e.g. "sell"
	Stage string // crop-cycle stage from the brief: Sourcing, Growing or Selling
	Title string
	Blurb string
	Icon  string // icon template name
}

// Advisor is implemented by each module.
type Advisor interface {
	Meta() Meta
	// Handle validates the raw form values, applies the rules and refines the verdict with AI.
	Handle(ctx context.Context, fc FarmerContext, form url.Values) (Verdict, error)
}

// InputError reports a problem with what the farmer entered. Its message is safe to show.
type InputError struct {
	Field string
	Msg   string
}

func (e *InputError) Error() string { return fmt.Sprintf("%s: %s", e.Field, e.Msg) }
