package pix

import "time"

// Transferred is published AFTER the transaction committed. The balance cache
// observer drops the sidebar aggregate on every event, so the sender's new
// balance reaches the scoreboard immediately instead of waiting for the TTL.
//
// The event is the public record of the movement; the append-only audit journal
// picks it up too, because it observes every event.
type Transferred struct {
	ID       string
	FromUUID string
	FromName string
	ToUUID   string
	ToName   string
	Amount   int64
	At       time.Time
}

func (Transferred) Name() string            { return "pix.transferred" }
func (e Transferred) OccurredAt() time.Time { return e.At }
