package prefetch

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"sync"
	"time"
)

// diskCache stores video thumb JPEGs under dir with a total size cap. Files appear by atomic rename,
// so reads take no lock: the UI goroutine never waits for a write or an eviction scan.
type diskCache struct {
	mu       sync.Mutex // one eviction at a time
	dir      string
	maxBytes int64
}

func newDiskCache(dir string, maxBytes int64) *diskCache {
	if maxBytes < 1 {
		maxBytes = 1
	}
	return &diskCache{dir: dir, maxBytes: maxBytes}
}

// cacheFileName matches the names videoDiskKey makes, plus .png: a grid file in the format no
// longer written, which only ever ages out. Eviction deletes nothing else, because the directory
// is configurable and may hold the user's own pictures.
var cacheFileName = regexp.MustCompile(`^[0-9a-f]{64}\.(jpg|png)$`)

// videoDiskKey names a grid after the video's content, not its path, so a moved or renamed video
// keeps its grid.
func videoDiskKey(fp fingerprint, maxEdge, cols, rows int) string {
	sum := sha256.Sum256([]byte(fmt.Sprintf("%x\x00%d\x00%d\x00%d", fp, maxEdge, cols, rows)))
	return hex.EncodeToString(sum[:]) + ".jpg"
}

func (d *diskCache) pathFor(key string) string {
	return filepath.Join(d.dir, key)
}

func (d *diskCache) get(key string) ([]byte, bool) {
	b, err := os.ReadFile(d.pathFor(key))
	if err != nil || len(b) == 0 {
		return nil, false
	}
	d.markUsed(key)
	return b, true
}

// markUsed marks key as just used, so eviction drops the least recently used file first.
func (d *diskCache) markUsed(key string) {
	now := time.Now()
	_ = os.Chtimes(d.pathFor(key), now, now)
}

// touch marks key as just used and returns its size; false when it is not cached.
func (d *diskCache) touch(key string) (int64, bool) {
	n, ok := d.size(key)
	if ok {
		d.markUsed(key)
	}
	return n, ok
}

func (d *diskCache) size(key string) (int64, bool) {
	info, err := os.Stat(d.pathFor(key))
	if err != nil || info.Size() == 0 {
		return 0, false
	}
	return info.Size(), true
}

// has reports whether key is present on disk without reading the file's contents, for callers
// (e.g. HasVideo) that only need an existence check.
func (d *diskCache) has(key string) bool {
	_, ok := d.size(key)
	return ok
}

func (d *diskCache) put(key string, data []byte) error {
	if len(data) == 0 {
		return nil
	}
	if err := writeCacheFile(d.pathFor(key), data); err != nil {
		return err
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	d.evictLocked(d.pathFor(key))
	return nil
}

// writeCacheFile writes path through a temporary file of a unique name: the preview, the
// pre-generation job and other pc processes may write the same file at once.
func writeCacheFile(path string, data []byte) error {
	dir, name := filepath.Split(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, name+".*.tmp")
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(f.Name(), path)
	}
	if err != nil {
		_ = os.Remove(f.Name())
	}
	return err
}

type diskFile struct {
	path string
	size int64
	mod  time.Time
}

// files lists the cache's own files and their total size.
func (d *diskCache) files() (files []diskFile, total int64) {
	entries, err := os.ReadDir(d.dir)
	if err != nil {
		return nil, 0
	}
	for _, e := range entries {
		if !e.Type().IsRegular() || !cacheFileName.MatchString(e.Name()) {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		files = append(files, diskFile{path: filepath.Join(d.dir, e.Name()), size: info.Size(), mod: info.ModTime()})
		total += info.Size()
	}
	return files, total
}

// evictLocked removes the least recently used files until the cache fits maxBytes. keep (the file
// just written) is never evicted: mtimes can tie within the filesystem's timestamp granularity.
func (d *diskCache) evictLocked(keep string) {
	files, total := d.files()
	if total <= d.maxBytes {
		return
	}
	sort.Slice(files, func(i, j int) bool {
		return files[i].mod.Before(files[j].mod)
	})
	for _, f := range files {
		if total <= d.maxBytes {
			break
		}
		if f.path == keep {
			continue
		}
		if err := os.Remove(f.path); err == nil {
			total -= f.size
		}
	}
}

// DefaultDir returns $XDG_CACHE_HOME/pc/video-thumbs (via os.UserCacheDir).
func DefaultDir() (string, error) {
	base, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "pc", "video-thumbs"), nil
}
