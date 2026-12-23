package ndscommon

import (
	"context"
	"fmt"
	"strings"

	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/domain/menu"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/shared/cqrs"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/shared/ui"
)

// The screen the admin opens from `ndsa`. It is a normal admin screen with a
// derived list: one row per catalogue entry, paginated like the icon editor.
const (
	// Screen is the template id. The page lives in the slug (`admin_mounts:2`),
	// exactly like every other list of the server.
	Screen = "admin_mounts"

	// listPrefix is the click key of one row: `ndscommon.set.<key>`. The row is
	// derived from the catalogue, never stored in `screen_items`, so a new
	// number needs no database edit and no slot can go stale.
	listPrefix = "ndscommon.set."

	// ActionEdit asks in chat for the new value.
	ActionEdit = "ndscommon_edit_ask"
	// ActionPage turns the ‹ › arrows into screen ids.
	ActionPage = "ndscommon_page"
	// PromptEdit comes back with the typed answer. The row key rides after the
	// colon; the kernel splits it into Type + Ref.
	PromptEdit = "ndscommon_edit"
)

// Module plugs the mount numbers into the screen kernel.
type Module struct {
	repo *Repo
}

// NewModule wires the repository.
func NewModule(repo *Repo) *Module {
	return &Module{repo: repo}
}

func (*Module) Name() string { return "ndscommon" }

/* --------------------------------------------------------------- renderers */

func (m *Module) Renderers() map[string]menu.Renderer {
	return map[string]menu.Renderer{
		Screen: m.renderEditor,
	}
}

// renderEditor draws one page of the catalogue. The value shown is the one the
// database holds NOW — the same read the endpoint serves the plugin — so the
// screen cannot show a number the next click would not use.
func (m *Module) renderEditor(ctx context.Context, req menu.Request) (menu.Fragment, error) {
	values, err := m.repo.Values(ctx)
	if err != nil {
		return menu.Fragment{}, err
	}
	page := ui.PageOf(req.Slug)
	start, end, pages, slots := ui.PageBand(req.Screen0.ListSlots, req.Screen0.Size, len(catalog), page)

	items := make([]ui.Item, 0, end-start+4)
	for i, entry := range catalog[start:end] {
		value := values[Prefix+entry.Key]
		items = append(items, ui.Item{
			Slot:     slots[i],
			Key:      listPrefix + entry.Key,
			Material: entry.Material,
			Name:     "&f&l" + entry.Label,
			Lore: []string{
				"&7Hoje: &f" + display(entry, value),
				"&7Faixa: &f" + number(entry, entry.Min) + " &7a &f" + number(entry, entry.Max),
				"&7Padrão: &f" + display(entry, entry.Def),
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

// ResolveKey recognizes the derived rows before the database is consulted: the
// catalogue lives in Go, not in `screen_items`.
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

// turnPage rebuilds the screen id for the adjacent page, keeping the catalogue
// order. No navigation state is stored anywhere.
func (m *Module) turnPage(ctx context.Context, req menu.Request, action ui.Action) (ui.Result, []cqrs.Event, error) {
	delta := 1
	if action.Ref == "-1" {
		delta = -1
	}
	page := ui.PageOf(req.Slug) + delta
	if page < 1 {
		page = 1
	}
	rendered, err := req.Render(ctx, screenID(page))
	if err != nil {
		return ui.Result{}, nil, err
	}
	return ui.Result{OK: true, Open: &rendered}, nil, nil
}

func screenID(page int) string {
	if page <= 1 {
		return Screen
	}
	return fmt.Sprintf("%s:%d", Screen, page)
}

// ask opens the chat question with the value in force pre-filled: confirming
// keeps it, editing is the rare case. The range is in the sentence, so the
// admin does not need to remember the bound.
func (m *Module) ask(ctx context.Context, req menu.Request, action ui.Action) (ui.Result, []cqrs.Event, error) {
	if !req.Admin {
		return refused("&cSó para admins."), nil, nil
	}
	entry, known := catalogByKey[action.Ref]
	if !known {
		return refused("&cEsse ajuste não existe."), nil, nil
	}
	value, _, err := m.repo.Value(ctx, entry.Key)
	if err != nil {
		return ui.Result{}, nil, err
	}
	return ui.Result{OK: true, Prompt: &ui.Prompt{
		ID:    PromptEdit + ":" + entry.Key,
		Title: "Novo valor",
		Value: value,
		Text: fmt.Sprintf("&7%s&7: hoje &f%s&7. Digite o novo valor &f(%s a %s)&7.",
			entry.Label, display(entry, value),
			number(entry, entry.Min), number(entry, entry.Max)),
	}}, nil, nil
}

// answer validates and writes the typed number, then re-renders the SAME
// screen, so the admin sees the new value immediately. The plugin sees it on
// its next sync (seconds), with no deploy and no restart.
func (m *Module) answer(ctx context.Context, req menu.Request, action ui.Action) (ui.Result, []cqrs.Event, error) {
	if !req.Admin {
		return refused("&cSó para admins."), nil, nil
	}
	entry, known := catalogByKey[action.Ref]
	if !known {
		return refused("&cEsse ajuste não existe."), nil, nil
	}
	raw := strings.TrimSpace(action.Text)
	if _, ok := parse(entry, raw); !ok {
		return refused(fmt.Sprintf("&cValor inválido. Use um número entre %s e %s.",
			number(entry, entry.Min), number(entry, entry.Max))), nil, nil
	}
	if err := m.repo.Set(ctx, entry.Key, raw); err != nil {
		return ui.Result{}, nil, err
	}
	rendered, err := req.Render(ctx, req.Screen)
	if err != nil {
		return ui.Result{}, nil, err
	}
	values, err := m.repo.Values(ctx)
	if err != nil {
		return ui.Result{}, nil, err
	}
	return ui.Result{
		OK:   true,
		Open: &rendered,
		Message: fmt.Sprintf("&a%s &fagora é %s&a.", entry.Label,
			display(entry, values[Prefix+entry.Key])),
	}, nil, nil
}

func refused(message string) ui.Result {
	return ui.Result{OK: false, Message: message}
}
