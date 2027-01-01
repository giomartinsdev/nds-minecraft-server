package domainconfig

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Repo reads and writes the catalogue rows in `ops.server_settings`.
type Repo struct {
	db *pgxpool.Pool
}

// NewRepo wires the pool.
func NewRepo(db *pgxpool.Pool) *Repo { return &Repo{db: db} }

// ErrUnknownSetting is a key the catalogue does not own.
var ErrUnknownSetting = errors.New("domain setting not in catalogue")

// ErrOutOfRange means the raw value failed the entry's type or bounds.
var ErrOutOfRange = errors.New("domain setting out of range")

// Resolve returns two maps keyed by full setting name:
//   - settings: every catalogue row resolved to its default when absent;
//   - overrides: only rows explicitly present and valid in the database.
//
// The resolved map is what API-native code and tests inspect. The overrides map
// lets Java plugins keep their local config/SQLite fallback for rows the admin
// never set, while still making an explicit panel edit win everywhere.
func (r *Repo) Resolve(ctx context.Context) (map[string]string, map[string]string, error) {
	keys := make([]string, len(catalog))
	for i, entry := range catalog {
		keys[i] = entry.Key
	}
	stored := make(map[string]string, len(catalog))
	rows, err := r.db.Query(ctx,
		`SELECT key, value FROM ops.server_settings WHERE key = ANY($1::text[])`, keys)
	if err != nil {
		return nil, nil, fmt.Errorf("read domain settings: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var key, value string
		if err := rows.Scan(&key, &value); err != nil {
			return nil, nil, fmt.Errorf("scan domain setting: %w", err)
		}
		stored[key] = strings.TrimSpace(value)
	}
	if err := rows.Err(); err != nil {
		return nil, nil, fmt.Errorf("iterate domain settings: %w", err)
	}

	settings := make(map[string]string, len(catalog))
	overrides := make(map[string]string)
	for _, entry := range catalog {
		if raw, present := stored[entry.Key]; present {
			if value, ok := canonical(entry, raw); ok {
				settings[entry.Key] = value
				overrides[entry.Key] = value
				continue
			}
		}
		settings[entry.Key] = entry.Def
	}
	return settings, overrides, nil
}

// Value returns the resolved value of one known key.
func (r *Repo) Value(ctx context.Context, key string) (string, bool, error) {
	if _, known := catalogByKey[key]; !known {
		return "", false, nil
	}
	settings, _, err := r.Resolve(ctx)
	if err != nil {
		return "", true, err
	}
	return settings[key], true, nil
}

// IntValue returns one integer setting already resolved. Unknown keys or
// invalid values fall back to the catalogue default.
func (r *Repo) IntValue(ctx context.Context, key string) (int64, error) {
	entry, known := catalogByKey[key]
	if !known {
		return 0, ErrUnknownSetting
	}
	var raw string
	err := r.db.QueryRow(ctx,
		`SELECT value FROM ops.server_settings WHERE key = $1`, key).Scan(&raw)
	if errors.Is(err, pgx.ErrNoRows) {
		return strconv.ParseInt(entry.Def, 10, 64)
	}
	if err != nil {
		return 0, fmt.Errorf("read domain setting %s: %w", key, err)
	}
	resolved := resolve(entry, raw)
	return strconv.ParseInt(resolved, 10, 64)
}

// Set validates and writes one row. The panel refuses before the write; a
// hand-edited database still goes through resolve on read.
func (r *Repo) Set(ctx context.Context, key, raw string) error {
	entry, known := catalogByKey[key]
	if !known {
		return ErrUnknownSetting
	}
	value, ok := canonical(entry, raw)
	if !ok {
		return ErrOutOfRange
	}
	if _, err := r.db.Exec(ctx, `
		INSERT INTO ops.server_settings (key, value)
		VALUES ($1, $2)
		ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value,
		                              updated_at = now()`, key, value); err != nil {
		return fmt.Errorf("write domain setting %s: %w", key, err)
	}
	return nil
}
