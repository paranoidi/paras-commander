// Package videothumbs finds the videos below a set of paths and generates their thumbnail grids
// ahead of time, as a job, into the cache the previews read.
package videothumbs

import (
	"bytes"
	"cmp"
	"context"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/paranoidi/paras-commander/internal/diskusage"
	"github.com/paranoidi/paras-commander/internal/gitignore"
	"github.com/paranoidi/paras-commander/internal/localfs"
	"github.com/paranoidi/paras-commander/internal/preview/prefetch"
)

const (
	// notifyInterval is how often a running scan reports new counts.
	notifyInterval = 100 * time.Millisecond
	// saveInterval is how often a running scan saves the fingerprints it read, so that quitting pc
	// loses little of a long one.
	saveInterval = 30 * time.Second
	// fallbackGridBytes is the assumed size of a grid while the cache has none to average.
	fallbackGridBytes = 200 * 1024
)

type video struct {
	n           int // position in the walk
	path        string
	mtime, size int64
	grid        string // its grid's name in the cache, shared by copies of the video; "" if unreadable
}

// Counts is what a scan found so far.
type Counts struct {
	Done   bool
	Videos int
	Cached int
	// NewBytes estimates the size of the grids still to generate.
	NewBytes int64
	// CachedBytes and MaxBytes are the cache's size when the scan started and its cap.
	CachedBytes, MaxBytes int64
}

// Missing is the number of videos without a cached grid.
func (c Counts) Missing() int { return c.Videos - c.Cached }

// Options configures a scan.
type Options struct {
	// ShowHidden includes dot-entries and git-ignored ones.
	ShowHidden bool
	// Gitignore filters git-ignored entries when ShowHidden is off (nil: no filtering).
	Gitignore *gitignore.Cache
	// Notify is called from the scan's goroutines as counts change, and once when it is done.
	Notify func()
}

// Scan is a walk for videos running in the background. The job from Task takes over its result.
type Scan struct {
	store  *prefetch.VideoStore
	cancel context.CancelFunc
	done   chan struct{}
	avg    int64

	mu       sync.Mutex
	counts   Counts
	dir      string  // the directory being searched
	newGrids int     // grids to generate: copies of a video share one
	videos   []video // complete and in walk order once done is closed
	grids    map[string]struct{}

	lastNotify, lastSave time.Time
}

// StartScan starts walking roots (local directories or files). It follows no directory symlinks and
// stays on each root's file system.
func StartScan(ctx context.Context, store *prefetch.VideoStore, roots []string, opts Options) *Scan {
	ctx, cancel := context.WithCancel(ctx)
	s := &Scan{store: store, cancel: cancel, done: make(chan struct{}), grids: make(map[string]struct{}), lastSave: time.Now()}
	s.counts.MaxBytes = store.MaxBytes()
	go s.run(ctx, roots, opts)
	return s
}

// Cancel stops the scan.
func (s *Scan) Cancel() { s.cancel() }

// Counts returns what the scan found so far.
func (s *Scan) Counts() Counts {
	s.mu.Lock()
	defer s.mu.Unlock()
	c := s.counts
	c.NewBytes = int64(s.newGrids) * s.avg
	return c
}

func (s *Scan) run(ctx context.Context, roots []string, opts Options) {
	defer s.cancel()
	total, avg := s.store.Usage()
	if avg == 0 {
		avg = fallbackGridBytes
	}
	s.mu.Lock()
	s.counts.CachedBytes, s.avg = total, avg
	s.mu.Unlock()

	type job struct {
		n    int
		path string
	}
	// Unbuffered, so the directory reported as being searched is the one the videos counted are in.
	found := make(chan job)
	var wg sync.WaitGroup
	for range s.store.Workers() {
		wg.Go(func() {
			for j := range found {
				if v, ok := openVideo(j.path); ok && ctx.Err() == nil {
					v.n = j.n
					s.add(v, opts.Notify)
				}
			}
		})
	}

	seen := make(map[string]struct{})
	enter := func(dir string) {
		s.mu.Lock()
		s.dir = dir
		s.mu.Unlock()
	}
	for _, root := range roots {
		walkVideos(ctx, root, opts, enter, func(path string) {
			if _, dup := seen[path]; dup {
				return
			}
			select {
			case found <- job{len(seen), path}:
				seen[path] = struct{}{}
			case <-ctx.Done():
			}
		})
	}
	close(found)
	wg.Wait()
	slices.SortFunc(s.videos, func(a, b video) int { return cmp.Compare(a.n, b.n) })
	searched := roots
	if ctx.Err() != nil {
		searched = nil
	}
	_ = s.store.SaveFingerprints(searched) // only costs reading the videos again
	s.store.ReleaseFingerprints()
	s.grids = nil
	s.mu.Lock()
	s.counts.Done = true
	s.mu.Unlock()
	close(s.done)
	if opts.Notify != nil && ctx.Err() == nil {
		opts.Notify()
	}
}

// add counts v and looks its grid up, which may read the video. The scan's workers call it.
func (s *Scan) add(v video, notify func()) {
	v.grid = s.store.FileName(v.path, v.mtime, v.size)
	cached := s.store.Has(v.grid)
	now := time.Now()

	s.mu.Lock()
	_, copied := s.grids[v.grid]
	if v.grid != "" {
		s.grids[v.grid] = struct{}{}
	}
	s.videos = append(s.videos, v)
	s.counts.Videos++
	if cached {
		s.counts.Cached++
	} else if !copied {
		s.newGrids++
	}
	notifyDue := notify != nil && now.Sub(s.lastNotify) >= notifyInterval
	if notifyDue {
		s.lastNotify = now
	}
	saveDue := now.Sub(s.lastSave) >= saveInterval
	if saveDue {
		s.lastSave = now
	}
	s.mu.Unlock()

	if notifyDue {
		notify()
	}
	if saveDue {
		_ = s.store.SaveFingerprints(nil) // tried again later
	}
}

// walkVideos calls enter for every directory it searches and found for every file named like a
// video at or below root. Unreadable entries are skipped.
func walkVideos(ctx context.Context, root string, opts Options, enter func(dir string), found func(path string)) {
	fi, err := os.Stat(root)
	if err != nil {
		return
	}
	if !fi.IsDir() {
		if localfs.IsVideoPath(root) {
			found(root)
		}
		return
	}
	list := localfs.ListOptions{ShowHidden: opts.ShowHidden}
	list.Gitignore, _ = localfs.MatcherForListing(opts.ShowHidden, opts.Gitignore, root)
	rootDev, haveDev := diskusage.PathDevice(root)
	// The trailing separator makes the walk enter a root that is a symlink to a directory.
	walkRoot := strings.TrimSuffix(root, string(filepath.Separator)) + string(filepath.Separator)
	_ = filepath.WalkDir(walkRoot, func(path string, d fs.DirEntry, err error) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if path == walkRoot {
			enter(root)
			return nil
		}
		if err != nil {
			return nil // an unreadable directory: carry on with the others
		}
		if !d.IsDir() && !localfs.IsVideoPath(path) {
			return nil // before EntryVisible, whose gitignore matching costs more
		}
		if !localfs.EntryVisible(d.Name(), filepath.Dir(path), d.IsDir(), list) {
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			if dev, ok := diskusage.PathDevice(path); haveDev && ok && dev != rootDev {
				return fs.SkipDir
			}
			enter(path)
			return nil
		}
		found(path)
		return nil
	})
}

// openVideo returns the file at path, which is named like a video; false when it is not one.
func openVideo(path string) (video, bool) {
	fi, err := os.Stat(path)
	if err != nil || !fi.Mode().IsRegular() || fi.Size() == 0 {
		return video{}, false
	}
	if strings.EqualFold(filepath.Ext(path), ".ts") && isText(path) {
		return video{}, false // TypeScript, not an MPEG transport stream
	}
	return video{path: path, mtime: fi.ModTime().UnixNano(), size: fi.Size()}, true
}

// isText reports whether the start of the file has no NUL byte.
func isText(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer func() { _ = f.Close() }()
	buf := make([]byte, 1024)
	n, _ := io.ReadFull(f, buf)
	return bytes.IndexByte(buf[:n], 0) < 0
}
