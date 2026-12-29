package batch

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"growforecast/internal/platform/db"
)

var ErrNotFound = errors.New("batch not found")

type Repository struct {
	queries *db.Queries
	pool    *pgxpool.Pool
}

func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{queries: db.New(pool), pool: pool}
}

func (r *Repository) List(ctx context.Context, nurseryID int64, status string) ([]Batch, error) {
	if status == "" {
		rows, err := r.queries.ListBatches(ctx, nurseryID)
		if err != nil {
			return nil, err
		}
		out := make([]Batch, 0, len(rows))
		for _, row := range rows {
			out = append(out, batchFromList(row))
		}
		return out, nil
	}
	rows, err := r.queries.ListBatchesByStatus(ctx, db.ListBatchesByStatusParams{NurseryID: nurseryID, Status: status})
	if err != nil {
		return nil, err
	}
	out := make([]Batch, 0, len(rows))
	for _, row := range rows {
		out = append(out, batchFromStatus(row))
	}
	return out, nil
}

func (r *Repository) Get(ctx context.Context, nurseryID, id int64) (Batch, error) {
	row, err := r.queries.GetBatch(ctx, db.GetBatchParams{ID: id, NurseryID: nurseryID})
	if errors.Is(err, pgx.ErrNoRows) {
		return Batch{}, ErrNotFound
	}
	if err != nil {
		return Batch{}, err
	}
	b := batchFromGet(row)
	r.loadArea(ctx, nurseryID, &b)
	return b, nil
}

func (r *Repository) Create(ctx context.Context, nurseryID int64, in Input) (Batch, error) {
	status := in.Status
	if status == "" {
		status = StatusGrowing
	}
	id, err := r.queries.CreateBatch(ctx, db.CreateBatchParams{NurseryID: nurseryID, ID: in.PlantID, StartedQuantity: int32(in.StartedQuantity), CurrentQuantity: int32(in.CurrentQuantity), ExpectedYield: in.ExpectedYield, StartedAt: mustDate(in.StartedAt), ExpectedReadyAt: mustDate(in.ExpectedReadyAt), Status: status, Notes: in.Notes})
	if errors.Is(err, pgx.ErrNoRows) {
		return Batch{}, ErrNotFound
	}
	if err != nil {
		return Batch{}, err
	}
	if in.GrowingAreaID != nil {
		_, err = r.pool.Exec(ctx, `UPDATE production_batches SET growing_area_id=$3 WHERE id=$1 AND nursery_id=$2`, id, nurseryID, *in.GrowingAreaID)
	}
	return r.Get(ctx, nurseryID, id)
}
func (r *Repository) Update(ctx context.Context, nurseryID, id int64, in Input) (Batch, error) {
	status := in.Status
	if status == "" {
		status = StatusGrowing
	}
	rows, err := r.queries.UpdateBatch(ctx, db.UpdateBatchParams{ID: id, NurseryID: nurseryID, PlantID: in.PlantID, StartedQuantity: int32(in.StartedQuantity), CurrentQuantity: int32(in.CurrentQuantity), ExpectedYield: in.ExpectedYield, StartedAt: mustDate(in.StartedAt), ExpectedReadyAt: mustDate(in.ExpectedReadyAt), Status: status, Notes: in.Notes})
	if err != nil {
		return Batch{}, err
	}
	if rows == 0 {
		return Batch{}, ErrNotFound
	}
	if in.GrowingAreaID == nil {
		_, err = r.pool.Exec(ctx, `UPDATE production_batches SET growing_area_id=NULL WHERE id=$1 AND nursery_id=$2`, id, nurseryID)
	} else {
		_, err = r.pool.Exec(ctx, `UPDATE production_batches SET growing_area_id=$3 WHERE id=$1 AND nursery_id=$2`, id, nurseryID, *in.GrowingAreaID)
	}
	if err != nil {
		return Batch{}, err
	}
	return r.Get(ctx, nurseryID, id)
}
func (r *Repository) Delete(ctx context.Context, nurseryID, id int64) error {
	rows, err := r.queries.DeleteBatch(ctx, db.DeleteBatchParams{ID: id, NurseryID: nurseryID})
	if err != nil {
		return err
	}
	if rows == 0 {
		return ErrNotFound
	}
	return nil
}
func (r *Repository) Complete(ctx context.Context, nurseryID, id int64, qty int, at time.Time) (Batch, error) {
	rows, err := r.queries.CompleteBatch(ctx, db.CompleteBatchParams{ID: id, NurseryID: nurseryID, CurrentQuantity: int32(qty), ActualReadyAt: &at})
	if err != nil {
		return Batch{}, err
	}
	if rows == 0 {
		return Batch{}, ErrNotFound
	}
	return r.Get(ctx, nurseryID, id)
}
func (r *Repository) Cancel(ctx context.Context, nurseryID, id int64) (Batch, error) {
	rows, err := r.queries.CancelBatch(ctx, db.CancelBatchParams{ID: id, NurseryID: nurseryID})
	if err != nil {
		return Batch{}, err
	}
	if rows == 0 {
		return Batch{}, ErrNotFound
	}
	return r.Get(ctx, nurseryID, id)
}

func (r *Repository) UpdatePlacement(ctx context.Context, nurseryID, id int64, in PlacementInput) error {
	raw, err := json.Marshal(in.Points)
	if err != nil {
		return err
	}
	if len(in.Points) == 0 {
		raw = []byte(`[[0,0],[100,0],[100,100],[0,100]]`)
	}
	tag, err := r.pool.Exec(ctx, `UPDATE production_batches SET layout_x=$3,layout_y=$4,layout_width=$5,layout_height=$6,layout_configured=true,layout_polygon=$7::jsonb,updated_at=now() WHERE id=$1 AND nursery_id=$2 AND growing_area_id IS NOT NULL`, id, nurseryID, in.X, in.Y, in.Width, in.Height, raw)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *Repository) ClearPlacement(ctx context.Context, nurseryID, id int64) error {
	tag, err := r.pool.Exec(ctx, `UPDATE production_batches SET layout_configured=false,layout_polygon='[[0,0],[100,0],[100,100],[0,100]]'::jsonb,updated_at=now() WHERE id=$1 AND nursery_id=$2 AND growing_area_id IS NOT NULL`, id, nurseryID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func mustDate(value string) time.Time { date, _ := time.Parse(time.DateOnly, value); return date }
func actual(value pgtype.Int4) *int {
	if !value.Valid {
		return nil
	}
	n := int(value.Int32)
	return &n
}
func baseBatch(id, plantID int64, name string, started, current int32, yield float64, expected int32, startedAt, readyAt time.Time, actualAt *time.Time, actualQty pgtype.Int4, status, notes string, created, updated time.Time) Batch {
	return Batch{ID: id, PlantID: plantID, PlantName: name, StartedQuantity: int(started), CurrentQuantity: int(current), ExpectedYield: yield, ExpectedQuantity: int(expected), StartedAt: startedAt, ExpectedReadyAt: readyAt, ActualReadyAt: actualAt, ActualReadyQuantity: actual(actualQty), Status: status, Notes: notes, CreatedAt: created, UpdatedAt: updated}
}
func batchFromList(r db.ListBatchesRow) Batch {
	return baseBatch(r.ID, r.PlantID, r.PlantName, r.StartedQuantity, r.CurrentQuantity, r.ExpectedYield, r.ExpectedQuantity, r.StartedAt, r.ExpectedReadyAt, r.ActualReadyAt, r.ActualReadyQuantity, r.Status, r.Notes, r.CreatedAt, r.UpdatedAt)
}
func batchFromStatus(r db.ListBatchesByStatusRow) Batch {
	return baseBatch(r.ID, r.PlantID, r.PlantName, r.StartedQuantity, r.CurrentQuantity, r.ExpectedYield, r.ExpectedQuantity, r.StartedAt, r.ExpectedReadyAt, r.ActualReadyAt, r.ActualReadyQuantity, r.Status, r.Notes, r.CreatedAt, r.UpdatedAt)
}
func batchFromGet(r db.GetBatchRow) Batch {
	return baseBatch(r.ID, r.PlantID, r.PlantName, r.StartedQuantity, r.CurrentQuantity, r.ExpectedYield, r.ExpectedQuantity, r.StartedAt, r.ExpectedReadyAt, r.ActualReadyAt, r.ActualReadyQuantity, r.Status, r.Notes, r.CreatedAt, r.UpdatedAt)
}
func (r *Repository) loadArea(ctx context.Context, nid int64, b *Batch) {
	var id int64
	var name string
	if r.pool.QueryRow(ctx, `SELECT a.id,a.name FROM production_batches pb JOIN growing_areas a ON a.id=pb.growing_area_id JOIN sites s ON s.id=a.site_id WHERE pb.id=$1 AND pb.nursery_id=$2 AND s.nursery_id=$2`, b.ID, nid).Scan(&id, &name) == nil {
		b.GrowingAreaID = &id
		b.GrowingAreaName = name
	}
}
