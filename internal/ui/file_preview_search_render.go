package ui

import (
	"github.com/gdamore/tcell/v3"
	"github.com/mattn/go-runewidth"
	"github.com/paranoidi/paras-commander/internal/primitive"
	"github.com/paranoidi/paras-commander/internal/theme"
	"github.com/paranoidi/paras-commander/internal/ui/dialog"

	"github.com/paranoidi/paras-commander/internal/tcellshim"
)

const filePreviewSearchLabel = "search: "

// drawFilePreviewSearchBar paints the incremental search query row directly above the footer.
// noMatch styles the whole row with styles.FuzzyInputNomatch, matching the file-list fuzzy
// filter's no-results styling, when the query has no matches in the previewed text.
func drawFilePreviewSearchBar(screen tcell.Screen, rect Rect, field dialog.FileDialogField, noMatch bool, styles *theme.Theme) {
	if rect.Height < 1 || rect.Width < 1 {
		return
	}
	rowStyle, _ := styles.DialogInputPair(true)
	if noMatch {
		rowStyle = styles.FuzzyInputNomatch
	}
	for col := rect.X; col < rect.X+rect.Width; col++ {
		screen.SetContent(col, rect.Y, ' ', nil, rowStyle)
	}
	// Icons on: the find dialog's leading search icon plus a gap cell; off: the "search: " text.
	label, labelStyle := filePreviewSearchLabel, rowStyle
	labelW := runewidth.StringWidth(label)
	if styles.UseNerdfontIcons {
		label = styles.IconSearchIcon()
		labelW = dialog.LeadingIconCols(label)
		if !noMatch {
			labelStyle = styles.PreviewSearchIconStyle(rowStyle)
		}
	} else if !noMatch {
		_, rowBG, _ := tcellshim.StyleParts(rowStyle)
		labelStyle = styles.DialogText.Background(rowBG)
	}
	labelW = min(labelW, rect.Width)
	primitive.TextOverlay(screen, rect.X, rect.Y, labelW, label, labelStyle)
	inputX := rect.X + labelW
	inputW := rect.Width - labelW
	if inputW <= 0 {
		return
	}
	if !noMatch {
		dialog.DrawInputField(screen, inputX, rect.Y, inputW, field, true, styles)
		return
	}
	display := field.Value
	cursorCol := field.Cursor
	if cursorCol >= len([]rune(display)) {
		display += " "
	}
	primitive.StyledText(screen, inputX, rect.Y, inputW, display, rowStyle, []primitive.Span{
		{Start: cursorCol, End: cursorCol + 1, Style: rowStyle.Reverse(true)},
	})
}
