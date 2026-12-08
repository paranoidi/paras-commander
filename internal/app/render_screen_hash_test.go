package app

import (
	"testing"

	"github.com/paranoidi/paras-commander/internal/ui"
)

func TestFullscreenPreviewRenderSkipsScreenHash(t *testing.T) {
	app := newApp(t, newScreen(t, 80, 24), t.TempDir())
	app.render()
	if app.lastScreenContentHash == 0 {
		t.Fatal("browser render should record the screen hash")
	}
	app.model.ViewMode = ui.ViewFilePreview
	app.render()
	if app.lastScreenContentHash != 0 {
		t.Fatal("fullscreen preview render should zero the screen hash so leaving it always Shows")
	}
}
