package dialog

import (
	"fmt"
	"strings"

	"github.com/gdamore/tcell/v3"
	"github.com/mattn/go-runewidth"
	"github.com/paranoidi/paras-commander/internal/primitive"
	"github.com/paranoidi/paras-commander/internal/search"
	"github.com/paranoidi/paras-commander/internal/theme"
	"github.com/paranoidi/paras-commander/internal/ui/dialog/dlg"
)

// Widget IDs of Manage tags. Close, Back and the rename prompt's buttons are
// dlg.OK and dlg.Cancel.
const (
	IndexTagManageRows      dlg.ID = "index-manage-rows"
	IndexTagManageRenameBtn dlg.ID = "index-manage-rename"
	IndexTagManageDeleteBtn dlg.ID = "index-manage-delete"
	IndexTagManageInput     dlg.ID = "index-manage-input"
	IndexTagManageYes       dlg.ID = "index-manage-yes"
	IndexTagManageNo        dlg.ID = "index-manage-no"
)

const (
	indexTagManageMinWidth   = 46
	indexTagManageCountWidth = 9 // one count column, its gap included
	indexTagManageChrome     = 6 // borders, margins and the scrollbar with its gap
)

// IndexTagManageDialogView is Manage tags' widget spec for its current mode, fitted to layout.
func IndexTagManageDialogView(st *IndexTagManageDialogState, layout Layout) dlg.Spec {
	spec := dlg.Spec{
		Title: "Manage tags", Width: indexTagManageMinWidth, MinWidth: indexTagManageMinWidth,
		MaxHeight: listDialogMaxHeight(layout.Height), Unclamped: true,
	}
	var items []dlg.Item
	switch st.Mode {
	case IndexTagManageRename:
		spec.Title, spec.Buttons = "Rename tag", dlg.OKCancelButtons()
		items = []dlg.Item{
			{Kind: dlg.KindLabel, Label: "New name for tag " + st.Current().Name + ":"},
			{ID: IndexTagManageInput, Kind: dlg.KindInput, Value: st.Input, Cursor: st.InputCursor, Scroll: st.InputScroll},
		}
	case IndexTagManageDelete:
		spec.Title, spec.AltOnly = "Delete tag", true
		spec.Buttons = []dlg.Button{
			{ID: IndexTagManageYes, Label: "Yes", Mnemonic: 'Y', Destructive: true},
			{ID: IndexTagManageNo, Label: "No", Mnemonic: 'N'},
		}
		items = []dlg.Item{
			{Kind: dlg.KindLabel, Label: "Delete tag " + st.Current().Name + "?"},
			{Kind: dlg.KindLabel},
			{Kind: dlg.KindLabel, Label: indexTagUsage(st.Current())},
			{Kind: dlg.KindLabel, Label: "The files themselves are not touched."},
		}
	case IndexTagManageActions:
		spec.Title = "Tag: " + st.Current().Name
		spec.Buttons = []dlg.Button{
			{ID: IndexTagManageRenameBtn, Label: "Rename", Mnemonic: 'R'},
			{ID: IndexTagManageDeleteBtn, Label: "Delete", Mnemonic: 'D', Destructive: true},
			{ID: dlg.Cancel, Label: "Back", Mnemonic: 'B'},
		}
		items = []dlg.Item{{Kind: dlg.KindLabel, Label: indexTagUsage(st.Current())}}
	default:
		// Plain letters are type-to-jump while the list has focus.
		spec.AltOnly = st.Focus == IndexTagManageRows
		spec.TitleQuery, spec.TitleQueryNoMatch = st.JumpQuery, st.jumpNoMatch()
		spec.Buttons = []dlg.Button{{ID: dlg.Cancel, Label: "Close", Mnemonic: 'C'}}
		items, spec.Width = indexTagManageList(st, layout)
	}
	spec.Groups = []dlg.Group{{Columns: [][]dlg.Item{items}}}
	fitted, _ := dlg.FitSpec(layout.Width, layout.Height, spec)
	return fitted
}

// indexTagManageList is the column header and the tag list, and the dialog width they want.
func indexTagManageList(st *IndexTagManageDialogState, layout Layout) (items []dlg.Item, width int) {
	const other = 2*indexTagManageCountWidth + indexTagManageChrome
	name := indexTagManageMinWidth - other
	for _, r := range st.Rows {
		name = max(name, runewidth.StringWidth(r.Name))
	}
	name = max(min(name, layout.Width-4-other), 1) // an unclamped dialog keeps 4 columns free
	line := func(tag, files, dirs string) string {
		tag = primitive.TruncateRight(tag, name)
		return fmt.Sprintf("%s%s%*s%*s", tag, strings.Repeat(" ", max(name-runewidth.StringWidth(tag), 0)),
			indexTagManageCountWidth, files, indexTagManageCountWidth, dirs)
	}
	list := dlg.Item{
		ID: IndexTagManageRows, Kind: dlg.KindList, Scrollbar: true,
		Cursor: st.Cursor, Offset: st.Offset, Height: len(st.Rows), MinHeight: min(indexTagsMinListRows, len(st.Rows)),
	}
	for i, r := range st.Rows {
		row := dlg.ListRow{Text: line(r.Name, fmt.Sprint(r.Files), fmt.Sprint(r.Dirs))}
		// The cursor row stays lit while Close has focus.
		row.Marked = i == st.Cursor && st.Focus != IndexTagManageRows
		if st.JumpQuery != "" {
			row.Match = search.Fuzzy(st.JumpQuery, primitive.TruncateRight(r.Name, name), search.Options{CaseInsensitive: true}).Ranges
		}
		list.Rows = append(list.Rows, row)
	}
	return []dlg.Item{
		{Kind: dlg.KindLabel, Label: line("Tag", "Files", "Dirs"), Style: dlg.TextSection},
		{Kind: dlg.KindSeparator},
		list,
	}, name + other
}

// indexTagUsage says what carries the tag of r.
func indexTagUsage(r IndexTagRow) string {
	count := func(n int, one, many string) string {
		if n == 1 {
			return "1 " + one
		}
		return fmt.Sprintf("%d %s", n, many)
	}
	files, dirs := count(r.Files, "file", "files"), count(r.Dirs, "directory", "directories")
	switch {
	case r.Files == 0 && r.Dirs == 0:
		return "On no indexed entries."
	case r.Dirs == 0:
		return "On " + files + "."
	case r.Files == 0:
		return "On " + dirs + "."
	}
	return "On " + files + " and " + dirs + "."
}

// DrawIndexTagManageDialog paints Manage tags.
func DrawIndexTagManageDialog(screen tcell.Screen, layout Layout, st IndexTagManageDialogState, styles *theme.Theme) {
	dlg.Draw(screen, layout.Width, layout.Height, IndexTagManageDialogView(&st, layout), st.Focus, styles)
}
