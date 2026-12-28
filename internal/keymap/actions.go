package keymap

import (
	"slices"

	"github.com/paranoidi/paras-commander/internal/config"
)

// Action identifiers are the keybindings.toml keys (single-stroke bindings only in v1).
const (
	ActionAppQuit          = "app.quit"
	ActionAppQuitImmediate = "app.quit-immediate"
	ActionAppOpenMenu      = "app.open-menu"
	ActionAppShowHelp      = "app.show-help"
	ActionAppUserMenu      = "app.user-menu"
	ActionAppUserMenuEdit  = "app.user-menu-edit"
	ActionAppLeaderMenu    = "app.leader-menu"
	ActionAppCopyMenu      = "app.copy-menu"
	ActionAppDropToShell   = "app.drop-to-shell"

	ActionClipboardCopyFileURL            = "clipboard.copy-file-url"
	ActionClipboardCopyDirURL             = "clipboard.copy-dir-url"
	ActionClipboardCopyFilename           = "clipboard.copy-filename"
	ActionClipboardCopyFilenameWithoutExt = "clipboard.copy-filename-without-ext"
	ActionClipboardCopyFileContents       = "clipboard.copy-file-contents"
	ActionClipboardGitMenu                = "clipboard.git-menu"
	ActionClipboardCopyGitFilePath        = "clipboard.copy-git-file-path"
	ActionClipboardCopyGitDirPath         = "clipboard.copy-git-dir-path"
	// ActionAppShellInsertPaths puts the selected/focused paths on the persistent
	// subshell's command line and enters the shell.
	ActionAppShellInsertPaths = "app.shell-insert-paths"

	// ActionTerminalTogglePanel shows/hides the embedded terminal panel strip
	// (does not change focus).
	ActionTerminalTogglePanel = "terminal.toggle-panel"
	// ActionTerminalFocus toggles keyboard focus into/out of the terminal panel,
	// opening it first if it is hidden.
	ActionTerminalFocus = "terminal.focus"
	// ActionTerminalGrow / ActionTerminalShrink resize the terminal panel while it has focus
	// ([terminal] context only).
	ActionTerminalGrow   = "terminal.grow"
	ActionTerminalShrink = "terminal.shrink"

	ActionPanelSwitch            = "panel.switch"
	ActionPanelViMotionToggle    = "panel.vi-motion-toggle"
	ActionNavUp                  = "nav.up"
	ActionNavDown                = "nav.down"
	ActionNavPageUp              = "nav.page-up"
	ActionNavPageDown            = "nav.page-down"
	ActionNavTop                 = "nav.top"
	ActionNavBottom              = "nav.bottom"
	ActionNavOpen                = "nav.open"
	ActionNavOpenCurrent         = "nav.open-current"
	ActionNavParent              = "nav.parent"
	ActionNavHome                = "nav.home"
	ActionNavForward             = "nav.forward"
	ActionNavBackward            = "nav.backward"
	ActionNavNavigateTo          = "nav.navigate-to"
	ActionPanelHistoryDialog     = "panel.history-dialog"
	ActionPanelGitFilterMenu     = "panel.git-filter-menu"
	ActionPanelFolderColorMenu   = "panel.folder-color-menu"
	ActionPanelHistoryBothPanels = "panel.history-both-panels"
	// ActionHelpTextEditKeys is bound via [dialog.help], not [main].
	ActionHelpTextEditKeys = "help.text-edit-keys"
	// ActionHelpLegend is bound via [dialog.help], not [main].
	ActionHelpLegend = "help.legend"
	// ActionHelpFindByKey is bound via [dialog.help], not [main].
	ActionHelpFindByKey = "help.find-by-key"
	// ActionUserMenuBack is bound via [dialog.user_menu], not [main].
	ActionUserMenuBack = "usermenu.back"
	// ActionEditConfig is bound via [dialog.user_menu], [dialog.columns] and [dialog.config], not [main].
	ActionEditConfig                       = "ui.edit-config"
	ActionPanelFindDialog                  = "panel.find-dialog"
	ActionPanelJumpDialog                  = "panel.jump-dialog"
	ActionFindView                         = "find.view"
	ActionFindEdit                         = "find.edit"
	ActionFindSelectAll                    = "find.select-all"
	ActionFindUnselectAll                  = "find.unselect-all"
	ActionFindSelectGroup                  = "find.select-group"
	ActionFindUnselectGroup                = "find.unselect-group"
	ActionFindSelectParentDirs             = "find.select-parent-dirs"
	ActionFindToggleAdvanced               = "find.toggle-advanced"
	ActionFindCycleMatchMode               = "find.cycle-match-mode"
	ActionFindResetAdvanced                = "find.reset-advanced"
	ActionPanelRefresh                     = "panel.refresh"
	ActionPanelSelectToggle                = "panel.select-toggle"
	ActionPanelSelectRange                 = "panel.select-range"
	ActionPanelSelectGroup                 = "panel.select-group"
	ActionPanelUnselectGroup               = "panel.unselect-group"
	ActionPanelInvertSelection             = "panel.invert-selection"
	ActionPanelClearSelection              = "panel.clear-selection"
	ActionPanelStashToggle                 = "panel.stash-toggle"
	ActionPanelSortDialog                  = "panel.sort-dialog"
	ActionPanelCycleSort                   = "panel.cycle-sort"
	ActionPanelCycleColumnProfile          = "panel.cycle-column-profile"
	ActionPanelToggleCarousel              = "panel.toggle-carousel"
	ActionPanelToggleTree                  = "panel.toggle-tree"
	ActionPanelTreeExpand                  = "panel.tree-expand"
	ActionPanelTreeCollapse                = "panel.tree-collapse"
	ActionPanelTreeCollapseAll             = "panel.tree-collapse-all"
	ActionPanelTreeCollapseAllFull         = "panel.tree-collapse-all-full"
	ActionPanelTreeExpandAllShallow        = "panel.tree-expand-all-shallow"
	ActionPanelTreeExpandAllFull           = "panel.tree-expand-all-full"
	ActionPanelTreePrevSiblingDir          = "panel.tree-prev-sibling-dir"
	ActionPanelTreeNextSiblingDir          = "panel.tree-next-sibling-dir"
	ActionPanelToggleZoomActivePanel       = "panel.toggle-zoom-active-panel"
	ActionPanelToggleSplitOrientation      = "panel.toggle-split-orientation"
	ActionPanelSwapPanes                   = "panel.swap-panes"
	ActionPanelReverseSort                 = "panel.reverse-sort"
	ActionPanelFilterOpen                  = "panel.filter-open"
	ActionPanelToggleHidden                = "panel.toggle-hidden"
	ActionPanelCloseTab                    = "panel.close-tab"
	ActionPanelNextTab                     = "panel.next-tab"
	ActionPanelPrevTab                     = "panel.prev-tab"
	ActionGitStage                         = "git.stage"
	ActionGitUnstage                       = "git.unstage"
	ActionGitUntrack                       = "git.untrack"
	ActionBookmarkOpen                     = "bookmark.open"
	ActionBookmarkAdd                      = "bookmark.add"
	ActionBookmarkDelete                   = "bookmark.delete"
	ActionPanelDiskUsageScan               = "panel.disk-usage-scan"
	ActionPanelDiskUsageClear              = "panel.disk-usage-clear"
	ActionPanelDirSize                     = "panel.dir-size"
	ActionPanelFocusSelected               = "panel.focus-selected"
	ActionPanelSelectedToggleTree          = "panel.selected-toggle-tree" // bound via [selected], not [main]
	ActionPanelOpenSelectedRoot            = "panel.open-selected-root"
	ActionPanelSelectParentDirs            = "panel.select-parent-dirs"
	ActionPanelToggleHideInactive          = "panel.toggle-hide-inactive"
	ActionPanelExternalBrowser             = "panel.external-browser"
	ActionPanelOpenDirInOther              = "panel.open-dir-in-other"
	ActionPanelOpenDirInOtherFocus         = "panel.open-dir-in-other-focus"
	ActionPanelOpenActivePathInOther       = "panel.open-active-path-in-other"
	ActionPanelOpenParentInOther           = "panel.open-parent-in-other"
	ActionPanelOpenDirInOtherNewTab        = "panel.open-dir-in-other-new-tab"
	ActionPanelOpenActivePathInOtherNewTab = "panel.open-active-path-in-other-new-tab"
	ActionPanelToggleSync                  = "panel.toggle-sync"
	ActionPanelColumns                     = "panel.columns"
	ActionPanelMetaEdit                    = "panel.meta-edit"
	ActionColumnsSaveProfile               = "panel.columns.save-profile"    // bound via [dialog.columns], not [main]
	ActionColumnsLoadProfile               = "panel.columns.load-profile"    // bound via [dialog.columns], not [main]
	ActionColumnsDeleteProfile             = "panel.columns.delete-profile"  // bound via [dialog.columns], not [main]
	ActionColumnsDefaultProfile            = "panel.columns.default-profile" // bound via [dialog.columns], not [main]
	ActionPatternLoad                      = "panel.pattern.load"            // bound via [dialog.pattern], not [main]
	ActionPatternSave                      = "panel.pattern.save"            // bound via [dialog.pattern], not [main]
	ActionPatternHistory                   = "panel.pattern.history"         // bound via [dialog.pattern], not [main]
	ActionPatternDelete                    = "panel.pattern.delete"          // bound via [dialog.pattern], not [main]
	ActionThemePrevPreview                 = "theme.prev-preview"            // bound via [dialog.theme], not [main]
	ActionThemeNextPreview                 = "theme.next-preview"            // bound via [dialog.theme], not [main]
	ActionThemeToggleAutoReload            = "theme.toggle-auto-reload"      // bound via [dialog.theme], not [main]
	ActionPanelComparePanels               = "panel.compare-panels"
	ActionPanelFindDuplicates              = "panel.find-duplicates"
	ActionPanelFilterDialog                = "panel.filter-dialog"

	// Pin dialog: an ad-hoc, session-only pin list of files/directories, added/removed from
	// the main panel, Find dialog, Compare view, and Dedup view.
	ActionPanelPinDialog = "panel.pin-dialog"
	ActionPanelPinToggle = "panel.pin-toggle"
	ActionPinRemove      = "pin.remove"
	ActionPinRemoveAll   = "pin.remove-all"
	ActionPinView        = "pin.view"

	// Compare view
	ActionCompareClose           = "compare.close"
	ActionCompareCycleFilter     = "compare.cycle-filter"
	ActionCompareResetFilter     = "compare.reset-filter"
	ActionCompareFilterDialog    = "compare.filter-dialog"
	ActionCompareRefresh         = "compare.refresh"
	ActionCompareMerge           = "compare.merge"
	ActionCompareToggleEmpty     = "compare.toggle-empty"
	ActionCompareRelocatedName   = "compare.relocated-name"
	ActionCompareRename          = "compare.rename"
	ActionCompareMassRename      = "compare.mass-rename"
	ActionCompareFilterLeftOnly  = "compare.filter-left-only"
	ActionCompareFilterRightOnly = "compare.filter-right-only"
	ActionCompareFilterModified  = "compare.filter-modified"
	ActionCompareFilterRelocated = "compare.filter-relocated"
	ActionCompareFilterAll       = "compare.filter-all"
	// ActionCompareSelectSaveDefault is bound via [dialog.compare_select], not [compare].
	ActionCompareSelectSaveDefault = "compare.select.save-default"

	// Find unique files view
	ActionUniqueClose          = "unique.close"
	ActionUniqueToggleNode     = "unique.toggle-node"
	ActionUniqueCollapse       = "unique.collapse"
	ActionUniqueCollapseAll    = "unique.collapse-all"
	ActionUniqueExpandAll      = "unique.expand-all"
	ActionUniquePrevDir        = "unique.prev-dir"
	ActionUniqueNextDir        = "unique.next-dir"
	ActionUniquePrevPane       = "unique.prev-pane"
	ActionUniqueHashUnverified = "unique.hash-unverified"

	// Other copies view
	ActionCopiesClose    = "copies.close"
	ActionCopiesPrevPane = "copies.prev-pane"

	// Dedup (find-duplicates) view
	ActionDedupClose          = "dedup.close"
	ActionDedupToggleSort     = "dedup.toggle-sort"
	ActionDedupToggleEmpty    = "dedup.toggle-empty"
	ActionDedupFilterDialog   = "dedup.filter-dialog"
	ActionDedupToggleNode     = "dedup.toggle-node"
	ActionDedupCollapse       = "dedup.collapse"
	ActionDedupToggleTree     = "dedup.toggle-tree"
	ActionDedupCollapseAll    = "dedup.collapse-all"
	ActionDedupExpandAll      = "dedup.expand-all"
	ActionDedupExpandCopies   = "dedup.expand-copies"
	ActionDedupCollapseCopies = "dedup.collapse-copies"
	ActionDedupPrevDir        = "dedup.prev-dir"
	ActionDedupNextDir        = "dedup.next-dir"
	ActionDedupMarkKeep       = "dedup.mark-keep"
	ActionDedupCompare        = "dedup.compare"
	ActionDedupPrevPane       = "dedup.prev-pane"
	ActionDedupHashPotential  = "dedup.hash-potential"

	// Dialog actions
	ActionDialogNext = "ui.next-field"
	ActionDialogPrev = "ui.prev-field"

	// File operations
	ActionFileRename = "file.rename"
	// ActionFileRenameOpenSanitize / ActionFileRenameOpenSlugify are bound via
	// [dialog.rename], not [main].
	ActionFileRenameOpenSanitize = "file.rename.open-sanitize"
	ActionFileRenameOpenSlugify  = "file.rename.open-slugify"
	ActionFileRenameOpenEncoding = "file.rename.open-encoding"
	// ActionFileMassRenameSavePattern / ActionFileMassRenameLoadPattern / ActionFileMassRenameHistory /
	// ActionFileMassRenameDeletePattern are bound via [dialog.mass_rename], not [main].
	ActionFileMassRenameSavePattern   = "file.mass-rename.save-pattern"
	ActionFileMassRenameLoadPattern   = "file.mass-rename.load-pattern"
	ActionFileMassRenameHistory       = "file.mass-rename.history"
	ActionFileMassRenameDeletePattern = "file.mass-rename.delete-pattern"
	// ActionCommandOutputToggleSelection is bound via [dialog.command-output], not [main].
	ActionCommandOutputToggleSelection = "command-output.toggle-selection"
	// ActionFileRunForEachHistory is bound via [dialog.run_for_each], not [main].
	ActionFileRunForEachHistory = "file.run-for-each.history"
	ActionFileDelete            = "file.delete"
	ActionFileMkdir             = "file.mkdir"
	ActionFileMkdirOpenInOther  = "file.mkdir-open-in-other"
	// ActionFileMkdirExtractCommonName is bound via [dialog.mkdir], not [main].
	ActionFileMkdirExtractCommonName   = "file.mkdir.extract-common-name"
	ActionFileChmod                    = "file.chmod"
	ActionFileChown                    = "file.chown"
	ActionFileSymlink                  = "file.symlink"
	ActionFileHardlink                 = "file.hardlink"
	ActionFileExtract                  = "file.extract"
	ActionFileRsync                    = "file.rsync"
	ActionFileView                     = "file.view"
	ActionPreviewMenu                  = "preview.menu"
	ActionPreviewThemePicker           = "preview.theme-picker"
	ActionPreviewToggleRaw             = "preview.toggle-raw"
	ActionPreviewReload                = "preview.reload"
	ActionPreviewDiffNextHunk          = "preview.diff-next-hunk"
	ActionPreviewDiffPrevHunk          = "preview.diff-prev-hunk"
	ActionPreviewSearchStart           = "preview.search-start"
	ActionPreviewSearchNext            = "preview.search-next"
	ActionPreviewSearchPrev            = "preview.search-prev"
	ActionPreviewClose                 = "preview.close"
	ActionPreviewScrollDown            = "preview.scroll-down"
	ActionPreviewScrollUp              = "preview.scroll-up"
	ActionPreviewHalfPageDown          = "preview.half-page-down"
	ActionPreviewHalfPageUp            = "preview.half-page-up"
	ActionPreviewPageDown              = "preview.page-down"
	ActionPreviewPageUp                = "preview.page-up"
	ActionPreviewTop                   = "preview.top"
	ActionPreviewBottom                = "preview.bottom"
	ActionFileQuickView                = "file.quick-view"
	ActionFileQuickViewPreviewPageUp   = "file.quick-view.preview-page-up"
	ActionFileQuickViewPreviewPageDown = "file.quick-view.preview-page-down"
	ActionFileEdit                     = "file.edit"
	ActionFileFlatten                  = "file.flatten"
	ActionFileUnflatten                = "file.unflatten"

	// Copy/Move
	ActionCopy          = "file.copy"
	ActionFileDuplicate = "file.duplicate"
	ActionMove          = "file.move"

	// Remote
	ActionRemoteSFTPLink = "remote.sftp-link"

	// fileindex (the built-in index feature, internal/apphandler/fileindex)
	ActionFileIndexMenu              = "fileindex.menu"
	ActionFileIndexScan              = "fileindex.scan"
	ActionFileIndexScanFast          = "fileindex.scan-fast"
	ActionFileIndexPrune             = "fileindex.prune"
	ActionFileIndexTags              = "fileindex.tags"
	ActionFileIndexManageTags        = "fileindex.manage-tags"
	ActionFileIndexBrowse            = "fileindex.browse"
	ActionFileIndexBrowseWith        = "fileindex.browse-with"
	ActionFileIndexBrowseTags        = "fileindex.browse-tags"
	ActionFileIndexTagViewMode       = "fileindex.tag-view-mode"
	ActionFileIndexFind              = "fileindex.find"
	ActionFileIndexReveal            = "fileindex.reveal"
	ActionFileIndexCopies            = "fileindex.other-copies"
	ActionFileIndexCopiesInTabs      = "fileindex.copies-in-tabs"
	ActionFileIndexCopiesOutside     = "fileindex.copies-outside"
	ActionFileIndexReportDifferences = "fileindex.report-differences"
	ActionFileIndexFindDuplicates    = "fileindex.find-duplicates"
	ActionFileIndexFindUnique        = "fileindex.find-unique"

	// Jobs dialog
	ActionJobsOpen          = "jobs.open"
	ActionDedupOpen         = "dedup.open"
	ActionJobsClose         = "jobs.close"
	ActionJobsMaximizePane  = "jobs.maximize-pane"
	ActionJobsClearFinished = "jobs.clear-finished"
	ActionJobsCancel        = "jobs.cancel"
	ActionJobsSoftStop      = "jobs.soft-stop"
	ActionJobsPause         = "jobs.pause"
	ActionJobsResume        = "jobs.resume"
	ActionJobsQueueUp       = "jobs.queue-up"
	ActionJobsQueueDown     = "jobs.queue-down"
	ActionJobsAnswerBlocker = "jobs.answer-blocker"

	ActionJobsRateLimitIncrease = "jobs.rate-limit-increase"
	ActionJobsRateLimitDecrease = "jobs.rate-limit-decrease"
	ActionJobsRateLimitClear    = "jobs.rate-limit-clear"
	ActionJobsUndo              = "jobs.undo"
	ActionJobsShowResults       = "jobs.show-results"
	ActionJobsResultFilter      = "jobs.result-filter"
	ActionJobsResetFilter       = "jobs.reset-filter"
	ActionJobsExpand            = "jobs.expand"
	ActionJobsCollapse          = "jobs.collapse"

	ActionJobsToggleOperationsLayout = "jobs.toggle-operations-layout"
	ActionJobsCopyMessage            = "jobs.copy-message"

	// Commands screen + external command execution
	ActionCommandsOpen      = "commands.open"
	ActionCommandsClose     = "commands.close"
	ActionCommandsTerminate = "commands.terminate"
	ActionCommandsKill      = "commands.kill"
	ActionFileRunForEach    = "file.run-for-each"

	// Messages view (status / toast log)
	ActionMessagesOpen  = "messages.open"
	ActionMessagesClose = "messages.close"
	ActionMessagesClear = "messages.clear"
	ActionMessagesCopy  = "messages.copy"

	// UI dialog controls (handled internally, not in keybindings.toml)
	ActionUILeft     = "ui.left"
	ActionUIRight    = "ui.right"
	ActionUIActivate = "ui.activate"

	ActionUIOpenTheme         = "ui.open-theme"
	ActionUIOpenConfig        = "ui.open-config"
	ActionUIWelcome           = "ui.welcome"
	ActionUICalibrateDebounce = "ui.calibrate-debounce"
	ActionUITestKeyboard      = "ui.test-keyboard"
	ActionUIReloadConfig      = "ui.reload-config"
	// ActionUIStatusCommands opens the dialog choosing which status.toml status commands are
	// drawn at the top-left of the menu bar.
	ActionUIStatusCommands = "ui.status-commands"

	// ActionPreviewSettingsDialog opens the M-F3 preview settings dialog (Sixel/Kitty/Kitty-
	// placeholder confirmation checkboxes, Auto/Sixel/Kitty protocol radio, image-metadata
	// detail-level radio, and video-metadata checkbox).
	ActionPreviewSettingsDialog = "preview.settings-dialog"
	// ActionPreviewGenerateVideoThumbs opens the dialog that queues the video thumbnails job.
	ActionPreviewGenerateVideoThumbs = "preview.generate-video-thumbs"

	// ActionFindSelectAll marks all ranked find-dialog results and is bound via
	// [dialog.find], not [main].
	// ActionDialogOK confirms the top-most dialog (its OK / Apply / Yes button). Bound via
	// [dialog.input], not [main]; resolved once in App.handleKey.
	ActionDialogOK = "ui.input.dialog-ok"
	// ActionDialogCancel closes the top-most dialog (its Cancel / No button). Bound via
	// [dialog.input], not [main]; resolved once in App.handleKey.
	ActionDialogCancel = "ui.input.dialog-cancel"
	// ActionDialogInputRestoreDefault restores a focused dialog input field's suggested default
	// (Prefill) and is bound via [dialog.input], not [main].
	ActionDialogInputRestoreDefault = "ui.input.restore-default"
	// ActionDialogInputPathPickerAll opens the combined bookmarks/tabs/history/pinned path picker
	// from a focused path input and is bound via [dialog.input], not [main].
	ActionDialogInputPathPickerAll = "ui.input.path-picker-all"
	// ActionDialogInputUnixFilenameRubout deletes back to the previous whitespace or slash (readline
	// unix-filename-rubout).
	ActionDialogInputUnixFilenameRubout = "ui.input.unix-filename-rubout"
	// ActionDialogInputKillWordBackward deletes back to the previous word boundary
	// (readline M-Backspace).
	ActionDialogInputKillWordBackward = "ui.input.kill-word-backward"
	// ActionDialogInputKillWordForward deletes up to the next word boundary (readline M-d).
	ActionDialogInputKillWordForward = "ui.input.kill-word-forward"
	// ActionDialogInputKillLine deletes the whole line into the kill buffer.
	ActionDialogInputKillLine = "ui.input.kill-line"
	// ActionDialogInputKillLineBackward deletes from the line start to the caret into the
	// kill buffer (readline C-u).
	ActionDialogInputKillLineBackward = "ui.input.kill-line-backward"
	// ActionDialogInputKillLineForward deletes from the caret to the line end into the kill
	// buffer (readline C-k).
	ActionDialogInputKillLineForward = "ui.input.kill-line-forward"
	// ActionDialogInputYank inserts the kill buffer at the caret (readline C-y); consecutive
	// kills join into one buffer entry.
	ActionDialogInputYank = "ui.input.yank"
	// ActionDialogInputBackwardWord moves the cursor to the previous word boundary (readline M-b).
	ActionDialogInputBackwardWord = "ui.input.backward-word"
	// ActionDialogInputForwardWord moves the cursor past the next word (readline M-f).
	ActionDialogInputForwardWord = "ui.input.forward-word"
	// ActionDialogInputLineStart moves the cursor to the start of the line (readline C-a).
	ActionDialogInputLineStart = "ui.input.line-start"
	// ActionDialogInputLineEnd moves the cursor to the end of the line (readline C-e).
	ActionDialogInputLineEnd = "ui.input.line-end"
	// ActionDialogInputUpcaseWord uppercases up to the next word end (readline M-u).
	ActionDialogInputUpcaseWord = "ui.input.upcase-word"
	// ActionDialogInputDowncaseWord lowercases up to the next word end (readline M-l).
	ActionDialogInputDowncaseWord = "ui.input.downcase-word"
	// ActionDialogInputCapitalizeWord capitalizes the next word (readline M-c is the dialog
	// Cancel mnemonic, so it is bound to M-t; M-S-u is indistinguishable from M-u in terminals).
	ActionDialogInputCapitalizeWord = "ui.input.capitalize-word"

	// ActionOpenInPrimary / ActionOpenInSecondary point the panel drawn in the first (left/top) or
	// second (right/bottom) visual slot, whichever panel that is, at the highlighted result in the
	// find and pin dialogs and the dedup view, and set the destination field of the transfer,
	// flatten, extract and rsync dialogs to that panel's path. Default chords: DefaultOpenInPanelKeys.
	ActionOpenInPrimary   = "ui.open-primary"
	ActionOpenInSecondary = "ui.open-secondary"
)

// Menu routing identifiers for File pulldown entries (bindable in keybindings.toml).
const (
	ActionMenuFileChattr = "menu.file.chattr"
)

// Dev menu actions (menu routing only; enabled with pc -dev).
const (
	ActionDevShowInfo    = "dev.show-info"
	ActionDevShowWarn    = "dev.show-warn"
	ActionDevShowError   = "dev.show-error"
	ActionDevShowSuccess = "dev.show-success"
	// ActionDevShowLong* show a message long enough to wrap in the Messages log and clip on the banner.
	ActionDevShowLongInfo    = "dev.show-long-info"
	ActionDevShowLongWarn    = "dev.show-long-warn"
	ActionDevShowLongError   = "dev.show-long-error"
	ActionDevShowLongSuccess = "dev.show-long-success"
	ActionDevDemoDeleteBar   = "dev.demo-delete-bar"
	ActionDevDemoMoveBar     = "dev.demo-move-bar"
)

// PanelTabActions are the actions that switch to a panel tab slot (index 0 = slot 1), or open it
// as a copy of the current tab when empty.
var PanelTabActions = [config.TabSlots]string{
	"panel.tab-1", "panel.tab-2", "panel.tab-3", "panel.tab-4", "panel.tab-5",
	"panel.tab-6", "panel.tab-7", "panel.tab-8", "panel.tab-9",
}

// PanelTabSlot returns the slot (1-based) a panel.tab-N action selects.
func PanelTabSlot(actionID string) (slot int, ok bool) { return slotOf(PanelTabActions[:], actionID) }

// PanelMoveTabActions are the actions that move the active tab to a slot (index 0 = slot 1) of the
// other panel.
var PanelMoveTabActions = [config.TabSlots]string{
	"panel.move-tab-1", "panel.move-tab-2", "panel.move-tab-3", "panel.move-tab-4", "panel.move-tab-5",
	"panel.move-tab-6", "panel.move-tab-7", "panel.move-tab-8", "panel.move-tab-9",
}

// PanelMoveTabSlot returns the slot (1-based) a panel.move-tab-N action moves the tab to.
func PanelMoveTabSlot(actionID string) (slot int, ok bool) {
	return slotOf(PanelMoveTabActions[:], actionID)
}

// slotOf returns the 1-based position of id in ids.
func slotOf(ids []string, id string) (slot int, ok bool) {
	i := slices.Index(ids, id)
	return i + 1, i >= 0
}

// KnownActions lists action IDs accepted in keybindings.toml for the current app.
var KnownActions = map[string]struct{}{
	ActionAppQuit:             {},
	ActionAppQuitImmediate:    {},
	ActionAppOpenMenu:         {},
	ActionAppShowHelp:         {},
	ActionAppUserMenu:         {},
	ActionAppUserMenuEdit:     {},
	ActionAppLeaderMenu:       {},
	ActionAppCopyMenu:         {},
	ActionAppDropToShell:      {},
	ActionAppShellInsertPaths: {},

	ActionClipboardCopyFileURL:            {},
	ActionClipboardCopyDirURL:             {},
	ActionClipboardCopyFilename:           {},
	ActionClipboardCopyFilenameWithoutExt: {},
	ActionClipboardCopyFileContents:       {},
	ActionClipboardGitMenu:                {},
	ActionClipboardCopyGitFilePath:        {},
	ActionClipboardCopyGitDirPath:         {},

	ActionTerminalTogglePanel: {},
	ActionTerminalFocus:       {},
	ActionTerminalGrow:        {},
	ActionTerminalShrink:      {},

	ActionPanelSwitch:                      {},
	ActionPanelViMotionToggle:              {},
	ActionNavUp:                            {},
	ActionNavDown:                          {},
	ActionNavPageUp:                        {},
	ActionNavPageDown:                      {},
	ActionNavTop:                           {},
	ActionNavBottom:                        {},
	ActionNavOpen:                          {},
	ActionNavOpenCurrent:                   {},
	ActionNavParent:                        {},
	ActionNavHome:                          {},
	ActionNavForward:                       {},
	ActionNavBackward:                      {},
	ActionNavNavigateTo:                    {},
	ActionPanelHistoryDialog:               {},
	ActionPanelGitFilterMenu:               {},
	ActionPanelFolderColorMenu:             {},
	ActionPanelHistoryBothPanels:           {},
	ActionHelpTextEditKeys:                 {},
	ActionHelpLegend:                       {},
	ActionHelpFindByKey:                    {},
	ActionUserMenuBack:                     {},
	ActionEditConfig:                       {},
	ActionPanelFindDialog:                  {},
	ActionPanelJumpDialog:                  {},
	ActionFindView:                         {},
	ActionFindEdit:                         {},
	ActionFindSelectAll:                    {},
	ActionFindUnselectAll:                  {},
	ActionFindSelectGroup:                  {},
	ActionFindUnselectGroup:                {},
	ActionFindSelectParentDirs:             {},
	ActionFindToggleAdvanced:               {},
	ActionFindCycleMatchMode:               {},
	ActionFindResetAdvanced:                {},
	ActionPanelRefresh:                     {},
	ActionPanelSelectToggle:                {},
	ActionPanelSelectRange:                 {},
	ActionPanelSelectGroup:                 {},
	ActionPanelUnselectGroup:               {},
	ActionPanelInvertSelection:             {},
	ActionPanelClearSelection:              {},
	ActionPanelStashToggle:                 {},
	ActionPanelSortDialog:                  {},
	ActionPanelCycleSort:                   {},
	ActionPanelCycleColumnProfile:          {},
	ActionPanelToggleCarousel:              {},
	ActionPanelToggleTree:                  {},
	ActionPanelTreeExpand:                  {},
	ActionPanelTreeCollapse:                {},
	ActionPanelTreeCollapseAll:             {},
	ActionPanelTreeCollapseAllFull:         {},
	ActionPanelTreeExpandAllShallow:        {},
	ActionPanelTreeExpandAllFull:           {},
	ActionPanelTreePrevSiblingDir:          {},
	ActionPanelTreeNextSiblingDir:          {},
	ActionPanelToggleZoomActivePanel:       {},
	ActionPanelToggleSplitOrientation:      {},
	ActionPanelSwapPanes:                   {},
	ActionPanelReverseSort:                 {},
	ActionPanelFilterOpen:                  {},
	ActionPanelToggleHidden:                {},
	ActionPanelCloseTab:                    {},
	ActionPanelNextTab:                     {},
	ActionPanelPrevTab:                     {},
	ActionGitStage:                         {},
	ActionGitUnstage:                       {},
	ActionGitUntrack:                       {},
	ActionBookmarkOpen:                     {},
	ActionBookmarkAdd:                      {},
	ActionBookmarkDelete:                   {},
	ActionPanelDiskUsageScan:               {},
	ActionPanelDiskUsageClear:              {},
	ActionPanelDirSize:                     {},
	ActionPanelFocusSelected:               {},
	ActionPanelSelectedToggleTree:          {},
	ActionPanelOpenSelectedRoot:            {},
	ActionPanelSelectParentDirs:            {},
	ActionPanelToggleHideInactive:          {},
	ActionPanelExternalBrowser:             {},
	ActionPanelOpenDirInOther:              {},
	ActionPanelOpenDirInOtherFocus:         {},
	ActionPanelOpenActivePathInOther:       {},
	ActionPanelOpenParentInOther:           {},
	ActionPanelOpenDirInOtherNewTab:        {},
	ActionPanelOpenActivePathInOtherNewTab: {},
	ActionPanelToggleSync:                  {},
	ActionPanelColumns:                     {},
	ActionPanelMetaEdit:                    {},
	ActionColumnsSaveProfile:               {},
	ActionColumnsLoadProfile:               {},
	ActionColumnsDeleteProfile:             {},
	ActionColumnsDefaultProfile:            {},
	ActionPatternLoad:                      {},
	ActionPatternSave:                      {},
	ActionPatternHistory:                   {},
	ActionPatternDelete:                    {},
	ActionThemePrevPreview:                 {},
	ActionThemeNextPreview:                 {},
	ActionThemeToggleAutoReload:            {},
	ActionPanelComparePanels:               {},
	ActionPanelFindDuplicates:              {},
	ActionPanelFilterDialog:                {},

	ActionPanelPinDialog:  {},
	ActionPanelPinToggle:  {},
	ActionOpenInPrimary:   {},
	ActionOpenInSecondary: {},
	ActionPinRemove:       {},
	ActionPinRemoveAll:    {},
	ActionPinView:         {},

	ActionCompareClose:             {},
	ActionCompareCycleFilter:       {},
	ActionCompareResetFilter:       {},
	ActionCompareFilterDialog:      {},
	ActionCompareRefresh:           {},
	ActionCompareMerge:             {},
	ActionCompareToggleEmpty:       {},
	ActionCompareRelocatedName:     {},
	ActionCompareRename:            {},
	ActionCompareMassRename:        {},
	ActionCompareFilterLeftOnly:    {},
	ActionCompareFilterRightOnly:   {},
	ActionCompareFilterModified:    {},
	ActionCompareFilterRelocated:   {},
	ActionCompareFilterAll:         {},
	ActionCompareSelectSaveDefault: {},

	ActionDedupClose:          {},
	ActionDedupToggleSort:     {},
	ActionDedupToggleEmpty:    {},
	ActionDedupFilterDialog:   {},
	ActionDedupToggleNode:     {},
	ActionDedupCollapse:       {},
	ActionDedupToggleTree:     {},
	ActionDedupCollapseAll:    {},
	ActionDedupExpandAll:      {},
	ActionDedupExpandCopies:   {},
	ActionDedupCollapseCopies: {},
	ActionDedupPrevDir:        {},
	ActionDedupNextDir:        {},
	ActionDedupMarkKeep:       {},
	ActionDedupCompare:        {},
	ActionDedupHashPotential:  {},
	ActionDedupPrevPane:       {},

	ActionDialogNext: {},
	ActionDialogPrev: {},

	ActionFileRename:                   {},
	ActionFileRenameOpenSanitize:       {},
	ActionFileRenameOpenSlugify:        {},
	ActionFileRenameOpenEncoding:       {},
	ActionFileMassRenameSavePattern:    {},
	ActionFileMassRenameLoadPattern:    {},
	ActionFileMassRenameHistory:        {},
	ActionFileMassRenameDeletePattern:  {},
	ActionFileRunForEachHistory:        {},
	ActionCommandOutputToggleSelection: {},
	ActionFileDelete:                   {},
	ActionFileMkdir:                    {},
	ActionFileMkdirOpenInOther:         {},
	ActionFileMkdirExtractCommonName:   {},
	ActionFileChmod:                    {},
	ActionFileChown:                    {},
	ActionFileSymlink:                  {},
	ActionFileHardlink:                 {},
	ActionFileExtract:                  {},
	ActionFileRsync:                    {},
	ActionFileView:                     {},
	ActionPreviewMenu:                  {},
	ActionPreviewThemePicker:           {},
	ActionPreviewToggleRaw:             {},
	ActionPreviewReload:                {},
	ActionPreviewDiffNextHunk:          {},
	ActionPreviewDiffPrevHunk:          {},
	ActionPreviewSearchStart:           {},
	ActionPreviewSearchNext:            {},
	ActionPreviewSearchPrev:            {},
	ActionPreviewClose:                 {},
	ActionPreviewScrollDown:            {},
	ActionPreviewScrollUp:              {},
	ActionPreviewHalfPageDown:          {},
	ActionPreviewHalfPageUp:            {},
	ActionPreviewPageDown:              {},
	ActionPreviewPageUp:                {},
	ActionPreviewTop:                   {},
	ActionPreviewBottom:                {},
	ActionFileQuickView:                {},
	ActionFileQuickViewPreviewPageUp:   {},
	ActionFileQuickViewPreviewPageDown: {},
	ActionFileEdit:                     {},
	ActionFileFlatten:                  {},
	ActionFileUnflatten:                {},

	ActionCopy:          {},
	ActionFileDuplicate: {},
	ActionMove:          {},

	ActionRemoteSFTPLink: {},

	ActionFileIndexMenu:              {},
	ActionFileIndexScan:              {},
	ActionFileIndexScanFast:          {},
	ActionFileIndexPrune:             {},
	ActionFileIndexTags:              {},
	ActionFileIndexManageTags:        {},
	ActionFileIndexBrowse:            {},
	ActionFileIndexBrowseWith:        {},
	ActionFileIndexBrowseTags:        {},
	ActionFileIndexTagViewMode:       {},
	ActionFileIndexFind:              {},
	ActionFileIndexReveal:            {},
	ActionFileIndexCopies:            {},
	ActionFileIndexCopiesInTabs:      {},
	ActionFileIndexCopiesOutside:     {},
	ActionFileIndexReportDifferences: {},
	ActionFileIndexFindDuplicates:    {},
	ActionFileIndexFindUnique:        {},
	ActionUniqueClose:                {},
	ActionUniqueToggleNode:           {},
	ActionUniqueCollapse:             {},
	ActionUniqueCollapseAll:          {},
	ActionUniqueExpandAll:            {},
	ActionUniquePrevDir:              {},
	ActionUniqueNextDir:              {},
	ActionUniquePrevPane:             {},
	ActionUniqueHashUnverified:       {},
	ActionCopiesClose:                {},
	ActionCopiesPrevPane:             {},

	ActionMenuFileChattr: {},

	ActionJobsOpen:          {},
	ActionDedupOpen:         {},
	ActionJobsClose:         {},
	ActionJobsMaximizePane:  {},
	ActionJobsClearFinished: {},
	ActionJobsCancel:        {},
	ActionJobsSoftStop:      {},
	ActionJobsPause:         {},
	ActionJobsResume:        {},
	ActionJobsQueueUp:       {},
	ActionJobsQueueDown:     {},
	ActionJobsAnswerBlocker: {},

	ActionJobsRateLimitIncrease: {},
	ActionJobsRateLimitDecrease: {},
	ActionJobsRateLimitClear:    {},
	ActionJobsUndo:              {},
	ActionJobsShowResults:       {},
	ActionJobsResultFilter:      {},
	ActionJobsResetFilter:       {},
	ActionJobsExpand:            {},
	ActionJobsCollapse:          {},

	ActionJobsToggleOperationsLayout: {},
	ActionJobsCopyMessage:            {},

	ActionCommandsOpen:      {},
	ActionCommandsClose:     {},
	ActionCommandsTerminate: {},
	ActionCommandsKill:      {},
	ActionFileRunForEach:    {},

	ActionMessagesOpen:  {},
	ActionMessagesClose: {},
	ActionMessagesClear: {},
	ActionMessagesCopy:  {},

	ActionUIOpenTheme:                {},
	ActionUIOpenConfig:               {},
	ActionUIWelcome:                  {},
	ActionUICalibrateDebounce:        {},
	ActionUITestKeyboard:             {},
	ActionUIReloadConfig:             {},
	ActionUIStatusCommands:           {},
	ActionPreviewSettingsDialog:      {},
	ActionPreviewGenerateVideoThumbs: {},

	ActionDialogOK:                  {},
	ActionDialogCancel:              {},
	ActionDialogInputRestoreDefault: {},
	ActionDialogInputPathPickerAll:  {},

	ActionDialogInputUnixFilenameRubout: {},
	ActionDialogInputKillWordBackward:   {},
	ActionDialogInputKillWordForward:    {},
	ActionDialogInputKillLine:           {},
	ActionDialogInputKillLineBackward:   {},
	ActionDialogInputKillLineForward:    {},
	ActionDialogInputYank:               {},
	ActionDialogInputBackwardWord:       {},
	ActionDialogInputForwardWord:        {},
	ActionDialogInputLineStart:          {},
	ActionDialogInputLineEnd:            {},
	ActionDialogInputUpcaseWord:         {},
	ActionDialogInputDowncaseWord:       {},
	ActionDialogInputCapitalizeWord:     {},
}

func init() {
	for _, ids := range [][]string{PanelTabActions[:], PanelMoveTabActions[:]} {
		for _, id := range ids {
			KnownActions[id] = struct{}{}
		}
	}
}
