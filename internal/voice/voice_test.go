package voice

import (
	"context"
	"crypto/hmac"
	"crypto/sha1"
	"encoding/base64"
	"encoding/xml"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/Vishal-Sony/kisan-saathi-bihar/internal/advisor"
	"github.com/Vishal-Sony/kisan-saathi-bihar/internal/store"
)

const (
	token  = "test-token"
	public = "https://example.test"
)

// Twilio's documented example request and signature.
func TestValidSignatureTwilioExample(t *testing.T) {
	form := url.Values{"CallSid": {"CA1234567890ABCDE"}, "Caller": {"+12349013030"}, "Digits": {"1234"}, "From": {"+12349013030"}, "To": {"+18005551212"}}
	if !validSignature("12345", "https://mycompany.com/myapp.php?foo=1&bar=2", form, "0/KCTR6DLpKmkAf8muzZqo1nDgQ=") {
		t.Fatal("Twilio's documented example must validate")
	}
	form.Set("Digits", "9999")
	if validSignature("12345", "https://mycompany.com/myapp.php?foo=1&bar=2", form, "0/KCTR6DLpKmkAf8muzZqo1nDgQ=") {
		t.Fatal("tampered params must not validate")
	}
	if validSignature("", "u", form, "x") {
		t.Fatal("missing token must never validate")
	}
}

// sign produces a Twilio-style signature so tests can make genuine requests.
func sign(path string, form url.Values) string {
	keys := make([]string, 0, len(form))
	for k := range form {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	s := public + path
	for _, k := range keys {
		s += k + form.Get(k)
	}
	mac := hmac.New(sha1.New, []byte(token))
	mac.Write([]byte(s))
	return base64.StdEncoding.EncodeToString(mac.Sum(nil))
}

type stubAdvisor struct{ got advisor.FarmerContext }

func (s *stubAdvisor) Meta() advisor.Meta { return advisor.Meta{Name: "sell"} }
func (s *stubAdvisor) Handle(_ context.Context, fc advisor.FarmerContext, f url.Values) (advisor.Verdict, error) {
	s.got = fc
	if f.Get("offer") == "0" {
		return advisor.Verdict{}, &advisor.InputError{Field: "offer", Msg: "Please say the price."}
	}
	return advisor.Verdict{Speech: "Do not sell at " + f.Get("offer") + " <now>."}, nil
}

func setup(t *testing.T) (http.Handler, *stubAdvisor) {
	t.Helper()
	st, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	stub := &stubAdvisor{}
	h := New(Options{Advisors: []advisor.Advisor{stub}, Store: st, AuthToken: token, PublicURL: public,
		AgentPhone: "+911234567890", Log: slog.New(slog.NewTextHandler(io.Discard, nil)), KeyFallback: true,
		Now: func() time.Time { return time.Date(2026, 12, 5, 0, 0, 0, 0, time.UTC) }})
	mux := http.NewServeMux()
	h.Register(mux)
	return mux, stub
}

func post(h http.Handler, path string, form url.Values, signed bool) *httptest.ResponseRecorder {
	req := httptest.NewRequest("POST", path, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if signed {
		req.Header.Set("X-Twilio-Signature", sign(path, form))
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestForgedRequestRejected(t *testing.T) {
	h, _ := setup(t)
	if rec := post(h, "/voice/incoming", url.Values{"CallSid": {"x"}}, false); rec.Code != http.StatusForbidden {
		t.Fatalf("want 403, got %d", rec.Code)
	}
}

func TestCallKey(t *testing.T) {
	h, _ := setup(t)
	key := callKey(token)
	if rec := post(h, "/voice/incoming?k="+key, url.Values{"CallSid": {"x"}}, false); rec.Code != 200 || !strings.Contains(rec.Body.String(), "k="+key) {
		t.Fatalf("valid key must be accepted and carried into next steps: %d %s", rec.Code, rec.Body.String())
	}
	if rec := post(h, "/voice/incoming?k=wrong", url.Values{"CallSid": {"x"}}, false); rec.Code != http.StatusForbidden {
		t.Fatalf("wrong key must be rejected: %d", rec.Code)
	}
	if callKey("") != "" {
		t.Fatal("no token, no key")
	}
}

func TestKeyCannotOverrideBadSignature(t *testing.T) {
	h, _ := setup(t)
	req := httptest.NewRequest("POST", "/voice/incoming?k="+callKey(token), strings.NewReader("CallSid=x"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("X-Twilio-Signature", "forged")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("a bad signature must be rejected even with the key, got %d", rec.Code)
	}
}

func TestKeyFallbackCanBeDisabled(t *testing.T) {
	st, _ := store.Load()
	h := New(Options{Store: st, AuthToken: token, PublicURL: public, Log: slog.New(slog.NewTextHandler(io.Discard, nil))})
	mux := http.NewServeMux()
	h.Register(mux)
	if rec := post(mux, "/voice/incoming?k="+callKey(token), url.Values{"CallSid": {"x"}}, false); rec.Code != http.StatusForbidden {
		t.Fatalf("with fallback off, only signatures are accepted; got %d", rec.Code)
	}
	if rec := post(mux, "/voice/incoming", url.Values{"CallSid": {"x"}}, true); rec.Code != 200 {
		t.Fatalf("signed request: %d", rec.Code)
	}
}

func TestMenuRouting(t *testing.T) {
	h, _ := setup(t)
	tests := []struct{ speech, want string }{
		{"I want to sell my paddy", `action="https://example.test/voice/answer?m=sell&amp;k=`},
		{"agent please", "<Dial>+911234567890</Dial>"},
		{"blah", "did not understand"},
	}
	for _, tt := range tests {
		t.Run(tt.speech, func(t *testing.T) {
			rec := post(h, "/voice/menu", url.Values{"SpeechResult": {tt.speech}}, true)
			if rec.Code != 200 || !strings.Contains(rec.Body.String(), tt.want) {
				t.Fatalf("got %d %s", rec.Code, rec.Body.String())
			}
		})
	}
}

func TestAnswerUsesSpeechAndContext(t *testing.T) {
	h, stub := setup(t)
	rec := post(h, "/voice/answer?m=sell", url.Values{"SpeechResult": {"maize Purnia 10 quintals trader offered 1800"}}, true)
	body := rec.Body.String()
	if !strings.Contains(body, "Do not sell at 1800 &lt;now&gt;.") {
		t.Fatalf("speech must be escaped and spoken: %s", body)
	}
	if stub.got.District != "Purnia" || stub.got.Zone != advisor.North || stub.got.Crop != "maize" || stub.got.Month != time.December {
		t.Fatalf("context from call: %+v", stub.got)
	}
	var resp struct{ XMLName xml.Name }
	if err := xml.Unmarshal(rec.Body.Bytes(), &resp); err != nil || resp.XMLName.Local != "Response" {
		t.Fatalf("invalid TwiML: %v", err)
	}
}

func TestAnswerReasksOnMissingInfo(t *testing.T) {
	h, _ := setup(t)
	body := post(h, "/voice/answer?m=sell", url.Values{"SpeechResult": {"paddy please"}}, true).Body.String()
	if !strings.Contains(body, "Please say the price.") || !strings.Contains(body, `action="https://example.test/voice/answer?m=sell&amp;k=`) {
		t.Fatalf("should re-ask for the missing price: %s", body)
	}
}

func TestGuess(t *testing.T) {
	e := guess("sell", "Paddy in Gaya, 20 quintals, the trader offered 1,950 rupees", []string{"Gaya", "Patna"})
	if e.District != "Gaya" || e.Crop != "paddy" || e.Quintals != 20 || e.Offer != 1950 {
		t.Fatalf("got %+v", e)
	}
	p := guess("pests", "maize leaves have holes and there is sawdust and small worms", nil)
	if strings.Join(p.Symptoms, ",") != "caterpillar,holes,sawdust" {
		t.Fatalf("symptoms %v", p.Symptoms)
	}
}

func TestIntent(t *testing.T) {
	for speech, want := range map[string]string{
		"mere pest main problem h": "pests", "I want to buy urea": "inputs", "sell my wheat": "sell",
		"connect me to a person": "agent", "hello": "",
	} {
		if got := intent(speech); got != want {
			t.Errorf("intent(%q) = %q, want %q", speech, got, want)
		}
	}
}

func TestAfterAnswer(t *testing.T) {
	h, _ := setup(t)
	tests := []struct{ speech, want string }{
		{"agent", "<Dial>+911234567890</Dial>"},
		{"menu", "/voice/incoming?k="},
		{"no thanks", "<Hangup>"},
	}
	for _, tt := range tests {
		t.Run(tt.speech, func(t *testing.T) {
			if body := post(h, "/voice/after", url.Values{"SpeechResult": {tt.speech}}, true).Body.String(); !strings.Contains(body, tt.want) {
				t.Fatalf("got %s", body)
			}
		})
	}
}

func TestAnswerEdgeCases(t *testing.T) {
	h, _ := setup(t)
	tests := []struct{ name, path, speech, want string }{
		{"unknown_module_restarts", "/voice/answer?m=weather", "anything", "/voice/incoming?k="},
		{"silence_reasks", "/voice/answer?m=sell", "", `action="https://example.test/voice/answer?m=sell&amp;k=`},
		{"agent_mid_question", "/voice/answer?m=sell", "please connect an agent", "<Dial>"},
		{"unknown_district_is_announced", "/voice/answer?m=sell", "paddy 20 quintals 1950", "I did not catch your district"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if body := post(h, tt.path, url.Values{"SpeechResult": {tt.speech}}, true).Body.String(); !strings.Contains(body, tt.want) {
				t.Fatalf("got %s", body)
			}
		})
	}
}

func TestAnswerAdvisorFailureGoesToAgent(t *testing.T) {
	st, _ := store.Load()
	h := New(Options{Advisors: []advisor.Advisor{failingAdvisor{}}, Store: st, AuthToken: token, PublicURL: public,
		AgentPhone: "+911234567890", Log: slog.New(slog.NewTextHandler(io.Discard, nil))})
	mux := http.NewServeMux()
	h.Register(mux)
	body := post(mux, "/voice/answer?m=sell", url.Values{"SpeechResult": {"paddy Gaya 20 1950"}}, true).Body.String()
	if !strings.Contains(body, "Connecting you to a person") || !strings.Contains(body, "<Dial>") {
		t.Fatalf("got %s", body)
	}
}

type failingAdvisor struct{}

func (failingAdvisor) Meta() advisor.Meta { return advisor.Meta{Name: "sell"} }
func (failingAdvisor) Handle(context.Context, advisor.FarmerContext, url.Values) (advisor.Verdict, error) {
	return advisor.Verdict{}, errors.New("store broken")
}

func TestUnderstandPrefersAIAndFallsBack(t *testing.T) {
	ai := &aiFake{resp: `{"district":"Purnia","crop":"maize","quintals":12,"offer":1750}`}
	c := understand(context.Background(), ai, "sell", "makka bechna hai", []string{"Purnia"}, nil)
	if c.District != "Purnia" || c.Form.Get("offer") != "1750" || c.Form.Get("quintals") != "12" {
		t.Fatalf("AI fields: %+v", c)
	}
	c = understand(context.Background(), &aiFake{resp: "not json"}, "sell", "paddy Gaya 20 quintals 1950", []string{"Gaya"}, nil)
	if c.District != "Gaya" || c.Form.Get("offer") != "1950" {
		t.Fatalf("keyword fallback: %+v", c)
	}
	inputs := understand(context.Background(), nil, "inputs", "urea 480 per bag 3 bags no bill", nil, nil)
	if inputs.Form.Get("product") != "urea" || inputs.Form.Get("bill") != "" || inputs.Form.Get("sealed") != "on" {
		t.Fatalf("inputs form: %v", inputs.Form)
	}
}

type aiFake struct{ resp string }

func (a *aiFake) GenerateJSON(context.Context, string, string, map[string]any) (string, error) {
	return a.resp, nil
}
