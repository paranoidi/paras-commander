package keymap

import (
	"bytes"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v3"
	"github.com/paranoidi/paras-commander/internal/config"
)

func TestAllShortcutTablePathsMatchOverlayRegistry(t *testing.T) {
	overlaySet := make(map[string]struct{}, len(overlayRegistry))
	for _, spec := range overlayRegistry {
		overlaySet[spec.TableName] = struct{}{}
	}
	for _, path := range AllShortcutTablePaths() {
		if path == MainShortcutsTable {
			continue
		}
		if _, ok := overlaySet[path]; !ok {
			t.Fatalf("shortcut table %q missing from overlay registry", path)
		}
	}
	for _, name := range OverlayTableNames() {
		found := false
		for _, path := range AllShortcutTablePaths() {
			if path == name {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("overlay table %q missing from AllShortcutTablePaths", name)
		}
	}
}

func TestParseKeyRejectsMultiStroke(t *testing.T) {
	_, err := ParseKey("C-x c")
	if err == nil {
		t.Fatal("ParseKey() error = nil, want error")
	}
}

func TestFormatChordCtrlSpace(t *testing.T) {
	ch, err := ParseKey("C-space")
	if err != nil {
		t.Fatalf("ParseKey: %v", err)
	}
	if got := FormatChord(ch); got != "C-Space" {
		t.Fatalf("FormatChord(C-space) = %q, want C-Space", got)
	}
}

func TestFormatChordCtrlAltSpace(t *testing.T) {
	ch, err := ParseKey("C-M-space")
	if err != nil {
		t.Fatalf("ParseKey: %v", err)
	}
	if got := FormatChord(ch); got != "C-M-Space" {
		t.Fatalf("FormatChord(C-M-space) = %q, want C-M-Space", got)
	}
}

func TestFormatChordSpace(t *testing.T) {
	ch, err := ParseKey("space")
	if err != nil {
		t.Fatalf("ParseKey: %v", err)
	}
	if got := FormatChord(ch); got != "Space" {
		t.Fatalf("FormatChord(space) = %q, want Space", got)
	}
}

func TestFormatChordKeepsLetterCase(t *testing.T) {
	for _, tc := range []struct{ in, want string }{
		{"M-m", "M-m"},
		{"M-M", "M-M"},
		{"M-S-m", "M-M"},
		{"C-f", "C-f"},
		{"C-F", "C-f"},
		{"M-C-d", "C-M-d"},
		{"S-M-,", "M-S-,"},
		{"S-tab", "S-Tab"},
		{"S-F5", "S-F5"},
		{"M-left", "M-←"},
	} {
		ch, err := ParseKey(tc.in)
		if err != nil {
			t.Fatalf("ParseKey(%q): %v", tc.in, err)
		}
		if got := FormatChord(ch); got != tc.want {
			t.Fatalf("FormatChord(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestParseKeyNamedAndModifiers(t *testing.T) {
	tests := []struct {
		input string
		want  Chord
	}{
		{input: "F10", want: Chord{Key: tcell.KeyF10}},
		{input: "S-F6", want: Chord{Key: tcell.KeyF6, Mod: tcell.ModShift}},
		{input: "S-F10", want: Chord{Key: tcell.KeyF10, Mod: tcell.ModShift}},
		{input: "pgup", want: Chord{Key: tcell.KeyPgUp}},
		{input: "C-d", want: Chord{Key: tcell.KeyCtrlD}},
		{input: "C-space", want: Chord{Key: tcell.KeyNUL}},
		{input: "C-M-space", want: Chord{Key: tcell.KeyNUL, Mod: tcell.ModAlt}},
		{input: "C-M-d", want: Chord{Key: tcell.KeyCtrlD, Mod: tcell.ModAlt}},
		{input: "M-left", want: Chord{Key: tcell.KeyLeft, Mod: tcell.ModAlt}},
		{input: "M-C-left", want: Chord{Key: tcell.KeyLeft, Mod: tcell.ModAlt | tcell.ModCtrl}},
		{input: "M-S-left", want: Chord{Key: tcell.KeyLeft, Mod: tcell.ModAlt | tcell.ModShift}},
		{input: "M-C-right", want: Chord{Key: tcell.KeyRight, Mod: tcell.ModAlt | tcell.ModCtrl}},
		{input: "C-up", want: Chord{Key: tcell.KeyUp, Mod: tcell.ModCtrl}},
		{input: "C-down", want: Chord{Key: tcell.KeyDown, Mod: tcell.ModCtrl}},
		{input: "S-tab", want: Chord{Key: tcell.KeyBacktab}},
		{input: "delete", want: Chord{Key: tcell.KeyDelete}},
		{input: "S-d", want: Chord{Key: tcell.KeyRune, Rune: 'D'}},
		{input: "M-S-d", want: Chord{Key: tcell.KeyRune, Rune: 'D', Mod: tcell.ModAlt}},
		{input: "M-S-D", want: Chord{Key: tcell.KeyRune, Rune: 'D', Mod: tcell.ModAlt}},
	}
	for _, tt := range tests {
		got, err := ParseKey(tt.input)
		if err != nil {
			t.Fatalf("ParseKey(%q) error = %v", tt.input, err)
		}
		if got != tt.want {
			t.Fatalf("ParseKey(%q) = %+v, want %+v", tt.input, got, tt.want)
		}
	}
}

func TestBuildDetectsCrossActionConflict(t *testing.T) {
	_, err := Build(map[string][]string{
		ActionAppQuit:     {"F10"},
		ActionAppOpenMenu: {"F10"},
	})
	if err == nil {
		t.Fatal("Build() error = nil, want conflict")
	}
}

func TestBuildDetectsDuplicateWithinAction(t *testing.T) {
	_, err := Build(map[string][]string{
		ActionAppQuit: {"F10", "F10"},
	})
	if err == nil {
		t.Fatal("Build() error = nil, want duplicate")
	}
}

func TestBuildRejectsUnknownAction(t *testing.T) {
	_, err := Build(map[string][]string{
		"not.real.action": {"F1"},
	})
	if err == nil {
		t.Fatal("Build() error = nil, want unknown action")
	}
}

func TestDefaultLookupMatchesSimulationKeys(t *testing.T) {
	m, err := Default()
	if err != nil {
		t.Fatalf("Default() error = %v", err)
	}
	tests := []struct {
		ev       *tcell.EventKey
		wantID   string
		wantBool bool
	}{
		{tcell.NewEventKey(tcell.KeyF10, "", tcell.ModNone), ActionAppQuit, true},
		{tcell.NewEventKey(tcell.KeyF10, "", tcell.ModShift), ActionAppQuitImmediate, true},
		{tcell.NewEventKey(tcell.KeyCtrlD, "", tcell.ModNone), ActionFileDelete, true},
		{tcell.NewEventKey(tcell.KeyCtrlD, "", tcell.ModCtrl), ActionFileDelete, true},
		{tcell.NewEventKey(tcell.KeyRune, string(rune(0x04)), tcell.ModCtrl), ActionFileDelete, true},
		{tcell.NewEventKey(tcell.KeyRune, "d", tcell.ModCtrl), ActionFileDelete, true},
		{tcell.NewEventKey(tcell.KeyRune, "d", tcell.ModAlt), ActionPanelDiskUsageScan, true},
		{tcell.NewEventKey(tcell.KeyCtrlD, "", tcell.ModAlt|tcell.ModCtrl), ActionPanelDiskUsageClear, true},
		{tcell.NewEventKey(tcell.KeyCtrlP, "", tcell.ModNone), ActionFileDuplicate, true},
		{tcell.NewEventKey(tcell.KeyLeft, "", tcell.ModAlt|tcell.ModCtrl), ActionPanelTreeCollapseAll, true},
		{tcell.NewEventKey(tcell.KeyLeft, "", tcell.ModAlt|tcell.ModShift), ActionPanelTreeCollapseAllFull, true},
		{tcell.NewEventKey(tcell.KeyRight, "", tcell.ModAlt|tcell.ModCtrl), ActionPanelTreeExpandAllShallow, true},
		{tcell.NewEventKey(tcell.KeyLeft, "", tcell.ModCtrl), ActionPanelTreeCollapse, true},
		{tcell.NewEventKey(tcell.KeyRight, "", tcell.ModCtrl), ActionPanelTreeExpand, true},
		{tcell.NewEventKey(tcell.KeyUp, "", tcell.ModAlt), ActionPanelTreePrevSiblingDir, true},
		{tcell.NewEventKey(tcell.KeyDown, "", tcell.ModAlt), ActionPanelTreeNextSiblingDir, true},
		{tcell.NewEventKey(tcell.KeyRight, "", tcell.ModAlt), ActionNavForward, true},
		{tcell.NewEventKey(tcell.KeyLeft, "", tcell.ModAlt), ActionNavBackward, true},
		{tcell.NewEventKey(tcell.KeyRune, "h", tcell.ModAlt), ActionPanelHistoryDialog, true},
		{tcell.NewEventKey(tcell.KeyCtrlH, "", tcell.ModCtrl), ActionPanelHistoryDialog, true},
		{tcell.NewEventKey(tcell.KeyCtrlF, "", tcell.ModCtrl), ActionPanelFindDialog, true},
		{tcell.NewEventKey(tcell.KeyCtrlL, "", tcell.ModCtrl), ActionFileSymlink, true},
		{tcell.NewEventKey(tcell.KeyCtrlF, "", tcell.ModAlt|tcell.ModCtrl), ActionPanelFindDuplicates, true},
		{tcell.NewEventKey(tcell.KeyRune, string(rune(0x06)), tcell.ModCtrl), ActionPanelFindDialog, true},
		{tcell.NewEventKey(tcell.KeyBackspace2, "", tcell.ModNone), ActionNavParent, true},
		{tcell.NewEventKey(tcell.KeyRune, "+", tcell.ModAlt), ActionGitStage, true},
		{tcell.NewEventKey(tcell.KeyRune, "-", tcell.ModAlt), ActionGitUnstage, true},
		{tcell.NewEventKey(tcell.KeyRune, "-", tcell.ModNone), ActionPanelUnselectGroup, true},
		{tcell.NewEventKey(tcell.KeyRune, "+", tcell.ModNone), ActionPanelSelectGroup, true},
		{tcell.NewEventKey(tcell.KeyRune, "+", tcell.ModShift), ActionPanelSelectGroup, true},
		{tcell.NewEventKey(tcell.KeyCtrlS, "", tcell.ModNone), ActionPanelFocusSelected, true},
		{tcell.NewEventKey(tcell.KeyCtrlS, "", tcell.ModCtrl), ActionPanelFocusSelected, true},
		{tcell.NewEventKey(tcell.KeyRune, "*", tcell.ModNone), ActionPanelInvertSelection, true},
		{tcell.NewEventKey(tcell.KeyRune, "*", tcell.ModShift), ActionPanelInvertSelection, true},
		{tcell.NewEventKey(tcell.KeyF3, "", tcell.ModNone), ActionFileView, true},
		{tcell.NewEventKey(tcell.KeyF3, "", tcell.ModShift), ActionFileQuickView, true},
		{tcell.NewEventKey(tcell.KeyF2, "", tcell.ModNone), ActionAppUserMenu, true},
		{tcell.NewEventKey(tcell.KeyRune, "§", tcell.ModNone), ActionPanelViMotionToggle, true},
		{tcell.NewEventKey(tcell.KeyRune, "`", tcell.ModNone), ActionPanelViMotionToggle, true},
		{tcell.NewEventKey(tcell.KeyRune, ";", tcell.ModNone), ActionAppUserMenu, true},
		{tcell.NewEventKey(tcell.KeyRune, ":", tcell.ModNone), ActionAppLeaderMenu, true},
		{tcell.NewEventKey(tcell.KeyF2, "", tcell.ModShift), ActionAppUserMenuEdit, true},
		{tcell.NewEventKey(tcell.KeyF4, "", tcell.ModNone), ActionFileEdit, true},
		{tcell.NewEventKey(tcell.KeyF5, "", tcell.ModShift), ActionFileDuplicate, true},
		{tcell.NewEventKey(tcell.KeyF6, "", tcell.ModNone), ActionMove, true},
		{tcell.NewEventKey(tcell.KeyF6, "", tcell.ModShift), ActionFileRename, true},
		{tcell.NewEventKey(tcell.KeyF7, "", tcell.ModNone), ActionFileMkdir, true},
		{tcell.NewEventKey(tcell.KeyF7, "", tcell.ModShift), ActionFileMkdirOpenInOther, true},
		{tcell.NewEventKey(tcell.KeyDelete, "", tcell.ModNone), ActionFileDelete, true},
		{tcell.NewEventKey(tcell.KeyF8, "", tcell.ModNone), ActionFileDelete, true},
		{tcell.NewEventKey(tcell.KeyRune, "x", tcell.ModAlt), ActionPanelExternalBrowser, true},
		{tcell.NewEventKey(tcell.KeyRune, "e", tcell.ModAlt), ActionFileEdit, true},
		{tcell.NewEventKey(tcell.KeyCtrlO, "", tcell.ModNone), ActionAppDropToShell, true},
		{tcell.NewEventKey(tcell.KeyCtrlO, "", tcell.ModCtrl), ActionAppDropToShell, true},
		{tcell.NewEventKey(tcell.KeyRune, string(rune(0x0f)), tcell.ModCtrl), ActionAppDropToShell, true},
		{tcell.NewEventKey(tcell.KeyCtrlP, "", tcell.ModAlt), ActionTerminalTogglePanel, true},
		{tcell.NewEventKey(tcell.KeyCtrlP, "", tcell.ModAlt|tcell.ModCtrl), ActionTerminalTogglePanel, true},
		{tcell.NewEventKey(tcell.KeyRune, "p", tcell.ModAlt), ActionTerminalFocus, true},
		{tcell.NewEventKey(tcell.KeyRune, "y", tcell.ModAlt), ActionPanelToggleSync, true},
		{tcell.NewEventKey(tcell.KeyRune, "o", tcell.ModMeta), ActionPanelOpenDirInOther, true},
		{tcell.NewEventKey(tcell.KeyRune, "i", tcell.ModMeta), ActionPanelOpenActivePathInOther, true},
		{tcell.NewEventKey(tcell.KeyRune, "o", tcell.ModMeta|tcell.ModAlt), ActionPanelOpenDirInOther, true},
		{tcell.NewEventKey(tcell.KeyLeft, "", tcell.ModShift), ActionOpenInPrimary, true},
		{tcell.NewEventKey(tcell.KeyRight, "", tcell.ModShift), ActionOpenInSecondary, true},
		{tcell.NewEventKey(tcell.KeyCtrlO, "", tcell.ModAlt|tcell.ModCtrl), ActionPanelOpenDirInOtherNewTab, true},
		{tcell.NewEventKey(tcell.KeyCtrlO, "", tcell.ModAlt|tcell.ModCtrl|tcell.ModShift), ActionPanelOpenDirInOtherFocus, true},
		{tcell.NewEventKey(tcell.KeyTab, "", tcell.ModAlt), "", false},
		{tcell.NewEventKey(tcell.KeyCtrlI, "", tcell.ModAlt|tcell.ModCtrl), ActionPanelOpenActivePathInOtherNewTab, true},
		{tcell.NewEventKey(tcell.KeyDown, "", tcell.ModShift), ActionPanelOpenActivePathInOther, true},
		{tcell.NewEventKey(tcell.KeyRune, "s", tcell.ModAlt), ActionPanelSortDialog, true},
		{tcell.NewEventKey(tcell.KeyCtrlS, "", tcell.ModAlt), ActionPanelOpenSelectedRoot, true},
		{tcell.NewEventKey(tcell.KeyRune, "s", tcell.ModAlt|tcell.ModCtrl), ActionPanelOpenSelectedRoot, true},
		{tcell.NewEventKey(tcell.KeyRune, ",", tcell.ModAlt|tcell.ModShift), ActionPanelMetaEdit, true},
		{tcell.NewEventKey(tcell.KeyRune, ";", tcell.ModAlt), ActionPanelMetaEdit, true},
		{tcell.NewEventKey(tcell.KeyRune, ",", tcell.ModAlt), ActionPanelColumns, true},
		{tcell.NewEventKey(tcell.KeyNUL, "", tcell.ModNone), ActionPanelToggleSplitOrientation, true},
		{tcell.NewEventKey(tcell.KeyNUL, "", tcell.ModCtrl), ActionPanelToggleSplitOrientation, true},
		{tcell.NewEventKey(tcell.KeyNUL, "", tcell.ModNone), ActionPanelToggleSplitOrientation, true},
		{tcell.NewEventKey(tcell.KeyRune, "", tcell.ModNone), ActionPanelToggleSplitOrientation, true},
		{tcell.NewEventKey(tcell.KeyRune, " ", tcell.ModCtrl), ActionPanelToggleSplitOrientation, true},
		{tcell.NewEventKey(tcell.KeyNUL, "", tcell.ModAlt), ActionPanelSwapPanes, true},
		{tcell.NewEventKey(tcell.KeyNUL, "", tcell.ModAlt), ActionPanelSwapPanes, true},
		{tcell.NewEventKey(tcell.KeyRune, " ", tcell.ModCtrl|tcell.ModAlt), ActionPanelSwapPanes, true},
	}
	for _, tt := range tests {
		id, ok := m.Lookup(tt.ev)
		if ok != tt.wantBool || id != tt.wantID {
			t.Fatalf("Lookup() = %q %v, want %q %v", id, ok, tt.wantID, tt.wantBool)
		}
	}
}

func TestDefaultJobsOverlayMapsF8ToClearFinished(t *testing.T) {
	bundle, err := DefaultBundle()
	if err != nil {
		t.Fatalf("DefaultBundle: %v", err)
	}
	id, ok := bundle.Jobs.Lookup(tcell.NewEventKey(tcell.KeyF8, "", tcell.ModNone))
	if !ok || id != ActionJobsClearFinished {
		t.Fatalf("jobs overlay F8 = %q %v, want jobs.clear-finished", id, ok)
	}
	id, ok = bundle.Global.Lookup(tcell.NewEventKey(tcell.KeyF8, "", tcell.ModNone))
	if !ok || id != ActionFileDelete {
		t.Fatalf("global F8 = %q %v, want file.delete", id, ok)
	}
}

func TestDefaultOverlayMapsLeftToCloseView(t *testing.T) {
	bundle, err := DefaultBundle()
	if err != nil {
		t.Fatalf("DefaultBundle: %v", err)
	}
	left := tcell.NewEventKey(tcell.KeyLeft, "", tcell.ModNone)
	cases := []struct {
		name string
		m    *Map
		want string
	}{
		{"jobs", bundle.Jobs, ActionJobsClose},
		{"commands", bundle.Commands, ActionCommandsClose},
		{"messages", bundle.Messages, ActionMessagesClose},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			id, ok := tc.m.Lookup(left)
			if !ok || id != tc.want {
				t.Fatalf("overlay left = %q %v, want %q", id, ok, tc.want)
			}
		})
	}
	id, ok := bundle.Dedup.Lookup(left)
	if !ok || id != ActionDedupCollapse {
		t.Fatalf("dedup overlay left = %q %v, want dedup.collapse", id, ok)
	}
	right := tcell.NewEventKey(tcell.KeyRight, "", tcell.ModNone)
	id, ok = bundle.Dedup.Lookup(right)
	if !ok || id != ActionDedupToggleNode {
		t.Fatalf("dedup overlay right = %q %v, want dedup.toggle-node", id, ok)
	}
}

func TestDefaultMessagesOverlayMapsF8ToClear(t *testing.T) {
	bundle, err := DefaultBundle()
	if err != nil {
		t.Fatalf("DefaultBundle: %v", err)
	}
	id, ok := bundle.Messages.Lookup(tcell.NewEventKey(tcell.KeyF8, "", tcell.ModNone))
	if !ok || id != ActionMessagesClear {
		t.Fatalf("messages overlay F8 = %q %v, want messages.clear", id, ok)
	}
	id, ok = bundle.Global.Lookup(tcell.NewEventKey(tcell.KeyF8, "", tcell.ModNone))
	if !ok || id != ActionFileDelete {
		t.Fatalf("global F8 = %q %v, want file.delete", id, ok)
	}
}

func TestLoadFromPathsUsesDefaultsWhenMissing(t *testing.T) {
	dir := t.TempDir()
	bundle, err := LoadFromPaths(config.Paths{ConfigDir: dir, KeybindingsFile: filepath.Join(dir, "absent.toml")})
	if err != nil {
		t.Fatalf("LoadFromPaths() error = %v", err)
	}
	// Ctrl+R defaults to jobs.resume — a jobs-view-only chord that
	// lives in the overlay map only after the unification refactor.
	id, ok := bundle.Jobs.Lookup(tcell.NewEventKey(tcell.KeyCtrlR, "", tcell.ModNone))
	if !ok || id != ActionJobsResume {
		t.Fatalf("Jobs.Lookup(ctrl-r) = %q %v, want jobs.resume", id, ok)
	}
	id, ok = bundle.Global.Lookup(tcell.NewEventKey(tcell.KeyCtrlR, "", tcell.ModNone))
	if !ok || id != ActionFileRename {
		t.Fatalf("Global.Lookup(ctrl-r) = %q %v, want %q", id, ok, ActionFileRename)
	}
	id, ok = bundle.Global.Lookup(tcell.NewEventKey(tcell.KeyRune, "r", tcell.ModAlt))
	if !ok || id != ActionRemoteSFTPLink {
		t.Fatalf("Global.Lookup(alt+r) = %q %v, want %q", id, ok, ActionRemoteSFTPLink)
	}
	id, ok = bundle.Global.Lookup(tcell.NewEventKey(tcell.KeyCtrlR, "", tcell.ModAlt|tcell.ModCtrl))
	if !ok || id != ActionFileRunForEach {
		t.Fatalf("Lookup(alt+ctrl+r) = %q %v, want %q", id, ok, ActionFileRunForEach)
	}
}

func TestDialogInputOverlayDefaultsResolveCtrlRAndCtrlD(t *testing.T) {
	dir := t.TempDir()
	bundle, err := LoadFromPaths(config.Paths{ConfigDir: dir, KeybindingsFile: filepath.Join(dir, "absent.toml")})
	if err != nil {
		t.Fatalf("LoadFromPaths() error = %v", err)
	}
	if bundle.DialogInput == nil {
		t.Fatal("bundle.DialogInput is nil, want populated overlay")
	}
	cases := []struct {
		name string
		ev   *tcell.EventKey
	}{
		{"ctrl-r", tcell.NewEventKey(tcell.KeyCtrlR, "", tcell.ModNone)},
		{"ctrl-d", tcell.NewEventKey(tcell.KeyCtrlD, "", tcell.ModNone)},
		{"rune-r-ctrl", tcell.NewEventKey(tcell.KeyRune, "r", tcell.ModCtrl)},
		{"rune-d-ctrl", tcell.NewEventKey(tcell.KeyRune, "d", tcell.ModCtrl)},
	}
	for _, tc := range cases {
		id, ok := bundle.DialogInput.Lookup(tc.ev)
		if !ok || id != ActionDialogInputRestoreDefault {
			t.Fatalf("DialogInput.Lookup(%s) = %q %v, want %q", tc.name, id, ok, ActionDialogInputRestoreDefault)
		}
	}
	wordCases := []struct {
		name string
		ev   *tcell.EventKey
		want string
	}{
		{"ctrl-w", tcell.NewEventKey(tcell.KeyCtrlW, "", tcell.ModNone), ActionDialogInputKillWordBackward},
		{"alt-backspace", tcell.NewEventKey(tcell.KeyBackspace, "", tcell.ModAlt), ActionDialogInputKillWordBackward},
		{"alt-backspace2", tcell.NewEventKey(tcell.KeyBackspace2, "", tcell.ModAlt), ActionDialogInputKillWordBackward},
		{"alt-d", tcell.NewEventKey(tcell.KeyRune, "d", tcell.ModAlt), ActionDialogInputKillWordForward},
		{"ctrl-u", tcell.NewEventKey(tcell.KeyCtrlU, "", tcell.ModNone), ActionDialogInputKillLineBackward},
		{"ctrl-k", tcell.NewEventKey(tcell.KeyCtrlK, "", tcell.ModNone), ActionDialogInputKillLineForward},
		{"ctrl-l", tcell.NewEventKey(tcell.KeyCtrlL, "", tcell.ModNone), ActionDialogInputKillLine},
		{"ctrl-y", tcell.NewEventKey(tcell.KeyCtrlY, "", tcell.ModNone), ActionDialogInputYank},
		{"alt-b", tcell.NewEventKey(tcell.KeyRune, "b", tcell.ModAlt), ActionDialogInputBackwardWord},
		{"alt-f", tcell.NewEventKey(tcell.KeyRune, "f", tcell.ModAlt), ActionDialogInputForwardWord},
		{"ctrl-a", tcell.NewEventKey(tcell.KeyCtrlA, "", tcell.ModCtrl), ActionDialogInputLineStart},
		{"ctrl-e", tcell.NewEventKey(tcell.KeyCtrlE, "", tcell.ModCtrl), ActionDialogInputLineEnd},
		{"alt-u", tcell.NewEventKey(tcell.KeyRune, "u", tcell.ModAlt), ActionDialogInputUpcaseWord},
		{"alt-l", tcell.NewEventKey(tcell.KeyRune, "l", tcell.ModAlt), ActionDialogInputDowncaseWord},
		{"alt-t", tcell.NewEventKey(tcell.KeyRune, "t", tcell.ModAlt), ActionDialogInputCapitalizeWord},
	}
	for _, tc := range wordCases {
		id, ok := bundle.DialogInput.Lookup(tc.ev)
		if !ok || id != tc.want {
			t.Fatalf("DialogInput.Lookup(%s) = %q %v, want %q", tc.name, id, ok, tc.want)
		}
	}
}

func TestDialogInputOverlayRejectsNonInputActions(t *testing.T) {
	dir := t.TempDir()
	keybindings := filepath.Join(dir, "keybindings.toml")
	body := "[dialog.input]\n" +
		"jobs.cancel = [\"C-r\"]\n"
	if err := os.WriteFile(keybindings, []byte(body), 0o600); err != nil {
		t.Fatalf("write keybindings: %v", err)
	}
	_, err := LoadFromPaths(config.Paths{ConfigDir: dir, KeybindingsFile: keybindings})
	if err == nil {
		t.Fatal("LoadFromPaths: want error for non-ui.input.* action in [dialog.input]")
	}
}

func TestRenameDialogOverlayRejectsNonRenameActions(t *testing.T) {
	dir := t.TempDir()
	keybindings := filepath.Join(dir, "keybindings.toml")
	body := "[dialog.rename]\n" +
		"jobs.cancel = [\"C-r\"]\n"
	if err := os.WriteFile(keybindings, []byte(body), 0o600); err != nil {
		t.Fatalf("write keybindings: %v", err)
	}
	_, err := LoadFromPaths(config.Paths{ConfigDir: dir, KeybindingsFile: keybindings})
	if err == nil {
		t.Fatal("LoadFromPaths: want error for invalid action in [dialog.rename]")
	}
}

func TestMassRenameDialogOverlayRejectsNonMassRenameActions(t *testing.T) {
	dir := t.TempDir()
	keybindings := filepath.Join(dir, "keybindings.toml")
	body := "[dialog.mass_rename]\n" +
		"jobs.cancel = [\"C-r\"]\n"
	if err := os.WriteFile(keybindings, []byte(body), 0o600); err != nil {
		t.Fatalf("write keybindings: %v", err)
	}
	_, err := LoadFromPaths(config.Paths{ConfigDir: dir, KeybindingsFile: keybindings})
	if err == nil {
		t.Fatal("LoadFromPaths: want error for invalid action in [dialog.mass_rename]")
	}
}

func TestMkdirDialogOverlayRejectsNonMkdirActions(t *testing.T) {
	dir := t.TempDir()
	keybindings := filepath.Join(dir, "keybindings.toml")
	body := "[dialog.mkdir]\n" +
		"jobs.cancel = [\"C-r\"]\n"
	if err := os.WriteFile(keybindings, []byte(body), 0o600); err != nil {
		t.Fatalf("write keybindings: %v", err)
	}
	_, err := LoadFromPaths(config.Paths{ConfigDir: dir, KeybindingsFile: keybindings})
	if err == nil {
		t.Fatal("LoadFromPaths: want error for invalid action in [dialog.mkdir]")
	}
}

func TestParseKeybindingsRejectsLegacyActionKeys(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "keybindings.toml")
	if err := writeFile(path, `[action_keys]
"app.quit" = ["F10"]
`); err != nil {
		t.Fatal(err)
	}
	_, err := LoadFromPaths(config.Paths{KeybindingsFile: path})
	if err == nil {
		t.Fatal("LoadFromPaths: want error for legacy [action_keys] section")
	}
}

func TestDefaultBundleRenameDialogOverlayF2F3(t *testing.T) {
	bundle, err := DefaultBundle()
	if err != nil {
		t.Fatalf("DefaultBundle: %v", err)
	}
	id, ok := bundle.RenameDialog.Lookup(tcell.NewEventKey(tcell.KeyF2, "", tcell.ModNone))
	if !ok || id != ActionFileRenameOpenSanitize {
		t.Fatalf("RenameDialog F2 = %q %v, want %q", id, ok, ActionFileRenameOpenSanitize)
	}
	id, ok = bundle.RenameDialog.Lookup(tcell.NewEventKey(tcell.KeyF3, "", tcell.ModNone))
	if !ok || id != ActionFileRenameOpenSlugify {
		t.Fatalf("RenameDialog F3 = %q %v, want %q", id, ok, ActionFileRenameOpenSlugify)
	}
}

func TestDefaultBundleMassRenameDialogOverlayF2F3F5F8(t *testing.T) {
	bundle, err := DefaultBundle()
	if err != nil {
		t.Fatalf("DefaultBundle: %v", err)
	}
	id, ok := bundle.MassRenameDialog.Lookup(tcell.NewEventKey(tcell.KeyF2, "", tcell.ModNone))
	if !ok || id != ActionFileMassRenameLoadPattern {
		t.Fatalf("MassRenameDialog F2 = %q %v, want %q", id, ok, ActionFileMassRenameLoadPattern)
	}
	id, ok = bundle.MassRenameDialog.Lookup(tcell.NewEventKey(tcell.KeyF3, "", tcell.ModNone))
	if !ok || id != ActionFileMassRenameHistory {
		t.Fatalf("MassRenameDialog F3 = %q %v, want %q", id, ok, ActionFileMassRenameHistory)
	}
	id, ok = bundle.MassRenameDialog.Lookup(tcell.NewEventKey(tcell.KeyF5, "", tcell.ModNone))
	if !ok || id != ActionFileMassRenameSavePattern {
		t.Fatalf("MassRenameDialog F5 = %q %v, want %q", id, ok, ActionFileMassRenameSavePattern)
	}
	id, ok = bundle.MassRenameDialog.Lookup(tcell.NewEventKey(tcell.KeyF8, "", tcell.ModNone))
	if !ok || id != ActionFileMassRenameDeletePattern {
		t.Fatalf("MassRenameDialog F8 = %q %v, want %q", id, ok, ActionFileMassRenameDeletePattern)
	}
}

func TestAllowedInMassRenameDialogOverlayRejectsForeignActions(t *testing.T) {
	if AllowedInMassRenameDialogOverlay(ActionBookmarkDelete) {
		t.Fatal("AllowedInMassRenameDialogOverlay should reject foreign actions")
	}
	if !AllowedInMassRenameDialogOverlay(ActionFileMassRenameSavePattern) {
		t.Fatal("AllowedInMassRenameDialogOverlay should accept file.mass-rename.save-pattern")
	}
}

func TestRunForEachDialogOverlayRejectsNonRunForEachActions(t *testing.T) {
	dir := t.TempDir()
	keybindings := filepath.Join(dir, "keybindings.toml")
	body := "[dialog.run_for_each]\n" +
		"jobs.cancel = [\"C-r\"]\n"
	if err := os.WriteFile(keybindings, []byte(body), 0o600); err != nil {
		t.Fatalf("write keybindings: %v", err)
	}
	_, err := LoadFromPaths(config.Paths{ConfigDir: dir, KeybindingsFile: keybindings})
	if err == nil {
		t.Fatal("LoadFromPaths: want error for invalid action in [dialog.run_for_each]")
	}
}

func TestDefaultBundleRunForEachDialogOverlayF3(t *testing.T) {
	bundle, err := DefaultBundle()
	if err != nil {
		t.Fatalf("DefaultBundle: %v", err)
	}
	id, ok := bundle.RunForEachDialog.Lookup(tcell.NewEventKey(tcell.KeyF3, "", tcell.ModNone))
	if !ok || id != ActionFileRunForEachHistory {
		t.Fatalf("RunForEachDialog F3 = %q %v, want %q", id, ok, ActionFileRunForEachHistory)
	}
}

func TestAllowedInRunForEachDialogOverlayRejectsForeignActions(t *testing.T) {
	if AllowedInRunForEachDialogOverlay(ActionBookmarkDelete) {
		t.Fatal("AllowedInRunForEachDialogOverlay should reject foreign actions")
	}
	if !AllowedInRunForEachDialogOverlay(ActionFileRunForEachHistory) {
		t.Fatal("AllowedInRunForEachDialogOverlay should accept file.run-for-each.history")
	}
}

func TestDefaultBundleMkdirDialogOverlayF7(t *testing.T) {
	bundle, err := DefaultBundle()
	if err != nil {
		t.Fatalf("DefaultBundle: %v", err)
	}
	id, ok := bundle.MkdirDialog.Lookup(tcell.NewEventKey(tcell.KeyF7, "", tcell.ModNone))
	if !ok || id != ActionFileMkdirExtractCommonName {
		t.Fatalf("MkdirDialog F7 = %q %v, want %q", id, ok, ActionFileMkdirExtractCommonName)
	}
}

func TestDefaultBundleBookmarkDialogOverlayF8(t *testing.T) {
	bundle, err := DefaultBundle()
	if err != nil {
		t.Fatalf("DefaultBundle: %v", err)
	}
	id, ok := bundle.BookmarkDialog.Lookup(tcell.NewEventKey(tcell.KeyF8, "", tcell.ModNone))
	if !ok || id != ActionBookmarkDelete {
		t.Fatalf("BookmarkDialog F8 = %q %v, want %q", id, ok, ActionBookmarkDelete)
	}
}

func TestDefaultBundleHistoryDialogOverlayF5(t *testing.T) {
	bundle, err := DefaultBundle()
	if err != nil {
		t.Fatalf("DefaultBundle: %v", err)
	}
	if got := bundle.HistoryDialog.MenuBindingLabel(ActionPanelHistoryBothPanels); got != "F5" {
		t.Fatalf("HistoryDialog MenuBindingLabel = %q, want F5", got)
	}
	id, ok := bundle.HistoryDialog.Lookup(tcell.NewEventKey(tcell.KeyF5, "", tcell.ModNone))
	if !ok || id != ActionPanelHistoryBothPanels {
		t.Fatalf("HistoryDialog F5 = %q %v, want %q", id, ok, ActionPanelHistoryBothPanels)
	}
}

func TestDefaultBundleFlattenDialogOverlayShiftArrows(t *testing.T) {
	bundle, err := DefaultBundle()
	if err != nil {
		t.Fatalf("DefaultBundle: %v", err)
	}
	if got := bundle.FlattenDialog.MenuBindingLabel(ActionOpenInPrimary); got != "S-←" {
		t.Fatalf("FlattenDialog Active MenuBindingLabel = %q, want S-←", got)
	}
	id, ok := bundle.FlattenDialog.Lookup(tcell.NewEventKey(tcell.KeyLeft, "", tcell.ModShift))
	if !ok || id != ActionOpenInPrimary {
		t.Fatalf("FlattenDialog Shift+Left = %q %v, want %q", id, ok, ActionOpenInPrimary)
	}
	if got := bundle.FlattenDialog.MenuBindingLabel(ActionOpenInSecondary); got != "S-→" {
		t.Fatalf("FlattenDialog Inactive MenuBindingLabel = %q, want S-→", got)
	}
	id, ok = bundle.FlattenDialog.Lookup(tcell.NewEventKey(tcell.KeyRight, "", tcell.ModShift))
	if !ok || id != ActionOpenInSecondary {
		t.Fatalf("FlattenDialog Shift+Right = %q %v, want %q", id, ok, ActionOpenInSecondary)
	}
}

func TestDefaultBundleTransferDialogOverlayShiftArrows(t *testing.T) {
	bundle, err := DefaultBundle()
	if err != nil {
		t.Fatalf("DefaultBundle: %v", err)
	}
	if got := bundle.TransferDialog.MenuBindingLabel(ActionOpenInPrimary); got != "S-←" {
		t.Fatalf("TransferDialog Active MenuBindingLabel = %q, want S-←", got)
	}
	id, ok := bundle.TransferDialog.Lookup(tcell.NewEventKey(tcell.KeyLeft, "", tcell.ModShift))
	if !ok || id != ActionOpenInPrimary {
		t.Fatalf("TransferDialog Shift+Left = %q %v, want %q", id, ok, ActionOpenInPrimary)
	}
	if got := bundle.TransferDialog.MenuBindingLabel(ActionOpenInSecondary); got != "S-→" {
		t.Fatalf("TransferDialog Inactive MenuBindingLabel = %q, want S-→", got)
	}
	id, ok = bundle.TransferDialog.Lookup(tcell.NewEventKey(tcell.KeyRight, "", tcell.ModShift))
	if !ok || id != ActionOpenInSecondary {
		t.Fatalf("TransferDialog Shift+Right = %q %v, want %q", id, ok, ActionOpenInSecondary)
	}
}

func TestDefaultBundleFindDialogOverlayF5CtrlA(t *testing.T) {
	bundle, err := DefaultBundle()
	if err != nil {
		t.Fatalf("DefaultBundle: %v", err)
	}
	id, ok := bundle.FindDialog.Lookup(tcell.NewEventKey(tcell.KeyF4, "", tcell.ModNone))
	if !ok || id != ActionFindEdit {
		t.Fatalf("FindDialog F4 = %q %v, want %q", id, ok, ActionFindEdit)
	}
	for _, c := range []struct {
		key    tcell.Key
		action string
	}{{tcell.KeyF5, ActionFindUnselectAll}, {tcell.KeyF6, ActionFindUnselectGroup}} {
		id, ok = bundle.FindDialog.Lookup(tcell.NewEventKey(c.key, "", tcell.ModShift))
		if !ok || id != c.action {
			t.Fatalf("FindDialog Shift+%v = %q %v, want %q", c.key, id, ok, c.action)
		}
	}
	if got := bundle.FindDialog.MenuBindingLabel(ActionFindSelectAll); got != "F5" {
		t.Fatalf("FindDialog MenuBindingLabel = %q, want F5", got)
	}
	id, ok = bundle.FindDialog.Lookup(tcell.NewEventKey(tcell.KeyF5, "", tcell.ModNone))
	if !ok || id != ActionFindSelectAll {
		t.Fatalf("FindDialog F5 = %q %v, want %q", id, ok, ActionFindSelectAll)
	}
	id, ok = bundle.FindDialog.Lookup(tcell.NewEventKey(tcell.KeyCtrlA, "", tcell.ModNone))
	if !ok || id != ActionFindSelectAll {
		t.Fatalf("FindDialog Ctrl+A = %q %v, want %q", id, ok, ActionFindSelectAll)
	}
	id, ok = bundle.FindDialog.Lookup(tcell.NewEventKey(tcell.KeyRune, "a", tcell.ModAlt))
	if !ok || id != ActionFindToggleAdvanced {
		t.Fatalf("FindDialog Alt+A = %q %v, want %q", id, ok, ActionFindToggleAdvanced)
	}
	id, ok = bundle.FindDialog.Lookup(tcell.NewEventKey(tcell.KeyF6, "", tcell.ModNone))
	if !ok || id != ActionFindSelectGroup {
		t.Fatalf("FindDialog F6 = %q %v, want %q", id, ok, ActionFindSelectGroup)
	}
	id, ok = bundle.FindDialog.Lookup(tcell.NewEventKey(tcell.KeyLeft, "", tcell.ModShift))
	if !ok || id != ActionOpenInPrimary {
		t.Fatalf("FindDialog Shift+Left = %q %v, want %q", id, ok, ActionOpenInPrimary)
	}
	id, ok = bundle.FindDialog.Lookup(tcell.NewEventKey(tcell.KeyRight, "", tcell.ModShift))
	if !ok || id != ActionOpenInSecondary {
		t.Fatalf("FindDialog Shift+Right = %q %v, want %q", id, ok, ActionOpenInSecondary)
	}
}

func TestParseKeyAltBang(t *testing.T) {
	if _, err := ParseKey("M-!"); err != nil {
		t.Fatalf("ParseKey(M-!): %v", err)
	}
}

func TestMenuBindingLabelUsesDefaultsAndPreferredKey(t *testing.T) {
	m, err := Default()
	if err != nil {
		t.Fatalf("Default() error = %v", err)
	}
	if got := m.MenuBindingLabel(ActionPanelSortDialog); got != "M-s" {
		t.Fatalf("sort dialog = %q, want M-s", got)
	}
	if got := m.MenuBindingLabel(ActionRemoteSFTPLink); got != "M-r" {
		t.Fatalf("SFTP dialog = %q, want M-r", got)
	}
	if got := m.MenuBindingLabel(ActionPanelToggleHidden); got != "M-." {
		t.Fatalf("toggle hidden = %q, want M-.", got)
	}
	if got := m.MenuBindingLabel(ActionPanelCycleColumnProfile); got != "M-t" {
		t.Fatalf("cycle listing format = %q, want M-t", got)
	}
	if got := m.MenuBindingLabel(ActionPanelToggleZoomActivePanel); got != "M-z" {
		t.Fatalf("toggle zoom active panel = %q, want M-z", got)
	}
	if got := m.MenuBindingLabel(ActionPanelHistoryDialog); got != "M-h" {
		t.Fatalf("history = %q, want preferred M-h", got)
	}
	var nilMap *Map
	if got := nilMap.MenuBindingLabel(ActionPanelRefresh); got != "C-y" {
		t.Fatalf("nil map refresh = %q, want default C-y", got)
	}
	if got := m.MenuBindingLabel(ActionFileView); got != "F3" {
		t.Fatalf("menu file view = %q, want F3", got)
	}
	if got := m.MenuBindingLabel(ActionFileQuickView); got != "S-F3" {
		t.Fatalf("menu quick view = %q, want S-F3", got)
	}
}

func TestMenuBindingLabelUsesUserRemap(t *testing.T) {
	m, err := Build(map[string][]string{
		ActionPanelSortDialog: {"F2"},
	})
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	if got := m.MenuBindingLabel(ActionPanelSortDialog); got != "F2" {
		t.Fatalf("sort dialog = %q, want F2", got)
	}
}

func TestLoadFromPathsMergesUserFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "keybindings.toml")
	content := `
[main]
app.quit = ["F12"]
panel.refresh = ["F11"]
`
	if err := writeFile(path, content); err != nil {
		t.Fatalf("writeFile: %v", err)
	}
	bundle, err := LoadFromPaths(config.Paths{KeybindingsFile: path})
	if err != nil {
		t.Fatalf("LoadFromPaths() error = %v", err)
	}
	m := bundle.Global
	id, ok := m.Lookup(tcell.NewEventKey(tcell.KeyF12, "", tcell.ModNone))
	if !ok || id != ActionAppQuit {
		t.Fatalf("quit = %q %v, want app.quit", id, ok)
	}
	_, okF10 := m.Lookup(tcell.NewEventKey(tcell.KeyF10, "", tcell.ModNone))
	if okF10 {
		t.Fatal("F10 should not quit after user remapped quit to F12")
	}
	id, ok = m.Lookup(tcell.NewEventKey(tcell.KeyF11, "", tcell.ModNone))
	if !ok || id != ActionPanelRefresh {
		t.Fatalf("F11 = %q %v, want panel.refresh", id, ok)
	}
}

func TestLoadFromPathsRejectsUnknownTOMLField(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "keybindings.toml")
	if err := writeFile(path, `oops = true`); err != nil {
		t.Fatalf("writeFile: %v", err)
	}
	_, err := LoadFromPaths(config.Paths{KeybindingsFile: path})
	if err == nil {
		t.Fatal("LoadFromPaths() error = nil, want unknown field")
	}
}

func TestConfigLoadRejectsShortcutTablesInConfigToml(t *testing.T) {
	dir := t.TempDir()
	for _, table := range AllShortcutTablePaths() {
		t.Run(table, func(t *testing.T) {
			configPath := filepath.Join(dir, table+".toml")
			content := shortcutTableFixtureInConfig(table)
			if err := writeFile(configPath, content); err != nil {
				t.Fatalf("writeFile: %v", err)
			}
			_, err := config.LoadFromPaths(config.Paths{ConfigFile: configPath})
			if err == nil {
				t.Fatalf("config.LoadFromPaths() error = nil, want unknown field for [%s]", table)
			}
			if !strings.Contains(err.Error(), "unknown field") {
				t.Fatalf("config.LoadFromPaths() error = %v, want unknown field", err)
			}
		})
	}
}

func shortcutTableFixtureInConfig(table string) string {
	switch table {
	case JobsShortcutsTable:
		return "theme = \"default\"\n[jobs]\n\"jobs.clear-finished\" = [\"C-k\"]\n"
	case MainShortcutsTable:
		return "theme = \"default\"\n[main]\n\"app.quit\" = [\"F12\"]\n"
	case DialogInputShortcutsTable:
		return "theme = \"default\"\n[dialog.input]\n\"ui.input.backward-word\" = [\"M-B\"]\n"
	case DialogRenameShortcutsTable:
		return "theme = \"default\"\n[dialog.rename]\n\"file.rename.open-sanitize\" = [\"C-s\"]\n"
	default:
		return "theme = \"default\"\n[" + table + "]\n\"noop.action\" = [\"F1\"]\n"
	}
}

// TestLoadFromPathsUsesKeybindingsJobsShortcuts verifies jobs-view overlay
// shortcuts load from keybindings.toml ([jobs] cannot live in config.toml
// because that table holds JobsConfig settings).
func TestLoadFromPathsUsesKeybindingsJobsShortcuts(t *testing.T) {
	dir := t.TempDir()
	configPath := filepath.Join(dir, "config.toml")
	if err := writeFile(configPath, `theme = "default"
[jobs]
keep_finished = 25
`); err != nil {
		t.Fatalf("writeFile config: %v", err)
	}
	keybindingsPath := filepath.Join(dir, "keybindings.toml")
	if err := writeFile(keybindingsPath, `[jobs]
"jobs.clear-finished" = ["C-k"]
`); err != nil {
		t.Fatalf("writeFile keybindings: %v", err)
	}

	bundle, err := LoadFromPaths(config.Paths{ConfigFile: configPath, KeybindingsFile: keybindingsPath})
	if err != nil {
		t.Fatalf("LoadFromPaths() error = %v", err)
	}
	id, ok := bundle.Jobs.Lookup(tcell.NewEventKey(tcell.KeyCtrlK, "", tcell.ModNone))
	if !ok || id != ActionJobsClearFinished {
		t.Fatalf("C-k -> %q %v, want jobs.clear-finished from keybindings.toml", id, ok)
	}
	// Rebinding clear-finished replaces the default F8 chord for that action.
	if _, ok := bundle.Jobs.Lookup(tcell.NewEventKey(tcell.KeyF8, "", tcell.ModNone)); ok {
		t.Fatal("F8 jobs overlay should be unbound after clear-finished rebind to C-k")
	}
}

// TestLoadFromPathsRejectsNonJobsActionInJobsOverlay guarantees the jobs.*
// restriction is enforced in keybindings.toml.
func TestLoadFromPathsRejectsNonJobsActionInJobsOverlayFromKeybindings(t *testing.T) {
	dir := t.TempDir()
	keybindingsPath := filepath.Join(dir, "keybindings.toml")
	if err := writeFile(keybindingsPath, `[jobs]
"file.delete" = ["F8"]
`); err != nil {
		t.Fatalf("writeFile keybindings: %v", err)
	}
	if _, err := LoadFromPaths(config.Paths{KeybindingsFile: keybindingsPath}); err == nil {
		t.Fatal("expected error: non-jobs.* action under [jobs]")
	}
}

// TestDefaultBundleJobsOpenGlobalRestJobsOverlay verifies semantics:
// jobs.open is bound on the global map ([main]); other jobs.*
// defaults bind only in the overlay ([jobs]).
func TestDefaultBundleJobsOpenGlobalRestJobsOverlay(t *testing.T) {
	bundle, err := DefaultBundle()
	if err != nil {
		t.Fatalf("DefaultBundle: %v", err)
	}

	id, ok := bundle.Global.Lookup(tcell.NewEventKey(tcell.KeyRune, "j", tcell.ModAlt))
	if !ok || id != ActionJobsOpen {
		t.Fatalf("global Alt+J = %q %v, want jobs.open", id, ok)
	}
	id, ok = bundle.Global.Lookup(tcell.NewEventKey(tcell.KeyCtrlJ, "", tcell.ModNone))
	if !ok || id != ActionFileQuickViewPreviewPageDown {
		t.Fatalf("global Ctrl+J = %q %v, want file.quick-view.preview-page-down", id, ok)
	}
	id, ok = bundle.Global.Lookup(tcell.NewEventKey(tcell.KeyCtrlK, "", tcell.ModNone))
	if !ok || id != ActionFileQuickViewPreviewPageUp {
		t.Fatalf("global Ctrl+K = %q %v, want file.quick-view.preview-page-up", id, ok)
	}
	id, ok = bundle.Global.Lookup(tcell.NewEventKey(tcell.KeyCtrlQ, "", tcell.ModNone))
	if !ok || id != ActionJobsAnswerBlocker {
		t.Fatalf("global Ctrl+Q = %q %v, want jobs.answer-blocker", id, ok)
	}
	id, ok = bundle.Global.Lookup(tcell.NewEventKey(tcell.KeyRune, "q", tcell.ModAlt))
	if !ok || id != ActionJobsAnswerBlocker {
		t.Fatalf("global Alt+Q = %q %v, want jobs.answer-blocker", id, ok)
	}
	if _, ok := bundle.Jobs.Lookup(tcell.NewEventKey(tcell.KeyRune, "j", tcell.ModAlt)); ok {
		t.Fatal("Alt+J must not bind in jobs overlay (jobs.open is global-only)")
	}

	cases := []struct {
		ev       *tcell.EventKey
		wantID   string
		humanKey string
	}{
		{tcell.NewEventKey(tcell.KeyCtrlC, "", tcell.ModNone), ActionJobsCancel, "Ctrl+C"},
		{tcell.NewEventKey(tcell.KeyCtrlS, "", tcell.ModNone), ActionJobsSoftStop, "Ctrl+S"},
		{tcell.NewEventKey(tcell.KeyCtrlP, "", tcell.ModNone), ActionJobsPause, "Ctrl+P"},
		{tcell.NewEventKey(tcell.KeyCtrlR, "", tcell.ModNone), ActionJobsResume, "Ctrl+R"},
		{tcell.NewEventKey(tcell.KeyUp, "", tcell.ModCtrl), ActionJobsQueueUp, "Ctrl+Up"},
		{tcell.NewEventKey(tcell.KeyDown, "", tcell.ModCtrl), ActionJobsQueueDown, "Ctrl+Down"},
		{tcell.NewEventKey(tcell.KeyF8, "", tcell.ModNone), ActionJobsClearFinished, "F8"},
	}
	for _, tc := range cases {
		id, ok := bundle.Jobs.Lookup(tc.ev)
		if !ok || id != tc.wantID {
			t.Fatalf("overlay %s = %q %v, want %q", tc.humanKey, id, ok, tc.wantID)
		}
		if got, ok := bundle.Global.Lookup(tc.ev); ok && got == tc.wantID {
			t.Fatalf("global %s should not bind %s (overlay-only)", tc.humanKey, tc.wantID)
		}
	}

	if id, ok := bundle.Global.Lookup(tcell.NewEventKey(tcell.KeyF8, "", tcell.ModNone)); !ok || id != ActionFileDelete {
		t.Fatalf("global F8 = %q %v, want file.delete", id, ok)
	}
}

// TestExplicitJobsOpenInMainOverridesDefaultChord verifies that an
// explicit [main] binding for jobs.open replaces the built-in C-j.
func TestExplicitJobsOpenInMainOverridesDefaultChord(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "keybindings.toml")
	if err := writeFile(path, `[main]
"jobs.open" = ["F11"]
`); err != nil {
		t.Fatalf("writeFile: %v", err)
	}
	bundle, err := LoadFromPaths(config.Paths{KeybindingsFile: path})
	if err != nil {
		t.Fatalf("LoadFromPaths: %v", err)
	}
	id, ok := bundle.Global.Lookup(tcell.NewEventKey(tcell.KeyF11, "", tcell.ModNone))
	if !ok || id != ActionJobsOpen {
		t.Fatalf("F11 = %q %v, want jobs.open from explicit [main]", id, ok)
	}
	if _, ok := bundle.Global.Lookup(tcell.NewEventKey(tcell.KeyRune, "j", tcell.ModAlt)); ok {
		t.Fatal("Alt+J should not bind: [main] replaced default jobs.open chords")
	}
}

func TestEncodeDefaultStubRoundTrip(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "stub.toml")
	if err := WriteDefaultStub(path); err != nil {
		t.Fatalf("WriteDefaultStub: %v", err)
	}
	bundle, err := LoadFromPaths(config.Paths{KeybindingsFile: path})
	if err != nil {
		t.Fatalf("LoadFromPaths(stub): %v", err)
	}
	def, err := Default()
	if err != nil {
		t.Fatalf("Default: %v", err)
	}
	for _, ev := range []*tcell.EventKey{
		tcell.NewEventKey(tcell.KeyTab, "", tcell.ModNone),
		tcell.NewEventKey(tcell.KeyInsert, "", tcell.ModNone),
	} {
		a1, ok1 := bundle.Global.Lookup(ev)
		a2, ok2 := def.Lookup(ev)
		if ok1 != ok2 || a1 != a2 {
			t.Fatalf("stub vs default: ev %v -> %q %v vs %q %v", ev, a1, ok1, a2, ok2)
		}
	}
	defBundle, err := DefaultBundle()
	if err != nil {
		t.Fatalf("DefaultBundle: %v", err)
	}
	f8 := tcell.NewEventKey(tcell.KeyF8, "", tcell.ModNone)
	j1, okJ1 := bundle.Jobs.Lookup(f8)
	j2, okJ2 := defBundle.Jobs.Lookup(f8)
	if okJ1 != okJ2 || j1 != j2 {
		t.Fatalf("stub jobs overlay F8 -> %q %v vs default bundle %q %v", j1, okJ1, j2, okJ2)
	}
	for _, ev := range []*tcell.EventKey{
		tcell.NewEventKey(tcell.KeyCtrlO, "", tcell.ModAlt|tcell.ModCtrl),
		tcell.NewEventKey(tcell.KeyCtrlK, "", tcell.ModCtrl),
		tcell.NewEventKey(tcell.KeyCtrlJ, "", tcell.ModCtrl),
		tcell.NewEventKey(tcell.KeyCtrlO, "", tcell.ModCtrl),
	} {
		t1, okT1 := bundle.Terminal.Lookup(ev)
		t2, okT2 := defBundle.Terminal.Lookup(ev)
		if okT1 != okT2 || t1 != t2 {
			t.Fatalf("stub terminal overlay ev %v -> %q %v vs default bundle %q %v", ev, t1, okT1, t2, okT2)
		}
	}
	cmy := tcell.NewEventKey(tcell.KeyRune, "y", tcell.ModAlt)
	if id, ok := bundle.Global.Lookup(cmy); !ok || id != ActionPanelToggleSync {
		t.Fatalf("stub M-y = %q %v, want panel.toggle-sync", id, ok)
	}
}

func TestLoadFromPathsMergesJobsShortcuts(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "keybindings.toml")
	content := `
[jobs]
jobs.clear-finished = ["C-k"]
`
	if err := writeFile(path, content); err != nil {
		t.Fatalf("writeFile: %v", err)
	}
	bundle, err := LoadFromPaths(config.Paths{KeybindingsFile: path})
	if err != nil {
		t.Fatalf("LoadFromPaths: %v", err)
	}
	id, ok := bundle.Jobs.Lookup(tcell.NewEventKey(tcell.KeyCtrlK, "", tcell.ModNone))
	if !ok || id != ActionJobsClearFinished {
		t.Fatalf("jobs overlay C-k = %q %v", id, ok)
	}
	// Rebinding clear-finished replaces the default F8 chord for that action.
	if _, okF8 := bundle.Jobs.Lookup(tcell.NewEventKey(tcell.KeyF8, "", tcell.ModNone)); okF8 {
		t.Fatal("jobs overlay F8 should be unbound after clear-finished rebind to C-k")
	}
}

func TestLoadFromPathsRejectsNonJobsActionInJobsOverlay(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "keybindings.toml")
	content := `
[jobs]
file.delete = ["F8"]
`
	if err := writeFile(path, content); err != nil {
		t.Fatalf("writeFile: %v", err)
	}
	_, err := LoadFromPaths(config.Paths{KeybindingsFile: path})
	if err == nil {
		t.Fatal("expected error for non-jobs action under [jobs]")
	}
}

func TestDefaultTerminalOverlayMapsChordsToTerminalActions(t *testing.T) {
	bundle, err := DefaultBundle()
	if err != nil {
		t.Fatalf("DefaultBundle: %v", err)
	}
	tests := []struct {
		ev     *tcell.EventKey
		wantID string
	}{
		{tcell.NewEventKey(tcell.KeyCtrlP, "", tcell.ModAlt|tcell.ModCtrl), ActionTerminalTogglePanel},
		{tcell.NewEventKey(tcell.KeyRune, "p", tcell.ModAlt), ActionTerminalFocus},
		{tcell.NewEventKey(tcell.KeyCtrlK, "", tcell.ModCtrl), ActionTerminalGrow},
		{tcell.NewEventKey(tcell.KeyCtrlJ, "", tcell.ModCtrl), ActionTerminalShrink},
		{tcell.NewEventKey(tcell.KeyCtrlO, "", tcell.ModCtrl), ActionAppDropToShell},
	}
	for _, tt := range tests {
		id, ok := bundle.Terminal.Lookup(tt.ev)
		if !ok || id != tt.wantID {
			t.Fatalf("terminal overlay lookup = %q %v, want %q", id, ok, tt.wantID)
		}
	}
}

func TestLoadFromPathsMergesTerminalShortcuts(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "keybindings.toml")
	content := `
[terminal]
terminal.grow = ["C-up"]
`
	if err := writeFile(path, content); err != nil {
		t.Fatalf("writeFile: %v", err)
	}
	bundle, err := LoadFromPaths(config.Paths{KeybindingsFile: path})
	if err != nil {
		t.Fatalf("LoadFromPaths: %v", err)
	}
	id, ok := bundle.Terminal.Lookup(tcell.NewEventKey(tcell.KeyUp, "", tcell.ModCtrl))
	if !ok || id != ActionTerminalGrow {
		t.Fatalf("terminal overlay C-up = %q %v, want terminal.grow", id, ok)
	}
	// Rebinding grow replaces the default C-k chord for that action.
	if _, okCK := bundle.Terminal.Lookup(tcell.NewEventKey(tcell.KeyCtrlK, "", tcell.ModNone)); okCK {
		t.Fatal("terminal overlay C-k should be unbound after grow rebind to C-up")
	}
}

func TestLoadFromPathsRejectsNonTerminalActionInTerminalOverlay(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "keybindings.toml")
	content := `
[terminal]
file.delete = ["F8"]
`
	if err := writeFile(path, content); err != nil {
		t.Fatalf("writeFile: %v", err)
	}
	_, err := LoadFromPaths(config.Paths{KeybindingsFile: path})
	if err == nil {
		t.Fatal("expected error for non-terminal action under [terminal]")
	}
}

func TestPanelToggleSyncDefaultsToAltY(t *testing.T) {
	m, err := Default()
	if err != nil {
		t.Fatalf("Default: %v", err)
	}
	id, ok := m.Lookup(tcell.NewEventKey(tcell.KeyRune, "y", tcell.ModAlt))
	if !ok || id != ActionPanelToggleSync {
		t.Fatalf("M-y = %q %v, want panel.toggle-sync", id, ok)
	}
	if id, ok := m.Lookup(tcell.NewEventKey(tcell.KeyCtrlO, "", tcell.ModAlt|tcell.ModCtrl)); ok && id == ActionPanelToggleSync {
		t.Fatal("C-M-o should no longer map to panel.toggle-sync")
	}
}

func TestReadMainShortcutsReturnsNilWhenMissing(t *testing.T) {
	keys, err := ReadMainShortcuts(filepath.Join(t.TempDir(), "missing.toml"))
	if err != nil {
		t.Fatalf("ReadMainShortcuts() error = %v", err)
	}
	if keys != nil {
		t.Fatalf("ReadMainShortcuts = %v, want nil for missing file", keys)
	}
}

func TestReadMainShortcutsReturnsNilWhenTableAbsent(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "keybindings.toml")
	if err := writeFile(path, `theme = "default"`); err != nil {
		t.Fatalf("writeFile: %v", err)
	}
	keys, err := ReadMainShortcuts(path)
	if err != nil {
		t.Fatalf("ReadMainShortcuts() error = %v", err)
	}
	if keys != nil {
		t.Fatalf("ReadMainShortcuts = %v, want nil when [main] missing", keys)
	}
}

func TestReadMainShortcutsExtractsDottedActionIDs(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "keybindings.toml")
	if err := writeFile(path, `[main]
"app.quit" = ["F12"]
"panel.refresh" = ["F2", "C-r"]
`); err != nil {
		t.Fatalf("writeFile: %v", err)
	}
	keys, err := ReadMainShortcuts(path)
	if err != nil {
		t.Fatalf("ReadMainShortcuts() error = %v", err)
	}
	if got, want := keys["app.quit"], []string{"F12"}; !equalStringSlice(got, want) {
		t.Fatalf("app.quit = %v, want %v", got, want)
	}
	if got, want := keys["panel.refresh"], []string{"F2", "C-r"}; !equalStringSlice(got, want) {
		t.Fatalf("panel.refresh = %v, want %v", got, want)
	}
}

func TestReadJobsShortcutsReturnsNilWhenMissing(t *testing.T) {
	keys, err := ReadJobsShortcuts(filepath.Join(t.TempDir(), "missing.toml"))
	if err != nil {
		t.Fatalf("ReadJobsShortcuts() error = %v", err)
	}
	if keys != nil {
		t.Fatalf("ReadJobsShortcuts = %v, want nil for missing file", keys)
	}
}

func TestReadJobsShortcutsExtractsTable(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "keybindings.toml")
	if err := writeFile(path, `[jobs]
"jobs.clear-finished" = ["C-k"]
`); err != nil {
		t.Fatalf("writeFile: %v", err)
	}
	keys, err := ReadJobsShortcuts(path)
	if err != nil {
		t.Fatalf("ReadJobsShortcuts() error = %v", err)
	}
	if got, want := keys["jobs.clear-finished"], []string{"C-k"}; !equalStringSlice(got, want) {
		t.Fatalf("jobs.clear-finished = %v, want %v", got, want)
	}
	plainKeys, err := ReadMainShortcuts(path)
	if err != nil {
		t.Fatalf("ReadMainShortcuts() error = %v", err)
	}
	if plainKeys != nil {
		t.Fatalf("ReadMainShortcuts = %v, want nil when only [jobs] present", plainKeys)
	}
}

func TestReadDialogInputShortcutsResolvesNestedTable(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "keybindings.toml")
	if err := writeFile(path, `[dialog.input]
"ui.input.forward-word" = ["M-f", "C-M-f"]
`); err != nil {
		t.Fatalf("writeFile: %v", err)
	}
	keys, err := ReadDialogInputShortcuts(path)
	if err != nil {
		t.Fatalf("ReadDialogInputShortcuts() error = %v", err)
	}
	if got, want := keys["ui.input.forward-word"], []string{"M-f", "C-M-f"}; !equalStringSlice(got, want) {
		t.Fatalf("ui.input.forward-word = %v, want %v", got, want)
	}
}

func TestReadDialogRenameShortcutsExtractsTable(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "keybindings.toml")
	if err := writeFile(path, `[dialog.rename]
"file.rename.open-slugify" = ["C-g"]
`); err != nil {
		t.Fatalf("writeFile: %v", err)
	}
	keys, err := ReadDialogRenameShortcuts(path)
	if err != nil {
		t.Fatalf("ReadDialogRenameShortcuts() error = %v", err)
	}
	if got, want := keys["file.rename.open-slugify"], []string{"C-g"}; !equalStringSlice(got, want) {
		t.Fatalf("file.rename.open-slugify = %v, want %v", got, want)
	}
}

func equalStringSlice(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestMenuBindingLabelStableAcrossCalls(t *testing.T) {
	m, err := Build(DefaultCompareOverlayKeys())
	if err != nil {
		t.Fatalf("Build() error = %v", err)
	}
	first := m.MenuBindingLabel(ActionCompareClose)
	if first != "Esc" {
		t.Fatalf("first label = %q, want Esc", first)
	}
	for i := 0; i < 100; i++ {
		if got := m.MenuBindingLabel(ActionCompareClose); got != first {
			t.Fatalf("iteration %d: label = %q, want %q", i, got, first)
		}
	}
}

func TestOverlayErrorHintsListEveryAllowedAction(t *testing.T) {
	for _, spec := range overlayRegistry {
		hint := overlayNotAllowedHint(spec)
		for id := range KnownActions {
			if spec.Allowed == nil || !spec.Allowed(id) {
				continue
			}
			if !strings.Contains(hint, id) {
				t.Errorf("[%s] hint %q omits allowed action %q", spec.TableName, hint, id)
			}
		}
	}
}

func TestEncodeDefaultStubHeaderListsOverlayAllowedActions(t *testing.T) {
	var buf bytes.Buffer
	if err := EncodeDefaultStub(&buf); err != nil {
		t.Fatalf("EncodeDefaultStub: %v", err)
	}
	header := buf.String()
	if idx := strings.Index(header, "\n["); idx >= 0 {
		header = header[:idx]
	}
	for _, spec := range overlayRegistry {
		for id := range KnownActions {
			if spec.Allowed == nil || !spec.Allowed(id) {
				continue
			}
			if !strings.Contains(header, id) {
				t.Errorf("stub header omits [%s] allowed action %q", spec.TableName, id)
			}
		}
	}
}

func TestActionStringConstantsAreUnique(t *testing.T) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "actions.go", nil, 0)
	if err != nil {
		t.Fatalf("parse actions.go: %v", err)
	}
	seen := map[string]string{}
	for _, decl := range file.Decls {
		gen, ok := decl.(*ast.GenDecl)
		if !ok || gen.Tok != token.CONST {
			continue
		}
		for _, spec := range gen.Specs {
			vs, ok := spec.(*ast.ValueSpec)
			if !ok {
				continue
			}
			for i, name := range vs.Names {
				if i >= len(vs.Values) {
					continue
				}
				lit, ok := vs.Values[i].(*ast.BasicLit)
				if !ok || lit.Kind != token.STRING {
					continue
				}
				id, err := strconv.Unquote(lit.Value)
				if err != nil {
					t.Fatalf("unquote %s: %v", name.Name, err)
				}
				if other, dup := seen[id]; dup {
					t.Errorf("action ID %q is declared as both %s and %s", id, other, name.Name)
				}
				seen[id] = name.Name
			}
		}
	}
	if len(seen) == 0 {
		t.Fatal("parsed no action string constants from actions.go")
	}
}

func TestKnownActionsExcludeUndispatchedJobsActions(t *testing.T) {
	for _, id := range []string{"jobs.next", "jobs.prev", "jobs.details"} {
		if _, ok := KnownActions[id]; ok {
			t.Errorf("%q is in KnownActions but has no dispatch", id)
		}
	}
}

func TestKnownActionsHaveSpecOrAreReserved(t *testing.T) {
	overlayDefaults := map[string]struct{}{}
	for _, spec := range overlayRegistry {
		if spec.Defaults == nil {
			continue
		}
		for id := range spec.Defaults() {
			overlayDefaults[id] = struct{}{}
		}
	}
	reserved := map[string]struct{}{
		ActionDialogNext: {},
		ActionDialogPrev: {},
		ActionUILeft:     {},
		ActionUIRight:    {},
		ActionUIActivate: {},
	}
	for id := range KnownActions {
		if _, ok := SpecForAction(id); ok {
			continue
		}
		if _, ok := overlayDefaults[id]; ok {
			continue
		}
		if _, ok := reserved[id]; ok {
			continue
		}
		t.Errorf("KnownActions %q has no ActionSpec, overlay default, or reserved entry", id)
	}
}

func writeFile(path, content string) error {
	return os.WriteFile(path, []byte(content), 0o644)
}

func TestShiftLetterBindingMatchesTerminalEvents(t *testing.T) {
	m, err := Build(map[string][]string{ActionPanelDiskUsageClear: {"M-S-d"}})
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	for _, ev := range []*tcell.EventKey{
		tcell.NewEventKey(tcell.KeyRune, "D", tcell.ModAlt),                // legacy ESC D
		tcell.NewEventKey(tcell.KeyRune, "D", tcell.ModAlt|tcell.ModShift), // CSI-u
	} {
		if id, ok := m.Lookup(ev); !ok || id != ActionPanelDiskUsageClear {
			t.Fatalf("Lookup(%v) = %q, %v; want %q", ev.Modifiers(), id, ok, ActionPanelDiskUsageClear)
		}
	}
	if _, ok := m.Lookup(tcell.NewEventKey(tcell.KeyRune, "d", tcell.ModAlt)); ok {
		t.Fatal("unshifted Alt+d must not match M-S-d")
	}
}

func TestDefaultAltWMapsToDedupOpen(t *testing.T) {
	b, err := DefaultBundle()
	if err != nil {
		t.Fatal(err)
	}
	got, ok := b.Global.Lookup(tcell.NewEventKey(tcell.KeyRune, "w", tcell.ModAlt))
	if !ok || got != ActionDedupOpen {
		t.Fatalf("M-w = %q, %v; want %q", got, ok, ActionDedupOpen)
	}
}

func TestDialogInputPathPickerAllKeysParse(t *testing.T) {
	m, err := Build(DefaultDialogInputOverlayKeys())
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range []rune{'*', '|'} {
		id, ok := m.Lookup(tcell.NewEventKey(tcell.KeyRune, string(r), tcell.ModNone))
		if !ok || id != ActionDialogInputPathPickerAll {
			t.Fatalf("Lookup(%q) = %q %v", r, id, ok)
		}
	}
}

func TestPreviewSearchOverlayRebindAndRejection(t *testing.T) {
	dir := t.TempDir()
	write := func(body string) config.Paths {
		f := filepath.Join(dir, "keybindings.toml")
		if err := os.WriteFile(f, []byte(body), 0o600); err != nil {
			t.Fatalf("write keybindings: %v", err)
		}
		return config.Paths{ConfigDir: dir, KeybindingsFile: f}
	}
	b, err := LoadFromPaths(write("[preview_search]\npreview.search-next = [\"C-n\"]\n"))
	if err != nil {
		t.Fatalf("LoadFromPaths: %v", err)
	}
	if got := b.FilePreviewSearch.BindingsForAction(ActionPreviewSearchNext); len(got) != 1 || got[0] != "C-n" {
		t.Fatalf("search-next bindings = %v, want [C-n]", got)
	}
	if _, err := LoadFromPaths(write("[preview_search]\npreview.scroll-down = [\"C-n\"]\n")); err == nil {
		t.Fatal("want error for disallowed action in [preview_search]")
	}
}
