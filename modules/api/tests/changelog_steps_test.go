package tests

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/cucumber/godog"
)

// Changelog steps drive the same two-prompt flow the plugin uses: click
// "Publicar aviso", type the title in the first prompt and the body in the
// second. The assertions read the render and the public route the world board
// polls, never the database.
func registerChangelogSteps(sc *godog.ScenarioContext, w *world) {
	sc.Step(`^the admin "([^"]*)" publishes the notice "([^"]*)" with the text "([^"]*)"$`,
		func(admin, title, body string) error {
			return w.publishChangelog(admin, title, body)
		})

	sc.Step(`^the admin "([^"]*)" cancels the notice at the title$`,
		func(admin string) error {
			if err := w.open("admin_changelog", admin); err != nil {
				return err
			}
			if w.status != http.StatusOK {
				return fmt.Errorf("open admin_changelog: status %d (%s)", w.status, w.body)
			}
			item, ok := w.itemNamed("Publicar aviso")
			if !ok {
				return fmt.Errorf("admin_changelog has no button %q", "Publicar aviso")
			}
			if err := w.click(w.render.Screen, admin, nil, item.Key); err != nil {
				return err
			}
			if w.result.Prompt == nil {
				return fmt.Errorf("click on Publicar aviso did not ask for a title: %s", w.body)
			}
			if err := w.answer(w.render.Screen, admin, w.result.Prompt.ID, "cancelar"); err != nil {
				return err
			}
			if !w.result.OK {
				return fmt.Errorf("cancelar was not ok: %s", w.body)
			}
			return nil
		})

	sc.Step(`^the changelog route responds with the notice "([^"]*)"$`,
		func(title string) error {
			latest, err := w.changelogLatest()
			if err != nil {
				return err
			}
			if latest == nil {
				return fmt.Errorf("changelog route is empty, expected %q", title)
			}
			if latest.Title != title {
				return fmt.Errorf("changelog route responded %q, expected %q", latest.Title, title)
			}
			return nil
		})

	sc.Step(`^the changelog route responds with the text "([^"]*)"$`,
		func(body string) error {
			latest, err := w.changelogLatest()
			if err != nil {
				return err
			}
			if latest == nil {
				return fmt.Errorf("changelog route is empty, expected text %q", body)
			}
			if !strings.Contains(latest.Body, body) {
				return fmt.Errorf("changelog text = %q, expected to contain %q", latest.Body, body)
			}
			return nil
		})

	sc.Step(`^the changelog route is empty$`, func() error {
		latest, err := w.changelogLatest()
		if err != nil {
			return err
		}
		if latest != nil {
			return fmt.Errorf("changelog route should be empty, got %+v", latest)
		}
		return nil
	})
}

func (w *world) publishChangelog(admin, title, body string) error {
	if err := w.open("admin_changelog", admin); err != nil {
		return err
	}
	if w.status != http.StatusOK {
		return fmt.Errorf("open admin_changelog: status %d (%s)", w.status, w.body)
	}
	item, ok := w.itemNamed("Publicar aviso")
	if !ok {
		return fmt.Errorf("admin_changelog has no button %q", "Publicar aviso")
	}
	if err := w.click(w.render.Screen, admin, nil, item.Key); err != nil {
		return err
	}
	if w.result.Prompt == nil {
		return fmt.Errorf("click on Publicar aviso did not ask for a title: %s", w.body)
	}
	if err := w.answer(w.render.Screen, admin, w.result.Prompt.ID, title); err != nil {
		return err
	}
	if w.result.Prompt == nil {
		return fmt.Errorf("title response did not ask for the text: %s", w.body)
	}
	if err := w.answer(w.render.Screen, admin, w.result.Prompt.ID, body); err != nil {
		return err
	}
	if !w.result.OK {
		return fmt.Errorf("publishing the notice failed: %s", w.body)
	}
	return nil
}

type changelogAnswer struct {
	Latest *changelogEntry `json:"latest"`
}

type changelogEntry struct {
	ID         int64  `json:"id"`
	Title      string `json:"title"`
	Body       string `json:"body"`
	AuthorName string `json:"author_name"`
	CreatedAt  string `json:"created_at"`
}

func (w *world) changelogLatest() (*changelogEntry, error) {
	req, err := http.NewRequest(http.MethodGet, w.server.URL+"/v1/changelog", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("X-Api-Key", apiKey)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("changelog status %d: %s", resp.StatusCode, body)
	}
	var answer changelogAnswer
	if err := json.Unmarshal(body, &answer); err != nil {
		return nil, fmt.Errorf("decode changelog: %w (%s)", err, body)
	}
	return answer.Latest, nil
}
