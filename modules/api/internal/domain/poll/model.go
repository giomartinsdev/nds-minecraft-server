// Package poll owns enquetes: options the owner defines, one vote per player
// per poll, deadlines and suspense.
//
// ## One vote per voter per poll
//
// `content.poll_votes` has one row per voter per poll, so changing your mind is an
// UPSERT and there is no counter to correct.
//
// ## Suspense changes the ORDER too
//
// Hiding the number and still sorting by votes gives the result away: the top
// option is the most voted. With `hide_results` the order falls back to the
// insertion position.
package poll

import "time"

// Poll is one question the owner created, with N options to vote on.
type Poll struct {
	Slug  string
	Title string
	// OwnerUUID is who created the poll. The owner manages the options and the
	// controls inside the poll; admins manage every poll.
	OwnerUUID   string
	OwnerName   string
	EndsAt      *time.Time
	HideResults bool
	Position    int
	// AnnouncedAt is when the server already broadcast the result. It is the
	// plugin's "I said it" mark, and it is the only reason a poll leaves the
	// announcement queue.
	AnnouncedAt *time.Time
	// Options is how many options the poll has. It rides the list reads so the
	// lore does not need one query per row.
	Options int
}

// Ended reports whether the deadline has passed. It is derived from the clock on
// read, never a flag somebody must flip at midnight.
func (p Poll) Ended(now time.Time) bool {
	return p.EndsAt != nil && !now.Before(*p.EndsAt)
}

// Option is one choice inside a poll, with its live vote total.
type Option struct {
	ID       string
	PollSlug string
	Label    string
	Position int
	Votes    int
}
