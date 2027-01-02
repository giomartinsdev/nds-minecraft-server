// Package menu is the screen kernel: it loads a template from the database,
// asks the domain module that owns its renderer to fill it, applies
// placeholders, and turns a click into a result.
//
// ## Why the plugin keeps no state
//
// Every click response that opens a menu carries the WHOLE menu. The plugin has
// no cache and does not know what a "current menu" is: it draws what arrived.
// Editing the database therefore changes the next click for everyone, and a
// server restart leaves nobody stuck on a stale screen.
//
// ## One template, N polls
//
// The screen of every poll is `screens.id = 'poll'`. The id the plugin
// asks for (`poll:<slug>`) says WHICH poll to fill, so registering a new
// poll needs no new screen — neither in the database nor in the jar.
//
// ## Modules
//
// A domain module (poll, statistics, voice) contributes renderers, action
// handlers, prompt handlers, key resolvers and placeholder values. This package
// knows the protocol; the modules know their domain.
package menu

import (
	"context"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/shared/cqrs"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/shared/errs"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/shared/ui"
)

// Store reads the screen templates.
type Store interface {
	Screen(ctx context.Context, id string) (ui.Screen, []ui.Item, error)
	ItemAction(ctx context.Context, screenID string, slot int) (ui.Action, error)
	ItemActionByKey(ctx context.Context, screenID, key string) (ui.Action, error)
}

// Request is everything a module needs to render or act on a screen.
type Request struct {
	// Screen is the raw id the plugin asked for, including any suffix.
	Screen string
	// Base is the template id that exists in the database.
	Base string
	// Slug is the suffix of the screen id (the poll slug, the voice group
	// UUID); empty when there is none.
	Slug    string
	Screen0 ui.Screen
	Player  ui.Player
	Admin   bool
	Stats   ui.Stats
	Voice   ui.VoiceState
	// Professions is the portrait the professions plugin sent: who the viewer is
	// in the profession system, the catalog and (on the ranking screen) everybody
	// else. It arrives in the request like Stats does, because the API cannot read
	// the world — and the menu is only a renderer of what the plugin knows.
	Professions ui.Professions
	// Hearts is the collection portrait the hearts plugin sent: the catalog,
	// what the viewer owns and the online roster. Same reason as Professions —
	// the API cannot read the world, it only draws what arrived.
	Hearts ui.Hearts
	// Pets is the pet portrait the FreeMinecraftModels bridge sent: the viewer's
	// collection, the live species catalog and the online roster. Same rule as
	// Hearts: the API only draws what arrived.
	Pets ui.Pets
	// Materials is the plugin's item catalog on shop_order screens.
	Materials []ui.Material
	Now       time.Time
	// Held is the item the player is offering (the plugin serialized what is in
	// the hand). It rides the click, never a separate upload: the item and the
	// intention arrive together or not at all.
	Held *ui.HeldItem
	// Chest carries the stacks deposited in a temporary chest when the plugin
	// sends a confirm/cancel click for that chest.
	Chest []ui.ChestItem
	// Render renders another screen for the SAME player, so a module can
	// redraw what the click came from without owning a second copy of the
	// kernel's rules (placeholders, merge, admin check).
	Render func(ctx context.Context, screenID string) (ui.Render, error)
}

// Fragment is what a renderer contributes to a screen.
type Fragment struct {
	// Title overrides the template title when non-empty.
	Title string
	Items []ui.Item
}

// Renderer fills one renderer name.
type Renderer func(ctx context.Context, req Request) (Fragment, error)

// ActionHandler runs one action type or one prompt id.
type ActionHandler func(ctx context.Context, req Request, action ui.Action) (ui.Result, []cqrs.Event, error)

// IconSource supplies the runtime icon overrides the kernel applies over every
// screen. It is a structural interface so the icon package can implement it
// without importing the kernel.
type IconSource interface {
	IconOverrides(ctx context.Context) (map[string]ui.IconOverride, error)
}

// Flags asks whether one module is on. It is optional: nil means every module
// is always on. The toggles module implements it — the admin panel flips the
// flags at runtime, and the kernel consults them on every render and click, so
// turning a module off needs no deploy.
type Flags interface {
	EnabledModule(ctx context.Context, module string) (bool, error)
}

// KillSwitch is the emergency stop of the whole NDS: while it answers stopped,
// every screen a player asks for is replaced by the maintenance board and every
// click is refused. The admin is exempt on purpose — the panel is the way back,
// and locking the admin out with the players would turn a maintenance stop into
// an outage that only a SQL console could undo.
type KillSwitch interface {
	MenusStopped(ctx context.Context) (bool, error)
}

// Module is one domain plugged into the screen kernel.
type Module interface {
	// Name identifies the module in logs.
	Name() string
	// Renderers maps a `screens.renderer` value to its implementation.
	Renderers() map[string]Renderer
	// Actions maps an action type to its handler.
	Actions() map[string]ActionHandler
	// Prompts maps a prompt id to its handler. The text typed in chat is in
	// Request, and the prompt id in Action.Type.
	Prompts() map[string]ActionHandler
	// ResolveKey recognizes a derived key (one the module draws but the
	// database does not store) before the database is consulted.
	ResolveKey(ctx context.Context, key string, req Request) (ui.Action, bool)
	// Placeholders returns the `{name}` values this module can resolve for the
	// screen. It is only called when an item actually contains `{`.
	Placeholders(ctx context.Context, req Request) (map[string]string, error)
}

// actionModuleOff is the answer to a click on a key whose module is off. It is
// internal to the kernel: the item is already gone from new renders, so the only
// way here is a menu opened BEFORE the admin flipped the switch.
const actionModuleOff = "menu_module_off"

// Service is the screen kernel.
type Service struct {
	store     Store
	log       *slog.Logger
	now       func() time.Time
	renderers map[string]rendererEntry
	actions   map[string]actionEntry
	prompts   map[string]actionEntry
	modules   []Module
	// icons is optional: nil means no runtime overrides and the defaults of
	// `ui.go` render untouched. It is a read applied in ONE pass over every
	// screen (renderScreen), never per module.
	icons IconSource
	// flags is optional: nil means every module is always on. Consulted per
	// render and per click, so a flip in the admin panel applies on the very
	// next screen.
	flags Flags
	// stopped is optional: nil means the NDS never stops. The emergency stop
	// sits ABOVE the module flags — it answers for every screen at once, and
	// the stored module state is untouched while it is on.
	stopped KillSwitch
	// hidden are the seed rows a DISABLED module removes from a screen, per
	// screen base id. It exists because some features' buttons are seed rows
	// whose ACTION lives in `screen_items` (hearts is one: the menu plugin
	// resolves the key before the API is ever called). Deleting the row would be
	// a migration; filtering it here is a switch.
	hidden map[string][]Hidden
	// placeholders are consulted in module order: cheap values first.
	placeholders []Module
	// roster remembers the last online roster each player's client sent. The
	// click that opens the Pix comes from a screen that draws no hearts and
	// therefore carries no roster; without this the recipient list would be
	// empty on a server full of players. It is still the plugin's list, from a
	// click ago — never a second source of truth.
	roster *rosterMemory
}

// Hidden is one seed key a module owns. The kernel drops it from the render
// while `Module` is off and keeps it otherwise.
type Hidden struct {
	Key    string
	Module string
}

type rendererEntry struct {
	module string
	fn     Renderer
}

// actionEntry remembers WHICH module registered an action or a prompt: a
// disabled module refuses its clicks with a sentence instead of silently doing
// nothing (a silent click looks like a bug in the game).
type actionEntry struct {
	module string
	fn     ActionHandler
}

// Deps are the service dependencies.
type Deps struct {
	Store   Store
	Log     *slog.Logger
	Now     func() time.Time
	Modules []Module
	// Icons is the runtime icon override source. Optional: nil keeps every
	// screen on the defaults of `ui.go`.
	Icons IconSource
	// Flags is the module on/off source (the admin panel's toggles). Optional:
	// nil keeps every module always on.
	Flags Flags
	// Stopped is the emergency stop. Optional: nil means the NDS never stops.
	Stopped KillSwitch
	// Hidden lists, per screen BASE id, the seed keys a module owns and hides
	// while that module is off. Optional and purely additive: nothing is
	// deleted, and an entry under a module that is never turned off behaves as
	// if it were not listed.
	Hidden map[string][]Hidden
}

// New builds the kernel. Rendering and click handling are registered on the bus
// by the caller (main), which is what makes this a query and a command.
func New(deps Deps) *Service {
	service := &Service{
		store:     deps.Store,
		log:       deps.Log,
		now:       deps.Now,
		icons:     deps.Icons,
		flags:     deps.Flags,
		stopped:   deps.Stopped,
		renderers: make(map[string]rendererEntry),
		actions:   make(map[string]actionEntry),
		prompts:   make(map[string]actionEntry),
		modules:   deps.Modules,
		hidden:    deps.Hidden,
		roster:    newRosterMemory(rosterTTL),
	}
	if service.now == nil {
		service.now = time.Now
	}
	for _, module := range deps.Modules {
		for name, renderer := range module.Renderers() {
			if _, exists := service.renderers[name]; exists {
				panic(fmt.Sprintf("menu: renderer %q registered twice (module %s)", name, module.Name()))
			}
			service.renderers[name] = rendererEntry{module: module.Name(), fn: renderer}
		}
		for name, handler := range module.Actions() {
			if _, exists := service.actions[name]; exists {
				panic(fmt.Sprintf("menu: action %q registered twice (module %s)", name, module.Name()))
			}
			service.actions[name] = actionEntry{module: module.Name(), fn: handler}
		}
		for name, handler := range module.Prompts() {
			if _, exists := service.prompts[name]; exists {
				panic(fmt.Sprintf("menu: prompt %q registered twice (module %s)", name, module.Name()))
			}
			service.prompts[name] = actionEntry{module: module.Name(), fn: handler}
		}
		service.placeholders = append(service.placeholders, module)
	}
	return service
}

// moduleEnabled asks the flags whether one module is on. A nil source means
// always on; a failing read fails OPEN — a broken flag query must never take
// the game's menus down, and the log keeps the suspicion alive.
func (s *Service) moduleEnabled(ctx context.Context, module string) bool {
	if s.flags == nil {
		return true
	}
	on, err := s.flags.EnabledModule(ctx, module)
	if err != nil {
		s.log.Warn("module flags", "module", module, "error", err)
		return true
	}
	return on
}

// menusStopped asks the kill switch. A nil source means never stopped; a
// failing read fails OPEN, the same rule as the module flags: a broken query
// must never lock the players out of the menus.
func (s *Service) menusStopped(ctx context.Context) bool {
	if s.stopped == nil {
		return false
	}
	stopped, err := s.stopped.MenusStopped(ctx)
	if err != nil {
		s.log.Warn("kill switch", "error", err)
		return false
	}
	return stopped
}

// maintenanceScreen is what every player sees while the NDS is stopped. It is
// a board of its own and not a notice inside the requested screen: the point of
// the stop is that no screen data goes out at all. ESC closes it like any chest,
// and nothing in it is clickable — a click is refused with a sentence.
func maintenanceScreen(screen string) ui.Render {
	return ui.Render{
		Screen: screen,
		Title:  "&c&lNDS em manutenção",
		Size:   27,
		Items: []ui.Item{{
			Slot:     13,
			Key:      "maintenance.notice",
			Material: "BARRIER",
			Name:     "&c&lVoltamos em instantes",
			Lore: []string{
				"&7O NDS está sendo atualizado.",
				"&7Nada do que você fez foi perdido.",
				"",
				"&8Feche este menu e tente de novo",
				"&8daqui a pouco.",
			},
			Amount: 1,
		}},
	}
}

// noticeSlot is the middle of the screen's list band — where the modules put
// their "empty" notice, and where the kernel puts the "módulo desligado" one.
func noticeSlot(screen ui.Screen) int {
	slots := screen.ListSlots
	if len(slots) == 0 {
		slots = ui.DefaultListSlots(screen.Size)
	}
	if len(slots) == 0 {
		return 22
	}
	return slots[len(slots)/2]
}

// withRoster keeps the online roster usable across a screen chain.
//
// A click carries the portrait only when the CURRENT screen draws hearts. The
// door of the Pix lives in the NDSCoin, which draws none: the click that opens
// the Pix has no roster, and the list would be empty. The kernel therefore
// remembers the last roster each VIEWER sent and fills an absent one from it.
//
// It fills and never overrides: a roster that arrived is the plugin's freshest
// word and wins over anything remembered.
func (s *Service) withRoster(player ui.Player, hearts ui.Hearts) ui.Hearts {
	if player.UUID == "" {
		return hearts
	}
	now := s.now()
	if len(hearts.Roster) > 0 {
		s.roster.remember(player.UUID, hearts.Roster, now)
		return hearts
	}
	if cached := s.roster.recall(player.UUID, now); len(cached) > 0 {
		hearts.Roster = cached
	}
	return hearts
}

/* ---------------------------------------------------------------- queries */

// RenderQuery asks for one screen, rendered for one player.
type RenderQuery struct {
	Screen      string
	Player      ui.Player
	Admin       bool
	Stats       ui.Stats
	Voice       ui.VoiceState
	Professions ui.Professions
	Hearts      ui.Hearts
	Pets        ui.Pets
	Materials   []ui.Material
	Held        *ui.HeldItem
	Chest       []ui.ChestItem
}

// Render is the query handler. Stats and voice travel as PARAMETERS and not as
// service fields because the service is shared between requests: a field would
// leak one player's profile into another player's render.
func (s *Service) Render(ctx context.Context, query RenderQuery) (cqrs.Outcome, error) {
	rendered, err := s.renderScreen(ctx, query)
	if err != nil {
		return cqrs.Outcome{}, err
	}
	return cqrs.Outcome{Result: rendered}, nil
}

// renderScreen is the single render path: the query handler and the callback a
// module uses to redraw a screen both come through here.
func (s *Service) renderScreen(ctx context.Context, query RenderQuery) (ui.Render, error) {
	base, slug := ParseScreenID(query.Screen)
	if IsAdminScreen(base) && !query.Admin {
		return ui.Render{}, errs.ErrForbidden
	}
	// The emergency stop comes before any data read: while it is on, the player
	// gets the maintenance board and the database is not consulted at all.
	if !query.Admin && s.menusStopped(ctx) {
		return maintenanceScreen(query.Screen), nil
	}

	// The roster is filled BEFORE the query is used anywhere: the request a
	// module receives and the nested render a click opens must both see it.
	query.Hearts = s.withRoster(query.Player, query.Hearts)

	screen, items, err := s.store.Screen(ctx, base)
	if err != nil {
		return ui.Render{}, err
	}
	rendered := ui.Render{
		Screen: query.Screen,
		Title:  screen.Title,
		Size:   screen.Size,
		Items:  items,
	}

	req := Request{
		Screen:      query.Screen,
		Base:        base,
		Slug:        slug,
		Screen0:     screen,
		Player:      query.Player,
		Admin:       query.Admin,
		Stats:       query.Stats,
		Voice:       query.Voice,
		Professions: query.Professions,
		Hearts:      query.Hearts,
		Pets:        query.Pets,
		Materials:   query.Materials,
		Held:        query.Held,
		Chest:       query.Chest,
		Now:         s.now(),
		Render: func(ctx context.Context, screenID string) (ui.Render, error) {
			return s.renderScreen(ctx, RenderQuery{
				Screen:      screenID,
				Player:      query.Player,
				Admin:       query.Admin,
				Stats:       query.Stats,
				Voice:       query.Voice,
				Professions: query.Professions,
				Hearts:      query.Hearts,
				Pets:        query.Pets,
				Materials:   query.Materials,
				Held:        query.Held,
				Chest:       query.Chest,
			})
		},
	}

	entry, known := s.renderers[screen.Renderer]
	switch {
	case screen.Renderer == "" || screen.Renderer == "static":
		// A static screen still receives a module's DECORATION when a module
		// registered a renderer under the SCREEN id — the inbox badge on the
		// home is the case. No renderer name in the database, no coupling: the
		// badge is drawn on top of the seed row, or not drawn at all when the
		// module is off.
		if decoration, ok := s.renderers[base]; ok && s.moduleEnabled(ctx, decoration.module) {
			fragment, err := decoration.fn(ctx, req)
			if err != nil {
				return ui.Render{}, fmt.Errorf("renderer %q of screen %q: %w",
					decoration.module, screen.ID, err)
			}
			if fragment.Title != "" {
				rendered.Title = fragment.Title
			}
			rendered.Items = ui.MergeBySlot(rendered.Items, fragment.Items)
		}
	case !known:
		// An unknown renderer does not take the menu down: whatever the
		// database holds is drawn and the log says what was left out. A typo in
		// one screen cannot erase the others.
		s.log.Warn("unknown renderer", "screen", screen.ID, "renderer", screen.Renderer)
	case !s.moduleEnabled(ctx, entry.module):
		// The module is off (the admin panel's toggles): the screen keeps its
		// skeleton and ONE honest notice sits in the middle of the list band.
		// A bare empty grid would look like a defect; a sentence does not.
		rendered.Items = ui.MergeBySlot(rendered.Items, []ui.Item{{
			Slot:     noticeSlot(screen),
			Key:      "menu.module_off." + entry.module,
			Material: "BARRIER",
			Name:     "&c&lMódulo desligado",
			Lore: []string{
				"&7Este módulo está desligado",
				"&7no painel do admin.",
				"",
				"&8Um admin religa na central:",
				"&8Módulos.",
			},
			Amount: 1,
		}})
	default:
		fragment, err := entry.fn(ctx, req)
		if err != nil {
			return ui.Render{}, fmt.Errorf("renderer %q of screen %q: %w",
				entry.module, screen.ID, err)
		}
		if fragment.Title != "" {
			rendered.Title = fragment.Title
		}
		rendered.Items = ui.MergeBySlot(rendered.Items, fragment.Items)
	}

	rendered.Items, err = s.applyHidden(ctx, base, rendered.Items)
	if err != nil {
		return ui.Render{}, err
	}
	s.applyModels(rendered.Items)
	if err := s.applyIcons(ctx, rendered.Items); err != nil {
		return ui.Render{}, err
	}
	if err := s.applyPlaceholders(ctx, req, rendered.Items); err != nil {
		return ui.Render{}, err
	}
	s.applyViewerHead(&rendered, query.Player)
	return rendered, nil
}

// viewerHeadKeys are the seed/DERIVED keys that mean "this player" and therefore
// show the viewer's own face. The database cannot store a UUID: the row is shared
// by everyone, so the head is filled here, at render time.
//
// The list is explicit on purpose. A blanket "any PLAYER_HEAD item becomes the
// viewer" would turn other players' heads (the roster, the rankings, the voice
// members) into the viewer's skin — the exact bug the rule exists to avoid.
var viewerHeadKeys = map[string]bool{
	"main.profile": true,
	"shop.mine":    true,
}

// applyViewerHead gives the viewer's skin to the entries that represent them.
// An admin override that changed the material away from PLAYER_HEAD wins: the
// item is no longer a face, so there is no head to fill.
func (*Service) applyViewerHead(rendered *ui.Render, player ui.Player) {
	if player.Name == "" {
		return
	}
	for i := range rendered.Items {
		item := &rendered.Items[i]
		if item.Head != nil || item.Material != "PLAYER_HEAD" || !viewerHeadKeys[item.Key] {
			continue
		}
		item.Head = &ui.Head{Name: player.Name, UUID: player.UUID}
	}
}

/* ------------------------------------------------------------------ icons */

// applyHidden removes the seed rows a DISABLED module owns by turning them into
// the SAME glass the footer fills empty slots with.
//
// ## Why glass and not a hole
//
// The footer's filler runs at SEED time over slots nothing claims, so a button
// that exists in `screen_items` has no glass underneath it. Dropping the item
// would leave a hole in the middle of the row — which reads as a broken menu,
// not as a disabled feature. Replacing it keeps the grid intact.
//
// ## Why the rows stay in the database
//
// This is a VIEW filter, not a layout change: the click action lives in
// `screen_items` (`open: hearts`) and the icon editor catalogues the key.
// Turning the module back on restores the real button on the very next render.
//
// ## Why the admin skin removes instead of covering
//
// The v2 admin screens draw their own slate/gold wells and receive no seed
// glass; a grey pane on top of that art reads as a stray block. On those
// screens the hidden row is dropped, leaving the empty well that the skin
// already draws. Mirrors `Portal.isAdminSkin` in the Java plugin.
func (s *Service) applyHidden(ctx context.Context, base string, items []ui.Item) ([]ui.Item, error) {
	entries := s.hidden[base]
	if len(entries) == 0 {
		return items, nil
	}
	off := make(map[string]bool, len(entries))
	for _, entry := range entries {
		on, err := s.moduleEnabledErr(ctx, entry.Module)
		if err != nil {
			return nil, err
		}
		if !on {
			off[entry.Key] = true
		}
	}
	if len(off) == 0 {
		return items, nil
	}
	if usesAdminSkin(base) {
		kept := items[:0]
		for _, item := range items {
			if !off[item.Key] {
				kept = append(kept, item)
			}
		}
		return kept, nil
	}
	for i := range items {
		if !off[items[i].Key] {
			continue
		}
		items[i] = ui.Item{
			Slot:     items[i].Slot,
			Key:      base + ".glass." + strconv.Itoa(items[i].Slot),
			Material: "GRAY_STAINED_GLASS_PANE",
			Name:     " ",
			Lore:     []string{},
			Amount:   1,
		}
	}
	return items, nil
}

// usesAdminSkin reports whether the screen is drawn with the slate/gold admin
// art. It mirrors Portal.isAdminSkin on the Java side.
func usesAdminSkin(base string) bool {
	return base == "ndsa" || base == "admin" || base == "hearts_admin" ||
		base == "notice_pick" || strings.HasPrefix(base, "admin_")
}

// moduleEnabledErr is moduleEnabled with the error surfaced: hiding an item is
// a VIEW decision that must not silently guess, but a broken flag query must
// still fail OPEN so a database hiccup never empties a menu.
func (s *Service) moduleEnabledErr(ctx context.Context, module string) (bool, error) {
	if s.flags == nil {
		return true, nil
	}
	on, err := s.flags.EnabledModule(ctx, module)
	if err != nil {
		s.log.Warn("module flags", "module", module, "error", err)
		return true, nil
	}
	return on, nil
}

// iconModels is the pack art of the SYSTEM icons: the same ids the admin
// editor knows, mapped to a sprite in `assets/nascerdosol`. It is explicit
// because the file names are the artist's, not the key's (`main.shop` is
// `lojinha`). A key with no art keeps its material.
var iconModels = map[string]string{
	"back":               "icons/voltar",
	"pager.prev":         "icons/voltar",
	"pager.next":         "icons/avancar",
	"close":              "icons/fechar",
	"main.profile":       "icons/perfil",
	"main.hearts":        "icons/coracao_central",
	"main.shop":          "icons/lojinha",
	"main.professions":   "icons/profissoes",
	"main.ranks":         "icons/ranking",
	"ranks.forbes":       "icons/ranking",
	"main.ndscoin":       "icons/moeda_sol",
	"main.storage":       "icons/bau_virtual",
	"main.notifications": "icons/notificacoes",
	"main.voice":         "icons/voice",
	"main.pets":          "icons/pets",
	"polls.create":       "icons/formulario",
	"admin_polls.create": "icons/formulario",
	"poll.add":           "icons/formulario",
}

// applyModels paints the pack art over the controls that have one. It runs
// BEFORE the admin overlay so an override can erase the model: the admin's
// held item is a choice, and a model left behind would keep drawing the old
// sprite and hide it.
func (*Service) applyModels(items []ui.Item) {
	for i := range items {
		if items[i].Model != "" {
			continue
		}
		for _, id := range iconIDs(items[i]) {
			if model, ok := iconModels[id]; ok {
				items[i].Model = model
				break
			}
		}
	}
}

// applyIcons is the runtime icon overlay: what the admin set in `content.icons`
// replaces the material and the banner layers of EVERY screen, for EVERY
// player, on the next render. It runs after the modules merged and before the
// placeholders, so it wraps whatever the render finally is.
//
// It replaces only the LOOK: name, lore, amount, glow, position and the click
// action keep coming from the seed and the renderers. A menu stays the same
// menu; only its pixels change.
func (s *Service) applyIcons(ctx context.Context, items []ui.Item) error {
	if s.icons == nil {
		return nil
	}
	overrides, err := s.icons.IconOverrides(ctx)
	if err != nil {
		return fmt.Errorf("icon overrides: %w", err)
	}
	if len(overrides) == 0 {
		return nil
	}
	for i := range items {
		for _, id := range iconIDs(items[i]) {
			if override, ok := overrides[id]; ok && overrideRenderable(override) {
				items[i].Material = override.Material
				items[i].BannerPatterns = override.BannerPatterns
				// The admin chose a material: the pack model would draw over it.
				items[i].Model = ""
				break
			}
		}
	}
	return nil
}

// overrideRenderable refuses the one override that would REMOVE an item from
// the screen: a blank or AIR material renders as an EMPTY slot — the control
// leaves the menu while its click keeps existing. The editor rejects those at
// the door; this is the second barrier, against a row written straight into
// the database. Anything else the plugin cannot draw degrades to a BARRIER,
// which keeps the button where it is.
func overrideRenderable(override ui.IconOverride) bool {
	switch strings.ToUpper(strings.TrimSpace(override.Material)) {
	case "", "AIR":
		return false
	}
	return true
}

// OverrideRenderable is the exported view of overrideRenderable, for the HTTP
// layer: the same rule must hold on the route the native chest reads, not only
// inside the menu render.
func OverrideRenderable(override ui.IconOverride) bool {
	return overrideRenderable(override)
}

// iconIDs lists the catalog ids an item can claim, in priority order: the
// explicit `Icon` field first, then the exact key (the main-menu buttons, whose
// icon ids ARE the item keys), then the generic control suffixes shared by
// every screen.
//
// An id that is not in the catalog simply never matches a row — the rules can
// over-generate ids safely.
func iconIDs(item ui.Item) []string {
	var ids []string
	if item.Icon != "" {
		ids = append(ids, item.Icon)
	}
	key := item.Key
	if key == "" {
		return ids
	}
	ids = append(ids, key)
	switch {
	case key == "close" || strings.HasSuffix(key, ".close"):
		ids = append(ids, "close")
	case key == "back" || strings.HasPrefix(key, "back:") || strings.HasSuffix(key, ".back"):
		ids = append(ids, "back")
	case strings.HasSuffix(key, ".home"):
		ids = append(ids, "home")
	case strings.HasSuffix(key, ".page.prev"):
		ids = append(ids, "pager.prev")
	case strings.HasSuffix(key, ".page.next"):
		ids = append(ids, "pager.next")
	}
	return ids
}

/* --------------------------------------------------------------- commands */

// ClickCommand is a plugin click or a chat prompt answer.
type ClickCommand struct {
	Screen string
	Slot   *int
	Key    string
	Player ui.Player
	// Admin is the plugin's assertion that the player holds the admin
	// permission. The plugin only sends true after checking, and the API trusts
	// it because the key is shared with the plugin.
	Admin  bool
	Prompt string
	Text   string
	Stats  ui.Stats
	Voice  ui.VoiceState
	// Professions rides the click for the same reason Stats does: the answer may
	// OPEN the professions screen, and it must be rendered with the portrait from
	// the instant of the click.
	Professions ui.Professions
	// Hearts rides the click for the same reason: the answer may OPEN the
	// collection, the donation list or the admin grid.
	Hearts ui.Hearts
	// Pets rides the click for the same reason: the answer may OPEN the pets
	// album, shop or admin panel.
	Pets ui.Pets
	// Held is the item in the player's hand, serialized by the plugin. It is
	// only meaningful for a prompt answer that lists it (the price prompt), and
	// the API never parses the payload.
	Held *ui.HeldItem
	// Chest is the list of stacks deposited in a temporary chest, sent on the
	// confirm/cancel click of that chest.
	Chest []ui.ChestItem
	// Materials is the plugin's item catalog on shop_order clicks.
	Materials []ui.Material
}

// Click is the command handler. Business refusals (a clicked item that is no
// longer available, a value out of range) come back as `ok:false` with a
// message: the plugin shows it in the Action Bar and keeps the menu open. Only
// infrastructure errors (database down) are returned as errors.
func (s *Service) Click(ctx context.Context, command ClickCommand) (cqrs.Outcome, error) {
	base, slug := ParseScreenID(command.Screen)
	if IsAdminScreen(base) && !command.Admin {
		return cqrs.Outcome{Result: ui.Result{
			OK:      false,
			Message: "&cVocê não tem permissão para isso.",
		}}, nil
	}

	// A click from a menu that was open BEFORE the stop (or a prompt typed into
	// chat) gets one honest sentence instead of acting on stopped state.
	if !command.Admin && s.menusStopped(ctx) {
		return cqrs.Outcome{Result: ui.Result{
			OK:      false,
			Message: "&cO NDS está em manutenção. Volte em instantes.",
		}}, nil
	}

	// The roster an absent click brings is filled from the last portrait this
	// viewer sent, BEFORE the request is built: both the handler and the render
	// inside the answer (`req.Render`) read the resolved value.
	command.Hearts = s.withRoster(command.Player, command.Hearts)

	req := Request{
		Screen:      command.Screen,
		Base:        base,
		Slug:        slug,
		Player:      command.Player,
		Admin:       command.Admin,
		Stats:       command.Stats,
		Voice:       command.Voice,
		Professions: command.Professions,
		Hearts:      command.Hearts,
		Pets:        command.Pets,
		Held:        command.Held,
		Chest:       command.Chest,
		Materials:   command.Materials,
		Now:         s.now(),
		Render: func(ctx context.Context, screenID string) (ui.Render, error) {
			return s.renderScreen(ctx, RenderQuery{
				Screen:      screenID,
				Player:      command.Player,
				Admin:       command.Admin,
				Stats:       command.Stats,
				Voice:       command.Voice,
				Professions: command.Professions,
				Hearts:      command.Hearts,
				Pets:        command.Pets,
				Materials:   command.Materials,
				Held:        command.Held,
				Chest:       command.Chest,
			})
		},
	}

	// A prompt answer is not an item click: it is text typed in chat.
	if command.Prompt != "" {
		// A prompt id may carry a ROW id after a colon (`shop_buy:<listing>`).
		// The handler is registered under the part before it; the rest travels
		// as the action's Ref, because the answer must know which row the
		// question was about — and the API stores no "current question" state.
		name, ref := ui.SplitPromptID(command.Prompt)
		handler, known := s.prompts[name]
		if !known {
			s.log.Warn("unknown prompt", "prompt", command.Prompt)
			return cqrs.Outcome{Result: ui.Result{
				OK:      false,
				Message: "&cNão sei o que fazer com essa resposta.",
			}}, nil
		}
		if !s.moduleEnabled(ctx, handler.module) {
			return cqrs.Outcome{Result: ui.Result{
				OK:      false,
				Message: "&cEsse módulo está desligado no painel do admin.",
			}}, nil
		}
		result, events, err := handler.fn(ctx, req, ui.Action{Type: name, Ref: ref, Text: command.Text})
		if err != nil {
			return cqrs.Outcome{}, err
		}
		return cqrs.Outcome{Result: result, Events: events}, nil
	}

	action, err := s.resolveAction(ctx, command, req)
	if err != nil {
		return cqrs.Outcome{}, err
	}

	result, events, err := s.run(ctx, req, action)
	if err != nil {
		return cqrs.Outcome{}, err
	}
	return cqrs.Outcome{Result: result, Events: events}, nil
}

// run executes a resolved action. The generic action types live here; everything
// else is delegated to the module that registered it.
func (s *Service) run(ctx context.Context, req Request, action ui.Action) (ui.Result, []cqrs.Event, error) {
	switch action.Type {
	case "open":
		outcome, err := s.Render(ctx, RenderQuery{
			Screen:      action.Screen,
			Player:      req.Player,
			Admin:       req.Admin,
			Stats:       req.Stats,
			Voice:       req.Voice,
			Professions: req.Professions,
			Hearts:      req.Hearts,
			Pets:        req.Pets,
			Materials:   req.Materials,
			Held:        req.Held,
			Chest:       req.Chest,
		})
		if err != nil {
			return ui.Result{}, nil, err
		}
		rendered, ok := outcome.Result.(ui.Render)
		if !ok {
			return ui.Result{}, nil, fmt.Errorf("render returned %T", outcome.Result)
		}
		return ui.Result{OK: true, Open: &rendered}, nil, nil

	case "close":
		return ui.Result{OK: true, Close: true}, nil, nil

	case "message":
		return ui.Result{OK: true, Message: action.Text}, nil, nil

	case "guide":
		// The book's pages live in the plugin: it is the only side that can
		// build a written book with correct NBT. The API only says which one.
		//
		// `Close` is TRUE and that is not cosmetic: a written book only opens
		// when no container screen is up. `Player#openBook` while the menu
		// inventory is open sends the packet into a client that is drawing a
		// chest — on Java the book renders behind it, and on Bedrock/Geyser the
		// container wins and nothing appears. Closing first is what makes the
		// button work for everyone, and the plugin already applies `close`
		// before `guide` in the same answer.
		return ui.Result{OK: true, Close: true, Guide: action.Screen}, nil, nil

	case "command":
		// The plugin runs it as the player. The API does not talk to Minecraft:
		// it only knows which line to return.
		return ui.Result{OK: true, Command: action.Text}, nil, nil

	case actionModuleOff:
		return ui.Result{OK: false,
			Message: "&cEsse módulo está desligado no painel do admin."}, nil, nil
	case "noop", "":
		return ui.Result{OK: false, Message: "&7Slot vazio."}, nil, nil
	}

	if handler, known := s.actions[action.Type]; known {
		if !s.moduleEnabled(ctx, handler.module) {
			return ui.Result{OK: false,
				Message: "&cEsse módulo está desligado no painel do admin."}, nil, nil
		}
		return handler.fn(ctx, req, action)
	}

	s.log.Warn("unknown action", "type", action.Type, "screen", req.Screen)
	return ui.Result{OK: false, Message: "&cEsse item ainda não faz nada."}, nil, nil
}

// resolveAction finds what the clicked item does. The key wins over the slot: it
// is the stable identifier, and a database edit between render and click can make
// the slot point at another item.
func (s *Service) resolveAction(ctx context.Context, command ClickCommand, req Request) (ui.Action, error) {
	// A key hidden because its module is off is answered BEFORE the database:
	// with the row still in `screen_items`, the lookup below would find
	// `open: hearts` and walk the player into a disabled feature.
	if command.Key != "" {
		for _, entry := range s.hidden[req.Base] {
			if entry.Key != command.Key {
				continue
			}
			on, err := s.moduleEnabledErr(ctx, entry.Module)
			if err != nil {
				return ui.Action{}, err
			}
			if !on {
				return ui.Action{Type: actionModuleOff, Ref: entry.Module}, nil
			}
		}
	}
	if command.Key != "" {
		for _, module := range s.modules {
			// A disabled module does not answer its derived keys: the click
			// falls through to the database and dies as a noop, the same way a
			// removed row does.
			if !s.moduleEnabled(ctx, module.Name()) {
				continue
			}
			if action, ok := module.ResolveKey(ctx, command.Key, req); ok {
				return action, nil
			}
		}
	}

	// A static item lives in `screen_items` under the BASE template id, never
	// under the id with a suffix (`poll:x` is stored as `poll`).
	if command.Key != "" {
		action, err := s.store.ItemActionByKey(ctx, req.Base, command.Key)
		switch {
		case err == nil:
			return action, nil
		case !isNotFound(err):
			return ui.Action{}, err
		}
		// Unknown key: it may be a row that left the list. If the slot came
		// too, try it before giving up.
	}
	if command.Slot != nil {
		action, err := s.store.ItemAction(ctx, req.Base, *command.Slot)
		switch {
		case err == nil:
			return action, nil
		case !isNotFound(err):
			return ui.Action{}, err
		}
	}
	return ui.Action{Type: "noop"}, nil
}

func isNotFound(err error) bool {
	return err != nil && (err == errs.ErrNotFound || strings.Contains(err.Error(), errs.ErrNotFound.Error()))
}

/* ----------------------------------------------------------- placeholders */

// applyPlaceholders replaces `{player}`, `{my_vote}`, `{deadline}`, `{poll}`,
// `{total_polls}` and the profile's `{st_*}`. It is plain string replacement,
// not a template engine: the database is edited by non-programmers, and a
// template engine would open the door to a screen executing something.
//
// Modules are only consulted when an item actually uses a placeholder, so a
// static menu pays nothing.
func (s *Service) applyPlaceholders(ctx context.Context, req Request, items []ui.Item) error {
	if !needsPlaceholders(items) {
		return nil
	}

	values := map[string]string{
		"{player}":      req.Player.Name,
		"{my_vote}":     "ninguém ainda",
		"{deadline}":    "",
		"{poll}":        "",
		"{total_polls}": "0",
	}
	for _, module := range s.placeholders {
		if !s.moduleEnabled(ctx, module.Name()) {
			continue
		}
		extra, err := module.Placeholders(ctx, req)
		if err != nil {
			return fmt.Errorf("placeholders from %s: %w", module.Name(), err)
		}
		for key, value := range extra {
			values[key] = value
		}
	}

	pairs := make([]string, 0, len(values)*2)
	for key, value := range values {
		pairs = append(pairs, key, value)
	}
	replacer := strings.NewReplacer(pairs...)
	for i := range items {
		items[i].Name = replacer.Replace(items[i].Name)
		for j := range items[i].Lore {
			items[i].Lore[j] = replacer.Replace(items[i].Lore[j])
		}
	}
	return nil
}

func needsPlaceholders(items []ui.Item) bool {
	for _, item := range items {
		if strings.Contains(item.Name, "{") {
			return true
		}
		for _, line := range item.Lore {
			if strings.Contains(line, "{") {
				return true
			}
		}
	}
	return false
}

/* ---------------------------------------------------------------- routing */

// ParseScreenID splits the requested id from the template that draws it.
//
//	"poll:<slug>:<page>"     → ("poll", "<slug>:<page>")
//	"voice_group:<uuid>"     → ("voice_group", "<uuid>")
//	"shop:<uuid>"            → ("shop", "<uuid>")
//	"nds"                  → ("nds", "")
func ParseScreenID(id string) (base, slug string) {
	// A PAGE of the admin panel. The number travels in the id because the API
	// stores no navigation state between two clicks.
	if rest, ok := strings.CutPrefix(id, "admin:"); ok {
		return "admin", rest
	}
	// A PAGE of the icon editor. Same rule as the Forbes: the number is the
	// whole slug.
	if rest, ok := strings.CutPrefix(id, "admin_icons:"); ok {
		return "admin_icons", rest
	}
	// A PAGE of the dimension settings screen (NDSDimensions): same rule.
	if rest, ok := strings.CutPrefix(id, "admin_dimensions:"); ok {
		return "admin_dimensions", rest
	}
	// A PAGE of the central domain editor (economy, currency and rule settings).
	if rest, ok := strings.CutPrefix(id, "admin_domain:"); ok {
		return "admin_domain", rest
	}
	// A PAGE of the changelog admin screen: the number is the whole slug.
	if rest, ok := strings.CutPrefix(id, "admin_changelog:"); ok {
		return "admin_changelog", rest
	}
	// A PAGE of the poll panel — the hub's "Enquetes" screen.
	if rest, ok := strings.CutPrefix(id, "admin_polls:"); ok {
		return "admin_polls", rest
	}
	// A PAGE of the poll list. `polls:` comes before `poll:` so the template
	// lookup does not eat the s.
	if rest, ok := strings.CutPrefix(id, "polls:"); ok {
		return "polls", rest
	}
	// One poll. The slug carries the poll AND the page (`<slug>:<n>`); the poll
	// module splits it, the same way the shop splits `<uuid>:<digits>`.
	if rest, ok := strings.CutPrefix(id, "poll:"); ok {
		return "poll", rest
	}
	// One guild. The slug is the guild id; the same template draws the guild
	// card for the owner and for the admin.
	if rest, ok := strings.CutPrefix(id, "guild:"); ok {
		return "guild", rest
	}
	// HEAD selectors and the kick confirmation: the slug is the guild id
	// (the confirmation one also carries the target and the origin, separated
	// by `|`). They were added here because this map is the explicit list of
	// what may travel after the colon.
	if rest, ok := strings.CutPrefix(id, "guild_invite_pick:"); ok {
		return "guild_invite_pick", rest
	}
	if rest, ok := strings.CutPrefix(id, "guild_coleader_pick:"); ok {
		return "guild_coleader_pick", rest
	}
	if rest, ok := strings.CutPrefix(id, "guild_kick_confirm:"); ok {
		return "guild_kick_confirm", rest
	}
	// The owner's hand-over confirmation and the configuration screen.
	if rest, ok := strings.CutPrefix(id, "guild_transfer_confirm:"); ok {
		return "guild_transfer_confirm", rest
	}
	if rest, ok := strings.CutPrefix(id, "guild_settings:"); ok {
		return "guild_settings", rest
	}
	// One guild's members. The suffix is the guild id, so one template serves
	// every guild.
	if rest, ok := strings.CutPrefix(id, "guild_members:"); ok {
		return "guild_members", rest
	}
	// The member list AS SEEN BY THE ADMIN. It has its own prefix because its
	// "Voltar" must return to the admin panel, not the player screen — the
	// guild id travels in the slug in both cases. It comes before `admin_guild:`
	// (which requires the colon after "guild") for clarity, not ambiguity.
	if rest, ok := strings.CutPrefix(id, "admin_guild_members:"); ok {
		return "admin_guild_members", rest
	}
	// The admin guild panel. `admin_guilds:` is the list's page; `admin_guild:`
	// is one guild. The longer prefix is checked first so the list is not
	// swallowed by the singular.
	if rest, ok := strings.CutPrefix(id, "admin_guilds:"); ok {
		return "admin_guilds", rest
	}
	if rest, ok := strings.CutPrefix(id, "admin_guild:"); ok {
		return "admin_guild", rest
	}
	// A voice group: the suffix is the group UUID in Simple Voice Chat, which
	// changes with every group created — hence one template and the target in
	// the id.
	if rest, ok := strings.CutPrefix(id, "voice_group:"); ok {
		return "voice_group", rest
	}
	// A player's shop. The same template draws the market list (no suffix) and
	// one shelf (suffix = seller UUID), so opening a new player's shop needs no
	// new screen. A page suffix appends `:<n>` to a uuid or is `page:<n>` for
	// the market list itself; the shop module parses both.
	if rest, ok := strings.CutPrefix(id, "shop:"); ok {
		return "shop", rest
	}
	// Orders screens. The dynamic suffix carries state in the slug (material,
	// quantity, mode), the same pattern as the shop and price screens.
	if rest, ok := strings.CutPrefix(id, "shop_orders:"); ok {
		return "shop_orders", rest
	}
	if rest, ok := strings.CutPrefix(id, "shop_order_pick:"); ok {
		return "shop_order_pick", rest
	}
	if rest, ok := strings.CutPrefix(id, "shop_order_qty:"); ok {
		return "shop_order_qty", rest
	}
	if rest, ok := strings.CutPrefix(id, "shop_order_price:"); ok {
		return "shop_order_price", rest
	}
	// The price-mode screen of a selling bench: the slug is the row id.
	if rest, ok := strings.CutPrefix(id, "shop_price:"); ok {
		return "shop_price", rest
	}
	// The purchase prompt. The listing id travels as the prompt ref.
	if rest, ok := strings.CutPrefix(id, "shop_buy:"); ok {
		return "shop_buy", rest
	}
	// Temporary chests: selling (no slug) and order fulfillment (slug = order
	// id). They have no template in the database; the click resolves the key
	// directly through the owning module.
	if rest, ok := strings.CutPrefix(id, "shop_sell_chest:"); ok {
		return "shop_sell_chest", rest
	}
	if id == "shop_sell_chest" {
		return "shop_sell_chest", ""
	}
	if rest, ok := strings.CutPrefix(id, "shop_order_chest:"); ok {
		return "shop_order_chest", rest
	}
	// The NPC delivery chest for a contract. Like the shop chests it has no
	// template in the database: confirm/cancel resolve directly through the
	// contracts module, with the contract id in the slug.
	if rest, ok := strings.CutPrefix(id, "contracts_chest:"); ok {
		return "contracts_chest", rest
	}
	// The head selector for give/take XP: the slug is the verb (give/take).
	if rest, ok := strings.CutPrefix(id, "admin_professions_pick:"); ok {
		return "admin_professions_pick", rest
	}
	// One profession's trail. The suffix is the profession id, which is data:
	// one template draws all ten, so a new profession needs no new screen.
	if rest, ok := strings.CutPrefix(id, "professions_trail:"); ok {
		return "professions_trail", rest
	}
	// Pets album pages, the shop (catalog and detail), one pet's manage screen
	// and the admin panel slugs. The base templates are the four pet screens.
	if rest, ok := strings.CutPrefix(id, "pets:"); ok {
		return "pets", rest
	}
	if rest, ok := strings.CutPrefix(id, "pets_shop:"); ok {
		return "pets_shop", rest
	}
	if rest, ok := strings.CutPrefix(id, "pets_manage:"); ok {
		return "pets_manage", rest
	}
	if rest, ok := strings.CutPrefix(id, "admin_pets:"); ok {
		return "admin_pets", rest
	}
	// A PAGE of the heart album. The catalogue is the plugin's and grows, so the
	// page number is data: one template draws every page.
	if rest, ok := strings.CutPrefix(id, "hearts:"); ok {
		return "hearts", rest
	}
	// A PAGE of the "quem tem" census. Same rule: one template, page in slug.
	if rest, ok := strings.CutPrefix(id, "hearts_catalog:"); ok {
		return "hearts_catalog", rest
	}
	// The donation list of one heart: the suffix is the heart kind, which is
	// data — one template draws all of them.
	if rest, ok := strings.CutPrefix(id, "hearts_transfer:"); ok {
		return "hearts_transfer", rest
	}
	// The heart price prompt/screen: `<kind>`. It belongs HERE and not to the
	// hearts prefix because the answer CREATES a market listing.
	if rest, ok := strings.CutPrefix(id, "hearts_price:"); ok {
		return "hearts_price", rest
	}
	// The staff grid of one player: the suffix is the name the roster knows.
	if rest, ok := strings.CutPrefix(id, "hearts_admin:"); ok {
		return "hearts_admin", rest
	}
	// The comparison of two players. The slug is `<name a>:<name b>`, and the
	// last name may itself contain nothing the kernel needs to parse — the
	// renderer splits on the first colon.
	if rest, ok := strings.CutPrefix(id, "professions_compare:"); ok {
		return "professions_compare", rest
	}
	// A PAGE of the Forbes. The number is the whole slug.
	if rest, ok := strings.CutPrefix(id, "forbes:"); ok {
		return "forbes", rest
	}
	// A PAGE of the wallet statement or of a scoreboard. Same rule as the
	// Forbes: one template, the page number as the whole slug. Listed by name
	// because the base itself contains no colon — a blind split would also
	// swallow ids whose suffix is data (a poll slug, a player uuid).
	for _, page := range []string{"ledger", "pix", "rank_playtime", "rank_mobs", "rank_blocks",
		"rank_items", "rank_deaths", "rank_distance", "rank_pvp", "rank_professions", "rank_hearts",
		"guilds", "rank_guilds", "rank_guild_playtime", "rank_guild_mobs",
		"rank_guild_blocks", "rank_guild_items", "rank_guild_deaths",
		"rank_guild_distance", "rank_guild_pvp", "rank_guild_professions",
		"rank_guild_hearts", "rank_guild_forbes"} {
		if rest, ok := strings.CutPrefix(id, page+":"); ok {
			return page, rest
		}
	}
	return id, ""
}

// IsAdminScreen reports whether a template requires the admin flag.
//
// `ndsa` is here even though the Paper command already gates it: the read and
// the click are what a client can reach, and a door that only the client closes
// is not closed. The plugin sends `admin` from the Paper permission, so an
// admin's own `/ndsa` is unaffected.
func IsAdminScreen(base string) bool {
	return base == "admin" || base == "admin_polls" || base == "admin_modules" ||
		base == "admin_icons" || base == "admin_guilds" || base == "admin_guild" ||
		base == "admin_guild_members" || base == "admin_notices" || base == "ndsa" ||
		base == "notice_pick" || base == "admin_professions_pick" ||
		base == "admin_dimensions" || base == "admin_domain" || base == "admin_pets" ||
		base == "admin_changelog"
}
