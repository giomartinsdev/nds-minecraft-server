package tests

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/cucumber/godog"

	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/shared/ui"
)

// announcementList is the shape of GET /v1/announcements.
type announcementList struct {
	Items []struct {
		Slug string `json:"slug"`
		Line string `json:"line"`
	} `json:"items"`
}

// registerAnnounceSteps wires the END of a poll: the queue the plugin polls to
// broadcast the result and the "announced_at" that makes the broadcast happen
// once. The route is the plugin's, not a player's — a menu render cannot reach a
// player who is offline, and the announcement is for everyone.
func registerAnnounceSteps(sc *godog.ScenarioContext, w *world) {
	ctx := func() context.Context { return context.Background() }

	// A sale in the PAST. `created_at` is what the inbox derives its window
	// from, so backdating it is the only honest way to test a player who never
	// opened the inbox and has old news.
	sc.Step(`^the sale from "([^"]*)" to "([^"]*)" happened "(\d+)" days ago$`,
		func(seller, buyer string, days int) error {
			_, err := pool.Exec(ctx(), `
				INSERT INTO shop.sales (id, listing_id, seller_uuid, seller_name,
				                   buyer_uuid, buyer_name, material, item_name,
				                   item_data, qty, unit_price, total, created_at)
				VALUES ($1, 'listing_old', $2, $3, $4, $5, 'DIAMOND', 'DIAMOND',
				        '', 2, 50, 100, now() - make_interval(days => $6))`,
				"sale_old_"+seller+"_"+buyer, uuidOf(seller), seller,
				uuidOf(buyer), buyer, days)
			if err != nil {
				return fmt.Errorf("older sale: %w", err)
			}
			return nil
		})

	sc.Step(`^the plugin fetches the pending announcements$`, func() error {
		return w.getAnnouncements(true)
	})

	sc.Step(`^the plugin fetches the pending announcements without the key$`, func() error {
		return w.getAnnouncements(false)
	})

	sc.Step(`^the plugin marks the poll "([^"]*)" as announced$`, func(slug string) error {
		return w.markAnnounced(slug)
	})

	/* ---------------------------------------------------------- assertions */

	sc.Step(`^the announcement queue is empty$`, func() error {
		if n := len(w.announcements.Items); n != 0 {
			return fmt.Errorf("%d announcements, expected none: %+v", n, w.announcements.Items)
		}
		return nil
	})

	sc.Step(`^the announcement queue has (\d+) line$`, func(want int) error {
		if got := len(w.announcements.Items); got != want {
			return fmt.Errorf("%d announcements, expected %d: %+v", got, want, w.announcements.Items)
		}
		return nil
	})

	sc.Step(`^the announcement line mentions "([^"]*)"$`, func(needle string) error {
		return w.announcementsMention(needle, true)
	})

	sc.Step(`^the announcement line does not mention "([^"]*)"$`, func(needle string) error {
		return w.announcementsMention(needle, false)
	})
}

// getAnnouncements calls the route the plugin's poller uses. `keyed=false` omits
// the key: the queue is a broadcast to every player, so it must never be public.
func (w *world) getAnnouncements(keyed bool) error {
	req, err := http.NewRequest(http.MethodGet, w.server.URL+"/v1/announcements", nil)
	if err != nil {
		return err
	}
	if keyed {
		req.Header.Set("X-Api-Key", apiKey)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	w.status = resp.StatusCode
	w.body, err = io.ReadAll(resp.Body)
	if err != nil {
		return err
	}
	w.announcements = announcementList{}
	if resp.StatusCode == http.StatusOK {
		if err := json.Unmarshal(w.body, &w.announcements); err != nil {
			return fmt.Errorf("decode announcements: %w (body: %s)", err, w.body)
		}
	}
	return nil
}

// markAnnounced is the plugin saying "the line is out": the same poll must not be
// broadcast again after a restart.
func (w *world) markAnnounced(slug string) error {
	req, err := http.NewRequest(http.MethodPost,
		w.server.URL+"/v1/announcements/"+slug, nil)
	if err != nil {
		return err
	}
	req.Header.Set("X-Api-Key", apiKey)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	w.status = resp.StatusCode
	w.body, err = io.ReadAll(resp.Body)
	if err != nil {
		return err
	}
	w.result = ui.Result{}
	if resp.StatusCode == http.StatusOK {
		if err := json.Unmarshal(w.body, &w.result); err != nil {
			return fmt.Errorf("decode result: %w (body: %s)", err, w.body)
		}
	}
	return nil
}

func (w *world) announcementsMention(needle string, want bool) error {
	var hit string
	for _, item := range w.announcements.Items {
		if strings.Contains(stripColors(item.Line), needle) {
			hit = item.Line
			break
		}
	}
	switch {
	case want && hit == "":
		return fmt.Errorf("no announcement mentions %q: %+v", needle, w.announcements.Items)
	case !want && hit != "":
		return fmt.Errorf("announcement mentions %q: %q", needle, hit)
	}
	return nil
}
