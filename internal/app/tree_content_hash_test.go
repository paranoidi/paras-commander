package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/paranoidi/fileindex/db"
	"github.com/paranoidi/paras-commander/internal/panel"
	"github.com/paranoidi/paras-commander/internal/ui"
)

// A tree child row of a panel browsing with fileindex loads through the overlay, so it carries
// the indexed file's content hash.
func TestTreeChildRowCarriesContentHash(t *testing.T) {
	a, screen, dir, _ := fileIndexApp(t)
	orchard := filepath.Join(dir, "orchard")
	if err := os.Mkdir(orchard, 0o755); err != nil {
		t.Fatal(err)
	}
	twin := filepath.Join(orchard, "violin.txt")
	if err := os.WriteFile(twin, []byte("willow"), 0o644); err != nil {
		t.Fatal(err)
	}
	st, err := os.Stat(twin)
	if err != nil {
		t.Fatal(err)
	}
	d, err := a.fileIndex.DB()
	if err != nil {
		t.Fatal(err)
	}
	sum := strings.Repeat("c", 32)
	if _, err := d.CommitScanBatch([]db.ScannedFile{{Dir: orchard, Name: "violin.txt", Size: st.Size(), Mtime: st.ModTime(), MD5: sum, SHA256: sum + sum}}); err != nil {
		t.Fatal(err)
	}

	p := a.panelByID(ui.PrimaryPanel)
	p.WithIndex = true
	sched := p.ScheduleAsyncLoad
	p.ScheduleAsyncLoad = nil
	if err := p.Load(dir); err != nil {
		t.Fatal(err)
	}
	p.ScheduleAsyncLoad = sched
	rows := a.panelViewportRows(ui.PrimaryPanel)
	if !p.SetListLayout(panel.ListLayoutTree, rows) {
		t.Fatal("tree layout refused")
	}
	if err := p.ExpandAllTreeShallow(rows); err != nil {
		t.Fatal(err)
	}
	hash := func() string {
		for i := range p.VisibleEntryCount() {
			if e, _, ok := p.VisibleEntry(i); ok && e.Name == "violin.txt" {
				return e.ContentHash
			}
		}
		return ""
	}
	drainInterruptEventsUntil(t, a, screen, 5*time.Second, func() bool { return hash() != "" })
	if got := hash(); got != sum+sum {
		t.Fatalf("child row ContentHash = %q, want %q", got, sum+sum)
	}
	if got := p.ContentHashCounts()[sum+sum]; got != 1 {
		t.Fatalf("ContentHashCounts = %d, want 1 for the expanded child", got)
	}
}
