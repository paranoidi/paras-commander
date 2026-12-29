package ui

import (
	"testing"
	"unicode/utf8"

	"github.com/paranoidi/paras-commander/internal/localfs"
	"github.com/paranoidi/paras-commander/internal/tcelltest"
	"github.com/paranoidi/paras-commander/internal/theme"

	"github.com/paranoidi/paras-commander/internal/tcellshim"
)

func TestPaintPanelIconStripPreviewLoadingUsesScanningColor(t *testing.T) {
	screen := tcelltest.NewScreen(t, 10, 3)

	th := theme.Default()
	th.UseNerdfontIcons = true
	entry := localfs.Entry{Name: "clip.mp4", Path: "/tmp/clip.mp4", Type: localfs.EntryFile}
	rowStyle := th.PanelListingEntryStyle(localfs.EntryFile, false)
	paintPanelIconStrip(screen, 0, 1, entry, rowStyle, th, PanelIconStripContext{PreviewLoading: true})

	main, style, _ := screen.Get(0, 1)
	gotRune, _ := utf8.DecodeRuneInString(main)
	wantIcon := th.IconFilelistPreviewLoading()
	if gotRune != wantIcon {
		t.Fatalf("icon rune = %q, want preview_loading %q", string(gotRune), string(wantIcon))
	}
	gotFG, _, _ := tcellshim.StyleParts(style)
	wantFG, _, _ := tcellshim.StyleParts(th.StatusScanning)
	if gotFG != wantFG {
		t.Fatalf("icon fg = %v, want scanning magenta %v", gotFG, wantFG)
	}
}
