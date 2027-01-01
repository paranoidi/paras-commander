package app

import (
	"time"

	"github.com/paranoidi/paras-commander/internal/diskusage"
	"github.com/paranoidi/paras-commander/internal/fsvol"
	"github.com/paranoidi/paras-commander/internal/jobs"
	"github.com/paranoidi/paras-commander/internal/pathloc"
	"github.com/paranoidi/paras-commander/internal/tcellshim"
	"github.com/paranoidi/paras-commander/internal/ui"
)

// volumeSpaceRefreshPayload delivers async statfs results to the main loop.
type volumeSpaceRefreshPayload struct {
	PanelID int
	Path    string
	Avail   uint64
	Total   uint64
	OK      bool
}

type volumeSpaceKey struct{ panelID int }

// SupersedeKey lets a newer statfs result of the panel replace this one in the screen's overflow.
func (p volumeSpaceRefreshPayload) SupersedeKey() any { return volumeSpaceKey{p.PanelID} }

// pathVolumeContendsWithActiveJob reports whether path sits on the same volume as an
// unfinished job source or destination (typical NAS during copy). Job volume devices
// are cached on the job at enqueue (jobs.Job.VolumeDevs), so this stats only the query
// path — never the job's own paths on the mount the job is saturating — and only once,
// when at least one unfinished job has cached devices. It runs on the UI goroutine, on
// background workers and on the disk-usage worker (diskusage.Engine.SetVolumeContention).
func (a *App) pathVolumeContendsWithActiveJob(path string) bool {
	return a.pathVolumeContends(path, func(*jobs.Job) bool { return true })
}

// pathVolumeContendsWithWorkingJob is pathVolumeContendsWithActiveJob ignoring jobs that do no I/O
// now: a queued or paused one can stay that way for hours.
func (a *App) pathVolumeContendsWithWorkingJob(path string) bool {
	return a.pathVolumeContends(path, jobWorking)
}

// pathVolumeContendsWithTransfer is pathVolumeContendsWithWorkingJob ignoring task jobs (a
// fileindex scan, prune or hash) too: a panel re-list is one readdir, so a scan of the volume must
// not freeze the listing until it ends (files created meanwhile would not show).
func (a *App) pathVolumeContendsWithTransfer(path string) bool {
	return a.pathVolumeContends(path, func(j *jobs.Job) bool { return jobWorking(j) && j.Type != jobs.TypeTask })
}

func jobWorking(j *jobs.Job) bool { return j.Status.IsActive() }

// pathVolumeContends reports whether an unfinished job that counts shares path's volume.
func (a *App) pathVolumeContends(path string, counts func(*jobs.Job) bool) bool {
	if !a.jobState.HasUnfinishedWork() {
		return false
	}
	path = pathloc.Clean(path)
	if path == "" || path == "." {
		return false
	}
	var dev uint64
	devOK := false
	for _, job := range a.jobState.AllJobs() {
		if job.Status.IsFinished() || len(job.VolumeDevs) == 0 || !counts(job) {
			continue
		}
		if !devOK {
			if dev, devOK = diskusage.PathDevice(path); !devOK {
				return false
			}
		}
		if job.HasVolumeDev(dev) {
			return true
		}
	}
	return false
}

func (a *App) requestVolumeSpaceRefreshAsync(panelID int) {
	p := a.panelByID(panelID)
	if p == nil {
		return
	}
	path := pathloc.Clean(p.PathString())
	if path == "" || path == "." {
		return
	}
	if panelID < 0 || panelID > ui.SecondaryPanel {
		return
	}
	inst := a.panelInst(panelID) // captured: the goroutine below never touches the registry
	if !inst.volumeRefreshInFlight.CompareAndSwap(false, true) {
		return
	}
	go func(panelID int, path string) {
		// Contention suppression stats the panel path; on a mount saturated by a copy
		// that stat can block for seconds, so it runs here with the statfs, off the UI thread.
		if a.pathVolumeContendsWithActiveJob(path) {
			inst.volumeRefreshInFlight.Store(false)
			return
		}
		avail, total, ok := fsvol.VolumeBytes(path)
		inst.volumeRefreshInFlight.Store(false)
		_ = tcellshim.Wake(a.screen, volumeSpaceRefreshPayload{
			PanelID: panelID,
			Path:    path,
			Avail:   avail,
			Total:   total,
			OK:      ok,
		})
	}(panelID, path)
}

func (a *App) requestBothPanelsVolumeSpaceRefreshAsync() {
	a.requestVolumeSpaceRefreshAsync(ui.PrimaryPanel)
	a.requestVolumeSpaceRefreshAsync(ui.SecondaryPanel)
}

// applyVolumeSpaceRefresh merges async statfs into panel state. It returns true when
// displayed free-space values changed (caller may repaint).
func (a *App) applyVolumeSpaceRefresh(d volumeSpaceRefreshPayload) bool {
	p := a.panelByID(d.PanelID)
	if p == nil {
		return false
	}
	if pathloc.Clean(p.PathString()) != pathloc.Clean(d.Path) {
		return false
	}
	if p.VolumeSpaceOK == d.OK && p.VolumeAvailBytes == d.Avail && p.VolumeTotalBytes == d.Total {
		return false
	}
	p.VolumeSpaceOK = d.OK
	p.VolumeAvailBytes = d.Avail
	p.VolumeTotalBytes = d.Total
	return true
}

func (a *App) runVolumeSpaceTicker(interval time.Duration, stop <-chan struct{}) {
	if interval <= 0 {
		return
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-stop:
			return
		case <-ticker.C:
			if !a.jobState.HasUnfinishedWork() {
				continue
			}
			// Avoid periodic statfs + EventInterrupt while browsing during copy unless the user
			// opted into progress-driven refresh (same mount contention as copy I/O).
			if a.model.ViewMode != ui.ViewJobs && !a.config.Jobs.FreeSpaceOnProgressWake {
				continue
			}
			a.requestBothPanelsVolumeSpaceRefreshAsync()
		}
	}
}
