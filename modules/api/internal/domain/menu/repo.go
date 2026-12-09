package menu

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/shared/errs"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/shared/pgxdb"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/shared/ui"
)

// ScreenRepo is the Postgres implementation of Store.
type ScreenRepo struct {
	db pgxdb.Querier
}

// NewScreenRepo returns the repository.
func NewScreenRepo(db pgxdb.Querier) *ScreenRepo {
	return &ScreenRepo{db: db}
}

// Screen reads a template with its static items already sorted by slot.
//
// A state-dependent renderer (an election, a voice group) calls Screen and then
// adds its heads — reading both together here would make the store know menu
// rules.
func (r *ScreenRepo) Screen(ctx context.Context, id string) (ui.Screen, []ui.Item, error) {
	var (
		screen ui.Screen
		config []byte
	)
	err := r.db.QueryRow(ctx, `
		SELECT id, title, size, renderer, config FROM screens WHERE id = $1`, id).
		Scan(&screen.ID, &screen.Title, &screen.Size, &screen.Renderer, &config)
	if errors.Is(err, pgx.ErrNoRows) {
		return ui.Screen{}, nil, errs.ErrNotFound
	}
	if err != nil {
		return ui.Screen{}, nil, fmt.Errorf("read screen %q: %w", id, err)
	}
	if len(config) > 0 {
		var parsed struct {
			CandidateSlots []int `json:"candidate_slots"`
			ListSlots      []int `json:"list_slots"`
			HeadSlot       int   `json:"head_slot"`
		}
		if err := json.Unmarshal(config, &parsed); err != nil {
			return ui.Screen{}, nil, fmt.Errorf("config of screen %q: %w", id, err)
		}
		screen.CandidateSlots = parsed.CandidateSlots
		screen.ListSlots = parsed.ListSlots
		screen.HeadSlot = parsed.HeadSlot
	}

	rows, err := r.db.Query(ctx, `
		SELECT slot, key, material, name, lore, amount, glow, banner_patterns, action
		FROM screen_items WHERE screen_id = $1 ORDER BY slot`, id)
	if err != nil {
		return ui.Screen{}, nil, fmt.Errorf("read items of screen %q: %w", id, err)
	}
	defer rows.Close()

	items := []ui.Item{}
	for rows.Next() {
		var (
			item           ui.Item
			bannerPatterns []byte
			action         []byte
		)
		if err := rows.Scan(&item.Slot, &item.Key, &item.Material, &item.Name, &item.Lore,
			&item.Amount, &item.Glow, &bannerPatterns, &action); err != nil {
			return ui.Screen{}, nil, fmt.Errorf("read item of screen %q: %w", id, err)
		}
		if len(bannerPatterns) > 0 {
			if err := json.Unmarshal(bannerPatterns, &item.BannerPatterns); err != nil {
				return ui.Screen{}, nil, fmt.Errorf("banner patterns of item %q: %w", item.Key, err)
			}
		}
		// The action is not used for rendering (the plugin returns the key, not
		// the action), but reading it now proves the JSON is valid before the
		// screen goes live.
		if len(action) > 0 {
			var parsed ui.Action
			if err := json.Unmarshal(action, &parsed); err != nil {
				return ui.Screen{}, nil, fmt.Errorf("action of item %q: %w", item.Key, err)
			}
		}
		items = append(items, item)
	}
	return screen, items, rows.Err()
}

// ItemAction reads an item's action by slot. It is the plugin's click path,
// which knows only the slot (it never read the menu from the database).
func (r *ScreenRepo) ItemAction(ctx context.Context, screenID string, slot int) (ui.Action, error) {
	return r.readAction(ctx, `
		SELECT action FROM screen_items WHERE screen_id = $1 AND slot = $2`, screenID, slot)
}

// ItemActionByKey is the same path, by `key`. It exists because client and
// server can disagree about a slot after a database edit; the key does not change.
func (r *ScreenRepo) ItemActionByKey(ctx context.Context, screenID, key string) (ui.Action, error) {
	return r.readAction(ctx, `
		SELECT action FROM screen_items WHERE screen_id = $1 AND key = $2`, screenID, key)
}

func (r *ScreenRepo) readAction(ctx context.Context, query string, args ...any) (ui.Action, error) {
	var raw []byte
	err := r.db.QueryRow(ctx, query, args...).Scan(&raw)
	if errors.Is(err, pgx.ErrNoRows) {
		return ui.Action{}, errs.ErrNotFound
	}
	if err != nil {
		return ui.Action{}, fmt.Errorf("read action %v: %w", args, err)
	}
	var action ui.Action
	if err := json.Unmarshal(raw, &action); err != nil {
		return ui.Action{}, fmt.Errorf("parse action %v: %w", args, err)
	}
	return action, nil
}
