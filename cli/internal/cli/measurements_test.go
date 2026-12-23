package cli

import (
	"testing"

	"github.com/datapointchris/meso/cli/internal/api"
)

func TestFormatValue(t *testing.T) {
	cases := map[float64]string{185: "185", 202.5: "202.5", 0: "0", -150: "-150"}
	for in, want := range cases {
		if got := formatValue(in); got != want {
			t.Errorf("formatValue(%v) = %q, want %q", in, got, want)
		}
	}
}

func TestSparkline(t *testing.T) {
	// A rising then falling series uses the low and high glyphs at the extremes.
	spark := sparkline([]api.TrendPoint{{Value: 1}, {Value: 5}, {Value: 3}, {Value: 8}})
	runes := []rune(spark)
	if len(runes) != 4 {
		t.Fatalf("sparkline length = %d (%q)", len(runes), spark)
	}
	if runes[0] != '▁' || runes[3] != '█' {
		t.Errorf("sparkline extremes = %q", spark)
	}
	// A flat or single-point series has no shape.
	if sparkline([]api.TrendPoint{{Value: 5}, {Value: 5}}) != "" {
		t.Error("flat series should render no sparkline")
	}
	if sparkline([]api.TrendPoint{{Value: 5}}) != "" {
		t.Error("single point should render no sparkline")
	}
}
