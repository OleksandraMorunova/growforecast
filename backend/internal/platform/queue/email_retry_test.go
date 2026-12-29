package queue

import (
	"bufio"
	"context"
	"fmt"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/riverdriver/riverpgxv5"
	"github.com/riverqueue/river/rivertest"
	mail "growforecast/internal/platform/email"
	"growforecast/migrations"
	"net"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestSMTPFailureControlsNativeRiverRetry(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not configured")
	}
	cfg, e := pgxpool.ParseConfig(dsn)
	if e != nil || !strings.HasSuffix(cfg.ConnConfig.Database, "_test") {
		t.Fatal("dedicated test database required")
	}
	ctx := context.Background()
	db, e := pgxpool.NewWithConfig(ctx, cfg)
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	if e = migrations.Run(ctx, db, "up"); e != nil {
		t.Fatal(e)
	}
	if e = Migrate(ctx, db); e != nil {
		t.Fatal(e)
	}
	var userID int64
	if e = db.QueryRow(ctx, `INSERT INTO users(name,email,password_hash) VALUES('SMTP test',$1,'disabled') RETURNING id`, fmt.Sprintf("smtp-%d@example.test", time.Now().UnixNano())).Scan(&userID); e != nil {
		t.Fatal(e)
	}
	defer db.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID)
	for _, tc := range []struct {
		code  int
		state string
	}{{451, "retryable"}, {550, "cancelled"}} {
		t.Run(tc.state, func(t *testing.T) {
			listener, e := net.Listen("tcp", "127.0.0.1:0")
			if e != nil {
				t.Fatal(e)
			}
			defer listener.Close()
			done := make(chan struct{})
			go func() {
				defer close(done)
				c, e := listener.Accept()
				if e != nil {
					return
				}
				defer c.Close()
				c.SetDeadline(time.Now().Add(2 * time.Second))
				fmt.Fprint(c, "220 controlled\r\n")
				reader := bufio.NewReader(c)
				for {
					line, e := reader.ReadString('\n')
					if e != nil {
						return
					}
					switch {
					case strings.HasPrefix(line, "EHLO"), strings.HasPrefix(line, "HELO"):
						fmt.Fprint(c, "250 localhost\r\n")
					case strings.HasPrefix(line, "MAIL"):
						fmt.Fprint(c, "250 accepted\r\n")
					case strings.HasPrefix(line, "RCPT"):
						fmt.Fprintf(c, "%d controlled provider failure\r\n", tc.code)
					default:
						return
					}
				}
			}()
			host, port, _ := net.SplitHostPort(listener.Addr().String())
			p, _ := strconv.Atoi(port)
			sender := mail.SMTPSender{Host: host, Port: p, From: "sender@example.test", Security: "none", Timeout: time.Second}
			worker := rivertest.NewWorker[NotificationArgs](t, riverpgxv5.New(nil), nil, &NotificationWorker{DB: db, Sender: sender})
			tx, e := db.Begin(ctx)
			if e != nil {
				t.Fatal(e)
			}
			defer tx.Rollback(ctx)
			result, workErr := worker.Work(ctx, t, tx, NotificationArgs{UserID: userID, Template: "test"}, &river.InsertOpts{Queue: "smtp_retry_test", MaxAttempts: 5})
			validState := string(result.Job.State) == tc.state
			if tc.code == 451 {
				validState = (result.Job.State == "retryable" || result.Job.State == "available") && workErr != nil && result.Job.ScheduledAt.After(*result.Job.AttemptedAt)
			}
			if !validState || len(result.Job.Errors) != 1 {
				t.Fatalf("SMTP %d: native state %+v error %v", tc.code, result.Job, workErr)
			}
			<-done
		})
	}
}
