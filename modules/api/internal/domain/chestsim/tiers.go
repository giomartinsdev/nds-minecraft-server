// Package chestsim owns the server-side state and decisions of the
// NDSChestsImprovements plugin: locks, permissions, passwords, hopper faces,
// upgraded chest inventories, pipe graphs and the ChestLockLite migration.
//
// The Java plugin is only I/O: it draws the screens and moves items, but every
// authorization, capacity rule and pipe route is decided here so the Minecraft
// main thread never carries game-state logic.
package chestsim

// Tier describes one upgraded chest level. Capacities follow the classic Iron
// Chests progression, adapted to a 45-slot page (five rows + the navigation
// row in the sixth).
type Tier struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Capacity int    `json:"capacity"`
	PageSize int    `json:"page_size"`
}

const PageSize = 45

var tiers = []Tier{
	{ID: "vanilla", Name: "Baú comum", Capacity: 27, PageSize: PageSize},
	{ID: "copper", Name: "Baú de Cobre", Capacity: 45, PageSize: PageSize},
	{ID: "iron", Name: "Baú de Ferro", Capacity: 54, PageSize: PageSize},
	{ID: "gold", Name: "Baú de Ouro", Capacity: 72, PageSize: PageSize},
	{ID: "diamond", Name: "Baú de Diamante", Capacity: 90, PageSize: PageSize},
	{ID: "netherite", Name: "Baú de Netherita", Capacity: 108, PageSize: PageSize},
}

var tierByID = func() map[string]Tier {
	out := make(map[string]Tier, len(tiers))
	for _, t := range tiers {
		out[t.ID] = t
	}
	return out
}()

// Tiers returns the catalogue in progression order.
func Tiers() []Tier { return tiers }

// TierByID resolves a tier, falling back to vanilla for unknown values so a
// hand-edited row cannot take a chest down.
func TierByID(id string) Tier {
	if t, ok := tierByID[id]; ok {
		return t
	}
	return tierByID["vanilla"]
}

func validTier(id string) bool {
	_, ok := tierByID[id]
	return ok && id != "vanilla"
}

func tierIndex(id string) int {
	for i, t := range tiers {
		if t.ID == id {
			return i
		}
	}
	return 0
}

// NextTier is the upgrade a tier item performs; empty when already maxed.
func NextTier(id string) string {
	i := tierIndex(id)
	if i < 0 || i >= len(tiers)-1 {
		return ""
	}
	return tiers[i+1].ID
}
