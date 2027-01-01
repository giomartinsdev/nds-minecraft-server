package icon

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/shared/pgxdb"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/shared/ui"
)

// Repo is the Postgres persistence for the runtime icon overrides.
type Repo struct {
	db pgxdb.Querier
}

// NewRepo returns the repository.
func NewRepo(db pgxdb.Querier) *Repo {
	return &Repo{db: db}
}

// Icon is one override row, with the timestamp for logs.
type Icon struct {
	Key            string
	Material       string
	BannerPatterns []ui.BannerPattern
}

// Change is one audit entry: who changed which icon, and how.
type Change struct {
	Icon     string
	Action   string // set | reset | reset_all
	Actor    string
	At       time.Time
	Material string
}

// List reads every override. The table is tiny by construction (the catalog is
// a fixed list), so there is no pagination and no filter.
func (r *Repo) List(ctx context.Context) ([]Icon, error) {
	rows, err := r.db.Query(ctx, `
		SELECT icon, material, banner_patterns FROM content.icons ORDER BY icon`)
	if err != nil {
		return nil, fmt.Errorf("list icon overrides: %w", err)
	}
	defer rows.Close()

	out := []Icon{}
	for rows.Next() {
		var (
			icon     Icon
			patterns []byte
		)
		if err := rows.Scan(&icon.Key, &icon.Material, &patterns); err != nil {
			return nil, fmt.Errorf("read icon override: %w", err)
		}
		if len(patterns) > 0 {
			if err := json.Unmarshal(patterns, &icon.BannerPatterns); err != nil {
				return nil, fmt.Errorf("banner patterns of icon %q: %w", icon.Key, err)
			}
		}
		out = append(out, icon)
	}
	return out, rows.Err()
}

// IconOverrides is what the menu kernel consumes: icon id → what replaces the
// default material and banner layers. Implementing it here keeps the kernel
// free of any import from this package.
func (r *Repo) IconOverrides(ctx context.Context) (map[string]ui.IconOverride, error) {
	icons, err := r.List(ctx)
	if err != nil {
		return nil, err
	}
	out := make(map[string]ui.IconOverride, len(icons))
	for _, icon := range icons {
		out[icon.Key] = ui.IconOverride{
			Material:       icon.Material,
			BannerPatterns: icon.BannerPatterns,
		}
	}
	return out, nil
}

// Set upserts the override for one catalog id. The row IS the truth: the next
// render of every screen reads it — no cache, no restart, no deploy.
//
// The change is AUDITED in the same call, not by the caller: an override whose
// trail can silently diverge from the row is half a trail. `actor` is who held
// the item (the plugin sends the name and uuid on every click).
func (r *Repo) Set(ctx context.Context, key, material string, patterns []ui.BannerPattern, actor ui.Player) error {
	raw, err := json.Marshal(patterns)
	if err != nil {
		return fmt.Errorf("encode patterns of icon %q: %w", key, err)
	}
	if _, err := r.db.Exec(ctx, `
		INSERT INTO content.icons (icon, material, banner_patterns)
		VALUES ($1, $2, $3)
		ON CONFLICT (icon) DO UPDATE
		SET material = EXCLUDED.material,
		    banner_patterns = EXCLUDED.banner_patterns,
		    updated_at = now()`,
		key, material, raw); err != nil {
		return fmt.Errorf("set icon %q: %w", key, err)
	}
	return r.audit(ctx, key, "set", material, raw, actor)
}

// Delete resets one icon to its default. "Reset" and "row missing" are the SAME
// state: the kernel falls back to `ui.go` when the id has no row.
func (r *Repo) Delete(ctx context.Context, key string, actor ui.Player) error {
	if _, err := r.db.Exec(ctx, `DELETE FROM content.icons WHERE icon = $1`, key); err != nil {
		return fmt.Errorf("reset icon %q: %w", key, err)
	}
	return r.audit(ctx, key, "reset", "", nil, actor)
}

// ResetAll wipes EVERY override: every icon returns to the default the code
// draws. One click in the editor, not one per icon — resetting 44 ids by hand
// is exactly the chore that ends half-done.
func (r *Repo) ResetAll(ctx context.Context, actor ui.Player) error {
	if _, err := r.db.Exec(ctx, `DELETE FROM content.icons`); err != nil {
		return fmt.Errorf("reset all icons: %w", err)
	}
	return r.audit(ctx, "*", "reset_all", "", nil, actor)
}

// audit appends one trail row. Best-effort by design: the override already
// happened, and a dead audit table must not undo what the admin just applied
// — but the error is real, so it surfaces to the logs through the caller.
//
// It writes to the SINGLE journal (`source = 'app'`): an icon swap is not a row
// change the trigger can see (it writes `content.icons`, which is not audited), and
// it is not a domain event. `row_key` is the icon id, `entity` the action.
func (r *Repo) audit(ctx context.Context, key, action, material string, patterns []byte, actor ui.Player) error {
	if patterns == nil {
		patterns = []byte("[]")
	}
	if _, err := r.db.Exec(ctx, `
		INSERT INTO ops.audit_journal
			(source, entity, op, row_key, actor_uuid, actor_name, payload)
		VALUES ('app', $1, 'APP', $2, $3, $4,
		        jsonb_build_object('material', $5::text, 'banner_patterns', $6::jsonb))`,
		action, key, actor.UUID, actor.Name, material, patterns); err != nil {
		return fmt.Errorf("audit icon %q: %w", key, err)
	}
	return nil
}

// LatestChange reads the LAST audit entry of each icon: the editor lore shows
// who applied the current look and when. `reset_all` is the latest entry of
// every icon it wiped — its `*` row answers for all of them.
//
// It reads the single journal filtered by `source = 'app'`: the trigger never
// writes to `content.icons`, so every app row about an icon is one of ours.
func (r *Repo) LatestChange(ctx context.Context) (map[string]Change, error) {
	rows, err := r.db.Query(ctx, `
		SELECT DISTINCT ON (row_key) row_key, entity, actor_name, at,
		       COALESCE(payload->>'material', '')
		FROM ops.audit_journal
		WHERE source = 'app' AND entity IN ('set', 'reset', 'reset_all')
		ORDER BY row_key, at DESC, id DESC`)
	if err != nil {
		return nil, fmt.Errorf("latest icon changes: %w", err)
	}
	defer rows.Close()

	out := map[string]Change{}
	for rows.Next() {
		var c Change
		if err := rows.Scan(&c.Icon, &c.Action, &c.Actor, &c.At, &c.Material); err != nil {
			return nil, fmt.Errorf("read icon change: %w", err)
		}
		if c.Icon == "*" {
			continue // reset_all does not name one icon
		}
		out[c.Icon] = c
	}
	return out, rows.Err()
}
