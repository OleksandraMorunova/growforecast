package migrations

import (
	"context"
	"database/sql"
	"fmt"
	"reflect"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
)

// Run serializes startup and explicit migration commands across API/worker processes.
// An unmanaged nonempty schema is never automatically adopted.
func Run(ctx context.Context, pool *pgxpool.Pool, command string) error {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	lock, err := pool.Acquire(ctx)
	if err != nil {
		return err
	}
	defer lock.Release()
	const key int64 = 734982143002
	if _, err = lock.Exec(ctx, `SELECT pg_advisory_lock($1)`, key); err != nil {
		return err
	}
	defer func() {
		c, stop := context.WithTimeout(context.Background(), 5*time.Second)
		defer stop()
		if _, e := lock.Exec(c, `SELECT pg_advisory_unlock($1)`, key); e != nil {
			_ = lock.Conn().Close(c)
		}
	}()
	// A dedicated Goose connection avoids starving a one-connection pgx pool
	// while its advisory-lock connection is held.
	db := stdlib.OpenDB(*pool.Config().ConnConfig.Copy())
	db.SetMaxOpenConns(1)
	defer db.Close()
	var versioned bool
	err = db.QueryRowContext(ctx, `SELECT to_regclass('public.goose_db_version') IS NOT NULL`).Scan(&versioned)
	if err != nil {
		return err
	}
	var version int64
	if versioned {
		if err = db.QueryRowContext(ctx, `SELECT coalesce(max(version_id),0) FROM goose_db_version WHERE is_applied`).Scan(&version); err != nil {
			return err
		}
	}
	var tables int
	if err = db.QueryRowContext(ctx, `SELECT count(*) FROM pg_tables WHERE schemaname='public' AND tablename NOT LIKE 'river_%' AND tablename<>'goose_db_version'`).Scan(&tables); err != nil {
		return err
	}
	if command == "up" && version == 0 && tables > 0 {
		return fmt.Errorf("unversioned existing schema: back up the database, then run make migrate-baseline; schema verification is required")
	}
	opts := []goose.ProviderOption{}
	if command == "baseline" {
		if version != 0 || tables == 0 {
			return fmt.Errorf("baseline requires a nonempty, unversioned application schema")
		}
		opts = append(opts, goose.WithExcludeNames([]string{"001_initial_schema.sql"}), goose.WithGoMigrations(goose.NewGoMigration(1, &goose.GoFunc{RunTx: verifyBaseline}, nil)))
	}
	provider, err := goose.NewProvider(goose.DialectPostgres, db, Files, opts...)
	if err != nil {
		return err
	}
	switch command {
	case "up":
		_, err = provider.Up(ctx)
	case "baseline":
		_, err = provider.UpTo(ctx, 1)
	case "status":
		var states []*goose.MigrationStatus
		states, err = provider.Status(ctx)
		if err == nil {
			for _, s := range states {
				fmt.Printf("%d\t%s\t%s\n", s.Source.Version, s.State, s.Source.Path)
			}
		}
	case "down":
		_, err = provider.Down(ctx)
	default:
		return fmt.Errorf("unknown migration command %q", command)
	}
	return err
}

// Verify against the actual baseline DDL in a transaction-local reference schema.
// Catalog comparisons include every table, column/default/nullability, constraint,
// index, trigger and policy. Extra application objects are rejected, not guessed.
func verifyBaseline(ctx context.Context, tx *sql.Tx) error {
	const reference = "gf_baseline_reference"
	var exists bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM pg_namespace WHERE nspname=$1)`, reference).Scan(&exists); err != nil {
		return err
	}
	if exists {
		return fmt.Errorf("baseline reference schema already exists")
	}
	if _, err := tx.ExecContext(ctx, `CREATE SCHEMA gf_baseline_reference; SET LOCAL search_path=gf_baseline_reference`); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, BaselineSQL()); err != nil {
		return fmt.Errorf("build baseline reference: %w", err)
	}
	expected, err := schemaSignature(ctx, tx, reference)
	if err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, `SET LOCAL search_path=public`); err != nil {
		return err
	}
	actual, err := schemaSignature(ctx, tx, "public")
	if err != nil {
		return err
	}
	if !reflect.DeepEqual(expected, actual) {
		for i := 0; i < max(len(expected), len(actual)); i++ {
			if i >= len(expected) || i >= len(actual) || expected[i] != actual[i] {
				return fmt.Errorf("schema does not match the supported baseline (catalog entry %d); reconcile schema manually before baselining", i)
			}
		}
	}
	_, err = tx.ExecContext(ctx, `DROP SCHEMA gf_baseline_reference CASCADE`)
	return err
}
func schemaSignature(ctx context.Context, tx *sql.Tx, schema string) ([]string, error) {
	// Render with the inspected schema as search_path, so regclass defaults/FKs have
	// identical unqualified representations regardless of schema name.
	if _, err := tx.ExecContext(ctx, `SELECT set_config('search_path',$1,true)`, schema); err != nil {
		return nil, err
	}
	rows, err := tx.QueryContext(ctx, `SELECT entry FROM (
 SELECT 'table:'||c.relname||':'||c.relrowsecurity||':'||c.relforcerowsecurity entry FROM pg_class c JOIN pg_namespace n ON n.oid=c.relnamespace WHERE n.nspname=$1 AND c.relkind IN('r','p') AND c.relname NOT LIKE 'river_%' AND c.relname<>'goose_db_version'
 UNION ALL SELECT 'column:'||c.relname||':'||a.attname||':'||format_type(a.atttypid,a.atttypmod)||':'||a.attnotnull||':'||coalesce(pg_get_expr(d.adbin,d.adrelid),'') FROM pg_attribute a JOIN pg_class c ON c.oid=a.attrelid JOIN pg_namespace n ON n.oid=c.relnamespace LEFT JOIN pg_attrdef d ON d.adrelid=c.oid AND d.adnum=a.attnum WHERE n.nspname=$1 AND c.relkind IN('r','p') AND c.relname NOT LIKE 'river_%' AND c.relname<>'goose_db_version' AND a.attnum>0 AND NOT a.attisdropped
 UNION ALL SELECT 'constraint:'||c.relname||':'||k.conname||':'||pg_get_constraintdef(k.oid,true)||':'||k.convalidated FROM pg_constraint k JOIN pg_class c ON c.oid=k.conrelid JOIN pg_namespace n ON n.oid=c.relnamespace WHERE n.nspname=$1 AND c.relname NOT LIKE 'river_%' AND c.relname<>'goose_db_version'
 UNION ALL SELECT 'index:'||tablename||':'||indexname||':'||indexdef FROM pg_indexes WHERE schemaname=$1 AND tablename NOT LIKE 'river_%' AND tablename<>'goose_db_version'
 UNION ALL SELECT 'trigger:'||c.relname||':'||pg_get_triggerdef(t.oid) FROM pg_trigger t JOIN pg_class c ON c.oid=t.tgrelid JOIN pg_namespace n ON n.oid=c.relnamespace WHERE n.nspname=$1 AND NOT t.tgisinternal
 UNION ALL SELECT 'policy:'||tablename||':'||policyname FROM pg_policies WHERE schemaname=$1
 UNION ALL SELECT 'view:'||c.relname||':'||pg_get_viewdef(c.oid,true) FROM pg_class c JOIN pg_namespace n ON n.oid=c.relnamespace WHERE n.nspname=$1 AND c.relkind IN('v','m') AND c.relname NOT LIKE 'river_%'
 UNION ALL SELECT 'sequence:'||c.relname||':'||s.seqtypid::regtype||':'||s.seqstart||':'||s.seqincrement||':'||s.seqmax||':'||s.seqmin||':'||s.seqcache||':'||s.seqcycle FROM pg_sequence s JOIN pg_class c ON c.oid=s.seqrelid JOIN pg_namespace n ON n.oid=c.relnamespace WHERE n.nspname=$1 AND c.relname NOT LIKE 'river_%' AND c.relname<>'goose_db_version_id_seq'
 UNION ALL SELECT 'function:'||p.proname||':'||pg_get_function_identity_arguments(p.oid) FROM pg_proc p JOIN pg_namespace n ON n.oid=p.pronamespace WHERE n.nspname=$1 AND p.proname NOT LIKE 'river_%'
 UNION ALL SELECT 'enum:'||t.typname||':'||e.enumlabel FROM pg_type t JOIN pg_namespace n ON n.oid=t.typnamespace JOIN pg_enum e ON e.enumtypid=t.oid WHERE n.nspname=$1 AND t.typname NOT LIKE 'river_%'
 ) s ORDER BY entry`, schema)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var value string
		if err = rows.Scan(&value); err != nil {
			return nil, err
		}
		out = append(out, strings.ReplaceAll(value, schema+".", ""))
	}
	return out, rows.Err()
}
