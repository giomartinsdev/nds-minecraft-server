package balance

import (
	"context"
	"sync"
)

// MemoryCache is the cache for tests and for the degraded boot path.
//
// It exists so a scenario can prove the cache's two properties — a second read
// does not reach the store, and a write makes the next read reach it again —
// without standing a Redis up. The PRODUCTION cache is Redis; this one is the
// same contract in a map.
type MemoryCache struct {
	mu      sync.Mutex
	entries map[string]memoryEntry
	// Hits and Misses are how the steps assert "the second read did not reach the
	// database": counting at the cache is the only place that can tell.
	Hits   int
	Misses int
}

type memoryEntry struct {
	rows []Wallet
}

// NewMemoryCache returns an empty cache.
func NewMemoryCache() *MemoryCache {
	return &MemoryCache{entries: make(map[string]memoryEntry)}
}

// Get returns the rows, or a miss.
func (c *MemoryCache) Get(_ context.Context, key string) ([]Wallet, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	entry, ok := c.entries[key]
	if !ok {
		c.Misses++
		return nil, false
	}
	c.Hits++
	return entry.rows, true
}

// Put stores the rows.
func (c *MemoryCache) Put(_ context.Context, key string, rows []Wallet) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.entries[key] = memoryEntry{rows: rows}
}

// Drop invalidates everything.
func (c *MemoryCache) Drop(_ context.Context) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.entries = make(map[string]memoryEntry)
}

// Clear is Drop for the tests, kept named so a reader sees which one is the
// production contract.
func (c *MemoryCache) Clear() { c.Drop(context.Background()) }
