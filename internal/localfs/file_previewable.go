package localfs

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/paranoidi/paras-commander/internal/archive"
)

// PreviewSniffBytes is how many leading bytes are read to decide if a file is previewable as text.
const PreviewSniffBytes = 32768

// ErrFilePreviewBinary indicates the file prefix looks binary (contains a NUL byte).
var ErrFilePreviewBinary = errors.New("not a text file")

// ErrFilePreviewIsDir indicates preview was requested for a directory.
var ErrFilePreviewIsDir = errors.New("is a directory")

// ErrFilePreviewImage indicates the path is an image extension eligible for sixel preview.
var ErrFilePreviewImage = errors.New("image file")

// ErrFilePreviewAudioVideo indicates the path is a video/audio extension eligible for media preview.
var ErrFilePreviewAudioVideo = errors.New("media file")

// ErrFilePreviewArchive indicates the path is a listable archive (tar/zip/rar/7z, not a
// single-stream compressor) eligible for a path-listing preview instead of a text/binary sniff.
var ErrFilePreviewArchive = errors.New("archive file")

// imageMagickExtensions lists image extensions Go's stdlib image package cannot decode
// natively. These route through ImageMagick conversion (see internal/preview/imagemagick.go)
// before the normal decode/fit/encode pipeline. Add an extension here to support it — no
// other pipeline change needed.
var imageMagickExtensions = map[string]bool{
	".psd": true,
}

// IsImageMagickPath reports whether path needs ImageMagick conversion before it can be
// decoded (see imageMagickExtensions).
func IsImageMagickPath(path string) bool {
	return imageMagickExtensions[strings.ToLower(filepath.Ext(path))]
}

// IsImagePath reports whether path has a supported image extension (case-insensitive).
// Single source of truth for image preview eligibility by name.
func IsImagePath(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".jpg", ".jpeg", ".png", ".gif", ".webp", ".bmp", ".tif", ".tiff":
		return true
	default:
		return IsImageMagickPath(path)
	}
}

// IsVideoPath reports whether path has a supported video extension (case-insensitive).
// Used for thumbnail generation / prefetch (audio is media but has no video thumbs).
func IsVideoPath(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".mkv", ".mp4", ".m4v", ".webm", ".avi", ".mov", ".mpg", ".mpeg", ".ts", ".ogv":
		return true
	default:
		return false
	}
}

// typeScriptSniffBytes is how much of a .ts file IsTypeScript reads: several 188-byte MPEG packets,
// the first of which hold padded tables.
const typeScriptSniffBytes = 1024

// MaybeTypeScript reports whether path is named .ts, which is TypeScript or an MPEG transport
// stream. The by-name checks here count it as video; IsTypeScript reads the file to tell.
func MaybeTypeScript(path string) bool { return strings.EqualFold(filepath.Ext(path), ".ts") }

// IsTypeScript reports whether path is a .ts file holding text (no NUL byte at its start) instead of
// video. It reads the file: not for the UI goroutine.
func IsTypeScript(path string) bool {
	if !MaybeTypeScript(path) {
		return false
	}
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer func() { _ = f.Close() }()
	buf := make([]byte, typeScriptSniffBytes)
	n, err := io.ReadFull(f, buf)
	if err != nil && err != io.EOF && err != io.ErrUnexpectedEOF {
		return false
	}
	return bytes.IndexByte(buf[:n], 0) < 0
}

// IsAudioVideoPath reports whether path has a supported video/audio extension (case-insensitive).
// Single source of truth for video/audio preview eligibility by name.
func IsAudioVideoPath(path string) bool {
	if IsVideoPath(path) {
		return true
	}
	switch strings.ToLower(filepath.Ext(path)) {
	case ".mp3", ".flac", ".ogg", ".opus", ".m4a", ".wav", ".aac":
		return true
	default:
		return false
	}
}

// CheckFilePreviewable returns nil if path is a non-directory regular file whose first
// PreviewSniffBytes bytes contain no NUL byte (the same heuristic git uses for binary
// detection). Non-UTF-8 text (e.g. legacy DOS/Windows codepages) is still previewable —
// internal/preview's decodeSource transcodes it via a Windows-1252 fallback at render time.
// Image paths return ErrFilePreviewImage without opening the file.
// Video/audio paths return ErrFilePreviewAudioVideo without opening the file, except .ts, which may
// be TypeScript (IsTypeScript).
// Listable archive paths return ErrFilePreviewArchive without opening the file.
func CheckFilePreviewable(path string) error {
	fi, err := os.Stat(path)
	if err != nil {
		return err
	}
	if fi.IsDir() {
		return ErrFilePreviewIsDir
	}
	if IsImagePath(path) {
		return ErrFilePreviewImage
	}
	if IsAudioVideoPath(path) && !IsTypeScript(path) {
		return ErrFilePreviewAudioVideo
	}
	if archive.ListableName(path) {
		return ErrFilePreviewArchive
	}
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	buf := make([]byte, PreviewSniffBytes)
	n, err := io.ReadFull(f, buf)
	if err != nil {
		if err != io.EOF && err != io.ErrUnexpectedEOF {
			return err
		}
	}
	buf = buf[:n]
	if bytes.IndexByte(buf, 0) >= 0 {
		return ErrFilePreviewBinary
	}
	return nil
}

// IsMediaPath reports whether path is an image or video/audio file: previewed through the
// terminal graphics path (sixel/Kitty) rather than as text, and gated by the slower media
// preview debounce. Single source of truth for that check.
func IsMediaPath(path string) bool {
	return IsImagePath(path) || IsAudioVideoPath(path)
}
