package ndscommon

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Repo is the `server_settings` reader/writer of the mount numbers.
type Repo struct {
	db *pgxpool.Pool
}

// NewRepo wires the pool.
func NewRepo(db *pgxpool.Pool) *Repo {
	return &Repo{db: db}
}

// Values reads every catalogue row in ONE query and resolves the missing ones
// to their defaults. The returned map uses the FULL keys (`ndscommon.<key>`),
// which is what the plugin consumes and what the endpoint serializes: the
// plugin does not need to know the prefix rule, only to apply what arrives.
func (r *Repo) Values(ctx context.Context) (map[string]string, error) {
	stored := make(map[string]string, len(catalog))
	rows, err := r.db.Query(ctx,
		`SELECT key, value FROM server_settings WHERE key LIKE $1`, Prefix+"%")
	if err != nil {
		return nil, fmt.Errorf("read ndscommon settings: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var key, value string
		if err := rows.Scan(&key, &value); err != nil {
			return nil, fmt.Errorf("scan ndscommon setting: %w", err)
		}
		stored[strings.TrimPrefix(key, Prefix)] = value
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate ndscommon settings: %w", err)
	}

	out := make(map[string]string, len(catalog))
	for _, entry := range catalog {
		out[Prefix+entry.Key] = resolve(entry, stored[entry.Key])
	}
	return out, nil
}

// Value reads one catalogue row, resolved to the default when absent or
// invalid. It reuses Values because the catalogue is small and the screen
// already pays that query once per render; a second SQL shape would be a second
// validation rule to keep in sync.
func (r *Repo) Value(ctx context.Context, key string) (string, bool, error) {
	entry, known := catalogByKey[key]
	if !known {
		return "", false, nil
	}
	values, err := r.Values(ctx)
	if err != nil {
		return "", true, err
	}
	return values[Prefix+entry.Key], true, nil
}

// Set validates and writes one row. The panel refuses BEFORE the write so the
// admin reads a sentence; a hand-edited database still goes through resolve()
// on the next read, so the two layers cannot disagree about a bad number.
func (r *Repo) Set(ctx context.Context, key, raw string) error {
	entry, known := catalogByKey[key]
	if !known {
		return ErrUnknownSetting
	}
	value, ok := parse(entry, raw)
	if !ok {
		return ErrOutOfRange
	}
	if _, err := r.db.Exec(ctx, `
		INSERT INTO server_settings (key, value)
		VALUES ($1, $2)
		ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value,
		                              updated_at = now()`,
		Prefix+entry.Key, value); err != nil {
		return fmt.Errorf("write ndscommon setting: %w", err)
	}
	return nil
}

// ErrUnknownSetting is a key the catalogue does not own. The screen only draws
// catalogue keys, so this is a hand-made click or an old menu.
var ErrUnknownSetting = errors.New("ndscommon setting not in catalogue")

// ErrOutOfRange is a number outside the entry's bounds or not a number at all.
var ErrOutOfRange = errors.New("ndscommon setting out of range")

// resolve applies the same rule as the plugin: parse, clamp, default. A stored
// `900.0` becomes `900` so the screen and the plugin show the same string.
func resolve(entry Setting, stored string) string {
	if value, ok := parse(entry, stored); ok {
		return value
	}
	return entry.Def
}

// parse canonicalizes a value, returning false when the raw text is not a
// number inside the entry's bounds.
func parse(entry Setting, raw string) (string, bool) {
	text := strings.TrimSpace(strings.ReplaceAll(raw, ",", "."))
	if text == "" {
		return "", false
	}
	value, err := strconv.ParseFloat(text, 64)
	if err != nil || value != value /* NaN */ || value < entry.Min || value > entry.Max {
		return "", false
	}
	if entry.Integer {
		return strconv.FormatInt(int64(value+0.5), 10), true
	}
	if value == float64(int64(value)) {
		return strconv.FormatInt(int64(value), 10), true
	}
	return strconv.FormatFloat(value, 'f', -1, 64), true
}

// display is what the admin reads in the lore: the value plus its unit, with
// the same rounding the plugin uses.
func display(entry Setting, value string) string {
	if entry.Unit == "" {
		return value
	}
	return value + entry.Unit
}

// number renders a bound (min/max) with the entry's own rounding, so the range
// in the prompt is written the same way as the value it accepts.
func number(entry Setting, value float64) string {
	if entry.Integer {
		return strconv.FormatInt(int64(value+0.5), 10)
	}
	if value == float64(int64(value)) {
		return strconv.FormatInt(int64(value), 10)
	}
	return strconv.FormatFloat(value, 'f', -1, 64)
}
