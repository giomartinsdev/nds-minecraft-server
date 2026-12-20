package voice

import (
	"context"
	"strings"
	"testing"

	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/domain/menu"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/shared/ui"
)

const testGroupID = "aaaaaaaa-0000-0000-0000-000000000001"

func joinRequest(state ui.VoiceState, group ui.VoiceGroup) menu.Request {
	state.Available = true
	if state.Groups == nil {
		state.Groups = []ui.VoiceGroup{group}
	}
	return menu.Request{
		Slug:   group.ID,
		Player: ui.Player{UUID: "alex-uuid", Name: "Alex"},
		Voice:  state,
	}
}

// A player without the mod (Bedrock through the DVC) cannot run /voicechat
// join: Simple Voice Chat refuses it before joining (isCompatible). The API
// must route them through the DVC command with the friendly id the plugin
// sent.
func TestJoinCommandRoutesDVCPlayerThroughBridge(t *testing.T) {
	m := NewModule()
	group := ui.VoiceGroup{ID: testGroupID, Name: "Sala do café", DVCID: 1}
	req := joinRequest(ui.VoiceState{Session: true}, group)

	result, _, err := m.Actions()["voice_join"](context.Background(), req, ui.Action{})
	if err != nil {
		t.Fatal(err)
	}
	if !result.OK || result.Command != "dvc group join 1" {
		t.Fatalf("result = %+v, want dvc group join 1", result)
	}
}

// A player with the mod keeps Simple Voice Chat's own command and its UUID:
// the DVC friendly id is not involved.
func TestJoinCommandRoutesModPlayerThroughVoicechat(t *testing.T) {
	m := NewModule()
	group := ui.VoiceGroup{ID: testGroupID, Name: "Sala do café", DVCID: 1}
	req := joinRequest(ui.VoiceState{Mod: true, Connected: true}, group)

	result, _, err := m.Actions()["voice_join"](context.Background(), req, ui.Action{})
	if err != nil {
		t.Fatal(err)
	}
	if !result.OK || result.Command != "voicechat join "+testGroupID {
		t.Fatalf("result = %+v, want voicechat join %s", result, testGroupID)
	}
}

// Without a DVC friendly id there is no command that can join a non-mod
// player; returning /voicechat join would look like a click that never
// enters. Refuse with an explanation.
func TestJoinRefusesDVCPlayerWhenGroupHasNoDVCID(t *testing.T) {
	m := NewModule()
	group := ui.VoiceGroup{ID: testGroupID, Name: "Sala do café"}
	req := joinRequest(ui.VoiceState{Session: true}, group)

	result, _, err := m.Actions()["voice_join"](context.Background(), req, ui.Action{})
	if err != nil {
		t.Fatal(err)
	}
	if result.OK || result.Command != "" {
		t.Fatalf("result = %+v, want refusal with no command", result)
	}
	if !strings.Contains(result.Message, "DVC") {
		t.Fatalf("message = %q, want mention of DVC", result.Message)
	}
}

func TestPasswordAnswerRoutesDVCPlayerThroughBridge(t *testing.T) {
	m := NewModule()
	group := ui.VoiceGroup{ID: testGroupID, Name: "Sala trancada", Password: true, DVCID: 2}
	req := joinRequest(ui.VoiceState{Session: true}, group)

	result, _, err := m.Prompts()[PromptPassword](
		context.Background(), req, ui.Action{Type: PromptPassword, Text: "abacaxi"})
	if err != nil {
		t.Fatal(err)
	}
	if !result.OK || result.Command != "dvc group join 2 abacaxi" {
		t.Fatalf("result = %+v, want dvc group join 2 abacaxi", result)
	}
}

// Clicking a member head is informational, not a hole in the menu: the key is
// derived and has no row in screen_items, so an unresolved key would fall back
// to the glass slot and answer "Slot vazio.".
func TestResolveMemberKeyAnswersInsteadOfSlotVazio(t *testing.T) {
	m := NewModule()
	req := menu.Request{
		Slug:   "group-1",
		Player: ui.Player{UUID: "alex-uuid", Name: "Alex"},
		Voice: ui.VoiceState{
			Available: true,
			Groups: []ui.VoiceGroup{{
				ID:   "group-1",
				Name: "Sala do café",
				Members: []ui.VoiceMember{
					{Name: "Bia", UUID: "bia-uuid"},
					{Name: "Alex", UUID: "alex-uuid"},
				},
			}},
		},
	}

	other, ok := m.ResolveKey(context.Background(), MemberKeyPrefix+"bia-uuid", req)
	if !ok {
		t.Fatal("member key was not resolved")
	}
	if other.Type != "message" || !strings.Contains(other.Text, "Bia") {
		t.Fatalf("other member action = %+v, want message naming Bia", other)
	}

	self, ok := m.ResolveKey(context.Background(), MemberKeyPrefix+"alex-uuid", req)
	if !ok {
		t.Fatal("own member key was not resolved")
	}
	if self.Type != "message" || !strings.Contains(self.Text, "Sala do café") {
		t.Fatalf("own member action = %+v, want message naming the group", self)
	}

	unknown, ok := m.ResolveKey(context.Background(), MemberKeyPrefix+"someone-else", req)
	if !ok || unknown.Type != "message" {
		t.Fatalf("unknown member action = %+v (ok=%v), want informational message", unknown, ok)
	}
}
