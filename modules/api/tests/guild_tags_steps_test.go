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
	sc.Step(`^o plugin busca as tags de guilda$`, func() error {
		return w.getGuildTags(false)
	})

	sc.Step(`^o plugin busca as tags de guilda coloridas$`, func() error {
		return w.getGuildTags(true)
	})

	sc.Step(`^as tags de guilda trazem "([^"]*)" com "([^"]*)"$`, func(name, tag string) error {
		if got := w.guildTags[uuidOf(name)]; got != tag {
			return fmt.Errorf("tag of %s is %q, expected %q (map: %+v)", name, got, tag, w.guildTags)
		}
		return nil
	})

	sc.Step(`^as tags de guilda não trazem "([^"]*)"$`, func(name string) error {
		if tag, ok := w.guildTags[uuidOf(name)]; ok {
			return fmt.Errorf("%s has tag %q, expected none", name, tag)
		}
		return nil
	})

	sc.Step(`^as tags de guilda não mencionam "([^"]*)"$`, func(needle string) error {
		if strings.Contains(strings.ToLower(string(w.body)), strings.ToLower(needle)) {
			return fmt.Errorf("tags body mentions %q: %s", needle, w.body)
		}
		return nil
	})

	sc.Step(`^o autocompletar de "/guild" traz "([^"]*)"$`, func(tag string) error {
		for _, got := range w.guildTagList {
			if got == tag {
				return nil
			}
		}
		return fmt.Errorf("autocompletar não traz %q: %+v", tag, w.guildTagList)
	})

	sc.Step(`^o autocompletar de "/guild" não traz "([^"]*)"$`, func(tag string) error {
		for _, got := range w.guildTagList {
			if got == tag {
				return fmt.Errorf("autocompletar traz %q, esperado ausente: %+v", tag, w.guildTagList)
			}
		}
		return nil
	})

	sc.Step(`^"([^"]*)" escolheu a tag "([^"]*)"$`, func(name, tag string) error {
		return w.guilds.SetTagChoice(context.Background(), uuidOf(name), tag)
	})

	// The LEGACY per-player color. The screen no longer writes it (the color is
	// the guild's, in `guilds.color`); the boot backfill is its only reader.
	sc.Step(`^"([^"]*)" pintou a tag de "([^"]*)"$`, func(name, color string) error {
		return w.guilds.SetTagColor(context.Background(), uuidOf(name), color)
	})

	sc.Step(`^a guilda "([^"]*)" é pintada de "([^"]*)"$`, func(guildName, color string) error {
		g, err := w.guildNamed(guildName)
		if err != nil {
			return err
		}
		return w.guilds.SetGuildTagColor(context.Background(), g.ID, color)
	})

	sc.Step(`^a guilda "([^"]*)" tem a cor "([^"]*)"$`, func(guildName, color string) error {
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
	// backfill of `guilds.color` rides it. It is idempotent, so a scenario can
	// seed the legacy rows and see the migration happen for real.
	sc.Step(`^o schema do banco é aplicado de novo$`, func() error {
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
