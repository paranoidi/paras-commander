package jobs

import (
	"time"

	"github.com/paranoidi/paras-commander/internal/jobs"
	"github.com/paranoidi/paras-commander/internal/ui"
)

// menuBarStripGroupOrder is the fixed display order for menu-bar job status groups.
var menuBarStripGroupOrder = []string{
	string(jobs.StatusScanning),
	string(jobs.StatusCompleted),
	string(jobs.StatusFailed),
	string(jobs.StatusQueued),
	string(jobs.StatusWaitingDecision),
	string(jobs.StatusPaused),
	string(jobs.StatusRunning),
	string(jobs.StatusCanceling),
}

// menuBarJobGroups folds per-job statuses into ordered (status, count) groups, dropping
// canceled jobs entirely and hiding zero-count groups.
func menuBarJobGroups(statuses []string) []ui.MenuBarJobGroup {
	counts := make(map[string]int, len(statuses))
	for _, st := range statuses {
		if st == string(jobs.StatusCanceled) {
			continue
		}
		counts[st]++
	}
	groups := make([]ui.MenuBarJobGroup, 0, len(menuBarStripGroupOrder))
	for _, st := range menuBarStripGroupOrder {
		if c := counts[st]; c > 0 {
			groups = append(groups, ui.MenuBarJobGroup{Status: st, Count: c})
		}
	}
	return groups
}

// MenuBarStripSnapshot builds menu-bar job progress data from current job state. The speed and ETA
// texts are sampled only after PollEvents applied events: light-bar frames repaint far more often.
func (h *Handler) MenuBarStripSnapshot() ui.MenuBarJobsStrip {
	var strip ui.MenuBarJobsStrip
	strip.Groups = menuBarJobGroups(h.state.MenuBarStripStatuses())
	all := h.state.AllJobs()
	prog := liveProgressJob(all)
	if prog == nil {
		for _, j := range all {
			if j == nil {
				continue
			}
			if j.Status == jobs.StatusPaused && jobHasProgressTotals(j) {
				prog = j
				break
			}
		}
	}
	if prog != nil {
		if f, ok := jobProgressFraction(prog); ok {
			strip.ProgressFrac = f
			strip.HasProgress = true
			// Provisional totals keep growing: the fraction is meaningless.
			strip.ProgressIndeterminate = prog.SizeProvisional()
		}
		// A move removing its copied sources keeps its fraction and speed slot: only the light
		// bar's colours change, so the bar does not jump.
		strip.Deleting = prog.Type == jobs.TypeDelete
		strip.Removing = prog.RemovingSources
		running := prog.Status == jobs.StatusRunning
		now := time.Now()
		strip.ETASlot = running
		if running && h.menuBarRatesStale {
			strip.ETA = jobs.QueueETA(all, now)
		}
		strip.SpeedSlot = running && prog.Type != jobs.TypeDelete && prog.Type != jobs.TypeTask
		if strip.SpeedSlot && h.menuBarRatesStale {
			bps := jobs.EffectiveDisplayThroughputBPS(prog.Status, prog.StartedAt, now, prog.DoneBytes, prog.DisplaySpeedBPS)
			if bps > 0 {
				strip.Speed = jobs.FormatThroughputWhole(bps)
			}
		}
	}
	if prog == nil {
		for _, j := range all {
			if j != nil && j.Status == jobs.StatusScanning {
				strip.HasProgress = true
				strip.ProgressIndeterminate = true
				break
			}
		}
	}
	if h.menuBarRatesStale {
		h.menuBarSpeed, h.menuBarETA = strip.Speed, strip.ETA
		h.menuBarRatesStale = false
	}
	strip.Speed, strip.ETA = h.menuBarSpeed, h.menuBarETA
	return strip
}

// liveProgressJob is the job whose progress is current: a running or canceling one, else one waiting
// for an answer with known totals.
func liveProgressJob(all []*jobs.Job) *jobs.Job {
	var waiting *jobs.Job
	for _, j := range all {
		if j == nil {
			continue
		}
		if j.Status == jobs.StatusRunning || j.Status == jobs.StatusCanceling {
			return j
		}
		if waiting == nil && j.Status == jobs.StatusWaitingDecision && jobHasProgressTotals(j) {
			waiting = j
		}
	}
	return waiting
}

func jobHasProgressTotals(j *jobs.Job) bool {
	return j != nil && (j.TotalBytes > 0 || j.TotalFiles > 0)
}

func jobProgressFraction(j *jobs.Job) (float64, bool) {
	if j == nil {
		return 0, false
	}
	if j.TotalBytes > 0 {
		return float64(j.DoneBytes) / float64(j.TotalBytes), true
	}
	if j.TotalFiles > 0 {
		return float64(j.DoneFiles) / float64(j.TotalFiles), true
	}
	return 0, false
}
