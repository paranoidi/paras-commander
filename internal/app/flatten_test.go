package app

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/gdamore/tcell/v3"
	dialogctrl "github.com/paranoidi/paras-commander/internal/apphandler/dialog"
	"github.com/paranoidi/paras-commander/internal/jobs"
	"github.com/paranoidi/paras-commander/internal/theme"
	"github.com/paranoidi/paras-commander/internal/ui"
	"github.com/paranoidi/paras-commander/internal/ui/dialog"
	"github.com/paranoidi/paras-commander/internal/ui/menu"

	"github.com/paranoidi/paras-commander/internal/tcellshim"
)

func flattenDialogTestSetup(t *testing.T) (app *App, activeDir, inactiveDir string) {
	t.Helper()
	dir := t.TempDir()
	activeDir = filepath.Join(dir, "active")
	inactiveDir = filepath.Join(dir, "inactive")
	root := filepath.Join(dir, "source")
	for _, p := range []string{activeDir, inactiveDir, root} {
		if err := os.Mkdir(p, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	screen := newScreen(t, 80, 24)
	app = newApp(t, screen, dir)
	if err := app.focusedPanel().Load(activeDir); err != nil {
		t.Fatal(err)
	}
	applyNextInterruptEvent(t, app, screen) // async load, active panel enters activeDir
	if err := app.otherBrowserPanel().Load(inactiveDir); err != nil {
		t.Fatal(err)
	}
	applyNextInterruptEvent(t, app, screen) // async load, inactive panel enters inactiveDir
	app.focusedPanel().SelectedPaths = map[string]bool{filepath.Clean(root): true}
	resolveSelection(t, app.focusedPanel())
	app.dialogCtrl.OpenFlattenDialog()
	if !app.model.FlattenDialog.Open {
		t.Fatal("flatten dialog should be open")
	}
	return app, activeDir, inactiveDir
}

func footerHasHint(keys []menu.FunctionKey, hint, keyLabel string) bool {
	for _, fk := range keys {
		if fk.Hint == hint && fk.KeyLabel == keyLabel {
			return true
		}
	}
	return false
}

func TestFlattenDestinationTargetPanel(t *testing.T) {
	app, _, inactiveDir := flattenDialogTestSetup(t)

	// Default destination is the active (Primary) panel's path.
	app.dialogCtrl.ApplyFlattenDestinationPathValidation()
	if !app.model.DestinationTargetPrimary {
		t.Fatal("expected Primary panel marked as destination target")
	}
	if app.model.DestinationTargetSecondary {
		t.Fatal("Secondary panel should not be marked as destination target")
	}

	// Retyping the destination to the inactive (Secondary) panel's path flips the target.
	app.model.FlattenDialog.Destination.Value = inactiveDir
	app.dialogCtrl.ApplyFlattenDestinationPathValidation()
	if !app.model.DestinationTargetSecondary {
		t.Fatal("expected Secondary panel marked as destination target")
	}
	if app.model.DestinationTargetPrimary {
		t.Fatal("Primary panel should no longer be marked as destination target")
	}

	app.dialogCtrl.CloseFlattenDialog()
	if app.model.DestinationTargetPrimary || app.model.DestinationTargetSecondary {
		t.Fatal("closing the dialog should clear destination target panels")
	}
}

func TestFlattenDestinationTargetPanelWarningBorderColor(t *testing.T) {
	app, _, inactiveDir := flattenDialogTestSetup(t)
	app.model.FlattenDialog.Destination.Value = inactiveDir
	app.dialogCtrl.ApplyFlattenDestinationPathValidation()
	app.render()

	width, height := app.screen.Size()
	layout := app.layoutForTerminalSize(width, height)
	wantFG, _, _ := tcellshim.StyleParts(theme.Default().PanelTargetWarningFrame)
	_, secStyle, _ := app.screen.Get(layout.Secondary.X, layout.Secondary.Y)
	if secFG, _, _ := tcellshim.StyleParts(secStyle); secFG != wantFG {
		t.Fatalf("Secondary panel border fg = %v, want warning target frame fg %v", secFG, wantFG)
	}
}

func TestFlattenMixedSelectionShowsError(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	filePath := filepath.Join(dir, "alpha.txt")
	if err := os.WriteFile(filePath, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	subDir := filepath.Join(dir, "bravo")
	if err := os.Mkdir(subDir, 0o755); err != nil {
		t.Fatal(err)
	}

	screen := newScreen(t, 80, 24)
	app := newApp(t, screen, dir)
	p := app.focusedPanel()
	p.SelectedPaths = map[string]bool{
		filepath.Clean(filePath): true,
		filepath.Clean(subDir):   true,
	}

	resolveSelection(t, app.focusedPanel())
	app.dialogCtrl.OpenFlattenDialog()
	if app.model.FlattenDialog.Open {
		t.Fatal("flatten dialog should not open for mixed selection")
	}
	if app.model.MessageUrgency != ui.MessageUrgencyError {
		t.Fatalf("urgency = %v, want error", app.model.MessageUrgency)
	}
}

func TestFileMenuFlattenOpensDialog(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	sub := filepath.Join(dir, "charlie")
	if err := os.Mkdir(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	dst := filepath.Join(dir, "delta")
	if err := os.Mkdir(dst, 0o755); err != nil {
		t.Fatal(err)
	}

	screen := newScreen(t, 80, 24)
	app := newApp(t, screen, dir)
	if err := app.focusedPanel().Load(dir); err != nil {
		t.Fatal(err)
	}
	if err := app.otherBrowserPanel().Load(dst); err != nil {
		t.Fatal(err)
	}
	p := app.focusedPanel()
	p.SelectedPaths = map[string]bool{filepath.Clean(sub): true}

	activateFileMenuItem(t, app, 'F')
	if !app.model.FlattenDialog.Open {
		t.Fatal("flatten dialog should be open")
	}
	if app.model.FlattenDialog.Destination.Value != dialogctrl.TransferPrefilledDestination(dir).Value {
		t.Fatalf("destination = %q, want %q", app.model.FlattenDialog.Destination.Value, dialogctrl.TransferPrefilledDestination(dir).Value)
	}
	if app.model.FlattenDialog.Recursive {
		t.Fatal("recursive should default false")
	}
	if !app.model.FlattenDialog.RemoveEmpty {
		t.Fatal("remove empty should default true")
	}
	if !app.model.FlattenDialog.FocusOnDest() {
		t.Fatalf("Focus = %q, want the destination row", app.model.FlattenDialog.Focus)
	}
}

func TestFlattenConfirmQueuesJob(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	root := filepath.Join(dir, "echo")
	dst := filepath.Join(dir, "foxtrot")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "golf.txt"), []byte("1"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(dst, 0o755); err != nil {
		t.Fatal(err)
	}

	screen := newScreen(t, 80, 24)
	app := newApp(t, screen, dir)
	app.stopWorker()
	if err := app.focusedPanel().Load(dir); err != nil {
		t.Fatal(err)
	}
	if err := app.otherBrowserPanel().Load(dst); err != nil {
		t.Fatal(err)
	}
	p := app.focusedPanel()
	p.SelectedPaths = map[string]bool{filepath.Clean(root): true}

	resolveSelection(t, app.focusedPanel())
	app.dialogCtrl.OpenFlattenDialog()
	app.dialogCtrl.HandleFlattenDialogKey(tcell.NewEventKey(tcell.KeyEnter, "", tcell.ModNone))
	// Enter starts RemoteFileOpFlattenProbe; apply it before asserting close/job.
	drainInterruptEventsUntil(t, app, screen, 2*time.Second, func() bool {
		return !app.model.FlattenDialog.Open
	})

	if app.model.FlattenDialog.Open {
		t.Fatal("dialog should close after Enter on OK")
	}
	all := app.jobState.AllJobs()
	if len(all) != 1 {
		t.Fatalf("jobs = %d, want 1", len(all))
	}
	if all[0].Type != jobs.TypeFlatten {
		t.Fatalf("job type = %v, want flatten", all[0].Type)
	}
	if len(all[0].Sources) != 1 {
		t.Fatalf("sources = %d, want 1 child", len(all[0].Sources))
	}
}

func TestFlattenDestinationFooterShowsActiveAndInactive(t *testing.T) {
	t.Parallel()
	app, _, _ := flattenDialogTestSetup(t)
	if !app.model.FlattenDialog.FocusOnDest() {
		t.Fatalf("Focus = %q, want the destination", app.model.FlattenDialog.Focus)
	}
	keys := app.activeFooterKeys()
	if !footerHasHint(keys, "Path ◄", "S-←") {
		t.Fatalf("footer = %+v, want Active S-← hint", keys)
	}
	if !footerHasHint(keys, "Path ►", "S-→") {
		t.Fatalf("footer = %+v, want Inactive S-→ hint", keys)
	}
}

func TestFlattenDestinationShortcutShiftLeftSetsActivePath(t *testing.T) {
	t.Parallel()
	app, activeDir, inactiveDir := flattenDialogTestSetup(t)
	wantActive := dialogctrl.TransferPrefilledDestination(activeDir).Value
	if app.model.FlattenDialog.Destination.Value != wantActive {
		t.Fatalf("initial destination = %q, want %q", app.model.FlattenDialog.Destination.Value, wantActive)
	}
	app.dialogCtrl.HandleFlattenDialogKey(tcell.NewEventKey(tcell.KeyRight, "", tcell.ModShift))
	wantInactive := dialogctrl.TransferPrefilledDestination(inactiveDir).Value
	if app.model.FlattenDialog.Destination.Value != wantInactive {
		t.Fatalf("after Shift+Right destination = %q, want %q", app.model.FlattenDialog.Destination.Value, wantInactive)
	}
	app.dialogCtrl.HandleFlattenDialogKey(tcell.NewEventKey(tcell.KeyLeft, "", tcell.ModShift))
	if app.model.FlattenDialog.Destination.Value != wantActive {
		t.Fatalf("after Shift+Left destination = %q, want %q", app.model.FlattenDialog.Destination.Value, wantActive)
	}
}

func TestFlattenDestinationShortcutShiftRightSetsInactivePath(t *testing.T) {
	t.Parallel()
	app, _, inactiveDir := flattenDialogTestSetup(t)
	wantInactive := dialogctrl.TransferPrefilledDestination(inactiveDir).Value
	app.dialogCtrl.HandleFlattenDialogKey(tcell.NewEventKey(tcell.KeyRight, "", tcell.ModShift))
	if app.model.FlattenDialog.Destination.Value != wantInactive {
		t.Fatalf("destination = %q, want %q", app.model.FlattenDialog.Destination.Value, wantInactive)
	}
}

func TestFlattenDestinationShortcutsNoOpWhenUnfocused(t *testing.T) {
	t.Parallel()
	app, _, _ := flattenDialogTestSetup(t)
	want := app.model.FlattenDialog.Destination.Value
	app.dialogCtrl.HandleFlattenDialogKey(tcell.NewEventKey(tcell.KeyDown, "", tcell.ModNone))
	if app.model.FlattenDialog.Focus != dialog.FlattenRecursive {
		t.Fatalf("Focus = %q, want recursive", app.model.FlattenDialog.Focus)
	}
	keys := app.activeFooterKeys()
	if footerHasHint(keys, "Path ◄", "S-←") || footerHasHint(keys, "Path ►", "S-→") {
		t.Fatalf("footer = %+v, must not show Active/Inactive when destination unfocused", keys)
	}
	app.dialogCtrl.HandleFlattenDialogKey(tcell.NewEventKey(tcell.KeyLeft, "", tcell.ModShift))
	if app.model.FlattenDialog.Destination.Value != want {
		t.Fatalf("Shift+Left destination = %q, want unchanged %q", app.model.FlattenDialog.Destination.Value, want)
	}
	app.dialogCtrl.HandleFlattenDialogKey(tcell.NewEventKey(tcell.KeyRight, "", tcell.ModShift))
	if app.model.FlattenDialog.Destination.Value != want {
		t.Fatalf("Shift+Right destination = %q, want unchanged %q", app.model.FlattenDialog.Destination.Value, want)
	}
}

func TestFlattenInactivePanelIsSourceUsesActive(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	activeDir := filepath.Join(dir, "active")
	sourceDir := filepath.Join(dir, "source")
	for _, p := range []string{activeDir, sourceDir} {
		if err := os.Mkdir(p, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	screen := newScreen(t, 80, 24)
	app := newApp(t, screen, dir)
	if err := app.focusedPanel().Load(activeDir); err != nil {
		t.Fatal(err)
	}
	applyNextInterruptEvent(t, app, screen) // async load, active panel enters activeDir
	// inactive panel is navigated into the directory being flattened
	if err := app.otherBrowserPanel().Load(sourceDir); err != nil {
		t.Fatal(err)
	}
	applyNextInterruptEvent(t, app, screen) // async load, inactive panel enters sourceDir
	app.focusedPanel().SelectedPaths = map[string]bool{filepath.Clean(sourceDir): true}
	resolveSelection(t, app.focusedPanel())
	app.dialogCtrl.OpenFlattenDialog()
	if !app.model.FlattenDialog.Open {
		t.Fatal("flatten dialog should be open")
	}
	want := dialogctrl.TransferPrefilledDestination(activeDir).Value
	if app.model.FlattenDialog.Destination.Value != want {
		t.Fatalf("destination = %q, want active panel %q", app.model.FlattenDialog.Destination.Value, want)
	}
}

func TestFlattenDefaultLocationActivePrefill(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	activeDir := filepath.Join(dir, "active")
	inactiveDir := filepath.Join(dir, "inactive")
	root := filepath.Join(dir, "source")
	for _, p := range []string{activeDir, inactiveDir, root} {
		if err := os.Mkdir(p, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	screen := newScreen(t, 80, 24)
	app := newApp(t, screen, dir)
	app.config.Operations.FlattenDefaultLocation = "active"
	if err := app.focusedPanel().Load(activeDir); err != nil {
		t.Fatal(err)
	}
	applyNextInterruptEvent(t, app, screen) // async load, active panel enters activeDir
	if err := app.otherBrowserPanel().Load(inactiveDir); err != nil {
		t.Fatal(err)
	}
	applyNextInterruptEvent(t, app, screen) // async load, inactive panel enters inactiveDir
	app.focusedPanel().SelectedPaths = map[string]bool{filepath.Clean(root): true}
	resolveSelection(t, app.focusedPanel())
	app.dialogCtrl.OpenFlattenDialog()
	want := dialogctrl.TransferPrefilledDestination(activeDir).Value
	if app.model.FlattenDialog.Destination.Value != want {
		t.Fatalf("destination = %q, want active panel %q", app.model.FlattenDialog.Destination.Value, want)
	}
}
