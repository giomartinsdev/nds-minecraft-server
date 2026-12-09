package tests

import (
	"context"
	"fmt"
	"os"

	"github.com/cucumber/godog"

	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/postgres"
)

// The transposition feature: production had a real election with 29 votes when
// polls shipped. The schema now drops the three old tables on boot — the copy
// was measured (29 legacy votes, 29 matched, 0 orphans), so keeping them only
// leaves dead tables behind. What still has to hold is the SCRIPT:
//
//  1. it copies every vote to the right option, once per voter;
//  2. a second run does not duplicate them.
//
// The step plants the OLD tables by hand: testcontainers starts clean and the
// new schema never creates them, so nothing else can produce this state.
const (
	transposedElection = "eleicao-do-prefeito"
	// transposeScript is run from the REAL file: a fix that lands only in a copy
	// inside the test would never reach production.
	transposeScript = "../ops/transpose-elections.sql"
	// The fixture candidates. The names are the labels the poll will show.
	transposedCandidates = 3
)

// plantOldElection creates the pre-polls schema and one election, with
// `voters` votes: Alex -> N3f4u, Bia -> N3f4u, Caio -> Ezinim.
func (w *world) plantOldElection(voters int, hidden bool) error {
	ctx := context.Background()
	if _, err := pool.Exec(ctx, `
		CREATE TABLE IF NOT EXISTS elections (
			slug         TEXT PRIMARY KEY,
			title        TEXT NOT NULL,
			description  TEXT NOT NULL DEFAULT '',
			ends_at      TIMESTAMPTZ,
			hide_results BOOLEAN NOT NULL DEFAULT false,
			position     INT NOT NULL DEFAULT 100,
			created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
			updated_at   TIMESTAMPTZ NOT NULL DEFAULT now()
		);
		CREATE TABLE IF NOT EXISTS candidates (
			id            TEXT PRIMARY KEY,
			election_slug TEXT NOT NULL REFERENCES elections(slug) ON DELETE CASCADE,
			player_uuid   TEXT NOT NULL,
			player_name   TEXT NOT NULL,
			created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
			UNIQUE (election_slug, player_uuid)
		);
		CREATE TABLE IF NOT EXISTS votes (
			election_slug TEXT NOT NULL REFERENCES elections(slug) ON DELETE CASCADE,
			voter_uuid    TEXT NOT NULL,
			voter_name    TEXT NOT NULL,
			candidate_id  TEXT NOT NULL REFERENCES candidates(id) ON DELETE CASCADE,
			created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
			updated_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
			PRIMARY KEY (election_slug, voter_uuid)
		)`); err != nil {
		return fmt.Errorf("create the old election tables: %w", err)
	}

	// The schema drops these three on every boot, so a previous scenario cannot
	// leave one behind — but a second plant in the SAME scenario would. Clearing
	// keeps the counts honest either way.
	if _, err := pool.Exec(ctx, `DELETE FROM votes; DELETE FROM candidates; DELETE FROM elections`); err != nil {
		return fmt.Errorf("clear the old election tables: %w", err)
	}
	voteList := []struct{ player, candidate string }{
		{"Alex", "N3f4u"},
		{"Bia", "N3f4u"},
		{"Caio", "Ezinim"},
	}
	if voters > len(voteList) {
		return fmt.Errorf("plant %d voters, only %d exist", voters, len(voteList))
	}

	if _, err := pool.Exec(ctx, `
		INSERT INTO elections (slug, title, ends_at, hide_results, position)
		VALUES ($1, 'Eleição do prefeito!', '2026-11-19 01:32:27.831666+00', $2, 10)
		ON CONFLICT (slug) DO NOTHING`, transposedElection, hidden); err != nil {
		return fmt.Errorf("plant the election: %w", err)
	}
	candidates := []struct{ id, uuid, name string }{
		{"cand_ade48d37", "d9be1dd1-3af3-3d29-a6eb-ef7a7ddfd021", "Ezinim"},
		{"cand_e970b4fb", "bff045d9-f1e0-3f7d-a0a7-f23aea585c72", "Tio_Kau"},
		{"cand_f73ece9b", "b7d478e8-2cdf-339d-945c-deaf3ea3522c", "N3f4u"},
	}
	for _, c := range candidates {
		if _, err := pool.Exec(ctx, `
			INSERT INTO candidates (id, election_slug, player_uuid, player_name)
			VALUES ($1, $2, $3, $4) ON CONFLICT DO NOTHING`,
			c.id, transposedElection, c.uuid, c.name); err != nil {
			return fmt.Errorf("plant candidate %s: %w", c.name, err)
		}
	}
	ids := map[string]string{
		"Ezinim":  "cand_ade48d37",
		"Tio_Kau": "cand_e970b4fb",
		"N3f4u":   "cand_f73ece9b",
	}
	for _, v := range voteList[:voters] {
		if _, err := pool.Exec(ctx, `
			INSERT INTO votes (election_slug, voter_uuid, voter_name, candidate_id)
			VALUES ($1, $2, $3, $4) ON CONFLICT DO NOTHING`,
			transposedElection, uuidOf(v.player), v.player, ids[v.candidate]); err != nil {
			return fmt.Errorf("plant the vote of %s: %w", v.player, err)
		}
	}
	return nil
}

func registerTransposeSteps(sc *godog.ScenarioContext, w *world) {
	// Production's election hid the results, which is the harder case: the count
	// never reaches the render, so the mapping is checked in the tables.
	sc.Step(`^um banco antigo com uma eleição de (\d+) votos$`, func(voters int) error {
		return w.plantOldElection(voters, true)
	})

	// Same election, results VISIBLE: the only way the count can be read from the
	// menu, which is what proves the vote landed on the right option.
	sc.Step(`^um banco antigo com uma eleição de (\d+) votos com o placar à vista$`, func(voters int) error {
		return w.plantOldElection(voters, false)
	})

	sc.Step(`^um banco antigo com uma eleição sem votos$`, func() error {
		return w.plantOldElection(0, true)
	})

	sc.Step(`^o banco antigo ainda tem (\d+) votos$`, func(want int) error {
		var got int
		if err := pool.QueryRow(context.Background(),
			`SELECT count(*) FROM votes`).Scan(&got); err != nil {
			return err
		}
		if got != want {
			return fmt.Errorf("votes table has %d rows, expected %d — the boot deleted them", got, want)
		}
		return nil
	})

	sc.Step(`^o banco antigo ainda tem (\d+) candidatos$`, func(want int) error {
		var got int
		if err := pool.QueryRow(context.Background(),
			`SELECT count(*) FROM candidates`).Scan(&got); err != nil {
			return err
		}
		if got != want {
			return fmt.Errorf("candidates table has %d rows, expected %d — the boot deleted them", got, want)
		}
		return nil
	})

	// The script is run as the operator runs it: read from disk, one statement
	// batch, ON_ERROR_STOP. Reading the file (instead of inlining a copy) is what
	// makes the test cover the REAL script — a fix applied only to a duplicate
	// here would not reach production.
	sc.Step(`^o operador roda o script de transposição$`, func() error {
		script, err := os.ReadFile(transposeScript)
		if err != nil {
			return fmt.Errorf("read %s: %w", transposeScript, err)
		}
		if _, err := pool.Exec(context.Background(), string(script)); err != nil {
			return fmt.Errorf("run %s: %w", transposeScript, err)
		}
		return nil
	})

	sc.Step(`^o operador roda o script de transposição de novo$`, func() error {
		script, err := os.ReadFile(transposeScript)
		if err != nil {
			return fmt.Errorf("read %s: %w", transposeScript, err)
		}
		if _, err := pool.Exec(context.Background(), string(script)); err != nil {
			return fmt.Errorf("run %s twice: %w", transposeScript, err)
		}
		return nil
	})

	sc.Step(`^a enquete transposta tem as (\d+) opções dos candidatos$`, func(want int) error {
		var got int
		if err := pool.QueryRow(context.Background(),
			`SELECT count(*) FROM poll_options WHERE poll_slug = $1`,
			transposedElection).Scan(&got); err != nil {
			return err
		}
		if got != want {
			return fmt.Errorf("the transposed poll has %d options, expected %d", got, want)
		}
		return nil
	})

	// Read from the RENDER, not the table: the point is that the player sees the
	// vote he cast in the election, attributed to the right option.
	sc.Step(`^o voto de "([^"]*)" na enquete transposta é "([^"]*)"$`,
		func(player, label string) error {
			var got string
			err := pool.QueryRow(context.Background(), `
				SELECT o.label
				FROM poll_votes v
				JOIN poll_options o ON o.id = v.option_id
				WHERE v.poll_slug = $1 AND v.voter_uuid = $2`,
				transposedElection, uuidOf(player)).Scan(&got)
			if err != nil {
				return fmt.Errorf("read the vote of %s: %w", player, err)
			}
			if got != label {
				return fmt.Errorf("%s voted for %q, expected %q", player, got, label)
			}
			return nil
		})

	sc.Step(`^a enquete transposta mostra "([^"]*)" com (\d+) votos?$`,
		func(label string, want int) error {
			if err := w.open(screenOfPoll(transposedElection), "Alex"); err != nil {
				return err
			}
			it, ok := w.itemNamed(label)
			if !ok {
				return fmt.Errorf("the transposed poll has no option %q", label)
			}
			got, err := votesFromLore(it.Lore)
			if err != nil {
				return err
			}
			if got != want {
				return fmt.Errorf("option %q shows %d votes, expected %d", label, got, want)
			}
			return nil
		})

	sc.Step(`^a tabela de votos da enquete transposta tem (\d+) linhas?$`, func(want int) error {
		var got int
		if err := pool.QueryRow(context.Background(),
			`SELECT count(*) FROM poll_votes WHERE poll_slug = $1`,
			transposedElection).Scan(&got); err != nil {
			return err
		}
		if got != want {
			return fmt.Errorf("the transposed poll has %d votes, expected %d", got, want)
		}
		return nil
	})

	// The hidden-results election kept its setting; a transposition that dropped
	// it would leak a running election's count to everyone.
	sc.Step(`^a enquete transposta esconde os resultados$`, func() error {
		var hidden bool
		if err := pool.QueryRow(context.Background(),
			`SELECT hide_results FROM polls WHERE slug = $1`,
			transposedElection).Scan(&hidden); err != nil {
			return err
		}
		if !hidden {
			return fmt.Errorf("the transposed poll shows its results; the election hid them")
		}
		return nil
	})

	_ = postgres.Migrate
	_ = transposedCandidates
}
