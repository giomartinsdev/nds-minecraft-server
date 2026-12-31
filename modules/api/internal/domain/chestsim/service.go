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

// Service is the state owner of locks and migration.
type Service struct {
	db *pgxpool.Pool
}

func New(db *pgxpool.Pool) *Service { return &Service{db: db} }

/* --------------------------------------------------------------- containers */

func (s *Service) Ensure(ctx context.Context, world string, x, y, z int, blockType, ownerUUID, ownerName string) (Container, error) {
	if world == "" || ownerUUID == "" || ownerName == "" {
		return Container{}, ErrBadRequest
	}
	blockType = strings.ToUpper(strings.TrimSpace(blockType))
	if blockType == "" {
		blockType = "CHEST"
	}
	id := uuid.NewString()
	faces := "{}"
	_, err := s.db.Exec(ctx, `
		INSERT INTO storage.chests (id, world, x, y, z, block_type, owner_uuid, owner_name, hopper_faces)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9::jsonb)
		ON CONFLICT (world, x, y, z) DO NOTHING`,
		id, world, x, y, z, blockType, ownerUUID, ownerName, faces)
	if err != nil {
		return Container{}, fmt.Errorf("ensure container: %w", err)
	}
	c, _, err := s.loadContainerAt(ctx, world, x, y, z)
	if err != nil {
		return Container{}, err
	}
	return c, nil
}

func (s *Service) DeleteContainer(ctx context.Context, world string, x, y, z int, actorUUID string) error {
	c, _, err := s.loadContainerAt(ctx, world, x, y, z)
	if err != nil {
		return err
	}
	role := roleFor(c, actorUUID)
	if role != "owner" && role != "trusted" {
		return ErrForbidden
	}
	_, err = s.db.Exec(ctx, `DELETE FROM storage.chests WHERE world=$1 AND x=$2 AND y=$3 AND z=$4`,
		world, x, y, z)
	return err
}

// MoveContainer rekeys an existing lock to a new coordinate without losing
// trusted players or password. It is used when a chest becomes a double chest
// and its canonical (right) half changes.
func (s *Service) MoveContainer(ctx context.Context, world string, from, to Coords) (Container, error) {
	if world == "" {
		return Container{}, ErrBadRequest
	}
	if from.X == to.X && from.Y == to.Y && from.Z == to.Z {
		c, _, err := s.loadContainerAt(ctx, world, to.X, to.Y, to.Z)
		if err != nil {
			return Container{}, err
		}
		return c, nil
	}
	if _, _, err := s.loadContainerAt(ctx, world, from.X, from.Y, from.Z); err != nil {
		return Container{}, err
	}
	if _, _, err := s.loadContainerAt(ctx, world, to.X, to.Y, to.Z); err == nil {
		// Target already locked: keep it, never overwrite ownership.
		c, _, err := s.loadContainerAt(ctx, world, to.X, to.Y, to.Z)
		if err != nil {
			return Container{}, err
		}
		return c, nil
	} else if !errors.Is(err, ErrNotFound) {
		return Container{}, err
	}
	_, err := s.db.Exec(ctx, `
		UPDATE storage.chests
		SET x=$1, y=$2, z=$3, updated_at=now()
		WHERE world=$4 AND x=$5 AND y=$6 AND z=$7`,
		to.X, to.Y, to.Z, world, from.X, from.Y, from.Z)
	if err != nil {
		return Container{}, fmt.Errorf("move container: %w", err)
	}
	c, _, err := s.loadContainerAt(ctx, world, to.X, to.Y, to.Z)
	if err != nil {
		return Container{}, err
	}
	return c, nil
}

func (s *Service) loadContainerAt(ctx context.Context, world string, x, y, z int) (Container, string, error) {
	var c Container
	var hash string
	var facesBytes []byte
	err := s.db.QueryRow(ctx, `
		SELECT id, world, x, y, z, block_type, owner_uuid, owner_name,
		       password_hash, hopper_faces, created_at::text
		FROM storage.chests WHERE world=$1 AND x=$2 AND y=$3 AND z=$4`,
		world, x, y, z).Scan(
		&c.ID, &c.World, &c.X, &c.Y, &c.Z, &c.BlockType, &c.OwnerUUID, &c.OwnerName,
		&hash, &facesBytes, &c.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Container{}, "", ErrNotFound
	}
	if err != nil {
		return Container{}, "", fmt.Errorf("load container: %w", err)
	}
	c.PasswordSet = hash != ""
	c.HopperFaces = decodeFaces(facesBytes)
	c.Trusted, err = s.trustedOf(ctx, c.ID)
	if err != nil {
		return Container{}, "", err
	}
	c.PasswordAccess, err = s.passwordAccessOf(ctx, c.ID)
	if err != nil {
		return Container{}, "", err
	}
	return c, hash, nil
}

func (s *Service) passwordAccessOf(ctx context.Context, containerID string) ([]string, error) {
	rows, err := s.db.Query(ctx, `
		SELECT player_uuid FROM storage.chest_passwords
		WHERE container_id=$1 ORDER BY player_uuid`, containerID)
	if err != nil {
		return nil, fmt.Errorf("load password access: %w", err)
	}
	defer rows.Close()
	out := make([]string, 0)
	for rows.Next() {
		var u string
		if err := rows.Scan(&u); err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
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
		SELECT player_uuid, player_name FROM storage.chest_trusted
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
			for _, u := range c.PasswordAccess {
				if u == actorUUID {
					return AuthResult{Allowed: true, Role: "password"}, c, nil
				}
			}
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
		INSERT INTO storage.chest_trusted (container_id, player_uuid, player_name)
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
	if _, err = s.db.Exec(ctx, `DELETE FROM storage.chest_trusted WHERE container_id=$1 AND player_uuid=$2`,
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
	if _, err = s.db.Exec(ctx, `UPDATE storage.chests SET password_hash=$1, updated_at=now() WHERE id=$2`, hash, c.ID); err != nil {
		return err
	}
	_, err = s.db.Exec(ctx, `DELETE FROM storage.chest_passwords WHERE container_id=$1`, c.ID)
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
	if _, err = s.db.Exec(ctx, `UPDATE storage.chests SET password_hash='', updated_at=now() WHERE id=$1`, c.ID); err != nil {
		return err
	}
	_, err = s.db.Exec(ctx, `DELETE FROM storage.chest_passwords WHERE container_id=$1`, c.ID)
	return err
}

func (s *Service) VerifyPassword(ctx context.Context, world string, x, y, z int, actorUUID, password string) (AuthResult, error) {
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
	if actorUUID != "" {
		if _, err := s.db.Exec(ctx, `
			INSERT INTO storage.chest_passwords (container_id, player_uuid)
			VALUES ($1,$2) ON CONFLICT DO NOTHING`, c.ID, actorUUID); err != nil {
			return AuthResult{}, fmt.Errorf("grant password access: %w", err)
		}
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
	if _, err = s.db.Exec(ctx, `UPDATE storage.chests SET hopper_faces=$1::jsonb, updated_at=now() WHERE id=$2`,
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
	if _, err = s.db.Exec(ctx, `UPDATE storage.chests SET hopper_faces=$1::jsonb, updated_at=now() WHERE id=$2`,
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

/* ------------------------------------------------------------------- state */

func (s *Service) State(ctx context.Context, world string) (State, error) {
	st := State{}
	rows, err := s.db.Query(ctx, `
		SELECT id, world, x, y, z, block_type, owner_uuid, owner_name,
		       password_hash, hopper_faces, created_at::text
		FROM storage.chests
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
			&c.OwnerUUID, &c.OwnerName, &hash, &facesBytes, &c.CreatedAt); err != nil {
			rows.Close()
			return State{}, err
		}
		c.PasswordSet = hash != ""
		c.HopperFaces = decodeFaces(facesBytes)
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
		SELECT container_id, player_uuid, player_name FROM storage.chest_trusted
		WHERE container_id IN (SELECT id FROM storage.chests WHERE ($1 = '' OR world = $1))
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

	arows, err := s.db.Query(ctx, `
		SELECT container_id, player_uuid FROM storage.chest_passwords
		WHERE container_id IN (SELECT id FROM storage.chests WHERE ($1 = '' OR world = $1))
		ORDER BY player_uuid`, world)
	if err != nil {
		return State{}, err
	}
	for _, c := range containers {
		containers[byID[c.ID]].PasswordAccess = []string{}
	}
	for arows.Next() {
		var cid, pu string
		if err := arows.Scan(&cid, &pu); err != nil {
			arows.Close()
			return State{}, err
		}
		if idx, ok := byID[cid]; ok {
			containers[idx].PasswordAccess = append(containers[idx].PasswordAccess, pu)
		}
	}
	if err := arows.Err(); err != nil {
		arows.Close()
		return State{}, err
	}
	arows.Close()

	plist := make([]PlayerRef, 0, len(players))
	for _, p := range players {
		if p.UUID != "" && p.Name != "" {
			plist = append(plist, p)
		}
	}
	st.Containers = containers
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
			INSERT INTO storage.chests
				(id, world, x, y, z, block_type, owner_uuid, owner_name, password_hash, hopper_faces, created_at)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10::jsonb,$11)
			ON CONFLICT (world, x, y, z) DO UPDATE SET
				owner_uuid = EXCLUDED.owner_uuid,
				owner_name = EXCLUDED.owner_name,
				password_hash = CASE WHEN storage.chests.password_hash = '' THEN EXCLUDED.password_hash ELSE storage.chests.password_hash END,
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
			INSERT INTO storage.chest_trusted (container_id, player_uuid, player_name)
			SELECT id, $5, $6 FROM storage.chests WHERE world=$1 AND x=$2 AND y=$3 AND z=$4
			ON CONFLICT (container_id, player_uuid) DO NOTHING`,
			t.World, t.X, t.Y, t.Z, t.TrustedUUID, t.TrustedName)
		if err != nil {
			return res, fmt.Errorf("migrate trusted %s %d %d %d: %w", t.World, t.X, t.Y, t.Z, err)
		}
		if tag.RowsAffected() > 0 {
			res.TrustedStored++
		}
	}
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM storage.chests`).Scan(&res.LocksStored); err != nil {
		return res, err
	}
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM storage.chest_trusted`).Scan(&res.TrustedStored); err != nil {
		return res, err
	}
	_, err = tx.Exec(ctx, `
		INSERT INTO storage.chest_migrations (id, result) VALUES ($1, $2::jsonb)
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
}

func (s *Service) Stats(ctx context.Context) (Stats, error) {
	var st Stats
	err := s.db.QueryRow(ctx, `
		SELECT
			(SELECT count(*) FROM storage.chests),
			(SELECT count(*) FROM storage.chest_trusted),
			(SELECT count(*) FROM storage.chests WHERE password_hash <> ''),
			(SELECT count(*) FROM storage.chests WHERE hopper_faces::text LIKE '%true%')
	`).Scan(&st.Containers, &st.Trusted, &st.Passwords, &st.HopperOn)
	return st, err
}
