package tests

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/cucumber/godog"

	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/domain/ndscoin"
)

// notification_steps covers the live feed the plugin drains every few
// seconds: the same derived events the inbox already knows, filtered by the
// player's per-kind switches, plus the admin notices and guild invites.
//
// The feed is a READ. Its "since" travels in the request (the plugin owns the
// cursor), so no scenario has to create a cursor row or advance a watermark —
// and rendering the inbox is still the only thing that marks news as read.
func registerNotificationSteps(sc *godog.ScenarioContext, w *world) {
	/* -------------------------------------------------------------- givens */

	sc.Step(`^the last notice of "([^"]*)" was "(\d+)" minutes? ago$`,
		func(player string, minutes int) error {
			w.notifSince[player] = time.Now().Add(-time.Duration(minutes) * time.Minute)
			return nil
		})

	sc.Step(`^a guild invite from "([^"]*)" to "([^"]*)"$`,
		func(guildName, player string) error {
			g, err := w.guildNamed(guildName)
			if err != nil {
				return err
			}
			return w.guilds.Invite(context.Background(), g.ID, player, "Caio")
		})

	// Both opening the NDSCoin screen and the plugin's online poll record the
	// day's baseline. This Given opens with zero stats so a later target shows
	// the whole progress since that instant.
	sc.Step(`^the missions of "([^"]*)" start counting now$`, func(player string) error {
		return w.openWithStats("ndscoin", player, stats{})
	})

	// The plugin's first poll of the day carries the mission portrait and
	// records the baseline at login/midnight, even if the player has not opened
	// the NDSCoin screen yet.
	sc.Step(`^the feed of "([^"]*)" carries the zeroed portrait$`, func(player string) error {
		w.notifStats[player] = stats{}
		return nil
	})

	// The plugin sends the mission portrait with every poll. This Given makes
	// the NEXT feed request carry numbers that reach one mission's target
	// without claiming it — exactly the instant the completion notice exists
	// for.
	sc.Step(`^the feed of "([^"]*)" carries mission (\d+) completed$`,
		func(player string, n int) error {
			mission, ok := missionAt(n)
			if !ok {
				return fmt.Errorf("there is no mission %d", n)
			}
			progress := stats{}
			switch mission.Metric {
			case ndscoin.MetricMobs:
				progress.mobsKilled = int(mission.Target)
			case ndscoin.MetricBlocks:
				progress.blocksMined = int(mission.Target)
			case ndscoin.MetricDistance:
				progress.distanceCm = int(mission.Target)
			case ndscoin.MetricPlay:
				progress.playSeconds = int(mission.Target)
			case ndscoin.MetricPlayers:
				progress.playersKilled = int(mission.Target)
			case ndscoin.MetricFish:
				progress.fishCaught = int(mission.Target)
			}
			w.notifStats[player] = progress
			w.lastMission = mission
			return nil
		})

	// The weekly board uses the same portrait; this lines up the one metric a
	// weekly mission measures so the next poll reaches its (larger) target.
	sc.Step(`^the feed of "([^"]*)" carries weekly mission (\d+) completed$`,
		func(player string, n int) error {
			mission, ok := weeklyMissionAt(n)
			if !ok {
				return fmt.Errorf("there is no weekly mission %d", n)
			}
			progress := stats{}
			switch mission.Metric {
			case ndscoin.MetricMobs:
				progress.mobsKilled = int(mission.Target)
			case ndscoin.MetricBlocks:
				progress.blocksMined = int(mission.Target)
			case ndscoin.MetricDistance:
				progress.distanceCm = int(mission.Target)
			case ndscoin.MetricPlay:
				progress.playSeconds = int(mission.Target)
			case ndscoin.MetricPlayers:
				progress.playersKilled = int(mission.Target)
			case ndscoin.MetricFish:
				progress.fishCaught = int(mission.Target)
			}
			w.notifStats[player] = progress
			w.lastMission = mission
			return nil
		})

	/* ------------------------------------------------------------- actions */

	// The admin flow a real admin performs: the door on `ndsa`, the screen, the
	// prompt in the anvil/chat, the typed line. The assertion then reads the
	// RESULT the plugin would draw, never the database.
	sc.Step(`^the admin "([^"]*)" sends the notice "([^"]*)" to everyone$`,
		func(admin, text string) error {
			return w.sendNotice(admin, "Avisar todos", text)
		})

	// The single-player notice carries the target in the prompt line: the anvil
	// has no second field, so "Bia: prêmio" is the wire the plugin would send.
	sc.Step(`^the admin "([^"]*)" sends the notice "([^"]*)" to "([^"]*)"$`,
		func(admin, text, target string) error {
			return w.sendNotice(admin, "Avisar jogador", target+": "+text)
		})

	/* ---------------------------------------------------------- assertions */

	sc.Step(`^the notification feed of "([^"]*)" has "(\d+)" events?$`,
		func(player string, want int) error {
			events, err := w.notificationEvents(player)
			if err != nil {
				return err
			}
			if len(events) != want {
				return fmt.Errorf("feed of %q has %d events, expected %d: %+v",
					player, len(events), want, events)
			}
			return nil
		})

	sc.Step(`^the notification feed of "([^"]*)" has an event of type "([^"]*)"$`,
		func(player, kind string) error {
			events, err := w.notificationEvents(player)
			if err != nil {
				return err
			}
			for _, event := range events {
				if event.Kind == kind {
					return nil
				}
			}
			return fmt.Errorf("feed of %q has no event %q: %+v", player, kind, events)
		})

	// The count of completed missions varies with the day's rotation: walking
	// the target of a 2 km mission also completes a 250 m one. The notice that
	// matters is the specific mission's own stable id.
	sc.Step(`^the notification feed of "([^"]*)" has an event for mission "(\d+)"$`,
		func(player string, n int) error {
			mission, ok := missionAt(n)
			if !ok {
				return fmt.Errorf("there is no mission %d", n)
			}
			// Automatic payment turns the mission into a claim in the same
			// poll; the inbox derives the event from that row with this stable
			// id, so the same mission cannot notify twice.
			wantID := "mission:" + ndscoin.Day(clock()) + ":" + mission.ID
			events, err := w.notificationEvents(player)
			if err != nil {
				return err
			}
			for _, event := range events {
				if event.ID == wantID {
					return nil
				}
			}
			return fmt.Errorf("feed of %q has no event %q: %+v", player, wantID, events)
		})

	sc.Step(`^the notification feed of "([^"]*)" does not have an event of type "([^"]*)"$`,
		func(player, kind string) error {
			events, err := w.notificationEvents(player)
			if err != nil {
				return err
			}
			for _, event := range events {
				if event.Kind == kind {
					return fmt.Errorf("feed of %q has event %q, expected absent: %+v",
						player, kind, event)
				}
			}
			return nil
		})

	sc.Step(`^the notification feed of "([^"]*)" has the notice "([^"]*)"$`,
		func(player, text string) error {
			events, err := w.notificationEvents(player)
			if err != nil {
				return err
			}
			for _, event := range events {
				if event.Kind == "notice" && strings.Contains(event.Detail, text) {
					return nil
				}
				if event.Kind == "notice" && strings.Contains(event.Title, text) {
					return nil
				}
			}
			return fmt.Errorf("feed of %q has no notice %q: %+v", player, text, events)
		})

	sc.Step(`^the notification feed of "([^"]*)" does not have the notice "([^"]*)"$`,
		func(player, text string) error {
			events, err := w.notificationEvents(player)
			if err != nil {
				return err
			}
			for _, event := range events {
				if event.Kind == "notice" &&
					(strings.Contains(event.Detail, text) || strings.Contains(event.Title, text)) {
					return fmt.Errorf("feed of %q has the notice %q, expected absent", player, text)
				}
			}
			return nil
		})

	// Guild chat is a feed event like the others, but the plugin
	// draws it in CHAT: the title brings the tag and the author, the detail brings the line.
	sc.Step(`^the notification feed of "([^"]*)" has the guild message "([^"]*)" from "([^"]*)"$`,
		func(player, text, author string) error {
			events, err := w.notificationEvents(player)
			if err != nil {
				return err
			}
			for _, event := range events {
				if event.Kind == "guild_chat" &&
					strings.Contains(event.Detail, text) &&
					strings.Contains(event.Title, author) {
					return nil
				}
			}
			return fmt.Errorf("feed of %q has no message %q from %q: %+v",
				player, text, author, events)
		})

	sc.Step(`^the guild event lore mentions "([^"]*)"$`, func(needle string) error {
		events, err := w.notificationEvents("Alex")
		if err != nil {
			return err
		}
		for _, event := range events {
			if event.Kind == "guild" && strings.Contains(event.Detail, needle) {
				return nil
			}
		}
		return fmt.Errorf("guild event does not mention %q: %+v", needle, events)
	})
}

// sendNotice drives the admin screens exactly like the plugin does: open the
// door, click the button, answer the prompt.
func (w *world) sendNotice(admin, button, text string) error {
	if err := w.open("admin_notices", admin); err != nil {
		return err
	}
	if w.status != http.StatusOK {
		return fmt.Errorf("open admin_notices: status %d (%s)", w.status, w.body)
	}
	item, ok := w.itemNamed(button)
	if !ok {
		return fmt.Errorf("admin_notices has no button %q", button)
	}
	if err := w.click(w.render.Screen, admin, nil, item.Key); err != nil {
		return err
	}
	// "Avisar jogador" opens the HEAD selector; the "Jogador: mensagem" text
	// remains on the "Digitar nome" button, which is the path for whoever is offline.
	if strings.HasPrefix(w.render.Screen, "notice_pick") {
		typed, ok := w.itemNamed("Digitar nome")
		if !ok {
			return fmt.Errorf("notice_pick has no button %q", "Digitar nome")
		}
		if err := w.click(w.render.Screen, admin, nil, typed.Key); err != nil {
			return err
		}
	}
	if w.result.Prompt == nil {
		return fmt.Errorf("click on %q did not ask for text: %s", button, w.body)
	}
	return w.answer(w.render.Screen, admin, w.result.Prompt.ID, text)
}

// notificationEvents reads POST /v1/notifications the way the plugin will: one
// batch with the player's uuid, name and the instant of the last notice shown.
// The default window is the inbox month: with no cursor the feed does not
// pretend the player never had news, it replays the same window the chest uses.
func (w *world) notificationEvents(player string) ([]notificationEvent, error) {
	since := time.Now().Add(-30 * 24 * time.Hour)
	if at, ok := w.notifSince[player]; ok {
		since = at
	}
	entry := map[string]any{
		"uuid":  uuidOf(player),
		"name":  player,
		"since": since.UTC().Format(time.RFC3339Nano),
	}
	if portrait, ok := w.notifStats[player]; ok {
		entry["mission"] = map[string]int{
			"play_seconds":   portrait.playSeconds,
			"mobs_killed":    portrait.mobsKilled,
			"blocks_mined":   portrait.blocksMined,
			"distance_cm":    portrait.distanceCm,
			"players_killed": portrait.playersKilled,
			"fish_caught":    portrait.fishCaught,
		}
	}
	payload := map[string]any{
		"players": []map[string]any{entry},
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequest(http.MethodPost, w.server.URL+"/v1/notifications",
		bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	req.Header.Set("X-Api-Key", apiKey)
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("notifications status %d: %s", resp.StatusCode, body)
	}
	var answer notificationFeedAnswer
	if err := json.Unmarshal(body, &answer); err != nil {
		return nil, fmt.Errorf("decode notifications: %w (%s)", err, body)
	}
	if len(answer.Feeds) != 1 {
		return nil, fmt.Errorf("notifications answer has %d feeds, expected 1: %s",
			len(answer.Feeds), body)
	}
	return answer.Feeds[0].Events, nil
}

type notificationFeedAnswer struct {
	Now   string             `json:"now"`
	Feeds []notificationFeed `json:"feeds"`
}

type notificationFeed struct {
	UUID   string              `json:"uuid"`
	Unread int                 `json:"unread"`
	Events []notificationEvent `json:"events"`
}

type notificationEvent struct {
	ID       string `json:"id"`
	Kind     string `json:"kind"`
	Title    string `json:"title"`
	Detail   string `json:"detail"`
	Material string `json:"material"`
}
