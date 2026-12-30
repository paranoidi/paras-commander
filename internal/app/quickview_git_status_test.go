package app

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	previewctrl "github.com/paranoidi/paras-commander/internal/apphandler/preview"
	"github.com/paranoidi/paras-commander/internal/gitstatus"
	"github.com/paranoidi/paras-commander/internal/ui"
)

// TestQuickViewDirOverlayLoadsGitStatus checks that a Quick View directory overlay
// on a path neither panel currently lists schedules its own git-status fetch through
// its own registered panel ID and paints the overlay's GitByPath, not a real panel's.
func TestQuickViewDirOverlayLoadsGitStatus(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not in PATH")
	}
	root := t.TempDir()
	runQuickViewGit(t, root, "init")
	runQuickViewGit(t, root, "config", "user.email", "t@example.com")
	runQuickViewGit(t, root, "config", "user.name", "test")

	alpha := filepath.Join(root, "alpha")
	if err := os.Mkdir(alpha, 0o755); err != nil {
		t.Fatal(err)
	}
	tracked := filepath.Join(alpha, "tracked.txt")
	if err := os.WriteFile(tracked, []byte("a"), 0o644); err != nil {
		t.Fatal(err)
	}
	runQuickViewGit(t, root, "add", "alpha/tracked.txt")
	runQuickViewGit(t, root, "commit", "-m", "init")
	fresh := filepath.Join(alpha, "fresh.txt")
	if err := os.WriteFile(fresh, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}

	screen := newScreen(t, 80, 24)
	app := newApp(t, screen, root)
	app.model.ActivePanel = ui.PrimaryPanel
	selectPanelEntryByName(t, app.panelByID(ui.PrimaryPanel), "alpha")
	app.model.Inactive.Mode = ui.InactiveQuickView
	app.reconcileAfterEvent()

	if !app.model.QuickViewDirOverlayActive {
		t.Fatal("quick view dir overlay should be active")
	}
	// Overlay listing and git status are both async under the overlay's registered panel ID; the
	// primary panel's own cwd (also a Git work tree) schedules its own fetch alongside.
	drainInterruptEventsUntil(t, app, screen, 2*time.Second, func() bool {
		ov := app.model.QuickViewDirOverlay
		return !ov.Loading.Pending() && ov.GitColumnActive && !ov.GitPending
	})

	ov := &app.model.QuickViewDirOverlay
	cell, ok := ov.GitByPath[fresh]
	if !ok {
		t.Fatalf("overlay GitByPath missing entry for %q, got %v", fresh, ov.GitByPath)
	}
	if cell.Unstaged != gitstatus.New {
		t.Fatalf("fresh.txt unstaged cell = %v, want New", cell.Unstaged)
	}
}

// TestQuickViewDirOverlayKeepsGitColumnWhileLoading: the git column stays on while a listing loads,
// so the header does not shift sideways and back. Covers the first overlay, a move off an empty
// directory, a move off rows the slow indicator cleared, and a move from a file.
func TestQuickViewDirOverlayKeepsGitColumnWhileLoading(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not in PATH")
	}
	root := t.TempDir()
	runQuickViewGit(t, root, "init")
	for _, d := range []string{"meadow", "quarry", "stream"} {
		if err := os.Mkdir(filepath.Join(root, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	writeFile(t, filepath.Join(root, "meadow", "clover.txt"))
	writeFile(t, filepath.Join(root, "stream", "pebble.txt"))
	writeFile(t, filepath.Join(root, "lantern.txt"))

	screen := newScreen(t, 80, 24)
	app := newApp(t, screen, root)
	app.config.UI.KeyRepeatDebounceMS = 0
	app.model.ActivePanel = ui.PrimaryPanel
	app.model.Inactive.Mode = ui.InactiveQuickView
	driver := app.panelByID(ui.PrimaryPanel)
	ov := &app.model.QuickViewDirOverlay

	highlight := func(name string) {
		t.Helper()
		selectPanelEntryByName(t, driver, name)
		app.reconcileAfterEvent()
		if !ov.Loading.Pending() {
			t.Fatalf("%s: overlay listing should be pending", name)
		}
		if !ov.GitColumnActive {
			t.Fatalf("%s: git column should stay on while the listing loads", name)
		}
	}
	settle := func() {
		t.Helper()
		drainInterruptEventsUntil(t, app, screen, 2*time.Second, func() bool { return !ov.Loading.Pending() })
	}

	highlight("meadow") // first overlay: the driver's git column
	settle()
	// From here the previous overlay's state must carry the column, not the driver's.
	driver.GitColumnActive = false
	highlight("quarry") // empty directory
	settle()
	if len(ov.Entries) != 0 {
		t.Fatalf("quarry should be empty, got %d rows", len(ov.Entries))
	}
	highlight("meadow")
	settle()
	highlight("stream")
	if !app.previewCtrl.ApplyQuickViewSlow(previewctrl.QuickViewSlowPayload{Path: filepath.Join(root, "stream")}) {
		t.Fatal("slow payload for the pending overlay target should apply")
	}
	highlight("meadow")
	settle()
	driver.GitColumnActive = true
	selectPanelEntryByName(t, driver, "lantern.txt")
	app.reconcileAfterEvent()
	if app.model.QuickViewDirOverlayActive {
		t.Fatal("a file highlight should close the directory overlay")
	}
	highlight("meadow")
}

func runQuickViewGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
}
