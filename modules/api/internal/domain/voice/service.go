// Package voice is the Voice Mobile tab: a proxy for the voice chat commands.
//
// ## Why it exists
//
// `/dvc start`, `/dvc stop` and `/dvc group join` are frequently wrong, and a
// player on a phone depends on the Discord bridge precisely because they do NOT
// have Simple Voice Chat in the client — they are the ones who get the command
// wrong most often.
//
// ## What comes from the database and what comes from the plugin
//
// The database stores the skeleton: title, size, header, Back, Close and the
// slots where lists appear. No voice state — session, groups, password and
// members live in Simple Voice Chat's memory, and the plugin reads them through
// that API and sends a snapshot with the request (the same route the profile
// statistics take).
//
// Storing a copy would create state that lies on the first restart: the player
// would see "stop voice" with no session, or a group that no longer exists.
//
// ## Why the session limit does not appear
//
// The limit is the number of bots in the DVC's `config.yml`, and it changes
// without code. `/dvc start` takes the first free bot and answers "There are
// currently no bots available" when there is none. Hard-coding "3" would lie the
// next day; the DVC is the one that refuses, with its own message.
package voice

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/domain/menu"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/shared/cqrs"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/shared/errs"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/shared/ui"
)

// Slots of the controls. The database stores the rest (header, Back, Close,
// filler); these belong to the service because their MEANING changes with the
// state: slot 11 is "start" or "stop".
//
// These sit INSIDE the content band (9..44), which is deliberate: the band is
// where a player looks, and a "start voice" button in a corner row would be a
// scavenger hunt. The glass underneath is what makes a control that does not
// apply in this state look absent instead of like a hole.
const (
	ActionSlot      = 11
	GroupsSlot      = 13
	LeaveSlot       = 15
	UnavailableSlot = 13
	// JoinSlot is on the bottom row, outside the member list, so it never
	// competes with somebody's head. It used to be 18 — a slot that the 36-slot
	// list now owns, and a head drawn over the join button is a group nobody can
	// enter.
	JoinSlot = 49
)

// Keys this module draws and the database does not store. They are the click
// contract: the plugin returns the key, and the service must know what it does
// without a row in `screen_items`.
const (
	StartKey       = "voice.start"
	StopKey        = "voice.stop"
	GroupsKey      = "voice.groups"
	LeaveKey       = "voice.leave"
	UnavailableKey = "voice.unavailable"
	// NoDVCKey is "start" when the Discord bridge is missing: same position,
	// same promise unfulfilled. The click explains instead of dispatching a
	// `/dvc` the server does not know.
	NoDVCKey = "voice.no_dvc"
	JoinKey  = "voice.join"
	// DVCListKey and DVCInfoKey are the raw `/dvc` helpers. The visual group
	// list below is richer (it shows people and joins by UUID), but a player who
	// already knows the DVC deserves the same commands the chat would run —
	// including the friendly IDs that `/dvc group list` prints.
	DVCListKey = "voice.dvc_list"
	DVCInfoKey = "voice.dvc_info"
	// RefreshKey re-renders the current voice screen after a command changed
	// the session or the group. The API only answers the line; the plugin runs
	// it and asks for the screen again with a fresh snapshot.
	RefreshKey = "voice.refresh"
	// ModKey is the player's own client having the mod. It REPLACES the start
	// button: somebody with the mod does not need the Discord bridge, and
	// offering "start the bridge" to them is telling them to configure what they
	// already did. The click only informs, so it runs no command.
	ModKey = "voice.mod"
	// GroupKeyPrefix + <uuid> is born from the group list; the uuid is the
	// target.
	GroupKeyPrefix = "voice.item."
	// MemberKeyPrefix + <uuid> is a member head inside a group. It is not a
	// button: the click must answer something honest instead of falling through
	// to the glass row underneath as "Slot vazio.".
	MemberKeyPrefix = "voice_group.member."
	// PromptPassword asks the player for a group password. The password never
	// reaches the API: the plugin sends the command and the voice chat compares.
	PromptPassword = "voice_password"
)

// Slots of the extra `/dvc` helpers, below the main controls. They stay inside
// the content band and are drawn over the glass, like the other controls.
const (
	DVCListSlot = 20
	DVCInfoSlot = 22
)

// controlActions is the action of each derived key.
//
// `command` is the verb the plugin executes as the player: the API does not talk
// to Minecraft, it only knows which line to return.
var controlActions = map[string]ui.Action{
	StartKey:  {Type: "command", Text: "dvc start"},
	StopKey:   {Type: "command", Text: "dvc stop"},
	GroupsKey: {Type: "open", Screen: "voice_groups"},
	// Leaving is the DVC's job, not `voicechat leave`: the DVC is what keeps the
	// link between the group and the Discord bot, and its command performs the
	// same leave (it dispatches `LeaveGroupEvent`) while keeping that link up to
	// date. A raw `voicechat leave` would leave the DVC thinking the group still
	// has that player.
	LeaveKey: {Type: "command", Text: "dvc group leave"},
	// The raw DVC helpers: same commands a player would type in chat. The DVC
	// decides whether groups are enabled and answers in its own words.
	DVCListKey:     {Type: "command", Text: "dvc group list"},
	DVCInfoKey:     {Type: "command", Text: "dvc group info"},
	UnavailableKey: {Type: "message", Text: "&7O plugin de voz não está instalado neste servidor."},
	NoDVCKey: {Type: "message",
		Text: "&cA ponte do Discord não está instalada: sem ela o áudio não chega ao celular."},
	JoinKey: {Type: "voice_join"},
	// The mod is the client, not the bridge: the click has nothing to run. A
	// message-only action keeps the item honest — it says what it means and
	// dispatches nothing.
	ModKey: {Type: "message", Text: "&aO mod de voz está conectado neste cliente."},
}

// Module plugs the voice screens into the screen kernel.
type Module struct{}

// NewModule returns the module.
func NewModule() *Module { return &Module{} }

const Name = "voice"

// HiddenKeys hides the home door while the voice module is off. The row stays
// in the database, so turning the module back on restores the button and its
// icon.
func HiddenKeys() map[string][]string {
	return map[string][]string{
		"nds":        {"main.voice"},
		"nds_canary": {"main.voice"},
	}
}

func (*Module) Name() string { return Name }

func (m *Module) Renderers() map[string]menu.Renderer {
	return map[string]menu.Renderer{
		"voice":        m.renderHome,
		"voice_groups": m.renderGroups,
		"voice_group":  m.renderGroup,
	}
}

// renderHome draws the main voice screen. Without the voice plugin the screen
// offers no button: promising "start voice" with no voice installed only creates
// a click that does nothing.
func (*Module) renderHome(_ context.Context, req menu.Request) (menu.Fragment, error) {
	state := req.Voice
	if !state.Available {
		return menu.Fragment{Items: []ui.Item{unavailable()}}, nil
	}

	items := make([]ui.Item, 0, 6)
	hasAudio := state.Session || (state.Mod && state.Connected)
	switch {
	case state.Mod:
		// The player's OWN client already has the mod: there is no bridge to
		// start. This comes FIRST because it is the strongest signal the screen
		// can have — telling somebody with audio to set up audio is the bug
		// this screen had.
		items = append(items, modDetected(state.Connected))
	case state.Session:
		items = append(items, ui.Item{
			Slot:     ActionSlot,
			Key:      StopKey,
			Material: "REDSTONE_BLOCK",
			Name:     "&c&lParar voice",
			Lore: []string{
				"&7Encerra a sua sessão de voz.",
				"&7Quem estava te ouvindo deixa",
				"&7de ouvir na hora.",
				"",
				"&cClique para parar.",
			},
			Amount: 1,
		})
	default:
		start := ui.Item{
			Slot:     ActionSlot,
			Key:      StartKey,
			Material: "GOAT_HORN",
			Name:     "&a&lIniciar voice",
			Lore: []string{
				"&7Abre a sua sessão na ponte",
				"&7do Discord: sem o mod instalado",
				"&7no celular, é por aqui que você",
				"&7fala e ouve.",
				"",
				"&eClique para iniciar.",
			},
			Amount: 1,
			Glow:   true,
		}
		// Without the Discord bridge the button cannot promise anything:
		// `/dvc start` does not even exist. The item stays (hiding it would
		// make the screen look broken), but it WARNS and the click returns the
		// message instead of dispatching a command the server does not know.
		if !state.DVC {
			start.Key = NoDVCKey
			start.Material = "BARRIER"
			start.Glow = false
			start.Lore = []string{
				"&cA ponte do Discord não está instalada.",
				"",
				"&7Sem ela, o áudio não chega",
				"&7ao celular.",
				"",
				"&8Fale com um admin.",
			}
		}
		items = append(items, start)
	}

	if hasAudio {
		items = append(items, ui.Item{
			Slot:     GroupsSlot,
			Key:      GroupsKey,
			Material: "BELL",
			Name:     "&b&lJuntar a um grupo",
			Lore: []string{
				"&7Entra no canal de voz de um",
				"&7grupo, junto com quem já está",
				"&7lá.",
				"",
				"&eClique para ver os grupos.",
			},
			Amount: 1,
		})
		if state.Group != "" {
			name := "esse grupo"
			if group, ok := state.GroupByID(state.Group); ok {
				name = "&f" + group.Name + "&7"
			}
			items = append(items, ui.Item{
				Slot:     LeaveSlot,
				Key:      LeaveKey,
				Material: "OAK_DOOR",
				Name:     "&e&lSair do grupo",
				Lore: []string{
					"&7Você está em " + name + ".",
					"",
					"&eClique para sair.",
				},
				Amount: 1,
			})
		}
	}

	// The raw `/dvc` helpers exist only when the bridge is installed. They
	// complement the visual group list: listing prints the DVC's friendly IDs,
	// and info repeats the group the player is in. No session is needed to ask
	// the DVC for the list.
	if state.DVC {
		items = append(items, ui.Item{
			Slot:     DVCListSlot,
			Key:      DVCListKey,
			Material: "WRITABLE_BOOK",
			Name:     "&b&lListar grupos no DVC",
			Lore: []string{
				"&7Manda &f/dvc group list&7 no chat.",
				"&7Mostra os grupos e os IDs que",
				"&7o comando &f/dvc group join&7 usa.",
				"",
				"&eClique para listar.",
			},
			Amount: 1,
		})
	}
	if state.DVC && state.Group != "" {
		items = append(items, ui.Item{
			Slot:     DVCInfoSlot,
			Key:      DVCInfoKey,
			Material: "NAME_TAG",
			Name:     "&e&lInfo do grupo",
			Lore: []string{
				"&7Manda &f/dvc group info&7 no chat.",
				"&7Mostra o tipo, a senha e quem",
				"&7está no seu grupo agora.",
				"",
				"&eClique para ver.",
			},
			Amount: 1,
		})
	}
	return menu.Fragment{Items: items}, nil
}

// modDetected is the "your client already has voice" item.
//
// It is not a promise of the bridge, it is a REPORT of the mod. `connected` is
// the difference between "you are talking right now" and "the mod is installed
// but it never reached the server" — the second one is the symptom of a blocked
// UDP port, and the lore says which one it is instead of a generic "voice works".
func modDetected(connected bool) ui.Item {
	item := ui.Item{
		Slot:     ActionSlot,
		Key:      ModKey,
		Material: "PLAYER_HEAD",
		Name:     "&a&lMod detectado",
		Amount:   1,
		Glow:     true,
	}
	if connected {
		item.Lore = []string{
			"&7O mod de voz está no seu",
			"&7cliente e conectado.",
			"",
			"&aVocê já fala e ouve.",
			"",
			"&8Nada a configurar aqui.",
		}
		return item
	}
	// Installed but not connected: the mod exists and the handshake did not
	// happen. Saying "you are fine" here would send the player looking for a bug
	// in the menu; the fix is on their side.
	item.Material = "BELL"
	item.Glow = false
	item.Lore = []string{
		"&7O mod de voz está no seu",
		"&7cliente, mas ainda não",
		"&7conectou ao servidor.",
		"",
		"&eClique para tentar conectar.",
		"",
		"&8Se continuar, libere o UDP",
		"&8no seu firewall.",
	}
	return item
}

// unavailable is the single notice for "voice cannot be used here".
func unavailable() ui.Item {
	return ui.Item{
		Slot:     UnavailableSlot,
		Key:      UnavailableKey,
		Material: "BARRIER",
		Name:     "&c&lVoice indisponível",
		Lore: []string{
			"&7O Simple Voice Chat não está",
			"&7instalado neste servidor, ou o",
			"&7plugin não conseguiu falar com ele.",
			"",
			"&8Fale com um admin.",
		},
		Amount: 1,
	}
}

// renderGroups lists the open groups. Glow marks the group the player is in now:
// feedback that does not require opening anything.
func (*Module) renderGroups(_ context.Context, req menu.Request) (menu.Fragment, error) {
	state := req.Voice
	if !state.Available {
		// No voice plugin: the list has no content and no meaning. 404 is
		// honest — there is no group screen to show.
		return menu.Fragment{}, errs.ErrNotFound
	}
	slots := slotsOr(req.Screen0.ListSlots, req.Screen0.Size, GroupsSlot)
	if len(state.Groups) == 0 {
		return menu.Fragment{Items: []ui.Item{emptyGroups(slots[0])}}, nil
	}

	items := make([]ui.Item, 0, len(state.Groups))
	for i, group := range state.Groups {
		if i >= len(slots) {
			break
		}
		lore := make([]string, 0, 6)
		if group.Type != "" {
			lore = append(lore, "&7Tipo: &f"+groupType(group.Type))
		}
		if group.Password {
			lore = append(lore, "&cCom senha")
		} else {
			lore = append(lore, "&aSem senha")
		}
		lore = append(lore, fmt.Sprintf("&7Pessoas: &f%d", len(group.Members)))
		if state.Group == group.ID {
			lore = append(lore, "", "&a✔ Você está neste grupo")
		} else {
			lore = append(lore, "", "&eClique para ver quem está.")
		}
		items = append(items, ui.Item{
			Slot:     slots[i],
			Key:      GroupKeyPrefix + group.ID,
			Material: "BELL",
			Name:     "&b&l" + group.Name,
			Lore:     lore,
			Amount:   1,
			Glow:     state.Group == group.ID,
		})
	}
	return menu.Fragment{Items: items}, nil
}

// emptyGroups fills the first list slot instead of leaving a hole: a glass screen
// with no explanation looks like a defect.
func emptyGroups(slot int) ui.Item {
	return ui.Item{
		Slot:     slot,
		Key:      "voice_groups.empty",
		Material: "BARRIER",
		Name:     "&7Nenhum grupo aberto",
		Lore: []string{
			"&7Ninguém criou um grupo de voz",
			"&7ainda.",
			"",
			"&8Grupos são criados com",
			"&8/voicechat",
		},
		Amount: 1,
	}
}

// renderGroup draws one group: the heads of who is in it and the join button.
// The heads are players, not mobs: the group is people, and the face is what
// identifies them.
func (*Module) renderGroup(_ context.Context, req menu.Request) (menu.Fragment, error) {
	// The requested id is `voice_group:<uuid>`; the group must exist NOW. A group
	// that closed between the list click and the open is 404, not an empty screen
	// with a button that does nothing.
	group, ok := req.Voice.GroupByID(req.Slug)
	if !ok {
		return menu.Fragment{}, errs.ErrNotFound
	}
	slots := slotsOr(req.Screen0.ListSlots, req.Screen0.Size, GroupsSlot)

	items := make([]ui.Item, 0, len(group.Members)+1)
	for i, member := range group.Members {
		if i >= len(slots) {
			break
		}
		lore := []string{"&7No grupo de voz."}
		glow := member.UUID == req.Player.UUID
		if glow {
			lore = []string{"&eEste é você."}
		}
		items = append(items, ui.Item{
			Slot:     slots[i],
			Key:      MemberKeyPrefix + member.UUID,
			Material: "PLAYER_HEAD",
			Name:     "&f&l" + member.Name,
			Lore:     lore,
			Amount:   1,
			Glow:     glow,
			Head:     &ui.Head{Name: member.Name, UUID: member.UUID},
		})
	}

	// The join button always exists, even when the player is already inside: the
	// click does no harm (the voice chat rejoins the same group) and hiding the
	// button would make the screen look broken.
	join := ui.Item{
		Slot:     JoinSlot,
		Key:      JoinKey,
		Material: "LIME_DYE",
		Name:     "&a&lJuntar-se",
		Lore: []string{
			"&7Entra neste grupo de voz.",
			"",
			"&eClique para entrar.",
		},
		Amount: 1,
	}
	if group.Password {
		join.Material = "TRIPWIRE_HOOK"
		join.Lore = []string{
			"&7Este grupo tem senha.",
			"",
			"&eClique para digitar a senha.",
		}
	}
	if req.Voice.Group == group.ID {
		join.Material = "LIME_DYE"
		join.Name = "&a&lVocê já está aqui"
		join.Lore = []string{"&7Você já está neste grupo.", "", "&eClique para entrar de novo."}
		join.Glow = true
	}
	return menu.Fragment{Title: "&b&l" + group.Name, Items: append(items, join)}, nil
}

/* ----------------------------------------------------------------- actions */

func (m *Module) Actions() map[string]menu.ActionHandler {
	return map[string]menu.ActionHandler{"voice_join": m.join}
}

func (m *Module) Prompts() map[string]menu.ActionHandler {
	return map[string]menu.ActionHandler{PromptPassword: m.answerPassword}
}

// ResolveKey recognizes the derived voice keys before the database is consulted:
// a group that was born after the deploy has no row in `screen_items`.
func (*Module) ResolveKey(_ context.Context, key string, req menu.Request) (ui.Action, bool) {
	if key == RefreshKey {
		return ui.Action{Type: "open", Screen: req.Screen}, true
	}
	if id, ok := strings.CutPrefix(key, GroupKeyPrefix); ok {
		// The key carries the group UUID, and the click opens that group's
		// detail: `voice_group:<uuid>`.
		return ui.Action{Type: "open", Screen: "voice_group:" + id}, true
	}
	if memberUUID, ok := strings.CutPrefix(key, MemberKeyPrefix); ok {
		if group, found := req.Voice.GroupByID(req.Slug); found {
			for _, member := range group.Members {
				if member.UUID != memberUUID {
					continue
				}
				if member.UUID == req.Player.UUID {
					return ui.Action{Type: "message",
						Text: "&7Você está no grupo &f" + ui.StripColors(group.Name) + "&7."}, true
				}
				return ui.Action{Type: "message",
					Text: "&f" + member.Name + " &7está no grupo de voz."}, true
			}
		}
		return ui.Action{Type: "message", Text: "&7Essa tela é só leitura."}, true
	}
	if action, ok := controlActions[key]; ok {
		return action, true
	}
	return ui.Action{}, false
}

func (*Module) Placeholders(context.Context, menu.Request) (map[string]string, error) {
	return nil, nil
}

// join decides what a click on "join" does. The plugin's voice state chooses the
// path:
//
//  1. No DVC session open (and no connected mod): refuse. Joining a group with
//     no audio would leave the player mute in a channel where everybody talks,
//     and the silence would look like a defect.
//  2. Group with a password: ask for it in chat and do NOT join now. The text
//     comes back as the PromptPassword prompt.
//  3. Group with no password: dispatch the join command directly.
//
// There are TWO join commands, because Simple Voice Chat refuses its own one for
// a client without the mod: `/voicechat join` starts with `checkNoVoicechat`
// (`isCompatible`), so a Bedrock player using the DVC bridge never reaches
// `joinGroup` — the click looks like "entering and never entering". A player
// with the mod keeps `voicechat join <uuid>`; a DVC-only player goes through
// `/dvc group join <friendly id> [password]`, the only path the bridge accepts.
// The friendly id is not derivable from the UUID, so the plugin reads it from
// the DVC and sends it in the snapshot as `dvcId`. Without it the bridge cannot
// join the group either, and the API says so instead of returning a dead
// command.
func (*Module) join(_ context.Context, req menu.Request, _ ui.Action) (ui.Result, []cqrs.Event, error) {
	state := req.Voice
	if !state.Available {
		return denied("&cO plugin de voz não está disponível."), nil, nil
	}
	if !state.Session && !(state.Mod && state.Connected) {
		return denied("&cAtive o voice primeiro: sem sessão você não tem áudio para falar no grupo."), nil, nil
	}

	group, ok := state.GroupByID(req.Slug)
	if !ok {
		return denied("&cEsse grupo de voz não existe mais."), nil, nil
	}
	if !state.Mod && group.DVCID <= 0 {
		return denied("&cEste grupo não tem um ID no DVC: não dá para entrar pela ponte do Discord."), nil, nil
	}
	if group.Password {
		return ui.Result{
			OK:    true,
			Close: true,
			Prompt: &ui.Prompt{
				ID:    PromptPassword,
				Title: "Senha do grupo",
				Text: fmt.Sprintf("&eDigite no chat a senha do grupo &f%s&e (ou 'cancelar'):",
					ui.StripColors(group.Name)),
			},
		}, nil, nil
	}
	return ui.Result{
		OK:      true,
		Message: fmt.Sprintf("&aEntrando no grupo &f%s&a…", ui.StripColors(group.Name)),
		Command: joinCommand(state, group),
	}, nil, nil
}

// answerPassword handles the password typed in chat.
//
// It validates nothing: whoever compares the password is Simple Voice Chat or
// the DVC, inside the command. Duplicating the comparison here would require
// reading the group password, which the public API does NOT expose (`Group`
// only has `hasPassword()`) — the DVC does it with reflection on a private
// field and breaks on every update.
//
// An empty password or "cancelar" cancels: typing by accident must not enter a
// locked group with the wrong password.
func (*Module) answerPassword(_ context.Context, req menu.Request, action ui.Action) (ui.Result, []cqrs.Event, error) {
	password := strings.TrimSpace(action.Text)
	if password == "" || strings.EqualFold(password, "cancelar") {
		return ui.Result{OK: true, Message: "&7Cancelado. Você continua fora do grupo."}, nil, nil
	}
	group, ok := req.Voice.GroupByID(req.Slug)
	if !ok {
		return denied("&cEsse grupo de voz não existe mais."), nil, nil
	}
	if !req.Voice.Mod && group.DVCID <= 0 {
		return denied("&cEste grupo não tem um ID no DVC: não dá para entrar pela ponte do Discord."), nil, nil
	}
	return ui.Result{
		OK:      true,
		Message: fmt.Sprintf("&aEntrando no grupo &f%s&a…", ui.StripColors(group.Name)),
		Command: joinCommand(req.Voice, group) + " " + quoteArg(password),
	}, nil, nil
}

// joinCommand is the line the plugin runs. A client with the Simple Voice Chat
// mod uses voicechat's own command (the UUID is the group identity); a client
// without the mod (Bedrock through the DVC bridge) MUST use the DVC, which only
// accepts its friendly integer id.
func joinCommand(state ui.VoiceState, group ui.VoiceGroup) string {
	if state.Mod {
		return "voicechat join " + group.ID
	}
	return "dvc group join " + strconv.Itoa(group.DVCID)
}

// quoteArg quotes an argument with a space. Simple Voice Chat reads the password
// with Brigadier's string parser, which accepts quotes — and without them
// "minha senha" would become two arguments and the password would not match.
func quoteArg(s string) string {
	if strings.ContainsAny(s, " \"") {
		return "\"" + strings.ReplaceAll(s, "\"", "") + "\""
	}
	return s
}

/* ---------------------------------------------------------------- support */

func denied(message string) ui.Result {
	return ui.Result{OK: false, Message: message}
}

// slotsOr falls back to a single slot when the screen config does not say where
// to list. The single-slot fallback keeps an empty list from indexing an empty
// slice.
func slotsOr(slots []int, size, fallback int) []int {
	if len(slots) > 0 {
		return slots
	}
	if middle := ui.DefaultListSlots(size); len(middle) > 0 {
		return middle
	}
	return []int{fallback}
}

func groupType(raw string) string {
	switch raw {
	case "OPEN":
		return "aberto (todos ouvem todos)"
	case "ISOLATED":
		return "isolado"
	case "NORMAL":
		return "normal"
	}
	return raw
}
