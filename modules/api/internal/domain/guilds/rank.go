package guilds

import (
	"context"
	"errors"
	"fmt"

	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/domain/menu"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/shared/errs"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/shared/ui"
)

// rankAxes is every column of the guild scoreboard. The same list drives the
// renderers and the hub buttons, so a new axis is added in one place.
var rankAxes = []string{"playtime", "mobs", "blocks", "items", "deaths", "distance", "pvp"}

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
	}
	return axis
}

// rankTotal formats one axis total. Distance is stored in centimetres and reads
// badly as a raw number; the rest are plain counts.
func rankTotal(axis string, total int64) string {
	if axis == "distance" {
		return fmt.Sprintf("%s m", ui.AddThousands(int(total/100)))
	}
	return ui.AddThousands(int(total))
}

// renderRankGuild draws one guild ranking. The screen carries two modes in the
// same id, like the poll page trick: no slug (or a numeric page) lists the
// GUILDS; a guild id lists its MEMBERS — the "ver por pessoa" side of the
// switch.
func (m *Module) renderRankGuild(axis string) menu.Renderer {
	return func(ctx context.Context, req menu.Request) (menu.Fragment, error) {
		if req.Slug != "" && !pageIsNumber(req.Slug) {
			return m.renderRankMembers(ctx, req, axis)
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
