package queue

import (
	"context"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	mail "growforecast/internal/platform/email"
	"growforecast/migrations"
)

func TestSupportEmailArgsAreStableAndBounded(t *testing.T) {
	a := SupportEmailArgs{TicketID: 123, MessageID: 456, Event: "admin_reply", Audience: "customer"}
	if a.Kind() != "send_support_email" {
		t.Fatal("unexpected kind")
	}
	opts := a.InsertOpts()
	if opts.MaxAttempts != 5 || !opts.UniqueOpts.ByArgs || opts.Queue != QueueEmail {
		t.Fatalf("unexpected options: %#v", opts)
	}
}

func TestCleanupExpiredSessionsPreservesActiveRecords(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url != "" {
		cfg, err := pgxpool.ParseConfig(url)
		if err != nil || !strings.HasSuffix(cfg.ConnConfig.Database, "_test") {
			t.Fatal("TEST_DATABASE_URL must name a dedicated database ending in _test")
		}
	}
	if url == "" {
		t.Skip("TEST_DATABASE_URL is not configured")
	}
	ctx := context.Background()
	db, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err = migrations.Run(ctx, db, "up"); err != nil {
		t.Fatal(err)
	}
	stamp := time.Now().UnixNano()
	expired := []byte("expired-" + strconv.FormatInt(stamp, 10))
	active := []byte("active-" + strconv.FormatInt(stamp, 10))
	defer db.Exec(ctx, `DELETE FROM ops_oauth_states WHERE state_hash=ANY($1)`, [][]byte{expired, active})
	if _, err = db.Exec(ctx, `INSERT INTO ops_oauth_states(state_hash,provider,nonce,expires_at) VALUES($1,'google','expired',now()-interval '1 minute'),($2,'google','active',now()+interval '1 hour')`, expired, active); err != nil {
		t.Fatal(err)
	}
	worker := CleanupExpiredSessionsWorker{DB: db}
	if err = worker.Work(ctx, nil); err != nil {
		t.Fatal(err)
	}
	var count int
	if err = db.QueryRow(ctx, `SELECT count(*) FROM ops_oauth_states WHERE state_hash=$1`, active).Scan(&count); err != nil || count != 1 {
		t.Fatal("active state was removed")
	}
	if err = db.QueryRow(ctx, `SELECT count(*) FROM ops_oauth_states WHERE state_hash=$1`, expired).Scan(&count); err != nil || count != 0 {
		t.Fatal("expired state was retained")
	}
}

func TestTransactionalInsertRollbackAndUniqueness(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url != "" {
		cfg, err := pgxpool.ParseConfig(url)
		if err != nil || !strings.HasSuffix(cfg.ConnConfig.Database, "_test") {
			t.Fatal("TEST_DATABASE_URL must name a dedicated database ending in _test")
		}
	}
	if url == "" {
		t.Skip("TEST_DATABASE_URL is not configured")
	}
	ctx := context.Background()
	db, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err = Migrate(ctx, db); err != nil {
		t.Fatal(err)
	}
	client, err := Client(db, Workers(db, mail.LogSender{}, "http://localhost:3000"), false)
	if err != nil {
		t.Fatal(err)
	}
	args := SupportEmailArgs{TicketID: time.Now().UnixNano(), MessageID: 1, Event: "test", Audience: "customer"}
	tx, err := db.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	result, err := client.InsertTx(ctx, tx, args, nil)
	if err != nil {
		t.Fatal(err)
	}
	id := result.Job.ID
	if err = tx.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err = client.JobGet(ctx, id); err == nil {
		t.Fatal("rolled back job exists")
	}
	first, err := client.Insert(ctx, args, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer client.JobDelete(ctx, first.Job.ID)
	second, err := client.Insert(ctx, args, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !second.UniqueSkippedAsDuplicate || second.Job.ID != first.Job.ID {
		t.Fatal("duplicate unique job was inserted")
	}
}
