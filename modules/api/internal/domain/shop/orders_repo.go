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
	ErrOrderCustodyFull   = errors.New("requester chest is full")
	ErrOrderInvalid       = errors.New("invalid order")
	ErrFulfillmentMissing = errors.New("order fulfillment not found")
	ErrTooManyTaken       = errors.New("reported more units than fulfilled")
)

const orderColumns = `id, requester_uuid, requester_name, material, item_name, qty,
                      remaining, unit_price, escrow, status, created_at`

func scanOrder(row pgx.Row) (Order, error) {
	var o Order
	err := row.Scan(&o.ID, &o.RequesterID, &o.RequesterName, &o.Material,
		&o.ItemName, &o.Qty, &o.Remaining, &o.UnitPrice, &o.Escrow,
		&o.Status, &o.CreatedAt)
	return o, err
}

// Order reads one order by id.
func (r *Repo) Order(ctx context.Context, id string) (Order, error) {
	o, err := scanOrder(r.db.QueryRow(ctx,
		`SELECT `+orderColumns+` FROM shop_orders WHERE id = $1`, id))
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
		FROM shop_orders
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
func (r *Repo) CreateOrder(ctx context.Context, requester Wallet, material, itemName string, qty int, unitPrice int64) (Order, error) {
	if qty <= 0 || qty > MaxStack || unitPrice <= 0 || unitPrice > MaxUnitPrice {
		return Order{}, ErrOrderInvalid
	}
	if int64(qty) > math.MaxInt64/unitPrice {
		return Order{}, ErrTotalTooLarge
	}
	total := int64(qty) * unitPrice
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return Order{}, fmt.Errorf("begin create order: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(ctx, `
		INSERT INTO wallets (player_uuid, player_name) VALUES ($1, $2)
		ON CONFLICT (player_uuid) DO UPDATE SET player_name = EXCLUDED.player_name`,
		requester.PlayerUUID, requester.PlayerName); err != nil {
		return Order{}, fmt.Errorf("ensure wallet: %w", err)
	}
	tag, err := tx.Exec(ctx, `
		UPDATE wallets SET balance = balance - $2, updated_at = now()
		WHERE player_uuid = $1 AND balance >= $2`, requester.PlayerUUID, total)
	if err != nil {
		return Order{}, fmt.Errorf("debit escrow: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return Order{}, ErrInsufficientFunds
	}
	o, err := scanOrder(tx.QueryRow(ctx, `
		INSERT INTO shop_orders
			(id, requester_uuid, requester_name, material, item_name, qty, remaining,
			 unit_price, escrow, status)
		VALUES ($1, $2, $3, $4, $5, $6, $6, $7, $8, 'open')
		RETURNING `+orderColumns,
		"ord_"+pgxdb.ShortID(), requester.PlayerUUID, requester.PlayerName,
		material, itemName, qty, unitPrice, total))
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
		SELECT `+orderColumns+` FROM shop_orders WHERE id = $1 FOR UPDATE`, orderID))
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
		UPDATE shop_orders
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
// provider minus tax, and places the item into the requester's virtual chest.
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
		SELECT `+orderColumns+` FROM shop_orders WHERE id = $1 FOR UPDATE`, orderID))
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
	qty := o.Remaining
	if amount < qty {
		qty = amount
	}
	if qty <= 0 || int64(qty) > math.MaxInt64/o.UnitPrice {
		return Fulfillment{}, Order{}, ErrTotalTooLarge
	}
	total := int64(qty) * o.UnitPrice

	// Reserve enough slots in the requester's virtual chest before charging or
	// crediting anything: if the item cannot be delivered, nothing moves.
	slots, err := freeStorageSlots(ctx, tx, o.RequesterID, (qty+63)/64)
	if err != nil {
		return Fulfillment{}, Order{}, err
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
		UPDATE shop_orders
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
		Total:        total,
		Tax:          tax,
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO shop_order_fulfillments
			(id, order_id, provider_uuid, provider_name, material, item_name,
			 item_data, qty, unit_price, total, tax)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)`,
		f.ID, f.OrderID, f.ProviderID, f.ProviderName, f.Material, f.ItemName,
		itemData, f.Qty, f.UnitPrice, f.Total, f.Tax); err != nil {
		return Fulfillment{}, Order{}, fmt.Errorf("insert fulfillment: %w", err)
	}

	// Place the delivered item into the requester's virtual chest in chunks of a
	// normal stack. `source_fulfillment_id` ties the rows to this fulfillment so
	// a trim can take back exactly what was added here.
	left := qty
	for i := 0; left > 0; i++ {
		chunk := left
		if chunk > 64 {
			chunk = 64
		}
		if i >= len(slots) {
			return Fulfillment{}, Order{}, ErrOrderCustodyFull
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO storage_slots
				(id, player_uuid, player_name, slot, material, item_name, item_data,
				 qty, source_fulfillment_id)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)`,
			"stor_"+pgxdb.ShortID(), o.RequesterID, o.RequesterName, slots[i],
			o.Material, itemName, itemData, chunk, f.ID); err != nil {
			return Fulfillment{}, Order{}, fmt.Errorf("deliver order item: %w", err)
		}
		left -= chunk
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
		trimmed bool
	)
	err = tx.QueryRow(ctx, `
		SELECT id, order_id, provider_uuid, provider_name, material, item_name,
		       qty, unit_price, total, tax, trimmed_at IS NOT NULL
		FROM shop_order_fulfillments WHERE id = $1 FOR UPDATE`, fulfillmentID).
		Scan(&f.ID, &f.OrderID, &f.ProviderID, &f.ProviderName, &f.Material,
			&f.ItemName, &f.Qty, &f.UnitPrice, &f.Total, &f.Tax, &trimmed)
	if errors.Is(err, pgx.ErrNoRows) {
		return Fulfillment{}, ErrFulfillmentMissing
	}
	if err != nil {
		return Fulfillment{}, fmt.Errorf("lock fulfillment: %w", err)
	}
	if f.ProviderID != callerUUID {
		return Fulfillment{}, ErrNotOwner
	}
	if taken > f.Qty {
		return Fulfillment{}, ErrTooManyTaken
	}
	if trimmed {
		return f, nil
	}
	if taken == f.Qty {
		if _, err := tx.Exec(ctx, `
			UPDATE shop_order_fulfillments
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
		SELECT `+orderColumns+` FROM shop_orders WHERE id = $1 FOR UPDATE`, f.OrderID))
	if err != nil {
		return Fulfillment{}, fmt.Errorf("lock order of fulfillment: %w", err)
	}

	realTotal := int64(taken) * f.UnitPrice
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
			UPDATE wallets SET balance = balance - $2, updated_at = now()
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
	refund := int64(missing) * f.UnitPrice
	newRemaining := o.Remaining + missing
	if newRemaining > o.Qty {
		return Fulfillment{}, ErrOrderInvalid
	}
	if _, err := tx.Exec(ctx, `
		UPDATE shop_orders
		SET remaining = $2, escrow = escrow + $3, status = 'open',
		    closed_at = NULL, updated_at = now()
		WHERE id = $1`, o.ID, newRemaining, refund); err != nil {
		return Fulfillment{}, fmt.Errorf("reopen order on trim: %w", err)
	}

	// Take back the missing units from the requester's custody rows created by
	// this fulfillment.
	remain := missing
	rows, err := tx.Query(ctx, `
		SELECT id, qty FROM storage_slots
		WHERE source_fulfillment_id = $1 AND removed_at IS NULL
		ORDER BY created_at DESC, slot DESC FOR UPDATE`, f.ID)
	if err != nil {
		return Fulfillment{}, fmt.Errorf("read delivered rows: %w", err)
	}
	type slotRow struct {
		id  string
		qty int
	}
	var delivered []slotRow
	for rows.Next() {
		var s slotRow
		if err := rows.Scan(&s.id, &s.qty); err != nil {
			rows.Close()
			return Fulfillment{}, fmt.Errorf("scan delivered row: %w", err)
		}
		delivered = append(delivered, s)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return Fulfillment{}, err
	}
	for _, s := range delivered {
		if remain == 0 {
			break
		}
		take := s.qty
		if take > remain {
			take = remain
		}
		if take == s.qty {
			if _, err := tx.Exec(ctx,
				`UPDATE storage_slots SET removed_at = now() WHERE id = $1`, s.id); err != nil {
				return Fulfillment{}, fmt.Errorf("remove delivered row: %w", err)
			}
		} else {
			if _, err := tx.Exec(ctx,
				`UPDATE storage_slots SET qty = qty - $2 WHERE id = $1`, s.id, take); err != nil {
				return Fulfillment{}, fmt.Errorf("shrink delivered row: %w", err)
			}
		}
		remain -= take
	}

	f.Qty = taken
	f.Total = realTotal
	f.Tax = realTax
	if _, err := tx.Exec(ctx, `
		UPDATE shop_order_fulfillments
		SET qty = $2, total = $3, tax = $4, trimmed_at = now()
		WHERE id = $1`, f.ID, f.Qty, f.Total, f.Tax); err != nil {
		return Fulfillment{}, fmt.Errorf("update fulfillment: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return Fulfillment{}, fmt.Errorf("commit trim: %w", err)
	}
	return f, nil
}

// freeStorageSlots returns at least `need` free slot numbers for one player,
// locking the live rows so concurrent deliveries queue instead of colliding.
func freeStorageSlots(ctx context.Context, tx pgx.Tx, playerUUID string, need int) ([]int, error) {
	if need <= 0 {
		return nil, nil
	}
	rows, err := tx.Query(ctx, `
		SELECT slot FROM storage_slots
		WHERE player_uuid = $1 AND removed_at IS NULL FOR UPDATE`, playerUUID)
	if err != nil {
		return nil, fmt.Errorf("read occupied slots: %w", err)
	}
	taken := map[int]bool{}
	for rows.Next() {
		var slot int
		if err := rows.Scan(&slot); err != nil {
			rows.Close()
			return nil, fmt.Errorf("scan slot: %w", err)
		}
		taken[slot] = true
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	free := make([]int, 0, need)
	for slot := 0; slot < 36 && len(free) < need; slot++ {
		if !taken[slot] {
			free = append(free, slot)
		}
	}
	if len(free) < need {
		return nil, ErrOrderCustodyFull
	}
	return free, nil
}
