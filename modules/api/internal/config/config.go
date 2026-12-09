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
		RedisURL: os.Getenv("REDIS_URL"),
	}
	if raw := os.Getenv("DEV_SEED_BALANCE"); raw != "" {
		amount, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || amount < 0 {
			return Config{}, fmt.Errorf("DEV_SEED_BALANCE inválido: %q", raw)
		}
		cfg.DevSeedBalance = amount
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
