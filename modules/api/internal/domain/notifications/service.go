package notifications

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/domain/inbox"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/domain/menu"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/domain/ndscoin"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/shared/cqrs"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/shared/ui"
)

// MissionChecker is what the feed asks the NDSCoin module: which of today's
// missions this player already reached, without claiming. An interface (and not
// the module) keeps the feed free to be wired without NDSCoin in a test.
type MissionChecker interface {
	EnsureBaseline(ctx context.Context, playerUUID string, now time.Time, stats ui.Stats) error
	Finished(ctx context.Context, playerUUID string, now time.Time, stats ui.Stats) ([]ndscoin.Mission, error)
}

// Module draws the preferences screen, answers the admin notices and serves the
// live feed to the plugin.
type Module struct {
	repo     *Repo
	inbox    *inbox.Module
	missions MissionChecker
	flags    menu.Flags
	now      func() time.Time
}

// NewModule wires the repository, the derived-news reader, the mission checker,
// the switchboard and the clock. `flags` and `missions` may be nil: without the
// first the module always counts as on; without the second the feed simply has
// no completion notices.
func NewModule(repo *Repo, mail *inbox.Module, missions MissionChecker, flags menu.Flags, now func() time.Time) *Module {
	if now == nil {
		now = time.Now
	}
	return &Module{repo: repo, inbox: mail, missions: missions, flags: flags, now: now}
}

func (*Module) Name() string { return Name }

func (m *Module) Renderers() map[string]menu.Renderer {
	return map[string]menu.Renderer{
		Screen:     m.renderPrefs,
		PickScreen: m.renderPick,
	}
}

// Placeholders has nothing to resolve: the screen is plain labels and states.
func (*Module) Placeholders(context.Context, menu.Request) (map[string]string, error) {
	return nil, nil
}

/* ------------------------------------------------------------------ screen */

// renderPick is the "Avisar jogador" screen: the online roster as HEADS. The
// typed name stays reachable on the fixed button, because the target may be
// offline and has no face to click.
func (m *Module) renderPick(_ context.Context, req menu.Request) (menu.Fragment, error) {
	slots := listSlots(req.Screen0)
	if !req.Admin {
		return menu.Fragment{Items: []ui.Item{noticeItem(slots,
			"&c&lSó para admins",
			"&7Avisar alguém é coisa de staff.",
			"&7A caixa de entrada é de cada um.")}}, nil
	}
	items := make([]ui.Item, 0, len(slots))
	seen := make(map[string]bool, len(req.Hearts.Roster))
	for _, player := range req.Hearts.Roster {
		if len(items) >= len(slots) {
			break
		}
		if player.Name == "" {
			continue
		}
		if player.UUID != "" && player.UUID == req.Player.UUID {
			continue
		}
		if strings.EqualFold(player.Name, req.Player.Name) {
			continue
		}
		if player.UUID != "" {
			if seen[player.UUID] {
				continue
			}
			seen[player.UUID] = true
		}
		items = append(items, ui.Item{
			Slot:     slots[len(items)],
			Key:      PickKeyPrefix + player.UUID + "|" + player.Name,
			Material: "PLAYER_HEAD",
			Name:     "&f&l" + player.Name,
			Lore: []string{
				"&7Mandar um aviso só",
				"&7para esta pessoa.",
				"",
				"&eClique para escolher.",
			},
			Amount: 1,
			Head:   &ui.Head{Name: player.Name, UUID: player.UUID},
		})
	}
	if len(items) == 0 {
		items = append(items, noticeItem(slots,
			"&c&lNinguém online",
			"&7Não há outro jogador online",
			"&7agora. Dá para digitar o nome",
			"&7no botão &fDigitar nome&7."))
	}
	return menu.Fragment{Items: items}, nil
}

// noticeItem is one honest sentence in the middle of the list band.
func noticeItem(slots []int, name string, lore ...string) ui.Item {
	slot := 22
	if len(slots) > 0 {
		slot = slots[len(slots)/2]
	}
	return ui.Item{
		Slot:     slot,
		Key:      "notice_pick.notice",
		Material: "PAPER",
		Name:     name,
		Lore:     lore,
		Amount:   1,
	}
}

// renderPrefs draws one row per kind, with the state in the look and the lore.
// It runs even for a player who never touched the screen: absence of a row in
// `notification_prefs` is ON, so the default screen is fully lit.
func (m *Module) renderPrefs(ctx context.Context, req menu.Request) (menu.Fragment, error) {
	off, err := m.repo.Disabled(ctx, req.Player.UUID)
	if err != nil {
		return menu.Fragment{}, err
	}
	slots := listSlots(req.Screen0)
	items := make([]ui.Item, 0, len(Kinds)+1)
	for i, kind := range Kinds {
		if i >= len(slots) {
			break
		}
		items = append(items, switchRow(slots[i], kind, !off[kind.ID]))
	}
	items = append(items, ui.Item{
		Slot:     49,
		Key:      "notifications.all",
		Material: "NETHER_STAR",
		Name:     "&a&lLigar tudo",
		Lore: []string{
			"&7Volta ao padrão: todos os",
			"&7avisos ligados.",
			"",
			"&eClique para ligar tudo.",
		},
		Amount: 1,
	})
	return menu.Fragment{Items: items}, nil
}

// switchRow carries the state in the color and the name, and repeats it in the
// lore: the scenario (and the player) can read "ligado"/"desligado" without
// decoding a dye.
func switchRow(slot int, kind Kind, enabled bool) ui.Item {
	row := ui.Item{
		Slot:     slot,
		Key:      ItemKeyPrefix + kind.ID,
		Material: "LIME_DYE",
		Name:     "&a&l" + kind.Label,
		Lore: []string{
			"&7Status: &aligado",
			"",
			"&eClique para silenciar.",
			"&8O aviso some da tela; a",
			"&8caixa de entrada continua.",
		},
		Amount: 1,
	}
	if !enabled {
		row.Material = "GRAY_DYE"
		row.Name = "&c&l" + kind.Label
		row.Lore = []string{
			"&7Status: &cdesligado",
			"",
			"&eClique para ligar de novo.",
			"&8Nada é apagado: a caixa de",
			"&8entrada guarda tudo.",
		}
	}
	return row
}

/* ----------------------------------------------------------------- actions */

// toggle flips one kind and redraws the screen in place.
func (m *Module) toggle(ctx context.Context, req menu.Request, action ui.Action) (ui.Result, []cqrs.Event, error) {
	kind, ok := kindOf(action.Ref)
	if !ok {
		return ui.Result{OK: false, Message: "&cEsse tipo de aviso não existe."}, nil, nil
	}
	off, err := m.repo.Disabled(ctx, req.Player.UUID)
	if err != nil {
		return ui.Result{}, nil, err
	}
	enabled := !off[kind.ID]
	if err := m.repo.Set(ctx, req.Player.UUID, kind.ID, !enabled); err != nil {
		return ui.Result{}, nil, err
	}
	rendered, err := req.Render(ctx, req.Screen)
	if err != nil {
		return ui.Result{}, nil, err
	}
	message := fmt.Sprintf("&7Avisos de &f%s&7 silenciados.", kind.Label)
	if !enabled {
		message = fmt.Sprintf("&aAvisos de &f%s&a ligados de novo.", kind.Label)
	}
	return ui.Result{OK: true, Message: message, Open: &rendered}, nil, nil
}

// all restores the default: every kind on. It deletes the exceptions instead of
// writing ten rows of true, so "Ligar tudo" is the same state a new player has.
func (m *Module) all(ctx context.Context, req menu.Request, _ ui.Action) (ui.Result, []cqrs.Event, error) {
	if err := m.repo.Reset(ctx, req.Player.UUID); err != nil {
		return ui.Result{}, nil, err
	}
	rendered, err := req.Render(ctx, req.Screen)
	if err != nil {
		return ui.Result{}, nil, err
	}
	return ui.Result{OK: true, Message: "&aTodos os avisos estão ligados.",
		Open: &rendered}, nil, nil
}

// askAll and askPlayer are the admin buttons: askAll takes one line of text in
// chat (the audience is everyone). askPlayer opens the head picker — choosing a
// person is a click, exactly like the Pix. The typed "Jogador: mensagem" flow
// stays on the picker for whoever is offline. The answer is a SECOND request,
// so permission is re-checked there.
func (*Module) askAll(_ context.Context, _ menu.Request, _ ui.Action) (ui.Result, []cqrs.Event, error) {
	return ui.Result{
		OK:    true,
		Close: true,
		Prompt: &ui.Prompt{
			ID:   PromptNoticeAll,
			Text: "&eDigite no chat o aviso para todos (ou 'cancelar'):",
		},
	}, nil, nil
}

// askPlayer opens the picker of online heads.
func (m *Module) askPlayer(ctx context.Context, req menu.Request, _ ui.Action) (ui.Result, []cqrs.Event, error) {
	rendered, err := req.Render(ctx, PickScreen)
	if err != nil {
		return ui.Result{}, nil, err
	}
	return ui.Result{OK: true, Open: &rendered}, nil, nil
}

// askTyped keeps the offline path: the admin types "Jogador: mensagem".
func (*Module) askTyped(_ context.Context, _ menu.Request, _ ui.Action) (ui.Result, []cqrs.Event, error) {
	return ui.Result{
		OK:    true,
		Close: true,
		Prompt: &ui.Prompt{
			ID:   PromptNoticePlayer,
			Text: "&eDigite no chat 'Jogador: mensagem' (ou 'cancelar'):",
		},
	}, nil, nil
}

// askPicked is the click on a head: the target is already chosen, so the prompt
// asks only for the message. The id carries the target because the API stores
// no state between the question and the answer.
func (*Module) askPicked(_ context.Context, _ menu.Request, action ui.Action) (ui.Result, []cqrs.Event, error) {
	uuid, name, ok := splitPickTarget(action.Ref)
	if !ok {
		return denied("&cJogador inválido."), nil, nil
	}
	return ui.Result{
		OK:    true,
		Close: true,
		Prompt: &ui.Prompt{
			ID:   PromptNoticeTo + ":" + uuid + "|" + name,
			Text: fmt.Sprintf("&eDigite no chat a mensagem para &f%s&e (ou 'cancelar'):", name),
		},
	}, nil, nil
}

// answerPicked stores the notice for the head the admin clicked. The identity
// came from the plugin's roster, so no name lookup is needed.
func (m *Module) answerPicked(ctx context.Context, req menu.Request, action ui.Action) (ui.Result, []cqrs.Event, error) {
	if !req.Admin {
		return denied("&cSó o admin manda avisos."), nil, nil
	}
	uuid, name, ok := splitPickTarget(action.Ref)
	if !ok || name == "" {
		return denied("&cJogador inválido."), nil, nil
	}
	text := strings.TrimSpace(action.Text)
	if text == "" || strings.EqualFold(text, "cancelar") {
		return ui.Result{OK: true, Message: "&7Nada foi enviado."}, nil, nil
	}
	if err := m.repo.AddNotice(ctx, text, uuid, name,
		req.Player.UUID, req.Player.Name); err != nil {
		return ui.Result{}, nil, err
	}
	return ui.Result{OK: true, Message: fmt.Sprintf("&aAviso enviado para &f%s&a.", name)}, nil, nil
}

// answerAll stores the notice for everyone.
func (m *Module) answerAll(ctx context.Context, req menu.Request, action ui.Action) (ui.Result, []cqrs.Event, error) {
	if !req.Admin {
		return denied("&cSó o admin manda avisos."), nil, nil
	}
	text := strings.TrimSpace(action.Text)
	if text == "" || strings.EqualFold(text, "cancelar") {
		return ui.Result{OK: true, Message: "&7Nada foi enviado."}, nil, nil
	}
	if err := m.repo.AddNotice(ctx, text, "", "", req.Player.UUID, req.Player.Name); err != nil {
		return ui.Result{}, nil, err
	}
	return ui.Result{OK: true, Message: "&aAviso enviado para todos."}, nil, nil
}

// answerPlayer stores the notice for one player. The line is "Nome: mensagem";
// the name is resolved against the wallets, and an unknown name is a sentence,
// not a silently orphaned row.
func (m *Module) answerPlayer(ctx context.Context, req menu.Request, action ui.Action) (ui.Result, []cqrs.Event, error) {
	if !req.Admin {
		return denied("&cSó o admin manda avisos."), nil, nil
	}
	line := strings.TrimSpace(action.Text)
	if line == "" || strings.EqualFold(line, "cancelar") {
		return ui.Result{OK: true, Message: "&7Nada foi enviado."}, nil, nil
	}
	name, text, found := strings.Cut(line, ":")
	if !found || strings.TrimSpace(name) == "" || strings.TrimSpace(text) == "" {
		return denied("&cUse 'Jogador: mensagem'."), nil, nil
	}
	uuid, displayName, ok, err := m.repo.PlayerByName(ctx, strings.TrimSpace(name))
	if err != nil {
		return ui.Result{}, nil, err
	}
	if !ok {
		return denied("&cNão encontrei esse jogador."), nil, nil
	}
	if err := m.repo.AddNotice(ctx, strings.TrimSpace(text), uuid, displayName,
		req.Player.UUID, req.Player.Name); err != nil {
		return ui.Result{}, nil, err
	}
	return ui.Result{OK: true, Message: fmt.Sprintf("&aAviso enviado para &f%s&a.", displayName)}, nil, nil
}

func (m *Module) Actions() map[string]menu.ActionHandler {
	return map[string]menu.ActionHandler{
		ActionToggle:       m.toggle,
		ActionAll:          m.all,
		ActionNoticeAll:    m.askAll,
		ActionNoticePlayer: m.askPlayer,
		ActionNoticePicked: m.askPicked,
		ActionNoticeTyped:  m.askTyped,
	}
}

func (m *Module) Prompts() map[string]menu.ActionHandler {
	return map[string]menu.ActionHandler{
		PromptNoticeAll:    m.answerAll,
		PromptNoticePlayer: m.answerPlayer,
		PromptNoticeTo:     m.answerPicked,
	}
}

// ResolveKey turns the derived rows into actions: a kind row toggles itself, the
// "Ligar tudo" row resets, and the fixed admin buttons are plain action types.
func (*Module) ResolveKey(_ context.Context, key string, _ menu.Request) (ui.Action, bool) {
	if key == "notifications.all" {
		return ui.Action{Type: ActionAll}, true
	}
	if ref, ok := strings.CutPrefix(key, PickKeyPrefix); ok {
		return ui.Action{Type: ActionNoticePicked, Ref: ref}, true
	}
	if key == ActionNoticeTyped {
		return ui.Action{Type: ActionNoticeTyped}, true
	}
	if kind, ok := strings.CutPrefix(key, ItemKeyPrefix); ok {
		if _, known := kindOf(kind); !known {
			return ui.Action{Type: "message", Text: "&7Esse tipo de aviso não existe."}, true
		}
		return ui.Action{Type: ActionToggle, Ref: kind}, true
	}
	return ui.Action{}, false
}

/* -------------------------------------------------------------------- feed */

// Feed answers one batch of online players. It is an idempotent read: the only
// write is EnsureBaseline on the first online poll of the day (ON CONFLICT DO
// NOTHING), and no watermark moves. The same request twice returns the same
// events.
func (m *Module) Feed(ctx context.Context, requests []FeedRequest) (Answer, error) {
	now := m.now()
	answer := Answer{Now: now, Feeds: make([]Feed, 0, len(requests))}
	if m.missions != nil {
		for _, request := range requests {
			if request.Stats == nil {
				continue
			}
			if err := m.missions.EnsureBaseline(ctx, request.UUID, now, *request.Stats); err != nil {
				return Answer{}, err
			}
		}
	}
	if !m.enabled(ctx) {
		for _, request := range requests {
			answer.Feeds = append(answer.Feeds, Feed{
				UUID: request.UUID, Unread: 0, Events: []FeedEvent{},
			})
		}
		return answer, nil
	}
	for _, request := range requests {
		feed, err := m.one(ctx, request, now)
		if err != nil {
			return Answer{}, err
		}
		answer.Feeds = append(answer.Feeds, feed)
	}
	return answer, nil
}

// one resolves a single player: the derived news (via the inbox), the notices
// and the invites, minus the kinds the player silenced.
func (m *Module) one(ctx context.Context, request FeedRequest, now time.Time) (Feed, error) {
	since := request.Since
	if since.IsZero() {
		since = now.Add(-DefaultLookback)
	}
	off, err := m.repo.Disabled(ctx, request.UUID)
	if err != nil {
		return Feed{}, err
	}
	events := make([]FeedEvent, 0, 12)
	derived, err := m.inbox.EventsSince(ctx, request.UUID, since)
	if err != nil {
		return Feed{}, err
	}
	for _, event := range derived {
		events = append(events, FeedEvent{
			ID: event.ID, Kind: event.Kind, At: event.At,
			Title: event.Title, Detail: event.Detail, Material: event.Material,
		})
	}
	// Notices and derived news both come from the inbox query now: `notices` is
	// another arm of the same UNION, so the badge, the chest and the feed agree
	// by construction. Only the guild invites live here, because they are keyed
	// by NAME and are not part of the player's money history.
	if request.Name != "" {
		invites, err := m.repo.Invites(ctx, request.Name, since, now, capEvents)
		if err != nil {
			return Feed{}, err
		}
		events = append(events, invites...)
	}
	// O chat das guildas do jogador. É derivado de `guild_messages` e chega
	// como um evento `guild_chat`; o plugin o desenha no CHAT, não na action
	// bar. Quem escreveu não recebe o próprio eco (o SQL exclui).
	chat, err := m.repo.GuildChat(ctx, request.UUID, since, now, capChat)
	if err != nil {
		return Feed{}, err
	}
	events = append(events, chat...)

	// A missão CUMPRIDA ainda não resgatada. O resgate já vira novidade pela
	// caixa (e é a única forma de receber o dinheiro); o que faltava era o aviso
	// no instante em que o jogador mata o último mob ou anda o último metro. O
	// plugin manda o retrato da missão a cada poll e o NDSCoin decide com a
	// MESMA rotação e a MESMA linha de base da tela — nenhuma contagem paralela.
	//
	// O `id` é estável por dia e missão: o anel de vistos do plugin o mostra uma
	// vez, mesmo que a condição continue verdadeira em todos os polls seguintes.
	if request.Stats != nil && m.missions != nil {
		finished, err := m.missions.Finished(ctx, request.UUID, now, *request.Stats)
		if err != nil {
			return Feed{}, err
		}
		day := ndscoin.Day(now)
		for _, mission := range finished {
			events = append(events, FeedEvent{
				ID:       "mission_done:" + day + ":" + mission.ID,
				Kind:     inbox.KindMission,
				At:       now,
				Title:    "Missão completa",
				Detail:   mission.Title + " — resgate na NDSCoin.",
				Material: mission.Material,
			})
		}
	}

	filtered := events[:0]
	for _, event := range events {
		if off[event.Kind] {
			continue
		}
		filtered = append(filtered, event)
	}
	sort.SliceStable(filtered, func(i, j int) bool {
		return filtered[i].At.After(filtered[j].At)
	})
	if len(filtered) > capEvents {
		filtered = filtered[:capEvents]
	}
	if filtered == nil {
		filtered = []FeedEvent{}
	}

	unread, err := m.inbox.Unread(ctx, request.UUID)
	if err != nil {
		return Feed{}, err
	}
	return Feed{UUID: request.UUID, Unread: unread, Events: filtered}, nil
}

// enabled consults the switchboard. A nil source means always on, exactly like
// the kernel's flags.
func (m *Module) enabled(ctx context.Context) bool {
	if m.flags == nil {
		return true
	}
	on, err := m.flags.EnabledModule(ctx, Name)
	if err != nil {
		return true
	}
	return on
}

/* ------------------------------------------------------------------ helpers */

// listSlots is the screen's list band; the same contract the shop and the
// switchboard use.
func listSlots(screen ui.Screen) []int {
	if len(screen.ListSlots) > 0 {
		return screen.ListSlots
	}
	return ui.DefaultListSlots(screen.Size)
}

func denied(message string) ui.Result {
	return ui.Result{OK: false, Message: message}
}

// splitPickTarget splits "<uuid>|<name>" from a picker row (or from the prompt
// id that carries the chosen target). An offline-mode player may have no uuid;
// the name is then the only identity the notice stores.
func splitPickTarget(ref string) (uuid, name string, ok bool) {
	uuid, name, ok = strings.Cut(ref, "|")
	if !ok || (uuid == "" && name == "") {
		return "", "", false
	}
	return uuid, name, true
}
