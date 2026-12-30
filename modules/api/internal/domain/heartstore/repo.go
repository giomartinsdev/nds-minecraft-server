// Package heartstore persists what the NDSHearts plugin owns.
//
// ## Why this exists, given that the plugin is the source of truth
//
// The plugin still decides every rule: who owns a heart, how much progress a
// player has, when an ability is ready. This package is a DUMB MIRROR — the
// plugin sends "kind X now belongs to uuid Y" and the row is written. The menu
// layer never reads these tables; the collection portrait keeps coming from the
// plugin in every request. That is what avoids a second copy disagreeing with
// the first the moment a heart is stolen.
//
// ## Why the game server needs HTTP and not a direct Postgres connection
//
// The server can run outside the cluster (EnxadaHost) and cannot resolve
// `postgres-dev.persistence-dev.svc.cluster.local`. The public API is the bridge;
// the database remains one, and the ownership rule (one row per kind) remains a
// primary key.
package heartstore

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// MaxTransfers is how many times a heart may change hands during the current
// ownership before it can only be released back to the world.
//
// The limit is a rule of the mechanic: after five trades a heart becomes
// untradeable for the current owner; releasing it returns it to the pool with a
// fresh 0/5 counter for whoever conquers it next. There is no crafting path
// anymore, so resetting cannot launder a retired heart back into the market.
const MaxTransfers = 5

// Owner is one heart and who holds it. `Owner` is a uuid in text form because
// the plugin speaks strings and the JSON never needs the binary form.
type Owner struct {
	Kind       string    `json:"kind"`
	Owner      string    `json:"owner"`
	AcquiredAt time.Time `json:"acquired_at"`
	// Transfers is how many times this ownership already changed hands. It
	// resets to zero when the heart returns to the pool.
	Transfers int `json:"transfers"`
}

// Transfer is the durable trade counter of one currently owned heart. It is
// listed apart from the owners because the API can query it directly, but a
// heart returned to the pool has its counter reset and is not listed here.
type Transfer struct {
	Kind      string `json:"kind"`
	Transfers int    `json:"transfers"`
}

// Progress is how far one player is towards conquering one heart.
type Progress struct {
	UUID     string `json:"uuid"`
	Kind     string `json:"kind"`
	Progress int    `json:"progress"`
}

// Cooldown is one ability and the instant it is ready again (epoch ms; 0 =
// ready). The plugin loads every row of a player on join so an ability use never
// blocks the game thread on a network read.
type Cooldown struct {
	Ability string `json:"ability"`
	ReadyAt int64  `json:"ready_at"`
}

// Repo is the Postgres side. It is stateless; every method is one statement or
// one short transaction.
type Repo struct {
	pool *pgxpool.Pool
}

func NewRepo(pool *pgxpool.Pool) *Repo {
	return &Repo{pool: pool}
}

// Owners lists every heart. The catalog is bounded by the config (dozens), so
// loading it whole on boot is cheap by construction.
func (r *Repo) Owners(ctx context.Context) ([]Owner, error) {
	rows, err := r.pool.Query(ctx, `
		select o.kind, o.owner::text, o.acquired_at, coalesce(t.transfers, o.transfers)
		from nds_hearts_owners o
		left join nds_hearts_transfers t on t.kind = o.kind
		order by o.kind`)
	if err != nil {
		return nil, fmt.Errorf("list heart owners: %w", err)
	}
	defer rows.Close()

	out := make([]Owner, 0)
	for rows.Next() {
		var o Owner
		if err := rows.Scan(&o.Kind, &o.Owner, &o.AcquiredAt, &o.Transfers); err != nil {
			return nil, fmt.Errorf("scan heart owner: %w", err)
		}
		out = append(out, o)
	}
	return out, rows.Err()
}

// Transfers lists the non-zero trade counter of currently owned hearts. The jar
// loads this on boot to know how many trades each ownership already spent; a
// heart returned to the pool has no row here because its cycle reset to 0.
func (r *Repo) Transfers(ctx context.Context) ([]Transfer, error) {
	rows, err := r.pool.Query(ctx, `
		select t.kind, t.transfers
		from nds_hearts_transfers t
		join nds_hearts_owners o on o.kind = t.kind
		where t.transfers > 0
		order by t.kind`)
	if err != nil {
		return nil, fmt.Errorf("list heart transfers: %w", err)
	}
	defer rows.Close()

	out := make([]Transfer, 0)
	for rows.Next() {
		var t Transfer
		if err := rows.Scan(&t.Kind, &t.Transfers); err != nil {
			return nil, fmt.Errorf("scan heart transfers: %w", err)
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// OwnerOf answers who holds one heart and how many trades it already went
// through. The shop reads it before selling a listing, so a heart that left the
// seller's hands while the advert was up cannot be sold to someone else.
func (r *Repo) OwnerOf(ctx context.Context, kind string) (Owner, bool, error) {
	var o Owner
	err := r.pool.QueryRow(ctx, `
		select o.kind, o.owner::text, o.acquired_at, coalesce(t.transfers, o.transfers)
		from nds_hearts_owners o
		left join nds_hearts_transfers t on t.kind = o.kind
		where o.kind = $1`, kind).Scan(&o.Kind, &o.Owner, &o.AcquiredAt, &o.Transfers)
	if errors.Is(err, pgx.ErrNoRows) {
		return Owner{}, false, nil
	}
	if err != nil {
		return Owner{}, false, fmt.Errorf("read heart owner %q: %w", kind, err)
	}
	return o, true, nil
}

// PutOwner assigns the heart, taking it from whoever had it. The upsert is the
// admin transfer; the plugin's `grant` (which refuses to take from someone) is
// decided in the jar before it calls here.
//
// `transfers` is written by the jar, which owns the counter: a donation or a sale
// increments it and a fresh acquisition sends 0. Both tables are overwritten
// with that value because the counter belongs to the current ownership cycle;
// returning to the pool resets it. The column in `nds_hearts_owners` stays as a
// compatibility mirror for the jar's direct-JDBC mode and for the schema
// backfill.
func (r *Repo) PutOwner(ctx context.Context, kind, owner string, transfers int) error {
	if transfers < 0 {
		transfers = 0
	}
	if transfers > MaxTransfers {
		transfers = MaxTransfers
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin put heart owner %q: %w", kind, err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(ctx, `
		insert into nds_hearts_owners (kind, owner, transfers)
		values ($1, $2::uuid, $3)
		on conflict (kind) do update
		  set owner = excluded.owner,
		      transfers = excluded.transfers,
		      acquired_at = now()`, kind, owner, transfers); err != nil {
		return fmt.Errorf("put heart owner %q: %w", kind, err)
	}
	if _, err := tx.Exec(ctx, `
		insert into nds_hearts_transfers (kind, transfers)
		values ($1, $2)
		on conflict (kind) do update
		  set transfers = excluded.transfers`,
		kind, transfers); err != nil {
		return fmt.Errorf("put heart transfers %q: %w", kind, err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit put heart owner %q: %w", kind, err)
	}
	return nil
}

// DeleteOwner removes the heart only if the caller is its real owner and resets
// its trade counter in the same transaction. The guard is in the WHERE of the
// delete, not in a read-then-write: two clicks racing must not remove somebody
// else's heart or clear another player's trade cycle.
func (r *Repo) DeleteOwner(ctx context.Context, kind, owner string) (bool, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return false, fmt.Errorf("begin delete heart owner %q: %w", kind, err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	tag, err := tx.Exec(ctx, `
		delete from nds_hearts_owners
		where kind = $1 and owner = $2::uuid`, kind, owner)
	if err != nil {
		return false, fmt.Errorf("delete heart owner %q: %w", kind, err)
	}
	deleted := tag.RowsAffected() > 0
	if deleted {
		if _, err := tx.Exec(ctx, `
			delete from nds_hearts_transfers
			where kind = $1`, kind); err != nil {
			return false, fmt.Errorf("reset heart transfers %q: %w", kind, err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return false, fmt.Errorf("commit delete heart owner %q: %w", kind, err)
	}
	return deleted, nil
}

// DeleteOwners removes every heart of one player — the admin "take all" — and
// resets each returned heart's trade counter in the same transaction.
func (r *Repo) DeleteOwners(ctx context.Context, owner string) (int64, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return 0, fmt.Errorf("begin delete heart owners of %q: %w", owner, err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	rows, err := tx.Query(ctx, `
		delete from nds_hearts_owners
		where owner = $1::uuid
		returning kind`, owner)
	if err != nil {
		return 0, fmt.Errorf("delete heart owners of %q: %w", owner, err)
	}
	kinds := make([]string, 0)
	for rows.Next() {
		var kind string
		if err := rows.Scan(&kind); err != nil {
			rows.Close()
			return 0, fmt.Errorf("scan deleted heart kind of %q: %w", owner, err)
		}
		kinds = append(kinds, kind)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, fmt.Errorf("iterate deleted hearts of %q: %w", owner, err)
	}
	if len(kinds) > 0 {
		if _, err := tx.Exec(ctx, `
			delete from nds_hearts_transfers
			where kind = any($1::text[])`, kinds); err != nil {
			return 0, fmt.Errorf("reset heart transfers of %q: %w", owner, err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, fmt.Errorf("commit delete heart owners of %q: %w", owner, err)
	}
	return int64(len(kinds)), nil
}

// Progress lists one player's progress. Called on join, so the plugin never
// does a synchronous read on the game thread.
func (r *Repo) Progress(ctx context.Context, id string) ([]Progress, error) {
	rows, err := r.pool.Query(ctx, `
		select uuid::text, kind, progress
		from nds_hearts_progress
		where uuid = $1::uuid
		order by kind`, id)
	if err != nil {
		return nil, fmt.Errorf("list heart progress of %q: %w", id, err)
	}
	defer rows.Close()

	out := make([]Progress, 0)
	for rows.Next() {
		var p Progress
		if err := rows.Scan(&p.UUID, &p.Kind, &p.Progress); err != nil {
			return nil, fmt.Errorf("scan heart progress: %w", err)
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (r *Repo) PutProgress(ctx context.Context, id, kind string, value int) error {
	_, err := r.pool.Exec(ctx, `
		insert into nds_hearts_progress (uuid, kind, progress)
		values ($1::uuid, $2, $3)
		on conflict (uuid, kind) do update set progress = excluded.progress`,
		id, kind, value)
	if err != nil {
		return fmt.Errorf("put heart progress of %q/%q: %w", id, kind, err)
	}
	return nil
}

func (r *Repo) DeleteProgressKind(ctx context.Context, id, kind string) error {
	_, err := r.pool.Exec(ctx, `
		delete from nds_hearts_progress
		where uuid = $1::uuid and kind = $2`, id, kind)
	if err != nil {
		return fmt.Errorf("delete heart progress of %q/%q: %w", id, kind, err)
	}
	return nil
}

func (r *Repo) DeleteProgress(ctx context.Context, id string) error {
	_, err := r.pool.Exec(ctx, `
		delete from nds_hearts_progress
		where uuid = $1::uuid`, id)
	if err != nil {
		return fmt.Errorf("delete heart progress of %q: %w", id, err)
	}
	return nil
}

// Cooldowns lists every ability cooldown of one player. Called on join: the
// plugin then answers every ability use from memory, never from the network.
func (r *Repo) Cooldowns(ctx context.Context, id string) ([]Cooldown, error) {
	rows, err := r.pool.Query(ctx, `
		select ability, ready_at
		from nds_hearts_cooldowns
		where uuid = $1::uuid
		order by ability`, id)
	if err != nil {
		return nil, fmt.Errorf("list heart cooldowns of %q: %w", id, err)
	}
	defer rows.Close()

	out := make([]Cooldown, 0)
	for rows.Next() {
		var c Cooldown
		if err := rows.Scan(&c.Ability, &c.ReadyAt); err != nil {
			return nil, fmt.Errorf("scan heart cooldown: %w", err)
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// Cooldown answers when the ability is ready again (epoch ms; 0 = ready). The
// plugin copies the whole table for a player on join, so this is only the
// recovery path for a missing row.
func (r *Repo) Cooldown(ctx context.Context, id, ability string) (int64, error) {
	var ready int64
	err := r.pool.QueryRow(ctx, `
		select ready_at from nds_hearts_cooldowns
		where uuid = $1::uuid and ability = $2`, id, ability).Scan(&ready)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("read heart cooldown of %q/%q: %w", id, ability, err)
	}
	return ready, nil
}

func (r *Repo) PutCooldown(ctx context.Context, id, ability string, readyAt int64) error {
	_, err := r.pool.Exec(ctx, `
		insert into nds_hearts_cooldowns (uuid, ability, ready_at)
		values ($1::uuid, $2, $3)
		on conflict (uuid, ability) do update set ready_at = excluded.ready_at`,
		id, ability, readyAt)
	if err != nil {
		return fmt.Errorf("put heart cooldown of %q/%q: %w", id, ability, err)
	}
	return nil
}
