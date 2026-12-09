package httpapi

import (
	"net/http"
	"strings"
)

// InboxSnapshot returns the player's novidades as JSON.
//
// ## Why this route exists before there is an SSE
//
// The chest draws the inbox through a menu render, which is a screen, not a
// feed. A future SSE (or a web panel) needs the same facts as structured data:
// the badge number and one row per novidade, each with kind, instant, title and
// material. This route is that shape today, so the stream can be added without
// changing the query or re-deriving the seven-table UNION elsewhere.
//
// Reading is a pure read: it does NOT move the watermark. Only the chest's
// "Marcar como lidas" click does, exactly like the screen.
func (h *Handlers) InboxSnapshot(w http.ResponseWriter, r *http.Request) {
	if h.Inbox == nil {
		writeErr(w, http.StatusInternalServerError, "caixa de entrada não configurada")
		return
	}
	playerUUID := strings.TrimSpace(r.URL.Query().Get("uuid"))
	if !validUUID(playerUUID) {
		writeErr(w, http.StatusBadRequest, "uuid do jogador inválido")
		return
	}
	snapshot, err := h.Inbox.Feed(r.Context(), playerUUID)
	if err != nil {
		h.mapError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, snapshot)
}
