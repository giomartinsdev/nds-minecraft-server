package httpapi

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/domain/statistics"
)

// statsRow is one player in the sweep's batch.
//
// The field names are the SAME vocabulary the click body uses. The API should
// have one decoder for statistics, whoever sent them: the plugin sends them in a
// click, the CronJob sends them here, and a second spelling for the same number
// is a bug waiting to be found in the ranking rather than in the wire.
type statsRow struct {
	UUID          string `json:"uuid"`
	Name          string `json:"name"`
	PlaySeconds   int    `json:"play_seconds"`
	MobsKilled    int    `json:"mobs_killed"`
	BlocksMined   int    `json:"blocks_mined"`
	ItemsUsed     int    `json:"items_used"`
	Deaths        int    `json:"deaths"`
	DistanceCm    int    `json:"distance_cm"`
	PlayersKilled int    `json:"players_killed"`
}

// StatsBatch takes the snapshot of EVERY player in one request.
//
// ## Why this exists
//
// `content.player_stats` only learns about a player when that player opens their own
// profile, so the ranking shows whoever opened a profile and nobody else. The
// sweep job reads the statistics files the server ALREADY writes to disk, which
// covers everyone who ever played, online or not.
//
// ## Why a batch and not a route per player
//
// Fifty players would be fifty round trips and fifty transactions per run, for
// what is a single portrait of the server. One request is one transaction: the
// whole portrait lands, or none of it does.
//
// ## Why a bad row rejects the whole batch
//
// Silently skipping it would leave the ranking missing a player with no trace,
// which looks like "this player has no statistics" instead of "the job sent
// something wrong". The job is ours: it must fail loudly.
func (h *Handlers) StatsBatch(w http.ResponseWriter, r *http.Request) {
	if h.Stats == nil {
		writeErr(w, http.StatusInternalServerError, "estatísticas não configuradas")
		return
	}
	var body struct {
		Players []statsRow `json:"players"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, MaxBodyBytes)).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "corpo inválido")
		return
	}

	rows := make([]statistics.Row, 0, len(body.Players))
	for _, player := range body.Players {
		if !validUUID(player.UUID) {
			writeErr(w, http.StatusBadRequest, "uuid do jogador inválido: "+player.UUID)
			return
		}
		name := strings.TrimSpace(player.Name)
		if name == "" {
			// The name is the visible identity and the ranking's tie-break: a row
			// without one is a line nobody can read.
			writeErr(w, http.StatusBadRequest, "nome do jogador é obrigatório")
			return
		}
		rows = append(rows, statistics.Row{
			PlayerUUID:    player.UUID,
			PlayerName:    name,
			PlaySeconds:   int64(player.PlaySeconds),
			MobsKilled:    player.MobsKilled,
			BlocksMined:   player.BlocksMined,
			ItemsUsed:     player.ItemsUsed,
			Deaths:        player.Deaths,
			DistanceCm:    int64(player.DistanceCm),
			PlayersKilled: player.PlayersKilled,
		})
	}

	changed, err := h.Stats.UpsertBatch(r.Context(), rows)
	if err != nil {
		h.mapError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]int{
		"players": len(rows),
		"changed": changed,
	})
}
