package tests

import (
	"fmt"

	"github.com/cucumber/godog"

	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/shared/ui"
)

// registerPetsSteps supplies the FMM portrait (which the real plugin sends on
// pets/nds requests) so scenarios can prove the split between the /nds album
// (manage only) and the NPC album (with the shop).
func registerPetsSteps(sc *godog.ScenarioContext, w *world) {
	sc.Step(`^the player "([^"]*)" has a pet "([^"]*)" named "([^"]*)" (active|inactive)$`,
		func(player, species, name, state string) error {
			w.pets = ui.Pets{
				Available: true,
				Catalog: []ui.PetSpecies{
					{ID: species, Name: species, Model: species, Icon: "BONE"},
				},
				Owned: []ui.Pet{{
					ID:          "pet-1",
					Species:     species,
					Model:       species,
					Name:        name,
					DisplayName: name,
					Equipped:    state == "active",
				}},
			}
			return nil
		})

	sc.Step(`^the player "([^"]*)" has (\d+) pets in the portrait$`, func(player string, n int) error {
		owned := make([]ui.Pet, 0, n)
		for i := 1; i <= n; i++ {
			name := fmt.Sprintf("Pet %02d", i)
			owned = append(owned, ui.Pet{
				ID:          fmt.Sprintf("pet-%d", i),
				Species:     "capivara",
				Model:       "capivara",
				Name:        name,
				DisplayName: name,
				Equipped:    i == 1,
			})
		}
		w.pets = ui.Pets{
			Available: true,
			Catalog: []ui.PetSpecies{
				{ID: "capivara", Name: "Capivara", Model: "capivara", Icon: "BONE"},
			},
			Owned: owned,
		}
		return nil
	})
}
