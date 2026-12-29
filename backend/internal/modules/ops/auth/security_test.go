package auth

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/go-jose/go-jose/v4"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/pquerna/otp/totp"
	"growforecast/migrations"
)

func authDB(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not configured")
	}
	cfg, e := pgxpool.ParseConfig(dsn)
	if e != nil || !strings.HasSuffix(cfg.ConnConfig.Database, "_test") {
		t.Fatal("dedicated _test database required")
	}
	db, e := pgxpool.NewWithConfig(context.Background(), cfg)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(db.Close)
	if e = migrations.Run(context.Background(), db, "up"); e != nil {
		t.Fatal(e)
	}
	return db
}

type redirectTransport struct{ target string }

func (rt redirectTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.URL.Host != "accounts.google.com" && r.URL.Host != "appleid.apple.com" {
		return nil, fmt.Errorf("unexpected identity host")
	}
	clone := r.Clone(r.Context())
	u := *r.URL
	target, _ := url.Parse(rt.target)
	u.Host = target.Host
	u.Scheme = target.Scheme
	clone.URL = &u
	return http.DefaultTransport.RoundTrip(clone)
}
func TestControlledOIDCSecurity(t *testing.T) {
	db := authDB(t)
	ctx := context.Background()
	key, e := rsa.GenerateKey(rand.Reader, 2048)
	if e != nil {
		t.Fatal(e)
	}
	signer, e := jose.NewSigner(jose.SigningKey{Algorithm: jose.RS256, Key: key}, (&jose.SignerOptions{}).WithType("JWT").WithHeader("kid", "test"))
	if e != nil {
		t.Fatal(e)
	}
	for _, provider := range []string{"google", "apple"} {
		t.Run(provider, func(t *testing.T) {
			issuer := "https://accounts.google.com"
			if provider == "apple" {
				issuer = "https://appleid.apple.com"
			}
			var rawToken string
			idp := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				switch r.URL.Path {
				case "/.well-known/openid-configuration":
					json.NewEncoder(w).Encode(map[string]any{"issuer": issuer, "authorization_endpoint": issuer + "/authorize", "token_endpoint": issuer + "/token", "jwks_uri": issuer + "/keys", "id_token_signing_alg_values_supported": []string{"RS256"}})
				case "/keys":
					json.NewEncoder(w).Encode(jose.JSONWebKeySet{Keys: []jose.JSONWebKey{{Key: &key.PublicKey, KeyID: "test", Algorithm: "RS256", Use: "sig"}}})
				case "/token":
					json.NewEncoder(w).Encode(map[string]any{"access_token": "controlled", "token_type": "Bearer", "id_token": rawToken})
				default:
					w.WriteHeader(404)
				}
			}))
			defer idp.Close()
			client := &http.Client{Transport: redirectTransport{target: idp.URL}}
			identityCtx := oidc.ClientContext(ctx, client)
			h := &Handler{DB: db, SecureCookies: true, Ops: Config{AppBaseURL: "https://app.example.test", EncryptionKey: "test-only-key", GoogleClientID: "test-client", GoogleClientSecret: "test-secret", AppleClientID: "test-client", AppleClientSecret: "test-secret"}}
			for _, scenario := range []string{"valid", "not_allowlisted", "unverified", "wrong_state", "wrong_nonce", "subject_mismatch", "inactive", "expired_token", "wrong_audience"} {
				t.Run(scenario, func(t *testing.T) {
					email := fmt.Sprintf("oidc-%d@example.test", time.Now().UnixNano())
					var adminID int64
					if scenario != "not_allowlisted" {
						if e = db.QueryRow(ctx, `INSERT INTO ops_admins(email,provider) VALUES($1,$2) RETURNING id`, email, provider).Scan(&adminID); e != nil {
							t.Fatal(e)
						}
						defer db.Exec(ctx, `DELETE FROM ops_admins WHERE id=$1`, adminID)
					}
					if scenario == "subject_mismatch" {
						db.Exec(ctx, `UPDATE ops_admins SET provider_subject='different' WHERE id=$1`, adminID)
					}
					if scenario == "inactive" {
						db.Exec(ctx, `UPDATE ops_admins SET is_active=false WHERE id=$1`, adminID)
					}
					start := httptest.NewRecorder()
					h.OpsAuthStart(start, httptest.NewRequest("GET", "/api/ops/auth/"+provider+"/start", nil).WithContext(identityCtx))
					if start.Code != 302 {
						t.Fatal(start.Code, start.Body.String())
					}
					location, _ := url.Parse(start.Header().Get("Location"))
					state := location.Query().Get("state")
					nonce := location.Query().Get("nonce")
					defer db.Exec(ctx, `DELETE FROM ops_oauth_states WHERE state_hash=$1`, HashToken(state))
					claims := map[string]any{"iss": issuer, "aud": "test-client", "sub": "subject", "email": email, "email_verified": true, "nonce": nonce, "exp": time.Now().Add(time.Hour).Unix(), "iat": time.Now().Unix()}
					want := 302
					switch scenario {
					case "not_allowlisted", "subject_mismatch", "inactive":
						want = 403
					case "unverified":
						claims["email_verified"] = false
						want = 401
					case "wrong_nonce":
						claims["nonce"] = "incorrect"
						want = 401
					case "wrong_state":
						state = "incorrect"
						want = 401
					case "expired_token":
						claims["exp"] = time.Now().Add(-time.Hour).Unix()
						want = 401
					case "wrong_audience":
						claims["aud"] = "someone-else"
						want = 401
					}
					payload, _ := json.Marshal(claims)
					signed, e := signer.Sign(payload)
					if e != nil {
						t.Fatal(e)
					}
					rawToken, e = signed.CompactSerialize()
					if e != nil {
						t.Fatal(e)
					}
					call := func() *httptest.ResponseRecorder {
						w := httptest.NewRecorder()
						h.OpsAuthCallback(w, httptest.NewRequest("GET", "/api/ops/auth/"+provider+"/callback?code=controlled&state="+url.QueryEscape(state), nil).WithContext(identityCtx))
						return w
					}
					w := call()
					if w.Code != want {
						t.Fatalf("got %d want %d: %s", w.Code, want, w.Body.String())
					}
					if scenario == "valid" {
						cookies := w.Result().Cookies()
						if len(cookies) != 1 || !cookies[0].Secure || !cookies[0].HttpOnly || cookies[0].SameSite != http.SameSiteLaxMode || cookies[0].MaxAge != 600 {
							t.Fatal("unsafe pending cookie")
						}
						if again := call(); again.Code != 401 {
							t.Fatal("OAuth state reused")
						}
					}
				})
			}
		})
	}
}
func TestTOTPRecoveryAndSessionLifecycle(t *testing.T) {
	db := authDB(t)
	ctx := context.Background()
	h := &Handler{DB: db, SecureCookies: true, Ops: Config{EncryptionKey: "controlled-key"}}
	var id int64
	if e := db.QueryRow(ctx, `INSERT INTO ops_admins(email,provider) VALUES($1,'google') RETURNING id`, fmt.Sprintf("totp-%d@example.test", time.Now().UnixNano())).Scan(&id); e != nil {
		t.Fatal(e)
	}
	defer db.Exec(ctx, `DELETE FROM ops_admins WHERE id=$1`, id)
	pending := func() string {
		v := fmt.Sprint(time.Now().UnixNano())
		if _, e := db.Exec(ctx, `INSERT INTO ops_pending_logins(token_hash,admin_id,expires_at) VALUES($1,$2,now()+interval '10 minutes')`, HashToken(v), id); e != nil {
			t.Fatal(e)
		}
		return v
	}
	call := func(code string, setup bool) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		r := httptest.NewRequest("POST", "/api/ops/auth/2fa/verify", strings.NewReader(fmt.Sprintf(`{"code":%q}`, code)))
		r.AddCookie(&http.Cookie{Name: OpsPendingCookie, Value: pending()})
		h.Ops2FAVerify(w, r, setup)
		return w
	}
	r := httptest.NewRequest("GET", "/api/ops/auth/2fa/setup", nil)
	r.AddCookie(&http.Cookie{Name: OpsPendingCookie, Value: pending()})
	w := httptest.NewRecorder()
	h.Ops2FASetup(w, r)
	if w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	var setup map[string]string
	json.Unmarshal(w.Body.Bytes(), &setup)
	secret := setup["secret"]
	if secret == "" {
		t.Fatal("no setup secret")
	}
	for _, code := range []string{"bad", func() string { v, _ := totp.GenerateCode(secret, time.Now().Add(-5*time.Minute)); return v }()} {
		if call(code, true).Code != 401 {
			t.Fatal("invalid or expired TOTP accepted")
		}
	}
	code, e := totp.GenerateCode(secret, time.Now())
	if e != nil {
		t.Fatal(e)
	}
	w = call(code, true)
	if w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	var result struct {
		Codes []string `json:"recovery_codes"`
	}
	json.Unmarshal(w.Body.Bytes(), &result)
	if len(result.Codes) != 10 {
		t.Fatal("no recovery codes")
	}
	var session *http.Cookie
	for _, c := range w.Result().Cookies() {
		if c.Name == OpsSessionCookie {
			session = c
		}
	}
	if session == nil || !session.Secure || !session.HttpOnly || session.MaxAge != 8*3600 {
		t.Fatal("unsafe Ops session cookie")
	}
	if call(code, false).Code != 401 {
		t.Fatal("replayed TOTP accepted")
	}
	if call(result.Codes[0], false).Code != 200 || call(result.Codes[0], false).Code != 401 {
		t.Fatal("recovery code not single use")
	}
	request := httptest.NewRequest("GET", "/api/ops/auth/me", nil)
	request.AddCookie(session)
	principal, e := h.Authenticate(request)
	if e != nil {
		t.Fatal(e)
	}
	regenerate := httptest.NewRecorder()
	regenRequest := httptest.NewRequest("POST", "/api/ops/auth/recovery-codes", nil).WithContext(context.WithValue(ctx, OpsKey{}, principal))
	regenRequest.AddCookie(session)
	h.OpsRecoveryRegenerate(regenerate, regenRequest)
	if regenerate.Code != 200 {
		t.Fatal(regenerate.Body.String())
	}
	if call(result.Codes[1], false).Code != 401 {
		t.Fatal("old recovery codes survive regeneration")
	}
	db.Exec(ctx, `UPDATE ops_sessions SET expires_at=now()-interval '1 second' WHERE token_hash=$1`, HashToken(session.Value))
	if _, e = h.Authenticate(request); e == nil {
		t.Fatal("expired session accepted")
	}
	db.Exec(ctx, `UPDATE ops_sessions SET expires_at=now()+interval '1 hour' WHERE token_hash=$1`, HashToken(session.Value))
	db.Exec(ctx, `UPDATE ops_admins SET is_active=false WHERE id=$1`, id)
	if _, e = h.Authenticate(request); e == nil {
		t.Fatal("disabled admin accepted")
	}
	db.Exec(ctx, `UPDATE ops_admins SET is_active=true WHERE id=$1`, id)
	logout := httptest.NewRecorder()
	h.OpsLogout(logout, request)
	if _, e = h.Authenticate(request); e == nil {
		t.Fatal("logout did not invalidate session")
	}
}
