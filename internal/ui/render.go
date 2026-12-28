package ui

import (
	"path/filepath"
	"time"

	"github.com/gdamore/tcell/v3"
	comparepkg "github.com/paranoidi/paras-commander/internal/compare"
	"github.com/paranoidi/paras-commander/internal/panel"
	"github.com/paranoidi/paras-commander/internal/panelcarousel"
	"github.com/paranoidi/paras-commander/internal/primitive"
	"github.com/paranoidi/paras-commander/internal/theme"
	"github.com/paranoidi/paras-commander/internal/ui/dialog"
	"github.com/paranoidi/paras-commander/internal/ui/dialog/dlg"
	"github.com/paranoidi/paras-commander/internal/ui/geom"
	"github.com/paranoidi/paras-commander/internal/ui/menu"
	"github.com/paranoidi/paras-commander/internal/uiscrollbar"

	"github.com/paranoidi/paras-commander/internal/tcellshim"
)

const (
	PrimaryPanel = iota
	SecondaryPanel
)

func dialogRenderContext(model Model, styles *theme.Theme) dialog.DialogRenderContext {
	return dialog.DialogRenderContext{
		Styles:         styles,
		UserHomeDir:    model.UserHomeDir,
		ShowIcons:      model.UseNerdfontIcons,
		IconLead:       DialogListIconLeadingWidth(model.UseNerdfontIcons),
		ScrollbarStyle: model.PanelScrollbar,
	}
}

// SubFocus areas within the active browser column (file list vs selected strip),
// or keyboard focus on the inactive-column file preview when it is open.
const (
	SubFocusFileList = iota
	SubFocusSelectedStrip
	// SubFocusInactivePreview is only used while FilePreview is open (inactive column shows preview).
	SubFocusInactivePreview
)

// MetaLayoutGuess is a column's expected layout, taken from its last measured values, so a run
// does not move the listing as the same kind of values arrive: Width is a floor on the drawn width
// until every cell resolved, RightAlign the alignment until the first value arrives.
type MetaLayoutGuess struct {
	Width      int
	RightAlign bool
}

// MetaColumnState is one active meta column on a panel.
type MetaColumnState struct {
	EntryName   string
	ColumnTitle string
	Order       int
	Results     map[string]string // abs path → raw stdout
	// Pending is the raw value a Results cell holds while its command is still in flight (the
	// theme's meta-running icon). Layout ignores such cells when deciding column alignment so the
	// header does not shift once real values replace them.
	Pending string
	// PendingCount is the number of Results cells still equal to Pending (dispatched but not yet
	// resolved). Kept in sync by the meta handler (runForPanel sets it when marking cells running,
	// applyWakeResult decrements it as each one resolves) so ColumnResolved is an O(1) check
	// instead of a full scan of Results on every call.
	PendingCount int
	// PendingHidden paints Pending cells blank until the meta handler's reveal timer clears it
	// (or never, when the pending marker delay is -1). Results still hold the marker, so sort,
	// filters and PendingCount are unaffected. The zero value shows the marker.
	PendingHidden bool
	// Alerts are the column's warn and critical rules, evaluated on the raw Results values.
	Alerts panel.MetaAlerts
	// ResultsGen is bumped by whoever mutates Results or Pending (the meta handler). It must only
	// grow over the column's lifetime.
	ResultsGen uint64
	// LayoutGen is the ResultsGen the meta handler last published: the drawn cells, width and
	// alignment stay those of that generation until it publishes again, while Results keep
	// feeding sort and filters. 0 means unmanaged: never cached, so a column built as a literal
	// always lays out its current Results.
	LayoutGen uint64
	// Guess is what a running column expects its values to look like (zero: nothing to go on).
	Guess MetaLayoutGuess
	// layoutCache is the layout LayoutMetaColumns last computed for LayoutGen. It is replaced,
	// never mutated, and only touched on the event loop; a copy of the column that misses it
	// simply recomputes.
	layoutCache *metaCellsCache
}

// MetaColumnByName finds the column with the given EntryName in cols. Shared by every lookup
// that scans a panel's active meta columns by name (sort-value resolution, resolved-count checks).
func MetaColumnByName(cols []MetaColumnState, name string) (*MetaColumnState, bool) {
	for i := range cols {
		if cols[i].EntryName == name {
			return &cols[i], true
		}
	}
	return nil, false
}

// MetaMatchData builds the panel.GroupSelectMeta for meta-aware pattern matching (group
// select/unselect, the Filter dialog) from a panel's active meta columns. include gates whether
// meta values are consulted at all; only sets GroupSelectMeta.OnlyMeta. Shared by
// App.groupSelectMeta and the Filter dialog handler so both stay in sync.
func MetaMatchData(cols []MetaColumnState, include, only bool) panel.GroupSelectMeta {
	var meta panel.GroupSelectMeta
	if include && len(cols) > 0 {
		for _, col := range cols {
			if col.Results != nil {
				meta.Cols = append(meta.Cols, col.Results)
			}
		}
		meta.OnlyMeta = only
	}
	return meta
}

// Model is the renderable subset of application state.
type Model struct {
	Primary        panel.State
	Secondary      panel.State
	ActivePanel    int
	ActiveSubFocus int // SubFocus*; applies to ActivePanel when ViewBrowser.
	// ViMotionMode gates vi-style hjkl/leader-letter navigation and highlights the
	// active panel's border (see PanelContext.ViMotionActive).
	ViMotionMode bool
	// SplitOrientation selects side-by-side (SplitHorizontal) or stacked (SplitVertical) twin panes.
	SplitOrientation SplitOrientation
	// HideInactivePanel gives the active column full width and hides the inactive twin panel.
	HideInactivePanel bool
	// Tabs is each file panel's tab bar (App.syncTabBar); TabLabels mirrors ui.tab_labels.
	Tabs      [2]TabBar
	TabLabels bool
	// SwapPanes is the user's preference (panel.swap-panes): Secondary in the first visual slot
	// (left/top), Primary in the second. It is not the drawn order while a carousel quick view
	// forces its own; read EffectiveSwapPanes for what is drawn.
	SwapPanes bool
	// CarouselQuickViewOrdering is true while [carousel].autohide_inactive_panel is on and the
	// hide-inactive-panel override is not set. Together with QuickViewEnabled, QuickViewPanel
	// and the panels' CarouselMode it makes QuickViewForcesSlotOrder true.
	CarouselQuickViewOrdering bool
	// SyncFollowEnabled gates latched panel sync. When true, SyncFollowPanel
	// (PrimaryPanel or SecondaryPanel) names the driver whose caret moves auto-load
	// the highlighted directory into the inactive panel.
	SyncFollowEnabled bool
	SyncFollowPanel   int
	// DestinationTargetPrimary / DestinationTargetSecondary mark a panel as the resolved
	// Copy/Move/Flatten/Duplicate destination (green border), updated on the debounced destination
	// path validation tick (see App.updateDestinationTargetPanels).
	DestinationTargetPrimary   bool
	DestinationTargetSecondary bool
	// DestinationTargetWarning paints the destination with the warning target styles
	// (Move/Flatten) instead of the plain target styles (Copy).
	DestinationTargetWarning bool
	// SelectedPanelMaxRows caps visible rows in the selected strip when unfocused (0 = use app default).
	SelectedPanelMaxRows int
	// SelectedPanelActivePercent is strip height share when focused (side-by-side) or width share (stacked).
	SelectedPanelActivePercent int
	ViewMode                   ViewMode
	JobsView                   JobsViewState
	JobsList                   []JobEntry
	// JobPathMarks is the browser file-list job icon snapshot (progress fields omitted).
	JobPathMarks []JobPathMark
	// PreviewPrefetchLoading lists absolute paths currently being decoded/thumbnailed by prefetch.
	PreviewPrefetchLoading map[string]struct{}
	// PreviewPrefetchWarm lists absolute paths whose prefetch cache is currently warm, within the
	// same bounded window SchedulePrefetchFromActivePanel schedules — used only to tint image/video
	// file icons bright magenta (warm) vs standard magenta (cold) as a prefetch debugging aid.
	PreviewPrefetchWarm map[string]struct{}
	// JobsOpsWindow is the selected job's Operations rows the pane draws (jobs.Handler.RefreshOpsWindow).
	JobsOpsWindow JobsOpsWindow
	// JobsResultFilterDialog is the jobs view Operations result picker.
	JobsResultFilterDialog dialog.JobsResultFilterDialogState
	// JobsFilterCaseInsensitive mirrors [filter].case_insensitive for the Operations fuzzy filter.
	JobsFilterCaseInsensitive bool
	CommandsView              CommandsViewState
	CommandsList              []CommandRunEntry
	// CommandsDisplay is a mutex-backed snapshot refreshed in App.render for ViewCommands (avoids races with worker updates).
	CommandsDisplay     []CommandRunEntry
	MessagesView        MessagesViewState
	MessageLog          []MessageLogEntry
	CompareView         CompareViewState
	CompareSnapshot     comparepkg.Snapshot
	CompareMergeDialog  dialog.CompareMergeDialogState
	CompareFilterDialog dialog.CompareFilterDialogState
	DedupView           DedupViewState
	DedupSnapshot       comparepkg.DedupSnapshot
	DedupList           []DedupRow
	DedupCopiesList     []DedupRow
	UniqueView          UniqueViewState
	UniqueList          []UniqueRow
	CopiesView          CopiesViewState
	// HideMenuBar mirrors !ui.show_menu_bar: when true, the top menu row is omitted and panels extend upward.
	HideMenuBar bool
	// UseNerdfontIcons mirrors ui.use_nerdfont_icons (when false, forces ASCII markers in dialogs and hides file icons).
	UseNerdfontIcons bool
	// CarouselLayout mirrors [carousel].split and [carousel].show_size.
	CarouselLayout panelcarousel.Layout
	// PanelZoomEnabled mirrors effective zoom for layout (saved [ui.zoom].active_panel plus optional
	// runtime-only override in App.render), suppressed while quick view / file preview uses the split,
	// and suppressed when the active panel's file-name column at an even split is at least
	// [ui.zoom].max_name_width (> 0) or holds every visible name.
	// Carousel view on the active panel always enables zoom (ignores preference, override, and name-width gate).
	// Layout uses it only in the file browser; see PanelZoomSplitsColumns.
	PanelZoomEnabled bool
	// PanelZoomActivePercent / PanelZoomInactivePercent mirror [ui] panel_zoom_* (sum 100 when zoom enabled).
	PanelZoomActivePercent   int
	PanelZoomInactivePercent int
	// NarrowPanelsNameOnly mirrors ui.narrow_panels_name_only (narrow panels may hide trailing listing columns).
	NarrowPanelsNameOnly bool
	// PanelVolumeInfo mirrors ui.volume_info (panel title free-space label mode).
	PanelVolumeInfo string
	// OtherPanelMatchMarks mirrors ui.other_panel_match_marks (inactive panel marks names present in the active panel).
	OtherPanelMatchMarks bool
	// PanelEntryCounts mirrors ui.panel_entry_counts (file/folder count on the panel bottom border).
	PanelEntryCounts bool
	// PanelScrollbar mirrors [ui.scroll].scrollbar (none, thumb, bar).
	PanelScrollbar uiscrollbar.Style
	// PanelScrollbarInactive mirrors [ui.scroll].scrollbar_inactive.
	PanelScrollbarInactive bool
	// JobsThroughputChartEnabled mirrors [jobs].throughput_chart_enabled (strip + graph off when false).
	JobsThroughputChartEnabled bool
	// JobsOpsBottom draws the jobs view Operations pane across the full width under Queue and
	// Details ([jobs].operations_layout = "bottom"; jobs.toggle-operations-layout flips it for
	// the session).
	JobsOpsBottom bool
	// JobsOpsNewestLast lists the Operations rows oldest first, newest at the bottom
	// ([jobs].operations_order = "newest_last").
	JobsOpsNewestLast bool
	// JobsTransferRateLimitBPS is the global transfer rate limit in bytes/sec (session-only,
	// not persisted); 0 means unlimited and shows nothing on the Queue panel border.
	JobsTransferRateLimitBPS int64
	// FolderColor looks up the Nemo-compatible colour of a local directory path (in-memory, nil = none).
	FolderColor func(path, icon string) (tcell.Color, bool)
	// UserHomeDir is pathloc.Clean(os.UserHomeDir()); empty skips ~ substitution in panel titles.
	UserHomeDir string
	// PanelTitleHover is the mouse pointer on a browser panel's title row (set by App on motion).
	PanelTitleHover PanelTitleHover
	// PanelRowHover is the file list entry under the mouse pointer (set by App each render),
	// painted in the inactive panel cursor style without moving the cursor.
	PanelRowHover PanelRowHover
	// DialogButtonHover is the top-most dialog's button under the mouse pointer (set by App each
	// render), painted in the focused button style without moving focus.
	DialogButtonHover dlg.ButtonHover
	// DialogListHover is the top-most dialog's list row under the mouse pointer (set by App each
	// render; zero width for none), drawn on the jobs.row.hover background.
	DialogListHover dlg.Rect
	// MenuBarHover is the menu title under the mouse pointer (set by App each render), drawn in
	// the open menu's title style.
	MenuBarHover MenuHover
	// StatusCommandsHover is the mouse pointer on the status-command area (set by App each
	// render), drawn in the open menu's title style.
	StatusCommandsHover bool
	// AuxListHover is the row under the mouse pointer in the open Jobs, Commands, Messages, Compare or Duplicates list
	// (set by App each render), drawn in jobs.row.hover unless it is the cursor row.
	AuxListHover ListRowHover
	// FooterHover is the footer entry under the mouse pointer (set by App each render), drawn in
	// footer.hover.
	FooterHover FooterHover
	// CursorNameHintPinOutPrimary / CursorNameHintPinOutSecondary are set by App for one paint
	// and point at live panel.State.CursorNameHintPinned fields (not the Model snapshot copy).
	CursorNameHintPinOutPrimary   *string
	CursorNameHintPinOutSecondary *string
	// DiskUsageShown enables proportional disk-usage bars after the user starts a scan.
	DiskUsageShown bool
	// DiskUsagePanelID stores the panel (PrimaryPanel/SecondaryPanel) that initiated the current disk usage scan (pending tint only).
	DiskUsagePanelID int
	// DiskUsageScanOrigin / DiskUsageScanRoots define the active scan scope (origin listing + queued child roots).
	// Bars and idle disk-total sort apply on either panel while its cwd is in this scope.
	DiskUsageScanOrigin string
	DiskUsageScanRoots  []string
	// DiskUsage provides cached sizes (nil disables painting even when DiskUsageShown is true).
	DiskUsage DiskUsagePainter
	// DiskUsageDescendIntoMountPoints mirrors config [disk_usage].descend_into_mount_points (cross-mount subtree scans).
	DiskUsageDescendIntoMountPoints bool
	// DiskUsageGoduIgnore is optional basename ignore (~/.goduignore); nil if unavailable.
	DiskUsageGoduIgnore func(string) bool
	// MenuBarActivitySpinner requests the busy spinner icon at the menu-bar trailing edge (set by App.render).
	MenuBarActivitySpinner bool
	// SpinPhase advances while the menu-bar activity spinner animates (braille icon sequence).
	SpinPhase uint8
	Menu      menu.State
	// CopiesTooltip lists the other indexed copies of the active panel's cursor file (see CopiesTooltip).
	CopiesTooltip           CopiesTooltip
	MenuDefinitions         []menu.Definition
	ThemeDialog             dialog.ThemeDialogState
	ConfigDialog            dialog.ConfigDialogState
	PreviewSettingsDialog   dialog.PreviewSettingsDialogState
	DebounceCalibrateDialog dialog.DebounceCalibrateDialogState
	KeyTestDialog           dialog.KeyTestDialogState
	WelcomeDialog           dialog.WelcomeDialogState
	// WelcomeHelpKey and WelcomeMenuKey are the labels of the keys bound to help and the menu, shown
	// in the welcome screen's text.
	WelcomeHelpKey, WelcomeMenuKey string
	SortDialog                     dialog.SortDialogState
	StatusCommandsDialog           dialog.StatusCommandsDialogState
	GroupSelect                    dialog.GroupSelectState
	FilterDialog                   dialog.FilterDialogState
	PathPicker                     dialog.PathPickerState
	HistoryDialog                  dialog.HistoryDialogState
	SFTPConnectDialog              dialog.SFTPConnectDialogState
	FindDialog                     dialog.FindDialogState
	IndexFindDialog                dialog.IndexFindDialogState
	JumpDialog                     dialog.JumpDialogState
	IndexTagsDialog                dialog.IndexTagsDialogState
	IndexTagBrowseDialog           dialog.IndexTagBrowseDialogState
	IndexTagManageDialog           dialog.IndexTagManageDialogState
	FindRelocate                   dialog.FindRelocateState
	// PinnedItems is the ad-hoc, session-only pin list (most-recently-pinned first),
	// shared by the main panel, Find dialog, Compare view, and Dedup view. Never persisted.
	PinnedItems   []PinnedItem
	PinDialog     dialog.PinDialogState
	ColumnsDialog dialog.ColumnsDialogState
	LeaderMenu    LeaderMenuState
	// MetaResults holds per-panel active meta columns (nil/empty = meta not active).
	MetaResults [2][]MetaColumnState
	// FilePreview is the live inactive-panel preview state (mutate only under App.commandsMu).
	FilePreview FilePreviewState
	// FilePreviewDraw is a snapshot copied in App.render before ui.Render (no locks in ui).
	FilePreviewDraw FilePreviewState
	// CarouselFilePreview is the live carousel child-column file preview (mutate only under App.commandsMu).
	CarouselFilePreview FilePreviewState
	// CarouselFilePreviewDraw is a snapshot copied in App.render before ui.Render.
	CarouselFilePreviewDraw FilePreviewState
	// QuickViewEnabled is true while Shift+F3 / menu "Quick view" is latched for QuickViewPanel.
	QuickViewEnabled bool
	// QuickViewPanel is the driver panel (PrimaryPanel or SecondaryPanel) when QuickViewEnabled, else -1.
	QuickViewPanel int
	// QuickViewDirOverlay holds a transient directory listing for quick-view directory preview (paint only).
	QuickViewDirOverlay panel.State
	// DedupPanel is the file-list panel under the dedup view's Copies pane (Dirs view).
	DedupPanel panel.State
	// DedupPanelID is DedupPanel's panel registry ID (internal/app), or 0 while it is not open.
	// 0 is never an overlay's ID: it is PrimaryPanel, which is never closed.
	DedupPanelID int
	// CopiesPanel is the file-list panel beside the Other copies view's list.
	CopiesPanel panel.State
	// CopiesPanelID is CopiesPanel's panel registry ID (internal/app), or 0 while it is not open.
	CopiesPanelID int
	// QuickViewDirOverlayActive is true when QuickViewDirOverlay should replace the inactive file list.
	QuickViewDirOverlayActive bool
	// QuickViewDirOverlayPanelID is PrimaryPanel or SecondaryPanel for the inactive column, or -1 when inactive.
	QuickViewDirOverlayPanelID int
	// QuickViewDirOverlayID is QuickViewDirOverlay's panel registry ID (internal/app), or 0 while
	// the overlay is not open (see DedupPanelID).
	QuickViewDirOverlayID int
	// QuickViewSlowPath is the driver-panel entry whose quick-view preview (file preview or
	// directory overlay) has been loading longer than panel.LoadingIndicatorDelay; set by the
	// preview handler's slow-indicator timer. QuickViewSlowRowPath gates it on the load still
	// being in flight, so it never needs explicit clearing when the preview lands.
	QuickViewSlowPath string
	// FullscreenFilePreview is the full-screen file view state (mutate only under App.commandsMu).
	FullscreenFilePreview FilePreviewState
	// FullscreenFilePreviewDraw is a snapshot for ViewFilePreview rendering.
	FullscreenFilePreviewDraw FilePreviewState
	// FullscreenFilePreviewSearchField is the "/" query editor while Search.Editing is true.
	FullscreenFilePreviewSearchField dialog.FileDialogField
	// FullscreenFilePreviewRaw is true while preview.toggle-raw has switched the fullscreen
	// preview to the file as it is instead of its git diff or rendered markdown. Reset to false
	// whenever a new fullscreen preview opens. Only affects the fullscreen target: quick view
	// and carousel previews always show the diff or rendered markdown.
	FullscreenFilePreviewRaw bool
	// FullscreenFilePreviewRawFromDiff is true while FullscreenFilePreviewRaw was entered from a
	// git diff, so preview.toggle-raw offers the diff back rather than rendered markdown.
	FullscreenFilePreviewRawFromDiff bool
	// FilePreviewThemePicker is the inline theme list on the right side of F3 preview.
	FilePreviewThemePicker dialog.FilePreviewThemePickerState
	HelpView               dialog.HelpViewState
	IconLegendDialog       dialog.IconLegendDialogState
	FileDialog             dialog.FileDialogState
	TransferDialog         dialog.TransferDialogState
	FlattenDialog          dialog.FlattenDialogState
	ConflictDialog         dialog.ConflictDialogState
	HostKeyDialog          dialog.HostKeyDialogState
	ArchivePasswordDialog  dialog.ArchivePasswordDialogState
	QuitConfirm            dialog.QuitConfirmState
	DedupEmptyDirsConfirm  dialog.DedupEmptyDirsConfirmState
	DedupKeepConfirm       dialog.DedupKeepConfirmState
	UndoConfirm            dialog.UndoConfirmState
	OpenFilesConfirm       dialog.OpenFilesConfirmState
	DiskUsagePrompt        dialog.DiskUsagePromptState
	VideoThumbsDialog      dialog.VideoThumbsDialogState
	StashRestoreDialog     dialog.StashRestoreDialogState
	CompareSelection       dialog.CompareSelectionDialogState
	MessageDialog          dialog.MessageDialogState
	DedupProgressDialog    dialog.DedupProgressDialogState
	DedupReturnDialog      dialog.DedupReturnDialogState
	CommandOutputDialog    dialog.CommandOutputDialogState
	Message                string
	MessageUrgency         MessageUrgency
	// MessageSweepStart is when Message started its sweep-in; zero paints it fully.
	MessageSweepStart time.Time
	FooterKeys        []menu.FunctionKey
	// MenuBarPermission is Unix mode text for the active panel cursor row (e.g. "drwxr-xr-x"); empty when none.
	MenuBarPermission string
	// StatusCommands are the shown status commands' latest output lines (status.toml), in
	// show order with empty outputs dropped, drawn at the top-left of the menu bar
	// (layout.StatusCmd). Empty when none are shown or none has output yet.
	StatusCommands []StatusCommandSegment
	// MenuBarJobsAttention is the core jobs/conflict label (e.g. "! 1"); the menu bar pads it with
	// spaces on both sides for themed backgrounds and separates it from the activity spinner.
	MenuBarJobsAttention string
	// MenuBarJobs is the jobs queue + progress snapshot for the menu-bar gap (App.render).
	MenuBarJobs MenuBarJobsStrip
	// TerminalPanel is the embedded terminal panel strip state (above the footer, browser view only).
	TerminalPanel TerminalPanelState
}

// PrimaryModal identifies which exclusive modal occupies the primary dialog layer (see package dialog).

// PrimaryModal returns the active primary modal, in the same priority order as Render.
func (m *Model) PrimaryModal() dialog.PrimaryModal {
	switch {
	case m.ThemeDialog.Open:
		return dialog.PrimaryModalTheme
	case m.ConflictDialog.Open:
		return dialog.PrimaryModalConflict
	case m.TransferDialog.Open:
		return dialog.PrimaryModalTransfer
	case m.FlattenDialog.Open:
		return dialog.PrimaryModalFlatten
	case m.QuitConfirm.Open:
		return dialog.PrimaryModalQuit
	case m.DedupEmptyDirsConfirm.Open:
		return dialog.PrimaryModalDedupEmptyDirs
	case m.DedupKeepConfirm.Open:
		return dialog.PrimaryModalDedupKeep
	case m.UndoConfirm.Open:
		return dialog.PrimaryModalUndo
	case m.OpenFilesConfirm.Open:
		return dialog.PrimaryModalOpenFiles
	case m.DiskUsagePrompt.Open:
		return dialog.PrimaryModalDiskUsagePrompt
	case m.VideoThumbsDialog.Open:
		return dialog.PrimaryModalVideoThumbs
	case m.FindRelocate.Open:
		return dialog.PrimaryModalFindRelocate
	default:
		return dialog.PrimaryModalNone
	}
}

// AnyModalOpen reports whether any exclusive modal or standalone dialog overlay is
// open (primary modal layer or an individual dialog). Single source of truth for
// "a dialog owns the keyboard" checks.
func (m *Model) AnyModalOpen() bool {
	return m.PrimaryModal() != dialog.PrimaryModalNone ||
		m.SortDialog.Open || m.StatusCommandsDialog.Open || m.ConfigDialog.Open || m.PreviewSettingsDialog.Open || m.GroupSelect.Open || m.FilterDialog.Open ||
		m.FileDialog.Open || m.SFTPConnectDialog.Open || m.PathPicker.Open || m.HistoryDialog.Open ||
		m.FindDialog.Open || m.JumpDialog.Open || m.IndexFindDialog.Open || m.IndexTagsDialog.Open || m.IndexTagBrowseDialog.Open || m.IndexTagManageDialog.Open || m.ColumnsDialog.Open || m.LeaderMenu.Open || m.CompareMergeDialog.Open || m.PinDialog.Open ||
		m.DebounceCalibrateDialog.Open || m.KeyTestDialog.Open || m.WelcomeDialog.Open
}

// FindParkedOn reports whether Find or Find in index is parked (hidden, state kept) from panelID.
func (m *Model) FindParkedOn(panelID int) bool {
	return (m.FindDialog.Parked && m.FindDialog.PanelID == panelID) ||
		(m.IndexFindDialog.Parked && m.IndexFindDialog.PanelID == panelID)
}

// FirstSlotPanel is the panel identity drawn in the first visual slot (left/top); SecondSlotPanel
// the one in the second (right/bottom). ui.open-primary and ui.open-secondary target these slots.
func (m *Model) FirstSlotPanel() int {
	if m.EffectiveSwapPanes() {
		return SecondaryPanel
	}
	return PrimaryPanel
}

// QuickViewForcesSlotOrder reports whether quick view is driven from a carousel panel whose
// inactive twin carousel autohide would otherwise hide; the preview then always takes the second
// (right/bottom) slot, so the driver is drawn first.
func (m *Model) QuickViewForcesSlotOrder() bool {
	if !m.QuickViewEnabled || !m.CarouselQuickViewOrdering {
		return false
	}
	switch m.QuickViewPanel {
	case PrimaryPanel:
		return m.Primary.CarouselMode
	case SecondaryPanel:
		return m.Secondary.CarouselMode
	}
	return false
}

// EffectiveSwapPanes reports whether Secondary is drawn in the first visual slot: the user's
// SwapPanes preference, except that a forced quick-view order puts the driver first so the
// preview lands in the second slot. Layout, slot lookups and Compare's left column use this.
func (m *Model) EffectiveSwapPanes() bool {
	if m.QuickViewForcesSlotOrder() {
		return m.QuickViewPanel == SecondaryPanel
	}
	return m.SwapPanes
}

// SecondSlotPanel is the panel identity drawn in the second visual slot (right/bottom).
func (m *Model) SecondSlotPanel() int {
	return PrimaryPanel + SecondaryPanel - m.FirstSlotPanel()
}

// SyncDriverPanelID returns the PrimaryPanel/SecondaryPanel id that drives latched panel sync,
// or -1 when sync is disabled. The result is intended for renderers that need a sentinel
// they can compare against the panel they are about to draw.
func (m *Model) SyncDriverPanelID() int {
	if !m.SyncFollowEnabled {
		return -1
	}
	if !IsBrowserPanel(m.SyncFollowPanel) {
		return -1
	}
	return m.SyncFollowPanel
}

// showPanelDiskUsage is true when proportional disk-usage bars apply to panelID's listing.
func (m *Model) showPanelDiskUsage(panelID int) bool {
	if !m.DiskUsageShown || m.DiskUsage == nil {
		return false
	}
	listingPath := ""
	switch panelID {
	case PrimaryPanel:
		listingPath = m.Primary.PathString()
	case SecondaryPanel:
		listingPath = m.Secondary.PathString()
	default:
		return false
	}
	return panel.ListingPathInDiskUsageScanScope(listingPath, m.DiskUsageScanOrigin, m.DiskUsageScanRoots)
}

// quickViewDriverPanel resolves the latched quick-view driver panel.
func (m *Model) quickViewDriverPanel() int {
	if !m.QuickViewEnabled {
		return -1
	}
	if IsBrowserPanel(m.QuickViewPanel) {
		return m.QuickViewPanel
	}
	if IsBrowserPanel(m.ActivePanel) {
		return m.ActivePanel
	}
	return -1
}

// renderSubFocus returns ActiveSubFocus for focus styling, or -1 while the
// embedded terminal panel owns keyboard focus (panels then render inactive).
func (m *Model) renderSubFocus() int {
	if m.TerminalPanel.Visible && m.TerminalPanel.Focused {
		return -1
	}
	return m.ActiveSubFocus
}

// QuickViewDisplayActive is true when the inactive column should show quick-view preview.
func (m *Model) QuickViewDisplayActive() bool {
	if !m.QuickViewEnabled {
		return false
	}
	driver := m.quickViewDriverPanel()
	return driver >= 0 && m.ActivePanel == driver
}

// QuickViewDriverPanelID returns the PrimaryPanel/SecondaryPanel id that shows the quick-view
// bottom indicator while quick view is latched, or -1 when disabled.
func (m *Model) QuickViewDriverPanelID() int {
	return m.quickViewDriverPanel()
}

// InactiveColumnShowsFilePreview reports whether the inactive twin column should paint
// file-preview chrome instead of a file listing. During quick-view file preview the
// inactive column stays on preview even when preview state is briefly closed (e.g. between
// pause/resume), avoiding a one-frame file-panel title with volume stats that flickers
// before the filename label.
func (m *Model) InactiveColumnShowsFilePreview(inactivePanelID int) bool {
	if m.HideInactivePanel {
		return false
	}
	if m.QuickViewDisplayActive() && !m.QuickViewDirOverlayActive {
		return true
	}
	return m.FilePreviewDraw.Open
}

// IsBrowserPanel reports whether id is one of the two browser columns (PrimaryPanel,
// SecondaryPanel) rather than a panel embedded in a view.
func IsBrowserPanel(id int) bool {
	return id == PrimaryPanel || id == SecondaryPanel
}

// FocusedPanelID is the file-list panel keys and file operations act on: a view's embedded panel
// while that view gives it focus (the dedup browse panel, the Find unique files destination, the
// Other copies panel), else the active browser column. Derived from view state, so it has no
// setter of its own.
func (m *Model) FocusedPanelID() int {
	id, _ := m.focusedPanel()
	return id
}

// focusedPanel is FocusedPanelID with that panel's state.
func (m *Model) focusedPanel() (int, *panel.State) {
	id := m.ActivePanel
	switch {
	case m.ViewMode == ViewDedup && m.DedupView.FocusPanel && m.DedupPanelID != 0:
		return m.DedupPanelID, &m.DedupPanel
	case m.ViewMode == ViewUnique && m.UniqueView.FocusPanel:
		id = m.inactivePanelID()
	case m.ViewMode == ViewCopies && m.CopiesView.FocusPanel && m.CopiesPanelID != 0:
		return m.CopiesPanelID, &m.CopiesPanel
	}
	if id == SecondaryPanel {
		return id, &m.Secondary
	}
	return id, &m.Primary
}

// EmbeddedPanelFocused reports whether a view's embedded file-list panel has focus.
func (m *Model) EmbeddedPanelFocused() bool {
	return m.FocusedPanelID() != m.ActivePanel
}

// FocusPanel makes panel id the focused one after a dialog navigated it: a browser column becomes
// the active column, unless a view's embedded panel has focus, which keeps it.
func (m *Model) FocusPanel(id int) {
	if !m.EmbeddedPanelFocused() && IsBrowserPanel(id) {
		m.ActivePanel = id
	}
}

// PanelMetaResults is panelID's active meta columns: nil for any panel but the two browser
// columns, which are the only ones meta columns run for.
func (m *Model) PanelMetaResults(panelID int) []MetaColumnState {
	if !IsBrowserPanel(panelID) {
		return nil
	}
	return m.MetaResults[panelID]
}

// ViewListsOwnFiles reports whether the open view lists its own files (Duplicates, Find unique
// files, Other copies), so the delete dialog writes its summary itself instead of reading a panel.
func (m *Model) ViewListsOwnFiles() bool {
	return m.ViewMode == ViewDedup || m.ViewMode == ViewUnique || m.ViewMode == ViewCopies
}

// FileListFocused reports whether a file-list panel has focus: the browser, or a view's embedded
// panel. Gates for file-list behaviour use it; gates for browser layout and chrome check ViewBrowser.
func (m *Model) FileListFocused() bool {
	return m.ViewMode == ViewBrowser || m.EmbeddedPanelFocused()
}

// inactivePanelID returns PrimaryPanel or SecondaryPanel for the inactive column.
func (m *Model) inactivePanelID() int {
	if m.ActivePanel == SecondaryPanel {
		return PrimaryPanel
	}
	return SecondaryPanel
}

// PanelForFileListRender returns the panel state to paint in the file list. During quick-view
// directory preview the inactive column uses QuickViewDirOverlay; real Left/Right paths stay
// unchanged for cross-panel open indicators and for restore when quick view is turned off.
func (m *Model) PanelForFileListRender(panelID int) panel.State {
	if m.QuickViewDisplayActive() && m.QuickViewDirOverlayActive && panelID == m.QuickViewDirOverlayPanelID {
		ov := m.QuickViewDirOverlay
		// Paint-only listing: Tab does not activate it, so there is no cursor row to show.
		ov.Cursor = -1
		return ov
	}
	switch panelID {
	case PrimaryPanel:
		return m.Primary
	case SecondaryPanel:
		return m.Secondary
	default:
		return panel.State{}
	}
}

// QuickViewSlowRowPath returns the path of panelID's row that should carry the working
// (icons.working) indicator because its quick-view preview is still loading past
// panel.LoadingIndicatorDelay, or "" when there is nothing slow to show on that panel. Only the
// quick-view driver panel (the active one) ever gets it; the indicator disappears by itself as
// soon as the directory overlay's listing or the file preview lands.
func (m *Model) QuickViewSlowRowPath(panelID int) string {
	if m.QuickViewSlowPath == "" || !m.QuickViewDisplayActive() || panelID != m.ActivePanel {
		return ""
	}
	if m.QuickViewDirOverlayActive {
		ov := &m.QuickViewDirOverlay
		if ov.ListingPending && ov.ListingPendingPath == m.QuickViewSlowPath {
			return m.QuickViewSlowPath
		}
		return ""
	}
	st := m.FilePreviewDraw
	if st.Open && st.Path == m.QuickViewSlowPath && st.Phase != FilePreviewPhaseDone {
		return m.QuickViewSlowPath
	}
	return ""
}

// quickViewDirOverlayTitleChrome returns left path + right basename for the inactive-column
// title while a quick-view directory overlay (or visual hold) is painted.
func (m *Model) quickViewDirOverlayTitleChrome(panelID int, ownPath string) (titlePath, endLabel string, ok bool) {
	if !m.QuickViewDisplayActive() {
		return "", "", false
	}
	var ovPath string
	switch {
	case m.QuickViewDirOverlayActive && panelID == m.QuickViewDirOverlayPanelID:
		// While a fresh overlay listing is still loading the body holds the previous directory's
		// rows (stale-while-revalidate), so the title must name the directory being loaded.
		ovPath = m.QuickViewDirOverlay.PathString()
		if m.QuickViewDirOverlay.ListingPending && m.QuickViewDirOverlay.ListingPendingPath != "" {
			ovPath = m.QuickViewDirOverlay.ListingPendingPath
		}
	default:
		return "", "", false
	}
	if base := filepath.Base(ovPath); base != "" && base != "." {
		endLabel = " " + base + " "
	}
	return ownPath, endLabel, true
}

// MenuHover names the menu bar title (Index) under the mouse pointer; Active is false off the
// titles.
type MenuHover struct {
	Active bool
	Index  int
}

// ListRowHover names the list row (Row, an index into the list's rows) under the mouse pointer;
// Active is false off the rows. Copies names the Duplicates view's Copies pane (false: the main
// tree); no other list reads it.
type ListRowHover struct {
	Active bool
	Row    int
	Copies bool
}

// FooterHover names the footer entry (Index into the drawn entries) under the mouse pointer and
// whether the pointer is on its Shift-alternative word (Shift); Active is false off the entries.
type FooterHover struct {
	Active bool
	Index  int
	Shift  bool
}

// PanelRowHover names the browser panel entry (visible entry index) under the mouse pointer.
type PanelRowHover struct {
	Active bool
	Panel  int
	Entry  int
}

// at returns whether the pointer is on an entry of panelID and that entry's index.
func (h PanelRowHover) at(panelID int) (bool, int) {
	if !h.Active || h.Panel != panelID {
		return false, -1
	}
	return true, h.Entry
}

// PanelTitleHover is the mouse pointer on a browser panel's title row.
type PanelTitleHover struct {
	Active bool
	Panel  int
	X      int
}

// at returns whether the pointer is on panelID's title row and its column there.
func (h PanelTitleHover) at(panelID int) (bool, int) {
	if !h.Active || h.Panel != panelID {
		return false, -1
	}
	return true, h.X
}

// PanelsChromeBlocked reports when file/jobs panel chrome should use panel.blocked.*
// styles because a menu or modal has taken focus. The leader menu (Esc built-in / F2 user menu)
// on its own is excluded: it docks above the footer without taking over navigation context, so the
// active/inactive panel distinction must stay visible underneath it. A leader menu opened over
// another modal (e.g. the find dialog's Find menu) keeps that modal's blocked chrome.
func (m *Model) PanelsChromeBlocked() bool {
	return m.Menu.Open || m.nonLeaderModalOpen()
}

// GroupSelectOverOutput reports the output-context group select, which stacks above the
// command-output dialog it was opened from (input and paint order both follow this).
func (m *Model) GroupSelectOverOutput() bool {
	return m.GroupSelect.Open && m.GroupSelect.Context == "output"
}

// DedupReturnSpec is the "kept results" dialog's spec, summarizing the active duplicate groups.
func DedupReturnSpec(model *Model) dlg.Spec {
	groups := DedupActiveGroups(model.DedupSnapshot, model.DedupView)
	var wasted int64
	for _, g := range groups {
		wasted += g.Size * int64(len(g.Files)-1)
	}
	return dialog.DedupReturnView(model.DedupReturnDialog, model.DedupSnapshot.Root.String(), len(groups), wasted, model.UserHomeDir)
}

// ModalDialogOpen reports modals that block normal navigation and hide the menu bar row.
func (m *Model) ModalDialogOpen() bool {
	return m.LeaderMenu.Open || m.nonLeaderModalOpen()
}

// nonLeaderModalOpen is ModalDialogOpen minus the leader menu.
func (m *Model) nonLeaderModalOpen() bool {
	if m.PrimaryModal() != dialog.PrimaryModalNone {
		return true
	}
	if m.SortDialog.Open || m.StatusCommandsDialog.Open || m.ConfigDialog.Open || m.PreviewSettingsDialog.Open || m.DebounceCalibrateDialog.Open || m.KeyTestDialog.Open || m.WelcomeDialog.Open || m.GroupSelect.Open || m.FilterDialog.Open || m.PathPicker.Open || m.HistoryDialog.Open || m.SFTPConnectDialog.Open || m.FindDialog.Open || m.JumpDialog.Open || m.IndexFindDialog.Open || m.IndexTagsDialog.Open || m.IndexTagBrowseDialog.Open || m.IndexTagManageDialog.Open || m.ColumnsDialog.Open || m.HelpView.Open || m.IconLegendDialog.Open || m.FileDialog.Open || m.HostKeyDialog.Open || m.ArchivePasswordDialog.Open || m.MessageDialog.Open || m.DedupProgressDialog.Open || m.DedupReturnDialog.Open || m.StashRestoreDialog.Open || m.CompareSelection.Open || m.CommandOutputDialog.Open || m.PinDialog.Open {
		return true
	}
	return false
}

// QuickFilterStartBlocked reports UI states where the quick filter must not open from a plain printable key
// in normal input mode (same modal/menu set as the legacy shouldStartFilter guard).
func (m *Model) QuickFilterStartBlocked() bool {
	if m.Menu.Open {
		return true
	}
	return m.MessageDialog.Open || m.PathPicker.Open || m.HistoryDialog.Open || m.SFTPConnectDialog.Open || m.FindDialog.Open || m.JumpDialog.Open || m.IndexFindDialog.Open || m.IndexTagsDialog.Open || m.IndexTagBrowseDialog.Open || m.IndexTagManageDialog.Open || m.PinDialog.Open ||
		m.ColumnsDialog.Open || m.ThemeDialog.Open || m.SortDialog.Open || m.StatusCommandsDialog.Open ||
		m.ConfigDialog.Open || m.PreviewSettingsDialog.Open || m.DebounceCalibrateDialog.Open || m.KeyTestDialog.Open || m.WelcomeDialog.Open || m.GroupSelect.Open || m.FilterDialog.Open || m.FileDialog.Open || m.HostKeyDialog.Open || m.ArchivePasswordDialog.Open ||
		m.TransferDialog.Open || m.FlattenDialog.Open || m.ConflictDialog.Open || m.QuitConfirm.Open || m.StashRestoreDialog.Open || m.CompareSelection.Open || m.LeaderMenu.Open ||
		m.CommandOutputDialog.Open || m.DedupProgressDialog.Open || m.DedupReturnDialog.Open || m.DedupEmptyDirsConfirm.Open || m.DedupKeepConfirm.Open || m.UndoConfirm.Open || m.OpenFilesConfirm.Open || m.DiskUsagePrompt.Open || m.VideoThumbsDialog.Open || m.FindRelocate.Open
}

// AuxiliaryViewDialogKeysBlocked reports transfer/conflict/quit dialogs plus the pulldown menu that block
// dedicated Jobs/Commands view keyboard handling. inputMode checks this only after earlier cases have ruled
// out other modals.
func (m *Model) AuxiliaryViewDialogKeysBlocked() bool {
	return m.TransferDialog.Open || m.FlattenDialog.Open || m.ConflictDialog.Open || m.QuitConfirm.Open || m.StashRestoreDialog.Open || m.CompareSelection.Open || m.DedupEmptyDirsConfirm.Open || m.DedupKeepConfirm.Open || m.UndoConfirm.Open || m.OpenFilesConfirm.Open || m.DiskUsagePrompt.Open || m.VideoThumbsDialog.Open || m.FindRelocate.Open || m.Menu.Open
}

// MenuBarLayoutReserved is true when the top row is reserved for the menu strip (config
// show_menu_bar and not the fullscreen file preview, which reclaims row 0 for the filename).
func (m *Model) MenuBarLayoutReserved() bool {
	return !m.HideMenuBar && m.ViewMode != ViewFilePreview
}

// MenuBarInteractive is true when menu labels and pulldown may be shown (blocked by modal dialogs
// and the fullscreen file preview, which has no pulldown menus).
func (m *Model) MenuBarInteractive() bool {
	return m.MenuBarLayoutReserved() && !m.ModalDialogOpen()
}

// statusCmdWidth returns the columns to reserve for model.StatusCommands at the
// top-left of the menu bar.
func statusCmdWidth(model Model, reserveMenu bool) int {
	if !reserveMenu {
		return 0
	}
	return StatusCommandWidth(model.StatusCommands)
}

// OverlayKind names a dialog overlay that also repaints on its own over the unchanged screen
// (App.paintOverlay). A dialog that gains such a partial repaint adds a kind here and records
// its area in drawModalOverlays; App.paintOverlay then guards it against ghosting.
type OverlayKind int

const (
	OverlayFind OverlayKind = iota
	OverlayFile
	OverlayJump
	overlayKindCount
)

// RenderedOverlays are the areas a full render painted for each OverlayKind (zero when not
// drawn).
type RenderedOverlays [overlayKindCount]dialog.PaintedArea

// Render paints model into the screen's logical cell buffer. The caller must invoke
// screen.Show() (or screen.Sync()) to flush to the terminal.
func Render(screen tcell.Screen, model Model, styles *theme.Theme) (out RenderedOverlays) {
	width, height := screen.Size()
	// Fullscreen file preview hides the menu entirely and reclaims its row (filename sits there, borderless).
	reserveMenu := model.MenuBarLayoutReserved()
	// Full-screen views reclaim the terminal strip (must match App.terminalLayoutRows).
	terminalRows := 0
	if model.TerminalPanel.Visible && model.ViewMode == ViewBrowser {
		terminalRows = model.TerminalPanel.Rows
	}
	primaryTabs, secondaryTabs := model.TabRows()
	layout := geom.CalculateLayoutWithOrientation(geom.LayoutInput{
		Width:       width,
		Height:      height,
		ShowMenuBar: reserveMenu,
		Split: PanelPaneSplit{
			Zoom:              PanelZoomSplitsColumns(model.ViewMode, model.PanelZoomEnabled),
			ActivePanel:       model.ActivePanel,
			ActivePercent:     model.PanelZoomActivePercent,
			InactivePercent:   model.PanelZoomInactivePercent,
			HideInactivePanel: LayoutHideInactivePanel(model.ViewMode, model.HideInactivePanel),
			SwapPanes:         model.ViewMode == ViewBrowser && model.EffectiveSwapPanes(),
		},
		Orientation:    model.SplitOrientation,
		TerminalRows:   terminalRows,
		StatusCmdWidth: statusCmdWidth(model, reserveMenu),
		PrimaryTabs:    primaryTabs,
		SecondaryTabs:  secondaryTabs,
	})
	_, backgroundBG, _ := tcellshim.StyleParts(styles.PanelInactiveSurface)
	primitive.Fill(screen, primitive.Rect{Width: width, Height: height}, ' ', tcell.StyleDefault.Background(backgroundBG))

	if layout.TooSmall {
		primitive.Text(screen, 0, 0, width, "Terminal too small", styles.MessageInfo)
		return out
	}

	menus := menu.ActiveDefinitions(model.MenuDefinitions)
	showMenuBarSpinner := model.MenuBarActivitySpinner
	if reserveMenu {
		pinCount := len(model.PinnedItems)
		if model.ModalDialogOpen() {
			drawMenuBarBlank(screen, layout.Menu, styles, model.MenuBarJobs, model.MenuBarJobsAttention, model.MenuBarPermission, showMenuBarSpinner, model.SpinPhase, pinCount)
		} else {
			drawMenuBar(screen, layout.Menu, model.Menu, model.MenuBarHover, menus, styles, model.MenuBarJobs, model.MenuBarJobsAttention, model.MenuBarPermission, showMenuBarSpinner, model.SpinPhase, pinCount)
		}
		if layout.StatusCmd.Width > 0 {
			drawMenuBarStatusCommands(screen, layout.StatusCmd, model.StatusCommands, styles, model.StatusCommandsHover)
		}
	}
	chromeBlocked := model.PanelsChromeBlocked()
	switch model.ViewMode {
	case ViewFilePreview:
		previewRect, pickerRect := fullscreenPreviewRects(layout, model)
		if model.FullscreenFilePreviewDraw.Search.Editing {
			if previewRect.Height > 0 {
				previewRect.Height--
			}
		}
		drawFilePreviewPanel(screen, previewRect, model.FullscreenFilePreviewDraw, styles, chromeBlocked, true, false, false, true, "", "", model.PanelScrollbar, -1, tcell.Style{})
		drawFullscreenPreviewSpinner(screen, layout, model, styles)
		if model.FullscreenFilePreviewDraw.Search.Editing && layout.Footer.Height > 0 {
			search := model.FullscreenFilePreviewDraw.Search
			noMatch := model.FullscreenFilePreviewSearchField.Value != "" && len(search.Matches) == 0
			drawFilePreviewSearchBar(screen, Rect{X: 0, Y: layout.Footer.Y - 1, Width: layout.Width, Height: 1},
				model.FullscreenFilePreviewSearchField, noMatch, styles)
		}
		if model.FilePreviewThemePicker.Open && pickerRect.Width > 0 {
			dialog.DrawFilePreviewThemePicker(screen, pickerRect, model.FilePreviewThemePicker, styles)
		}
	case ViewJobs:
		now := time.Now()
		drawJobsView(screen, layout, jobsViewRender{
			State:                  model.JobsView,
			Jobs:                   model.JobsList,
			OpsWindow:              model.JobsOpsWindow,
			UserHomeDir:            model.UserHomeDir,
			ThroughputChartEnabled: model.JobsThroughputChartEnabled,
			OpsBottom:              model.JobsOpsBottom,
			OpsNewestLast:          model.JobsOpsNewestLast,
			RateLimitBPS:           model.JobsTransferRateLimitBPS,
			ListHover:              model.AuxListHover,
		}, styles, now, chromeBlocked || model.JobsResultFilterDialog.Open)
		if model.JobsResultFilterDialog.Open {
			dialog.DrawJobsResultFilterDialog(screen, layout, model.JobsResultFilterDialog, styles)
		}
	case ViewCommands:
		cmdEntries := model.CommandsList
		if len(model.CommandsDisplay) > 0 {
			cmdEntries = model.CommandsDisplay
		}
		drawCommandsView(screen, layout, model.CommandsView, cmdEntries, styles, chromeBlocked, model.UserHomeDir, model.AuxListHover)
	case ViewCompare:
		filtered := comparepkg.FilteredRows(model.CompareSnapshot, model.CompareView.Filter, model.CompareView.IgnoreEmpty, model.CompareView.NameFilter)
		dimLeft, dimRight := compareDimmedSides(model.CompareFilterDialog)
		leftPanel, rightPanel := model.Primary, model.Secondary
		if model.CompareView.PanelID(false) == SecondaryPanel {
			leftPanel, rightPanel = rightPanel, leftPanel
		}
		drawCompareView(screen, layout, model.CompareView,
			compareViewData{Snap: model.CompareSnapshot, Rows: filtered, LeftPanel: leftPanel, RightPanel: rightPanel, RowMarks: withRangeAnchor(rowMarksResolver(model.PinnedItems, model.JobPathMarks), model.CompareView.RangeAnchor), DimLeft: dimLeft, DimRight: dimRight, Hover: model.AuxListHover},
			styles, chromeBlocked, model.UserHomeDir, model.SplitOrientation)
		if model.CompareMergeDialog.Open {
			dialog.DrawCompareMergeDialog(screen, layout, model.CompareMergeDialog, styles, model.UserHomeDir)
		}
		if model.CompareFilterDialog.Open {
			dialog.DrawCompareFilterDialog(screen, layout, model.CompareFilterDialog, styles)
		}
	case ViewDedup:
		treeLayout := layout
		var stripRect Rect
		treeLayout.Primary, stripRect = DedupMainRects(layout.Primary, &model)
		drawDedupView(screen, treeLayout, model.DedupView, model.DedupSnapshot, model.DedupList, model.DedupCopiesList, styles, chromeBlocked, model.UserHomeDir, model.SplitOrientation, rowMarksResolver(model.PinnedItems, model.JobPathMarks), model.AuxListHover)
		drawDedupStrip(screen, stripRect, model, styles, chromeBlocked)
		drawDedupBrowsePanel(screen, layout, model, styles, chromeBlocked)
	case ViewUnique:
		drawUniqueView(screen, layout, model, styles, chromeBlocked)
	case ViewCopies:
		drawCopiesView(screen, layout, &model, styles, chromeBlocked)
	case ViewMessages:
		drawMessagesView(screen, layout, model.MessagesView, model.MessageLog, styles, chromeBlocked, model.SplitOrientation, model.AuxListHover)
	default:
		drawBrowserView(screen, layout, model, styles, chromeBlocked)
	}
	out = drawModalOverlays(screen, layout, model, menus, styles)
	dlg.DrawButtonHover(screen, model.DialogButtonHover, styles)
	dlg.DrawListRowHover(screen, model.DialogListHover, styles)
	// Caller must invoke screen.Show() or screen.Sync() so the terminal updates.
	return out
}

// browserPanelSide carries the primary/secondary-specific inputs to drawBrowserPanel; fields
// shared by both sides (styles, disk-usage source, sync/quick-view driver ids, ...) are read
// directly from the model/styles arguments instead of being duplicated per side.
type browserPanelSide struct {
	PanelID                    int
	ColumnWidth                int
	FileRect                   Rect
	StripRect                  Rect
	ShowPreview                bool
	FileListFocus              bool
	ChromeBlocked              bool
	OtherPanelPath             string
	SelectedBottomHint         bool
	SelectionSizeOnFileBottom  bool
	SelectionSizeOnStripBottom bool
	IsTransferTarget           bool
	ViMotionActive             bool
	CursorNameHintPinnedOut    *string
	// QuickViewIndicatorActive is true for the side currently driving quick view (the active
	// panel showing the file list while the other side shows the preview); see PanelContext.
	QuickViewIndicatorActive bool
	QuickViewIndicatorRight  bool
}

// quickViewIndicatorSide reports whether quick view is currently displaying (active) and, if so,
// whether the preview panel sits physically to the right of the driver (right) — the cursor-row
// arrow icon paints on whichever border faces it. Takes the driver and other panel's already
// swap-resolved file rects (layout.Primary/Secondary post-SwapPanes) rather than re-deriving the
// swap logic, so it's a plain rect-X comparison. Shared by the full render (drawBrowserView) and
// the partial nav/disk-usage repaints (paintBrowserPanelsInScope), which build their own
// PanelContext independently and must agree on this.
func quickViewIndicatorSide(model Model, primaryFile, secondaryFile Rect) (active, right bool) {
	if !model.QuickViewDisplayActive() {
		return false, false
	}
	driverRect, otherRect := primaryFile, secondaryFile
	if model.ActivePanel == SecondaryPanel {
		driverRect, otherRect = secondaryFile, primaryFile
	}
	return true, otherRect.X > driverRect.X
}

// viMotionActive reports whether the file-list panel border should render in the vi-motion accent color.
func viMotionActive(model Model, panelID int) bool {
	return model.ViMotionMode &&
		model.ActivePanel == panelID &&
		model.renderSubFocus() == SubFocusFileList
}

// viMotionStripActive reports whether the selected strip border should use the vi-motion accent.
func viMotionStripActive(model Model, panelID int) bool {
	return model.ViMotionMode &&
		model.ActivePanel == panelID &&
		model.renderSubFocus() == SubFocusSelectedStrip
}

// drawBrowserPanel paints one twin column (file list or file preview) plus its selected strip
// for the browser view. Called once per side (PrimaryPanel, SecondaryPanel) with the side-specific
// rects/flags precomputed by drawBrowserView; the two calls are mirror images of each other.
func drawBrowserPanel(screen tcell.Screen, model Model, styles *theme.Theme, syncDriver, quickViewDriver int, pinnedPaths map[string]struct{}, cursorNameHintFallback *CursorNameHintFallback, side browserPanelSide) {
	ownState := model.Primary
	if side.PanelID == SecondaryPanel {
		ownState = model.Secondary
	}
	if side.ColumnWidth > 0 && side.ShowPreview {
		pvFocused := model.renderSubFocus() == SubFocusInactivePreview
		drawFilePreviewPanel(screen, side.FileRect, model.FilePreviewDraw, styles, side.ChromeBlocked, pvFocused,
			model.QuickViewDisplayActive(), false, false, ownState.PathString(), model.UserHomeDir, model.PanelScrollbar, -1, tcell.Style{})
	} else if side.ColumnWidth > 0 {
		panelCtx := PanelContext{
			FolderColor: model.folderColorFor(ownState),
			PanelID:     side.PanelID, FileListActive: side.FileListFocus,
			CursorRowActive: side.FileListFocus && !model.LeaderMenu.Open, ChromeBlocked: side.ChromeBlocked,
			ActivePanel: model.ActivePanel, OtherPanelPath: side.OtherPanelPath,
			HideInactivePanel: model.HideInactivePanel, SyncDriverPanelID: syncDriver, QuickViewDriverPanelID: quickViewDriver,
			FindParked:       model.FindParkedOn(side.PanelID),
			EntryCounts:      model.PanelEntryCounts,
			SecondSlot:       side.PanelID == model.SecondSlotPanel(),
			SplitOrientation: model.SplitOrientation, SelectedBottomHint: side.SelectedBottomHint,
			ShowSelectionSizeOnBottom: side.SelectionSizeOnFileBottom,
			IsTransferTarget:          side.IsTransferTarget,
			TransferTargetWarning:     model.DestinationTargetWarning,
			ViMotionActive:            side.ViMotionActive,
			CursorNameHintFallbackOut: cursorNameHintFallbackOut(side.FileListFocus, cursorNameHintFallback),
			CursorNameHintPinnedOut:   side.CursorNameHintPinnedOut,
			QuickViewIndicator:        side.QuickViewIndicatorActive,
			QuickViewIndicatorRight:   side.QuickViewIndicatorRight,
			WorkingRowPath:            model.QuickViewSlowRowPath(side.PanelID),
		}
		if titlePath, endLabel, ok := model.quickViewDirOverlayTitleChrome(side.PanelID, ownState.PathString()); ok {
			panelCtx.TitlePath = titlePath
			panelCtx.TitleEndLabel = endLabel
		}
		panelCtx.TitleHover, panelCtx.TitleHoverX = model.PanelTitleHover.at(side.PanelID)
		panelCtx.RowHover, panelCtx.RowHoverEntry = model.PanelRowHover.at(side.PanelID)
		otherNames, otherCursor, otherDir := otherPanelMatchNames(model, side.PanelID)
		dupCounts, dupCursor := duplicateMarks(model)
		drawPanel(screen, side.FileRect, model.PanelForFileListRender(side.PanelID),
			PanelStyleConfig{Styles: styles, ScrollbarStyle: model.PanelScrollbar},
			panelCtx,
			PanelDisplayConfig{
				ShowIcons: model.UseNerdfontIcons, UserHomeDir: model.UserHomeDir, VolumeInfo: model.PanelVolumeInfo,
				Painter: model.DiskUsage, DiskUsageDescendIntoMountPoints: model.DiskUsageDescendIntoMountPoints,
				DiskUsageGoduIgnore: model.DiskUsageGoduIgnore, ShowDiskUsage: model.showPanelDiskUsage(side.PanelID),
				JobMarks: model.JobPathMarks, PreviewPrefetchLoading: model.PreviewPrefetchLoading, PreviewPrefetchWarm: model.PreviewPrefetchWarm, PinnedPaths: pinnedPaths, OtherMatchNames: otherNames, OtherMatchCursorName: otherCursor, OtherMatchDir: otherDir, DuplicateCounts: dupCounts, DuplicateCursorHash: dupCursor, MetaColumns: model.MetaResults[side.PanelID],
				NarrowPanelsNameOnly: model.NarrowPanelsNameOnly, ScrollbarShowInactive: model.PanelScrollbarInactive,
				CarouselLayout: model.CarouselLayout, CarouselFilePreview: model.CarouselFilePreviewDraw,
			})
	}
	if side.ColumnWidth > 0 && side.StripRect.Height > 0 {
		stripFocused := model.ActivePanel == side.PanelID && model.renderSubFocus() == SubFocusSelectedStrip
		drawBrowserSelectedStrip(screen, side.StripRect, ownState, stripFocused, side.ChromeBlocked, SelectedStripOpts{
			Styles: styles, UserHomeDir: model.UserHomeDir, Painter: model.DiskUsage,
			DiskUsageDescendIntoMountPoints: model.DiskUsageDescendIntoMountPoints, DiskUsageGoduIgnore: model.DiskUsageGoduIgnore,
			ShowSelectionSizeOnBottom: side.SelectionSizeOnStripBottom, ScrollbarStyle: model.PanelScrollbar,
			ScrollbarShowInactive: model.PanelScrollbarInactive, PanelFileListActive: side.FileListFocus,
			ViMotionActive: viMotionStripActive(model, side.PanelID),
		})
	}
}

// drawBrowserView paints the twin file-list panels (or file-preview panes), selected strips,
// terminal panel strip, and cursor-name-hint fallback for the default (browser) view mode.
func drawBrowserView(screen tcell.Screen, layout geom.Layout, model Model, styles *theme.Theme, chromeBlocked bool) {
	primaryFileListFocus := model.ActivePanel == PrimaryPanel && model.renderSubFocus() == SubFocusFileList
	secondaryFileListFocus := model.ActivePanel == SecondaryPanel && model.renderSubFocus() == SubFocusFileList

	drawPanelTabs(screen, layout, model, styles, chromeBlocked, func(int) bool { return true })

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
	pinnedPaths := PinnedPathSet(model.PinnedItems)
	quickViewIndicatorActive, quickViewIndicatorRight := quickViewIndicatorSide(model, primaryFile, secondaryFile)

	var cursorNameHintFallback CursorNameHintFallback
	drawBrowserPanel(screen, model, styles, syncDriver, quickViewDriver, pinnedPaths, &cursorNameHintFallback, browserPanelSide{
		PanelID: PrimaryPanel, ColumnWidth: layout.Primary.Width, FileRect: primaryFile, StripRect: leftStrip,
		ShowPreview: showLeftPreview, FileListFocus: primaryFileListFocus, ChromeBlocked: chromeBlocked,
		OtherPanelPath: primaryOtherPanelPath, SelectedBottomHint: primarySelectedBottomHint,
		SelectionSizeOnFileBottom: primarySelectionSizeOnFileBottom, SelectionSizeOnStripBottom: leftSelectionSizeOnStripBottom,
		IsTransferTarget: model.DestinationTargetPrimary, CursorNameHintPinnedOut: model.CursorNameHintPinOutPrimary,
		ViMotionActive:           viMotionActive(model, PrimaryPanel),
		QuickViewIndicatorActive: quickViewIndicatorActive && model.ActivePanel == PrimaryPanel,
		QuickViewIndicatorRight:  quickViewIndicatorRight,
	})
	drawBrowserPanel(screen, model, styles, syncDriver, quickViewDriver, pinnedPaths, &cursorNameHintFallback, browserPanelSide{
		PanelID: SecondaryPanel, ColumnWidth: layout.Secondary.Width, FileRect: secondaryFile, StripRect: rightStrip,
		ShowPreview: showRightPreview, FileListFocus: secondaryFileListFocus, ChromeBlocked: chromeBlocked,
		OtherPanelPath: secondaryOtherPanelPath, SelectedBottomHint: secondarySelectedBottomHint,
		SelectionSizeOnFileBottom: secondarySelectionSizeOnFileBottom, SelectionSizeOnStripBottom: rightSelectionSizeOnStripBottom,
		IsTransferTarget: model.DestinationTargetSecondary, CursorNameHintPinnedOut: model.CursorNameHintPinOutSecondary,
		ViMotionActive:           viMotionActive(model, SecondaryPanel),
		QuickViewIndicatorActive: quickViewIndicatorActive && model.ActivePanel == SecondaryPanel,
		QuickViewIndicatorRight:  quickViewIndicatorRight,
	})
	if model.TerminalPanel.Visible && layout.Terminal.Height > 0 {
		drawTerminalPanel(screen, layout.Terminal, model.TerminalPanel, styles)
	}
	drawCursorNameHintScreenFallback(screen, layout, &cursorNameHintFallback, model.TerminalPanel.Visible)
	if model.ActivePanel == PrimaryPanel {
		drawCopiesTooltip(screen, layout, primaryFile, layout.Primary, &model, styles)
	} else {
		drawCopiesTooltip(screen, layout, secondaryFile, layout.Secondary, &model, styles)
	}
}

func drawModalOverlays(screen tcell.Screen, layout geom.Layout, model Model, menus []menu.Definition, styles *theme.Theme) (out RenderedOverlays) {
	if model.Menu.Open && model.MenuBarInteractive() {
		drawPulldownMenu(screen, layout, model.Menu, menus, styles)
	}
	switch model.PrimaryModal() {
	case dialog.PrimaryModalTheme:
		dialog.DrawThemeDialog(screen, layout, model.ThemeDialog, styles, themeAppSamples(model))
	case dialog.PrimaryModalTransfer:
		dialog.DrawTransferDialog(screen, layout, model.TransferDialog, dialogRenderContext(model, styles), PaintDeleteDialogRowIcon)
	case dialog.PrimaryModalFlatten:
		dialog.DrawFlattenDialog(screen, layout, model.FlattenDialog, styles, model.PanelScrollbar)
	case dialog.PrimaryModalConflict:
		dialog.DrawConflictDialog(screen, layout, model.ConflictDialog, styles, model.UserHomeDir)
	case dialog.PrimaryModalQuit:
		dialog.DrawQuitConfirmDialog(screen, layout, model.QuitConfirm, styles)
	case dialog.PrimaryModalDedupEmptyDirs:
		dialog.DrawDedupEmptyDirsConfirmDialog(screen, layout, model.DedupEmptyDirsConfirm, dialogRenderContext(model, styles), PaintDirRowIcon)
	case dialog.PrimaryModalDedupKeep:
		dialog.DrawDedupKeepConfirmDialog(screen, layout, model.DedupKeepConfirm, dialogRenderContext(model, styles))
	case dialog.PrimaryModalUndo:
		dialog.DrawUndoConfirmDialog(screen, layout, model.UndoConfirm, styles)
	case dialog.PrimaryModalOpenFiles:
		dialog.DrawOpenFilesConfirmDialog(screen, layout, model.OpenFilesConfirm, styles)
	case dialog.PrimaryModalVideoThumbs:
		dialog.DrawVideoThumbsDialog(screen, layout, model.VideoThumbsDialog, styles)
	case dialog.PrimaryModalDiskUsagePrompt:
		dialog.DrawDiskUsagePromptDialog(screen, layout, model.DiskUsagePrompt, styles)
	case dialog.PrimaryModalFindRelocate:
		dialog.DrawFindRelocateDialog(screen, layout, model.FindRelocate, styles)
	}
	if model.ConfigDialog.Open {
		dialog.DrawConfigDialog(screen, layout, model.ConfigDialog, styles)
	}
	if model.PreviewSettingsDialog.Open {
		dialog.DrawPreviewSettingsDialog(screen, layout, model.PreviewSettingsDialog, styles)
	}
	// The welcome screen stays open under the setup-step dialogs it launches but is hidden while
	// one of them is up.
	if model.WelcomeDialog.Open && !model.DebounceCalibrateDialog.Open && !model.KeyTestDialog.Open {
		dialog.DrawWelcomeDialog(screen, layout, model.WelcomeDialog, model.WelcomeHelpKey, model.WelcomeMenuKey, styles)
	}
	if model.DebounceCalibrateDialog.Open {
		dialog.DrawDebounceCalibrateDialog(screen, layout, model.DebounceCalibrateDialog, styles)
	}
	if model.KeyTestDialog.Open {
		dialog.DrawKeyTestDialog(screen, layout, model.KeyTestDialog, styles, model.PanelScrollbar)
	}
	if model.SortDialog.Open {
		dialog.DrawSortDialog(screen, layout, model.SortDialog, styles)
	}
	if model.StatusCommandsDialog.Open {
		dialog.DrawStatusCommandsDialog(screen, layout, model.StatusCommandsDialog, styles)
	}
	if model.PathPicker.Open {
		rowMarks := rowMarksResolver(model.PinnedItems, model.JobPathMarks)
		if model.PathPicker.IndexPanel {
			rowMarks = withFileIndexPaths(rowMarks)
		}
		dialog.DrawPathPickerDialog(screen, layout, model.PathPicker, styles, model.PanelScrollbar, rowMarks)
	}
	if model.HistoryDialog.Open {
		dialog.DrawHistoryDialog(screen, layout, model.HistoryDialog, styles, model.PanelScrollbar, rowMarksResolver(model.PinnedItems, model.JobPathMarks))
	}
	if model.PinDialog.Open {
		dialog.DrawPinDialog(screen, layout, model.PinDialog, model.PinDialogItems(), styles, model.PanelScrollbar)
	}
	if model.SFTPConnectDialog.Open {
		dialog.DrawSFTPConnectDialog(screen, layout, model.SFTPConnectDialog, styles)
	}
	if model.IndexFindDialog.Open {
		dialog.DrawIndexFindDialog(screen, layout, model.IndexFindDialog, dialogRenderContext(model, styles), rowMarksResolver(model.PinnedItems, model.JobPathMarks))
	}
	if model.IndexTagsDialog.Open {
		dialog.DrawIndexTagsDialog(screen, layout, model.IndexTagsDialog, styles)
	}
	if model.IndexTagBrowseDialog.Open {
		dialog.DrawIndexTagBrowseDialog(screen, layout, model.IndexTagBrowseDialog, styles)
	}
	if model.IndexTagManageDialog.Open {
		dialog.DrawIndexTagManageDialog(screen, layout, model.IndexTagManageDialog, styles)
	}
	if model.FindDialog.Open {
		selectionLabel := FindDialogSelectionSizeLabel(
			&model.FindDialog,
			model.DiskUsage,
			styles.IconWorking(),
		)
		out[OverlayFind] = dialog.DrawFindDialog(screen, layout, model.FindDialog, dialogRenderContext(model, styles), PaintFindDialogRowIcon, selectionLabel, rowMarksResolver(model.PinnedItems, model.JobPathMarks))
	}
	if model.JumpDialog.Open {
		out[OverlayJump] = PaintJumpDialog(screen, layout, &model, styles)
	}
	if model.GroupSelect.Open && !model.GroupSelectOverOutput() {
		dialog.DrawGroupSelectDialog(screen, layout, model.GroupSelect, styles)
	}
	if model.FilterDialog.Open {
		dialog.DrawFilterDialog(screen, layout, model.FilterDialog, styles)
	}
	if model.ColumnsDialog.Open {
		dialog.DrawColumnsDialog(screen, layout, model.ColumnsDialog, styles)
	}
	if model.FileDialog.Open {
		out[OverlayFile] = dialog.DrawFileDialog(screen, layout, model.FileDialog, dialogRenderContext(model, styles), PaintDeleteDialogRowIcon)
	}
	if model.HostKeyDialog.Open {
		dialog.DrawHostKeyDialog(screen, layout, model.HostKeyDialog, styles)
	}
	if model.ArchivePasswordDialog.Open {
		dialog.DrawArchivePasswordDialog(screen, layout, model.ArchivePasswordDialog, styles)
	}
	if model.HelpView.Open {
		dialog.DrawHelpDialog(screen, layout, model.HelpView, styles, model.PanelScrollbar)
		if model.HelpView.KeyPrompt {
			dialog.DrawHelpKeyPrompt(screen, layout, styles)
		}
	}
	if model.IconLegendDialog.Open {
		dialog.DrawIconLegendDialog(screen, layout, model.IconLegendDialog, styles, model.PanelScrollbar)
	}
	if model.LeaderMenu.Open {
		DrawLeaderMenu(screen, layout, model.LeaderMenu, styles)
	}
	drawFooter(screen, layout.Footer, styles, model.FooterKeys, model.FooterHover)
	// Transient status must be drawn after modal chrome so it is not overwritten (e.g. theme picker).
	// Draw before the generic message dialog so that modal stays the topmost curated surface when both apply.
	PaintTransientStatusMessage(screen, layout, model, styles)
	if model.StashRestoreDialog.Open {
		dialog.DrawStashRestoreDialog(screen, layout, model.StashRestoreDialog, styles)
	}
	if model.CompareSelection.Open {
		dialog.DrawCompareSelectionDialog(screen, layout, model.CompareSelection, styles)
	}
	if model.MessageDialog.Open {
		dialog.DrawMessageDialog(screen, layout, model.MessageDialog, styles)
	}
	if model.DedupProgressDialog.Open {
		dialog.DrawDedupProgressDialog(screen, layout, model.DedupProgressDialog, model.DedupSnapshot, styles, model.UserHomeDir)
	}
	if model.DedupReturnDialog.Open {
		dialog.DrawDedupReturnDialog(screen, layout, model.DedupReturnDialog, styles, DedupReturnSpec(&model))
	}
	if model.CommandOutputDialog.Open {
		active := model.Primary
		if model.ActivePanel == SecondaryPanel {
			active = model.Secondary
		}
		dialog.DrawCommandOutputDialog(screen, layout, model.CommandOutputDialog, styles, model.PanelScrollbar, active.IsSelectedPath)
		if model.GroupSelectOverOutput() {
			dialog.DrawGroupSelectDialog(screen, layout, model.GroupSelect, styles)
		}
	}
	return out
}
