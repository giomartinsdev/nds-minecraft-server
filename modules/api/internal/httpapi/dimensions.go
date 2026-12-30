package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/domain/dimensions"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/shared/ui"
)

// DimensionsConfig serves the resolved dimension pass configuration.
func (h *Handlers) DimensionsConfig(w http.ResponseWriter, r *http.Request) {
	if h.Dimensions == nil {
		writeErr(w, http.StatusInternalServerError, "dimensões não configuradas")
		return
	}
	cfg, err := h.Dimensions.Config(r.Context())
	if err != nil {
		h.mapError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, cfg)
}

// DimensionsPurchase debits the configured price and opens a timed session.
// Business refusals are HTTP 200 with ok:false and the current balance so the
// plugin has one response shape to handle.
func (h *Handlers) DimensionsPurchase(w http.ResponseWriter, r *http.Request) {
	if h.Dimensions == nil {
		writeErr(w, http.StatusInternalServerError, "dimensões não configuradas")
		return
	}
	var body struct {
		UUID      string `json:"uuid"`
		Name      string `json:"name"`
		Dimension string `json:"dimension"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, MaxBodyBytes)
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "corpo inválido")
		return
	}
	if !validUUID(body.UUID) {
		writeErr(w, http.StatusBadRequest, "uuid do jogador inválido")
		return
	}
	if strings.TrimSpace(body.Name) == "" {
		writeErr(w, http.StatusBadRequest, "nome do jogador é obrigatório")
		return
	}
	dim := strings.ToLower(strings.TrimSpace(body.Dimension))
	if dim != dimensions.DimNether && dim != dimensions.DimEnd {
		writeErr(w, http.StatusBadRequest, "dimensão inválida")
		return
	}
	player := ui.Player{UUID: body.UUID, Name: body.Name}
	outcome, err := h.Dimensions.Purchase(r.Context(), player, dim)
	if errors.Is(err, dimensions.ErrInsufficientFunds) {
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":      false,
			"code":    "insufficient_funds",
			"balance": outcome.Balance,
			"message": "saldo insuficiente",
		})
		return
	}
	if errors.Is(err, dimensions.ErrActiveSession) {
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":      false,
			"code":    "already_active",
			"balance": outcome.Balance,
			"message": "já existe um ingresso ativo",
		})
		return
	}
	if errors.Is(err, dimensions.ErrUnknownDimension) {
		writeErr(w, http.StatusBadRequest, "dimensão inválida")
		return
	}
	if err != nil {
		h.mapError(w, err)
		return
	}
	h.Log.Info("dimension purchase",
		"player", player.Name, "uuid", player.UUID,
		"dimension", outcome.Dimension, "price", outcome.Price,
		"session", outcome.SessionID, "balance", outcome.Balance)
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":               true,
		"session_id":       outcome.SessionID,
		"dimension":        outcome.Dimension,
		"price":            outcome.Price,
		"duration_seconds": outcome.DurationSeconds,
		"expires_at_ms":    outcome.ExpiresAtMillis,
		"balance":          outcome.Balance,
	})
}

// DimensionsEnd closes a session (timeout, death, quit, kick, shutdown). It is
// idempotent and accepts a return_on_join marker so the next login goes home.
func (h *Handlers) DimensionsEnd(w http.ResponseWriter, r *http.Request) {
	if h.Dimensions == nil {
		writeErr(w, http.StatusInternalServerError, "dimensões não configuradas")
		return
	}
	var body struct {
		SessionID    string `json:"session_id"`
		UUID         string `json:"uuid"`
		Reason       string `json:"reason"`
		ReturnOnJoin bool   `json:"return_on_join"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, MaxBodyBytes)
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "corpo inválido")
		return
	}
	if !validUUID(body.UUID) {
		writeErr(w, http.StatusBadRequest, "uuid do jogador inválido")
		return
	}
	if _, err := uuid.Parse(body.SessionID); err != nil {
		writeErr(w, http.StatusBadRequest, "id da sessão inválido")
		return
	}
	if err := h.Dimensions.EndSession(r.Context(), body.SessionID,
		body.UUID, strings.TrimSpace(body.Reason), body.ReturnOnJoin); err != nil {
		h.mapError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// DimensionsClaimReturn consumes the pending return marker for a joining
// player. The answer tells the plugin whether to send them to the main spawn.
func (h *Handlers) DimensionsClaimReturn(w http.ResponseWriter, r *http.Request) {
	if h.Dimensions == nil {
		writeErr(w, http.StatusInternalServerError, "dimensões não configuradas")
		return
	}
	var body struct {
		UUID string `json:"uuid"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, MaxBodyBytes)
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "corpo inválido")
		return
	}
	if !validUUID(body.UUID) {
		writeErr(w, http.StatusBadRequest, "uuid do jogador inválido")
		return
	}
	pending, err := h.Dimensions.ClaimReturn(r.Context(), body.UUID)
	if err != nil {
		h.mapError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"return_to_spawn": pending})
}

// DimensionsActive returns the active session of one player, if any.
func (h *Handlers) DimensionsActive(w http.ResponseWriter, r *http.Request) {
	if h.Dimensions == nil {
		writeErr(w, http.StatusInternalServerError, "dimensões não configuradas")
		return
	}
	id := strings.TrimSpace(r.URL.Query().Get("uuid"))
	if !validUUID(id) {
		writeErr(w, http.StatusBadRequest, "uuid do jogador inválido")
		return
	}
	session, active, err := h.Dimensions.Active(r.Context(), id)
	if err != nil {
		h.mapError(w, err)
		return
	}
	if !active {
		writeJSON(w, http.StatusOK, map[string]any{"active": false})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"active":           true,
		"session_id":       session.ID,
		"dimension":        session.Dimension,
		"price":            session.Price,
		"duration_seconds": session.DurationSeconds,
		"expires_at":       session.ExpiresAt.UTC().Format(time.RFC3339Nano),
		"expires_at_ms":    session.ExpiresAt.UnixMilli(),
	})
}

// DimensionsSetSpawn persists one spawn point configured by `/ndsa dimensoes setspawn`.
func (h *Handlers) DimensionsSetSpawn(w http.ResponseWriter, r *http.Request) {
	if h.Dimensions == nil {
		writeErr(w, http.StatusInternalServerError, "dimensões não configuradas")
		return
	}
	dim := strings.ToLower(strings.TrimSpace(chi.URLParam(r, "dim")))
	if dim != "main" && dim != dimensions.DimNether && dim != dimensions.DimEnd {
		writeErr(w, http.StatusBadRequest, "dimensão inválida (use main, nether ou end)")
		return
	}
	var body dimensions.Spawn
	r.Body = http.MaxBytesReader(w, r.Body, MaxBodyBytes)
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "corpo inválido")
		return
	}
	body.World = strings.TrimSpace(body.World)
	if body.World == "" {
		writeErr(w, http.StatusBadRequest, "mundo do spawn é obrigatório")
		return
	}
	if err := h.Dimensions.SetSpawn(r.Context(), dim, body); err != nil {
		h.mapError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}
