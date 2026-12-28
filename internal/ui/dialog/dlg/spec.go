// Package dlg is a small declarative dialog engine. A dialog is described once as a plain-data
// Spec (widgets, Tab groups, mnemonics, buttons); Place computes the geometry in a single pass,
// and Draw, HandleKey and Click / Wheel all derive from that Spec and Placement, so painting,
// focus order, mnemonics and mouse hitboxes cannot drift apart. State stays with the caller
// (View(state) -> Spec); the engine reports activations as Events instead of calling back.
//
// The package must not import internal/ui/dialog: dialog builds specs and imports dlg.
package dlg

import (
	"strconv"
	"strings"

	"github.com/paranoidi/paras-commander/internal/primitive"
	"github.com/paranoidi/paras-commander/internal/search"
	"github.com/paranoidi/paras-commander/internal/ui/dialog/internal/draw"
	"github.com/paranoidi/paras-commander/internal/uiscrollbar"
)

// ID names a widget. OK and Cancel are the conventional button IDs.
type ID string

const (
	OK     ID = "ok"
	Cancel ID = "cancel"
)

// Kind is the widget type of an Item.
type Kind int

const (
	KindRadio Kind = iota
	KindCheckbox
	// KindLabel is a static text row in the dialog's text style. It has no state and is never
	// focusable or hit-testable, so its ID is optional. An empty Label is a blank spacer row. A
	// label cell of a row may carry a Mnemonic: Alt+letter steps the row's radios (HandleMnemonic).
	KindLabel
	// KindSeparator is a full-width horizontal rule (border to border) in the frame's border style.
	// A non-empty Label is drawn centered in it, padded with one space on each side. It is never
	// focusable or a hit target, so its ID is optional; a group made only of separators and labels
	// is not a Tab segment. It always spans the dialog, whatever column it sits in.
	KindSeparator
	// KindInput is a single-line text input across its column's text width (the content width,
	// DialogTextX / DialogContentWidth, in a one-column group). The engine only draws and places it: it does not edit text, the caller
	// keeps Value/Cursor/Scroll in its own state (see HandleKey for the key contract).
	KindInput
	// KindList is a scrollable list of plain-data rows (Item.Rows) with a cursor. The engine
	// draws it, moves its cursor and scroll offset (ListMove events) and reports the activated
	// row, but the rows, Cursor and Offset stay in the caller's state like an input's text. It is
	// its own Tab segment (unless Driven) and, while it has no rows, is skipped by every focus move.
	// See HandleKey for the key contract.
	//
	// Row features: Text, fuzzy-match highlights (Match), a leading Icon, an invalid-path variant
	// (Missing), trailing Marks (pinned / job / missing icons), a radio-style marker (Marked, with
	// Item.Markers), checkbox cells side by side (ListRow.Cells, Item.CellColumns) and the cursor
	// row's focus style.
	KindList
	// KindSpacer reserves Height rows of the column for the caller to paint after Draw (the
	// overlay escape hatch, see dialogs.md). It is never focusable or a hit target and its ID
	// is optional; Placement.Item(id) returns its rect.
	KindSpacer
	// KindRow lays Cells out left to right on one dialog row (see Item.Cells). It has no ID of its
	// own: its cells are the widgets, each with its own placed rect, focus stop and mouse hit rect.
	KindRow
	// KindBar is a full-width progress meter: Frac (0..1) of the width is filled and Label is
	// overlaid on it, fitted like a FitPath label. Fill and track are cell backgrounds (the
	// theme's dialog.progress entries), so the meter has no glyphs of its own. It is static, never
	// focusable or a hit target, and its ID is optional. Not allowed inside a row.
	KindBar
)

// Fit says how a label that is wider than its cell is shortened.
type Fit int

const (
	FitRight  Fit = iota // clip the end with an ellipsis
	FitMiddle            // keep both ends, ellipsis in the middle
	FitPath              // shorten leading directories first, keep the basename (primitive.FitPathForWidth)
	// FitNone is for list rows the caller already fitted to the row width (column grids): the text
	// is drawn as is, clipped, and ListRow.Match ranges are rune offsets into that displayed text.
	FitNone
)

// TextStyle is the style variant of a KindLabel.
type TextStyle int

const (
	TextNormal       TextStyle = iota // DialogText on the surface
	TextError                         // DialogText with the input error foreground
	TextMessageError                  // the theme's MessageErrorText style on the dialog surface (message dialog body)
	TextWarn                          // the theme's MessageWarnText style on the dialog surface
	TextSection                       // the section header style of list Header rows (dialog.help.section)
)

// Item is a radio or checkbox row, a static label row (KindLabel), a separator or a text input.
type Item struct {
	ID       ID
	Kind     Kind
	Label    string
	Mnemonic rune // 0 = none
	// MnemonicOutsideInputs (radio and checkbox) keeps Mnemonic dead and undrawn while focus is
	// in a text input, so its Alt+letter stays the input's (word motion and such).
	MnemonicOutsideInputs bool
	On                    bool // radio selected / checkbox checked
	// Note (radio and checkbox row cells) is dimmed text drawn one cell after the label in
	// dialog.option.note, cut to the cell's box: shown with the option but not part of it (no
	// focus highlight, no mnemonic, not a click target).
	Note string

	// Label rows only.
	Indent int       // extra cells before the text
	Fit    Fit       // how an overlong Label (or list row text) is shortened
	Prefix string    // fixed text drawn before Label; only Label is shortened (FitPath)
	Style  TextStyle // text style variant
	Center bool      // center the text in the available width

	// Bar rows only (KindBar): the filled fraction, clamped to [0, 1]. A started bar (Frac > 0)
	// always shows at least one filled cell.
	Frac float64

	// Input rows only; they mirror draw.ScrollingInputState.
	Value            string
	Cursor, Scroll   int
	CompletionSuffix string // ghost completion drawn at the caret
	LeadingIcon      string
	Invalid          bool // error styling
	Placeholder      bool // Value is a suggested default: drawn in the placeholder style
	// Simple draws draw.DrawSimpleDialogInput (no scrolling, no ghost text, no icon) instead of the
	// scrolling input.
	Simple bool
	// Drives names a KindList that this input filters. While the input is focused and that list
	// has rows, Up/Down/PgUp/PgDn/Ctrl+Home/Ctrl+End move the list's cursor (ListMove events)
	// and focus stays in the input. The list is drawn with its cursor row highlighted while this
	// input (or the list itself) holds focus.
	Drives ID

	// List rows only (KindList). Cursor is the cursor row index (shared with the input's caret
	// field) and Offset the first visible row; both stay in the caller's state.
	Rows   []ListRow
	Offset int
	// RowCount > 0 makes the list windowed for long lists: it has RowCount rows, of which Rows
	// holds only rows [RowsFrom, RowsFrom+len(Rows)), at least the ones ListWindow names. Rows
	// outside that range are never drawn, so the caller builds only the visible ones.
	RowCount, RowsFrom int
	// Height is the number of visible rows of a list, or the rows a KindSpacer reserves. It is
	// the most the item wants: Place (and FitSpec) shorten lists, then spacers, until the dialog fits
	// its MaxHeight and the screen.
	Height int
	// MinHeight is the fewest rows a list keeps when shortened; a dialog that only fits with the
	// list below it does not fit at all (Place and FitSpec report !ok). 0 means one row.
	MinHeight int
	// Wrap makes Up/Down/PgUp/PgDn wrap around the ends instead of stopping at them.
	Wrap bool
	// CenterScroll keeps the cursor row centered in the viewport (geom.ScrollOffset, Offset is
	// ignored). Otherwise the viewport scrolls only as far as needed (Offset is sticky).
	CenterScroll bool
	// PageStep is how many rows PgUp/PgDn move; 0 means Height-1 (at least 1), or a full Height on
	// a ScrollOnly list.
	PageStep int
	// Driven marks a list whose focus lives in the input that Drives it: the list is never a focus
	// stop or Tab segment itself, its cursor row is lit while that input is focused, and a click on
	// one of its rows focuses that input.
	Driven bool
	// Markers draws a radio glyph before each row (lit when ListRow.Marked) and styles every row
	// as an option row; otherwise rows are plain dialog text and only the focused cursor row is
	// highlighted.
	Markers bool
	// CellColumns > 0 makes a Markers list a checkbox grid: each row holds up to CellColumns
	// ListRow.Cells in equal-width columns and Col names the cursor's cell on the Cursor row.
	// Rows stay the unit of Offset, Height and the scrollbar. Left/Right move between the cells of
	// a row, Up/Down keep the column (clamped on a short last row), and Enter, Space or a click on
	// a cell activate it; Up on the first row and Down on the last leave the list like any other
	// focus move. Col stays in the caller's state like Cursor.
	CellColumns int
	Col         int
	// ScrollOnly makes a list a scrolling view without a cursor (the delete list, a preview,
	// command output): never focused, Offset is its only state and clicks on it are misses. It
	// scrolls with PgUp/PgDn from any widget that does not use them, with Up/Down when focus has
	// nowhere to move (a lone button strip), with Home/End when a button or option is focused, and
	// with the mouse wheel; each reports an EventListMove carrying only the new Offset. A spec has
	// at most one ScrollOnly list.
	ScrollOnly bool
	// Scrollbar draws draw.DrawDialogListScrollbar on the dialog's right border when the rows
	// overflow Height.
	Scrollbar bool
	// IconOptionFG paints ListRow.Icon in the foreground of the option row style (active under
	// the cursor, inactive elsewhere) on the row's background instead of in the row's own style,
	// so an invalid row keeps a neutral icon.
	IconOptionFG bool
	// MarksAfterText places a row's trailing Marks right after its (fitted) text instead of at the
	// row's right edge.
	MarksAfterText bool
	// MarksWidth reserves this many cells at the row's right edge for Marks on every row, so a
	// column of marks stays aligned however the rows are filtered (0 = each row reserves what its
	// own Marks need). Ignored with MarksAfterText.
	MarksWidth int

	// Disabled (radio and checkbox) draws the item in the disabled style and takes it out of
	// focus, mnemonics and hits.
	Disabled bool
	// Inert (radio and checkbox) draws the item in the disabled style but keeps it focusable, a
	// mnemonic target and a hit target: the caller ignores its activation (the transfer dialog's
	// Dereference symlinks on a remote path). On a list it draws every row's text in the disabled
	// style without a cursor row, while the keys that move it are elsewhere (find's results while
	// focus is in its Advanced section).
	Inert bool
	// Tooltip (any focusable widget) is an explanation shown in a box while the widget holds
	// focus, on the row below it (above it when the dialog has no room there), aligned with its left
	// edge, unless the theme's HideTooltips ([ui] tooltips = false) turns them off. The box
	// is drawn last, over the dialog's content and inside its frame; it never takes focus or hits.
	Tooltip string
	// Seg names the Tab segment of an item inside its group (default 0). Items of one group that
	// share a Seg are one Tab segment, whatever their layout order, so a grid whose rows hold a
	// radio and its checkboxes can still Tab between the radios and the checkboxes. A segment
	// starts at its first item in focus order; inputs and lists remain segments of their own.
	Seg int

	// Row only (KindRow). Cells are laid out left to right from the column's left edge, each in a
	// box whose width follows its own rule (Width, Grow or its content), followed by the cell's Gap. Cells may be radios, checkboxes, labels, inputs and spacers (no
	// rows, lists or separators). The row ends one cell before the right border, like labels and
	// inputs; a cell that does not fit is clipped, and one that would start past the end is not
	// drawn (its Rect is empty). Left/Right move between the focusable cells of a row (never out of
	// a focused input); Up/Down go to the drawn cell nearest the widget they leave (see HandleKey).
	Cells []Item
	// TabToSelected makes Tab and Shift+Tab, when they land on this row (its first focusable cell
	// starts a Tab segment), focus the row's selected cell (the first with On) instead: the mode
	// radios of the mass rename dialog. Up/Down/Left/Right are unaffected.
	TabToSelected bool

	// Cell box (items inside Cells). The box starts where the previous one (plus its Gap) ends; radios
	// and checkboxes start in the box's first cell, labels and inputs one cell in (the dialog's
	// text column). Width is the box width in cells; 0 means the cell's content: the marker and
	// label of a radio or checkbox, the indent and text of a label. Grow cells split what the fixed
	// and content boxes leave, equally (an input without Width grows too). Width and Grow on an
	// item outside a row are ignored.
	Width int
	Grow  bool
	// Gap is the number of blank cells after the box. A row too wide for the dialog narrows its gaps
	// (down to one cell) before it clips a box.
	Gap int
	// Right right-aligns a label's text in its box.
	Right bool
}

// ListRow is one row of a KindList.
type ListRow struct {
	Text  string
	Match []search.Range // fuzzy-match highlight ranges (rune offsets into Text)
	// Marked lights the radio glyph when the list has Markers; without Markers it draws the row in
	// the selected option style (find's marked results).
	Marked bool
	// Icon is drawn before Text followed by one space (empty = none); Match ranges stay keyed to Text.
	Icon string
	// Missing styles the row as an invalid path (unless it is under the cursor) and adds the
	// missing mark to Marks.
	Missing bool
	// Marks are the pinned / job / missing icons drawn after the text (see Item.MarksAfterText,
	// Item.MarksWidth). Marks.Cursor is set by the engine.
	Marks RowMarks
	// Spans are pre-styled rune ranges of Text (ANSI colors, a key column, a diff), drawn under the
	// Match highlights. They keep their offsets only while Text is not shortened in the middle, so
	// they are used with FitNone or FitRight; on the cursor row the cursor style replaces them.
	Spans []primitive.Span
	// Header draws the row as a section header (dialog.help.section): the cursor never lands on it
	// (motion skips it, a click on it is a miss) and revealing the row under it reveals it too.
	Header bool
	// Cells are the checkboxes of a row of an Item.CellColumns list; Text is unused there.
	Cells []ListCell
}

// CheckState is the state of a tri-state checkbox.
type CheckState int

const (
	CheckOff CheckState = iota
	CheckOn
	CheckMixed // set on some of the things the checkbox stands for
)

// ListCell is one checkbox of a row of an Item.CellColumns list.
type ListCell struct {
	Text  string
	Match []search.Range // fuzzy-match highlight ranges (rune offsets into Text)
	Check CheckState
}

// Focusable reports whether keyboard focus and mouse clicks can land on the item.
func (it Item) Focusable() bool {
	switch it.Kind {
	case KindLabel, KindSeparator, KindSpacer, KindBar:
		return false
	case KindRadio, KindCheckbox:
		return !it.Disabled
	case KindRow:
		for _, c := range it.Cells {
			if c.Focusable() {
				return true
			}
		}
		return false
	case KindList:
		return it.rowCount() > 0 && !it.Driven && !it.ScrollOnly // an empty list has nothing to select
	}
	return true
}

// span is how many dialog rows the item occupies.
func (it Item) span() int {
	if (it.Kind == KindList || it.Kind == KindSpacer) && it.Height > 1 {
		return it.Height
	}
	return 1
}

// Group is one Tab segment: columns side by side (a single column is the common case).
//
// ColWidths, when set, are the widths in cells of every column but the last (which takes the rest
// up to the right border); without it the columns share the width equally.
type Group struct {
	Columns   [][]Item
	ColWidths []int
}

// Button is a push button in the strip below the groups.
type Button struct {
	ID          ID
	Label       string
	Mnemonic    rune
	Destructive bool
	// NewRow starts a new centered strip row with this button (ignored on the first button). The
	// strip stays one Tab stop; Left/Right walk the buttons in reading order across rows and
	// Up/Down move to the button drawn nearest in the adjacent row.
	NewRow bool
}

// IndexedID names widget i of a numbered family: prefix followed by i.
func IndexedID(prefix string, i int) ID { return ID(prefix + strconv.Itoa(i)) }

// IDIndex is the inverse of IndexedID: the i that IndexedID(prefix, i) turns into id.
func IDIndex(id ID, prefix string) (int, bool) {
	rest, ok := strings.CutPrefix(string(id), prefix)
	if !ok {
		return 0, false
	}
	i, err := strconv.Atoi(rest)
	return i, err == nil && IndexedID(prefix, i) == id
}

// OKButton and CancelButton are the standard OK / Cancel pair; OKCancelButtons is the strip of both.
var (
	OKButton     = Button{ID: OK, Label: "OK", Mnemonic: 'O'}
	CancelButton = Button{ID: Cancel, Label: "Cancel", Mnemonic: 'C'}
)

// OKCancelButtons returns a fresh OK / Cancel strip.
func OKCancelButtons() []Button { return []Button{OKButton, CancelButton} }

// Spec describes a whole dialog.
//
// Width is the preferred width; Place widens it to fit the button strip between the borders.
type Spec struct {
	Title string
	// TitleQuery, when set, is type-to-jump text drawn as the "> query" fuzzy indicator at the left
	// of the top border, with a caret after it and clipped to stay clear of Title, in fuzzy.input,
	// or in fuzzy.input.nomatch with TitleQueryNoMatch.
	TitleQuery                 string
	TitleQueryNoMatch          bool
	Width, MinWidth, MinHeight int
	// MaxHeight is the tallest the dialog wants to be (0 = the screen); its lists shrink to fit
	// it like they do to fit the screen. It is a preference: it gives way to rows that cannot
	// shrink (fixed content, and lists at their MinHeight).
	MaxHeight int
	// MustFit makes the dialog not draw at all (Place and FitSpec report !ok) where any of its
	// content would be cut off, instead of a MinHeight that restates the content's height.
	MustFit bool
	Groups  []Group
	Buttons []Button // drawn after a horizontal separator, centered; also its own Tab segment
	// AltOnly makes mnemonics need Alt even outside text inputs. Set on dialogs that can appear
	// without a keypress or confirm a deletion, where a stray letter must not answer them.
	AltOnly bool
	// ButtonsLabel, when set, is drawn centered in the separator above the buttons, padded with one
	// space on each side, in the selection-size status style (find's marked-selection size).
	ButtonsLabel string
	// Unclamped sizes the dialog like draw.CenteredDialogRect instead of refusing to draw on a small
	// screen: width is min(Width, screen-4), widened to min(MinWidth, screen-2) when that is below
	// MinWidth, and the height only shrinks to the screen. MinHeight still raises the height.
	Unclamped bool
	// Margin keeps a row free above and below an Unclamped dialog: its height shrinks to the
	// screen less two rows, and a dialog whose lists cannot keep their MinHeight in that does not
	// fit (Place and FitSpec report !ok).
	Margin bool
	// PanelChrome draws the dialog in the active file-list panel's colors
	// (theme.DialogOnPanelChrome) instead of the dialog's, for content themed for that panel.
	PanelChrome bool
	// ScrollbarStyle is the scrollbar variant for lists with Item.Scrollbar (empty = thumb).
	ScrollbarStyle uiscrollbar.Style
	// MarkerWidth is the width in cells of a radio or checkbox marker (" ( ) ", " <icon> ") for
	// the content width of row cells. Zero means the ASCII marker (5 cells); a caller that knows
	// its theme passes MarkerWidth(styles) so rows follow the theme's narrower icons.
	MarkerWidth int
}

// Rect is a screen region in cells.
type Rect = draw.Rect

// PlacedItem is a widget's screen position. Label is the text actually drawn (a label in a later
// column may be truncated to fit). Kind is KindLabel for static text rows and KindSeparator for
// rules, which HitTest skips; a label's Rect spans the whole text cell range it paints, spaces
// included, and a separator's the full dialog width. A KindInput's Rect is its full row within its column.
//
// A KindList's Rect spans its visible rows and text width (the scrollbar column is outside it);
// Offset is the first visible row and Rows the number of rows in the data, so rows past the end
// are not hits. A KindSpacer's Rect is the whole column cell it reserves.
type PlacedItem struct {
	ID    ID
	Kind  Kind
	Rect  Rect
	Label string
	// Note is a row cell radio / checkbox's Item.Note cut to its box, drawn one cell after Rect
	// (outside it: not a hit target).
	Note         string
	Offset, Rows int
	// Disabled items are drawn but are not hit targets.
	Disabled bool
}

// Placement is the result of the single layout pass. Items are the group items (labels included) in
// spec order, then the buttons. SepY and ButtonY
// are the screen rows of the button separator and the button strip (0 when there are no buttons).
type Placement struct {
	Rect          Rect
	Items         []PlacedItem
	SepY, ButtonY int
	// ContentBottom is the first screen row content is not drawn on: the button separator, or
	// the bottom border when there are no buttons.
	ContentBottom int
	// Tooltip is the box Draw painted for the focused widget's Item.Tooltip (empty when none).
	Tooltip Rect
}

// Event reports an activation. A zero ID means the key was handled but only moved focus.
//
// List events carry the list's ID. EventActivate (the zero Kind) reports the activated row in
// Index. EventListMove reports the list's new Cursor in Index and the new first visible row in
// Offset; the caller stores both in its state. EventCaret (Click on an input) reports the rune
// index the input's text cursor goes to in Index. Col is the cell on that row in an
// Item.CellColumns list.
//
// Enter is set on activations made with the Enter key (or a double click, which stands for it),
// for dialogs where Enter on a checkbox confirms while Space or a click toggles it.
type Event struct {
	ID     ID
	Kind   EventKind
	Index  int
	Col    int
	Offset int
	Enter  bool
}

// EventKind says what an Event with a list ID reports.
type EventKind int

const (
	EventActivate EventKind = iota // a widget (or list row) was activated
	EventListMove                  // a list's cursor / scroll offset moved
	EventCaret                     // an input's text cursor moved (Click)
)

// EachListRow calls f for every drawn row of list id: its row index and screen row, from the
// first visible row down to the last row or the content bottom. Overlays painted after Draw (row
// devicons in the cells a row's Icon reserves) walk the rows with it; rows whose first cell lies
// under the tooltip box are skipped, so those overlays never paint over it.
func (p Placement) EachListRow(id ID, f func(row, y int)) {
	pi, ok := p.Item(id)
	if !ok || pi.Kind != KindList {
		return
	}
	for i := 0; i < pi.Rect.Height && pi.Offset+i < pi.Rows && pi.Rect.Y+i < p.ContentBottom; i++ {
		if !p.Tooltip.Contains(pi.Rect.X, pi.Rect.Y+i) {
			f(pi.Offset+i, pi.Rect.Y+i)
		}
	}
}

// Item returns the group item named id (a cell of a row included). On a fitted spec (FitSpec) a list's
// Height is the number of rows it shows.
func (s Spec) Item(id ID) (Item, bool) {
	for _, it := range leaves(s) {
		if it.ID == id && id != "" {
			return it, true
		}
	}
	return Item{}, false
}

// Item returns the placed widget named id (an input's Rect is where a caller anchors overlays such
// as a completion dropdown or a validation hint).
func (p Placement) Item(id ID) (PlacedItem, bool) {
	for _, it := range p.Items {
		if it.ID == id && id != "" {
			return it, true
		}
	}
	return PlacedItem{}, false
}
