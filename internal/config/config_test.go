package config

import "testing"

func TestLoadTrimsAndDefaults(t *testing.T) {
	t.Setenv("TWILIO_AUTH_TOKEN", "  secret\n")
	t.Setenv("PUBLIC_URL", " https://example.test/ ")
	t.Setenv("PORT", "")
	t.Setenv("GEMINI_MODEL", "")
	t.Setenv("TWILIO_ACCOUNT_SID", "") // isolate from a developer's .env
	t.Setenv("TWILIO_NUMBER", "")
	c := Load()
	if c.TwilioAuthToken != "secret" || c.PublicURL != "https://example.test" || c.Port != "8080" || c.GeminiModel != DefaultModel {
		t.Fatalf("got %+v", c)
	}
	if !c.VoiceKeyFallback {
		t.Fatal("key fallback is on by default")
	}
	t.Setenv("VOICE_KEY_FALLBACK", "false")
	if Load().VoiceKeyFallback {
		t.Fatal("VOICE_KEY_FALLBACK=false turns it off")
	}
	if c.CallBackEnabled() {
		t.Fatal("call-back needs SID and number too")
	}
}
