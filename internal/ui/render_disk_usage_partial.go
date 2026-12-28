package ui

import (
	"github.com/gdamore/tcell/v3"

	"github.com/paranoidi/paras-commander/internal/theme"
)

// PaintDiskUsageBrowserPanelsOnly repaints file-list panels in disk-usage scan scope and
// the menu-bar activity spinner without a full terminal repaint. layout must match the
// current terminal size (same rules as Render). Returns false when the caller should
// fall back to ui.Render: non-browser view, terminal too small, or no panel in scan scope
// (a scan outside the Disk Usage view still changes list cells such as the size column's
// pending marker, which only a full render repaints; Render draws the spinner itself).
func PaintDiskUsageBrowserPanelsOnly(screen tcell.Screen, layout Layout, model Model, styles *theme.Theme) bool {
	if model.ViewMode != ViewBrowser {
		return false
	}
	if layout.TooSmall {
		return false
	}

	if !paintBrowserPanelsInScope(screen, layout, model, styles, model.showPanelDiskUsage) {
		return false
	}
	DrawMenuBarSpinnerOnly(screen, layout, model, styles)
	return true
}

// paintBrowserPanelsInScope redraws twin-panel file lists (and visible selected strips)
// for panelIDs where inScope returns true. Skips inactive-column file preview surfaces.
func paintBrowserPanelsInScope(
	screen tcell.Screen,
	layout Layout,
	model Model,
	styles *theme.Theme,
	inScope func(panelID int) bool,
) bool {
	if !inScope(PrimaryPanel) && !inScope(SecondaryPanel) {
		return false
	}

	chromeBlocked := model.PanelsChromeBlocked()
	drawPanelTabs(screen, layout, model, styles, chromeBlocked, inScope)
	primaryFileListFocus := model.ActivePanel == PrimaryPanel && model.renderSubFocus() == SubFocusFileList
	secondaryFileListFocus := model.ActivePanel == SecondaryPanel && model.renderSubFocus() == SubFocusFileList

	leftStripCount := model.Primary.SelectedStripCount()
	rightStripCount := model.Secondary.SelectedStripCount()
	leftStripN := SelectedStripLayoutItemCountFromCount(leftStripCount, PrimaryPanel, model.ActivePanel)
	rightStripN := SelectedStripLayoutItemCountFromCount(rightStripCount, SecondaryPanel, model.ActivePanel)
	leftSplit := browserSelectedStripSplit(model, PrimaryPanel, leftStripN)
	rightSplit := browserSelectedStripSplit(model, SecondaryPanel, rightStripN)
	primaryFile, leftStrip := SplitPanelForSelected(layout.Primary, leftSplit)
	secondaryFile, rightStrip := SplitPanelForSelected(layout.Secondary, rightSplit)

	primarySelectedBottomHint := leftStripCount > 0 && leftStripN == 0
	secondarySelectedBottomHint := rightStripCount > 0 && rightStripN == 0
	leftStripVisible := leftStrip.Height > 0
	rightStripVisible := rightStrip.Height > 0
	primarySelectionSizeOnFileBottom := model.Primary.SelectedPathCount() > 0 && !leftStripVisible
	secondarySelectionSizeOnFileBottom := model.Secondary.SelectedPathCount() > 0 && !rightStripVisible
	leftSelectionSizeOnStripBottom := model.Primary.SelectedPathCount() > 0 && leftStripVisible
	rightSelectionSizeOnStripBottom := model.Secondary.SelectedPathCount() > 0 && rightStripVisible

	inactiveID := model.inactivePanelID()
	showLeftPreview := layout.Primary.Width > 0 && inactiveID == PrimaryPanel && model.InactiveColumnShowsFilePreview(PrimaryPanel)
	showRightPreview := layout.Secondary.Width > 0 && inactiveID == SecondaryPanel && model.InactiveColumnShowsFilePreview(SecondaryPanel)

	primaryOtherPanelPath := model.Secondary.PathString()
	secondaryOtherPanelPath := model.Primary.PathString()
	syncDriver := model.SyncDriverPanelID()
	quickViewDriver := model.QuickViewDriverPanelID()
	quickViewIndicatorActive, quickViewIndicatorRight := quickViewIndicatorSide(model, primaryFile, secondaryFile)

	painted := false
	pinnedPaths := PinnedPathSet(model.PinnedItems)
	var cursorNameHintFallback CursorNameHintFallback
	if inScope(PrimaryPanel) && layout.Primary.Width > 0 && !showLeftPreview {
		primaryCtx := PanelContext{
			FolderColor: model.folderColorFor(model.Primary),
			PanelID:     PrimaryPanel, FileListActive: primaryFileListFocus, FindParked: model.FindParkedOn(PrimaryPanel), EntryCounts: model.PanelEntryCounts,
			CursorRowActive: primaryFileListFocus && !model.LeaderMenu.Open, ChromeBlocked: chromeBlocked,
			ActivePanel: model.ActivePanel, OtherPanelPath: primaryOtherPanelPath,
			HideInactivePanel: model.HideInactivePanel, SyncDriverPanelID: syncDriver, QuickViewDriverPanelID: quickViewDriver,
			SecondSlot:       model.SecondSlotPanel() == PrimaryPanel,
			SplitOrientation: model.SplitOrientation, SelectedBottomHint: primarySelectedBottomHint,
			ShowSelectionSizeOnBottom: primarySelectionSizeOnFileBottom,
			IsTransferTarget:          model.DestinationTargetPrimary,
			TransferTargetWarning:     model.DestinationTargetWarning,
			ViMotionActive:            viMotionActive(model, PrimaryPanel),
			CursorNameHintFallbackOut: cursorNameHintFallbackOut(primaryFileListFocus, &cursorNameHintFallback),
			CursorNameHintPinnedOut:   model.CursorNameHintPinOutPrimary,
			QuickViewIndicator:        quickViewIndicatorActive && model.ActivePanel == PrimaryPanel,
			QuickViewIndicatorRight:   quickViewIndicatorRight,
			WorkingRowPath:            model.QuickViewSlowRowPath(PrimaryPanel),
		}
		if titlePath, endLabel, ok := model.quickViewDirOverlayTitleChrome(PrimaryPanel, model.Primary.PathString()); ok {
			primaryCtx.TitlePath = titlePath
			primaryCtx.TitleEndLabel = endLabel
		}
		primaryCtx.TitleHover, primaryCtx.TitleHoverX = model.PanelTitleHover.at(PrimaryPanel)
		primaryCtx.RowHover, primaryCtx.RowHoverEntry = model.PanelRowHover.at(PrimaryPanel)
		otherNames, otherCursor, otherDir := otherPanelMatchNames(model, PrimaryPanel)
		dupCounts, dupCursor := duplicateMarks(model)
		drawPanel(screen, primaryFile, model.PanelForFileListRender(PrimaryPanel),
			PanelStyleConfig{Styles: styles, ScrollbarStyle: model.PanelScrollbar},
			primaryCtx,
			PanelDisplayConfig{
				ShowIcons: model.UseNerdfontIcons, UserHomeDir: model.UserHomeDir, VolumeInfo: model.PanelVolumeInfo,
				Painter: model.DiskUsage, DiskUsageDescendIntoMountPoints: model.DiskUsageDescendIntoMountPoints,
				DiskUsageGoduIgnore: model.DiskUsageGoduIgnore, ShowDiskUsage: model.showPanelDiskUsage(PrimaryPanel),
				JobMarks: model.JobPathMarks, PreviewPrefetchLoading: model.PreviewPrefetchLoading, PreviewPrefetchWarm: model.PreviewPrefetchWarm, PinnedPaths: pinnedPaths, OtherMatchNames: otherNames, OtherMatchCursorName: otherCursor, OtherMatchDir: otherDir, DuplicateCounts: dupCounts, DuplicateCursorHash: dupCursor, MetaColumns: model.MetaResults[PrimaryPanel],
				NarrowPanelsNameOnly: model.NarrowPanelsNameOnly, ScrollbarShowInactive: model.PanelScrollbarInactive,
				CarouselLayout: model.CarouselLayout, CarouselFilePreview: model.CarouselFilePreviewDraw,
			})
		painted = true
		if leftStrip.Height > 0 {
			leftStripFocused := model.ActivePanel == PrimaryPanel && model.ActiveSubFocus == SubFocusSelectedStrip
			drawBrowserSelectedStrip(screen, leftStrip, model.Primary, leftStripFocused, chromeBlocked, SelectedStripOpts{
				Styles: styles, UserHomeDir: model.UserHomeDir, Painter: model.DiskUsage,
				DiskUsageDescendIntoMountPoints: model.DiskUsageDescendIntoMountPoints, DiskUsageGoduIgnore: model.DiskUsageGoduIgnore,
				ShowSelectionSizeOnBottom: leftSelectionSizeOnStripBottom, ScrollbarStyle: model.PanelScrollbar,
				ScrollbarShowInactive: model.PanelScrollbarInactive, PanelFileListActive: primaryFileListFocus,
				ViMotionActive: viMotionStripActive(model, PrimaryPanel),
			})
		}
	}
	if inScope(SecondaryPanel) && layout.Secondary.Width > 0 && !showRightPreview {
		secondaryCtx := PanelContext{
			FolderColor: model.folderColorFor(model.Secondary),
			PanelID:     SecondaryPanel, FileListActive: secondaryFileListFocus, FindParked: model.FindParkedOn(SecondaryPanel), EntryCounts: model.PanelEntryCounts,
			CursorRowActive: secondaryFileListFocus && !model.LeaderMenu.Open, ChromeBlocked: chromeBlocked,
			ActivePanel: model.ActivePanel, OtherPanelPath: secondaryOtherPanelPath,
			HideInactivePanel: model.HideInactivePanel, SyncDriverPanelID: syncDriver, QuickViewDriverPanelID: quickViewDriver,
			SecondSlot:       model.SecondSlotPanel() == SecondaryPanel,
			SplitOrientation: model.SplitOrientation, SelectedBottomHint: secondarySelectedBottomHint,
			ShowSelectionSizeOnBottom: secondarySelectionSizeOnFileBottom,
			IsTransferTarget:          model.DestinationTargetSecondary,
			TransferTargetWarning:     model.DestinationTargetWarning,
			ViMotionActive:            viMotionActive(model, SecondaryPanel),
			CursorNameHintFallbackOut: cursorNameHintFallbackOut(secondaryFileListFocus, &cursorNameHintFallback),
			CursorNameHintPinnedOut:   model.CursorNameHintPinOutSecondary,
			QuickViewIndicator:        quickViewIndicatorActive && model.ActivePanel == SecondaryPanel,
			QuickViewIndicatorRight:   quickViewIndicatorRight,
			WorkingRowPath:            model.QuickViewSlowRowPath(SecondaryPanel),
		}
		if titlePath, endLabel, ok := model.quickViewDirOverlayTitleChrome(SecondaryPanel, model.Secondary.PathString()); ok {
			secondaryCtx.TitlePath = titlePath
			secondaryCtx.TitleEndLabel = endLabel
		}
		secondaryCtx.TitleHover, secondaryCtx.TitleHoverX = model.PanelTitleHover.at(SecondaryPanel)
		secondaryCtx.RowHover, secondaryCtx.RowHoverEntry = model.PanelRowHover.at(SecondaryPanel)
		otherNames, otherCursor, otherDir := otherPanelMatchNames(model, SecondaryPanel)
		dupCounts, dupCursor := duplicateMarks(model)
		drawPanel(screen, secondaryFile, model.PanelForFileListRender(SecondaryPanel),
			PanelStyleConfig{Styles: styles, ScrollbarStyle: model.PanelScrollbar},
			secondaryCtx,
			PanelDisplayConfig{
				ShowIcons: model.UseNerdfontIcons, UserHomeDir: model.UserHomeDir, VolumeInfo: model.PanelVolumeInfo,
				Painter: model.DiskUsage, DiskUsageDescendIntoMountPoints: model.DiskUsageDescendIntoMountPoints,
				DiskUsageGoduIgnore: model.DiskUsageGoduIgnore, ShowDiskUsage: model.showPanelDiskUsage(SecondaryPanel),
				JobMarks: model.JobPathMarks, PreviewPrefetchLoading: model.PreviewPrefetchLoading, PreviewPrefetchWarm: model.PreviewPrefetchWarm, PinnedPaths: pinnedPaths, OtherMatchNames: otherNames, OtherMatchCursorName: otherCursor, OtherMatchDir: otherDir, DuplicateCounts: dupCounts, DuplicateCursorHash: dupCursor, MetaColumns: model.MetaResults[SecondaryPanel],
				NarrowPanelsNameOnly: model.NarrowPanelsNameOnly, ScrollbarShowInactive: model.PanelScrollbarInactive,
				CarouselLayout: model.CarouselLayout, CarouselFilePreview: model.CarouselFilePreviewDraw,
			})
		painted = true
		if rightStrip.Height > 0 {
			rightStripFocused := model.ActivePanel == SecondaryPanel && model.ActiveSubFocus == SubFocusSelectedStrip
			drawBrowserSelectedStrip(screen, rightStrip, model.Secondary, rightStripFocused, chromeBlocked, SelectedStripOpts{
				Styles: styles, UserHomeDir: model.UserHomeDir, Painter: model.DiskUsage,
				DiskUsageDescendIntoMountPoints: model.DiskUsageDescendIntoMountPoints, DiskUsageGoduIgnore: model.DiskUsageGoduIgnore,
				ShowSelectionSizeOnBottom: rightSelectionSizeOnStripBottom, ScrollbarStyle: model.PanelScrollbar,
				ScrollbarShowInactive: model.PanelScrollbarInactive, PanelFileListActive: secondaryFileListFocus,
				ViMotionActive: viMotionStripActive(model, SecondaryPanel),
			})
		}
	}
	if painted {
		drawCursorNameHintScreenFallback(screen, layout, &cursorNameHintFallback, model.TerminalPanel.Visible)
	}
	return painted
}

// browserNavPanelPaintable holds the guards shared by the single-panel list-nav paints.
func browserNavPanelPaintable(layout Layout, model Model, panelID int) bool {
	return model.ViewMode == ViewBrowser && !layout.TooSmall && IsBrowserPanel(panelID)
}

// PaintBrowserListNavPanelOnly repaints one browser file-list column (and its selected strip
// when visible) without touching the rest of the frame. The other twin panel is repainted too when
// the match marks are on or both panels browse with the fileindex, since a listing change in
// panelID changes which of its rows are marked.
func PaintBrowserListNavPanelOnly(screen tcell.Screen, layout Layout, model Model, styles *theme.Theme, panelID int) bool {
	if !browserNavPanelPaintable(layout, model, panelID) {
		return false
	}
	return paintBrowserPanelsInScope(screen, layout, model, styles, func(id int) bool {
		return id == panelID || model.OtherPanelMatchMarks || bothPanelsBrowseIndex(model)
	})
}

// bothPanelsBrowseIndex reports whether a change in one twin panel's rows or cursor can change the
// other's duplicate marks: the other panel's rows carry hashes only when it browses with the
// fileindex, and the moved panel contributes counts and a cursor hash only when it does too.
func bothPanelsBrowseIndex(model Model) bool {
	return model.Primary.WithIndex && model.Secondary.WithIndex
}

// PaintBrowserCursorMovePanelOnly is PaintBrowserListNavPanelOnly for a cursor-only move: the
// other panel is repainted only when otherPanelMarksFollowCursor holds or both panels browse with the
// fileindex.
func PaintBrowserCursorMovePanelOnly(screen tcell.Screen, layout Layout, model Model, styles *theme.Theme, panelID int) bool {
	if !browserNavPanelPaintable(layout, model, panelID) {
		return false
	}
	otherRect := layout.Primary
	if panelID == PrimaryPanel {
		otherRect = layout.Secondary
	}
	// the stamp marks follow the cursor row's hash, which the other panel's rows may share
	otherNeeded := otherPanelMarksFollowCursor(model, panelID, PanelListRows(otherRect)) || bothPanelsBrowseIndex(model)
	return paintBrowserPanelsInScope(screen, layout, model, styles, func(id int) bool { return id == panelID || otherNeeded })
}
