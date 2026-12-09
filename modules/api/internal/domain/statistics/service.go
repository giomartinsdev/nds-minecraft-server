// Package statistics draws the player profile and the three detail lists.
//
// ## What comes from the database and what comes from Paper
//
// The database stores the SKELETON: slot, key, material, name and lore with
// `{st_*}` placeholders. The numbers arrive in the request, read from Paper by
// the plugin — the API has no access to the world, and a stored copy would be
// wrong the moment it was written.
//
// ## Why the detail screens are three ids and not one with a parameter
//
// The screen id is what the plugin asks for and what the database draws. A
// `profile_detail:mobs` would force the service to interpret a suffix to choose
// WHICH list to show, and the database would gain a screen whose content depends
// on a magic string. Three explicit ids are more boring to write and much easier
// to edit.
package statistics

import (
	"context"
	"fmt"
	"strings"

	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/domain/menu"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/shared/ui"
)

// KeyPrefix is the prefix of every derived profile key. All of them are
// navigation: the profile is terminal except for the three detail lists.
const KeyPrefix = "profile."

// detailKeyPrefix is the prefix of the ranking rows. They are information, not
// buttons: clicking one must not fall through to the database and answer "empty
// slot", which would suggest a defect in an item that has a name and a number.
const detailKeyPrefix = "profile_detail."

// Module plugs the profile into the screen kernel.
type Module struct {
	// cache is optional in tests: nil keeps the profile render free of writes.
	cache *Repo
}

// NewModule returns the module. The cache repo may be nil (tests that render
// profiles without a database); the scoreboard screens need it non-nil.
func NewModule(cache *Repo) *Module { return &Module{cache: cache} }

func (*Module) Name() string { return "statistics" }

func (m *Module) Renderers() map[string]menu.Renderer {
	return map[string]menu.Renderer{
		"profile":        m.renderProfile,
		"profile_mobs":   m.renderDetail("mobs"),
		"profile_blocks": m.renderDetail("blocks"),
		"profile_items":  m.renderDetail("items"),
		"rank_playtime":  m.renderRank("playtime"),
		"rank_mobs":      m.renderRank("mobs"),
		"rank_blocks":    m.renderRank("blocks"),
		"rank_items":     m.renderRank("items"),
		"rank_deaths":    m.renderRank("deaths"),
		"rank_distance":  m.renderRank("distance"),
		"rank_pvp":       m.renderRank("pvp"),
		// The profession XP is not in the cache: it lives in the professions
		// plugin and arrives in the CLICK. It still draws here because the
		// Placar is one wall of records — splitting it across two modules would
		// duplicate the pager, the empty notice and the row look.
		"rank_professions": m.renderProfessionRank,
	}
}

// renderProfile draws NOTHING derived: the viewer head left the profile — the
// entry stays in the home menu, the screen shows only the statistics, which are
// database rows.
//
// The one side effect is the CACHE: the request carries the freshest snapshot
// of this player that exists anywhere (it was just read from Paper), so this
// is where the scoreboard's copy gets written. Upserting on every profile
// render keeps the ranks honest with zero extra plugin traffic.
func (m *Module) renderProfile(ctx context.Context, req menu.Request) (menu.Fragment, error) {
	_ = m.remember(ctx, req)
	return menu.Fragment{}, nil
}

// remember writes the request's snapshot into the cache, unless the request
// carries none. "None" is indistinguishable from "all zeros" over the wire, and
// writing zeros for a player the plugin never described (a plain GET in a test,
// a hand-rolled request) would wipe a real scoreboard row. All-zero stats are
// therefore treated as absent: a truly new player loses nothing, and a
// populated cache survives a bare request.
func (m *Module) remember(ctx context.Context, req menu.Request) error {
	if m.cache == nil || req.Player.UUID == "" || statsEmpty(req.Stats) {
		return nil
	}
	return m.cache.Upsert(ctx, req.Player, req.Stats)
}

// statsEmpty is the "the plugin sent nothing" test of `remember`.
func statsEmpty(stats ui.Stats) bool {
	return stats.PlaySeconds == 0 && stats.MobsKilled == 0 && stats.BlocksMined == 0 &&
		stats.ItemsUsed == 0 && stats.Deaths == 0 && stats.DistanceCm == 0 &&
		stats.PlayersKilled == 0 && len(stats.TopMobs) == 0 &&
		len(stats.TopBlocks) == 0 && len(stats.TopItems) == 0
}

// axis is one of the three ranking screens.
type axis struct {
	// lines returns the ranking that arrived with the click.
	lines func(ui.Stats) []ui.StatLine
	// empty is the notice when there is nothing to list.
	empty string
	// total is the axis total, so the header can repeat the profile number.
	total func(ui.Stats) int
	// rankingKey is the suffix used to build the derived item keys.
	rankingKey string
}

func axisOf(name string) axis {
	switch name {
	case "mobs":
		return axis{
			lines:      func(s ui.Stats) []ui.StatLine { return s.TopMobs },
			empty:      "Você ainda não matou nenhum mob.",
			total:      func(s ui.Stats) int { return s.MobsKilled },
			rankingKey: "mobs",
		}
	case "blocks":
		return axis{
			lines:      func(s ui.Stats) []ui.StatLine { return s.TopBlocks },
			empty:      "Você ainda não minerou nenhum bloco.",
			total:      func(s ui.Stats) int { return s.BlocksMined },
			rankingKey: "blocks",
		}
	default:
		return axis{
			lines:      func(s ui.Stats) []ui.StatLine { return s.TopItems },
			empty:      "Você ainda não usou nenhum item.",
			total:      func(s ui.Stats) int { return s.ItemsUsed },
			rankingKey: "items",
		}
	}
}

// renderDetail draws the ranking into the screen's `list_slots`.
//
// The ranking comes from the CLICK, not from the database: the API cannot query
// the world. Opening the screen straight from a URL therefore shows the "nothing
// recorded" notice — honest (there is no data) and not a broken screen.
func (m *Module) renderDetail(name string) menu.Renderer {
	return func(_ context.Context, req menu.Request) (menu.Fragment, error) {
		axis := axisOf(name)
		lines := axis.lines(req.Stats)
		slots := req.Screen0.ListSlots
		if len(slots) == 0 {
			slots = ui.DefaultListSlots(req.Screen0.Size)
		}

		items := make([]ui.Item, 0, len(slots)+1)
		for i, line := range lines {
			if i >= len(slots) {
				// A list longer than the screen is cut: a player who killed 200
				// mob types sees the 45 biggest, which is what they wanted.
				break
			}
			items = append(items, ui.Item{
				Slot: slots[i],
				// The key carries the POSITION, not the name: a name has spaces
				// and accents, and the key travels back. The position is enough
				// to tell two rows apart, which is all a click needs.
				Key: fmt.Sprintf("%s%s.%d", detailKeyPrefix, axis.rankingKey, i),
				// The icon is the GAME icon (mob egg, block, item) sent by the
				// plugin. Without it the list was a wall of Steve heads.
				Material: iconOf(line),
				Name:     "&f" + line.Name,
				Lore: []string{
					fmt.Sprintf("&7Vezes: &f%s", ui.AddThousands(line.Count)),
					"",
					fmt.Sprintf("&8De %s no total.", ui.AddThousands(axis.total(req.Stats))),
				},
				Amount: 1,
			})
		}

		if len(items) == 0 {
			// An empty screen looks like a bug. One item saying what happened
			// explains it.
			items = append(items, ui.Item{
				Slot:     slots[0],
				Key:      detailKeyPrefix + axis.rankingKey + ".empty",
				Material: "PAPER",
				Name:     "&7Nada registrado",
				Lore: []string{
					"&7" + axis.empty,
					"",
					"&8Os números aparecem aqui quando",
					"&8você jogar.",
				},
				Amount: 1,
			})
		}
		return menu.Fragment{Items: items}, nil
	}
}

// iconOf is the material the plugin sent, or BARRIER.
//
// The plugin sends the GAME material (ENDERMAN_SPAWN_EGG, STONE, BREAD) because
// only it has `Material`/`EntityType` at hand. The API does not translate a mob
// name into a material: a table here would duplicate ~800 names and age with
// every game version.
func iconOf(line ui.StatLine) string {
	if line.Icon != "" {
		return line.Icon
	}
	return "BARRIER"
}

func (m *Module) Actions() map[string]menu.ActionHandler { return nil }

func (m *Module) Prompts() map[string]menu.ActionHandler { return nil }

// renderRank draws one scoreboard axis into the screen's `list_slots`, best
// first, paginated exactly like the Forbes. The rows come from the snapshot
// cache: the profile render upserts the viewer's line, so the scoreboard is
// as fresh as the profiles people open.
//
// The empty case is honest and calm: an empty cache is not an error, it is a
// server whose players have not opened a profile yet.
func (m *Module) renderRank(axisName string) menu.Renderer {
	return func(ctx context.Context, req menu.Request) (menu.Fragment, error) {
		if m.cache == nil {
			return menu.Fragment{}, fmt.Errorf("statistics: rank %s needs the cache repo", axisName)
		}
		// The plugin sends the snapshot on rank screens too: opening a
		// scoreboard is a profile read in disguise, and it keeps the viewer's
		// OWN line fresh without an extra round trip.
		if err := m.remember(ctx, req); err != nil {
			return menu.Fragment{}, err
		}
		rows, err := m.cache.Top(ctx, axisName, rankCap)
		if err != nil {
			return menu.Fragment{}, err
		}
		items := []ui.Item{}
		if len(rows) == 0 {
			slots := listSlots(req.Screen0)
			items = append(items, notice(slots, "Placar vazio",
				"&7Ninguém abriu o perfil ainda.", "",
				"&eAbra o seu perfil para entrar!"))
			return menu.Fragment{Items: items}, nil
		}
		page := ui.PageOf(req.Slug)
		start, end, pages, slots := ui.PageBand(req.Screen0.ListSlots, req.Screen0.Size, len(rows), page)
		for i, row := range rows[start:end] {
			value := axisValue(axisName, row)
			item := ui.Item{
				Slot:     slots[i],
				Key:      rankKeyPrefix + axisName + "." + row.PlayerUUID,
				Material: "PLAYER_HEAD",
				Name:     "&f&l" + row.PlayerName,
				Lore: []string{
					fmt.Sprintf("&7Posição: &f%d", start+i+1),
					fmt.Sprintf("&7%s: &f%s", rankAxisLabel(axisName), value),
				},
				Amount: 1,
				Head:   &ui.Head{Name: row.PlayerName, UUID: row.PlayerUUID},
			}
			if row.PlayerUUID == req.Player.UUID {
				item.Glow = true
				item.Lore = append(item.Lore, "", "&eEste é você.")
			}
			items = append(items, item)
		}
		items = append(items, ui.Pager(page, pages, rankScreen(axisName))...)
		return menu.Fragment{Items: items}, nil
	}
}

// rankScreen is the screen id of one axis; the pager keys resolve back to it.
func rankScreen(axisName string) string {
	return "rank_" + axisName
}

// rankAxes is every axis the Placar pages. The pager keys of one axis must
// resolve back to THAT axis: a shared list is what keeps the arrows from
// opening the wrong ranking on the last page.
var rankAxes = []string{"playtime", "mobs", "blocks", "items", "deaths", "distance", "pvp"}

// renderProfessionRank draws the profession XP ranking. The rows come from the
// professions PLUGIN, on the click that opens the screen — the same rule as the
// rest of the professions module, and the reason this renderer lives here: the
// Placar is one wall of records and this is one more column of it.
//
// The plugin already sorts (level DESC, XP DESC, name ASC) reading its own disk,
// so the API keeps the order it received: re-sorting 180 rows here would be a
// second copy of a rule that already ran.
func (m *Module) renderProfessionRank(_ context.Context, req menu.Request) (menu.Fragment, error) {
	rows := req.Professions.Ranking
	if len(rows) == 0 {
		return menu.Fragment{Items: []ui.Item{notice(listSlots(req.Screen0), "Ninguém ainda",
			"&7Nenhum jogador escolheu", "&7uma profissão.",
			"", "&eEscolha a sua em Profissões!")}}, nil
	}
	page := ui.PageOf(req.Slug)
	start, end, pages, slots := ui.PageBand(req.Screen0.ListSlots, req.Screen0.Size, len(rows), page)
	items := make([]ui.Item, 0, end-start)
	for i, row := range rows[start:end] {
		lore := []string{
			fmt.Sprintf("&7Posição: &f%d", start+i+1),
			fmt.Sprintf("&7Profissão: &f%s", professionName(req.Professions.Catalog, row.MainID)),
			fmt.Sprintf("&7Nível: &f%d", row.MainLevel),
		}
		// An old plugin sends the level without the XP (the field did not exist
		// yet). "XP: 0 / 0" would be a lie about a player at level 12, so the
		// line only appears when the plugin described it.
		if row.MainXPRequired > 0 {
			lore = append(lore, fmt.Sprintf("&7Carisma: &f%s &8/ &f%s",
				ui.AddThousands(row.MainXP), ui.AddThousands(row.MainXPRequired)))
		}
		// The trail the player has opened, so the ranking says what a level
		// MEANS and not only its number.
		opened, total := trailProgress(req.Professions.Catalog, row)
		if total > 0 {
			lore = append(lore, fmt.Sprintf("&7Habilidades: &f%d&7 de &f%d", opened, total))
		}
		item := ui.Item{
			Slot:     slots[i],
			Key:      rankKeyPrefix + "professions." + row.UUID,
			Material: "PLAYER_HEAD",
			Name:     "&f&l" + row.Name,
			Lore:     lore,
			Amount:   1,
			Head:     &ui.Head{Name: row.Name, UUID: row.UUID},
		}
		if row.UUID == req.Player.UUID {
			item.Glow = true
			item.Lore = append(item.Lore, "", "&eEste é você.")
		}
		items = append(items, item)
	}
	items = append(items, ui.Pager(page, pages, rankScreen("professions"))...)
	return menu.Fragment{Items: items}, nil
}

// trailProgress counts the trail nodes a ranking row has opened. A row whose
// profession the catalog does not know (an old plugin) counts zero of zero.
func trailProgress(catalog []ui.Profession, row ui.ProfessionState) (opened, total int) {
	for _, profession := range catalog {
		if profession.ID != row.MainID {
			continue
		}
		for _, node := range profession.Trail {
			if node.Level <= row.MainLevel {
				opened++
			}
		}
		return opened, len(profession.Trail)
	}
	return 0, 0
}

// professionName is the display name the PLUGIN gave an id. The API never
// invents one: the id is the wire contract, the name is curation that lives
// with it — and a missing catalog falls back to the id instead of a blank row.
func professionName(catalog []ui.Profession, id string) string {
	for _, profession := range catalog {
		if profession.ID == id {
			return profession.Name
		}
	}
	return id
}

// rankAxisLabel is the noun the row lore repeats ("Tempo jogado: 2d 3h").
func rankAxisLabel(axisName string) string {
	switch axisName {
	case "playtime":
		return "Tempo jogado"
	case "mobs":
		return "Mobs mortos"
	case "blocks":
		return "Blocos minerados"
	case "items":
		return "Itens usados"
	case "deaths":
		return "Mortes"
	case "distance":
		return "Distância andada"
	default:
		return "Jogadores mortos"
	}
}

// axisValue is the number of one row, formatted. It is one function and not a
// switch inside the loop so every axis keeps its own unit: a distance in
// centimetres printed raw would be faithful and useless, and a death count
// printed as a duration would be a lie.
func axisValue(axisName string, row Row) string {
	switch axisName {
	case "playtime":
		return ui.FormatPlayTime(int(row.PlaySeconds))
	case "distance":
		return ui.FormatDistance(int(row.DistanceCm))
	case "mobs":
		return ui.AddThousands(row.MobsKilled)
	case "blocks":
		return ui.AddThousands(row.BlocksMined)
	case "items":
		return ui.AddThousands(row.ItemsUsed)
	case "deaths":
		return ui.AddThousands(row.Deaths)
	default:
		return ui.AddThousands(row.PlayersKilled)
	}
}

// rankKeyPrefix + axis + uuid is one scoreboard row. Clicking a row answers
// "read only" instead of falling through to the database's "Slot vazio", which
// would look like a defect in an item that has a name and a number.
const rankKeyPrefix = "rank."

// rankCap is how deep the scoreboard reads. Five pages of players is more
// than the server has, and the cap keeps the query a constant-time read.
const rankCap = 180

// listSlots is the screen's list band; the same contract the shop uses.
func listSlots(screen ui.Screen) []int {
	if len(screen.ListSlots) > 0 {
		return screen.ListSlots
	}
	return ui.DefaultListSlots(screen.Size)
}

// notice fills the list band with one centered item when there is nothing to
// show — the same pattern the shop and the Forbes use.
func notice(slots []int, title string, lore ...string) ui.Item {
	if len(slots) == 0 {
		return ui.Item{}
	}
	return ui.Item{
		Slot:     slots[len(slots)/2],
		Key:      rankKeyPrefix + "empty",
		Material: "PAPER",
		Name:     "&f&l" + title,
		Lore:     lore,
		Amount:   1,
	}
}

// ResolveKey turns a category key into the detail screen and answers a click on
// a ranking row with an explanation.
//
// The category link is by KEY and not by slot: moving the category in the
// database must not make the click open the wrong list.
func (*Module) ResolveKey(_ context.Context, key string, req menu.Request) (ui.Action, bool) {
	switch key {
	case KeyPrefix + "mobs":
		return ui.Action{Type: "open", Screen: "profile_mobs"}, true
	case KeyPrefix + "blocks":
		return ui.Action{Type: "open", Screen: "profile_blocks"}, true
	case KeyPrefix + "items":
		return ui.Action{Type: "open", Screen: "profile_items"}, true
	case KeyPrefix + "pvp":
		// PVP has no list: the game records HOW MANY players you killed, never
		// WHICH. Answering "empty slot" would look like a defect in an item that
		// has a number.
		return ui.Action{Type: "message",
			Text: "&7O jogo guarda quantos jogadores você derrubou, mas não quais."}, true
	}
	if strings.HasPrefix(key, detailKeyPrefix) {
		return ui.Action{Type: "message", Text: "&7Essa tela é só leitura."}, true
	}
	// The pager arrows come BEFORE the row check: their keys are
	// `<screen>.page.next` (`rank_deaths.page.next`), which does NOT start with
	// `rank.` — the row prefix. Keeping this loop inside the `rank.` branch made
	// every scoreboard arrow answer "read only": the list could never leave page
	// one. It is the only navigation on these screens, so it is checked first.
	for _, axisName := range append(rankAxes, "professions") {
		screen := rankScreen(axisName)
		if key == screen+".page.prev" {
			page := ui.PageOf(req.Slug)
			if page > 1 {
				// Page one is the slug with no suffix: `rank_deaths:1` renders
				// the same list, but then the same screen answers to two ids,
				// and "back to the first page" would look like a different
				// screen from the one the menu opened.
				if page == 2 {
					return ui.Action{Type: "open", Screen: screen}, true
				}
				return ui.Action{Type: "open", Screen: fmt.Sprintf("%s:%d", screen, page-1)}, true
			}
			return ui.Action{Type: "noop"}, true
		}
		if key == screen+".page.next" {
			page := ui.PageOf(req.Slug)
			return ui.Action{Type: "open", Screen: fmt.Sprintf("%s:%d", screen, page+1)}, true
		}
	}
	if strings.HasPrefix(key, rankKeyPrefix) {
		// A row of the profession ranking is the door to THAT player's trail:
		// the ranking already carries level, carisma and the catalog, so the
		// trail renders inside this same click. The comparison lives inside
		// the trail ("Comparar comigo"), one click further.
		if id, ok := strings.CutPrefix(key, rankKeyPrefix+"professions."); ok {
			if row, found := rankingByUUID(req.Professions.Ranking, id); found {
				return ui.Action{Type: "open", Screen: "professions_trail:" + row.Name}, true
			}
		}
		return ui.Action{Type: "message", Text: "&7Essa tela é só leitura."}, true
	}
	return ui.Action{}, false
}

// rankingByUUID finds one row of the portrait the plugin sent.
func rankingByUUID(rows []ui.ProfessionState, uuid string) (ui.ProfessionState, bool) {
	for _, row := range rows {
		if row.UUID == uuid {
			return row, true
		}
	}
	return ui.ProfessionState{}, false
}

// Placeholders resolves the `{st_*}` values the database can print.
//
// They exist as placeholders instead of fixed fields so the lore stays curation:
// the server owner can write "&7Você já jogou &f{st_play_time}&7." without
// touching Go.
func (*Module) Placeholders(_ context.Context, req menu.Request) (map[string]string, error) {
	stats := req.Stats
	return map[string]string{
		"{st_play_time}": ui.FormatPlayTime(stats.PlaySeconds),
		"{st_mobs}":      ui.AddThousands(stats.MobsKilled),
		"{st_blocks}":    ui.AddThousands(stats.BlocksMined),
		"{st_items}":     ui.AddThousands(stats.ItemsUsed),
		"{st_deaths}":    ui.AddThousands(stats.Deaths),
		"{st_pvp}":       ui.AddThousands(stats.PlayersKilled),
		"{st_distance}":  ui.FormatDistance(stats.DistanceCm),
		"{st_top_mob}":   highlight("Mais morto", stats.TopMob, stats.TopMobCount),
		"{st_top_block}": highlight("Mais minerado", stats.TopBlock, stats.TopBlockCount),
	}, nil
}

// highlight is the "top of the ranking" line. Empty when there is no top: a
// blank highlight is better than "Mais morto: (0)".
func highlight(label, name string, count int) string {
	if name == "" || count <= 0 {
		return ""
	}
	return fmt.Sprintf("&7%s: &f%s &7(&f%s&7)", label, name, ui.AddThousands(count))
}
