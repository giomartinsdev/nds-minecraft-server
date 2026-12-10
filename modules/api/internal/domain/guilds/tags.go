package guilds

import (
	"context"
)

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
func (m *Module) TagMap(ctx context.Context) (map[string]string, error) {
	return m.repo.AllTagChoices(ctx)
}

// ActiveTags is the address book of the guild chat: the tags `/guild <tag> ...`
// can reach, which is what the plugin offers in tab-completion. It is public on
// purpose — the same tags already travel in the guild rankings — and it lists
// only ACTIVE guilds.
func (m *Module) ActiveTags(ctx context.Context) ([]string, error) {
	return m.repo.ActiveTags(ctx)
}
