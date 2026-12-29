package preview

import (
	"errors"
	"fmt"
	"os/exec"

	"github.com/paranoidi/paras-commander/internal/pathloc"
	"github.com/paranoidi/paras-commander/internal/preview/prefetch"
	"github.com/paranoidi/paras-commander/internal/tcellshim"
	"github.com/paranoidi/paras-commander/internal/ui"
	"github.com/paranoidi/paras-commander/internal/ui/dialog"
	"github.com/paranoidi/paras-commander/internal/ui/dialog/dlg"
	"github.com/paranoidi/paras-commander/internal/videothumbs"
)

const videoThumbsTitle = "Video thumbnails"

// VideoThumbsScanPayload says that the scan of the video thumbnails dialog has new counts.
type VideoThumbsScanPayload struct{}

// OpenVideoThumbsDialog scans the active panel's selection, else its directory, for videos and
// opens the dialog that shows what it finds and asks before generating their thumbnails.
func (h *Handler) OpenVideoThumbsDialog() {
	cfg := h.host.Config().Preview
	p := h.host.FocusedPanel()
	if !p.Path.IsLocal() {
		h.host.SetTransientMessage("Video thumbnails are generated for local paths only", ui.MessageUrgencyWarn)
		return
	}
	if !cfg.Images || !cfg.Prefetch {
		h.host.SetTransientMessage("Video thumbnails need images and prefetch enabled in [preview]", ui.MessageUrgencyWarn)
		return
	}
	for _, tool := range []string{"ffmpeg", "ffprobe"} {
		if _, err := exec.LookPath(tool); err != nil {
			h.host.SetErrorMessage(videoThumbsTitle, errors.New(tool+" not found (install ffmpeg)"))
			return
		}
	}

	// Explicit selections only; never the cursor entry.
	targets := []string{p.PathString()}
	target := p.PathString()
	if len(p.SelectedPaths) > 0 {
		targets = h.host.FocusedPanelSources()
		target = fmt.Sprintf("%d selected", len(targets))
	}
	var dirs []string
	for _, t := range targets {
		loc, err := pathloc.Parse(t)
		if err != nil || !loc.IsLocal() {
			continue // an index-only row: nothing on disk
		}
		dirs = append(dirs, loc.String())
	}
	if len(dirs) == 0 {
		h.host.SetTransientMessage("Video thumbnails are generated for local paths only", ui.MessageUrgencyWarn)
		return
	}

	h.CancelVideoThumbs()
	scan := videothumbs.StartScan(h.ctx, prefetch.NewVideoStore(prefetchEngineConfig(cfg)), dirs, videothumbs.Options{
		ShowHidden: p.ShowHidden,
		Gitignore:  p.Gitignore,
		Notify:     func() { _ = tcellshim.Wake(h.screen, VideoThumbsScanPayload{}) },
	})
	h.videoThumbs = scan
	h.model.VideoThumbsDialog = dialog.VideoThumbsDialogState{
		Open: true, Focus: dialog.VideoThumbsGenerate, Target: target, Counts: scan.Counts(),
	}
}

// HandleVideoThumbsScan shows the running scan's latest counts in the dialog. It returns true when a
// repaint is needed: a scan taken over by its job keeps reporting with no dialog to show it.
func (h *Handler) HandleVideoThumbsScan() bool {
	if h.videoThumbs == nil {
		return false
	}
	h.model.VideoThumbsDialog.Counts = h.videoThumbs.Counts()
	return true
}

// AnswerVideoThumbs closes the dialog and, on Generate, queues the job; it takes over a scan that
// is still running.
func (h *Handler) AnswerVideoThumbs(id dlg.ID) {
	scan := h.videoThumbs
	if id != dialog.VideoThumbsGenerate || scan == nil {
		h.CancelVideoThumbs()
		return
	}
	if c := scan.Counts(); c.Done && c.Missing() == 0 {
		h.CancelVideoThumbs()
		h.host.SetTransientMessage("No thumbnails to generate", ui.MessageUrgencyInfo)
		return
	}
	title := videoThumbsTitle + ": " + h.model.VideoThumbsDialog.Target
	h.videoThumbs = nil
	h.model.VideoThumbsDialog = dialog.VideoThumbsDialogState{}
	// No sources: a task job's sources are painted as rows being scanned into the fileindex.
	h.host.AddTaskJob(scan.Task(title), nil)
	h.host.FocusedPanel().ClearSelection()
}

// CancelVideoThumbs closes the dialog and stops its scan.
func (h *Handler) CancelVideoThumbs() {
	if h.videoThumbs != nil {
		h.videoThumbs.Cancel()
		h.videoThumbs = nil
	}
	h.model.VideoThumbsDialog = dialog.VideoThumbsDialogState{}
}
