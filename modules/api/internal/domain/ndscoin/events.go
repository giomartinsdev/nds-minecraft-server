package ndscoin

import "time"

// Claimed is published after a mission reward is credited. It is produced only
// after the commit, so an observer never sees money that rolled back.
type Claimed struct {
	PlayerID string
	Player   string
	Mission  string
	Reward   int64
	Balance  int64
	At       time.Time
}

func (Claimed) Name() string            { return "ndscoin.mission_claimed" }
func (e Claimed) OccurredAt() time.Time { return e.At }
