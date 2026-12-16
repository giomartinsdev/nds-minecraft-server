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
// plugin receives (what to remove from the hand, and the fulfillment id used for
// the trim compensation). The trim route is exercised over HTTP, not only the
// bus, because the plugin reaches it through the API surface.

func registerOrderSteps(sc *godog.ScenarioContext, w *world) {
	ctx := func() context.Context { return context.Background() }

	sc.Step(`^o catálogo de Ordens tem "([^"]*)" e "([^"]*)"$`,
		func(first, second string) error {
			w.materials = []ui.Material{
				{ID: orderMaterialID(first), Name: first},
				{ID: orderMaterialID(second), Name: second},
			}
			return nil
		})

	sc.Step(`^a resposta pede a pergunta "([^"]*)"$`, func(prompt string) error {
		if w.result.Prompt == nil {
			return fmt.Errorf("result carries no prompt: %s", w.body)
		}
		if w.result.Prompt.ID != prompt {
			return fmt.Errorf("prompt id %q, expected %q: %s",
				w.result.Prompt.ID, prompt, w.body)
		}
		return nil
	})

	sc.Step(`^o jogador "([^"]*)" tem um pedido aberto de (\d+) "([^"]*)" a (\d+) NDSCoins cada$`,
		func(player string, qty int, material string, price int) error {
			_, err := w.shop.CreateOrder(ctx(),
				shop.Wallet{PlayerUUID: uuidOf(player), PlayerName: player},
				orderMaterialID(material), orderDisplayName(material), qty, int64(price))
			if err != nil {
				return fmt.Errorf("seed open order: %w", err)
			}
			return nil
		})

	sc.Step(`^o jogador "([^"]*)" tenta atender o próprio pedido$`, func(player string) error {
		id, _, _, _, err := latestOrderOf(player)
		if err != nil {
			return err
		}
		return w.click("shop_orders", player, nil, "orders.fulfill."+id)
	})

	sc.Step(`^o pedido de "([^"]*)" tem (\d+) unidades restantes e (\d+) NDSCoins em custódia$`,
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

	sc.Step(`^o pedido de "([^"]*)" está (aberto|concluído|cancelado)$`,
		func(player, label string) error {
			_, _, _, status, err := latestOrderOf(player)
			if err != nil {
				return err
			}
			want := map[string]string{
				"aberto": shop.OrderOpen, "concluído": shop.OrderDone, "cancelado": shop.OrderCancelled,
			}[label]
			if status != want {
				return fmt.Errorf("latest order of %s has status %q, expected %q", player, status, want)
			}
			return nil
		})

	sc.Step(`^o jogador "([^"]*)" tem (\d+) pedidos abertos$`,
		func(player string, want int) error {
			var got int
			if err := pool.QueryRow(ctx(), `
				SELECT count(*) FROM shop_orders
				WHERE requester_uuid = $1 AND status = 'open'`,
				uuidOf(player)).Scan(&got); err != nil {
				return err
			}
			if got != want {
				return fmt.Errorf("%s has %d open orders, expected %d", player, got, want)
			}
			return nil
		})

	sc.Step(`^o baú virtual de "([^"]*)" tem (\d+) unidades de "([^"]*)"$`,
		func(player string, want int, material string) error {
			var got int
			if err := pool.QueryRow(ctx(), `
				SELECT COALESCE(sum(qty), 0) FROM storage_slots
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

	sc.Step(`^a resposta exige remover (\d+) unidades da mão$`, func(want int) error {
		if !w.result.TakeHeld {
			return fmt.Errorf("result does not ask to take the held item: %s", w.body)
		}
		if w.result.TakeHeldAmount != want {
			return fmt.Errorf("result asks to remove %d units, expected %d: %s",
				w.result.TakeHeldAmount, want, w.body)
		}
		return nil
	})

	sc.Step(`^"([^"]*)" tem (\d+) resgates? pendentes? de (\d+) unidades de "([^"]*)"$`,
		func(player string, counts int, qty int, material string) error {
			var gotCount, gotQty int
			if err := pool.QueryRow(ctx(), `
				SELECT count(*), COALESCE(sum(f.qty), 0)
				FROM shop_order_fulfillments f
				JOIN shop_orders o ON o.id = f.order_id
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

	sc.Step(`^"([^"]*)" tem 0 resgates pendentes de "([^"]*)"$`,
		func(player, material string) error {
			var got int
			if err := pool.QueryRow(ctx(), `
				SELECT count(*)
				FROM shop_order_fulfillments f
				JOIN shop_orders o ON o.id = f.order_id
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

	sc.Step(`^a resposta entrega (\d+) unidades de "([^"]*)" para a mochila$`,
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

	sc.Step(`^a resposta traz o id do resgate do pedido$`, func() error {
		id := w.result.OrderClaimID
		if id == "" {
			return fmt.Errorf("claim answer carries no order claim id: %s", w.body)
		}
		var claimed bool
		if err := pool.QueryRow(ctx(),
			`SELECT claimed_at IS NOT NULL FROM shop_order_fulfillments WHERE id = $1`, id).
			Scan(&claimed); err != nil {
			return fmt.Errorf("claim id %q from the answer is not in the database: %w", id, err)
		}
		if !claimed {
			return fmt.Errorf("claim %q is still pending after redemption", id)
		}
		w.orderClaimID = id
		return nil
	})

	sc.Step(`^o jogador "([^"]*)" tenta resgatar de novo o mesmo pedido$`, func(player string) error {
		if w.orderClaimID == "" {
			return fmt.Errorf("no redeemed claim id to retry")
		}
		return w.click("shop_orders", player, nil, shop.OrderClaimKeyPrefix+w.orderClaimID)
	})

	sc.Step(`^a mochila de "([^"]*)" está cheia e o plugin devolve o resgate$`, func(player string) error {
		return w.restoreOrderClaimHTTP(uuidOf(player), w.orderClaimID)
	})

	sc.Step(`^a resposta traz o id da entrega do pedido$`, func() error {
		id := w.result.OrderFulfillmentID
		if id == "" {
			return fmt.Errorf("fulfillment answer carries no order fulfillment id: %s", w.body)
		}
		var stored string
		if err := pool.QueryRow(ctx(),
			`SELECT id FROM shop_order_fulfillments WHERE id = $1`, id).Scan(&stored); err != nil {
			return fmt.Errorf("fulfillment id %q from the answer is not in the database: %w", id, err)
		}
		w.orderFulfillmentID = id
		return nil
	})

	sc.Step(`^a entrega do pedido é ajustada para saíram (\d+) unidades$`,
		func(taken int) error {
			caller, err := fulfillmentProvider(w.orderFulfillmentID)
			if err != nil {
				return err
			}
			return w.trimOrderFulfillmentHTTP(caller, w.orderFulfillmentID, taken)
		})

	sc.Step(`^a entrega do pedido é ajustada novamente para saíram (\d+) unidades$`,
		func(taken int) error {
			return w.trimOrderFulfillmentHTTP(uuidOf("Bia"), w.orderFulfillmentID, taken)
		})

	sc.Step(`^a entrega do pedido é ajustada por "([^"]*)" para saíram (\d+) unidades$`,
		func(caller string, taken int) error {
			return w.trimOrderFulfillmentHTTP(uuidOf(caller), w.orderFulfillmentID, taken)
		})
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
		FROM shop_orders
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
		`SELECT provider_uuid FROM shop_order_fulfillments WHERE id = $1`, id).Scan(&provider); err != nil {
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
