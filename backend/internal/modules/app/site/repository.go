package site

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	appbatch "growforecast/internal/modules/app/batch"
	"time"
)

var ErrNotFound = errors.New("site resource not found")

type Repository struct{ db *pgxpool.Pool }

func NewRepository(db *pgxpool.Pool) *Repository { return &Repository{db} }

func (r *Repository) List(ctx context.Context, nid int64, at time.Time) ([]Site, error) {
	rows, e := r.db.Query(ctx, `SELECT s.id,s.name,s.code,s.country,s.timezone,s.is_active,
 (SELECT count(*) FROM growing_areas a WHERE a.site_id=s.id AND a.is_active),
 (SELECT count(*) FROM production_batches b JOIN growing_areas a ON a.id=b.growing_area_id WHERE a.site_id=s.id AND b.nursery_id=s.nursery_id AND b.status IN ('growing','ready') AND b.started_at<=$2 AND b.expected_ready_at >= $2),
 (SELECT coalesce(sum(a.capacity_units),0) FROM growing_areas a WHERE a.site_id=s.id AND a.is_active),
 (SELECT coalesce(sum(b.current_quantity*p.space_units),0) FROM production_batches b JOIN plants p ON p.id=b.plant_id AND p.nursery_id=b.nursery_id JOIN growing_areas a ON a.id=b.growing_area_id WHERE a.site_id=s.id AND b.nursery_id=s.nursery_id AND b.status IN ('growing','ready') AND b.started_at<=$2 AND b.expected_ready_at >= $2)
 FROM sites s WHERE s.nursery_id=$1 ORDER BY s.is_active DESC,s.name`, nid, at)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []Site{}
	for rows.Next() {
		var s Site
		var code, country *string
		var total, used float64
		if e = rows.Scan(&s.ID, &s.Name, &code, &country, &s.Timezone, &s.IsActive, &s.Areas, &s.ActiveBatches, &total, &used); e != nil {
			return nil, e
		}
		s.Code = code
		s.Country = country
		s.Capacity = Calc(total, nil)
		s.Capacity.Used = used
		s.Capacity.Available = total - used
		if total > 0 {
			s.Capacity.OccupancyPercent = used / total * 100
		}
		s.Capacity.ActiveBatches = s.ActiveBatches
		out = append(out, s)
	}
	return out, rows.Err()
}
func (r *Repository) Create(ctx context.Context, nid int64, in SiteInput) (Site, error) {
	active := true
	if in.IsActive != nil {
		active = *in.IsActive
	}
	var id int64
	e := r.db.QueryRow(ctx, `INSERT INTO sites(nursery_id,name,code,country,timezone,is_active) VALUES($1,$2,nullif($3,''),nullif($4,''),$5,$6) RETURNING id`, nid, in.Name, in.Code, in.Country, in.Timezone, active).Scan(&id)
	if e != nil {
		return Site{}, e
	}
	return r.Get(ctx, nid, id, time.Now())
}
func (r *Repository) Get(ctx context.Context, nid, id int64, at time.Time) (Site, error) {
	items, e := r.List(ctx, nid, at)
	if e != nil {
		return Site{}, e
	}
	for _, s := range items {
		if s.ID == id {
			return s, nil
		}
	}
	return Site{}, ErrNotFound
}
func (r *Repository) Update(ctx context.Context, nid, id int64, in SiteInput) (Site, error) {
	active := true
	if in.IsActive != nil {
		active = *in.IsActive
	}
	tag, e := r.db.Exec(ctx, `UPDATE sites SET name=$3,code=nullif($4,''),country=nullif($5,''),timezone=$6,is_active=$7,updated_at=now() WHERE id=$1 AND nursery_id=$2`, id, nid, in.Name, in.Code, in.Country, in.Timezone, active)
	if e != nil {
		return Site{}, e
	}
	if tag.RowsAffected() == 0 {
		return Site{}, ErrNotFound
	}
	return r.Get(ctx, nid, id, time.Now())
}
func (r *Repository) Areas(ctx context.Context, nid, siteID int64, at time.Time, withBatches bool) ([]Area, error) {
	rows, e := r.db.Query(ctx, `SELECT a.id,a.site_id,a.name,a.type,a.capacity_units,coalesce(a.notes,''),a.is_active,a.sort_order,a.layout_polygon,coalesce(sum(b.current_quantity*p.space_units),0),count(b.id) FROM growing_areas a JOIN sites s ON s.id=a.site_id AND s.nursery_id=$1 LEFT JOIN production_batches b ON b.growing_area_id=a.id AND b.nursery_id=$1 AND b.status IN ('growing','ready') AND b.started_at<=$3 AND b.expected_ready_at >= $3 LEFT JOIN plants p ON p.id=b.plant_id AND p.nursery_id=$1 WHERE a.site_id=$2 GROUP BY a.id ORDER BY a.sort_order,a.name`, nid, siteID, at)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []Area{}
	for rows.Next() {
		var a Area
		var used float64
		if e = rows.Scan(&a.ID, &a.SiteID, &a.Name, &a.Type, &a.CapacityUnits, &a.Notes, &a.IsActive, &a.SortOrder, &a.LayoutPolygon, &used, &a.Capacity.ActiveBatches); e != nil {
			return nil, e
		}
		a.Capacity.Total = a.CapacityUnits
		a.Capacity.Used = used
		a.Capacity.Available = a.CapacityUnits - used
		if a.CapacityUnits > 0 {
			a.Capacity.OccupancyPercent = used / a.CapacityUnits * 100
		}

		out = append(out, a)
	}
	if e = rows.Err(); e != nil {
		return nil, e
	}
	rows.Close()
	if withBatches {
		batches, err := r.areaBatchesBySite(ctx, nid, siteID, at)
		if err != nil {
			return nil, err
		}
		for i := range out {
			out[i].Batches = batches[out[i].ID]
			if out[i].Batches == nil {
				out[i].Batches = []AreaBatch{}
			}
		}
	}
	return out, nil
}
func (r *Repository) areaBatchesBySite(ctx context.Context, nid, siteID int64, at time.Time) (map[int64][]AreaBatch, error) {
	rows, e := r.db.Query(ctx, `SELECT a.id,b.id,(concat_ws(' ',p.name,nullif(p.variety,''))||' / '||p.container_size),b.current_quantity,b.current_quantity*p.space_units,b.expected_ready_at,b.expected_yield,b.status,b.layout_x,b.layout_y,b.layout_width,b.layout_height,b.layout_configured,b.layout_polygon FROM production_batches b JOIN plants p ON p.id=b.plant_id AND p.nursery_id=b.nursery_id JOIN growing_areas a ON a.id=b.growing_area_id JOIN sites s ON s.id=a.site_id AND s.nursery_id=b.nursery_id WHERE b.nursery_id=$1 AND s.id=$2 AND b.status IN ('growing','ready') AND b.started_at<=$3 AND b.expected_ready_at >= $3 ORDER BY b.expected_ready_at`, nid, siteID, at)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := map[int64][]AreaBatch{}
	for rows.Next() {
		var areaID int64
		var b AreaBatch
		var yield float64
		if e = rows.Scan(&areaID, &b.ID, &b.PlantName, &b.CurrentQuantity, &b.SpaceUsage, &b.ExpectedReadyAt, &yield, &b.Status, &b.LayoutX, &b.LayoutY, &b.LayoutWidth, &b.LayoutHeight, &b.LayoutConfigured, &b.LayoutPolygon); e != nil {
			return nil, e
		}
		b.ExpectedQuantity = appbatch.ExpectedQuantity(b.CurrentQuantity, yield)
		out[areaID] = append(out[areaID], b)
	}
	return out, rows.Err()
}
func (r *Repository) CreateArea(ctx context.Context, nid, siteID int64, in AreaInput) (Area, error) {
	active := true
	if in.IsActive != nil {
		active = *in.IsActive
	}
	var id int64
	e := r.db.QueryRow(ctx, `INSERT INTO growing_areas(site_id,name,type,capacity_units,notes,is_active,sort_order) SELECT s.id,$3,$4,$5,nullif($6,''),$7,$8 FROM sites s WHERE s.id=$1 AND s.nursery_id=$2 RETURNING id`, siteID, nid, in.Name, in.Type, in.CapacityUnits, in.Notes, active, in.SortOrder).Scan(&id)
	if errors.Is(e, pgx.ErrNoRows) {
		return Area{}, ErrNotFound
	}
	if e != nil {
		return Area{}, e
	}
	return r.GetArea(ctx, nid, id, time.Now())
}
func (r *Repository) GetArea(ctx context.Context, nid, id int64, at time.Time) (Area, error) {
	var sid int64
	e := r.db.QueryRow(ctx, `SELECT a.site_id FROM growing_areas a JOIN sites s ON s.id=a.site_id WHERE a.id=$1 AND s.nursery_id=$2`, id, nid).Scan(&sid)
	if errors.Is(e, pgx.ErrNoRows) {
		return Area{}, ErrNotFound
	}
	if e != nil {
		return Area{}, e
	}
	xs, e := r.Areas(ctx, nid, sid, at, true)
	if e != nil {
		return Area{}, e
	}
	for _, a := range xs {
		if a.ID == id {
			return a, e
		}
	}
	return Area{}, ErrNotFound
}
func (r *Repository) UpdateArea(ctx context.Context, nid, id int64, in AreaInput) (Area, error) {
	active := true
	if in.IsActive != nil {
		active = *in.IsActive
	}
	tag, e := r.db.Exec(ctx, `UPDATE growing_areas a SET name=$3,type=$4,capacity_units=$5,notes=nullif($6,''),is_active=$7,sort_order=$8,updated_at=now() FROM sites s WHERE a.id=$1 AND a.site_id=s.id AND s.nursery_id=$2`, id, nid, in.Name, in.Type, in.CapacityUnits, in.Notes, active, in.SortOrder)
	if e != nil {
		return Area{}, e
	}
	if tag.RowsAffected() == 0 {
		return Area{}, ErrNotFound
	}
	return r.GetArea(ctx, nid, id, time.Now())
}
func (r *Repository) Overview(ctx context.Context, nid, id int64, at time.Time) (Overview, error) {
	s, e := r.Get(ctx, nid, id, at)
	if e != nil {
		return Overview{}, e
	}
	areas, e := r.Areas(ctx, nid, id, at, true)
	if e != nil {
		return Overview{}, e
	}
	var unassigned int
	r.db.QueryRow(ctx, `SELECT count(*) FROM production_batches WHERE nursery_id=$1 AND growing_area_id IS NULL AND status IN ('growing','ready')`, nid).Scan(&unassigned)
	return Overview{Site: s, At: at.Format(time.DateOnly), Capacity: s.Capacity, Areas: areas, UnassignedBatches: unassigned}, nil
}
func (r *Repository) AreaBelongs(ctx context.Context, nid, aid int64) bool {
	if aid == 0 {
		return true
	}
	var ok bool
	_ = r.db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM growing_areas a JOIN sites s ON s.id=a.site_id WHERE a.id=$1 AND s.nursery_id=$2 AND a.is_active AND s.is_active)`, aid, nid).Scan(&ok)
	return ok
}

func (r *Repository) UpdateBoundary(ctx context.Context, nid, id int64, in BoundaryInput) error {
	raw, err := json.Marshal(in.Points)
	if err != nil {
		return err
	}
	tag, err := r.db.Exec(ctx, `UPDATE growing_areas a SET layout_polygon=$3::jsonb,updated_at=now() FROM sites s WHERE a.id=$1 AND a.site_id=s.id AND s.nursery_id=$2`, id, nid, raw)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}
