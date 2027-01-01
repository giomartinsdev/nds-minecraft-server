// Package dimensions owns the business rules of the paid Nether/The End passes:
// prices, duration, messages, configured spawn points, sessions and the wallet
// debit. The Java plugin is only the execution layer (NPC, GUI, portal events,
// timer, scoreboard, teleports).
package dimensions

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/shared/ui"
)

// Prefix is the namespace in `ops.server_settings`. Only this domain reads/writes
// `ndsdimensions.*`; the API is the bridge because production runs outside the
// cluster and cannot reach Postgres directly.
const Prefix = "ndsdimensions."

// Dimensions handled by the pass system.
const (
	DimNether = "nether"
	DimEnd    = "end"
)

// Spawn is one configured teleport point. World empty means "not set in the
// database"; the plugin then keeps its local config.yml fallback.
type Spawn struct {
	World string  `json:"world"`
	X     float64 `json:"x"`
	Y     float64 `json:"y"`
	Z     float64 `json:"z"`
	Yaw   float32 `json:"yaw"`
	Pitch float32 `json:"pitch"`
}

// Config is the complete resolved configuration delivered to the plugin.
type Config struct {
	Prices    map[string]int64  `json:"prices"`
	Durations map[string]int    `json:"durations"`
	GuiTitle  string            `json:"gui_title"`
	Messages  map[string]string `json:"messages"`
	Spawns    map[string]Spawn  `json:"spawns"`
}

// Session is one purchased pass.
type Session struct {
	ID              string    `json:"session_id"`
	PlayerUUID      string    `json:"-"`
	PlayerName      string    `json:"-"`
	Dimension       string    `json:"dimension"`
	Price           int64     `json:"price"`
	DurationSeconds int       `json:"duration_seconds"`
	PurchasedAt     time.Time `json:"-"`
	ExpiresAt       time.Time `json:"expires_at"`
}

// PurchaseResult is what the plugin gets after a successful debit + session
// creation. ExpiresAtMillis saves the Java side from parsing timestamps.
type PurchaseResult struct {
	SessionID       string `json:"session_id"`
	Dimension       string `json:"dimension"`
	Price           int64  `json:"price"`
	DurationSeconds int    `json:"duration_seconds"`
	ExpiresAtMillis int64  `json:"expires_at_ms"`
	Balance         int64  `json:"balance"`
}

var (
	// ErrInsufficientFunds is a business refusal: the player clicked, the API
	// answers ok:false with the current balance.
	ErrInsufficientFunds = errors.New("dimensions: saldo insuficiente")
	// ErrActiveSession prevents a second charge while a pass is still active.
	ErrActiveSession = errors.New("dimensions: ingresso ativo")
	// ErrUnknownDimension is an invalid dimension key.
	ErrUnknownDimension = errors.New("dimensions: dimensão desconhecida")
)

// defaultMessages are the production texts. A stored row overrides one key at
// a time; the plugin config.yml is the offline fallback.
var defaultMessages = map[string]string{
	"no_access":          "&cO acesso ao %dimension% é exclusivo pelo Guardião das Dimensões no spawn.",
	"purchase_success":   "&aVocê comprou o ingresso para o %dimension%! Aproveite por %duration%.",
	"enter_warning":      "&c&lATENÇÃO: &cse você morrer no %dimension%, todos os seus itens e XP serão apagados para sempre. Não haverá baú de morte para recuperar.",
	"insufficient_funds": "&cSaldo insuficiente. Você precisa de %price% NDSCoins.",
	"already_active":     "&eVocê já tem um ingresso ativo para o %dimension%.",
	"api_error":          "&cNão consegui falar com a API agora. Tente de novo.",
	"unavailable":        "&cO %dimension% está indisponível no momento. Tente novamente mais tarde.",
	"warning_5m":         "&eAtenção: faltam 5 minutos para o seu ingresso expirar.",
	"warning_1m":         "&eAtenção: falta 1 minuto para o seu ingresso expirar.",
	"warning_10s":        "&cAtenção: faltam 10 segundos para o seu ingresso expirar.",
	"timeout":            "&cSeu ingresso expirou. Você foi levado ao spawn.",
	"death":              "&cVocê morreu no %dimension%. Todos os seus itens e XP foram perdidos e seu ingresso foi encerrado.",
	"quit":               "&eVocê saiu do servidor. Seu ingresso foi encerrado.",
	"kick":               "&cSeu ingresso foi encerrado por um administrador.",
	"travel_enter":       "&6%player% viajou para o %dimension%!",
	"travel_return":      "&6%player% retornou ao spawn.",
	"nether_name":        "Nether",
	"end_name":           "The End",
	"main_name":          "Spawn",
	"button_nether":      "&cIngresso para o Nether",
	"button_end":         "&5Ingresso para o The End",
	"gui_price_line":     "&7Preço: &6%price% NDSCoins",
	"gui_duration_line":  "&7Duração: &f%duration%",
	"gui_death_warning":  "&cMorrer no %dimension% apaga todos os itens e XP para sempre (sem baú de morte).",
	"gui_status_active":  "&aAcesso ativo: %time% restantes",
	"gui_status_none":    "&7Sem acesso ativo",
}

// DefaultConfig is the production baseline: 9999 NDSCoins per pass, 30-minute
// duration, zeroed spawn coordinates until an admin sets them.
func DefaultConfig() Config {
	return Config{
		Prices: map[string]int64{
			DimNether: 9999,
			DimEnd:    9999,
		},
		Durations: map[string]int{
			DimNether: 30 * 60,
			DimEnd:    30 * 60,
		},
		GuiTitle: "&8Guardião das Dimensões",
		Messages: cloneMessages(defaultMessages),
		Spawns: map[string]Spawn{
			"main":    {},
			DimNether: {},
			DimEnd:    {},
		},
	}
}

func cloneMessages(in map[string]string) map[string]string {
	out := make(map[string]string, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

// Repo is the Postgres side of dimension config and sessions.
type Repo struct {
	db *pgxpool.Pool
}

// NewRepo wires the pool.
func NewRepo(db *pgxpool.Pool) *Repo { return &Repo{db: db} }

// Config reads the stored overrides and resolves missing/invalid rows to
// defaults. A fresh database and a tuned one go through the same path.
func (r *Repo) Config(ctx context.Context) (Config, error) {
	cfg := DefaultConfig()
	rows, err := r.db.Query(ctx,
		`SELECT key, value FROM ops.server_settings WHERE key LIKE $1`, Prefix+"%")
	if err != nil {
		return Config{}, fmt.Errorf("read dimension settings: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var key, value string
		if err := rows.Scan(&key, &value); err != nil {
			return Config{}, fmt.Errorf("scan dimension setting: %w", err)
		}
		applySetting(&cfg, strings.TrimPrefix(key, Prefix), strings.TrimSpace(value))
	}
	if err := rows.Err(); err != nil {
		return Config{}, fmt.Errorf("iterate dimension settings: %w", err)
	}
	return cfg, nil
}

func applySetting(cfg *Config, key, value string) {
	value = strings.TrimSpace(value)
	switch {
	case key == "price.nether":
		if n, ok := parseInt64(value, minPrice, maxPrice); ok {
			cfg.Prices[DimNether] = n
		}
	case key == "price.end":
		if n, ok := parseInt64(value, minPrice, maxPrice); ok {
			cfg.Prices[DimEnd] = n
		}
	case key == "duration-seconds.nether":
		if n, ok := parseInt64(value, minDuration, maxDuration); ok {
			cfg.Durations[DimNether] = int(n)
		}
	case key == "duration-seconds.end":
		if n, ok := parseInt64(value, minDuration, maxDuration); ok {
			cfg.Durations[DimEnd] = int(n)
		}
	case key == "gui.title":
		if value != "" {
			cfg.GuiTitle = value
		}
	case strings.HasPrefix(key, "messages."):
		name := strings.TrimPrefix(key, "messages.")
		if _, known := cfg.Messages[name]; known && value != "" {
			cfg.Messages[name] = value
		}
	case strings.HasPrefix(key, "spawn."):
		applySpawn(&cfg.Spawns, strings.TrimPrefix(key, "spawn."), value)
	}
}

func applySpawn(spawns *map[string]Spawn, rest, value string) {
	parts := strings.SplitN(rest, ".", 2)
	if len(parts) != 2 {
		return
	}
	dim, field := parts[0], parts[1]
	if dim != "main" && dim != DimNether && dim != DimEnd {
		return
	}
	spawn, ok := (*spawns)[dim]
	if !ok {
		return
	}
	switch field {
	case "world":
		spawn.World = value
	case "x":
		if f, ok := parseFloat(value); ok {
			spawn.X = f
		}
	case "y":
		if f, ok := parseFloat(value); ok {
			spawn.Y = f
		}
	case "z":
		if f, ok := parseFloat(value); ok {
			spawn.Z = f
		}
	case "yaw":
		if f, ok := parseFloat(value); ok {
			spawn.Yaw = float32(f)
		}
	case "pitch":
		if f, ok := parseFloat(value); ok {
			spawn.Pitch = float32(f)
		}
	default:
		return
	}
	(*spawns)[dim] = spawn
}

func parseInt64(raw string, min, max int64) (int64, bool) {
	n, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
	if err != nil || n < min || n > max {
		return 0, false
	}
	return n, true
}

func parseFloat(raw string) (float64, bool) {
	f, err := strconv.ParseFloat(strings.TrimSpace(strings.ReplaceAll(raw, ",", ".")), 64)
	if err != nil || f != f {
		return 0, false
	}
	return f, true
}

func formatFloat(f float64) string {
	return strconv.FormatFloat(f, 'f', -1, 64)
}

// SetSpawn stores one spawn point atomically. The plugin calls this from
// `/ndsa dimensoes setspawn`, and the next config/reload reads it back.
func (r *Repo) SetSpawn(ctx context.Context, dim string, spawn Spawn) error {
	if dim != "main" && dim != DimNether && dim != DimEnd {
		return ErrUnknownDimension
	}
	if strings.TrimSpace(spawn.World) == "" {
		return fmt.Errorf("mundo do spawn é obrigatório")
	}
	values := map[string]string{
		"world": spawn.World,
		"x":     formatFloat(spawn.X),
		"y":     formatFloat(spawn.Y),
		"z":     formatFloat(spawn.Z),
		"yaw":   formatFloat(float64(spawn.Yaw)),
		"pitch": formatFloat(float64(spawn.Pitch)),
	}
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin set dimension spawn: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	for field, value := range values {
		if _, err := tx.Exec(ctx, `
			INSERT INTO ops.server_settings (key, value)
			VALUES ($1, $2)
			ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value,
			                              updated_at = now()`,
			Prefix+"spawn."+dim+"."+field, value); err != nil {
			return fmt.Errorf("write dimension spawn: %w", err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit set dimension spawn: %w", err)
	}
	return nil
}

// Purchase debits the configured price and creates an active session in one
// transaction. The partial unique index on active sessions is the lock against
// double-click: a second purchase rolls back before touching the wallet.
func (r *Repo) Purchase(ctx context.Context, player ui.Player, dim string) (PurchaseResult, error) {
	if dim != DimNether && dim != DimEnd {
		return PurchaseResult{}, ErrUnknownDimension
	}
	cfg, err := r.Config(ctx)
	if err != nil {
		return PurchaseResult{}, err
	}
	price := cfg.Prices[dim]
	durationSeconds := cfg.Durations[dim]
	if durationSeconds <= 0 {
		return PurchaseResult{}, fmt.Errorf("duração inválida para %s", dim)
	}

	tx, err := r.db.Begin(ctx)
	if err != nil {
		return PurchaseResult{}, fmt.Errorf("begin dimension purchase: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// A session whose clock already ended must not block a new purchase even if
	// the plugin never got to report the timeout.
	if _, err := tx.Exec(ctx, `
		UPDATE content.dimension_sessions
		SET status = 'ended', ended_at = now(), end_reason = 'expired'
		WHERE player_uuid = $1 AND status = 'active' AND expires_at <= now()`,
		player.UUID); err != nil {
		return PurchaseResult{}, fmt.Errorf("expire old dimension session: %w", err)
	}

	var activeID string
	err = tx.QueryRow(ctx, `
		SELECT id::text FROM content.dimension_sessions
		WHERE player_uuid = $1 AND status = 'active'
		FOR UPDATE`, player.UUID).Scan(&activeID)
	if err == nil {
		balance, _ := balanceIn(ctx, tx, player.UUID)
		return PurchaseResult{Balance: balance}, ErrActiveSession
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return PurchaseResult{}, fmt.Errorf("check active dimension session: %w", err)
	}

	if price < 0 {
		return PurchaseResult{}, fmt.Errorf("preço inválido")
	}
	if price > 0 {
		tag, err := tx.Exec(ctx, `
			UPDATE coins.wallets
			SET balance = balance - $2,
			    player_name = $3,
			    updated_at = now()
			WHERE player_uuid = $1 AND balance >= $2`,
			player.UUID, price, player.Name)
		if err != nil {
			return PurchaseResult{}, fmt.Errorf("debit dimension purchase: %w", err)
		}
		if tag.RowsAffected() == 0 {
			balance, _ := balanceIn(ctx, tx, player.UUID)
			return PurchaseResult{Balance: balance}, ErrInsufficientFunds
		}
	} else {
		// Price zero still needs a wallet row so the plugin has a balance to
		// display and the audit trail has the owner name.
		if _, err := tx.Exec(ctx, `
			INSERT INTO coins.wallets (player_uuid, player_name, balance)
			VALUES ($1, $2, 0)
			ON CONFLICT (player_uuid) DO UPDATE
			SET player_name = EXCLUDED.player_name, updated_at = now()`,
			player.UUID, player.Name); err != nil {
			return PurchaseResult{}, fmt.Errorf("prepare zero-price wallet: %w", err)
		}
	}

	balance, err := balanceIn(ctx, tx, player.UUID)
	if err != nil {
		return PurchaseResult{}, err
	}

	expiresAt := time.Now().Add(time.Duration(durationSeconds) * time.Second)
	sessionID := newSessionID()
	if _, err := tx.Exec(ctx, `
		INSERT INTO content.dimension_sessions
			(id, player_uuid, player_name, dimension, price, duration_seconds,
			 purchased_at, expires_at, status)
		VALUES ($1, $2, $3, $4, $5, $6, now(), $7, 'active')`,
		sessionID, player.UUID, player.Name, dim, price, durationSeconds, expiresAt); err != nil {
		// Two purchases for the same player can both pass the SELECT above
		// when the first row is not visible yet. The partial unique index is
		// the real lock; the loser gets the same business answer as a double
		// click, and the deferred rollback returns its debit untouched.
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" &&
			pgErr.ConstraintName == "dimension_sessions_one_active" {
			return PurchaseResult{}, ErrActiveSession
		}
		return PurchaseResult{}, fmt.Errorf("create dimension session: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return PurchaseResult{}, fmt.Errorf("commit dimension purchase: %w", err)
	}
	return PurchaseResult{
		SessionID:       sessionID,
		Dimension:       dim,
		Price:           price,
		DurationSeconds: durationSeconds,
		ExpiresAtMillis: expiresAt.UnixMilli(),
		Balance:         balance,
	}, nil
}

func balanceIn(ctx context.Context, tx pgx.Tx, playerUUID string) (int64, error) {
	var balance int64
	err := tx.QueryRow(ctx,
		`SELECT balance FROM coins.wallets WHERE player_uuid = $1`, playerUUID).Scan(&balance)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("read balance: %w", err)
	}
	return balance, nil
}

func newSessionID() string {
	// UUID v4 via crypto/rand without pulling a second dependency into this
	// domain package.
	var b [16]byte
	if _, err := randRead(b[:]); err != nil {
		return "00000000-0000-4000-8000-000000000000"
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}
