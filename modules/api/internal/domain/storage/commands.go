package storage

// RestoreCommand puts a withdrawn slot back into the chest.
//
// It is not a click: the player may be gone (disconnected between the click and
// the delivery) or the inventory refused the stack. `StorageID` is the
// idempotency key, and `CallerUUID` is the owner the route checks.
type RestoreCommand struct {
	StorageID  string
	CallerUUID string
}

// TrimCommand corrects a deposit to the units that really left the inventory.
//
// The deposit writes the row FIRST and the plugin takes the stack AFTER, so a
// player who dropped, stored or died with part of the stack between the two
// leaves the chest claiming units nobody handed over. `Taken` is what the plugin
// really removed; zero removes the row. `StorageID` is the row, and `CallerUUID`
// is the owner the route checks.
type TrimCommand struct {
	StorageID  string
	Taken      int
	CallerUUID string
}
