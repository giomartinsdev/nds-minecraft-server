package tests

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/cucumber/godog"
)

// The audit journal is written by the DATABASE, so the scenarios read the
// database directly: asserting on the menu would prove the click worked, not
// that the change was recorded. The one property that matters here is that the
// record survives the code that produced it — including the `Trim` that
// overwrites `qty` in place.

// journalRow is one line of the journal, with the JSON columns decoded so a
// step can read a field without building SQL for it.
type journalRow struct {
	id     int64
	table  string
	op     string
	rowKey string
	actor  string
	name   string
	before map[string]any
	after  map[string]any
}

func journalRows(table, actorUUID string) ([]journalRow, error) {
	rows, err := pool.Query(context.Background(), `
		SELECT id, entity, op, row_key, actor_uuid, actor_name,
		       COALESCE(before, 'null'::jsonb), COALESCE(after, 'null'::jsonb)
		FROM ops.audit_journal
		WHERE source = 'trigger' AND entity = $1 AND ($2 = '' OR actor_uuid = $2)
		ORDER BY id`, table, actorUUID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []journalRow{}
	for rows.Next() {
		var (
			row           journalRow
			before, after []byte
		)
		if err := rows.Scan(&row.id, &row.table, &row.op, &row.rowKey,
			&row.actor, &row.name, &before, &after); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(before, &row.before); err != nil {
			return nil, fmt.Errorf("decode before of journal row %d: %w", row.id, err)
		}
		if err := json.Unmarshal(after, &row.after); err != nil {
			return nil, fmt.Errorf("decode after of journal row %d: %w", row.id, err)
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

// lastJournalRow returns the newest row matching the predicate. A missing row
// names the table, so the failure reads as "the journal did not record it".
func lastJournalRow(table, actorUUID string, match func(journalRow) bool) (journalRow, error) {
	rows, err := journalRows(table, actorUUID)
	if err != nil {
		return journalRow{}, err
	}
	for i := len(rows) - 1; i >= 0; i-- {
		if match(rows[i]) {
			return rows[i], nil
		}
	}
	return journalRow{}, fmt.Errorf("journal of %s has no matching row (%d rows)", table, len(rows))
}

func journalInt(row map[string]any, field string) int {
	if row == nil {
		return 0
	}
	if value, ok := row[field].(float64); ok {
		return int(value)
	}
	return 0
}

func journalString(row map[string]any, field string) string {
	if row == nil {
		return ""
	}
	value, _ := row[field].(string)
	return value
}

// removed reports whether the row's `removed_at` is set. A NULL column is the
// live state and reads as zero.
func removed(row map[string]any) bool { return row != nil && row["removed_at"] != nil }

func registerAuditSteps(sc *godog.ScenarioContext, w *world) {
	ctx := func() context.Context { return context.Background() }

	sc.Step(`^the journal records (\d+) creation(?:s)? in "([^"]*)" by "([^"]*)"$`,
		func(want int, table, player string) error {
			rows, err := journalRows(table, uuidOf(player))
			if err != nil {
				return err
			}
			got := 0
			for _, row := range rows {
				if row.op == "INSERT" {
					got++
				}
			}
			if got != want {
				return fmt.Errorf("journal of %s has %d INSERT on %s, expected %d",
					player, got, table, want)
			}
			return nil
		})

	sc.Step(`^the journal records (\d+) change(?:s)? in "([^"]*)" by "([^"]*)"$`,
		func(want int, table, player string) error {
			rows, err := journalRows(table, uuidOf(player))
			if err != nil {
				return err
			}
			got := 0
			for _, row := range rows {
				if row.op == "UPDATE" {
					got++
				}
			}
			if got != want {
				return fmt.Errorf("journal of %s has %d UPDATE on %s, expected %d",
					player, got, table, want)
			}
			return nil
		})

	// A wallet is created on first use, so "an alteration" is what the scenario
	// asserts: INSERT for a brand-new wallet, UPDATE when it moves. The two
	// steps are separate because godog has no optional capture.
	sc.Step(`^the journal records a change in "([^"]*)" by "([^"]*)"$`,
		func(table, player string) error {
			rows, err := journalRows(table, uuidOf(player))
			if err != nil {
				return err
			}
			if len(rows) == 0 {
				return fmt.Errorf("journal has no row for %s of %s", table, player)
			}
			return nil
		})

	// A table with no owner column (`module_flags` holds the switch, not the
	// admin) is asserted without a player.
	sc.Step(`^the journal records a change in "([^"]*)"$`,
		func(table string) error {
			rows, err := journalRows(table, "")
			if err != nil {
				return err
			}
			if len(rows) == 0 {
				return fmt.Errorf("journal has no row for %s", table)
			}
			return nil
		})

	// The negative of the assertion above, for a table that LEFT the journal:
	// the city shop is gone, so a sale between players must not move the
	// treasury any more. Asserting the absence is the only way to notice a
	// subsidy that came back.
	sc.Step(`^the journal records no change in "([^"]*)"$`,
		func(table string) error {
			rows, err := journalRows(table, "")
			if err != nil {
				return err
			}
			if len(rows) > 0 {
				return fmt.Errorf("journal has %d rows for %s, expected none", len(rows), table)
			}
			return nil
		})

	sc.Step(`^the journal has no creation(?:s)? in "([^"]*)" by "([^"]*)"$`,
		func(table, player string) error {
			rows, err := journalRows(table, uuidOf(player))
			if err != nil {
				return err
			}
			for _, row := range rows {
				if row.op == "INSERT" {
					return fmt.Errorf("journal of %s has a CREATE on %s that should not exist",
						player, table)
				}
			}
			return nil
		})

	sc.Step(`^the journal shows (\d+) units of "([^"]*)" at the creation of slot (\d+) of "([^"]*)"$`,
		func(qty int, material string, slot int, player string) error {
			row, err := lastJournalRow("storage.virtual_slots", uuidOf(player), func(r journalRow) bool {
				return r.op == "INSERT" && journalInt(r.after, "slot") == slot
			})
			if err != nil {
				return err
			}
			if got := journalInt(row.after, "qty"); got != qty {
				return fmt.Errorf("journal creation of slot %d holds %d units, expected %d",
					slot, got, qty)
			}
			if got := journalString(row.after, "material"); got != material {
				return fmt.Errorf("journal creation of slot %d is %q, expected %q",
					slot, got, material)
			}
			return nil
		})

	sc.Step(`^the journal keeps the payload and the material of the creation of slot (\d+) of "([^"]*)"$`,
		func(slot int, player string) error {
			row, err := lastJournalRow("storage.virtual_slots", uuidOf(player), func(r journalRow) bool {
				return r.op == "INSERT" && journalInt(r.after, "slot") == slot
			})
			if err != nil {
				return err
			}
			// Without the payload the journal could only COUNT the item, not
			// rebuild it — which is the whole point of storing the full row.
			for _, field := range []string{"item_data", "item_name", "material"} {
				if journalString(row.after, field) == "" {
					return fmt.Errorf("journal creation of slot %d has no %q", slot, field)
				}
			}
			return nil
		})

	sc.Step(`^the journal shows the removal of slot (\d+) of "([^"]*)"$`,
		func(slot int, player string) error {
			_, err := lastJournalRow("storage.virtual_slots", uuidOf(player), func(r journalRow) bool {
				return r.op == "UPDATE" && journalInt(r.after, "slot") == slot &&
					!removed(r.before) && removed(r.after)
			})
			return err
		})

	sc.Step(`^the journal shows the return of slot (\d+) of "([^"]*)"$`,
		func(slot int, player string) error {
			_, err := lastJournalRow("storage.virtual_slots", uuidOf(player), func(r journalRow) bool {
				return r.op == "UPDATE" && journalInt(r.after, "slot") == slot &&
					removed(r.before) && !removed(r.after)
			})
			return err
		})

	// The hole the journal closes: `Trim` overwrites `qty`, so without the
	// BEFORE the original stack would not exist anywhere.
	sc.Step(`^the journal shows the quantity of slot (\d+) of "([^"]*)" changing from (\d+) to (\d+)$`,
		func(slot int, player string, from, to int) error {
			_, err := lastJournalRow("storage.virtual_slots", uuidOf(player), func(r journalRow) bool {
				return r.op == "UPDATE" && journalInt(r.after, "slot") == slot &&
					journalInt(r.before, "qty") == from && journalInt(r.after, "qty") == to
			})
			return err
		})

	/* --------------------------------------------------------------- events */

	sc.Step(`^the event journal records "([^"]*)" of "([^"]*)"$`,
		func(name, player string) error {
			var got int
			err := pool.QueryRow(ctx(), `
				SELECT count(*) FROM ops.audit_journal
				WHERE source = 'event' AND entity = $1 AND actor_uuid = $2`,
				name, uuidOf(player)).Scan(&got)
			if err != nil {
				return err
			}
			if got == 0 {
				return fmt.Errorf("event journal has no %s for %s", name, player)
			}
			return nil
		})

	/* ------------------------------------------------------------ immutable */

	sc.Step(`^the database tries to change the journal$`, func() error {
		_, err := pool.Exec(ctx(), `
			UPDATE ops.audit_journal SET actor_name = 'forged'
			WHERE id = (SELECT id FROM ops.audit_journal ORDER BY id LIMIT 1)`)
		if err == nil {
			return fmt.Errorf("the journal accepted an UPDATE: it is not append-only")
		}
		return nil
	})

	sc.Step(`^the database tries to delete the journal$`, func() error {
		_, err := pool.Exec(ctx(), `
			DELETE FROM ops.audit_journal
			WHERE id = (SELECT id FROM ops.audit_journal ORDER BY id LIMIT 1)`)
		if err == nil {
			return fmt.Errorf("the journal accepted a DELETE: it is not append-only")
		}
		return nil
	})

	sc.Step(`^the database tries to delete the event journal$`, func() error {
		_, err := pool.Exec(ctx(), `
			DELETE FROM ops.audit_journal
			WHERE id = (SELECT id FROM ops.audit_journal WHERE source = 'event' ORDER BY id LIMIT 1)`)
		if err == nil {
			return fmt.Errorf("the event journal accepted a DELETE: it is not append-only")
		}
		return nil
	})

	sc.Step(`^the journal change(?:s)? is refused$`, func() error {
		// The step above only returns nil when the UPDATE failed, so reaching
		// here already proves the refusal. Re-reading proves nothing changed.
		var got int
		if err := pool.QueryRow(ctx(),
			`SELECT count(*) FROM ops.audit_journal WHERE actor_name = 'forged'`).Scan(&got); err != nil {
			return err
		}
		if got != 0 {
			return fmt.Errorf("the UPDATE landed anyway: %d forged rows", got)
		}
		return nil
	})

	sc.Step(`^the journal removal(?:s)? is refused$`, func() error {
		var got int
		if err := pool.QueryRow(ctx(), `SELECT count(*) FROM ops.audit_journal`).Scan(&got); err != nil {
			return err
		}
		if got == 0 {
			return fmt.Errorf("the journal is empty: the DELETE went through")
		}
		return nil
	})
}
