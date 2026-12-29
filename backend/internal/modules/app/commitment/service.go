package commitment

import (
	"growforecast/internal/modules/app/forecast"
	"sort"
	"time"
)

type Reservation struct {
	ID, PlantID int64
	Quantity    int
	RequiredAt  time.Time
	Status      string
}
type Availability struct {
	GrossExpected      int `json:"gross_expected"`
	Committed          int `json:"committed"`
	NetAvailable       int `json:"net_available"`
	AvailableToPromise int `json:"available_to_promise"`
	Shortage           int `json:"shortage"`
	// UncoveredQuantity is this reservation's marginal shortage; unlike Shortage,
	// it can be summed without counting earlier shortages again.
	UncoveredQuantity int `json:"uncovered_quantity"`
	Before            int `json:"available"`
}

// Allocate uses date then stable ID priority. Only active reservations consume
// availability. Negative cumulative balances are deliberately preserved.
func Allocate(input []Reservation, batches []forecast.Batch) map[int64]Availability {
	items := append([]Reservation(nil), input...)
	sort.Slice(items, func(i, j int) bool {
		if items[i].RequiredAt.Equal(items[j].RequiredAt) {
			return items[i].ID < items[j].ID
		}
		return items[i].RequiredAt.Before(items[j].RequiredAt)
	})
	byPlant := map[int64][]forecast.Batch{}
	for _, b := range batches {
		byPlant[b.PlantID] = append(byPlant[b.PlantID], b)
	}
	committed := map[int64]int{}
	out := map[int64]Availability{}
	for _, r := range items {
		gross := 0
		for _, b := range byPlant[r.PlantID] {
			gross += forecast.AvailableQuantityAt(b, r.RequiredAt)
		}
		before := gross - committed[r.PlantID]
		if r.Status == "active" {
			committed[r.PlantID] += r.Quantity
		}
		net := gross - committed[r.PlantID]
		a := Availability{GrossExpected: gross, Committed: committed[r.PlantID], NetAvailable: net, AvailableToPromise: max(0, net), Before: max(0, before)}
		if r.Status == "active" {
			a.Shortage = max(0, -net)
			a.UncoveredQuantity = max(0, r.Quantity-max(0, before))
		}
		out[r.ID] = a
	}
	return out
}
