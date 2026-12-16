package ui

import "testing"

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
