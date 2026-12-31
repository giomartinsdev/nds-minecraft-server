package dimensions

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

func randRead(b []byte) (int, error) { return rand.Read(b) }

// EndSession closes one pass. Idempotent: replaying the call leaves the row
// ended and ORs return_on_join, so a quit/shutdown marker is never lost.
func (r *Repo) EndSession(ctx context.Context, sessionID, playerUUID, reason string, returnOnJoin bool) error {
	if strings.TrimSpace(sessionID) == "" || strings.TrimSpace(playerUUID) == "" {
		return fmt.Errorf("sessão e jogador são obrigatórios")
	}
	if len(reason) > 64 {
		reason = reason[:64]
	}
	_, err := r.db.Exec(ctx, `
		UPDATE content.dimension_sessions
		SET status = 'ended',
		    ended_at = COALESCE(ended_at, now()),
		    end_reason = CASE WHEN status = 'active' THEN $3 ELSE end_reason END,
		    return_on_join = return_on_join OR $4
		WHERE id::text = $1 AND player_uuid = $2`,
		sessionID, playerUUID, reason, returnOnJoin)
	if err != nil {
		return fmt.Errorf("end dimension session: %w", err)
	}
	return nil
}

// ClaimReturn consumes a pending "return to spawn on next login" marker. The
// update is atomic: two joins racing only let one of them observe true.
func (r *Repo) ClaimReturn(ctx context.Context, playerUUID string) (bool, error) {
	var claimed bool
	err := r.db.QueryRow(ctx, `
		WITH claimed AS (
			UPDATE content.dimension_sessions
			SET return_on_join = false,
			    return_consumed_at = now()
			WHERE player_uuid = $1 AND return_on_join = true
			RETURNING 1
		)
		SELECT EXISTS (SELECT 1 FROM claimed)`, playerUUID).Scan(&claimed)
	if err != nil {
		return false, fmt.Errorf("claim dimension return: %w", err)
	}
	return claimed, nil
}

// Active returns the player's active pass, if any. The plugin uses it after a
// hot reload to restore the countdown without kicking the player.
func (r *Repo) Active(ctx context.Context, playerUUID string) (Session, bool, error) {
	var s Session
	var expiresAt time.Time
	err := r.db.QueryRow(ctx, `
		SELECT id::text, player_uuid, player_name, dimension, price,
		       duration_seconds, purchased_at, expires_at
		FROM content.dimension_sessions
		WHERE player_uuid = $1 AND status = 'active'
		ORDER BY purchased_at DESC
		LIMIT 1`, playerUUID).Scan(
		&s.ID, &s.PlayerUUID, &s.PlayerName, &s.Dimension, &s.Price,
		&s.DurationSeconds, &s.PurchasedAt, &expiresAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Session{}, false, nil
	}
	if err != nil {
		return Session{}, false, fmt.Errorf("read active dimension session: %w", err)
	}
	s.ExpiresAt = expiresAt
	return s, true, nil
}
