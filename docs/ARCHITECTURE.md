# Kisan Saathi: Architecture

## 1. Summary
Kisan Saathi gives Bihar's smallholder farmers **a fair deal at every stage of the crop cycle**. For each decision it takes the farmer's **context** (district and zone, crop, acres, month and local weather), computes the facts with **deterministic rules over sourced reference data**, and asks **Gemini** to explain the decision as a short plan. Farmers reach it through a light web app or a phone call, and can ask for a human at any point.

| Stage (brief) | Module | Package | Question it answers |
|---|---|---|---|
| Sourcing | Buy genuine inputs | `advisor/inputcheck` | Is this seed/fertiliser/pesticide genuine, fairly priced and the right amount? |
| Growing | Protect your crop | `advisor/pestwatch` | What is attacking my crop, is it worth acting, and what is the cheapest safe fix? |
| Selling | Sell at a fair price | `advisor/sellsmart` | Sell to this trader now, store, or sell to the PACS at MSP? |

## 2. System overview

```
 Browser (basic smartphone)                    Phone (any phone)
   server-rendered HTML, no JS required          Twilio: speech in, speech out
   + read-aloud, service worker, offline         "Call me for free" call-back
          │                                              │
          ▼                                              ▼
 ┌─────────────────────────── Go server (single static binary) ───────────────────────────┐
 │ internal/web     pages, profile cookie, call-back form, middleware (CSP, limits)       │
 │ internal/voice   Twilio webhooks, request verification, speech → form fields           │
 │        └──────────────────────┬───────────────────────┘                                │
 │                               ▼                                                        │
 │ internal/advisor   Advisor interface · FarmerContext · Verdict · Refiner               │
 │   inputcheck │ pestwatch │ sellsmart     each: ParseInput → Analyze (pure rules)       │
 │                                                  → buildVerdict → Refiner (AI words)   │
 │        │                     │                          │                              │
 │        ▼                     ▼                          ▼                              │
 │ internal/store         internal/weather           internal/ai                          │
 │ embedded JSON,         Open-Meteo, 3 s timeout,   Client interface: Gemini + Fake      │
 │ validated at start     1 h cache                                                       │
 └────────────────────────────────────────────────────────────────────────────────────────┘
```

**Design decisions**
1. **Rules compute, AI explains.** Every number and the verdict level come from pure Go functions (`Analyze`). `advisor.Refiner` sends the farmer context, facts and rule decision to Gemini and accepts only a headline, up to three steps and a spoken summary. Level and facts are never taken from the model (tested).
2. **Always an answer.** The AI has a 6 s timeout, and its JSON is validated. On any failure the rule verdict is shown, and the page says so. Weather is optional. Offline, the service worker serves cached pages and the browser estimates SellSmart from `/offline-rules.json`, which is generated from the same store as the server rules.
3. **Structured output.** Gemini is called with a JSON schema (`ResponseJsonSchema`), so there is no free-text parsing.
4. **Progressive enhancement.** Pages are plain server-rendered forms. JavaScript only adds read-aloud (the phone's own speech engine), the service worker and the offline estimate.
5. **No personal data stored.** The profile (district, crop, acres) lives in an HttpOnly, SameSite=Lax cookie and is re-validated on every request. Phone numbers for call-backs are used once and masked in logs.

## 3. Data model
Reference data is read-only and small. It lives in `internal/store/data/seed.json`, is embedded in the binary, and is indexed and validated once at startup: referential integrity, plus a `source` and `asOf` on every row that carries a number. A database server would add operations work and no value for read-only data. `store.Store` keeps the lookups behind methods, so a database can replace it later.

```
District       { name, zone (north|south), lat, lon }
Crop           { id, name }
MSP            { crop, season, perQuintal, source, asOf }
PriceBand      { crop, zone, perQuintal, source, asOf }          typical village trader price
MoistureRule   { crop, standardPct, kgPerQuintalPerPoint, ... }
StorageRisk    { crop, zone, lossPctPerMonth, note, ... }
PACSWindow     { crop, openMonth, closeMonth, register, ... }    may wrap the year end
InputProduct   { id, name, type, unit, mrp (0 = not fixed), ... }
Dose           { crop, product, bagsPerAcre, ... }
ComplaintRoute { type, authority, url, ... }
Symptom        { id, label, icon }
Pest           { id, name, crops[], stages[], symptoms[], minHumidity, isPest,
                 threshold, cheapAction, chemicalAction, ... }
```

Runtime types (`internal/advisor`):
```go
type FarmerContext struct { District string; Zone Zone; Crop string; Acres float64; Month time.Month }
type Verdict struct {
    Module, Headline, Speech, Source string
    Level  Level        // good | warn | bad
    Steps  []string     // at most 3
    Facts  []Fact       // shown as a list
    Chart  *Chart       // inline SVG bars
    Next   []Link       // e.g. PACS registration, complaint portal
}
type Advisor interface {
    Meta() Meta
    Handle(ctx context.Context, fc FarmerContext, form url.Values) (Verdict, error)
}
```

## 4. Web flow
```
/ (home: 3 stage tiles + free-call box)
   │ first visit → /profile (district, crop, acres → cookie) → back to the chosen module
   ├── /inputs  product, price, MRP, quantity, checklist ──┐
   ├── /pests   symptom pictures, crop stage, spread ──────┼─ POST → advisor.Handle → result card
   └── /sell    crop, quintals, offer, moisture, cut ──────┘   (badge, headline, SVG chart,
                                                                3 steps, facts, next links)
/callback  mobile number → Twilio calls the farmer
Help bar on every page: Read aloud · Free call · Talk to a person (tel:)
```
The UI is driven by design tokens: every colour, size and space lives in `static/tokens.css`. It is mobile-first, with body text of 18 px or more and tap targets of at least 48 px. Hover changes colour only. Pages weigh under 50 KB and have no runtime dependencies. Layout was verified free of horizontal overflow at 320, 360, 768 and 1280 px.

## 5. Phone flow
```
Twilio → POST /voice/incoming     "Say SELL, SEED or FERTILISER, PEST, or AGENT"
       → POST /voice/menu         keyword intent → module prompt, or <Dial> agent
       → POST /voice/answer?m=..  speech → form fields (Gemini, keyword fallback)
                                  → same advisor.Handle as the web → <Say> verdict
       → POST /voice/after        AGENT → <Dial>, MENU → restart, else goodbye
```
- **Verification:** if a request carries `X-Twilio-Signature`, the signature must be valid (HMAC-SHA1 over the public URL and sorted parameters, tested against Twilio's published example). A wrong signature is rejected even when the key is present. On Render, Twilio's requests were observed to arrive with no signature header. For those requests only, a secret key derived from the auth token (HMAC-SHA256) is accepted. The key is embedded in every absolute webhook URL we hand to Twilio, compared in constant time, rotates with the auth token, and can be disabled with `VOICE_KEY_FALLBACK=false`.
- **Timing:** the speech extraction timeout (5 s) plus the AI refine timeout (6 s) stays inside Twilio's webhook limit.
- **Safe output:** TwiML is built with `encoding/xml`, so caller or model text is always escaped.
- **Call-back:** `voice.TwilioCaller` places the outbound call. The web layer validates Indian mobile numbers and rate-limits per number and per visitor.

## 6. Packages
| Package | Responsibility |
|---|---|
| `cmd/server` | Wiring: config → store → AI → advisors → web + voice → `http.Server` with timeouts and graceful shutdown |
| `internal/config` | Environment variables (trimmed), defaults |
| `internal/store` | Embedded reference data, validation, lookups |
| `internal/ai` | `Client` interface, Gemini implementation, deterministic `Fake` for tests |
| `internal/advisor` | Shared types, `Refiner`, rupee formatting, numeric input parsing |
| `internal/advisor/{inputcheck,pestwatch,sellsmart}` | One module each: `rules.go` (pure), `advisor.go` (input, verdict, AI) |
| `internal/weather` | Open-Meteo client with cache and timeout |
| `internal/web` | Handlers, templates, static assets, middleware, call-back |
| `internal/voice` | Twilio webhooks, verification, speech understanding, outbound calls |

## 7. Cross-cutting concerns
- **Security:**
  - Strict CSP (`'self'` only), `nosniff`, `Referrer-Policy`, `Permissions-Policy`
  - 64 KB request body limit and validation of every field against allow-lists and ranges
  - `html/template` escaping and open-redirect protection on `next`
  - Twilio verification, call-back rate limits
  - Secrets from the environment only, and a distroless non-root container
- **Efficiency:**
  - Templates and data are parsed once, with one shared Gemini client
  - Weather is cached for an hour, and concurrent requests for the same district share one upstream call
  - No AI call on page load; form submissions are rate-limited per visitor
  - Server read/write/idle timeouts
  - A static 30 MB image
- **Testing:**
  - Table-driven tests for every rule set, plus per-module context tests (same input, different context, different decision)
  - Refiner fallback and override tests, handler tests with `httptest`
  - Fake AI, weather and Twilio, plus the Twilio signature example
  - CI runs `gofmt`, `go vet` and `go test -race` on every push
- **Accessibility:**
  - `lang`, labels on every control, visible focus, and `aria-live` results
  - SVG charts with `<title>`, a skip link, and reduced-motion support
  - Read-aloud, and a phone channel for farmers who cannot read the screen
