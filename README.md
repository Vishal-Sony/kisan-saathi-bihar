# Kisan Saathi: a fair deal at every stage

![ci](https://github.com/Vishal-Sony/kisan-saathi-bihar/actions/workflows/ci.yml/badge.svg)

**Live app:** https://kisan-saathi-bihar.onrender.com · **Phone line:** _set up in P4_

Every season, a farmer in Bihar makes hundreds of decisions with incomplete information: what to buy, when to act, who to sell to, and at what price. Kisan Saathi is an AI assistant that gives the farmer the **fair reference point** for each decision, from **their own context**, and turns it into a short plan they can act on today. It works on basic smartphones and patchy internet, reads its advice aloud, and connects to a human whenever the farmer asks.

## Chosen Vertical
**AgriTech Bihar: Empowering Farmers Through Technology.** Persona: a smallholder farmer in Bihar (≈91% of holdings are under 1 hectare) with a basic smartphone, patchy internet, and little time or money to waste. We cover the crop cycle **from seed to sale**, with one module per stage:

| Stage (brief) | Module | Decision it makes |
|---|---|---|
| Sourcing | Input Check | Is this seed/fertiliser/pesticide genuine, and is the price legal? |
| Growing | Pest Watch | What is attacking my crop, is it worth acting, and what is the cheapest fix? |
| Selling | SellSmart | Sell to this trader now, store, or sell to the PACS at MSP? |

## Approach and Logic
_To be completed with the modules._ Core idea: **rules first, AI second.** Deterministic Go rules compute the facts from our reference data (for example, the gap between a trader's offer and the MSP). Gemini then makes and explains the decision using the farmer's context. The AI may only write the words. Levels and numbers always come from the rules, so the advice can't contain invented prices. If the AI or the network fails, the farmer still gets the rule-based answer.

## How It Works
See [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) for diagrams of the system, data model, web flow and phone flow.

## Assumptions
- Prices (MSP, trader price bands, input MRPs) are **indicative seed data** with a source and date on every row (`internal/store/data/seed.json`). They are not live feeds.
- _More to be added as modules land._

## Run locally
```sh
cp .env.example .env   # add GEMINI_API_KEY (optional: without it the app uses rule-based advice)
set -a; . ./.env; set +a
go run ./cmd/server    # http://localhost:8080
```

## Test
```sh
go vet ./... && go test ./...
```
Tests use a fake AI client, so they need no key or network.

## Credits
Heading font: [Patrick Hand](https://fonts.google.com/specimen/Patrick+Hand) (SIL Open Font License). Licensed MIT.
