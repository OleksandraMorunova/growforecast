package auth

import (
	"crypto/subtle"
	"errors"
	"github.com/jackc/pgx/v5/pgxpool"
	httpx "growforecast/internal/platform/httpx"
	telemetry "growforecast/internal/platform/telemetry"
	"net/http"
	"net/mail"
	"strings"
	"time"
)

type Handler struct {
	Accounts      *Repository
	DB            *pgxpool.Pool
	SecureCookies bool
	SessionTTL    time.Duration
}

const SessionCookie = "gf_session"

type PrincipalKey struct{}

func Current(r *http.Request) Principal {
	p, _ := r.Context().Value(PrincipalKey{}).(Principal)
	return p
}

func NurseryID(r *http.Request) int64 {
	p := Current(r)
	if p.Nursery == nil {
		return 0
	}
	return p.Nursery.ID
}

func (s *Handler) Cookie(w http.ResponseWriter, value string, maxAge int) {
	http.SetCookie(w, &http.Cookie{Name: SessionCookie, Value: value, Path: "/", HttpOnly: true, Secure: s.SecureCookies, SameSite: http.SameSiteLaxMode, MaxAge: maxAge, Expires: time.Now().Add(time.Duration(maxAge) * time.Second)})
}

func PasswordMessage(password string) string {
	if len(password) < 12 {
		return "Password must contain at least 12 characters"
	}
	var upper, lower, digit, symbol bool
	for _, char := range password {
		switch {
		case char >= 'A' && char <= 'Z':
			upper = true
		case char >= 'a' && char <= 'z':
			lower = true
		case char >= '0' && char <= '9':
			digit = true
		default:
			symbol = true
		}
	}
	if !upper || !lower || !digit || !symbol {
		return "Password must include an uppercase letter, lowercase letter, number, and special character"
	}
	return ""
}

func ValidAccount(name, email, password string) map[string]string {
	f := map[string]string{}
	if len(strings.TrimSpace(name)) < 2 {
		f["name"] = "Name must contain at least 2 characters"
	}
	address, err := mail.ParseAddress(email)
	if err != nil || address.Address != strings.TrimSpace(email) {
		f["email"] = "Enter a valid email address"
	}
	if message := PasswordMessage(password); message != "" {
		f["password"] = message
	}
	return f
}

func validLocale(locale *string) bool {
	if locale == nil {
		return true
	}
	for _, supported := range []string{"en", "uk", "es", "he", "pl", "de", "fr", "pt-BR", "it", "nl"} {
		if *locale == supported {
			return true
		}
	}
	return false
}

func (s *Handler) Register(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		httpx.MethodNotAllowed(w)
		return
	}
	var in struct {
		Name     string `json:"name"`
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if !httpx.Decode(w, r, &in) {
		return
	}
	if f := ValidAccount(in.Name, in.Email, in.Password); len(f) > 0 {
		httpx.Validation(w, f)
		return
	}
	u, err := s.Accounts.Register(r.Context(), in.Name, in.Email, in.Password)
	if errors.Is(err, ErrEmailExists) {
		httpx.Validation(w, map[string]string{"email": "An account with this email already exists"})
		return
	}
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	_, _ = s.DB.Exec(r.Context(), `INSERT INTO product_events(user_id,event_type) VALUES($1,'user_registered')`, u.ID)
	token, csrf, err := s.Accounts.CreateSession(r.Context(), u.ID, s.SessionTTL)
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	s.Cookie(w, token, int(s.SessionTTL.Seconds()))
	httpx.WriteJSON(w, 201, Principal{User: u, CSRFToken: csrf})
}

func (s *Handler) Login(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		httpx.MethodNotAllowed(w)
		return
	}
	var in struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if !httpx.Decode(w, r, &in) {
		return
	}
	u, err := s.Accounts.Login(r.Context(), in.Email, in.Password)
	if err != nil {
		telemetry.Security(s.DB, r, "repeated_login_failure", "warning", nil, nil)
		httpx.WriteError(w, 401, "invalid_credentials", "Email or password is incorrect", nil)
		return
	}
	_, _ = s.DB.Exec(r.Context(), `INSERT INTO product_events(user_id,event_type) VALUES($1,'login_success')`, u.ID)
	token, _, err := s.Accounts.CreateSession(r.Context(), u.ID, s.SessionTTL)
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	s.Cookie(w, token, int(s.SessionTTL.Seconds()))
	p, err := s.Accounts.Principal(r.Context(), token)
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	httpx.WriteJSON(w, 200, p)
}

func (s *Handler) Logout(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		httpx.MethodNotAllowed(w)
		return
	}
	if c, e := r.Cookie(SessionCookie); e == nil {
		_ = s.Accounts.DeleteSession(r.Context(), c.Value)
	}
	s.Cookie(w, "", -1)
	w.WriteHeader(http.StatusNoContent)
}

func (s *Handler) Me(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		httpx.MethodNotAllowed(w)
		return
	}
	httpx.WriteJSON(w, 200, Current(r))
}

func (s *Handler) Profile(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPut {
		httpx.MethodNotAllowed(w)
		return
	}
	var in struct {
		Name            string  `json:"name"`
		Email           string  `json:"email"`
		PreferredLocale *string `json:"preferred_locale"`
	}
	if !httpx.Decode(w, r, &in) {
		return
	}
	f := ValidAccount(in.Name, in.Email, "ValidPassword1!")
	delete(f, "password")
	if !validLocale(in.PreferredLocale) {
		f["preferred_locale"] = "Choose a supported language"
	}
	if len(f) > 0 {
		httpx.Validation(w, f)
		return
	}
	u, err := s.Accounts.UpdateProfile(r.Context(), Current(r).User.ID, in.Name, in.Email, in.PreferredLocale)
	if errors.Is(err, ErrEmailExists) {
		httpx.Validation(w, map[string]string{"email": "An account with this email already exists"})
		return
	}
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	httpx.WriteJSON(w, 200, u)
}

func (s *Handler) Password(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPut {
		httpx.MethodNotAllowed(w)
		return
	}
	var in struct {
		Current string `json:"current_password"`
		Next    string `json:"new_password"`
	}
	if !httpx.Decode(w, r, &in) {
		return
	}
	if message := PasswordMessage(in.Next); message != "" {
		httpx.Validation(w, map[string]string{"new_password": message})
		return
	}
	err := s.Accounts.ChangePassword(r.Context(), Current(r).User.ID, in.Current, in.Next)
	if errors.Is(err, ErrInvalidCredentials) {
		httpx.Validation(w, map[string]string{"current_password": "Current password is incorrect"})
		return
	}
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func CsrfValid(got, want string) bool {
	return len(got) > 0 && subtle.ConstantTimeCompare([]byte(got), []byte(want)) == 1
}
