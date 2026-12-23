// Package professions draws the profession screens: the player's own card, the
// catalog, the trail of one profession, the change-with-loss flow, the carisma
// ranking and the comparison of two players.
//
// ## Why the API stores nothing about professions
//
// XP, level, the catalog and the two abilities of each profession live in the
// `NDSProfessions` plugin: it is the only side that sees a block being broken and
// owns the curve. A table here would be a second copy that disagrees the first
// time the plugin levels somebody up while the API is down. So this package is a
// RENDERER of the portrait the plugin sends in the request — exactly like
// `statistics` is a renderer of the stats.
//
// ## Why the mutations are COMMANDS and not writes
//
// Choosing and changing are gestures only the plugin can perform: it owns the
// curve and the player's record. The API answers with the line to apply
// (`prof escolher <id>`, `prof trocar <id> confirmar`) and the plugin hands it to
// the professions jar. One owner of the data, one place where a level can be
// lost — and the loss is always the explicit "Trocar" screen, never a misclick.
//
// The `prof` prefix is a PROTOCOL, not a Bukkit command: the professions plugin
// registers no command at all (a registered one leaks into tab-complete as
// `ndsprofessions:prof`). The menu plugin recognises the verb and calls the jar
// directly through the bridge.
//
// ## What left with the city shop
//
// The sub profession and the abstract `bonuses` are gone. A sub existed to give a
// second profession half the carisma towards a shop that no longer sells
// anything, and a bonus ("chance de minério adicional") was a number nobody could
// feel. A level now unlocks a MECHANIC from a three-node trail (10, 15 and 25),
// and the trail is per profession: level 25 of the minerador is the ore glow,
// and it never goes away.
package professions

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/domain/menu"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/shared/cqrs"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/shared/ui"
)

// KeyPrefix is the prefix of every derived key this package draws.
const KeyPrefix = "profession."

// The derived keys the screens answer to.
const (
	// PickKeyPrefix + id sets the profession when the player has none.
	PickKeyPrefix = KeyPrefix + "pick."
	// ChangeKeyPrefix + id asks for the confirmation of a loss.
	ChangeKeyPrefix = KeyPrefix + "change."
	// RefreshKey redraws the hub. The plugin sends it after applying a choice:
	// the command changes the jar's data, so the render that travelled with it
	// was already stale and must not be drawn.
	RefreshKey = KeyPrefix + "refresh"
	// ComparePrefix + "<a>:<b>" opens the two cards side by side. The names ride
	// the key because the ranking is already in the request.
	ComparePrefix = KeyPrefix + "compare."
	// CompareSelfPrefix + <name> opens the comparison from a trail: the viewer
	// is one side, so only the other name travels.
	CompareSelfPrefix = KeyPrefix + "compare_self."
	// PromptConfirm asks for the typed word that accepts losing everything.
	PromptConfirm = "profession_confirm"
	// confirmWord is the answer both the question and the check use. The anvil
	// field is pre-filled with it, so confirming is taking the item.
	confirmWord = "confirmar"
	// The staff door: give/take carisma and the server-wide level cap. The
	// verbs travel as `prof admin ...` and are applied by the professions jar,
	// which is the only side that can write XP (and checks the permission).
	AdminGive = KeyPrefix + "admin.give"
	AdminTake = KeyPrefix + "admin.take"
	AdminCap  = KeyPrefix + "admin.cap"
	AdminInfo = KeyPrefix + "admin.info"
	// Choosing a person is a click on a FACE, like the Pix: the two verbs open
	// a picker of online heads and then ask only the amount. The typed
	// "jogador quantidade" stays on the picker's "Digitar nome" button, because
	// the target may be offline and has no head to click.
	AdminPickScreen      = "admin_professions_pick"
	AdminPickKeyPrefix   = AdminPickScreen + ".item."
	AdminPickTypedKey    = AdminPickScreen + ".typed"
	ActionAdminPicked    = "admin_professions_picked"
	ActionAdminTypedGive = "admin_professions_typed_give"
	ActionAdminTypedTake = "admin_professions_typed_take"
	// The prompt ids: the screen asks in chat because a click cannot carry a
	// player name and an amount at once.
	PromptAdminGive = "admin_professions_give"
	PromptAdminTake = "admin_professions_take"
	PromptAdminCap  = "admin_professions_cap"
	// PromptAdminAmount asks only HOW MUCH for an already chosen head: the id
	// carries "<verb>|<name>" after the colon.
	PromptAdminAmount = "admin_professions_amount"
	// maxLevel mirrors NDSProfessions.MAX_LEVEL. It is only used to REJECT an
	// impossible cap in chat; the jar remains the authority that clamps.
	maxLevel = 30
	// ActionChange opens the confirmation question. It is an ACTION and not a
	// prompt: the kernel dispatches prompts on an ANSWER, never on a click.
	ActionChange = "profession_change"
)

// Module plugs the profession screens into the kernel.
type Module struct{}

// NewModule returns the module. It holds no repository: the truth is in the
// plugin, and it arrives in every request.
func NewModule() *Module { return &Module{} }

func (*Module) Name() string { return "professions" }

func (m *Module) Renderers() map[string]menu.Renderer {
	return map[string]menu.Renderer{
		"professions":         m.renderHub,
		"professions_choose":  m.renderChoose(false),
		"professions_change":  m.renderChoose(true),
		"professions_trail":   m.renderTrail,
		"professions_compare": m.renderCompare,
		"admin_professions":   m.renderAdmin,
		// O seletor de cabeça do dar/tirar XP.
		AdminPickScreen: m.renderAdminPick,
	}
}

func (m *Module) Actions() map[string]menu.ActionHandler {
	handler := func(ctx context.Context, req menu.Request, action ui.Action) (ui.Result, []cqrs.Event, error) {
		return askAdmin(ctx, req, action)
	}
	return map[string]menu.ActionHandler{
		ActionChange:         askChange,
		AdminGive:            m.openAdminPick,
		AdminTake:            m.openAdminPick,
		AdminCap:             handler,
		ActionAdminPicked:    askAdminAmount,
		ActionAdminTypedGive: askTypedAdmin,
		ActionAdminTypedTake: askTypedAdmin,
	}
}

// openAdminPick opens the head picker with the verb in the slug: the same
// template serves dar and tirar, exactly like one `guild` screen serves every
// guild.
func (*Module) openAdminPick(ctx context.Context, req menu.Request, action ui.Action) (ui.Result, []cqrs.Event, error) {
	if !req.Admin {
		return ui.Result{OK: true, Message: "&cSó para admins."}, nil, nil
	}
	verb := "give"
	if action.Type == AdminTake {
		verb = "take"
	}
	rendered, err := req.Render(ctx, AdminPickScreen+":"+verb)
	if err != nil {
		return ui.Result{}, nil, err
	}
	return ui.Result{OK: true, Open: &rendered}, nil, nil
}

// askTypedAdmin keeps the offline path: the admin types "jogador quantidade".
func askTypedAdmin(_ context.Context, req menu.Request, action ui.Action) (ui.Result, []cqrs.Event, error) {
	if !req.Admin {
		return ui.Result{OK: true, Message: "&cSó para admins."}, nil, nil
	}
	if action.Type == ActionAdminTypedTake {
		return adminPrompt(PromptAdminTake, "Jogador e quantidade", "",
			"&7De quem e quanto? Digite &fjogador quantidade&7. Ex.: &fAlex 250")
	}
	return adminPrompt(PromptAdminGive, "Jogador e quantidade", "",
		"&7Quem recebe e quanto? Digite &fjogador quantidade&7. Ex.: &fAlex 500")
}

// askAdminAmount asks only HOW MUCH: the head click already chose who.
func askAdminAmount(_ context.Context, req menu.Request, action ui.Action) (ui.Result, []cqrs.Event, error) {
	if !req.Admin {
		return ui.Result{OK: true, Message: "&cSó para admins."}, nil, nil
	}
	verb, name, ok := splitAdminTarget(action.Ref)
	if !ok {
		return ui.Result{OK: true, Message: "&cJogador inválido."}, nil, nil
	}
	label := "dar"
	if verb == "take" {
		label = "tirar"
	}
	return adminPrompt(PromptAdminAmount+":"+verb+"|"+name, "Quantidade de carisma", "", fmt.Sprintf(
		"&7Quanto de carisma para &f%s&7? Digite só o número para %s.", name, label))
}

// askChange asks in chat. The question carries the target id in the prompt id
// (`profession_confirm:<id>`), because the API stores no state between the
// question and the answer — and a "yes" button would be one more click to the
// same mistake.
func askChange(_ context.Context, req menu.Request, action ui.Action) (ui.Result, []cqrs.Event, error) {
	name := nameOf(req.Professions.Catalog, action.Ref)
	self := req.Professions.Self
	if self.MainID != "" {
		return ui.Result{
			OK:    true,
			Close: true,
			Prompt: &ui.Prompt{
				ID:    PromptConfirm + ":" + action.Ref,
				Title: "Confirmação",
				Value: confirmWord,
				Text: fmt.Sprintf("&cTrocar para &f%s&c apaga &f%s&c nível &f%d&c, junto com as habilidades que ela já abriu. Digite &f%s&c para aceitar (ou qualquer outra coisa para cancelar).",
					name, nameOf(req.Professions.Catalog, self.MainID), self.MainLevel, confirmWord),
			},
		}, nil, nil
	}
	// Nothing to lose: the change is immediate.
	return ui.Result{OK: true, Command: "prof escolher " + action.Ref}, nil, nil
}

func (*Module) Prompts() map[string]menu.ActionHandler {
	return map[string]menu.ActionHandler{
		PromptConfirm:     confirmChange,
		PromptAdminGive:   answerAdmin,
		PromptAdminTake:   answerAdmin,
		PromptAdminCap:    answerAdmin,
		PromptAdminAmount: answerAdminAmount,
	}
}

// answerAdminAmount is the answer for an ALREADY chosen head: only the number.
func answerAdminAmount(_ context.Context, _ menu.Request, action ui.Action) (ui.Result, []cqrs.Event, error) {
	verb, name, ok := splitAdminTarget(action.Ref)
	if !ok {
		return ui.Result{OK: true, Message: "&cJogador inválido."}, nil, nil
	}
	amount, err := strconv.Atoi(strings.TrimSpace(action.Text))
	if err != nil || amount <= 0 {
		return ui.Result{OK: true,
			Message: "&cA quantidade precisa ser um número maior que zero."}, nil, nil
	}
	command := "darxp"
	if verb == "take" {
		command = "tirarxp"
	}
	return ui.Result{OK: true,
		Command: fmt.Sprintf("prof admin %s %s %d", command, name, amount)}, nil, nil
}

// splitAdminTarget splits "<verb>|<name>" from the picker row. The name is what
// the `prof admin` line carries to the jar.
func splitAdminTarget(ref string) (verb, name string, ok bool) {
	verb, name, ok = strings.Cut(ref, "|")
	if !ok || name == "" {
		return "", "", false
	}
	if verb != "take" {
		verb = "give"
	}
	return verb, name, true
}

/* --------------------------------------------------------------- renderers */

// renderAdminPick is the dar/tirar XP screen: the online roster as HEADS. The
// verb travels in the slug, so one template serves both directions. The typed
// "jogador quantidade" stays on the fixed button, for whoever is offline.
func (m *Module) renderAdminPick(_ context.Context, req menu.Request) (menu.Fragment, error) {
	slots := listSlots(req.Screen0)
	if !req.Admin {
		return menu.Fragment{Items: []ui.Item{notice(slots, "Só para admins",
			"&7Dar e tirar XP é coisa de staff.")}}, nil
	}
	verb := "give"
	if req.Slug == "take" {
		verb = "take"
	}
	word := "Dar"
	if verb == "take" {
		word = "Tirar"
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
			Key:      AdminPickKeyPrefix + player.Name,
			Material: "PLAYER_HEAD",
			Name:     "&f&l" + player.Name,
			Lore: []string{
				"&7" + word + " carisma para",
				"&7esta pessoa.",
				"",
				"&eClique para escolher.",
			},
			Amount: 1,
			Head:   &ui.Head{Name: player.Name, UUID: player.UUID},
		})
	}
	if len(items) == 0 {
		items = append(items, notice(slots, "Ninguém online",
			"&7Não há outro jogador online",
			"&7agora. Dá para digitar o nome",
			"&7no botão &fDigitar nome&7."))
	}
	return menu.Fragment{Items: items}, nil
}

// renderAdmin is the staff panel for the profession system: the cap in force
// today and the three verbs. Dar/Tirar open the head picker; the cap asks in
// chat, because a click cannot carry a number. The ANSWER becomes a
// `prof admin` line applied by the professions jar — the API never writes XP.
func (m *Module) renderAdmin(_ context.Context, req menu.Request) (menu.Fragment, error) {
	slots := listSlots(req.Screen0)
	if !req.Admin {
		return menu.Fragment{Items: []ui.Item{notice(slots, "Só para admins",
			"&7O painel de profissões mexe no",
			"&7carisma e no cap do servidor inteiro.")}}, nil
	}
	return menu.Fragment{Items: []ui.Item{
		{
			Slot:     4,
			Key:      AdminInfo,
			Material: "EXPERIENCE_BOTTLE",
			Name:     "&c&lCap em vigor",
			Lore: []string{
				"&7Hoje: &f" + capText(req.Professions.Cap),
				"",
				"&7Acima do cap ninguém ganha",
				"&7carisma; quem já passou mantém",
				"&7o nível que conquistou.",
			},
			Amount: 1,
		},
		{
			Slot:     hubDoorSlot,
			Key:      AdminGive,
			Material: "LIME_DYE",
			Name:     "&a&lDar XP",
			Lore: []string{
				"&7Soma carisma à profissão",
				"&7de uma pessoa: escolha a",
				"&7cabeça de quem está online.",
				"",
				"&7Offline? Use &fDigitar nome&7.",
			},
			Amount: 1,
		},
		{
			Slot:     hubDoorSlot + 2,
			Key:      AdminTake,
			Material: "RED_DYE",
			Name:     "&c&lTirar XP",
			Lore: []string{
				"&7Tira carisma e desce o nível",
				"&7se for preciso: escolha a",
				"&7cabeça de quem está online.",
				"",
				"&7Offline? Use &fDigitar nome&7.",
			},
			Amount: 1,
		},
		{
			Slot:     hubDoorSlot + 4,
			Key:      AdminCap,
			Material: "BARRIER",
			Name:     "&e&lLimite de nível",
			Lore: []string{
				"&7Trava o ganho de carisma",
				"&7a partir de um nível.",
				"&7É o freio do rush.",
				"",
				"&7No chat: &f0&7 desliga,",
				fmt.Sprintf("&f1&7 a &f%d&7 limita.", maxLevel),
			},
			Amount: 1,
		},
	}}, nil
}

// askAdmin turns a button into the chat question. The question carries NO
// state on the server: the prompt id says which verb, and the ANSWER carries
// the names.
func askAdmin(_ context.Context, req menu.Request, action ui.Action) (ui.Result, []cqrs.Event, error) {
	if !req.Admin {
		return ui.Result{OK: true, Message: "&cSó para admins."}, nil, nil
	}
	switch action.Type {
	case AdminCap:
		// The field opens with the cap in force, as the NUMBER the answer
		// expects (not "Nível 20"): taking the item without editing keeps it,
		// and editing is the rare case. A free field would start empty and one
		// stray item would set the cap to nothing.
		cap := req.Professions.Cap
		if cap < 0 {
			cap = 0
		}
		return adminPrompt(PromptAdminCap, "Novo limite", strconv.Itoa(cap), fmt.Sprintf(
			"&7Cap hoje: &f%s&7. Digite o novo limite &f(0 desliga, 1 a %d)&7.",
			capText(cap), maxLevel))
	}
	return ui.Result{}, nil, nil
}

func adminPrompt(id, title, value, text string) (ui.Result, []cqrs.Event, error) {
	return ui.Result{OK: true, Prompt: &ui.Prompt{ID: id, Title: title, Value: value, Text: text}}, nil, nil
}

// answerAdmin parses the typed answer into the line the plugin applies. Every
// rejection is a sentence, not a silent no-op: a typo must be visible.
func answerAdmin(_ context.Context, _ menu.Request, action ui.Action) (ui.Result, []cqrs.Event, error) {
	switch action.Type {
	case PromptAdminGive, PromptAdminTake:
		fields := strings.Fields(action.Text)
		if len(fields) != 2 {
			return ui.Result{OK: true,
				Message: "&cFormato: jogador quantidade. Ex.: &fAlex 500"}, nil, nil
		}
		amount, err := strconv.Atoi(fields[1])
		if err != nil || amount <= 0 {
			return ui.Result{OK: true,
				Message: "&cA quantidade precisa ser um número maior que zero."}, nil, nil
		}
		verb := "darxp"
		if action.Type == PromptAdminTake {
			verb = "tirarxp"
		}
		return ui.Result{OK: true,
			Command: fmt.Sprintf("prof admin %s %s %d", verb, fields[0], amount)}, nil, nil
	case PromptAdminCap:
		cap, err := strconv.Atoi(strings.TrimSpace(action.Text))
		if err != nil || cap < 0 || cap > maxLevel {
			return ui.Result{OK: true,
				Message: fmt.Sprintf("&cO cap fica entre 0 e %d (0 desliga).", maxLevel)}, nil, nil
		}
		return ui.Result{OK: true, Command: fmt.Sprintf("prof admin cap %d", cap)}, nil, nil
	}
	return ui.Result{}, nil, nil
}

// capText is the cap in the panel's words. Zero is not a level: it is OFF.
func capText(cap int) string {
	if cap <= 0 {
		return "desligado"
	}
	return fmt.Sprintf("Nível %d", cap)
}

// renderHub draws the player's card and the trail.
//
// The card is the player's FACE, and it is the only door: clicking it opens the
// catalog (first choice) or the change list (already has a profession), where
// the loss is confirmed. The three nodes of the current trade are drawn right
// there, so the screen answers "what does my next level give?" without a
// second click. The carisma ranking lives in the Placar, not here.
func (m *Module) renderHub(_ context.Context, req menu.Request) (menu.Fragment, error) {
	self := req.Professions.Self
	catalog := req.Professions.Catalog
	items := []ui.Item{card(self, catalog)}

	if self.MainID == "" || len(catalog) == 0 {
		return menu.Fragment{Items: items}, nil
	}
	profession := find(catalog, self.MainID)
	if profession == nil {
		return menu.Fragment{Items: items}, nil
	}

	slots := ui.ListSlots(req.Screen0.Size, len(profession.Trail))
	for i, node := range profession.Trail {
		if i >= len(slots) {
			break
		}
		open := node.Level <= self.MainLevel
		next := !open && (i == 0 || profession.Trail[i-1].Level <= self.MainLevel)
		material := "GRAY_DYE"
		mark := "&8✖ bloqueada"
		if open {
			material = "LIME_DYE"
			mark = "&a✔ aberta"
		} else if next {
			material = "YELLOW_DYE"
			mark = "&e▶ a próxima"
		}
		if node.Icon != "" {
			material = node.Icon
		}
		lore := []string{
			fmt.Sprintf("&7Nível &f%d", node.Level),
			"&7" + node.Description,
			"",
			mark,
		}
		if !open {
			lore = append(lore, "", fmt.Sprintf("&7Faltam &f%d&7 níveis.", node.Level-self.MainLevel))
		}
		// No Key on purpose: the three nodes are the ANSWER ("what does level
		// 30 give?"), and the hub is already the screen. A key here opened a
		// second screen with the same three nodes — one click to read what was
		// on the table.
		items = append(items, ui.Item{
			Slot:     slots[i],
			Material: material,
			Model:    ui.TraitModel(node.ID),
			Name:     "&f&l" + node.Name,
			Lore:     lore,
			Amount:   1,
			Glow:     open,
		})
	}
	return menu.Fragment{Items: items}, nil
}

// card is the player's own line: the numbers the plugin sent, formatted.
func card(self ui.ProfessionState, catalog []ui.Profession) ui.Item {
	if self.MainID == "" {
		return ui.Item{
			Slot:     hubCardSlot,
			Key:      KeyPrefix + "card",
			Material: "PLAYER_HEAD",
			Name:     "&f&l" + self.Name,
			Lore: []string{
				"&7Sem profissão por enquanto.",
				"",
				"&7Escolha uma e trabalhe: os níveis",
				"&710, 15 e 25 abrem uma habilidade.",
				"",
				"&eClique na sua cabeça para escolher.",
			},
			Amount: 1,
			Head:   &ui.Head{Name: self.Name, UUID: self.UUID},
		}
	}
	trail := trailOf(catalog, self.MainID)
	unlocked, total := 0, len(trail)
	for _, node := range trail {
		if node.Level <= self.MainLevel {
			unlocked++
		}
	}
	lore := []string{
		fmt.Sprintf("&7Nível: &f%d", self.MainLevel),
	}
	if self.MainXPRequired > 0 {
		lore = append(lore,
			bar(self.MainXP, self.MainXPRequired),
			fmt.Sprintf("&7Carisma: &f%s &8/ &f%s",
				ui.AddThousands(self.MainXP), ui.AddThousands(self.MainXPRequired)))
	} else {
		// The top of the curve has no next level to pay for; "0 / 0" would read
		// as a bug, not as an achievement.
		lore = append(lore, "&aNível máximo alcançado.")
	}
	lore = append(lore,
		fmt.Sprintf("&7Habilidades: &f%d&7 de &f%d", unlocked, total))
	if p := find(catalog, self.MainID); p != nil {
		if rates := rateLines(*p); len(rates) > 0 {
			lore = append(lore, "")
			lore = append(lore, rates...)
		}
	}
	if next := nextTrait(trail, self.MainLevel); next != nil {
		lore = append(lore, "",
			fmt.Sprintf("&7Próxima em &fnível %d&7:", next.Level),
			"&b"+next.Name, "&8"+next.Description)
	} else {
		lore = append(lore, "", "&a&lTrilha completa.", "&7Todas as habilidades abertas.")
	}
	lore = append(lore, "", "&eClique na sua cabeça para trocar.",
		"&8Trocar apaga o nível e a trilha.")
	return ui.Item{
		Slot:     hubCardSlot,
		Key:      KeyPrefix + "card",
		Material: "PLAYER_HEAD",
		Name:     "&e&l" + nameOf(catalog, self.MainID),
		Lore:     lore,
		Amount:   1,
		Head:     &ui.Head{Name: self.Name, UUID: self.UUID},
	}
}

// bar is the progress of the current level: a row of blocks and a percentage.
//
// A bar and not only "3.120 / 4.472 XP": a player reads a bar instantly and a
// number needs a division. The number stays below it, for the ones who want it.
func bar(xp, required int) string {
	const cells = 20
	filled := 0
	if required > 0 {
		filled = xp * cells / required
	}
	if filled > cells {
		filled = cells
	}
	var b strings.Builder
	b.WriteString("&8[")
	for i := 0; i < cells; i++ {
		if i < filled {
			b.WriteString("&a|")
		} else {
			b.WriteString("&7|")
		}
	}
	b.WriteString("&8]")
	return b.String()
}

// renderChoose draws the professions. `change` decides which ACTION the click
// carries: choosing for the first time and choosing while losing everything are
// the same list with two different consequences.
func (m *Module) renderChoose(change bool) menu.Renderer {
	return func(_ context.Context, req menu.Request) (menu.Fragment, error) {
		catalog := req.Professions.Catalog
		slots := listSlots(req.Screen0)
		if len(catalog) == 0 {
			return menu.Fragment{Items: []ui.Item{notice(slots, "Catálogo indisponível",
				"&7O plugin de profissões não respondeu.")}}, nil
		}
		items := make([]ui.Item, 0, len(catalog))
		for i, profession := range catalog {
			if i >= len(slots) {
				break
			}
			prefix, hint := PickKeyPrefix, "&eClique para escolher esta."
			if change {
				prefix, hint = ChangeKeyPrefix, "&cClique para trocar (perde tudo)."
			}
			lore := append([]string{}, profession.Description, "")
			if rates := rateLines(profession); len(rates) > 0 {
				lore = append(lore, rates...)
				lore = append(lore, "")
			}
			lore = append(lore, trailPreview(profession.Trail, req.Professions.Self.MainLevel)...)
			lore = append(lore, "")
			if profession.ID == req.Professions.Self.MainID {
				lore = append(lore, "&aÉ a sua hoje.")
			} else {
				lore = append(lore, hint)
			}
			items = append(items, ui.Item{
				Slot:     slots[i],
				Key:      prefix + profession.ID,
				Material: iconOf(profession),
				Name:     "&f&l" + profession.Name,
				Lore:     lore,
				Amount:   1,
				Glow:     profession.ID == req.Professions.Self.MainID,
			})
		}
		return menu.Fragment{Items: items}, nil
	}
}

// renderTrail draws a player's trail — the three nodes of their trade — and the
// summary that turns the numbers into a direction: level, carisma inside it,
// what is missing for the next level and how many abilities are open.
//
// ## Two readings, one screen
//
// The slug says WHO:
//
//	professions_trail           — the viewer.
//	professions_trail:<jogador> — another player, found in the ranking that
//	                              already travels in the request.
//	professions_trail:<id>      — one trade, for someone deciding.
//
// A player NAME wins over a profession id: the ranking is the list of people,
// and a name that collides with an id is the rarer coincidence. An UNKNOWN slug
// is "jogador não encontrado" when the ranking arrived (there was a list to
// search) and "trilha desconhecida" when it did not (a link, or a plugin that is
// missing): the two failures are different and must not share a sentence.
func (m *Module) renderTrail(_ context.Context, req menu.Request) (menu.Fragment, error) {
	catalog := req.Professions.Catalog
	self := req.Professions.Self
	slug := strings.TrimSpace(req.Slug)
	slots := listSlots(req.Screen0)

	state := self
	owner := self.Name
	visiting := false
	var profession *ui.Profession

	switch {
	case slug == "" || strings.EqualFold(slug, self.Name):
		profession = find(catalog, self.MainID)
	default:
		if row, ok := rankingNamed(req.Professions.Ranking, slug); ok {
			state = row
			owner = row.Name
			visiting = !strings.EqualFold(row.Name, self.Name)
			profession = find(catalog, row.MainID)
		} else if p := find(catalog, slug); p != nil {
			profession = p
		} else if len(req.Professions.Ranking) > 0 {
			return menu.Fragment{Items: []ui.Item{notice(slots,
				"Jogador não encontrado",
				"&7O ranking deste instante não tem",
				"&f"+slug+"&7, e nenhuma profissão",
				"&7usa esse nome.",
				"",
				"&8Abra o carisma e clique em um jogador.")}}, nil
		} else {
			return menu.Fragment{Items: []ui.Item{notice(slots,
				"Trilha desconhecida",
				"&7O plugin não conhece a profissão &f"+slug+"&7.")}}, nil
		}
	}

	if profession == nil {
		who := "Você ainda não escolheu uma."
		if visiting {
			who = owner + " ainda não escolheu uma."
		}
		return menu.Fragment{Items: []ui.Item{notice(slots, "Sem profissão",
			"&7"+who,
			"",
			"&7Escolha uma: as habilidades",
			"&7abrem nos níveis 10, 15 e 25.")}}, nil
	}

	// The numbers belong to the OWNER of the trail. Reading another trade's
	// trail paints nothing as unlocked unless the viewer actually holds it.
	held := state.MainID == profession.ID
	level := 0
	if held {
		level = state.MainLevel
	}

	items := make([]ui.Item, 0, len(profession.Trail)+2)
	items = append(items, trailHeader(slots, profession, state, owner, visiting, held))

	for i, node := range profession.Trail {
		if i >= len(slots) {
			break
		}
		open := node.Level <= level
		// "A próxima" is a promise to the player who HOLDS the profession. For a
		// visitor reading another trade's trail, every node is just locked: the
		// next one is not one inch closer.
		next := held && !open && (i == 0 || profession.Trail[i-1].Level <= level)
		material := "GRAY_DYE"
		mark := "&8✖ bloqueada"
		if open {
			material = "LIME_DYE"
			mark = "&a✔ aberta"
		} else if next {
			material = "YELLOW_DYE"
			mark = "&e▶ a próxima"
		}
		if node.Icon != "" {
			material = node.Icon
		}
		lore := []string{
			fmt.Sprintf("&7Nível &f%d", node.Level),
			"&7" + node.Description,
			"",
			mark,
		}
		if !held {
			lore = append(lore, "", "&8Só quem tem a profissão",
				"&8desbloqueia estas habilidades.")
		} else if !open {
			lore = append(lore, "", fmt.Sprintf("&7Faltam &f%d&7 níveis.", node.Level-level))
		}
		// Reading, not a button: the node's whole content is its lore. A key
		// here reopened this same screen, which looked like a refresh that
		// never saved anything.
		items = append(items, ui.Item{
			Slot:     slots[i],
			Material: material,
			Model:    ui.TraitModel(node.ID),
			Name:     "&f&l" + node.Name,
			Lore:     lore,
			Amount:   1,
			Glow:     open,
		})
	}

	// From somebody else's trail the next question is "and me, how am I doing?".
	// The comparison is one click and both names travel in the screen id.
	if visiting && held {
		items = append(items, ui.Item{
			Slot:     trailCompareSlot,
			Key:      CompareSelfPrefix + owner,
			Material: "COMPARATOR",
			Name:     "&b&lComparar comigo",
			Lore: []string{
				"&7As duas fichas lado a lado:",
				"&7profissão, nível, carisma",
				"&7e habilidades.",
				"",
				"&eClique para comparar.",
			},
			Amount: 1,
		})
	}

	title := "&b&lTrilha &8› " + profession.Name
	if visiting && held {
		title = "&b&lTrilha &8› " + owner
	}
	return menu.Fragment{Items: items, Title: title}, nil
}

// trailHeader is the summary at the top of the trail: level, the carisma inside
// it, how much is missing for the next level and how many abilities are open.
// "Faltam 471" is the sentence a number alone never says.
func trailHeader(slots []int, profession *ui.Profession, state ui.ProfessionState,
	owner string, visiting, held bool) ui.Item {
	if len(slots) == 0 {
		return ui.Item{}
	}
	name := "&b&lSua trilha"
	if visiting {
		name = "&b&lTrilha de " + owner
	}
	lore := []string{"&7Profissão: &f" + profession.Name}
	if rates := rateLines(*profession); len(rates) > 0 {
		lore = append(lore, rates...)
	}
	if held {
		opened, total := 0, len(profession.Trail)
		for _, node := range profession.Trail {
			if node.Level <= state.MainLevel {
				opened++
			}
		}
		if state.MainXPRequired > 0 {
			missing := state.MainXPRequired - state.MainXP
			if missing < 0 {
				missing = 0
			}
			lore = append(lore,
				"",
				fmt.Sprintf("&7Nível: &f%d", state.MainLevel),
				bar(state.MainXP, state.MainXPRequired),
				fmt.Sprintf("&7Carisma: &f%s &8/ &f%s",
					ui.AddThousands(state.MainXP), ui.AddThousands(state.MainXPRequired)),
				fmt.Sprintf("&7Faltam &f%s&7 para o nível &f%d",
					ui.AddThousands(missing), state.MainLevel+1),
			)
		} else {
			lore = append(lore,
				"",
				fmt.Sprintf("&7Nível: &f%d", state.MainLevel),
				"&aNível máximo alcançado.",
			)
		}
		lore = append(lore,
			fmt.Sprintf("&7Habilidades: &f%d&7 de &f%d", opened, total))
	} else {
		lore = append(lore,
			"",
			"&7Você não tem esta profissão.",
			"&7Os nós abaixo ficam bloqueados",
			"&7até você escolhê-la.",
		)
	}
	return ui.Item{
		// Slot 4 is the header of every screen; this one carries the player's
		// numbers instead of the seed's static sentence.
		Slot:     4,
		Key:      KeyPrefix + "trail_header",
		Material: "EXPERIENCE_BOTTLE",
		Name:     name,
		Lore:     lore,
		Amount:   1,
		Glow:     held,
	}
}

// rateLines is the XP table of one profession, in the player's words. Empty when
// an old plugin sent no rate, so the lines disappear instead of lying "+0 XP".
func rateLines(profession ui.Profession) []string {
	rates := profession.Rates
	if len(rates) == 0 && profession.XP > 0 {
		rates = []ui.XpRate{{Activity: profession.XPActivity, XP: profession.XP}}
	}
	if len(rates) == 0 {
		return nil
	}
	out := []string{"&7Ganho de XP:"}
	for _, rate := range rates {
		activity := strings.TrimSpace(rate.Activity)
		if activity == "" {
			activity = "por ação"
		}
		out = append(out, fmt.Sprintf("&f+%d XP &7%s", rate.XP, activity))
	}
	return out
}

// renderCompare puts two cards side by side. Both players come from the ranking
// the plugin already sent — the comparison is the ranking read two at a time, not
// a second query.
func (m *Module) renderCompare(_ context.Context, req menu.Request) (menu.Fragment, error) {
	slots := listSlots(req.Screen0)
	names := strings.SplitN(req.Slug, ":", 2)
	if len(names) != 2 {
		return menu.Fragment{Items: []ui.Item{notice(slots, "Escolha dois jogadores",
			"&7Abra o carisma e clique em dois.")}}, nil
	}
	left, okLeft := rankingNamed(req.Professions.Ranking, names[0])
	right, okRight := rankingNamed(req.Professions.Ranking, names[1])
	if !okLeft || !okRight {
		return menu.Fragment{Items: []ui.Item{notice(slots, "Jogador não encontrado",
			"&7O ranking deste instante não tem",
			"&f"+names[0]+" &7e &f"+names[1]+"&7.")}}, nil
	}
	catalog := req.Professions.Catalog
	if len(slots) < 2 {
		return menu.Fragment{}, nil
	}
	return menu.Fragment{
		Items: []ui.Item{
			compareCard(slots[0], left, catalog),
			compareCard(slots[len(slots)-1], right, catalog),
		},
		Title: "&b&lComparar &8› " + left.Name + " × " + right.Name,
	}, nil
}

// compareCard is one side of the comparison. Same keys as the hub card, so a
// reader of the two screens sees the same numbers in the same order.
func compareCard(slot int, row ui.ProfessionState, catalog []ui.Profession) ui.Item {
	lore := []string{
		fmt.Sprintf("&7Profissão: &f%s", nameOf(catalog, row.MainID)),
		fmt.Sprintf("&7Nível: &f%d", row.MainLevel),
	}
	if row.MainXPRequired > 0 {
		lore = append(lore,
			bar(row.MainXP, row.MainXPRequired),
			fmt.Sprintf("&7Carisma: &f%s &8/ &f%s",
				ui.AddThousands(row.MainXP), ui.AddThousands(row.MainXPRequired)))
	}
	trail := trailOf(catalog, row.MainID)
	unlocked := 0
	for _, node := range trail {
		if node.Level <= row.MainLevel {
			unlocked++
		}
	}
	lore = append(lore, fmt.Sprintf("&7Habilidades: &f%d&7 de &f%d", unlocked, len(trail)))
	return ui.Item{
		Slot:     slot,
		Key:      ComparePrefix + row.Name,
		Material: "PLAYER_HEAD",
		Name:     "&f&l" + row.Name,
		Lore:     lore,
		Amount:   1,
		Head:     &ui.Head{Name: row.Name, UUID: row.UUID},
	}
}

/* ----------------------------------------------------------------- actions */

// ResolveKey turns the derived keys into what the click does. Every mutation is a
// line the plugin applies: it owns the data, and the professions jar owns the
// permission check.
func (*Module) ResolveKey(_ context.Context, key string, req menu.Request) (ui.Action, bool) {
	switch key {
	case KeyPrefix + "choose":
		return ui.Action{Type: "open", Screen: "professions_choose"}, true
	case KeyPrefix + "change":
		return ui.Action{Type: "open", Screen: "professions_change"}, true
	case KeyPrefix + "card":
		// The player's face is the door: first choice goes to the catalog,
		// changing goes to the list that explains the loss before it happens.
		if req.Professions.Self.MainID == "" {
			return ui.Action{Type: "open", Screen: "professions_choose"}, true
		}
		return ui.Action{Type: "open", Screen: "professions_change"}, true
	case KeyPrefix + "carisma":
		return ui.Action{Type: "open", Screen: "rank_professions"}, true
	case RefreshKey:
		return ui.Action{Type: "open", Screen: "professions"}, true
	case AdminGive, AdminTake, AdminCap:
		return ui.Action{Type: key}, true
	}
	if name, ok := strings.CutPrefix(key, AdminPickKeyPrefix); ok {
		verb := "give"
		if req.Slug == "take" {
			verb = "take"
		}
		return ui.Action{Type: ActionAdminPicked, Ref: verb + "|" + name}, true
	}
	if key == AdminPickTypedKey {
		if req.Slug == "take" {
			return ui.Action{Type: ActionAdminTypedTake}, true
		}
		return ui.Action{Type: ActionAdminTypedGive}, true
	}
	if id, ok := strings.CutPrefix(key, PickKeyPrefix); ok {
		return ui.Action{Type: "command", Text: "prof escolher " + id}, true
	}
	if id, ok := strings.CutPrefix(key, ChangeKeyPrefix); ok {
		return ui.Action{Type: ActionChange, Ref: id}, true
	}
	// From another player's trail: the comparison carries the viewer (the
	// request's player) and the name that was being read.
	if name, ok := strings.CutPrefix(key, CompareSelfPrefix); ok {
		return ui.Action{Type: "open", Screen: "professions_compare:" +
			req.Player.Name + ":" + name}, true
	}
	return ui.Action{}, false
}

// confirmChange is the prompt answer: the typed word is the whole confirmation.
func confirmChange(_ context.Context, _ menu.Request, action ui.Action) (ui.Result, []cqrs.Event, error) {
	answer := strings.TrimSpace(action.Text)
	if !strings.EqualFold(answer, confirmWord) {
		return ui.Result{OK: true,
			Message: "&7Cancelado. Sua profissão continua como estava."}, nil, nil
	}
	return ui.Result{OK: true, Command: "prof trocar " + action.Ref + " confirmar"}, nil, nil
}

// Placeholders resolves the `{prof_*}` values a screen can print.
//
// They exist so the seed's lore stays curation: the owner can write
// "&7Você é &f{prof_main}&7 nível &f{prof_main_level}&7." without touching Go.
func (*Module) Placeholders(_ context.Context, req menu.Request) (map[string]string, error) {
	self := req.Professions.Self
	main := "Nenhuma"
	trail := 0
	if self.MainID != "" {
		main = nameOf(req.Professions.Catalog, self.MainID)
		for _, node := range trailOf(req.Professions.Catalog, self.MainID) {
			if node.Level <= self.MainLevel {
				trail++
			}
		}
	}
	next := ""
	if node := nextTrait(trailOf(req.Professions.Catalog, self.MainID), self.MainLevel); node != nil {
		next = fmt.Sprintf("%s (nível %d)", node.Name, node.Level)
	}
	return map[string]string{
		"{prof_main}":       main,
		"{prof_main_level}": fmt.Sprintf("%d", self.MainLevel),
		"{prof_main_xp}":    ui.AddThousands(self.MainXP),
		"{prof_main_next}":  ui.AddThousands(self.MainXPRequired),
		"{prof_trail}":      fmt.Sprintf("%d", trail),
		"{prof_next_node}":  next,
		"{prof_has_main}":   hasWord(self.MainID != ""),
	}, nil
}

/* ------------------------------------------------------------------ layout */

// The hub's slots: the player's face in the header (4) and the two trail nodes
// in the first list row. The list band (10..16, 19..25, ...) is what the seed
// declares, so the nodes sit inside it and the pagers never collide.
const (
	hubCardSlot = 4
	hubDoorSlot = 20
	// trailCompareSlot sits between the seed's Voltar (45) and Fechar (53):
	// "Comparar comigo" is an action OF the trail, not another list row, so it
	// lives outside the node band.
	trailCompareSlot = 49
)

// listSlots is the screen's list band, the same contract the shop and the
// Forbes use.
func listSlots(screen ui.Screen) []int {
	if len(screen.ListSlots) > 0 {
		return screen.ListSlots
	}
	return ui.DefaultListSlots(screen.Size)
}

// notice fills the list band with one centered item when there is nothing to
// show.
func notice(slots []int, title string, lore ...string) ui.Item {
	if len(slots) == 0 {
		return ui.Item{}
	}
	return ui.Item{
		Slot:     slots[len(slots)/2],
		Key:      KeyPrefix + "notice",
		Material: "PAPER",
		Name:     "&f&l" + title,
		Lore:     lore,
		Amount:   1,
	}
}

// trailPreview is the short list the catalog and the hub print: a mark and the
// level of each node. The full sentence is the trail screen's job — a lore of
// four paragraphs on every row of the catalog would push the fifteenth profession off
// the page.
func trailPreview(trail []ui.Trait, level int) []string {
	if len(trail) == 0 {
		return []string{"&8Sem trilha: o plugin está velho."}
	}
	out := make([]string, 0, len(trail)+1)
	out = append(out, "&7Habilidades:")
	for _, node := range trail {
		mark := "&8✖"
		if node.Level <= level {
			mark = "&a✔"
		}
		out = append(out, fmt.Sprintf("%s &7%d &8› &f%s", mark, node.Level, node.Name))
	}
	return out
}

// trailOf is the trail of one profession id, or nil when the plugin does not
// know it (an old jar, or a profession retired while the menu was open).
func trailOf(catalog []ui.Profession, id string) []ui.Trait {
	if profession := find(catalog, id); profession != nil {
		return profession.Trail
	}
	return nil
}

// nextTrait is the first node above `level`, or nil at the end of the trail.
func nextTrait(trail []ui.Trait, level int) *ui.Trait {
	for i := range trail {
		if trail[i].Level > level {
			return &trail[i]
		}
	}
	return nil
}

func find(catalog []ui.Profession, id string) *ui.Profession {
	for i := range catalog {
		if catalog[i].ID == id {
			return &catalog[i]
		}
	}
	return nil
}

// rankingNamed finds a player in the ranking the plugin sent, by name: the
// comparison slug carries names because a player knows names, not UUIDs.
func rankingNamed(ranking []ui.ProfessionState, name string) (ui.ProfessionState, bool) {
	for _, row := range ranking {
		if strings.EqualFold(row.Name, name) {
			return row, true
		}
	}
	return ui.ProfessionState{}, false
}

// nameOf is the display name the PLUGIN gave an id. The API never invents one:
// the id is the wire contract and the name is curation that lives with it.
func nameOf(catalog []ui.Profession, id string) string {
	if profession := find(catalog, id); profession != nil {
		return profession.Name
	}
	return id
}

// iconOf is the material the plugin sent, or a safe default: the API does not
// own the catalog and does not translate ids into materials.
func iconOf(profession ui.Profession) string {
	if profession.Icon != "" {
		return profession.Icon
	}
	return "PAPER"
}

func hasWord(condition bool) string {
	if condition {
		return "sim"
	}
	return "não"
}

// numberWord spells the catalog size the hub's lore prints. A spelled number in a
// sentence reads better than a digit, and the catalog is small enough that a
// table is honest.
func numberWord(n int) string {
	words := []string{"zero", "uma", "duas", "três", "quatro", "cinco", "seis", "sete",
		"oito", "nove", "dez", "onze", "doze", "treze", "catorze", "quinze", "dezesseis"}
	if n >= 0 && n < len(words) {
		return words[n]
	}
	return fmt.Sprintf("%d", n)
}
