package cli

import (
	"fmt"
	"io"
	"text/tabwriter"

	"github.com/datapointchris/goclikit"
	"github.com/spf13/cobra"

	"github.com/datapointchris/meso/cli/internal/api"
)

func newMetricsCommand() *cobra.Command {
	cmd := goclikit.AsNamespace(&cobra.Command{
		Use:   "metrics",
		Short: "Define and list the tracked-stat vocabulary",
		Long: "A metric is a thing worth tracking over time — a lift's working weight, a 5k\n" +
			"time, a knee-to-wall ROM. Each carries a unit, a direction (which way is\n" +
			"improvement), and a category. Measurements are recorded against these.",
		Example: "  meso metrics list          # the stats a reading can be recorded against\n" +
			"  meso metrics show 5k-time  # one metric's unit, direction and category\n" +
			"  meso metrics define 5k-time --unit seconds --direction lower_better --category cardio\n" +
			"      # start tracking a new stat",
	})
	withNotFoundHints(cmd, hintMetrics)
	cmd.AddCommand(
		newMetricsListCommand(),
		newMetricsShowCommand(),
		newMetricsDefineCommand(),
		newMetricsEditCommand(),
		newMetricsDeleteCommand(),
	)
	return cmd
}

func newMetricsShowCommand() *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "show <name>",
		Short: "Show a metric's full definition, including how to measure it",
		Long: "The list is a table and a measurement protocol is a paragraph, so this is where\n" +
			"the how-to-measure lives. Read it before recording a reading — the series is\n" +
			"only comparable if every reading was taken the same way.",
		Example: "  meso metrics show heel-raise-capacity-right  # how to take the reading, before taking it",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			client, err := newAPIClient(cmd.Context())
			if err != nil {
				return handleAPIError(err)
			}
			metric, err := client.GetMetric(cmd.Context(), args[0])
			if err != nil {
				return handleAPIError(err)
			}
			if asJSON {
				return encodeJSON(cmd.OutOrStdout(), metric)
			}
			printMetricDetail(cmd.OutOrStdout(), metric)
			return nil
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "Output the metric as JSON to stdout")
	return cmd
}

func newMetricsEditCommand() *cobra.Command {
	var (
		label, unit, direction, category, howToMeasure string
		asJSON                                         bool
	)
	cmd := &cobra.Command{
		Use:   "edit <name> [flags]",
		Short: "Change a metric's label, unit, direction, category, or protocol",
		Long: "Update a metric definition in place. Only the flags you pass change. The name\n" +
			"is the key measurements and cycles reference, so it can't be edited — rename by\n" +
			"deleting and redefining.",
		Example: "  meso metrics edit back-squat-working-weight --label \"Back Squat (working)\"  # rename what the app shows\n" +
			"  meso metrics edit row-machine-500m --unit seconds --direction lower_better  # fix its unit and direction\n" +
			"  meso metrics edit toe-reach --how-to-measure \"Seated, legs straight...\"     # write down its protocol",
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			in := api.MetricDefinitionUpdate{}
			f := cmd.Flags()
			if f.Changed("label") {
				in.Label = &label
			}
			if f.Changed("unit") {
				in.Unit = &unit
			}
			if f.Changed("direction") {
				in.Direction = &direction
			}
			if f.Changed("category") {
				in.Category = &category
			}
			if f.Changed("how-to-measure") {
				in.HowToMeasure = &howToMeasure
			}
			if in.Label == nil && in.Unit == nil && in.Direction == nil && in.Category == nil && in.HowToMeasure == nil {
				return errNothingToChange(cmd)
			}
			client, err := newAPIClient(cmd.Context())
			if err != nil {
				return handleAPIError(err)
			}
			metric, err := client.UpdateMetric(cmd.Context(), args[0], in)
			if err != nil {
				return handleAPIError(err)
			}
			if asJSON {
				return encodeJSON(cmd.OutOrStdout(), metric)
			}
			_, _ = fmt.Fprintf(terminalWriter{cmd.OutOrStdout()}, "Updated %s — %s (%s, %s, %s)\n",
				metric.Name, metric.Label, metric.Unit, metric.Direction, metric.Category)
			return nil
		},
	}
	f := cmd.Flags()
	f.StringVar(&label, "label", "", "Display label shown in the app")
	f.StringVar(&unit, "unit", "", "Unit of measure (e.g. lb, seconds, cm, reps)")
	f.StringVar(&direction, "direction", "", "higher_better | lower_better")
	f.StringVar(&category, "category", "", "strength | cardio | mobility | body")
	f.StringVar(&howToMeasure, "how-to-measure", "", "What the metric is and how to take the reading (markdown)")
	f.BoolVar(&asJSON, "json", false, "Output the updated metric as JSON")
	return cmd
}

func newMetricsDeleteCommand() *cobra.Command {
	var yes bool
	cmd := &cobra.Command{
		Use:   "delete <name>",
		Short: "Delete a metric definition",
		Long: "Remove a metric from the tracked-stat vocabulary. A metric with recorded\n" +
			"measurements can't be deleted (delete those readings first); a cycle that\n" +
			"targets it simply loses its target.",
		Example: "  meso metrics delete continuous-easy-run  # stop tracking a stat that has no readings",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			name := args[0]
			if !yes {
				ok, confirmErr := confirm(cmd, fmt.Sprintf("Delete metric %q?", name))
				if confirmErr != nil {
					return confirmErr
				}
				if !ok {
					_, _ = fmt.Fprintln(cmd.ErrOrStderr(), "Aborted.")
					return nil
				}
			}
			client, err := newAPIClient(cmd.Context())
			if err != nil {
				return handleAPIError(err)
			}
			if err := client.DeleteMetric(cmd.Context(), name); err != nil {
				return handleAPIError(err)
			}
			_, _ = fmt.Fprintf(cmd.OutOrStdout(), "Deleted metric %s\n", name)
			return nil
		},
	}
	cmd.Flags().BoolVar(&yes, "yes", false, "Skip the confirmation prompt")
	return cmd
}

func newMetricsListCommand() *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "list",
		Short: "List metric definitions, grouped by category",
		Example: "  meso metrics list         # every metric, grouped by category\n" +
			"  meso metrics list --json  # the same, for a script",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			client, err := newAPIClient(cmd.Context())
			if err != nil {
				return handleAPIError(err)
			}
			metrics, err := client.ListMetrics(cmd.Context())
			if err != nil {
				return handleAPIError(err)
			}
			if asJSON {
				return encodeJSON(cmd.OutOrStdout(), metrics)
			}
			printMetricsTable(cmd.OutOrStdout(), metrics)
			return nil
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "Output metrics as JSON to stdout")
	return cmd
}

func newMetricsDefineCommand() *cobra.Command {
	var (
		label, unit, direction, category, howToMeasure string
		asJSON                                         bool
	)
	cmd := &cobra.Command{
		Use:   "define <name> [flags]",
		Short: "Define a metric to track",
		Long: "Define a metric. The name is the slug-shaped key everything addresses it by;\n" +
			"--label is what the app displays, defaulting to the name title-cased. Direction\n" +
			"is higher_better or lower_better (a heavier lift and a faster 5k both improve,\n" +
			"with opposite signs); category is strength, cardio, mobility, or body.\n\n" +
			"--how-to-measure is the protocol that produces the number. Without it the\n" +
			"series is only reproducible from memory, and a reading taken a different way\n" +
			"ruins the trend without ever looking wrong.",
		Example: "  meso metrics define deadlift-working-weight --unit lb --direction higher_better --category strength\n" +
			"      # a lift, where heavier is better\n" +
			"  meso metrics define 5k-time --unit seconds --direction lower_better --category cardio\n" +
			"      # a time, where faster is better\n" +
			"  meso metrics define row-machine-500m --label \"Row 500m\" --unit seconds --direction lower_better --category cardio\n" +
			"      # the same, with the label the app shows",
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			in := api.MetricDefinitionCreate{
				Name: args[0], Label: label, Unit: unit, Direction: direction,
				Category: category, HowToMeasure: howToMeasure,
			}
			client, err := newAPIClient(cmd.Context())
			if err != nil {
				return handleAPIError(err)
			}
			metric, err := client.DefineMetric(cmd.Context(), in)
			if err != nil {
				return handleAPIError(err)
			}
			if asJSON {
				return encodeJSON(cmd.OutOrStdout(), metric)
			}
			_, _ = fmt.Fprintf(terminalWriter{cmd.OutOrStdout()}, "Defined %s — %s (%s, %s, %s)\n",
				metric.Name, metric.Label, metric.Unit, metric.Direction, metric.Category)
			return nil
		},
	}
	f := cmd.Flags()
	f.StringVar(&label, "label", "", "Display label shown in the app (default: the name, title-cased)")
	f.StringVar(&unit, "unit", "", "Unit of measure (e.g. lb, seconds, cm, reps)")
	f.StringVar(&direction, "direction", "higher_better", "higher_better | lower_better")
	f.StringVar(&category, "category", "", "strength | cardio | mobility | body")
	f.StringVar(&howToMeasure, "how-to-measure", "", "What the metric is and how to take the reading (markdown)")
	f.BoolVar(&asJSON, "json", false, "Output the defined metric as JSON")
	return cmd
}

func printMetricDetail(out io.Writer, m api.MetricDefinition) {
	out = terminalWriter{out}
	_, _ = fmt.Fprintf(out, "%s  (%s)\n", m.Label, m.Name)
	_, _ = fmt.Fprintf(out, "  %-11s %s\n", "unit:", m.Unit)
	_, _ = fmt.Fprintf(out, "  %-11s %s\n", "direction:", m.Direction)
	_, _ = fmt.Fprintf(out, "  %-11s %s\n", "category:", m.Category)
	if m.HowToMeasure == "" {
		_, _ = fmt.Fprintf(out, "\nNo protocol recorded. Add one with:\n"+
			"  meso metrics edit %s --how-to-measure \"...\"\n", m.Name)
		return
	}
	_, _ = fmt.Fprintf(out, "\nHow to measure:\n%s\n", m.HowToMeasure)
}

func printMetricsTable(out io.Writer, metrics []api.MetricDefinition) {
	out = terminalWriter{out}
	if len(metrics) == 0 {
		_, _ = fmt.Fprintln(out, "No metrics defined. Define one with `meso metrics define`.")
		return
	}
	tw := tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
	_, _ = fmt.Fprintln(tw, "NAME\tLABEL\tUNIT\tDIRECTION\tCATEGORY")
	for _, m := range metrics {
		_, _ = fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\n", m.Name, m.Label, m.Unit, m.Direction, m.Category)
	}
	_ = tw.Flush()
}
