package httpapi

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/domain/notifications"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/shared/ui"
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
	// Mission is the live mission portrait, optional. An older plugin sends
	// none, and the feed then skips the completion notice for that player.
	Mission *feedMission `json:"mission,omitempty"`
}

// feedMission is the five numbers the daily missions measure. It is NOT the
// whole `Stats`: the ranking lists stay in the click body, and a poll every few
// seconds must carry only what the missions need.
type feedMission struct {
	PlaySeconds   int `json:"play_seconds"`
	MobsKilled    int `json:"mobs_killed"`
	BlocksMined   int `json:"blocks_mined"`
	DistanceCm    int `json:"distance_cm"`
	PlayersKilled int `json:"players_killed"`
	FishCaught    int `json:"fish_caught"`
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
// request would be one HTTP round-trip per player every few seconds. The whole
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
			Stats: missionStats(player.Mission),
		})
	}
	answer, err := h.Notifications.Feed(r.Context(), requests)
	if err != nil {
		h.mapError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, answer)
}

// missionStats turns the optional wire portrait into the `ui.Stats` the
// NDSCoin module reads. A nil stays nil: "not sent" must not become "all
// zeros", which would look like a fresh lifetime and mark nothing complete.
func missionStats(m *feedMission) *ui.Stats {
	if m == nil {
		return nil
	}
	return &ui.Stats{
		PlaySeconds:   m.PlaySeconds,
		MobsKilled:    m.MobsKilled,
		BlocksMined:   m.BlocksMined,
		DistanceCm:    m.DistanceCm,
		PlayersKilled: m.PlayersKilled,
		FishCaught:    m.FishCaught,
	}
}
