// Package toggles draws the admin panel's module screen and answers the
// toggle clicks.
//
// The screen is one row per module, ON first then OFF, always alphabetical —
// no pagination needed at eight modules, and the state travels in the LOOK
// (dye color, name color, glow) so an admin sees the whole switchboard in one
// glance.
package toggles

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/domain/menu"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/shared/cqrs"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/shared/ui"
)

// ItemKeyPrefix + module is one switch row; the kernel resolves it to the
// toggle action before the database is consulted (these rows do not exist in
// `screen_items`).
const ItemKeyPrefix = "toggles.item."

// ActionToggle flips one module. The module name travels in the Ref.
const ActionToggle = "module_toggle"

// ActionStop is the emergency stop of the whole NDS. It has no Ref: there is
// only one thing to stop.
const ActionStop = "maintenance_toggle"

// masterItemKey is the first row of the switchboard. It is checked BEFORE the
// ItemKeyPrefix, or the generic branch would read "master" as a module name.
const masterItemKey = "toggles.master"

// ModuleNames is the closed list of what the switchboard shows. Order is the
// screen's order: the toggleable features first, then the infrastructure that
// stays on (listed for visibility, not clickable).
type ModuleNames struct {
	Toggleable []string
	Always     []string
}

// Labels is the friendly face of each module id. The ids are the modules'
// Name() values — the same strings the kernel asks the flags for.
var Labels = map[string]string{
	"poll":          "Enquetes",
	"shop":          "Loja",
	"storage":       "Baú virtual",
	"shelf":         "Prateleira de venda",
	"voice":         "Voz",
	"statistics":    "Perfil e placar",
	"ledger":        "Extrato",
	"inbox":         "Caixa de entrada",
	"professions":   "Profissões",
	"hearts":        "Corações",
	"pix":           "Pix",
	"ndscoin":       "NDSCoin",
	"contracts":     "Contratos do vilarejo",
	"guilds":        "Guildas",
	"notifications": "Notificações",
	"pets":          "Pets",
	"changelog":     "Mural de avisos",
	"icon":          "Ícones",
	"toggles":       "Módulos",
}

// knownModules is the switchboard's census: everything the compose() registers.
var knownModules = ModuleNames{
	Toggleable: []string{"poll", "shop", "storage", "shelf", "voice", "statistics",
		"professions", "ledger", "inbox", "hearts", "pix", "ndscoin", "contracts",
		"guilds", "notifications", "pets", "changelog"},
	Always: []string{"icon", "toggles"},
}

// label falls back to the raw id for a module this file forgot to label — a
// future module must never show as a bare uuid in the admin panel.
func label(module string) string {
	if name, ok := Labels[module]; ok {
		return name
	}
	return module
}

// Module plugs the switchboard into the screen kernel. It IS the kernel's
// Flags source: one object answers both roles, so the panel and the
// enforcement read the same rows.
type Module struct {
	repo *Repo
}

// NewModule wires the repository.
func NewModule(repo *Repo) *Module { return &Module{repo: repo} }

func (*Module) Name() string { return "toggles" }

func (m *Module) Renderers() map[string]menu.Renderer {
	return map[string]menu.Renderer{
		"admin_modules": m.renderModules,
	}
}

// EnabledModule implements menu.Flags.
func (m *Module) EnabledModule(ctx context.Context, module string) (bool, error) {
	return m.repo.Enabled(ctx, module)
}

// MenusStopped implements menu.KillSwitch: the master row of this switchboard
// is the same state the kernel reads before rendering any screen.
func (m *Module) MenusStopped(ctx context.Context) (bool, error) {
	return m.repo.Maintenance(ctx)
}

// renderModules draws one row per module, ON first then OFF, alphabetical.
// A module with no stored flag counts as ON: a fresh database starts fully
// powered. The FIRST row of the band is the emergency stop of the whole NDS.
func (m *Module) renderModules(ctx context.Context, req menu.Request) (menu.Fragment, error) {
	flags, err := m.repo.All(ctx)
	if err != nil {
		return menu.Fragment{}, err
	}
	stopped, err := m.repo.Maintenance(ctx)
	if err != nil {
		return menu.Fragment{}, err
	}
	on := make([]string, 0, len(knownModules.Toggleable))
	off := make([]string, 0, len(knownModules.Toggleable))
	for _, module := range knownModules.Toggleable {
		if isOn(flags, module) {
			on = append(on, module)
		} else {
			off = append(off, module)
		}
	}
	sort.Strings(on)
	sort.Strings(off)

	slots := listSlots(req.Screen0)
	items := []ui.Item{}
	row := 0
	if len(slots) > 0 {
		items = append(items, masterRow(slots[0], stopped))
		row = 1
	}
	for _, module := range append(on, off...) {
		if row >= len(slots) {
			break
		}
		items = append(items, switchRow(slots[row], module, isOn(flags, module)))
		row++
	}
	for _, module := range knownModules.Always {
		if row >= len(slots) {
			break
		}
		items = append(items, ui.Item{
			Slot:     slots[row],
			Key:      ItemKeyPrefix + "fixed." + module,
			Material: "COMMAND_BLOCK",
			Name:     "&7&l" + label(module),
			Lore: []string{
				"&8Infraestrutura — sempre ligado.",
			},
			Amount: 1,
		})
		row++
	}
	return menu.Fragment{Items: items}, nil
}

// masterRow is the emergency stop above the switchboard: one click stops the
// whole NDS for the players, another brings it back. It is the FIRST row of the
// band, so nobody has to hunt for it in a hurry.
func masterRow(slot int, stopped bool) ui.Item {
	row := ui.Item{
		Slot:     slot,
		Key:      masterItemKey,
		Material: "LEVER",
		Name:     "&a&lNDS no ar",
		Lore: []string{
			"&7Status: &atudo funcionando",
			"",
			"&eClique para PARAR o NDS",
			"&8Os jogadores veem uma tela de",
			"&8manutenção; este painel continua.",
		},
		Amount: 1,
	}
	if stopped {
		row.Material = "REDSTONE_BLOCK"
		row.Name = "&c&lNDS PARADO"
		row.Lore = []string{
			"&7Status: &cmanutenção",
			"",
			"&eClique para religar o NDS.",
			"&8Nada foi apagado: as telas",
			"&8voltam na próxima abertura.",
		}
	}
	return row
}

// switchRow is one line of the switchboard. The look carries the state: lime
// and "ligado" versus gray and "desligado", no lore to read twice.
func switchRow(slot int, module string, enabled bool) ui.Item {
	row := ui.Item{
		Slot:     slot,
		Key:      ItemKeyPrefix + module,
		Material: "LIME_DYE",
		Name:     "&a&l" + label(module),
		Lore: []string{
			"&7Status: &aligado",
			"",
			"&eClique para desligar.",
			"&8As telas do módulo mostram",
			"&8um aviso no lugar das linhas.",
		},
		Amount: 1,
	}
	if !enabled {
		row.Material = "GRAY_DYE"
		row.Name = "&c&l" + label(module)
		row.Lore = []string{
			"&7Status: &cdesligado",
			"",
			"&eClique para ligar de novo.",
			"&8Nada é apagado: os dados",
			"&8do módulo ficam guardados.",
		}
	}
	return row
}

// toggle flips one module and re-renders the switchboard in place.
func (m *Module) toggle(ctx context.Context, req menu.Request, action ui.Action) (ui.Result, []cqrs.Event, error) {
	module := action.Ref
	if !contains(knownModules.Toggleable, module) {
		return ui.Result{OK: false, Message: "&cEsse módulo não tem interruptor."}, nil, nil
	}
	enabled, err := m.repo.Enabled(ctx, module)
	if err != nil {
		return ui.Result{}, nil, err
	}
	if err := m.repo.Set(ctx, module, !enabled); err != nil {
		return ui.Result{}, nil, err
	}
	rendered, err := req.Render(ctx, req.Screen)
	if err != nil {
		return ui.Result{}, nil, err
	}
	message := "&cMódulo desligado: as telas dele mostram um aviso."
	if !enabled {
		message = "&aMódulo ligado de novo."
	}
	return ui.Result{OK: true, Message: message, Open: &rendered}, nil, nil
}

// Actions registers the toggle click.
func (m *Module) Actions() map[string]menu.ActionHandler {
	return map[string]menu.ActionHandler{
		ActionToggle: m.toggle,
		ActionStop:   m.toggleMaintenance,
	}
}

// toggleMaintenance flips the emergency stop and re-renders the switchboard in
// place. Only an admin reaches here: the whole screen family is admin-only, and
// the handler says it again because the action id travels in a click body.
func (m *Module) toggleMaintenance(ctx context.Context, req menu.Request, _ ui.Action) (ui.Result, []cqrs.Event, error) {
	if !req.Admin {
		return ui.Result{OK: false, Message: "&cSó o admin para ou religa o NDS."}, nil, nil
	}
	stopped, err := m.repo.Maintenance(ctx)
	if err != nil {
		return ui.Result{}, nil, err
	}
	if err := m.repo.SetMaintenance(ctx, !stopped); err != nil {
		return ui.Result{}, nil, err
	}
	rendered, err := req.Render(ctx, req.Screen)
	if err != nil {
		return ui.Result{}, nil, err
	}
	message := "&cNDS parado: os jogadores veem a manutenção até você religar."
	if stopped {
		message = "&aNDS de volta ao ar."
	}
	return ui.Result{OK: true, Message: message, Open: &rendered}, nil, nil
}

// ResolveKey turns a switch row click into the toggle action, and answers the
// fixed rows with a sentence.
func (*Module) ResolveKey(_ context.Context, key string, _ menu.Request) (ui.Action, bool) {
	if key == masterItemKey {
		return ui.Action{Type: ActionStop}, true
	}
	if module, ok := strings.CutPrefix(key, ItemKeyPrefix+"fixed."); ok {
		_ = module
		return ui.Action{Type: "message", Text: "&7Esse módulo é parte do sistema."}, true
	}
	if module, ok := strings.CutPrefix(key, ItemKeyPrefix); ok {
		return ui.Action{Type: ActionToggle, Ref: module}, true
	}
	return ui.Action{}, false
}

func (*Module) Prompts() map[string]menu.ActionHandler { return nil }

// Placeholders feeds the header's counters: how many modules are on, out of how
// many exist. They are counts, not a list, so the lore stays curation.
func (m *Module) Placeholders(ctx context.Context, _ menu.Request) (map[string]string, error) {
	flags, err := m.repo.All(ctx)
	if err != nil {
		return nil, err
	}
	total := len(knownModules.Toggleable) + len(knownModules.Always)
	enabled := 0
	for _, module := range append(append([]string{}, knownModules.Toggleable...), knownModules.Always...) {
		if !m.toggleable(module) || isOn(flags, module) {
			enabled++
		}
	}
	return map[string]string{
		"{enabled_modules}": fmt.Sprintf("%d", enabled),
		"{total_modules}":   fmt.Sprintf("%d", total),
	}, nil
}

// toggleable reports whether a module has a switch (infrastructure is always
// on, so it always counts as enabled).
func (*Module) toggleable(module string) bool {
	return contains(knownModules.Toggleable, module)
}

// isOn reads a stored flag with the default of the table: no row means ON.
func isOn(flags map[string]bool, module string) bool {
	on, stored := flags[module]
	return !stored || on
}

// listSlots is the screen's list band; the same contract the shop uses.
func listSlots(screen ui.Screen) []int {
	if len(screen.ListSlots) > 0 {
		return screen.ListSlots
	}
	return ui.DefaultListSlots(screen.Size)
}

func contains(list []string, want string) bool {
	for _, have := range list {
		if have == want {
			return true
		}
	}
	return false
}
