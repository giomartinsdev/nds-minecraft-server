package tests

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"

	"github.com/cucumber/godog"
)

// The professions persistence routes are a dumb mirror of what the plugin
// owns. These scenarios hit the REAL router and Postgres: upsert without
// duplication, prefix reset that leaves unrelated settings alone, block state
// by coordinates, and the one-time legacy import that cannot overwrite API
// state after the marker is written.

func (w *world) professionDo(method, path string, body any, key string) error {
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

func (w *world) putProfessionPlayer(player, profession string, level, xp int) error {
	return w.professionDo(http.MethodPut, "/v1/nds-professions/players/"+uuidOf(player),
		map[string]any{
			"name":       player,
			"main_prof":  profession,
			"main_level": level,
			"main_xp":    xp,
		}, apiKey)
}

type professionPlayerRow struct {
	UUID      string `json:"uuid"`
	Name      string `json:"name"`
	MainProf  string `json:"main_prof"`
	MainLevel int    `json:"main_level"`
	MainXP    int    `json:"main_xp"`
}

func (w *world) professionPlayers() ([]professionPlayerRow, error) {
	if err := w.professionDo(http.MethodGet, "/v1/nds-professions/players", nil, apiKey); err != nil {
		return nil, err
	}
	var body struct {
		Players []professionPlayerRow `json:"players"`
	}
	if err := json.Unmarshal(w.body, &body); err != nil {
		return nil, fmt.Errorf("decode profession players: %w (body: %s)", err, w.body)
	}
	return body.Players, nil
}

func professionPlayerPayload(player, profession string, level, xp int) map[string]any {
	return map[string]any{
		"uuid":       uuidOf(player),
		"name":       player,
		"main_prof":  profession,
		"main_level": level,
		"main_xp":    xp,
	}
}

func (w *world) professionLegacyBlock() map[string]any {
	return map[string]any{
		"world": "55555555-5555-5555-5555-555555555555",
		"x":     10,
		"y":     64,
		"z":     -20,
		"kind":  "tide_trap",
		"owner": uuidOf("Alex"),
		"data":  "enabled=1",
	}
}

func (w *world) importProfessionLegacy(player, profession string, level, xp int, settingKey, settingValue string) error {
	return w.professionDo(http.MethodPost, "/v1/nds-professions/import", map[string]any{
		"players": []any{
			professionPlayerPayload(player, profession, level, xp),
		},
		"settings": []any{
			map[string]string{"key": settingKey, "value": settingValue},
		},
		"blocks": []any{w.professionLegacyBlock()},
	}, apiKey)
}

func registerProfessionStoreSteps(sc *godog.ScenarioContext, w *world) {
	sc.Step(`^the plugin records profession player "([^"]*)" as "([^"]*)" at level (\d+) with (\d+) xp$`,
		func(player, profession string, level, xp int) error {
			return w.putProfessionPlayer(player, profession, level, xp)
		})

	sc.Step(`^the plugin updates player "([^"]*)" as "([^"]*)" at level (\d+) with (\d+) xp$`,
		func(player, profession string, level, xp int) error {
			return w.putProfessionPlayer(player, profession, level, xp)
		})

	sc.Step(`^the plugin tries to record profession player with uuid "([^"]*)" as "([^"]*)" at level (\d+) with (\d+) xp$`,
		func(id, profession string, level, xp int) error {
			return w.professionDo(http.MethodPut, "/v1/nds-professions/players/"+id,
				map[string]any{
					"name":       "Invalido",
					"main_prof":  profession,
					"main_level": level,
					"main_xp":    xp,
				}, apiKey)
		})

	sc.Step(`^the API returns the profession players$`, func() error {
		return w.professionDo(http.MethodGet, "/v1/nds-professions/players", nil, apiKey)
	})

	sc.Step(`^the API receives a profession players request without the key$`, func() error {
		return w.professionDo(http.MethodGet, "/v1/nds-professions/players", nil, "")
	})

	sc.Step(`^the profession list has (\d+) player(?:s)?$`, func(want int) error {
		players, err := w.professionPlayers()
		if err != nil {
			return err
		}
		if len(players) != want {
			return fmt.Errorf("%d players, expected %d (body: %s)", len(players), want, w.body)
		}
		return nil
	})

	sc.Step(`^the profession list contains player "([^"]*)" as "([^"]*)" at level (\d+) with (\d+) xp$`,
		func(player, profession string, level, xp int) error {
			players, err := w.professionPlayers()
			if err != nil {
				return err
			}
			for _, p := range players {
				if p.UUID != uuidOf(player) {
					continue
				}
				if p.MainProf != profession || p.MainLevel != level || p.MainXP != xp {
					return fmt.Errorf("player %q is %q level %d xp %d, expected %q level %d xp %d (body: %s)",
						player, p.MainProf, p.MainLevel, p.MainXP, profession, level, xp, w.body)
				}
				return nil
			}
			return fmt.Errorf("player %q not found in profession list (body: %s)", player, w.body)
		})

	// -------------------------------------------------------------- settings
	sc.Step(`^the plugin records profession setting "([^"]*)" with value "([^"]*)"$`,
		func(key, value string) error {
			return w.professionDo(http.MethodPut, "/v1/nds-professions/settings/"+key,
				map[string]string{"value": value}, apiKey)
		})

	sc.Step(`^the plugin deletes profession settings with prefix "([^"]*)"$`,
		func(prefix string) error {
			return w.professionDo(http.MethodDelete,
				"/v1/nds-professions/settings?prefix="+prefix, nil, apiKey)
		})

	sc.Step(`^the API returns the profession settings$`, func() error {
		return w.professionDo(http.MethodGet, "/v1/nds-professions/settings", nil, apiKey)
	})

	sc.Step(`^the profession setting "([^"]*)" has value "([^"]*)"$`,
		func(key, want string) error {
			var body struct {
				Settings []struct {
					Key   string `json:"key"`
					Value string `json:"value"`
				} `json:"settings"`
			}
			if err := json.Unmarshal(w.body, &body); err != nil {
				return fmt.Errorf("decode profession settings: %w (body: %s)", err, w.body)
			}
			for _, s := range body.Settings {
				if s.Key == key {
					if s.Value != want {
						return fmt.Errorf("setting %q is %q, expected %q (body: %s)",
							key, s.Value, want, w.body)
					}
					return nil
				}
			}
			return fmt.Errorf("setting %q not found (body: %s)", key, w.body)
		})

	sc.Step(`^the profession setting "([^"]*)" is absent$`, func(key string) error {
		var body struct {
			Settings []struct {
				Key string `json:"key"`
			} `json:"settings"`
		}
		if err := json.Unmarshal(w.body, &body); err != nil {
			return fmt.Errorf("decode profession settings: %w (body: %s)", err, w.body)
		}
		for _, s := range body.Settings {
			if s.Key == key {
				return fmt.Errorf("setting %q is still present (body: %s)", key, w.body)
			}
		}
		return nil
	})

	sc.Step(`^the API deleted (\d+) profession setting(?:s)?$`, func(want int64) error {
		var body struct {
			Deleted int64 `json:"deleted"`
		}
		if err := json.Unmarshal(w.body, &body); err != nil {
			return fmt.Errorf("decode deleted: %w (body: %s)", err, w.body)
		}
		if body.Deleted != want {
			return fmt.Errorf("deleted %d, expected %d (body: %s)", body.Deleted, want, w.body)
		}
		return nil
	})

	// ---------------------------------------------------------------- blocks
	sc.Step(`^the plugin records profession block in world "([^"]*)" at (-?\d+), (-?\d+), (-?\d+) kind "([^"]*)" for player "([^"]*)" with data "([^"]*)"$`,
		func(world string, x, y, z int, kind, player, data string) error {
			return w.professionDo(http.MethodPut, "/v1/nds-professions/blocks", map[string]any{
				"world": world,
				"x":     x,
				"y":     y,
				"z":     z,
				"kind":  kind,
				"owner": uuidOf(player),
				"data":  data,
			}, apiKey)
		})

	sc.Step(`^the plugin deletes profession block in world "([^"]*)" at (-?\d+), (-?\d+), (-?\d+)$`,
		func(world string, x, y, z int) error {
			path := fmt.Sprintf("/v1/nds-professions/blocks/%s/%d/%d/%d", world, x, y, z)
			return w.professionDo(http.MethodDelete, path, nil, apiKey)
		})

	sc.Step(`^the API returns the profession blocks$`, func() error {
		return w.professionDo(http.MethodGet, "/v1/nds-professions/blocks", nil, apiKey)
	})

	type professionBlockRow struct {
		World string `json:"world"`
		X     int    `json:"x"`
		Y     int    `json:"y"`
		Z     int    `json:"z"`
		Data  string `json:"data"`
	}
	blocksOf := func() ([]professionBlockRow, error) {
		var body struct {
			Blocks []professionBlockRow `json:"blocks"`
		}
		if err := json.Unmarshal(w.body, &body); err != nil {
			return nil, fmt.Errorf("decode profession blocks: %w (body: %s)", err, w.body)
		}
		return body.Blocks, nil
	}

	sc.Step(`^the profession block list has (\d+) block(?:s)?$`, func(want int) error {
		blocks, err := blocksOf()
		if err != nil {
			return err
		}
		if len(blocks) != want {
			return fmt.Errorf("%d blocks, expected %d (body: %s)", len(blocks), want, w.body)
		}
		return nil
	})

	sc.Step(`^the profession block in world "([^"]*)" at (-?\d+), (-?\d+), (-?\d+) has data "([^"]*)"$`,
		func(world string, x, y, z int, want string) error {
			blocks, err := blocksOf()
			if err != nil {
				return err
			}
			for _, b := range blocks {
				if b.World == world && b.X == x && b.Y == y && b.Z == z {
					if b.Data != want {
						return fmt.Errorf("block data %q, expected %q (body: %s)",
							b.Data, want, w.body)
					}
					return nil
				}
			}
			return fmt.Errorf("block at %s/%d/%d/%d not found (body: %s)",
				world, x, y, z, w.body)
		})

	// -------------------------------------------------------------- migration
	sc.Step(`^the plugin imports a legacy snapshot with player "([^"]*)" as "([^"]*)" at level (\d+) with (\d+) xp, setting "([^"]*)" with value "([^"]*)", and one block$`,
		func(player, profession string, level, xp int, key, value string) error {
			return w.importProfessionLegacy(player, profession, level, xp, key, value)
		})

	sc.Step(`^the import response is imported$`, func() error {
		var body struct {
			Imported bool `json:"imported"`
		}
		if err := json.Unmarshal(w.body, &body); err != nil {
			return fmt.Errorf("decode import outcome: %w (body: %s)", err, w.body)
		}
		if !body.Imported {
			return fmt.Errorf("legacy import was skipped, expected imported (body: %s)", w.body)
		}
		return nil
	})

	sc.Step(`^the import response is skipped$`, func() error {
		var body struct {
			Imported bool `json:"imported"`
		}
		if err := json.Unmarshal(w.body, &body); err != nil {
			return fmt.Errorf("decode import outcome: %w (body: %s)", err, w.body)
		}
		if body.Imported {
			return fmt.Errorf("legacy import ran again, expected skipped (body: %s)", w.body)
		}
		return nil
	})
}
