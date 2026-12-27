package chestsim

// Faces is the six sides of a block, in the vocabulary Bukkit/Paper uses.
var Faces = []string{"UP", "DOWN", "NORTH", "SOUTH", "EAST", "WEST"}

// Trusted is one authorized player.
type Trusted struct {
	UUID string `json:"uuid"`
	Name string `json:"name"`
}

// Container is one locked block (chest, furnace, hopper, barrel, ...).
type Container struct {
	ID          string          `json:"id"`
	World       string          `json:"world"`
	X           int             `json:"x"`
	Y           int             `json:"y"`
	Z           int             `json:"z"`
	BlockType   string          `json:"block_type"`
	OwnerUUID   string          `json:"owner_uuid"`
	OwnerName   string          `json:"owner_name"`
	PasswordSet bool            `json:"password_set"`
	Tier        string          `json:"tier"`
	Capacity    int             `json:"capacity"`
	HopperFaces map[string]bool `json:"hopper_faces"`
	Trusted     []Trusted       `json:"trusted"`
	Items       []*string       `json:"items,omitempty"`
	CreatedAt   string          `json:"created_at,omitempty"`
}

// Coords identifies a block.
type Coords struct {
	World string `json:"world"`
	X     int    `json:"x"`
	Y     int    `json:"y"`
	Z     int    `json:"z"`
}

// ContainerKey renders the coordinates as a stable map key.
func (c Coords) Key() string {
	return c.World + ":" + itoa(c.X) + ":" + itoa(c.Y) + ":" + itoa(c.Z)
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}

// Pipe is one pipe node. Modes: DISABLED, EXTRACT, INSERT.
type Pipe struct {
	World     string `json:"world"`
	X         int    `json:"x"`
	Y         int    `json:"y"`
	Z         int    `json:"z"`
	Mode      string `json:"mode"`
	OwnerUUID string `json:"owner_uuid"`
	OwnerName string `json:"owner_name"`
}

const (
	PipeDisabled = "DISABLED"
	PipeExtract  = "EXTRACT"
	PipeInsert   = "INSERT"
)

// PlayerRef is a known player for the authorization selector.
type PlayerRef struct {
	UUID string `json:"uuid"`
	Name string `json:"name"`
}

// State is the snapshot the plugin pulls to answer interactions locally.
type State struct {
	Containers []Container `json:"containers"`
	Pipes      []Pipe      `json:"pipes"`
	Players    []PlayerRef `json:"players"`
	Tiers      []Tier      `json:"tiers"`
}

// ContainerSnapshot is what the plugin reports for pipe planning.
type ContainerSnapshot struct {
	World string  `json:"world"`
	X     int     `json:"x"`
	Y     int     `json:"y"`
	Z     int     `json:"z"`
	Slots []PItem `json:"slots"`
}

// PItem is one stack in a snapshot. Item is the plugin's opaque base64 stack.
type PItem struct {
	Item  string `json:"item"`
	Count int    `json:"count"`
}

// PipeMove is a planned atomic transfer. The plugin only applies a move if the
// source still has the stack and the destination still has room; nothing is
// removed before both checks pass.
type PipeMove struct {
	FromWorld string `json:"from_world"`
	FromX     int    `json:"from_x"`
	FromY     int    `json:"from_y"`
	FromZ     int    `json:"from_z"`
	FromSlot  int    `json:"from_slot"`
	ToWorld   string `json:"to_world"`
	ToX       int    `json:"to_x"`
	ToY       int    `json:"to_y"`
	ToZ       int    `json:"to_z"`
	ToSlot    int    `json:"to_slot"`
	Item      string `json:"item"`
	Count     int    `json:"count"`
}

// MigrationLock is one row from ChestLockLite's chest_locks table.
type MigrationLock struct {
	World         string  `json:"world"`
	X             int     `json:"x"`
	Y             int     `json:"y"`
	Z             int     `json:"z"`
	OwnerUUID     string  `json:"owner_uuid"`
	OwnerName     string  `json:"owner_name"`
	Password      *string `json:"password"`
	HopperEnabled bool    `json:"hopper_enabled"`
	BlockType     string  `json:"block_type"`
}

// MigrationTrusted is one row from ChestLockLite's trusted_players table.
type MigrationTrusted struct {
	World       string `json:"world"`
	X           int    `json:"x"`
	Y           int    `json:"y"`
	Z           int    `json:"z"`
	TrustedUUID string `json:"trusted_uuid"`
	TrustedName string `json:"trusted_name"`
}

// MigrationRequest is the full dump produced from locks.db.
type MigrationRequest struct {
	Source  string             `json:"source"`
	Locks   []MigrationLock    `json:"locks"`
	Trusted []MigrationTrusted `json:"trusted"`
}

// MigrationResult reports what was applied, for zero-loss validation.
type MigrationResult struct {
	LocksReceived   int `json:"locks_received"`
	LocksStored     int `json:"locks_stored"`
	TrustedReceived int `json:"trusted_received"`
	TrustedStored   int `json:"trusted_stored"`
	PasswordsKept   int `json:"passwords_kept"`
	HopperUnlocked  int `json:"hopper_unlocked"`
}
