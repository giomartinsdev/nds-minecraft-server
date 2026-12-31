package postgres

import (
	"context"
	"fmt"
	"strconv"

	"github.com/jackc/pgx/v5/pgxpool"
)

// ApplyDevBalance sets every existing wallet to exactly `amount`, ONCE.
//
// ## Why a marker and not an UPDATE on every boot
//
// The dev environment exists to try the menu with realistic money. Resetting
// the balances on every restart would undo the purchases a tester just made and
// make the shop impossible to exercise. The marker row makes the operation a
// one-time migration for the environment, like any other.
//
// It is NOT called in production: `DEV_SEED_BALANCE` is only set in the dev
// deployment. New players still receive the normal first-join bonus.
func ApplyDevBalance(ctx context.Context, pool *pgxpool.Pool, amount int64) (bool, error) {
	if amount <= 0 {
		return false, nil
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		return false, fmt.Errorf("begin dev balance: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	tag, err := tx.Exec(ctx, `
		INSERT INTO ops.dev_bootstrap (key, value)
		VALUES ('wallet_balance', $1)
		ON CONFLICT (key) DO NOTHING`, strconv.FormatInt(amount, 10))
	if err != nil {
		return false, fmt.Errorf("claim dev balance marker: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return false, nil
	}
	// Everyone who already has a wallet is treated as having received the
	// welcome bonus: otherwise the next join would credit another 100 on top of
	// the balance this bootstrap just pinned, and dev would stop being exact.
	// The ON CONFLICT keeps real grants (and their amounts) untouched.
	if _, err := tx.Exec(ctx, `
		INSERT INTO coins.welcome_bonuses (player_uuid, amount)
		SELECT player_uuid, $1 FROM coins.wallets
		ON CONFLICT (player_uuid) DO NOTHING`, amount); err != nil {
		return false, fmt.Errorf("mark dev welcome bonuses: %w", err)
	}
	if _, err := tx.Exec(ctx,
		`UPDATE coins.wallets SET balance = $1, updated_at = now()`, amount); err != nil {
		return false, fmt.Errorf("set dev balances: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return false, fmt.Errorf("commit dev balance: %w", err)
	}
	return true, nil
}
