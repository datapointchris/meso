package cli

import (
	"errors"
	"io"
	"os"
	"testing"

	"github.com/datapointchris/goclikit"
	"github.com/datapointchris/goselfupdate/autoupdate"
)

// runLine drives the real tree through run, the path the shipped binary takes,
// with the version check suppressed. goclikit.Execute resolves the command
// from os.Args, so the line goes there rather than through SetArgs.
func runLine(t *testing.T, args ...string) error {
	t.Helper()
	original := os.Args
	os.Args = append([]string{"meso"}, args...)
	t.Cleanup(func() { os.Args = original })

	root := NewRootCommand()
	root.SetOut(io.Discard)
	root.SetErr(io.Discard)
	return run(root, autoupdate.Config{Suppress: true})
}

func TestAFlagAfterAnUnknownWordRefusesTheWord(t *testing.T) {
	for _, args := range [][]string{
		{"admin", "bogus", "--json"},
		{"sessions", "bogus", "--json"},
	} {
		if err := runLine(t, args...); !errors.Is(err, goclikit.ErrUsage) {
			t.Errorf("%v is not a usage error, so it would not exit 2: %v", args, err)
		}
	}
}

// cobra answers --help before it validates arguments, so a mistyped word typed
// with it would print the group's help and exit 0 as though the word had been
// a subcommand.
func TestAWordTypedWithHelpIsRefusedAtEveryGroup(t *testing.T) {
	for _, args := range [][]string{
		{"bogus", "--help"},
		{"admin", "bogus", "--help"},
		{"admin", "feedback", "bogus", "--help"},
		{"sessions", "bogus", "-h"},
	} {
		if err := runLine(t, args...); !errors.Is(err, goclikit.ErrUsage) {
			t.Errorf("%v is not a usage error, so it would not exit 2: %v", args, err)
		}
	}
}
