package app

import (
	"slices"
	"unicode/utf8"

	"github.com/clipperhouse/displaywidth"
	"github.com/gdamore/tcell/v3"

	"github.com/paranoidi/paras-commander/internal/tcellshim"
)

type frameCell struct {
	x, y  int
	mainc rune
	combc []rune
	style tcell.Style
}

// frameScreen hands tcell only each cell's final value for the frame.
//
// It collects SetContent calls and writes the last value of each cell to the inner screen at
// flush time (Show, Sync and every read or direct write), so paint code may freely Fill then
// repaint. tcell v3 already diffs against the last flushed cell value and does not re-emit a cell
// that was blanked and repainted with the same value (TestFrameScreenIdenticalFrameEmitsNothing),
// so the single flush per frame is what remains of that role.
//
// frameScreen is also where the theme's base background is applied: SetStyle (which App.setStyles
// calls with the theme's `bg` role) records its background, and every cell written with the default
// background (tcell.ColorDefault) gets that colour instead, so cells whose style names no
// background show the theme's bg rather than the terminal's own. A base of ColorDefault changes
// nothing. A base change repaints without a Sync: every frame rewrites every cell, and a cell whose
// style changed is dirty to tcell's diff.
//
// It also keeps two-cell glyphs whole. tcell stores such a glyph in its first cell and skips the
// second one when drawing, so a dialog border written over the second half would never be shown.
// SetContent therefore blanks a glyph whose second half is overwritten, and writes a space into the
// second cell of every glyph so nothing stale shows when only the first half is overwritten. Paint
// code must advance by a rune's width, not by one cell per rune.
//
// No ColorNone handling is needed: this repo never uses tcell.ColorNone.
//
// Only the UI goroutine paints, so there is no mutex. Other goroutines only call PostEvent, which
// the embedded losslessScreen serves under its own mutex.
//
// ponytail: reads and direct writes (Get, Put, ...) flush mid-frame instead of being
// served from the buffer. Get+Put is only used by the panel title hover (panel_render.go) and the
// dialog hover (dlg/mouse.go), so those frames can re-emit cells transiently overwritten before
// the flush. Serve reads from pending if those paths ever become hot.
type frameScreen struct {
	tcell.Screen
	pending []frameCell
	index   []int32 // w*h entries; 0 = no pending write, else position in pending + 1
	wide    []bool  // w*h entries; true = the last SetContent put a two-cell glyph here (survives flush)
	w, h    int
	base    tcell.Color // background substituted for tcell.ColorDefault (see above)
}

func newFrameScreen(inner tcell.Screen) *frameScreen {
	return &frameScreen{Screen: inner}
}

func (f *frameScreen) SetContent(x, y int, mainc rune, combc []rune, style tcell.Style) {
	if x < 0 || y < 0 {
		return
	}
	if x >= f.w || y >= f.h {
		f.flush()
		if x >= f.w || y >= f.h {
			return
		}
	}
	if len(combc) > 0 {
		combc = slices.Clone(combc)
	} else {
		combc = nil
	}
	style = f.withBase(style)
	if x > 0 && f.wide[y*f.w+x-1] {
		f.store(frameCell{x: x - 1, y: y, mainc: ' ', style: f.styleOf(x-1, y)}, false)
	}
	// displaywidth is what tcell measures with; go-runewidth widens borders in East Asian locales.
	wide := mainc >= utf8.RuneSelf && displaywidth.Rune(mainc) > 1
	f.store(frameCell{x: x, y: y, mainc: mainc, combc: combc, style: style}, wide)
	if wide && x+1 < f.w {
		f.store(frameCell{x: x + 1, y: y, mainc: ' ', style: style}, false)
	}
}

// styleOf is the style last written to an in-bounds cell, pending or already flushed.
func (f *frameScreen) styleOf(x, y int) tcell.Style {
	if p := f.index[y*f.w+x]; p != 0 {
		return f.pending[p-1].style
	}
	_, style, _ := f.Screen.Get(x, y)
	return style
}

// store records c as the pending value of its in-bounds cell.
func (f *frameScreen) store(c frameCell, wide bool) {
	i := c.y*f.w + c.x
	f.wide[i] = wide
	if p := f.index[i]; p != 0 {
		f.pending[p-1] = c
		return
	}
	f.pending = append(f.pending, c)
	f.index[i] = int32(len(f.pending))
}

// SetStyle sets the inner screen's default style and takes its background as the base background.
func (f *frameScreen) SetStyle(style tcell.Style) {
	_, f.base, _ = tcellshim.StyleParts(style)
	f.Screen.SetStyle(style)
}

// withBase gives a style with the default background the base background.
func (f *frameScreen) withBase(style tcell.Style) tcell.Style {
	if _, bg, _ := tcellshim.StyleParts(style); bg == tcell.ColorDefault && f.base != tcell.ColorDefault {
		return style.Background(f.base)
	}
	return style
}

// flush writes the pending cells to the inner screen, then refreshes the cached size.
func (f *frameScreen) flush() {
	f.writePending()
	if w, h := f.Size(); w != f.w || h != f.h {
		f.w, f.h = w, h
		f.index = make([]int32, w*h)
		f.wide = make([]bool, w*h)
	}
}

// writePending is the cheap path for reads: no pending cells, no work.
func (f *frameScreen) writePending() {
	if len(f.pending) == 0 {
		return
	}
	for _, c := range f.pending {
		f.Screen.SetContent(c.x, c.y, c.mainc, c.combc, c.style)
		f.index[c.y*f.w+c.x] = 0
	}
	f.pending = f.pending[:0]
}

func (f *frameScreen) Show() { f.flush(); f.Screen.Show() }
func (f *frameScreen) Sync() { f.flush(); f.Screen.Sync() }

func (f *frameScreen) Get(x, y int) (string, tcell.Style, int) {
	f.writePending()
	return f.Screen.Get(x, y)
}

func (f *frameScreen) Put(x, y int, str string, style tcell.Style) (string, int) {
	f.writePending()
	return f.Screen.Put(x, y, str, f.withBase(style))
}

func (f *frameScreen) PutStr(x, y int, str string) {
	f.writePending()
	f.Screen.PutStrStyled(x, y, str, f.withBase(tcell.StyleDefault))
}

func (f *frameScreen) PutStrStyled(x, y int, str string, style tcell.Style) {
	f.writePending()
	f.Screen.PutStrStyled(x, y, str, f.withBase(style))
}

func (f *frameScreen) Fill(r rune, style tcell.Style) {
	f.writePending()
	f.Screen.Fill(r, f.withBase(style))
}

func (f *frameScreen) Clear() {
	f.writePending()
	f.Screen.Clear()
}

// PostEvent, PollEvent and HasPendingEvent are not part of tcell.Screen, so the embedded screen
// does not promote them; they forward to the wrapped screen so tcellshim reaches losslessScreen.
func (f *frameScreen) PostEvent(ev tcell.Event) error { return tcellshim.Post(f.Screen, ev) }
func (f *frameScreen) PollEvent() tcell.Event         { return tcellshim.Poll(f.Screen) }
func (f *frameScreen) HasPendingEvent() bool          { return tcellshim.Pending(f.Screen) }
