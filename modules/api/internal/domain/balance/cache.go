package balance

import (
	"context"
	"encoding/json"
	"log/slog"
	"time"

	"github.com/redis/go-redis/v9"
)

// RedisCache is the shared cache in front of the wallet aggregate.
//
// ## Why one key for the whole aggregate
//
// The alternative — one key per player — sounds more precise and is worse: a
// coin movement would have to know every aggregate that contains the player, and
// enumerating them is a bookkeeping bug waiting to happen. One key per UUID SET
// plus a coarse `Drop` on every write is a handful of lines and cannot go stale.
//
// ## Why a Redis failure is not an error
//
// Every method logs and carries on. A sidebar that pays one indexed query a
// second is fine; a sidebar that shows nothing because the cache blinked is not.
// The failure mode of this file is "slower", never "wrong" and never "down".
type RedisCache struct {
	client *redis.Client
	log    *slog.Logger
	ttl    time.Duration
}

// NewRedisCache wraps a client. `ttl` zero uses TTL.
func NewRedisCache(client *redis.Client, log *slog.Logger, ttl time.Duration) *RedisCache {
	if ttl <= 0 {
		ttl = TTL
	}
	return &RedisCache{client: client, log: log, ttl: ttl}
}

// Get returns the cached rows. A miss, a decode failure and a dead Redis are all
// "not cached": the caller reads the store and tries to fill it again.
func (c *RedisCache) Get(ctx context.Context, key string) ([]Wallet, bool) {
	raw, err := c.client.Get(ctx, key).Bytes()
	if err != nil {
		// `redis.Nil` is the ordinary miss — the common case, not a problem.
		if err != redis.Nil {
			c.log.Warn("balance cache: get", "error", err)
		}
		return nil, false
	}
	var rows []Wallet
	if err := json.Unmarshal(raw, &rows); err != nil {
		c.log.Warn("balance cache: decode", "error", err)
		return nil, false
	}
	return rows, true
}

// Put stores the rows. A failure is logged and dropped: the next read will try
// again, and until then the store answers.
func (c *RedisCache) Put(ctx context.Context, key string, rows []Wallet) {
	raw, err := json.Marshal(rows)
	if err != nil {
		c.log.Warn("balance cache: encode", "error", err)
		return
	}
	if err := c.client.Set(ctx, key, raw, c.ttl).Err(); err != nil {
		c.log.Warn("balance cache: set", "error", err)
	}
}

// Drop invalidates every aggregate.
//
// SCAN and not `DEL wallets:*`: DEL does not glob, and `KEYS` blocks the server
// while it walks the whole keyspace. The wallet aggregates are a few keys, but
// the pattern is the one that stays correct when there are many.
func (c *RedisCache) Drop(ctx context.Context) {
	var cursor uint64
	for {
		keys, next, err := c.client.Scan(ctx, cursor, "wallets:*", 100).Result()
		if err != nil {
			c.log.Warn("balance cache: scan", "error", err)
			return
		}
		if len(keys) > 0 {
			if err := c.client.Del(ctx, keys...).Err(); err != nil {
				c.log.Warn("balance cache: del", "error", err)
				return
			}
		}
		cursor = next
		if cursor == 0 {
			return
		}
	}
}

// Ping is the boot check. It does NOT fail startup: a cache that is down at boot
// is a cache that fills when it comes back, and refusing to start the API over it
// would take the menus down with it.
func (c *RedisCache) Ping(ctx context.Context) error {
	return c.client.Ping(ctx).Err()
}
