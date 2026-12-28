package previewpanel

import (
	"hash/crc32"
	"strconv"
	"strings"

	"github.com/gdamore/tcell/v3"
)

// drawUnicodePlaceholderImage paints st.ImagePayload as Kitty Unicode placeholder cells
// instead of recording an out-of-band cursor-relative ImagePlacement. Placeholder cells are
// ordinary colored text as far as tcell and tmux are concerned, so tmux repositions/redraws
// them correctly through its normal redraw pipeline — unlike a raw cursor-relative image
// write, which races tmux's independently scheduled forwarding of the real cursor position.
// The app layer (internal/app/image_overlay.go) still needs to (re)transmit the image data
// itself out of band; that part is position-independent so it doesn't have this race.
func drawUnicodePlaceholderImage(screen tcell.Screen, st State, textX, contentTop, textW, contentH int,
	paintLeftMargin, paintRightMargin bool, leftMarginX, rightMarginX int, marginStyle, padStyle tcell.Style,
) {
	cw, ch := CellPixelDims(screen)
	cols := (st.ImagePxW + cw - 1) / cw
	rows := (st.ImagePxH + ch - 1) / ch
	cols = clampPlaceholderDim(cols, textW)
	rows = clampPlaceholderDim(rows, contentH)

	imageID := KittyPayloadImageID(st.ImagePayload)
	r, g, b := UnicodePlaceholderColor(imageID)
	imgStyle := padStyle.Foreground(tcell.NewRGBColor(int32(r), int32(g), int32(b)))

	for row := 0; row < contentH; row++ {
		y := contentTop + row
		if paintLeftMargin {
			screen.SetContent(leftMarginX, y, ' ', nil, marginStyle)
		}
		for col := 0; col < textW; col++ {
			x := textX + col
			if row < rows && col < cols {
				mainc, combc := UnicodePlaceholderCell(row, col, imageID)
				screen.SetContent(x, y, mainc, combc, imgStyle)
			} else {
				screen.SetContent(x, y, ' ', nil, padStyle)
			}
		}
		if paintRightMargin {
			screen.SetContent(rightMarginX, y, ' ', nil, marginStyle)
		}
	}
	frameImage.Store(&ImagePlacement{
		Payload:            st.ImagePayload,
		Path:               st.Path,
		Protocol:           st.ImageProtocol,
		UnicodePlaceholder: true,
	})
}

// KittyPlaceholderImageID derives the Kitty image id of a placeholder image from its data, so
// different images get different placeholder cells. That difference is what makes tcell and tmux
// reprint the cells when the image changes: a terminal may bind image tiles to cells when they
// are printed (WezTerm), so cells left over from a deleted image stay blank until reprinted.
// The id fits the 24 bits carried by the cell color; the top bit keeps it clear of the small ids
// other programs (tmux included) allocate.
func KittyPlaceholderImageID(data []byte) uint32 {
	return 0x800000 | crc32.ChecksumIEEE(data)&0x7fffff
}

// KittyPayloadImageID returns the image id (i=) a Kitty transmission carries in its first chunk,
// or KittyGraphicsImageID when it has none.
func KittyPayloadImageID(payload string) uint32 {
	control, _, _ := strings.Cut(strings.TrimPrefix(payload, "\x1b_G"), ";")
	for _, kv := range strings.Split(control, ",") {
		if v, ok := strings.CutPrefix(kv, "i="); ok {
			if id, err := strconv.ParseUint(v, 10, 32); err == nil {
				return uint32(id)
			}
		}
	}
	return KittyGraphicsImageID
}

// clampPlaceholderDim keeps a computed grid dimension within [1, max] and within the
// diacritic table's range, so it always fits both the panel's content area and a single
// combining diacritic.
func clampPlaceholderDim(n, max int) int {
	if n < 1 {
		n = 1
	}
	if n > max {
		n = max
	}
	if n > MaxUnicodePlaceholderGridSize {
		n = MaxUnicodePlaceholderGridSize
	}
	return n
}

// numberToDiacritic maps a 0-based row/column index to the combining diacritic that
// encodes it in a Kitty Unicode placeholder cell. Copied verbatim from kitty's own
// tools/utils/images/rowcolumn_diacritics.go (Unicode Standard 17.0.0 combining marks
// with class 230 and no decomposition), the reference table for this part of the
// graphics protocol. Index i encodes the value i; len(numberToDiacritic) is the largest
// row/column index (and therefore the largest placeholder grid dimension) representable.
var numberToDiacritic = [297]rune{
	0x305, 0x30d, 0x30e, 0x310, 0x312, 0x33d, 0x33e, 0x33f, 0x346, 0x34a, 0x34b, 0x34c, 0x350, 0x351, 0x352, 0x357, 0x35b, 0x363, 0x364, 0x365, 0x366, 0x367, 0x368, 0x369, 0x36a, 0x36b, 0x36c, 0x36d, 0x36e, 0x36f, 0x483, 0x484, 0x485, 0x486, 0x487, 0x592, 0x593, 0x594, 0x595, 0x597, 0x598, 0x599, 0x59c, 0x59d, 0x59e, 0x59f, 0x5a0, 0x5a1, 0x5a8, 0x5a9, 0x5ab, 0x5ac, 0x5af, 0x5c4, 0x610, 0x611, 0x612, 0x613, 0x614, 0x615, 0x616, 0x617, 0x657, 0x658, 0x659, 0x65a, 0x65b, 0x65d, 0x65e, 0x6d6, 0x6d7, 0x6d8, 0x6d9, 0x6da, 0x6db, 0x6dc, 0x6df, 0x6e0, 0x6e1, 0x6e2, 0x6e4, 0x6e7, 0x6e8, 0x6eb, 0x6ec, 0x730, 0x732, 0x733, 0x735, 0x736, 0x73a, 0x73d, 0x73f, 0x740, 0x741, 0x743, 0x745, 0x747, 0x749, 0x74a, 0x7eb, 0x7ec, 0x7ed, 0x7ee, 0x7ef, 0x7f0, 0x7f1, 0x7f3, 0x816, 0x817, 0x818, 0x819, 0x81b, 0x81c, 0x81d, 0x81e, 0x81f, 0x820, 0x821, 0x822, 0x823, 0x825, 0x826, 0x827, 0x829, 0x82a, 0x82b, 0x82c, 0x82d, 0x951, 0x953, 0x954, 0xf82, 0xf83, 0xf86, 0xf87, 0x135d, 0x135e, 0x135f, 0x17dd, 0x193a, 0x1a17, 0x1a75, 0x1a76, 0x1a77, 0x1a78, 0x1a79, 0x1a7a, 0x1a7b, 0x1a7c, 0x1b6b, 0x1b6d, 0x1b6e, 0x1b6f, 0x1b70, 0x1b71, 0x1b72, 0x1b73, 0x1cd0, 0x1cd1, 0x1cd2, 0x1cda, 0x1cdb, 0x1ce0, 0x1dc0, 0x1dc1, 0x1dc3, 0x1dc4, 0x1dc5, 0x1dc6, 0x1dc7, 0x1dc8, 0x1dc9, 0x1dcb, 0x1dcc, 0x1dd1, 0x1dd2, 0x1dd3, 0x1dd4, 0x1dd5, 0x1dd6, 0x1dd7, 0x1dd8, 0x1dd9, 0x1dda, 0x1ddb, 0x1ddc, 0x1ddd, 0x1dde, 0x1ddf, 0x1de0, 0x1de1, 0x1de2, 0x1de3, 0x1de4, 0x1de5, 0x1de6, 0x1dfe, 0x20d0, 0x20d1, 0x20d4, 0x20d5, 0x20d6, 0x20d7, 0x20db, 0x20dc, 0x20e1, 0x20e7, 0x20e9, 0x20f0, 0x2cef, 0x2cf0, 0x2cf1, 0x2de0, 0x2de1, 0x2de2, 0x2de3, 0x2de4, 0x2de5, 0x2de6, 0x2de7, 0x2de8, 0x2de9, 0x2dea, 0x2deb, 0x2dec, 0x2ded, 0x2dee, 0x2def, 0x2df0, 0x2df1, 0x2df2, 0x2df3, 0x2df4, 0x2df5, 0x2df6, 0x2df7, 0x2df8, 0x2df9, 0x2dfa, 0x2dfb, 0x2dfc, 0x2dfd, 0x2dfe, 0x2dff, 0xa66f, 0xa67c, 0xa67d, 0xa6f0, 0xa6f1, 0xa8e0, 0xa8e1, 0xa8e2, 0xa8e3, 0xa8e4, 0xa8e5, 0xa8e6, 0xa8e7, 0xa8e8, 0xa8e9, 0xa8ea, 0xa8eb, 0xa8ec, 0xa8ed, 0xa8ee, 0xa8ef, 0xa8f0, 0xa8f1, 0xaab0, 0xaab2, 0xaab3, 0xaab7, 0xaab8, 0xaabe, 0xaabf, 0xaac1, 0xfe20, 0xfe21, 0xfe22, 0xfe23, 0xfe24, 0xfe25, 0xfe26, 0x10a0f, 0x10a38, 0x1d185, 0x1d186, 0x1d187, 0x1d188, 0x1d189, 0x1d1aa, 0x1d1ab, 0x1d1ac, 0x1d1ad, 0x1d242, 0x1d243, 0x1d244,
}

// MaxUnicodePlaceholderGridSize is the largest row/column index representable by a single
// diacritic, and therefore the largest placeholder grid dimension this encoding supports.
const MaxUnicodePlaceholderGridSize = len(numberToDiacritic)

// unicodePlaceholderChar is the base character (U+10EEEE, a Private Use Area codepoint)
// that Kitty graphics Unicode placeholder cells use; combining diacritics on top of it
// encode the row, column, and (high byte of the) image id.
const unicodePlaceholderChar = rune(0x10EEEE)

// UnicodePlaceholderCell returns the placeholder rune and its combining diacritics for the
// cell at (row, col) of a placeholder grid for imageID (row/col are 0-based and must each be
// < MaxUnicodePlaceholderGridSize). Pass the result's mainc/combc straight to
// tcell.Screen.SetContent; combine with a foreground color from UnicodePlaceholderColor.
func UnicodePlaceholderCell(row, col int, imageID uint32) (mainc rune, combc []rune) {
	return unicodePlaceholderChar, []rune{
		numberToDiacritic[row],
		numberToDiacritic[col],
		numberToDiacritic[(imageID>>24)&0xff],
	}
}

// UnicodePlaceholderColor returns the 24-bit RGB foreground color that a Unicode placeholder
// cell's color attribute must carry: the terminal reads the low 24 bits of the image id from
// it (the high byte comes from the third diacritic in UnicodePlaceholderCell).
func UnicodePlaceholderColor(imageID uint32) (r, g, b uint8) {
	return uint8(imageID >> 16), uint8(imageID >> 8), uint8(imageID)
}
