package preview

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/paranoidi/paras-commander/internal/config"
	"github.com/paranoidi/paras-commander/internal/ui/previewpanel"
)

func TestExtractFramePNGAndMediaThumbs(t *testing.T) {
	t.Parallel()
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg not on PATH")
	}
	if _, err := exec.LookPath("ffprobe"); err != nil {
		t.Skip("ffprobe not on PATH")
	}
	dir := t.TempDir()
	clip := filepath.Join(dir, "clip.mp4")
	cmd := exec.Command("ffmpeg", "-f", "lavfi", "-i", "testsrc=duration=3:size=160x120:rate=10", "-y", clip)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("ffmpeg generate: %v\n%s", err, out)
	}
	img, err := extractFramePNG(context.Background(), clip, 1.0, 0, 0)
	if err != nil {
		t.Fatalf("extractFramePNG: %v", err)
	}
	if img.Bounds().Dx() < 1 {
		t.Fatal("empty image")
	}

	req := Request{
		Path:          clip,
		Preview:       config.PreviewConfig{Images: true, VideoThumbCols: 2, VideoThumbRows: 2, VideoMetadata: true},
		Media:         true,
		ImageMaxPxW:   200,
		ImageMaxPxH:   400,
		ImageCellPxH:  20,
		ImageProtocol: previewpanel.ImageProtocolSixel,
	}
	meta, work := RunMediaMeta(context.Background(), req)
	if meta.ErrorMsg != "" {
		t.Fatalf("RunMediaMeta: %s", meta.ErrorMsg)
	}
	if work == nil {
		t.Fatal("want thumb work")
	}
	if meta.CombinedText == "" {
		t.Fatal("empty meta")
	}
	var progress [][2]int
	res := RunMediaThumbs(context.Background(), req, work, func(done, total int) {
		progress = append(progress, [2]int{done, total})
	})
	if res.ErrorMsg != "" {
		t.Fatalf("RunMediaThumbs: %s", res.ErrorMsg)
	}
	if res.ImagePayload == "" {
		t.Fatal("want ImagePayload")
	}
	if !res.ImageFirst {
		t.Fatal("want ImageFirst (grid, then metadata below)")
	}
	wantFrames := req.Preview.VideoThumbCols * req.Preview.VideoThumbRows
	wantSteps := wantFrames + 1 // +1 for the final compositing step
	if len(progress) != wantSteps {
		t.Fatalf("onProgress called %d times, want %d", len(progress), wantSteps)
	}
	for i, p := range progress {
		if p[0] != i+1 || p[1] != wantSteps {
			t.Fatalf("onProgress call %d = %v, want (%d, %d)", i, p, i+1, wantSteps)
		}
	}
	_ = os.Remove(clip)
}

// Each case overflows maxFFmpegFramePNGBytes unless frames are extracted as 8-bit (first) or at
// tile rather than grid size (second).
func TestVideoThumbGridStaysUnderFrameCap(t *testing.T) {
	t.Parallel()
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg not on PATH")
	}
	for _, tc := range []struct {
		name, source, pixFmt string
		grid, wantW, wantH   int
	}{
		{"10-bit", "testsrc2=s=1920x1080:d=1:r=10,noise=alls=12:allf=t", "yuv420p10le", 1, 2048, 1152},
		{"noisy square", "testsrc2=s=2048x2048:d=1:r=10,noise=alls=100:allf=t", "yuv444p", 2, 2048, 2048},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			clip := filepath.Join(t.TempDir(), "clip.mkv")
			cmd := exec.Command("ffmpeg", "-f", "lavfi", "-i", tc.source, "-pix_fmt", tc.pixFmt, "-c:v", "ffv1", "-y", clip)
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("ffmpeg generate: %v\n%s", err, out)
			}
			b, err := BuildVideoThumbMaxEdgeJPEG(context.Background(), clip, 1, tc.grid, tc.grid, 2048, 2, nil)
			if err != nil {
				t.Fatalf("BuildVideoThumbMaxEdgeJPEG: %v", err)
			}
			img, err := DecodeRasterBytes(b)
			if err != nil {
				t.Fatal(err)
			}
			if got := img.Bounds(); got.Dx() != tc.wantW || got.Dy() != tc.wantH {
				t.Fatalf("grid = %dx%d, want %dx%d", got.Dx(), got.Dy(), tc.wantW, tc.wantH)
			}
		})
	}
}
