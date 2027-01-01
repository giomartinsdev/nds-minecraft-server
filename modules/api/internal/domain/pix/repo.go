// Package pix moves coins between two wallets.
//
// ## Why this is not a shop purchase
//
// The shop charges ONE wallet and credits another as a side effect of an item
// changing hands. A Pix has no item: it is only money moving, so the two wallet
// updates are the whole operation and must be one transaction. A credit that
// fails after the debit would make the coins vanish; a debit that fails after
// the credit would mint them.
//
// ## Why the transfer id is the primary key
//
// A prompt answer is an HTTP request, and a client can retry it after a
// timeout. The id generated when the question was asked travels back in the
// answer, so the INSERT can claim it before touching a wallet. A second answer
// with the same id finds the row and moves nothing — the retry is safe.
//
// ## Why the wallets are locked in UUID order
//
// Two players can send to each other at the same time. Locking the sender and
// then the recipient in the order of the click would let A→B and B→A deadlock;
// sorting the two ids first gives both transactions the same lock order.
package pix

import (
	"context"
	"errors"
	"fmt"
	"sort"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Refusals the handler turns into a chat sentence. They are business answers,
// not infrastructure failures: the transfer rolled back and nothing moved.
var (
	ErrInvalidAmount = errors.New("pix: valor inválido")
	ErrSelfTransfer  = errors.New("pix: transferência para si mesmo")
	ErrInsufficient  = errors.New("pix: saldo insuficiente")
	ErrIDConflict    = errors.New("pix: id de transferência reutilizado")
)

// Transfer is one Pix: who sends, who receives, how much and under which
// idempotency id.
type Transfer struct {
	ID       string
	FromUUID string
	FromName string
	ToUUID   string
	ToName   string
	Amount   int64
}

// Receipt is what the wallets look like after the commit. The handler shows the
// sender's new balance, so the player does not need to open the sidebar.
type Receipt struct {
	FromBalance int64
	ToBalance   int64
	// Duplicate is true when this id had already moved the money. The answer is
	// still OK — the first attempt succeeded — but no second debit happened.
	Duplicate bool
}

// Repo is the Postgres side of the transfer.
type Repo struct {
	db *pgxpool.Pool
}

// NewRepo wires the pool.
func NewRepo(db *pgxpool.Pool) *Repo { return &Repo{db: db} }

// Balances returns the wallets of the ids that have a row. A player without a
// row is absent from the map, which the caller reads as zero — everybody starts
// at zero, and the Pix list should not invent a balance.
func (r *Repo) Balances(ctx context.Context, uuids []string) (map[string]int64, error) {
	out := make(map[string]int64, len(uuids))
	if len(uuids) == 0 {
		return out, nil
	}
	rows, err := r.db.Query(ctx,
		`SELECT player_uuid, balance FROM coins.wallets WHERE player_uuid = ANY($1)`, uuids)
	if err != nil {
		return nil, fmt.Errorf("read pix balances: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var uuid string
		var balance int64
		if err := rows.Scan(&uuid, &balance); err != nil {
			return nil, fmt.Errorf("read pix balance row: %w", err)
		}
		out[uuid] = balance
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

// Transfer moves Amount from one wallet to another in ONE transaction. The
// transfer row and both balance changes commit together or not at all.
func (r *Repo) Transfer(ctx context.Context, t Transfer) (Receipt, error) {
	if t.Amount <= 0 {
		return Receipt{}, ErrInvalidAmount
	}
	if t.FromUUID == "" || t.ToUUID == "" {
		return Receipt{}, ErrInvalidAmount
	}
	if t.FromUUID == t.ToUUID {
		return Receipt{}, ErrSelfTransfer
	}

	tx, err := r.db.Begin(ctx)
	if err != nil {
		return Receipt{}, fmt.Errorf("begin pix: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// Claim the id FIRST. It is both the record and the lock that makes a
	// retried answer harmless: a duplicate INSERT touches no wallet.
	tag, err := tx.Exec(ctx, `
		INSERT INTO coins.pix_transfers (id, from_uuid, from_name, to_uuid, to_name, amount)
		VALUES ($1, $2, $3, $4, $5, $6)
		ON CONFLICT (id) DO NOTHING`,
		t.ID, t.FromUUID, t.FromName, t.ToUUID, t.ToName, t.Amount)
	if err != nil {
		return Receipt{}, fmt.Errorf("record pix: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return r.duplicate(ctx, tx, t)
	}

	// Both wallets must exist before the lock. The sort is the deadlock guard:
	// A→B and B→A take the same rows in the same order.
	ids := []string{t.FromUUID, t.ToUUID}
	sort.Strings(ids)
	names := map[string]string{t.FromUUID: t.FromName, t.ToUUID: t.ToName}
	for _, id := range ids {
		if _, err := tx.Exec(ctx, `
			INSERT INTO coins.wallets (player_uuid, player_name)
			VALUES ($1, $2)
			ON CONFLICT (player_uuid) DO UPDATE
			SET player_name = CASE WHEN EXCLUDED.player_name <> ''
			                       THEN EXCLUDED.player_name
			                       ELSE coins.wallets.player_name END`,
			id, names[id]); err != nil {
			return Receipt{}, fmt.Errorf("ensure pix wallet: %w", err)
		}
	}
	rows, err := tx.Query(ctx, `
		SELECT player_uuid FROM coins.wallets
		WHERE player_uuid = ANY($1)
		ORDER BY player_uuid
		FOR UPDATE`, ids)
	if err != nil {
		return Receipt{}, fmt.Errorf("lock pix wallets: %w", err)
	}
	// Drain the rows: PostgreSQL locks them as it returns them, so closing the
	// cursor without reading would leave the second wallet unlocked.
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return Receipt{}, fmt.Errorf("lock pix wallet row: %w", err)
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return Receipt{}, err
	}

	// Debit first. The `balance >=` guard lives in the WHERE so the check and
	// the subtraction are one atomic statement — a read-then-write would let
	// two concurrent Pixes both pass the check and drive the balance negative.
	var fromBalance int64
	err = tx.QueryRow(ctx, `
		UPDATE coins.wallets SET balance = balance - $2, updated_at = now()
		WHERE player_uuid = $1 AND balance >= $2
		RETURNING balance`, t.FromUUID, t.Amount).Scan(&fromBalance)
	if errors.Is(err, pgx.ErrNoRows) {
		return Receipt{}, ErrInsufficient
	}
	if err != nil {
		return Receipt{}, fmt.Errorf("debit pix sender: %w", err)
	}

	var toBalance int64
	err = tx.QueryRow(ctx, `
		UPDATE coins.wallets SET balance = balance + $2, updated_at = now()
		WHERE player_uuid = $1
		RETURNING balance`, t.ToUUID, t.Amount).Scan(&toBalance)
	if err != nil {
		return Receipt{}, fmt.Errorf("credit pix recipient: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return Receipt{}, fmt.Errorf("commit pix: %w", err)
	}
	return Receipt{FromBalance: fromBalance, ToBalance: toBalance}, nil
}

// duplicate handles an id that is already in `coins.pix_transfers`. The row is only
// accepted when it describes the SAME transfer; an id reused for a different
// sender, recipient or amount is a conflict, not a retry.
func (r *Repo) duplicate(ctx context.Context, tx pgx.Tx, t Transfer) (Receipt, error) {
	var fromUUID, toUUID string
	var amount int64
	if err := tx.QueryRow(ctx, `
		SELECT from_uuid, to_uuid, amount FROM coins.pix_transfers WHERE id = $1`,
		t.ID).Scan(&fromUUID, &toUUID, &amount); err != nil {
		return Receipt{}, fmt.Errorf("read duplicate pix: %w", err)
	}
	if fromUUID != t.FromUUID || toUUID != t.ToUUID || amount != t.Amount {
		return Receipt{}, ErrIDConflict
	}

	var fromBalance, toBalance int64
	rows, err := tx.Query(ctx, `
		SELECT player_uuid, balance FROM coins.wallets WHERE player_uuid = ANY($1)`,
		[]string{t.FromUUID, t.ToUUID})
	if err != nil {
		return Receipt{}, fmt.Errorf("read duplicate balances: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var uuid string
		var balance int64
		if err := rows.Scan(&uuid, &balance); err != nil {
			return Receipt{}, err
		}
		switch uuid {
		case t.FromUUID:
			fromBalance = balance
		case t.ToUUID:
			toBalance = balance
		}
	}
	if err := rows.Err(); err != nil {
		return Receipt{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Receipt{}, fmt.Errorf("commit duplicate pix: %w", err)
	}
	return Receipt{FromBalance: fromBalance, ToBalance: toBalance, Duplicate: true}, nil
}
