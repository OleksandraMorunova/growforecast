package plant

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"growforecast/internal/platform/db"
)

var ErrNotFound = errors.New("plant not found")

type Repository struct{ queries *db.Queries }

func NewRepository(pool *pgxpool.Pool) *Repository { return &Repository{queries: db.New(pool)} }

func (r *Repository) List(ctx context.Context, nurseryID int64) ([]Plant, error) {
	rows, err := r.queries.ListPlants(ctx, nurseryID)
	if err != nil {
		return nil, err
	}
	out := make([]Plant, 0, len(rows))
	for _, row := range rows {
		out = append(out, plantFromList(row))
	}
	return out, nil
}

func (r *Repository) Get(ctx context.Context, nurseryID, id int64) (Plant, error) {
	row, err := r.queries.GetPlant(ctx, db.GetPlantParams{ID: id, NurseryID: nurseryID})
	if errors.Is(err, pgx.ErrNoRows) {
		return Plant{}, ErrNotFound
	}
	if err != nil {
		return Plant{}, err
	}
	return plantFromGet(row), nil
}

func (r *Repository) Create(ctx context.Context, nurseryID int64, in Input) (Plant, error) {
	id, err := r.queries.CreatePlant(ctx, db.CreatePlantParams{NurseryID: nurseryID, Name: in.Name, Variety: in.Variety, ContainerSize: in.ContainerSize, DefaultGrowDays: int32(in.DefaultGrowDays), SpaceUnits: in.SpaceUnits})
	if err != nil {
		return Plant{}, err
	}
	return r.Get(ctx, nurseryID, id)
}

func (r *Repository) Update(ctx context.Context, nurseryID, id int64, in Input) (Plant, error) {
	rows, err := r.queries.UpdatePlant(ctx, db.UpdatePlantParams{ID: id, NurseryID: nurseryID, Name: in.Name, Variety: in.Variety, ContainerSize: in.ContainerSize, DefaultGrowDays: int32(in.DefaultGrowDays), SpaceUnits: in.SpaceUnits})
	if err != nil {
		return Plant{}, err
	}
	if rows == 0 {
		return Plant{}, ErrNotFound
	}
	return r.Get(ctx, nurseryID, id)
}

func (r *Repository) Delete(ctx context.Context, nurseryID, id int64) error {
	rows, err := r.queries.DeletePlant(ctx, db.DeletePlantParams{ID: id, NurseryID: nurseryID})
	if err != nil {
		return err
	}
	if rows == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *Repository) SetImage(ctx context.Context, nurseryID, id int64, data []byte, contentType string) error {
	rows, err := r.queries.SetPlantImage(ctx, db.SetPlantImageParams{ID: id, NurseryID: nurseryID, ImageData: data, ImageContentType: pgtype.Text{String: contentType, Valid: true}})
	if err != nil {
		return err
	}
	if rows == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *Repository) GetImage(ctx context.Context, nurseryID, id int64) (Image, error) {
	row, err := r.queries.GetPlantImage(ctx, db.GetPlantImageParams{ID: id, NurseryID: nurseryID})
	if errors.Is(err, pgx.ErrNoRows) {
		return Image{}, ErrNotFound
	}
	return Image{Data: row.ImageData, ContentType: row.ImageContentType}, err
}

func (r *Repository) DeleteImage(ctx context.Context, nurseryID, id int64) error {
	rows, err := r.queries.DeletePlantImage(ctx, db.DeletePlantImageParams{ID: id, NurseryID: nurseryID})
	if err != nil {
		return err
	}
	if rows == 0 {
		return ErrNotFound
	}
	return nil
}

func optionalStats(yield float64, days int32) (*float64, *int) {
	var y *float64
	var d *int
	if yield >= 0 {
		value := yield
		y = &value
	}
	if days >= 0 {
		value := int(days)
		d = &value
	}
	return y, d
}

func plantFromList(row db.ListPlantsRow) Plant {
	y, d := optionalStats(row.HistoricalYield, row.AverageGrowDays)
	return Plant{ID: row.ID, Name: row.Name, Variety: row.Variety, ContainerSize: row.ContainerSize, DefaultGrowDays: int(row.DefaultGrowDays), SpaceUnits: row.SpaceUnits, CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt, HistoricalYield: y, AverageGrowDays: d, ActiveBatches: int(row.ActiveBatches), HasImage: row.HasImage, ImageUpdatedAt: row.ImageUpdatedAt}
}

func plantFromGet(row db.GetPlantRow) Plant {
	y, d := optionalStats(row.HistoricalYield, row.AverageGrowDays)
	return Plant{ID: row.ID, Name: row.Name, Variety: row.Variety, ContainerSize: row.ContainerSize, DefaultGrowDays: int(row.DefaultGrowDays), SpaceUnits: row.SpaceUnits, CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt, HistoricalYield: y, AverageGrowDays: d, ActiveBatches: int(row.ActiveBatches), HasImage: row.HasImage, ImageUpdatedAt: row.ImageUpdatedAt}
}
