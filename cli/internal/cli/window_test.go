package cli

import (
	"errors"
	"testing"
	"time"

	"github.com/datapointchris/goclikit"
	"github.com/spf13/cobra"
)

func TestTimeWindow(t *testing.T) {
	loc := time.FixedZone("UTC-4", -4*60*60)
	now := time.Date(2026, 10, 18, 12, 0, 0, 0, loc)

	cases := []struct {
		name         string
		sinceDefault string
		args         []string
		since, until time.Time
		refused      bool
	}{
		{name: "the default applies alone", sinceDefault: "30d", since: now.AddDate(0, 0, -30)},
		{
			name: "--until alone drops the default", sinceDefault: "30d",
			args: []string{"--until", "2026-10-07"}, until: time.Date(2026, 10, 8, 0, 0, 0, 0, loc),
		},
		{name: "a refused window is a usage error", args: []string{"--since", "1d", "--until", "2d"}, refused: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cmd := &cobra.Command{Use: "read"}
			var w timeWindow
			w.bind(cmd, tc.sinceDefault)
			if err := cmd.ParseFlags(tc.args); err != nil {
				t.Fatalf("parse: %v", err)
			}
			got, err := w.resolve(cmd, now)
			if tc.refused {
				if !errors.Is(err, goclikit.ErrUsage) {
					t.Fatalf("err = %v, want a usage error", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("resolve: %v", err)
			}
			if !got.Since.Equal(tc.since) || !got.Until.Equal(tc.until) {
				t.Errorf("window = %v → %v, want %v → %v", got.Since, got.Until, tc.since, tc.until)
			}
		})
	}
}
