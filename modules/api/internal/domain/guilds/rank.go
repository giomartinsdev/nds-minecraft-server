package guilds

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/domain/menu"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/shared/errs"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/shared/ui"
)

// rankAxes is every column of the guild scoreboard. It mirrors the player
// Placar one for one: the seven stats of the profile cache, the two tables of
// truth (hearts and money) and the profession axis, whose number comes from the
// plugin. The same list drives the renderers and the hub buttons, so a new axis
// is added in one place.
var rankAxes = []string{"playtime", "mobs", "blocks", "items", "deaths",
	"distance", "pvp", "professions", "hearts", "forbes"}

// professionAxis is the one axis the database cannot answer: the professions
// plugin owns the level and sends it in the click portrait, exactly like the
// player ranking of the same name.
const professionAxis = "professions"

// rankAxisLabel is the noun the row lore repeats. It mirrors the player
// scoreboard so "Mortes: 5" means the same thing on both walls.
func rankAxisLabel(axis string) string {
	switch axis {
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
	case "pvp":
		return "Jogadores mortos"
	case "hearts":
		return "Corações"
	case "forbes":
		return "NDSCoins"
	case professionAxis:
		return "Nível somado"
	}
	return axis
}

// rankTotal formats one axis total. Distance is stored in centimetres and reads
// badly as a raw number; the money axis carries its own unit because "400" on a
// Forbes line is a number without a currency.
func rankTotal(axis string, total int64) string {
	switch axis {
	case "distance":
		return fmt.Sprintf("%s m", ui.AddThousands(int(total/100)))
	case "forbes":
		return ui.AddThousands(int(total)) + " NDSC"
	}
	return ui.AddThousands(int(total))
}

// playerRankScreen is the player scoreboard of one axis. The money and heart
// boards lived in their own modules before the Placar, so their ids are not
// `rank_<axis>`; "ver por pessoa" has to land on the screen that exists.
func playerRankScreen(axis string) string {
	switch axis {
	case "forbes":
		return "forbes"
	case "hearts":
		return "rank_hearts"
	}
	return "rank_" + axis
}

// renderRankGuild draws one guild ranking. The screen carries two modes in the
// same id, like the poll page trick: no slug (or a numeric page) lists the
// GUILDS; a guild id lists its MEMBERS — the "ver por pessoa" side of the
// switch.
func (m *Module) renderRankGuild(axis string) menu.Renderer {
	if axis == professionAxis {
		return m.renderProfessionGuilds
	}
	return func(ctx context.Context, req menu.Request) (menu.Fragment, error) {
		if req.Slug != "" && !pageIsNumber(req.Slug) {
			return m.renderRankMembers(ctx, req, axis)
		}
		// Guild ids are hex, so a guild can randomly be all digits. The page
		// check alone would then draw the guild list instead of its members;
		// only treat a numeric slug as a page when it is not a guild id.
		if pageIsNumber(req.Slug) {
			if _, err := m.repo.Get(ctx, req.Slug); err == nil {
				return m.renderRankMembers(ctx, req, axis)
			} else if !errors.Is(err, errs.ErrNotFound) {
				return menu.Fragment{}, err
			}
		}

		rows, err := m.repo.RankGuilds(ctx, axis, rankCap)
		if err != nil {
			return menu.Fragment{}, err
		}
		if len(rows) == 0 {
			return menu.Fragment{Items: []ui.Item{notice(req, "Placar de guildas vazio",
				"&7Nenhuma guilda tem membros", "&7com números no placar ainda.")}}, nil
		}
		page := ui.PageOf(req.Slug)
		start, end, pages, slots := ui.PageBand(req.Screen0.ListSlots, req.Screen0.Size, len(rows), page)
		items := make([]ui.Item, 0, end-start+2)
		for i, row := range rows[start:end] {
			items = append(items, ui.Item{
				Slot:     slots[i],
				Key:      rankRowPrefix + axis + "." + row.GuildID,
				Material: "SHIELD",
				Name:     "&f&l" + row.Name,
				Lore: []string{
					fmt.Sprintf("&7Posição: &f%d", start+i+1),
					"&7Tag: &f[" + row.Tag + "]",
					fmt.Sprintf("&7%s: &f%s", rankAxisLabel(axis), rankTotal(axis, row.Total)),
					fmt.Sprintf("&7Membros: &f%d", row.Members),
					"",
					"&eClique para ver por pessoa.",
				},
				Amount: 1,
			})
		}
		items = append(items, ui.Pager(page, pages, req.Base)...)
		items = append(items, peopleToggle(axis))
		return menu.Fragment{Items: items}, nil
	}
}

// renderRankMembers is one guild's members on one axis, best first.
func (m *Module) renderRankMembers(ctx context.Context, req menu.Request, axis string) (menu.Fragment, error) {
	g, err := m.repo.Get(ctx, req.Slug)
	if errors.Is(err, errs.ErrNotFound) {
		return menu.Fragment{}, nil
	}
	if err != nil {
		return menu.Fragment{}, err
	}
	members, err := m.repo.RankMembers(ctx, g.ID, axis)
	if err != nil {
		return menu.Fragment{}, err
	}

	var total int64
	for _, member := range members {
		total += member.Total
	}
	items := []ui.Item{{
		Slot: 4, Key: "guild_rank.header", Material: "SHIELD",
		Name: "&f&l" + g.Name,
		Lore: []string{
			"&7Tag: &f[" + g.Tag + "]",
			fmt.Sprintf("&7%s: &f%s", rankAxisLabel(axis), rankTotal(axis, total)),
			fmt.Sprintf("&7Membros: &f%d", len(members)),
			"",
			"&8Os números são o último retrato",
			"&8que cada membro enviou.",
		},
		Amount: 1,
	}}
	start, end, _, slots := ui.PageBand(req.Screen0.ListSlots, req.Screen0.Size, len(members), 1)
	for i, member := range members[start:end] {
		lore := []string{
			fmt.Sprintf("&7Posição: &f%d", start+i+1),
			fmt.Sprintf("&7%s: &f%s", rankAxisLabel(axis), rankTotal(axis, member.Total)),
			"&7" + roleLabel(member.Role),
		}
		items = append(items, ui.Item{
			Slot:     slots[i],
			Key:      "rank_member." + member.PlayerUUID,
			Material: "PLAYER_HEAD",
			Name:     "&f&l" + member.PlayerName,
			Lore:     lore,
			Amount:   1,
			Head:     &ui.Head{Name: member.PlayerName, UUID: member.PlayerUUID},
		})
	}
	items = append(items, peopleToggle(axis))
	return menu.Fragment{Items: items}, nil
}

/* ----------------------------------------------------- carisma por guilda */

// professionGuildRow is one guild on the profession axis. The level total comes
// from the plugin; the member count from the database. `chosen` is how many
// members already picked a profession, so a guild of newcomers does not read as
// a guild of level 0 veterans.
type professionGuildRow struct {
	GuildRank
	chosen int
}

// professionIndex puts the plugin's ranking under the uuid the membership rows
// use. Lower case on both sides: the uuid travels as TEXT, and a case
// difference would silently drop a member from the sum.
func professionIndex(req menu.Request) map[string]ui.ProfessionState {
	index := make(map[string]ui.ProfessionState, len(req.Professions.Ranking))
	for _, row := range req.Professions.Ranking {
		index[strings.ToLower(row.UUID)] = row
	}
	return index
}

// professionGuilds groups the memberships by guild and sums each member's
// level. A member without a profession still counts in "Membros"; only the
// level of those who chose one is added.
func (m *Module) professionGuilds(ctx context.Context, req menu.Request) ([]professionGuildRow, error) {
	members, err := m.repo.ActiveGuildMembers(ctx)
	if err != nil {
		return nil, err
	}
	index := professionIndex(req)
	byID := map[string]*professionGuildRow{}
	var order []string
	for _, member := range members {
		row, ok := byID[member.GuildID]
		if !ok {
			row = &professionGuildRow{GuildRank: GuildRank{
				GuildID: member.GuildID, Name: member.GuildName, Tag: member.GuildTag,
			}}
			byID[member.GuildID] = row
			order = append(order, member.GuildID)
		}
		row.Members++
		state, ok := index[strings.ToLower(member.PlayerUUID)]
		if ok && state.MainID != "" {
			row.Total += int64(state.MainLevel)
			row.chosen++
		}
	}
	rows := make([]professionGuildRow, 0, len(order))
	for _, id := range order {
		rows = append(rows, *byID[id])
	}
	sort.SliceStable(rows, func(i, j int) bool {
		if rows[i].Total != rows[j].Total {
			return rows[i].Total > rows[j].Total
		}
		return strings.ToLower(rows[i].Name) < strings.ToLower(rows[j].Name)
	})
	return rows, nil
}

// professionNotice is the honest answer when the portrait did not arrive: the
// API CANNOT read a level, so an empty grid would look like a guild with no
// professions instead of a payload that never came.
func professionNotice(req menu.Request) menu.Fragment {
	return menu.Fragment{Items: []ui.Item{notice(req, "Sem retrato de profissões",
		"&7O plugin não enviou o ranking",
		"&7de profissões neste clique.",
		"",
		"&eAbra o Placar e clique de novo.")}}
}

// renderProfessionGuilds is the guild side of the profession axis. Everything
// else about it is the generic guild board: SHIELD rows, a position, the tag,
// the pager and the switch back to people.
func (m *Module) renderProfessionGuilds(ctx context.Context, req menu.Request) (menu.Fragment, error) {
	if len(req.Professions.Ranking) == 0 {
		return professionNotice(req), nil
	}
	if req.Slug != "" && !pageIsNumber(req.Slug) {
		return m.renderProfessionMembers(ctx, req)
	}
	rows, err := m.professionGuilds(ctx, req)
	if err != nil {
		return menu.Fragment{}, err
	}
	if len(rows) == 0 {
		return menu.Fragment{Items: []ui.Item{notice(req, "Placar de guildas vazio",
			"&7Nenhuma guilda tem membros", "&7com números no placar ainda.")}}, nil
	}
	page := ui.PageOf(req.Slug)
	start, end, pages, slots := ui.PageBand(req.Screen0.ListSlots, req.Screen0.Size, len(rows), page)
	items := make([]ui.Item, 0, end-start+2)
	for i, row := range rows[start:end] {
		items = append(items, ui.Item{
			Slot:     slots[i],
			Key:      rankRowPrefix + professionAxis + "." + row.GuildID,
			Material: "SHIELD",
			Name:     "&f&l" + row.Name,
			Lore: []string{
				fmt.Sprintf("&7Posição: &f%d", start+i+1),
				"&7Tag: &f[" + row.Tag + "]",
				fmt.Sprintf("&7Nível somado: &f%s", rankTotal(professionAxis, row.Total)),
				fmt.Sprintf("&7Com profissão: &f%d&7 de &f%d", row.chosen, row.Members),
				"",
				"&eClique para ver por pessoa.",
			},
			Amount: 1,
		})
	}
	items = append(items, ui.Pager(page, pages, req.Base)...)
	items = append(items, peopleToggle(professionAxis))
	return menu.Fragment{Items: items}, nil
}

// professionMember is one member of the guild on the profession axis.
type professionMember struct {
	Member Member
	State  ui.ProfessionState
}

// renderProfessionMembers lists one guild's members by level. A member the
// plugin did not send still appears, with "Sem profissão": hiding them would
// silently shrink the guild.
func (m *Module) renderProfessionMembers(ctx context.Context, req menu.Request) (menu.Fragment, error) {
	g, err := m.repo.Get(ctx, req.Slug)
	if errors.Is(err, errs.ErrNotFound) {
		return menu.Fragment{}, nil
	}
	if err != nil {
		return menu.Fragment{}, err
	}
	members, err := m.repo.Members(ctx, g.ID)
	if err != nil {
		return menu.Fragment{}, err
	}
	index := professionIndex(req)
	rows := make([]professionMember, 0, len(members))
	for _, member := range members {
		rows = append(rows, professionMember{
			Member: member,
			State:  index[strings.ToLower(member.PlayerUUID)],
		})
	}
	sort.SliceStable(rows, func(i, j int) bool {
		if rows[i].State.MainLevel != rows[j].State.MainLevel {
			return rows[i].State.MainLevel > rows[j].State.MainLevel
		}
		return strings.ToLower(rows[i].Member.PlayerName) < strings.ToLower(rows[j].Member.PlayerName)
	})

	var total int64
	chosen := 0
	for _, row := range rows {
		if row.State.MainID != "" {
			total += int64(row.State.MainLevel)
			chosen++
		}
	}
	items := []ui.Item{{
		Slot: 4, Key: "guild_rank.header", Material: "SHIELD",
		Name: "&f&l" + g.Name,
		Lore: []string{
			"&7Tag: &f[" + g.Tag + "]",
			fmt.Sprintf("&7Nível somado: &f%s", rankTotal(professionAxis, total)),
			fmt.Sprintf("&7Com profissão: &f%d&7 de &f%d", chosen, len(rows)),
			"",
			"&8Os números vêm do plugin de",
			"&8profissões a cada clique.",
		},
		Amount: 1,
	}}
	start, end, _, slots := ui.PageBand(req.Screen0.ListSlots, req.Screen0.Size, len(rows), 1)
	for i, row := range rows[start:end] {
		lore := []string{fmt.Sprintf("&7Posição: &f%d", start+i+1)}
		if row.State.MainID == "" {
			lore = append(lore, "&7Profissão: &fNenhuma")
		} else {
			lore = append(lore,
				fmt.Sprintf("&7Profissão: &f%s", professionLabel(req.Professions.Catalog, row.State.MainID)),
				fmt.Sprintf("&7Nível: &f%d", row.State.MainLevel))
			if row.State.MainXPRequired > 0 {
				lore = append(lore, fmt.Sprintf("&7Carisma: &f%s &8/ &f%s",
					ui.AddThousands(row.State.MainXP), ui.AddThousands(row.State.MainXPRequired)))
			}
		}
		lore = append(lore, "&7"+roleLabel(row.Member.Role))
		items = append(items, ui.Item{
			Slot:     slots[i],
			Key:      "rank_member." + row.Member.PlayerUUID,
			Material: "PLAYER_HEAD",
			Name:     "&f&l" + row.Member.PlayerName,
			Lore:     lore,
			Amount:   1,
			Head:     &ui.Head{Name: row.Member.PlayerName, UUID: row.Member.PlayerUUID},
		})
	}
	items = append(items, peopleToggle(professionAxis))
	return menu.Fragment{Items: items}, nil
}

// professionLabel is the display name the PLUGIN gave an id. The API never
// invents one; a missing catalog falls back to the id instead of a blank row.
func professionLabel(catalog []ui.Profession, id string) string {
	for _, profession := range catalog {
		if profession.ID == id {
			return profession.Name
		}
	}
	return id
}

// peopleToggle is the switches' style: one item that says where the other view
// lives. It opens the PLAYER ranking of the same axis, so "por guilda" and "por
// pessoa" are one click apart.
func peopleToggle(axis string) ui.Item {
	return ui.Item{
		Slot: 50, Key: rankRowPrefix + "people." + axis, Material: "PLAYER_HEAD",
		Name: "&e&lVer por pessoa",
		Lore: []string{
			"&7Abre o placar individual",
			"&7do mesmo eixo.",
			"",
			"&eClique para trocar.",
		},
		Amount: 1,
	}
}
