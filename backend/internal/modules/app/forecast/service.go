package forecast

import (
	"sort"
	"time"
)

type Batch struct {
	PlantID          int64
	CurrentQuantity  int
	ExpectedQuantity int
	ExpectedReadyAt  time.Time
	Status           string
}

type Plant struct {
	ID   int64
	Name string
}
type Period struct {
	Label    string `json:"label"`
	Date     string `json:"date"`
	Quantity int    `json:"quantity"`
}
type Row struct {
	PlantID   int64    `json:"plant_id"`
	PlantName string   `json:"plant_name"`
	Periods   []Period `json:"periods"`
}

var offsets = []struct {
	label string
	days  int
}{{"Now", 0}, {"+2 weeks", 14}, {"+4 weeks", 28}, {"+8 weeks", 56}, {"+12 weeks", 84}}

func Calculate(now time.Time, plants []Plant, batches []Batch) []Row {
	now = date(now)
	rows := make([]Row, 0, len(plants))
	for _, p := range plants {
		row := Row{PlantID: p.ID, PlantName: p.Name}
		for _, period := range offsets {
			target := now.AddDate(0, 0, period.days)
			quantity := 0
			for _, b := range batches {
				if b.PlantID == p.ID {
					quantity += AvailableQuantityAt(b, target)
				}
			}
			row.Periods = append(row.Periods, Period{Label: period.label, Date: target.Format(time.DateOnly), Quantity: quantity})
		}
		rows = append(rows, row)
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].PlantName < rows[j].PlantName })
	return rows
}

// AvailableQuantityAt is the single availability rule shared by forecasts and commitments.
// A ready batch is sellable immediately; a growing batch becomes available on its expected date.
// Existing behavior excludes completed/cancelled batches. This is not proof of
// sale/shipment: no separate finished-stock transfer is currently implemented.
func AvailableQuantityAt(batch Batch, target time.Time) int {
	switch batch.Status {
	case "ready":
		return batch.CurrentQuantity
	case "growing":
		if !date(batch.ExpectedReadyAt).After(date(target)) {
			return batch.ExpectedQuantity
		}
	}
	return 0
}

func date(t time.Time) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}
