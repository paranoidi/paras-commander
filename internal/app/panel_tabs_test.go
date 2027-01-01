package app

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v3"
	"github.com/paranoidi/paras-commander/internal/apphandler/meta"
	"github.com/paranoidi/paras-commander/internal/columnprofile"
	"github.com/paranoidi/paras-commander/internal/config"
	fi "github.com/paranoidi/paras-commander/internal/fileindex"
	"github.com/paranoidi/paras-commander/internal/fsbackend"
	"github.com/paranoidi/paras-commander/internal/keymap"
	"github.com/paranoidi/paras-commander/internal/panel"
	"github.com/paranoidi/paras-commander/internal/pathloc"
	"github.com/paranoidi/paras-commander/internal/ui"
	"github.com/paranoidi/paras-commander/internal/ui/dialog/dlg"
)

// tabsApp builds an app over a directory holding the subdirectories orchard, lantern and willow,
// each with a file.
func tabsApp(t *testing.T) (*App, tcell.Screen, string) {
	t.Helper()
	dir := t.TempDir()
	for _, sub := range []string{"orchard", "lantern", "willow"} {
		if err := os.MkdirAll(filepath.Join(dir, sub), 0o755); err != nil {
			t.Fatal(err)
		}
		writeFile(t, filepath.Join(dir, sub, "ember.txt"))
	}
	writeFile(t, filepath.Join(dir, "harbor.txt"))
	screen := newScreen(t, 100, 24)
	return newApp(t, screen, dir), screen, dir
}

func settleTabLoads(t *testing.T, app *App, screen tcell.Screen) {
	t.Helper()
	drainInterruptEventsUntil(t, app, screen, 3*time.Second, func() bool {
		return !app.model.Primary.Loading.Pending() && !app.model.Secondary.Loading.Pending()
	})
}

func navigateTab(t *testing.T, app *App, screen tcell.Screen, panelID int, path string) {
	t.Helper()
	if err := app.panelByID(panelID).NavigateTo(path, "", app.panelViewportRows(panelID)); err != nil {
		t.Fatal(err)
	}
	settleTabLoads(t, app, screen)
}

func usedSlots(app *App, panelID int) []int {
	inst := app.panelInst(panelID)
	var slots []int
	for i := range inst.tabs {
		if inst.tabs[i] != nil || i+1 == inst.activeTab {
			slots = append(slots, i+1)
		}
	}
	return slots
}

func ctrlKey(r rune) *tcell.EventKey {
	return tcell.NewEventKey(tcell.KeyRune, string(r), tcell.ModCtrl)
}

func TestTabCreateSwitchCloseWithGaps(t *testing.T) {
	app, screen, dir := tabsApp(t)
	orchard := filepath.Join(dir, "orchard")

	app.selectTab(ui.PrimaryPanel, 3) // an empty slot: a copy of the current tab
	settleTabLoads(t, app, screen)
	if app.panelInst(0).activeTab != 3 || app.model.Primary.PathString() != dir {
		t.Fatalf("slot %d path %q, want slot 3 at %q", app.panelInst(0).activeTab, app.model.Primary.PathString(), dir)
	}
	navigateTab(t, app, screen, ui.PrimaryPanel, orchard)

	app.selectTab(ui.PrimaryPanel, 1)
	settleTabLoads(t, app, screen)
	if got := app.model.Primary.PathString(); got != dir {
		t.Fatalf("slot 1 shows %q, want the directory it was left in", got)
	}
	app.selectTab(ui.PrimaryPanel, 1) // the current slot is a no-op
	app.selectTab(ui.PrimaryPanel, 3)
	settleTabLoads(t, app, screen)
	if got := app.model.Primary.PathString(); got != orchard {
		t.Fatalf("slot 3 shows %q, want %q", got, orchard)
	}

	app.selectTab(ui.PrimaryPanel, 5)
	if got := usedSlots(app, 0); len(got) != 3 || got[0] != 1 || got[1] != 3 || got[2] != 5 {
		t.Fatalf("slots = %v, want 1 3 5", got)
	}
	if bar := app.model.Tabs[ui.PrimaryPanel]; bar.Active != 5 || bar.Count() != 3 || bar.Paths[2].IsZero() {
		t.Fatalf("tab bar = %+v", bar)
	}

	app.closeTab(ui.PrimaryPanel) // 5 -> nearest lower used slot: 3
	if app.panelInst(0).activeTab != 3 {
		t.Fatalf("closing 5 went to slot %d, want 3", app.panelInst(0).activeTab)
	}
	app.selectTab(ui.PrimaryPanel, 1)
	app.closeTab(ui.PrimaryPanel) // 1 has no lower slot: the next higher is 3, a lone tab is slot 1
	if app.panelInst(0).activeTab != 1 || app.model.Tabs[ui.PrimaryPanel].Active != 1 {
		t.Fatalf("closing 1 left slot %d, want the lone tab in slot 1", app.panelInst(0).activeTab)
	}
	settleTabLoads(t, app, screen)
	app.closeTab(ui.PrimaryPanel)
	if app.panelInst(0).activeTab != 1 || len(usedSlots(app, 0)) != 1 {
		t.Fatalf("the last tab must stay, slots = %v", usedSlots(app, 0))
	}
	if app.model.Message != noOtherTabMessage {
		t.Fatalf("toast = %q, want %q", app.model.Message, noOtherTabMessage)
	}
	if app.model.Tabs[ui.PrimaryPanel].Count() != 1 {
		t.Fatal("one tab shows no bar")
	}
}

func TestTabsAreIndependentPerPanel(t *testing.T) {
	app, _, _ := tabsApp(t)
	app.selectTab(ui.SecondaryPanel, 2)
	if app.model.Tabs[ui.PrimaryPanel].Count() > 1 || app.model.Tabs[ui.SecondaryPanel].Count() != 2 {
		t.Fatalf("bars = %d / %d tabs, want 1 / 2", app.model.Tabs[0].Count(), app.model.Tabs[1].Count())
	}
	if p, s := app.model.TabRows(); p || !s {
		t.Fatalf("TabRows = %v %v, want false true", p, s)
	}
}

func TestTabKeysAndNoOpOutsideTheBrowser(t *testing.T) {
	app, _, _ := tabsApp(t)
	if quit, _ := app.handleKey(ctrlKey('2')); quit {
		t.Fatal("tab key quit")
	}
	if app.panelInst(0).activeTab != 2 {
		t.Fatalf("C-2 left slot %d active", app.panelInst(0).activeTab)
	}
	app.handleKey(tcell.NewEventKey(tcell.KeyCtrlW, "", tcell.ModCtrl))
	if app.panelInst(0).activeTab != 1 || len(usedSlots(app, 0)) != 1 {
		t.Fatalf("C-w left slots %v active %d", usedSlots(app, 0), app.panelInst(0).activeTab)
	}
	app.model.ViewMode = ui.ViewJobs
	app.dispatch(keymap.PanelTabActions[3])
	app.selectTab(ui.PrimaryPanel, 4)
	if len(usedSlots(app, 0)) != 1 {
		t.Fatal("tabs changed outside the browser")
	}
	if p, s := app.model.TabRows(); p || s {
		t.Fatal("tab rows outside the browser")
	}
}

func TestCloseTabIgnoredInQuickFilterAndTabKeyCancelsIt(t *testing.T) {
	app, _, _ := tabsApp(t)
	app.selectTab(ui.PrimaryPanel, 2)
	app.focusedPanel().OpenFilter(app.focusedViewportRows())
	app.focusedPanel().AppendFilterRune('h', app.focusedViewportRows())
	if !app.inQuickFilterUI() {
		t.Fatal("quick filter not open")
	}
	app.handleKey(tcell.NewEventKey(tcell.KeyCtrlW, "", tcell.ModCtrl))
	if len(usedSlots(app, 0)) != 2 || !app.inQuickFilterUI() {
		t.Fatalf("C-w closed a tab (%v) or the filter (%v)", usedSlots(app, 0), app.inQuickFilterUI())
	}
	app.handleKey(ctrlKey('1'))
	if app.panelInst(0).activeTab != 1 || app.inQuickFilterUI() {
		t.Fatalf("C-1: active %d, filter open %v", app.panelInst(0).activeTab, app.inQuickFilterUI())
	}
	if f := app.panelInst(0).tabs[1].state.Filter; f.Active || f.Editing || f.Query != "" {
		t.Fatalf("the tab left keeps the filter: %+v", f)
	}
}

func TestSlowLoadFinishingAfterSwitchNeverLandsInOtherTab(t *testing.T) {
	app, screen, dir := tabsApp(t)
	slow := filepath.Join(dir, "lantern")
	release := make(chan struct{})
	started := make(chan struct{}, 4)
	swapFetchListingForAsyncLoad(t, func(ctx context.Context, snap panel.ListingRefreshSnapshot) ([]fsbackend.Entry, pathloc.Path, bool, bool, error) {
		if snap.Loc.String() == slow {
			started <- struct{}{}
			<-release
		}
		return panel.FetchListing(ctx, snap)
	})

	pan := app.panelByID(ui.PrimaryPanel)
	if err := pan.NavigateTo(slow, "", app.focusedViewportRows()); err != nil {
		t.Fatal(err)
	}
	<-started
	app.selectTab(ui.PrimaryPanel, 2)
	if app.model.Primary.Loading.Pending() && app.model.Primary.Loading.Path() == slow {
		t.Fatal("the new tab waits for the load of the tab left")
	}
	if len(app.model.Primary.History) > 0 && app.model.Primary.History[0] == slow {
		t.Fatalf("history of the new tab holds the pending visit: %v", app.model.Primary.History)
	}
	close(release)
	time.Sleep(20 * time.Millisecond)
	settleTabLoads(t, app, screen)
	if got := app.model.Primary.PathString(); got != dir {
		t.Fatalf("the slow load landed in the other tab: %q", got)
	}

	app.selectTab(ui.PrimaryPanel, 1) // the target resumes
	settleTabLoads(t, app, screen)
	if got := app.model.Primary.PathString(); got != slow {
		t.Fatalf("returning shows %q, want the pending target %q", got, slow)
	}
	app.selectTab(ui.PrimaryPanel, 2)
	settleTabLoads(t, app, screen)
	if got := app.model.Primary.PathString(); got != dir {
		t.Fatalf("slot 2 shows %q after the resume, want %q", got, dir)
	}
}

func TestTwoTabsOnTheSameDirectoryStayIndependent(t *testing.T) {
	app, screen, dir := tabsApp(t)
	selectPanelEntryByName(t, app.focusedPanel(), "harbor.txt")
	app.focusedPanel().ToggleSelection()
	app.selectTab(ui.PrimaryPanel, 2)
	settleTabLoads(t, app, screen)
	if app.model.Primary.PathString() != dir || app.model.Primary.SelectedPathCount() != 0 {
		t.Fatalf("the copy starts with %d selected at %q", app.model.Primary.SelectedPathCount(), app.model.Primary.PathString())
	}
	other := app.panelInst(0).tabs[0].state.ListingEpoch
	if app.model.Primary.ListingEpoch <= other {
		t.Fatalf("epoch %d must exceed the other tab's %d", app.model.Primary.ListingEpoch, other)
	}
	selectPanelEntryByName(t, app.focusedPanel(), "lantern")
	app.focusedPanel().ToggleSelection()
	app.selectTab(ui.PrimaryPanel, 1)
	settleTabLoads(t, app, screen)
	if got := app.model.Primary.SelectedPathCount(); got != 1 {
		t.Fatalf("slot 1 selection = %d, want its own 1", got)
	}
	if _, ok := app.model.Primary.SelectedPaths[filepath.Join(dir, "harbor.txt")]; !ok {
		t.Fatalf("slot 1 lost its selection: %v", app.model.Primary.SelectedPaths)
	}
}

func TestTabsKeepSortCarouselTreeAndMetaColumnsPerTab(t *testing.T) {
	app, screen, _ := tabsApp(t)
	app.focusedPanel().Sort.Reverse = true
	app.focusedPanel().CarouselMode = true
	app.metaCtrl.ApplyProfile(ui.PrimaryPanel, columnprofile.Profile{Name: "orchard", Columns: []string{"size"}, Meta: []string{"meadow"}})
	if len(app.model.MetaResults[ui.PrimaryPanel]) != 1 {
		t.Fatal("precondition: meta column active in slot 1")
	}

	app.selectTab(ui.PrimaryPanel, 2) // the copy carries all of it ...
	settleTabLoads(t, app, screen)
	if !app.model.Primary.Sort.Reverse || !app.model.Primary.CarouselMode || len(app.model.MetaResults[ui.PrimaryPanel]) != 1 {
		t.Fatalf("copy: reverse %v carousel %v meta %d", app.model.Primary.Sort.Reverse, app.model.Primary.CarouselMode, len(app.model.MetaResults[ui.PrimaryPanel]))
	}
	// ... and the two diverge.
	app.model.Primary.Sort.Reverse = false
	app.model.Primary.CarouselMode = false
	app.model.Primary.SetListLayout(panel.ListLayoutTree, app.focusedViewportRows())
	app.metaCtrl.ApplyProfile(ui.PrimaryPanel, columnprofile.Profile{Name: config.ColumnProfileBrief, Columns: []string{"size"}})
	if app.model.MetaResults[ui.PrimaryPanel] != nil {
		t.Fatal("precondition: no meta column in slot 2")
	}

	app.selectTab(ui.PrimaryPanel, 1)
	if !app.model.Primary.Sort.Reverse || !app.model.Primary.CarouselMode || app.model.Primary.ListLayout != panel.ListLayoutFlat {
		t.Fatalf("slot 1: reverse %v carousel %v layout %v", app.model.Primary.Sort.Reverse, app.model.Primary.CarouselMode, app.model.Primary.ListLayout)
	}
	if len(app.model.MetaResults[ui.PrimaryPanel]) != 1 {
		t.Fatal("slot 1 lost its meta column")
	}
	app.selectTab(ui.PrimaryPanel, 2)
	if app.model.Primary.Sort.Reverse || app.model.Primary.CarouselMode || app.model.Primary.ListLayout != panel.ListLayoutTree {
		t.Fatalf("slot 2: reverse %v carousel %v layout %v", app.model.Primary.Sort.Reverse, app.model.Primary.CarouselMode, app.model.Primary.ListLayout)
	}
	if app.model.MetaResults[ui.PrimaryPanel] != nil {
		t.Fatal("slot 2 gained a meta column")
	}
}

func TestTabSwitchCarriesStashAndHiddenVisibility(t *testing.T) {
	app, screen, dir := tabsApp(t)
	app.selectTab(ui.PrimaryPanel, 2)
	settleTabLoads(t, app, screen)
	selectPanelEntryByName(t, app.focusedPanel(), "harbor.txt")
	app.focusedPanel().ToggleSelection()
	if !app.focusedPanel().StashSaveFromSelection() {
		t.Fatal("stash save failed")
	}
	writeFile(t, filepath.Join(dir, ".secret"))
	if err := app.toggleHiddenGlobal(); err != nil {
		t.Fatal(err)
	}
	settleTabLoads(t, app, screen)

	app.selectTab(ui.PrimaryPanel, 1)
	settleTabLoads(t, app, screen)
	if app.model.Primary.StashEmpty() {
		t.Fatal("the stash must follow the panel into the other tab")
	}
	if app.model.Primary.ShowHidden != app.model.Secondary.ShowHidden || !app.model.Primary.ShowHidden {
		t.Fatalf("hidden visibility = %v / %v, want the global value", app.model.Primary.ShowHidden, app.model.Secondary.ShowHidden)
	}
	found := false
	for _, e := range app.model.Primary.Entries {
		found = found || e.Name == ".secret"
	}
	if !found {
		t.Fatal("slot 1 still lists without hidden files")
	}
}

func TestTabBarShrinksPanesAndHiddenPanelNeverRequestsARow(t *testing.T) {
	app, _, _ := tabsApp(t)
	w, h := app.screen.Size()
	plain := app.layoutForTerminalSize(w, h)
	if plain.PrimaryTabs.Width != 0 {
		t.Fatalf("one tab got a row: %+v", plain.PrimaryTabs)
	}
	app.selectTab(ui.SecondaryPanel, 2)
	l := app.layoutForTerminalSize(w, h)
	if l.SecondaryTabs.Width == 0 || l.Primary.Y != plain.Primary.Y+1 || l.Secondary.Y != plain.Secondary.Y+1 {
		t.Fatalf("panes must move down together: %+v vs %+v", l, plain)
	}
	app.model.ActivePanel = ui.PrimaryPanel
	app.model.Inactive.Hidden = true
	hidden := app.layoutForTerminalSize(w, h)
	if hidden.Secondary.Width != 0 || hidden.SecondaryTabs.Width != 0 || hidden.PrimaryTabs.Width != 0 {
		t.Fatalf("a hidden panel's tabs took a row: %+v", hidden)
	}
}

func TestTabClickSwitchesAndFocusesThePanel(t *testing.T) {
	app, _, dir := tabsApp(t)
	app.config.UI.Mouse = true
	app.selectTab(ui.SecondaryPanel, 2)
	navigateTab(t, app, app.screen, ui.SecondaryPanel, filepath.Join(dir, "willow"))
	app.model.ActivePanel = ui.PrimaryPanel
	w, h := app.screen.Size()
	layout := app.layoutForTerminalSize(w, h)
	// Slot 1 is the first tab: " 1 label ", the click lands on its number.
	x, y := layout.SecondaryTabs.X+1, layout.SecondaryTabs.Y
	app.handleMouse(tcell.NewEventMouse(x, y, tcell.Button1, tcell.ModNone))
	if app.model.ActivePanel != ui.SecondaryPanel || app.panelInst(1).activeTab != 1 {
		t.Fatalf("click: active panel %d slot %d, want secondary slot 1", app.model.ActivePanel, app.panelInst(1).activeTab)
	}
}

func TestQueuedTreeChildResultOfACancelledFetchIsDropped(t *testing.T) {
	app, _, dir := tabsApp(t)
	app.model.Primary.SetListLayout(panel.ListLayoutTree, 10)
	orchard := filepath.Join(dir, "orchard")
	for i := range app.model.Primary.TreeRoots {
		if app.model.Primary.TreeRoots[i].ID == orchard {
			app.model.Primary.TreeRoots[i].Value.Loading = true
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	app.treeChildResults.push(treeChildLoadPayload{panelID: ui.PrimaryPanel, dirID: orchard, ctx: ctx})
	app.applyTreeChildResults()
	for _, n := range app.model.Primary.TreeRoots {
		if n.ID == orchard && (!n.Value.Loading || n.Children != nil) {
			t.Fatal("a cancelled fetch's queued result was applied")
		}
	}
}

// Extended-key terminals may report Ctrl+W as the letter with ModCtrl; it must not type into the
// filter either.
func TestCtrlWInQuickFilterTypesNothing(t *testing.T) {
	for _, ev := range []*tcell.EventKey{tcell.NewEventKey(tcell.KeyCtrlW, "", tcell.ModCtrl), ctrlKey('w')} {
		app, screen, _ := tabsApp(t)
		settleTabLoads(t, app, screen)
		app.selectTab(ui.PrimaryPanel, 2)
		settleTabLoads(t, app, screen)
		app.handleKey(tcell.NewEventKey(tcell.KeyRune, "h", tcell.ModNone))
		app.handleKey(ev)
		if got := app.model.Primary.Filter.Query; got != "h" {
			t.Errorf("%s: filter query = %q, want \"h\"", ev.Name(), got)
		}
		if got := usedSlots(app, ui.PrimaryPanel); len(got) != 2 {
			t.Errorf("%s: used slots = %v, want two", ev.Name(), got)
		}
	}
}

func TestTabKeyInDialogPathFieldTypesInactivePanelTabPath(t *testing.T) {
	app, screen, dir := tabsApp(t)
	orchard, lantern := filepath.Join(dir, "orchard"), filepath.Join(dir, "lantern")
	// Secondary: slot 1 at orchard (stored), slot 2 at lantern (shown). Primary stays active.
	navigateTab(t, app, screen, ui.SecondaryPanel, orchard)
	app.selectTab(ui.SecondaryPanel, 2)
	settleTabLoads(t, app, screen)
	navigateTab(t, app, screen, ui.SecondaryPanel, lantern)
	p := app.focusedPanel()
	for i := 0; i < p.VisibleEntryCount(); i++ {
		if e, _, ok := p.VisibleEntry(i); ok && e.Name == "harbor.txt" {
			p.Cursor = i
		}
	}
	slotsBefore := usedSlots(app, ui.PrimaryPanel)

	app.dialogCtrl.OpenCopyDialog()
	if !app.model.TransferDialog.FocusOnDest() {
		t.Fatal("copy dialog should focus the destination")
	}
	for i, want := range []string{orchard, lantern} {
		app.handleKey(ctrlKey('1' + rune(i)))
		if got := app.model.TransferDialog.Destination.Value; got != want+"/" {
			t.Fatalf("C-%d: destination %q, want %q", i+1, got, want+"/")
		}
	}
	app.handleKey(ctrlKey('5')) // unused slot: field unchanged, toast, no digit typed
	if got := app.model.TransferDialog.Destination.Value; got != lantern+"/" {
		t.Fatalf("C-5: destination %q, want it unchanged", got)
	}
	if got := app.model.Message; got != "Inactive panel has no tab 5" || app.model.MessageUrgency != ui.MessageUrgencyWarn {
		t.Fatalf("C-5: message %q urgency %v, want a warning", got, app.model.MessageUrgency)
	}
	// Off the path field the key leaves the destination alone.
	app.model.TransferDialog.Focus = dlg.OK
	app.handleKey(ctrlKey('1'))
	if got := app.model.TransferDialog.Destination.Value; got != lantern+"/" {
		t.Fatalf("C-1 on a button: destination %q, want it unchanged", got)
	}
	app.dialogCtrl.CloseTransferDialog()

	p.SelectedPaths = map[string]bool{orchard: true}
	resolveSelection(t, app.focusedPanel())
	app.dialogCtrl.OpenFlattenDialog()
	app.handleKey(ctrlKey('1'))
	if got := app.model.FlattenDialog.Destination.Value; got != orchard+"/" {
		t.Fatalf("flatten: destination %q, want %q", got, orchard+"/")
	}
	app.dialogCtrl.CloseFlattenDialog()

	p.SelectedPaths = nil
	app.dispatch(keymap.ActionFileSymlink)
	if !app.model.FileDialog.Open {
		t.Fatalf("symlink dialog should be open, message %q", app.model.Message)
	}
	app.handleKey(ctrlKey('2'))
	if f := app.dialogCtrl.FocusedField(); f == nil || f.Value != lantern+"/" {
		t.Fatalf("symlink: focused field %+v, want %q", f, lantern+"/")
	}
	if got := usedSlots(app, ui.PrimaryPanel); !slices.Equal(got, slotsBefore) {
		t.Fatalf("primary slots %v, want %v", got, slotsBefore)
	}
}

func TestOpenCopiesInTabsFillsFreeSlotsOfTheOtherPanel(t *testing.T) {
	app, screen, dir := tabsApp(t)
	var copies []fi.CopyFile
	for _, sub := range []string{"orchard", "lantern", "willow"} {
		copies = append(copies, fi.CopyFile{Path: filepath.Join(dir, sub, "ember.txt"), Size: 1})
	}
	other := ui.SecondaryPanel
	inst := app.panelInst(other)

	// One slot too few: warn and leave the tabs alone.
	for slot := 2; slot <= config.TabSlots-len(copies)+2; slot++ {
		app.selectTab(other, slot)
	}
	app.selectTab(other, 1)
	settleTabLoads(t, app, screen)
	before := usedSlots(app, other)
	free := config.TabSlots - len(before)
	if free >= len(copies) {
		t.Fatalf("setup left %d free slots for %d copies", free, len(copies))
	}
	app.openCopiesInTabs(copies)
	if !slices.Equal(usedSlots(app, other), before) || inst.activeTab != 1 {
		t.Fatalf("slots = %v active %d, want %v active 1", usedSlots(app, other), inst.activeTab, before)
	}
	if want := fmt.Sprintf("%d copies, only %d free tabs in the other panel", len(copies), free); app.model.Message != want {
		t.Fatalf("toast = %q, want %q", app.model.Message, want)
	}

	// Close the extra tabs so the copies fit.
	for len(usedSlots(app, other)) > 1 {
		app.selectTab(other, usedSlots(app, other)[1])
		app.closeTab(other)
	}
	app.selectTab(other, 1)
	app.model.ActivePanel = ui.PrimaryPanel
	app.openCopiesInTabs(copies)
	settleTabLoads(t, app, screen)
	if got := usedSlots(app, other); !slices.Equal(got, []int{1, 2, 3, 4}) {
		t.Fatalf("slots = %v, want 1 2 3 4", got)
	}
	if inst.activeTab != 2 || app.model.ActivePanel != ui.PrimaryPanel {
		t.Fatalf("active tab %d, active panel %d, want tab 2 on the primary panel", inst.activeTab, app.model.ActivePanel)
	}
	if got, want := app.model.Secondary.PathString(), filepath.Join(dir, "orchard"); got != want {
		t.Fatalf("shown copy dir = %q, want %q", got, want)
	}
	if !app.model.Secondary.WithIndex {
		t.Fatal("shown copy tab does not browse with fileindex")
	}
	if e, ok := app.model.Secondary.CurrentEntry(); !ok || e.Name != "ember.txt" {
		t.Fatalf("cursor entry = %+v %v, want ember.txt", e, ok)
	}
	for i, sub := range []string{"lantern", "willow"} {
		tab := inst.tabs[2+i]
		if tab == nil || tab.resume.String() != filepath.Join(dir, sub) || tab.resumeName != "ember.txt" || !tab.state.WithIndex {
			t.Fatalf("tab %d = %+v, want resume %s ember.txt", 3+i, tab, sub)
		}
	}
}

// moveTabApp is tabsApp with two tabs on the active primary panel: slot 1 in the base directory
// and slot 2, the active one, in orchard.
func moveTabApp(t *testing.T) (*App, tcell.Screen, string) {
	t.Helper()
	app, screen, dir := tabsApp(t)
	app.selectTab(ui.PrimaryPanel, 2)
	settleTabLoads(t, app, screen)
	navigateTab(t, app, screen, ui.PrimaryPanel, filepath.Join(dir, "orchard"))
	return app, screen, dir
}

func TestMoveTabToEmptySlotOfOtherPanel(t *testing.T) {
	app, screen, dir := moveTabApp(t)
	app.moveTabToOtherPanel(4)
	settleTabLoads(t, app, screen)
	if got := usedSlots(app, ui.PrimaryPanel); !slices.Equal(got, []int{1}) || app.panelInst(0).activeTab != 1 {
		t.Fatalf("source slots = %v active %d, want 1 active 1", got, app.panelInst(0).activeTab)
	}
	if got := app.model.Primary.PathString(); got != dir {
		t.Fatalf("source shows %q, want %q", got, dir)
	}
	inst := app.panelInst(ui.SecondaryPanel)
	if got := usedSlots(app, ui.SecondaryPanel); !slices.Equal(got, []int{1, 4}) || inst.activeTab != 4 {
		t.Fatalf("target slots = %v active %d, want 1 4 active 4", got, inst.activeTab)
	}
	if got, want := app.model.Secondary.PathString(), filepath.Join(dir, "orchard"); got != want {
		t.Fatalf("target shows %q, want %q", got, want)
	}
	if app.model.ActivePanel != ui.SecondaryPanel {
		t.Fatal("focus did not move to the other panel")
	}
	if bar := app.model.Tabs[ui.SecondaryPanel]; bar.Active != 4 || bar.Count() != 2 {
		t.Fatalf("tab bar = %+v", bar)
	}
}

func TestMoveTabOntoStoredSlotDisplacesItToFreeSlot(t *testing.T) {
	app, screen, dir := moveTabApp(t)
	app.selectTab(ui.SecondaryPanel, 2)
	settleTabLoads(t, app, screen)
	navigateTab(t, app, screen, ui.SecondaryPanel, filepath.Join(dir, "willow"))
	app.selectTab(ui.SecondaryPanel, 1) // slot 2 (willow) is now stored
	settleTabLoads(t, app, screen)

	app.moveTabToOtherPanel(2)
	settleTabLoads(t, app, screen)
	inst := app.panelInst(ui.SecondaryPanel)
	if got := usedSlots(app, ui.SecondaryPanel); !slices.Equal(got, []int{1, 2, 3}) || inst.activeTab != 2 {
		t.Fatalf("target slots = %v active %d, want 1 2 3 active 2", got, inst.activeTab)
	}
	if got, want := app.model.Secondary.PathString(), filepath.Join(dir, "orchard"); got != want {
		t.Fatalf("target shows %q, want %q", got, want)
	}
	if got, want := inst.tabs[2].state.Path.String(), filepath.Join(dir, "willow"); got != want {
		t.Fatalf("displaced tab at %q, want %q in slot 3", got, want)
	}
	if want := "Tab 2 moved to slot 3"; app.model.Message != want {
		t.Fatalf("toast = %q, want %q", app.model.Message, want)
	}
}

func TestMoveTabOntoShownSlotDisplacesTheShownTab(t *testing.T) {
	app, screen, dir := moveTabApp(t)
	app.moveTabToOtherPanel(1) // the other panel shows slot 1, in the base directory
	settleTabLoads(t, app, screen)
	inst := app.panelInst(ui.SecondaryPanel)
	if got := usedSlots(app, ui.SecondaryPanel); !slices.Equal(got, []int{1, 2}) || inst.activeTab != 1 {
		t.Fatalf("target slots = %v active %d, want 1 2 active 1", got, inst.activeTab)
	}
	if got, want := app.model.Secondary.PathString(), filepath.Join(dir, "orchard"); got != want {
		t.Fatalf("target shows %q, want %q", got, want)
	}
	if got := inst.tabs[1].state.Path.String(); got != dir {
		t.Fatalf("displaced tab at %q, want %q in slot 2", got, dir)
	}
	if inst.tabs[0] != nil {
		t.Fatal("the shown slot must hold no stored tab")
	}
	if want := "Tab 1 moved to slot 2"; app.model.Message != want {
		t.Fatalf("toast = %q, want %q", app.model.Message, want)
	}
	if bar := app.model.Tabs[ui.SecondaryPanel]; bar.Active != 1 || bar.Count() != 2 || bar.Paths[1].String() != dir {
		t.Fatalf("tab bar = %+v", bar)
	}
}

func TestMoveTabRefusals(t *testing.T) {
	app, screen, _ := tabsApp(t)
	app.moveTabToOtherPanel(3) // the only tab stays
	if app.model.Message != noOtherTabMessage || len(usedSlots(app, ui.SecondaryPanel)) != 1 ||
		app.model.ActivePanel != ui.PrimaryPanel {
		t.Fatalf("single tab: toast %q, target slots %v", app.model.Message, usedSlots(app, ui.SecondaryPanel))
	}

	app.selectTab(ui.PrimaryPanel, 2)
	for slot := 2; slot <= config.TabSlots; slot++ {
		app.selectTab(ui.SecondaryPanel, slot)
	}
	app.selectTab(ui.SecondaryPanel, 5)
	settleTabLoads(t, app, screen)
	app.moveTabToOtherPanel(5) // every slot of the other panel is in use
	if want := noFreeTabMessage; app.model.Message != want {
		t.Fatalf("toast = %q, want %q", app.model.Message, want)
	}
	if got := usedSlots(app, ui.PrimaryPanel); !slices.Equal(got, []int{1, 2}) || app.panelInst(0).activeTab != 2 {
		t.Fatalf("source slots = %v active %d, want 1 2 active 2", got, app.panelInst(0).activeTab)
	}
	if len(usedSlots(app, ui.SecondaryPanel)) != config.TabSlots || app.model.ActivePanel != ui.PrimaryPanel {
		t.Fatal("a refused move changed the other panel or the focus")
	}
}

func TestMoveTabKeyDispatchesAction(t *testing.T) {
	app, screen, _ := moveTabApp(t)
	ev := tcell.NewEventKey(tcell.KeyRune, "3", tcell.ModCtrl|tcell.ModAlt)
	if quit, _ := app.handleKey(ev); quit {
		t.Fatal("move tab key quit")
	}
	settleTabLoads(t, app, screen)
	if got := usedSlots(app, ui.SecondaryPanel); !slices.Equal(got, []int{1, 3}) {
		t.Fatalf("target slots = %v, want 1 3", got)
	}
}

func TestShownTabMovesUpWhenItsDirectoryIsDeleted(t *testing.T) {
	for _, slot := range []int{1, 2} { // 1: the panel's only tab
		app, screen, dir := tabsApp(t)
		gone := filepath.Join(dir, "orchard", "meadow")
		if err := os.MkdirAll(gone, 0o755); err != nil {
			t.Fatal(err)
		}
		app.selectTab(ui.PrimaryPanel, slot)
		settleTabLoads(t, app, screen)
		navigateTab(t, app, screen, ui.PrimaryPanel, gone)
		before := usedSlots(app, ui.PrimaryPanel)
		if err := os.RemoveAll(filepath.Dir(gone)); err != nil {
			t.Fatal(err)
		}

		app.dialogCtrl.RefreshBothPanels()
		settleTabLoads(t, app, screen)

		if got := usedSlots(app, ui.PrimaryPanel); !slices.Equal(got, before) || app.panelInst(ui.PrimaryPanel).activeTab != slot {
			t.Fatalf("slots = %v active %d, want %v active %d", got, app.panelInst(ui.PrimaryPanel).activeTab, before, slot)
		}
		if got := app.model.Primary.PathString(); got != dir {
			t.Fatalf("path = %q, want the nearest existing parent %q", got, dir)
		}
		want := "meadow no longer exists, moved up to" // the banner wraps the long temp path away
		if !strings.HasPrefix(app.model.Message, want) || app.model.MessageUrgency != ui.MessageUrgencyWarn {
			t.Fatalf("toast = %q (urgency %v), want warning %q", app.model.Message, app.model.MessageUrgency, want)
		}
	}
}

func TestStoredTabMovesUpWhenItsDirectoryIsDeleted(t *testing.T) {
	app, screen, dir := tabsApp(t)
	parent := filepath.Join(dir, "willow")
	gone := filepath.Join(parent, "lantern", "meadow")
	if err := os.MkdirAll(gone, 0o755); err != nil {
		t.Fatal(err)
	}
	app.selectTab(ui.PrimaryPanel, 2)
	settleTabLoads(t, app, screen)
	navigateTab(t, app, screen, ui.PrimaryPanel, gone)
	app.selectTab(ui.PrimaryPanel, 1)
	settleTabLoads(t, app, screen)
	if err := os.RemoveAll(filepath.Dir(gone)); err != nil {
		t.Fatal(err)
	}

	app.pruneVanished()
	applyNextInterruptEvent(t, app, screen)

	if got := app.model.Tabs[ui.PrimaryPanel].Paths[1].String(); got != parent {
		t.Fatalf("tab bar slot 2 = %q, want %q", got, parent)
	}
	if got := app.model.Primary.PathString(); got != dir {
		t.Fatalf("shown path = %q, want %q", got, dir)
	}
	want := "Tab 2: meadow no longer exists, moved up to"
	if !strings.HasPrefix(app.model.Message, want) || app.model.MessageUrgency != ui.MessageUrgencyWarn {
		t.Fatalf("toast = %q (urgency %v), want warning %q", app.model.Message, app.model.MessageUrgency, want)
	}
	app.selectTab(ui.PrimaryPanel, 2)
	settleTabLoads(t, app, screen)
	if got := app.model.Primary.PathString(); got != parent {
		t.Fatalf("entered path = %q, want %q", got, parent)
	}
}

func TestVanishedStoredTabReplacedBeforeThePayloadIsKept(t *testing.T) {
	app, screen, dir := tabsApp(t)
	gone := filepath.Join(dir, "lantern")
	app.selectTab(ui.PrimaryPanel, 2)
	settleTabLoads(t, app, screen)
	navigateTab(t, app, screen, ui.PrimaryPanel, gone)
	app.selectTab(ui.PrimaryPanel, 1)
	settleTabLoads(t, app, screen)
	seen := app.panelInst(ui.PrimaryPanel).tabs[1]
	// The stat pass saw this tab; before its payload lands the slot is entered and left again,
	// which stores a new tab object.
	app.selectTab(ui.PrimaryPanel, 2)
	settleTabLoads(t, app, screen)
	app.selectTab(ui.PrimaryPanel, 1)
	settleTabLoads(t, app, screen)
	kept := app.panelInst(ui.PrimaryPanel).tabs[1]
	if kept == nil || kept == seen {
		t.Fatalf("slot 2 = %p, want a tab other than the one scanned (%p)", kept, seen)
	}

	app.applyVanished(vanishedPayload{gone: []vanishedTab{{panelID: ui.PrimaryPanel, slot: 2, tab: seen}}})

	if app.panelInst(ui.PrimaryPanel).tabs[1] != kept || !kept.resume.IsZero() || app.model.Message != "" {
		t.Fatal("the stale payload moved a tab it never saw")
	}
}

func TestPrunePassUnpinsOnlyTheDeletedPins(t *testing.T) {
	app, screen, dir := tabsApp(t)
	file := filepath.Join(dir, "harbor.txt")
	gone := filepath.Join(dir, "lantern")
	app.pinCtrl.Toggle(file, false)
	app.pinCtrl.Toggle(gone, true)
	if err := os.RemoveAll(gone); err != nil {
		t.Fatal(err)
	}

	app.pruneVanished()
	applyNextInterruptEvent(t, app, screen)

	if got := app.model.PinnedItems; len(got) != 1 || got[0].Path != file {
		t.Fatalf("pins = %+v, want only %q", got, file)
	}
	if want := "Unpinned lantern (deleted)"; app.model.Message != want {
		t.Fatalf("toast = %q, want %q", app.model.Message, want)
	}
}

func TestCycleTabSlot(t *testing.T) {
	cases := []struct {
		name   string
		active int
		used   []int
		dir    int
		want   int
	}{
		{"forward", 1, []int{3, 5}, 1, 3},
		{"forward wraps", 5, []int{1, 3}, 1, 1},
		{"backward", 5, []int{1, 3}, -1, 3},
		{"backward wraps", 1, []int{3, 5}, -1, 5},
		{"single tab", 4, nil, 1, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			inst := &panelInstance{activeTab: tc.active}
			for _, s := range tc.used {
				inst.tabs[s-1] = &panelTab{}
			}
			if got := cycleTabSlot(inst, tc.dir); got != tc.want {
				t.Fatalf("cycleTabSlot = %d, want %d", got, tc.want)
			}
		})
	}
}

func TestOpenInOtherPanelNewTabActions(t *testing.T) {
	for _, actionID := range []string{keymap.ActionPanelOpenDirInOtherNewTab, keymap.ActionPanelOpenActivePathInOtherNewTab} {
		t.Run(actionID, func(t *testing.T) {
			app, screen, dir := tabsApp(t)
			left := app.panelByID(ui.PrimaryPanel)
			want := dir
			if actionID == keymap.ActionPanelOpenDirInOtherNewTab {
				want = filepath.Join(dir, "willow")
				found := false
				for i := 0; i < left.VisibleEntryCount(); i++ {
					if e, _, ok := left.VisibleEntry(i); ok && e.Name == "willow" {
						left.Cursor, found = i, true
					}
				}
				if !found {
					t.Fatal("willow not listed")
				}
			}
			inst := app.panelInst(ui.SecondaryPanel)
			app.model.ActivePanel = ui.PrimaryPanel
			app.dispatch(actionID)
			settleTabLoads(t, app, screen)
			if inst.activeTab != 2 || !slices.Equal(usedSlots(app, ui.SecondaryPanel), []int{1, 2}) {
				t.Fatalf("slots %v active %d, want 1 2 active 2", usedSlots(app, ui.SecondaryPanel), inst.activeTab)
			}
			if inst.tabs[0] == nil || inst.tabs[0].state.Path.String() != dir {
				t.Fatalf("slot 1 = %+v, want the previous tab at %s", inst.tabs[0], dir)
			}
			if got := app.panelByID(ui.SecondaryPanel).Path.String(); got != want {
				t.Fatalf("secondary path = %q, want %q", got, want)
			}
			if app.model.ActivePanel != ui.PrimaryPanel {
				t.Fatalf("ActivePanel = %d, want primary", app.model.ActivePanel)
			}
		})
	}
}

func TestOpenInOtherPanelNewTabWithoutFreeSlot(t *testing.T) {
	app, screen, _ := tabsApp(t)
	for slot := 2; slot <= config.TabSlots; slot++ {
		app.selectTab(ui.SecondaryPanel, slot)
	}
	app.selectTab(ui.SecondaryPanel, 1)
	settleTabLoads(t, app, screen)
	before := usedSlots(app, ui.SecondaryPanel)
	app.model.ActivePanel = ui.PrimaryPanel
	app.dispatch(keymap.ActionPanelOpenActivePathInOtherNewTab)
	if app.model.Message != noFreeTabMessage {
		t.Fatalf("toast = %q, want %q", app.model.Message, noFreeTabMessage)
	}
	if got := usedSlots(app, ui.SecondaryPanel); !slices.Equal(got, before) || app.panelInst(ui.SecondaryPanel).activeTab != 1 {
		t.Fatalf("slots = %v active %d, want %v active 1", got, app.panelInst(ui.SecondaryPanel).activeTab, before)
	}
}

func TestSyncStoredTabColumnsReachesEveryTabAndFixesMetaSort(t *testing.T) {
	app, screen, _ := tabsApp(t)
	app.selectTab(ui.PrimaryPanel, 2)
	settleTabLoads(t, app, screen)
	app.selectTab(ui.PrimaryPanel, 1) // slot 2 is stored now
	stored := app.panelInst(ui.PrimaryPanel).tabs[1]
	stored.state.Sort = panel.SortState{Mode: panel.SortMeta, MetaColumn: "meadow"}
	set := panel.ColumnsBrief.With(panel.ColumnOwner)

	metaHost{appShellHost{app}}.SyncStoredTabColumns(set, "orchard", []string{"lantern"})

	if stored.state.Columns != set || stored.state.ColumnProfile != "orchard" {
		t.Fatalf("columns %v profile %q", stored.state.Columns.Names(), stored.state.ColumnProfile)
	}
	if stored.state.Sort.Mode != panel.SortName || stored.state.Sort.MetaColumn != "" {
		t.Fatalf("Sort = %+v, want the Name fallback", stored.state.Sort)
	}
	app.selectTab(ui.PrimaryPanel, 2)
	if got := app.metaCtrl.TabColumns(ui.PrimaryPanel); !reflect.DeepEqual(got, (meta.TabColumns{}).WithMeta([]string{"lantern"})) {
		t.Fatalf("tab columns = %+v", got)
	}
}

func TestPreviewTabClickReturnsToTheDriver(t *testing.T) {
	app, _, _ := tabsApp(t)
	app.config.UI.Mouse = true
	app.model.ActivePanel = ui.PrimaryPanel
	app.dispatch(keymap.ActionFileQuickView)
	app.switchPanel()
	if app.model.QuickViewDisplayActive() {
		t.Fatal("quick view must pause in the preview's panel")
	}
	w, h := app.screen.Size()
	layout := app.layoutForTerminalSize(w, h)
	x := -1
	for cx := layout.SecondaryTabs.X; cx < layout.SecondaryTabs.X+layout.SecondaryTabs.Width; cx++ {
		if _, slot, ok := ui.PanelTabAt(layout, &app.model, &app.styles, cx, layout.SecondaryTabs.Y); ok && slot == ui.PreviewTabSlot {
			x = cx
			break
		}
	}
	if _, slot, ok := ui.PanelTabAt(layout, &app.model, &app.styles, layout.SecondaryTabs.X+1, layout.SecondaryTabs.Y); !ok || slot != 1 {
		t.Fatalf("first tab = %d %v, want the panel's own tab before the preview", slot, ok)
	}
	if x < 0 {
		t.Fatal("no preview tab while paused")
	}
	app.handleMouse(tcell.NewEventMouse(x, layout.SecondaryTabs.Y, tcell.Button1, tcell.ModNone))
	if app.model.ActivePanel != ui.PrimaryPanel || !app.model.QuickViewDisplayActive() {
		t.Fatalf("click: active panel %d, want the driver with the preview shown", app.model.ActivePanel)
	}
	if got := usedSlots(app, 1); len(got) != 1 {
		t.Fatalf("the preview tab made a slot: %v", got)
	}
	app.closeTab(ui.SecondaryPanel)
	if app.model.Message != noOtherTabMessage {
		t.Fatalf("toast = %q: the preview tab is no other tab", app.model.Message)
	}
}

func TestQuickViewRowKeepsTheCursorVisible(t *testing.T) {
	app, screen, dir := tabsApp(t)
	for i := range 60 {
		writeFile(t, filepath.Join(dir, "willow", fmt.Sprintf("meadow%02d.txt", i)))
	}
	navigateTab(t, app, screen, ui.PrimaryPanel, filepath.Join(dir, "willow"))
	app.model.ActivePanel = ui.PrimaryPanel
	app.render()
	before := app.panelViewportRows(ui.PrimaryPanel)
	p := &app.model.Primary
	p.Move(before-1, before) // the last visible row
	app.dispatch(keymap.ActionFileQuickView)
	app.render()
	rows := app.panelViewportRows(ui.PrimaryPanel)
	if rows != before-1 {
		t.Fatalf("viewport %d rows, want %d", rows, before-1)
	}
	if p.Cursor < p.ScrollOffset || p.Cursor >= p.ScrollOffset+rows {
		t.Fatalf("cursor %d outside rows %d..%d", p.Cursor, p.ScrollOffset, p.ScrollOffset+rows-1)
	}
}
