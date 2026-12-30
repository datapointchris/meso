package database

import (
	"context"
	"database/sql"
	"fmt"
	"os"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"github.com/pressly/goose/v3/lock"
)

// Migrate applies every goose migration in dir that the database lacks. It
// returns how many it applied and the version the database then holds. pool
// has to be the database's owner, which alone changes the schema. goose's
// session lock holds back a second Migrate on the same database until the
// first ends.
func Migrate(ctx context.Context, pool *pgxpool.Pool, dir string) (applied int, version int64, err error) {
	db := stdlib.OpenDBFromPool(pool)
	defer func() { _ = db.Close() }()
	locker, err := lock.NewPostgresSessionLocker()
	if err != nil {
		return 0, 0, fmt.Errorf("preparing the migration lock: %w", err)
	}
	provider, err := migrations(db, dir, goose.WithSessionLocker(locker))
	if err != nil {
		return 0, 0, err
	}
	results, err := provider.Up(ctx)
	if err != nil {
		return len(results), 0, fmt.Errorf("applying migrations: %w", err)
	}
	version, err = provider.GetDBVersion(ctx)
	if err != nil {
		return len(results), 0, fmt.Errorf("reading the version the migrations reached: %w", err)
	}
	return len(results), version, nil
}

// CheckMigrated refuses a database that lacks a migration in dir. The server's
// role cannot change the schema, so a server started before its release's
// migrations ran would fail on its first query of a new column instead.
func CheckMigrated(ctx context.Context, pool *pgxpool.Pool, dir string) error {
	db := stdlib.OpenDBFromPool(pool)
	defer func() { _ = db.Close() }()
	provider, err := migrations(db, dir)
	if err != nil {
		return err
	}
	current, target, err := provider.GetVersions(ctx)
	if err != nil {
		return fmt.Errorf("reading which migrations the database holds, which `meso-api migrate` applies as its owner: %w", err)
	}
	if current < target {
		return fmt.Errorf("the database holds migrations up to %d and this release needs %d: run `meso-api migrate` as the database's owner first", current, target)
	}
	return nil
}

func migrations(db *sql.DB, dir string, options ...goose.ProviderOption) (*goose.Provider, error) {
	provider, err := goose.NewProvider(goose.DialectPostgres, db, os.DirFS(dir), options...)
	if err != nil {
		return nil, fmt.Errorf("reading the migrations in %s: %w", dir, err)
	}
	return provider, nil
}
