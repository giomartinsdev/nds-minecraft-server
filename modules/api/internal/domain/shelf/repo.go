package shelf

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/domain/shop"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/shared/errs"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/shared/pgxdb"
)

// Business refusals.
var (
	// ErrBenchFull means there is no free position on the bench.
	ErrBenchFull = errors.New("bench is full")
	// ErrNotOwner means the caller is not the bench row's owner.
	ErrNotOwner = errors.New("not the owner")
	// ErrNoPrice means the row was never priced, so it cannot become a listing.
	ErrNoPrice = errors.New("no price set")
	// ErrTooManyUnits means the plugin reported more units than the row holds.
	ErrTooManyUnits = errors.New("too many units")
)

// DB is what the repository needs.
type DB interface {
	pgxdb.Querier
	Begin(ctx context.Context) (pgx.Tx, error)
}

// Repo is the Postgres persistence for the bench.
type Repo struct {
	db  DB
	now func() time.Time
}

// NewRepo returns the repository. `now` is injectable so a test can assert the
// event timestamp.
func NewRepo(db DB, now func() time.Time) *Repo {
	if now == nil {
		now = time.Now
	}
	return &Repo{db: db, now: now}
}

// Now is the clock the module stamps events with.
func (r *Repo) Now() time.Time { return r.now() }

// Entry is one item waiting for a price.
type Entry struct {
	ID         string
	SellerID   string
	SellerName string
	Material   string
	ItemName   string
	// ItemData is the opaque payload of ONE unit. The API never parses it.
	ItemData string
	Qty      int
	// UnitPrice is nil while the item is on the bench and not for sale.
	UnitPrice *int64
	// PriceMode says how to read UnitPrice: per unit or for the whole row.
	PriceMode shop.PricingMode
	// Slot is the native chest position (0-35). NULL for rows that pre-date
	// native sync; assigned on first sync.
	Slot *int
}

// Total is the price of the whole row, saturated at math.MaxInt64. Display only.
func (e Entry) Total() int64 {
	if e.UnitPrice == nil {
		return 0
	}
	if e.PriceMode == shop.PriceWholesale {
		return *e.UnitPrice
	}
	if *e.UnitPrice > 0 && int64(e.Qty) > math.MaxInt64 / *e.UnitPrice {
		return math.MaxInt64
	}
	return int64(e.Qty) * *e.UnitPrice
}

const entryColumns = `id, seller_uuid, seller_name, material, item_name, item_data, qty,
                      unit_price, price_mode, slot`

func scanEntry(row pgx.Row) (Entry, error) {
	var (
		e    Entry
		mode string
	)
	err := row.Scan(&e.ID, &e.SellerID, &e.SellerName, &e.Material, &e.ItemName,
		&e.ItemData, &e.Qty, &e.UnitPrice, &mode, &e.Slot)
	e.PriceMode = shop.PricingMode(mode)
	if e.PriceMode != shop.PriceWholesale {
		e.PriceMode = shop.PriceUnit
	}
	return e, err
}

// List returns the live rows of one owner, oldest first — the order a player
// expects: what they put up first is on top. Only the owner's rows: the
// `seller_uuid` is a WHERE clause, so another player's bench cannot be read.
func (r *Repo) List(ctx context.Context, sellerUUID string) ([]Entry, error) {
	rows, err := r.db.Query(ctx, `
		SELECT `+entryColumns+`
		FROM shop.shelf_items
		WHERE seller_uuid = $1 AND removed_at IS NULL
		ORDER BY slot ASC NULLS LAST, created_at ASC, id ASC`, sellerUUID)
	if err != nil {
		return nil, fmt.Errorf("list bench of %q: %w", sellerUUID, err)
	}
	defer rows.Close()

	out := []Entry{}
	for rows.Next() {
		entry, err := scanEntry(rows)
		if err != nil {
			return nil, fmt.Errorf("read bench row: %w", err)
		}
		out = append(out, entry)
	}
	return out, rows.Err()
}

// Entry reads one live row, checking the owner before returning anything.
func (r *Repo) Entry(ctx context.Context, id, ownerUUID string) (Entry, error) {
	owner, err := r.owner(ctx, id)
	if err != nil {
		return Entry{}, err
	}
	if owner != ownerUUID {
		return Entry{}, ErrNotOwner
	}
	entry, err := scanEntry(r.db.QueryRow(ctx, `
		SELECT `+entryColumns+` FROM shop.shelf_items
		WHERE id = $1 AND removed_at IS NULL`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return Entry{}, errs.ErrNotFound
	}
	if err != nil {
		return Entry{}, fmt.Errorf("read bench row %q: %w", id, err)
	}
	return entry, nil
}

// Add stores one stack on the bench, with no price.
func (r *Repo) Add(ctx context.Context, entry Entry) (Entry, error) {
	stored, err := r.AddMany(ctx, []Entry{entry})
	if err != nil {
		return Entry{}, err
	}
	return stored[0], nil
}

// AddMany stores a batch of stacks on the bench in ONE transaction, with no
// price. It assigns the lowest free slots, refuses the whole batch when the
// bench cannot hold every row, and leaves nothing behind on any failure — the
// selling chest keeps its items open when the API refuses.
func (r *Repo) AddMany(ctx context.Context, entries []Entry) ([]Entry, error) {
	if len(entries) == 0 {
		return []Entry{}, nil
	}
	sellerUUID := entries[0].SellerID
	if sellerUUID == "" {
		return nil, fmt.Errorf("bench add: empty seller uuid")
	}
	for _, entry := range entries {
		if entry.SellerID != sellerUUID {
			return nil, fmt.Errorf("bench add: mixed sellers %q and %q", sellerUUID, entry.SellerID)
		}
		if entry.Qty <= 0 || entry.Qty > MaxStack {
			return nil, fmt.Errorf("bench add of %q: qty %d out of range", entry.SellerID, entry.Qty)
		}
	}

	tx, err := r.db.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("begin bench add: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// Lock the seller's shelf state so two deposits/native syncs cannot pick
	// the same free slot or overshoot the 36-slot limit concurrently.
	if err := lockShelfState(ctx, tx, sellerUUID); err != nil {
		return nil, err
	}

	var used int
	if err := tx.QueryRow(ctx, `
		SELECT count(*) FROM shop.shelf_items
		WHERE seller_uuid = $1 AND removed_at IS NULL`, sellerUUID).Scan(&used); err != nil {
		return nil, fmt.Errorf("count bench of %q: %w", sellerUUID, err)
	}
	if used+len(entries) > Slots {
		return nil, ErrBenchFull
	}

	// The native shelf is a chest: every row needs a POSITION, not just an id.
	// The lowest free slots keep what the player sees in the menu and in the
	// chest consistent.
	taken := map[int]bool{}
	trows, err := tx.Query(ctx, `
		SELECT slot FROM shop.shelf_items
		WHERE seller_uuid = $1 AND removed_at IS NULL AND slot IS NOT NULL`,
		sellerUUID)
	if err != nil {
		return nil, fmt.Errorf("read taken slots: %w", err)
	}
	for trows.Next() {
		var slot int
		if err := trows.Scan(&slot); err != nil {
			trows.Close()
			return nil, fmt.Errorf("scan taken slot: %w", err)
		}
		taken[slot] = true
	}
	trows.Close()
	if err := trows.Err(); err != nil {
		return nil, fmt.Errorf("read taken slots: %w", err)
	}
	free := make([]int, 0, Slots-len(taken))
	for i := 0; i < Slots; i++ {
		if !taken[i] {
			free = append(free, i)
		}
	}
	if len(free) < len(entries) {
		return nil, ErrBenchFull
	}

	stored := make([]Entry, 0, len(entries))
	for i, entry := range entries {
		if entry.ID == "" {
			entry.ID = "shelf_" + pgxdb.ShortID()
		}
		row, err := scanEntry(tx.QueryRow(ctx, `
			INSERT INTO shop.shelf_items
				(id, seller_uuid, seller_name, material, item_name, item_data, qty, slot)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
			RETURNING `+entryColumns,
			entry.ID, entry.SellerID, entry.SellerName, entry.Material,
			entry.ItemName, entry.ItemData, entry.Qty, free[i]))
		if err != nil {
			return nil, fmt.Errorf("insert bench row: %w", err)
		}
		stored = append(stored, row)
	}
	if err := bumpVersion(ctx, tx, sellerUUID); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit bench add: %w", err)
	}
	return stored, nil
}

// lockShelfState creates/locks the seller's version row for the current
// transaction. Every write that allocates slots or changes rows takes it, so
// the unique live-slot index cannot race two transactions into the same slot.
func lockShelfState(ctx context.Context, tx pgx.Tx, sellerUUID string) error {
	_, err := tx.Exec(ctx, `
		INSERT INTO shop.shelf_state (seller_uuid, version, updated_at)
		VALUES ($1, 1, now())
		ON CONFLICT (seller_uuid) DO UPDATE
			SET updated_at = shop.shelf_state.updated_at`, sellerUUID)
	if err != nil {
		return fmt.Errorf("lock shelf state %q: %w", sellerUUID, err)
	}
	return nil
}

// SetPrice stores the price of one row, with the mode it was typed in.
//
// The mode is part of the same write on purpose: choosing "atacado" and then
// saving a price must not be two statements that can half-fail, or a row could
// end up wholesale-priced in the unit mode.
func (r *Repo) SetPrice(ctx context.Context, id, ownerUUID string, price int64, mode shop.PricingMode) (Entry, error) {
	if price <= 0 || price > shop.MaxUnitPrice {
		return Entry{}, fmt.Errorf("price %d out of range", price)
	}
	if mode != shop.PriceWholesale {
		mode = shop.PriceUnit
	}
	owner, err := r.owner(ctx, id)
	if err != nil {
		return Entry{}, err
	}
	if owner != ownerUUID {
		return Entry{}, ErrNotOwner
	}
	entry, err := scanEntry(r.db.QueryRow(ctx, `
		UPDATE shop.shelf_items SET unit_price = $2, price_mode = $3, updated_at = now()
		WHERE id = $1 AND removed_at IS NULL
		RETURNING `+entryColumns, id, price, string(mode)))
	if errors.Is(err, pgx.ErrNoRows) {
		return Entry{}, errs.ErrNotFound
	}
	if err != nil {
		return Entry{}, fmt.Errorf("set price of bench row %q: %w", id, err)
	}
	tx2, err := r.db.Begin(ctx)
	if err != nil {
		return Entry{}, fmt.Errorf("begin price bump: %w", err)
	}
	defer func() { _ = tx2.Rollback(ctx) }()
	if err := bumpVersion(ctx, tx2, entry.SellerID); err != nil {
		return Entry{}, err
	}
	if err := tx2.Commit(ctx); err != nil {
		return Entry{}, fmt.Errorf("commit price bump: %w", err)
	}
	return entry, nil
}

// Announce turns a priced row into a listing.
//
// It is ONE transaction: the listing is inserted and the bench row is marked
// removed together. If either fails, nothing changed — the item is still on the
// bench, which is the only state from which the player can retry.
//
// `ON CONFLICT (id)` is not needed: the listing id is fresh, and the bench row is
// the idempotency guard — a second announce finds it removed and is refused.
//
// The seller's profession plays no part any more: the listing carries the item
// and the price, and the whole price goes to the seller. The column that stored
// it (`seller_profession`) is left unwritten.
func (r *Repo) Announce(ctx context.Context, id, ownerUUID string) (shop.Listing, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return shop.Listing{}, fmt.Errorf("begin announce: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	entry, err := scanEntry(tx.QueryRow(ctx, `
		SELECT `+entryColumns+` FROM shop.shelf_items
		WHERE id = $1 AND removed_at IS NULL
		FOR UPDATE`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return shop.Listing{}, errs.ErrNotFound
	}
	if err != nil {
		return shop.Listing{}, fmt.Errorf("lock bench row %q: %w", id, err)
	}
	if entry.SellerID != ownerUUID {
		return shop.Listing{}, ErrNotOwner
	}
	if entry.UnitPrice == nil {
		return shop.Listing{}, ErrNoPrice
	}

	listing := shop.Listing{
		ID:        "list_" + pgxdb.ShortID(),
		SellerID:  entry.SellerID,
		Seller:    entry.SellerName,
		Material:  entry.Material,
		ItemName:  entry.ItemName,
		ItemData:  entry.ItemData,
		Qty:       entry.Qty,
		UnitPrice: *entry.UnitPrice,
		PriceMode: entry.PriceMode,
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO shop.listings
			(id, seller_uuid, seller_name, material, item_name, item_data, qty, unit_price,
			 price_mode)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)`,
		listing.ID, listing.SellerID, listing.Seller, listing.Material,
		listing.ItemName, listing.ItemData, listing.Qty, listing.UnitPrice,
		string(listing.PriceMode)); err != nil {
		return shop.Listing{}, fmt.Errorf("insert listing from bench: %w", err)
	}
	if _, err := tx.Exec(ctx,
		`UPDATE shop.shelf_items SET removed_at = now(), updated_at = now() WHERE id = $1`,
		entry.ID); err != nil {
		return shop.Listing{}, fmt.Errorf("mark bench row %q sold: %w", entry.ID, err)
	}
	if err := bumpVersion(ctx, tx, entry.SellerID); err != nil {
		return shop.Listing{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return shop.Listing{}, fmt.Errorf("commit announce: %w", err)
	}
	return listing, nil
}

// Remove takes one row off the bench and returns it.
//
// The row is MARKED, not deleted: the delivery happens in the plugin, and a
// failed delivery must be able to put the item back. Locked FOR UPDATE so two
// clicks on the same row cannot both hand the item out.
func (r *Repo) Remove(ctx context.Context, id, ownerUUID string) (Entry, error) {
	owner, err := r.owner(ctx, id)
	if err != nil {
		return Entry{}, err
	}
	if owner != ownerUUID {
		return Entry{}, ErrNotOwner
	}

	entry, err := scanEntry(r.db.QueryRow(ctx, `
		UPDATE shop.shelf_items SET removed_at = now(), updated_at = now()
		WHERE id = $1 AND removed_at IS NULL
		RETURNING `+entryColumns, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return Entry{}, errs.ErrNotFound
	}
	if err != nil {
		return Entry{}, fmt.Errorf("remove bench row %q: %w", id, err)
	}
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return Entry{}, fmt.Errorf("begin withdraw bump: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := bumpVersion(ctx, tx, entry.SellerID); err != nil {
		return Entry{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Entry{}, fmt.Errorf("commit withdraw bump: %w", err)
	}
	return entry, nil
}

// Restore puts a withdrawn row back on the bench. It is the compensation of a
// withdrawal whose delivery failed, and it is idempotent: a row that is already
// live is already in the state the caller wants.
//
// `ownerUUID` is REQUIRED, and an empty one is refused: a withdrawn row is one
// whose item is already in the player's hand, so restoring it would put an item
// back on the bench that nobody has in custody.
func (r *Repo) Restore(ctx context.Context, id, ownerUUID string) (Entry, error) {
	if ownerUUID == "" {
		return Entry{}, ErrNotOwner
	}
	owner, err := r.owner(ctx, id)
	if err != nil {
		return Entry{}, err
	}
	if owner != ownerUUID {
		return Entry{}, ErrNotOwner
	}

	entry, err := scanEntry(r.db.QueryRow(ctx, `
		UPDATE shop.shelf_items SET removed_at = NULL, updated_at = now()
		WHERE id = $1 AND removed_at IS NOT NULL
		RETURNING `+entryColumns, id))
	if errors.Is(err, pgx.ErrNoRows) {
		// Already live: the idempotent success.
		live, readErr := scanEntry(r.db.QueryRow(ctx,
			`SELECT `+entryColumns+` FROM shop.shelf_items WHERE id = $1`, id))
		if readErr != nil {
			return Entry{}, fmt.Errorf("read bench row %q: %w", id, readErr)
		}
		return live, nil
	}
	if err != nil {
		return Entry{}, fmt.Errorf("restore bench row %q: %w", id, err)
	}
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return Entry{}, fmt.Errorf("begin restore bump: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := bumpVersion(ctx, tx, entry.SellerID); err != nil {
		return Entry{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Entry{}, fmt.Errorf("commit restore bump: %w", err)
	}
	return entry, nil
}

// ErrVersionConflict is returned when a sync request has a stale version.
var ErrVersionConflict = errors.New("versão desatualizada")

// bumpVersion advances the shelf version INSIDE an existing transaction. Every
// change that is not the native sync itself (add, price, announce, withdraw)
// bumps it, so a chest session opened BEFORE the change cannot save a stale
// snapshot over it on close — the save answers 409 and the chest locks instead
// of duplicating the item.
func bumpVersion(ctx context.Context, tx pgx.Tx, sellerUUID string) error {
	_, err := tx.Exec(ctx, `
		INSERT INTO shop.shelf_state (seller_uuid, version, updated_at)
		VALUES ($1, 2, now())
		ON CONFLICT (seller_uuid) DO UPDATE
			SET version = shop.shelf_state.version + 1, updated_at = now()`, sellerUUID)
	if err != nil {
		return fmt.Errorf("bump shelf version: %w", err)
	}
	return nil
}

// NativeSyncSlot represents one item slot submitted for atomic sync.
type NativeSyncSlot struct {
	Slot     int    `json:"slot"`
	Material string `json:"material"`
	Name     string `json:"name"`
	Data     string `json:"data"`
	Qty      int    `json:"qty"`
}

// NativeSyncRequest is the batch sync payload from the plugin.
type NativeSyncRequest struct {
	SellerUUID string           `json:"seller_uuid"`
	SellerName string           `json:"seller_name"`
	Version    int64            `json:"version"`
	Slots      []NativeSyncSlot `json:"slots"`
}

// GetVersion returns the current version for a seller.
func (r *Repo) GetVersion(ctx context.Context, sellerUUID string) (int64, error) {
	var v int64
	err := r.db.QueryRow(ctx,
		`SELECT version FROM shop.shelf_state WHERE seller_uuid = $1`, sellerUUID).Scan(&v)
	if errors.Is(err, pgx.ErrNoRows) {
		return 1, nil
	}
	return v, err
}

// SyncNative synchronizes native shelf slots atomically and advances the version.
//
// Price preservation: when a slot's material matches the previous live row in
// the same slot, the existing unit_price is copied to the new row. This lets
// the player rearrange items without losing prices. If the material differs the
// price is cleared (nil), so a replaced item is never sold at a stale price.
func (r *Repo) SyncNative(ctx context.Context, req NativeSyncRequest) (int64, error) {
	if req.SellerUUID == "" || req.SellerName == "" {
		return 0, errors.New("seller_uuid e seller_name são obrigatórios")
	}
	if len(req.Slots) > Slots {
		return 0, fmt.Errorf("número de slots excede o máximo de %d", Slots)
	}

	seen := make(map[int]bool)
	for _, s := range req.Slots {
		if s.Slot < 0 || s.Slot >= Slots {
			return 0, fmt.Errorf("slot %d fora da faixa permitida (0-%d)", s.Slot, Slots-1)
		}
		if seen[s.Slot] {
			return 0, fmt.Errorf("slot duplicado: %d", s.Slot)
		}
		seen[s.Slot] = true
		if s.Qty <= 0 || s.Qty > MaxStack {
			return 0, fmt.Errorf("quantidade inválida no slot %d: %d", s.Slot, s.Qty)
		}
		if s.Data == "" {
			return 0, fmt.Errorf("data do item vazia no slot %d", s.Slot)
		}
	}

	tx, err := r.db.Begin(ctx)
	if err != nil {
		return 0, fmt.Errorf("begin shelf sync: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// Lock / upsert version row.
	var currentVersion int64
	err = tx.QueryRow(ctx, `
		INSERT INTO shop.shelf_state (seller_uuid, version, updated_at)
		VALUES ($1, 1, now())
		ON CONFLICT (seller_uuid) DO UPDATE
			SET updated_at = now()
		RETURNING version`, req.SellerUUID).Scan(&currentVersion)
	if err != nil {
		return 0, fmt.Errorf("lock shelf state: %w", err)
	}

	if req.Version != currentVersion {
		_ = tx.Rollback(ctx)
		_, _ = r.db.Exec(ctx, `
			INSERT INTO ops.audit_journal
				(source, entity, op, row_key, actor_uuid, actor_name, payload)
			VALUES ('app', 'SHELF_SYNC_CONFLICT', 'APP', $1, $2, $3,
			        jsonb_build_object('version_from', $4::bigint,
			                           'version_to', $4::bigint,
			                           'detail', $5::text))`,
			req.SellerUUID, req.SellerUUID, req.SellerName, currentVersion,
			fmt.Sprintf("versão enviada %d != atual %d", req.Version, currentVersion))
		return 0, ErrVersionConflict
	}

	// Read prices of live slots before wiping them (material must match to keep).
	type priceRow struct {
		slot      int
		material  string
		unitPrice *int64
		mode      string
	}
	priceRows, err := tx.Query(ctx, `
		SELECT slot, material, unit_price, price_mode
		FROM shop.shelf_items
		WHERE seller_uuid = $1 AND removed_at IS NULL AND slot IS NOT NULL`,
		req.SellerUUID)
	if err != nil {
		return 0, fmt.Errorf("read shelf prices: %w", err)
	}
	prevPrices := map[int]priceRow{}
	for priceRows.Next() {
		var p priceRow
		if err := priceRows.Scan(&p.slot, &p.material, &p.unitPrice, &p.mode); err != nil {
			priceRows.Close()
			return 0, fmt.Errorf("scan shelf prices: %w", err)
		}
		prevPrices[p.slot] = p
	}
	priceRows.Close()
	if err := priceRows.Err(); err != nil {
		return 0, fmt.Errorf("read shelf prices: %w", err)
	}

	// Mark all live rows removed.
	if _, err := tx.Exec(ctx, `
		UPDATE shop.shelf_items SET removed_at = now(), updated_at = now()
		WHERE seller_uuid = $1 AND removed_at IS NULL`, req.SellerUUID); err != nil {
		return 0, fmt.Errorf("clear live shelf rows: %w", err)
	}

	// Insert new rows, preserving price when material matches.
	for _, s := range req.Slots {
		id := "shelf_" + pgxdb.ShortID()
		mat := materialOr(s.Material)
		name := itemNameOr(s.Name, s.Material)

		var (
			price *int64
			mode  = string(shop.PriceUnit)
		)
		if prev, ok := prevPrices[s.Slot]; ok && strings.EqualFold(prev.material, mat) {
			price = prev.unitPrice
			if prev.mode != "" {
				mode = prev.mode
			}
		}

		if _, err := tx.Exec(ctx, `
			INSERT INTO shop.shelf_items
				(id, seller_uuid, seller_name, material, item_name, item_data, qty, slot,
				 unit_price, price_mode)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)`,
			id, req.SellerUUID, req.SellerName, mat, name, s.Data, s.Qty, s.Slot, price,
			mode); err != nil {
			return 0, fmt.Errorf("insert shelf sync slot %d: %w", s.Slot, err)
		}
	}

	nextVersion := currentVersion + 1
	if _, err := tx.Exec(ctx, `
		UPDATE shop.shelf_state SET version = $2, updated_at = now()
		WHERE seller_uuid = $1`, req.SellerUUID, nextVersion); err != nil {
		return 0, fmt.Errorf("advance shelf version: %w", err)
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO ops.audit_journal
			(source, entity, op, row_key, actor_uuid, actor_name, payload)
		VALUES ('app', 'SHELF_SYNC', 'APP', $1, $2, $3,
		        jsonb_build_object('version_from', $4::bigint,
		                           'version_to', $5::bigint,
		                           'detail', $6::text))`,
		req.SellerUUID, req.SellerUUID, req.SellerName, currentVersion, nextVersion,
		fmt.Sprintf("SHELF_SYNC: %d slots salvos", len(req.Slots))); err != nil {
		return 0, fmt.Errorf("insert shelf audit log: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return 0, fmt.Errorf("commit shelf sync: %w", err)
	}
	return nextVersion, nil
}

// A withdrawn row still has an owner, and reporting "does not exist" instead of
// "not yours" would hide a real refusal behind a false one.
func (r *Repo) owner(ctx context.Context, id string) (string, error) {
	var owner string
	err := r.db.QueryRow(ctx,
		`SELECT seller_uuid FROM shop.shelf_items WHERE id = $1`, id).Scan(&owner)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", errs.ErrNotFound
	}
	if err != nil {
		return "", fmt.Errorf("read owner of bench row %q: %w", id, err)
	}
	return owner, nil
}

// Trim corrects a bench deposit to the units that really left the inventory.
//
// Same reasoning as the chest trim: the row is committed BEFORE the plugin takes
// the stack, so a player who dropped or lost part of it in between would leave
// the bench holding units nobody handed over. A bench row is never partly sold
// (announcing moves the whole row), so `taken` above the row is always a lie and
// is refused. Zero removes the row.
func (r *Repo) Trim(ctx context.Context, id, ownerUUID string, taken int) (Entry, error) {
	if taken < 0 {
		return Entry{}, fmt.Errorf("trim bench row %q: negative taken %d", id, taken)
	}
	if ownerUUID == "" {
		return Entry{}, ErrNotOwner
	}
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return Entry{}, fmt.Errorf("begin trim: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	entry, err := scanEntry(tx.QueryRow(ctx, `
		SELECT `+entryColumns+` FROM shop.shelf_items
		WHERE id = $1 AND removed_at IS NULL
		FOR UPDATE`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return Entry{}, errs.ErrNotFound
	}
	if err != nil {
		return Entry{}, fmt.Errorf("lock bench row %q: %w", id, err)
	}
	if entry.SellerID != ownerUUID {
		return Entry{}, ErrNotOwner
	}
	if taken > entry.Qty {
		return Entry{}, ErrTooManyUnits
	}

	if taken == 0 {
		if _, err := tx.Exec(ctx,
			`UPDATE shop.shelf_items SET removed_at = now(), updated_at = now() WHERE id = $1`,
			id); err != nil {
			return Entry{}, fmt.Errorf("remove bench row %q: %w", id, err)
		}
		if err := bumpVersion(ctx, tx, entry.SellerID); err != nil {
			return Entry{}, err
		}
		if err := tx.Commit(ctx); err != nil {
			return Entry{}, fmt.Errorf("commit trim: %w", err)
		}
		entry.Qty = 0
		return entry, nil
	}
	trimmed, err := scanEntry(tx.QueryRow(ctx, `
		UPDATE shop.shelf_items SET qty = $2, updated_at = now()
		WHERE id = $1
		RETURNING `+entryColumns, id, taken))
	if err != nil {
		return Entry{}, fmt.Errorf("trim bench row %q: %w", id, err)
	}
	if err := bumpVersion(ctx, tx, entry.SellerID); err != nil {
		return Entry{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Entry{}, fmt.Errorf("commit trim: %w", err)
	}
	return trimmed, nil
}
