package app

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v3"
	"github.com/paranoidi/paras-commander/internal/keymap"
	"github.com/paranoidi/paras-commander/internal/panel"
	"github.com/paranoidi/paras-commander/internal/ui"
	"github.com/paranoidi/paras-commander/internal/ui/dialog"
	"github.com/paranoidi/paras-commander/internal/ui/dialog/dlg"
)

func TestFilePanelPlusMinusStarSelectionShortcuts(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "a.txt"))

	screen := newScreen(t, 80, 24)
	app := newApp(t, screen, dir)

	t.Run("minus opens unselect dialog without quick filter", func(t *testing.T) {
		if quit, _ := app.handleKey(tcell.NewEventKey(tcell.KeyRune, "-", tcell.ModNone)); quit {
			t.Fatal("handleKey('-') quit = true")
		}
		if !app.model.GroupSelect.Open || app.model.GroupSelect.Mode != "unselect" {
			t.Fatalf("want unselect group dialog, got %+v", app.model.GroupSelect)
		}
		f := app.focusedPanel().Filter
		if f.Active || f.Editing || f.Query != "" {
			t.Fatalf("quick filter should stay off, got %+v", f)
		}
		app.handleKey(tcell.NewEventKey(tcell.KeyEsc, "", tcell.ModNone))
		if app.model.GroupSelect.Open {
			t.Fatal("dialog should close on Esc")
		}
	})

	t.Run("plus opens select dialog with or without shift", func(t *testing.T) {
		for _, ev := range []*tcell.EventKey{
			tcell.NewEventKey(tcell.KeyRune, "+", tcell.ModNone),
			tcell.NewEventKey(tcell.KeyRune, "+", tcell.ModShift),
		} {
			if quit, _ := app.handleKey(ev); quit {
				t.Fatalf("handleKey(%+v) quit", ev)
			}
			if !app.model.GroupSelect.Open || app.model.GroupSelect.Mode != "select" {
				t.Fatalf("ev %+v: want select dialog, got %+v", ev, app.model.GroupSelect)
			}
			app.handleKey(tcell.NewEventKey(tcell.KeyEsc, "", tcell.ModNone))
		}
	})

	t.Run("star inverts selection", func(t *testing.T) {
		if quit, _ := app.handleKey(tcell.NewEventKey(tcell.KeyRune, "*", tcell.ModShift)); quit {
			t.Fatal("handleKey('*') quit = true")
		}
		if !strings.Contains(app.model.Message, "Selection inverted") {
			t.Fatalf("status message = %q, want selection inverted", app.model.Message)
		}
		f := app.focusedPanel().Filter
		if f.Active || f.Editing {
			t.Fatalf("invert must not open quick filter, got %+v", f)
		}
	})
}

func TestGroupSelectPatternCtrlLAndWordNav(t *testing.T) {
	dir := t.TempDir()
	screen := newScreen(t, 80, 24)
	app := newApp(t, screen, dir)
	app.openGroupSelect("select", "panel")

	for _, r := range "ab cd" {
		app.handleGroupSelectKey(tcell.NewEventKey(tcell.KeyRune, string(r), tcell.ModNone))
	}
	gs := &app.model.GroupSelect
	if gs.Text != "ab cd" || gs.TextCursor != 5 {
		t.Fatalf("after type: text=%q cursor=%d", gs.Text, gs.TextCursor)
	}

	app.handleGroupSelectKey(tcell.NewEventKey(tcell.KeyRune, "b", tcell.ModAlt))
	if gs.TextCursor != 3 {
		t.Fatalf("after Alt+b: cursor=%d want 3", gs.TextCursor)
	}

	app.handleGroupSelectKey(tcell.NewEventKey(tcell.KeyCtrlL, "", tcell.ModNone))
	if gs.Text != "" || gs.TextCursor != 0 || gs.TextScroll != 0 {
		t.Fatalf("after Ctrl+L: text=%q cursor=%d scroll=%d", gs.Text, gs.TextCursor, gs.TextScroll)
	}
}

func TestGroupSelectEnterOnPatternInputConfirms(t *testing.T) {
	dir := t.TempDir()
	foo := filepath.Join(dir, "foo.txt")
	bar := filepath.Join(dir, "bar.txt")
	writeFile(t, foo)
	writeFile(t, bar)
	screen := newScreen(t, 80, 24)
	app := newApp(t, screen, dir)
	app.openGroupSelect("select", "panel")
	for _, r := range "*.txt" {
		app.handleKey(tcell.NewEventKey(tcell.KeyRune, string(r), tcell.ModNone))
	}
	if app.model.GroupSelect.Focus != dialog.PatternInput {
		t.Fatalf("focus = %q, want %q (pattern input)", app.model.GroupSelect.Focus, dialog.PatternInput)
	}
	app.handleKey(tcell.NewEventKey(tcell.KeyEnter, "", tcell.ModNone))
	if app.model.GroupSelect.Open {
		t.Fatal("Enter on pattern input should close dialog")
	}
	p := app.focusedPanel()
	if p.SelectedPaths == nil || !p.SelectedPaths[foo] || !p.SelectedPaths[bar] {
		t.Fatalf("selection after Enter = %v, want foo.txt and bar.txt", p.SelectedPaths)
	}
}

func TestGroupSelectPlainTypingDoesNotTriggerShortcuts(t *testing.T) {
	dir := t.TempDir()
	screen := newScreen(t, 80, 24)
	app := newApp(t, screen, dir)
	app.openGroupSelect("select", "panel")

	for _, r := range "focus" {
		app.handleGroupSelectKey(tcell.NewEventKey(tcell.KeyRune, string(r), tcell.ModNone))
	}
	if got := app.model.GroupSelect.Text; got != "focus" {
		t.Fatalf("pattern = %q, want focus", got)
	}
	if app.model.GroupSelect.Scope != panel.ScopeBoth || app.model.GroupSelect.CaseSensitive || app.model.GroupSelect.PatternMode != panel.GroupPatternSimple {
		t.Fatalf("checkbox/mode state changed unexpectedly: %+v", app.model.GroupSelect)
	}

	app.handleGroupSelectKey(tcell.NewEventKey(tcell.KeyRune, "F", tcell.ModShift))
	if got := app.model.GroupSelect.Text; got != "focusF" {
		t.Fatalf("pattern after shifted letter = %q, want focusF", got)
	}

	app.handleGroupSelectKey(tcell.NewEventKey(tcell.KeyRune, "h", tcell.ModAlt))
	if app.model.GroupSelect.Scope != panel.ScopeBoth || app.model.GroupSelect.Focus != dialog.PatternInput {
		t.Fatalf("Alt+H should pick the Both scope and keep pattern focus; got Scope=%v focus=%q",
			app.model.GroupSelect.Scope, app.model.GroupSelect.Focus)
	}
	app.handleGroupSelectKey(tcell.NewEventKey(tcell.KeyRune, "x", tcell.ModNone))
	if got := app.model.GroupSelect.Text; got != "focusFx" {
		t.Fatalf("pattern after Alt+H then typing = %q, want focusFx", got)
	}
}

func TestGroupSelectModeShortcutKeepsPatternFocus(t *testing.T) {
	dir := t.TempDir()
	screen := newScreen(t, 80, 24)
	app := newApp(t, screen, dir)
	app.openGroupSelect("select", "panel")

	for _, r := range "foo" {
		app.handleGroupSelectKey(tcell.NewEventKey(tcell.KeyRune, string(r), tcell.ModNone))
	}
	gs := &app.model.GroupSelect
	if gs.Focus != dialog.PatternInput {
		t.Fatalf("focus = %q, want pattern", gs.Focus)
	}

	app.handleGroupSelectKey(tcell.NewEventKey(tcell.KeyRune, "r", tcell.ModAlt))
	if gs.PatternMode != panel.GroupPatternRegex {
		t.Fatalf("mode = %v, want regex", gs.PatternMode)
	}
	if gs.Text != "foo" || gs.Focus != dialog.PatternInput {
		t.Fatalf("after Alt+R: text=%q focus=%q", gs.Text, gs.Focus)
	}

	app.handleGroupSelectKey(tcell.NewEventKey(tcell.KeyRune, "l", tcell.ModAlt))
	if gs.PatternMode != panel.GroupPatternSimple {
		t.Fatalf("mode = %v, want simple", gs.PatternMode)
	}
}

func TestGroupSelectInvalidRegexBlocksOK(t *testing.T) {
	dir := t.TempDir()
	screen := newScreen(t, 80, 24)
	app := newApp(t, screen, dir)
	app.openGroupSelect("select", "panel")

	app.handleGroupSelectKey(tcell.NewEventKey(tcell.KeyRune, "r", tcell.ModAlt))
	for _, r := range "[" {
		app.handleGroupSelectKey(tcell.NewEventKey(tcell.KeyRune, string(r), tcell.ModNone))
	}
	app.handleGroupSelectKey(tcell.NewEventKey(tcell.KeyEnter, "", tcell.ModNone))
	if !app.model.GroupSelect.Open {
		t.Fatal("invalid regex should keep dialog open")
	}
}

func TestGroupSelectCheckboxFocusNavigation(t *testing.T) {
	dir := t.TempDir()
	screen := newScreen(t, 80, 24)
	app := newApp(t, screen, dir)
	app.openGroupSelect("select", "panel")

	gs := &app.model.GroupSelect
	app.handleGroupSelectKey(tcell.NewEventKey(tcell.KeyDown, "", tcell.ModNone)) // pattern -> both
	if gs.Focus != dialog.PatternScopeBoth {
		t.Fatalf("after Down from pattern: focus = %q, want both scope", gs.Focus)
	}

	app.handleGroupSelectKey(tcell.NewEventKey(tcell.KeyDown, "", tcell.ModNone)) // both -> case
	if gs.Focus != dialog.PatternCase {
		t.Fatalf("after Down from both: focus = %q, want case sensitive", gs.Focus)
	}

	app.handleGroupSelectKey(tcell.NewEventKey(tcell.KeyUp, "", tcell.ModNone)) // case -> both
	if gs.Focus != dialog.PatternScopeBoth {
		t.Fatalf("after Up from case: focus = %q, want both scope", gs.Focus)
	}

	app.handleGroupSelectKey(tcell.NewEventKey(tcell.KeyRight, "", tcell.ModNone)) // both -> files
	if gs.Focus != dialog.PatternScopeFiles {
		t.Fatalf("after Right from both: focus = %q, want files scope", gs.Focus)
	}
}

func setupSelectedStripFocusTest(t *testing.T) (*App, *panel.State) {
	t.Helper()
	root := t.TempDir()
	alpha := filepath.Join(root, "alpha")
	beta := filepath.Join(root, "beta")
	if err := os.Mkdir(alpha, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(beta, 0o755); err != nil {
		t.Fatal(err)
	}
	screen := newScreen(t, 80, 24)
	app := newApp(t, screen, root)
	app.model.ActivePanel = ui.PrimaryPanel
	app.model.ActiveSubFocus = ui.SubFocusFileList
	left := app.panelByID(ui.PrimaryPanel)
	selectPanelEntryByName(t, left, "beta")
	if selected, _ := left.ToggleSelection(); !selected {
		t.Fatal("toggle selection on beta")
	}
	selectPanelEntryByName(t, left, "alpha")
	if err := left.NavigateTo(alpha, "", 20); err != nil {
		t.Fatalf("NavigateTo alpha: %v", err)
	}
	applyNextInterruptEvent(t, app, screen) // async load, Primary enters alpha
	if left.SelectedStripCount() == 0 {
		t.Fatal("expected selected strip to list beta while cwd is alpha")
	}
	app.model.ActiveSubFocus = ui.SubFocusSelectedStrip
	return app, left
}

func TestViMotionHJKLSelectedStripWhenFocused(t *testing.T) {
	app, left := setupSelectedStripFocusTest(t)
	root := filepath.Dir(left.Path.String())
	gamma := filepath.Join(root, "gamma")
	if err := os.Mkdir(gamma, 0o755); err != nil {
		t.Fatal(err)
	}
	left.BulkAddSelections([]string{gamma}, nil)
	if left.SelectedStripCount() < 2 {
		t.Fatalf("need at least 2 strip rows, got %d", left.SelectedStripCount())
	}
	left.Strip.Cursor = 0

	app.model.ViMotionMode = true
	app.handleKey(tcell.NewEventKey(tcell.KeyRune, "j", tcell.ModNone))
	if left.Strip.Cursor != 1 {
		t.Fatalf("'j' with vi-motion on: strip cursor = %d, want 1", left.Strip.Cursor)
	}
	if left.Strip.Filter.Active || left.Strip.Filter.Editing || left.Strip.Filter.Query != "" {
		t.Fatalf("'j' with vi-motion on must not open strip filter, got %+v", left.Strip.Filter)
	}

	app.handleKey(tcell.NewEventKey(tcell.KeyRune, "k", tcell.ModNone))
	if left.Strip.Cursor != 0 {
		t.Fatalf("'k' with vi-motion on: strip cursor = %d, want 0", left.Strip.Cursor)
	}
}

func TestViMotionToggleWhileSelectedStripFocused(t *testing.T) {
	app, _ := setupSelectedStripFocusTest(t)
	if app.model.ViMotionMode {
		t.Fatal("ViMotionMode should start false")
	}
	if quit, _ := app.handleKey(tcell.NewEventKey(tcell.KeyRune, "`", tcell.ModNone)); quit {
		t.Fatal("handleKey(`) quit = true, want false")
	}
	if !app.model.ViMotionMode {
		t.Fatal("` with selected strip focused should toggle ViMotionMode on")
	}
	if app.model.ActiveSubFocus != ui.SubFocusSelectedStrip {
		t.Fatalf("ActiveSubFocus = %d, want selected strip", app.model.ActiveSubFocus)
	}
	app.handleKey(tcell.NewEventKey(tcell.KeyRune, "`", tcell.ModNone))
	if app.model.ViMotionMode {
		t.Fatal("second ` should toggle ViMotionMode back off")
	}
	if app.model.ActiveSubFocus != ui.SubFocusSelectedStrip {
		t.Fatalf("ActiveSubFocus = %d, want selected strip after toggle off", app.model.ActiveSubFocus)
	}
}

func TestActiveFooterKeysSelectedStripFocused(t *testing.T) {
	app, _ := setupSelectedStripFocusTest(t)
	want := app.selectedStripFooterKeys(false)
	got := app.activeFooterKeys()
	if len(got) != len(want) {
		t.Fatalf("footer len = %d, want %d: got %+v", len(got), len(want), got)
	}
	for i := range want {
		if got[i].Key != want[i].Key || got[i].KeyLabel != want[i].KeyLabel || got[i].Hint != want[i].Hint {
			t.Fatalf("footer key %d = %+v, want %+v", i, got[i], want[i])
		}
	}
	var sawView, sawEdit bool
	for _, fk := range got {
		if fk.Key == tcell.KeyEsc || fk.Key == tcell.KeyF9 {
			t.Fatalf("strip footer must not list Esc/F9, got %+v", got)
		}
		if fk.Key == tcell.KeyF3 && fk.Hint == "View" {
			sawView = true
		}
		if fk.Key == tcell.KeyF4 && fk.Hint == "Edit" {
			sawEdit = true
		}
	}
	if !sawView || !sawEdit {
		t.Fatalf("strip footer must list F3 View and F4 Edit, got %+v", got)
	}
}

func TestSelectedStripClearSelectionViaBinding(t *testing.T) {
	app, left := setupSelectedStripFocusTest(t)
	app.dispatch(keymap.ActionPanelClearSelection)
	if len(left.SelectedPaths) != 0 {
		t.Fatalf("SelectedPaths len = %d, want 0", len(left.SelectedPaths))
	}
	if left.SelectedStripCount() != 0 {
		t.Fatalf("SelectedStripCount = %d, want 0", left.SelectedStripCount())
	}
	if app.model.ActiveSubFocus != ui.SubFocusFileList {
		t.Fatalf("ActiveSubFocus = %d, want file list", app.model.ActiveSubFocus)
	}
	if !strings.Contains(app.model.Message, "Selection cleared") {
		t.Fatalf("message = %q, want Selection cleared", app.model.Message)
	}
}

// setupSelectedStripFileFocusTest marks a file in one directory, then navigates elsewhere
// so the selected strip lists that file and keyboard focus is on the strip.
func setupSelectedStripFileFocusTest(t *testing.T) (*App, string) {
	t.Helper()
	root := t.TempDir()
	harbor := filepath.Join(root, "harbor")
	meadow := filepath.Join(root, "meadow")
	if err := os.Mkdir(harbor, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(meadow, 0o755); err != nil {
		t.Fatal(err)
	}
	filePath := filepath.Join(harbor, "willow.txt")
	writeFile(t, filePath)
	screen := newScreen(t, 80, 24)
	app := newApp(t, screen, root)
	app.model.ActivePanel = ui.PrimaryPanel
	app.model.ActiveSubFocus = ui.SubFocusFileList
	left := app.panelByID(ui.PrimaryPanel)
	if err := left.NavigateTo(harbor, "", 20); err != nil {
		t.Fatalf("NavigateTo harbor: %v", err)
	}
	applyNextInterruptEvent(t, app, screen) // async load, Primary enters harbor
	selectPanelEntryByName(t, left, "willow.txt")
	if selected, _ := left.ToggleSelection(); !selected {
		t.Fatal("toggle selection on willow.txt")
	}
	if err := left.NavigateTo(meadow, "", 20); err != nil {
		t.Fatalf("NavigateTo meadow: %v", err)
	}
	applyNextInterruptEvent(t, app, screen) // async load, Primary enters meadow
	if left.SelectedStripCount() == 0 {
		t.Fatal("expected selected strip to list willow.txt while cwd is meadow")
	}
	app.model.ActiveSubFocus = ui.SubFocusSelectedStrip
	left.Strip.Cursor = 0
	return app, filePath
}

func TestSelectedStripFileEditViaF4(t *testing.T) {
	app, filePath := setupSelectedStripFileFocusTest(t)
	var edited string
	app.runExternalEditor = func(_ context.Context, path string, _ bool) error {
		edited = path
		return nil
	}

	app.dispatch(keymap.ActionFileEdit)
	if edited != filePath {
		t.Fatalf("edited = %q, want strip file %q", edited, filePath)
	}
	if app.model.ActiveSubFocus != ui.SubFocusSelectedStrip {
		t.Fatalf("ActiveSubFocus = %d, want selected strip", app.model.ActiveSubFocus)
	}
}

func TestSelectedStripFileViewViaF3(t *testing.T) {
	app, filePath := setupSelectedStripFileFocusTest(t)
	app.dispatch(keymap.ActionFileView)
	if app.model.ViewMode != ui.ViewFilePreview {
		t.Fatalf("ViewMode = %v, want ViewFilePreview", app.model.ViewMode)
	}
	if !app.model.FullscreenFilePreview.Open {
		t.Fatal("fullscreen preview not open")
	}
	if app.model.FullscreenFilePreview.Path != filePath {
		t.Fatalf("preview path = %q, want strip file %q", app.model.FullscreenFilePreview.Path, filePath)
	}
}

func TestSelectedStripLeaderMenuParentDirs(t *testing.T) {
	app, left := setupSelectedStripFocusTest(t)
	root := filepath.Dir(left.Path.String())

	app.handleKey(tcell.NewEventKey(tcell.KeyRune, ":", tcell.ModNone))
	if !app.model.LeaderMenu.Open {
		t.Fatal("':' with selected strip focused should open the strip menu")
	}
	foundParent, foundOpen := false, false
	for _, it := range app.model.LeaderMenu.Items {
		foundParent = foundParent || (it.Key == 'p' && it.Label == "Select parent dirs")
		foundOpen = foundOpen || it.GroupTitle == "Navigation"
	}
	if !foundParent || foundOpen {
		t.Fatalf("items = %+v, want strip-scoped entries", app.model.LeaderMenu.Items)
	}

	app.handleLeaderMenuKey(tcell.NewEventKey(tcell.KeyRune, "p", tcell.ModNone))
	if got, _ := left.SelectedPathAtStripIndex(0); got != root {
		t.Fatalf("strip path after p = %q, want %q", got, root)
	}
}

func TestViMotionSelectedStripLeaderLetters(t *testing.T) {
	app, left := setupSelectedStripFocusTest(t)
	root := filepath.Dir(left.Path.String())
	app.model.ViMotionMode = true

	got := app.activeFooterKeys()
	labels := map[string]bool{}
	for _, fk := range got {
		labels[fk.KeyLabel] = true
	}
	for _, want := range []string{"p", "v", "e", "q", "?"} {
		if !labels[want] {
			t.Fatalf("footer labels = %v, missing %q", labels, want)
		}
	}

	app.handleKey(tcell.NewEventKey(tcell.KeyRune, "p", tcell.ModNone))
	if p, _ := left.SelectedPathAtStripIndex(0); p != root {
		t.Fatalf("strip path after p = %q, want %q", p, root)
	}
}

func TestViMotionSelectedStripCopyLetter(t *testing.T) {
	app, _ := setupSelectedStripFocusTest(t)
	app.model.ViMotionMode = true
	app.handleKey(tcell.NewEventKey(tcell.KeyRune, "c", tcell.ModNone))
	settleFileOpProbe(t, app)
	if !app.model.TransferDialog.Open {
		t.Fatal("c with selected strip focused in vi-mode should open the copy dialog")
	}
}

func TestGroupSelectTypeMnemonicKeepsPatternFocus(t *testing.T) {
	dir := t.TempDir()
	screen := newScreen(t, 80, 24)
	app := newApp(t, screen, dir)
	app.openGroupSelect("select", "panel")

	gs := &app.model.GroupSelect
	app.handleGroupSelectKey(tcell.NewEventKey(tcell.KeyRune, "v", tcell.ModAlt))
	if !gs.Types[dialog.FilterTypeVideos] || gs.Focus != dialog.PatternInput {
		t.Fatalf("Alt+V: Types=%v focus=%q, want Videos checked and pattern focus", gs.Types, gs.Focus)
	}
	if app.groupSelectEmpty() {
		t.Fatal("a checked type with an empty pattern is not empty")
	}
	app.handleGroupSelectKey(tcell.NewEventKey(tcell.KeyRune, "d", tcell.ModAlt))
	if gs.Scope != panel.ScopeDirs {
		t.Fatal("Alt+D should select the Dirs scope")
	}
	if !app.groupSelectEmpty() {
		t.Fatal("types are ignored with the Dirs scope, so the empty pattern is empty")
	}
}

func TestGroupSelectScopeDirsDisablesTypes(t *testing.T) {
	app := newApp(t, newScreen(t, 80, 24), t.TempDir())
	gs := &dialog.GroupSelectState{Scope: panel.ScopeDirs, Text: "*"}
	gs.Types[0] = true
	if gs.Apply(dlg.Event{ID: dialog.PatternTypeID(1)}) || gs.Types[1] {
		t.Fatal("type toggle must be a no-op with the Dirs scope")
	}
	if spec := app.groupSelectSpec(gs, gs.Scope); spec.Types != nil || spec.TypeLabel != "" {
		t.Fatalf("spec types = %v %q, want ignored", spec.Types, spec.TypeLabel)
	}
	if !gs.Apply(dlg.Event{ID: dialog.PatternScopeFiles}) || gs.Scope != panel.ScopeFiles {
		t.Fatal("Files radio must switch the scope away from Dirs")
	}
	if spec := app.groupSelectSpec(gs, gs.Scope); spec.Types == nil {
		t.Fatal("checked type must apply again once the scope is not Dirs")
	}
}

func TestGroupSelectGhostExtensionPrefill(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "lantern.stl"))
	writeFile(t, filepath.Join(dir, "meadow"))
	screen := newScreen(t, 80, 24)
	app := newApp(t, screen, dir)
	gs := &app.model.GroupSelect
	open := func(name string) {
		t.Helper()
		if !app.focusedPanel().SelectVisibleEntry(name) {
			t.Fatalf("no entry %q", name)
		}
		app.openGroupSelect("select", "panel")
	}

	open("lantern.stl")
	if gs.Text != "*.stl" || !gs.PrefillPending || gs.TextCursor != 5 {
		t.Fatalf("on open: text=%q pending=%v cursor=%d", gs.Text, gs.PrefillPending, gs.TextCursor)
	}
	app.handleGroupSelectKey(tcell.NewEventKey(tcell.KeyRune, "x", tcell.ModNone))
	if gs.Text != "x" || gs.PrefillPending {
		t.Fatalf("after typing: text=%q pending=%v", gs.Text, gs.PrefillPending)
	}
	app.closeGroupSelect()

	open("lantern.stl")
	app.handleGroupSelectKey(tcell.NewEventKey(tcell.KeyBackspace, "", tcell.ModNone))
	if gs.Text != "*.st" || gs.PrefillPending {
		t.Fatalf("after backspace: text=%q pending=%v", gs.Text, gs.PrefillPending)
	}
	app.closeGroupSelect()

	open("meadow")
	if gs.Text != "" || gs.PrefillPending {
		t.Fatalf("extensionless: text=%q pending=%v", gs.Text, gs.PrefillPending)
	}
}

func TestFilterDialogGhostExtensionPrefill(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "lantern.stl"))
	screen := newScreen(t, 80, 24)
	app := newApp(t, screen, dir)
	if !app.focusedPanel().SelectVisibleEntry("lantern.stl") {
		t.Fatal("no entry lantern.stl")
	}
	app.dialogCtrl.OpenFilterDialog()
	fd := &app.model.FilterDialog
	if fd.Text != "*.stl" || !fd.PrefillPending {
		t.Fatalf("on open: text=%q pending=%v", fd.Text, fd.PrefillPending)
	}
	app.dialogCtrl.HandleFilterDialogKey(tcell.NewEventKey(tcell.KeyRune, "q", tcell.ModNone))
	if fd.Text != "q" || fd.PrefillPending {
		t.Fatalf("after typing: text=%q pending=%v", fd.Text, fd.PrefillPending)
	}
}

func TestSelectedStripToggleTreeAction(t *testing.T) {
	app, left := setupSelectedStripFocusTest(t)
	altT := func() { app.handleKey(tcell.NewEventKey(tcell.KeyRune, "t", tcell.ModAlt)) }
	altT()
	if !left.Strip.Tree || !app.model.Secondary.Strip.Tree || !app.model.SelectedStripTree() {
		t.Fatal("M-t in the focused strip must enable tree mode on both panels")
	}
	// cwd alpha, selection ../beta: a ".." folder row plus the selected entry.
	rows := left.SelectedStripRows()
	if len(rows) != 2 || !rows[0].Group || rows[0].Display != ".." || rows[1].Group {
		t.Fatalf("tree rows = %+v", rows)
	}
	app.render() // tree rows must render without panicking
	altT()
	if left.Strip.Tree || left.SelectedStripCount() != 1 {
		t.Fatalf("second M-t: tree %v rows %d, want flat with one row", left.Strip.Tree, left.SelectedStripCount())
	}
	var sawTree bool
	for _, fk := range app.activeFooterKeys() {
		sawTree = sawTree || fk.Hint == "Tree"
	}
	if !sawTree {
		t.Fatal("strip footer lacks the Tree entry")
	}
}

func TestSelectedStripShiftArrowsOpenInPanels(t *testing.T) {
	app, left := setupSelectedStripFocusTest(t)
	screen := app.screen
	cursorName := func(p *panel.State) string { e, _ := p.CurrentEntry(); return e.Name }
	alpha := left.Path
	root := alpha.Parent()
	right := app.panelByID(ui.SecondaryPanel)
	if err := right.NavigateTo(alpha.String(), "", 20); err != nil {
		t.Fatal(err)
	}
	applyNextInterruptEvent(t, app, screen)

	app.handleKey(tcell.NewEventKey(tcell.KeyRight, "", tcell.ModShift))
	applyNextInterruptEvent(t, app, screen)
	if !right.Path.Equal(root) || cursorName(right) != "beta" {
		t.Fatalf("S-right: inactive panel at %s on %q, want %s on beta", right.Path, cursorName(right), root)
	}
	if !left.Path.Equal(alpha) || app.model.ActiveSubFocus != ui.SubFocusSelectedStrip {
		t.Fatalf("S-right moved the active panel (%s) or strip focus (%v)", left.Path, app.model.ActiveSubFocus)
	}

	app.handleKey(tcell.NewEventKey(tcell.KeyLeft, "", tcell.ModShift))
	applyNextInterruptEvent(t, app, screen)
	if !left.Path.Equal(root) || cursorName(left) != "beta" {
		t.Fatalf("S-left: active panel at %s on %q, want %s on beta", left.Path, cursorName(left), root)
	}
}

// TestSelectedStripFooterKeys pins the [selected] F-keys of the focused Selected strip: F7 runs
// panel.open-selected-root (in place of file.mkdir) and F2 / C-p panel.select-parent-dirs (in place
// of the user menu and duplicate). The footer reads "F7 Go to root" / "F2 Parent dirs", or the
// global C-M-g and the strip's C-p with prefer_function_keys off.
func TestSelectedStripFooterKeys(t *testing.T) {
	app, left := setupSelectedStripFocusTest(t)
	root := filepath.Dir(left.Path.String())
	for _, tc := range []struct {
		ev   *tcell.EventKey
		want string
	}{
		{tcell.NewEventKey(tcell.KeyF7, "", tcell.ModNone), keymap.ActionPanelOpenSelectedRoot},
		{tcell.NewEventKey(tcell.KeyF2, "", tcell.ModNone), keymap.ActionPanelSelectParentDirs},
		{tcell.NewEventKey(tcell.KeyCtrlP, "", tcell.ModCtrl), keymap.ActionPanelSelectParentDirs},
	} {
		if got := app.actionFromKeyEvent(tc.ev); got != tc.want {
			t.Fatalf("%s in the strip = %q, want %q", tc.ev.Name(), got, tc.want)
		}
	}
	labels := func() map[string]string {
		out := map[string]string{}
		for _, fk := range app.preferAltFooterKeys(app.activeFooterKeys()) {
			out[fk.Hint] = fk.KeyLabel
		}
		return out
	}
	if got := labels(); got["Go to root"] != "F7" || got["Parent dirs"] != "F2" {
		t.Fatalf("footer keys = %v, want F7 Go to root and F2 Parent dirs", got)
	}
	keymap.SetPreferFunctionKeys(false)
	t.Cleanup(func() { keymap.SetPreferFunctionKeys(true) })
	if got := labels(); got["Go to root"] != "C-M-g" || got["Parent dirs"] != "C-p" {
		t.Fatalf("footer keys with prefer_function_keys off = %v, want C-M-g Go to root and C-p Parent dirs", got)
	}
	if quit, _ := app.handleKey(tcell.NewEventKey(tcell.KeyF7, "", tcell.ModNone)); quit {
		t.Fatal("unexpected quit")
	}
	applyNextInterruptEvent(t, app, app.screen)
	if got := left.Path.String(); got != root {
		t.Fatalf("panel path = %q, want common root %q", got, root)
	}
}
