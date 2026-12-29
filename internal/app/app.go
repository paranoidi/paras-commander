// Package app wires together UI, state, and services for the TUI application.
package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime/debug"
	"sync"
	"sync/atomic"
	"time"

	"github.com/paranoidi/paras-commander/internal/cmdrun"

	"github.com/paranoidi/paras-commander/internal/quickfilter"

	"github.com/gdamore/tcell/v3"
	commandsctrl "github.com/paranoidi/paras-commander/internal/apphandler/commands"
	comparectrl "github.com/paranoidi/paras-commander/internal/apphandler/compare"
	copiesviewctrl "github.com/paranoidi/paras-commander/internal/apphandler/copiesview"
	dedupctrl "github.com/paranoidi/paras-commander/internal/apphandler/dedup"
	dialogctrl "github.com/paranoidi/paras-commander/internal/apphandler/dialog"
	fileindexctrl "github.com/paranoidi/paras-commander/internal/apphandler/fileindex"
	findctrl "github.com/paranoidi/paras-commander/internal/apphandler/find"
	jobsctrl "github.com/paranoidi/paras-commander/internal/apphandler/jobs"
	jumpctrl "github.com/paranoidi/paras-commander/internal/apphandler/jump"
	metactrl "github.com/paranoidi/paras-commander/internal/apphandler/meta"
	pinctrl "github.com/paranoidi/paras-commander/internal/apphandler/pin"
	previewctrl "github.com/paranoidi/paras-commander/internal/apphandler/preview"
	uniquefilesctrl "github.com/paranoidi/paras-commander/internal/apphandler/uniquefiles"
	"github.com/paranoidi/paras-commander/internal/columnprofile"
	"github.com/paranoidi/paras-commander/internal/config"
	"github.com/paranoidi/paras-commander/internal/dirwatch"
	"github.com/paranoidi/paras-commander/internal/diskusage"
	"github.com/paranoidi/paras-commander/internal/fileindex"
	"github.com/paranoidi/paras-commander/internal/foldercolor"
	_ "github.com/paranoidi/paras-commander/internal/fsbackend/file"
	_ "github.com/paranoidi/paras-commander/internal/fsbackend/sftp"
	"github.com/paranoidi/paras-commander/internal/fschange"
	"github.com/paranoidi/paras-commander/internal/gitignore"
	"github.com/paranoidi/paras-commander/internal/gitstatus"
	"github.com/paranoidi/paras-commander/internal/jobbridge"
	"github.com/paranoidi/paras-commander/internal/jobs"
	"github.com/paranoidi/paras-commander/internal/keymap"
	"github.com/paranoidi/paras-commander/internal/localfs"
	"github.com/paranoidi/paras-commander/internal/oplog"
	"github.com/paranoidi/paras-commander/internal/panel"
	"github.com/paranoidi/paras-commander/internal/panelcarousel"
	"github.com/paranoidi/paras-commander/internal/pathloc"
	"github.com/paranoidi/paras-commander/internal/pools"
	"github.com/paranoidi/paras-commander/internal/preview"
	"github.com/paranoidi/paras-commander/internal/preview/chromastyles"
	"github.com/paranoidi/paras-commander/internal/primitive"
	"github.com/paranoidi/paras-commander/internal/sched"
	"github.com/paranoidi/paras-commander/internal/sshconfig"
	"github.com/paranoidi/paras-commander/internal/subshell"
	"github.com/paranoidi/paras-commander/internal/tcellshim"
	"github.com/paranoidi/paras-commander/internal/theme"
	"github.com/paranoidi/paras-commander/internal/ui"
	"github.com/paranoidi/paras-commander/internal/ui/dialog"
	"github.com/paranoidi/paras-commander/internal/ui/dialog/dlg"
	"github.com/paranoidi/paras-commander/internal/ui/menu"
	"github.com/paranoidi/paras-commander/internal/usermenu"
	"github.com/paranoidi/paras-commander/internal/workpool"
)

// statusMessagePayload is posted through tcell when a transient status banner TTL elapses
// (sweepFrame false) or every toastSweepFrame while a new banner sweeps in (sweepFrame true).
type statusMessagePayload struct {
	gen        uint64
	sweepFrame bool
}

// toastSweepFrame is the toast sweep-in animation step (~60 fps).
const toastSweepFrame = 16 * time.Millisecond

// spinnerTickPayload is posted periodically to animate the menu-bar activity spinner.
type spinnerTickPayload struct{}

// idleSortKind distinguishes which idle re-sort timer fired. Disk-usage and meta-column idle
// sort post the identically-shaped {PanelID, Epoch} payload and share one interrupt-switch case
// (see handleInterruptPayload) rather than each getting its own arm — that switch is already at
// the gocyclo complexity cap, and the two mechanisms (timer/epoch staleness guard, arm/invalidate
// on user activity and directory change) are otherwise identical; see disk_usage.go and
// meta_idle_sort.go.
type idleSortKind uint8

const (
	idleSortKindDisk idleSortKind = iota
	idleSortKindMeta
)

// idleSortPayload applies a deferred idle re-sort for one panel after the idle delay, for
// whichever mechanism Kind names.
type idleSortPayload struct {
	Kind    idleSortKind
	PanelID int
	Epoch   uint64
}

// applyIdleSortPayload dispatches an idleSortPayload to the disk-usage or meta-column idle
// re-sort applier per Kind. Split out from handleInterruptPayload's switch (a single case there)
// so the dispatch's own branching doesn't count toward that function's already-capped cyclomatic
// complexity.
func (a *App) applyIdleSortPayload(d idleSortPayload) {
	switch d.Kind {
	case idleSortKindDisk:
		a.applyIdleDiskSort(d.PanelID, d.Epoch)
	case idleSortKindMeta:
		a.applyMetaIdleSort(d.PanelID, d.Epoch)
	}
}

// diskUsageRedrawPayload flushes debounced disk-usage cache/paint updates while a scan is busy.
type diskUsageRedrawPayload struct{}

// dirLoadingIndicatorPayload arms the row working-indicator icon for one panel's pending
// navigation load once it has been in flight longer than panel.LoadingIndicatorDelay.
type dirLoadingIndicatorPayload struct {
	PanelID int
	Epoch   uint64
}

type diskIdleSortPanel struct {
	timer *time.Timer
	epoch uint64
	// navPath records the last reconciled panel cwd so the debounce survives a benign reconcile
	// but resets on chdir.
	navPath string
}

// diskUsageState groups the disk-usage engine and its scan/idle-sort bookkeeping.
type diskUsageState struct {
	engine *diskusage.Engine
	ignore diskusage.ShouldIgnoreFolder
	// scanToastArmed is set when a user-initiated disk usage scan starts and cleared
	// after the "scan finished" toast fires. Selection-size background scans do not set it, so
	// their EventJobFinished completions never trigger the toast even when DiskUsageShown is true.
	scanToastArmed bool
	redrawTimer    sched.Debouncer
	// deferPoll skips one pollDiskUsageUpdates drain after partial file-list nav while a scan is busy.
	deferPoll atomic.Bool
}

// sftpState groups SFTP connection-prompt state (host-key/password waiters),
// prompt serialization, and the SFTP connect
// dialog's target panel and host list.
type sftpState struct {
	touchConn          func(context.Context, pathloc.Path) error // defaults to sftpTouchConn; tests set it per App
	mu                 sync.Mutex
	hostKeyWait        *sftpHostKeyWait
	passwordWait       *sftpPasswordWait
	connectTargetPanel int
	connectHosts       []sshconfig.HostEntry
	promptOnce         sync.Once
	promptSem          chan struct{}
	promptID           atomic.Uint64
}

// syncFollowNavFlushPayload applies latched panel sync after file-list cursor debounce elapses.
type syncFollowNavFlushPayload struct{}

// selectionScanNeedPayload carries the result of a background diskusage.DirectoriesNeedingScan
// pass (the per-directory mount-exclusion stat check) for one panel's selection back to the main
// goroutine. Gen is the panel's SelectionDerivedGen() at dispatch time; if the selection has
// changed again by the time this is applied, it's discarded as stale.
type selectionScanNeedPayload struct {
	PanelID int
	Need    []string
	// Meta holds Lstat results for selected roots outside the panel's listing.
	Meta map[string]localfs.Entry
	// Vanished lists selected roots outside the listing that no longer exist on disk.
	Vanished []string
	Gen      uint64
}

// findDialogSelectionScanNeedPayload is the find-dialog equivalent of selectionScanNeedPayload.
type findDialogSelectionScanNeedPayload struct {
	Need []string
	Gen  uint64
}

// App owns lifecycle, state, and input dispatch.
type App struct {
	// runExternalEditor and getenv default to the package-level externalEditorRunner and os.Getenv;
	// tests set them per App so parallel tests never share a swapped global.
	runExternalEditor   func(ctx context.Context, path string, elevate bool) error
	getenv              func(string) string
	screen              tcell.Screen
	mouse               mouseState // see mouse.go
	config              config.Config
	styles              theme.Theme
	themes              map[string]theme.Theme
	paths               config.Paths
	keys                *keymap.Bundle // global keymap plus per-view/per-dialog overlays
	devMode             bool
	subshell            *subshell.Subshell     // persistent MC-style shell; nil until first Ctrl+O (lazy start)
	terminalFeed        *subshell.PanelFeed    // emulator feed shadowing the subshell for its whole life (started by ensureSubshell)
	lastTabRows         [2]bool                // ui.Model.TabRows at the last reconcile; a change re-clamps panel scroll
	lastTerminalRows    int                    // terminalLayoutRows at the last reconcile; a change re-clamps panel scroll
	lastProgramStatus   jobsctrl.ProgramStatus // program status last written; zero forces a re-send
	programStatusWrap   bool                   // lastProgramStatus went out in tmux passthrough
	terminalWakePending atomic.Bool            // coalesces terminalWakePayload posts from the PTY reader
	model               ui.Model
	// pruneVanishedRunning is set while an existence pass of pruneVanished is in flight.
	pruneVanishedRunning atomic.Bool
	// themeAtDialogOpen is the active theme when the theme dialog was opened; Esc restores it after preview.
	themeAtDialogOpen theme.Theme
	// themePreviewDebounce delays the theme dialog's live preview until list motion settles.
	themePreviewDebounce sched.Debouncer
	// themeWatch polls the highlighted theme's file while the theme dialog is open with auto
	// reload on; themeWatchStat replaces the file stat in tests.
	themeWatch     *themeWatch
	themeWatchStat func(path string) (themeFileSig, bool)
	// compareSelectionOpen opens Compare once the compare selection dialog is answered Drop or Stash.
	compareSelectionOpen func()
	// jobState manages background job queue and worker lifecycle.
	jobState      *jobs.State
	jobsCtrl      *jobsctrl.Handler
	findCtrl      *findctrl.Handler
	jumpCtrl      *jumpctrl.Handler
	metaCtrl      *metactrl.Handler
	fileindexCtrl *fileindexctrl.Handler
	// fileIndex is the shared fileindex database handle behind fileindex://, the tags column
	// and the scan/prune tasks (internal/fileindex).
	fileIndex *fileindex.Index
	// listingFetches counts raceAsyncListingFetch goroutines still running, so tests can wait for
	// them: fileindex:// resolves the registered index at fetch time, and a late fetch would
	// otherwise open the next test's index.
	listingFetches sync.WaitGroup
	commandsCtrl   *commandsctrl.Handler
	compareCtrl    *comparectrl.Handler
	dedupCtrl      *dedupctrl.Handler
	uniqueCtrl     *uniquefilesctrl.Handler
	copiesCtrl     *copiesviewctrl.Handler
	previewCtrl    *previewctrl.Handler
	dialogCtrl     *dialogctrl.Handler
	pinCtrl        *pinctrl.Handler
	jobStopCh      chan struct{}
	jobStopOnce    bool
	disk           diskUsageState
	gitignoreCache *gitignore.Cache
	gitStatusCache *gitstatus.Cache
	// findDialogSelectionScanFP is the last enqueued directory set fingerprint for find-dialog selection-size scans.
	findDialogSelectionScanFP string
	// findDialogSelectionScanGen skips reconcile work when marked-selection derived input is unchanged.
	findDialogSelectionScanGen uint64
	// findDialogSelectionScanDebounce is the find-dialog equivalent of selectionSizeScanDebounce.
	findDialogSelectionScanDebounce sched.Debouncer
	// groupSelectPreviewKey is the last set of group-select dialog options updateGroupSelectPreview
	// started an async find-context count for; unchanged options are a no-op so retyping the same
	// text (e.g. moving the cursor) doesn't re-arm the debounce.
	groupSelectPreviewKey groupSelectPreviewKey
	// historyMissingGen guards applyHistoryDialogMissing against a stale background missing-path
	// scan (StartPathsMissingScan) landing after the History dialog closed or its path list was
	// rebuilt (toggleHistoryDialogBothPanels); bumped by openHistoryDialog, closeHistoryDialog,
	// and startHistoryMissingScan.
	historyMissingGen uint64
	// historyOpenGen ties openHistoryDialog's zoxide/missing payload and its historyOpenWait
	// timer to that open; bumped by openHistoryDialog and closeHistoryDialog.
	historyOpenGen uint64
	// messageExpiryGen increments whenever the transient message or its schedule changes;
	// scheduled expirations carry the generation and are ignored if stale.
	messageExpiryGen   atomic.Uint64
	spinnerRedrawTimer sched.Debouncer
	// lightbarHead is the menu-bar progress light bar's frame counter (ui.MenuBarJobsStrip.LightbarHead).
	lightbarHead int
	// menuBarSpeed is the speed-pill text last taken from a jobs progress wake; light-bar frames
	// repaint the strip far more often than the throughput sample changes, so they reuse it.
	menuBarSpeed      string
	menuBarSpeedStale bool
	// devDeleteBarDemoStart is the wall time when Dev → Delete bar demo began; zero when inactive.
	devDeleteBarDemoStart time.Time
	// devMoveBarDemoStart is the wall time when Dev → Move bar demo began; zero when inactive.
	devMoveBarDemoStart time.Time
	// syncFollowNav, while held, suppresses syncFollowFromActive in reconcileAfterEvent
	// until the debounce flush runs or the hold is cleared.
	syncFollowNav sched.Hold
	// debounceCalibrateRelease infers key release between calibration trials.
	debounceCalibrateRelease sched.Debouncer
	// keyTestExplainExit repaints the Test keyboard dialog when the window for a second Esc or q ends.
	keyTestExplainExit sched.Debouncer
	// navParentBackspaceGuarded, when true, suppresses nav.parent triggered by backspace.
	// Armed when backspace erases the last filter character; cleared when the key is released
	// (debounce timer fires). Prevents accidental directory navigation after erasing filter text.
	navParentBackspaceGuarded  atomic.Bool
	navParentBackspaceDebounce sched.Debouncer
	// cursorNameHintNav, while held, keeps the previous bottom-border full-name overlay during file-list nav debounce.
	cursorNameHintNav sched.Hold

	// zoomActivePanelOverride is nil → layout uses cfg.UI.ZoomActivePanel; when non-nil it forces
	// zoom on/off for this session only (Alt+z / panel.toggle-zoom-active-panel). Cleared on
	// Configuration OK so saved TOML is the sole persisted source of truth. Layout still suppresses
	// zoom while quick view / file preview is active and when the active panel's file-name column at an even
	// split is ≥ cfg.UI.Zoom.MaxNameWidth (when > 0) or holds every visible name.
	zoomActivePanelOverride *bool
	// carouselAutohideOverride is set by the hide-inactive-panel toggle to keep the twin panel
	// visible despite carousel autohide; cleared once carousel is off on both panels.
	carouselAutohideOverride bool
	// paneSplitOrientationOverride is nil → layout uses cfg.UI.PaneSplitOrientation; when non-nil it
	// forces stacked or side-by-side for this session only (panel.toggle-split-orientation). Cleared on Configuration OK.
	paneSplitOrientationOverride *ui.SplitOrientation

	// commandsMu is the shared async-model-mutation lock for model fields written from
	// background goroutines (CommandsList via commandsCtrl, FilePreview/QuickView/etc. from the
	// preview subsystem). render() copies the whole a.model under this same lock, so every
	// goroutine that mutates a model field must use this mutex rather than a private one — a
	// split lock would let that whole-struct copy race with a concurrent mutation.
	commandsMu sync.RWMutex
	// commandsCtx/commandsCancel is the app-lifetime cancellation context for background
	// command and preview subprocesses; commandsCancel runs once at quit (see quit.go).
	commandsCtx    context.Context
	commandsCancel context.CancelFunc

	workPools *workpool.Registry

	// treeChildResults coalesces async tree-child-load completions so a wide directory (thousands
	// of concurrent fetches) posts at most one pending tcell interrupt at a time instead of one per
	// fetch. See treeChildResultQueue in tree_load.go.
	treeChildResults treeChildResultQueue
	// treeListQ caps concurrent tree directory listings across both panels and orders them by priority.
	treeListQ treeListQueue
	// asyncWakes coalesces listing, git-status, and carousel snapshot completions so a burst
	// of goroutines posts at most one tcell interrupt per queue. See asyncWakeQueues.
	asyncWakes asyncWakeQueues

	// folderColors is the in-memory Nemo-compatible folder-colour snapshot (internal/foldercolor).
	folderColors *foldercolor.Store
	// overlays are the dialog overlay areas on screen (by ui.OverlayKind), recorded by every
	// full render and partial repaint (paintOverlay); a partial repaint whose area differs gives
	// way to a full render.
	overlays ui.RenderedOverlays
	// lastFullRenderToast is the Model.Message last committed by a full render. Partial
	// painters consult it so a shorter replacement cannot leave fragments of the previous banner.
	lastFullRenderToast string
	// lastFullRenderTargets is the destinationTargets last committed by a full render.
	lastFullRenderTargets [3]bool

	// dirWatcher is nil when [panels].watch_directories is off (panel_dir_watch.go).
	dirWatcher *dirwatch.Watcher

	// statusCmds are the shown status commands (status.toml); statusCmdGen tags their results
	// so a restart drops output from the previous set; statusCmdStopCh stops their tickers.
	statusCmds      []*statusCmdRunner
	statusCmdGen    int
	statusCmdStopCh chan struct{}

	// throughputChartStopCh stops the sampling ticker; throughputChartColumnMS is the live column
	// duration, which +/- in the jobs Details panel changes without touching config.
	throughputChartStopCh   chan struct{}
	throughputChartColumnMS int

	sftp           sftpState
	archivePw      archivePasswordState
	image          imageOverlay
	placeholderImg placeholderImage
	ueberzug       ueberzugDaemon

	// panels is the registry of live file-list panels (panel_registry.go).
	panels panelRegistry
	// dedupBrowseOn / dedupFollow track the dedup Dirs-view browse panel (dedup_browse.go);
	// copiesFollow the Other copies view's panel (copies_view.go).
	dedupBrowseOn bool
	dedupFollow   panelFollow
	copiesFollow  panelFollow

	// lastScreenContentHash is the FNV hash of the logical buffer after the last full-render Show
	// when ScreenRenderHashCache is enabled (see emitScreenAfterFullRender); zero after a partial
	// paint, which forces the next full render to Show.
	lastScreenContentHash uint64
	// runLoopActive is set by Run; nav paint coalescing (shouldDeferNavPaint) only applies inside it.
	runLoopActive bool
	// navPaintDeferred marks a cursor-only nav move or hover change applied without a paint because
	// more events were queued; navPaintDeferredPanel is the file list to repaint (noRowPanel: a full
	// render), lastNavPaintAt the end of the last paint. See deferNavPaint / flushDeferredNavPaint.
	navPaintDeferred      bool
	navPaintDeferredPanel int
	// hoversFresh: handleMouse just refreshed the pointer hovers, so the next render skips that.
	hoversFresh    bool
	lastNavPaintAt time.Time
	// pendingCursor is the hardware-cursor state set by syncTerminalPanelCursor for the
	// current frame; lastFlushedCursor is what the last Show flushed. Cursor-only moves
	// (arrow keys in the terminal panel) change no cells, so the hash cache must also
	// compare these to know a flush is needed.
	pendingCursor     hwCursorState
	lastFlushedCursor hwCursorState
	// chooserFile is non-empty in Helix/editor file-picker mode (--chooser-file).
	chooserFile string
	// launchedFileViewer is true when the app was started with a single CLI file
	// argument (pc <file>), opening straight into the fullscreen preview with no
	// twin-panel browser to fall back to.
	launchedFileViewer bool

	// leaderMenuOnActivate runs the selected menu entry after the leader menu closes.
	// Returns true when the app should exit (e.g. quit).
	leaderMenuOnActivate func(int) bool

	// leaderMenuActions holds action IDs parallel to Items when the built-in leader menu is open.
	leaderMenuActions []string

	// userMenuVisible/userMenuPath hold the resolved menu.toml entries while the user leader menu is open.
	userMenuVisible []usermenu.MenuEntry
	userMenuPath    string

	// userMenuWarnings holds non-fatal menu.toml problems (e.g. a duplicate key= at one
	// level) from the last load, toasted every time a user-menu level is shown.
	userMenuWarnings []string

	// userMenuStack holds ancestor levels while a submenu is open, for usermenu.back navigation.
	// closeLeaderMenu clears it; activateLeaderMenu keeps it (resetLeaderMenu) for the push.
	userMenuStack [][]usermenu.MenuEntry
}

// LaunchConfig controls process-level startup (CLI flags).
type LaunchConfig struct {
	DevMode           bool
	ChooserFile       string
	ChooserSelect     string
	ChooserNoCarousel bool
	// StartPaths are optional existing local paths (at most two). See applyStartPaths.
	StartPaths []string
	// QuickPreview enables Quick View at startup (pc -qp, requires StartPaths).
	QuickPreview bool
	// Carousel starts the primary panel directly in carousel view (pc --carousel).
	Carousel bool
	// CwdFile receives the active panel's directory on quit (pc --cwd-file). See writeCwdFile.
	CwdFile string
}

// Options controls app construction while keeping startup behavior testable.
type Options struct {
	CWD          func() (string, error)
	Config       config.Config
	Theme        theme.Theme
	ThemeChoices []theme.NamedTheme
	Paths        config.Paths
	Keymap       *keymap.Map    // optional global-only override for tests (ignored when Bundle set)
	KeymapBundle *keymap.Bundle // optional full bundle override for tests
	// DevMode appends the Dev pulldown menu with test helpers (pc -dev).
	DevMode bool
	// ChooserFile enables file-picker mode; Enter on a file writes the path here and quits.
	ChooserFile string
	// ChooserSelect is an optional file or directory to open and highlight at chooser startup.
	ChooserSelect string
	// ChooserNoCarousel disables the default carousel view on the left panel at startup.
	ChooserNoCarousel bool
	// StartPaths are optional existing local paths (at most two). See applyStartPaths.
	StartPaths []string
	// QuickPreview enables Quick View at startup (pc -qp, requires StartPaths).
	QuickPreview bool
	// Carousel starts the primary panel directly in carousel view (pc --carousel).
	Carousel bool
}

// Run initializes and starts the terminal application.
func Run(cfg LaunchConfig) (err error) {
	// Runs last (registered first: LIFO defer order runs screen.Fini/closeSubshell below
	// before this), so the terminal is already restored by the time a crash is reported.
	defer func() {
		if r := recover(); r != nil {
			err = reportCrash(r, debug.Stack())
		}
	}()

	paths, err := config.DefaultPaths()
	if err != nil {
		return err
	}
	paths = paths.WithResolvedLocations()

	startup, useBuiltIn, err := resolveStartupConfig(paths)
	if err != nil {
		return err
	}

	// Fired before the screen even exists: NewWithOptions/App.Run must never block on a `tmux
	// display-message` subprocess for the first image preview, so the caches these calls warm
	// (ResolveImageProtocol / TmuxSupportsKittyUnicodePlaceholders / TmuxSupportsNativeSixel)
	// get a head start here rather than on the render path. Deliberately not in NewWithOptions:
	// that constructor is also used directly by internal/app's unit tests (without ever calling
	// Run), and warming there would leak a real `tmux` subprocess result into the process-wide
	// sync.OnceValue cache tests rely on being unpopulated.
	preview.WarmTmuxCaches(os.Getenv)

	screen, err := newTerminalScreen()
	if err != nil {
		return fmt.Errorf("create screen: %w", err)
	}
	if err := screen.Init(); err != nil {
		return fmt.Errorf("initialize screen: %w", err)
	}
	defer screen.Fini()

	app, err := NewWithOptions(vsStripScreen{newFrameScreen(newLosslessScreen(screen))}, Options{
		CWD:               os.Getwd,
		Config:            startup.Config,
		Theme:             startup.Theme,
		ThemeChoices:      startup.ThemeChoices,
		KeymapBundle:      startup.Keymap,
		Paths:             paths,
		DevMode:           cfg.DevMode,
		ChooserFile:       cfg.ChooserFile,
		ChooserSelect:     cfg.ChooserSelect,
		ChooserNoCarousel: cfg.ChooserNoCarousel,
		StartPaths:        cfg.StartPaths,
		QuickPreview:      cfg.QuickPreview,
		Carousel:          cfg.Carousel,
	})
	if err != nil {
		return err
	}
	// Runs before screen.Fini, on quit and on a UI-goroutine panic.
	defer app.clearProgramStatus()
	app.applyMouseConfig()
	app.applyDiskUsageConfig()
	if useBuiltIn {
		app.setTransientMessage("Started with built-in defaults (configuration failed to load).", ui.MessageUrgencyWarn)
	}
	if warns := chromastyles.LoadWarnings(); len(warns) > 0 {
		app.setTransientMessage(fmt.Sprintf("Preview styles: %v", errors.Join(warns...)), ui.MessageUrgencyWarn)
	}
	// Registered after screen.Fini's defer so the shell child dies before tcell releases the TTY.
	defer app.closeSubshell()
	defer app.ueberzug.close()
	if err := app.Run(); err != nil {
		return err
	}
	if cfg.CwdFile != "" {
		return app.writeCwdFile(cfg.CwdFile)
	}
	return nil
}

// New creates an App. The cwd function keeps startup state easy to test.
func New(screen tcell.Screen, cwd func() (string, error)) (*App, error) {
	return NewWithOptions(screen, Options{CWD: cwd, Config: config.Default()})
}

// NewWithOptions creates an App with explicit startup options.
func NewWithOptions(screen tcell.Screen, opts Options) (*App, error) {
	cwd := opts.CWD
	if cwd == nil {
		cwd = os.Getwd
	}
	cfg := opts.Config
	if err := cfg.Validate(); err != nil {
		return nil, fmt.Errorf("validate app config: %w", err)
	}
	keys, err := resolveKeymapBundle(opts)
	if err != nil {
		return nil, err
	}
	styles, availableThemes, themeChoices, err := resolveThemes(opts)
	if err != nil {
		return nil, err
	}
	path, err := cwd()
	if err != nil {
		return nil, fmt.Errorf("get working directory: %w", err)
	}
	sortMode, _ := panel.ParseSortMode(cfg.Panels.DefaultSort)
	savedProfiles, profilesErr := columnprofile.Load(columnprofile.ResolveFile(cfg.Columns.File, opts.Paths.WithResolvedLocations().ConfigDir))
	startupProfile, startupProfileFound := columnprofile.Find(savedProfiles, cfg.Panels.DefaultColumnProfile)
	if !startupProfileFound {
		startupProfile, _ = columnprofile.Find(nil, config.DefaultColumnProfile)
	}
	startupColumns, _ := startupProfile.Set()
	listOptions := localfs.ListOptions{
		ShowHidden: cfg.Panels.ShowHidden,
		DirIcon:    cfg.Panels.DolphinFolderColors,
	}
	var giCache *gitignore.Cache
	if cfg.Panels.RespectGitignore {
		giCache = gitignore.NewCache()
	}
	duEngine := diskusage.NewWithAdaptiveIO(cfg.AdaptiveIO)

	ui.SetListScroll(scrollModeFromConfig(cfg.UI.Scroll.Mode), cfg.UI.Scroll.EdgeMargin)
	panelOpts := browserPanelOptions{
		list:       listOptions,
		gitignore:  giCache,
		cfg:        cfg,
		sortMode:   sortMode,
		columns:    startupColumns,
		profile:    startupProfile.Name,
		scrollMode: scrollModeFromConfig(cfg.UI.Scroll.Mode),
		diskEngine: duEngine,
	}
	left, err := newBrowserPanel(path, panelOpts)
	if err != nil {
		return nil, err
	}
	right, err := newBrowserPanel(path, panelOpts)
	if err != nil {
		return nil, err
	}
	jobState := jobs.NewState()
	// The index handle exists before the job state so jobs following the index (fschange sink)
	// get it; nothing is opened until it is used.
	fileIndex := fileindex.New(cfg.FileIndex)
	// app does not exist yet; the archive password prompt and the meta sink are bound once it does.
	var app *App
	metaSink := &metaFSSink{}
	fsSink := fschange.Multi(duEngine, metaSink)
	jobState.SetTransferFunc(jobbridge.TransferFunc(cfg.Operations, cfg.Jobs, cfg.Compare, jobState.Wait,
		func(ctx context.Context, archivePath string, retry bool) (string, bool) {
			return app.promptArchivePassword(ctx, archivePath, retry)
		},
		fsSink, fileIndex))
	jobState.SetElevate(cfg.Operations.Elevate)
	jobState.SetThroughputChart(
		time.Duration(cfg.Jobs.ThroughputChartColumnMS)*time.Millisecond,
		time.Duration(cfg.Jobs.ThroughputChartWindowSec)*time.Second,
		cfg.Jobs.ThroughputChartEnabled,
	)
	if cacheRoot, err := os.UserCacheDir(); err == nil {
		opSession := oplog.NewSession(cacheRoot)
		jobState.SetOperationLog(cfg.Jobs.OperationsMemoryRows, opSession)
		go opSession.SweepStale()
	} else {
		jobState.SetOperationLog(cfg.Jobs.OperationsMemoryRows, nil)
	}
	folderColors := foldercolor.New()
	homeDir, _ := os.UserHomeDir()
	if homeDir != "" {
		homeDir = pathloc.Clean(homeDir)
	}
	var duIgnorer diskusage.ShouldIgnoreFolder
	if homeDir != "" {
		if ig, err := diskusage.LoadGoduIgnoreBasenames(filepath.Join(homeDir, ".goduignore")); err == nil && ig != nil { //nolint:forbidigo // the goduignore file in the home directory
			duIgnorer = ig
		}
	}
	if duIgnorer == nil {
		duIgnorer = func(string) bool { return false }
	}
	resolvedPaths := opts.Paths.WithResolvedLocations()
	poolDefs, err := pools.LoadGlobal(cfg, homeDir, resolvedPaths.ConfigDir)
	if err != nil {
		return nil, err
	}
	cmdCtx, cmdCancel := context.WithCancel(context.Background())
	app = &App{
		runExternalEditor: externalEditorRunner,
		getenv:            os.Getenv,
		sftp:              sftpState{touchConn: sftpTouchConn},
		screen:            screen,
		config:            cfg,
		themes:            availableThemes,
		paths:             resolvedPaths,
		keys:              keys,
		devMode:           opts.DevMode,
		commandsCtx:       cmdCtx,
		commandsCancel:    cmdCancel,
		workPools:         workpool.NewRegistry(poolDefs),
		model: ui.Model{
			Primary:                    left,
			Secondary:                  right,
			ActivePanel:                ui.PrimaryPanel,
			JobsThroughputChartEnabled: cfg.Jobs.ThroughputChartEnabled,
			JobsOpsBottom:              cfg.Jobs.OperationsLayout == config.JobsOperationsLayoutBottom,
			JobsOpsNewestLast:          cfg.Jobs.OperationsOrder == config.JobsOperationsOrderNewestLast,
			UserHomeDir:                homeDir,
			FolderColor:                folderColors.Lookup,
			DiskUsage:                  duEngine,
			DiskUsageShown:             false,
			ViewMode:                   ui.ViewBrowser,
			MenuDefinitions:            menu.BrowserDefinitions(keys.Global, opts.DevMode),
			ThemeDialog: dialog.ThemeDialogState{
				CurrentName: styles.Name,
				Choices:     uiThemeChoices(themeChoices),
			},
			Menu: menu.State{
				ActiveMenu: menu.DefaultIndex(),
			},
			FooterKeys: menu.FunctionKeys,
		},
		jobState:     jobState,
		jobStopCh:    make(chan struct{}),
		folderColors: folderColors,

		disk: diskUsageState{
			engine: duEngine,
			ignore: duIgnorer,
		},
		gitignoreCache: giCache,
		gitStatusCache: gitstatus.NewCache(),
	}
	// Registry IDs follow allocation order: 0 = ui.PrimaryPanel, 1 = ui.SecondaryPanel.
	app.openPanel(&app.model.Primary)
	app.openPanel(&app.model.Secondary)
	app.syncTabBar(ui.PrimaryPanel)
	app.syncTabBar(ui.SecondaryPanel)
	app.setStyles(&styles) // the one path that applies a theme: startup and every switch
	applyConfigToModel(&app.model, cfg)
	app.syncCarouselQuickViewOrdering()
	// Live config: the settings dialog replaces app.config in place, so read it on every call.
	app.model.Primary.FilterOptions = app.quickFilterOptions
	app.model.Secondary.FilterOptions = app.quickFilterOptions
	// OnDirectoryChange hooks are intentionally left unset: derived UI invariants
	// (panel sync, disk-usage idle-sort arming) are reconciled centrally in
	// App.reconcileAfterEvent(), which runs at the end of every Run-loop iteration.
	jobState.SetScanConfig(jobs.ScanConfig{
		YieldInterval:       time.Duration(cfg.Jobs.ScanYieldIntervalMS) * time.Millisecond,
		YieldWork:           time.Duration(cfg.Jobs.ScanYieldWorkMS) * time.Millisecond,
		ProgressMinInterval: time.Duration(cfg.Jobs.ScanProgressMinIntervalMS) * time.Millisecond,
	})
	jobState.SetScanFunc(jobbridge.ScanFunc(cfg.Jobs))
	jobState.SetCountFunc(jobbridge.CountFunc(cfg.Jobs))
	jobState.SetSourceSizeSink(duEngine.SetSize)
	metaSink.app = app
	jobState.StartWorker(app.jobStopCh)
	suppressHeavyPathProbes := func(loc pathloc.Path) bool {
		if !loc.IsLocal() {
			return true
		}
		host, err := loc.FilePath()
		if err != nil {
			return false
		}
		return app.pathVolumeContendsWithActiveJob(host)
	}
	app.model.Primary.SuppressHeavyPathProbes = suppressHeavyPathProbes
	app.model.Secondary.SuppressHeavyPathProbes = suppressHeavyPathProbes
	app.wireFileListViewportRows()
	app.wireMetaValueLookup()
	app.jobsCtrl = jobsctrl.New(jobsctrl.Deps{
		Host:     jobsHost{appShellHost: appShellHost{app: app}},
		Screen:   screen,
		Model:    &app.model,
		State:    jobState,
		Config:   cfg,
		Keys:     keys.Global,
		KeysJobs: keys.Jobs,

		KeysDialogInput: keys.DialogInput,
	})
	jobState.SetEmitHook(app.jobsCtrl.OnJobEmitted)
	app.findCtrl = findctrl.New(findctrl.Deps{
		Host:           findHost{appShellHost: appShellHost{app: app}},
		Screen:         screen,
		Model:          &app.model,
		Config:         cfg,
		Keys:           keys.Global,
		KeysFindDialog: keys.FindDialog,
	})
	app.fileIndex = fileIndex
	if err := fileindex.Register(app.fileIndex); err != nil {
		app.stopWorker()
		return nil, fmt.Errorf("register fileindex backend: %w", err)
	}
	// fileindex:// directory sizes come from the index, not a disk walk.
	app.disk.engine.SetSubtreeSizer(func(p string) bool {
		_, _, ok := pathloc.CutIndexPrefix(p)
		return ok
	}, app.fileIndex.SubtreeSize)
	app.metaCtrl = metactrl.New(metactrl.Deps{
		Host:      metaHost{appShellHost: appShellHost{app: app}},
		Screen:    screen,
		Model:     &app.model,
		Config:    cfg,
		ConfigDir: resolvedPaths.ConfigDir,
		Providers: app.fileIndex.Providers(),

		KeysColumnsDialog: keys.ColumnsDialog,
		KeysDialogInput:   keys.DialogInput,
		Profiles:          savedProfiles,
	})
	app.commandsCtrl = commandsctrl.New(commandsctrl.Deps{
		Host:                    commandsHost{appShellHost: appShellHost{app: app}},
		Screen:                  screen,
		Model:                   &app.model,
		Keys:                    keys.Global,
		KeysCommands:            keys.Commands,
		KeysCommandOutputDialog: keys.CommandOutputDialog,
		Mu:                      &app.commandsMu,
		Ctx:                     app.commandsCtx,
		WorkPools:               app.workPools,
		ChildEnv:                cmdrun.ColorEnv(cfg.Commands.ForceColor),
	})
	app.compareCtrl = comparectrl.New(comparectrl.Deps{
		Host:        compareHost{appShellHost: appShellHost{app: app}},
		Screen:      screen,
		Model:       &app.model,
		Config:      cfg,
		Keys:        keys.Global,
		KeysCompare: keys.Compare,
		DiskIgnore:  duIgnorer,
		Jobs:        app.jobsCtrl,
	})
	app.dedupCtrl = dedupctrl.New(dedupctrl.Deps{
		Host:       dedupHost{appShellHost: appShellHost{app: app}},
		Screen:     screen,
		Model:      &app.model,
		Config:     cfg,
		Gitignore:  giCache,
		DiskIgnore: duIgnorer,
		FileIndex:  app.fileIndex,
	})
	app.uniqueCtrl = uniquefilesctrl.New(uniquefilesctrl.Deps{
		Host:   uniqueHost{appShellHost: appShellHost{app: app}},
		Screen: screen,
		Model:  &app.model,
		Index:  app.fileIndex,
	})
	app.copiesCtrl = copiesviewctrl.New(copiesviewctrl.Deps{
		Host:  copiesHost{appShellHost: appShellHost{app: app}},
		Model: &app.model,
	})
	app.previewCtrl = previewctrl.New(previewctrl.Deps{
		Host:                  previewHost{appShellHost: appShellHost{app: app}},
		Screen:                screen,
		Model:                 &app.model,
		KeysDialogInput:       keys.DialogInput,
		KeysFilePreviewSearch: keys.FilePreviewSearch,
		Mu:                    &app.commandsMu,
		Ctx:                   app.commandsCtx,
	})
	app.model.Primary.PreviewDirRule = app.previewCtrl.CarouselDirRule
	app.model.Secondary.PreviewDirRule = app.previewCtrl.CarouselDirRule
	app.dialogCtrl = dialogctrl.New(dialogctrl.Deps{
		Host:                 dialogHost{appShellHost: appShellHost{app: app}},
		Screen:               screen,
		Model:                &app.model,
		KeysRenameDialog:     keys.RenameDialog,
		KeysMkdirDialog:      keys.MkdirDialog,
		KeysDialogInput:      keys.DialogInput,
		KeysGlobal:           keys.Global,
		KeysTransferDialog:   keys.TransferDialog,
		KeysFlattenDialog:    keys.FlattenDialog,
		KeysBookmarkDialog:   keys.BookmarkDialog,
		KeysFindDialog:       keys.FindDialog,
		KeysMassRenameDialog: keys.MassRenameDialog,
		KeysRunForEachDialog: keys.RunForEachDialog,
		KeysPatternDialog:    keys.PatternDialog,
		ConfigDir:            resolvedPaths.ConfigDir,
		Jobs:                 app.jobsCtrl,
		Commands:             app.commandsCtrl,
		Preview:              app.previewCtrl,
		Dedup:                app.dedupCtrl,
		Unique:               app.uniqueCtrl,
		Copies:               app.copiesCtrl,
		DiskUsage:            app.disk.engine,
		DiskUsageIgnore:      duIgnorer,
		FSSink:               fsSink,
		FileIndex:            app.fileIndex,
		Getenv:               func(k string) string { return app.getenv(k) },
	})
	app.jumpCtrl = jumpctrl.New(jumpctrl.Deps{
		Host:            jumpHost{appShellHost: appShellHost{app: app}},
		Screen:          screen,
		Model:           &app.model,
		Config:          cfg,
		Index:           app.fileIndex,
		Keys:            keys.Global,
		KeysJumpDialog:  keys.JumpDialog,
		KeysDialogInput: keys.DialogInput,
	})
	app.fileindexCtrl = fileindexctrl.New(fileindexctrl.Deps{
		Host:   fileindexHost{appShellHost: appShellHost{app: app}},
		Screen: screen,
		Model:  &app.model,
		Index:  app.fileIndex,
		Config: cfg,

		Keys:            keys.Global,
		KeysFindDialog:  keys.FindDialog,
		KeysDialogInput: keys.DialogInput,
	})
	app.pinCtrl = pinctrl.New(pinctrl.Deps{
		Host:            pinHost{appShellHost: appShellHost{app: app}},
		Screen:          screen,
		Model:           &app.model,
		Keys:            keys.Global,
		KeysPinDialog:   keys.PinDialog,
		KeysDialogInput: keys.DialogInput,
		Compare:         app.compareCtrl,
		Dedup:           app.dedupCtrl,
		Preview:         app.previewCtrl,
	})
	if err := app.configureSFTP(); err != nil {
		app.stopWorker()
		return nil, fmt.Errorf("configure sftp: %w", err)
	}
	app.wireAsyncPanelLoaders()
	app.wireTreeChildLoaders()
	app.wireGitStatusLoaders()
	app.wireIndexOverlay()
	app.model.Primary.RescheduleGitStatusIfNeeded()
	app.model.Secondary.RescheduleGitStatusIfNeeded()
	app.jobsCtrl.SyncJobPathMarks()
	if secs := cfg.Jobs.FreeSpacePollIntervalSecs; secs > 0 {
		go app.runVolumeSpaceTicker(time.Duration(secs)*time.Second, app.jobStopCh)
	}
	if cfg.Panels.WatchDirectories {
		app.dirWatcher = dirwatch.New(app.queueDirWatchWake)
	}
	if ms := cfg.Panels.RefreshIntervalMS; ms > 0 {
		go app.runPanelRefreshTicker(time.Duration(ms)*time.Millisecond, app.jobStopCh)
	}
	app.restartStatusCommands()
	app.throughputChartColumnMS = cfg.Jobs.ThroughputChartColumnMS
	app.restartThroughputChartTicker(app.throughputChartColumnMS)
	if opts.ChooserFile != "" {
		app.chooserFile = opts.ChooserFile
	}
	if opts.ChooserSelect != "" {
		if err := app.applyChooserSelect(opts.ChooserSelect); err != nil {
			app.stopWorker()
			return nil, fmt.Errorf("select: %w", err)
		}
	}
	if len(opts.StartPaths) > 0 {
		if err := app.applyStartPaths(opts.StartPaths); err != nil {
			app.stopWorker()
			return nil, err
		}
		if opts.QuickPreview && !app.model.QuickViewEnabled {
			app.model.QuickViewEnabled = true
			app.model.QuickViewPanel = app.model.ActivePanel
			app.previewCtrl.ApplyQuickViewPreviewImmediately()
		}
	}
	if opts.ChooserFile != "" {
		if !opts.ChooserNoCarousel {
			app.model.Primary.CarouselMode = true
			app.model.ActivePanel = ui.PrimaryPanel
		}
		app.model.QuickViewEnabled = true
		app.model.QuickViewPanel = app.model.ActivePanel
		app.previewCtrl.ApplyQuickViewPreviewImmediately()
	}
	if opts.Carousel {
		app.model.Primary.CarouselMode = true
		app.model.Primary.SetListLayout(panel.ListLayoutFlat, app.panelViewportRows(ui.PrimaryPanel))
	}
	if profilesErr != nil {
		app.setErrorMessage("Column profiles", profilesErr)
	}
	if !startupProfileFound {
		app.setTransientMessage(fmt.Sprintf("Unknown column profile %q, using %s", cfg.Panels.DefaultColumnProfile, startupProfile.Name), ui.MessageUrgencyWarn)
	}
	app.metaCtrl.ActivateStartupMeta(startupProfile.Meta)
	return app, nil
}

// loadKeymapBundle resolves the raw keymap.Bundle: an explicit bundle or global
// override for tests takes precedence, otherwise it loads from opts.Paths.
func loadKeymapBundle(opts Options) (*keymap.Bundle, error) {
	switch {
	case opts.KeymapBundle != nil:
		return opts.KeymapBundle, nil
	case opts.Keymap != nil:
		return &keymap.Bundle{Global: opts.Keymap}, nil
	default:
		bundle, err := keymap.LoadFromPaths(opts.Paths)
		if err != nil {
			return nil, fmt.Errorf("load keybindings: %w", err)
		}
		return bundle, nil
	}
}

// resolveKeymapBundle resolves the global keymap and every per-view overlay
// keymap, falling back to package defaults for any overlay the bundle didn't supply.
func resolveKeymapBundle(opts Options) (*keymap.Bundle, error) {
	bundle, err := loadKeymapBundle(opts)
	if err != nil {
		return nil, err
	}
	if bundle.Global == nil {
		return nil, fmt.Errorf("load keybindings: global keymap is nil")
	}
	// Work on a copy so callers passing an explicit Options.KeymapBundle don't
	// have their overlays mutated by the defaulting below.
	rk := *bundle
	for _, step := range []struct {
		km    **keymap.Map
		build func() map[string][]string
		label string
	}{
		{&rk.DialogInput, func() map[string][]string { return map[string][]string{} }, "empty dialog input"},
		{&rk.RenameDialog, keymap.DefaultRenameDialogOverlayKeys, "rename dialog overlay"},
		{&rk.MkdirDialog, keymap.DefaultMkdirDialogOverlayKeys, "mkdir dialog overlay"},
		{&rk.BookmarkDialog, keymap.DefaultBookmarkDialogOverlayKeys, "bookmark dialog overlay"},
		{&rk.FindDialog, keymap.DefaultFindDialogOverlayKeys, "find dialog overlay"},
		{&rk.HistoryDialog, keymap.DefaultHistoryDialogOverlayKeys, "history dialog overlay"},
		{&rk.ColumnsDialog, keymap.DefaultColumnsDialogOverlayKeys, "columns dialog overlay"},
		{&rk.PatternDialog, keymap.DefaultPatternDialogOverlayKeys, "filter dialog overlay"},
		{&rk.ConfigDialog, keymap.DefaultConfigDialogOverlayKeys, "config dialog overlay"},
		{&rk.ThemeDialog, keymap.DefaultThemeDialogOverlayKeys, "theme dialog overlay"},
		{&rk.HelpDialog, keymap.DefaultHelpDialogOverlayKeys, "help dialog overlay"},
		{&rk.UserMenu, keymap.DefaultUserMenuOverlayKeys, "user menu overlay"},
		{&rk.FilePreview, keymap.DefaultFilePreviewOverlayKeys, "preview overlay"},
		{&rk.FilePreviewSearch, keymap.DefaultFilePreviewSearchOverlayKeys, "preview search overlay"},
		{&rk.FlattenDialog, keymap.DefaultFlattenDialogOverlayKeys, "flatten dialog overlay"},
		{&rk.TransferDialog, keymap.DefaultTransferDialogOverlayKeys, "transfer dialog overlay"},
		{&rk.Compare, keymap.DefaultCompareOverlayKeys, "compare overlay"},
		{&rk.Dedup, keymap.DefaultDedupOverlayKeys, "dedup overlay"},
		{&rk.Unique, keymap.DefaultUniqueOverlayKeys, "unique files overlay"},
		{&rk.Copies, keymap.DefaultCopiesOverlayKeys, "other copies overlay"},
		{&rk.SelectedStrip, keymap.DefaultSelectedStripOverlayKeys, "selected strip overlay"},
		{&rk.Terminal, keymap.DefaultTerminalOverlayKeys, "terminal overlay"},
	} {
		if *step.km != nil {
			continue
		}
		m, err := keymap.Build(step.build())
		if err != nil {
			return nil, fmt.Errorf("build %s map: %w", step.label, err)
		}
		*step.km = m
	}
	return &rk, nil
}

// resolveThemes resolves the active theme (falling back to theme.Default when
// unset), the full set of selectable theme choices (loaded from disk when the
// caller didn't supply one), and registers the active theme as a choice if it
// isn't already one (e.g. a config-only custom theme).
func resolveThemes(opts Options) (styles theme.Theme, availableThemes map[string]theme.Theme, themeChoices []theme.NamedTheme, err error) {
	styles = opts.Theme
	if styles.Name == "" {
		styles = *theme.Default()
	}
	themeChoices = opts.ThemeChoices
	if len(themeChoices) == 0 {
		themeChoices, err = theme.ThemeChoices(opts.Paths.WithResolvedLocations().ThemesDir)
		if err != nil {
			return theme.Theme{}, nil, nil, fmt.Errorf("load theme choices: %w", err)
		}
	}
	availableThemes, themeChoices = themeRegistry(&styles, themeChoices)
	return styles, availableThemes, themeChoices, nil
}

// themeRegistry indexes themeChoices by name and registers the active theme as a choice when it
// is not one already (e.g. a config-only custom theme).
func themeRegistry(active *theme.Theme, choices []theme.NamedTheme) (map[string]theme.Theme, []theme.NamedTheme) {
	available := map[string]theme.Theme{}
	for _, choice := range choices {
		available[choice.Name] = choice.Theme
	}
	if _, ok := available[active.Name]; active.Name != "" && !ok {
		available[active.Name] = *active
		choices = append(choices, theme.NamedTheme{
			Name:  active.Name,
			Label: active.Name,
			Theme: *active,
		})
	}
	return available, choices
}

// browserPanelOptions bundles the config-derived settings applied identically
// to both the left and right panel at startup (see newBrowserPanel).
type browserPanelOptions struct {
	list       localfs.ListOptions
	gitignore  *gitignore.Cache
	cfg        config.Config
	sortMode   panel.SortMode
	columns    panel.ColumnSet
	profile    string
	scrollMode panel.ScrollMode
	diskEngine *diskusage.Engine
}

// newBrowserPanel constructs a panel.State at path with sort/list/scroll/filter
// options applied consistently; used for both the left and right startup panel. The directory
// itself is NOT read here — see loadStartupPanelListings.
func newBrowserPanel(path string, opts browserPanelOptions) (panel.State, error) {
	p, err := panel.NewDeferred(path, opts.list, opts.gitignore)
	if err != nil {
		return panel.State{}, err
	}
	p.Sort.Mode = opts.sortMode
	p.Sort.Reverse = opts.cfg.Panels.SortReverse
	p.Sort.DirectoriesFirst = opts.cfg.Panels.DirectoriesFirst
	p.Sort.DiskUsageIdleSizeSort = opts.cfg.DiskUsage.IdleSizeSort
	p.DiskUsageIdleSortActivated = opts.cfg.DiskUsage.IdleSizeSort
	p.Columns = opts.columns
	p.ColumnProfile = opts.profile
	p.DiskSorter = opts.diskEngine.Size
	p.DiskExcluded = opts.diskEngine.IsKnownExcluded
	p.ApplySort()
	p.ScrollMode = opts.scrollMode
	p.ScrollEdgeMargin = opts.cfg.UI.Scroll.EdgeMargin
	return p, nil
}

// loadStartupPanelListings kicks off both panels' first directory listing. Panels are built by
// panel.NewDeferred (path only, no I/O), so this is what actually fills them — and it runs from
// Run(), after the first frame is on screen and with something draining the event queue, so the
// listing goes through ScheduleAsyncLoad and lands via panelAsyncLoadPayload like any later
// navigation. Reading the directory in the constructor instead left the terminal blank until the
// first ReadDir returned, which on a slow network mount is minutes. A panel whose listing is
// already in flight (a chooser or start-path navigation scheduled during construction) is left
// alone. Failures surface as the usual "List failed" message when the result arrives.
func (a *App) loadStartupPanelListings() {
	for _, p := range []*panel.State{&a.model.Primary, &a.model.Secondary} {
		if p.ListingPending {
			continue
		}
		if err := p.Load(p.PathString()); err != nil {
			a.setErrorMessage("List failed", err)
		}
	}
}

// eventOutcome carries the loop-local render/poll flags produced by handleInterruptPayload
// back to Run's post-switch tail.
type eventOutcome struct {
	didRender              bool
	pollJobsAfter          bool
	applyJobRefreshesAfter bool
	pollDiskUsageAfter     bool
}

// handleInterruptPayload handles the EventInterrupt payload type-switch for Run.
func (a *App) handleInterruptPayload(data any) eventOutcome {
	if out, ok := a.handleEarlyInterruptPayload(data); ok {
		return out
	}
	out := eventOutcome{pollDiskUsageAfter: true}
	switch d := data.(type) {
	case jobsctrl.WakePayload:
		out.pollJobsAfter = true
		out.applyJobRefreshesAfter = true
		// Progress wakes are frequent; reconciling both panels here caused
		// extra sync/stat work and starved spinner ticks on slow mounts.
		out.pollDiskUsageAfter = false
	case terminalWakePayload:
		out.pollDiskUsageAfter = false
		a.handleTerminalWake()
		out.didRender = true
	case statusMessagePayload:
		out.pollDiskUsageAfter = !d.sweepFrame
		a.applyStatusMessagePayload(d)
		out.didRender = true
	case spinnerTickPayload:
		out.pollDiskUsageAfter = false
		out.didRender = a.handleSpinnerTick()
	case idleSortPayload:
		a.applyIdleSortPayload(d)
		a.render()
		out.didRender = true
	case dirLoadingIndicatorPayload:
		a.applyDirLoadingIndicator(d.PanelID, d.Epoch)
		a.render()
		out.didRender = true
	case diskUsageRedrawPayload:
		out.pollDiskUsageAfter = false
		a.resortPanelsDiskUsageSorted()
		a.dialogCtrl.RefreshDeleteDialogSummary()
		if a.model.FindDialog.Vis.Open() {
			a.model.FindDialog.InvalidateMarkedSelectionSizeLabel()
			a.renderFindDialogUpdate()
		} else if a.deleteDialogOpen() {
			a.renderDeleteDialogUpdate()
		} else if a.paintDiskUsageBrowserUpdate() {
			a.armSpinnerRedrawTimer()
		} else {
			a.render()
		}
		out.didRender = true
	case volumeSpaceRefreshPayload:
		out.pollDiskUsageAfter = false
		if a.applyVolumeSpaceRefresh(d) && a.model.ViewMode == ui.ViewJobs {
			a.render()
			out.didRender = true
		}
	case statusCommandResultPayload:
		out.pollDiskUsageAfter = false
		if a.applyStatusCommandResult(d) {
			a.render()
			out.didRender = true
		}
	case commandsctrl.WakePayload:
		a.commandsCtrl.ApplyWake(d)
		a.render()
		out.didRender = true
	case metactrl.WakePayload:
		a.metaCtrl.HandleWake(d)
	case metactrl.RenderFlushPayload:
		a.metaCtrl.HandleRenderFlush(d)
		a.render()
		out.didRender = true
	case metactrl.LoadPayload:
		a.metaCtrl.HandleLoad(d)
		a.render()
		out.didRender = true
	case metactrl.ExecFailedPayload:
		a.metaCtrl.HandleExecFailed(d)
		a.render()
		out.didRender = true
	case dialogctrl.PathPickerValidatePayload:
		a.dialogCtrl.ApplyPathPickerValidatePayload(d)
		a.render()
		out.didRender = true
	case dialogctrl.TransferDestValidatePayload:
		a.dialogCtrl.ApplyTransferDestValidatePayload(d)
		a.render()
		out.didRender = true
	case dialogctrl.DeleteDialogScanNeedPayload:
		a.dialogCtrl.ApplyDeleteDialogScanNeed(d)
		a.renderDeleteDialogUpdate()
		out.didRender = true
	case jobsctrl.JobBlockerNextPayload:
		if a.jobsCtrl.ApplyBlockerNextPayload(d) {
			a.render()
			out.didRender = true
		}
	case syncFollowNavFlushPayload:
		if a.applyPanelSyncFollowNavFlush() {
			a.render()
			out.didRender = true
		}
	case selectionScanNeedPayload:
		out.didRender = a.applySelectionScanNeed(d)
	case findDialogSelectionScanNeedPayload:
		a.applyFindDialogSelectionScanNeed(d)
	case cursorNameHintFlushPayload:
		a.render()
		out.didRender = true
	case debounceCalibrateReleasePayload:
		if a.applyDebounceCalibrateReleasePayload() {
			a.render()
			out.didRender = true
		}
	case findctrl.WakePayload:
		if a.findCtrl.PollUpdates(d) {
			a.renderFindDialogUpdate()
			out.didRender = true
		}
	case findctrl.RankWakePayload:
		if a.findCtrl.ApplyPendingRank() {
			a.renderFindDialogUpdate()
			out.didRender = true
		}
	case findctrl.ThrottleRankWakePayload:
		if a.findCtrl.HandleThrottleRankWake() {
			a.renderFindDialogUpdate()
			out.didRender = true
		}
	case findctrl.DebounceRankWakePayload:
		if a.findCtrl.HandleDebounceRankWake() {
			a.renderFindDialogUpdate()
			out.didRender = true
		}
	case findctrl.FindNavIdlePayload:
		if a.findCtrl.HandleFindNavIdle(d.Epoch) {
			a.renderFindDialogUpdate()
			out.didRender = true
		}
	case jumpctrl.WakePayload:
		if a.jumpCtrl.PollScan() {
			a.renderJumpDialogUpdate()
			out.didRender = true
		}
	case jumpctrl.RankDuePayload:
		if a.jumpCtrl.HandleRankDue(d) {
			a.renderJumpDialogUpdate()
			out.didRender = true
		}
	case jumpctrl.IndexResultPayload:
		if a.jumpCtrl.HandleIndexResult(d) {
			a.renderJumpDialogUpdate()
			out.didRender = true
		}
	case comparectrl.WakePayload:
		if a.pollCompareUpdates(d) {
			a.render()
			out.didRender = true
		}
	case dedupctrl.WakePayload:
		if a.pollDedupUpdates(d) {
			a.render()
			out.didRender = true
		}
	case throughputChartTickPayload:
		out.pollDiskUsageAfter = false
		if a.applyThroughputChartTick() {
			a.render()
			out.didRender = true
		}
	case sftpConnectPayload:
		a.applySFTPConnect(d)
		out.didRender = true
	case sftpHostKeyOpenPayload:
		a.openHostKeyDialog(d.prompt)
		a.render()
		out.didRender = true
	case sftpPasswordOpenPayload:
		a.openSFTPPasswordDialog(d.prompt)
		a.render()
		out.didRender = true
	case panelAsyncLoadPayload:
		if a.applyPanelAsyncLoad(d) {
			a.renderAfterAsyncApply(d.panelID)
			out.didRender = true
		}
	case carouselSnapshotPayload:
		out.didRender = a.applyCarouselSnapshotAndRender(d)
	case carouselPaintReleasePayload:
		out.didRender = a.applyCarouselPaintRelease(d)
	case treeChildResultsReadyPayload:
		if a.applyTreeChildResults() {
			a.render()
			out.didRender = true
		}
	case gitStatusPayload:
		if a.applyGitStatusLoad(d) {
			a.render()
			out.didRender = true
		}
	case panelRefreshTickPayload:
		a.handlePanelRefreshTick()
	case panelRefreshApplyPayload:
		if a.applyPanelListingRefresh(d) {
			a.render()
			out.didRender = true
		}
	}
	return out
}

// handleSpinnerTick advances the menu-bar spinner and the jobs light bar, painting each
// partially and Showing at most once. It reports whether it drew anything.
func (a *App) handleSpinnerTick() (rendered bool) {
	painted := false // at most one Show per tick
	if a.menuBarSpinnerBusy() {
		a.model.SpinPhase++
		w, h := a.screen.Size()
		painted = ui.DrawMenuBarSpinnerOnly(a.screen, a.layoutForTerminalSize(w, h), a.model, &a.styles)
		rendered = true
	}
	if a.config.Jobs.ProgressLightbar && a.model.MenuBarJobs.HasProgress &&
		a.model.SpinPhase%menuBarLightbarTicksPerFrame == 0 {
		a.lightbarHead++
		p, exited := a.drawMenuBarJobsStripOnly()
		if exited {
			a.lightbarHead = 0
			again, _ := a.drawMenuBarJobsStripOnly()
			p = p || again
		}
		painted = painted || p
		rendered = true
	}
	if painted {
		a.emitScreenAfterPartialPaint()
	}
	return rendered
}

// handleEarlyInterruptPayload dispatches the interrupt payload types handled ahead of
// handleInterruptPayload's own switch — one "if ok" per type there would each add to that
// switch's cyclomatic complexity, so they're tried here instead, in a function that starts
// fresh under golangci-lint's gocyclo threshold. ok is false when data matches none of them,
// so the caller falls through to its own switch.
func (a *App) handleEarlyInterruptPayload(data any) (eventOutcome, bool) {
	if out, ok := a.handlePreviewInterruptPayload(data); ok {
		return out, true
	}
	if _, ok := data.(jobsctrl.OpsWakePayload); ok {
		if a.model.ViewMode != ui.ViewJobs {
			return eventOutcome{}, true
		}
		a.render()
		return eventOutcome{didRender: true}, true
	}
	if out, ok := a.handleIndexOverlayPayload(data); ok {
		return out, true
	}
	if _, ok := data.(dlg.TooltipWakePayload); ok { // a pending dialog tooltip is due
		a.render()
		return eventOutcome{didRender: true}, true
	}
	if _, ok := data.(keyTestExplainExitPayload); ok {
		if a.applyKeyTestExplainExit() {
			a.render()
			return eventOutcome{didRender: true}, true
		}
		return eventOutcome{}, true
	}
	if _, ok := data.(dirWatchWakePayload); ok {
		a.handleDirWatchWake()
		return eventOutcome{}, true
	}
	if _, ok := data.(metaFSWakePayload); ok {
		a.handleMetaFSWake()
		return eventOutcome{}, true
	}
	if a.uniqueCtrl.HandleWake(data) {
		a.render()
		return eventOutcome{didRender: true}, true
	}
	if a.fileindexCtrl.HandleWake(data) {
		a.render()
		return eventOutcome{pollDiskUsageAfter: true, didRender: true}, true
	}
	if p, ok := data.(openFilesResultPayload); ok {
		if p.err != nil {
			a.setErrorMessage("External open", p.err)
		} else {
			a.setTransientMessage(fmt.Sprintf("Opened %d files externally", p.count), ui.MessageUrgencySuccess)
		}
		a.render()
		return eventOutcome{didRender: true}, true
	}
	if p, ok := data.(vanishedPayload); ok {
		a.applyVanished(p)
		a.render()
		return eventOutcome{didRender: true}, true
	}
	if p, ok := data.(folderColorsPayload); ok {
		a.setErrorMessage("Folder color failed", p.err)
		a.render()
		return eventOutcome{didRender: true}, true
	}
	if p, ok := data.(dialogctrl.PathsMissingPayload); ok {
		a.applyPathsMissing(p)
		a.render()
		return eventOutcome{pollDiskUsageAfter: true, didRender: true}, true
	}
	if p, ok := data.(metactrl.PendingRevealPayload); ok {
		a.metaCtrl.HandlePendingReveal(p)
		a.render()
		return eventOutcome{pollDiskUsageAfter: true, didRender: true}, true
	}
	if p, ok := data.(historyOpenPayload); ok {
		a.applyHistoryOpen(p)
		a.render()
		return eventOutcome{pollDiskUsageAfter: true, didRender: true}, true
	}
	if p, ok := data.(dialogctrl.RsyncDryRunPayload); ok {
		a.dialogCtrl.ApplyRsyncDryRun(p)
		a.render()
		return eventOutcome{didRender: true}, true
	}
	if p, ok := data.(dialogctrl.SelectionResolvePayload); ok {
		a.dialogCtrl.ApplySelectionResolve(p)
		a.render()
		return eventOutcome{pollDiskUsageAfter: true, didRender: true}, true
	}
	if p, ok := data.(dialogctrl.RemoteFileOpPayload); ok {
		a.dialogCtrl.ApplyRemoteFileOp(p)
		a.render()
		return eventOutcome{pollDiskUsageAfter: true, didRender: true}, true
	}
	if p, ok := data.(gitRemoteResultPayload); ok {
		a.applyGitRemoteResult(p)
		a.render()
		return eventOutcome{pollDiskUsageAfter: true, didRender: true}, true
	}
	if p, ok := data.(gitStageResultPayload); ok {
		a.applyGitStageResult(p)
		a.render()
		return eventOutcome{pollDiskUsageAfter: true, didRender: true}, true
	}
	if p, ok := data.(dialogctrl.BookmarkIOPayload); ok {
		a.dialogCtrl.ApplyBookmarkIO(p)
		a.render()
		return eventOutcome{pollDiskUsageAfter: true, didRender: true}, true
	}
	if _, ok := data.(dedupctrl.NavFlushPayload); ok {
		if !a.dedupCtrl.ApplyNavFlush() {
			return eventOutcome{pollDiskUsageAfter: true}, true
		}
		a.reconcileDedupPanel()
		a.render()
		return eventOutcome{pollDiskUsageAfter: true, didRender: true}, true
	}
	if p, ok := data.(findctrl.GroupCountPayload); ok {
		out := eventOutcome{pollDiskUsageAfter: true}
		if a.applyGroupCountPayload(p) {
			a.render()
			out.didRender = true
		}
		return out, true
	}
	return eventOutcome{}, false
}

// handlePreviewInterruptPayload dispatches previewctrl's wake/flush interrupt payloads. Split
// out of handleInterruptPayload to keep that switch's cyclomatic complexity within
// golangci-lint's gocyclo threshold — previewctrl has the most payload types of any single
// subsystem there. ok is false when data isn't a previewctrl payload, so the caller falls
// through to its own switch.
func (a *App) handlePreviewInterruptPayload(data any) (eventOutcome, bool) {
	out := eventOutcome{pollDiskUsageAfter: true}
	switch d := data.(type) {
	case previewctrl.RenderWakePayload:
		a.render()
		out.didRender = true
	case previewctrl.PreviewClampPayload:
		a.previewCtrl.ApplyPreviewClamp(d)
		a.render()
		out.didRender = true
	case previewctrl.VideoThumbsScanPayload:
		a.previewCtrl.HandleVideoThumbsScan()
		a.render()
		out.didRender = true
	case previewctrl.QuickViewFlushPayload:
		if a.previewCtrl.ApplyQuickViewPreviewFlush(d) {
			a.render()
			out.didRender = true
		}
	case previewctrl.CarouselPreviewFlushPayload:
		if a.previewCtrl.ApplyCarouselPreviewFlush(d) {
			a.render()
			out.didRender = true
		}
	case previewctrl.DirRuleDeclinedPayload:
		if a.previewCtrl.ApplyDirRuleDeclined(d) {
			a.render()
			out.didRender = true
		}
	case previewctrl.QuickViewSlowPayload:
		if a.previewCtrl.ApplyQuickViewSlow(d) {
			a.render()
			out.didRender = true
		}
	case themeFileChangedPayload:
		if a.applyThemeFileChanged(d) {
			a.render()
			out.didRender = true
		}
	case themePreviewFlushPayload:
		a.previewThemeAtSelection()
		a.render()
		out.didRender = true
	case previewctrl.StylePickerFlushPayload:
		if a.previewCtrl.ApplyPreviewStylePickerFlush(d) {
			a.render()
			out.didRender = true
		}
	case archivePasswordOpenPayload:
		a.applyArchivePasswordOpen(d)
		a.render()
		out.didRender = true
	default:
		return eventOutcome{}, false
	}
	return out, true
}

// setStyles is the single path that applies a theme (startup, picker preview and apply, config
// reload): it stamps the UseNerdfontIcons and Tooltips config onto it, sets the screen's base
// background (frameScreen), the path display prefixes and the dialog button caps.
func (a *App) setStyles(next *theme.Theme) {
	a.styles = *next // overwritten in place: pointers to a.styles stay valid across a switch
	t := &a.styles
	t.UseNerdfontIcons = a.config.UI.UseNerdfontIcons
	t.HideTooltips = !a.config.UI.Tooltips
	t.TooltipDelay = config.DefaultTooltipDelayMS * time.Millisecond
	// The theme's bg role is the base background of every cell without its own (frameScreen).
	bg, _ := t.ResolveColor("bg") // a zero Theme has no roles: ColorDefault, the terminal's own
	a.screen.SetStyle(tcell.StyleDefault.Background(bg))
	syncPathDisplayPrefixes(t)
	dlg.SetButtonCaps(t)
}

// syncPathDisplayPrefixes shows fileindex:// paths as the theme's fileindex icon + " " when
// Nerd Font icons are on (primitive.PathWithHomeTilde; tag views get the icon too), else in full.
func syncPathDisplayPrefixes(t *theme.Theme) {
	m := map[string]string{}
	if icon := t.IconFileIndex(); icon != "" {
		m[pathloc.FileIndexPrefix] = icon + " "
	}
	primitive.SetPathDisplayPrefixes(m)
}

// Run starts the event loop.
func (a *App) Run() error {
	a.runLoopActive = true
	a.openWelcomeAtStartup()
	a.screen.HideCursor()
	a.ensurePanelsVisible()
	a.render()
	a.loadStartupPanelListings()
	go a.runFolderColorRefresh(a.jobStopCh)
	for {
		// Here, not in reconcileAfterEvent, which progress wakes skip and render() repeats.
		a.reconcileProgramStatus()
		event := tcellshim.Poll(a.screen)
		var jobsDirty bool
		var shouldRenderJobs bool
		didRender := false
		pollJobsAfter := false
		applyJobRefreshesAfter := false
		pollDiskUsageAfter := true

		switch event := event.(type) {
		case *tcell.EventResize:
			pollJobsAfter = true
			a.clearAllNavCoalesces()
			a.resetImageOverlayForResize()
			// A tmux re-attach changes the size: send the record again to the new terminal.
			a.lastProgramStatus = jobsctrl.ProgramStatus{}
			a.screen.Sync()
			a.ensurePanelsVisible()
			a.resizeTerminalFeedToLayout()
			a.previewCtrl.RefreshPreviewsAfterResize()
			a.render()
			didRender = true
		case *tcell.EventKey:
			pollJobsAfter = a.drainJobsForInput(true)
			quit, keyRendered := a.handleKey(event)
			if quit {
				a.stopWorker()
				return nil
			}
			if keyRendered {
				didRender = true
			}
		case *tcell.EventMouse:
			click := event.Buttons()&(tcell.ButtonPrimary|tcell.ButtonSecondary|tcell.ButtonMiddle) != 0
			pollJobsAfter = a.drainJobsForInput(click)
			quit, mouseRendered := a.handleMouse(event)
			if quit {
				a.stopWorker()
				return nil
			}
			// Every mouse event that changes state renders, and render() reconciles first, so
			// an ignored event (a miss, a press nothing takes) skips the post-event pass.
			didRender = mouseRendered
			pollDiskUsageAfter = mouseRendered
		case *tcell.EventInterrupt:
			outcome := a.handleInterruptPayload(event.Data())
			didRender = outcome.didRender
			pollJobsAfter = outcome.pollJobsAfter
			applyJobRefreshesAfter = outcome.applyJobRefreshesAfter
			pollDiskUsageAfter = outcome.pollDiskUsageAfter
		}

		if pollJobsAfter {
			jobsDirty = a.jobsCtrl.PollEvents()
			a.menuBarSpeedStale = a.menuBarSpeedStale || jobsDirty
			shouldRenderJobs = jobsDirty && a.jobsCtrl.AffectVisible()
		}
		if applyJobRefreshesAfter {
			if a.jobsCtrl.ApplyRefreshes() && !didRender {
				a.render()
				didRender = true
			}
		}
		if shouldRenderJobs && !didRender {
			painted := false
			if a.jobsCtrl.LastBatchMenuBarStripOnly() {
				painted, _ = a.paintMenuBarJobsStripOnly()
			}
			if !painted {
				a.render()
			}
			didRender = true
		}
		if a.menuBarSpinnerBusy() {
			a.armSpinnerRedrawTimer()
		}
		if pollDiskUsageAfter {
			a.reconcileAfterEvent()
		}
		// Always drain disk-usage events regardless of pollDiskUsageAfter.
		// pollDiskUsageAfter only suppresses the expensive reconcileAfterEvent()
		// on high-frequency ticks (spinner, jobs progress). Without this, a
		// spinnerTickPayload arriving after scan completion leaves EventJobFinished
		// unread in the engine channel, so maybeScheduleIdleDiskSortBothPanels()
		// is never called and the idle-sort timer is never armed.
		if !a.disk.deferPoll.Swap(false) {
			a.pollDiskUsageUpdates()
		}
		a.flushDeferredNavPaint()
	}
}

// handleDialogKey routes keys for modal overlays (transfer, conflict, quit confirm).
func (a *App) handleDialogKey(event *tcell.EventKey) bool {
	switch {
	case a.model.ConflictDialog.Open:
		a.jobsCtrl.HandleBlockerDialogKey(event)
		return false
	case a.model.TransferDialog.Open:
		a.dialogCtrl.HandleTransferDialogKey(event)
		return false
	case a.model.FlattenDialog.Open:
		a.dialogCtrl.HandleFlattenDialogKey(event)
		return false
	case a.model.QuitConfirm.Open:
		return a.handleQuitConfirmKey(event)
	case a.model.DedupEmptyDirsConfirm.Open:
		return a.handleDedupEmptyDirsConfirmKey(event)
	case a.model.DedupKeepConfirm.Open:
		return a.handleDedupKeepConfirmKey(event)
	case a.model.UndoConfirm.Open:
		return a.handleUndoConfirmKey(event)
	case a.model.OpenFilesConfirm.Open:
		return a.handleOpenFilesConfirmKey(event)
	case a.model.VideoThumbsDialog.Open:
		return a.handleVideoThumbsDialogKey(event)
	case a.model.DiskUsagePrompt.Open:
		return a.handleDiskUsagePromptKey(event)
	case a.model.FindRelocate.Open:
		a.handleFindRelocateKey(event)
		return false
	case a.model.StashRestoreDialog.Open:
		a.handleStashRestoreDialogKey(event)
		return false
	case a.model.CompareSelection.Open:
		a.handleCompareSelectionKey(event)
		return false
	}
	return false
}

func carouselLayoutFromConfig(c config.CarouselConfig) panelcarousel.Layout {
	layout, err := panelcarousel.ParseLayout(c.Split, c.ShowSize)
	if err != nil {
		// ponytail: config.Validate() already normalizes CarouselConfig, so this fallback
		// should be unreachable; parse the same config-level default rather than duplicating
		// it as a second hardcoded value.
		layout, _ = panelcarousel.ParseLayout(config.DefaultCarouselSplit(), config.DefaultCarouselShowSize())
	}
	return layout
}

// quickFilterOptions reads the live filter settings (never a startup snapshot).
func (a *App) quickFilterOptions() quickfilter.Options {
	return quickfilter.OptionsFrom(a.config.Filter.CaseInsensitive, a.config.Filter.CycleMatches, a.config.Filter.HideUnmatched)
}
