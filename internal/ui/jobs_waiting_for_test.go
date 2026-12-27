package ui

import (
	"slices"
	"testing"
	"time"
)

func TestDetailLinesShowWhatAJobWaitsFor(t *testing.T) {
	t.Parallel()
	j := JobEntry{ID: "delete", Type: "delete", Status: "queued", Sources: []string{"/meadow"}, WaitingFor: "paused copy of meadow"}
	if lines := detailStaticLines(j, time.Now(), 80, "", false); !slices.Contains(lines, "Waiting for: paused copy of meadow") {
		t.Fatalf("lines = %q, want a waiting line", lines)
	}
}
