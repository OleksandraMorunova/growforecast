package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/bcrypt"
)

var ErrInvalidCredentials = errors.New("invalid credentials")
var ErrEmailExists = errors.New("email already exists")
var ErrNotFound = errors.New("not found")

type User struct {
	ID              int64     `json:"id"`
	Name            string    `json:"name"`
	Email           string    `json:"email"`
	PreferredLocale *string   `json:"preferred_locale"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`
}
type Nursery struct {
	ID        int64     `json:"id"`
	Name      string    `json:"name"`
	Country   *string   `json:"country"`
	Timezone  string    `json:"timezone"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}
type Subscription struct {
	Plan                string     `json:"plan"`
	Status              string     `json:"status"`
	TrialEndsAt         *time.Time `json:"trial_ends_at"`
	CurrentPeriodEndsAt *time.Time `json:"current_period_ends_at"`
}
type Principal struct {
	User         User          `json:"user"`
	Nursery      *Nursery      `json:"nursery"`
	Subscription *Subscription `json:"subscription"`
	CSRFToken    string        `json:"csrf_token"`
}
type Repository struct{ pool *pgxpool.Pool }

func NewRepository(pool *pgxpool.Pool) *Repository { return &Repository{pool: pool} }

func duplicateEmail(err error) bool {
	var e *pgconn.PgError
	return errors.As(err, &e) && e.Code == "23505"
}

func NormalizeEmail(email string) string { return strings.ToLower(strings.TrimSpace(email)) }
func HashPassword(password string) (string, error) {
	b, e := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	return string(b), e
}
func VerifyPassword(hash, password string) error {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(password))
}
func RandomToken() (string, error) {
	b := make([]byte, 32)
	if _, e := rand.Read(b); e != nil {
		return "", e
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}
func tokenHash(token string) []byte { h := sha256.Sum256([]byte(token)); return h[:] }

func (r *Repository) Register(ctx context.Context, name, email, password string) (User, error) {
	hash, err := HashPassword(password)
	if err != nil {
		return User{}, err
	}
	row := r.pool.QueryRow(ctx, `INSERT INTO users(name,email,password_hash) VALUES($1,$2,$3) RETURNING id,name,email,created_at,updated_at`, strings.TrimSpace(name), NormalizeEmail(email), hash)
	var u User
	err = row.Scan(&u.ID, &u.Name, &u.Email, &u.CreatedAt, &u.UpdatedAt)
	if err != nil && duplicateEmail(err) {
		return User{}, ErrEmailExists
	}
	return u, err
}
func (r *Repository) Login(ctx context.Context, email, password string) (User, error) {
	var u User
	var hash string
	err := r.pool.QueryRow(ctx, `SELECT id,name,email,password_hash,preferred_locale,created_at,updated_at FROM users WHERE lower(email)=lower($1) AND status='active'`, NormalizeEmail(email)).Scan(&u.ID, &u.Name, &u.Email, &hash, &u.PreferredLocale, &u.CreatedAt, &u.UpdatedAt)
	if err != nil {
		return User{}, ErrInvalidCredentials
	}
	if VerifyPassword(hash, password) != nil {
		return User{}, ErrInvalidCredentials
	}
	_, _ = r.pool.Exec(ctx, `UPDATE users SET last_login_at=now() WHERE id=$1`, u.ID)
	return u, nil
}
func (r *Repository) CreateSession(ctx context.Context, userID int64, ttl time.Duration) (string, string, error) {
	token, err := RandomToken()
	if err != nil {
		return "", "", err
	}
	csrf, err := RandomToken()
	if err != nil {
		return "", "", err
	}
	_, err = r.pool.Exec(ctx, `INSERT INTO sessions(user_id,token_hash,csrf_token,expires_at) VALUES($1,$2,$3,$4)`, userID, tokenHash(token), csrf, time.Now().Add(ttl))
	return token, csrf, err
}
func (r *Repository) DeleteSession(ctx context.Context, token string) error {
	_, err := r.pool.Exec(ctx, `DELETE FROM sessions WHERE token_hash=$1`, tokenHash(token))
	return err
}
func (r *Repository) Principal(ctx context.Context, token string) (Principal, error) {
	var p Principal
	var nurseryID *int64
	var nurseryName, timezone *string
	var country *string
	var nc, nu *time.Time
	var plan, status *string
	var trial, period *time.Time
	err := r.pool.QueryRow(ctx, `SELECT u.id,u.name,u.email,u.preferred_locale,u.created_at,u.updated_at,s.csrf_token,n.id,n.name,n.country,n.timezone,n.created_at,n.updated_at,sub.plan,sub.status,sub.trial_ends_at,sub.current_period_ends_at
 FROM sessions s JOIN users u ON u.id=s.user_id LEFT JOIN nursery_members nm ON nm.user_id=u.id LEFT JOIN nurseries n ON n.id=nm.nursery_id LEFT JOIN subscriptions sub ON sub.nursery_id=n.id
 WHERE s.token_hash=$1 AND s.expires_at>now() AND u.status='active'`, tokenHash(token)).Scan(&p.User.ID, &p.User.Name, &p.User.Email, &p.User.PreferredLocale, &p.User.CreatedAt, &p.User.UpdatedAt, &p.CSRFToken, &nurseryID, &nurseryName, &country, &timezone, &nc, &nu, &plan, &status, &trial, &period)
	if errors.Is(err, pgx.ErrNoRows) {
		return Principal{}, ErrNotFound
	}
	if err != nil {
		return Principal{}, err
	}
	if nurseryID != nil {
		p.Nursery = &Nursery{ID: *nurseryID, Name: *nurseryName, Country: country, Timezone: *timezone, CreatedAt: *nc, UpdatedAt: *nu}
		if plan != nil {
			p.Subscription = &Subscription{Plan: *plan, Status: *status, TrialEndsAt: trial, CurrentPeriodEndsAt: period}
		}
	}
	return p, nil
}
func (r *Repository) CreateNursery(ctx context.Context, userID int64, name string, country *string, timezone string) (Nursery, Subscription, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return Nursery{}, Subscription{}, err
	}
	defer tx.Rollback(ctx)
	var n Nursery
	err = tx.QueryRow(ctx, `INSERT INTO nurseries(name,country,timezone,owner_user_id) VALUES($1,$2,$3,$4) RETURNING id,name,country,timezone,created_at,updated_at`, strings.TrimSpace(name), country, timezone, userID).Scan(&n.ID, &n.Name, &n.Country, &n.Timezone, &n.CreatedAt, &n.UpdatedAt)
	if err != nil {
		return Nursery{}, Subscription{}, err
	}
	if _, err = tx.Exec(ctx, `INSERT INTO sites(nursery_id,name,timezone,is_main) VALUES($1,'Main Site',$2,true)`, n.ID, n.Timezone); err != nil {
		return Nursery{}, Subscription{}, err
	}
	if _, err = tx.Exec(ctx, `INSERT INTO nursery_members(nursery_id,user_id,role) VALUES($1,$2,'owner') ON CONFLICT(user_id) DO NOTHING`, n.ID, userID); err != nil {
		return Nursery{}, Subscription{}, err
	}
	var sub Subscription
	err = tx.QueryRow(ctx, `INSERT INTO subscriptions(nursery_id,plan,status) VALUES($1,'free','beta') RETURNING plan,status,trial_ends_at,current_period_ends_at`, n.ID).Scan(&sub.Plan, &sub.Status, &sub.TrialEndsAt, &sub.CurrentPeriodEndsAt)
	if err != nil {
		return Nursery{}, Subscription{}, err
	}
	if err = tx.Commit(ctx); err != nil {
		return Nursery{}, Subscription{}, err
	}
	return n, sub, nil
}
func (r *Repository) UpdateProfile(ctx context.Context, userID int64, name, email string, preferredLocale *string) (User, error) {
	var u User
	err := r.pool.QueryRow(ctx, `UPDATE users SET name=$2,email=$3,preferred_locale=$4,updated_at=now() WHERE id=$1 RETURNING id,name,email,preferred_locale,created_at,updated_at`, userID, strings.TrimSpace(name), NormalizeEmail(email), preferredLocale).Scan(&u.ID, &u.Name, &u.Email, &u.PreferredLocale, &u.CreatedAt, &u.UpdatedAt)
	if err != nil && duplicateEmail(err) {
		return User{}, ErrEmailExists
	}
	return u, err
}
func (r *Repository) ChangePassword(ctx context.Context, userID int64, current, next string) error {
	var hash string
	if err := r.pool.QueryRow(ctx, `SELECT password_hash FROM users WHERE id=$1`, userID).Scan(&hash); err != nil {
		return err
	}
	if VerifyPassword(hash, current) != nil {
		return ErrInvalidCredentials
	}
	h, err := HashPassword(next)
	if err != nil {
		return err
	}
	_, err = r.pool.Exec(ctx, `UPDATE users SET password_hash=$2,updated_at=now() WHERE id=$1`, userID, h)
	return err
}
func (r *Repository) UpdateNursery(ctx context.Context, nurseryID int64, name string, country *string, timezone string) (Nursery, error) {
	var n Nursery
	err := r.pool.QueryRow(ctx, `UPDATE nurseries SET name=$2,country=$3,timezone=$4,updated_at=now() WHERE id=$1 RETURNING id,name,country,timezone,created_at,updated_at`, nurseryID, strings.TrimSpace(name), country, timezone).Scan(&n.ID, &n.Name, &n.Country, &n.Timezone, &n.CreatedAt, &n.UpdatedAt)
	return n, err
}
