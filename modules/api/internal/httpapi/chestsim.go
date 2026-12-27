package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/domain/chestsim"
)

const chestSimMaxBody = 8 << 20

func decodeChestSim(w http.ResponseWriter, r *http.Request, dst any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, chestSimMaxBody)
	if err := json.NewDecoder(r.Body).Decode(dst); err != nil {
		writeErr(w, http.StatusBadRequest, "corpo JSON inválido")
		return false
	}
	return true
}

func writeChestSimErr(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, chestsim.ErrNotFound):
		writeErr(w, http.StatusNotFound, err.Error())
	case errors.Is(err, chestsim.ErrForbidden):
		writeErr(w, http.StatusForbidden, err.Error())
	case errors.Is(err, chestsim.ErrBadRequest):
		writeErr(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, chestsim.ErrPasswordNeeded):
		writeErr(w, http.StatusUnauthorized, err.Error())
	case errors.Is(err, chestsim.ErrWrongPassword):
		writeErr(w, http.StatusForbidden, "senha incorreta")
	default:
		writeErr(w, http.StatusInternalServerError, "erro interno")
	}
}

func (h *Handlers) requireChestSim(w http.ResponseWriter) bool {
	if h.ChestSim == nil {
		writeErr(w, http.StatusInternalServerError, "chestsim não configurado")
		return false
	}
	return true
}

type chestSimCoords struct {
	World string `json:"world"`
	X     int    `json:"x"`
	Y     int    `json:"y"`
	Z     int    `json:"z"`
}

func (h *Handlers) ChestSimEnsure(w http.ResponseWriter, r *http.Request) {
	if !h.requireChestSim(w) {
		return
	}
	var body struct {
		World     string `json:"world"`
		X         int    `json:"x"`
		Y         int    `json:"y"`
		Z         int    `json:"z"`
		BlockType string `json:"block_type"`
		OwnerUUID string `json:"owner_uuid"`
		OwnerName string `json:"owner_name"`
		Tier      string `json:"tier"`
	}
	if !decodeChestSim(w, r, &body) {
		return
	}
	c, err := h.ChestSim.Ensure(r.Context(), body.World, body.X, body.Y, body.Z,
		body.BlockType, body.OwnerUUID, body.OwnerName, body.Tier)
	if err != nil {
		writeChestSimErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, c)
}

func (h *Handlers) ChestSimAuthorize(w http.ResponseWriter, r *http.Request) {
	if !h.requireChestSim(w) {
		return
	}
	var body struct {
		World     string `json:"world"`
		X         int    `json:"x"`
		Y         int    `json:"y"`
		Z         int    `json:"z"`
		ActorUUID string `json:"actor_uuid"`
		Action    string `json:"action"`
		Admin     bool   `json:"admin"`
	}
	if !decodeChestSim(w, r, &body) {
		return
	}
	auth, c, err := h.ChestSim.Authorize(r.Context(), body.World, body.X, body.Y, body.Z, body.ActorUUID, body.Action, body.Admin)
	if err != nil {
		writeChestSimErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"auth": auth, "container": c})
}

func (h *Handlers) ChestSimMove(w http.ResponseWriter, r *http.Request) {
	if !h.requireChestSim(w) {
		return
	}
	var body struct {
		World string `json:"world"`
		FromX int    `json:"from_x"`
		FromY int    `json:"from_y"`
		FromZ int    `json:"from_z"`
		ToX   int    `json:"to_x"`
		ToY   int    `json:"to_y"`
		ToZ   int    `json:"to_z"`
	}
	if !decodeChestSim(w, r, &body) {
		return
	}
	c, err := h.ChestSim.MoveContainer(r.Context(), body.World,
		chestsim.Coords{X: body.FromX, Y: body.FromY, Z: body.FromZ},
		chestsim.Coords{X: body.ToX, Y: body.ToY, Z: body.ToZ})
	if err != nil {
		writeChestSimErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, c)
}

func (h *Handlers) ChestSimDelete(w http.ResponseWriter, r *http.Request) {
	if !h.requireChestSim(w) {
		return
	}
	var body struct {
		World     string `json:"world"`
		X         int    `json:"x"`
		Y         int    `json:"y"`
		Z         int    `json:"z"`
		ActorUUID string `json:"actor_uuid"`
	}
	if !decodeChestSim(w, r, &body) {
		return
	}
	if err := h.ChestSim.DeleteContainer(r.Context(), body.World, body.X, body.Y, body.Z, body.ActorUUID); err != nil {
		writeChestSimErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (h *Handlers) ChestSimTrustedAdd(w http.ResponseWriter, r *http.Request) {
	if !h.requireChestSim(w) {
		return
	}
	var body struct {
		World      string `json:"world"`
		X          int    `json:"x"`
		Y          int    `json:"y"`
		Z          int    `json:"z"`
		ActorUUID  string `json:"actor_uuid"`
		TargetUUID string `json:"target_uuid"`
		TargetName string `json:"target_name"`
	}
	if !decodeChestSim(w, r, &body) {
		return
	}
	c, err := h.ChestSim.AddTrusted(r.Context(), body.World, body.X, body.Y, body.Z,
		body.ActorUUID, chestsim.Trusted{UUID: body.TargetUUID, Name: body.TargetName})
	if err != nil {
		writeChestSimErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, c)
}

func (h *Handlers) ChestSimTrustedRemove(w http.ResponseWriter, r *http.Request) {
	if !h.requireChestSim(w) {
		return
	}
	var body struct {
		World      string `json:"world"`
		X          int    `json:"x"`
		Y          int    `json:"y"`
		Z          int    `json:"z"`
		ActorUUID  string `json:"actor_uuid"`
		TargetUUID string `json:"target_uuid"`
	}
	if !decodeChestSim(w, r, &body) {
		return
	}
	c, err := h.ChestSim.RemoveTrusted(r.Context(), body.World, body.X, body.Y, body.Z,
		body.ActorUUID, body.TargetUUID)
	if err != nil {
		writeChestSimErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, c)
}

func (h *Handlers) ChestSimPasswordSet(w http.ResponseWriter, r *http.Request) {
	if !h.requireChestSim(w) {
		return
	}
	var body struct {
		World     string `json:"world"`
		X         int    `json:"x"`
		Y         int    `json:"y"`
		Z         int    `json:"z"`
		ActorUUID string `json:"actor_uuid"`
		Password  string `json:"password"`
	}
	if !decodeChestSim(w, r, &body) {
		return
	}
	if err := h.ChestSim.SetPassword(r.Context(), body.World, body.X, body.Y, body.Z, body.ActorUUID, body.Password); err != nil {
		writeChestSimErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (h *Handlers) ChestSimPasswordRemove(w http.ResponseWriter, r *http.Request) {
	if !h.requireChestSim(w) {
		return
	}
	var body struct {
		World     string `json:"world"`
		X         int    `json:"x"`
		Y         int    `json:"y"`
		Z         int    `json:"z"`
		ActorUUID string `json:"actor_uuid"`
	}
	if !decodeChestSim(w, r, &body) {
		return
	}
	if err := h.ChestSim.RemovePassword(r.Context(), body.World, body.X, body.Y, body.Z, body.ActorUUID); err != nil {
		writeChestSimErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (h *Handlers) ChestSimPasswordVerify(w http.ResponseWriter, r *http.Request) {
	if !h.requireChestSim(w) {
		return
	}
	var body struct {
		World    string `json:"world"`
		X        int    `json:"x"`
		Y        int    `json:"y"`
		Z        int    `json:"z"`
		Password string `json:"password"`
	}
	if !decodeChestSim(w, r, &body) {
		return
	}
	auth, err := h.ChestSim.VerifyPassword(r.Context(), body.World, body.X, body.Y, body.Z, body.Password)
	if err != nil {
		writeChestSimErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, auth)
}

func (h *Handlers) ChestSimHopperFace(w http.ResponseWriter, r *http.Request) {
	if !h.requireChestSim(w) {
		return
	}
	var body struct {
		World     string `json:"world"`
		X         int    `json:"x"`
		Y         int    `json:"y"`
		Z         int    `json:"z"`
		ActorUUID string `json:"actor_uuid"`
		Face      string `json:"face"`
		Enabled   *bool  `json:"enabled"`
	}
	if !decodeChestSim(w, r, &body) {
		return
	}
	c, err := h.ChestSim.SetHopperFace(r.Context(), body.World, body.X, body.Y, body.Z,
		body.ActorUUID, body.Face, body.Enabled)
	if err != nil {
		writeChestSimErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, c)
}

func (h *Handlers) ChestSimHopperFaces(w http.ResponseWriter, r *http.Request) {
	if !h.requireChestSim(w) {
		return
	}
	var body struct {
		World     string   `json:"world"`
		X         int      `json:"x"`
		Y         int      `json:"y"`
		Z         int      `json:"z"`
		ActorUUID string   `json:"actor_uuid"`
		Faces     []string `json:"faces"`
		Enabled   bool     `json:"enabled"`
	}
	if !decodeChestSim(w, r, &body) {
		return
	}
	c, err := h.ChestSim.SetHopperFaces(r.Context(), body.World, body.X, body.Y, body.Z,
		body.ActorUUID, body.Faces, body.Enabled)
	if err != nil {
		writeChestSimErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, c)
}

func (h *Handlers) ChestSimSetTier(w http.ResponseWriter, r *http.Request) {
	if !h.requireChestSim(w) {
		return
	}
	var body struct {
		World     string `json:"world"`
		X         int    `json:"x"`
		Y         int    `json:"y"`
		Z         int    `json:"z"`
		ActorUUID string `json:"actor_uuid"`
		Tier      string `json:"tier"`
	}
	if !decodeChestSim(w, r, &body) {
		return
	}
	c, err := h.ChestSim.SetChestTier(r.Context(),
		chestsim.Coords{World: body.World, X: body.X, Y: body.Y, Z: body.Z}, body.ActorUUID, body.Tier)
	if err != nil {
		writeChestSimErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, c)
}

func (h *Handlers) ChestSimGetItems(w http.ResponseWriter, r *http.Request) {
	if !h.requireChestSim(w) {
		return
	}
	q := r.URL.Query()
	x, _ := strconv.Atoi(q.Get("x"))
	y, _ := strconv.Atoi(q.Get("y"))
	z, _ := strconv.Atoi(q.Get("z"))
	bypass := q.Get("admin") == "1" || strings.EqualFold(q.Get("admin"), "true")
	c, items, err := h.ChestSim.GetChestItems(r.Context(), q.Get("world"), x, y, z, q.Get("actor_uuid"), bypass)
	if err != nil {
		writeChestSimErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"container": c, "items": items})
}

func (h *Handlers) ChestSimSaveItems(w http.ResponseWriter, r *http.Request) {
	if !h.requireChestSim(w) {
		return
	}
	var body struct {
		World     string    `json:"world"`
		X         int       `json:"x"`
		Y         int       `json:"y"`
		Z         int       `json:"z"`
		ActorUUID string    `json:"actor_uuid"`
		Items     []*string `json:"items"`
		Admin     bool      `json:"admin"`
	}
	if !decodeChestSim(w, r, &body) {
		return
	}
	c, err := h.ChestSim.SaveChestItems(r.Context(), body.World, body.X, body.Y, body.Z, body.ActorUUID, body.Items, body.Admin)
	if err != nil {
		writeChestSimErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, c)
}

func (h *Handlers) ChestSimPipePlace(w http.ResponseWriter, r *http.Request) {
	if !h.requireChestSim(w) {
		return
	}
	var body struct {
		World     string `json:"world"`
		X         int    `json:"x"`
		Y         int    `json:"y"`
		Z         int    `json:"z"`
		OwnerUUID string `json:"owner_uuid"`
		OwnerName string `json:"owner_name"`
	}
	if !decodeChestSim(w, r, &body) {
		return
	}
	p, err := h.ChestSim.PlacePipe(r.Context(), body.World, body.X, body.Y, body.Z, body.OwnerUUID, body.OwnerName)
	if err != nil {
		writeChestSimErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, p)
}

func (h *Handlers) ChestSimPipeMode(w http.ResponseWriter, r *http.Request) {
	if !h.requireChestSim(w) {
		return
	}
	var body struct {
		World     string `json:"world"`
		X         int    `json:"x"`
		Y         int    `json:"y"`
		Z         int    `json:"z"`
		ActorUUID string `json:"actor_uuid"`
		Mode      string `json:"mode"`
	}
	if !decodeChestSim(w, r, &body) {
		return
	}
	p, err := h.ChestSim.SetPipeMode(r.Context(), body.World, body.X, body.Y, body.Z, body.ActorUUID, body.Mode)
	if err != nil {
		writeChestSimErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, p)
}

func (h *Handlers) ChestSimPipeDelete(w http.ResponseWriter, r *http.Request) {
	if !h.requireChestSim(w) {
		return
	}
	var body struct {
		World     string `json:"world"`
		X         int    `json:"x"`
		Y         int    `json:"y"`
		Z         int    `json:"z"`
		ActorUUID string `json:"actor_uuid"`
	}
	if !decodeChestSim(w, r, &body) {
		return
	}
	if err := h.ChestSim.DeletePipe(r.Context(), body.World, body.X, body.Y, body.Z, body.ActorUUID); err != nil {
		writeChestSimErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (h *Handlers) ChestSimPipePlan(w http.ResponseWriter, r *http.Request) {
	if !h.requireChestSim(w) {
		return
	}
	var body struct {
		World      string                       `json:"world"`
		Containers []chestsim.ContainerSnapshot `json:"containers"`
	}
	if !decodeChestSim(w, r, &body) {
		return
	}
	moves, err := h.ChestSim.PlanPipes(r.Context(), body.World, body.Containers)
	if err != nil {
		writeChestSimErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"moves": moves})
}

func (h *Handlers) ChestSimState(w http.ResponseWriter, r *http.Request) {
	if !h.requireChestSim(w) {
		return
	}
	state, err := h.ChestSim.State(r.Context(), strings.TrimSpace(r.URL.Query().Get("world")))
	if err != nil {
		writeChestSimErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, state)
}

func (h *Handlers) ChestSimMigrate(w http.ResponseWriter, r *http.Request) {
	if !h.requireChestSim(w) {
		return
	}
	var req chestsim.MigrationRequest
	if !decodeChestSim(w, r, &req) {
		return
	}
	res, err := h.ChestSim.Migrate(r.Context(), req)
	if err != nil {
		writeChestSimErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (h *Handlers) ChestSimStats(w http.ResponseWriter, r *http.Request) {
	if !h.requireChestSim(w) {
		return
	}
	st, err := h.ChestSim.Stats(r.Context())
	if err != nil {
		writeChestSimErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, st)
}
