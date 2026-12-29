package shop

import (
	"math"
	"time"
)

// Order is a buy request published in "Loja" → "Ordens": the requester locks the
// payment in escrow up front and any player can fulfill it by handing over the
// requested item.
type Order struct {
	ID            string
	RequesterID   string
	RequesterName string
	Material      string
	ItemName      string
	Qty           int
	Remaining     int
	// UnitPrice is the price of one unit, or of the whole batch when PriceMode
	// is PriceWholesale. Read it through PriceFor/Total, never raw.
	UnitPrice int64
	PriceMode PricingMode
	Escrow    int64
	Status    string
	CreatedAt time.Time
	// Refunded is the escrow returned by the cancellation that produced this
	// value; not persisted, only carried to the event.
	Refunded int64
}

// priceForOrder is the single money calculation of an order: a wholesale order
// charges its lot price once, a per-unit order charges qty * price saturated at
// math.MaxInt64 so a multiplication can never wrap negative.
func priceForOrder(unitPrice int64, mode PricingMode, qty int) int64 {
	if mode == PriceWholesale {
		return unitPrice
	}
	if unitPrice > 0 && int64(qty) > math.MaxInt64/unitPrice {
		return math.MaxInt64
	}
	return int64(qty) * unitPrice
}

// PriceFor is what `qty` units of this order cost. A wholesale order is one lot
// (or the whole remaining lot when partially open), so the answer is the lot
// price regardless of qty.
func (o Order) PriceFor(qty int) int64 {
	return priceForOrder(o.UnitPrice, o.PriceMode, qty)
}

// Total is the full value of the order at creation.
func (o Order) Total() int64 {
	return o.PriceFor(o.Qty)
}

// IsOpen reports whether the order still accepts fulfillments.
func (o Order) IsOpen() bool { return o.Status == OrderOpen && o.Remaining > 0 }

const (
	OrderOpen      = "open"
	OrderDone      = "done"
	OrderCancelled = "cancelled"
)

// Fulfillment is one provider's delivery against an order. It becomes a pending
// claim for the requester until the plugin delivers it straight into the
// Minecraft inventory (claimed_at is set by the claim action).
type Fulfillment struct {
	ID           string
	OrderID      string
	ProviderID   string
	ProviderName string
	Material     string
	ItemName     string
	Qty          int
	UnitPrice    int64
	PriceMode    PricingMode
	Total        int64
	Tax          int64
}

// PriceFor is what `qty` units of this fulfillment are worth, following the
// order's PricingMode. Kept as a method next to Order.PriceFor so trim and
// repositories never multiply a wholesale lot by its unit count.
func (f Fulfillment) PriceFor(qty int) int64 {
	return priceForOrder(f.UnitPrice, f.PriceMode, qty)
}

// OrderClaim is a pending delivery the requester can redeem into their
// inventory. It is derived from an unclaimed fulfillment row.
type OrderClaim struct {
	ID            string
	OrderID       string
	RequesterID   string
	RequesterName string
	ProviderName  string
	Material      string
	ItemName      string
	ItemData      string
	Qty           int
	PriceMode     PricingMode
	CreatedAt     time.Time
}

// OrderCreatedEvent is published after the escrow debit committed.
type OrderCreatedEvent struct {
	OrderID   string
	Requester string
	ItemName  string
	Qty       int
	UnitPrice int64
	Total     int64
	At        time.Time
}

func (OrderCreatedEvent) Name() string            { return "shop.order_created" }
func (e OrderCreatedEvent) OccurredAt() time.Time { return e.At }

// OrderCancelledEvent is published after the remaining escrow was refunded.
type OrderCancelledEvent struct {
	OrderID   string
	Requester string
	ItemName  string
	Remaining int
	Refund    int64
	At        time.Time
}

func (OrderCancelledEvent) Name() string            { return "shop.order_cancelled" }
func (e OrderCancelledEvent) OccurredAt() time.Time { return e.At }

// OrderFulfilledEvent is published after a provider's delivery committed.
type OrderFulfilledEvent struct {
	OrderID     string
	Provider    string
	Requester   string
	ItemName    string
	Qty         int
	Total       int64
	Tax         int64
	Fulfillment string
	At          time.Time
}

func (OrderFulfilledEvent) Name() string            { return "shop.order_fulfilled" }
func (e OrderFulfilledEvent) OccurredAt() time.Time { return e.At }

// TrimOrderFulfillmentCommand corrects an order fulfillment to the units that
// really left the provider's inventory. Zero reverses the whole fulfillment.
type TrimOrderFulfillmentCommand struct {
	FulfillmentID string
	Taken         int
	CallerUUID    string
}

// RestoreOrderClaimCommand puts a claimed order delivery back into the pending
// claim list when the plugin could not fit it in the requester's inventory.
type RestoreOrderClaimCommand struct {
	ClaimID    string
	CallerUUID string
}
