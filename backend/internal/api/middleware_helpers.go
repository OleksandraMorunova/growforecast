package api

import (
	"net/http"
	"strings"
)

func publicPath(path string) bool {
	return path == "/api/health" || path == "/api/auth/register" || path == "/api/auth/login" || strings.HasPrefix(path, "/api/public/availability/") || strings.HasPrefix(path, "/api/ops/auth/google/") || strings.HasPrefix(path, "/api/ops/auth/apple/") || path == "/api/ops/auth/2fa/setup" || path == "/api/ops/auth/2fa/verify"
}
func nurseryOptional(path string) bool {
	return path == "/api/auth/me" || path == "/api/auth/logout" || path == "/api/onboarding" || strings.HasPrefix(path, "/api/account/")
}

type responseWriter struct {
	http.ResponseWriter
	status      int
	bytes       int
	wroteHeader bool
}

func (w *responseWriter) WriteHeader(status int) {
	if w.wroteHeader {
		return
	}
	w.status, w.wroteHeader = status, true
	w.ResponseWriter.WriteHeader(status)
}
func (w *responseWriter) Write(data []byte) (int, error) {
	if !w.wroteHeader {
		w.WriteHeader(200)
	}
	n, err := w.ResponseWriter.Write(data)
	w.bytes += n
	return n, err
}
