package config

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/paranoidi/paras-commander/internal/fswalk"
	"github.com/paranoidi/paras-commander/internal/preview/chromastyles"
)

func TestSelectedPanelMaxRowsSentinelUsesExportedDefault(t *testing.T) {
	if DefaultSelectedPanelMaxRows <= 0 {
		t.Fatalf("DefaultSelectedPanelMaxRows = %d, want a positive effective default", DefaultSelectedPanelMaxRows)
	}
	if got := Default().UI.SelectedPanelMaxRows; got != 0 {
		t.Fatalf("Default SelectedPanelMaxRows = %d, want 0 sentinel (effective %d)", got, DefaultSelectedPanelMaxRows)
	}
}

func TestDefaultIdleSortDelayMSUsesBuiltinConstant(t *testing.T) {
	if got := Default().DiskUsage.IdleSortDelayMS; got != DefaultDiskUsageIdleSortDelayMS {
		t.Fatalf("IdleSortDelayMS = %d, want %d", got, DefaultDiskUsageIdleSortDelayMS)
	}
}

func TestValidateNonPositiveIdleSortDelayMSUsesBuiltinConstant(t *testing.T) {
	for _, v := range []int{0, -1} {
		cfg := Default()
		cfg.DiskUsage.IdleSortDelayMS = v
		if err := cfg.Validate(); err != nil {
			t.Fatalf("Validate(IdleSortDelayMS=%d): %v", v, err)
		}
		if cfg.DiskUsage.IdleSortDelayMS != DefaultDiskUsageIdleSortDelayMS {
			t.Fatalf("IdleSortDelayMS = %d after Validate(%d), want %d", cfg.DiskUsage.IdleSortDelayMS, v, DefaultDiskUsageIdleSortDelayMS)
		}
	}
}

func TestDefaultDedupHashConfirmBytes(t *testing.T) {
	if got := Default().Dedup.HashConfirmBytes; got != DefaultDedupHashConfirmBytes {
		t.Fatalf("Dedup.HashConfirmBytes = %d, want %d", got, DefaultDedupHashConfirmBytes)
	}
}

func TestValidateClampsNegativeDedupHashConfirmBytes(t *testing.T) {
	cfg := Default()
	cfg.Dedup.HashConfirmBytes = -1
	if err := cfg.Validate(); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	if cfg.Dedup.HashConfirmBytes != 0 {
		t.Fatalf("Dedup.HashConfirmBytes = %d, want 0", cfg.Dedup.HashConfirmBytes)
	}
}

func TestDefaultDedupFileProgressBytes(t *testing.T) {
	if got := Default().Dedup.FileProgressBytes; got != DefaultDedupFileProgressBytes {
		t.Fatalf("Dedup.FileProgressBytes = %d, want %d", got, DefaultDedupFileProgressBytes)
	}
}

func TestValidateClampsNegativeDedupFileProgressBytes(t *testing.T) {
	cfg := Default()
	cfg.Dedup.FileProgressBytes = -1
	if err := cfg.Validate(); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	if cfg.Dedup.FileProgressBytes != 0 {
		t.Fatalf("Dedup.FileProgressBytes = %d, want 0", cfg.Dedup.FileProgressBytes)
	}
}

func TestDefaultCompareChunkBytes(t *testing.T) {
	if got := Default().Compare.ChunkBytes; got != DefaultCompareChunkBytes {
		t.Fatalf("Compare.ChunkBytes = %d, want %d", got, DefaultCompareChunkBytes)
	}
}

func TestValidateClampsNegativeCompareChunkBytes(t *testing.T) {
	cfg := Default()
	cfg.Compare.ChunkBytes = -1
	if err := cfg.Validate(); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	if cfg.Compare.ChunkBytes != 0 {
		t.Fatalf("Compare.ChunkBytes = %d, want 0", cfg.Compare.ChunkBytes)
	}
}

func TestValidateClampsAdaptiveIO(t *testing.T) {
	cfg := Default()
	cfg.AdaptiveIO.InitialWorkers = 0
	cfg.AdaptiveIO.MaxWorkers = 0
	cfg.AdaptiveIO.AdaptIntervalMS = 100
	if err := cfg.Validate(); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	if cfg.AdaptiveIO.InitialWorkers != DefaultAdaptiveIOInitialWorkers {
		t.Fatalf("AdaptiveIO.InitialWorkers = %d, want %d", cfg.AdaptiveIO.InitialWorkers, DefaultAdaptiveIOInitialWorkers)
	}
	if cfg.AdaptiveIO.MaxWorkers != DefaultAdaptiveIOInitialWorkers {
		t.Fatalf("AdaptiveIO.MaxWorkers = %d, want %d", cfg.AdaptiveIO.MaxWorkers, DefaultAdaptiveIOInitialWorkers)
	}
	if cfg.AdaptiveIO.AdaptIntervalMS != DefaultAdaptiveIOAdaptIntervalMS {
		t.Fatalf("AdaptiveIO.AdaptIntervalMS = %d, want %d", cfg.AdaptiveIO.AdaptIntervalMS, DefaultAdaptiveIOAdaptIntervalMS)
	}
	cfg.AdaptiveIO.InitialWorkers = 4
	cfg.AdaptiveIO.MaxWorkers = 8
	cfg.AdaptiveIO.AdaptIntervalMS = 3000
	if err := cfg.Validate(); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	if cfg.AdaptiveIO.InitialWorkers != 4 || cfg.AdaptiveIO.MaxWorkers != 8 || cfg.AdaptiveIO.AdaptIntervalMS != 3000 {
		t.Fatalf("AdaptiveIO = %+v, want InitialWorkers=4 MaxWorkers=8 AdaptIntervalMS=3000", cfg.AdaptiveIO)
	}
}

func TestValidateClampsShellTerminalPanelHeight(t *testing.T) {
	cfg := Default()
	if cfg.Shell.TerminalPanelHeight != DefaultShellTerminalPanelHeight {
		t.Fatalf("Default() Shell.TerminalPanelHeight = %d, want %d", cfg.Shell.TerminalPanelHeight, DefaultShellTerminalPanelHeight)
	}
	cfg.Shell.TerminalPanelHeight = 1
	if err := cfg.Validate(); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	if cfg.Shell.TerminalPanelHeight != DefaultShellTerminalPanelHeight {
		t.Fatalf("Shell.TerminalPanelHeight = %d, want reset to default %d", cfg.Shell.TerminalPanelHeight, DefaultShellTerminalPanelHeight)
	}
	cfg.Shell.TerminalPanelHeight = 5
	if err := cfg.Validate(); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	if cfg.Shell.TerminalPanelHeight != 5 {
		t.Fatalf("Shell.TerminalPanelHeight = %d, want 5 (unchanged, above minimum)", cfg.Shell.TerminalPanelHeight)
	}
}

func TestValidateClampsNegativeDiskSpaceCheckMinFileBytes(t *testing.T) {
	cfg := Default()
	cfg.Operations.DiskSpaceCheckMinFileBytes = -1
	if err := cfg.Validate(); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	want := int64(DefaultDiskSpaceCheckMinFileBytes)
	if cfg.Operations.DiskSpaceCheckMinFileBytes != want {
		t.Fatalf("DiskSpaceCheckMinFileBytes = %d, want %d", cfg.Operations.DiskSpaceCheckMinFileBytes, want)
	}
}

func TestValidateClampsJobsWorkerProgress(t *testing.T) {
	cfg := Default()
	cfg.Jobs.WorkerProgressMinIntervalMS = 10
	if err := cfg.Validate(); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	if cfg.Jobs.WorkerProgressMinIntervalMS != 50 {
		t.Fatalf("WorkerProgressMinIntervalMS = %d, want 50", cfg.Jobs.WorkerProgressMinIntervalMS)
	}
	cfg.Jobs.WorkerProgressMinIntervalMS = 999999
	if err := cfg.Validate(); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	if cfg.Jobs.WorkerProgressMinIntervalMS != 5000 {
		t.Fatalf("WorkerProgressMinIntervalMS = %d, want 5000", cfg.Jobs.WorkerProgressMinIntervalMS)
	}
}

func TestValidateImageMaxEdgeClamps(t *testing.T) {
	cfg := Default()
	cfg.Preview.ImageMaxEdgePx = 0
	cfg.Preview.TmuxSixelMaxEdgePx = 0
	cfg.Preview.VideoThumbMaxEdgePx = 0
	if err := cfg.Validate(); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	if cfg.Preview.ImageMaxEdgePx != 0 {
		t.Fatalf("ImageMaxEdgePx = %d, want 0 (unrestricted stays 0)", cfg.Preview.ImageMaxEdgePx)
	}
	if cfg.Preview.TmuxSixelMaxEdgePx != DefaultPreviewTmuxSixelMaxEdgePx {
		t.Fatalf("TmuxSixelMaxEdgePx = %d, want default %d", cfg.Preview.TmuxSixelMaxEdgePx, DefaultPreviewTmuxSixelMaxEdgePx)
	}
	if cfg.Preview.VideoThumbMaxEdgePx != DefaultPreviewVideoThumbMaxEdgePx {
		t.Fatalf("VideoThumbMaxEdgePx = %d, want default %d", cfg.Preview.VideoThumbMaxEdgePx, DefaultPreviewVideoThumbMaxEdgePx)
	}

	cfg.Preview.ImageMaxEdgePx = 10
	cfg.Preview.TmuxSixelMaxEdgePx = 10
	cfg.Preview.VideoThumbMaxEdgePx = 10
	if err := cfg.Validate(); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	if cfg.Preview.ImageMaxEdgePx != PreviewImageMaxEdgePxMin {
		t.Fatalf("ImageMaxEdgePx = %d, want floor %d", cfg.Preview.ImageMaxEdgePx, PreviewImageMaxEdgePxMin)
	}
	if cfg.Preview.TmuxSixelMaxEdgePx != DefaultPreviewTmuxSixelMaxEdgePx {
		t.Fatalf("TmuxSixelMaxEdgePx = %d, want default %d", cfg.Preview.TmuxSixelMaxEdgePx, DefaultPreviewTmuxSixelMaxEdgePx)
	}
	if cfg.Preview.VideoThumbMaxEdgePx != DefaultPreviewVideoThumbMaxEdgePx {
		t.Fatalf("VideoThumbMaxEdgePx = %d, want default %d", cfg.Preview.VideoThumbMaxEdgePx, DefaultPreviewVideoThumbMaxEdgePx)
	}

	cfg.Preview.ImageMaxEdgePx = 2000
	cfg.Preview.TmuxSixelMaxEdgePx = 2000
	cfg.Preview.VideoThumbMaxEdgePx = 2000
	if err := cfg.Validate(); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	if cfg.Preview.ImageMaxEdgePx != 2000 || cfg.Preview.TmuxSixelMaxEdgePx != 2000 || cfg.Preview.VideoThumbMaxEdgePx != 2000 {
		t.Fatalf("expected values above the floor to pass through unchanged, got %d/%d/%d", cfg.Preview.ImageMaxEdgePx, cfg.Preview.TmuxSixelMaxEdgePx, cfg.Preview.VideoThumbMaxEdgePx)
	}
}

func TestDefaultPathPickerValidateDelayMS(t *testing.T) {
	if got := Default().UI.PathPickerValidateDelayMS; got != DefaultPathPickerValidateDelayMS {
		t.Fatalf("PathPickerValidateDelayMS = %d, want %d", got, DefaultPathPickerValidateDelayMS)
	}
	if got := Default().UI.Zoom.ActivePercent; got != DefaultPanelZoomActivePercent {
		t.Fatalf("Zoom.ActivePercent = %d, want %d", got, DefaultPanelZoomActivePercent)
	}
	if got := Default().UI.Zoom.InactivePercent; got != DefaultPanelZoomInactivePercent {
		t.Fatalf("Zoom.InactivePercent = %d, want %d", got, DefaultPanelZoomInactivePercent)
	}
	if got := Default().UI.Zoom.MaxNameWidth; got != DefaultZoomMaxNameWidth {
		t.Fatalf("Zoom.MaxNameWidth = %d, want %d", got, DefaultZoomMaxNameWidth)
	}
	if got := Default().UI.NarrowPanelsNameOnly; got != DefaultNarrowPanelsNameOnly {
		t.Fatalf("NarrowPanelsNameOnly = %v, want %v", got, DefaultNarrowPanelsNameOnly)
	}
	if got := Default().UI.TabLabels; got != DefaultTabLabels {
		t.Fatalf("TabLabels = %v, want %v", got, DefaultTabLabels)
	}
	if got := Default().UI.LeaderMenuShowDirectKeys; got != DefaultLeaderMenuShowDirectKeys {
		t.Fatalf("LeaderMenuShowDirectKeys = %v, want %v", got, DefaultLeaderMenuShowDirectKeys)
	}
	if got := Default().UI.ScreenRenderHashCache; got != DefaultScreenRenderHashCache {
		t.Fatalf("ScreenRenderHashCache = %v, want %v", got, DefaultScreenRenderHashCache)
	}
}

func TestValidateResetsInvalidPanelZoomPercents(t *testing.T) {
	cfg := Default()
	cfg.UI.Zoom.ActivePercent = 60
	cfg.UI.Zoom.InactivePercent = 50
	if err := cfg.Validate(); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	if cfg.UI.Zoom.ActivePercent != DefaultPanelZoomActivePercent ||
		cfg.UI.Zoom.InactivePercent != DefaultPanelZoomInactivePercent {
		t.Fatalf("got %d/%d, want defaults %d/%d",
			cfg.UI.Zoom.ActivePercent, cfg.UI.Zoom.InactivePercent,
			DefaultPanelZoomActivePercent, DefaultPanelZoomInactivePercent)
	}
}

func TestDefaultCarouselSplit(t *testing.T) {
	got := Default().Carousel.Split
	want := DefaultCarouselSplit()
	if len(got) != len(want) {
		t.Fatalf("Carousel.Split len = %d, want %d", len(got), len(want))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("Carousel.Split[%d] = %q, want %q", i, got[i], want[i])
		}
	}
	show := Default().Carousel.ShowSize
	if len(show) != 3 || show[0] || !show[1] || !show[2] {
		t.Fatalf("Carousel.ShowSize = %v, want [false true true]", show)
	}
	if !Default().Carousel.AutohideInactivePanel {
		t.Fatal("Carousel.AutohideInactivePanel = false, want true")
	}
}

func TestValidateResetsInvalidCarouselSplit(t *testing.T) {
	cfg := Default()
	cfg.Carousel.Split = []string{"20%", "bad", "*"}
	if err := cfg.Validate(); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	want := DefaultCarouselSplit()
	for i := range want {
		if cfg.Carousel.Split[i] != want[i] {
			t.Fatalf("Carousel.Split[%d] = %q, want %q after invalid token", i, cfg.Carousel.Split[i], want[i])
		}
	}

	cfg.Carousel.Split = []string{"20%", "30%", "*"}
	cfg.Carousel.ShowSize = []bool{true}
	if err := cfg.Validate(); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	if len(cfg.Carousel.ShowSize) != 3 {
		t.Fatalf("Carousel.ShowSize len = %d, want 3", len(cfg.Carousel.ShowSize))
	}
}

func TestValidateAcceptsFitSplitTokensAtParentAndCenter(t *testing.T) {
	cfg := Default()
	cfg.Carousel.Split = []string{"<<16", "<33%", "*"}
	if err := cfg.Validate(); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	want := []string{"<<16", "<33%", "*"}
	for i := range want {
		if cfg.Carousel.Split[i] != want[i] {
			t.Fatalf("Carousel.Split[%d] = %q, want %q (fit tokens should survive validation)", i, cfg.Carousel.Split[i], want[i])
		}
	}
}

func TestValidateResetsFitSplitTokenAtChildColumn(t *testing.T) {
	cfg := Default()
	cfg.Carousel.Split = []string{"*", "*", "<16"}
	if err := cfg.Validate(); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	want := DefaultCarouselSplit()
	for i := range want {
		if cfg.Carousel.Split[i] != want[i] {
			t.Fatalf("Carousel.Split[%d] = %q, want %q after fit-mode token on child column", i, cfg.Carousel.Split[i], want[i])
		}
	}
}

func TestValidateResetsMalformedFitSplitTokens(t *testing.T) {
	for _, tok := range []string{"<", "<<", "<abc", "<<abc", "<0", "<-1", "<150%", "<%", "<<%", "<<<33%"} {
		cfg := Default()
		cfg.Carousel.Split = []string{tok, "*", "*"}
		if err := cfg.Validate(); err != nil {
			t.Fatalf("Validate(%q): %v", tok, err)
		}
		want := DefaultCarouselSplit()
		for i := range want {
			if cfg.Carousel.Split[i] != want[i] {
				t.Fatalf("token %q: Carousel.Split[%d] = %q, want %q", tok, i, cfg.Carousel.Split[i], want[i])
			}
		}
	}
}

func TestValidateResetsInvalidPanelScrollbar(t *testing.T) {
	cfg := Default()
	cfg.UI.Scroll.Scrollbar = "invalid"
	if err := cfg.Validate(); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	if cfg.UI.Scroll.Scrollbar != DefaultPanelScrollbar {
		t.Fatalf("Scroll.Scrollbar = %q, want %q", cfg.UI.Scroll.Scrollbar, DefaultPanelScrollbar)
	}
}

func TestValidateClampsNegativeZoomMaxNameWidth(t *testing.T) {
	cfg := Default()
	cfg.UI.Zoom.MaxNameWidth = -10
	if err := cfg.Validate(); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	if cfg.UI.Zoom.MaxNameWidth != DefaultZoomMaxNameWidth {
		t.Fatalf("Zoom.MaxNameWidth = %d, want %d",
			cfg.UI.Zoom.MaxNameWidth, DefaultZoomMaxNameWidth)
	}
	cfg.UI.Zoom.MaxNameWidth = 0
	if err := cfg.Validate(); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	if cfg.UI.Zoom.MaxNameWidth != 0 {
		t.Fatalf("Zoom.MaxNameWidth = %d, want 0", cfg.UI.Zoom.MaxNameWidth)
	}
}

func TestValidateClampsRefreshIntervalMS(t *testing.T) {
	cfg := Default()
	cfg.Panels.RefreshIntervalMS = -1
	if err := cfg.Validate(); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	if cfg.Panels.RefreshIntervalMS != DefaultRefreshIntervalMS {
		t.Fatalf("negative = %d, want default %d", cfg.Panels.RefreshIntervalMS, DefaultRefreshIntervalMS)
	}
	cfg.Panels.RefreshIntervalMS = 0
	if err := cfg.Validate(); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	if cfg.Panels.RefreshIntervalMS != 0 {
		t.Fatalf("zero = %d, want 0 (disabled)", cfg.Panels.RefreshIntervalMS)
	}
	cfg.Panels.RefreshIntervalMS = 100
	if err := cfg.Validate(); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	if cfg.Panels.RefreshIntervalMS != 200 {
		t.Fatalf("100 = %d, want clamp 200", cfg.Panels.RefreshIntervalMS)
	}
	cfg.Panels.RefreshIntervalMS = 120_000
	if err := cfg.Validate(); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	if cfg.Panels.RefreshIntervalMS != 60_000 {
		t.Fatalf("120000 = %d, want clamp 60000", cfg.Panels.RefreshIntervalMS)
	}
}

func TestValidateOtherCopiesOrientation(t *testing.T) {
	if got := Default().UI.OtherCopiesOrientation; got != PaneSplitStacked {
		t.Fatalf("default = %q, want %q", got, PaneSplitStacked)
	}
	for in, want := range map[string]string{
		"stacked":        PaneSplitStacked,
		" Side_By_Side ": PaneSplitSideBySide,
		"Follow":         OtherCopiesFollow,
		"":               DefaultOtherCopiesOrientation,
		"upside_down":    DefaultOtherCopiesOrientation,
	} {
		cfg := Default()
		cfg.UI.OtherCopiesOrientation = in
		if err := cfg.Validate(); err != nil {
			t.Fatal(err)
		}
		if got := cfg.UI.OtherCopiesOrientation; got != want {
			t.Errorf("%q -> %q, want %q", in, got, want)
		}
	}
}

func TestValidateProgramStatusTmux(t *testing.T) {
	if got := Default().UI.ProgramStatusTmux; got != ProgramStatusTmuxAuto {
		t.Fatalf("default = %q, want %q", got, ProgramStatusTmuxAuto)
	}
	for in, want := range map[string]string{
		"auto":          ProgramStatusTmuxAuto,
		" Native ":      ProgramStatusTmuxNative,
		"passthrough":   ProgramStatusTmuxPassthrough,
		"":              DefaultProgramStatusTmux,
		"carrier_quail": DefaultProgramStatusTmux,
	} {
		cfg := Default()
		cfg.UI.ProgramStatusTmux = in
		if err := cfg.Validate(); err != nil {
			t.Fatal(err)
		}
		if got := cfg.UI.ProgramStatusTmux; got != want {
			t.Errorf("%q -> %q, want %q", in, got, want)
		}
	}
}

func TestValidateClampsScrollMode(t *testing.T) {
	cfg := Default()
	cfg.UI.Scroll.Mode = "bogus"
	if err := cfg.Validate(); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	if cfg.UI.Scroll.Mode != ScrollModeEdge {
		t.Fatalf("Scroll.Mode = %q, want %q", cfg.UI.Scroll.Mode, ScrollModeEdge)
	}
	cfg.UI.Scroll.Mode = ScrollModeEdge
	if err := cfg.Validate(); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	if cfg.UI.Scroll.Mode != ScrollModeEdge {
		t.Fatalf("Scroll.Mode = %q, want %q", cfg.UI.Scroll.Mode, ScrollModeEdge)
	}
}

func TestValidateClampsScrollEdgeMargin(t *testing.T) {
	cfg := Default()
	cfg.UI.Scroll.EdgeMargin = -3
	if err := cfg.Validate(); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	if cfg.UI.Scroll.EdgeMargin != DefaultScrollEdgeMargin {
		t.Fatalf("Scroll.EdgeMargin = %d, want %d", cfg.UI.Scroll.EdgeMargin, DefaultScrollEdgeMargin)
	}
	cfg.UI.Scroll.EdgeMargin = 999
	if err := cfg.Validate(); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	if cfg.UI.Scroll.EdgeMargin != ScrollEdgeMarginMax {
		t.Fatalf("Scroll.EdgeMargin = %d, want %d", cfg.UI.Scroll.EdgeMargin, ScrollEdgeMarginMax)
	}
}

func TestValidateClampsSelectedPanelActivePercent(t *testing.T) {
	cfg := Default()
	cfg.UI.SelectedPanelActivePercent = 5
	if err := cfg.Validate(); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	if cfg.UI.SelectedPanelActivePercent != DefaultSelectedPanelActivePercent {
		t.Fatalf("percent = %d, want default %d", cfg.UI.SelectedPanelActivePercent, DefaultSelectedPanelActivePercent)
	}
	cfg.UI.SelectedPanelActivePercent = 95
	if err := cfg.Validate(); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	if cfg.UI.SelectedPanelActivePercent != DefaultSelectedPanelActivePercent {
		t.Fatalf("percent = %d, want default %d", cfg.UI.SelectedPanelActivePercent, DefaultSelectedPanelActivePercent)
	}
	cfg.UI.SelectedPanelActivePercent = 40
	if err := cfg.Validate(); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	if cfg.UI.SelectedPanelActivePercent != 40 {
		t.Fatalf("percent = %d, want 40", cfg.UI.SelectedPanelActivePercent)
	}
}

func TestLoadFromPathsUsesDefaultsWhenConfigIsMissing(t *testing.T) {
	cfg, err := LoadFromPaths(Paths{ConfigFile: filepath.Join(t.TempDir(), "config.toml")})
	if err != nil {
		t.Fatalf("LoadFromPaths() error = %v", err)
	}

	if !reflect.DeepEqual(cfg, Default()) {
		t.Fatalf("LoadFromPaths() = %+v, want defaults %+v", cfg, Default())
	}
}

func TestLoadFromPathsMergesConfigOverDefaults(t *testing.T) {
	path := writeConfig(t, `
[panels]
show_hidden = true
directories_first = false

[jobs]
keep_finished = 5

[operations]
confirm_delete = false
copy_buffer_kib = 512

[logging]
level = "debug"
`)

	cfg, err := LoadFromPaths(Paths{ConfigFile: path})
	if err != nil {
		t.Fatalf("LoadFromPaths() error = %v", err)
	}

	if !cfg.Panels.ShowHidden {
		t.Fatal("Panels.ShowHidden = false, want true")
	}
	if cfg.Operations.ConfirmDelete {
		t.Fatal("Operations.ConfirmDelete = true, want false")
	}
	if cfg.Panels.DirectoriesFirst {
		t.Fatal("Panels.DirectoriesFirst = true, want false")
	}
	if cfg.Jobs.KeepFinished != 5 {
		t.Fatalf("Jobs.KeepFinished = %d, want 5", cfg.Jobs.KeepFinished)
	}
	if cfg.Operations.CopyBufferKiB != 512 {
		t.Fatalf("Operations.CopyBufferKiB = %d, want 512", cfg.Operations.CopyBufferKiB)
	}
	if cfg.Logging.Level != "debug" {
		t.Fatalf("Logging.Level = %q, want debug", cfg.Logging.Level)
	}
}

func TestLoadFromPathsMergesStatusMessageTTL(t *testing.T) {
	path := writeConfig(t, `
[ui.status]
message_ttl_seconds = 12.25
`)
	cfg, err := LoadFromPaths(Paths{ConfigFile: path})
	if err != nil {
		t.Fatalf("LoadFromPaths() error = %v", err)
	}
	if cfg.UI.Status.MessageTTLSeconds != 12.25 {
		t.Fatalf("Status.MessageTTLSeconds = %v, want 12.25", cfg.UI.Status.MessageTTLSeconds)
	}
}

func TestLoadFromPathsReportsInvalidTOML(t *testing.T) {
	path := writeConfig(t, `theme =`)

	_, err := LoadFromPaths(Paths{ConfigFile: path})
	if err == nil {
		t.Fatal("LoadFromPaths() error = nil, want parse error")
	}
	if !strings.Contains(err.Error(), "load config") {
		t.Fatalf("LoadFromPaths() error = %v, want load config context", err)
	}
}

func TestLoadFromPathsRejectsUnknownFields(t *testing.T) {
	path := writeConfig(t, `unknown_setting = true`)

	_, err := LoadFromPaths(Paths{ConfigFile: path})
	if err == nil {
		t.Fatal("LoadFromPaths() error = nil, want unknown field error")
	}
	if !strings.Contains(err.Error(), "unknown field") {
		t.Fatalf("LoadFromPaths() error = %v, want unknown field", err)
	}
}

func TestLoadFromPathsClampsUnsupportedValuesToDefaults(t *testing.T) {
	tests := []struct {
		name    string
		content string
		testFn  func(t *testing.T, cfg Config)
	}{
		{
			name:    "sort mode",
			content: "[panels]\ndefault_sort = \"unknown_mode\"\n",
			testFn: func(t *testing.T, cfg Config) {
				if cfg.Panels.DefaultSort != SortName {
					t.Fatalf("Panels.DefaultSort = %q, want clamped to %q", cfg.Panels.DefaultSort, SortName)
				}
			},
		},
		{
			name:    "default_sort disk_usage migrates",
			content: "[panels]\ndefault_sort = \"disk_usage\"\n",
			testFn: func(t *testing.T, cfg Config) {
				if cfg.Panels.DefaultSort != SortName {
					t.Fatalf("Panels.DefaultSort = %q, want migrated to %q", cfg.Panels.DefaultSort, SortName)
				}
				if !cfg.DiskUsage.IdleSizeSort {
					t.Fatal("DiskUsage.IdleSizeSort = false, want true after disk_usage migration")
				}
			},
		},
		{
			name:    "default_sort disk-usage migrates",
			content: "[panels]\ndefault_sort = \"disk-usage\"\n",
			testFn: func(t *testing.T, cfg Config) {
				if cfg.Panels.DefaultSort != SortName {
					t.Fatalf("Panels.DefaultSort = %q, want migrated to %q", cfg.Panels.DefaultSort, SortName)
				}
				if !cfg.DiskUsage.IdleSizeSort {
					t.Fatal("DiskUsage.IdleSizeSort = false, want true after disk-usage migration")
				}
			},
		},
		{
			name:    "default column profile blank",
			content: "[panels]\ndefault_column_profile = \"  \"\n",
			testFn: func(t *testing.T, cfg Config) {
				if cfg.Panels.DefaultColumnProfile != DefaultColumnProfile {
					t.Fatalf("Panels.DefaultColumnProfile = %q, want %q", cfg.Panels.DefaultColumnProfile, DefaultColumnProfile)
				}
			},
		},
		{
			name:    "flatten default location invalid",
			content: "[operations]\nflatten_default_location = \"other\"\n",
			testFn: func(t *testing.T, cfg Config) {
				if cfg.Operations.FlattenDefaultLocation != FlattenDefaultLocationActive {
					t.Fatalf("FlattenDefaultLocation = %q, want clamped to %q", cfg.Operations.FlattenDefaultLocation, FlattenDefaultLocationActive)
				}
			},
		},
		{
			name:    "flatten default location active",
			content: "[operations]\nflatten_default_location = \"active\"\n",
			testFn: func(t *testing.T, cfg Config) {
				if cfg.Operations.FlattenDefaultLocation != FlattenDefaultLocationActive {
					t.Fatalf("FlattenDefaultLocation = %q, want %q", cfg.Operations.FlattenDefaultLocation, FlattenDefaultLocationActive)
				}
			},
		},
		{
			name:    "filter cycle_matches invalid",
			content: "[filter]\ncycle_matches = \"nope\"\n",
			testFn: func(t *testing.T, cfg Config) {
				if cfg.Filter.CycleMatches != FilterCycleMatchesVisual {
					t.Fatalf("CycleMatches = %q, want clamped visual", cfg.Filter.CycleMatches)
				}
			},
		},
		{
			name:    "filter types invalid regex falls back",
			content: "[filter.types]\nvideos = \"(\"\npictures = \"\"\naudio = \"(?i)\\\\.wolf$\"\n",
			testFn: func(t *testing.T, cfg Config) {
				if cfg.Filter.Types.Videos != DefaultFilterTypeVideos || cfg.Filter.Types.Pictures != DefaultFilterTypePictures {
					t.Fatalf("Types = %+v, want builtin fallback for invalid/empty", cfg.Filter.Types)
				}
				if cfg.Filter.Types.Audio != "(?i)\\.wolf$" {
					t.Fatalf("Audio = %q, want user value kept", cfg.Filter.Types.Audio)
				}
			},
		},
		{
			name:    "finished retention",
			content: "[jobs]\nkeep_finished = 0\n",
			testFn: func(t *testing.T, cfg Config) {
				if cfg.Jobs.KeepFinished <= 0 {
					t.Fatalf("KeepFinished = %d, want clamped to default positive value", cfg.Jobs.KeepFinished)
				}
			},
		},
		{
			name:    "copy buffer",
			content: "[operations]\ncopy_buffer_kib = 0\n",
			testFn: func(t *testing.T, cfg Config) {
				if cfg.Operations.CopyBufferKiB <= 0 {
					t.Fatalf("CopyBufferKiB = %d, want clamped to default positive value", cfg.Operations.CopyBufferKiB)
				}
			},
		},
		{
			name:    "status message ttl negative",
			content: "[ui.status]\nmessage_ttl_seconds = -1\n",
			testFn: func(t *testing.T, cfg Config) {
				want := Default().UI.Status.MessageTTLSeconds
				if cfg.UI.Status.MessageTTLSeconds != want {
					t.Fatalf("Status.MessageTTLSeconds = %v, want clamped to default %v", cfg.UI.Status.MessageTTLSeconds, want)
				}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := writeConfig(t, tt.content)
			cfg, err := LoadFromPaths(Paths{ConfigFile: path})
			if err != nil {
				t.Fatalf("LoadFromPaths() error = %v, want success with clamped values", err)
			}
			tt.testFn(t, cfg)
		})
	}
}

func TestDefaultPathsUsesXDGConfigHome(t *testing.T) {
	configHome := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", configHome)

	paths, err := DefaultPaths()
	if err != nil {
		t.Fatalf("DefaultPaths() error = %v", err)
	}

	wantDir := filepath.Join(configHome, appDirName)
	if paths.ConfigDir != wantDir {
		t.Fatalf("ConfigDir = %q, want %q", paths.ConfigDir, wantDir)
	}
	if paths.ConfigFile != filepath.Join(wantDir, fileName) {
		t.Fatalf("ConfigFile = %q, want config.toml under config dir", paths.ConfigFile)
	}
}

func TestEncodeDefaultStubOmitsMatchPathSegments(t *testing.T) {
	var buffer bytes.Buffer
	if err := EncodeDefaultStub(&buffer); err != nil {
		t.Fatalf("EncodeDefaultStub() error = %v", err)
	}
	if strings.Contains(buffer.String(), "match_path_segments") {
		t.Fatal("default stub still mentions unused match_path_segments")
	}
}

func TestLoadFromPathsRejectsMatchPathSegments(t *testing.T) {
	path := writeConfig(t, "[filter]\nmatch_path_segments = true\n")
	_, err := LoadFromPaths(Paths{ConfigFile: path})
	if err == nil {
		t.Fatal("LoadFromPaths() error = nil, want unknown field error")
	}
	if !strings.Contains(err.Error(), "unknown field") {
		t.Fatalf("LoadFromPaths() error = %v, want unknown field", err)
	}
}

func TestConfigDocsAdaptiveIONamesConsumers(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "docs", "config.md"))
	if err != nil {
		t.Fatalf("read docs/config.md: %v", err)
	}
	text := string(data)
	const heading = "## `[adaptive_io]`"
	start := strings.Index(text, heading)
	if start < 0 {
		t.Fatal("docs/config.md missing [adaptive_io] section")
	}
	rest := text[start+len(heading):]
	end := strings.Index(rest, "\n## ")
	if end < 0 {
		t.Fatal("docs/config.md [adaptive_io] section has no following heading")
	}
	section := rest[:end]
	lower := strings.ToLower(section)
	for _, want := range []string{"disk-usage", "find", "duplicates"} {
		if !strings.Contains(lower, want) {
			t.Fatalf("[adaptive_io] docs do not mention %q:\n%s", want, section)
		}
	}
}

func TestEncodeDefaultStubWritesLoadableDefaults(t *testing.T) {
	var buffer bytes.Buffer
	if err := EncodeDefaultStub(&buffer); err != nil {
		t.Fatalf("EncodeDefaultStub() error = %v", err)
	}

	content := buffer.String()
	for _, want := range []string{"theme = \"default\"", "[panels]", "show_hidden = false", "[disk_usage]", "[carousel]", "[ui]", "[ui.status]", "message_ttl_seconds", "log_max_entries", "[filter]", "[jobs]", "[operations]", "[logging]"} {
		if !strings.Contains(content, want) {
			t.Fatalf("encoded config missing %q:\n%s", want, content)
		}
	}

	path := writeConfig(t, content)
	cfg, err := LoadFromPaths(Paths{ConfigFile: path})
	if err != nil {
		t.Fatalf("LoadFromPaths() error = %v", err)
	}
	if !reflect.DeepEqual(cfg, Default()) {
		t.Fatalf("decoded config = %+v, want defaults %+v", cfg, Default())
	}
}

func TestWriteDefaultStubWritesFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	if err := WriteDefaultStub(path); err != nil {
		t.Fatalf("WriteDefaultStub() error = %v", err)
	}

	cfg, err := LoadFromPaths(Paths{ConfigFile: path})
	if err != nil {
		t.Fatalf("LoadFromPaths() error = %v", err)
	}
	if !reflect.DeepEqual(cfg, Default()) {
		t.Fatalf("decoded config = %+v, want defaults %+v", cfg, Default())
	}
}

func TestLoadFromPathsAcceptsJobsSettingsTable(t *testing.T) {
	path := writeConfig(t, `theme = "default"
[jobs]
keep_finished = 25
`)
	cfg, err := LoadFromPaths(Paths{ConfigFile: path})
	if err != nil {
		t.Fatalf("LoadFromPaths() error = %v, want success with [jobs] settings", err)
	}
	if cfg.Theme != "default" {
		t.Fatalf("Theme = %q, want default", cfg.Theme)
	}
	if cfg.Jobs.KeepFinished != 25 {
		t.Fatalf("Jobs.KeepFinished = %d, want 25", cfg.Jobs.KeepFinished)
	}
}

func TestWriteMergedPartialRequiresPersistPaths(t *testing.T) {
	err := WriteMergedPartial(Paths{}, map[string]interface{}{"theme": "default"})
	if err == nil || !strings.Contains(err.Error(), "persist") {
		t.Fatalf("WriteMergedPartial err = %v, want persistence path error", err)
	}
}

func TestWriteMergedPartialThemeCreatesMinimalTomlWhenMissing(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "deep", "config")
	paths := Paths{ConfigDir: dir}
	if err := WriteMergedPartial(paths, map[string]interface{}{"theme": "mytheme"}); err != nil {
		t.Fatalf("WriteMergedPartial error = %v", err)
	}
	configPath := filepath.Join(dir, fileName)
	raw, err := os.ReadFile(configPath)
	if err != nil {
		t.Fatalf("ReadFile(%q): %v", configPath, err)
	}
	if strings.TrimSpace(string(raw)) != `theme = "mytheme"` {
		t.Fatalf("file contents:\n%s", string(raw))
	}
	cfg, err := LoadFromPaths(Paths{ConfigFile: configPath})
	if err != nil {
		t.Fatalf("LoadFromPaths(): %v", err)
	}
	if cfg.Theme != "mytheme" || cfg.Panels.ShowHidden != Default().Panels.ShowHidden {
		t.Fatalf("merged config %+v differs from expectation", cfg)
	}
}

func TestWriteMergedPartialMergesExistingFile(t *testing.T) {
	path := writeConfig(t, `[jobs]
keep_finished = 7
`)

	paths := Paths{ConfigFile: path}
	if err := WriteMergedPartial(paths, map[string]interface{}{"theme": "mytheme"}); err != nil {
		t.Fatalf("WriteMergedPartial: %v", err)
	}
	cfg, err := LoadFromPaths(paths)
	if err != nil {
		t.Fatalf("LoadFromPaths(): %v", err)
	}
	if cfg.Theme != "mytheme" {
		t.Fatalf("Theme = %q", cfg.Theme)
	}
	if cfg.Jobs.KeepFinished != 7 {
		t.Fatalf("Jobs.KeepFinished = %d, want merged 7", cfg.Jobs.KeepFinished)
	}
}

func TestWriteMergedPartialKeepsNestedArrayTables(t *testing.T) {
	path := writeConfig(t, `[preview]
  image_protocol = "auto"

  [[preview.commands]]
    command = "lantern-info %f"
`)

	paths := Paths{ConfigFile: path}
	patch := map[string]interface{}{"preview": map[string]interface{}{
		"image_metadata": PreviewImageMetadataFull,
		"video_metadata": true,
	}}
	if err := WriteMergedPartial(paths, patch); err != nil {
		t.Fatalf("WriteMergedPartial: %v", err)
	}
	cfg, err := LoadFromPaths(paths)
	if err != nil {
		t.Fatalf("LoadFromPaths(): %v", err)
	}
	if cfg.Preview.ImageMetadata != PreviewImageMetadataFull || !cfg.Preview.VideoMetadata {
		t.Fatalf("Preview metadata = %q/%v", cfg.Preview.ImageMetadata, cfg.Preview.VideoMetadata)
	}
	if len(cfg.Preview.Commands) != 1 || cfg.Preview.Commands[0].Command != "lantern-info %f" {
		t.Fatalf("Preview.Commands = %+v, want the existing entry kept", cfg.Preview.Commands)
	}
}

func TestPathsWithResolvedLocations(t *testing.T) {
	base := filepath.Join(t.TempDir(), "xcfg")
	got := Paths{ConfigDir: base}.WithResolvedLocations()
	wantFile := filepath.Join(base, fileName)
	if got.ConfigFile != wantFile {
		t.Fatalf("WithResolvedLocations ConfigFile = %q, want %q", got.ConfigFile, wantFile)
	}
	wantThemes := filepath.Join(base, "themes")
	if got.ThemesDir != wantThemes {
		t.Fatalf("ThemesDir = %q, want %q", got.ThemesDir, wantThemes)
	}
	customThemes := filepath.Join(base, "my-themes")
	gotCustom := Paths{ConfigDir: base, ThemesDir: customThemes}.WithResolvedLocations()
	if gotCustom.ThemesDir != customThemes {
		t.Fatalf("ThemesDir must preserve explicit value = %q, want %q", gotCustom.ThemesDir, customThemes)
	}
	dir := filepath.Join(base, "sub")
	got = Paths{ConfigFile: filepath.Join(dir, fileName)}.WithResolvedLocations()
	if got.ConfigDir != dir {
		t.Fatalf("ConfigDir = %q, want %q", got.ConfigDir, dir)
	}
	if got.ThemesDir != filepath.Join(dir, "themes") {
		t.Fatalf("ThemesDir = %q, want %q", got.ThemesDir, filepath.Join(dir, "themes"))
	}
	if got.PreviewStylesDir != filepath.Join(dir, "themes", "preview") {
		t.Fatalf("PreviewStylesDir = %q, want %q", got.PreviewStylesDir, filepath.Join(dir, "themes", "preview"))
	}
	customPreview := filepath.Join(base, "my-preview-styles")
	gotPreview := Paths{ConfigDir: base, PreviewStylesDir: customPreview}.WithResolvedLocations()
	if gotPreview.PreviewStylesDir != customPreview {
		t.Fatalf("PreviewStylesDir must preserve explicit value = %q, want %q", gotPreview.PreviewStylesDir, customPreview)
	}
}

func writeConfig(t *testing.T, content string) string {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "config.toml")
	if err := os.WriteFile(path, []byte(strings.TrimSpace(content)+"\n"), 0o644); err != nil {
		t.Fatalf("WriteFile(%q) error = %v", path, err)
	}
	return path
}

func TestValidatePreviewModeAndStyle(t *testing.T) {
	cfg := Default()
	cfg.Preview.Mode = "bogus"
	cfg.Preview.Style = "not-a-real-style"
	if err := cfg.Validate(); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	if cfg.Preview.Mode != PreviewModeInternal {
		t.Fatalf("Mode = %q, want %q", cfg.Preview.Mode, PreviewModeInternal)
	}
	if cfg.Preview.Style != DefaultPreviewStyle {
		t.Fatalf("Style = %q, want %q", cfg.Preview.Style, DefaultPreviewStyle)
	}
	cfg.Preview.Mode = PreviewModeExternal
	if err := cfg.Validate(); err != nil {
		t.Fatalf("Validate external: %v", err)
	}
	if cfg.Preview.Mode != PreviewModeExternal {
		t.Fatalf("Mode = %q, want external", cfg.Preview.Mode)
	}
}

func TestValidatePreviewCommandsDropsInvalidRulesKeepsValid(t *testing.T) {
	cfg := Default()
	cfg.Preview.Commands = []PreviewCommandRule{
		{When: []string{"f *.md"}, Command: "  "},                // empty command: dropped
		{When: []string{"f *.pdf"}, Command: "%f %f"},            // %f used twice: fails PreviewCommandArgv, dropped
		{When: []string{"f *.epub"}, Command: "ebook-viewer %f"}, // valid: kept
		{When: []string{"t d"}, Command: "eza --tree %f"},        // valid, directory rule: kept
	}
	if err := cfg.Validate(); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	if len(cfg.Preview.Commands) != 2 {
		t.Fatalf("Commands = %#v, want 2 surviving rules", cfg.Preview.Commands)
	}
	if cfg.Preview.Commands[0].Command != "ebook-viewer %f" {
		t.Fatalf("Commands[0].Command = %q, want %q", cfg.Preview.Commands[0].Command, "ebook-viewer %f")
	}
	if cfg.Preview.Commands[1].Command != "eza --tree %f" {
		t.Fatalf("Commands[1].Command = %q, want %q", cfg.Preview.Commands[1].Command, "eza --tree %f")
	}
}

func TestLoadFromPathsValidatesCustomPreviewStyle(t *testing.T) {
	t.Cleanup(chromastyles.ResetForTest)
	dir := t.TempDir()
	previewDir := filepath.Join(dir, "themes", "preview")
	if err := os.MkdirAll(previewDir, 0o755); err != nil {
		t.Fatalf("mkdir preview styles: %v", err)
	}
	xml := `<style name="cedar-glow-preview"><entry type="Keyword" style="#aabbcc"/></style>`
	if err := os.WriteFile(filepath.Join(previewDir, "cedar-glow-preview.xml"), []byte(xml), 0o644); err != nil {
		t.Fatalf("write preview style: %v", err)
	}
	configPath := filepath.Join(dir, "config.toml")
	if err := os.WriteFile(configPath, []byte("[preview]\nstyle = \"cedar-glow-preview\"\n"), 0o644); err != nil {
		t.Fatalf("write config: %v", err)
	}
	cfg, err := LoadFromPaths(Paths{
		ConfigFile:       configPath,
		ConfigDir:        dir,
		PreviewStylesDir: previewDir,
	})
	if err != nil {
		t.Fatalf("LoadFromPaths: %v", err)
	}
	if cfg.Preview.Style != "cedar-glow-preview" {
		t.Fatalf("Preview.Style = %q, want cedar-glow-preview", cfg.Preview.Style)
	}
}

func TestValidateKeyRepeatDebounceMS(t *testing.T) {
	cfg := Default()
	cfg.UI.KeyRepeatDebounceMS = -1
	if err := cfg.Validate(); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	if cfg.UI.KeyRepeatDebounceMS != DefaultKeyRepeatDebounceMS {
		t.Fatalf("KeyRepeatDebounceMS = %d, want default %d", cfg.UI.KeyRepeatDebounceMS, DefaultKeyRepeatDebounceMS)
	}
	cfg.UI.KeyRepeatDebounceMS = 20_000
	if err := cfg.Validate(); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	if cfg.UI.KeyRepeatDebounceMS != KeyRepeatDebounceMaxMS {
		t.Fatalf("KeyRepeatDebounceMS = %d, want clamp %d", cfg.UI.KeyRepeatDebounceMS, KeyRepeatDebounceMaxMS)
	}
}

func TestValidateMediaPreviewDebounceMS(t *testing.T) {
	cfg := Default()
	if cfg.UI.MediaPreviewDebounceMS != DefaultMediaPreviewDebounceMS {
		t.Fatalf("default MediaPreviewDebounceMS = %d, want %d", cfg.UI.MediaPreviewDebounceMS, DefaultMediaPreviewDebounceMS)
	}
	cfg.UI.MediaPreviewDebounceMS = -1
	if err := cfg.Validate(); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	if cfg.UI.MediaPreviewDebounceMS != DefaultMediaPreviewDebounceMS {
		t.Fatalf("MediaPreviewDebounceMS = %d, want default %d", cfg.UI.MediaPreviewDebounceMS, DefaultMediaPreviewDebounceMS)
	}
	cfg.UI.MediaPreviewDebounceMS = 20_000
	if err := cfg.Validate(); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	if cfg.UI.MediaPreviewDebounceMS != KeyRepeatDebounceMaxMS {
		t.Fatalf("MediaPreviewDebounceMS = %d, want clamp %d", cfg.UI.MediaPreviewDebounceMS, KeyRepeatDebounceMaxMS)
	}
}

func TestValidateClampsJobsOperationsRefreshInterval(t *testing.T) {
	for _, tc := range []struct{ in, want int }{
		{-1, DefaultJobsOperationsRefreshIntervalMS},
		{0, 0},
		{120, 120},
		{JobsOperationsRefreshIntervalMaxMS + 1, JobsOperationsRefreshIntervalMaxMS},
	} {
		cfg := Default()
		cfg.Jobs.OperationsRefreshIntervalMS = tc.in
		if err := cfg.Validate(); err != nil {
			t.Fatal(err)
		}
		if got := cfg.Jobs.OperationsRefreshIntervalMS; got != tc.want {
			t.Fatalf("operations_refresh_interval_ms %d -> %d, want %d", tc.in, got, tc.want)
		}
	}
}

func TestValidateNormalizesJobsOperationsOrder(t *testing.T) {
	for in, want := range map[string]string{
		" Newest_Last ": JobsOperationsOrderNewestLast,
		"newest_first":  JobsOperationsOrderNewestFirst,
		"sideways":      DefaultJobsOperationsOrder,
		"":              DefaultJobsOperationsOrder,
	} {
		cfg := Default()
		cfg.Jobs.OperationsOrder = in
		if err := cfg.Validate(); err != nil {
			t.Fatalf("Validate(%q): %v", in, err)
		}
		if cfg.Jobs.OperationsOrder != want {
			t.Fatalf("operations_order %q = %q, want %q", in, cfg.Jobs.OperationsOrder, want)
		}
	}
}

func TestValidateNormalizesJobsOperationsLayout(t *testing.T) {
	for in, want := range map[string]string{
		" Bottom ": JobsOperationsLayoutBottom,
		"side":     JobsOperationsLayoutSide,
		"diagonal": DefaultJobsOperationsLayout,
		"":         DefaultJobsOperationsLayout,
	} {
		cfg := Default()
		cfg.Jobs.OperationsLayout = in
		if err := cfg.Validate(); err != nil {
			t.Fatalf("Validate(%q): %v", in, err)
		}
		if cfg.Jobs.OperationsLayout != want {
			t.Fatalf("operations_layout %q = %q, want %q", in, cfg.Jobs.OperationsLayout, want)
		}
	}
}

func TestLoadFromPathsAdaptiveIOParams(t *testing.T) {
	file := filepath.Join(t.TempDir(), "config.toml")
	body := "[adaptive_io]\ninitial_workers = 3\nmax_workers = 7\nadapt_interval_ms = 900\n"
	if err := os.WriteFile(file, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := LoadFromPaths(Paths{ConfigFile: file})
	if err != nil {
		t.Fatalf("LoadFromPaths() error = %v", err)
	}
	if got, want := cfg.AdaptiveIO.Params(), (fswalk.Params{InitialWorkers: 3, MaxWorkers: 7, AdaptIntervalMS: 900}); got != want {
		t.Fatalf("Params() = %+v, want %+v", got, want)
	}
}

func TestFileIndexAutoScanDefaults(t *testing.T) {
	cfg := Default()
	if cfg.FileIndex.AutoScan || cfg.FileIndex.AutoScanMaxSize != 8<<30 {
		t.Fatalf("defaults = %v, %d", cfg.FileIndex.AutoScan, cfg.FileIndex.AutoScanMaxSize)
	}
}

func TestByteSizeUnmarshalText(t *testing.T) {
	for _, tc := range []struct {
		in      string
		want    ByteSize
		wantErr bool
	}{
		{"8GiB", 8 << 30, false},
		{"8 GiB", 8 << 30, false},
		{"512MiB", 512 << 20, false},
		{"8 GB", 8_000_000_000, false},
		{"1024", 1024, false},
		{"8G", 8 << 30, false},
		{"8 g", 8 << 30, false},
		{"512M", 512 << 20, false},
		{"0", 0, false},
		{"lots", 0, true},
		{"-5", 0, true},
		{"", 0, true},
		{"99999999 EiB", 0, true},
	} {
		var got ByteSize
		err := got.UnmarshalText([]byte(tc.in))
		if (err != nil) != tc.wantErr || got != tc.want {
			t.Errorf("UnmarshalText(%q) = %d, %v; want %d, err=%v", tc.in, got, err, tc.want, tc.wantErr)
		}
	}
}

func TestByteSizeMarshalRoundTrip(t *testing.T) {
	for _, tc := range []struct {
		in   ByteSize
		text string
	}{
		{8 << 30, "8GiB"},
		{512 << 20, "512MiB"},
		{1536 << 20, "1536MiB"},
		{1000, "1000B"},
		{0, "0B"},
		{1, "1B"},
	} {
		text, err := tc.in.MarshalText()
		if err != nil || string(text) != tc.text {
			t.Errorf("MarshalText(%d) = %q, %v; want %q", int64(tc.in), text, err, tc.text)
		}
		var back ByteSize
		if err := back.UnmarshalText(text); err != nil || back != tc.in {
			t.Errorf("round trip of %d via %q = %d, %v", int64(tc.in), text, int64(back), err)
		}
	}
}

func TestLoadRejectsInvalidAutoScanMaxSize(t *testing.T) {
	file := filepath.Join(t.TempDir(), "config.toml")
	if err := os.WriteFile(file, []byte("[fileindex]\nauto_scan_max_size = \"lots\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := LoadFromPaths(Paths{ConfigFile: file})
	if err == nil || !strings.Contains(err.Error(), "invalid size") {
		t.Fatalf("LoadFromPaths() error = %v, want invalid size", err)
	}
}

func TestFileIndexBrowserScanMaxDepth(t *testing.T) {
	cfg := Default()
	if cfg.FileIndex.BrowserScanMaxDepth != 3 || cfg.FileIndex.AutoDriftDepth() != 3 {
		t.Fatalf("default depth = %d (%d)", cfg.FileIndex.BrowserScanMaxDepth, cfg.FileIndex.AutoDriftDepth())
	}
	for in, want := range map[int]int{-1: 0, 0: -1, 5: 5} {
		if got := (FileIndexConfig{BrowserScanMaxDepth: in}).AutoDriftDepth(); got != want {
			t.Errorf("browser_scan_max_depth %d maps to %d, want %d", in, got, want)
		}
	}
	cfg.FileIndex.BrowserScanMaxDepth = -9
	_ = cfg.Validate()
	if cfg.FileIndex.BrowserScanMaxDepth != FileIndexBrowserScanMaxDepthUnlimited {
		t.Fatalf("value below -1 = %d, want it clamped to -1", cfg.FileIndex.BrowserScanMaxDepth)
	}
}

func TestPendingMarkerDelayMS(t *testing.T) {
	if got := Default().Panels.PendingMarkerDelayMS; got != DefaultPendingMarkerDelayMS {
		t.Fatalf("default PendingMarkerDelayMS = %d, want 800", got)
	}
	for v, want := range map[int]int{-5: DefaultPendingMarkerDelayMS, -2: DefaultPendingMarkerDelayMS, -1: -1, 0: 0, 250: 250} {
		cfg := Default()
		cfg.Panels.PendingMarkerDelayMS = v
		if err := cfg.Validate(); err != nil {
			t.Fatalf("Validate(%d): %v", v, err)
		}
		if cfg.Panels.PendingMarkerDelayMS != want {
			t.Fatalf("Validate(%d) -> %d, want %d", v, cfg.Panels.PendingMarkerDelayMS, want)
		}
	}
	if DefaultPendingMarkerDelayMS != 800 {
		t.Fatalf("DefaultPendingMarkerDelayMS = %d, want 800", DefaultPendingMarkerDelayMS)
	}
	// An absent key keeps the default; an explicit 0 is honoured.
	cfg, err := LoadFromPaths(Paths{ConfigFile: writeConfig(t, "[panels]\nshow_hidden = true\n")})
	if err != nil || cfg.Panels.PendingMarkerDelayMS != DefaultPendingMarkerDelayMS {
		t.Fatalf("absent key: delay=%d err=%v", cfg.Panels.PendingMarkerDelayMS, err)
	}
	cfg, err = LoadFromPaths(Paths{ConfigFile: writeConfig(t, "[panels]\npending_marker_delay_ms = 0\n")})
	if err != nil || cfg.Panels.PendingMarkerDelayMS != 0 {
		t.Fatalf("explicit 0: delay=%d err=%v", cfg.Panels.PendingMarkerDelayMS, err)
	}
	var buffer bytes.Buffer
	if err := EncodeDefaultStub(&buffer); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buffer.String(), "pending_marker_delay_ms = 800") {
		t.Fatal("default stub lacks pending_marker_delay_ms = 800")
	}
}

func TestTreeRestoreTimeoutMS(t *testing.T) {
	if got := Default().Panels.TreeRestoreTimeoutMS; got != 1500 || DefaultTreeRestoreTimeoutMS != 1500 {
		t.Fatalf("default TreeRestoreTimeoutMS = %d (const %d), want 1500", got, DefaultTreeRestoreTimeoutMS)
	}
	for v, want := range map[int]int{-3: DefaultTreeRestoreTimeoutMS, 0: DefaultTreeRestoreTimeoutMS, 1: 1, 250: 250, 9000: 9000} {
		cfg := Default()
		cfg.Panels.TreeRestoreTimeoutMS = v
		if err := cfg.Validate(); err != nil {
			t.Fatalf("Validate(%d): %v", v, err)
		}
		if cfg.Panels.TreeRestoreTimeoutMS != want {
			t.Fatalf("Validate(%d) -> %d, want %d", v, cfg.Panels.TreeRestoreTimeoutMS, want)
		}
	}
	cfg, err := LoadFromPaths(Paths{ConfigFile: writeConfig(t, "[panels]\ntree_restore_timeout_ms = 300\n")})
	if err != nil || cfg.Panels.TreeRestoreTimeoutMS != 300 {
		t.Fatalf("explicit value: got=%d err=%v", cfg.Panels.TreeRestoreTimeoutMS, err)
	}
	var buffer bytes.Buffer
	if err := EncodeDefaultStub(&buffer); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buffer.String(), "tree_restore_timeout_ms = 1500") {
		t.Fatal("default stub lacks tree_restore_timeout_ms = 1500")
	}
}
