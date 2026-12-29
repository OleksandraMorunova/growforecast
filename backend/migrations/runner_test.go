package migrations

import (
	"context"
	"fmt"
	"github.com/jackc/pgx/v5/pgxpool"
	"os"
	"strings"
	"testing"
	"time"
)

func TestMigrationFreshAndVerifiedBaseline(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not configured")
	}
	config, err := pgxpool.ParseConfig(dsn)
	if err != nil || !strings.HasSuffix(config.ConnConfig.Database, "_test") {
		t.Fatal("dedicated _test database required")
	}
	ctx := context.Background()
	admin, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close()
	for _, scenario := range []string{"fresh", "legacy", "unknown"} {
		t.Run(scenario, func(t *testing.T) {
			name := fmt.Sprintf("gf_migration_%d_test", time.Now().UnixNano())
			if _, err = admin.Exec(ctx, `CREATE DATABASE `+name); err != nil {
				t.Fatal(err)
			}
			defer admin.Exec(ctx, `DROP DATABASE `+name+` WITH (FORCE)`)
			c := config.Copy()
			c.ConnConfig.Database = name
			c.MaxConns = 1
			db, e := pgxpool.NewWithConfig(ctx, c)
			if e != nil {
				t.Fatal(e)
			}
			defer db.Close()
			if scenario != "fresh" {
				if _, e = db.Exec(ctx, BaselineSQL()); e != nil {
					t.Fatal(e)
				}
				if _, e = db.Exec(ctx, `INSERT INTO users(name,email,password_hash) VALUES('Preserve','baseline@example.test','not-a-login')`); e != nil {
					t.Fatal(e)
				}
				if e = Run(ctx, db, "up"); e == nil {
					t.Fatal("unmanaged schema automatically adopted")
				}
				if scenario == "unknown" {
					if _, e = db.Exec(ctx, `ALTER TABLE users ADD COLUMN unknown_column text`); e != nil {
						t.Fatal(e)
					}
					if e = Run(ctx, db, "baseline"); e == nil {
						t.Fatal("unknown schema accepted")
					}
					return
				}
				if e = Run(ctx, db, "baseline"); e != nil {
					t.Fatal(e)
				}
				var count int
				if e = db.QueryRow(ctx, `SELECT count(*) FROM users WHERE email='baseline@example.test'`).Scan(&count); e != nil || count != 1 {
					t.Fatal("baseline lost data", e)
				}
			}
			for i := 0; i < 2; i++ {
				if e = Run(ctx, db, "up"); e != nil {
					t.Fatal(e)
				}
			}
			var version int
			if e = db.QueryRow(ctx, `SELECT max(version_id) FROM goose_db_version WHERE is_applied`).Scan(&version); e != nil || version != 3 {
				t.Fatal(version, e)
			}
			if e = Run(ctx, db, "status"); e != nil {
				t.Fatal(e)
			}
		})
	}
}
