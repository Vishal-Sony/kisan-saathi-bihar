package config

import "testing"

func TestLoadTrimsAndDefaults(t *testing.T) {
	t.Setenv("TWILIO_AUTH_TOKEN", "  secret\n")
	t.Setenv("PUBLIC_URL", " https://example.test/ ")
	t.Setenv("PORT", "")
	c := Load()
	if c.TwilioAuthToken != "secret" || c.PublicURL != "https://example.test" || c.Port != "8080" || c.GeminiModel != DefaultModel {
		t.Fatalf("got %+v", c)
	}
	if c.CallBackEnabled() {
		t.Fatal("call-back needs SID and number too")
	}
}
