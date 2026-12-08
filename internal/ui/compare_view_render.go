package ui

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/gdamore/tcell/v2"
	"github.com/mattn/go-runewidth"
	comparepkg "github.com/paranoidi/paras-commander/internal/compare"
	"github.com/paranoidi/paras-commander/internal/panel"
	"github.com/paranoidi/paras-commander/internal/pathloc"
	"github.com/paranoidi/paras-commander/internal/primitive"
	"github.com/paranoidi/paras-commander/internal/theme"
	"github.com/paranoidi/paras-commander/internal/ui/dialog"
	"github.com/paranoidi/paras-commander/internal/ui/dialog/dlg"

	"github.com/paranoidi/paras-commander/internal/tcellshim"
)

const (
	compareStatusCol  = 2
	comparePathGapCol = 1 // blank column between each path column and the status icon
)

// compareViewData groups the data inputs to drawCompareView.
type compareViewData struct {
	Snap comparepkg.Snapshot
	Rows []comparepkg.Row
	// LeftPanel / RightPanel own the left and right columns' selections (CompareViewState.PanelID).
	LeftPanel  panel.State
	RightPanel panel.State
	// RowMarks resolves the pin/in-progress-job trailing marks for one row's absolute path;
	// nil (the zero value, used by existing test literals) paints no marks.
	RowMarks dialog.RowMarksFunc
	// DimLeft / DimRight render a column in panel.blocked.* styles (see compareDimmedSides).
	DimLeft, DimRight bool
	// Hover is the row under the mouse pointer (jobs.row.hover unless it is the cursor row).
	Hover ListRowHover
}

// compareDimmedSides reports which compare columns render dimmed: both behind the
// category dialog, the column select/unselect by kind is not operating on otherwise.
func compareDimmedSides(d dialog.CompareFilterDialogState) (left, right bool) {
	if !d.Open {
		return false, false
	}
	if d.Mode == dialog.CompareFilterModeCategory {
		return true, true
	}
	return d.FocusSecondary, !d.FocusSecondary
}

func drawCompareView(
	screen tcell.Screen,
	layout Layout,
	view CompareViewState,
	data compareViewData,
	styles *theme.Theme,
	chromeBlocked bool,
	userHomeDir string,
	orientation SplitOrientation,
) {
	snap := data.Snap
	rows := data.Rows
	leftPanel := data.LeftPanel
	rightPanel := data.RightPanel
	rect := MergeTwinPanelRects(layout.Primary, layout.Secondary, orientation)
	endLabel := panelSelectionSizePadded(comparepkg.EndLabel(view.Filter, view.IgnoreEmpty, snap, view.NameFilterLabel))
	title := compareViewTitle(snap)
	dimLeft := chromeBlocked || data.DimLeft
	dimRight := chromeBlocked || data.DimRight
	layoutChrome := drawAuxPanelChrome(screen, rect, title, endLabel, true, dimLeft && dimRight, false, styles)
	bg := layoutChrome.ContentBG

	contentX := rect.X + 2
	contentW := rect.Width - 4
	if contentW < 1 {
		contentW = 1
	}

	headerY := rect.Y + 1
	y := headerY + 1
	pathW := (contentW - compareStatusCol - 1) / 2
	if pathW < 8 {
		pathW = 8
	}
	statusX := contentX + pathW
	rightX := statusX + compareStatusCol + 1

	headerStyle := layoutChrome.Chrome.Header
	leftPathW := pathW - comparePathGapCol
	if leftPathW < 1 {
		leftPathW = 1
	}
	primitive.Text(screen, rect.X+1, headerY, rect.Width-2, "", headerStyle)
	primaryHeader := primitive.FitPathForWidth(primitive.PathWithHomeTilde(snap.PrimaryRoot.String(), userHomeDir), leftPathW)
	secondaryHeader := primitive.FitPathForWidth(primitive.PathWithHomeTilde(snap.SecondaryRoot.String(), userHomeDir), pathW)
	primitive.Text(screen, contentX, headerY, leftPathW, primaryHeader, headerStyle)
	primitive.Text(screen, rightX, headerY, pathW, secondaryHeader, headerStyle)

	// Replaces the row legend, which would only repeat Identical on every row.
	identical := snap.Identical()
	legend := ""
	if identical {
		legend = comparepkg.IdenticalLegend(snap, styles.IconCompareEqual())
	}

	// Same chrome math as file panels / dedup: title + path header + bottom frame.
	visibleRows := PanelListRows(rect)
	if visibleRows <= 0 {
		drawCompareBottomLegend(screen, rect, layoutChrome, legend, styles)
		return
	}

	if len(rows) == 0 {
		msg := compareEmptyMessage(snap)
		primitive.Text(screen, contentX, y, contentW, msg, styles.JobsRow.Background(bg))
		drawCompareBottomLegend(screen, rect, layoutChrome, legend, styles)
		return
	}

	n := len(rows)
	scroll := view.ListScroll
	if scroll < 0 {
		scroll = 0
	}
	if scroll+visibleRows > n {
		scroll = max(0, n-visibleRows)
	}

	for row := 0; row < visibleRows; row++ {
		idx := scroll + row
		if idx >= n {
			break
		}
		entry := rows[idx]
		lineY := y + row
		rowSelected := idx == view.Selected

		leftPath, rightPath := compareDisplayPathPair(entry.PrimaryRel, entry.SecondaryRel)

		pathBase := styles.JobsRow.Background(bg)
		dimBase := styles.PanelBlockedRowFile.Background(bg)
		leftBase, rightBase := pathBase, pathBase
		if dimLeft {
			leftBase = dimBase
		}
		if dimRight {
			rightBase = dimBase
		}
		statusBase := pathBase
		if dimLeft && dimRight {
			statusBase = dimBase
		}
		if data.Hover.Active && data.Hover.Row == idx && !rowSelected {
			if !dimLeft {
				leftBase = styles.JobsRowHover
			}
			if !dimRight {
				rightBase = styles.JobsRowHover
			}
			if !dimLeft || !dimRight {
				statusBase = styles.JobsRowHover
			}
		}
		absentStyle := styles.PanelBlockedText.Background(bg)
		leftStyle := comparePathCellStyle(leftBase, view.FocusColumn == CompareColumnPrimary, rowSelected, leftPanel.IsSelectedPath(entryPrimaryAbs(snap, entry)), styles, dimLeft, bg, view.RangeAnchor != "")
		rightStyle := comparePathCellStyle(rightBase, view.FocusColumn == CompareColumnSecondary, rowSelected, rightPanel.IsSelectedPath(entrySecondaryAbs(snap, entry)), styles, dimRight, bg, view.RangeAnchor != "")

		primitive.Text(screen, rect.X+1, lineY, 1, "", leftStyle)
		if leftPath == "" {
			effectiveLeft := absentStyle
			if rowSelected && view.FocusColumn == CompareColumnPrimary {
				effectiveLeft = leftStyle
			}
			primitive.Text(screen, contentX, lineY, leftPathW, "-", effectiveLeft)
		} else {
			leftMarks := dialog.RowMarks{}
			if data.RowMarks != nil {
				leftMarks = data.RowMarks(entryPrimaryAbs(snap, entry))
			}
			leftMarksW := dlg.RowMarksWidth(leftMarks)
			leftFitW := leftPathW - leftMarksW
			if leftFitW < 1 {
				leftFitW = 1
			}
			leftText := primitive.FitPathForWidth(leftPath, leftFitW)
			primitive.Text(screen, contentX, lineY, leftPathW, leftText, leftStyle)
			if leftMarksW > 0 {
				_, leftBG, _ := tcellshim.StyleParts(leftStyle)
				dlg.DrawRowMarksSuffix(screen, contentX+runewidth.StringWidth(leftText), lineY, leftMarksW, leftMarks, leftBG, styles)
			}
		}
		primitive.Text(screen, contentX+leftPathW, lineY, comparePathGapCol, "", leftBase)
		icon := compareIconCentered(compareStatusIcon(styles, entry, view.RelocatedNames))
		primitive.Text(screen, statusX, lineY, compareStatusCol, icon, compareIconStyle(styles, entry, statusBase))
		primitive.Text(screen, rightX-1, lineY, 1, "", rightStyle)
		if rightPath == "" {
			effectiveRight := absentStyle
			if rowSelected && view.FocusColumn == CompareColumnSecondary {
				effectiveRight = rightStyle
			}
			primitive.Text(screen, rightX, lineY, pathW+1, "-", effectiveRight)
		} else {
			rightMarks := dialog.RowMarks{}
			if data.RowMarks != nil {
				rightMarks = data.RowMarks(entrySecondaryAbs(snap, entry))
			}
			rightMarksW := dlg.RowMarksWidth(rightMarks)
			rightFitW := pathW - rightMarksW
			if rightFitW < 1 {
				rightFitW = 1
			}
			rightText := primitive.FitPathForWidth(rightPath, rightFitW)
			primitive.Text(screen, rightX, lineY, pathW+1, rightText, rightStyle)
			if rightMarksW > 0 {
				_, rightBG, _ := tcellshim.StyleParts(rightStyle)
				dlg.DrawRowMarksSuffix(screen, rightX+runewidth.StringWidth(rightText), lineY, rightMarksW, rightMarks, rightBG, styles)
			}
		}
	}

	if !identical && view.Selected >= 0 && view.Selected < len(rows) {
		row := rows[view.Selected]
		icon := compareStatusIcon(styles, row, view.RelocatedNames)
		legend = comparepkg.RowLegend(row, icon)
		if side := view.RelocatedNames[row.Key()]; row.Kind == comparepkg.KindRelocated && side != comparepkg.NameDefault {
			legend += compareNameLegend(side)
		}
		if row.Err != "" {
			legend = primitive.FitPathForWidth(row.Err, rect.Width-4)
		}
	}
	drawCompareBottomLegend(screen, rect, layoutChrome, legend, styles)
}

func compareDisplayPathPair(primaryRel, secondaryRel string) (string, string) {
	return filepath.ToSlash(primaryRel), filepath.ToSlash(secondaryRel)
}

func entryPrimaryAbs(snap comparepkg.Snapshot, row comparepkg.Row) string {
	if row.PrimaryRel == "" {
		return ""
	}
	loc, err := comparepkg.JoinRel(snap.PrimaryRoot, row.PrimaryRel)
	if err != nil {
		return ""
	}
	return pathloc.Clean(loc.String())
}

func entrySecondaryAbs(snap comparepkg.Snapshot, row comparepkg.Row) string {
	if row.SecondaryRel == "" {
		return ""
	}
	loc, err := comparepkg.JoinRel(snap.SecondaryRoot, row.SecondaryRel)
	if err != nil {
		return ""
	}
	return pathloc.Clean(loc.String())
}

func comparePathCellStyle(pathBase tcell.Style, colFocused, rowCursor, pathSelected bool, styles *theme.Theme, chromeBlocked bool, bg tcell.Color, rangePending bool) tcell.Style {
	if colFocused && rowCursor {
		return styles.PanelListingCursorStyle(pathBase, theme.PanelListingCursorOpts{
			ChromeBlocked:  chromeBlocked,
			FileListActive: true,
			Selected:       pathSelected,
			RangePending:   rangePending,
		})
	}
	if pathSelected {
		return styles.PanelListingSelectedStyle(chromeBlocked).Background(bg)
	}
	return pathBase
}

func drawCompareBottomLegend(screen tcell.Screen, rect Rect, chrome AuxPanelChromeLayout, legend string, styles *theme.Theme) {
	if legend == "" {
		return
	}
	style := styles.PanelBottomIndicator(theme.PanelBottomIndicatorKeySelectionSize, true, false)
	drawAuxPanelBottomCenterLabel(screen, rect, legend, style)
}

func compareViewTitle(snap comparepkg.Snapshot) string {
	switch snap.Phase {
	case comparepkg.PhaseWalking:
		return " Compare (walking" + string(primitive.Ellipsis) + ") "
	case comparepkg.PhaseHashing:
		if snap.HashTotal > 0 {
			return fmt.Sprintf(" Compare (hash %d/%d%s) ", snap.Hashed, snap.HashTotal, comparepkg.WorkersSuffix(snap.Workers))
		}
		return " Compare (hashing" + string(primitive.Ellipsis) + ") "
	case comparepkg.PhaseError:
		return " Compare (error) "
	case comparepkg.PhaseCanceled:
		return " Compare (canceled) "
	default:
		return fmt.Sprintf(" Compare (%d) ", len(snap.Rows))
	}
}

func compareEmptyMessage(snap comparepkg.Snapshot) string {
	switch snap.Phase {
	case comparepkg.PhaseWalking:
		return " Walking directories" + string(primitive.Ellipsis) + " "
	case comparepkg.PhaseHashing:
		return " Hashing files" + string(primitive.Ellipsis) + " "
	case comparepkg.PhaseError:
		if snap.Err != "" {
			return " " + snap.Err + " "
		}
		return " Compare failed "
	default:
		return " No differences in this category "
	}
}

func compareIconCentered(icon string) string {
	runes := []rune(icon)
	if len(runes) == 0 {
		return ""
	}
	if len(runes) >= compareStatusCol {
		return string(runes[:compareStatusCol])
	}
	pad := compareStatusCol - len(runes)
	left := pad / 2
	return strings.Repeat(" ", left) + icon + strings.Repeat(" ", pad-left)
}

// compareIconStyle colors the pending disk icon while a worker is actively
// hashing that row, and the settled equal / content-diff icons; everything else
// keeps the ordinary row style.
func compareIconStyle(styles *theme.Theme, row comparepkg.Row, base tcell.Style) tcell.Style {
	if comparepkg.RowPending(row) {
		if row.Hashing {
			return styles.CompareHashingOn(base)
		}
		return base
	}
	if row.Err != "" {
		return base
	}
	switch row.Kind {
	case comparepkg.KindEqual:
		return styles.CompareEqualOn(base)
	case comparepkg.KindContentDiff:
		return styles.CompareContentDiffOn(base)
	default:
		return base
	}
}

func compareRowIcon(styles *theme.Theme, row comparepkg.Row) string {
	if comparepkg.RowPending(row) {
		return styles.IconComparePending()
	}
	if row.Err != "" {
		return styles.IconCompareError()
	}
	switch row.Kind {
	case comparepkg.KindEqual:
		return styles.IconCompareEqual()
	case comparepkg.KindRelocated:
		return styles.IconCompareRelocated()
	case comparepkg.KindPrimaryOnly:
		return styles.IconComparePrimaryOnly()
	case comparepkg.KindSecondaryOnly:
		return styles.IconCompareSecondaryOnly()
	case comparepkg.KindContentDiff:
		return styles.IconCompareContentDiff()
	default:
		return styles.IconCompareError()
	}
}

// compareStatusIcon is compareRowIcon with a Relocated row's per-row merge name choice shown
// as an arrow pointing from the column whose path wins.
func compareStatusIcon(styles *theme.Theme, row comparepkg.Row, names map[comparepkg.RowKey]comparepkg.NameSide) string {
	if row.Kind == comparepkg.KindRelocated {
		switch names[row.Key()] {
		case comparepkg.NamePrimary:
			return styles.IconCompareNameLeft()
		case comparepkg.NameSecondary:
			return styles.IconCompareNameRight()
		}
	}
	return compareRowIcon(styles, row)
}

// compareNameLegend is the legend suffix naming the column whose path a merge gives the row.
func compareNameLegend(side comparepkg.NameSide) string {
	if side == comparepkg.NamePrimary {
		return "; merge uses the left name"
	}
	return "; merge uses the right name"
}
