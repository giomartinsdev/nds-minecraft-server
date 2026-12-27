package chestsim

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	ErrNotFound       = errors.New("container não encontrado")
	ErrForbidden      = errors.New("sem permissão")
	ErrBadRequest     = errors.New("pedido inválido")
	ErrPasswordNeeded = errors.New("senha necessária")
	ErrWrongPassword  = errors.New("senha incorreta")
)

// Service is the state owner of locks, upgraded chests, pipes and migration.
type Service struct {
	db *pgxpool.Pool
}

func New(db *pgxpool.Pool) *Service { return &Service{db: db} }

/* --------------------------------------------------------------- containers */

func (s *Service) Ensure(ctx context.Context, world string, x, y, z int, blockType, ownerUUID, ownerName, tier string) (Container, error) {
	if world == "" || ownerUUID == "" || ownerName == "" {
		return Container{}, ErrBadRequest
	}
	blockType = strings.ToUpper(strings.TrimSpace(blockType))
	if blockType == "" {
		blockType = "CHEST"
	}
	if tier == "" || !validTier(tier) {
		tier = "vanilla"
	}
	id := uuid.NewString()
	faces := "{}"
	_, err := s.db.Exec(ctx, `
		INSERT INTO csi_containers (id, world, x, y, z, block_type, owner_uuid, owner_name, tier, hopper_faces)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,'vanilla',$9::jsonb)
		ON CONFLICT (world, x, y, z) DO NOTHING`,
		id, world, x, y, z, blockType, ownerUUID, ownerName, faces)
	if err != nil {
		return Container{}, fmt.Errorf("ensure container: %w", err)
	}
	c, hash, err := s.loadContainerAt(ctx, world, x, y, z)
	if err != nil {
		return Container{}, err
	}
	_ = hash
	if tier != "vanilla" && c.Tier == "vanilla" {
		if _, err := s.SetChestTier(ctx, Coords{world, x, y, z}, ownerUUID, tier); err != nil && !errors.Is(err, ErrForbidden) && !errors.Is(err, ErrBadRequest) {
			return Container{}, err
		}
		c, _, err = s.loadContainerAt(ctx, world, x, y, z)
		if err != nil {
			return Container{}, err
		}
	}
	return c, nil
}

func (s *Service) DeleteContainer(ctx context.Context, world string, x, y, z int, actorUUID string) error {
	c, _, err := s.loadContainerAt(ctx, world, x, y, z)
	if err != nil {
		return err
	}
	if c.OwnerUUID != actorUUID {
		return ErrForbidden
	}
	_, err = s.db.Exec(ctx, `DELETE FROM csi_containers WHERE world=$1 AND x=$2 AND y=$3 AND z=$4`,
		world, x, y, z)
	return err
}

// MoveContainer rekeys an existing lock to a new coordinate without losing
// trusted players, password, tier or expanded chest contents. It is used when
// a chest becomes a double chest and its canonical (right) half changes.
func (s *Service) MoveContainer(ctx context.Context, world string, from, to Coords) (Container, error) {
	if world == "" {
		return Container{}, ErrBadRequest
	}
	if from.X == to.X && from.Y == to.Y && from.Z == to.Z {
		c, _, err := s.loadContainerAt(ctx, world, to.X, to.Y, to.Z)
		return c, err
	}
	if _, _, err := s.loadContainerAt(ctx, world, from.X, from.Y, from.Z); err != nil {
		return Container{}, err
	}
	if _, _, err := s.loadContainerAt(ctx, world, to.X, to.Y, to.Z); err == nil {
		// Target already locked: keep it, never overwrite ownership.
		c, _, err := s.loadContainerAt(ctx, world, to.X, to.Y, to.Z)
		return c, err
	} else if !errors.Is(err, ErrNotFound) {
		return Container{}, err
	}
	_, err := s.db.Exec(ctx, `
		UPDATE csi_containers
		SET x=$1, y=$2, z=$3, updated_at=now()
		WHERE world=$4 AND x=$5 AND y=$6 AND z=$7`,
		to.X, to.Y, to.Z, world, from.X, from.Y, from.Z)
	if err != nil {
		return Container{}, fmt.Errorf("move container: %w", err)
	}
	c, _, err := s.loadContainerAt(ctx, world, to.X, to.Y, to.Z)
	return c, err
}

func (s *Service) loadContainerAt(ctx context.Context, world string, x, y, z int) (Container, string, error) {
	var c Container
	var hash string
	var facesBytes []byte
	err := s.db.QueryRow(ctx, `
		SELECT id, world, x, y, z, block_type, owner_uuid, owner_name,
		       password_hash, tier, hopper_faces, created_at::text
		FROM csi_containers WHERE world=$1 AND x=$2 AND y=$3 AND z=$4`,
		world, x, y, z).Scan(
		&c.ID, &c.World, &c.X, &c.Y, &c.Z, &c.BlockType, &c.OwnerUUID, &c.OwnerName,
		&hash, &c.Tier, &facesBytes, &c.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Container{}, "", ErrNotFound
	}
	if err != nil {
		return Container{}, "", fmt.Errorf("load container: %w", err)
	}
	c.PasswordSet = hash != ""
	c.HopperFaces = decodeFaces(facesBytes)
	tier := TierByID(c.Tier)
	c.Tier = tier.ID
	c.Capacity = tier.Capacity
	c.Trusted, err = s.trustedOf(ctx, c.ID)
	if err != nil {
		return Container{}, "", err
	}
	return c, hash, nil
}

func decodeFaces(raw []byte) map[string]bool {
	out := make(map[string]bool, len(Faces))
	for _, f := range Faces {
		out[f] = false
	}
	if len(raw) > 0 {
		var m map[string]bool
		if json.Unmarshal(raw, &m) == nil {
			for k, v := range m {
				if _, ok := out[k]; ok {
					out[k] = v
				}
			}
		}
	}
	return out
}

func (s *Service) trustedOf(ctx context.Context, containerID string) ([]Trusted, error) {
	rows, err := s.db.Query(ctx, `
		SELECT player_uuid, player_name FROM csi_trusted
		WHERE container_id=$1 ORDER BY player_name`, containerID)
	if err != nil {
		return nil, fmt.Errorf("load trusted: %w", err)
	}
	defer rows.Close()
	out := make([]Trusted, 0)
	for rows.Next() {
		var t Trusted
		if err := rows.Scan(&t.UUID, &t.Name); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

/* ------------------------------------------------------------------ auth */

type AuthResult struct {
	Allowed       bool   `json:"allowed"`
	NeedsPassword bool   `json:"needs_password"`
	Role          string `json:"role"`
}

func roleFor(c Container, actorUUID string) string {
	if actorUUID == "" {
		return "none"
	}
	if actorUUID == c.OwnerUUID {
		return "owner"
	}
	for _, t := range c.Trusted {
		if t.UUID == actorUUID {
			return "trusted"
		}
	}
	return "none"
}

// Authorize decides access according to action: "open" lets owner, trusted and
// (after the password) a guest in; "break" and "manage" require owner/trusted.
// bypass is reserved for server operators opening a locked block: it grants
// read/open access with role "op" and never grants management or breaking.
func (s *Service) Authorize(ctx context.Context, world string, x, y, z int, actorUUID, action string, bypass bool) (AuthResult, Container, error) {
	c, _, err := s.loadContainerAt(ctx, world, x, y, z)
	if err != nil {
		return AuthResult{}, Container{}, err
	}
	role := roleFor(c, actorUUID)
	if bypass && (action == "" || action == "open") {
		return AuthResult{Allowed: true, Role: "op"}, c, nil
	}
	switch action {
	case "break":
		if role == "owner" || role == "trusted" {
			return AuthResult{Allowed: true, Role: role}, c, nil
		}
		return AuthResult{Role: role}, c, nil
	case "manage":
		if role == "owner" {
			return AuthResult{Allowed: true, Role: role}, c, nil
		}
		return AuthResult{Role: role}, c, nil
	default: // open
		if role == "owner" || role == "trusted" {
			return AuthResult{Allowed: true, Role: role}, c, nil
		}
		if c.PasswordSet {
			return AuthResult{Allowed: false, NeedsPassword: true, Role: "password"}, c, nil
		}
		return AuthResult{Role: "none"}, c, nil
	}
}

/* --------------------------------------------------------------- trusted */

func (s *Service) AddTrusted(ctx context.Context, world string, x, y, z int, actorUUID string, target Trusted) (Container, error) {
	c, _, err := s.loadContainerAt(ctx, world, x, y, z)
	if err != nil {
		return Container{}, err
	}
	if c.OwnerUUID != actorUUID {
		return Container{}, ErrForbidden
	}
	if target.UUID == "" || target.Name == "" {
		return Container{}, ErrBadRequest
	}
	if target.UUID == c.OwnerUUID {
		return Container{}, ErrBadRequest
	}
	_, err = s.db.Exec(ctx, `
		INSERT INTO csi_trusted (container_id, player_uuid, player_name)
		VALUES ($1,$2,$3)
		ON CONFLICT (container_id, player_uuid)
		DO UPDATE SET player_name = EXCLUDED.player_name`, c.ID, target.UUID, target.Name)
	if err != nil {
		return Container{}, fmt.Errorf("add trusted: %w", err)
	}
	c.Trusted, err = s.trustedOf(ctx, c.ID)
	return c, err
}

func (s *Service) RemoveTrusted(ctx context.Context, world string, x, y, z int, actorUUID, targetUUID string) (Container, error) {
	c, _, err := s.loadContainerAt(ctx, world, x, y, z)
	if err != nil {
		return Container{}, err
	}
	if c.OwnerUUID != actorUUID {
		return Container{}, ErrForbidden
	}
	if _, err = s.db.Exec(ctx, `DELETE FROM csi_trusted WHERE container_id=$1 AND player_uuid=$2`,
		c.ID, targetUUID); err != nil {
		return Container{}, err
	}
	c.Trusted, err = s.trustedOf(ctx, c.ID)
	return c, err
}

/* --------------------------------------------------------------- password */

func (s *Service) SetPassword(ctx context.Context, world string, x, y, z int, actorUUID, password string) error {
	c, _, err := s.loadContainerAt(ctx, world, x, y, z)
	if err != nil {
		return err
	}
	if c.OwnerUUID != actorUUID {
		return ErrForbidden
	}
	password = strings.TrimSpace(password)
	if len(password) < 3 || len(password) > 32 {
		return ErrBadRequest
	}
	hash, err := HashPassword(password)
	if err != nil {
		return err
	}
	_, err = s.db.Exec(ctx, `UPDATE csi_containers SET password_hash=$1, updated_at=now() WHERE id=$2`, hash, c.ID)
	return err
}

func (s *Service) RemovePassword(ctx context.Context, world string, x, y, z int, actorUUID string) error {
	c, _, err := s.loadContainerAt(ctx, world, x, y, z)
	if err != nil {
		return err
	}
	if c.OwnerUUID != actorUUID {
		return ErrForbidden
	}
	_, err = s.db.Exec(ctx, `UPDATE csi_containers SET password_hash='', updated_at=now() WHERE id=$1`, c.ID)
	return err
}

func (s *Service) VerifyPassword(ctx context.Context, world string, x, y, z int, password string) (AuthResult, error) {
	c, hash, err := s.loadContainerAt(ctx, world, x, y, z)
	if err != nil {
		return AuthResult{}, err
	}
	if hash == "" {
		return AuthResult{Allowed: true, Role: "open"}, nil
	}
	if !VerifyPassword(strings.TrimSpace(password), hash) {
		c.PasswordSet = true
		return AuthResult{Allowed: false, Role: "none"}, ErrWrongPassword
	}
	return AuthResult{Allowed: true, Role: "password"}, nil
}

/* ------------------------------------------------------------- hopper faces */

func (s *Service) SetHopperFace(ctx context.Context, world string, x, y, z int, actorUUID, face string, enabled *bool) (Container, error) {
	c, _, err := s.loadContainerAt(ctx, world, x, y, z)
	if err != nil {
		return Container{}, err
	}
	if c.OwnerUUID != actorUUID {
		return Container{}, ErrForbidden
	}
	face = strings.ToUpper(strings.TrimSpace(face))
	if !validFace(face) {
		return Container{}, ErrBadRequest
	}
	if enabled != nil {
		c.HopperFaces[face] = *enabled
	} else {
		c.HopperFaces[face] = !c.HopperFaces[face]
	}
	raw, _ := json.Marshal(c.HopperFaces)
	if _, err = s.db.Exec(ctx, `UPDATE csi_containers SET hopper_faces=$1::jsonb, updated_at=now() WHERE id=$2`,
		string(raw), c.ID); err != nil {
		return Container{}, err
	}
	return c, nil
}

// SetHopperFaces sets a group of faces in one transaction/update, used by the
// GUI quick actions ("destravar baixo/esquerda/direita/cima/tudo").
func (s *Service) SetHopperFaces(ctx context.Context, world string, x, y, z int, actorUUID string, faces []string, enabled bool) (Container, error) {
	c, _, err := s.loadContainerAt(ctx, world, x, y, z)
	if err != nil {
		return Container{}, err
	}
	if c.OwnerUUID != actorUUID {
		return Container{}, ErrForbidden
	}
	if len(faces) == 0 {
		return Container{}, ErrBadRequest
	}
	normalized := make([]string, 0, len(faces))
	for _, f := range faces {
		f = strings.ToUpper(strings.TrimSpace(f))
		if !validFace(f) {
			return Container{}, ErrBadRequest
		}
		normalized = append(normalized, f)
	}
	for _, f := range normalized {
		c.HopperFaces[f] = enabled
	}
	raw, _ := json.Marshal(c.HopperFaces)
	if _, err = s.db.Exec(ctx, `UPDATE csi_containers SET hopper_faces=$1::jsonb, updated_at=now() WHERE id=$2`,
		string(raw), c.ID); err != nil {
		return Container{}, err
	}
	return c, nil
}

func validFace(f string) bool {
	for _, known := range Faces {
		if known == f {
			return true
		}
	}
	return false
}

/* ------------------------------------------------------------------ chests */

func (s *Service) SetChestTier(ctx context.Context, coords Coords, actorUUID, tier string) (Container, error) {
	c, _, err := s.loadContainerAt(ctx, coords.World, coords.X, coords.Y, coords.Z)
	if err != nil {
		return Container{}, err
	}
	if c.OwnerUUID != actorUUID {
		return Container{}, ErrForbidden
	}
	tier = strings.ToLower(strings.TrimSpace(tier))
	if !validTier(tier) {
		return Container{}, ErrBadRequest
	}
	t := TierByID(tier)
	if t.Capacity < TierByID(c.Tier).Capacity {
		return Container{}, ErrBadRequest
	}
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return Container{}, err
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, `UPDATE csi_containers SET tier=$1, updated_at=now() WHERE id=$2`, tier, c.ID); err != nil {
		return Container{}, err
	}
	if _, err = tx.Exec(ctx, `
		INSERT INTO csi_chests (container_id, tier, items)
		VALUES ($1,$2,'[]'::jsonb)
		ON CONFLICT (container_id) DO UPDATE SET tier=EXCLUDED.tier, updated_at=now()`, c.ID, tier); err != nil {
		return Container{}, err
	}
	if err = tx.Commit(ctx); err != nil {
		return Container{}, err
	}
	c, _, err = s.loadContainerAt(ctx, coords.World, coords.X, coords.Y, coords.Z)
	return c, err
}

func (s *Service) GetChestItems(ctx context.Context, world string, x, y, z int, actorUUID string, bypass bool) (Container, []*string, error) {
	auth, c, err := s.Authorize(ctx, world, x, y, z, actorUUID, "open", bypass)
	if err != nil {
		return Container{}, nil, err
	}
	if !auth.Allowed {
		if auth.NeedsPassword {
			return c, nil, ErrPasswordNeeded
		}
		return c, nil, ErrForbidden
	}
	items, err := s.loadChestItems(ctx, c.ID, TierByID(c.Tier).Capacity)
	if err != nil {
		return Container{}, nil, err
	}
	return c, items, nil
}

func (s *Service) loadChestItems(ctx context.Context, containerID string, capacity int) ([]*string, error) {
	var raw []byte
	err := s.db.QueryRow(ctx, `SELECT items FROM csi_chests WHERE container_id=$1`, containerID).Scan(&raw)
	if errors.Is(err, pgx.ErrNoRows) {
		return padItems(nil, capacity), nil
	}
	if err != nil {
		return nil, fmt.Errorf("load chest items: %w", err)
	}
	var items []*string
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &items); err != nil {
			return nil, fmt.Errorf("decode chest items: %w", err)
		}
	}
	return padItems(items, capacity), nil
}

func padItems(items []*string, capacity int) []*string {
	if len(items) > capacity {
		items = items[:capacity]
	}
	for len(items) < capacity {
		items = append(items, nil)
	}
	return items
}

func (s *Service) SaveChestItems(ctx context.Context, world string, x, y, z int, actorUUID string, items []*string, bypass bool) (Container, error) {
	auth, c, err := s.Authorize(ctx, world, x, y, z, actorUUID, "open", bypass)
	if err != nil {
		return Container{}, err
	}
	if !auth.Allowed {
		if auth.NeedsPassword {
			return Container{}, ErrPasswordNeeded
		}
		return Container{}, ErrForbidden
	}
	cap := TierByID(c.Tier).Capacity
	if len(items) > cap {
		return Container{}, fmt.Errorf("%w: inventário tem %d slots, máximo %d", ErrBadRequest, len(items), cap)
	}
	padded := padItems(append([]*string(nil), items...), cap)
	raw, err := json.Marshal(padded)
	if err != nil {
		return Container{}, err
	}
	_, err = s.db.Exec(ctx, `
		INSERT INTO csi_chests (container_id, tier, items)
		VALUES ($1,$2,$3::jsonb)
		ON CONFLICT (container_id) DO UPDATE SET items=EXCLUDED.items, tier=EXCLUDED.tier, updated_at=now()`,
		c.ID, c.Tier, string(raw))
	if err != nil {
		return Container{}, fmt.Errorf("save chest items: %w", err)
	}
	return c, nil
}

func (s *Service) SaveChestItemsBySystem(ctx context.Context, world string, x, y, z int, items []*string) error {
	c, _, err := s.loadContainerAt(ctx, world, x, y, z)
	if err != nil {
		return err
	}
	cap := TierByID(c.Tier).Capacity
	padded := padItems(append([]*string(nil), items...), cap)
	raw, err := json.Marshal(padded)
	if err != nil {
		return err
	}
	_, err = s.db.Exec(ctx, `
		INSERT INTO csi_chests (container_id, tier, items)
		VALUES ($1,$2,$3::jsonb)
		ON CONFLICT (container_id) DO UPDATE SET items=EXCLUDED.items, updated_at=now()`,
		c.ID, c.Tier, string(raw))
	return err
}

/* ------------------------------------------------------------------- pipes */

func (s *Service) PlacePipe(ctx context.Context, world string, x, y, z int, ownerUUID, ownerName string) (Pipe, error) {
	if world == "" || ownerUUID == "" {
		return Pipe{}, ErrBadRequest
	}
	_, err := s.db.Exec(ctx, `
		INSERT INTO csi_pipes (world, x, y, z, mode, owner_uuid, owner_name)
		VALUES ($1,$2,$3,$4,$5,$6,$7)
		ON CONFLICT (world, x, y, z) DO NOTHING`,
		world, x, y, z, PipeDisabled, ownerUUID, ownerName)
	if err != nil {
		return Pipe{}, err
	}
	return s.loadPipe(ctx, world, x, y, z)
}

func (s *Service) loadPipe(ctx context.Context, world string, x, y, z int) (Pipe, error) {
	var p Pipe
	err := s.db.QueryRow(ctx, `
		SELECT world, x, y, z, mode, owner_uuid, owner_name FROM csi_pipes
		WHERE world=$1 AND x=$2 AND y=$3 AND z=$4`, world, x, y, z).
		Scan(&p.World, &p.X, &p.Y, &p.Z, &p.Mode, &p.OwnerUUID, &p.OwnerName)
	if errors.Is(err, pgx.ErrNoRows) {
		return Pipe{}, ErrNotFound
	}
	return p, err
}

func (s *Service) SetPipeMode(ctx context.Context, world string, x, y, z int, actorUUID, mode string) (Pipe, error) {
	p, err := s.loadPipe(ctx, world, x, y, z)
	if err != nil {
		return Pipe{}, err
	}
	if p.OwnerUUID != actorUUID {
		return Pipe{}, ErrForbidden
	}
	mode = strings.ToUpper(strings.TrimSpace(mode))
	switch mode {
	case PipeDisabled, PipeExtract, PipeInsert:
	default:
		return Pipe{}, ErrBadRequest
	}
	_, err = s.db.Exec(ctx, `UPDATE csi_pipes SET mode=$1 WHERE world=$2 AND x=$3 AND y=$4 AND z=$5`,
		mode, world, x, y, z)
	if err != nil {
		return Pipe{}, err
	}
	p.Mode = mode
	return p, nil
}

func (s *Service) DeletePipe(ctx context.Context, world string, x, y, z int, actorUUID string) error {
	p, err := s.loadPipe(ctx, world, x, y, z)
	if err != nil {
		return err
	}
	if p.OwnerUUID != actorUUID {
		return ErrForbidden
	}
	_, err = s.db.Exec(ctx, `DELETE FROM csi_pipes WHERE world=$1 AND x=$2 AND y=$3 AND z=$4`, world, x, y, z)
	return err
}

func (s *Service) PlanPipes(ctx context.Context, world string, snapshots []ContainerSnapshot) ([]PipeMove, error) {
	rows, err := s.db.Query(ctx, `SELECT world, x, y, z, mode, owner_uuid, owner_name FROM csi_pipes WHERE world=$1`, world)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var pipes []Pipe
	for rows.Next() {
		var p Pipe
		if err := rows.Scan(&p.World, &p.X, &p.Y, &p.Z, &p.Mode, &p.OwnerUUID, &p.OwnerName); err != nil {
			return nil, err
		}
		pipes = append(pipes, p)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	// Defensive: only snapshots from the requested world participate.
	filtered := make([]ContainerSnapshot, 0, len(snapshots))
	for _, s := range snapshots {
		if s.World == world {
			filtered = append(filtered, s)
		}
	}
	return PlanPipeMoves(pipes, filtered), nil
}

/* ------------------------------------------------------------------- state */

func (s *Service) State(ctx context.Context, world string) (State, error) {
	st := State{Tiers: Tiers()}
	rows, err := s.db.Query(ctx, `
		SELECT id, world, x, y, z, block_type, owner_uuid, owner_name,
		       password_hash, tier, hopper_faces, created_at::text
		FROM csi_containers
		WHERE ($1 = '' OR world = $1)
		ORDER BY world, x, y, z`, world)
	if err != nil {
		return State{}, err
	}
	containers := make([]Container, 0)
	byID := map[string]int{}
	for rows.Next() {
		var c Container
		var hash string
		var facesBytes []byte
		if err := rows.Scan(&c.ID, &c.World, &c.X, &c.Y, &c.Z, &c.BlockType,
			&c.OwnerUUID, &c.OwnerName, &hash, &c.Tier, &facesBytes, &c.CreatedAt); err != nil {
			rows.Close()
			return State{}, err
		}
		c.PasswordSet = hash != ""
		c.HopperFaces = decodeFaces(facesBytes)
		t := TierByID(c.Tier)
		c.Tier = t.ID
		c.Capacity = t.Capacity
		c.Trusted = []Trusted{}
		byID[c.ID] = len(containers)
		containers = append(containers, c)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return State{}, err
	}
	rows.Close()

	trows, err := s.db.Query(ctx, `
		SELECT container_id, player_uuid, player_name FROM csi_trusted
		WHERE container_id IN (SELECT id FROM csi_containers WHERE ($1 = '' OR world = $1))
		ORDER BY player_name`, world)
	if err != nil {
		return State{}, err
	}
	players := map[string]PlayerRef{}
	for _, c := range containers {
		players[c.OwnerUUID] = PlayerRef{UUID: c.OwnerUUID, Name: c.OwnerName}
	}
	for trows.Next() {
		var cid string
		var t Trusted
		if err := trows.Scan(&cid, &t.UUID, &t.Name); err != nil {
			trows.Close()
			return State{}, err
		}
		if idx, ok := byID[cid]; ok {
			containers[idx].Trusted = append(containers[idx].Trusted, t)
		}
		players[t.UUID] = PlayerRef{UUID: t.UUID, Name: t.Name}
	}
	if err := trows.Err(); err != nil {
		trows.Close()
		return State{}, err
	}
	trows.Close()

	// Items of upgraded chests travel with the state so pipes and the break
	// handler never have to block the main thread on a fetch.
	irows, err := s.db.Query(ctx, `
		SELECT c.id, ch.items FROM csi_containers c
		JOIN csi_chests ch ON ch.container_id = c.id
		WHERE ($1 = '' OR c.world = $1)`, world)
	if err != nil {
		return State{}, err
	}
	for irows.Next() {
		var cid string
		var raw []byte
		if err := irows.Scan(&cid, &raw); err != nil {
			irows.Close()
			return State{}, err
		}
		idx, ok := byID[cid]
		if !ok {
			continue
		}
		var items []*string
		_ = json.Unmarshal(raw, &items)
		containers[idx].Items = padItems(items, containers[idx].Capacity)
	}
	if err := irows.Err(); err != nil {
		irows.Close()
		return State{}, err
	}
	irows.Close()

	prows, err := s.db.Query(ctx, `
		SELECT world, x, y, z, mode, owner_uuid, owner_name FROM csi_pipes
		WHERE ($1 = '' OR world = $1) ORDER BY world, x, y, z`, world)
	if err != nil {
		return State{}, err
	}
	pipes := make([]Pipe, 0)
	for prows.Next() {
		var p Pipe
		if err := prows.Scan(&p.World, &p.X, &p.Y, &p.Z, &p.Mode, &p.OwnerUUID, &p.OwnerName); err != nil {
			prows.Close()
			return State{}, err
		}
		pipes = append(pipes, p)
		players[p.OwnerUUID] = PlayerRef{UUID: p.OwnerUUID, Name: p.OwnerName}
	}
	if err := prows.Err(); err != nil {
		prows.Close()
		return State{}, err
	}
	prows.Close()

	plist := make([]PlayerRef, 0, len(players))
	for _, p := range players {
		if p.UUID != "" && p.Name != "" {
			plist = append(plist, p)
		}
	}
	st.Containers = containers
	st.Pipes = pipes
	st.Players = plist
	return st, nil
}

/* --------------------------------------------------------------- migration */

func (s *Service) Migrate(ctx context.Context, req MigrationRequest) (MigrationResult, error) {
	res := MigrationResult{
		LocksReceived:   len(req.Locks),
		TrustedReceived: len(req.Trusted),
	}
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return res, err
	}
	defer tx.Rollback(ctx)

	for _, l := range req.Locks {
		if l.World == "" || l.OwnerUUID == "" || l.OwnerName == "" {
			continue
		}
		faces := make(map[string]bool, len(Faces))
		for _, f := range Faces {
			faces[f] = l.HopperEnabled
		}
		rawFaces, _ := json.Marshal(faces)
		hash := ""
		if l.Password != nil {
			hash = *l.Password
		}
		if hash != "" {
			res.PasswordsKept++
		}
		if l.HopperEnabled {
			res.HopperUnlocked++
		}
		blockType := strings.ToUpper(strings.TrimSpace(l.BlockType))
		if blockType == "" {
			blockType = "CHEST"
		}
		created := time.Now().UTC()
		_, err := tx.Exec(ctx, `
			INSERT INTO csi_containers
				(id, world, x, y, z, block_type, owner_uuid, owner_name, password_hash, tier, hopper_faces, created_at)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,'vanilla',$10::jsonb,$11)
			ON CONFLICT (world, x, y, z) DO UPDATE SET
				owner_uuid = EXCLUDED.owner_uuid,
				owner_name = EXCLUDED.owner_name,
				password_hash = CASE WHEN csi_containers.password_hash = '' THEN EXCLUDED.password_hash ELSE csi_containers.password_hash END,
				hopper_faces = EXCLUDED.hopper_faces,
				updated_at = now()`,
			uuid.NewString(), l.World, l.X, l.Y, l.Z, blockType,
			l.OwnerUUID, l.OwnerName, hash, string(rawFaces), created)
		if err != nil {
			return res, fmt.Errorf("migrate lock %s %d %d %d: %w", l.World, l.X, l.Y, l.Z, err)
		}
	}
	for _, t := range req.Trusted {
		if t.World == "" || t.TrustedUUID == "" || t.TrustedName == "" {
			continue
		}
		tag, err := tx.Exec(ctx, `
			INSERT INTO csi_trusted (container_id, player_uuid, player_name)
			SELECT id, $5, $6 FROM csi_containers WHERE world=$1 AND x=$2 AND y=$3 AND z=$4
			ON CONFLICT (container_id, player_uuid) DO NOTHING`,
			t.World, t.X, t.Y, t.Z, t.TrustedUUID, t.TrustedName)
		if err != nil {
			return res, fmt.Errorf("migrate trusted %s %d %d %d: %w", t.World, t.X, t.Y, t.Z, err)
		}
		if tag.RowsAffected() > 0 {
			res.TrustedStored++
		}
	}
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM csi_containers`).Scan(&res.LocksStored); err != nil {
		return res, err
	}
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM csi_trusted`).Scan(&res.TrustedStored); err != nil {
		return res, err
	}
	_, err = tx.Exec(ctx, `
		INSERT INTO csi_migrations (id, result) VALUES ($1, $2::jsonb)
		ON CONFLICT (id) DO UPDATE SET applied_at=now(), result=EXCLUDED.result`,
		strings.TrimSpace(req.Source), mustJSON(res))
	if err != nil {
		return res, err
	}
	if err := tx.Commit(ctx); err != nil {
		return res, err
	}
	return res, nil
}

func mustJSON(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

// Stats is used to validate the migration without trusting the HTTP response
// alone.
type Stats struct {
	Containers int `json:"containers"`
	Trusted    int `json:"trusted"`
	Passwords  int `json:"passwords"`
	HopperOn   int `json:"hopper_on"`
	TierChests int `json:"tier_chests"`
	Pipes      int `json:"pipes"`
}

func (s *Service) Stats(ctx context.Context) (Stats, error) {
	var st Stats
	err := s.db.QueryRow(ctx, `
		SELECT
			(SELECT count(*) FROM csi_containers),
			(SELECT count(*) FROM csi_trusted),
			(SELECT count(*) FROM csi_containers WHERE password_hash <> ''),
			(SELECT count(*) FROM csi_containers WHERE hopper_faces::text LIKE '%true%'),
			(SELECT count(*) FROM csi_containers WHERE tier <> 'vanilla'),
			(SELECT count(*) FROM csi_pipes)
	`).Scan(&st.Containers, &st.Trusted, &st.Passwords, &st.HopperOn, &st.TierChests, &st.Pipes)
	return st, err
}
