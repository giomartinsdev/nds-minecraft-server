package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/domain/ndscoin"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/shared/ui"
)

// WalletAdjuster moves a wallet by a signed amount. Structural interface so the
// HTTP layer stays out of the concrete repository, the same shape Welcome uses.
type WalletAdjuster interface {
	Adjust(ctx context.Context, player ui.Player, amount int64) (ndscoin.Wallet, error)
}

// maxAdjust is the biggest single movement a plugin call may make.
//
// The plugin charges a few coins for one AI question; a thousand is already two
// orders of magnitude above that. The cap exists because this route is reachable
// with the shared API key: a bug that sends a huge number must be refused here
// instead of draining a wallet or crediting a fortune.
const maxAdjust = 1000

// AdjustWallet is the signed wallet movement (POST /v1/wallets/adjust).
//
// ## Why HTTP 200 for "saldo insuficiente"
//
// The plugin needs a balance to show whether the charge worked or not. A 402
// would make the caller branch on the status code AND still parse the body to
// find the balance. One shape — `{ok, balance, message}` — keeps the plugin's
// code single-path, and `ok` is the only thing it checks.
//
// ## Why the reason is logged
//
// Every /craude question is a coin movement with a reason string. When somebody
// asks why the wallet was empty, the log answers with who, how much and why —
// without needing the model's side.
func (h *Handlers) AdjustWallet(w http.ResponseWriter, r *http.Request) {
	if h.Adjust == nil {
		writeErr(w, http.StatusInternalServerError, "ajuste de carteira não configurado")
		return
	}
	var body struct {
		UUID   string `json:"uuid"`
		Name   string `json:"name"`
		Amount int64  `json:"amount"`
		Reason string `json:"reason"`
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
	if body.Name == "" {
		writeErr(w, http.StatusBadRequest, "nome do jogador é obrigatório")
		return
	}
	if body.Amount == 0 || body.Amount > maxAdjust || body.Amount < -maxAdjust {
		writeErr(w, http.StatusBadRequest, "valor inválido")
		return
	}

	player := ui.Player{UUID: body.UUID, Name: body.Name}
	wallet, err := h.Adjust.Adjust(r.Context(), player, body.Amount)
	if errors.Is(err, ndscoin.ErrInsufficientFunds) {
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":      false,
			"balance": wallet.Balance,
			"message": "saldo insuficiente",
		})
		return
	}
	if err != nil {
		h.mapError(w, err)
		return
	}
	h.Log.Info("wallet adjust",
		"player", player.Name, "uuid", player.UUID,
		"amount", body.Amount, "reason", body.Reason, "balance", wallet.Balance)
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":      true,
		"balance": wallet.Balance,
	})
}
