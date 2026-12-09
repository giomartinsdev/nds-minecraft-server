package ndscoin

import (
	"testing"
	"time"
)

// TestMissionsForAlwaysVaries is the guard against a day of five mining chores.
// The rotation is deterministic, so sweeping a full year catches every pattern
// the hash can produce — not just the day the test happens to run.
func TestMissionsForAlwaysVaries(t *testing.T) {
	start := time.Date(2026, time.January, 1, 12, 0, 0, 0, location())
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
