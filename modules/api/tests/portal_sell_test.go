package tests

import (
	"context"
	"testing"

	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/domain/portal"
)

// The site's "vender do baú" moves a chest row onto the selling bench. Both ends
// are Postgres, so it is one transaction, and the property that makes it safe is
// CUSTODY: after the call the item is on the bench AND NOT in the chest, and the
// chest version advanced so an open chest window cannot save the row back.
//
// These read the DATABASE on purpose. The render is the other suite's business; a
// dupe is a row, not a sentence.
func TestPortalSellFromChest(t *testing.T) {
	if !dockerOK {
		t.Skip("docker unavailable")
	}
	ctx := context.Background()
	svc := portal.NewService(pool, portal.Config{}, testLog)
	player := portal.Player{UUID: uuidAlex, Name: "Alex"}

	seedChestRow(t, ctx, "stor_sell_1", uuidAlex, "Alex", 0, "DIAMOND", 64)
	before := chestVersion(t, ctx, uuidAlex)

	move, err := svc.ShelfFromChest(ctx, player, "stor_sell_1", 100, "unit")
	if err != nil {
		t.Fatalf("sell from chest: %v", err)
	}
	if move.Shelf == nil {
		t.Fatal("no bench row came back")
	}
	if move.Shelf.Qty != 64 || move.Shelf.Material != "DIAMOND" {
		t.Fatalf("bench row = %+v, want 64 DIAMOND", *move.Shelf)
	}
	if move.StorageVersion <= before {
		t.Fatalf("chest version = %d, want > %d", move.StorageVersion, before)
	}

	// Custody: gone from the chest, present on the bench, exactly once.
	if live := liveChestRows(t, ctx, uuidAlex); live != 0 {
		t.Fatalf("chest has %d live rows after the move, want 0", live)
	}
	if onBench := benchQty(t, ctx, uuidAlex, "DIAMOND"); onBench != 64 {
		t.Fatalf("bench has %d DIAMOND, want 64", onBench)
	}
	if total := allChestQty(t, ctx, uuidAlex, "DIAMOND"); total != 64 {
		t.Fatalf("chest rows hold %d DIAMOND in total, want 64 (the removed row is kept, not duplicated)", total)
	}
}

// A second click on the same chest row must not move the item again: the row is
// out of custody and the answer is a refusal, never a second bench row.
func TestPortalSellFromChestRefusesSecondClick(t *testing.T) {
	if !dockerOK {
		t.Skip("docker unavailable")
	}
	ctx := context.Background()
	svc := portal.NewService(pool, portal.Config{}, testLog)
	player := portal.Player{UUID: uuidBia, Name: "Bia"}

	seedChestRow(t, ctx, "stor_sell_2", uuidBia, "Bia", 0, "EMERALD", 16)
	if _, err := svc.ShelfFromChest(ctx, player, "stor_sell_2", 50, "unit"); err != nil {
		t.Fatalf("first sell: %v", err)
	}
	if _, err := svc.ShelfFromChest(ctx, player, "stor_sell_2", 50, "unit"); err == nil {
		t.Fatal("second sell of the same chest row succeeded; it must refuse")
	}
	if onBench := benchQty(t, ctx, uuidBia, "EMERALD"); onBench != 16 {
		t.Fatalf("bench has %d EMERALD, want 16", onBench)
	}
}

// One row per chest row: two different chest rows of the same player both land,
// each in its own bench slot, and the bench never exceeds its positions.
func TestPortalSellFromChestKeepsDistinctRows(t *testing.T) {
	if !dockerOK {
		t.Skip("docker unavailable")
	}
	ctx := context.Background()
	svc := portal.NewService(pool, portal.Config{}, testLog)
	player := portal.Player{UUID: uuidCaio, Name: "Caio"}

	seedChestRow(t, ctx, "stor_sell_3", uuidCaio, "Caio", 0, "GOLD_INGOT", 10)
	seedChestRow(t, ctx, "stor_sell_4", uuidCaio, "Caio", 1, "IRON_INGOT", 20)
	first, err := svc.ShelfFromChest(ctx, player, "stor_sell_3", 10, "unit")
	if err != nil {
		t.Fatalf("first: %v", err)
	}
	second, err := svc.ShelfFromChest(ctx, player, "stor_sell_4", 20, "unit")
	if err != nil {
		t.Fatalf("second: %v", err)
	}
	if *first.Shelf.Slot == *second.Shelf.Slot {
		t.Fatalf("both bench rows took slot %d", *first.Shelf.Slot)
	}
}
