package compare

import (
	"context"
	"testing"
	"time"
)

func runCompare(t *testing.T, primaryDir, secondaryDir string) Snapshot {
	t.Helper()
	sess := Start(context.Background(), mustFilePath(t, primaryDir), mustFilePath(t, secondaryDir), Options{HashWorkers: 2})
	defer sess.Close()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if snap := sess.Snapshot(); snap.Phase == PhaseDone {
			return snap
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("compare did not finish")
	return Snapshot{}
}

// A file copied within one side has its content on the other side, so it is never "only" there.
func TestCompareCopiesWithinOneSideAreNotOneSided(t *testing.T) {
	left, right := t.TempDir(), t.TempDir()
	writeFile(t, left, "lantern.txt", "meadow harvest")
	writeFile(t, left, "backup/lantern.txt", "meadow harvest")
	writeFile(t, left, "orchard.txt", "violet canyon")
	writeFile(t, left, "orchard-copy.txt", "violet canyon")
	writeFile(t, right, "lantern.txt", "meadow harvest")
	writeFile(t, right, "attic/orchard.txt", "violet canyon")
	writeFile(t, right, "pepper.txt", "silver ember")
	writeFile(t, right, "spare/pepper.txt", "silver ember")
	writeFile(t, left, "pepper.txt", "silver ember")

	snap := runCompare(t, left, right)
	for _, r := range snap.Rows {
		if r.Kind == KindPrimaryOnly || r.Kind == KindSecondaryOnly {
			t.Errorf("row %+v reported one-sided, its content exists on both sides", r)
		}
	}
	if len(snap.Rows) != 6 {
		t.Fatalf("rows = %+v, want 6 (one per extra copy)", snap.Rows)
	}
}
