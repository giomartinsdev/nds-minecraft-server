package tests

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/cucumber/godog"

	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/domain/ndscoin"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/postgres"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/shared/ui"
)

// joinAnswer is the answer of `POST /v1/players/joined`.
type joinAnswer struct {
	OK      bool  `json:"ok"`
	Granted bool  `json:"granted"`
	Amount  int64 `json:"amount"`
	Balance int64 `json:"balance"`
}

func registerNDSCoinSteps(sc *godog.ScenarioContext, w *world) {
	ctx := func() context.Context { return context.Background() }

	sc.Step(`^the player "([^"]*)" joins the server for the first time$`, func(player string) error {
		return w.join(player)
	})

	sc.Step(`^the player "([^"]*)" joined the server for the first time$`, func(player string) error {
		if err := w.join(player); err != nil {
			return err
		}
		if !w.joined.Granted {
			return fmt.Errorf("the first join did not grant the bonus: %+v", w.joined)
		}
		return nil
	})

	sc.Step(`^the bonus of "([^"]*)" was granted$`, func(player string) error {
		if !w.joined.Granted {
			return fmt.Errorf("bonus was not granted: %+v", w.joined)
		}
		if w.joined.Amount != ndscoin.WelcomeAmount {
			return fmt.Errorf("granted %d, expected %d", w.joined.Amount, ndscoin.WelcomeAmount)
		}
		return nil
	})

	sc.Step(`^the bonus of "([^"]*)" was not granted again$`, func(string) error {
		if w.joined.Granted {
			return fmt.Errorf("bonus was granted a second time: %+v", w.joined)
		}
		return nil
	})

	sc.Step(`^the bonus of "([^"]*)" has (\d+) NDSCoins in the database$`, func(player string, want int) error {
		var got int64
		err := pool.QueryRow(ctx(),
			`SELECT amount FROM coins.welcome_bonuses WHERE player_uuid = $1`, uuidOf(player)).Scan(&got)
		if err != nil {
			return fmt.Errorf("welcome bonus of %q: %w", player, err)
		}
		if got != int64(want) {
			return fmt.Errorf("welcome bonus of %q is %d, expected %d", player, got, want)
		}
		return nil
	})

	sc.Step(`^the dev bootstrap runs with (\d+)$`, func(amount int) error {
		_, err := postgres.ApplyDevBalance(ctx(), pool, int64(amount))
		return err
	})

	sc.Step(`^the dev bootstrap runs with (\d+) again$`, func(amount int) error {
		_, err := postgres.ApplyDevBalance(ctx(), pool, int64(amount))
		return err
	})

	/* ---------------------------------------------------------- missions */

	sc.Step(`^the player "([^"]*)" opened NDSCoin without progress$`, func(player string) error {
		return w.openWithStats("ndscoin", player, stats{})
	})

	sc.Step(`^the player "([^"]*)" completes mission (\d+)$`, func(player string, n int) error {
		return w.claimMission(player, n)
	})

	sc.Step(`^the player "([^"]*)" completes mission (\d+) again$`, func(player string, n int) error {
		return w.claimMission(player, n)
	})

	sc.Step(`^the player "([^"]*)" tries to claim mission (\d+) without progress$`,
		func(player string, n int) error {
			mission, ok := missionAt(n)
			if !ok {
				return fmt.Errorf("there is no mission %d", n)
			}
			w.lastMission = mission
			return w.clickWithStats("ndscoin", player, nil,
				ndscoin.MissionPrefix+mission.ID, &stats{})
		})

	sc.Step(`^the open menu has "(\d+)" daily missions$`, func(want int) error {
		got := 0
		for _, item := range w.render.Items {
			if strings.HasPrefix(item.Key, ndscoin.MissionPrefix) {
				got++
			}
		}
		if got != want {
			return fmt.Errorf("menu %q shows %d missions, expected %d", w.render.Screen, got, want)
		}
		return nil
	})

	sc.Step(`^today's missions are five and without repetition$`, func() error {
		missions := ndscoin.MissionsFor(clock())
		if len(missions) != 5 {
			return fmt.Errorf("%d missions today, expected 5", len(missions))
		}
		seen := map[string]bool{}
		for _, mission := range missions {
			if seen[mission.ID] {
				return fmt.Errorf("mission %q appears twice today", mission.ID)
			}
			seen[mission.ID] = true
		}
		return nil
	})

	sc.Step(`^tomorrow's missions are different from today's$`, func() error {
		today := ndscoin.MissionsFor(clock())
		tomorrow := ndscoin.MissionsFor(clock().AddDate(0, 0, 1))
		inToday := map[string]bool{}
		for _, mission := range today {
			inToday[mission.ID] = true
		}
		for _, mission := range tomorrow {
			if !inToday[mission.ID] {
				return nil
			}
		}
		return fmt.Errorf("tomorrow's missions are the same set as today's: %+v", today)
	})

	// The cutover is a DATE, not a deploy: a scenario asks the module what a
	// specific day pays, so the assertion never depends on when the suite runs.
	sc.Step(`^the missions of the day "([^"]*)" have no PvP mission$`, func(day string) error {
		at, err := missionDay(day)
		if err != nil {
			return err
		}
		for _, mission := range ndscoin.MissionsFor(at) {
			if mission.Metric == ndscoin.MetricPlayers {
				return fmt.Errorf("mission %q on %s still measures player kills", mission.ID, day)
			}
		}
		return nil
	})

	sc.Step(`^the missions of the day "([^"]*)" pay at most (\d+) NDSCoins$`,
		func(day string, limit int) error {
			at, err := missionDay(day)
			if err != nil {
				return err
			}
			var sum int64
			for _, mission := range ndscoin.MissionsFor(at) {
				sum += mission.Reward
			}
			if sum > int64(limit) {
				return fmt.Errorf("missions on %s pay %d NDSCoins, expected at most %d",
					day, sum, limit)
			}
			return nil
		})

	sc.Step(`^the wallet of "([^"]*)" has the reward of mission (\d+)$`,
		func(player string, n int) error {
			mission, ok := missionAt(n)
			if !ok {
				return fmt.Errorf("there is no mission %d", n)
			}
			return w.walletEquals(player, mission.Reward)
		})

	sc.Step(`^the wallet of "([^"]*)" still has the reward of mission (\d+)$`,
		func(player string, n int) error {
			mission, ok := missionAt(n)
			if !ok {
				return fmt.Errorf("there is no mission %d", n)
			}
			return w.walletEquals(player, mission.Reward)
		})

	sc.Step(`^the wallet of "([^"]*)" received the reward of mission (\d+)$`,
		func(player string, n int) error {
			mission, ok := missionAt(n)
			if !ok {
				return fmt.Errorf("there is no mission %d", n)
			}
			var got int64
			err := pool.QueryRow(ctx(),
				`SELECT COALESCE((SELECT balance FROM coins.wallets WHERE player_uuid = $1), 0)`,
				uuidOf(player)).Scan(&got)
			if err != nil {
				return err
			}
			if got < mission.Reward {
				return fmt.Errorf("wallet of %q has %d, expected at least %d", player, got, mission.Reward)
			}
			var claims int
			if err := pool.QueryRow(ctx(), `
				SELECT count(*) FROM missions.daily_claims
				WHERE player_uuid = $1 AND claim_date = $2 AND mission_id = $3`,
				uuidOf(player), ndscoin.Day(clock()), mission.ID).Scan(&claims); err != nil {
				return err
			}
			if claims != 1 {
				return fmt.Errorf("mission %q has %d claims, expected 1", mission.ID, claims)
			}
			return nil
		})

	sc.Step(`^mission (\d+) of "([^"]*)" was not paid twice$`,
		func(n int, player string) error {
			mission, ok := missionAt(n)
			if !ok {
				return fmt.Errorf("there is no mission %d", n)
			}
			var claims int
			if err := pool.QueryRow(ctx(), `
				SELECT count(*) FROM missions.daily_claims
				WHERE player_uuid = $1 AND claim_date = $2 AND mission_id = $3`,
				uuidOf(player), ndscoin.Day(clock()), mission.ID).Scan(&claims); err != nil {
				return err
			}
			if claims != 1 {
				return fmt.Errorf("mission %q has %d claims, expected 1", mission.ID, claims)
			}
			return nil
		})

	sc.Step(`^the balance of "([^"]*)" is recorded$`, func(player string) error {
		var got int64
		if err := pool.QueryRow(ctx(),
			`SELECT COALESCE((SELECT balance FROM coins.wallets WHERE player_uuid = $1), 0)`,
			uuidOf(player)).Scan(&got); err != nil {
			return err
		}
		w.balanceNotes[player] = got
		return nil
	})

	sc.Step(`^the balance of "([^"]*)" stays the same$`, func(player string) error {
		want, ok := w.balanceNotes[player]
		if !ok {
			return fmt.Errorf("balance of %q was not recorded", player)
		}
		var got int64
		if err := pool.QueryRow(ctx(),
			`SELECT COALESCE((SELECT balance FROM coins.wallets WHERE player_uuid = $1), 0)`,
			uuidOf(player)).Scan(&got); err != nil {
			return err
		}
		if got != want {
			return fmt.Errorf("wallet of %q changed from %d to %d", player, want, got)
		}
		return nil
	})

	sc.Step(`^the open menu does not have any claimed mission$`, func() error {
		for _, item := range w.render.Items {
			if !strings.HasPrefix(item.Key, ndscoin.MissionPrefix) {
				continue
			}
			for _, line := range item.Lore {
				if strings.Contains(strings.ToLower(ui.StripColors(line)), "resgatada") {
					return fmt.Errorf("mission %q is still marked as claimed: %s", item.Name, line)
				}
			}
		}
		return nil
	})

	sc.Step(`^slot (\d+) has a weekly mission$`, func(slot int) error {
		for _, item := range w.render.Items {
			if item.Slot == slot && strings.HasPrefix(item.Key, ndscoin.WeeklyMissionPrefix) {
				return nil
			}
		}
		return fmt.Errorf("slot %d is not a weekly mission in %q", slot, w.render.Screen)
	})

	sc.Step(`^the open menu has "(\d+)" weekly missions$`, func(want int) error {
		got := 0
		for _, item := range w.render.Items {
			if strings.HasPrefix(item.Key, ndscoin.WeeklyMissionPrefix) {
				got++
			}
		}
		if got != want {
			return fmt.Errorf("menu %q shows %d weekly missions, expected %d", w.render.Screen, got, want)
		}
		return nil
	})

	sc.Step(`^today's weekly missions are four and without repetition$`, func() error {
		missions := ndscoin.WeeklyMissionsFor(clock())
		if len(missions) != ndscoin.WeeklyMissions {
			return fmt.Errorf("%d weekly missions, expected %d", len(missions), ndscoin.WeeklyMissions)
		}
		seenID := map[string]bool{}
		seenMetric := map[ndscoin.Metric]bool{}
		for _, mission := range missions {
			if seenID[mission.ID] {
				return fmt.Errorf("weekly mission %q appears twice", mission.ID)
			}
			if seenMetric[mission.Metric] {
				return fmt.Errorf("two weekly missions of metric %q today", mission.Metric)
			}
			seenID[mission.ID] = true
			seenMetric[mission.Metric] = true
		}
		return nil
	})

	sc.Step(`^next week's weekly missions are different from today's$`, func() error {
		today := ndscoin.WeeklyMissionsFor(clock())
		next := ndscoin.WeeklyMissionsFor(clock().AddDate(0, 0, 7))
		inToday := map[string]bool{}
		for _, mission := range today {
			inToday[mission.ID] = true
		}
		for _, mission := range next {
			if !inToday[mission.ID] {
				return nil
			}
		}
		return fmt.Errorf("next week's weekly missions are the same set as this week's: %+v", today)
	})

	sc.Step(`^weekly missions are harder and pay more than daily ones$`, func() error {
		daily := ndscoin.MissionsFor(clock())
		weekly := ndscoin.WeeklyMissionsFor(clock())
		maxDailyReward := int64(0)
		maxDailyTarget := map[ndscoin.Metric]int64{}
		for _, mission := range daily {
			if mission.Reward > maxDailyReward {
				maxDailyReward = mission.Reward
			}
			if mission.Target > maxDailyTarget[mission.Metric] {
				maxDailyTarget[mission.Metric] = mission.Target
			}
		}
		for _, mission := range weekly {
			if mission.Reward <= maxDailyReward {
				return fmt.Errorf("weekly %q pays %d, not more than daily max %d",
					mission.ID, mission.Reward, maxDailyReward)
			}
			// Compare against the hardest daily mission of the same metric even
			// if today's rotation did not draw one: read the whole pool.
			var poolMax int64
			for _, candidate := range ndscoin.Pool {
				if candidate.Metric == mission.Metric && candidate.Target > poolMax {
					poolMax = candidate.Target
				}
			}
			if mission.Target <= poolMax {
				return fmt.Errorf("weekly %q target %d is not harder than daily max %d",
					mission.ID, mission.Target, poolMax)
			}
		}
		return nil
	})

	sc.Step(`^it is already the next week$`, func() error {
		dayOffset += 7
		return nil
	})

	sc.Step(`^the open menu does not have any claimed weekly mission$`, func() error {
		for _, item := range w.render.Items {
			if !strings.HasPrefix(item.Key, ndscoin.WeeklyMissionPrefix) {
				continue
			}
			for _, line := range item.Lore {
				if strings.Contains(strings.ToLower(ui.StripColors(line)), "resgatada") {
					return fmt.Errorf("weekly mission %q is still marked as claimed: %s", item.Name, line)
				}
			}
		}
		return nil
	})

	sc.Step(`^the wallet of "([^"]*)" received the reward of weekly mission (\d+)$`,
		func(player string, n int) error {
			mission, ok := weeklyMissionAt(n)
			if !ok {
				return fmt.Errorf("there is no weekly mission %d", n)
			}
			var got int64
			err := pool.QueryRow(ctx(),
				`SELECT COALESCE((SELECT balance FROM coins.wallets WHERE player_uuid = $1), 0)`,
				uuidOf(player)).Scan(&got)
			if err != nil {
				return err
			}
			if got < mission.Reward {
				return fmt.Errorf("wallet of %q has %d, expected at least weekly reward %d",
					player, got, mission.Reward)
			}
			var claims int
			if err := pool.QueryRow(ctx(), `
				SELECT count(*) FROM missions.weekly_claims
				WHERE player_uuid = $1 AND week_start = $2 AND mission_id = $3`,
				uuidOf(player), ndscoin.WeekStart(clock()), mission.ID).Scan(&claims); err != nil {
				return err
			}
			if claims != 1 {
				return fmt.Errorf("weekly mission %q has %d claims, expected 1", mission.ID, claims)
			}
			return nil
		})

	sc.Step(`^weekly mission (\d+) of "([^"]*)" was not paid twice$`,
		func(n int, player string) error {
			mission, ok := weeklyMissionAt(n)
			if !ok {
				return fmt.Errorf("there is no weekly mission %d", n)
			}
			var claims int
			if err := pool.QueryRow(ctx(), `
				SELECT count(*) FROM missions.weekly_claims
				WHERE player_uuid = $1 AND week_start = $2 AND mission_id = $3`,
				uuidOf(player), ndscoin.WeekStart(clock()), mission.ID).Scan(&claims); err != nil {
				return err
			}
			if claims != 1 {
				return fmt.Errorf("weekly mission %q has %d claims, expected 1", mission.ID, claims)
			}
			return nil
		})
}

/* ------------------------------------------------------------------ helpers */

func (w *world) join(player string) error {
	body, err := json.Marshal(map[string]any{
		"player": map[string]string{"uuid": uuidOf(player), "name": player},
	})
	if err != nil {
		return err
	}
	req, err := http.NewRequest(http.MethodPost, w.server.URL+"/v1/players/joined",
		strings.NewReader(string(body)))
	if err != nil {
		return err
	}
	req.Header.Set("X-Api-Key", apiKey)
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	w.status = resp.StatusCode
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}
	w.body = raw
	w.joined = joinAnswer{}
	if resp.StatusCode == http.StatusOK {
		if err := json.Unmarshal(raw, &w.joined); err != nil {
			return fmt.Errorf("decode joined: %w (body: %s)", err, raw)
		}
		// The generic "the response is ok" step reads w.result; a join has its own
		// answer shape, so mirror only the success bit.
		w.result = ui.Result{OK: w.joined.OK}
	}
	return nil
}

func missionAt(n int) (ndscoin.Mission, bool) {
	missions := ndscoin.MissionsFor(clock())
	if n < 1 || n > len(missions) {
		return ndscoin.Mission{}, false
	}
	return missions[n-1], true
}

func weeklyMissionAt(n int) (ndscoin.Mission, bool) {
	missions := ndscoin.WeeklyMissionsFor(clock())
	if n < 1 || n > len(missions) {
		return ndscoin.Mission{}, false
	}
	return missions[n-1], true
}

// claimMission clicks the mission row carrying every metric above its target.
// The baseline was captured by the "without progress" Given; the claim therefore
// sees real progress and the reward is credited.
func (w *world) claimMission(player string, n int) error {
	mission, ok := missionAt(n)
	if !ok {
		return fmt.Errorf("there is no mission %d", n)
	}
	w.lastMission = mission
	full := mission.Target + 1
	progress := stats{
		mobsKilled:    int(full),
		blocksMined:   int(full),
		distanceCm:    int(full),
		playSeconds:   int(full),
		playersKilled: int(full),
		fishCaught:    int(full),
	}
	return w.clickWithStats("ndscoin", player, nil,
		ndscoin.MissionPrefix+mission.ID, &progress)
}

// missionDay reads a scenario date as the API reads a mission day: midnight in
// Brazil, not in the machine's timezone.
func missionDay(day string) (time.Time, error) {
	return time.ParseInLocation("2006-01-02", day, ui.Brazil)
}

func (w *world) walletEquals(player string, want int64) error {
	var got int64
	err := pool.QueryRow(context.Background(),
		`SELECT COALESCE((SELECT balance FROM coins.wallets WHERE player_uuid = $1), 0)`,
		uuidOf(player)).Scan(&got)
	if err != nil {
		return err
	}
	if got != want {
		return fmt.Errorf("wallet of %q is %d, expected %d", player, got, want)
	}
	return nil
}
