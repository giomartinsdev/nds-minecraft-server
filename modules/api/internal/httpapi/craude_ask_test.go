package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/craude"
)

type fakeCraude struct {
	answer craude.Answer
	err    error
	got    craude.Ask
}

func (f *fakeCraude) Ask(_ context.Context, ask craude.Ask) (craude.Answer, error) {
	f.got = ask
	return f.answer, f.err
}

func TestCraudeAskHandler(t *testing.T) {
	svc := &fakeCraude{answer: craude.Answer{
		Answer:  "Fotossíntese repara o item sob luz do sol.",
		Sources: []string{"/world/datapacks/Dungeons and Taverns v6.2.0.zip!/data/nova_structures/enchantment/photosynthesis.json"},
	}}
	h := &Handlers{Craude: svc, Log: slog.New(slog.NewTextHandler(io.Discard, nil))}

	body := `{"uuid":"11111111-1111-1111-1111-111111111111","name":"Gio","question":"O que é fotossíntese?"}`
	req := httptest.NewRequest(http.MethodPost, "/v1/craude/ask", strings.NewReader(body))
	rec := httptest.NewRecorder()
	h.CraudeAsk(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body = %s", rec.Code, rec.Body.String())
	}
	var got craude.Answer
	if err := json.NewDecoder(rec.Body).Decode(&got); err != nil {
		t.Fatal(err)
	}
	if got.Answer != svc.answer.Answer || len(got.Sources) != 1 {
		t.Fatalf("response = %+v", got)
	}
	if svc.got.PlayerName != "Gio" || svc.got.PlayerUUID != "11111111-1111-1111-1111-111111111111" {
		t.Fatalf("ask = %+v", svc.got)
	}

	bad := httptest.NewRequest(http.MethodPost, "/v1/craude/ask", strings.NewReader(`{"uuid":"nope","name":"Gio","question":"x"}`))
	badRec := httptest.NewRecorder()
	h.CraudeAsk(badRec, bad)
	if badRec.Code != http.StatusBadRequest {
		t.Fatalf("bad uuid status = %d", badRec.Code)
	}

	svc.err = errors.New("panel down")
	failReq := httptest.NewRequest(http.MethodPost, "/v1/craude/ask", strings.NewReader(body))
	failRec := httptest.NewRecorder()
	h.CraudeAsk(failRec, failReq)
	if failRec.Code != http.StatusServiceUnavailable {
		t.Fatalf("failure status = %d", failRec.Code)
	}
}
