package shop

import (
	"context"
	"errors"
	"fmt"
	"math"

	"github.com/jackc/pgx/v5"

	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/domain/heartstore"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/shared/errs"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/shared/pgxdb"
)

// Business refusals. Every one of them is a `ok:false` answer, never an
// infrastructure error: the player did something the market does not allow, and
// the sentence must explain it.
var (
	// ErrInsufficientFunds means the buyer cannot pay for what they asked.
	ErrInsufficientFunds = errors.New("insufficient funds")
	// ErrNotEnoughUnits means the listing has fewer units than requested.
	ErrNotEnoughUnits = errors.New("not enough units")
	// ErrNotOwner means the player tried to remove somebody else's listing.
	ErrNotOwner = errors.New("not the owner")
	// ErrAlreadySold means a cancellation would have to take back more units
	// than the listing still has: a buyer already received units the seller
	// never actually handed over. Nothing can be fixed automatically there.
	ErrAlreadySold = errors.New("listing already sold")
	// ErrTooManyUnits means a cancellation reported more units taken than the
	// listing ever promised. Accepting it would INVENT custody: a one-unit
	// listing would become 192 units out of a single number in the request.
	ErrTooManyUnits = errors.New("cancel reports more units than the listing has")
	// ErrTotalTooLarge means qty * unit price does not fit in an int64. The
	// multiplication wraps to a NEGATIVE total, and a negative total makes
	// "balance >= total" true for every wallet.
	ErrTotalTooLarge = errors.New("sale total overflows int64")
	// ErrHeartUnavailable means the heart advertised is no longer the seller's.
	// A heart can be donated or released while the advert is still up; selling it
	// then would charge the buyer for something the seller cannot hand over.
	ErrHeartUnavailable = errors.New("heart is no longer with the seller")
	// ErrHeartRetired means the heart already changed owners the maximum number
	// of times. From that point on it can only be released back to the world.
	ErrHeartRetired = errors.New("heart reached the transfer limit")
)

// DB is what a repository needs: queries plus the ability to open a real
// transaction. `*pgxpool.Pool` and `pgx.Tx` both satisfy it.
type DB interface {
	pgxdb.Querier
	Begin(ctx context.Context) (pgx.Tx, error)
}

// Repo is the Postgres persistence for the market.
type Repo struct {
	db DB
}

// NewRepo returns the repository.
func NewRepo(db DB) *Repo { return &Repo{db: db} }

/* ---------------------------------------------------------------- wallets */

// Wallet reads a player's wallet. A player without a wallet has zero coins —
// not an error, because everybody starts at zero and no row is created until
// the first coin arrives.
func (r *Repo) Wallet(ctx context.Context, playerUUID string) (Wallet, error) {
	wallet := Wallet{PlayerUUID: playerUUID}
	err := r.db.QueryRow(ctx,
		`SELECT player_name, balance FROM wallets WHERE player_uuid = $1`, playerUUID).
		Scan(&wallet.PlayerName, &wallet.Balance)
	if errors.Is(err, pgx.ErrNoRows) {
		return wallet, nil
	}
	if err != nil {
		return Wallet{}, fmt.Errorf("read wallet %q: %w", playerUUID, err)
	}
	return wallet, nil
}

// TotalCoins is the money in circulation. The tests use it to prove a purchase
// moves coins instead of creating or destroying them.
func (r *Repo) TotalCoins(ctx context.Context) (int64, error) {
	var total int64
	if err := r.db.QueryRow(ctx, `SELECT COALESCE(sum(balance), 0) FROM wallets`).Scan(&total); err != nil {
		return 0, fmt.Errorf("total coins: %w", err)
	}
	return total, nil
}

// Fortune is the Forbes ranking: everybody with a wallet, richest first. The
// name is the tiebreak so two equal balances never swap places between reads.
func (r *Repo) Fortune(ctx context.Context) ([]Wallet, error) {
	rows, err := r.db.Query(ctx, `
		SELECT player_uuid, player_name, balance FROM wallets
		ORDER BY balance DESC, lower(player_name) ASC`)
	if err != nil {
		return nil, fmt.Errorf("forbes: %w", err)
	}
	defer rows.Close()

	out := []Wallet{}
	for rows.Next() {
		var wallet Wallet
		if err := rows.Scan(&wallet.PlayerUUID, &wallet.PlayerName, &wallet.Balance); err != nil {
			return nil, fmt.Errorf("read fortune row: %w", err)
		}
		out = append(out, wallet)
	}
	return out, rows.Err()
}

/* --------------------------------------------------------------- listings */

const listingColumns = `id, seller_uuid, seller_name, material, item_name, item_data, qty,
                        unit_price, price_mode, coalesce(heart_kind, '')`

func scanListing(row pgx.Row) (Listing, error) {
	var (
		l    Listing
		mode string
	)
	err := row.Scan(&l.ID, &l.SellerID, &l.Seller, &l.Material, &l.ItemName,
		&l.ItemData, &l.Qty, &l.UnitPrice, &mode, &l.HeartKind)
	l.PriceMode = modeOf(mode)
	return l, err
}

// CreateListing stores one item in custody. There is no money involved: the
// item leaves the seller's hand (the plugin does that) and the row is the
// custody record. The `item_data` is opaque.
//
// A heart listing goes through the same insert: `heart_kind` is set, `qty` is 1
// and `item_data` carries the sprite (the "payload" the menu draws). The unique
// partial index on `heart_kind` is what guarantees a heart is never advertised
// twice at the same time.
func (r *Repo) CreateListing(ctx context.Context, listing Listing) (Listing, error) {
	if listing.ID == "" {
		listing.ID = "list_" + pgxdb.ShortID()
	}
	// An empty mode is "per unit": a caller that only knows about a price (the
	// profession fixtures, an older path) must not write a row the CHECK refuses.
	listing.PriceMode = modeOf(string(listing.PriceMode))
	stored, err := scanListing(r.db.QueryRow(ctx, `
		INSERT INTO shop_listings
			(id, seller_uuid, seller_name, material, item_name, item_data, qty, unit_price,
			 price_mode, heart_kind)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
		RETURNING `+listingColumns,
		listing.ID, listing.SellerID, listing.Seller, listing.Material,
		listing.ItemName, listing.ItemData, listing.Qty, listing.UnitPrice,
		string(listing.PriceMode), nullableText(listing.HeartKind)))
	if err != nil {
		return Listing{}, fmt.Errorf("create listing: %w", err)
	}
	return stored, nil
}

// nullableText stores the empty string as NULL: the partial unique index only
// applies to rows that really are heart listings.
func nullableText(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// HeartListingOf returns the seller's live advert of one heart, when there is
// one. It is the guard that keeps one heart from being advertised twice (the
// database would refuse it anyway) and that stops a heart on sale from being
// donated at the same time.
func (r *Repo) HeartListingOf(ctx context.Context, sellerUUID, kind string) (Listing, bool, error) {
	listing, err := scanListing(r.db.QueryRow(ctx,
		`SELECT `+listingColumns+` FROM shop_listings
		 WHERE seller_uuid = $1 AND heart_kind = $2 AND removed_at IS NULL`, sellerUUID, kind))
	if errors.Is(err, pgx.ErrNoRows) {
		return Listing{}, false, nil
	}
	if err != nil {
		return Listing{}, false, fmt.Errorf("read heart listing %q: %w", kind, err)
	}
	return listing, true, nil
}

// Listing reads one listing by id.
func (r *Repo) Listing(ctx context.Context, id string) (Listing, error) {
	listing, err := scanListing(r.db.QueryRow(ctx,
		`SELECT `+listingColumns+` FROM shop_listings WHERE id = $1 AND removed_at IS NULL`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return Listing{}, errs.ErrNotFound
	}
	if err != nil {
		return Listing{}, fmt.Errorf("read listing %q: %w", id, err)
	}
	return listing, nil
}

// ListingsOf returns the listings of one seller, oldest first (the order a
// player expects: what they put up first is on top).
func (r *Repo) ListingsOf(ctx context.Context, sellerUUID string) ([]Listing, error) {
	rows, err := r.db.Query(ctx,
		`SELECT `+listingColumns+` FROM shop_listings
		 WHERE seller_uuid = $1 AND removed_at IS NULL
		 ORDER BY created_at ASC, id ASC`, sellerUUID)
	if err != nil {
		return nil, fmt.Errorf("list listings of %q: %w", sellerUUID, err)
	}
	return collectListings(rows)
}

// BenchOf reads the seller's own live bench rows, in slot order — the same
// order the native chest shows them. A shop cannot import the shelf module
// (the shelf imports shop for MaxStack/MaxUnitPrice), so the read lives here
// with the bare fields the shop screen draws.
func (r *Repo) BenchOf(ctx context.Context, sellerUUID string) ([]BenchRow, error) {
	rows, err := r.db.Query(ctx, `
		SELECT id, material, item_name, item_data, qty, unit_price, price_mode
		FROM shop_shelf
		WHERE seller_uuid = $1 AND removed_at IS NULL
		ORDER BY slot ASC NULLS LAST, created_at ASC, id ASC`, sellerUUID)
	if err != nil {
		return nil, fmt.Errorf("list bench of %q: %w", sellerUUID, err)
	}
	defer rows.Close()

	out := []BenchRow{}
	for rows.Next() {
		var (
			b    BenchRow
			mode string
		)
		if err := rows.Scan(&b.ID, &b.Material, &b.ItemName, &b.ItemData, &b.Qty, &b.UnitPrice, &mode); err != nil {
			return nil, fmt.Errorf("scan bench row: %w", err)
		}
		b.PriceMode = modeOf(mode)
		out = append(out, b)
	}
	return out, rows.Err()
}

// Sellers returns everybody with at least one listing, alphabetical. It draws
// the market's first screen.
// marketOrder is the ORDER BY of one sort mode, as a constant per mode. It
// cannot come from the request: the slug says which MODE, and this table says
// what that mode means. An unknown mode already fell back to SortNew in sortOf.
func marketOrder(mode SortMode) string {
	switch mode {
	case SortCheap:
		return `min(unit_price) ASC, max(created_at) DESC, material ASC`
	case SortStock:
		return `sum(qty) DESC, max(created_at) DESC, material ASC`
	}
	return `max(created_at) DESC, material ASC, item_name ASC`
}

// MarketGroups folds the whole market into one row per ITEM.
//
// The grouping key is (material, item_name, item_data) and NOT the material:
// an enchanted STICK and a plain STICK share the material and are different
// items, and folding them would let a buyer compare a Sharpness V with a twig.
// The payload is opaque here — it is only compared byte for byte, never read.
//
// The group's price is `min(unit_price)` — what one purchase decision costs.
// It is NOT the batch divided by its units: an atacado of 64 glass at 5 NDSC is
// 5/64 = 0 in integer division, and the market advertised "A partir de: 0
// NDSC" for an item nobody sold for zero. A wholesale price IS the lot price,
// so the raw column is the honest number in both modes (a per-unit price is
// what one unit costs; a wholesale price is what the lot costs).
//
// ponytail: comparing lots against single units mixes quantities. Split the
// label per mode when buyers complain; the ordering is the only thing that
// reads this column, and it is a sort hint, not a contract.
//
// `newest_id` is the drill-down key: the newest listing of the group already
// identifies the item, so the group screen needs no hash and no second index.
func (r *Repo) MarketGroups(ctx context.Context, mode SortMode) ([]Group, error) {
	rows, err := r.db.Query(ctx, `
		SELECT (array_agg(id ORDER BY created_at DESC, id DESC))[1],
		       material, item_name, item_data,
		       coalesce(max(heart_kind), ''),
		       count(*), sum(qty),
		       min(unit_price) AS min_price
		FROM shop_listings
		WHERE removed_at IS NULL
		GROUP BY material, item_name, item_data
		ORDER BY `+marketOrder(mode))
	if err != nil {
		return nil, fmt.Errorf("list market groups: %w", err)
	}
	defer rows.Close()

	out := []Group{}
	for rows.Next() {
		var (
			g     Group
			units int64
		)
		if err := rows.Scan(&g.ListingID, &g.Material, &g.ItemName, &g.ItemData,
			&g.HeartKind, &g.Offers, &units, &g.MinPrice); err != nil {
			return nil, fmt.Errorf("read market group: %w", err)
		}
		g.Units = int(units)
		out = append(out, g)
	}
	return out, rows.Err()
}

// OffersOf is every live offer of ONE item, in the order the buyer asked for.
// The identity comes from `listingID`, the row the group row carries, so the
// caller never has to serialize a (material, name, payload) triple into a slug.
func (r *Repo) OffersOf(ctx context.Context, listingID string, mode SortMode) ([]Listing, error) {
	order := `created_at DESC, id DESC`
	switch mode {
	case SortCheap:
		order = `CASE WHEN price_mode = 'wholesale' THEN unit_price / GREATEST(qty, 1)
		                ELSE unit_price END ASC, created_at DESC, id DESC`
	case SortStock:
		order = `qty DESC, created_at DESC, id DESC`
	}
	rows, err := r.db.Query(ctx, `
		SELECT `+listingColumns+` FROM shop_listings
		WHERE removed_at IS NULL
		  AND (material, item_name, item_data) = (
		      SELECT material, item_name, item_data FROM shop_listings WHERE id = $1)
		ORDER BY `+order, listingID)
	if err != nil {
		return nil, fmt.Errorf("list offers of %q: %w", listingID, err)
	}
	return collectListings(rows)
}

// Sellers is the OLD market view: one row per player with something on sale.
// It is kept because a buyer who thinks in people ("what does Bia sell?") needs
// a door of their own; the grouped market answers the other question ("who has
// the cheapest diamond?").
func (r *Repo) Sellers(ctx context.Context) ([]Seller, error) {
	rows, err := r.db.Query(ctx, `
		SELECT seller_uuid, min(seller_name), count(*), sum(qty)
		FROM shop_listings
		WHERE removed_at IS NULL
		GROUP BY seller_uuid
		ORDER BY lower(min(seller_name)) ASC`)
	if err != nil {
		return nil, fmt.Errorf("list sellers: %w", err)
	}
	defer rows.Close()

	out := []Seller{}
	for rows.Next() {
		var (
			seller Seller
			units  int64
		)
		if err := rows.Scan(&seller.UUID, &seller.Name, &seller.Listings, &units); err != nil {
			return nil, fmt.Errorf("read seller: %w", err)
		}
		seller.Units = int(units)
		out = append(out, seller)
	}
	return out, rows.Err()
}

func collectListings(rows pgx.Rows) ([]Listing, error) {
	defer rows.Close()

	out := []Listing{}
	for rows.Next() {
		listing, err := scanListing(rows)
		if err != nil {
			return nil, fmt.Errorf("read listing: %w", err)
		}
		out = append(out, listing)
	}
	return out, rows.Err()
}

// RemoveListing takes a listing out of custody and hands it back to the owner.
//
// The row is locked FOR UPDATE, so a purchase and a removal cannot both win: if
// a buyer is in the middle of taking units, the removal waits, re-reads and then
// either finds nothing (the buyer took it all) or takes what is left. That is
// what makes "the item is in exactly one place" true under concurrency.
//
// It MARKS the row instead of deleting it: the delivery happens in the plugin,
// and if it fails the item has to go back to custody. A deleted row would leave
// the plugin holding a payload with nowhere to put it. `RestoreListing` is the
// compensation, and `removed_at` is what keeps the listing out of every query
// until then.
func (r *Repo) RemoveListing(ctx context.Context, id, ownerUUID string) (Listing, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return Listing{}, fmt.Errorf("begin removal: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	listing, err := scanListing(tx.QueryRow(ctx,
		`SELECT `+listingColumns+` FROM shop_listings
		 WHERE id = $1 AND removed_at IS NULL FOR UPDATE`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return Listing{}, errs.ErrNotFound
	}
	if err != nil {
		return Listing{}, fmt.Errorf("lock listing %q: %w", id, err)
	}
	if listing.SellerID != ownerUUID {
		return Listing{}, ErrNotOwner
	}
	if _, err := tx.Exec(ctx,
		`UPDATE shop_listings SET removed_at = now(), updated_at = now() WHERE id = $1`,
		id); err != nil {
		return Listing{}, fmt.Errorf("mark listing %q removed: %w", id, err)
	}
	if err := tx.Commit(ctx); err != nil {
		return Listing{}, fmt.Errorf("commit removal: %w", err)
	}
	return listing, nil
}

// listingOwner reads who owns a listing, INCLUDING one that is out of custody.
//
// `Listing` filters `removed_at IS NULL` because the shop only shows what is for
// sale; the compensation paths need the opposite — a removed listing still has
// an owner, and saying "não existe mais" to that owner's neighbour would hide a
// real refusal behind a false one.
func (r *Repo) listingOwner(ctx context.Context, id string) (string, error) {
	var owner string
	err := r.db.QueryRow(ctx,
		`SELECT seller_uuid FROM shop_listings WHERE id = $1`, id).Scan(&owner)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", errs.ErrNotFound
	}
	if err != nil {
		return "", fmt.Errorf("read owner of listing %q: %w", id, err)
	}
	return owner, nil
}

// RestoreListing puts a removed listing back into custody.
//
// It is the compensation of a removal whose delivery failed (a full inventory).
// It is idempotent: a listing that is still in custody is already in the state
// the caller wants, so it succeeds without changing anything — restoring twice
// can never duplicate a listing, because the row is the same one.
//
// `ownerUUID` is REQUIRED, and an empty one is refused. It used to accept empty
// as "anybody" so an older plugin during a rollout kept its rollback working,
// but that turns a missing parameter into authority: a removed listing is one
// whose item is already in the seller's hand, so restoring it puts an item back
// on sale that nobody has in custody — the seller can then sell it twice. Every
// plugin that talks to this API sends the caller, so the tolerance bought
// nothing and cost custody.
func (r *Repo) RestoreListing(ctx context.Context, id, ownerUUID string) (Listing, error) {
	if ownerUUID == "" {
		return Listing{}, ErrNotOwner
	}
	listing, err := scanListing(r.db.QueryRow(ctx,
		`UPDATE shop_listings SET removed_at = NULL, updated_at = now()
		 WHERE id = $1 AND removed_at IS NOT NULL
		   AND seller_uuid = $2
		 RETURNING `+listingColumns, id, ownerUUID))
	if errors.Is(err, pgx.ErrNoRows) {
		// The UPDATE matched nothing. Three cases, and the sentence must be
		// honest about which one it is:
		//
		//   1. the id does not exist            -> "não existe mais"
		//   2. it belongs to somebody else      -> "não é seu"
		//   3. it is still in custody           -> idempotent success
		//
		// The ownership check has to come from a query that does NOT filter
		// `removed_at`: a removed listing belongs to somebody even when it is out
		// of custody, and `Listing()` hides exactly those rows.
		owner, readErr := r.listingOwner(ctx, id)
		if errors.Is(readErr, errs.ErrNotFound) {
			return Listing{}, errs.ErrNotFound
		}
		if readErr != nil {
			return Listing{}, readErr
		}
		if owner != ownerUUID {
			return Listing{}, ErrNotOwner
		}
		current, readErr := r.Listing(ctx, id)
		if errors.Is(readErr, errs.ErrNotFound) {
			// Still not in custody but the owner matches: it was removed and the
			// UPDATE should have matched. Treat it as the idempotent read.
			return Listing{}, readErr
		}
		if readErr != nil {
			return Listing{}, readErr
		}
		return current, nil
	}
	if err != nil {
		return Listing{}, fmt.Errorf("restore listing %q: %w", id, err)
	}
	return listing, nil
}

// CancelListing trims a listing down to the units the seller actually handed
// over, or removes it when none were handed over.
//
// It exists because a listing is created from the payload BEFORE the item leaves
// the inventory, so the two can disagree: the player dropped the stack, stored it
// in a chest, or died during the round trip. `taken` is what the plugin really
// removed, and the difference is the units that never entered custody.
//
// The row is locked FOR UPDATE, so a buyer in the middle of a purchase cannot
// have the quantity changed underneath them. Sold units are already gone from
// `qty`, so the trim is applied on what is left; if a buyer took more units than
// the seller ever handed over, nothing can be fixed automatically — that is
// `ErrAlreadySold`, and a human has to look.
func (r *Repo) CancelListing(ctx context.Context, id, ownerUUID string, taken int) (Listing, error) {
	if taken < 0 {
		return Listing{}, fmt.Errorf("cancel listing %q: negative taken %d", id, taken)
	}
	// Same rule as RestoreListing: a cancel SHRINKS or DELETES somebody's item,
	// so "nobody" must not mean "anybody". An empty caller is the request an old
	// plugin would send, and accepting it would let a stale id on the plugin side
	// destroy another player's listing.
	if ownerUUID == "" {
		return Listing{}, ErrNotOwner
	}
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return Listing{}, fmt.Errorf("begin cancel: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	listing, err := scanListing(tx.QueryRow(ctx,
		`SELECT `+listingColumns+` FROM shop_listings
		 WHERE id = $1 AND removed_at IS NULL FOR UPDATE`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return Listing{}, errs.ErrNotFound
	}
	if err != nil {
		return Listing{}, fmt.Errorf("lock listing %q: %w", id, err)
	}
	if listing.SellerID != ownerUUID {
		return Listing{}, ErrNotOwner
	}
	// Units already sold are the ones that left this listing, and the `sales`
	// table is the only record of them — deriving instead of storing a second
	// counter means the two can never disagree. A refunded sale still counts:
	// its units left THIS listing, and the refund put them back under its own
	// listing (`list_refund_<sale>`), not here.
	var sold int
	if err := tx.QueryRow(ctx,
		`SELECT COALESCE(sum(qty), 0) FROM sales WHERE listing_id = $1`, id).
		Scan(&sold); err != nil {
		return Listing{}, fmt.Errorf("count sold units of listing %q: %w", id, err)
	}
	// `taken` is a report from the plugin, so it is a claim and not a fact. The
	// listing is the fact: a report larger than the units it EVER promised would
	// invent custody that never existed — one real unit would become a full
	// stack. The plugin can only take what it saw in the inventory, and the
	// listing was created from exactly that.
	if taken > listing.Qty+sold {
		return Listing{}, ErrTooManyUnits
	}
	// Selling more than the seller handed over means a buyer is holding an item
	// that never existed. Cancelling cannot fix that without taking an item from
	// the buyer, so it refuses and a human decides.
	if taken < sold {
		return Listing{}, ErrAlreadySold
	}
	remaining := taken - sold

	var out Listing
	if remaining <= 0 {
		// Nothing entered custody: the listing never happened.
		if _, err := tx.Exec(ctx,
			`UPDATE shop_listings SET removed_at = now(), updated_at = now() WHERE id = $1`,
			id); err != nil {
			return Listing{}, fmt.Errorf("cancel listing %q: %w", id, err)
		}
		out = listing
		out.Qty = 0
	} else {
		out, err = scanListing(tx.QueryRow(ctx,
			`UPDATE shop_listings SET qty = $2, updated_at = now()
			 WHERE id = $1 RETURNING `+listingColumns, id, remaining))
		if err != nil {
			return Listing{}, fmt.Errorf("trim listing %q: %w", id, err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return Listing{}, fmt.Errorf("commit cancel: %w", err)
	}
	return out, nil
}

/* ------------------------------------------------------------------ buying */

// Purchase buys `qty` units of one listing. Everything — decrement, debit,
// credit, sale row — commits or rolls back together.
//
// The order inside the transaction is deliberate: lock the listing first, so
// two buyers queue instead of both reading `qty: 10`, both buying 10 and one
// overwriting the other's decrement. `UPDATE ... WHERE balance >= total` is the
// second gate: it fails cleanly with ErrInsufficientFunds instead of violating
// the balance CHECK (which would surface as a 500).
func (r *Repo) Purchase(ctx context.Context, listingID string, buyer Wallet, qty int) (Sale, Listing, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return Sale{}, Listing{}, fmt.Errorf("begin purchase: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	listing, err := scanListing(tx.QueryRow(ctx,
		`SELECT `+listingColumns+` FROM shop_listings
		 WHERE id = $1 AND removed_at IS NULL FOR UPDATE`, listingID))
	if errors.Is(err, pgx.ErrNoRows) {
		return Sale{}, Listing{}, errs.ErrNotFound
	}
	if err != nil {
		return Sale{}, Listing{}, fmt.Errorf("lock listing %q: %w", listingID, err)
	}
	if qty <= 0 {
		return Sale{}, Listing{}, ErrNotEnoughUnits
	}
	if listing.IsHeart() {
		// A heart has exactly one owner and no stock: the sale is the transfer.
		qty = 1
	}
	if qty > listing.Qty {
		return Sale{}, Listing{}, ErrNotEnoughUnits
	}
	// A wholesale listing has ONE price for everything it holds, so it is sold
	// whole no matter what quantity the caller asked for. Charging `qty *
	// unit_price` here would give the whole batch away for the price of one
	// unit — the quantity typed on a stale keypad is not authority over the
	// mode the seller confirmed.
	if listing.PriceMode == PriceWholesale {
		qty = listing.Qty
	}
	// Guard the multiplication BEFORE it happens: a negative total would pass
	// the `balance >= total` check below and mint coins. The ceiling on the unit
	// price keeps legitimate listings far from here; this is the last line of
	// defense and it also covers a row written by an older version.
	if listing.UnitPrice > 0 && int64(qty) > math.MaxInt64/listing.UnitPrice {
		return Sale{}, Listing{}, ErrTotalTooLarge
	}

	// A heart is a POSSESSION, not stock: before charging, confirm the seller
	// still holds it and that it has not already changed hands the maximum number
	// of times. Both live in the mirror, inside this same transaction, so a heart
	// donated one second ago cannot be sold.
	if listing.IsHeart() {
		var (
			owner     string
			transfers int
		)
		err := tx.QueryRow(ctx, `
			SELECT o.owner::text, coalesce(t.transfers, o.transfers)
			FROM nds_hearts_owners o
			LEFT JOIN nds_hearts_transfers t ON t.kind = o.kind
			WHERE o.kind = $1`, listing.HeartKind).Scan(&owner, &transfers)
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && owner != listing.SellerID) {
			return Sale{}, Listing{}, ErrHeartUnavailable
		}
		if err != nil {
			return Sale{}, Listing{}, fmt.Errorf("read heart owner %q: %w", listing.HeartKind, err)
		}
		if transfers >= heartstore.MaxTransfers {
			return Sale{}, Listing{}, ErrHeartRetired
		}
	}

	total := listing.PriceFor(qty)
	// The rate is read INSIDE the transaction, after the listing is locked:
	// the sale is priced with the rate in force at the instant it commits, and
	// a change made in the admin panel applies to the very next sale.
	percent, err := taxPercent(ctx, tx)
	if err != nil {
		return Sale{}, Listing{}, err
	}
	tax := TaxOf(total, percent)
	sellerGets := total - tax

	// Debit. The wallet is created on first use so a brand-new player has a row
	// to debit against — but a creation at zero balance cannot pay, and the
	// guarded UPDATE below refuses it.
	if _, err := tx.Exec(ctx, `
		INSERT INTO wallets (player_uuid, player_name)
		VALUES ($1, $2)
		ON CONFLICT (player_uuid) DO UPDATE SET player_name = EXCLUDED.player_name`,
		buyer.PlayerUUID, buyer.PlayerName); err != nil {
		return Sale{}, Listing{}, fmt.Errorf("ensure buyer wallet: %w", err)
	}
	tag, err := tx.Exec(ctx, `
		UPDATE wallets SET balance = balance - $2, updated_at = now()
		WHERE player_uuid = $1 AND balance >= $2`, buyer.PlayerUUID, total)
	if err != nil {
		return Sale{}, Listing{}, fmt.Errorf("debit buyer: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return Sale{}, Listing{}, ErrInsufficientFunds
	}

	// The seller receives the sale MINUS the tax; the tax simply does not enter
	// any wallet, which is what removes it from circulation.
	if _, err := credit(ctx, tx, listing.SellerID, listing.Seller, sellerGets); err != nil {
		return Sale{}, Listing{}, err
	}

	sale := Sale{
		ID:        "sale_" + pgxdb.ShortID(),
		ListingID: listing.ID,
		SellerID:  listing.SellerID,
		Seller:    listing.Seller,
		BuyerID:   buyer.PlayerUUID,
		Buyer:     buyer.PlayerName,
		Material:  listing.Material,
		ItemName:  listing.ItemName,
		ItemData:  listing.ItemData,
		Qty:       qty,
		UnitPrice: listing.UnitPrice,
		PriceMode: listing.PriceMode,
		Total:     total,
		Tax:       tax,
		HeartKind: listing.HeartKind,
	}

	remaining := listing.Qty - qty
	if remaining == 0 {
		if _, err := tx.Exec(ctx, `DELETE FROM shop_listings WHERE id = $1`, listing.ID); err != nil {
			return Sale{}, Listing{}, fmt.Errorf("empty listing %q: %w", listing.ID, err)
		}
	} else {
		if _, err := tx.Exec(ctx,
			`UPDATE shop_listings SET qty = $2, updated_at = now() WHERE id = $1`,
			listing.ID, remaining); err != nil {
			return Sale{}, Listing{}, fmt.Errorf("decrement listing %q: %w", listing.ID, err)
		}
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO sales (id, listing_id, seller_uuid, seller_name, buyer_uuid, buyer_name,
		                   material, item_name, item_data, qty, unit_price, total, tax,
		                   price_mode, heart_kind)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15)`,
		sale.ID, sale.ListingID, sale.SellerID, sale.Seller, sale.BuyerID, sale.Buyer,
		sale.Material, sale.ItemName, sale.ItemData, sale.Qty, sale.UnitPrice, sale.Total,
		sale.Tax, string(sale.PriceMode), nullableText(sale.HeartKind)); err != nil {
		return Sale{}, Listing{}, fmt.Errorf("record sale: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		// A commit failure means nothing landed: the item is still in custody
		// and no wallet moved. The caller must not deliver anything.
		return Sale{}, Listing{}, fmt.Errorf("commit purchase: %w", err)
	}

	listing.Qty = remaining
	return sale, listing, nil
}

// RefundSale undoes a purchase whose delivery failed. It is the compensation
// path of the plugin: the money moved and the item left custody, but the player
// never received it.
//
// Everything happens in one transaction, and `refunded_at` IS the idempotency
// key: a retried refund finds the column filled and does nothing, so a repeated
// call can never pay the buyer twice.
//
// ## Why the seller must cover it
//
// The seller was credited at purchase, so a refund takes the money back from
// them. If they already spent it, the refund is refused and NOTHING is undone —
// the item is not handed to the seller, the buyer is not paid from thin air, and
// the `sales` row remains the record of what is owed. A partial reversal would
// either lose money or mint it; refusing keeps the ledger honest, and the caller
// can retry once the seller has the balance again.
func (r *Repo) RefundSale(ctx context.Context, saleID string) (Sale, bool, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return Sale{}, false, fmt.Errorf("begin refund: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var (
		sale     Sale
		mode     string
		refunded bool
	)
	err = tx.QueryRow(ctx, `
		SELECT id, listing_id, seller_uuid, seller_name, buyer_uuid, buyer_name,
		       material, item_name, item_data, qty, unit_price, total, tax,
		       price_mode, coalesce(heart_kind, ''),
		       refunded_at IS NOT NULL
		FROM sales WHERE id = $1 FOR UPDATE`, saleID).
		Scan(&sale.ID, &sale.ListingID, &sale.SellerID, &sale.Seller, &sale.BuyerID,
			&sale.Buyer, &sale.Material, &sale.ItemName, &sale.ItemData,
			&sale.Qty, &sale.UnitPrice, &sale.Total, &sale.Tax, &mode,
			&sale.HeartKind, &refunded)
	sale.PriceMode = modeOf(mode)
	if errors.Is(err, pgx.ErrNoRows) {
		return Sale{}, false, errs.ErrNotFound
	}
	if err != nil {
		return Sale{}, false, fmt.Errorf("lock sale %q: %w", saleID, err)
	}
	if refunded {
		return sale, false, nil
	}

	// The seller gives back exactly what they received, which is the price of
	// the sale: with the city shop gone there is no bonus on top.
	tag, err := tx.Exec(ctx, `
		UPDATE wallets SET balance = balance - $2, updated_at = now()
		WHERE player_uuid = $1 AND balance >= $2`, sale.SellerID, sale.SellerGot())
	if err != nil {
		return Sale{}, false, fmt.Errorf("debit seller for refund: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return Sale{}, false, ErrInsufficientFunds
	}
	// The buyer gets back exactly what they paid: the price of the sale.
	if _, err := credit(ctx, tx, sale.BuyerID, sale.Buyer, sale.BuyerPaid()); err != nil {
		return Sale{}, false, err
	}

	// The payload goes back into custody, in a listing of its own. Its id is
	// derived from the sale, so a retried refund cannot create a second listing
	// even if the `refunded_at` guard were ever bypassed.
	//
	// A HEART sale is different: the possession never left the seller, so the
	// refund restores no payload. The advert is put back only when the seller
	// still holds the heart (the transfer is exactly what failed), and only when
	// the heart is not already advertised again.
	restored := "list_refund_" + sale.ID
	if sale.IsHeart() {
		if _, err := tx.Exec(ctx, `
			INSERT INTO shop_listings
				(id, seller_uuid, seller_name, material, item_name, item_data, qty,
				 unit_price, price_mode, heart_kind)
			SELECT $1, $2, $3, $4, $5, $6, $7, $8, $9, $10
			WHERE EXISTS (
				SELECT 1 FROM nds_hearts_owners
				WHERE kind = $10 AND owner::text = $2)
			ON CONFLICT DO NOTHING`,
			restored, sale.SellerID, sale.Seller, sale.Material, sale.ItemName,
			sale.ItemData, sale.Qty, sale.UnitPrice, string(sale.PriceMode),
			sale.HeartKind); err != nil {
			return Sale{}, false, fmt.Errorf("restore heart listing of sale %q: %w", sale.ID, err)
		}
	} else if _, err := tx.Exec(ctx, `
		INSERT INTO shop_listings
			(id, seller_uuid, seller_name, material, item_name, item_data, qty, unit_price,
			 price_mode)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		ON CONFLICT (id) DO UPDATE SET qty = shop_listings.qty + EXCLUDED.qty,
		                               removed_at = NULL`,
		restored, sale.SellerID, sale.Seller, sale.Material, sale.ItemName,
		sale.ItemData, sale.Qty, sale.UnitPrice, string(sale.PriceMode)); err != nil {
		return Sale{}, false, fmt.Errorf("restore listing of sale %q: %w", sale.ID, err)
	}

	if _, err := tx.Exec(ctx,
		`UPDATE sales SET refunded_at = now() WHERE id = $1`, sale.ID); err != nil {
		return Sale{}, false, fmt.Errorf("mark sale %q refunded: %w", sale.ID, err)
	}
	if err := tx.Commit(ctx); err != nil {
		return Sale{}, false, fmt.Errorf("commit refund: %w", err)
	}
	return sale, true, nil
}

// credit adds coins to a wallet, creating it when needed.
func credit(ctx context.Context, tx pgx.Tx, playerUUID, playerName string, amount int64) (Wallet, error) {
	wallet := Wallet{PlayerUUID: playerUUID, PlayerName: playerName}
	err := tx.QueryRow(ctx, `
		INSERT INTO wallets (player_uuid, player_name, balance)
		VALUES ($1, $2, $3)
		ON CONFLICT (player_uuid) DO UPDATE
		SET balance = wallets.balance + EXCLUDED.balance,
		    player_name = EXCLUDED.player_name,
		    updated_at = now()
		RETURNING player_name, balance`, playerUUID, playerName, amount).
		Scan(&wallet.PlayerName, &wallet.Balance)
	if err != nil {
		return Wallet{}, fmt.Errorf("credit wallet %q: %w", playerUUID, err)
	}
	return wallet, nil
}
