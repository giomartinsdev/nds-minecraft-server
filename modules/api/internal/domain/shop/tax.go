package shop

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/domain/menu"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/shared/cqrs"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/shared/pgxdb"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/shared/ui"
)

// SettingTaxPercent is the `ops.server_settings` key the shop reads on every sale.
// It is written by the admin panel, never by the seed: a missing row means the
// default of the code (5%, see {@link SaleTaxPercent}).
const SettingTaxPercent = "shop.tax_percent"

// The admin control lives on the `ndsa` screen, which is a STATIC seed screen:
// the kernel calls the module's renderer as a DECORATION and merges this row
// over the empty slot. The key is derived (no `screen_items` row), so the row
// cannot drift from the value the database holds.
const (
	// AdminTaxKey is the row the admin clicks.
	AdminTaxKey = "shop.admin.tax"
	// ActionTax asks in chat for the new percent. A click cannot carry a
	// number, and the answer is the number.
	ActionTax = "shop_tax_ask"
	// PromptTax is the prompt id that comes back with the typed answer.
	PromptTax = "shop_tax_percent"
	// adminTaxSlot is the middle door of row 2 in the `/ndsa` 3x4 grid,
	// between hearts (20) and icons (24). The slot is empty in the seed's
	// ndsa frame.
	adminTaxSlot = 22
)

// ErrTaxOutOfRange means the panel asked for a percent the shop does not
// accept. The handler rejects it before writing, so the table's CHECK is the
// last line and never the message the admin reads.
var ErrTaxOutOfRange = errors.New("tax percent out of range")

// TaxPercent reads the rate in force. A missing row is the default, not an
// error: a fresh database starts at 5%, exactly like the module flags start on.
func (r *Repo) TaxPercent(ctx context.Context) (int64, error) {
	return taxPercent(ctx, r.db)
}

// taxPercent is the same read for a transaction, so Purchase prices the sale
// with the rate in force at commit time.
func taxPercent(ctx context.Context, q pgxdb.Querier) (int64, error) {
	var raw string
	err := q.QueryRow(ctx,
		`SELECT value FROM ops.server_settings WHERE key = $1`, SettingTaxPercent).Scan(&raw)
	if errors.Is(err, pgx.ErrNoRows) {
		return SaleTaxPercent, nil
	}
	if err != nil {
		return 0, fmt.Errorf("read tax percent: %w", err)
	}
	percent, convErr := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
	// A row the API never wrote (hand-edited database) falls back to the
	// default: a broken number must not take every purchase down.
	if convErr != nil || percent < 0 || percent > MaxSaleTaxPercent {
		return SaleTaxPercent, nil
	}
	return percent, nil
}

// SetTaxPercent writes the rate in force. The domain validates FIRST so the
// admin reads a sentence; the table has no CHECK because its value is text and
// the shop is the only reader.
func (r *Repo) SetTaxPercent(ctx context.Context, percent int64) error {
	if percent < 0 || percent > MaxSaleTaxPercent {
		return ErrTaxOutOfRange
	}
	if _, err := r.db.Exec(ctx, `
		INSERT INTO ops.server_settings (key, value)
		VALUES ($1, $2)
		ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value,
		                              updated_at = now()`,
		SettingTaxPercent, strconv.FormatInt(percent, 10)); err != nil {
		return fmt.Errorf("set tax percent: %w", err)
	}
	return nil
}

// renderAdminTax is the ndsa DECORATION: one row showing the rate in force.
// The value is read from the database on every render, so the panel never shows
// a number the next sale would not use.
func (m *Module) renderAdminTax(ctx context.Context, _ menu.Request) (menu.Fragment, error) {
	percent, err := m.repo.TaxPercent(ctx)
	if err != nil {
		return menu.Fragment{}, err
	}
	return menu.Fragment{Items: []ui.Item{taxRow(percent)}}, nil
}

func taxRow(percent int64) ui.Item {
	return ui.Item{
		Slot:     adminTaxSlot,
		Key:      AdminTaxKey,
		Material: "FIRE_CHARGE",
		Name:     "&6&lTaxa de imposto",
		Lore: []string{
			fmt.Sprintf("&7Hoje: &f%d%%", percent),
			"",
			"&7É o pedaço de cada venda",
			"&7que sai de circulação.",
			"&7Vale para as próximas vendas;",
			"&7o passado não é reescrito.",
			"",
			"&eClique para mudar.",
		},
		Amount: 1,
	}
}

// askTax turns the click into the chat question. The field opens with the rate
// in force as the NUMBER the answer expects: taking the item without editing
// keeps it, and editing is the rare case.
func (m *Module) askTax(ctx context.Context, req menu.Request, _ ui.Action) (ui.Result, []cqrs.Event, error) {
	if !req.Admin {
		return refused("&cSó para admins."), nil, nil
	}
	percent, err := m.repo.TaxPercent(ctx)
	if err != nil {
		return ui.Result{}, nil, err
	}
	return ui.Result{OK: true, Prompt: &ui.Prompt{
		ID:    PromptTax,
		Title: "Nova taxa (%)",
		Value: strconv.FormatInt(percent, 10),
		Text: fmt.Sprintf(
			"&7Taxa hoje: &f%d%%&7. Digite a nova taxa &f(0 a %d, 0 isenta)&7.",
			percent, MaxSaleTaxPercent),
	}}, nil, nil
}

// answerTax validates the typed number and writes it. The answer RE-RENDERS
// the central: the admin sees the new rate on the same screen, and the message
// says what happened. Nothing else in the panel changes.
func (m *Module) answerTax(ctx context.Context, req menu.Request, action ui.Action) (ui.Result, []cqrs.Event, error) {
	if !req.Admin {
		return refused("&cSó para admins."), nil, nil
	}
	percent, err := strconv.ParseInt(strings.TrimSpace(action.Text), 10, 64)
	if err != nil || percent < 0 || percent > MaxSaleTaxPercent {
		return refused(fmt.Sprintf(
			"&cA taxa fica entre 0 e %d (0 isenta as vendas).", MaxSaleTaxPercent)), nil, nil
	}
	if err := m.repo.SetTaxPercent(ctx, percent); err != nil {
		return ui.Result{}, nil, err
	}
	rendered, err := req.Render(ctx, req.Screen)
	if err != nil {
		return ui.Result{}, nil, err
	}
	message := fmt.Sprintf("&aTaxa de imposto agora é &f%d%%&a.", percent)
	if percent == 0 {
		message = "&aTaxa de imposto agora é &f0%&a: as vendas estão isentas."
	}
	return ui.Result{OK: true, Message: message, Open: &rendered}, nil, nil
}
