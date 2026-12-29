// Command seed writes the FK-backbone lookups a blank database needs before it
// can accept any write. It upserts every row, so it is idempotent and safe to
// re-run on every deploy against a live, populated database. It only ever
// ensures the backbone exists and never touches content. This is NOT a
// migration: it carries data, which must never ride the goose ledger. It logs
// in as the owner, which POSTGRES_OWNER_USERNAME and POSTGRES_OWNER_PASSWORD
// name, once `meso-api migrate` has made the schema.
//
// `meso-api migrate` writes the same rows after it migrates. This command stays
// for a compose host whose deploy runs it after the stack is up.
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

	written, err := lookups.Seed(ctx, pool)
	if err != nil {
		return fmt.Errorf("seeding lookups after %d rows: %w", written, err)
	}
	slog.Info("seeded lookups", "rows", lookups.Rows(), "written", written)
	return nil
}
