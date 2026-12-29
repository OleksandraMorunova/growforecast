package httpx

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
)

func ClientIP(r *http.Request) string { return strings.Split(r.RemoteAddr, ":")[0] }

func ParseIDPath(path, prefix string) (int64, string, error) {
	var id int64
	rest := strings.TrimPrefix(path, prefix)
	parts := strings.Split(strings.Trim(rest, "/"), "/")
	if len(parts) == 0 {
		return 0, "", errors.New("bad path")
	}
	_, err := fmt.Sscanf(parts[0], "%d", &id)
	action := ""
	if len(parts) > 1 {
		action = parts[1]
	}
	return id, action, err
}

func Decode(w http.ResponseWriter, r *http.Request, v any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	if err := d.Decode(v); err != nil {
		BadRequest(w, "Request body must be valid JSON")
		return false
	}
	if err := d.Decode(&struct{}{}); err != io.EOF {
		BadRequest(w, "Request body must contain one JSON object")
		return false
	}
	return true
}

func ItemID(w http.ResponseWriter, path, prefix string) (int64, bool) {
	raw := strings.Trim(strings.TrimPrefix(path, prefix), "/")
	if strings.Contains(raw, "/") {
		NotFound(w)
		return 0, false
	}
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id <= 0 {
		NotFound(w)
		return 0, false
	}
	return id, true
}

func FmtError(format string, args ...any) error { return fmt.Errorf(format, args...) }

func HandleNotFound(w http.ResponseWriter, err, target error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, target) {
		NotFound(w)
	} else {
		Internal(w, err)
	}
	return true
}

func WriteJSON(w http.ResponseWriter, status int, v any) {
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func Validation(w http.ResponseWriter, fields map[string]string) {
	WriteJSON(w, 422, map[string]any{"error": map[string]any{"code": "validation_failed", "message": "Validation failed", "fields": fields}})
}

func BadRequest(w http.ResponseWriter, msg string) {
	WriteJSON(w, 400, map[string]any{"error": map[string]string{"code": "bad_request", "message": msg}})
}

func NotFound(w http.ResponseWriter) {
	WriteJSON(w, 404, map[string]any{"error": map[string]string{"code": "not_found", "message": "The requested resource was not found"}})
}

func MethodNotAllowed(w http.ResponseWriter) {
	WriteJSON(w, 405, map[string]any{"error": map[string]string{"code": "method_not_allowed", "message": "Method not allowed"}})
}

func Internal(w http.ResponseWriter, err error) {
	slog.Error("request failed", "error", err)
	WriteJSON(w, 500, map[string]any{"error": map[string]string{"code": "internal_error", "message": "The request could not be completed"}})
}

func WriteError(w http.ResponseWriter, status int, code, message string, fields map[string]string) {
	e := map[string]any{"code": code, "message": message}
	if len(fields) > 0 {
		e["fields"] = fields
	}
	WriteJSON(w, status, map[string]any{"error": e})
}

func JsonBytes(v any) []byte {
	b, _ := json.Marshal(v)
	if string(b) == "null" {
		return []byte("{}")
	}
	return b
}
