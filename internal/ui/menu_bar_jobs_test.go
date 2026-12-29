package ui

import (
	"strings"
	"testing"

	"github.com/gdamore/tcell/v3"
	"github.com/gdamore/tcell/v3/color"
	"github.com/paranoidi/paras-commander/internal/tcellshim"
	"github.com/paranoidi/paras-commander/internal/tcelltest"
	"github.com/paranoidi/paras-commander/internal/theme"
)

func TestMenuBarProgressCutoff(t *testing.T) {
	t.Parallel()
	if got := menuBarProgressCutoff(0.5, 10); got != 5 {
		t.Fatalf("50%% of 10 => 5 filled, got %d", got)
	}
	if got := menuBarProgressCutoff(1, 3); got != 3 {
		t.Fatalf("100%% => all filled, got %d", got)
	}
	if got := menuBarProgressCutoff(0, 8); got != 0 {
		t.Fatalf("0%% => none filled, got %d", got)
	}
}

func TestDrawMenuBarJobsGapLightbar(t *testing.T) {
	t.Parallel()
	styles := theme.Default()
	gfxHead := tcell.StyleDefault.Foreground(color.White)
	gfxTrail := tcell.StyleDefault.Foreground(color.Green)
	styles.MenuProgressDoneGfx = []tcell.Style{gfxHead, gfxTrail}

	screen := tcelltest.NewScreen(t, 10, 3)

	strip := MenuBarJobsStrip{HasProgress: true, ProgressFrac: 1, LightbarHead: 1}
	if exited := DrawMenuBarJobsGap(screen, 0, 0, 7, strip, styles); exited {
		t.Fatal("head 1 of 5 done cells must not report exited")
	}
	// Exited once the whole gradient has slid past the 5-cell done span.
	strip.LightbarHead = 5 + len(styles.MenuProgressDoneGfx) - 1
	if exited := DrawMenuBarJobsGap(screen, 1, 0, 7, strip, styles); !exited {
		t.Fatal("head past done edge + gradient must report exited")
	}

	_, gotHeadStyle, _ := screen.Get(2, 0)
	if gotHeadStyle != styles.MenuPillOn(gfxHead) {
		t.Fatalf("cell 1 style = %v, want light-bar head %v", gotHeadStyle, gfxHead)
	}
	_, gotTrailStyle, _ := screen.Get(1, 0)
	if gotTrailStyle != styles.MenuPillOn(gfxTrail) {
		t.Fatalf("cell 0 style = %v, want light-bar trail %v", gotTrailStyle, gfxTrail)
	}
	for x := 2; x < 5; x++ {
		_, gotStyle, _ := screen.Get(x+1, 0)
		if gotStyle != styles.MenuPillOn(styles.MenuProgressDone) {
			t.Fatalf("cell %d style = %v, want plain done style %v", x, gotStyle, styles.MenuProgressDone)
		}
	}
	// The exited frame paints no gradient cell; the caller resets the head and repaints.
	for x := 0; x < 5; x++ {
		if _, gotStyle, _ := screen.Get(x+1, 1); gotStyle != styles.MenuPillOn(styles.MenuProgressDone) {
			t.Fatalf("exited frame: cell %d style = %v, want plain done style", x, gotStyle)
		}
	}
}

func TestDrawMenuBarJobsGapDeleteLightbar(t *testing.T) {
	t.Parallel()
	styles := theme.Default()
	doneGfxHead := tcell.StyleDefault.Foreground(color.White)
	doneGfxTrail := tcell.StyleDefault.Foreground(color.Green)
	delGfxHead := tcell.StyleDefault.Foreground(color.Red)
	delGfxTrail := tcell.StyleDefault.Foreground(color.Yellow)
	styles.MenuProgressDoneGfx = []tcell.Style{doneGfxHead, doneGfxTrail}
	styles.MenuProgressDeleteGfx = []tcell.Style{delGfxHead, delGfxTrail}

	screen := tcelltest.NewScreen(t, 10, 2)

	strip := MenuBarJobsStrip{HasProgress: true, ProgressFrac: 1, Deleting: true, LightbarHead: 1}
	if exited := DrawMenuBarJobsGap(screen, 0, 0, 7, strip, styles); exited {
		t.Fatal("head 1 of 5 done cells must not report exited")
	}

	_, gotHeadStyle, _ := screen.Get(2, 0)
	if gotHeadStyle != styles.MenuPillOn(delGfxHead) {
		t.Fatalf("cell 1 style = %v, want delete light-bar head %v", gotHeadStyle, delGfxHead)
	}
	_, gotTrailStyle, _ := screen.Get(1, 0)
	if gotTrailStyle != styles.MenuPillOn(delGfxTrail) {
		t.Fatalf("cell 0 style = %v, want delete light-bar trail %v", gotTrailStyle, delGfxTrail)
	}
}

// TestDrawMenuBarJobsGapRemovingUsesRemoveGradient checks a move's source removal draws
// MenuProgressRemoveGfx, and falls back to the delete gradient when the theme defines none.
func TestDrawMenuBarJobsGapRemovingUsesRemoveGradient(t *testing.T) {
	t.Parallel()
	styles := theme.Default()
	delGfx := []tcell.Style{tcell.StyleDefault.Foreground(color.Purple), tcell.StyleDefault.Foreground(color.Orange)}
	remGfx := []tcell.Style{tcell.StyleDefault.Foreground(color.Red), tcell.StyleDefault.Foreground(color.Yellow)}
	styles.MenuProgressDeleteGfx = delGfx
	styles.MenuProgressRemoveGfx = nil // as a theme without remove.gfx keys

	headAndTrail := func(styles *theme.Theme) (tcell.Style, tcell.Style) {
		t.Helper()
		screen := tcelltest.NewScreen(t, 10, 2)
		strip := MenuBarJobsStrip{HasProgress: true, ProgressFrac: 1, Removing: true, LightbarHead: 1}
		DrawMenuBarJobsGap(screen, 0, 0, 7, strip, styles)
		_, head, _ := screen.Get(2, 0)
		_, trail, _ := screen.Get(1, 0)
		return head, trail
	}

	if head, trail := headAndTrail(styles); head != styles.MenuPillOn(delGfx[0]) || trail != styles.MenuPillOn(delGfx[1]) {
		t.Fatalf("no remove gradient: head/trail = %v/%v, want delete gradient %v/%v", head, trail, delGfx[0], delGfx[1])
	}
	styles.MenuProgressRemoveGfx = remGfx
	if head, trail := headAndTrail(styles); head != styles.MenuPillOn(remGfx[0]) || trail != styles.MenuPillOn(remGfx[1]) {
		t.Fatalf("head/trail = %v/%v, want remove gradient %v/%v", head, trail, remGfx[0], remGfx[1])
	}
}

func TestDrawMenuBarJobsGapIndeterminatePingPong(t *testing.T) {
	t.Parallel()
	styles := theme.Default()
	gfx0 := tcell.StyleDefault.Foreground(color.Purple)
	gfx1 := tcell.StyleDefault.Foreground(color.Orange)
	styles.MenuProgressDoneGfx = []tcell.Style{gfx0, gfx1}

	screen := tcelltest.NewScreen(t, 10, 3)

	// width 7, two of them caps => progW 5, period 8; LightbarHead 6 => p=6 => x=2, moving left.
	strip := MenuBarJobsStrip{HasProgress: true, ProgressIndeterminate: true, LightbarHead: 6}
	exited := DrawMenuBarJobsGap(screen, 0, 0, 7, strip, styles)
	if exited {
		t.Fatal("exited = true at LightbarHead 6, want false")
	}
	wantStyle := map[int]tcell.Style{
		0: styles.MenuProgressRemaining,
		1: styles.MenuProgressRemaining,
		2: gfx0,
		3: gfx1,
		4: styles.MenuProgressDone,
	}
	for x, want := range wantStyle {
		_, got, _ := screen.Get(x+1, 0)
		if want = styles.MenuPillOn(want); got != want {
			t.Fatalf("cell %d style = %v, want %v", x, got, want)
		}
	}

	strip.LightbarHead = 7
	if exited = DrawMenuBarJobsGap(screen, 1, 0, 7, strip, styles); exited {
		t.Fatal("exited = true at LightbarHead 7 (last leftward frame), want false")
	}
	strip.LightbarHead = 8 // back at cell 0 after a full bounce
	if exited = DrawMenuBarJobsGap(screen, 1, 0, 7, strip, styles); !exited {
		t.Fatal("exited = false at LightbarHead 8, want true")
	}
}

// menuBarJobsText draws strip into a width-cell gap and returns the row with the pill caps as
// brackets, the divider as "/" and the bar glyphs as "=".
func menuBarJobsText(t *testing.T, width int, strip MenuBarJobsStrip) (string, tcell.Screen) {
	t.Helper()
	styles := theme.Default()
	styles.UseNerdfontIcons = true
	screen := tcelltest.NewScreen(t, width, 3)
	DrawMenuBarJobsGap(screen, 0, 0, width, strip, styles)
	icon := func(status string) string { return string(styles.IconMenuJob(status)) }
	return strings.NewReplacer(
		string(styles.IconMenuPillLeft()), "[", string(styles.IconMenuPillRight()), "]",
		string(styles.IconMenuPillDivider()), "/", string(styles.IconMenuPillSpeed()), "S",
		string(styles.IconMenuProgressDone()), "=", string(styles.IconMenuProgressRemaining()), "=",
		icon("completed"), "C", icon("queued"), "Q", icon("failed"), "F", icon("decision"), "D",
		icon("paused"), "P", icon("running"), "R",
	).Replace(tcelltest.TextAt(screen, 0, 0, width)), screen
}

func TestDrawMenuBarJobsGapPills(t *testing.T) {
	t.Parallel()
	group := func(status string, n int) MenuBarJobGroup { return MenuBarJobGroup{Status: status, Count: n} }
	busy := MenuBarJobsStrip{
		Groups:      []MenuBarJobGroup{group("completed", 3), group("failed", 2), group("queued", 12), group("running", 1)},
		HasProgress: true, ProgressFrac: 0.5, SpeedSlot: true, Speed: "98MB/s", ETASlot: true, ETA: "4m05s",
	}
	starting := busy
	starting.Speed, starting.ETA = "", ""
	deleting := MenuBarJobsStrip{
		Groups:      []MenuBarJobGroup{group("running", 1)},
		HasProgress: true, ProgressFrac: 0.5, Deleting: true, ETASlot: true, ETA: "8s",
	}
	tests := []struct {
		name  string
		width int
		strip MenuBarJobsStrip
		want  string
	}{
		{"everything", 55, busy, "[C 3 / Q 12] [F 2] [R 1 / S  98MB/s ==========   4m05s]"},
		{"blank speed and ETA keep their place", 55, starting, "[C 3 / Q 12] [F 2] [R 1 / S         ==========        ]"},
		{"ETA goes first", 40, busy, "[C 3 / Q 12] [F 2] [R 1 / S  98MB/s ===]"},
		{"then the speed", 30, busy, "[C 3 / Q 12] [F 2] [R 1 =====]"},
		{"then the bar", 26, busy, "[C 3 / Q 12] [F 2] [R 1]"},
		{"then the quiet counts", 20, busy, "[F 2] [R 1]"},
		{"then the running count", 8, busy, "[F 2]"},
		{"running count only", 5, deleting, "[R 1]"},
		{"no room", 4, busy, ""},
		{"delete has no speed", 25, deleting, "[R 1 ===========      8s]"},
		{"paused", 24, MenuBarJobsStrip{
			Groups:      []MenuBarJobGroup{group("queued", 4), group("paused", 1)},
			HasProgress: true, ProgressFrac: 0.5,
		}, "[Q 4] [P 1] [==========]"},
		{"finished", 30, MenuBarJobsStrip{Groups: []MenuBarJobGroup{group("completed", 16), group("failed", 1)}}, "[C 16] [F 1]"},
		{"idle", 30, MenuBarJobsStrip{}, ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, _ := menuBarJobsText(t, tc.width, tc.strip)
			if got = strings.TrimRight(got, " "); got != tc.want {
				t.Fatalf("width %d:\n got %q\nwant %q", tc.width, got, tc.want)
			}
		})
	}
}

// TestDrawMenuBarJobsGapPillFills checks only failed, waiting and paused jobs get a coloured pill.
func TestDrawMenuBarJobsGapPillFills(t *testing.T) {
	t.Parallel()
	styles := theme.Default()
	_, grey, _ := tcellshim.StyleParts(styles.MenuPillText)
	for status, alert := range map[string]bool{
		"scanning": false, "completed": false, "queued": false, "running": false, "canceling": false,
		"failed": true, "decision": true, "paused": true,
	} {
		_, screen := menuBarJobsText(t, 20, MenuBarJobsStrip{Groups: []MenuBarJobGroup{{Status: status, Count: 1}}})
		want := grey
		if alert {
			want, _, _ = tcellshim.StyleParts(styles.StatusStyle(status))
		}
		_, capStyle, _ := screen.Get(0, 0)
		_, countStyle, _ := screen.Get(3, 0)
		capColor, _, _ := tcellshim.StyleParts(capStyle)
		_, fill, _ := tcellshim.StyleParts(countStyle)
		if capColor != want || fill != want {
			t.Errorf("%s: cap %v, fill %v, want %v", status, capColor, fill, want)
		}
	}
}

// TestDrawMenuBarJobsGapRemovingKeepsLayout checks a move removing its sources only changes colours.
func TestDrawMenuBarJobsGapRemovingKeepsLayout(t *testing.T) {
	t.Parallel()
	strip := MenuBarJobsStrip{
		Groups:      []MenuBarJobGroup{{Status: "running", Count: 1}},
		HasProgress: true, ProgressFrac: 0.5, SpeedSlot: true, Speed: "120MB/s", ETASlot: true, ETA: "12s",
	}
	copying, _ := menuBarJobsText(t, 40, strip)
	strip.Removing = true
	if removing, _ := menuBarJobsText(t, 40, strip); removing != copying {
		t.Fatalf("removing = %q, copying = %q; want the same layout", removing, copying)
	}
}

func TestDrawMenuBarJobsGapWithoutNerdFont(t *testing.T) {
	t.Parallel()
	strip := MenuBarJobsStrip{
		Groups:    []MenuBarJobGroup{{Status: "completed", Count: 3}, {Status: "queued", Count: 12}, {Status: "failed", Count: 2}, {Status: "running", Count: 1}},
		SpeedSlot: true, Speed: "98MB/s",
	}
	screen := tcelltest.NewScreen(t, 60, 3)
	DrawMenuBarJobsGap(screen, 0, 0, 60, strip, theme.Default())
	if got, want := strings.TrimRight(tcelltest.TextAt(screen, 0, 0, 60), " "), " * 3 | q 12   x 2   > 1 |  98MB/s"; got != want {
		t.Fatalf("strip = %q, want %q", got, want)
	}
}
