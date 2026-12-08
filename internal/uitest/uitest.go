package uitest

import (
	"testing"

	"github.com/gdamore/tcell/v2"
	"github.com/paranoidi/paras-commander/internal/panel"
	"github.com/paranoidi/paras-commander/internal/pathloc"
	"github.com/paranoidi/paras-commander/internal/tcelltest"
	"github.com/paranoidi/paras-commander/internal/theme"
	"github.com/paranoidi/paras-commander/internal/ui"
)

// Screen returns an initialized test screen sized to w×h (tcelltest.NewScreen).
// TODO(tcell-v3): return tcell.Screen once callers stop needing tcell.SimulationScreen.
func Screen(t *testing.T, w, h int) tcell.SimulationScreen {
	t.Helper()
	return tcelltest.NewScreen(t, w, h).(tcell.SimulationScreen)
}

// Theme returns the built-in default theme.
func Theme(t *testing.T) *theme.Theme {
	t.Helper()
	return theme.Default()
}

// ModelOption adjusts MinimalBrowserModel.
type ModelOption func(*ui.Model)

// WithPrimaryPath sets the primary panel path (must be an existing directory).
func WithPrimaryPath(path string) ModelOption {
	return func(m *ui.Model) {
		m.Primary.Path = pathloc.MustParse(path)
	}
}

// WithSecondaryPath sets the secondary panel path (must be an existing directory).
func WithSecondaryPath(path string) ModelOption {
	return func(m *ui.Model) {
		m.Secondary.Path = pathloc.MustParse(path)
	}
}

// WithLeftPath is an alias for WithPrimaryPath.
func WithLeftPath(path string) ModelOption { return WithPrimaryPath(path) }

// WithRightPath is an alias for WithSecondaryPath.
func WithRightPath(path string) ModelOption { return WithSecondaryPath(path) }

// WithActivePanel sets ActivePanel (ui.PrimaryPanel or ui.SecondaryPanel).
func WithActivePanel(id int) ModelOption {
	return func(m *ui.Model) {
		m.ActivePanel = id
	}
}

// MinimalBrowserModel returns a renderable twin-panel browser model rooted at a temp directory.
func MinimalBrowserModel(t *testing.T, opts ...ModelOption) ui.Model {
	t.Helper()
	root := t.TempDir()
	primary, err := panel.New(root)
	if err != nil {
		t.Fatalf("panel.New(%q): %v", root, err)
	}
	secondary, err := panel.New(root)
	if err != nil {
		t.Fatalf("panel.New(%q): %v", root, err)
	}
	m := ui.Model{
		Primary:     primary,
		Secondary:   secondary,
		ActivePanel: ui.PrimaryPanel,
		ViewMode:    ui.ViewBrowser,
		UserHomeDir: root,
	}
	for _, opt := range opts {
		opt(&m)
	}
	return m
}
