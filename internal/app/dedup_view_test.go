package app

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/gdamore/tcell/v3"
	dedupctrl "github.com/paranoidi/paras-commander/internal/apphandler/dedup"
	comparepkg "github.com/paranoidi/paras-commander/internal/compare"
	"github.com/paranoidi/paras-commander/internal/keymap"
	"github.com/paranoidi/paras-commander/internal/panel"
	"github.com/paranoidi/paras-commander/internal/pathloc"
	"github.com/paranoidi/paras-commander/internal/ui"
	"github.com/paranoidi/paras-commander/internal/ui/dialog"
	"github.com/paranoidi/paras-commander/internal/ui/dialog/dlg"
	"github.com/paranoidi/paras-commander/internal/ui/menu"
)

func waitDedupDone(t *testing.T, app *App) comparepkg.DedupSnapshot {
	t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		app.pollDedupUpdates(dedupctrl.WakePayload{})
		snap := app.model.DedupSnapshot
		if snap.Phase == comparepkg.DedupDone || snap.Phase == comparepkg.DedupError {
			return snap
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("dedup scan did not finish")
	return comparepkg.DedupSnapshot{}
}

// waitDedupShown polls until the kept-results verify pass finishes and the view is shown.
func waitDedupShown(t *testing.T, app *App) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) && (app.model.ViewMode != ui.ViewDedup || app.model.DedupView.RecheckTotal > 0) {
		app.pollDedupUpdates(dedupctrl.WakePayload{})
		time.Sleep(5 * time.Millisecond)
	}
}

func TestDedupViewFindsDuplicates(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("dup"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "sub", "b.txt"), []byte("dup"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "unique.txt"), []byte("only-me"), 0o644); err != nil {
		t.Fatal(err)
	}

	screen := newScreen(t, 80, 24)
	app := newApp(t, screen, dir)
	app.openFindDuplicates()
	if !app.model.DedupProgressDialog.Open {
		t.Fatal("DedupProgressDialog should be open after starting scan")
	}
	if app.model.ViewMode != ui.ViewBrowser {
		t.Fatalf("ViewMode = %v, want ViewBrowser during scan", app.model.ViewMode)
	}

	snap := waitDedupDone(t, app)
	if app.model.ViewMode != ui.ViewDedup {
		t.Fatalf("ViewMode = %v, want ViewDedup after scan", app.model.ViewMode)
	}
	if snap.Phase != comparepkg.DedupDone {
		t.Fatalf("phase = %v (%s)", snap.Phase, snap.Err)
	}
	if len(snap.Groups) != 1 {
		t.Fatalf("groups = %d, want 1", len(snap.Groups))
	}
	if len(app.model.DedupList) != 2 {
		t.Fatalf("DedupList = %d, want 2 (sub dir collapsed + a.txt)", len(app.model.DedupList))
	}

	app.render() // exercise drawDedupView; must not panic

	// Esc closes back to the browser.
	app.handleDedupViewKey(tcell.NewEventKey(tcell.KeyEsc, "", tcell.ModNone))
	if app.model.ViewMode != ui.ViewBrowser {
		t.Fatalf("after esc ViewMode = %v, want ViewBrowser", app.model.ViewMode)
	}
}

func TestDedupViewTrimsSingleChainDisplayRoot(t *testing.T) {
	dir := t.TempDir()
	nested := filepath.Join(dir, "alpha", "bravo", "charlie")
	if err := os.MkdirAll(nested, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(nested, "copper.txt"), []byte("dup"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(nested, "willow.txt"), []byte("dup"), 0o644); err != nil {
		t.Fatal(err)
	}

	screen := newScreen(t, 80, 24)
	app := newApp(t, screen, dir)
	app.openFindDuplicates()
	snap := waitDedupDone(t, app)

	wantDisplay := filepath.Join(dir, "alpha", "bravo", "charlie")
	if got := snap.EffectiveDisplayRoot().String(); got != wantDisplay {
		t.Fatalf("EffectiveDisplayRoot = %q, want %q", got, wantDisplay)
	}
	if snap.Root.String() != dir {
		t.Fatalf("scan Root = %q, want %q", snap.Root, dir)
	}
	if app.model.Message != "Duplicates view re-rooted" {
		t.Fatalf("message = %q, want display-root trim toast", app.model.Message)
	}
	if len(app.model.DedupList) != 2 {
		t.Fatalf("DedupList = %d, want 2 files at trimmed root", len(app.model.DedupList))
	}
	for _, row := range app.model.DedupList {
		if row.Value.Kind != ui.DedupRowFile {
			t.Fatalf("row kind = %v, want file (no empty alpha/bravo chain)", row.Value.Kind)
		}
		if row.Depth != 0 {
			t.Fatalf("row depth = %d, want 0 under trimmed display root", row.Depth)
		}
	}
}

func TestDedupViewTrimsToBranchParentDisplayRoot(t *testing.T) {
	dir := t.TempDir()
	for _, rel := range []string{
		filepath.Join("test-cases", "diff-a", "copper.txt"),
		filepath.Join("test-cases", "diff-b", "willow.txt"),
	} {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, rel)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, rel), []byte("dup"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	screen := newScreen(t, 80, 24)
	app := newApp(t, screen, dir)
	app.openFindDuplicates()
	snap := waitDedupDone(t, app)

	wantDisplay := filepath.Join(dir, "test-cases")
	if got := snap.EffectiveDisplayRoot().String(); got != wantDisplay {
		t.Fatalf("EffectiveDisplayRoot = %q, want %q", got, wantDisplay)
	}
	if app.model.Message != "Duplicates view re-rooted" {
		t.Fatalf("message = %q, want display-root trim toast", app.model.Message)
	}
	if app.model.MessageUrgency != ui.MessageUrgencyInfo {
		t.Fatalf("MessageUrgency = %v, want info", app.model.MessageUrgency)
	}
	if len(app.model.DedupList) != 2 {
		t.Fatalf("DedupList = %d, want diff-a + diff-b at trimmed root", len(app.model.DedupList))
	}
	names := map[string]bool{}
	for _, row := range app.model.DedupList {
		if row.Value.Kind != ui.DedupRowDir || row.Depth != 0 {
			t.Fatalf("row = %+v, want depth-0 dir", row)
		}
		names[row.Value.Display] = true
	}
	if !names["diff-a"] || !names["diff-b"] {
		t.Fatalf("top-level dirs = %v, want diff-a and diff-b", names)
	}
}

func TestDedupViewSkipsSymlinks(t *testing.T) {
	rootDir := t.TempDir()
	scan := filepath.Join(rootDir, "scan")
	hidden := filepath.Join(rootDir, "hidden", "other")
	if err := os.MkdirAll(scan, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(hidden, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(scan, "real1.txt"), []byte("dup"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(scan, "real2.txt"), []byte("dup"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(hidden, "hidden.txt"), []byte("dup"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("real1.txt", filepath.Join(scan, "link1")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join("..", "hidden", "other"), filepath.Join(scan, "other-link")); err != nil {
		t.Fatal(err)
	}

	screen := newScreen(t, 80, 24)
	app := newApp(t, screen, scan)
	app.openFindDuplicates()
	snap := waitDedupDone(t, app)

	if len(snap.Groups) != 1 {
		t.Fatalf("groups = %d, want 1", len(snap.Groups))
	}
	for _, f := range snap.Groups[0].Files {
		if f.Rel != "real1.txt" && f.Rel != "real2.txt" {
			t.Fatalf("unexpected duplicate member %q", f.Rel)
		}
	}
}

func TestDedupViewPlainLeftCollapseDoesNotCloseView(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "meadow"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, rel := range []string{"lantern.txt", filepath.Join("meadow", "lantern.txt")} {
		if err := os.WriteFile(filepath.Join(dir, rel), []byte("dup"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	screen := newScreen(t, 80, 24)
	app := newApp(t, screen, dir)
	app.openFindDuplicates()
	waitDedupDone(t, app)
	if app.model.ViewMode != ui.ViewDedup {
		t.Fatalf("ViewMode = %v, want ViewDedup", app.model.ViewMode)
	}

	app.tryDispatchDedup(keymap.ActionDedupToggleTree)
	if got := len(app.model.DedupList); got != 1 {
		t.Fatalf("groups-mode rows = %d, want 1 (collapsed header)", got)
	}

	app.handleDedupViewKey(tcell.NewEventKey(tcell.KeyRight, "", tcell.ModNone))
	if got := len(app.model.DedupList); got != 2 {
		t.Fatalf("after plain Right expand rows = %d, want 2", got)
	}

	quit, _ := app.handleKey(tcell.NewEventKey(tcell.KeyLeft, "", tcell.ModNone))
	if quit {
		t.Fatal("KeyLeft in dedup view must not quit the application")
	}
	if app.model.ViewMode != ui.ViewDedup {
		t.Fatalf("ViewMode = %v, want ViewDedup after KeyLeft", app.model.ViewMode)
	}
	if got := len(app.model.DedupList); got != 1 {
		t.Fatalf("after plain Left collapse rows = %d, want 1", got)
	}
}

// TestDedupViewViMotionHJKLOnlyWhenModeOn verifies 'j'/'k' move the main-pane selection like
// Down/Up only while vi-motion mode is on, mirroring the browser's own hjkl gating.
func TestDedupViewViMotionHJKLOnlyWhenModeOn(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "meadow"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, rel := range []string{"lantern.txt", filepath.Join("meadow", "lantern.txt")} {
		if err := os.WriteFile(filepath.Join(dir, rel), []byte("dup"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	screen := newScreen(t, 80, 24)
	app := newApp(t, screen, dir)
	app.openFindDuplicates()
	waitDedupDone(t, app)

	before := app.model.DedupView.Main.Selected
	app.handleDedupViewKey(tcell.NewEventKey(tcell.KeyRune, "j", tcell.ModNone))
	if app.model.DedupView.Main.Selected != before {
		t.Fatalf("vi-motion off: 'j' moved selection from %d to %d", before, app.model.DedupView.Main.Selected)
	}

	if !app.dedupCtrl.FocusedFilter().UIActive() {
		t.Fatal("vi-motion off: unbound 'j' should open type-to-jump")
	}
	app.dedupCtrl.CancelFilter()
	app.model.ViMotionMode = true
	app.handleDedupViewKey(tcell.NewEventKey(tcell.KeyRune, "j", tcell.ModNone))
	if app.model.DedupView.Main.Selected != before+1 {
		t.Fatalf("vi-motion on: 'j' selection = %d, want %d", app.model.DedupView.Main.Selected, before+1)
	}
	app.handleDedupViewKey(tcell.NewEventKey(tcell.KeyRune, "k", tcell.ModNone))
	if app.model.DedupView.Main.Selected != before {
		t.Fatalf("vi-motion on: 'k' selection = %d, want %d", app.model.DedupView.Main.Selected, before)
	}
}

// TestDedupViewViMotionLeaderLetterOnlyWhenModeOn verifies a bound leader-menu letter (here
// 'x', dedup.close) fires its action directly only while vi-motion mode is on.
func TestDedupViewViMotionLeaderLetterOnlyWhenModeOn(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("dup"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "b.txt"), []byte("dup"), 0o644); err != nil {
		t.Fatal(err)
	}
	screen := newScreen(t, 80, 24)
	app := newApp(t, screen, dir)
	app.openFindDuplicates()
	waitDedupDone(t, app)

	app.handleDedupViewKey(tcell.NewEventKey(tcell.KeyRune, "x", tcell.ModNone))
	if app.model.ViewMode != ui.ViewDedup {
		t.Fatal("vi-motion off: 'x' must not close the dedup view")
	}

	app.dedupCtrl.CancelFilter() // the plain 'x' opened type-to-jump
	app.model.ViMotionMode = true
	app.handleDedupViewKey(tcell.NewEventKey(tcell.KeyRune, "x", tcell.ModNone))
	if app.model.ViewMode != ui.ViewBrowser {
		t.Fatalf("vi-motion on: 'x' should dispatch dedup.close directly, ViewMode = %v", app.model.ViewMode)
	}
}

// dedupPrevDir/dedupNextDir dispatch ActionDedupPrevDir/NextDir directly. Neither action has a
// dedicated chord (see DefaultDedupOverlayKeys) — they're reachable via the `:` menu, F9 menu,
// or direct leader letters ('p'/'N') when vi-motion mode is on.
func dedupPrevDir(app *App) { app.tryDispatchDedup(keymap.ActionDedupPrevDir) }
func dedupNextDir(app *App) { app.tryDispatchDedup(keymap.ActionDedupNextDir) }

func TestDedupViewJumpsBetweenVisibleDirs(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "meadow"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "orchard"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, rel := range []string{
		"lantern.txt",
		filepath.Join("meadow", "lantern.txt"),
		filepath.Join("meadow", "beacon.txt"),
		filepath.Join("orchard", "lantern.txt"),
	} {
		if err := os.WriteFile(filepath.Join(dir, rel), []byte("dup"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	screen := newScreen(t, 80, 24)
	app := newApp(t, screen, dir)
	app.openFindDuplicates()
	waitDedupDone(t, app)

	mainSelDir := func(wantRel string) {
		t.Helper()
		row := app.model.DedupList[app.model.DedupView.Main.Selected]
		if row.Value.Kind != ui.DedupRowDir || row.Value.DirRel != wantRel {
			t.Fatalf("main selected = %+v, want dir %q", row.Value, wantRel)
		}
	}
	copiesSelDir := func(wantRel string) {
		t.Helper()
		row := app.model.DedupCopiesList[app.model.DedupView.Copies.Selected]
		if row.Value.Kind != ui.DedupRowDir || row.Value.DirRel != wantRel {
			t.Fatalf("copies selected = %+v, want dir %q", row.Value, wantRel)
		}
	}

	// Main pane: meadow (dir), orchard (dir), lantern.txt (file).
	mainSelDir("meadow")
	before := app.model.DedupView.Main.Selected
	dedupPrevDir(app)
	if app.model.DedupView.Main.Selected != before {
		t.Fatalf("PrevDir on first dir moved cursor from %d to %d", before, app.model.DedupView.Main.Selected)
	}

	dedupNextDir(app)
	mainSelDir("orchard")

	before = app.model.DedupView.Main.Selected
	dedupNextDir(app)
	if app.model.DedupView.Main.Selected != before {
		t.Fatal("NextDir on last dir should stay (next row is a file)")
	}

	app.handleDedupViewKey(tcell.NewEventKey(tcell.KeyDown, "", tcell.ModNone)) // file row
	if app.model.DedupList[app.model.DedupView.Main.Selected].Value.Kind != ui.DedupRowFile {
		t.Fatal("expected file row after Down from orchard")
	}
	dedupPrevDir(app)
	mainSelDir("orchard")

	app.handleDedupViewKey(tcell.NewEventKey(tcell.KeyEnd, "", tcell.ModNone))
	before = app.model.DedupView.Main.Selected
	dedupNextDir(app)
	if app.model.DedupView.Main.Selected != before {
		t.Fatal("NextDir on last row should stay when no next dir exists")
	}

	// Copies pane: cursor is on root file; Tab focuses copies dirs.
	app.handleDedupViewKey(tcell.NewEventKey(tcell.KeyTab, "", tcell.ModNone))
	if !app.model.DedupView.FocusCopies {
		t.Fatal("Tab did not focus copies pane")
	}
	copiesSelDir("meadow")

	dedupNextDir(app)
	copiesSelDir("orchard")

	before = app.model.DedupView.Copies.Selected
	dedupNextDir(app)
	if app.model.DedupView.Copies.Selected != before {
		t.Fatal("NextDir on last copies dir should stay")
	}

	dedupPrevDir(app)
	copiesSelDir("meadow")

	before = app.model.DedupView.Copies.Selected
	dedupPrevDir(app)
	if app.model.DedupView.Copies.Selected != before {
		t.Fatal("PrevDir on first copies dir should stay")
	}
}

func TestDedupViewCopiesPaneTabFocusAndMark(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "meadow"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, rel := range []string{"lantern.txt", filepath.Join("meadow", "lantern.txt"), filepath.Join("meadow", "beacon.txt")} {
		if err := os.WriteFile(filepath.Join(dir, rel), []byte("dup"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	screen := newScreen(t, 80, 24)
	app := newApp(t, screen, dir)
	app.openFindDuplicates()
	waitDedupDone(t, app)

	// Dirs mode starts collapsed; Down from the first directory row selects the root file.
	app.handleDedupViewKey(tcell.NewEventKey(tcell.KeyDown, "", tcell.ModNone))

	// Cursor on a duplicate file: copies pane lists the two OTHER copies.
	if got := len(app.model.DedupCopiesList); got == 0 {
		t.Fatal("copies pane empty for selected file")
	}
	var copyFiles []string
	selAbs := app.model.DedupList[app.model.DedupView.Main.Selected].Value.AbsKey
	for _, r := range app.model.DedupCopiesList {
		if r.Value.Kind == ui.DedupRowFile {
			copyFiles = append(copyFiles, r.Value.AbsKey)
			if r.Value.AbsKey == selAbs {
				t.Fatal("copies pane contains the selected file itself")
			}
		}
	}
	if len(copyFiles) != 2 {
		t.Fatalf("copies pane files = %v, want 2 other copies", copyFiles)
	}

	// Tab focuses the copies pane; Down moves its cursor, not the main one.
	app.handleDedupViewKey(tcell.NewEventKey(tcell.KeyTab, "", tcell.ModNone))
	if !app.model.DedupView.FocusCopies {
		t.Fatal("Tab did not focus the copies pane")
	}
	mainSel := app.model.DedupView.Main.Selected
	app.handleDedupViewKey(tcell.NewEventKey(tcell.KeyDown, "", tcell.ModNone))
	if app.model.DedupView.Main.Selected != mainSel {
		t.Fatal("Down in copies pane moved the main cursor")
	}

	// Space marks the focused copy.
	app.handleDedupViewKey(tcell.NewEventKey(tcell.KeyInsert, "", tcell.ModNone))
	if app.model.DedupView.MarkedCount != 1 {
		t.Fatalf("MarkedCount = %d, want 1 after marking in copies pane", app.model.DedupView.MarkedCount)
	}

	// Tab passes through the browse panel (Dirs view) back to the main pane.
	app.handleDedupViewKey(tcell.NewEventKey(tcell.KeyTab, "", tcell.ModNone))
	app.handleDedupViewKey(tcell.NewEventKey(tcell.KeyTab, "", tcell.ModNone))
	if app.model.DedupView.FocusCopies {
		t.Fatal("second Tab did not return focus to the main pane")
	}

	app.render() // twin panes must render without panicking
}

func TestDedupViewCopiesPaneFolderSelectToggle(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "meadow"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "orchard"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, rel := range []string{
		"lantern.txt",
		filepath.Join("meadow", "lantern.txt"),
		filepath.Join("meadow", "beacon.txt"),
		filepath.Join("orchard", "lantern.txt"),
	} {
		if err := os.WriteFile(filepath.Join(dir, rel), []byte("dup"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	screen := newScreen(t, 80, 24)
	app := newApp(t, screen, dir)
	app.openFindDuplicates()
	waitDedupDone(t, app)

	// Select root lantern.txt (dirs mode: meadow, orchard, then root file).
	app.handleDedupViewKey(tcell.NewEventKey(tcell.KeyEnd, "", tcell.ModNone))
	app.handleDedupViewKey(tcell.NewEventKey(tcell.KeyTab, "", tcell.ModNone))
	if !app.model.DedupView.FocusCopies {
		t.Fatal("Tab did not focus copies pane")
	}

	copies := app.model.DedupCopiesList
	if len(copies) < 2 {
		t.Fatalf("copies list = %d rows, want at least meadow + orchard dirs", len(copies))
	}
	if copies[0].Value.Kind != ui.DedupRowDir || copies[0].Value.DirRel != "meadow" {
		t.Fatalf("first copy row = %+v, want meadow dir", copies[0].Value)
	}
	if app.model.DedupView.Copies.Selected != 0 {
		t.Fatalf("copies cursor = %d, want 0 on meadow", app.model.DedupView.Copies.Selected)
	}

	meadowLantern := filepath.Join(dir, "meadow", "lantern.txt")
	meadowBeacon := filepath.Join(dir, "meadow", "beacon.txt")
	orchardLantern := filepath.Join(dir, "orchard", "lantern.txt")

	// Insert on meadow: mark all files under meadow, advance to orchard.
	app.handleDedupViewKey(tcell.NewEventKey(tcell.KeyInsert, "", tcell.ModNone))
	if app.model.DedupView.MarkedCount != 2 {
		t.Fatalf("MarkedCount = %d, want 2 after meadow folder mark", app.model.DedupView.MarkedCount)
	}
	if !app.model.DedupView.Marked[meadowLantern] || !app.model.DedupView.Marked[meadowBeacon] {
		t.Fatalf("meadow files not marked: %v", app.model.DedupView.Marked)
	}
	if app.model.DedupView.Marked[orchardLantern] {
		t.Fatal("orchard file should not be marked yet")
	}
	sel := app.model.DedupView.Copies.Selected
	if sel < 0 || sel >= len(copies) || copies[sel].Value.DirRel != "orchard" {
		t.Fatalf("cursor on %q after meadow mark, want orchard dir", copies[sel].Value.DirRel)
	}

	// Move back to meadow and Insert again: clear meadow marks.
	for i, r := range app.model.DedupCopiesList {
		if r.Value.Kind == ui.DedupRowDir && r.Value.DirRel == "meadow" {
			app.model.DedupView.Copies.Selected = i
			break
		}
	}
	app.handleDedupViewKey(tcell.NewEventKey(tcell.KeyInsert, "", tcell.ModNone))
	if app.model.DedupView.MarkedCount != 0 {
		t.Fatalf("MarkedCount = %d, want 0 after meadow folder clear", app.model.DedupView.MarkedCount)
	}

	// Partial mark under meadow, then folder Insert clears all under meadow.
	app.dedupCtrl.ExpandAll()
	app.handleDedupViewKey(tcell.NewEventKey(tcell.KeyUp, "", tcell.ModNone)) // meadow dir
	for i, r := range app.model.DedupCopiesList {
		if r.Value.Kind == ui.DedupRowFile && r.Value.File.Rel == "meadow/beacon.txt" {
			app.model.DedupView.Copies.Selected = i
			break
		}
	}
	app.handleDedupViewKey(tcell.NewEventKey(tcell.KeyInsert, "", tcell.ModNone)) // mark beacon only
	if app.model.DedupView.MarkedCount != 1 || !app.model.DedupView.Marked[meadowBeacon] {
		t.Fatalf("partial mark failed: count=%d marked=%v", app.model.DedupView.MarkedCount, app.model.DedupView.Marked)
	}
	for i, r := range app.model.DedupCopiesList {
		if r.Value.Kind == ui.DedupRowDir && r.Value.DirRel == "meadow" {
			app.model.DedupView.Copies.Selected = i
			break
		}
	}
	app.handleDedupViewKey(tcell.NewEventKey(tcell.KeyInsert, "", tcell.ModNone))
	if app.model.DedupView.MarkedCount != 0 {
		t.Fatalf("folder clear after partial mark: count=%d, want 0", app.model.DedupView.MarkedCount)
	}
	if app.model.DedupView.Marked[meadowBeacon] || app.model.DedupView.Marked[meadowLantern] {
		t.Fatalf("meadow marks remain: %v", app.model.DedupView.Marked)
	}
}

func TestDedupViewMainPaneFolderSelectToggle(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "meadow"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "orchard"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, rel := range []string{
		"lantern.txt",
		filepath.Join("meadow", "lantern.txt"),
		filepath.Join("orchard", "lantern.txt"),
	} {
		if err := os.WriteFile(filepath.Join(dir, rel), []byte("dup"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, rel := range []string{
		filepath.Join("meadow", "beacon.txt"),
		filepath.Join("orchard", "beacon.txt"),
	} {
		if err := os.WriteFile(filepath.Join(dir, rel), []byte("dup2"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	screen := newScreen(t, 80, 24)
	app := newApp(t, screen, dir)
	app.openFindDuplicates()
	waitDedupDone(t, app)

	if app.model.DedupView.FocusCopies {
		t.Fatal("file-tree panel must be focused on open")
	}
	main := app.model.DedupList
	if len(main) < 2 {
		t.Fatalf("main list = %d rows, want at least meadow + orchard dirs", len(main))
	}
	if main[0].Value.Kind != ui.DedupRowDir || main[0].Value.DirRel != "meadow" {
		t.Fatalf("first main row = %+v, want meadow dir", main[0].Value)
	}
	if app.model.DedupView.Main.Selected != 0 {
		t.Fatalf("main cursor = %d, want 0 on meadow", app.model.DedupView.Main.Selected)
	}

	meadowLantern := filepath.Join(dir, "meadow", "lantern.txt")
	meadowBeacon := filepath.Join(dir, "meadow", "beacon.txt")
	orchardLantern := filepath.Join(dir, "orchard", "lantern.txt")
	rootLantern := filepath.Join(dir, "lantern.txt")

	// Insert on meadow in file-tree: mark all files under meadow, advance to orchard.
	app.handleDedupViewKey(tcell.NewEventKey(tcell.KeyInsert, "", tcell.ModNone))
	if app.model.DedupView.MarkedCount != 2 {
		t.Fatalf("MarkedCount = %d, want 2 after meadow folder mark", app.model.DedupView.MarkedCount)
	}
	if !app.model.DedupView.Marked[meadowLantern] || !app.model.DedupView.Marked[meadowBeacon] {
		t.Fatalf("meadow files not marked: %v", app.model.DedupView.Marked)
	}
	if app.model.DedupView.Marked[orchardLantern] || app.model.DedupView.Marked[rootLantern] {
		t.Fatalf("non-meadow files marked: %v", app.model.DedupView.Marked)
	}
	sel := app.model.DedupView.Main.Selected
	if sel < 0 || sel >= len(main) || main[sel].Value.DirRel != "orchard" {
		t.Fatalf("cursor on %q after meadow mark, want orchard dir", main[sel].Value.DirRel)
	}

	// Move back to meadow and Insert again: clear meadow marks.
	for i, r := range app.model.DedupList {
		if r.Value.Kind == ui.DedupRowDir && r.Value.DirRel == "meadow" {
			app.model.DedupView.Main.Selected = i
			break
		}
	}
	app.handleDedupViewKey(tcell.NewEventKey(tcell.KeyInsert, "", tcell.ModNone))
	if app.model.DedupView.MarkedCount != 0 {
		t.Fatalf("MarkedCount = %d, want 0 after meadow folder clear", app.model.DedupView.MarkedCount)
	}

	// Partial mark under meadow, then folder Insert clears all under meadow.
	app.dedupCtrl.ExpandAll()
	app.handleDedupViewKey(tcell.NewEventKey(tcell.KeyUp, "", tcell.ModNone)) // orchard dir
	for i, r := range app.model.DedupList {
		if r.Value.Kind == ui.DedupRowDir && r.Value.DirRel == "meadow" {
			app.model.DedupView.Main.Selected = i
			break
		}
	}
	for i, r := range app.model.DedupList {
		if r.Value.Kind == ui.DedupRowFile && r.Value.File.Rel == "meadow/beacon.txt" {
			app.model.DedupView.Main.Selected = i
			break
		}
	}
	app.handleDedupViewKey(tcell.NewEventKey(tcell.KeyInsert, "", tcell.ModNone)) // mark beacon only
	if app.model.DedupView.MarkedCount != 1 || !app.model.DedupView.Marked[meadowBeacon] {
		t.Fatalf("partial mark failed: count=%d marked=%v", app.model.DedupView.MarkedCount, app.model.DedupView.Marked)
	}
	for i, r := range app.model.DedupList {
		if r.Value.Kind == ui.DedupRowDir && r.Value.DirRel == "meadow" {
			app.model.DedupView.Main.Selected = i
			break
		}
	}
	app.handleDedupViewKey(tcell.NewEventKey(tcell.KeyInsert, "", tcell.ModNone))
	if app.model.DedupView.MarkedCount != 0 {
		t.Fatalf("folder clear after partial mark: count=%d, want 0", app.model.DedupView.MarkedCount)
	}
	if app.model.DedupView.Marked[meadowBeacon] || app.model.DedupView.Marked[meadowLantern] {
		t.Fatalf("meadow marks remain: %v", app.model.DedupView.Marked)
	}

	// C-k keep on meadow/lantern, then folder Insert must not mark kept files.
	for i, r := range app.model.DedupList {
		if r.Value.Kind == ui.DedupRowFile && r.Value.File.Rel == "meadow/lantern.txt" {
			app.model.DedupView.Main.Selected = i
			break
		}
	}
	dedupMarkKeep(app)
	if !app.model.DedupView.Kept[meadowLantern] {
		t.Fatalf("meadow lantern not kept: %v", app.model.DedupView.Kept)
	}
	for i, r := range app.model.DedupList {
		if r.Value.Kind == ui.DedupRowDir && r.Value.DirRel == "meadow" {
			app.model.DedupView.Main.Selected = i
			break
		}
	}
	app.handleDedupViewKey(tcell.NewEventKey(tcell.KeyInsert, "", tcell.ModNone))
	if app.model.DedupView.Marked[meadowLantern] {
		t.Fatal("kept meadow lantern must not be marked for deletion")
	}
	if !app.model.DedupView.Marked[meadowBeacon] {
		t.Fatal("non-kept meadow beacon should be marked after folder Insert")
	}
}

func TestDedupViewCopiesPaneSelectAll(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "meadow"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "orchard"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, rel := range []string{
		"lantern.txt",
		filepath.Join("meadow", "lantern.txt"),
		filepath.Join("meadow", "beacon.txt"),
		filepath.Join("orchard", "lantern.txt"),
	} {
		if err := os.WriteFile(filepath.Join(dir, rel), []byte("dup"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	screen := newScreen(t, 80, 24)
	app := newApp(t, screen, dir)
	app.openFindDuplicates()
	waitDedupDone(t, app)

	// Select root lantern.txt and focus the copies pane.
	app.handleDedupViewKey(tcell.NewEventKey(tcell.KeyEnd, "", tcell.ModNone))
	app.handleDedupViewKey(tcell.NewEventKey(tcell.KeyTab, "", tcell.ModNone))
	if !app.model.DedupView.FocusCopies {
		t.Fatal("Tab did not focus copies pane")
	}

	meadowLantern := filepath.Join(dir, "meadow", "lantern.txt")
	meadowBeacon := filepath.Join(dir, "meadow", "beacon.txt")
	orchardLantern := filepath.Join(dir, "orchard", "lantern.txt")

	star := tcell.NewEventKey(tcell.KeyRune, "*", tcell.ModNone)
	if id, ok := app.keys.Global.Lookup(star); !ok || id != keymap.ActionPanelInvertSelection {
		t.Fatalf("* key = %q %v, want panel.invert-selection", id, ok)
	}

	// * in main pane is a no-op. Dirs view: Copies -> browse panel -> main.
	app.handleDedupViewKey(tcell.NewEventKey(tcell.KeyTab, "", tcell.ModNone))
	app.handleDedupViewKey(tcell.NewEventKey(tcell.KeyTab, "", tcell.ModNone))
	if app.model.DedupView.FocusCopies {
		t.Fatal("Tab did not return focus to main pane")
	}
	app.handleDedupViewKey(star)
	if app.model.DedupView.MarkedCount != 0 {
		t.Fatalf("main pane * marked %d files, want no-op", app.model.DedupView.MarkedCount)
	}

	app.handleDedupViewKey(tcell.NewEventKey(tcell.KeyTab, "", tcell.ModNone))

	// * marks all copy-pane files (three other copies).
	app.handleDedupViewKey(star)
	if app.model.DedupView.MarkedCount != 3 {
		t.Fatalf("MarkedCount = %d, want 3 after select all", app.model.DedupView.MarkedCount)
	}
	for _, p := range []string{meadowLantern, meadowBeacon, orchardLantern} {
		if !app.model.DedupView.Marked[p] {
			t.Fatalf("%q not marked after select all", p)
		}
	}

	// * again clears all copy-pane marks.
	app.handleDedupViewKey(star)
	if app.model.DedupView.MarkedCount != 0 {
		t.Fatalf("MarkedCount = %d, want 0 after second *", app.model.DedupView.MarkedCount)
	}

	// Partial mark, then * selects the rest.
	app.model.DedupView.Marked[meadowBeacon] = true
	app.model.DedupView.MarkedCount = 1
	app.model.DedupView.MarkedReclaimBytes = int64(len("dup"))
	app.handleDedupViewKey(star)
	if app.model.DedupView.MarkedCount != 3 {
		t.Fatalf("MarkedCount = %d, want 3 after select all from partial", app.model.DedupView.MarkedCount)
	}

	// Collapsed copies pane still includes hidden files.
	app.dedupCtrl.CollapseAll()
	app.handleDedupViewKey(star) // clear all
	app.handleDedupViewKey(star) // select all
	if app.model.DedupView.MarkedCount != 3 {
		t.Fatalf("collapsed select all: MarkedCount = %d, want 3", app.model.DedupView.MarkedCount)
	}
}

func TestDedupViewRightExpandsCollapsedDirInPlace(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "orchard", "deep", "deeper"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, rel := range []string{"lantern.txt", filepath.Join("orchard", "deep", "deeper", "lantern.txt")} {
		if err := os.WriteFile(filepath.Join(dir, rel), []byte("dup"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	screen := newScreen(t, 80, 24)
	app := newApp(t, screen, dir)
	app.openFindDuplicates()
	waitDedupDone(t, app)

	app.dedupCtrl.CollapseAll()
	app.handleDedupViewKey(tcell.NewEventKey(tcell.KeyHome, "", tcell.ModNone))
	rows := app.model.DedupList
	if len(rows) != 2 || rows[0].ID != "d:orchard/deep/deeper" {
		t.Fatalf("collapsed rows = %+v, want [d:orchard/deep/deeper, root lantern]", rows)
	}

	// First Right on the combined row: expand only, cursor stays on the folder row.
	app.handleDedupViewKey(tcell.NewEventKey(tcell.KeyRight, "", tcell.ModNone))
	rows = app.model.DedupList
	sel := app.model.DedupView.Main.Selected
	if sel != 0 || rows[sel].ID != "d:orchard/deep/deeper" {
		t.Fatalf("cursor on %q at %d, want combined dir at 0", rows[sel].ID, sel)
	}
	if got := len(rows); got != 3 { // orchard/deep/deeper, its lantern.txt, root lantern.txt
		t.Fatalf("rows after first Right = %d, want 3", got)
	}
	if !rows[0].Expanded {
		t.Fatal("combined dir should be expanded after first Right")
	}
}

func TestDedupViewRightDescendsToFirstFile(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "orchard", "deep", "deeper"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, rel := range []string{"lantern.txt", filepath.Join("orchard", "deep", "deeper", "lantern.txt")} {
		if err := os.WriteFile(filepath.Join(dir, rel), []byte("dup"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	screen := newScreen(t, 80, 24)
	app := newApp(t, screen, dir)
	app.openFindDuplicates()
	waitDedupDone(t, app)

	app.dedupCtrl.CollapseAll()
	app.handleDedupViewKey(tcell.NewEventKey(tcell.KeyHome, "", tcell.ModNone))

	// Expand the combined row in place, then descend on the second Right.
	app.handleDedupViewKey(tcell.NewEventKey(tcell.KeyRight, "", tcell.ModNone))
	app.handleDedupViewKey(tcell.NewEventKey(tcell.KeyRight, "", tcell.ModNone))
	rows := app.model.DedupList
	sel := app.model.DedupView.Main.Selected
	if sel < 0 || sel >= len(rows) || rows[sel].Value.Kind != ui.DedupRowFile {
		t.Fatalf("cursor on %q (kind=%v), want first file under orchard", rows[sel].ID, rows[sel].Value.Kind)
	}
	if got := rows[sel].Value.File.Rel; got != "orchard/deep/deeper/lantern.txt" {
		t.Fatalf("selected file rel = %q, want orchard/deep/deeper/lantern.txt", got)
	}
	if got := len(rows); got != 3 { // orchard/deep/deeper, its lantern.txt, root lantern.txt
		t.Fatalf("rows after descend = %d, want 3", got)
	}
	if !rows[0].Expanded {
		t.Fatal("combined dir should stay expanded after descend")
	}
}

func TestDedupViewRightOnExpandedDirDoesNotCollapse(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "meadow"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, rel := range []string{"lantern.txt", filepath.Join("meadow", "lantern.txt")} {
		if err := os.WriteFile(filepath.Join(dir, rel), []byte("dup"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	screen := newScreen(t, 80, 24)
	app := newApp(t, screen, dir)
	app.openFindDuplicates()
	waitDedupDone(t, app)

	// Expand meadow in place, then descend on the second Right without collapsing.
	app.dedupCtrl.CollapseAll()
	for i, r := range app.model.DedupList {
		if r.ID == "d:meadow" {
			app.model.DedupView.Main.Selected = i
			break
		}
	}
	app.handleDedupViewKey(tcell.NewEventKey(tcell.KeyRight, "", tcell.ModNone))
	beforeRows := len(app.model.DedupList)
	app.handleDedupViewKey(tcell.NewEventKey(tcell.KeyRight, "", tcell.ModNone))
	if got := len(app.model.DedupList); got != beforeRows {
		t.Fatalf("rows after Right on expanded dir = %d, want %d (no collapse)", got, beforeRows)
	}
	sel := app.model.DedupView.Main.Selected
	row := app.model.DedupList[sel]
	if row.Value.Kind != ui.DedupRowFile || row.Value.File.Rel != "meadow/lantern.txt" {
		t.Fatalf("cursor on %+v, want meadow/lantern.txt file", row)
	}
}

func TestDedupViewCopiesPaneRightDescendsToFirstFile(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "meadow"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, rel := range []string{
		"lantern.txt",
		filepath.Join("meadow", "lantern.txt"),
		filepath.Join("meadow", "beacon.txt"),
	} {
		if err := os.WriteFile(filepath.Join(dir, rel), []byte("dup"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	screen := newScreen(t, 80, 24)
	app := newApp(t, screen, dir)
	app.openFindDuplicates()
	waitDedupDone(t, app)

	app.handleDedupViewKey(tcell.NewEventKey(tcell.KeyEnd, "", tcell.ModNone)) // root lantern.txt
	app.handleDedupViewKey(tcell.NewEventKey(tcell.KeyTab, "", tcell.ModNone))
	if !app.model.DedupView.FocusCopies {
		t.Fatal("Tab did not focus copies pane")
	}
	app.dedupCtrl.CollapseAll()
	for i, r := range app.model.DedupCopiesList {
		if r.ID == "d:meadow" {
			app.model.DedupView.Copies.Selected = i
			break
		}
	}

	// First Right expands meadow in place; second Right descends to the first file.
	app.handleDedupViewKey(tcell.NewEventKey(tcell.KeyRight, "", tcell.ModNone))
	rows := app.model.DedupCopiesList
	sel := app.model.DedupView.Copies.Selected
	if sel < 0 || sel >= len(rows) || rows[sel].ID != "d:meadow" {
		t.Fatalf("copies cursor on %q at %d, want meadow dir after first Right", rows[sel].ID, sel)
	}
	app.handleDedupViewKey(tcell.NewEventKey(tcell.KeyRight, "", tcell.ModNone))
	rows = app.model.DedupCopiesList
	sel = app.model.DedupView.Copies.Selected
	if sel < 0 || sel >= len(rows) || rows[sel].Value.Kind != ui.DedupRowFile {
		t.Fatalf("copies cursor on %q (kind=%v), want first file under meadow", rows[sel].ID, rows[sel].Value.Kind)
	}
	if got := rows[sel].Value.File.Rel; got != "meadow/beacon.txt" {
		t.Fatalf("copies selected file rel = %q, want meadow/beacon.txt", got)
	}
}

func TestDedupViewTreeCollapseAndModes(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "meadow"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, rel := range []string{"lantern.txt", filepath.Join("meadow", "lantern.txt")} {
		if err := os.WriteFile(filepath.Join(dir, rel), []byte("dup"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	screen := newScreen(t, 80, 24)
	app := newApp(t, screen, dir)
	app.openFindDuplicates()
	waitDedupDone(t, app)
	if got := len(app.model.DedupList); got != 2 {
		t.Fatalf("dirs-mode rows = %d, want 2 (meadow dir collapsed + root lantern.txt)", got)
	}

	// ToggleTree switches to the groups tree: one collapsed group header.
	app.tryDispatchDedup(keymap.ActionDedupToggleTree)
	if app.model.DedupView.TreeDirs {
		t.Fatal("ToggleTree did not switch to groups tree mode")
	}
	if got := len(app.model.DedupList); got != 1 {
		t.Fatalf("groups-mode rows = %d, want 1 (collapsed header)", got)
	}

	// Right expands the group header; the copy row appears.
	app.handleDedupViewKey(tcell.NewEventKey(tcell.KeyRight, "", tcell.ModNone))
	if got := len(app.model.DedupList); got != 2 {
		t.Fatalf("after expand rows = %d, want 2", got)
	}
	// Left collapses again.
	app.handleDedupViewKey(tcell.NewEventKey(tcell.KeyLeft, "", tcell.ModNone))
	if got := len(app.model.DedupList); got != 1 {
		t.Fatalf("after collapse rows = %d, want 1", got)
	}
	// Right again re-expands.
	app.handleDedupViewKey(tcell.NewEventKey(tcell.KeyRight, "", tcell.ModNone))
	if got := len(app.model.DedupList); got != 2 {
		t.Fatalf("after re-expand rows = %d, want 2", got)
	}

	// ToggleTree switches back to the directory tree.
	app.tryDispatchDedup(keymap.ActionDedupToggleTree)
	if !app.model.DedupView.TreeDirs {
		t.Fatal("ToggleTree did not switch back to directory tree mode")
	}
	if got := len(app.model.DedupList); got != 2 {
		t.Fatalf("dirs-mode rows = %d, want 2 (collapse state preserved)", got)
	}
}

func TestDedupViewMarkAndDelete(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("dup"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "b.txt"), []byte("dup"), 0o644); err != nil {
		t.Fatal(err)
	}

	screen := newScreen(t, 80, 24)
	app := newApp(t, screen, dir)
	app.openFindDuplicates()
	waitDedupDone(t, app)

	// Insert marks the selected file for deletion.
	app.handleDedupViewKey(tcell.NewEventKey(tcell.KeyInsert, "", tcell.ModNone))
	if got := len(app.dedupCtrl.MarkedPaths()); got != 1 {
		t.Fatalf("marked = %d, want 1", got)
	}
	if app.model.DedupView.MarkedCount != 1 {
		t.Fatalf("MarkedCount = %d, want 1", app.model.DedupView.MarkedCount)
	}
	if app.model.DedupView.MarkedReclaimBytes != int64(len("dup")) {
		t.Fatalf("MarkedReclaimBytes = %d, want %d", app.model.DedupView.MarkedReclaimBytes, len("dup"))
	}
	// F8 opens the standard delete confirmation dialog listing the marked files.
	app.handleDedupViewKey(tcell.NewEventKey(tcell.KeyF8, "", tcell.ModNone))
	if !app.deleteDialogOpen() {
		t.Fatal("delete key did not open the delete dialog")
	}
	if got := len(app.model.FileDialog.DeleteEntries); got != 1 {
		t.Fatalf("delete entries = %d, want 1", got)
	}
	// Confirming (Yes) deletes directly: the other duplicate (b.txt) still lives
	// in dir, so the delete leaves no directory empty and the cleanup
	// confirmation must not appear.
	app.dialogCtrl.ExecuteDelete()
	if app.deleteDialogOpen() {
		t.Fatal("delete dialog not closed after confirm")
	}
	if app.model.DedupEmptyDirsConfirm.Open {
		t.Fatal("empty-dirs confirm dialog opened even though no directory is left empty")
	}
	if len(app.model.DedupSnapshot.Groups) != 0 {
		t.Fatalf("groups after delete = %d, want 0 (group drops below 2)", len(app.model.DedupSnapshot.Groups))
	}
}

// TestDedupViewEmptyDirsConfirmDefaultsYesAndRemoves verifies that answering
// the empty-dirs confirmation with the Yes default removes the now-empty
// directory left behind by the delete, while answering No leaves it.
func TestDedupViewEmptyDirsConfirmDefaultsYesAndRemoves(t *testing.T) {
	for _, removeEmpty := range []bool{true, false} {
		t.Run(map[bool]string{true: "yes", false: "no"}[removeEmpty], func(t *testing.T) {
			// sub is the scan root itself, containing only the duplicate pair, so
			// deleting both leaves it empty.
			parent := t.TempDir()
			sub := filepath.Join(parent, "sub")
			if err := os.Mkdir(sub, 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(sub, "a.txt"), []byte("dup"), 0o644); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(sub, "b.txt"), []byte("dup"), 0o644); err != nil {
				t.Fatal(err)
			}

			screen := newScreen(t, 80, 24)
			app := newApp(t, screen, sub)
			app.openFindDuplicates()
			waitDedupDone(t, app)

			// Mark both duplicate rows (Insert marks + advances cursor, per panel.select-toggle).
			app.handleDedupViewKey(tcell.NewEventKey(tcell.KeyInsert, "", tcell.ModNone))
			app.handleDedupViewKey(tcell.NewEventKey(tcell.KeyInsert, "", tcell.ModNone))
			if got := len(app.dedupCtrl.MarkedPaths()); got != 2 {
				t.Fatalf("marked paths = %d, want 2", got)
			}

			app.handleDedupViewKey(tcell.NewEventKey(tcell.KeyF8, "", tcell.ModNone))
			if !app.deleteDialogOpen() {
				t.Fatal("delete key did not open the delete dialog")
			}
			app.dialogCtrl.ExecuteDelete()
			if !app.model.DedupEmptyDirsConfirm.Open {
				t.Fatal("empty-dirs confirm dialog did not open")
			}
			if app.model.DedupEmptyDirsConfirm.Focus != dialog.DedupEmptyDirsYes {
				t.Fatalf("empty-dirs confirm default focus = %q, want Yes", app.model.DedupEmptyDirsConfirm.Focus)
			}
			if got := app.model.DedupEmptyDirsConfirm.Dirs; len(got) != 1 || got[0] != "." {
				t.Fatalf("empty-dirs confirm dirs = %v, want [\".\"] (sub is the scan root)", got)
			}
			if removeEmpty {
				app.handleDedupEmptyDirsConfirmKey(tcell.NewEventKey(tcell.KeyEnter, "", tcell.ModNone))
			} else {
				app.handleDedupEmptyDirsConfirmKey(tcell.NewEventKey(tcell.KeyRune, "n", tcell.ModNone))
			}

			flushBackgroundJobs(t, app)

			_, err := os.Stat(sub)
			if removeEmpty {
				if !os.IsNotExist(err) {
					t.Fatalf("sub dir stat err = %v, want IsNotExist (dir should be removed)", err)
				}
			} else if err != nil {
				t.Fatalf("sub dir stat err = %v, want nil (dir should remain)", err)
			}
		})
	}
}

func TestDedupViewMenuOmitsBrowserItems(t *testing.T) {
	screen := newScreen(t, 80, 24)
	app := newApp(t, screen, t.TempDir())
	app.openFindDuplicates()
	waitDedupDone(t, app)

	for _, def := range menu.ActiveDefinitions(app.model.MenuDefinitions) {
		switch def.ID {
		case menu.TopPanelLeft, menu.TopPanelRight, menu.TopCommand, menu.TopOptions:
			t.Fatalf("dedup view menu bar includes unavailable top menu %q", def.Label)
		}
		for _, item := range def.Items {
			switch item.Action {
			case "file.edit", "file.view", "copy", "move", "panel.sort-dialog":
				t.Fatalf("dedup view menu includes unavailable item %q", item.Label)
			}
		}
	}
}

func TestDedupViewFooterEscFirst(t *testing.T) {
	screen := newScreen(t, 80, 24)
	app := newApp(t, screen, t.TempDir())
	app.openFindDuplicates()
	waitDedupDone(t, app)
	keys := app.activeFooterKeys()
	if len(keys) == 0 {
		t.Fatal("footer keys empty")
	}
	if keys[0] != menu.FooterEscClose {
		t.Fatalf("footer[0] = %+v, want Esc Close", keys[0])
	}
	if len(keys) < 3 || keys[1].Key != tcell.KeyF1 || keys[1].Hint != "Help" {
		t.Fatalf("footer[1] = %+v, want F1 Help", keys[1])
	}
	if keys[2].ActionID != keymap.ActionFileView {
		t.Fatalf("footer[2] = %+v, want F3 View next to F1", keys[2])
	}
	var foundDelete bool
	for _, fk := range keys {
		if fk.Hint == "Delete" {
			foundDelete = true
		}
		if fk.Hint == "Edit" || fk.Hint == "Copy" || fk.Hint == "Refresh" || fk.Hint == "Compare" { // Refresh, Compare: menus only, the footer is full
			t.Fatalf("footer lists unavailable browser action %q: %+v", fk.Hint, keys)
		}
	}
	if !foundDelete {
		t.Fatalf("footer missing Delete: %+v", keys)
	}
	assertDedupFooterGroupOnlyHints(t, keys, false)
}

func TestDedupViewFooterSortHintInGroupsMode(t *testing.T) {
	screen := newScreen(t, 80, 24)
	app := newApp(t, screen, t.TempDir())
	app.openFindDuplicates()
	waitDedupDone(t, app)
	if !app.model.DedupView.TreeDirs {
		t.Fatal("dedup view should start in directory-tree mode")
	}
	assertDedupFooterGroupOnlyHints(t, app.activeFooterKeys(), false)

	app.handleDedupViewKey(tcell.NewEventKey(tcell.KeyRune, "t", tcell.ModAlt))
	if app.model.DedupView.TreeDirs {
		t.Fatal("M-t did not switch to groups tree mode")
	}
	assertDedupFooterGroupOnlyHints(t, app.activeFooterKeys(), true)
}

func assertDedupFooterGroupOnlyHints(t *testing.T, keys []menu.FunctionKey, wantGroupOnlyHints bool) {
	t.Helper()
	groupOnlyHints := []string{"Sort"}
	for _, hint := range groupOnlyHints {
		found := false
		for _, fk := range keys {
			if fk.Hint == hint {
				found = true
				break
			}
		}
		if wantGroupOnlyHints && !found {
			t.Fatalf("footer missing %q in groups mode: %+v", hint, keys)
		}
		if !wantGroupOnlyHints && found {
			t.Fatalf("footer lists %q in directory-tree mode: %+v", hint, keys)
		}
	}
}

func TestDedupProgressDialogFooterShowsEscAndF10(t *testing.T) {
	screen := newScreen(t, 80, 24)
	app := newApp(t, screen, t.TempDir())
	app.model.DedupProgressDialog.Open = true
	app.model.DedupSnapshot.Phase = comparepkg.DedupHashing

	keys := app.activeFooterKeys()
	if len(keys) != 2 {
		t.Fatalf("footer keys = %+v, want Esc and F10 only", keys)
	}
	if keys[0] != menu.FooterEscClose {
		t.Fatalf("footer[0] = %+v, want Esc Close", keys[0])
	}
	if keys[1].Key != tcell.KeyF10 || keys[1].Hint != "Quit" {
		t.Fatalf("footer[1] = %+v, want F10 Quit", keys[1])
	}
}

// dedupMarkKeep marks the current selection to keep by dispatching the action directly.
func dedupMarkKeep(app *App) {
	app.tryDispatchDedup(keymap.ActionDedupMarkKeep)
}

func TestDedupViewKeepMarking(t *testing.T) {
	dir := t.TempDir()
	aPath := filepath.Join(dir, "a.txt")
	bPath := filepath.Join(dir, "b.txt")
	if err := os.WriteFile(aPath, []byte("dup"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(bPath, []byte("dup"), 0o644); err != nil {
		t.Fatal(err)
	}

	screen := newScreen(t, 80, 24)
	app := newApp(t, screen, dir)
	app.openFindDuplicates()
	waitDedupDone(t, app)

	dedupMarkKeep(app)
	if !app.model.DedupView.Kept[aPath] {
		t.Fatalf("Kept missing %q: %v", aPath, app.model.DedupView.Kept)
	}
	if app.model.DedupView.MarkedCount != 1 {
		t.Fatalf("MarkedCount = %d, want 1", app.model.DedupView.MarkedCount)
	}
	if !app.model.DedupView.Marked[bPath] {
		t.Fatalf("sibling not marked for deletion: %v", app.model.DedupView.Marked)
	}
	if app.model.Message == "Duplicate keep" {
		t.Fatal("first keep should not show Duplicate keep toast")
	}

	for i, r := range app.model.DedupList {
		if r.Value.AbsKey == aPath {
			app.model.DedupView.Main.Selected = i
			break
		}
	}
	markedBefore := app.model.DedupView.MarkedCount
	selBefore := app.model.DedupView.Main.Selected
	app.handleDedupViewKey(tcell.NewEventKey(tcell.KeyInsert, "", tcell.ModNone))
	if app.model.DedupView.Main.Selected != selBefore {
		t.Fatalf("Insert on kept file moved cursor from %d to %d", selBefore, app.model.DedupView.Main.Selected)
	}
	if app.model.DedupView.MarkedCount != markedBefore {
		t.Fatalf("Insert on kept file changed MarkedCount from %d to %d", markedBefore, app.model.DedupView.MarkedCount)
	}

	for i, r := range app.model.DedupList {
		if r.Value.AbsKey == bPath {
			app.model.DedupView.Main.Selected = i
			break
		}
	}
	dedupMarkKeep(app)
	if app.model.Message != "Duplicate keep" {
		t.Fatalf("message = %q, want Duplicate keep toast when switching keeper", app.model.Message)
	}
	if !app.model.DedupView.Kept[bPath] || app.model.DedupView.Kept[aPath] {
		t.Fatalf("keeper switch failed: Kept = %v", app.model.DedupView.Kept)
	}
	if !app.model.DedupView.Marked[aPath] || app.model.DedupView.Marked[bPath] {
		t.Fatalf("keeper switch marks wrong: %v", app.model.DedupView.Marked)
	}

	for i, r := range app.model.DedupList {
		if r.Value.AbsKey == bPath {
			app.model.DedupView.Main.Selected = i
			break
		}
	}
	dedupMarkKeep(app)
	if len(app.model.DedupView.Kept) != 0 {
		t.Fatalf("toggle-off keep left Kept = %v", app.model.DedupView.Kept)
	}
	if app.model.DedupView.MarkedCount != 0 {
		t.Fatalf("toggle-off keep left MarkedCount = %d, want 0", app.model.DedupView.MarkedCount)
	}
}

func TestDedupViewCopiesPaneKeep(t *testing.T) {
	dir := t.TempDir()
	rootLantern := filepath.Join(dir, "lantern.txt")
	meadowLantern := filepath.Join(dir, "meadow", "lantern.txt")
	orchardLantern := filepath.Join(dir, "orchard", "lantern.txt")
	if err := os.MkdirAll(filepath.Join(dir, "meadow"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "orchard"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{rootLantern, meadowLantern, orchardLantern} {
		if err := os.WriteFile(p, []byte("dup"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	screen := newScreen(t, 80, 24)
	app := newApp(t, screen, dir)
	app.openFindDuplicates()
	waitDedupDone(t, app)

	app.handleDedupViewKey(tcell.NewEventKey(tcell.KeyEnd, "", tcell.ModNone))
	app.handleDedupViewKey(tcell.NewEventKey(tcell.KeyTab, "", tcell.ModNone))
	for i, r := range app.model.DedupCopiesList {
		if r.Value.Kind == ui.DedupRowFile && r.Value.AbsKey == meadowLantern {
			app.model.DedupView.Copies.Selected = i
			break
		}
	}

	dedupMarkKeep(app)
	if !app.model.DedupView.Kept[meadowLantern] {
		t.Fatalf("copy not kept: %v", app.model.DedupView.Kept)
	}
	if !app.model.DedupView.Marked[rootLantern] || !app.model.DedupView.Marked[orchardLantern] {
		t.Fatalf("other copies not marked: %v", app.model.DedupView.Marked)
	}
	if app.model.DedupView.Marked[meadowLantern] {
		t.Fatal("kept copy must not be marked for deletion")
	}
}

func TestDedupViewCopiesPaneFolderKeep(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "meadow"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "orchard"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, rel := range []string{
		"lantern.txt",
		filepath.Join("meadow", "lantern.txt"),
		filepath.Join("meadow", "beacon.txt"),
		filepath.Join("orchard", "lantern.txt"),
	} {
		if err := os.WriteFile(filepath.Join(dir, rel), []byte("dup"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	screen := newScreen(t, 80, 24)
	app := newApp(t, screen, dir)
	app.openFindDuplicates()
	waitDedupDone(t, app)

	app.handleDedupViewKey(tcell.NewEventKey(tcell.KeyEnd, "", tcell.ModNone))
	app.handleDedupViewKey(tcell.NewEventKey(tcell.KeyTab, "", tcell.ModNone))

	meadowLantern := filepath.Join(dir, "meadow", "lantern.txt")
	meadowBeacon := filepath.Join(dir, "meadow", "beacon.txt")
	orchardLantern := filepath.Join(dir, "orchard", "lantern.txt")
	rootLantern := filepath.Join(dir, "lantern.txt")

	dedupMarkKeep(app)
	if !app.model.DedupView.Kept[meadowLantern] || !app.model.DedupView.Kept[meadowBeacon] {
		t.Fatalf("meadow files not kept: %v", app.model.DedupView.Kept)
	}
	if !app.model.DedupView.Marked[rootLantern] || !app.model.DedupView.Marked[orchardLantern] {
		t.Fatalf("non-meadow copies not marked: %v", app.model.DedupView.Marked)
	}
	if app.model.DedupView.Marked[meadowLantern] || app.model.DedupView.Marked[meadowBeacon] {
		t.Fatalf("meadow files must not be marked: %v", app.model.DedupView.Marked)
	}
}

func TestDedupProgressDialogMenuBarNotInteractive(t *testing.T) {
	m := ui.Model{
		DedupProgressDialog: dialog.DedupProgressDialogState{Open: true},
		DedupSnapshot:       comparepkg.DedupSnapshot{Phase: comparepkg.DedupHashing},
	}
	if m.MenuBarInteractive() {
		t.Fatal("dedup progress dialog must hide interactive menu bar")
	}
	if !m.ModalDialogOpen() {
		t.Fatal("dedup progress dialog must count as modal")
	}
}

func TestDedupProgressDialogCancelClosesScan(t *testing.T) {
	dir := t.TempDir()
	screen := newScreen(t, 80, 24)
	app := newApp(t, screen, dir)
	app.openFindDuplicates()
	if !app.model.DedupProgressDialog.Open {
		t.Fatal("expected progress dialog open")
	}

	app.handleKey(tcell.NewEventKey(tcell.KeyEsc, "", tcell.ModNone))
	if app.model.DedupProgressDialog.Open {
		t.Fatal("progress dialog should close after cancel")
	}
	if app.model.ViewMode != ui.ViewBrowser {
		t.Fatalf("ViewMode = %v, want ViewBrowser after cancel", app.model.ViewMode)
	}
}

func TestDedupViewExpandAllStopsAtMainDepthCap(t *testing.T) {
	dir := t.TempDir()
	names := []string{"orchard", "meadow", "lantern", "harbor", "willow", "ember", "quartz", "falcon"}
	if err := os.MkdirAll(filepath.Join(dir, filepath.Join(names...)), 0o755); err != nil {
		t.Fatal(err)
	}
	// A file at every level keeps each directory its own row.
	cur := dir
	for _, name := range append([]string{""}, names...) {
		cur = filepath.Join(cur, name)
		if err := os.WriteFile(filepath.Join(cur, "pebble.txt"), []byte("dup"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	screen := newScreen(t, 80, 24)
	app := newApp(t, screen, dir)
	app.openFindDuplicates()
	waitDedupDone(t, app)

	app.dedupCtrl.CollapseAll()
	app.dedupCtrl.ExpandAll()
	maxDepth := 0
	for _, r := range app.model.DedupList {
		maxDepth = max(maxDepth, r.Depth)
	}
	if maxDepth != panel.MaxExpandAllShallowDepth {
		t.Fatalf("max visible depth = %d, want %d", maxDepth, panel.MaxExpandAllShallowDepth)
	}
}

func TestDedupViewLevelCollapseExpandStepsOneLevel(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "orchard", "meadow", "lantern"), 0o755); err != nil {
		t.Fatal(err)
	}
	// A file at every level keeps each directory its own row.
	for _, rel := range []string{"", "orchard", "orchard/meadow", "orchard/meadow/lantern"} {
		if err := os.WriteFile(filepath.Join(dir, rel, "pebble.txt"), []byte("dup"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	screen := newScreen(t, 80, 24)
	app := newApp(t, screen, dir)
	app.openFindDuplicates()
	waitDedupDone(t, app)

	depth := func() int {
		m := 0
		for _, r := range app.model.DedupList {
			m = max(m, r.Depth)
		}
		return m
	}
	app.dedupCtrl.ExpandAll()
	full := depth()
	if full < 2 {
		t.Fatalf("fully expanded depth = %d, want >= 2", full)
	}
	app.dedupCtrl.CollapseLevel()
	if got := depth(); got != full-1 {
		t.Fatalf("depth after one collapse = %d, want %d", got, full-1)
	}
	app.dedupCtrl.CollapseLevel()
	if got := depth(); got != full-2 {
		t.Fatalf("depth after two collapses = %d, want %d", got, full-2)
	}
	app.dedupCtrl.ExpandLevel()
	if got := depth(); got != full-1 {
		t.Fatalf("depth after one expand = %d, want %d", got, full-1)
	}
}

func TestDedupViewCursorMotionFollowsNavRebind(t *testing.T) {
	dir := t.TempDir()
	for _, rel := range []string{"pebble.txt", "ember.txt"} {
		if err := os.WriteFile(filepath.Join(dir, rel), []byte("dup"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	screen := newScreen(t, 80, 24)
	app := newApp(t, screen, dir)
	app.openFindDuplicates()
	waitDedupDone(t, app)

	keys := keymap.DefaultActionKeys()
	keys[keymap.ActionNavDown] = []string{"M-9"}
	m, err := keymap.Build(keys)
	if err != nil {
		t.Fatal(err)
	}
	app.keys.Global = m

	app.model.DedupView.Main.Selected = 0
	app.handleDedupViewKey(tcell.NewEventKey(tcell.KeyDown, "", tcell.ModNone))
	if got := app.model.DedupView.Main.Selected; got != 0 {
		t.Fatalf("Down moved cursor to %d after nav.down was rebound, want 0", got)
	}
	app.handleDedupViewKey(tcell.NewEventKey(tcell.KeyRune, "9", tcell.ModAlt))
	if got := app.model.DedupView.Main.Selected; got != 1 {
		t.Fatalf("rebound key moved cursor to %d, want 1", got)
	}
}

// TestDedupViewOpenFileAndExternalBrowser covers Right/Enter on a file row (default opener, view
// stays open) and Alt+x (file: containing directory; directory row: the directory itself).
func TestDedupViewOpenFileAndExternalBrowser(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "meadow"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, rel := range []string{"lantern.txt", filepath.Join("meadow", "lantern.txt")} {
		if err := os.WriteFile(filepath.Join(dir, rel), []byte("dup"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	var opened []string
	old := runDetachedXDGOpen
	runDetachedXDGOpen = func(p string) error { opened = append(opened, p); return nil }
	t.Cleanup(func() { runDetachedXDGOpen = old })

	app := newApp(t, newScreen(t, 80, 24), dir)
	app.openFindDuplicates()
	waitDedupDone(t, app)
	app.tryDispatchDedup(keymap.ActionDedupToggleTree) // groups mode
	key := func(k tcell.Key) { app.handleDedupViewKey(tcell.NewEventKey(k, "", tcell.ModNone)) }
	key(tcell.KeyRight) // expand group header (not a file: nothing opens)
	if len(opened) != 0 {
		t.Fatalf("group row opened %v", opened)
	}
	key(tcell.KeyDown) // first copy (file row)
	path, isDir, ok := app.dedupCtrl.PaneTarget(false)
	if !ok || isDir {
		t.Fatalf("cursor not on a file row: %q %v %v", path, isDir, ok)
	}
	key(tcell.KeyRight)
	key(tcell.KeyEnter)
	if len(opened) != 2 || opened[0] != path || opened[1] != path {
		t.Fatalf("opened = %v, want %q twice", opened, path)
	}
	if app.model.ViewMode != ui.ViewDedup {
		t.Fatal("opening a file must keep the dedup view")
	}
	opened = nil
	app.handleDedupViewKey(tcell.NewEventKey(tcell.KeyRune, "x", tcell.ModAlt))
	if len(opened) != 1 || opened[0] != filepath.Dir(path) {
		t.Fatalf("Alt+x opened %v, want %q", opened, filepath.Dir(path))
	}
}

// TestDedupViewEmptyDirsConfirmCancelDeletesNothing verifies every Cancel path
// closes the dialog, queues no delete and leaves the marks intact.
func TestDedupViewEmptyDirsConfirmCancelDeletesNothing(t *testing.T) {
	presses := map[string]func(app *App){
		"esc":   func(app *App) { app.handleKey(tcell.NewEventKey(tcell.KeyEscape, "", tcell.ModNone)) },
		"alt-c": func(app *App) { app.handleKey(tcell.NewEventKey(tcell.KeyRune, "c", tcell.ModAlt)) },
		"enter-on-cancel": func(app *App) {
			app.model.DedupEmptyDirsConfirm.Focus = dlg.Cancel
			app.handleKey(tcell.NewEventKey(tcell.KeyEnter, "", tcell.ModNone))
		},
	}
	for name, press := range presses {
		t.Run(name, func(t *testing.T) {
			sub := filepath.Join(t.TempDir(), "sub")
			if err := os.Mkdir(sub, 0o755); err != nil {
				t.Fatal(err)
			}
			for _, n := range []string{"orchard.txt", "pebble.txt"} {
				if err := os.WriteFile(filepath.Join(sub, n), []byte("dup"), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			app := newApp(t, newScreen(t, 80, 24), sub)
			app.openFindDuplicates()
			waitDedupDone(t, app)
			app.handleDedupViewKey(tcell.NewEventKey(tcell.KeyInsert, "", tcell.ModNone))
			app.handleDedupViewKey(tcell.NewEventKey(tcell.KeyInsert, "", tcell.ModNone))
			app.handleDedupViewKey(tcell.NewEventKey(tcell.KeyF8, "", tcell.ModNone))
			app.dialogCtrl.ExecuteDelete()
			if !app.model.DedupEmptyDirsConfirm.Open {
				t.Fatal("empty-dirs confirm dialog did not open")
			}
			press(app)
			if app.model.DedupEmptyDirsConfirm.Open {
				t.Fatal("dialog should be closed")
			}
			if got := len(app.dedupCtrl.MarkedPaths()); got != 2 {
				t.Fatalf("marked paths = %d, want 2 (marks kept)", got)
			}
			flushBackgroundJobs(t, app)
			for _, n := range []string{"orchard.txt", "pebble.txt"} {
				if _, err := os.Stat(filepath.Join(sub, n)); err != nil {
					t.Fatalf("%s should still exist: %v", n, err)
				}
			}
		})
	}
}

// Find duplicates climbs through emptied parents up to what was scanned: the scan root, or the
// selected directory of a scoped scan.
func TestDedupViewEmptyDirsClimbToScanRoot(t *testing.T) {
	for _, scoped := range []bool{false, true} {
		root, err := filepath.EvalSymlinks(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		deep := filepath.Join(root, "marsh", "north", "east")
		if err := os.MkdirAll(deep, 0o755); err != nil {
			t.Fatal(err)
		}
		for _, f := range []string{filepath.Join(deep, "a.txt"), filepath.Join(deep, "b.txt")} {
			if err := os.WriteFile(f, []byte("dup"), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		if err := os.WriteFile(filepath.Join(root, "other.txt"), []byte("not a copy"), 0o644); err != nil {
			t.Fatal(err)
		}
		screen := newScreen(t, 80, 24)
		app := newApp(t, screen, root)
		snap := comparepkg.DedupSnapshot{Root: pathloc.MustParse(root), Phase: comparepkg.DedupDone}
		want := []string{"marsh/north/east", "marsh/north", "marsh"}
		if scoped {
			snap.Scope = []string{"marsh/north"}
			want = []string{"marsh/north/east", "marsh/north"}
		}
		snap.Groups = []comparepkg.DedupGroup{{Files: []comparepkg.DedupFile{
			{Abs: pathloc.MustParse(filepath.Join(deep, "a.txt")), Rel: "marsh/north/east/a.txt"},
			{Abs: pathloc.MustParse(filepath.Join(deep, "b.txt")), Rel: "marsh/north/east/b.txt"},
		}}}
		app.model.DedupSnapshot = snap
		app.model.DedupView = ui.DedupViewState{Marked: map[string]bool{
			filepath.Join(deep, "a.txt"): true, filepath.Join(deep, "b.txt"): true,
		}}
		if got := app.dedupCtrl.EmptyDirsAfterDelete(); !slices.Equal(got, want) {
			t.Fatalf("scoped=%v: dirs = %v, want %v", scoped, got, want)
		}
	}
}

// Keeping an expanded folder moves the cursor past its subtree, not into it.
func TestDedupViewKeepFolderSkipsSubtree(t *testing.T) {
	dir := t.TempDir()
	for _, rel := range []string{"anchor/quill.txt", "anchor/raven.txt", "bramble/quill.txt"} {
		p := filepath.Join(dir, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("dup"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	screen := newScreen(t, 80, 24)
	app := newApp(t, screen, dir)
	app.openFindDuplicates()
	waitDedupDone(t, app)
	if !app.model.DedupView.TreeDirs {
		t.Fatal("want dirs mode")
	}
	app.tryDispatchDedup(keymap.ActionDedupExpandAll)
	rows := app.model.DedupList
	anchor := -1
	for i, r := range rows {
		if r.Value.Kind == ui.DedupRowDir && r.Value.DirRel == "anchor" {
			anchor = i
		}
	}
	if anchor < 0 || anchor+1 >= len(rows) || rows[anchor+1].Depth <= rows[anchor].Depth {
		t.Fatalf("anchor not expanded: %d rows", len(rows))
	}
	app.model.DedupView.Main.Selected = anchor
	dedupMarkKeep(app)
	got := app.model.DedupView.Main.Selected
	if r := app.model.DedupList[got]; r.Value.Kind != ui.DedupRowDir || r.Value.DirRel != "bramble" {
		t.Fatalf("cursor on row %d (%+v), want bramble folder", got, *r.Value)
	}
}

func TestDedupViewSelectedStrip(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "meadow"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, rel := range []string{"lantern.txt", filepath.Join("meadow", "lantern.txt")} {
		if err := os.WriteFile(filepath.Join(dir, rel), []byte("dup"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	screen := newScreen(t, 80, 24)
	app := newApp(t, screen, dir)
	app.openFindDuplicates()
	waitDedupDone(t, app)
	view := &app.model.DedupView
	key := func(k tcell.Key) { app.handleDedupViewKey(tcell.NewEventKey(k, "", tcell.ModNone)) }

	// Nothing marked: Ctrl+S warns and there is no strip.
	key(tcell.KeyCtrlS)
	if view.FocusSelected {
		t.Fatal("Ctrl+S focused the strip with nothing marked")
	}
	if _, strip := ui.DedupMainRects(app.layoutForTerminalSize(80, 24).Primary, &app.model); strip.Height != 0 {
		t.Fatalf("strip height %d without marks, want 0", strip.Height)
	}

	// Mark the root-level file, then focus the strip.
	key(tcell.KeyDown)
	key(tcell.KeyInsert)
	if view.MarkedCount != 1 {
		t.Fatalf("MarkedCount = %d, want 1", view.MarkedCount)
	}
	if _, strip := ui.DedupMainRects(app.layoutForTerminalSize(80, 24).Primary, &app.model); strip.Height == 0 {
		t.Fatal("strip hidden with a mark")
	}
	key(tcell.KeyCtrlS)
	if !view.FocusSelected {
		t.Fatal("Ctrl+S did not focus the strip")
	}
	app.render() // strip must render without panicking

	// Enter reveals the marked file in the main tree.
	key(tcell.KeyEnter)
	if view.FocusSelected || app.model.ViewMode != ui.ViewDedup {
		t.Fatalf("Enter: focusSelected %v view %v, want main tree in the dedup view", view.FocusSelected, app.model.ViewMode)
	}
	if got := app.model.DedupList[view.Main.Selected].Value.AbsKey; got != filepath.Join(dir, "lantern.txt") {
		t.Fatalf("revealed row %q, want the marked file", got)
	}

	// F3 views the file under the cursor in the tree and in the strip, returning to the view.
	for _, strip := range []bool{false, true} {
		if strip {
			key(tcell.KeyCtrlS)
		}
		key(tcell.KeyF3)
		if app.model.ViewMode != ui.ViewFilePreview || app.model.FullscreenFilePreview.Path != filepath.Join(dir, "lantern.txt") {
			t.Fatalf("F3 (strip %v): view %v path %q, want the viewer on the file", strip, app.model.ViewMode, app.model.FullscreenFilePreview.Path)
		}
		app.previewCtrl.CloseFilePreviewFullscreen()
		if app.model.ViewMode != ui.ViewDedup || view.FocusSelected != strip {
			t.Fatalf("after viewer (strip %v): view %v focusSelected %v", strip, app.model.ViewMode, view.FocusSelected)
		}
	}
	key(tcell.KeyCtrlS) // back to the tree; the next step refocuses the strip

	// Insert in the strip unmarks; with nothing left focus drops to the main tree.
	key(tcell.KeyCtrlS)
	key(tcell.KeyInsert)
	app.reconcileAfterEvent()
	if view.MarkedCount != 0 || view.FocusSelected {
		t.Fatalf("after unmark: count %d focusSelected %v, want 0/false", view.MarkedCount, view.FocusSelected)
	}
}

func TestDedupViewSelectedStripTree(t *testing.T) {
	dir := t.TempDir()
	for _, rel := range []string{"orchard", filepath.Join("meadow", "quartz")} {
		if err := os.MkdirAll(filepath.Join(dir, rel), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	files := []string{filepath.Join("orchard", "lantern.txt"), filepath.Join("meadow", "quartz", "lantern.txt")}
	for _, rel := range files {
		if err := os.WriteFile(filepath.Join(dir, rel), []byte("dup"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	screen := newScreen(t, 80, 24)
	app := newApp(t, screen, dir)
	app.openFindDuplicates()
	waitDedupDone(t, app)
	view := &app.model.DedupView
	for _, rel := range files {
		view.Marked[filepath.Join(dir, rel)] = true
		view.MarkedCount++
		view.MarksRev++
	}
	if view.MarkedCount != 2 {
		t.Fatalf("MarkedCount = %d, want 2", view.MarkedCount)
	}
	app.handleDedupViewKey(tcell.NewEventKey(tcell.KeyCtrlS, "", tcell.ModNone))
	app.handleDedupViewKey(tcell.NewEventKey(tcell.KeyRune, "t", tcell.ModAlt))
	if !app.model.SelectedStripTree() {
		t.Fatal("M-t in the dedup strip did not enable tree mode")
	}
	rows := ui.DedupStripRows(app.model.DedupSnapshot, *view, true)
	if len(rows) != 4 || !rows[0].Group || rows[0].Display != "meadow/quartz" || rows[1].Group {
		t.Fatalf("tree rows = %+v, want two folded folders with their file", rows)
	}
	app.render()
	view.Strip.Cursor = 0 // first folder row: unmarking it clears its subtree
	app.handleDedupViewKey(tcell.NewEventKey(tcell.KeyInsert, "", tcell.ModNone))
	if view.MarkedCount != 1 {
		t.Fatalf("after folder unmark: MarkedCount = %d, want 1", view.MarkedCount)
	}
}
