package portal

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/domain/dimensions"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/domain/inbox"
)

/* ------------------------------------------------------------------ profile */

// ProfileResponse is the player's overview tab.
type ProfileResponse struct {
	Player         Player            `json:"player"`
	Wallet         WalletSummary     `json:"wallet"`
	Stats          StatsView         `json:"stats"`
	Ranks          RankSet           `json:"ranks"`
	Professions    []ProfessionRow   `json:"professions"`
	ProfessionRank int               `json:"profession_rank"`
	Hearts         []HeartOwned      `json:"hearts"`
	Guild          *ProfileGuild     `json:"guild"`
	Dimensions     ProfileDimensions `json:"dimensions"`
	UnreadInbox    int               `json:"unread_inbox"`
}

// WalletSummary is a balance and its Forbes position (0 when unranked).
type WalletSummary struct {
	Balance int64 `json:"balance"`
	Rank    int   `json:"rank"`
}

// StatsView mirrors the cached statistics row; a missing row is zeroed with a
// null timestamp.
type StatsView struct {
	PlaySeconds   int64      `json:"play_seconds"`
	MobsKilled    int        `json:"mobs_killed"`
	BlocksMined   int        `json:"blocks_mined"`
	ItemsUsed     int        `json:"items_used"`
	Deaths        int        `json:"deaths"`
	DistanceCm    int64      `json:"distance_cm"`
	PlayersKilled int        `json:"players_killed"`
	UpdatedAt     *time.Time `json:"updated_at"`
}

// RankSet is the four public board positions.
type RankSet struct {
	Wallet   int `json:"wallet"`
	Playtime int `json:"playtime"`
	Mobs     int `json:"mobs"`
	Blocks   int `json:"blocks"`
}

// ProfessionRow is one mirrored profession row.
type ProfessionRow struct {
	UUID      string    `json:"uuid"`
	Name      string    `json:"name"`
	MainProf  string    `json:"main_prof"`
	MainLevel int       `json:"main_level"`
	MainXP    int       `json:"main_xp"`
	UpdatedAt time.Time `json:"updated_at"`
}

// HeartOwned is one heart in the player's collection.
type HeartOwned struct {
	Kind       string    `json:"kind"`
	AcquiredAt time.Time `json:"acquired_at"`
	Transfers  int       `json:"transfers"`
	Progress   int       `json:"progress"`
}

// ProfileGuild is the compact guild card shown on the profile.
type ProfileGuild struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Tag         string `json:"tag"`
	Color       string `json:"color"`
	Role        string `json:"role"`
	OwnerUUID   string `json:"owner_uuid"`
	OwnerName   string `json:"owner_name"`
	MemberCount int    `json:"member_count"`
}

// ProfileDimensions is the dimension section of the profile.
type ProfileDimensions struct {
	Nether DimensionOffering `json:"nether"`
	End    DimensionOffering `json:"end"`
	Active []ActiveDimension `json:"active"`
}

// DimensionOffering is the resolved price and duration of one dimension.
type DimensionOffering struct {
	Price           int64 `json:"price"`
	DurationSeconds int   `json:"duration_seconds"`
}

// ActiveDimension is one live pass.
type ActiveDimension struct {
	ID          string    `json:"id"`
	Dimension   string    `json:"dimension"`
	Price       int64     `json:"price"`
	PurchasedAt time.Time `json:"purchased_at"`
	ExpiresAt   time.Time `json:"expires_at"`
	Status      string    `json:"status"`
}

// Profile builds the player overview strictly scoped to p.UUID.
func (s *Service) Profile(ctx context.Context, p Player) (ProfileResponse, error) {
	wallet, err := s.walletSummary(ctx, p.UUID)
	if err != nil {
		return ProfileResponse{}, err
	}
	stats, err := s.playerStats(ctx, p.UUID)
	if err != nil {
		return ProfileResponse{}, err
	}
	ranks := RankSet{Wallet: wallet.Rank}
	if ranks.Playtime, err = s.statRank(ctx, p.UUID, "play_seconds"); err != nil {
		return ProfileResponse{}, err
	}
	if ranks.Mobs, err = s.statRank(ctx, p.UUID, "mobs_killed"); err != nil {
		return ProfileResponse{}, err
	}
	if ranks.Blocks, err = s.statRank(ctx, p.UUID, "blocks_mined"); err != nil {
		return ProfileResponse{}, err
	}
	professions, err := s.playerProfessions(ctx, p.UUID)
	if err != nil {
		return ProfileResponse{}, err
	}
	professionRank, err := s.professionRank(ctx, p.UUID)
	if err != nil {
		return ProfileResponse{}, err
	}
	hearts, err := s.ownedHearts(ctx, p.UUID)
	if err != nil {
		return ProfileResponse{}, err
	}
	guild, err := s.profileGuild(ctx, p.UUID)
	if err != nil {
		return ProfileResponse{}, err
	}
	cfg, err := s.dimsRepo.Config(ctx)
	if err != nil {
		return ProfileResponse{}, fmt.Errorf("profile dimension config: %w", err)
	}
	active, err := s.activeDimensions(ctx, p.UUID)
	if err != nil {
		return ProfileResponse{}, err
	}
	unread, err := s.inbox.Unread(ctx, p.UUID)
	if err != nil {
		return ProfileResponse{}, fmt.Errorf("profile inbox unread: %w", err)
	}

	return ProfileResponse{
		Player:         p,
		Wallet:         wallet,
		Stats:          stats,
		Ranks:          ranks,
		Professions:    professions,
		ProfessionRank: professionRank,
		Hearts:         hearts,
		Guild:          guild,
		Dimensions: ProfileDimensions{
			Nether: DimensionOffering{
				Price:           cfg.Prices[dimensions.DimNether],
				DurationSeconds: cfg.Durations[dimensions.DimNether],
			},
			End: DimensionOffering{
				Price:           cfg.Prices[dimensions.DimEnd],
				DurationSeconds: cfg.Durations[dimensions.DimEnd],
			},
			Active: active,
		},
		UnreadInbox: unread,
	}, nil
}

func (s *Service) walletSummary(ctx context.Context, playerUUID string) (WalletSummary, error) {
	var out WalletSummary
	err := s.db.QueryRow(ctx, `
		SELECT balance, r FROM (
			SELECT player_uuid, balance,
			       rank() OVER (ORDER BY balance DESC, lower(player_name) ASC, player_uuid ASC) AS r
			FROM coins.wallets
		) w WHERE player_uuid = $1`, playerUUID).Scan(&out.Balance, &out.Rank)
	if errors.Is(err, pgx.ErrNoRows) {
		return out, nil
	}
	if err != nil {
		return WalletSummary{}, fmt.Errorf("wallet summary: %w", err)
	}
	return out, nil
}

func (s *Service) playerStats(ctx context.Context, playerUUID string) (StatsView, error) {
	var st StatsView
	var updated time.Time
	err := s.db.QueryRow(ctx, `
		SELECT play_seconds, mobs_killed, blocks_mined, items_used, deaths,
		       distance_cm, players_killed, updated_at
		FROM content.player_stats WHERE player_uuid = $1`, playerUUID).Scan(
		&st.PlaySeconds, &st.MobsKilled, &st.BlocksMined, &st.ItemsUsed,
		&st.Deaths, &st.DistanceCm, &st.PlayersKilled, &updated)
	if errors.Is(err, pgx.ErrNoRows) {
		return st, nil
	}
	if err != nil {
		return StatsView{}, fmt.Errorf("player stats: %w", err)
	}
	st.UpdatedAt = &updated
	return st, nil
}

// statRank returns the player's 1-based rank on one statistics axis, or 0 when
// there is no cached row. The axis is whitelisted by the caller map.
func (s *Service) statRank(ctx context.Context, playerUUID, column string) (int, error) {
	safe, ok := axisColumns[column]
	if !ok {
		return 0, fmt.Errorf("unknown stat axis %q", column)
	}
	var rank int
	err := s.db.QueryRow(ctx, fmt.Sprintf(`
		SELECT r FROM (
			SELECT player_uuid,
			       rank() OVER (ORDER BY %s DESC, lower(player_name) ASC, player_uuid ASC) AS r
			FROM content.player_stats
		) ranked WHERE player_uuid = $1`, safe), playerUUID).Scan(&rank)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("stat rank: %w", err)
	}
	return rank, nil
}

func (s *Service) playerProfessions(ctx context.Context, playerUUID string) ([]ProfessionRow, error) {
	rows, err := s.db.Query(ctx, `
		SELECT uuid::text, name, main_prof, main_level, main_xp, updated_at
		FROM professions.players WHERE uuid::text = $1`, playerUUID)
	if err != nil {
		return nil, fmt.Errorf("player professions: %w", err)
	}
	defer rows.Close()
	out := make([]ProfessionRow, 0, 1)
	for rows.Next() {
		var row ProfessionRow
		if err := rows.Scan(&row.UUID, &row.Name, &row.MainProf, &row.MainLevel,
			&row.MainXP, &row.UpdatedAt); err != nil {
			return nil, fmt.Errorf("scan profession: %w", err)
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

func (s *Service) professionRank(ctx context.Context, playerUUID string) (int, error) {
	var rank int
	err := s.db.QueryRow(ctx, `
		SELECT r FROM (
			SELECT uuid::text AS uuid,
			       rank() OVER (ORDER BY main_level DESC, main_xp DESC, lower(name) ASC, uuid ASC) AS r
			FROM professions.players
		) ranked WHERE uuid = $1`, playerUUID).Scan(&rank)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("profession rank: %w", err)
	}
	return rank, nil
}

func (s *Service) ownedHearts(ctx context.Context, playerUUID string) ([]HeartOwned, error) {
	rows, err := s.db.Query(ctx, `
		SELECT o.kind, o.acquired_at, COALESCE(t.transfers, o.transfers, 0),
		       COALESCE(p.progress, 0)
		FROM hearts.owners o
		LEFT JOIN hearts.transfers t ON t.kind = o.kind
		LEFT JOIN hearts.progress p ON p.kind = o.kind AND p.uuid = o.owner
		WHERE o.owner::text = $1
		ORDER BY o.kind ASC`, playerUUID)
	if err != nil {
		return nil, fmt.Errorf("owned hearts: %w", err)
	}
	defer rows.Close()
	out := make([]HeartOwned, 0)
	for rows.Next() {
		var h HeartOwned
		if err := rows.Scan(&h.Kind, &h.AcquiredAt, &h.Transfers, &h.Progress); err != nil {
			return nil, fmt.Errorf("scan owned heart: %w", err)
		}
		out = append(out, h)
	}
	return out, rows.Err()
}

func (s *Service) profileGuild(ctx context.Context, playerUUID string) (*ProfileGuild, error) {
	var g ProfileGuild
	err := s.db.QueryRow(ctx, `
		SELECT g.id, g.name, g.tag, g.color, g.owner_uuid, g.owner_name, m.role,
		       (SELECT count(*) FROM guild.members mm WHERE mm.guild_id = g.id)
		FROM guild.registry g
		JOIN guild.members m ON m.guild_id = g.id
		WHERE m.player_uuid = $1 AND g.active
		ORDER BY lower(g.name), g.id
		LIMIT 1`, playerUUID).Scan(
		&g.ID, &g.Name, &g.Tag, &g.Color, &g.OwnerUUID, &g.OwnerName,
		&g.Role, &g.MemberCount)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("profile guild: %w", err)
	}
	return &g, nil
}

func (s *Service) activeDimensions(ctx context.Context, playerUUID string) ([]ActiveDimension, error) {
	rows, err := s.db.Query(ctx, `
		SELECT id::text, dimension, price, purchased_at, expires_at, status
		FROM content.dimension_sessions
		WHERE player_uuid = $1 AND status = 'active'
		ORDER BY purchased_at DESC`, playerUUID)
	if err != nil {
		return nil, fmt.Errorf("active dimensions: %w", err)
	}
	defer rows.Close()
	out := make([]ActiveDimension, 0)
	for rows.Next() {
		var d ActiveDimension
		if err := rows.Scan(&d.ID, &d.Dimension, &d.Price, &d.PurchasedAt,
			&d.ExpiresAt, &d.Status); err != nil {
			return nil, fmt.Errorf("scan active dimension: %w", err)
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

/* ------------------------------------------------------------------- wallet */

// WalletPage is the wallet tab.
type WalletPage struct {
	Balance       int64          `json:"balance"`
	Rank          int            `json:"rank"`
	Ledger        []LedgerRow    `json:"ledger"`
	Pix           []PixRow       `json:"pix"`
	Welcome       *WelcomeBonus  `json:"welcome"`
	DailyClaims   []DailyClaim   `json:"daily_claims"`
	MissionClaims []MissionClaim `json:"mission_claims"`
}

// LedgerRow is one statement movement.
type LedgerRow struct {
	ID       string    `json:"id"`
	Kind     string    `json:"kind"`
	At       time.Time `json:"at"`
	ItemName string    `json:"item_name"`
	Material string    `json:"material"`
	Qty      int       `json:"qty"`
	Total    int64     `json:"total"`
	Other    string    `json:"other"`
	Refunded bool      `json:"refunded"`
}

// PixRow is one Pix transfer side.
type PixRow struct {
	ID           string    `json:"id"`
	Direction    string    `json:"direction"`
	Amount       int64     `json:"amount"`
	Counterparty string    `json:"counterparty"`
	CreatedAt    time.Time `json:"created_at"`
}

// WelcomeBonus is the one-time join bonus row, when granted.
type WelcomeBonus struct {
	Amount    int64     `json:"amount"`
	GrantedAt time.Time `json:"granted_at"`
}

// DailyClaim is one daily reward history row.
type DailyClaim struct {
	Date      string    `json:"date"`
	Amount    int64     `json:"amount"`
	ClaimedAt time.Time `json:"claimed_at"`
}

// MissionClaim is one paid mission row.
type MissionClaim struct {
	Kind        string    `json:"kind"`
	MissionName string    `json:"mission_name"`
	Reward      int64     `json:"reward"`
	ClaimedAt   time.Time `json:"claimed_at"`
}

// Wallet returns the player's statement, Pix, bonus and claims, scoped to p.
func (s *Service) Wallet(ctx context.Context, p Player, limit int) (WalletPage, error) {
	if limit <= 0 {
		limit = 100
	}
	if limit > 180 {
		limit = 180
	}
	wallet, err := s.walletSummary(ctx, p.UUID)
	if err != nil {
		return WalletPage{}, err
	}
	statement, err := s.ledgerRepo.Statement(ctx, p.UUID)
	if err != nil {
		return WalletPage{}, fmt.Errorf("wallet statement: %w", err)
	}
	if len(statement) > limit {
		statement = statement[:limit]
	}
	ledgerRows := make([]LedgerRow, 0, len(statement))
	for _, row := range statement {
		ledgerRows = append(ledgerRows, LedgerRow{
			ID: row.ID, Kind: row.Kind, At: row.At, ItemName: row.ItemName,
			Material: row.Material, Qty: row.Qty, Total: row.Total,
			Other: row.Other, Refunded: row.Refunded,
		})
	}

	pix, err := s.playerPix(ctx, p.UUID, limit)
	if err != nil {
		return WalletPage{}, err
	}
	welcome, err := s.playerWelcome(ctx, p.UUID)
	if err != nil {
		return WalletPage{}, err
	}
	daily, err := s.playerDailyClaims(ctx, p.UUID, limit)
	if err != nil {
		return WalletPage{}, err
	}
	missions, err := s.playerMissionClaims(ctx, p.UUID, limit)
	if err != nil {
		return WalletPage{}, err
	}
	return WalletPage{
		Balance:       wallet.Balance,
		Rank:          wallet.Rank,
		Ledger:        ledgerRows,
		Pix:           pix,
		Welcome:       welcome,
		DailyClaims:   daily,
		MissionClaims: missions,
	}, nil
}

func (s *Service) playerPix(ctx context.Context, playerUUID string, limit int) ([]PixRow, error) {
	rows, err := s.db.Query(ctx, `
		SELECT id, direction, amount, counterparty, created_at FROM (
			SELECT id, 'in' AS direction, amount, from_name AS counterparty, created_at
			FROM coins.pix_transfers WHERE to_uuid = $1
			UNION ALL
			SELECT id, 'out', amount, to_name, created_at
			FROM coins.pix_transfers WHERE from_uuid = $1
		) t ORDER BY created_at DESC, id DESC
		LIMIT $2`, playerUUID, limit)
	if err != nil {
		return nil, fmt.Errorf("player pix: %w", err)
	}
	defer rows.Close()
	out := make([]PixRow, 0)
	for rows.Next() {
		var row PixRow
		if err := rows.Scan(&row.ID, &row.Direction, &row.Amount,
			&row.Counterparty, &row.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan pix: %w", err)
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

func (s *Service) playerWelcome(ctx context.Context, playerUUID string) (*WelcomeBonus, error) {
	var w WelcomeBonus
	err := s.db.QueryRow(ctx, `
		SELECT amount, granted_at FROM coins.welcome_bonuses WHERE player_uuid = $1`,
		playerUUID).Scan(&w.Amount, &w.GrantedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("player welcome bonus: %w", err)
	}
	return &w, nil
}

func (s *Service) playerDailyClaims(ctx context.Context, playerUUID string, limit int) ([]DailyClaim, error) {
	rows, err := s.db.Query(ctx, `
		SELECT claim_date::text, amount, claimed_at
		FROM coins.daily_claims
		WHERE player_uuid = $1
		ORDER BY claim_date DESC, claimed_at DESC
		LIMIT $2`, playerUUID, limit)
	if err != nil {
		return nil, fmt.Errorf("daily claims: %w", err)
	}
	defer rows.Close()
	out := make([]DailyClaim, 0)
	for rows.Next() {
		var row DailyClaim
		if err := rows.Scan(&row.Date, &row.Amount, &row.ClaimedAt); err != nil {
			return nil, fmt.Errorf("scan daily claim: %w", err)
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

func (s *Service) playerMissionClaims(ctx context.Context, playerUUID string, limit int) ([]MissionClaim, error) {
	rows, err := s.db.Query(ctx, `
		SELECT kind, mission_name, reward, claimed_at FROM (
			SELECT 'daily' AS kind, mission_name, reward, claimed_at
			FROM missions.daily_claims WHERE player_uuid = $1
			UNION ALL
			SELECT 'weekly', mission_name, reward, claimed_at
			FROM missions.weekly_claims WHERE player_uuid = $1
		) m ORDER BY claimed_at DESC LIMIT $2`, playerUUID, limit)
	if err != nil {
		return nil, fmt.Errorf("mission claims: %w", err)
	}
	defer rows.Close()
	out := make([]MissionClaim, 0)
	for rows.Next() {
		var row MissionClaim
		if err := rows.Scan(&row.Kind, &row.MissionName, &row.Reward, &row.ClaimedAt); err != nil {
			return nil, fmt.Errorf("scan mission claim: %w", err)
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

/* --------------------------------------------------------------------- shop */

// ShopPage is the shop tab: own listings, purchases, sales, bench and orders.
type ShopPage struct {
	Listings  []ShopListing `json:"listings"`
	Purchases []ShopSale    `json:"purchases"`
	Sales     []ShopSale    `json:"sales"`
	Shelf     []ShopShelf   `json:"shelf"`
	Orders    []ShopOrder   `json:"orders"`
}

// ShopListing is one listing of the player, live or removed.
type ShopListing struct {
	ID        string     `json:"id"`
	Material  string     `json:"material"`
	ItemName  string     `json:"item_name"`
	Qty       int        `json:"qty"`
	UnitPrice int64      `json:"unit_price"`
	PriceMode string     `json:"price_mode"`
	RemovedAt *time.Time `json:"removed_at"`
	CreatedAt time.Time  `json:"created_at"`
	HeartKind *string    `json:"heart_kind"`
}

// ShopSale is one purchase or sale row.
type ShopSale struct {
	ID         string     `json:"id"`
	ListingID  string     `json:"listing_id,omitempty"`
	SellerName string     `json:"seller_name,omitempty"`
	BuyerName  string     `json:"buyer_name,omitempty"`
	Material   string     `json:"material"`
	ItemName   string     `json:"item_name"`
	Qty        int        `json:"qty"`
	UnitPrice  int64      `json:"unit_price"`
	Total      int64      `json:"total"`
	Tax        int64      `json:"tax"`
	RefundedAt *time.Time `json:"refunded_at"`
	CreatedAt  time.Time  `json:"created_at"`
}

// ShopShelf is one live bench row.
type ShopShelf struct {
	ID        string    `json:"id"`
	Material  string    `json:"material"`
	ItemName  string    `json:"item_name"`
	Qty       int       `json:"qty"`
	UnitPrice *int64    `json:"unit_price"`
	PriceMode string    `json:"price_mode"`
	Slot      *int      `json:"slot"`
	CreatedAt time.Time `json:"created_at"`
}

// ShopOrder is one purchase order of the player.
type ShopOrder struct {
	ID        string     `json:"id"`
	Material  string     `json:"material"`
	ItemName  string     `json:"item_name"`
	Qty       int        `json:"qty"`
	Remaining int        `json:"remaining"`
	UnitPrice int64      `json:"unit_price"`
	PriceMode string     `json:"price_mode"`
	Escrow    int64      `json:"escrow"`
	Status    string     `json:"status"`
	CreatedAt time.Time  `json:"created_at"`
	ClosedAt  *time.Time `json:"closed_at"`
}

// Shop returns the player's shop data strictly for p.UUID.
func (s *Service) Shop(ctx context.Context, p Player) (ShopPage, error) {
	listings, err := s.playerListings(ctx, p.UUID)
	if err != nil {
		return ShopPage{}, err
	}
	purchases, err := s.playerSales(ctx, p.UUID, "buyer_uuid", true)
	if err != nil {
		return ShopPage{}, err
	}
	sales, err := s.playerSales(ctx, p.UUID, "seller_uuid", false)
	if err != nil {
		return ShopPage{}, err
	}
	shelf, err := s.playerShelf(ctx, p.UUID)
	if err != nil {
		return ShopPage{}, err
	}
	orders, err := s.playerOrders(ctx, p.UUID)
	if err != nil {
		return ShopPage{}, err
	}
	return ShopPage{
		Listings: listings, Purchases: purchases, Sales: sales,
		Shelf: shelf, Orders: orders,
	}, nil
}

func (s *Service) playerListings(ctx context.Context, playerUUID string) ([]ShopListing, error) {
	rows, err := s.db.Query(ctx, `
		SELECT id, material, item_name, qty, unit_price, price_mode,
		       removed_at, created_at, NULLIF(heart_kind, '')
		FROM shop.listings
		WHERE seller_uuid = $1
		ORDER BY created_at DESC, id DESC
		LIMIT 200`, playerUUID)
	if err != nil {
		return nil, fmt.Errorf("player listings: %w", err)
	}
	defer rows.Close()
	out := make([]ShopListing, 0)
	for rows.Next() {
		var l ShopListing
		if err := rows.Scan(&l.ID, &l.Material, &l.ItemName, &l.Qty,
			&l.UnitPrice, &l.PriceMode, &l.RemovedAt, &l.CreatedAt, &l.HeartKind); err != nil {
			return nil, fmt.Errorf("scan listing: %w", err)
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

func (s *Service) playerSales(ctx context.Context, playerUUID, column string, buyer bool) ([]ShopSale, error) {
	if column != "buyer_uuid" && column != "seller_uuid" {
		return nil, fmt.Errorf("unknown sale owner column %q", column)
	}
	var query string
	if buyer {
		query = `
			SELECT id, listing_id, seller_name, '' AS buyer_name, material, item_name,
			       qty, unit_price, total, tax, refunded_at, created_at
			FROM shop.sales WHERE buyer_uuid = $1
			ORDER BY created_at DESC, id DESC LIMIT 200`
	} else {
		query = `
			SELECT id, '' AS listing_id, '' AS seller_name, buyer_name, material, item_name,
			       qty, unit_price, total, tax, refunded_at, created_at
			FROM shop.sales WHERE seller_uuid = $1
			ORDER BY created_at DESC, id DESC LIMIT 200`
	}
	_ = column
	rows, err := s.db.Query(ctx, query, playerUUID)
	if err != nil {
		return nil, fmt.Errorf("player sales: %w", err)
	}
	defer rows.Close()
	out := make([]ShopSale, 0)
	for rows.Next() {
		var row ShopSale
		if err := rows.Scan(&row.ID, &row.ListingID, &row.SellerName, &row.BuyerName,
			&row.Material, &row.ItemName, &row.Qty, &row.UnitPrice, &row.Total,
			&row.Tax, &row.RefundedAt, &row.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan sale: %w", err)
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

func (s *Service) playerShelf(ctx context.Context, playerUUID string) ([]ShopShelf, error) {
	rows, err := s.db.Query(ctx, `
		SELECT id, material, item_name, qty, unit_price, price_mode, slot, created_at
		FROM shop.shelf_items
		WHERE seller_uuid = $1 AND removed_at IS NULL
		ORDER BY slot ASC NULLS LAST, created_at ASC, id ASC`, playerUUID)
	if err != nil {
		return nil, fmt.Errorf("player shelf: %w", err)
	}
	defer rows.Close()
	out := make([]ShopShelf, 0)
	for rows.Next() {
		var row ShopShelf
		if err := rows.Scan(&row.ID, &row.Material, &row.ItemName, &row.Qty,
			&row.UnitPrice, &row.PriceMode, &row.Slot, &row.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan shelf: %w", err)
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

func (s *Service) playerOrders(ctx context.Context, playerUUID string) ([]ShopOrder, error) {
	rows, err := s.db.Query(ctx, `
		SELECT id, material, item_name, qty, remaining, unit_price, price_mode,
		       escrow, status, created_at, closed_at
		FROM shop.orders
		WHERE requester_uuid = $1
		ORDER BY created_at DESC, id DESC
		LIMIT 200`, playerUUID)
	if err != nil {
		return nil, fmt.Errorf("player orders: %w", err)
	}
	defer rows.Close()
	out := make([]ShopOrder, 0)
	for rows.Next() {
		var o ShopOrder
		if err := rows.Scan(&o.ID, &o.Material, &o.ItemName, &o.Qty, &o.Remaining,
			&o.UnitPrice, &o.PriceMode, &o.Escrow, &o.Status, &o.CreatedAt,
			&o.ClosedAt); err != nil {
			return nil, fmt.Errorf("scan order: %w", err)
		}
		out = append(out, o)
	}
	return out, rows.Err()
}

/* ------------------------------------------------------------------ storage */

// StoragePage is the virtual chest tab.
type StoragePage struct {
	Version  int64         `json:"version"`
	LockedAt *time.Time    `json:"locked_at"`
	Slots    []StorageSlot `json:"slots"`
}

// StorageSlot is one live chest slot.
type StorageSlot struct {
	ID        string    `json:"id"`
	Slot      int       `json:"slot"`
	Material  string    `json:"material"`
	ItemName  string    `json:"item_name"`
	Qty       int       `json:"qty"`
	CreatedAt time.Time `json:"created_at"`
}

// Storage returns the player's virtual chest.
func (s *Service) Storage(ctx context.Context, p Player) (StoragePage, error) {
	page := StoragePage{Version: 1, Slots: []StorageSlot{}}
	err := s.db.QueryRow(ctx, `
		SELECT version, locked_at FROM storage.virtual_state WHERE player_uuid = $1`,
		p.UUID).Scan(&page.Version, &page.LockedAt)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return StoragePage{}, fmt.Errorf("storage state: %w", err)
	}
	rows, err := s.db.Query(ctx, `
		SELECT id, slot, material, item_name, qty, created_at
		FROM storage.virtual_slots
		WHERE player_uuid = $1 AND removed_at IS NULL
		ORDER BY slot ASC`, p.UUID)
	if err != nil {
		return StoragePage{}, fmt.Errorf("storage slots: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var slot StorageSlot
		if err := rows.Scan(&slot.ID, &slot.Slot, &slot.Material, &slot.ItemName,
			&slot.Qty, &slot.CreatedAt); err != nil {
			return StoragePage{}, fmt.Errorf("scan storage slot: %w", err)
		}
		page.Slots = append(page.Slots, slot)
	}
	if err := rows.Err(); err != nil {
		return StoragePage{}, fmt.Errorf("iterate storage slots: %w", err)
	}
	return page, nil
}

/* --------------------------------------------------------------------- pets */

// PetsPage is the pet catalog plus the player's purchase history.
type PetsPage struct {
	Catalog       []PetCatalogEntry `json:"catalog"`
	Purchases     []PetPurchase     `json:"purchases"`
	GameOwnedNote string            `json:"game_owned_note"`
}

// PetCatalogEntry is one configured species.
type PetCatalogEntry struct {
	ID                 string `json:"id"`
	DisplayName        string `json:"display_name"`
	Description        string `json:"description"`
	AbilityDescription string `json:"ability_description"`
	Price              int64  `json:"price"`
	Enabled            bool   `json:"enabled"`
	SortOrder          int    `json:"sort_order"`
}

// PetPurchase is one purchase record.
type PetPurchase struct {
	ID          string    `json:"id"`
	Species     string    `json:"species"`
	SpeciesName string    `json:"species_name"`
	Price       int64     `json:"price"`
	Status      string    `json:"status"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

const petsNote = "Os pets que você já recebeu ficam guardados no servidor e aparecem no jogo; as compras abaixo mostram o pedido e a confirmação de entrega."

// Pets returns the catalog and the player's purchases.
func (s *Service) Pets(ctx context.Context, p Player) (PetsPage, error) {
	page := PetsPage{Catalog: []PetCatalogEntry{}, Purchases: []PetPurchase{}, GameOwnedNote: petsNote}
	rows, err := s.db.Query(ctx, `
		SELECT id, display_name, description, ability_description, price, enabled, sort_order
		FROM pets.species ORDER BY sort_order, id`)
	if err != nil {
		return PetsPage{}, fmt.Errorf("pet catalog: %w", err)
	}
	for rows.Next() {
		var entry PetCatalogEntry
		if err := rows.Scan(&entry.ID, &entry.DisplayName, &entry.Description,
			&entry.AbilityDescription, &entry.Price, &entry.Enabled,
			&entry.SortOrder); err != nil {
			rows.Close()
			return PetsPage{}, fmt.Errorf("scan pet catalog: %w", err)
		}
		page.Catalog = append(page.Catalog, entry)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return PetsPage{}, fmt.Errorf("iterate pet catalog: %w", err)
	}
	rows.Close()

	rows, err = s.db.Query(ctx, `
		SELECT p.id, p.species, COALESCE(NULLIF(sp.display_name, ''), p.species),
		       p.price, p.status, p.created_at, p.updated_at
		FROM pets.purchases p
		LEFT JOIN pets.species sp ON sp.id = p.species
		WHERE p.player_uuid = $1
		ORDER BY p.created_at DESC, p.id DESC`, p.UUID)
	if err != nil {
		return PetsPage{}, fmt.Errorf("pet purchases: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var purchase PetPurchase
		if err := rows.Scan(&purchase.ID, &purchase.Species, &purchase.SpeciesName,
			&purchase.Price, &purchase.Status, &purchase.CreatedAt,
			&purchase.UpdatedAt); err != nil {
			return PetsPage{}, fmt.Errorf("scan pet purchase: %w", err)
		}
		page.Purchases = append(page.Purchases, purchase)
	}
	if err := rows.Err(); err != nil {
		return PetsPage{}, fmt.Errorf("iterate pet purchases: %w", err)
	}
	return page, nil
}

/* -------------------------------------------------------------------- guild */

// GuildPage lists the player's active guilds and pending invites.
type GuildPage struct {
	Guilds  []PlayerGuild `json:"guilds"`
	Invites []GuildInvite `json:"invites"`
}

// PlayerGuild is one full guild card.
type PlayerGuild struct {
	ID             string         `json:"id"`
	Name           string         `json:"name"`
	Tag            string         `json:"tag"`
	Color          string         `json:"color"`
	Role           string         `json:"role"`
	OwnerUUID      string         `json:"owner_uuid"`
	OwnerName      string         `json:"owner_name"`
	Active         bool           `json:"active"`
	CreatedAt      time.Time      `json:"created_at"`
	Members        []GuildMember  `json:"members"`
	RecentMessages []GuildMessage `json:"recent_messages"`
}

// GuildMember is one member row.
type GuildMember struct {
	UUID     string    `json:"uuid"`
	Name     string    `json:"name"`
	Role     string    `json:"role"`
	JoinedAt time.Time `json:"joined_at"`
}

// GuildMessage is one recent chat line.
type GuildMessage struct {
	ID         int64     `json:"id"`
	PlayerName string    `json:"player_name"`
	Body       string    `json:"body"`
	CreatedAt  time.Time `json:"created_at"`
}

// GuildInvite is a pending invitation for the player's name.
type GuildInvite struct {
	GuildID   string    `json:"guild_id"`
	GuildName string    `json:"guild_name"`
	Tag       string    `json:"tag"`
	InvitedBy string    `json:"invited_by"`
	CreatedAt time.Time `json:"created_at"`
}

// Guilds returns the player's guilds and invites.
func (s *Service) Guilds(ctx context.Context, p Player) (GuildPage, error) {
	page := GuildPage{Guilds: []PlayerGuild{}, Invites: []GuildInvite{}}
	rows, err := s.db.Query(ctx, `
		SELECT g.id, g.name, g.tag, g.color, m.role, g.owner_uuid, g.owner_name,
		       g.active, g.created_at
		FROM guild.registry g
		JOIN guild.members m ON m.guild_id = g.id
		WHERE m.player_uuid = $1 AND g.active
		ORDER BY lower(g.name), g.id`, p.UUID)
	if err != nil {
		return GuildPage{}, fmt.Errorf("player guilds: %w", err)
	}
	for rows.Next() {
		var g PlayerGuild
		if err := rows.Scan(&g.ID, &g.Name, &g.Tag, &g.Color, &g.Role,
			&g.OwnerUUID, &g.OwnerName, &g.Active, &g.CreatedAt); err != nil {
			rows.Close()
			return GuildPage{}, fmt.Errorf("scan player guild: %w", err)
		}
		g.Members = []GuildMember{}
		g.RecentMessages = []GuildMessage{}
		page.Guilds = append(page.Guilds, g)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return GuildPage{}, fmt.Errorf("iterate player guilds: %w", err)
	}
	rows.Close()

	for i := range page.Guilds {
		g := &page.Guilds[i]
		members, err := s.guildMembers(ctx, g.ID)
		if err != nil {
			return GuildPage{}, err
		}
		g.Members = members
		messages, err := s.guildRecentMessages(ctx, g.ID)
		if err != nil {
			return GuildPage{}, err
		}
		g.RecentMessages = messages
	}

	invites, err := s.guildInvites(ctx, p.Name)
	if err != nil {
		return GuildPage{}, err
	}
	page.Invites = invites
	return page, nil
}

func (s *Service) guildMembers(ctx context.Context, guildID string) ([]GuildMember, error) {
	rows, err := s.db.Query(ctx, `
		SELECT player_uuid, player_name, role, joined_at
		FROM guild.members
		WHERE guild_id = $1
		ORDER BY CASE role WHEN 'owner' THEN 0 WHEN 'co_leader' THEN 1 ELSE 2 END,
		         lower(player_name), player_uuid`, guildID)
	if err != nil {
		return nil, fmt.Errorf("guild members: %w", err)
	}
	defer rows.Close()
	out := make([]GuildMember, 0)
	for rows.Next() {
		var m GuildMember
		if err := rows.Scan(&m.UUID, &m.Name, &m.Role, &m.JoinedAt); err != nil {
			return nil, fmt.Errorf("scan guild member: %w", err)
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func (s *Service) guildRecentMessages(ctx context.Context, guildID string) ([]GuildMessage, error) {
	rows, err := s.db.Query(ctx, `
		SELECT id, player_name, body, created_at
		FROM guild.messages
		WHERE guild_id = $1
		ORDER BY id DESC
		LIMIT 20`, guildID)
	if err != nil {
		return nil, fmt.Errorf("guild messages: %w", err)
	}
	defer rows.Close()
	out := make([]GuildMessage, 0)
	for rows.Next() {
		var m GuildMessage
		if err := rows.Scan(&m.ID, &m.PlayerName, &m.Body, &m.CreatedAt); err != nil {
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

func (s *Service) guildInvites(ctx context.Context, playerName string) ([]GuildInvite, error) {
	rows, err := s.db.Query(ctx, `
		SELECT i.guild_id, g.name, g.tag, i.invited_by, i.created_at
		FROM guild.invites i
		JOIN guild.registry g ON g.id = i.guild_id
		WHERE g.active AND i.invitee = lower($1)
		ORDER BY i.created_at DESC, i.guild_id`, playerName)
	if err != nil {
		return nil, fmt.Errorf("guild invites: %w", err)
	}
	defer rows.Close()
	out := make([]GuildInvite, 0)
	for rows.Next() {
		var inv GuildInvite
		if err := rows.Scan(&inv.GuildID, &inv.GuildName, &inv.Tag,
			&inv.InvitedBy, &inv.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan guild invite: %w", err)
		}
		out = append(out, inv)
	}
	return out, rows.Err()
}

/* ------------------------------------------------------------------- hearts */

// HeartsPage is the heart collection tab.
type HeartsPage struct {
	Owned []HeartOwned `json:"owned"`
	Total int          `json:"total"`
}

// Hearts returns the player's owned hearts.
func (s *Service) Hearts(ctx context.Context, p Player) (HeartsPage, error) {
	owned, err := s.ownedHearts(ctx, p.UUID)
	if err != nil {
		return HeartsPage{}, err
	}
	return HeartsPage{Owned: owned, Total: len(owned)}, nil
}

/* -------------------------------------------------------------- professions */

// ProfessionsPage is the profession tab.
type ProfessionsPage struct {
	Players []ProfessionRow `json:"players"`
	Rank    int             `json:"rank"`
	Total   int             `json:"total"`
}

// Professions returns the player's profession row(s), rank and total tracked.
func (s *Service) Professions(ctx context.Context, p Player) (ProfessionsPage, error) {
	players, err := s.playerProfessions(ctx, p.UUID)
	if err != nil {
		return ProfessionsPage{}, err
	}
	rank, err := s.professionRank(ctx, p.UUID)
	if err != nil {
		return ProfessionsPage{}, err
	}
	var total int
	if err := s.db.QueryRow(ctx, `SELECT count(*) FROM professions.players`).Scan(&total); err != nil {
		return ProfessionsPage{}, fmt.Errorf("count professions: %w", err)
	}
	return ProfessionsPage{Players: players, Rank: rank, Total: total}, nil
}

/* -------------------------------------------------------------------- polls */

// PollsPage is the player poll list.
type PollsPage struct {
	Polls []PlayerPoll `json:"polls"`
}

// PlayerPoll is one poll with the viewer's vote and (conditionally) results.
type PlayerPoll struct {
	Slug        string       `json:"slug"`
	Title       string       `json:"title"`
	OwnerName   string       `json:"owner_name"`
	EndsAt      *time.Time   `json:"ends_at"`
	HideResults bool         `json:"hide_results"`
	Ended       bool         `json:"ended"`
	ShowResults bool         `json:"show_results"`
	MyVote      *string      `json:"my_vote"`
	Options     []PollOption `json:"options"`
	TotalVotes  int          `json:"total_votes"`
}

// PollOption is one option. Votes is null while suspense hides the total.
type PollOption struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	Votes *int   `json:"votes"`
}

// PollVoteResponse is the vote result.
type PollVoteResponse struct {
	OK   bool       `json:"ok"`
	Poll PlayerPoll `json:"poll"`
}

// Polls returns every poll with the viewer's vote.
func (s *Service) Polls(ctx context.Context, p Player) (PollsPage, error) {
	now := s.now().UTC()
	rows, err := s.db.Query(ctx, `
		SELECT slug FROM content.polls
		ORDER BY position ASC, slug ASC`)
	if err != nil {
		return PollsPage{}, fmt.Errorf("list polls: %w", err)
	}
	slugs := make([]string, 0)
	for rows.Next() {
		var slug string
		if err := rows.Scan(&slug); err != nil {
			rows.Close()
			return PollsPage{}, fmt.Errorf("scan poll slug: %w", err)
		}
		slugs = append(slugs, slug)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return PollsPage{}, fmt.Errorf("iterate poll slugs: %w", err)
	}
	rows.Close()

	polls := make([]PlayerPoll, 0, len(slugs))
	for _, slug := range slugs {
		poll, err := s.playerPoll(ctx, slug, p.UUID, now)
		if err != nil {
			return PollsPage{}, err
		}
		polls = append(polls, poll)
	}
	return PollsPage{Polls: polls}, nil
}

func (s *Service) playerPoll(ctx context.Context, slug, voterUUID string, now time.Time) (PlayerPoll, error) {
	var poll PlayerPoll
	var endsAt *time.Time
	var hide bool
	err := s.db.QueryRow(ctx, `
		SELECT slug, title, owner_name, ends_at, hide_results
		FROM content.polls WHERE slug = $1`, slug).Scan(
		&poll.Slug, &poll.Title, &poll.OwnerName, &endsAt, &hide)
	if errors.Is(err, pgx.ErrNoRows) {
		return PlayerPoll{}, ErrNotFound
	}
	if err != nil {
		return PlayerPoll{}, fmt.Errorf("read poll %q: %w", slug, err)
	}
	poll.EndsAt = endsAt
	poll.HideResults = hide
	poll.Ended = endsAt != nil && !now.Before(*endsAt)
	poll.ShowResults = !hide || poll.Ended
	poll.Options = []PollOption{}
	poll.MyVote = nil

	type optionRow struct {
		id       string
		label    string
		position int
		votes    int
	}
	optRows, err := s.db.Query(ctx, `
		SELECT o.id, o.label, o.position, count(v.voter_uuid)::int
		FROM content.poll_options o
		LEFT JOIN content.poll_votes v ON v.option_id = o.id
		WHERE o.poll_slug = $1
		GROUP BY o.id, o.label, o.position`, slug)
	if err != nil {
		return PlayerPoll{}, fmt.Errorf("poll options: %w", err)
	}
	options := make([]optionRow, 0)
	for optRows.Next() {
		var o optionRow
		if err := optRows.Scan(&o.id, &o.label, &o.position, &o.votes); err != nil {
			optRows.Close()
			return PlayerPoll{}, fmt.Errorf("scan poll option: %w", err)
		}
		options = append(options, o)
	}
	if err := optRows.Err(); err != nil {
		optRows.Close()
		return PlayerPoll{}, fmt.Errorf("iterate poll options: %w", err)
	}
	optRows.Close()

	// Results visible: sort most voted first, stable by insertion position.
	// Suspense: keep insertion order so the ordering itself does not leak.
	if poll.ShowResults {
		sort.SliceStable(options, func(i, j int) bool {
			if options[i].votes != options[j].votes {
				return options[i].votes > options[j].votes
			}
			if options[i].position != options[j].position {
				return options[i].position < options[j].position
			}
			return options[i].id < options[j].id
		})
	} else {
		sort.SliceStable(options, func(i, j int) bool {
			if options[i].position != options[j].position {
				return options[i].position < options[j].position
			}
			return options[i].id < options[j].id
		})
	}

	total := 0
	for _, o := range options {
		total += o.votes
		opt := PollOption{ID: o.id, Label: o.label}
		if poll.ShowResults {
			v := o.votes
			opt.Votes = &v
		}
		poll.Options = append(poll.Options, opt)
	}
	if poll.ShowResults {
		poll.TotalVotes = total
	} else {
		poll.TotalVotes = 0
	}

	var myVote string
	err = s.db.QueryRow(ctx, `
		SELECT option_id FROM content.poll_votes
		WHERE poll_slug = $1 AND voter_uuid = $2`, slug, voterUUID).Scan(&myVote)
	if err == nil && myVote != "" {
		poll.MyVote = &myVote
	} else if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return PlayerPoll{}, fmt.Errorf("poll vote of viewer: %w", err)
	}
	return poll, nil
}

// VotePoll records (or changes) the player's vote and returns the fresh poll.
func (s *Service) VotePoll(ctx context.Context, p Player, slug, optionID string) (PlayerPoll, error) {
	slug = strings.TrimSpace(slug)
	optionID = strings.TrimSpace(optionID)
	if slug == "" || optionID == "" {
		return PlayerPoll{}, invalid("opção é obrigatória")
	}
	now := s.now().UTC()
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return PlayerPoll{}, fmt.Errorf("begin poll vote: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var endsAt *time.Time
	err = tx.QueryRow(ctx, `
		SELECT ends_at FROM content.polls WHERE slug = $1 FOR SHARE`, slug).Scan(&endsAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return PlayerPoll{}, ErrNotFound
	}
	if err != nil {
		return PlayerPoll{}, fmt.Errorf("read poll for vote: %w", err)
	}
	if endsAt != nil && !now.Before(*endsAt) {
		return PlayerPoll{}, ErrConflict
	}
	var validOption string
	err = tx.QueryRow(ctx, `
		SELECT id FROM content.poll_options WHERE id = $1 AND poll_slug = $2`,
		optionID, slug).Scan(&validOption)
	if errors.Is(err, pgx.ErrNoRows) {
		return PlayerPoll{}, invalid("opção inválida para esta enquete")
	}
	if err != nil {
		return PlayerPoll{}, fmt.Errorf("validate poll option: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO content.poll_votes (poll_slug, voter_uuid, voter_name, option_id)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (poll_slug, voter_uuid) DO UPDATE
		SET option_id = EXCLUDED.option_id,
		    voter_name = EXCLUDED.voter_name,
		    updated_at = now()`,
		slug, p.UUID, p.Name, optionID); err != nil {
		return PlayerPoll{}, fmt.Errorf("record poll vote: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return PlayerPoll{}, fmt.Errorf("commit poll vote: %w", err)
	}
	return s.playerPoll(ctx, slug, p.UUID, now)
}

/* -------------------------------------------------------------------- inbox */

// Inbox returns the inbox snapshot without moving the watermark.
func (s *Service) Inbox(ctx context.Context, p Player) (inbox.Snapshot, error) {
	snap, err := s.inbox.Feed(ctx, p.UUID)
	if err != nil {
		return inbox.Snapshot{}, fmt.Errorf("portal inbox: %w", err)
	}
	if snap.Events == nil {
		snap.Events = []inbox.Event{}
	}
	return snap, nil
}

// InboxRead moves the inbox watermark to now.
func (s *Service) InboxRead(ctx context.Context, p Player) error {
	if err := s.inboxRepo.MarkRead(ctx, p.UUID, s.now().UTC()); err != nil {
		return fmt.Errorf("portal inbox read: %w", err)
	}
	return nil
}

/* --------------------------------------------------------------- dimensions */

// DimensionsPage is the read-only dimension pass tab.
type DimensionsPage struct {
	Config   DimensionsConfigView  `json:"config"`
	Sessions []DimensionSessionRow `json:"sessions"`
}

// DimensionsConfigView is the resolved price/duration pair.
type DimensionsConfigView struct {
	Nether DimensionOffering `json:"nether"`
	End    DimensionOffering `json:"end"`
}

// DimensionSessionRow is one pass session history row.
type DimensionSessionRow struct {
	ID              string    `json:"id"`
	Dimension       string    `json:"dimension"`
	Price           int64     `json:"price"`
	DurationSeconds int       `json:"duration_seconds"`
	PurchasedAt     time.Time `json:"purchased_at"`
	ExpiresAt       time.Time `json:"expires_at"`
	Status          string    `json:"status"`
	EndReason       string    `json:"end_reason"`
}

// Dimensions returns resolved config and the player's latest sessions.
func (s *Service) Dimensions(ctx context.Context, p Player) (DimensionsPage, error) {
	cfg, err := s.dimsRepo.Config(ctx)
	if err != nil {
		return DimensionsPage{}, fmt.Errorf("dimension config: %w", err)
	}
	rows, err := s.db.Query(ctx, `
		SELECT id::text, dimension, price, duration_seconds, purchased_at,
		       expires_at, status, end_reason
		FROM content.dimension_sessions
		WHERE player_uuid = $1
		ORDER BY CASE WHEN status = 'active' THEN 0 ELSE 1 END, purchased_at DESC
		LIMIT 20`, p.UUID)
	if err != nil {
		return DimensionsPage{}, fmt.Errorf("dimension sessions: %w", err)
	}
	defer rows.Close()
	sessions := make([]DimensionSessionRow, 0)
	for rows.Next() {
		var row DimensionSessionRow
		if err := rows.Scan(&row.ID, &row.Dimension, &row.Price,
			&row.DurationSeconds, &row.PurchasedAt, &row.ExpiresAt,
			&row.Status, &row.EndReason); err != nil {
			return DimensionsPage{}, fmt.Errorf("scan dimension session: %w", err)
		}
		sessions = append(sessions, row)
	}
	if err := rows.Err(); err != nil {
		return DimensionsPage{}, fmt.Errorf("iterate dimension sessions: %w", err)
	}
	return DimensionsPage{
		Config: DimensionsConfigView{
			Nether: DimensionOffering{
				Price:           cfg.Prices[dimensions.DimNether],
				DurationSeconds: cfg.Durations[dimensions.DimNether],
			},
			End: DimensionOffering{
				Price:           cfg.Prices[dimensions.DimEnd],
				DurationSeconds: cfg.Durations[dimensions.DimEnd],
			},
		},
		Sessions: sessions,
	}, nil
}
