package ui

import (
	"fmt"
	"slices"
	"testing"
)

func TestCopiesTooltipPlace(t *testing.T) {
	cases := []struct {
		name                          string
		x, rowY, w, h, bottom, screen int
		wantX, wantY                  int
	}{
		{"below when it fits", 10, 5, 20, 3, 20, 100, 10, 6},
		{"above when no room below", 10, 18, 20, 3, 20, 100, 10, 15},
		{"shifted left at the right edge", 90, 5, 20, 3, 20, 100, 80, 6},
		{"never left of the screen", 4, 5, 200, 3, 20, 100, 0, 6},
	}
	for _, c := range cases {
		x, y := copiesTooltipPlace(c.x, c.rowY, c.w, c.h, c.bottom, c.screen)
		if x != c.wantX || y != c.wantY {
			t.Errorf("%s: got (%d, %d), want (%d, %d)", c.name, x, y, c.wantX, c.wantY)
		}
	}
}

func TestCopiesTooltipRows(t *testing.T) {
	mk := func(n int) []string {
		l := make([]string, n)
		for i := range l {
			l[i] = fmt.Sprintf("path%d", i)
		}
		return l
	}
	if got, want := copiesTooltipRows(mk(10)), mk(10); !slices.Equal(got, want) {
		t.Errorf("10 lines: got %v, want unchanged", got)
	}
	want := append(mk(9), "+3 more")
	if got := copiesTooltipRows(mk(12)); !slices.Equal(got, want) {
		t.Errorf("12 lines: got %v, want %v", got, want)
	}
}
