package contracts

import "time"

// Claimed is published after a contract reward is credited. It is produced only
// after the commit, so an observer never sees money that rolled back.
type Claimed struct {
	PlayerID string
	Player   string
	Contract string
	Kind     string
	Reward   int64
	Balance  int64
	At       time.Time
}

func (Claimed) Name() string            { return "contracts.claimed" }
func (e Claimed) OccurredAt() time.Time { return e.At }
