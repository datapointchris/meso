package config

import "os"

type Config struct {
	// DatabaseURL is the server's pool, logged in as the meso_app role, which
	// holds DML on the tables and no DDL.
	DatabaseURL string
	// OwnerDatabaseURL is the owner role's login, which `meso-api migrate` and
	// the seed use. It is DatabaseURL where a deployment names one login, as a
	// migration job does with the owner's.
	OwnerDatabaseURL string
	Port             string
	Env              string
	// OIDCIssuer is the identity provider. It signs the CLI's access tokens,
	// and it logs the SPA's browsers in. Only the deployment knows it, so it
	// has no default, and production refuses to start without it.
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

func Load() (*Config, error) {
	databaseURL, ownerDatabaseURL, err := databaseURLs()
	if err != nil {
		return nil, err
	}
	return &Config{
		DatabaseURL:       databaseURL,
		OwnerDatabaseURL:  ownerDatabaseURL,
		Port:              getEnv("PORT", "8088"),
		Env:               getEnv("MESO_ENV", "production"),
		OIDCIssuer:        getEnv("OIDC_ISSUER", ""),
		CLIClientIDPrefix: getEnv("MESO_CLI_CLIENT_ID_PREFIX", "meso-cli-"),
		WebClientID:       getEnv("MESO_WEB_CLIENT_ID", "meso-web"),
		WebClientSecret:   getEnv("MESO_WEB_CLIENT_SECRET", ""),
		PublicURL:         getEnv("PUBLIC_URL", ""),
	}, nil
}

func getEnv(key, fallback string) string {
	if v, ok := os.LookupEnv(key); ok {
		return v
	}
	return fallback
}
