package app

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v3"
	"github.com/paranoidi/paras-commander/internal/config"
	"github.com/paranoidi/paras-commander/internal/tcelltest"
	"github.com/paranoidi/paras-commander/internal/ui"
)

func TestStartPathsSingleDirectoryOpensPrimary(t *testing.T) {
	root := t.TempDir()
	left := filepath.Join(root, "harbor")
	right := filepath.Join(root, "meadow")
	if err := os.Mkdir(left, 0o755); err != nil {
		t.Fatalf("Mkdir left: %v", err)
	}
	if err := os.Mkdir(right, 0o755); err != nil {
		t.Fatalf("Mkdir right: %v", err)
	}
	screen := tcelltest.NewScreen(t, 80, 24)
	app := newTestApp(t, screen, Options{
		CWD:        func() (string, error) { return root, nil },
		Config:     config.Default(),
		StartPaths: []string{left},
	})
	applyNextInterruptEvent(t, app, screen) // async load from the single StartPath

	if got := app.model.Primary.PathString(); got != left {
		t.Fatalf("Primary path = %q, want %q", got, left)
	}
	if got := app.model.Secondary.PathString(); got != root {
		t.Fatalf("Secondary path = %q, want cwd %q", got, root)
	}
	if app.model.ViewMode != ui.ViewBrowser {
		t.Fatalf("ViewMode = %v, want ViewBrowser", app.model.ViewMode)
	}
}

func TestStartPathsQuickPreviewEnablesQuickView(t *testing.T) {
	root := t.TempDir()
	left := filepath.Join(root, "harbor")
	if err := os.Mkdir(left, 0o755); err != nil {
		t.Fatalf("Mkdir left: %v", err)
	}
	screen := tcelltest.NewScreen(t, 80, 24)
	app := newTestApp(t, screen, Options{
		CWD:          func() (string, error) { return root, nil },
		Config:       config.Default(),
		StartPaths:   []string{left},
		QuickPreview: true,
	})

	if !app.model.Inactive.QuickView() {
		t.Fatal("quick view on = false, want true with QuickPreview")
	}
	if app.model.Inactive.Driver != app.model.ActivePanel {
		t.Fatalf("quick view driver = %d, want active panel %d", app.model.Inactive.Driver, app.model.ActivePanel)
	}
}

func TestStartPathsSingleFileOpensFullscreenPreview(t *testing.T) {
	root := t.TempDir()
	file := filepath.Join(root, "walrus.txt")
	if err := os.WriteFile(file, []byte("hello preview\n"), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	screen := tcelltest.NewScreen(t, 80, 24)
	app := newTestApp(t, screen, Options{
		CWD:        func() (string, error) { return root, nil },
		Config:     config.Default(),
		StartPaths: []string{file},
	})

	if app.model.ViewMode != ui.ViewFilePreview {
		t.Fatalf("ViewMode = %v, want ViewFilePreview", app.model.ViewMode)
	}
	if !app.model.FullscreenFilePreview.Open {
		t.Fatal("FullscreenFilePreview.Open = false, want true")
	}
	if got := app.model.FullscreenFilePreview.Path; got != file {
		t.Fatalf("FullscreenFilePreview.Path = %q, want %q", got, file)
	}
	if got := app.model.Primary.PathString(); got != root {
		t.Fatalf("Primary path = %q, want %q", got, root)
	}
	entry, ok := app.model.Primary.CurrentEntry()
	if !ok || entry.Name != "walrus.txt" {
		t.Fatalf("current entry = %+v, want walrus.txt", entry)
	}
}

func TestStartPathsSingleDirtyFileShowsGitDiff(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not in PATH")
	}
	root := t.TempDir()
	runQuickViewGit(t, root, "init")
	runQuickViewGit(t, root, "config", "user.email", "t@example.com")
	runQuickViewGit(t, root, "config", "user.name", "test")

	file := filepath.Join(root, "harbor.txt")
	if err := os.WriteFile(file, []byte("alpha\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runQuickViewGit(t, root, "add", "harbor.txt")
	runQuickViewGit(t, root, "commit", "-m", "init")
	if err := os.WriteFile(file, []byte("bravo\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	screen := tcelltest.NewScreen(t, 80, 24)
	cfg := config.Default()
	cfg.Preview.Mode = config.PreviewModeInternal
	app := newTestApp(t, screen, Options{
		CWD:        func() (string, error) { return root, nil },
		Config:     cfg,
		StartPaths: []string{file},
	})

	if app.model.ViewMode != ui.ViewFilePreview {
		t.Fatalf("ViewMode = %v, want ViewFilePreview", app.model.ViewMode)
	}

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		app.commandsMu.RLock()
		phase := app.model.FullscreenFilePreview.Phase
		isDiff := app.model.FullscreenFilePreview.IsDiff
		errMsg := app.model.FullscreenFilePreview.ErrorMsg
		app.commandsMu.RUnlock()
		if phase == ui.FilePreviewPhaseDone {
			if errMsg != "" {
				t.Fatalf("preview ErrorMsg = %q", errMsg)
			}
			if !isDiff {
				t.Fatal("FullscreenFilePreview.IsDiff = false, want true for CLI open of a dirty git-tracked file")
			}
			return
		}
		// Preview completion posts a PreviewClampPayload interrupt; drain so Done is applied.
		for tcelltest.Pending(screen) {
			ev := tcelltest.Poll(screen)
			if interruptEv, ok := ev.(*tcell.EventInterrupt); ok {
				app.handleInterruptPayload(interruptEv.Data())
			}
		}
		time.Sleep(10 * time.Millisecond)
	}
	app.commandsMu.RLock()
	phase := app.model.FullscreenFilePreview.Phase
	isDiff := app.model.FullscreenFilePreview.IsDiff
	app.commandsMu.RUnlock()
	t.Fatalf("timeout waiting for dirty-file CLI preview; Phase=%v IsDiff=%v", phase, isDiff)
}

func TestStartPathsSingleFileLaunchQuitsOnQ(t *testing.T) {
	root := t.TempDir()
	file := filepath.Join(root, "walrus.txt")
	if err := os.WriteFile(file, []byte("hello preview\n"), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	screen := tcelltest.NewScreen(t, 80, 24)
	app := newTestApp(t, screen, Options{
		CWD:        func() (string, error) { return root, nil },
		Config:     config.Default(),
		StartPaths: []string{file},
	})

	if !app.launchedFileViewer {
		t.Fatal("launchedFileViewer = false, want true after single-file CLI launch")
	}

	quit := app.previewCtrl.HandleFilePreviewViewKey(tcell.NewEventKey(tcell.KeyRune, "q", tcell.ModNone))
	if !quit {
		t.Fatal("HandleFilePreviewViewKey('q') quit = false, want true when launched as a standalone file viewer")
	}
}

func TestStartPathsSingleFileLaunchQuitsOnEsc(t *testing.T) {
	root := t.TempDir()
	file := filepath.Join(root, "walrus.txt")
	if err := os.WriteFile(file, []byte("hello preview\n"), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	screen := tcelltest.NewScreen(t, 80, 24)
	app := newTestApp(t, screen, Options{
		CWD:        func() (string, error) { return root, nil },
		Config:     config.Default(),
		StartPaths: []string{file},
	})

	quit := app.previewCtrl.HandleFilePreviewViewKey(tcell.NewEventKey(tcell.KeyEsc, "", tcell.ModNone))
	if !quit {
		t.Fatal("HandleFilePreviewViewKey(Esc) quit = false, want true when launched as a standalone file viewer")
	}
	if app.model.ViewMode != ui.ViewFilePreview {
		t.Fatalf("ViewMode = %v, want unchanged ViewFilePreview (no filelist to fall back into) when Esc quits", app.model.ViewMode)
	}
}

func TestStartPathsDirectoryLaunchDoesNotSetLaunchedFileViewer(t *testing.T) {
	root := t.TempDir()
	left := filepath.Join(root, "harbor")
	if err := os.Mkdir(left, 0o755); err != nil {
		t.Fatalf("Mkdir left: %v", err)
	}
	screen := tcelltest.NewScreen(t, 80, 24)
	app := newTestApp(t, screen, Options{
		CWD:        func() (string, error) { return root, nil },
		Config:     config.Default(),
		StartPaths: []string{left},
	})

	if app.launchedFileViewer {
		t.Fatal("launchedFileViewer = true, want false after directory-only CLI launch")
	}
}

func TestStartPathsMissingErrors(t *testing.T) {
	root := t.TempDir()
	missing := filepath.Join(root, "missing-falcon")
	screen := tcelltest.NewScreen(t, 80, 24)
	_, err := NewWithOptions(screen, Options{
		CWD:        func() (string, error) { return root, nil },
		Config:     config.Default(),
		StartPaths: []string{missing},
	})
	if err == nil {
		t.Fatal("NewWithOptions: nil error, want missing path error")
	}
	if !strings.Contains(err.Error(), "no such file or directory") {
		t.Fatalf("error = %v, want no such file or directory", err)
	}
}

func TestStartPathsTwoDirectories(t *testing.T) {
	root := t.TempDir()
	left := filepath.Join(root, "orchid")
	right := filepath.Join(root, "pebble")
	if err := os.Mkdir(left, 0o755); err != nil {
		t.Fatalf("Mkdir left: %v", err)
	}
	if err := os.Mkdir(right, 0o755); err != nil {
		t.Fatalf("Mkdir right: %v", err)
	}
	screen := tcelltest.NewScreen(t, 80, 24)
	app := newTestApp(t, screen, Options{
		CWD:        func() (string, error) { return root, nil },
		Config:     config.Default(),
		StartPaths: []string{left, right},
	})
	applyNextInterruptEvent(t, app, screen) // async load, Primary StartPath
	applyNextInterruptEvent(t, app, screen) // async load, Secondary StartPath

	if got := app.model.Primary.PathString(); got != left {
		t.Fatalf("Primary path = %q, want %q", got, left)
	}
	if got := app.model.Secondary.PathString(); got != right {
		t.Fatalf("Secondary path = %q, want %q", got, right)
	}
	if app.model.Inactive.QuickView() {
		t.Fatal("quick view on = true, want false for two directories")
	}
}

func TestStartPathsFileThenDirectoryEnablesQuickViewOnPrimary(t *testing.T) {
	root := t.TempDir()
	leftDir := filepath.Join(root, "canyon")
	rightDir := filepath.Join(root, "delta")
	if err := os.Mkdir(leftDir, 0o755); err != nil {
		t.Fatalf("Mkdir left: %v", err)
	}
	if err := os.Mkdir(rightDir, 0o755); err != nil {
		t.Fatalf("Mkdir right: %v", err)
	}
	file := filepath.Join(leftDir, "cedar.go")
	if err := os.WriteFile(file, []byte("package cedar\n"), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	screen := tcelltest.NewScreen(t, 80, 24)
	app := newTestApp(t, screen, Options{
		CWD:        func() (string, error) { return root, nil },
		Config:     config.Default(),
		StartPaths: []string{file, rightDir},
	})
	applyNextInterruptEvent(t, app, screen) // async load, Primary StartPath (file's dir)
	applyNextInterruptEvent(t, app, screen) // async load, Secondary StartPath

	if got := app.model.Primary.PathString(); got != leftDir {
		t.Fatalf("Primary path = %q, want %q", got, leftDir)
	}
	if got := app.model.Secondary.PathString(); got != rightDir {
		t.Fatalf("Secondary path = %q, want %q", got, rightDir)
	}
	if !app.model.Inactive.QuickView() {
		t.Fatal("quick view on = false, want true")
	}
	if app.model.Inactive.Driver != ui.PrimaryPanel {
		t.Fatalf("quick view driver = %d, want PrimaryPanel", app.model.Inactive.Driver)
	}
	if app.model.ActivePanel != ui.PrimaryPanel {
		t.Fatalf("ActivePanel = %d, want PrimaryPanel", app.model.ActivePanel)
	}
	entry, ok := app.model.Primary.CurrentEntry()
	if !ok || entry.Name != "cedar.go" {
		t.Fatalf("primary current entry = %+v, want cedar.go", entry)
	}
	if app.model.ViewMode != ui.ViewBrowser {
		t.Fatalf("ViewMode = %v, want ViewBrowser (not fullscreen)", app.model.ViewMode)
	}
}

func TestStartPathsDirectoryThenFileEnablesQuickViewOnSecondary(t *testing.T) {
	root := t.TempDir()
	leftDir := filepath.Join(root, "echo")
	rightDir := filepath.Join(root, "fjord")
	if err := os.Mkdir(leftDir, 0o755); err != nil {
		t.Fatalf("Mkdir left: %v", err)
	}
	if err := os.Mkdir(rightDir, 0o755); err != nil {
		t.Fatalf("Mkdir right: %v", err)
	}
	file := filepath.Join(rightDir, "grove.md")
	if err := os.WriteFile(file, []byte("# grove\n"), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	screen := tcelltest.NewScreen(t, 80, 24)
	app := newTestApp(t, screen, Options{
		CWD:        func() (string, error) { return root, nil },
		Config:     config.Default(),
		StartPaths: []string{leftDir, file},
	})
	applyNextInterruptEvent(t, app, screen) // async load, Primary StartPath
	applyNextInterruptEvent(t, app, screen) // async load, Secondary StartPath (file's dir)

	if got := app.model.Primary.PathString(); got != leftDir {
		t.Fatalf("Primary path = %q, want %q", got, leftDir)
	}
	if got := app.model.Secondary.PathString(); got != rightDir {
		t.Fatalf("Secondary path = %q, want %q", got, rightDir)
	}
	if app.model.Inactive.Driver != ui.SecondaryPanel {
		t.Fatalf("quick view driver = %d, want SecondaryPanel", app.model.Inactive.Driver)
	}
	if app.model.ActivePanel != ui.SecondaryPanel {
		t.Fatalf("ActivePanel = %d, want SecondaryPanel", app.model.ActivePanel)
	}
	entry, ok := app.model.Secondary.CurrentEntry()
	if !ok || entry.Name != "grove.md" {
		t.Fatalf("secondary current entry = %+v, want grove.md", entry)
	}
}

func TestStartPathsBothFilesErrors(t *testing.T) {
	root := t.TempDir()
	a := filepath.Join(root, "alpha.txt")
	b := filepath.Join(root, "bravo.txt")
	if err := os.WriteFile(a, []byte("a\n"), 0o644); err != nil {
		t.Fatalf("WriteFile a: %v", err)
	}
	if err := os.WriteFile(b, []byte("b\n"), 0o644); err != nil {
		t.Fatalf("WriteFile b: %v", err)
	}
	screen := tcelltest.NewScreen(t, 80, 24)
	_, err := NewWithOptions(screen, Options{
		CWD:        func() (string, error) { return root, nil },
		Config:     config.Default(),
		StartPaths: []string{a, b},
	})
	if err == nil {
		t.Fatal("NewWithOptions: nil error, want both-files error")
	}
	if !strings.Contains(err.Error(), "both arguments are files") {
		t.Fatalf("error = %v, want both arguments are files", err)
	}
}

func TestResolveStartPathArgsRejectsThree(t *testing.T) {
	_, err := resolveStartPathArgs([]string{"/a", "/b", "/c"}, "")
	if err == nil || !strings.Contains(err.Error(), "too many") {
		t.Fatalf("error = %v, want too many path arguments", err)
	}
}
