package site

import "testing"

func TestCapacityKeepsOverage(t *testing.T) {
	c := Calc(2000, []float64{1000, 1150})
	if c.Used != 2150 || c.Available != -150 || c.OccupancyPercent != 107.5 {
		t.Fatalf("unexpected: %#v", c)
	}
}
func TestEmptyCapacity(t *testing.T) {
	c := Calc(500, nil)
	if c.Used != 0 || c.Available != 500 || c.OccupancyPercent != 0 {
		t.Fatalf("unexpected: %#v", c)
	}
}
