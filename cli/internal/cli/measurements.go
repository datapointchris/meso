package cli

import (
	"fmt"
	"io"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/datapointchris/goclikit"
	"github.com/spf13/cobra"

	"github.com/datapointchris/meso/cli/internal/api"
)

func newMeasurementsCommand() *cobra.Command {
	cmd := goclikit.AsNamespace(&cobra.Command{
		Use:   "measurements",
		Short: "Record and review measurements — the tracked stat time series",
		Long: "A measurement is a dated reading of a metric (define metrics first with\n" +
			"`meso metrics define`). Record readings, list them, and view a metric's trend\n" +
			"over time with its improvement summary.",
		Example: "  meso measurements record deadlift-working-weight --value 225  # log today's reading\n" +
			"  meso measurements trend deadlift-working-weight               # how it has moved, with its summary\n" +
			"  meso measurements list --since 2026-07-01                     # every reading since a date",
	})
	withNotFoundHints(cmd, hintMeasurements)
	cmd.AddCommand(
		newMeasurementsRecordCommand(),
		newMeasurementsListCommand(),
		newMeasurementsTrendCommand(),
	)
	return cmd
}

func newMeasurementsRecordCommand() *cobra.Command {
	var (
		date, notes string
		value       float64
		asJSON      bool
	)
	cmd := &cobra.Command{
		Use:   "record <metric> --value <n> [flags]",
		Short: "Record a reading of a metric",
		Long: "Record a dated reading. The date defaults to today; the metric must already be\n" +
			"defined (`meso metrics define`).",
		Example: "  meso measurements record deadlift-working-weight --value 225  # today's reading\n" +
			"  meso measurements record 5k-time --value 1650 --date 2026-07-27 --notes 'negative split'\n" +
			"      # a reading from an earlier day, with a note",
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if !cmd.Flags().Changed("value") {
				return goclikit.UsageError(fmt.Errorf("a --value is required"))
			}
			in := api.MeasurementCreate{Metric: args[0], Value: value, MeasuredOn: date, Notes: notes}
			client, err := newAPIClient(cmd.Context())
			if err != nil {
				return handleAPIError(err)
			}
			m, err := client.RecordMeasurement(cmd.Context(), in)
			if err != nil {
				return handleAPIError(err)
			}
			if asJSON {
				return encodeJSON(cmd.OutOrStdout(), m)
			}
			_, _ = fmt.Fprintf(terminalWriter{cmd.OutOrStdout()}, "Recorded %s = %s on %s\n", m.Metric, formatValue(m.Value), m.MeasuredOn)
			return nil
		},
	}
	f := cmd.Flags()
	f.Float64Var(&value, "value", 0, "The measured value (required)")
	f.StringVar(&date, "date", "", "Date measured, YYYY-MM-DD (defaults to today)")
	f.StringVar(&notes, "notes", "", "Notes for the reading")
	f.BoolVar(&asJSON, "json", false, "Output the recorded measurement as JSON")
	return cmd
}

func newMeasurementsListCommand() *cobra.Command {
	var (
		window timeWindow
		metric string
		asJSON bool
	)
	cmd := &cobra.Command{
		Use:   "list [flags]",
		Short: "List measurements, newest first, optionally filtered",
		Example: "  meso measurements list --metric deadlift-working-weight  # every reading of one metric\n" +
			"  meso measurements list --since 2026-07-01 --json         # every reading since a date, for a script",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			w, err := window.resolve(cmd, time.Now())
			if err != nil {
				return err
			}
			filter := api.MeasurementFilter{Window: w, Metric: metric}
			client, err := newAPIClient(cmd.Context())
			if err != nil {
				return handleAPIError(err)
			}
			measurements, err := client.ListMeasurements(cmd.Context(), filter)
			if err != nil {
				return handleAPIError(err)
			}
			if asJSON {
				return encodeJSON(cmd.OutOrStdout(), measurements)
			}
			printMeasurementsTable(cmd.OutOrStdout(), measurements)
			return nil
		},
	}
	window.bind(cmd, "")
	f := cmd.Flags()
	f.StringVar(&metric, "metric", "", "Only readings of this metric")
	f.BoolVar(&asJSON, "json", false, "Output measurements as JSON to stdout")
	return cmd
}

func newMeasurementsTrendCommand() *cobra.Command {
	var (
		window timeWindow
		asJSON bool
	)
	cmd := &cobra.Command{
		Use:   "trend <metric> [flags]",
		Short: "Show a metric's trend over time with its improvement summary",
		Example: "  meso measurements trend deadlift-working-weight     # how a metric has moved\n" +
			"  meso measurements trend 5k-time --since 12w --json  # the last twelve weeks, for a script",
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			w, err := window.resolve(cmd, time.Now())
			if err != nil {
				return err
			}
			client, err := newAPIClient(cmd.Context())
			if err != nil {
				return handleAPIError(err)
			}
			trend, err := client.Trend(cmd.Context(), args[0], w)
			if err != nil {
				return handleAPIError(err)
			}
			if asJSON {
				return encodeJSON(cmd.OutOrStdout(), trend)
			}
			printTrend(cmd.OutOrStdout(), trend)
			return nil
		},
	}
	window.bind(cmd, "")
	cmd.Flags().BoolVar(&asJSON, "json", false, "Output the trend as JSON to stdout")
	return cmd
}

func printMeasurementsTable(out io.Writer, measurements []api.Measurement) {
	out = terminalWriter{out}
	if len(measurements) == 0 {
		_, _ = fmt.Fprintln(out, "No measurements match. `meso measurements list` lists every one, and\n"+
			"`meso measurements record <metric> --value <n>` records one.")
		return
	}
	tw := tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
	_, _ = fmt.Fprintln(tw, "DATE\tMETRIC\tVALUE\tSOURCE\tNOTES\tID")
	for _, m := range measurements {
		_, _ = fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\t%d\n",
			m.MeasuredOn, m.Metric, formatValue(m.Value), m.Source, orDash(m.Notes), m.ID)
	}
	_ = tw.Flush()
}

func printTrend(out io.Writer, t api.MetricTrend) {
	out = terminalWriter{out}
	_, _ = fmt.Fprintf(out, "%s  (%s, %s, %s)\n", t.Metric, t.Unit, t.Direction, t.Category)
	if t.Count == 0 {
		_, _ = fmt.Fprintln(out, "No readings yet. Record one with `meso measurements record`.")
		return
	}

	_, _ = fmt.Fprintf(out, "%d reading%s: first %s → latest %s   %s\n",
		t.Count, plural(t.Count), formatValue(*t.First), formatValue(*t.Latest), changeSummary(t))
	if spark := sparkline(t.Points); spark != "" {
		_, _ = fmt.Fprintf(out, "%s\n", spark)
	}

	tw := tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
	_, _ = fmt.Fprintln(tw, "  DATE\tVALUE")
	for _, p := range t.Points {
		_, _ = fmt.Fprintf(tw, "  %s\t%s\n", p.MeasuredOn, formatValue(p.Value))
	}
	_ = tw.Flush()
}

// changeSummary renders the net change with the API's verdict on it, so a smaller
// 5k time reads as improved even though the number went down. A flat verdict, or
// none, prints the change alone.
func changeSummary(t api.MetricTrend) string {
	if t.Change == nil || *t.Change == 0 {
		return "(no change)"
	}
	change := *t.Change
	sign := "+"
	magnitude := change
	if change < 0 {
		sign = "−"
		magnitude = -change
	}
	amount := fmt.Sprintf("%s%s %s", sign, formatValue(magnitude), t.Unit)
	if t.Verdict == nil || *t.Verdict == "flat" {
		return "(" + amount + ")"
	}
	return fmt.Sprintf("(%s, %s)", amount, *t.Verdict)
}

// sparkline renders the value series as block-glyph bars, min→max scaled across the
// eight levels. A flat or single-point series has no meaningful shape, so it returns
// empty and the caller skips it.
func sparkline(points []api.TrendPoint) string {
	if len(points) < 2 {
		return ""
	}
	min, max := points[0].Value, points[0].Value
	for _, p := range points {
		if p.Value < min {
			min = p.Value
		}
		if p.Value > max {
			max = p.Value
		}
	}
	if max == min {
		return ""
	}
	levels := []rune("▁▂▃▄▅▆▇█")
	var b strings.Builder
	for _, p := range points {
		idx := int((p.Value - min) / (max - min) * float64(len(levels)-1))
		b.WriteRune(levels[idx])
	}
	return b.String()
}

// formatValue renders a value without a trailing ".0" for whole numbers (185 not
// 185.0) while keeping decimals (202.5) — the shared measurement number format.
func formatValue(v float64) string {
	return strconv.FormatFloat(v, 'f', -1, 64)
}
