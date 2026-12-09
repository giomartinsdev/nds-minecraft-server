package poll

import "time"

// PollCreated is published when a player creates a poll.
type PollCreated struct {
	Slug      string
	Title     string
	OwnerUUID string
	At        time.Time
}

func (PollCreated) Name() string            { return "poll.created" }
func (e PollCreated) OccurredAt() time.Time { return e.At }

// OptionAdded is published when the owner adds an option to their poll.
type OptionAdded struct {
	PollSlug string
	OptionID string
	Label    string
	// Created is false when the label already existed (the click repeated).
	Created bool
	At      time.Time
}

func (OptionAdded) Name() string            { return "poll.option_added" }
func (e OptionAdded) OccurredAt() time.Time { return e.At }

// PollUpdated is published when a poll changes its deadline or its suspense
// setting.
type PollUpdated struct {
	Slug        string
	HideResults bool
	EndsAt      *time.Time
	At          time.Time
}

func (PollUpdated) Name() string            { return "poll.updated" }
func (e PollUpdated) OccurredAt() time.Time { return e.At }

// PollVoteCast is published when a vote is recorded or moved to another option.
type PollVoteCast struct {
	PollSlug  string
	OptionID  string
	VoterUUID string
	// Changed is false when the vote already belonged to that option.
	Changed bool
	At      time.Time
}

func (PollVoteCast) Name() string            { return "poll.vote_cast" }
func (e PollVoteCast) OccurredAt() time.Time { return e.At }

// PollDeleted is published when the owner (or an admin) erases a poll. The
// options and the votes go with it, by cascade — the event carries the title
// because after the DELETE there is no row left to ask.
type PollDeleted struct {
	Slug      string
	Title     string
	OwnerUUID string
	At        time.Time
}

func (PollDeleted) Name() string            { return "poll.deleted" }
func (e PollDeleted) OccurredAt() time.Time { return e.At }
