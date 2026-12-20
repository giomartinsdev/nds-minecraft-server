package tests

import (
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"strings"

	"github.com/cucumber/godog"
)

// The voice tab stores no state in the database: whoever knows whether the session
// is open, which groups exist and who is in each one is the PLUGIN, which reads
// Simple Voice Chat and sends a snapshot with the request — the same path as the
// profile statistics (`perfil_steps_test.go`).
//
// The proof here is that the API draws that snapshot correctly, refuses what
// cannot be done (joining with no session, a group that disappeared) and returns
// the right COMMAND instead of trying to do voice on its own — the API does not
// talk to the Minecraft server.
//
// The DVC bot limit appears NOWHERE: it is the size of the `bots` list in
// `config.yml`, and it changes without a deploy. Hard-coding "3" on the screen
// would lie the next day.

// voiceGroup is a group as the plugin read it from Simple Voice Chat.
type voiceGroup struct {
	id       string
	name     string
	typ      string
	password bool
	// dvcId is the friendly integer id the DVC's /dvc group join accepts. Zero
	// means the DVC has no id for this group.
	dvcId   int
	members []voiceMember
}

type voiceMember struct {
	name string
	uuid string
}

// voiceState is the snapshot the plugin sends. `available` is the voice plugin
// installed; `dvc` is the Discord bridge; `session` is the DVC session OPEN for
// this player; `group` is the group they are in right now.
//
// `mod` is the player's OWN client talking to Simple Voice Chat: `isInstalled()`
// (the mod is in the client) and `connected` (`isConnected()`, it already
// handshook). It is separate from `session`, which is the DVC bot serving the
// player — a player with the mod needs no bot at all.
type voiceState struct {
	available bool
	dvc       bool
	session   bool
	mod       bool
	connected bool
	group     string
	groups    []voiceGroup
}

const (
	groupCafe   = "aaaaaaaa-0000-0000-0000-000000000001"
	groupLocked = "aaaaaaaa-0000-0000-0000-000000000002"
)

// audioOK is the normal state of a server with everything installed: two groups,
// one free and one with a password, and Bia already in the cafe.
func audioOK() voiceState {
	return voiceState{
		available: true,
		dvc:       true,
		groups: []voiceGroup{
			{
				id:    groupCafe,
				name:  "Sala do café",
				typ:   "NORMAL",
				dvcId: 1,
				members: []voiceMember{
					{name: "Bia", uuid: uuidBia},
				},
			},
			{
				id:       groupLocked,
				name:     "Sala trancada",
				typ:      "NORMAL",
				password: true,
				dvcId:    2,
			},
		},
	}
}

// withSession is the same server with the player's session open.
func withSession() voiceState {
	v := audioOK()
	v.session = true
	return v
}

func (v voiceState) body() map[string]any {
	out := map[string]any{
		"available": v.available,
		"dvc":       v.dvc,
		"session":   v.session,
		"mod":       v.mod,
		"connected": v.connected,
	}
	if v.group != "" {
		out["group"] = v.group
	}
	if len(v.groups) > 0 {
		out["groups"] = v.rawGroups()
	}
	return out
}

func (v voiceState) rawGroups() []map[string]any {
	out := make([]map[string]any, 0, len(v.groups))
	for _, g := range v.groups {
		raw := map[string]any{
			"id":       g.id,
			"name":     g.name,
			"password": g.password,
		}
		if g.typ != "" {
			raw["type"] = g.typ
		}
		if g.dvcId > 0 {
			raw["dvcId"] = g.dvcId
		}
		if len(g.members) > 0 {
			members := make([]map[string]string, 0, len(g.members))
			for _, m := range g.members {
				entry := map[string]string{"name": m.name}
				if m.uuid != "" {
					entry["uuid"] = m.uuid
				}
				members = append(members, entry)
			}
			raw["members"] = members
		}
		out = append(out, raw)
	}
	return out
}

// query carries the whole snapshot in a single parameter. A list of groups with
// members does not fit flat keys (`voice_group_1_name`, `voice_group_1_...`), and
// inventing a positional format would be worse than encoded JSON.
func (v voiceState) query() string {
	raw, err := json.Marshal(v.body())
	if err != nil {
		return ""
	}
	return "voice=" + url.QueryEscape(string(raw))
}

func registerVoiceSteps(sc *godog.ScenarioContext, w *world) {
	// --- opening the screens ------------------------------------------------

	sc.Step(`^o jogador "([^"]*)" abre a tela de voz sem sessão ativa$`,
		func(player string) error {
			return w.openVoice("voice", player, audioOK())
		})

	sc.Step(`^o jogador "([^"]*)" abre a tela de voz com sessão ativa$`,
		func(player string) error {
			return w.openVoice("voice", player, withSession())
		})

	sc.Step(`^o jogador "([^"]*)" abre a tela de voz com sessão ativa em um grupo$`,
		func(player string) error {
			v := withSession()
			v.group = groupCafe
			return w.openVoice("voice", player, v)
		})

	// The DVC did not assign a friendly id to this group (absent or changed
	// plugin): the API must refuse instead of returning a command that cannot
	// join.
	sc.Step(`^o jogador "([^"]*)" abre a tela de voz com sessão ativa sem ID do DVC para o grupo "([^"]*)"$`,
		func(player, id string) error {
			v := withSession()
			for i := range v.groups {
				if v.groups[i].id == id {
					v.groups[i].dvcId = 0
				}
			}
			return w.openVoice("voice", player, v)
		})

	sc.Step(`^o jogador "([^"]*)" abre a tela de voz com sessão ativa e sem grupos$`,
		func(player string) error {
			v := withSession()
			v.groups = nil
			return w.openVoice("voice", player, v)
		})

	// Without the voice plugin there is neither group nor session to show: the
	// screen says so instead of offering buttons that will fail.
	sc.Step(`^o jogador "([^"]*)" abre a tela de voz com a voz indisponível$`,
		func(player string) error {
			return w.openVoice("voice", player, voiceState{})
		})

	// The DVC is the Discord bridge. Without it Simple Voice Chat works, but a
	// player with no mod has no audio at all — and `/dvc` does not exist.
	sc.Step(`^o jogador "([^"]*)" abre a tela de voz sem a ponte do Discord$`,
		func(player string) error {
			v := audioOK()
			v.dvc = false
			return w.openVoice("voice", player, v)
		})

	// A group that closed between the list click and the open: 404, not a blank
	// screen with a button that does nothing.
	sc.Step(`^o jogador "([^"]*)" abre a tela do grupo "([^"]*)" sem esse grupo$`,
		func(player, id string) error {
			return w.openVoice("voice_group:"+id, player, withSession())
		})

	// --- the player's own client -------------------------------------------

	// The mod is in the client AND it handshook: the player has audio without
	// any Discord bridge, so there is nothing to "start".
	sc.Step(`^o jogador "([^"]*)" abre a tela de voz com o mod conectado$`,
		func(player string) error {
			v := audioOK()
			v.mod = true
			v.connected = true
			return w.openVoice("voice", player, v)
		})

	// Installed but not connected: the mod is there and the handshake has not
	// happened (UDP blocked, client muted the connection). The screen says so
	// instead of telling the player to start a Discord session.
	sc.Step(`^o jogador "([^"]*)" abre a tela de voz com o mod instalado mas desconectado$`,
		func(player string) error {
			v := audioOK()
			v.mod = true
			v.connected = false
			return w.openVoice("voice", player, v)
		})

	sc.Step(`^o jogador "([^"]*)" abre a tela de voz sem o mod no cliente$`,
		func(player string) error {
			v := audioOK()
			v.mod = false
			v.connected = false
			return w.openVoice("voice", player, v)
		})

	// --- assertions ---------------------------------------------------------

	// The limit belongs to the DVC (number of bots in the config), so the screen
	// can promise no slot and show no "2 of 3".
	sc.Step(`^nenhum item do menu fala de limite de sessões$`, func() error {
		fraction := regexp.MustCompile(`\d+\s*(/|de)\s*\d+`)
		for _, it := range w.render.Items {
			texts := append([]string{it.Name}, it.Lore...)
			for _, t := range texts {
				stripped := strings.ToLower(stripColors(t))
				if strings.Contains(stripped, "limite") || fraction.MatchString(stripped) {
					return fmt.Errorf("item %q talks about a session limit: %q", it.Name, t)
				}
			}
		}
		return nil
	})

	// Who is in the group are HEADS: the player recognizes the person by the face,
	// not by a text list.
	sc.Step(`^o menu de voz mostra o membro "([^"]*)"$`, func(name string) error {
		if _, ok := w.headOf(name); ok {
			return nil
		}
		for _, it := range w.render.Items {
			if strings.Contains(strings.ToLower(stripColors(it.Name)), strings.ToLower(name)) {
				return nil
			}
		}
		return fmt.Errorf("menu %q does not show the member %q", w.render.Screen, name)
	})

	// --- the returned command -----------------------------------------------

	// The plugin runs ONE command as the player. It is the proxy: the API decides
	// which one, the plugin only dispatches.
	sc.Step(`^a resposta executa o comando "([^"]*)"$`, func(want string) error {
		if w.result.Command != want {
			return fmt.Errorf("command %q, expected %q", w.result.Command, want)
		}
		return nil
	})

	// A screen that only INFORMS must not dispatch anything: a command with an
	// empty string is the plugin's "nothing to run".
	sc.Step(`^a resposta não executa nenhum comando$`, func() error {
		if w.result.Command != "" {
			return fmt.Errorf("command %q, expected none", w.result.Command)
		}
		return nil
	})

	sc.Step(`^a resposta junta o jogador ao grupo "([^"]*)"$`, func(id string) error {
		if !strings.Contains(w.result.Command, id) {
			return fmt.Errorf("command %q does not mention the group %q", w.result.Command, id)
		}
		return nil
	})

	sc.Step(`^a resposta junta o jogador ao grupo "([^"]*)" com a senha "([^"]*)"$`,
		func(id, password string) error {
			if !strings.Contains(w.result.Command, id) {
				return fmt.Errorf("command %q does not mention the group %q", w.result.Command, id)
			}
			if !strings.Contains(w.result.Command, password) {
				return fmt.Errorf("command %q does not carry the password", w.result.Command)
			}
			return nil
		})

	sc.Step(`^a resposta não junta o jogador a nenhum grupo$`, func() error {
		if strings.Contains(strings.ToLower(w.result.Command), "join") {
			return fmt.Errorf("command %q joins the player, expected none", w.result.Command)
		}
		return nil
	})

	sc.Step(`^a pergunta menciona "([^"]*)"$`, func(needle string) error {
		if w.result.Prompt == nil {
			return fmt.Errorf("result without prompt: %s", w.body)
		}
		if !strings.Contains(strings.ToLower(stripColors(w.result.Prompt.Text)), strings.ToLower(needle)) {
			return fmt.Errorf("prompt %q does not mention %q", w.result.Prompt.Text, needle)
		}
		return nil
	})

	sc.Step(`^o jogador "([^"]*)" responde a senha "([^"]*)"$`, func(player, password string) error {
		if w.result.Prompt == nil {
			return fmt.Errorf("nothing was asked before the password answer")
		}
		return w.answerVoice(w.render.Screen, player, w.result.Prompt.ID, password, withSession())
	})

	// Joining requires a session: without one the player has no audio, and
	// entering the group would only leave them mute in a channel where everybody
	// talks.
	sc.Step(`^o jogador "([^"]*)" tenta juntar-se ao grupo sem sessão de voz$`, func(player string) error {
		it, ok := w.itemNamed("Juntar-se")
		if !ok {
			return fmt.Errorf("menu %q has no item %q", w.render.Screen, "Juntar-se")
		}
		return w.clickVoice(w.render.Screen, player, nil, it.Key, audioOK())
	})
}

// openVoice requests a voice screen sending the snapshot in the query — it is the
// path of the plugin's `openScreen`, which captures the state on the main thread
// before HTTP.
func (w *world) openVoice(screen, player string, v voiceState) error {
	w.voice = &v
	admin := ""
	if isAdmin(player) {
		admin = "&admin=true"
	}
	return w.getScreenRaw(fmt.Sprintf("%s/v1/screens/%s?uuid=%s&name=%s%s&%s",
		w.server.URL, screen, uuidOf(player), player, admin, v.query()))
}

// clickVoice is the normal click with the voice snapshot in the body. Without it
// the API could not know whether the group has a password nor whether the session
// is open.
func (w *world) clickVoice(screen, player string, slot *int, key string, v voiceState) error {
	w.voice = &v
	payload := map[string]any{
		"screen": screen,
		"player": map[string]string{"uuid": uuidOf(player), "name": player},
		"voice":  v.body(),
	}
	if slot != nil {
		payload["slot"] = *slot
	}
	if key != "" {
		payload["key"] = key
	}
	if isAdmin(player) {
		payload["admin"] = true
	}
	return w.postClick(payload)
}

// answerVoice returns the password typed in chat, with the same snapshot as the
// click.
func (w *world) answerVoice(screen, player, prompt, text string, v voiceState) error {
	w.voice = &v
	return w.postClick(map[string]any{
		"screen": screen,
		"player": map[string]string{"uuid": uuidOf(player), "name": player},
		"prompt": prompt,
		"text":   text,
		"voice":  v.body(),
		"admin":  isAdmin(player),
	})
}
