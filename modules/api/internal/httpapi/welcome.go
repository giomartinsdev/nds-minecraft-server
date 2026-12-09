package httpapi

import (
	"context"
	"encoding/json"
	"net/http"

	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/domain/ndscoin"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/shared/ui"
)

// WelcomeSink grants the one-time first-join bonus. Structural interface so the
// HTTP layer does not depend on the ndscoin repository's concrete type.
type WelcomeSink interface {
	Welcome(ctx context.Context, player ui.Player) (ndscoin.Wallet, bool, int64, error)
}

// Joined is the plugin's first-join hook. The plugin calls it from its join
// listener; the answer says whether the 100 NDSCoins were credited NOW, which
// is what makes the companion message honest on a replayed event.
func (h *Handlers) Joined(w http.ResponseWriter, r *http.Request) {
	if h.Welcome == nil {
		writeErr(w, http.StatusInternalServerError, "bônus de boas-vindas não configurado")
		return
	}
	var body struct {
		Player struct {
			UUID string `json:"uuid"`
			Name string `json:"name"`
		} `json:"player"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, MaxBodyBytes)
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "corpo inválido")
		return
	}
	if !validUUID(body.Player.UUID) {
		writeErr(w, http.StatusBadRequest, "uuid do jogador inválido")
		return
	}
	if body.Player.Name == "" {
		writeErr(w, http.StatusBadRequest, "nome do jogador é obrigatório")
		return
	}

	wallet, granted, amount, err := h.Welcome.Welcome(r.Context(),
		ui.Player{UUID: body.Player.UUID, Name: body.Player.Name})
	if err != nil {
		h.mapError(w, err)
		return
	}
	status := http.StatusOK
	writeJSON(w, status, map[string]any{
		"ok":      true,
		"granted": granted,
		"amount":  amount,
		"balance": wallet.Balance,
	})
}
