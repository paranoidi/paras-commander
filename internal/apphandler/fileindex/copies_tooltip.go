package fileindex

import (
	"fmt"
	"strconv"
	"time"
	"unicode/utf8"

	"github.com/paranoidi/paras-commander/internal/config"
	fi "github.com/paranoidi/paras-commander/internal/fileindex"
	"github.com/paranoidi/paras-commander/internal/localfs"
	"github.com/paranoidi/paras-commander/internal/pathloc"
	"github.com/paranoidi/paras-commander/internal/ui"
)

// CopiesTooltipPayload carries the other copies of the file at Path (the cursor entry of PanelID
// when the lookup started), already formatted by shortestCopyPath. It is posted only when there
// is at least one.
type CopiesTooltipPayload struct {
	PanelID int
	Path    string
	Lines   []string
}

// copiesTooltipDuePayload is posted when the cursor has rested on key for the tooltip delay.
type copiesTooltipDuePayload struct{ key string }

// copiesTooltipTarget is what the copies tooltip is wanted for: the focused panel's cursor entry
// (a file in a classic list) when the panel shows the Copies column and its cell counts more than
// one copy, or, without that column, when the panel browses with fileindex and the row's index
// state can have copies; with that file's host path, the panel's directory and the panel+entry key.
func (h *Handler) copiesTooltipTarget() (panelID int, entry localfs.Entry, hostPath, dir, key string, ok bool) {
	p := h.host.FocusedPanel()
	panelID = h.model.FocusedPanelID()
	entry, hasEntry := p.CurrentEntry()
	hostPath, hasHost := pathloc.HostOf(entry.Path)
	dir, hasDir := pathloc.HostOf(p.PathString())
	if !h.config.UI.Tooltips || h.index == nil || h.model.ViewMode != ui.ViewBrowser || h.model.ActiveSubFocus != ui.SubFocusFileList ||
		h.model.ModalDialogOpen() || h.model.Menu.Open || p.CarouselMode ||
		!hasEntry || entry.IsDir() || !hasHost || !hasDir {
		return 0, entry, "", "", "", false
	}
	if n, shown := copiesColumnCount(h.model.PanelMetaResults(panelID), entry.Path); shown {
		ok = n > 1
	} else {
		ok = p.WithIndex && copiesTooltipStatus(entry.IndexStatus)
	}
	if !ok {
		return 0, entry, "", "", "", false
	}
	return panelID, entry, hostPath, dir, fmt.Sprintf("%d|%s", panelID, entry.Path), true
}

// copiesColumnCount is the Copies column's count for the row at path (0 while the cell is
// pending or blank) and whether the panel shows that column.
func copiesColumnCount(cols []ui.MetaColumnState, path string) (n int, shown bool) {
	for _, c := range cols {
		if c.EntryName == fi.CopiesColumn {
			n, _ = strconv.Atoi(c.Results[path])
			return n, true
		}
	}
	return 0, false
}

// ReconcileCopiesTooltip keeps Model.CopiesTooltip in step with the focused panel's cursor. When
// the cursor lands on a file the tooltip is wanted for, it hides the shown one and arms a timer;
// the lookup starts (HandleCopiesTooltipDue) only once the cursor has rested there for
// config.DefaultTooltipDelayMS, so a held nav key keeps re-arming it. Called from the app's
// post-event reconciler.
func (h *Handler) ReconcileCopiesTooltip() {
	_, _, _, _, key, ok := h.copiesTooltipTarget()
	if !ok {
		h.copiesTipKey = ""
		h.stopCopiesTipTimer()
		h.model.CopiesTooltip = ui.CopiesTooltip{}
		return
	}
	if key == h.copiesTipKey {
		return
	}
	h.copiesTipKey = key
	h.model.CopiesTooltip = ui.CopiesTooltip{}
	h.stopCopiesTipTimer()
	h.copiesTipTimer = time.AfterFunc(config.DefaultTooltipDelayMS*time.Millisecond, func() {
		h.post(copiesTooltipDuePayload{key: key})
	})
}

func (h *Handler) stopCopiesTipTimer() {
	if h.copiesTipTimer != nil {
		h.copiesTipTimer.Stop()
	}
}

// HandleCopiesTooltipDue starts the lookup, off the UI goroutine, if the cursor still rests on the
// entry the timer was armed for.
func (h *Handler) HandleCopiesTooltipDue(d copiesTooltipDuePayload) {
	panelID, entry, hostPath, dir, key, ok := h.copiesTooltipTarget()
	if !ok || key != d.key || key != h.copiesTipKey {
		return
	}
	go func() {
		files, state, err := h.index.OtherCopies(hostPath)
		if err != nil || state != fi.CopiesHashed || len(files) == 0 {
			return
		}
		lines := make([]string, len(files))
		for i, f := range files {
			lines[i] = shortestCopyPath(dir, f.Path)
		}
		h.post(CopiesTooltipPayload{PanelID: panelID, Path: entry.Path, Lines: lines})
	}()
}

// copiesTooltipStatus reports whether a row's index state can have copies to show: indexed (also
// tagged) or changed, as the Copies column counts them from the recorded hash; the lookup itself
// says whether the file is fully hashed.
func copiesTooltipStatus(status string) bool {
	return status == localfs.IndexStatusIndexed || status == localfs.IndexStatusTagged || status == localfs.IndexStatusChanged
}

// HandleCopiesTooltip shows the lookup unless the user has moved on since it started.
func (h *Handler) HandleCopiesTooltip(p CopiesTooltipPayload) {
	if !h.stillBrowsing(p.PanelID) {
		return
	}
	if cur, ok := h.host.FocusedPanel().CurrentEntry(); !ok || cur.Path != p.Path {
		return
	}
	h.model.CopiesTooltip = ui.CopiesTooltip{PanelID: p.PanelID, Path: p.Path, Lines: p.Lines}
}

// shortestCopyPath is path relative to dir or absolute, whichever has fewer runes (a tie, or no
// relative form, picks relative, then absolute).
func shortestCopyPath(dir, path string) string {
	rel, err := pathloc.Rel(dir, path)
	if err != nil || utf8.RuneCountInString(rel) > utf8.RuneCountInString(path) {
		return path
	}
	return rel
}
