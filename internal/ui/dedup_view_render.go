package ui

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/gdamore/tcell/v3"
	"github.com/mattn/go-runewidth"
	comparepkg "github.com/paranoidi/paras-commander/internal/compare"
	"github.com/paranoidi/paras-commander/internal/localfs"
	"github.com/paranoidi/paras-commander/internal/panel"
	"github.com/paranoidi/paras-commander/internal/panellist"
	"github.com/paranoidi/paras-commander/internal/primitive"
	"github.com/paranoidi/paras-commander/internal/search"
	"github.com/paranoidi/paras-commander/internal/theme"
	"github.com/paranoidi/paras-commander/internal/ui/dialog"
	"github.com/paranoidi/paras-commander/internal/ui/dialog/dlg"
	"github.com/paranoidi/paras-commander/internal/ui/geom"

	"github.com/paranoidi/paras-commander/internal/tcellshim"
)

const (
	dedupListSizeTitle  = "Size"
	dedupListCountTitle = "Count"
)

// dedupListColumns holds horizontal layout for the dedup tree list header and rows.
type dedupListColumns struct {
	pathW, pathX, gapBeforeCountX, countColX, countColW, sizeColX, sizeColW, sizeColRight, innerRight, listW int
}

func dedupRowDetailTexts(d *DedupRowData) (size, count string) {
	switch {
	case d.ShowSize:
		return formatByteSizeListed(d.Size), strconv.Itoa(d.Copies)
	case d.Kind == DedupRowDir:
		return formatByteSizeListed(d.WastedBytes), strconv.Itoa(d.DupCount)
	default:
		return "", ""
	}
}

func dedupListColumnWidths(rows []DedupRow) (sizeW, countW int) {
	sizeW = len([]rune(dedupListSizeTitle))
	countW = len([]rune(dedupListCountTitle))
	for _, row := range rows {
		s, c := dedupRowDetailTexts(row.Value)
		sizeW = max(sizeW, len([]rune(s)))
		countW = max(countW, len([]rune(c)))
	}
	return max(sizeW, 1), max(countW, 1)
}

// dedupListColumnLayout places Count and Size in compact trailing columns, right-aligned
// with one space between them and one inner margin cell at innerRight.
func dedupListColumnLayout(contentX, innerRight, sizeW, countW int) dedupListColumns {
	sizeColRight := innerRight - 1
	sizeColX := sizeColRight - sizeW + 1
	countColRight := sizeColX - 2
	countColX := countColRight - countW + 1
	gapBeforeCountX := countColX - 1
	pathX := contentX
	pathW := max(gapBeforeCountX-pathX, 1)
	listW := sizeColRight - contentX + 1
	return dedupListColumns{
		pathW:           pathW,
		pathX:           pathX,
		gapBeforeCountX: gapBeforeCountX,
		countColX:       countColX,
		countColW:       countW,
		sizeColX:        sizeColX,
		sizeColW:        sizeW,
		sizeColRight:    sizeColRight,
		innerRight:      innerRight,
		listW:           listW,
	}
}

// dedupListHeader formats the list header row: path label, Count, and Size columns.
func dedupListHeader(pathW, sizeW, countW int, pathLabel string) string {
	pathTitle := truncateHeaderRunes(pathW, pathLabel)
	sizeTitle := truncateHeaderRunes(sizeW, dedupListSizeTitle)
	countTitle := truncateHeaderRunes(countW, dedupListCountTitle)
	return fmt.Sprintf("%-*s %*s %*s", pathW, pathTitle, countW, countTitle, sizeW, sizeTitle)
}

// DedupSecondaryRects splits the dedup view's secondary column into the Copies pane and a
// browse panel below it. Single source for drawing, visible-row counts, and browse-panel metrics.
func DedupSecondaryRects(sec Rect) (copies, browse Rect) {
	top, _ := geom.SplitLowerPercent(sec.Height, 50)
	copies = Rect{X: sec.X, Y: sec.Y, Width: sec.Width, Height: top}
	browse = Rect{X: sec.X, Y: sec.Y + top, Width: sec.Width, Height: sec.Height - top}
	return copies, browse
}

// drawDedupBrowsePanel paints the browse panel under Copies: a real file-list panel
// (Model.DedupPanel) that follows the source row (see internal/app/dedup_browse.go).
func drawDedupBrowsePanel(screen tcell.Screen, layout Layout, model Model, styles *theme.Theme, chromeBlocked bool) {
	if model.DedupSnapshot.Phase != comparepkg.DedupDone {
		return
	}
	_, rect := DedupSecondaryRects(layout.Secondary)
	drawEmbeddedPanel(screen, rect, &model.DedupPanel, model.DedupPanelID, model.DedupView.FocusPanel, &model, styles, chromeBlocked)
}

// drawEmbeddedPanel paints a view's embedded file-list panel p (registry ID id) in rect; focus
// gives it the active chrome and cursor row.
func drawEmbeddedPanel(screen tcell.Screen, rect Rect, p *panel.State, id int, focus bool, model *Model, styles *theme.Theme, chromeBlocked bool) {
	if rect.Width <= 0 || rect.Height <= 0 {
		return
	}
	rowHover, rowHoverEntry := model.PanelRowHover.at(id)
	drawPanel(screen, rect, *p,
		PanelStyleConfig{Styles: styles, ScrollbarStyle: model.PanelScrollbar},
		PanelContext{
			PanelID: id, FileListActive: focus, CursorRowActive: focus,
			ChromeBlocked: chromeBlocked, ActivePanel: model.ActivePanel,
			RowHover: rowHover, RowHoverEntry: rowHoverEntry,
			SyncDriverPanelID: -1, QuickViewDriverPanelID: -1, SplitOrientation: model.SplitOrientation,
		},
		PanelDisplayConfig{
			ShowIcons: model.UseNerdfontIcons, UserHomeDir: model.UserHomeDir, VolumeInfo: model.PanelVolumeInfo,
			Painter: model.DiskUsage, DiskUsageDescendIntoMountPoints: model.DiskUsageDescendIntoMountPoints,
			DiskUsageGoduIgnore: model.DiskUsageGoduIgnore, JobMarks: model.JobPathMarks,
			NarrowPanelsNameOnly: model.NarrowPanelsNameOnly, ScrollbarShowInactive: model.PanelScrollbarInactive,
			// nil counts unless the panel browses with fileindex (the Other copies view's does)
			DuplicateCounts: duplicateCounts{p.ContentHashCounts()}, DuplicateCursorHash: cursorContentHash(p),
		})
}

func drawDedupView(
	screen tcell.Screen,
	layout Layout,
	view DedupViewState,
	snap comparepkg.DedupSnapshot,
	list []DedupRow,
	copies []DedupRow,
	styles *theme.Theme,
	chromeBlocked bool,
	userHomeDir string,
	orientation SplitOrientation,
	rowMarks dialog.RowMarksFunc,
	hover ListRowHover,
) {
	if snap.Phase != comparepkg.DedupDone {
		return
	}

	rootHeader := primitive.PathWithHomeTilde(snap.EffectiveDisplayRoot().String(), userHomeDir)
	emptyText := "No duplicate files found"
	if view.OutsideOf != "" {
		rootHeader = primitive.PathWithHomeTilde(view.OutsideOf, userHomeDir)
		emptyText = "No copies outside " + rootHeader
	}
	sets := dedupMarkSetsFor(snap, view)
	var copyFullyMarkedDirs map[string]bool
	if sel, ok := dedupRowAt(list, view.SourceRow); ok && sel.Value.Kind == DedupRowFile {
		copyFullyMarkedDirs = dedupCopyFullyMarkedFor(snap, view, sel)
	}
	activeGroup := -1
	if src, ok := view.settledSource(list); ok {
		activeGroup = src.Value.GroupIdx
	}
	hintDirs, twinDirs := DedupCursorHintDirs(snap, view, list)
	mainAnchor, copiesAnchor := view.RangeAnchor, ""
	if view.FocusCopies {
		mainAnchor, copiesAnchor = "", view.RangeAnchor
	}
	drawDedupTreePane(screen, layout.Primary, dedupPaneParams{
		Title:        dedupViewTitle(snap, view.OutsideOf != "", view.IgnoredEmptyCount, view.RecheckPercent()),
		EndLabel:     panelSelectionSizePadded(dedupEndLabel(view)),
		Header:       rootHeader,
		Rows:         list,
		Pane:         view.Main,
		Focused:      !view.FocusCopies && !view.FocusPanel,
		RangePending: !view.FocusCopies && !view.FocusPanel && view.RangeAnchor != "",
		EmptyText:    emptyText,
		ActiveGroup:  activeGroup,
		HintDirs:     hintDirs,
		TwinDirs:     twinDirs,
		TreeFullDirs: view.TreeDirs,
		Marks:        sets,
		RowMarks:     withRangeAnchor(rowMarks, mainAnchor),
		Hover:        dedupPaneHover(hover, false),
	}, snap, view, styles, chromeBlocked)

	copiesHeader := ""
	copiesEmpty := "Select a file or duplicate dir"
	if sel, ok := dedupRowAt(list, view.SourceRow); ok {
		switch {
		case sel.Value.Kind == DedupRowFile:
			copiesHeader = sel.Value.File.Rel
			copiesEmpty = "No other copies"
		case sel.Value.DirDup != comparepkg.DirNone:
			copiesHeader = sel.Value.DirRel + "/"
			copiesEmpty = "No other copies"
		}
	}
	copiesRect, _ := DedupSecondaryRects(layout.Secondary)
	drawDedupTreePane(screen, copiesRect, dedupPaneParams{
		Title:           " Copies ",
		Header:          copiesHeader,
		Rows:            copies,
		Pane:            view.Copies,
		Focused:         view.FocusCopies && !view.FocusPanel,
		RangePending:    view.FocusCopies && !view.FocusPanel && view.RangeAnchor != "",
		EmptyText:       copiesEmpty,
		ActiveGroup:     -1,
		CopiesPane:      true,
		FullyMarkedDirs: copyFullyMarkedDirs,
		Marks:           sets,
		RowMarks:        withRangeAnchor(rowMarks, copiesAnchor),
		Hover:           dedupPaneHover(hover, true),
	}, snap, view, styles, chromeBlocked)
}

func dedupRowAt(rows []DedupRow, idx int) (DedupRow, bool) {
	if idx < 0 || idx >= len(rows) {
		return DedupRow{Value: &DedupRowData{}}, false
	}
	return rows[idx], true
}

// dedupPaneParams bundles per-pane rendering inputs for drawDedupTreePane.
type dedupPaneParams struct {
	Title           string
	EndLabel        string
	Header          string
	Rows            []DedupRow
	Pane            DedupPane
	Focused         bool
	EmptyText       string
	ActiveGroup     int
	HintDirs        map[string]bool     // dirs mode: DirRel keys whose subtree contains ActiveGroup or a twin dir (collapsed-folder hint)
	TwinDirs        map[string]bool     // dirs mode: duplicate-directory twins of the cursor folder (always hinted)
	CopiesPane      bool                // copies pane: dir rows can show fully-marked copy styling
	FullyMarkedDirs map[string]bool     // copies pane: DirRel keys whose entire descendant copy subtree is marked
	TreeFullDirs    bool                // tree pane: dir rows whose whole file subtree is marked (Marks.full) show fully-marked styling
	Marks           *dedupMarkSets      // snapshot-wide per-dir marked/kept/danger counters; nil answers false
	RangePending    bool                // focused pane with a pending range-select anchor: cursor row uses panel.row.cursor.range
	RowMarks        dialog.RowMarksFunc // resolves the pin/in-progress-job trailing marks for one row's absolute path
	Hover           ListRowHover        // row under the mouse pointer in this pane (jobs.row.hover unless it is the cursor row)
}

// dedupPaneHover is hover when it is on the pane (copies selects the Copies pane), else none.
func dedupPaneHover(hover ListRowHover, copies bool) ListRowHover {
	if hover.Copies != copies {
		return ListRowHover{}
	}
	return hover
}

// drawDedupTreePane paints one tree pane: chrome, header line, and tree rows
// with expander gutter and the size/details column.
func drawDedupTreePane(
	screen tcell.Screen,
	rect Rect,
	p dedupPaneParams,
	snap comparepkg.DedupSnapshot,
	view DedupViewState,
	styles *theme.Theme,
	chromeBlocked bool,
) {
	filterUI := p.Focused && p.Pane.Filter.UIActive()
	title, endLabel := p.Title, p.EndLabel
	if filterUI {
		title, endLabel = "", "" // drawQuickFilterTitle owns the top row
	}
	layoutChrome := drawAuxPanelChrome(screen, rect, title, endLabel, p.Focused, chromeBlocked, false, styles)
	if filterUI {
		drawQuickFilterTitle(screen, layoutChrome.TitleX, rect.Y, layoutChrome.TitleWidth, p.Pane.Filter, styles)
	}
	bg := layoutChrome.ContentBG

	contentX := rect.X + 2
	innerRight := rect.X + rect.Width - 2

	headerY := rect.Y + 1
	y := headerY + 1
	headerStyle := layoutChrome.Chrome.Header
	var sizeW, countW int
	if p.CopiesPane || view.Cache == nil || len(p.Rows) == 0 {
		sizeW, countW = view.Cache.columnWidths(p.Rows)
	} else {
		sizeW, countW = dedupTreeFor(snap, view).columnWidths()
	}
	cols := dedupListColumnLayout(contentX, innerRight, sizeW, countW)
	pathHeader := primitive.FitPathForWidth(p.Header, cols.pathW)
	primitive.Text(screen, rect.X+1, headerY, rect.Width-2, "", headerStyle)
	primitive.Text(screen, contentX, headerY, cols.listW, dedupListHeader(cols.pathW, cols.sizeColW, cols.countColW, pathHeader), headerStyle)
	primitive.Text(screen, innerRight, headerY, 1, "", headerStyle)

	visibleRows := PanelListRows(rect)
	if visibleRows <= 0 {
		return
	}

	if len(p.Rows) == 0 {
		primitive.Text(screen, contentX, y, cols.listW, p.EmptyText, styles.JobsRow.Background(bg))
		primitive.Text(screen, innerRight, y, 1, "", styles.JobsRow.Background(bg))
		return
	}

	n := len(p.Rows)
	scroll := max(p.Pane.ListScroll, 0)
	if scroll+visibleRows > n {
		scroll = max(0, n-visibleRows)
	}

	pathW := cols.pathW
	pathX := cols.pathX
	gapBeforeCountX := cols.gapBeforeCountX

	base := styles.PanelRowFile.Background(bg)
	dim := styles.PanelBlockedText.Background(bg)
	legend := ""
	for row := range visibleRows {
		idx := scroll + row
		if idx >= n {
			break
		}
		entry := p.Rows[idx]
		d := entry.Value
		lineY := y + row
		kept := d.Kind == DedupRowFile && view.Kept[d.AbsKey]
		marked := d.Kind == DedupRowFile && view.Marked[d.AbsKey] && !kept
		rowSelected := idx == p.Pane.Selected
		groupAllMarked := d.Kind == DedupRowFile && p.Marks.groupFull(snap, d.GroupIdx, view.Marked)
		dirFullyMarked := d.Kind == DedupRowDir && (p.FullyMarkedDirs[d.DirRel] || (p.TreeFullDirs && p.Marks.full(d.DirRel)))

		flags := dedupRowFlags{
			RowSelected:    rowSelected,
			Kept:           kept,
			Marked:         marked,
			GroupAllMarked: groupAllMarked,
			DirFullyMarked: dirFullyMarked,
			RangePending:   rowSelected && p.RangePending,
		}
		hovered := !rowSelected && !chromeBlocked && p.Hover.Active && p.Hover.Row == idx
		lineStyle, cursorRow := dedupRowStyle(styles, p, d, entry, flags, chromeBlocked, hovered, base, bg)

		primitive.Text(screen, rect.X+1, lineY, 1, "", lineStyle)

		cursorStyleKey := cursorRow.IconKey
		hinted := dedupRowHinted(p, d, entry, rowSelected)
		if rowSelected && p.Focused && !view.SourceStale { // a held nav key defers it like the hints
			legend = dedupRowLegend(styles, p, snap, d, hinted, groupAllMarked)
		}
		drawDedupPathColumn(screen, styles, p, snap, d, entry, lineY, pathX, pathW, lineStyle, cursorStyleKey, chromeBlocked, hinted, groupAllMarked, p.Pane.Filter.Ranges(idx), rowSelected && p.Focused)
		primitive.Text(screen, gapBeforeCountX, lineY, 1, "", lineStyle)

		infoRow := cursorRow
		if flags.ownCursorStyle(p.Focused) {
			infoRow = theme.PanelListingCursorRow{} // its own cursor style colors the columns too
		}
		detailStyle := treeDetailStyle(styles, lineStyle, dim, infoRow, rowSelected || kept || groupAllMarked || dirFullyMarked)
		drawDedupDetailColumns(screen, cols, d, lineY, lineStyle, detailStyle, innerRight)
	}
	drawAuxPanelBottomCenterLabel(screen, rect, legend, styles.PanelBottomIndicator(theme.PanelBottomIndicatorKeySelectionSize, true, false))
}

// dedupRowFlags bundles the per-row booleans dedupRowStyle picks a style from.
type dedupRowFlags struct {
	RowSelected    bool
	Kept           bool
	Marked         bool
	GroupAllMarked bool
	DirFullyMarked bool
	RangePending   bool
}

// ownCursorStyle reports whether the cursor row takes the view's own kept / all-marked cursor
// style instead of the file list's cursor.
func (f dedupRowFlags) ownCursorStyle(focused bool) bool {
	return f.RowSelected && focused && !f.RangePending && (f.Kept || f.GroupAllMarked)
}

// dedupRowStyle picks the row's line style from precomputed per-row flags and, on the cursor or
// hovered row, the file list's cursor treatment (theme.PanelListingCursorRow; zero elsewhere).
func dedupRowStyle(styles *theme.Theme, p dedupPaneParams, d *DedupRowData, entry DedupRow, f dedupRowFlags, chromeBlocked, hovered bool, base tcell.Style, bg tcell.Color) (tcell.Style, theme.PanelListingCursorRow) {
	rowBase := base
	if dedupRowHinted(p, d, entry, f.RowSelected) {
		rowBase = styles.PanelHint.Background(bg)
	}
	selected := f.Marked || f.DirFullyMarked
	if f.RowSelected {
		cursor := styles.PanelListingCursor(rowBase, rowBase, theme.PanelListingCursorOpts{
			ChromeBlocked: chromeBlocked, FileListActive: p.Focused, Selected: selected, RangePending: f.RangePending,
		})
		if f.ownCursorStyle(p.Focused) {
			if f.Kept {
				return styles.PanelDedupRowCursorKeep, cursor
			}
			return styles.PanelDedupRowCursorAllMarked, cursor
		}
		return cursor.Line, cursor
	}
	lineStyle := rowBase
	switch {
	case f.Kept:
		lineStyle = styles.PanelDedupRowKeep.Background(bg)
	case f.GroupAllMarked:
		lineStyle = styles.PanelDedupRowAllMarked.Background(bg)
	case f.Marked, f.DirFullyMarked:
		lineStyle = styles.PanelListingSelectedStyle(chromeBlocked).Background(bg)
	}
	if hovered {
		hover := styles.PanelListingHover(rowBase, lineStyle, selected)
		return hover.Line, hover
	}
	return lineStyle, theme.PanelListingCursorRow{}
}

// dedupRowHinted reports whether a row relates to the cursor row: a sibling copy in the
// active group, a twin of the cursor's duplicate directory, or a collapsed dir whose
// subtree contains either. Such rows
// get panel.hint and the icons.dedup.related suffix (the icon survives kept/marked colors).
func dedupRowHinted(p dedupPaneParams, d *DedupRowData, entry DedupRow, rowSelected bool) bool {
	if d.Kind == DedupRowDir && p.TwinDirs[d.DirRel] {
		return true
	}
	if d.Kind == DedupRowDir && p.TwinDirs != nil {
		return !entry.Expanded && p.HintDirs[d.DirRel]
	}
	if p.ActiveGroup < 0 {
		return false
	}
	if d.Kind == DedupRowFile {
		return d.GroupIdx == p.ActiveGroup && !rowSelected
	}
	return d.Kind == DedupRowDir && !entry.Expanded && p.HintDirs[d.DirRel]
}

// dedupRowAbsPath returns the absolute path for one dedup row: file rows use their own
// AbsKey directly; dir rows join snap.EffectiveDisplayRoot() with DirRel, mirroring
// apphandler/dedup.Handler.selectedDirAbs's directory-path join.
func dedupRowAbsPath(snap comparepkg.DedupSnapshot, d *DedupRowData) string {
	if d.Kind == DedupRowFile {
		return d.AbsKey
	}
	root := strings.TrimSuffix(snap.EffectiveDisplayRoot().String(), "/")
	return root + "/" + d.DirRel
}

// drawDedupPathColumn paints the tree connector, expand/collapse gutter, fitted path text, the
// trailing pin/in-progress-job marks, and subtree-mark suffix for one row, moved out of
// drawDedupTreePane's per-row path column block. Pin/job marks are painted before the subtree
// icon, matching panellist's job/pin-before-subtree suffix ordering.
func drawDedupPathColumn(screen tcell.Screen, styles *theme.Theme, p dedupPaneParams, snap comparepkg.DedupSnapshot, d *DedupRowData, entry DedupRow, lineY, pathX, pathW int, lineStyle tcell.Style, cursorStyleKey string, chromeBlocked, hinted, groupAllMarked bool, matchRanges []search.Range, matchCursor bool) {
	connectorPrefix := dedupTreeConnectorPrefix(styles, entry)
	gutter, gutterStyle := treeRowGutter(styles, entry.Value.Kind == DedupRowDir, entry.HasChildren, entry.Expanded, lineStyle, cursorStyleKey, chromeBlocked)
	prefix := connectorPrefix
	if gutter != "" {
		prefix += gutter + " "
	}
	keptSubtree := d.Kind == DedupRowDir && p.Marks.kept(d.DirRel)
	subtreeMark := keptSubtree || (d.Kind == DedupRowDir && p.Marks.marked(d.DirRel))
	marks := dialog.RowMarks{}
	if p.RowMarks != nil {
		marks = p.RowMarks(dedupRowAbsPath(snap, d))
	}
	marksW := dlg.RowMarksWidth(marks)
	fitW := pathW - len([]rune(prefix))
	if subtreeMark {
		fitW -= 2 // room for subtree mark suffix, like panellist.SuffixDecorationLen
	}
	icons := dedupRowSuffixIcons(styles, p, d, hinted, groupAllMarked)
	fitW -= 2 * len(icons) // room for the suffix icons
	fitW -= marksW
	pathText := primitive.FitPathForWidth(d.Display, max(fitW, 4))
	_, rowBG, _ := tcellshim.StyleParts(lineStyle)
	connectorStyle := styles.PanelRowTreeConnector.Background(rowBG)
	// ponytail: highlight only when FitPathForWidth didn't truncate; map ranges through the ellipsis if long paths need it.
	var spans []primitive.Span
	if pathText == d.Display {
		matchStyle := styles.FuzzyHighlight
		if matchCursor {
			matchStyle = styles.FuzzyHighlightCursor
		}
		off := 0
		if gutter != "" {
			off = 1 // leading space before pathText
		}
		for _, r := range matchRanges {
			spans = append(spans, primitive.Span{Start: off + r.Start, End: off + r.End, Style: matchStyle.Background(rowBG)})
		}
	}
	x := pathX
	primitive.Text(screen, x, lineY, pathW, connectorPrefix, connectorStyle)
	x += len([]rune(connectorPrefix))
	if gutter != "" {
		primitive.Text(screen, x, lineY, pathW-(x-pathX), gutter, gutterStyle)
		x += len([]rune(gutter))
		primitive.StyledText(screen, x, lineY, pathW-(x-pathX), " "+pathText, lineStyle, spans)
		x++ // leading space before pathText
	} else {
		primitive.StyledText(screen, x, lineY, pathW-(x-pathX), pathText, lineStyle, spans)
	}
	cursorX := x + runewidth.StringWidth(pathText)
	if marksW > 0 && cursorX+marksW <= pathX+pathW {
		used := dlg.DrawRowMarksSuffix(screen, cursorX, lineY, marksW, marks, rowBG, styles)
		cursorX += used
	}
	if markX := cursorX + 1; subtreeMark && markX < pathX+pathW {
		var base tcell.Style
		icon := styles.IconFilelistSelectionSubtree()
		switch {
		case keptSubtree:
			base, icon = styles.PanelDedupRowMarkKeepSubtree, styles.IconDedupKeep()
		case p.Marks.danger(d.DirRel):
			base = styles.PanelDedupRowAllMarked
		case chromeBlocked:
			base = styles.PanelBlockedRowSelected
		default:
			base = styles.PanelRowMarkSelectionSubtree
		}
		primitive.Text(screen, markX, lineY, 1, string(icon), styles.RowIconStyle(cursorStyleKey, base, rowBG))
		cursorX = markX + 1
	}
	// Suffix icons take the cursor-row icon color on the cursor row, like the main file list.
	for _, ic := range icons {
		markX := cursorX + 1
		if markX >= pathX+pathW {
			break
		}
		primitive.Text(screen, markX, lineY, 1, string(ic.Icon), styles.RowIconStyle(cursorStyleKey, ic.Style, rowBG))
		cursorX = markX + 1
	}
}

// Legend texts for the cursor row's icons, shown on the focused pane's bottom border.
const (
	dedupLegendExact         = "exact duplicate folder"
	dedupLegendContent       = "renamed"
	dedupLegendHidden        = "has skipped items"
	dedupLegendRelatedWithin = "contains copies"
	dedupLegendKeptSubtree   = "contains kept files"
	dedupLegendMarkedSubtree = "contains marked files"
	dedupLegendJob           = "job in progress"
	dedupLegendPinned        = "pinned"
	dedupLegendRangeAnchor   = "range start"
	dedupLegendPotential     = "potential duplicate, only size and sample compared"
	dedupLegendRenamed       = "copies have different names"
	dedupLegendLastCopy      = "no copy left if deleted"
)

// dedupSuffixIcon is one trailing icon after the subtree mark. Legend is empty for icons the
// bottom-border legend does not explain (the related-copy +).
type dedupSuffixIcon struct {
	Icon   rune
	Style  tcell.Style
	Legend string
}

// dedupRowSuffixIcons is the single source for a row's duplicate-dir, skipped-items,
// potential-duplicate, renamed-copies, last-copy and (always last) related-copy icons, in paint order; drawDedupPathColumn paints it and dedupRowLegend explains it.
func dedupRowSuffixIcons(styles *theme.Theme, p dedupPaneParams, d *DedupRowData, hinted, groupAllMarked bool) []dedupSuffixIcon {
	var out []dedupSuffixIcon
	if d.DirDup != comparepkg.DirNone {
		ic := dedupSuffixIcon{Icon: styles.IconDedupFullDir(), Style: styles.PanelDedupFullDir, Legend: dedupLegendExact}
		if d.DirDup == comparepkg.DirContent {
			ic = dedupSuffixIcon{Icon: styles.IconFilelistRenamed(), Style: styles.PanelDedupFullDirContent, Legend: dedupLegendContent}
		}
		out = append(out, ic)
	}
	if d.DirDup != comparepkg.DirNone && d.DirHidden {
		out = append(out, dedupSuffixIcon{Icon: styles.IconDedupHidden(), Style: styles.PanelDedupFullDirHidden, Legend: dedupLegendHidden})
	}
	if d.Potential {
		out = append(out, dedupSuffixIcon{Icon: styles.IconDedupPotential(), Style: styles.PanelDedupPotential, Legend: dedupLegendPotential})
	}
	if d.Kind == DedupRowFile && d.Renamed {
		out = append(out, dedupSuffixIcon{Icon: styles.IconFilelistRenamed(), Style: styles.PanelDedupFullDirContent, Legend: dedupLegendRenamed})
	}
	if groupAllMarked {
		out = append(out, dedupSuffixIcon{Icon: styles.IconDedupLastCopy(), Style: styles.PanelDedupRowAllMarked, Legend: dedupLegendLastCopy})
	}
	if hinted {
		ic := dedupSuffixIcon{Icon: styles.IconDedupRelated(), Style: styles.PanelHint}
		if d.Kind == DedupRowDir && !p.TwinDirs[d.DirRel] {
			ic = dedupSuffixIcon{Icon: styles.IconDedupRelatedWithin(), Style: styles.PanelHint, Legend: dedupLegendRelatedWithin}
		}
		out = append(out, ic)
	}
	return out
}

// dedupRowLegend lists "<icon> <meaning>" for each explainable icon on the row, in paint order
// (job, pin, subtree mark, suffix icons), comma-separated.
func dedupRowLegend(styles *theme.Theme, p dedupPaneParams, snap comparepkg.DedupSnapshot, d *DedupRowData, hinted, groupAllMarked bool) string {
	var parts []string
	add := func(icon rune, text string) { parts = append(parts, string(icon)+" "+text) }
	if p.RowMarks != nil {
		m := p.RowMarks(dedupRowAbsPath(snap, d))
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
	if d.Kind == DedupRowDir {
		switch {
		case p.Marks.kept(d.DirRel):
			add(styles.IconDedupKeep(), dedupLegendKeptSubtree)
		case p.Marks.marked(d.DirRel):
			add(styles.IconFilelistSelectionSubtree(), dedupLegendMarkedSubtree)
		}
	}
	for _, ic := range dedupRowSuffixIcons(styles, p, d, hinted, groupAllMarked) {
		if ic.Legend != "" {
			add(ic.Icon, ic.Legend)
		}
	}
	return strings.Join(parts, ", ")
}

// drawDedupDetailColumns paints the Count and Size trailing columns for one row, moved out of
// drawDedupTreePane's detail-column paint block.
func drawDedupDetailColumns(screen tcell.Screen, cols dedupListColumns, d *DedupRowData, lineY int, lineStyle, detailStyle tcell.Style, innerRight int) {
	sizeText, countText := dedupRowDetailTexts(d)
	primitive.Text(screen, cols.countColX, lineY, cols.countColW, fmt.Sprintf("%*s", cols.countColW, countText), detailStyle)
	primitive.Text(screen, cols.countColX+cols.countColW, lineY, 1, "", lineStyle)
	primitive.Text(screen, cols.sizeColX, lineY, cols.sizeColW, fmt.Sprintf("%*s", cols.sizeColW, sizeText), detailStyle)
	primitive.Text(screen, innerRight, lineY, 1, "", lineStyle)
}

// dedupEndLabel is the top-right border indicator: current tree mode / sort
// order, plus the marked-files summary when any rows are marked. Mirrors the
// compare view's filter indicator (endLabel via FilterLabel). The sort toggle
// only applies to the groups tree, so dirs mode shows the view mode instead.
func dedupEndLabel(view DedupViewState) string {
	modeLabel := "Sort: Path"
	if view.SortByWasted {
		modeLabel = "Sort: Wasted"
	}
	if view.TreeDirs {
		modeLabel = "View: Dirs"
	}
	if view.NameFilterLabel != "" {
		modeLabel += " · " + view.NameFilterLabel
	}
	if ms := view.MarkedSummary(); ms != "" {
		return modeLabel + " · " + ms
	}
	return modeLabel
}

func dedupViewTitle(snap comparepkg.DedupSnapshot, outside bool, ignoredEmpty, recheckPct int) string {
	groups := "groups"
	if len(snap.Groups) == 1 {
		groups = "group"
	}
	name := "Duplicates"
	if outside {
		name = "Copies outside"
	}
	title := fmt.Sprintf(" %s (%d %s", name, len(snap.Groups), groups)
	if ignoredEmpty > 0 {
		title += fmt.Sprintf(" · %d empty hidden", ignoredEmpty)
	}
	if recheckPct >= 0 {
		title += fmt.Sprintf(" · %d%%", recheckPct)
	}
	return title + ") "
}

// treeDetailStyle is a tree view's Size/Count column style (Duplicates, Unique files): the file
// list's info columns on the cursor or hovered row (cursorRow set), lineStyle on an emphasized
// (marked / kept) row, dim otherwise.
func treeDetailStyle(styles *theme.Theme, lineStyle, dim tcell.Style, cursorRow theme.PanelListingCursorRow, emphasized bool) tcell.Style {
	switch {
	case cursorRow.IconKey != "":
		return styles.PanelListingInfoStyle(lineStyle, cursorRow.IconKey, cursorRow.Info)
	case emphasized:
		return lineStyle
	}
	return dim
}

// treeListRowStyle is the line style of one row of the Find unique files / Other copies lists and the
// cursor row behind it (zero off the cursor and hover rows). Cursor, hover and selection follow the
// main file list (panelRowStyle).
func treeListRowStyle(styles *theme.Theme, base tcell.Style, bg tcell.Color, selected, isCursor, hovered bool, opts theme.PanelListingCursorOpts) (tcell.Style, theme.PanelListingCursorRow) {
	lineStyle := base
	if selected {
		lineStyle = styles.PanelListingSelectedStyle(opts.ChromeBlocked).Background(bg)
	}
	var cursorRow theme.PanelListingCursorRow
	switch {
	case isCursor:
		opts.Selected = selected
		cursorRow = styles.PanelListingCursor(base, base, opts)
		lineStyle = cursorRow.Line
	case hovered:
		cursorRow = styles.PanelListingHover(base, lineStyle, selected)
		lineStyle = cursorRow.Line
	}
	return lineStyle, cursorRow
}

// treeRowGutter is the expander of one tree row of the aux tree views (Dedup, Unique files).
// cursorStyleKey is the cursor row's icon key ("" off the cursor row), as in the main file list.
func treeRowGutter(styles *theme.Theme, isDir, hasChildren, expanded bool, lineStyle tcell.Style, cursorStyleKey string, chromeBlocked bool) (string, tcell.Style) {
	if hasChildren {
		if isDir {
			// Dedup tree rows use jobs.row as line text; folder icons use directory blue
			// (panel.row.directory), never jobs.row grey or open-folder cyan; the cursor row takes
			// the file list's cursor icon color. dedup always wants the *closed*-kind foreground even when expanded, so it can't
			// reuse panellist.TreeExpanderIcon's FG (which switches to open-folder color); it
			// only reuses the icon text.
			kind := theme.FolderIconDefault
			if expanded {
				kind = theme.FolderIconOpen
			}
			gutter := styles.FolderIcon(kind)
			iconRowStyle := styles.PanelListingEntryStyle(localfs.EntryDirectory, chromeBlocked)
			iconFG := styles.FolderIconForeground(theme.FolderIconDefault, cursorStyleKey, iconRowStyle)
			return gutter, lineStyle.Foreground(iconFG)
		}
		gutter := string(styles.IconTreeExpand())
		if expanded {
			gutter = string(styles.IconTreeCollapse())
		}
		return gutter, lineStyle
	}
	return "", lineStyle
}

func dedupTreeConnectorPrefix(styles *theme.Theme, entry DedupRow) string {
	return dedupConnectorPrefix(styles, entry.Depth, entry.LastChild, entry.AncestorHasNext)
}

func dedupConnectorPrefix(styles *theme.Theme, depth int, lastChild bool, ancestorHasNext []bool) string {
	return panellist.TreeConnectorPrefix(depth, lastChild, ancestorHasNext, styles)
}

func dedupTreePrefix(styles *theme.Theme, row DedupRow) string {
	gutter, _ := treeRowGutter(styles, row.Value.Kind == DedupRowDir, row.HasChildren, row.Expanded, tcell.StyleDefault, "", true)
	connector := dedupTreeConnectorPrefix(styles, row)
	if gutter == "" {
		return connector
	}
	return connector + gutter + " "
}
