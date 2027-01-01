package tests

import (
	"context"
	"fmt"
	"strings"

	"github.com/cucumber/godog"

	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/shared/ui"
)

// The hearts scoreboard is the only axis that does NOT read the `content.player_stats` cache: possession
// lives in `hearts.owners`, the table the plugin mirrors on every change.
// These steps prepare the possession in the database and the portrait the plugin sends on the
// click — the split the renderer makes between "database truth" and "what only the
// world knows".
func registerRankHeartsSteps(sc *godog.ScenarioContext, w *world) {
	ctx := func() context.Context { return context.Background() }

	sc.Step(`^"(\d+)" players have hearts$`, func(n int) error {
		for i := 1; i <= n; i++ {
			uuid := fmt.Sprintf("00000000-0000-0000-0000-%012d", i)
			name := fmt.Sprintf("Jogador%02d", i)
			if _, err := pool.Exec(ctx(), `
				INSERT INTO hearts.owners (kind, owner) VALUES ($1, $2::uuid)
				ON CONFLICT DO NOTHING`, fmt.Sprintf("heart%02d", i), uuid); err != nil {
				return fmt.Errorf("give heart to %q: %w", name, err)
			}
			if _, err := pool.Exec(ctx(), `
				INSERT INTO content.player_stats (player_uuid, player_name) VALUES ($1, $2)
				ON CONFLICT (player_uuid) DO UPDATE SET player_name = EXCLUDED.player_name`,
				uuid, name); err != nil {
				return fmt.Errorf("name %q: %w", name, err)
			}
		}
		return nil
	})

	sc.Step(`^the open menu has "(\d+)" players in the hearts scoreboard$`, func(n int) error {
		count := 0
		for _, it := range w.render.Items {
			if strings.HasPrefix(it.Key, "rank.hearts.") {
				count++
			}
		}
		if count != n {
			return fmt.Errorf("ranking has %d players, expected %d", count, n)
		}
		return nil
	})

	sc.Step(`^that "([^"]*)" has the hearts "([^"]*)"$`, func(player, kinds string) error {
		return seedHeartOwnership(ctx(), player, kinds)
	})

	sc.Step(`^that "([^"]*)" has no hearts$`, func(player string) error {
		return seedHeartOwnership(ctx(), player, "")
	})

	// The portrait says what the database does not store: Bia online with one active heart,
	// two sealed and the bonus they add up to.
	sc.Step(`^the player "([^"]*)" opens the menu "rank_hearts" with the portrait$`,
		func(player string) error {
			p := portraitOfAlex()
			p.roster = []ui.HeartOwner{{
				UUID:    uuidBia,
				Name:    "Bia",
				Owned:   []string{"zombie", "blaze", "creeper"},
				Active:  []string{"zombie"},
				Sealed:  []string{"blaze", "creeper"},
				BonusHP: 2,
			}}
			return w.openHearts("rank_hearts", player, p)
		})
}

// seedHeartOwnership replaces one player's hearts and writes their name into the
// scoreboard cache. The name matters: `hearts.owners` stores only a uuid, and
// the ranking must name who is OFFLINE too — `content.player_stats` is where the sweep
// keeps everybody's name.
func seedHeartOwnership(ctx context.Context, player, kinds string) error {
	uuid := uuidOf(player)
	if _, err := pool.Exec(ctx,
		`DELETE FROM hearts.owners WHERE owner = $1::uuid`, uuid); err != nil {
		return fmt.Errorf("clean heart ownership of %q: %w", player, err)
	}
	for _, kind := range strings.Split(kinds, ",") {
		kind = strings.TrimSpace(kind)
		if kind == "" {
			continue
		}
		if _, err := pool.Exec(ctx,
			`INSERT INTO hearts.owners (kind, owner) VALUES ($1, $2::uuid)`,
			kind, uuid); err != nil {
			return fmt.Errorf("give heart %q to %q: %w", kind, player, err)
		}
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO content.player_stats (player_uuid, player_name) VALUES ($1, $2)
		ON CONFLICT (player_uuid) DO UPDATE SET player_name = EXCLUDED.player_name`,
		uuid, player); err != nil {
		return fmt.Errorf("name %q in the scoreboard: %w", player, err)
	}
	return nil
}
