//go:build !unix

package app

import (
	"github.com/gdamore/tcell/v3"

	"github.com/paranoidi/paras-commander/internal/tcellshim"
)

// newTerminalScreen is tcell.NewScreen; the ESC N / ESC O rewrite (altshift_tty.go) is only wired up on unix ttys.
func newTerminalScreen() (tcell.Screen, error) {
	return tcell.NewScreen(tcell.OptKeyboardProtocol(tcellshim.KeyboardProtocol))
}
