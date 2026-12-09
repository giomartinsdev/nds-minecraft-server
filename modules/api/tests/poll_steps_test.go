package tests

import (
	"context"
	"fmt"
	"strings"

	"github.com/cucumber/godog"

	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/domain/poll"
)

// The poll steps speak the player's language ("a opção de Zumbi tem 1 voto"),
// and every assertion reads the RENDER — never the table. What must be true is
// what the plugin draws: a correct count in the database that never reaches the
// option resolves nothing.

// defaultPoll is the fixture poll created in `reset`. Owner: Alex.
const defaultPoll = "mayor"

// screenOfPoll is the screen id of a poll.
func screenOfPoll(slug string) string { return "poll:" + slug }

func registerPollSteps(sc *godog.ScenarioContext, w *world) {
	sc.Step(`^a enquete "([^"]*)" tem a opção "([^"]*)"$`, func(slug, label string) error {
		_, _, err := w.polls.AddOption(context.Background(), slug, label)
		return err
	})

	sc.Step(`^"([^"]*)" já votou na opção "([^"]*)" da enquete "([^"]*)"$`,
		func(player, label, slug string) error {
			option, err := w.optionOf(slug, label)
			if err != nil {
				return err
			}
			_, err = w.polls.Vote(context.Background(), slug, uuidOf(player), player, option.ID)
			return err
		})

	sc.Step(`^(\d+) jogadores já votaram na opção "([^"]*)" da enquete "([^"]*)"$`,
		func(n int, label, slug string) error {
			// Names are zero-padded so the alphabetical order the render uses is
			// the numeric one: the cap of the lore is about the tenth NAME, not
			// about whatever order map iteration felt like.
			option, err := w.optionOf(slug, label)
			if err != nil {
				return err
			}
			for i := 1; i <= n; i++ {
				name := fmt.Sprintf("Votante%02d", i)
				// A UUID per voter, built here: `uuidOf` derives it from the name
				// LENGTH, so twelve names of the same length would be one voter
				// hit twelve times (an UPSERT, one row).
				uuid := fmt.Sprintf("00000000-0000-0000-0000-%012d", i)
				if _, err := w.polls.Vote(context.Background(), slug, uuid, name, option.ID); err != nil {
					return err
				}
			}
			return nil
		})

	sc.Step(`^o jogador "([^"]*)" vota em "([^"]*)"$`, func(player, label string) error {
		// The menu must be reopened as THIS player: the render in memory may have
		// been built for somebody else (the glow and the lore are per player).
		screen := screenOfPoll(defaultPoll)
		if strings.HasPrefix(w.render.Screen, "poll:") {
			screen = w.render.Screen
		}
		if err := w.open(screen, player); err != nil {
			return err
		}
		if w.status != 200 {
			return fmt.Errorf("open poll: status %d (%s)", w.status, w.body)
		}
		it, ok := w.itemNamed(label)
		if !ok {
			return fmt.Errorf("no option %q in the poll screen", label)
		}
		return w.click(screen, player, nil, it.Key)
	})

	sc.Step(`^o jogador "([^"]*)" clica na opção "([^"]*)"$`, func(player, label string) error {
		it, ok := w.itemNamed(label)
		if !ok {
			return fmt.Errorf("menu %q has no option %q", w.render.Screen, label)
		}
		return w.click(w.render.Screen, player, nil, it.Key)
	})

	sc.Step(`^o menu aberto tem a opção de "([^"]*)"$`, func(label string) error {
		if _, ok := w.itemNamed(label); !ok {
			return fmt.Errorf("menu %q has no option %q", w.render.Screen, label)
		}
		return nil
	})

	sc.Step(`^o menu aberto tem só uma opção de "([^"]*)"$`, func(label string) error {
		n := 0
		for _, it := range w.render.Items {
			if strings.HasPrefix(it.Key, "poll.opt.") && strings.EqualFold(stripColors(it.Name), label) {
				n++
			}
		}
		if n != 1 {
			return fmt.Errorf("%d options of %q, expected 1", n, label)
		}
		return nil
	})

	sc.Step(`^a opção de "([^"]*)" tem (\d+) votos?$`, func(label string, want int) error {
		it, ok := w.itemNamed(label)
		if !ok {
			return fmt.Errorf("no option %q in the open menu", label)
		}
		// The count reaches the plugin through the lore ("Votos: N"), so the lore
		// is what is read here — not a query.
		got, err := votesFromLore(it.Lore)
		if err != nil {
			return fmt.Errorf("option %q: %w", label, err)
		}
		if got != want {
			return fmt.Errorf("option %q has %d votes, expected %d (lore: %v)", label, got, want, it.Lore)
		}
		return nil
	})

	sc.Step(`^a opção de "([^"]*)" não mostra a contagem$`, func(label string) error {
		it, ok := w.itemNamed(label)
		if !ok {
			return fmt.Errorf("no option %q in the open menu", label)
		}
		for _, l := range it.Lore {
			if strings.Contains(stripColors(l), "Votos: ") {
				return fmt.Errorf("option %q shows the count with suspense on: %v", label, it.Lore)
			}
		}
		return nil
	})

	sc.Step(`^a opção de "([^"]*)" está brilhando$`, func(label string) error {
		it, ok := w.itemNamed(label)
		if !ok {
			return fmt.Errorf("no option %q", label)
		}
		if !it.Glow {
			return fmt.Errorf("option %q is not glowing (lore: %v)", label, it.Lore)
		}
		return nil
	})

	sc.Step(`^a opção de "([^"]*)" não está brilhando$`, func(label string) error {
		it, ok := w.itemNamed(label)
		if !ok {
			return fmt.Errorf("no option %q", label)
		}
		if it.Glow {
			return fmt.Errorf("option %q is glowing (lore: %v)", label, it.Lore)
		}
		return nil
	})

	sc.Step(`^"([^"]*)" aparece antes de "([^"]*)"$`, func(first, second string) error {
		pos := func(name string) int {
			for i, it := range w.render.Items {
				if strings.HasPrefix(it.Key, "poll.opt.") && strings.EqualFold(stripColors(it.Name), name) {
					return i
				}
			}
			return -1
		}
		a, b := pos(first), pos(second)
		if a < 0 || b < 0 {
			return fmt.Errorf("missing option: %q=%d, %q=%d", first, a, second, b)
		}
		if a > b {
			return fmt.Errorf("%q comes after %q", first, second)
		}
		return nil
	})

	// The adversarial step: a stale option id that survived in the client. The
	// action carries the id; the handler must refuse instead of voting in
	// another poll.
	sc.Step(`^um menu "([^"]*)" com o item do slot (\d+) votando na opção (\d+)$`,
		func(screen string, slot, _ int) error {
			return w.insertScreen(screen, "&aBroken", map[int]string{
				slot: `{"type":"poll_vote","ref":"opt_does_not_exist"}`,
			})
		})

	sc.Step(`^a tabela de votos tem (\d+) linha de "([^"]*)"$`, func(want int, player string) error {
		var got int
		err := pool.QueryRow(context.Background(),
			`SELECT count(*) FROM poll_votes WHERE voter_uuid = $1`, uuidOf(player)).Scan(&got)
		if err != nil {
			return err
		}
		if got != want {
			return fmt.Errorf("%q has %d rows in poll_votes, expected %d", player, got, want)
		}
		return nil
	})

	// Owner controls are DERIVED: a non-owner must see glass, not the controls.
	sc.Step(`^o menu aberto não tem o controle de dono$`, func() error {
		for _, it := range w.render.Items {
			for _, control := range []string{"Adicionar opção", "Contagem", "Prazo"} {
				if strings.Contains(stripColors(it.Name), control) {
					return fmt.Errorf("menu %q shows the owner control %q", w.render.Screen, it.Name)
				}
			}
		}
		return nil
	})
}

// optionOf reads an option straight from the database by its label. Used by the
// Given steps, which prepare state without going through the menu.
func (w *world) optionOf(slug, label string) (poll.Option, error) {
	options, err := w.polls.Options(context.Background(), slug, false)
	if err != nil {
		return poll.Option{}, err
	}
	for _, o := range options {
		if o.Label == label {
			return o, nil
		}
	}
	return poll.Option{}, fmt.Errorf("poll %q has no option %q", slug, label)
}

// votesFromLore extracts the N from "&7Votos: &fN". The lore carries colour codes
// (`&7`, `&f`) because that is what the plugin receives; the test strips them
// before reading the number. If the format changes, the test fails loudly instead
// of comparing two different strings and passing.
func votesFromLore(lore []string) (int, error) {
	for _, l := range lore {
		plain := stripColors(l)
		if i := strings.Index(plain, "Votos: "); i >= 0 {
			var n int
			if _, err := fmt.Sscanf(plain[i:], "Votos: %d", &n); err != nil {
				return 0, fmt.Errorf("unreadable lore %q: %w", l, err)
			}
			return n, nil
		}
	}
	return 0, fmt.Errorf("lore has no vote line: %v", lore)
}

// stripColors removes the `&x` pairs. It is the same rule the plugin applies when
// drawing, so the test reads exactly the text the player would see.
func stripColors(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '&' && i+1 < len(s) {
			i++
			continue
		}
		b.WriteByte(s[i])
	}
	return b.String()
}
