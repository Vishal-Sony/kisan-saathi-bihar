// Package config reads runtime settings from environment variables.
package config

import (
	"os"
	"path/filepath"
	"strings"
)

// DefaultModel is the Gemini model used when GEMINI_MODEL is unset.
const DefaultModel = "gemini-3.5-flash"

// Config holds every setting the server needs. Secrets come only from the environment.
type Config struct {
	Port            string
	GeminiAPIKey    string
	GeminiModel     string
	PublicURL       string // public base URL, used to verify Twilio signatures
	AgentPhone      string // human support number for "talk to a person"
	TwilioAuthToken string
	TwilioSID       string
	TwilioNumber    string
	// VoiceKeyFallback accepts the secret call key when Twilio's signature header is missing.
	// Needed on Render, where the header was observed not to arrive. Default on.
	VoiceKeyFallback bool
	// HistoryFile is where past checks are appended. Render's free disk is ephemeral,
	// so history lasts until the next deploy there; production would use a database.
	HistoryFile string
}

// CallBackEnabled reports whether outbound call-backs can be placed.
func (c Config) CallBackEnabled() bool {
	return c.TwilioSID != "" && c.TwilioAuthToken != "" && c.TwilioNumber != "" && c.PublicURL != ""
}

// Load builds a Config from the environment, applying defaults. Values are trimmed,
// because a stray space in a pasted secret silently breaks signature checks.
func Load() Config {
	return Config{
		Port:             env("PORT", "8080"),
		GeminiAPIKey:     env("GEMINI_API_KEY", ""),
		GeminiModel:      env("GEMINI_MODEL", DefaultModel),
		PublicURL:        strings.TrimRight(env("PUBLIC_URL", ""), "/"),
		AgentPhone:       env("AGENT_PHONE", "+910000000000"),
		TwilioAuthToken:  env("TWILIO_AUTH_TOKEN", ""),
		TwilioSID:        env("TWILIO_ACCOUNT_SID", ""),
		TwilioNumber:     env("TWILIO_NUMBER", ""),
		VoiceKeyFallback: env("VOICE_KEY_FALLBACK", "true") != "false",
		HistoryFile:      env("HISTORY_FILE", filepath.Join(os.TempDir(), "kisan-saathi-history.jsonl")),
	}
}

func env(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}
