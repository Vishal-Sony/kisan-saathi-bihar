// Package voice serves the phone channel through Twilio webhooks. A farmer
// with any phone can speak a question and hear the same advice as the web
// app, or ask for a person at any point.
package voice

import (
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/Vishal-Sony/kisan-saathi-bihar/internal/advisor"
	"github.com/Vishal-Sony/kisan-saathi-bihar/internal/ai"
	"github.com/Vishal-Sony/kisan-saathi-bihar/internal/store"
)

// defaultDistrict is used when the caller does not name one; the answer says so.
const defaultDistrict = "Patna"

// Handler serves the Twilio voice webhooks.
type Handler struct {
	advisors    map[string]advisor.Advisor
	store       *store.Store
	ai          ai.Client
	authToken   string
	publicURL   string
	agentPhone  string
	log         *slog.Logger
	now         func() time.Time
	key         string   // secret added to webhook URLs; see callKey
	keyFallback bool     // accept the key when Twilio sends no signature
	districts   []string // district names, for speech understanding
	symptoms    []string // symptom ids, for speech understanding
}

// Options configures the voice Handler.
type Options struct {
	Advisors   []advisor.Advisor
	Store      *store.Store
	AI         ai.Client // nil: keyword understanding only
	AuthToken  string
	PublicURL  string
	AgentPhone string
	Log        *slog.Logger
	Now        func() time.Time
	// KeyFallback accepts the secret call key when a request carries no Twilio signature.
	KeyFallback bool
}

// New creates the voice handler.
func New(o Options) *Handler {
	h := &Handler{advisors: map[string]advisor.Advisor{}, store: o.Store, ai: o.AI, authToken: o.AuthToken,
		publicURL: strings.TrimRight(o.PublicURL, "/"), agentPhone: o.AgentPhone, log: o.Log, now: o.Now}
	if h.now == nil {
		h.now = time.Now
	}
	h.key, h.keyFallback = callKey(o.AuthToken), o.KeyFallback
	for _, a := range o.Advisors {
		h.advisors[a.Meta().Name] = a
	}
	for _, d := range o.Store.Districts() {
		h.districts = append(h.districts, d.Name)
	}
	for _, sy := range o.Store.Symptoms() {
		h.symptoms = append(h.symptoms, sy.ID)
	}
	return h
}

// Register adds the voice routes. Every route requires a valid Twilio signature.
func (h *Handler) Register(mux *http.ServeMux) {
	mux.HandleFunc("POST /voice/incoming", h.requireTwilio(h.incoming))
	mux.HandleFunc("POST /voice/menu", h.requireTwilio(h.menu))
	mux.HandleFunc("POST /voice/answer", h.requireTwilio(h.answer))
	mux.HandleFunc("POST /voice/after", h.requireTwilio(h.after))
}

const menuPrompt = "Welcome to Kisan Saathi. Say SELL to check a trader's price. Say SEED or FERTILISER to check a purchase. Say PEST for a crop problem. Or say AGENT to talk to a person."

var modulePrompts = map[string]string{
	"sell":   "Tell me your crop, your district, how many quintals, and the trader's price per quintal. For example: paddy, Gaya, twenty quintals, nineteen fifty rupees.",
	"inputs": "Tell me what you are buying, the price per bag, how many bags, and if you got a bill. For example: urea, four hundred eighty rupees per bag, three bags, no bill.",
	"pests":  "Tell me your crop, your district, and what you see on the plants. For example: maize in Purnia, holes in the leaves and sawdust in the funnel.",
}

func (h *Handler) incoming(w http.ResponseWriter, _ *http.Request) {
	writeTwiML(w, ask(h.withKey("/voice/menu"), menuPrompt, "sell, seed, fertiliser, pest, agent"), h.restart())
}

// intent maps what the caller said to a module, "agent", or "" when unclear.
func intent(speech string) string {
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

func (h *Handler) menu(w http.ResponseWriter, r *http.Request) {
	switch m := intent(r.PostForm.Get("SpeechResult")); {
	case m == "agent":
		h.toAgent(w)
	case modulePrompts[m] != "" && h.advisors[m] != nil:
		writeTwiML(w, h.askFor(m, modulePrompts[m]), h.restart())
	default:
		writeTwiML(w, sayText("Sorry, I did not understand."), h.restart())
	}
}

func (h *Handler) answer(w http.ResponseWriter, r *http.Request) {
	m := r.URL.Query().Get("m")
	a, ok := h.advisors[m]
	speech := strings.TrimSpace(r.PostForm.Get("SpeechResult"))
	if !ok {
		writeTwiML(w, h.restart())
		return
	}
	if intent(speech) == "agent" {
		h.toAgent(w)
		return
	}
	if speech == "" {
		writeTwiML(w, h.askFor(m, modulePrompts[m]), h.restart())
		return
	}
	c := understand(r.Context(), h.ai, m, speech, h.districts, h.symptoms)
	fc, note := h.context(c)
	v, err := a.Handle(r.Context(), fc, c.Form)
	var inErr *advisor.InputError
	switch {
	case errors.As(err, &inErr):
		writeTwiML(w, h.askFor(m, "Sorry, I missed something. "+inErr.Msg+" "+modulePrompts[m]))
	case err != nil:
		h.log.Error("voice advisor failed", "module", m, "err", err)
		writeTwiML(w, sayText("Sorry, something went wrong. Connecting you to a person."), dial{Number: h.agentPhone})
	default:
		writeTwiML(w, sayText(note+v.Speech),
			ask(h.withKey("/voice/after"), "Say AGENT to talk to a person, MENU for another question, or hang up.", "agent, menu"),
			sayText("Thank you for calling Kisan Saathi."), hangup{})
	}
}

func (h *Handler) after(w http.ResponseWriter, r *http.Request) {
	speech := strings.ToLower(r.PostForm.Get("SpeechResult"))
	switch {
	case intent(speech) == "agent":
		h.toAgent(w)
	case strings.Contains(speech, "menu") || intent(speech) != "":
		writeTwiML(w, h.restart())
	default:
		writeTwiML(w, sayText("Thank you for calling Kisan Saathi."), hangup{})
	}
}

// restart sends the caller back to the main menu.
func (h *Handler) restart() redirect {
	return redirect{Method: "POST", URL: h.withKey("/voice/incoming")}
}

// askFor prompts the caller for a module's details.
func (h *Handler) askFor(module, prompt string) gather {
	return ask(h.withKey("/voice/answer?m="+module), prompt, "")
}

func (h *Handler) toAgent(w http.ResponseWriter) {
	writeTwiML(w, sayText("Connecting you to a person. Please wait."), dial{Number: h.agentPhone})
}

// context builds the farmer context from the call; unknown districts fall back to a default the caller is told about.
func (h *Handler) context(c call) (advisor.FarmerContext, string) {
	note := ""
	d, ok := h.store.District(c.District)
	if !ok {
		d, _ = h.store.District(defaultDistrict)
		note = "I did not catch your district, so I used " + defaultDistrict + ". "
	}
	crop := c.Crop
	if _, ok := h.store.Crop(crop); !ok {
		crop = "paddy"
	}
	return advisor.FarmerContext{District: d.Name, Zone: advisor.Zone(d.Zone), Crop: crop, Acres: 1, Month: h.now().Month()}, note
}

// IncomingURL is the webhook to give Twilio when placing a call: public URL plus the call key.
func (h *Handler) IncomingURL() string { return h.withKey("/voice/incoming") }
