package craude

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"
)

type staticProvider struct {
	snap  Snapshot
	calls int
}

func (p *staticProvider) Snapshot(context.Context) (Snapshot, error) {
	p.calls++
	return p.snap, nil
}

type scriptedChat struct {
	responses []Message
	calls     int
}

func (c *scriptedChat) Complete(_ context.Context, _ []Message, _ []Tool) (Message, error) {
	c.calls++
	if len(c.responses) == 0 {
		return Message{}, errors.New("sem respostas roteirizadas")
	}
	resp := c.responses[0]
	if len(c.responses) > 1 {
		c.responses = c.responses[1:]
	}
	return resp, nil
}

type fakeSettings struct {
	items []Setting
}

func (f fakeSettings) Search(context.Context, string) ([]Setting, error) {
	return f.items, nil
}

func toolCall(id, name, args string) Message {
	return Message{
		Role: "assistant",
		ToolCalls: []ToolCall{{
			ID:       id,
			Type:     "function",
			Function: FunctionCall{Name: name, Arguments: args},
		}},
	}
}

func testSnapshot() Snapshot {
	return Snapshot{
		BuiltAt: time.Now(),
		Sources: []Source{{
			Path: "/world/datapacks/Dungeons and Taverns v6.2.0.zip!/data/nova_structures/enchantment/photosynthesis.json",
			Kind: "datapack",
			Content: `{
  "description": {"translate": "enchantment.nova_structures.photosynthesis"},
  "supported_items": "#minecraft:enchantable/durability",
  "max_level": 1
}`,
		}},
	}
}

func TestAskSearchAliasAndCachesSnapshot(t *testing.T) {
	provider := &staticProvider{snap: testSnapshot()}
	chat := &scriptedChat{responses: []Message{
		toolCall("1", "buscar_no_servidor", `{"termo":"fotossíntese"}`),
		{Role: "assistant", Content: `O encantamento Fotossíntese (photosynthesis) existe no datapack Dungeons and Taverns. Fonte: /world/datapacks/Dungeons and Taverns v6.2.0.zip!/data/nova_structures/enchantment/photosynthesis.json.`},
	}}
	svc := NewService(provider, chat, nil, slog.New(slog.NewTextHandler(io.Discard, nil))).WithTTL(time.Hour)
	ans, err := svc.Ask(context.Background(), Ask{PlayerUUID: "uuid", PlayerName: "Gio", Question: "O que é fotossíntese?"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(ans.Answer, "photosynthesis") {
		t.Fatalf("answer = %q", ans.Answer)
	}
	if len(ans.Sources) != 1 || !strings.HasSuffix(ans.Sources[0], "photosynthesis.json") {
		t.Fatalf("sources = %v", ans.Sources)
	}
	if provider.calls != 1 {
		t.Fatalf("snapshot calls = %d", provider.calls)
	}
}

func TestAskNoToolAfterNudgeFallsBack(t *testing.T) {
	provider := &staticProvider{snap: testSnapshot()}
	chat := &scriptedChat{responses: []Message{
		{Role: "assistant", Content: "Resposta inventada sem fonte."},
		{Role: "assistant", Content: "Outra resposta inventada."},
	}}
	svc := NewService(provider, chat, nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	ans, err := svc.Ask(context.Background(), Ask{PlayerName: "Gio", Question: "Qual a chance?"})
	if err != nil {
		t.Fatal(err)
	}
	if ans.Answer != FallbackAnswer || len(ans.Sources) != 0 {
		t.Fatalf("expected fallback, got %+v", ans)
	}
	if chat.calls != 2 {
		t.Fatalf("model calls = %d, want 2 (initial + nudge)", chat.calls)
	}
}

func TestAskToolWithoutEvidenceFallsBack(t *testing.T) {
	provider := &staticProvider{snap: testSnapshot()}
	chat := &scriptedChat{responses: []Message{
		toolCall("1", "buscar_no_servidor", `{"termo":"dragão inexistente"}`),
		{Role: "assistant", Content: "Existe sim, com 50% de chance."},
	}}
	svc := NewService(provider, chat, nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	ans, err := svc.Ask(context.Background(), Ask{PlayerName: "Gio", Question: "Chance do dragão?"})
	if err != nil {
		t.Fatal(err)
	}
	if ans.Answer != FallbackAnswer {
		t.Fatalf("answer without sources must be fallback, got %q", ans.Answer)
	}
}

func TestAskReadFileAndSettingsTools(t *testing.T) {
	provider := &staticProvider{snap: testSnapshot()}
	chat := &scriptedChat{responses: []Message{
		toolCall("1", "ler_arquivo_do_servidor", `{"caminho":"/world/datapacks/Dungeons and Taverns v6.2.0.zip!/data/nova_structures/enchantment/photosynthesis.json"}`),
		toolCall("2", "consultar_configuracao_do_jogo", `{"termo":"montaria"}`),
		{Role: "assistant", Content: "Resposta baseada nas fontes."},
	}}
	settings := fakeSettings{items: []Setting{{Key: "ndscommon.mount.speed", Value: "1.2"}}}
	svc := NewService(provider, chat, settings, slog.New(slog.NewTextHandler(io.Discard, nil)))
	ans, err := svc.Ask(context.Background(), Ask{PlayerName: "Gio", Question: "Configuração da montaria e fotossíntese?"})
	if err != nil {
		t.Fatal(err)
	}
	if ans.Answer != "Resposta baseada nas fontes." {
		t.Fatalf("answer = %q", ans.Answer)
	}
	if len(ans.Sources) != 2 || ans.Sources[1] != "server_settings" {
		t.Fatalf("sources = %v", ans.Sources)
	}
}

func TestAskStopsAfterToolRoundLimit(t *testing.T) {
	provider := &staticProvider{snap: testSnapshot()}
	chat := &scriptedChat{responses: []Message{
		toolCall("x", "buscar_no_servidor", `{"termo":"photosynthesis"}`),
	}}
	svc := NewService(provider, chat, nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	ans, err := svc.Ask(context.Background(), Ask{PlayerName: "Gio", Question: "Loop?"})
	if err != nil {
		t.Fatal(err)
	}
	if ans.Answer != FallbackAnswer {
		t.Fatalf("expected fallback after limit, got %q", ans.Answer)
	}
	if chat.calls != 5 {
		t.Fatalf("model calls = %d, want 4 tool rounds + final check", chat.calls)
	}
}

func TestAskEmptyQuestion(t *testing.T) {
	svc := NewService(&staticProvider{}, &scriptedChat{}, nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if _, err := svc.Ask(context.Background(), Ask{Question: "   "}); !errors.Is(err, ErrEmptyQuestion) {
		t.Fatalf("err = %v, want ErrEmptyQuestion", err)
	}
}

func TestAskLimitForcesFinalAnswerFromEvidence(t *testing.T) {
	provider := &staticProvider{snap: testSnapshot()}
	chat := &scriptedChat{responses: []Message{
		toolCall("1", "buscar_no_servidor", `{"termo":"fotossíntese"}`),
		toolCall("2", "buscar_no_servidor", `{"termo":"photosynthesis"}`),
		toolCall("3", "buscar_no_servidor", `{"termo":"photossíntese"}`),
		toolCall("4", "buscar_no_servidor", `{"termo":"photosynthesi"}`),
		{Role: "assistant", Content: "Fotossíntese existe no datapack Dungeons and Taverns."},
	}}
	svc := NewService(provider, chat, nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	ans, err := svc.Ask(context.Background(), Ask{PlayerName: "Gio", Question: "O que é fotossíntese?"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(ans.Answer, "Fotossíntese existe") {
		t.Fatalf("expected final grounded answer, got %q", ans.Answer)
	}
	if chat.calls != 5 {
		t.Fatalf("model calls = %d, want 5 (4 tool rounds + forced final)", chat.calls)
	}
}
