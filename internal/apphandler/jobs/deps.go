package jobs

import (
	"sync"
	"sync/atomic"
	"time"

	"github.com/gdamore/tcell/v3"
	"github.com/paranoidi/paras-commander/internal/config"
	"github.com/paranoidi/paras-commander/internal/jobs"
	"github.com/paranoidi/paras-commander/internal/keymap"
	"github.com/paranoidi/paras-commander/internal/ops"
	"github.com/paranoidi/paras-commander/internal/sched"
	"github.com/paranoidi/paras-commander/internal/ui"
)

// Deps wires the jobs handler at app construction.
type Deps struct {
	Host     Host
	Screen   tcell.Screen
	Model    *ui.Model
	State    *jobs.State
	Config   config.Config
	Keys     *keymap.Map
	KeysJobs *keymap.Map
	// KeysDialogInput are the [dialog.input] editing keys of the permission blocker's password field.
	KeysDialogInput *keymap.Map
}

// Handler owns jobs-view UI orchestration and job event draining.
type Handler struct {
	host     Host
	screen   tcell.Screen
	model    *ui.Model
	state    *jobs.State
	config   config.Config
	keys     *keymap.Map
	keysJobs *keymap.Map
	// keysDialogInput edits the permission blocker's password field.
	keysDialogInput *keymap.Map

	wakeMu    sync.Mutex
	wakeTimer *time.Timer

	refreshTerminal    bool
	refreshProgress    bool
	refreshDestListing bool
	// refreshSourceListing: a job removed a top-level source; re-list the panels showing it.
	refreshSourceListing bool
	// lastSlowRefresh is when progress last ran its slow-clock work (ApplyRefreshes): the
	// byte-only destination re-list and the free-space refresh.
	lastSlowRefresh time.Time

	// outcome is the finished-job program status until AcknowledgeOutcome; zero when none.
	outcome ProgramStatus

	affectVisible             bool
	lastBatchMenuBarStripOnly bool
	// menuBarSpeed and menuBarETA are the texts MenuBarStripSnapshot last sampled; it samples them
	// again when menuBarRatesStale.
	menuBarSpeed, menuBarETA string
	menuBarRatesStale        bool
	listStale                bool
	jobsViewVisited          bool // jobs view was shown; cleared when finished jobs are marked seen
	listVersion              uint64
	pathMarksVersion         uint64

	// pendingDanglingSources accumulates Sources from completed jobs with
	// PromptDanglingDirs set, stashed in scanBatchFlags and drained (FS-checked,
	// then possibly prompted) in ApplyRefreshes — never on the event-batch path,
	// which must stay free of filesystem I/O.
	pendingDanglingSources []ops.DanglingSource
	// pendingRemoveDanglingSources is the same for RemoveDanglingDirs jobs, whose empty
	// directories are queued for deletion without a prompt.
	pendingRemoveDanglingSources []ops.DanglingSource

	// jobBlockerNextGen invalidates in-flight quick-blocker chain timers.
	jobBlockerNextGen atomic.Uint64
	jobBlockerNext    sched.Debouncer

	// ops is the Operations window's background fetch and fuzzy-scan bookkeeping (operations.go).
	ops opsState
	// output repaints the jobs view while the selected job's Output grows (output.go).
	output outputWatch
}

// SetConfig replaces the handler's configuration snapshot (configuration reload). Called on the
// UI goroutine; work already started keeps the values it read.
func (h *Handler) SetConfig(cfg config.Config) {
	h.config = cfg
}
