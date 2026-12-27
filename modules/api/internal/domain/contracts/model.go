// Package contracts owns the daily NPC contracts: three rotating jobs offered
// by the villager, one active contract per player per day, paid in NDSCoins.
//
// ## Why three rotating contracts
//
// Like the NDSCoin daily missions, a fixed list becomes a chore. The three
// contracts of a day are drawn deterministically from a mixed pool (stat
// objectives and item deliveries) using a hash of the server's day, so every
// replica draws the same three without storing the choice.
//
// ## Why one contract per player per day
//
// The player chooses WHICH of the three contracts to take; the primary key
// (player_uuid, claim_date) in `contract_accepts` makes "one active contract"
// a database rule, not a check that two simultaneous clicks can race past.
package contracts

import (
	"time"

	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/shared/ui"
)

// Name is the module id on the switchboard and in `module_flags`.
const Name = "contracts"

// ContractPrefix begins a contract row's key; the contract id travels in the rest.
const ContractPrefix = "contracts.contract."

// ActionSelect accepts a contract or claims the active one.
const ActionSelect = "contracts_select"

// ContractChestScreen is the base screen id the temporary delivery chest sends
// back on confirm/cancel; the contract id travels as the slug.
const ContractChestScreen = "contracts_chest"

// ContractChestConfirmKey and ContractChestCancelKey are the two control keys
// of the delivery chest.
const (
	ContractChestConfirmKey = "contracts_chest.confirm"
	ContractChestCancelKey  = "contracts_chest.cancel"
)

// ActionChestConfirm and ActionChestCancel handle the temporary chest controls.
const (
	ActionChestConfirm = "contracts_chest_confirm"
	ActionChestCancel  = "contracts_chest_cancel"
)

// Kind is what completing a contract requires.
type Kind string

// The two kinds of contract.
const (
	// KindStat measures a Paper statistic since the day's baseline.
	KindStat Kind = "stat"
	// KindDelivery asks for items deposited in a temporary chest.
	KindDelivery Kind = "delivery"
)

// Metric is the statistic a stat contract measures.
type Metric string

// The metrics the plugin exposes and the API receives.
const (
	MetricMobs     Metric = "mobs_killed"
	MetricBlocks   Metric = "blocks_mined"
	MetricDistance Metric = "distance_cm"
	MetricPlay     Metric = "play_seconds"
	MetricFish     Metric = "fish_caught"
)

// Contract is one entry of the pool (or of the day's rotation).
type Contract struct {
	ID       string
	Title    string
	Material string
	Kind     Kind
	// Metric and Target are used by KindStat.
	Metric Metric
	Target int64
	// ItemMaterial, ItemName and Quantity are used by KindDelivery.
	ItemMaterial string
	ItemName     string
	Quantity     int
	// Reward is the NDSCoins paid on completion (15 to 60 by difficulty).
	Reward int64
}

// Pool is the live table. Adding a contract is enough to put it in rotation;
// the day decides when. Rewards follow difficulty and stay inside 15..60.
var Pool = []Contract{
	// ---------------------------------------------------------- stat contracts
	{ID: "matar_30", Title: "Matar 30 mobs", Material: "STONE_SWORD",
		Kind: KindStat, Metric: MetricMobs, Target: 30, Reward: 18},
	{ID: "matar_60", Title: "Matar 60 mobs", Material: "IRON_SWORD",
		Kind: KindStat, Metric: MetricMobs, Target: 60, Reward: 30},
	{ID: "matar_120", Title: "Matar 120 mobs", Material: "NETHERITE_SWORD",
		Kind: KindStat, Metric: MetricMobs, Target: 120, Reward: 50},
	{ID: "minerar_120", Title: "Minerar 120 blocos", Material: "STONE_PICKAXE",
		Kind: KindStat, Metric: MetricBlocks, Target: 120, Reward: 18},
	{ID: "minerar_250", Title: "Minerar 250 blocos", Material: "IRON_PICKAXE",
		Kind: KindStat, Metric: MetricBlocks, Target: 250, Reward: 30},
	{ID: "minerar_500", Title: "Minerar 500 blocos", Material: "DIAMOND_PICKAXE",
		Kind: KindStat, Metric: MetricBlocks, Target: 500, Reward: 55},
	{ID: "pescar_15", Title: "Pescar 15 peixes", Material: "FISHING_ROD",
		Kind: KindStat, Metric: MetricFish, Target: 15, Reward: 18},
	{ID: "pescar_30", Title: "Pescar 30 peixes", Material: "COD",
		Kind: KindStat, Metric: MetricFish, Target: 30, Reward: 28},
	{ID: "pescar_60", Title: "Pescar 60 peixes", Material: "SALMON",
		Kind: KindStat, Metric: MetricFish, Target: 60, Reward: 50},
	{ID: "andar_1500", Title: "Andar 1,5 km", Material: "LEATHER_BOOTS",
		Kind: KindStat, Metric: MetricDistance, Target: 150_000, Reward: 15},
	{ID: "andar_3000", Title: "Andar 3 km", Material: "IRON_BOOTS",
		Kind: KindStat, Metric: MetricDistance, Target: 300_000, Reward: 28},
	{ID: "andar_6000", Title: "Andar 6 km", Material: "DIAMOND_BOOTS",
		Kind: KindStat, Metric: MetricDistance, Target: 600_000, Reward: 50},
	{ID: "jogar_45", Title: "Jogar 45 minutos", Material: "CLOCK",
		Kind: KindStat, Metric: MetricPlay, Target: 2_700, Reward: 15},
	{ID: "jogar_60", Title: "Jogar 1 hora", Material: "CLOCK",
		Kind: KindStat, Metric: MetricPlay, Target: 3_600, Reward: 25},
	{ID: "jogar_120", Title: "Jogar 2 horas", Material: "CLOCK",
		Kind: KindStat, Metric: MetricPlay, Target: 7_200, Reward: 45},

	// ------------------------------------------------------ delivery contracts
	{ID: "entregar_trigo", Title: "Entregar 64 trigo", Material: "WHEAT",
		Kind: KindDelivery, ItemMaterial: "WHEAT", ItemName: "Trigo", Quantity: 64, Reward: 16},
	{ID: "entregar_carvao", Title: "Entregar 32 carvão", Material: "COAL",
		Kind: KindDelivery, ItemMaterial: "COAL", ItemName: "Carvão", Quantity: 32, Reward: 18},
	{ID: "entregar_ferro", Title: "Entregar 16 barras de ferro", Material: "IRON_INGOT",
		Kind: KindDelivery, ItemMaterial: "IRON_INGOT", ItemName: "Barra de ferro", Quantity: 16, Reward: 22},
	{ID: "entregar_ouro", Title: "Entregar 24 barras de ouro", Material: "GOLD_INGOT",
		Kind: KindDelivery, ItemMaterial: "GOLD_INGOT", ItemName: "Barra de ouro", Quantity: 24, Reward: 30},
	{ID: "entregar_esmeralda", Title: "Entregar 16 esmeraldas", Material: "EMERALD",
		Kind: KindDelivery, ItemMaterial: "EMERALD", ItemName: "Esmeralda", Quantity: 16, Reward: 32},
	{ID: "entregar_diamante", Title: "Entregar 2 diamantes", Material: "DIAMOND",
		Kind: KindDelivery, ItemMaterial: "DIAMOND", ItemName: "Diamante", Quantity: 2, Reward: 40},
	{ID: "entregar_obsidiana", Title: "Entregar 32 obsidianas", Material: "OBSIDIAN",
		Kind: KindDelivery, ItemMaterial: "OBSIDIAN", ItemName: "Obsidiana", Quantity: 32, Reward: 50},
	{ID: "entregar_esmeralda_32", Title: "Entregar 32 esmeraldas", Material: "EMERALD",
		Kind: KindDelivery, ItemMaterial: "EMERALD", ItemName: "Esmeralda", Quantity: 32, Reward: 55},
}

// DailyContracts is how many the village offers per day.
const DailyContracts = 3

// ContractsFor returns the day's three contracts, in display order.
//
// One stat contract and one delivery contract are always present; the third is
// the highest-ranked remaining entry. That keeps every day varied between the
// two styles of work while the hash still decides WHICH entries and in what
// order. The result is stable for every replica and every request of the day.
func ContractsFor(now time.Time) []Contract {
	day := Day(now)
	ranked := make([]Contract, len(Pool))
	copy(ranked, Pool)
	score := make(map[string]uint64, len(ranked))
	for _, contract := range ranked {
		score[contract.ID] = hash(day + ":" + contract.ID)
	}
	sortContracts(ranked, score)

	picked := make([]Contract, 0, DailyContracts+1)
	seen := make(map[string]bool, DailyContracts+1)
	add := func(contract Contract) {
		if len(picked) >= DailyContracts || seen[contract.ID] {
			return
		}
		seen[contract.ID] = true
		picked = append(picked, contract)
	}
	// First of each kind in hash order, then fill from the overall ranking.
	for _, contract := range ranked {
		if contract.Kind == KindStat {
			add(contract)
			break
		}
	}
	for _, contract := range ranked {
		if contract.Kind == KindDelivery {
			add(contract)
			break
		}
	}
	for _, contract := range ranked {
		add(contract)
	}
	return picked
}

// Day is the server's contract day for an instant (Brazil midnight).
func Day(now time.Time) string {
	return now.In(ui.Brazil).Format("2006-01-02")
}

// ContractByID finds a contract in the pool, whether or not it is today's. The
// caller decides availability with ContractForDay.
func ContractByID(id string) (Contract, bool) {
	for _, contract := range Pool {
		if contract.ID == id {
			return contract, true
		}
	}
	return Contract{}, false
}

// ContractForDay returns the contract with this id if it belongs to the day's
// rotation. A stale click for yesterday's contract must not be accepted today.
func ContractForDay(now time.Time, id string) (Contract, bool) {
	for _, contract := range ContractsFor(now) {
		if contract.ID == id {
			return contract, true
		}
	}
	return Contract{}, false
}

// Objective is the player-facing line describing what completes the contract.
func (c Contract) Objective() string {
	if c.Kind == KindDelivery {
		return "Entregar " + formatThousands(int64(c.Quantity)) + "x " + c.ItemName
	}
	switch c.Metric {
	case MetricMobs:
		return "Matar " + formatThousands(c.Target) + " mobs"
	case MetricBlocks:
		return "Minerar " + formatThousands(c.Target) + " blocos"
	case MetricDistance:
		return "Andar " + formatDistance(c.Target)
	case MetricPlay:
		return "Jogar " + formatMinutes(c.Target)
	case MetricFish:
		return "Pescar " + formatThousands(c.Target) + " peixes"
	}
	return c.Title
}

// hash is FNV-1a over the day and the contract id. The value only orders a
// public list, so a cryptographic hash would buy nothing.
func hash(value string) uint64 {
	const offset = 14695981039346656037
	const prime = 1099511628211
	sum := uint64(offset)
	for i := 0; i < len(value); i++ {
		sum ^= uint64(value[i])
		sum *= prime
	}
	return sum
}

// sortContracts orders by hash, then by id, so equal hashes still have one
// deterministic answer.
func sortContracts(list []Contract, score map[string]uint64) {
	for i := 1; i < len(list); i++ {
		current := list[i]
		j := i - 1
		for j >= 0 && less(score, current, list[j]) {
			list[j+1] = list[j]
			j--
		}
		list[j+1] = current
	}
}

func less(score map[string]uint64, a, b Contract) bool {
	if score[a.ID] != score[b.ID] {
		return score[a.ID] < score[b.ID]
	}
	return a.ID < b.ID
}

func formatThousands(value int64) string {
	return ui.AddThousands(int(value))
}

func formatDistance(cm int64) string {
	if cm >= 100_000 && cm%100_000 == 0 {
		return formatThousands(cm/100_000) + " km"
	}
	return formatThousands(cm/100) + " m"
}

func formatMinutes(seconds int64) string {
	if seconds%3600 == 0 {
		hours := seconds / 3600
		if hours == 1 {
			return "1 hora"
		}
		return formatThousands(hours) + " horas"
	}
	return formatThousands(seconds/60) + " minutos"
}
