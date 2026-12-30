package tests

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"

	"github.com/cucumber/godog"
)

// Domain steps prove the contract the Java plugins depend on: a row edited in
// the /ndsa domain screen is written to server_settings and comes back both
// resolved and as an explicit override on GET /v1/nds-domain/config.
func registerDomainSteps(sc *godog.ScenarioContext, w *world) {
	sc.Step(`^the domain API resolves "([^"]*)" as "([^"]*)"$`,
		func(key, want string) error {
			cfg, err := w.domainConfig()
			if err != nil {
				return err
			}
			if got := cfg.Settings[key]; got != want {
				return fmt.Errorf("resolved %s = %q, expected %q", key, got, want)
			}
			return nil
		})

	sc.Step(`^the domain API exposes "([^"]*)" as override "([^"]*)"$`,
		func(key, want string) error {
			cfg, err := w.domainConfig()
			if err != nil {
				return err
			}
			if got := cfg.Overrides[key]; got != want {
				return fmt.Errorf("override %s = %q, expected %q", key, got, want)
			}
			return nil
		})

	sc.Step(`^the domain API has no override for "([^"]*)"$`,
		func(key string) error {
			cfg, err := w.domainConfig()
			if err != nil {
				return err
			}
			if got, ok := cfg.Overrides[key]; ok {
				return fmt.Errorf("override %s = %q, expected no override", key, got)
			}
			return nil
		})

	sc.Step(`^the join granted "([^"]*)" NDSCoins as a bonus$`,
		func(want string) error {
			var amount int64
			if _, err := fmt.Sscan(want, &amount); err != nil {
				return fmt.Errorf("invalid expected bonus %q: %w", want, err)
			}
			if !w.joined.Granted {
				return fmt.Errorf("the first join did not grant the bonus: %+v", w.joined)
			}
			if w.joined.Amount != amount {
				return fmt.Errorf("join granted %d, expected %d", w.joined.Amount, amount)
			}
			return nil
		})
}

type domainConfigAnswer struct {
	Settings  map[string]string `json:"settings"`
	Overrides map[string]string `json:"overrides"`
}

func (w *world) domainConfig() (domainConfigAnswer, error) {
	req, err := http.NewRequest(http.MethodGet,
		w.server.URL+"/v1/nds-domain/config", nil)
	if err != nil {
		return domainConfigAnswer{}, err
	}
	req.Header.Set("X-Api-Key", apiKey)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return domainConfigAnswer{}, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return domainConfigAnswer{}, err
	}
	if resp.StatusCode != http.StatusOK {
		return domainConfigAnswer{}, fmt.Errorf("GET domain config: status %d (%s)",
			resp.StatusCode, body)
	}
	var cfg domainConfigAnswer
	if err := json.Unmarshal(body, &cfg); err != nil {
		return domainConfigAnswer{}, fmt.Errorf("decode domain config: %w (%s)", err, body)
	}
	return cfg, nil
}
