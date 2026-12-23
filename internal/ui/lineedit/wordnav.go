package lineedit

import (
	"sync"
	"unicode"
)

var (
	killMu     sync.Mutex
	killBuffer []rune
	keySeq     uint64 // bumped by NoteKey once per key event
	chainKey   uint64 // keySeq at which the next kill joins the buffer; 0 = no chain
)

// NoteKey marks the start of a key event. Readline joins consecutive kills into one
// kill-buffer entry; any other key in between starts a fresh entry.
func NoteKey() {
	killMu.Lock()
	keySeq++
	killMu.Unlock()
}

// SetKillBuffer replaces the kill buffer (shared by all fields, like a shell kill ring).
func SetKillBuffer(r []rune) {
	killMu.Lock()
	killBuffer = append([]rune(nil), r...)
	chainKey = 0
	killMu.Unlock()
}

// Kill stores text removed by a kill command. When the previous key was also a kill the
// text joins the buffer, prepended for a backward kill and appended otherwise, so C-w C-w
// then C-y restores both words (readline). An empty kill changes nothing.
func Kill(r []rune, backward bool) {
	if len(r) == 0 {
		return
	}
	killMu.Lock()
	defer killMu.Unlock()
	switch {
	case chainKey == 0 || chainKey != keySeq:
		killBuffer = append([]rune(nil), r...)
	case backward:
		killBuffer = append(append([]rune(nil), r...), killBuffer...)
	default:
		killBuffer = append(killBuffer, r...)
	}
	chainKey = keySeq + 1
}

// KillBuffer returns a copy of the kill buffer.
func KillBuffer() []rune {
	killMu.Lock()
	defer killMu.Unlock()
	return append([]rune(nil), killBuffer...)
}

// Yank inserts the kill buffer at pos and returns the new runes and cursor (end of inserted text).
func Yank(runes []rune, pos int) ([]rune, int) {
	buf := KillBuffer()
	if len(buf) == 0 {
		return runes, ClampRuneCursor(pos, len(runes))
	}
	pos = ClampRuneCursor(pos, len(runes))
	out := make([]rune, 0, len(runes)+len(buf))
	out = append(out, runes[:pos]...)
	out = append(out, buf...)
	out = append(out, runes[pos:]...)
	return out, pos + len(buf)
}

// ClampRuneCursor clamps pos to [0, length] for rune-indexed cursors.
func ClampRuneCursor(pos, length int) int {
	if pos < 0 {
		return 0
	}
	if pos > length {
		return length
	}
	return pos
}

// IsWordRune reports readline word constituents (letters and digits) used by M-b, M-f,
// M-d, M-Backspace and the case commands. Underscores, slashes, dots, hyphens, spaces and
// other runes act as delimiters between words.
func IsWordRune(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r)
}

// UnixFilenameRuboutIndex returns where readline unix-filename-rubout (C-w) starts deleting
// from pos: back over whitespace and slashes, then back to the previous whitespace or slash.
// "foo/bar-baz.txt" loses "bar-baz.txt" first, then "foo/".
func UnixFilenameRuboutIndex(runes []rune, pos int) int {
	i := ClampRuneCursor(pos, len(runes))
	isSep := func(r rune) bool { return unicode.IsSpace(r) || r == '/' }
	for i > 0 && isSep(runes[i-1]) {
		i--
	}
	for i > 0 && !isSep(runes[i-1]) {
		i--
	}
	return i
}

// BackwardWordIndex returns the cursor index after moving backward by one word from pos.
// pos is in rune indices; result is clamped to [0, len(runes)].
func BackwardWordIndex(runes []rune, pos int) int {
	pos = ClampRuneCursor(pos, len(runes))
	if pos == 0 {
		return 0
	}
	i := pos
	for i > 0 && !IsWordRune(runes[i-1]) {
		i--
	}
	for i > 0 && IsWordRune(runes[i-1]) {
		i--
	}
	return i
}

// ForwardWordIndex returns the cursor index after moving forward by one word from pos.
func ForwardWordIndex(runes []rune, pos int) int {
	pos = ClampRuneCursor(pos, len(runes))
	if pos >= len(runes) {
		return len(runes)
	}
	i := pos
	for i < len(runes) && !IsWordRune(runes[i]) {
		i++
	}
	for i < len(runes) && IsWordRune(runes[i]) {
		i++
	}
	return i
}

// CaseWordForward upper- or lowercases the runes from pos to the forward-word boundary
// (readline M-u / M-l). It returns the new rune slice and the cursor after the word.
func CaseWordForward(runes []rune, pos int, upper bool) ([]rune, int) {
	pos = ClampRuneCursor(pos, len(runes))
	end := ForwardWordIndex(runes, pos)
	out := append([]rune(nil), runes...)
	for i := pos; i < end; i++ {
		if upper {
			out[i] = unicode.ToUpper(out[i])
		} else {
			out[i] = unicode.ToLower(out[i])
		}
	}
	return out, end
}

// CapitalizeWordForward uppercases the first word rune at or after pos and lowercases the
// rest of that word (readline capitalize-word). It returns the new slice and the cursor
// after the word.
func CapitalizeWordForward(runes []rune, pos int) ([]rune, int) {
	pos = ClampRuneCursor(pos, len(runes))
	end := ForwardWordIndex(runes, pos)
	out := append([]rune(nil), runes...)
	first := true
	for i := pos; i < end; i++ {
		if !IsWordRune(out[i]) {
			continue
		}
		if first {
			out[i] = unicode.ToUpper(out[i])
			first = false
		} else {
			out[i] = unicode.ToLower(out[i])
		}
	}
	return out, end
}

// killRegion removes runes[start:end] into the kill buffer (see Kill) and returns the
// new runes with the cursor at start.
func killRegion(runes []rune, start, end int, backward bool) ([]rune, int) {
	if start >= end {
		return runes, start
	}
	Kill(runes[start:end], backward)
	out := make([]rune, 0, len(runes)-(end-start))
	out = append(out, runes[:start]...)
	out = append(out, runes[end:]...)
	return out, start
}

// KillWordForward kills from pos up to the forward-word boundary (readline M-d).
func KillWordForward(runes []rune, pos int) ([]rune, int) {
	pos = ClampRuneCursor(pos, len(runes))
	return killRegion(runes, pos, ForwardWordIndex(runes, pos), false)
}

// KillWordBackward kills from the backward-word boundary up to pos (readline
// backward-kill-word, M-Backspace).
func KillWordBackward(runes []rune, pos int) ([]rune, int) {
	pos = ClampRuneCursor(pos, len(runes))
	return killRegion(runes, BackwardWordIndex(runes, pos), pos, true)
}

// UnixFilenameRubout kills from the previous whitespace or slash up to pos (readline C-w).
func UnixFilenameRubout(runes []rune, pos int) ([]rune, int) {
	pos = ClampRuneCursor(pos, len(runes))
	return killRegion(runes, UnixFilenameRuboutIndex(runes, pos), pos, true)
}

// KillLineBackward kills from the line start up to pos (readline C-u).
func KillLineBackward(runes []rune, pos int) ([]rune, int) {
	return killRegion(runes, 0, ClampRuneCursor(pos, len(runes)), true)
}

// KillLineForward kills from pos to the line end (readline C-k).
func KillLineForward(runes []rune, pos int) ([]rune, int) {
	pos = ClampRuneCursor(pos, len(runes))
	return killRegion(runes, pos, len(runes), false)
}

// KillWholeLine kills the whole line (readline kill-whole-line).
func KillWholeLine(runes []rune) []rune {
	out, _ := killRegion(runes, 0, len(runes), false)
	return out
}
