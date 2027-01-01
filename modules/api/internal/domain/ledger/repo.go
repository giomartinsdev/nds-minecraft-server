// The statement query: a UNION over the tables that recorded the money.
//
// `shop.sales` has both sides of every purchase plus the tax the seller paid;
// `coins.welcome_bonuses` has the one-time first-join bonus; `missions.daily_claims` has
// every reward. The buyer's copy and the seller's copy of the same sale are two
// rows on purpose — the statement answers "what happened to MY wallet", and the
// sale did something to each wallet.
package ledger

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Kinds of movement the query produces.
const (
	KindBuy      = "buy"
	KindSell     = "sell"
	KindTax      = "tax"
	KindWelcome  = "welcome"
	KindMission  = "mission"
	KindContract = "contract"
	// KindDaily survives only for the historical rows in `coins.daily_claims`: the
	// daily coin is gone, but the statement must not erase what was paid.
	KindDaily  = "daily"
	KindPixOut = "pix_out"
	KindPixIn  = "pix_in"
)

// capRows is how deep the statement reads. Forbes-style pagination over more
// pages than a server needs keeps the query cheap; the lore of the screen
// already says the statement is the recent history, not an archive.
const capRows = 180

// Row is one movement of one wallet.
type Row struct {
	// ID identifies the movement across kinds: a sale id, or "daily:<date>".
	ID       string
	Kind     string
	At       time.Time
	ItemName string
	Material string
	Qty      int
	Total    int64
	Other    string
	Refunded bool
}

// Repo reads the statement.
type Repo struct {
	db *pgxpool.Pool
}

// NewRepo wires the pool.
func NewRepo(db *pgxpool.Pool) *Repo { return &Repo{db: db} }

// Statement returns the viewer's movements, newest first.
func (r *Repo) Statement(ctx context.Context, playerUUID string) ([]Row, error) {
	rows, err := r.db.Query(ctx, `
		SELECT id, kind, at, item_name, material, qty, total, other, refunded
		FROM (
		  SELECT s.id, 'buy' AS kind, s.created_at AS at, s.item_name, s.material,
		         s.qty, s.total, s.seller_name AS other, s.refunded_at IS NOT NULL AS refunded
		  FROM shop.sales s
		  WHERE s.buyer_uuid = $1
		  UNION ALL
		  SELECT s.id, 'sell', s.created_at, s.item_name, s.material,
		         s.qty, s.total - s.tax, s.buyer_name, s.refunded_at IS NOT NULL
		  FROM shop.sales s
		  WHERE s.seller_uuid = $1
		  UNION ALL
		  SELECT 'tax:' || s.id, 'tax', s.created_at, 'Imposto da venda',
		         'FIRE_CHARGE', 1, s.tax, s.buyer_name, s.refunded_at IS NOT NULL
		  FROM shop.sales s
		  WHERE s.seller_uuid = $1 AND s.tax > 0
		  UNION ALL
		  SELECT 'welcome:' || w.player_uuid, 'welcome', w.granted_at,
		         'Bônus de boas-vindas', 'SUNFLOWER', 1, w.amount, '', false
		  FROM coins.welcome_bonuses w
		  WHERE w.player_uuid = $1
		  UNION ALL
		  SELECT 'mission:' || m.claim_date::text || ':' || m.mission_id, 'mission',
		         m.claimed_at, 'Missão cumprida', 'EXPERIENCE_BOTTLE', 1, m.reward,
		         m.mission_name, false
		  FROM missions.daily_claims m
		  WHERE m.player_uuid = $1
		  UNION ALL
		  SELECT 'mission_week:' || m.week_start::text || ':' || m.mission_id, 'mission',
		         m.claimed_at, 'Missão semanal cumprida', 'NETHER_STAR', 1, m.reward,
		         m.mission_name, false
		  FROM missions.weekly_claims m
		  WHERE m.player_uuid = $1
		  UNION ALL
		  SELECT 'contract:' || a.claim_date::text || ':' || a.contract_id,
		         'contract', a.claimed_at, 'Contrato cumprido', 'VILLAGER_SPAWN_EGG',
		         1, a.reward, a.contract_name, false
		  FROM missions.contract_accepts a
		  WHERE a.player_uuid = $1 AND a.claimed_at IS NOT NULL
		  UNION ALL
		  SELECT 'daily:' || c.claim_date::text, 'daily', c.claimed_at,
		         'Resgate diário', 'SUNFLOWER', 1, c.amount, '', false
		  FROM coins.daily_claims c
		  WHERE c.player_uuid = $1
		  UNION ALL
		  SELECT 'pix:' || p.id || ':out', 'pix_out', p.created_at,
		         'Pix enviado', 'GOLD_NUGGET', 1, p.amount, p.to_name, false
		  FROM coins.pix_transfers p
		  WHERE p.from_uuid = $1
		  UNION ALL
		  SELECT 'pix:' || p.id || ':in', 'pix_in', p.created_at,
		         'Pix recebido', 'GOLD_NUGGET', 1, p.amount, p.from_name, false
		  FROM coins.pix_transfers p
		  WHERE p.to_uuid = $1
		) t
		ORDER BY at DESC
		LIMIT $2`, playerUUID, capRows)
	if err != nil {
		return nil, fmt.Errorf("statement: %w", err)
	}
	defer rows.Close()

	var out []Row
	for rows.Next() {
		var row Row
		if err := rows.Scan(&row.ID, &row.Kind, &row.At, &row.ItemName, &row.Material,
			&row.Qty, &row.Total, &row.Other, &row.Refunded); err != nil {
			return nil, fmt.Errorf("scan statement: %w", err)
		}
		out = append(out, row)
	}
	return out, rows.Err()
}
