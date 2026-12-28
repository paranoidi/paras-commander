package dialog

import (
	"fmt"

	"github.com/gdamore/tcell/v3"
	"github.com/paranoidi/paras-commander/internal/theme"
	"github.com/paranoidi/paras-commander/internal/ui/dialog/dlg"
	"github.com/paranoidi/paras-commander/internal/videothumbs"
)

// VideoThumbsGenerate is the video thumbnails dialog's confirm button; the other is dlg.Cancel.
const VideoThumbsGenerate = dlg.ID("video-thumbs-generate")

// VideoThumbsDialogState holds the question asked before video thumbnails are generated.
type VideoThumbsDialogState struct {
	Open  bool
	Focus dlg.ID // VideoThumbsGenerate (the default) or dlg.Cancel
	// Target names what is searched: the directory, or the number of selected entries.
	Target string
	// Counts is the running scan's latest result.
	Counts videothumbs.Counts
}

// VideoThumbsDialogView is the video thumbnails dialog's widget spec: what the scan found and how
// it fits the cache, above Generate / Cancel.
func VideoThumbsDialogView(s VideoThumbsDialogState) dlg.Spec {
	c := s.Counts
	status := "Scanning for videos..."
	switch {
	case !c.Done:
	case c.Videos == 0:
		status = "No videos found."
	case c.Missing() == 0:
		status = "All thumbnails are already generated."
	default:
		status = "Thumbnails are generated in a background job."
	}
	info := func(name, value string) dlg.Item {
		return dlg.Item{Kind: dlg.KindLabel, Label: fmt.Sprintf("%-16s%s", name, value)}
	}
	// The rows are the same while scanning and after it, so the dialog does not change size.
	fit := dlg.Item{Kind: dlg.KindLabel}
	if c.Done && c.Missing() > 0 && c.NewBytes > c.MaxBytes {
		fit = dlg.Item{Kind: dlg.KindLabel, Label: "The cache is too small for all of them.", Style: dlg.TextWarn}
	}
	return dlg.Spec{
		Title: "Video thumbnails", Width: 60, Unclamped: true,
		Groups: []dlg.Group{{Columns: [][]dlg.Item{{
			{Kind: dlg.KindLabel, Prefix: fmt.Sprintf("%-16s", "Search in"), Label: s.Target, Fit: dlg.FitPath},
			info("Videos", fmt.Sprint(c.Videos)),
			info("Already cached", fmt.Sprint(c.Cached)),
			info("To generate", fmt.Sprintf("%d (about %s)", c.Missing(), formatDedupByteSize(c.NewBytes))),
			info("Cache", fmt.Sprintf("%s of %s used", formatDedupByteSize(c.CachedBytes), formatDedupByteSize(c.MaxBytes))),
			fit,
			{Kind: dlg.KindLabel, Label: status},
		}}}},
		Buttons: []dlg.Button{
			{ID: VideoThumbsGenerate, Label: "Generate", Mnemonic: 'G'},
			dlg.CancelButton,
		},
	}
}

// DrawVideoThumbsDialog paints the video thumbnails dialog from its widget spec.
func DrawVideoThumbsDialog(screen tcell.Screen, layout Layout, state VideoThumbsDialogState, styles *theme.Theme) {
	dlg.Draw(screen, layout.Width, layout.Height, VideoThumbsDialogView(state), state.Focus, styles)
}
