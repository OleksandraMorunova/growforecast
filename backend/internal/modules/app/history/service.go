package history

import (
	"errors"
	"math"
	"time"
)

type CompletedBatch struct {
	StartedQuantity     int
	ActualReadyQuantity int
	StartedAt           time.Time
	ActualReadyAt       time.Time
}

type Result struct {
	Yield    float64
	GrowDays int
}

func Calculate(batches []CompletedBatch) (Result, error) {
	if len(batches) == 0 {
		return Result{}, errors.New("no completed batches")
	}
	var started, ready, weightedDays int
	for _, b := range batches {
		if b.StartedQuantity <= 0 || b.ActualReadyQuantity < 0 || b.ActualReadyAt.Before(b.StartedAt) {
			return Result{}, errors.New("invalid completed batch")
		}
		started += b.StartedQuantity
		ready += b.ActualReadyQuantity
		weightedDays += int(b.ActualReadyAt.Sub(b.StartedAt).Hours()/24) * b.StartedQuantity
	}
	if started == 0 {
		return Result{}, errors.New("no valid started quantity")
	}
	return Result{Yield: float64(ready) / float64(started), GrowDays: int(math.Round(float64(weightedDays) / float64(started)))}, nil
}
