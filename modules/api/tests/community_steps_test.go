package tests

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/cucumber/godog"
)

// community_steps covers the batch of screens that read the databases of the
// other modules: the scoreboard (cache upserted by profile renders), the wallet
// statement (a UNION over `sales`/`daily_claims`) and the inbox (derived from
// the same tables plus the `content.inbox_reads` watermark).
func registerCommunitySteps(sc *godog.ScenarioContext, w *world) {
	/* ------------------------------------------------------------- place*/

	// One cached snapshot. The cache is filled by real profile renders; this
	// step lets a scenario populate OTHER players without making each one open
	// a profile first — the point is the ORDER, not the filling mechanism.
	sc.Step(`^the row of "([^"]*)" on the scoreboard has time "(\d+)", mobs "(\d+)" and blocks "(\d+)"$`,
		func(player string, seconds, mobs, blocks int) error {
			return w.putStatsRow(player, 0, 0, 0, 0, seconds, mobs, blocks)
		})

	// The other four axes. Kept separate from the first step so the three-axis
	// scenarios keep reading like the screen they describe.
	sc.Step(`^the row of "([^"]*)" on the scoreboard has items "(\d+)", deaths "(\d+)", distance "(\d+)" and pvp "(\d+)"$`,
		func(player string, items, deaths, distance, pvp int) error {
			return w.putStatsRow(player, items, deaths, distance, pvp, 0, 0, 0)
		})

	// A scoreboard with enough rows to need a second page. The uuids are built
	// from the index (never from the name length) so every row is a distinct
	// player; deaths grow with the index, which makes the order predictable:
	// page 2 starts at Jogador02 and ends at Jogador01.
	sc.Step(`^the scoreboard has (\d+) players with deaths from 1 to (\d+)$`, func(n, want int) error {
		if n != want {
			return fmt.Errorf("inconsistent step: %d players, deaths up to %d", n, want)
		}
		ctx := context.Background()
		for i := 1; i <= n; i++ {
			id := fmt.Sprintf("00000000-0000-4000-8000-%012d", i)
			name := fmt.Sprintf("Jogador%02d", i)
			if _, err := pool.Exec(ctx, `
				INSERT INTO content.player_stats (player_uuid, player_name, play_seconds, mobs_killed,
				                          blocks_mined, items_used, deaths, distance_cm, players_killed)
				VALUES ($1, $2, 0, 0, 0, 0, $3, 0, 0)
				ON CONFLICT (player_uuid) DO UPDATE
				SET player_name = EXCLUDED.player_name, deaths = EXCLUDED.deaths,
				    updated_at = now()`, id, name, i); err != nil {
				return fmt.Errorf("bulk scoreboard row %d: %w", i, err)
			}
		}
		return nil
	})

	// One poll that ENDED a minute ago, owned by the given player. The inbox
	// derives "ended" from the clock, so a real row with a past `ends_at` is
	// exactly what the server produces with no cron.
	sc.Step(`^a poll "([^"]*)" owned by "([^"]*)" ended recently$`,
		func(slug, owner string) error {
			_, err := pool.Exec(context.Background(), `
				INSERT INTO content.polls (slug, title, owner_uuid, owner_name, ends_at, position)
				VALUES ($1, $2, $3, $4, now() - interval '1 minute',
				        COALESCE((SELECT max(position) + 10 FROM content.polls), 10))
				ON CONFLICT (slug) DO UPDATE SET ends_at = EXCLUDED.ends_at`,
				slug, "Enquete encerrada", uuidOf(owner), owner)
			if err != nil {
				return fmt.Errorf("ended poll %q: %w", slug, err)
			}
			return nil
		})

	// A watermark in the PAST. Clicking "Marcar como lidas" stamps now(), which
	// is newer than any fixture created before it — the inbox scenarios that
	// need something to have happened after the last read must backdate the
	// mark instead of faking event timestamps.
	sc.Step(`^the inbox of "([^"]*)" was read "(\d+)" minutes ago$`,
		func(player string, minutes int) error {
			_, err := pool.Exec(context.Background(), `
				INSERT INTO content.inbox_reads (player_uuid, seen_at)
				VALUES ($1, now() - make_interval(mins => $2))
				ON CONFLICT (player_uuid) DO UPDATE SET seen_at = EXCLUDED.seen_at`,
				uuidOf(player), minutes)
			if err != nil {
				return fmt.Errorf("backdate inbox of %q: %w", player, err)
			}
			return nil
		})

	// Bulk sales straight in the table: the pagination scenario needs 40 rows,
	// and clicking through 40 purchases would exercise the shop prompt, not the
	// pager.
	sc.Step(`^the statement of "([^"]*)" has "(\d+)" old sales$`,
		func(player string, n int) error {
			ctx := context.Background()
			for i := 0; i < n; i++ {
				_, err := pool.Exec(ctx, `
					INSERT INTO shop.sales (id, listing_id, seller_uuid, seller_name,
					                   buyer_uuid, buyer_name, material, item_name,
					                   item_data, qty, unit_price, total)
					VALUES ($1, 'listing_seed', $2, $3, 'buyer-fixed-uuid', 'Caio',
					        'DIAMOND', 'Bloco antigo', '', 1, 10, 10)`,
					fmt.Sprintf("sale_bulk_%s_%02d", player, i), uuidOf(player), player)
				if err != nil {
					return fmt.Errorf("bulk sale %d of %q: %w", i, player, err)
				}
			}
			return nil
		})

	/* ---------------------------------------------------------- assertions */

	sc.Step(`^the open menu has "(\d+)" statement rows$`, func(want int) error {
		got := 0
		for _, it := range w.render.Items {
			if strings.HasPrefix(it.Key, "ledger.item.") && it.Key != "ledger.item.empty" {
				got++
			}
		}
		if got != want {
			return fmt.Errorf("%d statement rows, expected %d", got, want)
		}
		return nil
	})

	/* ------------------------------------------------ inbox: every kind */

	// The inbox is derived from the SAME tables the statement reads. These
	// fixtures write one row each, backdated a few minutes, so a watermark ten
	// minutes old sees every kind as unread without touching the clock.
	sc.Step(`^the welcome bonus of "([^"]*)" paid "(\d+)" NDSC$`,
		func(player string, amount int) error {
			_, err := pool.Exec(context.Background(), `
				INSERT INTO coins.welcome_bonuses (player_uuid, amount, granted_at)
				VALUES ($1, $2, now() - interval '5 minutes')
				ON CONFLICT (player_uuid) DO UPDATE
				SET amount = EXCLUDED.amount, granted_at = EXCLUDED.granted_at`,
				uuidOf(player), amount)
			if err != nil {
				return fmt.Errorf("welcome bonus of %q: %w", player, err)
			}
			return nil
		})

	sc.Step(`^the mission "([^"]*)" of "([^"]*)" paid "(\d+)" NDSC$`,
		func(mission, player string, reward int) error {
			_, err := pool.Exec(context.Background(), `
				INSERT INTO missions.daily_claims (player_uuid, claim_date, mission_id,
				                            mission_name, reward, claimed_at)
				VALUES ($1, CURRENT_DATE, $2, $2, $3, now() - interval '5 minutes')
				ON CONFLICT (player_uuid, claim_date, mission_id) DO NOTHING`,
				uuidOf(player), mission, reward)
			if err != nil {
				return fmt.Errorf("mission claim of %q: %w", player, err)
			}
			return nil
		})

	sc.Step(`^the weekly mission "([^"]*)" of "([^"]*)" paid "(\d+)" NDSC$`,
		func(mission, player string, reward int) error {
			_, err := pool.Exec(context.Background(), `
				INSERT INTO missions.weekly_claims (player_uuid, week_start, mission_id,
				                                 mission_name, reward, claimed_at)
				VALUES ($1, CURRENT_DATE, $2, $2, $3, now() - interval '5 minutes')
				ON CONFLICT (player_uuid, week_start, mission_id) DO NOTHING`,
				uuidOf(player), mission, reward)
			if err != nil {
				return fmt.Errorf("weekly mission claim of %q: %w", player, err)
			}
			return nil
		})

	sc.Step(`^the daily claim of "([^"]*)" paid "(\d+)" NDSC$`,
		func(player string, amount int) error {
			_, err := pool.Exec(context.Background(), `
				INSERT INTO coins.daily_claims (player_uuid, claim_date, amount, claimed_at)
				VALUES ($1, CURRENT_DATE, $2, now() - interval '5 minutes')
				ON CONFLICT (player_uuid, claim_date) DO NOTHING`,
				uuidOf(player), amount)
			if err != nil {
				return fmt.Errorf("daily claim of %q: %w", player, err)
			}
			return nil
		})

	sc.Step(`^"([^"]*)" made a Pix of (\d+) NDSC to "([^"]*)"$`,
		func(from string, amount int, to string) error {
			_, err := pool.Exec(context.Background(), `
				INSERT INTO coins.pix_transfers (id, from_uuid, from_name, to_uuid, to_name,
				                           amount, created_at)
				VALUES ($1, $2, $3, $4, $5, $6, now() - interval '5 minutes')
				ON CONFLICT (id) DO NOTHING`,
				"pix_fixture_"+from+"_"+to, uuidOf(from), from, uuidOf(to), to, amount)
			if err != nil {
				return fmt.Errorf("pix fixture %q -> %q: %w", from, to, err)
			}
			return nil
		})

	// The JSON feed behind the screen. It must report the SAME number and the
	// SAME kinds the chest draws; a future SSE streams exactly this.
	sc.Step(`^the inbox feed of "([^"]*)" has "(\d+)" news items$`,
		func(player string, want int) error {
			snapshot, err := w.getInboxFeed(player)
			if err != nil {
				return err
			}
			if snapshot.Count != want {
				return fmt.Errorf("feed of %q has %d news items, expected %d: %+v",
					player, snapshot.Count, want, snapshot.Events)
			}
			return nil
		})

	sc.Step(`^the inbox feed of "([^"]*)" has an event of type "([^"]*)"$`,
		func(player, kind string) error {
			snapshot, err := w.getInboxFeed(player)
			if err != nil {
				return err
			}
			for _, event := range snapshot.Events {
				if event.Kind == kind {
					return nil
				}
			}
			return fmt.Errorf("feed of %q has no %q event: %+v", player, kind, snapshot.Events)
		})
}

// getInboxFeed reads /v1/inbox the way a future SSE/panel will: the same JSON,
// keyed, with no watermark move. It decodes only what the steps assert on.
func (w *world) getInboxFeed(player string) (inboxFeed, error) {
	req, err := http.NewRequest(http.MethodGet,
		w.server.URL+"/v1/inbox?uuid="+uuidOf(player), nil)
	if err != nil {
		return inboxFeed{}, err
	}
	req.Header.Set("X-Api-Key", apiKey)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return inboxFeed{}, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return inboxFeed{}, err
	}
	if resp.StatusCode != http.StatusOK {
		return inboxFeed{}, fmt.Errorf("inbox feed status %d: %s", resp.StatusCode, body)
	}
	var snapshot inboxFeed
	if err := json.Unmarshal(body, &snapshot); err != nil {
		return inboxFeed{}, fmt.Errorf("decode inbox feed: %w (%s)", err, body)
	}
	return snapshot, nil
}

type inboxFeed struct {
	Count  int `json:"count"`
	Events []struct {
		ID       string `json:"id"`
		Kind     string `json:"kind"`
		Title    string `json:"title"`
		Detail   string `json:"detail"`
		Material string `json:"material"`
	} `json:"events"`
}

// putStatsRow writes one cached snapshot with EVERY axis. The scenarios name
// only the axes they assert on; the rest are zero, which is what a player who
// never did the thing sends anyway.
func (w *world) putStatsRow(player string, items, deaths, distance, pvp,
	seconds, mobs, blocks int) error {
	_, err := pool.Exec(context.Background(), `
		INSERT INTO content.player_stats (player_uuid, player_name, play_seconds, mobs_killed,
		                          blocks_mined, items_used, deaths, distance_cm, players_killed)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		ON CONFLICT (player_uuid) DO UPDATE
		SET player_name = EXCLUDED.player_name,
		    play_seconds = EXCLUDED.play_seconds,
		    mobs_killed = EXCLUDED.mobs_killed,
		    blocks_mined = EXCLUDED.blocks_mined,
		    items_used = EXCLUDED.items_used,
		    deaths = EXCLUDED.deaths,
		    distance_cm = EXCLUDED.distance_cm,
		    players_killed = EXCLUDED.players_killed,
		    updated_at = now()`,
		uuidOf(player), player, seconds, mobs, blocks, items, deaths, distance, pvp)
	if err != nil {
		return fmt.Errorf("stats row of %q: %w", player, err)
	}
	return nil
}
