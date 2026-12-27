package changelog

import (
	"context"
	"encoding/base64"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/domain/menu"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/shared/cqrs"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/shared/ui"
)

// listLimit caps the history shown on the admin screen. The board only ever
// shows the newest entry; older entries remain browseable without loading an
// unbounded table.
const listLimit = 200

// Module plugs the changelog into the screen kernel and serves the board route.
type Module struct {
	repo  *Repo
	flags menu.Flags
	now   func() time.Time
}

// NewModule wires the repository, the switchboard and the clock.
func NewModule(repo *Repo, flags menu.Flags, now func() time.Time) *Module {
	if now == nil {
		now = time.Now
	}
	return &Module{repo: repo, flags: flags, now: now}
}

func (*Module) Name() string { return Name }

func (m *Module) Renderers() map[string]menu.Renderer {
	return map[string]menu.Renderer{
		Screen: m.renderAdmin,
	}
}

func (m *Module) Actions() map[string]menu.ActionHandler {
	return map[string]menu.ActionHandler{
		ActionNew: m.askTitle,
	}
}

func (m *Module) Prompts() map[string]menu.ActionHandler {
	return map[string]menu.ActionHandler{
		PromptTitle: m.answerTitle,
		PromptBody:  m.answerBody,
	}
}

// ResolveKey recognizes the derived rows and the pager arrows before the
// database is consulted.
func (*Module) ResolveKey(_ context.Context, key string, req menu.Request) (ui.Action, bool) {
	if strings.HasPrefix(key, ItemKeyPrefix) {
		return ui.Action{Type: "message", Text: "&7Esse aviso é só leitura."}, true
	}
	if key == Screen+".page.prev" || key == Screen+".page.next" {
		page := ui.PageOf(req.Slug)
		if strings.HasSuffix(key, ".prev") {
			page--
		} else {
			page++
		}
		if page < 1 {
			page = 1
		}
		target := Screen
		if page > 1 {
			target = fmt.Sprintf("%s:%d", Screen, page)
		}
		return ui.Action{Type: "open", Screen: target}, true
	}
	return ui.Action{}, false
}

func (*Module) Placeholders(context.Context, menu.Request) (map[string]string, error) {
	return nil, nil
}

/* ---------------------------------------------------------------- renderer */

// renderAdmin draws the published entries newest first. The publishing form is
// the seed button; the list and the empty state are derived here.
func (m *Module) renderAdmin(ctx context.Context, req menu.Request) (menu.Fragment, error) {
	slots := listSlots(req.Screen0)
	entries, err := m.repo.List(ctx, listLimit)
	if err != nil {
		return menu.Fragment{}, err
	}
	if len(entries) == 0 {
		return menu.Fragment{Items: []ui.Item{centeredNote(slots,
			ItemKeyPrefix+"empty",
			"&f&lNenhum aviso ainda",
			"&7Publique o primeiro aviso com",
			"&fPublicar aviso&7.",
			"",
			"&8O mural no mundo mostra sempre",
			"&8a entrada mais recente.")}}, nil
	}
	page := ui.PageOf(req.Slug)
	start, end, pages, band := ui.PageBand(slots, req.Screen0.Size, len(entries), page)
	if page > pages {
		page = pages
	}
	if page < 1 {
		page = 1
	}
	items := make([]ui.Item, 0, end-start+len(ui.Pager(page, pages, Screen)))
	for i, entry := range entries[start:end] {
		items = append(items, entryRow(band[i], entry))
	}
	items = append(items, ui.Pager(page, pages, Screen)...)
	return menu.Fragment{Items: items}, nil
}

func entryRow(slot int, entry Entry) ui.Item {
	lore := make([]string, 0, 8)
	body := strings.TrimSpace(entry.Body)
	if body != "" {
		for _, line := range strings.Split(body, "\n") {
			if strings.TrimSpace(line) == "" {
				lore = append(lore, "")
				continue
			}
			lore = append(lore, "&7"+strings.TrimRight(line, " "))
		}
	}
	if len(lore) > 0 {
		lore = append(lore, "")
	}
	lore = append(lore, "&8"+entry.CreatedAt.In(ui.Brazil).Format("02/01/2006 15:04"))
	if strings.TrimSpace(entry.AuthorName) != "" {
		lore = append(lore, "&8por &7"+entry.AuthorName)
	}
	return ui.Item{
		Slot:     slot,
		Key:      ItemKeyPrefix + strconv.FormatInt(entry.ID, 10),
		Material: "WRITABLE_BOOK",
		Name:     "&f&l" + entry.Title,
		Lore:     lore,
		Amount:   1,
	}
}

/* ----------------------------------------------------------------- actions */

// askTitle starts the two-prompt publishing flow: title first, body second.
func (*Module) askTitle(_ context.Context, req menu.Request, _ ui.Action) (ui.Result, []cqrs.Event, error) {
	if !req.Admin {
		return denied("&cSó o admin publica avisos."), nil, nil
	}
	return ui.Result{
		OK:    true,
		Close: true,
		Prompt: &ui.Prompt{
			ID:   PromptTitle,
			Text: "&eDigite o título do aviso (ou 'cancelar'):",
		},
	}, nil, nil
}

// answerTitle stores nothing yet: it carries the title in the second prompt's
// id and asks for the body. The API keeps no state between question and answer,
// and the anvil prompt is single-line, so the title travels in the Ref.
func (*Module) answerTitle(_ context.Context, req menu.Request, action ui.Action) (ui.Result, []cqrs.Event, error) {
	if !req.Admin {
		return denied("&cSó o admin publica avisos."), nil, nil
	}
	title := oneLine(action.Text)
	if title == "" || strings.EqualFold(title, "cancelar") {
		return ui.Result{OK: true, Message: "&7Nada foi publicado."}, nil, nil
	}
	if utf8.RuneCountInString(title) > MaxTitleRunes {
		return ui.Result{
			OK:    true,
			Close: true,
			Prompt: &ui.Prompt{
				ID:   PromptTitle,
				Text: fmt.Sprintf("&cO título passa de %d caracteres. Digite outro (ou 'cancelar'):", MaxTitleRunes),
			},
		}, nil, nil
	}
	encoded := base64.RawURLEncoding.EncodeToString([]byte(title))
	return ui.Result{
		OK:    true,
		Close: true,
		Prompt: &ui.Prompt{
			ID:   PromptBody + ":" + encoded,
			Text: fmt.Sprintf("&eDigite o texto do aviso &f%s&e (ou 'cancelar'):", title),
		},
	}, nil, nil
}

// answerBody stores the entry after checking the admin flag again and returning
// to the admin screen with the freshly published list.
func (m *Module) answerBody(ctx context.Context, req menu.Request, action ui.Action) (ui.Result, []cqrs.Event, error) {
	if !req.Admin {
		return denied("&cSó o admin publica avisos."), nil, nil
	}
	body := strings.TrimSpace(action.Text)
	if body == "" || strings.EqualFold(body, "cancelar") {
		return ui.Result{OK: true, Message: "&7Nada foi publicado."}, nil, nil
	}
	title, ok := decodeTitle(action.Ref)
	if !ok {
		return denied("&cTítulo inválido. Comece de novo."), nil, nil
	}
	if utf8.RuneCountInString(body) > MaxBodyRunes {
		return denied(fmt.Sprintf("&cO texto passa de %d caracteres. Comece de novo.", MaxBodyRunes)), nil, nil
	}
	if _, err := m.repo.Add(ctx, title, body, req.Player.UUID, req.Player.Name); err != nil {
		return ui.Result{}, nil, err
	}
	rendered, err := req.Render(ctx, Screen)
	if err != nil {
		return ui.Result{}, nil, err
	}
	return ui.Result{
		OK:      true,
		Message: "&aAviso publicado no mural.",
		Open:    &rendered,
	}, nil, nil
}

/* ------------------------------------------------------------------- board */

// Latest answers the plugin's board poll with the newest entry only.
func (m *Module) Latest(ctx context.Context) (Snapshot, error) {
	if m.flags != nil {
		on, err := m.flags.EnabledModule(ctx, Name)
		if err == nil && !on {
			return Snapshot{}, nil
		}
	}
	entry, ok, err := m.repo.Latest(ctx)
	if err != nil {
		return Snapshot{}, err
	}
	if !ok {
		return Snapshot{}, nil
	}
	return Snapshot{Latest: &entry}, nil
}

/* ------------------------------------------------------------------ helpers */

func listSlots(screen ui.Screen) []int {
	if len(screen.ListSlots) > 0 {
		return screen.ListSlots
	}
	return ui.DefaultListSlots(screen.Size)
}

func centeredNote(slots []int, key, name string, lore ...string) ui.Item {
	slot := 22
	if len(slots) > 0 {
		slot = slots[len(slots)/2]
	}
	return ui.Item{
		Slot:     slot,
		Key:      key,
		Material: "PAPER",
		Name:     name,
		Lore:     lore,
		Amount:   1,
	}
}

func denied(message string) ui.Result {
	return ui.Result{OK: false, Message: message}
}

func oneLine(text string) string {
	return strings.Join(strings.Fields(strings.TrimSpace(text)), " ")
}

func decodeTitle(ref string) (string, bool) {
	raw, err := base64.RawURLEncoding.DecodeString(strings.TrimSpace(ref))
	if err != nil {
		return "", false
	}
	title := oneLine(string(raw))
	if title == "" || utf8.RuneCountInString(title) > MaxTitleRunes {
		return "", false
	}
	return title, true
}
