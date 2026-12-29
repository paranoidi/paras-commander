package app

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v3"
	dialogctrl "github.com/paranoidi/paras-commander/internal/apphandler/dialog"
	"github.com/paranoidi/paras-commander/internal/config"
	"github.com/paranoidi/paras-commander/internal/keymap"
	"github.com/paranoidi/paras-commander/internal/tcelltest"
	"github.com/paranoidi/paras-commander/internal/theme"
	"github.com/paranoidi/paras-commander/internal/ui"
	"github.com/paranoidi/paras-commander/internal/ui/dialog"
	"github.com/paranoidi/paras-commander/internal/ui/dialog/dlg"

	"github.com/paranoidi/paras-commander/internal/tcellshim"
)

func TestActivateMoveActionSamePanelPathOpensMoveDialog(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "river.txt"))
	screen := newScreen(t, 80, 24)
	app := newApp(t, screen, dir)
	// newApp leaves both panels on dir — previously F6/ActivateMoveAction routed to rename.
	if app.focusedPanel().PathString() != app.otherBrowserPanel().PathString() {
		t.Fatalf("panels paths = %q / %q, want same for this regression",
			app.focusedPanel().PathString(), app.otherBrowserPanel().PathString())
	}
	if len(app.focusedPanel().SelectedPaths) != 0 {
		t.Fatal("want empty selection")
	}

	app.dialogCtrl.ActivateMoveAction()
	if app.model.FileDialog.Open {
		t.Fatalf("FileDialog opened (type=%v); want move destination dialog, not rename",
			app.model.FileDialog.DialogType)
	}
	if !app.model.TransferDialog.Open || app.model.TransferDialog.Kind != dialog.TransferKindMove {
		t.Fatalf("TransferDialog = %+v, want open Move destination dialog", app.model.TransferDialog)
	}
	if app.model.TransferDialog.Phase != dialog.TransferPhaseDestination {
		t.Fatalf("Phase = %v, want Destination so the user can edit the path", app.model.TransferDialog.Phase)
	}
}

func TestCopyMoveClearsSelectionOnlyWhenQueued(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "a.txt"))
	dstDir := filepath.Join(dir, "dest")
	if err := os.Mkdir(dstDir, 0o755); err != nil {
		t.Fatalf("mkdir dest: %v", err)
	}
	screen := newScreen(t, 80, 24)
	app := newApp(t, screen, dir)
	if err := app.otherBrowserPanel().Load(dstDir); err != nil {
		t.Fatalf("inactive Load: %v", err)
	}
	applyNextInterruptEvent(t, app, screen) // async load, inactive panel enters dstDir

	p := app.focusedPanel()
	if quit, _ := app.handleKey(tcell.NewEventKey(tcell.KeyInsert, "", tcell.ModNone)); quit {
		t.Fatal("unexpected quit")
	}
	if len(p.SelectedPaths) == 0 {
		t.Fatal("expected current entry tagged after Insert")
	}

	app.dialogCtrl.OpenCopyDialog()
	if !app.model.TransferDialog.Open || app.model.TransferDialog.Kind != dialog.TransferKindCopy {
		t.Fatal("copy dialog should open")
	}
	if len(p.SelectedPaths) == 0 {
		t.Fatal("opening copy dialog must not clear selection")
	}
	app.handleKey(tcell.NewEventKey(tcell.KeyEsc, "", tcell.ModNone))
	if app.model.TransferDialog.Open {
		t.Fatal("copy dialog should close on Esc")
	}
	if len(p.SelectedPaths) == 0 {
		t.Fatal("canceling copy dialog must not clear selection")
	}

	app.dialogCtrl.OpenCopyDialog()
	app.handleKey(tcell.NewEventKey(tcell.KeyRune, "C", tcell.ModAlt))
	if app.model.TransferDialog.Open {
		t.Fatal("copy dialog should close on Alt+C")
	}
	if len(p.SelectedPaths) == 0 {
		t.Fatal("canceling copy dialog with Alt+C must not clear selection")
	}

	app.dialogCtrl.OpenMoveDialog()
	if !app.model.TransferDialog.Open || app.model.TransferDialog.Kind != dialog.TransferKindMove {
		t.Fatal("move dialog should open")
	}
	if len(p.SelectedPaths) == 0 {
		t.Fatal("opening move dialog must not clear selection")
	}
	app.handleKey(tcell.NewEventKey(tcell.KeyEsc, "", tcell.ModNone))
	if app.model.TransferDialog.Open {
		t.Fatal("move dialog should close on Esc")
	}
	if len(p.SelectedPaths) == 0 {
		t.Fatal("canceling move dialog must not clear selection")
	}

	app.dialogCtrl.OpenMoveDialog()
	app.handleKey(tcell.NewEventKey(tcell.KeyRune, "c", tcell.ModAlt))
	if app.model.TransferDialog.Open {
		t.Fatal("move dialog should close on Alt+c")
	}
	if len(p.SelectedPaths) == 0 {
		t.Fatal("canceling move dialog with Alt+C must not clear selection")
	}

	app.dialogCtrl.OpenCopyDialog()
	app.dialogCtrl.ConfirmCopy()
	settleFileOpProbe(t, app)
	if len(p.SelectedPaths) != 0 {
		t.Fatal("confirming copy should clear current-directory selection")
	}
	if len(app.jobState.AllJobs()) != 1 {
		t.Fatalf("expected one job after confirmCopy, got %d", len(app.jobState.AllJobs()))
	}

	if quit, _ := app.handleKey(tcell.NewEventKey(tcell.KeyInsert, "", tcell.ModNone)); quit {
		t.Fatal("unexpected quit")
	}
	nJobs := len(app.jobState.AllJobs())
	app.dialogCtrl.OpenCopyDialog()
	app.dialogCtrl.ConfirmCopy()
	settleFileOpProbe(t, app)
	if len(p.SelectedPaths) != 0 {
		t.Fatal("confirming copy should clear current-directory selection")
	}
	if len(app.jobState.AllJobs()) != nJobs+1 {
		t.Fatalf("expected one new job from confirming copy")
	}
}

func TestTransferDialogEnterFromDestinationConfirms(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "a.txt"))
	dstDir := filepath.Join(dir, "dest")
	if err := os.Mkdir(dstDir, 0o755); err != nil {
		t.Fatalf("mkdir dest: %v", err)
	}
	screen := newScreen(t, 80, 24)
	app := newApp(t, screen, dir)
	if err := app.otherBrowserPanel().Load(dstDir); err != nil {
		t.Fatalf("inactive Load: %v", err)
	}
	applyNextInterruptEvent(t, app, screen) // async load, inactive panel enters dstDir

	p := app.focusedPanel()
	if quit, _ := app.handleKey(tcell.NewEventKey(tcell.KeyInsert, "", tcell.ModNone)); quit {
		t.Fatal("unexpected quit")
	}
	if len(p.SelectedPaths) == 0 {
		t.Fatal("expected current entry tagged after Insert")
	}

	app.dialogCtrl.OpenCopyDialog()
	if !app.model.TransferDialog.FocusOnDest() {
		t.Fatalf("Focus = %q, want destination row", app.model.TransferDialog.Focus)
	}
	app.dialogCtrl.HandleTransferDialogKey(tcell.NewEventKey(tcell.KeyEnter, "", tcell.ModNone))
	settleFileOpProbe(t, app)
	if app.model.TransferDialog.Open {
		t.Fatal("copy dialog should close after Enter from destination")
	}
	if len(app.jobState.AllJobs()) != 1 {
		t.Fatalf("expected one job after Enter, got %d", len(app.jobState.AllJobs()))
	}
}

// The confirm stats a local destination on a worker too: nothing is queued (and the dialog stays
// open) until the probe's payload is applied, and a second Enter meanwhile supersedes the first
// probe instead of queueing twice.
func TestTransferConfirmQueuesOnlyAfterLocalProbeApplied(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "a.txt"))
	dstDir := filepath.Join(dir, "dest")
	if err := os.Mkdir(dstDir, 0o755); err != nil {
		t.Fatalf("mkdir dest: %v", err)
	}
	screen := newScreen(t, 80, 24)
	app := newApp(t, screen, dir)
	if err := app.otherBrowserPanel().Load(dstDir); err != nil {
		t.Fatalf("inactive Load: %v", err)
	}
	applyNextInterruptEvent(t, app, screen)
	app.handleKey(tcell.NewEventKey(tcell.KeyInsert, "", tcell.ModNone))

	app.dialogCtrl.OpenCopyDialog()
	enter := tcell.NewEventKey(tcell.KeyEnter, "", tcell.ModNone)
	app.dialogCtrl.HandleTransferDialogKey(enter)
	app.dialogCtrl.HandleTransferDialogKey(enter)
	if !app.dialogCtrl.FileOpPending() || !app.model.TransferDialog.Open || len(app.jobState.AllJobs()) != 0 {
		t.Fatalf("before the probe lands: pending=%v open=%v jobs=%d", app.dialogCtrl.FileOpPending(), app.model.TransferDialog.Open, len(app.jobState.AllJobs()))
	}
	settleFileOpProbe(t, app)
	all := app.jobState.AllJobs()
	if app.model.TransferDialog.Open || len(all) != 1 {
		t.Fatalf("after the probe: open=%v jobs=%d, want closed and one job", app.model.TransferDialog.Open, len(all))
	}
	if !all[0].DestIsDir {
		t.Fatal("job.DestIsDir = false, want the probe's directory fact")
	}
}

func TestTransferDialogDestinationTargetPanel(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "a.txt"))
	dstDir := filepath.Join(dir, "dest")
	if err := os.Mkdir(dstDir, 0o755); err != nil {
		t.Fatalf("mkdir dest: %v", err)
	}
	screen := newScreen(t, 80, 24)
	app := newApp(t, screen, dir)
	if err := app.otherBrowserPanel().Load(dstDir); err != nil {
		t.Fatalf("inactive Load: %v", err)
	}
	applyNextInterruptEvent(t, app, screen) // async load, inactive panel enters dstDir

	// Prefilled destination is the inactive (Secondary) panel's path.
	app.dialogCtrl.OpenCopyDialog()
	app.dialogCtrl.ApplyTransferDestinationPathValidation()
	if !app.model.DestinationTargetSecondary {
		t.Fatal("expected Secondary panel marked as destination target")
	}
	if app.model.DestinationTargetPrimary {
		t.Fatal("Primary panel should not be marked as destination target")
	}

	// Retyping the destination to the active (Primary) panel's path flips the target.
	app.model.TransferDialog.Destination.Value = dir
	app.dialogCtrl.ApplyTransferDestinationPathValidation()
	if !app.model.DestinationTargetPrimary {
		t.Fatal("expected Primary panel marked as destination target")
	}
	if app.model.DestinationTargetSecondary {
		t.Fatal("Secondary panel should no longer be marked as destination target")
	}

	app.dialogCtrl.CloseTransferDialog()
	if app.model.DestinationTargetPrimary || app.model.DestinationTargetSecondary {
		t.Fatal("closing the dialog should clear destination target panels")
	}
}

func TestTransferDialogDestinationTargetPanelBorderColor(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "a.txt"))
	dstDir := filepath.Join(dir, "dest")
	if err := os.Mkdir(dstDir, 0o755); err != nil {
		t.Fatalf("mkdir dest: %v", err)
	}
	screen := newScreen(t, 80, 24)
	app := newApp(t, screen, dir)
	if err := app.otherBrowserPanel().Load(dstDir); err != nil {
		t.Fatalf("inactive Load: %v", err)
	}
	applyNextInterruptEvent(t, app, screen) // async load, inactive panel enters dstDir

	app.dialogCtrl.OpenCopyDialog()
	app.dialogCtrl.ApplyTransferDestinationPathValidation()
	app.render()

	width, height := app.screen.Size()
	layout := app.layoutForTerminalSize(width, height)
	styles := theme.Default()
	wantFG, _, _ := tcellshim.StyleParts(styles.PanelTargetFrame)

	_, secStyle, _ := screen.Get(layout.Secondary.X, layout.Secondary.Y)
	secFG, _, _ := tcellshim.StyleParts(secStyle)
	if secFG != wantFG {
		t.Fatalf("Secondary panel border fg = %v, want target frame fg %v", secFG, wantFG)
	}

	_, priStyle, _ := screen.Get(layout.Primary.X, layout.Primary.Y)
	priFG, _, _ := tcellshim.StyleParts(priStyle)
	if priFG == wantFG {
		t.Fatal("Primary panel border should not use the target frame color")
	}
}

func TestMoveDialogDestinationTargetPanelWarningBorderColor(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "a.txt"))
	dstDir := filepath.Join(dir, "dest")
	if err := os.Mkdir(dstDir, 0o755); err != nil {
		t.Fatalf("mkdir dest: %v", err)
	}
	screen := newScreen(t, 80, 24)
	app := newApp(t, screen, dir)
	if err := app.otherBrowserPanel().Load(dstDir); err != nil {
		t.Fatalf("inactive Load: %v", err)
	}
	applyNextInterruptEvent(t, app, screen) // async load, inactive panel enters dstDir

	app.dialogCtrl.OpenMoveDialog()
	app.dialogCtrl.ApplyTransferDestinationPathValidation()
	app.render()

	width, height := app.screen.Size()
	layout := app.layoutForTerminalSize(width, height)
	styles := theme.Default()
	wantFG, _, _ := tcellshim.StyleParts(styles.PanelTargetWarningFrame)

	_, secStyle, _ := screen.Get(layout.Secondary.X, layout.Secondary.Y)
	secFG, _, _ := tcellshim.StyleParts(secStyle)
	if secFG != wantFG {
		t.Fatalf("Secondary panel border fg = %v, want warning target frame fg %v", secFG, wantFG)
	}

	_, priStyle, _ := screen.Get(layout.Primary.X, layout.Primary.Y)
	priFG, _, _ := tcellshim.StyleParts(priStyle)
	if priFG == wantFG {
		t.Fatal("Primary panel border should not use the warning target frame color")
	}
}

func TestTransferDialogDestinationLeftRightMoveCursor(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "a.txt"))
	dstDir := filepath.Join(dir, "dest")
	if err := os.Mkdir(dstDir, 0o755); err != nil {
		t.Fatalf("mkdir dest: %v", err)
	}
	screen := newScreen(t, 80, 24)
	app := newApp(t, screen, dir)
	if err := app.otherBrowserPanel().Load(dstDir); err != nil {
		t.Fatalf("inactive Load: %v", err)
	}
	applyNextInterruptEvent(t, app, screen) // async load, inactive panel enters dstDir

	p := app.focusedPanel()
	if quit, _ := app.handleKey(tcell.NewEventKey(tcell.KeyInsert, "", tcell.ModNone)); quit {
		t.Fatal("unexpected quit")
	}
	if len(p.SelectedPaths) == 0 {
		t.Fatal("expected current entry tagged after Insert")
	}

	app.dialogCtrl.OpenCopyDialog()
	d := &app.model.TransferDialog
	if !d.FocusOnDest() {
		t.Fatalf("unexpected initial dialog state: focus=%q phase=%v", d.Focus, d.Phase)
	}
	startCursor := d.Destination.Cursor
	if startCursor == 0 {
		t.Fatalf("expected destination prefill cursor > 0, got %d", startCursor)
	}

	app.dialogCtrl.HandleTransferDialogKey(tcell.NewEventKey(tcell.KeyLeft, "", tcell.ModNone))
	if d.Destination.Cursor != startCursor-1 {
		t.Fatalf("Left: cursor = %d, want %d", d.Destination.Cursor, startCursor-1)
	}

	app.dialogCtrl.HandleTransferDialogKey(tcell.NewEventKey(tcell.KeyLeft, "", tcell.ModNone))
	if d.Destination.Cursor != startCursor-2 {
		t.Fatalf("Left again: cursor = %d, want %d", d.Destination.Cursor, startCursor-2)
	}

	app.dialogCtrl.HandleTransferDialogKey(tcell.NewEventKey(tcell.KeyRight, "", tcell.ModNone))
	if d.Destination.Cursor != startCursor-1 {
		t.Fatalf("Right: cursor = %d, want %d", d.Destination.Cursor, startCursor-1)
	}

	app.dialogCtrl.HandleTransferDialogKey(tcell.NewEventKey(tcell.KeyRune, "X", tcell.ModNone))
	wantInsertPos := startCursor - 1
	runes := []rune(d.Destination.Value)
	if wantInsertPos < 0 || wantInsertPos >= len(runes) || runes[wantInsertPos] != 'X' {
		t.Fatalf("expected 'X' inserted at rune %d in %q", wantInsertPos, d.Destination.Value)
	}
	if d.Destination.Cursor != wantInsertPos+1 {
		t.Fatalf("after insert: cursor = %d, want %d", d.Destination.Cursor, wantInsertPos+1)
	}
}

func TestTransferDestinationFooterShowsActiveAndInactive(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "a.txt"))
	dstDir := filepath.Join(dir, "dest")
	if err := os.Mkdir(dstDir, 0o755); err != nil {
		t.Fatalf("mkdir dest: %v", err)
	}
	screen := newScreen(t, 80, 24)
	app := newApp(t, screen, dir)
	if err := app.otherBrowserPanel().Load(dstDir); err != nil {
		t.Fatalf("inactive Load: %v", err)
	}
	applyNextInterruptEvent(t, app, screen) // async load, inactive panel enters dstDir

	p := app.focusedPanel()
	if quit, _ := app.handleKey(tcell.NewEventKey(tcell.KeyInsert, "", tcell.ModNone)); quit {
		t.Fatal("unexpected quit")
	}
	if len(p.SelectedPaths) == 0 {
		t.Fatal("expected current entry tagged after Insert")
	}

	app.dialogCtrl.OpenCopyDialog()
	if !app.model.TransferDialog.FocusOnDest() {
		t.Fatalf("Focus = %q, want the destination", app.model.TransferDialog.Focus)
	}
	keys := app.activeFooterKeys()
	if !footerHasHint(keys, "Path ◄", "S-←") {
		t.Fatalf("footer = %+v, want Path ◄ S-← hint", keys)
	}
	if !footerHasHint(keys, "Path ►", "S-→") {
		t.Fatalf("footer = %+v, want Path ► S-→ hint", keys)
	}
}

func TestTransferDestinationShortcutSetsActiveAndInactivePath(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "a.txt"))
	dstDir := filepath.Join(dir, "dest")
	if err := os.Mkdir(dstDir, 0o755); err != nil {
		t.Fatalf("mkdir dest: %v", err)
	}
	screen := newScreen(t, 80, 24)
	app := newApp(t, screen, dir)
	if err := app.otherBrowserPanel().Load(dstDir); err != nil {
		t.Fatalf("inactive Load: %v", err)
	}
	applyNextInterruptEvent(t, app, screen) // async load, inactive panel enters dstDir

	p := app.focusedPanel()
	if quit, _ := app.handleKey(tcell.NewEventKey(tcell.KeyInsert, "", tcell.ModNone)); quit {
		t.Fatal("unexpected quit")
	}
	if len(p.SelectedPaths) == 0 {
		t.Fatal("expected current entry tagged after Insert")
	}

	app.dialogCtrl.OpenCopyDialog()
	wantActive := dialogctrl.TransferPrefilledDestination(app.focusedPanel().PathString()).Value
	wantInactive := dialogctrl.TransferPrefilledDestination(app.otherBrowserPanel().PathString()).Value

	app.dialogCtrl.HandleTransferDialogKey(tcell.NewEventKey(tcell.KeyRight, "", tcell.ModShift))
	if app.model.TransferDialog.Destination.Value != wantInactive {
		t.Fatalf("after Shift+Right destination = %q, want %q", app.model.TransferDialog.Destination.Value, wantInactive)
	}
	app.dialogCtrl.HandleTransferDialogKey(tcell.NewEventKey(tcell.KeyLeft, "", tcell.ModShift))
	if app.model.TransferDialog.Destination.Value != wantActive {
		t.Fatalf("after Shift+Left destination = %q, want %q", app.model.TransferDialog.Destination.Value, wantActive)
	}
}

// With the panels swapped, S-left still means the panel drawn on the left (the secondary one).
func TestTransferDestinationShortcutFollowsSwappedPanels(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "a.txt"))
	dstDir := filepath.Join(dir, "dest")
	if err := os.Mkdir(dstDir, 0o755); err != nil {
		t.Fatalf("mkdir dest: %v", err)
	}
	screen := newScreen(t, 80, 24)
	app := newApp(t, screen, dir)
	if err := app.otherBrowserPanel().Load(dstDir); err != nil {
		t.Fatalf("inactive Load: %v", err)
	}
	applyNextInterruptEvent(t, app, screen)
	app.model.SwapPanes = true
	if app.model.FirstSlotPanel() != ui.SecondaryPanel {
		t.Fatal("swapped panels must draw the secondary panel first")
	}

	p := app.focusedPanel()
	app.handleKey(tcell.NewEventKey(tcell.KeyInsert, "", tcell.ModNone))
	if len(p.SelectedPaths) == 0 {
		t.Fatal("expected current entry tagged after Insert")
	}
	app.dialogCtrl.OpenCopyDialog()

	app.dialogCtrl.HandleTransferDialogKey(tcell.NewEventKey(tcell.KeyLeft, "", tcell.ModShift))
	if want := dialogctrl.TransferPrefilledDestination(app.otherBrowserPanel().PathString()).Value; app.model.TransferDialog.Destination.Value != want {
		t.Fatalf("after Shift+Left destination = %q, want the left-drawn panel path %q", app.model.TransferDialog.Destination.Value, want)
	}
}

func TestTransferDestinationShortcutNoOpDuringSelfCopyRename(t *testing.T) {
	dir := t.TempDir()
	aaa := filepath.Join(dir, "aaa")
	if err := os.Mkdir(aaa, 0o755); err != nil {
		t.Fatal(err)
	}
	screen := newScreen(t, 80, 24)
	app := newApp(t, screen, dir)

	p := app.focusedPanel()
	p.SelectedPaths = map[string]bool{aaa: true}
	app.dialogCtrl.OpenCopyDialog()
	app.dialogCtrl.ConfirmCopy()
	settleFileOpProbe(t, app)
	if app.model.TransferDialog.Phase != dialog.TransferPhaseSelfCopyRename || !app.model.TransferDialog.FocusOnInput() {
		t.Fatalf("want self-copy rename dialog focused on the new name, got %+v", app.model.TransferDialog)
	}
	want := app.model.TransferDialog.SelfCopyNewName.Value

	keys := app.activeFooterKeys()
	if footerHasHint(keys, "Path ◄", "S-←") || footerHasHint(keys, "Path ►", "S-→") {
		t.Fatalf("footer = %+v, must not show Path hints during self-copy rename", keys)
	}

	app.dialogCtrl.HandleTransferDialogKey(tcell.NewEventKey(tcell.KeyLeft, "", tcell.ModShift))
	settleFileOpProbe(t, app)
	if app.model.TransferDialog.SelfCopyNewName.Value != want {
		t.Fatalf("Shift+Left mutated SelfCopyNewName = %q, want unchanged %q", app.model.TransferDialog.SelfCopyNewName.Value, want)
	}
}

func TestTransferSelfCopyRenameFlow(t *testing.T) {
	t.Run("dialog OK enters rename phase without queueing", func(t *testing.T) {
		dir := t.TempDir()
		aaa := filepath.Join(dir, "aaa")
		if err := os.Mkdir(aaa, 0o755); err != nil {
			t.Fatal(err)
		}
		screen := newScreen(t, 80, 24)
		app := newApp(t, screen, dir)

		p := app.focusedPanel()
		p.SelectedPaths = map[string]bool{aaa: true}

		app.dialogCtrl.OpenCopyDialog()
		app.dialogCtrl.ConfirmCopy()
		settleFileOpProbe(t, app)
		if !app.model.TransferDialog.Open {
			t.Fatal("dialog should stay open")
		}
		if app.model.TransferDialog.Phase != dialog.TransferPhaseSelfCopyRename {
			t.Fatalf("phase = %v, want SelfCopyRename", app.model.TransferDialog.Phase)
		}
		if len(app.jobState.AllJobs()) != 0 {
			t.Fatal("no job should be queued yet")
		}
		if len(p.SelectedPaths) == 0 {
			t.Fatal("selection should remain until the job is queued")
		}
	})

	t.Run("same new name shows error", func(t *testing.T) {
		dir := t.TempDir()
		aaa := filepath.Join(dir, "aaa")
		if err := os.Mkdir(aaa, 0o755); err != nil {
			t.Fatal(err)
		}
		screen := newScreen(t, 80, 24)
		app := newApp(t, screen, dir)

		p := app.focusedPanel()
		p.SelectedPaths = map[string]bool{aaa: true}
		app.dialogCtrl.OpenCopyDialog()
		app.dialogCtrl.ConfirmCopy()
		settleFileOpProbe(t, app)
		app.model.TransferDialog.SelfCopyNewName = dialog.FileDialogField{
			Value:          "aaa",
			Prefill:        "aaa",
			Cursor:         len([]rune("aaa")),
			PrefillPending: false,
		}
		app.dialogCtrl.ConfirmCopy()
		settleFileOpProbe(t, app)
		if !strings.Contains(app.model.Message, "New name must differ") {
			t.Fatalf("message = %q", app.model.Message)
		}
		if len(app.jobState.AllJobs()) != 0 {
			t.Fatal("job should not enqueue")
		}
	})

	t.Run("distinct new name queues job", func(t *testing.T) {
		dir := t.TempDir()
		aaa := filepath.Join(dir, "aaa")
		if err := os.Mkdir(aaa, 0o755); err != nil {
			t.Fatal(err)
		}
		screen := newScreen(t, 80, 24)
		app := newApp(t, screen, dir)

		p := app.focusedPanel()
		p.SelectedPaths = map[string]bool{aaa: true}
		app.dialogCtrl.OpenCopyDialog()
		app.dialogCtrl.ConfirmCopy()
		settleFileOpProbe(t, app)
		app.model.TransferDialog.SelfCopyNewName = dialog.FileDialogField{
			Value:          "aaa2",
			Prefill:        "aaa2",
			Cursor:         len([]rune("aaa2")),
			PrefillPending: false,
		}
		app.dialogCtrl.ConfirmCopy()
		settleFileOpProbe(t, app)
		if len(app.jobState.AllJobs()) != 1 {
			t.Fatalf("expected 1 job, got %d", len(app.jobState.AllJobs()))
		}
		j := app.jobState.AllJobs()[0]
		wantDest := filepath.Join(dir, "aaa2")
		if filepath.Clean(j.Destination.String()) != filepath.Clean(wantDest) {
			t.Fatalf("Destination = %q, want %q", j.Destination, wantDest)
		}
		if len(p.SelectedPaths) != 0 {
			t.Fatal("selection cleared after queue")
		}
		waitUntilAppJobsFinished(t, app, 5*time.Second)
	})
}

func TestTransferSelfCopyMultipleSourcesRejected(t *testing.T) {
	dir := t.TempDir()
	aaa := filepath.Join(dir, "aaa")
	bbb := filepath.Join(dir, "bbb.txt")
	if err := os.Mkdir(aaa, 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, bbb)

	screen := newScreen(t, 80, 24)
	app := newApp(t, screen, dir)

	p := app.focusedPanel()
	p.SelectedPaths = map[string]bool{aaa: true, bbb: true}
	app.dialogCtrl.OpenCopyDialog()
	app.dialogCtrl.ConfirmCopy()
	settleFileOpProbe(t, app)
	if app.model.TransferDialog.Phase != dialog.TransferPhaseDestination {
		t.Fatalf("phase = %v, want Destination", app.model.TransferDialog.Phase)
	}
	if !strings.Contains(app.model.Message, "multiple items") {
		t.Fatalf("message = %q", app.model.Message)
	}
}

func TestConfirmCopyClearsCrossDirectorySelections(t *testing.T) {
	dir := t.TempDir()
	here := filepath.Join(dir, "here")
	other := filepath.Join(dir, "other")
	dst := filepath.Join(dir, "dest")
	if err := os.MkdirAll(here, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(other, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(dst, 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(here, "here.txt"))
	writeFile(t, filepath.Join(other, "other.txt"))

	screen := newScreen(t, 80, 24)
	app := newApp(t, screen, dir)

	if err := app.focusedPanel().Load(here); err != nil {
		t.Fatalf("Load here: %v", err)
	}
	applyNextInterruptEvent(t, app, screen) // async load, active panel enters here
	if err := app.otherBrowserPanel().Load(dst); err != nil {
		t.Fatalf("Load dest: %v", err)
	}
	applyNextInterruptEvent(t, app, screen) // async load, inactive panel enters dst

	p := app.focusedPanel()
	hereTxt := filepath.Join(here, "here.txt")
	otherTxt := filepath.Join(other, "other.txt")
	p.SelectedPaths = map[string]bool{hereTxt: true, otherTxt: true}

	resolveSelection(t, p)
	app.dialogCtrl.OpenCopyDialog()
	app.dialogCtrl.ConfirmCopy()
	settleFileOpProbe(t, app)

	if p.SelectedPaths != nil {
		t.Fatalf("expected all queued sources removed from selection, got %#v", p.SelectedPaths)
	}
	if len(app.jobState.AllJobs()) != 1 {
		t.Fatalf("expected one job, got %d", len(app.jobState.AllJobs()))
	}
}

func TestConfirmMoveClearsCrossDirectorySelections(t *testing.T) {
	dir := t.TempDir()
	here := filepath.Join(dir, "here")
	other := filepath.Join(dir, "other")
	dst := filepath.Join(dir, "dest")
	if err := os.MkdirAll(here, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(other, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(dst, 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(here, "here.txt"))
	writeFile(t, filepath.Join(other, "other.txt"))

	screen := newScreen(t, 80, 24)
	app := newApp(t, screen, dir)

	if err := app.focusedPanel().Load(here); err != nil {
		t.Fatalf("Load here: %v", err)
	}
	applyNextInterruptEvent(t, app, screen) // async load, active panel enters here
	if err := app.otherBrowserPanel().Load(dst); err != nil {
		t.Fatalf("Load dest: %v", err)
	}
	applyNextInterruptEvent(t, app, screen) // async load, inactive panel enters dst

	p := app.focusedPanel()
	hereTxt := filepath.Join(here, "here.txt")
	otherTxt := filepath.Join(other, "other.txt")
	p.SelectedPaths = map[string]bool{hereTxt: true, otherTxt: true}

	resolveSelection(t, p)
	app.dialogCtrl.OpenMoveDialog()
	app.dialogCtrl.ConfirmCopy()
	settleFileOpProbe(t, app)

	if p.SelectedPaths != nil {
		t.Fatalf("expected all queued sources removed from selection, got %#v", p.SelectedPaths)
	}
	if len(app.jobState.AllJobs()) != 1 {
		t.Fatalf("expected one job, got %d", len(app.jobState.AllJobs()))
	}
}

func TestPathPickerHostFooterShowsPathsOnCopyAndSymlinkDialogs(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "a.txt"))
	dst := filepath.Join(root, "dst")
	if err := os.Mkdir(dst, 0o755); err != nil {
		t.Fatal(err)
	}
	marksPath := filepath.Join(root, "marks")
	line := fmt.Sprintf("m : %s\n", dst)
	if err := os.WriteFile(marksPath, []byte(line), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg := config.Default()
	cfg.Bookmarks.File = marksPath
	screen := newScreen(t, 80, 24)
	app := newTestApp(t, screen, Options{
		CWD:    func() (string, error) { return root, nil },
		Config: cfg,
	})
	p := app.focusedPanel()
	for i := 0; i < p.VisibleEntryCount(); i++ {
		entry, _, ok := p.VisibleEntry(i)
		if ok && entry.Name == "a.txt" {
			p.Cursor = i
			break
		}
	}

	app.dialogCtrl.OpenCopyDialog()
	if !app.model.TransferDialog.Open {
		t.Fatal("copy dialog should open")
	}
	if !app.model.TransferDialog.FocusOnDest() {
		t.Fatalf("Focus = %q, want the destination", app.model.TransferDialog.Focus)
	}
	keys := app.activeFooterKeys()
	if len(keys) != 9 {
		t.Fatalf("footer len = %d, want Esc + Default + Bookmarks + History + Pinned + All + Active + Inactive + F10", len(keys))
	}
	if keys[1].Hint != "Default" || keys[1].KeyLabel != "C-r" {
		t.Fatalf("restore footer = %+v, want C-r Default", keys[1])
	}
	if keys[2].Hint != "Bookmarks" || keys[2].KeyLabel != "M-b" {
		t.Fatalf("bookmarks footer = %+v, want M-b Bookmarks", keys[2])
	}
	if keys[3].Hint != "History" || keys[3].KeyLabel != "M-h" {
		t.Fatalf("history footer = %+v, want M-h History", keys[3])
	}
	if keys[4].Hint != "Pinned" || keys[4].KeyLabel != "M-n" {
		t.Fatalf("pinned footer = %+v, want M-n Pinned", keys[4])
	}
	if keys[5].Hint != "All" || keys[5].KeyLabel != "*" {
		t.Fatalf("all footer = %+v, want * All", keys[5])
	}
	if !footerHasHint(keys, "Path ◄", "S-←") {
		t.Fatalf("footer = %+v, want Path ◄ S-← hint", keys)
	}
	if !footerHasHint(keys, "Path ►", "S-→") {
		t.Fatalf("footer = %+v, want Path ► S-→ hint", keys)
	}

	app.handleKey(tcell.NewEventKey(tcell.KeyEsc, "", tcell.ModNone))
	app.dispatch(keymap.ActionFileSymlink)
	if !app.model.FileDialog.Open || app.model.FileDialog.DialogType != dialog.FileDialogSymlink {
		t.Fatal("symlink dialog should be open")
	}
	keys = app.activeFooterKeys()
	if len(keys) != 6 {
		t.Fatalf("symlink footer len = %d, want Esc + Bookmarks + History + Pinned + All + F10", len(keys))
	}
	if keys[1].Hint != "Bookmarks" {
		t.Fatalf("symlink footer = %+v, want Bookmarks hint at [1]", keys[1])
	}
	if keys[2].Hint != "History" {
		t.Fatalf("symlink footer = %+v, want History hint at [2]", keys[2])
	}
	if keys[3].Hint != "Pinned" {
		t.Fatalf("symlink footer = %+v, want Pinned hint at [3]", keys[3])
	}
	if keys[4].Hint != "All" {
		t.Fatalf("symlink footer = %+v, want All hint at [4]", keys[4])
	}
}

func TestPathPickerHostBookmarkOpenOpensPickerFromCopyAndSymlinkDialogs(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "a.txt"))
	dst := filepath.Join(root, "dst")
	if err := os.Mkdir(dst, 0o755); err != nil {
		t.Fatal(err)
	}
	marksPath := filepath.Join(root, "marks")
	line := fmt.Sprintf("m : %s\n", dst)
	if err := os.WriteFile(marksPath, []byte(line), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg := config.Default()
	cfg.Bookmarks.File = marksPath
	screen := newScreen(t, 80, 24)
	app := newTestApp(t, screen, Options{
		CWD:    func() (string, error) { return root, nil },
		Config: cfg,
	})
	p := app.focusedPanel()
	for i := 0; i < p.VisibleEntryCount(); i++ {
		entry, _, ok := p.VisibleEntry(i)
		if ok && entry.Name == "a.txt" {
			p.Cursor = i
			break
		}
	}

	app.dialogCtrl.OpenCopyDialog()
	if !app.model.TransferDialog.FocusOnDest() {
		t.Fatalf("Focus = %q, want the destination", app.model.TransferDialog.Focus)
	}
	app.handleKey(tcell.NewEventKey(tcell.KeyCtrlG, "", tcell.ModNone))
	if !app.model.PathPicker.Vis.Open() || app.model.PathPicker.Purpose != dialog.PathPickerPurposeApplyTransferDestination {
		t.Fatalf("path picker = open %v purpose %v, want ApplyTransferDestination",
			app.model.PathPicker.Vis.Open(), app.model.PathPicker.Purpose)
	}
	if app.model.PathPicker.Title != "Bookmarks" {
		t.Fatalf("path picker title = %q, want Bookmarks", app.model.PathPicker.Title)
	}
	app.handleKey(tcell.NewEventKey(tcell.KeyEsc, "", tcell.ModNone))
	if app.model.PathPicker.Vis.Open() {
		t.Fatal("path picker should close")
	}

	app.handleKey(tcell.NewEventKey(tcell.KeyRune, "h", tcell.ModAlt))
	if !app.model.PathPicker.Vis.Open() || app.model.PathPicker.Purpose != dialog.PathPickerPurposeApplyTransferDestination {
		t.Fatalf("history path picker = open %v purpose %v, want ApplyTransferDestination",
			app.model.PathPicker.Vis.Open(), app.model.PathPicker.Purpose)
	}
	if app.model.PathPicker.Title != "History" {
		t.Fatalf("path picker title = %q, want History", app.model.PathPicker.Title)
	}
	app.handleKey(tcell.NewEventKey(tcell.KeyEsc, "", tcell.ModNone))
	app.handleKey(tcell.NewEventKey(tcell.KeyEsc, "", tcell.ModNone))

	app.dispatch(keymap.ActionFileSymlink)
	if !app.model.FileDialog.Open || app.model.FileDialog.DialogType != dialog.FileDialogSymlink {
		t.Fatal("symlink dialog should be open")
	}
	app.dialogCtrl.HandleFileDialogKey(tcell.NewEventKey(tcell.KeyCtrlG, "", tcell.ModNone))
	if !app.model.PathPicker.Vis.Open() || app.model.PathPicker.Purpose != dialog.PathPickerPurposeApplyFileDialogField {
		t.Fatalf("path picker = open %v purpose %v, want ApplyFileDialogField",
			app.model.PathPicker.Vis.Open(), app.model.PathPicker.Purpose)
	}
	if app.model.PathPicker.Title != "Bookmarks" {
		t.Fatalf("symlink path picker title = %q, want Bookmarks", app.model.PathPicker.Title)
	}
}

func TestDuplicateOpensRenameLikeDialogForSingleDirectory(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "project")
	if err := os.Mkdir(src, 0o755); err != nil {
		t.Fatal(err)
	}
	screen := newScreen(t, 80, 24)
	app := newApp(t, screen, dir)

	p := app.focusedPanel()
	p.SelectedPaths = map[string]bool{src: true}

	app.dispatch(keymap.ActionFileDuplicate)
	if !app.model.FileDialog.Open {
		t.Fatal("expected duplicate dialog open")
	}
	if app.model.FileDialog.DialogType != dialog.FileDialogDuplicate {
		t.Fatalf("dialog type = %v, want FileDialogDuplicate", app.model.FileDialog.DialogType)
	}
	if app.model.FileDialog.DuplicateSource != src {
		t.Fatalf("DuplicateSource = %q, want %q", app.model.FileDialog.DuplicateSource, src)
	}
	if len(app.model.FileDialog.Fields) != 1 || app.model.FileDialog.Fields[0].Value != "project.1" {
		t.Fatalf("name field = %+v, want prefilled project.1", app.model.FileDialog.Fields)
	}
}

func TestDuplicateRejectsMultipleSelections(t *testing.T) {
	dir := t.TempDir()
	a := filepath.Join(dir, "a")
	b := filepath.Join(dir, "b")
	for _, p := range []string{a, b} {
		if err := os.Mkdir(p, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	screen := newScreen(t, 80, 24)
	app := newApp(t, screen, dir)

	p := app.focusedPanel()
	p.SelectedPaths = map[string]bool{a: true, b: true}

	app.dispatch(keymap.ActionFileDuplicate)
	if app.model.FileDialog.Open {
		t.Fatal("dialog should stay closed for multiple selections")
	}
	if !strings.Contains(app.model.Message, "single file or directory") {
		t.Fatalf("message = %q, want single file-or-directory error", app.model.Message)
	}
}

func TestDuplicateOpensDialogForFile(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "note.txt")
	writeFile(t, file)

	screen := newScreen(t, 80, 24)
	app := newApp(t, screen, dir)

	p := app.focusedPanel()
	p.SelectedPaths = map[string]bool{file: true}

	app.dispatch(keymap.ActionFileDuplicate)
	if !app.model.FileDialog.Open {
		t.Fatal("expected duplicate dialog open for file selection")
	}
	if app.model.FileDialog.DialogType != dialog.FileDialogDuplicate {
		t.Fatalf("dialog type = %v, want FileDialogDuplicate", app.model.FileDialog.DialogType)
	}
	if app.model.FileDialog.DuplicateSource != file {
		t.Fatalf("DuplicateSource = %q, want %q", app.model.FileDialog.DuplicateSource, file)
	}
	if got := app.model.FileDialog.Fields[0].Value; got != "note.txt.1" {
		t.Fatalf("prefill value = %q, want %q", got, "note.txt.1")
	}
}

func TestDuplicateDialogMarksActivePanelAsDestinationTarget(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "harbor.txt")
	writeFile(t, file)
	otherDir := filepath.Join(dir, "lantern")
	if err := os.Mkdir(otherDir, 0o755); err != nil {
		t.Fatal(err)
	}
	screen := newScreen(t, 80, 24)
	app := newApp(t, screen, dir)
	if err := app.otherBrowserPanel().Load(otherDir); err != nil {
		t.Fatalf("inactive Load: %v", err)
	}
	applyNextInterruptEvent(t, app, screen)

	app.focusedPanel().SelectedPaths = map[string]bool{file: true}
	app.dispatch(keymap.ActionFileDuplicate)
	if !app.model.FileDialog.Open {
		t.Fatal("expected duplicate dialog open")
	}
	if !app.model.DestinationTargetPrimary {
		t.Fatal("expected active (Primary) panel marked as destination target")
	}
	if app.model.DestinationTargetSecondary {
		t.Fatal("inactive panel in another directory should not be marked")
	}
	if app.model.DestinationTargetWarning {
		t.Fatal("duplicate is a copy; target should not use warning styles")
	}

	app.dialogCtrl.CloseFileDialog()
	if app.model.DestinationTargetPrimary || app.model.DestinationTargetSecondary {
		t.Fatal("closing the duplicate dialog should clear destination target markers")
	}
}

func TestDuplicateSuggestsNextFreeNumberedName(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "meadow.log")
	for _, p := range []string{file, file + ".1", file + ".2"} {
		writeFile(t, p)
	}

	screen := newScreen(t, 80, 24)
	app := newApp(t, screen, dir)

	p := app.focusedPanel()
	p.SelectedPaths = map[string]bool{file: true}

	app.dispatch(keymap.ActionFileDuplicate)
	if got := app.model.FileDialog.Fields[0].Value; got != "meadow.log.3" {
		t.Fatalf("prefill value = %q, want %q", got, "meadow.log.3")
	}
}

func TestDuplicateDialogFocusCheckboxToggle(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "project")
	if err := os.Mkdir(src, 0o755); err != nil {
		t.Fatal(err)
	}
	screen := newScreen(t, 80, 24)
	app := newApp(t, screen, dir)

	p := app.focusedPanel()
	p.SelectedPaths = map[string]bool{src: true}

	app.dispatch(keymap.ActionFileDuplicate)
	if app.model.FileDialog.RenameFocusAfter {
		t.Fatal("RenameFocusAfter = true, want false (default)")
	}
	app.dialogCtrl.HandleFileDialogKey(tcell.NewEventKey(tcell.KeyRune, "a", tcell.ModAlt))
	if !app.model.FileDialog.RenameFocusAfter {
		t.Fatal("Alt+A should toggle focus-after checkbox on")
	}
	app.dialogCtrl.HandleFileDialogKey(tcell.NewEventKey(tcell.KeyDown, "", tcell.ModNone))
	if app.model.FileDialog.Focus != dialog.FileRenameFocusAfter {
		t.Fatalf("Down from field: focus = %q, want the checkbox", app.model.FileDialog.Focus)
	}
	app.dialogCtrl.HandleFileDialogKey(tcell.NewEventKey(tcell.KeyEnter, "", tcell.ModNone))
	if app.model.FileDialog.RenameFocusAfter {
		t.Fatal("Enter on checkbox should toggle focus-after off")
	}
	app.dialogCtrl.HandleFileDialogKey(tcell.NewEventKey(tcell.KeyDown, "", tcell.ModNone))
	if app.model.FileDialog.Focus != dlg.OK {
		t.Fatalf("Down from checkbox: focus = %q, want OK", app.model.FileDialog.Focus)
	}
}

func TestDuplicateWithFocusAfterSelectsAfterJob(t *testing.T) {
	dir := t.TempDir()
	for i := 0; i < 20; i++ {
		name := fmt.Sprintf("%02d", i)
		if err := os.Mkdir(filepath.Join(dir, name), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	src := filepath.Join(dir, "10")

	screen := newScreen(t, 80, 24)
	app := newApp(t, screen, dir)

	p := app.focusedPanel()
	selectPanelEntryByName(t, p, "10")
	p.SelectedPaths = map[string]bool{src: true}

	newName := "99"
	app.dispatch(keymap.ActionFileDuplicate)
	for _, r := range newName {
		app.dialogCtrl.HandleFileDialogKey(tcell.NewEventKey(tcell.KeyRune, string(r), tcell.ModNone))
	}
	app.dialogCtrl.HandleFileDialogKey(tcell.NewEventKey(tcell.KeyRune, "a", tcell.ModAlt))
	app.dialogCtrl.HandleFileDialogKey(tcell.NewEventKey(tcell.KeyEnter, "", tcell.ModNone))

	// Drain screen events continuously while the job runs (rather than in one big batch
	// afterward): tcell's event queue is a bounded, non-blocking buffer (10 slots) that silently
	// drops a post when full, and the job's own progress/completion events share that same
	// queue with our panel-async-load events — letting it fill up between big drain calls is what
	// makes this flaky, not the async-load mechanism itself.
	applied := false
	drainInterruptEventsUntil(t, app, screen, 5*time.Second, func() bool {
		app.jobsCtrl.PollEvents()
		if !applied {
			applied = app.jobsCtrl.ApplyRefreshes()
		}
		e, ok := app.focusedPanel().CurrentEntry()
		return ok && e.Name == newName
	})

	p = app.focusedPanel()
	entry, ok := p.CurrentEntry()
	if !ok {
		t.Fatal("CurrentEntry() ok = false after duplicate job")
	}
	if entry.Name != newName {
		t.Fatalf("cursor entry = %q, want %s", entry.Name, newName)
	}
	vp := app.focusedViewportRows()
	wantScroll := p.Cursor - vp/2
	if wantScroll < 0 {
		wantScroll = 0
	}
	maxOffset := p.VisibleEntryCount() - vp
	if maxOffset < 0 {
		maxOffset = 0
	}
	if wantScroll > maxOffset {
		wantScroll = maxOffset
	}
	if p.ScrollOffset != wantScroll {
		t.Fatalf("ScrollOffset = %d, want %d (centered on copied entry)", p.ScrollOffset, wantScroll)
	}
}

func TestDuplicateConfirmsFromOKButtonWithFocusAfter(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "note.txt")
	writeFile(t, file)

	screen := newScreen(t, 80, 24)
	app := newApp(t, screen, dir)

	p := app.focusedPanel()
	selectPanelEntryByName(t, p, "note.txt")
	p.SelectedPaths = map[string]bool{file: true}

	app.dispatch(keymap.ActionFileDuplicate)
	// Replace the prefilled name.
	for _, r := range "copy.txt" {
		app.dialogCtrl.HandleFileDialogKey(tcell.NewEventKey(tcell.KeyRune, string(r), tcell.ModNone))
		settleFileOpProbe(t, app)
	}
	// Enable focus-after, then navigate focus down to the OK button and confirm
	// from there (the real user flow that used to drop the copy silently).
	app.dialogCtrl.HandleFileDialogKey(tcell.NewEventKey(tcell.KeyRune, "a", tcell.ModAlt))
	settleFileOpProbe(t, app)
	for app.model.FileDialog.Focus != dlg.OK {
		app.dialogCtrl.HandleFileDialogKey(tcell.NewEventKey(tcell.KeyDown, "", tcell.ModNone))
		settleFileOpProbe(t, app)
	}
	app.dialogCtrl.HandleFileDialogKey(tcell.NewEventKey(tcell.KeyEnter, "", tcell.ModNone))
	settleFileOpProbe(t, app)

	if app.model.FileDialog.Open {
		t.Fatal("dialog should close after OK")
	}
	flushBackgroundJobs(t, app)
	app.jobsCtrl.ApplyRefreshes()

	if _, err := os.Stat(filepath.Join(dir, "copy.txt")); err != nil {
		t.Fatalf("expected duplicated file at copy.txt: %v", err)
	}
}

func TestDuplicateQueuesJobWithNewName(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "alpha")
	if err := os.Mkdir(src, 0o755); err != nil {
		t.Fatal(err)
	}
	screen := newScreen(t, 80, 24)
	app := newApp(t, screen, dir)

	p := app.focusedPanel()
	p.SelectedPaths = map[string]bool{src: true}

	app.dispatch(keymap.ActionFileDuplicate)
	for _, r := range "beta" {
		app.dialogCtrl.HandleFileDialogKey(tcell.NewEventKey(tcell.KeyRune, string(r), tcell.ModNone))
		settleFileOpProbe(t, app)
	}
	app.dialogCtrl.HandleFileDialogKey(tcell.NewEventKey(tcell.KeyEnter, "", tcell.ModNone))
	settleFileOpProbe(t, app)

	jobsList := app.jobState.AllJobs()
	if len(jobsList) != 1 {
		t.Fatalf("expected 1 copy job, got %d", len(jobsList))
	}
	wantDest := filepath.Join(dir, "beta")
	if got := filepath.Clean(jobsList[0].Destination.String()); got != filepath.Clean(wantDest) {
		t.Fatalf("job destination = %q, want %q", got, wantDest)
	}
	if len(jobsList[0].Sources) != 1 || filepath.Clean(jobsList[0].Sources[0].String()) != filepath.Clean(src) {
		t.Fatalf("job sources = %+v, want [%q]", jobsList[0].Sources, src)
	}
}

// A dialog whose destination is the panel showing the quick-view preview shows that panel's own
// listing, highlighted, from the first frame; the preview returns when the dialog closes.
func TestTransferDialogShowsDestinationPanelInsteadOfPreview(t *testing.T) {
	for _, preview := range []string{"directory", "file"} {
		t.Run(preview, func(t *testing.T) {
			dir := t.TempDir()
			dstDir := filepath.Join(dir, "willow")
			for _, sub := range []string{"meadow", "willow"} {
				if err := os.Mkdir(filepath.Join(dir, sub), 0o755); err != nil {
					t.Fatal(err)
				}
			}
			writeFile(t, filepath.Join(dir, "ember.txt"))
			writeFile(t, filepath.Join(dir, "meadow", "previewed.txt"))
			writeFile(t, filepath.Join(dstDir, "lantern.txt"))
			screen := newScreen(t, 100, 24)
			app := newApp(t, screen, dir)
			if err := app.otherBrowserPanel().Load(dstDir); err != nil {
				t.Fatal(err)
			}
			settleTabLoads(t, app, screen)
			name := "meadow"
			if preview == "file" {
				name = "ember.txt"
			}
			if !app.activeBrowserPanel().SelectVisibleEntryInViewport(name, 20) {
				t.Fatalf("no entry %q", name)
			}
			app.dispatch(keymap.ActionFileQuickView)
			column := func() (text string, border tcell.Color) {
				app.render()
				w, h := screen.Size()
				l := app.layoutForTerminalSize(w, h)
				for y := l.Secondary.Y; y < l.Secondary.Y+l.Secondary.Height; y++ {
					text += tcelltest.TextAt(screen, l.Secondary.X, y, l.Secondary.Width) + "\n"
				}
				_, st, _ := screen.Get(l.Secondary.X, l.Secondary.Y)
				border, _, _ = tcellshim.StyleParts(st)
				return text, border
			}
			if text, _ := column(); strings.Contains(text, "lantern.txt") {
				t.Fatalf("the preview must cover the panel's listing:\n%s", text)
			}

			app.dialogCtrl.OpenMoveDialog()
			want, _, _ := tcellshim.StyleParts(app.styles.PanelTargetWarningFrame)
			if text, border := column(); !strings.Contains(text, "lantern.txt") || border != want {
				t.Fatalf("border %v (want %v), column:\n%s", border, want, text)
			}

			app.dialogCtrl.CloseTransferDialog()
			if text, border := column(); strings.Contains(text, "lantern.txt") || border == want {
				t.Fatalf("the preview must return, border %v, column:\n%s", border, text)
			}
		})
	}
}
