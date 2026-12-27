// Package inbox draws the player's novidades and the home badge.
//
// ## The list, the badge and the mark
//
// The inbox screen lists what happened after the watermark; the home badge is
// the same count as a glow; "Marcar como lidas" moves the watermark. Opening
// the inbox deliberately does NOT mark anything read: reading news and
// acknowledging news are different gestures, and the player owns the second
// one. The statement (extrato) is the full history; the inbox is the recent
// quiet.
package inbox

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/domain/menu"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/shared/cqrs"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/shared/ui"
)

// ItemKeyPrefix + id is one inbox row. The rows do not exist in `screen_items`:
// clicking one answers "read only" instead of the database's "Slot vazio",
// which would look like a defect in an item that has a title and a date.
const ItemKeyPrefix = "inbox.item."

// ActionReadAll is the click on "Marcar como lidas" (seed row `inbox.read`).
const ActionReadAll = "inbox_read_all"

// badgeSlot is where the seed's home notifications button lives; the badge
// replaces that exact row (MergeBySlot), so the icon editor's catalog entry and
// the stored `open notifications` action keep working through it. The inbox has
// no door of its own any more: it is one row INSIDE the notifications screen,
// and this badge is what tells the player there is something new there.
const badgeSlot = 33

// canaryBadgeSlot is the same door on the canary 3x3 home.
const canaryBadgeSlot = 37

// Module plugs the inbox into the screen kernel.
type Module struct {
	repo *Repo
	now  func() time.Time
}

// NewModule wires the repository and the clock.
func NewModule(repo *Repo, now func() time.Time) *Module {
	if now == nil {
		now = time.Now
	}
	return &Module{repo: repo, now: now}
}

func (*Module) Name() string { return "inbox" }

// The inbox has no prompts and no `{placeholders}` of its own: the badge and
// the rows are plain strings.
func (*Module) Prompts() map[string]menu.ActionHandler { return nil }
func (*Module) Placeholders(context.Context, menu.Request) (map[string]string, error) {
	return nil, nil
}

func (m *Module) Renderers() map[string]menu.Renderer {
	return map[string]menu.Renderer{
		"inbox": m.renderInbox,
		// A decoração é resolvida pelo ID da TELA quando o renderer do banco é
		// `static`; a casa agora é `nds`.
		"nds":        m.renderBadge,
		"nds_canary": m.renderBadge,
	}
}

// renderInbox draws the novidades since the watermark. The cap is one page, so
// there is no pager: the list band IS the whole inbox.
func (m *Module) renderInbox(ctx context.Context, req menu.Request) (menu.Fragment, error) {
	events, err := m.unread(ctx, req.Player.UUID)
	if err != nil {
		return menu.Fragment{}, err
	}
	slots := listSlots(req.Screen0)
	items := []ui.Item{}
	if len(events) == 0 {
		items = append(items, notice(slots, "Tudo em dia",
			"&7Nada novo desde a última",
			"&7vez que você marcou como lido.", "",
			"&8Vendas, compras, Pix, missões,",
			"&8recompensas e enquetes aparecem aqui."))
		return menu.Fragment{Items: items}, nil
	}
	for i, event := range events {
		if i >= len(slots) {
			// The band is 28 rows now (seven columns, four content rows); the
			// repo still reads up to 36. A row without a slot has no place on
			// the screen, and indexing past the band would panic.
			break
		}
		items = append(items, row(slots[i], event))
	}
	return menu.Fragment{Items: items}, nil
}

// renderBadge replaces the seed's home row with the unread count. Zero novidades
// means an EMPTY fragment: the seeded row (its material, name, lore) shows
// untouched, and the render stays a pure read with no write.
func (m *Module) renderBadge(ctx context.Context, req menu.Request) (menu.Fragment, error) {
	count, err := m.count(ctx, req.Player.UUID)
	if err != nil {
		return menu.Fragment{}, err
	}
	if count == 0 {
		return menu.Fragment{}, nil
	}
	slot := badgeSlot
	if req.Base == "nds_canary" {
		slot = canaryBadgeSlot
	}
	return menu.Fragment{Items: []ui.Item{{
		Slot:     slot,
		Key:      "main.notifications",
		Material: "BELL",
		Name:     "&e&lNotificações",
		Lore: []string{
			"&7Você tem novidades!",
			fmt.Sprintf("&7%s desde a sua última visita.", ui.AddThousands(count)),
			"",
			"&eClique para ver.",
		},
		Amount: 1,
		Glow:   true,
	}}}, nil
}

// readAll moves the watermark to now and re-renders the inbox. The screen the
// click came from IS the inbox, so the fresh state shows in place.
func (m *Module) readAll(ctx context.Context, req menu.Request, _ ui.Action) (ui.Result, []cqrs.Event, error) {
	if err := m.repo.MarkRead(ctx, req.Player.UUID, m.now()); err != nil {
		return ui.Result{}, nil, err
	}
	rendered, err := req.Render(ctx, req.Screen)
	if err != nil {
		return ui.Result{}, nil, err
	}
	return ui.Result{OK: true, Message: "&aTudo marcado como lido.", Open: &rendered}, nil, nil
}

// Actions registers the "Marcar como lidas" click. It is silent on purpose: a
// watermark move is bookkeeping, not an achievement — no sound, no coin.
func (m *Module) Actions() map[string]menu.ActionHandler {
	return map[string]menu.ActionHandler{
		ActionReadAll: m.readAll,
	}
}

// unread resolves the watermark and the events after it, in one place so the
// renderer and any future caller share the exact same definition of "unread".
func (m *Module) unread(ctx context.Context, playerUUID string) ([]Event, error) {
	since, err := m.since(ctx, playerUUID)
	if err != nil {
		return nil, err
	}
	return m.repo.Events(ctx, playerUUID, since, m.now())
}

// count is the badge's number: the same window the list uses, uncapped.
func (m *Module) count(ctx context.Context, playerUUID string) (int, error) {
	since, err := m.since(ctx, playerUUID)
	if err != nil {
		return 0, err
	}
	return m.repo.Count(ctx, playerUUID, since, m.now())
}

// Feed is the structured read behind the inbox screen: the same watermark, the
// same window and the same events, resolved from ONE clock reading.
//
// ## Why an exported snapshot
//
// The chest renderer is not an API: a future SSE (or the web panel) needs the
// novidades as JSON, not as menu slots. Exposing the snapshot here means the
// stream reuses this exact definition of "unread" instead of re-implementing
// the seven-table UNION in a second place that drifts. Reading does NOT move
// the watermark — only "Marcar como lidas" does, exactly like the screen.
func (m *Module) Feed(ctx context.Context, playerUUID string) (Snapshot, error) {
	since, err := m.since(ctx, playerUUID)
	if err != nil {
		return Snapshot{}, err
	}
	now := m.now()
	events, err := m.repo.Events(ctx, playerUUID, since, now)
	if err != nil {
		return Snapshot{}, err
	}
	count, err := m.repo.Count(ctx, playerUUID, since, now)
	if err != nil {
		return Snapshot{}, err
	}
	return Snapshot{Count: count, Since: since, Events: events}, nil
}

// EventsSince returns the derived novidades after an ARBITRARY instant.
//
// The live feed does not share the inbox watermark: a player's badge is "what I
// have not ACKNOWLEDGED", while the feed is "what happened since the last notice
// I SHOWED". Both read the same derived rows; only the starting line differs.
// A zero `since` falls back to the same DefaultWindow the inbox uses when the
// player never marked anything as read.
func (m *Module) EventsSince(ctx context.Context, playerUUID string, since time.Time) ([]Event, error) {
	now := m.now()
	if since.IsZero() {
		since = now.Add(-DefaultWindow)
	}
	return m.repo.Events(ctx, playerUUID, since, now)
}

// Unread is the badge number, exported for the live feed: a notice never moves
// the watermark, so the sidebar line and the chest agree on "unread" even while
// the feed is draining.
func (m *Module) Unread(ctx context.Context, playerUUID string) (int, error) {
	return m.count(ctx, playerUUID)
}

// since is THE definition of "when the player's inbox starts".
//
// With a watermark it is the mark. Without one — a player who never clicked
// "marcar como lidas" — it is DefaultWindow, never "nothing": the mark is only
// born inside a screen the badge itself would have to light up first, so
// treating "no mark" as "no news" made the inbox permanently empty on a fresh
// player.
func (m *Module) since(ctx context.Context, playerUUID string) (time.Time, error) {
	now := m.now()
	floor := now.Add(-DefaultWindow)
	seen, hasWatermark, err := m.repo.SeenAt(ctx, playerUUID)
	if err != nil {
		return time.Time{}, err
	}
	if !hasWatermark || seen.Before(floor) {
		// No mark, or a mark older than the window: a long absence still does
		// not ask the player to read months of history.
		return floor, nil
	}
	return seen, nil
}

// row renders one novidade. Sales keep the sold item's material — the row shows
// WHAT moved, exactly like the statement.
func row(slot int, event Event) ui.Item {
	lore := []string{
		"&7" + event.Detail,
		"",
		"&8" + event.At.In(ui.Brazil).Format("02/01/2006 15:04"),
	}
	return ui.Item{
		Slot:     slot,
		Key:      ItemKeyPrefix + event.ID,
		Material: event.Material,
		Name:     "&f&l" + event.Title,
		Lore:     lore,
		Amount:   1,
	}
}

// ResolveKey answers a click on an inbox row (information, not a button).
func (*Module) ResolveKey(_ context.Context, key string, _ menu.Request) (ui.Action, bool) {
	if strings.HasPrefix(key, ItemKeyPrefix) {
		return ui.Action{Type: "message", Text: "&7Essa tela é só leitura."}, true
	}
	return ui.Action{}, false
}

// listSlots is the screen's list band; the same contract the shop uses.
func listSlots(screen ui.Screen) []int {
	if len(screen.ListSlots) > 0 {
		return screen.ListSlots
	}
	return ui.DefaultListSlots(screen.Size)
}

// notice fills the list band with one centered item when there is nothing to
// show — the same pattern the shop and the Forbes use.
func notice(slots []int, title string, lore ...string) ui.Item {
	if len(slots) == 0 {
		return ui.Item{}
	}
	return ui.Item{
		Slot:     slots[len(slots)/2],
		Key:      ItemKeyPrefix + "empty",
		Material: "PAPER",
		Name:     "&f&l" + title,
		Lore:     lore,
		Amount:   1,
	}
}
