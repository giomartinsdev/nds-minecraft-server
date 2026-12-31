// Package balance answers one question: how many coins does each of these
// players have right now?
//
// ## Why this is not the shop's Wallet()
//
// The shop reads ONE wallet for the player holding the menu open. The sidebar
// reads EVERY player online, once a second, forever. The two have different
// shapes and different tolerances: a menu that reads a stale balance shows a
// price the player cannot pay; a sidebar one second old shows a number that was
// true a second ago, which is what a scoreboard is.
//
// ## Why a cache at all
//
// The number changes when somebody earns or spends, not when the clock ticks.
// A sidebar redrawing once a second for twenty players is 1.7 million identical
// reads a day. The cache holds the aggregate for a few seconds and is dropped
// the instant a wallet changes.
//
// ## Why the cache is optional
//
// `New` accepts a nil store and falls back to Postgres. A scoreboard that goes
// blank because Redis died would be worse than a scoreboard paying one indexed
// query a second — the cache is an optimization, never a dependency.
package balance

import (
	"context"
	"fmt"
	"sort"
	"time"

	"github.com/jackc/pgx/v5"
)

// TTL is how long a cached aggregate may live. Deliberately SHORT: a coin
// movement invalidates the key explicitly, so the TTL only covers writes that
// bypass this service (an operator's SQL, another process). Five seconds is a
// flicker, and it caps how stale an un-invalidated read can be.
const TTL = 5 * time.Second

// Wallet is one row of the aggregate: who, and how much.
type Wallet struct {
	UUID    string `json:"uuid"`
	Name    string `json:"name"`
	Balance int64  `json:"balance"`
}

// Query is the aggregate a sidebar asks for. Empty UUIDs is a valid question —
// "nobody is online" — and the answer is an empty list, not an error.
type Query struct {
	UUIDs []string
}

// Store is the persistence. A player without a row has zero coins: everybody
// starts at zero and no row is created until the first coin arrives.
type Store interface {
	Balances(ctx context.Context, uuids []string) ([]Wallet, error)
}

// Cache is the optional fast path. It is an interface, and not a concrete Redis
// client, so the tests can hand a nil and prove the route still answers.
type Cache interface {
	// Get returns the cached rows for one KEY, and whether it was there. The key
	// already identifies the exact set of UUIDs.
	Get(ctx context.Context, key string) ([]Wallet, bool)
	// Put stores the rows under the key for the TTL.
	Put(ctx context.Context, key string, rows []Wallet)
	// Drop invalidates every cached aggregate. Coarse on purpose: a wallet change
	// does not know which UUID lists contain the player, and enumerating them
	// would be a bookkeeping bug waiting to happen.
	Drop(ctx context.Context)
}

// Repo is the Postgres read.
type Repo struct {
	db interface {
		Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	}
}

// NewRepo returns the Postgres store.
func NewRepo(db interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}) *Repo {
	return &Repo{db: db}
}

// Balances reads every wallet of the set in ONE query.
//
// The result is ordered by the UUIDs asked for, not by the database: the caller
// builds a map keyed by UUID, and an order that came from the query planner would
// make the cache key's content differ between two identical reads.
func (r *Repo) Balances(ctx context.Context, uuids []string) ([]Wallet, error) {
	if len(uuids) == 0 {
		return []Wallet{}, nil
	}
	rows, err := r.db.Query(ctx, `
		SELECT player_uuid, player_name, balance FROM coins.wallets
		WHERE player_uuid = ANY($1)`, uuids)
	if err != nil {
		return nil, fmt.Errorf("read balances: %w", err)
	}
	defer rows.Close()

	found := make(map[string]Wallet, len(uuids))
	for rows.Next() {
		var wallet Wallet
		if err := rows.Scan(&wallet.UUID, &wallet.Name, &wallet.Balance); err != nil {
			return nil, fmt.Errorf("read balance row: %w", err)
		}
		found[wallet.UUID] = wallet
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	// A player with no row still answers, with zero. The name is empty: the API
	// does not invent one, and the caller already knows who it asked about.
	out := make([]Wallet, 0, len(uuids))
	for _, id := range uuids {
		if wallet, ok := found[id]; ok {
			out = append(out, wallet)
			continue
		}
		out = append(out, Wallet{UUID: id, Balance: 0})
	}
	return out, nil
}

// Service is the module: the store, plus the cache in front of it.
type Service struct {
	store Store
	cache Cache
}

// New returns the service. A nil cache is a service that always reads the store —
// the documented degraded mode.
func New(store Store, cache Cache) *Service {
	return &Service{store: store, cache: cache}
}

// Balances answers the aggregate, from the cache when it is warm.
//
// The UUIDs are normalized first: deduplicated and sorted. Two players' sidebars
// asking "Alex, Bia" and "Bia, Alex" are the SAME question, and a key that says
// otherwise would cache the same rows twice.
func (s *Service) Balances(ctx context.Context, query Query) ([]Wallet, error) {
	uuids := normalize(query.UUIDs)
	if len(uuids) == 0 {
		return []Wallet{}, nil
	}
	key := Key(uuids)
	if s.cache != nil {
		if rows, ok := s.cache.Get(ctx, key); ok {
			return rows, nil
		}
	}
	rows, err := s.store.Balances(ctx, uuids)
	if err != nil {
		return nil, err
	}
	if s.cache != nil {
		s.cache.Put(ctx, key, rows)
	}
	return rows, nil
}

// Drop invalidates the cache. Every path that moves money calls it: a purchase,
// a sale, the daily coin, a refund. Without it the sidebar keeps drawing the
// balance the player had before the click.
func (s *Service) Drop(ctx context.Context) {
	if s.cache != nil {
		s.cache.Drop(ctx)
	}
}

// Key is the cache key of one UUID set. Sorted and deduplicated, so the key is
// stable across callers and independent of who asked first.
func Key(uuids []string) string {
	return "wallets:" + joinIDs(uuids)
}

func normalize(uuids []string) []string {
	seen := make(map[string]struct{}, len(uuids))
	out := make([]string, 0, len(uuids))
	for _, id := range uuids {
		if id == "" {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	sort.Strings(out)
	return out
}

func joinIDs(uuids []string) string {
	var b []byte
	for i, id := range uuids {
		if i > 0 {
			b = append(b, ',')
		}
		b = append(b, id...)
	}
	return string(b)
}
