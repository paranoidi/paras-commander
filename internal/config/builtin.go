package config

import "time"

// Built-in defaults for fields populated by Default() and used elsewhere (e.g. ops, diskusage).
// Single source of truth: do not duplicate these in internal/ops.

const (
	// DefaultCommandsForceColor is the default for [commands].force_color.
	DefaultCommandsForceColor = true
	// DefaultHistoryZoxide is the default for [history].zoxide.
	DefaultHistoryZoxide = true

	// DefaultPathPickerValidateDelayMS is the debounce before filesystem checks on the path-picker filter.
	DefaultPathPickerValidateDelayMS = 200

	// DefaultSelectionSizeScanDebounceMS waits after the panel selection, find-dialog marked
	// selection, or open delete-confirmation dialog's source selection changes before computing
	// which directories still need a background disk-usage scan. That computation stats every
	// directory not yet cached (mount-boundary check); debouncing it off the main goroutine
	// keeps rapid selection changes (e.g. select-all across thousands of directories) from
	// blocking input handling.
	DefaultSelectionSizeScanDebounceMS = 100

	// DefaultKeyRepeatDebounceMS coalesces rapid file-list cursor steps and directory-listing reloads
	// (quick view directory overlay, carousel child listing, panel sync follow). Terminals do not
	// report key-up; after this many milliseconds without another qualifying step, deferred work
	// runs once. Zero disables coalescing everywhere (immediate per-event behavior).
	DefaultKeyRepeatDebounceMS = 45

	// DefaultMediaPreviewDebounceMS replaces DefaultKeyRepeatDebounceMS when the coalesced target is a
	// heavy preview (image/media file, a [[preview.commands]] rule match, F3 style-picker
	// re-highlight) rather than a directory listing or a text file: these spawn subprocesses or
	// re-emit sixel/Kitty payloads, far more expensive than listing a directory or highlighting
	// text in-process, so they wait longer.
	DefaultMediaPreviewDebounceMS = 500

	// DebounceCalibrationHolds is how many separate press-and-hold rounds Calibrate Debounce runs.
	DebounceCalibrationHolds = 3
	// DebounceCalibrationMarginMS is added to the measured key-repeat interval when calibrating.
	DebounceCalibrationMarginMS = 20
	// DebounceCalibrationMediaPreviewMarginMS is added to the largest measured repeat delay to derive
	// the preview debounce: it must outlast the delay on every hold, not just on average.
	DebounceCalibrationMediaPreviewMarginMS = 80
	// DebounceCalibrationMinRepeatSamples is how many repeat intervals one hold must yield.
	DebounceCalibrationMinRepeatSamples = 4
	// DebounceCalibrationReleaseIdleMS infers key release once repeats are flowing (no key-up events).
	DebounceCalibrationReleaseIdleMS = 200
	// DebounceCalibrationMinRepeatMS / DebounceCalibrationMaxRepeatMS reject outlier repeat intervals.
	DebounceCalibrationMinRepeatMS = 10
	DebounceCalibrationMaxRepeatMS = 500
	// DebounceCalibrationMinDelayMS / DebounceCalibrationMaxDelayMS reject outlier press-to-first-repeat
	// delays; the upper bound also sizes the release timer armed right after the initial press, since a
	// slow key-repeat delay setting must not look like a release.
	DebounceCalibrationMinDelayMS = 100
	DebounceCalibrationMaxDelayMS = 1500

	// KeyRepeatDebounceMaxMS upper clamp for key_repeat_debounce_ms in Config.Validate.
	KeyRepeatDebounceMaxMS = 10_000

	// DefaultDiskUsageIdleSortDelayMS is how long the cursor must stay idle before the
	// disk-usage idle re-sort runs. Non-positive [disk_usage].idle_sort_delay_ms values
	// mean "use this default," not "disable."
	DefaultDiskUsageIdleSortDelayMS = 500

	// DiskUsageLockBudget is how long the disk-usage engine holds its cache lock for one write
	// pass (applied change batches, a walk's merge) before it yields to waiting readers.
	DiskUsageLockBudget = 5 * time.Millisecond

	// DiskUsageContendedYieldWork and DiskUsageContendedYieldInterval pace a background
	// (refresh) disk-usage walk while a job shares its volume: after this much readdir time
	// the walk sleeps for the interval, a 50% duty cycle, until the job ends.
	DiskUsageContendedYieldWork     = 100 * time.Millisecond
	DiskUsageContendedYieldInterval = 100 * time.Millisecond

	// DefaultAdaptiveIOInitialWorkers is the starting concurrency shared by disk-usage walks, find indexing, compare and find-duplicates reads.
	DefaultAdaptiveIOInitialWorkers = 1
	// DefaultAdaptiveIOMaxWorkers caps adaptive concurrency for disk-usage walks, find indexing, compare and find-duplicates reads.
	DefaultAdaptiveIOMaxWorkers = 32
	// DefaultAdaptiveIOAdaptIntervalMS is the measure window for adaptive worker tuning.
	DefaultAdaptiveIOAdaptIntervalMS = 800
	// AdaptiveIOAdaptIntervalMinMS is the lower clamp for [adaptive_io].adapt_interval_ms in Config.Validate.
	AdaptiveIOAdaptIntervalMinMS = 500

	// DefaultRefreshIntervalMS is how often both file panels re-read their directories from disk (0 disables).
	DefaultRefreshIntervalMS = 2500

	// DefaultWatchDirectories turns on inotify watching of the directories the panels show
	// ([panels].watch_directories); a change triggers an early re-list ahead of the periodic refresh.
	DefaultWatchDirectories = true
	// DefaultTabPathCheckTimeout bounds the existence check of a tab path typed into a dialog's
	// path field, so a stalled mount cannot hold the UI.
	DefaultTabPathCheckTimeout = 200 * time.Millisecond
	// DefaultDirWatchDebounce is the throttle window of directory-watch wakeups: changes within
	// it share one panel re-list, and a continuous stream still re-lists once per window.
	DefaultDirWatchDebounce = 250 * time.Millisecond
	// DefaultIndexScanRefreshInterval is how often a running fileindex scan re-lists a panel showing
	// a directory it committed results for: results within it share one re-list.
	DefaultIndexScanRefreshInterval = time.Second
	// DefaultIndexScanSettleDelay is how long after a fileindex scan walked a source its rows keep the
	// scanning mark unconditionally: the panel re-lists the walk's last commit meanwhile, so the rows
	// go from walking to hashing without showing their old state.
	DefaultIndexScanSettleDelay = 2 * DefaultIndexScanRefreshInterval
	// MetaFSChangeDebounce is the throttle window of filesystem changes reaching the meta columns:
	// the reports of a busy job within it invalidate rows in one pass.
	MetaFSChangeDebounce = 100 * time.Millisecond
	// MetaLayoutInterval is how long a panel holds its meta column layout after a run starts, and
	// the minimum gap between later layout updates while commands are running. Keep it below
	// meta.MinColumnShownBeforeToast so the first layout of a run stays quiet.
	MetaLayoutInterval = 250 * time.Millisecond
	// DefaultDirWatchMaxPerPanel caps the directories watched per panel (the panel root first,
	// then expanded tree directories); beyond it the periodic refresh covers the rest.
	DefaultDirWatchMaxPerPanel = 512

	// DefaultPanelDolphinFolderColors is whether listings read each directory's .directory file
	// for a Dolphin folder colour (one extra open per listed directory).
	DefaultPanelDolphinFolderColors = false
	// FolderColorRefreshInterval is how often the GVfs folder-color metadata is checked for
	// changes made by other programs (Nemo); a change triggers a background reload and repaint.
	FolderColorRefreshInterval = 30 * time.Second

	// NavPaintMaxStale bounds how long a file-list nav paint may be skipped while more events are
	// queued: a held key still repaints at about 30fps however deep the queue. Built-in, not a
	// config.toml field.
	NavPaintMaxStale = 33 * time.Millisecond

	// DifferencesFastWindow is how long after the request a fileindex differences report is
	// "fast": a result inside it may open its picker by itself and no "queued" toast shows; a later
	// result only notifies and waits in the jobs view. Built-in, not a config.toml field.
	DifferencesFastWindow = 2 * time.Second

	// KeyTestExplainExitWindow is how long a first Esc or q in the Test keyboard dialog's Explain
	// phase waits for the second press that leaves it. Built-in, not a config.toml field.
	KeyTestExplainExitWindow = 2 * time.Second

	// DefaultPanelRefreshSlowBackoffFactor sets the start-to-start spacing enforced on periodic
	// panel refreshes: a refresh that started at start and took elapsed may next start no sooner
	// than start + factor * elapsed. A 5ms local refresh yields a 20ms deadline (invisible under
	// the 2.5s tick) while a 3s network refresh is retried every ~12s instead of back-to-back.
	DefaultPanelRefreshSlowBackoffFactor = 4

	// DefaultTreeListWorkers is the app-wide concurrency cap for tree directory listings
	// (periodic refresh, expand, navigation re-entry).
	DefaultTreeListWorkers = 2

	// DefaultTreeRefreshOffscreenDirsPerTick is how many expanded tree dirs outside the viewport
	// and away from the caret each periodic refresh tick re-lists (round-robin).
	DefaultTreeRefreshOffscreenDirsPerTick = 1

	// RefreshIntervalMinMS / RefreshIntervalMaxMS clamp active refresh_interval_ms in Config.Validate.
	RefreshIntervalMinMS = 200
	RefreshIntervalMaxMS = 60_000

	DefaultWorkerProgressMinIntervalMS = 200

	// Jobs timing clamps applied in Config.Validate (milliseconds).
	JobsProgressTimingMinMS = 50
	JobsProgressTimingMaxMS = 5000

	// DefaultFindQueryDebounceMS waits after the last keystroke in the find dialog query field
	// before re-ranking the indexed entries. Zero ranks on every keystroke (no debounce).
	DefaultFindQueryDebounceMS = 150

	// DefaultFindIndexingRankThrottleMS is the minimum interval between background re-ranking
	// operations while the find indexer walk is still running. The first rank fires immediately;
	// subsequent batches are coalesced until the interval expires, then one more rank fires.
	DefaultFindIndexingRankThrottleMS = 200

	// DefaultFindIndexingCountThrottleMS is the minimum interval between find-dialog re-renders
	// driven purely by a new batch of indexed entries (i.e. the live indexed-count update). On a
	// fast disk batches arrive many times per second; without this the count field repaints on
	// every batch. The final count is still shown: the indexing-finished/error paths render
	// unconditionally.
	DefaultFindIndexingCountThrottleMS = 500

	// DefaultFindMaxResults caps the number of ranked results the find dialog keeps after each
	// rank computation. Only the top-N scored entries are kept; the full index is always retained.
	// Bounding results limits the size of the ranked/matchRanges data regardless of index size.
	DefaultFindMaxResults = 200

	// DefaultDeleteDialogMaxListRows caps visible delete-confirmation name rows per frame
	// (matches dialog.DeleteDialogMaxListRows; full list still scrolls with PgUp/PgDn).
	DefaultDeleteDialogMaxListRows = 18

	// DefaultFindListNavIdleMS is how long the result list must be idle (no Up/Down/PgUp/PgDn)
	// before a background rank update is applied. This keeps the view stable while the user is
	// navigating, matching the behaviour of disk-usage idle sort in the file listing.
	DefaultFindListNavIdleMS = 400

	// DefaultDedupHashConfirmBytes pauses find-duplicates before hashing when the total
	// byte size of hash candidates exceeds this value (0 disables the gate).
	DefaultDedupHashConfirmBytes = 32 * 1024 * 1024 * 1024

	// DefaultDedupFileProgressBytes shows a per-file progress bar in the
	// find-duplicates dialog for files at or above this size (0 disables it).
	DefaultDedupFileProgressBytes = 256 * 1024 * 1024

	// DedupMaxOpenFiles caps how many find-duplicates candidates stay open
	// between hashing rounds; past it, a candidate is reopened (and seeked)
	// each round. Keeps fd and SFTP handle use bounded on huge size groups.
	DedupMaxOpenFiles = 512

	// DefaultCompareChunkBytes caps how many bytes of each same-size file one
	// find-duplicates round hashes, dropping a file once its prefix diverges
	// (0 disables chunking).
	DefaultCompareChunkBytes = 32 * 1024 * 1024
	// DefaultCompareFirstChunkBytes is the first find-duplicates round's read;
	// later rounds double it up to DefaultCompareChunkBytes.
	DefaultCompareFirstChunkBytes = 64 * 1024

	// DefaultCompareReadBufferKiB is the per-read buffer for compare and find-duplicates hashing.
	DefaultCompareReadBufferKiB = 256
	// DefaultCompareStayOnVolumeDefault is the initial stay-on-volume option when opening compare.
	DefaultCompareStayOnVolumeDefault = true

	// DefaultProgressUIWakeDebounceMS is minimum spacing between main-loop wakes after worker EventProgress.
	DefaultProgressUIWakeDebounceMS = 150
	// JobProgressSlowRefreshInterval is the minimum spacing of job-progress work that need not
	// follow every progress wake: re-listing the destination panels while no new item started
	// (a growing file's size and time) and the free_space_on_progress_wake statfs.
	JobProgressSlowRefreshInterval = time.Second

	// DefaultBlockerDialogNextDebounceMS waits after answering one quick blocker dialog before
	// opening the next waiting prompt (0 opens immediately).
	DefaultBlockerDialogNextDebounceMS = 200
	// BlockerDialogNextDebounceMinMS / BlockerDialogNextDebounceMaxMS clamp jobs.blocker_dialog_next_debounce_ms.
	BlockerDialogNextDebounceMinMS = 0
	BlockerDialogNextDebounceMaxMS = 5000

	// DefaultThroughputChartWindowSec is the jobs details throughput strip span (clamped 20–120 in Validate).
	DefaultThroughputChartWindowSec = 45
	// DefaultThroughputChartColumnMS is wall time per chart column and chart ticker interval (clamped in Validate).
	DefaultThroughputChartColumnMS = 400
	// ThroughputChartColumnMinMS / ThroughputChartColumnMaxMS clamp [jobs].throughput_chart_column_ms in Validate.
	ThroughputChartColumnMinMS = 80
	ThroughputChartColumnMaxMS = 2000
	// ThroughputChartColumnMSLiveStep is the +/- adjustment step in the jobs Details panel (not persisted).
	ThroughputChartColumnMSLiveStep = 50
	// DefaultThroughputChartEnabled turns on the jobs details throughput strip + chart rendering.
	DefaultThroughputChartEnabled = true
	// DefaultProgressLightbar turns on the moving light-bar highlight over the menu-bar job
	// progress bar's done span, and suppresses the menu-bar spinner for file-operation jobs.
	DefaultProgressLightbar = true

	// DefaultJobsOperationsMemoryRows is how many Operations-pane rows a job keeps in memory
	// before its log spills to the cache directory (0 keeps every row in memory).
	DefaultJobsOperationsMemoryRows = 50000
	// JobsOperationsMemoryRowsMin is the smallest non-zero jobs.operations_memory_rows.
	JobsOperationsMemoryRowsMin = 1000
	// DefaultJobsOperationsRefreshIntervalMS is the minimum time between Operations-pane rebuilds
	// caused by job activity (0 rebuilds every frame); user actions always rebuild at once.
	DefaultJobsOperationsRefreshIntervalMS = 250
	// JobsOperationsRefreshIntervalMaxMS is the largest jobs.operations_refresh_interval_ms.
	JobsOperationsRefreshIntervalMaxMS = 5000

	// Jobs view Operations pane placement TOML values for [jobs].operations_layout.
	JobsOperationsLayoutSide   = "side"
	JobsOperationsLayoutBottom = "bottom"
	// DefaultJobsOperationsLayout puts Operations across the full width below Queue and Details.
	DefaultJobsOperationsLayout = JobsOperationsLayoutBottom

	// Jobs view Operations pane row order TOML values for [jobs].operations_order.
	JobsOperationsOrderNewestFirst = "newest_first"
	JobsOperationsOrderNewestLast  = "newest_last"
	// DefaultJobsOperationsOrder lists the newest Operations row at the top.
	DefaultJobsOperationsOrder = JobsOperationsOrderNewestFirst

	// DefaultFreeSpaceOnProgressWake schedules async statfs on both panels after progress UI wakes,
	// at most once per JobProgressSlowRefreshInterval.
	DefaultFreeSpaceOnProgressWake = true
	// DefaultFreeSpacePollIntervalSecs is the period for background volume free-space refresh while jobs run (0 disables).
	DefaultFreeSpacePollIntervalSecs = 5

	// DefaultScanYieldIntervalMS is cooperative sleep duration during pre-scan walks.
	DefaultScanYieldIntervalMS = 50
	// DefaultScanYieldWorkMS is how long a pre-scan walk runs between cooperative sleeps of
	// DefaultScanYieldIntervalMS. Yields are per time slice, not per entry count, so a walk over
	// cached metadata runs at disk speed instead of being capped at a fixed entries/sec rate.
	DefaultScanYieldWorkMS = 200
	// DefaultScanYieldCheckEveryN is how many walk entries pass between pre-scan yield checks;
	// it only bounds how often the time-slice clock is read (not user config).
	DefaultScanYieldCheckEveryN = 64
	// DefaultScanProgressMinIntervalMS throttles scan-progress UI events during pre-scan walks.
	DefaultScanProgressMinIntervalMS = 200
	// DefaultScanAdaptiveThrottle enables the pre-scan counting walk's adaptive contention probe.
	DefaultScanAdaptiveThrottle = true
	// DefaultPlanStreamBufferItems bounds the pre-scan producer's PlanItem channel so a
	// multi-terabyte/million-file walk holds only a few hundred KB of buffered items in memory
	// regardless of tree size, same order of magnitude as DefaultScanYieldCheckEveryN.
	DefaultPlanStreamBufferItems = 256

	// DefaultScanThrottleProbeIntervalSec is how often the pre-scan counting walk's adaptive
	// throttle re-probes for measurable contention with the transfer (see jobbridge.ScanFunc).
	DefaultScanThrottleProbeIntervalSec = 4
	// DefaultScanThrottleProbeWindowMS is how long each probe pauses the counting walk while
	// comparing throughput just before vs. during the pause.
	DefaultScanThrottleProbeWindowMS = 800
	// DefaultScanThrottleSignificantDropThreshold is the fractional throughput increase during a
	// probe pause (relative to just before it) required to count as "pausing measurably helped".
	DefaultScanThrottleSignificantDropThreshold = 0.20
	// DefaultScanThrottleDutyPauseInitialMS seeds the counting walk's duty-cycle pause the first
	// time a probe measures a benefit (starting from a zero pause).
	DefaultScanThrottleDutyPauseInitialMS = 50
	// DefaultScanThrottleDutyPauseMaxMS caps the extra pause injected per counting-walk yield tick.
	DefaultScanThrottleDutyPauseMaxMS = 500
	// DefaultScanThrottleDutyPauseGrowFactor scales the duty-cycle pause up after a probe measures
	// a benefit.
	DefaultScanThrottleDutyPauseGrowFactor = 1.5
	// DefaultScanThrottleDutyPauseDecayFactor scales the duty-cycle pause down after a probe finds
	// no benefit.
	DefaultScanThrottleDutyPauseDecayFactor = 0.5

	DefaultPreservePermissions        = true
	DefaultPreserveTimestamps         = true
	DefaultDereferenceSymlinks        = false
	DefaultCopyBufferKiB              = 256
	DefaultSyncAfterEachFile          = true
	DefaultDiskSpaceCheckMinFileBytes = 50 * 1024 * 1024
	DefaultCowFileCloning             = true
	DefaultCopyFileRange              = true
	// DefaultCopyFileRangeChunkMiB bounds each copy_file_range(2) syscall so job
	// cancellation (checked between chunks) responds promptly instead of blocking
	// for the whole remaining file.
	DefaultCopyFileRangeChunkMiB   = 8
	DefaultSparseFileCopy          = false
	DefaultPreallocateDestination  = false
	DefaultPreallocateMinFileBytes = 1024 * 1024
	DefaultSyncAtJobEnd            = false
	DefaultSyncMinFileKiB          = 0
	// DefaultSyncWriteBehindMiB bounds how far copy progress can run ahead of the disk when
	// sync_after_each_file is on: an extra fsync every this many MiB during a large file's copy,
	// so the end-of-file fsync stays short. 0 disables the mid-copy fsyncs.
	DefaultSyncWriteBehindMiB = 64

	// FlattenDefaultLocationActive is the active panel path for flatten dialog default destination.
	FlattenDefaultLocationActive = "active"
	// FlattenDefaultLocationInactive is the inactive panel path for flatten dialog default destination.
	FlattenDefaultLocationInactive = "inactive"
	// DefaultFlattenDefaultLocation is the initial flatten destination prefill panel.
	DefaultFlattenDefaultLocation = FlattenDefaultLocationActive

	// DefaultFlattenRecursive is the initial state of the flatten dialog recursive checkbox.
	DefaultFlattenRecursive = false
	// DefaultFlattenRemoveEmptyDirs is the initial state of the flatten dialog remove-empty checkbox.
	DefaultFlattenRemoveEmptyDirs = true
	// DefaultRemoveDanglingDirs enables the post move/delete prompt to remove directories
	// left empty by the completed job.
	DefaultRemoveDanglingDirs = true
	// DefaultRenameFocusAfter is the initial state of the rename dialog focus-after-rename checkbox.
	DefaultRenameFocusAfter = false
	// DefaultFocusOtherPanelAfterTransfer selects the first transferred entry in the other
	// panel after a copy/move into that panel's cwd, when the user has not moved its cursor.
	DefaultFocusOtherPanelAfterTransfer = true

	// Built-in column profile names (columnprofile.Builtins).
	ColumnProfileModified             = "modified"
	ColumnProfilePermissions          = "permissions"
	ColumnProfileOwnership            = "ownership"
	ColumnProfilePermissionsOwnership = "permissions-ownership"
	ColumnProfileBrief                = "brief"
	ColumnProfileIndex                = "index"
	ColumnProfileTagList              = "tag-list"

	// DefaultColumnProfile is the default [panels].default_column_profile.
	DefaultColumnProfile = ColumnProfileBrief
	// DefaultFileIndexProfile is the default [fileindex].default_profile.
	DefaultFileIndexProfile = ColumnProfileIndex

	// Panel zoom: widen the active browser column when [ui.zoom].active_panel is true.
	DefaultZoomActivePanel          = true
	DefaultPanelZoomActivePercent   = 70
	DefaultPanelZoomInactivePercent = 30
	// DefaultZoomMaxNameWidth: panel zoom applies only while the active panel's file-name column
	// at an even 50/50 split is narrower than this many cells (0 = no limit). 60 is the name column of a 142-cell terminal with icons
	// on and no meta columns in the default brief listing: half the terminal is 71 cells, minus 2
	// border, 1 icon gutter and 2 icon strip is 66 row text, minus 6 (space + 5-cell size) is 60.
	DefaultZoomMaxNameWidth = 60
	// DefaultZoomMaxHeight: in stacked layout, panel zoom applies only while terminal height
	// (cells) is below this value (0 = no limit).
	DefaultZoomMaxHeight = 45

	// Pane split orientation TOML values for [ui.zoom].orientation.
	PaneSplitSideBySide = "side_by_side"
	PaneSplitStacked    = "stacked"
	// DefaultPaneSplitOrientation is the default twin-pane layout (primary left, secondary right).
	DefaultPaneSplitOrientation = PaneSplitSideBySide
	// OtherCopiesFollow is the [ui].other_copies_orientation value for the file panels' orientation.
	OtherCopiesFollow = "follow"
	// DefaultOtherCopiesOrientation is the default [ui].other_copies_orientation.
	DefaultOtherCopiesOrientation = PaneSplitStacked

	// DefaultSelectedPanelMaxRows is the effective selected-strip row cap when
	// [ui].selected_panel_max_rows is 0 (sentinel meaning "use this default").
	DefaultSelectedPanelMaxRows = 5

	// DefaultSelectedPanelActivePercent is the strip share of panel height (side-by-side, focused)
	// or width (stacked) when the selected strip has keyboard focus / is shown stacked.
	DefaultSelectedPanelActivePercent = 50
	// SelectedPanelActivePercentMin / Max clamp [ui].selected_panel_active_percent in Validate.
	SelectedPanelActivePercentMin = 10
	SelectedPanelActivePercentMax = 90

	// DefaultNarrowPanelsNameOnly: when true, file panels whose list row text width is below
	// NarrowPanelRowTextWidthThreshold render only the name column (size / meta / mtime / perm hidden).
	DefaultNarrowPanelsNameOnly = true

	// TabSlots is the number of tab slots of each file panel (slots 1..TabSlots).
	TabSlots = 9
	// DefaultTabLabels: when true, a panel's tab bar shows each tab's directory name (a tag view's tags) after
	// its slot number. TabLabelMinCells is the narrowest a label may be cut to; below it the bar shows
	// slot numbers only.
	DefaultTabLabels = true
	TabLabelMinCells = 4

	// VolumeInfo* are the [ui].volume_info modes for the panel title's free-space label:
	// full "313G / 1817G (17%)", medium "313G (17%)", small "313G", none hides it.
	VolumeInfoFull   = "full"
	VolumeInfoMedium = "medium"
	VolumeInfoSmall  = "small"
	VolumeInfoNone   = "none"
	// DefaultVolumeInfo is the built-in [ui].volume_info mode.
	DefaultVolumeInfo = VolumeInfoSmall

	// ProgramStatusTmux* are the [ui].program_status_tmux modes: how program status reports
	// (OSC 7501) are sent under tmux. Native leaves them to tmux, which handles them from 3.9 on,
	// passthrough wraps them for the outer terminal, auto picks by the tmux version.
	ProgramStatusTmuxAuto        = "auto"
	ProgramStatusTmuxNative      = "native"
	ProgramStatusTmuxPassthrough = "passthrough"
	// DefaultProgramStatusTmux is the built-in [ui].program_status_tmux mode.
	DefaultProgramStatusTmux = ProgramStatusTmuxAuto

	// DefaultOtherPanelMatchMarks: when true, each panel marks names that also exist in the other
	// panel's (different) directory.
	DefaultOtherPanelMatchMarks = true

	// DefaultPanelEntryCounts: when true, file panels show their file and folder counts on the
	// bottom border.
	DefaultPanelEntryCounts = true

	// DefaultLeaderMenuShowDirectKeys shows the preferred global keybind after each action name
	// in the leader menu (e.g. "Copy F5").
	DefaultLeaderMenuShowDirectKeys = true

	// DefaultPanelScrollbar is the file-list scrollbar indicator style (none, thumb, or bar).
	DefaultPanelScrollbar = "thumb"
	// DefaultPanelScrollbarInactive shows scrollbars on the inactive panel when true.
	DefaultPanelScrollbarInactive = false

	// DefaultScrollMode is the file-list scroll policy (minimal, center, or edge).
	DefaultScrollMode = "edge"
	// DefaultScrollEdgeMargin is rows of buffer above/below the cursor before edge mode scrolls.
	DefaultScrollEdgeMargin = 5
	// ScrollEdgeMarginMax is the upper bound for [ui.scroll].edge_margin after Validate.
	ScrollEdgeMarginMax = 50

	// DefaultScreenRenderHashCache skips terminal Show when the logical screen buffer matches the
	// last pushed frame (reduces flicker and I/O on slow links). Set [ui].screen_render_hash_cache = false to always flush.
	DefaultScreenRenderHashCache = true
	// DefaultMouse is the built-in [ui].mouse value. Mouse reporting takes over the terminal's own text
	// selection (Shift+drag selects instead) and needs `set -g mouse on` in tmux.
	DefaultMouse = true
	// DefaultShowWelcome is the built-in [ui].show_welcome value: the welcome screen opens at startup.
	DefaultShowWelcome = true
	// DefaultViMotion is the built-in [ui].vi_motion value: the vi-motion toggle key switches the
	// mode on and off. When false the key does nothing (in the browser and in every view).
	DefaultViMotion = true
	// DefaultPreferFunctionKeys is the built-in [ui].prefer_function_keys value: footer and menu key
	// hints show the F-key of an action. When false they show its other binding where it has one.
	DefaultPreferFunctionKeys = true

	// DefaultTooltips is the built-in [ui].tooltips value: dialogs show the focused widget's
	// tooltip (the find dialog's advanced fields explain their syntax).
	DefaultTooltips = true
	// DefaultTooltipDelayMS is how long a dialog widget must hold focus before its tooltip appears.
	DefaultTooltipDelayMS = 800
	// MouseDoubleClickMS is the largest gap between two left presses on the same row that still
	// counts as a double click.
	MouseDoubleClickMS = 400
	// MouseCopyToastMaxRunes is the selection length from which the copy toast of a mouse selection
	// gives the line count instead of the selected text.
	MouseCopyToastMaxRunes = 70
	// MouseWheelRows is how many rows one wheel notch moves over a file panel or the preview beside it.
	MouseWheelRows = 3
	// NarrowPanelRowTextWidthThreshold is the row text width (cells) below which a panel counts as
	// "narrow" for optional name-only listing (see [ui].narrow_panels_name_only).
	// 40 targets a 50/50 split on an 80-column terminal (inner listing width 38) with file icons off;
	// with icons on, the text budget is three cells narrower so the gate still trips.
	NarrowPanelRowTextWidthThreshold = 40
	// MinPanelNameWidthWithMeta is the narrowest name column (cells) a panel keeps while showing meta
	// columns: columns that would squeeze the name below it are dropped, rightmost first.
	MinPanelNameWidthWithMeta = 20
	// MinPanelNameWidth is the legibility floor for the name column (cells). A panel whose name
	// column would be narrower lists names only, whatever [ui].narrow_panels_name_only says; an
	// inactive panel still narrower than this when listing names only is hidden.
	MinPanelNameWidth = 10

	// MinCarouselPanelInnerWidth is the minimum interior width (cells inside the panel frame) for carousel mode.
	MinCarouselPanelInnerWidth = 72 // 3 × MinCarouselColumnWidth
	// MinCarouselColumnWidth is the minimum width per carousel column (parent, center, child).
	MinCarouselColumnWidth = 24
	// MinCarouselFilePreviewColumnWidth is the minimum child-column width for carousel file preview
	// (unless HideInactivePanel gives the active panel full terminal width).
	MinCarouselFilePreviewColumnWidth = 32

	// CarouselFitSuffixSlots is how many row suffix indicators (subtree selection, pin, job
	// marks, ...) a fit-to-content carousel column reserves room for beyond its longest name, so
	// a marked row keeps its full name instead of truncating.
	CarouselFitSuffixSlots = 3

	// DefaultCarouselSplit is the default carousel column width spec (parent | center | child).
	// Parent fits to content up to 22 cells; center takes the flex remainder; child is 62 cells.
	DefaultCarouselSplit0 = "<22"
	DefaultCarouselSplit1 = "*"
	DefaultCarouselSplit2 = "62"

	// DefaultCarouselAutohideInactivePanel hides the inactive twin panel while the active
	// panel is in carousel mode.
	DefaultCarouselAutohideInactivePanel = true

	// DefaultUserMenuFileName is the basename of the user menu definition under the config directory
	// when [user_menu].file is empty.
	DefaultUserMenuFileName = "menu.toml"

	// DefaultMetaFileName is the basename of the meta column command definitions file under the
	// config directory when [meta].file is empty.
	DefaultMetaFileName = "meta.toml"

	// DefaultPoolsFileName is the basename of the work-pool definitions file under the config
	// directory when [pools].file is empty.
	DefaultPoolsFileName = "pools.toml"

	// DefaultStatusCommandsFileName is the basename of the status-command definitions file
	// (menu-bar status segments) under the config directory.
	DefaultStatusCommandsFileName = "status.toml"

	// DefaultMassRenamePatternsFileName is the basename of the saved mass-rename patterns file
	// under the config directory when [mass_rename].file is empty.
	DefaultMassRenamePatternsFileName = "patterns.toml"
	// DefaultColumnProfilesFileName is the basename of the saved column profiles file.
	DefaultColumnProfilesFileName = "column-profiles.toml"
	// DefaultFilterPatternsFileName is the basename of the saved Filter dialog patterns file
	// under the config directory when [filter].file is empty.
	DefaultFilterPatternsFileName = "filters.toml"

	// DefaultFileIndexDatabase is [fileindex].database: empty uses fileindex's config.ini path.
	DefaultFileIndexDatabase = ""
	// DefaultFileIndexWorkers is [fileindex].workers: 0 uses config.ini's parallel_workers.
	DefaultFileIndexWorkers = 0
	// FileIndexWorkersMax clamps [fileindex].workers.
	FileIndexWorkersMax = 256
	// DefaultFileIndexBrowserScanMaxDepth is [fileindex].browser_scan_max_depth: how many directory
	// levels the automatic drift check of an indexed folder descends. -1 is unlimited, 0 turns
	// the automatic check off.
	DefaultFileIndexBrowserScanMaxDepth = 3
	// FileIndexBrowserScanMaxDepthUnlimited is the [fileindex].browser_scan_max_depth value for
	// no depth limit; lower values are clamped to it.
	FileIndexBrowserScanMaxDepthUnlimited = -1
	// DefaultFileIndexAutoScan is [fileindex].auto_scan: Browse with fileindex does not queue a
	// scan of a directory that differs from the index by itself.
	DefaultFileIndexAutoScan = false
	// DefaultFileIndexAutoScanMaxSize is [fileindex].auto_scan_max_size: an automatic scan only
	// starts for a directory whose indexed size is at most this size (8 GiB).
	DefaultFileIndexAutoScanMaxSize ByteSize = 8 << 30
	// DefaultFileIndexHash is [fileindex].hash: scans hash the files they index.
	DefaultFileIndexHash = true
	// DefaultFileIndexStartBrowseWith is [fileindex].start_browse_with: panels start without the overlay.
	DefaultFileIndexStartBrowseWith = false
	// DefaultFileIndexScanCommitIntervalMS is [fileindex].scan_commit_interval_ms: a scan commits
	// what it hashed this often. Every commit flushes the index's full-text index, so with many
	// small files per-count batches made the single database writer the bottleneck.
	DefaultFileIndexScanCommitIntervalMS = 1000
	// FileIndexScanCommitIntervalMinMS and FileIndexScanCommitIntervalMaxMS clamp
	// [fileindex].scan_commit_interval_ms.
	FileIndexScanCommitIntervalMinMS = 100
	FileIndexScanCommitIntervalMaxMS = 60000
	// FileIndexTagsColumn is the meta entry name of the fileindex tags column provider.
	FileIndexTagsColumn = "fileindex.tags"
	// FileIndexDirectoryColumn is the meta entry name of the fileindex directory column provider.
	FileIndexDirectoryColumn = "fileindex.directory"
	// FileIndexColumnOrder is the meta order of the first fileindex column; the others follow
	// one step each, all after meta.toml columns (default order 0).
	FileIndexColumnOrder = 1000
	// FileIndexCopiesWarn and FileIndexCopiesCritical are the meta alert rules of the fileindex
	// copies column: the count includes the file itself, so 1 means no other copy.
	FileIndexCopiesWarn     = ">1"
	FileIndexCopiesCritical = ">2"
	// FileIndexMaxWarnings caps the warning lines a scan or prune job keeps (per-file errors and
	// pruning log lines); the rest are counted in one final line.
	FileIndexMaxWarnings = 200

	// DefaultMetaEntryWorkers is the number of concurrent background workers used per meta column
	// entry when the entry does not specify its own workers value in meta.toml.
	DefaultMetaEntryWorkers = 2

	// DefaultPendingMarkerDelayMS is how long a meta command, directory scan or fileindex drift
	// check must run before its cell or row shows the pending marker (the checking icon);
	// faster work never flashes it. -1 never shows the marker, 0 shows it immediately.
	DefaultPendingMarkerDelayMS = 800

	// DefaultTreeRestoreTimeoutMS caps how long navigating into a tree-view directory waits,
	// measured from the start of the load, for the remembered expanded folders' children before
	// showing the listing; folders that miss it collapse. A same-directory reload is not capped.
	DefaultTreeRestoreTimeoutMS = 1500

	// DefaultMetaMaxActiveColumns caps how many meta columns may be active per panel at once.
	DefaultMetaMaxActiveColumns = 8

	// DefaultPoolMaxParallel is the upper clamp for [[pools]].max_parallel in pools.toml.
	DefaultPoolMaxParallel = 64

	// DefaultMessageLogMaxEntries caps status/toast lines retained for the Messages view (oldest dropped).
	DefaultMessageLogMaxEntries = 500

	// DefaultMessageSweep enables the left-to-right sweep-in animation of new toasts.
	DefaultMessageSweep = true

	// PreviewModeInternal highlights files in-process with Chroma (default).
	PreviewModeInternal = "internal"
	// PreviewModeExternal runs [preview].command as a subprocess.
	PreviewModeExternal       = "external"
	DefaultPreviewMode        = PreviewModeInternal
	DefaultPreviewStyle       = "catppuccin-frappe"
	DefaultPreviewLineNumbers = true
	DefaultPreviewTabWidth    = 4
	// DefaultPreviewImages enables terminal image previews when a graphics protocol is available.
	DefaultPreviewImages = true
	// PreviewImageProtocolAuto picks Kitty or sixel from the environment (see ResolveImageProtocol).
	PreviewImageProtocolAuto = "auto"
	// PreviewImageProtocolSixel forces DEC sixel encoding.
	PreviewImageProtocolSixel = "sixel"
	// PreviewImageProtocolKitty forces Kitty graphics protocol encoding.
	PreviewImageProtocolKitty = "kitty"
	// PreviewImageProtocolUeberzug forces the Überzug++ overlay (X11 / supported Wayland compositors).
	PreviewImageProtocolUeberzug = "ueberzug"
	// DefaultPreviewImageProtocol is the default [preview].image_protocol value.
	DefaultPreviewImageProtocol = PreviewImageProtocolAuto
	// PreviewTerminalCapabilityAuto/Yes/No are the tri-state values for [preview].terminal_sixel,
	// terminal_kitty, and terminal_kitty_placeholder — user-confirmed overrides for the
	// auto-detection heuristic in ResolveImageProtocol/TmuxSupportsKittyUnicodePlaceholders, set
	// via the M-F3 image-capabilities dialog. "auto" (default) leaves the heuristic in charge;
	// "yes"/"no" pin the answer regardless of what the environment/tmux introspection would guess.
	PreviewTerminalCapabilityAuto = "auto"
	PreviewTerminalCapabilityYes  = "yes"
	PreviewTerminalCapabilityNo   = "no"
	// DefaultPreviewTerminalSixel / DefaultPreviewTerminalKitty / DefaultPreviewTerminalKittyPlaceholder
	// are the default (auto) values for the three tri-state fields above.
	DefaultPreviewTerminalSixel            = PreviewTerminalCapabilityAuto
	DefaultPreviewTerminalKitty            = PreviewTerminalCapabilityAuto
	DefaultPreviewTerminalKittyPlaceholder = PreviewTerminalCapabilityAuto
	// PreviewImageMetadataOff/Basic/Essentials/Full are the [preview].image_metadata levels
	// controlling how much EXIF detail is shown under a still-image preview.
	PreviewImageMetadataOff        = "off"
	PreviewImageMetadataBasic      = "basic"
	PreviewImageMetadataEssentials = "essentials"
	PreviewImageMetadataFull       = "full"
	// DefaultPreviewImageMetadata is the default [preview].image_metadata level.
	DefaultPreviewImageMetadata = PreviewImageMetadataEssentials
	// DefaultPreviewVideoMetadata enables the ffprobe metadata line under video thumbnail grids.
	DefaultPreviewVideoMetadata = true
	// DefaultPreviewVideoThumbCols / Rows are the default video thumbnail grid size.
	DefaultPreviewVideoThumbCols = 2
	DefaultPreviewVideoThumbRows = 2
	// PreviewVideoThumbGridMin / Max clamp [preview].video_thumb_cols/rows in Validate.
	PreviewVideoThumbGridMin = 1
	PreviewVideoThumbGridMax = 6
	// DefaultPreviewVideoThumbWorkers is the default number of concurrent ffmpeg
	// frame-extraction processes used to build one video's thumbnail grid.
	DefaultPreviewVideoThumbWorkers = 2
	// PreviewVideoThumbWorkersMin / Max clamp [preview].video_thumb_workers in Validate.
	PreviewVideoThumbWorkersMin = 1
	PreviewVideoThumbWorkersMax = 8
	// DefaultPreviewPrefetch enables background image decode / video-thumb generation near the caret.
	DefaultPreviewPrefetch = true
	// DefaultPreviewPrefetchAlways, when false, limits prefetch to quick view or carousel mode.
	// When true, prefetch runs whenever [preview].prefetch is on.
	DefaultPreviewPrefetchAlways = false
	// DefaultPreviewPrefetchPreviewedDirectory also prefetches the directory listed by quick view or
	// the carousel, around the row where the cursor lands on entering it.
	DefaultPreviewPrefetchPreviewedDirectory = true
	// DefaultPreviewPrefetchWorkers is the default worker-pool size for preview prefetch. The
	// effective count is further capped to leave one CPU free for the UI thread (see
	// effectivePrefetchWorkers in internal/apphandler/preview/prefetch.go), so this can be set
	// generously without risking input-handling starvation on low-core machines — it only
	// determines how much of a many-core machine's headroom prefetch is allowed to use.
	DefaultPreviewPrefetchWorkers = 4
	// PreviewPrefetchWorkersMin / Max clamp [preview].prefetch_workers in Validate.
	PreviewPrefetchWorkersMin = 1
	PreviewPrefetchWorkersMax = 32
	// DefaultPreviewPrefetchWindow bounds background prefetch to entries within this many
	// positions of the cursor in each direction. Keeps prefetch from queuing an entire large
	// directory, which would let far-away files evict already-warm near-cursor cache entries.
	DefaultPreviewPrefetchWindow = 5
	// PreviewPrefetchWindowMin / Max clamp [preview].prefetch_window in Validate.
	PreviewPrefetchWindowMin = 1
	PreviewPrefetchWindowMax = 50
	// DefaultPreviewImageMaxEdgePx caps the longest edge of decoded stills before the final
	// cell-budget fit, for protocols/contexts that don't need the tmux-sixel payload-safety
	// clamp below. Default 0 = unrestricted (decode at native resolution, still bounded by
	// DefaultPreviewImageMaxDecodeMegapixels).
	DefaultPreviewImageMaxEdgePx = 0
	// PreviewImageMaxEdgePxMin clamps [preview].image_max_edge_px (when >0) and
	// [preview].tmux_sixel_max_edge_px in Validate.
	PreviewImageMaxEdgePxMin = 64
	// DefaultPreviewTmuxSixelMaxEdgePx caps the longest edge of decoded stills and video-thumb
	// grids for Sixel under tmux: Sixel is transmitted as one unchunked DCS escape sequence, and
	// tmux (through 3.5a) silently discards a single escape sequence over its hardcoded ~1MB
	// input buffer, so this keeps a typical payload safely below that ceiling. Kitty is exempt
	// (chunked into ≤4096-byte APC pieces), as is Sixel outside tmux (no equivalent buffer limit
	// documented for bare terminals).
	DefaultPreviewTmuxSixelMaxEdgePx = 1024
	// DefaultPreviewVideoThumbMaxEdgePx caps the longest edge of composited video-thumb grids
	// for protocols/contexts that don't need the tmux-sixel payload-safety clamp above. Unlike
	// still images, a video-thumb grid can't go fully unrestricted: buildVideoThumbGrid tiles
	// native-resolution frames into a cols×rows composite before this clamp is applied, so the
	// clamp is what bounds that intermediate composite's memory footprint. Higher than the
	// tmux-sixel default for better quality, but still bounded.
	DefaultPreviewVideoThumbMaxEdgePx = 2048
	// DefaultPreviewPrefetchMemoryMaxMB is the in-memory prefetch LRU budget (MiB).
	DefaultPreviewPrefetchMemoryMaxMB = 256
	// DefaultPreviewRenderCacheMaxMB is the in-memory LRU budget (MiB) for final render-ready
	// payloads (post cell-fit resize, post protocol-encode) keyed by exact pixel box. Matches
	// DefaultPreviewPrefetchMemoryMaxMB — a near-fullscreen preview box (e.g. -qp / F3) can
	// produce multi-MB Kitty/Sixel payloads per entry, not the "tens of KB" a small inactive-
	// column pane would; a low budget here causes real eviction thrashing (a warm near-cursor
	// entry getting evicted to make room for another) well within a normal ±window during active
	// navigation at that box size.
	DefaultPreviewRenderCacheMaxMB = 256
	// DefaultPreviewVideoThumbCacheMaxMB caps on-disk video thumbnail cache size (MiB).
	DefaultPreviewVideoThumbCacheMaxMB = 1024
	// DefaultPreviewVideoFingerprintCacheEntries caps how many video content fingerprints (the key
	// of the on-disk thumbnail cache) are remembered in memory, a few hundred bytes each. Not a
	// config key.
	DefaultPreviewVideoFingerprintCacheEntries = 32768
	// DefaultPreviewVideoThumbJPEGQuality is the JPEG quality of cached video thumbnail grids.
	// Not a config key.
	DefaultPreviewVideoThumbJPEGQuality = 85
	// DefaultPreviewImageMaxDecodeMegapixels caps decode/scale work for image previews
	// (width×height). Larger images fall back to metadata text. Not a config key.
	DefaultPreviewImageMaxDecodeMegapixels = 64
	// DefaultPreviewTmuxSixelColors is the sixel palette size used under tmux, well below the
	// protocol max of 256. tmux versions through 3.5a have a hardcoded ~1MB limit on a single
	// escape sequence's input buffer and silently discard anything larger (only tmux 3.6+
	// makes this configurable, via input-buffer-size); a smaller palette compresses far better
	// via sixel's run-length bands, keeping typical previews under that ceiling. Not a config
	// key.
	DefaultPreviewTmuxSixelColors = 64
	// DefaultPreviewTmuxSixelMaxBytes is a safety net below tmux's pre-3.6 hardcoded input
	// buffer limit: a sixel payload at or above this size under tmux falls back to metadata
	// text (after the shrink-retry loop in runImageCtx gives up) instead of risking a
	// silently truncated/garbled image. Based on empirical testing rather than tmux's
	// documented ~1MB buffer size: payloads above ~700KB have never worked reliably in
	// practice, so 500KB is used as a safe margin. Not a config key.
	DefaultPreviewTmuxSixelMaxBytes = 500_000
	// DefaultMaxPreviewBytes caps internal preview reads (matches cmdrun.MaxStreamBytes).
	DefaultMaxPreviewBytes = 512 * 1024
	// DefaultPreviewFirstPaintCells is the fewest highlighted cells a large text preview shows on
	// first paint, before the rest of the body arrives. It grows with the viewport.
	DefaultPreviewFirstPaintCells = 8 * 1024
	// DefaultPreviewAnalyseBytes caps how much of a file content-based language detection reads
	// when its name matches no lexer. Detection looks at markers near the top of a file, and its
	// cost grows with input size.
	DefaultPreviewAnalyseBytes = 16 * 1024
	// DefaultPreviewCommandsMaxStreamBytes caps stdout capture for a [[preview.commands]] rule,
	// well above cmdrun.MaxStreamBytes (512KiB, sized for typical text/ANSI output): a rule's
	// stdout may be a raw Sixel or Kitty graphics payload for a near-fullscreen pane, which can
	// legitimately run into several MB, and unlike text output, a payload truncated mid-escape-
	// sequence corrupts the terminal (an unterminated Sixel DCS or Kitty APC) rather than just
	// looking cut off. Not a config key.
	DefaultPreviewCommandsMaxStreamBytes = 8 * 1024 * 1024

	// DefaultPreviewGitDiffContextLines is the unified-diff context (-U) for git-dirty
	// file previews (F3 / quick view / carousel). Git's default (~3) shows only local
	// hunks; a large value keeps unchanged lines so the preview is the whole file with
	// +/- markers. Stream size is still capped by cmdrun.MaxStreamBytes.
	DefaultPreviewGitDiffContextLines = 1_000_000

	// DefaultFilePreviewCommand runs bat with line numbers, paging disabled, colors forced on (non-TTY stdout),
	// and wrap/width driven by {terminal_width} so output matches the inactive preview column.
	DefaultFilePreviewCommand = "bat -n --paging=never --color=always --wrap=auto --terminal-width=%w %f"

	// DefaultSFTPIdleTimeoutSecs is how long an unused SFTP connection stays open in the pool.
	DefaultSFTPIdleTimeoutSecs = 60
	// DefaultSFTPDialTimeoutSecs limits connect/handshake time.
	DefaultSFTPDialTimeoutSecs = 30
	// DefaultSFTPListTimeoutSecs limits how long any panel directory listing (SFTP ReadDir or
	// local, including slow network mounts) gets before the app gives up on it.
	DefaultSFTPListTimeoutSecs = 60

	// DefaultOperationsElevate offers sudo retry for file operations that hit a permission error.
	DefaultOperationsElevate = true

	// DefaultEditorElevate edits non-writable files via sudoedit.
	DefaultEditorElevate = true

	// DefaultShellSyncCwdOnReturn navigates the active panel to the process cwd after open shell exits.
	DefaultShellSyncCwdOnReturn = true
	// DefaultShellPersistent keeps one MC-style shell session alive across Ctrl+O toggles (Linux only).
	DefaultShellPersistent = true
	// DefaultShellTerminalPanelHeight is the embedded terminal panel's content row count
	// (excludes the separator row); clamped to a minimum of 3 in Config.Validate.
	DefaultShellTerminalPanelHeight = 10
	// MinShellTerminalPanelHeight is the lower clamp for [shell].terminal_panel_height in Config.Validate.
	MinShellTerminalPanelHeight = 3

	// DefaultStatusCommandIntervalMS is how often a status.toml [[command]] runs when it sets no
	// interval_ms.
	DefaultStatusCommandIntervalMS = 3000
	// StatusCommandIntervalMinMS is the lower clamp for status.toml interval_ms (smaller values
	// fall back to DefaultStatusCommandIntervalMS).
	StatusCommandIntervalMinMS = 500
	// DefaultStatusCommandMaxWidth is the default column cap for one status command's text.
	DefaultStatusCommandMaxWidth = 15
	// StatusCommandMaxWidthMin/Max clamp status.toml max_width.
	StatusCommandMaxWidthMin = 1
	StatusCommandMaxWidthMax = 200
)

// Default regexps for the Filter dialog's file-type checkboxes ([filter.types]). Matched against
// the entry basename.
const (
	DefaultFilterTypeVideos    = `(?i)\.(mkv|mp4|m4v|webm|avi|mov|wmv|flv|mpe?g|m2ts|mts|ts|vob|ogv|3gp|3g2|divx|rmvb|asf)$`
	DefaultFilterTypePictures  = `(?i)\.(jpe?g|png|gif|webp|bmp|tiff?|svg|heic|heif|avif|ico|raw|cr2|cr3|nef|arw|dng|orf|rw2|psd|xcf|jxl)$`
	DefaultFilterTypeArchives  = `(?i)\.(zip|rar|7z|tar|t?gz|tbz2?|txz|tzst|bz2|xz|zst|lz4?|lzma|z|cab|iso|dmg|deb|rpm|apk|jar|war)$`
	DefaultFilterTypeAudio     = `(?i)\.(mp3|flac|wav|ogg|oga|opus|m4a|aac|wma|alac|aiff?|ape|mka|mid|midi|dsf|wv)$`
	DefaultFilterTypeDocuments = `(?i)\.(pdf|docx?|odt|rtf|txt|md|xlsx?|ods|csv|pptx?|odp|epub|mobi|djvu|tex|pages|numbers|key)$`
)

// OpenSelectedConfirmThreshold is the most selected files Enter opens externally without asking:
// opening more than this many shows a Yes/No confirmation first. Not a user option.
const OpenSelectedConfirmThreshold = 5
