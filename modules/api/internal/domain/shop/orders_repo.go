package shop

import (
	"context"
	"errors"
	"fmt"
	"math"

	"github.com/jackc/pgx/v5"

	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/shared/errs"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/shared/pgxdb"
)

var (
	ErrOrderClosed        = errors.New("order is closed")
	ErrOwnOrder           = errors.New("cannot fulfill own order")
	ErrOrderInvalid       = errors.New("invalid order")
	ErrFulfillmentMissing = errors.New("order fulfillment not found")
	ErrTooManyTaken       = errors.New("reported more units than fulfilled")
	ErrOrderClaimed       = errors.New("order claim already redeemed")
)

const orderColumns = `id, requester_uuid, requester_name, material, item_name, qty,
                      remaining, unit_price, price_mode, escrow, status, created_at`

func scanOrder(row pgx.Row) (Order, error) {
	var o Order
	var mode string
	err := row.Scan(&o.ID, &o.RequesterID, &o.RequesterName, &o.Material,
		&o.ItemName, &o.Qty, &o.Remaining, &o.UnitPrice, &mode, &o.Escrow,
		&o.Status, &o.CreatedAt)
	if err == nil {
		o.PriceMode = modeOf(mode)
	}
	return o, err
}

// Order reads one order by id.
func (r *Repo) Order(ctx context.Context, id string) (Order, error) {
	o, err := scanOrder(r.db.QueryRow(ctx,
		`SELECT `+orderColumns+` FROM shop.orders WHERE id = $1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return Order{}, errs.ErrNotFound
	}
	if err != nil {
		return Order{}, fmt.Errorf("read order %q: %w", id, err)
	}
	return o, nil
}

// ListOrders returns live open orders, newest first.
func (r *Repo) ListOrders(ctx context.Context) ([]Order, error) {
	rows, err := r.db.Query(ctx, `
		SELECT `+orderColumns+`
		FROM shop.orders
		WHERE status = 'open' AND remaining > 0
		ORDER BY created_at DESC, id DESC`)
	if err != nil {
		return nil, fmt.Errorf("list orders: %w", err)
	}
	defer rows.Close()
	out := []Order{}
	for rows.Next() {
		o, err := scanOrder(rows)
		if err != nil {
			return nil, fmt.Errorf("scan order: %w", err)
		}
		out = append(out, o)
	}
	return out, rows.Err()
}

// CreateOrder debits the requester's wallet into escrow and writes the order.
//
// `mode` is optional for compatibility with callers written before the
// wholesale mode existed: omitted means per-unit. Any explicit value other than
// unit/wholesale is refused instead of silently defaulting.
func (r *Repo) CreateOrder(ctx context.Context, requester Wallet, material, itemName string, qty int, unitPrice int64, mode ...PricingMode) (Order, error) {
	priceMode := PriceUnit
	if len(mode) > 0 {
		switch mode[0] {
		case PriceUnit, PriceWholesale:
			priceMode = mode[0]
		default:
			return Order{}, ErrOrderInvalid
		}
	}
	if qty <= 0 || qty > MaxStack || unitPrice <= 0 || unitPrice > MaxUnitPrice {
		return Order{}, ErrOrderInvalid
	}
	var total int64
	if priceMode == PriceWholesale {
		// The lot price is stored once; qty is how many units the lot carries.
		total = unitPrice
	} else {
		if int64(qty) > math.MaxInt64/unitPrice {
			return Order{}, ErrTotalTooLarge
		}
		total = int64(qty) * unitPrice
	}
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return Order{}, fmt.Errorf("begin create order: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(ctx, `
		INSERT INTO coins.wallets (player_uuid, player_name) VALUES ($1, $2)
		ON CONFLICT (player_uuid) DO UPDATE SET player_name = EXCLUDED.player_name`,
		requester.PlayerUUID, requester.PlayerName); err != nil {
		return Order{}, fmt.Errorf("ensure wallet: %w", err)
	}
	tag, err := tx.Exec(ctx, `
		UPDATE coins.wallets SET balance = balance - $2, updated_at = now()
		WHERE player_uuid = $1 AND balance >= $2`, requester.PlayerUUID, total)
	if err != nil {
		return Order{}, fmt.Errorf("debit escrow: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return Order{}, ErrInsufficientFunds
	}
	o, err := scanOrder(tx.QueryRow(ctx, `
		INSERT INTO shop.orders
			(id, requester_uuid, requester_name, material, item_name, qty, remaining,
			 unit_price, price_mode, escrow, status)
		VALUES ($1, $2, $3, $4, $5, $6, $6, $7, $8, $9, 'open')
		RETURNING `+orderColumns,
		"ord_"+pgxdb.ShortID(), requester.PlayerUUID, requester.PlayerName,
		material, itemName, qty, unitPrice, string(priceMode), total))
	if err != nil {
		return Order{}, fmt.Errorf("insert order: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return Order{}, fmt.Errorf("commit order: %w", err)
	}
	return o, nil
}

// CancelOrder refunds the remaining escrow to the requester.
func (r *Repo) CancelOrder(ctx context.Context, orderID, requesterUUID string) (Order, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return Order{}, fmt.Errorf("begin cancel order: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	o, err := scanOrder(tx.QueryRow(ctx, `
		SELECT `+orderColumns+` FROM shop.orders WHERE id = $1 FOR UPDATE`, orderID))
	if errors.Is(err, pgx.ErrNoRows) {
		return Order{}, errs.ErrNotFound
	}
	if err != nil {
		return Order{}, fmt.Errorf("lock order: %w", err)
	}
	if o.RequesterID != requesterUUID {
		return Order{}, ErrNotOwner
	}
	if !o.IsOpen() {
		return Order{}, ErrOrderClosed
	}
	refund := o.Escrow
	if _, err := credit(ctx, tx, o.RequesterID, o.RequesterName, refund); err != nil {
		return Order{}, err
	}
	if _, err := tx.Exec(ctx, `
		UPDATE shop.orders
		SET status = 'cancelled', remaining = 0, escrow = 0,
		    closed_at = now(), updated_at = now()
		WHERE id = $1`, o.ID); err != nil {
		return Order{}, fmt.Errorf("close order: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return Order{}, fmt.Errorf("commit cancel order: %w", err)
	}
	o.Remaining = 0
	o.Escrow = 0
	o.Status = OrderCancelled
	o.Refunded = refund
	return o, nil
}

// FulfillOrder consumes up to `amount` units the provider is holding, pays the
// provider minus tax, and records a pending claim for the requester. The item
// is delivered straight into the requester's inventory by the claim action —
// never through the virtual chest.
//
// A per-unit order accepts a partial delivery (qty = min(amount, remaining)).
// A wholesale order is one lot: it can only be fulfilled by the whole remaining
// batch in one go, otherwise the provider would be paid for a partial lot.
func (r *Repo) FulfillOrder(ctx context.Context, orderID string, provider Wallet, material, itemName, itemData string, amount int) (Fulfillment, Order, error) {
	if amount <= 0 {
		return Fulfillment{}, Order{}, ErrOrderInvalid
	}
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return Fulfillment{}, Order{}, fmt.Errorf("begin fulfill order: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	o, err := scanOrder(tx.QueryRow(ctx, `
		SELECT `+orderColumns+` FROM shop.orders WHERE id = $1 FOR UPDATE`, orderID))
	if errors.Is(err, pgx.ErrNoRows) {
		return Fulfillment{}, Order{}, errs.ErrNotFound
	}
	if err != nil {
		return Fulfillment{}, Order{}, fmt.Errorf("lock order: %w", err)
	}
	if !o.IsOpen() {
		return Fulfillment{}, Order{}, ErrOrderClosed
	}
	if o.RequesterID == provider.PlayerUUID {
		return Fulfillment{}, Order{}, ErrOwnOrder
	}
	if o.Material != material {
		return Fulfillment{}, Order{}, ErrOrderInvalid
	}
	var qty int
	if o.PriceMode == PriceWholesale {
		if amount != o.Remaining {
			return Fulfillment{}, Order{}, ErrOrderInvalid
		}
		qty = o.Remaining
	} else {
		qty = o.Remaining
		if amount < qty {
			qty = amount
		}
	}
	if qty <= 0 {
		return Fulfillment{}, Order{}, ErrOrderInvalid
	}
	var total int64
	if o.PriceMode == PriceWholesale {
		total = o.UnitPrice
	} else {
		if o.UnitPrice <= 0 || int64(qty) > math.MaxInt64/o.UnitPrice {
			return Fulfillment{}, Order{}, ErrTotalTooLarge
		}
		total = int64(qty) * o.UnitPrice
	}
	if total <= 0 || total > o.Escrow {
		return Fulfillment{}, Order{}, ErrOrderInvalid
	}

	percent, err := taxPercent(ctx, tx)
	if err != nil {
		return Fulfillment{}, Order{}, err
	}
	tax := TaxOf(total, percent)
	providerGets := total - tax
	if _, err := credit(ctx, tx, provider.PlayerUUID, provider.PlayerName, providerGets); err != nil {
		return Fulfillment{}, Order{}, err
	}

	newRemaining := o.Remaining - qty
	newEscrow := o.Escrow - total
	status := OrderOpen
	if newRemaining == 0 {
		status = OrderDone
	}
	if _, err := tx.Exec(ctx, `
		UPDATE shop.orders
		SET remaining = $2, escrow = $3, status = $4, updated_at = now(),
		    closed_at = CASE WHEN $4 = 'done' THEN now() ELSE closed_at END
		WHERE id = $1`, o.ID, newRemaining, newEscrow, status); err != nil {
		return Fulfillment{}, Order{}, fmt.Errorf("update order: %w", err)
	}

	if itemName == "" {
		itemName = o.ItemName
	}
	f := Fulfillment{
		ID:           "of_" + pgxdb.ShortID(),
		OrderID:      o.ID,
		ProviderID:   provider.PlayerUUID,
		ProviderName: provider.PlayerName,
		Material:     o.Material,
		ItemName:     itemName,
		Qty:          qty,
		UnitPrice:    o.UnitPrice,
		PriceMode:    o.PriceMode,
		Total:        total,
		Tax:          tax,
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO shop.order_fulfillments
			(id, order_id, provider_uuid, provider_name, material, item_name,
			 item_data, qty, unit_price, price_mode, total, tax)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)`,
		f.ID, f.OrderID, f.ProviderID, f.ProviderName, f.Material, f.ItemName,
		itemData, f.Qty, f.UnitPrice, string(f.PriceMode), f.Total, f.Tax); err != nil {
		return Fulfillment{}, Order{}, fmt.Errorf("insert fulfillment: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return Fulfillment{}, Order{}, fmt.Errorf("commit fulfillment: %w", err)
	}
	o.Remaining = newRemaining
	o.Escrow = newEscrow
	o.Status = status
	return f, o, nil
}

// TrimOrderFulfillment corrects a fulfillment to `taken` units and reverses the
// missing part across escrow, provider payment and requester custody.
func (r *Repo) TrimOrderFulfillment(ctx context.Context, fulfillmentID, callerUUID string, taken int) (Fulfillment, error) {
	if taken < 0 {
		return Fulfillment{}, ErrOrderInvalid
	}
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return Fulfillment{}, fmt.Errorf("begin trim fulfillment: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var (
		f       Fulfillment
		mode    string
		trimmed bool
		claimed bool
	)
	err = tx.QueryRow(ctx, `
		SELECT id, order_id, provider_uuid, provider_name, material, item_name,
		       qty, unit_price, price_mode, total, tax,
		       trimmed_at IS NOT NULL, claimed_at IS NOT NULL
		FROM shop.order_fulfillments WHERE id = $1 FOR UPDATE`, fulfillmentID).
		Scan(&f.ID, &f.OrderID, &f.ProviderID, &f.ProviderName, &f.Material,
			&f.ItemName, &f.Qty, &f.UnitPrice, &mode, &f.Total, &f.Tax, &trimmed, &claimed)
	if errors.Is(err, pgx.ErrNoRows) {
		return Fulfillment{}, ErrFulfillmentMissing
	}
	if err != nil {
		return Fulfillment{}, fmt.Errorf("lock fulfillment: %w", err)
	}
	f.PriceMode = modeOf(mode)
	if f.ProviderID != callerUUID {
		return Fulfillment{}, ErrNotOwner
	}
	if taken > f.Qty {
		return Fulfillment{}, ErrTooManyTaken
	}
	// A wholesale fulfillment is one lot: it can be reversed whole (taken 0) or
	// kept whole, never shrunk to a partial lot. A partial trim would charge a
	// fraction of a lot price that was never agreed.
	if f.PriceMode == PriceWholesale && taken != 0 && taken != f.Qty {
		return Fulfillment{}, ErrOrderInvalid
	}
	if trimmed {
		return f, nil
	}
	if claimed && taken < f.Qty {
		return Fulfillment{}, ErrOrderClaimed
	}
	if taken == f.Qty {
		if _, err := tx.Exec(ctx, `
			UPDATE shop.order_fulfillments
			SET trimmed_at = COALESCE(trimmed_at, now())
			WHERE id = $1`, f.ID); err != nil {
			return Fulfillment{}, fmt.Errorf("mark trimmed fulfillment: %w", err)
		}
		if err := tx.Commit(ctx); err != nil {
			return Fulfillment{}, fmt.Errorf("commit trim: %w", err)
		}
		return f, nil
	}
	missing := f.Qty - taken

	o, err := scanOrder(tx.QueryRow(ctx, `
		SELECT `+orderColumns+` FROM shop.orders WHERE id = $1 FOR UPDATE`, f.OrderID))
	if err != nil {
		return Fulfillment{}, fmt.Errorf("lock order of fulfillment: %w", err)
	}

	var (
		realTotal int64
		refund    int64
	)
	if f.PriceMode == PriceWholesale {
		// taken must be 0 here (partial and full cases already returned above).
		realTotal = 0
		refund = f.Total
	} else {
		realTotal = f.PriceFor(taken)
		refund = f.PriceFor(missing)
	}
	percent, err := taxPercent(ctx, tx)
	if err != nil {
		return Fulfillment{}, err
	}
	realTax := TaxOf(realTotal, percent)
	oldProvider := f.Total - f.Tax
	newProvider := realTotal - realTax
	overpaid := oldProvider - newProvider
	if overpaid > 0 {
		tag, err := tx.Exec(ctx, `
			UPDATE coins.wallets SET balance = balance - $2, updated_at = now()
			WHERE player_uuid = $1 AND balance >= $2`, f.ProviderID, overpaid)
		if err != nil {
			return Fulfillment{}, fmt.Errorf("debit provider on trim: %w", err)
		}
		if tag.RowsAffected() == 0 {
			return Fulfillment{}, ErrInsufficientFunds
		}
	}

	// The missing part goes back into the order's escrow so it can be fulfilled
	// later, or refunded on cancel.
	newRemaining := o.Remaining + missing
	if newRemaining > o.Qty {
		return Fulfillment{}, ErrOrderInvalid
	}
	if _, err := tx.Exec(ctx, `
		UPDATE shop.orders
		SET remaining = $2, escrow = escrow + $3, status = 'open',
		    closed_at = NULL, updated_at = now()
		WHERE id = $1`, o.ID, newRemaining, refund); err != nil {
		return Fulfillment{}, fmt.Errorf("reopen order on trim: %w", err)
	}

	// The pending claim reads qty from this row, so shrinking the fulfillment
	// also shrinks the claim. No virtual-chest rows exist to remove any more.
	f.Qty = taken
	f.Total = realTotal
	f.Tax = realTax
	if _, err := tx.Exec(ctx, `
		UPDATE shop.order_fulfillments
		SET qty = $2, total = $3, tax = $4, trimmed_at = now()
		WHERE id = $1`, f.ID, f.Qty, f.Total, f.Tax); err != nil {
		return Fulfillment{}, fmt.Errorf("update fulfillment: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return Fulfillment{}, fmt.Errorf("commit trim: %w", err)
	}
	return f, nil
}

// ListOrderClaims returns the requester's pending deliveries, oldest first.
func (r *Repo) ListOrderClaims(ctx context.Context, requesterUUID string) ([]OrderClaim, error) {
	rows, err := r.db.Query(ctx, `
		SELECT f.id, f.order_id, o.requester_uuid, o.requester_name,
		       f.provider_name, f.material, f.item_name, f.item_data, f.qty,
		       f.price_mode, f.created_at
		FROM shop.order_fulfillments f
		JOIN shop.orders o ON o.id = f.order_id
		WHERE o.requester_uuid = $1 AND f.claimed_at IS NULL AND f.qty > 0
		ORDER BY f.created_at ASC, f.id ASC`, requesterUUID)
	if err != nil {
		return nil, fmt.Errorf("list order claims: %w", err)
	}
	defer rows.Close()
	out := []OrderClaim{}
	for rows.Next() {
		var c OrderClaim
		var mode string
		if err := rows.Scan(&c.ID, &c.OrderID, &c.RequesterID, &c.RequesterName,
			&c.ProviderName, &c.Material, &c.ItemName, &c.ItemData, &c.Qty,
			&mode, &c.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan order claim: %w", err)
		}
		c.PriceMode = modeOf(mode)
		out = append(out, c)
	}
	return out, rows.Err()
}

// ClaimOrder marks one pending delivery as redeemed and returns its payload.
// The plugin delivers it straight into the requester's inventory and calls
// RestoreOrderClaim if it does not fit.
func (r *Repo) ClaimOrder(ctx context.Context, fulfillmentID, requesterUUID string) (OrderClaim, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return OrderClaim{}, fmt.Errorf("begin claim order: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var c OrderClaim
	var mode string
	var claimed bool
	err = tx.QueryRow(ctx, `
		SELECT f.id, f.order_id, o.requester_uuid, o.requester_name,
		       f.provider_name, f.material, f.item_name, f.item_data, f.qty,
		       f.price_mode, f.created_at, f.claimed_at IS NOT NULL
		FROM shop.order_fulfillments f
		JOIN shop.orders o ON o.id = f.order_id
		WHERE f.id = $1
		FOR UPDATE OF f`, fulfillmentID).
		Scan(&c.ID, &c.OrderID, &c.RequesterID, &c.RequesterName,
			&c.ProviderName, &c.Material, &c.ItemName, &c.ItemData, &c.Qty,
			&mode, &c.CreatedAt, &claimed)
	if errors.Is(err, pgx.ErrNoRows) {
		return OrderClaim{}, ErrFulfillmentMissing
	}
	if err != nil {
		return OrderClaim{}, fmt.Errorf("lock claim: %w", err)
	}
	c.PriceMode = modeOf(mode)
	if c.RequesterID != requesterUUID {
		return OrderClaim{}, ErrNotOwner
	}
	if claimed || c.Qty <= 0 {
		return OrderClaim{}, ErrOrderClaimed
	}
	if _, err := tx.Exec(ctx, `
		UPDATE shop.order_fulfillments SET claimed_at = now() WHERE id = $1`, c.ID); err != nil {
		return OrderClaim{}, fmt.Errorf("mark claim redeemed: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return OrderClaim{}, fmt.Errorf("commit claim order: %w", err)
	}
	return c, nil
}

// RestoreOrderClaim puts a redeemed claim back into the pending list. It is
// idempotent: a retried restore does nothing.
func (r *Repo) RestoreOrderClaim(ctx context.Context, fulfillmentID, requesterUUID string) error {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin restore claim: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var requesterID string
	var claimed bool
	err = tx.QueryRow(ctx, `
		SELECT o.requester_uuid, f.claimed_at IS NOT NULL
		FROM shop.order_fulfillments f
		JOIN shop.orders o ON o.id = f.order_id
		WHERE f.id = $1
		FOR UPDATE OF f`, fulfillmentID).Scan(&requesterID, &claimed)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrFulfillmentMissing
	}
	if err != nil {
		return fmt.Errorf("lock claim to restore: %w", err)
	}
	if requesterID != requesterUUID {
		return ErrNotOwner
	}
	if !claimed {
		return nil
	}
	if _, err := tx.Exec(ctx, `
		UPDATE shop.order_fulfillments SET claimed_at = NULL WHERE id = $1`, fulfillmentID); err != nil {
		return fmt.Errorf("restore claim: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit restore claim: %w", err)
	}
	return nil
}
