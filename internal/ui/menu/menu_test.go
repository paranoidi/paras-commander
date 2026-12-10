package menu

import (
	"testing"

	"github.com/gdamore/tcell/v3"
	"github.com/paranoidi/paras-commander/internal/keymap"
	"github.com/paranoidi/paras-commander/internal/tcellshim"
)

func TestMenuDefinitionsHaveShortcutKeys(t *testing.T) {
	for _, menu := range Definitions() {
		if menu.Shortcut == 0 {
			t.Fatalf("menu %q has no shortcut", menu.Label)
		}
	}
}

func TestMenuDefinitionShortcutsAreUnique(t *testing.T) {
	seen := make(map[rune]string)
	for _, menu := range Definitions() {
		if menu.Shortcut == 0 {
			continue
		}
		if label, ok := seen[menu.Shortcut]; ok {
			t.Fatalf("shortcut %q used by both %q and %q", menu.Shortcut, label, menu.Label)
		}
		seen[menu.Shortcut] = menu.Label
	}
}

func TestMenuItemsHaveShortcutKeys(t *testing.T) {
	for _, menu := range Definitions() {
		t.Run(menu.Label, func(t *testing.T) {
			for _, item := range menu.Items {
				if item.Separator {
					continue
				}
				if item.Shortcut == 0 {
					t.Fatalf("%s menu item %q has no shortcut", menu.Label, item.Label)
				}
			}
		})
	}
}

func TestMenuShortcutKeysAreUniqueWithinMenu(t *testing.T) {
	for _, menu := range Definitions() {
		t.Run(menu.Label, func(t *testing.T) {
			seen := make(map[rune]string)
			for _, item := range menu.Items {
				if item.Separator {
					continue
				}
				if label, ok := seen[item.Shortcut]; ok {
					t.Fatalf("shortcut %q is used by both %q and %q", item.Shortcut, label, item.Label)
				}
				seen[item.Shortcut] = item.Label
			}
		})
	}
}

func TestFileMenuItemsHaveShortcutKeys(t *testing.T) {
	fileMenu := Definitions()[DefaultIndex()]
	for _, item := range fileMenu.Items {
		if item.Separator {
			continue
		}
		if item.Shortcut == 0 {
			t.Fatalf("file menu item %q has no shortcut", item.Label)
		}
	}
}

func TestFileMenuShortcutExceptions(t *testing.T) {
	tests := map[string]rune{
		"Extract":          'x',
		"View":             'V',
		"Chmod":            'h',
		"Chown":            'o',
		"Chattr":           't',
		"Select group":     'g',
		"Unselect group":   'n',
		"Invert selection": 'I',
		"Exit":             'q',
		"Flatten":          'F',
	}

	fileMenu := Definitions()[DefaultIndex()]
	for label, want := range tests {
		t.Run(label, func(t *testing.T) {
			for _, item := range fileMenu.Items {
				if item.Label == label {
					if item.Shortcut != want {
						t.Fatalf("shortcut = %q, want %q", item.Shortcut, want)
					}
					return
				}
			}
			t.Fatalf("file menu item %q not found", label)
		})
	}
}

func TestNonPanelMenusUseScopeNoneSentinel(t *testing.T) {
	for _, def := range Definitions() {
		if def.ID == TopPanelLeft || def.ID == TopPanelRight {
			if def.PanelScope != PanelScopePrimary && def.PanelScope != PanelScopeSecondary {
				t.Fatalf("%s: want PanelScopePrimary or PanelScopeSecondary, got %d", def.ID, def.PanelScope)
			}
			continue
		}
		if def.PanelScope != PanelScopeNone {
			t.Fatalf("%s must use PanelScopeNone (%d), got %d (omit/zero clashes with PanelScopePrimary)", def.ID, PanelScopeNone, def.PanelScope)
		}
	}
	for _, def := range DefinitionsJobs() {
		if def.PanelScope != PanelScopeNone {
			t.Fatalf("jobs menu %s: want PanelScopeNone=%d, got %d", def.ID, PanelScopeNone, def.PanelScope)
		}
	}
}

func TestMenuItemsHaveStableActions(t *testing.T) {
	checkDefs := func(t *testing.T, defs []Definition, ctx string) {
		t.Helper()
		for _, def := range defs {
			for _, item := range def.Items {
				if item.Separator {
					if item.Action != "" {
						t.Fatalf("%s menu %s: separator must have empty Action", ctx, def.ID)
					}
					continue
				}
				if item.Action == "" {
					t.Fatalf("%s menu %s item %q has empty Action", ctx, def.ID, item.Label)
				}
			}
		}
	}
	t.Run("browser", func(t *testing.T) {
		checkDefs(t, Definitions(), "browser")
	})
	t.Run("jobs", func(t *testing.T) {
		checkDefs(t, DefinitionsJobs(), "jobs")
	})
	t.Run("compare", func(t *testing.T) {
		checkDefs(t, DefinitionsCompare(true), "compare")
	})
}

func assertMenuItemKeyLabels(t *testing.T, def *Definition, want map[string]string) {
	t.Helper()
	for _, item := range def.Items {
		if item.Separator {
			continue
		}
		w, ok := want[item.Label]
		if !ok {
			continue
		}
		if item.KeyLabel != w {
			t.Fatalf("%s / %q KeyLabel = %q, want %q", def.Label, item.Label, item.KeyLabel, w)
		}
	}
}

func TestBrowserDefinitionsFillsMenuKeyLabels(t *testing.T) {
	km, err := keymap.Default()
	if err != nil {
		t.Fatalf("Default: %v", err)
	}
	defs := BrowserDefinitions(km, false)

	var left, file, cmd, display *Definition
	for i := range defs {
		switch defs[i].ID {
		case TopPanelLeft:
			left = &defs[i]
		case TopFile:
			file = &defs[i]
		case TopCommand:
			cmd = &defs[i]
		case TopDisplay:
			display = &defs[i]
		}
	}
	if left == nil || file == nil || cmd == nil || display == nil {
		t.Fatalf("missing menu: left=%v file=%v cmd=%v display=%v", left != nil, file != nil, cmd != nil, display != nil)
	}

	assertMenuItemKeyLabels(t, left, map[string]string{
		"Quick view":    "S-F3",
		"Sort...":       "M-s",
		"Toggle hidden": "M-.",
		"Refresh":       "C-y",
		"Disk usage":    "M-d",
		"History...":    "M-h",
	})
	assertMenuItemKeyLabels(t, file, map[string]string{
		"View":             "F3",
		"Edit":             "F4",
		"Copy":             "F5",
		"Rename":           "S-F6",
		"Move":             "F6",
		"Mkdir":            "F7",
		"Select group":     "+",
		"Unselect group":   "-",
		"Invert selection": "*",
		"Exit":             "F10",
	})
	for _, item := range file.Items {
		if item.Label == "Delete" {
			if item.KeyLabel != "F8" && item.KeyLabel != "delete" {
				t.Fatalf("Delete KeyLabel = %q, want F8 or delete", item.KeyLabel)
			}
			break
		}
	}
	assertMenuItemKeyLabels(t, cmd, map[string]string{
		"Bookmarks":    "M-b",
		"Add bookmark": "C-b",
		"Refresh":      "C-y",
		"Swap panels":  "C-M-Space",
	})
	assertMenuItemKeyLabels(t, display, map[string]string{
		"Commands":   "M-a",
		"Messages":   "M-l",
		"Jobs":       "M-j",
		"Open shell": "C-o",
	})
}

func TestJobsDefinitionsFillsMenuKeyLabels(t *testing.T) {
	bundle, err := keymap.DefaultBundle()
	if err != nil {
		t.Fatalf("DefaultBundle: %v", err)
	}
	defs := JobsDefinitions(bundle.Global, bundle.Jobs)
	if defs[0].ID != TopJobs {
		t.Fatalf("first menu = %s, want TopJobs", defs[0].ID)
	}
	want := map[string]string{
		"Terminate job":      "F8",
		"Kill job":           "S-F8",
		"Cancel job":         "C-c",
		"Soft stop job":      "C-s",
		"Pause queued job":   "C-p",
		"Resume / retry job": "C-r",
		"Move up in queue":   "C-↑",
		"Move down in queue": "C-↓",
		"Clear finished":     "F8",
		"Undo job":           "C-z",
		"Show results":       "F4",
		"Clear rate limit":   "C-u",
		"Filter by result":   "F3",
		"Reset filter":       "S-F3",
		"Operations layout":  "C-Space",
		"Copy message":       "\"",
		"Back to file view":  "←",
	}
	for _, item := range defs[0].Items {
		w := want[item.Label]
		if item.KeyLabel != w {
			t.Fatalf("%q KeyLabel = %q, want %q", item.Label, item.KeyLabel, w)
		}
	}
	var display, file *Definition
	for i := range defs {
		switch defs[i].ID {
		case TopDisplay:
			display = &defs[i]
		case TopFile:
			file = &defs[i]
		}
	}
	if display == nil {
		t.Fatal("jobs view menus missing Display")
	}
	assertMenuItemKeyLabels(t, display, map[string]string{
		"Commands":   "M-a",
		"Messages":   "M-l",
		"Jobs":       "M-j",
		"Open shell": "C-o",
	})
	if file == nil {
		t.Fatal("jobs view menus missing File")
	}
	if file.Items[0].KeyLabel != "F10" {
		t.Fatalf("jobs File Exit KeyLabel = %q, want F10", file.Items[0].KeyLabel)
	}
}

func TestMessagesDefinitionsFillsMenuKeyLabels(t *testing.T) {
	bundle, err := keymap.DefaultBundle()
	if err != nil {
		t.Fatalf("DefaultBundle: %v", err)
	}
	defs := MessagesDefinitions(bundle.Global, bundle.Messages)
	if defs[0].ID != TopMessages {
		t.Fatalf("first menu = %s, want TopMessages", defs[0].ID)
	}
	want := map[string]string{
		"Copy message":      "\"",
		"Clear messages":    "F8",
		"Back to file view": "←",
	}
	for _, item := range defs[0].Items {
		w := want[item.Label]
		if item.KeyLabel != w {
			t.Fatalf("%q KeyLabel = %q, want %q", item.Label, item.KeyLabel, w)
		}
	}
}

func TestDedupDefinitionsFillsMenuKeyLabels(t *testing.T) {
	bundle, err := keymap.DefaultBundle()
	if err != nil {
		t.Fatalf("DefaultBundle: %v", err)
	}
	defs := DedupDefinitions(bundle.Global, bundle.Dedup, true, true, true)
	if defs[0].ID != TopDedup {
		t.Fatalf("first menu = %s, want TopDedup", defs[0].ID)
	}
	assertMenuItemKeyLabels(t, &defs[0], map[string]string{
		"Back to file view": "Esc",
		"Refresh":           "C-y",
		"Delete marked":     "F8",
	})
}

func TestCompareDefinitionsFillsMenuKeyLabels(t *testing.T) {
	bundle, err := keymap.DefaultBundle()
	if err != nil {
		t.Fatalf("DefaultBundle: %v", err)
	}
	defs := CompareDefinitions(bundle.Global, bundle.Compare, true)
	if defs[0].ID != TopCompare {
		t.Fatalf("first menu = %s, want TopCompare", defs[0].ID)
	}
	assertMenuItemKeyLabels(t, &defs[0], map[string]string{
		"Back to file view": "Esc",
		"Category":          "F3",
		"Refresh":           "M-r",
		"Merge":             "F5",
		"Show empty files":  "M-e",
	})
	for _, item := range defs[0].Items {
		switch item.Action {
		case "file.edit", "file.view", "copy", "move":
			t.Fatalf("compare view menu includes browser file op %q", item.Label)
		}
	}
}

func TestCompareDefinitionsPrefersOverlayKeyLabels(t *testing.T) {
	bundle, err := keymap.DefaultBundle()
	if err != nil {
		t.Fatalf("DefaultBundle: %v", err)
	}
	overlay, err := keymap.Build(map[string][]string{
		keymap.ActionCompareClose: {"F12"},
	})
	if err != nil {
		t.Fatalf("Build overlay: %v", err)
	}
	defs := CompareDefinitions(bundle.Global, overlay, false)
	assertMenuItemKeyLabels(t, &defs[0], map[string]string{
		"Back to file view": "F12",
	})
	if got := dedupMenuItemLabel(defs, keymap.ActionCompareToggleEmpty); got != "Ignore empty files" {
		t.Fatalf("ignoreEmpty=false label = %q", got)
	}
}

func TestCompareToggleEmptyMenuLabel(t *testing.T) {
	if got := CompareToggleEmptyMenuLabel(true); got != "Show empty files" {
		t.Fatalf("ignoreEmpty=true label = %q, want Show empty files", got)
	}
	if got := CompareToggleEmptyMenuLabel(false); got != "Ignore empty files" {
		t.Fatalf("ignoreEmpty=false label = %q, want Ignore empty files", got)
	}
}

func dedupMenuItemLabel(defs []Definition, action string) string {
	for _, item := range defs[0].Items {
		if item.Action == action {
			return item.Label
		}
	}
	return ""
}

func TestDedupToggleEmptyMenuLabel(t *testing.T) {
	if got := DedupToggleEmptyMenuLabel(true); got != "Show empty files" {
		t.Fatalf("ignoreEmpty=true label = %q, want Show empty files", got)
	}
	if got := DedupToggleEmptyMenuLabel(false); got != "Ignore empty files" {
		t.Fatalf("ignoreEmpty=false label = %q, want Ignore empty files", got)
	}
	defs := DefinitionsDedup(true, true, true)
	if got := dedupMenuItemLabel(defs, keymap.ActionDedupToggleEmpty); got != "Show empty files" {
		t.Fatalf("DefinitionsDedup(true, true) empty label = %q", got)
	}
	defs = DefinitionsDedup(false, true, true)
	if got := dedupMenuItemLabel(defs, keymap.ActionDedupToggleEmpty); got != "Ignore empty files" {
		t.Fatalf("DefinitionsDedup(false, true) empty label = %q", got)
	}
}

func TestDefinitionsDedupSortActionByTreeMode(t *testing.T) {
	groupOnlyActions := map[string]bool{
		keymap.ActionDedupToggleSort: true,
	}
	for _, treeDirs := range []bool{true, false} {
		name := map[bool]string{true: "dirs", false: "groups"}[treeDirs]
		t.Run(name, func(t *testing.T) {
			defs := DefinitionsDedup(false, treeDirs, true)
			for _, item := range defs[0].Items {
				if groupOnlyActions[item.Action] && treeDirs {
					t.Fatalf("dirs mode includes group-only action %q", item.Action)
				}
			}
			if treeDirs {
				return
			}
			found := map[string]bool{}
			for _, item := range defs[0].Items {
				if groupOnlyActions[item.Action] {
					found[item.Action] = true
				}
			}
			for action := range groupOnlyActions {
				if !found[action] {
					t.Fatalf("groups mode missing group-only action %q", action)
				}
			}
		})
	}
}

func TestAuxiliaryViewDefinitionsIncludeDisplay(t *testing.T) {
	bundle, err := keymap.DefaultBundle()
	if err != nil {
		t.Fatalf("DefaultBundle: %v", err)
	}
	for name, defs := range map[string][]Definition{
		"jobs":     JobsDefinitions(bundle.Global, bundle.Jobs),
		"commands": CommandsDefinitions(bundle.Global, bundle.Commands),
		"messages": MessagesDefinitions(bundle.Global, bundle.Messages),
		"dedup":    DedupDefinitions(bundle.Global, bundle.Dedup, true, true, true),
		"compare":  CompareDefinitions(bundle.Global, bundle.Compare, true),
	} {
		t.Run(name, func(t *testing.T) {
			var display *Definition
			for i := range defs {
				if defs[i].ID == TopDisplay {
					display = &defs[i]
					break
				}
			}
			if display == nil {
				t.Fatalf("%s view menus missing Display", name)
			}
			// Alt+D belongs to disk-usage chords, so Display's letter works only from the menu bar.
			if display.Shortcut != 'd' || !display.MenuBarOnly {
				t.Fatalf("Display shortcut = %q MenuBarOnly=%v, want 'd' menu-bar only", display.Shortcut, display.MenuBarOnly)
			}
			assertMenuItemKeyLabels(t, display, map[string]string{
				"Commands":   "M-a",
				"Messages":   "M-l",
				"Jobs":       "M-j",
				"Open shell": "C-o",
			})
		})
	}
}

func TestLeftAndSecondaryPanelMenusShareItemActions(t *testing.T) {
	defs := Definitions()
	left, right := defs[0], defs[len(defs)-1]
	if left.ID != TopPanelLeft || right.ID != TopPanelRight {
		t.Fatalf("expected Left then Right outer menus: got %s / %s", left.ID, right.ID)
	}
	if len(left.Items) != len(right.Items) {
		t.Fatalf("left len=%d right len=%d", len(left.Items), len(right.Items))
	}
	for i := range left.Items {
		if left.Items[i].Separator != right.Items[i].Separator {
			t.Fatalf("item %d separator mismatch", i)
		}
		if left.Items[i].Separator {
			continue
		}
		if left.Items[i].Action != right.Items[i].Action {
			t.Fatalf("item %d: action %q vs %q", i, left.Items[i].Action, right.Items[i].Action)
		}
	}
}

func TestOptionsMenuKeepsThemeChoicesOutOfPulldown(t *testing.T) {
	options := Definitions()[4]
	if options.ID != TopOptions {
		t.Fatalf("index 3 ID = %q, want TopOptions", options.ID)
	}
	if options.Label != "Options" {
		t.Fatalf("index 3 label = %q, want Options", options.Label)
	}
	items := options.Items
	if len(items) != 6 {
		t.Fatalf("options items len = %d, want configuration, preview settings, calibrate debounce, test keyboard, theme and reload configuration entries", len(items))
	}
	want := []string{keymap.ActionUIOpenConfig, keymap.ActionPreviewSettingsDialog, keymap.ActionUICalibrateDebounce, keymap.ActionUITestKeyboard, keymap.ActionUIOpenTheme, keymap.ActionUIReloadConfig}
	for i, a := range want {
		if items[i].Action != a {
			t.Fatalf("Options item %d = %q, want %q", i, items[i].Action, a)
		}
	}
}

func TestFunctionKeysFilePreviewStylePickerShowsEnterSave(t *testing.T) {
	t.Parallel()
	keys := FunctionKeysFilePreviewStylePicker()
	if len(keys) != 3 {
		t.Fatalf("FunctionKeysFilePreviewStylePicker len = %d, want Esc + Enter Save + F10", len(keys))
	}
	if keys[0] != FooterEscClose {
		t.Fatalf("footer[0] = %+v, want Esc Close", keys[0])
	}
	if keys[1].Key != tcell.KeyEnter || keys[1].KeyLabel != "Enter" || keys[1].Hint != "Save" {
		t.Fatalf("footer[1] = %+v, want Enter Save", keys[1])
	}
	if keys[2].Key != tcell.KeyF10 || keys[2].Hint != "Quit" {
		t.Fatalf("footer[2] = %+v, want F10 Quit", keys[2])
	}
}

func TestFunctionKeysFilePreviewViewShowsStyleF9(t *testing.T) {
	t.Parallel()
	keys := FunctionKeysFilePreviewView("Raw", false)
	if len(keys) != 9 {
		t.Fatalf("FunctionKeysFilePreviewView len = %d, want Esc + F1 Help + / Search + F4 Edit + F5 Reload + F6 Raw + F8 Delete this + F9 Style + F10", len(keys))
	}
	var f4, f5, f6, f8, f9 *FunctionKey
	for i := range keys {
		switch keys[i].Key {
		case tcell.KeyF4:
			f4 = &keys[i]
		case tcell.KeyF5:
			f5 = &keys[i]
		case tcell.KeyF6:
			f6 = &keys[i]
		case tcell.KeyF8:
			f8 = &keys[i]
		case tcell.KeyF9:
			f9 = &keys[i]
		}
	}
	if f4 == nil || f4.Hint != "Edit" {
		t.Fatalf("fullscreen file preview footer must advertise F4 Edit, got %+v", keys)
	}
	if f5 == nil || f5.Hint != "Reload" {
		t.Fatalf("fullscreen file preview footer must advertise F5 Reload, got %+v", keys)
	}
	if f6 == nil || f6.Hint != "Raw" {
		t.Fatalf("fullscreen file preview footer must advertise F6 Raw when rendered, got %+v", keys)
	}
	if f8 == nil || f8.Hint != "Delete this" {
		t.Fatalf("fullscreen file preview footer must advertise F8 Delete this, got %+v", keys)
	}
	if f9 == nil {
		t.Fatalf("fullscreen file preview footer must advertise F9 Style, got %+v", keys)
	}
	if f9.Hint != "Style" {
		t.Fatalf("F9 hint = %q, want Style", f9.Hint)
	}
}

func TestFunctionKeysFilePreviewViewOmitsEscCloseWhenLaunchedAsFileViewer(t *testing.T) {
	t.Parallel()
	keys := FunctionKeysFilePreviewView("Raw", true)
	if len(keys) != 8 {
		t.Fatalf("FunctionKeysFilePreviewView(launched) len = %d, want 8 (no Esc Close entry)", len(keys))
	}
	for _, k := range keys {
		if k == FooterEscClose {
			t.Fatalf("footer must omit Esc Close when launched as a standalone file viewer, got %+v", keys)
		}
	}

	keys = FunctionKeysFilePreviewView("Raw", false)
	if keys[0] != FooterEscClose {
		t.Fatalf("footer[0] = %+v, want Esc Close when not launched as a standalone file viewer", keys[0])
	}
}

func TestFunctionKeysFilePreviewViewShowsRenderWhenRaw(t *testing.T) {
	t.Parallel()
	keys := FunctionKeysFilePreviewView("Render", false)
	for i := range keys {
		if keys[i].Key == tcell.KeyF6 {
			if keys[i].Hint != "Render" {
				t.Fatalf("F6 hint = %q, want Render when already showing raw source", keys[i].Hint)
			}
			return
		}
	}
	t.Fatal("fullscreen file preview footer must advertise F6 when raw")
}

func TestFunctionKeysFilePreviewViewHidesRawWhenNotEligible(t *testing.T) {
	t.Parallel()
	eligible := FunctionKeysFilePreviewView("Raw", false)
	ineligible := FunctionKeysFilePreviewView("", false)
	if len(ineligible) != len(eligible)-1 {
		t.Fatalf("FunctionKeysFilePreviewView(empty hint) len = %d, want %d (eligible minus F6)", len(ineligible), len(eligible)-1)
	}
	for _, k := range ineligible {
		if k.Key == tcell.KeyF6 {
			t.Fatalf("footer must omit F6 when the file isn't markdown-renderable, got %+v", ineligible)
		}
	}
}

func TestFunctionKeysSelectedStripView(t *testing.T) {
	t.Parallel()
	keys := FunctionKeysSelectedStripView("C-u", "M-t", false, false)
	if len(keys) != 8 {
		t.Fatalf("len = %d, want F1 + F2 + F3 + F4 + F7 + clear + tree + F10", len(keys))
	}
	if keys[0].KeyLabel != "F1" || keys[0].Hint != "Help" {
		t.Fatalf("F1 = %+v", keys[0])
	}
	if keys[1].KeyLabel != "F2" || keys[1].Hint != "Parent dirs" {
		t.Fatalf("F2 = %+v", keys[1])
	}
	if keys[2].KeyLabel != "F3" || keys[2].Hint != "View" {
		t.Fatalf("F3 = %+v", keys[2])
	}
	if keys[3].KeyLabel != "F4" || keys[3].Hint != "Edit" {
		t.Fatalf("F4 = %+v", keys[3])
	}
	if keys[4].KeyLabel != "F7" || keys[4].Hint != "Go to root" || keys[4].ActionID != keymap.ActionPanelOpenSelectedRoot {
		t.Fatalf("F7 = %+v", keys[4])
	}
	if keys[5].KeyLabel != "C-u" || keys[5].Hint != "Unselect all" {
		t.Fatalf("clear selection = %+v", keys[5])
	}
	if keys[6].KeyLabel != "M-t" || keys[6].Hint != "Tree" {
		t.Fatalf("tree toggle = %+v", keys[6])
	}
	if keys[7].KeyLabel != "F10" || keys[7].Hint != "Quit" {
		t.Fatalf("F10 = %+v", keys[7])
	}
	for _, fk := range keys {
		if fk.Key == tcell.KeyEsc || fk.Key == tcell.KeyF9 {
			t.Fatalf("strip footer must not list Esc/F9, got %+v", keys)
		}
	}
	empty := FunctionKeysSelectedStripView("", "", false, false)
	if len(empty) != 6 {
		t.Fatalf("empty clear label len = %d, want F1 + F2 + F3 + F4 + F7 + F10", len(empty))
	}
	dedup := FunctionKeysSelectedStripView("C-u", "M-t", false, true)
	if len(dedup) != 5 || dedup[0].KeyLabel != "F1" || dedup[1].KeyLabel != "F3" || dedup[2].Hint != "Unselect all" || dedup[3].Hint != "Tree" || dedup[4].KeyLabel != "F10" {
		t.Fatalf("dedup strip footer = %+v, want F1 + F3 + clear + tree + F10", dedup)
	}
	if tree := FunctionKeysSelectedStripView("C-u", "M-t", true, false); tree[6].Hint != "Flat" {
		t.Fatalf("tree-mode toggle = %+v, want hint Flat", tree[6])
	}
}

func TestFunctionKeysJobsDetailViewTickrateKeysReplay(t *testing.T) {
	t.Parallel()
	for _, fk := range FunctionKeysJobsDetailView {
		if fk.KeyLabel != "+" && fk.KeyLabel != "-" {
			continue
		}
		ev, ok := fk.Event()
		if !ok || ev.Key() != tcell.KeyRune || string(tcellshim.EventRune(ev)) != fk.KeyLabel {
			t.Fatalf("%q footer click event = %v, %v", fk.KeyLabel, ev, ok)
		}
	}
}

func TestFunctionKeysJobsViewHidesInapplicableActions(t *testing.T) {
	hints := func(avail JobActions) map[string]string {
		out := map[string]string{}
		for _, fk := range FunctionKeysJobsView(avail) {
			out[fk.ActionID] = fk.Hint
		}
		return out
	}
	conditional := []string{
		keymap.ActionJobsCancel, keymap.ActionJobsSoftStop, keymap.ActionJobsPause,
		keymap.ActionJobsResume, keymap.ActionJobsQueueUp, keymap.ActionJobsQueueDown,
		keymap.ActionJobsUndo, keymap.ActionJobsShowResults, keymap.ActionJobsClearFinished,
	}
	none := hints(JobActions{})
	for _, id := range conditional {
		if _, ok := none[id]; ok {
			t.Errorf("%s shows with no applicable actions", id)
		}
	}
	for _, id := range []string{keymap.ActionAppShowHelp, keymap.ActionJobsResultFilter, keymap.ActionAppOpenMenu, keymap.ActionAppQuit} {
		if _, ok := none[id]; !ok {
			t.Errorf("%s is missing; it does not depend on the selected job", id)
		}
	}
	running := hints(JobActions{Cancel: true, SoftStop: true})
	if _, ok := running[keymap.ActionJobsResume]; ok {
		t.Error("Resume shows on a running job")
	}
	if _, ok := running[keymap.ActionJobsPause]; ok {
		t.Error("Pause shows on a running job")
	}
	if got := hints(JobActions{Resume: true})[keymap.ActionJobsResume]; got != "Resume" {
		t.Errorf("paused job Resume hint = %q, want Resume", got)
	}
	if got := hints(JobActions{Retry: true})[keymap.ActionJobsResume]; got != "Retry" {
		t.Errorf("failed job Resume hint = %q, want Retry", got)
	}
	if _, ok := hints(JobActions{Results: true})[keymap.ActionJobsShowResults]; !ok {
		t.Error("the results key is missing for a job with results")
	}
}
