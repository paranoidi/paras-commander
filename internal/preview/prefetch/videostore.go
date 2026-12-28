package prefetch

import (
	"context"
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

// FileName is the name of the video's grid file in the cache directory.
func (s *VideoStore) FileName(path string, mtime, size int64) string {
	return videoDiskKey(path, mtime, size, s.cfg.VideoMaxEdgePx, s.cfg.VideoThumbCols, s.cfg.VideoThumbRows)
}

// Has reports whether the video's grid is cached.
func (s *VideoStore) Has(path string, mtime, size int64) bool {
	return s.disk.has(s.FileName(path, mtime, size))
}

// Touch marks the video's cached grid as just used, which evicts it last, and returns its size;
// false when it is not cached.
func (s *VideoStore) Touch(path string, mtime, size int64) (int64, bool) {
	return s.disk.touch(s.FileName(path, mtime, size))
}

// Generate builds the video's grid, stores it and returns its size.
func (s *VideoStore) Generate(ctx context.Context, path string, mtime, size int64) (int64, error) {
	b, err := previewrun.ProbeVideoThumbJPEG(ctx, path, s.cfg.VideoThumbCols, s.cfg.VideoThumbRows, s.cfg.VideoMaxEdgePx, s.cfg.VideoThumbWorkers, nil)
	if err != nil {
		return 0, err
	}
	return int64(len(b)), s.disk.put(s.FileName(path, mtime, size), b)
}
