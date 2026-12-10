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

	sc.Step(`^o jogador "([^"]*)" entra no servidor pela primeira vez$`, func(player string) error {
		return w.join(player)
	})

	sc.Step(`^o jogador "([^"]*)" entrou no servidor pela primeira vez$`, func(player string) error {
		if err := w.join(player); err != nil {
			return err
		}
		if !w.joined.Granted {
			return fmt.Errorf("the first join did not grant the bonus: %+v", w.joined)
		}
		return nil
	})

	sc.Step(`^o bônus de "([^"]*)" foi concedido$`, func(player string) error {
		if !w.joined.Granted {
			return fmt.Errorf("bonus was not granted: %+v", w.joined)
		}
		if w.joined.Amount != ndscoin.WelcomeAmount {
			return fmt.Errorf("granted %d, expected %d", w.joined.Amount, ndscoin.WelcomeAmount)
		}
		return nil
	})

	sc.Step(`^o bônus de "([^"]*)" não foi concedido de novo$`, func(string) error {
		if w.joined.Granted {
			return fmt.Errorf("bonus was granted a second time: %+v", w.joined)
		}
		return nil
	})

	sc.Step(`^o bônus de "([^"]*)" tem (\d+) NDSCoins no banco$`, func(player string, want int) error {
		var got int64
		err := pool.QueryRow(ctx(),
			`SELECT amount FROM welcome_bonuses WHERE player_uuid = $1`, uuidOf(player)).Scan(&got)
		if err != nil {
			return fmt.Errorf("welcome bonus of %q: %w", player, err)
		}
		if got != int64(want) {
			return fmt.Errorf("welcome bonus of %q is %d, expected %d", player, got, want)
		}
		return nil
	})

	sc.Step(`^o bootstrap de dev roda com (\d+)$`, func(amount int) error {
		_, err := postgres.ApplyDevBalance(ctx(), pool, int64(amount))
		return err
	})

	sc.Step(`^o bootstrap de dev roda com (\d+) de novo$`, func(amount int) error {
		_, err := postgres.ApplyDevBalance(ctx(), pool, int64(amount))
		return err
	})

	/* ---------------------------------------------------------- missions */

	sc.Step(`^o jogador "([^"]*)" abriu o NDSCoin sem progresso$`, func(player string) error {
		return w.openWithStats("ndscoin", player, stats{})
	})

	sc.Step(`^o jogador "([^"]*)" cumpre a missão (\d+)$`, func(player string, n int) error {
		return w.claimMission(player, n)
	})

	sc.Step(`^o jogador "([^"]*)" cumpre a missão (\d+) de novo$`, func(player string, n int) error {
		return w.claimMission(player, n)
	})

	sc.Step(`^o jogador "([^"]*)" tenta resgatar a missão (\d+) sem progresso$`,
		func(player string, n int) error {
			mission, ok := missionAt(n)
			if !ok {
				return fmt.Errorf("there is no mission %d", n)
			}
			w.lastMission = mission
			return w.clickWithStats("ndscoin", player, nil,
				ndscoin.MissionPrefix+mission.ID, &stats{})
		})

	sc.Step(`^o menu aberto tem "(\d+)" missões diárias$`, func(want int) error {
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

	sc.Step(`^as missões de hoje são cinco e sem repetição$`, func() error {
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

	sc.Step(`^as missões de amanhã são diferentes das de hoje$`, func() error {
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
	sc.Step(`^as missões do dia "([^"]*)" não têm missão de PvP$`, func(day string) error {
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

	sc.Step(`^as missões do dia "([^"]*)" pagam no máximo (\d+) NDSCoins$`,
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

	sc.Step(`^a carteira de "([^"]*)" tem a recompensa da missão (\d+)$`,
		func(player string, n int) error {
			mission, ok := missionAt(n)
			if !ok {
				return fmt.Errorf("there is no mission %d", n)
			}
			return w.walletEquals(player, mission.Reward)
		})

	sc.Step(`^a carteira de "([^"]*)" continua com a recompensa da missão (\d+)$`,
		func(player string, n int) error {
			mission, ok := missionAt(n)
			if !ok {
				return fmt.Errorf("there is no mission %d", n)
			}
			return w.walletEquals(player, mission.Reward)
		})

	sc.Step(`^o menu aberto não tem nenhuma missão resgatada$`, func() error {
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
		// The generic "a resposta é ok" step reads w.result; a join has its own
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

// claimMission clicks the mission row carrying every metric above its target.
// The baseline was captured by the "sem progresso" Given; the claim therefore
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
		`SELECT COALESCE((SELECT balance FROM wallets WHERE player_uuid = $1), 0)`,
		uuidOf(player)).Scan(&got)
	if err != nil {
		return err
	}
	if got != want {
		return fmt.Errorf("wallet of %q is %d, expected %d", player, got, want)
	}
	return nil
}
