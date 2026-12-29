package main

import (
	"context"
	"flag"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/pressly/goose/v3"
	"growforecast/migrations"
	"log"
	"os"
)

func main() {
	confirm := flag.Bool("confirm-down", false, "explicitly allow one down migration")
	flag.Parse()
	args := flag.Args()
	command := "up"
	if len(args) > 0 {
		command = args[0]
	}
	if command == "create" {
		if len(args) != 2 {
			log.Fatal("usage: migrate create NAME")
		}
		if err := goose.Create(nil, "migrations", args[1], "sql"); err != nil {
			log.Fatal(err)
		}
		return
	}
	if command == "down" && !*confirm {
		log.Fatal("down requires -confirm-down before the command; back up data first")
	}
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		dsn = "postgres://growforecast:growforecast@localhost:5432/growforecast?sslmode=disable"
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		log.Fatal(err)
	}
	defer pool.Close()
	if err = migrations.Run(ctx, pool, command); err != nil {
		log.Fatal(err)
	}
}
