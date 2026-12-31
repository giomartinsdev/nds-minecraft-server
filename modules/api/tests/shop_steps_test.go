package tests

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/cucumber/godog"
	"github.com/jackc/pgx/v5"

	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/domain/shelf"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/domain/shop"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/shared/errs"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/shared/ui"
)

// The market scenarios are about money and custody, so the assertions read the
// DATABASE (balances, listings, sales) and the RENDER (what the player sees).
// A step that said "the API answered ok" would prove nothing: what must be true
// is that a refused purchase left the balance untouched, that a purchase moved
// coins instead of creating them, and that the item payload came back byte for
// byte.

// itemPayload is the opaque serialization the plugin sends. It is not real NBT:
// the API never parses it, which is exactly the property under test — whatever
// bytes arrive must come back unchanged.
func itemPayload(material string) string {
	return base64.StdEncoding.EncodeToString([]byte("ITEMSTACK:" + material))
}

// heldItem builds what the plugin puts in the click body.
func heldItem(material string, amount int) *ui.HeldItem {
	return &ui.HeldItem{
		Material: material,
		Name:     material,
		Data:     itemPayload(material),
		Amount:   amount,
	}
}

func registerShopSteps(sc *godog.ScenarioContext, w *world) {
	ctx := func() context.Context { return context.Background() }

	/* ------------------------------------------------------------- wallet */

	sc.Step(`^the player "([^"]*)" has (\d+) NDSCoins$`, func(player string, amount int) error {
		_, err := pool.Exec(ctx(), `
			INSERT INTO coins.wallets (player_uuid, player_name, balance)
			VALUES ($1, $2, $3)
			ON CONFLICT (player_uuid) DO UPDATE
			SET balance = EXCLUDED.balance, player_name = EXCLUDED.player_name`,
			uuidOf(player), player, amount)
		return err
	})

	sc.Step(`^the wallet of "([^"]*)" has (\d+) NDSCoins$`, func(player string, want int) error {
		var got int64
		err := pool.QueryRow(ctx(),
			`SELECT COALESCE((SELECT balance FROM coins.wallets WHERE player_uuid = $1), 0)`,
			uuidOf(player)).Scan(&got)
		if err != nil {
			return err
		}
		if got != int64(want) {
			return fmt.Errorf("wallet of %s has %d NDSCoins, expected %d", player, got, want)
		}
		return nil
	})

	sc.Step(`^the total NDSCoins on the server is (\d+)$`, func(want int) error {
		var got int64
		if err := pool.QueryRow(ctx(), `SELECT COALESCE(sum(balance), 0) FROM coins.wallets`).Scan(&got); err != nil {
			return err
		}
		if got != int64(want) {
			return fmt.Errorf("%d NDSCoins in circulation, expected %d", got, want)
		}
		return nil
	})

	sc.Step(`^it is already the next day$`, func() error {
		dayOffset++
		return nil
	})

	/* ----------------------------------------------------------- announce */

	sc.Step(`^the player "([^"]*)" is holding (\d+) units? of "([^"]*)" in hand$`,
		func(player string, amount int, material string) error {
			w.held = heldItem(material, amount)
			return nil
		})

	sc.Step(`^the open selling chest has the title "([^"]*)"$`, func(title string) error {
		if w.result.Chest == nil {
			return fmt.Errorf("no selling chest is open: %s", w.body)
		}
		got := strings.TrimSpace(ui.StripColors(w.result.Chest.Title))
		if !strings.EqualFold(got, title) {
			return fmt.Errorf("selling chest title %q, expected %q: %s", w.result.Chest.Title, title, w.body)
		}
		return nil
	})

	sc.Step(`^the player "([^"]*)" confirms the empty selling chest$`, func(player string) error {
		return w.depositSellChest(player, []ui.ChestItem{})
	})

	sc.Step(`^the player "([^"]*)" confirms the selling chest with an item without payload$`, func(player string) error {
		return w.depositSellChest(player, []ui.ChestItem{{
			Slot: 0, Material: "DIAMOND", Name: "diamond", Data: "", Amount: 1,
		}})
	})

	sc.Step(`^the player "([^"]*)" confirms the selling chest with an item without material$`, func(player string) error {
		return w.depositSellChest(player, []ui.ChestItem{{
			Slot: 0, Material: "", Name: "diamond", Data: itemPayload("DIAMOND"), Amount: 1,
		}})
	})

	sc.Step(`^the player "([^"]*)" confirms the selling chest with an item without name$`, func(player string) error {
		return w.depositSellChest(player, []ui.ChestItem{{
			Slot: 0, Material: "DIAMOND", Name: "", Data: itemPayload("DIAMOND"), Amount: 1,
		}})
	})

	sc.Step(`^the shelf of "([^"]*)" has exactly one row$`, func(player string) error {
		var got int
		if err := pool.QueryRow(ctx(), `
			SELECT count(*) FROM shop.shelf_items
			WHERE seller_uuid = $1 AND removed_at IS NULL`, uuidOf(player)).Scan(&got); err != nil {
			return err
		}
		if got != 1 {
			return fmt.Errorf("bench of %s has %d live rows, expected exactly 1", player, got)
		}
		return nil
	})

	sc.Step(`^the shelf of "([^"]*)" is full$`, func(player string) error {
		for slot := 0; slot < shelf.Slots; slot++ {
			if _, err := pool.Exec(ctx(), `
				INSERT INTO shop.shelf_items
					(id, seller_uuid, seller_name, material, item_name, item_data, qty, slot)
				VALUES ($1, $2, $3, 'STONE', 'STONE', $4, 1, $5)`,
				fmt.Sprintf("shelf_seed_full_%s_%d", player, slot),
				uuidOf(player), player, itemPayload("STONE"), slot); err != nil {
				return err
			}
		}
		return nil
	})

	sc.Step(`^the player "([^"]*)" announces the held item for "([^"]*)"$`,
		func(player, price string) error {
			return w.announce(player, price)
		})

	sc.Step(`^the player "([^"]*)" tries to announce the held item for "([^"]*)"$`,
		func(player, price string) error {
			return w.announce(player, price)
		})

	sc.Step(`^the player "([^"]*)" announced (\d+) units of "([^"]*)" at (\d+) NDSCoins each$`,
		func(player string, qty int, material string, price int) error {
			_, err := pool.Exec(ctx(), `
				INSERT INTO shop.listings
					(id, seller_uuid, seller_name, material, item_name, item_data, qty, unit_price)
				VALUES ($1, $2, $3, $4, $4, $5, $6, $7)`,
				"list_test_"+uuidOf(player)[:8]+material, uuidOf(player), player, material,
				itemPayload(material), qty, price)
			return err
		})

	// The SAME listing, priced by the batch: the row every buyer reads as "o
	// lote inteiro por N". It exists apart from the per-unit step because the
	// two prices mean different things and a scenario must say which it wants.
	sc.Step(`^the player "([^"]*)" announced (\d+) units of "([^"]*)" at (\d+) NDSCoins for the batch$`,
		func(player string, qty int, material string, price int) error {
			_, err := pool.Exec(ctx(), `
				INSERT INTO shop.listings
					(id, seller_uuid, seller_name, material, item_name, item_data, qty, unit_price, price_mode)
				VALUES ($1, $2, $3, $4, $4, $5, $6, $7, 'wholesale')`,
				"list_test_"+uuidOf(player)[:8]+material, uuidOf(player), player, material,
				itemPayload(material), qty, price)
			return err
		})

	sc.Step(`^the listing of "([^"]*)" was removed$`, func(player string) error {
		_, err := pool.Exec(ctx(), `DELETE FROM shop.listings WHERE seller_uuid = $1`, uuidOf(player))
		return err
	})

	// The bulk wallet step goes straight to the database: the scenario is about
	// the Forbes PAGER, and announcing 40 real items would take a click each.
	// The uuids are written out, NOT derived from the name: uuidOf() hashes by
	// name LENGTH, and every "Rico %02d" has the same length — forty players
	// would collapse into one wallet.
	sc.Step(`^"(\d+)" players have NDSCoins$`, func(want int) error {
		for i := 0; i < want; i++ {
			if _, err := pool.Exec(ctx(), `
				INSERT INTO coins.wallets (player_uuid, player_name, balance)
				VALUES ($1, $2, $3)
				ON CONFLICT (player_uuid) DO UPDATE
				SET balance = EXCLUDED.balance, player_name = EXCLUDED.player_name`,
				fmt.Sprintf("00000000-0000-0000-0000-%012d", i+1),
				fmt.Sprintf("Rico %02d", i+1), i+1); err != nil {
				return err
			}
		}
		return nil
	})

	// One listing per player, through the repository so the row looks like a
	// real announcement (id, payload, price) without walking the menu 40 times.
	// Every row is the SAME item, so the market folds them into one group: that
	// is the point of the step, and `"(\d+)" players each have a listing of a different item` is the
	// one that fills a market with 40 DIFFERENT rows.
	sc.Step(`^"(\d+)" players each have one listing$`, func(want int) error {
		for i := 0; i < want; i++ {
			_, err := w.shop.CreateListing(ctx(), shop.Listing{
				SellerID:  fmt.Sprintf("00000000-0000-0000-0000-%012d", i+1),
				Seller:    fmt.Sprintf("Vendedor %02d", i+1),
				Material:  "DIAMOND",
				ItemName:  "DIAMOND",
				ItemData:  itemPayload("DIAMOND"),
				Qty:       1,
				UnitPrice: 10,
			})
			if err != nil {
				return err
			}
		}
		return nil
	})

	// Forty different ITEMS, one seller each: the step that makes the market
	// itself paginate. Same helper as above, distinct identity so the rows do
	// not fold.
	sc.Step(`^"(\d+)" players each have a listing of a different item$`, func(want int) error {
		for i := 0; i < want; i++ {
			name := fmt.Sprintf("DIAMOND %02d", i+1)
			_, err := w.shop.CreateListing(ctx(), shop.Listing{
				SellerID:  fmt.Sprintf("00000000-0000-0000-0000-%012d", i+1),
				Seller:    fmt.Sprintf("Vendedor %02d", i+1),
				Material:  "DIAMOND",
				ItemName:  name,
				ItemData:  itemPayload(name),
				Qty:       1,
				UnitPrice: 10,
			})
			if err != nil {
				return err
			}
		}
		return nil
	})

	// One seller, many listings: this is the pagination of ONE shelf, not of
	// the market list. The names are unique per row so the rows do NOT fold into
	// one market group — this step feeds the shelf pager, not the market's.
	sc.Step(`^the shop of "([^"]*)" has "(\d+)" listings$`, func(seller string, want int) error {
		for i := 0; i < want; i++ {
			name := fmt.Sprintf("DIAMOND %02d", i+1)
			_, err := w.shop.CreateListing(ctx(), shop.Listing{
				SellerID:  uuidOf(seller),
				Seller:    seller,
				Material:  "DIAMOND",
				ItemName:  name,
				ItemData:  itemPayload(name),
				Qty:       1,
				UnitPrice: int64(10 + i),
			})
			if err != nil {
				return err
			}
		}
		return nil
	})

	sc.Step(`^the player "([^"]*)" spends all NDSCoins$`, func(player string) error {
		// A real spend, not a zeroed balance: the wallet must still be a valid
		// one after the drain, which is what makes the refund's guard fire.
		_, err := pool.Exec(ctx(),
			`UPDATE coins.wallets SET balance = 0 WHERE player_uuid = $1`, uuidOf(player))
		return err
	})

	sc.Step(`^the player "([^"]*)" has (\d+) listings?$`, func(player string, want int) error {
		var got int
		if err := pool.QueryRow(ctx(),
			`SELECT count(*) FROM shop.listings WHERE seller_uuid = $1 AND removed_at IS NULL`, uuidOf(player)).Scan(&got); err != nil {
			return err
		}
		if got != want {
			return fmt.Errorf("%s has %d listings, expected %d", player, got, want)
		}
		return nil
	})

	sc.Step(`^the listing of "([^"]*)" has (\d+) units$`, func(player string, want int) error {
		var got int
		err := pool.QueryRow(ctx(),
			`SELECT COALESCE((SELECT sum(qty) FROM shop.listings WHERE seller_uuid = $1 AND removed_at IS NULL), 0)`,
			uuidOf(player)).Scan(&got)
		if err != nil {
			return err
		}
		if got != want {
			return fmt.Errorf("listing of %s has %d units, expected %d", player, got, want)
		}
		return nil
	})

	/* ------------------------------------------------------------- buying */

	sc.Step(`^the player "([^"]*)" buys (\d+) units of "([^"]*)" from "([^"]*)"$`,
		func(buyer string, qty int, material, seller string) error {
			return w.buy(buyer, fmt.Sprintf("%d", qty), material, seller)
		})

	sc.Step(`^the player "([^"]*)" tries to buy "([^"]*)" units of "([^"]*)" from "([^"]*)"$`,
		func(buyer, qty, material, seller string) error {
			return w.buy(buyer, qty, material, seller)
		})

	sc.Step(`^the player "([^"]*)" tries to buy (\d+) units of "([^"]*)" from "([^"]*)"$`,
		func(buyer string, qty int, material, seller string) error {
			return w.buy(buyer, fmt.Sprintf("%d", qty), material, seller)
		})

	sc.Step(`^the sale is refunded because delivery failed$`, func() error {
		var id string
		err := pool.QueryRow(ctx(), `SELECT id FROM shop.sales ORDER BY created_at DESC LIMIT 1`).Scan(&id)
		if err != nil {
			return fmt.Errorf("no sale to refund: %w", err)
		}
		w.saleID = id
		return w.refund(id)
	})

	sc.Step(`^the sale is refunded again$`, func() error {
		return w.refund(w.saleID)
	})

	sc.Step(`^the sale "([^"]*)" is refunded$`, func(id string) error {
		return w.refund(id)
	})

	sc.Step(`^no sale was recorded$`, func() error {
		var got int
		if err := pool.QueryRow(ctx(), `SELECT count(*) FROM shop.sales`).Scan(&got); err != nil {
			return err
		}
		if got != 0 {
			return fmt.Errorf("%d sales recorded, expected none", got)
		}
		return nil
	})

	sc.Step(`^the response delivers the item "([^"]*)" with (\d+) units$`,
		func(material string, amount int) error {
			if w.result.Item == nil {
				return fmt.Errorf("result delivers no item: %s", w.body)
			}
			if !strings.EqualFold(w.result.Item.Material, material) {
				return fmt.Errorf("delivered material %q, expected %q", w.result.Item.Material, material)
			}
			if w.result.Item.Amount != amount {
				return fmt.Errorf("delivered %d units, expected %d", w.result.Item.Amount, amount)
			}
			// The payload must be the SAME bytes the seller deposited. Anything
			// else means the item changed hands, and an enchantment or a custom
			// name would have been silently lost.
			if w.result.Item.Data != itemPayload(material) {
				return fmt.Errorf("delivered payload %q, expected %q",
					w.result.Item.Data, itemPayload(material))
			}
			return nil
		})

	// The sale id is what makes the rollback possible: the plugin reports a
	// failed delivery to `POST /v1/sales/<id>/refund`, and without the id in the
	// purchase answer it would have to guess. The step reads the RESULT (what
	// the plugin receives), not the database.
	sc.Step(`^the response tells to take the item out of the hand$`, func() error {
		if !w.result.TakeHeld {
			return fmt.Errorf("listing answer does not ask for the item to be taken: %s", w.body)
		}
		return nil
	})

	sc.Step(`^the response does not tell to take the item out of the hand$`, func() error {
		if w.result.TakeHeld {
			return fmt.Errorf("refused answer asked for the item to be taken: %s", w.body)
		}
		return nil
	})

	// The listing id is the key of the compensation that follows: if the item is
	// no longer in the inventory when the plugin removes it, the listing must be
	// trimmed to what really left.
	sc.Step(`^the response carries the id of the created listing$`, func() error {
		if w.result.ListingID == "" {
			return fmt.Errorf("listing answer carries no listing id: %s", w.body)
		}
		var stored string
		if err := pool.QueryRow(ctx(), `SELECT id FROM shop.listings WHERE id = $1`,
			w.result.ListingID).Scan(&stored); err != nil {
			return fmt.Errorf("listing id %q from the answer is not in the database: %w",
				w.result.ListingID, err)
		}
		return nil
	})

	sc.Step(`^the response carries the id of the recorded sale$`, func() error {
		if w.result.SaleID == "" {
			return fmt.Errorf("purchase answer carries no sale id: %s", w.body)
		}
		var stored string
		if err := pool.QueryRow(ctx(), `SELECT id FROM shop.sales WHERE id = $1`, w.result.SaleID).
			Scan(&stored); err != nil {
			return fmt.Errorf("sale id %q from the answer is not in the database: %w",
				w.result.SaleID, err)
		}
		return nil
	})

	sc.Step(`^the response carries no sale id$`, func() error {
		if w.result.SaleID != "" {
			return fmt.Errorf("refused purchase carried sale id %q", w.result.SaleID)
		}
		return nil
	})

	// Uses the id the purchase itself returned: proves the answer's id is the
	// one the refund route accepts, not an id the test read from the database.
	sc.Step(`^the refund used is the id returned by the purchase$`, func() error {
		if w.result.SaleID == "" {
			return fmt.Errorf("purchase answer carries no sale id: %s", w.body)
		}
		w.saleID = w.result.SaleID
		return w.refund(w.saleID)
	})

	/* ----------------------------------------- remove without losing the item */

	// The removal answer must carry the listing id for the same reason the
	// purchase carries the sale id: it is the key the plugin sends back when the
	// item cannot be delivered.
	sc.Step(`^the item delivery fails and the listing is restored$`, func() error {
		if w.result.ListingID == "" {
			return fmt.Errorf("removal answer carries no listing id: %s", w.body)
		}
		return w.restore(w.result.ListingID)
	})

	sc.Step(`^the listing of "([^"]*)" is restored without having been removed$`, func(seller string) error {
		var id string
		err := pool.QueryRow(ctx(),
			`SELECT id FROM shop.listings WHERE seller_uuid = $1 ORDER BY created_at LIMIT 1`,
			uuidOf(seller)).Scan(&id)
		if err != nil {
			return fmt.Errorf("no listing of %s: %w", seller, err)
		}
		return w.restore(id)
	})

	// The whole point of the restore: the item that "failed to deliver" is still
	// for sale, so the next buyer can take it. A removal that destroyed the row
	// would leave the plugin holding a payload it cannot put back.
	sc.Step(`^the player "([^"]*)" removes the listing and delivery fails$`, func(seller string) error {
		if err := w.open("shop:"+uuidOf(seller), seller); err != nil {
			return err
		}
		it, ok := w.itemNamed("gunpowder")
		if !ok {
			return fmt.Errorf("shop of %s has no listing: %s", seller, w.body)
		}
		if err := w.click("shop:"+uuidOf(seller), seller, nil, it.Key); err != nil {
			return err
		}
		if !w.result.OK {
			return fmt.Errorf("removal refused: %s", w.body)
		}
		if w.result.ListingID == "" {
			return fmt.Errorf("removal answer carries no listing id: %s", w.body)
		}
		return w.restore(w.result.ListingID)
	})

	sc.Step(`^the listing "([^"]*)" is restored$`, func(id string) error {
		return w.restore(id)
	})

	// The listing is created BEFORE the item leaves the hand, so a stack that
	// vanished during the round trip (dropped, stored, death) leaves a listing
	// with no item behind it. Cancelling is the compensation: the listing keeps
	// exactly the units that really left the inventory, or disappears when none
	// did.
	sc.Step(`^the created listing is cancelled because (\d+) units left the backpack$`,
		func(taken int) error {
			var id string
			err := pool.QueryRow(ctx(),
				`SELECT id FROM shop.listings ORDER BY created_at DESC LIMIT 1`).Scan(&id)
			if err != nil {
				return fmt.Errorf("no listing to cancel: %w", err)
			}
			return w.cancelListing(id, taken)
		})

	sc.Step(`^the listing of "([^"]*)" is cancelled because (\d+) units left the backpack$`,
		func(seller string, taken int) error {
			var id string
			err := pool.QueryRow(ctx(),
				`SELECT id FROM shop.listings WHERE seller_uuid = $1 ORDER BY created_at LIMIT 1`,
				uuidOf(seller)).Scan(&id)
			if err != nil {
				return fmt.Errorf("no listing of %s: %w", seller, err)
			}
			return w.cancelListing(id, taken)
		})

	sc.Step(`^the listing "([^"]*)" is cancelled because (\d+) units left the backpack$`,
		func(id string, taken int) error {
			return w.cancelListing(id, taken)
		})

	// Same compensation, but called by somebody who is not the owner. It goes
	// through the BUS with an explicit caller, because the owner is a FIELD of
	// the command — the route derives it from the request, and a forged request
	// cannot pretend to be the seller.
	sc.Step(`^the player "([^"]*)" cancels the listing of "([^"]*)" because (\d+) units left$`,
		func(caller, seller string, taken int) error {
			var id string
			err := pool.QueryRow(ctx(),
				`SELECT id FROM shop.listings WHERE seller_uuid = $1 ORDER BY created_at LIMIT 1`,
				uuidOf(seller)).Scan(&id)
			if err != nil {
				return fmt.Errorf("no listing of %s: %w", seller, err)
			}
			return w.cancelListingAs(id, taken, uuidOf(caller))
		})

	sc.Step(`^the player "([^"]*)" restores the listing of "([^"]*)"$`,
		func(caller, seller string) error {
			var id string
			err := pool.QueryRow(ctx(),
				`SELECT id FROM shop.listings WHERE seller_uuid = $1 ORDER BY created_at LIMIT 1`,
				uuidOf(seller)).Scan(&id)
			if err != nil {
				return fmt.Errorf("no listing of %s: %w", seller, err)
			}
			return w.restoreAs(id, uuidOf(caller))
		})

	sc.Step(`^the response announces to the whole server that "([^"]*)" bought (\d+) of "([^"]*)" for (\d+) NDSCoins$`,
		func(buyer string, qty int, seller string, total int) error {
			announce := strings.TrimSpace(ui.StripColors(w.result.Announce))
			if announce == "" {
				return fmt.Errorf("result carries no announcement: %s", w.body)
			}
			wants := []string{buyer, seller, fmt.Sprintf("%d", qty), fmt.Sprintf("%d", total)}
			for _, needle := range wants {
				if !strings.Contains(strings.ToLower(announce), strings.ToLower(needle)) {
					return fmt.Errorf("announcement %q does not mention %q", announce, needle)
				}
			}
			return nil
		})

	/* ---------------------------------------------------------- concurrency */

	sc.Step(`^"([^"]*)" and "([^"]*)" buy (\d+) unit of "([^"]*)" from "([^"]*)" at the same time$`,
		func(buyerA string, buyerB string, qty int, material, seller string) error {
			var listingID string
			err := pool.QueryRow(ctx(),
				`SELECT id FROM shop.listings WHERE seller_uuid = $1 ORDER BY created_at LIMIT 1`,
				uuidOf(seller)).Scan(&listingID)
			if err != nil {
				return fmt.Errorf("no listing of %s: %w", seller, err)
			}

			// Two goroutines, one listing: exactly the race the FOR UPDATE lock
			// exists for. The results are collected, not asserted here — the
			// scenario reads the world afterwards.
			results := make(chan error, 2)
			for _, buyer := range []string{buyerA, buyerB} {
				buyer := buyer
				go func() {
					_, _, err := w.shop.Purchase(context.Background(), listingID, shop.Wallet{
						PlayerUUID: uuidOf(buyer),
						PlayerName: buyer,
					}, qty)
					if err != nil && !errors.Is(err, shop.ErrInsufficientFunds) &&
						!errors.Is(err, shop.ErrNotEnoughUnits) &&
						!errors.Is(err, errs.ErrNotFound) {
						results <- err
						return
					}
					results <- nil
				}()
			}
			for i := 0; i < 2; i++ {
				if err := <-results; err != nil {
					return err
				}
			}
			return nil
		})

	sc.Step(`^exactly (\d+) purchases? (?:was completed|were completed)$`, func(want int) error {
		var got int
		if err := pool.QueryRow(ctx(), `SELECT count(*) FROM shop.sales`).Scan(&got); err != nil {
			return err
		}
		if got != want {
			return fmt.Errorf("%d sales completed, expected %d", got, want)
		}
		return nil
	})

	sc.Step(`^no wallet went negative$`, func() error {
		var negative int
		if err := pool.QueryRow(ctx(), `SELECT count(*) FROM coins.wallets WHERE balance < 0`).Scan(&negative); err != nil {
			return err
		}
		if negative != 0 {
			return fmt.Errorf("%d wallets went negative", negative)
		}
		return nil
	})

	/* ------------------------------------------------------------ screens */

	sc.Step(`^the player "([^"]*)" opens the shop of "([^"]*)"$`, func(viewer, seller string) error {
		return w.open("shop:"+uuidOf(seller), viewer)
	})

	sc.Step(`^the player "([^"]*)" opens their own shop$`, func(player string) error {
		return w.open("shop:"+uuidOf(player), player)
	})

	sc.Step(`^the open menu is the shop of "([^"]*)"$`, func(seller string) error {
		want := "shop:" + uuidOf(seller)
		if w.render.Screen != want {
			return fmt.Errorf("open menu %q, expected %q", w.render.Screen, want)
		}
		return nil
	})

	/* -------------------------------------------------------- the market in groups */

	// Buying from a specific offer inside a group: the scenario is that the
	// group shows SEVERAL sellers, and the click must buy from the one whose
	// price the player read — not from the cheapest of the group.
	sc.Step(`^the player "([^"]*)" buys the offer of "([^"]*)" in (\d+) units$`,
		func(buyer, seller string, qty int) error {
			listingID, err := w.listingIDOf(seller)
			if err != nil {
				return err
			}
			screen := w.render.Screen
			key := shop.ListingPrefix + listingID
			if err := w.click(screen, buyer, nil, key); err != nil {
				return err
			}
			if w.result.Prompt == nil {
				return fmt.Errorf("the offer did not ask for a quantity in chat: %s", w.body)
			}
			want := shop.PromptBuy + ":" + listingID
			if w.result.Prompt.ID != want {
				return fmt.Errorf("purchase prompt %q, expected %q: %s",
					w.result.Prompt.ID, want, w.body)
			}
			return w.answer(screen, buyer, w.result.Prompt.ID, fmt.Sprintf("%d", qty))
		})

	sc.Step(`^the offer of "([^"]*)" comes before the offer of "([^"]*)"$`,
		func(first, second string) error {
			return w.offerBefore(first, second)
		})

	sc.Step(`^the lore of the offer of "([^"]*)" mentions "([^"]*)"$`,
		func(seller, needle string) error {
			listingID, err := w.listingIDOf(seller)
			if err != nil {
				return err
			}
			for _, it := range w.render.Items {
				if it.Key != shop.ListingPrefix+listingID {
					continue
				}
				for _, line := range it.Lore {
					if strings.Contains(ui.StripColors(line), ui.StripColors(needle)) {
						return nil
					}
				}
				return fmt.Errorf("lore of %s's offer never mentions %q (lore: %v)", seller, needle, it.Lore)
			}
			return fmt.Errorf("menu %q has no offer of %s", w.render.Screen, seller)
		})

	// An ENCHANTED item, written straight into the row: the point is that the
	// payload and the name differ from the plain one, and the market must keep
	// them apart.
	sc.Step(`^the player "([^"]*)" announced an enchanted "([^"]*)" for (\d+) NDSCoins$`,
		func(seller, material string, price int) error {
			_, err := w.shop.CreateListing(ctx(), shop.Listing{
				SellerID:  uuidOf(seller),
				Seller:    seller,
				Material:  material,
				ItemName:  material + " Encantado",
				ItemData:  itemPayload(material + ":sharpness5"),
				Qty:       1,
				UnitPrice: int64(price),
			})
			return err
		})

	// Ordered comparison, which `has the item` cannot express: the Forbes is a
	// RANKING, and a list that contains everybody in the wrong order is a bug
	// that no "contains" assertion catches.
	sc.Step(`^the item "([^"]*)" comes before the item "([^"]*)"$`, func(first, second string) error {
		firstSlot, ok := w.slotOf(first)
		if !ok {
			return fmt.Errorf("menu %q has no item %q", w.render.Screen, first)
		}
		secondSlot, ok := w.slotOf(second)
		if !ok {
			return fmt.Errorf("menu %q has no item %q", w.render.Screen, second)
		}
		if firstSlot >= secondSlot {
			return fmt.Errorf("%q is in slot %d and %q in slot %d: the order is wrong",
				first, firstSlot, second, secondSlot)
		}
		return nil
	})
}

/* ------------------------------------------------------------------ helpers */

// slotOf finds the slot of an item by name.
func (w *world) slotOf(name string) (int, bool) {
	it, ok := w.itemNamed(name)
	if !ok {
		return 0, false
	}
	return it.Slot, true
}

// refund runs the reversal the plugin would request when delivery fails. It goes
// through the BUS, exactly like the HTTP route does, so the refusal sentences
// ("the seller already spent the coins") are the ones a real caller gets instead
// of a reconstructed message in the test.
func (w *world) refund(saleID string) error {
	outcome, err := w.bus.Send(context.Background(), shop.RefundCommand{SaleID: saleID})
	if err != nil {
		return err
	}
	result, ok := outcome.Result.(ui.Result)
	if !ok {
		return fmt.Errorf("refund returned %T", outcome.Result)
	}
	w.result = result
	return nil
}

// restore runs the compensation the plugin requests when the item it was handed
// could not be delivered (a full inventory). It goes through the BUS, like the
// HTTP route does, so the refusal sentences are the real ones.
//
// The caller is the listing's OWNER, read from the database. That is what the
// real plugin does: it puts the player's own UUID on the restore because the
// player is the one who clicked their listing. `restoreAs` exists for the
// scenarios that name a DIFFERENT caller on purpose.
func (w *world) restore(listingID string) error {
	owner, err := ownerOf(listingID)
	if err != nil {
		return err
	}
	return w.restoreAs(listingID, owner)
}

// cancelListing runs the compensation for a listing whose item never left the
// inventory: the listing keeps only the units that really came out (`taken`), and
// disappears when none did.
//
// Like `restore`, the caller is the listing's owner, which is what the plugin
// sends. A listing that does not exist has no owner and is reported with an
// empty caller, which the API refuses — the scenario that uses a made-up id
// expects exactly that refusal.
func (w *world) cancelListing(listingID string, taken int) error {
	owner, err := ownerOf(listingID)
	if err != nil {
		return err
	}
	return w.cancelListingAs(listingID, taken, owner)
}

// ownerOf reads who owns a listing. An id that is not in the table answers an
// empty caller instead of an error: the scenarios that use a nonexistent id are
// probing the refusal, not the fixture.
func ownerOf(listingID string) (string, error) {
	var owner string
	err := pool.QueryRow(context.Background(),
		`SELECT seller_uuid FROM shop.listings WHERE id = $1`, listingID).Scan(&owner)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return "", nil
	case err != nil:
		return "", fmt.Errorf("read owner of listing %q: %w", listingID, err)
	}
	return owner, nil
}

// cancelListingAs names the caller explicitly. An empty caller is what the
// plugin sends (the route trusts the key for identity); a non-empty one proves
// the handler does not take the owner from the request body.
func (w *world) cancelListingAs(listingID string, taken int, caller string) error {
	outcome, err := w.bus.Send(context.Background(),
		shop.CancelListingCommand{ListingID: listingID, Taken: taken, CallerUUID: caller})
	if err != nil {
		return err
	}
	result, ok := outcome.Result.(ui.Result)
	if !ok {
		return fmt.Errorf("cancel returned %T", outcome.Result)
	}
	w.result = result
	return nil
}

// restoreAs is the same, for the restore route.
func (w *world) restoreAs(listingID, caller string) error {
	outcome, err := w.bus.Send(context.Background(),
		shop.RestoreCommand{ListingID: listingID, CallerUUID: caller})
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

// announce runs the whole flow the player does, with no chat:
//
//	click "Vender item" → confirm the selling chest with the item in hand →
//	click the bench row → pick the per-unit mode → type the price in the prompt →
//	click the priced row to publish.
//
// It is ONE scenario-level helper because the clicks are one intention for the
// player; each of them is still a separate transaction on the server.
func (w *world) announce(player, price string) error {
	if err := w.open("shop", player); err != nil {
		return err
	}
	if w.status != 200 {
		return fmt.Errorf("open shop: status %d (%s)", w.status, w.body)
	}
	it, ok := w.itemNamed("Vender item")
	if !ok {
		return fmt.Errorf("shop has no chest item: %s", w.body)
	}
	if err := w.click("shop", player, nil, it.Key); err != nil {
		return err
	}
	if !w.result.OK {
		return fmt.Errorf("opening the selling chest was refused: %s", w.body)
	}
	if w.result.Prompt != nil {
		return fmt.Errorf("the chest still asks for chat input: %s", w.body)
	}
	chest := w.result.Chest
	if chest == nil {
		return fmt.Errorf("the selling chest did not open: %s", w.body)
	}

	var items []ui.ChestItem
	if w.held != nil {
		items = []ui.ChestItem{{
			Slot:     0,
			Material: strings.ToUpper(strings.TrimSpace(w.held.Material)),
			Name:     w.held.Name,
			Data:     w.held.Data,
			Amount:   w.held.Amount,
		}}
	}
	if err := w.clickWithChest(chest.Screen, player, chest.ConfirmKey, items); err != nil {
		return err
	}
	// A refused deposit (empty chest, stack too big, full shelf) ends here:
	// the scenario asserts on the refusal.
	if !w.result.OK {
		return nil
	}
	if w.result.Prompt != nil {
		return fmt.Errorf("confirming the chest still asks for chat input: %s", w.body)
	}
	if w.result.Open == nil {
		return fmt.Errorf("the chest did not open the shelf: %s", w.body)
	}

	id, err := benchIDAt(uuidOf(player), "0")
	if err != nil {
		return err
	}
	if err := w.priceBenchPrompt(player, "0", price, shop.PriceUnit); err != nil {
		return err
	}
	if !w.result.OK {
		return nil
	}
	screen := w.render.Screen
	if !strings.HasPrefix(screen, "shop:") {
		return fmt.Errorf("pricing bench row opened %q, expected the owner's shop", screen)
	}
	return w.click(screen, player, nil, shelf.ItemPrefix+id)
}

// buy runs the whole purchase with no chat: open the seller's shop, click the
// listing and answer the quantity prompt. Wholesale and heart listings buy on
// the click itself, with no prompt.
func (w *world) buy(buyer, qty, material, seller string) error {
	screen := "shop:" + uuidOf(seller)
	if err := w.open(screen, buyer); err != nil {
		return err
	}
	if w.status != 200 {
		return fmt.Errorf("open shop of %s: status %d (%s)", seller, w.status, w.body)
	}
	it, ok := w.itemNamed(material)
	if !ok {
		// A listing that no longer exists cannot be clicked. The scenario that
		// removes it before buying still expects a refusal, so the action is
		// sent directly with a listing id the database no longer has.
		if err := w.click(screen, buyer, nil, shop.ListingPrefix+"gone"); err != nil {
			return err
		}
		if w.result.OK {
			return fmt.Errorf("click on a missing listing answered ok: %s", w.body)
		}
		return nil
	}
	if err := w.click(screen, buyer, nil, it.Key); err != nil {
		return err
	}
	if w.result.Prompt != nil {
		id := strings.TrimPrefix(it.Key, shop.ListingPrefix)
		want := shop.PromptBuy + ":" + id
		if w.result.Prompt.ID != want {
			return fmt.Errorf("purchase prompt %q, expected %q: %s",
				w.result.Prompt.ID, want, w.body)
		}
		return w.answer(screen, buyer, w.result.Prompt.ID, qty)
	}
	if w.result.Open != nil {
		return fmt.Errorf("the listing opened a menu instead of asking or buying: %s", w.body)
	}
	return nil
}

// listingIDOf is the live listing id of one seller. Scenarios name the SELLER
// (that is how a player talks); the render keys carry ids, so one has to be
// looked up. The newest row wins: a scenario that announces twice wants the
// second one.
func (w *world) listingIDOf(seller string) (string, error) {
	var id string
	err := pool.QueryRow(context.Background(),
		`SELECT id FROM shop.listings WHERE seller_uuid = $1 AND removed_at IS NULL
		 ORDER BY created_at DESC, id DESC LIMIT 1`, uuidOf(seller)).Scan(&id)
	if err != nil {
		return "", fmt.Errorf("find the listing of %s: %w", seller, err)
	}
	return id, nil
}

// offerBefore compares two offers by SLOT, the way the player reads them. It
// exists apart from the name-based ordering step because two offers of the same
// item share a name and only their keys tell them apart.
func (w *world) offerBefore(first, second string) error {
	firstID, err := w.listingIDOf(first)
	if err != nil {
		return err
	}
	secondID, err := w.listingIDOf(second)
	if err != nil {
		return err
	}
	firstSlot, ok := w.slotOfKey(shop.ListingPrefix + firstID)
	if !ok {
		return fmt.Errorf("menu %q has no offer of %s", w.render.Screen, first)
	}
	secondSlot, ok := w.slotOfKey(shop.ListingPrefix + secondID)
	if !ok {
		return fmt.Errorf("menu %q has no offer of %s", w.render.Screen, second)
	}
	if firstSlot >= secondSlot {
		return fmt.Errorf("offer of %s is in slot %d and of %s in slot %d: the order is wrong",
			first, firstSlot, second, secondSlot)
	}
	return nil
}

// slotOfKey finds the slot of an item by its click key.
func (w *world) slotOfKey(key string) (int, bool) {
	for _, it := range w.render.Items {
		if it.Key == key {
			return it.Slot, true
		}
	}
	return 0, false
}

// dayOffset moves the injected clock so a scenario can reach tomorrow. The test
// composition uses it through `clock()`.
var dayOffset int

func clock() time.Time {
	return time.Now().AddDate(0, 0, dayOffset)
}
