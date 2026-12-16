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
	OrderQtyScreen   = "shop_order_qty"
	OrderPriceScreen = "shop_order_price"

	ActionOrderNew     = "shop_order_new"
	ActionOrderSearch  = "shop_order_search"
	ActionOrderPick    = "shop_order_pick"
	ActionOrderQty     = "shop_order_qty"
	ActionOrderPrice   = "shop_order_price"
	ActionOrderFulfill = "shop_order_fulfill"
	ActionOrderCancel  = "shop_order_cancel"
	ActionOrderClaim   = "shop_order_claim"
	PromptOrderSearch  = "shop_order_search"

	OrderItemPrefix     = "orders.pick."
	OrderQtyKeyPrefix   = "shop_order_qty:"
	OrderPriceKeyPrefix = "shop_order_price:"
	OrderClaimKeyPrefix = "orders.claim."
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

func orderKeypadItems(prefix, digits string, confirmName string) []ui.Item {
	var items []ui.Item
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
			Slot:           key.slot,
			Key:            prefix + ":" + digits + ":" + key.press,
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
			Key:            prefix + ":" + digits + ":del",
			Icon:           "delete",
			Material:       ui.ControlDeleteMaterial,
			BannerPatterns: ui.ControlBannerPatterns("delete"),
			Name:           "&c&lApagar",
			Lore:           []string{"&7Apaga o último dígito."},
		},
		ui.Item{
			Slot:           padAt + 29,
			Key:            prefix + ":" + digits + ":ok",
			Icon:           "confirm",
			Material:       ui.ControlConfirmMaterial,
			BannerPatterns: ui.ControlBannerPatterns("confirm"),
			Name:           confirmName,
			Lore:           []string{"&7Confirma o valor digitado."},
		},
	)
	return items
}

/* --------------------------------------------------------------- renderers */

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
		items = append(items,
			ui.Item{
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
			},
		)
		return menu.Fragment{Items: items}, nil
	}
	page := 1
	if req.Slug != "" {
		page = ui.PageOf(req.Slug)
	}
	start, end, pages, slots := ui.PageBand(req.Screen0.ListSlots, req.Screen0.Size, total, page)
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
				Amount: clampAmount(c.Qty),
				Glow:   true,
			})
			continue
		}
		o := orders[i-len(claims)]
		own := o.RequesterID == req.Player.UUID
		key := "orders.fulfill." + o.ID
		hint := "&eSegure o item pedido e clique para entregar."
		if own {
			key = "orders.cancel." + o.ID
			hint = "&eClique para cancelar e recuperar o valor."
		}
		item := ui.Item{
			Slot:     slot,
			Key:      key,
			Material: o.Material,
			Name:     "&f&l" + ui.StripColors(o.ItemName),
			Lore: []string{
				fmt.Sprintf("&7Pedido de &f%s", ui.StripColors(o.RequesterName)),
				fmt.Sprintf("&7Faltam: &f%d&7 de &f%d", o.Remaining, o.Qty),
				fmt.Sprintf("&7Preço: &f%s NDSC&7 cada", ui.AddThousands(int(o.UnitPrice))),
				fmt.Sprintf("&7Total restante: &f%s NDSC", ui.AddThousands(int(int64(o.Remaining)*o.UnitPrice))),
				"",
				hint,
			},
			Amount: clampAmount(o.Remaining),
		}
		if own {
			item.Glow = true
		}
		items = append(items, item)
	}
	items = append(items, ui.PagerAt(page, pages, "shop_orders", pagerPrevSlot, pagerNextSlot)...)
	items = append(items,
		ui.Item{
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
		},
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
		items = append(items, notice(nil, "Catálogo indisponível",
			"&7O plugin não enviou a lista de itens.",
			"&7Atualize o plugin para buscar pelo nome.", ""))
		return menu.Fragment{Items: items}, nil
	}
	matches := matchMaterials(req.Materials, query)
	if len(matches) == 0 {
		items = append(items, notice(nil, "Nada encontrado",
			"&7Nenhum item combina com &f"+truncate(query, 24)+"&7.",
			"&7Clique em Buscar para tentar outro nome.", ""))
	} else {
		start, end, pages, slots := ui.PageBand(req.Screen0.ListSlots, req.Screen0.Size, len(matches), page)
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
		encoded := url.QueryEscape(query)
		items = append(items, ui.PagerAt(page, pages, "shop_order_pick", pagerPrevSlot, pagerNextSlot)...)
		_ = encoded
	}
	items = append(items,
		ui.Item{
			Slot:     sellersSlot,
			Key:      "orders.search",
			Material: "NAME_TAG",
			Name:     "&e&lBuscar outro item",
			Lore:     []string{"&7Digite outro nome no chat."},
			Amount:   1,
		},
	)
	return menu.Fragment{Items: items}, nil
}

func splitOrderQtySlug(slug string) (material, digits string, ok bool) {
	material, digits, found := strings.Cut(slug, ":")
	if !found || material == "" {
		return "", "", false
	}
	return normalizeMaterial(material), digits, true
}

func splitOrderPriceSlug(slug string) (material, qty, digits string, ok bool) {
	parts := strings.Split(slug, ":")
	if len(parts) != 3 || parts[0] == "" {
		return "", "", "", false
	}
	return normalizeMaterial(parts[0]), parts[1], parts[2], true
}

func (m *Module) renderOrderQtyPad(ctx context.Context, req menu.Request) (menu.Fragment, error) {
	material, digits, ok := splitOrderQtySlug(req.Slug)
	if !ok {
		return menu.Fragment{}, errs.ErrNotFound
	}
	name := materialDisplayName(req.Materials, material)
	shown := digits
	if shown == "" {
		shown = "_"
	}
	items := []ui.Item{
		{
			Slot:     groupInfoSlot,
			Material: material,
			Name:     "&e&lQuantas unidades?",
			Lore: []string{
				"&7Item: &f" + ui.StripColors(name),
				fmt.Sprintf("&7Máximo por pedido: &f%d", MaxStack),
				"",
				"&7Quantidade:",
				"&f&l" + shown + "&f unidades",
				"",
				"&8Use o teclado abaixo.",
			},
			Amount: 1,
		},
	}
	items = append(items, orderKeypadItems(OrderQtyKeyPrefix+material, digits, "&a&lConfirmar quantidade")...)
	return menu.Fragment{Items: items}, nil
}

func (m *Module) renderOrderPricePad(ctx context.Context, req menu.Request) (menu.Fragment, error) {
	material, qtyText, digits, ok := splitOrderPriceSlug(req.Slug)
	if !ok {
		return menu.Fragment{}, errs.ErrNotFound
	}
	qty, _ := strconv.Atoi(qtyText)
	name := materialDisplayName(req.Materials, material)
	shown := digits
	if shown == "" {
		shown = "_"
	}
	items := []ui.Item{
		{
			Slot:     groupInfoSlot,
			Material: material,
			Name:     "&e&lQual o preço por unidade?",
			Lore: []string{
				"&7Item: &f" + ui.StripColors(name),
				fmt.Sprintf("&7Quantidade: &f%d", qty),
				fmt.Sprintf("&7Custos: &f%s NDSC&7 por unidade", shown),
				"",
				"&7O valor total fica guardado",
				"&7até a entrega ser concluída.",
				"",
				"&8Use o teclado abaixo.",
			},
			Amount: 1,
		},
	}
	items = append(items, orderKeypadItems(OrderPriceKeyPrefix+material+":"+qtyText, digits, "&a&lConfirmar preço")...)
	return menu.Fragment{Items: items}, nil
}

/* ----------------------------------------------------------------- actions */

func (m *Module) openOrderSearch(ctx context.Context, req menu.Request, _ ui.Action) (ui.Result, []cqrs.Event, error) {
	return ui.Result{
		OK: true,
		Prompt: &ui.Prompt{
			ID:   PromptOrderSearch,
			Text: "&7Digite o nome do item que você quer pedir.",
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
	if len(req.Materials) > 0 {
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
	} else {
		return refused("&cCatálogo de itens indisponível. Atualize o plugin."), nil, nil
	}
	rendered, err := req.Render(ctx, OrderQtyScreen+":"+material+":")
	if err != nil {
		return ui.Result{}, nil, err
	}
	return ui.Result{OK: true, Open: &rendered}, nil, nil
}

func (m *Module) orderQtyKey(ctx context.Context, req menu.Request, action ui.Action) (ui.Result, []cqrs.Event, error) {
	material, digits, pressed, ok := splitKeypadRef(action.Ref)
	if !ok {
		return refused("&cEsse botão do teclado não existe."), nil, nil
	}
	material = normalizeMaterial(material)
	switch pressed {
	case "del":
		if digits != "" {
			digits = digits[:len(digits)-1]
		}
		rendered, err := req.Render(ctx, OrderQtyScreen+":"+material+":"+digits)
		if err != nil {
			return ui.Result{}, nil, err
		}
		return ui.Result{OK: true, Open: &rendered}, nil, nil
	case "ok":
		qty, ok := parseQuantity(digits)
		if !ok {
			return refused("&cDigite a quantidade antes de confirmar."), nil, nil
		}
		if qty > MaxStack {
			return refused(fmt.Sprintf("&cMáximo de %d unidades por pedido.", MaxStack)), nil, nil
		}
		rendered, err := req.Render(ctx, OrderPriceScreen+":"+material+":"+strconv.Itoa(qty)+":")
		if err != nil {
			return ui.Result{}, nil, err
		}
		return ui.Result{OK: true, Open: &rendered}, nil, nil
	default:
		if pressed < "0" || pressed > "9" || len(pressed) != 1 {
			return refused("&cEsse botão do teclado não existe."), nil, nil
		}
		if len(digits) >= 6 {
			return refused("&cQuantidade longa demais."), nil, nil
		}
		if digits == "" && pressed == "0" {
			return refused("&cA quantidade deve ser maior que zero."), nil, nil
		}
		rendered, err := req.Render(ctx, OrderQtyScreen+":"+material+":"+digits+pressed)
		if err != nil {
			return ui.Result{}, nil, err
		}
		return ui.Result{OK: true, Open: &rendered}, nil, nil
	}
}

func (m *Module) orderPriceKey(ctx context.Context, req menu.Request, action ui.Action) (ui.Result, []cqrs.Event, error) {
	parts := strings.Split(action.Ref, ":")
	if len(parts) != 4 || parts[0] == "" || parts[3] == "" {
		return refused("&cEsse botão do teclado não existe."), nil, nil
	}
	material := normalizeMaterial(parts[0])
	qtyText, digits, pressed := parts[1], parts[2], parts[3]
	switch pressed {
	case "del":
		if digits != "" {
			digits = digits[:len(digits)-1]
		}
		rendered, err := req.Render(ctx, OrderPriceScreen+":"+material+":"+qtyText+":"+digits)
		if err != nil {
			return ui.Result{}, nil, err
		}
		return ui.Result{OK: true, Open: &rendered}, nil, nil
	case "ok":
		// handled below
	default:
		if len(pressed) != 1 || pressed < "0" || pressed > "9" {
			return refused("&cEsse botão do teclado não existe."), nil, nil
		}
		if len(digits) >= 12 {
			return refused("&cPreço longo demais."), nil, nil
		}
		if digits == "" && pressed == "0" {
			return refused("&cO preço deve ser maior que zero."), nil, nil
		}
		rendered, err := req.Render(ctx, OrderPriceScreen+":"+material+":"+qtyText+":"+digits+pressed)
		if err != nil {
			return ui.Result{}, nil, err
		}
		return ui.Result{OK: true, Open: &rendered}, nil, nil
	}

	qty, qtyOK := parseQuantity(qtyText)
	price, priceOK := parseQuantity(digits)
	if !qtyOK || qty <= 0 || qty > MaxStack {
		return refused("&cQuantidade inválida. Recomece o pedido."), nil, nil
	}
	if !priceOK || int64(price) > MaxUnitPrice {
		return refused("&cDigite um preço por unidade antes de confirmar."), nil, nil
	}
	unitPrice := int64(price)
	if int64(qty) > math.MaxInt64/unitPrice {
		return refused("&cEsse pedido é grande demais para ser cobrado."), nil, nil
	}
	total := int64(qty) * unitPrice
	requester := Wallet{PlayerUUID: req.Player.UUID, PlayerName: req.Player.Name}
	name := materialDisplayName(req.Materials, material)
	order, err := m.repo.CreateOrder(ctx, requester, material, name, qty, unitPrice)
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
	return ui.Result{
		OK: true,
		Message: fmt.Sprintf(
			"&aPedido publicado: &f%dx %s&a por &f%s NDSC&a cada. &7O valor ficou guardado até a entrega.",
			order.Qty, ui.StripColors(order.ItemName),
			ui.AddThousands(int(order.UnitPrice))),
		Sound: ui.SoundCreate,
		Open:  &rendered,
	}, events, nil
}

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
	held := req.Held
	if held == nil || strings.TrimSpace(held.Data) == "" || held.Amount <= 0 {
		return refused(fmt.Sprintf(
			"&cSegure &f%s&c na mão para entregar esse pedido.",
			ui.StripColors(order.ItemName))), nil, nil
	}
	heldMaterial := normalizeMaterial(held.Material)
	if heldMaterial != order.Material {
		return refused(fmt.Sprintf(
			"&cEsse pedido quer &f%s&c, mas você está segurando &f%s&c.",
			ui.StripColors(order.ItemName),
			ui.StripColors(materialDisplayName(req.Materials, heldMaterial)))), nil, nil
	}
	provider := Wallet{PlayerUUID: req.Player.UUID, PlayerName: req.Player.Name}
	f, updated, err := m.repo.FulfillOrder(ctx, order.ID, provider, order.Material,
		held.Name, held.Data, held.Amount)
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
		return refused("&cEsse item não serve para esse pedido."), nil, nil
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
		TakeHeld:           true,
		TakeHeldAmount:     f.Qty,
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
		OrderQtyScreen:   m.renderOrderQtyPad,
		OrderPriceScreen: m.renderOrderPricePad,
	}
}

func (m *Module) orderActions() map[string]menu.ActionHandler {
	return map[string]menu.ActionHandler{
		ActionOrderNew:     m.openOrderSearch,
		ActionOrderPick:    m.pickOrderItem,
		ActionOrderQty:     m.orderQtyKey,
		ActionOrderPrice:   m.orderPriceKey,
		ActionOrderFulfill: m.fulfillOrder,
		ActionOrderCancel:  m.cancelOrder,
		ActionOrderClaim:   m.claimOrder,
	}
}

func (m *Module) resolveOrderKey(key string, req menu.Request) (ui.Action, bool) {
	if key == "orders.new" || key == "orders.search" {
		return ui.Action{Type: ActionOrderNew}, true
	}
	if key == "orders.back" {
		target := "shop_orders"
		if req.Base == "shop_orders" {
			target = "nds_shop"
		}
		return ui.Action{Type: "open", Screen: target}, true
	}
	if rest, ok := strings.CutPrefix(key, OrderItemPrefix); ok {
		return ui.Action{Type: ActionOrderPick, Ref: rest}, true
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
	if rest, ok := strings.CutPrefix(key, OrderQtyKeyPrefix); ok {
		return ui.Action{Type: ActionOrderQty, Ref: rest}, true
	}
	if rest, ok := strings.CutPrefix(key, OrderPriceKeyPrefix); ok {
		return ui.Action{Type: ActionOrderPrice, Ref: rest}, true
	}
	if req.Base == "shop_orders" {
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
	if req.Base == "shop_order_pick" {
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
