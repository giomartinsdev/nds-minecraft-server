// Package pets draws the NDS pets album, shop and staff panel.
//
// Like hearts and professions, ownership lives OUTSIDE the API: FreeMinecraftModels
// stores each player's pets on the player and the menu plugin sends the portrait
// with the request. The API keeps the shop catalog (price, enabled) and the
// purchase ledger so coins and delivery stay in sync; every world mutation leaves
// as a `pets ...` command applied by the plugin's FMM bridge.
package pets

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/domain/menu"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/shared/cqrs"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/shared/errs"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/shared/ui"
)

const (
	Name     = "pets"
	MainKey  = "main.pets"
	AdminKey = "admin.pets"
	// AdminPanelKey is the door on the new /ndsa hub.
	AdminPanelKey = "ndsa.pets"
	// ndsAlbumSlug marks the album opened from /nds. On that route the pet
	// shop door is replaced by a pointer to the NPC at spawn; the shop stays
	// exclusive to the physical villager route.
	ndsAlbumSlug = "@nds"

	screenAlbum   = "pets"
	screenShop    = "pets_shop"
	screenManage  = "pets_manage"
	screenAdmin   = "admin_pets"
	headerSlot    = 4
	manageInfo    = 13
	manageEquip   = 21
	manageUnequip = 21
	manageRename  = 23
	confirmSlot   = 21
	adminCatalog  = 49

	speciesPrefix       = "pets.species."
	lockedPrefix        = "pets.locked."
	alreadyPrefix       = "pets.already."
	confirmPrefix       = "pets.confirm."
	ownedPrefix         = "pets.manage."
	equipPrefix         = "pets.equip."
	unequipPrefix       = "pets.unequip."
	renamePrefix        = "pets.rename."
	adminPlayerPrefix   = "pets.admin.player."
	adminGiveOpenPrefix = "pets.admin.give.open."
	adminGivePrefix     = "pets.admin.give."
	adminReleasePrefix  = "pets.admin.release."
	adminCatalogRowPre  = "pets.admin.catalog."
	adminTogglePrefix   = "pets.admin.toggle."
	adminPricePrefix    = "pets.admin.price."
	adminCatalogKey     = "pets.admin.catalog"
	refreshKey          = "pets.refresh"
	ActionBuy           = "pets_buy"
	ActionRenameAsk     = "pets_rename_ask"
	ActionPriceAsk      = "pets_price_ask"
	ActionToggle        = "pets_toggle"
	PromptRename        = "pets_rename"
	PromptPrice         = "pets_price"
)

// SeedFlag: the module ships ON. The row is only a default; the admin switch
// survives restarts because the insert does nothing on conflict.
const SeedFlag = `INSERT INTO module_flags (module, enabled) VALUES ('pets', true)
ON CONFLICT (module) DO NOTHING;`

// HiddenKeys hides the seed doors while the module is turned off.
func HiddenKeys() map[string][]string {
	return map[string][]string{
		"nds":        {MainKey},
		"nds_canary": {MainKey},
		"ndsa":       {AdminPanelKey},
		"admin":      {AdminKey},
	}
}

// Module plugs pets into the screen kernel.
type Module struct {
	repo *Repo
}

func NewModule(repo *Repo) *Module { return &Module{repo: repo} }

func (*Module) Name() string { return Name }

func (m *Module) Renderers() map[string]menu.Renderer {
	return map[string]menu.Renderer{
		screenAlbum:  m.renderAlbum,
		screenShop:   m.renderShop,
		screenManage: m.renderManage,
		screenAdmin:  m.renderAdmin,
	}
}

func (m *Module) Actions() map[string]menu.ActionHandler {
	return map[string]menu.ActionHandler{
		ActionBuy:       m.buy,
		ActionRenameAsk: m.askRename,
		ActionPriceAsk:  m.askPrice,
		ActionToggle:    m.toggle,
	}
}

func (m *Module) Prompts() map[string]menu.ActionHandler {
	return map[string]menu.ActionHandler{
		PromptRename: m.rename,
		PromptPrice:  m.setPrice,
	}
}

func (*Module) Placeholders(context.Context, menu.Request) (map[string]string, error) {
	return nil, nil
}

// ResolveKey recognizes derived keys before the database is consulted.
func (m *Module) ResolveKey(_ context.Context, key string, req menu.Request) (ui.Action, bool) {
	switch key {
	case "pets.back":
		if req.Base == screenAlbum && fromNdsAlbum(req.Slug) {
			return ui.Action{Type: "open", Screen: "nds"}, true
		}
	case "pets.shop":
		if req.Base == screenAlbum && fromNdsAlbum(req.Slug) {
			return ui.Action{Type: "message",
				Text: "&7A Loja de Pets fica no spawn, no aldeão de Pets."}, true
		}
	case "pets_manage.back":
		if req.Base == screenManage && fromNdsManage(req.Slug) {
			return ui.Action{Type: "open", Screen: screenAlbum + ":" + ndsAlbumSlug}, true
		}
	case "pets_shop.back":
		if strings.HasPrefix(req.Slug, "buy:") {
			return ui.Action{Type: "open", Screen: screenShop}, true
		}
	case "admin_pets.back":
		switch {
		case strings.HasPrefix(req.Slug, "@catalog:"):
			return ui.Action{Type: "open", Screen: screenAdmin + ":@catalog"}, true
		case strings.HasPrefix(req.Slug, "@give:"):
			return ui.Action{Type: "open", Screen: screenAdmin + ":" + strings.TrimPrefix(req.Slug, "@give:")}, true
		case req.Slug != "" && !strings.HasPrefix(req.Slug, "@"):
			return ui.Action{Type: "open", Screen: screenAdmin}, true
		}
	}
	if key == refreshKey {
		return ui.Action{Type: "open", Screen: req.Screen}, true
	}
	if screen, ok := pagerScreen(req, key); ok {
		return ui.Action{Type: "open", Screen: screen}, true
	}
	if id, ok := strings.CutPrefix(key, speciesPrefix); ok {
		return ui.Action{Type: "open", Screen: screenShop + ":buy:" + id}, true
	}
	if _, ok := strings.CutPrefix(key, lockedPrefix); ok {
		return ui.Action{Type: "message",
			Text: "&7Esse pet não está disponível na loja."}, true
	}
	if _, ok := strings.CutPrefix(key, alreadyPrefix); ok {
		return ui.Action{Type: "message", Text: "&7Você já tem esse pet."}, true
	}
	if id, ok := strings.CutPrefix(key, confirmPrefix); ok {
		return ui.Action{Type: ActionBuy, Ref: id}, true
	}
	if id, ok := strings.CutPrefix(key, ownedPrefix); ok {
		if _, found := petByID(req.Pets.Owned, id); !found {
			return ui.Action{Type: "message", Text: "&7Você não tem mais esse pet."}, true
		}
		manage := screenManage + ":" + id
		if req.Base == screenAlbum && fromNdsAlbum(req.Slug) {
			manage = screenManage + ":" + ndsAlbumSlug + ":" + id
		}
		return ui.Action{Type: "open", Screen: manage}, true
	}
	if id, ok := strings.CutPrefix(key, equipPrefix); ok {
		pet, found := petByID(req.Pets.Owned, id)
		if !found {
			return ui.Action{Type: "message", Text: "&7Você não tem mais esse pet."}, true
		}
		if pet.Equipped {
			return ui.Action{Type: "message", Text: "&7Esse pet já está ativo."}, true
		}
		return ui.Action{Type: "command", Text: "pets equipar " + id}, true
	}
	if id, ok := strings.CutPrefix(key, unequipPrefix); ok {
		pet, found := petByID(req.Pets.Owned, id)
		if !found {
			return ui.Action{Type: "message", Text: "&7Você não tem mais esse pet."}, true
		}
		if !pet.Equipped {
			return ui.Action{Type: "message", Text: "&7Esse pet já está desativado."}, true
		}
		return ui.Action{Type: "command", Text: "pets desequipar " + id}, true
	}
	if id, ok := strings.CutPrefix(key, renamePrefix); ok {
		if _, found := petByID(req.Pets.Owned, id); !found {
			return ui.Action{Type: "message", Text: "&7Você não tem mais esse pet."}, true
		}
		return ui.Action{Type: ActionRenameAsk, Ref: id}, true
	}
	if name, ok := strings.CutPrefix(key, adminPlayerPrefix); ok {
		if !req.Admin {
			return ui.Action{Type: "message", Text: "&cSó para admins."}, true
		}
		if !inRoster(req.Pets.Roster, name) {
			return ui.Action{Type: "message", Text: "&7Esse jogador não está online."}, true
		}
		return ui.Action{Type: "open", Screen: screenAdmin + ":" + name}, true
	}
	if name, ok := strings.CutPrefix(key, adminGiveOpenPrefix); ok {
		if !req.Admin {
			return ui.Action{Type: "message", Text: "&cSó para admins."}, true
		}
		if !inRoster(req.Pets.Roster, name) {
			return ui.Action{Type: "message", Text: "&7Esse jogador não está online."}, true
		}
		return ui.Action{Type: "open", Screen: screenAdmin + ":@give:" + name}, true
	}
	if rest, ok := strings.CutPrefix(key, adminReleasePrefix); ok {
		name, id, found := strings.Cut(rest, ".")
		if !found {
			return ui.Action{Type: "message", Text: "&7Pet inválido."}, true
		}
		if !req.Admin {
			return ui.Action{Type: "message", Text: "&cSó para admins."}, true
		}
		target, ok := ownerByName(req.Pets.Roster, name)
		if !ok {
			return ui.Action{Type: "message", Text: "&7Esse jogador não está online."}, true
		}
		if _, ok := petByID(target.Pets, id); !ok {
			return ui.Action{Type: "message", Text: "&7Esse pet não é mais dele."}, true
		}
		return ui.Action{Type: "command",
			Text: fmt.Sprintf("pets admin soltar %s %s", target.Name, id)}, true
	}
	if rest, ok := strings.CutPrefix(key, adminGivePrefix); ok {
		name, species, found := strings.Cut(rest, ".")
		if !found {
			return ui.Action{Type: "message", Text: "&7Espécie inválida."}, true
		}
		if !req.Admin {
			return ui.Action{Type: "message", Text: "&cSó para admins."}, true
		}
		target, ok := ownerByName(req.Pets.Roster, name)
		if !ok {
			return ui.Action{Type: "message", Text: "&7Esse jogador não está online."}, true
		}
		if speciesOwned(target.Pets, species) {
			return ui.Action{Type: "message", Text: "&7Ele já tem essa espécie."}, true
		}
		return ui.Action{Type: "command",
			Text: fmt.Sprintf("pets admin dar %s %s", target.Name, species)}, true
	}
	if key == adminCatalogKey {
		if !req.Admin {
			return ui.Action{Type: "message", Text: "&cSó para admins."}, true
		}
		return ui.Action{Type: "open", Screen: screenAdmin + ":@catalog"}, true
	}
	if id, ok := strings.CutPrefix(key, adminCatalogRowPre); ok {
		if !req.Admin {
			return ui.Action{Type: "message", Text: "&cSó para admins."}, true
		}
		return ui.Action{Type: "open", Screen: screenAdmin + ":@catalog:" + id}, true
	}
	if id, ok := strings.CutPrefix(key, adminTogglePrefix); ok {
		if !req.Admin {
			return ui.Action{Type: "message", Text: "&cSó para admins."}, true
		}
		return ui.Action{Type: ActionToggle, Ref: id}, true
	}
	if id, ok := strings.CutPrefix(key, adminPricePrefix); ok {
		if !req.Admin {
			return ui.Action{Type: "message", Text: "&cSó para admins."}, true
		}
		return ui.Action{Type: ActionPriceAsk, Ref: id}, true
	}
	return ui.Action{}, false
}

/* --------------------------------------------------------------- renderers */

func (m *Module) renderAlbum(ctx context.Context, req menu.Request) (menu.Fragment, error) {
	slots := listSlots(req.Screen0)
	if !req.Pets.Available {
		return menu.Fragment{Items: []ui.Item{notice(slots, "Pets indisponíveis",
			"&7O plugin de pets não respondeu.",
			"&7Tente de novo em instantes.")}}, nil
	}
	fromNds, pageRaw := albumOrigin(req.Slug)
	page := ui.PageOf(pageRaw)
	start, _, pages, band := ui.PageBand(slots, req.Screen0.Size, len(req.Pets.Owned), page)
	page = clampPage(page, pages)
	items := []ui.Item{{
		Slot:     headerSlot,
		Key:      "pets.info",
		Material: "BONE",
		Name:     "&a&lSeus pets",
		Lore: []string{
			fmt.Sprintf("&7Você tem &f%d&7 pet(s).", len(req.Pets.Owned)),
			"&7Só um pode ficar ativo por vez.",
			"",
			"&7Clique num pet para ativar,",
			"&7desativar ou renomear.",
		},
		Amount: 1,
	}}
	entries, err := m.repo.Catalog(ctx)
	if err != nil {
		return menu.Fragment{}, err
	}
	abilities := make(map[string]string, len(entries))
	for _, entry := range entries {
		abilities[entry.ID] = entry.AbilityDescription
	}
	for i, slot := range band {
		pet := req.Pets.Owned[start+i]
		items = append(items, petAlbumItem(slot, pet, abilities[pet.Species]))
	}
	if len(req.Pets.Owned) == 0 {
		if fromNds {
			items = append(items, notice(slots, "Nenhum pet ainda",
				"&7Compre seu primeiro pet no spawn,",
				"&7no aldeão de Pets."))
		} else {
			items = append(items, notice(slots, "Nenhum pet ainda",
				"&7Compre seu primeiro pet na loja.",
				"&8O botão \"Loja de Pets\" está aqui."))
		}
	}
	if fromNds {
		// Overrides the seed's shop door on this route: the album opened from
		// /nds only swaps/renames owned pets; buying stays with the spawn NPC.
		items = append(items, ui.Item{
			Slot:     49,
			Key:      "pets.shop",
			Material: "EMERALD",
			Name:     "&e&lLoja no spawn",
			Lore: []string{
				"&7A compra de pets fica no spawn,",
				"&7no aldeão de Pets.",
				"",
				"&8Aqui você troca e renomeia.",
			},
			Amount: 1,
		})
	}
	items = append(items, ui.Pager(page, pages, screenAlbum)...)
	return menu.Fragment{Items: items}, nil
}

func (m *Module) renderShop(ctx context.Context, req menu.Request) (menu.Fragment, error) {
	slots := listSlots(req.Screen0)
	if !req.Pets.Available {
		return menu.Fragment{Items: []ui.Item{notice(slots, "Loja indisponível",
			"&7O plugin de pets não respondeu.",
			"&7Tente de novo em instantes.")}}, nil
	}
	entries, err := m.repo.Catalog(ctx)
	if err != nil {
		return menu.Fragment{}, err
	}
	if species, ok := strings.CutPrefix(req.Slug, "buy:"); ok {
		return m.renderShopDetail(ctx, req, slots, entries, species)
	}
	balance, err := m.repo.WalletBalance(ctx, req.Player.UUID)
	if err != nil {
		return menu.Fragment{}, err
	}
	page := ui.PageOf(req.Slug)
	start, _, pages, band := ui.PageBand(slots, req.Screen0.Size, len(entries), page)
	page = clampPage(page, pages)
	items := []ui.Item{{
		Slot:     headerSlot,
		Key:      "pets_shop.info",
		Material: "GOLD_INGOT",
		Name:     "&a&lLoja de Pets",
		Lore: []string{
			fmt.Sprintf("&7Seu saldo: &f%s NDSC", ui.AddThousands(int(balance))),
			"",
			"&7Clique numa espécie para comprar.",
			"&8Pets são permanentes e ficam",
			"&8guardados com você.",
		},
		Amount: 1,
	}}
	for i, slot := range band {
		items = append(items, m.shopItem(slot, entries[start+i], req.Pets.Catalog, req.Pets.Owned, balance))
	}
	if len(entries) == 0 {
		items = append(items, notice(slots, "Loja vazia",
			"&7Nenhuma espécie foi configurada."))
	}
	items = append(items, ui.Pager(page, pages, screenShop)...)
	return menu.Fragment{Items: items}, nil
}

func (m *Module) renderShopDetail(ctx context.Context, req menu.Request, slots []int,
	entries []Entry, species string) (menu.Fragment, error) {
	var entry *Entry
	for i := range entries {
		if entries[i].ID == species {
			entry = &entries[i]
			break
		}
	}
	if entry == nil {
		return menu.Fragment{Items: []ui.Item{notice(slots, "Espécie não encontrada",
			"&7Ela pode ter saído da loja.")}}, nil
	}
	info, ok := speciesInfo(req.Pets.Catalog, species)
	if !ok {
		return menu.Fragment{Items: []ui.Item{notice(slots, "Espécie indisponível",
			"&7O plugin de pets não conhece",
			"&7mais essa espécie.")}}, nil
	}
	balance, err := m.repo.WalletBalance(ctx, req.Player.UUID)
	if err != nil {
		return menu.Fragment{}, err
	}
	lore := []string{
		fmt.Sprintf("&7Preço: &f%s NDSC", ui.AddThousands(int(entry.Price))),
		fmt.Sprintf("&7Seu saldo: &f%s NDSC", ui.AddThousands(int(balance))),
	}
	if ability := abilityLore(entry.AbilityDescription); len(ability) > 0 {
		lore = append(lore, "", "&eHabilidade:")
		lore = append(lore, ability...)
	}
	if entry.Description != "" {
		lore = append(lore, "", "&7"+entry.Description)
	}
	lore = append(lore, "", "&eClique para confirmar a compra.")
	if !entry.Enabled {
		lore = append(lore, "&cIndisponível no momento.")
	}
	confirmName := "&a&lComprar " + displayEntry(*entry, info)
	confirmKey := confirmPrefix + species
	material := iconOf(info)
	if speciesOwned(req.Pets.Owned, species) {
		confirmKey = alreadyPrefix + species
		material = "GRAY_STAINED_GLASS_PANE"
		confirmName = "&8&lVocê já tem"
	} else if !entry.Enabled {
		confirmKey = lockedPrefix + species
		material = "GRAY_STAINED_GLASS_PANE"
		confirmName = "&8&lIndisponível"
	}
	items := []ui.Item{
		{
			Slot:     headerSlot,
			Key:      "pets_buy.info",
			Material: iconOf(info),
			Name:     "&a&l" + displayEntry(*entry, info),
			Lore:     lore,
			Amount:   1,
		},
		{
			Slot:     confirmSlot,
			Key:      confirmKey,
			Material: material,
			Name:     confirmName,
			Lore: []string{
				"&7Debita o valor da sua carteira",
				"&7e entrega o pet na hora.",
				"",
				"&7Só um pet pode ficar ativo",
				"&7por vez; você troca depois.",
			},
			Amount: 1,
		},
	}
	return menu.Fragment{Items: items}, nil
}

func (m *Module) renderManage(ctx context.Context, req menu.Request) (menu.Fragment, error) {
	slots := listSlots(req.Screen0)
	_, petID := manageSlug(req.Slug)
	pet, ok := petByID(req.Pets.Owned, petID)
	if !ok {
		return menu.Fragment{Items: []ui.Item{notice(slots, "Pet não encontrado",
			"&7Ele pode ter sido solto ou",
			"&7vendido enquanto a tela estava aberta.")}}, nil
	}
	state := "&7Desativado"
	if pet.Equipped {
		state = "&a&lAtivo"
	}
	ability := ""
	if entry, err := m.repo.Entry(ctx, pet.Species); err == nil {
		ability = entry.AbilityDescription
	}
	lore := []string{
		fmt.Sprintf("&7Espécie: &f%s", displaySpecies(req.Pets.Catalog, pet.Species)),
		fmt.Sprintf("&7Estado: %s", state),
	}
	if lines := abilityLore(ability); len(lines) > 0 {
		lore = append(lore, "", "&eHabilidade:")
		lore = append(lore, lines...)
	}
	lore = append(lore, "", "&8Ativo: aparece e segue você.", "&8Desativado: descansa guardado.")
	items := []ui.Item{{
		Slot:     manageInfo,
		Key:      "pets.manage.info",
		Material: "BONE",
		Name:     "&a&l" + petDisplay(pet),
		Lore:     lore,
		Amount:   1,
	}}
	if pet.Equipped {
		items = append(items, ui.Item{
			Slot:     manageUnequip,
			Key:      unequipPrefix + pet.ID,
			Material: "GRAY_DYE",
			Name:     "&e&lDesativar pet",
			Lore: []string{
				"&7Guarda o pet e o tira do",
				"&7mundo até você ativar de novo.",
				"",
				"&eClique para desativar.",
			},
			Amount: 1,
		})
	} else {
		items = append(items, ui.Item{
			Slot:     manageEquip,
			Key:      equipPrefix + pet.ID,
			Material: "LIME_DYE",
			Name:     "&a&lAtivar pet",
			Lore: []string{
				"&7Coloca o pet no mundo,",
				"&7seguindo você.",
				"",
				"&7Se outro estiver ativo, ele",
				"&7é desativado automaticamente.",
				"",
				"&eClique para ativar.",
			},
			Amount: 1,
		})
	}
	items = append(items, ui.Item{
		Slot:     manageRename,
		Key:      renamePrefix + pet.ID,
		Material: "NAME_TAG",
		Name:     "&6&lRenomear",
		Lore: []string{
			fmt.Sprintf("&7Nome atual: &f%s", petDisplay(pet)),
			"",
			"&eClique para digitar o novo nome.",
		},
		Amount: 1,
	})
	return menu.Fragment{Items: items}, nil
}

func (m *Module) renderAdmin(ctx context.Context, req menu.Request) (menu.Fragment, error) {
	slots := listSlots(req.Screen0)
	if !req.Admin {
		return menu.Fragment{Items: []ui.Item{notice(slots, "Só para admins",
			"&7Gerenciar pets de jogadores",
			"&7exige permissão de admin.")}}, nil
	}
	slug := req.Slug
	switch {
	case strings.HasPrefix(slug, "@catalog:"):
		return m.renderAdminCatalogDetail(ctx, req, slots, strings.TrimPrefix(slug, "@catalog:"))
	case slug == "@catalog":
		return m.renderAdminCatalog(ctx, req, slots)
	case strings.HasPrefix(slug, "@give:"):
		return m.renderAdminGive(ctx, req, slots, strings.TrimPrefix(slug, "@give:"))
	default:
		if slug != "" && !strings.HasPrefix(slug, "@") {
			return m.renderAdminTarget(ctx, req, slots, slug)
		}
		return m.renderAdminRoster(req, slots, strings.TrimPrefix(slug, "@"))
	}
}

func (m *Module) renderAdminRoster(req menu.Request, slots []int, pageRaw string) (menu.Fragment, error) {
	if !req.Pets.Available {
		return menu.Fragment{Items: []ui.Item{notice(slots, "Pets indisponíveis",
			"&7O plugin de pets não respondeu.")}}, nil
	}
	page := ui.PageOf(pageRaw)
	start, _, pages, band := ui.PageBand(slots, req.Screen0.Size, len(req.Pets.Roster), page)
	page = clampPage(page, pages)
	items := []ui.Item{{
		Slot:     headerSlot,
		Key:      "admin_pets.info",
		Material: "BONE",
		Name:     "&c&lPets &8› &7admin",
		Lore: []string{
			"&7Escolha um jogador online para",
			"&7dar ou soltar pets.",
			"",
			"&7Online agora: &f" + strconv.Itoa(len(req.Pets.Roster)),
		},
		Amount: 1,
	}}
	for i, slot := range band {
		player := req.Pets.Roster[start+i]
		items = append(items, ui.Item{
			Slot:     slot,
			Key:      adminPlayerPrefix + player.Name,
			Material: "PLAYER_HEAD",
			Name:     "&f" + player.Name,
			Lore: []string{
				fmt.Sprintf("&7Pets: &f%d", len(player.Pets)),
				"",
				"&eClique para gerenciar.",
			},
			Amount: 1,
			Head:   &ui.Head{Name: player.Name, UUID: player.UUID},
		})
	}
	if len(req.Pets.Roster) == 0 {
		items = append(items, notice(slots, "Ninguém online",
			"&7Não há jogador para escolher agora."))
	}
	items = append(items, ui.Item{
		Slot:     adminCatalog,
		Key:      adminCatalogKey,
		Material: "BOOK",
		Name:     "&6&lCatálogo de pets",
		Lore: []string{
			"&7Preço e disponibilidade de",
			"&7cada espécie na loja.",
			"",
			"&eClique para editar.",
		},
		Amount: 1,
	})
	items = append(items, ui.Pager(page, pages, screenAdmin)...)
	return menu.Fragment{Items: items}, nil
}

func (m *Module) renderAdminTarget(ctx context.Context, req menu.Request, slots []int, name string) (menu.Fragment, error) {
	abilities := map[string]string{}
	if entries, err := m.repo.Catalog(ctx); err == nil {
		for _, entry := range entries {
			abilities[entry.ID] = entry.AbilityDescription
		}
	}
	target, ok := ownerByName(req.Pets.Roster, name)
	if !ok {
		return menu.Fragment{Items: []ui.Item{notice(slots, "Jogador não encontrado",
			"&7Ele pode ter saído do servidor",
			"&7enquanto a tela estava aberta.")}}, nil
	}
	items := []ui.Item{{
		Slot:     headerSlot,
		Key:      "admin_pets.target",
		Material: "PLAYER_HEAD",
		Name:     "&c&l" + target.Name,
		Lore: []string{
			fmt.Sprintf("&7Pets: &f%d", len(target.Pets)),
			"",
			"&eClique num pet para soltar.",
		},
		Amount: 1,
		Head:   &ui.Head{Name: target.Name, UUID: target.UUID},
	}}
	start, _, pages, band := ui.PageBand(slots, req.Screen0.Size, len(target.Pets), 1)
	_ = pages
	for i, slot := range band {
		pet := target.Pets[start+i]
		petLore := []string{
			fmt.Sprintf("&7Espécie: &f%s", displaySpecies(req.Pets.Catalog, pet.Species)),
			fmt.Sprintf("&7ID: &8%s", pet.ID),
		}
		if lines := abilityLore(abilities[pet.Species]); len(lines) > 0 {
			petLore = append(petLore, "", "&eHabilidade:")
			petLore = append(petLore, lines...)
		}
		petLore = append(petLore, "", "&cClique para soltar este pet.", "&7Ele será removido para sempre.")
		items = append(items, ui.Item{
			Slot:     slot,
			Key:      adminReleasePrefix + target.Name + "." + pet.ID,
			Material: "BONE",
			Name:     "&f" + petDisplay(pet),
			Lore:     petLore,
			Amount:   1,
		})
	}
	if len(target.Pets) == 0 {
		items = append(items, notice(slots, "Sem pets",
			"&7Esse jogador não tem nenhum pet."))
	}
	items = append(items, ui.Item{
		Slot:     adminCatalog,
		Key:      adminGiveOpenPrefix + target.Name,
		Material: "EMERALD",
		Name:     "&a&lDar um pet",
		Lore: []string{
			"&7Escolha uma espécie para dar",
			"&7a " + target.Name + ".",
			"",
			"&eClique para abrir o catálogo.",
		},
		Amount: 1,
	})
	return menu.Fragment{Items: items}, nil
}

func (m *Module) renderAdminGive(ctx context.Context, req menu.Request, slots []int, name string) (menu.Fragment, error) {
	target, ok := ownerByName(req.Pets.Roster, name)
	if !ok {
		return menu.Fragment{Items: []ui.Item{notice(slots, "Jogador não encontrado",
			"&7Ele pode ter saído do servidor.")}}, nil
	}
	entries, err := m.repo.Catalog(ctx)
	if err != nil {
		return menu.Fragment{}, err
	}
	items := []ui.Item{{
		Slot:     headerSlot,
		Key:      "admin_pets.give",
		Material: "PLAYER_HEAD",
		Name:     "&a&lDar pet para " + target.Name,
		Lore: []string{
			"&7Clique numa espécie para entregar.",
			"&7Pets já possuídos aparecem em cinza.",
		},
		Amount: 1,
		Head:   &ui.Head{Name: target.Name, UUID: target.UUID},
	}}
	_, _, _, band := ui.PageBand(slots, req.Screen0.Size, len(entries), 1)
	for i, slot := range band {
		if i >= len(entries) {
			break
		}
		entry := entries[i]
		info, known := speciesInfo(req.Pets.Catalog, entry.ID)
		has := speciesOwned(target.Pets, entry.ID)
		material := iconOf(info)
		if !known {
			material = "BARRIER"
		}
		ability := abilityLore(entry.AbilityDescription)
		if has {
			lore := []string{"&7" + target.Name + " já tem essa espécie."}
			if len(ability) > 0 {
				lore = append(lore, "", "&eHabilidade:")
				lore = append(lore, ability...)
			}
			items = append(items, ui.Item{
				Slot:     slot,
				Key:      "pets.noop",
				Material: "GRAY_STAINED_GLASS_PANE",
				Name:     "&8&l" + displayEntry(entry, info),
				Lore:     lore,
				Amount:   1,
			})
			continue
		}
		lore := []string{"&7Entrega um " + displayEntry(entry, info) + "."}
		if len(ability) > 0 {
			lore = append(lore, "", "&eHabilidade:")
			lore = append(lore, ability...)
		}
		lore = append(lore, "", "&eClique para dar.")
		items = append(items, ui.Item{
			Slot:     slot,
			Key:      adminGivePrefix + target.Name + "." + entry.ID,
			Material: material,
			Name:     "&a&l" + displayEntry(entry, info),
			Lore:     lore,
			Amount:   1,
		})
	}
	return menu.Fragment{Items: items}, nil
}

func (m *Module) renderAdminCatalog(ctx context.Context, req menu.Request, slots []int) (menu.Fragment, error) {
	entries, err := m.repo.Catalog(ctx)
	if err != nil {
		return menu.Fragment{}, err
	}
	items := []ui.Item{{
		Slot:     headerSlot,
		Key:      "admin_pets.catalog",
		Material: "BOOK",
		Name:     "&6&lCatálogo de pets",
		Lore: []string{
			"&7Clique numa espécie para mudar",
			"&7preço e disponibilidade.",
		},
		Amount: 1,
	}}
	_, _, _, band := ui.PageBand(slots, req.Screen0.Size, len(entries), 1)
	for i, slot := range band {
		if i >= len(entries) {
			break
		}
		entry := entries[i]
		info, _ := speciesInfo(req.Pets.Catalog, entry.ID)
		state := "&aDisponível"
		material := iconOf(info)
		if !entry.Enabled {
			state = "&cDesativado"
			material = "GRAY_STAINED_GLASS_PANE"
		}
		lore := []string{
			fmt.Sprintf("&7Preço: &f%s NDSC", ui.AddThousands(int(entry.Price))),
			fmt.Sprintf("&7Loja: %s", state),
		}
		if ability := abilityLore(entry.AbilityDescription); len(ability) > 0 {
			lore = append(lore, "", "&eHabilidade:")
			lore = append(lore, ability...)
		}
		lore = append(lore, "", "&eClique para editar.")
		items = append(items, ui.Item{
			Slot:     slot,
			Key:      adminCatalogRowPre + entry.ID,
			Material: material,
			Name:     "&6&l" + displayEntry(entry, info),
			Lore:     lore,
			Amount:   1,
		})
	}
	return menu.Fragment{Items: items}, nil
}

func (m *Module) renderAdminCatalogDetail(ctx context.Context, req menu.Request, slots []int, id string) (menu.Fragment, error) {
	entry, err := m.repo.Entry(ctx, id)
	if err != nil {
		if err == errs.ErrNotFound {
			return menu.Fragment{Items: []ui.Item{notice(slots, "Espécie não encontrada",
				"&7Ela não está no catálogo.")}}, nil
		}
		return menu.Fragment{}, err
	}
	info, _ := speciesInfo(req.Pets.Catalog, entry.ID)
	state := "&aDisponível"
	toggleLabel := "&c&lDesativar na loja"
	toggleLore := "&7O pet some da loja para jogadores."
	if !entry.Enabled {
		state = "&cDesativado"
		toggleLabel = "&a&lAtivar na loja"
		toggleLore = "&7O pet volta a aparecer na loja."
	}
	detailLore := []string{
		fmt.Sprintf("&7Preço: &f%s NDSC", ui.AddThousands(int(entry.Price))),
		fmt.Sprintf("&7Loja: %s", state),
		"",
		"&7Espécie: &f" + entry.ID,
	}
	if ability := abilityLore(entry.AbilityDescription); len(ability) > 0 {
		detailLore = append(detailLore, "", "&eHabilidade:")
		detailLore = append(detailLore, ability...)
	}
	items := []ui.Item{
		{
			Slot:     headerSlot,
			Key:      "admin_pets.catalog.detail",
			Material: iconOf(info),
			Name:     "&6&l" + displayEntry(entry, info),
			Lore:     detailLore,
			Amount:   1,
		},
		{
			Slot:     20,
			Key:      adminPricePrefix + entry.ID,
			Material: "GOLD_INGOT",
			Name:     "&e&lAlterar preço",
			Lore: []string{
				fmt.Sprintf("&7Hoje: &f%s NDSC", ui.AddThousands(int(entry.Price))),
				"",
				"&eClique para digitar o novo preço.",
			},
			Amount: 1,
		},
		{
			Slot:     24,
			Key:      adminTogglePrefix + entry.ID,
			Material: "LEVER",
			Name:     toggleLabel,
			Lore: []string{
				toggleLore,
				"",
				"&eClique para alternar.",
			},
			Amount: 1,
		},
	}
	return menu.Fragment{Items: items}, nil
}

/* ----------------------------------------------------------------- actions */

func (m *Module) buy(ctx context.Context, req menu.Request, action ui.Action) (ui.Result, []cqrs.Event, error) {
	if speciesOwned(req.Pets.Owned, action.Ref) {
		return refused("&7Você já tem esse pet."), nil, nil
	}
	purchase, balance, _, err := m.repo.Purchase(ctx, req.Player, action.Ref)
	switch {
	case err == ErrUnknownSpecies:
		return refused("&cEssa espécie não existe mais."), nil, nil
	case err == ErrSpeciesDisabled:
		return refused("&cEssa espécie está indisponível na loja."), nil, nil
	case err == ErrInsufficientFunds:
		return refused(fmt.Sprintf(
			"&cSaldo insuficiente: você tem &f%s NDSC&c.", ui.AddThousands(int(balance)))), nil, nil
	case err != nil:
		return ui.Result{}, nil, err
	}
	_ = balance
	return ui.Result{
		OK:            true,
		PetPurchaseID: purchase.ID,
		Command:       fmt.Sprintf("pets entregar %s %s", purchase.ID, purchase.Species),
		Sound:         ui.SoundApply,
	}, []cqrs.Event{PurchaseCharged{
		PurchaseID: purchase.ID,
		PlayerUUID: purchase.PlayerUUID,
		Amount:     purchase.Price,
		At:         time.Now(),
	}}, nil
}

func (m *Module) askRename(_ context.Context, req menu.Request, action ui.Action) (ui.Result, []cqrs.Event, error) {
	pet, ok := petByID(req.Pets.Owned, action.Ref)
	if !ok {
		return refused("&7Você não tem mais esse pet."), nil, nil
	}
	return ui.Result{OK: true, Prompt: &ui.Prompt{
		ID:    PromptRename + ":" + pet.ID,
		Text:  "&7Digite o novo nome do pet &f(" + petDisplay(pet) + "&f)&7.",
		Value: pet.DisplayName,
	}}, nil, nil
}

func (m *Module) rename(_ context.Context, req menu.Request, action ui.Action) (ui.Result, []cqrs.Event, error) {
	pet, ok := petByID(req.Pets.Owned, action.Ref)
	if !ok {
		return refused("&7Você não tem mais esse pet."), nil, nil
	}
	name := strings.TrimSpace(strings.ReplaceAll(action.Text, "\n", " "))
	if name == "" {
		return refused("&cO nome não pode ficar vazio."), nil, nil
	}
	runes := []rune(name)
	if len(runes) > 24 {
		name = string(runes[:24])
	}
	return ui.Result{
		OK:      true,
		Command: fmt.Sprintf("pets renomear %s %s", pet.ID, name),
	}, nil, nil
}

func (m *Module) askPrice(ctx context.Context, req menu.Request, action ui.Action) (ui.Result, []cqrs.Event, error) {
	if !req.Admin {
		return refused("&cSó para admins."), nil, nil
	}
	entry, err := m.repo.Entry(ctx, action.Ref)
	if err == errs.ErrNotFound {
		return refused("&cEssa espécie não existe."), nil, nil
	}
	if err != nil {
		return ui.Result{}, nil, err
	}
	return ui.Result{OK: true, Prompt: &ui.Prompt{
		ID:    PromptPrice + ":" + entry.ID,
		Text:  fmt.Sprintf("&7Preço de &f%s&7: hoje &f%s NDSC&7. Digite o novo valor (0 a 1000000000).", entry.ID, ui.AddThousands(int(entry.Price))),
		Value: strconv.FormatInt(entry.Price, 10),
	}}, nil, nil
}

func (m *Module) setPrice(ctx context.Context, req menu.Request, action ui.Action) (ui.Result, []cqrs.Event, error) {
	if !req.Admin {
		return refused("&cSó para admins."), nil, nil
	}
	raw := strings.TrimSpace(action.Text)
	price, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || price < 0 || price > 1_000_000_000 {
		return refused("&cPreço inválido. Use um número inteiro de 0 a 1000000000."), nil, nil
	}
	if err := m.repo.SetPrice(ctx, action.Ref, price); err != nil {
		if err == errs.ErrNotFound {
			return refused("&cEssa espécie não existe."), nil, nil
		}
		if err == ErrInvalidPrice {
			return refused("&cPreço inválido."), nil, nil
		}
		return ui.Result{}, nil, err
	}
	rendered, err := req.Render(ctx, req.Screen)
	if err != nil {
		return ui.Result{}, nil, err
	}
	return ui.Result{
		OK:      true,
		Open:    &rendered,
		Message: fmt.Sprintf("&aPreço atualizado para &f%s NDSC&a.", ui.AddThousands(int(price))),
	}, nil, nil
}

func (m *Module) toggle(ctx context.Context, req menu.Request, action ui.Action) (ui.Result, []cqrs.Event, error) {
	if !req.Admin {
		return refused("&cSó para admins."), nil, nil
	}
	entry, err := m.repo.Entry(ctx, action.Ref)
	if err == errs.ErrNotFound {
		return refused("&cEssa espécie não existe."), nil, nil
	}
	if err != nil {
		return ui.Result{}, nil, err
	}
	if err := m.repo.SetEnabled(ctx, entry.ID, !entry.Enabled); err != nil {
		if err == errs.ErrNotFound {
			return refused("&cEssa espécie não existe."), nil, nil
		}
		return ui.Result{}, nil, err
	}
	rendered, err := req.Render(ctx, req.Screen)
	if err != nil {
		return ui.Result{}, nil, err
	}
	msg := "&aEspécie ativada na loja."
	if entry.Enabled {
		msg = "&cEspécie desativada na loja."
	}
	return ui.Result{OK: true, Open: &rendered, Message: msg}, nil, nil
}

func refused(message string) ui.Result {
	return ui.Result{OK: false, Message: message}
}

/* ------------------------------------------------------------------- items */

func petAlbumItem(slot int, pet ui.Pet, ability string) ui.Item {
	state := "&7Desativado"
	if pet.Equipped {
		state = "&a&lAtivo"
	}
	lore := []string{
		fmt.Sprintf("&7Espécie: &f%s", pet.Species),
		fmt.Sprintf("&7Estado: %s", state),
	}
	if lines := abilityLore(ability); len(lines) > 0 {
		lore = append(lore, "", "&eHabilidade:")
		lore = append(lore, lines...)
	}
	lore = append(lore, "")
	if pet.Equipped {
		lore = append(lore, "&aEste é o seu pet ativo.")
	} else {
		lore = append(lore, "&7Clique para ativar ou renomear.")
	}
	return ui.Item{
		Slot:     slot,
		Key:      ownedPrefix + pet.ID,
		Material: "BONE",
		Name:     "&a&l" + petDisplay(pet),
		Lore:     lore,
		Amount:   1,
		Glow:     pet.Equipped,
	}
}

func (m *Module) shopItem(slot int, entry Entry, catalog []ui.PetSpecies, owned []ui.Pet, balance int64) ui.Item {
	info, known := speciesInfo(catalog, entry.ID)
	ability := abilityLore(entry.AbilityDescription)
	if known && speciesOwned(owned, entry.ID) {
		lore := []string{
			"&7Você já tem esse pet.",
			"&8Ative-o na sua coleção.",
		}
		if len(ability) > 0 {
			lore = append(lore, "", "&eHabilidade:")
			lore = append(lore, ability...)
		}
		return ui.Item{
			Slot:     slot,
			Key:      alreadyPrefix + entry.ID,
			Material: iconOf(info),
			Name:     "&8&l" + displayEntry(entry, info),
			Lore:     lore,
			Amount:   1,
		}
	}
	if !entry.Enabled || !known {
		lore := []string{
			fmt.Sprintf("&7Preço: &f%s NDSC", ui.AddThousands(int(entry.Price))),
		}
		if len(ability) > 0 {
			lore = append(lore, "", "&eHabilidade:")
			lore = append(lore, ability...)
		}
		if !known {
			lore = append(lore, "&cIndisponível: espécie não encontrada.")
		} else {
			lore = append(lore, "&cIndisponível no momento.")
		}
		return ui.Item{
			Slot:     slot,
			Key:      lockedPrefix + entry.ID,
			Material: "GRAY_STAINED_GLASS_PANE",
			Name:     "&8&l" + displayEntry(entry, info),
			Lore:     lore,
			Amount:   1,
		}
	}
	lore := []string{
		fmt.Sprintf("&7Preço: &f%s NDSC", ui.AddThousands(int(entry.Price))),
	}
	if len(ability) > 0 {
		lore = append(lore, "", "&eHabilidade:")
		lore = append(lore, ability...)
	}
	if entry.Description != "" {
		lore = append(lore, "", "&7"+entry.Description)
	}
	lore = append(lore, "")
	if balance >= entry.Price {
		lore = append(lore, "&eClique para escolher e comprar.")
	} else {
		lore = append(lore, fmt.Sprintf("&cFaltam &f%s NDSC&c.",
			ui.AddThousands(int(entry.Price-balance))))
	}
	return ui.Item{
		Slot:     slot,
		Key:      speciesPrefix + entry.ID,
		Material: iconOf(info),
		Name:     "&a&l" + displayEntry(entry, info),
		Lore:     lore,
		Amount:   1,
	}
}

/* ----------------------------------------------------------------- helpers */

// abilityLore wraps the technical ability text into short, prefixed lore lines.
func abilityLore(ability string) []string {
	ability = strings.TrimSpace(ability)
	if ability == "" {
		return nil
	}
	words := strings.Fields(ability)
	if len(words) == 0 {
		return nil
	}
	const width = 38
	lines := make([]string, 0, 4)
	line := ""
	flush := func() {
		if line != "" {
			lines = append(lines, "&7"+line)
			line = ""
		}
	}
	for _, word := range words {
		if line == "" {
			line = word
			continue
		}
		if len([]rune(line))+1+len([]rune(word)) > width {
			flush()
			line = word
			continue
		}
		line += " " + word
	}
	flush()
	return lines
}

func speciesInfo(catalog []ui.PetSpecies, id string) (ui.PetSpecies, bool) {
	for _, species := range catalog {
		if species.ID == id {
			return species, true
		}
	}
	return ui.PetSpecies{}, false
}

func speciesOwned(pets []ui.Pet, species string) bool {
	for _, pet := range pets {
		if pet.Species == species {
			return true
		}
	}
	return false
}

func petByID(pets []ui.Pet, id string) (ui.Pet, bool) {
	for _, pet := range pets {
		if pet.ID == id {
			return pet, true
		}
	}
	return ui.Pet{}, false
}

func ownerByName(roster []ui.PetOwner, name string) (ui.PetOwner, bool) {
	for _, player := range roster {
		if strings.EqualFold(player.Name, name) {
			return player, true
		}
	}
	return ui.PetOwner{}, false
}

func inRoster(roster []ui.PetOwner, name string) bool {
	_, ok := ownerByName(roster, name)
	return ok
}

func petDisplay(pet ui.Pet) string {
	if pet.DisplayName != "" {
		return pet.DisplayName
	}
	if pet.Name != "" {
		return pet.Name
	}
	if pet.Species != "" {
		return pet.Species
	}
	return "Pet"
}

func displayEntry(entry Entry, info ui.PetSpecies) string {
	if entry.DisplayName != "" {
		return entry.DisplayName
	}
	if info.Name != "" {
		return info.Name
	}
	return entry.ID
}

func displaySpecies(catalog []ui.PetSpecies, id string) string {
	if info, ok := speciesInfo(catalog, id); ok && info.Name != "" {
		return info.Name
	}
	return id
}

func iconOf(info ui.PetSpecies) string {
	if info.Icon != "" {
		return info.Icon
	}
	return "BONE"
}

func listSlots(screen ui.Screen) []int {
	if len(screen.ListSlots) > 0 {
		return screen.ListSlots
	}
	return ui.DefaultListSlots(screen.Size)
}

func clampPage(page, pages int) int {
	if page < 1 {
		return 1
	}
	if pages > 0 && page > pages {
		return pages
	}
	return page
}

func notice(slots []int, title string, lore ...string) ui.Item {
	slot := 22
	if len(slots) > 0 {
		slot = slots[len(slots)/2]
	}
	return ui.Item{
		Slot:     slot,
		Key:      "pets.notice",
		Material: "PAPER",
		Name:     "&f&l" + title,
		Lore:     lore,
		Amount:   1,
	}
}

// albumOrigin splits the album slug into the /nds-origin flag and the page
// number. The NPC route uses ""/numeric slugs; the /nds route uses "@nds" and
// "@nds:<page>".
func albumOrigin(slug string) (fromNds bool, pageRaw string) {
	if slug == ndsAlbumSlug {
		return true, ""
	}
	if rest, ok := strings.CutPrefix(slug, ndsAlbumSlug+":"); ok {
		return true, rest
	}
	return false, slug
}

func fromNdsAlbum(slug string) bool {
	fromNds, _ := albumOrigin(slug)
	return fromNds
}

// manageSlug returns whether the manage screen was opened from the /nds
// album and the real pet id after the origin prefix.
func manageSlug(slug string) (fromNds bool, petID string) {
	if rest, ok := strings.CutPrefix(slug, ndsAlbumSlug+":"); ok {
		return true, rest
	}
	return false, slug
}

func fromNdsManage(slug string) bool {
	fromNds, _ := manageSlug(slug)
	return fromNds
}

// pagerScreen resolves the shared ‹ › pager keys into the next screen id.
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
	case strings.HasPrefix(key, screenAlbum+"."):
		fromNds, pageRaw := albumOrigin(req.Slug)
		pages := pageCount(len(req.Pets.Owned), perPage)
		page := clampPage(ui.PageOf(pageRaw), pages) + step
		page = clampPage(page, pages)
		if fromNds {
			if page <= 1 {
				return screenAlbum + ":" + ndsAlbumSlug, true
			}
			return fmt.Sprintf("%s:%s:%d", screenAlbum, ndsAlbumSlug, page), true
		}
		return fmt.Sprintf("%s:%d", screenAlbum, page), true
	case strings.HasPrefix(key, screenAdmin+"."):
		// Only the roster pages; the other admin slugs carry their own pager.
		if req.Slug == "" || (strings.HasPrefix(req.Slug, "@") && !strings.HasPrefix(req.Slug, "@catalog") && !strings.HasPrefix(req.Slug, "@give")) {
			pages := pageCount(len(req.Pets.Roster), perPage)
			page := clampPage(ui.PageOf(strings.TrimPrefix(req.Slug, "@")), pages) + step
			page = clampPage(page, pages)
			return fmt.Sprintf("%s:@%d", screenAdmin, page), true
		}
	}
	return "", false
}

func bandSize(req menu.Request) int {
	if req.Screen0.Size >= 9 {
		if len(req.Screen0.ListSlots) > 0 {
			return len(req.Screen0.ListSlots)
		}
		return ui.ListCapacity(req.Screen0.Size)
	}
	return ui.ListCapacity(54)
}

func pageCount(n, perPage int) int {
	if perPage < 1 {
		return 1
	}
	pages := (n + perPage - 1) / perPage
	if pages < 1 {
		return 1
	}
	return pages
}
