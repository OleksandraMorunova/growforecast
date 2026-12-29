package api

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	account "growforecast/internal/modules/app/auth"
	opsauth "growforecast/internal/modules/ops/auth"
	"growforecast/internal/platform/httpx"
	"growforecast/internal/platform/telemetry"
)

func (s *Router) middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		started := time.Now()
		response := &responseWriter{ResponseWriter: w, status: 200}
		w.Header().Set("Content-Type", "application/json")
		if r.Header.Get("Origin") == s.AllowedOrigin {
			w.Header().Set("Access-Control-Allow-Origin", s.AllowedOrigin)
			w.Header().Set("Access-Control-Allow-Credentials", "true")
			w.Header().Add("Vary", "Origin")
		}
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, X-CSRF-Token")
		w.Header().Set("Access-Control-Allow-Methods", "GET,POST,PUT,DELETE,OPTIONS")
		if r.Method == http.MethodOptions {
			response.WriteHeader(204)
			return
		}
		defer func() {
			if recovered := recover(); recovered != nil {
				slog.ErrorContext(r.Context(), "request panic", "method", r.Method, "path", r.URL.Path)
				if !response.wroteHeader {
					httpx.Internal(response, errors.New("request panic"))
				}
			}
			level := slog.LevelInfo
			if response.status >= 500 {
				level = slog.LevelError
			} else if response.status >= 400 {
				level = slog.LevelWarn
			}
			slog.Log(r.Context(), level, "http request", "method", r.Method, "path", r.URL.Path, "status", response.status, "bytes", response.bytes, "duration_ms", time.Since(started).Milliseconds(), "remote_addr", r.RemoteAddr)
			if response.status >= 500 {
				persistCtx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 2*time.Second)
				defer cancel()
				requestID := w.Header().Get("X-Request-ID")
				tag, err := s.DB.Exec(persistCtx, `UPDATE system_errors SET last_seen_at=now(),occurrence_count=occurrence_count+1,request_id=$3 WHERE id=(SELECT id FROM system_errors WHERE resolved_at IS NULL AND source='api' AND path=$1 AND code=$2 ORDER BY last_seen_at DESC LIMIT 1)`, r.URL.Path, fmt.Sprintf("http_%d", response.status), requestID)
				if err == nil && tag.RowsAffected() == 0 {
					_, err = s.DB.Exec(persistCtx, `INSERT INTO system_errors(level,source,code,message,path,request_id) VALUES('error','api',$1,'Request failed with a server error',$2,$3)`, fmt.Sprintf("http_%d", response.status), r.URL.Path, requestID)
				}
				if err != nil {
					slog.ErrorContext(r.Context(), "system error persistence failed", "status", response.status, "path", r.URL.Path, "request_id", requestID, "timeout", errors.Is(persistCtx.Err(), context.DeadlineExceeded))
				}
			}
		}()
		if strings.HasPrefix(r.URL.Path, "/api/ops/") && !publicPath(r.URL.Path) {
			p, err := s.OpsAuth.Authenticate(r)
			if err != nil {
				httpx.WriteError(response, 401, "admin_authentication_required", "Admin sign in is required", nil)
				return
			}
			if r.Method != http.MethodGet && r.Method != http.MethodHead && !account.CsrfValid(r.Header.Get("X-CSRF-Token"), p.CSRFToken) {
				httpx.WriteError(response, 403, "csrf_failed", "The request could not be verified", nil)
				return
			}
			next.ServeHTTP(response, r.WithContext(context.WithValue(r.Context(), opsauth.OpsKey{}, p)))
			return
		}
		if publicPath(r.URL.Path) {
			next.ServeHTTP(response, r)
			return
		}
		cookie, err := r.Cookie(account.SessionCookie)
		if err != nil {
			httpx.WriteError(response, 401, "authentication_required", "Sign in to continue", nil)
			return
		}
		p, err := s.AppAuth.Accounts.Principal(r.Context(), cookie.Value)
		if errors.Is(err, account.ErrNotFound) {
			telemetry.Security(s.DB, r, "invalid_session", "warning", nil, nil)
			s.AppAuth.Cookie(response, "", -1)
			httpx.WriteError(response, 401, "authentication_required", "Sign in to continue", nil)
			return
		}
		if err != nil {
			httpx.Internal(response, err)
			return
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead && !account.CsrfValid(r.Header.Get("X-CSRF-Token"), p.CSRFToken) {
			httpx.WriteError(response, 403, "csrf_failed", "The request could not be verified. Refresh and try again.", nil)
			return
		}
		if !nurseryOptional(r.URL.Path) && p.Nursery == nil {
			httpx.WriteError(response, 409, "onboarding_required", "Create your nursery to continue", nil)
			return
		}
		next.ServeHTTP(response, r.WithContext(context.WithValue(r.Context(), account.PrincipalKey{}, p)))
	})
}
