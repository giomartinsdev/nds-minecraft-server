package heartrank

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Row is one player and how many hearts they hold. The NAME comes from the
// scoreboard cache: `nds_hearts_owners` stores only a uuid, and the ranking has
// to write a name for a player who is offline. The StatsSweep keeps every
// player's row there, online or not.
type Row struct {
	Owner  string
	Name   string
	Hearts int
}

// Repo reads ownership. It is stateless; the read is one statement.
type Repo struct {
	pool *pgxpool.Pool
}

func NewRepo(pool *pgxpool.Pool) *Repo { return &Repo{pool: pool} }

// Ranking counts the hearts per owner, most first. The tie-break is the name and
// then the uuid: two players with the same count must keep the same order across
// pages, or a page boundary reshuffles the list between two clicks.
func (r *Repo) Ranking(ctx context.Context) ([]Row, error) {
	rows, err := r.pool.Query(ctx, `
		select o.owner::text,
		       coalesce(p.player_name, ''),
		       count(*)::int
		from hearts.owners o
		left join content.player_stats p on p.player_uuid = o.owner::text
		group by o.owner, p.player_name
		order by count(*) desc, coalesce(p.player_name, '') asc, o.owner::text asc`)
	if err != nil {
		return nil, fmt.Errorf("list heart ranking: %w", err)
	}
	defer rows.Close()

	out := make([]Row, 0)
	for rows.Next() {
		var row Row
		if err := rows.Scan(&row.Owner, &row.Name, &row.Hearts); err != nil {
			return nil, fmt.Errorf("scan heart ranking row: %w", err)
		}
		out = append(out, row)
	}
	return out, rows.Err()
}
