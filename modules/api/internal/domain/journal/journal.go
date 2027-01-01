// Package journal persists the domain events the bus publishes.
//
// ## Why this exists apart from the trigger rows
//
// The table trigger records what a ROW looked like before and after. It cannot
// say who clicked: the table does not know who is logged in. The event carries
// the player and the intention, so the two records answer different questions:
//
//	ops.audit_journal (source='trigger'): "what Alex's chest looked like at 3:05" (full state)
//	ops.audit_journal (source='event'):   "who deposited, and when"          (author and intent)
//
// Both live in the SAME table: one ledger, pages of different kinds.
//
// ## Why it never fails the click
//
// The bus logs a subscriber error and moves on, by design: an audit sink must
// not refuse a player's deposit. This package keeps that contract — a write
// failure is returned so the bus logs it with the event name, and the player
// keeps their result.
package journal

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/shared/cqrs"
)

// Recorder writes events to `ops.audit_journal` with `source = 'event'`.
type Recorder struct {
	db *pgxpool.Pool
}

// NewRecorder wires the pool.
func NewRecorder(db *pgxpool.Pool) *Recorder { return &Recorder{db: db} }

// Record is the bus observer. It is registered once and sees EVERY event, so a
// module that adds a new event is audited without touching this file.
func (r *Recorder) Record(ctx context.Context, event cqrs.Event) error {
	payload, err := json.Marshal(event)
	if err != nil {
		return fmt.Errorf("encode event %s: %w", event.Name(), err)
	}
	actorUUID, actorName := actor(event)
	occurred := event.OccurredAt()
	if occurred.IsZero() {
		// An event built without a clock is still an event; the recording time
		// is the best honest instant.
		occurred = time.Now()
	}
	if _, err := r.db.Exec(ctx, `
		INSERT INTO ops.audit_journal
			(at, source, entity, op, actor_uuid, actor_name, payload)
		VALUES ($1, 'event', $2, 'EVENT', $3, $4, $5)`,
		occurred, event.Name(), actorUUID, actorName, payload); err != nil {
		return fmt.Errorf("record event %s: %w", event.Name(), err)
	}
	return nil
}

// actorFields are the field names the events use for the player who acted.
//
// ## Why reflection and not a type switch
//
// A switch is a list to keep in sync with every domain: add an event and forget
// the case, and the journal keeps the payload but loses the author — the exact
// silence this package exists to prevent. Reading the struct finds the author of
// an event that did not exist when this file was written. A field of another
// type or an empty string is skipped, so a payload without a player (a module
// switch) records the event with no actor instead of failing.
var actorFields = []struct{ uuid, name string }{
	{"PlayerID", "Player"},
	{"PlayerUUID", "PlayerName"},
	{"OwnerUUID", "OwnerName"},
	{"BuyerID", "Buyer"},
	{"SellerID", "Seller"},
	{"VoterUUID", "VoterName"},
	{"CallerUUID", "CallerName"},
}

func actor(event cqrs.Event) (string, string) {
	value := reflect.Indirect(reflect.ValueOf(event))
	if value.Kind() != reflect.Struct {
		return "", ""
	}
	for _, pair := range actorFields {
		uuid := stringField(value, pair.uuid)
		if uuid == "" {
			continue
		}
		return uuid, stringField(value, pair.name)
	}
	return "", ""
}

func stringField(value reflect.Value, name string) string {
	field := value.FieldByName(name)
	if !field.IsValid() || field.Kind() != reflect.String {
		return ""
	}
	return field.String()
}
