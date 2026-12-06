# Kisan Saathi: a fair deal at every stage (Completely developed by ai, Only planning and structure was determined by me)

![ci](https://github.com/Vishal-Sony/kisan-saathi-bihar/actions/workflows/ci.yml/badge.svg)

**Live app:** https://kisan-saathi-bihar.onrender.com · **Phone:** tap *Call me for free* in the app and the assistant calls you

Every season, a farmer in Bihar makes hundreds of decisions with incomplete information: what to buy, what's wrong with the crop, who to sell to, and at what price. Kisan Saathi is an AI assistant that gives the farmer the **fair reference point** for each decision, works it out from **their own context**, and turns it into a short plan they can act on today. It runs on basic smartphones and patchy internet, reads its advice aloud, calls farmers who have no data or balance, and connects to a human whenever they ask.

## Two ways to use it: Lite and Pro
- **Ask Saathi (home page, `/`) is the main app, built for easy use.** It has two big buttons, *Call me for free* and *Talk to a person*, and one chat box that takes text or voice. A farmer never needs to find a menu: they say what they need, and the assistant runs the right check, remembers their farm and explains the answer.
- **The dashboard (`/dashboard`) is the detailed view** for farmers, family members or helpers who want everything at once: charts, the PACS calendar, pest risk, input needs and history. Trading apps such as Binance do the same with a simple *Lite* mode and a full *Pro* mode. Both views run on the same rules, data and AI.

## Chosen Vertical
**AgriTech Bihar: Empowering Farmers Through Technology.**

**Persona:** a smallholder farmer in Bihar. About 91% of holdings are under one hectare. The farmer has a basic smartphone (or only a keypad phone), patchy internet in the field, and no money to waste.

We cover the crop cycle **from seed to sale**, with one module per stage of the brief:

| Stage (brief) | Module | Decision it makes | Malpractice it fights |
|---|---|---|---|
| **Sourcing**: buying seeds and inputs | **Buy genuine inputs** (`/inputs`) | Is this seed/fertiliser/pesticide genuine, fairly priced, and the right quantity? | Urea black-marketed at ~2× MRP, forced bundling, fake/spurious inputs |
| **Growing**: pests and disease | **Protect your crop** (`/pests`) | What is attacking the crop, is it worth acting, and what's the cheapest safe fix given today's weather? | Wasted money on the wrong pesticide; fall armyworm losses in maize |
| **Selling**: fair pricing, sales | **Sell at a fair price** (`/sell`) | Sell to this trader now, store, or sell to the PACS at MSP? Is the moisture weight cut fair? | Village traders paying ₹350–450/qtl below MSP; excess moisture deductions |

The goals from the brief are **cheaper** (no overpaying for inputs, no needless pesticide), **faster** (an answer in seconds, by voice too), **healthier** (catching pests early) and **more profitable** (MSP instead of distress sales).

## Approach and Logic
**1. Context first.** Each farmer has a profile: district (which gives the zone, flood-prone north or drought-prone south, and coordinates for weather), crop and acres. Every decision also uses the **current month** and, for pests, **live local weather**. The same question gets different answers in different contexts, and the tests prove it (`context_test`-style tests in every module):
- The same ₹2,000 paddy offer gives *"PACS buys at MSP now"* in December, *"store and sell to PACS next month"* in October, and *"try other buyers"* in June. Maize, which the PACS does not buy, gets different advice again.
- Six bags of urea is over-buying for 1 acre but fine for 4 acres, and a sowing-peak black-market warning appears only in Jun–Jul and Nov–Dec.
- The same pest symptoms are "watch closely" in dry weather but "act now, but spray after the rain" in humid, rainy weather. Yellow leaves point to aphids on wheat and to brown planthopper on paddy.

**2. Rules compute, AI explains.** Deterministic Go rules (`internal/advisor/*/rules.go`) compute every number and the decision level from reference data with sources. Gemini then receives the farmer's context, the facts and the rule decision, and writes a plain-English headline, up to 3 action steps and a short spoken version. **The AI can only change words.** Levels and numbers are always taken from the rules (`advisor.Refiner`, tested), so a farmer never sees an invented price.

**3. Always an answer.** If Gemini is slow (6 s timeout), down, or returns bad JSON, the farmer gets the rule-based verdict. If the weather service is down, pest advice still works. With no network at all, the cached app estimates SellSmart on the phone itself.

**4. One simple page first.** The home page is deliberately simple: two big buttons (*Call me for free* and *Talk to a person*) and a chat box that takes text or the microphone. The chat uses the **same language understanding as the phone line** (`internal/nlu`):
- "Sell 20 quintals paddy in Gaya, trader offers 1950" runs the real SellSmart advisor, saves the check to history, and remembers *Gaya, paddy* as the farmer's profile.
- General questions ("when does PACS buy wheat?") are answered by Gemini **only from our reference data**. Without AI, the chat explains what it can do.
- The detailed **dashboard** is one tap away.

**5. A dashboard and a memory.** The home screen is a dashboard for the farmer's own context: money protected so far, a chart comparing the government MSP with the typical trader price, a calendar of when the PACS buys their crop, today's pest risk from live district weather, and how many bags of urea and DAP their acres need at the legal price. Every check is saved to the farmer's **history** on the server, together with the money the advice protected, and the history page charts it.

**6. People and phones, not just screens.** Every heading, step and fact has its own *read aloud* button. It shows on hover on desktop and is always visible on phones, and it uses the phone's own speech engine, so it works offline. Every page also offers *Free call* and *Talk to a person*. On the phone channel they speak freely (Gemini turns speech into form fields, with a keyword fallback), hear the same advice as the web app, and say "agent" at any point to reach a human.

## How It Works
```
Browser (basic phone)        Phone call (any phone)
  server-rendered HTML         Twilio speech in/out, call-back
          │                              │
          ▼                              ▼
  internal/web  ──────────────  internal/voice
          │   same advisors, same verdicts   │
          ▼                                  ▼
  internal/advisor/{inputcheck, pestwatch, sellsmart}
     ParseInput → rules.Analyze (pure) → Verdict → Refiner (Gemini, rule fallback)
          │                │                         │
  internal/store     internal/weather          internal/ai
  embedded, validated   Open-Meteo, cached     Gemini client + fake for tests
  reference data        3 s timeout
```
- **Web:** pages are server-rendered with `html/template`, need no JavaScript, weigh under 50 KB, and use one design-token file (`static/tokens.css`). A small script adds read-aloud (the phone's own speech engine, which works offline) and a service worker for offline use.
- **Phone:** `/voice/*` Twilio webhooks. *Call me for free* places an outbound call (Indian mobile validation, per-number and per-visitor rate limits). Requests are verified by Twilio signature or by a secret key in the webhook URL.
- **AI safety:**
  - The AI never receives free text in module checks, only validated values.
  - Model output can only change words, never levels or numbers.
  - Chat answers are shown only if every price in them exists in our reference data, so injected or invented prices are dropped.
  - The farmer's message is passed to the model as data, not instructions.
  - The AI has no tools or actions, and all output is escaped.
- **Rate limits:** checks and chat are limited to 20 per minute per visitor, and call-backs to 1 per number and per visitor every 2 minutes.
- **Security:** strict CSP and security headers, 64 KB body limit, validation of every input, a cookie-only profile (no PII stored), secrets only from the environment, and a distroless non-root container.
- **Testing:** table-driven tests for every rule, context tests per module, handler tests with `httptest`, a fake AI and fake weather, and Twilio's published signature example. CI runs `gofmt`, `go vet` and `go test -race` on every push.

Full design: [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md).

## Assumptions
- **Prices are indicative seed data, not live feeds.** Every row has a source and date (`internal/store/data/seed.json`):
  - MSP 2025-26: paddy ₹2,369, maize ₹2,400, wheat ₹2,425 per quintal
  - Urea ₹266.50 per 45 kg bag (₹242 + neem coating + taxes); DAP ₹1,350 per 50 kg bag
  - Village trader price bands, set ₹350–450 below MSP per NCAER/press reports
- **Other figures are indicative too:** fertiliser doses per acre, storage-loss rates, moisture standards (FCI) and the deduction rate of 1 kg/qtl per extra point. PACS windows are paddy Nov–Feb and wheat Apr–Jun. Maize has no PACS procurement.
- **Pest guidance is general.** It is drawn from ICAR/state advisories. We name no chemical doses and always route chemical decisions to the local KVK.
- **The farmer knows their district and crop.** On calls, if the district is missed, we use Patna and say so.
- **The project is in English** as the brief requires; read-aloud uses an Indian English voice. Hindi and Bhojpuri are next.
- **History storage:** history is stored server-side per anonymous farmer ID (a random cookie, with no name or phone number), in a bounded JSON-lines file (`HISTORY_FILE`). Render's free disk is ephemeral, so history lasts until the next deploy there. Production would put the same `history.Store` interface on Postgres.
- **Voice input in the chat** uses the browser's built-in speech recognition (Chrome, Edge, Android). Browsers that block it, such as Brave, Safari and Firefox, show a clear message, and typing always works. Server-side transcription with Gemini is the next step, so voice works everywhere.
- **Telephony demo limits:** Twilio trial numbers can only call verified numbers. Production would use an Indian toll-free or missed-call number.

## Run locally
```sh
cp .env.example .env   # GEMINI_API_KEY optional: without it the app uses rule-based advice
scripts/dev.sh         # http://localhost:8090, rebuilds on save
```

## Test
```sh
go vet ./... && go test ./...
```
Tests use a fake AI client, fake weather and fake Twilio, so they need no keys or network.

## Credits
Heading font: [Patrick Hand](https://fonts.google.com/specimen/Patrick+Hand) (SIL Open Font License). Licensed MIT.
