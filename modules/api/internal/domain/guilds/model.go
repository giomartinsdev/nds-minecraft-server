// Package guilds owns the clans of the server: a group with a name and a tag,
// an internal chat, invites and the ranking that adds up its members.
//
// ## A player belongs to MORE THAN ONE guild
//
// Nothing here enforces "one guild per player": `guild.members` is keyed by
// (guild, player), so the same person can be in two clans at once. The guild
// list of a screen only ever lists the guilds of the VIEWER, which is what keeps
// that multiplicity private — the only public part is the tag the player
// chooses to show.
//
// ## Inactivation is a flag, never a DELETE
//
// Deactivating keeps every member, invite and message: the admin panel can audit
// a guild after it left the lists, and reactivating puts it back exactly as it
// was. A deleted guild would take the moderation trail with it.
package guilds

import "time"

// Guild is one clan. `Tag` is the short public label ("LOB"); the brackets are a
// rendering detail and never enter the database. `Color` is the palette NAME
// ("red") of the tag, chosen by the owner — a look of the GUILD, so every
// member that shows the tag wears the same color.
type Guild struct {
	ID        string
	Name      string
	Tag       string
	Color     string
	OwnerUUID string
	OwnerName string
	Active    bool
	// Members rides the list reads so the lore does not need one query per row.
	Members int
	// CreatedAt is the moderation trail: when the guild came into existence.
	CreatedAt time.Time
}

// Member is one player inside a guild. `Role` is RoleOwner, RoleCoLeader or
// RoleMember; the owner is also a member row, so the list has no special case.
type Member struct {
	GuildID    string
	PlayerUUID string
	PlayerName string
	Role       string
	JoinedAt   time.Time
}

// Invite is a pending invitation. It carries the NAME the owner typed, because
// the API has no player directory: the UUID is resolved from the accepter's own
// identity when they click the invite, which is also the only moment the server
// can be sure who they are. The color is the tag's, painted by the guild.
type Invite struct {
	GuildID    string
	GuildName  string
	GuildTag   string
	GuildColor string
	PlayerUUID string
	PlayerName string
	InvitedBy  string
	CreatedAt  time.Time
}

// Message is one line of the guild chat.
type Message struct {
	ID         int64
	GuildID    string
	PlayerUUID string
	PlayerName string
	Body       string
	CreatedAt  time.Time
}

// GuildRank is one row of the ranking: the guild and the SUM of its members on
// one axis. The sum is a cache read (`content.player_stats`), exactly like the player
// scoreboard — a guild is as fresh as the profiles its members opened.
type GuildRank struct {
	GuildID string
	Name    string
	Tag     string
	Members int
	Total   int64
}

// MemberRank is one member inside the guild ranking. A member with no cached
// snapshot has Total zero instead of disappearing: the guild still has them.
type MemberRank struct {
	PlayerUUID string
	PlayerName string
	Role       string
	Total      int64
}

// Roles. The owner is a member row like everybody else (`owner_uuid` is the
// shortcut the guild carries); the co-leader is the owner's delegate.
const (
	RoleOwner    = "owner"
	RoleCoLeader = "co_leader"
	RoleMember   = "member"
)

// canManage answers the top permission question of a guild: renaming, retagging,
// deactivating and choosing co-leaders belong to the owner (and to the admin —
// the panel audits every guild).
func canManage(admin bool, g Guild, playerUUID string) bool {
	return admin || g.OwnerUUID == playerUUID
}

// canInvite is the co-leader's one power: the owner and the co-leader bring
// people in. It is deliberately separate from canManage — a co-leader invites,
// but does not rename, retag or deactivate.
func canInvite(role string) bool {
	return role == RoleOwner || role == RoleCoLeader
}

// canPaint is who paints the tag of a guild. The color is a look of the GUILD,
// not a preference of the viewer, so it is the owner's decision — with the
// co-leader, who already brings people in, sharing it. A plain member sees the
// color and never changes it.
func canPaint(role string) bool {
	return role == RoleOwner || role == RoleCoLeader
}

// canKick is the hierarchy of the kick: the owner removes anybody but
// themselves; a co-leader removes plain members, never another co-leader and
// never the owner. A co-leader who could remove their peers would be able to
// empty the guild one click at a time.
func canKick(viewer, target string) bool {
	switch viewer {
	case RoleOwner:
		return target != RoleOwner
	case RoleCoLeader:
		return target == RoleMember
	}
	return false
}
