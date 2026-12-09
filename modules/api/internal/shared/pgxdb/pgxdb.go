// Package pgxdb holds the small Postgres helpers the domain repositories share.
package pgxdb

import (
	"context"
	"crypto/rand"
	"encoding/hex"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// Querier is the subset of pgx a repository needs. Both the pool and a
// transaction satisfy it, so a repository method works inside or outside a
// transaction without a second implementation.
type Querier interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// ShortID returns 8 random hex characters. pgx has no id generator and the
// readable-prefix-plus-short-suffix shape is the one used across the repo.
func ShortID() string {
	var bytes [4]byte
	if _, err := rand.Read(bytes[:]); err != nil {
		return "00000000"
	}
	return hex.EncodeToString(bytes[:])
}
