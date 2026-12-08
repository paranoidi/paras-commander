package panellist

import (
	"testing"

	"github.com/gdamore/tcell/v3"
	"github.com/paranoidi/paras-commander/internal/localfs"
	"github.com/paranoidi/paras-commander/internal/theme"

	"github.com/paranoidi/paras-commander/internal/tcellshim"
)

func TestDuplicateSuffix(t *testing.T) {
	t.Parallel()
	th := theme.Default()
	entry := localfs.Entry{Name: "pebble", Type: localfs.EntryFile}
	suffix := RowSuffix{Duplicate: true}
	if got := SuffixDecorationLen(20, suffix, entry, th); got != 2 {
		t.Fatalf("len = %d, want 2", got)
	}
	runes := EntryDisplayRunes(entry, 20, true, suffix, th)
	if runes[len(runes)-1].Rune != th.IconFilelistDuplicate() {
		t.Fatal("icon not emitted last")
	}
	fg := func(s RowSuffix) tcell.Color {
		st, ok := SuffixSpanStyle(th.IconFilelistDuplicate(), s, entry, "", "", th, false)
		if !ok {
			t.Fatal("no style")
		}
		c, _, _ := tcellshim.StyleParts(st)
		return c
	}
	if fg(suffix) == fg(RowSuffix{Duplicate: true, DuplicateCursor: true}) {
		t.Fatal("cursor mark must differ in color")
	}
	spans := ListingSuffixSpans(SuffixSpanParams{
		Entry: entry, NameWidth: 20, ShowIcons: true, Suffix: suffix, Theme: th,
		NameBGAt: func(int) tcell.Style { return tcell.StyleDefault },
	})
	if len(spans) != 1 {
		t.Fatal("span missing")
	}
}
