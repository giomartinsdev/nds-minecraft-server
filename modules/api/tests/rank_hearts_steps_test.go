package tests

import (
	"context"
	"fmt"
	"strings"

	"github.com/cucumber/godog"

	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/shared/ui"
)

// O Placar de corações é o único eixo que NÃO lê o cache `player_stats`: a posse
// mora em `nds_hearts_owners`, a tabela que o plugin espelha a cada mudança.
// Estes passos preparam a posse no banco e o retrato que o plugin manda no
// clique — a divisão que o renderer faz entre "verdade do banco" e "o que só o
// mundo sabe".
func registerRankHeartsSteps(sc *godog.ScenarioContext, w *world) {
	ctx := func() context.Context { return context.Background() }

	sc.Step(`^"(\d+)" jogadores têm corações$`, func(n int) error {
		for i := 1; i <= n; i++ {
			uuid := fmt.Sprintf("00000000-0000-0000-0000-%012d", i)
			name := fmt.Sprintf("Jogador%02d", i)
			if _, err := pool.Exec(ctx(), `
				INSERT INTO nds_hearts_owners (kind, owner) VALUES ($1, $2::uuid)
				ON CONFLICT DO NOTHING`, fmt.Sprintf("heart%02d", i), uuid); err != nil {
				return fmt.Errorf("give heart to %q: %w", name, err)
			}
			if _, err := pool.Exec(ctx(), `
				INSERT INTO player_stats (player_uuid, player_name) VALUES ($1, $2)
				ON CONFLICT (player_uuid) DO UPDATE SET player_name = EXCLUDED.player_name`,
				uuid, name); err != nil {
				return fmt.Errorf("name %q: %w", name, err)
			}
		}
		return nil
	})

	sc.Step(`^o menu aberto tem "(\d+)" jogadores no placar de corações$`, func(n int) error {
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

	sc.Step(`^que "([^"]*)" tem os corações "([^"]*)"$`, func(player, kinds string) error {
		return seedHeartOwnership(ctx(), player, kinds)
	})

	sc.Step(`^que "([^"]*)" não tem coração nenhum$`, func(player string) error {
		return seedHeartOwnership(ctx(), player, "")
	})

	// O retrato diz o que o banco não guarda: Bia online com um coração ativo,
	// dois selados e o bônus que eles somam.
	sc.Step(`^o jogador "([^"]*)" abre o menu "rank_hearts" com o retrato$`,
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
// scoreboard cache. The name matters: `nds_hearts_owners` stores only a uuid, and
// the ranking must name who is OFFLINE too — `player_stats` is where the sweep
// keeps everybody's name.
func seedHeartOwnership(ctx context.Context, player, kinds string) error {
	uuid := uuidOf(player)
	if _, err := pool.Exec(ctx,
		`DELETE FROM nds_hearts_owners WHERE owner = $1::uuid`, uuid); err != nil {
		return fmt.Errorf("clean heart ownership of %q: %w", player, err)
	}
	for _, kind := range strings.Split(kinds, ",") {
		kind = strings.TrimSpace(kind)
		if kind == "" {
			continue
		}
		if _, err := pool.Exec(ctx,
			`INSERT INTO nds_hearts_owners (kind, owner) VALUES ($1, $2::uuid)`,
			kind, uuid); err != nil {
			return fmt.Errorf("give heart %q to %q: %w", kind, player, err)
		}
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO player_stats (player_uuid, player_name) VALUES ($1, $2)
		ON CONFLICT (player_uuid) DO UPDATE SET player_name = EXCLUDED.player_name`,
		uuid, player); err != nil {
		return fmt.Errorf("name %q in the scoreboard: %w", player, err)
	}
	return nil
}
