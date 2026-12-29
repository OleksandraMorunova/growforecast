package db

import (
	"context"
	"fmt"
	"github.com/jackc/pgx/v5/pgxpool"
	"growforecast/migrations"
)

// ApplyMigration retains the startup call site while executing ordered migrations.
func ApplyMigration(ctx context.Context, pool *pgxpool.Pool, _ ...string) error {
	return migrations.Run(ctx, pool, "up")
}
func CheckDB(ctx context.Context, pool *pgxpool.Pool) error {
	if err := pool.Ping(ctx); err != nil {
		return fmt.Errorf("connect to database: %w", err)
	}
	return nil
}
