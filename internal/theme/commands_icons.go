package theme

import (
	"github.com/gdamore/tcell/v3"
)

const IconKeyCommandsCommand = "commands.command"

// IconCommandsCommand returns the leading glyph of a Commands-view row's command line
// ("$" when UseNerdfontIcons is false).
func (t *Theme) IconCommandsCommand() string {
	if !t.UseNerdfontIcons {
		return "$"
	}
	return t.icon(IconKeyCommandsCommand)
}

const IconKeyEmpty = "empty"

// panelEmptyFallback is the panel.empty style when the theme omits it.
var panelEmptyFallback = tcell.StyleDefault.Foreground(tcell.PaletteColor(8))

// EmptyText returns the plain text shown in empty lists; it is not a glyph, so it is
// returned whether or not Nerd Font icons are enabled.
func (t *Theme) EmptyText() string {
	return t.icon(IconKeyEmpty)
}

// PanelEmptyStyle returns the empty-list text style (foreground only), falling back to
// bright black when the theme omits panel.empty.
func (t *Theme) PanelEmptyStyle() tcell.Style {
	if t.PanelEmpty != (tcell.Style{}) {
		return t.PanelEmpty
	}
	return panelEmptyFallback
}
