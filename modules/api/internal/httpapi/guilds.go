package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"

	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/domain/guilds"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/shared/ui"
)

// GuildTagsSource is the ONE guild read that happens outside a menu: the tag
// map the plugin caches for `%ndsguilds_tag%`.
//
// Everything else — create, invite, chat, ranking, moderation — is a screen in
// `/nds`; a chest cannot draw a TAB line, so this map travels by route.
type GuildTagsSource interface {
	// TagMap answers the uuid → displayed tag map. With `colored` the tag
	// travels prefixed by its `&` color code; without it, the raw tag of every
	// plugin before the palette existed.
	TagMap(ctx context.Context, colored bool) (map[string]string, error)
	// ActiveTags is the tag list `/nds guild <tag>` completes from. It is a second
	// read on the same route so the plugin keeps ONE guild poll: the TAB map
	// and the chat address book arrive together.
	ActiveTags(ctx context.Context) ([]string, error)
}

// GuildTags is the uuid → displayed tag map behind `%ndsguilds_tag%`, plus the
// tag list the `/nds guild` command completes from.
//
// It exposes ONLY the tag the player chose to show — the public half of a guild
// membership by definition — and the tags of the active guilds, which the guild
// rankings already publish. Guild names, member lists and invitations never
// travel here.
func (h *Handlers) GuildTags(w http.ResponseWriter, r *http.Request) {
	if h.Guilds == nil {
		writeErr(w, http.StatusServiceUnavailable, "guildas desligadas")
		return
	}
	tags, err := h.Guilds.TagMap(r.Context(), r.URL.Query().Get("colors") == "1")
	if err != nil {
		h.mapError(w, err)
		return
	}
	guildTags, err := h.Guilds.ActiveTags(r.Context())
	if err != nil {
		h.mapError(w, err)
		return
	}
	if guildTags == nil {
		guildTags = []string{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"tags": tags, "guild_tags": guildTags})
}

// Compile-time guard: the domain module is the implementation the router wires.
var _ GuildTagsSource = (*guilds.Module)(nil)

// GuildSay is the `/nds guild <tag> <mensagem>` door. The chat is the one guild
// action that does not fit a chest: the player types and expects the line to
// leave. It is a bus command, not a click, so the journal and every event
// subscriber see the same `guild.message_sent` the menu flow publishes.
func (h *Handlers) GuildSay(w http.ResponseWriter, r *http.Request) {
	if h.Guilds == nil {
		writeErr(w, http.StatusServiceUnavailable, "guildas desligadas")
		return
	}
	var body struct {
		Tag    string `json:"tag"`
		Text   string `json:"text"`
		Admin  bool   `json:"admin"`
		Player struct {
			UUID string `json:"uuid"`
			Name string `json:"name"`
		} `json:"player"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, MaxBodyBytes)).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "corpo inválido")
		return
	}
	if !validUUID(body.Player.UUID) {
		writeErr(w, http.StatusBadRequest, "uuid do jogador inválido")
		return
	}
	if strings.TrimSpace(body.Player.Name) == "" {
		writeErr(w, http.StatusBadRequest, "nome do jogador é obrigatório")
		return
	}
	outcome, err := h.Bus.Send(r.Context(), guilds.SayCommand{
		Tag:        body.Tag,
		PlayerUUID: body.Player.UUID,
		PlayerName: body.Player.Name,
		Body:       body.Text,
		Admin:      body.Admin,
	})
	if err != nil {
		h.mapError(w, err)
		return
	}
	result, _ := outcome.Result.(ui.Result)
	writeJSON(w, http.StatusOK, result)
}
