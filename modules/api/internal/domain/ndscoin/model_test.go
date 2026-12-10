package ndscoin

import (
	"testing"
	"time"

	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/shared/ui"
)

// TestMissionsForAlwaysVaries is the guard against a day of five mining chores.
// The rotation is deterministic, so sweeping a full year catches every pattern
// the hash can produce — not just the day the test happens to run.
func TestMissionsForAlwaysVaries(t *testing.T) {
	// Both tables are swept: the legacy one still answers days before the
	// cutover, and the current one answers everything from it onwards.
	starts := []time.Time{
		time.Date(2026, time.January, 1, 12, 0, 0, 0, location()),
		time.Date(2026, time.December, 11, 12, 0, 0, 0, location()),
	}
	for _, start := range starts {
		sweepRotation(t, start)
	}
}

func sweepRotation(t *testing.T, start time.Time) {
	t.Helper()
	for day := 0; day < 365; day++ {
		now := start.AddDate(0, 0, day)
		missions := MissionsFor(now)
		if len(missions) != DailyMissions {
			t.Fatalf("%s: got %d missions, want %d", now.Format("2006-01-02"), len(missions), DailyMissions)
		}
		metrics := map[Metric]bool{}
		perMetric := map[Metric]int{}
		for _, mission := range missions {
			metrics[mission.Metric] = true
			perMetric[mission.Metric]++
			if perMetric[mission.Metric] > 2 {
				t.Fatalf("%s: %d missions of metric %q",
					now.Format("2006-01-02"), perMetric[mission.Metric], mission.Metric)
			}
		}
		if len(metrics) < 3 {
			t.Fatalf("%s: only %d distinct metrics in %v", now.Format("2006-01-02"), len(metrics), missions)
		}
	}
}

// TestMissionsForIsStable proves two replicas answer the same five for the same
// day: the rotation may not depend on process state.
func TestMissionsForIsStable(t *testing.T) {
	now := time.Date(2026, time.December, 5, 9, 0, 0, 0, location())
	first := MissionsFor(now)
	second := MissionsFor(now)
	for i := range first {
		if first[i].ID != second[i].ID {
			t.Fatalf("mission %d differs: %q vs %q", i, first[i].ID, second[i].ID)
		}
	}
}

// TestRewardCutoverOnlyMovesForward is the promise of the nerf: a day that
// already started keeps its old table (PvP included) until midnight, and only
// the NEXT rotation is cheaper and calm. The dates are absolute on purpose.
func TestRewardCutoverOnlyMovesForward(t *testing.T) {
	before := time.Date(2026, time.December, 10, 12, 0, 0, 0, location())
	after := time.Date(2026, time.December, 11, 12, 0, 0, 0, location())

	if _, ok := MissionByID(Day(before), "pvp_1"); !ok {
		t.Fatal("the day before the cutover lost its PvP mission: a stale click could not be paid")
	}
	if _, ok := MissionByID(Day(after), "pvp_1"); ok {
		t.Fatal("PvP is still claimable after the cutover")
	}
	for _, mission := range MissionsFor(after) {
		if mission.Metric == MetricPlayers {
			t.Fatalf("mission %q after the cutover measures player kills", mission.ID)
		}
	}
	if got, limit := rewardSum(MissionsFor(after)), int64(60); got > limit {
		t.Fatalf("missions after the cutover pay %d, want at most %d", got, limit)
	}
	if got, limit := rewardSum(MissionsFor(before)), int64(145); got > limit {
		t.Fatalf("missions before the cutover pay %d, want at most %d", got, limit)
	}
}

// TestFishingProgressCountsFromTheBaseline keeps the new metric honest: it is
// the same `now - baseline` every other mission uses, and a reset world clamps
// to zero instead of going negative.
func TestFishingProgressCountsFromTheBaseline(t *testing.T) {
	base := Baseline{FishCaught: 3}
	if got := progressOf(MetricFish, ui.Stats{FishCaught: 8}, base); got != 5 {
		t.Fatalf("fish progress is %d, want 5", got)
	}
	if got := progressOf(MetricFish, ui.Stats{FishCaught: 1}, base); got != 0 {
		t.Fatalf("fish progress under the baseline is %d, want 0", got)
	}
}

func rewardSum(missions []Mission) int64 {
	var sum int64
	for _, mission := range missions {
		sum += mission.Reward
	}
	return sum
}
