package app

import (
	"testing"

	"github.com/gdamore/tcell/v3"

	"github.com/paranoidi/paras-commander/internal/ui"
)

func runeKey(r rune) *tcell.EventKey {
	return tcell.NewEventKey(tcell.KeyRune, string(r), tcell.ModNone)
}

// The vi-motion toggle (` and §) flips the mode inside views without closing them when
// [ui] vi_motion is on and does nothing with it off; Esc closes the view either way.
func TestViMotionToggleKeyInViews(t *testing.T) {
	for _, view := range []ui.ViewMode{ui.ViewMessages, ui.ViewCompare, ui.ViewDedup, ui.ViewJobs, ui.ViewCommands} {
		for _, enabled := range []bool{true, false} {
			app := newApp(t, newScreen(t, 80, 24), t.TempDir())
			app.config.UI.ViMotion = enabled
			app.model.ViewMode = view
			_, _ = app.handleKey(runeKey('`'))
			if app.model.ViMotionMode != enabled || app.model.ViewMode != view {
				t.Fatalf("view %v, vi_motion=%v: after ` ViMotionMode=%v ViewMode=%v", view, enabled, app.model.ViMotionMode, app.model.ViewMode)
			}
			_, _ = app.handleKey(runeKey('§'))
			if app.model.ViMotionMode || app.model.ViewMode != view {
				t.Fatalf("view %v, vi_motion=%v: after § ViMotionMode=%v ViewMode=%v; want off and view open", view, enabled, app.model.ViMotionMode, app.model.ViewMode)
			}
			_, _ = app.handleKey(tcell.NewEventKey(tcell.KeyEsc, "", tcell.ModNone))
			if app.model.ViewMode == view {
				t.Fatalf("view %v, vi_motion=%v: Esc did not close the view", view, enabled)
			}
		}
	}
}

func TestViMotionOffMakesBrowserToggleNoOp(t *testing.T) {
	app := newApp(t, newScreen(t, 80, 24), t.TempDir())
	app.config.UI.ViMotion = false
	_, _ = app.handleKey(runeKey('`'))
	if app.model.ViMotionMode {
		t.Fatal("browser ` toggled vi-motion with vi_motion = false")
	}
	app.model.ViMotionMode = true
	app.syncScrollFromConfig()
	if app.model.ViMotionMode {
		t.Fatal("config sync left vi-motion on with vi_motion = false")
	}
}

func TestViMotionToggleKeyInFilePreview(t *testing.T) {
	dir := t.TempDir()
	app := newApp(t, newScreen(t, 80, 24), dir)
	app.model.ViewMode = ui.ViewFilePreview
	app.commandsMu.Lock()
	app.model.FullscreenFilePreview.Open = true
	app.model.FullscreenFilePreview.Path = dir + "/meadow.txt"
	app.model.FullscreenFilePreview.Phase = ui.FilePreviewPhaseDone
	app.model.FullscreenFilePreview.CombinedText = "lantern\n"
	app.commandsMu.Unlock()
	app.previewCtrl.HandleFilePreviewViewKey(runeKey('`'))
	if !app.model.ViMotionMode || app.model.ViewMode != ui.ViewFilePreview {
		t.Fatalf("` in the viewer: ViMotionMode=%v ViewMode=%v; want on and viewer open", app.model.ViMotionMode, app.model.ViewMode)
	}
}
