package app

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v3"
	"github.com/paranoidi/paras-commander/internal/config"
	"github.com/paranoidi/paras-commander/internal/keymap"
	"github.com/paranoidi/paras-commander/internal/theme"
	"github.com/paranoidi/paras-commander/internal/ui"
	"github.com/paranoidi/paras-commander/internal/ui/dialog"
	"github.com/paranoidi/paras-commander/internal/ui/menu"

	"github.com/paranoidi/paras-commander/internal/tcellshim"
)

func testLeaderMenuApp(t *testing.T) *App {
	t.Helper()
	dir := t.TempDir()
	screen := newScreen(t, 80, 50)
	opts := testOptions(dir)
	opts.Paths = config.Paths{ConfigDir: filepath.Join(dir, "config")}
	app := newTestApp(t, screen, opts)
	if err := app.model.Primary.Load(dir); err != nil {
		t.Fatal(err)
	}
	return app
}

func TestOpenBuiltinLeaderMenuShowsActionsNotUserMenu(t *testing.T) {
	app := testLeaderMenuApp(t)
	app.model.ViewMode = ui.ViewBrowser

	app.openBuiltinLeaderMenu()

	if !app.model.LeaderMenu.Open {
		t.Fatal("expected built-in leader menu open")
	}
	if app.model.LeaderMenu.Kind == ui.LeaderMenuUser {
		t.Fatal("expected UserMenu=false for leader menu")
	}
	if len(app.model.LeaderMenu.Items) == 0 {
		t.Fatal("expected built-in leader menu items")
	}
	foundMove := false
	foundMkdir := false
	foundFileGroup := false
	for _, it := range app.model.LeaderMenu.Items {
		if it.GroupTitle == "File" {
			foundFileGroup = true
		}
		if it.Key == 'm' && it.Label == "Move" {
			foundMove = true
		}
		if it.Key == 'M' && it.Label == "Create directory" {
			foundMkdir = true
		}
	}
	if !foundFileGroup {
		t.Fatal("expected File group header")
	}
	if !foundMove {
		t.Fatalf("items = %+v, want move with key m", app.model.LeaderMenu.Items)
	}
	if !foundMkdir {
		t.Fatalf("items = %+v, want mkdir with key M", app.model.LeaderMenu.Items)
	}
}

func TestBuiltinLeaderMenuQuitKeyExits(t *testing.T) {
	app := testLeaderMenuApp(t)

	app.openBuiltinLeaderMenu()
	quit, _ := app.handleKey(tcell.NewEventKey(tcell.KeyRune, "q", tcell.ModNone))
	if !quit {
		t.Fatal("handleKey() quit = false, want true for q from leader menu")
	}
	if app.model.LeaderMenu.Open {
		t.Fatal("leader menu should close after q")
	}
}

func TestBuiltinLeaderMenuLetterDispatchesAction(t *testing.T) {
	app := testLeaderMenuApp(t)
	app.model.ViewMode = ui.ViewBrowser
	app.openBuiltinLeaderMenu()

	app.handleLeaderMenuKey(tcell.NewEventKey(tcell.KeyRune, "m", tcell.ModNone))

	if app.model.LeaderMenu.Open {
		t.Fatal("leader menu should close after activation")
	}
	if !app.model.TransferDialog.Open || app.model.TransferDialog.Kind != dialog.TransferKindMove {
		t.Fatal("expected move dialog after m key")
	}
}

func TestBuiltinLeaderMenuMkdirKey(t *testing.T) {
	app := testLeaderMenuApp(t)
	app.model.ViewMode = ui.ViewBrowser
	app.openBuiltinLeaderMenu()

	app.handleLeaderMenuKey(tcell.NewEventKey(tcell.KeyRune, "M", tcell.ModNone))

	if app.model.LeaderMenu.Open {
		t.Fatal("leader menu should close after activation")
	}
	if !app.model.FileDialog.Open {
		t.Fatal("expected mkdir dialog after M key")
	}
	if app.model.FileDialog.MkdirOpenInInactive {
		t.Fatal("MkdirOpenInInactive = true, want false for M leader key")
	}
}

func TestBuiltinLeaderMenuMkdirOpenInOtherKey(t *testing.T) {
	app := testLeaderMenuApp(t)
	app.model.ViewMode = ui.ViewBrowser
	app.openBuiltinLeaderMenu()

	app.handleLeaderMenuKey(tcell.NewEventKey(tcell.KeyRune, "o", tcell.ModNone))

	if app.model.LeaderMenu.Open {
		t.Fatal("leader menu should close after activation")
	}
	if !app.model.FileDialog.Open {
		t.Fatal("expected mkdir dialog after o key")
	}
	if !app.model.FileDialog.MkdirOpenInInactive {
		t.Fatal("MkdirOpenInInactive = false, want true for o leader key")
	}
}

func TestBuiltinLeaderMenuCasePairFindVsFilter(t *testing.T) {
	app := testLeaderMenuApp(t)
	app.model.ViewMode = ui.ViewBrowser
	app.openBuiltinLeaderMenu()

	app.handleLeaderMenuKey(tcell.NewEventKey(tcell.KeyRune, "f", tcell.ModNone))
	if app.model.LeaderMenu.Open {
		t.Fatal("leader menu should close after f")
	}
	if !app.model.FindDialog.Vis.Open() {
		t.Fatal("expected find dialog after lowercase f")
	}
	app.model.FindDialog = dialog.FindDialogState{}

	app.openBuiltinLeaderMenu()
	app.handleLeaderMenuKey(tcell.NewEventKey(tcell.KeyRune, "F", tcell.ModNone))
	if app.model.LeaderMenu.Open {
		t.Fatal("leader menu should close after F")
	}
	if !app.model.FilterDialog.Open {
		t.Fatal("expected Filter dialog after uppercase F")
	}
}

func TestBuiltinLeaderMenuCasePairDuplicateVsFindDuplicates(t *testing.T) {
	app := testLeaderMenuApp(t)
	app.model.ViewMode = ui.ViewBrowser
	app.openBuiltinLeaderMenu()

	app.handleLeaderMenuKey(tcell.NewEventKey(tcell.KeyRune, "P", tcell.ModNone))
	if app.model.LeaderMenu.Open {
		t.Fatal("leader menu should close after P")
	}
	waitDedupDone(t, app)
	if app.model.ViewMode != ui.ViewDedup {
		t.Fatalf("view = %v, want dedup after uppercase P", app.model.ViewMode)
	}
}

func TestBuiltinLeaderMenuQuestionMarkOpensHelp(t *testing.T) {
	app := testLeaderMenuApp(t)
	app.model.ViewMode = ui.ViewBrowser
	app.openBuiltinLeaderMenu()

	app.handleLeaderMenuKey(tcell.NewEventKey(tcell.KeyRune, "?", tcell.ModNone))

	if app.model.LeaderMenu.Open {
		t.Fatal("leader menu should close after ?")
	}
	if !app.model.HelpView.Open {
		t.Fatal("expected help view after ?")
	}
}

func TestBuiltinLeaderMenuHistoryKey(t *testing.T) {
	app := testLeaderMenuApp(t)
	app.model.ViewMode = ui.ViewBrowser
	app.openBuiltinLeaderMenu()

	app.handleLeaderMenuKey(tcell.NewEventKey(tcell.KeyRune, "h", tcell.ModNone))

	if app.model.LeaderMenu.Open {
		t.Fatal("leader menu should close after h")
	}
	if !app.model.HistoryDialog.Open {
		t.Fatal("expected history dialog after h")
	}
}

func TestBuiltinLeaderMenuExtractKey(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "archive.zip"))
	app := testUserMenuApp(t, dir, dir)
	app.model.ViewMode = ui.ViewBrowser
	app.openBuiltinLeaderMenu()

	app.handleLeaderMenuKey(tcell.NewEventKey(tcell.KeyRune, "x", tcell.ModNone))

	if app.model.LeaderMenu.Open {
		t.Fatal("leader menu should close after x")
	}
	if !app.model.FileDialog.Open || app.model.FileDialog.DialogType != dialog.FileDialogExtract {
		t.Fatalf("dialog = open %v type %v, want extract dialog", app.model.FileDialog.Open, app.model.FileDialog.DialogType)
	}
}

func TestBuiltinLeaderMenuUserMenuKey(t *testing.T) {
	dir := t.TempDir()
	writeUserMenuFile(t, filepath.Join(dir, config.DefaultUserMenuFileName), `[lazygit]
key = "g"
title = "lazygit"
command = "lazygit"
`)
	app := testUserMenuApp(t, dir, dir)
	app.model.ViewMode = ui.ViewBrowser
	app.openBuiltinLeaderMenu()

	app.handleLeaderMenuKey(tcell.NewEventKey(tcell.KeyRune, "X", tcell.ModNone))

	st := app.model.LeaderMenu
	if !st.Open || st.Kind != ui.LeaderMenuUser {
		t.Fatalf("leader menu = open %v user %v, want F2 user menu open after X", st.Open, st.Kind == ui.LeaderMenuUser)
	}
}

func TestBuiltinLeaderMenuF9Noop(t *testing.T) {
	app := testLeaderMenuApp(t)
	app.model.ViewMode = ui.ViewBrowser
	app.openBuiltinLeaderMenu()

	app.handleLeaderMenuKey(tcell.NewEventKey(tcell.KeyF9, "", tcell.ModNone))

	if !app.model.LeaderMenu.Open {
		t.Fatal("F9 should not close built-in leader menu")
	}
}

func TestBuiltinLeaderMenuHasCasePairKeys(t *testing.T) {
	app := testLeaderMenuApp(t)
	app.model.ViewMode = ui.ViewBrowser
	app.openBuiltinLeaderMenu()

	var findLower, findUpper, diskUsageKey bool
	for _, it := range app.model.LeaderMenu.Items {
		switch {
		case it.Key == 'f' && it.Label == "Find files":
			findLower = true
		case it.Key == 'F' && it.Label == "Filter":
			findUpper = true
		case it.Key == 'D' && it.Label == "Disk usage scan":
			diskUsageKey = true
		}
	}
	if !findLower || !findUpper || !diskUsageKey {
		t.Fatalf("items missing case pairs: f=%v F=%v D=%v", findLower, findUpper, diskUsageKey)
	}
}

func TestBuiltinLeaderMenuJobsKeyOpensJobsView(t *testing.T) {
	app := testLeaderMenuApp(t)
	app.model.ViewMode = ui.ViewBrowser
	app.openBuiltinLeaderMenu()
	app.handleLeaderMenuKey(tcell.NewEventKey(tcell.KeyRune, "j", tcell.ModNone))
	if app.model.ViewMode != ui.ViewJobs {
		t.Fatalf("view after j = %v, want jobs", app.model.ViewMode)
	}
}

func TestBuiltinLeaderMenuMessagesKeyOpensMessagesView(t *testing.T) {
	app := testLeaderMenuApp(t)
	app.model.ViewMode = ui.ViewBrowser
	app.openBuiltinLeaderMenu()
	app.handleLeaderMenuKey(tcell.NewEventKey(tcell.KeyRune, "L", tcell.ModNone))
	if app.model.ViewMode != ui.ViewMessages {
		t.Fatalf("view after L = %v, want messages", app.model.ViewMode)
	}
}

func TestBuiltinLeaderMenuViewGroup(t *testing.T) {
	app := testLeaderMenuApp(t)
	app.model.ViewMode = ui.ViewBrowser
	app.openBuiltinLeaderMenu()

	foundViewGroup := false
	var hiddenKey, metaKey bool
	for _, it := range app.model.LeaderMenu.Items {
		if it.GroupTitle == "View" {
			foundViewGroup = true
		}
		if it.Key == '.' && it.Label == "Toggle hidden files" {
			hiddenKey = true
		}
		if it.Key == ',' && it.Label == "Columns" {
			metaKey = true
		}
	}
	if !foundViewGroup {
		t.Fatal("expected View group header")
	}
	if !hiddenKey || !metaKey {
		t.Fatalf("items missing view keys: hidden=%v meta=%v", hiddenKey, metaKey)
	}
}

func TestBuiltinLeaderMenuPeriodTogglesHidden(t *testing.T) {
	app := testLeaderMenuApp(t)
	app.model.ViewMode = ui.ViewBrowser
	app.model.Primary.ShowHidden = true
	app.model.Secondary.ShowHidden = true
	app.openBuiltinLeaderMenu()

	app.handleLeaderMenuKey(tcell.NewEventKey(tcell.KeyRune, ".", tcell.ModNone))

	if app.model.LeaderMenu.Open {
		t.Fatal("leader menu should close after .")
	}
	if app.model.Primary.ShowHidden || app.model.Secondary.ShowHidden {
		t.Fatalf("ShowHidden = (%v, %v), want both false after toggle", app.model.Primary.ShowHidden, app.model.Secondary.ShowHidden)
	}
}

func TestBuiltinLeaderMenuCommaOpensColumnsDialog(t *testing.T) {
	app := testLeaderMenuApp(t)
	app.model.ViewMode = ui.ViewBrowser
	app.openBuiltinLeaderMenu()

	app.handleLeaderMenuKey(tcell.NewEventKey(tcell.KeyRune, ",", tcell.ModNone))

	if app.model.LeaderMenu.Open {
		t.Fatal("leader menu should close after ,")
	}
	if !app.model.ColumnsDialog.Open {
		t.Fatal("expected columns dialog after , key")
	}
}

func TestBuiltinLeaderMenuGOpensSelectGroup(t *testing.T) {
	app := testLeaderMenuApp(t)
	app.model.ViewMode = ui.ViewBrowser
	app.openBuiltinLeaderMenu()

	app.handleLeaderMenuKey(tcell.NewEventKey(tcell.KeyRune, "g", tcell.ModNone))

	if app.model.LeaderMenu.Open {
		t.Fatal("leader menu should close after g")
	}
	if !app.model.GroupSelect.Open || app.model.GroupSelect.Mode != "select" {
		t.Fatalf("group select = %+v, want open select mode", app.model.GroupSelect)
	}
}

func TestActiveFooterKeysBuiltinLeaderMenuShowsF3ToggleChords(t *testing.T) {
	app := testLeaderMenuApp(t)
	app.model.ViewMode = ui.ViewBrowser
	app.openBuiltinLeaderMenu()

	keys := app.activeFooterKeys()
	if len(keys) != 3 {
		t.Fatalf("footer len = %d, want Esc + F3 + F10", len(keys))
	}
	if keys[1].Key != tcell.KeyF3 || keys[1].Hint != menu.FunctionKeyLeaderMenuToggleChords.Hint {
		t.Fatalf("second footer key = %+v, want F3 Toggle chords", keys[1])
	}
}

func TestBuiltinLeaderMenuF3TogglesDirectKeysAndPersists(t *testing.T) {
	dir := t.TempDir()
	appPaths := config.Paths{ConfigDir: filepath.Join(t.TempDir(), "persist-leader-chords")}.WithResolvedLocations()
	screen := newScreen(t, 80, 50)
	app := newTestApp(t, screen, Options{
		CWD:    func() (string, error) { return dir, nil },
		Config: config.Default(),
		Paths:  appPaths,
	})
	if err := app.model.Primary.Load(dir); err != nil {
		t.Fatal(err)
	}
	app.model.ViewMode = ui.ViewBrowser
	app.openBuiltinLeaderMenu()

	if !leaderMenuItemDirectKey(app, 'f', "Find files", "C-f") {
		t.Fatal("expected Find files DirectKey C-f before toggle")
	}

	app.handleLeaderMenuKey(tcell.NewEventKey(tcell.KeyF3, "", tcell.ModNone))
	if app.config.UI.LeaderMenuShowDirectKeys {
		t.Fatal("LeaderMenuShowDirectKeys = true, want false after F3")
	}
	if !app.model.LeaderMenu.Open {
		t.Fatal("leader menu should stay open after F3")
	}
	for _, it := range app.model.LeaderMenu.Items {
		if it.GroupTitle == "" && it.DirectKey != "" {
			t.Fatalf("DirectKey = %q for %q, want empty after toggle off", it.DirectKey, it.Label)
		}
	}
	reloaded, err := config.LoadFromPaths(appPaths)
	if err != nil {
		t.Fatalf("LoadFromPaths after persist: %v", err)
	}
	if reloaded.UI.LeaderMenuShowDirectKeys {
		t.Fatal("persisted leader_menu_show_direct_keys = true, want false")
	}

	app.handleLeaderMenuKey(tcell.NewEventKey(tcell.KeyF3, "", tcell.ModNone))
	if !app.config.UI.LeaderMenuShowDirectKeys {
		t.Fatal("LeaderMenuShowDirectKeys = false, want true after second F3")
	}
	if !leaderMenuItemDirectKey(app, 'f', "Find files", "C-f") {
		t.Fatal("expected Find files DirectKey C-f after toggle back on")
	}
}

func leaderMenuItemDirectKey(app *App, key rune, label, want string) bool {
	for _, it := range app.model.LeaderMenu.Items {
		if it.Key == key && it.Label == label {
			return it.DirectKey == want
		}
	}
	return false
}

func TestBuiltinLeaderMenuSetsDirectKey(t *testing.T) {
	app := testLeaderMenuApp(t)
	app.model.ViewMode = ui.ViewBrowser
	app.openBuiltinLeaderMenu()

	var findDirectKey string
	for _, it := range app.model.LeaderMenu.Items {
		if it.Key == 'f' && it.Label == "Find files" {
			findDirectKey = it.DirectKey
			break
		}
	}
	if findDirectKey != "C-f" {
		t.Fatalf("Find files DirectKey = %q, want C-f", findDirectKey)
	}
}

func TestBuiltinLeaderMenuHiddenEntryStillActivatesByKey(t *testing.T) {
	dir := t.TempDir()
	screen := newScreen(t, 80, 14)
	opts := testOptions(dir)
	opts.Paths = config.Paths{ConfigDir: filepath.Join(dir, "config")}
	app := newTestApp(t, screen, opts)
	if err := app.model.Primary.Load(dir); err != nil {
		t.Fatal(err)
	}
	app.model.ViewMode = ui.ViewBrowser
	app.openBuiltinLeaderMenu()
	if !app.model.LeaderMenu.Open {
		t.Fatal("expected leader menu open")
	}
	w, h := screen.Size()
	layout := app.layoutForTerminalSize(w, h)
	if hidden := ui.LeaderMenuHiddenActionCount(layout, app.model.LeaderMenu.Items); hidden == 0 {
		t.Fatalf("test setup: hidden = 0 at %dx%d, want >0", w, h)
	}
	quit, _ := app.handleKey(tcell.NewEventKey(tcell.KeyRune, "q", tcell.ModNone))
	if !quit {
		t.Fatal("handleKey() quit = false, want true for hidden q (quit)")
	}
	if app.model.LeaderMenu.Open {
		t.Fatal("leader menu should close after q")
	}
}

func TestBuiltinLeaderMenuOmitsDirectKeysWhenHeightConstrained(t *testing.T) {
	dir := t.TempDir()
	screen := newScreen(t, 80, 14)
	opts := testOptions(dir)
	opts.Paths = config.Paths{ConfigDir: filepath.Join(dir, "config")}
	app := newTestApp(t, screen, opts)
	if err := app.model.Primary.Load(dir); err != nil {
		t.Fatal(err)
	}
	app.model.ViewMode = ui.ViewBrowser
	app.openBuiltinLeaderMenu()
	if !app.model.LeaderMenu.Open {
		t.Fatal("expected leader menu open")
	}
	w, h := app.screen.Size()
	layout := app.layoutForTerminalSize(w, h)
	if hidden := ui.LeaderMenuHiddenActionCount(layout, app.model.LeaderMenu.Items); hidden == 0 {
		t.Fatalf("test setup: hidden = 0 at %dx%d, want >0", w, h)
	}
	app.render()
	if leaderMenuScreenHasDirectKeySuffix(t, screen) {
		t.Fatal("expected direct key suffixes omitted when entries are hidden")
	}
}

func TestBuiltinLeaderMenuOmitsDirectKeysWhenWidthConstrained(t *testing.T) {
	dir := t.TempDir()
	screen := newScreen(t, 40, 50)
	opts := testOptions(dir)
	opts.Paths = config.Paths{ConfigDir: filepath.Join(dir, "config")}
	app := newTestApp(t, screen, opts)
	if err := app.model.Primary.Load(dir); err != nil {
		t.Fatal(err)
	}
	app.model.ViewMode = ui.ViewBrowser
	app.openBuiltinLeaderMenu()
	app.render()
	if leaderMenuScreenHasDirectKeySuffix(t, screen) {
		t.Fatal("expected direct key suffixes omitted at minimum terminal width")
	}
}

func leaderMenuScreenHasDirectKeySuffix(t *testing.T, screen tcell.Screen) bool {
	t.Helper()
	wantArrowFG, _, _ := tcellshim.StyleParts(theme.Default().LeaderMenuArrow)
	w, h := screen.Size()
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			mainc, style, _ := screen.Get(x, y)
			if mainc == "" || mainc == " " {
				continue
			}
			fg, _, _ := tcellshim.StyleParts(style)
			if fg != wantArrowFG {
				continue
			}
			if mainc == "C" || mainc == "F" || mainc == "M" || mainc == "S" {
				return true
			}
		}
	}
	return false
}

func TestBuiltinLeaderMenuDirectKeyDisabledWhenConfigOff(t *testing.T) {
	dir := t.TempDir()
	cfg := config.Default()
	cfg.UI.LeaderMenuShowDirectKeys = false
	screen := newScreen(t, 80, 50)
	app := newTestApp(t, screen, Options{
		CWD:    func() (string, error) { return dir, nil },
		Config: cfg,
		Paths:  config.Paths{ConfigDir: filepath.Join(dir, "config")},
	})
	if err := app.model.Primary.Load(dir); err != nil {
		t.Fatal(err)
	}
	app.model.ViewMode = ui.ViewBrowser
	app.openBuiltinLeaderMenu()

	for _, it := range app.model.LeaderMenu.Items {
		if it.GroupTitle != "" {
			continue
		}
		if it.DirectKey != "" {
			t.Fatalf("DirectKey = %q for %q, want empty when config disabled", it.DirectKey, it.Label)
		}
	}
}

func TestColonKeyOpensBuiltinLeaderMenu(t *testing.T) {
	app := testLeaderMenuApp(t)
	id, ok := app.keys.Global.Lookup(tcell.NewEventKey(tcell.KeyRune, ":", tcell.ModNone))
	if !ok || id != keymap.ActionAppLeaderMenu {
		t.Fatalf("lookup = %q %v, want %q", id, ok, keymap.ActionAppLeaderMenu)
	}
	app.dispatchActionLikeKeyboardShortcut(keymap.ActionAppLeaderMenu)
	if !app.leaderMenuOpen(ui.LeaderMenuBuiltin) {
		t.Fatal("expected builtin leader menu open after :")
	}
}

func TestColonKeyTogglesBuiltinLeaderMenuClosed(t *testing.T) {
	app := testLeaderMenuApp(t)
	app.openBuiltinLeaderMenu()
	if !app.leaderMenuOpen(ui.LeaderMenuBuiltin) {
		t.Fatal("expected menu open")
	}
	app.handleKey(tcell.NewEventKey(tcell.KeyRune, ":", tcell.ModNone))
	if app.model.LeaderMenu.Open {
		t.Fatal("expected menu closed after second :")
	}
}

func TestColonKeyOpensPerViewLeaderMenuInCompare(t *testing.T) {
	app := testLeaderMenuApp(t)
	app.model.ViewMode = ui.ViewCompare

	quit, _ := app.handleKey(tcell.NewEventKey(tcell.KeyRune, ":", tcell.ModNone))
	if quit {
		t.Fatal("handleKey() quit = true for :")
	}
	if !app.model.LeaderMenu.Open {
		t.Fatal("expected leader menu open in Compare view")
	}
	if app.model.LeaderMenu.Kind == ui.LeaderMenuUser || app.model.LeaderMenu.Kind == ui.LeaderMenuCopy || app.model.LeaderMenu.Kind == ui.LeaderMenuPreview {
		t.Fatalf("leader menu state = %+v, want plain builtin menu", app.model.LeaderMenu)
	}
	var foundGroup, foundClose bool
	for _, it := range app.model.LeaderMenu.Items {
		if it.GroupTitle == keymap.LeaderMenuGroupCompare {
			foundGroup = true
		}
		if it.Key == 'c' && it.Label == "Close" {
			foundClose = true
		}
	}
	if !foundGroup {
		t.Fatal("expected Compare group header")
	}
	if !foundClose {
		t.Fatalf("items = %+v, want Close with key c", app.model.LeaderMenu.Items)
	}

	// Activating 'c' runs it through activateCompareHelpAction (tryDispatchCompare), closing
	// the Compare view and the leader menu, mirroring what F1 help does for the same action.
	app.handleLeaderMenuKey(tcell.NewEventKey(tcell.KeyRune, "c", tcell.ModNone))
	if app.model.LeaderMenu.Open {
		t.Fatal("leader menu should close after activation")
	}
	if app.model.ViewMode != ui.ViewBrowser {
		t.Fatalf("ViewMode = %v, want ViewBrowser after Close", app.model.ViewMode)
	}
}

func TestColonKeyOpensPerViewLeaderMenuInDedup(t *testing.T) {
	app := testLeaderMenuApp(t)
	app.model.ViewMode = ui.ViewDedup

	quit, _ := app.handleKey(tcell.NewEventKey(tcell.KeyRune, ":", tcell.ModNone))
	if quit {
		t.Fatal("handleKey() quit = true for :")
	}
	if !app.model.LeaderMenu.Open {
		t.Fatal("expected leader menu open in Dedup view")
	}
	var foundTree, foundDuplicates bool
	for _, it := range app.model.LeaderMenu.Items {
		switch it.GroupTitle {
		case keymap.LeaderMenuGroupTree:
			foundTree = true
		case keymap.LeaderMenuGroupDuplicates:
			foundDuplicates = true
		}
	}
	if !foundTree || !foundDuplicates {
		t.Fatalf("groups: tree=%v duplicates=%v, want both", foundTree, foundDuplicates)
	}

	// 'x' = dedup.close (activateDedupHelpAction -> tryDispatchDedup).
	app.handleLeaderMenuKey(tcell.NewEventKey(tcell.KeyRune, "x", tcell.ModNone))
	if app.model.LeaderMenu.Open {
		t.Fatal("leader menu should close after activation")
	}
	if app.model.ViewMode != ui.ViewBrowser {
		t.Fatalf("ViewMode = %v, want ViewBrowser after dedup close", app.model.ViewMode)
	}
}

func TestColonKeyOpensPerViewLeaderMenuInMessages(t *testing.T) {
	app := testLeaderMenuApp(t)
	app.openMessagesView()

	quit, _ := app.handleKey(tcell.NewEventKey(tcell.KeyRune, ":", tcell.ModNone))
	if quit {
		t.Fatal("handleKey() quit = true for :")
	}
	if !app.model.LeaderMenu.Open {
		t.Fatal("expected leader menu open in Messages view")
	}
	var foundClear bool
	for _, it := range app.model.LeaderMenu.Items {
		if it.Key == 'c' && it.Label == "Clear messages" {
			foundClear = true
		}
	}
	if !foundClear {
		t.Fatalf("items = %+v, want Clear messages with key c", app.model.LeaderMenu.Items)
	}

	// 'x' = messages.close (activateMessagesHelpAction -> tryDispatchMessages).
	app.handleLeaderMenuKey(tcell.NewEventKey(tcell.KeyRune, "x", tcell.ModNone))
	if app.model.LeaderMenu.Open {
		t.Fatal("leader menu should close after activation")
	}
	if app.model.ViewMode != ui.ViewBrowser {
		t.Fatalf("ViewMode = %v, want ViewBrowser after messages close", app.model.ViewMode)
	}
}

func TestColonKeyTogglesPerViewLeaderMenuClosed(t *testing.T) {
	app := testLeaderMenuApp(t)
	app.model.ViewMode = ui.ViewCompare
	app.handleKey(tcell.NewEventKey(tcell.KeyRune, ":", tcell.ModNone))
	if !app.model.LeaderMenu.Open {
		t.Fatal("expected menu open")
	}
	app.handleKey(tcell.NewEventKey(tcell.KeyRune, ":", tcell.ModNone))
	if app.model.LeaderMenu.Open {
		t.Fatal("expected menu closed after second :")
	}
	if app.model.ViewMode != ui.ViewCompare {
		t.Fatalf("ViewMode = %v, want ViewCompare (unaffected by closing the menu)", app.model.ViewMode)
	}
}

func TestAltSOpensSortDialog(t *testing.T) {
	app := testLeaderMenuApp(t)
	app.model.ViewMode = ui.ViewBrowser

	app.handleKey(tcell.NewEventKey(tcell.KeyRune, "s", tcell.ModAlt))

	if !app.model.SortDialog.Open {
		t.Fatal("expected sort dialog after Alt+S")
	}
}

// compareLeaderDirectKey returns the hint on the open leader menu's row labelled label.
func compareLeaderDirectKey(t *testing.T, app *App, label string) string {
	t.Helper()
	for _, it := range app.model.LeaderMenu.Items {
		if it.Label == label {
			return it.DirectKey
		}
	}
	t.Fatalf("no leader row %q in %+v", label, app.model.LeaderMenu.Items)
	return ""
}

// TestCompareLeaderMenuChordHintsToggle verifies view-only actions show their overlay chord and
// that F3 toggles the hints on those rows as well as on global ones.
func TestCompareLeaderMenuChordHintsToggle(t *testing.T) {
	app := testLeaderMenuApp(t)
	app.model.ViewMode = ui.ViewCompare
	app.config.UI.LeaderMenuShowDirectKeys = true
	app.handleKey(tcell.NewEventKey(tcell.KeyRune, ":", tcell.ModNone))

	f3 := tcell.NewEventKey(tcell.KeyF3, "", tcell.ModNone)
	want := map[string]string{"Merge": "F5", "Left only": "C-←", "Rename file": "F6", "Delete": "F8"}
	for label, chord := range want {
		if got := compareLeaderDirectKey(t, app, label); got != chord {
			t.Errorf("%s hint = %q, want %q", label, got, chord)
		}
	}
	app.handleKey(f3)
	if !app.model.LeaderMenu.Open {
		t.Fatal("F3 closed the menu")
	}
	if app.model.CompareFilterDialog.Open {
		t.Fatal("F3 reached the compare view's Category dialog")
	}
	for label := range want {
		if got := compareLeaderDirectKey(t, app, label); got != "" {
			t.Errorf("%s hint after toggle off = %q, want none", label, got)
		}
	}
	app.handleKey(f3)
	for label, chord := range want {
		if got := compareLeaderDirectKey(t, app, label); got != chord {
			t.Errorf("%s hint after toggle on = %q, want %q", label, got, chord)
		}
	}
}

// TestLeaderMenuChordToggleExplainsNoRoom verifies the toggle says why turning hints on shows
// nothing on a terminal too narrow to fit them.
func TestLeaderMenuChordToggleExplainsNoRoom(t *testing.T) {
	dir := t.TempDir()
	opts := testOptions(dir)
	opts.Paths = config.Paths{ConfigDir: filepath.Join(dir, "config")}
	app := newTestApp(t, newScreen(t, 80, 50), opts)
	app.model.ViewMode = ui.ViewCompare
	app.config.UI.LeaderMenuShowDirectKeys = false
	app.handleKey(tcell.NewEventKey(tcell.KeyRune, ":", tcell.ModNone))
	app.handleKey(tcell.NewEventKey(tcell.KeyF3, "", tcell.ModNone))
	app.render()
	if text := screenText(app); !strings.Contains(text, "no room") {
		t.Fatalf("toggle message missing the reason:\n%s", text)
	}
}

func TestJobsLeaderMenuDimsInapplicableActions(t *testing.T) {
	t.Parallel()
	items := []ui.LeaderMenuItem{
		{GroupTitle: "Queue"},
		{Label: "Pause job"},
		{Label: "Resume job"},
		{Label: "Cancel job"},
		{Label: "Filter by result"},
	}
	actions := []string{keymap.ActionJobsPause, keymap.ActionJobsResume, keymap.ActionJobsCancel, keymap.ActionJobsResultFilter}
	applyJobActionsToLeaderMenu(items, actions, menu.JobActions{Retry: true})
	want := []struct {
		label    string
		disabled bool
	}{{"", false}, {"Pause job", true}, {"Retry job", false}, {"Cancel job", true}, {"Filter by result", false}}
	for i, w := range want {
		if items[i].Label != w.label && items[i].GroupTitle == "" || items[i].Disabled != w.disabled {
			t.Errorf("item %d = %+v, want label %q disabled %v", i, items[i], w.label, w.disabled)
		}
	}
}

func TestBuiltinLeaderMenuBottomLinksCarryScreenIcon(t *testing.T) {
	app := testLeaderMenuApp(t)
	app.styles.UseNerdfontIcons = true
	icon := app.styles.IconLeaderMenuScreen()
	if icon == 0 {
		t.Fatal("IconLeaderMenuScreen should have a default")
	}
	app.model.ViewMode = ui.ViewBrowser
	app.openBuiltinLeaderMenu()

	bottom := 0
	for _, it := range app.model.LeaderMenu.Items {
		if it.Bottom {
			bottom++
			if !strings.HasSuffix(it.Label, " "+string(icon)) {
				t.Fatalf("bottom item %q lacks screen icon", it.Label)
			}
		} else if strings.HasSuffix(it.Label, string(icon)) {
			t.Fatalf("non-bottom item %q has screen icon", it.Label)
		}
	}
	if bottom == 0 {
		t.Fatal("expected bottom-row items")
	}
}

// TestSelectedStripLeaderMenuShowsStripChords pins that the Selected strip's leader menu reads
// [selected] for its chord hints, so the strip-only bindings show (F2 Parent dirs, M-t tree view,
// F7 Go to root), and that with prefer_function_keys off Go to root falls back to the global C-M-g.
func TestSelectedStripLeaderMenuShowsStripChords(t *testing.T) {
	app, _ := setupSelectedStripFocusTest(t)
	app.config.UI.LeaderMenuShowDirectKeys = true
	keys := func() map[string]string {
		app.dispatch(keymap.ActionAppLeaderMenu)
		defer app.closeLeaderMenu()
		out := map[string]string{}
		for _, it := range app.model.LeaderMenu.Items {
			out[it.Label] = it.DirectKey
		}
		return out
	}
	got := keys()
	for label, want := range map[string]string{"Select parent dirs": "F2", "Toggle tree view": "M-t", "Go to selected common root": "F7"} {
		if got[label] != want {
			t.Errorf("%s direct key = %q, want %q", label, got[label], want)
		}
	}
	keymap.SetPreferFunctionKeys(false)
	t.Cleanup(func() { keymap.SetPreferFunctionKeys(true) })
	got = keys()
	for label, want := range map[string]string{"Select parent dirs": "C-p", "Go to selected common root": "C-M-g"} {
		if got[label] != want {
			t.Errorf("prefer_function_keys off: %s direct key = %q, want %q", label, got[label], want)
		}
	}
}
