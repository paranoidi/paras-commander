package dialog

import (
	"testing"

	"github.com/gdamore/tcell/v3"
	"github.com/paranoidi/paras-commander/internal/tcelltest"
	"github.com/paranoidi/paras-commander/internal/theme"
	"github.com/paranoidi/paras-commander/internal/ui/dialog/dlg"
)

// The cursor row must differ from the other rows wherever focus is, and the header from both.
func TestIndexTagManageCursorRowIsLit(t *testing.T) {
	styles := theme.Default()
	layout := Layout{Width: 100, Height: 30}
	for _, focus := range []dlg.ID{IndexTagManageRows, dlg.Cancel} {
		screen := tcelltest.NewScreen(t, layout.Width, layout.Height)
		st := NewIndexTagManageDialog([]IndexTagRow{{Name: "amber"}, {Name: "birch"}})
		st.Cursor, st.Focus = 1, focus
		DrawIndexTagManageDialog(screen, layout, st, styles)
		p, ok := dlg.Place(layout.Width, layout.Height, IndexTagManageDialogView(&st, layout))
		if !ok {
			t.Fatal("does not fit")
		}
		list, _ := p.Item(IndexTagManageRows)
		at := func(y int) tcell.Style {
			_, style, _ := screen.Get(list.Rect.X, y)
			return style
		}
		header, plain, cursor := at(list.Rect.Y-2), at(list.Rect.Y), at(list.Rect.Y+1)
		if cursor == plain || header == plain || header == cursor {
			t.Errorf("focus %q: header %v, row %v and cursor row %v should all differ", focus, header, plain, cursor)
		}
	}
}
