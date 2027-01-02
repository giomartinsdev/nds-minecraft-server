package portal

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/domain/shelf"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/domain/shop"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/shared/errs"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/shared/pgxdb"
)

// shelfSlots mirrors `shop.shelf_items`: the bench has as many positions as a
// chest has content slots.
const shelfSlots = 36

// ShopMove is one item moved between the chest and the selling bench from the
// website, answered with what the site should draw next.
//
// ## Why this needs no queue and no plugin
//
// Both ends are Postgres. The chest (`storage.virtual_slots`) and the bench
// (`shop.shelf_items`) are rows the plugin reads through the same API, and the
// item payload travels inside them — the game's job is only to SHOW what the
// rows say. So taking a stack from the chest to the bench is one transaction
// here: mark the chest row removed, insert the bench row, advance both versions.
//
// The versions are what keep this honest against a chest window open in the game.
// Every movement advances the version it touched, so a window holding the old one
// is refused with 409 instead of saving a snapshot that still contains an item the
// website already moved. That refusal is the entire anti-dupe property: without
// the bump the player would close the window and the item would be in the chest
// AND on the bench.
type ShopMove struct {
	// Shelf is the bench row the move produced, or nil when nothing moved.
	Shelf *ShopShelf `json:"shelf"`
	// StorageVersion is the chest version after the move.
	StorageVersion int64 `json:"storage_version"`
	// Listing is set by an announce: the row is now on sale.
	Listing *ShopListing `json:"listing,omitempty"`
}

// ShelfFromChest moves one chest row onto the bench, priced and ready to announce.
//
// It is the site's "vender do baú": the row leaves custody and appears on the bench
// in one transaction, so there is no instant where the item is in both places and
// no instant where it is in neither. Announcing is a second, separate step
// (`AnnounceShelf`) because the price is what makes a listing, and a player may
// want the row on the bench before typing one.
func (s *Service) ShelfFromChest(ctx context.Context, p Player, storageID string, price int64, mode string) (ShopMove, error) {
	id := strings.TrimSpace(storageID)
	if id == "" {
		return ShopMove{}, invalid("id do item é obrigatório")
	}
	if price <= 0 || price > shop.MaxUnitPrice {
		return ShopMove{}, invalid("preço fora do limite")
	}
	pricing := shop.PricingMode(mode)
	if pricing != shop.PriceWholesale {
		pricing = shop.PriceUnit
	}

	tx, err := s.db.Begin(ctx)
	if err != nil {
		return ShopMove{}, fmt.Errorf("begin shelf move: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// Lock the chest row without the `removed_at` filter: a row already out of
	// custody belongs to somebody, and locking it is what keeps two clicks from
	// moving one item twice.
	var (
		material, itemName, itemData string
		qty                          int
		removedAt                    *time.Time
	)
	err = tx.QueryRow(ctx, `
		SELECT material, item_name, item_data, qty, removed_at
		FROM storage.virtual_slots
		WHERE id = $1 AND player_uuid = $2
		FOR UPDATE`, id, p.UUID).Scan(&material, &itemName, &itemData, &qty, &removedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return ShopMove{}, invalid("item não encontrado no baú; recarregue a página")
	}
	if err != nil {
		return ShopMove{}, fmt.Errorf("lock chest row %q: %w", id, err)
	}
	if removedAt != nil {
		return ShopMove{}, invalid("esse item já saiu do baú; recarregue a página")
	}
	if qty <= 0 || qty > shop.MaxStack {
		return ShopMove{}, invalid("quantidade do item fora do limite da prateleira")
	}

	// The bench is a chest too: it needs a free POSITION, and the 36-slot limit is
	// what the in-game bench shows. Both checked under the seller's state lock so a
	// concurrent bench sync cannot pick the same slot.
	if err := lockShelfState(ctx, tx, p.UUID); err != nil {
		return ShopMove{}, err
	}
	var used int
	if err := tx.QueryRow(ctx, `
		SELECT count(*) FROM shop.shelf_items
		WHERE seller_uuid = $1 AND removed_at IS NULL`, p.UUID).Scan(&used); err != nil {
		return ShopMove{}, fmt.Errorf("count bench: %w", err)
	}
	if used >= shelfSlots {
		return ShopMove{}, invalid("sua prateleira está cheia; venda ou retire algo primeiro")
	}
	taken := map[int]bool{}
	rows, err := tx.Query(ctx, `
		SELECT slot FROM shop.shelf_items
		WHERE seller_uuid = $1 AND removed_at IS NULL AND slot IS NOT NULL`, p.UUID)
	if err != nil {
		return ShopMove{}, fmt.Errorf("read bench slots: %w", err)
	}
	for rows.Next() {
		var slot int
		if err := rows.Scan(&slot); err != nil {
			rows.Close()
			return ShopMove{}, fmt.Errorf("scan bench slot: %w", err)
		}
		taken[slot] = true
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return ShopMove{}, fmt.Errorf("iterate bench slots: %w", err)
	}
	free := -1
	for slot := 0; slot < shelfSlots; slot++ {
		if !taken[slot] {
			free = slot
			break
		}
	}
	if free < 0 {
		return ShopMove{}, invalid("sua prateleira está cheia; venda ou retire algo primeiro")
	}

	// Chest out of custody FIRST, in this transaction. If anything below fails the
	// rollback puts it back: there is no state where both rows are gone.
	if _, err := tx.Exec(ctx, `
		UPDATE storage.virtual_slots SET removed_at = now()
		WHERE id = $1 AND removed_at IS NULL`, id); err != nil {
		return ShopMove{}, fmt.Errorf("mark chest row %q moved: %w", id, err)
	}

	shelfID := "shelf_" + pgxdb.ShortID()
	unitPrice := price
	if _, err := tx.Exec(ctx, `
		INSERT INTO shop.shelf_items
			(id, seller_uuid, seller_name, material, item_name, item_data, qty,
			 unit_price, price_mode, slot)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)`,
		shelfID, p.UUID, p.Name, material, itemName, itemData, qty,
		unitPrice, string(pricing), free); err != nil {
		return ShopMove{}, fmt.Errorf("insert bench row: %w", err)
	}

	version, err := bumpChestVersion(ctx, tx, p.UUID)
	if err != nil {
		return ShopMove{}, err
	}
	if err := bumpShelfVersion(ctx, tx, p.UUID); err != nil {
		return ShopMove{}, err
	}

	shelf, err := scanShelf(tx.QueryRow(ctx, `
		SELECT id, material, item_name, qty, unit_price, price_mode, slot, created_at
		FROM shop.shelf_items WHERE id = $1`, shelfID))
	if err != nil {
		return ShopMove{}, fmt.Errorf("read new bench row: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return ShopMove{}, fmt.Errorf("commit shelf move: %w", err)
	}
	return ShopMove{Shelf: &shelf, StorageVersion: version}, nil
}

// AnnounceShelf puts one priced bench row on sale.
//
// The listing is what a buyer reads, so this is the step that makes the item
// purchasable. It reuses the bench's own announce (lock, insert listing, mark the
// bench row moved, bump the version) instead of reimplementing it.
func (s *Service) AnnounceShelf(ctx context.Context, p Player, shelfID string) (ShopMove, error) {
	id := strings.TrimSpace(shelfID)
	if id == "" {
		return ShopMove{}, invalid("id do item é obrigatório")
	}
	if s.shelf == nil {
		return ShopMove{}, fmt.Errorf("prateleira não configurada")
	}
	listing, err := s.shelf.Announce(ctx, id, p.UUID)
	if err != nil {
		return ShopMove{}, mapShelfError(err)
	}
	return ShopMove{Listing: &ShopListing{
		ID:        listing.ID,
		Material:  listing.Material,
		ItemName:  listing.ItemName,
		Qty:       listing.Qty,
		UnitPrice: listing.UnitPrice,
		PriceMode: string(listing.PriceMode),
	}}, nil
}

// scanShelf reads one bench row into the shape the site draws.
func scanShelf(row pgx.Row) (ShopShelf, error) {
	var s ShopShelf
	err := row.Scan(&s.ID, &s.Material, &s.ItemName, &s.Qty,
		&s.UnitPrice, &s.PriceMode, &s.Slot, &s.CreatedAt)
	return s, err
}

// mapShelfError turns the bench's refusals into the portal's, in Portuguese.
//
// The bench speaks sentinels (`errs.ErrNotFound`, `shelf.ErrNotOwner`), not
// sentences, so this matches on the error and never on the message.
func mapShelfError(err error) error {
	switch {
	case errors.Is(err, shelf.ErrNoPrice):
		return invalid("defina o preço antes de anunciar")
	case errors.Is(err, shelf.ErrNotOwner):
		return invalid("esse item não é seu")
	case errors.Is(err, errs.ErrNotFound):
		return invalid("esse item não está mais na prateleira; recarregue a página")
	default:
		return err
	}
}

// lockShelfState serialises bench changes of one seller, with the same trick the
// shelf repo uses: an upsert that writes the row back to itself. `DO UPDATE` holds
// the row lock until the transaction ends; `DO NOTHING` does not lock anything when
// the row already exists, and a following SELECT would not either.
func lockShelfState(ctx context.Context, tx pgx.Tx, sellerUUID string) error {
	if _, err := tx.Exec(ctx, `
		INSERT INTO shop.shelf_state (seller_uuid, version, updated_at)
		VALUES ($1, 1, now())
		ON CONFLICT (seller_uuid) DO UPDATE
			SET updated_at = shop.shelf_state.updated_at`, sellerUUID); err != nil {
		return fmt.Errorf("lock shelf state %q: %w", sellerUUID, err)
	}
	return nil
}

// bumpChestVersion advances the chest version inside the caller's transaction.
func bumpChestVersion(ctx context.Context, tx pgx.Tx, playerUUID string) (int64, error) {
	var version int64
	err := tx.QueryRow(ctx, `
		INSERT INTO storage.virtual_state (player_uuid, version, updated_at)
		VALUES ($1, 1, now())
		ON CONFLICT (player_uuid) DO UPDATE
			SET version = storage.virtual_state.version + 1, updated_at = now()
		RETURNING version`, playerUUID).Scan(&version)
	if err != nil {
		return 0, fmt.Errorf("bump chest version: %w", err)
	}
	return version, nil
}

// bumpShelfVersion advances the bench version inside the caller's transaction.
func bumpShelfVersion(ctx context.Context, tx pgx.Tx, sellerUUID string) error {
	_, err := tx.Exec(ctx, `
		UPDATE shop.shelf_state SET version = version + 1, updated_at = now()
		WHERE seller_uuid = $1`, sellerUUID)
	if err != nil {
		return fmt.Errorf("bump shelf version: %w", err)
	}
	return nil
}
