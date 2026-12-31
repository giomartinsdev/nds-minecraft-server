package tests

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/cucumber/godog"
)

// The poll-admin steps change state the other scenarios read (deadline,
// suspense). They speak in "1 day"/"already ended" and the database receives a
// timestamp — just like the player, who reads "Encerra em 02/01/2026 23:00" and
// not an RFC3339.

func registerAdminSteps(sc *godog.ScenarioContext, w *world) {
	sc.Step(`^the poll "([^"]*)" ends in (\d+) hours?$`, func(slug string, hours int) error {
		t := w.now().Add(time.Duration(hours) * time.Hour)
		return w.polls.SetEndsAt(context.Background(), slug, &t)
	})

	sc.Step(`^the poll "([^"]*)" has already ended$`, func(slug string) error {
		t := w.now().Add(-time.Minute)
		return w.polls.SetEndsAt(context.Background(), slug, &t)
	})

	sc.Step(`^the poll "([^"]*)" has its results hidden$`, func(slug string) error {
		return w.polls.SetHideResults(context.Background(), slug, true)
	})

	// A poll straight in the database. The creator is the FIXED uuid of the
	// given name — `uuidOf` hashes by name length, and two different test names
	// of the same length would collide as owners.
	sc.Step(`^a poll "([^"]*)" called "([^"]*)"$`, func(slug, title string) error {
		ctx := context.Background()
		_, err := pool.Exec(ctx, `
			INSERT INTO content.polls (slug, title, owner_uuid, owner_name, position)
			VALUES ($1, $2, $3, $4, COALESCE((SELECT max(position) + 10 FROM content.polls), 10))
			ON CONFLICT (slug) DO NOTHING`, slug, title, uuidAlex, "Alex")
		if err != nil {
			return fmt.Errorf("create poll %q: %w", slug, err)
		}
		return nil
	})

	// The creation prompt asks for the name in chat. The scenario clicks "Nova
	// enquete", the API returns `prompt`, and the typed name becomes the title.
	// This step does both halves so the scenario stays readable.
	sc.Step(`^the admin "([^"]*)" creates the poll "([^"]*)"$`, func(player, title string) error {
		if err := w.open("admin", player); err != nil {
			return err
		}
		if w.status != 200 {
			return fmt.Errorf("open admin hub: status %d (%s)", w.status, w.body)
		}
		// The hub is one menu of buttons now: the create prompt lives behind
		// the Enquetes module, so the navigation goes through it like a player
		// would.
		hub, ok := w.itemNamed("Enquetes")
		if !ok {
			return fmt.Errorf("admin hub has no 'Enquetes' button")
		}
		if err := w.click(w.render.Screen, player, nil, hub.Key); err != nil {
			return err
		}
		it, ok := w.itemNamed("Nova enquete")
		if !ok {
			return fmt.Errorf("admin polls panel has no 'Nova enquete' item")
		}
		if err := w.click(w.render.Screen, player, nil, it.Key); err != nil {
			return err
		}
		if w.result.Prompt == nil {
			return fmt.Errorf("click on 'Nova enquete' did not ask for text: %s", w.body)
		}
		return w.answer(w.render.Screen, player, w.result.Prompt.ID, title)
	})

	// The bulk creation goes through the repository, not the menu: the scenario
	// is about PAGINATION, and clicking the panel 40 times tests the prompt, not
	// the pager. One poll per call, explicit uuids so the owners never collide
	// (`uuidOf` hashes by name length).
	sc.Step(`^the admin "([^"]*)" creates "(\d+)" polls$`, func(_ string, want int) error {
		ctx := context.Background()
		for i := 0; i < want; i++ {
			title := fmt.Sprintf("enquete %02d", i+1)
			owner := fmt.Sprintf("00000000-0000-0000-0000-%012d", i+1)
			if _, err := w.polls.Create(ctx, title, owner, fmt.Sprintf("dono%02d", i+1)); err != nil {
				return err
			}
		}
		return nil
	})

	sc.Step(`^the poll list has (\d+) polls?$`, func(want int) error {
		var got int
		if err := pool.QueryRow(context.Background(), `SELECT count(*) FROM content.polls`).Scan(&got); err != nil {
			return err
		}
		if got != want {
			return fmt.Errorf("%d polls in the database, expected %d", got, want)
		}
		return nil
	})

	sc.Step(`^the deadline of the poll "([^"]*)" is not defined$`, func(slug string) error {
		var ends *time.Time
		if err := pool.QueryRow(context.Background(),
			`SELECT ends_at FROM content.polls WHERE slug = $1`, slug).Scan(&ends); err != nil {
			return err
		}
		if ends != nil {
			return fmt.Errorf("poll %q has deadline %s, expected none", slug, ends)
		}
		return nil
	})

	sc.Step(`^the deadline of the poll "([^"]*)" ends after (\d+) hours?$`, func(slug string, hours int) error {
		var ends *time.Time
		if err := pool.QueryRow(context.Background(),
			`SELECT ends_at FROM content.polls WHERE slug = $1`, slug).Scan(&ends); err != nil {
			return err
		}
		if ends == nil {
			return fmt.Errorf("poll %q has no deadline, expected one past +%dh", slug, hours)
		}
		if !ends.After(w.now().Add(time.Duration(hours) * time.Hour)) {
			return fmt.Errorf("poll %q ends at %s, expected after +%dh", slug, ends, hours)
		}
		return nil
	})

	sc.Step(`^the result of the poll "([^"]*)" is hidden in the database$`, func(slug string) error {
		var hide bool
		if err := pool.QueryRow(context.Background(),
			`SELECT hide_results FROM content.polls WHERE slug = $1`, slug).Scan(&hide); err != nil {
			return err
		}
		if !hide {
			return fmt.Errorf("poll %q does not have hide_results on", slug)
		}
		return nil
	})

	sc.Step(`^the result of the poll "([^"]*)" is visible in the database$`, func(slug string) error {
		var hide bool
		if err := pool.QueryRow(context.Background(),
			`SELECT hide_results FROM content.polls WHERE slug = $1`, slug).Scan(&hide); err != nil {
			return err
		}
		if hide {
			return fmt.Errorf("poll %q still has hide_results on", slug)
		}
		return nil
	})

	sc.Step(`^the item "([^"]*)" is glowing$`, func(name string) error {
		it, ok := w.itemNamed(name)
		if !ok {
			return fmt.Errorf("menu %q has no item %q", w.render.Screen, name)
		}
		if !it.Glow {
			return fmt.Errorf("item %q is not glowing", name)
		}
		return nil
	})

	// An admin called by name: the scenario says "PedroDkk" and the world knows he
	// is an admin (see `adminNames`).
	sc.Step(`^the admin "([^"]*)" opens the menu "([^"]*)"$`, func(player, screen string) error {
		if !isAdmin(player) {
			return fmt.Errorf("%q is not in the test admin list", player)
		}
		return w.open(screen, player)
	})

	// A click by the item's NAME, resolved against the screen currently open.
	// It lives here (and not in a module's steps) because the poll panel uses
	// it: the delete button is drawn only for the owner, and the admin counts.
	sc.Step(`^the admin "([^"]*)" clicks the item "([^"]*)"$`, func(player, name string) error {
		if !isAdmin(player) {
			return fmt.Errorf("%q is not in the test admin list", player)
		}
		it, ok := w.itemNamed(name)
		if !ok {
			return fmt.Errorf("menu %q has no item %q", w.render.Screen, name)
		}
		return w.click(w.render.Screen, player, nil, it.Key)
	})

	// Ensures the list reflects the database (not a Go fixture). The admin
	// polls panel draws the rows as `admin_polls.item.`, the poll list as
	// `poll.item.`.
	sc.Step(`^the poll list has one item per poll in the database$`, func() error {
		var n int
		if err := pool.QueryRow(context.Background(), `SELECT count(*) FROM content.polls`).Scan(&n); err != nil {
			return err
		}
		got := 0
		for _, it := range w.render.Items {
			if strings.HasPrefix(it.Key, "poll.item.") || strings.HasPrefix(it.Key, "admin_polls.item.") {
				got++
			}
		}
		if got != n {
			return fmt.Errorf("%d poll items in the menu, %d in the database", got, n)
		}
		return nil
	})
}
