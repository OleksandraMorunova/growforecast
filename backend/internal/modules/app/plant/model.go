package plant

import "time"

type Plant struct {
	ID              int64      `json:"id"`
	Name            string     `json:"name"`
	Variety         string     `json:"variety"`
	ContainerSize   string     `json:"container_size"`
	DefaultGrowDays int        `json:"default_grow_days"`
	SpaceUnits      float64    `json:"space_units"`
	CreatedAt       time.Time  `json:"created_at"`
	UpdatedAt       time.Time  `json:"updated_at"`
	HistoricalYield *float64   `json:"historical_yield,omitempty"`
	AverageGrowDays *int       `json:"average_grow_days,omitempty"`
	ActiveBatches   int        `json:"active_batches"`
	HasImage        bool       `json:"has_image"`
	ImageUpdatedAt  *time.Time `json:"image_updated_at,omitempty"`
}

type Image struct {
	Data        []byte
	ContentType string
}

type Input struct {
	Name            string  `json:"name"`
	Variety         string  `json:"variety"`
	ContainerSize   string  `json:"container_size"`
	DefaultGrowDays int     `json:"default_grow_days"`
	SpaceUnits      float64 `json:"space_units"`
}

func (in Input) Validate() map[string]string {
	errs := map[string]string{}
	if in.Name == "" {
		errs["name"] = "Name is required"
	}
	if in.ContainerSize == "" {
		errs["container_size"] = "Container size is required"
	}
	if in.DefaultGrowDays <= 0 {
		errs["default_grow_days"] = "Default grow days must be greater than zero"
	}
	if in.SpaceUnits <= 0 {
		errs["space_units"] = "Space units must be greater than zero"
	}
	return errs
}

func (p Plant) DisplayName() string {
	name := p.Name
	if p.Variety != "" {
		name += " " + p.Variety
	}
	if p.ContainerSize != "" {
		name += " / " + p.ContainerSize
	}
	return name
}
