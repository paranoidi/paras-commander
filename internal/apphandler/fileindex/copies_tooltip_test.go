package fileindex

import "testing"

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
