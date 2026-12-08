package panelcarousel

import (
	"fmt"
	"testing"

	"github.com/paranoidi/paras-commander/internal/localfs"
	"github.com/paranoidi/paras-commander/internal/panel"
	"github.com/paranoidi/paras-commander/internal/pathloc"
	"github.com/paranoidi/paras-commander/internal/tcelltest"
	"github.com/paranoidi/paras-commander/internal/theme"
	"github.com/paranoidi/paras-commander/internal/ui/geom"
	"github.com/paranoidi/paras-commander/internal/uiscrollbar"

	"github.com/paranoidi/paras-commander/internal/tcellshim"
)

func TestCarouselHeaderFillsScrollbarLane(t *testing.T) {
	t.Parallel()
	screen := tcelltest.NewScreen(t, 80, 25)

	entries := make([]localfs.Entry, 40)
	for i := range entries {
		name := fmt.Sprintf("file-%03d", i)
		entries[i] = localfs.Entry{Name: name, Path: "/vol/" + name, Type: localfs.EntryFile, Size: 62464}
	}
	center := panel.State{
		Path: pathloc.MustParse("/vol"),
		Entries: append([]localfs.Entry{
			{Name: "birch", Path: "/vol/birch", Type: localfs.EntryDirectory},
		}, entries...),
		Cursor:       20,
		ScrollOffset: 15,
	}
	frame := geom.Rect{X: 0, Y: 0, Width: 92, Height: 18}
	screen.SetSize(frame.Width, frame.Height)
	styles := theme.Default()

	DrawBody(screen, BodyParams{
		Frame:                 frame,
		Center:                center,
		Parent:                Column{Kind: ColumnParent, Populated: true, Snapshot: panel.ListingSnapshot{Entries: entries}},
		Child:                 Column{Kind: ColumnChild, Populated: true, Snapshot: panel.ListingSnapshot{Entries: entries}},
		Styles:                styles,
		FileListActive:        true,
		ShowIcons:             false,
		HeaderStyle:           styles.PanelActiveHeader,
		HeaderCarouselStyle:   styles.PanelActiveHeaderCarousel,
		SurfaceStyle:          styles.PanelActiveSurface,
		ShowChildColumn:       true,
		ScrollbarStyle:        uiscrollbar.StyleThumb,
		ScrollbarShowInactive: true,
		InactiveFrameStyle:    styles.PanelInactiveFrame,
		Layout:                DefaultLayout(),
	})

	headerY := frame.Y + 1
	cols := SplitColumns(frame, true, DefaultLayout(), [3]int{})
	for i, col := range cols {
		sbX := col.X + col.Width - 1
		wantStyle := styles.PanelActiveHeaderCarousel
		if i == 1 {
			wantStyle = styles.PanelActiveHeader
		}
		_, wantBG, _ := tcellshim.StyleParts(wantStyle)
		_, gotStyle, _ := screen.Get(sbX, headerY)
		_, gotBG, _ := tcellshim.StyleParts(gotStyle)
		if gotBG != wantBG {
			t.Fatalf("col %d header scrollbar lane at x=%d bg=%v, want header bg %v", i, sbX, gotBG, wantBG)
		}
	}
}
