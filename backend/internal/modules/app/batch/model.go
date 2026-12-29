package batch

import "time"

const (
	StatusGrowing   = "growing"
	StatusReady     = "ready"
	StatusCompleted = "completed"
	StatusCancelled = "cancelled"
)

type Batch struct {
	ID                  int64      `json:"id"`
	PlantID             int64      `json:"plant_id"`
	PlantName           string     `json:"plant_name,omitempty"`
	GrowingAreaID       *int64     `json:"growing_area_id,omitempty"`
	GrowingAreaName     string     `json:"growing_area_name,omitempty"`
	StartedQuantity     int        `json:"started_quantity"`
	CurrentQuantity     int        `json:"current_quantity"`
	ExpectedYield       float64    `json:"expected_yield"`
	ExpectedQuantity    int        `json:"expected_quantity"`
	StartedAt           time.Time  `json:"started_at"`
	ExpectedReadyAt     time.Time  `json:"expected_ready_at"`
	ActualReadyAt       *time.Time `json:"actual_ready_at,omitempty"`
	ActualReadyQuantity *int       `json:"actual_ready_quantity,omitempty"`
	Status              string     `json:"status"`
	Notes               string     `json:"notes"`
	CreatedAt           time.Time  `json:"created_at"`
	UpdatedAt           time.Time  `json:"updated_at"`
}

type Input struct {
	PlantID         int64   `json:"plant_id"`
	GrowingAreaID   *int64  `json:"growing_area_id"`
	StartedQuantity int     `json:"started_quantity"`
	CurrentQuantity int     `json:"current_quantity"`
	ExpectedYield   float64 `json:"expected_yield"`
	StartedAt       string  `json:"started_at"`
	ExpectedReadyAt string  `json:"expected_ready_at"`
	Status          string  `json:"status"`
	Notes           string  `json:"notes"`
}

type CompleteInput struct {
	ActualReadyQuantity int    `json:"actual_ready_quantity"`
	ActualReadyAt       string `json:"actual_ready_at"`
}

type PlacementInput struct {
	X      float64     `json:"x"`
	Y      float64     `json:"y"`
	Width  float64     `json:"width"`
	Height float64     `json:"height"`
	Points [][]float64 `json:"points"`
}

func (in PlacementInput) Validate() map[string]string {
	errs := map[string]string{}
	if in.X < 0 || in.X > 100 {
		errs["x"] = "Horizontal position must be between 0 and 100"
	}
	if in.Y < 0 || in.Y > 100 {
		errs["y"] = "Vertical position must be between 0 and 100"
	}
	if in.Width < 8 || in.Width > 100 {
		errs["width"] = "Width must be between 8 and 100"
	}
	if in.Height < 10 || in.Height > 100 {
		errs["height"] = "Height must be between 10 and 100"
	}
	if in.X+in.Width > 100 {
		errs["width"] = "The bed must fit inside the growing area"
	}
	if in.Y+in.Height > 100 {
		errs["height"] = "The bed must fit inside the growing area"
	}
	if len(in.Points) > 0 {
		if len(in.Points) < 3 || len(in.Points) > 16 {
			errs["points"] = "Bed outline must have between 3 and 16 corners"
		} else {
			for _, p := range in.Points {
				if len(p) != 2 || p[0] < 0 || p[0] > 100 || p[1] < 0 || p[1] > 100 {
					errs["points"] = "Every bed outline point must be inside the bed"
					break
				}
			}
		}
	}
	return errs
}

func (in Input) Validate() map[string]string {
	errs := map[string]string{}
	if in.PlantID <= 0 {
		errs["plant_id"] = "Plant is required"
	}
	if in.StartedQuantity <= 0 {
		errs["started_quantity"] = "Started quantity must be greater than zero"
	}
	if in.CurrentQuantity < 0 {
		errs["current_quantity"] = "Current quantity cannot be negative"
	}
	if in.ExpectedYield <= 0 || in.ExpectedYield > 1 {
		errs["expected_yield"] = "Expected yield must be greater than zero and no more than one"
	}
	start, e1 := time.Parse(time.DateOnly, in.StartedAt)
	ready, e2 := time.Parse(time.DateOnly, in.ExpectedReadyAt)
	if e1 != nil {
		errs["started_at"] = "Start date is required"
	}
	if e2 != nil {
		errs["expected_ready_at"] = "Expected ready date is required"
	}
	if e1 == nil && e2 == nil && ready.Before(start) {
		errs["expected_ready_at"] = "Expected ready date cannot be before start date"
	}
	if in.Status != "" && in.Status != StatusGrowing && in.Status != StatusReady {
		errs["status"] = "Status must be growing or ready"
	}
	return errs
}

func ExpectedQuantity(current int, yield float64) int { return int(float64(current) * yield) }
