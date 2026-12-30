// Package icon owns the system icons the admin can swap at runtime: the editor
// screen (`admin_icons`), the catalog of swappable ids and the action that
// turns "the item in the admin's hand" into an override row.
//
// ## What an icon override changes
//
// ONLY the material and the banner layers. The name, the lore and the position
// of every control keep coming from the seed, so the menus stay identical for
// everybody — the admin changes what the item LOOKS like, never what it SAYS or
// does.
//
// ## The kernel applies, this package defines
//
// Rendering an override is the menu kernel's job (one overlay pass over every
// screen, in `menu.renderScreen`). This package defines WHICH ids exist, their
// defaults, and the editor where the admin applies them.
package icon

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/domain/menu"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/shared/cqrs"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/shared/ui"
)

// overrideMaterialRe is what a usable icon material looks like: a vanilla
// registry name (PLAYER_HEAD, BLACK_BANNER). The click payload rides the
// plugin's word, and a crafted or buggy payload must never write a material
// that ERASES a control: blank and AIR render as an EMPTY slot — the button
// leaves the screen while its click keeps existing. Everything else the plugin
// cannot draw degrades to a BARRIER, which keeps the button visible.
var overrideMaterialRe = regexp.MustCompile(`^[A-Z][A-Z0-9_]+$`)

// validOverrideMaterial reports whether the material keeps the item ON the
// screen. AIR is not a look, it is an absence.
func validOverrideMaterial(material string) bool {
	return material != "AIR" && overrideMaterialRe.MatchString(material)
}

const (
	// ActionSet applies (held item) or resets (empty hand) one catalog id.
	ActionSet = "icon_set"

	// ActionResetAll wipes every override at once (the "Restaurar tudo"
	// button). A click, not 47 resets by hand.
	ActionResetAll = "icon_reset_all"

	// ActionPage turns the editor's ‹ › arrows into screen ids, the same
	// navigation the shop and Forbes use: no state, the page lives in the id.
	ActionPage = "icon_page"

	// catalogPrefix is the click key of an editor item: `icon.<id>`. The
	// catalog is DERIVED (never stored in screen_items), so a new id needs no
	// database edit — and no slot can go stale.
	catalogPrefix = "icon."

	editorScreen = "admin_icons"
)

// catalogEntry is one swappable icon: its id, where it appears and its DEFAULT
// look. The defaults are the same consts and pattern tables every screen uses,
// so "reset" and "never configured" are always the same item.
type catalogEntry struct {
	Key  string
	Name string
	// Where is the lore that says WHERE the icon shows up.
	Where    []string
	Material string
	// Patterns builds the default banner layers; nil for plain items.
	Patterns func() []ui.BannerPattern
}

// catalog is the closed list of configurable ids. Ids for the MAIN MENU equal
// the item keys (`main.profile`), which is what makes the kernel's exact-key
// rule resolve them with no extra mapping.
var catalog = []catalogEntry{
	{
		Key: "back", Name: "Voltar", Material: ui.ControlBackMaterial,
		Patterns: func() []ui.BannerPattern { return ui.ControlBannerPatterns("back") },
		Where: []string{
			"&7Todos os botões Voltar:",
			"&7loja, prateleira, enquetes, perfil...",
		},
	},
	{
		Key: "close", Name: "Fechar", Material: ui.ControlCloseMaterial,
		Patterns: func() []ui.BannerPattern { return ui.ControlBannerPatterns("close") },
		Where:    []string{"&7Todos os botões Fechar."},
	},
	{
		Key: "confirm", Name: "Confirmar", Material: ui.ControlConfirmMaterial,
		Patterns: func() []ui.BannerPattern { return ui.ControlBannerPatterns("confirm") },
		Where: []string{
			"&7Confirmar preço (prateleira)",
			"&7e confirmar compra (loja).",
		},
	},
	{
		Key: "delete", Name: "Apagar", Material: ui.ControlDeleteMaterial,
		Patterns: func() []ui.BannerPattern { return ui.ControlBannerPatterns("delete") },
		Where: []string{
			"&7Apagar dígito nos teclados",
			"&7de preço e de compra.",
		},
	},
	{
		Key: "pager.prev", Name: "Página anterior", Material: ui.ControlBackMaterial,
		Patterns: func() []ui.BannerPattern { return ui.ControlBannerPatterns("pager.prev") },
		Where:    []string{"&7As setas ‹ de paginação:", "&7enquetes, loja, admin, Forbes..."},
	},
	{
		Key: "pager.next", Name: "Página seguinte", Material: ui.ControlBackMaterial,
		Patterns: func() []ui.BannerPattern { return ui.ControlBannerPatterns("pager.next") },
		Where:    []string{"&7As setas › de paginação:", "&7enquetes, loja, admin, Forbes..."},
	},
	digitEntry("0"), digitEntry("1"), digitEntry("2"), digitEntry("3"), digitEntry("4"),
	digitEntry("5"), digitEntry("6"), digitEntry("7"), digitEntry("8"), digitEntry("9"),
	{
		Key: "main.profile", Name: "Meu perfil", Material: "PLAYER_HEAD",
		Where: []string{"&7O botão Meu perfil no menu principal."},
	},
	{
		Key: "main.polls", Name: "Enquetes", Material: "EMERALD",
		Where: []string{"&7O botão Enquetes no menu principal."},
	},
	{
		Key: "main.shop", Name: "Loja", Material: "GOLD_INGOT",
		Where: []string{"&7O botão Loja no menu principal."},
	},
	{
		Key: "shop.mine", Name: "Minha loja", Material: "PLAYER_HEAD",
		Where: []string{"&7O botão Minha Loja da loja."},
	},
	{
		Key: "main.storage", Name: "Baú virtual", Material: "ENDER_CHEST",
		Where: []string{"&7O botão Baú virtual no menu principal."},
	},
	{
		Key: "main.professions", Name: "Profissões", Material: "IRON_PICKAXE",
		Where: []string{"&7O botão Profissões no menu principal."},
	},
	{
		Key: "main.ranks", Name: "Placar", Material: "GOLD_BLOCK",
		Where: []string{"&7O botão Placar no menu principal."},
	},
	{
		Key: "main.notifications", Name: "Notificações", Material: "BELL",
		Where: []string{"&7O botão Notificações", "&7no menu principal."},
	},
	// The poll OWNER row (slots 46..50): only the owner or an admin sees them,
	// but they are as swappable as any control. The default look of the hide
	// toggle is the "contagem visível" state; the slot swaps BOTH states.
	{
		Key: "poll.add", Name: "Adicionar opção", Material: "WRITABLE_BOOK",
		Where: []string{"&7O botão Adicionar opção", "&7de uma enquete sua."},
	},
	{
		Key: "poll.hide", Name: "Contagem de votos", Material: "LIME_DYE",
		Where: []string{
			"&7O botão de esconder/mostrar",
			"&7a contagem de uma enquete sua.",
		},
	},
	{
		Key: "poll.extend.24h", Name: "Prazo: +1 dia", Material: "CLOCK",
		Where: []string{"&7O botão de estender o prazo", "&7em 1 dia."},
	},
	{
		Key: "poll.extend.168h", Name: "Prazo: +7 dias", Material: "CLOCK",
		Where: []string{"&7O botão de estender o prazo", "&7em 7 dias."},
	},
	{
		Key: "poll.delete", Name: "Apagar enquete", Material: "RED_DYE",
		Where: []string{"&7O botão de apagar uma", "&7enquete sua."},
	},
	// The NDSCoin root: the balance, the Pix door and the daily missions.
	{
		Key: "main.ndscoin", Name: "NDSCoin", Material: "GOLD_INGOT",
		Where: []string{"&7O botão NDSCoin no menu principal", "&7e o saldo da tela da moeda."},
	},
	{
		Key: "shop.chest", Name: "Vender item", Material: "HOPPER",
		Where: []string{"&7O botão Vender item", "&7na loja."},
	},
	// The money ranking moved out of the shop: it is one door of the Placar.
	{
		Key: "ranks.forbes", Name: "Ranking de NDSCoins", Material: "GOLD_BLOCK",
		Where: []string{"&7O botão do ranking de", "&7NDSCoins no Placar."},
	},
	// The voice screens: four stable keys, two states each for the first two.
	// Like poll.hide, one id swaps BOTH looks of the slot.
	{
		Key: "voice.start", Name: "Iniciar voice", Material: "GOAT_HORN",
		Where: []string{"&7O botão Iniciar voice", "&7na tela de voz."},
	},
	{
		Key: "voice.stop", Name: "Parar voice", Material: "REDSTONE_BLOCK",
		Where: []string{"&7O botão Parar voice", "&7na tela de voz."},
	},
	{
		Key: "voice.groups", Name: "Juntar a um grupo", Material: "BELL",
		Where: []string{"&7O botão Juntar a um grupo", "&7na tela de voz."},
	},
	{
		Key: "voice.leave", Name: "Sair do grupo", Material: "OAK_DOOR",
		Where: []string{"&7O botão Sair do grupo", "&7na tela de voz."},
	},
	// The admin panel's "Ícones" button closes page 1 (36 ids); the profile
	// statistics that follow are all seed rows with stable keys.
	{
		Key: "admin.polls", Name: "Enquetes (admin)", Material: "EMERALD",
		Where: []string{"&7O botão Enquetes", "&7na central do admin."},
	},
	{
		Key: "admin.modules", Name: "Módulos (admin)", Material: "COMMAND_BLOCK",
		Where: []string{"&7O botão Módulos", "&7na central do admin."},
	},
	{
		Key: "admin.icons", Name: "Ícones", Material: "NAME_TAG",
		Where: []string{"&7O botão Ícones na central do admin."},
	},
	{
		Key: "profile.playtime", Name: "Tempo jogado", Material: "CLOCK",
		Where: []string{"&7O botão Tempo jogado no perfil."},
	},
	{
		Key: "profile.mobs", Name: "Mobs mortos", Material: "IRON_SWORD",
		Where: []string{"&7O botão Mobs mortos no perfil."},
	},
	{
		Key: "profile.blocks", Name: "Blocos minerados", Material: "DIAMOND_PICKAXE",
		Where: []string{"&7O botão Blocos minerados no perfil."},
	},
	{
		Key: "profile.items", Name: "Itens usados", Material: "BRICKS",
		Where: []string{"&7O botão Itens usados no perfil."},
	},
	{
		Key: "profile.deaths", Name: "Mortes", Material: "SKELETON_SKULL",
		Where: []string{"&7O botão Mortes no perfil."},
	},
	{
		Key: "profile.distance", Name: "Distância andada", Material: "LEATHER_BOOTS",
		Where: []string{"&7O botão Distância andada no perfil."},
	},
	{
		Key: "profile.pvp", Name: "Jogadores mortos", Material: "NETHERITE_SWORD",
		Where: []string{"&7O botão Jogadores mortos no perfil."},
	},
	{
		Key: "profile.ledger", Name: "Extrato", Material: "BOOK",
		Where: []string{"&7O botão Extrato no perfil."},
	},
	{
		Key: "main.voice", Name: "Voice Mobile", Material: "NOTE_BLOCK",
		Where: []string{"&7O botão Voice Mobile no menu principal."},
	},
}

// digitEntry builds one keypad digit id. The digits' item keys are dynamic
// (`shelf_price:<id>:25:5`), so the KERNEL resolves them by the `Icon` field
// the keypads draw, not by key.
func digitEntry(digit string) catalogEntry {
	return catalogEntry{
		Key: "digit." + digit, Name: "Dígito " + digit, Material: ui.ControlDigitMaterial,
		Patterns: func() []ui.BannerPattern { return ui.DigitBannerPatterns(digit) },
		Where: []string{
			"&7O número " + digit + " nos teclados",
			"&7de preço e de compra.",
		},
	}
}

// catalogByKey indexes the catalog for the action guard and the renderer.
var catalogByKey = func() map[string]catalogEntry {
	out := make(map[string]catalogEntry, len(catalog))
	for _, entry := range catalog {
		out[entry.Key] = entry
	}
	return out
}()

// Module plugs the icon editor into the screen kernel.
type Module struct {
	repo *Repo
}

// NewModule wires the repository.
func NewModule(repo *Repo) *Module {
	return &Module{repo: repo}
}

func (*Module) Name() string { return "icon" }

/* --------------------------------------------------------------- renderers */

func (m *Module) Renderers() map[string]menu.Renderer {
	return map[string]menu.Renderer{
		editorScreen: m.renderEditor,
	}
}

// renderEditor draws one item per catalog id, in the SAME look it currently
// renders (default or override). The item the admin sees is the item everybody
// gets: click it while holding something and that something replaces it.
//
// The page lives in the screen slug (`admin_icons:2`), exactly like the shop
// and the Forbes — no state stored anywhere.
func (m *Module) renderEditor(ctx context.Context, req menu.Request) (menu.Fragment, error) {
	overrides, err := m.repo.IconOverrides(ctx)
	if err != nil {
		return menu.Fragment{}, err
	}
	changes, err := m.repo.LatestChange(ctx)
	if err != nil {
		return menu.Fragment{}, err
	}

	page := ui.PageOf(req.Slug)
	// The page size is the SCREEN's own capacity, so the editor follows the band
	// the rest of the server uses (seven centred columns) instead of a constant
	// that would need editing the day the band changes.
	start, end, pages, slots := ui.PageBand(req.Screen0.ListSlots, req.Screen0.Size, len(catalog), page)
	pageItems := catalog[start:end]

	items := make([]ui.Item, 0, len(pageItems)+3)
	for i, entry := range pageItems {
		item := ui.Item{
			Slot:     slots[i],
			Key:      catalogPrefix + entry.Key,
			Icon:     entry.Key,
			Material: entry.Material,
			Name:     "&f&l" + entry.Name,
			Lore:     append(append([]string{}, entry.Where...), ""),
		}
		if entry.Patterns != nil {
			item.BannerPatterns = entry.Patterns()
		}
		if _, custom := overrides[entry.Key]; custom {
			// The glow marks what was overridden: the admin sees, without
			// opening anything, which ids no longer look like the default.
			item.Glow = true
			item.Lore = append(item.Lore, "&aÍcone personalizado.")
			// The audit is WHO applied this look and when — the lore of the
			// trail, so a look nobody likes has a name attached.
			if change, ok := changes[entry.Key]; ok {
				item.Lore = append(item.Lore,
					"&7por &f"+change.Actor+"&7 em "+change.At.Format("02/01 15:04")+".")
			}
			item.Lore = append(item.Lore,
				"",
				"&eClique com outro item para trocar,",
				"&eou com a mão vazia para resetar.")
		} else {
			item.Lore = append(item.Lore,
				"&7Ícone padrão do servidor.",
				"&eSegure o item na mão e clique",
				"&epara aplicá-lo; mão vazia reseta.")
		}
		items = append(items, item)
	}
	items = append(items, ui.Pager(page, pages, editorScreen)...)
	return menu.Fragment{Items: items}, nil
}

/* ----------------------------------------------------------------- actions */

func (m *Module) Actions() map[string]menu.ActionHandler {
	return map[string]menu.ActionHandler{
		ActionSet:      m.set,
		ActionResetAll: m.resetAll,
		ActionPage:     m.turnPage,
	}
}

func (*Module) Prompts() map[string]menu.ActionHandler { return nil }

// ResolveKey recognizes the derived catalog keys (`icon.back`) before the
// database is consulted: the catalog lives in this file, not in screen_items.
// The editor's own controls (page arrows, reset-all) ride the same rule.
func (*Module) ResolveKey(_ context.Context, key string, _ menu.Request) (ui.Action, bool) {
	if ref, ok := strings.CutPrefix(key, catalogPrefix); ok {
		return ui.Action{Type: ActionSet, Ref: ref}, true
	}
	switch key {
	case "admin_icons.reset_all":
		return ui.Action{Type: ActionResetAll}, true
	case editorScreen + ".page.prev", editorScreen + ".page.next":
		delta := +1
		if strings.HasSuffix(key, ".prev") {
			delta = -1
		}
		return ui.Action{Type: ActionPage, Ref: strconv.Itoa(delta)}, true
	}
	return ui.Action{}, false
}

func (*Module) Placeholders(context.Context, menu.Request) (map[string]string, error) {
	return nil, nil
}

// set applies or resets one icon. The HELD item rides every click the plugin
// sends: the same flow that deposits into the chest sets an icon — no new
// protocol, no upload endpoint.
func (m *Module) set(ctx context.Context, req menu.Request, action ui.Action) (ui.Result, []cqrs.Event, error) {
	if !req.Admin {
		return ui.Result{OK: false, Message: "&cVocê não tem permissão para isso."}, nil, nil
	}
	entry, known := catalogByKey[action.Ref]
	if !known {
		return ui.Result{OK: false, Message: "&cEsse ícone não existe no catálogo."}, nil, nil
	}

	var message, sound string
	switch {
	case req.Held == nil:
		// Empty hand = reset. There is no "unconfigured" marker to fake: the
		// kernel falls back to the defaults when the row is missing.
		if err := m.repo.Delete(ctx, action.Ref, req.Player); err != nil {
			return ui.Result{}, nil, err
		}
		message = "&7Ícone &f" + entry.Name + "&7 voltou ao padrão."
		sound = ui.SoundReset
	default:
		// The held material is the plugin's word about what the admin held.
		// A material that renders EMPTY (blank, AIR) would take the control
		// OFF every screen — the one thing an override must never do. Reject
		// it at the door, before the row exists.
		material := strings.ToUpper(strings.TrimSpace(req.Held.Material))
		if !validOverrideMaterial(material) {
			return ui.Result{OK: false, Message: "&cEsse item não serve de ícone: escolha algo visível."}, nil, nil
		}
		if err := m.repo.Set(ctx, action.Ref, material, req.Held.BannerPatterns, req.Player); err != nil {
			return ui.Result{}, nil, err
		}
		message = "&aÍcone &f" + entry.Name + "&a aplicado para todo o servidor."
		sound = ui.SoundApply
	}

	// Redraw the editor so the glow and the look show the new state without a
	// second click.
	rendered, err := req.Render(ctx, editorScreen)
	if err != nil {
		return ui.Result{}, nil, err
	}
	return ui.Result{OK: true, Message: message, Sound: sound, Open: &rendered}, nil, nil
}

// resetAll wipes every override at once. Admin-guarded like everything else in
// the editor; the seed lore says what the button does in plain words.
func (m *Module) resetAll(ctx context.Context, req menu.Request, _ ui.Action) (ui.Result, []cqrs.Event, error) {
	if !req.Admin {
		return ui.Result{OK: false, Message: "&cVocê não tem permissão para isso."}, nil, nil
	}
	if err := m.repo.ResetAll(ctx, req.Player); err != nil {
		return ui.Result{}, nil, err
	}
	rendered, err := req.Render(ctx, editorScreen)
	if err != nil {
		return ui.Result{}, nil, err
	}
	return ui.Result{
		OK:      true,
		Message: "&7Todos os ícones voltaram ao padrão.",
		Sound:   ui.SoundReset,
		Open:    &rendered,
	}, nil, nil
}

// turnPage is the ‹ › navigation of the editor. It reuses the shop/Forbes
// rule: the page lives in the screen id, the click builds the neighboring id.
func (m *Module) turnPage(ctx context.Context, req menu.Request, action ui.Action) (ui.Result, []cqrs.Event, error) {
	if !req.Admin {
		return ui.Result{OK: false, Message: "&cVocê não tem permissão para isso."}, nil, nil
	}
	delta := 0
	if _, err := fmt.Sscanf(action.Ref, "%d", &delta); err != nil {
		return ui.Result{OK: false, Message: "&cPágina inválida."}, nil, nil
	}
	page := ui.PageOf(req.Slug) + delta
	if page < 1 {
		page = 1
	}
	rendered, err := req.Render(ctx, fmt.Sprintf("%s:%d", editorScreen, page))
	if err != nil {
		return ui.Result{}, nil, err
	}
	return ui.Result{OK: true, Open: &rendered}, nil, nil
}
