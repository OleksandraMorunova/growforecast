package site

import (
	"context"
	appbatch "growforecast/internal/modules/app/batch"
	appforecast "growforecast/internal/modules/app/forecast"
	"time"
)

func (s *Repository) ForecastRows(ctx context.Context, nurseryID, siteID int64) ([]appforecast.Row, error) {
	rows, err := s.Forecasts(ctx, nurseryID, []int64{siteID})
	return rows[siteID], err
}

// Forecasts loads all requested site projections in two scoped queries.
func (s *Repository) Forecasts(ctx context.Context, nurseryID int64, siteIDs []int64) (map[int64][]appforecast.Row, error) {
	plantRows, err := s.db.Query(ctx, `SELECT id,concat_ws(' ',name,nullif(variety,''))||' / '||container_size FROM plants WHERE nursery_id=$1 ORDER BY name`, nurseryID)
	if err != nil {
		return nil, err
	}
	plants := []appforecast.Plant{}
	for plantRows.Next() {
		var p appforecast.Plant
		if err = plantRows.Scan(&p.ID, &p.Name); err != nil {
			plantRows.Close()
			return nil, err
		}
		plants = append(plants, p)
	}
	plantRows.Close()
	if err = plantRows.Err(); err != nil {
		return nil, err
	}
	batchRows, err := s.db.Query(ctx, `SELECT s.id,b.plant_id,b.current_quantity,b.expected_yield,b.expected_ready_at,b.status FROM production_batches b JOIN growing_areas a ON a.id=b.growing_area_id JOIN sites s ON s.id=a.site_id WHERE s.id=ANY($1) AND s.nursery_id=$2 AND b.nursery_id=$2`, siteIDs, nurseryID)
	if err != nil {
		return nil, err
	}
	defer batchRows.Close()
	batches := map[int64][]appforecast.Batch{}
	for batchRows.Next() {
		var siteID int64
		var b appforecast.Batch
		var yield float64
		if err = batchRows.Scan(&siteID, &b.PlantID, &b.CurrentQuantity, &yield, &b.ExpectedReadyAt, &b.Status); err != nil {
			return nil, err
		}
		b.ExpectedQuantity = appbatch.ExpectedQuantity(b.CurrentQuantity, yield)
		batches[siteID] = append(batches[siteID], b)
	}
	if err = batchRows.Err(); err != nil {
		return nil, err
	}
	out := map[int64][]appforecast.Row{}
	now := time.Now().UTC()
	for _, id := range siteIDs {
		out[id] = appforecast.Calculate(now, plants, batches[id])
	}
	return out, nil
}
