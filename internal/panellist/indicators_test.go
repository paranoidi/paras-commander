package panellist

import (
	"testing"

	"github.com/gdamore/tcell/v3"
	"github.com/paranoidi/paras-commander/internal/localfs"
	"github.com/paranoidi/paras-commander/internal/theme"

	"github.com/paranoidi/paras-commander/internal/tcellshim"
)

func TestSuffixSpanStyleFilelistUsesCursorIconOnCursorRow(t *testing.T) {
	th := theme.Default()
	th.PanelFileIconFG = map[string]tcell.Color{
		"panel.active.row.cursor": tcell.NewRGBColor(1, 2, 3),
	}
	suffix := RowSuffix{NewFileTier: NewFileMarkLatest, SubtreeSelection: true}
	st, ok := SuffixSpanStyle(th.IconFilelistNew(), suffix, localfs.Entry{}, "", "panel.active.row.cursor", th, false)
	if !ok {
		t.Fatal("expected new-file suffix style")
	}
	fg, _, _ := tcellshim.StyleParts(st)
	want := th.PanelFileIconFG["panel.active.row.cursor"]
	if fg != want {
		t.Fatalf("new suffix fg = %v, want cursor icon %v", fg, want)
	}
	stSub, ok := SuffixSpanStyle(th.IconFilelistSelectionSubtree(), suffix, localfs.Entry{}, "", "panel.active.row.cursor", th, false)
	if !ok {
		t.Fatal("expected subtree suffix style")
	}
	fgSub, _, _ := tcellshim.StyleParts(stSub)
	if fgSub != want {
		t.Fatalf("subtree suffix fg = %v, want cursor icon %v", fgSub, want)
	}
}

func TestSuffixSpanStyleNewFilePreviousUsesPreviousIndicatorColor(t *testing.T) {
	th := theme.Default()
	suffix := RowSuffix{NewFileTier: NewFileMarkPrevious}
	st, ok := SuffixSpanStyle(th.IconFilelistNew(), suffix, localfs.Entry{}, "", "", th, false)
	if !ok {
		t.Fatal("expected style")
	}
	fg, _, _ := tcellshim.StyleParts(st)
	wantFG, _, _ := tcellshim.StyleParts(th.PanelRowMarkNewPrevious)
	if fg != wantFG {
		t.Fatalf("fg = %v, want panel.row.mark.new.previous %v", fg, wantFG)
	}
}

func TestSuffixSpanStyleFilelistFallsBackOffCursorRow(t *testing.T) {
	th := theme.Default()
	suffix := RowSuffix{NewFileTier: NewFileMarkLatest}
	st, ok := SuffixSpanStyle(th.IconFilelistNew(), suffix, localfs.Entry{}, "", "", th, false)
	if !ok {
		t.Fatal("expected style")
	}
	fg, _, _ := tcellshim.StyleParts(st)
	wantFG, _, _ := tcellshim.StyleParts(th.PanelRowMarkNew)
	if fg != wantFG {
		t.Fatalf("fg = %v, want panel.row.mark.new %v", fg, wantFG)
	}
}

func TestSuffixSpanStyleNoPermission(t *testing.T) {
	th := theme.Default()
	entry := localfs.Entry{Name: "alpha.txt", Type: localfs.EntryFile, AccessDenied: true}
	stPerm, ok := SuffixSpanStyle(th.IconFilelistNoPermission(), RowSuffix{}, entry, "", "", th, false)
	if !ok {
		t.Fatal("expected no-permission suffix style")
	}
	fgPerm, _, _ := tcellshim.StyleParts(stPerm)
	wantPermFG, _, _ := tcellshim.StyleParts(th.PanelRowMarkNoPermission)
	if fgPerm != wantPermFG {
		t.Fatalf("fg = %v, want panel.row.mark.no_permission %v", fgPerm, wantPermFG)
	}
}

func TestSuffixDecorationLenReservesPermissionMark(t *testing.T) {
	th := theme.Default()
	entry := localfs.Entry{Name: "alpha.txt", Type: localfs.EntryFile, AccessDenied: true}
	got := SuffixDecorationLen(20, RowSuffix{}, entry, th)
	if got != 2 {
		t.Fatalf("SuffixDecorationLen = %d, want 2", got)
	}
}

func TestSuffixDecorationLenReservesPinnedMark(t *testing.T) {
	th := theme.Default()
	entry := localfs.Entry{Name: "alpha.txt", Type: localfs.EntryFile}
	got := SuffixDecorationLen(20, RowSuffix{Pinned: true}, entry, th)
	if got != 2 {
		t.Fatalf("SuffixDecorationLen = %d, want 2", got)
	}
}

func TestEntryDisplayRunesAppendsPinIcon(t *testing.T) {
	th := theme.Default()
	entry := localfs.Entry{Name: "alpha.txt", Type: localfs.EntryFile}
	display := EntryDisplayRunes(entry, 20, true, RowSuffix{Pinned: true}, th)
	runes := RunesFromDisplay(display)
	wantIcon := pinIconRune(th)
	found := false
	for _, r := range runes {
		if r == wantIcon {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("display runes %q missing pin icon %q", string(runes), string(wantIcon))
	}
}

func TestSuffixSpanStylePinned(t *testing.T) {
	th := theme.Default()
	entry := localfs.Entry{Name: "alpha.txt", Type: localfs.EntryFile}
	st, ok := SuffixSpanStyle(pinIconRune(th), RowSuffix{Pinned: true}, entry, "", "", th, false)
	if !ok {
		t.Fatal("expected pinned suffix style")
	}
	fg, _, _ := tcellshim.StyleParts(st)
	wantFG, _, _ := tcellshim.StyleParts(th.PanelRowMarkPinned)
	if fg != wantFG {
		t.Fatalf("fg = %v, want panel.row.mark.pinned %v", fg, wantFG)
	}
	_, ok = SuffixSpanStyle(pinIconRune(th), RowSuffix{Pinned: false}, entry, "", "", th, false)
	if ok {
		t.Fatal("expected no style when not pinned")
	}
}

func TestListingSuffixSpansPinnedOnlyReturnsSpan(t *testing.T) {
	th := theme.Default()
	entry := localfs.Entry{Name: "alpha.txt", Type: localfs.EntryFile}
	spans := ListingSuffixSpans(SuffixSpanParams{
		Entry: entry, NameWidth: 20, ShowIcons: true, Suffix: RowSuffix{Pinned: true}, Theme: th,
		NameBGAt: func(int) tcell.Style { return tcell.StyleDefault },
	})
	if len(spans) != 1 {
		t.Fatalf("spans len = %d, want 1 pin icon", len(spans))
	}
}

func TestListingSuffixSpansCursorIconOnCursorRow(t *testing.T) {
	th := theme.Default()
	th.PanelFileIconFG = map[string]tcell.Color{
		"panel.active.row.cursor": tcell.PaletteColor(0),
	}
	entry := localfs.Entry{Name: "alpha.txt", Type: localfs.EntryFile}
	suffix := RowSuffix{NewFileTier: NewFileMarkLatest}
	spans := ListingSuffixSpans(SuffixSpanParams{
		Entry: entry, NameWidth: 20, ShowIcons: true, Suffix: suffix, Theme: th, CursorStyleKey: "panel.active.row.cursor",
		NameBGAt: func(int) tcell.Style { return th.PanelCursorActive },
	})
	if len(spans) != 1 {
		t.Fatalf("spans len = %d, want 1 new-file icon", len(spans))
	}
	fg, _, _ := tcellshim.StyleParts(spans[0].Style)
	if fg != tcell.PaletteColor(0) {
		t.Fatalf("span fg = %v, want cursor icon color", fg)
	}
}

func TestEntryDisplayRunesJobSuffixOrderIsJobQueuedOperation(t *testing.T) {
	th := theme.Default()
	suffix := RowSuffix{JobSuffix: JobSuffix{JobIcon: 'J', JobQueuedIcon: 'Q', JobOpIcon: 'M'}}
	got := RunesFromDisplay(EntryDisplayRunes(localfs.Entry{Name: "harbor.txt", Type: localfs.EntryFile}, 40, true, suffix, th))
	want := []rune{' ', 'J', ' ', 'Q', ' ', 'M'}
	tail := got[len(got)-len(want):]
	if string(tail) != string(want) {
		t.Fatalf("suffix tail = %q, want %q", string(tail), string(want))
	}
	if n := SuffixDecorationLen(40, suffix, localfs.Entry{}, th); n != 6 {
		t.Fatalf("SuffixDecorationLen = %d, want 6", n)
	}
}
