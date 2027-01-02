package tests

import (
	"context"
	"testing"
)

// Helpers for the portal sell tests. They touch the DATABASE directly on purpose:
// the property under test is custody of a row, and only the tables can answer it.

func seedChestRow(t *testing.T, ctx context.Context, id, playerUUID, playerName string,
	slot int, material string, qty int) {
	t.Helper()
	if _, err := pool.Exec(ctx, `
		INSERT INTO storage.virtual_slots
			(id, player_uuid, player_name, slot, material, item_name, item_data, qty)
		VALUES ($1, $2, $3, $4, $5, $5, $6, $7)
		ON CONFLICT (id) DO UPDATE
			SET removed_at = NULL, qty = EXCLUDED.qty, slot = EXCLUDED.slot`,
		id, playerUUID, playerName, slot, material, itemPayload(material), qty); err != nil {
		t.Fatalf("seed chest row %q: %v", id, err)
	}
	// A clean version baseline: the row above is a fresh seed, not a movement.
	if _, err := pool.Exec(ctx, `
		INSERT INTO storage.virtual_state (player_uuid, version, updated_at)
		VALUES ($1, 1, now())
		ON CONFLICT (player_uuid) DO UPDATE SET version = EXCLUDED.version`,
		playerUUID); err != nil {
		t.Fatalf("reset chest version: %v", err)
	}
}

func chestVersion(t *testing.T, ctx context.Context, playerUUID string) int64 {
	t.Helper()
	var version int64
	err := pool.QueryRow(ctx,
		`SELECT version FROM storage.virtual_state WHERE player_uuid = $1`,
		playerUUID).Scan(&version)
	if err != nil {
		t.Fatalf("read chest version: %v", err)
	}
	return version
}

func liveChestRows(t *testing.T, ctx context.Context, playerUUID string) int {
	t.Helper()
	var live int
	if err := pool.QueryRow(ctx, `
		SELECT count(*) FROM storage.virtual_slots
		WHERE player_uuid = $1 AND removed_at IS NULL`, playerUUID).Scan(&live); err != nil {
		t.Fatalf("count live chest rows: %v", err)
	}
	return live
}

func allChestQty(t *testing.T, ctx context.Context, playerUUID, material string) int {
	t.Helper()
	var qty int
	if err := pool.QueryRow(ctx, `
		SELECT COALESCE(sum(qty), 0) FROM storage.virtual_slots
		WHERE player_uuid = $1 AND material = $2`, playerUUID, material).Scan(&qty); err != nil {
		t.Fatalf("sum chest qty: %v", err)
	}
	return qty
}

func benchQty(t *testing.T, ctx context.Context, sellerUUID, material string) int {
	t.Helper()
	var qty int
	if err := pool.QueryRow(ctx, `
		SELECT COALESCE(sum(qty), 0) FROM shop.shelf_items
		WHERE seller_uuid = $1 AND material = $2 AND removed_at IS NULL`,
		sellerUUID, material).Scan(&qty); err != nil {
		t.Fatalf("sum bench qty %s: %v", material, err)
	}
	return qty
}
