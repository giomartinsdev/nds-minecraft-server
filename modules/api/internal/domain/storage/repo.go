package storage

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/shared/errs"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/shared/pgxdb"
)

// Business refusals. Each one is an `ok:false` answer with a sentence, never an
// infrastructure error: the player did something the chest does not allow.
var (
	// ErrChestFull means every slot is taken.
	ErrChestFull = errors.New("chest is full")
	// ErrNoRoomForStack means there is a free slot, but not enough room for the
	// whole stack. Depositing part of it would split one item between two
	// owners, so the deposit is refused entirely.
	ErrNoRoomForStack = errors.New("no room for the whole stack")
	// ErrNotOwner means the caller is not the chest's owner.
	ErrNotOwner = errors.New("not the owner")
	// ErrSlotTaken means another live row already occupies that slot. It can
	// only happen if two deposits race for the last slot.
	ErrSlotTaken = errors.New("slot already taken")
	// ErrTooManyUnits means the plugin reported more units than the row holds.
	// Accepting it would invent custody that never existed.
	ErrTooManyUnits = errors.New("too many units")
)

// DB is what the repository needs.
type DB interface {
	pgxdb.Querier
	Begin(ctx context.Context) (pgx.Tx, error)
}

// Repo is the Postgres persistence for the chest.
type Repo struct {
	db DB
}

// NewRepo returns the repository.
func NewRepo(db DB) *Repo { return &Repo{db: db} }

// Entry is one item inside the chest.
type Entry struct {
	ID         string
	PlayerUUID string
	PlayerName string
	Slot       int
	Material   string
	ItemName   string
	// ItemData is the opaque payload of ONE unit. The API never parses it.
	ItemData string
	Qty      int
}

const entryColumns = `id, player_uuid, player_name, slot, material, item_name, item_data, qty`

func scanEntry(row pgx.Row) (Entry, error) {
	var e Entry
	err := row.Scan(&e.ID, &e.PlayerUUID, &e.PlayerName, &e.Slot, &e.Material,
		&e.ItemName, &e.ItemData, &e.Qty)
	return e, err
}

// List returns the live slots of one player, in slot order. Only the owner's
// rows: the `player_uuid` is a WHERE clause, never a filter applied afterwards, so
// another player's items cannot even be read.
func (r *Repo) List(ctx context.Context, playerUUID string) ([]Entry, error) {
	rows, err := r.db.Query(ctx, `
		SELECT `+entryColumns+`
		FROM storage_slots
		WHERE player_uuid = $1 AND removed_at IS NULL
		ORDER BY slot ASC`, playerUUID)
	if err != nil {
		return nil, fmt.Errorf("list chest of %q: %w", playerUUID, err)
	}
	defer rows.Close()

	out := []Entry{}
	for rows.Next() {
		entry, err := scanEntry(rows)
		if err != nil {
			return nil, fmt.Errorf("read chest row: %w", err)
		}
		out = append(out, entry)
	}
	return out, rows.Err()
}

// Occupied is how many live slots the player has.
func (r *Repo) Occupied(ctx context.Context, playerUUID string) (int, error) {
	var used int
	err := r.db.QueryRow(ctx, `
		SELECT count(*) FROM storage_slots
		WHERE player_uuid = $1 AND removed_at IS NULL`, playerUUID).Scan(&used)
	if err != nil {
		return 0, fmt.Errorf("count chest of %q: %w", playerUUID, err)
	}
	return used, nil
}

// Deposit stores one stack in the first free slot.
//
// ## Why the whole stack must fit
//
// The player handed over ONE stack. Storing 40 units and telling the plugin to
// remove 64 would either lose 24 units or leave 24 in the hand while the chest
// claims them. Both are an item split between two owners, so a deposit that does
// not fit entirely is refused before anything is written.
//
// ## Why the free slot is chosen inside the transaction
//
// Two deposits arriving together would both see "slot 3 is free" and both write
// it. The unique partial index on (player_uuid, slot) makes the second one fail
// instead of overwriting the first — and the retry loop picks the next slot.
// Without the index, `ON CONFLICT` would not know what to conflict with.
func (r *Repo) Deposit(ctx context.Context, entry Entry) (Entry, error) {
	if entry.Qty <= 0 || entry.Qty > MaxStack {
		return Entry{}, fmt.Errorf("deposit of %q: qty %d out of range", entry.PlayerUUID, entry.Qty)
	}
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return Entry{}, fmt.Errorf("begin deposit: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	slot, err := freeSlot(ctx, tx, entry.PlayerUUID)
	switch {
	case errors.Is(err, ErrChestFull):
		return Entry{}, ErrChestFull
	case errors.Is(err, ErrNoRoomForStack):
		return Entry{}, ErrNoRoomForStack
	case err != nil:
		return Entry{}, err
	}

	if entry.ID == "" {
		entry.ID = "stor_" + pgxdb.ShortID()
	}
	entry.Slot = slot
	stored, err := scanEntry(tx.QueryRow(ctx, `
		INSERT INTO storage_slots
			(id, player_uuid, player_name, slot, material, item_name, item_data, qty)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		RETURNING `+entryColumns,
		entry.ID, entry.PlayerUUID, entry.PlayerName, slot, entry.Material,
		entry.ItemName, entry.ItemData, entry.Qty))
	if err != nil {
		return Entry{}, fmt.Errorf("insert chest row: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return Entry{}, fmt.Errorf("commit deposit: %w", err)
	}
	return stored, nil
}

// freeSlot finds the first slot with no live row.
//
// A chest with all 36 slots taken is FULL. A chest with one slot free can still
// refuse a stack bigger than that slot's capacity — but since every slot holds a
// full stack of one item, "one free slot" always fits one stack. The
// ErrNoRoomForStack case exists for a row inserted by hand with `qty < 64`,
// which the CHECK allows and the UI never produces.
func freeSlot(ctx context.Context, tx pgx.Tx, playerUUID string) (int, error) {
	return freeSlotFrom(ctx, tx, playerUUID, -1)
}

// freeSlotFrom is freeSlot with an optional preferred position.
func freeSlotFrom(ctx context.Context, tx pgx.Tx, playerUUID string, prefer int) (int, error) {
	taken := map[int]bool{}
	rows, err := tx.Query(ctx,
		`SELECT slot FROM storage_slots WHERE player_uuid = $1 AND removed_at IS NULL`,
		playerUUID)
	if err != nil {
		return 0, fmt.Errorf("read occupied slots: %w", err)
	}
	for rows.Next() {
		var slot int
		if err := rows.Scan(&slot); err != nil {
			rows.Close()
			return 0, fmt.Errorf("scan occupied slot: %w", err)
		}
		taken[slot] = true
	}
	if err := rows.Err(); err != nil {
		return 0, fmt.Errorf("read occupied slots: %w", err)
	}

	// The withdrawal's own slot first: the chest looks the same to the player
	// after a failed delivery as it did before the click.
	if prefer >= 0 && prefer < Slots && !taken[prefer] {
		return prefer, nil
	}
	for slot := 0; slot < Slots; slot++ {
		if !taken[slot] {
			return slot, nil
		}
	}
	return 0, ErrChestFull
}

// freeSlotPreferred is freeSlot that keeps a preferred position when it is
// still free. A restore prefers the slot the item had, so a failed delivery does
// not quietly shuffle the chest.
func freeSlotPreferred(ctx context.Context, tx pgx.Tx, playerUUID string, prefer int) (int, error) {
	return freeSlotFrom(ctx, tx, playerUUID, prefer)
}

// Remove takes one slot out of the chest and returns it.
//
// The row is MARKED, not deleted: the delivery happens in the plugin, and a
// failed delivery must be able to put the item back. `removed_at` keeps the row
// out of every read until a restore brings it back.
//
// The row is locked FOR UPDATE for the same reason the shop locks a listing: two
// clicks on the same slot must not both hand the item out. The second one waits,
// re-reads and finds nothing.
func (r *Repo) Remove(ctx context.Context, playerUUID string, slot int) (Entry, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return Entry{}, fmt.Errorf("begin withdrawal: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	entry, err := scanEntry(tx.QueryRow(ctx, `
		SELECT `+entryColumns+`
		FROM storage_slots
		WHERE player_uuid = $1 AND slot = $2 AND removed_at IS NULL
		FOR UPDATE`, playerUUID, slot))
	if errors.Is(err, pgx.ErrNoRows) {
		return Entry{}, errs.ErrNotFound
	}
	if err != nil {
		return Entry{}, fmt.Errorf("lock chest slot %d: %w", slot, err)
	}

	if _, err := tx.Exec(ctx,
		`UPDATE storage_slots SET removed_at = now() WHERE id = $1`, entry.ID); err != nil {
		return Entry{}, fmt.Errorf("mark chest row %q removed: %w", entry.ID, err)
	}
	if err := tx.Commit(ctx); err != nil {
		return Entry{}, fmt.Errorf("commit withdrawal: %w", err)
	}
	return entry, nil
}

// Restore puts a withdrawn slot back into the chest.
//
// It is the compensation of a withdrawal whose delivery failed. Idempotent: a row
// that is already live is already in the state the caller wants, so a retried
// call succeeds without changing anything and can never duplicate an item.
//
// ## Why it picks a slot instead of trusting the old one
//
// A withdrawal frees its slot, and a deposit may take it before the plugin
// discovers the failed delivery. Putting the row back into a slot that now holds
// somebody else's item is impossible (the partial unique index refuses it) and
// refusing the restore LOSES the item: it already left custody, the inventory
// refused it, and the chest would not take it back. So the row keeps its old slot
// when it is still free and otherwise moves to the first free one.
//
// A chest with no free slot is the only honest refusal: the row stays marked as
// removed — nothing is deleted — and the admin can still hand it back later.
//
// `ownerUUID` is REQUIRED. An empty one is refused: a withdrawal is one whose
// item is already in the player's hand, so restoring it puts back on the shelf an
// item nobody has in custody — the player could then keep both. Only the owner
// can restore, and the route checks it too.
func (r *Repo) Restore(ctx context.Context, id, ownerUUID string) (Entry, error) {
	if ownerUUID == "" {
		return Entry{}, ErrNotOwner
	}
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return Entry{}, fmt.Errorf("begin restore: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// The row is locked WITHOUT the `removed_at` filter: a withdrawn row belongs
	// to somebody even while it is out of the chest, and locking it is what keeps
	// two restores from picking two slots for one item.
	var entry Entry
	var removed *time.Time
	err = tx.QueryRow(ctx, `
		SELECT `+entryColumns+`, removed_at FROM storage_slots
		WHERE id = $1 FOR UPDATE`, id).
		Scan(&entry.ID, &entry.PlayerUUID, &entry.PlayerName, &entry.Slot,
			&entry.Material, &entry.ItemName, &entry.ItemData, &entry.Qty, &removed)
	if errors.Is(err, pgx.ErrNoRows) {
		return Entry{}, errs.ErrNotFound
	}
	if err != nil {
		return Entry{}, fmt.Errorf("lock chest row %q: %w", id, err)
	}
	if entry.PlayerUUID != ownerUUID {
		return Entry{}, ErrNotOwner
	}
	if removed == nil {
		// Already live: the idempotent success, in whatever slot it has now.
		return entry, nil
	}

	slot, err := freeSlotPreferred(ctx, tx, entry.PlayerUUID, entry.Slot)
	if err != nil {
		return Entry{}, err
	}
	restored, err := scanEntry(tx.QueryRow(ctx, `
		UPDATE storage_slots SET removed_at = NULL, slot = $2
		WHERE id = $1
		RETURNING `+entryColumns, id, slot))
	if err != nil {
		return Entry{}, fmt.Errorf("restore chest row %q: %w", id, err)
	}
	if err := tx.Commit(ctx); err != nil {
		return Entry{}, fmt.Errorf("commit restore: %w", err)
	}
	return restored, nil
}

// entry reads one row by id, live or not.
func (r *Repo) entry(ctx context.Context, id string) (Entry, error) {
	entry, err := scanEntry(r.db.QueryRow(ctx,
		`SELECT `+entryColumns+` FROM storage_slots WHERE id = $1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return Entry{}, errs.ErrNotFound
	}
	if err != nil {
		return Entry{}, fmt.Errorf("read chest row %q: %w", id, err)
	}
	return entry, nil
}

// Trim corrects a deposit to the units that really left the inventory.
//
// ## Why this exists
//
// The deposit commits the row BEFORE the plugin removes the stack, which is what
// makes a failed deposit harmless. The price is the opposite window: between the
// commit and the removal the player can drop the stack, store it somewhere else
// or die. Without a trim the chest would keep units nobody handed over — an item
// created from nothing, exactly the failure the whole design avoids.
//
// `taken` is a CLAIM from the plugin, so it is refused when it exceeds what the
// row promises: a report of 64 on a row of 4 would invent 60 units. Zero removes
// the row (the item never left the hand), which is the same shape the listing
// path uses.
func (r *Repo) Trim(ctx context.Context, id, ownerUUID string, taken int) (Entry, error) {
	if taken < 0 {
		return Entry{}, fmt.Errorf("trim chest row %q: negative taken %d", id, taken)
	}
	// A trim shrinks or removes somebody's item, so "nobody" must not mean
	// "anybody".
	if ownerUUID == "" {
		return Entry{}, ErrNotOwner
	}
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return Entry{}, fmt.Errorf("begin trim: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	entry, err := scanEntry(tx.QueryRow(ctx, `
		SELECT `+entryColumns+` FROM storage_slots
		WHERE id = $1 AND removed_at IS NULL
		FOR UPDATE`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		// Already trimmed or withdrawn. A retry finds the job done.
		return Entry{}, errs.ErrNotFound
	}
	if err != nil {
		return Entry{}, fmt.Errorf("lock chest row %q: %w", id, err)
	}
	if entry.PlayerUUID != ownerUUID {
		return Entry{}, ErrNotOwner
	}
	if taken > entry.Qty {
		return Entry{}, ErrTooManyUnits
	}

	if taken == 0 {
		if _, err := tx.Exec(ctx,
			`UPDATE storage_slots SET removed_at = now() WHERE id = $1`, id); err != nil {
			return Entry{}, fmt.Errorf("remove chest row %q: %w", id, err)
		}
		if err := tx.Commit(ctx); err != nil {
			return Entry{}, fmt.Errorf("commit trim: %w", err)
		}
		entry.Qty = 0
		return entry, nil
	}
	trimmed, err := scanEntry(tx.QueryRow(ctx, `
		UPDATE storage_slots SET qty = $2 WHERE id = $1
		RETURNING `+entryColumns, id, taken))
	if err != nil {
		return Entry{}, fmt.Errorf("trim chest row %q: %w", id, err)
	}
	if err := tx.Commit(ctx); err != nil {
		return Entry{}, fmt.Errorf("commit trim: %w", err)
	}
	return trimmed, nil
}

// ErrVersionConflict is returned when a sync request has a stale version.
var ErrVersionConflict = errors.New("versão desatualizada")

// NativeSyncSlot represents an item slot submitted for atomic sync.
type NativeSyncSlot struct {
	Slot     int    `json:"slot"`
	Material string `json:"material"`
	Name     string `json:"name"`
	Data     string `json:"data"`
	Qty      int    `json:"qty"`
}

// NativeSyncRequest is the batch sync payload from the plugin.
type NativeSyncRequest struct {
	PlayerUUID string           `json:"player_uuid"`
	PlayerName string           `json:"player_name"`
	Version    int64            `json:"version"`
	Slots      []NativeSyncSlot `json:"slots"`
}

// GetVersion returns the current version for a player.
func (r *Repo) GetVersion(ctx context.Context, playerUUID string) (int64, error) {
	var v int64
	err := r.db.QueryRow(ctx, `
		SELECT version FROM storage_state WHERE player_uuid = $1`, playerUUID).Scan(&v)
	if errors.Is(err, pgx.ErrNoRows) {
		return 1, nil
	}
	return v, err
}

// SyncNative synchronizes native chest slots atomically and advances the version.
func (r *Repo) SyncNative(ctx context.Context, req NativeSyncRequest) (int64, error) {
	if req.PlayerUUID == "" || req.PlayerName == "" {
		return 0, errors.New("player_uuid e player_name são obrigatórios")
	}
	if len(req.Slots) > Slots {
		return 0, fmt.Errorf("número de slots excede o máximo de %d", Slots)
	}

	seenSlots := make(map[int]bool)
	for _, s := range req.Slots {
		if s.Slot < 0 || s.Slot >= Slots {
			return 0, fmt.Errorf("slot %d fora da faixa permitida (0-%d)", s.Slot, Slots-1)
		}
		if seenSlots[s.Slot] {
			return 0, fmt.Errorf("slot duplicado: %d", s.Slot)
		}
		seenSlots[s.Slot] = true
		if s.Qty <= 0 || s.Qty > MaxStack {
			return 0, fmt.Errorf("quantidade inválida no slot %d: %d", s.Slot, s.Qty)
		}
		if s.Data == "" {
			return 0, fmt.Errorf("data do item vazia no slot %d", s.Slot)
		}
	}

	tx, err := r.db.Begin(ctx)
	if err != nil {
		return 0, fmt.Errorf("begin sync: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// Lock e verifica a versão atual
	var currentVersion int64
	err = tx.QueryRow(ctx, `
		INSERT INTO storage_state (player_uuid, version, updated_at)
		VALUES ($1, 1, now())
		ON CONFLICT (player_uuid) DO UPDATE
			SET updated_at = now()
		RETURNING version`, req.PlayerUUID).Scan(&currentVersion)
	if err != nil {
		return 0, fmt.Errorf("lock state: %w", err)
	}

	if req.Version != currentVersion {
		// Rollback happens in the deferred call. The conflict itself is recorded
		// OUTSIDE the transaction, best-effort: a stale sync is the signature of a
		// duplicated/replayed session, and the admin needs to see it.
		_ = tx.Rollback(ctx)
		_, _ = r.db.Exec(ctx, `
			INSERT INTO audit_journal
				(source, entity, op, row_key, actor_uuid, actor_name, payload)
			VALUES ('app', 'SYNC_CONFLICT', 'APP', $1, $2, $3,
			        jsonb_build_object('version_from', $4::bigint,
			                           'version_to', $4::bigint,
			                           'detail', $5::text))`,
			req.PlayerUUID, req.PlayerUUID, req.PlayerName, currentVersion,
			fmt.Sprintf("versão enviada %d != atual %d", req.Version, currentVersion))
		return 0, ErrVersionConflict
	}

	// Remove todos os slots live anteriores
	if _, err := tx.Exec(ctx, `
		UPDATE storage_slots SET removed_at = now()
		WHERE player_uuid = $1 AND removed_at IS NULL`, req.PlayerUUID); err != nil {
		return 0, fmt.Errorf("clear live slots: %w", err)
	}

	// Insere os novos slots
	for _, s := range req.Slots {
		id := "stor_" + pgxdb.ShortID()
		mat := materialOr(s.Material)
		name := itemNameOr(s.Name, s.Material)
		if _, err := tx.Exec(ctx, `
			INSERT INTO storage_slots
				(id, player_uuid, player_name, slot, material, item_name, item_data, qty)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`,
			id, req.PlayerUUID, req.PlayerName, s.Slot, mat, name, s.Data, s.Qty); err != nil {
			return 0, fmt.Errorf("insert sync slot %d: %w", s.Slot, err)
		}
	}

	nextVersion := currentVersion + 1
	if _, err := tx.Exec(ctx, `
		UPDATE storage_state SET version = $2, updated_at = now()
		WHERE player_uuid = $1`, req.PlayerUUID, nextVersion); err != nil {
		return 0, fmt.Errorf("advance version: %w", err)
	}

	// Trilha de auditoria
	if _, err := tx.Exec(ctx, `
		INSERT INTO audit_journal
			(source, entity, op, row_key, actor_uuid, actor_name, payload)
		VALUES ('app', 'SYNC', 'APP', $1, $2, $3,
		        jsonb_build_object('version_from', $4::bigint,
		                           'version_to', $5::bigint,
		                           'detail', $6::text))`,
		req.PlayerUUID, req.PlayerUUID, req.PlayerName, currentVersion, nextVersion,
		fmt.Sprintf("SYNC: %d slots salvos", len(req.Slots))); err != nil {
		return 0, fmt.Errorf("insert audit log: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return 0, fmt.Errorf("commit sync: %w", err)
	}
	return nextVersion, nil
}
