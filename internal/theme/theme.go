package theme

import (
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/BurntSushi/toml"
	"github.com/gdamore/tcell/v3"
	"github.com/paranoidi/paras-commander/themes"

	"github.com/paranoidi/paras-commander/internal/tcellshim"
)

const defaultName = "default"

// Registry maps stable theme names to parsed render styles.
type Registry map[string]Theme

// NamedTheme describes a theme choice suitable for UI display.
type NamedTheme struct {
	Name  string
	Label string
	Theme Theme
}

// Theme contains semantic styles used by the UI renderer.
type Theme struct {
	Name string

	MenuBarActive        tcell.Style
	MenuBarInactive      tcell.Style
	MenuBarSelected      tcell.Style
	MenuDropdown         tcell.Style
	MenuDropdownSelected tcell.Style
	MenuDropdownFrame    tcell.Style
	MenuBarAccent        tcell.Style
	MenuDropdownAccent   tcell.Style
	MenuDropdownDisabled tcell.Style // fg of an item with nothing to act on (Item.Disabled)
	MenuDetail           tcell.Style
	MenuStatus           tcell.Style // status-command text at top-left of menu bar

	PanelActiveFrame   tcell.Style
	PanelInactiveFrame tcell.Style
	// PanelTargetFrame overrides the border for a panel whose current directory is the
	// resolved Copy/Move/Flatten/Duplicate destination (see App.updateDestinationTargetPanels).
	PanelTargetFrame tcell.Style
	// PanelTargetTitle overrides the top-border path title of that same destination panel.
	PanelTargetTitle tcell.Style
	// PanelTargetWarningFrame / PanelTargetWarningTitle replace PanelTargetFrame / PanelTargetTitle
	// when the operation is Move or Flatten (sources are removed).
	PanelTargetWarningFrame tcell.Style
	PanelTargetWarningTitle tcell.Style
	// PanelViMotionFrame overrides the border for the active panel while vi-motion
	// navigation mode is on (see Model.ViMotionMode).
	PanelViMotionFrame   tcell.Style
	PanelActiveSurface   tcell.Style
	PanelInactiveSurface tcell.Style
	PanelActiveTitle     tcell.Style
	PanelInactiveTitle   tcell.Style
	// PanelActiveDiskUsageOverview / PanelInactiveDiskUsageOverview style the panel top-row volume summary (free / total + percent).
	PanelActiveDiskUsageOverview   tcell.Style
	PanelInactiveDiskUsageOverview tcell.Style
	PanelActiveHeader              tcell.Style
	PanelInactiveHeader            tcell.Style
	// Panel*HeaderCarousel styles parent/child column headers in carousel view.
	PanelActiveHeaderCarousel   tcell.Style
	PanelInactiveHeaderCarousel tcell.Style
	PanelRowFile                tcell.Style
	PanelRowDirectory           tcell.Style
	PanelRowSymlink             tcell.Style
	PanelRowSelected            tcell.Style
	// PanelRowInfo styles trailing listing columns (size, mtime, permissions, meta).
	PanelRowInfo tcell.Style
	// PanelDedupRowAllMarked styles dedup view rows when every file in the duplicate group is marked.
	PanelDedupRowAllMarked tcell.Style
	// PanelDedupRowCursorAllMarked styles the cursor row in a fully-marked duplicate group.
	PanelDedupRowCursorAllMarked tcell.Style
	// PanelDedupRowKeep styles dedup view file rows designated as survivors.
	PanelDedupRowKeep tcell.Style
	// PanelDedupRowCursorKeep styles the cursor row on a kept duplicate file.
	PanelDedupRowCursorKeep tcell.Style
	// PanelDedupRowMarkKeepSubtree styles the dir-row suffix when a subtree contains kept files.
	PanelDedupRowMarkKeepSubtree tcell.Style
	// PanelDedupFullDir styles the exact-duplicate directory suffix icon in the dedup view.
	PanelDedupFullDir tcell.Style
	// PanelDedupFullDirContent styles the same-content (names/layout ignored) directory suffix icon.
	PanelDedupFullDirContent tcell.Style
	// PanelDedupFullDirHidden styles the hidden/skipped-items warning icon on duplicate directories.
	PanelDedupFullDirHidden tcell.Style
	// PanelDedupPotential styles the potential-duplicate suffix icon.
	PanelDedupPotential tcell.Style
	// PanelRowMarkSelectionSubtree styles the file-list suffix on directories with nested selections.
	PanelRowMarkSelectionSubtree tcell.Style
	// PanelRowMarkNew styles the file-list suffix for the latest transferred batch.
	PanelRowMarkNew tcell.Style
	// PanelRowMarkNewPrevious styles the file-list suffix for earlier new-file marks in the same directory.
	PanelRowMarkNewPrevious tcell.Style
	// PanelRowMarkNewOlder styles new-file marks older than the previous batch.
	PanelRowMarkNewOlder tcell.Style
	// PanelRowMarkRenamed styles the file-list suffix for recently renamed entries.
	PanelRowMarkRenamed tcell.Style
	// PanelRowMarkNoPermission styles the file-list suffix for entries the current user cannot access.
	PanelRowMarkNoPermission tcell.Style
	// PanelRowMarkPinned styles the file-list suffix for entries in the pin list.
	PanelRowMarkPinned tcell.Style
	// PanelRowMarkOtherMatch / PanelRowMarkOtherMatchCursor style the suffix for names present
	// in the other panel's directory (the Cursor variant marks the active cursor's name).
	PanelRowMarkOtherMatch       tcell.Style
	PanelRowMarkOtherMatchCursor tcell.Style
	// PanelRowMarkDuplicate / PanelRowMarkDuplicateCursor style the suffix for files whose content
	// is shown on another row (the Cursor variant marks the active cursor row's content).
	PanelRowMarkDuplicate       tcell.Style
	PanelRowMarkDuplicateCursor tcell.Style
	// PanelRowMarkJob styles the file-list job mark when the row is under a job's
	// write (destination) tree; PanelRowMarkJobRead styles the read (source) tree;
	// StatusDecision styles either while the matched job waits on a user decision. See
	// Theme.PanelJobMarkStyle.
	PanelRowMarkJob     tcell.Style
	PanelRowMarkJobRead tcell.Style
	// PanelRowMarkJobMove and PanelRowMarkJobDelete style the file-list operation icon
	// (icons.filelist.move / .delete) appended after the job/queued icons for move-or-flatten
	// and delete jobs respectively.
	PanelRowMarkJobMove   tcell.Style
	PanelRowMarkJobDelete tcell.Style
	// PanelRowMarkJobRemoving styles icons.filelist.move_removing, the operation icon of a move
	// source being deleted after its copy.
	PanelRowMarkJobRemoving tcell.Style
	// PanelRowTreeConnector styles tree branch/continuation icons in tree-style lists.
	PanelRowTreeConnector tcell.Style
	// PanelIconFolderOpen styles the open-folder icon strip when the other panel is in that directory.
	PanelIconFolderOpen tcell.Style
	// PanelIconFolderMount styles the other-mount directory icon strip.
	PanelIconFolderMount tcell.Style
	// PanelText styles non-listing body copy on panel interiors (stdout, jobs detail, preview, etc.).
	PanelText tcell.Style
	// PanelHint highlights rows related to the cursor row (e.g. duplicate siblings in the dedupe treeview).
	PanelHint tcell.Style
	// PanelEmpty styles the empty-list text ([panel] empty).
	PanelEmpty        tcell.Style
	PanelCursorActive tcell.Style
	// PanelCursorRange / PanelCursorRangeSelected style the cursor row while a range select
	// is pending (panel.row.cursor.range[.selected]); PanelRowMarkRangeAnchor styles the anchor mark.
	PanelCursorRange, PanelCursorRangeSelected, PanelRowMarkRangeAnchor tcell.Style
	// PanelRowRange and PanelRowRangeUnselect are the background of the other rows a pending range
	// covers, when it selects and unselects them (panel.row.range[.unselect]; PanelListingRangeStyle).
	PanelRowRange, PanelRowRangeUnselect tcell.Style
	// PanelRowHover is the background of the row under the mouse pointer (panel.row.hover;
	// PanelListingHover).
	PanelRowHover               tcell.Style
	PanelCursorActiveUnique     tcell.Style
	PanelCursorInactive         tcell.Style
	PanelActiveCursorSelected   tcell.Style
	PanelInactiveCursorSelected tcell.Style
	// PanelCarouselInactiveCursor* styles preview-pane cursors in carousel mode.
	PanelCarouselInactiveCursor         tcell.Style
	PanelCarouselInactiveCursorSelected tcell.Style
	// PanelStatusSync styles sync overlays on the border toward the inactive pane
	// ("Sync →" / "← Sync" side-by-side; "Sync ↓" / "↑ Sync" stacked).
	PanelStatusSync tcell.Style
	// PanelStatus* style Start/PhysicalLeft bottom-border segments (see ui panel_bottom_indicators).
	PanelStatusSelected       tcell.Style
	PanelStatusDotfilesHidden tcell.Style
	PanelStatusGitignore      tcell.Style
	PanelStatusStash          tcell.Style
	PanelStatusEntryFilter    tcell.Style
	PanelStatusSelectionSize  tcell.Style
	PanelStatusOtherPanel     tcell.Style
	PanelStatusFindParked     tcell.Style
	PanelStatusEntryCount     tcell.Style
	// PanelStatusImageSixel/ImageSixelTmux style the bottom-right image-protocol indicator in
	// the file preview panel (previewpanel.Draw) when the active image is Sixel — ImageSixelTmux
	// specifically for Sixel-under-tmux, a combination with a known display gap (see
	// docs/agents/terminal-graphics.md lesson 11). No indicator for Kitty/None.
	PanelStatusImageSixel     tcell.Style
	PanelStatusImageSixelTmux tcell.Style
	PanelScrollbarTrack       tcell.Style
	PanelScrollbarThumb       tcell.Style
	// PanelScrollbarMatch marks search-match rows on the scrollbar rail.
	PanelScrollbarMatch tcell.Style
	// PanelFileIconFG maps cursor-row style keys (e.g. panel.active.row.cursor) to file-devicon FG
	// when panel file icons are enabled. Absent keys use devicons' suggested hex.
	PanelFileIconFG map[string]tcell.Color
	// DiskUsageBarIconFG maps a disk-usage bar style key to the colors it gives each BarIconGroup.
	DiskUsageBarIconFG map[string]map[BarIconGroup]tcell.Color

	// PanelBlocked* is used for both file panels when a modal or pulldown menu
	// has focus so the file browser reads visually behind the overlay.
	PanelBlockedFrame             tcell.Style
	PanelBlockedSurface           tcell.Style
	PanelBlockedTitle             tcell.Style
	PanelBlockedDiskUsageOverview tcell.Style
	PanelBlockedHeader            tcell.Style
	PanelBlockedHeaderCarousel    tcell.Style
	PanelBlockedRowFile           tcell.Style
	PanelBlockedRowDirectory      tcell.Style
	PanelBlockedRowSymlink        tcell.Style
	PanelBlockedRowSelected       tcell.Style
	PanelBlockedText              tcell.Style
	PanelBlockedCursor            tcell.Style
	PanelBlockedCursorSelected    tcell.Style

	// PanelTab* style a panel's tab bar: the active tab, the other tabs, and every tab
	// while a modal or pulldown menu has focus.
	PanelTabActive   tcell.Style
	PanelTabInactive tcell.Style
	PanelTabBlocked  tcell.Style
	// PanelTabActiveNumber / PanelTabInactiveNumber give the slot digit its foreground and
	// attributes; PanelTabNumberOn lays them over a tab's own style.
	PanelTabActiveNumber   tcell.Style
	PanelTabInactiveNumber tcell.Style
	// PanelTabCovered gives the panel's own tab its foreground and attributes while the quick-view
	// tab is the active one (PanelTabCoveredOn).
	PanelTabCovered tcell.Style
	// PanelTabQuickView gives the quick-view tab's mark, drawn in place of a slot digit, its
	// foreground and attributes (PanelTabQuickViewOn).
	PanelTabQuickView tcell.Style

	// StatusScanning ([status] scanning) is the one "work in progress" style: disk-scan-pending
	// folder icons, slow-load and preview-loading icons, spinners, the fileindex scanning state,
	// and scanning jobs in the menu bar and the Jobs view.
	StatusScanning tcell.Style
	// Status* ([status] <job status>) style a job status wherever it shows: the menu-bar job
	// strip, the Jobs view icon and status columns, the file-list queued mark and Commands view
	// runs (Theme.StatusStyle).
	StatusQueued    tcell.Style
	StatusRunning   tcell.Style
	StatusPaused    tcell.Style
	StatusDecision  tcell.Style
	StatusFailed    tcell.Style
	StatusCanceling tcell.Style
	StatusCanceled  tcell.Style
	StatusCompleted tcell.Style
	// PanelIconFolderExcluded styles directory rows skipped by disk-usage traversal (devicons).
	PanelIconFolderExcluded tcell.Style
	// PanelIconPreviewWarm styles image/video file icons whose prefetch cache is warm (a debug tint).
	PanelIconPreviewWarm tcell.Style
	// PanelIconPreviewCold styles image/video file icons whose prefetch cache is not yet warm.
	PanelIconPreviewCold tcell.Style
	// PanelIconBrokenLink styles the file icon of a symlink whose target does not resolve.
	PanelIconBrokenLink tcell.Style
	// MenuProgress* styles segmented progress in the menu-bar jobs strip.
	MenuProgressDone      tcell.Style
	MenuProgressRemaining tcell.Style
	// MenuProgressDoneGfx is the moving light-bar gradient over the done span
	// (menu.progress.done.gfx.0..gfx.9, gfx.0 = head). Empty only for a hand-built Theme,
	// whose done span then renders as a static MenuProgressDone fill.
	MenuProgressDoneGfx []tcell.Style
	// MenuProgressDeleteGfx is the light-bar gradient used while the bar represents
	// deletion (menu.progress.delete.gfx.0..gfx.9). When empty the renderer uses MenuProgressDoneGfx.
	MenuProgressDeleteGfx []tcell.Style
	// MenuProgressRemoveGfx is the light-bar gradient used while a move removes the
	// sources it copied (menu.progress.remove.gfx.0..gfx.9). When empty the renderer uses
	// MenuProgressDeleteGfx, then MenuProgressDoneGfx.
	MenuProgressRemoveGfx []tcell.Style
	// MenuPillText (menu.pill.text) styles the menu-bar job pills: its background fills the pills
	// that need no attention. MenuPillSpeed (menu.pill.speed, the speed icon) and MenuPillDivider
	// (menu.pill.divider) are drawn on that fill, MenuPillAlert (menu.pill.alert) on a fill of
	// the status colour; only their foreground and attributes count.
	MenuPillText    tcell.Style
	MenuPillSpeed   tcell.Style
	MenuPillDivider tcell.Style
	MenuPillAlert   tcell.Style
	// MenuStatusSeparator styles the glyph between (and after) status-command segments at the
	// top-left of the menu bar (menu.status.separator).
	MenuStatusSeparator              tcell.Style
	PanelUsageNormal                 tcell.Style
	PanelUsageSelected               tcell.Style
	PanelUsageCursorActive           tcell.Style
	PanelUsageCursorInactive         tcell.Style
	PanelActiveUsageCursorSelected   tcell.Style
	PanelInactiveUsageCursorSelected tcell.Style

	PanelGitNotModified tcell.Style
	PanelGitNew         tcell.Style
	PanelGitModified    tcell.Style
	PanelGitDeleted     tcell.Style
	PanelGitRenamed     tcell.Style
	PanelGitTypechange  tcell.Style
	PanelGitIgnored     tcell.Style
	PanelGitConflicted  tcell.Style

	// PanelFileIndex styles the fileindex state icons ([panel.fileindex]) by state name.
	PanelFileIndex map[string]tcell.Style

	// PanelMetaWarn and PanelMetaCritical color meta cells matching an alert rule ([panel.meta]).
	PanelMetaWarn     tcell.Style
	PanelMetaCritical tcell.Style

	FuzzyInput           tcell.Style
	FuzzyInputNomatch    tcell.Style
	FuzzyHighlight       tcell.Style
	FuzzyHighlightCursor tcell.Style

	DialogFrame   tcell.Style
	DialogTitle   tcell.Style
	DialogText    tcell.Style
	DialogSurface tcell.Style
	// DialogTextSelect is the background-only highlight for selectable text spans (dialog.text_select).
	DialogTextSelect tcell.Style
	DialogAccent     tcell.Style
	// DialogAccentAlt is the shortcut letter that needs Alt right now (dialog.accent_alt).
	DialogAccentAlt                tcell.Style
	DialogSearchIcon               tcell.Style
	DialogInputActive              tcell.Style
	DialogInputActivePlaceholder   tcell.Style
	DialogInputActiveError         tcell.Style
	DialogInputInactive            tcell.Style
	DialogInputInactivePlaceholder tcell.Style
	DialogInputInactiveError       tcell.Style
	DialogButtonInactive           tcell.Style
	DialogButtonActive             tcell.Style
	DialogButtonActiveDestructive  tcell.Style
	// Cap fg / bg over each button state ([dialog.button] <state>.start / <state>.end).
	DialogButtonInactiveCaps          ButtonCapStyles
	DialogButtonActiveCaps            ButtonCapStyles
	DialogButtonActiveDestructiveCaps ButtonCapStyles
	// Shortcut letter on the focused button ([dialog.button] active.accent /
	// active_destructive.accent; fg and bold, on the button's face), and its Alt form
	// (<state>.accent_alt) that WithAltMnemonics swaps in.
	DialogButtonActiveAccent               tcell.Style
	DialogButtonActiveDestructiveAccent    tcell.Style
	DialogButtonActiveAccentAlt            tcell.Style
	DialogButtonActiveDestructiveAccentAlt tcell.Style
	DialogOptionInactive                   tcell.Style
	DialogOptionActive                     tcell.Style
	DialogOptionActiveSelected             tcell.Style
	DialogOptionSelected                   tcell.Style
	DialogOptionInvalid                    tcell.Style
	DialogOptionDisabled                   tcell.Style
	DialogOptionNote                       tcell.Style
	DialogStatusSelectionSize              tcell.Style
	DialogProgressTrack                    tcell.Style
	DialogProgressFill                     tcell.Style
	DialogProgressLabelOnFill              tcell.Style
	DialogProgressLabelOnTrack             tcell.Style
	DialogMassRenameBefore                 tcell.Style
	DialogMassRenameBeforeRemoved          tcell.Style
	DialogMassRenameBeforeReplaced         tcell.Style
	DialogMassRenameAfter                  tcell.Style
	DialogMassRenameAfterAdded             tcell.Style
	DialogMassRenameAfterError             tcell.Style
	DialogHelpSection                      tcell.Style
	DialogHelpKey                          tcell.Style
	DialogCompletionItem                   tcell.Style
	DialogCompletionItemSelected           tcell.Style
	DialogCompletionMatch                  tcell.Style
	DialogCompletionMatchSelected          tcell.Style
	// TooltipText is a dialog tooltip's box and text (tooltip.text); TooltipInfo the
	// foreground of its info icon on that box (tooltip.info, foreground only).
	TooltipText tcell.Style
	TooltipInfo tcell.Style
	// PreviewSearchIcon is the F3 preview search bar's leading icon (preview.search_icon, foreground only).
	PreviewSearchIcon tcell.Style

	LeaderMenuSurface  tcell.Style
	LeaderMenuGroup    tcell.Style
	LeaderMenuKey      tcell.Style
	LeaderMenuArrow    tcell.Style
	LeaderMenuLabel    tcell.Style
	LeaderMenuDisabled tcell.Style
	LeaderMenuHover    tcell.Style

	MessageInfo  tcell.Style
	MessageWarn  tcell.Style
	MessageError tcell.Style
	// MessageErrorText is error text drawn on a non-banner background: a preview's
	// "Not a text file" line, a message dialog's error body (message.error_text, fg only).
	MessageErrorText tcell.Style
	// MessageWarnText is warning text drawn on a non-banner background: a dialog's warn
	// line, the jobs conflict panel, a mass-rename warning row (message.warn_text, fg only).
	MessageWarnText tcell.Style
	// MessageInfoText / MessageSuccessText are info / success text on a non-banner
	// background: a Messages view row (message.info_text / message.success_text, fg only).
	MessageInfoText    tcell.Style
	MessageSuccessText tcell.Style
	// MessageSweep styles the leading edge cell of a toast sweeping in (message.sweep).
	MessageSweep tcell.Style
	// MessageSuccess styles success toasts (message.success).
	MessageSuccess tcell.Style

	JobsRow tcell.Style
	// JobsHeader / JobsHeaderInactive are the Queue list column-header row on the panel
	// background while the Queue pane is focused / not (jobs.header, jobs.header.inactive).
	JobsHeader         tcell.Style
	JobsHeaderInactive tcell.Style
	// JobsRowHover is the Jobs, Commands or Messages list row under the mouse pointer (not the
	// cursor row; JobsRow is their row base): its background (and plain text foreground) under
	// the row's own status colors (jobs.row.hover).
	JobsRowHover tcell.Style
	// Jobs list progress column (horizontal bar with centered percentage).
	JobsProgressTrack        tcell.Style
	JobsProgressFill         tcell.Style
	JobsProgressLabelOnFill  tcell.Style
	JobsProgressLabelOnTrack tcell.Style
	// Jobs Details panel body: label prefix, plain text and the throughput chart rows.
	JobsDetailLabel tcell.Style
	JobsDetailText  tcell.Style
	JobsDetailPlot  tcell.Style
	// JobsOutputText styles the jobs view Output pane body (an archive tool's terminal output).
	JobsOutputText tcell.Style
	// JobsProgressInactive* style paused/canceled job progress (grey fill, not green).
	JobsProgressInactiveTrack        tcell.Style
	JobsProgressInactiveFill         tcell.Style
	JobsProgressInactiveLabelOnFill  tcell.Style
	JobsProgressInactiveLabelOnTrack tcell.Style
	// JobsProgressCompletedFill styles a completed job's bar and its percentage text; the bar is
	// always full, so it has no track or label keys (jobs.progress.completed.fill).
	JobsProgressCompletedFill tcell.Style

	// JobsOperationSuccess / JobsOperationFailed / JobsOperationSkipped style an Operations pane
	// row's result icon and the Details result counts (jobs.operations.success / .failed /
	// .skipped).
	JobsOperationSuccess tcell.Style
	JobsOperationFailed  tcell.Style
	JobsOperationSkipped tcell.Style

	// CompareHashing styles the compare-view pending disk icon while a file is
	// actively being content-hashed (queued pending rows keep the row style).
	CompareHashing tcell.Style
	// CompareEqual / CompareContentDiff color the compare-view = and ≠ status icons.
	CompareEqual       tcell.Style
	CompareContentDiff tcell.Style

	// Icons holds global icons (e.g. Nerd Font job status icons) referenced by the UI
	// from the [icons] section of the theme file.
	Icons map[string]string

	// palette is the theme's [palette] table (the 16 ANSI names); with roles it is kept so colors
	// named outside the theme file (status.toml command colors, folder colors) resolve (see ResolveColor).
	palette map[string]tcell.Color
	// roles is the theme's resolved [roles] table (every role present), the only color names a style may use.
	roles map[string]tcell.Color

	// UseNerdfontIcons is set at runtime from config.UI.UseNerdfontIcons; when false,
	// Nerd Font icons are replaced by plain text (iconASCII) whatever the theme sets.
	UseNerdfontIcons bool
	// HideTooltips is set at runtime from !config.UI.Tooltips; when true, dialogs draw no
	// tooltips.
	HideTooltips bool
	// TooltipDelay is how long a widget holds focus before its tooltip appears, set at runtime from
	// config.DefaultTooltipDelayMS; zero shows tooltips at once.
	TooltipDelay time.Duration

	FooterKey        tcell.Style
	FooterLabel      tcell.Style
	FooterLabelShift tcell.Style
	// FooterHover paints the whole footer entry (key and hint) under the mouse pointer
	// (footer.hover).
	FooterHover tcell.Style
	// FooterHoverActive paints the part of the hovered footer entry a click would press (its
	// Shift-alternative word, or its key label and main hint) (footer.hover.active).
	FooterHoverActive tcell.Style

	// TerminalText styles the embedded terminal panel strip ([terminal] in TOML). A hand-built zero
	// Theme falls back — see TerminalTextStyle.
	TerminalText tcell.Style
}

// TerminalTextStyle returns the terminal panel body text style, falling back to the panel
// default text style when the theme omits terminal.text.
func (t *Theme) TerminalTextStyle() tcell.Style {
	if t.TerminalText != (tcell.Style{}) {
		return t.TerminalText
	}
	return t.PanelText
}

// DialogSearchIconStyle returns the styled foreground/background for the leading search-icon
// icon painted inside filter/search input rows. Falls back to base (the row's own style) when
// the theme omits dialog.search_icon, so themes without it render identically to before this
// style existed.
func (t *Theme) DialogSearchIconStyle(base tcell.Style) tcell.Style {
	if t.DialogSearchIcon != (tcell.Style{}) {
		return t.DialogSearchIcon
	}
	return base
}

// PanelRowIconForeground returns the foreground for row adornment icons: file-list suffix icons,
// folder icon strip, and file devicons when the matching panel cursor row style
// defines icon; otherwise the base indicator style foreground is used. (Disk-usage bar styles take
// per-group colors through DiskUsageBarIconColor instead.)
func (t *Theme) PanelRowIconForeground(cursorStyleKey string, base tcell.Style) tcell.Color {
	if c, ok := t.CursorIconForeground(cursorStyleKey); ok {
		return c
	}
	fg, _, _ := tcellshim.StyleParts(base)
	return fg
}

// RowIconStyle is a row adornment icon's style as the file list paints its suffix icons: base's
// foreground (the cursor-row override when cursorStyleKey names one) on rowBG, no attributes.
func (t *Theme) RowIconStyle(cursorStyleKey string, base tcell.Style, rowBG tcell.Color) tcell.Style {
	return tcell.StyleDefault.Foreground(t.PanelRowIconForeground(cursorStyleKey, base)).Background(rowBG)
}

// CursorIconForeground is the theme's icon color for cursor-row key cursorStyleKey (from
// PanelListingCursorIconKey); ok is false off the cursor row ("") or when the theme sets none.
// Every row icon painter reads the cursor override through here.
func (t *Theme) CursorIconForeground(cursorStyleKey string) (tcell.Color, bool) {
	if cursorStyleKey == "" {
		return tcell.ColorDefault, false
	}
	c, ok := t.PanelFileIconFG[cursorStyleKey]
	return c, ok
}

// DialogInputPair returns base (row fill + committed text) and placeholder icon styles.
func (t *Theme) DialogInputPair(focused bool) (base, placeholder tcell.Style) {
	if focused {
		return t.DialogInputActive, t.DialogInputActivePlaceholder
	}
	return t.DialogInputInactive, t.DialogInputInactivePlaceholder
}

// PreviewSearchIconStyle is the F3 preview search bar's leading icon: row with its foreground
// replaced by the preview.search_icon foreground (a bg in the key is ignored). Returns row
// unchanged when the theme omits the key.
func (t *Theme) PreviewSearchIconStyle(row tcell.Style) tcell.Style {
	if t.PreviewSearchIcon == (tcell.Style{}) {
		return row
	}
	fg, _, _ := tcellshim.StyleParts(t.PreviewSearchIcon)
	return row.Foreground(fg)
}

// TooltipInfoStyle is the tooltip's info icon: the tooltip.info foreground on the tooltip box.
func (t *Theme) TooltipInfoStyle() tcell.Style {
	fg, _, _ := tcellshim.StyleParts(t.TooltipInfo)
	return t.TooltipText.Foreground(fg)
}

// DialogInputBaseStyle returns the row fill + committed text style for a simple one-line input
// (no placeholder split). When invalid is true, uses dialog.input.*.error styles.
func (t *Theme) DialogInputBaseStyle(focused, invalid bool) tcell.Style {
	if invalid {
		if focused {
			return t.DialogInputActiveError
		}
		return t.DialogInputInactiveError
	}
	if focused {
		return t.DialogInputActive
	}
	return t.DialogInputInactive
}

// DialogOptionRowStyle returns the resolved style for a checkbox/radio/list option row.
// Foreground and attributes come from dialog.option.inactive, .active, .selected,
// or .active.selected; background always matches dialog.surface.
func (t *Theme) DialogOptionRowStyle(focused, selected bool) tcell.Style {
	switch {
	case focused && selected:
		return mergeForegroundOnSurface(t.DialogOptionActiveSelected, t.DialogSurface)
	case focused:
		return mergeForegroundOnSurface(t.DialogOptionActive, t.DialogSurface)
	case selected:
		return mergeForegroundOnSurface(t.DialogOptionSelected, t.DialogSurface)
	default:
		return mergeForegroundOnSurface(t.DialogOptionInactive, t.DialogSurface)
	}
}

// DialogOptionMarkerStyles returns the marker and label styles of a radio/checkbox row: the label
// follows focus only (dialog.option.active / .inactive), so the cursor row reads the same whether
// or not it is checked; a checked marker alone takes dialog.option.selected.
func (t *Theme) DialogOptionMarkerStyles(focused, selected bool) (marker, label tcell.Style) {
	label = t.DialogOptionRowStyle(focused, false)
	if selected {
		return t.DialogOptionRowStyle(false, true), label
	}
	return label, label
}

// DialogTextSelectStyle returns fg's foreground and attributes on the dialog.text_select
// background, falling back to the dialog.surface background when the theme omits the key.
func (t *Theme) DialogTextSelectStyle(fg tcell.Style) tcell.Style {
	bg := t.DialogTextSelect
	if _, b, _ := tcellshim.StyleParts(bg); b == tcell.ColorDefault {
		bg = t.DialogSurface
	}
	return mergeForegroundOnSurface(fg, bg)
}

// DialogOptionInvalidStyle returns the resolved style for invalid/missing option rows.
func (t *Theme) DialogOptionInvalidStyle() tcell.Style {
	return mergeForegroundOnSurface(t.DialogOptionInvalid, t.DialogSurface)
}

// DialogOptionDisabledStyle returns the resolved style for a disabled (inert) option row.
func (t *Theme) DialogOptionDisabledStyle() tcell.Style {
	return mergeForegroundOnSurface(t.DialogOptionDisabled, t.DialogSurface)
}

// DialogOptionNoteStyle returns the resolved style for the dimmed note drawn after a radio or
// checkbox (dlg.Item.Note).
func (t *Theme) DialogOptionNoteStyle() tcell.Style {
	return mergeForegroundOnSurface(t.DialogOptionNote, t.DialogSurface)
}

// DialogStatusSelectionSizeStyle returns the find-dialog selection count/size label on a horizontal separator.
// Foreground comes from dialog.status.selection_size; background always matches dialog.surface.
func (t *Theme) DialogStatusSelectionSizeStyle() tcell.Style {
	src := t.DialogStatusSelectionSize
	if src == (tcell.Style{}) {
		src = t.PanelStatusSelectionSize
	}
	return mergeForegroundOnSurface(src, t.DialogSurface)
}

// DialogProgressLabelOnBar returns label foreground/attributes merged onto the fill or track bar cell.
// Background always comes from dialog.progress.fill or dialog.progress.track (label TOML must not set bg).
func (t *Theme) DialogProgressLabelOnBar(onFill bool) tcell.Style {
	if onFill {
		return mergeForegroundOnBar(t.DialogProgressLabelOnFill, t.DialogProgressFill)
	}
	return mergeForegroundOnBar(t.DialogProgressLabelOnTrack, t.DialogProgressTrack)
}

// CompareHashingOn returns the compare-view hashing-icon foreground merged onto lineStyle's background.
func (t *Theme) CompareHashingOn(lineStyle tcell.Style) tcell.Style {
	return mergeForegroundOnSurface(t.CompareHashing, lineStyle)
}

// CompareEqualOn returns the compare-view equal-icon foreground merged onto lineStyle's background.
func (t *Theme) CompareEqualOn(lineStyle tcell.Style) tcell.Style {
	return mergeForegroundIfSet(t.CompareEqual, lineStyle)
}

// CompareContentDiffOn returns the compare-view content-diff-icon foreground merged onto lineStyle's background.
func (t *Theme) CompareContentDiffOn(lineStyle tcell.Style) tcell.Style {
	return mergeForegroundIfSet(t.CompareContentDiff, lineStyle)
}

// mergeForegroundIfSet keeps lineStyle when src has no foreground (key absent from the theme).
func mergeForegroundIfSet(src, lineStyle tcell.Style) tcell.Style {
	if fg, _, _ := tcellshim.StyleParts(src); fg == tcell.ColorDefault {
		return lineStyle
	}
	return mergeForegroundOnSurface(src, lineStyle)
}

// PanelTabNumberOn returns the slot-digit style of an active or inactive tab painted in tab:
// the number style's foreground and attributes over tab's background.
func (t *Theme) PanelTabNumberOn(active bool, tab tcell.Style) tcell.Style {
	if active {
		return mergeForegroundOnSurface(t.PanelTabActiveNumber, tab)
	}
	return mergeForegroundOnSurface(t.PanelTabInactiveNumber, tab)
}

// PanelTabCoveredOn returns the style of the panel's own tab while the preview covers the panel,
// painted over tab's background.
func (t *Theme) PanelTabCoveredOn(tab tcell.Style) tcell.Style {
	return mergeForegroundOnSurface(t.PanelTabCovered, tab)
}

// PanelTarget returns the frame and title styles of a panel that is an operation's destination;
// warning selects those of an operation that removes its sources.
func (t *Theme) PanelTarget(warning bool) (frame, title tcell.Style) {
	if warning {
		return t.PanelTargetWarningFrame, t.PanelTargetWarningTitle
	}
	return t.PanelTargetFrame, t.PanelTargetTitle
}

// PanelTabTargetOn returns the style of the tab an operation's files go to, painted over tab's
// background: the colour of the panel's destination title.
func (t *Theme) PanelTabTargetOn(warning bool, tab tcell.Style) tcell.Style {
	_, title := t.PanelTarget(warning)
	return mergeForegroundOnSurface(title, tab)
}

// PanelTabQuickViewOn is PanelTabNumberOn for the quick-view tab's mark, the same on an active and
// an inactive tab.
func (t *Theme) PanelTabQuickViewOn(tab tcell.Style) tcell.Style {
	return mergeForegroundOnSurface(t.PanelTabQuickView, tab)
}

func mergeForegroundOnBar(labelSrc, bar tcell.Style) tcell.Style {
	fg, _, attrs := tcellshim.StyleParts(labelSrc)
	out := bar.Foreground(fg)
	if attrs&tcell.AttrBold != 0 {
		out = out.Bold(true)
	}
	if labelSrc.HasUnderline() {
		out = out.Underline(true)
	}
	if attrs&tcell.AttrReverse != 0 {
		out = out.Reverse(true)
	}
	return out
}

func mergeForegroundOnSurface(src, surface tcell.Style) tcell.Style {
	fg, _, attrs := tcellshim.StyleParts(src)
	_, bg, _ := tcellshim.StyleParts(surface)
	s := tcell.StyleDefault.Foreground(fg).Background(bg)
	if attrs&tcell.AttrBold != 0 {
		s = s.Bold(true)
	}
	if src.HasUnderline() {
		s = s.Underline(true)
	}
	if attrs&tcell.AttrReverse != 0 {
		s = s.Reverse(true)
	}
	return s
}

// Panel bottom-indicator style keys ([panel.status] in TOML).
const (
	PanelBottomIndicatorKeySelected       = "selected"
	PanelBottomIndicatorKeyDotfilesHidden = "dotfiles_hidden"
	PanelBottomIndicatorKeyGitignore      = "gitignore"
	PanelBottomIndicatorKeyStash          = "stash"
	PanelBottomIndicatorKeyEntryFilter    = "entry_filter"
	PanelBottomIndicatorKeySelectionSize  = "selection_size"
	PanelBottomIndicatorKeySync           = "sync"
	PanelBottomIndicatorKeyOtherPanel     = "other_panel"
	PanelBottomIndicatorKeyFindParked     = "find_parked"
	PanelBottomIndicatorKeyEntryCount     = "entry_count"
)

// PanelBottomIndicator returns the style for a file-panel bottom-border segment.
// id is one of PanelBottomIndicatorKey* constants. When the theme omits a dedicated key,
// selections falls back to panel title styles; dotfiles_hidden and gitignore fall back to panel frame styles.
func (t *Theme) PanelBottomIndicator(id string, fileListActive, chromeBlocked bool) tcell.Style {
	switch id {
	case PanelBottomIndicatorKeySelected:
		if t.PanelStatusSelected != (tcell.Style{}) {
			return t.PanelStatusSelected
		}
		if chromeBlocked {
			return t.PanelBlockedTitle
		}
		if fileListActive {
			return t.PanelActiveTitle
		}
		return t.PanelInactiveTitle
	case PanelBottomIndicatorKeyDotfilesHidden:
		if t.PanelStatusDotfilesHidden != (tcell.Style{}) {
			return t.PanelStatusDotfilesHidden
		}
		fallthrough
	case PanelBottomIndicatorKeyGitignore:
		if t.PanelStatusGitignore != (tcell.Style{}) {
			return t.PanelStatusGitignore
		}
		if chromeBlocked {
			return t.PanelBlockedFrame
		}
		if fileListActive {
			return t.PanelActiveFrame
		}
		return t.PanelInactiveFrame
	case PanelBottomIndicatorKeyEntryCount:
		if t.PanelStatusEntryCount != (tcell.Style{}) {
			return t.PanelStatusEntryCount
		}
		if chromeBlocked {
			return t.PanelBlockedFrame
		}
		if fileListActive {
			return t.PanelActiveFrame
		}
		return t.PanelInactiveFrame
	case PanelBottomIndicatorKeyFindParked:
		if t.PanelStatusFindParked != (tcell.Style{}) {
			return t.PanelStatusFindParked
		}
		fallthrough
	case PanelBottomIndicatorKeyStash:
		if t.PanelStatusStash != (tcell.Style{}) {
			return t.PanelStatusStash
		}
		if chromeBlocked {
			return t.PanelBlockedTitle
		}
		if fileListActive {
			return t.PanelActiveTitle
		}
		return t.PanelInactiveTitle
	case PanelBottomIndicatorKeyEntryFilter:
		if t.PanelStatusEntryFilter != (tcell.Style{}) {
			return t.PanelStatusEntryFilter
		}
		if chromeBlocked {
			return t.PanelBlockedTitle
		}
		if fileListActive {
			return t.PanelActiveTitle
		}
		return t.PanelInactiveTitle
	case PanelBottomIndicatorKeySelectionSize:
		if t.PanelStatusSelectionSize != (tcell.Style{}) {
			return t.PanelStatusSelectionSize
		}
		fallthrough
	case PanelBottomIndicatorKeySync:
		if t.PanelStatusSync != (tcell.Style{}) {
			return t.PanelStatusSync
		}
		fallthrough
	case PanelBottomIndicatorKeyOtherPanel:
		if t.PanelStatusOtherPanel != (tcell.Style{}) {
			return t.PanelStatusOtherPanel
		}
		fallthrough
	default:
		if chromeBlocked {
			return t.PanelBlockedFrame
		}
		if fileListActive {
			return t.PanelActiveFrame
		}
		return t.PanelInactiveFrame
	}
}

// Icon keys in the [icons] table (every key is defined by themes/default.toml).
const (
	IconKeyFile                     = "file"
	IconKeyFolder                   = "folder"
	IconKeyGit                      = "git"
	IconKeyStash                    = "stash"
	IconKeyPin                      = "pin"
	IconKeyWorking                  = "working"
	IconKeyHiddenDotfiles           = "hidden_dotfiles"
	IconKeyFilelistSelectionSubtree = "filelist.selection_subtree"
	IconKeyFilelistNew              = "filelist.new"
	IconKeyFilelistRenamed          = "filelist.renamed"
	IconKeyFilelistOtherMatch       = "filelist.other_match"
	IconKeyFilelistDuplicate        = "filelist.duplicate"
	IconKeyFilelistRangeAnchor      = "filelist.range_anchor"
	IconKeyFilelistJob              = "filelist.job"
	IconKeyFilelistMove             = "filelist.move"
	IconKeyFilelistDelete           = "filelist.delete"
	IconKeyFilelistMoveRemoving     = "filelist.move_removing"
	IconKeyFilelistNoPermission     = "filelist.no_permission"
	IconKeyFilelistPreviewLoading   = "filelist.preview_loading"
	IconKeyFoldersFolder            = "folders.folder"
	IconKeyFoldersOpen              = "folders.open"
	IconKeyFoldersScanning          = "folders.scanning"
	IconKeyFoldersMount             = "folders.mount"
	IconKeyFoldersExcluded          = "folders.excluded"
	IconKeyScrollbarThumb           = "scrollbar.thumb"
	IconKeyScrollbarMatch           = "scrollbar.match"
	IconKeyMetaRunning              = "meta.running"
	IconKeyTreeExpand               = "tree.expand"
	IconKeyTreeCollapse             = "tree.collapse"
	IconKeyTreeContinue             = "tree.continue"
	IconKeyTreeBranch               = "tree.branch"
	IconKeyTreeEnd                  = "tree.end"
	IconKeyTreeLeaf                 = "tree.leaf"
	IconKeySelectedMultiLocation    = "selected.multi_location"
	IconKeyDedupRelated             = "dedup.related"
	IconKeyDedupRelatedWithin       = "dedup.related_within"
	IconKeyDedupFullDir             = "dedup.full_dir"
	IconKeyDedupHidden              = "dedup.hidden"
	IconKeyDedupPotential           = "dedup.potential"
	IconKeyDedupLastCopy            = "dedup.last_copy"
	IconKeyDedupKeep                = "dedup.keep"
)

// Menu-bar jobs strip icon keys ([icons] table); see IconMenuJob / IconMenuProgress*.
const (
	IconKeyLeaderMenuArrow       = "leader_menu.arrow"
	IconKeyLeaderMenuScreen      = "leader_menu.screen"
	IconKeyMenuProgressDone      = "menu.progress.done"
	IconKeyMenuProgressRemaining = "menu.progress.remaining"
	IconKeyMenuJobScanning       = "menu.job.scanning"
	IconKeyMenuJobQueued         = "menu.job.queued"
	IconKeyMenuJobRunning        = "menu.job.running"
	IconKeyMenuJobPaused         = "menu.job.paused"
	IconKeyMenuJobCanceling      = "menu.job.canceling"
	IconKeyMenuJobFailed         = "menu.job.failed"
	IconKeyMenuJobDecision       = "menu.job.decision"
	IconKeyMenuJobCompleted      = "menu.job.completed"
	IconKeyMenuPillLeft          = "menu.pill.left"
	IconKeyMenuPillRight         = "menu.pill.right"
	IconKeyMenuPillDivider       = "menu.pill.divider"
	IconKeyMenuPillSpeed         = "menu.pill.speed"
	IconKeyMenuStatusSeparator   = "menu.status.separator"
)

// IconWorking returns the in-progress icon appended to selection-size indicators.
func (t *Theme) IconWorking() string {
	return t.icon(IconKeyWorking)
}

// IconFile returns the generic file icon (list row icons in the pin and find-in-index dialogs)
// from [icons] file.
func (t *Theme) IconFile() string {
	return t.icon(IconKeyFile)
}

// IconFolder returns the generic folder icon (list row icons in the pin and find-in-index
// dialogs) from [icons] folder.
func (t *Theme) IconFolder() string {
	return t.icon(IconKeyFolder)
}

// IconHiddenDotfiles returns the dotfiles-hidden bottom-indicator icon from [icons] hidden_dotfiles.
func (t *Theme) IconHiddenDotfiles() string {
	return t.icon(IconKeyHiddenDotfiles) // nf-md-eye_off_outline (Material Design / Nerd Fonts PUA)
}

// IconMetaRunning returns the marker shown in size and meta columns while their value is pending.
func (t *Theme) IconMetaRunning() string {
	return t.icon(IconKeyMetaRunning)
}

// IconStash returns the selection-stash bottom-indicator icon from [icons] stash.
func (t *Theme) IconStash() string {
	return t.icon(IconKeyStash)
}

// IconPin returns the menu-bar pin-count badge icon from [icons] pin.
func (t *Theme) IconPin() string {
	return t.icon(IconKeyPin)
}

// IconPinRune returns IconPin() as a single rune (zero-alloc), for row-suffix icon
// slots that are always one rune wide.
func (t *Theme) IconPinRune() rune {
	return t.iconRune(IconKeyPin)
}

// IconGit returns the panel Git column header icon from [icons] git.
func (t *Theme) IconGit() string {
	return t.icon(IconKeyGit) // Font Awesome git (Nerd Fonts)
}

// IconSelectedMultiLocation returns the icon prepended to the selected strip title
// when the panel's selections span multiple parent directories.
func (t *Theme) IconSelectedMultiLocation() string {
	return t.icon(IconKeySelectedMultiLocation)
}

// IconFilelistSelectionSubtree returns the directory nested-selection suffix icon.
func (t *Theme) IconFilelistSelectionSubtree() rune {
	return t.iconRune(IconKeyFilelistSelectionSubtree) // ○
}

// IconDedupRelated returns the dedup view suffix icon for rows that are copies of the
// cursor row's file (same duplicate group), visible even when kept/marked colors win.
func (t *Theme) IconDedupRelated() rune {
	return t.iconRune(IconKeyDedupRelated)
}

// IconDedupRelatedWithin returns the dedup view suffix icon for collapsed folders
// that contain a related copy (rather than being one).
func (t *Theme) IconDedupRelatedWithin() rune {
	return t.iconRune(IconKeyDedupRelatedWithin)
}

// IconDedupFullDir returns the dedup view suffix icon for directories that exactly
// duplicate another directory (the content-only tier reuses IconFilelistRenamed).
func (t *Theme) IconDedupFullDir() rune {
	return t.iconRune(IconKeyDedupFullDir)
}

// IconDedupHidden returns the dedup view suffix icon warning that a duplicate
// directory holds entries the scan skipped (hidden, ignored, symlinks, empty dirs).
func (t *Theme) IconDedupHidden() rune {
	return t.iconRune(IconKeyDedupHidden)
}

// IconDedupPotential returns the dedup view suffix icon for a file in a potential duplicate set.
func (t *Theme) IconDedupPotential() rune {
	return t.iconRune(IconKeyDedupPotential)
}

// IconDedupLastCopy returns the dedup view suffix icon for a file whose whole duplicate group is marked for deletion.
func (t *Theme) IconDedupLastCopy() rune {
	return t.iconRune(IconKeyDedupLastCopy)
}

// IconDedupKeep returns the dedup view dir-row mark for a subtree holding kept files.
func (t *Theme) IconDedupKeep() rune {
	return t.iconRune(IconKeyDedupKeep)
}

// IconFilelistNew returns the recently-transferred file suffix icon.
func (t *Theme) IconFilelistNew() rune {
	return t.iconRune(IconKeyFilelistNew)
}

// IconFilelistRenamed returns the recently-renamed file suffix icon.
func (t *Theme) IconFilelistRenamed() rune {
	return t.iconRune(IconKeyFilelistRenamed)
}

// IconFilelistRangeAnchor returns the suffix icon marking the pending range-select anchor row.
func (t *Theme) IconFilelistRangeAnchor() rune {
	return t.iconRune(IconKeyFilelistRangeAnchor)
}

// IconFilelistOtherMatch returns the suffix icon for names also present in the other panel.
func (t *Theme) IconFilelistOtherMatch() rune {
	return t.iconRune(IconKeyFilelistOtherMatch)
}

// IconFilelistDuplicate returns the suffix icon for files whose content is shown on another row.
func (t *Theme) IconFilelistDuplicate() rune {
	return t.iconRune(IconKeyFilelistDuplicate)
}

// IconKeyFileIndex replaces "fileindex" in a displayed fileindex:// path (Theme.IconFileIndex).
const IconKeyFileIndex = "fileindex"

// IconFileIndex is the glyph shown instead of "fileindex" in a displayed fileindex:// path
// ([icons] fileindex, nf-md-database), or "" without Nerd Font icons (the path is shown in full).
func (t *Theme) IconFileIndex() string {
	return t.icon(IconKeyFileIndex)
}

// IconFilelistJob returns the file-list job mark icon (role/status colored via
// Theme.PanelJobMarkStyle; see internal/theme/jobs_style.go).
func (t *Theme) IconFilelistJob() rune {
	return t.iconRune(IconKeyFilelistJob)
}

// IconFilelistMove returns the file-list operation suffix icon for move/flatten jobs
// (styled via Theme.PanelRowMarkJobMove).
func (t *Theme) IconFilelistMove() rune {
	return t.iconRune(IconKeyFilelistMove)
}

// IconFilelistDelete returns the file-list operation suffix icon for delete jobs
// (styled via Theme.PanelRowMarkJobDelete).
func (t *Theme) IconFilelistDelete() rune {
	return t.iconRune(IconKeyFilelistDelete)
}

// IconFilelistMoveRemoving returns the file-list operation suffix icon for a move source being
// deleted after its copy (styled via Theme.PanelRowMarkJobRemoving).
func (t *Theme) IconFilelistMoveRemoving() rune {
	return t.iconRune(IconKeyFilelistMoveRemoving)
}

// IconFilelistWorking returns the row-suffix icon for a directory whose async navigation
// load has been pending longer than the working-indicator delay (colored via
// Theme.StatusScanning).
func (t *Theme) IconFilelistWorking() rune {
	return t.iconRune(IconKeyWorking)
}

// IconFilelistPreviewLoading returns the icon that replaces the leading file icon while a
// still/video thumb is prefetching (colored via status.scanning).
func (t *Theme) IconFilelistPreviewLoading() rune {
	return t.iconRune(IconKeyFilelistPreviewLoading)
}

// IconFilelistNoPermission returns the suffix icon for entries the current user cannot access.
func (t *Theme) IconFilelistNoPermission() rune {
	return t.iconRune(IconKeyFilelistNoPermission)
}

// IconLeaderMenuArrow returns the separator icon between shortcut key and label in the leader menu.
func (t *Theme) IconLeaderMenuArrow() rune {
	return t.iconRune(IconKeyLeaderMenuArrow)
}

// IconLeaderMenuScreen returns the icon appended to a leader-menu bottom-row link that opens
// another menu; 0 without Nerd Font icons (decoration only).
func (t *Theme) IconLeaderMenuScreen() rune {
	return t.iconRune(IconKeyLeaderMenuScreen)
}

// IconTreeExpand returns the collapsed-node expander icon for tree-style lists
// (duplicates view; the file-list tree layout later).
func (t *Theme) IconTreeExpand() rune {
	return t.iconRune(IconKeyTreeExpand) // ▶
}

// IconTreeCollapse returns the expanded-node expander icon for tree-style lists.
func (t *Theme) IconTreeCollapse() rune {
	return t.iconRune(IconKeyTreeCollapse) // ▼
}

// IconTreeLeaf returns the leaf-row gutter icon for tree-style lists.
func (t *Theme) IconTreeLeaf() rune {
	return t.iconRune(IconKeyTreeLeaf) // ·
}

// IconTreeContinue returns the ancestor continuation icon for tree-style lists.
func (t *Theme) IconTreeContinue() string {
	return t.icon(IconKeyTreeContinue)
}

// IconTreeBranch returns the non-last-sibling branch icon for tree-style lists.
func (t *Theme) IconTreeBranch() string {
	return t.icon(IconKeyTreeBranch)
}

// IconTreeEnd returns the last-sibling branch icon for tree-style lists.
func (t *Theme) IconTreeEnd() string {
	return t.icon(IconKeyTreeEnd)
}

// IconScrollbarThumb returns the panel scrollbar thumb-style position icon.
func (t *Theme) IconScrollbarThumb() rune {
	return t.iconRune(IconKeyScrollbarThumb) // ●
}

// IconScrollbarMatch returns the scrollbar rail glyph for rows marked as search matches.
func (t *Theme) IconScrollbarMatch() rune {
	return t.iconRune(IconKeyScrollbarMatch) // █
}

// IconMenuProgressDone returns the filled segment icon for the menu-bar progress bar.
func (t *Theme) IconMenuProgressDone() rune {
	return t.iconRune(IconKeyMenuProgressDone) // ●
}

// IconMenuProgressRemaining returns the empty segment icon for the menu-bar progress bar.
func (t *Theme) IconMenuProgressRemaining() rune {
	return t.iconRune(IconKeyMenuProgressRemaining) // ○
}

// IconMenuPillLeft returns the left cap icon of the menu-bar job pills.
func (t *Theme) IconMenuPillLeft() rune {
	return t.iconRune(IconKeyMenuPillLeft)
}

// IconMenuPillRight returns the right cap icon of the menu-bar job pills.
func (t *Theme) IconMenuPillRight() rune {
	return t.iconRune(IconKeyMenuPillRight)
}

// IconMenuPillDivider returns the glyph between the parts of a menu-bar job pill.
func (t *Theme) IconMenuPillDivider() rune {
	return t.iconRune(IconKeyMenuPillDivider)
}

// IconMenuPillSpeed returns the icon before the transfer speed in the menu bar.
func (t *Theme) IconMenuPillSpeed() rune {
	return t.iconRune(IconKeyMenuPillSpeed)
}

// IconMenuStatusSeparator returns the glyph drawn between and after status-command segments
// at the top-left of the menu bar.
func (t *Theme) IconMenuStatusSeparator() rune {
	return t.iconRune(IconKeyMenuStatusSeparator) // ·
}

// IconMenuJob returns the queue icon for a job status string (e.g. "queued", "running") from
// [icons] menu.job.<status> (compact glyphs; the jobs-list keys like icons.running are too
// wide/noisy on the menu bar), a middle dot for a status without one.
func (t *Theme) IconMenuJob(status string) rune {
	if g := t.iconRune("menu.job." + status); g != 0 {
		return g
	}
	return '\u00b7'
}

// IconSearching returns the mark at the end of a title while its lookup runs: the running icon,
// "..." without Nerd Font icons.
func (t *Theme) IconSearching() string {
	if !t.UseNerdfontIcons {
		return "..."
	}
	return string(t.IconMenuJob("running"))
}

// StatusStyle returns the [status] style of a job status string (JobsRow for an unknown one).
func (t *Theme) StatusStyle(status string) tcell.Style {
	switch status {
	case "scanning":
		return t.StatusScanning
	case "queued":
		return t.StatusQueued
	case "running":
		return t.StatusRunning
	case "paused":
		return t.StatusPaused
	case "decision":
		return t.StatusDecision
	case "failed":
		return t.StatusFailed
	case "canceling":
		return t.StatusCanceling
	case "canceled":
		return t.StatusCanceled
	case "completed":
		return t.StatusCompleted
	default:
		return t.JobsRow
	}
}

// StatusStyleOn is StatusStyle's foreground and attributes on surface's background.
func (t *Theme) StatusStyleOn(status string, surface tcell.Style) tcell.Style {
	return mergeForegroundOnSurface(t.StatusStyle(status), surface)
}

// MenuPillOn is style's foreground and attributes on the grey menu-bar pill's fill.
func (t *Theme) MenuPillOn(style tcell.Style) tcell.Style {
	return mergeForegroundOnSurface(style, t.MenuPillText)
}

type styleSpec struct {
	FG   string
	BG   string
	Icon string // optional; panel cursor row styles only, see build()
	// IconGroups is the `icon = { <group> = "<color>" }` table of a disk-usage bar style (BarIconGroup).
	IconGroups map[string]string
	Bold       bool
	Underline  bool
	Reverse    bool
}

// styleKeys is the style schema: every key a theme file may set. themes/default.toml defines all of
// them and every other theme inherits what it leaves out (see source.over), so a loaded Theme always
// has each one. The menu-bar progress gradients (gfxTrails) are the only keys outside this list.
var styleKeys = append([]string{
	"menu.bar.active",
	"menu.bar.inactive",
	"menu.bar.selected",
	"menu.dropdown",
	"menu.dropdown.selected",
	"menu.dropdown.frame",
	"menu.bar.accent",
	"menu.dropdown.accent",
	"menu.dropdown.disabled",
	"menu.detail",
	"menu.status",
	"panel.active.frame",
	"panel.inactive.frame",
	"panel.target.frame",
	"panel.target.title",
	"panel.target.warning.frame",
	"panel.target.warning.title",
	"panel.vimotion.frame",
	"panel.active.surface",
	"panel.inactive.surface",
	"panel.active.title",
	"panel.inactive.title",
	"panel.active.disk_usage_overview",
	"panel.inactive.disk_usage_overview",
	"panel.active.header",
	"panel.active.header.carousel",
	"panel.inactive.header",
	"panel.inactive.header.carousel",
	"panel.active.row.cursor",
	"panel.active.row.cursor.selected",
	"panel.active.row.cursor.unique",
	"panel.active.usage.cursor",
	"panel.active.usage.cursor.selected",
	"panel.inactive.row.cursor",
	"panel.inactive.row.cursor.selected",
	"panel.carousel.inactive.row.cursor",
	"panel.carousel.inactive.row.cursor.selected",
	"panel.inactive.usage.cursor",
	"panel.inactive.usage.cursor.selected",
	"panel.row.file",
	"panel.row.directory",
	"panel.row.symlink",
	"panel.row.selected",
	"panel.row.info",
	"panel.dedup.row.all_marked",
	"panel.dedup.row.cursor.all_marked",
	"panel.dedup.row.keep",
	"panel.dedup.row.cursor.keep",
	"panel.dedup.row.mark.keep_subtree",
	"panel.dedup.full_dir",
	"panel.dedup.full_dir_content",
	"panel.dedup.full_dir_hidden",
	"panel.dedup.potential",
	"panel.row.mark.selection_subtree",
	"panel.row.mark.new",
	"panel.row.mark.new.previous",
	"panel.row.mark.new.older",
	"panel.row.mark.renamed",
	"panel.row.mark.no_permission",
	"panel.row.mark.pinned",
	"panel.row.mark.job",
	"panel.row.mark.job.read",
	"panel.row.mark.job.move",
	"panel.row.mark.job.delete",
	"panel.row.tree.connector",
	"panel.icon.folder.open",
	"panel.icon.folder.mount",
	"panel.text",
	"panel.hint",
	"panel.status.sync",
	"panel.status.selected",
	"panel.status.dotfiles_hidden",
	"panel.status.gitignore",
	"panel.status.stash",
	"panel.status.entry_filter",
	"panel.status.selection_size",
	"panel.status.other_panel",
	"panel.status.find_parked",
	"panel.status.entry_count",
	"panel.status.image_sixel",
	"panel.status.image_sixel_tmux",
	"panel.scrollbar.track",
	"panel.scrollbar.thumb",
	"panel.blocked.frame",
	"panel.blocked.surface",
	"panel.blocked.title",
	"panel.blocked.disk_usage_overview",
	"panel.blocked.header",
	"panel.blocked.header.carousel",
	"panel.blocked.row.file",
	"panel.blocked.row.directory",
	"panel.blocked.row.symlink",
	"panel.blocked.row.selected",
	"panel.blocked.row.cursor",
	"panel.blocked.row.cursor.selected",
	"panel.blocked.text",
	"panel.tab.active",
	"panel.tab.inactive",
	"panel.tab.blocked",
	"panel.tab.active.number",
	"panel.tab.inactive.number",
	"panel.tab.covered",
	"panel.tab.quick_view",
	"status.scanning",
	"status.queued",
	"status.running",
	"status.paused",
	"status.decision",
	"status.failed",
	"status.canceling",
	"status.canceled",
	"status.completed",
	"panel.icon.folder.excluded",
	"panel.icon.preview.warm",
	"panel.icon.preview.cold",
	"panel.usage.normal",
	"panel.usage.selected",
	"panel.git.not_modified",
	"panel.git.new",
	"panel.git.modified",
	"panel.git.deleted",
	"panel.git.renamed",
	"panel.git.typechange",
	"panel.git.ignored",
	"panel.git.conflicted",
	"fuzzy.input",
	"fuzzy.input.nomatch",
	"fuzzy.highlight",
	"fuzzy.highlight.cursor",
	"dialog.frame",
	"dialog.title",
	"dialog.text",
	"dialog.surface",
	"dialog.accent",
	"dialog.search_icon",
	"dialog.input.active",
	"dialog.input.active.placeholder",
	"dialog.input.active.error",
	"dialog.input.inactive",
	"dialog.input.inactive.placeholder",
	"dialog.input.inactive.error",
	"dialog.button.inactive",
	"dialog.button.active",
	"dialog.button.active_destructive",
	"dialog.button.inactive.start",
	"dialog.button.inactive.end",
	"dialog.button.active.start",
	"dialog.button.active.end",
	"dialog.button.active_destructive.start",
	"dialog.button.active_destructive.end",
	"dialog.button.active.accent",
	"dialog.button.active_destructive.accent",
	"dialog.button.active.accent_alt",
	"dialog.button.active_destructive.accent_alt",
	"dialog.option.inactive",
	"dialog.option.active",
	"dialog.option.active.selected",
	"dialog.option.selected",
	"dialog.option.invalid",
	"dialog.option.disabled",
	"dialog.option.note",
	"dialog.status.selection_size",
	"dialog.progress.track",
	"dialog.progress.fill",
	"dialog.progress.label.on_fill",
	"dialog.progress.label.on_track",
	"dialog.massrename.before",
	"dialog.massrename.before.removed",
	"dialog.massrename.before.replaced",
	"dialog.massrename.after",
	"dialog.massrename.after.added",
	"dialog.massrename.after.error",
	"dialog.help.section",
	"dialog.help.key",
	"dialog.completion.item",
	"dialog.completion.item.selected",
	"dialog.completion.match",
	"dialog.completion.match.selected",
	"leader_menu.surface",
	"leader_menu.group",
	"leader_menu.key",
	"leader_menu.arrow",
	"leader_menu.label",
	"leader_menu.disabled",
	"leader_menu.hover",
	"message.info",
	"message.warn",
	"message.error",
	"message.error_text",
	"message.warn_text",
	"message.info_text",
	"message.success_text",
	"jobs.row",
	"jobs.header",
	"jobs.header.inactive",
	"jobs.progress.track",
	"jobs.progress.fill",
	"jobs.progress.label.on_fill",
	"jobs.progress.label.on_track",
	"jobs.detail.label",
	"jobs.detail.text",
	"jobs.detail.plot",
	"jobs.output.text",
	"jobs.progress.inactive.track",
	"jobs.progress.inactive.fill",
	"jobs.progress.inactive.label.on_fill",
	"jobs.progress.inactive.label.on_track",
	"compare.hashing",
	"compare.equal",
	"compare.content_diff",
	"menu.progress.done",
	"menu.progress.remaining",
	"footer.key",
	"footer.label",
	"footer.label.shift",
	"terminal.text",
}, extraStyleKeys()...)

var styleKeySet = makeStyleKeySet(styleKeys)

// gfxTrails are the menu-bar progress light-bar gradients: keys <trail>.0 .. <trail>.9 (index 0 =
// head). A theme defining any index of a trail replaces the inherited trail whole.
var gfxTrails = []string{"menu.progress.done.gfx", "menu.progress.delete.gfx", "menu.progress.remove.gfx"}

// gfxTrailOf returns the gfxTrails entry key is an index (0..9) of, or "".
func gfxTrailOf(key string) string {
	for _, trail := range gfxTrails {
		if idx, ok := strings.CutPrefix(key, trail+"."); ok && len(idx) == 1 && idx[0] >= '0' && idx[0] <= '9' {
			return trail
		}
	}
	return ""
}

func extraStyleKeys() []string {
	keys := []string{"menu.pill.text", "menu.pill.speed", "menu.pill.divider", "menu.pill.alert", "menu.status.separator", "message.sweep", "message.success", "footer.hover", "footer.hover.active", "jobs.row.hover", "panel.row.mark.other_match", "panel.row.mark.other_match.cursor",
		"panel.row.mark.duplicate", "panel.row.mark.duplicate.cursor",
		"panel.row.mark.range_anchor", "panel.row.cursor.range", "panel.row.cursor.range.selected", "panel.row.range", "panel.row.range.unselect", "panel.row.hover", "dialog.text_select", "dialog.accent_alt", "panel.empty", "panel.scrollbar.match",
		"jobs.operations.success", "jobs.operations.failed", "jobs.operations.skipped", "jobs.progress.completed.fill", "panel.row.mark.job.removing",
		"tooltip.text", "tooltip.info", "preview.search_icon"}
	keys = append(keys, fileIndexStateStyleKeys()...)
	return append(keys, "panel.meta.warn", "panel.meta.critical", "panel.icon.broken_link")
}

// styleSectionRoots are top-level TOML tables for semantic styles (keys inside omit this prefix).
var styleSectionRoots = []string{"menu", "panel", "dialog", "jobs", "message", "footer", "fuzzy", "terminal", "leader_menu", "compare", "status", "tooltip", "preview"}

var styleSectionRootSet = makeStyleKeySet(styleSectionRoots)

// builtInThemeOrder lists every embedded theme (file stem == declared name): default first, the
// rest sorted. Derived from the embed so a new themes/*.toml ships without registration.
var builtInThemeOrder = func() []string {
	files, err := fs.Glob(themes.Files, "*.toml")
	if err != nil {
		panic(err)
	}
	order := []string{defaultName}
	for _, f := range files {
		if name := strings.TrimSuffix(f, ".toml"); name != defaultName {
			order = append(order, name)
		}
	}
	return order
}()

var builtInThemeLabels = map[string]string{
	defaultName: "Default",
}

// Default returns a fresh copy of the embedded default theme. The embedded asset is expected to
// be valid; a panic here means the binary was built with a broken built-in theme.
func Default() *Theme {
	value, err := LoadBuiltIn(defaultName)
	if err != nil {
		panic(err)
	}
	return &value
}

// ponytail: cached Themes share their inner maps (Icons, PanelFileIconFG, DiskUsageBarIconFG, palette); callers treat them read-only.
var (
	builtInCacheMu sync.Mutex
	builtInCache   = map[string]Theme{}
)

// LoadBuiltIn loads one embedded built-in theme by stable name.
func LoadBuiltIn(name string) (Theme, error) {
	if strings.TrimSpace(name) == "" {
		return Theme{}, fmt.Errorf("theme name is required")
	}
	builtInCacheMu.Lock()
	defer builtInCacheMu.Unlock()
	if t, ok := builtInCache[name]; ok {
		return t, nil
	}
	data, err := themes.Files.ReadFile(name + ".toml")
	if err != nil {
		return Theme{}, fmt.Errorf("load built-in theme %q: %w", name, err)
	}
	value, err := parse(data)
	if err != nil {
		return Theme{}, fmt.Errorf("load built-in theme %q: %w", name, err)
	}
	if value.Name != name {
		return Theme{}, fmt.Errorf("load built-in theme %q: file declares name %q", name, value.Name)
	}
	builtInCache[name] = value
	return value, nil
}

// BuiltInThemes returns built-in themes in menu-friendly order.
func BuiltInThemes() ([]NamedTheme, error) {
	themes := make([]NamedTheme, 0, len(builtInThemeOrder))
	for _, name := range builtInThemeOrder {
		value, err := LoadBuiltIn(name)
		if err != nil {
			return nil, err
		}
		themes = append(themes, NamedTheme{
			Name:  name,
			Label: themeLabel(name),
			Theme: value,
		})
	}
	return themes, nil
}

// LoadFile parses a TOML theme file from disk.
func LoadFile(path string) (Theme, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Theme{}, fmt.Errorf("load theme %q: %w", path, err)
	}
	value, err := parse(data)
	if err != nil {
		return Theme{}, fmt.Errorf("load theme %q: %w", path, err)
	}
	return value, nil
}

// LoadDir loads all TOML themes from a directory.
func LoadDir(dir string) (Registry, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return Registry{}, nil
		}
		return nil, fmt.Errorf("load themes dir %q: %w", dir, err)
	}

	registry := Registry{}
	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".toml" {
			continue
		}
		path := filepath.Join(dir, entry.Name())
		value, err := LoadFile(path)
		if err != nil {
			return nil, err
		}
		if _, exists := registry[value.Name]; exists {
			return nil, fmt.Errorf("load themes dir %q: duplicate theme name %q", dir, value.Name)
		}
		registry[value.Name] = value
	}
	return registry, nil
}

// ThemeChoices returns selectable themes: each stable built-in name appears once
// (loaded from userDir when a .toml declares that name, otherwise embedded),
// then any additional themes found only on disk, sorted by name.
func ThemeChoices(userDir string) ([]NamedTheme, error) {
	disk := Registry{}
	if userDir != "" {
		var err error
		disk, err = LoadDir(userDir)
		if err != nil {
			return nil, err
		}
	}

	usedFromDisk := make(map[string]bool, len(disk))
	choices := make([]NamedTheme, 0, len(builtInThemeOrder)+len(disk))

	for _, name := range builtInThemeOrder {
		if t, ok := disk[name]; ok {
			choices = append(choices, NamedTheme{Name: name, Label: themeLabel(name), Theme: t})
			usedFromDisk[name] = true
			continue
		}
		t, err := LoadBuiltIn(name)
		if err != nil {
			return nil, err
		}
		choices = append(choices, NamedTheme{Name: name, Label: themeLabel(name), Theme: t})
	}

	extra := make([]string, 0, len(disk))
	for name := range disk {
		if !usedFromDisk[name] {
			extra = append(extra, name)
		}
	}
	sort.Strings(extra)
	for _, name := range extra {
		choices = append(choices, NamedTheme{Name: name, Label: themeLabel(name), Theme: disk[name]})
	}
	return choices, nil
}

// lookupUserTheme finds the first parsable theme file in dir (sorted by filename) whose declared
// name matches wantName. Invalid or unreadable .toml siblings are skipped so one broken file does
// not block resolving another theme from the same directory.
func lookupUserTheme(dir, wantName string) (Theme, bool, error) {
	value, _, ok, err := findUserTheme(dir, wantName)
	return value, ok, err
}

// UserThemePath is the path of the file in dir that Resolve loads the theme wantName from, or ""
// when that theme is embedded (or dir is unreadable).
func UserThemePath(dir, wantName string) string {
	_, path, ok, _ := findUserTheme(dir, wantName)
	if !ok {
		return ""
	}
	return path
}

// findUserTheme is lookupUserTheme that also returns the matching file's path.
func findUserTheme(dir, wantName string) (Theme, string, bool, error) {
	if strings.TrimSpace(dir) == "" {
		return Theme{}, "", false, nil
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return Theme{}, "", false, nil
		}
		return Theme{}, "", false, err
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		if !e.IsDir() && filepath.Ext(e.Name()) == ".toml" {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)
	for _, base := range names {
		path := filepath.Join(dir, base)
		value, err := LoadFile(path)
		if err != nil {
			continue
		}
		if value.Name == wantName {
			return value, path, true, nil
		}
	}
	return Theme{}, "", false, nil
}

// Resolve returns a named theme. When userDir is non-empty, the first successfully parsed
// theme file in that directory whose declared name matches takes precedence over the embedded
// theme with the same stable name; unreadable or invalid sibling `.toml` files are skipped.
// Building the full theme list (ThemeChoices / LoadDir) still requires every file in the
// directory to parse — fix or remove broken files there so the dialog can open.
// On resolution failure it returns the built-in default alongside the error so startup can fall back
// while still surfacing the problem.
func Resolve(name, userDir string) (Theme, error) {
	if strings.TrimSpace(name) == "" {
		name = defaultName
	}

	if strings.TrimSpace(userDir) != "" {
		value, ok, err := lookupUserTheme(userDir, name)
		if err != nil {
			return defaultWithError(err)
		}
		if ok {
			return value, nil
		}
	}

	value, err := LoadBuiltIn(name)
	if err == nil {
		return value, nil
	}
	return defaultWithError(fmt.Errorf("theme %q is not available", name))
}

func defaultWithError(err error) (Theme, error) {
	value, defaultErr := LoadBuiltIn(defaultName)
	if defaultErr != nil {
		return Theme{}, fmt.Errorf("%w; additionally failed to load default theme: %v", err, defaultErr)
	}
	return value, err
}

// source is one decoded theme file, kept as the layers inheritance merges key by key.
type source struct {
	name    string
	palette map[string]any
	roles   map[string]any
	icons   map[string]string
	specs   map[string]styleSpec
}

var (
	defaultSourceOnce sync.Once
	defaultSourceVal  source
	defaultSourceErr  error
)

// defaultSource is the decoded embedded themes/default.toml, the base every theme inherits from.
// Callers must not modify its maps.
func defaultSource() (source, error) {
	defaultSourceOnce.Do(func() {
		data, err := themes.Files.ReadFile(defaultName + ".toml")
		if err != nil {
			defaultSourceErr = err
			return
		}
		defaultSourceVal, defaultSourceErr = decodeSource(data)
	})
	return defaultSourceVal, defaultSourceErr
}

// over returns s with o laid over it: [palette], [roles] and [icons] per key, styles per key with
// the whole style entry of o replacing s's (no field-level merge), a gfx trail o defines any index of
// replacing s's trail whole, and o's name.
func (s source) over(o source) source {
	out := source{
		name:    o.name,
		palette: maps.Clone(s.palette),
		roles:   maps.Clone(s.roles),
		icons:   maps.Clone(s.icons),
		specs:   maps.Clone(s.specs),
	}
	maps.Copy(out.palette, o.palette)
	maps.Copy(out.roles, o.roles)
	maps.Copy(out.icons, o.icons)
	for key := range o.specs {
		if trail := gfxTrailOf(key); trail != "" {
			for i := 0; i < 10; i++ {
				delete(out.specs, fmt.Sprintf("%s.%d", trail, i))
			}
		}
	}
	maps.Copy(out.specs, o.specs)
	return out
}

// parse loads one theme file on top of the embedded default theme (a theme file only needs the keys
// it changes). The file itself is validated strictly: unknown keys and non-role colours are errors.
func parse(data []byte) (Theme, error) {
	src, err := decodeSource(data)
	if err != nil {
		return Theme{}, err
	}
	base, err := defaultSource()
	if err != nil {
		return Theme{}, fmt.Errorf("built-in default theme: %w", err)
	}
	return build(base.over(src))
}

// decodeSource decodes and validates the structure of one theme file, without inheriting anything.
func decodeSource(data []byte) (source, error) {
	var raw map[string]any
	if _, err := toml.Decode(string(data), &raw); err != nil {
		return source{}, err
	}
	if _, ok := raw["styles"]; ok {
		return source{}, fmt.Errorf("[styles] is not supported; use [status], [menu], [panel], [dialog], [jobs], [message], [footer], and [fuzzy] sections")
	}
	for key := range raw {
		if key == "name" || key == "palette" || key == "roles" || key == "icons" {
			continue
		}
		if styleSectionRootSet[key] {
			continue
		}
		return source{}, fmt.Errorf("unknown field %q", key)
	}

	name, err := stringField(raw, "name")
	if err != nil {
		return source{}, err
	}
	if strings.TrimSpace(name) == "" {
		return source{}, fmt.Errorf("name is required")
	}
	palette, err := tableField(raw, "palette")
	if err != nil {
		return source{}, err
	}
	roles, err := tableField(raw, "roles")
	if err != nil {
		return source{}, err
	}
	specs, err := collectStyleSpecs(raw)
	if err != nil {
		return source{}, err
	}
	for key, spec := range specs {
		if spec.BG != "" && dialogSurfaceForegroundKeys[key] {
			return source{}, fmt.Errorf(`style %q: field "bg" is not allowed (background is merged at render time)`, key)
		}
	}
	icons, err := iconsField(raw)
	if err != nil {
		return source{}, err
	}
	return source{name: name, palette: palette, roles: roles, icons: icons, specs: specs}, nil
}

// dialogSurfaceForegroundKeys are the styles that may not set bg: the dialog surface is merged in at
// render time.
var dialogSurfaceForegroundKeys = map[string]bool{
	"dialog.option.inactive":                      true,
	"dialog.option.active":                        true,
	"dialog.option.active.selected":               true,
	"dialog.option.selected":                      true,
	"dialog.option.invalid":                       true,
	"dialog.option.disabled":                      true,
	"dialog.option.note":                          true,
	"dialog.status.selection_size":                true,
	"dialog.progress.label.on_fill":               true,
	"dialog.progress.label.on_track":              true,
	"dialog.button.active.accent":                 true,
	"dialog.button.active_destructive.accent":     true,
	"dialog.button.active.accent_alt":             true,
	"dialog.button.active_destructive.accent_alt": true,
}

// build resolves a merged source into a Theme. Every key of styleKeys must be present: themes
// inherit them from the default theme, so a miss means themes/default.toml is incomplete.
func build(src source) (Theme, error) {
	name, specs, icons := src.name, src.specs, src.icons
	palette, err := paletteField(src.palette)
	if err != nil {
		return Theme{}, err
	}
	roles, err := rolesField(src.roles, palette)
	if err != nil {
		return Theme{}, err
	}

	styles := map[string]tcell.Style{}
	for _, key := range styleKeys {
		spec, ok := specs[key]
		if !ok {
			return Theme{}, fmt.Errorf("missing style %q", key)
		}
		style, err := buildStyle(spec, roles)
		if err != nil {
			return Theme{}, fmt.Errorf("style %q: %w", key, err)
		}
		styles[key] = style
	}

	menuProgressDoneGfx, err := gfxTrail(specs, roles, "menu.progress.done.gfx")
	if err != nil {
		return Theme{}, err
	}
	menuProgressDeleteGfx, err := gfxTrail(specs, roles, "menu.progress.delete.gfx")
	if err != nil {
		return Theme{}, err
	}
	menuProgressRemoveGfx, err := gfxTrail(specs, roles, "menu.progress.remove.gfx")
	if err != nil {
		return Theme{}, err
	}
	panelFileIndex := fileIndexStateStyles(styles)

	panelFileIcons := map[string]tcell.Color{}
	barIcons := map[string]map[BarIconGroup]tcell.Color{}
	allowedPanelIconStyles := map[string]struct{}{
		"panel.active.row.cursor":                     {},
		"panel.active.row.cursor.selected":            {},
		"panel.active.row.cursor.unique":              {},
		"panel.inactive.row.cursor":                   {},
		"panel.inactive.row.cursor.selected":          {},
		"panel.carousel.inactive.row.cursor":          {},
		"panel.carousel.inactive.row.cursor.selected": {},
		"panel.blocked.row.cursor":                    {},
		"panel.blocked.row.cursor.selected":           {},
		"panel.row.cursor.range":                      {},
		"panel.row.cursor.range.selected":             {},
	}
	for key, spec := range specs {
		if spec.Icon == "" && len(spec.IconGroups) == 0 {
			continue
		}
		if _, isBar := diskUsageBarKeys[key]; isBar {
			if spec.Icon != "" {
				return Theme{}, fmt.Errorf("style %q: field \"icon\" on a disk-usage bar style must be a table of icon groups", key)
			}
			groups := map[BarIconGroup]tcell.Color{}
			for name, value := range spec.IconGroups {
				group := BarIconGroup(name)
				if _, ok := barIconGroups[group]; !ok {
					return Theme{}, fmt.Errorf("style %q: unknown icon group %q", key, name)
				}
				c, err := resolveRole("icon."+name, value, roles)
				if err != nil {
					return Theme{}, fmt.Errorf("style %q: %w", key, err)
				}
				groups[group] = c
			}
			barIcons[key] = groups
			continue
		}
		if _, ok := allowedPanelIconStyles[key]; !ok {
			return Theme{}, fmt.Errorf("style %q: field \"icon\" is only allowed on panel cursor row and disk-usage bar styles", key)
		}
		if len(spec.IconGroups) > 0 {
			return Theme{}, fmt.Errorf("style %q: field \"icon\" must be a color, icon groups are only for disk-usage bar styles", key)
		}
		iconColor, err := resolveRole("icon", spec.Icon, roles)
		if err != nil {
			return Theme{}, fmt.Errorf("style %q: %w", key, err)
		}
		panelFileIcons[key] = iconColor
	}
	var panelFileIconFG map[string]tcell.Color
	if len(panelFileIcons) > 0 {
		panelFileIconFG = panelFileIcons
	}
	var diskUsageBarIconFG map[string]map[BarIconGroup]tcell.Color
	if len(barIcons) > 0 {
		diskUsageBarIconFG = barIcons
	}

	return Theme{
		Name: name,

		MenuBarActive:        styles["menu.bar.active"],
		MenuBarInactive:      styles["menu.bar.inactive"],
		MenuBarSelected:      styles["menu.bar.selected"],
		MenuDropdown:         styles["menu.dropdown"],
		MenuDropdownSelected: styles["menu.dropdown.selected"],
		MenuDropdownFrame:    styles["menu.dropdown.frame"],
		MenuBarAccent:        styles["menu.bar.accent"],
		MenuDropdownAccent:   styles["menu.dropdown.accent"],
		MenuDropdownDisabled: styles["menu.dropdown.disabled"],
		MenuDetail:           styles["menu.detail"],
		MenuStatus:           styles["menu.status"],

		PanelActiveFrame:                    styles["panel.active.frame"],
		PanelInactiveFrame:                  styles["panel.inactive.frame"],
		PanelTargetFrame:                    styles["panel.target.frame"],
		PanelTargetTitle:                    styles["panel.target.title"],
		PanelTargetWarningFrame:             styles["panel.target.warning.frame"],
		PanelTargetWarningTitle:             styles["panel.target.warning.title"],
		PanelViMotionFrame:                  styles["panel.vimotion.frame"],
		PanelActiveSurface:                  styles["panel.active.surface"],
		PanelInactiveSurface:                styles["panel.inactive.surface"],
		PanelActiveTitle:                    styles["panel.active.title"],
		PanelInactiveTitle:                  styles["panel.inactive.title"],
		PanelActiveDiskUsageOverview:        styles["panel.active.disk_usage_overview"],
		PanelInactiveDiskUsageOverview:      styles["panel.inactive.disk_usage_overview"],
		PanelActiveHeader:                   styles["panel.active.header"],
		PanelActiveHeaderCarousel:           styles["panel.active.header.carousel"],
		PanelInactiveHeader:                 styles["panel.inactive.header"],
		PanelInactiveHeaderCarousel:         styles["panel.inactive.header.carousel"],
		PanelRowFile:                        styles["panel.row.file"],
		PanelRowDirectory:                   styles["panel.row.directory"],
		PanelRowSymlink:                     styles["panel.row.symlink"],
		PanelRowSelected:                    styles["panel.row.selected"],
		PanelRowInfo:                        styles["panel.row.info"],
		PanelDedupRowAllMarked:              styles["panel.dedup.row.all_marked"],
		PanelDedupRowCursorAllMarked:        styles["panel.dedup.row.cursor.all_marked"],
		PanelDedupRowKeep:                   styles["panel.dedup.row.keep"],
		PanelDedupRowCursorKeep:             styles["panel.dedup.row.cursor.keep"],
		PanelDedupRowMarkKeepSubtree:        styles["panel.dedup.row.mark.keep_subtree"],
		PanelDedupFullDir:                   styles["panel.dedup.full_dir"],
		PanelDedupFullDirContent:            styles["panel.dedup.full_dir_content"],
		PanelDedupFullDirHidden:             styles["panel.dedup.full_dir_hidden"],
		PanelDedupPotential:                 styles["panel.dedup.potential"],
		PanelRowMarkSelectionSubtree:        styles["panel.row.mark.selection_subtree"],
		PanelRowMarkNew:                     styles["panel.row.mark.new"],
		PanelRowMarkNewPrevious:             styles["panel.row.mark.new.previous"],
		PanelRowMarkNewOlder:                styles["panel.row.mark.new.older"],
		PanelRowMarkRenamed:                 styles["panel.row.mark.renamed"],
		PanelRowMarkNoPermission:            styles["panel.row.mark.no_permission"],
		PanelRowMarkPinned:                  styles["panel.row.mark.pinned"],
		PanelRowMarkOtherMatch:              styles["panel.row.mark.other_match"],
		PanelRowMarkOtherMatchCursor:        styles["panel.row.mark.other_match.cursor"],
		PanelRowMarkDuplicate:               styles["panel.row.mark.duplicate"],
		PanelRowMarkDuplicateCursor:         styles["panel.row.mark.duplicate.cursor"],
		PanelRowMarkJob:                     styles["panel.row.mark.job"],
		PanelRowMarkJobRead:                 styles["panel.row.mark.job.read"],
		PanelRowMarkJobMove:                 styles["panel.row.mark.job.move"],
		PanelRowMarkJobDelete:               styles["panel.row.mark.job.delete"],
		PanelRowMarkJobRemoving:             styles["panel.row.mark.job.removing"],
		PanelRowTreeConnector:               styles["panel.row.tree.connector"],
		PanelIconFolderOpen:                 styles["panel.icon.folder.open"],
		PanelIconFolderMount:                styles["panel.icon.folder.mount"],
		PanelText:                           styles["panel.text"],
		PanelHint:                           styles["panel.hint"],
		PanelEmpty:                          styles["panel.empty"],
		PanelRowMarkRangeAnchor:             styles["panel.row.mark.range_anchor"],
		PanelCursorRange:                    styles["panel.row.cursor.range"],
		PanelCursorRangeSelected:            styles["panel.row.cursor.range.selected"],
		PanelRowRange:                       styles["panel.row.range"],
		PanelRowRangeUnselect:               styles["panel.row.range.unselect"],
		PanelRowHover:                       styles["panel.row.hover"],
		PanelCursorActive:                   styles["panel.active.row.cursor"],
		PanelCursorActiveUnique:             styles["panel.active.row.cursor.unique"],
		PanelCursorInactive:                 styles["panel.inactive.row.cursor"],
		PanelActiveCursorSelected:           styles["panel.active.row.cursor.selected"],
		PanelInactiveCursorSelected:         styles["panel.inactive.row.cursor.selected"],
		PanelCarouselInactiveCursor:         styles["panel.carousel.inactive.row.cursor"],
		PanelCarouselInactiveCursorSelected: styles["panel.carousel.inactive.row.cursor.selected"],
		PanelStatusSync:                     styles["panel.status.sync"],
		PanelStatusSelected:                 styles["panel.status.selected"],
		PanelStatusDotfilesHidden:           styles["panel.status.dotfiles_hidden"],
		PanelStatusGitignore:                styles["panel.status.gitignore"],
		PanelStatusStash:                    styles["panel.status.stash"],
		PanelStatusFindParked:               styles["panel.status.find_parked"],
		PanelStatusEntryCount:               styles["panel.status.entry_count"],
		PanelStatusEntryFilter:              styles["panel.status.entry_filter"],
		PanelStatusSelectionSize:            styles["panel.status.selection_size"],
		PanelStatusOtherPanel:               styles["panel.status.other_panel"],
		PanelStatusImageSixel:               styles["panel.status.image_sixel"],
		PanelStatusImageSixelTmux:           styles["panel.status.image_sixel_tmux"],
		PanelScrollbarTrack:                 styles["panel.scrollbar.track"],
		PanelScrollbarThumb:                 styles["panel.scrollbar.thumb"],
		PanelScrollbarMatch:                 styles["panel.scrollbar.match"],
		PanelFileIconFG:                     panelFileIconFG,
		DiskUsageBarIconFG:                  diskUsageBarIconFG,

		PanelBlockedFrame:             styles["panel.blocked.frame"],
		PanelBlockedSurface:           styles["panel.blocked.surface"],
		PanelBlockedTitle:             styles["panel.blocked.title"],
		PanelBlockedDiskUsageOverview: styles["panel.blocked.disk_usage_overview"],
		PanelBlockedHeader:            styles["panel.blocked.header"],
		PanelBlockedHeaderCarousel:    styles["panel.blocked.header.carousel"],
		PanelBlockedRowFile:           styles["panel.blocked.row.file"],
		PanelBlockedRowDirectory:      styles["panel.blocked.row.directory"],
		PanelBlockedRowSymlink:        styles["panel.blocked.row.symlink"],
		PanelBlockedRowSelected:       styles["panel.blocked.row.selected"],
		PanelBlockedText:              styles["panel.blocked.text"],
		PanelBlockedCursor:            styles["panel.blocked.row.cursor"],
		PanelBlockedCursorSelected:    styles["panel.blocked.row.cursor.selected"],
		PanelTabActive:                styles["panel.tab.active"],
		PanelTabInactive:              styles["panel.tab.inactive"],
		PanelTabBlocked:               styles["panel.tab.blocked"],
		PanelTabActiveNumber:          styles["panel.tab.active.number"],
		PanelTabInactiveNumber:        styles["panel.tab.inactive.number"],
		PanelTabCovered:               styles["panel.tab.covered"],
		PanelTabQuickView:             styles["panel.tab.quick_view"],

		StatusScanning:                   styles["status.scanning"],
		StatusQueued:                     styles["status.queued"],
		StatusRunning:                    styles["status.running"],
		StatusPaused:                     styles["status.paused"],
		StatusDecision:                   styles["status.decision"],
		StatusFailed:                     styles["status.failed"],
		StatusCanceling:                  styles["status.canceling"],
		StatusCanceled:                   styles["status.canceled"],
		StatusCompleted:                  styles["status.completed"],
		PanelIconFolderExcluded:          styles["panel.icon.folder.excluded"],
		PanelIconPreviewWarm:             styles["panel.icon.preview.warm"],
		PanelIconPreviewCold:             styles["panel.icon.preview.cold"],
		PanelIconBrokenLink:              styles["panel.icon.broken_link"],
		MenuProgressDone:                 styles["menu.progress.done"],
		MenuProgressRemaining:            styles["menu.progress.remaining"],
		MenuProgressDoneGfx:              menuProgressDoneGfx,
		MenuProgressDeleteGfx:            menuProgressDeleteGfx,
		MenuProgressRemoveGfx:            menuProgressRemoveGfx,
		MenuPillText:                     styles["menu.pill.text"],
		MenuPillSpeed:                    styles["menu.pill.speed"],
		MenuPillDivider:                  styles["menu.pill.divider"],
		MenuPillAlert:                    styles["menu.pill.alert"],
		MenuStatusSeparator:              styles["menu.status.separator"],
		PanelUsageNormal:                 styles["panel.usage.normal"],
		PanelUsageSelected:               styles["panel.usage.selected"],
		PanelUsageCursorActive:           styles["panel.active.usage.cursor"],
		PanelUsageCursorInactive:         styles["panel.inactive.usage.cursor"],
		PanelActiveUsageCursorSelected:   styles["panel.active.usage.cursor.selected"],
		PanelInactiveUsageCursorSelected: styles["panel.inactive.usage.cursor.selected"],

		PanelGitNotModified: styles["panel.git.not_modified"],
		PanelGitNew:         styles["panel.git.new"],
		PanelGitModified:    styles["panel.git.modified"],
		PanelGitDeleted:     styles["panel.git.deleted"],
		PanelGitRenamed:     styles["panel.git.renamed"],
		PanelGitTypechange:  styles["panel.git.typechange"],
		PanelGitIgnored:     styles["panel.git.ignored"],
		PanelGitConflicted:  styles["panel.git.conflicted"],
		PanelFileIndex:      panelFileIndex,
		PanelMetaWarn:       styles["panel.meta.warn"],
		PanelMetaCritical:   styles["panel.meta.critical"],

		FuzzyInput:           styles["fuzzy.input"],
		FuzzyInputNomatch:    styles["fuzzy.input.nomatch"],
		FuzzyHighlight:       styles["fuzzy.highlight"],
		FuzzyHighlightCursor: styles["fuzzy.highlight.cursor"],

		DialogFrame:                            styles["dialog.frame"],
		DialogTitle:                            styles["dialog.title"],
		DialogText:                             styles["dialog.text"],
		DialogSurface:                          styles["dialog.surface"],
		DialogTextSelect:                       styles["dialog.text_select"],
		DialogAccent:                           styles["dialog.accent"],
		DialogAccentAlt:                        styles["dialog.accent_alt"],
		DialogSearchIcon:                       styles["dialog.search_icon"],
		DialogInputActive:                      styles["dialog.input.active"],
		DialogInputActivePlaceholder:           styles["dialog.input.active.placeholder"],
		DialogInputActiveError:                 styles["dialog.input.active.error"],
		DialogInputInactive:                    styles["dialog.input.inactive"],
		DialogInputInactivePlaceholder:         styles["dialog.input.inactive.placeholder"],
		DialogInputInactiveError:               styles["dialog.input.inactive.error"],
		DialogButtonInactive:                   styles["dialog.button.inactive"],
		DialogButtonActive:                     styles["dialog.button.active"],
		DialogButtonActiveDestructive:          styles["dialog.button.active_destructive"],
		DialogButtonInactiveCaps:               buttonCaps(styles, "inactive"),
		DialogButtonActiveCaps:                 buttonCaps(styles, "active"),
		DialogButtonActiveDestructiveCaps:      buttonCaps(styles, "active_destructive"),
		DialogButtonActiveAccent:               styles["dialog.button.active.accent"],
		DialogButtonActiveDestructiveAccent:    styles["dialog.button.active_destructive.accent"],
		DialogButtonActiveAccentAlt:            styles["dialog.button.active.accent_alt"],
		DialogButtonActiveDestructiveAccentAlt: styles["dialog.button.active_destructive.accent_alt"],
		DialogOptionInactive:                   styles["dialog.option.inactive"],
		DialogOptionActive:                     styles["dialog.option.active"],
		DialogOptionActiveSelected:             styles["dialog.option.active.selected"],
		DialogOptionSelected:                   styles["dialog.option.selected"],
		DialogOptionInvalid:                    styles["dialog.option.invalid"],
		DialogOptionDisabled:                   styles["dialog.option.disabled"],
		DialogOptionNote:                       styles["dialog.option.note"],
		DialogStatusSelectionSize:              styles["dialog.status.selection_size"],
		DialogProgressTrack:                    styles["dialog.progress.track"],
		DialogProgressFill:                     styles["dialog.progress.fill"],
		DialogProgressLabelOnFill:              styles["dialog.progress.label.on_fill"],
		DialogProgressLabelOnTrack:             styles["dialog.progress.label.on_track"],
		DialogMassRenameBefore:                 styles["dialog.massrename.before"],
		DialogMassRenameBeforeRemoved:          styles["dialog.massrename.before.removed"],
		DialogMassRenameBeforeReplaced:         styles["dialog.massrename.before.replaced"],
		DialogMassRenameAfter:                  styles["dialog.massrename.after"],
		DialogMassRenameAfterAdded:             styles["dialog.massrename.after.added"],
		DialogMassRenameAfterError:             styles["dialog.massrename.after.error"],
		DialogHelpSection:                      styles["dialog.help.section"],
		DialogHelpKey:                          styles["dialog.help.key"],
		DialogCompletionItem:                   styles["dialog.completion.item"],
		DialogCompletionItemSelected:           styles["dialog.completion.item.selected"],
		DialogCompletionMatch:                  styles["dialog.completion.match"],
		DialogCompletionMatchSelected:          styles["dialog.completion.match.selected"],
		TooltipText:                            styles["tooltip.text"],
		TooltipInfo:                            styles["tooltip.info"],
		PreviewSearchIcon:                      styles["preview.search_icon"],

		LeaderMenuSurface:  styles["leader_menu.surface"],
		LeaderMenuGroup:    styles["leader_menu.group"],
		LeaderMenuKey:      styles["leader_menu.key"],
		LeaderMenuArrow:    styles["leader_menu.arrow"],
		LeaderMenuLabel:    styles["leader_menu.label"],
		LeaderMenuDisabled: styles["leader_menu.disabled"],
		LeaderMenuHover:    styles["leader_menu.hover"],

		MessageInfo:        styles["message.info"],
		MessageWarn:        styles["message.warn"],
		MessageError:       styles["message.error"],
		MessageErrorText:   styles["message.error_text"],
		MessageWarnText:    styles["message.warn_text"],
		MessageInfoText:    styles["message.info_text"],
		MessageSuccessText: styles["message.success_text"],
		MessageSweep:       styles["message.sweep"],
		MessageSuccess:     styles["message.success"],

		JobsRow:            styles["jobs.row"],
		JobsHeader:         styles["jobs.header"],
		JobsHeaderInactive: styles["jobs.header.inactive"],
		JobsRowHover:       styles["jobs.row.hover"],

		JobsProgressTrack:        styles["jobs.progress.track"],
		JobsProgressFill:         styles["jobs.progress.fill"],
		JobsProgressLabelOnFill:  styles["jobs.progress.label.on_fill"],
		JobsProgressLabelOnTrack: styles["jobs.progress.label.on_track"],

		JobsDetailLabel: styles["jobs.detail.label"],
		JobsDetailText:  styles["jobs.detail.text"],
		JobsDetailPlot:  styles["jobs.detail.plot"],
		JobsOutputText:  styles["jobs.output.text"],

		JobsProgressInactiveTrack:        styles["jobs.progress.inactive.track"],
		JobsProgressInactiveFill:         styles["jobs.progress.inactive.fill"],
		JobsProgressInactiveLabelOnFill:  styles["jobs.progress.inactive.label.on_fill"],
		JobsProgressInactiveLabelOnTrack: styles["jobs.progress.inactive.label.on_track"],

		JobsProgressCompletedFill: styles["jobs.progress.completed.fill"],

		JobsOperationSuccess: styles["jobs.operations.success"],
		JobsOperationFailed:  styles["jobs.operations.failed"],
		JobsOperationSkipped: styles["jobs.operations.skipped"],

		CompareHashing:     styles["compare.hashing"],
		CompareEqual:       styles["compare.equal"],
		CompareContentDiff: styles["compare.content_diff"],

		Icons:   icons,
		palette: palette,
		roles:   roles,

		FooterKey:         styles["footer.key"],
		FooterLabel:       styles["footer.label"],
		FooterLabelShift:  styles["footer.label.shift"],
		FooterHover:       styles["footer.hover"],
		FooterHoverActive: styles["footer.hover.active"],

		TerminalText: styles["terminal.text"],
	}, nil
}

func stringField(raw map[string]any, key string) (string, error) {
	value, ok := raw[key]
	if !ok {
		return "", fmt.Errorf("%s is required", key)
	}
	text, ok := value.(string)
	if !ok {
		return "", fmt.Errorf("%s must be a string", key)
	}
	return text, nil
}

func iconsField(raw map[string]any) (map[string]string, error) {
	value, ok := raw["icons"]
	if !ok {
		return map[string]string{}, nil
	}
	table, ok := value.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("icons must be a table")
	}
	icons := map[string]string{}
	for name, rawValue := range table {
		if err := collectIconEntry(name, rawValue, icons); err != nil {
			return nil, err
		}
	}
	return icons, nil
}

// collectIconEntry stores one leaf string at fullKey, or recurses into nested tables.
// A value of { icon = "…" } (only key) remains supported as a leaf for a single entry.
func collectIconEntry(fullKey string, rawValue any, icons map[string]string) error {
	switch v := rawValue.(type) {
	case string:
		icons[fullKey] = v
		return nil
	case map[string]any:
		if len(v) == 0 {
			return fmt.Errorf("icons.%s: empty table", fullKey)
		}
		if icon, ok := v["icon"]; ok {
			if len(v) != 1 {
				return fmt.Errorf("icons.%s: use nested tables when defining multiple keys; { icon = \"...\" } must be the only entry", fullKey)
			}
			iconStr, ok := icon.(string)
			if !ok {
				return fmt.Errorf("icons.%s.icon must be a string", fullKey)
			}
			icons[fullKey] = iconStr
			return nil
		}
		for childName, childVal := range v {
			if err := collectIconEntry(fullKey+"."+childName, childVal, icons); err != nil {
				return err
			}
		}
		return nil
	default:
		return fmt.Errorf("icons.%s: must be a string, nested table of strings, or inline { icon = \"...\" }", fullKey)
	}
}

func parsePaletteEntry(rawValue any) (tcell.Color, error) {
	switch v := rawValue.(type) {
	case string:
		if strings.EqualFold(strings.TrimSpace(v), "default") {
			return tcell.ColorDefault, nil
		}
		return ParseHexColor(v)
	case int64:
		if v < 0 || v > 255 {
			return tcell.ColorDefault, fmt.Errorf("ANSI palette index must be 0-255, got %d", v)
		}
		return tcell.PaletteColor(int(v)), nil
	case int:
		if v < 0 || v > 255 {
			return tcell.ColorDefault, fmt.Errorf("ANSI palette index must be 0-255, got %d", v)
		}
		return tcell.PaletteColor(v), nil
	default:
		return tcell.ColorDefault, fmt.Errorf("must be \"default\", #RRGGBB hex string, or ANSI palette index 0-255")
	}
}

func collectStyleSpecs(raw map[string]any) (map[string]styleSpec, error) {
	specs := map[string]styleSpec{}
	for _, root := range styleSectionRoots {
		value, ok := raw[root]
		if !ok {
			continue
		}
		table, ok := value.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("%s must be a table", root)
		}
		if err := flattenStyleSpecs(root, table, specs); err != nil {
			return nil, err
		}
	}
	for key := range specs {
		if !styleKeySet[key] && gfxTrailOf(key) == "" {
			return nil, fmt.Errorf("unknown style %q", key)
		}
	}
	return specs, nil
}

func flattenStyleSpecs(prefix string, table map[string]any, specs map[string]styleSpec) error {
	specFields := map[string]any{}
	for key, value := range table {
		nextKey := key
		if prefix != "" {
			nextKey = prefix + "." + key
		}
		if isStyleField(key) {
			if child, ok := value.(map[string]any); ok && isNestedStyleSubtree(child) {
				if err := flattenStyleSpecs(nextKey, child, specs); err != nil {
					return err
				}
				continue
			}
			specFields[key] = value
			continue
		}
		child, ok := value.(map[string]any)
		if !ok {
			return fmt.Errorf("style %q must be a table", nextKey)
		}
		if key == "base" && prefix != "" {
			nextKey = prefix // X.base sets style X (TOML cannot extend the inline table X)
		}
		if err := flattenStyleSpecs(nextKey, child, specs); err != nil {
			return err
		}
	}
	if len(specFields) > 0 {
		if prefix == "" {
			return fmt.Errorf("styles root cannot contain style fields")
		}
		spec, err := decodeStyleSpec(prefix, specFields)
		if err != nil {
			return err
		}
		if _, dup := specs[prefix]; dup {
			return fmt.Errorf("style %q is set twice (as itself and as .base)", prefix)
		}
		specs[prefix] = spec
	}
	return nil
}

func isNestedStyleSubtree(table map[string]any) bool {
	for key, value := range table {
		if isStyleField(key) {
			return false
		}
		if _, ok := value.(map[string]any); !ok {
			return false
		}
	}
	return len(table) > 0
}

func isStyleField(key string) bool {
	switch key {
	case "fg", "bg", "bold", "underline", "reverse", "icon":
		return true
	default:
		return false
	}
}

func decodeStyleSpec(key string, table map[string]any) (styleSpec, error) {
	var spec styleSpec
	for field, value := range table {
		switch field {
		case "fg":
			text, ok := value.(string)
			if !ok {
				return styleSpec{}, fmt.Errorf("style %q fg must be a string", key)
			}
			spec.FG = text
		case "bg":
			text, ok := value.(string)
			if !ok {
				return styleSpec{}, fmt.Errorf("style %q bg must be a string", key)
			}
			spec.BG = text
		case "bold":
			flag, ok := value.(bool)
			if !ok {
				return styleSpec{}, fmt.Errorf("style %q bold must be a bool", key)
			}
			spec.Bold = flag
		case "underline":
			flag, ok := value.(bool)
			if !ok {
				return styleSpec{}, fmt.Errorf("style %q underline must be a bool", key)
			}
			spec.Underline = flag
		case "icon":
			switch v := value.(type) {
			case string:
				spec.Icon = v
			case map[string]any:
				spec.IconGroups = map[string]string{}
				for group, c := range v {
					text, ok := c.(string)
					if !ok {
						return styleSpec{}, fmt.Errorf("style %q icon.%s must be a string", key, group)
					}
					spec.IconGroups[group] = text
				}
			default:
				return styleSpec{}, fmt.Errorf("style %q icon must be a string or a table", key)
			}
		case "reverse":
			flag, ok := value.(bool)
			if !ok {
				return styleSpec{}, fmt.Errorf("style %q reverse must be a bool", key)
			}
			spec.Reverse = flag
		default:
			return styleSpec{}, fmt.Errorf("style %q has unknown field %q", key, field)
		}
	}
	return spec, nil
}

// gfxTrail loads consecutive gradient keys prefix.0 .. prefix.9, stopping at the
// first missing index so a theme can define a short trail without sparse holes.
func gfxTrail(specs map[string]styleSpec, roles map[string]tcell.Color, prefix string) ([]tcell.Style, error) {
	var out []tcell.Style
	for i := 0; i < 10; i++ {
		key := fmt.Sprintf("%s.%d", prefix, i)
		spec, ok := specs[key]
		if !ok {
			break
		}
		style, err := buildStyle(spec, roles)
		if err != nil {
			return nil, fmt.Errorf("style %q: %w", key, err)
		}
		out = append(out, style)
	}
	return out, nil
}

func buildStyle(spec styleSpec, roles map[string]tcell.Color) (tcell.Style, error) {
	style := tcell.StyleDefault
	if spec.FG != "" {
		color, err := resolveRole("fg", spec.FG, roles)
		if err != nil {
			return tcell.Style{}, err
		}
		style = style.Foreground(color)
	}
	if spec.BG != "" {
		color, err := resolveRole("bg", spec.BG, roles)
		if err != nil {
			return tcell.Style{}, err
		}
		style = style.Background(color)
	}
	if spec.Bold {
		style = style.Bold(true)
	}
	if spec.Underline {
		style = style.Underline(true)
	}
	if spec.Reverse {
		style = style.Reverse(true)
	}
	return style, nil
}

// ResolveColor resolves a color named outside the theme file (status commands, folder colors):
// a role name first, then a [palette] name, then "#RRGGBB" or "default".
func (t *Theme) ResolveColor(value string) (tcell.Color, error) {
	value = strings.TrimSpace(value)
	if c, ok := t.roles[value]; ok {
		return c, nil
	}
	if c, ok := t.palette[value]; ok {
		return c, nil
	}
	if strings.HasPrefix(value, "#") {
		return ParseHexColor(value)
	}
	if strings.EqualFold(value, "default") {
		return tcell.ColorDefault, nil
	}
	return tcell.ColorDefault, fmt.Errorf("unknown color %q", value)
}

func ParseHexColor(value string) (tcell.Color, error) {
	if len(value) != 7 || value[0] != '#' {
		return tcell.ColorDefault, fmt.Errorf("expected #RRGGBB, got %q", value)
	}
	if _, err := strconv.ParseUint(value[1:], 16, 32); err != nil {
		return tcell.ColorDefault, fmt.Errorf("invalid hex color %q", value)
	}
	return tcell.GetColor(value), nil
}

func makeStyleKeySet(keys []string) map[string]bool {
	set := make(map[string]bool, len(keys))
	for _, key := range keys {
		set[key] = true
	}
	return set
}

func themeLabel(name string) string {
	if label := builtInThemeLabels[name]; label != "" {
		return label
	}
	label := strings.ReplaceAll(name, "-", " ")
	words := strings.Fields(label)
	for i, word := range words {
		words[i] = strings.ToUpper(word[:1]) + word[1:]
	}
	if len(words) == 0 {
		return name
	}
	return strings.Join(words, " ")
}

// icon is the [icons] value of key (trimmed), or its iconASCII text when UseNerdfontIcons is false;
// "" when unset, which only a hand-built zero Theme leaves: a loaded theme inherits every key from
// themes/default.toml.
func (t *Theme) icon(key string) string {
	if !t.UseNerdfontIcons {
		if text, ok := iconASCII[key]; ok {
			return text
		}
	}
	return strings.TrimSpace(t.Icons[key])
}

// iconRune is the first rune of icon(key), 0 when unset.
func (t *Theme) iconRune(key string) rune {
	for _, r := range t.icon(key) {
		return r
	}
	return 0
}
