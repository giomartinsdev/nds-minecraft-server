package tests

import (
	"context"
	"fmt"
	"strings"

	"github.com/cucumber/godog"

	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/domain/guilds"
)

// registerGuildsSteps prepares the guild fixtures straight in the repository.
// The scenario talks about what the RENDER shows; the Given only places the
// rows a real player would have created through the menus.
func registerGuildsSteps(sc *godog.ScenarioContext, w *world) {
	sc.Step(`^a guilda "([^"]*)" com a tag "([^"]*)" do dono "([^"]*)"$`,
		func(name, tag, owner string) error {
			_, err := w.guilds.Create(context.Background(), name, tag, uuidOf(owner), owner)
			return err
		})

	sc.Step(`^"([^"]*)" é membro da guilda "([^"]*)"$`, func(player, guildName string) error {
		g, err := w.guildNamed(guildName)
		if err != nil {
			return err
		}
		return w.guilds.AddMember(context.Background(), g.ID, uuidOf(player), player, "member")
	})

	sc.Step(`^"([^"]*)" registrou (\d+) mortes no placar$`, func(player string, deaths int) error {
		return w.putStatsRow(player, 0, deaths, 0, 0, 0, 0, 0)
	})

	sc.Step(`^"([^"]*)" recebeu a tag de admin "([^"]*)"$`, func(player, tag string) error {
		return w.guilds.AddAdminTag(context.Background(), uuidOf(player), tag)
	})

	sc.Step(`^o menu aberto começa com "([^"]*)"$`, func(prefix string) error {
		if !strings.HasPrefix(w.render.Screen, prefix) {
			return fmt.Errorf("open menu %q does not start with %q", w.render.Screen, prefix)
		}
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
