package pix

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/domain/menu"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/shared/cqrs"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/shared/ui"
)

// Name is the module id on the switchboard and in `ops.module_flags`.
const Name = "pix"

// MainKey is the screen's door. The kernel hides it while the module is off.
// It is NOT a home button: the Pix lives inside the NDSCoin root, centered on
// its top row. `main.pix` was the v1 home shortcut and no longer exists.
const MainKey = "ndscoin.pix"

// Derived keys. They are not stored in `content.screen_items`: the recipient list comes
// from the online roster the plugin sends with the click.
const (
	// SendPrefix + the recipient's uuid + "." + their name is one row of the
	// list. The uuid is what the wallet uses; the name is what the player reads.
	SendPrefix = "pix.send."
	// ActionSend opens the amount prompt for the recipient in Ref.
	ActionSend = "pix.send"
	// PromptAmount asks for the amount; the prompt id carries the transfer id,
	// the recipient uuid and the recipient name.
	PromptAmount = "pix_valor"

	screenID   = "pix"
	headerSlot = 4
)

// SeedFlag is intentionally absent: a fresh database starts with Pix ON. The
// module has a switch like the others, but a new feature that nobody can find
// without visiting the admin panel would look broken.

// HiddenKeys maps a screen BASE id to the seed keys this module hides while it
// is off. The row stays in the database, so the icon catalog keeps its entry.
func HiddenKeys() map[string][]string {
	return map[string][]string{"ndscoin": {MainKey}}
}

// Module plugs the Pix screen into the kernel. Unlike the hearts, the money is
// OURS: the transfer happens here, in one Postgres transaction.
type Module struct {
	repo  *Repo
	newID func() string
	now   func() time.Time
}

// NewModule wires the repository.
func NewModule(repo *Repo) *Module {
	return &Module{repo: repo, newID: randomID, now: time.Now}
}

func (*Module) Name() string { return Name }

func (m *Module) Renderers() map[string]menu.Renderer {
	return map[string]menu.Renderer{
		screenID: m.renderPix,
	}
}

func (m *Module) Actions() map[string]menu.ActionHandler {
	return map[string]menu.ActionHandler{
		ActionSend: m.askAmount,
	}
}

func (m *Module) Prompts() map[string]menu.ActionHandler {
	return map[string]menu.ActionHandler{
		PromptAmount: m.transfer,
	}
}

func (*Module) Placeholders(context.Context, menu.Request) (map[string]string, error) {
	return nil, nil
}

// ResolveKey recognizes the pager rows and every recipient row. A self-target
// is passed through as a normal send; `askAmount` refuses it with an `ok:false`
// answer, which is what keeps the plugin showing the sentence instead of a
// prompt it would only reject afterwards.
func (m *Module) ResolveKey(_ context.Context, key string, req menu.Request) (ui.Action, bool) {
	if key == screenID+".page.prev" || key == screenID+".page.next" {
		return ui.Action{Type: "open", Screen: m.pagerScreen(req, key)}, true
	}
	rest, ok := strings.CutPrefix(key, SendPrefix)
	if !ok {
		return ui.Action{}, false
	}
	targetUUID, targetName, ok := parseTarget(rest)
	if !ok {
		return ui.Action{Type: "message", Text: "&cDestinatário inválido."}, true
	}
	return ui.Action{Type: ActionSend, Ref: targetUUID + "." + targetName}, true
}

/* --------------------------------------------------------------- renderers */

// renderPix is the online roster minus the viewer. Every row carries the
// recipient's CURRENT balance, read in one query; the header carries the
// viewer's, so the player knows how much they can send without leaving the
// screen.
func (m *Module) renderPix(ctx context.Context, req menu.Request) (menu.Fragment, error) {
	slots := listSlots(req.Screen0)
	others := othersOf(req.Hearts.Roster, req.Player)

	page := ui.PageOf(req.Slug)
	start, end, pages, band := ui.PageBand(slots, req.Screen0.Size, len(others), page)
	page = clampPage(page, pages)

	ids := make([]string, 0, end-start+1)
	ids = append(ids, req.Player.UUID)
	for _, player := range others[start:end] {
		ids = append(ids, player.UUID)
	}
	balances, err := m.repo.Balances(ctx, ids)
	if err != nil {
		return menu.Fragment{}, err
	}

	items := []ui.Item{header(balances[req.Player.UUID])}
	for i, slot := range band {
		player := others[start+i]
		items = append(items, ui.Item{
			Slot:     slot,
			Key:      SendPrefix + player.UUID + "." + player.Name,
			Material: "PLAYER_HEAD",
			Name:     "&f" + player.Name,
			Lore: []string{
				fmt.Sprintf("&7Saldo: &f%s NDSC", ui.AddThousands(int(balances[player.UUID]))),
				"",
				"&eClique para enviar.",
			},
			Amount: 1,
			Head:   &ui.Head{Name: player.Name, UUID: player.UUID},
		})
	}
	if len(others) == 0 {
		items = append(items, notice(slots, "Ninguém online",
			"&7Não há outro jogador para",
			"&7receber um Pix agora."))
	}
	items = append(items, ui.Pager(page, pages, screenID)...)
	return menu.Fragment{Items: items}, nil
}

func header(balance int64) ui.Item {
	return ui.Item{
		Slot:     headerSlot,
		Key:      "pix.info",
		Material: "GOLD_NUGGET",
		Name:     "&a&lPix",
		Lore: []string{
			fmt.Sprintf("&7Seu saldo: &f%s NDSC", ui.AddThousands(int(balance))),
			"",
			"&7Escolha quem recebe.",
			"&7A transferência é imediata.",
		},
		Amount: 1,
	}
}

/* ----------------------------------------------------------------- actions */

// askAmount turns a recipient row into the value question. The transfer id is
// born HERE, once per question; the answer carries it back and that is what
// makes a retried answer idempotent.
func (m *Module) askAmount(_ context.Context, req menu.Request, action ui.Action) (ui.Result, []cqrs.Event, error) {
	targetUUID, targetName, ok := parseTarget(action.Ref)
	if !ok {
		return refusal("&cDestinatário inválido.")
	}
	if samePlayer(targetUUID, targetName, req.Player) {
		return refusal("&cVocê não pode enviar um Pix para si mesmo.")
	}
	return ui.Result{OK: true, Prompt: &ui.Prompt{
		ID:    fmt.Sprintf("%s:%s:%s:%s", PromptAmount, m.newID(), targetUUID, targetName),
		Title: "Valor em NDSC",
		Text:  fmt.Sprintf("&aPix para &f%s&a. Digite o valor em NDSC.", targetName),
	}}, nil, nil
}

// transfer validates the typed value and performs the atomic move. Every
// refusal happens BEFORE the transaction (bad amount) or INSIDE it (balance),
// so a failed answer never leaves a half-transfer behind.
func (m *Module) transfer(ctx context.Context, req menu.Request, action ui.Action) (ui.Result, []cqrs.Event, error) {
	transferID, targetUUID, targetName, ok := parseAnswer(action.Ref)
	if !ok {
		return refusal("&cPix inválido. Abra a tela de novo.")
	}
	if req.Player.UUID == "" {
		return refusal("&cJogador não identificado.")
	}
	amount, err := strconv.ParseInt(strings.TrimSpace(action.Text), 10, 64)
	if err != nil || amount <= 0 {
		return refusal("&cDigite um valor inteiro maior que zero.")
	}

	receipt, err := m.repo.Transfer(ctx, Transfer{
		ID:       transferID,
		FromUUID: req.Player.UUID,
		FromName: req.Player.Name,
		ToUUID:   targetUUID,
		ToName:   targetName,
		Amount:   amount,
	})
	switch {
	case errors.Is(err, ErrInsufficient):
		return refusal("&cSaldo insuficiente para este Pix.")
	case errors.Is(err, ErrSelfTransfer):
		return refusal("&cVocê não pode enviar um Pix para si mesmo.")
	case errors.Is(err, ErrInvalidAmount):
		return refusal("&cDigite um valor inteiro maior que zero.")
	case errors.Is(err, ErrIDConflict):
		return refusal("&cEsse Pix já foi usado com outro valor.")
	case err != nil:
		return ui.Result{}, nil, err
	}

	if receipt.Duplicate {
		return ui.Result{OK: true,
			Message: "&eEsse Pix já foi processado; nada foi cobrado de novo."}, nil, nil
	}
	return ui.Result{OK: true, Message: fmt.Sprintf(
			"&aPix enviado: &f%s NDSC&a para &f%s&a. Seu saldo: &f%s NDSC&a.",
			ui.AddThousands(int(amount)), targetName,
			ui.AddThousands(int(receipt.FromBalance))),
			// The sender's sentence above goes only to the sender's chat. Without
			// this command the recipient would watch the balance grow with no idea
			// where the coins came from.
			Command: noticeLine(targetName, amount, receipt.ToBalance, req.Player.Name)},
		[]cqrs.Event{Transferred{
			ID:       transferID,
			FromUUID: req.Player.UUID,
			FromName: req.Player.Name,
			ToUUID:   targetUUID,
			ToName:   targetName,
			Amount:   amount,
			At:       m.now(),
		}}, nil
}

func refusal(message string) (ui.Result, []cqrs.Event, error) {
	return ui.Result{OK: false, Message: message}, nil, nil
}

/* --------------------------------------------------------- recipient chat */

// chatPart is one piece of a `tellraw` line. The JSON tags are the Minecraft
// component keys, not ours.
type chatPart struct {
	Text  string `json:"text"`
	Color string `json:"color,omitempty"`
	Bold  bool   `json:"bold,omitempty"`
}

// noticeLine builds the line that tells the RECIPIENT the Pix arrived.
//
// ## Why a command and not Result.Announce
//
// Announce is a broadcast: every player would read how much someone else
// received. Here there is exactly one reader, so the line addresses them by
// name. The plugin runs a `!` line as the CONSOLE, which is how a click that
// travels through the API can reach a SECOND player's chat — the same contract
// the hearts verbs use, one step earlier (a chat line, not an inventory).
//
// ## Why a selector and not the bare name
//
// `/tellraw Bia ...` prints "No player was found" in the console when Bia logged
// out between the question and the answer — and she DID receive the coins, so
// nothing failed. `execute as` over a selector with no match runs ZERO times and
// says nothing: the chat line disappears, the money does not.
//
// Returning "" means "do not send": the transfer already committed, and a
// malformed command line is worse than a silent recipient.
func noticeLine(toName string, amount, balance int64, fromName string) string {
	if !validPlayerName(toName) {
		return ""
	}
	body, err := json.Marshal([]chatPart{
		{Text: "[Pix] ", Color: "aqua", Bold: true},
		{Text: "Você recebeu ", Color: "gray"},
		{Text: ui.AddThousands(int(amount)) + " NDSC", Color: "green", Bold: true},
		{Text: " de ", Color: "gray"},
		{Text: fromName, Color: "white", Bold: true},
		// The new balance answers "did it really land?" without opening the
		// wallet — the same courtesy the sender's message pays.
		{Text: ".\nSeu saldo: " + ui.AddThousands(int(balance)) + " NDSC",
			Color: "dark_gray"},
	})
	if err != nil {
		// Text only, so this cannot fail today; if it ever could, the chat line
		// is the part that must never break the transfer.
		return ""
	}
	return "!execute as @a[name=" + toName + "] run tellraw @s " + string(body)
}

// validPlayerName keeps a name from breaking the command line it is pasted
// into. Minecraft names are 1-16 characters of [A-Za-z0-9_].
func validPlayerName(name string) bool {
	if len(name) == 0 || len(name) > 16 {
		return false
	}
	for i := 0; i < len(name); i++ {
		c := name[i]
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z',
			c >= '0' && c <= '9', c == '_':
		default:
			return false
		}
	}
	return true
}

/* ------------------------------------------------------------------ helpers */

// parseTarget splits `<uuid>.<name>`. A Minecraft name cannot contain a dot and
// a UUID has no dot, so the first dot is the boundary.
func parseTarget(ref string) (uuid, name string, ok bool) {
	uuid, name, ok = strings.Cut(ref, ".")
	if !ok || uuid == "" || name == "" {
		return "", "", false
	}
	return uuid, name, true
}

// parseAnswer splits the prompt ref `<transfer id>:<uuid>:<name>`.
func parseAnswer(ref string) (id, uuid, name string, ok bool) {
	id, rest, found := strings.Cut(ref, ":")
	if !found || id == "" {
		return "", "", "", false
	}
	uuid, name, found = strings.Cut(rest, ":")
	if !found || uuid == "" || name == "" {
		return "", "", "", false
	}
	return id, uuid, name, true
}

// othersOf is the roster minus the viewer. The name check covers a plugin that
// sends a different uuid for the same player (offline-mode edge); the uuid is
// the identity, the name is the visible duplicate guard.
func othersOf(roster []ui.HeartOwner, viewer ui.Player) []ui.HeartOwner {
	out := make([]ui.HeartOwner, 0, len(roster))
	for _, player := range roster {
		if samePlayer(player.UUID, player.Name, viewer) {
			continue
		}
		out = append(out, player)
	}
	return out
}

// samePlayer is the identity check used by both the list and the send action:
// the uuid when both sides have one, the name as the offline-mode fallback.
func samePlayer(uuid, name string, viewer ui.Player) bool {
	if uuid != "" && viewer.UUID != "" && strings.EqualFold(uuid, viewer.UUID) {
		return true
	}
	return name != "" && viewer.Name != "" && strings.EqualFold(name, viewer.Name)
}

func (m *Module) pagerScreen(req menu.Request, key string) string {
	pages := pageCount(len(othersOf(req.Hearts.Roster, req.Player)), bandSize(req))
	page := clampPage(ui.PageOf(req.Slug), pages)
	if strings.HasSuffix(key, ".prev") {
		page--
	} else {
		page++
	}
	page = clampPage(page, pages)
	if page <= 1 {
		return screenID
	}
	return fmt.Sprintf("%s:%d", screenID, page)
}

func bandSize(req menu.Request) int {
	if req.Screen0.Size >= 9 {
		if n := len(listSlots(req.Screen0)); n > 0 {
			return n
		}
	}
	return ui.ListCapacity(54)
}

func pageCount(n, perPage int) int {
	if perPage < 1 {
		perPage = 1
	}
	if n < 1 {
		return 1
	}
	return (n + perPage - 1) / perPage
}

func clampPage(page, pages int) int {
	if page < 1 {
		return 1
	}
	if page > pages {
		return pages
	}
	return page
}

func listSlots(screen ui.Screen) []int {
	if len(screen.ListSlots) > 0 {
		return screen.ListSlots
	}
	return ui.DefaultListSlots(screen.Size)
}

func notice(slots []int, title string, lore ...string) ui.Item {
	if len(slots) == 0 {
		return ui.Item{}
	}
	return ui.Item{
		Slot:     slots[len(slots)/2],
		Key:      "pix.notice",
		Material: "PAPER",
		Name:     "&f&l" + title,
		Lore:     lore,
		Amount:   1,
	}
}

// randomID is 16 random bytes. The transfer id is an idempotency key for money;
// a short id would make a collision look like a retry and swallow a real Pix.
func randomID() string {
	var bytes [16]byte
	if _, err := rand.Read(bytes[:]); err != nil {
		return strconv.FormatInt(time.Now().UnixNano(), 16)
	}
	return hex.EncodeToString(bytes[:])
}
