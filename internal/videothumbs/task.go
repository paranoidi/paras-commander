package videothumbs

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/paranoidi/paras-commander/internal/jobs"
	"github.com/paranoidi/paras-commander/internal/ops"
	"github.com/paranoidi/paras-commander/internal/preview"
	"github.com/paranoidi/paras-commander/internal/preview/prefetch"
	"github.com/paranoidi/paras-commander/internal/workpool"
)

// Task returns the job, named title, that generates the missing grids of the scan's videos, several
// at once (VideoStore.Workers) and at low priority. A scan that is still running is the job's first step.
// Copies of a video share a grid, which is generated once.
// Every video gets an Operations row; one that fails also gets a warning with the tool's output,
// and does not fail the job.
// The job stops with an error once the grids of its videos fill the cache, because every further
// one would evict one of them.
func (s *Scan) Task(title string) *jobs.Task {
	s.mu.Lock()
	s.notify = nil // the job reports the scan's progress itself
	s.mu.Unlock()
	return &jobs.Task{
		Title: title,
		Lease: "video-thumbs",
		Steps: []string{"Find videos", "Generate thumbnails"},
		Run:   s.generate,
	}
}

func (s *Scan) generate(ctx context.Context, r jobs.TaskReporter) error {
	defer s.cancel()
	if err := s.wait(ctx, r); err != nil {
		return err
	}
	ctx = preview.WithLowPriority(ctx)

	videos := s.videos
	s.videos = nil // a finished job stays listed: do not keep the scan's result with it

	// Mark the grids already cached as used before generating, so making room evicts others first.
	var missing []video
	var kept, largest int64          // bytes of this scan's grids in the cache, and its largest grid
	first := make(map[string]string) // grid -> the first video that has it
	for _, v := range videos {
		if orig, dup := first[v.grid]; dup {
			r.RecordItem(v.path, ops.ItemSkipped, "same video as "+orig)
			continue
		}
		if v.grid != "" {
			first[v.grid] = v.path
		}
		if n, ok := s.store.Touch(v.grid); ok {
			kept += n
			largest = max(largest, n)
			r.RecordItem(v.path, ops.ItemSkipped, "already cached")
		} else {
			missing = append(missing, v)
		}
	}
	g := &generation{
		store: s.store, r: r, kept: kept, largest: largest,
		p: jobs.TaskProgress{Step: 1, TotalFiles: len(videos), DoneFiles: len(videos) - len(missing)},
	}
	r.Progress(g.p)
	pool := workpool.New(s.store.Workers())
	var wg sync.WaitGroup
	var full bool
	for _, v := range missing {
		if pool.Acquire(ctx) != nil {
			break
		}
		if full = !g.start(v); full {
			break
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			defer pool.Release()
			// A preview may have made the grid since the job started.
			n, ok := s.store.Touch(v.grid)
			var err error
			if !ok {
				n, err = s.store.Generate(ctx, v.path, v.grid)
			}
			if ctx.Err() == nil {
				g.finish(v, n, err)
			}
		}()
	}
	wg.Wait()
	switch {
	case ctx.Err() != nil:
		return ctx.Err()
	case full:
		return fmt.Errorf("thumbnail cache is full (%d MB): %d of %d generated; raise video_thumb_cache_max_mb",
			s.store.MaxBytes()/(1024*1024), g.generated, len(missing))
	case g.failed > 0 && g.generated == 0:
		return fmt.Errorf("no thumbnails generated: all %d videos failed", g.failed)
	}
	return nil
}

// wait returns once the scan is done, reporting what it found so far as the job's first step.
func (s *Scan) wait(ctx context.Context, r jobs.TaskReporter) error {
	tick := time.NewTicker(notifyInterval)
	defer tick.Stop()
	for {
		s.mu.Lock()
		p := jobs.TaskProgress{DoneFiles: s.counts.Videos, CurrentPath: s.dir}
		s.mu.Unlock()
		r.Progress(p)
		select {
		case <-s.done:
			return nil
		case <-ctx.Done():
			return ctx.Err()
		case <-tick.C:
		}
	}
}

// generation is the state the job's workers share.
type generation struct {
	store *prefetch.VideoStore
	r     jobs.TaskReporter

	mu                sync.Mutex
	kept, largest     int64    // bytes of the job's grids in the cache, and its largest grid
	running           []string // videos being worked on, oldest first
	p                 jobs.TaskProgress
	generated, failed int
}

// start reports v as being worked on; false when its grid may not fit the cache beside the job's
// other ones, those being generated included.
func (g *generation) start(v video) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.kept+g.largest*int64(len(g.running)+1) > g.store.MaxBytes() {
		return false
	}
	g.running = append(g.running, v.path)
	g.r.StartItem(v.path)
	g.reportUnlocked()
	return true
}

// finish records the outcome of v: its grid's size n, or err.
func (g *generation) finish(v video, n int64, err error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if err != nil {
		g.failed++
		g.r.RecordItem(v.path, ops.ItemFailed, err.Error())
		detail := err.Error()
		var tool *preview.ToolError
		if errors.As(err, &tool) {
			detail = tool.Output
		}
		g.r.Warn(filepath.Base(v.path) + ": " + detail)
	} else {
		g.generated++
		g.r.RecordItem(v.path, ops.ItemDone, "")
		g.kept += n
		g.largest = max(g.largest, n)
	}
	g.running = slices.DeleteFunc(g.running, func(p string) bool { return p == v.path })
	g.p.DoneFiles++
	g.reportUnlocked()
}

// reportUnlocked reports the progress, with the video running longest as the current one. Caller
// holds g.mu.
func (g *generation) reportUnlocked() {
	if len(g.running) > 0 {
		g.p.CurrentPath = g.running[0]
	}
	g.p.Workers = len(g.running)
	g.r.Progress(g.p)
}
