package httpapi

import (
	"context"
	"net/http"

	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/domain/guilds"
)

// GuildTagsSource is the ONE guild read that happens outside a menu: the tag
// map the plugin caches for `%ndsguilds_tag%`.
//
// Everything else — create, invite, chat, ranking, moderation — is a screen in
// `/nds`; a chest cannot draw a TAB line, so this map travels by route.
type GuildTagsSource interface {
	TagMap(ctx context.Context) (map[string]string, error)
}

// GuildTags is the uuid → displayed tag map behind `%ndsguilds_tag%`.
//
// It exposes ONLY the tag the player chose to show — the public half of a guild
// membership by definition. Guild names, member lists and invitations never
// travel here.
func (h *Handlers) GuildTags(w http.ResponseWriter, r *http.Request) {
	if h.Guilds == nil {
		writeErr(w, http.StatusServiceUnavailable, "guildas desligadas")
		return
	}
	tags, err := h.Guilds.TagMap(r.Context())
	if err != nil {
		h.mapError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"tags": tags})
}

// Compile-time guard: the domain module is the implementation the router wires.
var _ GuildTagsSource = (*guilds.Module)(nil)
