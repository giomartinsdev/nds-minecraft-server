package tests

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/cucumber/godog"

	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/postgres"
)

// registerGuildTagsSteps wires the ONLY guild read outside a menu: the tag map
// behind `%ndsguilds_tag%`. Everything else is a screen in `/nds`.
func registerGuildTagsSteps(sc *godog.ScenarioContext, w *world) {
	sc.Step(`^the plugin fetches the guild tags$`, func() error {
		return w.getGuildTags(false)
	})

	sc.Step(`^the plugin fetches the colored guild tags$`, func() error {
		return w.getGuildTags(true)
	})

	sc.Step(`^the guild tags include "([^"]*)" with "([^"]*)"$`, func(name, tag string) error {
		if got := w.guildTags[uuidOf(name)]; got != tag {
			return fmt.Errorf("tag of %s is %q, expected %q (map: %+v)", name, got, tag, w.guildTags)
		}
		return nil
	})

	sc.Step(`^the guild tags do not include "([^"]*)"$`, func(name string) error {
		if tag, ok := w.guildTags[uuidOf(name)]; ok {
			return fmt.Errorf("%s has tag %q, expected none", name, tag)
		}
		return nil
	})

	sc.Step(`^the guild tags do not mention "([^"]*)"$`, func(needle string) error {
		if strings.Contains(strings.ToLower(string(w.body)), strings.ToLower(needle)) {
			return fmt.Errorf("tags body mentions %q: %s", needle, w.body)
		}
		return nil
	})

	sc.Step(`^the autocomplete for "/nds guild" includes "([^"]*)"$`, func(tag string) error {
		for _, got := range w.guildTagList {
			if got == tag {
				return nil
			}
		}
		return fmt.Errorf("autocomplete does not include %q: %+v", tag, w.guildTagList)
	})

	sc.Step(`^the autocomplete for "/nds guild" does not include "([^"]*)"$`, func(tag string) error {
		for _, got := range w.guildTagList {
			if got == tag {
				return fmt.Errorf("autocomplete includes %q, expected it to be absent: %+v", tag, w.guildTagList)
			}
		}
		return nil
	})

	sc.Step(`^"([^"]*)" chose the tag "([^"]*)"$`, func(name, tag string) error {
		return w.guilds.SetTagChoice(context.Background(), uuidOf(name), tag)
	})

	// The LEGACY per-player color. The screen no longer writes it (the color is
	// the guild's, in `guild.registry.color`); the boot backfill is its only reader.
	sc.Step(`^"([^"]*)" painted the tag "([^"]*)"$`, func(name, color string) error {
		return w.guilds.SetTagColor(context.Background(), uuidOf(name), color)
	})

	sc.Step(`^the guild "([^"]*)" is painted with "([^"]*)"$`, func(guildName, color string) error {
		g, err := w.guildNamed(guildName)
		if err != nil {
			return err
		}
		return w.guilds.SetGuildTagColor(context.Background(), g.ID, color)
	})

	sc.Step(`^the guild "([^"]*)" has the color "([^"]*)"$`, func(guildName, color string) error {
		g, err := w.guildNamed(guildName)
		if err != nil {
			return err
		}
		if g.Color != color {
			return fmt.Errorf("guild %q has color %q, expected %q", guildName, g.Color, color)
		}
		return nil
	})

	// Re-applying the DDL is what production does on every boot, and the
	// backfill of `guild.registry.color` rides it. It is idempotent, so a scenario can
	// seed the legacy rows and see the migration happen for real.
	sc.Step(`^the database schema is applied again$`, func() error {
		return postgres.Schema(context.Background(), pool)
	})
}

// getGuildTags reads the map the plugin caches for `%ndsguilds_tag%`. `colored`
// asks for the palette version, the same `colors=1` the current plugin sends.
func (w *world) getGuildTags(colored bool) error {
	url := w.server.URL + "/v1/guilds/tags"
	if colored {
		url += "?colors=1"
	}
	req, err := http.NewRequest(http.MethodGet, url, nil)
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
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("tags status %d: %s", resp.StatusCode, w.body)
	}
	var answer struct {
		Tags      map[string]string `json:"tags"`
		GuildTags []string          `json:"guild_tags"`
	}
	if err := json.Unmarshal(w.body, &answer); err != nil {
		return fmt.Errorf("decode tags: %w (body: %s)", err, w.body)
	}
	w.guildTags = answer.Tags
	w.guildTagList = answer.GuildTags
	return nil
}
