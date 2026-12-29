package cli

import (
	"fmt"
	"io"
	"strings"
	"text/tabwriter"

	"github.com/datapointchris/goclikit"
	"github.com/spf13/cobra"

	"github.com/datapointchris/meso/cli/internal/api"
)

func newAdminFeedbackCommand() *cobra.Command {
	cmd := goclikit.AsNamespace(&cobra.Command{
		Use:   "feedback",
		Short: "Read and triage feedback captured in the app",
		Long: "Feedback is captured by the button in the web app — a papercut or an idea,\n" +
			"offloaded mid-session without leaving what you were doing. This is where it\n" +
			"gets read and worked through. meso keeps it and forwards it nowhere;\n" +
			"`list --json` is how it gets anywhere else.\n\n" +
			"There is no bug/idea/improvement category on purpose: the body says what it\n" +
			"is, and the response is the same either way.\n\n" +
			"Capturing feedback needs only a login. Reading, editing and deleting it need\n" +
			"membership in the admin group.",
		Example: "  meso admin feedback list                                              # feedback still to work through\n" +
			"  meso admin feedback show 019f3a52-8c1e-7d4b-a6f0-2e9b7c4d1a38      # one item in full\n" +
			"  meso admin feedback complete 019f3a52-8c1e-7d4b-a6f0-2e9b7c4d1a38  # mark it handled\n" +
			"  meso admin feedback list --status all --json                          # everything, for another tool to read",
	})
	withNotFoundHints(cmd, hintFeedback)
	cmd.AddCommand(
		newFeedbackListCommand(),
		newFeedbackShowCommand(),
		newFeedbackAddCommand(),
		newFeedbackEditCommand(),
		newFeedbackCompleteCommand(),
		newFeedbackDeleteCommand(),
	)
	return cmd
}

// feedbackStatusFilter maps a --status value onto the status the API filters
// by, where the empty string means every status. Reaching that empty string
// takes an explicit `all`: this is a triage queue, and a default that includes
// closed feedback buries the items still waiting on a response behind every
// one already dealt with.
func feedbackStatusFilter(status string) (string, error) {
	switch status {
	case "open", "done":
		return status, nil
	case "all":
		return "", nil
	}
	return "", goclikit.UsageError(fmt.Errorf("unknown --status %q: pass open, done or all", status))
}

func newFeedbackListCommand() *cobra.Command {
	var (
		status, search string
		asJSON         bool
	)
	cmd := &cobra.Command{
		Use:   "list [flags]",
		Short: "List open feedback, newest first",
		Long: "List feedback. This is a triage queue, so it shows open feedback by default —\n" +
			"closed items would otherwise pile up in front of the ones still needing a\n" +
			"response. --status all lists every item, and --status done the closed ones.\n" +
			"--json emits the full rows for a tool or an agent to act on.",
		Example: "  meso admin feedback list                         # feedback still to work through\n" +
			"  meso admin feedback list --status all            # closed feedback too\n" +
			"  meso admin feedback list --search timer --json  # open items about the timer, for a script",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			wanted, err := feedbackStatusFilter(status)
			if err != nil {
				return err
			}
			client, err := newAPIClient(cmd.Context())
			if err != nil {
				return handleAPIError(err)
			}
			items, err := client.ListFeedback(cmd.Context(), api.FeedbackFilter{Status: wanted, Search: search})
			if err != nil {
				return handleAPIError(err)
			}
			if asJSON {
				err = encodeJSON(cmd.OutOrStdout(), items)
			} else {
				printFeedbackTable(cmd.OutOrStdout(), items)
			}
			// The default hides closed feedback, so a person reading a short
			// list learns where the rest went. stderr keeps it out of --json.
			if !cmd.Flags().Changed("status") {
				_, _ = fmt.Fprintln(cmd.ErrOrStderr(), "\nClosed feedback is hidden: meso admin feedback list --status all")
			}
			return err
		},
	}
	f := cmd.Flags()
	f.StringVar(&status, "status", "open", "Only feedback with this status (open | done | all)")
	f.StringVar(&search, "search", "", "Only feedback whose body matches this text")
	f.BoolVar(&asJSON, "json", false, "Output feedback as JSON to stdout")
	return cmd
}

func newFeedbackShowCommand() *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "show <id>",
		Short: "Show one piece of feedback in full",
		Example: "  meso admin feedback show 019f3a52-8c1e-7d4b-a6f0-2e9b7c4d1a38         # one item in full, with where it was raised\n" +
			"  meso admin feedback show 019f3a52-8c1e-7d4b-a6f0-2e9b7c4d1a38 --json  # the same, for a script",
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			client, err := newAPIClient(cmd.Context())
			if err != nil {
				return handleAPIError(err)
			}
			item, err := client.GetFeedback(cmd.Context(), args[0])
			if err != nil {
				return handleAPIError(err)
			}
			if asJSON {
				return encodeJSON(cmd.OutOrStdout(), item)
			}
			printFeedbackDetail(cmd.OutOrStdout(), item)
			return nil
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "Output the item as JSON to stdout")
	return cmd
}

func newFeedbackAddCommand() *cobra.Command {
	var (
		context string
		asJSON  bool
	)
	cmd := &cobra.Command{
		Use:   "add <body> [flags]",
		Short: "Capture feedback from the terminal",
		Long: "Capture feedback without going through the app — the same write the in-app\n" +
			"button makes. Useful when the thought arrives while you're already in a shell,\n" +
			"or for filing something on your behalf from a conversation.",
		Example: "  meso admin feedback add \"Session timer keeps resetting when the screen sleeps\"\n" +
			"      # capture a papercut from the terminal\n" +
			"  meso admin feedback add \"Cycle detail should show the week number\" --context /cycles/3\n" +
			"      # the same, about one screen of the app",
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			client, err := newAPIClient(cmd.Context())
			if err != nil {
				return handleAPIError(err)
			}
			item, err := client.CreateFeedback(cmd.Context(), api.FeedbackCreate{
				Body: args[0], ContextPath: context,
			})
			if err != nil {
				return handleAPIError(err)
			}
			return echoFeedback(cmd.OutOrStdout(), item, asJSON, "Captured")
		},
	}
	f := cmd.Flags()
	f.StringVar(&context, "context", "", "The app route it concerns (e.g. /cycles/3)")
	f.BoolVar(&asJSON, "json", false, "Output the captured item as JSON")
	return cmd
}

func newFeedbackEditCommand() *cobra.Command {
	var (
		body, context, status string
		asJSON                bool
	)
	cmd := &cobra.Command{
		Use:   "edit <id> [flags]",
		Short: "Edit feedback (only the flags you pass change)",
		Example: "  meso admin feedback edit 019f3a52-8c1e-7d4b-a6f0-2e9b7c4d1a38 --body \"clearer restatement\"  # reword it\n" +
			"  meso admin feedback edit 019f3a52-8c1e-7d4b-a6f0-2e9b7c4d1a38 --status open                 # reopen a closed item",
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			f := cmd.Flags()
			patch := map[string]any{}
			if f.Changed("body") {
				patch["body"] = body
			}
			if f.Changed("context") {
				patch["context_path"] = context
			}
			if f.Changed("status") {
				patch["status"] = status
			}
			if len(patch) == 0 {
				return errNothingToChange(cmd)
			}
			client, err := newAPIClient(cmd.Context())
			if err != nil {
				return handleAPIError(err)
			}
			item, err := client.UpdateFeedback(cmd.Context(), args[0], patch)
			if err != nil {
				return handleAPIError(err)
			}
			return echoFeedback(cmd.OutOrStdout(), item, asJSON, "Updated")
		},
	}
	f := cmd.Flags()
	f.StringVar(&body, "body", "", "Replace the feedback body")
	f.StringVar(&context, "context", "", "Change the app route it concerns")
	f.StringVar(&status, "status", "", "Change the status (open | done)")
	f.BoolVar(&asJSON, "json", false, "Output the updated item as JSON")
	return cmd
}

func newFeedbackCompleteCommand() *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "complete <id>",
		Short: "Close a piece of feedback",
		Long: "Close a piece of feedback for good by setting its status to done. Sugar over\n" +
			"`edit --status done`, since closing is the verb you reach for constantly and\n" +
			"editing is the one you rarely do.",
		Example: "  meso admin feedback complete 019f3a52-8c1e-7d4b-a6f0-2e9b7c4d1a38  # close an item once it is handled",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			client, err := newAPIClient(cmd.Context())
			if err != nil {
				return handleAPIError(err)
			}
			item, err := client.UpdateFeedback(cmd.Context(), args[0], map[string]any{"status": "done"})
			if err != nil {
				return handleAPIError(err)
			}
			return echoFeedback(cmd.OutOrStdout(), item, asJSON, "Closed")
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "Output the closed item as JSON")
	return cmd
}

func newFeedbackDeleteCommand() *cobra.Command {
	var yes bool
	cmd := &cobra.Command{
		Use:     "delete <id>",
		Short:   "Delete a piece of feedback",
		Example: "  meso admin feedback delete 019f3a52-8c1e-7d4b-a6f0-2e9b7c4d1a38 --yes  # delete it with no prompt",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			client, err := newAPIClient(cmd.Context())
			if err != nil {
				return handleAPIError(err)
			}
			if !yes {
				item, err := client.GetFeedback(cmd.Context(), args[0])
				if err != nil {
					return handleAPIError(err)
				}
				ok, confirmErr := confirm(cmd, fmt.Sprintf("Delete %q?", preview(item.Body)))
				if confirmErr != nil {
					return confirmErr
				}
				if !ok {
					_, _ = fmt.Fprintln(cmd.ErrOrStderr(), "Aborted.")
					return nil
				}
			}
			if err := client.DeleteFeedback(cmd.Context(), args[0]); err != nil {
				return handleAPIError(err)
			}
			_, _ = fmt.Fprintf(cmd.OutOrStdout(), "Deleted feedback %s.\n", args[0])
			return nil
		},
	}
	cmd.Flags().BoolVar(&yes, "yes", false, "Skip the confirmation prompt")
	return cmd
}

func echoFeedback(out io.Writer, f api.Feedback, asJSON bool, verb string) error {
	if asJSON {
		return encodeJSON(out, f)
	}
	_, _ = fmt.Fprintf(out, "%s feedback %s\n", verb, f.ID)
	return nil
}

func printFeedbackTable(out io.Writer, items []api.Feedback) {
	out = terminalWriter{out}
	if len(items) == 0 {
		_, _ = fmt.Fprintln(out, "No feedback matches. `meso admin feedback list --status all` lists closed\n"+
			"feedback too, and `meso admin feedback add \"<body>\"` captures one.")
		return
	}
	tw := tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
	_, _ = fmt.Fprintln(tw, "STATUS\tCAPTURED\tWHERE\tFEEDBACK\tID")
	for _, f := range items {
		_, _ = fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\n",
			f.Status, dateOf(f.CreatedAt), orDash(f.ContextPath), preview(f.Body), f.ID)
	}
	_ = tw.Flush()
}

func printFeedbackDetail(out io.Writer, f api.Feedback) {
	out = terminalWriter{out}
	_, _ = fmt.Fprintf(out, "Feedback %s\n", f.ID)
	_, _ = fmt.Fprintf(out, "  %-10s %s\n", "status:", f.Status)
	_, _ = fmt.Fprintf(out, "  %-10s %s\n", "captured:", dateOf(f.CreatedAt))
	_, _ = fmt.Fprintf(out, "  %-10s %s\n", "where:", orDash(f.ContextPath))
	_, _ = fmt.Fprintf(out, "  %-10s %s\n", "viewport:", viewportOf(f))
	if strings.TrimSpace(f.Body) != "" {
		_, _ = fmt.Fprintf(out, "\n%s\n", f.Body)
	}
}

// viewportOf renders the capture-time window size. It stays off the list table on
// purpose — triage scans that for what the feedback says, and the viewport only
// matters once you are reading one item and deciding what the layout was doing.
func viewportOf(f api.Feedback) string {
	if f.ViewportWidth == nil || f.ViewportHeight == nil {
		return "—"
	}
	return fmt.Sprintf("%d × %d", *f.ViewportWidth, *f.ViewportHeight)
}

// dateOf trims an RFC3339 timestamp to its calendar date for table display — the
// time of day is never what's being scanned for in a triage list.
func dateOf(timestamp string) string {
	if len(timestamp) >= 10 {
		return timestamp[:10]
	}
	return orDash(timestamp)
}
