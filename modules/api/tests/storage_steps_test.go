package tests

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/cucumber/godog"

	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/domain/shelf"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/domain/shop"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/domain/storage"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/shared/ui"
)

// The chest and the bench are custody: the scenarios assert on the DATABASE
// (what is really stored and how many rows are live) and on the RESULT (what the
// plugin receives). "The API answered ok" alone would prove nothing about the
// one property that matters — that no item can disappear.

func registerStorageSteps(sc *godog.ScenarioContext, w *world) {
	ctx := func() context.Context { return context.Background() }

	/* -------------------------------------------------------------- given */

	sc.Step(`^the player "([^"]*)" has (\d+) units of "([^"]*)" in the backpack$`,
		func(player string, amount int, material string) error {
			w.held = heldItem(material, amount)
			return nil
		})

	sc.Step(`^the player "([^"]*)" stored (\d+) units of "([^"]*)" in the chest$`,
		func(player string, amount int, material string) error {
			if err := w.depositChest(player, material, amount); err != nil {
				return err
			}
			if !w.result.OK {
				return fmt.Errorf("could not seed the chest: %s", w.body)
			}
			return nil
		})

	sc.Step(`^the chest of "([^"]*)" is full with "([^"]*)"$`,
		func(player, material string) error {
			for slot := 0; slot < storage.Slots; slot++ {
				if _, err := pool.Exec(ctx(), `
					INSERT INTO storage.virtual_slots
						(id, player_uuid, player_name, slot, material, item_name, item_data, qty)
					VALUES ($1, $2, $3, $4, $5, $5, $6, 64)`,
					fmt.Sprintf("stor_seed_full_%s_%d", player, slot), uuidOf(player), player,
					slot, material, itemPayload(material)); err != nil {
					return err
				}
			}
			return nil
		})

	// The hardest case: every slot live, the last one holding 63 units, so the
	// chest is full but the last slot still has room for exactly one item.
	// One slot short of full: the state in which a withdrawal frees a slot and
	// two deposits can take it back, leaving no room for the restore.
	sc.Step(`^the chest of "([^"]*)" is almost full with "([^"]*)", with one free slot$`,
		func(player, material string) error {
			for slot := 0; slot < storage.Slots-1; slot++ {
				if _, err := pool.Exec(ctx(), `
					INSERT INTO storage.virtual_slots
						(id, player_uuid, player_name, slot, material, item_name, item_data, qty)
					VALUES ($1, $2, $3, $4, $5, $5, $6, 64)`,
					fmt.Sprintf("stor_seed_almost_%s_%d", player, slot), uuidOf(player), player,
					slot, material, itemPayload(material)); err != nil {
					return err
				}
			}
			return nil
		})

	sc.Step(`^the withdrawal row is still kept$`, func() error {
		// The item must still exist somewhere: the row is marked removed and kept,
		// which is what lets an admin give it back later.
		id := w.withdrawalStorageID
		if id == "" {
			return fmt.Errorf("no withdrawal to check")
		}
		var removed *time.Time
		if err := pool.QueryRow(ctx(),
			`SELECT removed_at FROM storage.virtual_slots WHERE id = $1`, id).Scan(&removed); err != nil {
			return fmt.Errorf("chest row %q is gone from the database: %w", id, err)
		}
		if removed == nil {
			return fmt.Errorf("chest row %q is live, but the refuse said it was not", id)
		}
		return nil
	})

	sc.Step(`^the chest of "([^"]*)" is full with "([^"]*)" and only one slot with 63 units$`,
		func(player, material string) error {
			for slot := 0; slot < storage.Slots; slot++ {
				qty := 64
				if slot == storage.Slots-1 {
					qty = 63
				}
				if _, err := pool.Exec(ctx(), `
					INSERT INTO storage.virtual_slots
						(id, player_uuid, player_name, slot, material, item_name, item_data, qty)
					VALUES ($1, $2, $3, $4, $5, $5, $6, $7)`,
					fmt.Sprintf("stor_seed_edge_%s_%d", player, slot), uuidOf(player), player,
					slot, material, itemPayload(material), qty); err != nil {
					return err
				}
			}
			return nil
		})

	/* ----------------------------------------------------------- deposit */

	sc.Step(`^the player "([^"]*)" deposits the "([^"]*)" units of "([^"]*)" in the chest$`,
		func(player, amount, material string) error {
			n, err := strconv.Atoi(amount)
			if err != nil {
				return err
			}
			return w.depositChest(player, material, n)
		})

	sc.Step(`^the player "([^"]*)" tries to deposit the "([^"]*)" units of "([^"]*)" in the chest$`,
		func(player, amount, material string) error {
			n, err := strconv.Atoi(amount)
			if err != nil {
				return err
			}
			return w.depositChest(player, material, n)
		})

	sc.Step(`^the player "([^"]*)" tries to deposit an item without payload in the chest$`,
		func(player string) error {
			if err := w.open("storage", player); err != nil {
				return err
			}
			w.held = &ui.HeldItem{Material: "diamond", Amount: 1}
			return w.click("storage", player, nil, storage.DepositKey)
		})

	sc.Step(`^the player "([^"]*)" puts the item in hand on the shelf$`, func(player string) error {
		return w.depositBenchHeld(player)
	})

	sc.Step(`^the player "([^"]*)" deposits the "([^"]*)" units of "([^"]*)" on the shelf$`,
		func(player, amount, material string) error {
			n, err := strconv.Atoi(amount)
			if err != nil {
				return err
			}
			return w.depositBench(player, material, n)
		})

	/* ---------------------------------------------------------- withdraw */

	sc.Step(`^the player "([^"]*)" withdraws slot "([^"]*)" from the chest$`,
		func(player, slot string) error {
			return w.withdrawChest(player, slot)
		})

	sc.Step(`^the player "([^"]*)" tries to withdraw slot "([^"]*)" from the chest$`,
		func(player, slot string) error {
			return w.withdrawChest(player, slot)
		})

	sc.Step(`^the item delivery fails and the slot is restored$`, func() error {
		// The id must be the WITHDRAWAL's, not the newest answer's: a deposit
		// after the withdrawal also returns an id (for its own trim), and using
		// that one would restore the wrong row — which is exactly the bug this
		// helper would hide.
		if w.withdrawalStorageID == "" {
			return fmt.Errorf("withdrawal carries no storage id: %s", w.body)
		}
		return w.restoreStorage(w.withdrawalStorageID, uuidOf("Alex"))
	})

	sc.Step(`^the player "([^"]*)" restores a withdrawal that does not exist$`, func(player string) error {
		return w.restoreStorage("stor_does_not_exist", uuidOf(player))
	})

	sc.Step(`^the player "([^"]*)" restores the last withdrawal$`, func(player string) error {
		if w.withdrawalStorageID == "" {
			return fmt.Errorf("withdrawal carries no storage id: %s", w.body)
		}
		return w.restoreStorage(w.withdrawalStorageID, uuidOf(player))
	})

	sc.Step(`^the player "([^"]*)" restores the last withdrawal again$`, func(player string) error {
		return w.restoreStorage(w.withdrawalStorageID, uuidOf(player))
	})

	sc.Step(`^the response carries the withdrawal id$`, func() error {
		if w.result.StorageID == "" {
			return fmt.Errorf("withdrawal carries no storage id: %s", w.body)
		}
		var stored string
		if err := pool.QueryRow(ctx(),
			`SELECT id FROM storage.virtual_slots WHERE id = $1`, w.result.StorageID).Scan(&stored); err != nil {
			return fmt.Errorf("storage id %q from the answer is not in the database: %w",
				w.result.StorageID, err)
		}
		return nil
	})

	sc.Step(`^the deposit removal fails and (\d+) units left$`,
		func(taken int) error {
			return w.trimStorage(taken)
		})

	sc.Step(`^the shelf deposit removal fails and (\d+) units left$`,
		func(taken int) error {
			return w.trimShelf(taken)
		})

	sc.Step(`^the player "([^"]*)" reports that (\d+) units left the deposit of "([^"]*)"$`,
		func(caller string, taken int, owner string) error {
			// The caller is a DIFFERENT player than the owner. The id is the
			// owner's row, so only the ownership check can refuse it.
			id, err := lastStorageRow(uuidOf(owner))
			if err != nil {
				return err
			}
			return w.trimStorageAs(id, taken, uuidOf(caller))
		})

	sc.Step(`^the response carries the shelf id$`, func() error {
		if w.result.ShelfID == "" {
			return fmt.Errorf("bench withdrawal carries no shelf id: %s", w.body)
		}
		var stored string
		if err := pool.QueryRow(ctx(),
			`SELECT id FROM shop.shelf_items WHERE id = $1`, w.result.ShelfID).Scan(&stored); err != nil {
			return fmt.Errorf("shelf id %q from the answer is not in the database: %w",
				w.result.ShelfID, err)
		}
		return nil
	})

	/* -------------------------------------------------------- assertions */

	sc.Step(`^the chest of "([^"]*)" has (\d+) units of "([^"]*)"$`,
		func(player string, want int, material string) error {
			got, err := chestUnits(uuidOf(player), material)
			if err != nil {
				return err
			}
			if got != want {
				return fmt.Errorf("chest of %s has %d units of %s, expected %d",
					player, got, material, want)
			}
			return nil
		})

	sc.Step(`^the chest of "([^"]*)" has (\d+) units in some slot$`,
		func(player string, want int) error {
			var got int
			err := pool.QueryRow(ctx(), `
				SELECT COALESCE(max(qty), 0) FROM storage.virtual_slots
				WHERE player_uuid = $1 AND removed_at IS NULL`, uuidOf(player)).Scan(&got)
			if err != nil {
				return err
			}
			if got != want {
				return fmt.Errorf("no slot of %s has %d units (max is %d)", player, want, got)
			}
			return nil
		})

	sc.Step(`^the chest of "([^"]*)" does not have two items in slot "([^"]*)"$`,
		func(player, slot string) error {
			n, err := strconv.Atoi(slot)
			if err != nil {
				return err
			}
			var count int
			if err := pool.QueryRow(ctx(), `
				SELECT count(*) FROM storage.virtual_slots
				WHERE player_uuid = $1 AND slot = $2 AND removed_at IS NULL`,
				uuidOf(player), n).Scan(&count); err != nil {
				return err
			}
			if count > 1 {
				return fmt.Errorf("%d live rows in slot %d of %s", count, n, player)
			}
			if count != 1 {
				return fmt.Errorf("slot %d of %s has %d live rows, expected 1", n, player, count)
			}
			return nil
		})

	sc.Step(`^the chest of "([^"]*)" uses (\d+) slots$`, func(player string, want int) error {
		got, err := chestSlots(uuidOf(player))
		if err != nil {
			return err
		}
		if got != want {
			return fmt.Errorf("chest of %s uses %d slots, expected %d", player, got, want)
		}
		return nil
	})

	sc.Step(`^the chest of "([^"]*)" is empty$`, func(player string) error {
		got, err := chestSlots(uuidOf(player))
		if err != nil {
			return err
		}
		if got != 0 {
			return fmt.Errorf("chest of %s has %d live slots, expected none", player, got)
		}
		return nil
	})

	sc.Step(`^the payload stored in the chest of "([^"]*)" equals the one sent$`,
		func(player string) error {
			var got string
			err := pool.QueryRow(ctx(), `
				SELECT item_data FROM storage.virtual_slots
				WHERE player_uuid = $1 AND removed_at IS NULL`, uuidOf(player)).Scan(&got)
			if err != nil {
				return err
			}
			if w.held == nil || got != w.held.Data {
				return fmt.Errorf("stored payload %q differs from what was sent %q", got, w.held.Data)
			}
			return nil
		})

	sc.Step(`^the shelf of "([^"]*)" has (\d+) units of "([^"]*)"$`,
		func(player string, want int, material string) error {
			got, err := benchUnits(uuidOf(player), material)
			if err != nil {
				return err
			}
			if got != want {
				return fmt.Errorf("bench of %s has %d units of %s, expected %d",
					player, got, material, want)
			}
			return nil
		})

	sc.Step(`^the shelf of "([^"]*)" is empty$`, func(player string) error {
		var got int
		if err := pool.QueryRow(ctx(), `
			SELECT count(*) FROM shop.shelf_items
			WHERE seller_uuid = $1 AND removed_at IS NULL`, uuidOf(player)).Scan(&got); err != nil {
			return err
		}
		if got != 0 {
			return fmt.Errorf("bench of %s has %d live rows, expected none", player, got)
		}
		return nil
	})

	sc.Step(`^the shelf of "([^"]*)" has price "([^"]*)" in slot "([^"]*)"$`,
		func(player, price, slot string) error {
			id, err := benchIDAt(uuidOf(player), slot)
			if err != nil {
				return err
			}
			var got *int64
			if err := pool.QueryRow(ctx(),
				`SELECT unit_price FROM shop.shelf_items WHERE id = $1`, id).Scan(&got); err != nil {
				return err
			}
			want, err := strconv.ParseInt(price, 10, 64)
			if err != nil {
				return err
			}
			if got == nil || *got != want {
				return fmt.Errorf("bench row %q has price %v, expected %d", id, got, want)
			}
			return nil
		})

	/* ------------------------------------------------------------- shelf */

	sc.Step(`^the player "([^"]*)" clicks slot "([^"]*)" of the shelf$`,
		func(player, slot string) error {
			id, err := benchIDAt(uuidOf(player), slot)
			if err != nil {
				return err
			}
			if err := w.open("shop_shelf", player); err != nil {
				return err
			}
			if err := w.click("shop_shelf", player, nil, shelf.ItemPrefix+id); err != nil {
				return err
			}
			if strings.HasPrefix(w.render.Screen, shelf.PriceScreen+":") {
				w.currentPriceRow = id
			}
			return nil
		})

	sc.Step(`^the player "([^"]*)" sets the price of slot "([^"]*)" of the shelf to "([^"]*)"$`,
		func(player, slot, price string) error {
			return w.priceBench(player, slot, price)
		})

	sc.Step(`^the player "([^"]*)" tries to set the price of slot "([^"]*)" of the shelf to "([^"]*)"$`,
		func(player, slot, price string) error {
			return w.priceBench(player, slot, price)
		})

	sc.Step(`^the player "([^"]*)" tries to set the price of slot "([^"]*)" of the shelf of "([^"]*)" to "([^"]*)"$`,
		func(player, slot, owner, price string) error {
			// The caller is a DIFFERENT player than the owner. The id is the
			// owner's row, so only the ownership check can refuse it.
			id, err := benchIDAt(uuidOf(owner), slot)
			if err != nil {
				return err
			}
			return w.setPriceAs(player, id, price)
		})

	sc.Step(`^the player "([^"]*)" confirms the price without typing anything$`, func(player string) error {
		// The price choice screen is open on the current row. The mode click
		// opens the chat prompt, and answering it with no text is the "empty
		// price" case — the API must refuse it without storing a price.
		id := w.currentPriceRow
		if id == "" {
			return fmt.Errorf("no price screen is open")
		}
		screen := shelf.PriceScreen + ":" + id
		if w.render.Screen != screen {
			if err := w.open(screen, player); err != nil {
				return err
			}
		}
		if err := w.click(screen, player, nil, shelf.PriceKeyPrefix+id+":unit"); err != nil {
			return err
		}
		if w.result.Prompt == nil {
			return fmt.Errorf("price mode did not ask for a price: %s", w.body)
		}
		return w.answer(screen, player, w.result.Prompt.ID, "")
	})

	sc.Step(`^the player "([^"]*)" announces slot "([^"]*)" of the shelf$`,
		func(player, slot string) error {
			return w.announceBench(player, slot, "shop_shelf")
		})

	sc.Step(`^the player "([^"]*)" announces the last item of the shelf$`, func(player string) error {
		return w.announceLast(player)
	})

	sc.Step(`^the player "([^"]*)" announces the last item of the shelf again$`, func(player string) error {
		// The row is already gone, so the SAME key must be refused. Sending the
		// key the answer used is the only way to prove the row is the guard.
		if err := w.open("shop_shelf", player); err != nil {
			return err
		}
		return w.click("shop_shelf", player, nil, shelf.ItemPrefix+w.lastShelfID)
	})

	sc.Step(`^the player "([^"]*)" tries to announce the last item of the shelf$`, func(player string) error {
		return w.announceLast(player)
	})

	sc.Step(`^the player "([^"]*)" removes the item from slot "([^"]*)" of the shelf$`,
		func(player, slot string) error {
			id, err := benchIDAt(uuidOf(player), slot)
			if err != nil {
				return err
			}
			screen := shelf.PriceScreen + ":" + id
			if err := w.open(screen, player); err != nil {
				return err
			}
			if w.status != 200 {
				return fmt.Errorf("open price screen of %s: status %d (%s)", player, w.status, w.body)
			}
			return w.click(screen, player, nil, shelf.PriceKeyPrefix+id+":withdraw")
		})

	sc.Step(`^the player "([^"]*)" clears the shelf$`, func(player string) error {
		// One withdraw per live row: the same path the player uses, one item at
		// a time. A bulk clear would be a second delivery mechanism to lose
		// items in.
		rows, err := pool.Query(ctx(), `
			SELECT id FROM shop.shelf_items
			WHERE seller_uuid = $1 AND removed_at IS NULL`, uuidOf(player))
		if err != nil {
			return err
		}
		var ids []string
		for rows.Next() {
			var id string
			if err := rows.Scan(&id); err != nil {
				rows.Close()
				return err
			}
			ids = append(ids, id)
		}
		rows.Close()
		for _, id := range ids {
			screen := shelf.PriceScreen + ":" + id
			if err := w.open(screen, player); err != nil {
				return err
			}
			if w.status != 200 {
				return fmt.Errorf("open price screen of %s: status %d (%s)", player, w.status, w.body)
			}
			if err := w.click(screen, player, nil,
				shelf.PriceKeyPrefix+id+":withdraw"); err != nil {
				return err
			}
		}
		return nil
	})

	/* --------------------------------------------------------- navigation */

	sc.Step(`^the open menu is the screen "([^"]*)"$`, func(base string) error {
		gotBase, _ := splitScreen(w.render.Screen)
		if gotBase != base {
			return fmt.Errorf("open screen %q (base %q), expected base %q",
				w.render.Screen, gotBase, base)
		}
		return nil
	})

	sc.Step(`^the response tells to open the guide$`, func() error {
		if w.result.Guide == "" {
			return fmt.Errorf("answer does not open a guide: %s", w.body)
		}
		return nil
	})

	/* ----------------------------------------------------------- native chest */

	sc.Step(`^the player "([^"]*)" queries the items of the native chest$`, func(player string) error {
		req, err := http.NewRequest(http.MethodGet,
			w.server.URL+"/v1/storage?uuid="+url.QueryEscape(uuidOf(player))+"&name="+url.QueryEscape(player), nil)
		if err != nil {
			return err
		}
		req.Header.Set("X-Api-Key", apiKey)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			return err
		}
		defer resp.Body.Close()
		w.status = resp.StatusCode
		w.body, _ = io.ReadAll(resp.Body)
		return nil
	})

	sc.Step(`^the chest items response is (\d+)$`, func(code int) error {
		if w.status != code {
			return fmt.Errorf("expected status %d, got %d: %s", code, w.status, string(w.body))
		}
		return nil
	})

	sc.Step(`^the chest version is (\d+)$`, func(version int) error {
		var resp struct {
			Version int `json:"version"`
		}
		if err := json.Unmarshal(w.body, &resp); err != nil {
			return fmt.Errorf("unmarshal storage resp: %w", err)
		}
		if resp.Version != version {
			return fmt.Errorf("expected version %d, got %d", version, resp.Version)
		}
		return nil
	})

	sc.Step(`^the native chest has the item "([^"]*)" with (\d+) units in slot (\d+)$`,
		func(material string, qty, slot int) error {
			var resp struct {
				Slots []struct {
					Slot     int    `json:"slot"`
					Material string `json:"material"`
					Qty      int    `json:"qty"`
				} `json:"slots"`
			}
			if err := json.Unmarshal(w.body, &resp); err != nil {
				return fmt.Errorf("unmarshal storage resp: %w", err)
			}
			for _, s := range resp.Slots {
				if s.Slot == slot {
					if !strings.EqualFold(s.Material, material) || s.Qty != qty {
						return fmt.Errorf("slot %d has %s x%d, expected %s x%d",
							slot, s.Material, s.Qty, material, qty)
					}
					return nil
				}
			}
			return fmt.Errorf("slot %d not found in response: %s", slot, string(w.body))
		})

	sc.Step(`^the player "([^"]*)" syncs the native chest version (\d+) with the items:$`,
		func(player string, version int, table *godog.Table) error {
			return w.syncNativeStorage(player, version, table)
		})

	sc.Step(`^the player "([^"]*)" tries to sync the native chest old version (\d+) with the items:$`,
		func(player string, version int, table *godog.Table) error {
			return w.syncNativeStorage(player, version, table)
		})

	sc.Step(`^the player "([^"]*)" syncs the native chest version (\d+) with the invalid items:$`,
		func(player string, version int, table *godog.Table) error {
			return w.syncNativeStorage(player, version, table)
		})

	sc.Step(`^the sync status is (\d+)$`, func(code int) error {
		if w.status != code {
			return fmt.Errorf("expected sync status %d, got %d: %s", code, w.status, string(w.body))
		}
		return nil
	})

	sc.Step(`^the chest version of "([^"]*)" becomes (\d+)$`, func(player string, version int) error {
		var got int
		err := pool.QueryRow(ctx(), `SELECT version FROM storage.virtual_state WHERE player_uuid = $1`, uuidOf(player)).Scan(&got)
		if err != nil {
			return fmt.Errorf("query version: %w", err)
		}
		if got != version {
			return fmt.Errorf("expected version %d, got %d", version, got)
		}
		return nil
	})

	sc.Step(`^the chest version of "([^"]*)" stays (\d+)$`, func(player string, version int) error {
		var got int
		err := pool.QueryRow(ctx(), `SELECT version FROM storage.virtual_state WHERE player_uuid = $1`, uuidOf(player)).Scan(&got)
		if err != nil {
			// if it has not been created yet, the default version is 1
			got = 1
		}
		if got != version {
			return fmt.Errorf("expected version %d, got %d", version, got)
		}
		return nil
	})

	sc.Step(`^the chest of "([^"]*)" does not have the old item in slot (\d+)$`, func(player string, slot int) error {
		var material string
		err := pool.QueryRow(ctx(), `
			SELECT material FROM storage.virtual_slots
			WHERE player_uuid = $1 AND slot = $2 AND removed_at IS NULL`, uuidOf(player), slot).Scan(&material)
		if err != nil {
			return fmt.Errorf("no live row in slot %d: %w", slot, err)
		}
		if strings.EqualFold(material, "diamond") {
			return fmt.Errorf("slot %d still holds the old diamond", slot)
		}
		return nil
	})

	sc.Step(`^the chest audit log of "([^"]*)" has (\d+) entries of "([^"]*)"$`,
		func(player string, count int, action string) error {
			var got int
			err := pool.QueryRow(ctx(), `
				SELECT count(*) FROM ops.audit_journal
				WHERE source = 'app' AND row_key = $1 AND entity = $2`, uuidOf(player), action).Scan(&got)
			if err != nil {
				return err
			}
			if got != count {
				return fmt.Errorf("expected %d audit logs for %s, got %d", count, action, got)
			}
			return nil
		})

	sc.Step(`^the response mentions "([^"]*)"$`, func(text string) error {
		if !strings.Contains(string(w.body), text) {
			return fmt.Errorf("expected body to contain %q, got: %s", text, string(w.body))
		}
		return nil
	})

	sc.Step(`^the chest of "([^"]*)" keeps (\d+) units of "([^"]*)"$`,
		func(player string, expectedQty int, material string) error {
			units, err := chestUnits(uuidOf(player), material)
			if err != nil {
				return err
			}
			if units != expectedQty {
				return fmt.Errorf("expected %d units of %s, got %d", expectedQty, material, units)
			}
			return nil
		})

	sc.Step(`^the chest of "([^"]*)" does not have "([^"]*)"$`, func(player, material string) error {
		units, err := chestUnits(uuidOf(player), material)
		if err != nil {
			return err
		}
		if units > 0 {
			return fmt.Errorf("expected 0 units of %s, got %d", material, units)
		}
		return nil
	})

	/* ----------------------------------------- screens enabled by configuration */

	/* -------------------------------------------------------- native shelf */

	sc.Step(`^the player "([^"]*)" queries the items of the native shelf$`, func(player string) error {
		req, err := http.NewRequest(http.MethodGet,
			w.server.URL+"/v1/shelf?uuid="+url.QueryEscape(uuidOf(player)), nil)
		if err != nil {
			return err
		}
		req.Header.Set("X-Api-Key", apiKey)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			return err
		}
		defer resp.Body.Close()
		w.status = resp.StatusCode
		w.body, _ = io.ReadAll(resp.Body)
		return nil
	})

	sc.Step(`^the shelf items response is (\d+)$`, func(code int) error {
		if w.status != code {
			return fmt.Errorf("expected status %d, got %d: %s", code, w.status, string(w.body))
		}
		return nil
	})

	sc.Step(`^the shelf version is (\d+)$`, func(version int) error {
		var resp struct {
			Version int `json:"version"`
		}
		if err := json.Unmarshal(w.body, &resp); err != nil {
			return fmt.Errorf("unmarshal shelf resp: %w", err)
		}
		if resp.Version != version {
			return fmt.Errorf("expected version %d, got %d", version, resp.Version)
		}
		return nil
	})

	sc.Step(`^the native shelf has the item "([^"]*)" with (\d+) units in slot (\d+)$`,
		func(material string, qty, slot int) error {
			var resp struct {
				Slots []struct {
					Slot     int    `json:"slot"`
					Material string `json:"material"`
					Qty      int    `json:"qty"`
				} `json:"slots"`
			}
			if err := json.Unmarshal(w.body, &resp); err != nil {
				return fmt.Errorf("unmarshal shelf resp: %w", err)
			}
			for _, s := range resp.Slots {
				if s.Slot == slot {
					if !strings.EqualFold(s.Material, material) || s.Qty != qty {
						return fmt.Errorf("slot %d has %s x%d, expected %s x%d",
							slot, s.Material, s.Qty, material, qty)
					}
					return nil
				}
			}
			return fmt.Errorf("slot %d not found in response: %s", slot, string(w.body))
		})

	sc.Step(`^the player "([^"]*)" syncs the native shelf version (\d+) with the items:$`,
		func(player string, version int, table *godog.Table) error {
			return w.syncNativeShelf(player, version, table)
		})

	sc.Step(`^the player "([^"]*)" tries to sync the native shelf old version (\d+) with the items:$`,
		func(player string, version int, table *godog.Table) error {
			return w.syncNativeShelf(player, version, table)
		})

	sc.Step(`^the player "([^"]*)" syncs the native shelf version (\d+) with the invalid items:$`,
		func(player string, version int, table *godog.Table) error {
			return w.syncNativeShelf(player, version, table)
		})

	sc.Step(`^the shelf version of "([^"]*)" becomes (\d+)$`, func(player string, version int) error {
		var got int
		err := pool.QueryRow(ctx(), `SELECT version FROM shop.shelf_state WHERE seller_uuid = $1`, uuidOf(player)).Scan(&got)
		if err != nil {
			return fmt.Errorf("query shelf version: %w", err)
		}
		if got != version {
			return fmt.Errorf("expected shelf version %d, got %d", version, got)
		}
		return nil
	})

	sc.Step(`^the shelf version of "([^"]*)" stays (\d+)$`, func(player string, version int) error {
		var got int
		err := pool.QueryRow(ctx(), `SELECT version FROM shop.shelf_state WHERE seller_uuid = $1`, uuidOf(player)).Scan(&got)
		if err != nil {
			got = 1
		}
		if got != version {
			return fmt.Errorf("expected shelf version %d, got %d", version, got)
		}
		return nil
	})

	sc.Step(`^the shelf of "([^"]*)" keeps (\d+) units of "([^"]*)"$`,
		func(player string, want int, material string) error {
			got, err := benchUnits(uuidOf(player), material)
			if err != nil {
				return err
			}
			if got != want {
				return fmt.Errorf("bench of %s has %d units of %s, expected %d",
					player, got, material, want)
			}
			return nil
		})

	sc.Step(`^the shelf of "([^"]*)" has no price in slot "([^"]*)"$`,
		func(player, slot string) error {
			id, err := benchIDAt(uuidOf(player), slot)
			if err != nil {
				return err
			}
			var got *int64
			if err := pool.QueryRow(ctx(),
				`SELECT unit_price FROM shop.shelf_items WHERE id = $1`, id).Scan(&got); err != nil {
				return err
			}
			if got != nil {
				return fmt.Errorf("bench row %q has price %d, expected none", id, *got)
			}
			return nil
		})
}

/* ------------------------------------------------------------------ helpers */

func splitScreen(id string) (string, string) {
	name, rest, found := strings.Cut(id, ":")
	if !found {
		return id, ""
	}
	return name, rest
}

func chestUnits(playerUUID, material string) (int, error) {
	var got int
	err := pool.QueryRow(context.Background(), `
		SELECT COALESCE(sum(qty), 0) FROM storage.virtual_slots
		WHERE player_uuid = $1 AND material = $2 AND removed_at IS NULL`,
		playerUUID, material).Scan(&got)
	return got, err
}

func chestSlots(playerUUID string) (int, error) {
	var got int
	err := pool.QueryRow(context.Background(), `
		SELECT count(*) FROM storage.virtual_slots
		WHERE player_uuid = $1 AND removed_at IS NULL`, playerUUID).Scan(&got)
	return got, err
}

func benchUnits(playerUUID, material string) (int, error) {
	var got int
	err := pool.QueryRow(context.Background(), `
		SELECT COALESCE(sum(qty), 0) FROM shop.shelf_items
		WHERE seller_uuid = $1 AND upper(material) = upper($2) AND removed_at IS NULL`,
		playerUUID, material).Scan(&got)
	return got, err
}

// benchIDAt returns the live row of a bench position. The slot column is the
// position the native chest uses; older rows are backfilled in creation order.
func benchIDAt(playerUUID, slot string) (string, error) {
	n, err := strconv.Atoi(slot)
	if err != nil {
		return "", err
	}
	rows, err := pool.Query(context.Background(), `
		SELECT id FROM shop.shelf_items
		WHERE seller_uuid = $1 AND removed_at IS NULL
		ORDER BY slot ASC, created_at ASC, id ASC`, playerUUID)
	if err != nil {
		return "", err
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return "", err
		}
		ids = append(ids, id)
	}
	if n < 0 || n >= len(ids) {
		return "", fmt.Errorf("bench of %s has no slot %d (%d rows)", playerUUID, n, len(ids))
	}
	return ids[n], nil
}

func (w *world) depositChest(player, material string, amount int) error {
	w.held = heldItem(material, amount)
	if err := w.open("storage", player); err != nil {
		return err
	}
	if err := w.click("storage", player, nil, storage.DepositKey); err != nil {
		return err
	}
	if w.result.OK {
		id, err := lastStorageRow(uuidOf(player))
		if err != nil {
			return err
		}
		w.lastStorageID = id
	}
	return nil
}

func (w *world) withdrawChest(player, slot string) error {
	if err := w.open("storage", player); err != nil {
		return err
	}
	if err := w.click("storage", player, nil, storage.SlotKeyPrefix+slot); err != nil {
		return err
	}
	if w.result.StorageID != "" {
		w.lastStorageID = w.result.StorageID
		w.withdrawalStorageID = w.result.StorageID
	}
	return nil
}

func (w *world) depositBench(player, material string, amount int) error {
	w.held = heldItem(material, amount)
	return w.depositBenchHeld(player)
}

// depositBenchHeld walks the real selling-chest flow with whatever item is in
// the player's hand, preserving the exact payload/name the plugin sent.
func (w *world) depositBenchHeld(player string) error {
	if w.held == nil {
		return fmt.Errorf("no item in hand to deposit on the bench")
	}
	item := ui.ChestItem{
		Slot:     0,
		Material: strings.ToUpper(strings.TrimSpace(w.held.Material)),
		Name:     w.held.Name,
		Data:     w.held.Data,
		Amount:   w.held.Amount,
	}
	if err := w.depositSellChest(player, []ui.ChestItem{item}); err != nil {
		return err
	}
	if w.result.OK {
		w.lastShelfID = newestShelfRow(uuidOf(player))
	}
	return nil
}

// newestShelfRow is the bench row a deposit just created.
func newestShelfRow(playerUUID string) string {
	var id string
	if err := pool.QueryRow(context.Background(), `
		SELECT id FROM shop.shelf_items
		WHERE seller_uuid = $1 AND removed_at IS NULL
		ORDER BY created_at DESC, id DESC LIMIT 1`, playerUUID).Scan(&id); err != nil {
		return ""
	}
	return id
}

// priceBench opens the price choice of one bench row, picks per-unit and
// answers the price through the chat/Bigorna prompt.
func (w *world) priceBench(player, slot, price string) error {
	return w.priceBenchPrompt(player, slot, price, shop.PriceUnit)
}

// setPriceAs answers the price prompt for a row the caller does NOT own. The
// screen click would refuse earlier; sending the prompt directly is the forged
// path that must be refused by the handler.
func (w *world) setPriceAs(player, id, price string) error {
	return w.answer(shelf.PriceScreen+":"+id, player, shelf.PriceKeyPrefix+id+":unit", price)
}

func (w *world) announceBench(player, slot, _ string) error {
	id, err := benchIDAt(uuidOf(player), slot)
	if err != nil {
		return err
	}
	w.lastShelfID = id
	if err := w.open("shop_shelf", player); err != nil {
		return err
	}
	return w.click("shop_shelf", player, nil, shelf.ItemPrefix+id)
}

func (w *world) announceLast(player string) error {
	var id string
	err := pool.QueryRow(context.Background(), `
		SELECT id FROM shop.shelf_items
		WHERE seller_uuid = $1 AND removed_at IS NULL
		ORDER BY created_at DESC, id DESC LIMIT 1`, uuidOf(player)).Scan(&id)
	if err != nil {
		return fmt.Errorf("no live bench row of %s: %w", player, err)
	}
	w.lastShelfID = id
	if err := w.open("shop_shelf", player); err != nil {
		return err
	}
	return w.click("shop_shelf", player, nil, shelf.ItemPrefix+id)
}

// trimStorage reports that the deposit removed fewer units than promised: the
// compensation the plugin calls when the stack is no longer whole in the
// inventory.
func (w *world) trimStorage(taken int) error {
	return w.trimStorageAs(w.lastStorageID, taken, uuidOf("Alex"))
}

func (w *world) trimStorageAs(id string, taken int, caller string) error {
	outcome, err := w.bus.Send(context.Background(),
		storage.TrimCommand{StorageID: id, Taken: taken, CallerUUID: caller})
	if err != nil {
		return err
	}
	result, ok := outcome.Result.(ui.Result)
	if !ok {
		return fmt.Errorf("trim returned %T", outcome.Result)
	}
	w.result = result
	return nil
}

func (w *world) trimShelf(taken int) error {
	if w.lastShelfID == "" {
		return fmt.Errorf("no bench row was deposited")
	}
	outcome, err := w.bus.Send(context.Background(),
		shelf.TrimCommand{ShelfID: w.lastShelfID, Taken: taken, CallerUUID: uuidOf("Alex")})
	if err != nil {
		return err
	}
	result, ok := outcome.Result.(ui.Result)
	if !ok {
		return fmt.Errorf("trim returned %T", outcome.Result)
	}
	w.result = result
	return nil
}

// lastStorageRow is the newest live slot of one player.
func lastStorageRow(playerUUID string) (string, error) {
	var id string
	err := pool.QueryRow(context.Background(), `
		SELECT id FROM storage.virtual_slots
		WHERE player_uuid = $1 AND removed_at IS NULL
		ORDER BY created_at DESC, id DESC LIMIT 1`, playerUUID).Scan(&id)
	if err != nil {
		return "", fmt.Errorf("no live chest row for %s: %w", playerUUID, err)
	}
	return id, nil
}

func (w *world) restoreStorage(id, caller string) error {
	outcome, err := w.bus.Send(context.Background(),
		storage.RestoreCommand{StorageID: id, CallerUUID: caller})
	if err != nil {
		return err
	}
	result, ok := outcome.Result.(ui.Result)
	if !ok {
		return fmt.Errorf("restore returned %T", outcome.Result)
	}
	w.result = result
	return nil
}

func (w *world) syncNativeStorage(player string, version int, table *godog.Table) error {
	type itemReq struct {
		Slot     int    `json:"slot"`
		Material string `json:"material"`
		Name     string `json:"name"`
		Data     string `json:"data"`
		Qty      int    `json:"qty"`
	}
	var slots []itemReq
	for i, row := range table.Rows {
		if i == 0 {
			continue
		}
		slot, _ := strconv.Atoi(row.Cells[0].Value)
		mat := row.Cells[1].Value
		name := row.Cells[2].Value
		qty, _ := strconv.Atoi(row.Cells[3].Value)
		slots = append(slots, itemReq{
			Slot:     slot,
			Material: mat,
			Name:     name,
			Data:     itemPayload(mat),
			Qty:      qty,
		})
	}
	body, _ := json.Marshal(map[string]any{
		"player": map[string]string{
			"uuid": uuidOf(player),
			"name": player,
		},
		"version": version,
		"slots":   slots,
	})
	req, err := http.NewRequest(http.MethodPost, w.server.URL+"/v1/storage/sync", strings.NewReader(string(body)))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Api-Key", apiKey)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	w.status = resp.StatusCode
	w.body, _ = io.ReadAll(resp.Body)
	return nil
}

// Silence the unused import if the shop module stops being referenced here.
var _ = shop.MaxStack

// syncNativeShelf posts the same body shape as the chest, to /v1/shelf/sync.
func (w *world) syncNativeShelf(player string, version int, table *godog.Table) error {
	type itemReq struct {
		Slot     int    `json:"slot"`
		Material string `json:"material"`
		Name     string `json:"name"`
		Data     string `json:"data"`
		Qty      int    `json:"qty"`
	}
	var slots []itemReq
	for i, row := range table.Rows {
		if i == 0 {
			continue
		}
		slot, _ := strconv.Atoi(row.Cells[0].Value)
		mat := row.Cells[1].Value
		name := row.Cells[2].Value
		qty, _ := strconv.Atoi(row.Cells[3].Value)
		slots = append(slots, itemReq{
			Slot:     slot,
			Material: mat,
			Name:     name,
			Data:     itemPayload(mat),
			Qty:      qty,
		})
	}
	body, _ := json.Marshal(map[string]any{
		"player": map[string]string{
			"uuid": uuidOf(player),
			"name": player,
		},
		"version": version,
		"slots":   slots,
	})
	req, err := http.NewRequest(http.MethodPost, w.server.URL+"/v1/shelf/sync", strings.NewReader(string(body)))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Api-Key", apiKey)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	w.status = resp.StatusCode
	w.body, _ = io.ReadAll(resp.Body)
	return nil
}
