package notifications

import (
	"testing"

	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/domain/inbox"
)

// Every event kind the inbox can derive must exist in the notifications
// catalog. The feed filters by these ids and the screen draws one switch per
// entry; a new event kind missing here would be either impossible to silence
// or silently dropped. This is the standing check that every new feature with
// player-facing news stays inside the notification system.
func TestEveryInboxKindIsInNotificationCatalog(t *testing.T) {
	seen := map[string]bool{}
	for _, kind := range Kinds {
		if seen[kind.ID] {
			t.Fatalf("duplicate notification kind %q", kind.ID)
		}
		if kind.Label == "" || kind.Material == "" {
			t.Fatalf("notification kind %q needs a label and material", kind.ID)
		}
		seen[kind.ID] = true
	}
	for _, kind := range inbox.EventKinds {
		if !seen[kind] {
			t.Errorf("inbox event kind %q has no entry in notifications.Kinds", kind)
		}
	}
	if !seen[inbox.KindOrder] {
		t.Errorf("Orders event kind %q must be in notifications.Kinds", inbox.KindOrder)
	}
}
