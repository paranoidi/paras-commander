package prefetch

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/paranoidi/paras-commander/internal/config"
	"github.com/paranoidi/paras-commander/internal/localfs"
	previewrun "github.com/paranoidi/paras-commander/internal/preview"
	"github.com/paranoidi/paras-commander/internal/ui/previewpanel"
)

// TestPrefetchedVideoPreviewNeedsNoWork pins that prefetch warms exactly what the preview asks
// for: afterwards a preview runs without ffprobe or ffmpeg and encodes nothing new. The video is
// reached through a symlink, whose listing entry must resolve to the target's cache keys.
func TestPrefetchedVideoPreviewNeedsNoWork(t *testing.T) {
	for _, tool := range []string{"ffmpeg", "ffprobe"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skip(tool + " not on PATH")
		}
	}
	dir := t.TempDir()
	clip := filepath.Join(dir, "harbor.mp4")
	if out, err := exec.Command("ffmpeg", "-f", "lavfi", "-i", "testsrc=duration=3:size=160x120:rate=10", "-y", clip).CombinedOutput(); err != nil {
		t.Fatalf("ffmpeg generate: %v\n%s", err, out)
	}
	link := filepath.Join(dir, "lantern.mp4")
	if err := os.Symlink(clip, link); err != nil {
		t.Fatal(err)
	}
	fi, err := os.Lstat(link)
	if err != nil {
		t.Fatal(err)
	}
	ent := localfs.Entry{Name: "lantern.mp4", Path: link, Size: fi.Size(), Mode: fi.Mode(), ModifiedAt: fi.ModTime()}

	for _, metadata := range []bool{true, false} {
		cfg := config.PreviewConfig{Images: true, VideoThumbCols: 2, VideoThumbRows: 2, VideoMetadata: metadata}
		proto := previewpanel.ImageProtocolKitty
		c := NewCache(1<<24, 0, 1<<24, "")
		e := &Engine{cache: c, ctx: context.Background(), cfg: Config{
			VideoMaxEdgePx: previewrun.EffectiveVideoThumbMaxEdge(cfg, proto, true),
			VideoThumbCols: 2, VideoThumbRows: 2, VideoThumbWorkers: 2, VideoMetadata: metadata,
		}}
		box := &RenderBox{Proto: proto, UnicodePlaceholder: true, InTmux: true, MaxPxW: 200, MaxPxH: 400, TextWidth: 20, CellPxH: 20}
		e.renderBox = box
		if e.IsEntryWarm(ent, box) {
			t.Fatal("video warm before prefetch")
		}
		e.runJob(Item{Path: link, Kind: KindVideo, NeedStat: metaNeedsLiveStat(ent)})
		if !e.IsEntryWarm(ent, box) {
			t.Fatal("video not warm after prefetch")
		}

		t.Run("preview", func(t *testing.T) {
			t.Setenv("PATH", t.TempDir())
			res := previewrun.Run(context.Background(), previewrun.Request{
				Path: link, Media: true, Preview: cfg, Cache: c,
				ImageProtocol: proto, ImageUnicodePlaceholder: true, ImageInTmux: true,
				ImageMaxPxW: 200, ImageMaxPxH: 400, ImageCellPxH: 20, TextWidth: 20,
			})
			if res.ErrorMsg != "" || res.ImagePayload == "" {
				t.Fatalf("metadata=%v: ErrorMsg %q, payload %d bytes; want a cached image", metadata, res.ErrorMsg, len(res.ImagePayload))
			}
			if n := c.render.order.Len(); n != 1 {
				t.Fatalf("metadata=%v: %d render payloads cached, want the prefetched one reused", metadata, n)
			}
		})
	}
}

// TestPrefetchSettlesTypeScript pins that a .ts file holding text counts as done, so it is not
// queued again, and never reaches ffprobe.
func TestPrefetchSettlesTypeScript(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	path := filepath.Join(t.TempDir(), "lantern.ts")
	if err := os.WriteFile(path, []byte("export const a = 1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	fi, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	mtime, size := fi.ModTime().UnixNano(), fi.Size()
	c := NewCache(1<<20, 0, 1<<20, "")
	e := &Engine{cache: c, ctx: context.Background(), cfg: Config{VideoMaxEdgePx: 128, VideoThumbCols: 2, VideoThumbRows: 2, VideoThumbWorkers: 1}}
	e.runJob(Item{Path: path, Kind: KindVideo, Mtime: mtime, Size: size})
	if err, _ := c.failedErr(videoKey(path, mtime, size, 128, 2, 2)); err != errTypeScript {
		t.Fatalf("recorded error = %v, want errTypeScript", err)
	}
}
