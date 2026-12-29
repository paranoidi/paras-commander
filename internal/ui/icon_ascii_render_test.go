package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v3"

	"github.com/paranoidi/paras-commander/internal/panel"
	"github.com/paranoidi/paras-commander/internal/panellist"
	"github.com/paranoidi/paras-commander/internal/primitive"
	"github.com/paranoidi/paras-commander/internal/tcelltest"
	"github.com/paranoidi/paras-commander/internal/theme"
)

// Without Nerd Font icons the tree view has no file icons, only the folder expanders.
func TestTreeViewWithoutNerdFontDrawsExpanders(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "thicket"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "meadow.png"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	state, err := panel.New(root)
	if err != nil {
		t.Fatal(err)
	}
	state.SetListLayout(panel.ListLayoutTree, 10)
	screen := tcelltest.NewScreen(t, 60, 10)
	primitive.Fill(screen, primitive.Rect{Width: 60, Height: 10}, ' ', tcell.StyleDefault)
	drawPanel(screen, Rect{Width: 60, Height: 10}, state, PanelStyleConfig{Styles: theme.Default()},
		// The folder is open in the other panel: the marker still says closed.
		PanelContext{PanelID: PrimaryPanel, FileListActive: true, SyncDriverPanelID: -1, OtherPanelPath: filepath.Join(root, "thicket")},
		PanelDisplayConfig{})
	var rows []string
	for y := range 10 {
		rows = append(rows, tcelltest.TextAt(screen, 0, y, 60))
	}
	got := strings.Join(rows, "\n")
	if !strings.Contains(got, "+ /thicket") || !strings.Contains(got, "   meadow.png") {
		t.Fatalf("want an expander on the folder and a blank before the file:\n%s", got)
	}
	if strings.ContainsFunc(got, func(r rune) bool { return r >= 0xE000 && r <= 0xF8FF || r >= 0xF0000 }) {
		t.Fatalf("Nerd Font glyph drawn:\n%s", got)
	}
}

func TestFolderIconTextWithoutNerdFont(t *testing.T) {
	t.Parallel()
	th := theme.Default()
	for _, tc := range []struct {
		kind     theme.FolderIconKind
		expanded bool
		want     string
	}{
		{theme.FolderIconDefault, false, "+"},
		{theme.FolderIconTreeExpanded, true, "-"},
		{theme.FolderIconOpen, false, "+"},
		{theme.FolderIconExcluded, true, "-"},
		{theme.FolderIconMount, false, "+"},
		{theme.FolderIconScanning, true, "."},
	} {
		if got := folderIconText(tc.kind, panellist.FolderIconContext{TreeExpanded: tc.expanded}, th); got != tc.want {
			t.Errorf("kind %d expanded %v = %q, want %q", tc.kind, tc.expanded, got, tc.want)
		}
	}
}

func TestCommandPhaseMark(t *testing.T) {
	t.Parallel()
	ascii := theme.Default()
	nerd := theme.Default()
	nerd.UseNerdfontIcons = true
	for _, tc := range []struct {
		entry       CommandRunEntry
		icon, plain string
	}{
		{CommandRunEntry{Phase: CommandRunPending}, iconStatusPaused, "q"},
		{CommandRunEntry{Phase: CommandRunRunning}, iconStatusOngoing, ">"},
		{CommandRunEntry{Phase: CommandRunDone}, iconStatusStopped, "*"},
		{CommandRunEntry{Phase: CommandRunDone, ExitCode: -1, ErrorMsg: "Canceled"}, iconStatusStopped, "-"},
		{CommandRunEntry{Phase: CommandRunDone, ExitCode: 2}, iconStatusError, "x"},
	} {
		if got := commandPhaseMark(tc.entry, nerd); got != tc.icon+" " {
			t.Errorf("%+v icon = %q", tc.entry, got)
		}
		if got := commandPhaseMark(tc.entry, ascii); got != tc.plain+" " {
			t.Errorf("%+v text = %q, want %q", tc.entry, got, tc.plain)
		}
	}
}
