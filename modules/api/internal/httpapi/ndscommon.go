package httpapi

import (
	"context"
	"net/http"
)

// MountsConfigSource is what GET /v1/ndscommon/config reads: the resolved
// `ndscommon.*` map the mount plugin applies. It is a structural interface so
// the HTTP layer stays out of the domain package's concrete repo, and a nil
// source disables the route (a test that does not care gets no route instead of
// a nil panic).
type MountsConfigSource interface {
	Values(ctx context.Context) (map[string]string, error)
}

// NDSCommonConfig serves the gameplay numbers of the mount plugin.
//
// The plugin is the bridge between the database and the world: the game server
// may live outside the cluster and cannot reach Postgres. This route is the
// ONLY thing the plugin needs to read, and it returns the catalogue already
// resolved to defaults — so "never touched" and "set to the default" are the
// same response and the plugin has one code path.
func (h *Handlers) NDSCommonConfig(w http.ResponseWriter, r *http.Request) {
	if h.Mounts == nil {
		writeErr(w, http.StatusInternalServerError, "ndscommon não configurado")
		return
	}
	settings, err := h.Mounts.Values(r.Context())
	if err != nil {
		h.Log.Error("ndscommon config", "error", err)
		writeErr(w, http.StatusInternalServerError, "não consegui ler a config")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"settings": settings})
}
