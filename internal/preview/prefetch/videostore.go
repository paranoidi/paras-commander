package prefetch

import (
	"context"
	"errors"
	"path/filepath"

	previewrun "github.com/paranoidi/paras-commander/internal/preview"
)

// VideoStore generates video thumbnail grids straight into the on-disk cache the previews read,
// without going through an Engine's memory cache: a job over thousands of videos would push out
// everything the previews keep there.
type VideoStore struct {
	disk *diskCache
	cfg  Config
}

// NewVideoStore returns the store for the cache an Engine with cfg uses.
func NewVideoStore(cfg Config) *VideoStore {
	cfg = cfg.withDefaults()
	return &VideoStore{disk: newDiskCache(cfg.DiskDir, int64(cfg.VideoDiskMaxMB)*1024*1024), cfg: cfg}
}

// MaxBytes is the cache's size cap.
func (s *VideoStore) MaxBytes() int64 { return s.disk.maxBytes }

// Workers is how many videos to generate at once: as many as an Engine prefetches.
func (s *VideoStore) Workers() int { return s.cfg.Workers }

// Usage returns the cache's size on disk and the average size of its grids (0 when it has none).
func (s *VideoStore) Usage() (total, avgGrid int64) {
	files, total := s.disk.files()
	var n, sum int64
	for _, f := range files {
		if filepath.Ext(f.path) == ".jpg" {
			n++
			sum += f.size
		}
	}
	if n > 0 {
		avgGrid = sum / n
	}
	return total, avgGrid
}

// FileName is the name of the video's grid file in the cache directory, the same for every copy of
// the video. It may read the video; "" when that fails.
func (s *VideoStore) FileName(path string, mtime, size int64) string {
	fp, ok := fingerprints.resolve(fingerprintKey{path, mtime, size}, true)
	if !ok {
		return ""
	}
	return videoDiskKey(fp, s.cfg.VideoMaxEdgePx, s.cfg.VideoThumbCols, s.cfg.VideoThumbRows)
}

// Has reports whether the grid called name (from FileName) is cached.
func (s *VideoStore) Has(name string) bool {
	return name != "" && s.disk.has(name)
}

// Touch marks the grid called name as just used, which evicts it last, and returns its size; false
// when it is not cached.
func (s *VideoStore) Touch(name string) (int64, bool) {
	if name == "" {
		return 0, false
	}
	return s.disk.touch(name)
}

// Generate builds the grid of the video at path, stores it as name and returns its size.
func (s *VideoStore) Generate(ctx context.Context, path, name string) (int64, error) {
	raw, _, err := previewrun.ProbeMedia(ctx, path)
	if err != nil {
		return 0, err
	}
	b, err := previewrun.VideoThumbJPEG(ctx, path, raw, s.cfg.VideoThumbCols, s.cfg.VideoThumbRows, s.cfg.VideoMaxEdgePx, s.cfg.VideoThumbWorkers, nil)
	if err != nil {
		return 0, err
	}
	if name == "" {
		return 0, errors.New("the video could not be read when it was scanned")
	}
	return int64(len(b)), s.disk.put(name, b)
}
