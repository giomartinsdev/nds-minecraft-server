package tests

import (
	"context"
	"fmt"
	"strings"

	"github.com/cucumber/godog"

	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/shared/ui"
)

// The scenarios here are about ONE field crossing the wire: `item_data`, the
// opaque payload the plugin serialized from the player's hand.
//
// The menus always sent `material` and `name`. For a diamond sword that is
// enough; for an enchanted book it is not — Sharpness V and Unbreaking III are
// the same material, the same name and the same amount, and differ only inside
// the bytes. So the assertion is byte equality against what the player
// deposited: anything else means the tooltip a player sees is a guess.
//
// The key prefix is the anchor, not the slot number: a bench row lands on
// `contentAt+i` and a chest row on `contentFrom+entry.Slot`, so asserting on
// slot 9 would pin the LAYOUT instead of the contract.
func registerTooltipSteps(sc *godog.ScenarioContext, w *world) {
	ctx := func() context.Context { return context.Background() }

	// storedPayload is the item as it sits in the database, keyed by table.
	storedPayload := func(table, ownerColumn, owner string) (string, error) {
		var data string
		err := pool.QueryRow(ctx(), `
			SELECT item_data FROM `+table+`
			WHERE `+ownerColumn+` = $1 AND removed_at IS NULL
			ORDER BY created_at DESC, id DESC LIMIT 1`, uuidOf(owner)).Scan(&data)
		if err != nil {
			return "", fmt.Errorf("no live row for %q in %s: %w", owner, table, err)
		}
		if strings.TrimSpace(data) == "" {
			return "", fmt.Errorf("row for %q in %s has an empty payload", owner, table)
		}
		return data, nil
	}

	sc.Step(`^the shelf item carries the deposited item payload$`, func() error {
		want, err := storedPayload("shop.shelf_items", "seller_uuid", "Alex")
		if err != nil {
			return err
		}
		return assertPayload(w, "shop_shelf", "shelf.item.", want)
	})

	sc.Step(`^the chest item of "([^"]*)" carries the stored payload$`, func(player string) error {
		want, err := storedPayload("storage.virtual_slots", "player_uuid", player)
		if err != nil {
			return err
		}
		return assertPayload(w, "storage", "storage.slot.", want)
	})

	sc.Step(`^the listing of "([^"]*)" carries the deposited item payload$`, func(player string) error {
		want, err := storedPayload("shop.listings", "seller_uuid", player)
		if err != nil {
			return err
		}
		if err := w.open("shop:"+uuidOf(player), player); err != nil {
			return err
		}
		return assertPayload(w, "shop:"+uuidOf(player), "shop.item.", want)
	})

	sc.Step(`^the listing drawn for "([^"]*)" carries the deposited item payload$`,
		func(viewer string) error {
			want, err := storedPayload("shop.listings", "seller_uuid", "Alex")
			if err != nil {
				return err
			}
			if err := w.open("shop:"+uuidOf("Alex"), viewer); err != nil {
				return err
			}
			return assertPayload(w, "shop:"+uuidOf("Alex"), "shop.item.", want)
		})

	sc.Step(`^the item "([^"]*)" carries no payload$`, func(name string) error {
		it, ok := w.itemNamed(name)
		if !ok {
			return fmt.Errorf("menu %q has no item %q: %s", w.render.Screen, name, w.body)
		}
		if it.ItemData != "" {
			return fmt.Errorf("item %q carries %d bytes of payload, expected none",
				name, len(it.ItemData))
		}
		return nil
	})
}

// assertPayload compares the `item_data` of the FIRST item drawn under `prefix`
// with what the database holds.
func assertPayload(w *world, screen, prefix, want string) error {
	for _, it := range w.render.Items {
		if !strings.HasPrefix(it.Key, prefix) {
			continue
		}
		if it.ItemData != want {
			return fmt.Errorf("item %q of %q carries %d bytes of payload, expected the %d bytes stored",
				it.Key, screen, len(it.ItemData), len(want))
		}
		return nil
	}
	return fmt.Errorf("menu %q has no item with key prefix %q: %s", screen, prefix, w.body)
}

// The delivered item is the other half of the contract: a purchase hands the
// buyer the bytes the LISTING holds, never bytes from the click. That path
// existed before this work and must not change.
var _ ui.Item
