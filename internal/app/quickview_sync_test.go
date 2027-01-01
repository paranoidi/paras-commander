package app

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gdamore/tcell/v3"
	previewctrl "github.com/paranoidi/paras-commander/internal/apphandler/preview"
	"github.com/paranoidi/paras-commander/internal/fsbackend"
	"github.com/paranoidi/paras-commander/internal/keymap"
	"github.com/paranoidi/paras-commander/internal/panel"
	"github.com/paranoidi/paras-commander/internal/pathloc"
	"github.com/paranoidi/paras-commander/internal/theme"
	"github.com/paranoidi/paras-commander/internal/ui"
)

func TestQuickViewDisablesSyncWithWarn(t *testing.T) {
	root := t.TempDir()
	screen := newScreen(t, 80, 24)
	app := newApp(t, screen, root)

	app.model.ActivePanel = ui.PrimaryPanel
	app.model.Inactive.Sync, app.model.Inactive.SyncDriver = true, ui.PrimaryPanel

	app.dispatch(keymap.ActionFileQuickView)

	if !app.model.Inactive.QuickView[ui.PrimaryPanel] {
		t.Fatal("quick view should be enabled")
	}
	if app.model.Inactive.Sync {
		t.Fatal("sync should be disabled when quick view is enabled")
	}
	if app.model.MessageUrgency != ui.MessageUrgencyWarn {
		t.Fatalf("message urgency = %v, want warn", app.model.MessageUrgency)
	}
	if !strings.Contains(app.model.Message, "sync disabled") {
		t.Fatalf("message = %q, want sync disabled notice", app.model.Message)
	}
}

func TestSyncDisablesQuickViewWithWarn(t *testing.T) {
	root := t.TempDir()
	screen := newScreen(t, 80, 24)
	app := newApp(t, screen, root)

	app.model.ActivePanel = ui.PrimaryPanel
	app.model.Inactive.QuickView[ui.PrimaryPanel] = true

	app.dispatch(keymap.ActionPanelToggleSync)

	if !app.model.Inactive.Sync {
		t.Fatal("sync should be enabled")
	}
	if app.model.Inactive.QuickView[ui.PrimaryPanel] {
		t.Fatal("quick view should be disabled when sync is enabled")
	}
	if app.previewCtrl.FilePreviewOpen() {
		t.Fatal("file preview should be closed when sync displaces quick view")
	}
	if app.model.MessageUrgency != ui.MessageUrgencyWarn {
		t.Fatalf("message urgency = %v, want warn", app.model.MessageUrgency)
	}
	if !strings.Contains(app.model.Message, "quick view disabled") {
		t.Fatalf("message = %q, want quick view disabled notice", app.model.Message)
	}
}

func TestQuickViewDirRecallsFromInactivePanelHistory(t *testing.T) {
	root := t.TempDir()
	alpha := filepath.Join(root, "alpha")
	if err := os.Mkdir(alpha, 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(alpha, "a.txt"))
	writeFile(t, filepath.Join(alpha, "b.txt"))
	screen := newScreen(t, 80, 24)
	app := newApp(t, screen, root)
	app.config.UI.KeyRepeatDebounceMS = 0

	right := app.panelByID(ui.SecondaryPanel)
	selectPanelEntryByName(t, right, "alpha")
	if err := right.NavigateTo(alpha, "", app.panelViewportRows(ui.SecondaryPanel)); err != nil {
		t.Fatal(err)
	}
	applyNextInterruptEvent(t, app, screen) // async load, entering alpha
	selectPanelEntryByName(t, right, "b.txt")
	if err := right.Parent(app.panelViewportRows(ui.SecondaryPanel)); err != nil {
		t.Fatal(err)
	}
	applyNextInterruptEvent(t, app, screen) // async load, Parent back to root

	app.model.ActivePanel = ui.PrimaryPanel
	selectPanelEntryByName(t, app.panelByID(ui.PrimaryPanel), "alpha")
	app.model.Inactive.QuickView[ui.PrimaryPanel] = true
	app.reconcileAfterEvent()
	drainInterruptEventsUntil(t, app, screen, 2*time.Second, func() bool {
		return !app.model.QuickViewDirOverlay.Loading.Pending()
	})

	entry, ok := app.model.QuickViewDirOverlay.CurrentEntry()
	if !ok {
		t.Fatal("overlay has no current entry")
	}
	if entry.Name != "b.txt" {
		t.Fatalf("overlay cursor entry = %q, want b.txt from inactive panel history", entry.Name)
	}
}

// TestQuickViewDirOverlayLoadDoesNotBlockOnSlowFetch proves highlighting a directory with quick
// view latched never blocks the UI goroutine on the directory listing fetch (the regression this
// package's directory overlay was rewritten to always load asynchronously to fix): with the
// listing fetch wedged, reconcileAfterEvent (which synchronously arms the quick-view preview when
// UI.KeyRepeatDebounceMS <= 0) must still return promptly, leaving the overlay pending rather than
// hanging until the fetch unblocks.
func TestQuickViewDirOverlayLoadDoesNotBlockOnSlowFetch(t *testing.T) {
	root := t.TempDir()
	orchard := filepath.Join(root, "orchard")
	if err := os.Mkdir(orchard, 0o755); err != nil {
		t.Fatal(err)
	}
	screen := newScreen(t, 80, 24)
	app := newApp(t, screen, root)
	app.config.UI.KeyRepeatDebounceMS = 0

	block := make(chan struct{})
	var closeBlockOnce sync.Once
	closeBlock := func() { closeBlockOnce.Do(func() { close(block) }) }
	t.Cleanup(closeBlock)
	started := make(chan struct{})
	var startedOnce sync.Once
	swapFetchListingForAsyncLoad(t, func(ctx context.Context, snap panel.ListingRefreshSnapshot) ([]fsbackend.Entry, pathloc.Path, bool, bool, error) {
		startedOnce.Do(func() { close(started) })
		<-block // wedged fetch, like a stalled network mount
		return panel.FetchListing(ctx, snap)
	})

	app.model.ActivePanel = ui.PrimaryPanel
	selectPanelEntryByName(t, app.panelByID(ui.PrimaryPanel), "orchard")
	app.model.Inactive.QuickView[ui.PrimaryPanel] = true

	done := make(chan struct{})
	go func() {
		app.reconcileAfterEvent()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(200 * time.Millisecond):
		t.Fatal("reconcileAfterEvent blocked on the directory overlay fetch")
	}
	<-started // the fetch goroutine has been invoked

	if !app.model.QuickViewDirOverlayActive {
		t.Fatal("quick view dir overlay should be active immediately")
	}
	if !app.model.QuickViewDirOverlay.Loading.Pending() {
		t.Fatal("overlay listing should be pending while the fetch is blocked")
	}
	if got := filepath.Clean(app.model.QuickViewDirOverlay.Path.String()); got == filepath.Clean(orchard) {
		t.Fatal("overlay path should not be set until the blocked fetch lands")
	}

	closeBlock()
	drainInterruptEventsUntil(t, app, screen, 2*time.Second, func() bool {
		return !app.model.QuickViewDirOverlay.Loading.Pending()
	})
	if got, want := filepath.Clean(app.model.QuickViewDirOverlay.Path.String()), filepath.Clean(orchard); got != want {
		t.Fatalf("overlay path after fetch unblocks = %q, want %q", got, want)
	}
}

// TestQuickViewDirOverlayHoldsPreviousListingUntilSlow: moving the highlight from one directory
// to another keeps the previous directory's rows painted while the new listing loads (no empty
// flash); once the slow-indicator delay fires with the load still pending the stale rows are
// cleared and the driver's row gets the working indicator, which disappears when the load lands.
func TestQuickViewDirOverlayHoldsPreviousListingUntilSlow(t *testing.T) {
	root := t.TempDir()
	meadow := filepath.Join(root, "meadow")
	quarry := filepath.Join(root, "quarry")
	for _, d := range []string{meadow, quarry} {
		if err := os.Mkdir(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	writeFile(t, filepath.Join(meadow, "clover.txt"))
	writeFile(t, filepath.Join(quarry, "granite.txt"))
	screen := newScreen(t, 80, 24)
	app := newApp(t, screen, root)
	app.config.UI.KeyRepeatDebounceMS = 0

	app.model.ActivePanel = ui.PrimaryPanel
	left := app.panelByID(ui.PrimaryPanel)
	selectPanelEntryByName(t, left, "meadow")
	app.model.Inactive.QuickView[ui.PrimaryPanel] = true
	app.reconcileAfterEvent()
	drainInterruptEventsUntil(t, app, screen, 2*time.Second, func() bool {
		return !app.model.QuickViewDirOverlay.Loading.Pending() && len(app.model.QuickViewDirOverlay.Entries) > 0
	})

	block := make(chan struct{})
	var closeBlockOnce sync.Once
	closeBlock := func() { closeBlockOnce.Do(func() { close(block) }) }
	t.Cleanup(closeBlock)
	swapFetchListingForAsyncLoad(t, func(ctx context.Context, snap panel.ListingRefreshSnapshot) ([]fsbackend.Entry, pathloc.Path, bool, bool, error) {
		<-block
		return panel.FetchListing(ctx, snap)
	})
	selectPanelEntryByName(t, left, "quarry")
	app.reconcileAfterEvent()

	ov := &app.model.QuickViewDirOverlay
	if !ov.Loading.Pending() {
		t.Fatal("overlay listing should be pending while the quarry fetch is blocked")
	}
	if entry, ok := ov.CurrentEntry(); !ok || entry.Name != "clover.txt" {
		t.Fatalf("overlay should still hold meadow's rows while quarry loads, cursor entry = %+v (%v)", entry, ok)
	}
	if got := app.model.QuickViewSlowRowPath(ui.PrimaryPanel); got != "" {
		t.Fatalf("no slow indicator expected before the delay fires, got %q", got)
	}
	if got, want := ov.Loading.Path(), filepath.Clean(quarry); got != want {
		t.Fatalf("overlay pending path (used for the title) = %q, want %q", got, want)
	}

	if app.previewCtrl.ApplyQuickViewSlow(previewctrl.QuickViewSlowPayload{Path: filepath.Clean(meadow)}) {
		t.Fatal("slow payload for a superseded target must be ignored")
	}
	if !app.previewCtrl.ApplyQuickViewSlow(previewctrl.QuickViewSlowPayload{Path: filepath.Clean(quarry)}) {
		t.Fatal("slow payload for the pending overlay target should apply")
	}
	if len(ov.Entries) != 0 {
		t.Fatalf("stale rows should be cleared once the slow indicator applies, got %d rows", len(ov.Entries))
	}
	if got, want := app.model.QuickViewSlowRowPath(ui.PrimaryPanel), filepath.Clean(quarry); got != want {
		t.Fatalf("slow row path = %q, want %q", got, want)
	}
	if got := app.model.QuickViewSlowRowPath(ui.SecondaryPanel); got != "" {
		t.Fatalf("only the driver panel carries the indicator, secondary got %q", got)
	}

	closeBlock()
	drainInterruptEventsUntil(t, app, screen, 2*time.Second, func() bool {
		return !app.model.QuickViewDirOverlay.Loading.Pending()
	})
	if entry, ok := ov.CurrentEntry(); !ok || entry.Name != "granite.txt" {
		t.Fatalf("overlay should show quarry once its listing lands, cursor entry = %+v (%v)", entry, ok)
	}
	if got := app.model.QuickViewSlowRowPath(ui.PrimaryPanel); got != "" {
		t.Fatalf("slow indicator should clear itself once the listing lands, got %q", got)
	}
}

func TestQuickViewDirMirrorsInactivePanelWhenAlreadyInDirectory(t *testing.T) {
	root := t.TempDir()
	alpha := filepath.Join(root, "alpha")
	if err := os.Mkdir(alpha, 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(alpha, "a.txt"))
	writeFile(t, filepath.Join(alpha, "b.txt"))
	screen := newScreen(t, 80, 24)
	app := newApp(t, screen, root)
	app.config.UI.KeyRepeatDebounceMS = 0

	right := app.panelByID(ui.SecondaryPanel)
	selectPanelEntryByName(t, right, "alpha")
	if err := right.NavigateTo(alpha, "", app.panelViewportRows(ui.SecondaryPanel)); err != nil {
		t.Fatal(err)
	}
	applyNextInterruptEvent(t, app, screen) // async load, entering alpha
	selectPanelEntryByName(t, right, "b.txt")

	app.model.ActivePanel = ui.PrimaryPanel
	selectPanelEntryByName(t, app.panelByID(ui.PrimaryPanel), "alpha")
	app.model.Inactive.QuickView[ui.PrimaryPanel] = true
	app.reconcileAfterEvent()

	entry, ok := app.model.QuickViewDirOverlay.CurrentEntry()
	if !ok {
		t.Fatal("overlay has no current entry")
	}
	if entry.Name != "b.txt" {
		t.Fatalf("overlay cursor entry = %q, want b.txt from live inactive listing", entry.Name)
	}
	if got := filepath.Clean(app.panelByID(ui.SecondaryPanel).Path.String()); got != filepath.Clean(alpha) {
		t.Fatalf("inactive panel path = %q, want unchanged %q", got, alpha)
	}
}

func TestQuickViewDirRecallsLastSelectedEntry(t *testing.T) {
	root := t.TempDir()
	alpha := filepath.Join(root, "alpha")
	if err := os.Mkdir(alpha, 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(alpha, "a.txt"))
	writeFile(t, filepath.Join(alpha, "b.txt"))
	screen := newScreen(t, 80, 24)
	app := newApp(t, screen, root)
	app.config.UI.KeyRepeatDebounceMS = 0

	app.model.ActivePanel = ui.PrimaryPanel
	left := app.panelByID(ui.PrimaryPanel)
	selectPanelEntryByName(t, left, "alpha")
	if err := left.NavigateTo(alpha, "", app.panelViewportRows(ui.PrimaryPanel)); err != nil {
		t.Fatal(err)
	}
	applyNextInterruptEvent(t, app, screen) // async load, entering alpha
	selectPanelEntryByName(t, left, "b.txt")
	if err := left.Parent(app.panelViewportRows(ui.PrimaryPanel)); err != nil {
		t.Fatal(err)
	}
	applyNextInterruptEvent(t, app, screen) // async load, Parent back to root
	selectPanelEntryByName(t, left, "alpha")
	app.model.Inactive.QuickView[ui.PrimaryPanel] = true
	app.reconcileAfterEvent()
	drainInterruptEventsUntil(t, app, screen, 2*time.Second, func() bool {
		return !app.model.QuickViewDirOverlay.Loading.Pending()
	})

	entry, ok := app.model.QuickViewDirOverlay.CurrentEntry()
	if !ok {
		t.Fatal("overlay has no current entry")
	}
	if entry.Name != "b.txt" {
		t.Fatalf("overlay cursor entry = %q, want b.txt (last selected in alpha)", entry.Name)
	}
}

func TestQuickViewTabPreservesLatchedDirectoryPreview(t *testing.T) {
	root := t.TempDir()
	alpha := filepath.Join(root, "alpha")
	child := filepath.Join(root, "child")
	for _, p := range []string{alpha, child} {
		if err := os.Mkdir(p, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	writeFile(t, filepath.Join(alpha, "inside.txt"))
	screen := newScreen(t, 80, 24)
	app := newApp(t, screen, root)
	app.config.UI.KeyRepeatDebounceMS = 0

	if err := app.panelByID(ui.SecondaryPanel).Load(child); err != nil {
		t.Fatal(err)
	}
	applyNextInterruptEvent(t, app, screen) // async load, Secondary enters child
	inactiveBefore := filepath.Clean(app.panelByID(ui.SecondaryPanel).Path.String())

	app.model.ActivePanel = ui.PrimaryPanel
	left := app.panelByID(ui.PrimaryPanel)
	selectPanelEntryByName(t, left, "alpha")
	if err := left.NavigateTo(alpha, "", app.panelViewportRows(ui.PrimaryPanel)); err != nil {
		t.Fatal(err)
	}
	applyNextInterruptEvent(t, app, screen) // async load, entering alpha
	selectPanelEntryByName(t, left, "inside.txt")
	if err := left.Parent(app.panelViewportRows(ui.PrimaryPanel)); err != nil {
		t.Fatal(err)
	}
	applyNextInterruptEvent(t, app, screen) // async load, Parent back to root
	selectPanelEntryByName(t, left, "alpha")
	app.model.Inactive.QuickView[ui.PrimaryPanel] = true
	app.reconcileAfterEvent()
	drainInterruptEventsUntil(t, app, screen, 2*time.Second, func() bool {
		return !app.model.QuickViewDirOverlay.Loading.Pending()
	})
	if got, want := filepath.Clean(app.model.QuickViewDirOverlay.Path.String()), filepath.Clean(alpha); got != want {
		t.Fatalf("overlay path = %q, want %q", got, want)
	}
	if got := filepath.Clean(app.panelByID(ui.SecondaryPanel).Path.String()); got != inactiveBefore {
		t.Fatalf("inactive path before Tab = %q, want unchanged %q", got, inactiveBefore)
	}

	app.dispatch(keymap.ActionPanelSwitch)

	if want := [2]bool{ui.PrimaryPanel: true}; app.model.Inactive.QuickView != want {
		t.Fatalf("quick view should stay latched on left driver (quick view = %v)", app.model.Inactive.QuickView)
	}
	if app.model.ActivePanel != ui.SecondaryPanel {
		t.Fatalf("ActivePanel = %d, want right panel", app.model.ActivePanel)
	}
	if got := filepath.Clean(app.panelByID(ui.SecondaryPanel).Path.String()); got != inactiveBefore {
		t.Fatalf("inactive path after Tab = %q, want unchanged %q", got, inactiveBefore)
	}
	if app.model.QuickViewDirOverlayActive {
		t.Fatal("dir overlay should be hidden while away from driver panel")
	}
	if app.model.ActiveSubFocus != ui.SubFocusFileList {
		t.Fatalf("ActiveSubFocus = %d, want file list", app.model.ActiveSubFocus)
	}

	app.dispatch(keymap.ActionPanelSwitch)
	drainInterruptEventsUntil(t, app, screen, 2*time.Second, func() bool {
		return !app.model.QuickViewDirOverlay.Loading.Pending()
	})

	if app.model.ActivePanel != ui.PrimaryPanel {
		t.Fatalf("ActivePanel = %d, want left panel after second Tab", app.model.ActivePanel)
	}
	if got, want := filepath.Clean(app.model.QuickViewDirOverlay.Path.String()), filepath.Clean(alpha); got != want {
		t.Fatalf("overlay path after return = %q, want %q", got, want)
	}
	if got := filepath.Clean(app.panelByID(ui.SecondaryPanel).Path.String()); got != inactiveBefore {
		t.Fatalf("inactive path after return = %q, want unchanged %q", got, inactiveBefore)
	}
}

func TestQuickViewPreviewPageScrollWithCtrlJK(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "notes.txt"))
	screen := newScreen(t, 100, 30)
	app := newApp(t, screen, root)
	app.config.UI.KeyRepeatDebounceMS = 0

	app.model.ActivePanel = ui.PrimaryPanel
	selectPanelEntryByName(t, app.panelByID(ui.PrimaryPanel), "notes.txt")
	// Set quick view state directly (not via dispatch) so no real async preview load races
	// the manual FilePreview patch below.
	app.model.Inactive.QuickView[ui.PrimaryPanel] = true

	app.commandsMu.Lock()
	app.model.FilePreview.Open = true
	app.model.FilePreview.Phase = ui.FilePreviewPhaseDone
	app.model.FilePreview.CombinedText = strings.Repeat("line\n", 200)
	app.model.FilePreview.Scroll = 0
	app.commandsMu.Unlock()

	app.dispatch(keymap.ActionFileQuickViewPreviewPageDown) // default Ctrl+J (vi j = down)
	if app.model.FilePreview.Scroll < 1 {
		t.Fatalf("FilePreview.Scroll = %d, want > 0 after preview page down", app.model.FilePreview.Scroll)
	}
	scrollAfterDown := app.model.FilePreview.Scroll

	app.dispatch(keymap.ActionFileQuickViewPreviewPageUp) // default Ctrl+K (vi k = up)
	if app.model.FilePreview.Scroll >= scrollAfterDown {
		t.Fatalf("FilePreview.Scroll = %d, want < %d after preview page up", app.model.FilePreview.Scroll, scrollAfterDown)
	}
}

func TestQuickViewDirOverlayPageScrollWithCtrlJK(t *testing.T) {
	root := t.TempDir()
	folder := filepath.Join(root, "orchard")
	if err := os.Mkdir(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	// Enough entries to overflow a typical inactive-column viewport so page-down moves scroll.
	names := []string{
		"apple.txt", "banana.txt", "cherry.txt", "delta.txt", "echo.txt",
		"falcon.txt", "ginger.txt", "harbor.txt", "indigo.txt", "jasper.txt",
		"kelvin.txt", "lemon.txt", "maple.txt", "nectar.txt", "orange.txt",
		"pepper.txt", "quince.txt", "river.txt", "sunset.txt", "tulip.txt",
		"umbra.txt", "violet.txt", "willow.txt", "xenon.txt", "yellow.txt",
		"zephyr.txt", "amber.txt", "bronze.txt", "copper.txt", "drift.txt",
		"ember.txt", "flint.txt", "grove.txt", "hazel.txt", "ivory.txt",
		"jade.txt", "kite.txt", "lotus.txt", "mirth.txt", "noble.txt",
	}
	for _, name := range names {
		writeFile(t, filepath.Join(folder, name))
	}

	screen := newScreen(t, 100, 30)
	app := newApp(t, screen, root)
	app.config.UI.KeyRepeatDebounceMS = 0

	left := app.panelByID(ui.PrimaryPanel)
	app.model.ActivePanel = ui.PrimaryPanel
	selectPanelEntryByName(t, left, "orchard")
	driverCursorBefore := left.Cursor

	app.setQuickView(true)
	if !app.model.QuickViewDirOverlayActive {
		t.Fatal("expected directory overlay for orchard")
	}
	drainInterruptEventsUntil(t, app, screen, 2*time.Second, func() bool {
		return !app.model.QuickViewDirOverlay.Loading.Pending()
	})
	ov := &app.model.QuickViewDirOverlay
	ov.Cursor = 0
	ov.ScrollOffset = 0

	app.dispatch(keymap.ActionFileQuickViewPreviewPageDown)
	if ov.Cursor < 1 && ov.ScrollOffset < 1 {
		t.Fatalf("overlay after page down: cursor=%d scroll=%d, want movement", ov.Cursor, ov.ScrollOffset)
	}
	cursorAfterDown := ov.Cursor
	scrollAfterDown := ov.ScrollOffset

	if left.Cursor != driverCursorBefore {
		t.Fatalf("driver cursor = %d, want unchanged %d", left.Cursor, driverCursorBefore)
	}

	app.dispatch(keymap.ActionFileQuickViewPreviewPageUp)
	if ov.Cursor >= cursorAfterDown && ov.ScrollOffset >= scrollAfterDown {
		t.Fatalf("overlay after page up: cursor=%d scroll=%d, want less than cursor=%d scroll=%d",
			ov.Cursor, ov.ScrollOffset, cursorAfterDown, scrollAfterDown)
	}
	if left.Cursor != driverCursorBefore {
		t.Fatalf("driver cursor after page up = %d, want unchanged %d", left.Cursor, driverCursorBefore)
	}
}

func TestQuickViewPersistsAcrossPanelSwitch(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "notes.txt"))
	screen := newScreen(t, 80, 24)
	app := newApp(t, screen, root)
	app.config.UI.KeyRepeatDebounceMS = 0

	app.model.ActivePanel = ui.PrimaryPanel
	selectPanelEntryByName(t, app.panelByID(ui.PrimaryPanel), "notes.txt")
	app.dispatch(keymap.ActionFileQuickView)
	if !app.model.Inactive.QuickView[ui.PrimaryPanel] {
		t.Fatal("quick view should be enabled")
	}
	if !app.previewCtrl.FilePreviewOpen() {
		t.Fatal("file preview should open for highlighted file with quick view on")
	}

	app.dispatch(keymap.ActionPanelSwitch)

	if want := [2]bool{ui.PrimaryPanel: true}; app.model.Inactive.QuickView != want {
		t.Fatalf("quick view should stay latched on left (quick view = %v)", app.model.Inactive.QuickView)
	}
	if app.model.ActivePanel != ui.SecondaryPanel {
		t.Fatalf("ActivePanel = %d, want right panel", app.model.ActivePanel)
	}
	if app.previewCtrl.FilePreviewOpen() {
		t.Fatal("file preview should be hidden while away from quick-view driver panel")
	}

	app.dispatch(keymap.ActionPanelSwitch)

	if app.model.ActivePanel != ui.PrimaryPanel {
		t.Fatalf("ActivePanel = %d, want left panel after return", app.model.ActivePanel)
	}
	if !app.previewCtrl.FilePreviewOpen() {
		t.Fatal("file preview should reopen after returning to quick-view driver panel")
	}
}

func TestToggleSyncEnablesAndImmediatelyMirrorsHighlightedFolder(t *testing.T) {
	root := t.TempDir()
	alpha := filepath.Join(root, "alpha")
	if err := os.Mkdir(alpha, 0o755); err != nil {
		t.Fatal(err)
	}
	screen := newScreen(t, 80, 24)
	app := newApp(t, screen, root)

	app.model.ActivePanel = ui.PrimaryPanel
	selectPanelEntryByName(t, app.panelByID(ui.PrimaryPanel), "alpha")

	app.dispatch(keymap.ActionPanelToggleSync)
	applyNextInterruptEvent(t, app, screen) // async load, immediate sync-follow mirror

	if !app.model.Inactive.Sync || app.model.Inactive.SyncDriver != ui.PrimaryPanel {
		t.Fatalf("Sync state after enable = (enabled=%v panel=%d), want (true, PrimaryPanel)", app.model.Inactive.Sync, app.model.Inactive.SyncDriver)
	}
	if got, want := filepath.Clean(app.panelByID(ui.SecondaryPanel).Path.String()), filepath.Clean(alpha); got != want {
		t.Fatalf("right panel path after enable = %q, want %q", got, want)
	}
	if !strings.Contains(app.model.Message, "Sync") {
		t.Fatalf("transient message = %q, want Sync notice", app.model.Message)
	}
}

// Regression: key handling calls render() before the Run loop's trailing reconcileAfterEvent(),
// so latched sync must run inside render(); otherwise the follower updates one tick late and
// the UI tracks the previous directory highlight.
func TestSyncFollowAppliesBeforeRenderAfterNav(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"alpha", "beta", "gamma"} {
		if err := os.Mkdir(filepath.Join(root, name), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	screen := newScreen(t, 80, 24)
	app := newApp(t, screen, root)

	app.model.ActivePanel = ui.PrimaryPanel
	selectPanelEntryByName(t, app.panelByID(ui.PrimaryPanel), "alpha")
	app.dispatch(keymap.ActionPanelToggleSync)
	applyNextInterruptEvent(t, app, screen) // async load, immediate sync-follow mirror

	app.dispatch(keymap.ActionNavDown)
	app.render()
	applyNextInterruptEvent(t, app, screen) // async load, sync-follow mirrors beta
	if got, want := filepath.Clean(app.panelByID(ui.SecondaryPanel).Path.String()), filepath.Clean(filepath.Join(root, "beta")); got != want {
		t.Fatalf("after down+render follower path = %q, want %q", got, want)
	}

	app.dispatch(keymap.ActionNavDown)
	app.render()
	applyNextInterruptEvent(t, app, screen) // async load, sync-follow mirrors gamma
	if got, want := filepath.Clean(app.panelByID(ui.SecondaryPanel).Path.String()), filepath.Clean(filepath.Join(root, "gamma")); got != want {
		t.Fatalf("after second down+render follower path = %q, want %q", got, want)
	}
}

func TestPanelSyncFollowNavDebounceDefersFollowerUntilCleared(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"alpha", "beta"} {
		if err := os.Mkdir(filepath.Join(root, name), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	screen := newScreen(t, 80, 24)
	app := newApp(t, screen, root)
	app.model.ActivePanel = ui.PrimaryPanel
	selectPanelEntryByName(t, app.panelByID(ui.PrimaryPanel), "alpha")
	app.dispatch(keymap.ActionPanelToggleSync)
	applyNextInterruptEvent(t, app, screen) // async load, immediate sync-follow mirror
	if got, want := filepath.Clean(app.panelByID(ui.SecondaryPanel).Path.String()), filepath.Clean(filepath.Join(root, "alpha")); got != want {
		t.Fatalf("right after sync enable = %q, want %q", got, want)
	}
	app.config.UI.KeyRepeatDebounceMS = 500
	app.dispatch(keymap.ActionNavDown)
	app.reconcileAfterEvent()
	if got, want := filepath.Clean(app.panelByID(ui.SecondaryPanel).Path.String()), filepath.Clean(filepath.Join(root, "alpha")); got != want {
		t.Fatalf("follower path after debounced nav+reconcile = %q, want %q (still coalescing)", got, want)
	}
	app.clearPanelSyncFollowNavCoalesce()
	app.reconcileAfterEvent()
	applyNextInterruptEvent(t, app, screen) // async load, sync-follow mirrors beta after coalesce clears
	if got, want := filepath.Clean(app.panelByID(ui.SecondaryPanel).Path.String()), filepath.Clean(filepath.Join(root, "beta")); got != want {
		t.Fatalf("follower path after clear+reconcile = %q, want %q", got, want)
	}
}

// Regression: with selected-strip focus, sync must follow the strip row (what the user
// is steering), not the file-list cursor — otherwise the other panel shows a stale directory.
func TestSyncFollowUsesSelectedStripWhenStripFocused(t *testing.T) {
	root := t.TempDir()
	alpha := filepath.Join(root, "alpha")
	beta := filepath.Join(root, "beta")
	if err := os.Mkdir(alpha, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(beta, 0o755); err != nil {
		t.Fatal(err)
	}
	screen := newScreen(t, 80, 24)
	app := newApp(t, screen, root)

	app.model.ActivePanel = ui.PrimaryPanel
	app.model.ActiveSubFocus = ui.SubFocusFileList
	left := app.panelByID(ui.PrimaryPanel)
	selectPanelEntryByName(t, left, "beta")
	if selected, _ := left.ToggleSelection(); !selected {
		t.Fatal("toggle selection on beta")
	}
	selectPanelEntryByName(t, left, "alpha")
	if err := left.NavigateTo(alpha, "", 20); err != nil {
		t.Fatalf("NavigateTo alpha: %v", err)
	}
	applyNextInterruptEvent(t, app, screen) // async load, entering alpha
	if left.SelectedStripCount() == 0 {
		t.Fatal("expected selected strip to list beta while cwd is alpha")
	}
	app.model.ActiveSubFocus = ui.SubFocusSelectedStrip
	left.Strip.Cursor = 0

	app.dispatch(keymap.ActionPanelToggleSync)
	applyNextInterruptEvent(t, app, screen) // async load, immediate sync-follow mirror

	want := filepath.Clean(beta)
	if got := filepath.Clean(app.panelByID(ui.SecondaryPanel).Path.String()); got != want {
		t.Fatalf("follower path = %q want %q (strip row should drive sync, not file-list cursor)", got, want)
	}
}

func TestToggleSyncDisablesWhenAlreadyDriving(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "alpha"), 0o755); err != nil {
		t.Fatal(err)
	}
	screen := newScreen(t, 80, 24)
	app := newApp(t, screen, root)
	app.model.ActivePanel = ui.PrimaryPanel
	selectPanelEntryByName(t, app.panelByID(ui.PrimaryPanel), "alpha")

	app.dispatch(keymap.ActionPanelToggleSync)
	if !app.model.Inactive.Sync || app.model.Inactive.SyncDriver != ui.PrimaryPanel {
		t.Fatalf("Sync state after enable = (enabled=%v panel=%d), want (true, PrimaryPanel)", app.model.Inactive.Sync, app.model.Inactive.SyncDriver)
	}

	app.dispatch(keymap.ActionPanelToggleSync)
	if app.model.Inactive.Sync {
		t.Fatalf("sync after disable = true, want false")
	}
	if !strings.Contains(app.model.Message, "Sync disabled") {
		t.Fatalf("transient message = %q, want Sync disabled", app.model.Message)
	}
}

func TestToggleSyncFromOtherPanelClearsPreviousDriverFirst(t *testing.T) {
	root := t.TempDir()
	alpha := filepath.Join(root, "alpha")
	gamma := filepath.Join(alpha, "gamma")
	if err := os.MkdirAll(gamma, 0o755); err != nil {
		t.Fatal(err)
	}
	screen := newScreen(t, 80, 24)
	app := newApp(t, screen, root)

	app.model.ActivePanel = ui.PrimaryPanel
	selectPanelEntryByName(t, app.panelByID(ui.PrimaryPanel), "alpha")
	app.dispatch(keymap.ActionPanelToggleSync)
	applyNextInterruptEvent(t, app, screen) // async load, immediate sync-follow mirror
	if !app.model.Inactive.Sync || app.model.Inactive.SyncDriver != ui.PrimaryPanel {
		t.Fatalf("Sync state after left enable = (enabled=%v panel=%d), want (true, PrimaryPanel)", app.model.Inactive.Sync, app.model.Inactive.SyncDriver)
	}
	// Right panel should now be inside /alpha (synced from left).
	if got, want := filepath.Clean(app.panelByID(ui.SecondaryPanel).Path.String()), filepath.Clean(alpha); got != want {
		t.Fatalf("right panel after left enable = %q, want %q", got, want)
	}

	// Switch focus to right and toggle sync there: should clear left's sync, then enable right.
	app.model.ActivePanel = ui.SecondaryPanel
	selectPanelEntryByName(t, app.panelByID(ui.SecondaryPanel), "gamma")
	app.dispatch(keymap.ActionPanelToggleSync)
	applyNextInterruptEvent(t, app, screen) // async load, immediate sync-follow mirror (now right-driven)

	if !app.model.Inactive.Sync || app.model.Inactive.SyncDriver != ui.SecondaryPanel {
		t.Fatalf("Sync state after right toggle = (enabled=%v panel=%d), want (true, SecondaryPanel)", app.model.Inactive.Sync, app.model.Inactive.SyncDriver)
	}
	if got, want := filepath.Clean(app.panelByID(ui.PrimaryPanel).Path.String()), filepath.Clean(gamma); got != want {
		t.Fatalf("left panel path after right takes over = %q, want %q", got, want)
	}
}

func TestSyncFollowsCursorMovementOverDirectory(t *testing.T) {
	root := t.TempDir()
	alpha := filepath.Join(root, "alpha")
	beta := filepath.Join(root, "beta")
	for _, p := range []string{alpha, beta} {
		if err := os.Mkdir(p, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	screen := newScreen(t, 80, 24)
	app := newApp(t, screen, root)

	app.model.ActivePanel = ui.PrimaryPanel
	selectPanelEntryByName(t, app.panelByID(ui.PrimaryPanel), "alpha")
	app.dispatch(keymap.ActionPanelToggleSync)
	applyNextInterruptEvent(t, app, screen) // async load, immediate sync-follow mirror
	if got, want := filepath.Clean(app.panelByID(ui.SecondaryPanel).Path.String()), filepath.Clean(alpha); got != want {
		t.Fatalf("right panel after enable = %q, want %q", got, want)
	}

	// Move cursor onto beta and verify the right panel mirrors it.
	selectPanelEntryByName(t, app.panelByID(ui.PrimaryPanel), "beta")
	app.reconcileAfterEvent()
	applyNextInterruptEvent(t, app, screen) // async load, sync-follow mirrors beta

	if got, want := filepath.Clean(app.panelByID(ui.SecondaryPanel).Path.String()), filepath.Clean(beta); got != want {
		t.Fatalf("right panel after move = %q, want %q", got, want)
	}
}

func TestSyncSkipsCursorMovementOverFile(t *testing.T) {
	root := t.TempDir()
	alpha := filepath.Join(root, "alpha")
	if err := os.Mkdir(alpha, 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(root, "notes.txt"))
	screen := newScreen(t, 80, 24)
	app := newApp(t, screen, root)

	app.model.ActivePanel = ui.PrimaryPanel
	selectPanelEntryByName(t, app.panelByID(ui.PrimaryPanel), "alpha")
	app.dispatch(keymap.ActionPanelToggleSync)
	applyNextInterruptEvent(t, app, screen) // async load, immediate sync-follow mirror
	if got, want := filepath.Clean(app.panelByID(ui.SecondaryPanel).Path.String()), filepath.Clean(alpha); got != want {
		t.Fatalf("right panel after enable = %q, want %q", got, want)
	}

	selectPanelEntryByName(t, app.panelByID(ui.PrimaryPanel), "notes.txt")
	app.reconcileAfterEvent()

	if got, want := filepath.Clean(app.panelByID(ui.SecondaryPanel).Path.String()), filepath.Clean(alpha); got != want {
		t.Fatalf("right panel after non-dir hover = %q, want unchanged %q", got, want)
	}
}

func TestQuickViewFollowsDirectoryHighlight(t *testing.T) {
	root := t.TempDir()
	alpha := filepath.Join(root, "alpha")
	if err := os.Mkdir(alpha, 0o755); err != nil {
		t.Fatal(err)
	}
	screen := newScreen(t, 80, 24)
	app := newApp(t, screen, root)
	app.config.UI.KeyRepeatDebounceMS = 0

	app.model.ActivePanel = ui.PrimaryPanel
	selectPanelEntryByName(t, app.panelByID(ui.PrimaryPanel), "alpha")
	inactiveBefore := filepath.Clean(app.panelByID(ui.SecondaryPanel).Path.String())
	app.model.Inactive.QuickView[ui.PrimaryPanel] = true
	app.reconcileAfterEvent()
	drainInterruptEventsUntil(t, app, screen, 2*time.Second, func() bool {
		return !app.model.QuickViewDirOverlay.Loading.Pending()
	})

	if got, want := filepath.Clean(app.model.QuickViewDirOverlay.Path.String()), filepath.Clean(alpha); got != want {
		t.Fatalf("overlay path = %q, want %q", got, want)
	}
	if !app.model.QuickViewDirOverlayActive {
		t.Fatal("quick view dir overlay should be active")
	}
	if got := filepath.Clean(app.panelByID(ui.SecondaryPanel).Path.String()); got != inactiveBefore {
		t.Fatalf("inactive panel path = %q, want unchanged %q", got, inactiveBefore)
	}
	if app.previewCtrl.FilePreviewOpen() {
		t.Fatal("file preview should be closed while quick view shows directory listing")
	}
}

func TestQuickViewFollowsCursorBetweenSubdirectories(t *testing.T) {
	root := t.TempDir()
	alpha := filepath.Join(root, "alpha")
	beta := filepath.Join(root, "beta")
	for _, p := range []string{alpha, beta} {
		if err := os.Mkdir(p, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	screen := newScreen(t, 80, 24)
	app := newApp(t, screen, root)
	app.config.UI.KeyRepeatDebounceMS = 0

	app.model.ActivePanel = ui.PrimaryPanel
	selectPanelEntryByName(t, app.panelByID(ui.PrimaryPanel), "alpha")
	inactiveBefore := filepath.Clean(app.panelByID(ui.SecondaryPanel).Path.String())
	app.model.Inactive.QuickView[ui.PrimaryPanel] = true
	app.reconcileAfterEvent()
	drainInterruptEventsUntil(t, app, screen, 2*time.Second, func() bool {
		return !app.model.QuickViewDirOverlay.Loading.Pending()
	})
	if got, want := filepath.Clean(app.model.QuickViewDirOverlay.Path.String()), filepath.Clean(alpha); got != want {
		t.Fatalf("overlay after alpha = %q, want %q", got, want)
	}
	if got := filepath.Clean(app.panelByID(ui.SecondaryPanel).Path.String()); got != inactiveBefore {
		t.Fatalf("inactive after alpha = %q, want unchanged %q", got, inactiveBefore)
	}

	selectPanelEntryByName(t, app.panelByID(ui.PrimaryPanel), "beta")
	app.reconcileAfterEvent()
	drainInterruptEventsUntil(t, app, screen, 2*time.Second, func() bool {
		return filepath.Clean(app.model.QuickViewDirOverlay.Path.String()) == filepath.Clean(beta) && !app.model.QuickViewDirOverlay.Loading.Pending()
	})
	if got, want := filepath.Clean(app.model.QuickViewDirOverlay.Path.String()), filepath.Clean(beta); got != want {
		t.Fatalf("overlay after beta = %q, want %q", got, want)
	}
	if got := filepath.Clean(app.panelByID(ui.SecondaryPanel).Path.String()); got != inactiveBefore {
		t.Fatalf("inactive after beta = %q, want unchanged %q", got, inactiveBefore)
	}
}

func TestQuickViewShowsPreviewOnFileHighlight(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "notes.txt"))
	screen := newScreen(t, 80, 24)
	app := newApp(t, screen, root)
	app.config.UI.KeyRepeatDebounceMS = 0

	app.model.ActivePanel = ui.PrimaryPanel
	selectPanelEntryByName(t, app.panelByID(ui.PrimaryPanel), "notes.txt")
	app.model.Inactive.QuickView[ui.PrimaryPanel] = true
	app.reconcileAfterEvent()

	if !app.previewCtrl.FilePreviewOpen() {
		t.Fatal("file preview should open for a highlighted file with quick view on")
	}
}

func TestQuickViewPreviewNavDebounceDefersPreviewUntilFlush(t *testing.T) {
	root := t.TempDir()
	notes := filepath.Join(root, "notes.txt")
	readme := filepath.Join(root, "readme.txt")
	writeFile(t, notes)
	writeFile(t, readme)
	screen := newScreen(t, 80, 24)
	app := newApp(t, screen, root)
	app.config.UI.KeyRepeatDebounceMS = 500

	app.model.ActivePanel = ui.PrimaryPanel
	selectPanelEntryByName(t, app.panelByID(ui.PrimaryPanel), "notes.txt")
	app.setQuickView(true)

	app.commandsMu.RLock()
	firstPath := app.model.FilePreview.Path
	app.commandsMu.RUnlock()
	if firstPath != notes {
		t.Fatalf("preview path = %q, want %q", firstPath, notes)
	}

	app.dispatch(keymap.ActionNavDown)
	app.reconcileAfterEvent()

	app.commandsMu.RLock()
	stillPath := app.model.FilePreview.Path
	app.commandsMu.RUnlock()
	if stillPath != notes {
		t.Fatalf("preview path after debounced nav+reconcile = %q, want %q (still coalescing)", stillPath, notes)
	}

	app.previewCtrl.ClearQuickViewNavCoalesce()
	app.reconcileAfterEvent()
	if !app.previewCtrl.FlushQuickViewPreviewNow() {
		t.Fatal("FlushQuickViewPreviewNow should apply deferred preview")
	}

	app.commandsMu.RLock()
	gotPath := app.model.FilePreview.Path
	app.commandsMu.RUnlock()
	if gotPath != readme {
		t.Fatalf("preview path after flush = %q, want %q", gotPath, readme)
	}
}

// TestQuickViewDirToFileDebounceShowsPendingChromeImmediately verifies that navigating from a
// directory entry to a text file, once the debounce flushes, immediately drops the stale
// dir-overlay listing and shows pending file-preview chrome (loading state) rather than
// mirroring the entered directory's listing until the async preview finishes.
func TestQuickViewDirToFileDebounceShowsPendingChromeImmediately(t *testing.T) {
	root := t.TempDir()
	subdir := filepath.Join(root, "bravo")
	if err := os.Mkdir(subdir, 0o755); err != nil {
		t.Fatal(err)
	}
	article := filepath.Join(root, "article.txt")
	writeFile(t, article)
	screen := newScreen(t, 80, 24)
	app := newApp(t, screen, root)
	app.config.UI.KeyRepeatDebounceMS = 500

	// Start with cursor on the directory and quick view open.
	app.model.ActivePanel = ui.PrimaryPanel
	selectPanelEntryByName(t, app.panelByID(ui.PrimaryPanel), "bravo")
	app.setQuickView(true)

	if !app.model.QuickViewDirOverlayActive {
		t.Fatal("dir overlay should be active when cursor is on a directory")
	}

	// Navigate down to the text file; debounce coalesces the preview update.
	app.dispatch(keymap.ActionNavDown)
	app.reconcileAfterEvent()

	// While debounce is active the dir overlay stays (reconcile is skipped).
	if !app.model.QuickViewDirOverlayActive {
		t.Fatal("dir overlay should still be active while debounce is coalescing")
	}

	flushed := app.previewCtrl.FlushQuickViewPreviewNow()
	if !flushed {
		t.Fatal("FlushQuickViewPreviewNow should have applied")
	}

	// After flush: dir overlay must be cleared and the inactive column shows file-preview
	// chrome (pending/loading), never the stale directory listing.
	if app.model.QuickViewDirOverlayActive {
		t.Fatal("dir overlay should be cleared after debounce flush")
	}
	if !app.model.InactiveColumnShowsFilePreview(app.otherBrowserPanelID()) {
		t.Fatal("inactive column should show file-preview chrome immediately after flush")
	}

	app.commandsMu.RLock()
	phase := app.model.FilePreview.Phase
	imagePayload := app.model.FilePreview.ImagePayload
	combinedText := app.model.FilePreview.CombinedText
	app.commandsMu.RUnlock()
	if phase != ui.FilePreviewPhasePending {
		t.Fatalf("file preview phase = %v, want FilePreviewPhasePending", phase)
	}
	if imagePayload != "" {
		t.Fatalf("file preview ImagePayload = %q, want empty", imagePayload)
	}
	if combinedText != "" {
		t.Fatalf("file preview CombinedText = %q, want empty", combinedText)
	}
}

// TestQuickViewDebounceSurvivesPeriodicReconcile verifies that repaints arriving faster than the
// debounce (a running job's progress) do not keep pushing back the preview of a new highlight.
func TestQuickViewDebounceSurvivesPeriodicReconcile(t *testing.T) {
	root := t.TempDir()
	notes := filepath.Join(root, "notes.txt")
	readme := filepath.Join(root, "readme.txt")
	writeFile(t, notes)
	writeFile(t, readme)
	screen := newScreen(t, 80, 24)
	app := newApp(t, screen, root)
	app.config.UI.KeyRepeatDebounceMS = 100

	app.model.ActivePanel = ui.PrimaryPanel
	selectPanelEntryByName(t, app.panelByID(ui.PrimaryPanel), "notes.txt")
	app.setQuickView(true)

	// The highlight changes without a list-nav key, as when a directory is entered.
	selectPanelEntryByName(t, app.panelByID(ui.PrimaryPanel), "readme.txt")
	drainInterruptEventsUntil(t, app, screen, 3*time.Second, func() bool {
		app.reconcileAfterEvent()
		app.commandsMu.RLock()
		defer app.commandsMu.RUnlock()
		return app.model.FilePreview.Path == readme
	})
}

// TestQuickViewWaitsForReloadAfterDelete verifies that a finished job's refresh does not preview
// the highlighted file while the listing still shows it but the job has removed it.
func TestQuickViewWaitsForReloadAfterDelete(t *testing.T) {
	root := t.TempDir()
	notes := filepath.Join(root, "notes.txt")
	readme := filepath.Join(root, "readme.txt")
	writeFile(t, notes)
	writeFile(t, readme)
	screen := newScreen(t, 80, 24)
	app := newApp(t, screen, root)
	preview := func() ui.FilePreviewState {
		app.commandsMu.RLock()
		defer app.commandsMu.RUnlock()
		return app.model.FilePreview
	}

	app.model.ActivePanel = ui.PrimaryPanel
	selectPanelEntryByName(t, app.panelByID(ui.PrimaryPanel), "notes.txt")
	app.setQuickView(true)
	drainInterruptEventsUntil(t, app, screen, 2*time.Second, func() bool {
		return preview().Phase == ui.FilePreviewPhaseDone
	})

	release := make(chan struct{})
	swapFetchListingForAsyncLoad(t, func(ctx context.Context, snap panel.ListingRefreshSnapshot) ([]fsbackend.Entry, pathloc.Path, bool, bool, error) {
		<-release
		return panel.FetchListing(ctx, snap)
	})
	if err := os.Remove(notes); err != nil {
		t.Fatal(err)
	}
	app.dialogCtrl.RefreshBothPanels()
	st := preview()
	close(release)
	if st.Path != notes || st.Phase != ui.FilePreviewPhaseDone {
		t.Fatalf("preview during the reload = {Path:%q Phase:%v}, want the finished one untouched", st.Path, st.Phase)
	}
	drainInterruptEventsUntil(t, app, screen, 2*time.Second, func() bool {
		st := preview()
		if st.ErrorMsg != "" {
			t.Fatalf("preview error %q", st.ErrorMsg)
		}
		return st.Path == readme && st.Phase == ui.FilePreviewPhaseDone
	})
}

func TestQuickViewOffRestoresInactivePanelState(t *testing.T) {
	root := t.TempDir()
	alpha := filepath.Join(root, "alpha")
	child := filepath.Join(root, "child")
	for _, p := range []string{alpha, child} {
		if err := os.Mkdir(p, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	screen := newScreen(t, 80, 24)
	app := newApp(t, screen, root)
	app.config.UI.KeyRepeatDebounceMS = 0

	if err := app.panelByID(ui.SecondaryPanel).Load(child); err != nil {
		t.Fatal(err)
	}
	applyNextInterruptEvent(t, app, screen) // async load, Secondary enters child (settle before quick view tracks it)
	rightBefore := app.panelByID(ui.SecondaryPanel)
	inactivePathBefore := filepath.Clean(rightBefore.Path.String())
	inactiveCursorBefore := rightBefore.Cursor

	app.model.ActivePanel = ui.PrimaryPanel
	selectPanelEntryByName(t, app.panelByID(ui.PrimaryPanel), "alpha")
	app.model.Inactive.QuickView[ui.PrimaryPanel] = true
	app.reconcileAfterEvent()
	drainInterruptEventsUntil(t, app, screen, 2*time.Second, func() bool {
		return !app.model.QuickViewDirOverlay.Loading.Pending()
	})
	if got, want := filepath.Clean(app.model.QuickViewDirOverlay.Path.String()), filepath.Clean(alpha); got != want {
		t.Fatalf("overlay during quick view = %q, want %q", got, want)
	}

	app.dispatch(keymap.ActionFileQuickView)
	if app.model.Inactive.QuickView[ui.PrimaryPanel] {
		t.Fatal("quick view should be disabled after toggle")
	}
	if app.previewCtrl.FilePreviewOpen() {
		t.Fatal("file preview should be closed after quick view off")
	}
	if app.model.QuickViewDirOverlayActive {
		t.Fatal("dir overlay should be cleared after quick view off")
	}
	rightAfter := app.panelByID(ui.SecondaryPanel)
	if got, want := filepath.Clean(rightAfter.Path.String()), inactivePathBefore; got != want {
		t.Fatalf("inactive path after quick view off = %q, want pre-quick-view %q", got, want)
	}
	if rightAfter.Cursor != inactiveCursorBefore {
		t.Fatalf("inactive cursor after quick view off = %d, want %d", rightAfter.Cursor, inactiveCursorBefore)
	}
}

func TestQuickViewDirDoesNotMoveOpenInOtherPanelIndicator(t *testing.T) {
	root := t.TempDir()
	alpha := filepath.Join(root, "alpha")
	child := filepath.Join(root, "child")
	for _, p := range []string{alpha, child} {
		if err := os.Mkdir(p, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	screen := newScreen(t, 80, 24)
	app := newApp(t, screen, root)
	app.config.UI.KeyRepeatDebounceMS = 0

	if err := app.panelByID(ui.SecondaryPanel).Load(child); err != nil {
		t.Fatal(err)
	}
	applyNextInterruptEvent(t, app, screen) // async load, Secondary enters child
	app.model.ActivePanel = ui.PrimaryPanel
	selectPanelEntryByName(t, app.panelByID(ui.PrimaryPanel), "alpha")
	app.model.Inactive.QuickView[ui.PrimaryPanel] = true
	app.reconcileAfterEvent()
	app.render()

	openIcon := app.styles.FolderIcon(theme.FolderIconOpen)
	w, _ := screen.Size()
	leftHalf := w / 2
	var childRowHasOpen, alphaRowHasOpen bool
	for y := 1; y < 20; y++ {
		row := screenLine(screen, y, leftHalf)
		if strings.Contains(row, "child") && strings.Contains(row, openIcon) {
			childRowHasOpen = true
		}
		if strings.Contains(row, "alpha") && strings.Contains(row, openIcon) {
			alphaRowHasOpen = true
		}
	}
	if !childRowHasOpen {
		t.Fatal("open-in-other-panel icon should stay on child row matching real inactive path")
	}
	if alphaRowHasOpen {
		t.Fatal("open-in-other-panel icon should not move to alpha row while quick view previews alpha on inactive column")
	}
}

func TestSyncDoesNotFollowFromNonDriverActivePanel(t *testing.T) {
	root := t.TempDir()
	alpha := filepath.Join(root, "alpha")
	beta := filepath.Join(root, "beta")
	for _, p := range []string{alpha, beta} {
		if err := os.Mkdir(p, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	screen := newScreen(t, 80, 24)
	app := newApp(t, screen, root)

	app.model.ActivePanel = ui.PrimaryPanel
	selectPanelEntryByName(t, app.panelByID(ui.PrimaryPanel), "alpha")
	app.dispatch(keymap.ActionPanelToggleSync)
	rightAfterEnable := filepath.Clean(app.panelByID(ui.SecondaryPanel).Path.String())

	// Switch focus to the non-driver (right) panel and move its cursor.
	app.dispatch(keymap.ActionPanelSwitch)
	if app.model.ActivePanel != ui.SecondaryPanel {
		t.Fatalf("ActivePanel after switch = %d, want SecondaryPanel", app.model.ActivePanel)
	}
	if !app.model.Inactive.Sync || app.model.Inactive.SyncDriver != ui.PrimaryPanel {
		t.Fatalf("Tab should not change Sync state; got (enabled=%v panel=%d), want (true, PrimaryPanel)", app.model.Inactive.Sync, app.model.Inactive.SyncDriver)
	}
	selectPanelEntryByName(t, app.panelByID(ui.PrimaryPanel), "beta")
	app.reconcileAfterEvent()

	if got := filepath.Clean(app.panelByID(ui.SecondaryPanel).Path.String()); got != rightAfterEnable {
		t.Fatalf("right panel changed while non-driver was active: got %q, want unchanged %q", got, rightAfterEnable)
	}
}

// Regression: bookmark / history-picker navigation jumps the active panel via
// navigatePanelToDirectory (which loads, then would historically need its own sync
// trigger). With the post-event reconciler, the next reconcileAfterEvent re-mirrors
// the follower automatically — proving the chokepoint catches paths that bypass dispatch.
func TestSyncFollowsBookmarkLikeNavigationFromActivePanel(t *testing.T) {
	root := t.TempDir()
	alpha := filepath.Join(root, "alpha")
	beta := filepath.Join(root, "beta")
	betaChild := filepath.Join(beta, "child")
	if err := os.MkdirAll(betaChild, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(alpha, 0o755); err != nil {
		t.Fatal(err)
	}
	screen := newScreen(t, 80, 24)
	app := newApp(t, screen, root)

	app.model.ActivePanel = ui.PrimaryPanel
	selectPanelEntryByName(t, app.panelByID(ui.PrimaryPanel), "alpha")
	app.dispatch(keymap.ActionPanelToggleSync)
	applyNextInterruptEvent(t, app, screen) // async load, immediate sync-follow mirror
	if got, want := filepath.Clean(app.panelByID(ui.SecondaryPanel).Path.String()), filepath.Clean(alpha); got != want {
		t.Fatalf("right panel after enable = %q, want %q", got, want)
	}

	// Simulate a bookmark/history jump: navigate the active panel to /beta.
	if err := app.navigatePanelToDirectory(ui.PrimaryPanel, beta, ""); err != nil {
		t.Fatalf("navigatePanelToDirectory: %v", err)
	}
	// applyNextInterruptEvent itself now runs reconcileAfterEvent after applying each event
	// (mirroring Run()'s loop for every event, interrupts included — see its doc comment), and
	// each application can itself schedule a further async mirror (render() re-checks sync-follow,
	// same as the reconcile pass does) — so rather than guess an exact event count, drain
	// repeatedly until Secondary actually settles on its final target.
	drainInterruptEventsUntil(t, app, screen, 2*time.Second, func() bool {
		return filepath.Clean(app.panelByID(ui.SecondaryPanel).Path.String()) == filepath.Clean(betaChild)
	})

	// Cursor in /beta lands on "child" (only entry); sync should mirror it.
	if got, want := filepath.Clean(app.panelByID(ui.SecondaryPanel).Path.String()), filepath.Clean(betaChild); got != want {
		t.Fatalf("right panel after bookmark-like jump = %q, want %q (sync should re-mirror)", got, want)
	}
}

// Regression guard: when the inactive (follower) panel changes directory by other means
// (e.g. an out-of-band Load), sync must NOT trigger from it because only the driver-while-active
// fires sync hops.
func TestSyncDoesNotFollowWhenInactivePanelChangesDirectory(t *testing.T) {
	root := t.TempDir()
	alpha := filepath.Join(root, "alpha")
	beta := filepath.Join(root, "beta")
	for _, p := range []string{alpha, beta} {
		if err := os.Mkdir(p, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	screen := newScreen(t, 80, 24)
	app := newApp(t, screen, root)

	app.model.ActivePanel = ui.PrimaryPanel
	selectPanelEntryByName(t, app.panelByID(ui.PrimaryPanel), "alpha")
	app.dispatch(keymap.ActionPanelToggleSync)
	leftBefore := filepath.Clean(app.panelByID(ui.PrimaryPanel).Path.String())

	// Mutate the follower (right) panel directly. The driver (left) is still active and
	// has not moved its cursor, so the left panel should stay put even after reconcile.
	if err := app.panelByID(ui.SecondaryPanel).Load(beta); err != nil {
		t.Fatalf("Load: %v", err)
	}
	app.reconcileAfterEvent()

	if got := filepath.Clean(app.panelByID(ui.PrimaryPanel).Path.String()); got != leftBefore {
		t.Fatalf("left panel changed because follower moved: got %q, want %q", got, leftBefore)
	}
}

// Regression-by-design: the Insert key (panel.select-toggle) calls
// ToggleSelectionAndAdvance, which moves the cursor down by one. With the previous
// per-call-site wiring this branch had no syncFollowFromActive() call, so sync
// would have silently gone stale. The post-event reconciler catches it for free.
func TestSyncFollowsAfterSelectToggleAdvance(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"alpha", "beta"} {
		if err := os.Mkdir(filepath.Join(root, name), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	screen := newScreen(t, 80, 24)
	app := newApp(t, screen, root)

	app.model.ActivePanel = ui.PrimaryPanel
	selectPanelEntryByName(t, app.panelByID(ui.PrimaryPanel), "alpha")
	app.dispatch(keymap.ActionPanelToggleSync)
	applyNextInterruptEvent(t, app, screen) // async load, immediate sync-follow mirror
	if got, want := filepath.Clean(app.panelByID(ui.SecondaryPanel).Path.String()), filepath.Clean(filepath.Join(root, "alpha")); got != want {
		t.Fatalf("right panel after enable = %q, want %q", got, want)
	}

	// Insert: toggle selection on alpha and advance cursor to beta.
	app.dispatch(keymap.ActionPanelSelectToggle)
	app.reconcileAfterEvent()
	applyNextInterruptEvent(t, app, screen) // async load, sync-follow mirrors beta

	if got, want := filepath.Clean(app.panelByID(ui.SecondaryPanel).Path.String()), filepath.Clean(filepath.Join(root, "beta")); got != want {
		t.Fatalf("right panel after Insert advance = %q, want %q (reconciler should mirror new highlight)", got, want)
	}
}

func TestSyncFollowSkipsHistoryRecordingOnFollower(t *testing.T) {
	root := t.TempDir()
	alpha := filepath.Join(root, "alpha")
	beta := filepath.Join(root, "beta")
	for _, p := range []string{alpha, beta} {
		if err := os.Mkdir(p, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	screen := newScreen(t, 80, 24)
	app := newApp(t, screen, root)

	app.model.ActivePanel = ui.PrimaryPanel
	rightHistoryAtStart := append([]string(nil), app.panelByID(ui.SecondaryPanel).History...)

	selectPanelEntryByName(t, app.panelByID(ui.PrimaryPanel), "alpha")
	app.dispatch(keymap.ActionPanelToggleSync)
	applyNextInterruptEvent(t, app, screen) // async load, immediate sync-follow mirror
	selectPanelEntryByName(t, app.panelByID(ui.PrimaryPanel), "beta")
	app.reconcileAfterEvent()
	applyNextInterruptEvent(t, app, screen) // async load, sync-follow mirrors beta

	right := app.panelByID(ui.SecondaryPanel)
	if got, want := filepath.Clean(right.PathString()), filepath.Clean(beta); got != want {
		t.Fatalf("right panel path = %q, want %q", got, want)
	}
	// Sync hops use Load (not NavigateTo), so the follower's directory history must remain untouched
	// beyond whatever it already had at startup.
	if len(right.History) != len(rightHistoryAtStart) {
		t.Fatalf("right history length = %d, want %d (sync should not record history)", len(right.History), len(rightHistoryAtStart))
	}
}

// quickViewDiskSortFixture lists root with two scanned subdirectories whose rows sort differently
// by name and by disk total, with the driver already latched into disk-total ordering.
func quickViewDiskSortFixture(t *testing.T, dirs ...string) (*App, *panel.State, tcell.Screen) {
	t.Helper()
	root := t.TempDir()
	screen := newScreen(t, 80, 24)
	for _, dir := range dirs {
		for _, child := range []string{"anchor", "meadow"} {
			if err := os.MkdirAll(filepath.Join(root, dir, child), 0o755); err != nil {
				t.Fatal(err)
			}
		}
	}
	app := newApp(t, screen, root)
	app.config.UI.KeyRepeatDebounceMS = 0
	driver := app.panelByID(ui.PrimaryPanel)
	follower := app.panelByID(ui.SecondaryPanel)
	if err := follower.NavigateTo(t.TempDir(), "", app.panelViewportRows(ui.SecondaryPanel)); err != nil {
		t.Fatalf("NavigateTo: %v", err)
	}
	drainInterruptEventsUntil(t, app, screen, 2*time.Second, func() bool { return !follower.Loading.Pending() })
	for _, dir := range dirs {
		app.disk.engine.SetSize(filepath.Join(root, dir), 1, 300)
		app.disk.engine.SetSize(filepath.Join(root, dir, "anchor"), 1, 100)
		app.disk.engine.SetSize(filepath.Join(root, dir, "meadow"), 1, 200)
	}
	driver.Sort.DiskUsageIdleSizeSort = true
	app.setDiskUsageShown(true)
	driver.IdleDiskTotalsSort = true
	app.model.ActivePanel = ui.PrimaryPanel
	app.model.Inactive.QuickView[ui.PrimaryPanel] = true
	return app, driver, screen
}

func overlayEntryNames(app *App) []string {
	return entryNames(app.model.QuickViewDirOverlay.Entries)
}

// The overlay must paint disk-total sort state from its first frame: a pending frame that falls
// back to the name sort shows the wrong sort column until the listing lands.
func TestQuickViewDirOverlayKeepsDiskSortWhileLoading(t *testing.T) {
	app, driver, screen := quickViewDiskSortFixture(t, "harbor", "lantern", "pantry")
	ov := &app.model.QuickViewDirOverlay
	landed := func() bool { return !ov.Loading.Pending() }

	selectPanelEntryByName(t, driver, "harbor")
	app.reconcileAfterEvent()
	if !ov.Loading.Pending() || !ov.IdleDiskTotalsSort {
		t.Fatalf("first frame: pending=%v idleDiskTotals=%v, want both true", ov.Loading.Pending(), ov.IdleDiskTotalsSort)
	}
	drainInterruptEventsUntil(t, app, screen, 2*time.Second, landed)
	if got := strings.Join(overlayEntryNames(app), ","); got != "meadow,anchor" {
		t.Fatalf("landed order = %q, want disk-total order", got)
	}

	selectPanelEntryByName(t, driver, "lantern")
	app.reconcileAfterEvent()
	if !ov.Loading.Pending() || !ov.IdleDiskTotalsSort {
		t.Fatalf("held frame: pending=%v idleDiskTotals=%v, want both true", ov.Loading.Pending(), ov.IdleDiskTotalsSort)
	}
	drainInterruptEventsUntil(t, app, screen, 2*time.Second, landed)
	if got := strings.Join(overlayEntryNames(app), ","); got != "meadow,anchor" {
		t.Fatalf("landed order = %q, want disk-total order", got)
	}

	// An empty directory has no order of its own, so the frame after it takes the driver's.
	for _, child := range []string{"anchor", "meadow"} {
		if err := os.Remove(filepath.Join(driver.PathString(), "pantry", child)); err != nil {
			t.Fatal(err)
		}
	}
	selectPanelEntryByName(t, driver, "pantry")
	app.reconcileAfterEvent()
	drainInterruptEventsUntil(t, app, screen, 2*time.Second, landed)
	if len(ov.Entries) != 0 {
		t.Fatalf("pantry should be empty, got %d rows", len(ov.Entries))
	}
	selectPanelEntryByName(t, driver, "harbor")
	app.reconcileAfterEvent()
	if !ov.Loading.Pending() || !ov.IdleDiskTotalsSort {
		t.Fatalf("frame after an empty directory: pending=%v idleDiskTotals=%v, want both true", ov.Loading.Pending(), ov.IdleDiskTotalsSort)
	}
}

// A directory the scan skips must not hold the overlay in name order: the real panel listing the
// same directory already sorts by disk totals.
func TestQuickViewDirOverlaySortsByDiskTotalsWithExcludedChild(t *testing.T) {
	app, driver, screen := quickViewDiskSortFixture(t, "harbor")
	skipped := filepath.Join(driver.PathString(), "harbor", "bramble")
	if err := os.Mkdir(skipped, 0o755); err != nil {
		t.Fatal(err)
	}
	app.disk.engine.MarkExcluded(skipped)

	selectPanelEntryByName(t, driver, "harbor")
	app.reconcileAfterEvent()
	drainInterruptEventsUntil(t, app, screen, 2*time.Second, func() bool {
		return !app.model.QuickViewDirOverlay.Loading.Pending()
	})
	if got := strings.Join(overlayEntryNames(app), ","); got != "meadow,anchor,bramble" {
		t.Fatalf("landed order = %q, want disk-total order with the excluded directory last", got)
	}
}

// Quick view belongs to a panel: each keeps its own through focus switches and the other's toggle,
// and hiding the inactive panel only pauses it.
func TestQuickViewIsPerPanelAndSurvivesHiding(t *testing.T) {
	left, right := t.TempDir(), t.TempDir()
	writeFile(t, filepath.Join(left, "lantern.txt"))
	writeFile(t, filepath.Join(right, "meadow.txt"))
	screen := newScreen(t, 100, 24)
	opts := testOptions(left)
	opts.StartPaths = []string{left, right}
	app := newTestApp(t, screen, opts)
	drainInterruptEventsUntil(t, app, screen, 2*time.Second, func() bool {
		return !app.model.Primary.Loading.Pending() && !app.model.Secondary.Loading.Pending()
	})
	selectPanelEntryByName(t, &app.model.Primary, "lantern.txt")
	selectPanelEntryByName(t, &app.model.Secondary, "meadow.txt")
	check := func(step string, on [2]bool, previewed string) {
		t.Helper()
		app.reconcileAfterEvent()
		if app.model.Inactive.QuickView != on {
			t.Fatalf("%s: quick view = %v, want %v", step, app.model.Inactive.QuickView, on)
		}
		if open := app.previewCtrl.FilePreviewOpen(); open != (previewed != "") {
			t.Fatalf("%s: preview open = %v", step, open)
		}
		if previewed != "" && filepath.Base(app.model.FilePreview.Path) != previewed {
			t.Fatalf("%s: previews %q, want %q", step, app.model.FilePreview.Path, previewed)
		}
	}
	both := [2]bool{true, true}
	app.dispatch(keymap.ActionFileQuickView)
	check("on left", [2]bool{true, false}, "lantern.txt")
	app.dispatch(keymap.ActionPanelSwitch)
	check("to right", [2]bool{true, false}, "")
	app.dispatch(keymap.ActionFileQuickView)
	check("on right", both, "meadow.txt")
	app.dispatch(keymap.ActionPanelSwitch)
	check("back to left", both, "lantern.txt")
	app.model.FocusPanel(ui.SecondaryPanel) // as a dialog does, without switchPanel
	check("focused by a dialog", both, "meadow.txt")
	app.dispatch(keymap.ActionPanelToggleHideInactive)
	check("hidden", both, "")
	if !app.model.Inactive.Hidden {
		t.Fatal("inactive panel should be hidden")
	}
	app.dispatch(keymap.ActionPanelToggleHideInactive)
	check("shown", both, "meadow.txt")
	app.dispatch(keymap.ActionPanelToggleHideInactive)
	app.dispatch(keymap.ActionFileQuickView)
	check("quick view key while hidden", both, "meadow.txt")
	app.dispatch(keymap.ActionPanelToggleHideInactive)
	app.dispatch(keymap.ActionPanelSwitch)
	check("switch while hidden", both, "lantern.txt")
	app.dispatch(keymap.ActionFileQuickView)
	check("off left", [2]bool{false, true}, "")
}

// A quick view paused by a focus switch leaves the panel now active alone.
func TestPausedQuickViewLeavesTheActivePanelAlone(t *testing.T) {
	app := testAppMinimal(t)
	app.config.Carousel.AutohideInactivePanel = true
	app.model.Inactive.QuickView[ui.PrimaryPanel] = true
	app.model.ActivePanel = ui.SecondaryPanel
	app.model.Secondary.CarouselMode = true
	if !app.carouselAutohideInactivePanel() {
		t.Error("carousel autohide should work beside a paused quick view")
	}
	if app.model.Inactive.Previews(ui.SecondaryPanel) {
		t.Error("the active carousel should keep its preview column")
	}
	if app.previewCtrl.TryDispatchQuickViewPreviewScroll(keymap.ActionFileQuickViewPreviewPageDown) {
		t.Error("preview paging should do nothing without a preview")
	}
}

// Sync waits while its follower is hidden and catches up when it is back.
func TestSyncWaitsWhileInactivePanelHidden(t *testing.T) {
	root := t.TempDir()
	for _, dir := range []string{"harbor", "willow"} {
		if err := os.Mkdir(filepath.Join(root, dir), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	screen := newScreen(t, 80, 24)
	app := newApp(t, screen, root)
	follower := &app.model.Secondary
	at := func(dir string) func() bool {
		return func() bool { return follower.PathString() == filepath.Join(root, dir) }
	}
	selectPanelEntryByName(t, &app.model.Primary, "harbor")
	app.dispatch(keymap.ActionPanelToggleSync)
	drainInterruptEventsUntil(t, app, screen, 2*time.Second, at("harbor"))
	app.dispatch(keymap.ActionPanelToggleHideInactive)
	selectPanelEntryByName(t, &app.model.Primary, "willow")
	app.reconcileAfterEvent()
	if !app.model.Inactive.Sync || follower.Loading.Pending() || !at("harbor")() {
		t.Fatalf("hidden follower: sync %v, path %q", app.model.Inactive.Sync, follower.PathString())
	}
	app.dispatch(keymap.ActionPanelToggleHideInactive)
	app.reconcileAfterEvent()
	drainInterruptEventsUntil(t, app, screen, 2*time.Second, at("willow"))
}
