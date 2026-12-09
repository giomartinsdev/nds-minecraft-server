package shelf

// RestoreCommand puts a withdrawn bench row back on the bench.
//
// It is not a click: the player may be gone (disconnected between the click and
// the delivery) or the inventory refused the stack. `ShelfID` is the idempotency
// key, and `CallerUUID` is the owner the route checks.
type RestoreCommand struct {
	ShelfID    string
	CallerUUID string
}

// TrimCommand corrects a bench deposit to the units that really left the
// inventory. Same reasoning as the chest one: the row is committed before the
// plugin removes the stack, and a discrepancy must shrink the row instead of
// leaving the bench holding units nobody handed over.
type TrimCommand struct {
	ShelfID    string
	Taken      int
	CallerUUID string
}
