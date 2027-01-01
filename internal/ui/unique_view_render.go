package ui

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/gdamore/tcell/v3"
	"github.com/mattn/go-runewidth"
	"github.com/paranoidi/paras-commander/internal/localfs"
	"github.com/paranoidi/paras-commander/internal/primitive"
	"github.com/paranoidi/paras-commander/internal/theme"
	"github.com/paranoidi/paras-commander/internal/ui/dialog"
	"github.com/paranoidi/paras-commander/internal/ui/dialog/dlg"

	"github.com/paranoidi/paras-commander/internal/tcellshim"
)

// Legend texts for the cursor row's icons, shown on the tree's bottom border.
const (
	uniqueLegendUnverified     = "copies not ruled out, not fully hashed or a potential duplicate"
	uniqueLegendDirUnverified  = "contains files with copies not ruled out"
	uniqueLegendCopyMissing    = "no copy found on disk, or changed since the last scan"
	uniqueLegendDirCopyMissing = "contains files with no copy found on disk"
	uniqueLegendMarkedSubtree  = "contains marked files"
)

func uniqueViewTitle(view *UniqueViewState, styles *theme.Theme) string {
	title := " Unique files"
	if view.Loaded {
		title += " (" + strconv.Itoa(len(view.VisibleFiles()))
		if n := view.UnverifiedCount(); n > 0 {
			title += fmt.Sprintf(", %d not fully hashed", n)
		}
		if n := view.CopyMissingCount(); n > 0 {
			title += fmt.Sprintf(", %d with no copy on disk", n)
		}
		title += ")"
	}
	if view.Verifying {
		title += fmt.Sprintf(" · verifying copies %d%%", view.VerifyPercent)
	}
	if view.Loading {
		// The lookup queries the fileindex: its database glyph, "..." without Nerd Font icons.
		icon := styles.IconFileIndex()
		if icon == "" {
			icon = styles.IconSearching()
		}
		title += " " + icon
	}
	return title + " "
}

// uniqueEndLabel is the top-right border indicator: the marked-files summary.
func uniqueEndLabel(view *UniqueViewState) string {
	n := len(view.Marked)
	if n == 0 {
		return ""
	}
	return fmt.Sprintf("%d marked (%s)", n, formatByteSizeListed(view.MarkedBytes))
}

// uniqueScopeHeader names what was checked, for the tree's header line.
func uniqueScopeHeader(view *UniqueViewState, homeDir string) string {
	parts := make([]string, len(view.Scope))
	for i, dir := range view.Scope {
		parts[i] = primitive.PathWithHomeTilde(dir, homeDir)
	}
	return strings.Join(parts, ", ")
}

// drawUniqueView paints the results tree and the destination panel.
func drawUniqueView(screen tcell.Screen, layout Layout, model Model, styles *theme.Theme, chromeBlocked bool) {
	view := &model.UniqueView
	treeRect, destRect := UniqueRects(layout, model.ActivePanel)
	params := uniqueTreeParams{
		Focused: !view.FocusPanel, ChromeBlocked: chromeBlocked, Header: uniqueScopeHeader(view, model.UserHomeDir),
		RowMarks: withRangeAnchor(rowMarksResolver(model.PinnedItems, model.JobPathMarks), view.RangeAnchor),
		Hover:    model.AuxListHover,
	}
	if len(model.UniqueList) == 0 {
		params.Empty = uniqueEmptyState(view, model.UserHomeDir, model.MenuDefinitions)
	}
	drawUniqueTree(screen, treeRect, view, model.UniqueList, params, styles)
	destID := model.inactivePanelID()
	drawEmbeddedPanel(screen, destRect, model.BrowserPanel(destID), destID, view.FocusPanel, &model, styles, chromeBlocked)
}

// uniqueTreeParams bundles the tree's rendering inputs.
type uniqueTreeParams struct {
	Focused       bool
	ChromeBlocked bool
	Header        string
	Empty         uniqueEmpty
	RowMarks      dialog.RowMarksFunc
	Hover         ListRowHover
}

func uniqueRowDetailTexts(d *UniqueRowData) (size, count string) {
	return formatByteSizeListed(d.Size), strconv.Itoa(d.Count)
}

func drawUniqueTree(screen tcell.Screen, rect Rect, view *UniqueViewState, rows []UniqueRow, p uniqueTreeParams, styles *theme.Theme) {
	filterUI := p.Focused && view.Pane.Filter.UIActive()
	title, endLabel := uniqueViewTitle(view, styles), panelSelectionSizePadded(uniqueEndLabel(view))
	if filterUI {
		title, endLabel = "", "" // drawQuickFilterTitle owns the top row
	}
	chrome := drawAuxPanelChrome(screen, rect, title, endLabel, p.Focused, p.ChromeBlocked, false, styles)
	if filterUI {
		drawQuickFilterTitle(screen, chrome.TitleX, rect.Y, chrome.TitleWidth, view.Pane.Filter, styles)
	}
	bg := chrome.ContentBG
	contentX, innerRight := rect.X+2, rect.X+rect.Width-2

	sizeW, countW := view.uniqueColumnWidths()
	sizeW, countW = max(sizeW, len([]rune(dedupListSizeTitle))), max(countW, len([]rune(dedupListCountTitle)))
	cols := dedupListColumnLayout(contentX, innerRight, sizeW, countW)
	headerY := rect.Y + 1
	headerStyle := chrome.Chrome.Header
	primitive.Text(screen, rect.X+1, headerY, rect.Width-2, "", headerStyle)
	primitive.Text(screen, contentX, headerY, cols.listW, dedupListHeader(cols.pathW, cols.sizeColW, cols.countColW, primitive.FitPathForWidth(p.Header, cols.pathW)), headerStyle)
	primitive.Text(screen, innerRight, headerY, 1, "", headerStyle)

	visibleRows := PanelListRows(rect)
	if visibleRows <= 0 {
		return
	}
	y := headerY + 1
	if len(rows) == 0 {
		drawUniqueEmpty(screen, Rect{X: contentX, Y: y, Width: cols.listW, Height: visibleRows}, p.Empty, styles, styles.JobsRow.Background(bg))
		return
	}
	scroll := max(view.Pane.ListScroll, 0)
	if scroll+visibleRows > len(rows) {
		scroll = max(0, len(rows)-visibleRows)
	}
	base := styles.PanelRowFile.Background(bg)
	dim := styles.PanelBlockedText.Background(bg)
	markedUnder := view.markedUnderDirs()
	legend := ""
	for row := range visibleRows {
		idx := scroll + row
		if idx >= len(rows) {
			break
		}
		entry := rows[idx]
		d := entry.Value
		lineY := y + row
		marked := !d.IsDir && view.Marked[d.Path]
		fullyMarked := d.IsDir && markedUnder[d.Path] == d.Count
		rowSelected := idx == view.Pane.Selected
		selected := marked || fullyMarked

		lineStyle, cursorRow := treeListRowStyle(styles, base, bg, selected, rowSelected,
			!p.ChromeBlocked && p.Hover.Active && p.Hover.Row == idx, theme.PanelListingCursorOpts{
				ChromeBlocked: p.ChromeBlocked, FileListActive: p.Focused,
				RangePending: p.Focused && view.RangeAnchor != "",
			})
		cursorStyleKey := cursorRow.IconKey
		primitive.Text(screen, rect.X+1, lineY, 1, "", lineStyle)
		drawUniquePathColumn(screen, styles, p, view, entry, markedUnder[d.Path], cols, lineY, lineStyle, cursorStyleKey, idx, rowSelected && p.Focused)
		primitive.Text(screen, cols.gapBeforeCountX, lineY, 1, "", lineStyle)

		sizeText, countText := uniqueRowDetailTexts(d)
		detailStyle := treeDetailStyle(styles, lineStyle, dim, cursorRow, selected)
		primitive.Text(screen, cols.countColX, lineY, cols.countColW, fmt.Sprintf("%*s", cols.countColW, countText), detailStyle)
		primitive.Text(screen, cols.countColX+cols.countColW, lineY, 1, "", lineStyle)
		primitive.Text(screen, cols.sizeColX, lineY, cols.sizeColW, fmt.Sprintf("%*s", cols.sizeColW, sizeText), detailStyle)
		primitive.Text(screen, innerRight, lineY, 1, "", lineStyle)
		if rowSelected && p.Focused {
			legend = uniqueRowLegend(styles, d, markedUnder[d.Path], p.RowMarks)
		}
	}
	drawAuxPanelBottomCenterLabel(screen, rect, legend, styles.PanelBottomIndicator(theme.PanelBottomIndicatorKeySelectionSize, true, false))
}

// drawUniquePathColumn paints the tree connector, folder icon, fitted name, the trailing pin / job
// marks, the marked-subtree mark and the unverified or copy-missing icon of one row.
func drawUniquePathColumn(screen tcell.Screen, styles *theme.Theme, p uniqueTreeParams, view *UniqueViewState, entry UniqueRow, markedBelow int, cols dedupListColumns, lineY int, lineStyle tcell.Style, cursorStyleKey string, idx int, matchCursor bool) {
	d := entry.Value
	connector := dedupConnectorPrefix(styles, entry.Depth, entry.LastChild, entry.AncestorHasNext)
	gutter, gutterStyle := "", lineStyle
	if d.IsDir {
		gutter, gutterStyle = treeRowGutter(styles, true, true, entry.Expanded, lineStyle, cursorStyleKey, p.ChromeBlocked)
	}
	prefixW := len([]rune(connector))
	if gutter != "" {
		prefixW += len([]rune(gutter)) + 1
	}
	marks := dialog.RowMarks{}
	if p.RowMarks != nil {
		marks = p.RowMarks(d.Path)
	}
	marksW := dlg.RowMarksWidth(marks)
	subtreeMark := d.IsDir && markedBelow > 0
	state, flagged := uniqueRowIndexState(d)
	stateIcon := styles.IconFileIndexState(state)
	showState := flagged && stateIcon != 0
	fitW := cols.pathW - prefixW - marksW
	if subtreeMark {
		fitW -= 2
	}
	if showState {
		fitW -= 2
	}
	text := primitive.FitPathForWidth(d.Display, max(fitW, 4))
	_, rowBG, _ := tcellshim.StyleParts(lineStyle)
	var spans []primitive.Span
	if text == d.Display {
		matchStyle := styles.FuzzyHighlight
		if matchCursor {
			matchStyle = styles.FuzzyHighlightCursor
		}
		off := 0
		if gutter != "" {
			off = 1 // leading space before the text
		}
		for _, r := range view.Pane.Filter.Ranges(idx) {
			spans = append(spans, primitive.Span{Start: off + r.Start, End: off + r.End, Style: matchStyle.Background(rowBG)})
		}
	}
	x, right := cols.pathX, cols.pathX+cols.pathW
	primitive.Text(screen, x, lineY, cols.pathW, connector, styles.PanelRowTreeConnector.Background(rowBG))
	x += len([]rune(connector))
	if gutter != "" {
		primitive.Text(screen, x, lineY, right-x, gutter, gutterStyle)
		x += len([]rune(gutter))
		primitive.StyledText(screen, x, lineY, right-x, " "+text, lineStyle, spans)
		x++
	} else {
		primitive.StyledText(screen, x, lineY, right-x, text, lineStyle, spans)
	}
	x += runewidth.StringWidth(text)
	if marksW > 0 && x+marksW <= right {
		x += dlg.DrawRowMarksSuffix(screen, x, lineY, marksW, marks, rowBG, styles)
	}
	if subtreeMark && x+1 < right {
		base := styles.PanelRowMarkSelectionSubtree
		if p.ChromeBlocked {
			base = styles.PanelBlockedRowSelected
		}
		primitive.Text(screen, x+1, lineY, 1, string(styles.IconFilelistSelectionSubtree()), styles.RowIconStyle(cursorStyleKey, base, rowBG))
		x += 2
	}
	if showState && x+1 < right {
		primitive.Text(screen, x+1, lineY, 1, string(stateIcon), styles.RowIconStyle(cursorStyleKey, styles.PanelFileIndexStyle(state), rowBG))
	}
}

// uniqueRowIndexState is the state d's one index icon shows; flagged is false when it has none. A
// copy gone from disk outranks one that is only uncertain.
func uniqueRowIndexState(d *UniqueRowData) (state string, flagged bool) {
	if d.CopyMissing > 0 {
		return localfs.IndexStatusMissing, true
	}
	return localfs.IndexStatusUnhashed, d.Unverified > 0
}

// uniqueRowLegend lists "<icon> <meaning>" for the icons on the cursor row, in paint order.
func uniqueRowLegend(styles *theme.Theme, d *UniqueRowData, markedBelow int, rowMarks dialog.RowMarksFunc) string {
	var parts []string
	add := func(icon rune, text string) { parts = append(parts, string(icon)+" "+text) }
	if rowMarks != nil {
		m := rowMarks(d.Path)
		if m.HasJob {
			add(styles.IconFilelistJob(), dedupLegendJob)
		}
		if m.Pinned {
			add(styles.IconPinRune(), dedupLegendPinned)
		}
		if m.RangeAnchor {
			add(styles.IconFilelistRangeAnchor(), dedupLegendRangeAnchor)
		}
	}
	if d.IsDir && markedBelow > 0 {
		add(styles.IconFilelistSelectionSubtree(), uniqueLegendMarkedSubtree)
	}
	state, flagged := uniqueRowIndexState(d)
	if icon := styles.IconFileIndexState(state); flagged && icon != 0 {
		file, dir := uniqueLegendUnverified, uniqueLegendDirUnverified
		if state == localfs.IndexStatusMissing {
			file, dir = uniqueLegendCopyMissing, uniqueLegendDirCopyMissing
		}
		if d.IsDir {
			add(icon, dir)
		} else {
			add(icon, file)
		}
	}
	return strings.Join(parts, ", ")
}
