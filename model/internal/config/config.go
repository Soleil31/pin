// Package config reads environment variables into a typed Config struct.
// The slim bot intentionally exposes a tiny surface compared to the prod bot.
package config

import (
	"fmt"
	"os"
	"strings"
)

// Config is the full set of environment-driven settings for the slim bot.
type Config struct {
	// HTTP
	HTTPHost string
	HTTPPort string

	// PostgreSQL
	PGDSN string

	// Telegram
	BotToken    string
	BotUsername string

	// Pinterest OAuth 2.0 + API v5
	PinterestClientID     string
	PinterestClientSecret string
	PinterestRedirectURL  string
	PinterestScope        string

	// Gemini
	GeminiAPIKey   string
	GeminiProxyURL string

	// KIE nanobanana
	NanobananaURL   string
	NanobananaToken string
	KieCallbackURL  string
}

// Load reads environment variables and returns a Config or an error listing
// any missing required keys.
func Load() (*Config, error) {
	c := &Config{
		HTTPHost:              env("HTTP_HOST", "0.0.0.0"),
		HTTPPort:              env("HTTP_PORT", "8000"),
		PGDSN:                 os.Getenv("PG_DSN"),
		BotToken:              os.Getenv("BOT_TOKEN"),
		BotUsername:           os.Getenv("BOT_USERNAME"),
		PinterestClientID:     os.Getenv("PINTEREST_CLIENT_ID"),
		PinterestClientSecret: os.Getenv("PINTEREST_CLIENT_SECRET"),
		PinterestRedirectURL:  os.Getenv("PINTEREST_REDIRECT_URL"),
		PinterestScope:        env("PINTEREST_SCOPE", "boards:read,boards:write,pins:read,pins:write,user_accounts:read"),
		GeminiAPIKey:          os.Getenv("GEMINI_API_KEY"),
		GeminiProxyURL:        os.Getenv("GEMINI_PROXY_URL"),
		NanobananaURL:         env("NANOBANANA_URL", "https://api.kie.ai/api/v1/jobs/createTask"),
		NanobananaToken:       os.Getenv("NANOBANANA_TOKEN"),
		KieCallbackURL:        os.Getenv("KIE_CALLBACK_URL"),
	}

	var missing []string
	for k, v := range map[string]string{
		"PG_DSN":                  c.PGDSN,
		"BOT_TOKEN":               c.BotToken,
		"PINTEREST_CLIENT_ID":     c.PinterestClientID,
		"PINTEREST_CLIENT_SECRET": c.PinterestClientSecret,
		"PINTEREST_REDIRECT_URL":  c.PinterestRedirectURL,
		"GEMINI_API_KEY":          c.GeminiAPIKey,
		"NANOBANANA_TOKEN":        c.NanobananaToken,
	} {
		if strings.TrimSpace(v) == "" {
			missing = append(missing, k)
		}
	}
	if len(missing) > 0 {
		return nil, fmt.Errorf("config: missing required env vars: %s", strings.Join(missing, ", "))
	}
	return c, nil
}

func env(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
