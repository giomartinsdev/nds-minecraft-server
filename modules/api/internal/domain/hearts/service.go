// Package hearts draws the heart collection, the donation list and the staff
// panel.
//
// ## Why the API only DESCRIBES the collection
//
// Ownership, the catalog and the bonuses live in the `NDSHearts` plugin: it sees
// the mob that dies, the player that is killed, the item that is used. A table
// here would be a second copy that disagrees the first time a heart is stolen
// while the API is down. So this package is a RENDERER of the portrait the
// plugin sends in the request — exactly like `professions` is for XP.
//
// ## Why every mutation is a COMMAND
//
// Giving, taking and donating change the world: the previous owner loses the
// heart, the new one gains +HP. The API cannot do that. It answers with the line
// to apply (`hearts doar <kind> <jogador>`, `hearts admin dar ...`) and the menu
// plugin hands it to the hearts jar. One owner of the data, one place where
// ownership moves.
//
// ## The module switch still hides the DOORS
//
// The mechanic is not announced yet, so the flag ships OFF. The rows stay in
// `content.screen_items`; the kernel hides them while the module is off. A direct screen
// id still renders (the switchboard is about the door, not about a 404).
package hearts

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/domain/menu"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/shared/ui"
)

// Name is the module id on the switchboard and in `ops.module_flags`.
const Name = "hearts"

// MainKey is the collection button. The seed keeps this key because the ICON
// catalog identifies it; the ACTION now opens the API screen instead of a local
// inventory.
const MainKey = "main.hearts"

// AdminKey is the same collection seen from the admin panel.
const AdminKey = "admin.hearts"

// Derived keys. They are not stored in `content.screen_items`: the catalog is the
// plugin's, so the slots and the kinds change with it.
const (
	heartPrefix    = "hearts.heart."
	lockedPrefix   = "hearts.locked."
	activatePrefix = "hearts.activate."
	donatePrefix   = "hearts.donate."
	sellPrefix     = "hearts.sell."
	releasePrefix  = "hearts.release."
	playerPrefix   = "hearts.admin.player."
	togglePrefix   = "hearts.admin.toggle."
	clearKey       = "hearts.admin.clear"
	// refreshKey is the "click" that only reopens the CURRENT screen. The plugin
	// uses it after applying a change: the portrait carried by the original
	// click describes the world from BEFORE the change.
	refreshKey   = "hearts.refresh"
	transferBase = "hearts_transfer"
	adminBase    = "hearts_admin"
	collectionID = "hearts"
	catalogBase  = "hearts_catalog"
	clearSlot    = 49
	headerSlot   = 4
	// transferSellSlot is the "sell on the market" button of the transfer
	// screen, and transferReleaseSlot the "abrir mão" button below it.
	transferSellSlot    = 49
	transferReleaseSlot = 50
)

// SeedFlag is the DEFAULT of a new database, applied right after the schema.
// `DO NOTHING` and not an upsert: this is not the admin's state, and flipping
// the switch in the panel must survive every restart.
const SeedFlag = `INSERT INTO ops.module_flags (module, enabled) VALUES ('hearts', false)
ON CONFLICT (module) DO NOTHING;`

// HiddenKeys maps a screen BASE id to the seed keys this module hides while it
// is off. The kernel drops them from the render; the rows stay in the database,
// so the click action and the icon catalog entry survive untouched.
func HiddenKeys() map[string][]string {
	return map[string][]string{
		"nds":  {MainKey},
		"ndsa": {AdminKey},
		// The old central remains in the database as a staff screen; if the module
		// is off, its door disappears too.
		"admin": {AdminKey},
		// The Placar axis belongs to the module: with hearts off, the ranking
		// door also has nothing to show — and the guild scoreboard's is the
		// SAME column on the other side.
		"ranks":       {"ranks.hearts"},
		"rank_guilds": {"rank_guilds.hearts"},
	}
}

// Module plugs the heart screens into the kernel.
type Module struct{}

// NewModule returns the module. It holds no repository: the truth is in the
// plugin, and it arrives in every request.
func NewModule() *Module { return &Module{} }

func (*Module) Name() string { return Name }

// Actions is empty: every mutation leaves as a `command` line, applied by the
// jar that owns the world.
func (*Module) Actions() map[string]menu.ActionHandler { return nil }

// Prompts is empty: the hearts screens ask nothing in chat.
func (*Module) Prompts() map[string]menu.ActionHandler { return nil }

// Placeholders is empty: the catalog comes ready from the plugin.
func (*Module) Placeholders(context.Context, menu.Request) (map[string]string, error) {
	return nil, nil
}

func (m *Module) Renderers() map[string]menu.Renderer {
	return map[string]menu.Renderer{
		collectionID: m.renderCollection,
		transferBase: m.renderTransfer,
		adminBase:    m.renderAdmin,
		catalogBase:  m.renderCatalog,
	}
}

// ResolveKey recognizes every derived key. Admin verbs are refused HERE, before
// the command is emitted: a stale screen must not outlive the permission.
func (m *Module) ResolveKey(_ context.Context, key string, req menu.Request) (ui.Action, bool) {
	if key == refreshKey {
		return ui.Action{Type: "open", Screen: req.Screen}, true
	}
	// Pagination. The page travels in the screen id, never in stored state, so
	// a stale click just reopens the last real page (PageBounds clamps).
	if screen, ok := pagerScreen(req, key); ok {
		return ui.Action{Type: "open", Screen: screen}, true
	}
	if kind, ok := strings.CutPrefix(key, heartPrefix); ok {
		if !owned(req.Hearts.Owned, kind) {
			return ui.Action{Type: "message", Text: "&7Você ainda não tem esse coração."}, true
		}
		return ui.Action{Type: "open", Screen: transferBase + ":" + kind}, true
	}
	if _, ok := strings.CutPrefix(key, lockedPrefix); ok {
		return ui.Action{Type: "message",
			Text: "&7Esse coração ainda não é seu. A lore mostra como conseguir."}, true
	}
	// A sealed heart is still owned but inert. Activating it swaps it with the
	// least valuable ACTIVE heart — the jar decides which, and the seal deadline
	// does NOT restart: that is what forces the collection down.
	if kind, ok := strings.CutPrefix(key, activatePrefix); ok {
		if !owned(req.Hearts.Owned, kind) {
			return ui.Action{Type: "message", Text: "&7Você não tem mais esse coração."}, true
		}
		if !owned(req.Hearts.Sealed, kind) {
			return ui.Action{Type: "message",
				Text: "&7Esse coração já está ativo."}, true
		}
		return ui.Action{Type: "command",
			Text: "hearts ativar " + kind}, true
	}
	// Selling = listing the POSSESSION in the shop. The heart does NOT become an
	// item or a voucher: it stays with the owner until someone buys it, and the
	// purchase emits the `hearts vender` line the jar applies. The price is asked
	// via prompt in the shop.
	if kind, ok := strings.CutPrefix(key, sellPrefix); ok {
		if !req.Hearts.Trade {
			return ui.Action{Type: "message",
				Text: "&7A venda na loja chega no próximo reinício do servidor."}, true
		}
		if !owned(req.Hearts.Owned, kind) {
			return ui.Action{Type: "message", Text: "&7Você não tem mais esse coração."}, true
		}
		if atTradeLimit(req.Hearts, kind) {
			return ui.Action{Type: "message", Text: tradeLimitMessage(req.Hearts.TradeMax)}, true
		}
		return ui.Action{Type: "hearts_price", Ref: kind}, true
	}
	// Giving up = returning the heart to the world. It is the ONLY exit after it
	// has changed owners the maximum number of times; it yields no item and no NDSC.
	if kind, ok := strings.CutPrefix(key, releasePrefix); ok {
		if !req.Hearts.Release {
			return ui.Action{Type: "message",
				Text: "&7Abrir mão chega no próximo reinício do servidor."}, true
		}
		if !owned(req.Hearts.Owned, kind) {
			return ui.Action{Type: "message", Text: "&7Você não tem mais esse coração."}, true
		}
		return ui.Action{Type: "command", Text: "hearts abrirmao " + kind}, true
	}
	if rest, ok := strings.CutPrefix(key, donatePrefix); ok {
		kind, name, found := strings.Cut(rest, ".")
		if !found || !owned(req.Hearts.Owned, kind) {
			return ui.Action{Type: "message", Text: "&7Você não tem mais esse coração."}, true
		}
		if atTradeLimit(req.Hearts, kind) {
			return ui.Action{Type: "message", Text: tradeLimitMessage(req.Hearts.TradeMax)}, true
		}
		if !inRoster(req.Hearts.Roster, name) {
			return ui.Action{Type: "message", Text: "&7Esse jogador não está online."}, true
		}
		return ui.Action{Type: "command",
			Text: fmt.Sprintf("hearts doar %s %s", kind, name)}, true
	}
	if name, ok := strings.CutPrefix(key, playerPrefix); ok {
		if !req.Admin {
			return ui.Action{Type: "message", Text: "&cSó para admins."}, true
		}
		return ui.Action{Type: "open", Screen: adminBase + ":" + name}, true
	}
	if kind, ok := strings.CutPrefix(key, togglePrefix); ok {
		return adminVerb(req, kind), true
	}
	if key == clearKey {
		if !req.Admin {
			return ui.Action{Type: "message", Text: "&cSó para admins."}, true
		}
		target, ok := targetOf(req)
		if !ok {
			return ui.Action{Type: "message", Text: "&7Jogador não encontrado."}, true
		}
		return ui.Action{Type: "command",
			Text: "hearts admin limpar " + target.Name}, true
	}
	return ui.Action{}, false
}

/* --------------------------------------------------------------- renderers */

// renderCollection is the player's own album: every heart in the catalog, the
// ones they own in color and the rest as a card that says how to get them.
func (*Module) renderCollection(_ context.Context, req menu.Request) (menu.Fragment, error) {
	slots := listSlots(req.Screen0)
	if len(req.Hearts.Catalog) == 0 {
		return menu.Fragment{Items: []ui.Item{notice(slots, "Catálogo indisponível",
			"&7O plugin de corações não respondeu.",
			"&7Tente de novo em instantes.")}}, nil
	}
	// The catalogue is 30 hearts and the band fits 28: without pages the last
	// two would simply not exist for the player.
	page := ui.PageOf(req.Slug)
	start, end, pages, band := ui.PageBand(slots, req.Screen0.Size, len(req.Hearts.Catalog), page)
	page = clampPage(page, pages)
	items := make([]ui.Item, 0, end-start+1+2)
	items = append(items, collectionHeader(req))
	for i, slot := range band {
		heart := req.Hearts.Catalog[start+i]
		items = append(items, collectionItem(slot, heart,
			owned(req.Hearts.Owned, heart.Kind),
			owned(req.Hearts.Sealed, heart.Kind),
			req.Hearts.Transfers[heart.Kind], req.Hearts.TradeMax))
	}
	items = append(items, ui.Pager(page, pages, collectionID)...)
	return menu.Fragment{Items: items}, nil
}

// renderCatalog is the public census of the collection: every heart on one line,
// with its owner, its drop chance and what it does. The portrait carries the
// owner per catalog row (the plugin is the only side that can read the store),
// so the screen works with players offline — the roster alone would not.
func (*Module) renderCatalog(_ context.Context, req menu.Request) (menu.Fragment, error) {
	slots := listSlots(req.Screen0)
	if len(req.Hearts.Catalog) == 0 {
		return menu.Fragment{Items: []ui.Item{notice(slots, "Catálogo indisponível",
			"&7O plugin de corações não respondeu.",
			"&7Tente de novo em instantes.")}}, nil
	}
	page := ui.PageOf(req.Slug)
	start, end, pages, band := ui.PageBand(slots, req.Screen0.Size, len(req.Hearts.Catalog), page)
	page = clampPage(page, pages)
	items := make([]ui.Item, 0, end-start+2)
	items = append(items, catalogHeader(req))
	for i, slot := range band {
		items = append(items, catalogItem(slot, req.Hearts.Catalog[start+i]))
	}
	items = append(items, ui.Pager(page, pages, catalogBase)...)
	return menu.Fragment{Items: items}, nil
}

// renderTransfer is "give this heart to whom?": the online roster, minus the
// viewer. A heart is unique in the world, so donating MOVES it.
//
// The same screen carries the two other exits: sell the possession on the market
// (the listing is created by the shop module) and "abrir mão" (give it back to
// the world). Once the heart spent its trades, those are all that is left.
func (*Module) renderTransfer(_ context.Context, req menu.Request) (menu.Fragment, error) {
	slots := listSlots(req.Screen0)
	kind, page := splitPage(req.Slug)
	heart, ok := catalogOf(req.Hearts.Catalog, kind)
	if !ok || !owned(req.Hearts.Owned, kind) {
		return menu.Fragment{Items: []ui.Item{notice(slots, "Esse coração não está com você",
			"&7Ele pode ter sido doado",
			"&7enquanto a tela estava aberta.")}}, nil
	}
	retired := atTradeLimit(req.Hearts, kind)
	header := []string{
		"&7O coração é único: ele muda",
		"&7de dono, não é copiado.",
	}
	if max := req.Hearts.TradeMax; max > 0 {
		header = append(header, "",
			fmt.Sprintf("&7Trocas de dono: &f%d&7/&f%d", req.Hearts.Transfers[kind], max))
	}
	if retired {
		header = append(header,
			"",
			"&cEle já trocou de dono o limite.",
			"&cAgora só resta abrir mão.",
			"&7O limite não zera, nem se ele",
			"&7voltar ao pool e for craftado.")
	} else {
		header = append(header,
			"",
			"&7Escolha abaixo para quem doar,",
			"&7venda a posse ou abra mão.")
	}
	items := []ui.Item{{
		Slot:     headerSlot,
		Key:      "hearts.transfer.info",
		Material: iconOf(heart),
		Model:    modelOf(heart),
		Name:     "&d&l" + heart.Name,
		Lore:     header,
		Amount:   1,
	}}
	// The sell button only exists when the jar knows how to apply `hearts vender`
	// (handshake `trade`). Without it, the click would emit a line the running
	// plugin does not know and the player would see "verbo desconhecido".
	if req.Hearts.Trade && !retired {
		items = append(items, ui.Item{
			Slot:     transferSellSlot,
			Key:      sellPrefix + heart.Kind,
			Material: "EMERALD",
			Name:     "&a&lVender na loja",
			Lore: []string{
				"&7Anuncia a POSSE na loja.",
				"&7O coração continua com você",
				"&7até alguém comprar.",
				"",
				"&7Você digita o preço.",
				"&7O comprador recebe a posse,",
				"&7não um item.",
			},
			Amount: 1,
		})
	}
	// Giving up is the exit forever: after the limit, it is the only one. The jar
	// returns the heart to the pool; nobody receives an item or NDSC.
	if req.Hearts.Release {
		items = append(items, ui.Item{
			Slot:     transferReleaseSlot,
			Key:      releasePrefix + heart.Kind,
			Material: "GRAY_DYE",
			Name:     "&7&lAbrir mão",
			Lore: []string{
				"&7Devolve o coração ao mundo.",
				"&7Ele volta a poder ser",
				"&7conquistado por qualquer um.",
				"",
				"&cSem item e sem NDSC.",
			},
			Amount: 1,
		})
	}
	if retired {
		// No donation list: the heart cannot change hands any more, and a roster
		// full of names that answer "this heart cannot be given" is noise.
		items = append(items, notice(slots, "Sem trocas restantes",
			"&7Esse coração já trocou de dono",
			"&7o limite de vezes.",
			"&8Use \"Abrir mão\" se quiser soltá-lo."))
		return menu.Fragment{Items: items}, nil
	}
	// The roster can be larger than the band on a full server, and the viewer is
	// not a destination: filter first, then page what is left.
	others := make([]ui.HeartOwner, 0, len(req.Hearts.Roster))
	for _, player := range req.Hearts.Roster {
		if !strings.EqualFold(player.Name, req.Player.Name) {
			others = append(others, player)
		}
	}
	start, _, pages, band := ui.PageBand(slots, req.Screen0.Size, len(others), page)
	page = clampPage(page, pages)
	for i, slot := range band {
		player := others[start+i]
		items = append(items, ui.Item{
			Slot:     slot,
			Key:      donatePrefix + heart.Kind + "." + player.Name,
			Material: "PLAYER_HEAD",
			Name:     "&f" + player.Name,
			Lore: []string{
				fmt.Sprintf("&7Corações: &f%d&7 (+%d HP)", len(player.Owned), player.BonusHP),
				"",
				"&eClique para entregar.",
			},
			Amount: 1,
			Head:   &ui.Head{Name: player.Name, UUID: player.UUID},
		})
	}
	if len(others) == 0 {
		items = append(items, notice(slots, "Ninguém online",
			"&7Não há outro jogador para receber",
			"&7o coração agora."))
	}
	items = append(items, ui.Pager(page, pages, transferBase)...)
	return menu.Fragment{Items: items}, nil
}

// renderAdmin is the roster the staff picks from. The per-player grid lives in
// the same renderer, behind the slug.
func (*Module) renderAdmin(_ context.Context, req menu.Request) (menu.Fragment, error) {
	slots := listSlots(req.Screen0)
	if !req.Admin {
		return menu.Fragment{Items: []ui.Item{notice(slots, "Só para admins",
			"&7Dar e tirar corações mexe na",
			"&7vida e nas passivas de alguém.")}}, nil
	}
	// `@<n>` is the roster page (`@` is not a Minecraft name, so it cannot be
	// confused with a target); anything else is one player's grid.
	if req.Slug != "" && !strings.HasPrefix(req.Slug, "@") {
		return renderAdminTarget(req, slots)
	}
	page := ui.PageOf(strings.TrimPrefix(req.Slug, "@"))
	start, _, pages, band := ui.PageBand(slots, req.Screen0.Size, len(req.Hearts.Roster), page)
	page = clampPage(page, pages)
	items := []ui.Item{{
		Slot:     headerSlot,
		Key:      "hearts.admin.info",
		Material: "HEART_OF_THE_SEA",
		Name:     "&6&lCorações &8› &fCentral",
		Lore: []string{
			"&7Escolha um jogador online.",
			"",
			"&7Na grade dele: clique num",
			"&7coração para dar ou tirar.",
		},
		Amount: 1,
	}}
	for i, slot := range band {
		player := req.Hearts.Roster[start+i]
		items = append(items, ui.Item{
			Slot:     slot,
			Key:      playerPrefix + player.Name,
			Material: "PLAYER_HEAD",
			Name:     "&f" + player.Name,
			Lore: []string{
				fmt.Sprintf("&7Corações: &f%d&7 (+%d HP)", len(player.Owned), player.BonusHP),
				"",
				"&eClique para abrir a coleção.",
			},
			Amount: 1,
			Head:   &ui.Head{Name: player.Name, UUID: player.UUID},
		})
	}
	if len(req.Hearts.Roster) == 0 {
		items = append(items, notice(slots, "Ninguém online",
			"&7Não há jogador para escolher agora."))
	}
	items = append(items, ui.Pager(page, pages, adminBase)...)
	return menu.Fragment{Items: items}, nil
}

// renderAdminTarget is one player's grid with the toggle in every heart.
func renderAdminTarget(req menu.Request, slots []int) (menu.Fragment, error) {
	target, ok := targetOf(req)
	if !ok {
		return menu.Fragment{Items: []ui.Item{notice(slots, "Jogador não encontrado",
			"&7Ele pode ter saído do servidor",
			"&7enquanto a tela estava aberta.")}}, nil
	}
	items := []ui.Item{{
		Slot:     headerSlot,
		Key:      "hearts.admin.target",
		Material: "PLAYER_HEAD",
		Name:     "&c&l" + target.Name,
		Lore: []string{
			fmt.Sprintf("&7Corações: &f%d&7 (+%d HP)", len(target.Owned), target.BonusHP),
			"",
			"&eClique num coração para dar",
			"&eou tirar.",
		},
		Amount: 1,
		Head:   &ui.Head{Name: target.Name, UUID: target.UUID},
	}}
	// The grid pages like the player's album: a 30-heart catalogue does not fit
	// the 28-slot band, and the hearts that fall off would be impossible to give.
	_, page := splitPage(req.Slug)
	start, _, pages, band := ui.PageBand(slots, req.Screen0.Size, len(req.Hearts.Catalog), page)
	page = clampPage(page, pages)
	for i, slot := range band {
		heart := req.Hearts.Catalog[start+i]
		has := owned(target.Owned, heart.Kind)
		items = append(items, adminHeart(slot, heart, has))
	}
	items = append(items, ui.Item{
		Slot:     clearSlot,
		Key:      clearKey,
		Material: "BARRIER",
		Name:     "&4&lTirar todos",
		Lore: []string{
			fmt.Sprintf("&7Remove os &f%d&7 corações de &f%s&7.", len(target.Owned), target.Name),
			"",
			"&eClique para limpar.",
		},
		Amount: 1,
	})
	items = append(items, ui.Pager(page, pages, adminBase)...)
	return menu.Fragment{Items: items}, nil
}

/* -------------------------------------------------------------------- items */

func collectionHeader(req menu.Request) ui.Item {
	lore := []string{
		fmt.Sprintf("&7Corações: &f%d&7 (+%d HP)", len(req.Hearts.Owned), req.Hearts.BonusHP),
	}
	if req.Hearts.Cap > 0 {
		lore = append(lore, fmt.Sprintf("&7Ativos: &f%d&7 de &f%d&7 no máximo",
			len(req.Hearts.Active), req.Hearts.Cap))
	}
	if len(req.Hearts.Sealed) > 0 {
		lore = append(lore,
			fmt.Sprintf("&6Selados: &f%d&6 (não contam vida nem efeitos)", len(req.Hearts.Sealed)))
		if req.Hearts.SealUntil != "" {
			lore = append(lore, "&6Reduza a coleção até &f"+req.Hearts.SealUntil+"&6.")
		}
		lore = append(lore, "&7Clique num selado para ativá-lo.")
	}
	lore = append(lore,
		"",
		"&7O coração é POSSE: quem tem, tem.",
		"&7Clique num ativo para doar ou vender.",
	)
	return ui.Item{
		Slot:     headerSlot,
		Key:      "hearts.info",
		Material: "HEART_OF_THE_SEA",
		// The pack's default heart: the same drawing as the `main.hearts` door.
		// The material remains the fallback for players without the pack.
		Model:  "icons/coracao_central",
		Name:   "&d&lSua coleção",
		Lore:   lore,
		Amount: 1,
	}
}

func collectionItem(slot int, heart ui.Heart, mine, sealed bool, transfers, tradeMax int) ui.Item {
	if !mine {
		lore := []string{
			"&8Você ainda não tem este coração.",
			fmt.Sprintf("&7+%d HP quando tiver", heart.Hearts*2),
		}
		if heart.Acquire != "" {
			lore = append(lore, "", "&8Como conseguir: &7"+heart.Acquire)
		}
		if heart.Chance > 0 {
			lore = append(lore, "&8Chance: &7"+chanceText(heart.Chance))
		}
		lore = appendEffectLore(lore, heart, true)
		return ui.Item{
			Slot:     slot,
			Key:      lockedPrefix + heart.Kind,
			Material: "GRAY_STAINED_GLASS_PANE",
			Name:     "&8&l" + heart.Name,
			Lore:     lore,
			Amount:   1,
		}
	}
	if sealed {
		lore := []string{
			"&6Selado — não conta +HP",
			"&7nem passivas nem habilidades.",
			"",
			"&eClique para ativar no lugar",
			"&edo coração ativo de menor bônus.",
			"&7O prazo do selo não reinicia.",
		}
		lore = appendEffectLore(lore, heart, true)
		return ui.Item{
			Slot:     slot,
			Key:      activatePrefix + heart.Kind,
			Material: iconOf(heart),
			Model:    modelOf(heart),
			Name:     "&6&l" + heart.Name,
			Lore:     lore,
			Amount:   1,
		}
	}
	lore := []string{fmt.Sprintf("&7+%d HP", heart.Hearts*2)}
	if tradeMax > 0 {
		lore = append(lore, fmt.Sprintf("&7Trocas de dono: &f%d&7/&f%d", transfers, tradeMax))
		if transfers >= tradeMax {
			lore = append(lore, "&cNo limite: agora só abrir mão.")
		}
	}
	lore = appendEffectLore(lore, heart, false)
	if tradeMax > 0 && transfers >= tradeMax {
		lore = append(lore, "", "&eClique para ver as opções do coração.")
	} else {
		lore = append(lore, "", "&eClique para doar ou vender a posse.")
	}
	return ui.Item{
		Slot:     slot,
		Key:      heartPrefix + heart.Kind,
		Material: iconOf(heart),
		Model:    modelOf(heart),
		Name:     "&d&l" + heart.Name,
		Lore:     lore,
		Amount:   1,
	}
}

/* ----------------------------------------------------------- catalog census */

// catalogHeader is the card that explains the columns.
func catalogHeader(req menu.Request) ui.Item {
	withOwner := 0
	for _, heart := range req.Hearts.Catalog {
		if heart.OwnerName != "" {
			withOwner++
		}
	}
	return ui.Item{
		Slot:     headerSlot,
		Key:      "hearts.catalog.info",
		Material: "BOOK",
		Name:     "&d&lQuem tem cada coração",
		Lore: []string{
			fmt.Sprintf("&7Com dono: &f%d&7 de &f%d&7 corações.",
				withOwner, len(req.Hearts.Catalog)),
			fmt.Sprintf("&7No mundo: &f%d&7 esperando alguém.",
				len(req.Hearts.Catalog)-withOwner),
			"",
			"&7Cada carta mostra o &fdono&7,",
			"&7a &fchance de obter&7 e o que",
			"&7o coração &faz&7.",
		},
		Amount: 1,
	}
}

// catalogItem is one heart, read-only. It is deliberately not a button: the
// page answers "who has it / how rare / what does it do", not "give me one".
func catalogItem(slot int, heart ui.Heart) ui.Item {
	lore := []string{"&7Dono: &f" + heart.OwnerName}
	if heart.OwnerName == "" {
		lore = []string{"&7Dono: &8ninguém — está no mundo"}
	}
	if heart.Chance > 0 {
		lore = append(lore, "&7Chance: &f"+chanceText(heart.Chance))
	}
	if heart.Acquire != "" {
		lore = append(lore, "&7Como: &f"+heart.Acquire)
	}
	lore = append(lore, "", "&8O que faz:")
	for _, line := range heart.Passives {
		lore = append(lore, "&b"+line)
	}
	for _, line := range heart.Cast {
		lore = append(lore, "&b"+line)
	}
	for _, line := range heart.Actives {
		lore = append(lore, "&8"+line)
	}
	name := "&8&l" + heart.Name
	if heart.OwnerName != "" {
		name = "&d&l" + heart.Name
	}
	return ui.Item{
		Slot:     slot,
		Key:      catalogBase + "." + heart.Kind,
		Material: iconOf(heart),
		Model:    modelOf(heart),
		Name:     name,
		Lore:     lore,
		Amount:   1,
	}
}

// chanceText turns the drop fraction into the two numbers players actually
// repeat: the percentage and the "1 em N".
func chanceText(chance float64) string {
	pct := strconv.FormatFloat(chance*100, 'f', 4, 64)
	pct = strings.TrimRight(pct, "0")
	pct = strings.TrimRight(pct, ".")
	pct = strings.ReplaceAll(pct, ".", ",")
	oneIn := int(1/chance + 0.5)
	return pct + "% &8(1 em " + ui.AddThousands(oneIn) + "&8)"
}

func adminHeart(slot int, heart ui.Heart, has bool) ui.Item {
	if !has {
		lore := []string{
			"&7Não tem este coração.",
			fmt.Sprintf("&7+%d HP quando tiver", heart.Hearts*2),
			"",
			"&eClique para dar.",
		}
		return ui.Item{
			Slot:     slot,
			Key:      togglePrefix + heart.Kind,
			Material: "GRAY_STAINED_GLASS_PANE",
			Name:     "&8&l" + heart.Name,
			Lore:     lore,
			Amount:   1,
		}
	}
	lore := []string{
		fmt.Sprintf("&7+%d HP", heart.Hearts*2),
		"",
		"&aTem este coração.",
		"&eClique para tirar.",
	}
	return ui.Item{
		Slot:     slot,
		Key:      togglePrefix + heart.Kind,
		Material: iconOf(heart),
		Model:    modelOf(heart),
		Name:     "&d&l" + heart.Name,
		Lore:     lore,
		Amount:   1,
	}
}

// appendEffectLore adds the three blocks the native card had: what is always on,
// the button, the combat triggers. The color fades when the heart is locked.
func appendEffectLore(lore []string, heart ui.Heart, dim bool) []string {
	paint := "&b"
	if dim {
		paint = "&8"
	}
	if len(heart.Lore) > 0 || len(heart.Passives) > 0 || len(heart.Cast) > 0 || len(heart.Actives) > 0 {
		lore = append(lore, "")
	}
	for _, line := range heart.Lore {
		lore = append(lore, "&7"+line)
	}
	for _, line := range heart.Passives {
		lore = append(lore, paint+line)
	}
	for _, line := range heart.Cast {
		lore = append(lore, paint+line)
	}
	for _, line := range heart.Actives {
		lore = append(lore, paint+line)
	}
	return lore
}

/* ------------------------------------------------------------------- helpers */

func adminVerb(req menu.Request, kind string) ui.Action {
	if !req.Admin {
		return ui.Action{Type: "message", Text: "&cSó para admins."}
	}
	target, ok := targetOf(req)
	if !ok {
		return ui.Action{Type: "message", Text: "&7Jogador não encontrado."}
	}
	verb := "dar"
	if owned(target.Owned, kind) {
		verb = "tirar"
	}
	return ui.Action{Type: "command",
		Text: fmt.Sprintf("hearts admin %s %s %s", verb, target.Name, kind)}
}

// targetOf is the player the admin slug names, from the roster the plugin sent.
// The API does not invent an offline owner: it cannot read the store.
func targetOf(req menu.Request) (ui.HeartOwner, bool) {
	head, _ := splitPage(req.Slug)
	for _, player := range req.Hearts.Roster {
		if strings.EqualFold(player.Name, head) {
			return player, true
		}
	}
	return ui.HeartOwner{}, false
}

func inRoster(roster []ui.HeartOwner, name string) bool {
	for _, player := range roster {
		if strings.EqualFold(player.Name, name) {
			return true
		}
	}
	return false
}

func owned(kinds []string, kind string) bool {
	for _, k := range kinds {
		if k == kind {
			return true
		}
	}
	return false
}

// atTradeLimit says whether the heart already changed owners as many times as
// the jar allows. An old jar sends trade_max = 0 and the API must not enforce a
// limit it cannot see (the jar still refuses the transfer).
func atTradeLimit(hearts ui.Hearts, kind string) bool {
	return hearts.TradeMax > 0 && hearts.Transfers[kind] >= hearts.TradeMax
}

// tradeLimitMessage is the sentence for a heart that cannot change hands any
// more. It names the exit so the player is not stuck on a grey button — and says
// the limit is PERMANENT: releasing the heart back to the world does not reset it,
// which is what stops a craftable heart from laundering the counter.
func tradeLimitMessage(max int) string {
	return fmt.Sprintf("&cEsse coração já trocou de dono &f%d&c vezes: "+
		"agora só resta abrir mão dele. &7O limite não zera.", max)
}

func catalogOf(catalog []ui.Heart, kind string) (ui.Heart, bool) {
	for _, heart := range catalog {
		if heart.Kind == kind {
			return heart, true
		}
	}
	return ui.Heart{}, false
}

func iconOf(heart ui.Heart) string {
	if heart.Icon != "" {
		return heart.Icon
	}
	return "HEART_OF_THE_SEA"
}

func modelOf(heart ui.Heart) string {
	return ui.HeartModel(heart.Kind)
}

// splitPage reads the `:<n>` a list slug may carry. A slug with no numeric
// tail (a kind, a player name) is page 1.
func splitPage(slug string) (string, int) {
	head, tail, found := strings.Cut(slug, ":")
	if !found {
		return slug, 1
	}
	page, err := strconv.Atoi(tail)
	if err != nil || page < 1 {
		return slug, 1
	}
	return head, page
}

// clampPage mirrors PageBounds' clamp so the arrows describe the page that is
// actually drawn: a stale `hearts:9` shows page 2 and offers "‹ 1", not "‹ 8".
func clampPage(page, pages int) int {
	if page < 1 {
		return 1
	}
	if page > pages {
		return pages
	}
	return page
}

// pagerScreen resolves a pager click back into the screen id of the target
// page, keeping whatever the id already carried (the heart kind, the target
// player) so a page never loses the context it was opened with.
func pagerScreen(req menu.Request, key string) (string, bool) {
	step := 0
	switch {
	case strings.HasSuffix(key, ".page.prev"):
		step = -1
	case strings.HasSuffix(key, ".page.next"):
		step = 1
	default:
		return "", false
	}
	perPage := bandSize(req)
	switch {
	case strings.HasPrefix(key, catalogBase+"."):
		pages := pageCount(len(req.Hearts.Catalog), perPage)
		page := clampPage(ui.PageOf(req.Slug), pages) + step
		return fmt.Sprintf("%s:%d", catalogBase, clampPage(page, pages)), true
	case strings.HasPrefix(key, collectionID+"."):
		pages := pageCount(len(req.Hearts.Catalog), perPage)
		page := clampPage(ui.PageOf(req.Slug), pages) + step
		return fmt.Sprintf("%s:%d", collectionID, clampPage(page, pages)), true
	case strings.HasPrefix(key, transferBase+"."):
		kind, _ := splitPage(req.Slug)
		others := 0
		for _, player := range req.Hearts.Roster {
			if !strings.EqualFold(player.Name, req.Player.Name) {
				others++
			}
		}
		pages := pageCount(others, perPage)
		_, page := splitPage(req.Slug)
		page = clampPage(page, pages) + step
		return fmt.Sprintf("%s:%s:%d", transferBase, kind, clampPage(page, pages)), true
	case strings.HasPrefix(key, adminBase+"."):
		if strings.HasPrefix(req.Slug, "@") {
			pages := pageCount(len(req.Hearts.Roster), perPage)
			page := clampPage(ui.PageOf(strings.TrimPrefix(req.Slug, "@")), pages) + step
			return fmt.Sprintf("%s:@%d", adminBase, clampPage(page, pages)), true
		}
		head, _ := splitPage(req.Slug)
		if head == "" {
			pages := pageCount(len(req.Hearts.Roster), perPage)
			page := clampPage(1, pages) + step
			return fmt.Sprintf("%s:@%d", adminBase, clampPage(page, pages)), true
		}
		pages := pageCount(len(req.Hearts.Catalog), perPage)
		_, page := splitPage(req.Slug)
		page = clampPage(page, pages) + step
		return fmt.Sprintf("%s:%s:%d", adminBase, head, clampPage(page, pages)), true
	}
	return "", false
}

// bandSize is how many rows fit one page. A GET carries the screen template; a
// CLICK may arrive without it, so fall back to the hearts band (a 54-slot chest)
// instead of the 7-slot band of a zero size.
func bandSize(req menu.Request) int {
	if req.Screen0.Size >= 9 {
		if n := len(listSlots(req.Screen0)); n > 0 {
			return n
		}
	}
	return ui.ListCapacity(54)
}

// pageCount is the number of pages PageBounds would produce for n items.
func pageCount(n, perPage int) int {
	if perPage < 1 {
		perPage = 1
	}
	if n < 1 {
		return 1
	}
	return (n + perPage - 1) / perPage
}

func listSlots(screen ui.Screen) []int {
	if len(screen.ListSlots) > 0 {
		return screen.ListSlots
	}
	return ui.DefaultListSlots(screen.Size)
}

func notice(slots []int, title string, lore ...string) ui.Item {
	if len(slots) == 0 {
		return ui.Item{}
	}
	return ui.Item{
		Slot:     slots[len(slots)/2],
		Key:      "hearts.notice",
		Material: "PAPER",
		Name:     "&f&l" + title,
		Lore:     lore,
		Amount:   1,
	}
}
