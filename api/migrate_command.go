package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os/signal"
	"syscall"

	"meso/api/config"
	"meso/api/database"
	"meso/api/lookups"
)

// migrationsDir holds the goose migrations, relative to the working directory,
// which is the image's /app.
const migrationsDir = "migrations"

// command runs the subcommand args name. migrate is the only one. It applies
// every migration the database lacks, then writes the lookup rows, logged in
// as the owner, and exits. The owner is POSTGRES_OWNER_USERNAME where that is
// set, and POSTGRES_USERNAME otherwise. On a database already at the newest
// migration it applies none, and on one already holding every lookup row it
// writes none.
func command(args []string) error {
	if len(args) != 1 || args[0] != "migrate" {
		return errors.New("usage: meso-api, which serves, or meso-api migrate, which migrates and seeds as the database's owner")
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	cfg, err := config.Load()
	if err != nil {
		return err
	}
	pool, err := database.NewPool(ctx, cfg.OwnerDatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()
	role := database.Role(cfg.OwnerDatabaseURL)

	applied, version, err := database.Migrate(ctx, pool, migrationsDir)
	if err != nil {
		return fmt.Errorf("migrating as %s after %d applied: %w", role, applied, err)
	}
	slog.Info("migrations applied", "role", role, "applied", applied, "version", version)

	written, err := lookups.Seed(ctx, pool)
	if err != nil {
		return fmt.Errorf("seeding lookups as %s after %d rows: %w", role, written, err)
	}
	slog.Info("seeded lookups", "role", role, "rows", lookups.Rows(), "written", written)
	return nil
}
