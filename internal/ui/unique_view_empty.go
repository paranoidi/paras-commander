package ui

import (
	"fmt"
	"slices"
	"strings"

	"github.com/gdamore/tcell/v3"
	"github.com/paranoidi/paras-commander/internal/keymap"
	"github.com/paranoidi/paras-commander/internal/primitive"
	"github.com/paranoidi/paras-commander/internal/theme"
	"github.com/paranoidi/paras-commander/internal/ui/menu"
)

// uniqueEmpty is what the results tree shows in place of rows.
type uniqueEmpty struct {
	Heading string
	// AllClear: every indexed file of the whole scope has a copy outside it, found on disk.
	AllClear bool
	// Notes are the sentences under the heading, Hints the keys to go on with.
	Notes, Hints []string
}

// uniqueEmptyState explains an empty list. Only a fully indexed scope whose copies
// were verified on disk is all clear: the answer decides whether a directory is safe to delete.
// Hints name the keys as the view's menus (defs) show them; an unbound action gets none.
func uniqueEmptyState(view *UniqueViewState, homeDir string, defs []menu.Definition) uniqueEmpty {
	var e uniqueEmpty
	note := func(format string, args ...any) { e.Notes = append(e.Notes, fmt.Sprintf(format, args...)) }
	hint := func(action, label string) {
		if key := menuKeyLabel(defs, action); key != "" {
			e.Hints = append(e.Hints, key+"  "+label)
		}
	}
	emptyFiles := func() {
		if view.Empty > 0 {
			note("%s not checked.", countNoun(view.Empty, "empty file was", "empty files were"))
		}
	}
	const scanLabel = "Scan and check again"
	switch {
	case !view.Loaded && view.LookupError != "":
		e.Heading = "Could not read the index"
		note("%s", view.LookupError)
		hint(keymap.ActionPanelRefresh, "Try again")
	case !view.Loaded:
		e.Heading = "Reading the index…"
	case len(view.Files) > 0:
		e.Heading = countNoun(len(view.Files), "unique file is hidden", "unique files are hidden")
		hint(keymap.ActionPanelToggleHidden, "Show hidden files")
	case view.Dropped:
		e.Heading = "No files left in the list"
		note("The last ones were queued for a move or delete.")
		hint(keymap.ActionPanelRefresh, "Check again")
	case len(view.NotIndexed) > 0 && len(view.NotIndexed) == len(view.Scope):
		e.Heading = "Not in the index"
		note("Nothing is known about copies of these files until they are scanned.")
		hint(keymap.ActionFileIndexScan, scanLabel)
	case view.Checked == 0:
		e.Heading = "No files to compare"
		emptyFiles()
		uniqueNotIndexedNote(view, homeDir, note)
		note("Files added since the last scan are not included.")
		hint(keymap.ActionFileIndexScan, scanLabel)
	default:
		e.Heading = "No unique files"
		verified := !view.VerifiedAt.IsZero()
		e.AllClear = verified && len(view.NotIndexed) == 0
		files := "The only indexed file (%s) has"
		if view.Checked != 1 {
			files = fmt.Sprintf("All %d indexed files (%%s) have", view.Checked)
		}
		size := formatByteSizeListed(view.CheckedBytes)
		switch {
		case verified:
			note(files+" a copy elsewhere, found on disk at %s.", size, view.VerifiedAt.Format("15:04"))
		case view.VerifyError != "":
			note(files+" a copy elsewhere according to the index, but the copies could not be verified on disk: %s", size, view.VerifyError)
			hint(keymap.ActionPanelRefresh, "Try again")
		case view.Verifying || view.Loading: // a lookup that lands starts the check
			note(files+" a copy elsewhere according to the index. Verifying that the copies are on disk…", size)
		default: // the check was cancelled by a refresh that failed
			note(files+" a copy elsewhere according to the index, but the copies were not verified on disk.", size)
			if view.LookupError != "" {
				note("Could not read the index: %s", view.LookupError)
			}
			hint(keymap.ActionPanelRefresh, "Try again")
		}
		emptyFiles()
		uniqueNotIndexedNote(view, homeDir, note)
		note("Files added since the last scan are not included.")
		if len(view.Scope) == 1 {
			hint(keymap.ActionFileIndexCopiesOutside, "Show where the copies are")
		}
		hint(keymap.ActionFileIndexScan, scanLabel)
	}
	return e
}

func uniqueNotIndexedNote(view *UniqueViewState, homeDir string, note func(string, ...any)) {
	if len(view.NotIndexed) == 0 {
		return
	}
	dirs := make([]string, len(view.NotIndexed))
	for i, dir := range view.NotIndexed {
		dirs[i] = primitive.PathWithHomeTilde(dir, homeDir)
	}
	note("Not in the index, so not checked: %s", strings.Join(dirs, ", "))
}

func countNoun(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}

// menuKeyLabel is the key defs show for action ("" when unbound or absent).
func menuKeyLabel(defs []menu.Definition, action string) string {
	for _, def := range defs {
		if i := slices.IndexFunc(def.Items, func(it menu.Item) bool { return it.Action == action }); i >= 0 {
			return def.Items[i].KeyLabel
		}
	}
	return ""
}

// drawUniqueEmpty writes e wrapped into rect, one blank row between its parts.
func drawUniqueEmpty(screen tcell.Screen, rect Rect, e uniqueEmpty, styles *theme.Theme, style tcell.Style) {
	heading := e.Heading
	if e.AllClear {
		heading = string(styles.IconMenuJob("completed")) + " " + heading
	}
	lines := WrapTextLines(heading, rect.Width)
	headingRows := len(lines)
	for _, part := range [][]string{e.Notes, e.Hints} {
		if len(part) > 0 {
			lines = append(lines, "")
			lines = append(lines, WrapTextLines(strings.Join(part, "\n"), rect.Width)...)
		}
	}
	for i, line := range lines[:min(len(lines), rect.Height)] {
		st := style
		if e.AllClear && i < headingRows {
			st = styles.StatusStyleOn("completed", style)
		}
		primitive.Text(screen, rect.X, rect.Y+i, rect.Width, line, st)
	}
}
