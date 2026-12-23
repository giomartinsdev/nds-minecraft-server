// Package poll plugs enquetes into the screen kernel.
package poll

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/domain/menu"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/shared/cqrs"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/shared/errs"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/shared/ui"
)

// Keys the service draws and the database does not store.
//
// They are the click contract: the plugin returns the key, and the service must
// know what it does without a row in `screen_items`. An option or a poll row
// does not exist in the database as an item because the list is derived on every
// render.
const (
	// PollItemPrefix + slug is one row of the poll list.
	PollItemPrefix = "poll.item."
	// AdminItemPrefix + slug is one row of the admin polls panel. The panel is
	// the screen `admin_polls` — the hub at `admin` is static.
	AdminItemPrefix = "admin_polls.item."
	// OptionPrefix + option id is one option of a poll.
	OptionPrefix = "poll.opt."

	// PromptTitle asks for the name of a new poll. A chest has no text field, so
	// the menu closes and the answer arrives as chat text.
	PromptTitle = "poll_title"
	// PromptOption asks for the label of a new option.
	PromptOption = "poll_option"
	// PromptDelete asks for the typed word that erases the poll. A destructive
	// action does not get a one-click button: the same click that deletes a fake
	// poll deletes a real one, and there is no undo.
	PromptDelete = "poll_delete"

	// maxTitleLength is what fits an item name without wrapping.
	maxTitleLength = 48
	// maxOptionLength is what fits an option label without wrapping.
	maxOptionLength = 32
)

// Module plugs polls into the screen kernel.
type Module struct {
	repo *Repo
	// now is injectable so a test can freeze the clock.
	now func() time.Time
}

// NewModule wires the repository.
func NewModule(repo *Repo, now func() time.Time) *Module {
	if now == nil {
		now = time.Now
	}
	return &Module{repo: repo, now: now}
}

func (*Module) Name() string { return "poll" }

/* --------------------------------------------------------------- renderers */

func (m *Module) Renderers() map[string]menu.Renderer {
	return map[string]menu.Renderer{
		"polls":       m.renderList,
		"poll":        m.renderPoll,
		"admin_polls": m.renderAdmin,
	}
}

// pollSlug splits the poll screen slug into the poll slug and the page:
//
//	"<slug>"        page 1
//	"<slug>:2"      page 2
//
// A poll slug never contains a colon, so the parse is unambiguous. The page
// travels in the id for the same reason the pager arrows work: the API stores
// no navigation state between two clicks.
func pollSlug(slug string) (string, int) {
	if i := strings.LastIndex(slug, ":"); i >= 0 {
		return slug[:i], ui.PageOf(slug[i+1:])
	}
	return slug, 1
}

// bumpPollSlug rebuilds the screen id of the ADJACENT page of ONE poll.
func bumpPollSlug(slug string, delta int) string {
	id, page := pollSlug(slug)
	page += delta
	if page < 1 {
		page = 1
	}
	return fmt.Sprintf("%s:%d", id, page)
}

// renderList draws one item per poll. The lore carries the state (owner,
// options, deadline) so the player can decide before opening. The list
// paginates: the page travels in the screen id (`polls` or `polls:<n>`), and
// the pager arrows are derived items whose keys resolve back into the next
// page's id.
func (m *Module) renderList(ctx context.Context, req menu.Request) (menu.Fragment, error) {
	polls, err := m.repo.List(ctx)
	if err != nil {
		return menu.Fragment{}, err
	}
	now := m.now()
	page := ui.PageOf(req.Slug)
	start, end, pages, slots := ui.PageBand(req.Screen0.ListSlots, req.Screen0.Size, len(polls), page)
	pageItems := polls[start:end]

	items := make([]ui.Item, 0, len(pageItems)+2)
	for i, poll := range pageItems {
		lore := []string{
			"&7Criada por &f" + poll.OwnerName,
			fmt.Sprintf("&7Opções: &f%d", poll.Options),
			"&7" + deadlineText(poll, now),
		}
		if poll.Ended(now) {
			lore = append(lore, "&8Encerrada — dá para ver o resultado.")
		}
		items = append(items, ui.Item{
			Slot:     slots[i],
			Key:      PollItemPrefix + poll.Slug,
			Material: "EMERALD",
			Name:     poll.Title,
			Lore:     lore,
			Amount:   1,
			// An open poll glows; a closed one must not call attention.
			Glow: !poll.Ended(now),
		})
	}
	items = append(items, ui.Pager(page, pages, "polls")...)
	return menu.Fragment{Items: items}, nil
}

// renderPoll draws one option per item, with the live count in the lore, over
// the whole list band. The owner (or an admin) also gets the management row
// drawn over the glass at 46/47/48/49/50 — for anybody else those stay glass,
// which is how a poll never shows controls that are not yours.
func (m *Module) renderPoll(ctx context.Context, req menu.Request) (menu.Fragment, error) {
	poll, err := m.repo.Get(ctx, pollSlugOf(req))
	if errors.Is(err, errs.ErrNotFound) {
		// The poll was deleted while the menu was open: an empty poll is
		// better than an error box.
		return menu.Fragment{}, nil
	}
	if err != nil {
		return menu.Fragment{}, err
	}

	now := m.now()
	// Results visible means the COUNT and the NAMES. Suspense hides both until
	// the poll ends — showing who voted would leak the count one name at a time.
	showResults := !poll.HideResults || poll.Ended(now)
	// Results visible means sorted by votes — the count AND the order are both
	// public. Suspense falls back to the insertion position: ordering by votes
	// would give the result away.
	options, err := m.repo.Options(ctx, poll.Slug, !poll.HideResults)
	if err != nil {
		return menu.Fragment{}, err
	}
	// One read for the whole page, and only when the names are public at all.
	var voters map[string][]string
	if showResults {
		if voters, err = m.repo.Voters(ctx, poll.Slug); err != nil {
			return menu.Fragment{}, err
		}
	}
	myVote, _ := m.repo.VoteOf(ctx, poll.Slug, req.Player.UUID)

	page := ui.PageOf(pageOf(req.Slug))
	start, end, pages, slots := ui.PageBand(req.Screen0.ListSlots, req.Screen0.Size, len(options), page)
	pageItems := options[start:end]

	items := make([]ui.Item, 0, len(pageItems)+6)
	for i, option := range pageItems {
		lore := []string{}
		switch {
		case !showResults:
			// Suspense: no count, no ordering by votes and no names. The player
			// still sees whom they voted for and can change it.
			lore = append(lore, "&8Contagem em segredo", "")
		default:
			// Once it ended the result is public: hiding forever would make no
			// sense, and the count is what the players waited for.
			lore = append(lore, fmt.Sprintf("&7Votos: &f%d", option.Votes))
			lore = append(lore, votersLore(voters[option.ID])...)
		}
		if myVote == option.ID {
			lore = append(lore, "", "&a✔ Seu voto")
		}
		if poll.Ended(now) && myVote != option.ID {
			lore = append(lore, "&8Encerrada.")
		}
		items = append(items, ui.Item{
			Slot:     slots[i],
			Key:      OptionPrefix + option.ID,
			Material: "PAPER",
			Name:     option.Label,
			Lore:     lore,
			Amount:   1,
			// Glow marks the option THIS player voted for: feedback that does
			// not require opening anything.
			Glow: myVote == option.ID,
		})
	}

	if canManage(req, poll) {
		items = append(items, m.ownerRow(poll, now)...)
	}
	items = append(items, ui.Pager(page, pages, "poll")...)
	return menu.Fragment{Items: items}, nil
}

// votersShown is how many names an option's tooltip lists before folding the
// rest into one line. A poll of a hundred voters must not become a wall of text
// the player cannot read — the count is already in the line above.
const votersShown = 10

// votersLore is the "quem votou" block of one option. Empty is a fact, not a
// reason to print nothing: "Ninguém votou ainda" is what tells the owner their
// poll has no traction.
func votersLore(names []string) []string {
	if len(names) == 0 {
		return []string{"", "&8Ninguém votou ainda."}
	}
	out := []string{"", "&7Quem votou:"}
	for i, name := range names {
		if i == votersShown {
			out = append(out, fmt.Sprintf("&8e mais %d", len(names)-i))
			break
		}
		out = append(out, "&f"+name)
	}
	return out
}

// ownerRow draws the five controls only the owner (or an admin) sees. They sit
// at the fixed slots 46/47/48/49/50 over the seed's glass: a poll whose viewer is
// not the owner shows glass there, never a hole.
func (m *Module) ownerRow(poll Poll, now time.Time) []ui.Item {
	// 46: one prompt away from a new option.
	add := ui.Item{
		Slot:     46,
		Key:      "poll.add",
		Material: "WRITABLE_BOOK",
		Name:     "&a&lAdicionar opção",
		Lore: []string{
			"&7Digite no chat o texto da",
			"&7opção nova.",
			"",
			"&eClique para adicionar.",
		},
		Amount: 1,
	}
	// 47: one slot, one control — the meaning changes with the state. The name
	// says the STATE ("visível"/"escondida"); the lore offers the action.
	hide := ui.Item{
		Slot:     47,
		Key:      "poll.hide",
		Material: "LIME_DYE",
		Name:     "&a&lContagem visível",
		Lore: []string{
			"&7Todos veem os votos de",
			"&7cada opção.",
			"",
			"&eClique para esconder.",
		},
		Amount: 1,
	}
	if poll.HideResults {
		hide.Material = "GRAY_DYE"
		hide.Name = "&e&lContagem escondida"
		hide.Lore = []string{
			"&7Ninguém vê os números nem a",
			"&7ordem até você mostrar.",
			"",
			"&eClique para mostrar a contagem.",
		}
	}
	// 48/50: extending ADDS time on top of the current deadline — a poll that
	// ends tomorrow and gains "+7 dias" ends in eight days, never sooner.
	day := ui.Item{
		Slot:     48,
		Key:      "poll.extend.24h",
		Material: "CLOCK",
		Name:     "&e&lPrazo: +1 dia",
		Lore: []string{
			"&7Soma 24 horas ao prazo.",
			"&7" + deadlineText(poll, now),
			"",
			"&eClique para estender.",
		},
		Amount: 1,
	}
	week := ui.Item{
		Slot:     50,
		Key:      "poll.extend.168h",
		Material: "CLOCK",
		Name:     "&e&lPrazo: +7 dias",
		Lore: []string{
			"&7Soma 7 dias ao prazo.",
			"&7" + deadlineText(poll, now),
			"",
			"&eClique para estender.",
		},
		Amount: 1,
	}
	// 49: the destructive one, in the same row as the others. It asks in chat
	// before doing anything — one stray click must not erase a vote.
	del := ui.Item{
		Slot:     49,
		Key:      "poll.delete",
		Material: "RED_DYE",
		Name:     "&c&lApagar enquete",
		Lore: []string{
			"&7Apaga a enquete, as opções",
			"&7e os votos. Não tem volta.",
			"",
			"&cClique para apagar.",
		},
		Amount: 1,
	}
	return []ui.Item{add, hide, day, week, del}
}

// renderAdmin draws one row per poll, for moderation: clicking opens the poll
// with the owner's controls (the admin badge counts as ownership inside it).
func (m *Module) renderAdmin(ctx context.Context, req menu.Request) (menu.Fragment, error) {
	polls, err := m.repo.List(ctx)
	if err != nil {
		return menu.Fragment{}, err
	}
	now := m.now()
	page := ui.PageOf(req.Slug)
	start, end, pages, slots := ui.PageBand(req.Screen0.ListSlots, req.Screen0.Size, len(polls), page)

	items := make([]ui.Item, 0, end-start+2)
	for i, poll := range polls[start:end] {
		items = append(items, ui.Item{
			Slot:     slots[i],
			Key:      AdminItemPrefix + poll.Slug,
			Material: "EMERALD",
			Name:     poll.Title,
			Lore: []string{
				"&7Dono: &f" + poll.OwnerName,
				fmt.Sprintf("&7Opções: &f%d", poll.Options),
				"&7" + deadlineText(poll, now),
				"",
				"&eClique para abrir como dono.",
			},
			Amount: 1,
		})
	}
	items = append(items, ui.Pager(page, pages, "admin_polls")...)
	return menu.Fragment{Items: items}, nil
}

/* ---------------------------------------------------------------- actions */

func (m *Module) Actions() map[string]menu.ActionHandler {
	return map[string]menu.ActionHandler{
		"poll_create":     m.create,
		"poll_vote":       m.vote,
		"poll_add_option": m.addOption,
		"poll_hide":       m.toggleHide,
		"poll_extend":     m.extend,
		"poll_delete":     m.askDelete,
	}
}

func (m *Module) Prompts() map[string]menu.ActionHandler {
	return map[string]menu.ActionHandler{
		PromptTitle:  m.createFromTitle,
		PromptOption: m.addOptionFromText,
		PromptDelete: m.deleteFromText,
	}
}

// create asks for the title. A chest cannot take text, so the menu closes and
// the next chat line comes back as the PromptTitle prompt.
func (m *Module) create(_ context.Context, req menu.Request, _ ui.Action) (ui.Result, []cqrs.Event, error) {
	// The prompt answer must know WHERE it came from: the polls list and the
	// admin panel both offer create, and the answer reopens the screen it
	// started on.
	return ui.Result{
		OK:    true,
		Close: true,
		Prompt: &ui.Prompt{
			ID:    PromptTitle,
			Title: "Nome da enquete",
			Text:  "&eDigite no chat o nome da sua enquete (ou 'cancelar'):",
		},
	}, nil, nil
}

// createFromTitle is the answer to PromptTitle. ANY player can create: the
// creator becomes the owner and manages the poll inside itself.
func (m *Module) createFromTitle(ctx context.Context, req menu.Request, action ui.Action) (ui.Result, []cqrs.Event, error) {
	title := strings.TrimSpace(action.Text)
	if title == "" || strings.EqualFold(title, "cancelar") {
		return ui.Result{OK: true, Message: "&7Nada foi criado."}, nil, nil
	}
	if len([]rune(title)) > maxTitleLength {
		return denied(fmt.Sprintf("&cNome longo demais (máximo %d caracteres).", maxTitleLength)), nil, nil
	}

	created, err := m.repo.Create(ctx, title, req.Player.UUID, req.Player.Name)
	if err != nil {
		return ui.Result{}, nil, err
	}
	events := []cqrs.Event{PollCreated{
		Slug:      created.Slug,
		Title:     created.Title,
		OwnerUUID: created.OwnerUUID,
		At:        m.now(),
	}}

	// Straight into the new poll: the owner's next step is always "add the
	// options", which lives inside the poll itself.
	rendered, err := req.Render(ctx, "poll:"+created.Slug)
	if err != nil {
		return ui.Result{}, nil, err
	}
	return ui.Result{
		OK:      true,
		Message: fmt.Sprintf("&aEnquete criada: &f%s&a.", ui.StripColors(created.Title)),
		Sound:   ui.SoundCreate,
		Open:    &rendered,
	}, events, nil
}

// vote records the vote on one option. Changing your mind IS voting again:
// clicking another option moves the vote, so there is no "clear vote" button.
func (m *Module) vote(ctx context.Context, req menu.Request, action ui.Action) (ui.Result, []cqrs.Event, error) {
	option, err := m.repo.OptionByID(ctx, action.Ref)
	if errors.Is(err, errs.ErrNotFound) {
		return denied("&cEssa opção não existe mais."), nil, nil
	}
	if err != nil {
		return ui.Result{}, nil, err
	}
	poll, err := m.repo.Get(ctx, option.PollSlug)
	if err != nil {
		return ui.Result{}, nil, err
	}
	// The click must belong to the poll on screen: an old id that survived in
	// the client would otherwise record a vote in another poll.
	if req.Slug != "" && pollSlugOf(req) != option.PollSlug {
		return denied("&cEssa opção não existe mais."), nil, nil
	}
	if poll.Ended(m.now()) {
		return denied("&cEssa enquete está encerrada. Não dá mais para votar."), nil, nil
	}

	changed, err := m.repo.Vote(ctx, poll.Slug, req.Player.UUID, req.Player.Name, option.ID)
	if err != nil {
		return ui.Result{}, nil, err
	}
	events := []cqrs.Event{PollVoteCast{
		PollSlug:  poll.Slug,
		OptionID:  option.ID,
		VoterUUID: req.Player.UUID,
		Changed:   changed,
		At:        m.now(),
	}}

	if !changed {
		return m.refresh(ctx, req, fmt.Sprintf("&eSeu voto já era em &f%s&e.", option.Label), events, "")
	}
	return m.refresh(ctx, req, fmt.Sprintf("&aVoto em &f%s&a registrado!", option.Label), events, ui.SoundVote)
}

// addOption asks for the label of a new option. Only the owner (or an admin)
// reaches it, and the handler re-checks: a derived key resolves for whoever
// sends it, so the permission lives here, not in the drawing.
func (m *Module) addOption(ctx context.Context, req menu.Request, _ ui.Action) (ui.Result, []cqrs.Event, error) {
	poll, err := m.repo.Get(ctx, pollSlugOf(req))
	if err != nil {
		return ui.Result{}, nil, err
	}
	if !canManage(req, poll) {
		return denied("&cSó o dono da enquete faz isso."), nil, nil
	}
	return ui.Result{
		OK:    true,
		Close: true,
		Prompt: &ui.Prompt{
			ID:    PromptOption,
			Title: "Texto da opção",
			Text:  "&eDigite no chat o texto da opção (ou 'cancelar'):",
		},
	}, nil, nil
}

// addOptionFromText is the answer to PromptOption. The poll comes from the
// screen id the prompt was asked from.
func (m *Module) addOptionFromText(ctx context.Context, req menu.Request, action ui.Action) (ui.Result, []cqrs.Event, error) {
	label := strings.TrimSpace(action.Text)
	if label == "" || strings.EqualFold(label, "cancelar") {
		return ui.Result{OK: true, Message: "&7Nada foi adicionado."}, nil, nil
	}
	if len([]rune(label)) > maxOptionLength {
		return denied(fmt.Sprintf("&cOpção longa demais (máximo %d caracteres).", maxOptionLength)), nil, nil
	}

	poll, err := m.repo.Get(ctx, pollSlugOf(req))
	if err != nil {
		return ui.Result{}, nil, err
	}
	if !canManage(req, poll) {
		return denied("&cSó o dono da enquete faz isso."), nil, nil
	}
	if poll.Ended(m.now()) {
		return denied("&cEssa enquete está encerrada. Estenda o prazo para editar."), nil, nil
	}

	option, created, err := m.repo.AddOption(ctx, poll.Slug, label)
	if err != nil {
		return ui.Result{}, nil, err
	}
	events := []cqrs.Event{OptionAdded{
		PollSlug: poll.Slug,
		OptionID: option.ID,
		Label:    option.Label,
		Created:  created,
		At:       m.now(),
	}}

	message := fmt.Sprintf("&aOpção adicionada: &f%s&a.", option.Label)
	if !created {
		message = "&eEssa opção já existia."
	}
	return m.refresh(ctx, req, message, events, "")
}

// toggleHide turns suspense on or off.
func (m *Module) toggleHide(ctx context.Context, req menu.Request, _ ui.Action) (ui.Result, []cqrs.Event, error) {
	poll, err := m.repo.Get(ctx, pollSlugOf(req))
	if err != nil {
		return ui.Result{}, nil, err
	}
	if !canManage(req, poll) {
		return denied("&cSó o dono da enquete faz isso."), nil, nil
	}
	if err := m.repo.SetHideResults(ctx, poll.Slug, !poll.HideResults); err != nil {
		return ui.Result{}, nil, err
	}
	events := []cqrs.Event{PollUpdated{
		Slug:        poll.Slug,
		HideResults: !poll.HideResults,
		EndsAt:      poll.EndsAt,
		At:          m.now(),
	}}

	message := "&aContagem escondida: ninguém vê os números até você mostrar."
	if poll.HideResults {
		message = "&aContagem visível de novo."
	}
	return m.refresh(ctx, req, message, events, "")
}

// extend adds time on top of the CURRENT deadline. The base is max(now,
// ends_at), so extending never shortens: a poll that ends tomorrow and gains
// "+7 dias" ends in eight days — and one that already ended reopens.
func (m *Module) extend(ctx context.Context, req menu.Request, action ui.Action) (ui.Result, []cqrs.Event, error) {
	duration, err := time.ParseDuration(action.Ref)
	if err != nil || duration <= 0 {
		return denied("&cPrazo inválido."), nil, nil
	}
	poll, err := m.repo.Get(ctx, pollSlugOf(req))
	if err != nil {
		return ui.Result{}, nil, err
	}
	if !canManage(req, poll) {
		return denied("&cSó o dono da enquete faz isso."), nil, nil
	}

	now := m.now()
	base := now
	if poll.EndsAt != nil && poll.EndsAt.After(now) {
		base = *poll.EndsAt
	}
	endsAt := base.Add(duration)
	if err := m.repo.SetEndsAt(ctx, poll.Slug, &endsAt); err != nil {
		return ui.Result{}, nil, err
	}
	events := []cqrs.Event{PollUpdated{
		Slug:   poll.Slug,
		EndsAt: &endsAt,
		At:     now,
	}}

	message := fmt.Sprintf("&aPrazo estendido até &f%s&a.",
		endsAt.In(ui.Brazil).Format("02/01/2006 15:04"))
	if poll.Ended(now) {
		message = fmt.Sprintf("&aEnquete reaberta até &f%s&a.",
			endsAt.In(ui.Brazil).Format("02/01/2006 15:04"))
	}
	return m.refresh(ctx, req, message, events, "")
}

/* -------------------------------------------------------------- deleting */

// askDelete asks before erasing. The question carries the poll TITLE, not the
// slug: the owner must recognize what is about to disappear, and the answer
// arrives one chat line later, when the menu is already closed.
func (m *Module) askDelete(ctx context.Context, req menu.Request, _ ui.Action) (ui.Result, []cqrs.Event, error) {
	poll, err := m.repo.Get(ctx, pollSlugOf(req))
	if errors.Is(err, errs.ErrNotFound) {
		return denied("&cEssa enquete não existe mais."), nil, nil
	}
	if err != nil {
		return ui.Result{}, nil, err
	}
	if !canManage(req, poll) {
		return denied("&cSó o dono da enquete faz isso."), nil, nil
	}
	return ui.Result{
		OK:    true,
		Close: true,
		Prompt: &ui.Prompt{
			ID:    PromptDelete,
			Title: "Confirmação",
			// The field opens with the word: the player takes the item instead
			// of typing over "Digite aqui" and accidentally cancelling.
			Value: "confirmar",
			Text: fmt.Sprintf("&cApagar &f%s&c leva as opções e os votos junto, e não tem volta. "+
				"Digite &fconfirmar&c para aceitar (ou qualquer outra coisa para cancelar).",
				ui.StripColors(poll.Title)),
		},
	}, nil, nil
}

// deleteFromText is the answer to PromptDelete: the typed word is the whole
// confirmation. Anything else cancels — including an empty line, which is what a
// player sends when they press enter by accident.
//
// The poll and the permission are re-read here: the answer is a SECOND request,
// and the owner may have changed between the question and the answer.
func (m *Module) deleteFromText(ctx context.Context, req menu.Request, action ui.Action) (ui.Result, []cqrs.Event, error) {
	if !strings.EqualFold(strings.TrimSpace(action.Text), "confirmar") {
		return ui.Result{OK: true, Message: "&7Cancelado. A enquete continua no ar."}, nil, nil
	}
	poll, err := m.repo.Get(ctx, pollSlugOf(req))
	if errors.Is(err, errs.ErrNotFound) {
		return denied("&cEssa enquete não existe mais."), nil, nil
	}
	if err != nil {
		return ui.Result{}, nil, err
	}
	if !canManage(req, poll) {
		return denied("&cSó o dono da enquete faz isso."), nil, nil
	}
	if err := m.repo.Delete(ctx, poll.Slug); err != nil {
		return ui.Result{}, nil, err
	}
	events := []cqrs.Event{PollDeleted{
		Slug:      poll.Slug,
		Title:     poll.Title,
		OwnerUUID: poll.OwnerUUID,
		At:        m.now(),
	}}

	// Back to the list the deletion happened FROM: the admin panel for an admin,
	// the public list for everyone else. The deleted poll has no screen left.
	target := "polls"
	if req.Admin {
		target = "admin_polls"
	}
	rendered, err := req.Render(ctx, target)
	if err != nil {
		return ui.Result{}, nil, err
	}
	return ui.Result{
		OK:      true,
		Message: fmt.Sprintf("&cEnquete apagada: &f%s&c.", ui.StripColors(poll.Title)),
		Sound:   ui.SoundReset,
		Open:    &rendered,
	}, events, nil
}

/* ---------------------------------------------------------------- support */

// refresh re-renders the screen the click came from after a change, so the player
// sees the new state without reopening the menu. `sound` is the ear mark of the
// change (a ui.Sound* key) — empty for changes that do not deserve one.
func (m *Module) refresh(ctx context.Context, req menu.Request, message string, events []cqrs.Event, sound string) (ui.Result, []cqrs.Event, error) {
	rendered, err := req.Render(ctx, req.Screen)
	if err != nil {
		return ui.Result{}, nil, err
	}
	return ui.Result{OK: true, Message: message, Sound: sound, Open: &rendered}, events, nil
}

// denied is a business refusal: the plugin shows the sentence and keeps the menu
// open.
func denied(message string) ui.Result {
	return ui.Result{OK: false, Message: message}
}

/* ------------------------------------------------------------- resolution */

// ResolveKey recognizes every key this module derives.
//
// Order matters: poll option keys carry a row id, poll keys carry a slug. Both
// are checked before the database, because those items have no row in
// `screen_items`.
func (m *Module) ResolveKey(_ context.Context, key string, req menu.Request) (ui.Action, bool) {
	if slug, ok := strings.CutPrefix(key, PollItemPrefix); ok {
		return ui.Action{Type: "open", Screen: "poll:" + slug}, true
	}
	if slug, ok := strings.CutPrefix(key, AdminItemPrefix); ok {
		return ui.Action{Type: "open", Screen: "poll:" + slug}, true
	}
	if id, ok := strings.CutPrefix(key, OptionPrefix); ok {
		// The option knows its poll, so `vote` does not need a slug from the
		// screen id — a fixed `{type:vote,option:...}` action in the database
		// has no way to know it.
		return ui.Action{Type: "poll_vote", Ref: id}, true
	}
	switch key {
	case "poll.add":
		return ui.Action{Type: "poll_add_option"}, true
	case "poll.hide":
		return ui.Action{Type: "poll_hide"}, true
	case "poll.extend.24h":
		return ui.Action{Type: "poll_extend", Ref: "24h"}, true
	case "poll.extend.168h":
		return ui.Action{Type: "poll_extend", Ref: "168h"}, true
	case "poll.delete":
		return ui.Action{Type: "poll_delete"}, true
	case "polls.page.prev", "polls.page.next":
		// The current page comes from the screen id the click happened on, not
		// from the key: the arrow carries no state, so a stale id still moves
		// exactly one page.
		page := ui.PageOf(req.Slug)
		if strings.HasSuffix(key, ".next") {
			page++
		} else {
			page--
		}
		if page < 1 {
			page = 1
		}
		return ui.Action{Type: "open", Screen: fmt.Sprintf("polls:%d", page)}, true
	case "poll.page.prev", "poll.page.next":
		// The page travels in the screen id (`poll:<slug>:<n>`), so the click
		// rebuilds the id with the adjacent page and keeps the poll slug.
		delta := -1
		if strings.HasSuffix(key, ".next") {
			delta = 1
		}
		return ui.Action{Type: "open", Screen: "poll:" + bumpPollSlug(req.Slug, delta)}, true
	case "admin_polls.page.prev", "admin_polls.page.next":
		page := ui.PageOf(req.Slug)
		if strings.HasSuffix(key, ".next") {
			page++
		} else {
			page--
		}
		if page < 1 {
			page = 1
		}
		return ui.Action{Type: "open", Screen: fmt.Sprintf("admin_polls:%d", page)}, true
	}
	return ui.Action{}, false
}

/* ------------------------------------------------------------------ helpers */

// pollSlugOf is the poll slug of a poll screen id, page suffix stripped.
func pollSlugOf(req menu.Request) string {
	id, _ := pollSlug(req.Slug)
	return id
}

// pageOf is the page suffix of a poll screen id.
func pageOf(slug string) string {
	if i := strings.LastIndex(slug, ":"); i >= 0 {
		return slug[i+1:]
	}
	return ""
}

// slotsOr falls back to the middle rows when the screen config does not say
// where to list.
func slotsOr(slots []int, size int) []int {
	if len(slots) > 0 {
		return slots
	}
	return ui.DefaultListSlots(size)
}

// canManage answers the only permission question of a poll: the owner manages
// their own poll, and an admin manages every poll.
func canManage(req menu.Request, poll Poll) bool {
	return req.Admin || poll.OwnerUUID == req.Player.UUID
}

// deadlineText is the short form used in lore and the admin panel.
func deadlineText(poll Poll, now time.Time) string {
	switch {
	case poll.EndsAt == nil:
		return "Sem prazo: aberta até ser encerrada."
	case poll.Ended(now):
		return "Encerrada em " + poll.EndsAt.In(ui.Brazil).Format("02/01/2006 15:04") + "."
	default:
		return "Encerra em " + poll.EndsAt.In(ui.Brazil).Format("02/01/2006 15:04") + "."
	}
}

/* ----------------------------------------------------------- placeholders */

// Placeholders resolves the poll values the database can print.
//
// Only what is actually needed is queried: a static screen with no `{...}` never
// reaches this method (the kernel checks first), and a screen without a poll
// does not pay for a poll read.
func (m *Module) Placeholders(ctx context.Context, req menu.Request) (map[string]string, error) {
	values := map[string]string{"{total_polls}": "0"}
	if total, err := m.repo.Count(ctx); err == nil {
		values["{total_polls}"] = strconv.Itoa(total)
	}

	now := m.now()
	// The poll targets the SCREEN itself: `poll:<slug>` carries it in the id.
	if req.Base == "poll" && req.Slug != "" {
		poll, err := m.repo.Get(ctx, pollSlugOf(req))
		if errors.Is(err, errs.ErrNotFound) {
			// The poll was erased while somebody still had its screen open. The
			// renderer already draws an empty poll; failing here instead would
			// turn that empty screen into a 404 box on the player's client.
			return values, nil
		}
		if err != nil {
			return nil, err
		}
		values["{poll}"] = ui.StripColors(poll.Title)
		values["{deadline}"] = deadlineText(poll, now)
		values["{deadline_admin}"] = deadlineText(poll, now)
		if id, err := m.repo.VoteOf(ctx, poll.Slug, req.Player.UUID); err == nil && id != "" {
			if option, err := m.repo.OptionByID(ctx, id); err == nil {
				values["{my_vote}"] = option.Label
			}
		}
	}
	return values, nil
}
