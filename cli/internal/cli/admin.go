package cli

import (
	"github.com/datapointchris/goclikit"
	"github.com/spf13/cobra"
)

// newAdminCommand is the namespace for operating meso, as distinct from using it.
// The training nouns fill every other section of the top-level help: movements,
// workouts, sessions, cycles, metrics and log. So that help reads as a description
// of the domain. Commands that operate the application go here instead of diluting
// it. auth, config and update set up the CLI on one machine, so they sit at the
// root beside admin, in the App section.
//
// The convention is HashiCorp's (`vault operator`, `consul operator`, `nomad
// operator`), named `admin` rather than `operator` because "operator" in that world
// means cluster and consensus lifecycle — raft, seal, autopilot — and meso has no
// cluster. This is application administration.
//
// The privilege lives on the server. The API refuses these routes to a caller outside
// the identity provider's admin group, read from the access token's groups claim, so
// the CLI only carries the door: anyone holding the binary can read this help and
// cannot run what it describes. Capturing feedback needs only a login, and its own
// help says so.
func newAdminCommand() *cobra.Command {
	cmd := goclikit.AsNamespace(&cobra.Command{
		Use:   "admin",
		Short: "Administer the app itself, as opposed to your training",
		Long: "Commands about meso rather than about training. The training commands\n" +
			"operate your movement library, workouts, and history, and auth, config and\n" +
			"update set up this CLI; these operate the application. The server refuses\n" +
			"administration to anyone outside the admin group. A command open to every\n" +
			"user says so in its own help.",
		Example: "  meso admin feedback list                                              # feedback still to work through\n" +
			"  meso admin feedback complete 019f3a52-8c1e-7d4b-a6f0-2e9b7c4d1a38  # mark one item handled",
	})
	cmd.AddCommand(newAdminFeedbackCommand())
	return cmd
}
