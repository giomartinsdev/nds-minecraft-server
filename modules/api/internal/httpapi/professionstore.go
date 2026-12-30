package httpapi

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/domain/professionstore"
)

// The NDSProfessions persistence routes are a DUMB MIRROR of the plugin's
// state. The plugin decides XP, levels and abilities; the API stores what the
// plugin sends. The menu keeps reading the profession portrait from the plugin
// in every request, so these tables are not a second source of truth.
//
// Every write is idempotent: player rows are upserted by UUID, settings by key,
// blocks by coordinates, and the legacy import is guarded by a marker plus
// ON CONFLICT DO NOTHING.

const (
	maxProfessionKeyLen   = 256
	maxProfessionNameLen  = 64
	maxProfessionValueLen = 4096
	// Import carries the whole legacy SQLite snapshot in one request, including
	// encoded inventories of placed blocks; it needs more room than a click.
	maxProfessionImportBytes = 8 << 20
)

func professionPathParam(r *http.Request, name string) string {
	raw := chi.URLParam(r, name)
	decoded, err := url.PathUnescape(raw)
	if err != nil {
		return raw
	}
	return decoded
}

func professionKey(raw string) (string, bool) {
	key := strings.TrimSpace(raw)
	if key == "" || len(key) > maxProfessionKeyLen {
		return "", false
	}
	return key, true
}

func decodeProfessionBody(w http.ResponseWriter, r *http.Request, into any, maxBytes int64) bool {
	r.Body = http.MaxBytesReader(w, r.Body, maxBytes)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(into); err != nil {
		writeErr(w, http.StatusBadRequest, "corpo inválido: "+err.Error())
		return false
	}
	return true
}

func (h *Handlers) requireProfessions(w http.ResponseWriter) bool {
	if h.Professions == nil {
		writeErr(w, http.StatusInternalServerError, "persistência de profissões não configurada")
		return false
	}
	return true
}

func normalizeProfessionPlayer(p professionstore.Player) (professionstore.Player, string) {
	p.UUID = strings.TrimSpace(p.UUID)
	if !validUUID(p.UUID) {
		return p, "uuid do jogador inválido"
	}
	p.Name = strings.TrimSpace(p.Name)
	if len(p.Name) > maxProfessionNameLen {
		return p, "nome do jogador longo demais"
	}
	p.MainProf = strings.TrimSpace(p.MainProf)
	if len(p.MainProf) > maxProfessionNameLen {
		return p, "profissão inválida"
	}
	if p.MainLevel < 1 {
		return p, "nível da profissão inválido"
	}
	if p.MainXP < 0 {
		return p, "xp da profissão não pode ser negativo"
	}
	return p, ""
}

func normalizeProfessionSetting(s professionstore.Setting) (professionstore.Setting, string) {
	key, ok := professionKey(s.Key)
	if !ok {
		return s, "chave de configuração inválida"
	}
	if len(s.Value) > maxProfessionValueLen {
		return s, "valor de configuração longo demais"
	}
	s.Key = key
	return s, ""
}

func normalizeProfessionBlock(b professionstore.Block) (professionstore.Block, string) {
	b.World = strings.TrimSpace(b.World)
	if !validUUID(b.World) {
		return b, "mundo do bloco inválido"
	}
	b.Owner = strings.TrimSpace(b.Owner)
	if !validUUID(b.Owner) {
		return b, "dono do bloco inválido"
	}
	b.Kind = strings.TrimSpace(b.Kind)
	if b.Kind == "" || len(b.Kind) > maxProfessionNameLen {
		return b, "tipo do bloco inválido"
	}
	return b, ""
}

// ListProfessionPlayers answers the stored profession rows. The plugin loads
// this whole snapshot on boot so joins never pay for an HTTP round trip.
func (h *Handlers) ListProfessionPlayers(w http.ResponseWriter, r *http.Request) {
	if !h.requireProfessions(w) {
		return
	}
	limit := 0
	if raw := strings.TrimSpace(r.URL.Query().Get("limit")); raw != "" {
		value, err := strconv.Atoi(raw)
		if err != nil || value < 0 || value > 10000 {
			writeErr(w, http.StatusBadRequest, "limite inválido")
			return
		}
		limit = value
	}
	players, err := h.Professions.Players(r.Context(), limit)
	if err != nil {
		h.mapError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"players": players})
}

// GetProfessionPlayer answers one player row.
func (h *Handlers) GetProfessionPlayer(w http.ResponseWriter, r *http.Request) {
	if !h.requireProfessions(w) {
		return
	}
	id := strings.TrimSpace(chi.URLParam(r, "uuid"))
	if !validUUID(id) {
		writeErr(w, http.StatusBadRequest, "uuid do jogador inválido")
		return
	}
	player, found, err := h.Professions.Player(r.Context(), id)
	if err != nil {
		h.mapError(w, err)
		return
	}
	if !found {
		writeErr(w, http.StatusNotFound, "jogador não encontrado")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"player": player})
}

// PutProfessionPlayer upserts one player row.
func (h *Handlers) PutProfessionPlayer(w http.ResponseWriter, r *http.Request) {
	if !h.requireProfessions(w) {
		return
	}
	id := strings.TrimSpace(chi.URLParam(r, "uuid"))
	if !validUUID(id) {
		writeErr(w, http.StatusBadRequest, "uuid do jogador inválido")
		return
	}
	var body struct {
		Name      string `json:"name"`
		MainProf  string `json:"main_prof"`
		MainLevel int    `json:"main_level"`
		MainXP    int    `json:"main_xp"`
	}
	if !decodeProfessionBody(w, r, &body, MaxBodyBytes) {
		return
	}
	player, problem := normalizeProfessionPlayer(professionstore.Player{
		UUID:      id,
		Name:      body.Name,
		MainProf:  body.MainProf,
		MainLevel: body.MainLevel,
		MainXP:    body.MainXP,
	})
	if problem != "" {
		writeErr(w, http.StatusBadRequest, problem)
		return
	}
	if err := h.Professions.PutPlayer(r.Context(), player); err != nil {
		h.mapError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// PutProfessionPlayers upserts a batch in one transaction. The plugin flushes
// every dirty row through this route in bounded chunks.
func (h *Handlers) PutProfessionPlayers(w http.ResponseWriter, r *http.Request) {
	if !h.requireProfessions(w) {
		return
	}
	var body struct {
		Players []professionstore.Player `json:"players"`
	}
	if !decodeProfessionBody(w, r, &body, MaxBodyBytes) {
		return
	}
	players := make([]professionstore.Player, 0, len(body.Players))
	for _, raw := range body.Players {
		player, problem := normalizeProfessionPlayer(raw)
		if problem != "" {
			writeErr(w, http.StatusBadRequest, problem)
			return
		}
		players = append(players, player)
	}
	if err := h.Professions.PutPlayers(r.Context(), players); err != nil {
		h.mapError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ListProfessionSettings returns every server-wide setting (XP overrides, cap).
func (h *Handlers) ListProfessionSettings(w http.ResponseWriter, r *http.Request) {
	if !h.requireProfessions(w) {
		return
	}
	settings, err := h.Professions.Settings(r.Context())
	if err != nil {
		h.mapError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"settings": settings})
}

func (h *Handlers) PutProfessionSetting(w http.ResponseWriter, r *http.Request) {
	if !h.requireProfessions(w) {
		return
	}
	key, ok := professionKey(professionPathParam(r, "key"))
	if !ok {
		writeErr(w, http.StatusBadRequest, "chave de configuração inválida")
		return
	}
	var body struct {
		Value string `json:"value"`
	}
	if !decodeProfessionBody(w, r, &body, MaxBodyBytes) {
		return
	}
	setting, problem := normalizeProfessionSetting(professionstore.Setting{
		Key: key, Value: body.Value,
	})
	if problem != "" {
		writeErr(w, http.StatusBadRequest, problem)
		return
	}
	if err := h.Professions.PutSetting(r.Context(), setting.Key, setting.Value); err != nil {
		h.mapError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handlers) DeleteProfessionSetting(w http.ResponseWriter, r *http.Request) {
	if !h.requireProfessions(w) {
		return
	}
	key, ok := professionKey(professionPathParam(r, "key"))
	if !ok {
		writeErr(w, http.StatusBadRequest, "chave de configuração inválida")
		return
	}
	if err := h.Professions.DeleteSetting(r.Context(), key); err != nil {
		h.mapError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handlers) DeleteProfessionSettingsPrefix(w http.ResponseWriter, r *http.Request) {
	if !h.requireProfessions(w) {
		return
	}
	prefix := strings.TrimSpace(r.URL.Query().Get("prefix"))
	if prefix == "" || len(prefix) > maxProfessionKeyLen {
		writeErr(w, http.StatusBadRequest, "prefixo de configuração inválido")
		return
	}
	deleted, err := h.Professions.DeleteSettingsPrefix(r.Context(), prefix)
	if err != nil {
		h.mapError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]int64{"deleted": deleted})
}

// ListProfessionBlocks returns every placed third-ability block, loaded once on
// plugin boot.
func (h *Handlers) ListProfessionBlocks(w http.ResponseWriter, r *http.Request) {
	if !h.requireProfessions(w) {
		return
	}
	blocks, err := h.Professions.Blocks(r.Context())
	if err != nil {
		h.mapError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"blocks": blocks})
}

func (h *Handlers) PutProfessionBlock(w http.ResponseWriter, r *http.Request) {
	if !h.requireProfessions(w) {
		return
	}
	var raw professionstore.Block
	if !decodeProfessionBody(w, r, &raw, MaxBodyBytes) {
		return
	}
	block, problem := normalizeProfessionBlock(raw)
	if problem != "" {
		writeErr(w, http.StatusBadRequest, problem)
		return
	}
	if err := h.Professions.PutBlock(r.Context(), block); err != nil {
		h.mapError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handlers) DeleteProfessionBlock(w http.ResponseWriter, r *http.Request) {
	if !h.requireProfessions(w) {
		return
	}
	world := strings.TrimSpace(professionPathParam(r, "world"))
	if !validUUID(world) {
		writeErr(w, http.StatusBadRequest, "mundo do bloco inválido")
		return
	}
	x, errX := strconv.Atoi(chi.URLParam(r, "x"))
	y, errY := strconv.Atoi(chi.URLParam(r, "y"))
	z, errZ := strconv.Atoi(chi.URLParam(r, "z"))
	if errX != nil || errY != nil || errZ != nil {
		writeErr(w, http.StatusBadRequest, "coordenadas do bloco inválidas")
		return
	}
	if err := h.Professions.DeleteBlock(r.Context(), world, x, y, z); err != nil {
		h.mapError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ImportProfessionLegacy is the one-time SQLite -> API migration. The repository
// guards it with a marker and inserts with ON CONFLICT DO NOTHING, so running it
// again cannot overwrite API state or duplicate rows.
func (h *Handlers) ImportProfessionLegacy(w http.ResponseWriter, r *http.Request) {
	if !h.requireProfessions(w) {
		return
	}
	var body struct {
		Players  []professionstore.Player  `json:"players"`
		Settings []professionstore.Setting `json:"settings"`
		Blocks   []professionstore.Block   `json:"blocks"`
	}
	if !decodeProfessionBody(w, r, &body, maxProfessionImportBytes) {
		return
	}
	players := make([]professionstore.Player, 0, len(body.Players))
	for _, raw := range body.Players {
		player, problem := normalizeProfessionPlayer(raw)
		if problem != "" {
			writeErr(w, http.StatusBadRequest, problem)
			return
		}
		players = append(players, player)
	}
	settings := make([]professionstore.Setting, 0, len(body.Settings))
	for _, raw := range body.Settings {
		setting, problem := normalizeProfessionSetting(raw)
		if problem != "" {
			writeErr(w, http.StatusBadRequest, problem)
			return
		}
		if setting.Key == professionstore.LegacyMarker {
			writeErr(w, http.StatusBadRequest, "chave de migração reservada")
			return
		}
		settings = append(settings, setting)
	}
	blocks := make([]professionstore.Block, 0, len(body.Blocks))
	for _, raw := range body.Blocks {
		block, problem := normalizeProfessionBlock(raw)
		if problem != "" {
			writeErr(w, http.StatusBadRequest, problem)
			return
		}
		blocks = append(blocks, block)
	}
	result, err := h.Professions.ImportLegacy(r.Context(), players, settings, blocks)
	if err != nil {
		h.mapError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}
