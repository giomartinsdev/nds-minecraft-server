package tests

import (
	"context"
	"fmt"
	"strings"

	"github.com/cucumber/godog"

	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/postgres"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/shared/ui"
)

// The grid feature states the ONE layout rule of the server: every screen is 54
// slots, the content is the middle band, and "Voltar" / "Fechar" sit at 51/53
// everywhere. These steps only READ the render, like the player does.
//
// They exist apart from `steps_test.go` because they are about GEOMETRY, not
// about what a click does: a scenario here fails when a screen silently shrinks
// back to 27 or when two items fight for one slot — the second item wins in the
// client and the first disappears with no error anywhere.
func registerGridSteps(sc *godog.ScenarioContext, w *world) {
	// The pre-banner seed put ARROW on every `.back` and BARRIER on every
	// `.close`, at the same slots and keys as today. This is what an old
	// database (dev's own) carries across restarts while `DO NOTHING` protects
	// the stale rows from every insert.
	sc.Step(`^an old database with Voltar of "([^"]*)" and Fechar of "([^"]*)" in the usual slots$`,
		func(back, close string) error {
			ctx := context.Background()
			if _, err := pool.Exec(ctx,
				`UPDATE content.screen_items SET material = $1 WHERE key LIKE '%.back'`, back); err != nil {
				return fmt.Errorf("age the back buttons: %w", err)
			}
			if _, err := pool.Exec(ctx,
				`UPDATE content.screen_items SET material = $1 WHERE key LIKE '%.close'`, close); err != nil {
				return fmt.Errorf("age the close buttons: %w", err)
			}
			return nil
		})

	sc.Step(`^the server starts and applies the seed again$`, func() error {
		if err := postgres.Migrate(context.Background(), pool); err != nil {
			return fmt.Errorf("re-apply the seed: %w", err)
		}
		return nil
	})

	// An old database may still have the Pets door in slot 41 pointing to
	// the album with shop (`pets`, without the @nds suffix). The seed rewrites the action
	// to management in /nds.
	sc.Step(`^an old database with the Pets door in slot 41$`, func() error {
		ctx := context.Background()
		if _, err := pool.Exec(ctx,
			`DELETE FROM content.screen_items WHERE screen_id = 'nds' AND key = 'main.pets'`); err != nil {
			return fmt.Errorf("clear the pets door: %w", err)
		}
		if _, err := pool.Exec(ctx, `
			INSERT INTO content.screen_items (screen_id, slot, key, material, name, lore, amount, action)
			VALUES ('nds', 41, 'main.pets', 'BONE', '&a&lPets', '[]'::jsonb, 1,
			        '{"type":"open","screen":"pets"}'::jsonb)`); err != nil {
			return fmt.Errorf("plant the pets door: %w", err)
		}
		return nil
	})

	// The OLD home: nine doors alternating empty columns (20,22,24,26 on top;
	// 36,38,40,42,44 below). The new seed must move the eight that remain and
	// delete "Minha loja".
	sc.Step(`^an old database with the spread-out home and the shortcut "([^"]*)"$`, func(shopLabel string) error {
		ctx := context.Background()
		if _, err := pool.Exec(ctx,
			`DELETE FROM content.screen_items WHERE screen_id = 'nds' AND key IN (
			     'main.profile', 'main.ranks', 'main.hearts', 'main.professions',
			     'main.polls', 'main.shop', 'main.storage', 'main.inbox', 'main.notifications', 'shop.mine',
			     'main.pix', 'main.guilds', 'main.voice', 'main.ndscoin', 'main.pets')`); err != nil {
			return fmt.Errorf("clear the new home: %w", err)
		}
		if _, err := pool.Exec(ctx, `
			INSERT INTO content.screen_items (screen_id, slot, key, material, name, lore, amount, action)
			VALUES ('nds', 20, 'main.profile', 'PLAYER_HEAD', '&f&lMeu Perfil', '[]'::jsonb, 1, '{"type":"noop"}'::jsonb),
			       ('nds', 22, 'main.ranks', 'GOLD_BLOCK', '&6&lPlacar', '[]'::jsonb, 1, '{"type":"noop"}'::jsonb),
			       ('nds', 24, 'main.hearts', 'HEART_OF_THE_SEA', '&d&lCorações', '[]'::jsonb, 1, '{"type":"noop"}'::jsonb),
			       ('nds', 26, 'main.professions', 'IRON_PICKAXE', '&b&lProfissões', '[]'::jsonb, 1, '{"type":"noop"}'::jsonb),
			       ('nds', 36, 'shop.mine', 'CHEST', $1, '[]'::jsonb, 1, '{"type":"noop"}'::jsonb),
			       ('nds', 38, 'main.polls', 'EMERALD', '&a&lEnquetes', '[]'::jsonb, 1, '{"type":"noop"}'::jsonb),
			       ('nds', 40, 'main.shop', 'CHEST', '&6&lLoja', '[]'::jsonb, 1, '{"type":"noop"}'::jsonb),
			       ('nds', 42, 'main.storage', 'ENDER_CHEST', '&d&lBaú Virtual', '[]'::jsonb, 1, '{"type":"noop"}'::jsonb),
			       ('nds', 44, 'main.inbox', 'BELL', '&e&lCaixa de entrada', '[]'::jsonb, 1, '{"type":"noop"}'::jsonb)`,
			shopLabel); err != nil {
			return fmt.Errorf("plant the old home: %w", err)
		}
		return nil
	})

	// The same ageing for the profile: the eight cards on the PREVIOUS band and
	// the generic `glass` on the two slots the new band moves cards INTO.
	sc.Step(`^an old database with the profile one column to the left$`, func() error {
		ctx := context.Background()
		if _, err := pool.Exec(ctx,
			`DELETE FROM content.screen_items WHERE screen_id = 'profile' AND slot BETWEEN 9 AND 44`); err != nil {
			return fmt.Errorf("clear the profile band: %w", err)
		}
		if _, err := pool.Exec(ctx, `
			INSERT INTO content.screen_items (screen_id, slot, key, material, name, lore, amount, action)
			VALUES ('profile', 12, 'profile.playtime', 'CLOCK', '&e&lTempo jogado', '[]'::jsonb, 1, '{"type":"noop"}'::jsonb),
			       ('profile', 13, 'profile.mobs', 'IRON_SWORD', '&c&lMobs mortos', '[]'::jsonb, 1, '{"type":"noop"}'::jsonb),
			       ('profile', 14, 'profile.blocks', 'DIAMOND_PICKAXE', '&b&lBlocos minerados', '[]'::jsonb, 1, '{"type":"noop"}'::jsonb),
			       ('profile', 15, 'profile.items', 'BRICKS', '&6&lItens usados', '[]'::jsonb, 1, '{"type":"noop"}'::jsonb),
			       ('profile', 21, 'profile.deaths', 'SKELETON_SKULL', '&4&lMortes', '[]'::jsonb, 1, '{"type":"noop"}'::jsonb),
			       ('profile', 22, 'profile.distance', 'LEATHER_BOOTS', '&a&lDistância andada', '[]'::jsonb, 1, '{"type":"noop"}'::jsonb),
			       ('profile', 23, 'profile.pvp', 'NETHERITE_SWORD', '&d&lJogadores mortos', '[]'::jsonb, 1, '{"type":"noop"}'::jsonb),
			       ('profile', 24, 'profile.ledger', 'BOOK', '&6&lExtrato', '[]'::jsonb, 1, '{"type":"noop"}'::jsonb)`); err != nil {
			return fmt.Errorf("plant the old profile row: %w", err)
		}
		if err := plantOldGlass(ctx, "profile", 11, 20); err != nil {
			return err
		}
		return nil
	})

	// The band shrank from nine columns to seven, so the profile's eight cards
	// moved from 10..17 to 12..15 + 21..24. A database that ran the OLD seed has
	// hand-written filler glass exactly on 21..24 — and `ON CONFLICT DO NOTHING`
	// means the new rows are skipped and the cards vanish behind glass. This is
	// the shape of the real dev database, and the reason the seed now drops every
	// `%.filler.%` row before redrawing.
	sc.Step(`^an old database with the nine-column band in the profile$`, func() error {
		ctx := context.Background()
		// The OLD seed's geometry, exactly: the eight cards in 10..17 and
		// hand-written glass everywhere else in the band.
		if _, err := pool.Exec(ctx,
			`DELETE FROM content.screen_items WHERE screen_id = 'profile' AND slot BETWEEN 9 AND 44`); err != nil {
			return fmt.Errorf("clear the profile band: %w", err)
		}
		if _, err := pool.Exec(ctx, `
			INSERT INTO content.screen_items (screen_id, slot, key, material, name, lore, amount, action)
			SELECT 'profile', slot, 'profile.' || key, 'PAPER', '&f&l' || key, '[]'::jsonb, 1,
			       '{"type":"noop"}'::jsonb
			FROM (VALUES (10, 'playtime'), (11, 'mobs'), (12, 'blocks'), (13, 'items'),
			             (14, 'deaths'), (15, 'distance'), (16, 'pvp'), (17, 'ledger')) AS v(slot, key)`); err != nil {
			return fmt.Errorf("draw the old nine-column cards: %w", err)
		}
		if _, err := pool.Exec(ctx, `
			INSERT INTO content.screen_items (screen_id, slot, key, material, name, lore, amount, action)
			SELECT 'profile', s, 'profile.filler.' || s, 'GRAY_STAINED_GLASS_PANE', ' ', '[]'::jsonb, 1,
			       '{"type":"noop"}'::jsonb
			FROM generate_series(9, 44) AS s
			WHERE s NOT BETWEEN 10 AND 17`); err != nil {
			return fmt.Errorf("draw the old glass: %w", err)
		}
		return nil
	})

	// The `notifications` and `admin_notices` screens are born AFTER the generic
	// glass fill: in a new database there is never glass underneath them, but in a
	// database seeded by an earlier generation there is — the glass occupied the still
	// free slots and the `ON CONFLICT DO NOTHING` on the fixed rows discarded them. This
	// step plants exactly that: the whole glass grid, with no real row.
	sc.Step(`^an old database with only the notifications glass$`, func() error {
		ctx := context.Background()
		for _, screen := range []string{"notifications", "admin_notices"} {
			if _, err := pool.Exec(ctx,
				`DELETE FROM content.screen_items WHERE screen_id = $1`, screen); err != nil {
				return fmt.Errorf("clear %s: %w", screen, err)
			}
			if _, err := pool.Exec(ctx, `
				INSERT INTO content.screen_items (screen_id, slot, key, material, name, lore, amount, action)
				SELECT $1::text, s, $1::text || '.glass.' || s, 'GRAY_STAINED_GLASS_PANE', ' ', '[]'::jsonb, 1,
				       '{"type":"noop"}'::jsonb
				FROM generate_series(0, 53) AS s`, screen); err != nil {
				return fmt.Errorf("plant the glass of %s: %w", screen, err)
			}
		}
		return nil
	})

	sc.Step(`^the slot (\d+) does not have "([^"]*)"$`, func(slot int, name string) error {
		it, ok := w.item(slot)
		if !ok {
			return nil
		}
		if strings.EqualFold(strings.TrimSpace(ui.StripColors(it.Name)), strings.TrimSpace(ui.StripColors(name))) {
			return fmt.Errorf("slot %d still holds %q", slot, name)
		}
		return nil
	})

	// The filler is the visual "nothing here": grey glass. A step that asserts
	// glass proves the seed drew it, and that a derived control did NOT erase it
	// when it had nothing to say (a pager arrow out of range, a button that does
	// not apply).
	sc.Step(`^the item in slot (\d+) is not glass$`, func(slot int) error {
		it, ok := w.item(slot)
		if !ok {
			return fmt.Errorf("slot %d is empty, expected glass", slot)
		}
		if it.Material == "GRAY_STAINED_GLASS_PANE" {
			return fmt.Errorf("slot %d is glass, expected a real item", slot)
		}
		return nil
	})

	sc.Step(`^the item in slot (\d+) uses a control banner$`, func(slot int) error {
		it, ok := w.item(slot)
		if !ok {
			return fmt.Errorf("slot %d is empty, expected a control banner", slot)
		}
		if !strings.HasSuffix(it.Material, "_BANNER") {
			return fmt.Errorf("slot %d uses %q, expected a banner", slot, it.Material)
		}
		return nil
	})

	sc.Step(`^the item in slot (\d+) has the patterns "([^"]*)"$`, func(slot int, want string) error {
		it, ok := w.item(slot)
		if !ok {
			return fmt.Errorf("slot %d is empty", slot)
		}
		return assertBannerPatterns(it, want)
	})

	sc.Step(`^the item named "([^"]*)" has the patterns "([^"]*)"$`, func(name, want string) error {
		it, ok := w.itemNamed(name)
		if !ok {
			return fmt.Errorf("item %q not found", name)
		}
		return assertBannerPatterns(it, want)
	})

	sc.Step(`^the item named "([^"]*)" has empty patterns$`, func(name string) error {
		it, ok := w.itemNamed(name)
		if !ok {
			return fmt.Errorf("item %q not found", name)
		}
		if len(it.BannerPatterns) != 0 {
			return fmt.Errorf("item %q has %d banner patterns, expected none", name, len(it.BannerPatterns))
		}
		return nil
	})

	sc.Step(`^the open menu has an item named "([^"]*)"$`, func(name string) error {
		if _, ok := w.itemNamed(name); !ok {
			return fmt.Errorf("item %q not found", name)
		}
		return nil
	})

	sc.Step(`^the item in slot (\d+) is glass$`, func(slot int) error {
		it, ok := w.item(slot)
		if !ok {
			return fmt.Errorf("slot %d is empty, expected glass", slot)
		}
		if it.Material != "GRAY_STAINED_GLASS_PANE" {
			return fmt.Errorf("slot %d is %q, expected glass", slot, it.Material)
		}
		return nil
	})

	// A list breathes: one glass cell at EACH edge of the row, the items spread
	// between them. This is the step that would have caught the block sitting
	// half a column to the right (three glass on the left, two on the right) —
	// every other check (count, order, no duplicate slot) passes with the whole
	// block shifted.
	sc.Step(`^row (\d+) of the list is centered$`, func(row int) error {
		glass := "GRAY_STAINED_GLASS_PANE"
		first, last := -1, -1
		// Line 1 is the first content row of a 54-slot chest (slots 9..17).
		start := 9 + (row-1)*9
		for _, it := range w.render.Items {
			if it.Slot < start || it.Slot >= start+9 || it.Material == glass {
				continue
			}
			col := it.Slot - start
			if first == -1 || col < first {
				first = col
			}
			if col > last {
				last = col
			}
		}
		if first == -1 {
			return fmt.Errorf("row %d has no items to centre", row)
		}
		// One free cell at each end, and the SAME number of them: any asymmetry is
		// the block leaning to one side. A single item is on the middle column.
		if first != 8-last {
			return fmt.Errorf("row %d is not centred: %d glass on the left, %d on the right (cols %d..%d)",
				row, first, 8-last, first, last)
		}
		return nil
	})

	// List counts read the click KEYS, not the names: a vote topic and a Forbes
	// row could share a name, but their keys cannot. One count per kind of list:
	sc.Step(`^the open menu has "(\d+)" polls$`, func(want int) error {
		// The list screen draws its rows as `poll.item.<slug>`; the admin polls
		// panel draws the same polls as `admin_polls.item.<slug>`. The count
		// reads BOTH, so one step serves the two screens.
		return w.countKeysAny(want, "poll.item.", "admin_polls.item.")
	})
	sc.Step(`^the open menu has "(\d+)" wallets$`, func(want int) error {
		return w.countKeys("forbes.", want)
	})
	sc.Step(`^the open menu has "(\d+)" shops$`, func(want int) error {
		return w.countKeys("shop.seller.", want)
	})
	sc.Step(`^the open menu has "(\d+)" groups$`, func(want int) error {
		return w.countKeys("shop.group.", want)
	})
	sc.Step(`^the open menu has "(\d+)" group$`, func(want int) error {
		return w.countKeys("shop.group.", want)
	})
	sc.Step(`^the open menu has "(\d+)" listings$`, func(want int) error {
		return w.countKeys("shop.item.", want)
	})

	sc.Step(`^the item in slot (\d+) is "([^"]*)"$`, func(slot int, name string) error {
		it, ok := w.item(slot)
		if !ok {
			return fmt.Errorf("slot %d is empty, expected %q", slot, name)
		}
		got := strings.TrimSpace(ui.StripColors(it.Name))
		want := strings.TrimSpace(ui.StripColors(name))
		if !strings.EqualFold(got, want) {
			return fmt.Errorf("slot %d is %q, expected %q", slot, got, want)
		}
		return nil
	})

	sc.Step(`^the slot (\d+) is empty$`, func(slot int) error {
		if it, ok := w.item(slot); ok {
			return fmt.Errorf("slot %d has %q, expected an empty slot", slot, ui.StripColors(it.Name))
		}
		return nil
	})

	sc.Step(`^the home does not have "Voltar", because there is nowhere to go back to$`, func() error {
		if _, ok := w.itemNamed("Voltar"); ok {
			return fmt.Errorf("main has a Back button; there is nowhere to go back to")
		}
		return nil
	})

}

// plantOldGlass writes the generic-fill glass the PREVIOUS seed generation left
// behind: key `glass`, not `filler`. The top cleanup must drop both.
func plantOldGlass(ctx context.Context, screen string, slots ...int) error {
	for _, slot := range slots {
		if _, err := pool.Exec(ctx, `
			INSERT INTO content.screen_items (screen_id, slot, key, material, name, lore, amount, action)
			VALUES ($1::text, $2::int, $1::text || '.glass.' || $2::text, 'GRAY_STAINED_GLASS_PANE', ' ', '[]'::jsonb, 1,
			        '{"type":"noop"}'::jsonb)`, screen, slot); err != nil {
			return fmt.Errorf("plant the old glass at %s/%d: %w", screen, slot, err)
		}
	}
	return nil
}

func assertBannerPatterns(item ui.Item, want string) error {
	parts := strings.Split(want, ",")
	if want == "" {
		parts = nil
	}
	if len(item.BannerPatterns) != len(parts) {
		return fmt.Errorf("item %q has %d banner patterns, expected %d", item.Name, len(item.BannerPatterns), len(parts))
	}
	for i, part := range parts {
		pair := strings.SplitN(part, ":", 2)
		if len(pair) != 2 {
			return fmt.Errorf("invalid expected pattern %q", part)
		}
		if item.BannerPatterns[i].Pattern != pair[0] || item.BannerPatterns[i].Color != pair[1] {
			return fmt.Errorf("pattern %d is %q:%q, expected %q", i,
				item.BannerPatterns[i].Pattern, item.BannerPatterns[i].Color, part)
		}
	}
	return nil
}

// countKeysAny is `countKeys` for a screen whose rows may come from more than
// one derived prefix (the poll list and the admin panel draw the same rows under
// different keys).
func (w *world) countKeysAny(want int, prefixes ...string) error {
	got := 0
	for _, it := range w.render.Items {
		if it.Slot < 9 || it.Slot > 44 {
			continue
		}
		if strings.Contains(it.Key, ".glass.") || strings.Contains(it.Key, ".filler.") {
			continue
		}
		for _, prefix := range prefixes {
			if strings.HasPrefix(it.Key, prefix) {
				got++
				break
			}
		}
	}
	if got != want {
		return fmt.Errorf("menu %q shows %d items with prefixes %v, expected %d", w.render.Screen, got, prefixes, want)
	}
	return nil
}
