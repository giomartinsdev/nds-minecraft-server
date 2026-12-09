package balance_test

import (
	"context"
	"io"
	"log/slog"
	"testing"

	"github.com/redis/go-redis/v9"
	tcredis "github.com/testcontainers/testcontainers-go/modules/redis"

	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/domain/balance"
)

// The memory cache in the scenarios proves the CONTRACT; this proves the
// implementation that actually runs in production. The risky part is `Drop`:
// `DEL wallets:*` does not glob, and `KEYS` would block the server — so the key
// has to be gone after a SCAN+DEL, and nothing else may be.
func TestRedisCacheDropInvalidates(t *testing.T) {
	ctx := context.Background()

	container, err := tcredis.Run(ctx, "redis:7-alpine")
	if err != nil {
		t.Skipf("docker unavailable: %v", err)
	}
	t.Cleanup(func() { _ = container.Terminate(ctx) })

	url, err := container.ConnectionString(ctx)
	if err != nil {
		t.Fatalf("connection string: %v", err)
	}
	options, err := redis.ParseURL(url)
	if err != nil {
		t.Fatalf("parse url: %v", err)
	}
	client := redis.NewClient(options)
	t.Cleanup(func() { _ = client.Close() })

	cache := balance.NewRedisCache(client, slog.New(slog.NewTextHandler(io.Discard, nil)), 0)
	want := []balance.Wallet{{UUID: "u1", Name: "Alex", Balance: 42}}

	cache.Put(ctx, balance.Key([]string{"u1"}), want)
	got, ok := cache.Get(ctx, balance.Key([]string{"u1"}))
	if !ok {
		t.Fatal("value should be cached right after Put")
	}
	if len(got) != 1 || got[0].Balance != 42 {
		t.Fatalf("cached %+v, expected %+v", got, want)
	}

	// An unrelated key must survive: `Drop` is about the wallet aggregates, and a
	// FLUSHALL would take whatever else ever shares this Redis with it.
	if err := client.Set(ctx, "outra:chave", "x", 0).Err(); err != nil {
		t.Fatalf("set foreign key: %v", err)
	}

	cache.Drop(ctx)

	if _, ok := cache.Get(ctx, balance.Key([]string{"u1"})); ok {
		t.Fatal("Drop deve invalidar o agregado")
	}
	if err := client.Get(ctx, "outra:chave").Err(); err != nil {
		t.Fatalf("Drop must not touch keys outside wallets:*: %v", err)
	}
}
