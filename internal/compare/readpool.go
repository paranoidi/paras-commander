package compare

import (
	"context"
	"sync"

	"github.com/paranoidi/paras-commander/internal/config"
	"github.com/paranoidi/paras-commander/internal/fswalk"
)

// readPool runs file reads in parallel under an adaptive limit (fswalk.Adaptive, fed bytes read
// through Add) and hands each read a pooled buffer. Compare and find duplicates share it.
type readPool struct {
	*fswalk.Adaptive
	bufs sync.Pool
}

// newReadPool starts the adaptation loop; call Stop when the reads are done. bufSize <= 0 uses
// config.DefaultCompareReadBufferKiB.
func newReadPool(ctx context.Context, p fswalk.Params, bufSize int) *readPool {
	if bufSize <= 0 {
		bufSize = config.DefaultCompareReadBufferKiB * 1024
	}
	return &readPool{
		Adaptive: fswalk.NewAdaptive(ctx, p),
		bufs: sync.Pool{New: func() any {
			b := make([]byte, bufSize)
			return &b
		}},
	}
}

// goRead waits until the adaptive limit admits another read, then runs fn on its own goroutine
// with a pooled buffer, tracked by wg. It returns false, without running fn, once ctx ends.
func (r *readPool) goRead(ctx context.Context, wg *sync.WaitGroup, fn func(buf []byte)) bool {
	sem := r.Sem()
	if sem.Acquire(ctx) != nil {
		return false
	}
	wg.Go(func() {
		defer sem.Release()
		b := r.bufs.Get().(*[]byte)
		defer r.bufs.Put(b)
		fn(*b)
	})
	return true
}
