package preview

import (
	"path/filepath"
	"testing"

	previewrun "github.com/paranoidi/paras-commander/internal/preview"
	"github.com/paranoidi/paras-commander/internal/ui"
)

func TestSnapshotPreviewDrawStatesHoldsBodyWhileLoading(t *testing.T) {
	h, _ := newTestHandler(t, 80, 24)

	h.mu.Lock()
	h.model.FilePreview = ui.FilePreviewState{
		Open:         true,
		Phase:        ui.FilePreviewPhasePending,
		Path:         "/tmp/new.txt",
		TitleBase:    "new.txt",
		CombinedText: "",
	}
	h.mu.Unlock()
	h.filePreviewHold = ui.FilePreviewState{
		Open:         true,
		Phase:        ui.FilePreviewPhaseDone,
		Path:         "/tmp/old.txt",
		TitleBase:    "old.txt",
		CombinedText: "previous preview text",
	}

	h.SnapshotPreviewDrawStates()

	draw := h.model.FilePreviewDraw
	if !draw.BodyHeld {
		t.Fatal("FilePreviewDraw.BodyHeld = false, want true")
	}
	if draw.CombinedText != "previous preview text" {
		t.Fatalf("FilePreviewDraw.CombinedText = %q, want held body", draw.CombinedText)
	}
	if draw.TitleBase != "new.txt" {
		t.Fatalf("FilePreviewDraw.TitleBase = %q, want new file title", draw.TitleBase)
	}
}

func TestCaptureFilePreviewHoldFromDonePreview(t *testing.T) {
	h, _ := newTestHandler(t, 80, 24)

	h.mu.Lock()
	h.model.FilePreview = ui.FilePreviewState{
		Open:         true,
		Phase:        ui.FilePreviewPhaseDone,
		Path:         "/tmp/old.txt",
		CombinedText: "keep me",
	}
	h.mu.Unlock()

	h.captureFilePreviewHold(previewTargetInactive)

	if h.filePreviewHold.CombinedText != "keep me" {
		t.Fatalf("hold CombinedText = %q, want keep me", h.filePreviewHold.CombinedText)
	}
}

// Partial list-nav paints reuse CarouselFilePreviewDraw without re-snapshotting, so closing the
// carousel preview must drop the draw snapshot too or the old body flashes over the child listing.
func TestCloseCarouselFilePreviewClearsDrawSnapshot(t *testing.T) {
	h, _ := newTestHandler(t, 80, 24)

	h.mu.Lock()
	h.model.CarouselFilePreviewDraw = ui.FilePreviewState{
		Open:         true,
		Phase:        ui.FilePreviewPhaseDone,
		Path:         "/tmp/lantern.txt",
		CombinedText: "stale body",
	}
	h.mu.Unlock()

	h.CloseCarouselFilePreview()

	if h.model.CarouselFilePreviewDraw.Open {
		t.Fatal("CarouselFilePreviewDraw.Open = true after close, want false")
	}
}

// TestFailedPreviewIsNotHeld: an error about one file (deleted before its preview ran) must not
// show under the next file's name while that one loads; neither may the body from before it.
func TestFailedPreviewIsNotHeld(t *testing.T) {
	h, _ := newTestHandler(t, 80, 24)
	gone := filepath.Join(t.TempDir(), "gone.txt")
	h.filePreviewHold = ui.FilePreviewState{Open: true, Phase: ui.FilePreviewPhaseDone, CombinedText: "older body"}

	h.patchFilePreviewPending(previewTargetInactive, gone, false)
	ctx, gen := h.beginPreviewRun(previewTargetInactive)
	h.dispatchQuickViewFilePreview(ctx, gone, previewrun.Request{Path: gone}, gen)
	if st := h.model.FilePreview; st.Phase != ui.FilePreviewPhaseDone || st.ErrorMsg == "" {
		t.Fatalf("preview of a missing file = {Phase:%v ErrorMsg:%q}, want its error", st.Phase, st.ErrorMsg)
	}

	h.patchFilePreviewPending(previewTargetInactive, "/tmp/next.txt", false)
	h.SnapshotPreviewDrawStates()
	if d := h.model.FilePreviewDraw; d.BodyHeld || d.ErrorMsg != "" || d.CombinedText != "" {
		t.Fatalf("draw = {BodyHeld:%v ErrorMsg:%q CombinedText:%q}, want an empty loading body", d.BodyHeld, d.ErrorMsg, d.CombinedText)
	}
}
