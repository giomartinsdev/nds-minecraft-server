package notifications

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Repo reads the three things the feed adds that no other module owns:
// the per-kind switches, the admin notices and the guild invites.
type Repo struct {
	db *pgxpool.Pool
}

// NewRepo wires the pool.
func NewRepo(db *pgxpool.Pool) *Repo { return &Repo{db: db} }

/* ------------------------------------------------------------- preferences */

// Disabled returns the kinds the player turned off. Absence means ON: the table
// stores exceptions, not a row per kind, so a fresh player receives everything
// without a first write.
func (r *Repo) Disabled(ctx context.Context, playerUUID string) (map[string]bool, error) {
	rows, err := r.db.Query(ctx,
		`SELECT kind FROM notification_prefs
		 WHERE player_uuid = $1 AND enabled = false`, playerUUID)
	if err != nil {
		return nil, fmt.Errorf("notification prefs: %w", err)
	}
	defer rows.Close()

	off := map[string]bool{}
	for rows.Next() {
		var kind string
		if err := rows.Scan(&kind); err != nil {
			return nil, fmt.Errorf("scan notification prefs: %w", err)
		}
		off[kind] = true
	}
	return off, rows.Err()
}

// Set stores one switch. The upsert keeps the last write, which is the
// semantics a toggle should have.
func (r *Repo) Set(ctx context.Context, playerUUID, kind string, enabled bool) error {
	_, err := r.db.Exec(ctx, `
		INSERT INTO notification_prefs (player_uuid, kind, enabled)
		VALUES ($1, $2, $3)
		ON CONFLICT (player_uuid, kind) DO UPDATE
		SET enabled = EXCLUDED.enabled, updated_at = now()`,
		playerUUID, kind, enabled)
	if err != nil {
		return fmt.Errorf("notification pref %s: %w", kind, err)
	}
	return nil
}

// Reset drops every exception of one player: back to the default, everything on.
func (r *Repo) Reset(ctx context.Context, playerUUID string) error {
	_, err := r.db.Exec(ctx,
		`DELETE FROM notification_prefs WHERE player_uuid = $1`, playerUUID)
	if err != nil {
		return fmt.Errorf("notification prefs reset: %w", err)
	}
	return nil
}

/* ------------------------------------------------------------------ notices */

// PlayerByName resolves a wallet identity. The roster of "who exists" is the
// wallet: a player who never received or moved a coin has no name to aim at,
// and the admin gets a sentence instead of a notice nobody will ever read.
func (r *Repo) PlayerByName(ctx context.Context, name string) (string, string, bool, error) {
	var uuid, playerName string
	err := r.db.QueryRow(ctx, `
		SELECT player_uuid, player_name FROM wallets
		WHERE lower(player_name) = lower($1)
		ORDER BY updated_at DESC
		LIMIT 1`, name).Scan(&uuid, &playerName)
	switch {
	case err == nil:
		return uuid, playerName, true, nil
	case errors.Is(err, pgx.ErrNoRows):
		return "", "", false, nil
	default:
		return "", "", false, fmt.Errorf("player by name: %w", err)
	}
}

// AddNotice stores one admin notice. A nil target is the whole server.
func (r *Repo) AddNotice(ctx context.Context, text string, targetUUID, targetName, authorUUID, authorName string) error {
	var target *string
	if targetUUID != "" {
		target = &targetUUID
	}
	var targetDisplay *string
	if targetName != "" {
		targetDisplay = &targetName
	}
	_, err := r.db.Exec(ctx, `
		INSERT INTO notices (text, target_uuid, target_name, author_uuid, author_name)
		VALUES ($1, $2, $3, $4, $5)`,
		text, target, targetDisplay, authorUUID, authorName)
	if err != nil {
		return fmt.Errorf("add notice: %w", err)
	}
	return nil
}

/* ------------------------------------------------------------------ invites */

// Invites returns the pending guild invitations of one player.
//
// `guild_invites` is keyed by NAME (lowercase), not UUID: an invite is created
// from a typed name and is the only guild row that can predate the player's
// first wallet. The feed matches by the name the plugin sent.
func (r *Repo) Invites(ctx context.Context, playerName string, since, now time.Time, limit int) ([]FeedEvent, error) {
	rows, err := r.db.Query(ctx, `
		SELECT 'guild:' || i.guild_id, 'guild', i.created_at,
		       'Convite de guilda',
		       g.name || ' te convidou. Veja em Guildas.',
		       'SHIELD'
		FROM guild_invites i
		JOIN guilds g ON g.id = i.guild_id
		WHERE i.invitee = lower($1) AND i.created_at > $2 AND i.created_at <= $3
		ORDER BY i.created_at DESC
		LIMIT $4`, playerName, since, now, limit)
	if err != nil {
		return nil, fmt.Errorf("guild invites feed: %w", err)
	}
	defer rows.Close()
	return scanEvents(rows)
}

/* -------------------------------------------------------------------- chat */

// GuildChat returns the guild lines that reached the player's guilds after
// `since`, EXCLUDING the ones they wrote themselves: the sender already saw
// the line in their own chat when they typed it, and echoing it back two
// seconds later would duplicate every message for whoever sent it.
//
// ## Why it lives in the feed and not in a route of its own
//
// The chat is the ONE guild read whose audience is "every member, online,
// right now" — the same shape the notices already have. A route would need the
// plugin to know who the members are; the feed already answers per player, and
// the membership check happens here, in SQL, where it cannot be skipped.
//
// Membership is `guild_members` OR the owner column: the owner is inserted as a
// member on creation, but an old row (or a manual fix) must not silence the
// founder's own guild.
func (r *Repo) GuildChat(ctx context.Context, playerUUID string, since, now time.Time,
	limit int) ([]FeedEvent, error) {
	if limit < 1 {
		limit = 12
	}
	rows, err := r.db.Query(ctx, `
		SELECT 'guild_chat:' || m.id, 'guild_chat', m.created_at,
		       '[' || g.tag || '] ' || m.player_name,
		       m.body,
		       'WRITABLE_BOOK'
		FROM guild_messages m
		JOIN guilds g ON g.id = m.guild_id
		WHERE m.player_uuid <> $1
		  AND m.created_at > $2 AND m.created_at <= $3
		  AND (EXISTS (SELECT 1 FROM guild_members mem
		               WHERE mem.guild_id = m.guild_id AND mem.player_uuid = $1)
		       OR g.owner_uuid = $1)
		ORDER BY m.created_at ASC, m.id ASC
		LIMIT $4`, playerUUID, since, now, limit)
	if err != nil {
		return nil, fmt.Errorf("guild chat feed: %w", err)
	}
	defer rows.Close()
	return scanEvents(rows)
}

// scanEvents reads the six-column shape every feed query returns.
func scanEvents(rows pgx.Rows) ([]FeedEvent, error) {
	var out []FeedEvent
	for rows.Next() {
		var e FeedEvent
		if err := rows.Scan(&e.ID, &e.Kind, &e.At, &e.Title, &e.Detail, &e.Material); err != nil {
			return nil, fmt.Errorf("scan feed events: %w", err)
		}
		out = append(out, e)
	}
	return out, rows.Err()
}
