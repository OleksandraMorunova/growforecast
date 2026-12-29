package auth

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/pquerna/otp"
	"github.com/pquerna/otp/totp"
	"golang.org/x/oauth2"
	appauth "growforecast/internal/modules/app/auth"
	opsaudit "growforecast/internal/modules/ops/audit"
	httpx "growforecast/internal/platform/httpx"
	telemetry "growforecast/internal/platform/telemetry"
	"image/png"
	"net/http"
	"net/mail"
	"net/url"
	"strings"
	"time"
)

type Handler struct {
	DB            *pgxpool.Pool
	Ops           Config
	SecureCookies bool
}

const OpsSessionCookie = "gf_ops_session"

const OpsPendingCookie = "gf_ops_pending"

type Config struct {
	AppBaseURL, EncryptionKey          string
	GoogleClientID, GoogleClientSecret string
	AppleClientID, AppleClientSecret   string
}

type Principal struct {
	ID          int64   `json:"id"`
	Email       string  `json:"email"`
	DisplayName *string `json:"display_name"`
	CSRFToken   string  `json:"csrf_token"`
}

type OpsKey struct{}

func OpsCurrent(r *http.Request) Principal {
	p, _ := r.Context().Value(OpsKey{}).(Principal)
	return p
}

func HashToken(v string) []byte { h := sha256.Sum256([]byte(v)); return h[:] }

func (s *Handler) OpsCookie(w http.ResponseWriter, name, value string, maxAge int) {
	http.SetCookie(w, &http.Cookie{Name: name, Value: value, Path: "/", HttpOnly: true, Secure: s.SecureCookies, SameSite: http.SameSiteLaxMode, MaxAge: maxAge, Expires: time.Now().Add(time.Duration(maxAge) * time.Second)})
}

func (s *Handler) OpsProvider(ctx context.Context, name string) (*oidc.Provider, *oauth2.Config, error) {
	var issuer, id, secret string
	switch name {
	case "google":
		issuer = "https://accounts.google.com"
		id = s.Ops.GoogleClientID
		secret = s.Ops.GoogleClientSecret
	case "apple":
		issuer = "https://appleid.apple.com"
		id = s.Ops.AppleClientID
		secret = s.Ops.AppleClientSecret
	default:
		return nil, nil, errors.New("provider unavailable")
	}
	if id == "" || secret == "" {
		return nil, nil, errors.New("provider unavailable")
	}
	p, err := oidc.NewProvider(ctx, issuer)
	if err != nil {
		return nil, nil, err
	}
	cfg := &oauth2.Config{ClientID: id, ClientSecret: secret, Endpoint: p.Endpoint(), RedirectURL: s.Ops.AppBaseURL + "/api/ops/auth/" + name + "/callback", Scopes: []string{oidc.ScopeOpenID, "email", "profile"}}
	return p, cfg, nil
}

func (s *Handler) OpsAuthStart(w http.ResponseWriter, r *http.Request) {
	provider := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/api/ops/auth/"), "/start")
	_, cfg, err := s.OpsProvider(r.Context(), provider)
	if err != nil {
		httpx.WriteError(w, 503, "provider_unavailable", "Admin identity provider is not configured", nil)
		return
	}
	state, _ := appauth.RandomToken()
	nonce, _ := appauth.RandomToken()
	_, err = s.DB.Exec(r.Context(), `INSERT INTO ops_oauth_states(state_hash,provider,nonce,expires_at) VALUES($1,$2,$3,now()+interval '10 minutes')`, HashToken(state), provider, nonce)
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	http.Redirect(w, r, cfg.AuthCodeURL(state, oidc.Nonce(nonce)), http.StatusFound)
}

func (s *Handler) OpsAuthCallback(w http.ResponseWriter, r *http.Request) {
	providerName := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/api/ops/auth/"), "/callback")
	state := r.URL.Query().Get("state")
	code := r.URL.Query().Get("code")
	var nonce string
	err := s.DB.QueryRow(r.Context(), `DELETE FROM ops_oauth_states WHERE state_hash=$1 AND provider=$2 AND expires_at>now() RETURNING nonce`, HashToken(state), providerName).Scan(&nonce)
	if err != nil {
		httpx.WriteError(w, 401, "admin_auth_failed", "Admin authentication failed", nil)
		return
	}
	provider, cfg, err := s.OpsProvider(r.Context(), providerName)
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	token, err := cfg.Exchange(r.Context(), code)
	if err != nil {
		telemetry.Security(s.DB, r, "admin_login_failure", "high", nil, nil)
		httpx.WriteError(w, 401, "admin_auth_failed", "Admin authentication failed", nil)
		return
	}
	raw, ok := token.Extra("id_token").(string)
	if !ok {
		httpx.WriteError(w, 401, "admin_auth_failed", "Admin authentication failed", nil)
		return
	}
	idToken, err := provider.Verifier(&oidc.Config{ClientID: cfg.ClientID}).Verify(r.Context(), raw)
	if err != nil {
		httpx.WriteError(w, 401, "admin_auth_failed", "Admin authentication failed", nil)
		return
	}
	var claims struct {
		Subject       string `json:"sub"`
		Email         string `json:"email"`
		Name          string `json:"name"`
		EmailVerified bool   `json:"email_verified"`
		Nonce         string `json:"nonce"`
	}
	if idToken.Claims(&claims) != nil || !claims.EmailVerified || claims.Subject == "" || claims.Nonce != nonce {
		httpx.WriteError(w, 401, "admin_auth_failed", "Admin authentication failed", nil)
		return
	}
	var adminID int64
	var active, totpEnabled bool
	err = s.DB.QueryRow(r.Context(), `SELECT id,is_active,totp_enabled FROM ops_admins WHERE provider=$1 AND lower(email)=lower($2) AND (provider_subject IS NULL OR provider_subject=$3)`, providerName, claims.Email, claims.Subject).Scan(&adminID, &active, &totpEnabled)
	if err != nil || !active {
		telemetry.Security(s.DB, r, "admin_login_failure", "high", nil, nil)
		httpx.WriteError(w, 403, "access_denied", "Access denied", nil)
		return
	}
	err = s.DB.QueryRow(r.Context(), `UPDATE ops_admins SET provider_subject=$2,display_name=COALESCE(NULLIF($3,''),display_name),updated_at=now() WHERE id=$1 AND is_active AND (provider_subject IS NULL OR provider_subject=$2) RETURNING id`, adminID, claims.Subject, claims.Name).Scan(&adminID)
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	pending, _ := appauth.RandomToken()
	_, err = s.DB.Exec(r.Context(), `INSERT INTO ops_pending_logins(token_hash,admin_id,expires_at) VALUES($1,$2,now()+interval '10 minutes')`, HashToken(pending), adminID)
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	s.OpsCookie(w, OpsPendingCookie, pending, 600)
	destination := "/ops/2fa"
	if !totpEnabled {
		destination = "/ops/2fa/setup"
	}
	http.Redirect(w, r, destination, http.StatusFound)
}

func (s *Handler) PendingAdmin(r *http.Request) (int64, error) {
	c, e := r.Cookie(OpsPendingCookie)
	if e != nil {
		return 0, e
	}
	var id int64
	e = s.DB.QueryRow(r.Context(), `SELECT p.admin_id FROM ops_pending_logins p JOIN ops_admins a ON a.id=p.admin_id WHERE p.token_hash=$1 AND p.expires_at>now() AND a.is_active`, HashToken(c.Value)).Scan(&id)
	return id, e
}

func (s *Handler) Encrypt(value string) (string, error) {
	key := sha256.Sum256([]byte(s.Ops.EncryptionKey + "growforecast-ops"))
	block, e := aes.NewCipher(key[:])
	if e != nil {
		return "", e
	}
	g, e := cipher.NewGCM(block)
	if e != nil {
		return "", e
	}
	nonce := make([]byte, g.NonceSize())
	if _, e = rand.Read(nonce); e != nil {
		return "", e
	}
	return base64.RawStdEncoding.EncodeToString(g.Seal(nonce, nonce, []byte(value), nil)), nil
}

func (s *Handler) Decrypt(value string) (string, error) {
	raw, e := base64.RawStdEncoding.DecodeString(value)
	if e != nil {
		return "", e
	}
	key := sha256.Sum256([]byte(s.Ops.EncryptionKey + "growforecast-ops"))
	block, e := aes.NewCipher(key[:])
	if e != nil {
		return "", e
	}
	g, e := cipher.NewGCM(block)
	if e != nil {
		return "", e
	}
	n := g.NonceSize()
	if len(raw) < n {
		return "", errors.New("invalid secret")
	}
	plain, e := g.Open(nil, raw[:n], raw[n:], nil)
	return string(plain), e
}

func recoveryCode() string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return strings.ToUpper(base64.RawURLEncoding.EncodeToString(b))
}

func (s *Handler) Ops2FASetup(w http.ResponseWriter, r *http.Request) {
	id, err := s.PendingAdmin(r)
	if err != nil {
		httpx.WriteError(w, 401, "authentication_required", "Restart admin sign in", nil)
		return
	}
	if r.Method == http.MethodGet {
		key, err := totp.Generate(totp.GenerateOpts{Issuer: "GrowForecast Ops", AccountName: fmt.Sprintf("admin-%d", id)})
		if err != nil {
			httpx.Internal(w, err)
			return
		}
		enc, _ := s.Encrypt(key.Secret())
		tag, updateErr := s.DB.Exec(r.Context(), `UPDATE ops_admins SET totp_secret=$2 WHERE id=$1 AND totp_enabled=false AND is_active`, id, enc)
		err = updateErr
		if err == nil && tag.RowsAffected() != 1 {
			httpx.WriteError(w, 409, "already_enrolled", "Two-factor authentication is already configured", nil)
			return
		}
		if err != nil {
			httpx.Internal(w, err)
			return
		}
		image, _ := key.Image(240, 240)
		var imageBuffer bytes.Buffer
		_ = png.Encode(&imageBuffer, image)
		httpx.WriteJSON(w, 200, map[string]string{"secret": key.Secret(), "otpauth_url": key.URL(), "qr_data_url": "data:image/png;base64," + base64.StdEncoding.EncodeToString(imageBuffer.Bytes())})
		return
	}
	s.Ops2FAVerify(w, r, true)
}

func (s *Handler) Ops2FAVerify(w http.ResponseWriter, r *http.Request, setup bool) {
	if r.Method != http.MethodPost {
		httpx.MethodNotAllowed(w)
		return
	}
	id, err := s.PendingAdmin(r)
	if err != nil {
		httpx.WriteError(w, 401, "authentication_required", "Restart admin sign in", nil)
		return
	}
	var in struct {
		Code string `json:"code"`
	}
	if !httpx.Decode(w, r, &in) {
		return
	}
	tx, err := s.DB.Begin(r.Context())
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	defer tx.Rollback(r.Context())
	// Serialize verification for this administrator; consume pending login,
	// TOTP counter/recovery code and create the session in the same transaction.
	var encrypted string
	var enabled bool
	var lastStep *int64
	err = tx.QueryRow(r.Context(), `SELECT totp_secret,totp_enabled,last_totp_step FROM ops_admins WHERE id=$1 AND is_active FOR UPDATE`, id).Scan(&encrypted, &enabled, &lastStep)
	if err != nil || setup == enabled {
		httpx.WriteError(w, 401, "admin_auth_failed", "Admin authentication failed", nil)
		return
	}
	cookie, _ := r.Cookie(OpsPendingCookie)
	var pendingID int64
	err = tx.QueryRow(r.Context(), `DELETE FROM ops_pending_logins WHERE token_hash=$1 AND admin_id=$2 AND expires_at>now() RETURNING admin_id`, HashToken(cookie.Value), id).Scan(&pendingID)
	if err != nil {
		httpx.WriteError(w, 401, "admin_auth_failed", "Admin authentication failed", nil)
		return
	}
	secret, decryptErr := s.Decrypt(encrypted)
	valid := false
	var matched int64
	step := time.Now().Unix() / 30
	if decryptErr == nil {
		for _, counter := range []int64{step, step - 1, step + 1} {
			ok, _ := totp.ValidateCustom(strings.ReplaceAll(in.Code, " ", ""), secret, time.Unix(counter*30, 0), totp.ValidateOpts{Period: 30, Skew: 0, Digits: otp.DigitsSix, Algorithm: otp.AlgorithmSHA1})
			if ok && (lastStep == nil || counter > *lastStep) {
				valid = true
				matched = counter
				break
			}
		}
	}
	if valid {
		_, err = tx.Exec(r.Context(), `UPDATE ops_admins SET last_totp_step=$2 WHERE id=$1`, id, matched)
	} else if !setup {
		tag, e := tx.Exec(r.Context(), `UPDATE ops_recovery_codes SET used_at=now() WHERE admin_id=$1 AND code_hash=$2 AND used_at IS NULL`, id, HashToken(strings.ToUpper(strings.TrimSpace(in.Code))))
		err = e
		valid = e == nil && tag.RowsAffected() == 1
	}
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	if !valid {
		_ = tx.Rollback(r.Context())
		telemetry.Security(s.DB, r, "admin_2fa_failure", "high", nil, &id)
		opsaudit.Record(s.DB, r, id, "admin_2fa_failed", "ops_admin", fmt.Sprint(id), nil)
		httpx.WriteError(w, 401, "invalid_2fa", "Verification code is invalid", nil)
		return
	}
	codes := []string{}
	if setup {
		_, err = tx.Exec(r.Context(), `DELETE FROM ops_recovery_codes WHERE admin_id=$1`, id)
		for i := 0; err == nil && i < 10; i++ {
			c := recoveryCode()
			codes = append(codes, c)
			_, err = tx.Exec(r.Context(), `INSERT INTO ops_recovery_codes(admin_id,code_hash) VALUES($1,$2)`, id, HashToken(c))
		}
		if err == nil {
			_, err = tx.Exec(r.Context(), `UPDATE ops_admins SET totp_enabled=true,updated_at=now() WHERE id=$1`, id)
		}
	}
	token, _ := appauth.RandomToken()
	csrf, _ := appauth.RandomToken()
	if err == nil {
		_, err = tx.Exec(r.Context(), `INSERT INTO ops_sessions(admin_id,token_hash,csrf_token,expires_at,last_2fa_at) VALUES($1,$2,$3,now()+interval '8 hours',now())`, id, HashToken(token), csrf)
	}
	if err == nil {
		_, err = tx.Exec(r.Context(), `DELETE FROM ops_pending_logins WHERE admin_id=$1`, id)
	}
	if err == nil {
		_, err = tx.Exec(r.Context(), `UPDATE ops_admins SET last_login_at=now() WHERE id=$1`, id)
	}
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	if err = tx.Commit(r.Context()); err != nil {
		httpx.Internal(w, err)
		return
	}
	s.OpsCookie(w, OpsSessionCookie, token, 8*3600)
	s.OpsCookie(w, OpsPendingCookie, "", -1)
	opsaudit.Record(s.DB, r, id, "admin_login_success", "ops_admin", fmt.Sprint(id), nil)
	httpx.WriteJSON(w, 200, map[string]any{"recovery_codes": codes, "redirect": "/ops"})
}

func (s *Handler) OpsMe(w http.ResponseWriter, r *http.Request) {
	httpx.WriteJSON(w, 200, OpsCurrent(r))
}

func (s *Handler) OpsLogout(w http.ResponseWriter, r *http.Request) {
	if c, e := r.Cookie(OpsSessionCookie); e == nil {
		_, _ = s.DB.Exec(r.Context(), `DELETE FROM ops_sessions WHERE token_hash=$1`, HashToken(c.Value))
	}
	s.OpsCookie(w, OpsSessionCookie, "", -1)
	w.WriteHeader(204)
}

func (s *Handler) OpsRecoveryRegenerate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		httpx.MethodNotAllowed(w)
		return
	}
	p := OpsCurrent(r)
	c, err := r.Cookie(OpsSessionCookie)
	if err != nil {
		httpx.WriteError(w, 401, "authentication_required", "Admin sign in is required", nil)
		return
	}
	var recent bool
	_ = s.DB.QueryRow(r.Context(), `SELECT last_2fa_at>now()-interval '10 minutes' FROM ops_sessions WHERE token_hash=$1`, HashToken(c.Value)).Scan(&recent)
	if !recent {
		httpx.WriteError(w, 403, "recent_2fa_required", "Sign in with 2FA again before regenerating recovery codes", nil)
		return
	}
	tx, err := s.DB.Begin(r.Context())
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	defer tx.Rollback(r.Context())
	var lockedID int64
	if err = tx.QueryRow(r.Context(), `SELECT id FROM ops_admins WHERE id=$1 AND is_active FOR UPDATE`, p.ID).Scan(&lockedID); err != nil {
		httpx.Internal(w, err)
		return
	}
	_, err = tx.Exec(r.Context(), `DELETE FROM ops_recovery_codes WHERE admin_id=$1`, p.ID)
	codes := []string{}
	for i := 0; err == nil && i < 10; i++ {
		code := recoveryCode()
		codes = append(codes, code)
		_, err = tx.Exec(r.Context(), `INSERT INTO ops_recovery_codes(admin_id,code_hash) VALUES($1,$2)`, p.ID, HashToken(code))
	}
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	if err = tx.Commit(r.Context()); err != nil {
		httpx.Internal(w, err)
		return
	}
	opsaudit.Record(s.DB, r, p.ID, "admin_recovery_codes_regenerated", "ops_admin", fmt.Sprint(p.ID), nil)
	httpx.WriteJSON(w, 200, map[string]any{"recovery_codes": codes})
}

func (s *Handler) Authenticate(r *http.Request) (Principal, error) {
	c, e := r.Cookie(OpsSessionCookie)
	if e != nil {
		return Principal{}, e
	}
	var p Principal
	e = s.DB.QueryRow(r.Context(), `SELECT a.id,a.email,a.display_name,s.csrf_token FROM ops_sessions s JOIN ops_admins a ON a.id=s.admin_id WHERE s.token_hash=$1 AND s.expires_at>now() AND a.is_active AND a.totp_enabled`, HashToken(c.Value)).Scan(&p.ID, &p.Email, &p.DisplayName, &p.CSRFToken)
	return p, e
}

func safeRedirect(base, path string) string {
	u, _ := url.Parse(base)
	u.Path = path
	return u.String()
}

func (s *Handler) OpsAdmins(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		rows, err := s.DB.Query(r.Context(), `SELECT id,email,provider,display_name,is_active,totp_enabled,created_at,last_login_at FROM ops_admins ORDER BY is_active DESC,email`)
		if err != nil {
			httpx.Internal(w, err)
			return
		}
		defer rows.Close()
		items := []map[string]any{}
		for rows.Next() {
			var id int64
			var emailAddr, provider string
			var name *string
			var active, totpEnabled bool
			var created time.Time
			var last *time.Time
			_ = rows.Scan(&id, &emailAddr, &provider, &name, &active, &totpEnabled, &created, &last)
			items = append(items, map[string]any{"id": id, "email": emailAddr, "provider": provider, "display_name": name, "is_active": active, "totp_enabled": totpEnabled, "created_at": created, "last_login_at": last})
		}
		httpx.WriteJSON(w, 200, items)
		return
	}
	if r.Method != http.MethodPost {
		httpx.MethodNotAllowed(w)
		return
	}
	var in struct {
		Email       string `json:"email"`
		Provider    string `json:"provider"`
		DisplayName string `json:"display_name"`
	}
	if !httpx.Decode(w, r, &in) {
		return
	}
	in.Email = strings.ToLower(strings.TrimSpace(in.Email))
	in.Provider = strings.ToLower(strings.TrimSpace(in.Provider))
	fields := map[string]string{}
	if address, err := mail.ParseAddress(in.Email); err != nil || address.Address != in.Email {
		fields["email"] = "Enter a valid email address"
	}
	if in.Provider != "google" && in.Provider != "apple" {
		fields["provider"] = "Choose Google or Apple"
	}
	if len(fields) > 0 {
		httpx.Validation(w, fields)
		return
	}
	var id int64
	err := s.DB.QueryRow(r.Context(), `INSERT INTO ops_admins(email,provider,display_name) VALUES($1,$2,NULLIF($3,'')) ON CONFLICT(provider,email) DO UPDATE SET is_active=true,display_name=COALESCE(NULLIF(EXCLUDED.display_name,''),ops_admins.display_name),updated_at=now() RETURNING id`, in.Email, in.Provider, strings.TrimSpace(in.DisplayName)).Scan(&id)
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	opsaudit.Record(s.DB, r, OpsCurrent(r).ID, "ops_admin_allowlisted", "ops_admin", fmt.Sprint(id), map[string]string{"email": in.Email, "provider": in.Provider})
	httpx.WriteJSON(w, 201, map[string]any{"id": id})
}

func (s *Handler) OpsAdminItem(w http.ResponseWriter, r *http.Request) {
	id, action, err := httpx.ParseIDPath(r.URL.Path, "/api/ops/admins/")
	if err != nil || action != "status" || r.Method != http.MethodPut {
		httpx.NotFound(w)
		return
	}
	admin := OpsCurrent(r)
	if id == admin.ID {
		httpx.WriteError(w, 409, "cannot_disable_self", "You cannot disable your own administrator account", nil)
		return
	}
	var in struct {
		Active bool   `json:"active"`
		Reason string `json:"reason"`
	}
	if !httpx.Decode(w, r, &in) {
		return
	}
	if strings.TrimSpace(in.Reason) == "" {
		httpx.Validation(w, map[string]string{"reason": "A reason is required"})
		return
	}
	tag, err := s.DB.Exec(r.Context(), `UPDATE ops_admins SET is_active=$2,updated_at=now() WHERE id=$1`, id, in.Active)
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	if tag.RowsAffected() == 0 {
		httpx.NotFound(w)
		return
	}
	if !in.Active {
		_, _ = s.DB.Exec(r.Context(), `DELETE FROM ops_sessions WHERE admin_id=$1`, id)
	}
	actionName := "ops_admin_enabled"
	if !in.Active {
		actionName = "ops_admin_disabled"
	}
	opsaudit.Record(s.DB, r, admin.ID, actionName, "ops_admin", fmt.Sprint(id), map[string]string{"reason": in.Reason})
	w.WriteHeader(204)
}
