package tests

import (
	"fmt"
	"net/url"
	"strconv"

	"github.com/cucumber/godog"
)

// The profile statistics come from the PLUGIN, not from the database: Paper is
// the only one that knows how many mobs the player killed, and the API cannot read
// the world. The plugin sends the numbers in the SAME request that asks for the
// menu (`GET /v1/screens/profile`), so the render already carries the values from
// the instant of the click — there is no stored copy that could go stale.
//
// The proof here is that the API draws what it received, formats it right
// (seconds → "12h 34m", centimetres → "km") and invents no highlight when there
// is no number.

// stats is what the plugin would send. The key names are the contract: they are
// in the API README and in the plugin's ApiClient.
//
// The three lists (`mobs`, `blocks`, `items`) do NOT fit in the query — they ride
// the click body. Only the totals travel in the URL; the ranking belongs to the
// click.
type stats struct {
	playSeconds   int
	mobsKilled    int
	blocksMined   int
	itemsUsed     int
	deaths        int
	distanceCm    int
	playersKilled int
	fishCaught    int
	topMob        string
	topMobCount   int
	topBlock      string
	topBlockCount int
	mobs          []statLine
	blocks        []statLine
	items         []statLine
}

// statLine is one ranking row: the name the player reads, how many times and the
// GAME icon (mob egg, block, item). The icon comes from the plugin because only
// it can translate "Enderman" into ENDERMAN_SPAWN_EGG.
type statLine struct {
	name  string
	count int
	icon  string
}

func (s stats) topMobs() []statLine   { return s.mobs }
func (s stats) topBlocks() []statLine { return s.blocks }
func (s stats) topItems() []statLine  { return s.items }

// body is what only the CLICK carries.
func (s stats) body() map[string]any {
	out := map[string]any{
		"play_seconds": s.playSeconds,
		"mobs_killed":  s.mobsKilled,
		"blocks_mined": s.blocksMined,
		"items_used":   s.itemsUsed,
		"deaths":       s.deaths,
		"distance_cm":  s.distanceCm,
		// PVP: how many PLAYERS this player took down. Separate from `deaths`,
		// which counts his own deaths.
		"players_killed": s.playersKilled,
		"fish_caught":    s.fishCaught,
	}
	if s.topMob != "" {
		out["top_mob"] = s.topMob
		out["top_mob_count"] = s.topMobCount
	}
	if s.topBlock != "" {
		out["top_block"] = s.topBlock
		out["top_block_count"] = s.topBlockCount
	}
	putLines := func(key string, lines []statLine) {
		if len(lines) == 0 {
			return
		}
		raw := make([]map[string]any, 0, len(lines))
		for _, l := range lines {
			line := map[string]any{"name": l.name, "count": l.count}
			if l.icon != "" {
				line["icon"] = l.icon
			}
			raw = append(raw, line)
		}
		out[key] = raw
	}
	putLines("mobs", s.mobs)
	putLines("blocks", s.blocks)
	putLines("items", s.items)
	return out
}

// statsOfTaldoJovis are numbers READ from the production world's
// `stats/<uuid>.json` (enderman 1794 of 1883 killed, stone 3647 of 10750 mined,
// play_time 1299094 ticks, walk_one_cm 2334604), not round fantasy values: if the
// formatting rounds or converts wrong, it shows.
//
// `playSeconds` is 1299094/20 = 64954 and NOT 1299094: Bukkit's `PLAY_ONE_MINUTE`
// is in ticks (despite the name), and this test exists so that conversion never
// regresses.
func statsOfTaldoJovis() stats {
	return stats{
		playSeconds:   64954, // 18h 2m (1299094 ticks / 20)
		mobsKilled:    2216,
		blocksMined:   10750,
		itemsUsed:     16966,
		deaths:        2,
		distanceCm:    2_334_604, // 23.3 km
		playersKilled: 7,
		topMob:        "Enderman",
		topMobCount:   1794,
		topBlock:      "Stone",
		topBlockCount: 3647,
		// Full rankings, in the order the plugin sends them (descending).
		// They sum the total: 1794+300+122 = 2216.
		mobs: []statLine{
			{"Enderman", 1794, "ENDERMAN_SPAWN_EGG"},
			{"Zombie", 300, "ZOMBIE_SPAWN_EGG"},
			{"Vaca", 122, "COW_SPAWN_EGG"},
		},
		// 3647+2000 = 5647 of the 10750; the rest is what the list does not show.
		blocks: []statLine{
			{"Stone", 3647, "STONE"},
			{"Dirt", 2000, "DIRT"},
		},
		items: []statLine{
			{"Bread", 900, "BREAD"},
			{"Bucket", 400, "BUCKET"},
		},
	}
}

func (s stats) query() string {
	q := url.Values{}
	add := func(k string, v int) {
		if v != 0 {
			q.Set(k, strconv.Itoa(v))
		}
	}
	add("st_play_seconds", s.playSeconds)
	add("st_mobs_killed", s.mobsKilled)
	add("st_blocks_mined", s.blocksMined)
	add("st_items_used", s.itemsUsed)
	add("st_deaths", s.deaths)
	add("st_distance_cm", s.distanceCm)
	add("st_players_killed", s.playersKilled)
	add("st_fish_caught", s.fishCaught)
	if s.topMob != "" {
		q.Set("st_top_mob", s.topMob)
	}
	add("st_top_mob_count", s.topMobCount)
	if s.topBlock != "" {
		q.Set("st_top_block", s.topBlock)
	}
	add("st_top_block_count", s.topBlockCount)
	return q.Encode()
}

func registerPerfilSteps(sc *godog.ScenarioContext, w *world) {
	// Open the profile SENDING statistics: the normal path, what the plugin does.
	sc.Step(`^o jogador "([^"]*)" abre o menu "([^"]*)" com as estatísticas$`,
		func(player, screen string) error {
			return w.openWithStats(screen, player, statsOfTaldoJovis())
		})

	// Zeroed statistics: a new player, or the plugin could not read them. It must
	// not become an item with no lore or an invented highlight.
	sc.Step(`^o jogador "([^"]*)" abre o menu "([^"]*)" com estatística zerada$`,
		func(player, screen string) error {
			return w.openWithStats(screen, player, stats{})
		})

	sc.Step(`^o jogador "([^"]*)" abre o menu "([^"]*)" com (\d+) segundos jogados$`,
		func(player, screen string, secs int) error {
			return w.openWithStats(screen, player, stats{playSeconds: secs})
		})

	// The head in the centre of the profile is the one of WHO OPENED it. If the
	// service uses the wrong head, the player sees somebody else's profile with
	// his numbers.
	sc.Step(`^o perfil não tem cabeça$`, func() error {
		heads := headNames(w)
		if len(heads) > 0 {
			return fmt.Errorf("profile has heads: %v", heads)
		}
		return nil
	})

	// --- detail: the click carries the RANKING, not only the totals ----------

	// The production ranking: numbers measured in the world file, with three mobs
	// so the order has something to prove (enderman > zombie > cow).
	sc.Step(`^o jogador "([^"]*)" clica no item "([^"]*)" com as estatísticas$`,
		func(player, name string) error {
			return w.clickNamedWithStats(name, player, statsOfTaldoJovis())
		})

	sc.Step(`^o jogador "([^"]*)" clica no item "([^"]*)" com estatística zerada$`,
		func(player, name string) error {
			return w.clickNamedWithStats(name, player, stats{})
		})

	// A list longer than the screen (50 mobs in a 54 chest with header and
	// buttons): proves the cut is by free slot, not by "it fits".
	sc.Step(`^o jogador "([^"]*)" abre o menu "([^"]*)" com uma lista de (\d+) mobs$`,
		func(player, screen string, n int) error {
			return w.openWithStats(screen, player, statsWithManyMobs(n))
		})

	sc.Step(`^o jogador "([^"]*)" clica no item "([^"]*)" com uma lista de (\d+) mobs$`,
		func(player, name string, n int) error {
			return w.clickNamedWithStats(name, player, statsWithManyMobs(n))
		})

	// List order: the ranking goes from largest to smallest. Without it, the detail
	// would be an alphabetical list — true and useless.
	sc.Step(`^o item "([^"]*)" aparece antes de "([^"]*)"$`,
		func(first, second string) error {
			a, okA := w.itemNamed(first)
			b, okB := w.itemNamed(second)
			if !okA {
				return fmt.Errorf("menu %q has no %q", w.render.Screen, first)
			}
			if !okB {
				return fmt.Errorf("menu %q has no %q", w.render.Screen, second)
			}
			if a.Slot >= b.Slot {
				return fmt.Errorf("%q (slot %d) does not come before %q (slot %d)",
					first, a.Slot, second, b.Slot)
			}
			return nil
		})

	sc.Step(`^o menu aberto tem no máximo (\d+) itens$`, func(max int) error {
		if len(w.render.Items) > max {
			return fmt.Errorf("menu has %d items, expected at most %d", len(w.render.Items), max)
		}
		return nil
	})

	// --- icons: the material must be the game's, not a player head ----------

	// The icon is the difference between "the list looks like the game" and "the
	// list looks like a bug": a Steve head next to "Enderman" communicates nothing.
	sc.Step(`^o item "([^"]*)" tem o material "([^"]*)"$`, func(name, material string) error {
		it, ok := w.itemNamed(name)
		if !ok {
			return fmt.Errorf("menu %q has no %q", w.render.Screen, name)
		}
		if it.Material != material {
			return fmt.Errorf("%q has material %q, expected %q", name, it.Material, material)
		}
		return nil
	})

	sc.Step(`^nenhum item da lista tem cabeça$`, func() error {
		for _, it := range w.render.Items {
			if it.Head != nil {
				return fmt.Errorf("item %q (slot %d) has a head: %+v", it.Name, it.Slot, it.Head)
			}
		}
		return nil
	})

	// A list with a single mob, with a name the game does not know: proves the
	// unknown icon degrades to BARRIER instead of taking the screen down.
	sc.Step(`^o jogador "([^"]*)" clica no item "([^"]*)" com uma lista de 1 mob$`,
		func(player, name string) error {
			s := statsOfTaldoJovis()
			// No icon: the case of a mob the game does not know.
			s.mobs = []statLine{{name: "Coisa Inexistente", count: 9}}
			return w.clickNamedWithStats(name, player, s)
		})
}

// clickNamedWithStats finds the item by name (like the player) and clicks sending
// the ranking in the body.
func (w *world) clickNamedWithStats(name, player string, s stats) error {
	it, ok := w.itemNamed(name)
	if !ok {
		return fmt.Errorf("menu %q has no item %q", w.render.Screen, name)
	}
	return w.clickWithStats(w.render.Screen, player, nil, it.Key, &s)
}

// statsWithManyMobs builds a large, descending synthetic list.
func statsWithManyMobs(n int) stats {
	lines := make([]statLine, 0, n)
	for i := 0; i < n; i++ {
		lines = append(lines, statLine{
			name:  fmt.Sprintf("Mob%02d", i),
			count: (n - i) * 10,
		})
	}
	s := statsOfTaldoJovis()
	s.mobs = lines
	return s
}

func headNames(w *world) []string {
	out := make([]string, 0, len(w.render.Items))
	for _, it := range w.render.Items {
		if it.Head != nil {
			out = append(out, it.Head.Name)
		}
	}
	return out
}

// openWithStats is `w.open` plus the extra query. It is separate instead of
// changing the signature of `open` because only the profile uses statistics — the
// other menus should not gain six parameters they ignore.
func (w *world) openWithStats(screen, player string, s stats) error {
	admin := ""
	if isAdmin(player) {
		admin = "&admin=true"
	}
	extra := s.query()
	if extra != "" {
		extra = "&" + extra
	}
	return w.getScreenRaw(fmt.Sprintf("%s/v1/screens/%s?uuid=%s&name=%s%s%s",
		w.server.URL, screen, uuidOf(player), player, admin, extra))
}
