// Package config reads runtime settings from environment variables.
package config

import (
	"os"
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
}

// CallBackEnabled reports whether outbound call-backs can be placed.
func (c Config) CallBackEnabled() bool {
	return c.TwilioSID != "" && c.TwilioAuthToken != "" && c.TwilioNumber != "" && c.PublicURL != ""
}

// Load builds a Config from the environment, applying defaults.
func Load() Config {
	return Config{
		Port:            env("PORT", "8080"),
		GeminiAPIKey:    os.Getenv("GEMINI_API_KEY"),
		GeminiModel:     env("GEMINI_MODEL", DefaultModel),
		PublicURL:       strings.TrimRight(os.Getenv("PUBLIC_URL"), "/"),
		AgentPhone:      env("AGENT_PHONE", "+910000000000"),
		TwilioAuthToken: os.Getenv("TWILIO_AUTH_TOKEN"),
		TwilioSID:       os.Getenv("TWILIO_ACCOUNT_SID"),
		TwilioNumber:    os.Getenv("TWILIO_NUMBER"),
	}
}

func env(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}
