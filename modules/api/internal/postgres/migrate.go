// Package postgres owns the schema and the seed of the menu database.
//
// The service is the owner of its tables: DDL and seed are embedded in the
// binary and applied on boot. Every statement is idempotent (`IF NOT EXISTS`,
// `ON CONFLICT`), so two replicas starting together do not fight.
//
// Idempotent does NOT mean "never changes anything". Rows the seed OWNS — the
// home's buttons, the Back/Close of every screen, the profile categories — are
// DELETE-first and re-inserted, because a layout change (the 54-slot migration
// moved "Fechar" from 26 to 53) cannot be expressed as `ON CONFLICT DO NOTHING`:
// that would report success while the database kept the old geometry. The price
// is that a manual edit to THOSE rows is undone at the next restart; anything the
// admin added elsewhere survives, which is why the deletes name keys and not
// slots.
package postgres

import (
	"context"
	_ "embed"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/domain/hearts"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/domain/pets"
)

//go:embed schema.sql
var schema string

//go:embed seed.sql
var seed string

// Migrate applies the schema, the seed, and the module defaults.
//
// There is no separate migration file on purpose: the service is not productive
// yet, so the database is recreated from this pair instead of being patched.
// Once it is live, versioned migrations start from the schema below.
func Migrate(ctx context.Context, pool *pgxpool.Pool) error {
	if err := Schema(ctx, pool); err != nil {
		return err
	}
	return Seed(ctx, pool)
}

// Schema applies only the DDL. The integration suite calls it once per run:
// the schema is idempotent, but re-applying 800+ lines of CREATE/ALTER before
// every one of the ~600 scenarios was the single largest cost of `go test`.
func Schema(ctx context.Context, pool *pgxpool.Pool) error {
	if _, err := pool.Exec(ctx, schema); err != nil {
		return fmt.Errorf("apply schema: %w", err)
	}
	return nil
}

// Seed applies only the rows (and the module defaults). The test harness
// truncates the tables and calls this between scenarios; the DDL was already
// applied by {@link Schema}.
func Seed(ctx context.Context, pool *pgxpool.Pool) error {
	if _, err := pool.Exec(ctx, seed); err != nil {
		return fmt.Errorf("apply seed: %w", err)
	}
	// The DEFAULT of a module whose feature is not released yet. `DO NOTHING`
	// and not an upsert: this is a new-database default, not the admin's state —
	// turning the module on in the panel must survive every restart.
	if _, err := pool.Exec(ctx, hearts.SeedFlag); err != nil {
		return fmt.Errorf("seed the hearts flag: %w", err)
	}
	if _, err := pool.Exec(ctx, pets.SeedFlag); err != nil {
		return fmt.Errorf("seed the pets flag: %w", err)
	}
	return nil
}
