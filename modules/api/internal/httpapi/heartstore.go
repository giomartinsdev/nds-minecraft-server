package httpapi

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/domain/heartstore"
)

// The NDSHearts persistence routes are a DUMB MIRROR of the plugin's state.
//
// ## Why the plugin needs these routes
//
// The plugin owns the rules (ownership, progress, cooldown), but the game server
// can run outside the cluster and cannot reach the in-cluster Postgres. The
// public API is the bridge; the rows stay in one database. The menu layer does
// NOT read these tables — the collection portrait keeps travelling in every
// request, from the plugin. That is what makes this a mirror and not a second
// source of truth.
//
// ## Why every write is idempotent
//
// The plugin has a single writer and may retry after a timeout. `put` is an
// upsert and the guarded delete names the owner in the WHERE. Repeating any of
// them cannot duplicate a heart or remove one from a player who is not its
// owner.

const maxHeartKeyLen = 128

// heartKey validates a kind/ability. It is a path segment, so it also refuses
// anything that would make two different keys collide after trimming.
func heartKey(raw string) (string, bool) {
	key := strings.TrimSpace(raw)
	if key == "" || len(key) > maxHeartKeyLen {
		return "", false
	}
	return key, true
}

// heartPathParam reads a path segment the way the plugin wrote it. chi hands
// back the RAW segment; the plugin URL-encodes the key, so a `kind` with a
// non-ASCII character would be stored encoded and never match the catalog.
func heartPathParam(r *http.Request, name string) string {
	raw := chi.URLParam(r, name)
	decoded, err := url.PathUnescape(raw)
	if err != nil {
		return raw
	}
	return decoded
}

func decodeHeartBody(w http.ResponseWriter, r *http.Request, into any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, MaxBodyBytes)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(into); err != nil {
		writeErr(w, http.StatusBadRequest, "corpo inválido: "+err.Error())
		return false
	}
	return true
}

func (h *Handlers) requireHearts(w http.ResponseWriter) bool {
	if h.Hearts == nil {
		writeErr(w, http.StatusInternalServerError, "persistência de corações não configurada")
		return false
	}
	return true
}

// ListHeartOwners answers the whole ownership table plus the trade counter of
// currently owned hearts. Called once on plugin boot: the jar knows how many
// trades each ownership spent and starts a fresh 0/5 when a heart leaves the pool.
func (h *Handlers) ListHeartOwners(w http.ResponseWriter, r *http.Request) {
	if !h.requireHearts(w) {
		return
	}
	owners, err := h.Hearts.Owners(r.Context())
	if err != nil {
		h.mapError(w, err)
		return
	}
	transfers, err := h.Hearts.Transfers(r.Context())
	if err != nil {
		h.mapError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"owners":    owners,
		"transfers": transfers,
	})
}

// PutHeartOwner assigns a heart. Upsert: the last write wins, which is exactly
// the admin transfer the plugin already decided to make.
func (h *Handlers) PutHeartOwner(w http.ResponseWriter, r *http.Request) {
	if !h.requireHearts(w) {
		return
	}
	kind, ok := heartKey(heartPathParam(r, "kind"))
	if !ok {
		writeErr(w, http.StatusBadRequest, "kind do coração inválido")
		return
	}
	var body struct {
		Owner string `json:"owner"`
		// Transfers is the counter of the current ownership cycle. Omitted by an
		// old jar, which means zero — the same value a fresh acquisition has.
		Transfers int `json:"transfers"`
	}
	if !decodeHeartBody(w, r, &body) {
		return
	}
	owner := strings.TrimSpace(body.Owner)
	if !validUUID(owner) {
		writeErr(w, http.StatusBadRequest, "uuid do dono inválido")
		return
	}
	if body.Transfers < 0 || body.Transfers > heartstore.MaxTransfers {
		writeErr(w, http.StatusBadRequest, "contador de trocas fora do limite")
		return
	}
	if err := h.Hearts.PutOwner(r.Context(), kind, owner, body.Transfers); err != nil {
		h.mapError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// DeleteHeartOwner removes a heart only when the caller is its owner and resets
// its trade counter in the same transaction. A 200 with `deleted:false` is not
// an error: the plugin's revoke is a no-op when somebody else owns the heart,
// and the caller does not need to distinguish the cases.
func (h *Handlers) DeleteHeartOwner(w http.ResponseWriter, r *http.Request) {
	if !h.requireHearts(w) {
		return
	}
	kind, ok := heartKey(heartPathParam(r, "kind"))
	if !ok {
		writeErr(w, http.StatusBadRequest, "kind do coração inválido")
		return
	}
	owner := strings.TrimSpace(r.URL.Query().Get("owner"))
	if !validUUID(owner) {
		writeErr(w, http.StatusBadRequest, "uuid do dono inválido")
		return
	}
	deleted, err := h.Hearts.DeleteOwner(r.Context(), kind, owner)
	if err != nil {
		h.mapError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"deleted": deleted})
}

// DeleteHeartOwners removes every heart of one player — the admin "take all" —
// and resets each returned heart's trade counter.
func (h *Handlers) DeleteHeartOwners(w http.ResponseWriter, r *http.Request) {
	if !h.requireHearts(w) {
		return
	}
	owner := strings.TrimSpace(r.URL.Query().Get("owner"))
	if !validUUID(owner) {
		writeErr(w, http.StatusBadRequest, "uuid do dono inválido")
		return
	}
	deleted, err := h.Hearts.DeleteOwners(r.Context(), owner)
	if err != nil {
		h.mapError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]int64{"deleted": deleted})
}

// GetHeartProgress answers one player's progress. Called on join, so the plugin
// never blocks the game thread on a per-ability read.
func (h *Handlers) GetHeartProgress(w http.ResponseWriter, r *http.Request) {
	if !h.requireHearts(w) {
		return
	}
	id := strings.TrimSpace(chi.URLParam(r, "uuid"))
	if !validUUID(id) {
		writeErr(w, http.StatusBadRequest, "uuid do jogador inválido")
		return
	}
	progress, err := h.Hearts.Progress(r.Context(), id)
	if err != nil {
		h.mapError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"progress": progress})
}

func (h *Handlers) PutHeartProgress(w http.ResponseWriter, r *http.Request) {
	if !h.requireHearts(w) {
		return
	}
	id := strings.TrimSpace(chi.URLParam(r, "uuid"))
	if !validUUID(id) {
		writeErr(w, http.StatusBadRequest, "uuid do jogador inválido")
		return
	}
	kind, ok := heartKey(heartPathParam(r, "kind"))
	if !ok {
		writeErr(w, http.StatusBadRequest, "kind do coração inválido")
		return
	}
	var body struct {
		Progress int `json:"progress"`
	}
	if !decodeHeartBody(w, r, &body) {
		return
	}
	if body.Progress < 0 {
		writeErr(w, http.StatusBadRequest, "progresso não pode ser negativo")
		return
	}
	if err := h.Hearts.PutProgress(r.Context(), id, kind, body.Progress); err != nil {
		h.mapError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handlers) DeleteHeartProgressKind(w http.ResponseWriter, r *http.Request) {
	if !h.requireHearts(w) {
		return
	}
	id := strings.TrimSpace(chi.URLParam(r, "uuid"))
	if !validUUID(id) {
		writeErr(w, http.StatusBadRequest, "uuid do jogador inválido")
		return
	}
	kind, ok := heartKey(heartPathParam(r, "kind"))
	if !ok {
		writeErr(w, http.StatusBadRequest, "kind do coração inválido")
		return
	}
	if err := h.Hearts.DeleteProgressKind(r.Context(), id, kind); err != nil {
		h.mapError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handlers) DeleteHeartProgress(w http.ResponseWriter, r *http.Request) {
	if !h.requireHearts(w) {
		return
	}
	id := strings.TrimSpace(chi.URLParam(r, "uuid"))
	if !validUUID(id) {
		writeErr(w, http.StatusBadRequest, "uuid do jogador inválido")
		return
	}
	if err := h.Hearts.DeleteProgress(r.Context(), id); err != nil {
		h.mapError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// GetHeartCooldowns answers every cooldown of one player. Called on join, so a
// use of an ability never blocks the game thread on a network read.
func (h *Handlers) GetHeartCooldowns(w http.ResponseWriter, r *http.Request) {
	if !h.requireHearts(w) {
		return
	}
	id := strings.TrimSpace(chi.URLParam(r, "uuid"))
	if !validUUID(id) {
		writeErr(w, http.StatusBadRequest, "uuid do jogador inválido")
		return
	}
	cooldowns, err := h.Hearts.Cooldowns(r.Context(), id)
	if err != nil {
		h.mapError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"cooldowns": cooldowns})
}

func (h *Handlers) GetHeartCooldown(w http.ResponseWriter, r *http.Request) {
	if !h.requireHearts(w) {
		return
	}
	id := strings.TrimSpace(chi.URLParam(r, "uuid"))
	if !validUUID(id) {
		writeErr(w, http.StatusBadRequest, "uuid do jogador inválido")
		return
	}
	ability, ok := heartKey(heartPathParam(r, "ability"))
	if !ok {
		writeErr(w, http.StatusBadRequest, "habilidade inválida")
		return
	}
	ready, err := h.Hearts.Cooldown(r.Context(), id, ability)
	if err != nil {
		h.mapError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]int64{"ready_at": ready})
}

func (h *Handlers) PutHeartCooldown(w http.ResponseWriter, r *http.Request) {
	if !h.requireHearts(w) {
		return
	}
	id := strings.TrimSpace(chi.URLParam(r, "uuid"))
	if !validUUID(id) {
		writeErr(w, http.StatusBadRequest, "uuid do jogador inválido")
		return
	}
	ability, ok := heartKey(heartPathParam(r, "ability"))
	if !ok {
		writeErr(w, http.StatusBadRequest, "habilidade inválida")
		return
	}
	var body struct {
		ReadyAt int64 `json:"ready_at"`
	}
	if !decodeHeartBody(w, r, &body) {
		return
	}
	if body.ReadyAt < 0 {
		writeErr(w, http.StatusBadRequest, "ready_at não pode ser negativo")
		return
	}
	if err := h.Hearts.PutCooldown(r.Context(), id, ability, body.ReadyAt); err != nil {
		h.mapError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
