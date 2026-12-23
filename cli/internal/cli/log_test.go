package cli

import (
	"strings"
	"testing"
)

func TestLogPreview(t *testing.T) {
	if got := preview("first line\nsecond line"); got != "first line" {
		t.Errorf("preview multi-line = %q", got)
	}
	if got := preview("   "); got != "—" {
		t.Errorf("preview blank = %q", got)
	}
	long := strings.Repeat("a", 80)
	got := preview(long)
	if r := []rune(got); len(r) != 60 || r[59] != '…' {
		t.Errorf("preview long = %q (len %d)", got, len([]rune(got)))
	}
}
