package dimensions

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/domain/menu"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/shared/cqrs"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/shared/ui"
)

// The admin screen plugged into `/ndsa`. Prices and durations live in
// `ops.server_settings` under `ndsdimensions.*`, the same rows the plugin reads on
// `GET /v1/nds-dimensions/config`; this screen is only another editor for them.
const (
	// Screen is the template id opened from the `ndsa` hub. The catalogue below
	// is derived on every render, so a new row needs no seed change beyond the
	// header and navigation.
	Screen = "admin_dimensions"

	// listPrefix is the click key of one row: `dimensions.set.<key>`. The row
	// never exists in `screen_items`.
	listPrefix = "dimensions.set."

	// ActionEdit asks in chat for the new number.
	ActionEdit = "dimensions_edit_ask"
	// ActionPage turns the ‹ › arrows into screen ids.
	ActionPage = "dimensions_page"
	// PromptEdit receives the typed answer. The setting key rides after the
	// colon; the kernel splits it into Type + Ref.
	PromptEdit = "dimensions_edit"
)

// Bounds shared by the reader (`applySetting`), the writer (`SetSetting`) and
// the admin screen, so a hand-edited row and a panel edit agree.
const (
	minPrice    int64 = 0
	maxPrice    int64 = 1_000_000_000
	minDuration int64 = 1
	maxDuration int64 = 86_400
)

// adminSetting is one editable number of the dimension pass config.
type adminSetting struct {
	Key      string
	Label    string
	Material string
	Unit     string
	Def      string
	Min      int64
	Max      int64
}

var adminCatalog = buildAdminCatalog()

var adminCatalogByKey = func() map[string]adminSetting {
	byKey := make(map[string]adminSetting, len(adminCatalog))
	for _, entry := range adminCatalog {
		byKey[entry.Key] = entry
	}
	return byKey
}()

func buildAdminCatalog() []adminSetting {
	cfg := DefaultConfig()
	return []adminSetting{
		{
			Key:      "price.nether",
			Label:    "Preço do Nether",
			Material: "NETHER_BRICK",
			Unit:     " NDSCoins",
			Def:      strconv.FormatInt(cfg.Prices[DimNether], 10),
			Min:      minPrice,
			Max:      maxPrice,
		},
		{
			Key:      "price.end",
			Label:    "Preço do The End",
			Material: "ENDER_EYE",
			Unit:     " NDSCoins",
			Def:      strconv.FormatInt(cfg.Prices[DimEnd], 10),
			Min:      minPrice,
			Max:      maxPrice,
		},
		{
			Key:      "duration-seconds.nether",
			Label:    "Duração do Nether",
			Material: "CLOCK",
			Unit:     "s",
			Def:      strconv.Itoa(cfg.Durations[DimNether]),
			Min:      minDuration,
			Max:      maxDuration,
		},
		{
			Key:      "duration-seconds.end",
			Label:    "Duração do The End",
			Material: "CLOCK",
			Unit:     "s",
			Def:      strconv.Itoa(cfg.Durations[DimEnd]),
			Min:      minDuration,
			Max:      maxDuration,
		},
	}
}

var (
	// ErrUnknownSetting is a key the catalogue does not own.
	ErrUnknownSetting = errors.New("dimensions setting not in catalogue")
	// ErrSettingOutOfRange is a number outside the entry's bounds or not a number.
	ErrSettingOutOfRange = errors.New("dimensions setting out of range")
)

// SetSetting validates and writes one setting row. The panel refuses before
// the write; a hand-edited database still goes through applySetting on the
// next read, so both layers agree about a bad number.
func (r *Repo) SetSetting(ctx context.Context, key, raw string) error {
	entry, known := adminCatalogByKey[key]
	if !known {
		return ErrUnknownSetting
	}
	value, ok := parseAdminSetting(entry, raw)
	if !ok {
		return ErrSettingOutOfRange
	}
	if _, err := r.db.Exec(ctx, `
		INSERT INTO ops.server_settings (key, value)
		VALUES ($1, $2)
		ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value,
		                              updated_at = now()`,
		Prefix+entry.Key, value); err != nil {
		return fmt.Errorf("write dimension setting: %w", err)
	}
	return nil
}

// parseAdminSetting canonicalizes an integer inside the entry's bounds.
func parseAdminSetting(entry adminSetting, raw string) (string, bool) {
	value, ok := parseInt64(raw, entry.Min, entry.Max)
	if !ok {
		return "", false
	}
	return strconv.FormatInt(value, 10), true
}

// adminDisplay is what the admin reads in the lore: value plus unit.
func adminDisplay(entry adminSetting, value string) string {
	if entry.Unit == "" {
		return value
	}
	return value + entry.Unit
}

// adminValue resolves one catalogue key from the same Config the plugin reads.
func adminValue(cfg Config, key string) string {
	switch key {
	case "price.nether":
		return strconv.FormatInt(cfg.Prices[DimNether], 10)
	case "price.end":
		return strconv.FormatInt(cfg.Prices[DimEnd], 10)
	case "duration-seconds.nether":
		return strconv.Itoa(cfg.Durations[DimNether])
	case "duration-seconds.end":
		return strconv.Itoa(cfg.Durations[DimEnd])
	default:
		return ""
	}
}

// Module plugs the dimension setting screen into the menu kernel.
type Module struct {
	repo *Repo
}

// NewModule wires the repository.
func NewModule(repo *Repo) *Module {
	return &Module{repo: repo}
}

func (*Module) Name() string { return "dimensions" }

/* --------------------------------------------------------------- renderers */

func (m *Module) Renderers() map[string]menu.Renderer {
	return map[string]menu.Renderer{
		Screen: m.renderEditor,
	}
}

// renderEditor draws the catalogue over the screen's list band. The values come
// from Repo.Config, the same read the plugin endpoint uses, so the panel can
// never show a number the next purchase would not charge.
func (m *Module) renderEditor(ctx context.Context, req menu.Request) (menu.Fragment, error) {
	cfg, err := m.repo.Config(ctx)
	if err != nil {
		return menu.Fragment{}, err
	}
	page := ui.PageOf(req.Slug)
	start, end, pages, slots := ui.PageBand(req.Screen0.ListSlots, req.Screen0.Size, len(adminCatalog), page)

	items := make([]ui.Item, 0, end-start+4)
	for i, entry := range adminCatalog[start:end] {
		value := adminValue(cfg, entry.Key)
		items = append(items, ui.Item{
			Slot:     slots[i],
			Key:      listPrefix + entry.Key,
			Material: entry.Material,
			Name:     "&f&l" + entry.Label,
			Lore: []string{
				"&7Hoje: &f" + adminDisplay(entry, value),
				"&7Faixa: &f" + strconv.FormatInt(entry.Min, 10) + " &7a &f" + strconv.FormatInt(entry.Max, 10),
				"&7Padrão: &f" + adminDisplay(entry, entry.Def),
				"",
				"&eClique para editar.",
			},
			Amount: 1,
		})
	}
	items = append(items, ui.Pager(page, pages, Screen)...)
	return menu.Fragment{Items: items}, nil
}

/* ----------------------------------------------------------------- actions */

func (m *Module) Actions() map[string]menu.ActionHandler {
	return map[string]menu.ActionHandler{
		ActionEdit: m.ask,
		ActionPage: m.turnPage,
	}
}

func (m *Module) Prompts() map[string]menu.ActionHandler {
	return map[string]menu.ActionHandler{
		PromptEdit: m.answer,
	}
}

// ResolveKey recognizes the derived rows and the pager before the database is
// consulted: the catalogue lives in Go, not in `screen_items`.
func (*Module) ResolveKey(_ context.Context, key string, _ menu.Request) (ui.Action, bool) {
	if ref, ok := strings.CutPrefix(key, listPrefix); ok {
		return ui.Action{Type: ActionEdit, Ref: ref}, true
	}
	switch key {
	case Screen + ".page.prev", Screen + ".page.next":
		delta := 1
		if strings.HasSuffix(key, ".prev") {
			delta = -1
		}
		return ui.Action{Type: ActionPage, Ref: fmt.Sprintf("%d", delta)}, true
	}
	return ui.Action{}, false
}

func (*Module) Placeholders(context.Context, menu.Request) (map[string]string, error) {
	return nil, nil
}

func (m *Module) turnPage(ctx context.Context, req menu.Request, action ui.Action) (ui.Result, []cqrs.Event, error) {
	delta := 1
	if action.Ref == "-1" {
		delta = -1
	}
	page := ui.PageOf(req.Slug) + delta
	if page < 1 {
		page = 1
	}
	rendered, err := req.Render(ctx, adminScreenID(page))
	if err != nil {
		return ui.Result{}, nil, err
	}
	return ui.Result{OK: true, Open: &rendered}, nil, nil
}

func adminScreenID(page int) string {
	if page <= 1 {
		return Screen
	}
	return fmt.Sprintf("%s:%d", Screen, page)
}

// ask opens the chat question with the current value pre-filled.
func (m *Module) ask(ctx context.Context, req menu.Request, action ui.Action) (ui.Result, []cqrs.Event, error) {
	if !req.Admin {
		return refused("&cSó para admins."), nil, nil
	}
	entry, known := adminCatalogByKey[action.Ref]
	if !known {
		return refused("&cEsse ajuste não existe."), nil, nil
	}
	cfg, err := m.repo.Config(ctx)
	if err != nil {
		return ui.Result{}, nil, err
	}
	value := adminValue(cfg, entry.Key)
	return ui.Result{OK: true, Prompt: &ui.Prompt{
		ID:    PromptEdit + ":" + entry.Key,
		Title: "Novo valor",
		Value: value,
		Text: fmt.Sprintf("&7%s&7: hoje &f%s&7. Digite o novo valor &f(%s a %s)&7.",
			entry.Label, adminDisplay(entry, value),
			strconv.FormatInt(entry.Min, 10), strconv.FormatInt(entry.Max, 10)),
	}}, nil, nil
}

// answer validates and writes the typed number, then re-renders the same
// screen so the admin sees the new value immediately. The plugin's periodic
// config sync picks it up in seconds, with no deploy and no restart.
func (m *Module) answer(ctx context.Context, req menu.Request, action ui.Action) (ui.Result, []cqrs.Event, error) {
	if !req.Admin {
		return refused("&cSó para admins."), nil, nil
	}
	entry, known := adminCatalogByKey[action.Ref]
	if !known {
		return refused("&cEsse ajuste não existe."), nil, nil
	}
	raw := strings.TrimSpace(action.Text)
	value, ok := parseAdminSetting(entry, raw)
	if !ok {
		return refused(fmt.Sprintf("&cValor inválido. Use um número entre %s e %s.",
			strconv.FormatInt(entry.Min, 10), strconv.FormatInt(entry.Max, 10))), nil, nil
	}
	if err := m.repo.SetSetting(ctx, entry.Key, raw); err != nil {
		return ui.Result{}, nil, err
	}
	rendered, err := req.Render(ctx, req.Screen)
	if err != nil {
		return ui.Result{}, nil, err
	}
	return ui.Result{
		OK:   true,
		Open: &rendered,
		Message: fmt.Sprintf("&a%s &fagora é %s&a.", entry.Label,
			adminDisplay(entry, value)),
	}, nil, nil
}

func refused(message string) ui.Result {
	return ui.Result{OK: false, Message: message}
}
