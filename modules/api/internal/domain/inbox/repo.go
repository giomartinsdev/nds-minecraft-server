// The inbox query: novidades DERIVED from the tables that already record them.
//
// ## Why there is no message table
//
// Everything worth telling the seller already lives somewhere true: `sales`
// records each sale, and an ended poll is derived from the clock (`ends_at`,
// no cron exists). Copying those facts into a messages table would create a
// second source of the same truth that drifts on the first missed append. The
// inbox is "what happened to ME after the last time I looked" — the "after"
// is the watermark in `inbox_reads`.
package inbox

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Kinds of event the query produces.
//
// Every kind is DERIVED from the table that already recorded it — the same
// truth the statement reads. There is no "notification" row: a purchase, a
// mission reward, a Pix, a welcome bonus and an ended poll are each news
// because the money/clock says so, not because a writer remembered to append.
const (
	KindSale    = "sale"
	KindBuy     = "buy"
	KindWelcome = "welcome"
	KindMission = "mission"
	KindDaily   = "daily"
	KindPixIn   = "pix_in"
	KindPixOut  = "pix_out"
	KindPoll    = "poll"
	KindOrder   = "order"
)

// EventKinds lists every kind the derived inbox query can emit. The
// notifications catalog must know each one so every new feed event is visible
// and can be silenced by the player; a test enforces the mirror.
var EventKinds = []string{
	KindSale, KindBuy, KindWelcome, KindMission, KindDaily,
	KindPixIn, KindPixOut, KindPoll, KindOrder,
}

// capEvents is how deep the inbox reads. The list band fits 28 rows (one page),
// so the cap IS the screen; the lore of the badge never promises an archive —
// the wallet statement is the full history.
const capEvents = 28

// DefaultWindow is how far back the inbox looks for a player who NEVER opened it.
//
// ## Why a window instead of "nothing"
//
// The watermark is only created by clicking "Marcar como lidas" INSIDE the
// inbox — a screen nobody had a reason to open while the badge said zero. So
// "no watermark" could not mean "no news": it meant the badge would never light
// up, and the first sale or poll of every player was silently lost. Four weeks
// is long enough to cover a player who was away and short enough not to replay
// the whole history on a server that has been running for months.
const DefaultWindow = 30 * 24 * time.Hour

// Event is one novidade of one player.
type Event struct {
	// ID identifies the event across kinds: "sale:<id>", "buy:<id>",
	// "welcome:<uuid>", "mission:<date>:<id>", "mission_week:<week>:<id>",
	// "daily:<date>", "pix:<id>:in|out" or "poll:<slug>".
	ID     string    `json:"id"`
	Kind   string    `json:"kind"`
	At     time.Time `json:"at"`
	Title  string    `json:"title"`
	Detail string    `json:"detail"`
	// Material is the icon of the row: the sold item's own material, or a
	// representative icon for the other kinds.
	Material string `json:"material"`
}

// Snapshot is the whole inbox for one player: the badge number and the events
// inside the window, resolved from ONE clock reading.
//
// It is the shape a future SSE (or a web panel) consumes — the same truth the
// chest draws, without the screen. The menu keeps using the renderer; this is
// the data behind it, so nothing has to re-derive the query to stream.
type Snapshot struct {
	Count  int       `json:"count"`
	Since  time.Time `json:"since"`
	Events []Event   `json:"events"`
}

// Repo reads the watermark and the events after it.
type Repo struct {
	db *pgxpool.Pool
}

// NewRepo wires the pool.
func NewRepo(db *pgxpool.Pool) *Repo { return &Repo{db: db} }

// SeenAt returns the player's watermark. The second return is false when the
// player never marked the inbox as read.
//
// A false here does NOT mean "no unread": the caller must fall back to
// DefaultWindow (see Since). The old contract — "their first read creates the row,
// so nothing is unread" — was the bug that kept the badge dark forever.
func (r *Repo) SeenAt(ctx context.Context, playerUUID string) (time.Time, bool, error) {
	var seen time.Time
	err := r.db.QueryRow(ctx,
		`SELECT seen_at FROM inbox_reads WHERE player_uuid = $1`, playerUUID).
		Scan(&seen)
	switch {
	case err == nil:
		return seen, true, nil
	case isNoRows(err):
		return time.Time{}, false, nil
	default:
		return time.Time{}, false, fmt.Errorf("inbox watermark: %w", err)
	}
}

// MarkRead moves the watermark to `at`. One upsert: the row is created on the
// first read with the CURRENT instant, never backdated.
func (r *Repo) MarkRead(ctx context.Context, playerUUID string, at time.Time) error {
	_, err := r.db.Exec(ctx, `
		INSERT INTO inbox_reads (player_uuid, seen_at)
		VALUES ($1, $2)
		ON CONFLICT (player_uuid) DO UPDATE SET seen_at = EXCLUDED.seen_at`,
		playerUUID, at)
	if err != nil {
		return fmt.Errorf("inbox mark read: %w", err)
	}
	return nil
}

// Count returns how many events happened after the watermark. It counts with no
// cap: the badge shows the truth even when the list stops at capEvents.
//
// A poll is news for EVERYONE it concerns: the owner who created it and the
// players who voted. Warning only the owner meant 31 voters never learned how
// the election they decided ended.
//
// The subqueries mirror {@link Events} arm by arm. A badge that counts a row the
// list does not draw (or the opposite) is worse than no badge, so the two
// queries must be edited together.
func (r *Repo) Count(ctx context.Context, playerUUID string, since, now time.Time) (int, error) {
	var n int
	err := r.db.QueryRow(ctx, `
		SELECT (
		  (SELECT count(*) FROM sales s
		   WHERE s.seller_uuid = $1 AND s.created_at > $2 AND s.refunded_at IS NULL)
		  + (SELECT count(*) FROM sales s
		     WHERE s.buyer_uuid = $1 AND s.created_at > $2)
		  + (SELECT count(*) FROM shop_order_fulfillments f
		     JOIN shop_orders o ON o.id = f.order_id
		     WHERE o.requester_uuid = $1 AND f.created_at > $2 AND f.qty > 0)
		  + (SELECT count(*) FROM welcome_bonuses w
		     WHERE w.player_uuid = $1 AND w.granted_at > $2)
		  + (SELECT count(*) FROM mission_claims m
		     WHERE m.player_uuid = $1 AND m.claimed_at > $2)
		  + (SELECT count(*) FROM mission_week_claims m
		     WHERE m.player_uuid = $1 AND m.claimed_at > $2)
		  + (SELECT count(*) FROM daily_claims c
		     WHERE c.player_uuid = $1 AND c.claimed_at > $2)
		  + (SELECT count(*) FROM pix_transfers p
		     WHERE p.to_uuid = $1 AND p.created_at > $2)
		  + (SELECT count(*) FROM pix_transfers p
		     WHERE p.from_uuid = $1 AND p.created_at > $2)
		  + (SELECT count(*) FROM notices n
		     WHERE n.created_at > $2
		       AND (n.target_uuid IS NULL OR n.target_uuid = $1))
		  + (SELECT count(*) FROM polls p
		     WHERE `+pollConcerns+`
		           AND p.ends_at > $2 AND p.ends_at <= $3)
		)`, playerUUID, since, now).Scan(&n)
	if err != nil {
		return 0, fmt.Errorf("inbox count: %w", err)
	}
	return n, nil
}

// pollConcerns is who a poll's ending is news for: the owner and every voter.
// `$1` is the player. It is a fragment because Count and Events must agree — a
// badge that counts a row the list does not draw is worse than no badge.
const pollConcerns = `p.ends_at IS NOT NULL AND (
		  p.owner_uuid = $1
		  OR EXISTS (SELECT 1 FROM poll_votes pv
		             WHERE pv.poll_slug = p.slug AND pv.voter_uuid = $1)
		)`

// winner is the top option of one poll, if anybody voted. It is a LATERAL so the
// row carries the name of the winner without a second round trip — the inbox
// line is what tells the voter who won.
const winner = `LEFT JOIN LATERAL (
		  SELECT o.label, count(v.voter_uuid) AS votes
		  FROM poll_options o
		  LEFT JOIN poll_votes v ON v.option_id = o.id
		  WHERE o.poll_slug = p.slug
		  GROUP BY o.id, o.label, o.position
		  ORDER BY votes DESC, o.position ASC, o.id ASC
		  LIMIT 1
		) w ON true`

// Events returns the novidades after the watermark, newest first, capped.
//
// The sale is the SELLER'S side only; the BUYER gets the same purchase as a
// `buy` row, because the money left their wallet too. Refunded sales are not
// the seller's news (money came back), but the buyer sees them marked
// "(reembolsado)" — the purchase did happen.
//
// Welcome, mission and daily rows are the rewards the wallet statement already
// shows; the inbox repeats them as the quiet "this happened to you" list. Pix
// has both sides for the same reason as a sale: the sender and the recipient
// each have a row. A poll is news once the clock passes `ends_at`; there is no
// cron, the condition is evaluated on every read.
func (r *Repo) Events(ctx context.Context, playerUUID string, since, now time.Time) ([]Event, error) {
	rows, err := r.db.Query(ctx, `
		SELECT id, kind, at, title, detail, material FROM (
		  SELECT 'sale:' || s.id AS id, 'sale' AS kind, s.created_at AS at,
		         s.item_name AS title,
		         s.buyer_name || ' comprou ' || s.qty || 'x por '
		         || s.total || ' NDSC' AS detail,
		         s.material
		  FROM sales s
		  WHERE s.seller_uuid = $1 AND s.created_at > $2 AND s.refunded_at IS NULL
		  UNION ALL
		  SELECT 'buy:' || s.id, 'buy', s.created_at, s.item_name,
		         'Você comprou ' || s.qty || 'x por ' || s.total || ' NDSC de '
		         || s.seller_name
		         || CASE WHEN s.refunded_at IS NOT NULL
		                 THEN ' (reembolsado)' ELSE '' END,
		         s.material
		  FROM sales s
		  WHERE s.buyer_uuid = $1 AND s.created_at > $2
		  UNION ALL
		  SELECT 'order:' || f.id, 'order', f.created_at,
		         'Pedido atendido',
		         f.provider_name || ' entregou ' || f.qty || 'x '
		         || f.item_name || ' — resgate em Loja › Ordens.',
		         f.material
		  FROM shop_order_fulfillments f
		  JOIN shop_orders o ON o.id = f.order_id
		  WHERE o.requester_uuid = $1 AND f.created_at > $2 AND f.qty > 0
		  UNION ALL
		  SELECT 'welcome:' || w.player_uuid, 'welcome', w.granted_at,
		         'Bônus de boas-vindas',
		         '+ ' || w.amount || ' NDSC por entrar no servidor.',
		         'SUNFLOWER'
		  FROM welcome_bonuses w
		  WHERE w.player_uuid = $1 AND w.granted_at > $2
		  UNION ALL
		  SELECT 'mission:' || m.claim_date::text || ':' || m.mission_id,
		         'mission', m.claimed_at, 'Missão cumprida',
		         m.mission_name || ' — + ' || m.reward || ' NDSC',
		         'EXPERIENCE_BOTTLE'
		  FROM mission_claims m
		  WHERE m.player_uuid = $1 AND m.claimed_at > $2
		  UNION ALL
		  SELECT 'mission_week:' || m.week_start::text || ':' || m.mission_id,
		         'mission', m.claimed_at, 'Missão semanal cumprida',
		         m.mission_name || ' — + ' || m.reward || ' NDSC',
		         'NETHER_STAR'
		  FROM mission_week_claims m
		  WHERE m.player_uuid = $1 AND m.claimed_at > $2
		  UNION ALL
		  SELECT 'daily:' || c.claim_date::text, 'daily', c.claimed_at,
		         'Resgate diário', '+ ' || c.amount || ' NDSC', 'SUNFLOWER'
		  FROM daily_claims c
		  WHERE c.player_uuid = $1 AND c.claimed_at > $2
		  UNION ALL
		  SELECT 'pix:' || p.id || ':in', 'pix_in', p.created_at,
		         'Pix recebido',
		         p.from_name || ' te enviou ' || p.amount || ' NDSC',
		         'GOLD_NUGGET'
		  FROM pix_transfers p
		  WHERE p.to_uuid = $1 AND p.created_at > $2
		  UNION ALL
		  SELECT 'pix:' || p.id || ':out', 'pix_out', p.created_at,
		         'Pix enviado',
		         'Você enviou ' || p.amount || ' NDSC para ' || p.to_name,
		         'GOLD_NUGGET'
		  FROM pix_transfers p
		  WHERE p.from_uuid = $1 AND p.created_at > $2
		  UNION ALL
		  SELECT 'notice:' || n.id, 'notice', n.created_at,
		         'Aviso do servidor', n.text, 'BELL'
		  FROM notices n
		  WHERE n.created_at > $2
		    AND (n.target_uuid IS NULL OR n.target_uuid = $1)
		  UNION ALL
		  SELECT 'poll:' || p.slug, 'poll', p.ends_at, 'Enquete encerrada',
		         CASE WHEN w.votes > 0
		              THEN p.title || ' — ' || w.label || ' com ' || w.votes
		                   || ' voto(s). Veja o resultado.'
		              ELSE p.title || ' — encerrada sem votos. Veja o resultado.' END,
		         'BOOK'
		  FROM polls p `+winner+`
		  WHERE `+pollConcerns+`
		        AND p.ends_at > $2 AND p.ends_at <= $3
		) t
		ORDER BY at DESC
		LIMIT $4`, playerUUID, since, now, capEvents)
	if err != nil {
		return nil, fmt.Errorf("inbox events: %w", err)
	}
	defer rows.Close()

	var out []Event
	for rows.Next() {
		var e Event
		if err := rows.Scan(&e.ID, &e.Kind, &e.At, &e.Title, &e.Detail, &e.Material); err != nil {
			return nil, fmt.Errorf("scan inbox events: %w", err)
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// isNoRows matches pgx's ErrNoRows the same way the shop repo does.
func isNoRows(err error) bool {
	return errors.Is(err, pgx.ErrNoRows)
}
