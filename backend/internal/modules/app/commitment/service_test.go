package commitment

import (
	"growforecast/internal/modules/app/forecast"
	"reflect"
	"testing"
	"time"
)

func TestAllocationDeterministicAndUnclamped(t *testing.T) {
	day := time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC)
	batches := []forecast.Batch{{PlantID: 1, CurrentQuantity: 100, ExpectedQuantity: 80, Status: "ready", ExpectedReadyAt: day.AddDate(0, 1, 0)}, {PlantID: 1, CurrentQuantity: 500, ExpectedQuantity: 400, Status: "completed"}, {PlantID: 1, CurrentQuantity: 500, ExpectedQuantity: 400, Status: "cancelled"}}
	items := []Reservation{{3, 1, 20, day, "fulfilled"}, {2, 1, 80, day, "active"}, {4, 1, 99, day, "cancelled"}, {1, 1, 70, day, "active"}, {5, 1, 10, day.AddDate(0, 0, 1), "active"}, {6, 2, 10, day, "active"}}
	got := Allocate(items, batches)
	if a := got[2]; a.GrossExpected != 100 || a.Committed != 150 || a.NetAvailable != -50 || a.AvailableToPromise != 0 || a.Shortage != 50 || a.UncoveredQuantity != 50 {
		t.Fatalf("shortage: %+v", a)
	}
	if got[3].Shortage != 0 || got[4].Shortage != 0 || got[5].NetAvailable != -60 || got[5].UncoveredQuantity != 10 || got[6].NetAvailable != -10 {
		t.Fatal(got)
	}
	for i, j := 0, len(items)-1; i < j; i, j = i+1, j-1 {
		items[i], items[j] = items[j], items[i]
	}
	if other := Allocate(items, batches); !reflect.DeepEqual(got, other) {
		t.Fatal("row order changed allocations")
	}
}
func TestFutureProductionAndCommitmentDates(t *testing.T) {
	d := time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC)
	b := []forecast.Batch{{PlantID: 1, Status: "growing", ExpectedQuantity: 80, ExpectedReadyAt: d.AddDate(0, 0, 2)}}
	got := Allocate([]Reservation{{1, 1, 10, d, "active"}, {2, 1, 60, d.AddDate(0, 0, 2), "active"}}, b)
	if got[1].Shortage != 10 || got[2].NetAvailable != 10 || got[2].Committed != 70 {
		t.Fatal(got)
	}
}
