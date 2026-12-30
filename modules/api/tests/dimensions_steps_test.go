package tests

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"

	"github.com/cucumber/godog"

	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/domain/dimensions"
)

// Dimensions steps prove the contract the plugin depends on: a row edited in
// the /ndsa screen is written to server_settings and comes back resolved on
// GET /v1/nds-dimensions/config.
func registerDimensionsSteps(sc *godog.ScenarioContext, w *world) {
	sc.Step(`^the dimensions API announces the price of "([^"]*)" as "([^"]*)"$`,
		func(dim, want string) error {
			cfg, err := w.dimensionsConfig()
			if err != nil {
				return err
			}
			n, err := strconv.ParseInt(want, 10, 64)
			if err != nil {
				return fmt.Errorf("invalid expected price %q: %w", want, err)
			}
			if got := cfg.Prices[dim]; got != n {
				return fmt.Errorf("price of %s = %d, expected %d", dim, got, n)
			}
			return nil
		})

	sc.Step(`^the dimensions API announces the duration of "([^"]*)" as "([^"]*)"$`,
		func(dim, want string) error {
			cfg, err := w.dimensionsConfig()
			if err != nil {
				return err
			}
			n, err := strconv.Atoi(want)
			if err != nil {
				return fmt.Errorf("invalid expected duration %q: %w", want, err)
			}
			if got := cfg.Durations[dim]; got != n {
				return fmt.Errorf("duration of %s = %d, expected %d", dim, got, n)
			}
			return nil
		})
}

func (w *world) dimensionsConfig() (dimensions.Config, error) {
	req, err := http.NewRequest(http.MethodGet,
		w.server.URL+"/v1/nds-dimensions/config", nil)
	if err != nil {
		return dimensions.Config{}, err
	}
	req.Header.Set("X-Api-Key", apiKey)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return dimensions.Config{}, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return dimensions.Config{}, err
	}
	if resp.StatusCode != http.StatusOK {
		return dimensions.Config{}, fmt.Errorf("GET config: status %d (%s)",
			resp.StatusCode, body)
	}
	var cfg dimensions.Config
	if err := json.Unmarshal(body, &cfg); err != nil {
		return dimensions.Config{}, fmt.Errorf("decode config: %w (%s)", err, body)
	}
	return cfg, nil
}
