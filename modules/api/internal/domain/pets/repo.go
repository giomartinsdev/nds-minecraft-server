package pets

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/shared/errs"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/shared/ui"
)

var (
	ErrUnknownSpecies    = errors.New("pets: espécie desconhecida")
	ErrSpeciesDisabled   = errors.New("pets: espécie desativada")
	ErrInsufficientFunds = errors.New("pets: saldo insuficiente")
	ErrPurchaseNotFound  = errors.New("pets: compra não encontrada")
	ErrInvalidPrice      = errors.New("pets: preço inválido")
)

// Entry is one species as configured for the NDS shop.
type Entry struct {
	ID                 string
	DisplayName        string
	Description        string
	AbilityDescription string
	Price              int64
	Enabled            bool
	SortOrder          int
}

// Purchase is one charged pet purchase awaiting delivery confirmation.
type Purchase struct {
	ID         string
	PlayerUUID string
	PlayerName string
	Species    string
	Price      int64
	Status     string
}

// Repo owns the pet catalog, the purchase records and the wallet debit/refund.
type Repo struct {
	db *pgxpool.Pool
}

func NewRepo(db *pgxpool.Pool) *Repo { return &Repo{db: db} }

// Catalog returns every configured species in display order.
func (r *Repo) Catalog(ctx context.Context) ([]Entry, error) {
	rows, err := r.db.Query(ctx, `
		SELECT id, display_name, description, ability_description, price, enabled, sort_order
		FROM pets.species
		ORDER BY sort_order, id`)
	if err != nil {
		return nil, fmt.Errorf("read pet catalog: %w", err)
	}
	defer rows.Close()
	var out []Entry
	for rows.Next() {
		var entry Entry
		if err := rows.Scan(&entry.ID, &entry.DisplayName, &entry.Description,
			&entry.AbilityDescription, &entry.Price, &entry.Enabled, &entry.SortOrder); err != nil {
			return nil, fmt.Errorf("scan pet catalog: %w", err)
		}
		out = append(out, entry)
	}
	return out, rows.Err()
}

// Entry reads one species.
func (r *Repo) Entry(ctx context.Context, id string) (Entry, error) {
	return entryIn(ctx, r.db, id)
}

type queryRower interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

func entryIn(ctx context.Context, q queryRower, id string) (Entry, error) {
	var entry Entry
	err := q.QueryRow(ctx, `
		SELECT id, display_name, description, ability_description, price, enabled, sort_order
		FROM pets.species WHERE id = $1`, id).Scan(
		&entry.ID, &entry.DisplayName, &entry.Description, &entry.AbilityDescription,
		&entry.Price, &entry.Enabled, &entry.SortOrder)
	if errors.Is(err, pgx.ErrNoRows) {
		return Entry{}, errs.ErrNotFound
	}
	if err != nil {
		return Entry{}, fmt.Errorf("read pet species: %w", err)
	}
	return entry, nil
}

// SetPrice updates the price of a configured species.
func (r *Repo) SetPrice(ctx context.Context, id string, price int64) error {
	if price < 0 || price > 1_000_000_000 {
		return ErrInvalidPrice
	}
	tag, err := r.db.Exec(ctx, `
		UPDATE pets.species SET price = $2, updated_at = now()
		WHERE id = $1`, id, price)
	if err != nil {
		return fmt.Errorf("set pet price: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return errs.ErrNotFound
	}
	return nil
}

// SetEnabled turns a configured species on or off in the shop.
func (r *Repo) SetEnabled(ctx context.Context, id string, enabled bool) error {
	tag, err := r.db.Exec(ctx, `
		UPDATE pets.species SET enabled = $2, updated_at = now()
		WHERE id = $1`, id, enabled)
	if err != nil {
		return fmt.Errorf("set pet enabled: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return errs.ErrNotFound
	}
	return nil
}

// WalletBalance reads the player's current NDSCoin balance (0 when no wallet).
func (r *Repo) WalletBalance(ctx context.Context, playerUUID string) (int64, error) {
	var balance int64
	err := r.db.QueryRow(ctx,
		`SELECT balance FROM coins.wallets WHERE player_uuid = $1`, playerUUID).Scan(&balance)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("read wallet: %w", err)
	}
	return balance, nil
}

// Purchase charges the species price and records a pending purchase in the same
// transaction. The guarded UPDATE is the lock: two purchases cannot both pass
// with money that only covers one.
func (r *Repo) Purchase(ctx context.Context, player ui.Player, species string) (Purchase, int64, int64, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return Purchase{}, 0, 0, fmt.Errorf("begin pet purchase: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	entry, err := entryIn(ctx, tx, species)
	if errors.Is(err, errs.ErrNotFound) {
		return Purchase{}, 0, 0, ErrUnknownSpecies
	}
	if err != nil {
		return Purchase{}, 0, 0, err
	}
	if !entry.Enabled {
		return Purchase{}, 0, 0, ErrSpeciesDisabled
	}

	purchase := Purchase{
		ID:         uuid.NewString(),
		PlayerUUID: player.UUID,
		PlayerName: player.Name,
		Species:    entry.ID,
		Price:      entry.Price,
		Status:     "pending",
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO pets.purchases (id, player_uuid, player_name, species, price, status)
		VALUES ($1, $2, $3, $4, $5, 'pending')`,
		purchase.ID, purchase.PlayerUUID, purchase.PlayerName,
		purchase.Species, purchase.Price); err != nil {
		return Purchase{}, 0, 0, fmt.Errorf("record pet purchase: %w", err)
	}

	tag, err := tx.Exec(ctx, `
		UPDATE coins.wallets
		SET balance = balance - $2,
		    player_name = $3,
		    updated_at = now()
		WHERE player_uuid = $1 AND balance >= $2`,
		player.UUID, entry.Price, player.Name)
	if err != nil {
		return Purchase{}, 0, 0, fmt.Errorf("charge pet purchase: %w", err)
	}
	if tag.RowsAffected() == 0 {
		balance, readErr := balanceIn(ctx, tx, player.UUID)
		if readErr != nil {
			return Purchase{}, 0, 0, readErr
		}
		return Purchase{}, balance, entry.Price, ErrInsufficientFunds
	}
	balance, err := balanceIn(ctx, tx, player.UUID)
	if err != nil {
		return Purchase{}, 0, 0, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Purchase{}, 0, 0, fmt.Errorf("commit pet purchase: %w", err)
	}
	return purchase, balance, entry.Price, nil
}

func balanceIn(ctx context.Context, tx pgx.Tx, playerUUID string) (int64, error) {
	var balance int64
	err := tx.QueryRow(ctx,
		`SELECT balance FROM coins.wallets WHERE player_uuid = $1`, playerUUID).Scan(&balance)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("read wallet: %w", err)
	}
	return balance, nil
}

// MarkDelivered confirms the FMM grant. Idempotent: an already-delivered or
// refunded purchase is left untouched and returns false.
func (r *Repo) MarkDelivered(ctx context.Context, id string) (Purchase, bool, error) {
	var purchase Purchase
	err := r.db.QueryRow(ctx, `
		SELECT id, player_uuid, player_name, species, price, status
		FROM pets.purchases WHERE id = $1`, id).Scan(
		&purchase.ID, &purchase.PlayerUUID, &purchase.PlayerName,
		&purchase.Species, &purchase.Price, &purchase.Status)
	if errors.Is(err, pgx.ErrNoRows) {
		return Purchase{}, false, ErrPurchaseNotFound
	}
	if err != nil {
		return Purchase{}, false, fmt.Errorf("read pet purchase: %w", err)
	}
	if purchase.Status != "pending" {
		return purchase, false, nil
	}
	tag, err := r.db.Exec(ctx, `
		UPDATE pets.purchases SET status = 'delivered', updated_at = now()
		WHERE id = $1 AND status = 'pending'`, id)
	if err != nil {
		return Purchase{}, false, fmt.Errorf("mark pet delivered: %w", err)
	}
	return purchase, tag.RowsAffected() > 0, nil
}

// Refund reverses a pending purchase and credits the wallet back. Idempotent:
// a purchase that was already delivered or refunded is left untouched.
func (r *Repo) Refund(ctx context.Context, id string) (Purchase, bool, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return Purchase{}, false, fmt.Errorf("begin pet refund: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var purchase Purchase
	err = tx.QueryRow(ctx, `
		SELECT id, player_uuid, player_name, species, price, status
		FROM pets.purchases WHERE id = $1 FOR UPDATE`, id).Scan(
		&purchase.ID, &purchase.PlayerUUID, &purchase.PlayerName,
		&purchase.Species, &purchase.Price, &purchase.Status)
	if errors.Is(err, pgx.ErrNoRows) {
		return Purchase{}, false, ErrPurchaseNotFound
	}
	if err != nil {
		return Purchase{}, false, fmt.Errorf("read pet purchase: %w", err)
	}
	if purchase.Status != "pending" {
		return purchase, false, nil
	}
	if _, err := tx.Exec(ctx, `
		UPDATE pets.purchases SET status = 'refunded', updated_at = now()
		WHERE id = $1`, id); err != nil {
		return Purchase{}, false, fmt.Errorf("mark pet refunded: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO coins.wallets (player_uuid, player_name, balance)
		VALUES ($1, $2, $3)
		ON CONFLICT (player_uuid) DO UPDATE
		SET balance = coins.wallets.balance + EXCLUDED.balance,
		    player_name = EXCLUDED.player_name,
		    updated_at = now()`,
		purchase.PlayerUUID, purchase.PlayerName, purchase.Price); err != nil {
		return Purchase{}, false, fmt.Errorf("refund pet wallet: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return Purchase{}, false, fmt.Errorf("commit pet refund: %w", err)
	}
	return purchase, true, nil
}
