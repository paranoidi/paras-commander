package jobs

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v3"
	"github.com/paranoidi/paras-commander/internal/cmdrun"
	"github.com/paranoidi/paras-commander/internal/config"
	"github.com/paranoidi/paras-commander/internal/jobs"
	"github.com/paranoidi/paras-commander/internal/keymap"
	"github.com/paranoidi/paras-commander/internal/oplog"
	"github.com/paranoidi/paras-commander/internal/ops"
	"github.com/paranoidi/paras-commander/internal/panel"
	"github.com/paranoidi/paras-commander/internal/pathloc"
	"github.com/paranoidi/paras-commander/internal/tcelltest"
	"github.com/paranoidi/paras-commander/internal/ui"
	"github.com/paranoidi/paras-commander/internal/ui/dialog"
	"github.com/paranoidi/paras-commander/internal/ui/geom"
	"github.com/paranoidi/paras-commander/internal/ui/menu"
)

type jobsHostStub struct{}

func (jobsHostStub) Config() config.Config { return config.Default() }

// debounceHost is a jobs host with its own key_repeat_debounce_ms.
type debounceHost struct {
	Host
	ms int
}

func (h debounceHost) Config() config.Config {
	cfg := config.Default()
	cfg.UI.KeyRepeatDebounceMS = h.ms
	return cfg
}

func (jobsHostStub) LayoutForTerminalSize(w, h int) ui.Layout {
	return geom.CalculateLayout(w, h, true, geom.PanelWidthSplit{})
}

func (jobsHostStub) SetTransientMessage(string, ui.MessageUrgency) {}
func (jobsHostStub) SetErrorMessage(string, error)                 {}
func (jobsHostStub) RefreshBothPanels()                            {}
func (jobsHostStub) RequestBothPanelsVolumeSpaceRefreshAsync()     {}
func (jobsHostStub) FocusedPanel() *panel.State                    { return nil }
func (jobsHostStub) FocusedPanelSources() []string                 { return nil }
func (jobsHostStub) DestinationPanel() *panel.State                { return nil }
func (jobsHostStub) PrimaryPanel() *panel.State                    { return &panel.State{} }
func (jobsHostStub) SecondaryPanel() *panel.State                  { return &panel.State{} }
func (jobsHostStub) HandleQuit() bool                              { return false }
func (jobsHostStub) HandleQuitImmediate() bool                     { return false }
func (jobsHostStub) OpenMenu()                                     {}
func (jobsHostStub) OpenMenuByShortcut(rune) bool                  { return false }
func (jobsHostStub) Dispatch(string)                               {}
func (jobsHostStub) TryDispatchAuxiliaryScreens(string) bool       { return false }
func (jobsHostStub) ActionFromKeyEvent(*tcell.EventKey) string     { return "" }
func (jobsHostStub) SetJobFailedTransientMessage(error, string)    {}
func (jobsHostStub) DevMode() bool                                 { return false }
func (jobsHostStub) DiskUsagePainter() ui.DiskUsagePainter         { return nil }
func (jobsHostStub) PromptDanglingDirDelete([]string)              {}
func (jobsHostStub) ToggleLeaderMenu()                             {}
func (jobsHostStub) AdjustJobsThroughputChartColumnMS(int)         {}
func (jobsHostStub) CopyToClipboard(string, string)                {}
func (jobsHostStub) DispatchLeaderLetter(*tcell.EventKey) bool     { return false }

func TestOpenJobsViewFocusesFirstPendingBlocker(t *testing.T) {
	t.Parallel()
	screen := tcelltest.NewScreen(t, 100, 30)

	state := jobs.NewState()
	state.AddJob(&jobs.Job{
		ID:          "queued",
		Type:        jobs.TypeCopy,
		Status:      jobs.StatusQueued,
		Sources:     pathloc.PathsForTest("/src"),
		Destination: pathloc.MustParse("/dst"),
	})
	waiting := &jobs.Job{
		ID:          "wait",
		Type:        jobs.TypeCopy,
		Status:      jobs.StatusRunning,
		Sources:     pathloc.PathsForTest("/src2"),
		Destination: pathloc.MustParse("/dst2"),
	}
	state.AddJob(waiting)
	state.ApplyEvent(jobs.Event{
		Type:   jobs.EventJobBlockerRequest,
		JobID:  "wait",
		Status: jobs.StatusWaitingDecision,
		Blocker: &jobs.BlockerDetails{
			Kind: jobs.BlockerKindConflict,
			Conflict: &jobs.ConflictEvent{
				Source:      "/src2/file",
				Destination: "/dst2/file",
			},
		},
	})

	bundle, err := keymap.DefaultBundle()
	if err != nil {
		t.Fatalf("DefaultBundle: %v", err)
	}

	model := &ui.Model{}
	h := New(Deps{
		Host:     jobsHostStub{},
		Screen:   screen,
		Model:    model,
		State:    state,
		Config:   config.Default(),
		Keys:     bundle.Global,
		KeysJobs: bundle.Jobs,
	})

	h.OpenJobsView()

	if model.ViewMode != ui.ViewJobs {
		t.Fatalf("ViewMode = %v, want ViewJobs", model.ViewMode)
	}
	wantSel := ui.FirstJobEntryWaitingDecisionIndex(model.JobsList)
	if wantSel < 0 {
		t.Fatal("expected a waiting-decision job in JobsList")
	}
	if model.JobsView.Selected != wantSel {
		t.Fatalf("Selected = %d, want %d", model.JobsView.Selected, wantSel)
	}
	if model.JobsView.FocusPane != 1 {
		t.Fatalf("FocusPane = %d, want 1 (conflict panel)", model.JobsView.FocusPane)
	}
	if model.JobsView.ConflictButtonFocus != 0 {
		t.Fatalf("ConflictButtonFocus = %d, want 0 (Overwrite)", model.JobsView.ConflictButtonFocus)
	}
}

type jobsHostKeymapStub struct {
	jobsHostStub
	lookup func(*tcell.EventKey) string
}

func (s jobsHostKeymapStub) ActionFromKeyEvent(ev *tcell.EventKey) string {
	if s.lookup != nil {
		return s.lookup(ev)
	}
	return ""
}

func TestJobsViewLeftInConflictPanelNavigatesButtonsNotClose(t *testing.T) {
	t.Parallel()
	screen := tcelltest.NewScreen(t, 100, 30)

	state := jobs.NewState()
	waiting := &jobs.Job{
		ID:          "wait",
		Type:        jobs.TypeCopy,
		Status:      jobs.StatusRunning,
		Sources:     pathloc.PathsForTest("/src2"),
		Destination: pathloc.MustParse("/dst2"),
	}
	state.AddJob(waiting)
	state.ApplyEvent(jobs.Event{
		Type:   jobs.EventJobBlockerRequest,
		JobID:  "wait",
		Status: jobs.StatusWaitingDecision,
		Blocker: &jobs.BlockerDetails{
			Kind: jobs.BlockerKindConflict,
			Conflict: &jobs.ConflictEvent{
				Source:      "/src2/file",
				Destination: "/dst2/file",
			},
		},
	})

	bundle, err := keymap.DefaultBundle()
	if err != nil {
		t.Fatalf("DefaultBundle: %v", err)
	}

	model := &ui.Model{}
	host := jobsHostKeymapStub{
		lookup: func(ev *tcell.EventKey) string {
			id, ok := bundle.Jobs.Lookup(ev)
			if ok {
				return id
			}
			return ""
		},
	}
	h := New(Deps{
		Host:     host,
		Screen:   screen,
		Model:    model,
		State:    state,
		Config:   config.Default(),
		Keys:     bundle.Global,
		KeysJobs: bundle.Jobs,
	})
	h.OpenJobsView()
	if model.JobsView.FocusPane != 1 {
		t.Fatalf("FocusPane = %d, want 1 (conflict panel)", model.JobsView.FocusPane)
	}

	// Move focus right among conflict buttons.
	h.HandleJobsViewKey(tcell.NewEventKey(tcell.KeyRight, "", tcell.ModNone))
	if model.JobsView.ConflictButtonFocus != 1 {
		t.Fatalf("ConflictButtonFocus = %d, want 1 after Right", model.JobsView.ConflictButtonFocus)
	}
	// Match Size -> Skip across button rows.
	model.JobsView.ConflictButtonFocus = 2
	h.HandleJobsViewKey(tcell.NewEventKey(tcell.KeyRight, "", tcell.ModNone))
	if model.JobsView.ConflictButtonFocus != 3 {
		t.Fatalf("ConflictButtonFocus = %d, want 3 after Right from Match Size", model.JobsView.ConflictButtonFocus)
	}
	if model.ViewMode != ui.ViewJobs {
		t.Fatal("jobs view closed after Right in conflict panel")
	}

	// Left navigates buttons; it must not close the jobs view while conflict UI is focused.
	h.HandleJobsViewKey(tcell.NewEventKey(tcell.KeyLeft, "", tcell.ModNone))
	if model.ViewMode != ui.ViewJobs {
		t.Fatal("jobs view closed after Left in conflict panel")
	}
	if model.JobsView.ConflictButtonFocus != 2 {
		t.Fatalf("ConflictButtonFocus = %d, want 2 after Left from Skip", model.JobsView.ConflictButtonFocus)
	}
}

type jobsHostDispatchLetterStub struct {
	jobsHostStub
	called bool
}

func (s *jobsHostDispatchLetterStub) DispatchLeaderLetter(*tcell.EventKey) bool {
	s.called = true
	return true
}

// TestJobsViewBlockerPaneFocusedSkipsViMotion verifies that while the blocker/conflict pane has
// focus (FocusPane 1), vi-motion mode's hjkl-remap and direct-fire leader letters are both
// skipped, so a bare letter never fires a queue action or moves blocker-button focus while the
// user is mid-decision on a blocker.
func TestJobsViewBlockerPaneFocusedSkipsViMotion(t *testing.T) {
	t.Parallel()
	screen := tcelltest.NewScreen(t, 100, 30)

	state := jobs.NewState()
	waiting := &jobs.Job{
		ID:          "wait",
		Type:        jobs.TypeCopy,
		Status:      jobs.StatusRunning,
		Sources:     pathloc.PathsForTest("/src2"),
		Destination: pathloc.MustParse("/dst2"),
	}
	state.AddJob(waiting)
	state.ApplyEvent(jobs.Event{
		Type:   jobs.EventJobBlockerRequest,
		JobID:  "wait",
		Status: jobs.StatusWaitingDecision,
		Blocker: &jobs.BlockerDetails{
			Kind: jobs.BlockerKindConflict,
			Conflict: &jobs.ConflictEvent{
				Source:      "/src2/file",
				Destination: "/dst2/file",
			},
		},
	})

	bundle, err := keymap.DefaultBundle()
	if err != nil {
		t.Fatalf("DefaultBundle: %v", err)
	}
	model := &ui.Model{ViMotionMode: true}
	host := &jobsHostDispatchLetterStub{}
	h := New(Deps{
		Host:     host,
		Screen:   screen,
		Model:    model,
		State:    state,
		Config:   config.Default(),
		Keys:     bundle.Global,
		KeysJobs: bundle.Jobs,
	})
	h.OpenJobsView()
	if model.JobsView.FocusPane != 1 {
		t.Fatalf("FocusPane = %d, want 1 (conflict panel)", model.JobsView.FocusPane)
	}

	before := model.JobsView.ConflictButtonFocus
	h.HandleJobsViewKey(tcell.NewEventKey(tcell.KeyRune, "h", tcell.ModNone))
	if model.JobsView.ConflictButtonFocus != before {
		t.Fatalf("'h' with blocker pane focused must not move ConflictButtonFocus: got %d, want %d", model.JobsView.ConflictButtonFocus, before)
	}
	if host.called {
		t.Fatal("DispatchLeaderLetter must not be called while the blocker pane has focus")
	}
}

type jobsHostRefreshStub struct {
	jobsHostStub
	refreshed bool
}

func (h *jobsHostRefreshStub) RefreshBothPanels() { h.refreshed = true }

type jobsHostToggleLeaderMenuStub struct {
	jobsHostStub
	lookup  func(*tcell.EventKey) string
	toggled bool
}

func (s jobsHostToggleLeaderMenuStub) ActionFromKeyEvent(ev *tcell.EventKey) string {
	if s.lookup != nil {
		return s.lookup(ev)
	}
	return ""
}

func (s *jobsHostToggleLeaderMenuStub) ToggleLeaderMenu() { s.toggled = true }

func TestJobsViewColonKeyTogglesLeaderMenu(t *testing.T) {
	t.Parallel()
	screen := tcelltest.NewScreen(t, 100, 30)

	bundle, err := keymap.DefaultBundle()
	if err != nil {
		t.Fatalf("DefaultBundle: %v", err)
	}

	model := &ui.Model{}
	host := &jobsHostToggleLeaderMenuStub{
		lookup: func(ev *tcell.EventKey) string {
			id, ok := bundle.Jobs.Lookup(ev)
			if ok {
				return id
			}
			id, _ = bundle.Global.Lookup(ev)
			return id
		},
	}
	h := New(Deps{
		Host:     host,
		Screen:   screen,
		Model:    model,
		State:    jobs.NewState(),
		Config:   config.Default(),
		Keys:     bundle.Global,
		KeysJobs: bundle.Jobs,
	})
	h.OpenJobsView()

	h.HandleJobsViewKey(tcell.NewEventKey(tcell.KeyRune, ":", tcell.ModNone))
	if !host.toggled {
		t.Fatal("expected ToggleLeaderMenu to be called for :")
	}
}

func TestApplyRefreshesReloadsPanelsAndSyncsJobPathMarks(t *testing.T) {
	t.Parallel()
	screen := tcelltest.NewScreen(t, 80, 25)

	state := jobs.NewState()
	state.AddJob(&jobs.Job{
		ID:          "flat",
		Type:        jobs.TypeFlatten,
		Status:      jobs.StatusRunning,
		Sources:     pathloc.PathsForTest("/src/a", "/src/b"),
		Destination: pathloc.MustParse("/dst"),
	})
	state.ApplyEvent(jobs.Event{Type: jobs.EventCompleted, JobID: "flat", Status: jobs.StatusCompleted})

	model := &ui.Model{}
	host := &jobsHostRefreshStub{}
	h := New(Deps{
		Host:   host,
		Screen: screen,
		Model:  model,
		State:  state,
		Config: config.Default(),
	})
	h.refreshTerminal = true

	if !h.ApplyRefreshes() {
		t.Fatal("ApplyRefreshes should report terminal refresh")
	}
	if !host.refreshed {
		t.Fatal("RefreshBothPanels was not called")
	}
	if len(model.JobPathMarks) != 1 {
		t.Fatalf("JobPathMarks len = %d, want 1", len(model.JobPathMarks))
	}
	if model.JobPathMarks[0].Status != string(jobs.StatusCompleted) {
		t.Fatalf("JobPathMarks status = %q, want completed", model.JobPathMarks[0].Status)
	}
	marked, _, _ := ui.EntryPathJobMarkStatus("/src/a", model.JobPathMarks)
	if marked {
		t.Fatal("completed flatten job should not mark source paths")
	}
}

type jobsHostPanelsStub struct {
	jobsHostStub
	primary   *panel.State
	secondary *panel.State
}

func (h jobsHostPanelsStub) PrimaryPanel() *panel.State   { return h.primary }
func (h jobsHostPanelsStub) SecondaryPanel() *panel.State { return h.secondary }

func TestApplyRefreshesReloadsJobWriteDestinationPanels(t *testing.T) {
	t.Parallel()
	screen := tcelltest.NewScreen(t, 80, 25)

	srcPanel := &panel.State{Path: pathloc.MustParse("/src")}
	dstPanel := &panel.State{Path: pathloc.MustParse("/dst")}
	var srcLoads, dstLoads int
	srcPanel.ScheduleAsyncLoad = func(panel.AsyncLoadRequest) bool {
		srcLoads++
		return true
	}
	dstPanel.ScheduleAsyncLoad = func(panel.AsyncLoadRequest) bool {
		dstLoads++
		return true
	}

	model := &ui.Model{
		JobPathMarks: []ui.JobPathMark{{
			Type:        string(jobs.TypeCopy),
			Status:      string(jobs.StatusRunning),
			Sources:     []string{"/src/willow.txt"},
			Destination: "/dst",
			DestIsDir:   true,
		}},
	}
	h := New(Deps{
		Host:   jobsHostPanelsStub{primary: srcPanel, secondary: dstPanel},
		Screen: screen,
		Model:  model,
		State:  jobs.NewState(),
		Config: config.Default(),
	})
	h.refreshDestListing = true
	if h.ApplyRefreshes() {
		t.Fatal("non-terminal ApplyRefreshes should return false")
	}
	if dstLoads != 1 {
		t.Fatalf("destination panel loads = %d, want 1", dstLoads)
	}
	if srcLoads != 0 {
		t.Fatalf("source panel loads = %d, want 0", srcLoads)
	}

	// Unrelated panel path: no reload.
	dstLoads = 0
	model.JobPathMarks[0].Destination = "/other"
	h.refreshDestListing = true
	_ = h.ApplyRefreshes()
	if dstLoads != 0 {
		t.Fatalf("unrelated dest: destination panel loads = %d, want 0", dstLoads)
	}
}

// TestVerifyProgressDoesNotRelistPanels: conflict verification only reads, so its progress must
// not re-list the job's panels on every wake (that churned the listing and the panel border).
func TestVerifyProgressDoesNotRelistPanels(t *testing.T) {
	t.Parallel()
	h := New(Deps{Host: jobsHostStub{}, Model: &ui.Model{}, State: jobs.NewState(), Config: config.Default()})
	h.applyJobEventBatch([]jobs.Event{{Type: jobs.EventVerifyProgress, JobID: "j1"}})
	if h.refreshProgress || h.refreshDestListing {
		t.Fatalf("verify progress set refreshProgress=%v refreshDestListing=%v", h.refreshProgress, h.refreshDestListing)
	}
	h.applyJobEventBatch([]jobs.Event{{Type: jobs.EventProgress, JobID: "j1"}})
	if !h.refreshProgress || !h.refreshDestListing {
		t.Fatal("copy progress must still re-list the destination")
	}
}

// TestByteOnlyProgressDefersRelist: progress inside one file (same file count and path) does not
// force a destination re-list; a new item does.
func TestByteOnlyProgressDefersRelist(t *testing.T) {
	t.Parallel()
	state := jobs.NewState()
	state.AddJob(&jobs.Job{ID: "j1", Type: jobs.TypeCopy, Status: jobs.StatusRunning, Destination: pathloc.MustParse("/dst")})
	h := New(Deps{Host: jobsHostStub{}, Model: &ui.Model{}, State: state, Config: config.Default()})
	h.applyJobEventBatch([]jobs.Event{{Type: jobs.EventProgress, JobID: "j1", DoneFiles: 1, CurrentPath: "/src/cedar.bin"}})
	if !h.refreshDestListing {
		t.Fatal("new item must re-list the destination")
	}
	h.refreshDestListing = false
	h.applyJobEventBatch([]jobs.Event{{Type: jobs.EventProgress, JobID: "j1", DoneFiles: 1, DoneBytes: 4096, CurrentPath: "/src/cedar.bin"}})
	if h.refreshDestListing || !h.refreshProgress {
		t.Fatalf("byte-only progress: refreshDestListing=%v refreshProgress=%v, want false/true", h.refreshDestListing, h.refreshProgress)
	}
}

// freeSpaceCountHost counts free-space refresh requests.
type freeSpaceCountHost struct {
	jobsHostPanelsStub
	n *int
}

func (h freeSpaceCountHost) RequestBothPanelsVolumeSpaceRefreshAsync() { *h.n++ }

// TestFreeSpaceRefreshRateLimited: back-to-back progress wakes refresh free space once.
func TestFreeSpaceRefreshRateLimited(t *testing.T) {
	t.Parallel()
	n := 0
	host := freeSpaceCountHost{jobsHostPanelsStub{primary: &panel.State{}, secondary: &panel.State{}}, &n}
	h := New(Deps{Host: host, Model: &ui.Model{}, State: jobs.NewState(), Config: config.Default()})
	for range 3 {
		h.refreshProgress = true
		h.ApplyRefreshes()
	}
	if n != 1 {
		t.Fatalf("free-space refreshes = %d, want 1", n)
	}
}

// TestJobsViewHoldsPanelRelist: while the jobs view covers the file lists, progress does not
// re-list them; leaving the view by any route wakes the handler and the held re-list runs.
func TestJobsViewHoldsPanelRelist(t *testing.T) {
	t.Parallel()
	screen := tcelltest.NewScreen(t, 80, 25)
	dst := &panel.State{Path: pathloc.MustParse("/dst")}
	loads := 0
	dst.ScheduleAsyncLoad = func(panel.AsyncLoadRequest) bool { loads++; return true }
	model := &ui.Model{ViewMode: ui.ViewJobs, JobPathMarks: []ui.JobPathMark{{
		Type: string(jobs.TypeCopy), Status: string(jobs.StatusRunning),
		Sources: []string{"/src/maple.txt"}, Destination: "/dst", DestIsDir: true,
	}}}
	h := New(Deps{
		Host:   jobsHostPanelsStub{primary: &panel.State{Path: pathloc.MustParse("/src")}, secondary: dst},
		Screen: screen, Model: model, State: jobs.NewState(), Config: config.Default(),
	})
	h.refreshProgress = true
	h.ApplyRefreshes()
	if loads != 0 {
		t.Fatalf("loads in jobs view = %d, want 0", loads)
	}
	h.ReconcileJobsViewExit() // in the view: no wake
	if tcelltest.Pending(screen) {
		t.Fatal("wake posted while still in the jobs view")
	}
	model.ViewMode = ui.ViewCompare // left by another view, not closeJobsView
	h.ReconcileJobsViewExit()
	if !tcelltest.Pending(screen) {
		t.Fatal("leaving the jobs view must post a wake for the held re-list")
	}
	model.ViewMode = ui.ViewBrowser
	h.ApplyRefreshes()
	if loads != 1 {
		t.Fatalf("loads after leaving = %d, want 1", loads)
	}
}

// TestAddTransferJobMoveNeverSetsDereferenceSymlinks guards the enforcement choke point:
// a Move request must never carry DereferenceSymlinks through onto the resulting Job, even
// when the request (transfer dialog / TransferPreserve) asked for it — the option only makes
// sense for Copy.
func TestAddTransferJobMoveNeverSetsDereferenceSymlinks(t *testing.T) {
	t.Parallel()
	state := jobs.NewState()
	h := New(Deps{
		Host:   jobsHostStub{},
		Model:  &ui.Model{},
		State:  state,
		Config: config.Default(),
	})

	h.AddTransferJob(TransferJobRequest{
		Type:    jobs.TypeMove,
		Sources: []string{"/src/thistlewood.txt"},
		Dest:    "/dst",
		Preserve: jobs.TransferPreserve{
			DereferenceSymlinks: true,
		},
	})

	all := state.AllJobs()
	if len(all) != 1 {
		t.Fatalf("len(AllJobs()) = %d, want 1", len(all))
	}
	if all[0].Type != jobs.TypeMove {
		t.Fatalf("job type = %v, want Move", all[0].Type)
	}
	if all[0].DereferenceSymlinks {
		t.Fatal("Move job must never have DereferenceSymlinks set, even when requested")
	}
}

// TestAddTransferJobCopyKeepsDereferenceSymlinks is the Copy-side counterpart: the same
// request field on a Copy job is passed through unchanged.
func TestAddTransferJobCopyKeepsDereferenceSymlinks(t *testing.T) {
	t.Parallel()
	state := jobs.NewState()
	h := New(Deps{
		Host:   jobsHostStub{},
		Model:  &ui.Model{},
		State:  state,
		Config: config.Default(),
	})

	h.AddTransferJob(TransferJobRequest{
		Type:    jobs.TypeCopy,
		Sources: []string{"/src/thistlewood.txt"},
		Dest:    "/dst",
		Preserve: jobs.TransferPreserve{
			DereferenceSymlinks: true,
		},
	})

	all := state.AllJobs()
	if len(all) != 1 {
		t.Fatalf("len(AllJobs()) = %d, want 1", len(all))
	}
	if !all[0].DereferenceSymlinks {
		t.Fatal("Copy job should keep DereferenceSymlinks as requested")
	}
}

// TestAddTransferJobExactDestIsNeverADirectory: an exact destination is the source's target path,
// so the job is not a dest-is-dir job even when a directory already sits there, and it survives a
// retry clone.
func TestAddTransferJobExactDestIsNeverADirectory(t *testing.T) {
	t.Parallel()
	state := jobs.NewState()
	h := New(Deps{Host: jobsHostStub{}, Model: &ui.Model{}, State: state, Config: config.Default()})
	clash := t.TempDir() // an existing directory at the target path

	if !h.AddTransferJob(TransferJobRequest{Type: jobs.TypeCopy, Sources: []string{"/src/thistlewood.txt"}, Dest: clash, ExactDest: true}) {
		t.Fatal("exact transfer was not queued")
	}
	all := state.AllJobs()
	if len(all) != 1 || !all[0].ExactDest || all[0].DestIsDir {
		t.Fatalf("job = %+v, want ExactDest with DestIsDir false", all)
	}
	if clone := all[0].RetryClone(); !clone.ExactDest || clone.DestIsDir {
		t.Fatalf("retry clone ExactDest=%v DestIsDir=%v, want true/false", clone.ExactDest, clone.DestIsDir)
	}

	if h.AddTransferJob(TransferJobRequest{Type: jobs.TypeMove, Sources: []string{"/src/a.txt", "/src/b.txt"}, Dest: clash, ExactDest: true}) {
		t.Fatal("exact transfer with two sources was queued")
	}
	if n := len(state.AllJobs()); n != 1 {
		t.Fatalf("len(AllJobs()) = %d, want 1", n)
	}
}

// newMaximizeTestHandler builds a jobs-view handler with a failed job selected and the
// Operations pane focused (FocusPane 2: list, Details, Operations).
func newMaximizeTestHandler(t *testing.T) (*Handler, *ui.Model, *jobs.State) {
	t.Helper()
	screen := tcelltest.NewScreen(t, 100, 30)

	state := jobs.NewState()
	state.AddJob(&jobs.Job{
		ID:          "failing",
		Type:        jobs.TypeCopy,
		Status:      jobs.StatusFailed,
		Error:       "orchard thistle meadow lantern",
		Sources:     pathloc.PathsForTest("/orchard"),
		Destination: pathloc.MustParse("/meadow"),
	})
	bundle, err := keymap.DefaultBundle()
	if err != nil {
		t.Fatalf("DefaultBundle: %v", err)
	}
	model := &ui.Model{}
	host := jobsHostKeymapStub{lookup: func(ev *tcell.EventKey) string {
		if id, ok := bundle.Jobs.Lookup(ev); ok {
			return id
		}
		return ""
	}}
	h := New(Deps{Host: host, Screen: screen, Model: model, State: state, Config: config.Default(), Keys: bundle.Global, KeysJobs: bundle.Jobs})
	h.OpenJobsView()
	model.JobsView.FocusPane = 2
	return h, model, state
}

func TestJobsViewEnterMaximizesOperationsAndKeysRestore(t *testing.T) {
	t.Parallel()
	keys := map[string]*tcell.EventKey{
		"esc":   tcell.NewEventKey(tcell.KeyEsc, "", tcell.ModNone),
		"enter": tcell.NewEventKey(tcell.KeyEnter, "", tcell.ModNone),
		"left":  tcell.NewEventKey(tcell.KeyLeft, "", tcell.ModNone),
	}
	for name, ev := range keys {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			h, model, _ := newMaximizeTestHandler(t)
			h.HandleJobsViewKey(tcell.NewEventKey(tcell.KeyEnter, "", tcell.ModNone))
			if !model.JobsView.Maximized {
				t.Fatal("Enter on Operations pane did not maximize")
			}
			h.HandleJobsViewKey(tcell.NewEventKey(tcell.KeyTab, "", tcell.ModNone))
			if !model.JobsView.Maximized || model.JobsView.FocusPane != 2 {
				t.Fatal("Tab must be swallowed while maximized")
			}
			h.HandleJobsViewKey(ev)
			if model.JobsView.Maximized {
				t.Fatalf("%s did not restore layout", name)
			}
			if model.ViewMode != ui.ViewJobs {
				t.Fatalf("%s closed the jobs view", name)
			}
		})
	}
}

func TestJobsViewMaximizedOperationsTypesIntoFilter(t *testing.T) {
	t.Parallel()
	h, model, _ := newMaximizeTestHandler(t)
	h.HandleJobsViewKey(tcell.NewEventKey(tcell.KeyEnter, "", tcell.ModNone))
	for _, r := range "quill" {
		h.HandleJobsViewKey(tcell.NewEventKey(tcell.KeyRune, string(r), tcell.ModNone))
	}
	if !model.JobsView.Maximized {
		t.Fatal("typing restored the maximized pane")
	}
	if got := model.JobsView.OpsFilter.Query; got != "quill" {
		t.Fatalf("query = %q, want quill", got)
	}
	h.HandleJobsViewKey(tcell.NewEventKey(tcell.KeyEsc, "", tcell.ModNone))
	if model.JobsView.OpsFilter.Query != "" || !model.JobsView.Maximized {
		t.Fatalf("first Esc must close the filter only: query %q, maximized %v", model.JobsView.OpsFilter.Query, model.JobsView.Maximized)
	}
	h.HandleJobsViewKey(tcell.NewEventKey(tcell.KeyEsc, "", tcell.ModNone))
	if model.JobsView.Maximized {
		t.Fatal("second Esc did not restore the layout")
	}
}

func TestJobsViewEnterOnListPaneDoesNotMaximize(t *testing.T) {
	t.Parallel()
	h, model, _ := newMaximizeTestHandler(t)
	model.JobsView.FocusPane = 0
	h.HandleJobsViewKey(tcell.NewEventKey(tcell.KeyEnter, "", tcell.ModNone))
	if model.JobsView.Maximized {
		t.Fatal("Enter on list pane maximized")
	}
}

func TestJobsViewEnterOnBlockerPaneStillSubmits(t *testing.T) {
	t.Parallel()
	h, model, state := newMaximizeTestHandler(t)
	state.AddJob(&jobs.Job{ID: "wait", Type: jobs.TypeCopy, Status: jobs.StatusRunning, Sources: pathloc.PathsForTest("/lantern"), Destination: pathloc.MustParse("/harbor")})
	state.ApplyEvent(jobs.Event{
		Type: jobs.EventJobBlockerRequest, JobID: "wait", Status: jobs.StatusWaitingDecision,
		Blocker: &jobs.BlockerDetails{Kind: jobs.BlockerKindConflict, Conflict: &jobs.ConflictEvent{Source: "/lantern/f", Destination: "/harbor/f"}},
	})
	h.SyncJobsList()
	h.OpenJobsView()
	if model.JobsView.FocusPane != 1 {
		t.Fatalf("FocusPane = %d, want blocker pane", model.JobsView.FocusPane)
	}
	model.JobsView.ConflictButtonFocus = 1
	h.HandleJobsViewKey(tcell.NewEventKey(tcell.KeyEnter, "", tcell.ModNone))
	if model.JobsView.Maximized {
		t.Fatal("Enter on blocker pane maximized")
	}
	// submitJobsConflictDecision resets the button focus, so 0 proves Enter reached the buttons.
	if model.JobsView.ConflictButtonFocus != 0 {
		t.Fatalf("ConflictButtonFocus = %d, want 0 after Enter submitted", model.JobsView.ConflictButtonFocus)
	}
}

// selectedOps returns the operation log of the job newMaximizeTestHandler selected.
func selectedOps(t *testing.T, h *Handler) *oplog.Log {
	t.Helper()
	log := h.selectedJobEntry().Ops
	if log == nil {
		t.Fatal("selected job has no operation log")
	}
	return log
}

// waitOpsWindow refreshes the Operations window until done reports true.
func waitOpsWindow(t *testing.T, h *Handler, model *ui.Model, done func(ui.JobsOpsWindow) bool) ui.JobsOpsWindow {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		h.RefreshOpsWindow()
		if done(model.JobsOpsWindow) {
			return model.JobsOpsWindow
		}
		if time.Now().After(deadline) {
			t.Fatalf("Operations window never settled: %+v", model.JobsOpsWindow)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func opsLabels(win ui.JobsOpsWindow) string {
	var out []string
	for _, r := range win.Rows {
		out = append(out, r.Op.Label)
	}
	return strings.Join(out, ",")
}

func TestRefreshOpsWindowNewestFirstAndFilters(t *testing.T) {
	t.Parallel()
	h, model, _ := newMaximizeTestHandler(t)
	log := selectedOps(t, h)
	log.Append(oplog.Record{Result: oplog.Done, Label: "orchard/acorn.txt"})
	log.Append(oplog.Record{Result: oplog.Failed, Label: "orchard/bramble.txt", Reason: "permission denied"})
	log.Append(oplog.Record{Result: oplog.Skipped, Label: "valley/acorn.md", Reason: "exists"})
	h.RefreshOpsWindow()
	if got, want := opsLabels(model.JobsOpsWindow), "valley/acorn.md,orchard/bramble.txt,orchard/acorn.txt"; got != want {
		t.Fatalf("all = %s, want %s", got, want)
	}
	model.JobsView.OpsResultHidden = dialog.JobResultAll &^ dialog.JobResultSkipped
	h.RefreshOpsWindow()
	if got := opsLabels(model.JobsOpsWindow); got != "valley/acorn.md" || model.JobsOpsWindow.Total != 1 {
		t.Fatalf("skipped only = %s", got)
	}
	model.JobsView.OpsResultHidden = dialog.JobResultNone
	model.JobsView.OpsFilter.Query = "acrn"
	win := waitOpsWindow(t, h, model, func(w ui.JobsOpsWindow) bool { return !w.Scanning && w.Total > 0 })
	if got := opsLabels(win); got != "valley/acorn.md,orchard/acorn.txt" {
		t.Fatalf("fuzzy = %s", got)
	}
	if len(win.Rows[0].Ranges) == 0 {
		t.Fatal("fuzzy rows carry no match ranges")
	}
	log.Append(oplog.Record{Result: oplog.Done, Label: "thicket/acorn.bin"})
	win = waitOpsWindow(t, h, model, func(w ui.JobsOpsWindow) bool { return !w.Scanning && w.Total == 3 })
	if win.Rows[0].Op.Label != "thicket/acorn.bin" {
		t.Fatalf("rows appended after the scan were not matched: %s", opsLabels(win))
	}
}

func TestRefreshOpsWindowRateLimitsJobActivity(t *testing.T) {
	t.Parallel()
	h, model, _ := newMaximizeTestHandler(t)
	h.config.Jobs.OperationsRefreshIntervalMS = 60_000
	log := selectedOps(t, h)
	log.Append(oplog.Record{Result: oplog.Done, Label: "meadow/thistle.txt"})
	h.RefreshOpsWindow()
	log.Append(oplog.Record{Result: oplog.Done, Label: "meadow/clover.txt"})
	h.RefreshOpsWindow()
	if model.JobsOpsWindow.Total != 1 {
		t.Fatalf("job activity rebuilt the window inside the interval: Total %d", model.JobsOpsWindow.Total)
	}
	if !h.ops.trailing.Armed() {
		t.Fatal("held-back rows armed no trailing wake")
	}
	model.JobsView.OpsResultHidden = dialog.JobResultFailed
	h.RefreshOpsWindow()
	if model.JobsOpsWindow.Total != 2 {
		t.Fatalf("a filter change must rebuild at once: Total %d", model.JobsOpsWindow.Total)
	}
	h.config.Jobs.OperationsRefreshIntervalMS = 0
	log.Append(oplog.Record{Result: oplog.Done, Label: "meadow/sorrel.txt"})
	h.RefreshOpsWindow()
	if model.JobsOpsWindow.Total != 3 {
		t.Fatalf("interval 0 must rebuild every frame: Total %d", model.JobsOpsWindow.Total)
	}
}

func TestRefreshOpsWindowReadsSpilledRowsAsync(t *testing.T) {
	t.Parallel()
	h, model, _ := newMaximizeTestHandler(t)
	log := oplog.New("spill", oplog.Config{MemoryRows: 1000, Session: oplog.NewSession(t.TempDir())})
	t.Cleanup(log.Close)
	for i := range 5000 {
		log.Append(oplog.Record{Result: oplog.Done, Label: fmt.Sprintf("pebble-%04d.txt", i)})
	}
	model.JobsList[model.JobsView.Selected].Ops = log
	h.RefreshOpsWindow()
	if got := model.JobsOpsWindow.Rows[0]; got.Pending || got.Op.Label != "pebble-4999.txt" {
		t.Fatalf("newest row = %+v, want it read from memory", got)
	}
	h.HandleJobsViewKey(tcell.NewEventKey(tcell.KeyEnd, "", tcell.ModNone))
	h.RefreshOpsWindow()
	if win := model.JobsOpsWindow; opsWindowPending(win) || win.Scroll != 0 {
		t.Fatalf("scrolling must keep the shown rows until the spill read lands: %+v", win)
	}
	win := waitOpsWindow(t, h, model, func(w ui.JobsOpsWindow) bool { return w.Scroll > 0 })
	if last := win.Rows[len(win.Rows)-1].Op.Label; last != "pebble-0000.txt" {
		t.Fatalf("bottom row = %q, want the oldest record", last)
	}
}

// spilledOpsHandler is a handler whose selected job's log has rows only in the spill file and
// whose spill reads wait out key_repeat_debounce_ms from now, ms milliseconds.
func spilledOpsHandler(t *testing.T, ms int) (*Handler, *ui.Model, *oplog.Log) {
	t.Helper()
	h, model, _ := newMaximizeTestHandler(t)
	log := oplog.New("spill", oplog.Config{MemoryRows: 1000, Session: oplog.NewSession(t.TempDir())})
	t.Cleanup(log.Close)
	for i := range 5000 {
		log.Append(oplog.Record{Result: oplog.Done, Label: fmt.Sprintf("pebble-%04d.txt", i)})
	}
	model.JobsList[model.JobsView.Selected].Ops = log
	h.host = debounceHost{Host: h.host, ms: ms}
	h.ops.lastFetch = time.Now()
	return h, model, log
}

func TestOpsWindowFirstBuildShowsPendingRows(t *testing.T) {
	t.Parallel()
	h, model, _ := spilledOpsHandler(t, 0)
	model.JobsView.OpsScroll = 4500
	h.RefreshOpsWindow()
	if !opsWindowPending(model.JobsOpsWindow) {
		t.Fatal("with no rows to keep, spilled rows must render pending first")
	}
	waitOpsWindow(t, h, model, func(w ui.JobsOpsWindow) bool { return len(w.Rows) > 0 && !opsWindowPending(w) })
}

// TestOpsSpillReadsFollowKeyRepeatDebounce: a read right after another waits for the debounce
// and its trailing wake, and the scroll position stays anchored on the rows while it waits.
func TestOpsSpillReadsFollowKeyRepeatDebounce(t *testing.T) {
	t.Parallel()
	h, model, log := spilledOpsHandler(t, 60)
	h.RefreshOpsWindow()
	h.ops.lastFetch = time.Now()
	h.HandleJobsViewKey(tcell.NewEventKey(tcell.KeyEnd, "", tcell.ModNone))
	h.RefreshOpsWindow()
	start := model.JobsView.OpsScroll
	if h.ops.fetchRunning {
		t.Fatal("a spill read started inside the debounce")
	}
	if !h.ops.fetchWake.Armed() {
		t.Fatal("no trailing wake armed for the held-back read")
	}
	log.Append(oplog.Record{Result: oplog.Done, Label: "pebble-5000.txt"})
	h.RefreshOpsWindow()
	h.RefreshOpsWindow()
	if got := model.JobsView.OpsScroll; got != start+1 {
		t.Fatalf("scroll = %d, want %d: one new row moves the anchor once", got, start+1)
	}
	win := waitOpsWindow(t, h, model, func(w ui.JobsOpsWindow) bool { return w.Scroll > 0 })
	if last := win.Rows[len(win.Rows)-1].Op.Label; last != "pebble-0000.txt" {
		t.Fatalf("bottom row = %q, want the oldest record", last)
	}
}

func fillOperations(t *testing.T, h *Handler, n int) {
	log := selectedOps(t, h)
	for i := range n {
		log.Append(oplog.Record{Result: oplog.Done, Label: fmt.Sprintf("pebble-%02d.txt", i)})
	}
}

func TestJobsViewOperationsHomeEndScroll(t *testing.T) {
	t.Parallel()
	h, model, _ := newMaximizeTestHandler(t)
	fillOperations(t, h, 60)
	h.HandleJobsViewKey(tcell.NewEventKey(tcell.KeyEnd, "", tcell.ModNone))
	if model.JobsView.OpsScroll == 0 {
		t.Fatal("End did not scroll Operations to the bottom")
	}
	end := model.JobsView.OpsScroll
	h.HandleJobsViewKey(tcell.NewEventKey(tcell.KeyDown, "", tcell.ModNone))
	if model.JobsView.OpsScroll != end {
		t.Fatalf("Down past the bottom moved scroll %d -> %d", end, model.JobsView.OpsScroll)
	}
	h.HandleJobsViewKey(tcell.NewEventKey(tcell.KeyHome, "", tcell.ModNone))
	if model.JobsView.OpsScroll != 0 {
		t.Fatalf("Home left scroll at %d", model.JobsView.OpsScroll)
	}
}

// TestOperationsScrolledViewportStaysWhileRowsArrive: scrolled away from the newest row, new
// records keep the same rows on screen; at the newest edge the pane follows them; leaving the
// pane returns it to the newest row.
func TestOperationsScrolledViewportStaysWhileRowsArrive(t *testing.T) {
	t.Parallel()
	h, model, _ := newMaximizeTestHandler(t)
	fillOperations(t, h, 60)
	h.refreshOpsWindow(true)
	if top := model.JobsOpsWindow.Rows[0].Op.Label; top != "pebble-59.txt" {
		t.Fatalf("top row = %q, want the newest record", top)
	}
	for range 3 {
		h.HandleJobsViewKey(tcell.NewEventKey(tcell.KeyDown, "", tcell.ModNone))
	}
	top := model.JobsOpsWindow.Rows[0].Op.Label
	h.refreshOpsWindow(true)
	if got := model.JobsOpsWindow.Rows[0].Op.Label; got != "pebble-56.txt" {
		t.Fatalf("scrolled top row = %q (before refresh %q), want pebble-56.txt", got, top)
	}
	log := selectedOps(t, h)
	log.Append(oplog.Record{Result: oplog.Done, Label: "pebble-60.txt"})
	log.Append(oplog.Record{Result: oplog.Done, Label: "pebble-61.txt"})
	h.refreshOpsWindow(true)
	if got := model.JobsOpsWindow.Rows[0].Op.Label; got != "pebble-56.txt" || model.JobsView.OpsScroll != 5 {
		t.Fatalf("after appends: top row %q, scroll %d; want pebble-56.txt at 5", got, model.JobsView.OpsScroll)
	}

	h.HandleJobsViewKey(tcell.NewEventKey(tcell.KeyHome, "", tcell.ModNone))
	log.Append(oplog.Record{Result: oplog.Done, Label: "pebble-62.txt"})
	h.refreshOpsWindow(true)
	if got := model.JobsOpsWindow.Rows[0].Op.Label; got != "pebble-62.txt" {
		t.Fatalf("at the newest edge: top row %q, want the new record", got)
	}

	h.HandleJobsViewKey(tcell.NewEventKey(tcell.KeyPgDn, "", tcell.ModNone))
	model.JobsView.FocusPane = 0
	h.refreshOpsWindow(false)
	if model.JobsView.OpsScroll != 0 {
		t.Fatalf("unfocused scroll = %d, want 0", model.JobsView.OpsScroll)
	}
}

// TestOperationsNewestLastKeys: with the newest row at the bottom, Up moves away from it and End
// returns to it.
func TestOperationsNewestLastKeys(t *testing.T) {
	t.Parallel()
	h, model, _ := newMaximizeTestHandler(t)
	model.JobsOpsNewestLast = true
	fillOperations(t, h, 60)
	h.HandleJobsViewKey(tcell.NewEventKey(tcell.KeyUp, "", tcell.ModNone))
	if model.JobsView.OpsScroll != 1 {
		t.Fatalf("Up: scroll = %d, want 1", model.JobsView.OpsScroll)
	}
	h.HandleJobsViewKey(tcell.NewEventKey(tcell.KeyHome, "", tcell.ModNone))
	if model.JobsView.OpsScroll == 1 || model.JobsView.OpsScroll == 0 {
		t.Fatalf("Home: scroll = %d, want the oldest rows", model.JobsView.OpsScroll)
	}
	h.HandleJobsViewKey(tcell.NewEventKey(tcell.KeyEnd, "", tcell.ModNone))
	if model.JobsView.OpsScroll != 0 {
		t.Fatalf("End: scroll = %d, want 0", model.JobsView.OpsScroll)
	}
}

func TestJobsViewOperationsFuzzyFilterKeys(t *testing.T) {
	t.Parallel()
	h, model, _ := newMaximizeTestHandler(t)
	rn := func(r rune) *tcell.EventKey { return tcell.NewEventKey(tcell.KeyRune, string(r), tcell.ModNone) }
	h.HandleJobsViewKey(rn('q')) // q types while the filter is closed too (unbound in [jobs])
	h.HandleJobsViewKey(rn('u'))
	if q := model.JobsView.OpsFilter.Query; q != "qu" {
		t.Fatalf("query = %q, want qu", q)
	}
	h.HandleJobsViewKey(tcell.NewEventKey(tcell.KeyBackspace, "", tcell.ModNone))
	if q := model.JobsView.OpsFilter.Query; q != "q" {
		t.Fatalf("query after Backspace = %q, want q", q)
	}
	h.HandleJobsViewKey(tcell.NewEventKey(tcell.KeyEsc, "", tcell.ModNone))
	if model.JobsView.OpsFilter.Query != "" || model.ViewMode != ui.ViewJobs {
		t.Fatalf("first Esc: query %q, view %v; want the filter cleared and the view open", model.JobsView.OpsFilter.Query, model.ViewMode)
	}
	h.HandleJobsViewKey(tcell.NewEventKey(tcell.KeyEsc, "", tcell.ModNone))
	if model.ViewMode == ui.ViewJobs {
		t.Fatal("second Esc did not close the jobs view")
	}
}

func TestJobsViewTypingOnListPaneDoesNotFilter(t *testing.T) {
	t.Parallel()
	h, model, _ := newMaximizeTestHandler(t)
	model.JobsView.FocusPane = 0
	h.HandleJobsViewKey(tcell.NewEventKey(tcell.KeyRune, "w", tcell.ModNone))
	if model.JobsView.OpsFilter.Query != "" {
		t.Fatalf("query = %q, want typing ignored on the list pane", model.JobsView.OpsFilter.Query)
	}
}

func TestJobsViewResultFilterDialogAndReset(t *testing.T) {
	t.Parallel()
	h, model, _ := newMaximizeTestHandler(t)
	h.HandleJobsViewKey(tcell.NewEventKey(tcell.KeyF3, "", tcell.ModNone))
	if !model.JobsResultFilterDialog.Open || model.JobsResultFilterDialog.Filter != dialog.JobResultAll {
		t.Fatalf("F3 dialog = %+v, want open on All", model.JobsResultFilterDialog)
	}
	h.HandleJobsViewKey(tcell.NewEventKey(tcell.KeyRune, "s", tcell.ModAlt)) // untick Success
	h.ResultFilterDialogOK()
	if model.JobsResultFilterDialog.Open || model.JobsView.OpsResultShown() != dialog.JobResultFailed|dialog.JobResultSkipped {
		t.Fatalf("after OK shown = %v, want Failed + Skipped", model.JobsView.OpsResultShown())
	}
	model.JobsView.OpsFilter.Query = "lantern"
	h.HandleJobsViewKey(tcell.NewEventKey(tcell.KeyF3, "", tcell.ModShift))
	if model.JobsView.OpsResultShown() != dialog.JobResultAll || model.JobsView.OpsFilter.Query != "" {
		t.Fatalf("reset left shown=%v query=%q", model.JobsView.OpsResultShown(), model.JobsView.OpsFilter.Query)
	}
}

func TestJobsViewExpandSourcesFiltersOperations(t *testing.T) {
	t.Parallel()
	h, model, state := newMaximizeTestHandler(t)
	job := &jobs.Job{
		ID:          "multi",
		Type:        jobs.TypeCopy,
		Status:      jobs.StatusFailed,
		Sources:     pathloc.PathsForTest("/harbor/lantern", "/harbor/willow"),
		Destination: pathloc.MustParse("/meadow"),
	}
	state.AddJob(job)
	item := func(src string, source int32) ops.PlanItem {
		return ops.PlanItem{Src: pathloc.MustParse(src), Dst: pathloc.MustParse("/meadow" + src), Source: source}
	}
	job.RecordOperation(item("/harbor/lantern/acorn.txt", 0), ops.ItemDone, "")
	job.RecordOperation(item("/harbor/lantern/bramble.txt", 0), ops.ItemDone, "")
	job.RecordOperation(item("/harbor/willow/clover.txt", 1), ops.ItemFailed, "permission denied")
	h.SyncJobsList()
	idx := slices.IndexFunc(model.JobsList, func(e ui.JobEntry) bool { return e.ID == "multi" })
	model.JobsView.FocusPane = 0
	model.JobsView.Selected = idx

	key := func(k tcell.Key, mod tcell.ModMask) { h.HandleJobsViewKey(tcell.NewEventKey(k, "", mod)) }
	key(tcell.KeyRight, tcell.ModCtrl)
	if !model.JobsView.Expanded["multi"] {
		t.Fatal("jobs.expand did not expand the selected job")
	}
	key(tcell.KeyDown, tcell.ModNone)
	key(tcell.KeyDown, tcell.ModNone)
	if model.JobsView.Selected != idx || model.JobsView.SelectedSource(model.JobsList) != 1 {
		t.Fatalf("cursor = job %d sub %d, want job %d source 1", model.JobsView.Selected, model.JobsView.SelectedSub, idx)
	}
	h.RefreshOpsWindow()
	if got := opsLabels(model.JobsOpsWindow); got != "harbor/willow/clover.txt" {
		t.Fatalf("source 1 operations = %s", got)
	}
	key(tcell.KeyUp, tcell.ModNone)
	h.RefreshOpsWindow()
	if got := opsLabels(model.JobsOpsWindow); got != "harbor/lantern/bramble.txt,harbor/lantern/acorn.txt" {
		t.Fatalf("source 0 operations = %s", got)
	}
	key(tcell.KeyLeft, tcell.ModCtrl)
	if model.JobsView.Expanded["multi"] || model.JobsView.SelectedSub != 0 || model.JobsView.Selected != idx {
		t.Fatalf("jobs.collapse left expanded=%v sub=%d job=%d", model.JobsView.Expanded["multi"], model.JobsView.SelectedSub, model.JobsView.Selected)
	}
	h.RefreshOpsWindow()
	if model.JobsOpsWindow.Total != 3 {
		t.Fatalf("job row operations = %d rows, want all 3", model.JobsOpsWindow.Total)
	}
	if model.ViewMode != ui.ViewJobs {
		t.Fatal("jobs.collapse must not close the view")
	}
}

// TestJobsListCopiesSourceDataOnlyWhenExpanded: list sync skips per-source data of collapsed
// jobs, and expanding fetches it at once.
func TestJobsListCopiesSourceDataOnlyWhenExpanded(t *testing.T) {
	t.Parallel()
	h, model, state := newMaximizeTestHandler(t)
	state.AddJob(&jobs.Job{
		ID:          "thicket",
		Type:        jobs.TypeCopy,
		Status:      jobs.StatusQueued,
		Sources:     pathloc.PathsForTest("/harbor/lantern", "/harbor/willow"),
		Destination: pathloc.MustParse("/meadow"),
	})
	h.SyncJobsList()
	idx := slices.IndexFunc(model.JobsList, func(e ui.JobEntry) bool { return e.ID == "thicket" })
	if e := model.JobsList[idx]; e.SourceStats != nil || e.SourcePhases != nil {
		t.Fatalf("collapsed entry carries source data: %+v %+v", e.SourceStats, e.SourcePhases)
	}
	model.JobsView.FocusPane, model.JobsView.Selected = 0, idx
	h.HandleJobsViewKey(tcell.NewEventKey(tcell.KeyRight, "", tcell.ModCtrl))
	if e := model.JobsList[idx]; len(e.SourceStats) != 2 || len(e.SourcePhases) != 2 {
		t.Fatalf("expanded entry source data: %+v %+v", e.SourceStats, e.SourcePhases)
	}
}

// TestJobsAltArrowsDoNothing: Alt+Left/Right are history keys, which jobs do not have.
func TestJobsAltArrowsDoNothing(t *testing.T) {
	t.Parallel()
	h, model, state := newMaximizeTestHandler(t)
	state.AddJob(&jobs.Job{
		ID:          "thicket",
		Type:        jobs.TypeCopy,
		Status:      jobs.StatusQueued,
		Sources:     pathloc.PathsForTest("/harbor/lantern", "/harbor/willow"),
		Destination: pathloc.MustParse("/meadow"),
	})
	h.SyncJobsList()
	idx := slices.IndexFunc(model.JobsList, func(e ui.JobEntry) bool { return e.ID == "thicket" })
	model.JobsView.FocusPane, model.JobsView.Selected = 0, idx
	view := model.ViewMode
	for _, k := range []tcell.Key{tcell.KeyRight, tcell.KeyLeft} {
		h.HandleJobsViewKey(tcell.NewEventKey(k, "", tcell.ModAlt))
	}
	if model.JobsView.Expanded["thicket"] || model.ViewMode != view {
		t.Fatalf("Alt arrows acted: expanded=%v view=%v", model.JobsView.Expanded["thicket"], model.ViewMode)
	}
	order, _ := h.jobsPaneLayout()
	model.JobsView.FocusPane = slices.Index(order, ui.JobsPaneOperations)
	model.JobsView.Maximized = true
	h.HandleJobsViewKey(tcell.NewEventKey(tcell.KeyLeft, "", tcell.ModAlt))
	if !model.JobsView.Maximized {
		t.Fatal("Alt+Left restored the maximized pane")
	}
}

func TestProgressMovesPathMarksToActiveSource(t *testing.T) {
	t.Parallel()
	h, model, state := newMaximizeTestHandler(t)
	h.closeJobsView()
	job := &jobs.Job{
		ID:          "walnut",
		Type:        jobs.TypeCopy,
		Status:      jobs.StatusRunning,
		Sources:     pathloc.PathsForTest("/harbor/lantern", "/harbor/willow"),
		Destination: pathloc.MustParse("/meadow"),
		DestIsDir:   true,
	}
	state.AddJob(job)
	job.StartSource(0)
	h.SyncJobPathMarks()
	i := slices.IndexFunc(model.JobPathMarks, func(m ui.JobPathMark) bool { return m.ID == "walnut" })
	before := model.JobPathMarks[i]
	if before.ActiveSource != 0 {
		t.Fatalf("synced ActiveSource = %d, want 0", before.ActiveSource)
	}
	if ok, _ := ui.PanelInsideJobWriteTree("/meadow/willow", model.JobPathMarks); ok {
		t.Fatal("a pending source's destination counts as written")
	}

	job.StartSource(1)
	h.applyJobEventBatch([]jobs.Event{{Type: jobs.EventProgress, JobID: "walnut", Status: jobs.StatusRunning, CurrentPath: "/harbor/willow/clover.txt"}})
	after := model.JobPathMarks[i]
	if after.ActiveSource != 1 || after.SourcePhases[0] != jobs.SourceFinished {
		t.Fatalf("mark after progress = active %d phases %v", after.ActiveSource, after.SourcePhases)
	}
	if ok, _ := ui.PanelInsideJobWriteTree("/meadow/willow", model.JobPathMarks); !ok {
		t.Fatal("the active source's destination is not a write tree after the move")
	}
	if ok, _ := ui.PanelInsideJobWriteTree("/meadow/lantern", model.JobPathMarks); ok {
		t.Fatal("the finished source's destination still counts as written")
	}
}

func TestJobsViewCtrlSpaceTogglesOperationsAtBottom(t *testing.T) {
	t.Parallel()
	h, model, _ := newMaximizeTestHandler(t)
	_, side := h.jobsPaneLayout()
	ctrlSpace := tcell.NewEventKey(tcell.KeyRune, " ", tcell.ModCtrl)
	h.HandleJobsViewKey(ctrlSpace)
	if !model.JobsOpsBottom {
		t.Fatal("Ctrl-Space did not move Operations to the bottom")
	}
	order, rects := h.jobsPaneLayout()
	ops := rects[ui.JobsPaneOperations]
	if ops.Width != 100 || ops.X != 0 {
		t.Fatalf("bottom Operations = %+v, want full width", ops)
	}
	if detail := rects[ui.JobsPaneDetail]; ops.Y != detail.Y+detail.Height {
		t.Fatalf("Operations %+v not under Details %+v", ops, detail)
	}
	if order[model.JobsView.FocusPane] != ui.JobsPaneOperations {
		t.Fatal("toggle moved focus off Operations")
	}
	h.HandleJobsViewKey(ctrlSpace)
	if _, back := h.jobsPaneLayout(); model.JobsOpsBottom || back[ui.JobsPaneOperations] != side[ui.JobsPaneOperations] {
		t.Fatal("second Ctrl-Space did not restore the side layout")
	}
}

type copyRecordHost struct {
	jobsHostStub
	copied *[]string
}

func (c copyRecordHost) CopyToClipboard(text, _ string) { *c.copied = append(*c.copied, text) }

func TestJobsMessagesPaneCursorAndCopy(t *testing.T) {
	t.Parallel()
	h, model, _ := newMaximizeTestHandler(t)
	var copied []string
	h.host = copyRecordHost{jobsHostStub{}, &copied}
	warns := []string{"orchard one", "meadow two", "lantern three", "thistle four", "quill five", "ember six", "harbor seven", "willow eight"}
	model.JobsList[0].Warnings = warns
	order, rects := h.jobsPaneLayout()
	fp := slices.Index(order, ui.JobsPaneMessages)
	if fp < 0 {
		t.Fatalf("no Messages pane in order %v", order)
	}
	model.JobsView.FocusPane = fp
	contentH := ui.JobsPanelContentRows(rects[ui.JobsPaneMessages])
	if contentH >= len(warns) {
		t.Skipf("pane shows all %d warnings; cannot test scroll", len(warns))
	}
	key := func(k tcell.Key) { h.HandleJobsViewKey(tcell.NewEventKey(k, "", tcell.ModNone)) }
	key(tcell.KeyUp)
	if model.JobsView.MessagesSelected != 0 {
		t.Fatalf("Up at top moved to %d", model.JobsView.MessagesSelected)
	}
	key(tcell.KeyEnd)
	if got := model.JobsView.MessagesSelected; got != len(warns)-1 {
		t.Fatalf("End selected %d", got)
	}
	if st := model.JobsView; st.MessagesScroll > st.MessagesSelected || st.MessagesSelected >= st.MessagesScroll+contentH {
		t.Fatalf("cursor %d outside scroll window %d+%d", st.MessagesSelected, st.MessagesScroll, contentH)
	}
	key(tcell.KeyDown)
	if model.JobsView.MessagesSelected != len(warns)-1 {
		t.Fatal("Down past end did not clamp")
	}
	key(tcell.KeyHome)
	key(tcell.KeyDown)
	h.TryDispatch(keymap.ActionJobsCopyMessage)
	if len(copied) != 1 || copied[0] != warns[1] {
		t.Fatalf("copied %q, want %q", copied, warns[1])
	}
}

func TestSelectedJobActionsFollowJobState(t *testing.T) {
	t.Parallel()
	h, model, state := newMaximizeTestHandler(t)
	state.Queue().RemoveFinished() // the fixture's failed job; only "first" and "second" stay queued
	for _, id := range []string{"first", "second"} {
		state.AddJob(&jobs.Job{ID: id, Type: jobs.TypeMove, Status: jobs.StatusQueued, Sources: pathloc.PathsForTest("/" + id), Destination: pathloc.MustParse("/harbor")})
	}
	model.JobsList = []ui.JobEntry{
		{ID: "first", Type: string(jobs.TypeMove), Status: string(jobs.StatusQueued)},
		{ID: "second", Type: string(jobs.TypeMove), Status: string(jobs.StatusPaused)},
		{ID: "run", Type: string(jobs.TypeCopy), Status: string(jobs.StatusRunning)},
		{ID: "stopping", Type: string(jobs.TypeCopy), Status: string(jobs.StatusRunning), SoftStop: true},
		{ID: "task", Type: string(jobs.TypeTask), Status: string(jobs.StatusRunning)},
		{ID: "canceling", Type: string(jobs.TypeCopy), Status: string(jobs.StatusCanceling)},
		{ID: "done", Type: string(jobs.TypeCopy), Status: string(jobs.StatusCompleted), Undo: jobs.UndoAvailable},
		{ID: "failed", Type: string(jobs.TypeCopy), Status: string(jobs.StatusFailed)},
		{ID: "renamed", Type: string(jobs.TypeRename), Status: string(jobs.StatusCompleted), Undo: "undone"},
	}
	tests := []struct {
		row  int
		want menu.JobActions
	}{
		{0, menu.JobActions{Cancel: true, Pause: true, MoveDown: true}},
		{1, menu.JobActions{Cancel: true, Resume: true, MoveUp: true}},
		{2, menu.JobActions{Cancel: true, SoftStop: true}},
		{3, menu.JobActions{Cancel: true}},
		{4, menu.JobActions{Cancel: true}},
		{5, menu.JobActions{}},
		{6, menu.JobActions{Undo: true}},
		{7, menu.JobActions{Retry: true}},
		{8, menu.JobActions{}},
	}
	for _, tc := range tests {
		model.JobsView.Selected = tc.row
		got := h.SelectedJobActions()
		tc.want.Clear = true
		if got != tc.want {
			t.Errorf("%s: SelectedJobActions = %+v, want %+v", model.JobsList[tc.row].ID, got, tc.want)
		}
	}
}

func TestJobsViewEnterMaximizesMessagesPane(t *testing.T) {
	t.Parallel()
	h, model, _ := newMaximizeTestHandler(t)
	long := strings.Repeat("orchard meadow lantern thistle ", 20)
	warns := []string{"quill one", long, "ember three", long, "harbor five", "willow six"}
	model.JobsList[0].Warnings = warns
	order, _ := h.jobsPaneLayout()
	fp := slices.Index(order, ui.JobsPaneMessages)
	if fp < 0 {
		t.Fatalf("no Messages pane in order %v", order)
	}
	model.JobsView.FocusPane = fp
	key := func(k tcell.Key) { h.HandleJobsViewKey(tcell.NewEventKey(k, "", tcell.ModNone)) }
	key(tcell.KeyEnter)
	if !model.JobsView.Maximized {
		t.Fatal("Enter on Messages pane did not maximize")
	}
	key(tcell.KeyEnd)
	if got := model.JobsView.MessagesSelected; got != len(warns)-1 {
		t.Fatalf("End selected %d", got)
	}
	width, height := h.screen.Size()
	rect := ui.JobsMaximizedRect(h.host.LayoutForTerminalSize(width, height))
	if st := model.JobsView; st.MessagesScroll != ui.JobsMessagesWrappedScroll(warns, rect, st.MessagesScroll, st.MessagesSelected) {
		t.Fatalf("scroll %d does not keep the selected message visible", st.MessagesScroll)
	}
	h.HandleJobsViewKey(tcell.NewEventKey(tcell.KeyRune, "q", tcell.ModNone))
	if !model.JobsView.Maximized || model.JobsView.OpsFilter.Query != "" {
		t.Fatal("a rune in the maximized Messages pane must be swallowed")
	}
	key(tcell.KeyEsc)
	if model.JobsView.Maximized || model.ViewMode != ui.ViewJobs {
		t.Fatal("Esc did not restore the Messages pane")
	}
}

func TestJobsOutputPaneScrollAndMaximize(t *testing.T) {
	t.Parallel()
	h, model, _ := newMaximizeTestHandler(t)
	var out cmdrun.CappedWriter
	out.SetMaxIfZero(cmdrun.MaxStreamBytes)
	model.JobsList[0].Output = &out
	if order, _ := h.jobsPaneLayout(); slices.Contains(order, ui.JobsPaneOutput) {
		t.Fatalf("empty Output pane in order %v", order)
	}
	for i := 0; i < 60; i++ {
		_, _ = fmt.Fprintf(&out, "thistle %d\n", i)
	}
	order, rects := h.jobsPaneLayout()
	fp := slices.Index(order, ui.JobsPaneOutput)
	if fp < 0 {
		t.Fatalf("no Output pane in order %v", order)
	}
	if fp != slices.Index(order, ui.JobsPaneOperations)-1 {
		t.Fatalf("Output not just before Operations: %v", order)
	}
	model.JobsView.FocusPane = fp
	contentH := ui.JobsPanelContentRows(rects[ui.JobsPaneOutput])
	maxScroll := 60 - contentH
	key := func(k tcell.Key) { h.HandleJobsViewKey(tcell.NewEventKey(k, "", tcell.ModNone)) }
	key(tcell.KeyDown)
	if model.JobsView.OutputScroll != 0 {
		t.Fatalf("Down at the newest line scrolled to %d", model.JobsView.OutputScroll)
	}
	key(tcell.KeyUp)
	if model.JobsView.OutputScroll != 1 {
		t.Fatalf("Up scrolled to %d, want 1", model.JobsView.OutputScroll)
	}
	key(tcell.KeyHome)
	if model.JobsView.OutputScroll != maxScroll {
		t.Fatalf("Home scrolled to %d, want %d", model.JobsView.OutputScroll, maxScroll)
	}
	key(tcell.KeyUp)
	if model.JobsView.OutputScroll != maxScroll {
		t.Fatalf("Up past the oldest line scrolled to %d", model.JobsView.OutputScroll)
	}
	key(tcell.KeyEnd)
	if model.JobsView.OutputScroll != 0 {
		t.Fatalf("End scrolled to %d, want 0", model.JobsView.OutputScroll)
	}

	h.TryDispatch(keymap.ActionJobsMaximizePane)
	if !model.JobsView.Maximized {
		t.Fatal("maximize did not take the Output pane")
	}
	key(tcell.KeyHome)
	if got := model.JobsView.OutputScroll; got <= 0 || got >= maxScroll {
		t.Fatalf("maximized Home scrolled to %d, want less than the split pane's %d (a taller pane shows more lines)", got, maxScroll)
	}
	key(tcell.KeyEsc)
	if model.JobsView.Maximized {
		t.Fatal("Esc did not restore the layout")
	}
}

func TestRefreshOutputPollsOnlyWhileJobRuns(t *testing.T) {
	t.Parallel()
	h, model, _ := newMaximizeTestHandler(t)
	var out cmdrun.CappedWriter
	out.SetMaxIfZero(cmdrun.MaxStreamBytes)
	_, _ = out.Write([]byte("willow\n"))
	model.JobsList[0].Output = &out
	model.JobsList[0].Status = string(jobs.StatusRunning)
	h.RefreshOutput()
	if !h.output.d.Armed() {
		t.Fatal("no repaint poll for a running job with output")
	}
	if got := h.output.seen.Load(); got != int64(out.Written()) {
		t.Fatalf("seen = %d, want %d", got, out.Written())
	}
	model.JobsList[0].Status = string(jobs.StatusCompleted)
	h.RefreshOutput()
	if h.output.d.Armed() {
		t.Fatal("repaint poll kept running for a finished job")
	}
	model.JobsList[0].Status = string(jobs.StatusRunning)
	h.RefreshOutput()
	model.ViewMode = ui.ViewBrowser
	h.RefreshOutput()
	if h.output.d.Armed() || h.output.w.Load() != nil {
		t.Fatal("repaint poll survived leaving the jobs view")
	}
}
