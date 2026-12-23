// Package lookups holds the rows every lookup table must carry before the
// database accepts a write, and writes them. They are the categoricals with no
// CLI verb behind them: the vocabularies below, and the muscle catalog in
// muscles.go. cmd/seed writes them to a deployment and the handler tests write
// them to a throwaway database, so a test runs against the rows production has.
package lookups

import (
	"context"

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

// SeedVocabularies upserts every name of every vocabulary, returning the count
// of rows written. Uses ON CONFLICT DO NOTHING so re-runs are no-ops.
func SeedVocabularies(ctx context.Context, pool *pgxpool.Pool) (int, error) {
	total := 0
	for _, v := range vocabularies {
		for _, name := range v.names {
			// Table name is a trusted constant from this file, never user input.
			query := "INSERT INTO " + v.table + " (name) VALUES ($1) ON CONFLICT (name) DO NOTHING"
			if _, err := pool.Exec(ctx, query, name); err != nil {
				return total, err
			}
			total++
		}
	}
	return total, nil
}

// SeedMuscles upserts the muscle catalog (name + region), returning the count
// written. ON CONFLICT keeps re-runs no-ops while refreshing region if it changed.
func SeedMuscles(ctx context.Context, pool *pgxpool.Pool) (int, error) {
	count := 0
	for _, m := range muscles {
		_, err := pool.Exec(ctx,
			`INSERT INTO muscles (name, region) VALUES ($1, $2)
			 ON CONFLICT (name) DO UPDATE SET region = EXCLUDED.region`,
			m.Name, m.Region)
		if err != nil {
			return count, err
		}
		count++
	}
	return count, nil
}
