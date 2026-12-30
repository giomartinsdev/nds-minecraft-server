package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/craude"
)

// CraudeAnswerer is the server-aware assistant behind `/nds ai`. Structural so
// the HTTP layer only sees Ask and tests can plug a fake.
type CraudeAnswerer interface {
	Ask(ctx context.Context, ask craude.Ask) (craude.Answer, error)
}

const maxCraudeQuestionRunes = 500

// CraudeAsk answers one player question from the server's current sources.
//
// The plugin charges NDSCoins before calling this route and refunds when the
// response is not HTTP 200; here a missing source or a model failure is an
// honest 5xx, never a made-up answer.
func (h *Handlers) CraudeAsk(w http.ResponseWriter, r *http.Request) {
	if h.Craude == nil {
		writeErr(w, http.StatusInternalServerError, "Craude não configurado")
		return
	}
	var body struct {
		UUID     string `json:"uuid"`
		Name     string `json:"name"`
		Question string `json:"question"`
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
	name := strings.TrimSpace(body.Name)
	if name == "" {
		writeErr(w, http.StatusBadRequest, "nome do jogador é obrigatório")
		return
	}
	question := strings.TrimSpace(body.Question)
	if question == "" {
		writeErr(w, http.StatusBadRequest, "pergunta é obrigatória")
		return
	}
	if utf8.RuneCountInString(question) > maxCraudeQuestionRunes {
		writeErr(w, http.StatusBadRequest, "pergunta muito longa")
		return
	}

	answer, err := h.Craude.Ask(r.Context(), craude.Ask{
		PlayerUUID: body.UUID,
		PlayerName: name,
		Question:   question,
	})
	if errors.Is(err, craude.ErrEmptyQuestion) {
		writeErr(w, http.StatusBadRequest, "pergunta é obrigatória")
		return
	}
	if err != nil {
		h.Log.Error("craude ask falhou", "error", err)
		writeErr(w, http.StatusServiceUnavailable, "não foi possível consultar as fontes do servidor")
		return
	}
	writeJSON(w, http.StatusOK, answer)
}
