// Package storage owns the player's virtual chest: 36 personal slots, opened
// from any menu, holding items that are not in the inventory.
//
// ## The one rule: an item is never in limbo
//
// The chest is the only place on the server where an item can sit outside the
// player's inventory, so every operation here is designed around one failure:
// the item leaving the chest and never arriving anywhere.
//
//   - Deposit writes the row FIRST, and the plugin only takes the stack out of
//     the hand after the commit (`take_held`). A refused deposit never touches
//     the inventory.
//   - Withdrawal MARKS the row removed and hands the payload back in the click
//     result. The plugin delivers it; if the inventory has no room, it reports
//     back by the withdrawal id and the row becomes live again. A retried
//     restore finds the row already live and changes nothing.
//   - Each movement is one row in its own transaction. There is no "save the
//     whole chest": a bug in slot 3 cannot corrupt slot 4.
package storage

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

// Slots is how many items one chest holds. 36 is the storage area of a player
// inventory, so "my chest" feels like one more page of the backpack and the
// plugin can draw it as a 54-slot chest with the list in slots 9..44.
const Slots = 36

// MaxStack is the ceiling of one slot. The database CHECK enforces the same
// number; this is the first barrier, with a sentence the player understands.
const MaxStack = 64

// Keys the module derives. None of them is stored: the chest is personal, so
// its content changes with every request.
const (
	// SlotKeyPrefix + slot number is one occupied slot.
	SlotKeyPrefix = "storage.slot."
	// DepositKey puts the item in the hand into the first free slot.
	DepositKey = "storage.deposit"
	// GuideKey opens the "how it works" book.
	GuideKey = "storage.guide"
	// BackKey goes to the root menu.
	BackKey = "storage.back"

	// ActionDeposit is the item-click action behind DepositKey.
	ActionDeposit = "storage_deposit"
	// ActionWithdraw is the item-click action behind one occupied slot.
	ActionWithdraw = "storage_withdraw"
)

// Grid of the chest screen (54 slots): the content lives in the middle three
// rows, exactly like the shop, so every screen of the server shares one layout.
// The header is slot 4, the buttons are the bottom row (45..53).
const (
	infoSlot    = 4
	contentFrom = 9
	contentTo   = 45
	// Voltar owns the left corner (45) like every other screen; the guide and
	// the deposit action sit beside it (46/47) and Fechar stays at 53.
	backAt    = 45
	guideAt   = 46
	depositAt = 47
	closeAt   = 53
)

// Module plugs the chest into the screen kernel.
type Module struct {
	repo *Repo
	// now is the clock the events carry. It is injected so a scenario can pin
	// the instant without waiting for the wall clock; nil means time.Now.
	now func() time.Time
}

// NewModule wires the repository.
func NewModule(repo *Repo) *Module {
	return &Module{repo: repo, now: time.Now}
}

func (*Module) Name() string { return "storage" }

/* --------------------------------------------------------------- renderers */

func (m *Module) Renderers() map[string]menu.Renderer {
	return map[string]menu.Renderer{"storage": m.renderChest}
}

func (m *Module) renderChest(ctx context.Context, req menu.Request) (menu.Fragment, error) {
	entries, err := m.repo.List(ctx, req.Player.UUID)
	if err != nil {
		return menu.Fragment{}, err
	}

	items := []ui.Item{
		{
			Slot:     infoSlot,
			Key:      "storage.info",
			Material: "ENDER_CHEST",
			Name:     "&d&lBaú virtual",
			Lore: []string{
				"&7Seus itens, guardados aqui,",
				"&7longe da mochila.",
				"",
				fmt.Sprintf("&7Slots usados: &f%d&7/&f%d", len(entries), Slots),
				"",
				"&8Só você abre este baú.",
			},
		},
		{
			Slot:     depositAt,
			Key:      DepositKey,
			Material: "HOPPER",
			Name:     "&a&lGuardar o item da mão",
			Lore: []string{
				"&7Segure o item na mão e",
				"&7clique aqui para guardar.",
				"",
				"&8Cada clique guarda uma pilha.",
			},
		},
		{
			Slot:     guideAt,
			Key:      GuideKey,
			Material: "WRITTEN_BOOK",
			Name:     "&e&lComo funciona",
			Lore: []string{
				"&7Um livro com o passo a passo",
				"&7do baú e da loja.",
				"",
				"&eClique para ler.",
			},
		},
		{
			Slot:           backAt,
			Key:            BackKey,
			Material:       ui.ControlBackMaterial,
			BannerPatterns: ui.ControlBannerPatterns("back"),
			Name:           "&cVoltar",
			Lore:           []string{"&7Volta ao menu principal."},
		},
		{
			Slot:           closeAt,
			Key:            "close",
			Material:       ui.ControlCloseMaterial,
			BannerPatterns: ui.ControlBannerPatterns("close"),
			Name:           "&cFechar",
			Lore:           []string{"&7Fecha o menu."},
		},
	}

	if len(entries) == 0 {
		items = append(items, ui.Item{
			Slot:     contentFrom,
			Key:      "storage.empty",
			Material: "PAPER",
			Name:     "&7&lBaú vazio",
			Lore: []string{
				"&7Nada guardado ainda.",
				"",
				"&eSegure um item e clique em",
				"&e\"Guardar o item da mão\".",
			},
		})
		return menu.Fragment{Items: items}, nil
	}

	for _, entry := range entries {
		items = append(items, ui.Item{
			Slot:     contentFrom + entry.Slot,
			Key:      SlotKeyPrefix + strconv.Itoa(entry.Slot),
			Material: entry.Material,
			ItemData: entry.ItemData,
			Name:     "&f&l" + ui.StripColors(entry.ItemName),
			Lore: []string{
				fmt.Sprintf("&7Quantidade: &f%d", entry.Qty),
				"",
				"&eClique para pegar.",
				"&8O item volta para a mochila.",
			},
			Amount: clampAmount(entry.Qty),
		})
	}
	return menu.Fragment{Items: items}, nil
}

/* ----------------------------------------------------------------- actions */

func (m *Module) Actions() map[string]menu.ActionHandler {
	return map[string]menu.ActionHandler{
		ActionDeposit:  m.deposit,
		ActionWithdraw: m.withdraw,
	}
}

func (*Module) Prompts() map[string]menu.ActionHandler { return nil }

func (*Module) ResolveKey(_ context.Context, key string, _ menu.Request) (ui.Action, bool) {
	if slot, ok := cutSlot(key); ok {
		return ui.Action{Type: ActionWithdraw, Ref: strconv.Itoa(slot)}, true
	}
	switch key {
	case DepositKey:
		return ui.Action{Type: ActionDeposit}, true
	case GuideKey:
		// The guide is a client-side book, drawn by the plugin. The API only
		// says WHICH guide to open; the pages live in the plugin's resources.
		return ui.Action{Type: "guide", Screen: "storage"}, true
	case BackKey:
		return ui.Action{Type: "open", Screen: "nds"}, true
	case "close":
		return ui.Action{Type: "close"}, true
	}
	return ui.Action{}, false
}

func (*Module) Placeholders(context.Context, menu.Request) (map[string]string, error) {
	return nil, nil
}

/* ---------------------------------------------------------------- handlers */

// deposit stores the stack the plugin sent with the click.
//
// The payload is what the plugin serialized from the hand: one unit plus the
// quantity. A deposit without a payload is refused, because a slot with no item
// is a promise the chest cannot keep.
func (m *Module) deposit(ctx context.Context, req menu.Request, _ ui.Action) (ui.Result, []cqrs.Event, error) {
	held := req.Held
	if held == nil || held.Data == "" || held.Amount <= 0 {
		return refused("&cSegure o item que quer guardar na mão antes de clicar."), nil, nil
	}
	if held.Amount > MaxStack {
		return refused(fmt.Sprintf(
			"&cUma pilha guarda no máximo %d unidades.", MaxStack)), nil, nil
	}

	entry, err := m.repo.Deposit(ctx, Entry{
		PlayerUUID: req.Player.UUID,
		PlayerName: req.Player.Name,
		Material:   materialOr(held.Material),
		ItemName:   itemNameOr(held.Name, held.Material),
		ItemData:   held.Data,
		Qty:        held.Amount,
	})
	switch {
	case errors.Is(err, ErrChestFull):
		return refused("&cSeu baú está cheio. Pegue algo antes de guardar mais."), nil, nil
	case errors.Is(err, ErrNoRoomForStack):
		return refused(fmt.Sprintf(
			"&cNão cabe uma pilha de %d unidades: o baú está quase cheio.", held.Amount)), nil, nil
	case err != nil:
		return ui.Result{}, nil, err
	}

	rendered, err := req.Render(ctx, "storage")
	if err != nil {
		return ui.Result{}, nil, err
	}
	events := []cqrs.Event{ItemStored{
		StorageID: entry.ID,
		PlayerID:  req.Player.UUID,
		Player:    req.Player.Name,
		ItemName:  entry.ItemName,
		Qty:       entry.Qty,
		Slot:      entry.Slot,
		At:        m.now(),
	}}
	return ui.Result{
		OK: true,
		Message: fmt.Sprintf("&aGuardado: &f%d %s&a no slot &f%d&a.",
			entry.Qty, ui.StripColors(entry.ItemName), entry.Slot+1),
		Open: &rendered,
		// The row is committed, so the stack now belongs to the chest. The
		// plugin removes exactly the payload it sent; keeping it would leave the
		// player with the item AND the storage entry.
		TakeHeld: true,
		// The id the plugin sends back to `POST /v1/storage/{id}/trim` when the
		// stack was not entirely in the inventory by the time it was removed.
		// Without it the chest would keep units the player never handed over.
		StorageID: entry.ID,
	}, events, nil
}

// withdraw takes one slot out of the chest and hands the payload to the plugin.
func (m *Module) withdraw(ctx context.Context, req menu.Request, action ui.Action) (ui.Result, []cqrs.Event, error) {
	slot, ok := parseSlot(action.Ref)
	if !ok {
		return refused("&cEsse slot não existe."), nil, nil
	}
	entry, err := m.repo.Remove(ctx, req.Player.UUID, slot)
	switch {
	case errors.Is(err, errs.ErrNotFound):
		return refused("&cEsse slot está vazio."), nil, nil
	case err != nil:
		return ui.Result{}, nil, err
	}

	rendered, err := req.Render(ctx, "storage")
	if err != nil {
		return ui.Result{}, nil, err
	}
	events := []cqrs.Event{ItemWithdrawn{
		StorageID: entry.ID,
		PlayerID:  req.Player.UUID,
		Player:    req.Player.Name,
		ItemName:  entry.ItemName,
		Qty:       entry.Qty,
		Slot:      entry.Slot,
		At:        m.now(),
	}}
	return ui.Result{
		OK: true,
		Message: fmt.Sprintf("&aPegou: &f%d %s&a do baú.",
			entry.Qty, ui.StripColors(entry.ItemName)),
		Open: &rendered,
		Item: &ui.DeliveredItem{
			Material: entry.Material,
			Name:     entry.ItemName,
			Data:     entry.ItemData,
			Amount:   entry.Qty,
		},
		// The key the plugin sends back to `POST /v1/storage/{id}/restore` if
		// the inventory has no room: the slot is out of the chest but the item
		// is not in the player's hands yet.
		StorageID: entry.ID,
	}, events, nil
}

// Restore is the compensation of a withdrawal whose delivery failed.
//
// The flow it belongs to: the player clicked a slot, the API marked the row
// removed and handed the payload to the plugin, and the plugin could not put it
// in the inventory. Money is never involved, so undoing it is one column — but
// it must be undone, because the item is the player's and the plugin has
// nowhere to put it.
//
// Idempotent: a retried call finds the row already live and succeeds without
// changing anything, so a network retry cannot duplicate the item.
func (m *Module) Restore(ctx context.Context, command RestoreCommand) (cqrs.Outcome, error) {
	entry, err := m.repo.Restore(ctx, command.StorageID, command.CallerUUID)
	switch {
	case errors.Is(err, errs.ErrNotFound):
		return cqrs.Outcome{Result: refused("&cEsse item não está mais no baú.")}, nil
	case errors.Is(err, ErrNotOwner):
		// The caller is not the owner. Putting it back would take an item out
		// of one player's chest and into another's.
		return cqrs.Outcome{Result: refused("&cEsse item não é seu.")}, nil
	case errors.Is(err, ErrChestFull):
		// The item is NOT lost: the row stays in the database, marked as
		// removed. The player has to free a slot and take it again, and the
		// sentence says exactly that — an "ok" here would claim an item that is
		// not in the chest.
		return cqrs.Outcome{Result: refused(
			"&cO baú está cheio e o item não pôde voltar. Esvazie um slot e " +
				"clique no item de novo.")}, nil
	case err != nil:
		return cqrs.Outcome{}, err
	}
	return cqrs.Outcome{Result: ui.Result{
		OK: true,
		Message: fmt.Sprintf(
			"&eA mochila não tinha espaço: &f%d %s&e voltaram para o baú.",
			entry.Qty, ui.StripColors(entry.ItemName)),
	}}, nil
}

// Trim corrects a deposit to the units that really left the inventory.
//
// The flow it belongs to: the deposit committed a row for N units and asked the
// plugin to take the stack; the plugin found fewer than N in the inventory (the
// stack was dropped, stored or lost in a death between the two), and the chest
// must match reality. Without this the chest would hold units the player never
// handed over — an item created from nothing.
//
// Idempotent for the same reason the restore is: a row already trimmed is not
// live any more when `taken` is zero, and the replay finds nothing to do.
func (m *Module) Trim(ctx context.Context, command TrimCommand) (cqrs.Outcome, error) {
	entry, err := m.repo.Trim(ctx, command.StorageID, command.CallerUUID, command.Taken)
	switch {
	case errors.Is(err, errs.ErrNotFound):
		return cqrs.Outcome{Result: refused("&cEsse item não está mais no baú.")}, nil
	case errors.Is(err, ErrNotOwner):
		return cqrs.Outcome{Result: refused("&cEsse item não é seu.")}, nil
	case errors.Is(err, ErrTooManyUnits):
		return cqrs.Outcome{Result: refused(
			"&cO baú não pode ter mais unidades do que foi guardado.")}, nil
	case err != nil:
		return cqrs.Outcome{}, err
	}
	if entry.Qty <= 0 {
		return cqrs.Outcome{Result: ui.Result{
			OK:      true,
			Message: "&eO item não estava mais na mochila: o depósito foi desfeito.",
		}}, nil
	}
	return cqrs.Outcome{Result: ui.Result{
		OK: true,
		Message: fmt.Sprintf(
			"&eSó &f%d %s&e estavam na mochila: o baú ficou com o que saiu.",
			entry.Qty, ui.StripColors(entry.ItemName)),
	}}, nil
}

/* ---------------------------------------------------------------- support */

// cutSlot reads "storage.slot.<n>" into n.
func cutSlot(key string) (int, bool) {
	rest, ok := strings.CutPrefix(key, SlotKeyPrefix)
	if !ok {
		return 0, false
	}
	return parseSlot(rest)
}

// parseSlot accepts only a slot inside the chest. Out-of-range keys are refused
// before the database, so a hand-written key cannot address somebody else's row.
func parseSlot(raw string) (int, bool) {
	slot, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil || slot < 0 || slot >= Slots {
		return 0, false
	}
	return slot, true
}

func materialOr(material string) string {
	if material == "" {
		return "STONE"
	}
	return material
}

func itemNameOr(name, material string) string {
	if name != "" {
		return name
	}
	if material != "" {
		return material
	}
	return "Item"
}

func clampAmount(qty int) int {
	if qty <= 0 {
		return 1
	}
	if qty > 64 {
		return 64
	}
	return qty
}

func refused(message string) ui.Result {
	return ui.Result{OK: false, Message: message}
}
