//go:build unix

package ops

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/paranoidi/paras-commander/internal/localfs"
	"github.com/paranoidi/paras-commander/internal/pathloc"
	"golang.org/x/sys/unix"
)

// The feeder retries opening the FIFO until dd opens its read end: first after
// fifoOpenPollMin, doubling up to fifoOpenPollMax while the permission prompt waits.
const (
	fifoOpenPollMin = 20 * time.Millisecond
	fifoOpenPollMax = 250 * time.Millisecond
)

// elevatedStreamCopy copies src to dst as root after the plain copy failed with cause. Only the
// writing runs as root: `dd if=FIFO of=DST` reads a FIFO in a private temporary directory (0700)
// that pc feeds with its own copy loop, so progress, rate limit, cancel and the write-behind
// flush work as for a plain copy. sudo's stdin stays the password channel.
//
// No shell is involved: sudo execs dd with each argv element as one argument, so a name with
// spaces, quotes or shell syntax is passed as is. dd splits an operand at its first '=', and
// dst is absolute (it starts with '/'), so "of="+dst is always the output operand, never an
// option or another operand.
//
// The returned error is a localfs source error when reading src failed, ctx's error when the
// job was canceled (the partial dst is then removed as root), else the elevation's result.
func elevatedStreamCopy(ctx context.Context, src, dst string, opts Options, buf []byte, onWritten func(int64), cause error) error {
	if elevatorOf(ctx) == nil || !ElevationCandidate(cause) || !filepath.IsAbs(dst) {
		return cause
	}
	srcFile, err := os.Open(src)
	if err != nil {
		return cause
	}
	defer func() { _ = srcFile.Close() }()
	fi, err := srcFile.Stat()
	if err != nil {
		return cause
	}
	dir, err := os.MkdirTemp("", "pc-elevate-*")
	if err != nil {
		return cause
	}
	defer func() { _ = os.RemoveAll(dir) }()
	fifo := filepath.Join(dir, "data")
	if err := unix.Mkfifo(fifo, 0o600); err != nil {
		return cause
	}

	// The elevation runs on feedCtx: a feeder that stops early cancels it before closing the
	// FIFO, so the Elevator sees the cancel (and removes the partial file) even when dd exits 0
	// on the early EOF.
	feedCtx, stopFeed := context.WithCancel(ctx)
	defer stopFeed()
	var feedErr error
	fed := make(chan struct{})
	go func() {
		defer close(fed)
		feedErr = feedFIFO(feedCtx, stopFeed, fifo, srcFile, dst, fi.Size(), opts, buf, onWritten)
	}()
	// iflag=fullblock: a pipe returns at most its capacity per read; dd then still writes whole
	// 1 MiB blocks instead of one short block per read.
	argv := []string{"dd", "if=" + fifo, "of=" + dst, "bs=1M", "iflag=fullblock", "status=none"}
	err = elevateFailed(feedCtx, "copy", dst, argv, []string{"rm", "-f", "--", dst}, cause)
	stopFeed() // no dd ran (skip, abort, failure) or dd is done: release the feeder
	<-fed
	switch {
	case feedErr != nil && ctx.Err() == nil:
		return feedErr
	case ctx.Err() != nil:
		return ctx.Err()
	case err != nil:
		return err
	}
	if opts.SyncFileNow(fi.Size()) {
		if err := syncLocalPath(dst); err != nil {
			return fmt.Errorf("sync destination %q: %w", dst, err)
		}
	}
	loc, err := pathloc.File(dst)
	if err != nil {
		return err
	}
	// dd created dst with root's umask and the current time: apply what opts preserves, as root.
	return applyItemMetadata(ctx, PlanItem{Dst: loc, Mode: fi.Mode(), ModTime: fi.ModTime()}, opts)
}

// feedFIFO writes src into the FIFO once dd opens it, reporting each write through onWritten.
// With per-file sync it flushes dst every SyncWriteBehindMiB through a read-only descriptor
// (syncLocalPath; fsync needs no write access), so the kernel's write cache never holds more than that of a
// slow destination and progress follows the disk. On a read error it calls stop before closing
// the FIFO and returns the error tagged as a source error.
func feedFIFO(ctx context.Context, stop context.CancelFunc, fifo string, src io.Reader, dst string, size int64, opts Options, buf []byte, onWritten func(int64)) error {
	w, err := openFIFOWriter(ctx, fifo)
	if err != nil {
		return nil // canceled before dd started: nothing was written
	}
	defer func() { _ = w.Close() }()
	var flushEvery, sinceFlush int64
	if opts.SyncFileNow(size) {
		flushEvery = int64(opts.SyncWriteBehindMiB) << 20
	}
	if len(buf) == 0 {
		buf = make([]byte, BufferSize(opts.CopyBufferKiB))
	}
	for {
		if ctx.Err() != nil {
			return nil
		}
		n, rerr := src.Read(buf)
		if n > 0 {
			if _, werr := w.Write(buf[:n]); werr != nil {
				return nil // dd went away; the Elevator reports its failure
			}
			if onWritten != nil {
				onWritten(int64(n))
			}
			if sinceFlush += int64(n); flushEvery > 0 && sinceFlush >= flushEvery {
				_ = syncLocalPath(dst) // best effort: the final sync reports errors
				sinceFlush = 0
			}
		}
		if errors.Is(rerr, io.EOF) {
			return nil
		}
		if rerr != nil {
			stop()
			return localfs.SourceError(fmt.Errorf("read source: %w", rerr))
		}
	}
}

// openFIFOWriter opens fifo for writing once a reader has it open. A non-blocking open fails with
// ENXIO until then, so it polls; a blocking open could never be abandoned when dd never runs.
func openFIFOWriter(ctx context.Context, fifo string) (*os.File, error) {
	wait := fifoOpenPollMin
	for {
		fd, err := unix.Open(fifo, unix.O_WRONLY|unix.O_NONBLOCK|unix.O_CLOEXEC, 0)
		if err == nil {
			if err := unix.SetNonblock(fd, false); err != nil {
				_ = unix.Close(fd)
				return nil, err
			}
			return os.NewFile(uintptr(fd), fifo), nil
		}
		if !errors.Is(err, unix.ENXIO) && !errors.Is(err, unix.EINTR) {
			return nil, err
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(wait):
		}
		wait = min(2*wait, fifoOpenPollMax)
	}
}
