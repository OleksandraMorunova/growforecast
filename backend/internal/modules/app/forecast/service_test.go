package forecast

import (
	"testing"
	"time"
)

func TestCalculateAvailabilityBoundariesAndStatuses(t *testing.T) {
	now := time.Date(2026, 10, 4, 13, 0, 0, 0, time.UTC)
	plants := []Plant{{1, "Hydrangea"}}
	batches := []Batch{{1, 25, 20, now.AddDate(0, 0, 30), "ready"}, {1, 100, 80, now.AddDate(0, 0, 14), "growing"}, {1, 50, 40, now.AddDate(0, 0, 28), "growing"}, {1, 999, 999, now, "cancelled"}, {1, 999, 999, now, "completed"}}
	rows := Calculate(now, plants, batches)
	want := []int{25, 105, 145, 145, 145}
	for i, p := range rows[0].Periods {
		if p.Quantity != want[i] {
			t.Errorf("period %d=%d want %d", i, p.Quantity, want[i])
		}
	}
}

func TestAvailableQuantityAtUsesOneRuleForForecastAndCommitments(t *testing.T) {
	target := time.Date(2026, 10, 4, 0, 0, 0, 0, time.UTC)
	tests := []struct {
		name  string
		batch Batch
		want  int
	}{
		{"ready early", Batch{CurrentQuantity: 70, ExpectedQuantity: 50, ExpectedReadyAt: target.AddDate(0, 0, 20), Status: "ready"}, 70},
		{"growing due", Batch{CurrentQuantity: 70, ExpectedQuantity: 50, ExpectedReadyAt: target, Status: "growing"}, 50},
		{"growing later", Batch{CurrentQuantity: 70, ExpectedQuantity: 50, ExpectedReadyAt: target.AddDate(0, 0, 1), Status: "growing"}, 0},
		{"completed", Batch{CurrentQuantity: 70, ExpectedQuantity: 50, ExpectedReadyAt: target, Status: "completed"}, 0},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := AvailableQuantityAt(test.batch, target); got != test.want {
				t.Fatalf("AvailableQuantityAt() = %d, want %d", got, test.want)
			}
		})
	}
}
