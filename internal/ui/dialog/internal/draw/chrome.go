package draw

import (
	"strings"

	"github.com/gdamore/tcell/v3"
	"github.com/mattn/go-runewidth"
	"github.com/paranoidi/paras-commander/internal/primitive"
	"github.com/paranoidi/paras-commander/internal/theme"
	"github.com/paranoidi/paras-commander/internal/ui/lineedit"

	"github.com/paranoidi/paras-commander/internal/tcellshim"
)

// DrawCenteredDialogTitle overwrites the top border row between corners with '─'
// fillers and the title centered, per docs/agents/dialogs.md.
func DrawCenteredDialogTitle(screen tcell.Screen, rect Rect, title string, titleStyle tcell.Style, edgeStyle tcell.Style) {
	innerWidth := rect.Width - 2
	if innerWidth < 1 {
		return
	}
	innerLeft := rect.X + 1
	topY := rect.Y

	padded := paddedTitle(title, innerWidth)
	titleW := runewidth.StringWidth(padded)
	primitive.Fill(screen, primitive.Rect{X: innerLeft, Y: topY, Width: innerWidth, Height: 1}, '─', edgeStyle)
	primitive.TextOverlay(screen, innerLeft+(innerWidth-titleW)/2, topY, titleW, padded, titleStyle)
}

// paddedTitle is title as the top border shows it: one space on each side, cut to width cells.
func paddedTitle(title string, width int) string {
	tr := strings.TrimSpace(title)
	if tr == "" {
		return ""
	}
	return runewidth.Truncate(" "+tr+" ", max(width, 0), "")
}

// CenteredTitleX is the column DrawCenteredDialogTitle starts title at, including its leading
// space; without a title it is the right corner, where the free part of the border ends.
func CenteredTitleX(rect Rect, title string) int {
	innerWidth := rect.Width - 2
	padded := paddedTitle(title, innerWidth)
	if padded == "" {
		return rect.X + rect.Width - 1
	}
	return rect.X + 1 + (innerWidth-runewidth.StringWidth(padded))/2
}

// DrawDialogHSeparator draws ├ ─ ─ ┤ between left and right border at y.
func DrawDialogHSeparator(screen tcell.Screen, rect Rect, y int, borderStyle tcell.Style) {
	screen.SetContent(rect.X, y, '├', nil, borderStyle)
	for x := rect.X + 1; x < rect.X+rect.Width-1; x++ {
		screen.SetContent(x, y, '─', nil, borderStyle)
	}
	screen.SetContent(rect.X+rect.Width-1, y, '┤', nil, borderStyle)
}

// DrawDialogHSeparatorWithCenteredLabel draws ├ ─ label ─ ┤ with the label centered on the interior row.
func DrawDialogHSeparatorWithCenteredLabel(screen tcell.Screen, rect Rect, y int, borderStyle, labelStyle tcell.Style, paddedLabel string) {
	screen.SetContent(rect.X, y, '├', nil, borderStyle)
	firstIn := rect.X + 1
	lastIn := rect.X + rect.Width - 2
	if lastIn < firstIn {
		screen.SetContent(rect.X+rect.Width-1, y, '┤', nil, borderStyle)
		return
	}
	labelW := runewidth.StringWidth(paddedLabel)
	interiorW := lastIn - firstIn + 1
	if labelW <= 0 || labelW > interiorW {
		for x := firstIn; x <= lastIn; x++ {
			screen.SetContent(x, y, '─', nil, borderStyle)
		}
		screen.SetContent(rect.X+rect.Width-1, y, '┤', nil, borderStyle)
		return
	}
	leftPad := (interiorW - labelW) / 2
	labelStart := firstIn + leftPad
	for x := firstIn; x < labelStart; x++ {
		screen.SetContent(x, y, '─', nil, borderStyle)
	}
	primitive.TextOverlay(screen, labelStart, y, labelW, paddedLabel, labelStyle)
	for x := labelStart + labelW; x <= lastIn; x++ {
		screen.SetContent(x, y, '─', nil, borderStyle)
	}
	screen.SetContent(rect.X+rect.Width-1, y, '┤', nil, borderStyle)
}

// DrawSimpleDialogInput paints a full-width input row with dialog input styles (no DialogSurface override)
// and shows focus with a reversed cell at the given cursor rune position.
func DrawSimpleDialogInput(screen tcell.Screen, x, y, width int, value string, cursor int, focused, invalid bool, styles *theme.Theme) {
	if width <= 0 {
		return
	}
	style := styles.DialogInputBaseStyle(focused, invalid)
	display := primitive.TruncateRight(value, width)
	runes := []rune(display)

	// The caret sits on a rune or on the blank after the text; a full row has no such blank.
	last := len(runes)
	if runewidth.StringWidth(display) >= width {
		last--
	}
	cursorPos := min(max(cursor, 0), last)

	for i, col := 0, 0; col < width; i++ {
		ch := ' '
		if i < len(runes) {
			ch = runes[i]
		}
		w := max(1, runewidth.RuneWidth(ch))
		if col+w > width {
			break
		}
		st := style
		if focused && i == cursorPos {
			st = style.Reverse(true)
		}
		screen.SetContent(x+col, y, ch, nil, st)
		col += w
	}
}

// Scroll overflow markers for horizontally scrolling dialog inputs.
const (
	ScrollOverflowLeft  = '◀'
	ScrollOverflowRight = '▶'
)

// ScrollingInputLayout reserves screen columns for ◀/▶ overflow markers.
type ScrollingInputLayout struct {
	TextCols int // rune columns painted between markers
	LeftPad  int // screen columns before text (0 or 1)
	RightPad int // screen columns after text (0 or 1)
}

// ScrollContentLen is the horizontal extent for overflow markers and scroll limits.
// When the caret is after the last rune (cursor == valueLen), one extra column is
// counted so trailing text is not hidden behind the empty caret cell.
func ScrollContentLen(valueLen, cursor int) int {
	if cursor > valueLen {
		cursor = valueLen
	}
	if valueLen > 0 && cursor == valueLen {
		return valueLen + 1
	}
	return valueLen
}

// ScrollingInputLayoutFor computes text column reservation for contentLen runes at scroll.
func ScrollingInputLayoutFor(scroll, width, contentLen int) ScrollingInputLayout {
	if width < 1 {
		width = 1
	}
	leftPad := 0
	if scroll > 0 {
		leftPad = 1
	}
	tentative := width - leftPad
	rightPad := 0
	if scroll+tentative < contentLen {
		rightPad = 1
	}
	textCols := width - leftPad - rightPad
	if textCols < 1 {
		textCols = 1
	}
	return ScrollingInputLayout{TextCols: textCols, LeftPad: leftPad, RightPad: rightPad}
}

// scrollToShow is the smallest scroll, at least from, at which index i of content contentLen long is
// in the text area. The overflow markers make the text area depend on the scroll, so it is measured
// at each candidate (measuring it at the old scroll overshoots by the marker it then drops).
func scrollToShow(i, from, width, contentLen int) int {
	s := max(from, i-width+1, 0) // no scroll shows i with fewer than i-width+1 runes hidden
	for i >= s+ScrollingInputLayoutFor(s, width, contentLen).TextCols {
		s++
	}
	return s
}

func ensureScrollInputVisible(valueLen, cursor, scroll, width, contentLen int) (int, int) {
	if width < 1 {
		width = 1
	}
	if cursor < 0 {
		cursor = 0
	}
	if cursor > valueLen {
		cursor = valueLen
	}
	if scroll < 0 {
		scroll = 0
	}
	// Past the scroll that shows the content's last cell only blank cells would scroll in.
	scroll = min(scroll, scrollToShow(contentLen-1, 0, width, contentLen))
	if cursor < scroll {
		scroll = cursor
	}
	return cursor, scrollToShow(cursor, scroll, width, contentLen)
}

// EnsureScrollInputVisible adjusts scroll so the caret stays in the text area between
// overflow markers. cursor and length are rune counts.
func EnsureScrollInputVisible(length, cursor, scroll, width int) (int, int) {
	return ensureScrollInputVisible(length, cursor, scroll, width, ScrollContentLen(length, cursor))
}

// AdjustScrollForCompletion updates scroll so the caret stays visible. When suffixLen > 0
// and the ghost suffix does not fit, scroll increases by suffixLen (viewport shifts left).
// When suffixLen is 0, scroll is not decreased so ignoring a suggestion does not snap back.
func AdjustScrollForCompletion(valueLen, cursor, scroll, width, suffixLen int) (int, int) {
	if width < 1 {
		width = 1
	}
	if cursor < 0 {
		cursor = 0
	}
	if cursor > valueLen {
		cursor = valueLen
	}
	if scroll < 0 {
		scroll = 0
	}
	if suffixLen > 0 {
		if valueLen <= width {
			return cursor, 0
		}
		combinedLen := valueLen + suffixLen
		cursor, scroll = ensureScrollInputVisible(valueLen, cursor, scroll, width, combinedLen)
		lay := ScrollingInputLayoutFor(scroll, width, combinedLen)
		suffixEnd := cursor + suffixLen
		if suffixEnd > scroll+lay.TextCols {
			scroll += suffixLen
			maxScroll := combinedLen - lay.TextCols
			if maxScroll < 0 {
				maxScroll = 0
			}
			if scroll > maxScroll {
				scroll = maxScroll
			}
		}
		return cursor, scroll
	}
	if cursor < scroll {
		scroll = cursor
	}
	return cursor, scrollToShow(cursor, scroll, width, ScrollContentLen(valueLen, cursor))
}

// EnsurePathInputScroll keeps the caret visible in a path-shaped input row.
// When the committed value fits in width, scroll is always 0 (ghost text may clip on the right).
func EnsurePathInputScroll(valueLen, cursor, scroll, width, suffixLen int) (int, int) {
	if width < 1 {
		width = 1
	}
	if cursor < 0 {
		cursor = 0
	}
	if cursor > valueLen {
		cursor = valueLen
	}
	if ScrollContentLen(valueLen, cursor) <= width {
		return cursor, 0
	}
	return AdjustScrollForCompletion(valueLen, cursor, scroll, width, suffixLen)
}

// ShouldPreemptiveScrollRevealOnErase reports whether the next backspace/delete removes the
// rightmost visible rune in the viewport (value plus ghost completion at the caret).
func ShouldPreemptiveScrollRevealOnErase(valueLen, cursor, scroll, width, suffixLen int, isBackspace bool) bool {
	if width < 1 || scroll < 0 {
		return false
	}
	var deleteIdx int
	if isBackspace {
		if cursor <= 0 {
			return false
		}
		deleteIdx = cursor - 1
		if deleteIdx < scroll {
			return true
		}
	} else {
		if cursor >= valueLen {
			return false
		}
		deleteIdx = cursor
		if deleteIdx < scroll {
			return true
		}
	}
	combinedLen := valueLen + suffixLen
	if combinedLen == 0 || valueLen == 0 {
		return false
	}
	windowEnd := scroll + width - 1
	if windowEnd >= combinedLen {
		windowEnd = combinedLen - 1
	}
	lastValueVisible := windowEnd
	if lastValueVisible >= valueLen {
		lastValueVisible = valueLen - 1
	}
	if lastValueVisible < scroll {
		return false
	}
	return deleteIdx == lastValueVisible
}

// AdjustScrollRevealOnErase moves the viewport right (decreases scroll) after deletions in a
// scrolled field. When value plus completion suffix fits in width, scroll becomes 0.
// Otherwise scroll steps right by one readline word boundary at the first visible index.
func AdjustScrollRevealOnErase(value string, cursor, scroll, width, suffixLen int) (int, int) {
	if width < 1 {
		width = 1
	}
	valueRunes := []rune(value)
	valueLen := len(valueRunes)
	if cursor < 0 {
		cursor = 0
	}
	if cursor > valueLen {
		cursor = valueLen
	}
	if scroll <= 0 {
		return cursor, 0
	}
	if ScrollContentLen(valueLen, cursor) <= width {
		return cursor, 0
	}
	newScroll := lineedit.BackwardWordIndex(valueRunes, scroll)
	if newScroll >= scroll {
		newScroll = scroll - 1
	}
	if newScroll < 0 {
		newScroll = 0
	}
	lay := ScrollingInputLayoutFor(newScroll, width, ScrollContentLen(valueLen, cursor))
	maxScroll := ScrollContentLen(valueLen, cursor) - lay.TextCols
	if maxScroll < 0 {
		maxScroll = 0
	}
	if newScroll > maxScroll {
		newScroll = maxScroll
	}
	return cursor, newScroll
}

// PaintScrollingInputContent paints a horizontally scrolling input slice with optional
// ghost completion at the caret (value[:cursor]+suffix+value[cursor:]).
// Ghost text always uses dialog input placeholder styling, not error styles.
// textFocused controls caret reverse-video highlighting. The caret always reverses the input's own
// style (error style when invalid), never the placeholder: a reversed placeholder is the dialog
// surface color.
// valueAsPlaceholder, when true and not invalid, paints the committed value runes in the
// placeholder/ghost style too (for pending-prefill/suggested-default rendering).
// leadingIcon, when non-empty, paints that icon plus one separator space at the start of the
// row (in the row's own base style) and narrows the scrolling text area to the remaining columns.
func PaintScrollingInputContent(
	screen tcell.Screen, x, y, width int,
	value, completionSuffix string,
	cursor, scroll int,
	textFocused, invalid, focused, valueAsPlaceholder bool,
	leadingIcon string,
	styles *theme.Theme,
) (int, int) {
	if width <= 0 {
		return cursor, scroll
	}
	committedStyle := styles.DialogInputBaseStyle(focused, invalid)
	caretStyle := committedStyle.Reverse(true)
	markerStyle := styles.DialogInputBaseStyle(focused, false)
	_, ghostStyle := styles.DialogInputPair(focused)

	if leadingIcon != "" {
		iconStyle := styles.DialogSearchIconStyle(committedStyle)
		iconCols := LeadingIconCols(leadingIcon)
		col := 0
		for _, r := range leadingIcon {
			w := runewidth.RuneWidth(r)
			if w < 1 {
				w = 1
			}
			if col+w > iconCols {
				break
			}
			screen.SetContent(x+col, y, r, nil, iconStyle)
			col += w
		}
		for col < iconCols {
			screen.SetContent(x+col, y, ' ', nil, iconStyle)
			col++
		}
		x += iconCols
		width -= iconCols
		if width <= 0 {
			return cursor, scroll
		}
	}

	if valueAsPlaceholder && !invalid {
		committedStyle = ghostStyle
	}
	valueRunes := []rune(value)
	suffixRunes := []rune(completionSuffix)
	valueLen := len(valueRunes)
	combinedLen := valueLen + len(suffixRunes)

	layoutLen := combinedLen
	if extra := ScrollContentLen(valueLen, cursor); extra > layoutLen {
		layoutLen = extra
	}
	if layoutLen <= width {
		scroll = 0
	} else {
		cursor, scroll = ensureScrollInputVisible(valueLen, cursor, scroll, width, layoutLen)
	}
	runeAt := func(idx int) (rune, bool) {
		switch {
		case idx >= combinedLen:
			return ' ', false
		case idx < cursor:
			return valueRunes[idx], false
		case idx < cursor+len(suffixRunes):
			return suffixRunes[idx-cursor], true
		default:
			return valueRunes[idx-len(suffixRunes)], false
		}
	}
	// scroll is a rune index; layout is in terminal cells so 2-cell (CJK) glyphs don't overlap.
	cellW := func(idx int) int {
		r, _ := runeAt(idx)
		return max(1, runewidth.RuneWidth(r))
	}
	cells := func(from, to int) int {
		n := 0
		for i := from; i < to; i++ {
			n += cellW(i)
		}
		return n
	}
	layoutFor := func(scroll int) ScrollingInputLayout {
		return ScrollingInputLayoutFor(scroll, width, scroll+cells(scroll, layoutLen))
	}
	lay := layoutFor(scroll)
	for scroll < cursor && cells(scroll, cursor+1) > lay.TextCols {
		scroll++
		lay = layoutFor(scroll)
	}

	for idx, col := scroll, 0; col < lay.TextCols; idx++ {
		ch, ghost := runeAt(idx)
		w := cellW(idx)
		if col+w > lay.TextCols {
			// Wide glyph doesn't fit the last column: pad instead of half-painting it.
			for ; col < lay.TextCols; col++ {
				screen.SetContent(x+lay.LeftPad+col, y, ' ', nil, committedStyle)
			}
			break
		}
		st := committedStyle
		if ghost {
			st = ghostStyle
		}
		if textFocused && idx == cursor {
			st = caretStyle
		}
		screen.SetContent(x+lay.LeftPad+col, y, ch, nil, st)
		col += w
	}

	if lay.LeftPad > 0 {
		screen.SetContent(x, y, ScrollOverflowLeft, nil, markerStyle)
	}
	if lay.RightPad > 0 {
		screen.SetContent(x+width-1, y, ScrollOverflowRight, nil, markerStyle)
	}
	return cursor, scroll
}

// TooltipMaxWidth is the widest a tooltip box gets, in cells: room for a sentence per line.
const TooltipMaxWidth = 80

// TooltipLines wraps text for a tooltip box at most maxWidth cells wide (a newline in text always
// starts a new line, so a tooltip reads one sentence per line): it returns the lines and
// the box width (one cell of padding at each end, the info icon before the text column). It
// returns nil when even one character does not fit.
func TooltipLines(text string, maxWidth int, styles *theme.Theme) (lines []string, width int) {
	iconW := runewidth.StringWidth(styles.IconDialogInfo())
	textW := min(maxWidth, TooltipMaxWidth) - 3 - iconW // " " icon " " text " "
	if textW < 1 {
		return nil, 0
	}
	lines = primitive.WrapText(text, textW)
	widest := 0
	for _, l := range lines {
		widest = max(widest, runewidth.StringWidth(l))
	}
	return lines, widest + 3 + iconW
}

// PaintTooltip paints a tooltip box of TooltipLines at (x, y), width cells wide: the lines in the
// tooltip.text style, one cell of padding around them and the info icon at the left of the first
// line in the tooltip.info style; later lines keep the text column under the icon free.
func PaintTooltip(screen tcell.Screen, x, y, width int, lines []string, styles *theme.Theme) {
	icon := styles.IconDialogInfo()
	lead := 2 + runewidth.StringWidth(icon) // " " icon " "
	for i, line := range lines {
		primitive.Text(screen, x, y+i, lead, "", styles.TooltipText)
		primitive.Text(screen, x+lead, y+i, width-lead, line, styles.TooltipText)
	}
	primitive.Text(screen, x+1, y, lead-1, icon, styles.TooltipInfoStyle())
}

// ScrollingInputState holds the content state for DrawScrollingDialogInput.
type ScrollingInputState struct {
	Value            string
	Cursor, Scroll   int
	CompletionSuffix string
	// LeadingIcon, when set, is painted (plus one separator space) at the start of the input
	// row instead of a separate label row above it. Zero value means no icon.
	LeadingIcon string
}

// DrawScrollingDialogInput paints a dialog input row with horizontal scrolling.
func DrawScrollingDialogInput(screen tcell.Screen, x, y, width int, input ScrollingInputState, focused, invalid bool, styles *theme.Theme) {
	if width <= 0 {
		return
	}
	PaintScrollingInputContent(screen, x, y, width, input.Value, input.CompletionSuffix, input.Cursor, input.Scroll, focused, invalid, focused, false, input.LeadingIcon, styles)
}

// DialogButtonSpec describes one rendered dialog button (label, Alt shortcut, focus).
type DialogButtonSpec struct {
	Label       string
	Shortcut    rune
	Focused     bool
	Destructive bool
	Disabled    bool
}

// ClampCenteredDialogRect clamps preferred width/height to the layout margins, then centers.
// Returns ok false when clamped width or height falls below the corresponding minimum.
// MaxDialogWidth is the widest a clamped dialog gets on a screen screenW wide.
func MaxDialogWidth(screenW int) int { return screenW - 4 }

func ClampCenteredDialogRect(layout Layout, prefW, prefH, minW, minH int) (Rect, bool) {
	w := prefW
	if w > MaxDialogWidth(layout.Width) {
		w = MaxDialogWidth(layout.Width)
	}
	if w < minW {
		return Rect{}, false
	}
	h := prefH
	if h > layout.Height-2 {
		h = layout.Height - 2
	}
	if h < minH {
		return Rect{}, false
	}
	return CenteredDialogRect(layout, w, h), true
}

// CenteredDialogRect returns a rectangle of the given size centered in the layout.
// Width and height are clamped to the layout; coordinates are clamped to non-negative.
func CenteredDialogRect(layout Layout, width, height int) Rect {
	if width > layout.Width {
		width = layout.Width
	}
	if height > layout.Height {
		height = layout.Height
	}
	if width < 1 {
		width = 1
	}
	if height < 1 {
		height = 1
	}
	x := (layout.Width - width) / 2
	y := (layout.Height - height) / 2
	if x < 0 {
		x = 0
	}
	if y < 0 {
		y = 0
	}
	return Rect{X: x, Y: y, Width: width, Height: height}
}

// DrawDialogFrame clears the rect with dialog background, draws a sharp-cornered border using
// DialogFrame on that background, and paints the title row per docs/agents/dialogs.md (title glyph foreground
// is DialogTitle's own when the theme sets one, else DialogFrame's; DialogTitle also supplies attributes like bold).
// Returns borderStyle (for horizontal rules inside the dialog).
func DrawDialogFrame(screen tcell.Screen, rect Rect, title string, styles *theme.Theme) tcell.Style {
	titleStyle := styles.DialogTitle
	if titleFg, _, _ := tcellshim.StyleParts(titleStyle); titleFg == tcell.ColorDefault {
		frameFg, _, _ := tcellshim.StyleParts(styles.DialogFrame)
		titleStyle = titleStyle.Foreground(frameFg)
	}
	return DrawDialogFrameStyled(screen, rect, title, styles.DialogSurface, styles.DialogFrame, titleStyle, primitive.SharpBorder)
}

// DrawDialogFrameStyled is DrawDialogFrame with explicit surface/frame/title styles and border
// glyphs, for dialogs with their own minimal theme (e.g. the bottom function menu) instead of
// the shared Theme.Dialog* fields. Unlike DrawDialogFrame, titleBase's own foreground is used
// as-is (only its background is merged with surface) — callers that want the frame-colored-title
// convention must resolve that themselves, as DrawDialogFrame does.
func DrawDialogFrameStyled(screen tcell.Screen, rect Rect, title string, surface, frame, titleBase tcell.Style, glyphs primitive.BorderGlyphs) tcell.Style {
	primitive.Fill(screen, primitive.Rect{X: rect.X, Y: rect.Y, Width: rect.Width, Height: rect.Height}, ' ', surface)
	_, dbg, _ := tcellshim.StyleParts(surface)
	borderStyle := frame.Background(dbg)
	primitive.Box(screen, primitive.Rect{X: rect.X, Y: rect.Y, Width: rect.Width, Height: rect.Height}, borderStyle, glyphs)

	titleStyle := titleBase.Background(dbg)
	DrawCenteredDialogTitle(screen, rect, title, titleStyle, borderStyle)
	return borderStyle
}

// OKCancelButtonSpecs returns the standard OK/Cancel button row specs.
func OKCancelButtonSpecs(okFocused, cancelFocused bool) []DialogButtonSpec {
	return []DialogButtonSpec{
		{Label: "OK", Shortcut: 'O', Focused: okFocused},
		{Label: "Cancel", Shortcut: 'C', Focused: cancelFocused},
	}
}

// DrawOKCancelButtonRow draws a centered OK/Cancel button row.
func DrawOKCancelButtonRow(screen tcell.Screen, rect Rect, y int, okFocused, cancelFocused bool, styles *theme.Theme) {
	DrawDialogButtonRowCentered(screen, rect, y, OKCancelButtonSpecs(okFocused, cancelFocused), styles)
}

// buttonGap is the number of blank cells between two buttons of a row.
const buttonGap = 2

// ButtonRowWidth is the width of a row of buttons labelled by labels, gaps included.
func ButtonRowWidth(labels []string) int {
	w := 0
	for i, l := range labels {
		w += dialogButtonWidth(l)
		if i > 0 {
			w += buttonGap
		}
	}
	return w
}

// ButtonRowXs returns the left x of each button (labelled by labels) in a row centered in rect, with
// the fixed gap between buttons. DrawDialogButtonRowCentered paints at these positions and
// dialog engines hit-test against them, so the strip geometry has one source.
func ButtonRowXs(rect Rect, labels []string) []int {
	x := rect.X + (rect.Width-ButtonRowWidth(labels))/2
	if x < rect.X+1 {
		x = rect.X + 1
	}
	xs := make([]int, len(labels))
	for i, l := range labels {
		xs[i] = x
		x += dialogButtonWidth(l) + buttonGap
	}
	return xs
}

// DrawDialogButtonRowCentered draws a row of buttons with fixed gap, centered in rect at row y.
func DrawDialogButtonRowCentered(screen tcell.Screen, rect Rect, y int, buttons []DialogButtonSpec, styles *theme.Theme) {
	labels := make([]string, len(buttons))
	for i, b := range buttons {
		labels[i] = b.Label
	}
	for i, x := range ButtonRowXs(rect, labels) {
		b := buttons[i]
		DrawDialogButton(screen, x, y, b.Label, b.Shortcut, b.Focused, b.Destructive, b.Disabled, styles)
	}
}

// LeadingIconCols is how many cells an input's leading icon takes before its text: the icon and
// one gap cell, or 0 without an icon.
func LeadingIconCols(icon string) int {
	if icon == "" {
		return 0
	}
	return runewidth.StringWidth(icon) + 1
}
