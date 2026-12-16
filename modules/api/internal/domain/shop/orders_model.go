package shop

import "time"

// Order is a buy request published in Loja → Ordens: the requester locks the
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
	UnitPrice     int64
	Escrow        int64
	Status        string
	CreatedAt     time.Time
	// Refunded is the escrow returned by the cancellation that produced this
	// value; not persisted, only carried to the event.
	Refunded int64
}

// Total is the full value of the order at creation.
func (o Order) Total() int64 { return int64(o.Qty) * o.UnitPrice }

// IsOpen reports whether the order still accepts fulfillments.
func (o Order) IsOpen() bool { return o.Status == OrderOpen && o.Remaining > 0 }

const (
	OrderOpen      = "open"
	OrderDone      = "done"
	OrderCancelled = "cancelled"
)

// Fulfillment is one provider's delivery against an order.
type Fulfillment struct {
	ID           string
	OrderID      string
	ProviderID   string
	ProviderName string
	Material     string
	ItemName     string
	Qty          int
	UnitPrice    int64
	Total        int64
	Tax          int64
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
