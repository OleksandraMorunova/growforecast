package history

import (
	"testing"
	"time"
)

func TestCalculateWeightedHistory(t *testing.T) {
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	got, err := Calculate([]CompletedBatch{{100, 80, start, start.AddDate(0, 0, 100)}, {300, 270, start, start.AddDate(0, 0, 120)}})
	if err != nil {
		t.Fatal(err)
	}
	if got.Yield != .875 {
		t.Fatalf("yield=%v want .875", got.Yield)
	}
	if got.GrowDays != 115 {
		t.Fatalf("days=%d want 115", got.GrowDays)
	}
}
func TestCalculateNoHistory(t *testing.T) {
	if _, err := Calculate(nil); err == nil {
		t.Fatal("expected error")
	}
}
func TestCalculateRejectsZeroStartedQuantity(t *testing.T) {
	now := time.Now()
	if _, err := Calculate([]CompletedBatch{{StartedQuantity: 0, ActualReadyQuantity: 1, StartedAt: now, ActualReadyAt: now}}); err == nil {
		t.Fatal("expected error")
	}
}
