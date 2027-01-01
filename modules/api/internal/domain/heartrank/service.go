// Package heartrank draws the hearts scoreboard: who holds the most hearts.
//
// ## Why this axis is not in the statistics module
//
// Every other `rank_*` reads the `content.player_stats` cache, which only knows a player
// who opened their profile. Heart ownership is already a table of truth:
// `hearts.owners` is mirrored by the NDSHearts plugin on every change, so
// the ranking of a player who is offline is still correct. Reading it is not a
// snapshot of a profile, it is the current possession.
//
// ## What the database cannot answer
//
// Only the plugin knows how many of those hearts are ACTIVE, how many are SEALED
// by the cap, and how much HP they add. That arrives in the portrait of the
// click (the online roster) and is painted as extra lines for whoever is online;
// an offline player still appears with the count from the table.
package heartrank

import (
	"context"
	"fmt"
	"strings"

	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/domain/menu"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/shared/ui"
)

// Name is the module id on the switchboard. It has no toggle of its own: the
// screen is a scoreboard axis, and its op of the Placar is hidden with the
// `hearts` module (see hearts.HiddenKeys).
const Name = "heartrank"

// ScreenID is the ranking screen. The row keys start with `rank.` so the
// statistics module answers a click on a row with "read only" — the same rule
// the other axes follow.
const ScreenID = "rank_hearts"

// RowPrefix + owner uuid is one row of the ranking.
const RowPrefix = "rank.hearts."

// Module plugs the screen into the kernel.
type Module struct {
	repo *Repo
}

// NewModule wires the repository. A nil repo renders the "nobody yet" notice
// instead of failing: the scoreboard must not take the Placar down.
func NewModule(repo *Repo) *Module { return &Module{repo: repo} }

func (*Module) Name() string { return Name }

func (m *Module) Renderers() map[string]menu.Renderer {
	return map[string]menu.Renderer{ScreenID: m.render}
}

func (*Module) Actions() map[string]menu.ActionHandler { return nil }

func (*Module) Prompts() map[string]menu.ActionHandler { return nil }

func (*Module) Placeholders(context.Context, menu.Request) (map[string]string, error) {
	return nil, nil
}

// ResolveKey recognizes the pager arrows. A row is not a door: the statistics
// module already answers `rank.*` with "só leitura", which is the honest answer
// for an item that only carries a name and a number.
func (*Module) ResolveKey(_ context.Context, key string, req menu.Request) (ui.Action, bool) {
	switch key {
	case ScreenID + ".page.prev":
		page := ui.PageOf(req.Slug)
		if page <= 1 {
			return ui.Action{Type: "noop"}, true
		}
		if page == 2 {
			// Page one is the bare id: the screen should not answer to two ids.
			return ui.Action{Type: "open", Screen: ScreenID}, true
		}
		return ui.Action{Type: "open", Screen: fmt.Sprintf("%s:%d", ScreenID, page-1)}, true
	case ScreenID + ".page.next":
		page := ui.PageOf(req.Slug)
		return ui.Action{Type: "open", Screen: fmt.Sprintf("%s:%d", ScreenID, page+1)}, true
	}
	return ui.Action{}, false
}

// render draws the ranking, best first. The order comes from the database
// (count DESC, name ASC): re-sorting here would be a second copy of the rule.
func (m *Module) render(ctx context.Context, req menu.Request) (menu.Fragment, error) {
	slots := listSlots(req.Screen0)
	if m.repo == nil {
		return menu.Fragment{}, fmt.Errorf("heartrank: ranking needs the repository")
	}
	rows, err := m.repo.Ranking(ctx)
	if err != nil {
		return menu.Fragment{}, err
	}
	if len(rows) == 0 {
		return menu.Fragment{Items: []ui.Item{notice(slots, "Ninguém ainda",
			"&7Nenhum coração saiu do mundo",
			"&7e chegou a um jogador ainda.")}}, nil
	}

	page := ui.PageOf(req.Slug)
	start, end, pages, band := ui.PageBand(req.Screen0.ListSlots, req.Screen0.Size, len(rows), page)
	page = clampPage(page, pages)

	items := make([]ui.Item, 0, end-start)
	for i, row := range rows[start:end] {
		name := row.Name
		lore := []string{
			fmt.Sprintf("&7Posição: &f%d", start+i+1),
			fmt.Sprintf("&7Corações: &f%d", row.Hearts),
		}
		// The portrait speaks for who is online: it is the only side that knows
		// the split (active/sealed) and the HP bonus. Its name is fresher than
		// the cache, so it wins when both exist.
		if owner, ok := ownerOf(req.Hearts.Roster, row.Owner); ok {
			if owner.Name != "" {
				name = owner.Name
			}
			if len(owner.Active)+len(owner.Sealed) > 0 {
				lore = append(lore,
					fmt.Sprintf("&7Ativos: &f%d", len(owner.Active)),
					fmt.Sprintf("&7Selados: &f%d", len(owner.Sealed)))
			}
			if owner.BonusHP > 0 {
				lore = append(lore, fmt.Sprintf("&7Bônus: &f+%d HP", owner.BonusHP))
			}
		}
		if name == "" {
			// The table stores a uuid, not a name. A player with no cached name
			// still has a line — hiding them would silently shrink the ranking.
			name = "Desconhecido"
		}
		item := ui.Item{
			Slot:     band[i],
			Key:      RowPrefix + row.Owner,
			Material: "PLAYER_HEAD",
			Name:     "&f&l" + name,
			Lore:     lore,
			Amount:   1,
			Head:     &ui.Head{Name: name, UUID: row.Owner},
		}
		if row.Owner == req.Player.UUID {
			item.Glow = true
			item.Lore = append(item.Lore, "", "&eEste é você.")
		}
		items = append(items, item)
	}
	items = append(items, ui.Pager(page, pages, ScreenID)...)
	return menu.Fragment{Items: items}, nil
}

// ownerOf finds one online player in the portrait.
func ownerOf(roster []ui.HeartOwner, uuid string) (ui.HeartOwner, bool) {
	for _, owner := range roster {
		if strings.EqualFold(owner.UUID, uuid) {
			return owner, true
		}
	}
	return ui.HeartOwner{}, false
}

func clampPage(page, pages int) int {
	if page < 1 {
		return 1
	}
	if page > pages {
		return pages
	}
	return page
}

// listSlots is the screen's list band; the same contract the other lists use.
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
		Key:      ScreenID + ".empty",
		Material: "PAPER",
		Name:     "&f&l" + title,
		Lore:     lore,
		Amount:   1,
	}
}
