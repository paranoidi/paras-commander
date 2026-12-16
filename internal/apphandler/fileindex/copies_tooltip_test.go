package fileindex

import (
	"testing"

	fi "github.com/paranoidi/paras-commander/internal/fileindex"
	"github.com/paranoidi/paras-commander/internal/ui"
)

func TestShortestCopyPath(t *testing.T) {
	cases := []struct{ dir, path, want string }{
		{"/lantern/orchard", "/lantern/orchard/meadow/ember.txt", "meadow/ember.txt"},         // relative is shorter
		{"/lantern/orchard/meadow/quartz", "/lantern/ember.txt", "../../../ember.txt"},        // tie goes to relative
		{"/lantern/orchard/meadow/quartz/willow", "/lantern/ember.txt", "/lantern/ember.txt"}, // absolute is shorter
	}
	for _, c := range cases {
		if got := shortestCopyPath(c.dir, c.path); got != c.want {
			t.Errorf("shortestCopyPath(%q, %q) = %q, want %q", c.dir, c.path, got, c.want)
		}
	}
}

func TestCopiesColumnCount(t *testing.T) {
	cols := []ui.MetaColumnState{
		{EntryName: fi.TagsColumn, Results: map[string]string{"/harbor/violet.txt": "3"}},
		{EntryName: fi.CopiesColumn, Results: map[string]string{"/harbor/violet.txt": "3", "/harbor/pebble.txt": "-"}},
	}
	cases := []struct {
		cols  []ui.MetaColumnState
		path  string
		n     int
		shown bool
	}{
		{cols, "/harbor/violet.txt", 3, true},
		{cols, "/harbor/pebble.txt", 0, true}, // blank cell
		{cols, "/harbor/saddle.txt", 0, true}, // pending or not listed
		{cols[:1], "/harbor/violet.txt", 0, false},
	}
	for _, c := range cases {
		if n, shown := copiesColumnCount(c.cols, c.path); n != c.n || shown != c.shown {
			t.Errorf("copiesColumnCount(%q) = %d, %v, want %d, %v", c.path, n, shown, c.n, c.shown)
		}
	}
}
