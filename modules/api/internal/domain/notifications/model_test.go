package notifications

import (
	"strings"
	"testing"
	"time"

	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/shared/ui"
)

func TestNotificationRowCarriesTitleDetailMaterialAndDate(t *testing.T) {
	at := time.Date(2026, 12, 22, 15, 30, 0, 0, time.UTC)
	row := notificationRow(10, FeedEvent{
		ID:       "notice:7",
		Kind:     "notice",
		At:       at,
		Title:    "Aviso do servidor",
		Detail:   "Servidor reinicia às 20h",
		Material: "BELL",
	})
	if row.Slot != 10 {
		t.Fatalf("slot = %d, want 10", row.Slot)
	}
	if row.Key != ItemKeyPrefix+"notice:7" {
		t.Fatalf("key = %q, want %q", row.Key, ItemKeyPrefix+"notice:7")
	}
	if row.Material != "BELL" {
		t.Fatalf("material = %q, want BELL", row.Material)
	}
	if !strings.Contains(row.Name, "Aviso do servidor") {
		t.Fatalf("name = %q", row.Name)
	}
	body := strings.Join(row.Lore, "\n")
	if !strings.Contains(body, "Servidor reinicia às 20h") {
		t.Fatalf("lore missing detail: %q", body)
	}
	wantDate := at.In(ui.Brazil).Format("02/01/2006 15:04")
	if !strings.Contains(body, wantDate) {
		t.Fatalf("lore missing date %q: %q", wantDate, body)
	}
}

func TestNotificationRowDefaultsEmptyMaterialAndTitle(t *testing.T) {
	row := notificationRow(11, FeedEvent{ID: "guild_chat:1", Detail: "oi time"})
	if row.Material != "PAPER" {
		t.Fatalf("material = %q, want PAPER", row.Material)
	}
	if !strings.Contains(row.Name, "Notificação") {
		t.Fatalf("name = %q", row.Name)
	}
}

func TestCenteredNoteUsesMiddleSlot(t *testing.T) {
	slots := []int{10, 11, 12}
	item := centeredNote(slots, ItemKeyPrefix+"empty", "&f&lTudo em dia", "&7Nada novo.")
	if item.Slot != 11 {
		t.Fatalf("slot = %d, want 11", item.Slot)
	}
	if item.Key != ItemKeyPrefix+"empty" {
		t.Fatalf("key = %q", item.Key)
	}
}

func TestSplitPickTarget(t *testing.T) {
	uuid, name, ok := splitPickTarget("uuid-1|Bia")
	if !ok || uuid != "uuid-1" || name != "Bia" {
		t.Fatalf("splitPickTarget = %q, %q, %v", uuid, name, ok)
	}
	if _, _, ok := splitPickTarget("sem-separador"); ok {
		t.Fatal("target without separator should be rejected")
	}
	if _, _, ok := splitPickTarget("|"); ok {
		t.Fatal("empty target should be rejected")
	}
}
