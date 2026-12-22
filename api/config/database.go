package config

import (
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"strings"
)

// The dev stack's two logins, which docker-compose.dev.yml publishes on 5459.
const (
	devDatabaseURL      = "postgres://meso_app:meso_app@localhost:5459/meso?sslmode=disable"
	devOwnerDatabaseURL = "postgres://meso:meso@localhost:5459/meso?sslmode=disable"
)

// databaseURLs builds the server's connection string and the owner's from the
// POSTGRES_ variables. With POSTGRES_HOST unset, both are the dev stack's. With
// POSTGRES_OWNER_USERNAME unset, the server's login does the owner's work too.
func databaseURLs() (server, owner string, err error) {
	host := os.Getenv("POSTGRES_HOST")
	if host == "" {
		// The dev stack is where an ignored URL would send its writes.
		for _, retired := range []string{"DATABASE_URL", "MIGRATION_DATABASE_URL"} {
			if os.Getenv(retired) != "" {
				return "", "", errors.New(retired + " is retired: set POSTGRES_HOST, POSTGRES_DB, POSTGRES_USERNAME and POSTGRES_PASSWORD instead")
			}
		}
		return devDatabaseURL, devOwnerDatabaseURL, nil
	}

	var missing []string
	require := func(name string) string {
		value := os.Getenv(name)
		if value == "" {
			missing = append(missing, name)
		}
		return value
	}
	database, username, password := require("POSTGRES_DB"), require("POSTGRES_USERNAME"), require("POSTGRES_PASSWORD")
	if len(missing) > 0 {
		return "", "", fmt.Errorf("settings not set beside POSTGRES_HOST: %s", strings.Join(missing, ", "))
	}
	login := func(username, password string) string {
		return (&url.URL{
			Scheme:   "postgres",
			User:     url.UserPassword(username, password),
			Host:     net.JoinHostPort(host, getEnv("POSTGRES_PORT", "5432")),
			Path:     "/" + database,
			RawQuery: "sslmode=disable",
		}).String()
	}
	server = login(username, password)
	if ownerName := os.Getenv("POSTGRES_OWNER_USERNAME"); ownerName != "" {
		return server, login(ownerName, os.Getenv("POSTGRES_OWNER_PASSWORD")), nil
	}
	return server, server, nil
}
