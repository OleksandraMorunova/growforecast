package planner

import (
	"errors"
	"math"
	"time"
)

type Input struct {
	PlantID        int64    `json:"plant_id"`
	TargetQuantity int      `json:"target_quantity"`
	RequiredAt     string   `json:"required_at"`
	YieldEstimate  *float64 `json:"yield_estimate,omitempty"`
}

type Data struct {
	HistoricalYield    *float64
	HistoricalGrowDays *int
	DefaultGrowDays    int
}
type Result struct {
	PlantID               int64                `json:"plant_id"`
	TargetQuantity        int                  `json:"target_quantity"`
	Yield                 float64              `json:"yield"`
	YieldSource           string               `json:"yield_source"`
	GrowDays              int                  `json:"grow_days"`
	GrowDaysSource        string               `json:"grow_days_source"`
	RequiredStartQuantity int                  `json:"required_start_quantity"`
	RecommendedStartAt    string               `json:"recommended_start_at"`
	SpaceRequired         float64              `json:"space_required"`
	CapacitySuggestions   []CapacitySuggestion `json:"capacity_suggestions"`
}

type CapacitySuggestion struct {
	SiteID    int64   `json:"site_id"`
	SiteName  string  `json:"site_name"`
	AreaID    int64   `json:"area_id"`
	AreaName  string  `json:"area_name"`
	Available float64 `json:"available"`
	Enough    bool    `json:"enough"`
}

func Calculate(in Input, data Data) (Result, map[string]string) {
	errs := map[string]string{}
	if in.PlantID <= 0 {
		errs["plant_id"] = "Plant is required"
	}
	if in.TargetQuantity <= 0 {
		errs["target_quantity"] = "Target quantity must be greater than zero"
	}
	requiredAt, err := time.Parse(time.DateOnly, in.RequiredAt)
	if err != nil {
		errs["required_at"] = "Required date is invalid"
	}
	yield, yieldSource := 0.0, ""
	if data.HistoricalYield != nil && *data.HistoricalYield > 0 {
		yield, yieldSource = *data.HistoricalYield, "historical"
	} else if in.YieldEstimate != nil && *in.YieldEstimate > 0 && *in.YieldEstimate <= 1 {
		yield, yieldSource = *in.YieldEstimate, "user_estimate"
	} else {
		errs["yield_estimate"] = "A yield estimate between zero and one is required because there is no production history"
	}
	growDays, growSource := 0, ""
	if data.HistoricalGrowDays != nil && *data.HistoricalGrowDays > 0 {
		growDays, growSource = *data.HistoricalGrowDays, "historical"
	} else if data.DefaultGrowDays > 0 {
		growDays, growSource = data.DefaultGrowDays, "plant_default"
	} else {
		errs["grow_days"] = "Grow time is unavailable"
	}
	if len(errs) > 0 {
		return Result{}, errs
	}
	return Result{PlantID: in.PlantID, TargetQuantity: in.TargetQuantity, Yield: yield, YieldSource: yieldSource, GrowDays: growDays, GrowDaysSource: growSource, RequiredStartQuantity: int(math.Ceil(float64(in.TargetQuantity) / yield)), RecommendedStartAt: requiredAt.AddDate(0, 0, -growDays).Format(time.DateOnly)}, nil
}

var ErrPlantNotFound = errors.New("plant not found")
