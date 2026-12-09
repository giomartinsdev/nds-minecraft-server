// Package toggles is the admin panel's on/off switch for the other modules.
//
// ## Why a table and not a configmap
//
// A configmap needs a deploy pipeline to change; the point of this module is
// that NO deploy happens. The flag lives in Postgres, the kernel reads it on
// every render and every click, and the flip applies on the player's very next
// screen. The seed does not own these rows: they are the admin's state, like
// the wallets.
//
// ## What "off" means
//
// The kernel is the only chokepoint: a module's screens render with a notice
// instead of rows, and its clicks (actions, prompts, derived keys) answer a
// sentence instead of acting. Nothing is deleted — flipping back on restores
// everything, data intact.
package toggles

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Repo reads and flips the module flags.
type Repo struct {
	db *pgxpool.Pool
}

// NewRepo wires the pool.
func NewRepo(db *pgxpool.Pool) *Repo { return &Repo{db: db} }

// All returns every stored flag. Missing rows mean ON (a fresh database has no
// rows and every module starts enabled — the seed owns no rows here).
func (r *Repo) All(ctx context.Context) (map[string]bool, error) {
	rows, err := r.db.Query(ctx,
		`SELECT module, enabled FROM module_flags`)
	if err != nil {
		return nil, fmt.Errorf("module flags: %w", err)
	}
	defer rows.Close()

	out := map[string]bool{}
	for rows.Next() {
		var module string
		var on bool
		if err := rows.Scan(&module, &on); err != nil {
			return nil, fmt.Errorf("scan module_flags: %w", err)
		}
		out[module] = on
	}
	return out, rows.Err()
}

// Enabled reports one module. No row = on.
func (r *Repo) Enabled(ctx context.Context, module string) (bool, error) {
	var on bool
	err := r.db.QueryRow(ctx,
		`SELECT enabled FROM module_flags WHERE module = $1`, module).Scan(&on)
	if err != nil && !isNoRows(err) {
		return true, fmt.Errorf("module flag %s: %w", module, err)
	}
	if err != nil {
		return true, nil
	}
	return on, nil
}

// Set flips one module's flag. The upsert is the whole state: two admins
// clicking at once converge on the last write, which is the semantics a switch
// should have.
func (r *Repo) Set(ctx context.Context, module string, enabled bool) error {
	_, err := r.db.Exec(ctx, `
		INSERT INTO module_flags (module, enabled)
		VALUES ($1, $2)
		ON CONFLICT (module) DO UPDATE SET enabled = EXCLUDED.enabled,
		                              updated_at = now()`,
		module, enabled)
	if err != nil {
		return fmt.Errorf("set module flag %s: %w", module, err)
	}
	return nil
}

// isNoRows matches pgx's ErrNoRows the same way the shop repo does.
func isNoRows(err error) bool {
	return errors.Is(err, pgx.ErrNoRows)
}
