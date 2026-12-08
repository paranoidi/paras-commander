// Package dialog owns the file-operation and navigation-dialog family: the generic
// FileDialogField-based open/submit/key-handling machinery; the rename, mkdir, delete,
// duplicate, chmod, chown, symlink, and hardlink dialogs built on it; the mass-rename dialog;
// the archive-extract dialog; the flatten dialog; the bookmarks path picker and add-bookmark
// dialog; the copy/move transfer dialog (including the multi-location preview list and
// self-copy-rename flow); and the path-picker (history/bookmarks fuzzy picker) shared by the
// transfer, flatten, and file-dialog path fields. Dialog STATE (dialog.FileDialogState,
// dialog.TransferDialogState, dialog.PathPickerState, dialog.FlattenDialogState, etc.) lives in
// the shared ui.Model as usual; this package holds the orchestration (opening dialogs,
// dispatching keys, executing the underlying file operation).
//
// The settings/config-edit/message-theme/debounce-calibrate dialogs, the SFTP connect/password
// dialogs, the history dialog, and the quit/stash confirmations remain in internal/app (see
// docs/agents/architecture.md's Package layout section for why); this package reaches the few app-side pieces
// it still needs — SFTP password execution, opening the generic message dialog, the quick-filter
// check, and launching the external editor for mass-rename's External mode — through Host.
package dialog

import (
	"github.com/gdamore/tcell/v3"
	commandsctrl "github.com/paranoidi/paras-commander/internal/apphandler/commands"
	copiesviewctrl "github.com/paranoidi/paras-commander/internal/apphandler/copiesview"
	dedupctrl "github.com/paranoidi/paras-commander/internal/apphandler/dedup"
	jobsctrl "github.com/paranoidi/paras-commander/internal/apphandler/jobs"
	previewctrl "github.com/paranoidi/paras-commander/internal/apphandler/preview"
	uniquefilesctrl "github.com/paranoidi/paras-commander/internal/apphandler/uniquefiles"
	"github.com/paranoidi/paras-commander/internal/diskusage"
	"github.com/paranoidi/paras-commander/internal/filterpattern"
	"github.com/paranoidi/paras-commander/internal/fsbackend"
	"github.com/paranoidi/paras-commander/internal/fschange"
	"github.com/paranoidi/paras-commander/internal/keymap"
	"github.com/paranoidi/paras-commander/internal/ops"
	"github.com/paranoidi/paras-commander/internal/sched"
	"github.com/paranoidi/paras-commander/internal/ui"
)

// PathPickerValidatePayload carries a background path-picker filter existence check back to
// the main goroutine. Gen/Query identify the Arm that produced it; ApplyPathPickerValidatePayload
// discards the result if the picker closed, a newer check was armed, or the query has changed.
type PathPickerValidatePayload struct {
	Gen     uint64
	Query   string
	Invalid bool
}

// TransferDestValidatePayload carries a background copy/move/flatten destination existence
// check back to the main goroutine. Flatten selects which dialog the Arm targeted; Gen/Query
// identify that Arm. ApplyTransferDestValidatePayload discards the result if that dialog
// closed, a newer check was armed, or the typed destination has changed.
type TransferDestValidatePayload struct {
	Gen     uint64
	Query   string
	Invalid bool
	Flatten bool
}

// DeleteDialogScanNeedPayload carries the result of a background diskusage.DirectoriesNeedingScan
// pass (the per-directory mount-exclusion stat check) for the open delete confirmation dialog
// back to the main goroutine. Gen/Path identify the panel selection state the scan was computed
// from; if that's changed by the time this is applied, it's discarded as stale.
type DeleteDialogScanNeedPayload struct {
	Need []string
	Gen  uint64
	Path string
}

// Deps wires the dialog handler at app construction.
type Deps struct {
	Host   Host
	Screen tcell.Screen
	Model  *ui.Model

	// KeysRenameDialog / KeysMkdirDialog / KeysDialogInput are the [dialog.rename] /
	// [dialog.mkdir] / [dialog.input] keymap overlays. May be nil when no overlay chords are
	// configured.
	KeysRenameDialog *keymap.Map
	KeysMkdirDialog  *keymap.Map
	KeysDialogInput  *keymap.Map
	// KeysGlobal is the global keymap, consulted by the path-picker host-shortcut check
	// (bookmark.open opens the fuzzy picker from a focused path field).
	KeysGlobal *keymap.Map
	// KeysTransferDialog is the [dialog.transfer] keymap overlay, consulted by the transfer
	// dialog's active/inactive-panel destination shortcut.
	KeysTransferDialog *keymap.Map
	// KeysFlattenDialog is the [dialog.flatten] keymap overlay, consulted by the flatten
	// dialog's active/inactive-panel destination shortcut.
	KeysFlattenDialog *keymap.Map
	// KeysBookmarkDialog is the [dialog.bookmark] keymap overlay, consulted while the
	// bookmarks path picker is open (delete fzf-marks entry and open-in-panel chords).
	KeysBookmarkDialog *keymap.Map
	// KeysFindDialog is the [dialog.find] keymap overlay, whose view, edit and open-in-panel
	// chords the file-list path picker shares.
	KeysFindDialog *keymap.Map
	// KeysMassRenameDialog is the [dialog.mass_rename] keymap overlay, consulted while the
	// main mass-rename dialog is open (save/load/delete pattern chords).
	KeysMassRenameDialog *keymap.Map
	// KeysRunForEachDialog is the [dialog.run_for_each] keymap overlay, consulted while the
	// main run-for-each dialog is open (command-history chord).
	KeysRunForEachDialog *keymap.Map
	// KeysPatternDialog is the [dialog.pattern] keymap overlay, consulted while the Filter dialog
	// is open (save/load/history/delete pattern chords).
	KeysPatternDialog *keymap.Map

	// ConfigDir is the resolved config directory, used to locate patterns.toml when
	// Config().MassRename.File is empty (mirrors apphandler/meta.Deps.ConfigDir).
	ConfigDir string

	// Jobs enqueues the delete/transfer jobs backing rename-with-copy-select, mkdir
	// copy/move-select, delete, and duplicate.
	Jobs *jobsctrl.Handler
	// Commands runs the run-for-each dialog/batch backend (keymap.ActionFileRunForEach).
	Commands *commandsctrl.Handler
	// Preview is consulted after file-ops that can affect the open quick view / fullscreen
	// preview (refresh, or close when the previewed file itself was deleted).
	Preview *previewctrl.Handler
	// Dedup drives the "N directories left empty" confirmation shown after a dedup-view
	// delete leaves directories dangling (ExecuteDelete's dedup branch).
	Dedup *dedupctrl.Handler
	// Unique is the Find unique files view while it runs a transfer or delete on its files.
	Unique *uniquefilesctrl.Handler
	// Copies is the Other copies view while it runs a transfer or delete on its files.
	Copies *copiesviewctrl.Handler

	// DiskUsage / DiskUsageIgnore back the delete confirmation dialog's live size estimate;
	// both are constructed once at startup and never reassigned, so passing them as plain Deps
	// fields (rather than through Host) matches the compare handler's DiskIgnore precedent.
	DiskUsage       *diskusage.Engine
	DiskUsageIgnore diskusage.ShouldIgnoreFolder

	// FSSink receives the filesystem changes of every dialog operation (ADR 0023). Nil disables it.
	FSSink fschange.Sink

	// FileIndex receives the filesystem changes of every dialog operation (ADR 0028). Nil disables
	// it; a nil *fileindex.Index is harmless (Apply ignores its nil receiver) but pass a nil interface to mean "none".
	FileIndex fschange.Sink

	// PromptElevate asks the user whether a permission-denied local file step may be retried as
	// root (the app's single permission prompt). Nil disables elevation.
	PromptElevate ops.PermissionWaitFunc

	// Getenv looks up environment variables for bookmark file resolution (FZF_MARKS_FILE,
	// XDG_CONFIG_HOME). Nil means os.Getenv.
	Getenv func(string) string
}

// pendingPanelFocus defers a select-and-scroll until the target entry actually appears in the
// panel's listing. Used for duplicate's post-copy focus and for copy/move into the other panel:
// the queued job's terminal event refreshes the panel on its own schedule, decoupled from
// enqueue, so the target can't be tied to one specific reload (unlike rename/mkdir, which use
// RefreshBothPanelsWithFocus's one-shot OnApplied hook instead).
type pendingPanelFocus struct {
	panelID int
	listDir string
	// name is a single basename (duplicate focus-after); empty when using candidateNames.
	name string
	// path is the absolute path to select for name (nested tree rows); empty selects by name.
	path string
	// candidateNames are top-level dest names for transfer-to-other-panel focus; apply picks
	// the first that appears in the panel's visible listing order.
	candidateNames []string
	// snapCursorPath, when non-empty, must still match CurrentEntry at apply time or focus is aborted.
	snapCursorPath string
}

// Handler owns the file-operation dialog family: opening dialogs, dispatching their keys, and
// executing the underlying file operation.
type Handler struct {
	host                 Host
	screen               tcell.Screen
	model                *ui.Model
	keysRenameDialog     *keymap.Map
	keysMkdirDialog      *keymap.Map
	keysDialogInput      *keymap.Map
	keysGlobal           *keymap.Map
	keysTransferDialog   *keymap.Map
	keysFlattenDialog    *keymap.Map
	keysBookmarkDialog   *keymap.Map
	keysFindDialog       *keymap.Map
	keysMassRenameDialog *keymap.Map
	keysRunForEachDialog *keymap.Map
	keysPatternDialog    *keymap.Map
	configDir            string
	jobs                 *jobsctrl.Handler
	commands             *commandsctrl.Handler
	preview              *previewctrl.Handler
	dedup                *dedupctrl.Handler
	unique               *uniquefilesctrl.Handler
	copies               *copiesviewctrl.Handler
	diskUsage            *diskusage.Engine
	diskUsageIgnore      diskusage.ShouldIgnoreFolder
	fsSink               fschange.Sink
	indexSink            fschange.Sink
	promptElevate        ops.PermissionWaitFunc
	getenv               func(string) string // nil: bookmarks fall back to os.Getenv

	// rsyncLast is the Rsync dialog's last-used options (session only, see rsyncMemory).
	rsyncLast rsyncMemory
	// lookPath replaces exec.LookPath for finding rsync; tests inject a fake.
	lookPath func(file string) (string, error)

	// filePickerHiddenForView: the file-list picker is hidden behind the fullscreen viewer it opened.
	filePickerHiddenForView bool

	// deleteDialogScanFP is the last enqueued directory set fingerprint for the delete
	// confirmation dialog.
	deleteDialogScanFP string
	// deleteDialogSelGen / deleteDialogPanelPath / deleteDialogPrunedPaths skip ResolveSource
	// while the delete dialog is open.
	deleteDialogSelGen    uint64
	deleteDialogPanelPath string
	// deleteDialogPanelID is the panel the open delete dialog was resolved against (Compare
	// deletes from the focused column's panel, which need not be the active one), or
	// deleteDialogNoPanel; see deleteDialogPanel.
	deleteDialogPanelID     int
	deleteDialogPrunedPaths []string
	// deleteDialogScanArmedGen / deleteDialogScanArmedPath record what ReconcileDeleteDialogScans
	// last armed deleteDialogScanDebounce for, so repeated calls with an unchanged source (e.g.
	// once per event while the dialog just sits open) don't keep resetting the debounce timer
	// and postponing the scan indefinitely.
	deleteDialogScanArmedGen  uint64
	deleteDialogScanArmedPath string

	// pendingFocus defers post-job select-and-scroll (duplicate focus-after, or copy/move into
	// the other panel) until the target entry appears in the panel's listing; retried from
	// App.reconcileAfterEvent via ReconcilePendingPanelFocus.
	pendingFocus pendingPanelFocus

	// massRenameHistory is the in-memory, session-only (never persisted) list of recently-executed
	// mass-rename patterns, most-recent-first, capped at maxMassRenameHistory. Shown by the F3
	// pattern-history picker (openMassRenameHistoryPicker); patterns.toml is a separate list.
	massRenameHistory []ops.MassRenamePattern

	// massRenamePatternName is the name of the saved pattern last loaded, saved or overwritten
	// this session. The load and overwrite pickers open with it preselected (see
	// selectMassRenamePatternByName).
	massRenamePatternName string

	// filterHistory and groupSelectHistory are the in-memory, session-only lists of recently
	// applied Filter and Select group patterns (most recent first, deduplicated, capped at
	// maxPatternHistory).
	filterHistory      []filterpattern.Pattern
	groupSelectHistory []filterpattern.Pattern

	// savedPatternName is the name of the saved pattern last loaded, saved or overwritten this
	// session in either dialog; the load and overwrite pickers open on it.
	savedPatternName string
	// compareFilter and dedupFilter are the settings of the filter the Filter dialog last applied
	// to Compare / Find duplicates; reopening restores them while that filter is still active
	// (activeFilterPattern). A panel filter carries its settings in EntryFilter.Source.
	compareFilter filterpattern.Pattern
	dedupFilter   filterpattern.Pattern

	// pathPickerValidate / transferDestValidate debounce the path-picker filter's and the
	// transfer/flatten destination field's "does this path exist" background check; each Arm
	// snapshots the typed query and posts a PathPickerValidatePayload / TransferDestValidatePayload
	// (gen, query, result) through Screen so Run() applies it on the event loop.
	pathPickerValidate   sched.Debouncer
	transferDestValidate sched.Debouncer
	// pathPickerValidateSeq / transferDestValidateSeq identify the Arm that is allowed to
	// mutate dialog state; bumped on every Arm and on close/Invalidate so an in-flight
	// existence check cannot land on a superseded query or a reopened dialog.
	pathPickerValidateSeq   uint64
	transferDestValidateSeq uint64
	// pathExistsFn, when set, replaces pathpick.TypedDoesNotExist for those checks. Tests inject
	// a delayed fake so a slower check can be released after a newer one has been armed.
	pathExistsFn func(panelPath, home, raw string) bool
	// pathPickerMissingGen guards ApplyPathPickerMissing against a stale background missing-path
	// scan (StartPathsMissingScan) landing after the picker closed or reopened with a new item
	// set; bumped by startPathPickerMissingScan and ClosePathPicker.
	pathPickerMissingGen uint64
	// deleteDialogScanDebounce defers the delete dialog's per-directory mount-exclusion stat
	// check (which of its directories still need a background disk-usage scan) to a background
	// goroutine instead of running it inline in ReconcileDeleteDialogScans on the main goroutine.
	deleteDialogScanDebounce sched.Debouncer

	// remoteFileOpGen tags background mkdir/rename/dest-probe workers; ApplyRemoteFileOp
	// drops a payload whose Gen no longer matches (dialog cancelled or a newer op started).
	remoteFileOpGen uint64
	// selectionResolveGen tags the file-operation dispatch a background selection resolve belongs
	// to (see deferForSelectionResolve); every dispatch bumps it, superseding a pending resolve.
	selectionResolveGen uint64
	// selectionPendingGen is the selectionResolveGen of a selection resolve awaiting its payload
	// (0: none); it stops matching selectionResolveGen once a newer dispatch supersedes it.
	selectionPendingGen uint64
	// probeGen is the remoteFileOpGen of a transfer/duplicate/extract probe awaiting its payload
	// (0: none); it stops matching remoteFileOpGen once superseded.
	probeGen uint64
	// testRemote, when set, replaces Stat/Mkdir/Rename/List used by remote workers so tests
	// can request an SFTP password without dialing SSH.
	testRemote fsbackend.Backend
}

// New constructs a Handler.
func New(d Deps) *Handler {
	return &Handler{
		rsyncLast:            newRsyncMemory(),
		host:                 d.Host,
		screen:               d.Screen,
		model:                d.Model,
		keysRenameDialog:     d.KeysRenameDialog,
		keysMkdirDialog:      d.KeysMkdirDialog,
		keysDialogInput:      d.KeysDialogInput,
		keysGlobal:           d.KeysGlobal,
		keysTransferDialog:   d.KeysTransferDialog,
		keysFlattenDialog:    d.KeysFlattenDialog,
		keysBookmarkDialog:   d.KeysBookmarkDialog,
		keysFindDialog:       d.KeysFindDialog,
		keysMassRenameDialog: d.KeysMassRenameDialog,
		keysRunForEachDialog: d.KeysRunForEachDialog,
		keysPatternDialog:    d.KeysPatternDialog,
		configDir:            d.ConfigDir,
		jobs:                 d.Jobs,
		commands:             d.Commands,
		preview:              d.Preview,
		dedup:                d.Dedup,
		unique:               d.Unique,
		copies:               d.Copies,
		diskUsage:            d.DiskUsage,
		diskUsageIgnore:      d.DiskUsageIgnore,
		fsSink:               d.FSSink,
		indexSink:            d.FileIndex,
		promptElevate:        d.PromptElevate,
		getenv:               d.Getenv,
	}
}
