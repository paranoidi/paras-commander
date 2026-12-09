package geom

import "github.com/paranoidi/paras-commander/internal/config"

// Rect describes a terminal region.
type Rect struct {
	X      int
	Y      int
	Width  int
	Height int
}

// Contains reports whether the cell (x, y) lies inside r.
func (r Rect) Contains(x, y int) bool {
	return x >= r.X && x < r.X+r.Width && y >= r.Y && y < r.Y+r.Height
}

// SplitOrientation selects how the twin browser panes are arranged.
type SplitOrientation int

const (
	// SplitHorizontal is the default: primary left, secondary right.
	SplitHorizontal SplitOrientation = iota
	// SplitVertical stacks primary above secondary (horizontal divider between panes).
	SplitVertical
)

// Layout is the full Phase 1 screen geometry.
type Layout struct {
	Width  int
	Height int
	Menu   Rect
	// StatusCmd is the top-left status_command text area (row 0, before Menu). Zero Rect
	// means the feature is off or ShowMenuBar is false; Menu.X/Width are shrunk accordingly.
	StatusCmd Rect
	Primary   Rect
	Secondary Rect
	Footer    Rect
	// PrimaryTabs / SecondaryTabs are the tab-bar rows of the browser panes (one row, the pane's
	// width, directly above its frame). A zero Rect means the pane has no tab row; Primary and
	// Secondary already exclude it.
	PrimaryTabs   Rect
	SecondaryTabs Rect
	// Terminal is the embedded terminal panel strip, directly above Footer. Height is the
	// content row count. Zero Rect means the panel is omitted (not requested, or the
	// terminal was too small to fit alongside the minimum panel area).
	Terminal Rect
	TooSmall bool
}

const (
	// MinFileListContentRows is the default minimum file-list content rows when splitting with a selected strip.
	MinFileListContentRows = 3
	// filePanelListChromeRows is non-list lines in drawPanel (title + column header + bottom frame).
	filePanelListChromeRows = 3
	// filePanelListHeaderRows is the title + column header lines above the first entry row.
	filePanelListHeaderRows = 2
	// selectedStripChromeRows is non-list lines in drawSelectedStrip (title + bottom frame; no column header).
	selectedStripChromeRows = 2
)

const (
	minWidth         = 40
	minHeight        = 8
	minStackedHeight = 16 // menu + footer + two usable pane frames when stacked
	// minTerminalPanelRows is the smallest usable terminal panel content-row count.
	// Requests below this are clamped up; if there isn't room even for this minimum
	// alongside the panel area's own minimum, the terminal panel is omitted.
	minTerminalPanelRows = 3
)

// PanelPaneSplit controls the twin-pane split along the layout axis (width when side-by-side, height when stacked).
// ActivePanel uses the same values as ui.PrimaryPanel (0) and ui.SecondaryPanel (1).
// When Zoom is false, ActivePercent and InactivePercent are ignored (even 50/50 split).
// When Zoom is true, the active pane receives ActivePercent of the axis total and
// the inactive pane receives InactivePercent; both must be positive and sum to 100
// or the layout falls back to an even split.
type PanelPaneSplit struct {
	Zoom              bool
	ActivePanel       int
	ActivePercent     int
	InactivePercent   int
	HideInactivePanel bool
	// SwapPanes draws Secondary in the first visual slot (left/top) and Primary in the second
	// (right/bottom). Identity shares from mainPanelAxisSplit are unchanged.
	SwapPanes bool
}

// PanelWidthSplit is a legacy alias for PanelPaneSplit (split applies to width in side-by-side layout).
type PanelWidthSplit = PanelPaneSplit

// LayoutInput groups terminal size, chrome flags, and split options for CalculateLayout.
type LayoutInput struct {
	Width       int
	Height      int
	ShowMenuBar bool
	Split       PanelPaneSplit
	Orientation SplitOrientation
	// TerminalRows requests an embedded terminal panel with this many content rows
	// (excluding the separator row). Zero omits the panel entirely. See CalculateLayoutWithOrientation
	// for clamping/shrink-to-fit/omission behavior when the terminal panel would starve the panel area.
	TerminalRows int
	// StatusCmdWidth reserves this many columns at the top-left (row 0) for status_command
	// text, shrinking Menu from the left. Zero reserves nothing. Caller clamps this to the
	// configured max width; CalculateLayoutWithOrientation only clamps it to the terminal width.
	StatusCmdWidth int
	// PrimaryTabs / SecondaryTabs ask for a tab-bar row for that pane. Side by side, a request
	// from either visible pane puts a row above both visible panes so their frames stay aligned;
	// stacked, each pane takes its own row. A pane with no area (hidden) never gets a row.
	PrimaryTabs   bool
	SecondaryTabs bool
}

func mainPanelAxisSplit(total int, split PanelPaneSplit) (primaryShare, secondaryShare int) {
	if split.HideInactivePanel {
		if split.ActivePanel == 0 {
			return total, 0
		}
		return 0, total
	}
	primaryShare = total / 2
	secondaryShare = total - primaryShare
	if !split.Zoom {
		return primaryShare, secondaryShare
	}
	ap, ip := split.ActivePercent, split.InactivePercent
	if ap <= 0 || ip <= 0 || ap+ip != 100 {
		return primaryShare, secondaryShare
	}
	primaryPct := ap
	if split.ActivePanel != 0 {
		primaryPct = ip
	}
	primaryShare = (total * primaryPct) / 100
	secondaryShare = total - primaryShare
	const minSplitAxisCells = 10 // cells; if zoomed split is too small, fall back to 50/50
	if primaryShare < minSplitAxisCells || secondaryShare < minSplitAxisCells {
		return total / 2, total - total/2
	}
	return primaryShare, secondaryShare
}

// mainPanelColumnWidths splits total width between primary and secondary columns.
func mainPanelColumnWidths(total int, split PanelPaneSplit) (primaryW, secondaryW int) {
	return mainPanelAxisSplit(total, split)
}

// InactivePaneWidth is the width split gives the inactive panel of a side-by-side layout total
// cells wide, whether or not split hides it.
func InactivePaneWidth(total int, split PanelPaneSplit) int {
	split.HideInactivePanel = false
	primaryW, secondaryW := mainPanelColumnWidths(total, split)
	if split.ActivePanel == 0 {
		return secondaryW
	}
	return primaryW
}

// mainPanelRowHeights splits total height between primary and secondary rows.
func mainPanelRowHeights(total int, split PanelPaneSplit) (primaryH, secondaryH int) {
	return mainPanelAxisSplit(total, split)
}

// MergePaneRects returns one rectangle spanning both browser panes.
// Slot order does not matter (Primary may sit left/top or right/bottom).
func MergePaneRects(primary, secondary Rect, orientation SplitOrientation) Rect {
	x := min(primary.X, secondary.X)
	y := min(primary.Y, secondary.Y)
	if orientation == SplitVertical {
		return Rect{
			X:      x,
			Y:      y,
			Width:  max(primary.Width, secondary.Width),
			Height: primary.Height + secondary.Height,
		}
	}
	return Rect{
		X:      x,
		Y:      y,
		Width:  primary.Width + secondary.Width,
		Height: max(primary.Height, secondary.Height),
	}
}

// CalculateLayout returns deterministic regions for the current terminal size (side-by-side).
func CalculateLayout(width, height int, showMenuBar bool, split PanelPaneSplit) Layout {
	return CalculateLayoutWithOrientation(LayoutInput{
		Width:       width,
		Height:      height,
		ShowMenuBar: showMenuBar,
		Split:       split,
		Orientation: SplitHorizontal,
	})
}

// CalculateLayoutWithOrientation is the orientation-aware layout entry point.
func CalculateLayoutWithOrientation(in LayoutInput) Layout {
	return withTabRows(calculatePanes(in), in)
}

// calculatePanes is the layout before the tab-bar rows are taken off the panes.
func calculatePanes(in LayoutInput) Layout {
	width, height, showMenuBar, split, orientation := in.Width, in.Height, in.ShowMenuBar, in.Split, in.Orientation
	layout := Layout{Width: width, Height: height}
	minH := minHeight
	if orientation == SplitVertical {
		minH = minStackedHeight
	}
	if width < minWidth || height < minH {
		layout.TooSmall = true
		return layout
	}

	menuY := 0
	panelAreaH := height - 1
	if showMenuBar {
		menuY = 1
		panelAreaH = height - 2
		statusW := 0
		if in.StatusCmdWidth > 0 {
			statusW = min(in.StatusCmdWidth, width)
			layout.StatusCmd = Rect{X: 0, Y: 0, Width: statusW, Height: 1}
		}
		layout.Menu = Rect{X: statusW, Y: 0, Width: width - statusW, Height: 1}
	} else {
		layout.Menu = Rect{}
	}
	layout.Footer = Rect{X: 0, Y: height - 1, Width: width, Height: 1}

	if in.TerminalRows > 0 {
		// chromeRows mirrors how panelAreaH was derived above (footer, plus menu when shown),
		// so panelAreaMin is the panel area guaranteed by the TooSmall floor (minH) for this
		// same showMenuBar setting.
		chromeRows := 1
		if showMenuBar {
			chromeRows = 2
		}
		panelAreaMin := minH - chromeRows
		terminalRows := in.TerminalRows
		if terminalRows < minTerminalPanelRows {
			terminalRows = minTerminalPanelRows
		}
		if panelAreaH-terminalRows < panelAreaMin {
			terminalRows = panelAreaH - panelAreaMin
			if terminalRows < minTerminalPanelRows {
				terminalRows = 0
			}
		}
		if terminalRows > 0 {
			layout.Terminal = Rect{X: 0, Y: height - 1 - terminalRows, Width: width, Height: terminalRows}
			panelAreaH -= terminalRows
		}
	}

	if orientation == SplitVertical {
		primaryH, secondaryH := mainPanelRowHeights(panelAreaH, split)
		if split.SwapPanes {
			layout.Secondary = Rect{X: 0, Y: menuY, Width: width, Height: secondaryH}
			layout.Primary = Rect{X: 0, Y: menuY + secondaryH, Width: width, Height: primaryH}
			return layout
		}
		layout.Primary = Rect{X: 0, Y: menuY, Width: width, Height: primaryH}
		layout.Secondary = Rect{X: 0, Y: menuY + primaryH, Width: width, Height: secondaryH}
		return layout
	}

	primaryW, secondaryW := mainPanelColumnWidths(width, split)
	if split.SwapPanes {
		layout.Secondary = Rect{X: 0, Y: menuY, Width: secondaryW, Height: panelAreaH}
		layout.Primary = Rect{X: secondaryW, Y: menuY, Width: primaryW, Height: panelAreaH}
		return layout
	}
	layout.Primary = Rect{X: 0, Y: menuY, Width: primaryW, Height: panelAreaH}
	layout.Secondary = Rect{X: primaryW, Y: menuY, Width: secondaryW, Height: panelAreaH}
	return layout
}

// withTabRows takes the tab-bar rows off the top of the panes (see LayoutInput.PrimaryTabs). It
// runs after the split, so zoom and hide-inactive shares are unaffected.
func withTabRows(l Layout, in LayoutInput) Layout {
	primary, secondary := in.PrimaryTabs, in.SecondaryTabs
	if in.Orientation != SplitVertical {
		visible := func(r Rect, want bool) bool { return want && r.Width > 0 && r.Height > 0 }
		anyRow := visible(l.Primary, primary) || visible(l.Secondary, secondary)
		primary, secondary = anyRow, anyRow
	}
	l.PrimaryTabs, l.Primary = takeTabRow(l.Primary, primary)
	l.SecondaryTabs, l.Secondary = takeTabRow(l.Secondary, secondary)
	return l
}

// takeTabRow splits a one-row tab bar off the top of pane when want is set and pane has area.
func takeTabRow(pane Rect, want bool) (tabs, rest Rect) {
	if !want || pane.Width <= 0 || pane.Height <= 0 {
		return Rect{}, pane
	}
	return Rect{X: pane.X, Y: pane.Y, Width: pane.Width, Height: 1},
		Rect{X: pane.X, Y: pane.Y + 1, Width: pane.Width, Height: pane.Height - 1}
}

// PanelListTop returns the screen row of the first entry row inside a file panel frame.
func PanelListTop(rect Rect) int {
	return rect.Y + filePanelListHeaderRows
}

// PanelListRows returns the number of entry rows inside a file panel frame.
func PanelListRows(rect Rect) int {
	if rect.Height < 4 || rect.Width < 8 {
		return 0
	}
	return rect.Height - filePanelListChromeRows
}

// SelectedStripListRows returns list rows inside the selected strip (no Path header row).
func SelectedStripListRows(rect Rect) int {
	if rect.Height < 3 || rect.Width < 8 {
		return 0
	}
	return rect.Height - selectedStripChromeRows
}

// EffectiveSelectedPanelMaxRows returns the configured cap, or the built-in default when n <= 0.
func EffectiveSelectedPanelMaxRows(n int) int {
	if n <= 0 {
		return config.DefaultSelectedPanelMaxRows
	}
	return n
}

const (
	defaultSelectedPanelActivePercent = 50
	selectedPanelActivePercentMin     = 10
	selectedPanelActivePercentMax     = 90
	// minStackedStripFrameW / minStackedFileFrameW gate horizontal strip splits in stacked layout.
	minStackedStripFrameW = 8
	minStackedFileFrameW  = 12
)

// EffectiveSelectedPanelActivePercent returns percent clamped to 10–90, or the default when out of range.
func EffectiveSelectedPanelActivePercent(n int) int {
	if n < selectedPanelActivePercentMin || n > selectedPanelActivePercentMax {
		return defaultSelectedPanelActivePercent
	}
	return n
}

// SelectedStripSplitParams controls how a browser column shares space with the selected strip.
type SelectedStripSplitParams struct {
	StripItemCount     int
	MaxRows            int // unfocused side-by-side cap (0 → default 5)
	ActivePercent      int // focused side-by-side height / stacked width share
	StripFocused       bool
	Orientation        SplitOrientation
	MinFileContentRows int
}

// SplitPanelForSelected divides a browser column into a file list and selected strip.
// Side-by-side: strip under the file list (grows toward ActivePercent of column height when focused).
// Stacked: strip to the right of the file list at ActivePercent of column width, full column height.
// strip.Height == 0 means the strip is omitted.
func SplitPanelForSelected(column Rect, p SelectedStripSplitParams) (file Rect, strip Rect) {
	minFile := p.MinFileContentRows
	if minFile <= 0 {
		minFile = MinFileListContentRows
	}
	if p.Orientation == SplitVertical {
		return splitPanelColumnHorizontal(column, p.StripItemCount, p.ActivePercent, minFile)
	}
	maxRows := p.MaxRows
	if p.StripFocused {
		maxRows = sideBySideFocusedStripContentRows(column.Height, p.ActivePercent, maxRows)
	}
	return SplitPanelColumn(column, p.StripItemCount, maxRows, minFile)
}

// SplitLowerPercent splits height h into an upper and a lower part, the lower taking pct percent
// rounded up. The one rounding rule for stacked splits, so twin columns line up row for row.
func SplitLowerPercent(h, pct int) (upper, lower int) {
	upper = h * (100 - pct) / 100
	return upper, h - upper
}

// sideBySideFocusedStripContentRows raises the strip content-row cap toward percent of column height
// (the strip frame is the lower share of SplitLowerPercent).
func sideBySideFocusedStripContentRows(columnHeight, activePercent, maxRows int) int {
	_, frame := SplitLowerPercent(columnHeight, EffectiveSelectedPanelActivePercent(activePercent))
	capRows := frame - selectedStripChromeRows
	if capRows < 1 {
		capRows = 1
	}
	base := EffectiveSelectedPanelMaxRows(maxRows)
	if capRows < base {
		return base
	}
	return capRows
}

// splitPanelColumnHorizontal places the selected strip to the right of the file list (stacked twin panes).
func splitPanelColumnHorizontal(column Rect, stripItemCount, activePercent, minFileContentRows int) (file Rect, strip Rect) {
	minFileFrameH := minFileContentRows + filePanelListChromeRows
	minStripFrameH := selectedStripChromeRows + 1
	if stripItemCount <= 0 ||
		column.Height < minFileFrameH ||
		column.Height < minStripFrameH ||
		column.Width < minStackedFileFrameW+minStackedStripFrameW {
		return column, Rect{X: column.X, Y: column.Y + column.Height, Width: column.Width, Height: 0}
	}
	pct := EffectiveSelectedPanelActivePercent(activePercent)
	stripW := column.Width * pct / 100
	if stripW < minStackedStripFrameW {
		stripW = minStackedStripFrameW
	}
	fileW := column.Width - stripW
	if fileW < minStackedFileFrameW {
		stripW = column.Width - minStackedFileFrameW
		fileW = minStackedFileFrameW
	}
	if stripW < minStackedStripFrameW || fileW < minStackedFileFrameW {
		return column, Rect{X: column.X, Y: column.Y + column.Height, Width: column.Width, Height: 0}
	}
	file = Rect{X: column.X, Y: column.Y, Width: fileW, Height: column.Height}
	strip = Rect{X: column.X + fileW, Y: column.Y, Width: stripW, Height: column.Height}
	return file, strip
}

// SplitPanelColumn divides a column into a top file panel and bottom selected strip.
// stripItemCount is the number of selected paths to show in the strip (0 hides the strip).
// maxStripContentRows caps visible strip rows; extra items scroll within the strip.
// minFileContentRows is the minimum file list content rows when the strip is visible.
// stripRect.Height == 0 means the strip is omitted (caller should not draw it).
func SplitPanelColumn(column Rect, stripItemCount int, maxStripContentRows int, minFileContentRows int) (file Rect, strip Rect) {
	minFileFrameH := minFileContentRows + filePanelListChromeRows
	minStripFrameH := selectedStripChromeRows + 1 // at least one list row
	if stripItemCount <= 0 || column.Height < minFileFrameH+minStripFrameH {
		return column, Rect{X: column.X, Y: column.Y + column.Height, Width: column.Width, Height: 0}
	}
	capRows := EffectiveSelectedPanelMaxRows(maxStripContentRows)
	visibleStrip := stripItemCount
	if visibleStrip > capRows {
		visibleStrip = capRows
	}
	stripFrameH := visibleStrip + selectedStripChromeRows
	fileFrameH := column.Height - stripFrameH

	if fileFrameH < minFileFrameH {
		stripFrameH = column.Height - minFileFrameH
		if stripFrameH < selectedStripChromeRows+1 {
			stripFrameH = selectedStripChromeRows + 1
			fileFrameH = column.Height - stripFrameH
		}
	}

	if stripFrameH < selectedStripChromeRows+1 || fileFrameH < 4 {
		return column, Rect{X: column.X, Y: column.Y + column.Height, Width: column.Width, Height: 0}
	}

	file = Rect{X: column.X, Y: column.Y, Width: column.Width, Height: fileFrameH}
	strip = Rect{X: column.X, Y: column.Y + fileFrameH, Width: column.Width, Height: stripFrameH}
	return file, strip
}

const jobsSubpanelMinFrameH = 4 // Operations panel: title row + bottom border + at least two content rows

// jobsDetailChromeRows is non-content rows in drawJobsDetailPanel (inner area is Height - 2).
const jobsDetailChromeRows = 2

// jobsOpsBottomMinBandH is the minimum height of the Queue/Details band above Operations in the
// bottom layout, so the band does not shrink to a short job's Details.
const jobsOpsBottomMinBandH = 15

// jobsConflictPanelMinFrameH is the minimum frame height for the file-exists conflict panel above Details.
const jobsConflictPanelMinFrameH = 17

// SplitJobsSecondaryPanels splits the right column into optional conflict (top), detail, then
// operations. When showConflict is false, conflict has zero height and the rest use the full column.
func SplitJobsSecondaryPanels(column Rect, showConflict bool, detailLineCount int) (conflict, detail, operations Rect) {
	if !showConflict {
		d, ops := SplitJobsSecondaryColumn(column, detailLineCount)
		return Rect{X: column.X, Y: column.Y, Width: column.Width, Height: 0}, d, ops
	}
	cH := jobsConflictPanelMinFrameH
	if cH >= column.Height {
		cH = max(3, column.Height-1)
	}
	sub := Rect{
		X:      column.X,
		Y:      column.Y + cH,
		Width:  column.Width,
		Height: column.Height - cH,
	}
	d, ops := SplitJobsSecondaryColumn(sub, detailLineCount)
	conflict = Rect{X: column.X, Y: column.Y, Width: column.Width, Height: cH}
	return conflict, d, ops
}

// BoundingRect is the smallest rect containing a and b.
func BoundingRect(a, b Rect) Rect {
	x, y := min(a.X, b.X), min(a.Y, b.Y)
	return Rect{X: x, Y: y, Width: max(a.X+a.Width, b.X+b.Width) - x, Height: max(a.Y+a.Height, b.Y+b.Height) - y}
}

// JobsViewRects are the jobs view pane frames. A zero-height Conflict, Messages, Output or
// Operations is not drawn.
type JobsViewRects struct {
	List, Conflict, Detail, Messages, Output, Operations Rect
}

// carveJobsOutput gives the top half of r.Operations to r.Output when both frames then keep at
// least jobsSubpanelMinFrameH rows; otherwise Output stays empty and Operations unchanged.
func carveJobsOutput(r JobsViewRects) JobsViewRects {
	ops := r.Operations
	h := ops.Height / 2
	if h < jobsSubpanelMinFrameH || ops.Height-h < jobsSubpanelMinFrameH {
		return r
	}
	r.Output = Rect{X: ops.X, Y: ops.Y, Width: ops.Width, Height: h}
	r.Operations = Rect{X: ops.X, Y: ops.Y + h, Width: ops.Width, Height: ops.Height - h}
	return r
}

// jobsMessagesMaxFrameH caps the Messages frame so Operations keeps its space; the pane scrolls.
const jobsMessagesMaxFrameH = 8

// jobsMessagesFrameH is the Messages frame height for messageCount lines (0 when none).
func jobsMessagesFrameH(messageCount int) int {
	if messageCount <= 0 {
		return 0
	}
	return min(messageCount+jobsDetailChromeRows, jobsMessagesMaxFrameH)
}

// SplitJobsView lays out the jobs view over the primary and secondary columns. With opsBottom
// false the Queue fills primary and secondary splits as SplitJobsSecondaryPanels. With opsBottom
// true Operations spans the full width under a band holding the Queue (primary's width when the
// columns are side by side, else half) and the optional conflict panel above Details; the band
// is as tall as conflict plus Details need (at least jobsOpsBottomMinBandH) and Operations takes the rest (at least its minimum
// frame). When the band cannot fit, the side layout is used. A positive messageCount adds a
// Messages frame under Details (at most jobsMessagesMaxFrameH rows, in the band's right column
// in the bottom layout); in the side layout it is dropped when Operations could not keep its
// minimum frame. With showOutput the top half of the Operations frame (after Messages) becomes
// the Output frame in either layout, provided both halves keep at least jobsSubpanelMinFrameH
// rows; otherwise Output has no height.
func SplitJobsView(primary, secondary Rect, opsBottom, showConflict bool, detailLineCount, messageCount int, showOutput bool) JobsViewRects {
	r := splitJobsViewFrames(primary, secondary, opsBottom, showConflict, detailLineCount, messageCount)
	if showOutput {
		r = carveJobsOutput(r)
	}
	return r
}

func splitJobsViewFrames(primary, secondary Rect, opsBottom, showConflict bool, detailLineCount, messageCount int) JobsViewRects {
	if opsBottom {
		if r, ok := splitJobsViewOpsBottom(primary, secondary, showConflict, detailLineCount, messageCount); ok {
			return r
		}
	}
	conflict, detail, ops := SplitJobsSecondaryPanels(secondary, showConflict, detailLineCount)
	r := JobsViewRects{List: primary, Conflict: conflict, Detail: detail, Operations: ops}
	if h := jobsMessagesFrameH(messageCount); h > 0 && ops.Height-h >= jobsSubpanelMinFrameH {
		r.Messages = Rect{X: ops.X, Y: ops.Y, Width: ops.Width, Height: h}
		r.Operations = Rect{X: ops.X, Y: ops.Y + h, Width: ops.Width, Height: ops.Height - h}
	}
	return r
}

func splitJobsViewOpsBottom(primary, secondary Rect, showConflict bool, detailLineCount, messageCount int) (JobsViewRects, bool) {
	area := BoundingRect(primary, secondary)
	conflictH := 0
	if showConflict {
		conflictH = jobsConflictPanelMinFrameH
	}
	detailH := max(detailLineCount+jobsDetailChromeRows, 3)
	msgH := jobsMessagesFrameH(messageCount)
	bandH := min(max(conflictH+detailH+msgH, jobsOpsBottomMinBandH), area.Height-jobsSubpanelMinFrameH)
	if bandH < conflictH+3 {
		return JobsViewRects{}, false
	}
	if bandH-conflictH-msgH < 3 { // too short for Details beside Messages
		msgH = 0
	}
	listW := area.Width / 2
	if primary.Y == secondary.Y && primary.Width > 0 && primary.Width < area.Width {
		listW = primary.Width
	}
	if listW < 1 || area.Width-listW < 1 {
		return JobsViewRects{}, false
	}
	rightX := area.X + listW
	rightW := area.Width - listW
	return JobsViewRects{
		List:       Rect{X: area.X, Y: area.Y, Width: listW, Height: bandH},
		Conflict:   Rect{X: rightX, Y: area.Y, Width: rightW, Height: conflictH},
		Detail:     Rect{X: rightX, Y: area.Y + conflictH, Width: rightW, Height: bandH - conflictH - msgH},
		Messages:   Rect{X: rightX, Y: area.Y + bandH - msgH, Width: rightW, Height: msgH},
		Operations: Rect{X: area.X, Y: area.Y + bandH, Width: area.Width, Height: area.Height - bandH},
	}, true
}

// SplitJobsSecondaryColumn divides the jobs screen right column into a top Details panel and a lower
// Operations area. The Details frame height is the minimum needed for
// detailLineCount text rows (plus panel chrome), so the lower area receives all remaining vertical space. When
// the column is too short for two usable panels, the lower height is zero and the caller should draw only the
// detail panel in the full column.
func SplitJobsSecondaryColumn(column Rect, detailLineCount int) (detail Rect, activity Rect) {
	activityMin := jobsSubpanelMinFrameH
	minDetailFrame := max(detailLineCount+jobsDetailChromeRows, 3)
	if column.Height < activityMin+3 {
		return column, Rect{X: column.X, Y: column.Y + column.Height, Width: column.Width, Height: 0}
	}
	if minDetailFrame+activityMin <= column.Height {
		detailH := minDetailFrame
		activityH := column.Height - detailH
		detail = Rect{X: column.X, Y: column.Y, Width: column.Width, Height: detailH}
		activity = Rect{X: column.X, Y: column.Y + detailH, Width: column.Width, Height: activityH}
		return detail, activity
	}
	detailH := column.Height - activityMin
	if detailH < 3 {
		return column, Rect{X: column.X, Y: column.Y + column.Height, Width: column.Width, Height: 0}
	}
	detail = Rect{X: column.X, Y: column.Y, Width: column.Width, Height: detailH}
	activity = Rect{X: column.X, Y: column.Y + detailH, Width: column.Width, Height: activityMin}
	return detail, activity
}

// SplitJobsSecondaryColumnFlexTop divides a column into a top panel that receives all remaining
// vertical space and a bottom panel sized to bottomLineCount text rows (plus panel chrome).
// When the column is too short for two usable panels, the bottom panel is omitted.
func SplitJobsSecondaryColumnFlexTop(column Rect, bottomLineCount int) (top Rect, bottom Rect) {
	compactMin := jobsSubpanelMinFrameH
	minBottomFrame := max(bottomLineCount+jobsDetailChromeRows, 3)
	if column.Height < compactMin+3 {
		return column, Rect{X: column.X, Y: column.Y + column.Height, Width: column.Width, Height: 0}
	}
	if minBottomFrame+compactMin <= column.Height {
		bottomH := minBottomFrame
		topH := column.Height - bottomH
		top = Rect{X: column.X, Y: column.Y, Width: column.Width, Height: topH}
		bottom = Rect{X: column.X, Y: column.Y + topH, Width: column.Width, Height: bottomH}
		return top, bottom
	}
	bottomH := compactMin
	topH := column.Height - bottomH
	if topH < 3 {
		return column, Rect{X: column.X, Y: column.Y + column.Height, Width: column.Width, Height: 0}
	}
	top = Rect{X: column.X, Y: column.Y, Width: column.Width, Height: topH}
	bottom = Rect{X: column.X, Y: column.Y + topH, Width: column.Width, Height: bottomH}
	return top, bottom
}

// JobsPanelContentRows returns scrollable text lines inside a jobs detail/errors/succeeded frame (inner height).
func JobsPanelContentRows(rect Rect) int {
	h := rect.Height - 2
	if h < 0 {
		return 0
	}
	return h
}
