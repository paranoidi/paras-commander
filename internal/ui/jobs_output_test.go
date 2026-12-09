package ui

import (
	"reflect"
	"strings"
	"testing"

	"github.com/paranoidi/paras-commander/internal/cmdrun"
)

func TestSanitizeTerminalOutput(t *testing.T) {
	tests := []struct {
		name    string
		in      string
		trimmed bool
		want    []string
	}{
		{"plain lines", "alpha\nbeta\n", false, []string{"alpha", "beta"}},
		{"no trailing newline keeps last line", "alpha\nbeta", false, []string{"alpha", "beta"}},
		{"blank line in the middle stays", "alpha\n\nbeta\n", false, []string{"alpha", "", "beta"}},
		{"only one trailing empty line dropped", "alpha\n\n", false, []string{"alpha", ""}},
		{"empty", "", false, nil},
		{"csi color", "\x1b[1;31mred\x1b[0m text\n", false, []string{"red text"}},
		{"csi cursor and erase", "a\x1b[2K\x1b[10Cb\n", false, []string{"ab"}},
		{"osc terminated by bel", "\x1b]0;window title\x07shown\n", false, []string{"shown"}},
		{"osc terminated by st", "\x1b]8;;http://example.invalid\x1b\\link\n", false, []string{"link"}},
		{"charset selection", "\x1b(Bplain\n", false, []string{"plain"}},
		{"two byte escape", "\x1bcreset\n", false, []string{"reset"}},
		{"carriage return keeps last segment", "10%\r50%\r100%\ndone\n", false, []string{"100%", "done"}},
		{"crlf is a newline", "alpha\r\nbeta\r\n", false, []string{"alpha", "beta"}},
		{"backspace deletes previous rune", "abc\b\bxy\n", false, []string{"axy"}},
		{"backspace at line start", "\bab\n", false, []string{"ab"}},
		{"backspace deletes a whole rune", "hé\bllo\n", false, []string{"hllo"}},
		{"tab stops", "a\tb\n12345678\tc\n", false, []string{"a       b", "12345678        c"}},
		{"other controls dropped", "a\x00b\x07c\x7fd\x0be\n", false, []string{"abcde"}},
		{"unterminated escape at end", "ok\n\x1b[31", false, []string{"ok"}},
		{"trimmed drops partial first line", "tial line\nwhole\n", true, []string{"whole"}},
		{"trimmed with one line", "tial line\n", true, nil},
	}
	for _, tt := range tests {
		got := SanitizeTerminalOutput([]byte(tt.in), tt.trimmed)
		if len(got) == 0 && len(tt.want) == 0 {
			continue
		}
		if !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%s: SanitizeTerminalOutput(%q, %v) = %q, want %q", tt.name, tt.in, tt.trimmed, got, tt.want)
		}
	}
}

func TestJobsOutputLinesCachesUntilWritten(t *testing.T) {
	w := &cmdrun.CappedWriter{Max: 1 << 10}
	_, _ = w.Write([]byte("first\n"))
	a := JobsOutputLines(w)
	if !reflect.DeepEqual(a, []string{"first"}) {
		t.Fatalf("lines = %q", a)
	}
	if b := JobsOutputLines(w); &b[0] != &a[0] {
		t.Fatal("an unchanged buffer was parsed again")
	}
	_, _ = w.Write([]byte("second\n"))
	if got := JobsOutputLines(w); !reflect.DeepEqual(got, []string{"first", "second"}) {
		t.Fatalf("after write: lines = %q", got)
	}
	other := &cmdrun.CappedWriter{Max: 1 << 10}
	_, _ = other.Write([]byte("elsewhere\n"))
	if got := JobsOutputLines(other); !reflect.DeepEqual(got, []string{"elsewhere"}) {
		t.Fatalf("other buffer: lines = %q", got)
	}
}

func TestJobsOutputLinesDropsPartialFirstLineOfTrimmedBuffer(t *testing.T) {
	w := &cmdrun.CappedWriter{Max: 12}
	_, _ = w.Write([]byte("0123456789\nabcdef\n"))
	got := JobsOutputLines(w)
	if !reflect.DeepEqual(got, []string{"abcdef"}) {
		t.Fatalf("lines = %q (marker or partial line leaked)", got)
	}
	if strings.Contains(strings.Join(got, "\n"), "truncated") {
		t.Fatal("truncation marker leaked into output lines")
	}
}

func TestJobEntryShowsOutput(t *testing.T) {
	if JobEntryShowsOutput(JobEntry{}) {
		t.Fatal("nil Output shown")
	}
	w := &cmdrun.CappedWriter{Max: 8}
	if JobEntryShowsOutput(JobEntry{Output: w}) {
		t.Fatal("empty Output shown")
	}
	_, _ = w.Write([]byte("x"))
	if !JobEntryShowsOutput(JobEntry{Output: w}) {
		t.Fatal("written Output hidden")
	}
}

func TestJobsOutputMaxScroll(t *testing.T) {
	if got := JobsOutputMaxScroll(10, 4); got != 6 {
		t.Fatalf("max scroll = %d, want 6", got)
	}
	if got := JobsOutputMaxScroll(3, 4); got != 0 {
		t.Fatalf("max scroll = %d, want 0", got)
	}
}

func TestJobsPaneOrderWithOutput(t *testing.T) {
	got := JobsPaneOrder(true, true, true, true)
	want := []JobsPane{JobsPaneList, JobsPaneConflict, JobsPaneDetail, JobsPaneMessages, JobsPaneOutput, JobsPaneOperations}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("order = %v, want %v", got, want)
	}
	if got := JobsPaneOrder(false, false, true, true); !reflect.DeepEqual(got, []JobsPane{JobsPaneList, JobsPaneDetail, JobsPaneOutput, JobsPaneOperations}) {
		t.Fatalf("output without messages: order = %v", got)
	}
	if got := JobsPaneOrder(false, false, false, true); !reflect.DeepEqual(got, []JobsPane{JobsPaneList, JobsPaneDetail, JobsPaneOperations}) {
		t.Fatalf("no output: order = %v", got)
	}
}
