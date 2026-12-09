package menu

import (
	"sync"
	"time"

	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/shared/ui"
)

// rosterTTL is how long the last online roster a player's client sent stays
// usable.
//
// ## Why the kernel remembers a roster at all
//
// The roster is the plugin's word: it travels on the clicks of screens that draw
// hearts (collection, donation, admin, home). The click that OPENS the Pix comes
// from the NDSCoin screen, which draws no hearts and therefore carries no
// roster — and the Pix recipient list would say "Ninguém online" with the server
// full. Remembering the roster the SAME player sent a click earlier keeps that
// screen honest WITHOUT inventing a second source of truth: it is still the
// plugin's list, from a moment ago.
//
// The TTL is long enough to survive a player standing still inside the NDSCoin
// and short enough that a roster from a previous session cannot resurrect a list
// of players who already left.
const rosterTTL = 30 * time.Minute

// rosterLimit is the most players one portrait may carry. The plugin sends the
// online list, which the server itself bounds; the cap only keeps a malformed
// body from turning memory into a leak.
const rosterLimit = 256

type rosterEntry struct {
	roster []ui.HeartOwner
	at     time.Time
}

// rosterMemory is the last online roster each player's client described. It is
// keyed by VIEWER on purpose: the list is what that client just showed, and two
// players can be on two different screens.
type rosterMemory struct {
	mu       sync.Mutex
	ttl      time.Duration
	byPlayer map[string]rosterEntry
}

func newRosterMemory(ttl time.Duration) *rosterMemory {
	return &rosterMemory{ttl: ttl, byPlayer: make(map[string]rosterEntry)}
}

// remember stores one portrait. An empty roster is not a portrait (the plugin
// sends one whenever the screen is relevant, even when nobody else is online),
// so it must not erase the previous list — the "Ninguém online" case is decided
// by the renderer after the viewer is removed, not here.
func (m *rosterMemory) remember(player string, roster []ui.HeartOwner, now time.Time) {
	if player == "" || len(roster) == 0 {
		return
	}
	if len(roster) > rosterLimit {
		roster = roster[:rosterLimit]
	}
	copied := make([]ui.HeartOwner, len(roster))
	copy(copied, roster)

	m.mu.Lock()
	defer m.mu.Unlock()
	for id, entry := range m.byPlayer {
		if now.Sub(entry.at) >= m.ttl {
			delete(m.byPlayer, id)
		}
	}
	m.byPlayer[player] = rosterEntry{roster: copied, at: now}
}

// recall returns the last roster of one player, or nil when it expired.
func (m *rosterMemory) recall(player string, now time.Time) []ui.HeartOwner {
	m.mu.Lock()
	defer m.mu.Unlock()
	entry, ok := m.byPlayer[player]
	if !ok {
		return nil
	}
	if now.Sub(entry.at) >= m.ttl {
		delete(m.byPlayer, player)
		return nil
	}
	return entry.roster
}
