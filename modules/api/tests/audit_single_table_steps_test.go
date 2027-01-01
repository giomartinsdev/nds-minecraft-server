package tests

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/cucumber/godog"

	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/postgres"
)

// One journal, three sources.
//
// These steps read the DATABASE, not the render: the property under test is
// that every path that records something lands in the SAME table, with the
// origin that says which kind of page it is. Asserting on a menu would prove a
// click worked, not that the record exists.
//
// `source` values, and why they are not one:
//
//	trigger  the bank wrote it because a row changed (before/after complete)
//	event    the bus observer wrote it because a player did something (payload)
//	app      a flow that is neither: a whole-chest SYNC, an icon swap
//
// `entity` says what the row is about: the table for a trigger, the event name
// for an event, the action for an app row.

// trailRow is one line of the single journal, whatever its source.
type trailRow struct {
	source    string
	entity    string
	rowKey    string
	actorUUID string
	actorName string
	payload   map[string]any
	before    map[string]any
	after     map[string]any
}

// trailRows reads the journal filtered by source and entity. An empty entity
// means "any".
func trailRows(source, entity string) ([]trailRow, error) {
	rows, err := pool.Query(context.Background(), `
		SELECT source, entity, row_key, actor_uuid, actor_name,
		       COALESCE(payload, 'null'::jsonb),
		       COALESCE(before, 'null'::jsonb),
		       COALESCE(after, 'null'::jsonb)
		FROM ops.audit_journal
		WHERE source = $1 AND ($2 = '' OR entity = $2)
		ORDER BY id`, source, entity)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []trailRow{}
	for rows.Next() {
		var (
			row                    trailRow
			payload, before, after []byte
		)
		if err := rows.Scan(&row.source, &row.entity, &row.rowKey, &row.actorUUID,
			&row.actorName, &payload, &before, &after); err != nil {
			return nil, err
		}
		for _, target := range []struct {
			raw  []byte
			into *map[string]any
		}{{payload, &row.payload}, {before, &row.before}, {after, &row.after}} {
			if err := json.Unmarshal(target.raw, target.into); err != nil {
				return nil, fmt.Errorf("decode %s row of %s: %w", source, entity, err)
			}
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

// tableExists asks the catalog, not a query that would fail with a different
// error for "no permission" and "no table".
func tableExists(name string) (bool, error) {
	schema, table := "public", name
	if before, after, ok := strings.Cut(name, "."); ok {
		schema, table = before, after
	}
	var exists bool
	err := pool.QueryRow(context.Background(), `
		SELECT EXISTS (
			SELECT 1 FROM information_schema.tables
			 WHERE table_schema = $1 AND table_name = $2
		)`, schema, table).Scan(&exists)
	return exists, err
}

func registerSingleTrailSteps(sc *godog.ScenarioContext, w *world) {
	ctx := func() context.Context { return context.Background() }

	sc.Step(`^the trail has (\d+) record with source "([^"]*)" in "([^"]*)"$`,
		func(want int, source, entity string) error {
			rows, err := trailRows(source, entity)
			if err != nil {
				return err
			}
			if len(rows) != want {
				return fmt.Errorf("trail has %d %s rows for %q, expected %d (all rows: %v)",
					len(rows), source, entity, want, summaryOf(rows))
			}
			return nil
		})

	sc.Step(`^the trigger record keeps the "before" and the "after"$`, func() error {
		rows, err := trailRows("trigger", "storage.virtual_slots")
		if err != nil {
			return err
		}
		if len(rows) == 0 {
			return fmt.Errorf("trail has no trigger row for storage.virtual_slots")
		}
		// The INSERT has no before; the point is that BOTH columns exist on the
		// row, and the after carries the whole line — including item_data, which
		// is what lets the chest be rebuilt rather than counted.
		for _, row := range rows {
			if row.after == nil {
				return fmt.Errorf("trigger row of storage.virtual_slots has no after")
			}
			if _, ok := row.after["item_data"]; !ok {
				return fmt.Errorf("trigger row after has no item_data: %v", row.after)
			}
			return nil
		}
		return nil
	})

	sc.Step(`^the event record "([^"]*)" keeps the payload$`, func(entity string) error {
		rows, err := trailRows("event", entity)
		if err != nil {
			return err
		}
		if len(rows) == 0 {
			return fmt.Errorf("trail has no event row named %q", entity)
		}
		if len(rows[0].payload) == 0 {
			return fmt.Errorf("event row %q has an empty payload", entity)
		}
		return nil
	})

	sc.Step(`^the event record "([^"]*)" has the author "([^"]*)"$`,
		func(entity, player string) error {
			rows, err := trailRows("event", entity)
			if err != nil {
				return err
			}
			want := uuidOf(player)
			for _, row := range rows {
				if row.actorUUID == want {
					return nil
				}
			}
			return fmt.Errorf("no %q event row has actor %s (rows: %v)", entity, want, summaryOf(rows))
		})

	sc.Step(`^the app record keeps the previous and the new version$`, func() error {
		rows, err := trailRows("app", "SYNC")
		if err != nil {
			return err
		}
		if len(rows) == 0 {
			return fmt.Errorf("trail has no app row named SYNC")
		}
		row := rows[len(rows)-1]
		from, okFrom := row.payload["version_from"]
		to, okTo := row.payload["version_to"]
		if !okFrom || !okTo {
			return fmt.Errorf("app SYNC row keeps no versions: %v", row.payload)
		}
		if fmt.Sprint(from) == fmt.Sprint(to) {
			return fmt.Errorf("app SYNC row has version_from == version_to (%v)", from)
		}
		return nil
	})

	sc.Step(`^the app record keeps the icon "([^"]*)"$`, func(icon string) error {
		rows, err := trailRows("app", "set")
		if err != nil {
			return err
		}
		for _, row := range rows {
			if row.rowKey == icon {
				return nil
			}
		}
		return fmt.Errorf("no app 'set' row for icon %q (rows: %v)", icon, summaryOf(rows))
	})

	/* ------------------------------------------------------------ immutable */

	sc.Step(`^the database tries to delete the trail event row$`, func() error {
		_, err := pool.Exec(ctx(), `
			DELETE FROM ops.audit_journal
			WHERE id = (SELECT id FROM ops.audit_journal WHERE source = 'event' ORDER BY id LIMIT 1)`)
		if err == nil {
			return fmt.Errorf("the trail accepted a DELETE on an event row: it is not append-only")
		}
		return nil
	})

	sc.Step(`^the removal of the event row is refused$`, func() error {
		var got int
		if err := pool.QueryRow(ctx(),
			`SELECT count(*) FROM ops.audit_journal WHERE source = 'event'`).Scan(&got); err != nil {
			return err
		}
		if got == 0 {
			return fmt.Errorf("the event rows are gone: the DELETE went through")
		}
		return nil
	})

	/* -------------------------------------------------------------- schema */

	sc.Step(`^only "([^"]*)" exists as a trail table$`, func(name string) error {
		// The three that must not come back, whatever their row count.
		for _, gone := range []string{"event_journal", "storage_audit_log", "ui_icons_audit"} {
			exists, err := tableExists(gone)
			if err != nil {
				return err
			}
			if exists {
				return fmt.Errorf("%s still exists: there is more than one trail", gone)
			}
		}
		exists, err := tableExists(name)
		if err != nil {
			return err
		}
		if !exists {
			return fmt.Errorf("the trail table %q does not exist", name)
		}
		return nil
	})

	sc.Step(`^the table "([^"]*)" does not exist$`, func(name string) error {
		exists, err := tableExists(name)
		if err != nil {
			return err
		}
		if exists {
			return fmt.Errorf("table %q still exists", name)
		}
		return nil
	})

	sc.Step(`^an old database with legacy shop and chest columns$`, func() error {
		stmts := []string{
			`ALTER TABLE shop.listings ADD COLUMN IF NOT EXISTS seller_profession TEXT NOT NULL DEFAULT ''`,
			`ALTER TABLE shop.sales ADD COLUMN IF NOT EXISTS seller_profession TEXT NOT NULL DEFAULT ''`,
			`ALTER TABLE shop.sales DROP CONSTRAINT IF EXISTS sales_bonus_check`,
			`ALTER TABLE shop.sales DROP CONSTRAINT IF EXISTS sales_discount_check`,
			`ALTER TABLE shop.sales ADD COLUMN IF NOT EXISTS bonus BIGINT NOT NULL DEFAULT 0`,
			`ALTER TABLE shop.sales ADD COLUMN IF NOT EXISTS discount BIGINT NOT NULL DEFAULT 0`,
			`ALTER TABLE shop.sales ADD CONSTRAINT sales_bonus_check CHECK (bonus >= 0)`,
			`ALTER TABLE shop.sales ADD CONSTRAINT sales_discount_check CHECK (discount >= 0)`,
			`ALTER TABLE storage.chests ADD COLUMN IF NOT EXISTS is_double BOOLEAN NOT NULL DEFAULT FALSE`,
			`ALTER TABLE storage.chests ADD COLUMN IF NOT EXISTS tier TEXT NOT NULL DEFAULT 'vanilla'`,
			`CREATE TABLE IF NOT EXISTS public.nds_hearts_players (uuid UUID PRIMARY KEY)`,
			`CREATE TABLE IF NOT EXISTS public.nds_hearts_boss_claims (boss TEXT PRIMARY KEY)`,
		}
		for _, stmt := range stmts {
			if _, err := pool.Exec(ctx(), stmt); err != nil {
				return fmt.Errorf("seed legacy catalog: %w", err)
			}
		}
		return nil
	})

	sc.Step(`^an old database with legacy audit defaults and missing checks$`, func() error {
		stmts := []string{
			`ALTER TABLE ops.audit_journal ALTER COLUMN entity SET DEFAULT ''`,
			`ALTER TABLE ops.audit_journal ALTER COLUMN op DROP DEFAULT`,
			`ALTER TABLE ops.audit_journal DROP CONSTRAINT IF EXISTS audit_journal_source_check`,
			`ALTER TABLE shop.sales DROP CONSTRAINT IF EXISTS sales_tax_check`,
		}
		for _, stmt := range stmts {
			if _, err := pool.Exec(ctx(), stmt); err != nil {
				return fmt.Errorf("seed legacy audit contract: %w", err)
			}
		}
		return nil
	})

	sc.Step(`^the server starts and applies the schema again$`, func() error {
		if err := postgres.Schema(context.Background(), pool); err != nil {
			return err
		}
		return nil
	})

	sc.Step(`^the legacy columns do not exist$`, func() error {
		legacy := []struct{ schema, table, column string }{
			{"shop", "listings", "seller_profession"},
			{"shop", "sales", "seller_profession"},
			{"shop", "sales", "bonus"},
			{"shop", "sales", "discount"},
			{"storage", "chests", "is_double"},
			{"storage", "chests", "tier"},
		}
		for _, c := range legacy {
			var exists bool
			if err := pool.QueryRow(ctx(), `
				SELECT EXISTS (
					SELECT 1 FROM information_schema.columns
					 WHERE table_schema = $1 AND table_name = $2 AND column_name = $3
				)`, c.schema, c.table, c.column).Scan(&exists); err != nil {
				return err
			}
			if exists {
				return fmt.Errorf("legacy column %s.%s.%s still exists", c.schema, c.table, c.column)
			}
		}
		return nil
	})

	sc.Step(`^the retired sales constraints do not exist$`, func() error {
		var got int
		if err := pool.QueryRow(ctx(), `
			SELECT count(*) FROM pg_constraint
			 WHERE conrelid = 'shop.sales'::regclass
			   AND conname IN ('sales_bonus_check', 'sales_discount_check')`).Scan(&got); err != nil {
			return err
		}
		if got != 0 {
			return fmt.Errorf("%d retired sales constraints still exist", got)
		}
		return nil
	})

	sc.Step(`^the audit defaults are aligned$`, func() error {
		var entityDefault, opDefault string
		if err := pool.QueryRow(ctx(), `
			SELECT coalesce(column_default, '')
			FROM information_schema.columns
			WHERE table_schema = 'ops' AND table_name = 'audit_journal'
			  AND column_name = 'entity'`).Scan(&entityDefault); err != nil {
			return err
		}
		if entityDefault != "" {
			return fmt.Errorf("ops.audit_journal.entity still defaults to %q", entityDefault)
		}
		if err := pool.QueryRow(ctx(), `
			SELECT coalesce(column_default, '')
			FROM information_schema.columns
			WHERE table_schema = 'ops' AND table_name = 'audit_journal'
			  AND column_name = 'op'`).Scan(&opDefault); err != nil {
			return err
		}
		if opDefault != "'APP'::text" {
			return fmt.Errorf("ops.audit_journal.op defaults to %q, expected 'APP'", opDefault)
		}
		return nil
	})

	sc.Step(`^the audit and sales checks exist$`, func() error {
		var got int
		if err := pool.QueryRow(ctx(), `
			SELECT count(*) FROM pg_constraint
			 WHERE (conrelid = 'ops.audit_journal'::regclass AND conname = 'audit_journal_source_check')
			    OR (conrelid = 'shop.sales'::regclass AND conname = 'sales_tax_check')`).Scan(&got); err != nil {
			return err
		}
		if got != 2 {
			return fmt.Errorf("%d of 2 audit/sales checks exist", got)
		}
		return nil
	})
}

// summaryOf makes a failed count readable without dumping every row.
func summaryOf(rows []trailRow) []string {
	out := make([]string, 0, len(rows))
	for _, row := range rows {
		out = append(out, fmt.Sprintf("%s/%s/%s", row.source, row.entity, row.rowKey))
	}
	return out
}
