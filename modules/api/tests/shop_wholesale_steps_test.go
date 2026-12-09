package tests

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/cucumber/godog"

	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/domain/shelf"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/domain/shop"
)

// The wholesale scenarios are about ONE decision written down once: the seller
// says "this price is for the whole batch", and the buyer cannot turn that into
// a per-unit price by typing a quantity. So the assertions read the DATABASE
// (`price_mode`, the lot price) and the render (what the lore promises), and
// they buy through the real clicks.
func registerShopWholesaleSteps(sc *godog.ScenarioContext, w *world) {
	ctx := func() context.Context { return context.Background() }

	/* ------------------------------------------------ o modo no teclado */

	sc.Step(`^o jogador "([^"]*)" escolhe o modo atacado no teclado de preço$`,
		func(player string) error {
			id := w.currentPriceRow
			if id == "" {
				return fmt.Errorf("no price keypad is open")
			}
			return w.click(shelf.PriceScreen+":"+id+":", player, nil,
				shelf.PriceKeyPrefix+id+"::mode")
		})

	sc.Step(`^o jogador "([^"]*)" define o preço do slot "([^"]*)" da prateleira em "([^"]*)" no modo atacado$`,
		func(player, slot, price string) error {
			return w.priceBenchMode(player, slot, price, shop.PriceWholesale)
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

	/* -------------------------------------------------- anunciar em atacado */

	sc.Step(`^o jogador "([^"]*)" anuncia o item da mão em atacado por "([^"]*)"$`,
		func(player, price string) error {
			return w.announceMode(player, price, shop.PriceWholesale)
		})

	sc.Step(`^o jogador "([^"]*)" tenta anunciar o item da mão em atacado por "([^"]*)"$`,
		func(player, price string) error {
			return w.announceMode(player, price, shop.PriceWholesale)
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

	/* ---------------------------------------------------- comprar o atacado */

	sc.Step(`^o jogador "([^"]*)" clica no anúncio de "([^"]*)" de "([^"]*)"$`,
		func(buyer, material, seller string) error {
			return w.clickListing(buyer, material, seller)
		})

	sc.Step(`^o jogador "([^"]*)" compra o atacado de "([^"]*)" de "([^"]*)"$`,
		func(buyer, material, seller string) error {
			return w.clickListing(buyer, material, seller)
		})

	sc.Step(`^o jogador "([^"]*)" confirma "([^"]*)" unidades no teclado do atacado de "([^"]*)" de "([^"]*)"$`,
		func(buyer, qty, material, seller string) error {
			id, err := listingIDOf(uuidOf(seller), material)
			if err != nil {
				return err
			}
			digits := "1"
			if _, err := strconv.Atoi(qty); err != nil {
				digits = qty
			}
			return w.click(shop.BuyScreen+":"+id+":"+digits, buyer, nil,
				shop.BuyKeyPrefix+id+":"+digits+":ok")
		})
}

// clickListing opens the seller's shop and clicks one listing. For a wholesale
// listing the click IS the purchase: no keypad opens.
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

// priceBenchMode types a price with a chosen mode: the mode is the segment
// before the pressed key on every click, exactly like the digits.
func (w *world) priceBenchMode(player, slot, price string, mode shop.PricingMode) error {
	id, err := benchIDAt(uuidOf(player), slot)
	if err != nil {
		return err
	}
	digits := ""
	for _, digit := range price {
		key := shelf.PriceKeyPrefix + id + ":" + digits + ":" + string(mode) + ":" + string(digit)
		if err := w.click(shelf.PriceScreen+":"+id+":"+digits+":"+string(mode), player, nil, key); err != nil {
			return err
		}
		digits += string(digit)
	}
	return w.click(shelf.PriceScreen+":"+id+":"+digits+":"+string(mode), player, nil,
		shelf.PriceKeyPrefix+id+":"+digits+":"+string(mode)+":ok")
}

// announceMode is announce() with the mode the seller picked on the keypad.
func (w *world) announceMode(player, price string, mode shop.PricingMode) error {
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
	if err := w.click(w.result.Open.Screen, player, nil, shelf.AddKey); err != nil {
		return err
	}
	if !w.result.OK {
		return nil
	}
	id, err := benchIDAt(uuidOf(player), "0")
	if err != nil {
		return err
	}
	if err := w.priceBenchMode(player, "0", price, mode); err != nil {
		return err
	}
	if !w.result.OK {
		return nil
	}
	if strings.TrimSpace(id) == "" {
		return fmt.Errorf("no bench row to announce")
	}
	return w.click("shop_shelf", player, nil, shelf.AnnouncePrefix+id)
}
