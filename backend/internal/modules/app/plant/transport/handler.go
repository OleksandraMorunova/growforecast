package transport

import (
	"github.com/jackc/pgx/v5/pgxpool"
	appauth "growforecast/internal/modules/app/auth"
	appplant "growforecast/internal/modules/app/plant"
	appsubscription "growforecast/internal/modules/app/subscription"
	httpx "growforecast/internal/platform/httpx"
	telemetry "growforecast/internal/platform/telemetry"
	"io"
	"net/http"
	"strconv"
	"strings"
)

type Handler struct {
	DB     *pgxpool.Pool
	Plans  *appsubscription.Service
	Plants *appplant.Repository
}

func (s *Handler) PlantsCollection(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		items, err := s.Plants.List(r.Context(), appauth.NurseryID(r))
		if err != nil {
			httpx.Internal(w, err)
			return
		}
		httpx.WriteJSON(w, 200, items)
	case http.MethodPost:
		var in appplant.Input
		if !httpx.Decode(w, r, &in) {
			return
		}
		if in.SpaceUnits == 0 {
			in.SpaceUnits = 1
		}
		if fields := in.Validate(); len(fields) > 0 {
			httpx.Validation(w, fields)
			return
		}
		if !s.Plans.AllowCreate(w, r, appsubscription.ResourcePlants) {
			return
		}
		p, err := s.Plants.Create(r.Context(), appauth.NurseryID(r), in)
		if err != nil {
			httpx.Internal(w, err)
			return
		}
		telemetry.Event(s.DB, r, appauth.NurseryID(r), appauth.Current(r).User.ID, "plant_created", map[string]any{"plant_id": p.ID})
		httpx.WriteJSON(w, 201, p)
	default:
		httpx.MethodNotAllowed(w)
	}
}

func (s *Handler) PlantItem(w http.ResponseWriter, r *http.Request) {
	parts := strings.Split(strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/plants/"), "/"), "/")
	if len(parts) < 1 || len(parts) > 2 {
		httpx.NotFound(w)
		return
	}
	id, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil || id <= 0 {
		httpx.NotFound(w)
		return
	}
	if len(parts) == 2 {
		if parts[1] != "image" {
			httpx.NotFound(w)
			return
		}
		s.PlantImage(w, r, id)
		return
	}
	switch r.Method {
	case http.MethodGet:
		p, err := s.Plants.Get(r.Context(), appauth.NurseryID(r), id)
		if httpx.HandleNotFound(w, err, appplant.ErrNotFound) {
			return
		}
		httpx.WriteJSON(w, 200, p)
	case http.MethodPut:
		var in appplant.Input
		if !httpx.Decode(w, r, &in) {
			return
		}
		if in.SpaceUnits == 0 {
			in.SpaceUnits = 1
		}
		if fields := in.Validate(); len(fields) > 0 {
			httpx.Validation(w, fields)
			return
		}
		p, err := s.Plants.Update(r.Context(), appauth.NurseryID(r), id, in)
		if httpx.HandleNotFound(w, err, appplant.ErrNotFound) {
			return
		}
		httpx.WriteJSON(w, 200, p)
	case http.MethodDelete:
		if httpx.HandleNotFound(w, s.Plants.Delete(r.Context(), appauth.NurseryID(r), id), appplant.ErrNotFound) {
			return
		}
		w.WriteHeader(http.StatusNoContent)
	default:
		httpx.MethodNotAllowed(w)
	}
}

const maxPlantImageBytes = 5 << 20

func (s *Handler) PlantImage(w http.ResponseWriter, r *http.Request, id int64) {
	switch r.Method {
	case http.MethodGet:
		image, err := s.Plants.GetImage(r.Context(), appauth.NurseryID(r), id)
		if httpx.HandleNotFound(w, err, appplant.ErrNotFound) {
			return
		}
		w.Header().Set("Content-Type", image.ContentType)
		w.Header().Set("Cache-Control", "public, max-age=86400")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(image.Data)
	case http.MethodPost:
		r.Body = http.MaxBytesReader(w, r.Body, maxPlantImageBytes+(1<<20))
		if err := r.ParseMultipartForm(maxPlantImageBytes); err != nil {
			httpx.BadRequest(w, "Image upload is invalid or larger than 5 MB")
			return
		}
		file, _, err := r.FormFile("image")
		if err != nil {
			httpx.Validation(w, map[string]string{"image": "Choose an image to upload"})
			return
		}
		defer file.Close()
		data, err := io.ReadAll(io.LimitReader(file, maxPlantImageBytes+1))
		if err != nil {
			httpx.BadRequest(w, "Image could not be read")
			return
		}
		if len(data) == 0 || len(data) > maxPlantImageBytes {
			httpx.Validation(w, map[string]string{"image": "Image must be between 1 byte and 5 MB"})
			return
		}
		contentType := http.DetectContentType(data)
		if contentType != "image/jpeg" && contentType != "image/png" && contentType != "image/webp" {
			httpx.Validation(w, map[string]string{"image": "Use a JPEG, PNG, or WebP image"})
			return
		}
		if err = s.Plants.SetImage(r.Context(), appauth.NurseryID(r), id, data, contentType); httpx.HandleNotFound(w, err, appplant.ErrNotFound) {
			return
		}
		p, err := s.Plants.Get(r.Context(), appauth.NurseryID(r), id)
		if httpx.HandleNotFound(w, err, appplant.ErrNotFound) {
			return
		}
		httpx.WriteJSON(w, http.StatusOK, p)
	case http.MethodDelete:
		if httpx.HandleNotFound(w, s.Plants.DeleteImage(r.Context(), appauth.NurseryID(r), id), appplant.ErrNotFound) {
			return
		}
		w.WriteHeader(http.StatusNoContent)
	default:
		httpx.MethodNotAllowed(w)
	}
}
