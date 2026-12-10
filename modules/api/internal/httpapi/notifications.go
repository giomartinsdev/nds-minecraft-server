package httpapi

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/domain/notifications"
)

// maxFeedPlayers bounds one poll. The plugin sends the ONLINE roster, so the
// number is a server's capacity, not a page size; the limit exists to reject a
// malformed body instead of running a thousand queries.
const maxFeedPlayers = 200

// feedPlayer is one player in the plugin's batch. `since` is optional: the first
// poll after a restart may not have a cursor yet, and the module then falls back
// to its default window.
type feedPlayer struct {
	UUID  string `json:"uuid"`
	Name  string `json:"name"`
	Since string `json:"since,omitempty"`
}

type feedRequest struct {
	Players []feedPlayer `json:"players"`
}

// NotificationsFeed answers what happened to each online player since the last
// notice the plugin showed.
//
// ## Why POST and a batch
//
// The cursor is per player and travels in the body; a GET with one UUID per
// request would be one HTTP round-trip per player every two seconds. The whole
// roster goes in one request and comes back in one answer, exactly like the
// wallet aggregate the sidebar already drains.
func (h *Handlers) NotificationsFeed(w http.ResponseWriter, r *http.Request) {
	if h.Notifications == nil {
		writeErr(w, http.StatusInternalServerError, "notificações não configuradas")
		return
	}
	var body feedRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "corpo inválido")
		return
	}
	if len(body.Players) == 0 {
		writeErr(w, http.StatusBadRequest, "nenhum jogador no pedido")
		return
	}
	if len(body.Players) > maxFeedPlayers {
		writeErr(w, http.StatusBadRequest, "jogadores demais no pedido")
		return
	}
	requests := make([]notifications.FeedRequest, 0, len(body.Players))
	for _, player := range body.Players {
		if !validUUID(strings.TrimSpace(player.UUID)) {
			writeErr(w, http.StatusBadRequest, "uuid do jogador inválido")
			return
		}
		var since time.Time
		if raw := strings.TrimSpace(player.Since); raw != "" {
			parsed, err := time.Parse(time.RFC3339Nano, raw)
			if err != nil {
				writeErr(w, http.StatusBadRequest, "since inválido")
				return
			}
			since = parsed
		}
		requests = append(requests, notifications.FeedRequest{
			UUID:  strings.TrimSpace(player.UUID),
			Name:  strings.TrimSpace(player.Name),
			Since: since,
		})
	}
	answer, err := h.Notifications.Feed(r.Context(), requests)
	if err != nil {
		h.mapError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, answer)
}
