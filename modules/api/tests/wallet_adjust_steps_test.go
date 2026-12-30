package tests

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"

	"github.com/cucumber/godog"
)

// walletAdjust is the shape of POST /v1/wallets/adjust.
//
// `ok=false` arrives with HTTP 200 on purpose: a charge the wallet cannot cover
// is a business refusal, not a broken request, and the caller needs the balance
// either way.
type walletAdjust struct {
	OK      bool   `json:"ok"`
	Balance int64  `json:"balance"`
	Message string `json:"message"`
}

// registerWalletAdjustSteps wires the signed movement behind `/craude`.
func registerWalletAdjustSteps(sc *godog.ScenarioContext, w *world) {
	sc.Step(`^the plugin charges (\d+) coins from "([^"]*)" for reason "([^"]*)"$`,
		func(amount int64, player, reason string) error {
			return w.postAdjust(uuidOf(player), player, -amount, reason, true)
		})

	sc.Step(`^the plugin refunds (\d+) coins to "([^"]*)" for reason "([^"]*)"$`,
		func(amount int64, player, reason string) error {
			return w.postAdjust(uuidOf(player), player, amount, reason, true)
		})

	sc.Step(`^the plugin charges (\d+) coins from "([^"]*)" without the key$`,
		func(amount int64, player string) error {
			return w.postAdjust(uuidOf(player), player, -amount, "craude", false)
		})

	/* ---------------------------------------------------------- assertions */

	sc.Step(`^the adjustment was accepted$`, func() error {
		if !w.adjust.OK {
			return fmt.Errorf("adjust was refused: %+v (body %s)", w.adjust, w.body)
		}
		return nil
	})

	sc.Step(`^the adjustment was refused for insufficient balance$`, func() error {
		if w.adjust.OK {
			return fmt.Errorf("adjust was accepted, expected a refusal: %+v", w.adjust)
		}
		return nil
	})

	sc.Step(`^the balance in the adjustment response is (-?\d+)$`, func(want int64) error {
		if w.adjust.Balance != want {
			return fmt.Errorf("adjust balance is %d, expected %d", w.adjust.Balance, want)
		}
		return nil
	})
}

func (w *world) postAdjust(uuid, name string, amount int64, reason string, keyed bool) error {
	payload, err := json.Marshal(map[string]any{
		"uuid":   uuid,
		"name":   name,
		"amount": amount,
		"reason": reason,
	})
	if err != nil {
		return err
	}
	req, err := http.NewRequest(http.MethodPost,
		w.server.URL+"/v1/wallets/adjust", bytes.NewReader(payload))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	if keyed {
		req.Header.Set("X-Api-Key", apiKey)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	w.status = resp.StatusCode
	w.body, err = io.ReadAll(resp.Body)
	if err != nil {
		return err
	}
	if w.status == http.StatusOK {
		if err := json.Unmarshal(w.body, &w.adjust); err != nil {
			return fmt.Errorf("decode adjust: %w", err)
		}
	}
	return nil
}
