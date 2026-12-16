package ui

import (
	"fmt"
	"slices"

	"github.com/gdamore/tcell/v3"
	"github.com/mattn/go-runewidth"
	"github.com/paranoidi/paras-commander/internal/primitive"
	"github.com/paranoidi/paras-commander/internal/theme"
)

// CopiesTooltip is the box that lists the other indexed copies of the file under a panel's
// cursor (Browse with fileindex). Lines are formatted by the fileindex handler; the box is drawn
// only while Path is still the cursor entry of PanelID, so a stale one never shows.
type CopiesTooltip struct {
	PanelID int
	Path    string
	Lines   []string
}

// copiesTooltipMaxRows caps the box height; longer lists end in a "+N more" row.
const copiesTooltipMaxRows = 10

// copiesTooltipRows is lines unchanged when they fit in copiesTooltipMaxRows, else the first
// copiesTooltipMaxRows-1 lines and a "+N more" row counting the rest.
func copiesTooltipRows(lines []string) []string {
	if len(lines) <= copiesTooltipMaxRows {
		return lines
	}
	keep := copiesTooltipMaxRows - 1
	return append(slices.Clone(lines[:keep]), fmt.Sprintf("+%d more", len(lines)-keep))
}

// copiesTooltipPlace is the top-left cell of a w x h box attached to the cursor row at screen row
// rowY with its left edge wanted at x: directly below the row when it fits above bottom (the
// panel column's bottom edge), else directly above it; shifted left when it would pass the
// screen's right edge (screenW).
func copiesTooltipPlace(x, rowY, w, h, bottom, screenW int) (px, py int) {
	py = rowY + 1
	if py+h > bottom {
		py = rowY - h
	}
	return max(0, min(x, screenW-w)), py
}

// copiesTooltipCursorRow is the screen cell of the cursor row's name column in panelID's classic
// file list frame file (the same column layout drawPanel uses) and whether the cursor row is
// drawn. A carousel panel has no tooltip.
func copiesTooltipCursorRow(file Rect, model *Model, panelID int) (x, y int, ok bool) {
	state := model.PanelForFileListRender(panelID)
	row := state.Cursor - state.ScrollOffset
	if state.CarouselMode || row < 0 || row >= PanelListRows(file) {
		return 0, 0, false
	}
	l := panelColumnLayout(file, state, PanelDisplayConfig{ShowIcons: model.UseNerdfontIcons, NarrowPanelsNameOnly: model.NarrowPanelsNameOnly})
	return l.IconStart + l.IconStrip, PanelListTop(file) + row, true
}

// drawCopiesTooltip paints the tooltip over whatever is drawn, the other panel included, when it
// belongs to the focused panel's current cursor entry. column is that panel's whole column.
func drawCopiesTooltip(screen tcell.Screen, layout Layout, file, column Rect, model *Model, styles *theme.Theme) {
	t := model.CopiesTooltip
	if len(t.Lines) == 0 || t.PanelID != model.ActivePanel || model.renderSubFocus() != SubFocusFileList ||
		model.ModalDialogOpen() || model.Menu.Open {
		return
	}
	state := model.PanelForFileListRender(t.PanelID)
	if entry, _, ok := state.VisibleEntry(state.Cursor); !ok || entry.Path != t.Path {
		return
	}
	x, rowY, ok := copiesTooltipCursorRow(file, model, t.PanelID)
	if !ok {
		return
	}
	rows := copiesTooltipRows(t.Lines)
	w := 0
	for _, l := range rows {
		w = max(w, runewidth.StringWidth(l)+2) // one space of padding each side
	}
	px, py := copiesTooltipPlace(x, rowY, w, len(rows), column.Y+column.Height, layout.Width)
	for i, l := range rows {
		primitive.Text(screen, px, py+i, w, " "+l+" ", styles.TooltipText)
	}
}
