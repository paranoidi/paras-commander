package preview

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"strings"

	"github.com/mattn/go-sixel"
	"github.com/paranoidi/paras-commander/internal/config"
	"github.com/paranoidi/paras-commander/internal/localfs"
	"github.com/paranoidi/paras-commander/internal/ui/previewpanel"
	xdraw "golang.org/x/image/draw"

	_ "image/gif"  // register GIF decoder (first frame)
	_ "image/jpeg" // register JPEG decoder
	_ "image/png"  // register PNG decoder

	_ "golang.org/x/image/bmp"  // register BMP decoder
	_ "golang.org/x/image/tiff" // register TIFF decoder
	_ "golang.org/x/image/webp" // register WebP decoder
)

const kittyChunkSize = 4096

// errRenderTmuxTooLarge is the sentinel error runImageCtx's fitAndEncode closure returns through
// Cache.LoadRender's (payload, w, h, err) shape when the sixel payload still doesn't fit tmux's
// input buffer after shrinkSixelForTmux's retry loop gives up.
var errRenderTmuxTooLarge = fmt.Errorf("render payload too large for tmux")

func runImageCtx(ctx context.Context, req Request) Result {
	fi, err := os.Stat(req.Path)
	if err != nil {
		return Result{ErrorMsg: err.Error()}
	}
	maxEdge := EffectiveStillMaxEdge(req.Preview, req.ImageProtocol, req.ImageInTmux)

	magickSource := localfs.IsImageMagickPath(req.Path)

	var cfg image.Config
	var format string
	if magickSource {
		// No cheap way to get dimensions without a full ImageMagick decode, so the
		// too-large pre-check below is skipped for these formats; the caption is
		// filled in once the full decode (with its own errImageTooLarge guard) runs.
		format = strings.ToUpper(strings.TrimPrefix(filepath.Ext(req.Path), "."))
	} else {
		f, err := os.Open(req.Path)
		if err != nil {
			return Result{ErrorMsg: err.Error()}
		}
		cfg, format, err = image.DecodeConfig(f)
		_ = f.Close()
		if err != nil {
			return Result{ErrorMsg: err.Error()}
		}
	}
	// captionOrBase renders the metadata caption at the configured level, but never fully
	// suppresses it for the text-only paths below (too large / images off / no protocol),
	// where the caption is the only thing the pane has left to show: level "off" still shows
	// the base "FORMAT image / W × H px / size" line there.
	captionOrBase := func() string {
		return ImageCaption(req.Path, format, cfg.Width, cfg.Height, fi.Size(), boostedMetadataLevel(req.Preview.ImageMetadata))
	}

	meta := captionOrBase()
	metaResult := Result{
		Source:       previewpanel.SourceExternalANSI,
		CombinedText: meta,
	}

	if !magickSource {
		pixels := int64(cfg.Width) * int64(cfg.Height)
		maxPixels := int64(config.DefaultPreviewImageMaxDecodeMegapixels) * 1_000_000
		if pixels > maxPixels {
			metaResult.CombinedText = meta + " / too large"
			return metaResult
		}
	}
	if !req.Preview.Images || req.ImageMaxPxW < 1 || req.ImageMaxPxH < 1 ||
		req.ImageProtocol == previewpanel.ImageProtocolNone {
		return metaResult
	}

	load := func(ctx context.Context) ([]byte, string, error) {
		return DecodeStillMaxEdgePNG(ctx, req.Path, maxEdge, req.Preview.ImageMetadata)
	}
	var pngBytes []byte
	if req.Cache != nil {
		pngBytes, meta, err = req.Cache.LoadStill(ctx, req.Path, fi.ModTime().UnixNano(), fi.Size(), maxEdge, load)
	} else {
		pngBytes, meta, err = load(ctx)
	}
	if err != nil {
		if err == errImageTooLarge {
			metaResult.CombinedText = meta
			return metaResult
		}
		return Result{ErrorMsg: err.Error()}
	}
	// meta may legitimately be "" here (image_metadata = "off"): DecodeStillMaxEdgePNG uses the
	// raw configured level, unlike captionOrBase above, so a successfully rendered image shows
	// no caption at all at that level — see ImageCaption's doc comment.
	metaResult.CombinedText = meta

	cellH := req.ImageCellPxH
	if cellH < 1 {
		cellH = 20
	}
	budgetH := ImageRenderBudgetPxH(req.ImageMaxPxH, cellH, req.TextWidth, meta)
	if meta != "" && budgetH < cellH {
		// The caption alone eats the whole pane: show text only, no room left for the image.
		return metaResult
	}

	payload, pxW, pxH, err := renderThroughCache(ctx, req, fi, pngBytes, budgetH)
	if err != nil {
		if err == errRenderTmuxTooLarge {
			// No image will be shown after all: fall back to at-least-basic, like the other
			// text-only paths above.
			metaResult.CombinedText = captionOrBase() + " / too large for tmux"
		}
		return metaResult
	}
	return Result{
		Source:                   previewpanel.SourceExternalANSI,
		CombinedText:             meta,
		ImagePayload:             string(payload),
		ImagePxW:                 pxW,
		ImagePxH:                 pxH,
		ImageProtocol:            req.ImageProtocol,
		ImageUnicodePlaceholder:  req.ImageUnicodePlaceholder,
		ImageInTmux:              req.ImageInTmux,
		ImageCapabilityUncertain: req.ImageCapabilityUncertain,
		ImageFirst:               true,
	}
}

// renderThroughCache is EncodeRenderPayload of raster for req's pixel box, budgetH high. That is the
// expensive part (decode, cell-fit resize, protocol encode and the tmux sixel shrink-retry loop), so
// it goes through req.Cache, when there is one, keyed on the exact box.
func renderThroughCache(ctx context.Context, req Request, fi os.FileInfo, raster []byte, budgetH int) (payload []byte, w, h int, err error) {
	encode := func(context.Context) ([]byte, int, int, error) {
		return EncodeRenderPayload(raster, req.ImageMaxPxW, budgetH, req.ImageProtocol, req.ImageUnicodePlaceholder, req.ImageInTmux)
	}
	if req.Cache == nil {
		return encode(ctx)
	}
	return req.Cache.LoadRender(ctx, req.Path, fi.ModTime().UnixNano(), fi.Size(),
		req.ImageProtocol, req.ImageUnicodePlaceholder, req.ImageInTmux, req.ImageMaxPxW, budgetH, encode)
}

// EncodeRenderPayload runs the cell-fit resize + protocol encode used for both the foreground
// render path and prefetch's eager render-cache warming: bilinear-fit an already-decoded maxEdge
// PNG to the exact target pixel box, protocol-encode it (Kitty/Sixel), and — for Sixel under tmux
// — shrink-retry until the payload fits tmux's hardcoded input buffer limit.
func EncodeRenderPayload(pngBytes []byte, maxPxW, maxPxH int, proto previewpanel.ImageProtocol, unicodePlaceholder, inTmux bool) ([]byte, int, int, error) {
	img, err := DecodeRasterBytes(pngBytes)
	if err != nil {
		return nil, 0, 0, err
	}
	scaled := fitImage(img, maxPxW, maxPxH)
	bounds := scaled.Bounds()
	p, err := encodeImagePayload(scaled, proto, unicodePlaceholder, inTmux)
	if err != nil || p == "" {
		return nil, 0, 0, fmt.Errorf("empty render payload")
	}
	if proto == previewpanel.ImageProtocolSixel && inTmux &&
		len(p) >= config.DefaultPreviewTmuxSixelMaxBytes {
		// tmux (through 3.5a) silently discards a single escape sequence beyond its hardcoded
		// input buffer rather than forwarding it — sending this would show as the image
		// flickering and vanishing rather than a clean, if lower-quality, preview. Retry at
		// progressively smaller sizes before giving up.
		if shrunk, shrunkBounds, ok := shrinkSixelForTmux(img, bounds.Dx(), bounds.Dy(),
			config.DefaultPreviewTmuxSixelMaxBytes, config.PreviewImageMaxEdgePxMin, unicodePlaceholder); ok {
			p, bounds = shrunk, shrunkBounds
		} else {
			return nil, 0, 0, errRenderTmuxTooLarge
		}
	}
	return []byte(p), bounds.Dx(), bounds.Dy(), nil
}

func encodeImagePayload(img image.Image, proto previewpanel.ImageProtocol, unicodePlaceholder, inTmux bool) (string, error) {
	switch proto {
	case previewpanel.ImageProtocolKitty:
		return encodeKittyAPC(img, unicodePlaceholder)
	case previewpanel.ImageProtocolSixel:
		var buf bytes.Buffer
		enc := sixel.NewEncoder(&buf)
		if inTmux {
			// See config.DefaultPreviewTmuxSixelColors: a smaller palette compresses far
			// better under sixel's run-length encoding, keeping the payload under tmux's
			// (pre-3.6) hardcoded input buffer limit for typical previews.
			enc.Colors = config.DefaultPreviewTmuxSixelColors
		}
		if err := enc.Encode(img); err != nil {
			return "", err
		}
		return buf.String(), nil
	case previewpanel.ImageProtocolUeberzug:
		return writeUeberzugPNG(img)
	default:
		return "", fmt.Errorf("unsupported image protocol %d", proto)
	}
}

// ueberzugDir is this process's directory of PNGs handed to ueberzugpp by path.
var ueberzugDir = filepath.Join(os.TempDir(), fmt.Sprintf("pc-ueberzug-%d", os.Getpid()))

// writeUeberzugPNG stores img as a content-addressed PNG in ueberzugDir and returns its path,
// which is the Überzug++ payload.
func writeUeberzugPNG(img image.Image) (string, error) {
	var buf bytes.Buffer
	if err := encodePNG(&buf, img); err != nil {
		return "", err
	}
	if err := os.MkdirAll(ueberzugDir, 0o700); err != nil {
		return "", err
	}
	sum := sha256.Sum256(buf.Bytes())
	path := filepath.Join(ueberzugDir, hex.EncodeToString(sum[:])+".png")
	if _, err := os.Stat(path); err == nil {
		return path, nil
	}
	return path, os.WriteFile(path, buf.Bytes(), 0o600)
}

// RemoveUeberzugFiles deletes the PNGs written for Überzug++ (call at exit).
func RemoveUeberzugFiles() {
	_ = os.RemoveAll(ueberzugDir)
}

// shrinkSixelForTmux re-fits and re-encodes img at progressively smaller sizes (0.75x per
// round) until the sixel payload fits under maxBytes or the next round would shrink an edge
// to minEdge or below, whichever comes first. ok is false if no size under minEdge fits.
func shrinkSixelForTmux(img image.Image, w, h, maxBytes, minEdge int, unicodePlaceholder bool) (payload string, bounds image.Rectangle, ok bool) {
	for {
		nw, nh := int(float64(w)*0.75), int(float64(h)*0.75)
		if nw <= minEdge || nh <= minEdge {
			return "", image.Rectangle{}, false
		}
		w, h = nw, nh
		scaled := fitImage(img, w, h)
		p, err := encodeImagePayload(scaled, previewpanel.ImageProtocolSixel, unicodePlaceholder, true)
		if err != nil {
			return "", image.Rectangle{}, false
		}
		if len(p) < maxBytes {
			return p, scaled.Bounds(), true
		}
	}
}

// encodeKittyAPC builds a chunked Kitty graphics transmit sequence (f=100 PNG). With
// unicodePlaceholder, the first chunk requests Unicode-placeholder display (U=1) instead of
// the terminal's own cursor-relative auto-display (C=1) — see
// internal/ui/previewpanel/unicode_placeholder.go for why (tmux compatibility) and how the
// placeholder cells that reference this transmitted data get drawn.
func encodeKittyAPC(img image.Image, unicodePlaceholder bool) (string, error) {
	var pngBuf bytes.Buffer
	if err := encodePNG(&pngBuf, img); err != nil {
		return "", err
	}
	encoded := base64.StdEncoding.EncodeToString(pngBuf.Bytes())
	firstChunkParams := fmt.Sprintf("a=T,f=100,i=%d,C=1", previewpanel.KittyGraphicsImageID)
	if unicodePlaceholder {
		tmuxPassthrough.ensure(os.Getenv)
		firstChunkParams = fmt.Sprintf("a=T,f=100,i=%d,U=1,q=2",
			previewpanel.KittyPlaceholderImageID(pngBuf.Bytes()))
	}
	var out strings.Builder
	first := true
	for len(encoded) > 0 {
		n := kittyChunkSize
		if n > len(encoded) {
			n = len(encoded)
		}
		chunk := encoded[:n]
		encoded = encoded[n:]
		more := 1
		if len(encoded) == 0 {
			more = 0
		}
		if first {
			fmt.Fprintf(&out, "\x1b_G%s,m=%d;%s\x1b\\", firstChunkParams, more, chunk)
			first = false
		} else {
			fmt.Fprintf(&out, "\x1b_Gm=%d;%s\x1b\\", more, chunk)
		}
	}
	return out.String(), nil
}

func formatImageMeta(format string, w, h int, size int64) string {
	name := strings.ToUpper(strings.TrimSpace(format))
	if name == "" {
		name = "IMAGE"
	}
	return fmt.Sprintf("%s image / %d × %d px / %s", name, w, h, formatImageBytes(size))
}

func formatImageBytes(n int64) string {
	if n < 0 {
		n = 0
	}
	const (
		kb = 1000
		mb = 1000 * kb
		gb = 1000 * mb
	)
	switch {
	case n < kb:
		return fmt.Sprintf("%d B", n)
	case n < mb:
		return fmt.Sprintf("%.1f KB", float64(n)/float64(kb))
	case n < gb:
		return fmt.Sprintf("%.1f MB", float64(n)/float64(mb))
	default:
		return fmt.Sprintf("%.1f GB", float64(n)/float64(gb))
	}
}

// fitImage scales src down to fit maxW×maxH, preserving aspect ratio. Never upscales.
func fitImage(src image.Image, maxW, maxH int) image.Image {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	if w < 1 || h < 1 || maxW < 1 || maxH < 1 {
		return src
	}
	if w <= maxW && h <= maxH {
		return src
	}
	scale := float64(maxW) / float64(w)
	if s := float64(maxH) / float64(h); s < scale {
		scale = s
	}
	nw := int(float64(w) * scale)
	nh := int(float64(h) * scale)
	if nw < 1 {
		nw = 1
	}
	if nh < 1 {
		nh = 1
	}
	dst := image.NewRGBA(image.Rect(0, 0, nw, nh))
	xdraw.ApproxBiLinear.Scale(dst, dst.Bounds(), src, b, xdraw.Src, nil)
	return dst
}
