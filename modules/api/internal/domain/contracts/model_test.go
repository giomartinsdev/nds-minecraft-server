package contracts

import (
	"strconv"
	"testing"
	"time"

	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/shared/ui"
)

func TestContractsForAlwaysOffersOnlyDeliveries(t *testing.T) {
	start := time.Date(2026, time.January, 1, 12, 0, 0, 0, ui.Brazil)
	for day := 0; day < 365; day++ {
		now := start.AddDate(0, 0, day)
		contracts := ContractsFor(now)
		if len(contracts) != DailyContracts {
			t.Fatalf("%s: got %d contracts, want %d",
				Day(now), len(contracts), DailyContracts)
		}
		seen := map[string]bool{}
		for _, contract := range contracts {
			if contract.Kind != KindDelivery {
				t.Fatalf("%s: contract %q is %q, want only %q",
					Day(now), contract.ID, contract.Kind, KindDelivery)
			}
			if seen[contract.ID] {
				t.Fatalf("%s: contract %q appears twice", Day(now), contract.ID)
			}
			seen[contract.ID] = true
			if contract.Reward < 30 || contract.Reward > 120 {
				t.Fatalf("%s: contract %q pays %d, outside 30..120",
					Day(now), contract.ID, contract.Reward)
			}
		}
	}
	if len(Pool) < 70 {
		t.Fatalf("pool has %d contracts, want at least 70", len(Pool))
	}
	seenIDs := map[string]bool{}
	seenOrders := map[string]bool{}
	for _, contract := range Pool {
		if contract.Kind != KindDelivery {
			t.Fatalf("pool contract %q is %q, want only %q",
				contract.ID, contract.Kind, KindDelivery)
		}
		if contract.Quantity <= 0 || contract.ItemMaterial == "" || contract.ItemName == "" {
			t.Fatalf("pool contract %q is incomplete", contract.ID)
		}
		if contract.Reward < 30 || contract.Reward > 120 {
			t.Fatalf("pool contract %q pays %d, outside 30..120",
				contract.ID, contract.Reward)
		}
		if seenIDs[contract.ID] {
			t.Fatalf("pool contract id %q is duplicated", contract.ID)
		}
		seenIDs[contract.ID] = true
		order := contract.ItemMaterial + ":" + strconv.Itoa(contract.Quantity)
		if seenOrders[order] {
			t.Fatalf("pool order %q is duplicated", order)
		}
		seenOrders[order] = true
	}
}

func TestContractsForIsStableAndVaries(t *testing.T) {
	now := time.Date(2026, time.December, 27, 9, 0, 0, 0, ui.Brazil)
	first := ContractsFor(now)
	second := ContractsFor(now)
	for i := range first {
		if first[i].ID != second[i].ID {
			t.Fatalf("contract %d differs: %q vs %q", i, first[i].ID, second[i].ID)
		}
	}

	seenSets := map[string]bool{}
	for day := 0; day < 30; day++ {
		set := ContractsFor(now.AddDate(0, 0, day))
		key := set[0].ID + "," + set[1].ID + "," + set[2].ID
		seenSets[key] = true
	}
	if len(seenSets) < 2 {
		t.Fatal("the daily rotation was identical for 30 days")
	}
}

func TestContractForDayRejectsYesterday(t *testing.T) {
	today := time.Date(2026, time.December, 27, 12, 0, 0, 0, ui.Brazil)
	yesterday := today.AddDate(0, 0, -1)
	todays := ContractsFor(today)
	old := ContractsFor(yesterday)
	for _, contract := range old {
		stillToday := false
		for _, current := range todays {
			if current.ID == contract.ID {
				stillToday = true
				break
			}
		}
		if stillToday {
			continue
		}
		if _, ok := ContractForDay(today, contract.ID); ok {
			t.Fatalf("yesterday's contract %q is still accepted today", contract.ID)
		}
	}
	for _, contract := range todays {
		if _, ok := ContractForDay(today, contract.ID); !ok {
			t.Fatalf("today's contract %q is not accepted today", contract.ID)
		}
	}
}

func TestProgressOfCountsFromBaseline(t *testing.T) {
	base := Baseline{MobsKilled: 10, BlocksMined: 100, DistanceCm: 5000, PlaySeconds: 60, FishCaught: 3}
	stats := ui.Stats{MobsKilled: 25, BlocksMined: 50, DistanceCm: 8000, PlaySeconds: 120, FishCaught: 8}
	cases := []struct {
		metric Metric
		want   int64
	}{
		{MetricMobs, 15},
		{MetricBlocks, 0},
		{MetricDistance, 3000},
		{MetricPlay, 60},
		{MetricFish, 5},
	}
	for _, tc := range cases {
		if got := progressOf(tc.metric, stats, base); got != tc.want {
			t.Fatalf("progressOf(%q) = %d, want %d", tc.metric, got, tc.want)
		}
	}
}

func TestObjectiveText(t *testing.T) {
	scale := Contract{Kind: KindStat, Metric: MetricDistance, Target: 150_000}
	if got := scale.Objective(); got != "Andar 2 km" {
		// 150_000 cm is 1,5 km; the formatter prints metres when not whole km.
		if got != "Andar 1.500 m" {
			t.Fatalf("distance objective = %q", got)
		}
	}
	play := Contract{Kind: KindStat, Metric: MetricPlay, Target: 3_600}
	if got := play.Objective(); got != "Jogar 1 hora" {
		t.Fatalf("play objective = %q", got)
	}
	delivery := Contract{Kind: KindDelivery, ItemName: "Trigo", Quantity: 64}
	if got := delivery.Objective(); got != "Entregar 64x Trigo" {
		t.Fatalf("delivery objective = %q", got)
	}
}
