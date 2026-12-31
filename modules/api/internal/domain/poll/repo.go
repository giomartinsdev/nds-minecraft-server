package poll

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/shared/errs"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/shared/ids"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/shared/pgxdb"
)

// Repo is the Postgres persistence for polls.
type Repo struct {
	db pgxdb.Querier
}

// NewRepo returns the repository.
func NewRepo(db pgxdb.Querier) *Repo {
	return &Repo{db: db}
}

const pollColumns = `p.slug, p.title, p.owner_uuid, p.owner_name, p.ends_at, p.hide_results, p.position,
                     p.announced_at,
                     (SELECT count(*) FROM content.poll_options o WHERE o.poll_slug = p.slug)`

func scanPoll(row pgx.Row) (Poll, error) {
	var p Poll
	err := row.Scan(&p.Slug, &p.Title, &p.OwnerUUID, &p.OwnerName, &p.EndsAt, &p.HideResults, &p.Position, &p.AnnouncedAt, &p.Options)
	return p, err
}

// List returns the polls in display order. `position` first and slug as the
// tiebreak: two polls with the same position must not swap places between reads
// (the item would "jump" under the player's finger).
func (r *Repo) List(ctx context.Context) ([]Poll, error) {
	rows, err := r.db.Query(ctx, `
		SELECT `+pollColumns+` FROM content.polls p
		ORDER BY p.position ASC, p.slug ASC`)
	if err != nil {
		return nil, fmt.Errorf("list polls: %w", err)
	}
	defer rows.Close()

	out := []Poll{}
	for rows.Next() {
		poll, err := scanPoll(rows)
		if err != nil {
			return nil, fmt.Errorf("read poll: %w", err)
		}
		out = append(out, poll)
	}
	return out, rows.Err()
}

// Get reads one poll by slug.
func (r *Repo) Get(ctx context.Context, slug string) (Poll, error) {
	poll, err := scanPoll(r.db.QueryRow(ctx,
		`SELECT `+pollColumns+` FROM content.polls p WHERE p.slug = $1`, slug))
	if errors.Is(err, pgx.ErrNoRows) {
		return Poll{}, errs.ErrNotFound
	}
	if err != nil {
		return Poll{}, fmt.Errorf("read poll %q: %w", slug, err)
	}
	return poll, nil
}

// Create inserts a new poll with its owner. The slug is derived from the title
// (or from the timestamp, when the title has no letters): the screen is
// `poll:<slug>`, so the slug must be stable and unique, not pretty.
func (r *Repo) Create(ctx context.Context, title, ownerUUID, ownerName string) (Poll, error) {
	base := ids.Slug(title)
	if base == "" {
		base = "poll-" + pgxdb.ShortID()
	}
	for attempt := 0; attempt < 5; attempt++ {
		slug := base
		if attempt > 0 {
			slug = base + "-" + pgxdb.ShortID()[:4]
		}
		// Position = end of the queue. Two simultaneous creations can tie; the
		// slug tiebreak keeps the order stable either way.
		poll, err := scanPoll(r.db.QueryRow(ctx, `
			INSERT INTO content.polls (slug, title, owner_uuid, owner_name, position)
			VALUES ($1, $2, $3, $4, COALESCE((SELECT max(position) + 10 FROM content.polls), 10))
			ON CONFLICT (slug) DO NOTHING
			RETURNING slug, title, owner_uuid, owner_name, ends_at, hide_results, position, NULL, 0`,
			slug, title, ownerUUID, ownerName))
		if err == nil {
			return poll, nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return Poll{}, fmt.Errorf("create poll %q: %w", title, err)
		}
		// ErrNoRows means the slug already existed; retry with a suffix.
	}
	return Poll{}, fmt.Errorf("create poll %q: no free slug", title)
}

// SetHideResults turns suspense on or off.
func (r *Repo) SetHideResults(ctx context.Context, slug string, hide bool) error {
	tag, err := r.db.Exec(ctx, `
		UPDATE content.polls SET hide_results = $2, updated_at = now() WHERE slug = $1`, slug, hide)
	if err != nil {
		return fmt.Errorf("set suspense of %q: %w", slug, err)
	}
	if tag.RowsAffected() == 0 {
		return errs.ErrNotFound
	}
	return nil
}

// SetEndsAt sets (or removes, with nil) the deadline.
//
// It CLEARS `announced_at`: a new deadline is a new end, and an extended poll
// must be announced again when it closes. Without this, reopening a poll that
// was already broadcast would silence its second result forever.
func (r *Repo) SetEndsAt(ctx context.Context, slug string, endsAt *time.Time) error {
	tag, err := r.db.Exec(ctx, `
		UPDATE content.polls SET ends_at = $2, announced_at = NULL, updated_at = now()
		WHERE slug = $1`, slug, endsAt)
	if err != nil {
		return fmt.Errorf("set deadline of %q: %w", slug, err)
	}
	if tag.RowsAffected() == 0 {
		return errs.ErrNotFound
	}
	return nil
}

// Count is the total number of polls (`{total_polls}` placeholder).
func (r *Repo) Count(ctx context.Context) (int, error) {
	var total int
	if err := r.db.QueryRow(ctx, `SELECT count(*) FROM content.polls`).Scan(&total); err != nil {
		return 0, fmt.Errorf("count polls: %w", err)
	}
	return total, nil
}

/* ---------------------------------------------------------- announcements */

// PendingAnnouncements lists the polls whose deadline passed and that nobody
// announced yet, oldest deadline first.
//
// ## Why the queue is a query and not a job
//
// There is no cron in this service: "ended" is derived from the clock on every
// read. The plugin polls this route, so a poll that ended while the API was
// down is still announced when it comes back — the deadline is the fact, not the
// instant somebody happened to look.
func (r *Repo) PendingAnnouncements(ctx context.Context, now time.Time) ([]Poll, error) {
	rows, err := r.db.Query(ctx, `
		SELECT `+pollColumns+` FROM content.polls p
		WHERE p.ends_at IS NOT NULL AND p.ends_at <= $1
		  AND p.announced_at IS NULL
		ORDER BY p.ends_at ASC, p.slug ASC`, now)
	if err != nil {
		return nil, fmt.Errorf("pending announcements: %w", err)
	}
	defer rows.Close()

	out := []Poll{}
	for rows.Next() {
		poll, err := scanPoll(rows)
		if err != nil {
			return nil, fmt.Errorf("read pending announcement: %w", err)
		}
		out = append(out, poll)
	}
	return out, rows.Err()
}

// MarkAnnounced stamps the poll as broadcast. Repeating the call is harmless —
// the row exists, the timestamp moves — because the plugin may retry after a
// timeout that had already committed.
func (r *Repo) MarkAnnounced(ctx context.Context, slug string, at time.Time) error {
	tag, err := r.db.Exec(ctx, `
		UPDATE content.polls SET announced_at = $2, updated_at = now() WHERE slug = $1`, slug, at)
	if err != nil {
		return fmt.Errorf("mark %q announced: %w", slug, err)
	}
	if tag.RowsAffected() == 0 {
		return errs.ErrNotFound
	}
	return nil
}

/* ----------------------------------------------------------------- options */

// Options lists the options of ONE poll, most voted first. The tiebreak is the
// insertion position: without it, two options with zero votes would swap places
// between reads and the item would "jump" under the player's finger.
//
// With `orderByVotes=false` the order is only the position — ordering by votes
// would give away the result suspense hides.
func (r *Repo) Options(ctx context.Context, slug string, orderByVotes bool) ([]Option, error) {
	order := `ORDER BY o.position ASC, o.id ASC`
	if orderByVotes {
		order = `ORDER BY votes DESC, o.position ASC, o.id ASC`
	}
	rows, err := r.db.Query(ctx, `
		SELECT o.id, o.poll_slug, o.label, o.position, count(v.voter_uuid) AS votes
		FROM content.poll_options o
		LEFT JOIN content.poll_votes v ON v.option_id = o.id
		WHERE o.poll_slug = $1
		GROUP BY o.id, o.poll_slug, o.label, o.position
		`+order, slug)
	if err != nil {
		return nil, fmt.Errorf("list options of %q: %w", slug, err)
	}
	defer rows.Close()

	out := []Option{}
	for rows.Next() {
		var o Option
		if err := rows.Scan(&o.ID, &o.PollSlug, &o.Label, &o.Position, &o.Votes); err != nil {
			return nil, fmt.Errorf("read option: %w", err)
		}
		out = append(out, o)
	}
	return out, rows.Err()
}

// OptionByID reads one option with its vote total. `poll_slug` comes along: the
// service compares it with the click's poll to refuse a vote for an option of
// another poll (an old id that survived in the client).
func (r *Repo) OptionByID(ctx context.Context, id string) (Option, error) {
	var o Option
	err := r.db.QueryRow(ctx, `
		SELECT o.id, o.poll_slug, o.label, o.position, count(v.voter_uuid)
		FROM content.poll_options o
		LEFT JOIN content.poll_votes v ON v.option_id = o.id
		WHERE o.id = $1
		GROUP BY o.id, o.poll_slug, o.label, o.position`, id).
		Scan(&o.ID, &o.PollSlug, &o.Label, &o.Position, &o.Votes)
	if errors.Is(err, pgx.ErrNoRows) {
		return Option{}, errs.ErrNotFound
	}
	if err != nil {
		return Option{}, fmt.Errorf("read option %q: %w", id, err)
	}
	return o, nil
}

// Voters lists who voted for each option of one poll, alphabetically by name.
//
// It is read once per render, not once per option: an option count of 20 with a
// query each would be 20 round trips to draw one screen. The names are the
// player's choice of display — the vote table stores the name it saw at the time,
// which is the only one that makes sense here (the UUID is not a name).
func (r *Repo) Voters(ctx context.Context, slug string) (map[string][]string, error) {
	rows, err := r.db.Query(ctx, `
		SELECT option_id, voter_name FROM content.poll_votes
		WHERE poll_slug = $1
		ORDER BY lower(voter_name) ASC, voter_name ASC`, slug)
	if err != nil {
		return nil, fmt.Errorf("list voters of %q: %w", slug, err)
	}
	defer rows.Close()

	out := map[string][]string{}
	for rows.Next() {
		var optionID, name string
		if err := rows.Scan(&optionID, &name); err != nil {
			return nil, fmt.Errorf("read voter: %w", err)
		}
		out[optionID] = append(out[optionID], name)
	}
	return out, rows.Err()
}

// Delete removes the poll. Options and votes follow by ON DELETE CASCADE: a poll
// that is gone must not leave rows behind that the next read would have to
// remember to ignore.
func (r *Repo) Delete(ctx context.Context, slug string) error {
	tag, err := r.db.Exec(ctx, `DELETE FROM content.polls WHERE slug = $1`, slug)
	if err != nil {
		return fmt.Errorf("delete poll %q: %w", slug, err)
	}
	if tag.RowsAffected() == 0 {
		return errs.ErrNotFound
	}
	return nil
}

// AddOption inserts one option into the poll. It returns `created=false` when
// the label already exists there — a repeated click must say "the option
// already exists", not pretend it added again. The UNIQUE (poll_slug, label) is
// what holds off the double click: two simultaneous requests race and one of
// them does not insert.
func (r *Repo) AddOption(ctx context.Context, slug, label string) (Option, bool, error) {
	var id string
	err := r.db.QueryRow(ctx, `
		INSERT INTO content.poll_options (id, poll_slug, label, position)
		VALUES ($1, $2, $3, COALESCE((SELECT max(position) + 10 FROM content.poll_options WHERE poll_slug = $2), 10))
		ON CONFLICT (poll_slug, label) DO NOTHING
		RETURNING id`, "opt_"+pgxdb.ShortID(), slug, label).Scan(&id)
	created := true
	if errors.Is(err, pgx.ErrNoRows) {
		created = false
		if err := r.db.QueryRow(ctx, `
			SELECT id FROM content.poll_options WHERE poll_slug = $1 AND label = $2`, slug, label).
			Scan(&id); err != nil {
			return Option{}, false, fmt.Errorf("read existing option: %w", err)
		}
	} else if err != nil {
		return Option{}, false, fmt.Errorf("add option to %q: %w", slug, err)
	}

	optionRow, err := r.OptionByID(ctx, id)
	if err != nil {
		return Option{}, false, err
	}
	return optionRow, created, nil
}

/* ------------------------------------------------------------------- votes */

// Vote records `voterUUID`'s vote for `optionID` inside the poll. One vote per
// voter per poll: the UPSERT changes the option instead of adding a second row,
// which is what makes "change my mind" return the vote to the previous option
// with no special code.
//
// It returns `changed=false` when the vote was already for that option (a
// repeated click must not say "vote recorded" as if it were news).
func (r *Repo) Vote(ctx context.Context, slug, voterUUID, voterName, optionID string) (bool, error) {
	var previous string
	err := r.db.QueryRow(ctx, `
		SELECT option_id FROM content.poll_votes WHERE poll_slug = $1 AND voter_uuid = $2`,
		slug, voterUUID).Scan(&previous)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		previous = ""
	case err != nil:
		return false, fmt.Errorf("read current vote: %w", err)
	}
	if previous == optionID {
		return false, nil
	}

	_, err = r.db.Exec(ctx, `
		INSERT INTO content.poll_votes (poll_slug, voter_uuid, voter_name, option_id)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (poll_slug, voter_uuid) DO UPDATE
		SET option_id  = EXCLUDED.option_id,
		    voter_name = EXCLUDED.voter_name,
		    updated_at = now()`, slug, voterUUID, voterName, optionID)
	if err != nil {
		return false, fmt.Errorf("record vote: %w", err)
	}
	return true, nil
}

// VoteOf returns the id of the option `voterUUID` voted for in that poll. Empty
// means they did not vote.
func (r *Repo) VoteOf(ctx context.Context, slug, voterUUID string) (string, error) {
	var id string
	err := r.db.QueryRow(ctx, `
		SELECT option_id FROM content.poll_votes WHERE poll_slug = $1 AND voter_uuid = $2`,
		slug, voterUUID).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("read vote of %q in %q: %w", voterUUID, slug, err)
	}
	return id, nil
}
