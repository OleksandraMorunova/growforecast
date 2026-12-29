package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
)

func main() {
	if len(os.Args) < 2 || os.Args[1] != "create" {
		fmt.Fprintln(os.Stderr, "usage: go run ./cmd/ops-admin create --email=admin@example.com --provider=google [--name=Name]")
		os.Exit(2)
	}
	create := flag.NewFlagSet("create", flag.ContinueOnError)
	provider := create.String("provider", "google", "google or apple")
	email := create.String("email", "", "verified provider email to allow")
	name := create.String("name", "", "optional display name")
	if err := create.Parse(os.Args[2:]); err != nil || create.NArg() != 0 || *email == "" || (*provider != "google" && *provider != "apple") {
		fmt.Fprintln(os.Stderr, "usage: go run ./cmd/ops-admin create --email=admin@example.com --provider=google [--name=Name]")
		os.Exit(2)
	}
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		dsn = "postgres://growforecast:growforecast@localhost:5432/growforecast?sslmode=disable"
	}
	ctx := context.Background()
	db, err := pgxpool.New(ctx, dsn)
	if err != nil {
		panic(err)
	}
	defer db.Close()
	var id int64
	err = db.QueryRow(ctx, `INSERT INTO ops_admins(email,provider,display_name) VALUES($1,$2,NULLIF($3,'')) ON CONFLICT(provider,email) DO UPDATE SET is_active=true,display_name=COALESCE(EXCLUDED.display_name,ops_admins.display_name),updated_at=now() RETURNING id`, strings.ToLower(strings.TrimSpace(*email)), *provider, strings.TrimSpace(*name)).Scan(&id)
	if err != nil {
		panic(err)
	}
	fmt.Printf("Ops administrator %d allowlisted for %s via %s. OAuth identity and TOTP will bind at first login.\n", id, *email, *provider)
}
