package jobs

import (
	"sync/atomic"
	"time"

	"github.com/gdamore/tcell/v3"
	"github.com/paranoidi/paras-commander/internal/cmdrun"
	"github.com/paranoidi/paras-commander/internal/jobs"
	"github.com/paranoidi/paras-commander/internal/sched"
	"github.com/paranoidi/paras-commander/internal/ui"
)

// outputMinPoll bounds how often a running job's Output buffer is polled when
// [jobs].operations_refresh_interval_ms is 0 (every frame).
const outputMinPoll = 20 * time.Millisecond

// outputWatch repaints the jobs view when the selected running job's Output grows: tool output
// emits no job event, so a timer polls the buffer's Written count and posts a wake when it
// moved since the last frame.
type outputWatch struct {
	d sched.Debouncer
	// w is the buffer being watched (nil: none); seen is its Written count at the last frame.
	// Both are read by the timer goroutine.
	w    atomic.Pointer[cmdrun.CappedWriter]
	seen atomic.Int64
	// lines is the buffer's line count at the last frame (UI thread only), the base for keeping a
	// scrolled viewport on its lines.
	lines int
}

// RefreshOutput prepares the Output pane's scroll for the selected job and keeps the repaint
// poll running while that job does. It runs on the UI thread every frame while the jobs view is
// open. An unfocused pane follows the newest line; a focused one scrolled away from it stays on
// the same lines as new ones arrive.
func (h *Handler) RefreshOutput() {
	if h.model.ViewMode != ui.ViewJobs {
		h.stopOutputWatch()
		return
	}
	st := &h.model.JobsView
	if !h.outputFocused() {
		st.OutputScroll = 0
	}
	sel := h.selectedJobEntry()
	w := sel.Output
	o := &h.output
	if w == nil {
		h.stopOutputWatch()
		return
	}
	total := len(ui.JobsOutputLines(w))
	if o.w.Load() == w && st.OutputScroll > 0 {
		st.OutputScroll += total - o.lines
	}
	st.OutputScroll = max(0, min(st.OutputScroll, ui.JobsOutputMaxScroll(total, h.outputContentRows())))
	o.lines = total
	o.seen.Store(int64(w.Written()))
	o.w.Store(w)
	if jobs.Status(sel.Status).IsFinished() {
		o.d.Invalidate()
		return
	}
	if !o.d.Armed() {
		interval := max(time.Duration(h.config.Jobs.OperationsRefreshIntervalMS)*time.Millisecond, outputMinPoll)
		o.d.Arm(interval, func() { h.pollOutput(w, interval) })
	}
}

// pollOutput runs on a timer goroutine: it wakes the UI when w grew since the last frame,
// otherwise it polls again, for as long as w is the watched buffer.
func (h *Handler) pollOutput(w *cmdrun.CappedWriter, interval time.Duration) {
	o := &h.output
	if o.w.Load() != w {
		return
	}
	if int64(w.Written()) != o.seen.Load() {
		h.postOpsWake()
		return
	}
	o.d.Arm(interval, func() { h.pollOutput(w, interval) })
}

// stopOutputWatch ends the repaint poll (jobs view left, or no output to watch).
func (h *Handler) stopOutputWatch() {
	o := &h.output
	o.w.Store(nil)
	o.d.Invalidate()
	o.lines = 0
}

// scrollOutput applies a scroll key to the Output pane (contentRows rows tall). OutputScroll
// counts up from the newest line, so Up moves away from it and End returns to it.
func (h *Handler) scrollOutput(key tcell.Key, contentRows int) {
	total := len(ui.JobsOutputLines(h.selectedJobEntry().Output))
	scrollPane(opsNewestLastKey(key), &h.model.JobsView.OutputScroll, ui.JobsOutputMaxScroll(total, contentRows))
}

// outputFocused reports whether the Output pane has focus.
func (h *Handler) outputFocused() bool {
	order, _ := h.jobsPaneLayout()
	fp := h.model.JobsView.FocusPane
	return fp >= 0 && fp < len(order) && order[fp] == ui.JobsPaneOutput
}

// outputContentRows is how many lines the Output pane shows: the maximized pane's or the split
// pane's content height.
func (h *Handler) outputContentRows() int {
	if h.model.JobsView.Maximized && h.outputFocused() {
		width, height := h.screen.Size()
		return ui.JobsPanelContentRows(ui.JobsMaximizedRect(h.host.LayoutForTerminalSize(width, height)))
	}
	_, rects := h.jobsPaneLayout()
	return ui.JobsPanelContentRows(rects[ui.JobsPaneOutput])
}
