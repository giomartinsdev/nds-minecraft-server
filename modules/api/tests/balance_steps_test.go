package tests

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync/atomic"

	"github.com/cucumber/godog"

	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/domain/balance"
)

// balanceList is the shape of GET /v1/wallets?uuid=…
//
// The route answers an AGGREGATE on purpose: the sidebar redraws once a second
// for every player online, and one request with N uuids is one round trip for the
// whole screen. A route per player would multiply the RTT by how many are online
// and let two rows of the same sidebar describe two different instants.
type balanceList struct {
	Wallets []struct {
		UUID    string `json:"uuid"`
		Name    string `json:"name"`
		Balance int64  `json:"balance"`
	} `json:"wallets"`
}

// countingStore counts the reads that reached Postgres. The cache's only
// observable benefit is a read that never gets here, so the proof has to be
// counted at the store and not at the cache.
type countingStore struct {
	inner balance.Store
	reads *atomic.Int64
}

func (s countingStore) Balances(ctx context.Context, uuids []string) ([]balance.Wallet, error) {
	s.reads.Add(1)
	return s.inner.Balances(ctx, uuids)
}

// switchableCache is the memory cache with an off switch, so a scenario can
// prove the "without Redis" path without rebuilding the server.
type switchableCache struct {
	inner *balance.MemoryCache
	off   *atomic.Bool
}

func (c switchableCache) Get(ctx context.Context, key string) ([]balance.Wallet, bool) {
	if c.off.Load() {
		return nil, false
	}
	return c.inner.Get(ctx, key)
}

func (c switchableCache) Put(ctx context.Context, key string, rows []balance.Wallet) {
	if c.off.Load() {
		return
	}
	c.inner.Put(ctx, key, rows)
}

func (c switchableCache) Drop(ctx context.Context) {
	if c.off.Load() {
		return
	}
	c.inner.Drop(ctx)
}

// registerBalanceSteps wires the wallet aggregate the sidebar reads.
func registerBalanceSteps(sc *godog.ScenarioContext, w *world) {
	ctx := func() context.Context { return context.Background() }

	sc.Step(`^the wallet of "([^"]*)" has (\d+) coins$`, func(player string, amount int) error {
		_, err := pool.Exec(ctx(), `
			INSERT INTO coins.wallets (player_uuid, player_name, balance)
			VALUES ($1, $2, $3)
			ON CONFLICT (player_uuid) DO UPDATE
				SET balance = EXCLUDED.balance, player_name = EXCLUDED.player_name`,
			uuidOf(player), player, amount)
		if err != nil {
			return fmt.Errorf("seed wallet: %w", err)
		}
		return nil
	})

	// A balance change made OUTSIDE the API (an operator's SQL, another service).
	// It must invalidate the cache exactly like a purchase does, otherwise the
	// sidebar keeps drawing the old number.
	sc.Step(`^the wallet of "([^"]*)" now has (\d+) coins$`, func(player string, amount int) error {
		_, err := pool.Exec(ctx(), `
			UPDATE coins.wallets SET balance = $2 WHERE player_uuid = $1`,
			uuidOf(player), amount)
		if err != nil {
			return fmt.Errorf("change wallet: %w", err)
		}
		w.invalidateBalances()
		return nil
	})

	sc.Step(`^the plugin asks for the balance of the wallets of "([^"]*)" and "([^"]*)"$`,
		func(first, second string) error {
			return w.getBalances(uuidOf(first), uuidOf(second))
		})

	sc.Step(`^the plugin asks for the balance of the wallets of "([^"]*)"$`, func(player string) error {
		return w.getBalances(uuidOf(player))
	})

	// The second read is the whole point of the cache: same question, no query.
	sc.Step(`^the plugin asks for the balance of the wallets of "([^"]*)" again$`, func(player string) error {
		return w.getBalances(uuidOf(player))
	})

	sc.Step(`^the plugin asks for the balance of nobody's wallets$`, func() error {
		return w.getBalances()
	})

	sc.Step(`^the plugin asks for the wallet balance of the UUID "([^"]*)"$`, func(raw string) error {
		return w.getBalances(raw)
	})

	sc.Step(`^the plugin asks for the wallets' balance without the key$`, func() error {
		return w.getBalancesRaw(nil, uuidOf("Alex"))
	})

	sc.Step(`^the plugin asks for the balance of the wallets of "([^"]*)" without cache$`, func(player string) error {
		w.cacheOff.Store(true)
		return w.getBalances(uuidOf(player))
	})

	/* ---------------------------------------------------------- assertions */

	sc.Step(`^the balance of "([^"]*)" in the response is (\d+)$`, func(player string, want int) error {
		if got, ok := w.balanceOf(uuidOf(player)); ok {
			if got != want {
				return fmt.Errorf("balance of %q is %d, expected %d", player, got, want)
			}
			return nil
		}
		return fmt.Errorf("player %q is not in the response: %+v", player, w.balances)
	})

	sc.Step(`^the response has (\d+) wallets?$`, func(want int) error {
		if got := len(w.balances.Wallets); got != want {
			return fmt.Errorf("%d wallets in the response, expected %d: %+v",
				got, want, w.balances)
		}
		return nil
	})

	// The cache only proves itself by what it SAVES. A second read that still hits
	// Postgres is a cache that is not there, and the sidebar would be paying the
	// query once a second.
	sc.Step(`^the second read did not go to the database$`, func() error {
		if reads := w.balanceReads.Load(); reads > 1 {
			return fmt.Errorf("%d reads reached the database, expected at most 1", reads)
		}
		return nil
	})
}

/* ------------------------------------------------------------------ helpers */

// getBalances asks for the aggregate the sidebar draws, with the API key.
func (w *world) getBalances(uuids ...string) error {
	return w.getBalancesRaw(map[string]string{"X-Api-Key": apiKey}, uuids...)
}

func (w *world) getBalancesRaw(headers map[string]string, uuids ...string) error {
	query := url.Values{}
	for _, id := range uuids {
		query.Add("uuid", id)
	}
	target := w.server.URL + "/v1/wallets"
	if len(uuids) > 0 {
		target += "?" + query.Encode()
	}
	req, err := http.NewRequest(http.MethodGet, target, nil)
	if err != nil {
		return err
	}
	for key, value := range headers {
		req.Header.Set(key, value)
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
	if w.status == http.StatusOK && strings.HasPrefix(strings.TrimSpace(string(w.body)), "{") {
		if err := json.Unmarshal(w.body, &w.balances); err != nil {
			return fmt.Errorf("decode balances: %w", err)
		}
		return nil
	}
	// A refused request answers {"error": …}. Landing it in the same field as a
	// menu message lets the generic `the message mentions` assertion read it.
	var apiErr struct {
		Error string `json:"error"`
	}
	if err := json.Unmarshal(w.body, &apiErr); err == nil {
		w.result.Message = apiErr.Error
	}
	return nil
}

func (w *world) balanceOf(uuid string) (int, bool) {
	for _, wallet := range w.balances.Wallets {
		if wallet.UUID == uuid {
			return int(wallet.Balance), true
		}
	}
	return 0, false
}

// invalidateBalances drops the cache the way a real write does: every path that
// moves coins calls the service's Drop, and the step simulates the SQL an
// operator would run behind the API's back.
func (w *world) invalidateBalances() {
	if w.cache != nil {
		w.cache.Clear()
	}
}
