//go:build unix

package app

import (
	"github.com/gdamore/tcell/v3"

	"github.com/paranoidi/paras-commander/internal/tcellshim"
)

// newTerminalScreen is tcell.NewScreen over /dev/tty, with altShiftTty filtering the input. It forces
// [tcellshim.KeyboardProtocol] (no negotiation).
func newTerminalScreen() (tcell.Screen, error) {
	tty, err := tcell.NewDevTty()
	if err != nil {
		return nil, err
	}
	return tcell.NewTerminfoScreenFromTty(&altShiftTty{Tty: tty}, tcell.OptKeyboardProtocol(tcellshim.KeyboardProtocol))
}
