package httpapi

import (
	"net/http"

	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/domain/poll"
)

// Announcements is the poll-result queue the PLUGIN drains.
//
// ## Why the broadcast is a route and not `Result.Announce`
//
// `announce` travels inside a click's answer, so it can only reach players when
// somebody clicks. The end of a poll is a clock event: it must reach the server
// even if nobody is holding a menu open. The plugin polls this route and
// broadcasts each line itself — the API has no audience.
//
// The route is behind the API key like the rest: a line written for every player
// on the server is not public data.
func (h *Handlers) Announcements(w http.ResponseWriter, r *http.Request) {
	outcome, err := h.Bus.Send(r.Context(), poll.AnnounceQuery{})
	if err != nil {
		h.mapError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, outcome.Result)
}

// MarkAnnounced is the plugin saying "the line went out".
//
// The mark lives in `content.polls.announced_at` and not in the plugin's memory: a deploy
// restarts the plugin, and an in-memory mark would replay the result of every
// poll that ever ended on the next boot. Repeating the call is harmless.
func (h *Handlers) MarkAnnounced(w http.ResponseWriter, r *http.Request) {
	slug := idParam(r)
	if slug == "" {
		writeErr(w, http.StatusBadRequest, "slug da enquete é obrigatório")
		return
	}
	outcome, err := h.Bus.Send(r.Context(), poll.AnnounceCommand{Slug: slug})
	if err != nil {
		h.mapError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, outcome.Result)
}
