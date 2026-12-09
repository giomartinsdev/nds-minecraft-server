// The announcement of a poll's result: the line the plugin broadcasts and the
// mark that stops it from being said twice.
//
// ## Why the API writes the line and not the plugin
//
// The result is data (who won, how many votes), and the sentence around it is
// curation like every other text in the menus — changing "Vencedor: X" must not
// need a jar rebuild. The plugin only owns the audience.
//
// ## Why the queue is "every ended poll with no announced_at"
//
// There is no cron here: "ended" is the clock. The plugin polls, gets whatever
// ended since the last mark, broadcasts it and stamps it. A restart in the
// middle replays at most one line, which is the safe direction — nobody misses
// the result of the poll they voted on.
package poll

import (
	"context"
	"fmt"
	"strings"

	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/shared/cqrs"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/shared/ui"
)

// AnnounceItem is one line of the announcement queue.
type AnnounceItem struct {
	// Slug is the id the plugin sends back to confirm the line went out.
	Slug string `json:"slug"`
	// Line is the chat text, already with `&` colour codes.
	Line string `json:"line"`
}

// AnnounceList is the queue: the polls whose result the server still owes the
// players.
type AnnounceList struct {
	Items []AnnounceItem `json:"items"`
}

// AnnounceQuery is the plugin asking "what should I say?".
type AnnounceQuery struct{}

// AnnounceCommand marks a poll as broadcast.
type AnnounceCommand struct{ Slug string }

// AnnounceQueue reads the polls whose deadline passed and nobody announced.
//
// The line is composed HERE, per poll, so the plugin does not need a copy of the
// vote counts nor a rule for ties.
func (m *Module) AnnounceQueue(ctx context.Context, _ AnnounceQuery) (cqrs.Outcome, error) {
	polls, err := m.repo.PendingAnnouncements(ctx, m.now())
	if err != nil {
		return cqrs.Outcome{}, err
	}
	out := make([]AnnounceItem, 0, len(polls))
	for _, poll := range polls {
		// A poll is never silent: if the options cannot be read the whole queue
		// fails, and the next poll is tried on the next tick. Saying "alguém
		// venceu" without the name would be worse than a delayed line.
		options, err := m.repo.Options(ctx, poll.Slug, true)
		if err != nil {
			return cqrs.Outcome{}, err
		}
		out = append(out, AnnounceItem{Slug: poll.Slug, Line: announceLine(poll, options)})
	}
	return cqrs.Outcome{Result: AnnounceList{Items: out}}, nil
}

// Announce marks one poll as broadcast. Repeating is harmless: the plugin may
// retry after a timeout whose write had already committed.
func (m *Module) Announce(ctx context.Context, cmd AnnounceCommand) (cqrs.Outcome, error) {
	if err := m.repo.MarkAnnounced(ctx, cmd.Slug, m.now()); err != nil {
		return cqrs.Outcome{}, err
	}
	return cqrs.Outcome{Result: ui.Result{OK: true}}, nil
}

// announceLine is the sentence for ONE ended poll. The cases are the ones a
// player would ask about: a winner, a tie, no vote at all, and a poll with no
// option.
//
// `options` must be ordered by votes (the repo does it); the ORDER is what makes
// "the first one is the winner" true without a second query.
func announceLine(poll Poll, options []Option) string {
	title := ui.StripColors(poll.Title)
	head := "&e&lEnquete encerrada: &f" + title

	voted := 0
	for _, o := range options {
		voted += o.Votes
	}
	switch {
	case len(options) == 0:
		return head + " &7— a enquete terminou sem opções."
	case voted == 0:
		return head + " &7— encerrada sem votos."
	}

	// A tie is a real outcome of a poll with more than two opinions, and picking
	// one side would be the server lying about its own vote.
	tied := []string{}
	for _, o := range options {
		if o.Votes < topVotes(options) || o.Votes == 0 {
			continue
		}
		tied = append(tied, fmt.Sprintf("&f%s &7(%s)", ui.StripColors(o.Label), votesText(o.Votes)))
	}
	if len(tied) > 1 {
		return head + " &7— &eEmpate&7: " + strings.Join(tied, " &7e ")
	}
	return head + " &7— &aVencedor: " + tied[0]
}

// votesText is "1 voto" / "2 votos": a result that says "(1 votos)" looks like a
// machine wrote it.
func votesText(n int) string {
	if n == 1 {
		return "1 voto"
	}
	return fmt.Sprintf("%d votos", n)
}

// topVotes is the highest count in an ALREADY ordered slice: the first row.
func topVotes(options []Option) int {
	if len(options) == 0 {
		return 0
	}
	return options[0].Votes
}
