package ndscoin

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/domain/domainconfig"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/shared/ui"
)

// Business refusals. They become `ok:false` answers, never HTTP errors: the
// player clicked a row the screen offered, and the sentence has to explain why
// nothing was paid.
var (
	ErrNotComplete    = errors.New("ndscoin: missão incompleta")
	ErrAlreadyClaimed = errors.New("ndscoin: missão já resgatada")
	// ErrInsufficientFunds is a charge the wallet cannot pay. It is a business
	// refusal, not a failure: the caller answers `ok:false` with the balance.
	ErrInsufficientFunds = errors.New("ndscoin: saldo insuficiente")
)

// Wallet is one player's money.
type Wallet struct {
	PlayerUUID string
	PlayerName string
	Balance    int64
}

// Baseline is the snapshot of the player's lifetime statistics at the moment
// the day started being measured for them.
type Baseline struct {
	PlaySeconds   int64
	MobsKilled    int64
	BlocksMined   int64
	DistanceCm    int64
	PlayersKilled int64
	FishCaught    int64
}

// Progress is one mission as the screen draws it.
type Progress struct {
	Mission Mission
	Current int64
	Claimed bool
}

// MissionState is one board's baseline plus the set of missions already paid.
// The daily board and the weekly board share the shape but never the rows:
// their periods have different lengths and must not overwrite each other.
type MissionState struct {
	Base    Baseline
	Claimed map[string]bool
}

// Collected is one mission the live feed paid automatically. The feed does not
// need the list to draw the notice (the inbox derives it from the claim row),
// but keeping it explicit makes the automatic path observable in tests.
type Collected struct {
	Mission Mission
	Reward  int64
	Weekly  bool
}

// Repo is the Postgres side of the bonus and the missions.
type Repo struct {
	db *pgxpool.Pool
}

// NewRepo wires the pool.
func NewRepo(db *pgxpool.Pool) *Repo { return &Repo{db: db} }

/* ---------------------------------------------------------------- welcome */

// Welcome grants the one-time bonus. It returns `granted=false` when this
// player already received it, and the CURRENT wallet in both cases.
//
// The INSERT is the gate: `ON CONFLICT DO NOTHING` makes two simultaneous
// joins race on the primary key, and only the one that inserts credits. The
// credit is in the SAME transaction, so a crash cannot leave a bonus row
// without the coins (or the other way round).
func (r *Repo) Welcome(ctx context.Context, player ui.Player) (Wallet, bool, int64, error) {
	// The one-time bonus is a domain setting edited in the admin panel. A
	// missing row or a read failure keeps the historical 100-coin default so a
	// transient database error cannot block a first join.
	amountToGrant := WelcomeAmount
	if configured, err := domainconfig.NewRepo(r.db).IntValue(ctx, domainconfig.KeyWelcomeAmount); err == nil {
		amountToGrant = configured
	}
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return Wallet{}, false, 0, fmt.Errorf("begin welcome: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var amount int64
	err = tx.QueryRow(ctx, `
		INSERT INTO coins.welcome_bonuses (player_uuid, amount)
		VALUES ($1, $2)
		ON CONFLICT (player_uuid) DO NOTHING
		RETURNING amount`, player.UUID, amountToGrant).Scan(&amount)
	if errors.Is(err, pgx.ErrNoRows) {
		wallet, err := walletIn(ctx, tx, player.UUID)
		return wallet, false, 0, err
	}
	if err != nil {
		return Wallet{}, false, 0, fmt.Errorf("record welcome bonus: %w", err)
	}

	wallet, err := creditIn(ctx, tx, player, amount)
	if err != nil {
		return Wallet{}, false, 0, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Wallet{}, false, 0, fmt.Errorf("commit welcome: %w", err)
	}
	return wallet, true, amount, nil
}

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
		return Wallet{}, fmt.Errorf("read ndscoin wallet: %w", err)
	}
	return wallet, nil
}

/* --------------------------------------------------------------- missions */

// EnsureBaseline records the day's and the week's baselines if they do not
// exist yet.
//
// The plugin's live poll calls this as soon as a player is online (on join or
// just after midnight / Monday), BEFORE the player opens any screen. All
// remaining actions of the period count from there. The screen still calls
// Snapshot as a fallback for older plugins; ON CONFLICT DO NOTHING keeps
// whichever snapshot arrived first.
func (r *Repo) EnsureBaseline(ctx context.Context, playerUUID, day, week string, stats ui.Stats) error {
	if _, err := r.db.Exec(ctx, `
		INSERT INTO missions.daily_baselines
			(player_uuid, claim_date, play_seconds, mobs_killed, blocks_mined,
			 distance_cm, players_killed, fish_caught)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		ON CONFLICT (player_uuid, claim_date) DO NOTHING`,
		playerUUID, day, stats.PlaySeconds, stats.MobsKilled, stats.BlocksMined,
		stats.DistanceCm, stats.PlayersKilled, stats.FishCaught); err != nil {
		return fmt.Errorf("record mission baseline: %w", err)
	}
	if _, err := r.db.Exec(ctx, `
		INSERT INTO missions.weekly_baselines
			(player_uuid, week_start, play_seconds, mobs_killed, blocks_mined,
			 distance_cm, players_killed, fish_caught)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		ON CONFLICT (player_uuid, week_start) DO NOTHING`,
		playerUUID, week, stats.PlaySeconds, stats.MobsKilled, stats.BlocksMined,
		stats.DistanceCm, stats.PlayersKilled, stats.FishCaught); err != nil {
		return fmt.Errorf("record weekly mission baseline: %w", err)
	}
	return nil
}

// Snapshot reads (and on first use records) both boards' baselines, plus which
// missions were already claimed.
//
// The baselines are written from the request's statistics. The plugin sends
// them with every NDSCoin request; if an older client sends nothing, the
// baseline becomes zero and the mission simply measures from the start of that
// player's lifetime — the screen never breaks.
func (r *Repo) Snapshot(ctx context.Context, player ui.Player, stats ui.Stats, day, week string) (MissionState, MissionState, error) {
	if err := r.EnsureBaseline(ctx, player.UUID, day, week, stats); err != nil {
		return MissionState{}, MissionState{}, err
	}

	base, err := baselineIn(ctx, r.db, player.UUID, day)
	if err != nil {
		return MissionState{}, MissionState{}, fmt.Errorf("read mission baseline: %w", err)
	}
	claimed, err := dailyClaimed(ctx, r.db, player.UUID, day)
	if err != nil {
		return MissionState{}, MissionState{}, err
	}

	weekBase, err := weekBaselineIn(ctx, r.db, player.UUID, week)
	if err != nil {
		return MissionState{}, MissionState{}, fmt.Errorf("read weekly mission baseline: %w", err)
	}
	weekClaimed, err := weeklyClaimed(ctx, r.db, player.UUID, week)
	if err != nil {
		return MissionState{}, MissionState{}, err
	}
	return MissionState{Base: base, Claimed: claimed},
		MissionState{Base: weekBase, Claimed: weekClaimed}, nil
}

// dailyClaimed is the set of today's missions already paid.
func dailyClaimed(ctx context.Context, q queryer, playerUUID, day string) (map[string]bool, error) {
	rows, err := q.Query(ctx, `
		SELECT mission_id FROM missions.daily_claims
		WHERE player_uuid = $1 AND claim_date = $2`, playerUUID, day)
	if err != nil {
		return nil, fmt.Errorf("read mission claims: %w", err)
	}
	defer rows.Close()
	return scanClaimed(rows)
}

// weeklyClaimed is the set of this week's missions already paid.
func weeklyClaimed(ctx context.Context, q queryer, playerUUID, week string) (map[string]bool, error) {
	rows, err := q.Query(ctx, `
		SELECT mission_id FROM missions.weekly_claims
		WHERE player_uuid = $1 AND week_start = $2`, playerUUID, week)
	if err != nil {
		return nil, fmt.Errorf("read weekly mission claims: %w", err)
	}
	defer rows.Close()
	return scanClaimed(rows)
}

func scanClaimed(rows pgx.Rows) (map[string]bool, error) {
	claimed := map[string]bool{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("scan mission claim: %w", err)
		}
		claimed[id] = true
	}
	return claimed, rows.Err()
}

// Finished reports today's missions the player already reached but has NOT
// claimed, given the statistics of the moment. It is the source of the live
// "missão completa" notice: the screen says "Clique para resgatar" and this
// says it on the action bar before the player opens the chest.
//
// It is a READ. Unlike Snapshot it never records a baseline: a player who never
// opened the NDSCoin screen today has no start line for the day, so the answer
// is empty instead of pretending the whole lifetime counted. The screen is
// still the only door that starts measuring.
func (r *Repo) Finished(ctx context.Context, playerUUID string, now time.Time, stats ui.Stats) ([]Mission, error) {
	day := Day(now)
	base, err := baselineIn(ctx, r.db, playerUUID, day)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read mission baseline: %w", err)
	}
	claimed, err := dailyClaimed(ctx, r.db, playerUUID, day)
	if err != nil {
		return nil, err
	}
	var out []Mission
	for _, mission := range MissionsFor(now) {
		if claimed[mission.ID] {
			// The claim already produces its own inbox event; a second notice
			// for the same mission would say the same thing twice.
			continue
		}
		if progressOf(mission.Metric, stats, base) >= mission.Target {
			out = append(out, mission)
		}
	}
	return out, nil
}

// AutoClaim pays every daily and weekly mission the player has completed and
// not yet been paid for, in ONE transaction. The feed calls it on every online
// poll with the same portrait the screen uses, so the reward lands without a
// click and two polls cannot pay twice.
//
// The claim row is the idempotency gate exactly like the manual path: the
// INSERT ... ON CONFLICT DO NOTHING decides whether the reward is added to the
// total. A mission without a baseline is skipped, not measured from zero — a
// player who never started the period has no progress to pay.
func (r *Repo) AutoClaim(ctx context.Context, player ui.Player, now time.Time, stats ui.Stats) ([]Collected, Wallet, error) {
	day := Day(now)
	week := WeekStart(now)
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return nil, Wallet{}, fmt.Errorf("begin auto claim: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var collected []Collected
	var total int64

	if base, err := baselineIn(ctx, tx, player.UUID, day); err == nil {
		claimed, err := dailyClaimed(ctx, tx, player.UUID, day)
		if err != nil {
			return nil, Wallet{}, err
		}
		for _, mission := range MissionsFor(now) {
			if claimed[mission.ID] || progressOf(mission.Metric, stats, base) < mission.Target {
				continue
			}
			tag, err := tx.Exec(ctx, `
				INSERT INTO missions.daily_claims
					(player_uuid, claim_date, mission_id, mission_name, reward, claimed_at)
				VALUES ($1, $2, $3, $4, $5, $6)
				ON CONFLICT (player_uuid, claim_date, mission_id) DO NOTHING`,
				player.UUID, day, mission.ID, mission.Title, mission.Reward, now)
			if err != nil {
				return nil, Wallet{}, fmt.Errorf("record automatic mission claim: %w", err)
			}
			if tag.RowsAffected() == 1 {
				total += mission.Reward
				collected = append(collected, Collected{Mission: mission, Reward: mission.Reward})
			}
		}
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return nil, Wallet{}, fmt.Errorf("read mission baseline: %w", err)
	}

	if base, err := weekBaselineIn(ctx, tx, player.UUID, week); err == nil {
		claimed, err := weeklyClaimed(ctx, tx, player.UUID, week)
		if err != nil {
			return nil, Wallet{}, err
		}
		for _, mission := range WeeklyMissionsFor(now) {
			if claimed[mission.ID] || progressOf(mission.Metric, stats, base) < mission.Target {
				continue
			}
			tag, err := tx.Exec(ctx, `
				INSERT INTO missions.weekly_claims
					(player_uuid, week_start, mission_id, mission_name, reward, claimed_at)
				VALUES ($1, $2, $3, $4, $5, $6)
				ON CONFLICT (player_uuid, week_start, mission_id) DO NOTHING`,
				player.UUID, week, mission.ID, mission.Title, mission.Reward, now)
			if err != nil {
				return nil, Wallet{}, fmt.Errorf("record automatic weekly mission claim: %w", err)
			}
			if tag.RowsAffected() == 1 {
				total += mission.Reward
				collected = append(collected, Collected{Mission: mission, Reward: mission.Reward, Weekly: true})
			}
		}
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return nil, Wallet{}, fmt.Errorf("read weekly mission baseline: %w", err)
	}

	if len(collected) == 0 {
		return nil, Wallet{PlayerUUID: player.UUID}, nil
	}
	wallet, err := creditIn(ctx, tx, player, total)
	if err != nil {
		return nil, Wallet{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, Wallet{}, fmt.Errorf("commit auto claim: %w", err)
	}
	return collected, wallet, nil
}

// Claim pays one mission. The claim row is the idempotency gate: a retried
// click finds it and pays nothing, and the credit commits with it.
func (r *Repo) Claim(ctx context.Context, player ui.Player, mission Mission, day string, stats ui.Stats) (Wallet, bool, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return Wallet{}, false, fmt.Errorf("begin mission claim: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var already bool
	if err := tx.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM missions.daily_claims
			WHERE player_uuid = $1 AND claim_date = $2 AND mission_id = $3)`,
		player.UUID, day, mission.ID).Scan(&already); err != nil {
		return Wallet{}, false, fmt.Errorf("check mission claim: %w", err)
	}
	if already {
		return Wallet{}, false, ErrAlreadyClaimed
	}

	// The baseline must exist: opening the screen creates it. A click that
	// arrives without one (a stale menu from before the deploy) measures from
	// the current statistics and is therefore incomplete until the player
	// advances — no free reward.
	base, err := baselineIn(ctx, tx, player.UUID, day)
	if errors.Is(err, pgx.ErrNoRows) {
		return Wallet{}, false, ErrNotComplete
	}
	if err != nil {
		return Wallet{}, false, err
	}
	if progressOf(mission.Metric, stats, base) < mission.Target {
		return Wallet{}, false, ErrNotComplete
	}

	tag, err := tx.Exec(ctx, `
		INSERT INTO missions.daily_claims
			(player_uuid, claim_date, mission_id, mission_name, reward)
		VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (player_uuid, claim_date, mission_id) DO NOTHING`,
		player.UUID, day, mission.ID, mission.Title, mission.Reward)
	if err != nil {
		return Wallet{}, false, fmt.Errorf("record mission claim: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return Wallet{}, false, ErrAlreadyClaimed
	}

	wallet, err := creditIn(ctx, tx, player, mission.Reward)
	if err != nil {
		return Wallet{}, false, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Wallet{}, false, fmt.Errorf("commit mission claim: %w", err)
	}
	return wallet, true, nil
}

/* ------------------------------------------------------------------ adjust */

// Adjust moves a wallet by a SIGNED amount: positive credits, negative charges.
//
// One method for both directions is deliberate. The only caller today is
// `/nds ai`: it charges before asking the model and refunds when the gateway
// fails. Two methods would be two places to send the wrong sign, and a refund
// that credits twice is worse than one that fails loudly.
//
// A charge is refused when the wallet cannot cover it, and the refusal carries
// the CURRENT balance so the plugin can say how much is missing. The UPDATE's
// `balance >= $2` is the lock: two questions asked at the same instant cannot
// both pass with money that only covers one.
func (r *Repo) Adjust(ctx context.Context, player ui.Player, amount int64) (Wallet, error) {
	if amount == 0 {
		return r.Wallet(ctx, player.UUID)
	}
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return Wallet{}, fmt.Errorf("begin adjust: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if amount > 0 {
		wallet, err := creditIn(ctx, tx, player, amount)
		if err != nil {
			return Wallet{}, err
		}
		if err := tx.Commit(ctx); err != nil {
			return Wallet{}, fmt.Errorf("commit adjust: %w", err)
		}
		return wallet, nil
	}

	tag, err := tx.Exec(ctx, `
		UPDATE coins.wallets
		SET balance = balance + $2,
		    player_name = $3,
		    updated_at = now()
		WHERE player_uuid = $1 AND balance >= $4`,
		player.UUID, amount, player.Name, -amount)
	if err != nil {
		return Wallet{}, fmt.Errorf("charge wallet: %w", err)
	}
	if tag.RowsAffected() == 0 {
		wallet, readErr := walletIn(ctx, tx, player.UUID)
		if readErr != nil {
			return Wallet{}, readErr
		}
		return wallet, ErrInsufficientFunds
	}
	wallet, err := walletIn(ctx, tx, player.UUID)
	if err != nil {
		return Wallet{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Wallet{}, fmt.Errorf("commit adjust: %w", err)
	}
	return wallet, nil
}

/* ----------------------------------------------------------------- helpers */
func walletIn(ctx context.Context, tx pgx.Tx, playerUUID string) (Wallet, error) {
	wallet := Wallet{PlayerUUID: playerUUID}
	err := tx.QueryRow(ctx,
		`SELECT player_name, balance FROM coins.wallets WHERE player_uuid = $1`,
		playerUUID).Scan(&wallet.PlayerName, &wallet.Balance)
	if errors.Is(err, pgx.ErrNoRows) {
		return wallet, nil
	}
	if err != nil {
		return Wallet{}, fmt.Errorf("read wallet: %w", err)
	}
	return wallet, nil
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

// queryRower is the one method a baseline read needs: both the pool and a
// transaction satisfy it, so Snapshot (no transaction) and Claim (inside one)
// share the exact same SQL.
type queryRower interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// queryer is what a claim-set read needs: Query on both the pool and a tx.
type queryer interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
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

func weekBaselineIn(ctx context.Context, q queryRower, playerUUID, week string) (Baseline, error) {
	var base Baseline
	err := q.QueryRow(ctx, `
		SELECT play_seconds, mobs_killed, blocks_mined, distance_cm, players_killed,
		       fish_caught
		FROM missions.weekly_baselines
		WHERE player_uuid = $1 AND week_start = $2`,
		playerUUID, week).Scan(&base.PlaySeconds, &base.MobsKilled, &base.BlocksMined,
		&base.DistanceCm, &base.PlayersKilled, &base.FishCaught)
	return base, err
}

// progressOf is the mission's counter: how much of the metric moved since the
// baseline. A world reset can make the current number smaller than the
// baseline; the mission then shows zero instead of a negative progress.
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
	case MetricPlayers:
		current, start = int64(stats.PlayersKilled), base.PlayersKilled
	case MetricFish:
		current, start = int64(stats.FishCaught), base.FishCaught
	}
	if current < start {
		return 0
	}
	return current - start
}
