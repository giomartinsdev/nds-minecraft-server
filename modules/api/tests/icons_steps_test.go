package tests

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/cucumber/godog"

	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/shared/ui"
)

// The icon-editor steps. The catalog keys are `icon.<id>` and the assertions
// read the RENDER, exactly like every other feature: what the plugin would
// draw is the only truth that matters.

func registerIconSteps(sc *godog.ScenarioContext, w *world) {
	/* -------------------------------------------------------------- the hand */

	// The admin holds an item: the same payload the plugin serializes from the
	// main hand and rides EVERY click. No patterns = a plain item.
	sc.Step(`^the admin "([^"]*)" holds a "([^"]*)"$`, func(_, material string) error {
		w.held = heldItem(strings.ToUpper(material), 1)
		return nil
	})

	// A banner with layers: what the plugin extracts from BannerMeta and the
	// API cannot read out of the opaque payload.
	sc.Step(`^the admin "([^"]*)" holds a banner "([^"]*)" with the patterns "([^"]*)"$`,
		func(_, material, want string) error {
			w.held = heldItem(strings.ToUpper(material), 1)
			w.held.BannerPatterns = parsePatterns(want)
			return nil
		})

	sc.Step(`^the admin "([^"]*)" has an empty hand$`, func(_ string) error {
		w.held = nil
		return nil
	})

	/* --------------------------------------------------------------- the click */

	// The step is self-sufficient: it opens the editor first, so a scenario can
	// chain several clicks without an "abre o menu" between them. The catalog
	// paginates, and the click works on any id from either page: the step
	// searches page 1 first, then page 2.
	sc.Step(`^the admin "([^"]*)" clicks the icon "([^"]*)"$`, func(player, id string) error {
		for _, screen := range []string{"admin_icons", "admin_icons:2"} {
			if err := w.open(screen, player); err != nil {
				return err
			}
			it, ok := w.itemByKey("icon." + id)
			if !ok {
				continue
			}
			return w.click(w.render.Screen, player, nil, it.Key)
		}
		return fmt.Errorf("editor has no icon %q on either page (catalog miss?)", id)
	})

	// A plain player trying the same click: goes through the click path with
	// admin=false, so the kernel's guard answers.
	sc.Step(`^the player "([^"]*)" clicks the icon "([^"]*)"$`, func(player, id string) error {
		return w.click("admin_icons", player, nil, "icon."+id)
	})

	/* -------------------------------------------------------- the assertions */

	sc.Step(`^the icon "([^"]*)" uses the material "([^"]*)"$`, func(id, material string) error {
		it, ok := w.itemByKey("icon." + id)
		if !ok {
			return fmt.Errorf("menu %q has no icon %q", w.render.Screen, id)
		}
		if it.Material != strings.ToUpper(material) {
			return fmt.Errorf("icon %q uses %q, expected %q", id, it.Material, strings.ToUpper(material))
		}
		return nil
	})

	sc.Step(`^the icon "([^"]*)" has the patterns "([^"]*)"$`, func(id, want string) error {
		it, ok := w.itemByKey("icon." + id)
		if !ok {
			return fmt.Errorf("menu %q has no icon %q", w.render.Screen, id)
		}
		return assertBannerPatterns(it, want)
	})

	sc.Step(`^the icon "([^"]*)" of the editor uses the material "([^"]*)" and glows$`,
		func(id, material string) error {
			if err := stepIconMaterial(w, id, material); err != nil {
				return err
			}
			it, _ := w.itemByKey("icon." + id)
			if !it.Glow {
				return fmt.Errorf("icon %q does not glow, expected the custom marker", id)
			}
			return nil
		})

	sc.Step(`^the icon "([^"]*)" of the editor uses the material "([^"]*)" and does not glow$`,
		func(id, material string) error {
			if err := stepIconMaterial(w, id, material); err != nil {
				return err
			}
			it, _ := w.itemByKey("icon." + id)
			if it.Glow {
				return fmt.Errorf("icon %q glows, expected the default marker", id)
			}
			return nil
		})

	sc.Step(`^no catalog icon glows$`, func() error {
		for _, it := range w.render.Items {
			if strings.HasPrefix(it.Key, "icon.") && it.Glow {
				return fmt.Errorf("icon %q glows with no override in the database", it.Key)
			}
		}
		return nil
	})

	// The audit is visible IN the editor: the lore of an overridden icon says
	// who applied the current look and when.
	sc.Step(`^the lore of the icon "([^"]*)" of the editor mentions "([^"]*)"$`, func(id, needle string) error {
		it, ok := w.itemByKey("icon." + id)
		if !ok {
			return fmt.Errorf("menu %q has no icon %q", w.render.Screen, id)
		}
		for _, line := range it.Lore {
			if strings.Contains(line, needle) {
				return nil
			}
		}
		return fmt.Errorf("lore of icon %q never mentions %q (lore: %v)", id, needle, it.Lore)
	})

	sc.Step(`^the lore of the icon "([^"]*)" of the editor does not mention "([^"]*)"$`, func(id, needle string) error {
		it, ok := w.itemByKey("icon." + id)
		if !ok {
			return fmt.Errorf("menu %q has no icon %q", w.render.Screen, id)
		}
		for _, line := range it.Lore {
			if strings.Contains(line, needle) {
				return fmt.Errorf("lore of icon %q mentions %q (lore: %v)", id, needle, it.Lore)
			}
		}
		return nil
	})

	// The editor's ear mark: an apply sounds different from a reset. The API
	// only names the vanilla sound key; the plugin owns the speakers.
	sc.Step(`^the response plays the sound "([^"]*)"$`, func(sound string) error {
		if w.result.Sound != sound {
			return fmt.Errorf("result plays %q, expected %q", w.result.Sound, sound)
		}
		return nil
	})

	// Key assertions, because the editor draws a CATALOG item and a NAVIGATION
	// arrow that can share a display name ("Página anterior"): the key never
	// repeats, so it is the honest handle.
	sc.Step(`^the open menu has the key "([^"]*)"$`, func(key string) error {
		if _, ok := w.itemByKey(key); !ok {
			return fmt.Errorf("menu %q has no item keyed %q", w.render.Screen, key)
		}
		return nil
	})

	sc.Step(`^the open menu does not have the key "([^"]*)"$`, func(key string) error {
		if _, ok := w.itemByKey(key); ok {
			return fmt.Errorf("menu %q has item keyed %q, expected it absent", w.render.Screen, key)
		}
		return nil
	})

	// A row written OUTSIDE the editor: the direct-database case the kernel's
	// second barrier exists for. Material comes as the scenario says it, even
	// blank — that is the whole point.
	sc.Step(`^there is an override "([^"]*)" with the material "([^"]*)" in the database$`, func(id, material string) error {
		_, err := pool.Exec(context.Background(),
			`INSERT INTO content.icons (icon, material) VALUES ($1, $2)
			 ON CONFLICT (icon) DO UPDATE SET material = EXCLUDED.material`,
			id, material)
		return err
	})

	// The override must reach the OTHER screens too — the editor is not a
	// special case but the proof the overlay runs for every render.
	sc.Step(`^the item in slot (\d+) uses the material "([^"]*)"$`, func(slot int, material string) error {
		it, ok := w.item(slot)
		if !ok {
			return fmt.Errorf("slot %d is empty", slot)
		}
		if it.Material != strings.ToUpper(material) {
			return fmt.Errorf("slot %d uses %q, expected %q", slot, it.Material, strings.ToUpper(material))
		}
		return nil
	})

	sc.Step(`^the item named "([^"]*)" uses the material "([^"]*)"$`, func(name, material string) error {
		it, ok := w.itemNamed(name)
		if !ok {
			return fmt.Errorf("item %q not found", name)
		}
		if it.Material != strings.ToUpper(material) {
			return fmt.Errorf("item %q uses %q, expected %q", name, it.Material, strings.ToUpper(material))
		}
		return nil
	})

	// The item-model id is the resource-pack look: the plugin resolves it as
	// `nascerdosol:<model>`. The assertion is the wire value, because that is
	// what decides which texture the client draws.
	sc.Step(`^the item named "([^"]*)" uses the model "([^"]*)"$`, func(name, model string) error {
		it, ok := w.itemNamed(name)
		if !ok {
			return fmt.Errorf("item %q not found", name)
		}
		if it.Model != model {
			return fmt.Errorf("item %q (key %q) uses model %q, expected %q", name, it.Key, it.Model, model)
		}
		return nil
	})

	// A heart the pack has no art for must keep the vanilla icon instead of
	// pointing at a missing model (which renders as the missing-texture cube).
	sc.Step(`^the item named "([^"]*)" does not use a model$`, func(name string) error {
		it, ok := w.itemNamed(name)
		if !ok {
			return fmt.Errorf("item %q not found", name)
		}
		if it.Model != "" {
			return fmt.Errorf("item %q uses model %q, expected the vanilla material", name, it.Model)
		}
		return nil
	})

	// The API names the model; the pack is in another tree. This check is what
	// keeps the two halves from drifting: a renamed PNG becomes a purple cube
	// in every menu, with no server error to notice.
	sc.Step(`^the model "([^"]*)" exists in the resource pack$`, func(model string) error {
		root := filepath.Join("..", "..", "..", "deploy", "apps", "dev",
			"nds-minecraft-server", "gui-pack", "assets", "nascerdosol")
		for _, rel := range []string{
			filepath.Join("items", model+".json"),
			filepath.Join("models", "item", model+".json"),
			filepath.Join("textures", "item", model+".png"),
		} {
			if _, err := os.Stat(filepath.Join(root, rel)); err != nil {
				return fmt.Errorf("resource pack is missing %s: %w", rel, err)
			}
		}
		return nil
	})

	sc.Step(`^the item in slot (\d+) has empty patterns$`, func(slot int) error {
		it, ok := w.item(slot)
		if !ok {
			return fmt.Errorf("slot %d is empty", slot)
		}
		if len(it.BannerPatterns) != 0 {
			return fmt.Errorf("slot %d has %d banner patterns, expected none", slot, len(it.BannerPatterns))
		}
		return nil
	})

	/* --------------------------------------------------- the /v1/icons route */

	// The route the NATIVE CHEST reads: it draws its own "Voltar" in Java, so
	// the overrides must travel outside a menu render too.
	//
	// A raw GET and not `w.get`: that helper prepends /v1/screens — this step
	// talks to the PLUGIN route, which has no screen id.
	sc.Step(`^the API responds "GET" at "([^"]*)"$`, func(path string) error {
		req, err := http.NewRequest(http.MethodGet, w.server.URL+path, nil)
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
		return err
	})

	sc.Step(`^the route delivers the override "([^"]*)" with material "([^"]*)"$`, func(id, material string) error {
		icons, err := parseIconsBody(w.body)
		if err != nil {
			return err
		}
		override, ok := icons[id]
		if !ok {
			return fmt.Errorf("route has no override %q (body: %s)", id, w.body)
		}
		if override.Material != strings.ToUpper(material) {
			return fmt.Errorf("override %q uses %q, expected %q", id, override.Material, strings.ToUpper(material))
		}
		return nil
	})

	sc.Step(`^the route does not deliver the override "([^"]*)"$`, func(id string) error {
		icons, err := parseIconsBody(w.body)
		if err != nil {
			return err
		}
		if override, ok := icons[id]; ok {
			return fmt.Errorf("route delivers override %q (%s), expected none", id, override.Material)
		}
		return nil
	})
}

func stepIconMaterial(w *world, id, material string) error {
	it, ok := w.itemByKey("icon." + id)
	if !ok {
		return fmt.Errorf("menu %q has no icon %q", w.render.Screen, id)
	}
	if it.Material != strings.ToUpper(material) {
		return fmt.Errorf("icon %q uses %q, expected %q", id, it.Material, strings.ToUpper(material))
	}
	return nil
}

// itemByKey finds a rendered item by its CLICK KEY — how the icon catalog is
// addressed (names can repeat, keys cannot).
func (w *world) itemByKey(key string) (ui.Item, bool) {
	for _, it := range w.render.Items {
		if it.Key == key {
			return it, true
		}
	}
	return ui.Item{}, false
}

// parseIconsBody reads GET /v1/icons' `{"icons": {id: {material...}}}`.
func parseIconsBody(body []byte) (map[string]struct {
	Material string `json:"material"`
}, error) {
	var parsed struct {
		Icons map[string]struct {
			Material string `json:"material"`
		} `json:"icons"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, fmt.Errorf("decode /v1/icons: %w (body: %s)", err, body)
	}
	return parsed.Icons, nil
}

// parsePatterns reads the scenario's "pattern:color,pattern:color" shorthand.
func parsePatterns(raw string) []ui.BannerPattern {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	var out []ui.BannerPattern
	for _, pair := range strings.Split(raw, ",") {
		pattern, color, _ := strings.Cut(pair, ":")
		out = append(out, ui.BannerPattern{
			Pattern: strings.TrimSpace(pattern),
			Color:   strings.TrimSpace(color),
		})
	}
	return out
}
