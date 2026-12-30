package database

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// TestPool wraps pgxpool.Pool for use in integration tests, giving the handler
// test harness a distinct type to build its mux from.
type TestPool struct {
	Pool *pgxpool.Pool
}

// Role names the login in a connection URL, or is empty where the URL does not parse.
func Role(databaseURL string) string {
	cfg, err := pgx.ParseConfig(databaseURL)
	if err != nil {
		return ""
	}
	return cfg.User
}

// serverWait is how long NewPool waits for its first connection. A cluster's
// network policy can drop a new pod's packets for a moment after the pod
// starts, and the Postgres server may be starting beside it.
const serverWait = 60 * time.Second

// serverRetry is the wait between two attempts to reach the server.
const serverRetry = 2 * time.Second

// connectTimeout bounds one attempt, so a host that drops packets fails its
// dial in seconds rather than at the system's TCP timeout.
const connectTimeout = 5 * time.Second

// passingAnswers are the SQLSTATEs a server gives while it cannot serve yet:
// starting up, recovering or shutting down (57P01 to 57P03), or out of
// connections (53300). Each passes with time, so each is waited on.
var passingAnswers = map[string]bool{"57P01": true, "57P02": true, "57P03": true, "53300": true}

// NewPool opens a pool on databaseURL once a ping succeeds. A server that
// cannot be reached, or that answers one of passingAnswers, is pinged again
// for up to serverWait. Any other answer, such as a wrong password or an
// absent database, fails at once, because waiting cannot change it.
func NewPool(ctx context.Context, databaseURL string) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		return nil, fmt.Errorf("parsing database URL: %w", err)
	}
	if cfg.ConnConfig.ConnectTimeout == 0 || cfg.ConnConfig.ConnectTimeout > connectTimeout {
		cfg.ConnConfig.ConnectTimeout = connectTimeout
	}

	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("creating connection pool: %w", err)
	}

	target := []any{"role", cfg.ConnConfig.User, "host", cfg.ConnConfig.Host, "database", cfg.ConnConfig.Database}
	if err := waitForServer(ctx, pool.Ping, target...); err != nil {
		pool.Close()
		return nil, fmt.Errorf("pinging database as %s at %s/%s: %w", cfg.ConnConfig.User, cfg.ConnConfig.Host, cfg.ConnConfig.Database, err)
	}

	return pool, nil
}

// waitForServer logs each attempt that fails, with target's attributes, so a
// process ended mid-wait has already said which server it was waiting on.
func waitForServer(ctx context.Context, ping func(context.Context) error, target ...any) error {
	started := time.Now()
	ctx, cancel := context.WithTimeout(ctx, serverWait)
	defer cancel()
	for attempt := 1; ; attempt++ {
		err := ping(ctx)
		var answered *pgconn.PgError
		switch {
		case err == nil:
			return nil
		case errors.As(err, &answered) && !passingAnswers[answered.Code]:
			return err
		}
		slog.WarnContext(ctx, "database not answering yet", append([]any{"attempt", attempt, "waited", time.Since(started).Round(time.Second).String(), "err", err}, target...)...)
		select {
		case <-ctx.Done():
			waited := time.Since(started).Round(time.Second)
			if errors.Is(ctx.Err(), context.DeadlineExceeded) {
				return fmt.Errorf("no answer within %v: %w", waited, err)
			}
			return fmt.Errorf("stopped after %v while waiting for an answer: %w", waited, err)
		case <-time.After(serverRetry):
		}
	}
}
