package tests

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"

	"github.com/cucumber/godog"
)

// statsBatch is the body the CronJob sends: the snapshot of every player it
// could read off the world files, in one request.
//
// The shape is a LIST and not a map keyed by UUID: a map would make the player's
// name the second key of the same identity, and a JSON object with a uuid as key
// carries no name at all — which is what the ranking reads.
type statsBatch struct {
	Players []statsRow `json:"players"`
}

// statsRow is one player in the batch, in the same vocabulary the plugin uses in
// the click body. Reusing the names means the API has ONE decoder for statistics,
// whoever sent them.
type statsRow struct {
	UUID          string `json:"uuid"`
	Name          string `json:"name"`
	PlaySeconds   int    `json:"play_seconds"`
	MobsKilled    int    `json:"mobs_killed"`
	BlocksMined   int    `json:"blocks_mined"`
	ItemsUsed     int    `json:"items_used"`
	Deaths        int    `json:"deaths"`
	DistanceCm    int    `json:"distance_cm"`
	PlayersKilled int    `json:"players_killed"`
}

// statsBatchResult is the answer: how many rows the batch touched, and how many
// were already identical.
type statsBatchResult struct {
	Players int `json:"players"`
	Changed int `json:"changed"`
}

// registerStatsSweepSteps wires the CronJob's batch route.
func registerStatsSweepSteps(sc *godog.ScenarioContext, w *world) {
	ctx := func() context.Context { return context.Background() }

	sc.Step(`^the CronJob sends the snapshot of "([^"]*)" with (\d+) seconds played$`,
		func(player string, seconds int) error {
			return w.postStatsBatch(nil, []statsRow{{
				UUID: uuidOf(player), Name: player, PlaySeconds: seconds,
			}})
		})

	sc.Step(`^the CronJob sends the SAME snapshot of "([^"]*)"$`, func(player string) error {
		row, ok := w.lastStatsBatch[player]
		if !ok {
			return fmt.Errorf("no earlier snapshot of %q to repeat", player)
		}
		return w.postStatsBatch(nil, []statsRow{row})
	})

	sc.Step(`^the CronJob sends a batch without a player$`, func() error {
		return w.postStatsBatch(nil, nil)
	})

	sc.Step(`^the CronJob sends a batch without the key$`, func() error {
		return w.postStatsBatch(map[string]string{"X-Api-Key": ""}, []statsRow{{
			UUID: uuidOf("Alex"), Name: "Alex", PlaySeconds: 1,
		}})
	})

	sc.Step(`^the CronJob sends a batch with the UUID "([^"]*)"$`, func(raw string) error {
		return w.postStatsBatch(nil, []statsRow{{UUID: raw, Name: "Alex", PlaySeconds: 1}})
	})

	sc.Step(`^the CronJob sends a batch with a player without a name$`, func() error {
		return w.postStatsBatch(nil, []statsRow{{UUID: uuidOf("Alex"), Name: ""}})
	})

	/* ---------------------------------------------------------- assertions */

	sc.Step(`^the stored snapshot of "([^"]*)" has (\d+) seconds played$`,
		func(player string, want int) error {
			var got int64
			if err := pool.QueryRow(ctx(),
				`SELECT play_seconds FROM content.player_stats WHERE player_uuid = $1`,
				uuidOf(player)).Scan(&got); err != nil {
				return fmt.Errorf("read stats of %q: %w", player, err)
			}
			if got != int64(want) {
				return fmt.Errorf("%q has %d play seconds, expected %d", player, got, want)
			}
			return nil
		})

	sc.Step(`^the snapshot was updated$`, func() error {
		if w.statsBatch.Changed == 0 {
			return fmt.Errorf("batch touched no row: %+v", w.statsBatch)
		}
		return nil
	})

	sc.Step(`^the snapshot was not updated$`, func() error {
		if w.statsBatch.Changed != 0 {
			return fmt.Errorf("batch rewrote %d identical rows, expected 0", w.statsBatch.Changed)
		}
		return nil
	})

	sc.Step(`^the response has (\d+) players?$`, func(want int) error {
		if w.statsBatch.Players != want {
			return fmt.Errorf("%d players in the answer, expected %d: %+v",
				w.statsBatch.Players, want, w.statsBatch)
		}
		return nil
	})

	// The ranking is what the batch exists for: a player who never opened their
	// profile has to appear in it.
	sc.Step(`^the playtime ranking starts with "([^"]*)"$`, func(player string) error {
		var name string
		if err := pool.QueryRow(ctx(), `
			SELECT player_name FROM content.player_stats
			ORDER BY play_seconds DESC, lower(player_name) ASC LIMIT 1`).Scan(&name); err != nil {
			return fmt.Errorf("read ranking: %w", err)
		}
		if name != player {
			return fmt.Errorf("ranking starts with %q, expected %q", name, player)
		}
		return nil
	})
}

/* ------------------------------------------------------------------ helpers */

// postStatsBatch sends the batch. A nil header map means "with the API key"; a
// map with an empty value sends that header empty, which is how the "without the key"
// case is expressed without a second helper.
func (w *world) postStatsBatch(headers map[string]string, rows []statsRow) error {
	body, err := json.Marshal(statsBatch{Players: rows})
	if err != nil {
		return err
	}
	req, err := http.NewRequest(http.MethodPost, w.server.URL+"/v1/stats/batch", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	if headers == nil {
		req.Header.Set("X-Api-Key", apiKey)
	} else {
		for key, value := range headers {
			req.Header.Set(key, value)
		}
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
	if w.lastStatsBatch == nil {
		w.lastStatsBatch = map[string]statsRow{}
	}
	for _, row := range rows {
		if row.Name != "" {
			w.lastStatsBatch[row.Name] = row
		}
	}
	if w.status == http.StatusOK {
		if err := json.Unmarshal(w.body, &w.statsBatch); err != nil {
			return fmt.Errorf("decode batch answer: %w", err)
		}
		return nil
	}
	var apiErr struct {
		Error string `json:"error"`
	}
	if err := json.Unmarshal(w.body, &apiErr); err == nil {
		w.result.Message = apiErr.Error
	}
	return nil
}
