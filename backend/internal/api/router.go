package api

import (
	"github.com/jackc/pgx/v5/pgxpool"
	appauth "growforecast/internal/modules/app/auth"
	appavailability "growforecast/internal/modules/app/availability"
	appbatch "growforecast/internal/modules/app/batch/transport"
	appcommitment "growforecast/internal/modules/app/commitment"
	appdata "growforecast/internal/modules/app/data"
	appforecast "growforecast/internal/modules/app/forecast/transport"
	appnursery "growforecast/internal/modules/app/nursery"
	appplanner "growforecast/internal/modules/app/planner/transport"
	appplant "growforecast/internal/modules/app/plant/transport"
	appsite "growforecast/internal/modules/app/site/transport"
	appsubscription "growforecast/internal/modules/app/subscription"
	opsaudit "growforecast/internal/modules/ops/audit"
	opsauth "growforecast/internal/modules/ops/auth"
	opscustomers "growforecast/internal/modules/ops/customers"
	opsdashboard "growforecast/internal/modules/ops/dashboard"
	opsjobs "growforecast/internal/modules/ops/jobs"
	opsmonitoring "growforecast/internal/modules/ops/monitoring"
	opssecurity "growforecast/internal/modules/ops/security"
	support "growforecast/internal/modules/support/transport"
	httpx "growforecast/internal/platform/httpx"
	"net/http"
)

// Router composes module HTTP adapters and global middleware.
type Router struct {
	DB              *pgxpool.Pool
	AllowedOrigin   string
	AppAuth         *appauth.Handler
	AppNursery      *appnursery.Handler
	AppBatch        *appbatch.Handler
	AppForecast     *appforecast.Handler
	OpsAuth         *opsauth.Handler
	OpsAudit        *opsaudit.Handler
	OpsDashboard    *opsdashboard.Handler
	OpsCustomers    *opscustomers.Handler
	OpsJobs         *opsjobs.Handler
	OpsMonitoring   *opsmonitoring.Handler
	OpsSecurity     *opssecurity.Handler
	AppSubscription *appsubscription.Handler
	AppPlanner      *appplanner.Handler
	AppPlant        *appplant.Handler
	AppCommitment   *appcommitment.Handler
	AppData         *appdata.Handler
	AppAvailability *appavailability.Handler
	AppSite         *appsite.Handler
	Support         *support.Handler
}

func (s *Router) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/health", func(w http.ResponseWriter, r *http.Request) {
		httpx.WriteJSON(w, 200, map[string]string{"status": "ok"})
	})
	mux.HandleFunc("/api/auth/register", s.AppAuth.Register)
	mux.HandleFunc("/api/auth/login", s.AppAuth.Login)
	mux.HandleFunc("/api/auth/logout", s.AppAuth.Logout)
	mux.HandleFunc("/api/auth/me", s.AppAuth.Me)
	mux.HandleFunc("/api/onboarding", s.AppNursery.Onboarding)
	mux.HandleFunc("/api/account/profile", s.AppAuth.Profile)
	mux.HandleFunc("/api/account/password", s.AppAuth.Password)
	mux.HandleFunc("/api/account/plan", s.AppSubscription.AccountPlan)
	mux.HandleFunc("/api/nursery", s.AppNursery.NurserySettings)
	mux.HandleFunc("/api/support", s.Support.SupportCollection)
	mux.HandleFunc("/api/support/", s.Support.SupportItem)
	mux.HandleFunc("/api/plants", s.AppPlant.PlantsCollection)
	mux.HandleFunc("/api/plants/", s.AppPlant.PlantItem)
	mux.HandleFunc("/api/batches", s.AppBatch.BatchesCollection)
	mux.HandleFunc("/api/batches/", s.AppBatch.BatchItem)
	mux.HandleFunc("/api/forecast", s.AppForecast.Forecast)
	mux.HandleFunc("/api/forecast/", s.AppForecast.ForecastFeature)
	mux.HandleFunc("/api/commitments", s.AppCommitment.CommitmentsCollection)
	mux.HandleFunc("/api/commitments/", s.AppCommitment.CommitmentItem)
	mux.HandleFunc("/api/data/export", s.AppData.DataExport)
	mux.HandleFunc("/api/data/import", s.AppData.DataImport)
	mux.HandleFunc("/api/public-availability", s.AppAvailability.PublicAvailabilitySettings)
	mux.HandleFunc("/api/public/availability/", s.AppAvailability.PublicAvailabilityView)
	mux.HandleFunc("/api/members", s.AppNursery.MembersCollection)
	mux.HandleFunc("/api/members/", s.AppNursery.MemberItem)
	mux.HandleFunc("/api/planner/calculate", s.AppPlanner.Calculate)
	mux.HandleFunc("/api/sites", s.AppSite.SitesCollection)
	mux.HandleFunc("/api/sites/", s.AppSite.SiteItem)
	mux.HandleFunc("/api/growing-areas/", s.AppSite.AreaItem)
	mux.HandleFunc("/api/ops/auth/google/start", s.OpsAuth.OpsAuthStart)
	mux.HandleFunc("/api/ops/auth/google/callback", s.OpsAuth.OpsAuthCallback)
	mux.HandleFunc("/api/ops/auth/apple/start", s.OpsAuth.OpsAuthStart)
	mux.HandleFunc("/api/ops/auth/apple/callback", s.OpsAuth.OpsAuthCallback)
	mux.HandleFunc("/api/ops/auth/2fa/setup", s.OpsAuth.Ops2FASetup)
	mux.HandleFunc("/api/ops/auth/2fa/verify", func(w http.ResponseWriter, r *http.Request) { s.OpsAuth.Ops2FAVerify(w, r, false) })
	mux.HandleFunc("/api/ops/auth/me", s.OpsAuth.OpsMe)
	mux.HandleFunc("/api/ops/auth/logout", s.OpsAuth.OpsLogout)
	mux.HandleFunc("/api/ops/auth/recovery/regenerate", s.OpsAuth.OpsRecoveryRegenerate)
	mux.HandleFunc("/api/ops/dashboard", s.OpsDashboard.OpsDashboard)
	mux.HandleFunc("/api/ops/nurseries", func(w http.ResponseWriter, r *http.Request) { s.OpsCustomers.OpsList(w, r, "nurseries") })
	mux.HandleFunc("/api/ops/nurseries/", s.OpsCustomers.OpsNurseryRoute)
	mux.HandleFunc("/api/ops/users", func(w http.ResponseWriter, r *http.Request) { s.OpsCustomers.OpsList(w, r, "users") })
	mux.HandleFunc("/api/ops/users/", s.OpsCustomers.OpsUserRoute)
	mux.HandleFunc("/api/ops/support", s.Support.OpsSupport)
	mux.HandleFunc("/api/ops/support/", s.Support.OpsSupport)
	mux.HandleFunc("/api/ops/audit", s.OpsAudit.OpsAuditList)
	mux.HandleFunc("/api/ops/errors", s.OpsMonitoring.OpsErrors)
	mux.HandleFunc("/api/ops/security", s.OpsSecurity.OpsSecurity)
	mux.HandleFunc("/api/ops/admins", s.OpsAuth.OpsAdmins)
	mux.HandleFunc("/api/ops/admins/", s.OpsAuth.OpsAdminItem)
	mux.HandleFunc("/api/ops/jobs", s.OpsJobs.OpsJobs)
	mux.HandleFunc("/api/ops/jobs/stats", s.OpsJobs.Stats)
	mux.HandleFunc("/api/ops/jobs/workers", s.OpsJobs.Workers)
	mux.HandleFunc("/api/ops/jobs/", s.OpsJobs.OpsJobItem)
	return s.middleware(mux)
}
