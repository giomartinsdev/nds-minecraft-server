package tests

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/cucumber/godog"

	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/domain/guilds"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/shared/ui"
)

// registerGuildsSteps prepares the guild fixtures straight in the repository.
// The scenario talks about what the RENDER shows; the Given only places the
// rows a real player would have created through the menus.
func registerGuildsSteps(sc *godog.ScenarioContext, w *world) {
	sc.Step(`^the guild "([^"]*)" with the tag "([^"]*)" owned by "([^"]*)"$`,
		func(name, tag, owner string) error {
			_, err := w.guilds.Create(context.Background(), name, tag, uuidOf(owner), owner)
			return err
		})

	sc.Step(`^"([^"]*)" is a member of the guild "([^"]*)"$`, func(player, guildName string) error {
		g, err := w.guildNamed(guildName)
		if err != nil {
			return err
		}
		return w.guilds.AddMember(context.Background(), g.ID, uuidOf(player), player, "member")
	})

	sc.Step(`^"([^"]*)" is a co-leader of the guild "([^"]*)"$`, func(player, guildName string) error {
		g, err := w.guildNamed(guildName)
		if err != nil {
			return err
		}
		return w.guilds.AddMember(context.Background(), g.ID, uuidOf(player), player, "co_leader")
	})

	sc.Step(`^"([^"]*)" recorded (\d+) deaths on the scoreboard$`, func(player string, deaths int) error {
		return w.putStatsRow(player, 0, deaths, 0, 0, 0, 0, 0)
	})

	sc.Step(`^"([^"]*)" received the admin tag "([^"]*)"$`, func(player, tag string) error {
		return w.guilds.AddAdminTag(context.Background(), uuidOf(player), tag)
	})

	sc.Step(`^the player "([^"]*)" sends "([^"]*)" to the guild "([^"]*)"$`,
		func(player, text, tag string) error {
			return w.guildSay(player, text, tag)
		})

	sc.Step(`^the player "([^"]*)" sends a message of (\d+) letters to the guild "([^"]*)"$`,
		func(player string, size int, tag string) error {
			return w.guildSay(player, strings.Repeat("a", size), tag)
		})

	sc.Step(`^the open menu starts with "([^"]*)"$`, func(prefix string) error {
		if !strings.HasPrefix(w.render.Screen, prefix) {
			return fmt.Errorf("open menu %q does not start with %q", w.render.Screen, prefix)
		}
		return nil
	})

	// The guild invite picker reads the persistent player directory, not the
	// online roster: these players exist offline in `content.player_stats`.
	sc.Step(`^the players "([^"]*)" are known$`, func(list string) error {
		for _, name := range strings.Split(list, ",") {
			name = strings.TrimSpace(name)
			if name == "" {
				continue
			}
			if err := w.putStatsRow(name, 0, 0, 0, 0, 0, 0, 0); err != nil {
				return err
			}
		}
		return nil
	})

	sc.Step(`^there are (\d+) known players named "([^"]*)"$`, func(count int, prefix string) error {
		for i := 1; i <= count; i++ {
			name := fmt.Sprintf("%s%02d", prefix, i)
			uuid := fmt.Sprintf("00000000-0000-0000-0000-%012d", 9000+i)
			if _, err := pool.Exec(context.Background(), `
				INSERT INTO content.player_stats (player_uuid, player_name)
				VALUES ($1, $2)
				ON CONFLICT (player_uuid) DO UPDATE SET player_name = EXCLUDED.player_name`,
				uuid, name); err != nil {
				return err
			}
		}
		return nil
	})

	sc.Step(`^the player "([^"]*)" tries to click the key "([^"]*)" of the open menu$`,
		func(player, key string) error {
			return w.click(w.render.Screen, player, nil, key)
		})

	// The online roster the plugin sends on click. Without it, a head selector
	// would have nobody to draw — the GET does not carry the portrait.
	sc.Step(`^the players "([^"]*)" are online$`, func(list string) error {
		roster := make([]ui.HeartOwner, 0, 4)
		for _, name := range strings.Split(list, ",") {
			name = strings.TrimSpace(name)
			if name == "" {
				continue
			}
			roster = append(roster, ui.HeartOwner{UUID: uuidOf(name), Name: name})
		}
		w.hearts = ui.Hearts{Roster: roster}
		return nil
	})
}

// guildNamed is the fixture lookup. The SQL needs the id, and the scenario only
// knows the name it typed.
func (w *world) guildNamed(name string) (guilds.Guild, error) {
	all, err := w.guilds.ListAll(context.Background())
	if err != nil {
		return guilds.Guild{}, err
	}
	for _, g := range all {
		if strings.EqualFold(g.Name, name) {
			return g, nil
		}
	}
	return guilds.Guild{}, fmt.Errorf("no guild named %q", name)
}

// guildSay posts to the direct chat door used by `/nds guild <tag> <mensagem>`.
// It is NOT a click: the command runs with no screen open, and the player
// expects the line to leave the moment they press enter.
func (w *world) guildSay(player, text, tag string) error {
	raw, err := json.Marshal(map[string]any{
		"tag":    tag,
		"text":   text,
		"admin":  isAdmin(player),
		"player": map[string]string{"uuid": uuidOf(player), "name": player},
	})
	if err != nil {
		return err
	}
	req, err := http.NewRequest(http.MethodPost, w.server.URL+"/v1/guilds/say", bytes.NewReader(raw))
	if err != nil {
		return err
	}
	req.Header.Set("X-Api-Key", apiKey)
	req.Header.Set("Content-Type", "application/json")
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
			return fmt.Errorf("decode guild say: %w (body: %s)", err, w.body)
		}
	}
	return nil
}
