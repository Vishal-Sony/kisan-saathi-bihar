package web

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/Vishal-Sony/kisan-saathi-bihar/internal/advisor"
	"github.com/Vishal-Sony/kisan-saathi-bihar/internal/advisor/sellsmart"
	"github.com/Vishal-Sony/kisan-saathi-bihar/internal/ai"
	"github.com/Vishal-Sony/kisan-saathi-bihar/internal/history"
	"github.com/Vishal-Sony/kisan-saathi-bihar/internal/store"
)

func chatServer(t *testing.T, client ai.Client) http.Handler {
	t.Helper()
	st, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	hist, _ := history.Open("")
	s, err := NewServer(Options{Store: st, Log: slog.New(slog.NewTextHandler(io.Discard, nil)), AgentPhone: "+910000000000",
		History: hist, AI: client, Now: func() time.Time { return time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC) },
		Advisors: []advisor.Advisor{sellsmart.New(st, advisor.Refiner{})}})
	if err != nil {
		t.Fatal(err)
	}
	return s.Handler()
}

func ask(t *testing.T, h http.Handler, msg string, cookies ...*http.Cookie) (chatReply, *httptest.ResponseRecorder) {
	t.Helper()
	req := httptest.NewRequest("POST", "/chat", strings.NewReader(url.Values{"message": {msg}}.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	for _, c := range cookies {
		req.AddCookie(c)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	var r chatReply
	_ = json.Unmarshal(rec.Body.Bytes(), &r)
	return r, rec
}

func TestChatHomePage(t *testing.T) {
	body := do(chatServer(t, nil), "GET", "/", "").Body.String()
	for _, want := range []string{"Call me for free", "Talk to a person", `id="chat-form"`, `id="mic-btn"`} {
		if !strings.Contains(body, want) {
			t.Errorf("home missing %q", want)
		}
	}
}

func TestChatRunsTheRealAdvisorAndUpdatesProfile(t *testing.T) {
	h := chatServer(t, nil) // no AI: keyword understanding only
	r, rec := ask(t, h, "I want to sell 20 quintals paddy in Gaya, trader offers 1950")
	if rec.Code != 200 || !strings.Contains(r.Reply, "PACS buys at MSP now") || r.Saved != "₹8,380" || r.Level != "bad" {
		t.Fatalf("got %+v", r)
	}
	if r.Profile != "Gaya · Paddy (rice)" {
		t.Fatalf("district and crop from the message should become the profile, got %q", r.Profile)
	}
	var saved bool
	for _, c := range rec.Result().Cookies() {
		saved = saved || c.Name == profileCookie
	}
	if !saved {
		t.Fatal("profile cookie must be set")
	}
}

func TestChatAgentAndHelp(t *testing.T) {
	h := chatServer(t, nil)
	if r, _ := ask(t, h, "please connect me to a person"); !strings.HasPrefix(r.Link, "tel:") {
		t.Fatalf("agent: %+v", r)
	}
	if r, _ := ask(t, h, "what can you do?"); !strings.Contains(r.Reply, "I can check") {
		t.Fatalf("help without AI: %+v", r)
	}
}

func TestChatGeneralQuestionUsesOurData(t *testing.T) {
	fake := &ai.Fake{Response: `{"reply":"The MSP for wheat is 2,425 rupees per quintal."}`}
	r, _ := ask(t, chatServer(t, fake), "what is the msp of wheat")
	if !strings.Contains(r.Reply, "2,425") {
		t.Fatalf("got %+v", r)
	}
	if !strings.Contains(fake.LastPrompt, `"msp_per_quintal":2425`) || !strings.Contains(fake.LastPrompt, "PACS does not buy this crop") {
		t.Fatal("the AI must be given our reference data")
	}
}

func TestChatValidation(t *testing.T) {
	h := chatServer(t, nil)
	if _, rec := ask(t, h, ""); rec.Code != http.StatusBadRequest {
		t.Fatalf("empty: %d", rec.Code)
	}
	if _, rec := ask(t, h, strings.Repeat("a", maxChatChars+1)); rec.Code != http.StatusBadRequest {
		t.Fatalf("too long: %d", rec.Code)
	}
	// Without JavaScript the same endpoint renders the chat page with the answer.
	rec := do(h, "POST", "/chat", "message=connect+me+to+an+agent")
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "A person can help you") {
		t.Fatalf("html fallback: %d", rec.Code)
	}
}
