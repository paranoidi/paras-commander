package tcelltest

import (
	"sync"
	"unicode/utf8"

	"github.com/gdamore/tcell/v3"
	"github.com/gdamore/tcell/v3/color"
)

// fakeQueueCap is the event queue capacity, matching tcell v2's SimulationScreen; tests rely on a full queue.
const fakeQueueCap = 10

// fakeScreen is an in-memory tcell.Screen for tests: a cell grid plus an event queue, no
// terminal. SetSize resizes synchronously and posts nothing, like v2's SimulationScreen.
type fakeScreen struct {
	mu    sync.Mutex
	cells tcell.CellBuffer
	style tcell.Style
	q     chan tcell.Event
	stop  chan struct{}
	once  sync.Once
}

func newFakeScreen(w, h int) *fakeScreen {
	f := &fakeScreen{q: make(chan tcell.Event, fakeQueueCap), stop: make(chan struct{})}
	f.cells.Resize(w, h)
	return f
}

var _ tcell.Screen = (*fakeScreen)(nil)

func (f *fakeScreen) Init() error { return nil }
func (f *fakeScreen) Fini()       { f.once.Do(func() { close(f.stop) }) }
func (f *fakeScreen) Clear()      { f.Fill(' ', tcell.StyleDefault) }
func (f *fakeScreen) Fill(r rune, st tcell.Style) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.cells.Fill(r, st)
}
func (f *fakeScreen) FillArea(x, y, w, h int, r rune, st tcell.Style) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.cells.FillArea(x, y, w, h, r, st)
}
func (f *fakeScreen) Put(x, y int, str string, st tcell.Style) (string, int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.cells.Put(x, y, str, st)
}
func (f *fakeScreen) PutStr(x, y int, str string) { f.PutStrStyled(x, y, str, tcell.StyleDefault) }
func (f *fakeScreen) PutStrStyled(x, y int, str string, st tcell.Style) {
	f.mu.Lock()
	defer f.mu.Unlock()
	w, h := f.cells.Size()
	for str != "" && x < w && y < h {
		var n int
		if str, n = f.cells.Put(x, y, str, st); n == 0 {
			break
		}
		x += n
	}
}
func (f *fakeScreen) Get(x, y int) (string, tcell.Style, int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.cells.Get(x, y)
}
func (f *fakeScreen) SetContent(x, y int, mainc rune, combc []rune, st tcell.Style) {
	buf := utf8.AppendRune(nil, mainc)
	for _, r := range combc {
		buf = utf8.AppendRune(buf, r)
	}
	f.Put(x, y, string(buf), st)
}
func (f *fakeScreen) SetStyle(st tcell.Style)                          { f.style = st }
func (f *fakeScreen) ShowCursor(int, int)                              {}
func (f *fakeScreen) HideCursor()                                      {}
func (f *fakeScreen) SetCursorStyle(tcell.CursorStyle, ...color.Color) {}
func (f *fakeScreen) Size() (int, int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.cells.Size()
}
func (f *fakeScreen) EventQ() chan tcell.Event          { return f.q }
func (f *fakeScreen) EnableMouse(...tcell.MouseFlags)   {}
func (f *fakeScreen) DisableMouse()                     {}
func (f *fakeScreen) EnablePaste()                      {}
func (f *fakeScreen) DisablePaste()                     {}
func (f *fakeScreen) EnableFocus()                      {}
func (f *fakeScreen) DisableFocus()                     {}
func (f *fakeScreen) Colors() int                       { return 1 << 24 }
func (f *fakeScreen) Show()                             {}
func (f *fakeScreen) Sync()                             {}
func (f *fakeScreen) CharacterSet() string              { return "UTF-8" }
func (f *fakeScreen) RegisterRuneFallback(rune, string) {}
func (f *fakeScreen) UnregisterRuneFallback(rune)       {}
func (f *fakeScreen) Resize(int, int, int, int)         {}
func (f *fakeScreen) Suspend() error                    { return nil }
func (f *fakeScreen) Resume() error                     { return nil }
func (f *fakeScreen) Beep() error                       { return nil }
func (f *fakeScreen) SetSize(w, h int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.cells.Resize(w, h)
}
func (f *fakeScreen) LockRegion(x, y, w, h int, lock bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for j := y; j < y+h; j++ {
		for i := x; i < x+w; i++ {
			if lock {
				f.cells.LockCell(i, j)
			} else {
				f.cells.UnlockCell(i, j)
			}
		}
	}
}
func (f *fakeScreen) Tty() (tcell.Tty, bool)              { return nil, false }
func (f *fakeScreen) SetTitle(string)                     {}
func (f *fakeScreen) SetClipboard([]byte)                 {}
func (f *fakeScreen) GetClipboard()                       {}
func (f *fakeScreen) HasClipboard() bool                  { return false }
func (f *fakeScreen) ShowNotification(string, string)     {}
func (f *fakeScreen) KeyboardProtocol() tcell.KeyProtocol { return tcell.LegacyKeyboard }
func (f *fakeScreen) Terminal() (string, string)          { return "fake", "" }
