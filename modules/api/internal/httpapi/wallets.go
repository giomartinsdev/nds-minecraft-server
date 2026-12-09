package httpapi

import (
	"net/http"

	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/domain/balance"
)

// Wallets is the aggregate the sidebar draws.
//
// ## Why one route with N uuids, and not one per player
//
// The sidebar redraws once a second, for every player online. One request with
// every uuid is one round trip per redraw; a route per player multiplies the RTT
// by how many are online and lets two rows of the same screen describe two
// different instants.
//
// The answer is ORDERED like the query, and a player with no wallet row comes back
// with zero — everybody starts at zero, and a sidebar with a blank line where a
// name should be is worse than a zero.
func (h *Handlers) Wallets(w http.ResponseWriter, r *http.Request) {
	if h.Balances == nil {
		writeErr(w, http.StatusInternalServerError, "carteiras não configuradas")
		return
	}
	query := r.URL.Query()
	uuids := query["uuid"]
	for _, id := range uuids {
		// One bad uuid fails the whole aggregate instead of being skipped: silently
		// dropping it would make the sidebar draw N-1 rows and the missing one
		// would look like a player with no coins.
		if !validUUID(id) {
			writeErr(w, http.StatusBadRequest, "uuid do jogador inválido: "+id)
			return
		}
	}
	wallets, err := h.Balances.Balances(r.Context(), balance.Query{UUIDs: uuids})
	if err != nil {
		h.mapError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"wallets": wallets})
}
