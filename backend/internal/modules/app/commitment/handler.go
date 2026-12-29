package commitment

import (
	"errors"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	appauth "growforecast/internal/modules/app/auth"
	appbatch "growforecast/internal/modules/app/batch"
	appforecast "growforecast/internal/modules/app/forecast"
	appsubscription "growforecast/internal/modules/app/subscription"
	httpx "growforecast/internal/platform/httpx"
	"net/http"
	"strconv"
	"strings"
	"time"
)

type Handler struct {
	DB    *pgxpool.Pool
	Plans *appsubscription.Service
}

type commitmentInput struct {
	PlantID      int64  `json:"plant_id"`
	CustomerName string `json:"customer_name"`
	Quantity     int    `json:"quantity"`
	RequiredAt   string `json:"required_at"`
	Notes        string `json:"notes"`
	Status       string `json:"status"`
}

func (in commitmentInput) fields() map[string]string {
	f := map[string]string{}
	if in.PlantID < 1 {
		f["plant_id"] = "Choose a plant"
	}
	if strings.TrimSpace(in.CustomerName) == "" {
		f["customer_name"] = "Customer name is required"
	}
	if in.Quantity < 1 {
		f["quantity"] = "Quantity must be greater than zero"
	}
	if _, e := time.Parse(time.DateOnly, in.RequiredAt); e != nil {
		f["required_at"] = "Choose a valid date"
	}
	if in.Status != "" && in.Status != "active" && in.Status != "fulfilled" && in.Status != "cancelled" {
		f["status"] = "Status is invalid"
	}
	return f
}

func (s *Handler) CommitmentsCollection(w http.ResponseWriter, r *http.Request) {
	if !s.Plans.AllowFeature(w, r, appsubscription.FeatureCommitments) {
		return
	}
	switch r.Method {
	case http.MethodGet:
		rows, e := s.DB.Query(r.Context(), `SELECT c.id,c.plant_id,concat_ws(' ',p.name,nullif(p.variety,''))||' / '||p.container_size,c.customer_name,c.quantity,c.required_at,c.notes,c.status,c.created_at
		 FROM commitments c JOIN plants p ON p.id=c.plant_id AND p.nursery_id=c.nursery_id WHERE c.nursery_id=$1 ORDER BY c.required_at,c.id`, appauth.NurseryID(r))
		if e != nil {
			httpx.Internal(w, e)
			return
		}
		defer rows.Close()
		type commitmentRow struct {
			id, plantID                       int64
			appplant, customer, notes, status string
			quantity                          int
			requiredAt, created               time.Time
		}
		items := []commitmentRow{}
		for rows.Next() {
			var item commitmentRow
			if e = rows.Scan(&item.id, &item.plantID, &item.appplant, &item.customer, &item.quantity, &item.requiredAt, &item.notes, &item.status, &item.created); e != nil {
				httpx.Internal(w, e)
				return
			}
			items = append(items, item)
		}
		if e = rows.Err(); e != nil {
			httpx.Internal(w, e)
			return
		}
		rows.Close()
		batchRows, e := s.DB.Query(r.Context(), `SELECT plant_id,current_quantity,expected_yield,expected_ready_at,status FROM production_batches WHERE nursery_id=$1 AND status IN ('growing','ready')`, appauth.NurseryID(r))
		if e != nil {
			httpx.Internal(w, e)
			return
		}
		batches := []appforecast.Batch{}
		for batchRows.Next() {
			var b appforecast.Batch
			var yield float64
			if e = batchRows.Scan(&b.PlantID, &b.CurrentQuantity, &yield, &b.ExpectedReadyAt, &b.Status); e != nil {
				batchRows.Close()
				httpx.Internal(w, e)
				return
			}
			b.ExpectedQuantity = appbatch.ExpectedQuantity(b.CurrentQuantity, yield)
			batches = append(batches, b)
		}
		if e = batchRows.Err(); e != nil {
			batchRows.Close()
			httpx.Internal(w, e)
			return
		}
		batchRows.Close()
		reservations := make([]Reservation, 0, len(items))
		for _, item := range items {
			reservations = append(reservations, Reservation{ID: item.id, PlantID: item.plantID, Quantity: item.quantity, RequiredAt: item.requiredAt, Status: item.status})
		}
		allocated := Allocate(reservations, batches)
		out := []map[string]any{}
		for _, item := range items {
			a := allocated[item.id]
			out = append(out, map[string]any{"id": item.id, "plant_id": item.plantID, "plant_name": item.appplant, "customer_name": item.customer, "quantity": item.quantity, "required_at": item.requiredAt.Format(time.DateOnly), "notes": item.notes, "status": item.status, "available": a.Before, "gross_expected": a.GrossExpected, "committed": a.Committed, "net_available": a.NetAvailable, "available_to_promise": a.AvailableToPromise, "shortage": a.Shortage, "uncovered_quantity": a.UncoveredQuantity, "created_at": item.created})
		}
		httpx.WriteJSON(w, 200, out)
	case http.MethodPost:
		var in commitmentInput
		if !httpx.Decode(w, r, &in) {
			return
		}
		if f := in.fields(); len(f) > 0 {
			httpx.Validation(w, f)
			return
		}
		if in.Status == "" {
			in.Status = "active"
		}
		var id int64
		e := s.DB.QueryRow(r.Context(), `INSERT INTO commitments(nursery_id,plant_id,customer_name,quantity,required_at,notes,status) SELECT $1,p.id,$3,$4,$5,$6,$7 FROM plants p WHERE p.id=$2 AND p.nursery_id=$1 RETURNING id`, appauth.NurseryID(r), in.PlantID, strings.TrimSpace(in.CustomerName), in.Quantity, in.RequiredAt, in.Notes, in.Status).Scan(&id)
		if errors.Is(e, pgx.ErrNoRows) {
			httpx.NotFound(w)
			return
		}
		if e != nil {
			httpx.Internal(w, e)
			return
		}
		httpx.WriteJSON(w, 201, map[string]any{"id": id})
	default:
		httpx.MethodNotAllowed(w)
	}
}

func (s *Handler) CommitmentItem(w http.ResponseWriter, r *http.Request) {
	if !s.Plans.AllowFeature(w, r, appsubscription.FeatureCommitments) {
		return
	}
	id, e := strconv.ParseInt(strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/commitments/"), "/"), 10, 64)
	if e != nil {
		httpx.NotFound(w)
		return
	}
	switch r.Method {
	case http.MethodPut:
		var in commitmentInput
		if !httpx.Decode(w, r, &in) {
			return
		}
		if f := in.fields(); len(f) > 0 {
			httpx.Validation(w, f)
			return
		}
		tag, e := s.DB.Exec(r.Context(), `UPDATE commitments c SET plant_id=p.id,customer_name=$4,quantity=$5,required_at=$6,notes=$7,status=coalesce(nullif($8,''),c.status),updated_at=now() FROM plants p WHERE c.id=$1 AND c.nursery_id=$2 AND p.id=$3 AND p.nursery_id=$2`, id, appauth.NurseryID(r), in.PlantID, strings.TrimSpace(in.CustomerName), in.Quantity, in.RequiredAt, in.Notes, in.Status)
		if e != nil {
			httpx.Internal(w, e)
			return
		}
		if tag.RowsAffected() == 0 {
			httpx.NotFound(w)
			return
		}
		httpx.WriteJSON(w, 200, map[string]any{"id": id})
	case http.MethodDelete:
		tag, e := s.DB.Exec(r.Context(), `DELETE FROM commitments WHERE id=$1 AND nursery_id=$2`, id, appauth.NurseryID(r))
		if e != nil {
			httpx.Internal(w, e)
			return
		}
		if tag.RowsAffected() == 0 {
			httpx.NotFound(w)
			return
		}
		w.WriteHeader(204)
	default:
		httpx.MethodNotAllowed(w)
	}
}
