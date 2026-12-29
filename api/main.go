// Command meso-api serves the meso API, logged in to Postgres as the role
// POSTGRES_USERNAME names, which holds DML on every table and no DDL. It
// refuses a database whose migrations are behind its own. `meso-api migrate`
// brings them forward, then writes the lookup rows, logged in as the database's
// owner, and exits. Each deployment runs it before the server starts.
package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/datapointchris/goapiauth"
	"github.com/datapointchris/goapiauth/clientid"
	"github.com/datapointchris/gobrowserlogin"
	"github.com/datapointchris/gobrowserlogin/postgresstore"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"

	"meso/api/config"
	"meso/api/database"
	"meso/api/handlers"
	"meso/api/middleware"
	"meso/api/tracing"
)

func main() {
	// Structured JSON logs to stdout, so a log collector reading container
	// stdout can query their fields as labels.
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo})))

	if len(os.Args) > 1 {
		if err := command(os.Args[1:]); err != nil {
			slog.Error("migrate", "err", err)
			os.Exit(1)
		}
		return
	}

	cfg, err := config.Load()
	if err != nil {
		slog.Error("settings", "err", err)
		os.Exit(1)
	}

	ctx := context.Background()

	pool, err := database.NewPool(ctx, cfg.DatabaseURL)
	if err != nil {
		slog.Error("database pool", "err", err)
		os.Exit(1)
	}
	slog.Info("connected to database", "role", pool.Config().ConnConfig.User)
	if err := database.CheckMigrated(ctx, pool, migrationsDir); err != nil {
		pool.Close()
		slog.Error("schema", "err", err)
		os.Exit(1)
	}
	defer pool.Close()

	var metadata http.Handler
	if cfg.PublicURL != "" {
		metadata = goapiauth.ProtectedResourceMetadata{Resource: cfg.PublicURL, Issuer: cfg.OIDCIssuer}
	} else {
		slog.Warn("PUBLIC_URL is unset, so no RFC 9728 metadata is served and `meso auth login <url>` cannot discover the issuer")
	}
	mux := handlers.NewRouter(pool, metadata)

	var handler http.Handler
	if cfg.Env == "development" {
		handler = middleware.DevCORS(middleware.DevGroups(mux, handlers.AdminGroup))
	} else {
		// Both read the identity provider in the background, so a provider that
		// is down at start costs the browser login and bearer verification until
		// it answers, rather than the whole API. /health leaves them out, so the
		// outage does not take the API out of service either.
		if cfg.OIDCIssuer == "" {
			slog.Error("settings", "err", "OIDC_ISSUER is unset: production verifies every token against the identity provider it names, and logs browsers in through it")
			os.Exit(1)
		}
		verifier, verifierErr := goapiauth.NewConnecting(goapiauth.Config{
			Issuer:        cfg.OIDCIssuer,
			PersonPrefix:  cfg.CLIClientIDPrefix,
			ServicePrefix: clientid.ServicePrefix("meso"),
		})
		if verifierErr != nil {
			slog.Error("oidc verifier", "err", verifierErr)
			os.Exit(1)
		}
		sessions, sessionsErr := browserSessions(cfg, pool)
		if sessionsErr != nil {
			slog.Error("browser login", "err", sessionsErr)
			os.Exit(1)
		}
		go verifier.Run(ctx, slog.Default())
		go sessions.Run(ctx)
		mux.HandleFunc("GET "+middleware.LoginPath, sessions.Login)
		mux.HandleFunc("GET "+middleware.CallbackPath, sessions.Callback)
		handler = middleware.RequireAuth(verifier, sessions, mux, handlers.ServiceRoutes)
	}

	// A tracing setup the environment gets wrong logs `tracing is off` and the API
	// serves every request untraced.
	tracerProvider, err := tracing.Start(ctx)
	if err != nil {
		slog.Error("tracing is off", "err", err)
	}
	if tracerProvider != nil {
		handler = tracing.Handler(handler, tracerProvider)
		slog.Info("tracing requests over OTLP")
	}

	srv := &http.Server{
		Addr:         ":" + cfg.Port,
		Handler:      handler,
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 15 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	go func() {
		slog.Info("api listening", "port", cfg.Port, "env", cfg.Env)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			slog.Error("server", "err", err)
			os.Exit(1)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	sig := <-quit
	slog.Info("shutting down", "signal", sig.String())

	shutCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutCtx); err != nil {
		slog.Error("shutdown", "err", err)
	} else {
		slog.Info("stopped gracefully")
	}
	if tracerProvider != nil {
		if err := tracerProvider.Shutdown(shutCtx); err != nil {
			slog.Error("flush spans", "err", err)
		}
	}
}

// browserSessions logs the SPA's browsers in as this API's own confidential
// client, and keeps each session in the API's database. It asks for groups,
// because the admin routes read them from the session. It refuses a
// configuration that can never log anyone in; Run opens the session store and
// reads the provider.
func browserSessions(cfg *config.Config, pool *pgxpool.Pool) (*gobrowserlogin.Connecting, error) {
	if cfg.PublicURL == "" || cfg.WebClientSecret == "" {
		return nil, errors.New("PUBLIC_URL and MESO_WEB_CLIENT_SECRET must both be set: the login's callback is under the one, and the API authenticates to the provider with the other")
	}
	return gobrowserlogin.NewConnecting(gobrowserlogin.Config{
		Issuer:       cfg.OIDCIssuer,
		ClientID:     cfg.WebClientID,
		ClientSecret: cfg.WebClientSecret,
		RedirectURL:  strings.TrimSuffix(cfg.PublicURL, "/") + middleware.CallbackPath,
		Scopes:       []string{"openid", "profile", "groups"},
		Logger:       slog.Default(),
	}, func(ctx context.Context) (gobrowserlogin.Store, error) {
		return postgresstore.New(ctx, stdlib.OpenDBFromPool(pool))
	})
}
