// The statistics cache: what the profile render saw, per player.
//
// The API has no window into the world — the numbers arrive in the request
// body, read from Paper by the plugin. This repo stores the last snapshot so
// the scoreboard can rank EVERYONE without the server having to walk offline
// players. The scoreboard's lore says so: a row is as fresh as the last time
// that player opened their profile.
package statistics

import (
	"context"
	"fmt"

	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/shared/ui"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Row is one cached snapshot.
type Row struct {
	PlayerUUID    string
	PlayerName    string
	PlaySeconds   int64
	MobsKilled    int
	BlocksMined   int
	ItemsUsed     int
	Deaths        int
	DistanceCm    int64
	PlayersKilled int
}

// Repo stores and reads the snapshot cache.
type Repo struct {
	db *pgxpool.Pool
}

// NewRepo wires the pool.
func NewRepo(db *pgxpool.Pool) *Repo { return &Repo{db: db} }

// Upsert replaces the player's snapshot. One statement: the profile render
// already carries the whole snapshot, so there is no merge to reason about.
func (r *Repo) Upsert(ctx context.Context, player ui.Player, stats ui.Stats) error {
	_, err := r.db.Exec(ctx, `
		INSERT INTO content.player_stats (player_uuid, player_name, play_seconds, mobs_killed,
		                          blocks_mined, items_used, deaths, distance_cm, players_killed)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		ON CONFLICT (player_uuid) DO UPDATE
		SET player_name = EXCLUDED.player_name,
		    play_seconds = EXCLUDED.play_seconds,
		    mobs_killed = EXCLUDED.mobs_killed,
		    blocks_mined = EXCLUDED.blocks_mined,
		    items_used = EXCLUDED.items_used,
		    deaths = EXCLUDED.deaths,
		    distance_cm = EXCLUDED.distance_cm,
		    players_killed = EXCLUDED.players_killed,
		    updated_at = now()`,
		player.UUID, player.Name, stats.PlaySeconds, stats.MobsKilled,
		stats.BlocksMined, stats.ItemsUsed, stats.Deaths, stats.DistanceCm,
		stats.PlayersKilled)
	if err != nil {
		return fmt.Errorf("upsert content.player_stats: %w", err)
	}
	return nil
}

// axisColumns is the one place an axis name becomes a column. A name that is
// not here is a screen the seed does not have, and the error says so instead of
// ranking everybody by the wrong column.
var axisColumns = map[string]string{
	"playtime": "play_seconds",
	"mobs":     "mobs_killed",
	"blocks":   "blocks_mined",
	"items":    "items_used",
	"deaths":   "deaths",
	"distance": "distance_cm",
	"pvp":      "players_killed",
}

// Top returns the cache ordered by the axis, best first, capped. The cap is
// what a five-page scoreboard needs: nobody scrolls past that, and the query
// stays cheap on a table that grows with the server's population.
//
// The tie-break is the name: two players with the same number must keep the
// same order across pages, and a page boundary that reshuffles rows makes a
// player disappear between two clicks.
func (r *Repo) Top(ctx context.Context, axis string, limit int) ([]Row, error) {
	column, ok := axisColumns[axis]
	if !ok {
		return nil, fmt.Errorf("unknown axis %q", axis)
	}
	rows, err := r.db.Query(ctx, fmt.Sprintf(`
		SELECT player_uuid, player_name, play_seconds, mobs_killed, blocks_mined,
		       items_used, deaths, distance_cm, players_killed
		FROM content.player_stats
		ORDER BY %s DESC, lower(player_name) ASC
		LIMIT $1`, column), limit)
	if err != nil {
		return nil, fmt.Errorf("top %s: %w", axis, err)
	}
	defer rows.Close()

	var out []Row
	for rows.Next() {
		var row Row
		if err := rows.Scan(&row.PlayerUUID, &row.PlayerName, &row.PlaySeconds,
			&row.MobsKilled, &row.BlocksMined, &row.ItemsUsed, &row.Deaths,
			&row.DistanceCm, &row.PlayersKilled); err != nil {
			return nil, fmt.Errorf("scan content.player_stats: %w", err)
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

// UpsertBatch writes the snapshot of MANY players in ONE transaction.
//
// ## Why one transaction and not a loop over Upsert
//
// The batch is one PORTRAIT of the server at one instant. Applying it row by row
// means a failure halfway leaves the ranking describing two different moments —
// and the next run would "fix" it by writing a newer half. One transaction is
// either the whole portrait or none of it.
//
// ## Why the `IS DISTINCT FROM` guard
//
// A snapshot sweep runs every 15 minutes over every player file, and most files
// did not change since the last run: the player was offline, or idle. Without the
// guard every row is rewritten each time, which bumps `updated_at` on the whole
// table for nothing and makes "did this player's numbers move?" unanswerable from
// the table itself. With it, `changed` counts only rows that really differ, which
// is what the job reports.
func (r *Repo) UpsertBatch(ctx context.Context, rows []Row) (changed int, err error) {
	if len(rows) == 0 {
		return 0, nil
	}
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return 0, fmt.Errorf("begin stats batch: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	for _, row := range rows {
		tag, err := tx.Exec(ctx, `
			INSERT INTO content.player_stats (player_uuid, player_name, play_seconds, mobs_killed,
			                          blocks_mined, items_used, deaths, distance_cm, players_killed)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
			ON CONFLICT (player_uuid) DO UPDATE
			SET player_name = EXCLUDED.player_name,
			    play_seconds = EXCLUDED.play_seconds,
			    mobs_killed = EXCLUDED.mobs_killed,
			    blocks_mined = EXCLUDED.blocks_mined,
			    items_used = EXCLUDED.items_used,
			    deaths = EXCLUDED.deaths,
			    distance_cm = EXCLUDED.distance_cm,
			    players_killed = EXCLUDED.players_killed,
			    updated_at = now()
			WHERE (content.player_stats.player_name, content.player_stats.play_seconds, content.player_stats.mobs_killed,
			       content.player_stats.blocks_mined, content.player_stats.items_used, content.player_stats.deaths,
			       content.player_stats.distance_cm, content.player_stats.players_killed)
			      IS DISTINCT FROM
			      (EXCLUDED.player_name, EXCLUDED.play_seconds, EXCLUDED.mobs_killed,
			       EXCLUDED.blocks_mined, EXCLUDED.items_used, EXCLUDED.deaths,
			       EXCLUDED.distance_cm, EXCLUDED.players_killed)`,
			row.PlayerUUID, row.PlayerName, row.PlaySeconds, row.MobsKilled,
			row.BlocksMined, row.ItemsUsed, row.Deaths, row.DistanceCm, row.PlayersKilled)
		if err != nil {
			return 0, fmt.Errorf("upsert stats of %q: %w", row.PlayerName, err)
		}
		changed += int(tag.RowsAffected())
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, fmt.Errorf("commit stats batch: %w", err)
	}
	return changed, nil
}
