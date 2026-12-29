package domainconfig

import (
	"context"
	"fmt"
	"strings"

	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/domain/menu"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/shared/cqrs"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/shared/ui"
)

// Screen constants for the central domain editor plugged into /ndsa.
const (
	Screen = "admin_domain"

	listPrefix = "domain.set."

	ActionEdit = "domain_edit_ask"
	ActionPage = "domain_page"
	PromptEdit = "domain_edit"
)

// Module plugs the domain catalogue into the menu kernel.
type Module struct {
	repo *Repo
}

// NewModule wires the repository.
func NewModule(repo *Repo) *Module { return &Module{repo: repo} }

func (*Module) Name() string { return "domain" }

func (m *Module) Renderers() map[string]menu.Renderer {
	return map[string]menu.Renderer{Screen: m.renderEditor}
}

func (m *Module) renderEditor(ctx context.Context, req menu.Request) (menu.Fragment, error) {
	settings, _, err := m.repo.Resolve(ctx)
	if err != nil {
		return menu.Fragment{}, err
	}
	page := ui.PageOf(req.Slug)
	start, end, pages, slots := ui.PageBand(req.Screen0.ListSlots, req.Screen0.Size, len(catalog), page)

	items := make([]ui.Item, 0, end-start+4)
	for i, entry := range catalog[start:end] {
		value := settings[entry.Key]
		items = append(items, ui.Item{
			Slot:     slots[i],
			Key:      listPrefix + entry.Key,
			Material: entry.Material,
			Name:     "&f&l" + entry.Label,
			Lore: []string{
				"&8" + entry.Group,
				"&7Hoje: &f" + display(entry, value),
				"&7Faixa: &f" + boundsText(entry),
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

func (m *Module) Actions() map[string]menu.ActionHandler {
	return map[string]menu.ActionHandler{
		ActionEdit: m.ask,
		ActionPage: m.turnPage,
	}
}

func (m *Module) Prompts() map[string]menu.ActionHandler {
	return map[string]menu.ActionHandler{PromptEdit: m.answer}
}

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
	text := fmt.Sprintf("&7%s &8(%s)&7: hoje &f%s&7. Digite o novo valor &f(%s)&7.",
		entry.Label, entry.Group, display(entry, value), boundsText(entry))
	return ui.Result{OK: true, Prompt: &ui.Prompt{
		ID:    PromptEdit + ":" + entry.Key,
		Title: "Novo valor",
		Value: value,
		Text:  text,
	}}, nil, nil
}

func (m *Module) answer(ctx context.Context, req menu.Request, action ui.Action) (ui.Result, []cqrs.Event, error) {
	if !req.Admin {
		return refused("&cSó para admins."), nil, nil
	}
	entry, known := catalogByKey[action.Ref]
	if !known {
		return refused("&cEsse ajuste não existe."), nil, nil
	}
	value, ok := canonical(entry, strings.TrimSpace(action.Text))
	if !ok {
		if entry.Kind == KindBoolean {
			return refused("&cValor inválido. Use &fsim&c ou &fnao&c."), nil, nil
		}
		return refused(fmt.Sprintf("&cValor inválido. Use um número entre %s.", boundsText(entry))), nil, nil
	}
	if err := m.repo.Set(ctx, entry.Key, value); err != nil {
		return ui.Result{}, nil, err
	}
	rendered, err := req.Render(ctx, req.Screen)
	if err != nil {
		return ui.Result{}, nil, err
	}
	return ui.Result{
		OK:      true,
		Open:    &rendered,
		Message: fmt.Sprintf("&a%s &fagora é %s&a.", entry.Label, display(entry, value)),
	}, nil, nil
}

func refused(message string) ui.Result {
	return ui.Result{OK: false, Message: message}
}
