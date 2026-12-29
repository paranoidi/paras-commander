package app

import (
	"testing"
	"time"

	"github.com/paranoidi/paras-commander/internal/ui"
	"github.com/paranoidi/paras-commander/internal/ui/dialog"
)

func TestBrowserListNavPartialRenderEligibleSkipsSyncWithoutDebounce(t *testing.T) {
	t.Parallel()
	screen := newScreen(t, 80, 24)
	app := newApp(t, screen, t.TempDir())
	app.model.ViewMode = ui.ViewBrowser
	app.model.ActiveSubFocus = ui.SubFocusFileList
	app.model.Inactive.Mode = ui.InactiveSync
	app.model.Inactive.Driver = ui.PrimaryPanel
	app.syncFollowNav.Clear()
	if app.browserListNavPartialRenderEligible() {
		t.Fatal("expected full render when latched sync is not debouncing")
	}
	app.syncFollowNav.Arm(time.Hour, func() {})
	defer app.syncFollowNav.Clear()
	if !app.browserListNavPartialRenderEligible() {
		t.Fatal("expected partial render while sync nav is debouncing")
	}
}

// TestBrowserListNavPartialRenderEligibleSkipsWhileOverlayOpen covers the regression where an
// async panel load landing while the find (or any other) dialog was open repainted the panel
// column straight over the dialog.
func TestBrowserListNavPartialRenderEligibleSkipsWhileOverlayOpen(t *testing.T) {
	t.Parallel()
	screen := newScreen(t, 80, 24)
	app := newApp(t, screen, t.TempDir())
	app.model.ViewMode = ui.ViewBrowser
	app.model.ActiveSubFocus = ui.SubFocusFileList
	if !app.browserListNavPartialRenderEligible() {
		t.Fatal("expected partial render with no overlay open")
	}
	app.model.FindDialog.Vis = dialog.VisOpen
	if app.browserListNavPartialRenderEligible() {
		t.Fatal("expected full render while the find dialog is open")
	}
	if app.paintDiskUsageBrowserUpdate() {
		t.Fatal("expected disk-usage partial paint to decline while the find dialog is open")
	}
	app.model.FindDialog.Vis = dialog.VisClosed
	app.model.FileDialog.Open = true
	if app.browserListNavPartialRenderEligible() {
		t.Fatal("expected full render while a file dialog (mass rename) is open")
	}
}
