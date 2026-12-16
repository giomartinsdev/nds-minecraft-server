package ndscoin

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
	screenID   = "ndscoin"
	headerSlot = 4
)

// missionSlots is the band the five missions occupy: the centred five of the
// fourth row, leaving the edges of the chest empty.
var missionSlots = []int{29, 30, 31, 32, 33}

// HiddenKeys maps a screen BASE id to the seed keys this module hides while it
// is off. The row stays in the database, so the icon catalog keeps its entry.
func HiddenKeys() map[string][]string {
	return map[string][]string{"nds": {MainKey}}
}

// Module plugs the NDSCoin screen into the kernel.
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
		ActionClaim: m.claim,
	}
}

func (*Module) Prompts() map[string]menu.ActionHandler { return nil }

func (*Module) Placeholders(context.Context, menu.Request) (map[string]string, error) {
	return nil, nil
}

// ResolveKey turns a mission row into its claim action. The mission id travels
// in the key; the action decides whether it is today's.
func (*Module) ResolveKey(_ context.Context, key string, _ menu.Request) (ui.Action, bool) {
	id, ok := strings.CutPrefix(key, MissionPrefix)
	if !ok {
		return ui.Action{}, false
	}
	return ui.Action{Type: ActionClaim, Ref: id}, true
}

/* --------------------------------------------------------------- renderers */

// render draws the wallet header and the five missions of the day.
//
// The Pix button and the frame are seed rows: they are layout, not a number
// that changes per player. Only what depends on the viewer is drawn here.
func (m *Module) render(ctx context.Context, req menu.Request) (menu.Fragment, error) {
	wallet, err := m.repo.Wallet(ctx, req.Player.UUID)
	if err != nil {
		return menu.Fragment{}, err
	}
	missions := MissionsFor(m.now())
	base, claimed, err := m.repo.Snapshot(ctx, req.Player, req.Stats, m.day())
	if err != nil {
		return menu.Fragment{}, err
	}

	items := []ui.Item{
		{
			Slot:     headerSlot,
			Key:      "ndscoin.info",
			Material: "GOLD_INGOT",
			Name:     "&6&lNDSCoin",
			Lore: []string{
				fmt.Sprintf("&7Seu saldo: &f%s NDSC", ui.AddThousands(int(wallet.Balance))),
				"",
				"&7Envie NDSCoins pelo Pix",
				"&7ou cumpra as missões do dia.",
				"",
				"&8As missões mudam à meia-noite.",
			},
			Amount: 1,
		},
	}

	for i, mission := range missions {
		if i >= len(missionSlots) {
			break
		}
		current := progressOf(mission.Metric, req.Stats, base)
		if current > mission.Target {
			current = mission.Target
		}
		items = append(items, missionItem(missionSlots[i], mission, current, claimed[mission.ID]))
	}
	return menu.Fragment{Items: items}, nil
}

func missionItem(slot int, mission Mission, current int64, claimed bool) ui.Item {
	lore := []string{
		fmt.Sprintf("&7Progresso: &f%s&7/&f%s",
			ui.AddThousands(int(current)), ui.AddThousands(int(mission.Target))),
		fmt.Sprintf("&7Recompensa: &f%s NDSC", ui.AddThousands(int(mission.Reward))),
		"",
	}
	switch {
	case claimed:
		lore = append(lore, "&aResgatada hoje.")
	case current >= mission.Target:
		lore = append(lore, "&eClique para resgatar!")
	default:
		lore = append(lore, "&7Jogue para avançar.")
	}
	return ui.Item{
		Slot:     slot,
		Key:      MissionPrefix + mission.ID,
		Material: mission.Material,
		Name:     "&e&l" + mission.Title,
		Lore:     lore,
		Amount:   1,
		Glow:     current >= mission.Target && !claimed,
	}
}

/* ----------------------------------------------------------------- actions */

// claim pays one completed mission. Every refusal happens before any write or
// inside the transaction, so a click never half-claims.
func (m *Module) claim(ctx context.Context, req menu.Request, action ui.Action) (ui.Result, []cqrs.Event, error) {
	mission, ok := MissionByID(m.day(), strings.TrimSpace(action.Ref))
	if !ok || !isToday(mission.ID, m.now()) {
		return refusal("&cEssa missão não está disponível hoje."), nil, nil
	}

	wallet, claimed, err := m.repo.Claim(ctx, req.Player, mission, m.day(), req.Stats)
	switch {
	case errors.Is(err, ErrAlreadyClaimed):
		return refusal("&eVocê já resgatou essa missão hoje. Volte amanhã."), nil, nil
	case errors.Is(err, ErrNotComplete):
		return refusal("&cMissão incompleta: continue jogando para resgatar."), nil, nil
	case err != nil:
		return ui.Result{}, nil, err
	}
	if !claimed {
		return refusal("&eVocê já resgatou essa missão hoje. Volte amanhã."), nil, nil
	}

	rendered, err := req.Render(ctx, req.Screen)
	if err != nil {
		return ui.Result{}, nil, err
	}
	events := []cqrs.Event{Claimed{
		PlayerID: req.Player.UUID,
		Player:   req.Player.Name,
		Mission:  mission.ID,
		Reward:   mission.Reward,
		Balance:  wallet.Balance,
		At:       m.now(),
	}}
	return ui.Result{
		OK: true,
		Message: fmt.Sprintf("&aMissão cumprida: &f+%s NDSC&a! Seu saldo: &f%s NDSC&a.",
			ui.AddThousands(int(mission.Reward)), ui.AddThousands(int(wallet.Balance))),
		Sound: ui.SoundCoin,
		Open:  &rendered,
	}, events, nil
}

func refusal(message string) ui.Result {
	return ui.Result{OK: false, Message: message}
}

/* ----------------------------------------------------------------- helpers */

func (m *Module) day() string {
	return Day(m.now())
}

// EnsureBaseline records the day's baseline on the first online poll so the
// mission counts from login (or midnight) instead of from the first screen open.
func (m *Module) EnsureBaseline(ctx context.Context, playerUUID string, now time.Time, stats ui.Stats) error {
	return m.repo.EnsureBaseline(ctx, playerUUID, Day(now), stats)
}

// Finished is the slice of the module the live feed needs: today's missions the
// player already reached but has not claimed, from the statistics of an instant.
// Keeping it on the module gives the feed the same rotation and the same day the
// screen uses, without a second copy of either.
func (m *Module) Finished(ctx context.Context, playerUUID string, now time.Time, stats ui.Stats) ([]Mission, error) {
	return m.repo.Finished(ctx, playerUUID, now, stats)
}

func isToday(id string, now time.Time) bool {
	for _, mission := range MissionsFor(now) {
		if mission.ID == id {
			return true
		}
	}
	return false
}
