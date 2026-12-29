package tests

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/cucumber/godog"

	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/domain/shelf"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/domain/shop"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/shared/ui"
)

// The wholesale scenarios are about ONE decision written down once: the seller
// says "this price is for the whole batch", and the buyer cannot turn that into
// a per-unit price by typing a quantity. So the assertions read the DATABASE
// (`price_mode`, the lot price) and the render (what the lore promises), and
// they buy through the real clicks and prompts.
func registerShopWholesaleSteps(sc *godog.ScenarioContext, w *world) {
	ctx := func() context.Context { return context.Background() }

	/* ----------------------------------------------- grouped sale by chest */

	sc.Step(`^o jogador "([^"]*)" deposita no baú de venda:$`,
		func(player string, table *godog.Table) error {
			items, err := chestItemsFromTable(table)
			if err != nil {
				return err
			}
			return w.depositSellChest(player, items)
		})

	sc.Step(`^o jogador "([^"]*)" deposita no baú de venda as "([^"]*)" unidades de "([^"]*)"$`,
		func(player, amount, material string) error {
			n, err := strconv.Atoi(amount)
			if err != nil {
				return err
			}
			return w.depositSellChest(player, []ui.ChestItem{chestStack(0, material, material, n)})
		})

	sc.Step(`^o jogador "([^"]*)" abre o baú de venda$`, func(player string) error {
		if err := w.open("shop", player); err != nil {
			return err
		}
		if w.status != 200 {
			return fmt.Errorf("open shop: status %d (%s)", w.status, w.body)
		}
		it, ok := w.itemNamed("Vender item")
		if !ok {
			return fmt.Errorf("shop has no selling chest item: %s", w.body)
		}
		return w.click("shop", player, nil, it.Key)
	})

	sc.Step(`^o jogador "([^"]*)" cancela o baú de venda$`, func(player string) error {
		chest := w.result.Chest
		if chest == nil {
			return fmt.Errorf("no selling chest is open: %s", w.body)
		}
		return w.clickWithChest(chest.Screen, player, chest.CancelKey, nil)
	})

	sc.Step(`^a resposta não pede texto no chat$`, func() error {
		if w.result.Prompt != nil {
			return fmt.Errorf("answer asked for chat input %q: %s", w.result.Prompt.ID, w.body)
		}
		return nil
	})

	sc.Step(`^a resposta abre o baú de venda$`, func() error {
		chest := w.result.Chest
		if chest == nil {
			return fmt.Errorf("answer does not open the selling chest: %s", w.body)
		}
		if chest.Screen != shop.SellChestScreen {
			return fmt.Errorf("selling chest screen %q, expected %q",
				chest.Screen, shop.SellChestScreen)
		}
		if chest.ConfirmKey != shop.SellConfirmKey || chest.CancelKey != shop.SellCancelKey {
			return fmt.Errorf("selling chest keys confirm=%q cancel=%q, expected %q/%q",
				chest.ConfirmKey, chest.CancelKey, shop.SellConfirmKey, shop.SellCancelKey)
		}
		if chest.Slots != shelf.Slots {
			return fmt.Errorf("selling chest has %d slots, expected %d", chest.Slots, shelf.Slots)
		}
		return nil
	})

	sc.Step(`^a prateleira de "([^"]*)" tem (\d+) linhas$`,
		func(player string, want int) error {
			var got int
			if err := pool.QueryRow(ctx(), `
				SELECT count(*) FROM shop_shelf
				WHERE seller_uuid = $1 AND removed_at IS NULL`, uuidOf(player)).Scan(&got); err != nil {
				return err
			}
			if got != want {
				return fmt.Errorf("bench of %s has %d rows, expected %d", player, got, want)
			}
			return nil
		})

	sc.Step(`^a prateleira de "([^"]*)" guarda (\d+) unidades de "([^"]*)"$`,
		func(player string, want int, material string) error {
			var got int
			if err := pool.QueryRow(ctx(), `
				SELECT COALESCE(sum(qty), 0) FROM shop_shelf
				WHERE seller_uuid = $1 AND upper(material) = upper($2) AND removed_at IS NULL`,
				uuidOf(player), material).Scan(&got); err != nil {
				return err
			}
			if got != want {
				return fmt.Errorf("bench of %s stores %d units of %s, expected %d",
					player, got, material, want)
			}
			return nil
		})

	/* ------------------------------------------------ the mode on the price screen */

	sc.Step(`^o jogador "([^"]*)" escolhe o modo atacado na tela de preço$`,
		func(player string) error {
			screen := w.render.Screen
			prefix := shelf.PriceScreen + ":"
			id, ok := strings.CutPrefix(screen, prefix)
			if !ok || id == "" {
				return fmt.Errorf("menu %q is not the price choice screen", screen)
			}
			key := shelf.PriceKeyPrefix + id + ":" + string(shop.PriceWholesale)
			if err := w.click(screen, player, nil, key); err != nil {
				return err
			}
			if !w.result.OK {
				return nil
			}
			if w.result.Prompt == nil {
				return fmt.Errorf("choosing wholesale did not ask for a price in chat: %s", w.body)
			}
			if w.result.Prompt.ID != key {
				return fmt.Errorf("price prompt %q, expected %q: %s",
					w.result.Prompt.ID, key, w.body)
			}
			return nil
		})

	sc.Step(`^o jogador "([^"]*)" define o preço da prateleira no slot "([^"]*)" como "([^"]*)" em "([^"]*)"$`,
		func(player, slot, price, modeName string) error {
			mode, err := pricingModeOf(modeName)
			if err != nil {
				return err
			}
			return w.priceBenchPrompt(player, slot, price, mode)
		})

	sc.Step(`^o jogador "([^"]*)" tenta definir o preço da prateleira no slot "([^"]*)" em "([^"]*)" no modo atacado$`,
		func(player, slot, price string) error {
			return w.priceBenchPrompt(player, slot, price, shop.PriceWholesale)
		})

	sc.Step(`^a prateleira de "([^"]*)" tem preço de atacado "([^"]*)" no slot "([^"]*)"$`,
		func(player, price, slot string) error {
			id, err := benchIDAt(uuidOf(player), slot)
			if err != nil {
				return err
			}
			var (
				mode string
				got  *int64
			)
			if err := pool.QueryRow(ctx(),
				`SELECT price_mode, unit_price FROM shop_shelf WHERE id = $1`, id).
				Scan(&mode, &got); err != nil {
				return err
			}
			want, err := strconv.ParseInt(price, 10, 64)
			if err != nil {
				return err
			}
			if shop.PricingMode(mode) != shop.PriceWholesale {
				return fmt.Errorf("bench row %q is priced %q, expected wholesale", id, mode)
			}
			if got == nil || *got != want {
				return fmt.Errorf("bench row %q has lot price %v, expected %d", id, got, want)
			}
			return nil
		})

	sc.Step(`^a prateleira de "([^"]*)" não tem preço de atacado no slot "([^"]*)"$`,
		func(player, slot string) error {
			id, err := benchIDAt(uuidOf(player), slot)
			if err != nil {
				return err
			}
			var mode string
			if err := pool.QueryRow(ctx(),
				`SELECT price_mode FROM shop_shelf WHERE id = $1`, id).Scan(&mode); err != nil {
				return err
			}
			if shop.PricingMode(mode) != shop.PriceUnit {
				return fmt.Errorf("bench row %q is priced %q, expected unit", id, mode)
			}
			return nil
		})

	/* ---------------------------------------------------- announce wholesale */

	sc.Step(`^o jogador "([^"]*)" anuncia a prateleira no slot "([^"]*)" em atacado por "([^"]*)"$`,
		func(player, slot, price string) error {
			return w.announceBenchMode(player, slot, price, shop.PriceWholesale)
		})

	sc.Step(`^o jogador "([^"]*)" anunciou (\d+) unidades de "([^"]*)" em atacado por (\d+) NDSCoins$`,
		func(player string, qty int, material string, price int) error {
			_, err := pool.Exec(ctx(), `
				INSERT INTO shop_listings
					(id, seller_uuid, seller_name, material, item_name, item_data, qty,
					 unit_price, price_mode)
				VALUES ($1, $2, $3, $4, $4, $5, $6, $7, 'wholesale')`,
				"list_test_"+uuidOf(player)[:8]+material, uuidOf(player), player, material,
				itemPayload(material), qty, price)
			return err
		})

	sc.Step(`^o anúncio de "([^"]*)" é de atacado$`, func(player string) error {
		var mode string
		if err := pool.QueryRow(ctx(), `
			SELECT price_mode FROM shop_listings
			WHERE seller_uuid = $1 AND removed_at IS NULL
			ORDER BY created_at DESC, id DESC LIMIT 1`, uuidOf(player)).Scan(&mode); err != nil {
			return err
		}
		if shop.PricingMode(mode) != shop.PriceWholesale {
			return fmt.Errorf("listing of %s is priced %q, expected wholesale", player, mode)
		}
		return nil
	})

	sc.Step(`^o anúncio de "([^"]*)" vale (\d+) NDSC$`, func(player string, want int) error {
		var got int64
		if err := pool.QueryRow(ctx(), `
			SELECT unit_price FROM shop_listings
			WHERE seller_uuid = $1 AND removed_at IS NULL
			ORDER BY created_at DESC, id DESC LIMIT 1`, uuidOf(player)).Scan(&got); err != nil {
			return err
		}
		if got != int64(want) {
			return fmt.Errorf("listing of %s is worth %d NDSC, expected %d", player, got, want)
		}
		return nil
	})

	/* --------------------------------------------------------- buy wholesale */

	sc.Step(`^o jogador "([^"]*)" clica no anúncio de "([^"]*)" de "([^"]*)"$`,
		func(buyer, material, seller string) error {
			return w.clickListing(buyer, material, seller)
		})

	sc.Step(`^o jogador "([^"]*)" compra o atacado de "([^"]*)" de "([^"]*)"$`,
		func(buyer, material, seller string) error {
			return w.clickListing(buyer, material, seller)
		})

	sc.Step(`^o jogador "([^"]*)" confirma "([^"]*)" unidades no prompt de compra do atacado de "([^"]*)" de "([^"]*)"$`,
		func(buyer, qty, material, seller string) error {
			id, err := listingIDOf(uuidOf(seller), material)
			if err != nil {
				return err
			}
			return w.answer("shop:"+uuidOf(seller), buyer, shop.PromptBuy+":"+id, qty)
		})

	// The seller answering the purchase prompt of their OWN listing: the click
	// that would open the prompt never happens (the owner click removes the
	// advert), so only the handler can refuse it.
	sc.Step(`^o jogador "([^"]*)" responde a compra do anúncio dele com "([^"]*)"$`,
		func(seller, qty string) error {
			id, err := liveListingOfSeller(uuidOf(seller))
			if err != nil {
				return err
			}
			return w.answer("shop:"+uuidOf(seller), seller, shop.PromptBuy+":"+id, qty)
		})
}

func chestStack(slot int, material, name string, amount int) ui.ChestItem {
	upper := strings.ToUpper(strings.TrimSpace(material))
	return ui.ChestItem{
		Slot:     slot,
		Material: upper,
		Name:     name,
		Data:     itemPayload(upper),
		Amount:   amount,
	}
}

func chestItemsFromTable(table *godog.Table) ([]ui.ChestItem, error) {
	if len(table.Rows) < 2 {
		return nil, fmt.Errorf("chest table has no rows")
	}
	items := make([]ui.ChestItem, 0, len(table.Rows)-1)
	for i, row := range table.Rows {
		if i == 0 {
			continue
		}
		if len(row.Cells) < 4 {
			return nil, fmt.Errorf("chest row %d has %d cells, expected 4", i, len(row.Cells))
		}
		slot, err := strconv.Atoi(strings.TrimSpace(row.Cells[0].Value))
		if err != nil {
			return nil, fmt.Errorf("chest row %d slot: %w", i, err)
		}
		material := strings.TrimSpace(row.Cells[1].Value)
		name := strings.TrimSpace(row.Cells[2].Value)
		qty, err := strconv.Atoi(strings.TrimSpace(row.Cells[3].Value))
		if err != nil {
			return nil, fmt.Errorf("chest row %d qty: %w", i, err)
		}
		items = append(items, chestStack(slot, material, name, qty))
	}
	return items, nil
}

func pricingModeOf(language string) (shop.PricingMode, error) {
	switch strings.ToLower(strings.TrimSpace(language)) {
	case "unitário", "unitario", "unit":
		return shop.PriceUnit, nil
	case "atacado", "wholesale":
		return shop.PriceWholesale, nil
	default:
		return "", fmt.Errorf("unknown pricing mode %q", language)
	}
}

// depositSellChest walks the real selling-chest flow: open the shop, click
// "Vender item", confirm the chest with the stacks the player deposited.
func (w *world) depositSellChest(player string, items []ui.ChestItem) error {
	if err := w.open("shop", player); err != nil {
		return err
	}
	if w.status != 200 {
		return fmt.Errorf("open shop: status %d (%s)", w.status, w.body)
	}
	it, ok := w.itemNamed("Vender item")
	if !ok {
		return fmt.Errorf("shop has no selling chest item: %s", w.body)
	}
	if err := w.click("shop", player, nil, it.Key); err != nil {
		return err
	}
	if !w.result.OK {
		return fmt.Errorf("opening the selling chest was refused: %s", w.body)
	}
	chest := w.result.Chest
	if chest == nil {
		return fmt.Errorf("selling chest did not open: %s", w.body)
	}
	return w.clickWithChest(chest.Screen, player, chest.ConfirmKey, items)
}

// priceBenchPrompt opens the price choice of one bench row, picks a mode and
// answers the price through the chat/Bigorna prompt.
func (w *world) priceBenchPrompt(player, slot, price string, mode shop.PricingMode) error {
	id, err := benchIDAt(uuidOf(player), slot)
	if err != nil {
		return err
	}
	if err := w.open("shop_shelf", player); err != nil {
		return err
	}
	if w.status != 200 {
		return fmt.Errorf("open shelf of %s: status %d (%s)", player, w.status, w.body)
	}
	if err := w.click("shop_shelf", player, nil, shelf.ItemPrefix+id); err != nil {
		return err
	}
	if !w.result.OK {
		return nil
	}
	if want := shelf.PriceScreen + ":" + id; w.render.Screen != want {
		return fmt.Errorf("clicking bench row %q opened %q, expected %q",
			id, w.render.Screen, want)
	}
	key := shelf.PriceKeyPrefix + id + ":" + string(mode)
	if err := w.click(w.render.Screen, player, nil, key); err != nil {
		return err
	}
	if !w.result.OK {
		return nil
	}
	if w.result.Prompt == nil {
		return fmt.Errorf("price mode did not ask for a price in chat: %s", w.body)
	}
	if w.result.Prompt.ID != key {
		return fmt.Errorf("price prompt %q, expected %q: %s",
			w.result.Prompt.ID, key, w.body)
	}
	return w.answer(w.render.Screen, player, w.result.Prompt.ID, price)
}

// announceBenchMode prices a bench row in the chosen mode and then clicks the
// priced row to publish it.
func (w *world) announceBenchMode(player, slot, price string, mode shop.PricingMode) error {
	if err := w.priceBenchPrompt(player, slot, price, mode); err != nil {
		return err
	}
	if !w.result.OK {
		return nil
	}
	id, err := benchIDAt(uuidOf(player), slot)
	if err != nil {
		return err
	}
	screen := w.render.Screen
	if !strings.HasPrefix(screen, "shop:") {
		return fmt.Errorf("pricing bench row opened %q, expected the owner's shop", screen)
	}
	return w.click(screen, player, nil, shelf.ItemPrefix+id)
}

// clickListing opens the seller's shop and clicks one listing. For a wholesale
// listing the click IS the purchase: no prompt opens.
func (w *world) clickListing(buyer, material, seller string) error {
	if err := w.open("shop:"+uuidOf(seller), buyer); err != nil {
		return err
	}
	if w.status != 200 {
		return fmt.Errorf("open shop of %s: status %d (%s)", seller, w.status, w.body)
	}
	it, ok := w.itemNamed(material)
	if !ok {
		return fmt.Errorf("shop of %s has no item %q: %s", seller, material, w.body)
	}
	return w.click("shop:"+uuidOf(seller), buyer, nil, it.Key)
}

// listingIDOf is the live listing of one seller holding a material.
func listingIDOf(sellerUUID, material string) (string, error) {
	var id string
	err := pool.QueryRow(context.Background(), `
		SELECT id FROM shop_listings
		WHERE seller_uuid = $1 AND lower(item_name) = lower($2) AND removed_at IS NULL
		ORDER BY created_at DESC, id DESC LIMIT 1`, sellerUUID, material).Scan(&id)
	if err != nil {
		return "", fmt.Errorf("no live listing of %q: %w", material, err)
	}
	return id, nil
}

// liveListingOfSeller is the newest live listing of one seller, regardless of
// item material.
func liveListingOfSeller(sellerUUID string) (string, error) {
	var id string
	err := pool.QueryRow(context.Background(), `
		SELECT id FROM shop_listings
		WHERE seller_uuid = $1 AND removed_at IS NULL
		ORDER BY created_at DESC, id DESC LIMIT 1`, sellerUUID).Scan(&id)
	if err != nil {
		return "", fmt.Errorf("no live listing of seller %q: %w", sellerUUID, err)
	}
	return id, nil
}
