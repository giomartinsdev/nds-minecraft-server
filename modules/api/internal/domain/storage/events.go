package storage

import "time"

// ItemStored is published when an item enters the chest.
type ItemStored struct {
	StorageID string
	PlayerID  string
	Player    string
	ItemName  string
	Qty       int
	Slot      int
	At        time.Time
}

func (ItemStored) Name() string            { return "storage.item_stored" }
func (e ItemStored) OccurredAt() time.Time { return e.At }

// ItemWithdrawn is published when the player takes an item out. It carries no
// money: the chest is not a shop.
type ItemWithdrawn struct {
	StorageID string
	PlayerID  string
	Player    string
	ItemName  string
	Qty       int
	Slot      int
	At        time.Time
}

func (ItemWithdrawn) Name() string            { return "storage.item_withdrawn" }
func (e ItemWithdrawn) OccurredAt() time.Time { return e.At }
