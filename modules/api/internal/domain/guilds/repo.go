package guilds

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/shared/errs"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/shared/pgxdb"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ErrTagTaken means another guild already owns the tag. The service turns it
// into a sentence; the caller must always get a refusal, never a raw 500.
var ErrTagTaken = errors.New("guild tag already taken")

// ErrOwnerChanged means the guild changed owner between the screen render and
// the confirmation click. The service refuses the stale click cleanly.
var ErrOwnerChanged = errors.New("guild owner changed")

// Repo is the guilds persistence.
type Repo struct {
	db *pgxpool.Pool
}

// NewRepo wires the pool.
func NewRepo(db *pgxpool.Pool) *Repo { return &Repo{db: db} }

const guildColumns = `
	g.id, g.name, g.tag, g.color, g.owner_uuid, g.owner_name, g.active, g.created_at,
	(SELECT count(*) FROM guild.members mm WHERE mm.guild_id = g.id)`

func scanGuild(row interface{ Scan(...any) error }) (Guild, error) {
	var g Guild
	err := row.Scan(&g.ID, &g.Name, &g.Tag, &g.Color, &g.OwnerUUID, &g.OwnerName,
		&g.Active, &g.CreatedAt, &g.Members)
	if errors.Is(err, pgx.ErrNoRows) {
		return Guild{}, errs.ErrNotFound
	}
	return g, err
}

// Create inserts the guild and the owner membership in ONE transaction: a guild
// without its owner would be an orphan nobody could manage.
func (r *Repo) Create(ctx context.Context, name, tag, ownerUUID, ownerName string) (Guild, error) {
	id := pgxdb.ShortID()
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return Guild{}, fmt.Errorf("begin guild: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(ctx, `
		INSERT INTO guild.registry (id, name, tag, owner_uuid, owner_name)
		VALUES ($1, $2, $3, $4, $5)`, id, name, tag, ownerUUID, ownerName); err != nil {
		if isUnique(err) {
			return Guild{}, ErrTagTaken
		}
		return Guild{}, fmt.Errorf("insert guild: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO guild.members (guild_id, player_uuid, player_name, role)
		VALUES ($1, $2, $3, 'owner')`, id, ownerUUID, ownerName); err != nil {
		return Guild{}, fmt.Errorf("insert guild owner: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return Guild{}, fmt.Errorf("commit guild: %w", err)
	}
	return Guild{
		ID: id, Name: name, Tag: tag, OwnerUUID: ownerUUID,
		OwnerName: ownerName, Active: true, Members: 1,
	}, nil
}

func isUnique(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

// Get reads one guild, active or not: the detail screen decides what a viewer
// may do with an inactive one.
func (r *Repo) Get(ctx context.Context, id string) (Guild, error) {
	row := r.db.QueryRow(ctx, `SELECT `+guildColumns+` FROM guild.registry g WHERE g.id = $1`, id)
	return scanGuild(row)
}

// ListForPlayer returns the ACTIVE guilds of one player, ordered by name. It is
// the only list the player hub uses, which is why the same person can see two
// guilds and a stranger sees none of them.
func (r *Repo) ListForPlayer(ctx context.Context, playerUUID string) ([]Guild, error) {
	rows, err := r.db.Query(ctx, `
		SELECT `+guildColumns+`
		FROM guild.registry g
		JOIN guild.members m ON m.guild_id = g.id
		WHERE m.player_uuid = $1 AND g.active
		ORDER BY lower(g.name)`, playerUUID)
	if err != nil {
		return nil, fmt.Errorf("list guilds of player: %w", err)
	}
	return collectGuilds(rows)
}

// ByTag finds the guild that owns a tag. The lookup ignores case because the
// tag is TYPED by humans in `/nds guild <tag> <mensagem>`: refusing `lob` because
// the row says `LOB` would be a shift-key bug, not a rule.
func (r *Repo) ByTag(ctx context.Context, tag string) (Guild, error) {
	row := r.db.QueryRow(ctx,
		`SELECT `+guildColumns+` FROM guild.registry g WHERE upper(g.tag) = upper($1)`,
		strings.TrimSpace(tag))
	return scanGuild(row)
}

// ListAll is the admin list: every guild, active first. The panel is invisible
// to players (the kernel gates the screen), so it can show the inactive ones.
func (r *Repo) ListAll(ctx context.Context) ([]Guild, error) {
	rows, err := r.db.Query(ctx, `
		SELECT `+guildColumns+`
		FROM guild.registry g
		ORDER BY g.active DESC, lower(g.name)`)
	if err != nil {
		return nil, fmt.Errorf("list all guilds: %w", err)
	}
	return collectGuilds(rows)
}

func collectGuilds(rows interface {
	Next() bool
	Scan(...any) error
	Err() error
	Close()
}) ([]Guild, error) {
	defer rows.Close()
	var out []Guild
	for rows.Next() {
		g, err := scanGuild(rows)
		if err != nil {
			return nil, fmt.Errorf("scan guild: %w", err)
		}
		out = append(out, g)
	}
	return out, rows.Err()
}

// Members lists the members with the owner first.
func (r *Repo) Members(ctx context.Context, guildID string) ([]Member, error) {
	rows, err := r.db.Query(ctx, `
		SELECT guild_id, player_uuid, player_name, role, joined_at
		FROM guild.members
		WHERE guild_id = $1
		ORDER BY CASE role WHEN 'owner' THEN 0 WHEN 'co_leader' THEN 1 ELSE 2 END,
		         lower(player_name)`, guildID)
	if err != nil {
		return nil, fmt.Errorf("list guild members: %w", err)
	}
	defer rows.Close()
	var out []Member
	for rows.Next() {
		var m Member
		if err := rows.Scan(&m.GuildID, &m.PlayerUUID, &m.PlayerName, &m.Role, &m.JoinedAt); err != nil {
			return nil, fmt.Errorf("scan guild member: %w", err)
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// MemberByUUID finds one member by identity. The member row of the screen is a
// head, so its key carries the uuid and the click resolves it here.
func (r *Repo) MemberByUUID(ctx context.Context, guildID, playerUUID string) (Member, error) {
	var m Member
	err := r.db.QueryRow(ctx, `
		SELECT guild_id, player_uuid, player_name, role, joined_at
		FROM guild.members
		WHERE guild_id = $1 AND player_uuid = $2`, guildID, playerUUID).
		Scan(&m.GuildID, &m.PlayerUUID, &m.PlayerName, &m.Role, &m.JoinedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Member{}, errs.ErrNotFound
	}
	return m, err
}

// IsMember answers whether the player is in the guild. Chat and accepting an
// invite are the actions that need it.
func (r *Repo) IsMember(ctx context.Context, guildID, playerUUID string) (bool, error) {
	var exists bool
	err := r.db.QueryRow(ctx, `
		SELECT EXISTS (SELECT 1 FROM guild.members WHERE guild_id = $1 AND player_uuid = $2)`,
		guildID, playerUUID).Scan(&exists)
	return exists, err
}

// RoleOf is the member role of one player, or "" when they are not a member.
// The empty answer is not an error: every permission check has to work for
// somebody who is not in the guild (the screen is open to admins too).
func (r *Repo) RoleOf(ctx context.Context, guildID, playerUUID string) (string, error) {
	var role string
	err := r.db.QueryRow(ctx, `
		SELECT role FROM guild.members WHERE guild_id = $1 AND player_uuid = $2`,
		guildID, playerUUID).Scan(&role)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("guild role: %w", err)
	}
	return role, nil
}

// SetRole promotes or demotes one member. The owner row is refused by the
// SERVICE (model.canKick answers "who may touch whom"); the repo just writes.
func (r *Repo) SetRole(ctx context.Context, guildID, playerUUID, role string) error {
	_, err := r.db.Exec(ctx, `
		UPDATE guild.members SET role = $3
		WHERE guild_id = $1 AND player_uuid = $2`, guildID, playerUUID, role)
	if err != nil {
		return fmt.Errorf("set guild role: %w", err)
	}
	return nil
}

// AddMember joins a player. The role is never overwritten: the owner who
// re-accepts a stale invite stays the owner.
func (r *Repo) AddMember(ctx context.Context, guildID, playerUUID, playerName, role string) error {
	if role == "" {
		role = "member"
	}
	_, err := r.db.Exec(ctx, `
		INSERT INTO guild.members (guild_id, player_uuid, player_name, role)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (guild_id, player_uuid) DO UPDATE
		SET player_name = EXCLUDED.player_name`, guildID, playerUUID, playerName, role)
	if err != nil {
		return fmt.Errorf("add guild member: %w", err)
	}
	return nil
}

// RemoveMember expels one player. The owner is refused by the SERVICE: the repo
// would happily delete the row and orphan the guild.
func (r *Repo) RemoveMember(ctx context.Context, guildID, playerUUID string) error {
	_, err := r.db.Exec(ctx, `
		DELETE FROM guild.members WHERE guild_id = $1 AND player_uuid = $2`,
		guildID, playerUUID)
	if err != nil {
		return fmt.Errorf("remove guild member: %w", err)
	}
	return nil
}

// TransferOwnership moves leadership to another member in ONE transaction:
// the guild row and both member roles agree, or nothing changes.
func (r *Repo) TransferOwnership(ctx context.Context, guildID, oldOwnerUUID, newOwnerUUID, newOwnerName string) error {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin guild transfer: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	tag, err := tx.Exec(ctx, `
		UPDATE guild.registry SET owner_uuid = $2, owner_name = $3, updated_at = now()
		WHERE id = $1 AND owner_uuid = $4`,
		guildID, newOwnerUUID, newOwnerName, oldOwnerUUID)
	if err != nil {
		return fmt.Errorf("transfer guild owner: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrOwnerChanged
	}
	if _, err := tx.Exec(ctx, `
		UPDATE guild.members SET role = 'member'
		WHERE guild_id = $1 AND role = 'owner' AND player_uuid <> $2`,
		guildID, newOwnerUUID); err != nil {
		return fmt.Errorf("demote old guild owner: %w", err)
	}
	tag, err = tx.Exec(ctx, `
		UPDATE guild.members SET role = 'owner', player_name = $3
		WHERE guild_id = $1 AND player_uuid = $2`,
		guildID, newOwnerUUID, newOwnerName)
	if err != nil {
		return fmt.Errorf("promote new guild owner: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return errs.ErrNotFound
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit guild transfer: %w", err)
	}
	return nil
}

// Rename changes the display name.
func (r *Repo) Rename(ctx context.Context, guildID, name string) error {
	_, err := r.db.Exec(ctx, `UPDATE guild.registry SET name = $2, updated_at = now() WHERE id = $1`,
		guildID, name)
	if err != nil {
		return fmt.Errorf("rename guild: %w", err)
	}
	return nil
}

// Retag changes the tag, with the same unique rule as creation.
func (r *Repo) Retag(ctx context.Context, guildID, tag string) error {
	_, err := r.db.Exec(ctx, `UPDATE guild.registry SET tag = $2, updated_at = now() WHERE id = $1`,
		guildID, tag)
	if isUnique(err) {
		return ErrTagTaken
	}
	if err != nil {
		return fmt.Errorf("retag guild: %w", err)
	}
	return nil
}

// SetActive flips the guild in or out of the lists.
func (r *Repo) SetActive(ctx context.Context, guildID string, active bool) error {
	_, err := r.db.Exec(ctx, `UPDATE guild.registry SET active = $2, updated_at = now() WHERE id = $1`,
		guildID, active)
	if err != nil {
		return fmt.Errorf("set guild active: %w", err)
	}
	return nil
}

// SetGuildTagColor paints the tag of one guild. The caller has already validated
// the palette name and the viewer's role (owner or co-leader); the repo just
// writes. Every member that shows the tag reads the color from here.
func (r *Repo) SetGuildTagColor(ctx context.Context, guildID, color string) error {
	_, err := r.db.Exec(ctx, `UPDATE guild.registry SET color = $2, updated_at = now() WHERE id = $1`,
		guildID, color)
	if err != nil {
		return fmt.Errorf("set guild tag color: %w", err)
	}
	return nil
}

/* --------------------------------------------------------------- directory */

// DirectoryPlayer is one known player that can be invited. The directory is
// persistent: stats and wallets both remember players who are offline.
type DirectoryPlayer struct {
	PlayerUUID string
	PlayerName string
}

// directoryCTE deduplicates the two persistent player sources by UUID. A
// player may appear in both after opening the profile and using the economy;
// the invite picker must show them once.
const directoryCTE = `
	WITH directory AS (
		SELECT player_uuid, player_name FROM content.player_stats WHERE btrim(player_name) <> ''
		UNION
		SELECT player_uuid, player_name FROM coins.wallets WHERE btrim(player_name) <> ''
	),
	people AS (
		SELECT DISTINCT ON (player_uuid) player_uuid, player_name
		FROM directory
		WHERE player_uuid <> ''
		ORDER BY player_uuid, player_name
	)`

func directoryFilter() string {
	return `
		WHERE ($1 = '' OR strpos(lower(p.player_name), lower($1)) > 0)
		  AND p.player_uuid <> $3
		  AND lower(p.player_name) <> lower($4)
		  AND NOT EXISTS (
			SELECT 1 FROM guild.members m
			WHERE m.guild_id = $2
			  AND (m.player_uuid = p.player_uuid OR lower(m.player_name) = lower(p.player_name))
		  )`
}

// CountInviteCandidates counts every known player who is not already in the
// guild and is not the viewer, optionally filtered by a name fragment.
func (r *Repo) CountInviteCandidates(ctx context.Context, guildID, query, viewerUUID, viewerName string) (int, error) {
	var total int
	err := r.db.QueryRow(ctx, directoryCTE+`
		SELECT count(*) FROM people p`+directoryFilter(),
		query, guildID, viewerUUID, viewerName).Scan(&total)
	if err != nil {
		return 0, fmt.Errorf("count invite candidates: %w", err)
	}
	return total, nil
}

// InviteCandidates returns one page of the persistent player directory for the
// invite picker.
func (r *Repo) InviteCandidates(ctx context.Context, guildID, query, viewerUUID, viewerName string, limit, offset int) ([]DirectoryPlayer, error) {
	if limit < 1 {
		return nil, nil
	}
	if offset < 0 {
		offset = 0
	}
	rows, err := r.db.Query(ctx, directoryCTE+`
		SELECT p.player_uuid, p.player_name
		FROM people p`+directoryFilter()+`
		ORDER BY lower(p.player_name), p.player_name, p.player_uuid
		LIMIT $5 OFFSET $6`,
		query, guildID, viewerUUID, viewerName, limit, offset)
	if err != nil {
		return nil, fmt.Errorf("list invite candidates: %w", err)
	}
	defer rows.Close()
	var out []DirectoryPlayer
	for rows.Next() {
		var p DirectoryPlayer
		if err := rows.Scan(&p.PlayerUUID, &p.PlayerName); err != nil {
			return nil, fmt.Errorf("scan invite candidate: %w", err)
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

/* ----------------------------------------------------------------- invites */

// Invite stores a pending invitation by NAME. Re-inviting the same person
// refreshes the row instead of creating a second one.
func (r *Repo) Invite(ctx context.Context, guildID, name, invitedBy string) error {
	_, err := r.db.Exec(ctx, `
		INSERT INTO guild.invites (guild_id, invitee, player_name, invited_by)
		VALUES ($1, lower($2), $2, $3)
		ON CONFLICT (guild_id, invitee) DO UPDATE
		SET player_name = EXCLUDED.player_name,
		    invited_by = EXCLUDED.invited_by,
		    created_at = now()`, guildID, name, invitedBy)
	if err != nil {
		return fmt.Errorf("invite to guild: %w", err)
	}
	return nil
}

// InvitesFor lists the pending invites of one player, matched by name.
func (r *Repo) InvitesFor(ctx context.Context, name string) ([]Invite, error) {
	rows, err := r.db.Query(ctx, `
		SELECT i.guild_id, g.name, g.tag, g.color, i.player_name, i.invited_by, i.created_at
		FROM guild.invites i
		JOIN guild.registry g ON g.id = i.guild_id
		WHERE g.active AND i.invitee = lower($1)
		ORDER BY i.created_at DESC`, name)
	if err != nil {
		return nil, fmt.Errorf("list invites: %w", err)
	}
	defer rows.Close()
	var out []Invite
	for rows.Next() {
		var i Invite
		if err := rows.Scan(&i.GuildID, &i.GuildName, &i.GuildTag, &i.GuildColor,
			&i.PlayerName, &i.InvitedBy, &i.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan invite: %w", err)
		}
		out = append(out, i)
	}
	return out, rows.Err()
}

// DeleteInvite removes the pending invitation of one name in one guild.
func (r *Repo) DeleteInvite(ctx context.Context, guildID, name string) error {
	_, err := r.db.Exec(ctx, `
		DELETE FROM guild.invites WHERE guild_id = $1 AND invitee = lower($2)`,
		guildID, name)
	if err != nil {
		return fmt.Errorf("delete invite: %w", err)
	}
	return nil
}

/* -------------------------------------------------------------------- chat */

// Say stores one chat line.
func (r *Repo) Say(ctx context.Context, guildID, playerUUID, playerName, body string) error {
	_, err := r.db.Exec(ctx, `
		INSERT INTO guild.messages (guild_id, player_uuid, player_name, body)
		VALUES ($1, $2, $3, $4)`, guildID, playerUUID, playerName, body)
	if err != nil {
		return fmt.Errorf("guild chat: %w", err)
	}
	return nil
}

// Messages returns the LAST `limit` lines in chronological order, so a tooltip
// reads like a conversation and not like a stack.
func (r *Repo) Messages(ctx context.Context, guildID string, limit int) ([]Message, error) {
	if limit < 1 {
		limit = 8
	}
	rows, err := r.db.Query(ctx, `
		SELECT id, guild_id, player_uuid, player_name, body, created_at
		FROM guild.messages
		WHERE guild_id = $1
		ORDER BY id DESC
		LIMIT $2`, guildID, limit)
	if err != nil {
		return nil, fmt.Errorf("guild messages: %w", err)
	}
	defer rows.Close()
	var out []Message
	for rows.Next() {
		var m Message
		if err := rows.Scan(&m.ID, &m.GuildID, &m.PlayerUUID, &m.PlayerName,
			&m.Body, &m.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan guild message: %w", err)
		}
		out = append(out, m)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
		out[i], out[j] = out[j], out[i]
	}
	return out, nil
}

/* ----------------------------------------------------------------- creation */

// SaveDraft keeps the name typed for the second half of the creation flow. The
// prompt cannot carry it (the plugin sends only the prompt id), so the draft is
// the state between the two chat lines — one row per player, harmless.
func (r *Repo) SaveDraft(ctx context.Context, playerUUID, name string) error {
	_, err := r.db.Exec(ctx, `
		INSERT INTO guild.creations (player_uuid, name)
		VALUES ($1, $2)
		ON CONFLICT (player_uuid) DO UPDATE
		SET name = EXCLUDED.name, created_at = now()`, playerUUID, name)
	if err != nil {
		return fmt.Errorf("save guild draft: %w", err)
	}
	return nil
}

// DraftName returns the name waiting for a tag, or "" when there is none.
func (r *Repo) DraftName(ctx context.Context, playerUUID string) (string, error) {
	var name string
	err := r.db.QueryRow(ctx, `
		SELECT name FROM guild.creations WHERE player_uuid = $1`, playerUUID).Scan(&name)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	return name, err
}

// ClearDraft removes the draft after a successful creation.
func (r *Repo) ClearDraft(ctx context.Context, playerUUID string) error {
	_, err := r.db.Exec(ctx, `DELETE FROM guild.creations WHERE player_uuid = $1`, playerUUID)
	return err
}

/* ------------------------------------------------------------------- tags */

// AdminTags lists the tags an admin granted to one player.
func (r *Repo) AdminTags(ctx context.Context, playerUUID string) ([]string, error) {
	rows, err := r.db.Query(ctx, `
		SELECT tag FROM guild.tags WHERE player_uuid = $1 ORDER BY tag`, playerUUID)
	if err != nil {
		return nil, fmt.Errorf("list admin tags: %w", err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var tag string
		if err := rows.Scan(&tag); err != nil {
			return nil, err
		}
		out = append(out, tag)
	}
	return out, rows.Err()
}

// AddAdminTag grants one tag.
func (r *Repo) AddAdminTag(ctx context.Context, playerUUID, tag string) error {
	_, err := r.db.Exec(ctx, `
		INSERT INTO guild.tags (player_uuid, tag) VALUES ($1, $2)
		ON CONFLICT (player_uuid, tag) DO NOTHING`, playerUUID, tag)
	if err != nil {
		return fmt.Errorf("grant admin tag: %w", err)
	}
	return nil
}

// TagChoice is the tag the player chose to show and the EFFECTIVE palette name
// of its color (empty = default white). The color belongs to the GUILD that owns
// the tag (`guild.registry.color`); a tag no guild owns is an admin grant and is white.
// No row means no tag chosen.
func (r *Repo) TagChoice(ctx context.Context, playerUUID string) (string, string, error) {
	var tag, color string
	err := r.db.QueryRow(ctx, `
		SELECT c.tag, COALESCE(g.color, '')
		FROM guild.tag_choices c
		LEFT JOIN guild.registry g ON upper(g.tag) = upper(c.tag)
		WHERE c.player_uuid = $1`,
		playerUUID).Scan(&tag, &color)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", "", nil
	}
	return tag, color, err
}

// SetTagChoice stores the chosen tag; an empty tag clears the choice. The
// historical COLOR of the row is deliberately kept: it is what the boot backfill
// reads to give each guild a starting color.
func (r *Repo) SetTagChoice(ctx context.Context, playerUUID, tag string) error {
	if tag == "" {
		_, err := r.db.Exec(ctx, `DELETE FROM guild.tag_choices WHERE player_uuid = $1`, playerUUID)
		return err
	}
	_, err := r.db.Exec(ctx, `
		INSERT INTO guild.tag_choices (player_uuid, tag) VALUES ($1, $2)
		ON CONFLICT (player_uuid) DO UPDATE SET tag = EXCLUDED.tag`, playerUUID, tag)
	if err != nil {
		return fmt.Errorf("choose tag: %w", err)
	}
	return nil
}

// ClearTagChoiceIf removes the player's displayed tag when it still belongs to
// the guild they just left. A tag from another guild or an admin grant stays.
func (r *Repo) ClearTagChoiceIf(ctx context.Context, playerUUID, tag string) error {
	tag = strings.TrimSpace(tag)
	if tag == "" {
		return nil
	}
	_, err := r.db.Exec(ctx, `
		DELETE FROM guild.tag_choices
		WHERE player_uuid = $1 AND upper(tag) = upper($2)`, playerUUID, tag)
	if err != nil {
		return fmt.Errorf("clear guild tag choice: %w", err)
	}
	return nil
}

// SetTagColor stores the palette name of a tag color in the LEGACY per-player
// column. The screen no longer writes it (the color is the guild's, in
// `guild.registry.color`); it exists for the boot backfill and for the history a
// database created before the change already carries. The caller validates the
// name against the palette; the repo just writes.
func (r *Repo) SetTagColor(ctx context.Context, playerUUID, color string) error {
	_, err := r.db.Exec(ctx, `
		UPDATE guild.tag_choices SET color = $2 WHERE player_uuid = $1`,
		playerUUID, color)
	if err != nil {
		return fmt.Errorf("choose tag color: %w", err)
	}
	return nil
}

/* ---------------------------------------------------------------- rankings */

// axisSources is the one place an axis name becomes a query, mirroring the
// player scoreboard. A guild ranking and a player ranking must read the same
// numbers, or "Lobos tem 5 mortes" would contradict its own members' rows.
//
// Seven axes are a COLUMN of the profile cache. Hearts and money are not: they
// have a table of truth of their own (`hearts.owners`, `coins.wallets`), so a
// player who never opened the profile still contributes. The `value` is summed
// PER PLAYER first, which lets one statement serve a column (one row per
// player), a count (one row per heart) and a balance (one row per wallet).
type axisSource struct {
	from  string
	uuid  string
	value string
}

var axisSources = map[string]axisSource{
	"playtime": {"content.player_stats", "player_uuid", "play_seconds"},
	"mobs":     {"content.player_stats", "player_uuid", "mobs_killed"},
	"blocks":   {"content.player_stats", "player_uuid", "blocks_mined"},
	"items":    {"content.player_stats", "player_uuid", "items_used"},
	"deaths":   {"content.player_stats", "player_uuid", "deaths"},
	"distance": {"content.player_stats", "player_uuid", "distance_cm"},
	"pvp":      {"content.player_stats", "player_uuid", "players_killed"},
	"hearts":   {"hearts.owners", "owner::text", "1"},
	"forbes":   {"coins.wallets", "player_uuid", "balance"},
}

// perPlayerTotal is the named CTE every guild query reads: one row per player,
// already summed, so the JOIN below never multiplies a member's number.
func perPlayerTotal(axis string) (string, error) {
	source, ok := axisSources[axis]
	if !ok {
		return "", fmt.Errorf("unknown guild axis %q", axis)
	}
	return fmt.Sprintf(`totals AS (
		SELECT %s AS player_uuid, COALESCE(SUM(%s), 0)::bigint AS total
		FROM %s
		GROUP BY 1
	)`, source.uuid, source.value, source.from), nil
}

// RankGuilds sums the ACTIVE guilds' members on one axis. Inactive guilds are
// out of the board by definition: the list they left is the same one the rank
// is part of.
func (r *Repo) RankGuilds(ctx context.Context, axis string, limit int) ([]GuildRank, error) {
	totals, err := perPlayerTotal(axis)
	if err != nil {
		return nil, err
	}
	rows, err := r.db.Query(ctx, fmt.Sprintf(`
		WITH %s
		SELECT g.id, g.name, g.tag, count(m.player_uuid),
		       COALESCE(SUM(t.total), 0)::bigint
		FROM guild.registry g
		JOIN guild.members m ON m.guild_id = g.id
		LEFT JOIN totals t ON t.player_uuid = m.player_uuid
		WHERE g.active
		GROUP BY g.id, g.name, g.tag
		ORDER BY 5 DESC, lower(g.name) ASC
		LIMIT $1`, totals), limit)
	if err != nil {
		return nil, fmt.Errorf("rank guilds by %s: %w", axis, err)
	}
	defer rows.Close()
	var out []GuildRank
	for rows.Next() {
		var g GuildRank
		if err := rows.Scan(&g.GuildID, &g.Name, &g.Tag, &g.Members, &g.Total); err != nil {
			return nil, fmt.Errorf("scan guild rank: %w", err)
		}
		out = append(out, g)
	}
	return out, rows.Err()
}

// RankMembers lists one guild's members on one axis, for the "ver por pessoa"
// side of the switch.
func (r *Repo) RankMembers(ctx context.Context, guildID, axis string) ([]MemberRank, error) {
	totals, err := perPlayerTotal(axis)
	if err != nil {
		return nil, err
	}
	rows, err := r.db.Query(ctx, fmt.Sprintf(`
		WITH %s
		SELECT m.player_uuid, m.player_name, m.role, COALESCE(t.total, 0)::bigint
		FROM guild.members m
		LEFT JOIN totals t ON t.player_uuid = m.player_uuid
		WHERE m.guild_id = $1
		ORDER BY 4 DESC, lower(m.player_name) ASC`, totals), guildID)
	if err != nil {
		return nil, fmt.Errorf("rank guild members by %s: %w", axis, err)
	}
	defer rows.Close()
	var out []MemberRank
	for rows.Next() {
		var m MemberRank
		if err := rows.Scan(&m.PlayerUUID, &m.PlayerName, &m.Role, &m.Total); err != nil {
			return nil, fmt.Errorf("scan member rank: %w", err)
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// GuildMemberRef is one member row joined with the guild's public identity.
// The professions axis needs exactly this: the level arrives from the plugin
// keyed by uuid, and only the database knows which guild that uuid belongs to.
type GuildMemberRef struct {
	GuildID    string
	GuildName  string
	GuildTag   string
	PlayerUUID string
	PlayerName string
}

// ActiveGuildMembers lists every member of every ACTIVE guild in one read.
// The professions board sums in memory (the plugin owns the number), so one
// query beats one query per guild.
func (r *Repo) ActiveGuildMembers(ctx context.Context) ([]GuildMemberRef, error) {
	rows, err := r.db.Query(ctx, `
		SELECT g.id, g.name, g.tag, m.player_uuid, m.player_name
		FROM guild.registry g
		JOIN guild.members m ON m.guild_id = g.id
		WHERE g.active
		ORDER BY lower(g.name), lower(m.player_name)`)
	if err != nil {
		return nil, fmt.Errorf("list active guild members: %w", err)
	}
	defer rows.Close()
	var out []GuildMemberRef
	for rows.Next() {
		var ref GuildMemberRef
		if err := rows.Scan(&ref.GuildID, &ref.GuildName, &ref.GuildTag,
			&ref.PlayerUUID, &ref.PlayerName); err != nil {
			return nil, fmt.Errorf("scan active guild member: %w", err)
		}
		out = append(out, ref)
	}
	return out, rows.Err()
}

// The color is a NAME ("red"), not a code: the database does not speak the
// game's formatting. It is the EFFECTIVE color of the chosen tag — the one the
// guild that owns it paints — so two members showing the same tag read the same
// value.
type ChosenTag struct {
	Tag   string
	Color string
}

// AllTagChoices is the uuid → chosen tag map. Every row here is a tag the
// player CHOSE to show, so this is the public slice and nothing else. The color
// comes from the guild that owns the tag; an admin tag matches no guild and
// travels white.
func (r *Repo) AllTagChoices(ctx context.Context) (map[string]ChosenTag, error) {
	rows, err := r.db.Query(ctx, `
		SELECT c.player_uuid, c.tag, COALESCE(g.color, '')
		FROM guild.tag_choices c
		LEFT JOIN guild.registry g ON upper(g.tag) = upper(c.tag)
		WHERE c.tag <> ''`)
	if err != nil {
		return nil, fmt.Errorf("list tag choices: %w", err)
	}
	defer rows.Close()
	out := map[string]ChosenTag{}
	for rows.Next() {
		var uuid string
		var choice ChosenTag
		if err := rows.Scan(&uuid, &choice.Tag, &choice.Color); err != nil {
			return nil, err
		}
		out[uuid] = choice
	}
	return out, rows.Err()
}

// TagColors is the color of every guild tag, keyed by `upper(tag)` — the same
// comparison the unique index uses, so a screen asking about "lob" finds the
// color of "LOB". Admin grants are absent from the map: they are white.
func (r *Repo) TagColors(ctx context.Context) (map[string]string, error) {
	rows, err := r.db.Query(ctx, `SELECT upper(tag), color FROM guild.registry WHERE tag <> ''`)
	if err != nil {
		return nil, fmt.Errorf("list guild tag colors: %w", err)
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var tag, color string
		if err := rows.Scan(&tag, &color); err != nil {
			return nil, err
		}
		out[tag] = color
	}
	return out, rows.Err()
}

// ActiveTags lists the tags of the ACTIVE guilds, sorted for a TAB line.
//
// It is the public address book of `/nds guild <tag>`: the same tags the guild
// rankings already show. Inactive guilds stay out — they vanished from the
// lists by choice, and a suggestion is a list.
func (r *Repo) ActiveTags(ctx context.Context) ([]string, error) {
	rows, err := r.db.Query(ctx, `
		SELECT DISTINCT tag FROM guild.registry
		WHERE active AND tag <> ''
		ORDER BY tag`)
	if err != nil {
		return nil, fmt.Errorf("list active guild tags: %w", err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var tag string
		if err := rows.Scan(&tag); err != nil {
			return nil, err
		}
		out = append(out, tag)
	}
	return out, rows.Err()
}
