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

// MissionChecker is what the feed asks the NDSCoin module: record the period's
// baseline and pay every completed mission automatically. An interface (and not
// the module) keeps the feed free to be wired without NDSCoin in a test.
type MissionChecker interface {
	EnsureBaseline(ctx context.Context, playerUUID string, now time.Time, stats ui.Stats) error
	AutoClaim(ctx context.Context, player ui.Player, now time.Time, stats ui.Stats) ([]ndscoin.Collected, ndscoin.Wallet, error)
}

// Module draws the notifications screen, answers the admin notices and serves
// the live feed to the plugin.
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
		Screen:     m.renderNotifications,
		PickScreen: m.renderPick,
	}
}

// Placeholders has nothing to resolve: the screen items are plain strings.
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
		return menu.Fragment{Items: []ui.Item{centeredNote(slots,
			"notice_pick.notice",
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
		items = append(items, centeredNote(slots,
			"notice_pick.notice",
			"&c&lNinguém online",
			"&7Não há outro jogador online",
			"&7agora. Dá para digitar o nome",
			"&7no botão &fDigitar nome&7."))
	}
	return menu.Fragment{Items: items}, nil
}

// renderNotifications draws the player's recent notifications directly in the
// list band, newest first. There is no configuration here: every event the feed
// delivers is informational and read-only.
func (m *Module) renderNotifications(ctx context.Context, req menu.Request) (menu.Fragment, error) {
	slots := listSlots(req.Screen0)
	now := m.now()
	events, err := m.collect(ctx, FeedRequest{
		UUID: req.Player.UUID,
		Name: req.Player.Name,
	}, now.Add(-DefaultLookback), now, len(slots))
	if err != nil {
		return menu.Fragment{}, err
	}
	if len(events) == 0 {
		return menu.Fragment{Items: []ui.Item{centeredNote(slots,
			ItemKeyPrefix+"empty",
			"&f&lTudo em dia",
			"&7Nenhuma notificação recente.",
			"",
			"&8Vendas, compras, Pix, missões,",
			"&8avisos e guildas aparecem aqui.")}}, nil
	}
	items := make([]ui.Item, 0, len(events))
	for i, event := range events {
		if i >= len(slots) {
			break
		}
		items = append(items, notificationRow(slots[i], event))
	}
	return menu.Fragment{Items: items}, nil
}

// notificationRow is one informational notification: title, detail, material
// and date, with no click action beyond the read-only message.
func notificationRow(slot int, event FeedEvent) ui.Item {
	material := event.Material
	if material == "" {
		material = "PAPER"
	}
	title := strings.TrimSpace(event.Title)
	if title == "" {
		title = "Notificação"
	}
	lore := make([]string, 0, 4)
	if detail := strings.TrimSpace(event.Detail); detail != "" {
		lore = append(lore, "&7"+detail)
	}
	if !event.At.IsZero() {
		if len(lore) > 0 {
			lore = append(lore, "")
		}
		lore = append(lore, "&8"+event.At.In(ui.Brazil).Format("02/01/2006 15:04"))
	}
	return ui.Item{
		Slot:     slot,
		Key:      ItemKeyPrefix + event.ID,
		Material: material,
		Name:     "&f&l" + title,
		Lore:     lore,
		Amount:   1,
	}
}

// centeredNote is one honest sentence in the middle of the list band.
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

/* ----------------------------------------------------------------- actions */

// askAll and askPlayer are the admin buttons: askAll takes one line of text in
// the prompt (the audience is everyone). askPlayer opens the head picker —
// choosing a person is a click, exactly like the Pix. The typed
// "Jogador: mensagem" flow stays on the picker for whoever is offline. The
// answer is a SECOND request, so permission is re-checked there.
func (*Module) askAll(_ context.Context, _ menu.Request, _ ui.Action) (ui.Result, []cqrs.Event, error) {
	return ui.Result{
		OK:    true,
		Close: true,
		Prompt: &ui.Prompt{
			ID:    PromptNoticeAll,
			Title: "Mensagem para todos",
			Text:  "&eDigite a mensagem para todos (ou 'cancelar'):",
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
			ID:    PromptNoticePlayer,
			Title: "Jogador: mensagem",
			Text:  "&eDigite 'Jogador: mensagem' (ou 'cancelar'):",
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
			ID:    PromptNoticeTo + ":" + uuid + "|" + name,
			Title: "Mensagem",
			Text:  fmt.Sprintf("&eDigite a mensagem para &f%s&e (ou 'cancelar'):", name),
		},
	}, nil, nil
}

// answerPicked stores the notice for the head the admin clicked. The identity
// came from the plugin's roster, so no name lookup is needed unless the roster
// row had no UUID (offline-mode setup): then the wallet resolves the identity
// so a targeted notice never becomes a broadcast.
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
	if uuid == "" {
		resolvedUUID, resolvedName, found, err := m.repo.PlayerByName(ctx, name)
		if err != nil {
			return ui.Result{}, nil, err
		}
		if !found {
			return denied("&cNão consegui identificar esse jogador."), nil, nil
		}
		uuid, name = resolvedUUID, resolvedName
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

// ResolveKey turns the derived rows into actions: a notification row is read
// only, a picker head chooses its target, and the fixed admin buttons are plain
// action types.
func (*Module) ResolveKey(_ context.Context, key string, _ menu.Request) (ui.Action, bool) {
	if strings.HasPrefix(key, ItemKeyPrefix) {
		return ui.Action{Type: "message", Text: "&7Essa tela é só leitura."}, true
	}
	if ref, ok := strings.CutPrefix(key, PickKeyPrefix); ok {
		return ui.Action{Type: ActionNoticePicked, Ref: ref}, true
	}
	if key == ActionNoticeTyped {
		return ui.Action{Type: ActionNoticeTyped}, true
	}
	return ui.Action{}, false
}

/* -------------------------------------------------------------------- feed */

// Feed answers one batch of online players. It is idempotent: the baseline
// writes use ON CONFLICT DO NOTHING, automatic mission payouts use the claim
// primary key as their gate, and no inbox watermark moves. The same request
// twice returns the same events and pays nothing twice. Every event is
// delivered: there are no per-player preference filters.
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
			player := ui.Player{UUID: request.UUID, Name: request.Name}
			if _, _, err := m.missions.AutoClaim(ctx, player, now, *request.Stats); err != nil {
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

// one resolves a single player: the derived news (via the inbox), the notices,
// the invites and the guild chat.
func (m *Module) one(ctx context.Context, request FeedRequest, now time.Time) (Feed, error) {
	events, err := m.collect(ctx, request, request.Since, now, capEvents)
	if err != nil {
		return Feed{}, err
	}
	unread, err := m.inbox.Unread(ctx, request.UUID)
	if err != nil {
		return Feed{}, err
	}
	return Feed{UUID: request.UUID, Unread: unread, Events: events}, nil
}

// collect gathers every event in the window, newest first, capped at limit.
// Notices and derived news both come from the inbox query: `notices` is another
// arm of the same UNION, so the badge, the chest and the feed agree by
// construction. Guild invites live here because they are keyed by NAME and are
// not part of the player's money history; guild chat comes from
// `guild_messages` and is drawn on the Action Bar like any other notification.
func (m *Module) collect(ctx context.Context, request FeedRequest, since, now time.Time, limit int,
) ([]FeedEvent, error) {
	if since.IsZero() {
		since = now.Add(-DefaultLookback)
	}
	if limit < 1 {
		limit = capEvents
	}
	events := make([]FeedEvent, 0, 12)
	derived, err := m.inbox.EventsSince(ctx, request.UUID, since)
	if err != nil {
		return nil, err
	}
	for _, event := range derived {
		events = append(events, FeedEvent{
			ID: event.ID, Kind: event.Kind, At: event.At,
			Title: event.Title, Detail: event.Detail, Material: event.Material,
		})
	}
	if request.Name != "" {
		invites, err := m.repo.Invites(ctx, request.Name, since, now, limit)
		if err != nil {
			return nil, err
		}
		events = append(events, invites...)
	}
	chat, err := m.repo.GuildChat(ctx, request.UUID, since, now, capChat)
	if err != nil {
		return nil, err
	}
	events = append(events, chat...)

	// Completed missions were already paid automatically at the start of this Feed
	// (AutoClaim), so the claim line enters the inbox like any other reward: the
	// mission event below comes from the inbox UNION, with the stable claim id and
	// without a second notice telling the player to click something that already
	// landed in the wallet.

	sort.SliceStable(events, func(i, j int) bool {
		return events[i].At.After(events[j].At)
	})
	if len(events) > limit {
		events = events[:limit]
	}
	if events == nil {
		events = []FeedEvent{}
	}
	return events, nil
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
// the name is then the only identity the notice carries until the wallet lookup
// resolves it.
func splitPickTarget(ref string) (uuid, name string, ok bool) {
	uuid, name, ok = strings.Cut(ref, "|")
	if !ok || (uuid == "" && name == "") {
		return "", "", false
	}
	return uuid, name, true
}
