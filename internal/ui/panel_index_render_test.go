package ui

import (
	"testing"
	"unicode/utf8"

	"github.com/paranoidi/paras-commander/internal/jobs"
	"github.com/paranoidi/paras-commander/internal/localfs"
	"github.com/paranoidi/paras-commander/internal/panel"
	"github.com/paranoidi/paras-commander/internal/panelcarousel"
	"github.com/paranoidi/paras-commander/internal/pathloc"
	"github.com/paranoidi/paras-commander/internal/tcelltest"
	"github.com/paranoidi/paras-commander/internal/theme"

	"github.com/paranoidi/paras-commander/internal/tcellshim"
)

func TestPanelIndexStripPaintsStateIcons(t *testing.T) {
	t.Parallel()
	const width, height = 60, 12
	screen := tcelltest.NewScreen(t, width, height)

	styles := theme.Default()
	styles.UseNerdfontIcons = true
	root := "/vol"
	states := []string{"indexed", "changed", "new", "missing", "excluded", "tagged", "differs", "scanning"}
	var entries []localfs.Entry
	for i, st := range states {
		name := string(rune('a'+i)) + "willow.txt"
		entries = append(entries, localfs.Entry{Name: name, Path: root + "/" + name, Type: localfs.EntryFile, IndexStatus: st})
	}
	entries = append(entries, localfs.Entry{Name: "zplain.txt", Path: root + "/zplain.txt", Type: localfs.EntryFile})
	state := panel.State{Path: pathloc.MustParse(root), WithIndex: true, Entries: entries, Cursor: len(entries) - 1}
	// a task job (scan) works on the "scanning" row: the icon follows the job, not the status
	scanning := root + "/" + string(rune('a'+len(states)-1)) + "willow.txt"
	marks := []JobPathMark{{Type: string(jobs.TypeTask), Status: string(jobs.StatusRunning), Sources: []string{scanning}}}
	rect := Rect{X: 0, Y: 0, Width: width, Height: height}
	drawPanel(screen, rect, state,
		PanelStyleConfig{Styles: styles},
		PanelContext{PanelID: PrimaryPanel, FileListActive: true, ActivePanel: PrimaryPanel, SyncDriverPanelID: -1, QuickViewDriverPanelID: -1},
		PanelDisplayConfig{ScrollbarShowInactive: true, CarouselLayout: panelcarousel.DefaultLayout(), JobMarks: marks})

	// header: the fileindex icon takes the git column's place
	if ch, _, _ := screen.Get(rect.X+1, rect.Y+1); ch != string([]rune(styles.IconFileIndex())[0]) {
		t.Errorf("header cell = %q, want the fileindex icon %q", ch, styles.IconFileIndex())
	}
	for i, st := range states {
		ch, style, _ := screen.Get(rect.X+1, rect.Y+2+i)
		r, _ := utf8.DecodeRuneInString(ch)
		if want := styles.IconFileIndexState(st); r != want {
			t.Errorf("%s row icon = %q, want %q", st, r, want)
		}
		wantFG, _, _ := tcellshim.StyleParts(styles.PanelFileIndexStyle(st))
		if gotFG, _, _ := tcellshim.StyleParts(style); gotFG != wantFG {
			t.Errorf("%s row icon fg = %v, want %v", st, gotFG, wantFG)
		}
	}
	if ch, _, _ := screen.Get(rect.X+1, rect.Y+2+len(states)); ch != " " {
		t.Errorf("row without an index state shows %q, want a blank cell", ch)
	}
}

func TestIndexRowStateScanningOverridesOnlyIndexedRows(t *testing.T) {
	t.Parallel()
	marks := []JobPathMark{{Type: string(jobs.TypeTask), Status: string(jobs.StatusRunning), Sources: []string{"/vol/thistle"}}}
	if got := indexRowState(localfs.Entry{Path: "/vol/thistle/bramble.txt", IndexStatus: "indexed"}, marks, true); got != "scanning" {
		t.Fatalf("row under a running scan = %q, want scanning", got)
	}
	if got := indexRowState(localfs.Entry{Path: "/vol/thistle/bramble.txt"}, marks, false); got != "" {
		t.Fatalf("row without index state = %q, want blank", got)
	}
	queued := []JobPathMark{{Type: string(jobs.TypeTask), Status: string(jobs.StatusQueued), Sources: []string{"/vol/thistle"}}}
	if got := indexRowState(localfs.Entry{Path: "/vol/thistle/bramble.txt", IndexStatus: "new"}, queued, false); got != "new" {
		t.Fatalf("row under a queued scan = %q, want its own state", got)
	}
}

func TestIndexStateIconsFallBackToASCII(t *testing.T) {
	t.Parallel()
	th := theme.Default()
	th.UseNerdfontIcons = false
	for _, st := range []string{"indexed", "changed", "new", "missing", "excluded", "scanning", "checking", "differs", "tagged"} {
		if r := th.IconFileIndexState(st); r == 0 || r > 0x7f {
			t.Errorf("%s without Nerd Font icons = %q, want an ASCII letter", st, r)
		}
	}
}

func TestIndexRowStateCheckingWaitsOnTheDriftPass(t *testing.T) {
	t.Parallel()
	dir := localfs.Entry{Path: "/vol/thistle", Type: localfs.EntryDirectory, IndexStatus: localfs.IndexStatusIndexed}
	if got := indexRowState(dir, nil, true); got != localfs.IndexStatusChecking {
		t.Fatalf("directory awaiting its pass = %q, want checking", got)
	}
	if got := indexRowState(dir, nil, false); got != localfs.IndexStatusIndexed {
		t.Fatalf("directory after its pass = %q, want indexed", got)
	}
	marks := []JobPathMark{{Type: string(jobs.TypeTask), Status: string(jobs.StatusRunning), Sources: []string{"/vol/thistle"}}}
	if got := indexRowState(dir, marks, true); got != localfs.IndexStatusScanning {
		t.Fatalf("directory under a running scan = %q, want scanning", got)
	}
}

func TestIndexCheckingStateUsesTheLoadingStyleAndSearchGlyph(t *testing.T) {
	t.Parallel()
	th := theme.Default()
	th.UseNerdfontIcons = true
	if got := th.PanelFileIndexStyle(localfs.IndexStatusChecking); got != th.StatusScanning {
		t.Errorf("checking style = %v, want status.scanning %v", got, th.StatusScanning)
	}
	if got := th.IconFileIndexState(localfs.IndexStatusChecking); got != '\U000F0866' {
		t.Errorf("checking icon = %U, want U+F0866", got)
	}
}

// Once a scan's walk of a source is done, a row stays scanning while it waits for a hash (an
// unhashed file, a directory with one below it) or for its re-list (new, changed); a settled row
// shows its own state, and so does any row under another job type or a finished job.
func TestIndexRowStateScanningUntilHashed(t *testing.T) {
	t.Parallel()
	marks := func(typ jobs.Type, status jobs.Status) []JobPathMark {
		return []JobPathMark{withIndex(JobPathMark{
			ID: "harbor", Type: string(typ), Status: string(status),
			Sources:      []string{"/vol/thistle", "/vol/bramble"},
			SourcePhases: []jobs.SourcePhase{jobs.SourceFinished, jobs.SourceStarted}, ActiveSource: 1,
		})}
	}
	task := marks(jobs.TypeTask, jobs.StatusRunning)
	file := func(status string, unhashed bool) localfs.Entry {
		return localfs.Entry{Path: "/vol/thistle/lantern/pebble.txt", IndexStatus: status, Unhashed: unhashed}
	}
	for _, c := range []struct {
		name  string
		entry localfs.Entry
		marks []JobPathMark
		want  string
	}{
		{"unhashed file", file(localfs.IndexStatusUnhashed, true), task, localfs.IndexStatusScanning},
		{"sampled file", file(localfs.IndexStatusSampled, true), task, localfs.IndexStatusScanning},
		{"unhashed directory", localfs.Entry{Path: "/vol/thistle/lantern", Type: localfs.EntryDirectory, IndexStatus: localfs.IndexStatusIndexed, Unhashed: true}, task, localfs.IndexStatusScanning},
		{"new row", file(localfs.IndexStatusNew, false), task, localfs.IndexStatusScanning},
		{"changed row", file(localfs.IndexStatusChanged, false), task, localfs.IndexStatusScanning},
		{"hashed file", file(localfs.IndexStatusIndexed, false), task, localfs.IndexStatusIndexed},
		{"excluded row", file(localfs.IndexStatusExcluded, false), task, localfs.IndexStatusExcluded},
		{"ghost row", file(localfs.IndexStatusMissing, false), task, localfs.IndexStatusMissing},
		{"no state", file("", true), task, ""},
		{"copy job", file(localfs.IndexStatusUnhashed, true), marks(jobs.TypeCopy, jobs.StatusRunning), localfs.IndexStatusUnhashed},
		{"finished job", file(localfs.IndexStatusUnhashed, true), marks(jobs.TypeTask, jobs.StatusCompleted), localfs.IndexStatusUnhashed},
		{"no job", file(localfs.IndexStatusUnhashed, true), nil, localfs.IndexStatusUnhashed},
	} {
		if got := indexRowState(c.entry, c.marks, false); got != c.want {
			t.Errorf("%s = %q, want %q", c.name, got, c.want)
		}
	}
}
