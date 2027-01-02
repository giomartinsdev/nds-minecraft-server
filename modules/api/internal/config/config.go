// Package config reads configuration from the environment. No config file: the
// contract with the deploy is env, like the rest of the repo.
package config

import (
	"fmt"
	"os"
	"strconv"
)

// Config is what the process needs to come up.
type Config struct {
	// DatabaseURL points at the Postgres this service manages (DDL + seed).
	DatabaseURL string
	// HTTPAddr is the listen address (":8099" in the container).
	HTTPAddr string
	// APIKey is the secret shared with the plugin. Mandatory: starting without
	// it would leave the API serving menus to anyone who finds the host.
	APIKey string
	// MetricsAddr is the listen address of the Prometheus endpoint. On a port
	// SEPARATE from HTTPAddr because the Ingress publishes `path: /` for the app
	// port — `/metrics` there would be on the public internet.
	MetricsAddr string
	// RedisURL is the optional cache. Empty means "no cache": the wallet
	// aggregate reads Postgres directly, which the sidebar can afford.
	RedisURL string
	// DevSeedBalance pins every existing wallet to this balance ONCE, on boot.
	// It exists for the dev environment only and must stay empty in production.
	DevSeedBalance int64

	// Craude assistant: the AI gateway (OpenAI-compatible) and the read-only
	// EnxadaHost panel client. All of these are optional; when the key/token is
	// missing the `/v1/craude/ask` route stays disabled and the rest of the API
	// boots normally.
	AIURL            string
	AIKey            string
	AIModel          string
	AIMaxTokens      int
	AITimeoutSeconds int
	PanelURL         string
	PanelToken       string
	CraudeTTLSeconds int

	// Web portal. PORTAL_DEV_LOGIN opens the synthetic admin + real player
	// picker used only in dev deployments; it must stay false in production.
	PortalDevLogin       bool
	PortalPublicURL      string
	PortalJavaAddress    string
	PortalBedrockAddress string
	PortalServerName     string
}

// Load validates the environment. Failing on boot is better than starting half
// configured — the pod enters CrashLoop and the error shows in the log, instead of
// a silent 500 three days later.
func Load() (Config, error) {
	cfg := Config{
		DatabaseURL: os.Getenv("DATABASE_URL"),
		HTTPAddr:    envOr("HTTP_ADDR", ":8099"),
		APIKey:      os.Getenv("API_KEY"),
		// `:9090` and not `""`: the endpoint is on by default because an API
		// without a metric is a blind spot, and the port is ClusterIP-only.
		MetricsAddr: envOr("METRICS_ADDR", ":9090"),
		// Optional on purpose: see Config.RedisURL. The key is named like the rest
		// of the compose files so the ops reading the manifest already know it.
		RedisURL:   os.Getenv("REDIS_URL"),
		AIURL:      envOr("AI_URL", "https://ai.giomartins.dev"),
		AIKey:      os.Getenv("AI_KEY"),
		AIModel:    envOr("AI_MODEL", "combo-deepseek"),
		PanelURL:   os.Getenv("PANEL_URL"),
		PanelToken: os.Getenv("PANEL_TOKEN"),

		PortalPublicURL:      envOr("PORTAL_PUBLIC_URL", "https://minecraft-api-dev.giomartins.dev"),
		PortalJavaAddress:    envOr("PORTAL_JAVA_ADDRESS", "190.115.198.238:10073"),
		PortalBedrockAddress: envOr("PORTAL_BEDROCK_ADDRESS", "190.115.198.238:10074"),
		PortalServerName:     envOr("PORTAL_SERVER_NAME", "Nascer do Sol"),
	}
	if raw := os.Getenv("PORTAL_DEV_LOGIN"); raw != "" {
		enabled, err := strconv.ParseBool(raw)
		if err != nil {
			return Config{}, fmt.Errorf("PORTAL_DEV_LOGIN inválido: %q", raw)
		}
		cfg.PortalDevLogin = enabled
	}
	if raw := os.Getenv("DEV_SEED_BALANCE"); raw != "" {
		amount, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || amount < 0 {
			return Config{}, fmt.Errorf("DEV_SEED_BALANCE inválido: %q", raw)
		}
		cfg.DevSeedBalance = amount
	}
	var err error
	if cfg.AIMaxTokens, err = positiveEnvInt("AI_MAX_TOKENS", 600); err != nil {
		return Config{}, err
	}
	if cfg.AITimeoutSeconds, err = positiveEnvInt("AI_TIMEOUT_SECONDS", 75); err != nil {
		return Config{}, err
	}
	if cfg.CraudeTTLSeconds, err = positiveEnvInt("CRAUDE_SNAPSHOT_TTL_SECONDS", 600); err != nil {
		return Config{}, err
	}
	if cfg.DatabaseURL == "" {
		return Config{}, fmt.Errorf("DATABASE_URL é obrigatório (ex.: postgres://user:pass@host:5432/db)")
	}
	if cfg.APIKey == "" {
		return Config{}, fmt.Errorf("API_KEY é obrigatório (o mesmo valor do plugin)")
	}
	return cfg, nil
}

func envOr(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func positiveEnvInt(key string, fallback int) (int, error) {
	raw := os.Getenv(key)
	if raw == "" {
		return fallback, nil
	}
	value, err := strconv.Atoi(raw)
	if err != nil || value <= 0 {
		return 0, fmt.Errorf("%s inválido: %q", key, raw)
	}
	return value, nil
}
