// Package lookups holds the rows every lookup table must carry before the
// database accepts a write, and writes them. They are the categoricals with no
// CLI verb behind them: the vocabularies below, and the muscle catalog in
// muscles.go. `meso-api migrate` writes them to a deployment after it migrates,
// and the handler tests write them to a throwaway database, so a test runs
// against the rows production has.
package lookups

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
)

// vocabulary is a lookup table and the names it holds.
type vocabulary struct {
	table string
	names []string
}

var vocabularies = []vocabulary{
	{"movement_kinds", []string{"exercise", "stretch", "yoga_pose"}},
	{"relationship_kinds", []string{"alternate", "antagonist", "progression", "regression", "see_also"}},
	{"cycle_statuses", []string{"planned", "active", "paused", "completed"}},
	{"set_kinds", []string{"working", "warmup", "amrap", "drop", "failure"}},
	{"load_modes", []string{"weighted", "bodyweight", "timed", "assisted"}},
}

// Seed upserts every vocabulary name and the muscle catalog, and returns how
// many rows it inserted or changed. A database that already holds every row
// as this release has it gets no write, so a re-run returns 0.
func Seed(ctx context.Context, pool *pgxpool.Pool) (int, error) {
	written := 0
	for _, v := range vocabularies {
		for _, name := range v.names {
			// Table name is a trusted constant from this file, never user input.
			query := "INSERT INTO " + v.table + " (name) VALUES ($1) ON CONFLICT (name) DO NOTHING"
			tag, err := pool.Exec(ctx, query, name)
			if err != nil {
				return written, fmt.Errorf("seeding %s: %w", v.table, err)
			}
			written += int(tag.RowsAffected())
		}
	}
	for _, m := range muscles {
		tag, err := pool.Exec(ctx,
			`INSERT INTO muscles (name, region) VALUES ($1, $2)
			 ON CONFLICT (name) DO UPDATE SET region = EXCLUDED.region
			 WHERE muscles.region IS DISTINCT FROM EXCLUDED.region`,
			m.Name, m.Region)
		if err != nil {
			return written, fmt.Errorf("seeding muscles: %w", err)
		}
		written += int(tag.RowsAffected())
	}
	return written, nil
}

// Rows is how many rows Seed ensures, written or already there.
func Rows() int {
	total := len(muscles)
	for _, v := range vocabularies {
		total += len(v.names)
	}
	return total
}
