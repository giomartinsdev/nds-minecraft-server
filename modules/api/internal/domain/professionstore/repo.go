// Package professionstore persists what the NDSProfessions plugin owns.
//
// ## Why this exists
//
// The plugin still decides every rule: what an activity pays, when a level
// rises, which ability unlocks and what a placed block does. This package is a
// DUMB MIRROR — the plugin sends the row it already decided and the API writes
// it. The menu layer keeps reading the profession portrait from the plugin on
// every request, so there is one truth for the session.
//
// ## Why HTTP and not direct Postgres
//
// The game server may run outside the cluster (EnxadaHost) and cannot resolve
// the internal Postgres service. The public API is the bridge; the tables stay
// in the same database and the plugin keeps an in-memory snapshot of the rows
// it needs for the current session.
package professionstore

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// LegacyMarker is the settings row written by the one-time SQLite -> API
// migration. Its presence means the legacy plugin database was already read;
// later boots must not resurrect deleted rows or overwrite API edits with the
// frozen SQLite file.
const LegacyMarker = "migration.sqlite_imported"

// Player is one player's profession row. The UUID is text because the plugin
// speaks strings and the JSON never needs the binary form.
type Player struct {
	UUID      string `json:"uuid"`
	Name      string `json:"name"`
	MainProf  string `json:"main_prof"`
	MainLevel int    `json:"main_level"`
	MainXP    int    `json:"main_xp"`
}

// Setting is one server-wide switch or XP override (`xp.minerador.pedra`).
type Setting struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}

// Block is one placed third-ability block and its encoded state.
type Block struct {
	World string `json:"world"`
	X     int    `json:"x"`
	Y     int    `json:"y"`
	Z     int    `json:"z"`
	Kind  string `json:"kind"`
	Owner string `json:"owner"`
	Data  string `json:"data"`
}

// ImportResult reports what the one-time legacy migration copied. Imported is
// false when the marker was already present and the call was a no-op.
type ImportResult struct {
	Imported bool `json:"imported"`
	Players  int  `json:"players"`
	Settings int  `json:"settings"`
	Blocks   int  `json:"blocks"`
}

// Repo is the Postgres side. It is stateless; every method is one statement or
// one short transaction.
type Repo struct {
	pool *pgxpool.Pool
}

func NewRepo(pool *pgxpool.Pool) *Repo {
	return &Repo{pool: pool}
}

// Players lists the stored profession rows, best first. A positive limit is
// pushed into SQL; zero returns every row. Rows without a profession are kept
// so a player's name and row survive a reset; the plugin filters them out of
// its ranking view.
func (r *Repo) Players(ctx context.Context, limit int) ([]Player, error) {
	query := `
		select uuid::text, name, main_prof, main_level, main_xp
		from nds_professions_players
		order by main_level desc, main_xp desc, lower(name) asc`
	args := []any{}
	if limit > 0 {
		query += ` limit $1`
		args = append(args, limit)
	}
	rows, err := r.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list profession players: %w", err)
	}
	defer rows.Close()

	out := make([]Player, 0)
	for rows.Next() {
		var p Player
		if err := rows.Scan(&p.UUID, &p.Name, &p.MainProf, &p.MainLevel, &p.MainXP); err != nil {
			return nil, fmt.Errorf("scan profession player: %w", err)
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// Player reads one player's row. Called when the plugin needs a single row
// without loading the whole table.
func (r *Repo) Player(ctx context.Context, id string) (Player, bool, error) {
	var p Player
	err := r.pool.QueryRow(ctx, `
		select uuid::text, name, main_prof, main_level, main_xp
		from nds_professions_players
		where uuid = $1::uuid`, id).
		Scan(&p.UUID, &p.Name, &p.MainProf, &p.MainLevel, &p.MainXP)
	if errors.Is(err, pgx.ErrNoRows) {
		return Player{}, false, nil
	}
	if err != nil {
		return Player{}, false, fmt.Errorf("read profession player %q: %w", id, err)
	}
	return p, true, nil
}

// PutPlayer upserts one player row.
func (r *Repo) PutPlayer(ctx context.Context, p Player) error {
	return r.PutPlayers(ctx, []Player{p})
}

// PutPlayers upserts a batch in one transaction. Upsert is idempotent: the
// plugin's single writer may retry after a timeout without duplicating a row.
func (r *Repo) PutPlayers(ctx context.Context, players []Player) error {
	if len(players) == 0 {
		return nil
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin put profession players: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	for _, p := range players {
		if _, err := tx.Exec(ctx, `
			insert into nds_professions_players
				(uuid, name, main_prof, main_level, main_xp)
			values ($1::uuid, $2, $3, $4, $5)
			on conflict (uuid) do update
			  set name = excluded.name,
			      main_prof = excluded.main_prof,
			      main_level = excluded.main_level,
			      main_xp = excluded.main_xp,
			      updated_at = now()`,
			p.UUID, p.Name, p.MainProf, p.MainLevel, p.MainXP); err != nil {
			return fmt.Errorf("put profession player %q: %w", p.UUID, err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit put profession players: %w", err)
	}
	return nil
}

// Settings lists every server-wide setting.
func (r *Repo) Settings(ctx context.Context) ([]Setting, error) {
	rows, err := r.pool.Query(ctx, `
		select key, value
		from nds_professions_settings
		order by key`)
	if err != nil {
		return nil, fmt.Errorf("list profession settings: %w", err)
	}
	defer rows.Close()

	out := make([]Setting, 0)
	for rows.Next() {
		var s Setting
		if err := rows.Scan(&s.Key, &s.Value); err != nil {
			return nil, fmt.Errorf("scan profession setting: %w", err)
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// Setting reads one setting.
func (r *Repo) Setting(ctx context.Context, key string) (string, bool, error) {
	var value string
	err := r.pool.QueryRow(ctx, `
		select value from nds_professions_settings where key = $1`, key).Scan(&value)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("read profession setting %q: %w", key, err)
	}
	return value, true, nil
}

// PutSetting upserts one setting.
func (r *Repo) PutSetting(ctx context.Context, key, value string) error {
	_, err := r.pool.Exec(ctx, `
		insert into nds_professions_settings (key, value)
		values ($1, $2)
		on conflict (key) do update
		  set value = excluded.value,
		      updated_at = now()`, key, value)
	if err != nil {
		return fmt.Errorf("put profession setting %q: %w", key, err)
	}
	return nil
}

// DeleteSetting removes one setting. Missing is not an error: reset is
// idempotent.
func (r *Repo) DeleteSetting(ctx context.Context, key string) error {
	_, err := r.pool.Exec(ctx, `
		delete from nds_professions_settings where key = $1`, key)
	if err != nil {
		return fmt.Errorf("delete profession setting %q: %w", key, err)
	}
	return nil
}

// DeleteSettingsPrefix removes every setting whose key starts with prefix.
func (r *Repo) DeleteSettingsPrefix(ctx context.Context, prefix string) (int64, error) {
	tag, err := r.pool.Exec(ctx, `
		delete from nds_professions_settings
		where starts_with(key, $1)`, prefix)
	if err != nil {
		return 0, fmt.Errorf("delete profession settings prefix %q: %w", prefix, err)
	}
	return tag.RowsAffected(), nil
}

// Blocks lists every placed third-ability block.
func (r *Repo) Blocks(ctx context.Context) ([]Block, error) {
	rows, err := r.pool.Query(ctx, `
		select world, x, y, z, kind, owner, data
		from nds_professions_blocks
		order by world, x, y, z`)
	if err != nil {
		return nil, fmt.Errorf("list profession blocks: %w", err)
	}
	defer rows.Close()

	out := make([]Block, 0)
	for rows.Next() {
		var b Block
		if err := rows.Scan(&b.World, &b.X, &b.Y, &b.Z, &b.Kind, &b.Owner, &b.Data); err != nil {
			return nil, fmt.Errorf("scan profession block: %w", err)
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

// PutBlock upserts one placed block by coordinates. Repeating it after a retry
// updates the same row instead of duplicating the block.
func (r *Repo) PutBlock(ctx context.Context, b Block) error {
	_, err := r.pool.Exec(ctx, `
		insert into nds_professions_blocks (world, x, y, z, kind, owner, data)
		values ($1, $2, $3, $4, $5, $6, $7)
		on conflict (world, x, y, z) do update
		  set kind = excluded.kind,
		      owner = excluded.owner,
		      data = excluded.data,
		      updated_at = now()`,
		b.World, b.X, b.Y, b.Z, b.Kind, b.Owner, b.Data)
	if err != nil {
		return fmt.Errorf("put profession block %s/%d/%d/%d: %w",
			b.World, b.X, b.Y, b.Z, err)
	}
	return nil
}

// DeleteBlock removes one placed block by coordinates. Missing is a no-op.
func (r *Repo) DeleteBlock(ctx context.Context, world string, x, y, z int) error {
	_, err := r.pool.Exec(ctx, `
		delete from nds_professions_blocks
		where world = $1 and x = $2 and y = $3 and z = $4`, world, x, y, z)
	if err != nil {
		return fmt.Errorf("delete profession block %s/%d/%d/%d: %w",
			world, x, y, z, err)
	}
	return nil
}

// ImportLegacy copies a legacy SQLite snapshot into the API tables exactly
// once. The marker is checked and written in the same transaction; every row is
// inserted with ON CONFLICT DO NOTHING, so a pre-existing API row is never
// overwritten and a retried call is a no-op.
func (r *Repo) ImportLegacy(
	ctx context.Context,
	players []Player,
	settings []Setting,
	blocks []Block,
) (ImportResult, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return ImportResult{}, fmt.Errorf("begin import profession legacy: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var marker string
	err = tx.QueryRow(ctx, `
		select value from nds_professions_settings where key = $1`,
		LegacyMarker).Scan(&marker)
	if err == nil {
		if err := tx.Commit(ctx); err != nil {
			return ImportResult{}, fmt.Errorf("commit import profession legacy noop: %w", err)
		}
		return ImportResult{Imported: false}, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return ImportResult{}, fmt.Errorf("read profession import marker: %w", err)
	}

	var result ImportResult
	for _, p := range players {
		tag, err := tx.Exec(ctx, `
			insert into nds_professions_players
				(uuid, name, main_prof, main_level, main_xp)
			values ($1::uuid, $2, $3, $4, $5)
			on conflict (uuid) do nothing`,
			p.UUID, p.Name, p.MainProf, p.MainLevel, p.MainXP)
		if err != nil {
			return ImportResult{}, fmt.Errorf("import profession player %q: %w", p.UUID, err)
		}
		result.Players += int(tag.RowsAffected())
	}
	for _, s := range settings {
		if s.Key == LegacyMarker {
			continue
		}
		tag, err := tx.Exec(ctx, `
			insert into nds_professions_settings (key, value)
			values ($1, $2)
			on conflict (key) do nothing`, s.Key, s.Value)
		if err != nil {
			return ImportResult{}, fmt.Errorf("import profession setting %q: %w", s.Key, err)
		}
		result.Settings += int(tag.RowsAffected())
	}
	for _, b := range blocks {
		tag, err := tx.Exec(ctx, `
			insert into nds_professions_blocks (world, x, y, z, kind, owner, data)
			values ($1, $2, $3, $4, $5, $6, $7)
			on conflict (world, x, y, z) do nothing`,
			b.World, b.X, b.Y, b.Z, b.Kind, b.Owner, b.Data)
		if err != nil {
			return ImportResult{}, fmt.Errorf("import profession block %s/%d/%d/%d: %w",
				b.World, b.X, b.Y, b.Z, err)
		}
		result.Blocks += int(tag.RowsAffected())
	}
	tag, err := tx.Exec(ctx, `
		insert into nds_professions_settings (key, value)
		values ($1, $2)
		on conflict (key) do nothing`, LegacyMarker, time.Now().UTC().Format(time.RFC3339))
	if err != nil {
		return ImportResult{}, fmt.Errorf("write profession import marker: %w", err)
	}
	result.Imported = tag.RowsAffected() > 0
	if err := tx.Commit(ctx); err != nil {
		return ImportResult{}, fmt.Errorf("commit import profession legacy: %w", err)
	}
	return result, nil
}
