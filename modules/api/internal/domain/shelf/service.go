// Package shelf is the selling bench: the items a player put aside to sell
// BEFORE deciding a price.
//
// ## Why it exists apart from `shop`
//
// A listing needs a price. The player picks the item first and types the price
// second, and between the two the item must live somewhere. Keeping it in the
// inventory would lose it on the first crash between "I picked it" and "I set the
// price"; writing it straight into `shop_listings` would need a listing the shop
// cannot sell. So the bench is custody WITHOUT a price: the item left the
// inventory, only its owner sees it, and it waits for a number.
//
// ## No chat
//
// The price is typed on an in-menu keypad, and the digits typed so far travel in
// the button key itself (`shelf_price:<id>:25:ok`). The API stores no half-typed
// price, so a restart mid-typing loses nothing — the next render rebuilds the
// keypad from the digits the click carried.
//
// ## Every exit has a compensation
//
// An item leaves the bench in exactly two ways: to a listing (same transaction,
// so it is never in neither place) and back to the inventory (marked, never
// deleted, and restored by id if the inventory refuses it).
package shelf

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/domain/menu"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/domain/shop"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/shared/cqrs"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/shared/errs"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/shared/ui"
)

// Slots is how many items fit on the bench. It matches the chest (36) so both
// screens share one grid, and the plugin draws them identically.
const Slots = 36

// MaxStack mirrors the listing ceiling: one bench entry becomes one listing.
const MaxStack = shop.MaxStack

// Keys the module derives. Every one carries the row id it acts on.
const (
	// ItemPrefix + row id is one item on the bench.
	ItemPrefix = "shelf.item."
	// AnnouncePrefix + row id announces a priced row directly, without the
	// courtesy click that opens the keypad first. It exists so the "announce
	// without a price" case is addressable as its own action instead of being
	// reachable only through the branch inside a click.
	AnnouncePrefix = "shelf.announce."
	// AddKey puts the item in the hand onto the bench.
	AddKey = "shelf.add"
	// GuideKey opens the how-it-works book.
	GuideKey = "shelf.guide"
	// BackKey goes to the shop (from the bench).
	BackKey = "shelf.back"
	// KeypadBackKey goes to the bench (from the price keypad). It exists apart
	// from BackKey because "one level up" means a different screen depending on
	// where the player is, and one key cannot answer both.
	KeypadBackKey = "shelf.price.back"

	// ActionAdd is the click behind AddKey.
	ActionAdd = "shelf_add"
	// ActionOpenItem is the click on an item: it opens the price keypad.
	ActionOpenItem = "shelf_item"
	// ActionAnnounce turns a priced row into a listing.
	ActionAnnounce = "shelf_announce"
	// ActionWithdraw takes one row back to the inventory.
	ActionWithdraw = "shelf_withdraw"
	// ActionPrice handles one keypad key.
	ActionPrice = "shelf_price"

	// PriceKeyPrefix begins a keypad key:
	// `shelf_price:<row id>:<digits>:<mode>:<digit|del|ok|withdraw|mode>`.
	//
	// The mode travels in the key like the digits do. It is what makes the
	// answer stateless: a click that says "wholesale" is a click made on a
	// keypad that was showing wholesale, so the confirm cannot save a price in
	// the mode the player stopped looking at.
	//
	// The segment is optional on the way IN: a key without it means per unit,
	// which is what an older plugin sends and what every listing written before
	// the mode existed meant.
	PriceKeyPrefix = "shelf_price:"
	// PriceScreen is the keypad template id, opened as
	// `shop_price:<row id>:<digits>:<mode>`.
	PriceScreen = "shop_price"
)

// Grid of the bench and of the keypad. Both are 54-slot screens with the same
// header/content/buttons rows as every other screen.
const (
	infoSlot  = 4
	contentAt = 9
	addAt     = 45
	guideAt   = 46
	backAt    = 51
	closeAt   = 53
	keypadAt  = 10
)

// Module plugs the bench into the screen kernel.
type Module struct {
	repo *Repo
}

// NewModule wires the repository.
func NewModule(repo *Repo) *Module { return &Module{repo: repo} }

func (*Module) Name() string { return "shelf" }

/* --------------------------------------------------------------- renderers */

func (m *Module) Renderers() map[string]menu.Renderer {
	return map[string]menu.Renderer{
		"shop_shelf": m.renderBench,
		"shop_price": m.renderKeypad,
	}
}

func (m *Module) renderBench(ctx context.Context, req menu.Request) (menu.Fragment, error) {
	entries, err := m.repo.List(ctx, req.Player.UUID)
	if err != nil {
		return menu.Fragment{}, err
	}

	items := []ui.Item{
		{
			Slot:     infoSlot,
			Key:      "shelf.info",
			Material: "CHEST",
			Name:     "&6&lPrateleira de venda",
			Lore: []string{
				"&7Ponha aqui o que você quer",
				"&7vender e defina o preço.",
				"",
				fmt.Sprintf("&7Itens: &f%d&7/&f%d", len(entries), Slots),
				"",
				"&8Nada aqui aparece para os",
				"&8outros até você anunciar.",
			},
		},
		{
			Slot:     addAt,
			Key:      AddKey,
			Material: "HOPPER",
			Name:     "&a&lAdicionar item da mão",
			Lore: []string{
				"&7Segure o item na mão e",
				"&7clique aqui.",
				"",
				"&8Cada clique põe uma pilha.",
			},
		},
		{
			Slot:     guideAt,
			Key:      GuideKey,
			Material: "WRITTEN_BOOK",
			Name:     "&e&lComo funciona",
			Lore:     []string{"&7O passo a passo.", "", "&eClique para ler."},
		},
		{
			Slot:           backAt,
			Key:            BackKey,
			Material:       ui.ControlBackMaterial,
			BannerPatterns: ui.ControlBannerPatterns("back"),
			Name:           "&cVoltar",
			Lore:           []string{"&7Volta para a loja."},
		},
		{
			Slot:           closeAt,
			Key:            "close",
			Material:       ui.ControlCloseMaterial,
			BannerPatterns: ui.ControlBannerPatterns("close"),
			Name:           "&cFechar",
			Lore:           []string{"&7Fecha o menu."},
		},
	}

	if len(entries) == 0 {
		items = append(items, ui.Item{
			Slot:     contentAt,
			Key:      "shelf.empty",
			Material: "PAPER",
			Name:     "&7&lPrateleira vazia",
			Lore: []string{
				"&7Nada aqui ainda.",
				"",
				"&eSegure o item e clique em",
				"&e\"Adicionar item da mão\".",
			},
		})
		return menu.Fragment{Items: items}, nil
	}

	for i, entry := range entries {
		items = append(items, benchItem(contentAt+i, entry))
	}
	return menu.Fragment{Items: items}, nil
}

// benchItem draws one row. The lore is the whole decision: what it is, how much
// of it, and — when a price is already set — for how much.
func benchItem(slot int, entry Entry) ui.Item {
	lore := []string{fmt.Sprintf("&7Quantidade: &f%d", entry.Qty)}
	if entry.UnitPrice == nil {
		lore = append(lore,
			"&cSem preço ainda",
			"",
			"&eClique para definir o preço.")
	} else {
		lore = append(lore, shop.PriceLore(*entry.UnitPrice, entry.PriceMode, entry.Qty)...)
		lore = append(lore,
			"&aClique para anunciar na loja.")
	}
	return ui.Item{
		Slot:     slot,
		Key:      ItemPrefix + entry.ID,
		Material: entry.Material,
		ItemData: entry.ItemData,
		Name:     "&f&l" + ui.StripColors(entry.ItemName),
		Lore:     lore,
		Amount:   clampAmount(entry.Qty),
		Glow:     entry.UnitPrice != nil,
	}
}

// renderKeypad draws the price screen for one row.
//
// The digits typed so far and the pricing mode come from the screen id
// (`shop_price:<id>:25:wholesale`), not from any stored state: the API keeps no
// half-typed price, so closing the menu mid-typing loses nothing.
//
// The mode lives in the same place as the digits for the same reason: it is the
// seller's pending choice, not a fact yet. It becomes a fact on "confirm".
func (m *Module) renderKeypad(ctx context.Context, req menu.Request) (menu.Fragment, error) {
	id, digits, mode, ok := splitPriceSlug(req.Slug)
	if !ok {
		return menu.Fragment{}, errs.ErrNotFound
	}
	entry, err := m.repo.Entry(ctx, id, req.Player.UUID)
	if err != nil {
		return menu.Fragment{}, err
	}

	shown := digits
	if shown == "" {
		shown = "_"
	}

	priceLine := "&7Preço de UMA unidade:"
	what := "por unidade"
	if mode == shop.PriceWholesale {
		priceLine = "&7Preço do estoque inteiro:"
		what = "pelo lote todo"
	}

	items := []ui.Item{
		{
			Slot:     infoSlot,
			Key:      "price.info",
			Material: entry.Material,
			Name:     "&e&lPreço de " + ui.StripColors(entry.ItemName),
			Lore: []string{
				fmt.Sprintf("&7Quantidade: &f%d", entry.Qty),
				"",
				priceLine,
				"&f&l" + shown + "&f NDSC",
				"",
				"&7Cobrando " + what + ".",
				"",
				"&8Use o teclado abaixo.",
			},
			Amount: clampAmount(entry.Qty),
		},
		{
			Slot:     keypadAt + 6,
			Key:      PriceKeyPrefix + id + ":" + digits + ":" + string(mode) + ":mode",
			Material: "COMPARATOR",
			Name:     "&b&lModo de preço",
			Lore:     modeLore(mode),
		},
		{
			Slot:           backAt,
			Key:            KeypadBackKey,
			Material:       ui.ControlBackMaterial,
			BannerPatterns: ui.ControlBannerPatterns("back"),
			Name:           "&cVoltar",
			Lore:           []string{"&7Volta para a prateleira."},
		},
		{
			Slot:           closeAt,
			Key:            "close",
			Material:       ui.ControlCloseMaterial,
			BannerPatterns: ui.ControlBannerPatterns("close"),
			Name:           "&cFechar",
			Lore:           []string{"&7Fecha o menu."},
		},
	}

	// Keypad: 1..9 in a 3x3 block, 0 and the actions on the row below, so it
	// reads like a phone.
	digitsPad := []struct {
		slot  int
		label string
		press string
	}{
		{keypadAt, "&f&l1", "1"}, {keypadAt + 1, "&f&l2", "2"}, {keypadAt + 2, "&f&l3", "3"},
		{keypadAt + 9, "&f&l4", "4"}, {keypadAt + 10, "&f&l5", "5"}, {keypadAt + 11, "&f&l6", "6"},
		{keypadAt + 18, "&f&l7", "7"}, {keypadAt + 19, "&f&l8", "8"}, {keypadAt + 20, "&f&l9", "9"},
		{keypadAt + 27, "&f&l0", "0"},
	}
	for _, key := range digitsPad {
		items = append(items, ui.Item{
			Slot: key.slot,
			Key:  priceKey(id, digits, mode, key.press),
			// The key changes with every press (it carries the digits typed so
			// far); the Icon is what the runtime overlay resolves.
			Icon:           "digit." + key.press,
			Material:       ui.ControlDigitMaterial,
			BannerPatterns: ui.DigitBannerPatterns(key.press),
			Name:           key.label,
			Lore:           []string{"&7Digita " + key.press + "."},
		})
	}
	items = append(items,
		ui.Item{
			Slot:           keypadAt + 28,
			Key:            priceKey(id, digits, mode, "del"),
			Icon:           "delete",
			Material:       ui.ControlDeleteMaterial,
			BannerPatterns: ui.ControlBannerPatterns("delete"),
			Name:           "&c&lApagar",
			Lore:           []string{"&7Apaga o último dígito."},
		},
		ui.Item{
			Slot:           keypadAt + 29,
			Key:            priceKey(id, digits, mode, "ok"),
			Icon:           "confirm",
			Material:       ui.ControlConfirmMaterial,
			BannerPatterns: ui.ControlBannerPatterns("confirm"),
			Name:           "&a&lConfirmar preço",
			Lore:           confirmLore(mode),
		},
		ui.Item{
			Slot:     keypadAt + 15,
			Key:      priceKey(id, digits, mode, "withdraw"),
			Material: "BARREL",
			Name:     "&e&lTirar da prateleira",
			Lore:     []string{"&7Devolve o item para a mochila."},
		},
	)
	return menu.Fragment{Items: items}, nil
}

// priceKey builds one keypad key. The mode travels in it so the confirm cannot
// disagree with the screen the player was looking at.
func priceKey(id, digits string, mode shop.PricingMode, pressed string) string {
	return PriceKeyPrefix + id + ":" + digits + ":" + string(mode) + ":" + pressed
}

// modeLore says what the mode does and what clicking does. It names the two
// readings with the same words the lore of the item uses, because the seller has
// to recognise the choice on the finished announcement.
func modeLore(mode shop.PricingMode) []string {
	if mode == shop.PriceWholesale {
		return []string{
			"&7Agora: &f&lestoque inteiro",
			"&7O comprador leva tudo de uma vez,",
			"&7pelo valor digitado.",
			"",
			"&eClique para cobrar por unidade.",
		}
	}
	return []string{
		"&7Agora: &f&lpor unidade",
		"&7O comprador escolhe quantas quer,",
		"&7pagando o valor digitado por cada.",
		"",
		"&eClique para cobrar pelo estoque inteiro.",
	}
}

func confirmLore(mode shop.PricingMode) []string {
	if mode == shop.PriceWholesale {
		return []string{"&7Salva o preço do &flote inteiro&7."}
	}
	return []string{"&7Salva o preço de &fcada unidade&7."}
}

/* ----------------------------------------------------------------- actions */

func (m *Module) Actions() map[string]menu.ActionHandler {
	return map[string]menu.ActionHandler{
		ActionAdd:      m.add,
		ActionOpenItem: m.openItem,
		ActionAnnounce: m.announce,
		ActionWithdraw: m.withdraw,
		ActionPrice:    m.price,
	}
}

func (*Module) Prompts() map[string]menu.ActionHandler { return nil }

func (*Module) ResolveKey(_ context.Context, key string, _ menu.Request) (ui.Action, bool) {
	if rest, ok := strings.CutPrefix(key, PriceKeyPrefix); ok {
		return ui.Action{Type: ActionPrice, Ref: rest}, true
	}
	if id, ok := strings.CutPrefix(key, ItemPrefix); ok {
		return ui.Action{Type: ActionOpenItem, Ref: id}, true
	}
	if id, ok := strings.CutPrefix(key, AnnouncePrefix); ok {
		return ui.Action{Type: ActionAnnounce, Ref: id}, true
	}
	switch key {
	case AddKey:
		return ui.Action{Type: ActionAdd}, true
	case GuideKey:
		return ui.Action{Type: "guide", Screen: "shop_shelf"}, true
	case KeypadBackKey:
		return ui.Action{Type: "open", Screen: "shop_shelf"}, true
	case BackKey:
		return ui.Action{Type: "open", Screen: "shop"}, true
	case "close":
		return ui.Action{Type: "close"}, true
	}
	return ui.Action{}, false
}

func (*Module) Placeholders(context.Context, menu.Request) (map[string]string, error) {
	return nil, nil
}

/* ---------------------------------------------------------------- handlers */

// add stores the stack in the hand on the bench, with no price yet.
func (m *Module) add(ctx context.Context, req menu.Request, _ ui.Action) (ui.Result, []cqrs.Event, error) {
	held := req.Held
	if held == nil || held.Data == "" || held.Amount <= 0 {
		return refused("&cSegure o item que quer vender na mão antes de clicar."), nil, nil
	}
	if held.Amount > MaxStack {
		return refused(fmt.Sprintf("&cUm item por vez cabe no máximo %d unidades.", MaxStack)), nil, nil
	}
	entry, err := m.repo.Add(ctx, Entry{
		SellerID:   req.Player.UUID,
		SellerName: req.Player.Name,
		Material:   materialOr(held.Material),
		ItemName:   itemNameOr(held.Name, held.Material),
		ItemData:   held.Data,
		Qty:        held.Amount,
	})
	switch {
	case errors.Is(err, ErrBenchFull):
		return refused("&cSua prateleira está cheia. Anuncie ou pegue algo antes."), nil, nil
	case err != nil:
		return ui.Result{}, nil, err
	}

	rendered, err := req.Render(ctx, "shop_shelf")
	if err != nil {
		return ui.Result{}, nil, err
	}
	return ui.Result{
		OK: true,
		Message: fmt.Sprintf("&aNa prateleira: &f%d %s&a. Agora defina o preço.",
			entry.Qty, ui.StripColors(entry.ItemName)),
		Sound:    ui.SoundSell,
		Open:     &rendered,
		TakeHeld: true,
		// The id the plugin sends back to `POST /v1/shelf/{id}/trim` when the
		// stack was not entirely in the inventory by the time it was removed.
		ShelfID: entry.ID,
	}, nil, nil
}

// openItem sends the player to the keypad when there is no price yet, and
// announces straight away when there is one.
func (m *Module) openItem(ctx context.Context, req menu.Request, action ui.Action) (ui.Result, []cqrs.Event, error) {
	entry, err := m.repo.Entry(ctx, action.Ref, req.Player.UUID)
	switch {
	case errors.Is(err, errs.ErrNotFound):
		return refused("&cEsse item não está mais na prateleira."), nil, nil
	case errors.Is(err, ErrNotOwner):
		return refused("&cEsse item não é seu."), nil, nil
	case err != nil:
		return ui.Result{}, nil, err
	}
	if entry.UnitPrice != nil {
		return m.announce(ctx, req, ui.Action{Ref: entry.ID})
	}
	return m.keypad(ctx, req, entry.ID, "", shop.PriceUnit)
}

// price handles one keypad click. The digits so far and the key pressed both
// arrive in the ref, so the API needs no state between clicks.
func (m *Module) price(ctx context.Context, req menu.Request, action ui.Action) (ui.Result, []cqrs.Event, error) {
	id, digits, mode, pressed, ok := splitPriceRef(action.Ref)
	if !ok {
		return refused("&cEsse botão do teclado não existe."), nil, nil
	}

	switch pressed {
	case "del":
		if digits != "" {
			digits = digits[:len(digits)-1]
		}
		return m.keypad(ctx, req, id, digits, mode)
	case "mode":
		// Switching the mode keeps the digits: the seller is choosing how to
		// read the number they already typed, not starting over.
		if mode == shop.PriceWholesale {
			mode = shop.PriceUnit
		} else {
			mode = shop.PriceWholesale
		}
		return m.keypad(ctx, req, id, digits, mode)
	case "withdraw":
		return m.withdraw(ctx, req, ui.Action{Ref: id})
	case "ok":
		return m.setPrice(ctx, req, id, digits, mode)
	}
	if len(digits) >= 10 {
		return refused("&cPreço longo demais."), nil, nil
	}
	if digits == "" && pressed == "0" {
		// A leading zero is noise: "05" is 5.
		return m.keypad(ctx, req, id, digits, mode)
	}
	return m.keypad(ctx, req, id, digits+pressed, mode)
}

func (m *Module) keypad(ctx context.Context, req menu.Request, id, digits string, mode shop.PricingMode) (ui.Result, []cqrs.Event, error) {
	rendered, err := req.Render(ctx, PriceScreen+":"+id+":"+digits+":"+string(mode))
	if err != nil {
		return ui.Result{}, nil, err
	}
	return ui.Result{OK: true, Open: &rendered}, nil, nil
}

// setPrice stores the price and the mode it was typed in, and returns to the
// owner's shop.
func (m *Module) setPrice(ctx context.Context, req menu.Request, id, digits string, mode shop.PricingMode) (ui.Result, []cqrs.Event, error) {
	price, ok := parsePrice(digits)
	if !ok {
		return refused(fmt.Sprintf(
			"&cPreço inválido. Digite um número de 1 a %s NDSC.",
			ui.AddThousands(int(shop.MaxUnitPrice)))), nil, nil
	}
	entry, err := m.repo.SetPrice(ctx, id, req.Player.UUID, price, mode)
	switch {
	case errors.Is(err, errs.ErrNotFound):
		return refused("&cEsse item não está mais na prateleira."), nil, nil
	case errors.Is(err, ErrNotOwner):
		return refused("&cEsse item não é seu."), nil, nil
	case err != nil:
		return ui.Result{}, nil, err
	}

	// Return to the owner's shop, not to the bench: pricing and announcing
	// both happen there now, and the native bench is a chest the plugin opens.
	rendered, err := req.Render(ctx, "shop:"+req.Player.UUID)
	if err != nil {
		return ui.Result{}, nil, err
	}
	message := fmt.Sprintf("&aPreço definido: &f%s NDSC&a por unidade de &f%s&a.",
		ui.AddThousands(int(price)), ui.StripColors(entry.ItemName))
	if mode == shop.PriceWholesale {
		message = fmt.Sprintf("&aPreço definido: &f%s NDSC&a pelo estoque inteiro (%d de &f%s&a).",
			ui.AddThousands(int(price)), entry.Qty, ui.StripColors(entry.ItemName))
	}
	return ui.Result{OK: true, Message: message, Open: &rendered}, nil, nil
}

// announce turns a priced bench row into a listing.
//
// The bench row and the listing change in ONE transaction: the row leaves the
// bench and the listing is inserted together, so there is no instant where the
// item is in neither place, and no instant where it is in both.
func (m *Module) announce(ctx context.Context, req menu.Request, action ui.Action) (ui.Result, []cqrs.Event, error) {
	listing, err := m.repo.Announce(ctx, action.Ref, req.Player.UUID)
	switch {
	case errors.Is(err, errs.ErrNotFound):
		return refused("&cEsse item não está mais na prateleira."), nil, nil
	case errors.Is(err, ErrNotOwner):
		return refused("&cEsse item não é seu."), nil, nil
	case errors.Is(err, ErrNoPrice):
		return refused("&cDefina o preço antes de anunciar."), nil, nil
	case err != nil:
		return ui.Result{}, nil, err
	}

	// After announcing, the player is taken to their own shop: the listing is
	// public now, and seeing it there is the confirmation that it worked. The
	// bench would be empty and say nothing.
	rendered, err := req.Render(ctx, "shop:"+req.Player.UUID)
	if err != nil {
		return ui.Result{}, nil, err
	}
	return ui.Result{
		OK: true,
		Message: fmt.Sprintf("&aAnúncio criado: &f%dx %s&a por &f%s NDSC&a cada.",
			listing.Qty, ui.StripColors(listing.ItemName),
			ui.AddThousands(int(listing.UnitPrice))),
		Sound: ui.SoundCreate,
		Open:  &rendered,
	}, []cqrs.Event{shop.ListingCreated{
		ListingID: listing.ID,
		SellerID:  listing.SellerID,
		Seller:    listing.Seller,
		ItemName:  listing.ItemName,
		Qty:       listing.Qty,
		UnitPrice: listing.UnitPrice,
		At:        m.repo.Now(),
	}}, nil
}

// withdraw takes one bench row back to the inventory.
//
// The row is MARKED removed, never deleted: the delivery happens in the plugin,
// and a failed delivery must be able to put the item back. The returned
// `ShelfID` is the idempotency key of that reversal.
func (m *Module) withdraw(ctx context.Context, req menu.Request, action ui.Action) (ui.Result, []cqrs.Event, error) {
	entry, err := m.repo.Remove(ctx, action.Ref, req.Player.UUID)
	switch {
	case errors.Is(err, errs.ErrNotFound):
		return refused("&cEsse item não está mais na prateleira."), nil, nil
	case errors.Is(err, ErrNotOwner):
		return refused("&cEsse item não é seu."), nil, nil
	case err != nil:
		return ui.Result{}, nil, err
	}

	rendered, err := req.Render(ctx, "shop_shelf")
	if err != nil {
		return ui.Result{}, nil, err
	}
	return ui.Result{
		OK: true,
		Message: fmt.Sprintf("&aVoltou para a mochila: &f%d %s&a.",
			entry.Qty, ui.StripColors(entry.ItemName)),
		Sound: ui.SoundTake,
		Open:  &rendered,
		Item: &ui.DeliveredItem{
			Material: entry.Material,
			Name:     entry.ItemName,
			Data:     entry.ItemData,
			Amount:   entry.Qty,
		},
		ShelfID: entry.ID,
	}, nil, nil
}

// Restore is the compensation of a withdrawal whose delivery failed: the item is
// the player's and the plugin had nowhere to put it, so the row becomes live
// again. Idempotent — a retried call changes nothing.
func (m *Module) Restore(ctx context.Context, command RestoreCommand) (cqrs.Outcome, error) {
	entry, err := m.repo.Restore(ctx, command.ShelfID, command.CallerUUID)
	switch {
	case errors.Is(err, errs.ErrNotFound):
		return cqrs.Outcome{Result: refused("&cEsse item não está mais na prateleira.")}, nil
	case errors.Is(err, ErrNotOwner):
		return cqrs.Outcome{Result: refused("&cEsse item não é seu.")}, nil
	case err != nil:
		return cqrs.Outcome{}, err
	}
	return cqrs.Outcome{Result: ui.Result{
		OK: true,
		Message: fmt.Sprintf(
			"&eA mochila não tinha espaço: &f%d %s&e voltaram para a prateleira.",
			entry.Qty, ui.StripColors(entry.ItemName)),
	}}, nil
}

// Trim corrects a bench deposit to the units that really left the inventory.
//
// The flow it belongs to: the bench deposit committed a row for N units and asked
// the plugin to take the stack; the plugin found fewer than N (dropped, stored,
// died in between). The bench must match reality, or it would hold units nobody
// handed over and announce them later as if they existed.
func (m *Module) Trim(ctx context.Context, command TrimCommand) (cqrs.Outcome, error) {
	entry, err := m.repo.Trim(ctx, command.ShelfID, command.CallerUUID, command.Taken)
	switch {
	case errors.Is(err, errs.ErrNotFound):
		return cqrs.Outcome{Result: refused("&cEsse item não está mais na prateleira.")}, nil
	case errors.Is(err, ErrNotOwner):
		return cqrs.Outcome{Result: refused("&cEsse item não é seu.")}, nil
	case errors.Is(err, ErrTooManyUnits):
		return cqrs.Outcome{Result: refused(
			"&cA prateleira não pode ter mais unidades do que foi guardado.")}, nil
	case err != nil:
		return cqrs.Outcome{}, err
	}
	if entry.Qty <= 0 {
		return cqrs.Outcome{Result: ui.Result{
			OK:      true,
			Message: "&eO item não estava mais na mochila: o depósito foi desfeito.",
		}}, nil
	}
	return cqrs.Outcome{Result: ui.Result{
		OK: true,
		Message: fmt.Sprintf(
			"&eSó &f%d %s&e estavam na mochila: a prateleira ficou com o que saiu.",
			entry.Qty, ui.StripColors(entry.ItemName)),
	}}, nil
}

/* ---------------------------------------------------------------- support */

// splitSlug reads "<id>:<digits>" from a screen slug.
// splitSlug reads "<id>:<digits>" from the price keypad screen. Kept for the
// callers that only need the two first fields; the keypad itself uses
// splitPriceSlug because it also carries the mode.
func splitSlug(slug string) (id, digits string, ok bool) {
	id, digits, found := strings.Cut(slug, ":")
	if !found || id == "" {
		return "", "", false
	}
	return id, digits, true
}

// splitPriceSlug reads "<id>:<digits>:<mode>" from the price keypad screen id.
// The mode segment is optional: a screen opened by an older plugin has no mode,
// and per-unit is what that keypad meant.
func splitPriceSlug(slug string) (id, digits string, mode shop.PricingMode, ok bool) {
	id, rest, found := strings.Cut(slug, ":")
	if !found || id == "" {
		return "", "", "", false
	}
	digits, modeName, hasMode := strings.Cut(rest, ":")
	if !hasMode {
		return id, digits, shop.PriceUnit, true
	}
	if shop.PricingMode(modeName) == shop.PriceWholesale {
		return id, digits, shop.PriceWholesale, true
	}
	return id, digits, shop.PriceUnit, true
}

// splitPriceRef reads "<id>:<digits>:<mode>:<pressed>" from a keypad key.
//
// Two formats are accepted on purpose:
//
//   - four segments: the current plugin, which sends the mode it was showing;
//   - three segments ("<id>:<digits>:<pressed>"): an older plugin, and per-unit
//     is the only reading that format ever meant.
//
// The id and the digits carry no colons, so splitting from the left is exact and
// the mode is a known word — there is no ambiguity to guess at.
func splitPriceRef(ref string) (id, digits string, mode shop.PricingMode, pressed string, ok bool) {
	parts := strings.Split(ref, ":")
	switch len(parts) {
	case 4:
		if parts[0] == "" {
			return "", "", "", "", false
		}
		return parts[0], parts[1], parseMode(parts[2]), parts[3], true
	case 3:
		if parts[0] == "" {
			return "", "", "", "", false
		}
		return parts[0], parts[1], shop.PriceUnit, parts[2], true
	}
	return "", "", "", "", false
}

func parseMode(name string) shop.PricingMode {
	if shop.PricingMode(name) == shop.PriceWholesale {
		return shop.PriceWholesale
	}
	return shop.PriceUnit
}

// parsePrice reads digits as an NDSCoin amount inside the allowed range.
func parsePrice(digits string) (int64, bool) {
	if digits == "" {
		return 0, false
	}
	price, err := strconv.ParseInt(digits, 10, 64)
	if err != nil || price <= 0 || price > shop.MaxUnitPrice {
		return 0, false
	}
	return price, true
}

func materialOr(material string) string {
	if material == "" {
		return "STONE"
	}
	return material
}

func itemNameOr(name, material string) string {
	if name != "" {
		return name
	}
	if material != "" {
		return material
	}
	return "Item"
}

func clampAmount(qty int) int {
	if qty <= 0 {
		return 1
	}
	if qty > 64 {
		return 64
	}
	return qty
}

func refused(message string) ui.Result {
	return ui.Result{OK: false, Message: message}
}
