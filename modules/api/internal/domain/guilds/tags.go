package guilds

import (
	"context"
	"strings"
)

// TagColor is one entry of the tag palette. `Code` is the chat color letter
// (`c` for `&c`), `Dye` the item the screen draws, `Label` the name the player
// reads. The database stores only `Name`.
type TagColor struct {
	Name  string
	Code  string
	Dye   string
	Label string
}

// tagPalette is the palette the tags screen offers. It is CURATED and not the
// 16 chat colors: every entry has a dye that actually looks like the color, and
// the first entry is the default — a tag with no color renders exactly like it
// did before the palette existed.
var tagPalette = []TagColor{
	{Name: "white", Code: "f", Dye: "WHITE_DYE", Label: "Branco"},
	{Name: "gray", Code: "7", Dye: "GRAY_DYE", Label: "Cinza"},
	{Name: "black", Code: "0", Dye: "BLACK_DYE", Label: "Preto"},
	{Name: "red", Code: "c", Dye: "RED_DYE", Label: "Vermelho"},
	{Name: "gold", Code: "6", Dye: "ORANGE_DYE", Label: "Dourado"},
	{Name: "yellow", Code: "e", Dye: "YELLOW_DYE", Label: "Amarelo"},
	{Name: "green", Code: "a", Dye: "LIME_DYE", Label: "Verde"},
	{Name: "dark_green", Code: "2", Dye: "GREEN_DYE", Label: "Verde-escuro"},
	{Name: "aqua", Code: "b", Dye: "LIGHT_BLUE_DYE", Label: "Azul-claro"},
	{Name: "dark_aqua", Code: "3", Dye: "CYAN_DYE", Label: "Ciano"},
	{Name: "blue", Code: "9", Dye: "LAPIS_LAZULI", Label: "Azul"},
	{Name: "light_purple", Code: "d", Dye: "MAGENTA_DYE", Label: "Lilás"},
	{Name: "dark_purple", Code: "5", Dye: "PURPLE_DYE", Label: "Roxo"},
}

// tagColor resolves a palette name. An unknown or empty name is the DEFAULT
// (white): a row written by a future palette must never take a tag down.
func tagColor(name string) TagColor {
	name = strings.ToLower(strings.TrimSpace(name))
	for _, color := range tagPalette {
		if color.Name == name {
			return color
		}
	}
	return tagPalette[0]
}

// tagColorExists reports whether a name is part of the palette. The action
// refuses anything else, so a crafted click cannot store arbitrary text.
func tagColorExists(name string) bool {
	for _, color := range tagPalette {
		if color.Name == name {
			return true
		}
	}
	return false
}

// tagLabel is the tag as the menus print it: brackets and the color painted by
// the guild that owns it. `color` is the palette name of the GUILD's color
// (`""` — the default — is white).
func tagLabel(tag, color string) string {
	return "&" + tagColor(color).Code + "[" + tag + "]"
}

// TagMap is the tag each player chose to show. It is the ONLY public piece of a
// guild membership: no name, no guild, no member list — just the label the
// player picked on the profile screen.
//
// ## Why this route exists at all
//
// Everything about guilds lives in the `/nds` screens: create, invite, chat,
// tags, ranking. The one thing a chest cannot draw is the TAB scoreboard line,
// which PlaceholderAPI asks for by UUID. This map is what `%ndsguilds_tag%`
// answers from; the plugin caches it and nothing else leaves the menu.
//
// ## Colored on request
//
// A colored tag travels as `&cLOB` only when the caller asks (`colors=1`): an
// older plugin that does not translate the code keeps receiving the raw tag it
// has always drawn, instead of printing `&c` in the TAB.
//
// ## Whose color it is
//
// The color belongs to the GUILD that owns the tag (`guild.registry.color`), not to the
// player who shows it: the owner paints it once and every member wearing the tag
// gets the same `&c`. A tag no guild owns (an admin grant) is always white, and
// the historical per-player column (`guild.tag_choices.color`) no longer paints
// anything — it is history the boot backfill reads once.
func (m *Module) TagMap(ctx context.Context, colored bool) (map[string]string, error) {
	chosen, err := m.repo.AllTagChoices(ctx)
	if err != nil {
		return nil, err
	}
	out := make(map[string]string, len(chosen))
	for uuid, choice := range chosen {
		if colored {
			out[uuid] = "&" + tagColor(choice.Color).Code + choice.Tag
			continue
		}
		out[uuid] = choice.Tag
	}
	return out, nil
}

// ActiveTags is the address book of the guild chat: the tags `/nds guild <tag> ...`
// can reach, which is what the plugin offers in tab-completion. It is public on
// purpose — the same tags already travel in the guild rankings — and it lists
// only ACTIVE guilds.
func (m *Module) ActiveTags(ctx context.Context) ([]string, error) {
	return m.repo.ActiveTags(ctx)
}
