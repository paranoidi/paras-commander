package ui

import (
	"github.com/gdamore/tcell/v2"
	"github.com/paranoidi/paras-commander/internal/gitstatus"
	"github.com/paranoidi/paras-commander/internal/jobs"
	"github.com/paranoidi/paras-commander/internal/localfs"
	"github.com/paranoidi/paras-commander/internal/panel"
	"github.com/paranoidi/paras-commander/internal/primitive"
	"github.com/paranoidi/paras-commander/internal/theme"

	"github.com/paranoidi/paras-commander/internal/tcellshim"
)

const (
	panelListGitCells = 2 // staged + unstaged status (eza --git)
	panelListGitGap   = 1 // space before devicon strip
)

// panelListGitStripWidth is horizontal space reserved before the icon strip and name columns.
func panelListGitStripWidth() int {
	return panelListGitCells + panelListGitGap
}

func panelListReservedBeforeName(showGit, nameOnly bool) int {
	if nameOnly || !showGit {
		return 0
	}
	return panelListGitStripWidth()
}

func panelListGitColumnActive(state panel.State, nameOnly bool) bool {
	return (state.GitColumnActive || state.WithIndex) && !nameOnly
}

func panelGitCell(entry localfs.Entry, byPath map[string]gitstatus.Cell) gitstatus.Cell {
	if byPath == nil {
		return gitstatus.Cell{Staged: gitstatus.NotModified, Unstaged: gitstatus.NotModified}
	}
	if c, ok := byPath[entry.Path]; ok {
		return c
	}
	return gitstatus.Cell{Staged: gitstatus.NotModified, Unstaged: gitstatus.NotModified}
}

func gitStatusDimOnUsageBar(st gitstatus.Status) bool {
	return st == gitstatus.NotModified || st == gitstatus.Ignored
}

// gitStatusCellStyle styles one git status cell. barIconKey (Theme.DiskUsageBarIconKey, "" off the
// bar) selects the bar style whose git group, when listed, overrides the color on a disk-usage bar
// cell, on the cursor row too. Without a git group, unmodified and ignored cells take the bar
// style's foreground.
func gitStatusCellStyle(st gitstatus.Status, rowStyle tcell.Style, styles *theme.Theme, cursorRow, diskUsageOverlay bool, usageAccent tcell.Style, barIconKey string) tcell.Style {
	rowFG, rowBG, rowAttrs := tcellshim.StyleParts(rowStyle)
	var fg tcell.Color
	var attrs tcell.AttrMask
	barFG, onBar := styles.DiskUsageBarIconColor(barIconKey, theme.BarIconGit)
	switch {
	case cursorRow:
		fg, attrs = rowFG, rowAttrs
	case diskUsageOverlay && !onBar && gitStatusDimOnUsageBar(st):
		fg, _, attrs = tcellshim.StyleParts(usageAccent)
	default:
		fg, _, attrs = tcellshim.StyleParts(styles.PanelGitStyle(st.ThemeKey()))
	}
	if onBar {
		fg = barFG
		attrs &^= tcell.AttrBold // bold-as-bright would turn the icon color into the bar's grey
	}
	return tcell.StyleDefault.Foreground(fg).Background(rowBG).Attributes(attrs)
}

func paintGitColumn(screen tcell.Screen, x, y int, cell gitstatus.Cell, rowStyle tcell.Style, styles *theme.Theme, cursorRow, diskUsageOverlay bool, usageAccent tcell.Style, barIconKey string) {
	for i, st := range []gitstatus.Status{cell.Staged, cell.Unstaged} {
		s := gitStatusCellStyle(st, rowStyle, styles, cursorRow, diskUsageOverlay, usageAccent, barIconKey)
		screen.SetContent(x+i, y, st.Rune(), nil, s)
	}
}

// scanPending reports whether a row has yet to settle under a scan: it is not hashed (Unhashed), or
// it is new or changed, which the walk has passed but the listing has yet to show as indexed. A task
// job keeps such a row scanning after its walk of the row's source is done (rootMatch); an excluded,
// missing or indexed row settles at once.
func scanPending(e localfs.Entry) bool {
	return e.Unhashed || e.IndexStatus == localfs.IndexStatusNew || e.IndexStatus == localfs.IndexStatusChanged
}

// indexRowState is the fileindex state icon key of a row: scanning while a task job (a scan or
// prune) works on it, a scan's included until the row has settled (scanPending); checking while a
// drift pass has yet to report on it (driftPending), else the overlay's IndexStatus ("" for rows the
// index has no opinion on).
func indexRowState(entry localfs.Entry, jobMarks []JobPathMark, driftPending bool) string {
	if entry.IndexStatus == "" {
		return ""
	}
	if m, ok := EntryPathJobMark(entry.Path, jobMarks, scanPending(entry)); ok && jobs.Type(m.Type) == jobs.TypeTask && jobs.Status(m.Status).IsActive() {
		return localfs.IndexStatusScanning
	}
	if driftPending {
		return localfs.IndexStatusChecking
	}
	return entry.IndexStatus
}

// paintIndexColumn paints a row's fileindex state icon in the git strip while the panel browses
// with fileindex; the second cell stays blank. While panel chrome is blocked the icon takes the
// [panel.blocked] text colour instead of its state colour. barIconKey (Theme.DiskUsageBarIconKey,
// "" off the bar) overrides the icon colour on a disk-usage bar cell.
func paintIndexColumn(screen tcell.Screen, x, y int, state string, rowStyle tcell.Style, styles *theme.Theme, cursorRow, chromeBlocked bool, barIconKey string) {
	_, rowBG, rowAttrs := tcellshim.StyleParts(rowStyle)
	icon := ' '
	s := tcell.StyleDefault.Background(rowBG).Attributes(rowAttrs)
	if r := styles.IconFileIndexState(state); state != "" && r != 0 {
		icon = r
		fg, _, attrs := tcellshim.StyleParts(styles.PanelFileIndexStyle(state))
		if chromeBlocked {
			fg, _, attrs = tcellshim.StyleParts(styles.PanelBlockedText)
		}
		if cursorRow {
			fg, _, _ = tcellshim.StyleParts(rowStyle)
			attrs = rowAttrs
		}
		if c, ok := styles.DiskUsageBarIconColor(barIconKey, theme.BarIconFileIndex); ok {
			fg = c
			attrs &^= tcell.AttrBold // bold-as-bright would turn the icon color into the bar's grey
		}
		s = tcell.StyleDefault.Foreground(fg).Background(rowBG).Attributes(attrs)
	}
	screen.SetContent(x, y, icon, nil, s)
	screen.SetContent(x+1, y, ' ', nil, s)
}

func paintGitGap(screen tcell.Screen, x, y int, style tcell.Style) {
	screen.SetContent(x+panelListGitCells, y, ' ', nil, style)
}

func paintGitHeader(screen tcell.Screen, x, y int, headerStyle tcell.Style, styles *theme.Theme, withIndex bool) {
	icon := styles.IconGit()
	if withIndex {
		if icon = styles.IconFileIndex(); icon == "" {
			icon = "ix" // no Nerd Font icons
		}
	}
	primitive.Text(screen, x, y, panelListGitCells, icon, headerStyle)
	paintGitGap(screen, x, y, headerStyle)
}

// paintGitStripBlank fills the git column and gap with spaces (empty listing rows).
func paintGitStripBlank(screen tcell.Screen, x, y int, style tcell.Style) {
	for i := 0; i < panelListGitStripWidth(); i++ {
		screen.SetContent(x+i, y, ' ', nil, style)
	}
}

// paintGitRowTrailingGap paints the separator after status icons on data rows.
func paintGitRowTrailingGap(screen tcell.Screen, x, y int, style tcell.Style) {
	paintGitGap(screen, x, y, style)
}
