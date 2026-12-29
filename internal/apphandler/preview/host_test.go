package preview

import (
	"context"
	"sync"
	"testing"

	"github.com/gdamore/tcell/v3"
	"github.com/paranoidi/paras-commander/internal/config"
	"github.com/paranoidi/paras-commander/internal/gitstatus"
	"github.com/paranoidi/paras-commander/internal/jobs"
	"github.com/paranoidi/paras-commander/internal/panel"
	"github.com/paranoidi/paras-commander/internal/pathloc"
	"github.com/paranoidi/paras-commander/internal/theme"
	"github.com/paranoidi/paras-commander/internal/ui"
	"github.com/paranoidi/paras-commander/internal/ui/dialog"
	"github.com/paranoidi/paras-commander/internal/ui/menu"
	"github.com/paranoidi/paras-commander/internal/uitest"
)

// fakeHost is a minimal Host stub for handler-logic tests that don't need a real *App. Layout
// queries return a plain non-zoom, non-hidden even split computed via the real leaf ui package
// so geometry-dependent assertions (column widths etc.) see representative numbers.
type fakeHost struct {
	model                *ui.Model
	cfg                  config.Config
	styles               *theme.Theme
	inactive             int // inactive panel ID
	messages             []string
	launchedAsFileViewer bool
	peekGitStatus        func(workRoot, listDir string, paths []gitstatus.ListingPaths) (map[string]gitstatus.Cell, bool)
	syncFollowTargetPath func(*panel.State) (string, bool)
	tasks                []*jobs.Task
	scheduledParent      []int // panel IDs passed to ScheduleCarouselParentSnapshot, in order
	scheduledChild       []int // panel IDs passed to ScheduleCarouselChildSnapshot, in order
}

func newFakeHost(model *ui.Model) *fakeHost {
	return &fakeHost{
		model:    model,
		cfg:      config.Default(),
		styles:   theme.Default(),
		inactive: ui.SecondaryPanel,
	}
}

func (f *fakeHost) LayoutForTerminalSize(w, h int) ui.Layout {
	return f.layout(w, h)
}

func (f *fakeHost) LayoutForTerminalSizePreview(w, h int, _ bool) ui.Layout {
	return f.layout(w, h)
}

func (f *fakeHost) layout(w, h int) ui.Layout {
	split := ui.PanelPaneSplit{ActivePanel: f.model.ActivePanel, ActivePercent: 50, InactivePercent: 50}
	return ui.CalculateLayoutWithOrientation(w, h, false, split, ui.SplitHorizontal, 0, 0, false, false)
}

func (f *fakeHost) SetTransientMessage(text string, _ ui.MessageUrgency) {
	f.messages = append(f.messages, text)
}
func (f *fakeHost) SetErrorMessage(_ string, err error) {
	f.messages = append(f.messages, err.Error())
}
func (f *fakeHost) AddTaskJob(task *jobs.Task, _ []pathloc.Path) { f.tasks = append(f.tasks, task) }
func (f *fakeHost) FocusedPanelSources() []string                { return nil }
func (f *fakeHost) HandleQuit() bool                             { return true }
func (f *fakeHost) HandleQuitImmediate() bool                    { return true }
func (f *fakeHost) Dispatch(string)                              {}
func (f *fakeHost) ActionFromKeyEvent(*tcell.EventKey) string    { return "" }
func (f *fakeHost) ActionForPreviewMenuKey(rune) (string, bool)  { return "", false }
func (f *fakeHost) FocusedPanel() *panel.State {
	if f.model.ActivePanel == ui.SecondaryPanel {
		return &f.model.Secondary
	}
	return &f.model.Primary
}
func (f *fakeHost) PanelByID(panelID int) *panel.State {
	if panelID == ui.SecondaryPanel {
		return &f.model.Secondary
	}
	return &f.model.Primary
}
func (f *fakeHost) OtherBrowserPanelID() int          { return f.inactive }
func (f *fakeHost) FocusedViewportRows() int          { return 20 }
func (f *fakeHost) PanelViewportRows(int) int         { return 20 }
func (f *fakeHost) SelectedStripViewportRows(int) int { return 0 }
func (f *fakeHost) FocusSelectedStrip() bool          { return false }
func (f *fakeHost) InQuickFilterUI() bool             { return false }
func (f *fakeHost) LaunchedAsFileViewer() bool        { return f.launchedAsFileViewer }
func (f *fakeHost) SwitchPanel() {
	if f.model.ActivePanel == ui.SecondaryPanel {
		f.model.ActivePanel = ui.PrimaryPanel
		f.inactive = ui.SecondaryPanel
	} else {
		f.model.ActivePanel = ui.SecondaryPanel
		f.inactive = ui.PrimaryPanel
	}
}
func (f *fakeHost) SyncFollowTargetPath(p *panel.State) (string, bool) {
	if f.syncFollowTargetPath != nil {
		return f.syncFollowTargetPath(p)
	}
	return "", false
}
func (f *fakeHost) PanelSyncFollowHeldListNav(string, *tcell.EventKey) bool { return false }
func (f *fakeHost) ArmPanelSyncFollowNavCoalesceAfterListNav()              {}
func (f *fakeHost) ArmCursorNameHintNavCoalesceAfterListNav()               {}
func (f *fakeHost) PathVolumeContendsWithActiveJob(string) bool             { return false }
func (f *fakeHost) OpenPanel(*panel.State) int                              { return 2 }
func (f *fakeHost) ClosePanel(int)                                          {}
func (f *fakeHost) GitStatusScheduler(int) panel.GitStatusScheduler         { return nil }
func (f *fakeHost) AsyncLoadScheduler(int) panel.AsyncLoadScheduler         { return nil }
func (f *fakeHost) ScheduleCarouselParentSnapshot(panelID, _ int) {
	f.scheduledParent = append(f.scheduledParent, panelID)
}
func (f *fakeHost) ScheduleCarouselChildSnapshot(panelID, _ int) {
	f.scheduledChild = append(f.scheduledChild, panelID)
}
func (f *fakeHost) PeekGitStatus(workRoot, listDir string, paths []gitstatus.ListingPaths) (map[string]gitstatus.Cell, bool) {
	if f.peekGitStatus != nil {
		return f.peekGitStatus(workRoot, listDir, paths)
	}
	return nil, false
}
func (f *fakeHost) EffectivePaneSplitOrientation() ui.SplitOrientation { return ui.SplitHorizontal }
func (f *fakeHost) PanelPaneSplit(int, bool) ui.PanelPaneSplit {
	return ui.PanelPaneSplit{ActivePanel: f.model.ActivePanel, ActivePercent: 50, InactivePercent: 50}
}
func (f *fakeHost) TerminalLayoutRows() int                   { return 0 }
func (f *fakeHost) BrowserMenuDefinitions() []menu.Definition { return nil }
func (f *fakeHost) AutohideInactivePanel() bool               { return false }
func (f *fakeHost) EditActiveFile()                           {}
func (f *fakeHost) EditFullscreenPreviewFile()                {}
func (f *fakeHost) OpenDeleteDialogForPreviewedFile()         {}
func (f *fakeHost) OpenPreviewLeaderMenu()                    {}
func (f *fakeHost) OpenPreviewCopyMenu()                      {}
func (f *fakeHost) FilePreviewFullscreenClosed()              {}
func (f *fakeHost) HandleFileDialogFieldKey(*tcell.EventKey, *dialog.FileDialogField, func()) bool {
	return false
}
func (f *fakeHost) Config() config.Config        { return f.cfg }
func (f *fakeHost) Styles() *theme.Theme         { return f.styles }
func (f *fakeHost) SetPreviewStyle(style string) { f.cfg.Preview.Style = style }
func (f *fakeHost) ApplyPreviewStyle(name string) bool {
	f.cfg.Preview.Style = config.NormalizePreviewStyle(name)
	return true
}

// newTestHandler builds a Handler wired to a fakeHost and a fake screen, for tests that
// exercise handler logic directly without a full *app.App.
func newTestHandler(t *testing.T, w, h int) (*Handler, *fakeHost) {
	t.Helper()
	screen := uitest.Screen(t, w, h)
	model := &ui.Model{}
	fh := newFakeHost(model)
	handler := New(Deps{
		Host:   fh,
		Screen: screen,
		Model:  model,
		Mu:     &sync.RWMutex{},
		Ctx:    context.Background(),
	})
	return handler, fh
}

var _ Host = (*fakeHost)(nil)

func (f *fakeHost) SetInactiveMode(mode ui.InactiveMode) ui.InactiveMode {
	prev := f.model.Inactive.Mode
	f.model.Inactive = ui.InactivePanelState{Mode: mode, Driver: f.model.ActivePanel}
	return prev
}
