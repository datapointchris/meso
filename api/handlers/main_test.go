package handlers_test

import (
	"bytes"
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/datapointchris/goapiauth"
	"github.com/datapointchris/gobrowserlogin/postgresstore"
	"github.com/jackc/pgx/v5/pgconn"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/testcontainers/testcontainers-go/wait"

	"meso/api/database"
	"meso/api/handlers"
)

// appDatabaseURL is the meso_app login every test's pool uses, as the server's
// does, so a statement the role holds no grant for fails here rather than in
// production. TestMain provisions it once: a throwaway testcontainers Postgres
// by default, or TEST_DATABASE_URL when set, an escape hatch for a faster local
// instance. The migrations and the lookup vocabulary go in up front as the
// owner, from TEST_MIGRATION_DATABASE_URL, or TEST_DATABASE_URL where that is
// unset.
var appDatabaseURL string

func TestMain(m *testing.M) {
	if databaseURL := os.Getenv("TEST_DATABASE_URL"); databaseURL != "" {
		appDatabaseURL = databaseURL
		mustPrepare(cmp.Or(os.Getenv("TEST_MIGRATION_DATABASE_URL"), databaseURL), databaseURL)
		os.Exit(m.Run())
	}

	ctx := context.Background()
	container, ownerURL, appURL, err := startPostgresContainer(ctx)
	if err != nil {
		log.Fatalf("starting postgres container: %v", err)
	}
	appDatabaseURL = appURL
	mustPrepare(ownerURL, appURL)

	code := m.Run()

	// Terminate explicitly — os.Exit skips deferred calls.
	if err := container.Terminate(ctx); err != nil {
		log.Printf("terminating postgres container: %v", err)
	}
	os.Exit(code)
}

func mustPrepare(ownerURL, appURL string) {
	if err := runMigrations(ownerURL); err != nil {
		log.Fatalf("migrating test database: %v", err)
	}
	if err := seedTestLookups(ownerURL); err != nil {
		log.Fatalf("seeding test lookups: %v", err)
	}
	if err := checkBrowserSessionTables(appURL); err != nil {
		log.Fatalf("checking the browser session tables against gobrowserlogin: %v", err)
	}
}

// startPostgresContainer starts Postgres as its superuser, which runs the dev
// stack's role script, and returns the owner's and meso_app's logins.
func startPostgresContainer(ctx context.Context) (container *postgres.PostgresContainer, ownerURL, appURL string, err error) {
	container, err = postgres.Run(ctx, "postgres:16-alpine",
		postgres.WithDatabase("meso_test"),
		postgres.WithUsername("postgres"),
		postgres.WithPassword("postgres"),
		postgres.WithInitScripts(filepath.Join("..", "..", "postgres-init", "owner-and-app-roles.sql")),
		testcontainers.WithWaitStrategy(
			wait.ForLog("database system is ready to accept connections").
				WithOccurrence(2).
				WithStartupTimeout(60*time.Second),
		),
	)
	if err != nil {
		return nil, "", "", err
	}
	superuserURL, err := container.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		_ = container.Terminate(ctx)
		return nil, "", "", err
	}
	login, err := url.Parse(superuserURL)
	if err != nil {
		_ = container.Terminate(ctx)
		return nil, "", "", err
	}
	login.User = url.UserPassword("meso", "meso")
	ownerURL = login.String()
	login.User = url.UserPassword("meso_app", "meso_app")
	return container, ownerURL, login.String(), nil
}

// runMigrations applies all goose migrations. goose needs a database/sql handle
// (its contract), separate from the pgxpool the app uses.
func runMigrations(databaseURL string) error {
	db, err := sql.Open("pgx", databaseURL)
	if err != nil {
		return fmt.Errorf("opening migration handle: %w", err)
	}
	defer func() { _ = db.Close() }()

	if err := goose.SetDialect("postgres"); err != nil {
		return fmt.Errorf("setting goose dialect: %w", err)
	}
	if err := goose.Up(db, "../migrations"); err != nil {
		return fmt.Errorf("running migrations: %w", err)
	}
	return nil
}

// checkBrowserSessionTables opens the browser session store as the server does.
// The browser session migration copies postgresstore.Schema, and New refuses
// tables it no longer matches.
func checkBrowserSessionTables(databaseURL string) error {
	db, err := sql.Open("pgx", databaseURL)
	if err != nil {
		return err
	}
	defer func() { _ = db.Close() }()
	_, err = postgresstore.New(context.Background(), db)
	return err
}

// seedTestLookups loads the categorical vocabulary the handler tests need. It
// mirrors cmd/seed but stays local so the tests never depend on the seed binary.
// Idempotent, so re-running against a provided TEST_DATABASE_URL is safe.
func seedTestLookups(databaseURL string) error {
	db, err := sql.Open("pgx", databaseURL)
	if err != nil {
		return err
	}
	defer func() { _ = db.Close() }()
	ctx := context.Background()

	kinds := []string{"exercise", "stretch", "yoga_pose"}
	for _, k := range kinds {
		if _, err := db.ExecContext(ctx, `INSERT INTO movement_kinds (name) VALUES ($1) ON CONFLICT DO NOTHING`, k); err != nil {
			return err
		}
	}
	relationshipKinds := []string{"alternate", "antagonist", "progression", "regression", "see_also"}
	for _, k := range relationshipKinds {
		if _, err := db.ExecContext(ctx, `INSERT INTO relationship_kinds (name) VALUES ($1) ON CONFLICT DO NOTHING`, k); err != nil {
			return err
		}
	}
	cycleStatuses := []string{"planned", "active", "paused", "completed"}
	for _, s := range cycleStatuses {
		if _, err := db.ExecContext(ctx, `INSERT INTO cycle_statuses (name) VALUES ($1) ON CONFLICT DO NOTHING`, s); err != nil {
			return err
		}
	}
	setKinds := []string{"working", "warmup", "amrap", "drop", "failure"}
	for _, k := range setKinds {
		if _, err := db.ExecContext(ctx, `INSERT INTO set_kinds (name) VALUES ($1) ON CONFLICT DO NOTHING`, k); err != nil {
			return err
		}
	}
	loadModes := []string{"weighted", "bodyweight", "timed", "assisted"}
	for _, m := range loadModes {
		if _, err := db.ExecContext(ctx, `INSERT INTO load_modes (name) VALUES ($1) ON CONFLICT DO NOTHING`, m); err != nil {
			return err
		}
	}
	muscles := map[string]string{
		"chest": "anterior", "triceps": "arms", "quads": "anterior",
		"hamstrings": "posterior", "glutes": "posterior", "shoulders": "shoulders",
	}
	for name, region := range muscles {
		if _, err := db.ExecContext(ctx, `INSERT INTO muscles (name, region) VALUES ($1, $2) ON CONFLICT DO NOTHING`, name, region); err != nil {
			return err
		}
	}
	return nil
}

// setupTestDB returns a meso_app pool against the shared test database and
// registers cleanup of the mutable table (movements; movement_muscles cascades),
// so each test starts from the same lookup-only baseline.
func setupTestDB(t *testing.T) *database.TestPool {
	t.Helper()
	ctx := context.Background()

	pool, err := database.NewPool(ctx, appDatabaseURL)
	require.NoError(t, err)

	t.Cleanup(func() {
		// Order matters: both workout_movements and session_movements reference
		// movements with ON DELETE RESTRICT, so their parents must be cleared first;
		// measurements reference metric_definitions with RESTRICT likewise. cycles
		// must go before workouts (cycle_workouts RESTRICTs the workout) and before
		// metric_definitions (cycles.target_metric references it).
		_, _ = pool.Exec(ctx, `DELETE FROM feedback`)
		pool.Exec(ctx, `DELETE FROM fitness_log_entries`) //nolint:errcheck // standalone, no FKs
		pool.Exec(ctx, `DELETE FROM cycles`)              //nolint:errcheck // cascades to cycle_workouts
		pool.Exec(ctx, `DELETE FROM measurements`)        //nolint:errcheck
		pool.Exec(ctx, `DELETE FROM metric_definitions`)  //nolint:errcheck
		pool.Exec(ctx, `DELETE FROM workout_sessions`)    //nolint:errcheck // cascades to session_movements, and those to session_sets
		pool.Exec(ctx, `DELETE FROM workouts`)            //nolint:errcheck // cascades to workout_movements
		pool.Exec(ctx, `DELETE FROM movements`)           //nolint:errcheck // cascades to movement_muscles + movement_relationships
		pool.Close()
	})

	return &database.TestPool{Pool: pool}
}

// The handlers' pool is the role without DDL, so the suite exercises its grants
// rather than an owner's.
func TestHandlersPoolHoldsNoDDL(t *testing.T) {
	pool := setupTestDB(t)
	_, err := pool.Pool.Exec(t.Context(), `CREATE TABLE ddl_probe (id int)`)
	var pgErr *pgconn.PgError
	require.ErrorAs(t, err, &pgErr)
	require.Equal(t, "42501", pgErr.Code, "insufficient_privilege")
}

// buildTestMux builds the real production router against the test's throwaway
// Postgres. It delegates to handlers.NewRouter so the tests exercise the exact route
// table main() serves — the two can't drift.
func buildTestMux(pool *database.TestPool) *http.ServeMux {
	return handlers.NewRouter(pool.Pool, goapiauth.ProtectedResourceMetadata{Resource: "http://meso.test", Issuer: "http://auth.test"})
}

func postJSON(t *testing.T, mux http.Handler, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	b, err := json.Marshal(body)
	require.NoError(t, err)
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, path, bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()
	mux.ServeHTTP(rr, req)
	return rr
}

func putJSON(t *testing.T, mux http.Handler, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	b, err := json.Marshal(body)
	require.NoError(t, err)
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPut, path, bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()
	mux.ServeHTTP(rr, req)
	return rr
}

func patchJSON(t *testing.T, mux http.Handler, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	b, err := json.Marshal(body)
	require.NoError(t, err)
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPatch, path, bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()
	mux.ServeHTTP(rr, req)
	return rr
}

func getJSON(t *testing.T, mux http.Handler, path string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil)
	rr := httptest.NewRecorder()
	mux.ServeHTTP(rr, req)
	return rr
}

func deleteReq(t *testing.T, mux http.Handler, path string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodDelete, path, nil)
	rr := httptest.NewRecorder()
	mux.ServeHTTP(rr, req)
	return rr
}
