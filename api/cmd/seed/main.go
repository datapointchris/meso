// Command seed is a one-shot bootstrap that loads the FK-backbone lookups a blank
// DB needs before it can accept any write. It UPSERTs every row (ON CONFLICT DO
// NOTHING / DO UPDATE on the lookups only), so it's idempotent and safe to re-run
// on every deploy against a live, populated DB — it only ever ensures the backbone
// exists, never touching content. This is NOT a migration: it carries data, which
// must never ride the goose ledger. The API applies migrations on startup, then
// this runs as the owner role the migrations use, which POSTGRES_OWNER_USERNAME
// and POSTGRES_OWNER_PASSWORD name.
//
// Scope is deliberately minimal — only the categoricals with no CLI verb behind
// them, which the lookups package holds. All actual content — metrics, movements,
// workouts, cycles, measurements, the journal — is loaded through the `meso` CLI,
// so it stays out of the seed and out of migrations.
package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"

	"meso/api/config"
	"meso/api/database"
	"meso/api/lookups"
)

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo})))

	if err := run(); err != nil {
		slog.Error("seed", "err", err)
		os.Exit(1)
	}
}

// run holds the body because os.Exit skips deferred calls. run returns its
// error and main exits, so `defer pool.Close()` runs on every seeding error
// path, the ones that most need it.
func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	ctx := context.Background()

	pool, err := database.NewPool(ctx, cfg.OwnerDatabaseURL)
	if err != nil {
		return fmt.Errorf("database pool: %w", err)
	}
	defer pool.Close()

	total, err := lookups.SeedVocabularies(ctx, pool)
	if err != nil {
		return fmt.Errorf("seeding lookups after %d: %w", total, err)
	}
	slog.Info("seeded lookups", "count", total)

	muscleCount, err := lookups.SeedMuscles(ctx, pool)
	if err != nil {
		return fmt.Errorf("seeding muscles after %d: %w", muscleCount, err)
	}
	slog.Info("seeded muscles", "count", muscleCount)
	return nil
}
