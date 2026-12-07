package ui

import (
	"fmt"
	"sort"
	"unicode/utf8"

	"github.com/gdamore/tcell/v2"
	"github.com/paranoidi/paras-commander/internal/panel"
	"github.com/paranoidi/paras-commander/internal/primitive"
	"github.com/paranoidi/paras-commander/internal/theme"
)

// PanelBottomIndicatorID identifies a bottom-border status segment on file panels.
type PanelBottomIndicatorID string

const (
	PanelBottomIndicatorSelected       PanelBottomIndicatorID = "selected"
	PanelBottomIndicatorDotfilesHidden PanelBottomIndicatorID = "dotfiles_hidden"
	PanelBottomIndicatorGitignore      PanelBottomIndicatorID = "gitignore"
	PanelBottomIndicatorStash          PanelBottomIndicatorID = "stash"
	PanelBottomIndicatorJobWrite       PanelBottomIndicatorID = "job_write"
	PanelBottomIndicatorEntryFilter    PanelBottomIndicatorID = "entry_filter"
	PanelBottomIndicatorSync           PanelBottomIndicatorID = "sync"
	PanelBottomIndicatorQuickView      PanelBottomIndicatorID = "quick_view"
	PanelBottomIndicatorOtherPanel     PanelBottomIndicatorID = "other_panel"
	PanelBottomIndicatorFindParked     PanelBottomIndicatorID = "find_parked"
	// PanelBottomIndicatorEntryCount is the padded file/folder count (" 12 X 5 Y ").
	PanelBottomIndicatorEntryCount PanelBottomIndicatorID = "entry_count"
)

// PanelBottomEdge names which horizontal edge of the panel bottom row an indicator uses.
type PanelBottomEdge int

const (
	// PanelBottomEdgeStart is the panel-relative start corner (physical left on PrimaryPanel,
	// physical right on SecondaryPanel). Used for cross-directory Selected.
	PanelBottomEdgeStart PanelBottomEdge = iota
	// PanelBottomEdgePhysicalLeft chains segments from the physical left interior column
	// (dotfiles-hidden icon, Gitignore, stash, and trailing frame dashes on both panels).
	PanelBottomEdgePhysicalLeft
	// PanelBottomEdgePhysicalRight chains segments from the physical right interior column
	// on the bottom row of both panels (job_write). Unlike End, this is never the inner-left
	// edge of Secondary and never moves to the top row in a vertical split.
	PanelBottomEdgePhysicalRight
	// PanelBottomEdgeEnd is the panel-relative end corner (sync, quick view, hidden other path).
	PanelBottomEdgeEnd
	// PanelBottomEdgeRightInner is the innermost cluster of the physical-right side: left of
	// Primary's End / Secondary's Selected hint, which both sit left of PhysicalRight.
	PanelBottomEdgeRightInner
)

// PanelBottomIndicatorContext carries panel chrome inputs for visibility and styling.
type PanelBottomIndicatorContext struct {
	PanelID                int
	State                  panel.State
	SelectedBottomHint     bool
	SyncDriverPanelID      int
	QuickViewDriverPanelID int
	HideInactivePanel      bool
	ActivePanel            int
	OtherPanelPath         string
	UserHomeDir            string
	EndEdgePathMaxRunes    int
	FileListActive         bool
	ShowIcons              bool
	ChromeBlocked          bool
	BorderStyle            tcell.Style
	Styles                 *theme.Theme
	// SelectionSizeLabel is the padded bottom-row text (leading/trailing space included).
	SelectionSizeLabel string
	// SelectionSizeWidth is the rune width of SelectionSizeLabel (0 when unset).
	SelectionSizeWidth int
	// SelectionSizeCenterStart/End are inclusive screen columns for the centered label.
	SelectionSizeCenterStart int
	SelectionSizeCenterEnd   int
	SplitOrientation         SplitOrientation
	// JobWriteMark / JobWriteStatus report whether this panel's current directory is
	// inside a non-finished job's write (destination) tree; see PanelInsideJobWriteTree.
	JobWriteMark   bool
	JobWriteStatus string
	// FindParked shows the parked-find icon (Model.FindParkedOn).
	FindParked bool
	// EntryCounts shows the file/folder count segment (ui.panel_entry_counts).
	EntryCounts bool
	// Layout is the placement finalizeBottomCtx computed; the drawers and the cursor-name span
	// read it instead of recomputing.
	Layout panelBottomLayout
}

type panelBottomIndicatorSpec struct {
	ID   PanelBottomIndicatorID
	Edge PanelBottomEdge
	// Order positions the segment within its edge (higher is further from the edge's anchor).
	Order int
	// Drop is the row-wide drop priority when space runs short: the highest Drop goes first.
	Drop int
}

// panelBottomIndicatorRegistry is the single source of truth for segment order, edge and drop
// priority.
var panelBottomIndicatorRegistry = []panelBottomIndicatorSpec{
	{ID: PanelBottomIndicatorSelected, Edge: PanelBottomEdgeStart, Order: 0, Drop: 2},
	{ID: PanelBottomIndicatorDotfilesHidden, Edge: PanelBottomEdgePhysicalLeft, Order: 0, Drop: 5},
	{ID: PanelBottomIndicatorGitignore, Edge: PanelBottomEdgePhysicalLeft, Order: 1, Drop: 6},
	{ID: PanelBottomIndicatorStash, Edge: PanelBottomEdgePhysicalLeft, Order: 2, Drop: 7},
	{ID: PanelBottomIndicatorEntryFilter, Edge: PanelBottomEdgePhysicalLeft, Order: 4, Drop: 8},
	{ID: PanelBottomIndicatorFindParked, Edge: PanelBottomEdgePhysicalRight, Order: 0, Drop: 3},
	{ID: PanelBottomIndicatorJobWrite, Edge: PanelBottomEdgePhysicalRight, Order: 1, Drop: 4},
	{ID: PanelBottomIndicatorSync, Edge: PanelBottomEdgeEnd, Order: 0, Drop: 0},
	{ID: PanelBottomIndicatorQuickView, Edge: PanelBottomEdgeEnd, Order: 0, Drop: 1},
	{ID: PanelBottomIndicatorOtherPanel, Edge: PanelBottomEdgeEnd, Order: 1, Drop: 9},
	{ID: PanelBottomIndicatorEntryCount, Edge: PanelBottomEdgeRightInner, Order: 0, Drop: 10},
}

type panelBottomIndicatorSegment struct {
	ID    PanelBottomIndicatorID
	Edge  PanelBottomEdge
	Order int
	Drop  int
	Label string
	Style tcell.Style
}

// panelBottomIndicatorStyle resolves segment paint style via theme panel.status.* (with
// documented fallbacks).
func panelBottomIndicatorStyle(ctx PanelBottomIndicatorContext, id PanelBottomIndicatorID) tcell.Style {
	switch id {
	case PanelBottomIndicatorJobWrite:
		return ctx.Styles.PanelJobMarkStyle(ctx.JobWriteStatus, true)
	default:
		return ctx.Styles.PanelBottomIndicator(string(id), ctx.FileListActive, ctx.ChromeBlocked)
	}
}

// panelBottomIndicatorVisible reports whether an indicator should appear for the context.
func panelBottomIndicatorVisible(id PanelBottomIndicatorID, ctx PanelBottomIndicatorContext) bool {
	switch id {
	case PanelBottomIndicatorSelected:
		return ctx.SelectedBottomHint
	case PanelBottomIndicatorDotfilesHidden:
		return !ctx.State.ShowHidden && ctx.State.DotfilesHiddenActive
	case PanelBottomIndicatorGitignore:
		return ctx.State.GitignoreActive
	case PanelBottomIndicatorStash:
		return ctx.State.StashPathCount() > 0
	case PanelBottomIndicatorJobWrite:
		return ctx.JobWriteMark
	case PanelBottomIndicatorFindParked:
		return ctx.FindParked
	case PanelBottomIndicatorEntryFilter:
		return ctx.State.ActiveEntryFilter != nil
	case PanelBottomIndicatorSync:
		return ctx.SyncDriverPanelID == ctx.PanelID
	case PanelBottomIndicatorQuickView:
		return ctx.QuickViewDriverPanelID == ctx.PanelID
	case PanelBottomIndicatorOtherPanel:
		return ctx.HideInactivePanel && ctx.PanelID == ctx.ActivePanel && ctx.OtherPanelPath != ""
	case PanelBottomIndicatorEntryCount:
		// The rows of a pending navigation are the previous directory's: show no count until it
		// lands. A same-directory reload (job progress, refresh) keeps the count, or every
		// reload would blink it off and on.
		return ctx.EntryCounts && (!ctx.State.ListingPending || ctx.State.ListingPendingPath == ctx.State.Path.String())
	default:
		return false
	}
}

func panelBottomIndicatorLabel(id PanelBottomIndicatorID, ctx PanelBottomIndicatorContext) string {
	switch id {
	case PanelBottomIndicatorSelected:
		return panelSelectedChromePadded
	case PanelBottomIndicatorDotfilesHidden:
		return panelDotfilesHiddenChromePadded(ctx.Styles)
	case PanelBottomIndicatorGitignore:
		return panelGitignoreChromePadded
	case PanelBottomIndicatorStash:
		n := ctx.State.StashPathCount()
		if n == 0 {
			return ""
		}
		sym := ctx.Styles.IconStash()
		word := "selection"
		if n != 1 {
			word = "selections"
		}
		return fmt.Sprintf(" %s %d %s stashed ", sym, n, word)
	case PanelBottomIndicatorJobWrite:
		return " " + string(ctx.Styles.IconFilelistJob()) + " "
	case PanelBottomIndicatorFindParked:
		return " " + ctx.Styles.IconSearchIcon() + "  " // extra pad: the glyph renders wide
	case PanelBottomIndicatorEntryFilter:
		if f := ctx.State.ActiveEntryFilter; f != nil {
			return " " + f.Label + " "
		}
		return ""
	case PanelBottomIndicatorSync:
		return panelSyncIndicatorLabel(ctx.PanelID, ctx.SplitOrientation)
	case PanelBottomIndicatorQuickView:
		return panelQuickViewIndicatorLabel(ctx.PanelID, ctx.SplitOrientation, ctx.ShowIcons)
	case PanelBottomIndicatorOtherPanel:
		return panelOtherPanelIndicatorLabel(ctx.PanelID, ctx)
	case PanelBottomIndicatorEntryCount:
		// Empty when both counts are zero (the ".." row is excluded).
		files, dirs := ctx.State.EntryCounts()
		if text := ctx.Styles.EntryCountText(files, dirs); text != "" {
			return " " + text + " "
		}
		return ""
	default:
		return ""
	}
}

func panelDotfilesHiddenChromePadded(styles *theme.Theme) string {
	return " " + styles.IconHiddenDotfiles() + " "
}

// panelBottomEdgeAvailableWidth is interior bottom-row width minus center selection-size reserve.
func panelBottomEdgeAvailableWidth(rect Rect, ctx PanelBottomIndicatorContext) int {
	w := rect.Width - 2
	if ctx.SelectionSizeWidth > 0 {
		w -= ctx.SelectionSizeWidth
	}
	return max(0, w)
}

// panelBottomPlaced is one segment with its resolved screen position.
type panelBottomPlaced struct {
	Seg  panelBottomIndicatorSegment
	X, Y int
	// Dash paints a border dash at X-1 (separator toward the left corner).
	Dash bool
	// DashAfter paints a border dash right after the label (the gap toward the corner side).
	DashAfter bool
}

// panelBottomLayout is the one placement of every visible segment on a panel's frame rows.
type panelBottomLayout struct {
	Placed []panelBottomPlaced
	// LeftEnd is the last bottom-row column the left cluster holds: after a PhysicalLeft chain it
	// includes one trailing separator column. rect.X when the cluster is empty.
	LeftEnd int
	// RightStart is the first bottom-row column the right cluster holds (the corner column,
	// rect.X+rect.Width-1, when empty). The free middle is LeftEnd+1 .. RightStart-1.
	RightStart int
}

// finalizeBottomCtx computes the derived fields of ctx that depend on rect:
// SelectionSizeLabel centering, EndEdgePathMaxRunes path budget and the Layout.
func finalizeBottomCtx(rect Rect, ctx *PanelBottomIndicatorContext) {
	if ctx.SelectionSizeLabel != "" {
		padded, startX, endX, ok := panelSelectionSizeCenterLayout(rect, ctx.SelectionSizeLabel)
		if ok {
			ctx.SelectionSizeLabel = padded
			ctx.SelectionSizeWidth = utf8.RuneCountInString(padded)
			ctx.SelectionSizeCenterStart = startX
			ctx.SelectionSizeCenterEnd = endX
		}
	}
	avail := panelBottomEdgeAvailableWidth(rect, *ctx)
	// fixed is what the other-panel path label shares the row with (the label itself is sized
	// from the remainder, so it is not counted).
	fixed := 0
	for _, spec := range panelBottomIndicatorRegistry {
		if spec.ID == PanelBottomIndicatorOtherPanel || (spec.Edge != PanelBottomEdgeEnd && spec.Edge != PanelBottomEdgePhysicalRight) {
			continue
		}
		if panelBottomIndicatorVisible(spec.ID, *ctx) {
			fixed += utf8.RuneCountInString(panelBottomIndicatorLabel(spec.ID, *ctx))
		}
	}
	if ctx.HideInactivePanel && ctx.PanelID == ctx.ActivePanel && ctx.OtherPanelPath != "" {
		ctx.EndEdgePathMaxRunes = max(0, avail-fixed-4)
	} else {
		ctx.EndEdgePathMaxRunes = max(0, avail-fixed)
	}
	ctx.Layout = layoutPanelBottom(rect, *ctx)
}

// collectPanelBottomIndicators returns visible segments sorted by edge then order.
func collectPanelBottomIndicators(ctx PanelBottomIndicatorContext) []panelBottomIndicatorSegment {
	var out []panelBottomIndicatorSegment
	for _, spec := range panelBottomIndicatorRegistry {
		if !panelBottomIndicatorVisible(spec.ID, ctx) {
			continue
		}
		label := panelBottomIndicatorLabel(spec.ID, ctx)
		if label == "" {
			continue
		}
		out = append(out, panelBottomIndicatorSegment{
			ID:    spec.ID,
			Edge:  spec.Edge,
			Order: spec.Order,
			Drop:  spec.Drop,
			Label: label,
			Style: panelBottomIndicatorStyle(ctx, spec.ID),
		})
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Edge != out[j].Edge {
			return out[i].Edge < out[j].Edge
		}
		return out[i].Order < out[j].Order
	})
	return out
}

// dropHighestDrop returns segs without the segment of highest Drop (the last one on a tie).
func dropHighestDrop(segs []panelBottomIndicatorSegment) []panelBottomIndicatorSegment {
	drop := 0
	for i, seg := range segs {
		if seg.Drop >= segs[drop].Drop {
			drop = i
		}
	}
	return append(segs[:drop:drop], segs[drop+1:]...)
}

// layoutPanelBottom decides every visible segment's column once, dropping segments in Drop
// order until the row fits. Primary's left cluster is Start then PhysicalLeft and its right
// cluster PhysicalRight, End, RightInner (corner inward); Secondary's left is End then
// PhysicalLeft and its right PhysicalRight, Start, RightInner. A stacked Secondary's End edge
// sits on the top row and takes no bottom-row space.
func layoutPanelBottom(rect Rect, ctx PanelBottomIndicatorContext) panelBottomLayout {
	lay := panelBottomLayout{LeftEnd: rect.X, RightStart: rect.X + rect.Width - 1}
	if rect.Width <= 4 || rect.Height < 2 {
		return lay
	}
	var bottom, top []panelBottomIndicatorSegment
	for _, seg := range collectPanelBottomIndicators(ctx) {
		if seg.Edge == PanelBottomEdgeEnd && panelEndEdgeOnTopRow(ctx.PanelID, ctx.SplitOrientation) {
			top = append(top, seg)
		} else {
			bottom = append(bottom, seg)
		}
	}
	for {
		placed, ok := placePanelBottom(rect, ctx, bottom)
		if ok || len(bottom) == 0 {
			lay = placed
			break
		}
		bottom = dropHighestDrop(bottom)
	}
	for len(top) > 0 && panelBottomSegmentsWidth(top) > rect.Width-2 {
		top = dropHighestDrop(top)
	}
	x := rect.X + 1
	for _, seg := range top {
		lay.Placed = append(lay.Placed, panelBottomPlaced{Seg: seg, X: x, Y: rect.Y})
		x += utf8.RuneCountInString(seg.Label)
	}
	return lay
}

func panelBottomSegmentsWidth(segs []panelBottomIndicatorSegment) int {
	total := 0
	for _, seg := range segs {
		total += utf8.RuneCountInString(seg.Label)
	}
	return total
}

// placePanelBottom arranges segs on the bottom row and reports whether both clusters fit: the
// left cluster's last label column stays left of the right cluster (one free column more when the
// entry count is present, so it never touches content) and clear of the selection-size span.
func placePanelBottom(rect Rect, ctx PanelBottomIndicatorContext, segs []panelBottomIndicatorSegment) (lay panelBottomLayout, fits bool) {
	y := rect.Y + rect.Height - 1
	byEdge := func(edge PanelBottomEdge) []panelBottomIndicatorSegment {
		var out []panelBottomIndicatorSegment
		for _, seg := range segs {
			if seg.Edge == edge {
				out = append(out, seg)
			}
		}
		return out
	}
	leftEdges := []PanelBottomEdge{PanelBottomEdgeStart, PanelBottomEdgePhysicalLeft}
	rightEdges := []PanelBottomEdge{PanelBottomEdgePhysicalRight, PanelBottomEdgeEnd, PanelBottomEdgeRightInner}
	if ctx.PanelID == SecondaryPanel {
		leftEdges = []PanelBottomEdge{PanelBottomEdgeEnd, PanelBottomEdgePhysicalLeft}
		rightEdges = []PanelBottomEdge{PanelBottomEdgePhysicalRight, PanelBottomEdgeStart, PanelBottomEdgeRightInner}
	}

	// Left cluster, corner inward: End is flush, the others are dash-separated.
	x := rect.X + 1
	chain := false
	for _, edge := range leftEdges {
		for _, seg := range byEdge(edge) {
			w := utf8.RuneCountInString(seg.Label)
			if edge == PanelBottomEdgeEnd {
				lay.Placed = append(lay.Placed, panelBottomPlaced{Seg: seg, X: x, Y: y})
				x += w
				continue
			}
			lay.Placed = append(lay.Placed, panelBottomPlaced{Seg: seg, X: x + 1, Y: y, Dash: true})
			x += 1 + w
			chain = chain || edge == PanelBottomEdgePhysicalLeft
		}
	}
	lastLeft := x - 1
	lay.LeftEnd = lastLeft
	if chain {
		lay.LeftEnd++
	}

	// Right cluster, corner inward; higher Order sits nearer the corner. Start and RightInner
	// keep a one-dash gap toward the corner side.
	pos := rect.X + rect.Width - 1
	for _, edge := range rightEdges {
		gap := edge == PanelBottomEdgeStart || edge == PanelBottomEdgeRightInner
		list := byEdge(edge)
		for i := len(list) - 1; i >= 0; i-- {
			end := pos
			if gap {
				end--
			}
			px := end - utf8.RuneCountInString(list[i].Label)
			lay.Placed = append(lay.Placed, panelBottomPlaced{Seg: list[i], X: px, Y: y, DashAfter: gap})
			pos = px
		}
	}
	lay.RightStart = pos

	room := 1
	if len(byEdge(PanelBottomEdgeRightInner)) > 0 {
		room = 2
	}
	fits = lay.RightStart-lastLeft >= room
	if ctx.SelectionSizeCenterStart > 0 {
		fits = fits && lastLeft < ctx.SelectionSizeCenterStart && lay.RightStart-ctx.SelectionSizeCenterEnd >= room
	}
	return lay, fits
}

// drawPanelBottomIndicators paints the layout: each placed segment with its separator dashes,
// and dashes across the free middle after a PhysicalLeft chain. While ChromeBlocked only the left
// cluster's Start and PhysicalLeft segments paint.
func drawPanelBottomIndicators(screen tcell.Screen, rect Rect, ctx PanelBottomIndicatorContext) {
	if rect.Width <= 4 || rect.Height < 2 {
		return
	}
	lay := ctx.Layout
	chain := false
	for _, p := range lay.Placed {
		chain = chain || p.Seg.Edge == PanelBottomEdgePhysicalLeft
	}
	if chain {
		limit := lay.RightStart - 1
		if ctx.SelectionSizeCenterStart > 0 {
			limit = min(limit, ctx.SelectionSizeCenterStart-1)
		}
		for x := lay.LeftEnd; x <= limit; x++ {
			screen.SetContent(x, rect.Y+rect.Height-1, '─', nil, ctx.BorderStyle)
		}
	}
	for _, p := range lay.Placed {
		if ctx.ChromeBlocked && p.Seg.Edge != PanelBottomEdgeStart && p.Seg.Edge != PanelBottomEdgePhysicalLeft {
			continue
		}
		w := utf8.RuneCountInString(p.Seg.Label)
		if p.Dash {
			screen.SetContent(p.X-1, p.Y, '─', nil, ctx.BorderStyle)
		}
		primitive.TextOverlay(screen, p.X, p.Y, w, p.Seg.Label, p.Seg.Style)
		if p.DashAfter {
			screen.SetContent(p.X+w, p.Y, '─', nil, ctx.BorderStyle)
		}
	}
}
