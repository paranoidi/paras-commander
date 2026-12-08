package previewpanel_test

import (
	"strings"
	"testing"

	"github.com/gdamore/tcell/v3"
	"github.com/gdamore/tcell/v3/color"
	"github.com/paranoidi/paras-commander/internal/ui/previewpanel"
)

func TestWrapHighlightedCellsScrollWidth(t *testing.T) {
	base := tcell.StyleDefault
	var cells []previewpanel.AnsiCell
	for _, r := range "alpha beta gamma" {
		cells = append(cells, previewpanel.AnsiCell{R: r, St: base})
	}
	st := previewpanel.State{
		Open:             true,
		Phase:            previewpanel.PhaseDone,
		Source:           previewpanel.SourceInternalHighlighted,
		HighlightedCells: cells,
	}
	lines := st.WrappedRows(8, base)
	if len(lines) < 2 {
		t.Fatalf("wrapped lines = %d, want >= 2", len(lines))
	}
}

func TestWrapGutterContinuationIndent(t *testing.T) {
	base := tcell.StyleDefault
	gutter := []previewpanel.AnsiCell{
		{R: '2', St: base}, {R: '5', St: base}, {R: ' ', St: base},
	}
	var content []previewpanel.AnsiCell
	for _, r := range `echo "Done: ${dirs} directories, unique files)."` {
		content = append(content, previewpanel.AnsiCell{R: r, St: base})
	}
	cells := append(gutter, content...)
	cells = append(cells, previewpanel.AnsiCell{R: '\n', St: base})
	st := previewpanel.State{
		Open:             true,
		Phase:            previewpanel.PhaseDone,
		Source:           previewpanel.SourceInternalHighlighted,
		HighlightedCells: cells,
		GutterWidth:      3,
	}
	lines := st.WrappedRows(40, base)
	if len(lines) < 2 {
		t.Fatalf("wrapped lines = %d, want >= 2", len(lines))
	}
	if !strings.HasPrefix(lineString(lines[0]), "25 echo") {
		t.Fatalf("first line %q, want gutter then content", lineString(lines[0]))
	}
	cont := lineString(lines[1])
	if len(cont) < 3 || cont[0] != ' ' || cont[1] != ' ' || cont[2] != ' ' {
		t.Fatalf("continuation line %q, want three-space gutter indent", cont)
	}
	if cont[3] >= '0' && cont[3] <= '9' {
		t.Fatalf("continuation line %q, must not start a new line number in gutter", cont)
	}
}

func TestWrapAppliesSearchHighlightForCurrentMatch(t *testing.T) {
	base := tcell.StyleDefault
	matchStyle := base.Foreground(color.Yellow)
	currentStyle := base.Foreground(color.Red)
	var cells []previewpanel.AnsiCell
	for _, r := range "foo bar foo" {
		cells = append(cells, previewpanel.AnsiCell{R: r, St: base})
	}
	st := previewpanel.State{
		Open:             true,
		Phase:            previewpanel.PhaseDone,
		Source:           previewpanel.SourceInternalHighlighted,
		HighlightedCells: cells,
	}
	st.Search = previewpanel.SearchState{
		Active: true,
		Matches: []previewpanel.SearchMatch{
			{Start: 0, End: 3, Line: 0},
			{Start: 8, End: 11, Line: 0},
		},
		Current:      0,
		MatchStyle:   matchStyle,
		CurrentStyle: currentStyle,
	}

	lines := st.WrappedRows(40, base)
	flat := lines[0]
	if flat[0].St != currentStyle {
		t.Fatalf("match 0 (current) style = %+v, want current style", flat[0].St)
	}
	if flat[8].St != matchStyle {
		t.Fatalf("match 1 style = %+v, want match style", flat[8].St)
	}
	if flat[4].St != base {
		t.Fatalf("non-match cell style = %+v, want unchanged base", flat[4].St)
	}
	if st.HighlightedCells[0].St != base {
		t.Fatal("HighlightedCells must not be mutated by the search overlay")
	}

	// Changing Current alone restyles rows without a new layout.
	st.Search.Current = 1
	lines2 := st.WrappedRows(40, base)
	flat2 := lines2[0]
	if flat2[0].St != matchStyle {
		t.Fatalf("after Current change, match 0 style = %+v, want match style", flat2[0].St)
	}
	if flat2[8].St != currentStyle {
		t.Fatalf("after Current change, match 1 style = %+v, want current style", flat2[8].St)
	}
}

func lineString(cells []previewpanel.AnsiCell) string {
	var b strings.Builder
	for _, c := range cells {
		b.WriteRune(c.R)
	}
	return b.String()
}
