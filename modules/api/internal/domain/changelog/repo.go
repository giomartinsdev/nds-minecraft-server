package changelog

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Repo reads and writes the changelog table.
type Repo struct {
	db *pgxpool.Pool
}

// NewRepo wires the pool.
func NewRepo(db *pgxpool.Pool) *Repo { return &Repo{db: db} }

const entryColumns = `id, title, body, author_uuid, author_name, created_at`

// Latest returns the newest entry. The boolean is false on an empty table.
func (r *Repo) Latest(ctx context.Context) (Entry, bool, error) {
	entry, err := scanEntry(r.db.QueryRow(ctx, `
		SELECT `+entryColumns+`
		FROM content.changelog
		ORDER BY created_at DESC, id DESC
		LIMIT 1`))
	switch {
	case err == nil:
		return entry, true, nil
	case errors.Is(err, pgx.ErrNoRows):
		return Entry{}, false, nil
	default:
		return Entry{}, false, fmt.Errorf("latest changelog: %w", err)
	}
}

// List returns the newest entries first, capped at limit.
func (r *Repo) List(ctx context.Context, limit int) ([]Entry, error) {
	if limit < 1 {
		limit = 50
	}
	rows, err := r.db.Query(ctx, `
		SELECT `+entryColumns+`
		FROM content.changelog
		ORDER BY created_at DESC, id DESC
		LIMIT $1`, limit)
	if err != nil {
		return nil, fmt.Errorf("list changelog: %w", err)
	}
	defer rows.Close()
	entries := make([]Entry, 0, limit)
	for rows.Next() {
		entry, err := scanEntry(rows)
		if err != nil {
			return nil, fmt.Errorf("scan changelog: %w", err)
		}
		entries = append(entries, entry)
	}
	return entries, rows.Err()
}

// Add stores one entry and returns it with the database timestamp.
func (r *Repo) Add(ctx context.Context, title, body, authorUUID, authorName string) (Entry, error) {
	entry, err := scanEntry(r.db.QueryRow(ctx, `
		INSERT INTO content.changelog (title, body, author_uuid, author_name)
		VALUES ($1, $2, $3, $4)
		RETURNING `+entryColumns, title, body, authorUUID, authorName))
	if err != nil {
		return Entry{}, fmt.Errorf("add changelog: %w", err)
	}
	return entry, nil
}

func scanEntry(row pgx.Row) (Entry, error) {
	var entry Entry
	err := row.Scan(&entry.ID, &entry.Title, &entry.Body,
		&entry.AuthorUUID, &entry.AuthorName, &entry.CreatedAt)
	return entry, err
}
