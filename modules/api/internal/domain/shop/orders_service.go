package shop

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/url"
	"sort"
	"strconv"
	"strings"

	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/domain/menu"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/shared/cqrs"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/shared/errs"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/shared/ui"
)

const (
	OrdersScreen     = "shop_orders"
	OrderPickScreen  = "shop_order_pick"
	OrderPriceScreen = "shop_order_price"
	OrderChestScreen = "shop_order_chest"

	ActionOrderNew          = "shop_order_new"
	ActionOrderSearch       = "shop_order_search"
	ActionOrderPick         = "shop_order_pick"
	ActionOrderMode         = "shop_order_mode"
	ActionOrderFulfill      = "shop_order_fulfill"
	ActionOrderCancel       = "shop_order_cancel"
	ActionOrderClaim        = "shop_order_claim"
	ActionOrderChestConfirm = "shop_order_chest_confirm"
	ActionOrderChestCancel  = "shop_order_chest_cancel"

	PromptOrderSearch = "shop_order_search"
	PromptOrderQty    = "shop_order_qty"
	PromptOrderPrice  = "shop_order_price"

	OrderItemPrefix      = "orders.pick."
	OrderModePrefix      = "orders.mode."
	OrderClaimKeyPrefix  = "orders.claim."
	OrderChestConfirmKey = "orders.chest.confirm"
	OrderChestCancelKey  = "orders.chest.cancel"

	// Slots of the mode-choice screen. The controls stay in the bottom row
	// (45/53) like every menu; the content lives inside 9..44.
	orderInfoSlot      = 13
	orderUnitSlot      = 20
	orderWholesaleSlot = 24
)

func normalizeMaterial(s string) string {
	m := strings.ToUpper(strings.TrimSpace(s))
	m = strings.TrimPrefix(m, "MINECRAFT:")
	return m
}

func materialDisplayName(catalog []ui.Material, id string) string {
	for _, m := range catalog {
		if normalizeMaterial(m.ID) == id && strings.TrimSpace(m.Name) != "" {
			return m.Name
		}
	}
	pretty := strings.ToLower(strings.ReplaceAll(id, "_", " "))
	if pretty == "" {
		return id
	}
	parts := strings.Fields(pretty)
	for i, p := range parts {
		parts[i] = strings.ToUpper(p[:1]) + p[1:]
	}
	return strings.Join(parts, " ")
}

func orderBackItem(slot int, screen string) ui.Item {
	return ui.Item{
		Slot:           slot,
		Key:            "orders.back",
		Icon:           "back",
		Material:       ui.ControlBackMaterial,
		BannerPatterns: ui.ControlBannerPatterns("back"),
		Name:           "&cVoltar",
		Lore:           []string{"&7Volta para " + screen + "."},
	}
}

func orderCloseItem() ui.Item {
	return ui.Item{
		Slot:           closeSlot,
		Key:            "close",
		Material:       ui.ControlCloseMaterial,
		BannerPatterns: ui.ControlBannerPatterns("close"),
		Name:           "&cFechar",
		Lore:           []string{"&7Fecha o menu."},
	}
}

func orderNewItem() ui.Item {
	return ui.Item{
		Slot:     sellersSlot,
		Key:      "orders.new",
		Material: "WRITABLE_BOOK",
		Name:     "&a&lNovo pedido",
		Lore: []string{
			"&7Peça um item e ofereça NDSC.",
			"&7O valor fica guardado até a entrega.",
			"",
			"&eClique para começar.",
		},
		Amount: 1,
	}
}

/* --------------------------------------------------------------- renderers */

func orderPriceLore(o Order) []string {
	if o.PriceMode == PriceWholesale {
		return []string{
			fmt.Sprintf("&7Preço: &f%s NDSC&7 pelo lote inteiro", ui.AddThousands(int(o.UnitPrice))),
			fmt.Sprintf("&7Restante: &f%d&7 de &f%d unidades", o.Remaining, o.Qty),
		}
	}
	return []string{
		fmt.Sprintf("&7Preço: &f%s NDSC&7 cada", ui.AddThousands(int(o.UnitPrice))),
		fmt.Sprintf("&7Restante: &f%d&7 de &f%d unidades", o.Remaining, o.Qty),
		fmt.Sprintf("&7Total restante: &f%s NDSC", ui.AddThousands(int(o.PriceFor(o.Remaining)))),
	}
}

func (m *Module) renderOrders(ctx context.Context, req menu.Request) (menu.Fragment, error) {
	claims, err := m.repo.ListOrderClaims(ctx, req.Player.UUID)
	if err != nil {
		return menu.Fragment{}, err
	}
	orders, err := m.repo.ListOrders(ctx)
	if err != nil {
		return menu.Fragment{}, err
	}
	items := []ui.Item{}
	total := len(claims) + len(orders)
	if total == 0 {
		items = append(items, notice(listSlots(req.Screen0), "Nenhum pedido aberto",
			"&7Ninguém publicou um pedido ainda.",
			"&7Crie o primeiro pelo botão abaixo.",
			"&eClique em &fNovo pedido&e para começar."))
	} else {
		page := 1
		if req.Slug != "" {
			page = ui.PageOf(req.Slug)
		}
		start, end, pages, slots := ui.PageBand(listSlots(req.Screen0), req.Screen0.Size, total, page)
		for i := start; i < end; i++ {
			slot := slots[i-start]
			if i < len(claims) {
				c := claims[i]
				items = append(items, ui.Item{
					Slot:     slot,
					Key:      OrderClaimKeyPrefix + c.ID,
					Material: c.Material,
					Name:     "&a&lResgatar " + ui.StripColors(c.ItemName),
					Lore: []string{
						fmt.Sprintf("&7Pedido atendido por &f%s", ui.StripColors(c.ProviderName)),
						fmt.Sprintf("&7Quantidade: &f%d", c.Qty),
						"&7Entrega direto na sua mochila.",
						"",
						"&eClique para resgatar.",
					},
					Amount: 1,
					Glow:   true,
				})
				continue
			}
			o := orders[i-len(claims)]
			own := o.RequesterID == req.Player.UUID
			key := "orders.fulfill." + o.ID
			hint := "&eClique para entregar pelo baú."
			if own {
				key = "orders.cancel." + o.ID
				hint = "&eClique para cancelar e recuperar o valor."
			}
			lore := []string{
				fmt.Sprintf("&7Pedido de &f%s", ui.StripColors(o.RequesterName)),
			}
			lore = append(lore, orderPriceLore(o)...)
			if o.PriceMode == PriceWholesale && !own {
				lore = append(lore, "&7Entrega o lote inteiro de uma vez.")
			}
			lore = append(lore, "", hint)
			item := ui.Item{
				Slot:     slot,
				Key:      key,
				Material: o.Material,
				Name:     "&f&l" + ui.StripColors(o.ItemName),
				Lore:     lore,
				Amount:   1,
			}
			if own {
				item.Glow = true
			}
			items = append(items, item)
		}
		items = append(items, ui.PagerAt(page, pages, OrdersScreen, pagerPrevSlot, pagerNextSlot)...)
	}
	items = append(items,
		orderNewItem(),
		orderBackItem(backSlot, "a Loja"),
		orderCloseItem(),
	)
	return menu.Fragment{Items: items}, nil
}

func splitPickSlug(slug string) (query string, page int) {
	last := strings.LastIndex(slug, ":")
	if last < 0 {
		q, _ := url.QueryUnescape(slug)
		return q, 1
	}
	q, _ := url.QueryUnescape(slug[:last])
	return q, ui.PageOf(slug[last+1:])
}

func matchMaterials(catalog []ui.Material, query string) []ui.Material {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return nil
	}
	out := []ui.Material{}
	for _, mat := range catalog {
		id := normalizeMaterial(mat.ID)
		hay := strings.ToLower(id + " " + strings.ReplaceAll(id, "_", " ") + " " + mat.Name)
		ok := true
		for _, word := range strings.Fields(q) {
			if !strings.Contains(hay, word) {
				ok = false
				break
			}
		}
		if ok {
			out = append(out, ui.Material{ID: id, Name: materialDisplayName([]ui.Material{mat}, id)})
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	return out
}

func (m *Module) renderOrderPick(ctx context.Context, req menu.Request) (menu.Fragment, error) {
	query, page := splitPickSlug(req.Slug)
	items := []ui.Item{}
	if len(req.Materials) == 0 {
		items = append(items, notice(listSlots(req.Screen0), "Catálogo indisponível",
			"&7O plugin não enviou a lista de itens.",
			"&7Atualize o plugin para buscar pelo nome.", ""))
	} else {
		matches := matchMaterials(req.Materials, query)
		if len(matches) == 0 {
			items = append(items, notice(listSlots(req.Screen0), "Nada encontrado",
				"&7Nenhum item combina com &f"+truncate(query, 24)+"&7.",
				"&7Clique em Buscar para tentar outro nome.", ""))
		} else {
			start, end, pages, slots := ui.PageBand(listSlots(req.Screen0), req.Screen0.Size, len(matches), page)
			for i, mat := range matches[start:end] {
				items = append(items, ui.Item{
					Slot:     slots[i],
					Key:      OrderItemPrefix + mat.ID,
					Material: mat.ID,
					Name:     "&f&l" + ui.StripColors(mat.Name),
					Lore: []string{
						"&7Item: &f" + mat.ID,
						"&7Escolha para informar a quantidade.",
						"",
						"&eClique para escolher.",
					},
					Amount: 1,
				})
			}
			items = append(items, ui.PagerAt(page, pages, OrderPickScreen, pagerPrevSlot, pagerNextSlot)...)
		}
	}
	items = append(items,
		ui.Item{
			Slot:     sellersSlot,
			Key:      "orders.search",
			Material: "NAME_TAG",
			Name:     "&e&lBuscar outro item",
			Lore:     []string{"&7Digite o nome de outro item."},
			Amount:   1,
		},
		orderBackItem(backSlot, "as Ordens"),
		orderCloseItem(),
	)
	return menu.Fragment{Items: items}, nil
}

func splitOrderPriceSlug(slug string) (material string, qty int, ok bool) {
	parts := strings.Split(slug, ":")
	if len(parts) != 2 || parts[0] == "" {
		return "", 0, false
	}
	q, okQty := parseQuantity(parts[1])
	if !okQty || q <= 0 || q > MaxStack {
		return "", 0, false
	}
	return normalizeMaterial(parts[0]), q, true
}

// renderOrderPriceMode is the mode-choice screen: the price itself is typed in
// the anvil prompt, but the player must first say whether that number is the
// price of one unit or of the whole lot.
func (m *Module) renderOrderPriceMode(ctx context.Context, req menu.Request) (menu.Fragment, error) {
	material, qty, ok := splitOrderPriceSlug(req.Slug)
	if !ok {
		return menu.Fragment{}, errs.ErrNotFound
	}
	name := materialDisplayName(req.Materials, material)
	qtyText := strconv.Itoa(qty)
	items := []ui.Item{
		{
			Slot:     orderInfoSlot,
			Key:      "orders.price.info",
			Material: material,
			Name:     "&e&lComo quer receber o preço?",
			Lore: []string{
				"&7Item: &f" + ui.StripColors(name),
				fmt.Sprintf("&7Quantidade: &f%d", qty),
				"",
				"&7Escolha cobrar por unidade",
				"&7ou pelo lote inteiro (atacado).",
			},
			Amount: 1,
		},
		{
			Slot:     orderUnitSlot,
			Key:      OrderModePrefix + material + "|" + qtyText + "|unit",
			Material: "EMERALD",
			Name:     "&a&lPor unidade",
			Lore: []string{
				"&7Você define o preço de cada unidade.",
				"&7O total é quantidade × preço por unidade.",
				"",
				"&eClique para digitar o preço por unidade.",
			},
			Amount: 1,
		},
		{
			Slot:     orderWholesaleSlot,
			Key:      OrderModePrefix + material + "|" + qtyText + "|wholesale",
			Material: "CHEST",
			Name:     "&6&lLote inteiro (atacado)",
			Lore: []string{
				"&7Você define um preço único",
				fmt.Sprintf("&7pelas &f%d unidades&7 do lote.", qty),
				"&7O pedido só é atendido de uma vez.",
				"",
				"&eClique para digitar o preço do lote inteiro.",
			},
			Amount: 1,
		},
		orderBackItem(backSlot, "as Ordens"),
		orderCloseItem(),
	}
	return menu.Fragment{Items: items}, nil
}

/* ----------------------------------------------------------------- actions */

func (m *Module) openOrderSearch(ctx context.Context, req menu.Request, _ ui.Action) (ui.Result, []cqrs.Event, error) {
	return ui.Result{
		OK: true,
		Prompt: &ui.Prompt{
			ID:    PromptOrderSearch,
			Title: "Nome do item",
			Text:  "&eDigite o nome do item que quer pedir.",
		},
	}, nil, nil
}

func (m *Module) answerOrderSearch(ctx context.Context, req menu.Request, action ui.Action) (ui.Result, []cqrs.Event, error) {
	query := strings.TrimSpace(action.Text)
	if query == "" {
		return refused("&cDigite o nome de algum item."), nil, nil
	}
	screen := OrderPickScreen + ":" + url.QueryEscape(query) + ":1"
	rendered, err := req.Render(ctx, screen)
	if err != nil {
		return ui.Result{}, nil, err
	}
	return ui.Result{OK: true, Open: &rendered}, nil, nil
}

func (m *Module) pickOrderItem(ctx context.Context, req menu.Request, action ui.Action) (ui.Result, []cqrs.Event, error) {
	material := normalizeMaterial(action.Ref)
	if material == "" {
		return refused("&cEsse item não está no catálogo."), nil, nil
	}
	if len(req.Materials) == 0 {
		return refused("&cCatálogo de itens indisponível. Atualize o plugin."), nil, nil
	}
	found := false
	for _, mat := range req.Materials {
		if normalizeMaterial(mat.ID) == material {
			found = true
			break
		}
	}
	if !found {
		return refused("&cEsse item não está no catálogo."), nil, nil
	}
	name := materialDisplayName(req.Materials, material)
	return ui.Result{
		OK: true,
		Prompt: &ui.Prompt{
			ID:    PromptOrderQty + ":" + material,
			Title: "Quantidade",
			Text:  fmt.Sprintf("&eDigite a quantidade de &f%s&e que quer pedir &7(1 a %d)&e.", ui.StripColors(name), MaxStack),
		},
	}, nil, nil
}

// answerOrderQty is the anvil answer with the quantity: it validates the range
// and opens the mode-choice screen for that item and quantity.
func (m *Module) answerOrderQty(ctx context.Context, req menu.Request, action ui.Action) (ui.Result, []cqrs.Event, error) {
	material := normalizeMaterial(action.Ref)
	if material == "" {
		return refused("&cEsse item não existe no catálogo."), nil, nil
	}
	qty, ok := parseQuantity(action.Text)
	if !ok {
		return refused("&cDigite uma quantidade maior que zero."), nil, nil
	}
	if qty > MaxStack {
		return refused(fmt.Sprintf("&cMáximo de %d unidades por pedido.", MaxStack)), nil, nil
	}
	rendered, err := req.Render(ctx, OrderPriceScreen+":"+material+":"+strconv.Itoa(qty))
	if err != nil {
		return ui.Result{}, nil, err
	}
	return ui.Result{OK: true, Open: &rendered}, nil, nil
}

// chooseOrderMode handles the click on "Por unidade" or "Lote inteiro": it asks
// for the price in the anvil prompt, carrying material, quantity and mode in the
// prompt id so no state is stored between clicks.
func (m *Module) chooseOrderMode(ctx context.Context, req menu.Request, action ui.Action) (ui.Result, []cqrs.Event, error) {
	parts := strings.Split(action.Ref, "|")
	if len(parts) != 3 || parts[0] == "" || parts[1] == "" || parts[2] == "" {
		return refused("&cEsse botão de preço não existe."), nil, nil
	}
	material := normalizeMaterial(parts[0])
	qty, ok := parseQuantity(parts[1])
	if !ok || qty <= 0 || qty > MaxStack {
		return refused("&cQuantidade inválida. Recomece o pedido."), nil, nil
	}
	mode := PricingMode(parts[2])
	if mode != PriceUnit && mode != PriceWholesale {
		return refused("&cModo de preço inválido. Recomece o pedido."), nil, nil
	}
	name := materialDisplayName(req.Materials, material)
	text := fmt.Sprintf("&eDigite o preço por unidade de &f%s&e em NDSC.", ui.StripColors(name))
	title := "Preço por unidade"
	if mode == PriceWholesale {
		text = fmt.Sprintf("&eDigite o preço do lote inteiro de &f%dx %s&e em NDSC.",
			qty, ui.StripColors(name))
		title = "Preço do lote"
	}
	promptID := PromptOrderPrice + ":" + material + ":" + strconv.Itoa(qty) + ":" + string(mode)
	return ui.Result{
		OK: true,
		Prompt: &ui.Prompt{
			ID:    promptID,
			Title: title,
			Text:  text,
		},
	}, nil, nil
}

// answerOrderPrice is the anvil answer with the price. It validates the number
// and the overflow of the total for the chosen mode before creating the order.
func (m *Module) answerOrderPrice(ctx context.Context, req menu.Request, action ui.Action) (ui.Result, []cqrs.Event, error) {
	parts := strings.Split(action.Ref, ":")
	if len(parts) != 3 || parts[0] == "" || parts[1] == "" || parts[2] == "" {
		return refused("&cPedido inválido. Recomece o pedido."), nil, nil
	}
	material := normalizeMaterial(parts[0])
	qty, qtyOK := parseQuantity(parts[1])
	if !qtyOK || qty <= 0 || qty > MaxStack {
		return refused("&cQuantidade inválida. Recomece o pedido."), nil, nil
	}
	mode := PricingMode(parts[2])
	if mode != PriceUnit && mode != PriceWholesale {
		return refused("&cModo de preço inválido. Recomece o pedido."), nil, nil
	}
	price, priceOK := parseQuantity(action.Text)
	if !priceOK || int64(price) > MaxUnitPrice {
		return refused(fmt.Sprintf("&cDigite um preço válido de &f1&c a &f%s&c NDSC.",
			ui.AddThousands(int(MaxUnitPrice)))), nil, nil
	}
	unitPrice := int64(price)
	var total int64
	if mode == PriceWholesale {
		total = unitPrice
	} else {
		if int64(qty) > math.MaxInt64/unitPrice {
			return refused("&cEsse pedido é grande demais para ser cobrado."), nil, nil
		}
		total = int64(qty) * unitPrice
	}
	requester := Wallet{PlayerUUID: req.Player.UUID, PlayerName: req.Player.Name}
	name := materialDisplayName(req.Materials, material)
	order, err := m.repo.CreateOrder(ctx, requester, material, name, qty, unitPrice, mode)
	switch {
	case errors.Is(err, ErrInsufficientFunds):
		return refused(fmt.Sprintf(
			"&cSaldo insuficiente: você precisa de &f%s NDSC&c e tem &f%s NDSC&c.",
			ui.AddThousands(int(total)),
			ui.AddThousands(int(m.mustBalance(ctx, req.Player.UUID))))), nil, nil
	case errors.Is(err, ErrTotalTooLarge):
		return refused("&cEsse pedido é grande demais para ser cobrado."), nil, nil
	case errors.Is(err, ErrOrderInvalid):
		return refused("&cPedido inválido: confira item, quantidade e preço."), nil, nil
	case err != nil:
		return ui.Result{}, nil, err
	}
	rendered, err := req.Render(ctx, OrdersScreen)
	if err != nil {
		return ui.Result{}, nil, err
	}
	events := []cqrs.Event{OrderCreatedEvent{
		OrderID: order.ID, Requester: req.Player.Name, ItemName: order.ItemName,
		Qty: order.Qty, UnitPrice: order.UnitPrice, Total: order.Total(), At: m.now(),
	}}
	message := fmt.Sprintf(
		"&aPedido publicado: &f%dx %s&a por &f%s NDSC&a cada. &7O valor ficou guardado até a entrega.",
		order.Qty, ui.StripColors(order.ItemName),
		ui.AddThousands(int(order.UnitPrice)))
	if order.PriceMode == PriceWholesale {
		message = fmt.Sprintf(
			"&aPedido publicado: &f%dx %s&a pelo lote inteiro por &f%s NDSC&a. &7O valor ficou guardado até a entrega.",
			order.Qty, ui.StripColors(order.ItemName),
			ui.AddThousands(int(order.UnitPrice)))
	}
	return ui.Result{
		OK:      true,
		Message: message,
		Sound:   ui.SoundCreate,
		Open:    &rendered,
	}, events, nil
}

// fulfillOrder opens the temporary native chest for delivering an order. The
// items are deposited there; nothing is taken from the player's hand on this
// click.
func (m *Module) fulfillOrder(ctx context.Context, req menu.Request, action ui.Action) (ui.Result, []cqrs.Event, error) {
	order, err := m.repo.Order(ctx, action.Ref)
	switch {
	case errors.Is(err, errs.ErrNotFound):
		return refused("&cEsse pedido não existe mais."), nil, nil
	case err != nil:
		return ui.Result{}, nil, err
	}
	if !order.IsOpen() {
		return refused("&cEsse pedido já foi encerrado."), nil, nil
	}
	if order.RequesterID == req.Player.UUID {
		return refused("&cVocê não pode atender o seu próprio pedido."), nil, nil
	}
	return ui.Result{
		OK: true,
		Chest: &ui.Chest{
			Screen:     OrderChestScreen + ":" + order.ID,
			Title:      "&e&lEntregar pedido",
			ConfirmKey: OrderChestConfirmKey,
			CancelKey:  OrderChestCancelKey,
			Slots:      36,
		},
	}, nil, nil
}

// cancelOrderChest closes the temporary chest without changing anything.
func (m *Module) cancelOrderChest(ctx context.Context, req menu.Request, action ui.Action) (ui.Result, []cqrs.Event, error) {
	return ui.Result{OK: true, Close: true}, nil, nil
}

// confirmOrderChest validates the items deposited in the order chest, records
// the fulfillment and hands the claim to the requester. On refusal it returns
// ok:false so the plugin keeps the chest open with the items still in it.
func (m *Module) confirmOrderChest(ctx context.Context, req menu.Request, _ ui.Action) (ui.Result, []cqrs.Event, error) {
	orderID := strings.TrimSpace(req.Slug)
	if orderID == "" {
		return refused("&cEsse pedido não existe mais."), nil, nil
	}
	order, err := m.repo.Order(ctx, orderID)
	switch {
	case errors.Is(err, errs.ErrNotFound):
		return refused("&cEsse pedido não existe mais."), nil, nil
	case err != nil:
		return ui.Result{}, nil, err
	}
	if !order.IsOpen() {
		return refused("&cEsse pedido já foi encerrado."), nil, nil
	}
	if order.RequesterID == req.Player.UUID {
		return refused("&cVocê não pode atender o seu próprio pedido."), nil, nil
	}

	var (
		first     ui.ChestItem
		totalQty  int
		haveFirst bool
	)
	for _, it := range req.Chest {
		// Tolerate a fully empty slot if the plugin ever sends the whole chest.
		if strings.TrimSpace(it.Material) == "" && strings.TrimSpace(it.Data) == "" && it.Amount <= 0 {
			continue
		}
		if strings.TrimSpace(it.Data) == "" || it.Amount <= 0 {
			return refused("&cTem um item inválido no baú. Tire e coloque de novo."), nil, nil
		}
		mat := normalizeMaterial(it.Material)
		if mat != order.Material {
			return refused(fmt.Sprintf(
				"&cEsse pedido quer &f%s&c, mas você colocou &f%s&c no baú.",
				ui.StripColors(order.ItemName),
				ui.StripColors(materialDisplayName(req.Materials, mat)))), nil, nil
		}
		if !haveFirst {
			first = it
			first.Material = mat
			haveFirst = true
		} else if mat != first.Material ||
			it.Name != first.Name ||
			it.Data != first.Data {
			return refused("&cColoque no baú somente um tipo de item igual: não misture itens diferentes."), nil, nil
		}
		totalQty += it.Amount
	}
	if !haveFirst || totalQty <= 0 {
		return refused("&cColoque o item pedido no baú antes de confirmar."), nil, nil
	}
	if totalQty > order.Remaining {
		return refused(fmt.Sprintf(
			"&cVocê depositou mais unidades do que faltam no pedido: &f%d&c de &f%d&c.",
			totalQty, order.Remaining)), nil, nil
	}
	if order.PriceMode == PriceWholesale && totalQty != order.Remaining {
		return refused(fmt.Sprintf(
			"&cEsse pedido é pelo lote inteiro: deposite as &f%d&c unidades restantes (você colocou &f%d&c).",
			order.Remaining, totalQty)), nil, nil
	}

	itemName := strings.TrimSpace(first.Name)
	if itemName == "" {
		itemName = order.ItemName
	}
	provider := Wallet{PlayerUUID: req.Player.UUID, PlayerName: req.Player.Name}
	f, updated, err := m.repo.FulfillOrder(ctx, order.ID, provider, order.Material,
		itemName, first.Data, totalQty)
	switch {
	case errors.Is(err, errs.ErrNotFound):
		return refused("&cEsse pedido não existe mais."), nil, nil
	case errors.Is(err, ErrOrderClosed):
		return refused("&cEsse pedido já foi encerrado."), nil, nil
	case errors.Is(err, ErrOwnOrder):
		return refused("&cVocê não pode atender o seu próprio pedido."), nil, nil
	case errors.Is(err, ErrTotalTooLarge):
		return refused("&cEsse pedido é grande demais para ser cobrado."), nil, nil
	case errors.Is(err, ErrOrderInvalid):
		return refused("&cO pedido mudou ou esse item não serve. Confira o baú e tente de novo."), nil, nil
	case err != nil:
		return ui.Result{}, nil, err
	}
	paid := f.Total - f.Tax
	remaining := ""
	if updated.Remaining > 0 {
		remaining = fmt.Sprintf(" Ainda faltam &f%d&f.", updated.Remaining)
	}
	rendered, err := req.Render(ctx, OrdersScreen)
	if err != nil {
		return ui.Result{}, nil, err
	}
	events := []cqrs.Event{OrderFulfilledEvent{
		OrderID: order.ID, Provider: req.Player.Name, Requester: order.RequesterName,
		ItemName: f.ItemName, Qty: f.Qty, Total: f.Total, Tax: f.Tax,
		Fulfillment: f.ID, At: m.now(),
	}}
	return ui.Result{
		OK: true,
		Message: fmt.Sprintf(
			"&aPedido atendido: &f%dx %s&a. &f%s&a pode resgatar direto na mochila em &fLoja › Ordens&a. Você recebeu &f%s NDSC&a (taxa &f%s&a).%s",
			f.Qty, ui.StripColors(f.ItemName), ui.StripColors(order.RequesterName),
			ui.AddThousands(int(paid)), ui.AddThousands(int(f.Tax)), remaining),
		Sound:              ui.SoundCoin,
		Open:               &rendered,
		OrderFulfillmentID: f.ID,
	}, events, nil
}

// claimOrder redeems a pending order delivery into the requester's inventory.
// The API marks the claim as redeemed and returns the item payload; the plugin
// inserts it straight into the Minecraft inventory and restores the claim when
// there is no room.
func (m *Module) claimOrder(ctx context.Context, req menu.Request, action ui.Action) (ui.Result, []cqrs.Event, error) {
	claim, err := m.repo.ClaimOrder(ctx, action.Ref, req.Player.UUID)
	switch {
	case errors.Is(err, ErrFulfillmentMissing):
		return refused("&cEsse pedido não existe mais."), nil, nil
	case errors.Is(err, ErrNotOwner):
		return refused("&cEsse pedido não é seu."), nil, nil
	case errors.Is(err, ErrOrderClaimed):
		return refused("&cEsse pedido já foi resgatado ou não está mais disponível."), nil, nil
	case err != nil:
		return ui.Result{}, nil, err
	}
	rendered, err := req.Render(ctx, OrdersScreen)
	if err != nil {
		return ui.Result{}, nil, err
	}
	return ui.Result{
		OK: true,
		Message: fmt.Sprintf("&aResgatado: &f%dx %s&a direto na sua mochila.",
			claim.Qty, ui.StripColors(claim.ItemName)),
		Sound: ui.SoundTake,
		Open:  &rendered,
		Item: &ui.DeliveredItem{
			Material: claim.Material,
			Name:     claim.ItemName,
			Data:     claim.ItemData,
			Amount:   claim.Qty,
		},
		OrderClaimID: claim.ID,
	}, nil, nil
}

// RestoreOrderClaim puts a claimed delivery back into the pending list when the
// plugin could not fit it in the requester's inventory.
func (m *Module) RestoreOrderClaim(ctx context.Context, command RestoreOrderClaimCommand) (cqrs.Outcome, error) {
	err := m.repo.RestoreOrderClaim(ctx, command.ClaimID, command.CallerUUID)
	switch {
	case errors.Is(err, ErrFulfillmentMissing):
		return cqrs.Outcome{Result: refused("&cEsse resgate não existe.")}, nil
	case errors.Is(err, ErrNotOwner):
		return cqrs.Outcome{Result: refused("&cEsse resgate não é seu.")}, nil
	case err != nil:
		return cqrs.Outcome{}, err
	}
	return cqrs.Outcome{Result: ui.Result{OK: true, Message: "&eResgate devolvido para a lista de Ordens."}}, nil
}

func (m *Module) cancelOrder(ctx context.Context, req menu.Request, action ui.Action) (ui.Result, []cqrs.Event, error) {
	order, err := m.repo.CancelOrder(ctx, action.Ref, req.Player.UUID)
	switch {
	case errors.Is(err, errs.ErrNotFound):
		return refused("&cEsse pedido não existe mais."), nil, nil
	case errors.Is(err, ErrNotOwner):
		return refused("&cEsse pedido não é seu."), nil, nil
	case errors.Is(err, ErrOrderClosed):
		return refused("&cEsse pedido já foi encerrado."), nil, nil
	case err != nil:
		return ui.Result{}, nil, err
	}
	rendered, err := req.Render(ctx, OrdersScreen)
	if err != nil {
		return ui.Result{}, nil, err
	}
	events := []cqrs.Event{OrderCancelledEvent{
		OrderID: order.ID, Requester: req.Player.Name, ItemName: order.ItemName,
		Remaining: order.Qty, Refund: order.Refunded, At: m.now(),
	}}
	return ui.Result{
		OK: true,
		Message: fmt.Sprintf("&ePedido cancelado e &f%s NDSC&e guardados voltaram para a sua carteira.",
			ui.AddThousands(int(order.Refunded))),
		Sound: ui.SoundCoin,
		Open:  &rendered,
	}, events, nil
}

// TrimOrderFulfillment is the compensation command for an order delivery whose
// provider inventory had fewer units than agreed.
func (m *Module) TrimOrderFulfillment(ctx context.Context, command TrimOrderFulfillmentCommand) (cqrs.Outcome, error) {
	f, err := m.repo.TrimOrderFulfillment(ctx, command.FulfillmentID, command.CallerUUID, command.Taken)
	switch {
	case errors.Is(err, ErrFulfillmentMissing):
		return cqrs.Outcome{Result: refused("&cEssa entrega não existe.")}, nil
	case errors.Is(err, ErrNotOwner):
		return cqrs.Outcome{Result: refused("&cEssa entrega não é sua.")}, nil
	case errors.Is(err, ErrTooManyTaken):
		return cqrs.Outcome{Result: refused("&cA entrega não pode ter mais unidades do que foi registrado.")}, nil
	case errors.Is(err, ErrOrderClaimed):
		return cqrs.Outcome{Result: refused("&cEsse pedido já foi resgatado: não dá para ajustar a entrega depois do resgate.")}, nil
	case errors.Is(err, ErrOrderInvalid):
		return cqrs.Outcome{Result: refused("&cUm lote inteiro não pode ser ajustado para uma parte: desfaça a entrega ou mantenha o lote.")}, nil
	case errors.Is(err, ErrInsufficientFunds):
		return cqrs.Outcome{Result: refused("&cNão foi possível corrigir a entrega: o recebedor já gastou o valor.")}, nil
	case err != nil:
		return cqrs.Outcome{}, err
	}
	if f.Qty == 0 {
		return cqrs.Outcome{Result: ui.Result{
			OK:      true,
			Message: "&eA entrega não foi concluída: o pedido voltou a ficar aberto e o valor foi devolvido ao cofre.",
		}}, nil
	}
	return cqrs.Outcome{Result: ui.Result{
		OK:      true,
		Message: fmt.Sprintf("&eEntrega ajustada para &f%d&e unidades.", f.Qty),
	}}, nil
}

// orderRenderers returns the Orders renderers, merged into the module maps.
func (m *Module) orderRenderers() map[string]menu.Renderer {
	return map[string]menu.Renderer{
		OrdersScreen:     m.renderOrders,
		OrderPickScreen:  m.renderOrderPick,
		OrderPriceScreen: m.renderOrderPriceMode,
	}
}

// orderPrompts returns the Orders prompts (anvil fields), merged into the
// module prompts map. The module's Prompts() lives in service.go; it must merge
// this map the same way Actions()/Renderers() merge orderActions()/orderRenderers().
func (m *Module) orderPrompts() map[string]menu.ActionHandler {
	return map[string]menu.ActionHandler{
		PromptOrderSearch: m.answerOrderSearch,
		PromptOrderQty:    m.answerOrderQty,
		PromptOrderPrice:  m.answerOrderPrice,
	}
}

func (m *Module) orderActions() map[string]menu.ActionHandler {
	return map[string]menu.ActionHandler{
		ActionOrderNew:          m.openOrderSearch,
		ActionOrderPick:         m.pickOrderItem,
		ActionOrderMode:         m.chooseOrderMode,
		ActionOrderFulfill:      m.fulfillOrder,
		ActionOrderCancel:       m.cancelOrder,
		ActionOrderClaim:        m.claimOrder,
		ActionOrderChestConfirm: m.confirmOrderChest,
		ActionOrderChestCancel:  m.cancelOrderChest,
	}
}

func (m *Module) resolveOrderKey(key string, req menu.Request) (ui.Action, bool) {
	if key == "orders.new" || key == "orders.search" {
		return ui.Action{Type: ActionOrderNew}, true
	}
	if key == "orders.back" {
		target := OrdersScreen
		if req.Base == OrdersScreen {
			target = "nds_shop"
		}
		return ui.Action{Type: "open", Screen: target}, true
	}
	if key == "orders.close" ||
		(key == "close" && (req.Base == OrdersScreen ||
			req.Base == OrderPickScreen ||
			req.Base == OrderPriceScreen ||
			req.Base == OrderChestScreen)) {
		return ui.Action{Type: "close"}, true
	}
	if rest, ok := strings.CutPrefix(key, OrderItemPrefix); ok {
		return ui.Action{Type: ActionOrderPick, Ref: rest}, true
	}
	if rest, ok := strings.CutPrefix(key, OrderModePrefix); ok {
		return ui.Action{Type: ActionOrderMode, Ref: rest}, true
	}
	if rest, ok := strings.CutPrefix(key, "orders.fulfill."); ok {
		return ui.Action{Type: ActionOrderFulfill, Ref: rest}, true
	}
	if rest, ok := strings.CutPrefix(key, "orders.cancel."); ok {
		return ui.Action{Type: ActionOrderCancel, Ref: rest}, true
	}
	if rest, ok := strings.CutPrefix(key, OrderClaimKeyPrefix); ok {
		return ui.Action{Type: ActionOrderClaim, Ref: rest}, true
	}
	switch key {
	case OrderChestConfirmKey:
		return ui.Action{Type: ActionOrderChestConfirm, Ref: req.Slug}, true
	case OrderChestCancelKey:
		return ui.Action{Type: ActionOrderChestCancel, Ref: req.Slug}, true
	}
	if req.Base == OrdersScreen {
		switch {
		case strings.HasSuffix(key, ".page.prev"):
			page := ui.PageOf(req.Slug) - 1
			if page < 1 {
				page = 1
			}
			return ui.Action{Type: "open", Screen: pageOrdersScreen(page)}, true
		case strings.HasSuffix(key, ".page.next"):
			return ui.Action{Type: "open", Screen: pageOrdersScreen(ui.PageOf(req.Slug) + 1)}, true
		}
	}
	if req.Base == OrderPickScreen {
		query, page := splitPickSlug(req.Slug)
		switch {
		case strings.HasSuffix(key, ".page.prev"):
			if page > 1 {
				page--
			}
			return ui.Action{Type: "open", Screen: OrderPickScreen + ":" + url.QueryEscape(query) + ":" + strconv.Itoa(page)}, true
		case strings.HasSuffix(key, ".page.next"):
			return ui.Action{Type: "open", Screen: OrderPickScreen + ":" + url.QueryEscape(query) + ":" + strconv.Itoa(page+1)}, true
		}
	}
	return ui.Action{}, false
}

func pageOrdersScreen(page int) string {
	if page <= 1 {
		return OrdersScreen
	}
	return fmt.Sprintf("%s:%d", OrdersScreen, page)
}
