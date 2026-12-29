package bootstrap

import (
	"fmt"
	"github.com/jackc/pgx/v5/pgxpool"
	api "growforecast/internal/api"
	appauth "growforecast/internal/modules/app/auth"
	appavailability "growforecast/internal/modules/app/availability"
	batch "growforecast/internal/modules/app/batch"
	appbatch "growforecast/internal/modules/app/batch/transport"
	appcommitment "growforecast/internal/modules/app/commitment"
	appdata "growforecast/internal/modules/app/data"
	appforecast "growforecast/internal/modules/app/forecast/transport"
	appnursery "growforecast/internal/modules/app/nursery"
	appplanner "growforecast/internal/modules/app/planner/transport"
	plant "growforecast/internal/modules/app/plant"
	appplant "growforecast/internal/modules/app/plant/transport"
	site "growforecast/internal/modules/app/site"
	appsite "growforecast/internal/modules/app/site/transport"
	appsubscription "growforecast/internal/modules/app/subscription"
	"growforecast/internal/modules/ops/analytics"
	opsaudit "growforecast/internal/modules/ops/audit"
	opsauth "growforecast/internal/modules/ops/auth"
	opscustomers "growforecast/internal/modules/ops/customers"
	opsdashboard "growforecast/internal/modules/ops/dashboard"
	opsjobs "growforecast/internal/modules/ops/jobs"
	opsmonitoring "growforecast/internal/modules/ops/monitoring"
	opssecurity "growforecast/internal/modules/ops/security"
	support "growforecast/internal/modules/support/transport"
	mail "growforecast/internal/platform/email"
	jobs "growforecast/internal/platform/queue"
	"time"
)

// Config supplies runtime configuration at the composition boundary.
type Config struct {
	AppBaseURL, EncryptionKey                                         string
	GoogleClientID, GoogleClientSecret                                string
	AppleClientID, AppleClientSecret                                  string
	MailFrom, MailFromName, SupportReplyTo                            string
	MailTransport, SMTPHost, SMTPUsername, SMTPPassword, SMTPSecurity string
	SMTPPort                                                          int
}

func NewServer(db *pgxpool.Pool, allowedOrigin string, secureCookies bool, configs ...Config) *api.Router {
	ops := Config{AppBaseURL: "http://localhost:3000"}
	if len(configs) > 0 {
		ops = configs[0]
	}
	var sender mail.Sender = mail.LogSender{From: ops.MailFrom, FromName: ops.MailFromName, ReplyTo: ops.SupportReplyTo}
	if ops.MailTransport == "smtp" {
		sender = mail.SMTPSender{Host: ops.SMTPHost, Port: ops.SMTPPort, Username: ops.SMTPUsername, Password: ops.SMTPPassword, From: ops.MailFrom, FromName: ops.MailFromName, ReplyTo: ops.SupportReplyTo, Security: ops.SMTPSecurity}
	}
	client, err := jobs.Client(db, jobs.Workers(db, sender, ops.AppBaseURL), false)
	if err != nil {
		panic(fmt.Sprintf("configure River client: %v", err))
	}
	adapter := jobs.NewAdapter(db, client)
	accounts := appauth.NewRepository(db)
	plants := plant.NewRepository(db)
	batches := batch.NewRepository(db)
	sites := site.NewRepository(db)
	plans := appsubscription.NewService(db)
	return &api.Router{DB: db, AllowedOrigin: allowedOrigin,
		AppAuth:         &appauth.Handler{Accounts: accounts, DB: db, SecureCookies: secureCookies, SessionTTL: 30 * 24 * time.Hour},
		AppNursery:      &appnursery.Handler{Accounts: accounts, DB: db, Plans: plans},
		AppBatch:        &appbatch.Handler{Batches: batches, DB: db, Plans: plans, Sites: sites},
		AppForecast:     &appforecast.Handler{Batches: batches, DB: db, Plans: plans, Plants: plants, Sites: sites},
		OpsAuth:         &opsauth.Handler{DB: db, Ops: opsauth.Config{AppBaseURL: ops.AppBaseURL, EncryptionKey: ops.EncryptionKey, GoogleClientID: ops.GoogleClientID, GoogleClientSecret: ops.GoogleClientSecret, AppleClientID: ops.AppleClientID, AppleClientSecret: ops.AppleClientSecret}, SecureCookies: secureCookies},
		OpsAudit:        &opsaudit.Handler{DB: db},
		OpsDashboard:    &opsdashboard.Handler{Analytics: &analytics.Service{DB: db}},
		OpsCustomers:    &opscustomers.Handler{DB: db, Plans: plans, Accounts: accounts},
		OpsJobs:         &opsjobs.Handler{DB: db, JobOps: adapter},
		OpsMonitoring:   &opsmonitoring.Handler{DB: db},
		OpsSecurity:     &opssecurity.Handler{DB: db},
		AppSubscription: &appsubscription.Handler{Plans: plans},
		AppPlanner:      &appplanner.Handler{DB: db, Plants: plants, Sites: sites},
		AppPlant:        &appplant.Handler{DB: db, Plans: plans, Plants: plants},
		AppCommitment:   &appcommitment.Handler{DB: db, Plans: plans},
		AppData:         &appdata.Handler{DB: db, Plans: plans},
		AppAvailability: &appavailability.Handler{AppBaseURL: ops.AppBaseURL, DB: db, Plans: plans},
		AppSite:         &appsite.Handler{DB: db, Plans: plans, Sites: sites},
		Support:         &support.Handler{DB: db, Jobs: adapter},
	}
}
