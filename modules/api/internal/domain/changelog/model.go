// Package changelog owns the server's changelog: the admin publishes an entry
// by hand from /ndsa, and the world board shows the latest one.
//
// The changelog is a READ-mostly feature: the plugin polls GET /v1/changelog
// every minute and draws the latest entry on a TextDisplay. There is no write
// route: publishing only happens through the admin screen, where the admin flag
// is checked on every action and every prompt answer.
package changelog

import "time"

// Name is the module id in the admin switchboard and the kernel's flags.
const Name = "changelog"

// Screen is the admin screen on /ndsa; AdminKey is its door.
const (
	Screen   = "admin_changelog"
	AdminKey = "ndsa.changelog"
)

// Actions and prompts of the manual publishing flow.
const (
	ActionNew   = "changelog_new"
	PromptTitle = "changelog_title"
	PromptBody  = "changelog_body"
)

// ItemKeyPrefix + entry id is one entry row drawn by the admin renderer. These
// rows are derived, never stored in screen_items.
const ItemKeyPrefix = "changelog.item."

// Bounds keep one prompt answer from becoming a wall of text on the board.
// The title is carried base64-encoded inside the second prompt's id, so a
// short title also keeps the prompt id small.
const (
	MaxTitleRunes = 60
	MaxBodyRunes  = 600
)

// HiddenKeys hides the /ndsa door while the module is turned off.
func HiddenKeys() map[string][]string {
	return map[string][]string{"ndsa": {AdminKey}}
}

// Entry is one published changelog entry.
type Entry struct {
	ID         int64     `json:"id"`
	Title      string    `json:"title"`
	Body       string    `json:"body"`
	AuthorUUID string    `json:"author_uuid"`
	AuthorName string    `json:"author_name"`
	CreatedAt  time.Time `json:"created_at"`
}

// Snapshot is the wire answer of GET /v1/changelog. Latest is nil when no
// entry has ever been published (or the module is switched off).
type Snapshot struct {
	Latest *Entry `json:"latest"`
}
