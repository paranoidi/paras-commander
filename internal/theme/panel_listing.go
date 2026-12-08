package theme

import (
	"github.com/gdamore/tcell/v2"
	"github.com/paranoidi/paras-commander/internal/localfs"

	"github.com/paranoidi/paras-commander/internal/tcellshim"
)

// PanelListingCursorOpts selects cursor-row styling for file-panel and carousel listings.
type PanelListingCursorOpts struct {
	ChromeBlocked    bool
	FileListActive   bool
	CarouselInactive bool
	Selected         bool
	// FilterUniqueMatch is true when the active quick filter has exactly one matching entry.
	// Activates panel.active.row.cursor.unique styling on the active panel cursor.
	FilterUniqueMatch bool
	// RangePending is true while the panel has a pending range-select anchor; the cursor row
	// then uses panel.row.cursor.range[.selected] in every chrome state.
	RangePending bool
}

// PanelListingFolderStyle is PanelListingEntryStyle with a directory tinted by its folder colour
// (folderColor nil = no tint; blocked chrome is never tinted).
func (t *Theme) PanelListingFolderStyle(entry localfs.Entry, chromeBlocked bool, folderColor func(string) (tcell.Color, bool)) tcell.Style {
	style := t.PanelListingEntryStyle(entry.Type, chromeBlocked)
	if entry.Type == localfs.EntryDirectory && folderColor != nil && !chromeBlocked {
		if c, ok := folderColor(entry.Path); ok {
			style = style.Foreground(c)
		}
	}
	return style
}

// PanelListingEntryStyle returns the base row style for a listing entry by type and chrome state.
func (t *Theme) PanelListingEntryStyle(entryType localfs.EntryType, chromeBlocked bool) tcell.Style {
	if chromeBlocked {
		switch entryType {
		case localfs.EntryDirectory:
			return t.PanelBlockedRowDirectory
		case localfs.EntrySymlink:
			return t.PanelBlockedRowSymlink
		default:
			return t.PanelBlockedRowFile
		}
	}
	switch entryType {
	case localfs.EntryDirectory:
		return t.PanelRowDirectory
	case localfs.EntrySymlink:
		return t.PanelRowSymlink
	default:
		return t.PanelRowFile
	}
}

// PanelListingRangeStyle is rowStyle on the panel.row.range background, or panel.row.range.unselect
// for a range that unselects: a row a pending range covers keeps its foreground, so selected and
// folder colors stay readable.
func (t *Theme) PanelListingRangeStyle(rowStyle tcell.Style, unselect bool) tcell.Style {
	span := t.PanelRowRange
	if unselect {
		span = t.PanelRowRangeUnselect
	}
	_, bg, _ := tcellshim.StyleParts(span)
	return rowStyle.Background(bg)
}

// PanelListingSelectedStyle returns the row style when an entry is selected but not the cursor.
func (t *Theme) PanelListingSelectedStyle(chromeBlocked bool) tcell.Style {
	if chromeBlocked {
		return t.PanelBlockedRowSelected
	}
	return t.PanelRowSelected
}

// PanelListingCursorStyle returns cursor-row styling for file panels and carousel columns.
// base is the row's non-cursor style; when the theme's cursor style leaves fg unset
// (e.g. panel.inactive.row.cursor = { bg = "black" }), the base foreground and attributes
// are kept so entry-type colors (directory blue bold, symlink cyan) survive under the cursor.
func (t *Theme) PanelListingCursorStyle(base tcell.Style, opts PanelListingCursorOpts) tcell.Style {
	cursor := t.panelListingCursorThemeStyle(opts)
	if fg, _, _ := tcellshim.StyleParts(cursor); fg == tcell.ColorDefault {
		_, bg, _ := tcellshim.StyleParts(cursor)
		return base.Background(bg)
	}
	return cursor
}

// PanelListingCursorRow is the cursor (or hover) treatment of one listing row, resolved from one
// PanelListingCursorOpts so the row, its info columns and its icons cannot disagree.
type PanelListingCursorRow struct {
	Line    tcell.Style // the row (PanelListingCursorStyle)
	Info    tcell.Style // its info / detail columns (PanelListingCursorInfoStyle)
	IconKey string      // its icons' cursor key (PanelListingCursorIconKey)
}

// PanelListingCursor resolves the cursor treatment of a row: base is the row's unselected style,
// style its current one (selected or not).
func (t *Theme) PanelListingCursor(base, style tcell.Style, opts PanelListingCursorOpts) PanelListingCursorRow {
	return PanelListingCursorRow{
		Line:    t.PanelListingCursorStyle(style, opts),
		Info:    t.PanelListingCursorInfoStyle(base, opts),
		IconKey: t.PanelListingCursorIconKey(opts),
	}
}

// PanelListingHover is the treatment of the row under the mouse pointer (not the cursor row) in
// every file listing (file list, Duplicates, Unique files): the inactive panel's cursor on the
// panel.row.hover background.
func (t *Theme) PanelListingHover(base, style tcell.Style, selected bool) PanelListingCursorRow {
	row := t.PanelListingCursor(base, style, PanelListingCursorOpts{Selected: selected})
	_, bg, _ := tcellshim.StyleParts(t.PanelRowHover)
	row.Line = row.Line.Background(bg)
	row.Info = row.Info.Background(bg)
	return row
}

// PanelListingCursorInfoStyle is the cursor row's style for its info columns (size, date and the
// rest): the cursor style of base, the row's unselected style, as if the entry were not selected, so
// the columns never take the selected color. A cursor style without a foreground (the inactive
// panel's dim bar) keeps panel.row.info on the cursor background, not the entry-type color.
func (t *Theme) PanelListingCursorInfoStyle(base tcell.Style, opts PanelListingCursorOpts) tcell.Style {
	opts.Selected = false
	cursor := t.panelListingCursorThemeStyle(opts)
	if fg, _, _ := tcellshim.StyleParts(cursor); fg == tcell.ColorDefault {
		return t.PanelListingInfoStyle(cursor, "", tcell.Style{})
	}
	return cursor
}

func (t *Theme) panelListingCursorThemeStyle(opts PanelListingCursorOpts) tcell.Style {
	if opts.RangePending {
		if opts.Selected {
			return t.PanelCursorRangeSelected
		}
		return t.PanelCursorRange
	}
	if opts.ChromeBlocked {
		if opts.Selected {
			return t.PanelBlockedCursorSelected
		}
		return t.PanelBlockedCursor
	}
	if opts.CarouselInactive {
		if opts.Selected {
			return t.PanelCarouselInactiveCursorSelected
		}
		return t.PanelCarouselInactiveCursor
	}
	if opts.FileListActive {
		if opts.FilterUniqueMatch {
			return t.PanelCursorActiveUnique
		}
		if opts.Selected {
			return t.PanelActiveCursorSelected
		}
		return t.PanelCursorActive
	}
	if opts.Selected {
		return t.PanelInactiveCursorSelected
	}
	return t.PanelCursorInactive
}

// PanelListingInfoStyle applies panel.row.info foreground/attributes onto a listing cell's background.
// On the cursor row (cursorKey is the row's cursor style key, "" off the cursor) the info columns take
// cursorInfo's foreground and attributes (PanelListingCursorInfoStyle), so they read like an unselected
// file name on the cursor bar.
func (t *Theme) PanelListingInfoStyle(rowCell tcell.Style, cursorKey string, cursorInfo tcell.Style) tcell.Style {
	if cursorKey != "" {
		fg, _, attrs := tcellshim.StyleParts(cursorInfo)
		_, bg, _ := tcellshim.StyleParts(rowCell)
		return tcell.StyleDefault.Foreground(fg).Background(bg).Attributes(attrs)
	}
	info := t.PanelRowInfo
	if info == (tcell.Style{}) {
		info = t.PanelRowFile
	}
	fg, _, attrs := tcellshim.StyleParts(info)
	_, bg, _ := tcellshim.StyleParts(rowCell)
	return tcell.StyleDefault.Foreground(fg).Background(bg).Attributes(attrs)
}

// PanelListingCursorIconKey returns the theme key for panel.*.row.cursor icon overrides on the cursor row.
func (t *Theme) PanelListingCursorIconKey(opts PanelListingCursorOpts) string {
	if opts.RangePending {
		if opts.Selected {
			return "panel.row.cursor.range.selected"
		}
		return "panel.row.cursor.range"
	}
	if opts.ChromeBlocked {
		if opts.Selected {
			return "panel.blocked.row.cursor.selected"
		}
		return "panel.blocked.row.cursor"
	}
	if opts.CarouselInactive {
		if opts.Selected {
			return "panel.carousel.inactive.row.cursor.selected"
		}
		return "panel.carousel.inactive.row.cursor"
	}
	if opts.FileListActive {
		if opts.FilterUniqueMatch {
			return "panel.active.row.cursor.unique"
		}
		if opts.Selected {
			return "panel.active.row.cursor.selected"
		}
		return "panel.active.row.cursor"
	}
	if opts.Selected {
		return "panel.inactive.row.cursor.selected"
	}
	return "panel.inactive.row.cursor"
}
