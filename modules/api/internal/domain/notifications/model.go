// Package notifications is the live feed the plugin drains every couple of
// seconds: the same novidades the inbox already derives, filtered by the
// player's switches, plus the admin notices and the guild invites.
//
// ## Why it is not a second inbox
//
// The inbox owns the derived UNION (sales, purchases, Pix, missions, dailies,
// welcome, ended polls). Duplicating that query here would be a second source of
// the same truth. The feed reuses {@link inbox.Module.EventsSince} and only
// adds the two kinds that have no other table to derive from: the admin notice
// (a row in `notices`) and the guild invite (a row in `guild_invites`).
//
// ## Read versus push
//
// The feed is a READ. Its cursor travels in the request, held in the plugin's
// memory; no table records "the last notice shown". Rendering the inbox is still
// the only gesture that moves the watermark, so a notice pushed to the screen
// never silently marks the chest as read.
package notifications

import (
	"time"

	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/shared/ui"
)

// Name is the module id in the admin switchboard and the kernel's flags.
const Name = "notifications"

// ItemKeyPrefix + kind is one switch row. These rows are derived by the
// renderer, not stored in `screen_items`.
const ItemKeyPrefix = "notifications.item."

// ActionToggle flips one kind. The kind id travels in the Ref.
const ActionToggle = "notifications_toggle"

// ActionAll restores every kind at once (the "Ligar tudo" row).
const ActionAll = "notifications_all"

// ActionNoticeAll / ActionNoticePlayer are the two admin buttons. They only ask
// for the text; the answers are the prompts below.
const (
	ActionNoticeAll    = "notice_all"
	ActionNoticePlayer = "notice_player"
)

// PickScreen is the head picker the "Avisar jogador" button opens: choosing a
// person is a click on a face, not a name typed in chat.
const PickScreen = "notice_pick"

// PickKeyPrefix + "<uuid>|<name>" is one online player in the picker.
const PickKeyPrefix = "notice_pick.item."

// ActionNoticePicked turns the clicked head into the message prompt (the target
// travels in the Ref). ActionNoticeTyped keeps the old "Jogador: mensagem" flow
// reachable — someone offline has no head to click.
const (
	ActionNoticePicked = "notice_player_picked"
	ActionNoticeTyped  = "notice_player_typed"
)

// PromptNoticeAll / PromptNoticePlayer are the chat answers of the admin flow.
// PromptNoticeTo is the message for an ALREADY chosen head: its id carries
// "<uuid>|<name>" after the colon.
const (
	PromptNoticeAll    = "notice_all"
	PromptNoticePlayer = "notice_player"
	PromptNoticeTo     = "notice_player_to"
)

// Screen is the player's preferences screen; AdminScreen is the door on `/ndsa`.
const (
	Screen      = "notifications"
	AdminScreen = "admin_notices"
)

// HiddenKeys are the seed rows removed while the module is off. The home door
// lives in `screen_items` (`main.notifications`), so the kernel hides it by key
// — the same mechanism the hearts, Pix, NDSCoin and guilds doors use.
func HiddenKeys() map[string][]string {
	return map[string][]string{"nds": {"main.notifications"}}
}

// DefaultLookback is the window a feed uses when the caller sends no `since`.
// It is the inbox window: "the player never told us where to start" is the same
// question there and here, so the answer is the same month.
const DefaultLookback = 30 * 24 * time.Hour

// capEvents bounds one feed answer. It is smaller than the inbox list: the
// plugin shows one notice at a time and the rest waits in the queue, so a long
// absence must not hand it a page of history.
const capEvents = 20

// capChat bounds the guild lines one answer carries. The chat is drawn as real
// chat lines, not one per poll: a burst that happened while the plugin was away
// must not turn into a wall of text on the next tick.
const capChat = 12

// Kind is one class of news the player can silence.
type Kind struct {
	ID       string
	Label    string
	Material string
}

// Kinds is the closed catalog the screen draws and the feed filters by. Order is
// the screen's order: the money first, then the rewards, then the server.
var Kinds = []Kind{
	{"sale", "Vendas", "EMERALD"},
	{"buy", "Compras", "GOLD_INGOT"},
	{"pix_in", "Pix recebido", "GOLD_NUGGET"},
	{"pix_out", "Pix enviado", "GOLD_NUGGET"},
	{"mission", "Missões", "EXPERIENCE_BOTTLE"},
	{"daily", "Resgate diário", "SUNFLOWER"},
	{"welcome", "Boas-vindas", "SUNFLOWER"},
	{"poll", "Enquetes", "BOOK"},
	{"order", "Ordens", "WRITABLE_BOOK"},
	{"notice", "Avisos do servidor", "BELL"},
	{"guild", "Convites de guilda", "SHIELD"},
	{"guild_chat", "Chat da guilda", "WRITABLE_BOOK"},
}

// kindOf finds a catalog entry; the second return is false for an id the screen
// never drew.
func kindOf(id string) (Kind, bool) {
	for _, kind := range Kinds {
		if kind.ID == id {
			return kind, true
		}
	}
	return Kind{}, false
}

// FeedRequest is one player in the plugin's batch.
type FeedRequest struct {
	UUID  string
	Name  string
	Since time.Time
	// Stats is the live mission portrait the plugin sends on every poll. Nil
	// means "not sent" (an older plugin, or a player whose portrait was not
	// read this tick): the feed then skips the completion notice instead of
	// guessing progress from zero.
	Stats *ui.Stats
}

// Feed is one player's answer: the badge number and the events after `since`.
type Feed struct {
	UUID   string      `json:"uuid"`
	Unread int         `json:"unread"`
	Events []FeedEvent `json:"events"`
}

// FeedEvent is the wire shape of one notice. It mirrors the inbox event on
// purpose: the plugin draws both with the same action-bar vocabulary.
type FeedEvent struct {
	ID       string    `json:"id"`
	Kind     string    `json:"kind"`
	At       time.Time `json:"at"`
	Title    string    `json:"title"`
	Detail   string    `json:"detail"`
	Material string    `json:"material"`
}

// Answer is the batch answer. `Now` is resolved once for the whole batch, so
// every feed in one poll shares a clock.
type Answer struct {
	Now   time.Time `json:"now"`
	Feeds []Feed    `json:"feeds"`
}
