package ui

import (
	"strings"
	"testing"
	"time"

	"github.com/paranoidi/paras-commander/internal/theme"
	"github.com/paranoidi/paras-commander/internal/ui/menu"
)

func TestDrawUniqueTreeRowStatesFollowFileList(t *testing.T) {
	styles := theme.Default()
	rect := Rect{X: 0, Y: 0, Width: 60, Height: 12}
	for _, c := range treeRowStateCases(t, styles) {
		t.Run(c.name, func(t *testing.T) {
			screen := newTreeTestScreen(t, 60, 12)
			view := &UniqueViewState{Root: "/srv/meadow", Files: []UniqueFile{
				{Path: "/srv/meadow/harbor/lantern.txt", Size: 2},
				{Path: "/srv/meadow/clover.txt", Size: 1},
			}}
			rows := UniqueRows(view)
			if !rows[0].Value.IsDir {
				t.Fatalf("first row = %+v, want the harbor directory", rows[0].Value)
			}
			view.Pane.Selected = len(rows) - 1
			if c.cursor {
				view.Pane.Selected = 0
			}
			drawUniqueTree(screen, rect, view, rows, uniqueTreeParams{Focused: true, Hover: c.hover}, styles)
			r := rows[0]
			iconX := rect.X + 2 + len([]rune(dedupConnectorPrefix(styles, r.Depth, r.LastChild, r.AncestorHasNext)))
			assertTreeRowState(t, screen, c, iconX, rect.X+rect.Width-2, rect.Y+2)
		})
	}
}

// An empty list may claim every file has a copy only when the whole scope was compared.
func TestUniqueEmptyState(t *testing.T) {
	defs := menu.DefinitionsUnique(false)
	for i := range defs[0].Items {
		defs[0].Items[i].KeyLabel = "K"
	}
	scope := []string{"/srv/meadow"}
	two := []string{"/srv/meadow", "/srv/harbor"}
	hidden := []UniqueFile{{Path: "/srv/meadow/.nook/fern.txt", Size: 1}}
	for _, c := range []struct {
		name     string
		view     UniqueViewState
		heading  string
		note     string
		allClear bool
		hints    int
	}{
		{"loading", UniqueViewState{Scope: scope, Loading: true}, "Reading the index…", "", false, 0},
		{"failed", UniqueViewState{Scope: scope, LookupError: "disk gone"}, "Could not read the index", "disk gone", false, 1},
		{"hidden", UniqueViewState{Loaded: true, Scope: scope, Files: hidden, HideHidden: true, Checked: 1}, "1 unique file is hidden", "", false, 1},
		{"dropped", UniqueViewState{Loaded: true, Scope: scope, Checked: 3, Dropped: true}, "No files left in the list", "queued", false, 1},
		{"not indexed", UniqueViewState{Loaded: true, Scope: scope, NotIndexed: scope}, "Not in the index", "until they are scanned", false, 1},
		{"only empty files", UniqueViewState{Loaded: true, Scope: scope, Empty: 2}, "No files to compare", "2 empty files were not checked.", false, 1},
		{"partly indexed", UniqueViewState{Loaded: true, Verifying: true, Scope: two, NotIndexed: two[1:], Checked: 3}, "No unique files", "not checked: /srv/harbor", false, 1},
		{"verifying", UniqueViewState{Loaded: true, Verifying: true, Scope: scope, Checked: 3, CheckedBytes: 9}, "No unique files", "Verifying that the copies", false, 2},
		{"refreshing", UniqueViewState{Loaded: true, Loading: true, Scope: scope, Checked: 3}, "No unique files", "Verifying that the copies", false, 2},
		{"refresh failed", UniqueViewState{Loaded: true, Scope: scope, Checked: 3, LookupError: "disk gone"}, "No unique files", "not verified on disk.\nCould not read the index: disk gone", false, 3},
		{"verify failed", UniqueViewState{Loaded: true, Scope: scope, Checked: 3, VerifyError: "disk gone"}, "No unique files", "on disk: disk gone", false, 3},
		{"verified", UniqueViewState{Loaded: true, Scope: scope, Checked: 3, CheckedBytes: 9, VerifiedAt: time.Date(2027, 1, 1, 15, 4, 0, 0, time.UTC)}, "No unique files", "found on disk at 15:04", true, 2},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := uniqueEmptyState(&c.view, "", defs)
			if e.Heading != c.heading || e.AllClear != c.allClear || len(e.Hints) != c.hints || !strings.Contains(strings.Join(e.Notes, "\n"), c.note) {
				t.Fatalf("got %+v", e)
			}
			if unbound := uniqueEmptyState(&c.view, "", nil); len(unbound.Hints) != 0 {
				t.Fatalf("hints without keys: %v", unbound.Hints)
			}
		})
	}
}
