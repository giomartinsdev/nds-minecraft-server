package portal

import (
	"context"
	"fmt"
	"time"
)

// Overview is the public landing payload: real server numbers, curated
// features and the latest public content.
type Overview struct {
	Server    ServerInfo     `json:"server"`
	Metrics   Metrics        `json:"metrics"`
	Features  []Feature      `json:"features"`
	Rankings  Rankings       `json:"rankings"`
	Changelog []ChangeEntry  `json:"changelog"`
	Notices   []PublicNotice `json:"notices"`
}

// ServerInfo is the join block of the landing page.
type ServerInfo struct {
	Name           string `json:"name"`
	Tagline        string `json:"tagline"`
	Description    string `json:"description"`
	JavaAddress    string `json:"java_address"`
	BedrockAddress string `json:"bedrock_address"`
	Version        string `json:"version"`
	PublicURL      string `json:"public_url"`
}

// Metrics is the public strip of live counts.
type Metrics struct {
	Players         int64 `json:"players"`
	ActivePlayers7d int64 `json:"active_players_7d"`
	WalletsTotal    int64 `json:"wallets_total"`
	Listings        int64 `json:"listings"`
	Sales           int64 `json:"sales"`
	SalesVolume     int64 `json:"sales_volume"`
	Guilds          int64 `json:"guilds"`
	Polls           int64 `json:"polls"`
	OpenPolls       int64 `json:"open_polls"`
	Hearts          int64 `json:"hearts"`
	Professions     int64 `json:"professions"`
	Pets            int64 `json:"pets"`
	Changelog       int64 `json:"changelog"`
}

// Feature is one curated card on the landing page.
type Feature struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Tag         string `json:"tag"`
}

// Rankings holds the four public top-10 boards.
type Rankings struct {
	Wallets  []RankEntry `json:"wallets"`
	Playtime []RankEntry `json:"playtime"`
	Mobs     []RankEntry `json:"mobs"`
	Blocks   []RankEntry `json:"blocks"`
}

// RankEntry is one leaderboard row.
type RankEntry struct {
	Rank  int    `json:"rank"`
	UUID  string `json:"uuid"`
	Name  string `json:"name"`
	Value int64  `json:"value"`
}

// ChangeEntry is one public changelog row.
type ChangeEntry struct {
	ID         int64     `json:"id"`
	Title      string    `json:"title"`
	Body       string    `json:"body"`
	AuthorName string    `json:"author_name"`
	CreatedAt  time.Time `json:"created_at"`
}

// PublicNotice is one global notice row on the landing page.
type PublicNotice struct {
	ID         int64     `json:"id"`
	Text       string    `json:"text"`
	AuthorName string    `json:"author_name"`
	CreatedAt  time.Time `json:"created_at"`
}

// Overview builds the public landing payload from the database.
func (s *Service) Overview(ctx context.Context) (Overview, error) {
	metrics, err := s.publicMetrics(ctx)
	if err != nil {
		return Overview{}, err
	}
	walletRank, err := s.rankWallets(ctx, 10)
	if err != nil {
		return Overview{}, err
	}
	playtime, err := s.rankStat(ctx, "play_seconds", 10)
	if err != nil {
		return Overview{}, err
	}
	mobs, err := s.rankStat(ctx, "mobs_killed", 10)
	if err != nil {
		return Overview{}, err
	}
	blocks, err := s.rankStat(ctx, "blocks_mined", 10)
	if err != nil {
		return Overview{}, err
	}
	changelog, err := s.publicChangelog(ctx, 5)
	if err != nil {
		return Overview{}, err
	}
	notices, err := s.publicNotices(ctx, 5)
	if err != nil {
		return Overview{}, err
	}

	return Overview{
		Server: ServerInfo{
			Name:           s.cfg.ServerName,
			Tagline:        "Sobreviva, construa e escreva sua própria história.",
			Description:    "Nascer do Sol é um servidor de Minecraft com economia entre jogadores, profissões, corações colecionáveis, guildas, pets e dimensões pagas com NDSCoins.",
			JavaAddress:    s.cfg.JavaAddress,
			BedrockAddress: s.cfg.BedrockAddress,
			Version:        "26.x",
			PublicURL:      s.cfg.PublicURL,
		},
		Metrics:  metrics,
		Features: curatedFeatures(),
		Rankings: Rankings{
			Wallets:  walletRank,
			Playtime: playtime,
			Mobs:     mobs,
			Blocks:   blocks,
		},
		Changelog: changelog,
		Notices:   notices,
	}, nil
}

func curatedFeatures() []Feature {
	return []Feature{
		{
			ID: "shop", Title: "Loja entre jogadores", Tag: "Economia",
			Description: "Anuncie itens e corações, compre direto da vitrine ou publique ordens de compra com escrow.",
		},
		{
			ID: "wallet", Title: "Carteira NDSCoins", Tag: "Moeda",
			Description: "Cada jogador tem sua carteira com extrato completo, Pix entre amigos, recompensas diárias e missões.",
		},
		{
			ID: "storage", Title: "Baú virtual e backpack", Tag: "Itens",
			Description: "Guarde até 36 slots de itens na nuvem, seguros mesmo se você perder tudo em uma aventura.",
		},
		{
			ID: "pets", Title: "Pets especiais", Tag: "Companhia",
			Description: "Adquira pets com habilidades próprias e leve seu companheiro para todas as explorações.",
		},
		{
			ID: "hearts", Title: "Corações colecionáveis", Tag: "Progressão",
			Description: "Conquiste, troque e evolua corações únicos que dão habilidades especiais ao seu personagem.",
		},
		{
			ID: "professions", Title: "Profissões", Tag: "Progressão",
			Description: "Suba de nível em profissões como minerador, agricultor e explorador para desbloquear bônus.",
		},
		{
			ID: "guilds", Title: "Guildas", Tag: "Comunidade",
			Description: "Fundar ou entrar em uma guilda com tag própria, chat interno, convites e ranking de membros.",
		},
		{
			ID: "dimensions", Title: "Dimensões pagas", Tag: "Aventura",
			Description: "Compre passes por tempo para explorar o Nether e o The End com sua guilda, direto pelo Guardião.",
		},
		{
			ID: "polls", Title: "Enquetes da comunidade", Tag: "Comunidade",
			Description: "Vote nas decisões do servidor com modo suspense e acompanhe os resultados quando a enquete encerra.",
		},
		{
			ID: "rankings", Title: "Rankings e estatísticas", Tag: "Competição",
			Description: "Dispute o topo em tempo jogado, mobs mortos, blocos minerados e riqueza na carteira.",
		},
	}
}

func (s *Service) publicMetrics(ctx context.Context) (Metrics, error) {
	var m Metrics
	err := s.db.QueryRow(ctx, `
		SELECT
			(SELECT count(*) FROM (
				SELECT player_uuid AS uuid FROM coins.wallets
				UNION
				SELECT player_uuid FROM content.player_stats
				UNION
				SELECT uuid::text FROM professions.players
			) p WHERE uuid <> ''),
			(SELECT count(DISTINCT uuid) FROM (
				SELECT player_uuid AS uuid, updated_at FROM coins.wallets
				UNION ALL
				SELECT player_uuid, updated_at FROM content.player_stats
				UNION ALL
				SELECT uuid::text, updated_at FROM professions.players
			) a WHERE uuid <> '' AND updated_at >= now() - interval '7 days'),
			(SELECT count(*) FROM coins.wallets),
			(SELECT count(*) FROM shop.listings WHERE removed_at IS NULL),
			(SELECT count(*) FROM shop.sales),
			COALESCE((SELECT sum(total) FROM shop.sales), 0)::bigint,
			(SELECT count(*) FROM guild.registry WHERE active),
			(SELECT count(*) FROM content.polls),
			(SELECT count(*) FROM content.polls WHERE ends_at IS NULL OR ends_at > now()),
			(SELECT count(*) FROM hearts.owners),
			(SELECT count(*) FROM professions.players),
			(SELECT count(*) FROM pets.purchases),
			(SELECT count(*) FROM content.changelog)`).Scan(
		&m.Players, &m.ActivePlayers7d, &m.WalletsTotal, &m.Listings,
		&m.Sales, &m.SalesVolume, &m.Guilds, &m.Polls, &m.OpenPolls,
		&m.Hearts, &m.Professions, &m.Pets, &m.Changelog)
	if err != nil {
		return Metrics{}, fmt.Errorf("public metrics: %w", err)
	}
	return m, nil
}

func (s *Service) rankWallets(ctx context.Context, limit int) ([]RankEntry, error) {
	rows, err := s.db.Query(ctx, `
		SELECT player_uuid, player_name, balance
		FROM coins.wallets
		ORDER BY balance DESC, lower(player_name) ASC, player_uuid ASC
		LIMIT $1`, limit)
	if err != nil {
		return nil, fmt.Errorf("rank wallets: %w", err)
	}
	defer rows.Close()
	out := make([]RankEntry, 0, limit)
	for rows.Next() {
		var e RankEntry
		if err := rows.Scan(&e.UUID, &e.Name, &e.Value); err != nil {
			return nil, fmt.Errorf("scan wallet rank: %w", err)
		}
		e.Rank = len(out) + 1
		out = append(out, e)
	}
	return out, rows.Err()
}

// axisColumns is the whitelist of stat columns the portal ranks by. The column
// name never comes from a request.
var axisColumns = map[string]string{
	"play_seconds": "play_seconds",
	"mobs_killed":  "mobs_killed",
	"blocks_mined": "blocks_mined",
}

func (s *Service) rankStat(ctx context.Context, column string, limit int) ([]RankEntry, error) {
	safe, ok := axisColumns[column]
	if !ok {
		return nil, fmt.Errorf("unknown rank axis %q", column)
	}
	rows, err := s.db.Query(ctx, fmt.Sprintf(`
		SELECT player_uuid, player_name, %s
		FROM content.player_stats
		ORDER BY %s DESC, lower(player_name) ASC, player_uuid ASC
		LIMIT $1`, safe, safe), limit)
	if err != nil {
		return nil, fmt.Errorf("rank %s: %w", column, err)
	}
	defer rows.Close()
	out := make([]RankEntry, 0, limit)
	for rows.Next() {
		var e RankEntry
		if err := rows.Scan(&e.UUID, &e.Name, &e.Value); err != nil {
			return nil, fmt.Errorf("scan stat rank: %w", err)
		}
		e.Rank = len(out) + 1
		out = append(out, e)
	}
	return out, rows.Err()
}

func (s *Service) publicChangelog(ctx context.Context, limit int) ([]ChangeEntry, error) {
	rows, err := s.db.Query(ctx, `
		SELECT id, title, body, author_name, created_at
		FROM content.changelog
		ORDER BY created_at DESC, id DESC
		LIMIT $1`, limit)
	if err != nil {
		return nil, fmt.Errorf("public changelog: %w", err)
	}
	defer rows.Close()
	out := make([]ChangeEntry, 0, limit)
	for rows.Next() {
		var e ChangeEntry
		if err := rows.Scan(&e.ID, &e.Title, &e.Body, &e.AuthorName, &e.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan public changelog: %w", err)
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

func (s *Service) publicNotices(ctx context.Context, limit int) ([]PublicNotice, error) {
	rows, err := s.db.Query(ctx, `
		SELECT id, text, author_name, created_at
		FROM content.notices
		WHERE target_uuid IS NULL OR target_uuid = ''
		ORDER BY created_at DESC, id DESC
		LIMIT $1`, limit)
	if err != nil {
		return nil, fmt.Errorf("public notices: %w", err)
	}
	defer rows.Close()
	out := make([]PublicNotice, 0, limit)
	for rows.Next() {
		var n PublicNotice
		if err := rows.Scan(&n.ID, &n.Text, &n.AuthorName, &n.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan public notice: %w", err)
		}
		out = append(out, n)
	}
	return out, rows.Err()
}
