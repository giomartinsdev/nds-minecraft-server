package tests

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"

	"github.com/cucumber/godog"

	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/domain/shop"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/shared/ui"
)

// The hearts come from the PLUGIN, never from the database: ownership, the
// catalog and the effects live in the NDSHearts jar, which is the only side that
// sees a mob die or a player get hit. The API draws the portrait it received and
// answers a click with the COMMAND the jar applies — because the API cannot move
// a heart, so a click without a command changed nothing.
//
// These steps build that portrait the same way the jar does, and send it on the
// GET and on the CLICK. The proof is (a) the screen paints catalog + ownership,
// (b) a door/selection becomes the exact `hearts ...` line, and (c) nothing is
// invented when the plugin sends an empty catalog or a name that is not online.

// heartOf is one catalog entry as the jar sends it.
type heartOf struct {
	kind      string
	name      string
	icon      string
	hearts    int
	lore      []string
	passives  []string
	cast      []string
	actives   []string
	acquire   string
	owner     string
	ownerName string
	chance    float64
}

// portraitOf is the whole payload: the catalog, the viewer's possession and the
// online roster the donation/admin screens list.
type portraitOf struct {
	catalog   []heartOf
	owned     []string
	active    []string
	sealed    []string
	cap       int
	sealUntil string
	bonus     int
	roster    []ui.HeartOwner
	// transfers is the jar's counter of owner changes per owned heart, tradeMax
	// the limit it enforces, and trade/release the handshakes that say the jar
	// knows `hearts vender` / `hearts abrirmao`.
	transfers map[string]int
	tradeMax  int
	trade     bool
	release   bool
}

func (p portraitOf) payload() ui.Hearts {
	out := ui.Hearts{
		Owned: p.owned, BonusHP: p.bonus, Roster: p.roster,
		Active: p.active, Sealed: p.sealed, Cap: p.cap, SealUntil: p.sealUntil,
		Transfers: p.transfers, TradeMax: p.tradeMax,
		Trade: p.trade, Release: p.release,
	}
	for _, entry := range p.catalog {
		out.Catalog = append(out.Catalog, ui.Heart{
			Kind: entry.kind, Name: entry.name, Icon: entry.icon, Hearts: entry.hearts,
			Lore: entry.lore, Passives: entry.passives, Cast: entry.cast,
			Actives: entry.actives, Acquire: entry.acquire,
			Owner: entry.owner, OwnerName: entry.ownerName, Chance: entry.chance,
		})
	}
	return out
}

// catalogOfHearts is a small catalog with one heart of each situation: two the
// viewer owns, one free to conquer and one owned by somebody else.
func catalogOfHearts() []heartOf {
	return []heartOf{
		{kind: "zombie", name: "Coração de Zumbi", icon: "ROTTEN_FLESH", hearts: 1,
			lore:     []string{"Cheira a terra molhada."},
			passives: []string{"Passiva: Resistência I"},
			cast:     []string{"Habilidade: Zumbis lutam por você (recarga 30s)"},
			actives:  []string{"Ao acertar: 20% de Lentidão I por 3s"},
			acquire:  "Mate 10x Zumbi",
			owner:    uuidAlex, ownerName: "Alex", chance: 0.0025},
		{kind: "blaze", name: "Coração de Blaze", icon: "BLAZE_ROD", hearts: 1,
			passives: []string{"Passiva: Resistência ao fogo"},
			acquire:  "Mate 3x Blaze",
			owner:    uuidBia, ownerName: "Bia"},
		{kind: "creeper", name: "Coração de Creeper", icon: "GUNPOWDER", hearts: 2,
			passives: []string{"Passiva: Queda lenta"},
			acquire:  "Mate 3x Creeper",
			chance:   0.0005},
		{kind: "skeleton", name: "Coração de Esqueleto", icon: "BONE", hearts: 1,
			acquire: "Mate 5x Esqueleto",
			chance:  0.005},
	}
}

// portraitOfAlex is the viewer with two hearts (+4 HP) and the roster with the
// other players: Bia owns one, PedroDkk owns none.
func portraitOfAlex() portraitOf {
	return portraitOf{
		catalog:   catalogOfHearts(),
		owned:     []string{"zombie", "blaze"},
		bonus:     4,
		transfers: map[string]int{"zombie": 1, "blaze": 0},
		tradeMax:  5,
		trade:     true,
		release:   true,
		roster: []ui.HeartOwner{
			{UUID: uuidAlex, Name: "Alex", Owned: []string{"zombie", "blaze"}, BonusHP: 4},
			{UUID: uuidBia, Name: "Bia", Owned: []string{"skeleton"}, BonusHP: 2},
			{UUID: uuidPedro, Name: "PedroDkk", Owned: nil, BonusHP: 0},
		},
	}
}

// withOwned returns the same portrait with a different possession, for the case
// where the heart left the viewer's hands while the screen was open.
func withOwned(owned ...string) portraitOf {
	p := portraitOfAlex()
	p.owned = owned
	return p
}

// portraitWithSeal is the viewer over the cap: three hearts owned, two active,
// one sealed with a deadline. The plugin is the one that decides the split; the
// API only paints it and answers the click with `hearts ativar`.
func portraitWithSeal() portraitOf {
	p := portraitOfAlex()
	p.owned = []string{"zombie", "blaze", "creeper"}
	p.active = []string{"zombie", "blaze"}
	p.sealed = []string{"creeper"}
	p.cap = 2
	p.sealUntil = "11/12"
	return p
}

// catalogOfMany builds a catalog that does NOT fit one list band: 30 hearts
// against 28 slots. The names are numbered so a page boundary is visible.
func catalogOfMany(n int) []heartOf {
	out := make([]heartOf, 0, n)
	for i := 1; i <= n; i++ {
		out = append(out, heartOf{
			kind:    fmt.Sprintf("kind%02d", i),
			name:    fmt.Sprintf("Coração %02d", i),
			icon:    "ROTTEN_FLESH",
			hearts:  1,
			acquire: "Mate 3x Creeper",
		})
	}
	return out
}

// portraitWithHearts is the viewer with a catalog bigger than the grid.
func portraitWithHearts(n int) portraitOf {
	p := portraitOfAlex()
	p.catalog = catalogOfMany(n)
	p.owned = []string{"kind01"}
	return p
}

// portraitWithPlayers is a roster bigger than the grid, minus the viewer (the
// donation list never offers the heart back to its owner).
func portraitWithPlayers(n int) portraitOf {
	p := portraitOfAlex()
	roster := []ui.HeartOwner{
		{UUID: uuidAlex, Name: "Alex", Owned: []string{"zombie", "blaze"}, BonusHP: 4},
	}
	for i := 1; i <= n; i++ {
		roster = append(roster, ui.HeartOwner{
			UUID: fmt.Sprintf("uuid-player-%02d", i),
			Name: fmt.Sprintf("Jogador%02d", i),
		})
	}
	p.roster = roster
	p.owned = []string{"zombie"}
	return p
}

func (w *world) openHearts(screen, player string, portrait portraitOf) error {
	w.hearts = portrait.payload()
	admin := ""
	if isAdmin(player) {
		admin = "&admin=true"
	}
	raw, err := json.Marshal(w.hearts)
	if err != nil {
		return err
	}
	return w.getScreenRaw(fmt.Sprintf("%s/v1/screens/%s?uuid=%s&name=%s%s&hearts=%s",
		w.server.URL, url.QueryEscape(screen), uuidOf(player), player, admin,
		url.QueryEscape(string(raw))))
}

// clickHearts sends one click carrying the portrait, exactly like the plugin:
// the click is what can open a hearts screen, so the numbers must be the ones
// from that instant.
func (w *world) clickHearts(screen, player, key string, slot *int) error {
	payload := map[string]any{
		"screen": screen,
		"player": map[string]string{"uuid": uuidOf(player), "name": player},
		"hearts": w.hearts,
	}
	if key != "" {
		payload["key"] = key
	}
	if slot != nil {
		payload["slot"] = *slot
	}
	if isAdmin(player) {
		payload["admin"] = true
	}
	return w.postClick(payload)
}

func (w *world) setModule(module string, on bool) error {
	_, err := pool.Exec(context.Background(),
		`INSERT INTO ops.module_flags (module, enabled) VALUES ($1, $2)
		 ON CONFLICT (module) DO UPDATE SET enabled = EXCLUDED.enabled`, module, on)
	if err != nil {
		return fmt.Errorf("set module %q: %w", module, err)
	}
	return nil
}

func registerHeartsSteps(sc *godog.ScenarioContext, w *world) {
	sc.Step(`^the module "([^"]*)" is (on|off)$`, func(module, state string) error {
		return w.setModule(module, state == "on")
	})

	sc.Step(`^the player "([^"]*)" opens the heart collection$`, func(player string) error {
		return w.openHearts("hearts", player, portraitOfAlex())
	})

	sc.Step(`^the player "([^"]*)" opens the list "quem tem cada coração"$`, func(player string) error {
		return w.openHearts("hearts_catalog", player, portraitOfAlex())
	})

	sc.Step(`^the player "([^"]*)" opens the list "quem tem cada coração" with (\d+) hearts$`,
		func(player string, n int) error {
			return w.openHearts("hearts_catalog", player, portraitWithHearts(n))
		})

	sc.Step(`^the player "([^"]*)" opens the heart collection with (\d+) hearts$`,
		func(player string, n int) error {
			return w.openHearts("hearts", player, portraitWithHearts(n))
		})

	sc.Step(`^the player "([^"]*)" opens the heart collection on page (\d+) with (\d+) hearts$`,
		func(player string, page, n int) error {
			return w.openHearts(fmt.Sprintf("hearts:%d", page), player, portraitWithHearts(n))
		})

	sc.Step(`^the admin "([^"]*)" opens the heart grid of "([^"]*)" with (\d+) hearts$`,
		func(player, target string, n int) error {
			return w.openHearts("hearts_admin:"+target, player, portraitWithHearts(n))
		})

	sc.Step(`^the player "([^"]*)" opens the donation of the heart "([^"]*)" with (\d+) players$`,
		func(player, kind string, n int) error {
			return w.openHearts("hearts_transfer:"+kind, player, portraitWithPlayers(n))
		})

	sc.Step(`^the admin "([^"]*)" opens the heart grid with (\d+) players$`,
		func(player string, n int) error {
			return w.openHearts("hearts_admin", player, portraitWithPlayers(n))
		})

	sc.Step(`^the admin "([^"]*)" clicks the key "([^"]*)" with the hearts portrait$`,
		func(player, key string) error {
			return w.clickHearts(w.render.Screen, player, key, nil)
		})

	sc.Step(`^the player "([^"]*)" opens the heart collection without a catalog$`, func(player string) error {
		empty := portraitOf{roster: portraitOfAlex().roster}
		return w.openHearts("hearts", player, empty)
	})

	sc.Step(`^the player "([^"]*)" opens the donation of the heart "([^"]*)"$`,
		func(player, kind string) error {
			portrait := portraitOfAlex()
			if kind == "skeleton" {
				// The portrait arrives without the heart: it left the player's hand
				// while the collection was open.
				portrait = withOwned("zombie", "blaze")
			}
			return w.openHearts("hearts_transfer:"+kind, player, portrait)
		})

	sc.Step(`^the player "([^"]*)" opens the donation of the heart "([^"]*)" without selling$`,
		func(player, kind string) error {
			// Old jar: the `trade` handshake did not arrive, so the screen cannot
			// draw a line the plugin does not know how to apply.
			portrait := portraitOfAlex()
			portrait.trade = false
			return w.openHearts("hearts_transfer:"+kind, player, portrait)
		})

	sc.Step(`^the player "([^"]*)" opens the donation of a heart with no transfers left$`,
		func(player string) error {
			portrait := portraitOfAlex()
			portrait.transfers = map[string]int{"zombie": 5}
			return w.openHearts("hearts_transfer:zombie", player, portrait)
		})

	// Selling a heart no longer opens a numeric keypad: the click asks for the
	// price through a chat/Bigorna prompt whose id carries the heart kind.
	sc.Step(`^the player "([^"]*)" clicks sell the heart "([^"]*)" in the shop$`,
		func(player, kind string) error {
			if err := w.clickHearts(w.render.Screen, player, "hearts.sell."+kind, nil); err != nil {
				return err
			}
			if !w.result.OK {
				return nil
			}
			if w.result.Prompt == nil {
				return fmt.Errorf("selling heart %q did not ask for a price in chat: %s",
					kind, w.body)
			}
			if want := shop.PromptHeartPrice + ":" + kind; w.result.Prompt.ID != want {
				return fmt.Errorf("prompt id %q, expected %q: %s",
					w.result.Prompt.ID, want, w.body)
			}
			return nil
		})

	sc.Step(`^the player "([^"]*)" types the price "([^"]*)" at the heart prompt$`,
		func(player, price string) error {
			if w.result.Prompt == nil {
				return fmt.Errorf("no heart price prompt is open: %s", w.body)
			}
			return w.answer(w.render.Screen, player, w.result.Prompt.ID, price)
		})

	// The whole advert through the real screens: open the donation screen, click
	// "Vender na loja" and answer the price in the prompt. The listing is the SIDE
	// EFFECT of the answer, exactly like it is for a player.
	sc.Step(`^the player "([^"]*)" listed the heart "([^"]*)" for (\d+) NDSCoins$`,
		func(player, kind string, price int) error {
			if err := w.openHearts("hearts_transfer:"+kind, player, portraitOfAlex()); err != nil {
				return err
			}
			if err := w.clickHearts(w.render.Screen, player, "hearts.sell."+kind, nil); err != nil {
				return err
			}
			if !w.result.OK {
				return fmt.Errorf("clicking sell on heart %q was refused: %s", kind, w.body)
			}
			if w.result.Prompt == nil {
				return fmt.Errorf("selling heart %q did not ask for a price: %s", kind, w.body)
			}
			if want := shop.PromptHeartPrice + ":" + kind; w.result.Prompt.ID != want {
				return fmt.Errorf("prompt id %q, expected %q: %s",
					w.result.Prompt.ID, want, w.body)
			}
			if err := w.answer(w.render.Screen, player, w.result.Prompt.ID,
				fmt.Sprintf("%d", price)); err != nil {
				return err
			}
			if !w.result.OK {
				return fmt.Errorf("advertising heart %q was refused: %s", kind, w.body)
			}
			return nil
		})

	// Buying from the MARKET, not from the seller's shelf: the market draws a
	// heart as a single row with the listing key, so the click is the purchase.
	sc.Step(`^the player "([^"]*)" bought the heart "([^"]*)" in the shop$`,
		func(buyer, kind string) error {
			var id string
			err := pool.QueryRow(context.Background(),
				`SELECT id FROM shop.listings
				 WHERE heart_kind = $1 AND removed_at IS NULL`, kind).Scan(&id)
			if err != nil {
				return fmt.Errorf("no live advert of heart %q: %w", kind, err)
			}
			if err := w.open("shop", buyer); err != nil {
				return err
			}
			if w.status != 200 {
				return fmt.Errorf("open market: status %d (%s)", w.status, w.body)
			}
			return w.click("shop", buyer, nil, shop.ListingPrefix+id)
		})

	sc.Step(`^the heart listing "([^"]*)" is in the shop for (\d+) NDSCoins$`,
		func(kind string, price int) error {
			var got int64
			err := pool.QueryRow(context.Background(),
				`SELECT unit_price FROM shop.listings
				 WHERE heart_kind = $1 AND removed_at IS NULL`, kind).Scan(&got)
			if err != nil {
				return fmt.Errorf("no live advert of heart %q: %w", kind, err)
			}
			if got != int64(price) {
				return fmt.Errorf("heart %q is on sale for %d NDSCoins, expected %d",
					kind, got, price)
			}
			return nil
		})

	sc.Step(`^the response commands to sell the heart "([^"]*)" of "([^"]*)"$`,
		func(kind, seller string) error {
			want := fmt.Sprintf("hearts vender %s %s", kind, uuidOf(seller))
			if w.result.Command != want {
				return fmt.Errorf("command %q, expected %q (body: %s)",
					w.result.Command, want, w.body)
			}
			return nil
		})

	// A heart sale is a POSSESSION transfer: anything in the deliverable field
	// would mean the market turned it into an item again.
	sc.Step(`^the response does not deliver an item$`, func() error {
		if w.result.Item != nil {
			return fmt.Errorf("answer delivers an item: %+v (body: %s)", *w.result.Item, w.body)
		}
		return nil
	})

	sc.Step(`^the player "([^"]*)" opens the heart grid$`, func(player string) error {
		return w.openHearts("hearts_admin", player, portraitOfAlex())
	})

	sc.Step(`^the admin "([^"]*)" opens the heart grid of "([^"]*)"$`,
		func(player, target string) error {
			return w.openHearts("hearts_admin:"+target, player, portraitOfAlex())
		})

	sc.Step(`^the player "([^"]*)" opens the heart collection with a sealed heart$`,
		func(player string) error {
			return w.openHearts("hearts", player, portraitWithSeal())
		})

	sc.Step(`^the player "([^"]*)" clicks the item "([^"]*)" in the heart collection$`,
		func(player, name string) error {
			it, ok := w.itemNamed(name)
			if !ok {
				return fmt.Errorf("menu %q has no item %q", w.render.Screen, name)
			}
			return w.clickHearts(w.render.Screen, player, it.Key, nil)
		})

	sc.Step(`^the admin "([^"]*)" clicks the item "([^"]*)" in the heart grid$`,
		func(player, name string) error {
			it, ok := w.itemNamed(name)
			if !ok {
				return fmt.Errorf("menu %q has no item %q", w.render.Screen, name)
			}
			return w.clickHearts(w.render.Screen, player, it.Key, nil)
		})

	sc.Step(`^the player "([^"]*)" clicks the key "([^"]*)" with the hearts portrait$`,
		func(player, key string) error {
			return w.clickHearts(w.render.Screen, player, key, nil)
		})

	sc.Step(`^the response returns the command "([^"]*)"$`, func(want string) error {
		if w.result.Command != want {
			return fmt.Errorf("command %q, expected %q (body: %s)",
				w.result.Command, want, w.body)
		}
		return nil
	})
}
