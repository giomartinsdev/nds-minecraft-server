package shop

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/domain/heartstore"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/domain/menu"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/shared/cqrs"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/shared/errs"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/shared/ui"
)

// Keys the module draws and the database does not store.
//
// Every one of them carries a row id in the suffix (`shop.item.<id>`), because
// the list is derived on every render — a listing has no `screen_items` row.
const (
	// SellerPrefix + seller UUID was one row of the old market list. It is kept
	// ONLY so an old menu still open resolves to the seller's shelf instead of
	// dying on an unknown key; nothing draws it any more.
	SellerPrefix = "shop.seller."
	// ListingPrefix + listing id is one offer inside a group.
	ListingPrefix = "shop.item."
	// GroupPrefix + the newest listing id of the group is one ITEM of the market.
	// The listing id IS the group's identity: it carries the (material, name,
	// payload) triple the group was folded by, so no hash and no extra index.
	GroupPrefix = "shop.group."
	// SellersKey opens the market the OLD way: one row per player, each opening
	// that player's shelf. The grouped market is the default; this is the view
	// for whoever thinks in people instead of items.
	SellersKey = "shop.sellers"
	// MineKey opens the viewer's own shop. The action needs the player's UUID,
	// which only the request carries, so it is derived.
	MineKey = "shop.mine"
	// ChestKey opens the selling bench, where an item waits for a price.
	ChestKey = "shop.chest"
	// BackKey goes up one level: from a shelf to the market, from the market to
	// the home. It is derived because "one level" depends on WHICH shop screen
	// is open, and the database cannot know that.
	BackKey = "shop.back"

	// BuyScreen is the quantity keypad of a purchase, opened as
	// `shop_buy:<listing id>:<digits>`.
	//
	// The digits travel IN THE SCREEN ID and in the button keys, so the API
	// stores no half-typed quantity: closing the menu mid-typing loses nothing,
	// and a restart between two keys cannot resurrect a stale question.
	BuyScreen = "shop_buy"
	// BuyKeyPrefix begins a keypad key:
	// `shop_buy:<listing id>:<digits>:<digit|del|ok>`.
	BuyKeyPrefix = "shop_buy:"

	// HeartPriceScreen is the price keypad of a heart advertised in the
	// market, opened as `hearts_price:<kind>:<digits>`. It lives HERE and not
	// in the hearts module because the click CREATES a listing, and the
	// listing belongs to the market.
	HeartPriceScreen = "hearts_price"
	// HeartPriceKeyPrefix begins one key of that keypad:
	// `hearts_price:<kind>:<digits>:<digit|del|ok|back>`.
	HeartPriceKeyPrefix = "hearts_price:"
	// ActionHeartPrice handles one key of the heart price keypad.
	ActionHeartPrice = "hearts_price"

	// ActionItem decides between removing (own listing) and buying (somebody
	// else's) — the two share one key, so the decision needs the database.
	ActionItem = "shop_item"
	// ActionBuy handles one keypad key of a purchase (a digit, backspace or
	// confirm).
	ActionBuy = "shop_buy"
	// ActionChest opens the selling bench: the screen where the player puts the
	// item aside and types the price on an in-menu keypad.
	ActionChest = "shop_chest"

	// Slots the module draws. They exist in the database as glass, so a screen
	// without the item shows a filler instead of a hole.
	//
	// The shop's controls live in ONE bar, beside Voltar and Fechar: Minha loja,
	// Vender item, Lojas dos jogadores and the three order filters. The filters
	// are part of the same row because they are buttons the player uses there,
	// not a legend of the header.
	//
	//   row 1 (0..8):  the pager arrows in the corners (0 and 8)
	//   rows 2..5 (9..44): the list band
	//   row 6 (45..53): Voltar, Minha loja, Vender item, saldo,
	//                   Lojas dos jogadores, three sorts (50/51/52), Fechar
	walletSlot    = 48
	chestSlot     = 47
	mineSlot      = 46
	backSlot      = 45
	closeSlot     = 53
	listStart     = 9
	sortNewSlot   = 50
	sortCheapSlot = 51
	sortStockSlot = 52
	// The pager lives in the HEADER corners: the bottom row is full (nine
	// doors/filters) and an arrow is not a door of the module.
	pagerPrevSlot = 0
	pagerNextSlot = 8
	// sellersSlot is the door to the OLD view, one row per player. It sits at the
	// end of the control bar because it is navigation of the same kind: another
	// angle on the market, not a row of it.
	sellersSlot = 49
	// groupInfoSlot is the header of one item's offers: the item itself on the
	// left end of the header row, away from the filters and the list so nothing
	// fights for a slot.
	groupInfoSlot = 4
	// padAt is where the keypad digits start. It is the SAME grid as the
	// seller's price keypad (`shelf.keypadAt`): one layout for every keypad, so
	// a player who learned one already knows the other.
	padAt       = 10
	listEnd     = 45
	maxNameSize = 32
)

// Module plugs the market into the screen kernel.
type Module struct {
	repo *Repo
	// hearts is the read-only mirror of the NDSHearts ownership. It is optional:
	// a shop without it can still advertise a heart (the screen only offers the
	// door when the portrait says the viewer owns it), it just cannot confirm
	// against the durable table that the seller still holds it.
	hearts *heartstore.Repo
	// now is injectable so a test can move to the next day.
	now func() time.Time
}

// NewModule wires the repository.
func NewModule(repo *Repo, now func() time.Time) *Module {
	if now == nil {
		now = time.Now
	}
	return &Module{repo: repo, now: now}
}

// SetHearts wires the ownership mirror used to confirm a heart is still the
// seller's before the advert goes up. Kept out of NewModule so every existing
// caller keeps compiling.
func (m *Module) SetHearts(hearts *heartstore.Repo) *Module {
	m.hearts = hearts
	return m
}

func (*Module) Name() string { return "shop" }

/* --------------------------------------------------------------- renderers */

func (m *Module) Renderers() map[string]menu.Renderer {
	renderers := map[string]menu.Renderer{
		// One template for the market list AND for one player's shop: the slug
		// of the screen id says which (`shop` vs `shop:<uuid>`), so a new
		// player never needs a new screen.
		"shop":     m.renderShop,
		"forbes":   m.renderForbes,
		"shop_buy": m.renderQuantityPad,
		// The price keypad of a heart advert. Same layout as the seller's price
		// keypad, but the confirm creates the listing (there is no item in the
		// hand to deposit first).
		HeartPriceScreen: m.renderHeartPricePad,
		// The admin central draws most rows from `screen_items`; the tax row
		// carries a VALUE the database owns, so the module paints it over the
		// static frame (the same decoration the inbox does on the home).
		"ndsa": m.renderAdminTax,
	}
	for name, fn := range m.orderRenderers() {
		renderers[name] = fn
	}
	return renderers
}

// shopSlug splits the shop screen id into the three screens the module draws:
//
//	""                  market, newest first, page 1
//	"cheap"             market, cheapest first, page 1
//	"cheap:2"           market, cheapest first, page 2
//	"page:2"            market, newest first, page 2 (an old menu still open)
//	"item:<id>"         every offer of the item behind that listing
//	"item:<id>:cheap:2" the same, cheapest first, page 2
//	"<uuid>"            the VIEWER's own shelf (bench, listings, chest)
//	"<uuid>:2"          the same, page 2
//
// The sort and the page travel in the id for the same reason the keypad's
// digits do: the API stores no navigation state between two clicks. A uuid
// never contains a colon and is never one of the sort names, so the parses are
// unambiguous.
func shopSlug(slug string) (kind, arg string, mode SortMode, page int) {
	mode, page = SortNew, 1
	if slug == "" {
		return "market", "", mode, page
	}
	if rest, ok := strings.CutPrefix(slug, "item:"); ok {
		parts := strings.Split(rest, ":")
		arg = parts[0]
		if len(parts) >= 2 {
			mode = sortOf(parts[1])
		}
		if len(parts) >= 3 {
			page = ui.PageOf(parts[2])
		}
		return "group", arg, mode, page
	}
	if rest, ok := strings.CutPrefix(slug, "page:"); ok {
		return "market", "", mode, ui.PageOf(rest)
	}
	// The old view: one row per player. It has a page and nothing else — no
	// sort, no drill-down, because a player is already the whole row.
	if slug == "sellers" {
		return "sellers", "", mode, 1
	}
	if rest, ok := strings.CutPrefix(slug, "sellers:"); ok {
		return "sellers", "", mode, ui.PageOf(rest)
	}
	head, tail := slug, ""
	if i := strings.LastIndex(slug, ":"); i >= 0 {
		head, tail = slug[:i], slug[i+1:]
	}
	switch SortMode(head) {
	case SortNew, SortCheap, SortStock:
		if tail == "" {
			return "market", "", SortMode(head), 1
		}
		return "market", "", SortMode(head), ui.PageOf(tail)
	}
	return "shop", head, SortNew, ui.PageOf(tail)
}

// marketSlug rebuilds the market id for a sort and a page: the plain id for the
// default order's first page, so the common case stays `shop`.
func marketSlug(mode SortMode, page int) string {
	if page < 1 {
		page = 1
	}
	if mode == SortNew && page == 1 {
		return "shop"
	}
	if page == 1 {
		return "shop:" + string(mode)
	}
	return fmt.Sprintf("shop:%s:%d", mode, page)
}

// groupSlug is the drill-down of one item: the same sort and page grammar as the
// market, hung off the listing that identifies the item.
func groupSlug(listingID string, mode SortMode, page int) string {
	if page < 1 {
		page = 1
	}
	if mode == SortNew && page == 1 {
		return "shop:item:" + listingID
	}
	return fmt.Sprintf("shop:item:%s:%s:%d", listingID, mode, page)
}

// bumpShopSlug rebuilds the screen id of the ADJACENT page, keeping whichever
// list and order the slug points at.
func bumpShopSlug(slug string, delta int) string {
	kind, arg, mode, page := shopSlug(slug)
	page += delta
	if page < 1 {
		page = 1
	}
	if kind == "group" {
		return groupSlug(arg, mode, page)
	}
	if kind == "sellers" {
		if page == 1 {
			return "shop:sellers"
		}
		return fmt.Sprintf("shop:sellers:%d", page)
	}
	if kind == "shop" {
		if page == 1 {
			return "shop:" + arg
		}
		return fmt.Sprintf("shop:%s:%d", arg, page)
	}
	return marketSlug(mode, page)
}

// renderShop draws one of the three shop screens: the whole MARKET (grouped by
// item), the OFFERS of one item, or the viewer's own shelf.
func (m *Module) renderShop(ctx context.Context, req menu.Request) (menu.Fragment, error) {
	items := m.controls(req)
	kind, arg, mode, page := shopSlug(req.Slug)

	switch kind {
	case "market":
		return m.renderMarket(ctx, req, items, mode, page)
	case "group":
		return m.renderGroup(ctx, req, items, arg, mode, page)
	case "sellers":
		return m.renderSellers(ctx, req, items, page)
	}
	return m.renderOwnShelf(ctx, req, items, arg, page)
}

// renderMarket draws every item on sale, one row per ITEM, all sellers folded
// together. This is the screen the whole redesign is about: the player compares
// the market without opening a shop at a time.
func (m *Module) renderMarket(ctx context.Context, req menu.Request, items []ui.Item, mode SortMode, page int) (menu.Fragment, error) {
	items = append(items, sortBar(mode)...)

	groups, err := m.repo.MarketGroups(ctx, mode)
	if err != nil {
		return menu.Fragment{}, err
	}
	if len(groups) == 0 {
		items = append(items, notice(listSlots(req.Screen0), "Nenhum item à venda",
			"&7O mercado está vazio.", "", "&eUse o baú para ser o primeiro!"))
		return menu.Fragment{Items: items}, nil
	}
	start, end, pages, slots := ui.PageBand(req.Screen0.ListSlots, req.Screen0.Size, len(groups), page)
	for i, group := range groups[start:end] {
		items = append(items, groupItem(slots[i], group, mode))
	}
	items = append(items, ui.PagerAt(page, pages, "shop", pagerPrevSlot, pagerNextSlot)...)
	return menu.Fragment{Items: items}, nil
}

// renderGroup draws every offer of ONE item: each seller, each price, each
// quantity — the comparison the old seller-by-seller screen made impossible.
func (m *Module) renderGroup(ctx context.Context, req menu.Request, items []ui.Item, listingID string, mode SortMode, page int) (menu.Fragment, error) {
	offers, err := m.repo.OffersOf(ctx, listingID, mode)
	if err != nil {
		return menu.Fragment{}, err
	}
	if len(offers) == 0 {
		// The item sold out between the market render and this click. Saying so
		// is honest; drawing an empty grid would look like a defect.
		items = append(items, notice(listSlots(req.Screen0), "Esse item acabou",
			"&7Alguém comprou a última unidade.", "", "&eVolte ao mercado."))
		return menu.Fragment{Title: "&6&lLoja", Items: items}, nil
	}
	first := offers[0]
	title := "&6&lLoja &8› &f&l" + ui.StripColors(first.ItemName)
	if first.IsHeart() {
		// The heart's "offers" screen is a single purchase, not a comparison.
		// The info row carries the model so the client draws the sprite.
		items = append(items, ui.Item{
			Slot:     groupInfoSlot,
			Key:      "shop.offer.info",
			Material: first.Material,
			Model:    ui.HeartModel(first.HeartKind),
			Name:     "&d&l" + ui.StripColors(first.ItemName),
			Lore: []string{
				"&7Um coração do servidor.",
				"&7A posse passa para quem",
				"&7comprar. Não é copiado.",
			},
			Amount: 1,
		})
		start, end, pages, slots := ui.PageBand(req.Screen0.ListSlots, req.Screen0.Size, len(offers), page)
		for i, listing := range offers[start:end] {
			items = append(items, listingItem(slots[i], listing, listing.SellerID == req.Player.UUID))
		}
		items = append(items, ui.PagerAt(page, pages, "shop.item."+listingID, pagerPrevSlot, pagerNextSlot)...)
		return menu.Fragment{Title: title, Items: items}, nil
	}
	items = append(items, ui.Item{
		Slot:     groupInfoSlot,
		Key:      "shop.offer.info",
		Material: first.Material,
		ItemData: first.ItemData,
		Name:     "&f&l" + ui.StripColors(first.ItemName),
		Lore: []string{
			fmt.Sprintf("&7Ofertas: &f%d", len(offers)),
			"&7Compare o preço e escolha",
			"&7de quem comprar.",
		},
		Amount: 1,
	})
	items = append(items, sortBar(mode)...)

	start, end, pages, slots := ui.PageBand(req.Screen0.ListSlots, req.Screen0.Size, len(offers), page)
	for i, listing := range offers[start:end] {
		items = append(items, listingItem(slots[i], listing, listing.SellerID == req.Player.UUID))
	}
	items = append(items, ui.PagerAt(page, pages, "shop.item."+listingID, pagerPrevSlot, pagerNextSlot)...)
	return menu.Fragment{Title: title, Items: items}, nil
}

// renderSellers draws the market the OLD way: one row per player, each opening
// that player's shelf. It is the view for whoever thinks in people — "what does
// Bia sell?" — where the grouped market answers "who has the cheapest diamond?".
func (m *Module) renderSellers(ctx context.Context, req menu.Request, items []ui.Item, page int) (menu.Fragment, error) {
	sellers, err := m.repo.Sellers(ctx)
	if err != nil {
		return menu.Fragment{}, err
	}
	if len(sellers) == 0 {
		items = append(items, notice(listSlots(req.Screen0), "Nenhuma loja ainda",
			"&7Ninguém colocou nada à venda.", "", "&eUse o baú para ser o primeiro!"))
		return menu.Fragment{Title: "&6&lLojas dos jogadores", Items: items}, nil
	}
	start, end, pages, slots := ui.PageBand(req.Screen0.ListSlots, req.Screen0.Size, len(sellers), page)
	for i, seller := range sellers[start:end] {
		items = append(items, ui.Item{
			Slot:     slots[i],
			Key:      SellerPrefix + seller.UUID,
			Material: "PLAYER_HEAD",
			Name:     "&f&l" + seller.Name,
			Lore: []string{
				fmt.Sprintf("&7Anúncios: &f%d", seller.Listings),
				fmt.Sprintf("&7Unidades: &f%d", seller.Units),
				"",
				"&eClique para ver a loja.",
			},
			Amount: 1,
			Head:   &ui.Head{Name: seller.Name, UUID: seller.UUID},
		})
	}
	items = append(items, ui.PagerAt(page, pages, "shop:sellers", pagerPrevSlot, pagerNextSlot)...)
	return menu.Fragment{Title: "&6&lLojas dos jogadores", Items: items}, nil
}

// renderOwnShelf draws the viewer's own shop: bench rows first (items waiting
// for a price) then their announced listings.
func (m *Module) renderOwnShelf(ctx context.Context, req menu.Request, items []ui.Item, uuid string, page int) (menu.Fragment, error) {
	listings, err := m.repo.ListingsOf(ctx, uuid)
	if err != nil {
		return menu.Fragment{}, err
	}
	title := "&6&lLoja"
	if len(listings) > 0 {
		title = "&6&lLoja de " + ui.StripColors(listings[0].Seller)
	} else if wallet, err := m.repo.Wallet(ctx, uuid); err == nil && wallet.PlayerName != "" {
		title = "&6&lLoja de " + ui.StripColors(wallet.PlayerName)
	}

	own := uuid == req.Player.UUID

	// The full page content, in order: the viewer's OWN bench rows come first
	// (the items waiting for a price — the entry point of the selling flow now
	// that the bench itself is a native chest), then the announced listings.
	// The slot is assigned AFTER the pagination slice, so a page 2 shows rows
	// 36.. in the same positions page 1 used.
	var rows []ui.Item
	if own {
		bench, err := m.repo.BenchOf(ctx, uuid)
		if err != nil {
			return menu.Fragment{}, err
		}
		for _, row := range bench {
			rows = append(rows, benchItem(0, row))
		}
	}
	if len(rows) == 0 && len(listings) == 0 {
		items = append(items, notice(listSlots(req.Screen0), "Loja vazia",
			"&7Esta loja não tem nada à venda.", "",
			"&eVolte mais tarde."))
		return menu.Fragment{Title: title, Items: items}, nil
	}
	for _, listing := range listings {
		rows = append(rows, listingItem(0, listing, own))
	}

	start, end, pages, slots := ui.PageBand(req.Screen0.ListSlots, req.Screen0.Size, len(rows), page)
	for i, row := range rows[start:end] {
		row.Slot = slots[i]
		items = append(items, row)
	}
	items = append(items, ui.PagerAt(page, pages, "shop", pagerPrevSlot, pagerNextSlot)...)
	return menu.Fragment{Title: title, Items: items}, nil
}

// sortBar is the row of sort buttons. It sits at the END of the same bottom bar
// as the doors (50..52, between Lojas dos jogadores and Fechar): the player
// orders the list from the same row where the other shop buttons live, instead
// of looking up at the header.
//
// The current order glows and its own button is not drawn — a button that
// re-sorts into the order already on screen is a no-op pretending to be a
// choice.
func sortBar(mode SortMode) []ui.Item {
	all := []struct {
		mode  SortMode
		key   string
		slot  int
		mater string
		name  string
		lore  []string
	}{
		{SortNew, "shop.sort.new", sortNewSlot, "CLOCK", "&e&lMais recentes",
			[]string{"&7O que acabou de ser anunciado", "&7aparece primeiro."}},
		{SortCheap, "shop.sort.cheap", sortCheapSlot, "EMERALD", "&a&lMais baratos",
			[]string{"&7O menor preço por unidade", "&7aparece primeiro."}},
		{SortStock, "shop.sort.stock", sortStockSlot, "CHEST", "&b&lMais unidades",
			[]string{"&7Quem tem mais unidades", "&7à venda aparece primeiro."}},
	}
	out := []ui.Item{}
	for _, b := range all {
		if b.mode == mode {
			continue
		}
		out = append(out, ui.Item{
			Slot: b.slot, Key: b.key, Material: b.mater, Name: b.name,
			Lore: append(b.lore, "", "&eClique para ordenar."), Amount: 1,
		})
	}
	// The active order is marked by the glass-less slot the seed fills with its
	// own icon, so the player can see WHICH order is in effect.
	for _, b := range all {
		if b.mode != mode {
			continue
		}
		item := ui.Item{
			Slot: b.slot, Key: b.key + ".active", Material: b.mater, Name: b.name,
			Lore: append(b.lore, "", "&aEsta é a ordem atual."), Amount: 1, Glow: true,
		}
		out = append(out, item)
	}
	return out
}

// groupItem draws one ITEM of the market: the newest offer's icon, with the
// number of offers and the cheapest price in the lore. The click opens every
// offer.
func groupItem(slot int, group Group, mode SortMode) ui.Item {
	// A heart is unique and has one owner: the market takes the buyer straight
	// to the purchase instead of a list of offers with a single row.
	if group.HeartKind != "" {
		return ui.Item{
			Slot:     slot,
			Key:      ListingPrefix + group.ListingID,
			Material: group.Material,
			Model:    ui.HeartModel(group.HeartKind),
			Name:     "&d&l" + ui.StripColors(group.ItemName),
			Lore: []string{
				"&7Um coração do servidor.",
				"&7A posse passa para quem comprar.",
				"",
				fmt.Sprintf("&7Preço: &f%s NDSC", ui.AddThousands(int(group.MinPrice))),
				"",
				"&eClique para comprar.",
			},
			Amount: 1,
		}
	}
	offer := "oferta"
	if group.Offers != 1 {
		offer = "ofertas"
	}
	return ui.Item{
		Slot:     slot,
		Key:      GroupPrefix + group.ListingID,
		Material: group.Material,
		ItemData: group.ItemData,
		Name:     "&f&l" + ui.StripColors(group.ItemName),
		Lore: []string{
			fmt.Sprintf("&7%d %s no mercado", group.Offers, offer),
			fmt.Sprintf("&7Unidades: &f%d", group.Units),
			fmt.Sprintf("&7A partir de: &f%s NDSC", ui.AddThousands(int(group.MinPrice))),
			"",
			"&eClique para ver as ofertas.",
		},
		// The icon never claims more than a stack: 192 units drawn as one item
		// with amount 192 is a client-side impossibility.
		Amount: clampAmount(group.Units),
	}
}

// ShelfItemKeyPrefix is the click key of a bench row drawn by this screen. It
// MUST be the shelf module's `shelf.item.` prefix: the shop only draws the
// item, the shelf module owns what the click does (open the price keypad, or
// announce when it is already priced).
const ShelfItemKeyPrefix = "shelf.item."

// benchItem draws one bench row inside the owner's shop.
func benchItem(slot int, row BenchRow) ui.Item {
	lore := []string{fmt.Sprintf("&7Quantidade: &f%d", row.Qty)}
	if row.UnitPrice == nil {
		lore = append(lore,
			"&cSem preço ainda",
			"",
			"&eClique para definir o preço.")
	} else {
		lore = append(lore, PriceLore(*row.UnitPrice, row.PriceMode, row.Qty)...)
		lore = append(lore,
			"&aClique para anunciar na loja.")
	}
	return ui.Item{
		Slot:     slot,
		Key:      ShelfItemKeyPrefix + row.ID,
		Material: row.Material,
		ItemData: row.ItemData,
		Name:     "&f&l" + ui.StripColors(row.ItemName),
		Lore:     lore,
		Amount:   clampAmount(row.Qty),
		Glow:     row.UnitPrice != nil,
	}
}

// listingItem draws one listing. The lore is the whole decision the player
// needs: what it is, how many, and the price of ONE unit.
func listingItem(slot int, listing Listing, own bool) ui.Item {
	if listing.IsHeart() {
		return heartListingItem(slot, listing, own)
	}
	lore := []string{fmt.Sprintf("&7Quantidade: &f%d unidades", listing.Qty)}
	if !own {
		// In the market everybody's offers sit side by side, so the lore has to
		// say who is selling: a price with no seller is a bid with no address.
		lore = append(lore, "&7Vendedor: &f"+ui.StripColors(listing.Seller))
	}
	lore = append(lore, PriceLore(listing.UnitPrice, listing.PriceMode, listing.Qty)...)
	if own {
		lore = append(lore, "&cClique para remover o anúncio.", "&8O item volta para a sua mão.")
	} else if listing.PriceMode == PriceWholesale {
		// No keypad follows this click: the batch price is the whole decision,
		// and the lore already says it takes everything.
		lore = append(lore, "&eClique para comprar o lote inteiro.")
	} else {
		lore = append(lore, "&eClique para comprar.")
	}
	return ui.Item{
		Slot:     slot,
		Key:      ListingPrefix + listing.ID,
		Material: listing.Material,
		// The bytes the seller deposited: what makes the tooltip show Sharpness
		// V instead of "Enchanted Book".
		ItemData: listing.ItemData,
		Name:     "&f&l" + listing.ItemName,
		Lore:     lore,
		// The icon never claims more than a stack: 192 units drawn as one item
		// with amount 192 is a client-side impossibility.
		Amount: clampAmount(listing.Qty),
		Glow:   own,
	}
}

// heartListingItem draws a heart advert. There is no quantity and no payload:
// what is for sale is the POSSESSION, and the price is the whole decision.
func heartListingItem(slot int, listing Listing, own bool) ui.Item {
	lore := []string{
		"&7Um coração do servidor.",
		"&7Ele não vira item: a posse",
		"&7passa direto para o comprador.",
	}
	if !own {
		lore = append(lore, "&7Dono atual: &f"+ui.StripColors(listing.Seller))
	}
	lore = append(lore, "",
		fmt.Sprintf("&7Preço: &f%s NDSC", ui.AddThousands(int(listing.UnitPrice))))
	if own {
		lore = append(lore, "",
			"&cClique para tirar da loja.",
			"&8O coração continua com você.")
	} else {
		lore = append(lore, "",
			"&eClique para comprar a posse.",
			"&8O coração passa a ser seu.")
	}
	return ui.Item{
		Slot:     slot,
		Key:      ListingPrefix + listing.ID,
		Material: listing.Material,
		Model:    ui.HeartModel(listing.HeartKind),
		Name:     "&d&l" + ui.StripColors(listing.ItemName),
		Lore:     lore,
		Amount:   1,
		Glow:     own,
	}
}

// controls are the fixed buttons of the shop screens that depend on the
// VIEWER: their own shop, the chest (only where they may offer something) and
// the grouping. The wallet/daily lives in the seed at walletSlot, because its
// value is a placeholder the kernel resolves.
func (m *Module) controls(req menu.Request) []ui.Item {
	items := []ui.Item{
		{
			Slot:     mineSlot,
			Key:      MineKey,
			Material: "PLAYER_HEAD",
			Name:     "&6&lMinha loja",
			Lore: []string{
				"&7Os itens que você colocou",
				"&7à venda, com o preço de cada um.",
				"",
				"&eClique para abrir.",
			},
			Amount: 1,
			Head:   &ui.Head{Name: req.Player.Name, UUID: req.Player.UUID},
		},
	}
	// The door to the OLD view, beside the wallet: a way to read the market by
	// PEOPLE instead of by items. It is drawn on the market only — inside a
	// shelf or an item's offers it would be a detour.
	if kind, _, _, _ := shopSlug(req.Slug); kind == "market" {
		items = append(items, ui.Item{
			Slot:     sellersSlot,
			Key:      SellersKey,
			Material: "PLAYER_HEAD",
			Name:     "&f&lLojas dos jogadores",
			Lore: []string{
				"&7A lista de quem está vendendo,",
				"&7uma loja por jogador.",
				"",
				"&8A visão por item é a padrão;",
				"&8esta é por vendedor.",
				"",
				"&eClique para abrir.",
			},
			Amount: 1,
		})
	}
	// The chest only exists where the viewer may actually deposit something:
	// the market and their own shelf. Offering it inside an item's offers would
	// put their item on a shelf that is not the subject of the screen.
	kind, arg, _, _ := shopSlug(req.Slug)
	if kind == "market" || (kind == "shop" && arg == req.Player.UUID) {
		items = append(items, ui.Item{
			Slot:     chestSlot,
			Key:      ChestKey,
			Material: "HOPPER",
			Name:     "&a&lVender item",
			Lore: []string{
				"&7Ponha o item na prateleira,",
				"&7defina o preço no teclado",
				"&7e anuncie.",
				"",
				"&8O item sai da sua mão e fica",
				"&8guardado até alguém comprar.",
				"",
				"&eClique para abrir a prateleira.",
			},
			Amount: 1,
		})
	}
	items = append(items,
		ui.Item{
			Slot:           backSlot,
			Key:            BackKey,
			Material:       ui.ControlBackMaterial,
			BannerPatterns: ui.ControlBannerPatterns("back"),
			Name:           "&cVoltar",
			Lore: []string{
				"&7Volta um nível.",
			},
			Amount: 1,
		},
	)
	return items
}

// renderForbes draws everybody's money, richest first. It paginates like the
// market list: the page is the whole slug (`forbes` or `forbes:<n>`).
func (m *Module) renderForbes(ctx context.Context, req menu.Request) (menu.Fragment, error) {
	wallets, err := m.repo.Fortune(ctx)
	if err != nil {
		return menu.Fragment{}, err
	}
	items := []ui.Item{}

	if len(wallets) == 0 {
		items = append(items, notice(listSlots(req.Screen0), "Ninguém ainda",
			"&7Nenhuma carteira existe ainda.", "",
			"&eAbra o NDSCoin e cumpra uma missão!"))
		return menu.Fragment{Items: items}, nil
	}
	page := ui.PageOf(req.Slug)
	start, end, pages, slots := ui.PageBand(req.Screen0.ListSlots, req.Screen0.Size, len(wallets), page)
	for i, wallet := range wallets[start:end] {
		medal := fmt.Sprintf("&7#%d", start+i+1)
		item := ui.Item{
			Slot:     slots[i],
			Key:      "forbes." + wallet.PlayerUUID,
			Material: "PLAYER_HEAD",
			Name:     "&f&l" + wallet.PlayerName,
			Lore: []string{
				fmt.Sprintf("&7Posição: &f%s", medal[2:]),
				fmt.Sprintf("&7Saldo: &f%s NDSC", ui.AddThousands(int(wallet.Balance))),
			},
			Amount: 1,
			Head:   &ui.Head{Name: wallet.PlayerName, UUID: wallet.PlayerUUID},
		}
		if wallet.PlayerUUID == req.Player.UUID {
			item.Glow = true
			item.Lore = append(item.Lore, "", "&eEste é você.")
		}
		items = append(items, item)
	}
	items = append(items, ui.Pager(page, pages, "forbes")...)
	return menu.Fragment{Items: items}, nil
}

// renderQuantityPad draws the purchase keypad for one listing.
//
// The digits typed so far come from the screen id (`shop_buy:<id>:12`), not from
// any stored state, so closing the menu mid-typing loses nothing and two players
// buying at once cannot see each other's numbers.
func (m *Module) renderQuantityPad(ctx context.Context, req menu.Request) (menu.Fragment, error) {
	id, digits, ok := splitQuantitySlug(req.Slug)
	if !ok {
		return menu.Fragment{}, errs.ErrNotFound
	}
	listing, err := m.repo.Listing(ctx, id)
	if err != nil {
		return menu.Fragment{}, err
	}
	// This screen is only reachable for a per-unit item, but a menu opened
	// before the seller switched the mode can still be on screen. Drawing "cada"
	// for a batch price would misquote the sale, so the whole screen is replaced
	// by the honest sentence instead. A heart is the same case: it is one
	// possession and never has a quantity to type.
	if listing.PriceMode == PriceWholesale || listing.IsHeart() {
		title := "&e&lO lote é vendido inteiro"
		priceLine := fmt.Sprintf("&7Preço: &f%s NDSC", ui.AddThousands(int(listing.UnitPrice)))
		lore := []string{
			"&7Item: &f" + ui.StripColors(listing.ItemName),
			fmt.Sprintf("&7Leva as &f%d&7 unidades.", listing.Qty),
			priceLine,
			"",
			"&eFeche e clique no anúncio de novo.",
		}
		if listing.IsHeart() {
			title = "&d&lA posse é única"
			lore = []string{
				"&7Coração: &f" + ui.StripColors(listing.ItemName),
				"&7A posse é única e passa inteira:",
				"&7não existe quantidade a escolher.",
				fmt.Sprintf("&7Preço: &f%s NDSC pela posse",
					ui.AddThousands(int(listing.UnitPrice))),
				"",
				"&eFeche e clique no anúncio de novo.",
			}
		}
		return menu.Fragment{Items: []ui.Item{
			{
				Slot:     walletSlot,
				Key:      "shop_buy.info",
				Material: listing.Material,
				Model:    ui.HeartModel(listing.HeartKind),
				Name:     title,
				Lore:     lore,
				Amount:   clampAmount(listing.Qty),
			},
			{
				Slot:           backSlot,
				Key:            BackKey + ":" + listing.SellerID,
				Icon:           "back",
				Material:       ui.ControlBackMaterial,
				BannerPatterns: ui.ControlBannerPatterns("back"),
				Name:           "&cVoltar",
				Lore:           []string{"&7Volta para a loja."},
			},
		}}, nil
	}

	shown := digits
	if shown == "" {
		shown = "_"
	}
	items := []ui.Item{
		{
			Slot:     walletSlot,
			Key:      "shop_buy.info",
			Material: listing.Material,
			Name:     "&e&lQuantas unidades?",
			Lore: []string{
				"&7Item: &f" + ui.StripColors(listing.ItemName),
				fmt.Sprintf("&7Disponível: &f%d unidades", listing.Qty),
				fmt.Sprintf("&7Preço: &f%s NDSC&7 cada", ui.AddThousands(int(listing.UnitPrice))),
				"",
				"&7Quantidade:",
				"&f&l" + shown + "&f unidades",
				"",
				"&8Use o teclado abaixo.",
			},
			Amount: clampAmount(listing.Qty),
		},
		{
			Slot: backSlot,
			// The back key carries the SELLER's UUID: "back" from a keypad means
			// "the shop I was looking at", not the market list. The seller is
			// known here, and the keypad screen id does not carry it.
			Key:            BackKey + ":" + listing.SellerID,
			Icon:           "back",
			Material:       ui.ControlBackMaterial,
			BannerPatterns: ui.ControlBannerPatterns("back"),
			Name:           "&cVoltar",
			Lore:           []string{"&7Volta para a loja."},
		},
		{
			Slot:           closeSlot,
			Key:            "close",
			Material:       ui.ControlCloseMaterial,
			BannerPatterns: ui.ControlBannerPatterns("close"),
			Name:           "&cFechar",
			Lore:           []string{"&7Fecha o menu."},
		},
	}

	// Keypad: 1..9 in a 3x3 block, 0 and the actions on the row below, so it
	// reads like a phone — the same layout as the seller's price keypad.
	digitsPad := []struct {
		slot  int
		label string
		press string
	}{
		{padAt, "&f&l1", "1"}, {padAt + 1, "&f&l2", "2"}, {padAt + 2, "&f&l3", "3"},
		{padAt + 9, "&f&l4", "4"}, {padAt + 10, "&f&l5", "5"}, {padAt + 11, "&f&l6", "6"},
		{padAt + 18, "&f&l7", "7"}, {padAt + 19, "&f&l8", "8"}, {padAt + 20, "&f&l9", "9"},
		{padAt + 27, "&f&l0", "0"},
	}
	for _, key := range digitsPad {
		items = append(items, ui.Item{
			Slot: key.slot,
			Key:  BuyKeyPrefix + id + ":" + digits + ":" + key.press,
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
			Slot:           padAt + 28,
			Key:            BuyKeyPrefix + id + ":" + digits + ":del",
			Icon:           "delete",
			Material:       ui.ControlDeleteMaterial,
			BannerPatterns: ui.ControlBannerPatterns("delete"),
			Name:           "&c&lApagar",
			Lore:           []string{"&7Apaga o último dígito."},
		},
		ui.Item{
			Slot:           padAt + 29,
			Key:            BuyKeyPrefix + id + ":" + digits + ":ok",
			Icon:           "confirm",
			Material:       ui.ControlConfirmMaterial,
			BannerPatterns: ui.ControlBannerPatterns("confirm"),
			Name:           "&a&lConfirmar compra",
			Lore:           []string{"&7Compra a quantidade digitada."},
		},
	)
	return menu.Fragment{Items: items}, nil
}

// quantityPad re-renders the keypad with the digits typed so far.
func (m *Module) quantityPad(ctx context.Context, req menu.Request, listing Listing, digits string) (ui.Result, []cqrs.Event, error) {
	rendered, err := req.Render(ctx, BuyScreen+":"+listing.ID+":"+digits)
	if err != nil {
		return ui.Result{}, nil, err
	}
	return ui.Result{OK: true, Open: &rendered}, nil, nil
}

/* ----------------------------------------------------------------- actions */

func (m *Module) Actions() map[string]menu.ActionHandler {
	actions := map[string]menu.ActionHandler{
		ActionItem:  m.openItem,
		ActionChest: m.openBench,
		ActionBuy:   m.buy,
		// The heart price keypad: a digit, backspace or confirm.
		ActionHeartPrice: m.heartPrice,
		// The ndsa row: asks in chat for the new tax rate.
		ActionTax: m.askTax,
	}
	for name, fn := range m.orderActions() {
		actions[name] = fn
	}
	return actions
}

// ResolveKey recognizes every key this module derives. The row keys carry their
// id, so nothing here needs the database.
func (m *Module) ResolveKey(ctx context.Context, key string, req menu.Request) (ui.Action, bool) {
	if action, ok := m.resolveOrderKey(key, req); ok {
		return action, true
	}
	// The admin central's tax row is DERIVED: the seed owns no line for it, and
	// the value is read from `server_settings` at render time.
	if key == AdminTaxKey {
		return ui.Action{Type: ActionTax}, true
	}
	if uuid, ok := strings.CutPrefix(key, SellerPrefix); ok {
		return ui.Action{Type: "open", Screen: "shop:" + uuid}, true
	}
	// `shop.back:<seller uuid>`: the keypad's own back button. It is checked
	// before BackKey because the bare key would send the player to the market
	// list instead of the shop they were looking at.
	if rest, ok := strings.CutPrefix(key, BackKey+":"); ok {
		return ui.Action{Type: "open", Screen: "shop:" + rest}, true
	}
	if rest, ok := strings.CutPrefix(key, BuyKeyPrefix); ok {
		return ui.Action{Type: ActionBuy, Ref: rest}, true
	}
	if rest, ok := strings.CutPrefix(key, HeartPriceKeyPrefix); ok {
		return ui.Action{Type: ActionHeartPrice, Ref: rest}, true
	}
	if id, ok := strings.CutPrefix(key, GroupPrefix); ok {
		// The market's item row: open every offer of that item. The sort in
		// effect travels along, so the drill-down keeps the order the player
		// chose instead of silently resetting to newest-first.
		_, _, mode, _ := shopSlug(req.Slug)
		return ui.Action{Type: "open", Screen: groupSlug(id, mode, 1)}, true
	}
	// The sort buttons. `shop.sort.new` and its ".active" twin both open the
	// market in that order: the active one is a mark, not a dead click. On an
	// item's offers the same buttons re-sort THOSE offers, so the comparison the
	// player is in the middle of does not throw them back to the market.
	if sort, ok := strings.CutPrefix(key, "shop.sort."); ok {
		sort = strings.TrimSuffix(sort, ".active")
		kind, arg, _, _ := shopSlug(req.Slug)
		if kind == "group" {
			return ui.Action{Type: "open", Screen: groupSlug(arg, sortOf(sort), 1)}, true
		}
		return ui.Action{Type: "open", Screen: marketSlug(sortOf(sort), 1)}, true
	}
	switch key {
	case "forbes.page.prev", "forbes.page.next":
		page := ui.PageOf(req.Slug)
		if strings.HasSuffix(key, ".prev") {
			page--
		} else {
			page++
		}
		if page < 1 {
			page = 1
		}
		return ui.Action{Type: "open", Screen: fmt.Sprintf("forbes:%d", page)}, true
	case SellersKey:
		return ui.Action{Type: "open", Screen: "shop:sellers"}, true
	case MineKey:
		return ui.Action{Type: "open", Screen: "shop:" + req.Player.UUID}, true
	case ChestKey:
		return ui.Action{Type: ActionChest}, true
	case BackKey:
		// One item's offers and the by-player view go back to the market
		// (keeping the order); the viewer's own shelf goes to the market; the
		// market goes to the home.
		kind, _, mode, _ := shopSlug(req.Slug)
		if kind != "market" {
			return ui.Action{Type: "open", Screen: marketSlug(mode, 1)}, true
		}
		return ui.Action{Type: "open", Screen: "nds"}, true
	}
	// The pager arrows of every shop list. The key carries the screen's own
	// base (`shop`, `shop.cheap`, `shop.item.<id>`) and the direction; the
	// target id comes from the slug, so the sort and the page survive the click.
	if req.Base == "shop" {
		switch {
		case strings.HasSuffix(key, ".page.prev"):
			return ui.Action{Type: "open", Screen: bumpShopSlug(req.Slug, -1)}, true
		case strings.HasSuffix(key, ".page.next"):
			return ui.Action{Type: "open", Screen: bumpShopSlug(req.Slug, +1)}, true
		}
	}
	if id, ok := strings.CutPrefix(key, ListingPrefix); ok {
		// One key, two meanings (remove or buy): only the database knows
		// whether the viewer is the seller, so the decision happens in the
		// handler, not here.
		return ui.Action{Type: ActionItem, Ref: id}, true
	}
	return ui.Action{}, false
}

// Prompts is empty: the shop asks for nothing in chat.
//
// The price and the quantity are typed on in-menu keypads, because a chest has
// no text field — the plugin would have to close the menu and hijack the next
// chat line, and a player who is buying does not expect their next sentence to
// become a number. The keypad also works on Bedrock, where a chat prompt is a
// different UI entirely.
func (m *Module) Prompts() map[string]menu.ActionHandler {
	return map[string]menu.ActionHandler{
		PromptTax:         m.answerTax,
		PromptOrderSearch: m.answerOrderSearch,
	}
}

// openBench opens the selling bench: the screen where the item waits for a
// price. The item does NOT leave the hand here — the bench deposit is its own
// click, with its own confirmation, because taking a stack out of the inventory
// on a navigation click would be an item moved by a misclick.
func (m *Module) openBench(ctx context.Context, req menu.Request, _ ui.Action) (ui.Result, []cqrs.Event, error) {
	// The bench screen belongs to the `shelf` module, but the kernel resolves it
	// by id: the shop only says WHERE to go, which is why a screen from another
	// module is a normal navigation and not a special case.
	rendered, err := req.Render(ctx, "shop_shelf")
	if err != nil {
		return ui.Result{}, nil, err
	}
	return ui.Result{OK: true, Open: &rendered}, nil, nil
}

/* ----------------------------------------------------------- placeholders */

// Placeholders resolves the wallet value the shop screens print.
func (m *Module) Placeholders(ctx context.Context, req menu.Request) (map[string]string, error) {
	wallet, err := m.repo.Wallet(ctx, req.Player.UUID)
	if err != nil {
		return nil, err
	}
	return map[string]string{
		"{balance}":   ui.AddThousands(int(wallet.Balance)) + " NDSC",
		"{coins_int}": strconv.FormatInt(wallet.Balance, 10),
	}, nil
}

/* ---------------------------------------------------------------- handlers */

// openItem is the click on one listing. The seller takes it back; anybody else
// is asked how many units they want.
func (m *Module) openItem(ctx context.Context, req menu.Request, action ui.Action) (ui.Result, []cqrs.Event, error) {
	listing, err := m.repo.Listing(ctx, action.Ref)
	if errors.Is(err, errs.ErrNotFound) {
		return refused("&cEsse anúncio não existe mais."), nil, nil
	}
	if err != nil {
		return ui.Result{}, nil, err
	}
	if listing.SellerID == req.Player.UUID {
		return m.remove(ctx, req, listing)
	}
	// A heart has no quantity to choose and no item to deliver: the click IS the
	// purchase, and the lore's price is the confirmation. Opening a keypad would
	// ask how many possessions there are — the answer is always one.
	if listing.IsHeart() {
		return m.purchase(ctx, req, listing, 1)
	}
	// A wholesale listing has no quantity to choose: the click IS the purchase,
	// and the price in the lore is the confirmation. Opening a keypad here would
	// ask "how many of the whole batch?" — a question with one answer.
	if listing.PriceMode == PriceWholesale {
		return m.purchase(ctx, req, listing, listing.Qty)
	}
	return m.quantityPad(ctx, req, listing, "")
}

// remove takes a listing out of custody and hands the payload back to its owner.
//
// There is no money here and no confirmation: the item never left the database,
// so returning it cannot lose anything. `RemoveListing` locks the row, which is
// what keeps a removal from racing a purchase.
func (m *Module) remove(ctx context.Context, req menu.Request, listing Listing) (ui.Result, []cqrs.Event, error) {
	removed, err := m.repo.RemoveListing(ctx, listing.ID, req.Player.UUID)
	switch {
	case errors.Is(err, errs.ErrNotFound):
		return refused("&cEsse anúncio não existe mais."), nil, nil
	case errors.Is(err, ErrNotOwner):
		return refused("&cEsse anúncio não é seu."), nil, nil
	case err != nil:
		return ui.Result{}, nil, err
	}

	rendered, err := req.Render(ctx, "shop:"+req.Player.UUID)
	if err != nil {
		return ui.Result{}, nil, err
	}
	events := []cqrs.Event{ListingRemoved{
		ListingID: removed.ID,
		SellerID:  removed.SellerID,
		Seller:    removed.Seller,
		ItemName:  removed.ItemName,
		Qty:       removed.Qty,
		At:        m.now(),
	}}
	if removed.IsHeart() {
		// The possession never left the seller, so there is no item to hand back
		// and no id to compensate: taking the advert down is the whole operation.
		return ui.Result{
			OK: true,
			Message: fmt.Sprintf("&aAnúncio removido: &f%s&a continua com você.",
				ui.StripColors(removed.ItemName)),
			Sound: ui.SoundTake,
			Open:  &rendered,
		}, events, nil
	}
	return ui.Result{
		OK: true,
		Message: fmt.Sprintf("&aAnúncio removido: &f%dx %s&a voltaram para a sua mão.",
			removed.Qty, ui.StripColors(removed.ItemName)),
		Sound: ui.SoundTake,
		Open:  &rendered,
		Item: &ui.DeliveredItem{
			Material: removed.Material,
			Name:     removed.ItemName,
			Data:     removed.ItemData,
			Amount:   removed.Qty,
		},
		// The key the plugin sends back to `POST /v1/listings/{id}/restore` if the
		// inventory has no room: the listing is out of custody but the item is
		// not in the player's hands yet.
		ListingID: removed.ID,
	}, events, nil
}

// buy handles one keypad key of a purchase: a digit, backspace or confirm.
//
// The listing id, the digits typed so far and the key pressed all arrive in the
// action ref (`<listing id>:<digits>:<digit|del|ok>`), so the API keeps no
// half-typed quantity between clicks. Confirming with no digits is refused
// before touching the database.
func (m *Module) buy(ctx context.Context, req menu.Request, action ui.Action) (ui.Result, []cqrs.Event, error) {
	id, digits, pressed, ok := splitKeypadRef(action.Ref)
	if !ok {
		return refused("&cEsse botão do teclado não existe."), nil, nil
	}

	listing, err := m.repo.Listing(ctx, id)
	if errors.Is(err, errs.ErrNotFound) {
		return refused("&cEsse anúncio não existe mais."), nil, nil
	}
	if err != nil {
		return ui.Result{}, nil, err
	}
	if listing.SellerID == req.Player.UUID {
		return refused("&cVocê não pode comprar o seu próprio anúncio."), nil, nil
	}
	// A wholesale listing is sold whole, so a keypad still open from before the
	// mode changed cannot buy part of the batch at the batch price. The digits
	// are ignored on purpose: the mode the seller confirmed is the authority.
	if listing.PriceMode == PriceWholesale {
		return m.purchase(ctx, req, listing, listing.Qty)
	}

	switch pressed {
	case "del":
		if digits != "" {
			digits = digits[:len(digits)-1]
		}
		return m.quantityPad(ctx, req, listing, digits)
	case "ok":
		// handled below
	default:
		if len(digits) >= 10 {
			return refused("&cQuantidade longa demais."), nil, nil
		}
		if digits == "" && pressed == "0" {
			return m.quantityPad(ctx, req, listing, digits)
		}
		return m.quantityPad(ctx, req, listing, digits+pressed)
	}

	qty, ok := parseQuantity(digits)
	if !ok {
		return refused("&cDigite a quantidade no teclado antes de confirmar."), nil, nil
	}
	if qty > listing.Qty {
		return refused(fmt.Sprintf("&cEsse anúncio só tem &f%d&c unidades.", listing.Qty)), nil, nil
	}
	return m.purchase(ctx, req, listing, qty)
}

// purchase charges and delivers `qty` units of a listing. It is the one path
// that spends money, shared by the quantity keypad and by the direct click on a
// wholesale listing.
func (m *Module) purchase(ctx context.Context, req menu.Request, listing Listing, qty int) (ui.Result, []cqrs.Event, error) {
	// The price is the whole story now: the buyer pays the listing and the
	// seller receives it, with no subsidy line in between.
	buyer := Wallet{
		PlayerUUID: req.Player.UUID,
		PlayerName: req.Player.Name,
	}
	// The base is `PriceFor`, not `qty * unit_price`: on a wholesale listing the
	// lot price IS the price of the sale.
	total := listing.PriceFor(qty)

	sale, updated, err := m.repo.Purchase(ctx, listing.ID, buyer, qty)
	switch {
	case errors.Is(err, errs.ErrNotFound):
		return refused("&cEsse anúncio não existe mais."), nil, nil
	case errors.Is(err, ErrNotEnoughUnits):
		return refused(fmt.Sprintf("&cEsse anúncio só tem &f%d&c unidades.", listing.Qty)), nil, nil
	case errors.Is(err, ErrTotalTooLarge):
		// The multiplication would not fit in an int64 and would wrap to a
		// negative total, which every wallet can "afford". Nothing was charged.
		return refused("&cEssa compra é grande demais para ser cobrada. " +
			"Compre menos unidades."), nil, nil
	case errors.Is(err, ErrHeartUnavailable):
		// A heart can be donated or released while its advert is still up. The
		// sale never happened and the advert is DEAD: taking it down here is what
		// keeps the market from offering, forever, something nobody can sell.
		// Best effort — the refusal below is the answer even if the cleanup fails.
		_, _ = m.repo.RemoveListing(ctx, listing.ID, listing.SellerID)
		return refused("&cEsse coração não está mais com o vendedor. O anúncio saiu da loja."), nil, nil
	case errors.Is(err, ErrHeartRetired):
		// Same dead advert, other cause: the heart spent its trades. From now on
		// the only exit is releasing it, so the market line cannot stay.
		_, _ = m.repo.RemoveListing(ctx, listing.ID, listing.SellerID)
		return refused(fmt.Sprintf("&cEsse coração já trocou de dono &f%d&c vezes "+
			"e não pode mais ser vendido. O anúncio saiu da loja: o dono só pode abrir mão dele. "+
			"&7O limite não zera.", heartstore.MaxTransfers)), nil, nil
	case errors.Is(err, ErrInsufficientFunds):
		// The total is computed BEFORE the transaction: the failed purchase
		// returns an empty Sale, and reading its Total would tell the player
		// they need 0 NDSC.
		return refused(fmt.Sprintf(
			"&cSaldo insuficiente: você precisa de &f%s NDSC&c e tem &f%s NDSC&c.",
			ui.AddThousands(int(total)),
			ui.AddThousands(int(m.mustBalance(ctx, req.Player.UUID))))), nil, nil
	case err != nil:
		return ui.Result{}, nil, err
	}

	events := []cqrs.Event{SaleCompleted{
		SaleID:    sale.ID,
		ListingID: sale.ListingID,
		SellerID:  sale.SellerID,
		Seller:    sale.Seller,
		BuyerID:   sale.BuyerID,
		Buyer:     sale.Buyer,
		ItemName:  sale.ItemName,
		Qty:       sale.Qty,
		UnitPrice: sale.UnitPrice,
		Total:     sale.Total,
		Tax:       sale.Tax,
		At:        m.now(),
	}}

	remaining := ""
	if updated.Qty > 0 {
		remaining = fmt.Sprintf(" Restam &f%d&a no anúncio.", updated.Qty)
	}
	if sale.IsHeart() {
		// The heart is a POSSESSION: nothing travels in the inventory. The
		// plugin applies the transfer (`hearts vender`) and, if it cannot, the
		// `sale_id` is what makes it refund.
		return ui.Result{
			OK: true,
			Message: fmt.Sprintf("&aA posse de &f%s&a é sua, comprada de &f%s&a por &f%s NDSC&a.",
				ui.StripColors(sale.ItemName), ui.StripColors(sale.Seller),
				ui.AddThousands(int(sale.Total))),
			Sound: ui.SoundBuy,
			Announce: fmt.Sprintf(
				"&e&l%s&r&e comprou o coração %s&r&e de &f%s&r&e por &f%s NDSC&r&e.",
				sale.Buyer, ui.StripColors(sale.ItemName), ui.StripColors(sale.Seller),
				ui.AddThousands(int(sale.Total))),
			Command: fmt.Sprintf("hearts vender %s %s", sale.HeartKind, sale.SellerID),
			SaleID:  sale.ID,
		}, events, nil
	}
	return ui.Result{
		OK: true,
		Message: fmt.Sprintf("&aCompra concluída: &f%dx %s&a de &f%s&a por &f%s NDSC&a.%s",
			sale.Qty, ui.StripColors(sale.ItemName), ui.StripColors(sale.Seller),
			ui.AddThousands(int(sale.Total)), remaining),
		Sound: ui.SoundBuy,
		// Public: a sale is news for the whole server.
		Announce: fmt.Sprintf(
			"&e&l%s&r&e comprou &f%dx %s&r&e de &f%s&r&e por &f%s NDSC&r&e.",
			sale.Buyer, sale.Qty, ui.StripColors(sale.ItemName), ui.StripColors(sale.Seller),
			ui.AddThousands(int(sale.Total))),
		// The payload left custody in the same transaction that wrote the
		// sale. The plugin delivers it; if delivery fails, the `sales` row is
		// what a reversal is computed against.
		Item: &ui.DeliveredItem{
			Material: sale.Material,
			Name:     sale.ItemName,
			Data:     sale.ItemData,
			Amount:   sale.Qty,
		},
		// The id travels with the item: the plugin reports a failed delivery to
		// `POST /v1/sales/{id}/refund`, and it must not guess which sale it was.
		SaleID: sale.ID,
	}, events, nil
}

/* ---------------------------------------------------------------- support */

// mustBalance is the "and you have X" half of the insufficient-funds message.
// A read failure degrades to 0 instead of hiding the refusal: the purchase is
// already refused, and the balance is decoration.
func (m *Module) mustBalance(ctx context.Context, playerUUID string) int64 {
	wallet, err := m.repo.Wallet(ctx, playerUUID)
	if err != nil {
		return 0
	}
	return wallet.Balance
}

// parseQuantity reads how many units to buy.
func parseQuantity(text string) (int, bool) {
	clean := cleanNumber(text)
	if clean == "" {
		return 0, false
	}
	qty, err := strconv.Atoi(clean)
	if err != nil || qty <= 0 {
		return 0, false
	}
	return qty, true
}

// splitQuantitySlug reads "<listing id>:<digits>" from a keypad screen slug.
func splitQuantitySlug(slug string) (id, digits string, ok bool) {
	id, digits, found := strings.Cut(slug, ":")
	if !found || id == "" {
		return "", "", false
	}
	return id, digits, true
}

// splitKeypadRef reads "<listing id>:<digits>:<pressed>" from a keypad key.
func splitKeypadRef(ref string) (id, digits, pressed string, ok bool) {
	last := strings.LastIndex(ref, ":")
	if last < 0 {
		return "", "", "", false
	}
	head, pressed := ref[:last], ref[last+1:]
	id, digits, found := strings.Cut(head, ":")
	if !found || id == "" || pressed == "" {
		return "", "", "", false
	}
	return id, digits, pressed, true
}

// cleanNumber trims spaces and a trailing ",00" a player may type out of habit.
func cleanNumber(text string) string {
	clean := strings.TrimSpace(text)
	clean = strings.TrimSuffix(clean, ",00")
	clean = strings.TrimSuffix(clean, ".00")
	return clean
}

func materialOr(material string) string {
	if strings.TrimSpace(material) == "" {
		return "STONE"
	}
	return material
}

func itemNameOr(name, material string) string {
	if strings.TrimSpace(name) != "" {
		return truncate(name, maxNameSize)
	}
	if strings.TrimSpace(material) != "" {
		return material
	}
	return "Item"
}

func truncate(s string, max int) string {
	runes := []rune(s)
	if len(runes) <= max {
		return s
	}
	return string(runes[:max])
}

// clampAmount keeps the icon drawable: the client cannot show more than a
// stack in one slot, and the real quantity is in the lore.
func clampAmount(qty int) int {
	if qty <= 0 {
		return 1
	}
	if qty > 64 {
		return 64
	}
	return qty
}

// listSlots honours the screen config, falling back to the middle rows.
func listSlots(screen ui.Screen) []int {
	if len(screen.ListSlots) > 0 {
		return screen.ListSlots
	}
	if screen.Size >= listEnd {
		out := make([]int, 0, listEnd-listStart)
		for slot := listStart; slot < listEnd; slot++ {
			out = append(out, slot)
		}
		return out
	}
	return ui.DefaultListSlots(screen.Size)
}

// notice is the "nothing here yet" row. It goes in the FIRST list slot so the
// player reads a sentence instead of an empty chest.
func notice(slots []int, name, first, second, hint string) ui.Item {
	slot := listStart
	if len(slots) > 0 {
		slot = slots[0]
	}
	return ui.Item{
		Slot:     slot,
		Key:      "shop.notice",
		Material: "PAPER",
		Name:     "&7&l" + name,
		Lore:     []string{first, second, hint},
		Amount:   1,
	}
}

// refused is a business refusal: the plugin shows the sentence and keeps the
// menu open.
func refused(message string) ui.Result {
	return ui.Result{OK: false, Message: message}
}
