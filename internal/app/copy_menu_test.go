package app

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v3"
	"github.com/paranoidi/paras-commander/internal/clipboard"
	"github.com/paranoidi/paras-commander/internal/config"
	"github.com/paranoidi/paras-commander/internal/keymap"
	"github.com/paranoidi/paras-commander/internal/panel"
	"github.com/paranoidi/paras-commander/internal/ui"
)

func testCopyMenuApp(t *testing.T) (*App, string) {
	t.Helper()
	clipboard.Reset()
	t.Cleanup(clipboard.Reset)
	prevWriter := clipboard.OSWriter
	clipboard.OSWriter = func(string) error { return nil }
	t.Cleanup(func() { clipboard.OSWriter = prevWriter })
	dir := t.TempDir()
	filePath := filepath.Join(dir, "meadow.txt")
	writeFile(t, filePath)
	writeFile(t, filepath.Join(dir, "violet.png"))
	if err := os.Mkdir(filepath.Join(dir, "canyon"), 0o755); err != nil {
		t.Fatal(err)
	}
	screen := newScreen(t, 80, 50)
	app := newTestApp(t, screen, Options{
		CWD:    func() (string, error) { return dir, nil },
		Config: config.Default(),
		Paths:  config.Paths{ConfigDir: filepath.Join(dir, "config")},
	})
	app.model.ViewMode = ui.ViewBrowser
	for i := 0; i < app.model.Primary.VisibleEntryCount(); i++ {
		entry, _, ok := app.model.Primary.VisibleEntry(i)
		if ok && entry.Name == "meadow.txt" {
			app.model.Primary.Cursor = i
			break
		}
	}
	return app, filePath
}

func TestOpenCopyMenuShowsCopyActions(t *testing.T) {
	app, _ := testCopyMenuApp(t)
	app.toggleCopyMenu()
	if !app.model.LeaderMenu.Open {
		t.Fatal("expected copy menu open")
	}
	if app.model.LeaderMenu.Kind != ui.LeaderMenuCopy {
		t.Fatal("expected CopyMenu=true")
	}
	if app.model.LeaderMenu.Kind == ui.LeaderMenuUser {
		t.Fatal("expected UserMenu=false")
	}
	if len(app.model.LeaderMenu.Items) != 6 {
		t.Fatalf("items len = %d, want 6", len(app.model.LeaderMenu.Items))
	}
}

func TestCopyMenuFilenameKeyCopiesBasename(t *testing.T) {
	app, _ := testCopyMenuApp(t)
	app.toggleCopyMenu()
	app.handleLeaderMenuKey(tcell.NewEventKey(tcell.KeyRune, "f", tcell.ModNone))
	if app.model.LeaderMenu.Open {
		t.Fatal("copy menu should close after f")
	}
	if got := clipboard.LastSet(); got != "meadow.txt" {
		t.Fatalf("clipboard = %q, want meadow.txt", got)
	}
	if app.model.MessageUrgency != ui.MessageUrgencySuccess {
		t.Fatalf("toast urgency = %v, want success", app.model.MessageUrgency)
	}
}

func TestCopyMenuFileURLKeyCopiesPath(t *testing.T) {
	app, filePath := testCopyMenuApp(t)
	app.toggleCopyMenu()
	app.handleLeaderMenuKey(tcell.NewEventKey(tcell.KeyRune, "c", tcell.ModNone))
	if got := clipboard.LastSet(); got != filePath {
		t.Fatalf("clipboard = %q, want %q", got, filePath)
	}
}

func TestCopyMenuDirURLKeyCopiesParent(t *testing.T) {
	app, filePath := testCopyMenuApp(t)
	app.toggleCopyMenu()
	app.handleLeaderMenuKey(tcell.NewEventKey(tcell.KeyRune, "d", tcell.ModNone))
	wantDir := filepath.Dir(filePath)
	if got := clipboard.LastSet(); got != wantDir {
		t.Fatalf("clipboard = %q, want %q", got, wantDir)
	}
}

func TestCopyMenuNameWithoutExtKey(t *testing.T) {
	app, _ := testCopyMenuApp(t)
	app.toggleCopyMenu()
	app.handleLeaderMenuKey(tcell.NewEventKey(tcell.KeyRune, "n", tcell.ModNone))
	if got := clipboard.LastSet(); got != "meadow" {
		t.Fatalf("clipboard = %q, want meadow", got)
	}
}

func TestQuoteKeyOpensCopyMenu(t *testing.T) {
	app, _ := testCopyMenuApp(t)
	id, ok := app.keys.Global.Lookup(tcell.NewEventKey(tcell.KeyRune, "\"", tcell.ModNone))
	if !ok || id != keymap.ActionAppCopyMenu {
		t.Fatalf("lookup = %q %v, want %q", id, ok, keymap.ActionAppCopyMenu)
	}
	app.dispatchActionLikeKeyboardShortcut(keymap.ActionAppCopyMenu)
	if !app.leaderMenuOpen(ui.LeaderMenuCopy) {
		t.Fatalf("LeaderMenu = %+v, want copy menu open", app.model.LeaderMenu)
	}
}

func TestQuoteKeyTogglesCopyMenuClosed(t *testing.T) {
	app, _ := testCopyMenuApp(t)
	app.toggleCopyMenu()
	if !app.leaderMenuOpen(ui.LeaderMenuCopy) {
		t.Fatal("expected copy menu open")
	}

	quote := tcell.NewEventKey(tcell.KeyRune, "\"", tcell.ModNone)
	_, rendered := app.handleKey(quote)
	if !rendered {
		t.Fatal("second \" should render after closing the copy menu")
	}
	if app.model.LeaderMenu.Open {
		t.Fatal("second \" should close the copy menu")
	}
}

func TestCopyMenuEmptySelectionOnParentRowWarns(t *testing.T) {
	app, _ := testCopyMenuApp(t)
	for i := 0; i < app.model.Primary.VisibleEntryCount(); i++ {
		entry, _, ok := app.model.Primary.VisibleEntry(i)
		if ok && entry.Name == ".." {
			app.model.Primary.Cursor = i
			break
		}
	}
	app.copyToClipboard(keymap.ActionClipboardCopyFilename)
	if app.model.Message == "" {
		t.Fatal("expected warning when copying filename on .. row")
	}
}

func TestCopyToClipboardWarnsWhenClipboardToolUnavailable(t *testing.T) {
	app, _ := testCopyMenuApp(t)
	clipboard.OSWriter = func(string) error { return errors.New("no clipboard tool available") }
	app.copyToClipboard(keymap.ActionClipboardCopyFilename)
	if !strings.Contains(app.model.Message, "Copy failed") {
		t.Fatalf("message = %q, want copy failure wording", app.model.Message)
	}
}

// A selected path outside the listing (kept after navigating away) is stat-ed on a worker before
// the names are copied: the clipboard stays untouched until the result is applied, then holds
// every selected name.
func TestCopyFilenameWaitsForOffListingSelection(t *testing.T) {
	app, listed := testCopyMenuApp(t)
	elsewhere := t.TempDir()
	away := filepath.Join(elsewhere, "harbor.txt")
	writeFile(t, away)
	app.model.Primary.AddSelection(listed)
	app.model.Primary.AddSelection(away)

	app.copyToClipboard(keymap.ActionClipboardCopyFilename)
	if got := clipboard.LastSet(); got != "" {
		t.Fatalf("clipboard = %q before the stat finished, want untouched", got)
	}
	settleFileOpProbe(t, app)
	got := strings.Split(clipboard.LastSet(), "\n") // sorted by full path, so by temp dir
	slices.Sort(got)
	if !slices.Equal(got, []string{"harbor.txt", "meadow.txt"}) {
		t.Fatalf("clipboard names = %q, want both", got)
	}
}

// Reading the copy targets without the selection gate, with a selected path the panel has no entry
// for, yields the unresolved warning and no targets instead of the names the panel does know.
func TestCopyTargetsUnresolvedSelectionWarnsWithoutTargets(t *testing.T) {
	app, listed := testCopyMenuApp(t)
	away := filepath.Join(t.TempDir(), "harbor.txt")
	writeFile(t, away)
	app.model.Primary.AddSelection(listed)
	app.model.Primary.AddSelection(away)

	paths, entries, _, warn, ok := app.copyTargets() // what copyToClipboard reads after the gate
	if ok || warn != ui.UnresolvedSelectionMessage || len(paths) != 0 || len(entries) != 0 {
		t.Fatalf("copyTargets = %v, %v, ok=%v, warn=%q; want no targets and the unresolved warning", paths, entries, ok, warn)
	}
}

func gitMenuItem(app *App) ui.LeaderMenuItem {
	for _, it := range app.model.LeaderMenu.Items {
		if it.Key == 'g' {
			return it
		}
	}
	return ui.LeaderMenuItem{}
}

// testCopyMenuGitApp is testCopyMenuApp with the file moved into a
// subdirectory (the panel's cwd) of a fake git work tree.
func testCopyMenuGitApp(t *testing.T) *App {
	t.Helper()
	clipboard.Reset()
	t.Cleanup(clipboard.Reset)
	prevWriter := clipboard.OSWriter
	clipboard.OSWriter = func(string) error { return nil }
	t.Cleanup(func() { clipboard.OSWriter = prevWriter })
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(root, ".git", "HEAD"))
	sub := filepath.Join(root, "orchard", "lantern")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(sub, "meadow.txt"))
	app := newTestApp(t, newScreen(t, 80, 50), Options{
		CWD:    func() (string, error) { return sub, nil },
		Config: config.Default(),
		Paths:  config.Paths{ConfigDir: filepath.Join(root, "config")},
	})
	app.model.ViewMode = ui.ViewBrowser
	for i := 0; i < app.model.Primary.VisibleEntryCount(); i++ {
		if e, _, ok := app.model.Primary.VisibleEntry(i); ok && e.Name == "meadow.txt" {
			app.model.Primary.Cursor = i
			break
		}
	}
	return app
}

func TestCopyMenuGitRowDisabledOutsideRepo(t *testing.T) {
	app, _ := testCopyMenuApp(t)
	app.toggleCopyMenu()
	it := gitMenuItem(app)
	if it.Key != 'g' || !it.Disabled {
		t.Fatalf("expected disabled g row outside a work tree, got %+v", it)
	}
	app.dispatch(keymap.ActionClipboardGitMenu)
	if app.model.LeaderMenu.CopyGit {
		t.Fatal("git submenu must not open outside a work tree")
	}
}

func TestCopyMenuGitSubmenuInsideRepo(t *testing.T) {
	app := testCopyMenuGitApp(t)
	app.toggleCopyMenu()
	if gitMenuItem(app).Disabled {
		t.Fatal("g row should be enabled inside a work tree")
	}
	app.handleLeaderMenuKey(tcell.NewEventKey(tcell.KeyRune, "g", tcell.ModNone))
	st := app.model.LeaderMenu
	if !st.Open || st.Kind != ui.LeaderMenuCopy || !st.CopyGit || len(st.Items) != 2 {
		t.Fatalf("expected open git submenu with 2 rows, got %+v", st)
	}
	app.handleLeaderMenuKey(tcell.NewEventKey(tcell.KeyRune, "c", tcell.ModNone))
	if got, want := clipboard.LastSet(), filepath.Join("orchard", "lantern", "meadow.txt"); got != want {
		t.Fatalf("clipboard = %q, want %q", got, want)
	}

	app.toggleCopyMenu()
	app.handleLeaderMenuKey(tcell.NewEventKey(tcell.KeyRune, "g", tcell.ModNone))
	app.handleLeaderMenuKey(tcell.NewEventKey(tcell.KeyRune, "d", tcell.ModNone))
	if got, want := clipboard.LastSet(), filepath.Join("orchard", "lantern"); got != want {
		t.Fatalf("clipboard = %q, want %q", got, want)
	}
}

func TestCopyMenuGitSubmenuLeftReturnsToTop(t *testing.T) {
	for _, vi := range []bool{false, true} {
		app := testCopyMenuGitApp(t)
		app.model.ViMotionMode = vi
		app.toggleCopyMenu()
		app.handleLeaderMenuKey(tcell.NewEventKey(tcell.KeyRune, "g", tcell.ModNone))
		ev := tcell.NewEventKey(tcell.KeyLeft, "", tcell.ModNone)
		if vi {
			ev = tcell.NewEventKey(tcell.KeyRune, "h", tcell.ModNone)
		}
		app.handleLeaderMenuKey(ev)
		st := app.model.LeaderMenu
		if !st.Open || st.Kind != ui.LeaderMenuCopy || st.CopyGit || len(st.Items) != 6 {
			t.Fatalf("vi=%v: expected top copy menu, got %+v", vi, st)
		}
	}
}

func TestCopyMenuLeftCloses(t *testing.T) {
	for _, vi := range []bool{false, true} {
		app, _ := testCopyMenuApp(t)
		app.model.ViMotionMode = vi
		app.toggleCopyMenu()
		ev := tcell.NewEventKey(tcell.KeyLeft, "", tcell.ModNone)
		if vi {
			ev = tcell.NewEventKey(tcell.KeyRune, "h", tcell.ModNone)
		}
		app.handleLeaderMenuKey(ev)
		if app.model.LeaderMenu.Open {
			t.Fatalf("vi=%v: copy menu still open after Left", vi)
		}
	}
}

func copyMenuItemByKey(app *App, key rune) ui.LeaderMenuItem {
	for _, it := range app.model.LeaderMenu.Items {
		if it.Key == key {
			return it
		}
	}
	return ui.LeaderMenuItem{}
}

func TestCopyMenuFileContentsBrowserCursor(t *testing.T) {
	app, filePath := testCopyMenuApp(t)
	if err := os.WriteFile(filePath, []byte("lantern harbor\nquiet orchard\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cursorOn := func(name string) {
		t.Helper()
		for i := 0; i < app.model.Primary.VisibleEntryCount(); i++ {
			if e, _, ok := app.model.Primary.VisibleEntry(i); ok && e.Name == name {
				app.model.Primary.Cursor = i
				return
			}
		}
		t.Fatalf("no entry %q", name)
	}
	for _, name := range []string{"canyon", "violet.png"} {
		cursorOn(name)
		app.toggleCopyMenu()
		if !copyMenuItemByKey(app, 'o').Disabled {
			t.Fatalf("file contents row should be dimmed on %s", name)
		}
		app.handleLeaderMenuKey(tcell.NewEventKey(tcell.KeyRune, "o", tcell.ModNone))
		if got := clipboard.LastSet(); got != "" {
			t.Fatalf("clipboard = %q on %s, want empty", got, name)
		}
	}
	cursorOn("meadow.txt")
	app.toggleCopyMenu()
	if copyMenuItemByKey(app, 'o').Disabled {
		t.Fatal("file contents row should be enabled on a text file in the browser")
	}
	app.handleLeaderMenuKey(tcell.NewEventKey(tcell.KeyRune, "o", tcell.ModNone))
	if got := clipboard.LastSet(); got != "lantern harbor\nquiet orchard\n" {
		t.Fatalf("clipboard = %q", got)
	}
	clipboard.Reset()
	t.Cleanup(clipboard.Reset)
}

func TestCopyMenuFileContentsFullscreenTextPreview(t *testing.T) {
	app, filePath := testCopyMenuApp(t)
	if err := os.WriteFile(filePath, []byte("lantern harbor\nquiet orchard\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	app.model.ViewMode = ui.ViewFilePreview
	app.model.FullscreenFilePreview.Path = filePath
	app.toggleCopyMenu()
	if copyMenuItemByKey(app, 'o').Disabled {
		t.Fatal("file contents row should be enabled in fullscreen text preview")
	}
	app.handleLeaderMenuKey(tcell.NewEventKey(tcell.KeyRune, "o", tcell.ModNone))
	if got := clipboard.LastSet(); got != "lantern harbor\nquiet orchard\n" {
		t.Fatalf("clipboard = %q", got)
	}

	clipboard.Reset()
	t.Cleanup(clipboard.Reset)
	if err := os.WriteFile(filePath, []byte("pebble\x00crane"), 0o600); err != nil {
		t.Fatal(err)
	}
	app.copyToClipboard(keymap.ActionClipboardCopyFileContents)
	if got := clipboard.LastSet(); got != "" {
		t.Fatalf("binary file copied: %q", got)
	}
}

// testCopyMenuTreeGitApp lists a plain (non-repo) root in tree layout with a git work tree
// "orchard" expanded under it and the cursor on its file "ember.txt". "willow.txt" sits in the root.
func testCopyMenuTreeGitApp(t *testing.T) (*App, string) {
	t.Helper()
	clipboard.Reset()
	t.Cleanup(clipboard.Reset)
	prevWriter := clipboard.OSWriter
	clipboard.OSWriter = func(string) error { return nil }
	t.Cleanup(func() { clipboard.OSWriter = prevWriter })
	root := t.TempDir()
	repo := filepath.Join(root, "orchard")
	if err := os.MkdirAll(filepath.Join(repo, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(repo, ".git", "HEAD"))
	writeFile(t, filepath.Join(repo, "ember.txt"))
	writeFile(t, filepath.Join(root, "willow.txt"))
	screen := newScreen(t, 80, 50)
	app := newTestApp(t, screen, Options{
		CWD:    func() (string, error) { return root, nil },
		Config: config.Default(),
		Paths:  config.Paths{ConfigDir: filepath.Join(root, "config")},
	})
	app.model.ViewMode = ui.ViewBrowser
	p := &app.model.Primary
	// Directories sort first: the cursor sits on orchard. Child loading is async.
	app.dispatchActionLikeKeyboardShortcut(keymap.ActionPanelToggleTree)
	applyNextInterruptEvent(t, app, screen)
	if p.ListLayout != panel.ListLayoutTree || p.VisibleEntryCount() != 3 {
		t.Fatalf("tree layout=%v rows=%d, want tree with orchard expanded", p.ListLayout, p.VisibleEntryCount())
	}
	selectEntryByName(t, app, "ember.txt")
	return app, root
}

func TestCopyMenuGitTreeCursorInRepoUnderPlainRoot(t *testing.T) {
	app, _ := testCopyMenuTreeGitApp(t)
	app.toggleCopyMenu()
	if gitMenuItem(app).Disabled {
		t.Fatal("g row should be enabled with the cursor inside a repo under a plain root")
	}
	app.handleLeaderMenuKey(tcell.NewEventKey(tcell.KeyRune, "g", tcell.ModNone))
	app.handleLeaderMenuKey(tcell.NewEventKey(tcell.KeyRune, "c", tcell.ModNone))
	if got, want := clipboard.LastSet(), "ember.txt"; got != want {
		t.Fatalf("git file path = %q, want %q", got, want)
	}
	app.toggleCopyMenu()
	app.handleLeaderMenuKey(tcell.NewEventKey(tcell.KeyRune, "g", tcell.ModNone))
	app.handleLeaderMenuKey(tcell.NewEventKey(tcell.KeyRune, "d", tcell.ModNone))
	if got, want := clipboard.LastSet(), "."; got != want {
		t.Fatalf("git dir path = %q, want %q", got, want)
	}
}

func TestCopyMenuGitSelectionAcrossFolders(t *testing.T) {
	app, root := testCopyMenuTreeGitApp(t)
	// A tagged file outside any repo is skipped; the one in the repo is relative to its work tree.
	app.model.Primary.SelectedPaths = map[string]bool{
		filepath.Join(root, "orchard", "ember.txt"): true,
		filepath.Join(root, "willow.txt"):           true,
	}
	app.toggleCopyMenu()
	app.handleLeaderMenuKey(tcell.NewEventKey(tcell.KeyRune, "g", tcell.ModNone))
	app.handleLeaderMenuKey(tcell.NewEventKey(tcell.KeyRune, "c", tcell.ModNone))
	if got, want := clipboard.LastSet(), "ember.txt"; got != want {
		t.Fatalf("git file path = %q, want %q", got, want)
	}
	// Only outside the repo: refused.
	clipboard.Reset()
	t.Cleanup(clipboard.Reset)
	app.model.Primary.SelectedPaths = map[string]bool{filepath.Join(root, "willow.txt"): true}
	app.toggleCopyMenu()
	if !gitMenuItem(app).Disabled {
		t.Fatal("g row should be disabled when no target is in a work tree")
	}
}

// TestSingleCopyTargetKeepsIndexLocation: the directory of a fileindex path (plain or tag view) is
// a fileindex path, not the path/filepath mangling "fileindex:/meadow".
func TestSingleCopyTargetKeepsIndexLocation(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ path, dir string }{
		{"/meadow/orchard.txt", "/meadow"},
		{"fileindex:///meadow/orchard.txt", "fileindex:///meadow"},
		{"fileindex(clover):///meadow/orchard.txt", "fileindex(clover):///meadow"},
		{"fileindex@(clover):///meadow//orchard/lantern.txt", "fileindex@(clover):///meadow//orchard"},
	} {
		paths, entries, dir := singleCopyTarget(tc.path)
		if len(paths) != 1 || paths[0] != tc.path || len(entries) != 1 || entries[0].Name != filepath.Base(tc.path) || dir != tc.dir {
			t.Errorf("singleCopyTarget(%q) = %v, %v, %q; want dir %q", tc.path, paths, entries, dir, tc.dir)
		}
	}
}
