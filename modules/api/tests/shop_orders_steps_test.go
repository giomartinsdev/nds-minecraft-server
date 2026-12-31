package tests

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"

	"github.com/cucumber/godog"

	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/domain/shop"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/shared/ui"
)

// Orders are custody plus escrow: the scenarios assert on wallet balances, the
// order row, the virtual chest delivered by fulfillment, and the result the
// plugin receives (the temporary chest to open and confirm, and the
// fulfillment id used for the trim compensation). The trim route is exercised
// over HTTP, not only the bus, because the plugin reaches it through the API
// surface.

func registerOrderSteps(sc *godog.ScenarioContext, w *world) {
	ctx := func() context.Context { return context.Background() }

	sc.Step(`^the Ordens catalog has "([^"]*)" and "([^"]*)"$`,
		func(first, second string) error {
			w.materials = []ui.Material{
				{ID: orderMaterialID(first), Name: first},
				{ID: orderMaterialID(second), Name: second},
			}
			return nil
		})

	sc.Step(`^the response asks for the prompt "([^"]*)"$`, func(prompt string) error {
		if w.result.Prompt == nil {
			return fmt.Errorf("result carries no prompt: %s", w.body)
		}
		if w.result.Prompt.ID != prompt {
			return fmt.Errorf("prompt id %q, expected %q: %s",
				w.result.Prompt.ID, prompt, w.body)
		}
		return nil
	})

	sc.Step(`^the response asks for the prompt that starts with "([^"]*)"$`, func(prefix string) error {
		if w.result.Prompt == nil {
			return fmt.Errorf("result carries no prompt: %s", w.body)
		}
		if !strings.HasPrefix(w.result.Prompt.ID, prefix) {
			return fmt.Errorf("prompt id %q does not start with %q: %s",
				w.result.Prompt.ID, prefix, w.body)
		}
		return nil
	})

	sc.Step(`^the player "([^"]*)" answers "([^"]*)" at the prompt that starts with "([^"]*)"$`,
		func(player, text, prefix string) error {
			if w.result.Prompt == nil {
				return fmt.Errorf("result carries no prompt: %s", w.body)
			}
			if !strings.HasPrefix(w.result.Prompt.ID, prefix) {
				return fmt.Errorf("prompt id %q does not start with %q: %s",
					w.result.Prompt.ID, prefix, w.body)
			}
			return w.answer(w.render.Screen, player, w.result.Prompt.ID, text)
		})

	sc.Step(`^the player "([^"]*)" has an open order for (\d+) "([^"]*)" at (\d+) NDSCoins each$`,
		func(player string, qty int, material string, price int) error {
			_, err := w.shop.CreateOrder(ctx(),
				shop.Wallet{PlayerUUID: uuidOf(player), PlayerName: player},
				orderMaterialID(material), orderDisplayName(material), qty, int64(price))
			if err != nil {
				return fmt.Errorf("seed open order: %w", err)
			}
			return nil
		})

	sc.Step(`^the player "([^"]*)" has an open order for (\d+) "([^"]*)" at (\d+) NDSCoins for the whole batch$`,
		func(player string, qty int, material string, price int) error {
			_, err := w.shop.CreateOrder(ctx(),
				shop.Wallet{PlayerUUID: uuidOf(player), PlayerName: player},
				orderMaterialID(material), orderDisplayName(material), qty, int64(price),
				shop.PriceWholesale)
			if err != nil {
				return fmt.Errorf("seed wholesale order: %w", err)
			}
			return nil
		})

	sc.Step(`^the player "([^"]*)" tries to fulfill their own order$`, func(player string) error {
		id, _, _, _, err := latestOrderOf(player)
		if err != nil {
			return err
		}
		return w.click("shop_orders", player, nil, "orders.fulfill."+id)
	})

	sc.Step(`^the item of the order of "([^"]*)" on the screen is to cancel$`, func(player string) error {
		id, _, _, _, err := latestOrderOf(player)
		if err != nil {
			return err
		}
		want := "orders.cancel." + id
		for _, it := range w.render.Items {
			if it.Key == want {
				return nil
			}
		}
		return fmt.Errorf("menu %q has no cancel item %q for the order of %s: %s",
			w.render.Screen, want, player, w.body)
	})

	sc.Step(`^the response opens the temporary order chest$`, func() error {
		_, err := w.orderChest()
		return err
	})

	sc.Step(`^the player "([^"]*)" confirms the delivery of (\d+) "([^"]*)" in the order chest$`,
		func(player string, qty int, material string) error {
			return w.confirmOrderChestDelivery(player, qty, material)
		})

	sc.Step(`^the player "([^"]*)" cancels the order chest$`, func(player string) error {
		chest, err := w.orderChest()
		if err != nil {
			return err
		}
		return w.clickWithChest(chest.Screen, player, chest.CancelKey, nil)
	})

	sc.Step(`^the player "([^"]*)" fulfills the order of "([^"]*)" through the chest with (\d+) "([^"]*)"$`,
		func(player, requester string, qty int, material string) error {
			return w.fulfillOrderThroughChest(player, requester, qty, material)
		})

	sc.Step(`^the order of "([^"]*)" has mode "([^"]*)"$`, func(player, want string) error {
		id, _, _, _, err := latestOrderOf(player)
		if err != nil {
			return err
		}
		var got string
		if err := pool.QueryRow(ctx(),
			`SELECT price_mode FROM shop.orders WHERE id = $1`, id).Scan(&got); err != nil {
			return err
		}
		if shop.PricingMode(got) != shop.PricingMode(want) {
			return fmt.Errorf("order of %s has price mode %q, expected %q", player, got, want)
		}
		return nil
	})

	sc.Step(`^the order of "([^"]*)" has (\d+) units remaining and (\d+) NDSCoins in escrow$`,
		func(player string, remaining int, escrow int) error {
			_, gotRemaining, gotEscrow, _, err := latestOrderOf(player)
			if err != nil {
				return err
			}
			if gotRemaining != remaining || gotEscrow != int64(escrow) {
				return fmt.Errorf("order of %s has remaining=%d escrow=%d, expected remaining=%d escrow=%d",
					player, gotRemaining, gotEscrow, remaining, escrow)
			}
			return nil
		})

	sc.Step(`^the order of "([^"]*)" is (open|completed|cancelled)$`,
		func(player, label string) error {
			_, _, _, status, err := latestOrderOf(player)
			if err != nil {
				return err
			}
			want := map[string]string{
				"open": shop.OrderOpen, "completed": shop.OrderDone, "cancelled": shop.OrderCancelled,
			}[label]
			if status != want {
				return fmt.Errorf("latest order of %s has status %q, expected %q", player, status, want)
			}
			return nil
		})

	sc.Step(`^the player "([^"]*)" has (\d+) open orders$`,
		func(player string, want int) error {
			var got int
			if err := pool.QueryRow(ctx(), `
				SELECT count(*) FROM shop.orders
				WHERE requester_uuid = $1 AND status = 'open'`,
				uuidOf(player)).Scan(&got); err != nil {
				return err
			}
			if got != want {
				return fmt.Errorf("%s has %d open orders, expected %d", player, got, want)
			}
			return nil
		})

	sc.Step(`^the virtual chest of "([^"]*)" has (\d+) units of "([^"]*)"$`,
		func(player string, want int, material string) error {
			var got int
			if err := pool.QueryRow(ctx(), `
				SELECT COALESCE(sum(qty), 0) FROM storage.virtual_slots
				WHERE player_uuid = $1 AND removed_at IS NULL AND upper(material) = $2`,
				uuidOf(player), orderMaterialID(material)).Scan(&got); err != nil {
				return err
			}
			if got != want {
				return fmt.Errorf("virtual chest of %s has %d units of %s, expected %d",
					player, got, material, want)
			}
			return nil
		})

	sc.Step(`^"([^"]*)" has (\d+) pending claims? of (\d+) units of "([^"]*)"$`,
		func(player string, counts int, qty int, material string) error {
			var gotCount, gotQty int
			if err := pool.QueryRow(ctx(), `
				SELECT count(*), COALESCE(sum(f.qty), 0)
				FROM shop.order_fulfillments f
				JOIN shop.orders o ON o.id = f.order_id
				WHERE o.requester_uuid = $1 AND f.claimed_at IS NULL
				  AND f.qty > 0 AND upper(f.material) = $2`,
				uuidOf(player), orderMaterialID(material)).Scan(&gotCount, &gotQty); err != nil {
				return err
			}
			if (counts == 0 && gotCount != 0) ||
				(counts > 0 && (gotCount != counts || gotQty != qty)) {
				return fmt.Errorf("%s has %d pending claims totaling %d units of %s, expected %d claims of %d",
					player, gotCount, gotQty, material, counts, qty)
			}
			return nil
		})

	sc.Step(`^"([^"]*)" has 0 pending claims of "([^"]*)"$`,
		func(player, material string) error {
			var got int
			if err := pool.QueryRow(ctx(), `
				SELECT count(*)
				FROM shop.order_fulfillments f
				JOIN shop.orders o ON o.id = f.order_id
				WHERE o.requester_uuid = $1 AND f.claimed_at IS NULL
				  AND f.qty > 0 AND upper(f.material) = $2`,
				uuidOf(player), orderMaterialID(material)).Scan(&got); err != nil {
				return err
			}
			if got != 0 {
				return fmt.Errorf("%s still has %d pending claims of %s", player, got, material)
			}
			return nil
		})

	sc.Step(`^the response delivers (\d+) units of "([^"]*)" to the backpack$`,
		func(qty int, material string) error {
			if w.result.Item == nil {
				return fmt.Errorf("result carries no item to deliver: %s", w.body)
			}
			if w.result.Item.Amount != qty ||
				!strings.EqualFold(w.result.Item.Material, orderMaterialID(material)) {
				return fmt.Errorf("result delivers %dx %s, expected %dx %s: %s",
					w.result.Item.Amount, w.result.Item.Material, qty, material, w.body)
			}
			return nil
		})

	sc.Step(`^the response carries the id of the order claim$`, func() error {
		id := w.result.OrderClaimID
		if id == "" {
			return fmt.Errorf("claim answer carries no order claim id: %s", w.body)
		}
		var claimed bool
		if err := pool.QueryRow(ctx(),
			`SELECT claimed_at IS NOT NULL FROM shop.order_fulfillments WHERE id = $1`, id).
			Scan(&claimed); err != nil {
			return fmt.Errorf("claim id %q from the answer is not in the database: %w", id, err)
		}
		if !claimed {
			return fmt.Errorf("claim %q is still pending after redemption", id)
		}
		w.orderClaimID = id
		return nil
	})

	sc.Step(`^the player "([^"]*)" tries to claim the same order again$`, func(player string) error {
		if w.orderClaimID == "" {
			return fmt.Errorf("no redeemed claim id to retry")
		}
		return w.click("shop_orders", player, nil, shop.OrderClaimKeyPrefix+w.orderClaimID)
	})

	sc.Step(`^the backpack of "([^"]*)" is full and the plugin returns the claim$`, func(player string) error {
		return w.restoreOrderClaimHTTP(uuidOf(player), w.orderClaimID)
	})

	sc.Step(`^the response carries the id of the order fulfillment$`, func() error {
		id := w.result.OrderFulfillmentID
		if id == "" {
			return fmt.Errorf("fulfillment answer carries no order fulfillment id: %s", w.body)
		}
		var stored string
		if err := pool.QueryRow(ctx(),
			`SELECT id FROM shop.order_fulfillments WHERE id = $1`, id).Scan(&stored); err != nil {
			return fmt.Errorf("fulfillment id %q from the answer is not in the database: %w", id, err)
		}
		w.orderFulfillmentID = id
		return nil
	})

	sc.Step(`^the order fulfillment is trimmed because (\d+) units left$`,
		func(taken int) error {
			caller, err := fulfillmentProvider(w.orderFulfillmentID)
			if err != nil {
				return err
			}
			return w.trimOrderFulfillmentHTTP(caller, w.orderFulfillmentID, taken)
		})

	sc.Step(`^the order fulfillment is trimmed again because (\d+) units left$`,
		func(taken int) error {
			return w.trimOrderFulfillmentHTTP(uuidOf("Bia"), w.orderFulfillmentID, taken)
		})

	sc.Step(`^the order fulfillment is trimmed by "([^"]*)" because (\d+) units left$`,
		func(caller string, taken int) error {
			return w.trimOrderFulfillmentHTTP(uuidOf(caller), w.orderFulfillmentID, taken)
		})
}

// orderChest reads the temporary chest a fulfill click opened and verifies the
// contract the plugin relies on: the chest screen slug, the confirm/cancel keys
// and the content slot count. Fulfilling no longer takes the held item, so a
// result asking for that is a failure too.
func (w *world) orderChest() (*ui.Chest, error) {
	chest := w.result.Chest
	if chest == nil {
		return nil, fmt.Errorf("result carries no temporary chest: %s", w.body)
	}
	if !strings.HasPrefix(chest.Screen, shop.OrderChestScreen+":") {
		return nil, fmt.Errorf("chest screen %q is not an order chest: %s", chest.Screen, w.body)
	}
	if chest.ConfirmKey != shop.OrderChestConfirmKey {
		return nil, fmt.Errorf("chest confirm key %q, expected %q: %s",
			chest.ConfirmKey, shop.OrderChestConfirmKey, w.body)
	}
	if chest.CancelKey != shop.OrderChestCancelKey {
		return nil, fmt.Errorf("chest cancel key %q, expected %q: %s",
			chest.CancelKey, shop.OrderChestCancelKey, w.body)
	}
	if chest.Slots != 36 {
		return nil, fmt.Errorf("chest has %d slots, expected 36: %s", chest.Slots, w.body)
	}
	if w.result.TakeHeld || w.result.TakeHeldAmount != 0 {
		return nil, fmt.Errorf("order chest result still asks to take the held item: %s", w.body)
	}
	return chest, nil
}

// confirmOrderChestDelivery confirms the open order chest with one valid stack:
// non-empty data, positive amount and the material/name the order expects.
func (w *world) confirmOrderChestDelivery(player string, qty int, material string) error {
	chest, err := w.orderChest()
	if err != nil {
		return err
	}
	if qty <= 0 {
		return fmt.Errorf("order chest deposit must have a positive amount, got %d", qty)
	}
	items := []ui.ChestItem{{
		Slot:     0,
		Material: orderMaterialID(material),
		Name:     orderDisplayName(material),
		Data:     itemPayload(material),
		Amount:   qty,
	}}
	return w.clickWithChest(chest.Screen, player, chest.ConfirmKey, items)
}

// fulfillOrderThroughChest is the provider journey used by other features:
// open Ordens, click the newest open order of the requester, check the temporary
// chest opened, then confirm with one stack of the requested item. The world
// result is left as the confirm answer, exactly like a player click.
func (w *world) fulfillOrderThroughChest(provider, requester string, qty int, material string) error {
	orderID, _, _, status, err := latestOrderOf(requester)
	if err != nil {
		return err
	}
	if status != shop.OrderOpen {
		return fmt.Errorf("latest order of %s has status %q, expected open", requester, status)
	}
	if err := w.open(shop.OrdersScreen, provider); err != nil {
		return err
	}
	if w.status != http.StatusOK {
		return fmt.Errorf("open %s as %s: status %d (%s)",
			shop.OrdersScreen, provider, w.status, w.body)
	}
	key := "orders.fulfill." + orderID
	if _, ok := w.slotOfKey(key); !ok {
		return fmt.Errorf("menu %q has no order item %q: %s", w.render.Screen, key, w.body)
	}
	if err := w.click(w.render.Screen, provider, nil, key); err != nil {
		return err
	}
	if !w.result.OK {
		return fmt.Errorf("click on order %q was refused: %s", orderID, w.body)
	}
	return w.confirmOrderChestDelivery(provider, qty, material)
}

func orderMaterialID(name string) string {
	up := strings.ToUpper(strings.TrimSpace(name))
	up = strings.TrimPrefix(up, "MINECRAFT:")
	return strings.ReplaceAll(up, " ", "_")
}

func orderDisplayName(material string) string {
	parts := strings.Split(strings.ToLower(material), "_")
	for i, p := range parts {
		if p == "" {
			continue
		}
		parts[i] = strings.ToUpper(p[:1]) + p[1:]
	}
	return strings.Join(parts, " ")
}

func latestOrderOf(player string) (id string, remaining int, escrow int64, status string, err error) {
	err = pool.QueryRow(context.Background(), `
		SELECT id, remaining, escrow, status
		FROM shop.orders
		WHERE requester_uuid = $1
		ORDER BY created_at DESC, id DESC LIMIT 1`, uuidOf(player)).
		Scan(&id, &remaining, &escrow, &status)
	if err != nil {
		return "", 0, 0, "", fmt.Errorf("no order for %s: %w", player, err)
	}
	return id, remaining, escrow, status, nil
}

func fulfillmentProvider(id string) (string, error) {
	if id == "" {
		return "", fmt.Errorf("no order fulfillment to trim")
	}
	var provider string
	if err := pool.QueryRow(context.Background(),
		`SELECT provider_uuid FROM shop.order_fulfillments WHERE id = $1`, id).Scan(&provider); err != nil {
		return "", fmt.Errorf("read provider of fulfillment %q: %w", id, err)
	}
	return provider, nil
}

func (w *world) trimOrderFulfillmentHTTP(caller, id string, taken int) error {
	if id == "" {
		return fmt.Errorf("no order fulfillment to trim")
	}
	body := fmt.Sprintf(`{"taken":%d}`, taken)
	req, err := http.NewRequest(http.MethodPost,
		w.server.URL+"/v1/orders/fulfillments/"+url.PathEscape(id)+"/trim?caller="+url.QueryEscape(caller),
		strings.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("X-Api-Key", apiKey)
	req.Header.Set("Content-Type", "application/json")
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
	w.result = ui.Result{}
	if resp.StatusCode == http.StatusOK {
		if err := json.Unmarshal(w.body, &w.result); err != nil {
			return fmt.Errorf("decode trim: %w (body: %s)", err, w.body)
		}
	}
	return nil
}

func (w *world) restoreOrderClaimHTTP(caller, id string) error {
	if id == "" {
		return fmt.Errorf("no order claim to restore")
	}
	req, err := http.NewRequest(http.MethodPost,
		w.server.URL+"/v1/orders/claims/"+url.PathEscape(id)+"/restore?caller="+url.QueryEscape(caller),
		nil)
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
	w.body, err = io.ReadAll(resp.Body)
	if err != nil {
		return err
	}
	w.result = ui.Result{}
	if resp.StatusCode == http.StatusOK {
		if err := json.Unmarshal(w.body, &w.result); err != nil {
			return fmt.Errorf("decode restore: %w (body: %s)", err, w.body)
		}
	}
	return nil
}
