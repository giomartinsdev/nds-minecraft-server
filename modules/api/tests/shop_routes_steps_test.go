package tests

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/cucumber/godog"

	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/domain/shelf"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/domain/shop"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/shared/ui"
)

// registerShopRouteSteps wires the HTTP-level attacks.
//
// These scenarios POST to the REAL router with the REAL API key, instead of
// sending commands through the bus like `shop.feature` does. The difference is
// not style: `caller`, `taken` and the 401 come from the handler and the
// middleware, and a test that starts after them cannot see either.
func registerShopRouteSteps(sc *godog.ScenarioContext, w *world) {
	ctx := func() context.Context { return context.Background() }

	/* ------------------------------------------------------------ helpers */

	// latestListing reads the newest listing of a seller. `includeRemoved`
	// exists because restore/deleted cases need the id of a row that is out of
	// custody, while the buy prompt needs one that is still on the shelf.
	latestListing := func(seller string, includeRemoved bool) (string, error) {
		var id string
		query := `SELECT id FROM shop.listings WHERE seller_uuid = $1
		          ORDER BY created_at DESC LIMIT 1`
		if !includeRemoved {
			query = `SELECT id FROM shop.listings WHERE seller_uuid = $1
			         AND removed_at IS NULL ORDER BY created_at DESC LIMIT 1`
		}
		err := pool.QueryRow(ctx(), query, uuidOf(seller)).Scan(&id)
		if err != nil {
			return "", fmt.Errorf("no listing of %s: %w", seller, err)
		}
		return id, nil
	}

	latestSale := func() (string, error) {
		var id string
		err := pool.QueryRow(ctx(),
			`SELECT id FROM shop.sales ORDER BY created_at DESC LIMIT 1`).Scan(&id)
		if err != nil {
			return "", fmt.Errorf("no sale: %w", err)
		}
		return id, nil
	}

	// post issues the request the plugin would issue, with the same header.
	// `keyed=false` omits `X-Api-Key`, which is how the 401 scenarios probe the
	// middleware instead of the handler.
	post := func(path, body string, keyed bool) error {
		var reader io.Reader
		if body != "" {
			reader = strings.NewReader(body)
		}
		req, err := http.NewRequest(http.MethodPost, w.server.URL+path, reader)
		if err != nil {
			return err
		}
		if keyed {
			req.Header.Set("X-Api-Key", apiKey)
		}
		if body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			return err
		}
		defer resp.Body.Close()
		w.status = resp.StatusCode
		w.body, err = io.ReadAll(resp.Body)
		if err != nil {
			return err
		}
		// The assertions read `w.result` ("the response is not ok"). A raw POST
		// does not go through `w.click`, so it must decode the same body the
		// plugin would read; otherwise the assertion silently inspects the
		// PREVIOUS answer and a refusal written as `ok:false` looks like a
		// success.
		w.result = ui.Result{}
		w.render = ui.Render{}
		if w.status == http.StatusOK {
			if err := json.Unmarshal(w.body, &w.result); err != nil {
				return fmt.Errorf("decode result: %w (body: %s)", err, w.body)
			}
		}
		return nil
	}

	/* ------------------------------------------------------- authentication */

	sc.Step(`^I call the route "([^"]*)" without the key$`, func(route string) error {
		path, err := expandRoute(route)
		if err != nil {
			return err
		}
		return post(path, "", false)
	})

	sc.Step(`^the HTTP response is (\d+)$`, func(want int) error {
		if w.status != want {
			return fmt.Errorf("status %d, expected %d (body: %s)", w.status, want, w.body)
		}
		return nil
	})

	/* -------------------------------------------------------------- restore */

	// `tries to remove` because the point of the scenario is that the click is
	// refused: the removal goes through the real click path, where the API
	// checks that the listing belongs to the caller.
	sc.Step(`^the player "([^"]*)" tries to remove the listing of "([^"]*)"$`,
		func(caller, seller string) error {
			if err := w.open("shop:"+uuidOf(seller), caller); err != nil {
				return err
			}
			it, ok := w.itemNamed("gunpowder")
			if !ok {
				return fmt.Errorf("shop of %s has no listing: %s", seller, w.body)
			}
			return w.click("shop:"+uuidOf(seller), caller, nil, it.Key)
		})

	sc.Step(`^the player "([^"]*)" removed their own listing$`, func(seller string) error {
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
		return nil
	})

	// The removal that the real plugin reports back as failed: the owner took
	// the item, the inventory had no room, and the listing must return to
	// custody. The step stops at the removal; the scenario decides what the
	// compensation is allowed to do.
	sc.Step(`^the player "([^"]*)" removed their own listing with delivery failing$`,
		func(seller string) error {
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
			return nil
		})

	// `without caller` is the exact request an OLD plugin sends (and, more
	// importantly, the request anything holding the API key can send): the
	// repository must not treat "nobody" as "anybody".
	sc.Step(`^the listing of "([^"]*)" is restored without caller$`, func(seller string) error {
		id, err := latestListing(seller, true)
		if err != nil {
			return err
		}
		return w.restoreAs(id, "")
	})

	sc.Step(`^the listing of "([^"]*)" is cancelled without caller because (\d+) units left$`,
		func(seller string, taken int) error {
			id, err := latestListing(seller, true)
			if err != nil {
				return err
			}
			return w.cancelListingAs(id, taken, "")
		})

	// The forged purchase prompt. The seller's own listing answers a click with
	// "remove it", never with the purchase prompt — so the ONLY way to reach the
	// purchase handler with your own listing is to answer the prompt id without
	// the click that would have opened it. That is exactly what a modified
	// client (or anything with the API key) would do, and the owner check must
	// live in the purchase handler, not in the click that never happened.
	sc.Step(`^the player "([^"]*)" confirms the purchase of their listing with "([^"]*)"$`,
		func(seller, qty string) error {
			id, err := latestListing(seller, false)
			if err != nil {
				return err
			}
			return w.postClick(map[string]any{
				"screen": "shop:" + uuidOf(seller),
				"player": map[string]string{"uuid": uuidOf(seller), "name": seller},
				"prompt": shop.PromptBuy + ":" + id,
				"text":   qty,
			})
		})

	// The caller is Alex, the listing is Bia's. The refusal must come from the
	// handler, so the assertion is on the API's sentence and on custody, not on
	// the status code (the API answers 200 with `ok:false`, which is what the
	// plugin reads).
	sc.Step(`^the player "([^"]*)" calls the route to restore the listing of "([^"]*)"$`,
		func(caller, seller string) error {
			id, err := latestListing(seller, true)
			if err != nil {
				return err
			}
			return post("/v1/listings/"+id+"/restore?caller="+uuidOf(caller), "", true)
		})

	// The OWNER restoring her own listing is the legitimate path: the click took
	// the item out of custody, the inventory was full, and the listing must come
	// back. The route answers `ok:true` only because the caller matches.
	sc.Step(`^the route to restore the listing of "([^"]*)" is called by the owner$`, func(seller string) error {
		id, err := latestListing(seller, true)
		if err != nil {
			return err
		}
		return post("/v1/listings/"+id+"/restore?caller="+uuidOf(seller), "", true)
	})

	sc.Step(`^I call the route to restore the listing of "([^"]*)" without caller$`, func(seller string) error {
		id, err := latestListing(seller, true)
		if err != nil {
			return err
		}
		return post("/v1/listings/"+id+"/restore", "", true)
	})

	/* --------------------------------------------------------------- cancel */

	sc.Step(`^I call cancel for the listing of "([^"]*)" with taken (-?\d+)$`,
		func(seller string, taken int) error {
			id, err := latestListing(seller, false)
			if err != nil {
				return err
			}
			return post("/v1/listings/"+id+"/cancel", fmt.Sprintf(`{"taken":%d}`, taken), true)
		})

	sc.Step(`^I call cancel for the listing of "([^"]*)" without taken$`, func(seller string) error {
		id, err := latestListing(seller, false)
		if err != nil {
			return err
		}
		return post("/v1/listings/"+id+"/cancel", `{}`, true)
	})

	sc.Step(`^the player "([^"]*)" calls cancel for the listing of "([^"]*)" saying that (\d+) units left$`,
		func(caller, seller string, taken int) error {
			id, err := latestListing(seller, false)
			if err != nil {
				return err
			}
			return post("/v1/listings/"+id+"/cancel?caller="+uuidOf(caller),
				fmt.Sprintf(`{"taken":%d}`, taken), true)
		})

	/* ----------------------------------------------------- the plugin URL */

	sc.Step(`^the player "([^"]*)" opens the shop of "([^"]*)" through the encoded URL$`,
		func(viewer, seller string) error {
			return w.openEncoded("shop:"+uuidOf(seller), viewer)
		})

	sc.Step(`^the player "([^"]*)" opens the price screen through the encoded URL$`,
		func(player string) error {
			// The bench row the Given just created. The id is what the plugin
			// would have received in `shelf_id`.
			var id string
			if err := pool.QueryRow(ctx(), `
				SELECT id FROM shop.shelf_items
				WHERE seller_uuid = $1 AND removed_at IS NULL
				ORDER BY created_at DESC, id DESC LIMIT 1`,
				uuidOf(player)).Scan(&id); err != nil {
				return fmt.Errorf("no bench row for %s: %w", player, err)
			}
			return w.openEncoded(shelf.PriceScreen+":"+id, player)
		})

	sc.Step(`^the open menu is the price screen$`, func() error {
		if !strings.HasPrefix(w.render.Screen, shelf.PriceScreen+":") {
			return fmt.Errorf("open menu %q, expected the price screen", w.render.Screen)
		}
		return nil
	})

	/* ------------------------------------------------------- chest and bench */
	//
	// The chest and shelf routes are the SAME compensation door as the
	// listings, in different tables. They need the same proof at the
	// handler level: the key, the required `caller` and the owner check live here,
	// not in the bus — a bus test would pass green with a handler that accepted an
	// empty `caller`.

	// The newest live chest row of a player.
	liveChestRow := func(owner string) (string, error) {
		var id string
		err := pool.QueryRow(ctx(), `
			SELECT id FROM storage.virtual_slots
			WHERE player_uuid = $1 AND removed_at IS NULL
			ORDER BY created_at DESC, id DESC LIMIT 1`, uuidOf(owner)).Scan(&id)
		if err != nil {
			return "", fmt.Errorf("no live chest row for %s: %w", owner, err)
		}
		return id, nil
	}

	// The newest bench row of a player, live or not: `restore` needs the one
	// that just went out of custody.
	latestShelfRow := func(owner string) (string, error) {
		var id string
		err := pool.QueryRow(ctx(), `
			SELECT id FROM shop.shelf_items
			WHERE seller_uuid = $1
			ORDER BY created_at DESC, id DESC LIMIT 1`, uuidOf(owner)).Scan(&id)
		if err != nil {
			return "", fmt.Errorf("no bench row for %s: %w", owner, err)
		}
		return id, nil
	}

	sc.Step(`^I call the route to restore the chest of "([^"]*)" without caller$`,
		func(owner string) error {
			id, err := liveChestRow(owner)
			if err != nil {
				return err
			}
			return post("/v1/storage/"+id+"/restore", "", true)
		})

	sc.Step(`^I call the route to restore the shelf of "([^"]*)" without caller$`,
		func(owner string) error {
			id, err := latestShelfRow(owner)
			if err != nil {
				return err
			}
			return post("/v1/shelf/"+id+"/restore", "", true)
		})

	sc.Step(`^I call the route to trim the chest of "([^"]*)" without caller$`,
		func(owner string) error {
			id, err := liveChestRow(owner)
			if err != nil {
				return err
			}
			return post("/v1/storage/"+id+"/trim", `{"taken":2}`, true)
		})

	sc.Step(`^I call the route to trim the shelf of "([^"]*)" without caller$`,
		func(owner string) error {
			id, err := latestShelfRow(owner)
			if err != nil {
				return err
			}
			return post("/v1/shelf/"+id+"/trim", `{"taken":2}`, true)
		})

	sc.Step(`^the player "([^"]*)" calls the route to trim the chest saying that (-?\d+) units left$`,
		func(owner string, taken int) error {
			id, err := liveChestRow(owner)
			if err != nil {
				return err
			}
			return post("/v1/storage/"+id+"/trim?caller="+uuidOf(owner),
				fmt.Sprintf(`{"taken":%d}`, taken), true)
		})

	sc.Step(`^the player "([^"]*)" calls the route to restore the chest of "([^"]*)"$`,
		func(caller, owner string) error {
			id, err := liveChestRow(owner)
			if err != nil {
				return err
			}
			return post("/v1/storage/"+id+"/restore?caller="+uuidOf(caller), "", true)
		})

	sc.Step(`^the player "([^"]*)" calls the route to trim the chest of "([^"]*)" saying that (\d+) units left$`,
		func(caller, owner string, taken int) error {
			id, err := liveChestRow(owner)
			if err != nil {
				return err
			}
			return post("/v1/storage/"+id+"/trim?caller="+uuidOf(caller),
				fmt.Sprintf(`{"taken":%d}`, taken), true)
		})

	sc.Step(`^the route to restore the chest of "([^"]*)" is called by the owner$`,
		func(owner string) error {
			// The withdrawal id is the one the click handed back: the row that
			// just left custody. Reading the last row (removed or not) is what
			// the plugin does — it keeps the id it received.
			var id string
			if w.result.StorageID != "" {
				id = w.result.StorageID
			} else {
				var err error
				if id, err = latestChestRow(owner); err != nil {
					return err
				}
			}
			return post("/v1/storage/"+id+"/restore?caller="+uuidOf(owner), "", true)
		})

	sc.Step(`^the route to trim the chest of "([^"]*)" is called by the owner saying that (\d+) units left$`,
		func(owner string, taken int) error {
			id, err := liveChestRow(owner)
			if err != nil {
				return err
			}
			w.lastStorageID = id
			return post("/v1/storage/"+id+"/trim?caller="+uuidOf(owner),
				fmt.Sprintf(`{"taken":%d}`, taken), true)
		})

	sc.Step(`^the route to trim the chest of "([^"]*)" is called by the owner saying that (\d+) units left again$`,
		func(owner string, taken int) error {
			// The SAME id as the first correction: a replay must not shrink the
			// row a second time.
			if w.lastStorageID == "" {
				return fmt.Errorf("no chest row was corrected")
			}
			return post("/v1/storage/"+w.lastStorageID+"/trim?caller="+uuidOf(owner),
				fmt.Sprintf(`{"taken":%d}`, taken), true)
		})

	sc.Step(`^the route to trim the shelf of "([^"]*)" is called by the owner saying that (\d+) units left$`,
		func(owner string, taken int) error {
			id, err := latestShelfRow(owner)
			if err != nil {
				return err
			}
			return post("/v1/shelf/"+id+"/trim?caller="+uuidOf(owner),
				fmt.Sprintf(`{"taken":%d}`, taken), true)
		})

	/* --------------------------------------------------------------- refund */

	sc.Step(`^I call the route to refund the last sale$`, func() error {
		id, err := latestSale()
		if err != nil {
			return err
		}
		return post("/v1/sales/"+id+"/refund", "", true)
	})

	// The SAME sale id, a second time. It is the idempotency proof: the route is
	// the only thing that changed, so a second payment would come from a missing
	// `refunded_at` guard or from the handler restarting the transaction.
	sc.Step(`^I call the route to refund the last sale again$`, func() error {
		id, err := latestSale()
		if err != nil {
			return err
		}
		return post("/v1/sales/"+id+"/refund", "", true)
	})
}

// latestChestRow is the newest chest row of a player, live or removed. The
// restore scenarios need the one that just left custody, which is exactly the id
// the withdrawal handed to the plugin.
func latestChestRow(owner string) (string, error) {
	var id string
	err := pool.QueryRow(context.Background(), `
		SELECT id FROM storage.virtual_slots
		WHERE player_uuid = $1
		ORDER BY created_at DESC, id DESC LIMIT 1`, uuidOf(owner)).Scan(&id)
	if err != nil {
		return "", fmt.Errorf("no chest row for %s: %w", owner, err)
	}
	return id, nil
}

// expandRoute turns the readable route in the feature ("POST /v1/sales/SALE_ID/
// refund") into a real path, substituting the ids the scenario created.
//
// The placeholders exist so the feature does not have to know an opaque id to
// talk about "the sale this scenario just made" — the id is an implementation
// detail, the route shape is the contract.
func expandRoute(route string) (string, error) {
	path := strings.TrimSpace(strings.TrimPrefix(route, "POST "))
	switch {
	case strings.Contains(path, "LISTING_ID"):
		var id string
		err := pool.QueryRow(context.Background(),
			`SELECT id FROM shop.listings ORDER BY created_at DESC LIMIT 1`).Scan(&id)
		if err != nil {
			return "", fmt.Errorf("no listing for the route: %w", err)
		}
		return strings.ReplaceAll(path, "LISTING_ID", id), nil
	case strings.Contains(path, "STORAGE_ID"):
		var id string
		err := pool.QueryRow(context.Background(),
			`SELECT id FROM storage.virtual_slots ORDER BY created_at DESC, id DESC LIMIT 1`).Scan(&id)
		if err != nil {
			return "", fmt.Errorf("no chest row for the route: %w", err)
		}
		return strings.ReplaceAll(path, "STORAGE_ID", id), nil
	case strings.Contains(path, "SHELF_ID"):
		var id string
		err := pool.QueryRow(context.Background(),
			`SELECT id FROM shop.shelf_items ORDER BY created_at DESC, id DESC LIMIT 1`).Scan(&id)
		if err != nil {
			return "", fmt.Errorf("no bench row for the route: %w", err)
		}
		return strings.ReplaceAll(path, "SHELF_ID", id), nil
	case strings.Contains(path, "SALE_ID"):
		var id string
		err := pool.QueryRow(context.Background(),
			`SELECT id FROM shop.sales ORDER BY created_at DESC LIMIT 1`).Scan(&id)
		if err != nil {
			return "", fmt.Errorf("no sale for the route: %w", err)
		}
		return strings.ReplaceAll(path, "SALE_ID", id), nil
	}
	return path, nil
}
