package portal

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/domain/dimensions"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/domain/domainconfig"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/domain/inbox"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/domain/ledger"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/domain/shelf"
)

// Service owns the portal queries and mutations. It is stateless apart from
// the pool and the resolved environment config.
type Service struct {
	db         *pgxpool.Pool
	cfg        Config
	log        *slog.Logger
	now        func() time.Time
	inbox      *inbox.Module
	inboxRepo  *inbox.Repo
	ledgerRepo *ledger.Repo
	dimsRepo   *dimensions.Repo
	domainRepo *domainconfig.Repo
	// shelf is the bench, reused for announcing a chest row the site moved there.
	shelf *shelf.Repo
}

// NewService wires the pool, config and logger.
func NewService(db *pgxpool.Pool, cfg Config, log *slog.Logger) *Service {
	cfg = cfg.normalized()
	if log == nil {
		log = slog.Default()
	}
	inboxRepo := inbox.NewRepo(db)
	return &Service{
		db:         db,
		cfg:        cfg,
		log:        log,
		now:        time.Now,
		inbox:      inbox.NewModule(inboxRepo, nil),
		inboxRepo:  inboxRepo,
		ledgerRepo: ledger.NewRepo(db),
		dimsRepo:   dimensions.NewRepo(db),
		domainRepo: domainconfig.NewRepo(db),
		shelf:      shelf.NewRepo(db, nil),
	}
}

// Config returns the resolved portal config (used by the HTTP handler for
// cookie and validation decisions).
func (s *Service) Config() Config { return s.cfg }

// DevLoginEnabled mirrors the deployment switch for the handler.
func (s *Service) DevLoginEnabled() bool { return DevLoginAllowed(s.cfg.DevLogin) }

/* ------------------------------------------------------------------- links */

// IssueLinkCode creates one 10-minute, single-use login code. Every previous
// unused code for the same UUID is invalidated in the same transaction.
func (s *Service) IssueLinkCode(ctx context.Context, req LinkCodeRequest) (LinkCodeResponse, error) {
	playerUUID, ok := NormalizeUUID(req.UUID)
	if !ok {
		return LinkCodeResponse{}, invalid("uuid do jogador inválido")
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		return LinkCodeResponse{}, invalid("nome do jogador é obrigatório")
	}
	code, err := NewLinkCode(nil)
	if err != nil {
		return LinkCodeResponse{}, err
	}
	now := s.now().UTC()
	expires := now.Add(LinkCodeTTL)

	tx, err := s.db.Begin(ctx)
	if err != nil {
		return LinkCodeResponse{}, fmt.Errorf("begin link code: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(ctx, `
		UPDATE portal.link_codes SET used_at = $2
		WHERE player_uuid = $1 AND used_at IS NULL`, playerUUID, now); err != nil {
		return LinkCodeResponse{}, fmt.Errorf("invalidate link codes: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO portal.link_codes
			(code_hash, player_uuid, player_name, is_admin, created_at, expires_at)
		VALUES ($1, $2, $3, $4, $5, $6)`,
		HashToken(code), playerUUID, name, req.Admin, now, expires); err != nil {
		return LinkCodeResponse{}, fmt.Errorf("insert link code: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return LinkCodeResponse{}, fmt.Errorf("commit link code: %w", err)
	}
	return LinkCodeResponse{
		Code:      code,
		ExpiresAt: expires,
		LoginURL:  LinkCodeLoginURL(s.cfg.PublicURL, code, name),
	}, nil
}

// LoginWithLinkCode redeems a code atomically. The guarded UPDATE consumes the
// code only when it is unused, unexpired and the typed name matches, so a
// retry, an expired code or a wrong name cannot create a session.
func (s *Service) LoginWithLinkCode(ctx context.Context, code, name string) (Player, string, error) {
	code = NormalizeLinkCode(code)
	name = strings.TrimSpace(name)
	if !ValidLinkCode(code) || name == "" {
		return Player{}, "", ErrUnauthorized
	}
	now := s.now().UTC()
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return Player{}, "", fmt.Errorf("begin link login: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var player Player
	err = tx.QueryRow(ctx, `
		UPDATE portal.link_codes
		SET used_at = $3
		WHERE code_hash = $1
		  AND used_at IS NULL
		  AND expires_at > $3
		  AND lower(player_name) = lower($2)
		RETURNING player_uuid, player_name, is_admin`,
		HashToken(code), name, now).Scan(&player.UUID, &player.Name, &player.IsAdmin)
	if errors.Is(err, pgx.ErrNoRows) {
		return Player{}, "", ErrUnauthorized
	}
	if err != nil {
		return Player{}, "", fmt.Errorf("consume link code: %w", err)
	}
	canonical, ok := NormalizeUUID(player.UUID)
	if !ok {
		return Player{}, "", fmt.Errorf("link code has invalid uuid")
	}
	player.UUID = canonical

	token, err := s.createSessionIn(ctx, tx, player, now)
	if err != nil {
		return Player{}, "", err
	}
	if err := tx.Commit(ctx); err != nil {
		return Player{}, "", fmt.Errorf("commit link login: %w", err)
	}
	return player, token, nil
}

// Logout revokes the session token and is safe to call with a missing one.
func (s *Service) Logout(ctx context.Context, token string) error {
	if strings.TrimSpace(token) == "" {
		return nil
	}
	if _, err := s.db.Exec(ctx, `
		UPDATE portal.sessions SET revoked_at = now()
		WHERE token_hash = $1 AND revoked_at IS NULL`, HashToken(token)); err != nil {
		return fmt.Errorf("revoke portal session: %w", err)
	}
	return nil
}

// Authenticate resolves a session cookie to its player. Expired or revoked
// sessions are refused; a valid read refreshes last_seen_at.
func (s *Service) Authenticate(ctx context.Context, token string) (Player, error) {
	if strings.TrimSpace(token) == "" {
		return Player{}, ErrUnauthorized
	}
	now := s.now().UTC()
	var player Player
	err := s.db.QueryRow(ctx, `
		UPDATE portal.sessions
		SET last_seen_at = $2
		WHERE token_hash = $1
		  AND revoked_at IS NULL
		  AND expires_at > $2
		RETURNING player_uuid, player_name, is_admin`,
		HashToken(token), now).Scan(&player.UUID, &player.Name, &player.IsAdmin)
	if errors.Is(err, pgx.ErrNoRows) {
		return Player{}, ErrUnauthorized
	}
	if err != nil {
		return Player{}, fmt.Errorf("read portal session: %w", err)
	}
	return player, nil
}

/* --------------------------------------------------------------------- dev */

// DevAccounts lists the synthetic admin plus up to 11 real players found in
// the database union. Disabled deployments get ErrDisabled (HTTP 404).
func (s *Service) DevAccounts(ctx context.Context) ([]DevAccount, error) {
	if !s.DevLoginEnabled() {
		return nil, ErrDisabled
	}
	rows, err := s.db.Query(ctx, `
		WITH combined AS (
			SELECT player_uuid AS uuid, player_name AS name, updated_at FROM coins.wallets
			UNION ALL
			SELECT player_uuid, player_name, updated_at FROM content.player_stats
			UNION ALL
			SELECT uuid::text, name, updated_at FROM professions.players
		),
		dedup AS (
			SELECT DISTINCT ON (uuid) uuid, name, updated_at
			FROM combined
			WHERE uuid <> '' AND name <> ''
			ORDER BY uuid, updated_at DESC
		)
		SELECT uuid, name FROM dedup
		ORDER BY updated_at DESC, lower(name) ASC
		LIMIT 11`)
	if err != nil {
		return nil, fmt.Errorf("dev accounts: %w", err)
	}
	defer rows.Close()

	accounts := make([]DevAccount, 0, 12)
	accounts = append(accounts, DevAccount{
		UUID: DevAdminUUID, Name: DevAdminName, IsAdmin: true, Label: DevAdminLabel,
	})
	for rows.Next() {
		var id, name string
		if err := rows.Scan(&id, &name); err != nil {
			return nil, fmt.Errorf("scan dev account: %w", err)
		}
		canonical, ok := NormalizeUUID(id)
		if !ok || strings.TrimSpace(name) == "" {
			continue
		}
		accounts = append(accounts, DevAccount{
			UUID: canonical, Name: name, IsAdmin: false, Label: name,
		})
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate dev accounts: %w", err)
	}
	return accounts, nil
}

// DevLogin signs in as the synthetic admin or as one player from the union.
func (s *Service) DevLogin(ctx context.Context, rawUUID string) (Player, string, error) {
	if !s.DevLoginEnabled() {
		return Player{}, "", ErrDisabled
	}
	playerUUID, ok := NormalizeUUID(rawUUID)
	if !ok {
		return Player{}, "", invalid("uuid inválido")
	}
	var player Player
	if IsDevAdminUUID(playerUUID) {
		player = Player{UUID: DevAdminUUID, Name: DevAdminName, IsAdmin: true}
	} else {
		compact := strings.ReplaceAll(strings.ToLower(playerUUID), "-", "")
		var id, name string
		err := s.db.QueryRow(ctx, `
			WITH combined AS (
				SELECT player_uuid AS uuid, player_name AS name, updated_at FROM coins.wallets
				UNION ALL
				SELECT player_uuid, player_name, updated_at FROM content.player_stats
				UNION ALL
				SELECT uuid::text, name, updated_at FROM professions.players
			)
			SELECT uuid, name FROM combined
			WHERE replace(lower(uuid), '-', '') = $1
			ORDER BY updated_at DESC
			LIMIT 1`, compact).Scan(&id, &name)
		if errors.Is(err, pgx.ErrNoRows) {
			return Player{}, "", ErrNotFound
		}
		if err != nil {
			return Player{}, "", fmt.Errorf("read dev player: %w", err)
		}
		canonical, ok := NormalizeUUID(id)
		if !ok {
			canonical = playerUUID
		}
		player = Player{UUID: canonical, Name: name, IsAdmin: false}
	}

	now := s.now().UTC()
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return Player{}, "", fmt.Errorf("begin dev login: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	token, err := s.createSessionIn(ctx, tx, player, now)
	if err != nil {
		return Player{}, "", err
	}
	if err := tx.Commit(ctx); err != nil {
		return Player{}, "", fmt.Errorf("commit dev login: %w", err)
	}
	return player, token, nil
}

func (s *Service) createSessionIn(ctx context.Context, tx pgx.Tx, player Player, now time.Time) (string, error) {
	token, err := NewSessionToken(nil)
	if err != nil {
		return "", err
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO portal.sessions
			(token_hash, player_uuid, player_name, is_admin, created_at, expires_at)
		VALUES ($1, $2, $3, $4, $5, $6)`,
		HashToken(token), player.UUID, player.Name, player.IsAdmin, now, now.Add(SessionTTL)); err != nil {
		return "", fmt.Errorf("insert portal session: %w", err)
	}
	if player.IsAdmin {
		if err := upsertAdminRoleIn(ctx, tx, player); err != nil {
			return "", err
		}
	}
	return token, nil
}

func upsertAdminRoleIn(ctx context.Context, tx pgx.Tx, player Player) error {
	if _, err := tx.Exec(ctx, `
		INSERT INTO portal.roles (uuid, name, is_admin, updated_at)
		VALUES ($1::uuid, $2, true, now())
		ON CONFLICT (uuid) DO UPDATE
		SET name = EXCLUDED.name, is_admin = true, updated_at = now()`,
		player.UUID, player.Name); err != nil {
		return fmt.Errorf("upsert portal role: %w", err)
	}
	return nil
}

/* ------------------------------------------------------------------- audit */

type execer interface {
	Exec(ctx context.Context, sql string, arguments ...any) (pgconn.CommandTag, error)
}

// auditIn appends one portal admin row to the existing audit journal. The
// table is append-only; this is the app-source record, while table triggers
// keep their own row-source history.
func auditIn(ctx context.Context, q execer, actor Player, rowKey string, payload any) error {
	if payload == nil {
		payload = map[string]any{}
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("marshal audit payload: %w", err)
	}
	_, err = q.Exec(ctx, `
		INSERT INTO ops.audit_journal
			(source, entity, op, row_key, actor_uuid, actor_name, payload)
		VALUES ('app', 'portal.admin', 'APP', $1, $2, $3, $4::jsonb)`,
		rowKey, actor.UUID, actor.Name, string(raw))
	if err != nil {
		return fmt.Errorf("insert portal audit: %w", err)
	}
	return nil
}

func (s *Service) audit(ctx context.Context, actor Player, rowKey string, payload any) error {
	return auditIn(ctx, s.db, actor, rowKey, payload)
}
