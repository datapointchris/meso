package config

import "os"

type Config struct {
	// DatabaseURL is the server's pool, logged in as the meso_app role, which
	// holds DML on the tables and no DDL.
	DatabaseURL string
	// MigrationDatabaseURL is the owner role's login, which the migrations and
	// the seed use. A deployment that sets only DATABASE_URL migrates on that.
	MigrationDatabaseURL string
	Port                 string
	Env                  string
	// OIDCIssuer is the identity provider. It signs the CLI's access tokens,
	// and it logs the SPA's browsers in.
	OIDCIssuer string
	// CLIClientIDPrefix is the per-product half of the CLI client naming
	// (`meso-cli-laptop`), and is what stops another product's token being
	// accepted here.
	CLIClientIDPrefix string
	// WebClientID and WebClientSecret are the confidential client this API logs
	// the SPA's browsers in as. Production refuses to start without the secret.
	WebClientID     string
	WebClientSecret string
	// PublicURL is the address clients reach this API at. Its RFC 9728 metadata
	// names it as the resource, and a CLI logging in through that document
	// refuses it unless the two match exactly. The browser login's callback is
	// under it too. Empty serves no metadata, since only the deployment knows
	// the address it is reached at, and production refuses to start without it.
	PublicURL string
}

func Load() *Config {
	// Unset, both point at the dev stack's two roles.
	migrationFallback := "postgres://meso:meso@localhost:5459/meso?sslmode=disable"
	if v, ok := os.LookupEnv("DATABASE_URL"); ok {
		migrationFallback = v
	}
	return &Config{
		DatabaseURL:          getEnv("DATABASE_URL", "postgres://meso_app:meso_app@localhost:5459/meso?sslmode=disable"),
		MigrationDatabaseURL: getEnv("MIGRATION_DATABASE_URL", migrationFallback),
		Port:                 getEnv("PORT", "8088"),
		Env:                  getEnv("ENV", "development"),
		OIDCIssuer:           getEnv("OIDC_ISSUER", "https://auth.ichrisbirch.com"),
		CLIClientIDPrefix:    getEnv("CLI_CLIENT_ID_PREFIX", "meso-cli-"),
		WebClientID:          getEnv("WEB_CLIENT_ID", "meso-web"),
		WebClientSecret:      getEnv("WEB_CLIENT_SECRET", ""),
		PublicURL:            getEnv("PUBLIC_URL", ""),
	}
}

func getEnv(key, fallback string) string {
	if v, ok := os.LookupEnv(key); ok {
		return v
	}
	return fallback
}
