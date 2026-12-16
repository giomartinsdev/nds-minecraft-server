// Package ndscoin owns the NDSCoin root screen: the one-time welcome bonus,
// the five daily missions and the wallet header.
//
// ## Why the missions rotate by date
//
// A fixed list becomes a chore: every player does the same five forever. The
// pool is shuffled deterministically from the server's day, so every replica
// draws the same five for everybody without storing the choice. A test can
// observe tomorrow by moving the clock; production never needs a cron.
//
// ## Why progress is a baseline, not a counter
//
// Paper already counts lifetime statistics and the API receives them with the
// request. Storing a per-player counter would mean two sources of truth and a
// missed event would make the mission lie. The baseline is the snapshot taken
// on the first online poll of the day (or, for an older plugin, when the player
// first opens the screen); progress is `now - baseline`.
package ndscoin

import (
	"time"

	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/shared/ui"
)

// Name is the module id on the switchboard and in `module_flags`.
const Name = "ndscoin"

// MainKey is the home button. The kernel hides it while the module is off.
const MainKey = "main.ndscoin"

// WelcomeAmount is the one-time bonus of a player's first join.
const WelcomeAmount int64 = 100

// MissionPrefix begins a mission row's key; the mission id travels in the rest.
const MissionPrefix = "ndscoin.mission."

// ActionClaim is the click that collects one completed mission.
const ActionClaim = "ndscoin_claim"

// Metric is the statistic a mission measures.
type Metric string

// The metrics Paper exposes and the API receives.
const (
	MetricMobs     Metric = "mobs_killed"
	MetricBlocks   Metric = "blocks_mined"
	MetricDistance Metric = "distance_cm"
	MetricPlay     Metric = "play_seconds"
	// MetricPlayers only lives in the frozen legacy table below. PvP missions
	// left the rotation because they turned the server into a scoreboard of
	// grudges; the metric stays so a claim made on a pre-cutover day still
	// measures and pays exactly what that day showed.
	MetricPlayers Metric = "players_killed"
	MetricFish    Metric = "fish_caught"
)

// Mission is one entry of the pool.
type Mission struct {
	ID       string
	Title    string
	Material string
	Metric   Metric
	Target   int64
	Reward   int64
}

// rewardCutover is the first mission day (Brazil) that draws from Pool.
//
// It exists because a nerf cannot reach backwards: a day that started with the
// old table keeps its old targets and rewards until midnight, and only the NEXT
// rotation is cheaper. MissionsFor picks the table by day, so the cut is
// atomic — no player sees half a day of each.
const rewardCutover = "2026-12-11"

// Pool is the live table: the PvP missions were replaced by fishing and every
// reward was cut to roughly 40% of the pre-nerf value. Adding a mission is
// enough to put it in circulation; the day decides when.
var Pool = []Mission{
	{ID: "matar_5", Title: "Matar 5 mobs", Material: "STONE_SWORD", Metric: MetricMobs, Target: 5, Reward: 2},
	{ID: "matar_10", Title: "Matar 10 mobs", Material: "IRON_SWORD", Metric: MetricMobs, Target: 10, Reward: 3},
	{ID: "matar_25", Title: "Matar 25 mobs", Material: "DIAMOND_SWORD", Metric: MetricMobs, Target: 25, Reward: 6},
	{ID: "matar_50", Title: "Matar 50 mobs", Material: "NETHERITE_SWORD", Metric: MetricMobs, Target: 50, Reward: 10},
	{ID: "matar_75", Title: "Matar 75 mobs", Material: "NETHERITE_SWORD", Metric: MetricMobs, Target: 75, Reward: 14},
	{ID: "minerar_10", Title: "Minerar 10 blocos", Material: "WOODEN_PICKAXE", Metric: MetricBlocks, Target: 10, Reward: 2},
	{ID: "minerar_20", Title: "Minerar 20 blocos", Material: "STONE_PICKAXE", Metric: MetricBlocks, Target: 20, Reward: 3},
	{ID: "minerar_50", Title: "Minerar 50 blocos", Material: "IRON_PICKAXE", Metric: MetricBlocks, Target: 50, Reward: 6},
	{ID: "minerar_100", Title: "Minerar 100 blocos", Material: "DIAMOND_PICKAXE", Metric: MetricBlocks, Target: 100, Reward: 10},
	{ID: "minerar_150", Title: "Minerar 150 blocos", Material: "NETHERITE_PICKAXE", Metric: MetricBlocks, Target: 150, Reward: 14},
	{ID: "andar_250", Title: "Andar 250 metros", Material: "LEATHER_BOOTS", Metric: MetricDistance, Target: 25_000, Reward: 2},
	{ID: "andar_500", Title: "Andar 500 metros", Material: "CHAINMAIL_BOOTS", Metric: MetricDistance, Target: 50_000, Reward: 3},
	{ID: "andar_1000", Title: "Andar 1 km", Material: "IRON_BOOTS", Metric: MetricDistance, Target: 100_000, Reward: 6},
	{ID: "andar_2000", Title: "Andar 2 km", Material: "DIAMOND_BOOTS", Metric: MetricDistance, Target: 200_000, Reward: 9},
	{ID: "jogar_5", Title: "Jogar 5 minutos", Material: "CLOCK", Metric: MetricPlay, Target: 300, Reward: 1},
	{ID: "jogar_15", Title: "Jogar 15 minutos", Material: "CLOCK", Metric: MetricPlay, Target: 900, Reward: 2},
	{ID: "jogar_30", Title: "Jogar 30 minutos", Material: "CLOCK", Metric: MetricPlay, Target: 1_800, Reward: 4},
	{ID: "jogar_60", Title: "Jogar 1 hora", Material: "CLOCK", Metric: MetricPlay, Target: 3_600, Reward: 7},
	{ID: "pescar_5", Title: "Pescar 5 peixes", Material: "FISHING_ROD", Metric: MetricFish, Target: 5, Reward: 2},
	{ID: "pescar_10", Title: "Pescar 10 peixes", Material: "COD", Metric: MetricFish, Target: 10, Reward: 3},
	{ID: "pescar_25", Title: "Pescar 25 peixes", Material: "SALMON", Metric: MetricFish, Target: 25, Reward: 6},
	{ID: "pescar_50", Title: "Pescar 50 peixes", Material: "TROPICAL_FISH", Metric: MetricFish, Target: 50, Reward: 10},
	{ID: "pescar_75", Title: "Pescar 75 peixes", Material: "PUFFERFISH", Metric: MetricFish, Target: 75, Reward: 14},
}

// legacyPool is the table that was live before rewardCutover, frozen on
// purpose. A mission day that started under it must end under it: the same five
// missions, the same targets, the same rewards — including the PvP rows.
//
// It can be deleted once no replica can answer for a day before the cutover
// (the cutover itself already guarantees new days never touch it).
var legacyPool = []Mission{
	{ID: "matar_5", Title: "Matar 5 mobs", Material: "STONE_SWORD", Metric: MetricMobs, Target: 5, Reward: 4},
	{ID: "matar_10", Title: "Matar 10 mobs", Material: "IRON_SWORD", Metric: MetricMobs, Target: 10, Reward: 8},
	{ID: "matar_25", Title: "Matar 25 mobs", Material: "DIAMOND_SWORD", Metric: MetricMobs, Target: 25, Reward: 15},
	{ID: "matar_50", Title: "Matar 50 mobs", Material: "NETHERITE_SWORD", Metric: MetricMobs, Target: 50, Reward: 25},
	{ID: "matar_75", Title: "Matar 75 mobs", Material: "NETHERITE_SWORD", Metric: MetricMobs, Target: 75, Reward: 35},
	{ID: "minerar_10", Title: "Minerar 10 blocos", Material: "WOODEN_PICKAXE", Metric: MetricBlocks, Target: 10, Reward: 4},
	{ID: "minerar_20", Title: "Minerar 20 blocos", Material: "STONE_PICKAXE", Metric: MetricBlocks, Target: 20, Reward: 8},
	{ID: "minerar_50", Title: "Minerar 50 blocos", Material: "IRON_PICKAXE", Metric: MetricBlocks, Target: 50, Reward: 15},
	{ID: "minerar_100", Title: "Minerar 100 blocos", Material: "DIAMOND_PICKAXE", Metric: MetricBlocks, Target: 100, Reward: 25},
	{ID: "minerar_150", Title: "Minerar 150 blocos", Material: "NETHERITE_PICKAXE", Metric: MetricBlocks, Target: 150, Reward: 35},
	{ID: "andar_250", Title: "Andar 250 metros", Material: "LEATHER_BOOTS", Metric: MetricDistance, Target: 25_000, Reward: 4},
	{ID: "andar_500", Title: "Andar 500 metros", Material: "CHAINMAIL_BOOTS", Metric: MetricDistance, Target: 50_000, Reward: 8},
	{ID: "andar_1000", Title: "Andar 1 km", Material: "IRON_BOOTS", Metric: MetricDistance, Target: 100_000, Reward: 14},
	{ID: "andar_2000", Title: "Andar 2 km", Material: "DIAMOND_BOOTS", Metric: MetricDistance, Target: 200_000, Reward: 22},
	{ID: "jogar_5", Title: "Jogar 5 minutos", Material: "CLOCK", Metric: MetricPlay, Target: 300, Reward: 3},
	{ID: "jogar_15", Title: "Jogar 15 minutos", Material: "CLOCK", Metric: MetricPlay, Target: 900, Reward: 6},
	{ID: "jogar_30", Title: "Jogar 30 minutos", Material: "CLOCK", Metric: MetricPlay, Target: 1_800, Reward: 10},
	{ID: "jogar_60", Title: "Jogar 1 hora", Material: "CLOCK", Metric: MetricPlay, Target: 3_600, Reward: 18},
	{ID: "pvp_1", Title: "Matar 1 jogador", Material: "IRON_SWORD", Metric: MetricPlayers, Target: 1, Reward: 20},
	{ID: "pvp_2", Title: "Matar 2 jogadores", Material: "NETHERITE_SWORD", Metric: MetricPlayers, Target: 2, Reward: 35},
}

// DailyMissions is how many the screen shows per day.
const DailyMissions = 5

// MissionsFor returns the day's five missions, in display order.
//
// The order is a hash of (day, mission id), so it is stable for every replica
// and every request of the same day without a stored row. Sorting instead of
// relying on `rand.Shuffle` keeps the choice independent of the Go version.
//
// ## Why a metric is picked at most twice
//
// The pure hash order is fair over the entire pool, but any five entries can be
// five mining targets — a day of chores instead of a day of missions. Capping
// each metric at two keeps the hash as the source of WHICH missions and uses
// the cap only as a filter, so every day still shows at least three different
// kinds of work.
func MissionsFor(now time.Time) []Mission {
	day := now.In(location()).Format("2006-01-02")
	table := tableFor(day)
	ranked := make([]Mission, len(table))
	copy(ranked, table)
	score := make(map[string]uint64, len(ranked))
	for _, mission := range ranked {
		score[mission.ID] = hash(day + ":" + mission.ID)
	}
	sortMissions(ranked, score)

	picked := make([]Mission, 0, DailyMissions)
	perMetric := make(map[Metric]int, len(ranked))
	for _, mission := range ranked {
		if perMetric[mission.Metric] >= 2 {
			continue
		}
		picked = append(picked, mission)
		perMetric[mission.Metric]++
		if len(picked) == DailyMissions {
			break
		}
	}
	return picked
}

// Day is the server's mission day for an instant. It is the same timezone the
// rest of the menu uses, so "today" means the same thing everywhere — the
// screen, the claims and the live feed cannot disagree about midnight.
func Day(now time.Time) string {
	return now.In(location()).Format("2006-01-02")
}

// MissionByID finds a mission in the table that was live on `day`, whether or
// not it is today's. That is what a stale click needs: a mission drawn before
// midnight must still be measured and paid with the numbers the screen showed.
func MissionByID(day, id string) (Mission, bool) {
	for _, mission := range tableFor(day) {
		if mission.ID == id {
			return mission, true
		}
	}
	return Mission{}, false
}

// tableFor picks the mission table of a day. ISO dates compare as strings, and
// the cutover is a single date: every day before it keeps the frozen table, so a
// nerf never reaches backwards into a day that already started.
func tableFor(day string) []Mission {
	if day < rewardCutover {
		return legacyPool
	}
	return Pool
}

// location is the server's day. It is the same timezone the rest of the menu
// uses, so "today" means the same thing everywhere.
func location() *time.Location { return ui.Brazil }

// hash is FNV-1a over the day and the mission id. A cryptographic hash buys
// nothing here: the value only orders a public list.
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

// sortMissions orders by hash, then by id, so two equal hashes still have one
// deterministic answer. Insertion sort keeps the package dependency-free and
// the pool is twenty entries.
func sortMissions(missions []Mission, score map[string]uint64) {
	for i := 1; i < len(missions); i++ {
		current := missions[i]
		j := i - 1
		for j >= 0 && less(score, current, missions[j]) {
			missions[j+1] = missions[j]
			j--
		}
		missions[j+1] = current
	}
}

func less(score map[string]uint64, a, b Mission) bool {
	if score[a.ID] != score[b.ID] {
		return score[a.ID] < score[b.ID]
	}
	return a.ID < b.ID
}
