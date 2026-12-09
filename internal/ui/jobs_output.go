package ui

import (
	"sync"

	"github.com/gdamore/tcell/v3"

	"github.com/paranoidi/paras-commander/internal/cmdrun"
	"github.com/paranoidi/paras-commander/internal/primitive"
	"github.com/paranoidi/paras-commander/internal/theme"
)

// outputTabWidth is the tab stop spacing SanitizeTerminalOutput expands tabs to.
const outputTabWidth = 8

// JobEntryShowsOutput reports whether the Output pane is shown for j: its job produced output.
func JobEntryShowsOutput(j JobEntry) bool {
	return j.Output != nil && j.Output.Written() > 0
}

// SanitizeTerminalOutput turns captured terminal bytes into plain display lines: ANSI escape
// sequences (CSI, OSC and two-byte escapes) are dropped, a carriage return keeps only the text
// after the last one on its line (a progress overwrite; CRLF is a newline), a backspace deletes
// the previous rune, tabs expand to 8-column tab stops, other control characters are dropped,
// and a trailing empty line is dropped. trimmed means data starts mid-stream, so its first
// (partial) line is dropped.
func SanitizeTerminalOutput(data []byte, trimmed bool) []string {
	in := []rune(string(data))
	var lines []string
	var cur []rune
	for i := 0; i < len(in); i++ {
		switch r := in[i]; {
		case r == 0x1b:
			i = skipEscape(in, i)
		case r == '\r':
			if i+1 < len(in) && in[i+1] == '\n' {
				continue // CRLF: the \n ends the line
			}
			cur = cur[:0]
		case r == '\b':
			if len(cur) > 0 {
				cur = cur[:len(cur)-1]
			}
		case r == '\t':
			for n := outputTabWidth - len(cur)%outputTabWidth; n > 0; n-- {
				cur = append(cur, ' ')
			}
		case r == '\n':
			lines = append(lines, string(cur))
			cur = cur[:0]
		case r < 0x20 || r == 0x7f:
		default:
			cur = append(cur, r)
		}
	}
	lines = append(lines, string(cur))
	if lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	if trimmed && len(lines) > 0 {
		lines = lines[1:]
	}
	return lines
}

// skipEscape returns the index of the last rune of the escape sequence that starts at in[i] (the
// ESC): a CSI runs to its final byte, an OSC to BEL or ESC \, a charset selection takes one more
// rune, any other escape one rune.
func skipEscape(in []rune, i int) int {
	if i+1 >= len(in) {
		return i
	}
	switch in[i+1] {
	case '[':
		for j := i + 2; j < len(in); j++ {
			if in[j] >= 0x40 && in[j] <= 0x7e {
				return j
			}
		}
		return len(in) - 1
	case ']':
		for j := i + 2; j < len(in); j++ {
			if in[j] == 0x07 {
				return j
			}
			if in[j] == 0x1b && j+1 < len(in) && in[j+1] == '\\' {
				return j + 1
			}
		}
		return len(in) - 1
	case '(', ')', '*', '+':
		return min(i+2, len(in)-1)
	}
	return i + 1
}

// outputLinesCache holds the sanitised lines of the one Output buffer drawn last, keyed by the
// buffer and its Written count, so an unchanged buffer (up to cmdrun.MaxStreamBytes) is not
// parsed again every frame.
var outputLinesCache struct {
	mu      sync.Mutex
	w       *cmdrun.CappedWriter
	written int
	lines   []string
}

// JobsOutputLines returns the display lines of w (SanitizeTerminalOutput), parsed again only
// when w was written to since the last call. The result is shared: callers must not modify it.
func JobsOutputLines(w *cmdrun.CappedWriter) []string {
	if w == nil {
		return nil
	}
	c := &outputLinesCache
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.w == w && c.written == w.Written() {
		return c.lines
	}
	data, trimmed, written := w.Snapshot()
	c.w, c.written, c.lines = w, written, SanitizeTerminalOutput(data, trimmed)
	return c.lines
}

// JobsOutputMaxScroll is the largest Output scroll for total lines in a pane showing contentRows.
func JobsOutputMaxScroll(total, contentRows int) int {
	return max(0, total-contentRows)
}

// drawJobsOutputPanel draws the tail of w: the last lines that fit, or those scrolled lines
// above it (scroll counts up from the newest line), each truncated to the pane width.
func drawJobsOutputPanel(screen tcell.Screen, rect Rect, scroll int, w *cmdrun.CappedWriter, styles *theme.Theme, chromeBlocked, focused bool) {
	layout := drawAuxPanelChrome(screen, rect, " Output ", "", focused, chromeBlocked, false, styles)
	body := auxPanelBodyText(styles, chromeBlocked, layout.ContentBG)
	if !chromeBlocked {
		body = styles.JobsOutputText.Background(layout.ContentBG)
	}
	lines := JobsOutputLines(w)
	contentH, textW := JobsPanelContentRows(rect), max(1, rect.Width-4)
	end := len(lines) - max(0, min(scroll, JobsOutputMaxScroll(len(lines), contentH)))
	for y, i := 0, max(0, end-contentH); i < end; y, i = y+1, i+1 {
		primitive.Text(screen, rect.X+2, rect.Y+1+y, textW, lines[i], body)
	}
}
