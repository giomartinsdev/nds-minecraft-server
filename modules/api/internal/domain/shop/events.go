package shop

import "time"

// ListingCreated is published when an item enters custody.
type ListingCreated struct {
	ListingID string
	SellerID  string
	Seller    string
	ItemName  string
	Qty       int
	UnitPrice int64
	At        time.Time
}

func (ListingCreated) Name() string            { return "shop.listing_created" }
func (e ListingCreated) OccurredAt() time.Time { return e.At }

// ListingRemoved is published when the owner takes an item back. It carries no
// money on purpose: removal refunds nothing, because nothing was charged.
type ListingRemoved struct {
	ListingID string
	SellerID  string
	Seller    string
	ItemName  string
	Qty       int
	At        time.Time
}

func (ListingRemoved) Name() string            { return "shop.listing_removed" }
func (e ListingRemoved) OccurredAt() time.Time { return e.At }

// SaleCompleted is published after the purchase COMMITTED. A subscriber that
// broadcasts must never see a sale that rolled back, which is why the event is
// produced only after the commit and never inside the transaction.
type SaleCompleted struct {
	SaleID    string
	ListingID string
	SellerID  string
	Seller    string
	BuyerID   string
	Buyer     string
	ItemName  string
	Qty       int
	UnitPrice int64
	Total     int64
	Tax       int64
	At        time.Time
}

func (SaleCompleted) Name() string            { return "shop.sale_completed" }
func (e SaleCompleted) OccurredAt() time.Time { return e.At }

// RefundCommand reverses a completed sale whose item delivery failed.
//
// It is a command and not an event because it CHANGES money: the plugin reports
// "this sale could not be delivered" and the API decides whether it can be
// undone (the seller may have spent the coins). The sale id is the idempotency
// key of the whole operation.
type RefundCommand struct {
	SaleID string
}

// RestoreCommand puts a removed listing back into custody.
//
// It is the compensation of a removal whose delivery failed: the item is out of
// the listing because the owner took it, but the plugin could not put it in the
// inventory (a full inventory). No money is involved — nothing was charged — so
// this only flips `removed_at` back, and the listing is for sale again.
//
// The listing id is the idempotency key: restoring a listing that is already in
// custody succeeds and changes nothing.
//
// `CallerUUID` is who is reporting the failure, and it is checked against the
// listing's owner: a report naming somebody else is refused, so a stale or wrong
// listing id on the plugin side can never put another player's item on sale.
//
// An empty caller is REFUSED. It used to be accepted for the API-new/plugin-old
// window of a rollout, but a removed listing is one whose item is already in the
// seller's hand: restoring it without knowing who is calling puts an item back
// on sale that nobody has in custody, and the seller sells it twice. Every
// current plugin sends the caller, so the tolerance only opened a door.
type RestoreCommand struct {
	ListingID  string
	CallerUUID string
}

// CancelListingCommand trims a listing down to the units that really left the
// seller's inventory.
//
// The listing is created from the payload the plugin sent, and only then does
// the plugin remove the stack. If the stack is gone by then (dropped, stored in a
// chest, the player died), the listing would promise an item that never left the
// player's hands — and the seller would have both. The plugin reports how many
// units it actually took (`Taken`) and this command makes the listing match:
// zero units means the listing never happened.
//
// `Taken` is a NUMBER, not a boolean, because "I took 60 of the 64 I offered" is
// a real outcome: the player split the stack while typing. Trimming to 60 keeps
// the shop honest without inventing or destroying anything.
//
// `CallerUUID` is who is reporting, and it is checked against the listing's
// owner: a cancel SHRINKS or DELETES somebody's item, so a stale listing id on
// the plugin side must not be able to do that to another player. An empty caller
// is refused for the same reason as {@link RestoreCommand}: absence must not
// mean "anybody".
type CancelListingCommand struct {
	ListingID  string
	Taken      int
	CallerUUID string
}

// SaleRefunded is published when a failed delivery was compensated. The buyer
// got their coins back and the payload returned to the seller's shelf.
type SaleRefunded struct {
	SaleID   string
	BuyerID  string
	Buyer    string
	SellerID string
	Seller   string
	ItemName string
	Qty      int
	Total    int64
	Tax      int64
	At       time.Time
}

func (SaleRefunded) Name() string            { return "shop.sale_refunded" }
func (e SaleRefunded) OccurredAt() time.Time { return e.At }
