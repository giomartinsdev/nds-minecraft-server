package guilds

import "time"

// GuildCreated is published when a player founds a guild. The founder becomes
// the owner row in the same transaction.
type GuildCreated struct {
	GuildID   string
	GuildName string
	Tag       string
	OwnerUUID string
	OwnerName string
	At        time.Time
}

func (GuildCreated) Name() string            { return "guild.created" }
func (e GuildCreated) OccurredAt() time.Time { return e.At }

// GuildUpdated is published when a guild changes its name or tag.
type GuildUpdated struct {
	GuildID   string
	GuildName string
	Tag       string
	At        time.Time
}

func (GuildUpdated) Name() string            { return "guild.updated" }
func (e GuildUpdated) OccurredAt() time.Time { return e.At }

// GuildInvited is published when a member is invited.
type GuildInvited struct {
	GuildID     string
	InvitedName string
	InvitedBy   string
	At          time.Time
}

func (GuildInvited) Name() string            { return "guild.invited" }
func (e GuildInvited) OccurredAt() time.Time { return e.At }

// GuildMemberJoined is published when an invitation is accepted.
type GuildMemberJoined struct {
	GuildID    string
	PlayerUUID string
	PlayerName string
	At         time.Time
}

func (GuildMemberJoined) Name() string            { return "guild.member_joined" }
func (e GuildMemberJoined) OccurredAt() time.Time { return e.At }

// GuildMemberLeft is published when the owner removes a member.
type GuildMemberLeft struct {
	GuildID    string
	PlayerUUID string
	PlayerName string
	At         time.Time
}

func (GuildMemberLeft) Name() string            { return "guild.member_left" }
func (e GuildMemberLeft) OccurredAt() time.Time { return e.At }

// GuildOwnerChanged is published when the current owner hands leadership to a
// member. Both member rows change role in the same transaction.
type GuildOwnerChanged struct {
	GuildID      string
	OldOwnerUUID string
	OldOwnerName string
	NewOwnerUUID string
	NewOwnerName string
	At           time.Time
}

func (GuildOwnerChanged) Name() string            { return "guild.owner_changed" }
func (e GuildOwnerChanged) OccurredAt() time.Time { return e.At }

// GuildRoleChanged is published when the owner promotes a member to co-leader
// or demotes them back. The audit journal keeps the before/after; this event is
// the same fact in the event stream, so moderation reads one timeline.
type GuildRoleChanged struct {
	GuildID    string
	PlayerUUID string
	PlayerName string
	Role       string
	At         time.Time
}

func (GuildRoleChanged) Name() string            { return "guild.role_changed" }
func (e GuildRoleChanged) OccurredAt() time.Time { return e.At }

// GuildMessageSent is published for every line of the guild chat. The body is
// part of the audit trail: the admin panel is where moderation reads it.
type GuildMessageSent struct {
	GuildID    string
	PlayerUUID string
	PlayerName string
	Body       string
	At         time.Time
}

func (GuildMessageSent) Name() string            { return "guild.message_sent" }
func (e GuildMessageSent) OccurredAt() time.Time { return e.At }

// GuildActiveChanged is published when a guild is inactivated or reactivated.
type GuildActiveChanged struct {
	GuildID string
	Active  bool
	At      time.Time
}

func (GuildActiveChanged) Name() string            { return "guild.active_changed" }
func (e GuildActiveChanged) OccurredAt() time.Time { return e.At }

// TagChosen is published when a player picks the tag shown on their profile.
type TagChosen struct {
	PlayerUUID string
	Tag        string
	At         time.Time
}

func (TagChosen) Name() string            { return "guild.tag_chosen" }
func (e TagChosen) OccurredAt() time.Time { return e.At }

// GuildTagColorChosen is published when the owner (or a co-leader) paints the
// tag of a guild. It carries the palette NAME ("red"), the same value the route
// hands to the plugin, so the journal does not have to translate a code back.
// The color is the GUILD's: one event covers every member wearing the tag.
type GuildTagColorChosen struct {
	GuildID    string
	Tag        string
	Color      string
	PlayerUUID string
	PlayerName string
	At         time.Time
}

func (GuildTagColorChosen) Name() string            { return "guild.tag_color_chosen" }
func (e GuildTagColorChosen) OccurredAt() time.Time { return e.At }
