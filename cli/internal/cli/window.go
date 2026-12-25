package cli

import (
	"time"

	"github.com/datapointchris/goclikit"
	"github.com/datapointchris/goclikit/timewindow"
	"github.com/spf13/cobra"

	"github.com/datapointchris/meso/cli/internal/api"
)

// timeWindow is a read's --since and --until.
type timeWindow struct {
	since, until string
}

// bind registers both flags. sinceDefault is the read's default window, shown in help.
func (w *timeWindow) bind(cmd *cobra.Command, sinceDefault string) {
	f := cmd.Flags()
	f.StringVar(&w.since, "since", sinceDefault, "Start of the window: "+timewindow.Forms)
	f.StringVar(&w.until, "until", "", "End of the window, the whole day when it is a day: "+timewindow.Forms)
}

// resolve turns both flags into instants against now, in now's zone. --until alone runs
// from the earliest row, so it drops --since's default.
func (w *timeWindow) resolve(cmd *cobra.Command, now time.Time) (api.Window, error) {
	since := w.since
	if cmd.Flags().Changed("until") && !cmd.Flags().Changed("since") {
		since = ""
	}
	window, err := timewindow.Parse(since, w.until, now)
	if err != nil {
		return api.Window{}, goclikit.UsageError(err)
	}
	return api.Window{Since: window.Since, Until: window.Until}, nil
}
