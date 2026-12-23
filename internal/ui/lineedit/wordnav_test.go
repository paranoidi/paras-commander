package lineedit

import (
	"reflect"
	"testing"
)

func TestBackwardWordIndex(t *testing.T) {
	r := []rune("/foo/bar")
	tests := []struct {
		pos  int
		want int
	}{
		{len(r), 5}, // end -> before last word
		{5, 1},      // before 'b' -> before 'f'
		{1, 0},      // before 'f' -> BOL
		{0, 0},
		{4, 1}, // before '/' between foo and bar -> before 'f'
	}
	for _, tc := range tests {
		if got := BackwardWordIndex(r, tc.pos); got != tc.want {
			t.Errorf("BackwardWordIndex(%q, %d) = %d, want %d", string(r), tc.pos, got, tc.want)
		}
	}
}

func TestForwardWordIndex(t *testing.T) {
	r := []rune("/foo/bar")
	tests := []struct {
		pos  int
		want int
	}{
		{0, 4},      // skip / then foo
		{1, 4},      // at f
		{4, 8},      // at start of bar segment
		{8, len(r)}, // end of bar
		{len(r), len(r)},
	}
	for _, tc := range tests {
		if got := ForwardWordIndex(r, tc.pos); got != tc.want {
			t.Errorf("ForwardWordIndex(%q, %d) = %d, want %d", string(r), tc.pos, got, tc.want)
		}
	}
}

func TestKillWordBackward(t *testing.T) {
	r := []rune("/foo/bar")
	newR, c := KillWordBackward(r, len(r))
	want := []rune("/foo/")
	if !reflect.DeepEqual(newR, want) || c != 5 {
		t.Fatalf("KillWordBackward(%q, EOT) = %q, cursor %d; want %q cursor 5", string(r), string(newR), c, string(want))
	}
	newR2, c2 := KillWordBackward(newR, len(newR))
	want2 := []rune("/")
	if !reflect.DeepEqual(newR2, want2) || c2 != 1 {
		t.Fatalf("second kill: got %q cursor %d; want %q cursor 1", string(newR2), c2, string(want2))
	}
}

func TestKillWordBackwardNoOpAtBOL(t *testing.T) {
	r := []rune("ab")
	newR, c := KillWordBackward(r, 0)
	if string(newR) != "ab" || c != 0 {
		t.Fatalf("want no-op at BOL, got %q %d", string(newR), c)
	}
}

func TestYank(t *testing.T) {
	SetKillBuffer(nil)
	r := []rune("ab")
	if out, pos := Yank(r, 1); string(out) != "ab" || pos != 1 {
		t.Fatalf("empty buffer: %q %d", string(out), pos)
	}
	SetKillBuffer([]rune("XY"))
	if out, pos := Yank(r, 1); string(out) != "aXYb" || pos != 3 {
		t.Fatalf("mid insert: %q %d", string(out), pos)
	}
}

func TestKillWordForward(t *testing.T) {
	r := []rune("foo bar")
	newR, c := KillWordForward(r, 0)
	if string(newR) != " bar" || c != 0 {
		t.Fatalf("KillWordForward BOL = %q, %d", string(newR), c)
	}
	newR, c = KillWordForward(newR, 0)
	if string(newR) != "" || c != 0 {
		t.Fatalf("KillWordForward skips separators = %q, %d", string(newR), c)
	}
	if newR, c = KillWordForward(r, len(r)); string(newR) != "foo bar" || c != 7 {
		t.Fatalf("KillWordForward EOL = %q, %d", string(newR), c)
	}
}

func TestCaseWordForward(t *testing.T) {
	r := []rune("foo bar")
	up, c := CaseWordForward(r, 1, true)
	if string(up) != "fOO bar" || c != 3 {
		t.Fatalf("upcase mid-word = %q, %d", string(up), c)
	}
	down, c := CaseWordForward([]rune("FOO BAR"), 3, false)
	if string(down) != "FOO bar" || c != 7 {
		t.Fatalf("downcase skips separator = %q, %d", string(down), c)
	}
	if same, c := CaseWordForward(r, len(r), true); string(same) != "foo bar" || c != 7 {
		t.Fatalf("EOL no-op = %q, %d", string(same), c)
	}
}

func TestCapitalizeWordForward(t *testing.T) {
	out, c := CapitalizeWordForward([]rune("fOO bAR"), 3)
	if string(out) != "fOO Bar" || c != 7 {
		t.Fatalf("capitalize next word = %q, %d", string(out), c)
	}
	out, c = CapitalizeWordForward([]rune("fOO"), 1)
	if string(out) != "fOo" || c != 3 {
		t.Fatalf("capitalize mid-word = %q, %d", string(out), c)
	}
}

func TestUnixFilenameRuboutChainsKills(t *testing.T) {
	SetKillBuffer(nil)
	r := []rune("open lantern-dock/ember river ")
	NoteKey()
	r, pos := UnixFilenameRubout(r, len(r)) // trailing whitespace goes with the word
	if string(r) != "open lantern-dock/ember " || string(KillBuffer()) != "river " {
		t.Fatalf("first C-w: %q, kill %q", string(r), string(KillBuffer()))
	}
	NoteKey()
	r, pos = UnixFilenameRubout(r, pos)
	if string(r) != "open lantern-dock/" || string(KillBuffer()) != "ember river " {
		t.Fatalf("second C-w: %q, kill %q", string(r), string(KillBuffer()))
	}
	NoteKey()
	r, pos = UnixFilenameRubout(r, pos) // the slash goes with its component, the hyphen is no boundary
	if string(r) != "open " || string(KillBuffer()) != "lantern-dock/ember river " {
		t.Fatalf("third C-w: %q, kill %q", string(r), string(KillBuffer()))
	}
	NoteKey()
	if out, _ := Yank(r, pos); string(out) != "open lantern-dock/ember river " {
		t.Fatalf("yank after chained kills: %q", string(out))
	}
	NoteKey() // yank broke the chain: the next kill replaces the buffer
	r, pos = KillWordBackward([]rune("snow_fall"), 9)
	if string(r) != "snow_" || pos != 5 || string(KillBuffer()) != "fall" {
		t.Fatalf("M-Backspace after yank: %q %d, kill %q", string(r), pos, string(KillBuffer()))
	}
	NoteKey() // an unrelated key, e.g. a cursor move
	NoteKey()
	KillLineForward([]rune("abc"), 1)
	if string(KillBuffer()) != "bc" {
		t.Fatalf("C-k after unrelated key: kill %q", string(KillBuffer()))
	}
}
