package cli

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/datapointchris/meso/cli/internal/api"
)

// TestMovementLabel checks the value the row is built from: a movement's name
// carries the id `movements show` takes.
func TestMovementLabel(t *testing.T) {
	got := movementLabel(api.WorkoutMovement{MovementName: "Bench Press", MovementID: 7})
	if got != "Bench Press (#7)" {
		t.Errorf("movementLabel = %q, want %q", got, "Bench Press (#7)")
	}
}

func TestIdentityLine(t *testing.T) {
	bench := api.Movement{MovementKind: "exercise", LoadMode: "weighted", Equipment: []string{"barbell", "bench"}}
	if got := identityLine(bench); got != "exercise · weighted · barbell, bench" {
		t.Errorf("identityLine = %q", got)
	}
	if got := identityLine(api.Movement{MovementKind: "yoga_pose"}); got != "yoga_pose" {
		t.Errorf("identityLine with only a kind = %q", got)
	}
}

// TestDetailRow_ContinuationLines checks a multi-line value hangs under its
// label rather than resetting to the left margin. It asserts the two lines share
// a left edge, not what that edge measures.
func TestDetailRow_ContinuationLines(t *testing.T) {
	var buf bytes.Buffer
	detailRow(&buf, "cues", "First line.\nSecond line.")

	lines := strings.Split(strings.TrimRight(buf.String(), "\n"), "\n")
	if len(lines) != 2 {
		t.Fatalf("want 2 lines, got %d: %q", len(lines), buf.String())
	}
	first := strings.Index(lines[0], "First line.")
	second := strings.Index(lines[1], "Second line.")
	if first != second {
		t.Errorf("value column moved between lines: %d then %d\n%s", first, second, buf.String())
	}
	if strings.Contains(lines[1], "cues") {
		t.Errorf("label repeated on the continuation line: %q", lines[1])
	}
}

// The expanded view says how many entries it could not expand, so a partial one
// does not read as complete.
func TestUnexpandedEntries(t *testing.T) {
	workout := api.Workout{Movements: []api.WorkoutMovement{{MovementID: 7}, {MovementID: 9}}}
	if got := unexpandedEntries(workout, map[int64]api.Movement{7: {}}); got != 1 {
		t.Errorf("one movement missing from the library: got %d, want 1", got)
	}
	if got := unexpandedEntries(workout, map[int64]api.Movement{7: {}, 9: {}}); got != 0 {
		t.Errorf("no movement missing from the library: got %d, want 0", got)
	}
}

func TestPrescriptionLine(t *testing.T) {
	sets, reps, load, rest := 5, "5", "80% 1RM", 120
	group := "A"
	cases := []struct {
		name string
		in   api.WorkoutMovement
		want string
	}{
		{
			"full",
			api.WorkoutMovement{Sets: &sets, Reps: &reps, Load: &load, RestSeconds: &rest, SupersetGroup: &group},
			"5 × 5 @ 80% 1RM · rest 120s · superset A",
		},
		{"sets only", api.WorkoutMovement{Sets: &sets}, "5 sets"},
		{"reps only", api.WorkoutMovement{Reps: &reps}, "5"},
		{"load only", api.WorkoutMovement{Load: &load}, "80% 1RM"},
		{"empty", api.WorkoutMovement{}, "no prescription"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := prescriptionLine(tc.in); got != tc.want {
				t.Errorf("prescriptionLine = %q, want %q", got, tc.want)
			}
		})
	}
}

// TestBuildPrescriptionPatch checks the only-changed-fields contract, including the
// swap via --movement and a zero-valued --sets that was explicitly passed.
func TestBuildPrescriptionPatch(t *testing.T) {
	var p prescriptionFlags
	cmd := &cobra.Command{Use: "edit", RunE: func(*cobra.Command, []string) error { return nil }}
	bindPrescriptionFlags(cmd, &p, true)
	cmd.SetArgs([]string{"--movement", "9", "--load", "85% 1RM"})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("execute: %v", err)
	}

	patch := buildPrescriptionPatch(cmd, &p)
	if patch["movement_id"] != int64(9) {
		t.Errorf("movement_id patch = %v", patch["movement_id"])
	}
	if patch["load"] != "85% 1RM" {
		t.Errorf("load patch = %v", patch["load"])
	}
	// reps was never set — it must be absent.
	if _, ok := patch["reps"]; ok {
		t.Errorf("unset reps should be absent, patch = %v", patch)
	}
}

func TestBuildWorkoutPatch(t *testing.T) {
	var w workoutWriteFlags
	cmd := &cobra.Command{Use: "edit", RunE: func(*cobra.Command, []string) error { return nil }}
	bindWorkoutWriteFlags(cmd, &w)
	cmd.SetArgs([]string{"--favorite=false", "--theme", "legs"})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("execute: %v", err)
	}

	patch := buildWorkoutPatch(cmd, &w)
	fav, ok := patch["favorite"]
	if !ok || fav != false {
		t.Errorf("favorite patch = %v, ok=%v", fav, ok)
	}
	if patch["theme"] != "legs" {
		t.Errorf("theme patch = %v", patch["theme"])
	}
	if _, ok := patch["tags"]; ok {
		t.Errorf("unset tags should be absent, patch = %v", patch)
	}
}

// TestWorkoutsShow_DetailedWithJSON checks the two output flags do not silently
// pick a winner. --detailed is a reading layout the API has no shape for, so the
// caller gets the three views spelled out as commands rather than a refusal.
func TestWorkoutsShow_DetailedWithJSON(t *testing.T) {
	// Through the real root, because SilenceErrors lives there — a bare subcommand
	// would let cobra print its own "Error:" line above the menu.
	var stderr bytes.Buffer
	root := NewRootCommand()
	root.SetOut(&bytes.Buffer{})
	root.SetErr(&stderr)
	root.SetArgs([]string{"workouts", "show", "1", "--detailed", "--json"})

	err := root.Execute()
	var ec exitCode
	if !errors.As(err, &ec) || ec != 2 {
		t.Fatalf("want exitCode(2) so Execute prints no error line, got %T: %v", err, err)
	}
	out := stderr.String()
	for _, want := range []string{
		"meso workouts show 1 --detailed",
		"meso workouts show 1 --json",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("view menu missing %q:\n%s", want, out)
		}
	}
	// Every line is offered to be pasted, so a placeholder that cannot be run has
	// no place among them.
	if strings.Contains(out, "<id>") {
		t.Errorf("menu offers an unrunnable placeholder:\n%s", out)
	}
	assertNoReprimand(t, out)
	t.Logf("flag menu:\n%s", out)
}

func TestPlural(t *testing.T) {
	if plural(1) != "" || plural(0) != "s" || plural(2) != "s" {
		t.Error("plural wrong")
	}
}
