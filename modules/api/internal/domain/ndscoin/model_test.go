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
	if got, limit := rewardSum(MissionsFor(after)), int64(116); got > limit {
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

// TestWeeklyMissionsAlwaysVary guards the weekly board the same way: four
// missions, four metrics, stable across replicas and changing with the week.
func TestWeeklyMissionsAlwaysVary(t *testing.T) {
	start := time.Date(2026, time.December, 21, 12, 0, 0, 0, location())
	seenWeeks := map[string]bool{}
	for day := 0; day < 364; day++ {
		now := start.AddDate(0, 0, day)
		week := WeekStart(now)
		if day%7 == 0 {
			if seenWeeks[week] {
				t.Fatalf("%s: week %s repeated", now.Format("2006-01-02"), week)
			}
			seenWeeks[week] = true
		}
		missions := WeeklyMissionsFor(now)
		if len(missions) != WeeklyMissions {
			t.Fatalf("%s: got %d weekly missions, want %d",
				now.Format("2006-01-02"), len(missions), WeeklyMissions)
		}
		metrics := map[Metric]bool{}
		for _, mission := range missions {
			if metrics[mission.Metric] {
				t.Fatalf("%s: two weekly missions of metric %q", now.Format("2006-01-02"), mission.Metric)
			}
			metrics[mission.Metric] = true
		}
	}
}

func TestWeekStartIsMondayInBrazil(t *testing.T) {
	// Sunday 23:59 in Brazil still belongs to the week that started on Monday
	// the 21st; UTC would already be Monday the 28th.
	sunday := time.Date(2026, time.December, 27, 23, 59, 0, 0, location())
	if got, want := WeekStart(sunday), "2026-12-21"; got != want {
		t.Fatalf("WeekStart(sunday) = %q, want %q", got, want)
	}
	monday := time.Date(2026, time.December, 28, 0, 1, 0, 0, location())
	if got, want := WeekStart(monday), "2026-12-28"; got != want {
		t.Fatalf("WeekStart(monday) = %q, want %q", got, want)
	}
}

// TestWeeklyMissionsAreHarderAndPayBetter is the product promise: no weekly
// mission is easier or cheaper than the hardest daily of the same metric.
func TestWeeklyMissionsAreHarderAndPayBetter(t *testing.T) {
	maxDailyReward := int64(0)
	maxTarget := map[Metric]int64{}
	for _, mission := range Pool {
		if mission.Reward > maxDailyReward {
			maxDailyReward = mission.Reward
		}
		if mission.Target > maxTarget[mission.Metric] {
			maxTarget[mission.Metric] = mission.Target
		}
	}
	for _, mission := range WeeklyPool {
		if mission.Reward <= maxDailyReward {
			t.Fatalf("weekly %q pays %d, want more than daily max %d",
				mission.ID, mission.Reward, maxDailyReward)
		}
		if mission.Target <= maxTarget[mission.Metric] {
			t.Fatalf("weekly %q target %d, want more than daily max %d",
				mission.ID, mission.Target, maxTarget[mission.Metric])
		}
	}
}
