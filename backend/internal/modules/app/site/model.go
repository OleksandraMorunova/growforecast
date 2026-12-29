package site

import "time"

type Site struct {
	ID            int64    `json:"id"`
	Name          string   `json:"name"`
	Code          *string  `json:"code,omitempty"`
	Country       *string  `json:"country,omitempty"`
	Timezone      string   `json:"timezone"`
	IsActive      bool     `json:"is_active"`
	Areas         int      `json:"growing_areas"`
	ActiveBatches int      `json:"active_batches"`
	Capacity      Capacity `json:"capacity"`
}
type Area struct {
	ID            int64       `json:"id"`
	SiteID        int64       `json:"site_id"`
	Name          string      `json:"name"`
	Type          string      `json:"type"`
	CapacityUnits float64     `json:"capacity_units"`
	Notes         string      `json:"notes"`
	IsActive      bool        `json:"is_active"`
	SortOrder     int         `json:"sort_order"`
	Capacity      Capacity    `json:"capacity"`
	Batches       []AreaBatch `json:"batches,omitempty"`
	LayoutPolygon [][]float64 `json:"layout_polygon"`
}
type Capacity struct {
	Total            float64 `json:"total"`
	Used             float64 `json:"used"`
	Available        float64 `json:"available"`
	OccupancyPercent float64 `json:"occupancy_percent"`
	ActiveBatches    int     `json:"active_batches"`
}
type AreaBatch struct {
	ID               int64       `json:"id"`
	PlantName        string      `json:"plant_name"`
	CurrentQuantity  int         `json:"current_quantity"`
	SpaceUsage       float64     `json:"space_usage"`
	ExpectedReadyAt  time.Time   `json:"expected_ready_at"`
	ExpectedQuantity int         `json:"expected_quantity"`
	Status           string      `json:"status"`
	LayoutX          float64     `json:"layout_x"`
	LayoutY          float64     `json:"layout_y"`
	LayoutWidth      float64     `json:"layout_width"`
	LayoutHeight     float64     `json:"layout_height"`
	LayoutConfigured bool        `json:"layout_configured"`
	LayoutPolygon    [][]float64 `json:"layout_polygon"`
}

type BoundaryInput struct {
	Points [][]float64 `json:"points"`
}

func (in BoundaryInput) Validate() map[string]string {
	e := map[string]string{}
	if len(in.Points) < 3 || len(in.Points) > 16 {
		e["points"] = "Boundary must have between 3 and 16 corners"
		return e
	}
	for _, p := range in.Points {
		if len(p) != 2 || p[0] < 0 || p[0] > 100 || p[1] < 0 || p[1] > 100 {
			e["points"] = "Every boundary point must be inside the map"
			break
		}
	}
	return e
}

type SiteInput struct {
	Name     string `json:"name"`
	Code     string `json:"code"`
	Country  string `json:"country"`
	Timezone string `json:"timezone"`
	IsActive *bool  `json:"is_active,omitempty"`
}
type AreaInput struct {
	Name          string  `json:"name"`
	Type          string  `json:"type"`
	CapacityUnits float64 `json:"capacity_units"`
	Notes         string  `json:"notes"`
	IsActive      *bool   `json:"is_active,omitempty"`
	SortOrder     int     `json:"sort_order"`
}
type Overview struct {
	Site              Site     `json:"site"`
	At                string   `json:"at"`
	Capacity          Capacity `json:"capacity"`
	Areas             []Area   `json:"areas"`
	UnassignedBatches int      `json:"unassigned_batches"`
}

func Calc(total float64, used []float64) Capacity {
	c := Capacity{Total: total, Available: total, ActiveBatches: len(used)}
	for _, v := range used {
		c.Used += v
	}
	c.Available = total - c.Used
	if total > 0 {
		c.OccupancyPercent = c.Used / total * 100
	}
	return c
}
func (in SiteInput) Validate() map[string]string {
	e := map[string]string{}
	if in.Name == "" {
		e["name"] = "Name is required"
	}
	if in.Timezone == "" {
		e["timezone"] = "Timezone is required"
	}
	return e
}
func (in AreaInput) Validate() map[string]string {
	e := map[string]string{}
	if in.Name == "" {
		e["name"] = "Name is required"
	}
	valid := map[string]bool{"greenhouse": true, "field": true, "propagation_house": true, "shade_house": true, "bench": true, "other": true}
	if !valid[in.Type] {
		e["type"] = "Growing area type is invalid"
	}
	if in.CapacityUnits <= 0 {
		e["capacity_units"] = "Capacity must be greater than zero"
	}
	return e
}
