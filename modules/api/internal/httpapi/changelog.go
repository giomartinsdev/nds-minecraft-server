package httpapi

import (
	"net/http"
)

// ChangelogLatest serves the single entry the world board draws.
//
// It is a read-only route: publishing happens only through the admin screen,
// where every action and prompt answer checks the admin flag. The plugin polls
// this route periodically, so the payload deliberately carries only the newest
// entry.
func (h *Handlers) ChangelogLatest(w http.ResponseWriter, r *http.Request) {
	if h.Changelog == nil {
		writeErr(w, http.StatusInternalServerError, "changelog não configurado")
		return
	}
	snapshot, err := h.Changelog.Latest(r.Context())
	if err != nil {
		h.mapError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, snapshot)
}
