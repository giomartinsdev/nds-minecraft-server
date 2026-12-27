package contracts

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/domain/menu"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/shared/cqrs"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/shared/ui"
)

const (
	screenID   = "contracts"
	headerSlot = 4
)

// contractSlots is the band the three daily contracts occupy, centred in the
// bottom row. Header stays on slot 4, close on slot 53 (from the seed).
var contractSlots = []int{29, 31, 33}

// Module plugs the contracts screen into the kernel.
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

func (*Module) Name() string { return Name }

func (m *Module) Renderers() map[string]menu.Renderer {
	return map[string]menu.Renderer{
		screenID: m.render,
	}
}

func (m *Module) Actions() map[string]menu.ActionHandler {
	return map[string]menu.ActionHandler{
		ActionSelect:       m.selectContract,
		ActionChestConfirm: m.confirmChest,
		ActionChestCancel:  m.cancelChest,
	}
}

func (*Module) Prompts() map[string]menu.ActionHandler { return nil }

func (*Module) Placeholders(context.Context, menu.Request) (map[string]string, error) {
	return nil, nil
}

// ResolveKey turns a contract row into its select/claim action, and the two
// chest controls into their handlers. The contract id travels in the key or in
// the chest slug.
func (*Module) ResolveKey(_ context.Context, key string, req menu.Request) (ui.Action, bool) {
	if id, ok := strings.CutPrefix(key, ContractPrefix); ok {
		return ui.Action{Type: ActionSelect, Ref: id}, true
	}
	switch key {
	case ContractChestConfirmKey:
		return ui.Action{Type: ActionChestConfirm, Ref: req.Slug}, true
	case ContractChestCancelKey:
		return ui.Action{Type: ActionChestCancel, Ref: req.Slug}, true
	}
	return ui.Action{}, false
}

/* --------------------------------------------------------------- renderers */

// render draws the header and the day's three contracts. The player's active
// contract (if any) shows progress; after the contract is claimed the row says
// so and the other two remain locked until tomorrow.
func (m *Module) render(ctx context.Context, req menu.Request) (menu.Fragment, error) {
	wallet, err := m.repo.Wallet(ctx, req.Player.UUID)
	if err != nil {
		return menu.Fragment{}, err
	}
	now := m.now()
	base, accepted, err := m.repo.Snapshot(ctx, req.Player, req.Stats, Day(now))
	if err != nil {
		return menu.Fragment{}, err
	}

	items := []ui.Item{
		{
			Slot:     headerSlot,
			Key:      "contracts.info",
			Material: "VILLAGER_SPAWN_EGG",
			Name:     "&6&lContratos do vilarejo",
			Lore: []string{
				fmt.Sprintf("&7Seu saldo: &f%s NDSC", ui.AddThousands(int(wallet.Balance))),
				"",
				"&7Escolha &f1 contrato&7 por dia.",
				"&7Conclua e resgate no mesmo lugar.",
				"",
				"&8Os contratos mudam à meia-noite.",
			},
			Amount: 1,
		},
	}

	contracts := ContractsFor(now)
	for i, contract := range contracts {
		if i >= len(contractSlots) {
			break
		}
		current := int64(0)
		if accepted != nil && accepted.ContractID == contract.ID && contract.Kind == KindStat {
			current = progressOf(contract.Metric, req.Stats, base)
			if current > contract.Target {
				current = contract.Target
			}
		}
		items = append(items, contractItem(contractSlots[i], contract, current, accepted))
	}
	return menu.Fragment{Items: items}, nil
}

func contractItem(slot int, contract Contract, current int64, accepted *Acceptance) ui.Item {
	kindLabel := "&aMissão"
	if contract.Kind == KindDelivery {
		kindLabel = "&bEntrega"
	}
	lore := []string{
		kindLabel + " &8• &7Recompensa: &f" + ui.AddThousands(int(contract.Reward)) + " NDSC",
		"",
		"&7Objetivo: &f" + contract.Objective(),
	}
	active := accepted != nil && accepted.ContractID == contract.ID
	complete := active && !accepted.Claimed &&
		(contract.Kind == KindStat && current >= contract.Target)
	glow := false

	switch {
	case accepted == nil:
		lore = append(lore, "", "&eClique para aceitar este contrato.")
	case active && accepted.Claimed:
		lore = append(lore, "", "&aContrato concluído hoje.")
	case active && contract.Kind == KindStat:
		lore = append(lore, fmt.Sprintf("&7Progresso: &f%s&7/&f%s",
			ui.AddThousands(int(current)), ui.AddThousands(int(contract.Target))), "")
		if complete {
			lore = append(lore, "&eClique para resgatar!")
			glow = true
		} else {
			lore = append(lore, "&7Continue jogando para cumprir.")
		}
	case active && contract.Kind == KindDelivery:
		lore = append(lore, "", "&eClique para abrir o baú de entrega.")
	case accepted != nil && accepted.ContractID != contract.ID:
		lore = append(lore, "", "&8Você já está com outro contrato hoje.")
	}

	material := contract.Material
	if material == "" {
		material = "PAPER"
	}
	return ui.Item{
		Slot:     slot,
		Key:      ContractPrefix + contract.ID,
		Material: material,
		Name:     "&e&l" + contract.Title,
		Lore:     lore,
		Amount:   1,
		Glow:     glow,
	}
}

/* ----------------------------------------------------------------- actions */

// selectContract handles a click on one contract row: accept it if the player
// has none today, or claim/open the chest when it is the active one.
func (m *Module) selectContract(ctx context.Context, req menu.Request, action ui.Action) (ui.Result, []cqrs.Event, error) {
	now := m.now()
	day := Day(now)
	contract, ok := ContractForDay(now, strings.TrimSpace(action.Ref))
	if !ok {
		return refusal("&cEsse contrato não está disponível hoje."), nil, nil
	}

	accepted, inserted, err := m.repo.Accept(ctx, req.Player, contract, day, req.Stats)
	if err != nil {
		return ui.Result{}, nil, err
	}
	if inserted {
		if contract.Kind == KindDelivery {
			return deliveryChest(contract, "&aContrato aceito: &f"+contract.Title+"&a. Deposite os itens no baú."), nil, nil
		}
		rendered, err := req.Render(ctx, screenID)
		if err != nil {
			return ui.Result{}, nil, err
		}
		return ui.Result{
			OK:      true,
			Message: "&aContrato aceito: &f" + contract.Title + "&a.",
			Sound:   ui.SoundCreate,
			Open:    &rendered,
		}, nil, nil
	}
	if accepted == nil {
		return refusal("&cNão consegui carregar o seu contrato de hoje. Tente de novo."), nil, nil
	}
	if accepted.Claimed {
		return refusal("&eVocê já concluiu o contrato de hoje. Volte amanhã."), nil, nil
	}
	if accepted.ContractID != contract.ID {
		return refusal(fmt.Sprintf(
			"&cVocê já está com outro contrato hoje: &f%s&c. Conclua ele primeiro.",
			accepted.Name)), nil, nil
	}

	switch contract.Kind {
	case KindDelivery:
		return deliveryChest(contract, "&eDeposite no baú os itens do contrato."), nil, nil
	case KindStat:
		wallet, claimed, err := m.repo.ClaimStat(ctx, req.Player, contract, day, req.Stats)
		switch {
		case errors.Is(err, ErrAlreadyClaimed):
			return refusal("&eVocê já resgatou esse contrato hoje. Volte amanhã."), nil, nil
		case errors.Is(err, ErrNotComplete):
			return refusal("&cContrato incompleto: continue jogando para cumprir."), nil, nil
		case err != nil:
			return ui.Result{}, nil, err
		}
		if !claimed {
			return refusal("&eVocê já resgatou esse contrato hoje. Volte amanhã."), nil, nil
		}
		return m.claimedResult(ctx, req, contract, wallet), []cqrs.Event{Claimed{
			PlayerID: req.Player.UUID,
			Player:   req.Player.Name,
			Contract: contract.ID,
			Kind:     string(contract.Kind),
			Reward:   contract.Reward,
			Balance:  wallet.Balance,
			At:       now,
		}}, nil
	}
	return refusal("&cEsse contrato não pode ser concluído."), nil, nil
}

func deliveryChest(contract Contract, message string) ui.Result {
	return ui.Result{
		OK:      true,
		Message: message,
		Sound:   ui.SoundCreate,
		Chest: &ui.Chest{
			Screen:     ContractChestScreen + ":" + contract.ID,
			Title:      "&e&lEntregar contrato",
			ConfirmKey: ContractChestConfirmKey,
			CancelKey:  ContractChestCancelKey,
			Slots:      36,
		},
	}
}

func (m *Module) claimedResult(ctx context.Context, req menu.Request, contract Contract, wallet Wallet) ui.Result {
	// Always redraw the contracts screen, not req.Screen: a delivery contract is
	// confirmed from `contracts_chest:<id>`, which has no template.
	rendered, err := req.Render(ctx, screenID)
	if err != nil {
		// The payout already committed; without a re-render the plugin still
		// shows the success message and keeps the old menu.
		return ui.Result{
			OK: true,
			Message: fmt.Sprintf("&aContrato cumprido: &f+%s NDSC&a! Seu saldo: &f%s NDSC&a.",
				ui.AddThousands(int(contract.Reward)), ui.AddThousands(int(wallet.Balance))),
			Sound: ui.SoundCoin,
		}
	}
	return ui.Result{
		OK: true,
		Message: fmt.Sprintf("&aContrato cumprido: &f+%s NDSC&a! Seu saldo: &f%s NDSC&a.",
			ui.AddThousands(int(contract.Reward)), ui.AddThousands(int(wallet.Balance))),
		Sound: ui.SoundCoin,
		Open:  &rendered,
	}
}

// confirmChest validates the items deposited in the delivery chest and pays the
// contract. On refusal it returns ok:false, so the plugin keeps the chest open
// with the items still inside.
func (m *Module) confirmChest(ctx context.Context, req menu.Request, action ui.Action) (ui.Result, []cqrs.Event, error) {
	now := m.now()
	day := Day(now)
	contract, ok := ContractForDay(now, strings.TrimSpace(action.Ref))
	if !ok || contract.Kind != KindDelivery {
		return refusal("&cEsse contrato não está disponível hoje."), nil, nil
	}

	total := 0
	have := false
	for _, it := range req.Chest {
		if strings.TrimSpace(it.Material) == "" && strings.TrimSpace(it.Data) == "" && it.Amount <= 0 {
			continue
		}
		if strings.TrimSpace(it.Data) == "" || it.Amount <= 0 {
			return refusal("&cTem um item inválido no baú. Tire e coloque de novo."), nil, nil
		}
		if normalizeMaterial(it.Material) != normalizeMaterial(contract.ItemMaterial) {
			return refusal(fmt.Sprintf(
				"&cEsse contrato pede &f%s&c, mas você colocou outro item no baú.",
				contract.ItemName)), nil, nil
		}
		total += it.Amount
		have = true
	}
	if !have || total <= 0 {
		return refusal(fmt.Sprintf(
			"&cColoque &f%d&c de &f%s&c no baú antes de confirmar.",
			contract.Quantity, contract.ItemName)), nil, nil
	}
	if total != contract.Quantity {
		return refusal(fmt.Sprintf(
			"&cEsse contrato pede exatamente &f%d&c de &f%s&c (você colocou &f%d&c).",
			contract.Quantity, contract.ItemName, total)), nil, nil
	}

	wallet, claimed, err := m.repo.ClaimDelivery(ctx, req.Player, contract, day)
	switch {
	case errors.Is(err, ErrNotAccepted):
		return refusal("&cAceite esse contrato antes de entregar os itens."), nil, nil
	case errors.Is(err, ErrAlreadyClaimed):
		return refusal("&eVocê já resgatou esse contrato hoje. Volte amanhã."), nil, nil
	case errors.Is(err, ErrOtherContract):
		return refusal("&cEsse não é o seu contrato ativo de hoje."), nil, nil
	case err != nil:
		return ui.Result{}, nil, err
	}
	if !claimed {
		return refusal("&eVocê já resgatou esse contrato hoje. Volte amanhã."), nil, nil
	}
	result := m.claimedResult(ctx, req, contract, wallet)
	return result, []cqrs.Event{Claimed{
		PlayerID: req.Player.UUID,
		Player:   req.Player.Name,
		Contract: contract.ID,
		Kind:     string(contract.Kind),
		Reward:   contract.Reward,
		Balance:  wallet.Balance,
		At:       now,
	}}, nil
}

func (m *Module) cancelChest(_ context.Context, _ menu.Request, _ ui.Action) (ui.Result, []cqrs.Event, error) {
	return ui.Result{OK: true, Close: true}, nil, nil
}

func refusal(message string) ui.Result {
	return ui.Result{OK: false, Message: message}
}
