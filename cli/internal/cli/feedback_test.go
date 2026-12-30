package cli

import (
	"errors"
	"testing"

	"github.com/datapointchris/goclikit"
	"github.com/spf13/cobra"

	"github.com/datapointchris/meso/cli/internal/api"
)

func TestViewportOf(t *testing.T) {
	if got := viewportOf(api.Feedback{ViewportWidth: ptr(390), ViewportHeight: ptr(844)}); got != "390 × 844" {
		t.Errorf("viewportOf a phone capture = %q", got)
	}
	// A CLI capture has no window to measure — an em dash, not a bogus 0 × 0.
	if got := viewportOf(api.Feedback{}); got != "—" {
		t.Errorf("viewportOf a CLI capture = %q, want an em dash", got)
	}
}

func TestFeedbackDateOf(t *testing.T) {
	if got := dateOf("2026-07-25T14:02:11Z"); got != "2026-07-25" {
		t.Errorf("dateOf(timestamp) = %q", got)
	}
	if got := dateOf(""); got != "—" {
		t.Errorf("dateOf(empty) = %q, want an em dash", got)
	}
}

// The admin namespace exists to keep the top-level help a description of the training
// domain. If feedback ever gets registered at the root, that intent is silently lost.
func TestAdminNamespaceOwnsFeedback(t *testing.T) {
	root := NewRootCommand()

	for _, cmd := range root.Commands() {
		if cmd.Name() == "feedback" {
			t.Error("feedback is registered at the root; it belongs under `admin`")
		}
	}

	admin := findCommand(root.Commands(), "admin")
	if admin == nil {
		t.Fatal("admin command not registered on root")
	}
	if findCommand(admin.Commands(), "feedback") == nil {
		t.Error("feedback not registered under admin")
	}
}

// Update lives at the root, against the rule that top-level commands are
// training nouns, because the daily update notice is a fixed sentence built
// from the binary name — "run `meso update`" — with no way to name a nested
// command. Under `admin` the notice directs the user somewhere that does not
// exist. This test guards the placement in the direction the notice requires;
// it previously guarded the opposite, and moving it back means either dropping
// the notice or shipping one that lies.
func TestUpdateIsAtTheRootWhereTheNoticePointsIt(t *testing.T) {
	root := NewRootCommand()

	update := findCommand(root.Commands(), "update")
	if update == nil {
		t.Fatal("update is not registered at the root, where the update notice points")
	}
	if update.Flags().Lookup("check") == nil {
		t.Error("update should carry --check for reporting without installing")
	}

	// `admin update` was kept hidden for one release so a user following the old
	// path did not hit "unknown command". That release shipped as cli/v0.4.0, and
	// a hidden alias is exactly what let `upgrade` outlive the decision to drop
	// it across nine CLIs, so there is one spelling now.
	admin := findCommand(root.Commands(), "admin")
	if admin == nil {
		t.Fatal("admin command not registered on root")
	}
	if findCommand(admin.Commands(), "update") != nil {
		t.Error("admin update alias is back; update has one spelling, at the root")
	}
}

func findCommand(commands []*cobra.Command, name string) *cobra.Command {
	for _, cmd := range commands {
		if cmd.Name() == name {
			return cmd
		}
	}
	return nil
}

// The queue only stays useful if closed feedback leaves it, which is what the empty
// status means here — so an unfiltered list has to be asked for by name.
func TestFeedbackStatusFilter(t *testing.T) {
	for status, want := range map[string]string{"open": "open", "done": "done", "all": ""} {
		got, err := feedbackStatusFilter(status)
		if err != nil || got != want {
			t.Errorf("feedbackStatusFilter(%q) = %q, %v; want %q", status, got, err, want)
		}
	}
	if _, err := feedbackStatusFilter("closed"); !errors.Is(err, goclikit.ErrUsage) {
		t.Errorf("feedbackStatusFilter(\"closed\") = %v, want a usage error", err)
	}
}

func TestFeedbackListStatusFlagDefaultsToOpen(t *testing.T) {
	admin := findCommand(NewRootCommand().Commands(), "admin")
	feedback := findCommand(admin.Commands(), "feedback")
	list := findCommand(feedback.Commands(), "list")

	if got := list.Flags().Lookup("status").DefValue; got != "open" {
		t.Errorf("--status default = %q, want %q", got, "open")
	}
}
