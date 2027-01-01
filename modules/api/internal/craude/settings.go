package craude

import (
	"context"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Setting is one game rule row from `ops.server_settings`.
type Setting struct {
	Key   string
	Value string
}

// SettingsLookup reads game rules from Postgres.
type SettingsLookup interface {
	Search(ctx context.Context, term string) ([]Setting, error)
}

// SettingsRepo is the read-only Postgres adapter for `ops.server_settings`.
type SettingsRepo struct {
	db *pgxpool.Pool
}

// NewSettingsRepo wires the pool.
func NewSettingsRepo(db *pgxpool.Pool) *SettingsRepo {
	return &SettingsRepo{db: db}
}

// Search finds settings whose key or value contains the term. Secrets are
// never returned even if some future row has a sensitive key.
func (r *SettingsRepo) Search(ctx context.Context, term string) ([]Setting, error) {
	term = strings.TrimSpace(term)
	if term == "" {
		return nil, nil
	}
	rows, err := r.db.Query(ctx,
		`SELECT key, value FROM ops.server_settings
		 WHERE key ILIKE '%' || $1 || '%' OR value ILIKE '%' || $1 || '%'
		 ORDER BY key LIMIT 50`, term)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Setting, 0, 16)
	for rows.Next() {
		var key, value string
		if err := rows.Scan(&key, &value); err != nil {
			return nil, err
		}
		lower := strings.ToLower(key)
		if strings.Contains(lower, "secret") || strings.Contains(lower, "token") ||
			strings.Contains(lower, "password") || strings.Contains(lower, "api-key") ||
			strings.Contains(lower, "apikey") || strings.Contains(lower, "credential") {
			continue
		}
		out = append(out, Setting{Key: key, Value: Redact(value)})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}
