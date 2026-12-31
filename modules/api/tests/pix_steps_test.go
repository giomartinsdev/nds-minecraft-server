package tests

import (
	"context"
	"fmt"
	"strings"

	"github.com/cucumber/godog"

	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/shared/ui"
)

// Pix is a wallet transfer: the money exists in Postgres, so
// unlike hearts the API does not move possession in the world — it moves the two
// rows in the same transaction. The only command it returns is the private notice
// to the recipient, because chat belongs to the plugin. The destination roster still
// comes from the hearts portrait the home already carries, because the plugin
// knows who is online.
//
// These steps prove three things a database double would hide: the debit and
// the credit are atomic, the amount is validated before any write, and the
// prompt id is the idempotency key for a repeated answer.

func registerPixSteps(sc *godog.ScenarioContext, w *world) {
	ctx := func() context.Context { return context.Background() }

	// The dev database was born with Pix on the home and the NDSCoin door in the
	// left column. This step returns the database to that state so the
	// migration scenario proves the seed moves both rows.
	sc.Step(`^a database with Pix on the home and the NDSCoin door in the left column$`, func() error {
		if _, err := pool.Exec(ctx(), `
			INSERT INTO content.screen_items (screen_id, slot, key, material, name, lore, amount, action)
			VALUES ('nds', 22, 'main.pix', 'GOLD_NUGGET', '&a&lPix', '[]'::jsonb, 1,
			        '{"type":"open","screen":"pix"}'::jsonb)
			ON CONFLICT (screen_id, slot) DO UPDATE
			SET key = EXCLUDED.key, material = EXCLUDED.material, name = EXCLUDED.name,
			    lore = EXCLUDED.lore, action = EXCLUDED.action`); err != nil {
			return fmt.Errorf("plant the home Pix: %w", err)
		}
		if _, err := pool.Exec(ctx(), `
			UPDATE content.screen_items SET slot = 20
			WHERE screen_id = 'ndscoin' AND key = 'ndscoin.pix'`); err != nil {
			return fmt.Errorf("move the NDSCoin Pix back: %w", err)
		}
		return nil
	})

	// Opening Pix is a click on the door inside NDSCoin, not a GET: it is the
	// click that carries the online roster (the same portrait the plugin sends on
	// `nds`).
	sc.Step(`^the player "([^"]*)" opens pix$`, func(player string) error {
		w.hearts = portraitOfAlex().payload()
		return w.clickHearts("ndscoin", player, "ndscoin.pix", nil)
	})

	// The REAL production path: the click that opens NDSCoin carries the portrait
	// (`nds` is the hearts screen), but the click on the Pix door leaves NDSCoin —
	// which does not draw hearts and therefore travels without a portrait. The API must
	// remember the last roster THAT player sent.
	sc.Step(`^the player "([^"]*)" opens pix through the menu without a portrait on the door$`,
		func(player string) error {
			w.hearts = portraitOfAlex().payload()
			if err := w.clickHearts("nds", player, "main.ndscoin", nil); err != nil {
				return err
			}
			w.hearts = ui.Hearts{}
			return w.clickHearts("ndscoin", player, "ndscoin.pix", nil)
		})

	sc.Step(`^the player "([^"]*)" opens pix with nobody online$`, func(player string) error {
		alone := portraitOfAlex()
		alone.roster = []ui.HeartOwner{{UUID: uuidOf(player), Name: player}}
		w.hearts = alone.payload()
		return w.clickHearts("ndscoin", player, "ndscoin.pix", nil)
	})

	sc.Step(`^the player "([^"]*)" opens pix with (\d+) players online$`,
		func(player string, n int) error {
			return w.openHearts("pix", player, portraitWithPlayers(n))
		})

	// Choosing a row from the list opens the amount prompt. The click carries the
	// portrait, as the plugin sends on every Pix screen.
	sc.Step(`^the player "([^"]*)" chooses "([^"]*)" in pix$`, func(player, name string) error {
		it, ok := w.itemNamed(name)
		if !ok {
			return fmt.Errorf("menu %q has no item %q", w.render.Screen, name)
		}
		return w.clickHearts(w.render.Screen, player, it.Key, nil)
	})

	// The raw key exists for the case the render does not draw: the player
	// themselves (the list excludes them) or a screen left open.
	sc.Step(`^the player "([^"]*)" clicks the key "([^"]*)" in pix$`, func(player, key string) error {
		return w.clickHearts(w.render.Screen, player, key, nil)
	})

	// List navigation: the "Próxima página" item carries the derived pager key,
	// and the click needs the portrait so the next page has a roster.
	sc.Step(`^the player "([^"]*)" clicks the item "([^"]*)" in pix$`, func(player, name string) error {
		it, ok := w.itemNamed(name)
		if !ok {
			return fmt.Errorf("menu %q has no item %q", w.render.Screen, name)
		}
		return w.clickHearts(w.render.Screen, player, it.Key, nil)
	})

	sc.Step(`^pix asks for the amount for "([^"]*)"$`, func(name string) error {
		if w.result.Prompt == nil {
			return fmt.Errorf("result without prompt: %s", w.body)
		}
		text := strings.ToLower(ui.StripColors(w.result.Prompt.Text))
		if !strings.Contains(text, strings.ToLower(name)) {
			return fmt.Errorf("prompt %q does not mention %q", w.result.Prompt.Text, name)
		}
		return nil
	})

	// The repeated answer uses the SAME prompt id: that is what a network
	// retry does. The first answer must have succeeded; the second proves that
	// the id alone prevents the second debit.
	sc.Step(`^the player "([^"]*)" answers the text "([^"]*)" twice$`,
		func(player, text string) error {
			if w.result.Prompt == nil {
				return fmt.Errorf("no prompt was asked before the answer")
			}
			id, screen := w.result.Prompt.ID, w.render.Screen
			if err := w.answer(screen, player, id, text); err != nil {
				return err
			}
			if !w.result.OK {
				return fmt.Errorf("first answer failed: %s", w.body)
			}
			return w.answer(screen, player, id, text)
		})

	// The screen portrait is from the instant it opened. The destination is already in
	// the prompt by UUID; losing the player from the roster cannot lose the money.
	sc.Step(`^the player "([^"]*)" leaves the server$`, func(string) error {
		return nil
	})

	sc.Step(`^the wallet of "([^"]*)" in the database has (\d+) coins$`,
		func(player string, want int) error {
			var got int64
			err := pool.QueryRow(ctx(),
				`SELECT balance FROM coins.wallets WHERE player_uuid = $1`, uuidOf(player)).Scan(&got)
			if err != nil {
				return fmt.Errorf("wallet of %q: %w", player, err)
			}
			if got != int64(want) {
				return fmt.Errorf("wallet of %q is %d, expected %d", player, got, want)
			}
			return nil
		})

	sc.Step(`^the database recorded (\d+) pix$`, func(want int) error {
		var got int
		if err := pool.QueryRow(ctx(), `SELECT count(*) FROM coins.pix_transfers`).Scan(&got); err != nil {
			return fmt.Errorf("count pix transfers: %w", err)
		}
		if got != want {
			return fmt.Errorf("%d pix transfers recorded, expected %d", got, want)
		}
		return nil
	})

	// The notice to the recipient travels as ONE console command (`!`), because the
	// API does not talk to the world: it only knows which line the plugin should run.
	// `execute as` on a selector by NAME reaches that player and nobody else, and
	// runs ZERO times (without error) when they left — a direct `tellraw` would print
	// "No player was found" to the console. Broadcast would tell the whole server
	// the Pix amount.
	sc.Step(`^the chat receives a private notice for "([^"]*)"$`, func(name string) error {
		command := w.result.Command
		prefix := "!execute as @a[name=" + name + "] run tellraw @s "
		if !strings.HasPrefix(command, prefix) {
			return fmt.Errorf("notice %q, expected a private %q", command, prefix)
		}
		if strings.Contains(command, "@a ") {
			return fmt.Errorf("notice %q looks like a broadcast, not a private message", command)
		}
		return nil
	})

	sc.Step(`^the notice mentions "([^"]*)"$`, func(text string) error {
		if !strings.Contains(w.result.Command, text) {
			return fmt.Errorf("notice %q does not mention %q", w.result.Command, text)
		}
		return nil
	})

	// The repeated answer was already paid: notifying again would make the recipient see
	// the same Pix twice.
	sc.Step(`^the chat does not receive a notice for "([^"]*)"$`, func(string) error {
		if w.result.Command != "" {
			return fmt.Errorf("repeated answer notified again: %q", w.result.Command)
		}
		return nil
	})
}
