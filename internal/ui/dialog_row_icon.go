package ui

import (
	"path/filepath"

	"github.com/gdamore/tcell/v3"
	"github.com/paranoidi/paras-commander/internal/localfs"
	"github.com/paranoidi/paras-commander/internal/theme"
	"github.com/paranoidi/paras-commander/internal/ui/dialog"

	"github.com/paranoidi/paras-commander/internal/tcellshim"
)

func findEntryLocalfs(e dialog.FindEntry) localfs.Entry {
	t := e.Type
	if t == 0 {
		if e.IsDir {
			t = localfs.EntryDirectory
		} else {
			t = localfs.EntryFile
		}
	}
	return localfs.Entry{
		Name: filepath.Base(filepath.FromSlash(e.RelLine)),
		Path: e.RelLine,
		Type: t,
	}
}

func deleteListEntryLocalfs(e dialog.DeleteListEntry) localfs.Entry {
	t := e.Type
	if t == 0 {
		t = localfs.EntryFile
	}
	return localfs.Entry{
		Name: e.Name,
		Path: e.Path,
		Type: t,
	}
}

// DialogListIconLeadingWidth is the horizontal space before list text when file icons are shown.
func DialogListIconLeadingWidth(showIcons bool) int {
	if !showIcons {
		return 0
	}
	return panelIconStripCells
}

// PaintDialogRowIcon draws the same devicon strip as the panel file list (no cursor/selection tint).
// Find and delete dialog lists pass a zero PanelIconStripContext so directories always use the
// default closed-folder icon and color—no other-panel, mount, or disk-usage icon semantics.
func PaintDialogRowIcon(screen tcell.Screen, x, y int, entry localfs.Entry, styles *theme.Theme) {
	typeStyle := styles.PanelListingEntryStyle(entry.Type, false)
	typeFG, _, _ := tcellshim.StyleParts(typeStyle)
	_, surfBg, _ := tcellshim.StyleParts(styles.DialogSurface)
	iconStyle := typeStyle.Foreground(typeFG).Background(surfBg)
	paintPanelIconStrip(screen, x, y, entry, iconStyle, styles, PanelIconStripContext{})
}

// PaintFindDialogRowIcon draws file-list devicons for one find dialog row; disabled draws them
// in the disabled option style (the blocked-chrome icon colours of the panel strip).
func PaintFindDialogRowIcon(screen tcell.Screen, x, y int, entry dialog.FindEntry, disabled bool, styles *theme.Theme) {
	if disabled {
		paintPanelIconStrip(screen, x, y, findEntryLocalfs(entry), styles.DialogOptionDisabledStyle(), styles, PanelIconStripContext{ChromeBlocked: true})
		return
	}
	PaintDialogRowIcon(screen, x, y, findEntryLocalfs(entry), styles)
}

// PaintDeleteDialogRowIcon draws file-list devicons for one delete dialog row.
func PaintDeleteDialogRowIcon(screen tcell.Screen, x, y int, entry dialog.DeleteListEntry, styles *theme.Theme) {
	PaintDialogRowIcon(screen, x, y, deleteListEntryLocalfs(entry), styles)
}

// PaintDirRowIcon draws the closed-folder devicon for a dialog list row naming directory dir
// (dialog.DirRowIconPainter: Jump to directory, the remove-empty-directories confirmation).
func PaintDirRowIcon(screen tcell.Screen, x, y int, dir string, styles *theme.Theme) {
	PaintDialogRowIcon(screen, x, y, localfs.Entry{Name: filepath.Base(dir), Path: dir, Type: localfs.EntryDirectory}, styles)
}
