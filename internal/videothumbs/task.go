package videothumbs

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"

	"github.com/paranoidi/paras-commander/internal/jobs"
	"github.com/paranoidi/paras-commander/internal/ops"
	"github.com/paranoidi/paras-commander/internal/preview"
)

// Task returns the job, named title, that generates the missing grids of the scan's videos, one video at a time
// and at low priority. It waits for a scan that is still running. Every video
// gets an Operations row; one that fails also gets a warning with the tool's output, and does not
// fail the job.
// The job stops with an error once the grids of its videos fill the cache, because every further
// one would evict one of them.
func (s *Scan) Task(title string) *jobs.Task {
	return &jobs.Task{
		Title: title,
		Lease: "video-thumbs",
		Run:   s.generate,
	}
}

func (s *Scan) generate(ctx context.Context, r jobs.TaskReporter) error {
	defer s.cancel()
	select {
	case <-s.done:
	case <-ctx.Done():
		return ctx.Err()
	}
	ctx = preview.WithLowPriority(ctx)

	// Mark the grids already cached as used before generating, so making room evicts others first.
	var missing []video
	var kept, largest int64 // bytes of this scan's grids in the cache, and its largest grid
	for _, v := range s.videos {
		if n, ok := s.store.Touch(v.path, v.mtime, v.size); ok {
			kept += n
			largest = max(largest, n)
			r.RecordItem(v.path, ops.ItemSkipped, "already cached")
		} else {
			missing = append(missing, v)
		}
	}
	p := jobs.TaskProgress{TotalFiles: len(s.videos), DoneFiles: len(s.videos) - len(missing)}
	generated, failed := 0, 0
	for _, v := range missing {
		if kept+largest > s.store.MaxBytes() {
			return fmt.Errorf("thumbnail cache is full (%d MB): %d of %d generated; raise video_thumb_cache_max_mb",
				s.store.MaxBytes()/(1024*1024), generated, len(missing))
		}
		p.CurrentPath = v.path
		r.Progress(p)
		n, err := s.store.Generate(ctx, v.path, v.mtime, v.size)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err != nil {
			failed++
			r.RecordItem(v.path, ops.ItemFailed, err.Error())
			detail := err.Error()
			var tool *preview.ToolError
			if errors.As(err, &tool) {
				detail = tool.Output
			}
			r.Warn(filepath.Base(v.path) + ": " + detail)
		} else {
			r.RecordItem(v.path, ops.ItemDone, "")
			generated++
			kept += n
			largest = max(largest, n)
		}
		p.DoneFiles++
	}
	r.Progress(p)
	if failed > 0 && generated == 0 {
		return fmt.Errorf("no thumbnails generated: all %d videos failed", failed)
	}
	return nil
}
