package ui

import (
	"fmt"
	"strings"

	"github.com/gdamore/tcell/v2"
	"github.com/paranoidi/paras-commander/internal/primitive"
	"github.com/paranoidi/paras-commander/internal/theme"

	"github.com/paranoidi/paras-commander/internal/tcellshim"
)

const messagesListColTime = 9 // "15:04:05 "

func drawMessagesView(
	screen tcell.Screen,
	layout Layout,
	state MessagesViewState,
	entries []MessageLogEntry,
	styles *theme.Theme,
	chromeBlocked bool,
	orientation SplitOrientation,
	hover ListRowHover,
) {
	rect := MergeTwinPanelRects(layout.Primary, layout.Secondary, orientation)
	layoutChrome := drawAuxPanelChrome(screen, rect, " Messages ", "", true, chromeBlocked, false, styles)
	bg := layoutChrome.ContentBG

	contentX := rect.X + 2
	contentW := rect.Width - 4
	if contentW < 1 {
		contentW = 1
	}

	visibleRows := PanelListRows(rect)
	if visibleRows <= 0 || len(entries) == 0 {
		if visibleRows > 0 {
			primitive.Text(screen, contentX, rect.Y+2, contentW, styles.EmptyText(), styles.PanelEmptyStyle().Background(bg))
		}
		return
	}

	msgStart := contentX + messagesListColTime
	msgW := contentW - messagesListColTime
	if msgW < 1 {
		msgW = 1
	}

	hdrTime := fmt.Sprintf("%-*s", messagesListColTime, "Time")
	headerStyle := auxPanelListHeaderStyle(styles, layoutChrome.Chrome, chromeBlocked, true, bg)
	primitive.Text(screen, contentX, rect.Y+1, messagesListColTime, hdrTime, headerStyle)
	primitive.TextOverlay(screen, msgStart, rect.Y+1, msgW, "Message", headerStyle)

	n := len(entries)
	scroll := auxListScroll(state.ListScroll, n, visibleRows)

	rowBase := styles.JobsRow.Background(bg)
	head := messageLogHead(entries, scroll)
	for row := 0; row < visibleRows; row++ {
		idx := scroll + row
		y := rect.Y + 2 + row
		if idx >= n {
			break
		}
		entry := entries[idx]
		if entry.Time != "" {
			head = idx
		}
		selected := idx == state.Selected
		// Hover covers the whole message under the pointer: its head row and continuation rows.
		lineStyle := auxListRowStyle(styles, rowBase, selected, chromeBlocked, true, hover, head)
		paintAuxPanelRowMargins(screen, rect, contentX, contentW, y, lineStyle)
		_, lineBG, _ := tcellshim.StyleParts(lineStyle)

		timeStyle := rowBase
		urgStyle := messageUrgencyListStyle(styles, entry.Urg, bg)
		if lineStyle != rowBase {
			timeStyle = lineStyle
			urgStyle = messageUrgencyListStyle(styles, entry.Urg, lineBG)
		}
		if selected {
			timeStyle = lineStyle
			urgStyle = lineStyle
		}
		timeShow := entry.Time
		if timeShow == "" {
			timeShow = "        " // align with hh:mm:ss (8 runes)
		}
		timeCell := primitive.TruncateRight(timeShow+" ", messagesListColTime)
		primitive.Text(screen, contentX, y, messagesListColTime, timeCell, timeStyle)

		shown := primitive.TruncateRight(messageWithUrgencyIcon(styles, entry.Urg, strings.TrimSpace(entry.Text)), msgW)
		primitive.Text(screen, msgStart, y, msgW, shown, urgStyle)
	}
}
