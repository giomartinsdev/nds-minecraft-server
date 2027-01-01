package contracts

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/shared/ui"
)

// Business refusals. They become `ok:false` answers, never HTTP errors.
var (
	ErrNotAccepted    = errors.New("contracts: contrato não aceito")
	ErrAlreadyClaimed = errors.New("contracts: contrato já resgatado")
	ErrNotComplete    = errors.New("contracts: contrato incompleto")
	ErrUnknownKind    = errors.New("contracts: tipo de contrato desconhecido")
)

// Wallet is one player's money.
type Wallet struct {
	PlayerUUID string
	PlayerName string
	Balance    int64
}

// Baseline is the snapshot of the player's lifetime statistics at the moment
// the contract day started being measured for them.
type Baseline struct {
	PlaySeconds   int64
	MobsKilled    int64
	BlocksMined   int64
	DistanceCm    int64
	PlayersKilled int64
	FishCaught    int64
}

// Acceptance is one accepted contract of the day: either active or claimed.
type Acceptance struct {
	ContractID string
	Name       string
	Kind       Kind
	Reward     int64
	Claimed    bool
}

// Repo is the Postgres side of the contracts.
type Repo struct {
	db *pgxpool.Pool
}

// NewRepo wires the pool.
func NewRepo(db *pgxpool.Pool) *Repo { return &Repo{db: db} }

/* ---------------------------------------------------------------- wallet */

// Wallet reads one player's balance. A player without a row has zero.
func (r *Repo) Wallet(ctx context.Context, playerUUID string) (Wallet, error) {
	wallet := Wallet{PlayerUUID: playerUUID}
	err := r.db.QueryRow(ctx,
		`SELECT player_name, balance FROM coins.wallets WHERE player_uuid = $1`,
		playerUUID).Scan(&wallet.PlayerName, &wallet.Balance)
	if errors.Is(err, pgx.ErrNoRows) {
		return wallet, nil
	}
	if err != nil {
		return Wallet{}, fmt.Errorf("read contract wallet: %w", err)
	}
	return wallet, nil
}

/* -------------------------------------------------------------- baseline */

// EnsureBaseline records the day's baseline if it does not exist yet. It uses
// the same `missions.daily_baselines` row as the NDSCoin daily missions: the plugin's
// live poll already creates it on join or after midnight, so a contract accepted
// later counts from the start of the day instead of from the click.
func (r *Repo) EnsureBaseline(ctx context.Context, playerUUID, day string, stats ui.Stats) error {
	if _, err := r.db.Exec(ctx, `
		INSERT INTO missions.daily_baselines
			(player_uuid, claim_date, play_seconds, mobs_killed, blocks_mined,
			 distance_cm, players_killed, fish_caught)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		ON CONFLICT (player_uuid, claim_date) DO NOTHING`,
		playerUUID, day, stats.PlaySeconds, stats.MobsKilled, stats.BlocksMined,
		stats.DistanceCm, stats.PlayersKilled, stats.FishCaught); err != nil {
		return fmt.Errorf("record contract baseline: %w", err)
	}
	return nil
}

// Snapshot reads (and on first use records) the day's baseline and every
// contract the player accepted today, keyed by contract id.
func (r *Repo) Snapshot(ctx context.Context, player ui.Player, stats ui.Stats, day string) (Baseline, map[string]*Acceptance, error) {
	if err := r.EnsureBaseline(ctx, player.UUID, day, stats); err != nil {
		return Baseline{}, nil, err
	}
	base, err := baselineIn(ctx, r.db, player.UUID, day)
	if err != nil {
		return Baseline{}, nil, fmt.Errorf("read contract baseline: %w", err)
	}
	accepted, err := acceptancesIn(ctx, r.db, player.UUID, day)
	if err != nil {
		return Baseline{}, nil, err
	}
	return base, accepted, nil
}

/* ------------------------------------------------------------- acceptance */

// Accept records the player's acceptance of one contract of the day. The
// primary key (player_uuid, claim_date, contract_id) is the gate: a repeated
// click for the same contract inserts nothing and reads back the existing row,
// while a different contract of the day inserts its own row.
func (r *Repo) Accept(ctx context.Context, player ui.Player, contract Contract, day string, stats ui.Stats) (*Acceptance, bool, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return nil, false, fmt.Errorf("begin contract accept: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(ctx, `
		INSERT INTO missions.daily_baselines
			(player_uuid, claim_date, play_seconds, mobs_killed, blocks_mined,
			 distance_cm, players_killed, fish_caught)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		ON CONFLICT (player_uuid, claim_date) DO NOTHING`,
		player.UUID, day, stats.PlaySeconds, stats.MobsKilled, stats.BlocksMined,
		stats.DistanceCm, stats.PlayersKilled, stats.FishCaught); err != nil {
		return nil, false, fmt.Errorf("record contract baseline: %w", err)
	}

	var accepted Acceptance
	err = tx.QueryRow(ctx, `
		INSERT INTO missions.contract_accepts
			(player_uuid, claim_date, contract_id, contract_name, contract_kind, reward)
		VALUES ($1, $2, $3, $4, $5, $6)
		ON CONFLICT (player_uuid, claim_date, contract_id) DO NOTHING
		RETURNING contract_id, contract_name, contract_kind, reward, claimed_at IS NOT NULL`,
		player.UUID, day, contract.ID, contract.Title, string(contract.Kind), contract.Reward).
		Scan(&accepted.ContractID, &accepted.Name, &accepted.Kind, &accepted.Reward, &accepted.Claimed)
	inserted := err == nil
	if errors.Is(err, pgx.ErrNoRows) {
		var existing *Acceptance
		existing, err = acceptanceIn(ctx, tx, player.UUID, day, contract.ID)
		if err == nil && existing == nil {
			err = fmt.Errorf("contract accept row missing after conflict")
		}
		if err == nil {
			accepted = *existing
		}
	}
	if err != nil {
		return nil, false, fmt.Errorf("accept contract: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, false, fmt.Errorf("commit contract accept: %w", err)
	}
	return &accepted, inserted, nil
}

// ClaimStat completes an active stat contract after checking its progress
// against the day's baseline. It credits the wallet and marks the acceptance in
// the same transaction, so a retried click pays nothing twice.
func (r *Repo) ClaimStat(ctx context.Context, player ui.Player, contract Contract, day string, stats ui.Stats) (Wallet, bool, error) {
	return r.claim(ctx, player, contract, day, func(ctx context.Context, tx pgx.Tx) error {
		if contract.Kind != KindStat {
			return ErrUnknownKind
		}
		base, err := baselineIn(ctx, tx, player.UUID, day)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotComplete
		}
		if err != nil {
			return err
		}
		if progressOf(contract.Metric, stats, base) < contract.Target {
			return ErrNotComplete
		}
		return nil
	})
}

// ClaimDelivery completes an active delivery contract. The validation of the
// deposited items happened in the service (against the contract and the chest
// payload); this transaction is the idempotency and payment gate.
func (r *Repo) ClaimDelivery(ctx context.Context, player ui.Player, contract Contract, day string) (Wallet, bool, error) {
	return r.claim(ctx, player, contract, day, func(_ context.Context, _ pgx.Tx) error {
		if contract.Kind != KindDelivery {
			return ErrUnknownKind
		}
		return nil
	})
}

func (r *Repo) claim(ctx context.Context, player ui.Player, contract Contract, day string, check func(context.Context, pgx.Tx) error) (Wallet, bool, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return Wallet{}, false, fmt.Errorf("begin contract claim: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	accepted, err := acceptanceInForUpdate(ctx, tx, player.UUID, day, contract.ID)
	if errors.Is(err, pgx.ErrNoRows) {
		return Wallet{}, false, ErrNotAccepted
	}
	if err != nil {
		return Wallet{}, false, err
	}
	if accepted.Claimed {
		return Wallet{}, false, ErrAlreadyClaimed
	}
	if err := check(ctx, tx); err != nil {
		return Wallet{}, false, err
	}

	tag, err := tx.Exec(ctx, `
		UPDATE missions.contract_accepts
		SET claimed_at = now()
		WHERE player_uuid = $1 AND claim_date = $2 AND contract_id = $3 AND claimed_at IS NULL`,
		player.UUID, day, contract.ID)
	if err != nil {
		return Wallet{}, false, fmt.Errorf("mark contract claimed: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return Wallet{}, false, ErrAlreadyClaimed
	}

	wallet, err := creditIn(ctx, tx, player, accepted.Reward)
	if err != nil {
		return Wallet{}, false, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Wallet{}, false, fmt.Errorf("commit contract claim: %w", err)
	}
	return wallet, true, nil
}

/* ---------------------------------------------------------------- helpers */

type queryRower interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

func baselineIn(ctx context.Context, q queryRower, playerUUID, day string) (Baseline, error) {
	var base Baseline
	err := q.QueryRow(ctx, `
		SELECT play_seconds, mobs_killed, blocks_mined, distance_cm, players_killed,
		       fish_caught
		FROM missions.daily_baselines
		WHERE player_uuid = $1 AND claim_date = $2`,
		playerUUID, day).Scan(&base.PlaySeconds, &base.MobsKilled, &base.BlocksMined,
		&base.DistanceCm, &base.PlayersKilled, &base.FishCaught)
	return base, err
}

type rowsQuerier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

func acceptancesIn(ctx context.Context, q rowsQuerier, playerUUID, day string) (map[string]*Acceptance, error) {
	rows, err := q.Query(ctx, `
		SELECT contract_id, contract_name, contract_kind, reward, claimed_at IS NOT NULL
		FROM missions.contract_accepts
		WHERE player_uuid = $1 AND claim_date = $2`,
		playerUUID, day)
	if err != nil {
		return nil, fmt.Errorf("read contract acceptances: %w", err)
	}
	defer rows.Close()
	accepted := map[string]*Acceptance{}
	for rows.Next() {
		var row Acceptance
		var kind string
		if err := rows.Scan(&row.ContractID, &row.Name, &kind, &row.Reward, &row.Claimed); err != nil {
			return nil, fmt.Errorf("scan contract acceptance: %w", err)
		}
		row.Kind = Kind(kind)
		accepted[row.ContractID] = &row
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read contract acceptances: %w", err)
	}
	return accepted, nil
}

func acceptanceIn(ctx context.Context, q queryRower, playerUUID, day, contractID string) (*Acceptance, error) {
	var accepted Acceptance
	var kind string
	err := q.QueryRow(ctx, `
		SELECT contract_id, contract_name, contract_kind, reward, claimed_at IS NOT NULL
		FROM missions.contract_accepts
		WHERE player_uuid = $1 AND claim_date = $2 AND contract_id = $3`,
		playerUUID, day, contractID).Scan(&accepted.ContractID, &accepted.Name, &kind,
		&accepted.Reward, &accepted.Claimed)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read contract acceptance: %w", err)
	}
	accepted.Kind = Kind(kind)
	return &accepted, nil
}

func acceptanceInForUpdate(ctx context.Context, tx pgx.Tx, playerUUID, day, contractID string) (*Acceptance, error) {
	var accepted Acceptance
	var kind string
	err := tx.QueryRow(ctx, `
		SELECT contract_id, contract_name, contract_kind, reward, claimed_at IS NOT NULL
		FROM missions.contract_accepts
		WHERE player_uuid = $1 AND claim_date = $2 AND contract_id = $3
		FOR UPDATE`,
		playerUUID, day, contractID).Scan(&accepted.ContractID, &accepted.Name, &kind,
		&accepted.Reward, &accepted.Claimed)
	if err != nil {
		return nil, err
	}
	accepted.Kind = Kind(kind)
	return &accepted, nil
}

func creditIn(ctx context.Context, tx pgx.Tx, player ui.Player, amount int64) (Wallet, error) {
	wallet := Wallet{PlayerUUID: player.UUID, PlayerName: player.Name}
	err := tx.QueryRow(ctx, `
		INSERT INTO coins.wallets (player_uuid, player_name, balance)
		VALUES ($1, $2, $3)
		ON CONFLICT (player_uuid) DO UPDATE
		SET balance = coins.wallets.balance + EXCLUDED.balance,
		    player_name = EXCLUDED.player_name,
		    updated_at = now()
		RETURNING player_name, balance`,
		player.UUID, player.Name, amount).Scan(&wallet.PlayerName, &wallet.Balance)
	if err != nil {
		return Wallet{}, fmt.Errorf("credit wallet: %w", err)
	}
	return wallet, nil
}

// progressOf is the contract's counter: how much of the metric moved since the
// baseline. A world reset can make the current number smaller; then progress
// is zero instead of negative.
func progressOf(metric Metric, stats ui.Stats, base Baseline) int64 {
	var current, start int64
	switch metric {
	case MetricMobs:
		current, start = int64(stats.MobsKilled), base.MobsKilled
	case MetricBlocks:
		current, start = int64(stats.BlocksMined), base.BlocksMined
	case MetricDistance:
		current, start = int64(stats.DistanceCm), base.DistanceCm
	case MetricPlay:
		current, start = int64(stats.PlaySeconds), base.PlaySeconds
	case MetricFish:
		current, start = int64(stats.FishCaught), base.FishCaught
	}
	if current < start {
		return 0
	}
	return current - start
}

func normalizeMaterial(value string) string {
	material := strings.ToUpper(strings.TrimSpace(value))
	return strings.TrimPrefix(material, "MINECRAFT:")
}
