package notifications

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Repo reads the things the feed adds that no other module owns: the admin
// notices, the guild invites and the guild chat.
type Repo struct {
	db *pgxpool.Pool
}

// NewRepo wires the pool.
func NewRepo(db *pgxpool.Pool) *Repo { return &Repo{db: db} }

/* ------------------------------------------------------------------ notices */

// PlayerByName resolves a wallet identity. The roster of "who exists" is the
// wallet: a player who never received or moved a coin has no name to aim at,
// and the admin gets a sentence instead of a notice nobody will ever read.
func (r *Repo) PlayerByName(ctx context.Context, name string) (string, string, bool, error) {
	var uuid, playerName string
	err := r.db.QueryRow(ctx, `
		SELECT player_uuid, player_name FROM coins.wallets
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
		INSERT INTO content.notices (text, target_uuid, target_name, author_uuid, author_name)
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
		FROM guild.invites i
		JOIN guild.registry g ON g.id = i.guild_id
		WHERE i.invitee = lower($1) AND i.created_at > $2 AND i.created_at <= $3
		ORDER BY i.created_at DESC
		LIMIT $4`, playerName, since, now, limit)
	if err != nil {
		return nil, fmt.Errorf("guild invites feed: %w", err)
	}
	defer rows.Close()
	return scanEvents(rows)
}

/* ------------------------------------------------------------ guild chat */

// GuildChat returns the most recent guild lines that reached the player's
// guilds after `since`, EXCLUDING the ones they wrote themselves: the sender
// already knows the line they sent, and echoing it back two seconds later would
// duplicate every message for whoever sent it. The plugin draws `guild_chat` on
// the Action Bar like any other notification.
//
// ## Why it lives in the feed and not in a route of its own
//
// The guild chat is the ONE guild read whose audience is "every member, online,
// right now" — the same shape the notices already have. A route would need the
// plugin to know who the members are; the feed already answers per player, and
// the membership check happens here, in SQL, where it cannot be skipped.
//
// Membership is `guild.members` OR the owner column: the owner is inserted as a
// member on creation, but an old row (or a manual fix) must not silence the
// founder's own guild.
func (r *Repo) GuildChat(ctx context.Context, playerUUID string, since, now time.Time,
	limit int) ([]FeedEvent, error) {
	if limit < 1 {
		limit = capChat
	}
	rows, err := r.db.Query(ctx, `
		SELECT 'guild_chat:' || m.id, 'guild_chat', m.created_at,
		       '[' || g.tag || '] ' || m.player_name,
		       m.body,
		       'WRITABLE_BOOK'
		FROM guild.messages m
		JOIN guild.registry g ON g.id = m.guild_id
		WHERE m.player_uuid <> $1
		  AND m.created_at > $2 AND m.created_at <= $3
		  AND (EXISTS (SELECT 1 FROM guild.members mem
		               WHERE mem.guild_id = m.guild_id AND mem.player_uuid = $1)
		       OR g.owner_uuid = $1)
		ORDER BY m.created_at DESC, m.id DESC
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
