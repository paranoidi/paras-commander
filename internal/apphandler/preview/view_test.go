package preview

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/paranoidi/paras-commander/internal/config"
	"github.com/paranoidi/paras-commander/internal/keymap"
	"github.com/paranoidi/paras-commander/internal/panel"
	"github.com/paranoidi/paras-commander/internal/pathloc"
	previewrun "github.com/paranoidi/paras-commander/internal/preview"
	"github.com/paranoidi/paras-commander/internal/ui"
	"github.com/paranoidi/paras-commander/internal/ui/previewpanel"
)

func writeFileForPreviewView(t *testing.T, path string) {
	t.Helper()
	if err := os.WriteFile(path, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestFullscreenPreviewTextWidthReservesScrollbarGutterForPlainContent(t *testing.T) {
	dir := t.TempDir()
	writeFileForPreviewView(t, filepath.Join(dir, "a.txt"))

	h, _ := newTestHandler(t, 80, 20)
	if err := h.OpenFullscreenFilePreviewAt(filepath.Join(dir, "a.txt"), false); err != nil {
		t.Fatalf("OpenFullscreenFilePreviewAt: %v", err)
	}

	union, ok := h.fullscreenPreviewUnionRect()
	if !ok {
		t.Fatal("fullscreenPreviewUnionRect() ok = false")
	}
	previewRect, _ := ui.SplitFullscreenPreviewRects(union, h.model.FilePreviewThemePicker.Open, h.model.FilePreviewThemePicker.Choices)

	tw, ok := h.fullscreenPreviewTextWidth()
	if !ok {
		t.Fatal("fullscreenPreviewTextWidth() ok = false")
	}
	if want := previewRect.Width - 1; tw != want {
		t.Fatalf("fullscreenPreviewTextWidth() = %d, want %d (previewRect.Width-1, 1-col scrollbar gutter)", tw, want)
	}
}

func TestFilePreviewRunGenStaleSkipsRunningPatch(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "notes.txt")
	writeFileForPreviewView(t, path)
	h, _ := newTestHandler(t, 80, 24)

	h.mu.Lock()
	h.model.FilePreview.Open = true
	h.model.FilePreview.Phase = ui.FilePreviewPhasePending
	h.model.FilePreview.Path = path
	h.mu.Unlock()
	staleGen := h.filePreviewRunGen.Add(1)
	h.filePreviewRunGen.Add(1)

	h.runPreview(context.Background(), h.previewRequest(path, 80, 20, root, false, nil, previewTargetInactive, false), previewTargetInactive, staleGen)

	h.mu.RLock()
	ph := h.model.FilePreview.Phase
	h.mu.RUnlock()
	if ph != ui.FilePreviewPhasePending {
		t.Fatalf("Phase = %v, want Pending when run gen is stale at start", ph)
	}
}

func TestDispatchQuickViewFilePreviewStaleGenSkipsPatch(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "binary.dat")
	if err := os.WriteFile(path, []byte("a\x00b"), 0o644); err != nil {
		t.Fatal(err)
	}
	h, _ := newTestHandler(t, 80, 24)

	h.mu.Lock()
	h.model.FilePreview.Open = true
	h.model.FilePreview.Phase = ui.FilePreviewPhasePending
	h.model.FilePreview.Path = path
	h.mu.Unlock()
	staleGen := h.filePreviewRunGen.Add(1)
	h.filePreviewRunGen.Add(1)

	req := h.previewRequest(path, 80, 20, root, false, nil, previewTargetInactive, false)
	h.dispatchQuickViewFilePreview(context.Background(), path, req, staleGen)

	h.mu.RLock()
	ph := h.model.FilePreview.Phase
	h.mu.RUnlock()
	if ph != ui.FilePreviewPhasePending {
		t.Fatalf("Phase = %v, want unchanged Pending when gen is stale (CheckFilePreviewable result for a superseded dispatch must not clobber fresher state)", ph)
	}
}

func TestDispatchQuickViewFilePreviewCurrentGenAppliesPreview(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "sample.go")
	writeFileForPreviewView(t, path)
	h, fh := newTestHandler(t, 80, 24)
	fh.cfg.Preview.Mode = config.PreviewModeInternal

	h.mu.Lock()
	h.model.FilePreview.Open = true
	h.model.FilePreview.Phase = ui.FilePreviewPhasePending
	h.model.FilePreview.Path = path
	h.mu.Unlock()
	gen := h.filePreviewRunGen.Add(1)
	req := h.previewRequest(path, 80, 20, root, false, nil, previewTargetInactive, false)
	h.dispatchQuickViewFilePreview(context.Background(), path, req, gen)

	h.mu.RLock()
	st := h.model.FilePreview
	h.mu.RUnlock()
	if !st.Open || st.Phase != ui.FilePreviewPhaseDone {
		t.Fatalf("FilePreview = {Open:%v Phase:%v}, want Open=true Phase=Done", st.Open, st.Phase)
	}
	if st.Path != path {
		t.Fatalf("FilePreview.Path = %q, want %q", st.Path, path)
	}
}

func TestDispatchQuickViewFilePreviewCurrentGenAppliesNotPreviewableMessage(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "binary.dat")
	if err := os.WriteFile(path, []byte("a\x00b"), 0o644); err != nil {
		t.Fatal(err)
	}
	h, _ := newTestHandler(t, 80, 24)

	h.mu.Lock()
	h.model.FilePreview.Open = true
	h.model.FilePreview.Phase = ui.FilePreviewPhasePending
	h.model.FilePreview.Path = path
	h.mu.Unlock()
	gen := h.filePreviewRunGen.Add(1)
	req := h.previewRequest(path, 80, 20, root, false, nil, previewTargetInactive, false)
	h.dispatchQuickViewFilePreview(context.Background(), path, req, gen)

	h.mu.RLock()
	st := h.model.FilePreview
	h.mu.RUnlock()
	if st.Phase != ui.FilePreviewPhaseDone || st.ErrorMsg != "Quick view: not a text file" {
		t.Fatalf("FilePreview = {Phase:%v ErrorMsg:%q}, want Done with the not-a-text-file message", st.Phase, st.ErrorMsg)
	}
}

func TestRunPreviewInternalSetsHighlightedCells(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "sample.go")
	writeFileForPreviewView(t, path)
	h, fh := newTestHandler(t, 80, 24)
	fh.cfg.Preview.Mode = config.PreviewModeInternal
	fh.cfg.Preview.LineNumbers = true

	h.mu.Lock()
	h.model.FilePreview.Open = true
	h.model.FilePreview.Phase = ui.FilePreviewPhasePending
	h.model.FilePreview.Path = path
	h.mu.Unlock()
	gen := h.filePreviewRunGen.Add(1)
	h.runPreview(context.Background(), h.previewRequest(path, 80, 20, root, false, nil, previewTargetInactive, false), previewTargetInactive, gen)

	h.mu.RLock()
	st := h.model.FilePreview
	h.mu.RUnlock()
	if st.Phase != ui.FilePreviewPhaseDone {
		t.Fatalf("Phase = %v, want Done", st.Phase)
	}
	if st.Source != ui.PreviewSourceInternalHighlighted {
		t.Fatalf("Source = %v, want internal highlighted", st.Source)
	}
	if len(st.HighlightedCells) == 0 {
		t.Fatal("HighlightedCells empty, want Chroma output")
	}
}

func TestRunPreviewShowsTypeScriptAsSource(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "lantern.ts")
	writeFileForPreviewView(t, path)
	h, fh := newTestHandler(t, 80, 24)
	fh.cfg.Preview.Mode = config.PreviewModeInternal
	fh.cfg.Preview.LineNumbers = true

	h.mu.Lock()
	h.model.FilePreview.Open = true
	h.model.FilePreview.Phase = ui.FilePreviewPhasePending
	h.model.FilePreview.Path = path
	h.mu.Unlock()
	gen := h.filePreviewRunGen.Add(1)
	req := h.previewRequest(path, 80, 20, root, false, nil, previewTargetInactive, false)
	req.Media = true // as with a terminal; the test screen has none
	h.runPreview(context.Background(), req, previewTargetInactive, gen)

	h.mu.RLock()
	st := h.model.FilePreview
	h.mu.RUnlock()
	if st.Phase != ui.FilePreviewPhaseDone {
		t.Fatalf("Phase = %v, want Done", st.Phase)
	}
	if st.Source != ui.PreviewSourceInternalHighlighted {
		t.Fatalf("Source = %v, want internal highlighted", st.Source)
	}
	if len(st.HighlightedCells) == 0 {
		t.Fatal("HighlightedCells empty, want Chroma output")
	}
}

func TestFileViewCloseActionReturnsToBrowserNormally(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "notes.txt")
	writeFileForPreviewView(t, path)
	h, _ := newTestHandler(t, 80, 20)
	if err := h.OpenFullscreenFilePreviewAt(path, false); err != nil {
		t.Fatalf("OpenFullscreenFilePreviewAt: %v", err)
	}

	quit, handled := h.tryFilePreviewAction(keymap.ActionPreviewClose)
	if !handled {
		t.Fatal("handled = false, want true")
	}
	if quit {
		t.Fatal("quit = true, want false when not launched as a standalone file viewer")
	}
	if h.model.ViewMode != ui.ViewBrowser {
		t.Fatalf("ViewMode = %v, want ViewBrowser", h.model.ViewMode)
	}
}

func TestFileViewCloseActionQuitsWhenLaunchedAsFileViewer(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "notes.txt")
	writeFileForPreviewView(t, path)
	h, fh := newTestHandler(t, 80, 20)
	fh.launchedAsFileViewer = true
	if err := h.OpenFullscreenFilePreviewAt(path, false); err != nil {
		t.Fatalf("OpenFullscreenFilePreviewAt: %v", err)
	}

	quit, handled := h.tryFilePreviewAction(keymap.ActionPreviewClose)
	if !handled {
		t.Fatal("handled = false, want true")
	}
	if !quit {
		t.Fatal("quit = false, want true when launched as a standalone file viewer")
	}
}

// TestRefreshPreviewTargetAfterResizeReRunsOnlyOnWidthChange covers the decision logic used by
// the *tcell.EventResize handler: an open preview target is re-run when its currently computed
// text width differs from the width its content was last requested at, and left alone otherwise.
func TestRefreshPreviewTargetAfterResizeReRunsOnlyOnWidthChange(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "notes.md")
	writeFileForPreviewView(t, path)
	h, _ := newTestHandler(t, 100, 30)

	h.mu.Lock()
	h.model.FilePreview.Open = true
	h.model.FilePreview.Phase = ui.FilePreviewPhaseDone
	h.model.FilePreview.Path = path
	h.mu.Unlock()
	tw, _, ok := h.inactivePanelPreviewLayoutMetrics(true)
	if !ok {
		t.Fatal("inactivePanelPreviewLayoutMetrics() ok = false, want true")
	}

	// Same width as last request: no re-run.
	h.previewLastWidth[previewTargetInactive] = tw
	genBefore := h.filePreviewRunGen.Load()
	h.refreshPreviewTargetAfterResize(previewTargetInactive)
	if got := h.filePreviewRunGen.Load(); got != genBefore {
		t.Fatalf("filePreviewRunGen = %d, want unchanged %d when width did not change", got, genBefore)
	}

	// Different width from last request: re-run triggered.
	h.previewLastWidth[previewTargetInactive] = tw + 1
	h.refreshPreviewTargetAfterResize(previewTargetInactive)
	if got := h.filePreviewRunGen.Load(); got != genBefore+1 {
		t.Fatalf("filePreviewRunGen = %d, want %d after width change triggers a re-run", got, genBefore+1)
	}
	if h.previewLastWidth[previewTargetInactive] != tw {
		t.Fatalf("previewLastWidth[inactive] = %d, want %d recorded from the new request", h.previewLastWidth[previewTargetInactive], tw)
	}
}

// TestRefreshPreviewTargetAfterResizeSkipsNativeSixelReencode keeps the cached image
// payload on a native-sixel resize: tmux freed the displayed image, but re-decode is
// out of scope — the overlay retransmits the already-encoded payload.
func TestRefreshPreviewTargetAfterResizeSkipsNativeSixelReencode(t *testing.T) {
	orig := previewrun.TmuxSupportsNativeSixel
	t.Cleanup(func() { previewrun.TmuxSupportsNativeSixel = orig })
	previewrun.TmuxSupportsNativeSixel = func(func(string) string) bool { return true }

	h, fh := newTestHandler(t, 100, 30)
	fh.cfg.Preview.ImageProtocol = config.PreviewImageProtocolSixel
	const cached = "cached-sixel"
	h.mu.Lock()
	h.model.FilePreview.Open = true
	h.model.FilePreview.Phase = ui.FilePreviewPhaseDone
	h.model.FilePreview.Path = filepath.Join(t.TempDir(), "harbor.png")
	h.model.FilePreview.ImagePayload = cached
	h.mu.Unlock()
	tw, _, ok := h.inactivePanelPreviewLayoutMetrics(true)
	if !ok {
		t.Fatal("inactivePanelPreviewLayoutMetrics() ok = false, want true")
	}
	h.previewLastWidth[previewTargetInactive] = tw + 1
	genBefore := h.filePreviewRunGen.Load()
	h.refreshPreviewTargetAfterResize(previewTargetInactive)
	if got := h.filePreviewRunGen.Load(); got != genBefore {
		t.Fatalf("filePreviewRunGen = %d, want unchanged %d (no re-decode on native sixel resize)", got, genBefore)
	}
	h.mu.RLock()
	payload := h.model.FilePreview.ImagePayload
	h.mu.RUnlock()
	if payload != cached {
		t.Fatalf("ImagePayload = %q, want cached %q", payload, cached)
	}

	// A Kitty image is re-encoded for the new size, also when tmux could show Sixel.
	fh.cfg.Preview.ImageProtocol = config.PreviewImageProtocolKitty
	h.refreshPreviewTargetAfterResize(previewTargetInactive)
	if got := h.filePreviewRunGen.Load(); got != genBefore+1 {
		t.Fatalf("filePreviewRunGen = %d, want %d (Kitty re-encodes on resize)", got, genBefore+1)
	}
}

func TestApplyQuickViewPreviewSkipsEmptyFile(t *testing.T) {
	root := t.TempDir()
	emptyPath := filepath.Join(root, "blank.txt")
	if err := os.WriteFile(emptyPath, nil, 0o644); err != nil {
		t.Fatal(err)
	}

	h, fh := newTestHandler(t, 80, 24)
	h.model.Primary = panel.State{Path: pathloc.MustParse(root)}
	if err := h.model.Primary.Load(root); err != nil {
		t.Fatal(err)
	}
	emptyIdx := -1
	for i, e := range h.model.Primary.Entries {
		if e.Name == "blank.txt" {
			emptyIdx = i
			break
		}
	}
	if emptyIdx < 0 {
		t.Fatal("blank.txt not in listing")
	}
	h.model.Primary.Cursor = emptyIdx
	h.model.ActivePanel = ui.PrimaryPanel
	h.model.ViewMode = ui.ViewBrowser
	h.model.Inactive.QuickView[ui.PrimaryPanel] = true
	fh.inactive = ui.SecondaryPanel

	genBefore := h.filePreviewRunGen.Load()
	h.applyQuickViewPreviewNow()

	h.mu.RLock()
	st := h.model.FilePreview
	h.mu.RUnlock()
	if st.Phase != ui.FilePreviewPhaseDone || st.ErrorMsg != "Quick view: empty file" {
		t.Fatalf("FilePreview = {Phase:%v ErrorMsg:%q}, want Done with empty-file message", st.Phase, st.ErrorMsg)
	}
	if got := h.filePreviewRunGen.Load(); got != genBefore+1 {
		t.Fatalf("filePreviewRunGen = %d, want %d (invalidate in-flight on empty)", got, genBefore+1)
	}
	path, _, mode := h.quickViewWantFile()
	if mode != quickViewWantEmpty || path != emptyPath {
		t.Fatalf("quickViewWantFile = (%q, %v), want (%q, empty)", path, mode, emptyPath)
	}
}

func TestOpenFilePreviewFullscreenAllowsEmptyFile(t *testing.T) {
	root := t.TempDir()
	emptyPath := filepath.Join(root, "blank.txt")
	if err := os.WriteFile(emptyPath, nil, 0o644); err != nil {
		t.Fatal(err)
	}

	h, fh := newTestHandler(t, 80, 24)
	fh.cfg.Preview.Mode = config.PreviewModeInternal
	h.model.Primary = panel.State{Path: pathloc.MustParse(root)}
	if err := h.model.Primary.Load(root); err != nil {
		t.Fatal(err)
	}
	emptyIdx := -1
	for i, e := range h.model.Primary.Entries {
		if e.Name == "blank.txt" {
			emptyIdx = i
			break
		}
	}
	if emptyIdx < 0 {
		t.Fatal("blank.txt not in listing")
	}
	h.model.Primary.Cursor = emptyIdx
	h.model.ActivePanel = ui.PrimaryPanel
	h.model.ViewMode = ui.ViewBrowser

	h.OpenFilePreviewFullscreen()

	if h.model.ViewMode != ui.ViewFilePreview {
		t.Fatalf("ViewMode = %v, want ViewFilePreview for explicit F3 on empty file", h.model.ViewMode)
	}
	h.mu.RLock()
	path := h.model.FullscreenFilePreview.Path
	h.mu.RUnlock()
	if path != emptyPath {
		t.Fatalf("FullscreenFilePreview.Path = %q, want %q", path, emptyPath)
	}
}

func TestRawToggleKeepsTopLineOnFinalBody(t *testing.T) {
	path := filepath.Join(t.TempDir(), "harbor.txt")
	writeFileForPreviewView(t, path)
	body := func(first, n int, prefix string) string {
		var b strings.Builder
		for i := first; i < first+n; i++ {
			fmt.Fprintf(&b, "%slantern row %04d\n", prefix, i)
		}
		return b.String()
	}
	diff := "@@ -1,300 +1,300 @@\n" + body(0, 40, " ") + "-removed meadow\n" + body(40, 260, " ")
	orig := currentPreviewExec()
	t.Cleanup(func() { setPreviewExec(orig) })
	setPreviewExec(func(_ context.Context, req previewrun.Request) previewrun.Result {
		if req.Raw {
			return previewrun.Result{Source: previewpanel.SourceExternalANSI, CombinedText: body(0, 300, "")}
		}
		return previewrun.Result{Source: previewpanel.SourceExternalANSI, CombinedText: diff, IsDiff: true}
	})

	h, _ := newTestHandler(t, 80, 24)
	if err := h.OpenFullscreenFilePreviewAt(path, false); err != nil {
		t.Fatal(err)
	}
	waitPreviewBody := func(isDiff bool) {
		t.Helper()
		deadline := time.Now().Add(2 * time.Second)
		for time.Now().Before(deadline) {
			h.mu.RLock()
			st := h.model.FullscreenFilePreview
			h.mu.RUnlock()
			if st.Phase == ui.FilePreviewPhaseDone && st.IsDiff == isDiff {
				return
			}
			time.Sleep(time.Millisecond)
		}
		t.Fatalf("preview body with IsDiff=%v did not land", isDiff)
	}
	scroll := func() int {
		h.mu.RLock()
		defer h.mu.RUnlock()
		return h.model.FullscreenFilePreview.Scroll
	}
	waitPreviewBody(true)
	h.fullscreenFilePreviewScrollMetrics()
	h.fullscreenPreviewScrollTo(41) // the removed line, so the anchor is the row below it

	h.toggleFilePreviewRaw()
	waitPreviewBody(false)

	final := PreviewClampPayload{target: previewTargetFullscreen}
	h.ApplyPreviewClamp(PreviewClampPayload{target: previewTargetFullscreen, partial: true})
	if h.rawToggleScroll == nil {
		t.Fatal("a partial body consumed the position meant for the final one")
	}
	h.ApplyPreviewClamp(final)
	if h.rawToggleScroll != nil {
		t.Fatal("rawToggleScroll still set after the final body")
	}
	if got := scroll(); got != 40 {
		t.Fatalf("raw Scroll = %d, want 40 (row 0040 at the top)", got)
	}

	h.toggleFilePreviewRaw()
	waitPreviewBody(true)
	h.ApplyPreviewClamp(final)
	if got := scroll(); got != 42 {
		t.Fatalf("diff Scroll = %d, want 42 (row 0040 at the top)", got)
	}
}
