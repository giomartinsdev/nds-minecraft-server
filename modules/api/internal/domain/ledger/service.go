// Package ledger draws the player's wallet statement.
//
// ## Why it reads the money tables instead of copying them
//
// Every coin movement the server records already lives in tables that are the
// truth: `shop.sales` records each purchase (buyer and seller sides) and the tax,
// `coins.welcome_bonuses` the first-join bonus and `missions.daily_claims` each reward. A
// statement table would be a second copy of the same facts and would drift the
// first time a module forgot to append. The statement is a UNION over the
// truth, newest first, capped — a history that cannot disagree with the
// balance.
package ledger

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/domain/menu"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/shared/ui"
)

// ItemKeyPrefix + id is one statement row. The rows do not exist in
// `content.screen_items`: clicking one answers "read only" instead of the database's
// "Slot vazio", which would look like a defect in an item that has a name and
// an amount.
const ItemKeyPrefix = "ledger.item."

// Module plugs the statement into the screen kernel.
type Module struct {
	repo *Repo
	now  func() time.Time
}

// NewModule wires the repository.
func NewModule(repo *Repo, now func() time.Time) *Module {
	if now == nil {
		now = time.Now
	}
	return &Module{repo: repo, now: now}
}

func (*Module) Name() string { return "ledger" }

func (m *Module) Renderers() map[string]menu.Renderer {
	return map[string]menu.Renderer{
		"ledger": m.renderLedger,
	}
}

// The statement has no actions, no prompts and no `{placeholders}` of its own:
// every row is a fact the database already recorded, and a fact has no verb.
func (*Module) Actions() map[string]menu.ActionHandler { return nil }
func (*Module) Prompts() map[string]menu.ActionHandler { return nil }
func (*Module) Placeholders(context.Context, menu.Request) (map[string]string, error) {
	return nil, nil
}

// renderLedger draws the viewer's statement, newest first, paginated like the
// Forbes. The screen belongs to ONE viewer: every row is theirs.
func (m *Module) renderLedger(ctx context.Context, req menu.Request) (menu.Fragment, error) {
	rows, err := m.repo.Statement(ctx, req.Player.UUID)
	if err != nil {
		return menu.Fragment{}, err
	}
	items := []ui.Item{}
	if len(rows) == 0 {
		slots := listSlots(req.Screen0)
		items = append(items, notice(slots, "Carteira parada",
			"&7Nada ainda: nenhuma compra,", "&7venda ou missão.", "",
			"&eAbra o NDSCoin e cumpra uma missão!"))
		return menu.Fragment{Items: items}, nil
	}
	page := ui.PageOf(req.Slug)
	start, end, pages, slots := ui.PageBand(req.Screen0.ListSlots, req.Screen0.Size, len(rows), page)
	for i, row := range rows[start:end] {
		items = append(items, m.row(slots[i], row))
	}
	items = append(items, ui.Pager(page, pages, "ledger")...)
	return menu.Fragment{Items: items}, nil
}

// row renders one movement. The icon is the item's own material for a
// purchase or sale — the statement shows WHAT moved, not an abstraction.
func (*Module) row(slot int, row Row) ui.Item {
	var title string
	var lore []string
	switch row.Kind {
	case KindBuy:
		title = "&f&l" + row.ItemName
		lore = []string{
			fmt.Sprintf("&7Compra: &f%d&7x, &f%s NDSC", row.Qty, ui.AddThousands(int(row.Total))),
			fmt.Sprintf("&7De: &f%s", row.Other),
		}
		if row.Refunded {
			lore = append(lore, "&cEstornado.")
		}
	case KindSell:
		title = "&f&l" + row.ItemName
		lore = []string{
			fmt.Sprintf("&7Venda: &f%d&7x por &f%s NDSC", row.Qty, ui.AddThousands(int(row.Total))),
			fmt.Sprintf("&7Para: &f%s", row.Other),
		}
		if row.Refunded {
			lore = append(lore, "&cEstornado.")
		}
	case KindTax:
		title = "&c&lImposto da venda"
		lore = []string{
			fmt.Sprintf("&7Imposto de &f%s NDSC&7 recolhido", ui.AddThousands(int(row.Total))),
			fmt.Sprintf("&7Comprador: &f%s", row.Other),
		}
		if row.Refunded {
			lore = append(lore, "&aDevolvido no estorno.")
		}
	case KindWelcome:
		title = "&6&lBônus de boas-vindas"
		lore = []string{
			fmt.Sprintf("&7Você ganhou &f%s NDSC&7 por entrar", ui.AddThousands(int(row.Total))),
			"&7pela primeira vez no servidor.",
		}
	case KindMission:
		title = "&e&lMissão cumprida"
		lore = []string{
			fmt.Sprintf("&7Recompensa: &f%s NDSC", ui.AddThousands(int(row.Total))),
		}
		if row.Other != "" {
			lore = append(lore, fmt.Sprintf("&7Missão: &f%s", row.Other))
		}
	case KindContract:
		title = "&6&lContrato cumprido"
		lore = []string{
			fmt.Sprintf("&7Recompensa: &f%s NDSC", ui.AddThousands(int(row.Total))),
		}
		if row.Other != "" {
			lore = append(lore, fmt.Sprintf("&7Contrato: &f%s", row.Other))
		}
	case KindPixOut:
		title = "&a&lPix enviado"
		lore = []string{
			fmt.Sprintf("&7Você enviou &f%s NDSC", ui.AddThousands(int(row.Total))),
			fmt.Sprintf("&7Para: &f%s", row.Other),
		}
	case KindPixIn:
		title = "&f&lPix recebido"
		lore = []string{
			fmt.Sprintf("&7Você recebeu &f%s NDSC", ui.AddThousands(int(row.Total))),
			fmt.Sprintf("&7De: &f%s", row.Other),
		}
	default:
		title = "&f&lResgate diário"
		lore = []string{
			fmt.Sprintf("&7Você ganhou &f%s NDSC", ui.AddThousands(int(row.Total))),
		}
	}
	lore = append(lore, "", "&8"+row.At.In(ui.Brazil).Format("02/01/2006 15:04"))
	return ui.Item{
		Slot:     slot,
		Key:      ItemKeyPrefix + row.ID,
		Material: row.Material,
		Name:     title,
		Lore:     lore,
		Amount:   1,
		Glow:     false,
	}
}

// ResolveKey answers a click on a statement row or navigates the pager.
func (*Module) ResolveKey(_ context.Context, key string, req menu.Request) (ui.Action, bool) {
	switch {
	case key == "ledger.page.prev":
		page := ui.PageOf(req.Slug)
		if page > 1 {
			return ui.Action{Type: "open", Screen: fmt.Sprintf("ledger:%d", page-1)}, true
		}
		return ui.Action{Type: "noop"}, true
	case key == "ledger.page.next":
		page := ui.PageOf(req.Slug)
		return ui.Action{Type: "open", Screen: fmt.Sprintf("ledger:%d", page+1)}, true
	case strings.HasPrefix(key, ItemKeyPrefix):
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
