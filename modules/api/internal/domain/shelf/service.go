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
// ## Prices are asked by prompt
//
// The seller clicks how the row is priced (per unit or for the whole batch)
// and the price arrives through a chat/Bigorna prompt (`shelf_price:<id>:unit`
// or `shelf_price:<id>:wholesale`). The API stores no half-typed price.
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
	// courtesy click that opens the price screen first.
	AnnouncePrefix = "shelf.announce."
	// AddKey is kept for the legacy held-item handler; the bench screen no
	// longer draws it.
	AddKey = "shelf.add"
	// GuideKey opens the how-it-works book.
	GuideKey = "shelf.guide"
	// BackKey goes to the owner's shop (from the bench).
	BackKey = "shelf.back"
	// KeypadBackKey goes to the bench (from the price screen). It exists apart
	// from BackKey because "one level up" means a different screen depending on
	// where the player is, and one key cannot answer both.
	KeypadBackKey = "shelf.price.back"

	// ActionAdd is the legacy click behind AddKey.
	ActionAdd = "shelf_add"
	// ActionOpenItem is the click on an item: it opens the price screen when
	// there is no price yet, and announces straight away when there is one.
	ActionOpenItem = "shelf_item"
	// ActionAnnounce turns a priced row into a listing.
	ActionAnnounce = "shelf_announce"
	// ActionWithdraw takes one row back to the inventory.
	ActionWithdraw = "shelf_withdraw"
	// ActionPrice opens the price prompt for the chosen mode (`unit` or
	// `wholesale`).
	ActionPrice = "shelf_price"
	// PromptPrice is the prompt handler that receives the typed price. The row
	// id and the mode travel in the prompt id:
	// `shelf_price:<row id>:<unit|wholesale>`.
	PromptPrice = "shelf_price"

	// PriceKeyPrefix begins a mode button key and the prompt id it returns:
	// `shelf_price:<row id>:<unit|wholesale>`. The suffix `:withdraw` is the
	// screen's secondary button to take the row back to the inventory.
	PriceKeyPrefix = "shelf_price:"
	// PriceScreen is the price choice template id, opened as
	// `shop_price:<row id>`.
	PriceScreen = "shop_price"
)

// Grid of the bench and of the price choice screen. Both are 54-slot screens
// with the same header/content/buttons rows as every other screen.
const (
	infoSlot  = 4
	contentAt = 9
	guideAt   = 46
	backAt    = 45
	closeAt   = 53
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
		"shop_price": m.renderPriceChoice,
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
				"&7Os itens guardados no baú",
				"&7esperam o preço para vender.",
				"",
				fmt.Sprintf("&7Itens: &f%d&7/&f%d", len(entries), Slots),
				"",
				"&8Nada aqui aparece para os",
				"&8outros até você anunciar.",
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
			Lore:           []string{"&7Volta para a sua loja."},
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
				"&eClique em \"Vender item\" na loja",
				"&epara depositar itens no baú.",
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

// renderPriceChoice draws the price choice screen for one row: the seller picks
// whether the row is sold per unit or as a whole batch, and the click opens the
// chat/Bigorna prompt for that mode. There are no digits here any more.
func (m *Module) renderPriceChoice(ctx context.Context, req menu.Request) (menu.Fragment, error) {
	id, ok := priceEntryID(req.Slug)
	if !ok {
		return menu.Fragment{}, errs.ErrNotFound
	}
	entry, err := m.repo.Entry(ctx, id, req.Player.UUID)
	if err != nil {
		return menu.Fragment{}, err
	}

	lore := []string{
		fmt.Sprintf("&7Quantidade: &f%d", entry.Qty),
		"",
		"&7Escolha como quer cobrar:",
		"&fPor unidade &7ou &flote inteiro&7.",
	}
	if entry.UnitPrice != nil {
		lore = append(lore, "", "&7Preço atual:")
		lore = append(lore, shop.PriceLore(*entry.UnitPrice, entry.PriceMode, entry.Qty)...)
	}

	items := []ui.Item{
		{
			Slot:     infoSlot,
			Key:      "price.info",
			Material: entry.Material,
			ItemData: entry.ItemData,
			Name:     "&e&lPreço de " + ui.StripColors(entry.ItemName),
			Lore:     lore,
			Amount:   clampAmount(entry.Qty),
		},
		{
			Slot:     20,
			Key:      PriceKeyPrefix + id + ":unit",
			Material: "EMERALD",
			Name:     "&a&lPor unidade",
			Lore: []string{
				"&7O comprador escolhe quantas",
				"&7unidades quer comprar, pagando",
				"&7o preço de cada uma.",
				"",
				"&eClique e digite o preço.",
			},
		},
		{
			Slot:     24,
			Key:      PriceKeyPrefix + id + ":wholesale",
			Material: "CHEST",
			Name:     "&6&lLote inteiro (atacado)",
			Lore: []string{
				"&7O comprador leva todas as",
				fmt.Sprintf("&f%d unidades&7 de uma vez,", entry.Qty),
				"&7por um preço só.",
				"",
				"&eClique e digite o preço.",
			},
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
			Slot:     guideAt,
			Key:      GuideKey,
			Material: "WRITTEN_BOOK",
			Name:     "&e&lComo funciona",
			Lore:     []string{"&7O passo a passo.", "", "&eClique para ler."},
		},
		{
			Slot:     47,
			Key:      PriceKeyPrefix + id + ":withdraw",
			Material: "BARREL",
			Name:     "&e&lTirar da prateleira",
			Lore:     []string{"&7Devolve o item para a mochila."},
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
	return menu.Fragment{Items: items}, nil
}

/* ----------------------------------------------------------------- actions */

func (m *Module) Actions() map[string]menu.ActionHandler {
	return map[string]menu.ActionHandler{
		ActionAdd:      m.add,
		ActionOpenItem: m.openItem,
		ActionAnnounce: m.announce,
		ActionWithdraw: m.withdraw,
		ActionPrice:    m.priceChoice,
		// The sell chest controls live here because the shelf owns the bench
		// and the shop cannot import it (the shelf imports shop).
		shop.ActionSellConfirm: m.sellConfirm,
		shop.ActionSellCancel:  m.sellCancel,
	}
}

func (m *Module) Prompts() map[string]menu.ActionHandler {
	return map[string]menu.ActionHandler{
		PromptPrice: m.answerPrice,
	}
}

func (*Module) ResolveKey(_ context.Context, key string, req menu.Request) (ui.Action, bool) {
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
	case shop.SellConfirmKey:
		return ui.Action{Type: shop.ActionSellConfirm}, true
	case shop.SellCancelKey:
		return ui.Action{Type: shop.ActionSellCancel}, true
	case AddKey:
		return ui.Action{Type: ActionAdd}, true
	case GuideKey:
		return ui.Action{Type: "guide", Screen: "shop_shelf"}, true
	case KeypadBackKey:
		return ui.Action{Type: "open", Screen: "shop_shelf"}, true
	case BackKey:
		if req.Player.UUID != "" {
			return ui.Action{Type: "open", Screen: "shop:" + req.Player.UUID}, true
		}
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

// openItem opens the price choice screen when the row has no price yet, and
// announces straight away when it already has one.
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
	rendered, err := req.Render(ctx, PriceScreen+":"+entry.ID)
	if err != nil {
		return ui.Result{}, nil, err
	}
	return ui.Result{OK: true, Open: &rendered}, nil, nil
}

// priceChoice handles a click on the price choice screen: per unit, whole
// batch, or withdraw. The first two open a chat/Bigorna prompt for the price.
func (m *Module) priceChoice(ctx context.Context, req menu.Request, action ui.Action) (ui.Result, []cqrs.Event, error) {
	id, choice, ok := splitPriceChoiceRef(action.Ref)
	if !ok {
		return refused("&cEsse botão de preço não existe."), nil, nil
	}
	if choice == "withdraw" {
		return m.withdraw(ctx, req, ui.Action{Ref: id})
	}
	mode, ok := priceModeOf(choice)
	if !ok {
		return refused("&cEsse botão de preço não existe."), nil, nil
	}
	entry, err := m.repo.Entry(ctx, id, req.Player.UUID)
	switch {
	case errors.Is(err, errs.ErrNotFound):
		return refused("&cEsse item não está mais na prateleira."), nil, nil
	case errors.Is(err, ErrNotOwner):
		return refused("&cEsse item não é seu."), nil, nil
	case err != nil:
		return ui.Result{}, nil, err
	}
	text := fmt.Sprintf(
		"&eDigite o preço por unidade de &f%s&e em NDSC (1 a %s).",
		ui.StripColors(entry.ItemName), ui.AddThousands(int(shop.MaxUnitPrice)))
	if mode == shop.PriceWholesale {
		text = fmt.Sprintf(
			"&eDigite o preço pelo lote inteiro (%d un. de &f%s&e) em NDSC (1 a %s).",
			entry.Qty, ui.StripColors(entry.ItemName), ui.AddThousands(int(shop.MaxUnitPrice)))
	}
	return ui.Result{
		OK: true,
		Prompt: &ui.Prompt{
			ID:   PriceKeyPrefix + id + ":" + string(mode),
			Text: text,
		},
	}, nil, nil
}

// answerPrice receives the price typed in the prompt (`shelf_price:<id>:<mode>`)
// and saves it in the chosen mode.
func (m *Module) answerPrice(ctx context.Context, req menu.Request, action ui.Action) (ui.Result, []cqrs.Event, error) {
	id, modeName, ok := strings.Cut(action.Ref, ":")
	if !ok || id == "" {
		return refused("&cEsse pedido de preço não existe mais."), nil, nil
	}
	mode, ok := priceModeOf(modeName)
	if !ok {
		return refused("&cEsse pedido de preço não existe mais."), nil, nil
	}
	price, ok := parsePrice(action.Text)
	if !ok {
		return refused(fmt.Sprintf(
			"&cPreço inválido. Digite um número de 1 a %s NDSC.",
			ui.AddThousands(int(shop.MaxUnitPrice)))), nil, nil
	}
	return m.setPrice(ctx, req, id, price, mode)
}

// setPrice stores the price and the mode chosen on the price screen, and
// returns to the owner's shop.
func (m *Module) setPrice(ctx context.Context, req menu.Request, id string, price int64, mode shop.PricingMode) (ui.Result, []cqrs.Event, error) {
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
		message = fmt.Sprintf("&aPreço definido: &f%s NDSC&a pelo lote inteiro (%d un. de &f%s&a).",
			ui.AddThousands(int(price)), entry.Qty, ui.StripColors(entry.ItemName))
	}
	return ui.Result{OK: true, Message: message, Sound: ui.SoundCreate, Open: &rendered}, nil, nil
}

// sellConfirm groups the stacks deposited in the selling chest and writes them
// on the bench in ONE transaction, with no price.
//
// The grouping identity is (normalized material, item name, item data): two
// stacks of the same enchanted sword become one row, an enchanted and a plain
// sword stay apart. A group larger than shop.MaxStack (192 units, the listing
// ceiling) is split into several rows of at most 192 units; each row becomes
// its own announcement later. If the bench cannot hold every row, nothing is
// written and the chest stays open so the player loses nothing.
func (m *Module) sellConfirm(ctx context.Context, req menu.Request, _ ui.Action) (ui.Result, []cqrs.Event, error) {
	type groupKey struct {
		material string
		name     string
		data     string
	}
	type group struct {
		key    groupKey
		total  int
		stacks int
	}

	groups := make([]*group, 0)
	byKey := make(map[groupKey]*group)
	for _, item := range req.Chest {
		// Slots outside the chest are noise from an older/newer client: ignore
		// them instead of refusing the whole deposit.
		if item.Slot < 0 || item.Slot >= Slots {
			continue
		}
		material := strings.ToUpper(strings.TrimSpace(item.Material))
		if material == "" || strings.TrimSpace(item.Data) == "" {
			return refused("&cO baú tem um item inválido. Retire-o e tente de novo."), nil, nil
		}
		if item.Amount <= 0 {
			return refused("&cO baú tem uma pilha vazia. Retire-a e tente de novo."), nil, nil
		}
		// A real Minecraft stack fits 64 units. Refuse anything larger instead
		// of silently truncating the player's deposit.
		if item.Amount > 64 {
			return refused("&cCada pilha do baú pode ter no máximo 64 unidades."), nil, nil
		}
		name := strings.TrimSpace(item.Name)
		if name == "" {
			name = material
		}
		key := groupKey{material: material, name: name, data: item.Data}
		g, found := byKey[key]
		if !found {
			g = &group{key: key}
			byKey[key] = g
			groups = append(groups, g)
		}
		g.total += item.Amount
		g.stacks++
	}
	if len(groups) == 0 {
		return refused("&cColoque os itens no baú antes de confirmar."), nil, nil
	}

	entries := make([]Entry, 0, len(groups))
	for _, g := range groups {
		remaining := g.total
		for remaining > 0 {
			qty := remaining
			if qty > MaxStack {
				qty = MaxStack
			}
			entries = append(entries, Entry{
				SellerID:   req.Player.UUID,
				SellerName: req.Player.Name,
				Material:   g.key.material,
				ItemName:   g.key.name,
				ItemData:   g.key.data,
				Qty:        qty,
			})
			remaining -= qty
		}
	}

	if _, err := m.repo.AddMany(ctx, entries); err != nil {
		if errors.Is(err, ErrBenchFull) {
			return refused("&cSua prateleira está cheia. Anuncie ou tire algo antes."), nil, nil
		}
		return ui.Result{}, nil, err
	}

	rendered, err := req.Render(ctx, "shop_shelf")
	if err != nil {
		return ui.Result{}, nil, err
	}
	parts := make([]string, 0, len(groups))
	for _, g := range groups {
		parts = append(parts, fmt.Sprintf("&f%dx %s (%d un.)",
			g.stacks, ui.StripColors(g.key.name), g.total))
	}
	return ui.Result{
		OK:      true,
		Message: "&aItens guardados: " + strings.Join(parts, "&a, ") + "&a.",
		Sound:   ui.SoundSell,
		Open:    &rendered,
	}, nil, nil
}

// sellCancel closes the selling chest without writing anything. The plugin
// returns the deposited stacks to the player's inventory.
func (m *Module) sellCancel(_ context.Context, _ menu.Request, _ ui.Action) (ui.Result, []cqrs.Event, error) {
	return ui.Result{OK: true, Close: true}, nil, nil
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
	message := fmt.Sprintf("&aAnúncio criado: &f%dx %s&a por &f%s NDSC&a cada.",
		listing.Qty, ui.StripColors(listing.ItemName),
		ui.AddThousands(int(listing.UnitPrice)))
	if listing.PriceMode == shop.PriceWholesale {
		message = fmt.Sprintf("&aAnúncio criado: &f%dx %s&a por &f%s NDSC&a pelo lote inteiro.",
			listing.Qty, ui.StripColors(listing.ItemName),
			ui.AddThousands(int(listing.UnitPrice)))
	}
	return ui.Result{
		OK:      true,
		Message: message,
		Sound:   ui.SoundCreate,
		Open:    &rendered,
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

// priceEntryID reads the bench row id from the `shop_price:<row id>` slug.
// A legacy suffix after the id is ignored: the price screen only needs the row.
func priceEntryID(slug string) (string, bool) {
	id, _, _ := strings.Cut(slug, ":")
	if id == "" {
		return "", false
	}
	return id, true
}

// splitPriceChoiceRef reads "<row id>:<unit|wholesale|withdraw>" from a price
// screen button key.
func splitPriceChoiceRef(ref string) (id, choice string, ok bool) {
	id, choice, found := strings.Cut(ref, ":")
	if !found || id == "" || choice == "" {
		return "", "", false
	}
	return id, choice, true
}

// priceModeOf maps the button/prompt suffix to the pricing mode.
func priceModeOf(name string) (shop.PricingMode, bool) {
	switch name {
	case string(shop.PriceUnit):
		return shop.PriceUnit, true
	case string(shop.PriceWholesale):
		return shop.PriceWholesale, true
	}
	return "", false
}

// parsePrice reads a typed NDSCoin amount inside the allowed range.
func parsePrice(text string) (int64, bool) {
	clean := strings.TrimSpace(text)
	clean = strings.TrimSuffix(clean, ",00")
	clean = strings.TrimSuffix(clean, ".00")
	if clean == "" {
		return 0, false
	}
	price, err := strconv.ParseInt(clean, 10, 64)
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
