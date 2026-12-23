package cli

import (
	"testing"

	"github.com/spf13/cobra"

	"github.com/datapointchris/meso/cli/internal/api"
)

func TestCycleTargetLabel(t *testing.T) {
	metric := ptr("deadlift-working-weight")
	for want, cycle := range map[string]api.Cycle{
		"—":                             {},
		"deadlift-working-weight":       {TargetMetric: metric},
		"deadlift-working-weight → 315": {TargetMetric: metric, TargetValue: ptr(315.0)},
	} {
		if got := cycleTargetLabel(cycle); got != want {
			t.Errorf("cycleTargetLabel = %q, want %q", got, want)
		}
	}
}

// TestBuildCyclePatch checks the only-changed-fields contract, including clearing a
// nullable date by passing an explicit empty string.
func TestBuildCyclePatch(t *testing.T) {
	var c cycleWriteFlags
	cmd := &cobra.Command{Use: "edit", RunE: func(*cobra.Command, []string) error { return nil }}
	bindCycleWriteFlags(cmd, &c, "")
	cmd.SetArgs([]string{"--status", "active", "--start-date", ""})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("execute: %v", err)
	}

	patch := buildCyclePatch(cmd, &c)
	if patch["status"] != "active" {
		t.Errorf("status patch = %v", patch["status"])
	}
	// start-date was passed explicitly (empty) — it must be present, to clear the date.
	if v, ok := patch["start_date"]; !ok || v != "" {
		t.Errorf("start_date patch = %v, ok=%v (want present and empty)", v, ok)
	}
	// goal was never set — it must be absent.
	if _, ok := patch["goal_summary"]; ok {
		t.Errorf("unset goal should be absent, patch = %v", patch)
	}
}

// TestBuildPeriodizationPatch checks the swap via --workout and a passed --phase.
func TestBuildPeriodizationPatch(t *testing.T) {
	var p periodizationFlags
	cmd := &cobra.Command{Use: "edit", RunE: func(*cobra.Command, []string) error { return nil }}
	bindPeriodizationFlags(cmd, &p, true)
	cmd.SetArgs([]string{"--workout", "9", "--phase", "taper"})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("execute: %v", err)
	}

	patch := buildPeriodizationPatch(cmd, &p)
	if patch["workout_id"] != int64(9) {
		t.Errorf("workout_id patch = %v", patch["workout_id"])
	}
	if patch["phase"] != "taper" {
		t.Errorf("phase patch = %v", patch["phase"])
	}
	if _, ok := patch["week"]; ok {
		t.Errorf("unset week should be absent, patch = %v", patch)
	}
}
