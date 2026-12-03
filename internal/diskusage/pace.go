package diskusage

import (
	"context"
	"io/fs"
	"sync"
	"time"

	"github.com/paranoidi/paras-commander/internal/config"
)

// pacedReadDir wraps inner so a walk of root sleeps config.DiskUsageContendedYieldInterval after
// every config.DiskUsageContendedYieldWork of walking, while contended(root) still holds, giving a
// job on the same volume room. The sleep ends early with ctx.
func pacedReadDir(ctx context.Context, root string, contended func(string) bool, inner ReadDir) ReadDir {
	var mu sync.Mutex
	slice := time.Now()
	return func(dir string) ([]fs.FileInfo, error) {
		infos, err := inner(dir)
		mu.Lock()
		due := time.Since(slice) >= config.DiskUsageContendedYieldWork
		if due {
			slice = time.Now()
		}
		mu.Unlock()
		if due && contended(root) {
			t := time.NewTimer(config.DiskUsageContendedYieldInterval)
			select {
			case <-ctx.Done():
				t.Stop()
			case <-t.C:
			}
			mu.Lock()
			slice = time.Now()
			mu.Unlock()
		}
		return infos, err
	}
}
