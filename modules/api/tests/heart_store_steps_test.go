package tests

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"

	"github.com/cucumber/godog"
)

// The persistence routes are a DUMB mirror of what the NDSHearts jar owns. The
// scenarios talk to the REAL router against the REAL Postgres, exactly like the
// jar will: same URL, same X-Api-Key, same JSON. What must be proven here is
// what a fake repo would hide — the upsert that does not duplicate a row and
// the guarded delete that leaves the heart with its real owner.
//
// The collection screen keeps reading the portrait the PLUGIN sends; these
// routes never feed it. That is why no scenario here opens a menu.

// heartDo performs one request the way the jar does and records the answer in
// the world, so the assertions read only what the API returned.
func (w *world) heartDo(method, path string, body any, key string) error {
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return err
		}
		reader = bytes.NewReader(raw)
	}
	req, err := http.NewRequest(method, w.server.URL+path, reader)
	if err != nil {
		return err
	}
	if key != "" {
		req.Header.Set("X-Api-Key", key)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	w.status = resp.StatusCode
	w.body, err = io.ReadAll(resp.Body)
	return err
}

func (w *world) putHeartOwner(kind, player string) error {
	return w.heartDo(http.MethodPut, "/v1/nds-hearts/owners/"+kind,
		map[string]string{"owner": uuidOf(player)}, apiKey)
}

func (w *world) wantHeartStatus(want int) error {
	if w.status != want {
		return fmt.Errorf("status %d, expected %d (body: %s)", w.status, want, w.body)
	}
	return nil
}

// heartOwnerRow is one row of the boot snapshot the jar reads: who holds the
// heart and how many trades that heart already went through.
type heartOwnerRow struct {
	Kind      string `json:"kind"`
	Owner     string `json:"owner"`
	Transfers int    `json:"transfers"`
}

func (w *world) heartOwners() ([]heartOwnerRow, error) {
	// The assertion reads the CURRENT table, not whatever the previous response
	// happened to carry: a delete answer is not an owners list, and decoding
	// one as the other would make a real regression look green.
	if err := w.heartDo(http.MethodGet, "/v1/nds-hearts/owners", nil, apiKey); err != nil {
		return nil, err
	}
	var body struct {
		Owners []heartOwnerRow `json:"owners"`
	}
	if err := json.Unmarshal(w.body, &body); err != nil {
		return nil, fmt.Errorf("decode owners: %w (body: %s)", err, w.body)
	}
	return body.Owners, nil
}

// heartPoolTransfer returns the separate transfer counter list for one heart.
// A released heart must be absent from it (which reads as zero): this proves
// DeleteOwner reset the durable counter, not just the next PutOwner.
func (w *world) heartPoolTransfer(kind string) (int, error) {
	if err := w.heartDo(http.MethodGet, "/v1/nds-hearts/owners", nil, apiKey); err != nil {
		return 0, err
	}
	var body struct {
		Transfers []struct {
			Kind      string `json:"kind"`
			Transfers int    `json:"transfers"`
		} `json:"transfers"`
	}
	if err := json.Unmarshal(w.body, &body); err != nil {
		return 0, fmt.Errorf("decode transfers: %w (body: %s)", err, w.body)
	}
	for _, row := range body.Transfers {
		if row.Kind == kind {
			return row.Transfers, nil
		}
	}
	return 0, nil
}

func (w *world) heartListHas(kind, player string, want bool) error {
	owners, err := w.heartOwners()
	if err != nil {
		return err
	}
	found := false
	for _, o := range owners {
		if o.Kind == kind && o.Owner == uuidOf(player) {
			found = true
			break
		}
	}
	if found != want {
		return fmt.Errorf("heart %q of %q present=%v, expected %v (body: %s)",
			kind, player, found, want, w.body)
	}
	return nil
}

func registerHeartStoreSteps(sc *godog.ScenarioContext, w *world) {
	// ---------------------------------------------------------------- owners
	sc.Step(`^the plugin records that the heart "([^"]*)" belongs to the player "([^"]*)"$`,
		func(kind, player string) error {
			return w.putHeartOwner(kind, player)
		})

	sc.Step(`^the plugin records that the heart "([^"]*)" belongs to the player "([^"]*)" with (\d+) transfers$`,
		func(kind, player string, transfers int) error {
			return w.heartDo(http.MethodPut, "/v1/nds-hearts/owners/"+kind,
				map[string]any{"owner": uuidOf(player), "transfers": transfers}, apiKey)
		})

	sc.Step(`^the heart "([^"]*)" belongs to the player "([^"]*)" with (\d+) transfers$`,
		func(kind, player string, transfers int) error {
			if err := w.heartDo(http.MethodPut, "/v1/nds-hearts/owners/"+kind,
				map[string]any{"owner": uuidOf(player), "transfers": transfers}, apiKey); err != nil {
				return err
			}
			return w.wantHeartStatus(http.StatusNoContent)
		})

	sc.Step(`^the pool trade counter of the heart "([^"]*)" is (\d+)$`,
		func(kind string, want int) error {
			got, err := w.heartPoolTransfer(kind)
			if err != nil {
				return err
			}
			if got != want {
				return fmt.Errorf("pool heart %q has %d transfers, expected %d (body: %s)",
					kind, got, want, w.body)
			}
			return nil
		})

	sc.Step(`^the list shows the heart "([^"]*)" of the player "([^"]*)" with (\d+) transfers$`,
		func(kind, player string, transfers int) error {
			owners, err := w.heartOwners()
			if err != nil {
				return err
			}
			for _, o := range owners {
				if o.Kind == kind && o.Owner == uuidOf(player) {
					if o.Transfers != transfers {
						return fmt.Errorf("heart %q of %q has %d transfers, expected %d (body: %s)",
							kind, player, o.Transfers, transfers, w.body)
					}
					return nil
				}
			}
			return fmt.Errorf("heart %q of %q not found (body: %s)", kind, player, w.body)
		})

	sc.Step(`^the plugin records that the heart "([^"]*)" belongs to the uuid "([^"]*)"$`,
		func(kind, id string) error {
			return w.heartDo(http.MethodPut, "/v1/nds-hearts/owners/"+kind,
				map[string]string{"owner": id}, apiKey)
		})

	sc.Step(`^the heart "([^"]*)" belongs to the player "([^"]*)"$`,
		func(kind, player string) error {
			if err := w.putHeartOwner(kind, player); err != nil {
				return err
			}
			return w.wantHeartStatus(http.StatusNoContent)
		})

	sc.Step(`^the plugin records again that the heart "([^"]*)" belongs to the player "([^"]*)"$`,
		func(kind, player string) error {
			if err := w.putHeartOwner(kind, player); err != nil {
				return err
			}
			return w.wantHeartStatus(http.StatusNoContent)
		})

	sc.Step(`^the API returns the heart owners$`, func() error {
		return w.heartDo(http.MethodGet, "/v1/nds-hearts/owners", nil, apiKey)
	})

	sc.Step(`^the API receives an owners request without the key$`, func() error {
		return w.heartDo(http.MethodGet, "/v1/nds-hearts/owners", nil, "")
	})

	sc.Step(`^the list contains the heart "([^"]*)" of the player "([^"]*)"$`,
		func(kind, player string) error {
			return w.heartListHas(kind, player, true)
		})

	sc.Step(`^the list does not contain the heart "([^"]*)"$`, func(kind string) error {
		for _, player := range []string{"Alex", "Bia", "Caio", "PedroDkk"} {
			owners, err := w.heartOwners()
			if err != nil {
				return err
			}
			for _, o := range owners {
				if o.Kind == kind && o.Owner == uuidOf(player) {
					return fmt.Errorf("heart %q still belongs to %q (body: %s)", kind, player, w.body)
				}
			}
		}
		return nil
	})

	sc.Step(`^the list has (\d+) heart(?:s)?$`, func(want int) error {
		owners, err := w.heartOwners()
		if err != nil {
			return err
		}
		if len(owners) != want {
			return fmt.Errorf("%d hearts, expected %d (body: %s)", len(owners), want, w.body)
		}
		return nil
	})

	sc.Step(`^the plugin tries to remove the heart "([^"]*)" from the player "([^"]*)"$`,
		func(kind, player string) error {
			return w.heartDo(http.MethodDelete,
				"/v1/nds-hearts/owners/"+kind+"?owner="+uuidOf(player), nil, apiKey)
		})

	sc.Step(`^the API deleted nothing$`, func() error {
		var body struct {
			Deleted bool `json:"deleted"`
		}
		if err := json.Unmarshal(w.body, &body); err != nil {
			return fmt.Errorf("decode deleted: %w (body: %s)", err, w.body)
		}
		if body.Deleted {
			return fmt.Errorf("deleted a heart the caller does not own (body: %s)", w.body)
		}
		return nil
	})

	sc.Step(`^the plugin deletes all hearts of the player "([^"]*)"$`,
		func(player string) error {
			return w.heartDo(http.MethodDelete,
				"/v1/nds-hearts/owners?owner="+uuidOf(player), nil, apiKey)
		})

	sc.Step(`^the API deleted (\d+) heart(?:s)?$`, func(want int) error {
		var body struct {
			Deleted int `json:"deleted"`
		}
		if err := json.Unmarshal(w.body, &body); err != nil {
			return fmt.Errorf("decode deleted: %w (body: %s)", err, w.body)
		}
		if body.Deleted != want {
			return fmt.Errorf("deleted %d, expected %d (body: %s)", body.Deleted, want, w.body)
		}
		return nil
	})

	// -------------------------------------------------------------- progress
	sc.Step(`^the plugin records the progress (\d+) of the player "([^"]*)" in the heart "([^"]*)"$`,
		func(value int, player, kind string) error {
			return w.heartDo(http.MethodPut,
				"/v1/nds-hearts/progress/"+uuidOf(player)+"/"+kind,
				map[string]int{"progress": value}, apiKey)
		})

	sc.Step(`^the plugin tries to record the progress (-?\d+) of the player "([^"]*)" in the heart "([^"]*)"$`,
		func(value int, player, kind string) error {
			return w.heartDo(http.MethodPut,
				"/v1/nds-hearts/progress/"+uuidOf(player)+"/"+kind,
				map[string]int{"progress": value}, apiKey)
		})

	sc.Step(`^the API returns the progress of the player "([^"]*)"$`, func(player string) error {
		return w.heartDo(http.MethodGet, "/v1/nds-hearts/progress/"+uuidOf(player), nil, apiKey)
	})

	sc.Step(`^the progress of the heart "([^"]*)" is (\d+)$`, func(kind string, want int) error {
		var body struct {
			Progress []struct {
				Kind     string `json:"kind"`
				Progress int    `json:"progress"`
			} `json:"progress"`
		}
		if err := json.Unmarshal(w.body, &body); err != nil {
			return fmt.Errorf("decode progress: %w (body: %s)", err, w.body)
		}
		for _, p := range body.Progress {
			if p.Kind == kind {
				if p.Progress != want {
					return fmt.Errorf("progress %d, expected %d (body: %s)", p.Progress, want, w.body)
				}
				return nil
			}
		}
		return fmt.Errorf("heart %q has no progress row (body: %s)", kind, w.body)
	})

	// ------------------------------------------------------------- cooldowns
	sc.Step(`^the plugin records the cooldown (\d+) of the player "([^"]*)" for the ability "([^"]*)"$`,
		func(readyAt int64, player, ability string) error {
			return w.heartDo(http.MethodPut,
				"/v1/nds-hearts/cooldowns/"+uuidOf(player)+"/"+ability,
				map[string]int64{"ready_at": readyAt}, apiKey)
		})

	sc.Step(`^the API returns the cooldown of the player "([^"]*)" for the ability "([^"]*)"$`,
		func(player, ability string) error {
			return w.heartDo(http.MethodGet,
				"/v1/nds-hearts/cooldowns/"+uuidOf(player)+"/"+ability, nil, apiKey)
		})

	sc.Step(`^the API returns all cooldowns of the player "([^"]*)"$`, func(player string) error {
		return w.heartDo(http.MethodGet,
			"/v1/nds-hearts/cooldowns/"+uuidOf(player), nil, apiKey)
	})

	sc.Step(`^the cooldown of the ability "([^"]*)" is (\d+)$`, func(ability string, want int64) error {
		var body struct {
			Cooldowns []struct {
				Ability string `json:"ability"`
				ReadyAt int64  `json:"ready_at"`
			} `json:"cooldowns"`
		}
		if err := json.Unmarshal(w.body, &body); err != nil {
			return fmt.Errorf("decode cooldowns: %w (body: %s)", err, w.body)
		}
		for _, c := range body.Cooldowns {
			if c.Ability == ability {
				if c.ReadyAt != want {
					return fmt.Errorf("cooldown %q is %d, expected %d (body: %s)",
						ability, c.ReadyAt, want, w.body)
				}
				return nil
			}
		}
		return fmt.Errorf("no cooldown for %q (body: %s)", ability, w.body)
	})

	sc.Step(`^the cooldown is (\d+)$`, func(want int64) error {
		var body struct {
			ReadyAt int64 `json:"ready_at"`
		}
		if err := json.Unmarshal(w.body, &body); err != nil {
			return fmt.Errorf("decode ready_at: %w (body: %s)", err, w.body)
		}
		if body.ReadyAt != want {
			return fmt.Errorf("ready_at %d, expected %d (body: %s)", body.ReadyAt, want, w.body)
		}
		return nil
	})
}
