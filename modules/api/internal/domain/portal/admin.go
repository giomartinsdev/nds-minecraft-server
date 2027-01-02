package portal

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/domain/domainconfig"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/domain/ndscoin"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/shared/ids"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/shared/pgxdb"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/shared/ui"
)

// rosterUnion is every table that knows a player identity. The union keeps a
// player visible even if they never got a wallet row (stats or professions
// only), which is the same roster dev login and the admin player search use.
const rosterUnion = `
	SELECT player_uuid AS uuid, player_name AS name, updated_at FROM coins.wallets
	UNION ALL
	SELECT player_uuid, player_name, updated_at FROM content.player_stats
	UNION ALL
	SELECT uuid::text, name, updated_at FROM professions.players`

/* ------------------------------------------------------------------ overview */

// AdminOverview is the admin landing dashboard payload.
type AdminOverview struct {
	Metrics     AdminMetrics       `json:"metrics"`
	Charts      AdminCharts        `json:"charts"`
	RecentSales []AdminRecentSale  `json:"recent_sales"`
	RecentAudit []AdminRecentAudit `json:"recent_audit"`
}

// AdminMetrics is the strip of live server numbers.
type AdminMetrics struct {
	Players            int64 `json:"players"`
	WalletsTotal       int64 `json:"wallets_total"`
	WalletsAvg         int64 `json:"wallets_avg"`
	ListingsLive       int64 `json:"listings_live"`
	SalesCount         int64 `json:"sales_count"`
	SalesVolume        int64 `json:"sales_volume"`
	SalesTax           int64 `json:"sales_tax"`
	SalesToday         int64 `json:"sales_today"`
	GuildsActive       int64 `json:"guilds_active"`
	GuildMembers       int64 `json:"guild_members"`
	OpenPolls          int64 `json:"open_polls"`
	TotalPolls         int64 `json:"total_polls"`
	HeartsOwned        int64 `json:"hearts_owned"`
	ProfessionsTracked int64 `json:"professions_tracked"`
	PetsSpecies        int64 `json:"pets_species"`
	PetsSold           int64 `json:"pets_sold"`
	ChangelogEntries   int64 `json:"changelog_entries"`
	Notices            int64 `json:"notices"`
	DimensionActive    int64 `json:"dimension_active"`
	AuditEntries       int64 `json:"audit_entries"`
}

// AdminCharts groups the time series and leaderboards.
type AdminCharts struct {
	SalesByDay          []AdminSalesDay     `json:"sales_by_day"`
	WalletsDistribution []AdminWalletBucket `json:"wallets_distribution"`
	TopWallets          []RankEntry         `json:"top_wallets"`
	TopPlaytime         []RankEntry         `json:"top_playtime"`
}

// AdminSalesDay is one day of the 14-day sales window, zero-filled.
type AdminSalesDay struct {
	Date   string `json:"date"`
	Count  int64  `json:"count"`
	Volume int64  `json:"volume"`
	Tax    int64  `json:"tax"`
}

// AdminWalletBucket is one balance range of the wallet distribution.
type AdminWalletBucket struct {
	Label string `json:"label"`
	Count int64  `json:"count"`
}

// AdminRecentSale is one row in the recent sales list.
type AdminRecentSale struct {
	ID         string    `json:"id"`
	BuyerName  string    `json:"buyer_name"`
	SellerName string    `json:"seller_name"`
	ItemName   string    `json:"item_name"`
	Qty        int       `json:"qty"`
	Total      int64     `json:"total"`
	CreatedAt  time.Time `json:"created_at"`
}

// AdminRecentAudit is one compact audit row on the dashboard.
type AdminRecentAudit struct {
	ID        int64     `json:"id"`
	At        time.Time `json:"at"`
	Source    string    `json:"source"`
	Entity    string    `json:"entity"`
	Op        string    `json:"op"`
	RowKey    string    `json:"row_key"`
	ActorName string    `json:"actor_name"`
}

// AdminOverview reads all admin metrics, charts and recent feeds.
func (s *Service) AdminOverview(ctx context.Context) (AdminOverview, error) {
	var out AdminOverview
	err := s.db.QueryRow(ctx, `
		SELECT
			(SELECT count(*) FROM (
				SELECT uuid FROM (`+rosterUnion+`) u WHERE uuid <> ''
				GROUP BY uuid
			) p),
			(SELECT count(*) FROM coins.wallets),
			(SELECT COALESCE(round(avg(balance)), 0)::bigint FROM coins.wallets),
			(SELECT count(*) FROM shop.listings WHERE removed_at IS NULL),
			(SELECT count(*) FROM shop.sales),
			COALESCE((SELECT sum(total) FROM shop.sales), 0)::bigint,
			COALESCE((SELECT sum(tax) FROM shop.sales), 0)::bigint,
			(SELECT count(*) FROM shop.sales WHERE created_at >= current_date),
			(SELECT count(*) FROM guild.registry WHERE active),
			(SELECT count(*) FROM guild.members m
			 JOIN guild.registry g ON g.id = m.guild_id WHERE g.active),
			(SELECT count(*) FROM content.polls WHERE ends_at IS NULL OR ends_at > now()),
			(SELECT count(*) FROM content.polls),
			(SELECT count(*) FROM hearts.owners),
			(SELECT count(*) FROM professions.players),
			(SELECT count(*) FROM pets.species),
			(SELECT count(*) FROM pets.purchases WHERE status = 'delivered'),
			(SELECT count(*) FROM content.changelog),
			(SELECT count(*) FROM content.notices),
			(SELECT count(*) FROM content.dimension_sessions
			 WHERE status = 'active' AND expires_at > now()),
			(SELECT count(*) FROM ops.audit_journal)`).Scan(
		&out.Metrics.Players,
		&out.Metrics.WalletsTotal,
		&out.Metrics.WalletsAvg,
		&out.Metrics.ListingsLive,
		&out.Metrics.SalesCount,
		&out.Metrics.SalesVolume,
		&out.Metrics.SalesTax,
		&out.Metrics.SalesToday,
		&out.Metrics.GuildsActive,
		&out.Metrics.GuildMembers,
		&out.Metrics.OpenPolls,
		&out.Metrics.TotalPolls,
		&out.Metrics.HeartsOwned,
		&out.Metrics.ProfessionsTracked,
		&out.Metrics.PetsSpecies,
		&out.Metrics.PetsSold,
		&out.Metrics.ChangelogEntries,
		&out.Metrics.Notices,
		&out.Metrics.DimensionActive,
		&out.Metrics.AuditEntries,
	)
	if err != nil {
		return AdminOverview{}, fmt.Errorf("admin metrics: %w", err)
	}

	if out.Charts.SalesByDay, err = s.adminSalesByDay(ctx); err != nil {
		return AdminOverview{}, err
	}
	if out.Charts.WalletsDistribution, err = s.adminWalletDistribution(ctx); err != nil {
		return AdminOverview{}, err
	}
	if out.Charts.TopWallets, err = s.rankWallets(ctx, 10); err != nil {
		return AdminOverview{}, err
	}
	if out.Charts.TopPlaytime, err = s.rankStat(ctx, "play_seconds", 10); err != nil {
		return AdminOverview{}, err
	}
	if out.RecentSales, err = s.adminRecentSales(ctx, 10); err != nil {
		return AdminOverview{}, err
	}
	if out.RecentAudit, err = s.adminRecentAudit(ctx, 10); err != nil {
		return AdminOverview{}, err
	}
	return out, nil
}

func (s *Service) adminSalesByDay(ctx context.Context) ([]AdminSalesDay, error) {
	rows, err := s.db.Query(ctx, `
		WITH days AS (
			SELECT generate_series(current_date - 13, current_date, interval '1 day')::date AS day
		),
		sales AS (
			SELECT created_at::date AS day,
			       count(*)::bigint AS cnt,
			       COALESCE(sum(total), 0)::bigint AS volume,
			       COALESCE(sum(tax), 0)::bigint AS tax
			FROM shop.sales
			WHERE created_at::date >= current_date - 13
			GROUP BY created_at::date
		)
		SELECT to_char(d.day, 'YYYY-MM-DD'),
		       COALESCE(s.cnt, 0),
		       COALESCE(s.volume, 0),
		       COALESCE(s.tax, 0)
		FROM days d
		LEFT JOIN sales s ON s.day = d.day
		ORDER BY d.day ASC`)
	if err != nil {
		return nil, fmt.Errorf("admin sales by day: %w", err)
	}
	defer rows.Close()
	out := make([]AdminSalesDay, 0, 14)
	for rows.Next() {
		var day AdminSalesDay
		if err := rows.Scan(&day.Date, &day.Count, &day.Volume, &day.Tax); err != nil {
			return nil, fmt.Errorf("scan sales by day: %w", err)
		}
		out = append(out, day)
	}
	return out, rows.Err()
}

func (s *Service) adminWalletDistribution(ctx context.Context) ([]AdminWalletBucket, error) {
	var b0, b1, b2, b3, b4 int64
	err := s.db.QueryRow(ctx, `
		SELECT
			count(*) FILTER (WHERE balance BETWEEN 0 AND 99),
			count(*) FILTER (WHERE balance BETWEEN 100 AND 499),
			count(*) FILTER (WHERE balance BETWEEN 500 AND 999),
			count(*) FILTER (WHERE balance BETWEEN 1000 AND 4999),
			count(*) FILTER (WHERE balance >= 5000)
		FROM coins.wallets`).Scan(&b0, &b1, &b2, &b3, &b4)
	if err != nil {
		return nil, fmt.Errorf("admin wallet distribution: %w", err)
	}
	return []AdminWalletBucket{
		{Label: "0–99", Count: b0},
		{Label: "100–499", Count: b1},
		{Label: "500–999", Count: b2},
		{Label: "1.000–4.999", Count: b3},
		{Label: "5.000+", Count: b4},
	}, nil
}

func (s *Service) adminRecentSales(ctx context.Context, limit int) ([]AdminRecentSale, error) {
	rows, err := s.db.Query(ctx, `
		SELECT id, buyer_name, seller_name, item_name, qty, total, created_at
		FROM shop.sales
		ORDER BY created_at DESC, id DESC
		LIMIT $1`, limit)
	if err != nil {
		return nil, fmt.Errorf("admin recent sales: %w", err)
	}
	defer rows.Close()
	out := make([]AdminRecentSale, 0, limit)
	for rows.Next() {
		var row AdminRecentSale
		if err := rows.Scan(&row.ID, &row.BuyerName, &row.SellerName, &row.ItemName,
			&row.Qty, &row.Total, &row.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan recent sale: %w", err)
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

func (s *Service) adminRecentAudit(ctx context.Context, limit int) ([]AdminRecentAudit, error) {
	rows, err := s.db.Query(ctx, `
		SELECT id, at, source, entity, op, row_key, actor_name
		FROM ops.audit_journal
		ORDER BY at DESC, id DESC
		LIMIT $1`, limit)
	if err != nil {
		return nil, fmt.Errorf("admin recent audit: %w", err)
	}
	defer rows.Close()
	out := make([]AdminRecentAudit, 0, limit)
	for rows.Next() {
		var row AdminRecentAudit
		if err := rows.Scan(&row.ID, &row.At, &row.Source, &row.Entity, &row.Op,
			&row.RowKey, &row.ActorName); err != nil {
			return nil, fmt.Errorf("scan recent audit: %w", err)
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

/* ------------------------------------------------------------------- players */

// AdminPlayersPage is one page of the merged player roster.
type AdminPlayersPage struct {
	Total   int64         `json:"total"`
	Players []AdminPlayer `json:"players"`
}

// AdminPlayer is one row of the admin players table.
type AdminPlayer struct {
	UUID        string  `json:"uuid"`
	Name        string  `json:"name"`
	Balance     int64   `json:"balance"`
	PlaySeconds int64   `json:"play_seconds"`
	MobsKilled  int     `json:"mobs_killed"`
	BlocksMined int     `json:"blocks_mined"`
	MainProf    string  `json:"main_prof"`
	MainLevel   int     `json:"main_level"`
	GuildName   *string `json:"guild_name"`
}

// AdminPlayers searches the union roster by name substring.
func (s *Service) AdminPlayers(ctx context.Context, q string, limit, offset int) (AdminPlayersPage, error) {
	q = strings.TrimSpace(q)
	if limit <= 0 {
		limit = 50
	}
	if limit > 200 {
		limit = 200
	}
	if offset < 0 {
		offset = 0
	}
	const rosterCTE = `
		WITH roster AS (
			SELECT DISTINCT ON (uuid) uuid, name
			FROM (` + rosterUnion + `) u
			WHERE uuid <> '' AND name <> ''
			ORDER BY uuid, updated_at DESC
		)`
	var total int64
	err := s.db.QueryRow(ctx, rosterCTE+`
		SELECT count(*) FROM roster
		WHERE $1 = '' OR strpos(lower(name), lower($1)) > 0`, q).Scan(&total)
	if err != nil {
		return AdminPlayersPage{}, fmt.Errorf("count admin players: %w", err)
	}

	rows, err := s.db.Query(ctx, rosterCTE+`
		SELECT r.uuid, r.name,
		       COALESCE(w.balance, 0)::bigint,
		       COALESCE(st.play_seconds, 0)::bigint,
		       COALESCE(st.mobs_killed, 0)::int,
		       COALESCE(st.blocks_mined, 0)::int,
		       COALESCE(pr.main_prof, ''),
		       COALESCE(pr.main_level, 0)::int,
		       gm.name
		FROM roster r
		LEFT JOIN coins.wallets w ON w.player_uuid = r.uuid
		LEFT JOIN content.player_stats st ON st.player_uuid = r.uuid
		LEFT JOIN professions.players pr ON pr.uuid::text = r.uuid
		LEFT JOIN LATERAL (
			SELECT g.name
			FROM guild.members m
			JOIN guild.registry g ON g.id = m.guild_id AND g.active
			WHERE m.player_uuid = r.uuid
			ORDER BY lower(g.name), g.id
			LIMIT 1
		) gm ON true
		WHERE $1 = '' OR strpos(lower(r.name), lower($1)) > 0
		ORDER BY lower(r.name), r.uuid
		LIMIT $2 OFFSET $3`, q, limit, offset)
	if err != nil {
		return AdminPlayersPage{}, fmt.Errorf("admin players: %w", err)
	}
	defer rows.Close()
	players := make([]AdminPlayer, 0, limit)
	for rows.Next() {
		var p AdminPlayer
		if err := rows.Scan(&p.UUID, &p.Name, &p.Balance, &p.PlaySeconds,
			&p.MobsKilled, &p.BlocksMined, &p.MainProf, &p.MainLevel,
			&p.GuildName); err != nil {
			return AdminPlayersPage{}, fmt.Errorf("scan admin player: %w", err)
		}
		players = append(players, p)
	}
	if err := rows.Err(); err != nil {
		return AdminPlayersPage{}, fmt.Errorf("iterate admin players: %w", err)
	}
	return AdminPlayersPage{Total: total, Players: players}, nil
}

// AdminAdjustWallet moves one player's wallet by a signed amount and writes the
// audit entry. A stats-only player may receive a credit (the wallet row is born
// on credit) but never a debit into negative territory.
func (s *Service) AdminAdjustWallet(ctx context.Context, actor Player, rawUUID string, amount int64, reason string) (int64, error) {
	playerUUID, ok := NormalizeUUID(rawUUID)
	if !ok {
		return 0, invalid("uuid do jogador inválido")
	}
	if amount == 0 || amount > MaxWalletAdjust || amount < -MaxWalletAdjust {
		return 0, invalid("valor inválido")
	}
	reason = strings.TrimSpace(reason)
	if utf8.RuneCountInString(reason) > MaxReasonRunes {
		return 0, invalid("motivo muito longo")
	}

	compact := strings.ReplaceAll(playerUUID, "-", "")
	var name string
	err := s.db.QueryRow(ctx, `
		SELECT name FROM (`+rosterUnion+`) u
		WHERE replace(lower(uuid), '-', '') = $1 AND name <> ''
		ORDER BY updated_at DESC
		LIMIT 1`, compact).Scan(&name)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, ErrNotFound
	}
	if err != nil {
		return 0, fmt.Errorf("resolve admin wallet target: %w", err)
	}

	wallet, err := ndscoin.NewRepo(s.db).Adjust(ctx,
		ui.Player{UUID: playerUUID, Name: name}, amount)
	if errors.Is(err, ndscoin.ErrInsufficientFunds) {
		return 0, ErrInsufficientFunds
	}
	if err != nil {
		return 0, fmt.Errorf("admin wallet adjust: %w", err)
	}
	if err := s.audit(ctx, actor, playerUUID, map[string]any{
		"uuid":    playerUUID,
		"name":    name,
		"amount":  amount,
		"reason":  reason,
		"balance": wallet.Balance,
	}); err != nil {
		return 0, err
	}
	return wallet.Balance, nil
}

/* -------------------------------------------------------------------- polls */

// PollCreateRequest is the admin create-poll body.
type PollCreateRequest struct {
	Title       string   `json:"title"`
	HideResults bool     `json:"hide_results"`
	EndsAt      *string  `json:"ends_at"`
	Options     []string `json:"options"`
}

// PollUpdateRequest is the admin update-poll body. EndsAt is kept raw so the
// service can tell "field absent" from an explicit null (clear deadline).
type PollUpdateRequest struct {
	Title         *string         `json:"title"`
	HideResults   *bool           `json:"hide_results"`
	EndsAt        json.RawMessage `json:"ends_at"`
	Close         *bool           `json:"close"`
	AddOptions    []string        `json:"add_options"`
	DeleteOptions []string        `json:"delete_options"`
}

// AdminPoll is the full poll shape with owner, vote totals and voter names.
type AdminPoll struct {
	Slug        string            `json:"slug"`
	Title       string            `json:"title"`
	OwnerUUID   string            `json:"owner_uuid"`
	OwnerName   string            `json:"owner_name"`
	EndsAt      *time.Time        `json:"ends_at"`
	HideResults bool              `json:"hide_results"`
	Ended       bool              `json:"ended"`
	ShowResults bool              `json:"show_results"`
	Options     []AdminPollOption `json:"options"`
	TotalVotes  int               `json:"total_votes"`
	CreatedAt   time.Time         `json:"created_at"`
	UpdatedAt   time.Time         `json:"updated_at"`
}

// AdminPollOption is one option with its votes and who cast them.
type AdminPollOption struct {
	ID     string   `json:"id"`
	Label  string   `json:"label"`
	Votes  int      `json:"votes"`
	Voters []string `json:"voters"`
}

func validateTitle(raw string) (string, error) {
	title := strings.TrimSpace(raw)
	if n := utf8.RuneCountInString(title); n < 1 || n > 80 {
		return "", invalid("título deve ter entre 1 e 80 caracteres")
	}
	return title, nil
}

func validateOptionLabel(raw string) (string, error) {
	label := strings.TrimSpace(raw)
	if n := utf8.RuneCountInString(label); n < 1 || n > 60 {
		return "", invalid("cada opção deve ter entre 1 e 60 caracteres")
	}
	return label, nil
}

func parseOptionalDeadline(raw string) (*time.Time, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}
	parsed, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		return nil, invalid("data de encerramento inválida")
	}
	return &parsed, nil
}

// AdminPolls lists every poll with admin detail.
func (s *Service) AdminPolls(ctx context.Context) ([]AdminPoll, error) {
	rows, err := s.db.Query(ctx, `
		SELECT slug FROM content.polls
		ORDER BY position ASC, slug ASC`)
	if err != nil {
		return nil, fmt.Errorf("list admin polls: %w", err)
	}
	slugs := make([]string, 0)
	for rows.Next() {
		var slug string
		if err := rows.Scan(&slug); err != nil {
			rows.Close()
			return nil, fmt.Errorf("scan admin poll slug: %w", err)
		}
		slugs = append(slugs, slug)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, fmt.Errorf("iterate admin poll slugs: %w", err)
	}
	rows.Close()

	now := s.now().UTC()
	out := make([]AdminPoll, 0, len(slugs))
	for _, slug := range slugs {
		poll, err := s.adminPoll(ctx, slug, now)
		if err != nil {
			return nil, err
		}
		out = append(out, poll)
	}
	return out, nil
}

func (s *Service) adminPoll(ctx context.Context, slug string, now time.Time) (AdminPoll, error) {
	var p AdminPoll
	var endsAt *time.Time
	var hide bool
	err := s.db.QueryRow(ctx, `
		SELECT slug, title, owner_uuid, owner_name, ends_at, hide_results, created_at, updated_at
		FROM content.polls WHERE slug = $1`, slug).Scan(
		&p.Slug, &p.Title, &p.OwnerUUID, &p.OwnerName, &endsAt, &hide,
		&p.CreatedAt, &p.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return AdminPoll{}, ErrNotFound
	}
	if err != nil {
		return AdminPoll{}, fmt.Errorf("read admin poll %q: %w", slug, err)
	}
	p.EndsAt = endsAt
	p.HideResults = hide
	p.Ended = endsAt != nil && !now.Before(*endsAt)
	p.ShowResults = !hide || p.Ended

	rows, err := s.db.Query(ctx, `
		WITH agg AS (
			SELECT option_id, count(*)::int AS votes,
			       array_agg(voter_name ORDER BY lower(voter_name), voter_name) AS voters
			FROM content.poll_votes
			WHERE poll_slug = $1
			GROUP BY option_id
		)
		SELECT o.id, o.label, COALESCE(a.votes, 0),
		       COALESCE(a.voters, '{}'::text[])
		FROM content.poll_options o
		LEFT JOIN agg a ON a.option_id = o.id
		WHERE o.poll_slug = $1
		ORDER BY COALESCE(a.votes, 0) DESC, o.position ASC, o.id ASC`, slug)
	if err != nil {
		return AdminPoll{}, fmt.Errorf("admin poll options: %w", err)
	}
	defer rows.Close()
	p.Options = make([]AdminPollOption, 0)
	total := 0
	for rows.Next() {
		var opt AdminPollOption
		if err := rows.Scan(&opt.ID, &opt.Label, &opt.Votes, &opt.Voters); err != nil {
			return AdminPoll{}, fmt.Errorf("scan admin poll option: %w", err)
		}
		if opt.Voters == nil {
			opt.Voters = []string{}
		}
		total += opt.Votes
		p.Options = append(p.Options, opt)
	}
	if err := rows.Err(); err != nil {
		return AdminPoll{}, fmt.Errorf("iterate admin poll options: %w", err)
	}
	p.TotalVotes = total
	return p, nil
}

// AdminCreatePoll creates a poll and its initial options in one transaction.
func (s *Service) AdminCreatePoll(ctx context.Context, actor Player, req PollCreateRequest) (AdminPoll, error) {
	title, err := validateTitle(req.Title)
	if err != nil {
		return AdminPoll{}, err
	}
	var endsAt *time.Time
	if req.EndsAt != nil {
		if endsAt, err = parseOptionalDeadline(*req.EndsAt); err != nil {
			return AdminPoll{}, err
		}
	}
	if len(req.Options) < 2 {
		return AdminPoll{}, invalid("a enquete precisa de pelo menos 2 opções")
	}
	labels := make([]string, 0, len(req.Options))
	seen := make(map[string]bool, len(req.Options))
	for _, raw := range req.Options {
		label, err := validateOptionLabel(raw)
		if err != nil {
			return AdminPoll{}, err
		}
		key := strings.ToLower(label)
		if seen[key] {
			return AdminPoll{}, invalid("as opções não podem se repetir")
		}
		seen[key] = true
		labels = append(labels, label)
	}

	tx, err := s.db.Begin(ctx)
	if err != nil {
		return AdminPoll{}, fmt.Errorf("begin create poll: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	base := ids.Slug(title)
	if base == "" {
		base = "poll-" + pgxdb.ShortID()
	}
	var slug string
	for attempt := 0; attempt < 5; attempt++ {
		candidate := base
		if attempt > 0 {
			candidate = base + "-" + pgxdb.ShortID()[:4]
		}
		err = tx.QueryRow(ctx, `
			INSERT INTO content.polls
				(slug, title, owner_uuid, owner_name, ends_at, hide_results, position)
			VALUES ($1, $2, $3, $4, $5, $6,
			        COALESCE((SELECT max(position) + 10 FROM content.polls), 10))
			ON CONFLICT (slug) DO NOTHING
			RETURNING slug`,
			candidate, title, actor.UUID, actor.Name, endsAt, req.HideResults).Scan(&slug)
		if err == nil {
			break
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return AdminPoll{}, fmt.Errorf("insert poll: %w", err)
		}
	}
	if slug == "" {
		return AdminPoll{}, fmt.Errorf("insert poll: no free slug")
	}
	for i, label := range labels {
		if _, err := tx.Exec(ctx, `
			INSERT INTO content.poll_options (id, poll_slug, label, position)
			VALUES ($1, $2, $3, $4)`,
			"opt_"+pgxdb.ShortID(), slug, label, (i+1)*10); err != nil {
			return AdminPoll{}, fmt.Errorf("insert poll option: %w", err)
		}
	}
	if err := auditIn(ctx, tx, actor, slug, map[string]any{
		"action": "poll_create", "slug": slug, "title": title,
		"options": labels,
	}); err != nil {
		return AdminPoll{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return AdminPoll{}, fmt.Errorf("commit create poll: %w", err)
	}
	return s.adminPoll(ctx, slug, s.now().UTC())
}

// AdminUpdatePoll edits fields, adds options and/or removes options atomically.
func (s *Service) AdminUpdatePoll(ctx context.Context, actor Player, slug string, req PollUpdateRequest) (AdminPoll, error) {
	slug = strings.TrimSpace(slug)
	if slug == "" {
		return AdminPoll{}, invalid("slug da enquete é obrigatório")
	}
	var newTitle *string
	if req.Title != nil {
		title, err := validateTitle(*req.Title)
		if err != nil {
			return AdminPoll{}, err
		}
		newTitle = &title
	}
	endsProvided := len(req.EndsAt) > 0
	var newEnds *time.Time
	setEnds := false
	if endsProvided {
		raw := strings.TrimSpace(string(req.EndsAt))
		switch raw {
		case "", "null":
			newEnds = nil
			setEnds = true
		default:
			var text string
			if err := json.Unmarshal(req.EndsAt, &text); err != nil {
				return AdminPoll{}, invalid("data de encerramento inválida")
			}
			parsed, err := parseOptionalDeadline(text)
			if err != nil {
				return AdminPoll{}, err
			}
			newEnds = parsed
			setEnds = true
		}
	}
	if req.Close != nil && *req.Close {
		now := s.now().UTC()
		newEnds = &now
		setEnds = true
	}
	var addLabels []string
	{
		seen := map[string]bool{}
		for _, raw := range req.AddOptions {
			label, err := validateOptionLabel(raw)
			if err != nil {
				return AdminPoll{}, err
			}
			key := strings.ToLower(label)
			if seen[key] {
				return AdminPoll{}, invalid("as opções não podem se repetir")
			}
			seen[key] = true
			addLabels = append(addLabels, label)
		}
	}
	deleteIDs := make([]string, 0, len(req.DeleteOptions))
	for _, raw := range req.DeleteOptions {
		id := strings.TrimSpace(raw)
		if id == "" {
			return AdminPoll{}, invalid("opção inválida")
		}
		deleteIDs = append(deleteIDs, id)
	}

	tx, err := s.db.Begin(ctx)
	if err != nil {
		return AdminPoll{}, fmt.Errorf("begin update poll: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var currentTitle string
	var currentHide bool
	var currentEnds *time.Time
	err = tx.QueryRow(ctx, `
		SELECT title, hide_results, ends_at FROM content.polls
		WHERE slug = $1 FOR UPDATE`, slug).Scan(&currentTitle, &currentHide, &currentEnds)
	if errors.Is(err, pgx.ErrNoRows) {
		return AdminPoll{}, ErrNotFound
	}
	if err != nil {
		return AdminPoll{}, fmt.Errorf("lock poll %q: %w", slug, err)
	}
	title := currentTitle
	if newTitle != nil {
		title = *newTitle
	}
	hide := currentHide
	if req.HideResults != nil {
		hide = *req.HideResults
	}
	ends := currentEnds
	if setEnds {
		ends = newEnds
	}
	if _, err := tx.Exec(ctx, `
		UPDATE content.polls
		SET title = $2, hide_results = $3, ends_at = $4,
		    announced_at = CASE WHEN $5 THEN NULL ELSE announced_at END,
		    updated_at = now()
		WHERE slug = $1`, slug, title, hide, ends, setEnds); err != nil {
		return AdminPoll{}, fmt.Errorf("update poll %q: %w", slug, err)
	}

	// Check existing labels and option ids before mutating, so a bad request
	// leaves the poll untouched.
	optRows, err := tx.Query(ctx, `
		SELECT id, label FROM content.poll_options WHERE poll_slug = $1`, slug)
	if err != nil {
		return AdminPoll{}, fmt.Errorf("read poll options: %w", err)
	}
	optionsByID := make(map[string]string)
	labelsByKey := make(map[string]string)
	for optRows.Next() {
		var id, label string
		if err := optRows.Scan(&id, &label); err != nil {
			optRows.Close()
			return AdminPoll{}, fmt.Errorf("scan poll option: %w", err)
		}
		optionsByID[id] = label
		labelsByKey[strings.ToLower(strings.TrimSpace(label))] = id
	}
	if err := optRows.Err(); err != nil {
		optRows.Close()
		return AdminPoll{}, fmt.Errorf("iterate poll options: %w", err)
	}
	optRows.Close()

	toDelete := make(map[string]bool, len(deleteIDs))
	for _, id := range deleteIDs {
		if _, ok := optionsByID[id]; !ok {
			return AdminPoll{}, invalid("opção não encontrada nesta enquete")
		}
		if toDelete[id] {
			return AdminPoll{}, invalid("opção repetida na remoção")
		}
		toDelete[id] = true
	}
	for _, label := range addLabels {
		if existingID, exists := labelsByKey[strings.ToLower(label)]; exists {
			// Deleting the same label in this same request still counts as a
			// duplicate unless it is removed first; refusing is simpler and safe.
			if !toDelete[existingID] {
				return AdminPoll{}, invalid("opção já existe nesta enquete")
			}
		}
	}

	var maxPos int
	if err := tx.QueryRow(ctx, `
		SELECT COALESCE(max(position), 0) FROM content.poll_options
		WHERE poll_slug = $1`, slug).Scan(&maxPos); err != nil {
		return AdminPoll{}, fmt.Errorf("read max option position: %w", err)
	}
	for id := range toDelete {
		if _, err := tx.Exec(ctx, `
			DELETE FROM content.poll_options WHERE id = $1 AND poll_slug = $2`,
			id, slug); err != nil {
			return AdminPoll{}, fmt.Errorf("delete poll option: %w", err)
		}
	}
	for _, label := range addLabels {
		maxPos += 10
		if _, err := tx.Exec(ctx, `
			INSERT INTO content.poll_options (id, poll_slug, label, position)
			VALUES ($1, $2, $3, $4)`,
			"opt_"+pgxdb.ShortID(), slug, label, maxPos); err != nil {
			return AdminPoll{}, fmt.Errorf("add poll option: %w", err)
		}
	}

	payload := map[string]any{
		"action":         "poll_update",
		"slug":           slug,
		"title":          title,
		"hide_results":   hide,
		"ends_at":        ends,
		"add_options":    addLabels,
		"delete_options": deleteIDs,
	}
	if err := auditIn(ctx, tx, actor, slug, payload); err != nil {
		return AdminPoll{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return AdminPoll{}, fmt.Errorf("commit update poll: %w", err)
	}
	return s.adminPoll(ctx, slug, s.now().UTC())
}

// AdminDeletePoll removes a poll; options and votes cascade.
func (s *Service) AdminDeletePoll(ctx context.Context, actor Player, slug string) error {
	slug = strings.TrimSpace(slug)
	if slug == "" {
		return invalid("slug da enquete é obrigatório")
	}
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin delete poll: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	tag, err := tx.Exec(ctx, `DELETE FROM content.polls WHERE slug = $1`, slug)
	if err != nil {
		return fmt.Errorf("delete poll %q: %w", slug, err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	if err := auditIn(ctx, tx, actor, slug, map[string]any{
		"action": "poll_delete", "slug": slug,
	}); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit delete poll: %w", err)
	}
	return nil
}

/* ------------------------------------------------------------------ notices */

// AdminNotice is one notice row as the admin panel sees it.
type AdminNotice struct {
	ID         int64     `json:"id"`
	Text       string    `json:"text"`
	TargetUUID *string   `json:"target_uuid"`
	TargetName *string   `json:"target_name"`
	AuthorUUID string    `json:"author_uuid"`
	AuthorName string    `json:"author_name"`
	CreatedAt  time.Time `json:"created_at"`
}

// AdminNotices lists notices newest first.
func (s *Service) AdminNotices(ctx context.Context, limit int) ([]AdminNotice, error) {
	if limit <= 0 {
		limit = 100
	}
	if limit > 500 {
		limit = 500
	}
	rows, err := s.db.Query(ctx, `
		SELECT id, text, target_uuid, target_name, author_uuid, author_name, created_at
		FROM content.notices
		ORDER BY created_at DESC, id DESC
		LIMIT $1`, limit)
	if err != nil {
		return nil, fmt.Errorf("admin notices: %w", err)
	}
	defer rows.Close()
	out := make([]AdminNotice, 0, limit)
	for rows.Next() {
		var n AdminNotice
		if err := rows.Scan(&n.ID, &n.Text, &n.TargetUUID, &n.TargetName,
			&n.AuthorUUID, &n.AuthorName, &n.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan admin notice: %w", err)
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

func (s *Service) resolveNoticeTarget(ctx context.Context, rawUUID, rawName *string) (*string, *string, error) {
	uuidText := ""
	if rawUUID != nil {
		uuidText = strings.TrimSpace(*rawUUID)
	}
	nameText := ""
	if rawName != nil {
		nameText = strings.TrimSpace(*rawName)
	}
	if uuidText == "" && nameText == "" {
		return nil, nil, nil
	}
	var foundUUID, foundName string
	if uuidText != "" {
		canonical, ok := NormalizeUUID(uuidText)
		if !ok {
			return nil, nil, invalid("uuid do destino inválido")
		}
		compact := strings.ReplaceAll(canonical, "-", "")
		err := s.db.QueryRow(ctx, `
			SELECT uuid, name FROM (`+rosterUnion+`) u
			WHERE replace(lower(uuid), '-', '') = $1 AND name <> ''
			ORDER BY updated_at DESC
			LIMIT 1`, compact).Scan(&foundUUID, &foundName)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil, invalid("jogador de destino não encontrado")
		}
		if err != nil {
			return nil, nil, fmt.Errorf("resolve notice target uuid: %w", err)
		}
		canonicalFound, ok := NormalizeUUID(foundUUID)
		if ok {
			foundUUID = canonicalFound
		}
		if nameText != "" {
			foundName = nameText
		}
	} else {
		err := s.db.QueryRow(ctx, `
			SELECT uuid, name FROM (`+rosterUnion+`) u
			WHERE lower(name) = lower($1) AND uuid <> ''
			ORDER BY updated_at DESC
			LIMIT 1`, nameText).Scan(&foundUUID, &foundName)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil, invalid("jogador de destino não encontrado")
		}
		if err != nil {
			return nil, nil, fmt.Errorf("resolve notice target name: %w", err)
		}
		canonicalFound, ok := NormalizeUUID(foundUUID)
		if ok {
			foundUUID = canonicalFound
		}
	}
	return &foundUUID, &foundName, nil
}

// AdminCreateNotice inserts a global or targeted notice and audits it.
func (s *Service) AdminCreateNotice(ctx context.Context, actor Player, text string, targetUUID, targetName *string) (AdminNotice, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return AdminNotice{}, invalid("texto do aviso é obrigatório")
	}
	resolvedUUID, resolvedName, err := s.resolveNoticeTarget(ctx, targetUUID, targetName)
	if err != nil {
		return AdminNotice{}, err
	}
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return AdminNotice{}, fmt.Errorf("begin create notice: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var notice AdminNotice
	err = tx.QueryRow(ctx, `
		INSERT INTO content.notices (text, target_uuid, target_name, author_uuid, author_name)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id, text, target_uuid, target_name, author_uuid, author_name, created_at`,
		text, resolvedUUID, resolvedName, actor.UUID, actor.Name).Scan(
		&notice.ID, &notice.Text, &notice.TargetUUID, &notice.TargetName,
		&notice.AuthorUUID, &notice.AuthorName, &notice.CreatedAt)
	if err != nil {
		return AdminNotice{}, fmt.Errorf("insert notice: %w", err)
	}
	if err := auditIn(ctx, tx, actor, strconv.FormatInt(notice.ID, 10), map[string]any{
		"action": "notice_create", "id": notice.ID, "text": notice.Text,
		"target_uuid": notice.TargetUUID, "target_name": notice.TargetName,
	}); err != nil {
		return AdminNotice{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return AdminNotice{}, fmt.Errorf("commit create notice: %w", err)
	}
	return notice, nil
}

// AdminDeleteNotice removes one notice.
func (s *Service) AdminDeleteNotice(ctx context.Context, actor Player, id int64) error {
	if id <= 0 {
		return invalid("id do aviso inválido")
	}
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin delete notice: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	tag, err := tx.Exec(ctx, `DELETE FROM content.notices WHERE id = $1`, id)
	if err != nil {
		return fmt.Errorf("delete notice: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	if err := auditIn(ctx, tx, actor, strconv.FormatInt(id, 10), map[string]any{
		"action": "notice_delete", "id": id,
	}); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit delete notice: %w", err)
	}
	return nil
}

/* ----------------------------------------------------------------- changelog */

// AdminChangeEntry is one changelog row in the admin panel.
type AdminChangeEntry struct {
	ID         int64     `json:"id"`
	Title      string    `json:"title"`
	Body       string    `json:"body"`
	AuthorUUID string    `json:"author_uuid"`
	AuthorName string    `json:"author_name"`
	CreatedAt  time.Time `json:"created_at"`
}

// AdminChangelog lists entries newest first.
func (s *Service) AdminChangelog(ctx context.Context, limit int) ([]AdminChangeEntry, error) {
	if limit <= 0 {
		limit = 50
	}
	if limit > 500 {
		limit = 500
	}
	rows, err := s.db.Query(ctx, `
		SELECT id, title, body, author_uuid, author_name, created_at
		FROM content.changelog
		ORDER BY created_at DESC, id DESC
		LIMIT $1`, limit)
	if err != nil {
		return nil, fmt.Errorf("admin changelog: %w", err)
	}
	defer rows.Close()
	out := make([]AdminChangeEntry, 0, limit)
	for rows.Next() {
		var e AdminChangeEntry
		if err := rows.Scan(&e.ID, &e.Title, &e.Body, &e.AuthorUUID,
			&e.AuthorName, &e.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan admin changelog: %w", err)
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// AdminCreateChangelog publishes one entry and audits it.
func (s *Service) AdminCreateChangelog(ctx context.Context, actor Player, title, body string) (AdminChangeEntry, error) {
	title = strings.TrimSpace(title)
	body = strings.TrimSpace(body)
	if title == "" {
		return AdminChangeEntry{}, invalid("título é obrigatório")
	}
	if body == "" {
		return AdminChangeEntry{}, invalid("texto é obrigatório")
	}
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return AdminChangeEntry{}, fmt.Errorf("begin create changelog: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var e AdminChangeEntry
	err = tx.QueryRow(ctx, `
		INSERT INTO content.changelog (title, body, author_uuid, author_name)
		VALUES ($1, $2, $3, $4)
		RETURNING id, title, body, author_uuid, author_name, created_at`,
		title, body, actor.UUID, actor.Name).Scan(
		&e.ID, &e.Title, &e.Body, &e.AuthorUUID, &e.AuthorName, &e.CreatedAt)
	if err != nil {
		return AdminChangeEntry{}, fmt.Errorf("insert changelog: %w", err)
	}
	if err := auditIn(ctx, tx, actor, strconv.FormatInt(e.ID, 10), map[string]any{
		"action": "changelog_create", "id": e.ID, "title": e.Title,
	}); err != nil {
		return AdminChangeEntry{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return AdminChangeEntry{}, fmt.Errorf("commit create changelog: %w", err)
	}
	return e, nil
}

// AdminDeleteChangelog removes one entry.
func (s *Service) AdminDeleteChangelog(ctx context.Context, actor Player, id int64) error {
	if id <= 0 {
		return invalid("id do changelog inválido")
	}
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin delete changelog: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	tag, err := tx.Exec(ctx, `DELETE FROM content.changelog WHERE id = $1`, id)
	if err != nil {
		return fmt.Errorf("delete changelog: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	if err := auditIn(ctx, tx, actor, strconv.FormatInt(id, 10), map[string]any{
		"action": "changelog_delete", "id": id,
	}); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit delete changelog: %w", err)
	}
	return nil
}

/* ------------------------------------------------------------------ settings */

// SettingView is one domain setting in the portal shape.
type SettingView struct {
	Key        string  `json:"key"`
	Label      string  `json:"label"`
	Group      string  `json:"group"`
	Material   string  `json:"material"`
	Unit       string  `json:"unit"`
	Default    string  `json:"default"`
	Value      string  `json:"value"`
	Kind       string  `json:"kind"`
	Min        float64 `json:"min"`
	Max        float64 `json:"max"`
	Overridden bool    `json:"overridden"`
}

// SettingsPage is the grouped settings payload.
type SettingsPage struct {
	Settings []SettingView `json:"settings"`
	Groups   []string      `json:"groups"`
}

func settingViewOf(entry domainconfig.Setting, resolved, overrides map[string]string) SettingView {
	value := resolved[entry.Key]
	if value == "" {
		value = entry.Def
	}
	_, overridden := overrides[entry.Key]
	return SettingView{
		Key: entry.Key, Label: entry.Label, Group: entry.Group,
		Material: entry.Material, Unit: entry.Unit, Default: entry.Def,
		Value: value, Kind: string(entry.Kind),
		Min: entry.Min, Max: entry.Max, Overridden: overridden,
	}
}

// AdminSettings returns the resolved catalogue and its groups in catalogue order.
func (s *Service) AdminSettings(ctx context.Context) (SettingsPage, error) {
	resolved, overrides, err := s.domainRepo.Resolve(ctx)
	if err != nil {
		return SettingsPage{}, fmt.Errorf("resolve domain settings: %w", err)
	}
	catalog := domainconfig.Catalog()
	settings := make([]SettingView, 0, len(catalog))
	groups := make([]string, 0)
	seenGroup := make(map[string]bool)
	for _, entry := range catalog {
		if !seenGroup[entry.Group] {
			seenGroup[entry.Group] = true
			groups = append(groups, entry.Group)
		}
		settings = append(settings, settingViewOf(entry, resolved, overrides))
	}
	return SettingsPage{Settings: settings, Groups: groups}, nil
}

// AdminSetSetting validates, stores and audits one domain setting.
func (s *Service) AdminSetSetting(ctx context.Context, actor Player, key, value string) (SettingView, error) {
	key = strings.TrimSpace(key)
	if key == "" {
		return SettingView{}, invalid("chave da configuração é obrigatória")
	}
	err := s.domainRepo.Set(ctx, key, value)
	switch {
	case errors.Is(err, domainconfig.ErrUnknownSetting):
		return SettingView{}, invalid("configuração desconhecida")
	case errors.Is(err, domainconfig.ErrOutOfRange):
		return SettingView{}, invalid("valor fora do intervalo permitido")
	case err != nil:
		return SettingView{}, fmt.Errorf("set domain setting: %w", err)
	}
	resolved, overrides, err := s.domainRepo.Resolve(ctx)
	if err != nil {
		return SettingView{}, fmt.Errorf("resolve domain settings: %w", err)
	}
	var entry *domainconfig.Setting
	for _, e := range domainconfig.Catalog() {
		if e.Key == key {
			copy := e
			entry = &copy
			break
		}
	}
	if entry == nil {
		return SettingView{}, invalid("configuração desconhecida")
	}
	view := settingViewOf(*entry, resolved, overrides)
	if err := s.audit(ctx, actor, key, map[string]any{
		"action": "setting_update", "key": key, "value": view.Value,
	}); err != nil {
		return SettingView{}, err
	}
	return view, nil
}

/* ------------------------------------------------------------------ listings */

// AdminListingsPage is one page of shop listings with a total count.
type AdminListingsPage struct {
	Listings []AdminListing `json:"listings"`
	Total    int64          `json:"total"`
}

// AdminListing is one listing row for the admin store table.
type AdminListing struct {
	ID         string     `json:"id"`
	SellerUUID string     `json:"seller_uuid"`
	SellerName string     `json:"seller_name"`
	Material   string     `json:"material"`
	ItemName   string     `json:"item_name"`
	Qty        int        `json:"qty"`
	UnitPrice  int64      `json:"unit_price"`
	PriceMode  string     `json:"price_mode"`
	HeartKind  *string    `json:"heart_kind"`
	RemovedAt  *time.Time `json:"removed_at"`
	CreatedAt  time.Time  `json:"created_at"`
}

// AdminListings lists shop listings filtered by status and name query.
func (s *Service) AdminListings(ctx context.Context, status, q string, limit int) (AdminListingsPage, error) {
	status = strings.ToLower(strings.TrimSpace(status))
	if status == "" {
		status = "live"
	}
	var statusClause string
	switch status {
	case "live":
		statusClause = "AND removed_at IS NULL"
	case "removed":
		statusClause = "AND removed_at IS NOT NULL"
	case "all":
		statusClause = ""
	default:
		return AdminListingsPage{}, invalid("status inválido")
	}
	q = strings.TrimSpace(q)
	if limit <= 0 {
		limit = 100
	}
	if limit > 500 {
		limit = 500
	}
	args := make([]any, 0, 3)
	where := "WHERE 1=1 " + statusClause
	if q != "" {
		args = append(args, q)
		where += fmt.Sprintf(` AND (strpos(lower(item_name), lower($%d)) > 0
			OR strpos(lower(seller_name), lower($%d)) > 0
			OR strpos(lower(material), lower($%d)) > 0)`, len(args), len(args), len(args))
	}
	args = append(args, limit)
	query := fmt.Sprintf(`
		SELECT id, seller_uuid, seller_name, material, item_name, qty, unit_price,
		       price_mode, NULLIF(heart_kind, ''), removed_at, created_at,
		       count(*) OVER() AS total
		FROM shop.listings
		%s
		ORDER BY created_at DESC, id DESC
		LIMIT $%d`, where, len(args))
	rows, err := s.db.Query(ctx, query, args...)
	if err != nil {
		return AdminListingsPage{}, fmt.Errorf("admin listings: %w", err)
	}
	defer rows.Close()
	out := AdminListingsPage{Listings: make([]AdminListing, 0)}
	for rows.Next() {
		var l AdminListing
		if err := rows.Scan(&l.ID, &l.SellerUUID, &l.SellerName, &l.Material,
			&l.ItemName, &l.Qty, &l.UnitPrice, &l.PriceMode, &l.HeartKind,
			&l.RemovedAt, &l.CreatedAt, &out.Total); err != nil {
			return AdminListingsPage{}, fmt.Errorf("scan admin listing: %w", err)
		}
		out.Listings = append(out.Listings, l)
	}
	if err := rows.Err(); err != nil {
		return AdminListingsPage{}, fmt.Errorf("iterate admin listings: %w", err)
	}
	return out, nil
}

/* --------------------------------------------------------------------- audit */

// AdminAuditEntry is one full row from ops.audit_journal.
type AdminAuditEntry struct {
	ID        int64     `json:"id"`
	At        time.Time `json:"at"`
	Source    string    `json:"source"`
	Entity    string    `json:"entity"`
	Op        string    `json:"op"`
	RowKey    string    `json:"row_key"`
	ActorUUID string    `json:"actor_uuid"`
	ActorName string    `json:"actor_name"`
	Payload   any       `json:"payload"`
	Before    any       `json:"before"`
	After     any       `json:"after"`
}

// AdminAudit reads the audit journal newest first, capped at 100 rows.
func (s *Service) AdminAudit(ctx context.Context, limit int, q string) ([]AdminAuditEntry, error) {
	if limit <= 0 {
		limit = 100
	}
	if limit > 100 {
		limit = 100
	}
	q = strings.TrimSpace(q)
	rows, err := s.db.Query(ctx, `
		SELECT id, at, source, entity, op, row_key, actor_uuid, actor_name,
		       payload, before, after
		FROM ops.audit_journal
		WHERE $1 = ''
		   OR strpos(lower(entity), lower($1)) > 0
		   OR strpos(lower(row_key), lower($1)) > 0
		   OR strpos(lower(actor_name), lower($1)) > 0
		   OR strpos(lower(actor_uuid), lower($1)) > 0
		   OR strpos(lower(source), lower($1)) > 0
		   OR strpos(lower(op), lower($1)) > 0
		ORDER BY at DESC, id DESC
		LIMIT $2`, q, limit)
	if err != nil {
		return nil, fmt.Errorf("admin audit: %w", err)
	}
	defer rows.Close()
	out := make([]AdminAuditEntry, 0, limit)
	for rows.Next() {
		var e AdminAuditEntry
		if err := rows.Scan(&e.ID, &e.At, &e.Source, &e.Entity, &e.Op,
			&e.RowKey, &e.ActorUUID, &e.ActorName, &e.Payload,
			&e.Before, &e.After); err != nil {
			return nil, fmt.Errorf("scan admin audit: %w", err)
		}
		out = append(out, e)
	}
	return out, rows.Err()
}
