package ui

import (
	"testing"

	"github.com/paranoidi/paras-commander/internal/localfs"
	"github.com/paranoidi/paras-commander/internal/panel"
	"github.com/paranoidi/paras-commander/internal/pathloc"
)

func hashedPanel(dir string, withIndex bool, hashes map[string]string, order ...string) panel.State {
	s := panel.State{Path: pathloc.MustParse(dir), WithIndex: withIndex}
	for _, n := range order {
		s.Entries = append(s.Entries, localfs.Entry{Name: n, Path: dir + "/" + n, Type: localfs.EntryFile, ContentHash: hashes[n]})
	}
	return s
}

func TestDuplicateMarksMergeBothPanels(t *testing.T) {
	t.Parallel()
	m := Model{ActivePanel: PrimaryPanel,
		Primary:   hashedPanel("/harbor", true, map[string]string{"lantern": "twin", "anchor": "odd"}, "lantern", "anchor"),
		Secondary: hashedPanel("/meadow", true, map[string]string{"violin": "twin", "pebble": "solo"}, "violin", "pebble")}

	counts, cursor := duplicateMarks(m)
	if counts.of("twin") != 2 || counts.of("odd") != 1 || counts.of("solo") != 1 || cursor != "twin" {
		t.Fatalf("counts = %v cursor = %q", counts, cursor)
	}

	m.ActivePanel = SecondaryPanel
	m.Secondary.Cursor = 1
	if _, cursor = duplicateMarks(m); cursor != "solo" {
		t.Fatalf("secondary cursor hash = %q, want solo", cursor)
	}
}

func TestDuplicateMarksIgnorePanelWithoutIndex(t *testing.T) {
	t.Parallel()
	m := Model{ActivePanel: PrimaryPanel,
		Primary:   hashedPanel("/harbor", true, map[string]string{"lantern": "twin"}, "lantern"),
		Secondary: hashedPanel("/meadow", false, map[string]string{"violin": "twin"}, "violin")}
	if counts, _ := duplicateMarks(m); counts.of("twin") != 1 {
		t.Fatalf("counts = %v, a panel without the index must not count", counts)
	}
	m.ActivePanel = SecondaryPanel
	if _, cursor := duplicateMarks(m); cursor != "" {
		t.Fatalf("cursor hash = %q, want none from a panel without the index", cursor)
	}
}
