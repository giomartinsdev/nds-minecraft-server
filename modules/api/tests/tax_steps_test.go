package tests

import (
	"context"
	"fmt"

	"github.com/cucumber/godog"
)

// registerTaxSteps holds the assertions of the configurable tax that no other
// feature needs. Everything else in `tax.feature` walks the REAL menu: the
// admin opens the central, clicks the button, answers in chat and buys.
func registerTaxSteps(sc *godog.ScenarioContext, w *world) {
	sc.Step(`^a taxa de imposto configurada é "([^"]*)"$`, func(want string) error {
		// No row means the code's default (5%), exactly like the module flags:
		// the seed never owns this setting, the admin does.
		var raw string
		err := pool.QueryRow(context.Background(),
			`SELECT COALESCE((SELECT value FROM server_settings
			                  WHERE key = 'shop.tax_percent'), '5')`).Scan(&raw)
		if err != nil {
			return fmt.Errorf("read configured tax: %w", err)
		}
		if raw != want {
			return fmt.Errorf("configured tax is %q, expected %q", raw, want)
		}
		return nil
	})
}
