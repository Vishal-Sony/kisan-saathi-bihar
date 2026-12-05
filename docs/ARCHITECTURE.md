# Kisan Saathi: Architecture

## 1. Summary
Kisan Saathi is an AI assistant for Bihar's smallholder farmers that gets them **a fair deal at every stage of the crop cycle**. Farmers rarely know the fair reference point: the legal price of an input, whether a product is genuine, whether a crop problem is worth spending on, or what their harvest should fetch. Kisan Saathi takes the farmer's **context** (district, crop, crop stage, season, offer or price in hand), computes the facts with **deterministic rules over our reference data**, and asks **Gemini** to make and explain a decision a farmer can act on today. Anyone who wants a person can reach a **human agent** with one tap or one word.

| Stage (brief) | Module | Question it answers |
|---|---|---|
| Sourcing | **Input Check** | "Is this seed/fertiliser/pesticide genuine, and is the price legal?" |
| Growing | **Pest Watch** | "What is attacking my crop, is it worth acting, and what's the cheapest fix?" |
| Selling | **SellSmart** | "Should I sell to this trader now, store, or sell to the PACS at MSP?" |

Channels: a **light web app** (works on basic phones and patchy internet, speaks answers aloud) and a **phone call** (Twilio: speech in, speech out, "agent" → human).

## 2. Overview

```
 Browser (basic smartphone)                 Phone (any phone, voice)
   │  HTML forms, no JS required              │  Twilio <Gather speech> / <Say> / <Dial>
   ▼                                          ▼
 ┌──────────────────────── Go server (single binary) ────────────────────────┐
 │ internal/web     pages + forms + security middleware                      │
 │ internal/voice   Twilio webhooks, signature check, speech → module input  │
 │        │                         │                                        │
 │        └────────────┬────────────┘                                        │
 │                     ▼                                                     │
 │ internal/advisor   one interface, three modules:                          │
 │   inputcheck │ pestwatch │ sellsmart                                      │
 │     1. rules.go  → deterministic Facts + baseline Verdict (pure, tested)  │
 │     2. prompt.go → Gemini call with context + facts → final Verdict       │
 │     3. fallback  → if Gemini fails or times out, return the rule Verdict  │
 │        │                    │                      │                      │
 │        ▼                    ▼                      ▼                      │
 │ internal/store       internal/ai            internal/weather              │
 │ embedded JSON        Gemini client          Open-Meteo, 1h cache          │
 │ reference data       (interface + cache)    (Pest Watch only)             │
 └───────────────────────────────────────────────────────────────────────────┘
```

**Key design decisions**
1. **Rules first, AI second.** Numbers (MSP gap, MRP overcharge, pest threshold) are computed in Go, never by the LLM. Gemini gets the facts and decides and explains in plain language. The result is testable logic and no hallucinated prices.
2. **Graceful degradation.** If Gemini or the network fails, the farmer still gets the rule-based verdict. The brief says the solution "should still help" when the network drops.
3. **Structured output.** Gemini returns JSON matching the `Verdict` schema (`ResponseMIMEType: application/json` + schema), so there's no free-text parsing.
4. **Server-rendered HTML, progressive enhancement.** Works without JS, enhanced with it. A small JS file adds text-to-speech, the service worker, and an offline SellSmart fallback.
5. **Stateless server.** The farmer profile lives in a **cookie** (district, crop, acres; no PII), so it works without JS. Call state travels in Twilio callback URLs. No accounts, no PII stored server-side.

## 3. Data model
Reference data is **read-only, small (< 50 KB), versioned in git**, embedded into the binary with `embed` and loaded once into typed structs at startup. We don't need a database server: there are no writes, the data is fast to load, nothing needs operating, and it's easy to review. The `store.Store` interface allows swapping in Postgres or SQLite later. All prices are **indicative seed data** and are labelled as such in the UI.

```
District  { Name, Zone (north-flood | south-drought), Lat, Lon }          ~12 rows
Crop      { ID (paddy|wheat|maize|lentil|litchi), Name, Seasons[] }
MSP       { CropID, Season "2025-26", PricePerQtl, Source }               paddy 2369, maize 2400, wheat 2425
PriceBand { CropID, District, ModalPerQtl, Label "indicative" }           typical village/market price
MoistureRule { CropID, StandardPct, MaxDeductPctPerPoint }                for deduction check
StorageRisk  { CropID, Zone, Month, LossPctPerMonth, Note }               cost of waiting (aflatoxin etc.)
PACSWindow   { CropID, OpensMonth, ClosesMonth, RegisterURL }
InputProduct { ID, Type (fertiliser|seed|pesticide), Name, Unit, MRP, Source }   urea 266/45kg, DAP 1350/50kg
RedFlag      { ID, InputType, Question, Weight, Advice }                  "No bill?", "Loose bag?", "No certification tag?"
Pest         { ID, CropIDs[], Stages[], Symptoms[] (ids), WeatherRisk {MinHumidity, MinTempC},
               ThresholdText, CheapAction, ChemicalAction, EscalateWhen }
Symptom      { ID, Label, Icon }                                          picture picker
ComplaintRoute { InputType|Issue, Authority, Channel }                    complaints.dbtfert.nic.in etc.
```

**Runtime types (not stored)**
```go
type FarmerContext struct { District string; Zone Zone; CropID string; Stage string; LandAcres float64; Month time.Month }
type Verdict struct {
    Level    Level      // GREEN | AMBER | RED
    Headline string     // "Don't sell at ₹1,950. You lose ₹419 per quintal."
    Steps    []string   // max 3 actions, in order
    Facts    []Fact     // label, value, unit: rendered as bars on the web
    Speech   string     // short version for TTS / phone
    Source   string     // "ai" | "rules" (fallback)
}
```

## 4. Web interface

```
            ┌──────────────┐ first visit ┌──────────────────────────┐
 /  ───────►│ Home         │────────────►│ About you (/profile)     │
            │ 3 big tiles  │◄────────────│ district, crop, acres    │
            │ + Help bar   │ saved in    │ (dropdowns, big buttons) │
            └──┬────┬────┬─┘ browser     └──────────────────────────┘
       Sourcing│    │Growing│Selling
               ▼    ▼    ▼
 /inputs          /pests             /sell
 type, product,   crop stage,        crop, quantity,
 price paid,      tap symptom        trader offer,
 yes/no flags     pictures (+photo)  moisture %, deduction
       │              │                  │
       └──────────────┼──────────────────┘   POST → server → Verdict
                      ▼
        Result card (same template for all modules)
        ┌───────────────────────────────────────┐
        │ ● RED  big headline                   │
        │ bar chart (inline SVG): you vs fair   │
        │ 1-2-3 steps                           │
        │ [🔊 Read aloud] [📞 Talk to a person] │
        │ [Complaint / next step]               │
        └───────────────────────────────────────┘
 Help bar on every page: 🔊 reads the page aloud (speechSynthesis) · 📞 tel:AGENT_PHONE
```
UI rules: ≥ 20 px body text, ≥ 48 px tap targets, high contrast, one decision per screen, icons + words, English, inline SVG charts (no chart library), page weight < 50 KB, service worker caches the shell + last 5 verdicts for offline viewing.

## 5. Voice (Twilio) flow
```
POST /voice/incoming   <Gather input=speech hints="sell, seed, fertiliser, pest">
                        "Say SELL, SEED or PEST. Say AGENT to talk to a person."
POST /voice/menu       intent from SpeechResult → module (or <Dial AGENT_PHONE>)
                        <Gather speech> module-specific prompt, e.g.
                        "Tell me your crop, district and the price the trader offered."
POST /voice/answer?m=sell
                        Gemini extracts fields from free speech (structured output)
                        → same advisor.Assess() as the web → <Say>Verdict.Speech</Say>
                        <Gather> "Say AGENT to talk to a person, or hang up."
POST /voice/agent       <Say>"Connecting you"</Say><Dial>AGENT_PHONE</Dial>
```
Every voice handler: validates `X-Twilio-Signature` (HMAC-SHA1 over the public URL + sorted POST params, base URL from `PUBLIC_URL`). Gemini call capped at ~8 s, because Twilio waits about 15 s for a webhook. On timeout, speak the rule verdict. `language="en-IN"`.

## 6. Backend system

```
cmd/server/main.go          config → store → ai → advisors → router → http.Server (timeouts)
internal/config             env vars (GEMINI_API_KEY, GEMINI_MODEL, PORT, PUBLIC_URL, AGENT_PHONE, TWILIO_AUTH_TOKEN)
internal/store              data/*.json (embed), typed loaders, lookups
internal/ai                 Client interface { Decide(ctx, prompt, schema) (Verdict, error) }; gemini.go; fake for tests; TTL cache
internal/advisor            Advisor interface, FarmerContext, Verdict, shared prompt frame
internal/advisor/sellsmart  rules.go, rules_test.go, advisor.go (prompt + fallback)
internal/advisor/inputcheck same shape
internal/advisor/pestwatch  same shape (+ weather)
internal/weather            Open-Meteo client, 3 s timeout, 1 h in-memory cache
internal/web                handlers, templates/*.html (embed), static/ (css, app.js, sw.js), middleware
internal/voice              handlers, twiml.go (encoding/xml), signature.go (+ test)
Dockerfile                  multi-stage → distroless static, non-root
```

```go
type Advisor interface {
    Name() string                                   // "sell", "inputs", "pests"
    Assess(ctx context.Context, fc FarmerContext, in url.Values) (Verdict, error)
}
```

**Cross-cutting**
- **Security:** `http.MaxBytesReader` (64 KB; photo 2 MB), field allow-lists + range checks, `html/template` auto-escaping, CSP / X-Content-Type-Options / Referrer-Policy headers, Twilio signature, no PII stored, secrets only from env, internal errors logged (`slog`) and never shown to users.
- **Efficiency:** data and templates parsed once; one `genai.Client`; weather cache 1 h (Pest Watch); no AI cache unless time is left; server timeouts (read 10 s, write 20 s); no JS framework.
- **Testing:** table tests for every `rules.go`; `httptest` for handlers with `ai.Fake`; Twilio signature test vector; `go test ./...` in CI-like `/presubmit`.
- **Deploy:** Render (Docker), `PORT` from env, `/healthz`.

## 7. Build order (11:45 → 13:00, then 13:00–14:00 deploy/iterate only)
| Time | Work |
|---|---|
| 11:45–12:05 | Skeleton: config, store + seed JSON, ai client + fake, Advisor/Verdict, web layout, home, profile, result template, Dockerfile → **first Render deploy** |
| 12:05–12:35 | 3 modules in parallel (same shape): rules + tests, prompt, form page |
| 12:35–12:50 | Voice: incoming / menu / answer / agent + signature, connect Twilio number to `PUBLIC_URL/voice/incoming` |
| 12:50–13:00 | Help bar TTS, service worker, README sections, `/presubmit` |

## 8. Amendments after independent review (11:45)
Adopted:
1. **Priority order, not equal scope:** **SellSmart is built first and deepest** (it's the flagship). Then Input Check, then Pest Watch. **Cut rule:** if SellSmart isn't done by 12:30, Pest Watch is cut. Pest Watch photo upload is a stretch goal; symptom picker + weather is the core. (The reviewer suggested a single module; the user chose three, so we keep them and order them by priority instead.)
2. **Voice simplified:** intent from **keywords** in SpeechResult (sell/seed/fertiliser/pest/agent), no Gemini for routing. Gemini is used only to extract fields in `/voice/answer`. `PUBLIC_URL` must exactly match the Twilio webhook URL (signature). Hit `/healthz` before any call demo (Render cold start ≈ 50 s > Twilio's ~15 s).
3. **Real offline help:** the SellSmart rule data (MSP, moisture rule) is served as `/static/rules.json`, cached by the service worker (`/sw.js` at root scope). If the POST fails offline, `app.js` computes the rule verdict locally and shows it, marked "offline estimate".
4. **Profile in a cookie** instead of localStorage/hidden fields (above).
5. **Rules own the numbers:** after parsing Gemini's JSON, `Level` and `Facts` are always overwritten with the rule values. Gemini writes the recommendation `Headline`, `Steps` and `Speech`, chosen among rule-computed options. Gemini timeout is `context.WithTimeout` **6 s**. Model comes from `GEMINI_MODEL` (default `gemini-2.5-flash`, verified against the key at build).
6. **No AI cache** (cut). The weather cache stays (one map).
7. **Typed inputs:** each module has `type Input struct{...}` + `ParseInput(url.Values) (Input, error)` with validation. The shared `Advisor` interface is only `Name()` + `Handle(ctx, FarmerContext, url.Values) (Verdict, error)`, which parses then calls a typed `Assess`.
8. **README skeleton at 12:05** (vertical, approach & logic, how it works, assumptions). **LinkedIn post at 13:45.**
9. Every seed row has `Source` and `AsOf`. All prices are listed as assumptions in the README.
10. Skeleton must have `<html lang="en">`, labels and visible focus. Dockerfile: `CGO_ENABLED=0`, Go 1.27 builder image, bind `0.0.0.0:$PORT`.

Revised build order:
| Time | Work |
|---|---|
| 11:50–12:05 | Skeleton + Dockerfile + **CI workflow** + store/verdict tests + **first Render deploy** |
| 12:05–12:10 | README skeleton |
| 12:10–12:30 | **SellSmart** deep (rules + **tests incl. context_test** + prompt + page + offline fallback) |
| 12:30–12:45 | Input Check, then Pest Watch (in parallel if possible) |
| 12:45–12:55 | Voice (4 handlers + signature) |
| 12:55–13:00 | Help bar TTS, `/presubmit` → submission #1 right after 13:00 |
| 13:00–13:45 | Deploy, grader feedback, fixes; **13:45 LinkedIn post**; submission #2 only if clearly better |

## 9. Testing strategy (written with each module, never "later")
Every package with logic ships its `_test.go` in the same commit. `go test ./...` and `go vet ./...` run in **GitHub Actions** on every push (`.github/workflows/ci.yml`), with the badge in the README.

| Package | Test file | What it proves |
|---|---|---|
| `store` | `store_test.go` | Embedded seed JSON loads; every row has `Source`/`AsOf`; every crop/district referenced exists (data integrity) |
| `advisor/sellsmart` | `rules_test.go` (table) | Offer below MSP → RED with correct ₹ gap; at/above → GREEN; moisture deduction above the allowed rate flagged with ₹ loss; PACS window open/closed by month |
| `advisor/sellsmart` | `context_test.go` | **Same offer, different context → different decision** (north vs south zone storage risk; PACS open in Dec vs closed in Jun). This is the "decisions based on user context" proof |
| `advisor/inputcheck` | `rules_test.go` | Price > MRP → overcharge ₹; price far below MRP → fake risk; red-flag weights sum to the right level |
| `advisor/pestwatch` | `rules_test.go` | Symptoms + crop + stage → expected pest; humid weather raises risk level; no match → AMBER "ask an expert" |
| `advisor` (shared) | `verdict_test.go` | AI output is **overridden by rule Level/Facts** (LLM can't change numbers); malformed AI JSON → rule fallback; AI timeout → fallback with `Source="rules"` |
| `advisor/*` | `ParseInput` cases | Missing/negative/huge/non-numeric inputs rejected with a friendly error |
| `ai` | `fake.go` | Deterministic fake client used by all tests (no network, no key) |
| `weather` | `weather_test.go` | `httptest` fake Open-Meteo: parse OK, timeout → no weather, cache hit |
| `web` | `handlers_test.go` | `httptest`: home 200, each form POST → result page with verdict, bad input → 400 page, security headers present, body size limit enforced |
| `voice` | `signature_test.go` | Known Twilio signature vector validates; tampered param fails → 403 |
| `voice` | `twiml_test.go` | Menu keywords route correctly ("agent" → `<Dial>`); answer TwiML is valid XML with `<Say>` |

Conventions: table-driven, `t.Run` names that read as specs ("offer_below_msp_is_red"), no network in tests, no sleeps.

## 10. Quality bar (maps to the official evaluation criteria)
| Criterion | How this design meets it |
|---|---|
| Code quality | One package per concern, identical module shape (input → rules → AI → verdict), typed inputs, small functions, `gofmt`/`go vet` clean, wrapped errors, package docs |
| Problem alignment | One module per brief stage (Sourcing/Growing/Selling); README maps each brief line (basic phones, patchy internet, English, cheaper/faster/healthier/more profitable) to a feature; context-driven decisions |
| Security | Twilio signature, body limits, input validation, template escaping, security headers, env secrets, no PII stored, distroless non-root image |
| Efficiency | Single static binary, embedded data parsed once, one shared AI client, timeouts, weather cache, < 50 KB pages, no frameworks |
| Testing | Section 9 + CI on every push |
| Accessibility | `lang`, labels, ≥ 48 px targets, contrast, visible focus, `aria-live` results, chart `<title>`/`<desc>`, read-aloud, works without JS, human agent option |
