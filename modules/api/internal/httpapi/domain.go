package httpapi

import (
	"context"
	"net/http"
)

// DomainConfigSource is what GET /v1/nds-domain/config reads. `Resolve`
// returns the full catalogue resolved to defaults plus the explicit overrides
// currently stored; the plugins use the overrides map so local config/SQLite
// values remain the fallback until an admin changes a row in the panel.
type DomainConfigSource interface {
	Resolve(ctx context.Context) (settings map[string]string, overrides map[string]string, err error)
}

// DomainConfig serves the resolved central domain settings.
func (h *Handlers) DomainConfig(w http.ResponseWriter, r *http.Request) {
	if h.Domain == nil {
		writeErr(w, http.StatusInternalServerError, "domínio não configurado")
		return
	}
	settings, overrides, err := h.Domain.Resolve(r.Context())
	if err != nil {
		h.Log.Error("domain config", "error", err)
		writeErr(w, http.StatusInternalServerError, "não consegui ler a config")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"settings":  settings,
		"overrides": overrides,
	})
}
